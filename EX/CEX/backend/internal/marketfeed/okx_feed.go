package marketfeed

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ddy/cex-backend/internal/domain"
	"github.com/gorilla/websocket"
)

const (
	okxRestBase = "https://www.okx.com"
	okxWSURL    = "wss://ws.okx.com:8443/ws/v5/public"
)

// RealTick represents a live market update from OKX global markets.
type RealTick struct {
	InstID       string
	Last         float64
	Open24h      float64
	High24h      float64
	Low24h       float64
	Vol24h       float64
	VolCcy24h    float64
	BidPx        float64
	AskPx        float64
	Timestamp    int64
}

type RealBook struct {
	InstID    string
	Bids      []domain.PriceLevel
	Asks      []domain.PriceLevel
	Timestamp int64
}

type RealTrade struct {
	InstID    string
	TradeID   string
	Price     float64
	Size      float64
	Side      domain.Side
	Timestamp int64
}

type RealFunding struct {
	InstID          string
	FundingRate     float64
	NextFundingTime int64
}

type FeedCallbacks struct {
	OnTicker  func(RealTick)
	OnBook    func(RealBook)
	OnTrade   func(RealTrade)
	OnMark    func(instID string, markPx float64)
	OnOI      func(instID string, oiUsd float64)
	OnFunding func(RealFunding)
}

type candleCacheEntry struct {
	bars      []domain.Candle
	fetchedAt time.Time
}

// OKXFeed connects directly to OKX official public v5 REST + WebSocket APIs to
// stream 100% real global crypto market prices, order books, trades, K-line candles,
// mark prices, open interest, funding rates, and options summaries.
type OKXFeed struct {
	httpClient   *http.Client
	tracked      map[string]domain.Instrument
	cb           FeedCallbacks
	offline      bool

	mu           sync.RWMutex
	connected    bool
	wsConn       *websocket.Conn
	activeSubs   map[string]bool // instId -> subscribed to books & trades
	candleCache  map[string]candleCacheEntry
	optCache     map[string]optCacheEntry
	stopCh       chan struct{}
}

type optCacheEntry struct {
	contracts []domain.OptionContract
	expiries  []string
	fetchedAt time.Time
}

func NewOKXFeed(instruments []domain.Instrument, cb FeedCallbacks) *OKXFeed {
	tracked := make(map[string]domain.Instrument, len(instruments))
	for _, inst := range instruments {
		tracked[inst.InstID] = inst
	}
	offline := os.Getenv("CEX_OFFLINE") == "1"
	return &OKXFeed{
		httpClient:  &http.Client{Timeout: 8 * time.Second},
		tracked:     tracked,
		cb:          cb,
		offline:     offline,
		activeSubs:  map[string]bool{"BTC-USDT": true, "BTC-USDT-SWAP": true, "ETH-USDT": true, "ETH-USDT-SWAP": true, "SOL-USDT-SWAP": true},
		candleCache: make(map[string]candleCacheEntry),
		optCache:    make(map[string]optCacheEntry),
		stopCh:      make(chan struct{}),
	}
}

func (f *OKXFeed) IsLive() bool {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.connected
}

// Start hydrates initial real market data immediately via REST and launches the
// persistent OKX v5 WebSocket streamer + periodic metadata sync.
func (f *OKXFeed) Start() bool {
	if f.offline {
		return false
	}
	hydrated := f.hydrateAllREST()
	go f.wsLoop()
	go f.periodicMetaLoop()
	return hydrated
}

func (f *OKXFeed) Stop() {
	select {
	case <-f.stopCh:
	default:
		close(f.stopCh)
	}
	f.mu.Lock()
	if f.wsConn != nil {
		_ = f.wsConn.Close()
	}
	f.mu.Unlock()
}

// WatchInstrument ensures live OKX order book + trade tape WS channels are active for instID.
func (f *OKXFeed) WatchInstrument(instID string) {
	if f.offline {
		return
	}
	inst, ok := f.tracked[instID]
	if !ok || inst.InstType == domain.InstPreMarket {
		return
	}
	f.mu.Lock()
	already := f.activeSubs[instID]
	f.activeSubs[instID] = true
	conn := f.wsConn
	f.mu.Unlock()

	if !already {
		// Immediately fetch real book & trades via REST so UI is populated in <200ms
		go f.fetchBookREST(instID)
		go f.fetchTradesREST(instID)
		if conn != nil {
			_ = conn.WriteJSON(map[string]any{
				"op": "subscribe",
				"args": []map[string]string{
					{"channel": "books5", "instId": instID},
					{"channel": "trades", "instId": instID},
				},
			})
		}
	}
}

func (f *OKXFeed) getJSON(endpoint string, out any) error {
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, okxRestBase+endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "OKX-Pro-CEX/2.0")
	resp, err := f.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("okx http %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

func (f *OKXFeed) hydrateAllREST() bool {
	var wg sync.WaitGroup
	var okCount int32
	var mu sync.Mutex

	for _, instType := range []string{"SPOT", "SWAP", "FUTURES"} {
		wg.Add(1)
		go func(it string) {
			defer wg.Done()
			var resp struct {
				Code string `json:"code"`
				Data []struct {
					InstID    string `json:"instId"`
					Last      string `json:"last"`
					Open24h   string `json:"open24h"`
					High24h   string `json:"high24h"`
					Low24h    string `json:"low24h"`
					Vol24h    string `json:"vol24h"`
					VolCcy24h string `json:"volCcy24h"`
					BidPx     string `json:"bidPx"`
					AskPx     string `json:"askPx"`
					TS        string `json:"ts"`
				} `json:"data"`
			}
			if err := f.getJSON("/api/v5/market/tickers?instType="+it, &resp); err != nil || resp.Code != "0" {
				return
			}
			matched := 0
			for _, d := range resp.Data {
				if _, ok := f.tracked[d.InstID]; !ok {
					continue
				}
				matched++
				last := pf(d.Last)
				vol24 := pf(d.Vol24h)
				volCcy := pf(d.VolCcy24h)
				// For OKX SWAP/FUTURES, volCcy24h is denominated in base coins (e.g. BTC/PEPE), not USD.
				if (it == "SWAP" || it == "FUTURES") && last > 0 && volCcy > 0 {
					vol24 = volCcy
					volCcy = volCcy * last
				}
				if f.cb.OnTicker != nil {
					f.cb.OnTicker(RealTick{
						InstID:    d.InstID,
						Last:      last,
						Open24h:   pf(d.Open24h),
						High24h:   pf(d.High24h),
						Low24h:    pf(d.Low24h),
						Vol24h:    vol24,
						VolCcy24h: volCcy,
						BidPx:     pf(d.BidPx),
						AskPx:     pf(d.AskPx),
						Timestamp: pi(d.TS),
					})
				}
			}
			if matched > 0 {
				mu.Lock()
				okCount += int32(matched)
				mu.Unlock()
			}
		}(instType)
	}

	// Mark prices & Open Interest & Books for default instruments
	wg.Add(2)
	go func() {
		defer wg.Done()
		f.syncMarkAndOI()
	}()
	go func() {
		defer wg.Done()
		f.fetchBookREST("BTC-USDT-SWAP")
		f.fetchBookREST("BTC-USDT")
		f.fetchTradesREST("BTC-USDT-SWAP")
		f.fetchTradesREST("BTC-USDT")
	}()

	wg.Wait()
	if okCount > 0 {
		f.mu.Lock()
		f.connected = true
		f.mu.Unlock()
		go f.syncFundingRates()
		log.Printf("✅ Connected to LIVE OKX Global Market Data (%d tracked instruments hydrated)", okCount)
		return true
	}
	log.Printf("⚠️ Live OKX feed unreachable; running in local simulation fallback mode")
	return false
}

func (f *OKXFeed) syncMarkAndOI() {
	var markResp struct {
		Code string `json:"code"`
		Data []struct {
			InstID string `json:"instId"`
			MarkPx string `json:"markPx"`
		} `json:"data"`
	}
	if err := f.getJSON("/api/v5/public/mark-price?instType=SWAP", &markResp); err == nil && markResp.Code == "0" {
		for _, d := range markResp.Data {
			if _, ok := f.tracked[d.InstID]; ok && f.cb.OnMark != nil {
				f.cb.OnMark(d.InstID, pf(d.MarkPx))
			}
		}
	}

	var oiResp struct {
		Code string `json:"code"`
		Data []struct {
			InstID string `json:"instId"`
			OIUsd  string `json:"oiUsd"`
		} `json:"data"`
	}
	if err := f.getJSON("/api/v5/public/open-interest?instType=SWAP", &oiResp); err == nil && oiResp.Code == "0" {
		for _, d := range oiResp.Data {
			if _, ok := f.tracked[d.InstID]; ok && f.cb.OnOI != nil {
				f.cb.OnOI(d.InstID, pf(d.OIUsd))
			}
		}
	}
}

func (f *OKXFeed) syncFundingRates() {
	for id, inst := range f.tracked {
		if inst.InstType != domain.InstSwap {
			continue
		}
		var resp struct {
			Code string `json:"code"`
			Data []struct {
				InstID          string `json:"instId"`
				FundingRate     string `json:"fundingRate"`
				NextFundingTime string `json:"nextFundingTime"`
				FundingTime     string `json:"fundingTime"`
			} `json:"data"`
		}
		if err := f.getJSON("/api/v5/public/funding-rate?instId="+url.QueryEscape(id), &resp); err == nil && resp.Code == "0" && len(resp.Data) > 0 {
			d := resp.Data[0]
			ft := pi(d.FundingTime)
			if ft == 0 {
				ft = pi(d.NextFundingTime)
			}
			if f.cb.OnFunding != nil {
				f.cb.OnFunding(RealFunding{
					InstID:          d.InstID,
					FundingRate:     pf(d.FundingRate),
					NextFundingTime: ft,
				})
			}
		}
		time.Sleep(80 * time.Millisecond)
	}
}

func (f *OKXFeed) fetchBookREST(instID string) {
	var resp struct {
		Code string `json:"code"`
		Data []struct {
			Bids [][]string `json:"bids"`
			Asks [][]string `json:"asks"`
			TS   string     `json:"ts"`
		} `json:"data"`
	}
	if err := f.getJSON("/api/v5/market/books?instId="+url.QueryEscape(instID)+"&sz=25", &resp); err != nil || resp.Code != "0" || len(resp.Data) == 0 {
		return
	}
	d := resp.Data[0]
	if f.cb.OnBook != nil {
		f.cb.OnBook(RealBook{
			InstID:    instID,
			Bids:      parseLevels(d.Bids),
			Asks:      parseLevels(d.Asks),
			Timestamp: pi(d.TS),
		})
	}
}

func (f *OKXFeed) fetchTradesREST(instID string) {
	var resp struct {
		Code string `json:"code"`
		Data []struct {
			TradeID string `json:"tradeId"`
			Px      string `json:"px"`
			Sz      string `json:"sz"`
			Side    string `json:"side"`
			TS      string `json:"ts"`
		} `json:"data"`
	}
	if err := f.getJSON("/api/v5/market/trades?instId="+url.QueryEscape(instID)+"&limit=40", &resp); err != nil || resp.Code != "0" {
		return
	}
	// Send oldest -> newest so ring buffer ends with newest trade
	for i := len(resp.Data) - 1; i >= 0; i-- {
		d := resp.Data[i]
		side := domain.SideBuy
		if d.Side == "sell" {
			side = domain.SideSell
		}
		if f.cb.OnTrade != nil {
			f.cb.OnTrade(RealTrade{
				InstID:    instID,
				TradeID:   "OKX-" + d.TradeID,
				Price:     pf(d.Px),
				Size:      pf(d.Sz),
				Side:      side,
				Timestamp: pi(d.TS),
			})
		}
	}
}

// FetchCandles returns REAL historical K-line candles from OKX v5 API with 12-second TTL caching.
func (f *OKXFeed) FetchCandles(instID, bar string, limit int) ([]domain.Candle, error) {
	if f.offline {
		return nil, fmt.Errorf("offline")
	}
	if limit <= 0 || limit > 300 {
		limit = 200
	}
	okxBar := mapBarToOKX(bar)
	cacheKey := fmt.Sprintf("%s:%s:%d", instID, okxBar, limit)

	f.mu.RLock()
	if ent, ok := f.candleCache[cacheKey]; ok && time.Since(ent.fetchedAt) < 12*time.Second {
		out := make([]domain.Candle, len(ent.bars))
		copy(out, ent.bars)
		f.mu.RUnlock()
		return out, nil
	}
	f.mu.RUnlock()

	var resp struct {
		Code string     `json:"code"`
		Data [][]string `json:"data"`
	}
	endpoint := fmt.Sprintf("/api/v5/market/candles?instId=%s&bar=%s&limit=%d", url.QueryEscape(instID), url.QueryEscape(okxBar), limit)
	if err := f.getJSON(endpoint, &resp); err != nil || resp.Code != "0" || len(resp.Data) == 0 {
		return nil, fmt.Errorf("candles unavailable")
	}

	// OKX returns newest first -> reverse to ascending unix seconds for TradingView Lightweight Charts
	bars := make([]domain.Candle, 0, len(resp.Data))
	for i := len(resp.Data) - 1; i >= 0; i-- {
		row := resp.Data[i]
		if len(row) < 6 {
			continue
		}
		bars = append(bars, domain.Candle{
			Time:   pi(row[0]) / 1000,
			Open:   pf(row[1]),
			High:   pf(row[2]),
			Low:    pf(row[3]),
			Close:  pf(row[4]),
			Volume: pf(row[5]),
		})
	}

	f.mu.Lock()
	f.candleCache[cacheKey] = candleCacheEntry{bars: bars, fetchedAt: time.Now()}
	f.mu.Unlock()
	return bars, nil
}

// FetchRealOptionChain pulls live OKX Options market summary (real IV, Delta, Gamma, Theta, Vega, Mark Price).
func (f *OKXFeed) FetchRealOptionChain(underlying string, spotPx float64) ([]domain.OptionContract, []string, error) {
	if f.offline {
		return nil, nil, fmt.Errorf("offline")
	}
	uly := strings.ToUpper(underlying) + "-USD"
	f.mu.RLock()
	if ent, ok := f.optCache[uly]; ok && time.Since(ent.fetchedAt) < 20*time.Second {
		f.mu.RUnlock()
		return ent.contracts, ent.expiries, nil
	}
	f.mu.RUnlock()

	var resp struct {
		Code string `json:"code"`
		Data []struct {
			InstID  string `json:"instId"`
			MarkVol string `json:"markVol"`
			BidVol  string `json:"bidVol"`
			AskVol  string `json:"askVol"`
			Delta   string `json:"deltaBS"`
			Gamma   string `json:"gammaBS"`
			Theta   string `json:"thetaBS"`
			Vega    string `json:"vegaBS"`
			FwdPx   string `json:"fwdPx"`
		} `json:"data"`
	}
	if err := f.getJSON("/api/v5/public/opt-summary?uly="+url.QueryEscape(uly), &resp); err != nil || resp.Code != "0" || len(resp.Data) == 0 {
		return nil, nil, fmt.Errorf("opt summary unavailable")
	}

	// Also fetch live tickers for OPTION mark prices
	var tkResp struct {
		Code string `json:"code"`
		Data []struct {
			InstID string `json:"instId"`
			Last   string `json:"last"`
			BidPx  string `json:"bidPx"`
			AskPx  string `json:"askPx"`
			Vol24h string `json:"vol24h"`
		} `json:"data"`
	}
	_ = f.getJSON("/api/v5/market/tickers?instType=OPTION&uly="+url.QueryEscape(uly), &tkResp)
	tkMap := make(map[string][4]float64, len(tkResp.Data))
	for _, t := range tkResp.Data {
		tkMap[t.InstID] = [4]float64{pf(t.Last), pf(t.BidPx), pf(t.AskPx), pf(t.Vol24h)}
	}

	expSet := make(map[string]bool)
	contracts := make([]domain.OptionContract, 0, 120)
	for _, d := range resp.Data {
		// Format: BTC-USD-261225-50000-C or BTC-USD_UM-270326-42000-P
		parts := strings.Split(d.InstID, "-")
		if len(parts) < 5 {
			continue
		}
		expCode := parts[2]
		strike := pf(parts[3])
		optType := parts[4]
		if strike <= 0 || (optType != "C" && optType != "P") {
			continue
		}
		// Keep strikes within +-25% of spot for clean T-quote table
		if spotPx > 0 && (strike < spotPx*0.75 || strike > spotPx*1.25) {
			continue
		}
		expLabel := formatOptExpiry(expCode)
		expSet[expLabel] = true

		fwd := pf(d.FwdPx)
		if fwd <= 0 {
			fwd = spotPx
		}
		tk := tkMap[d.InstID]
		// OKX inverse option quotes are in BTC/ETH; convert to USD for uniform USDT desk display
		markUSD := tk[0] * fwd
		bidUSD := tk[1] * fwd
		askUSD := tk[2] * fwd
		if bidUSD > 0 && askUSD > 0 {
			if bidUSD > askUSD {
				bidUSD, askUSD = askUSD, bidUSD
			}
			if markUSD < bidUSD || markUSD > askUSD {
				markUSD = (bidUSD + askUSD) / 2
			}
		} else {
			if markUSD <= 0 {
				continue
			}
			if bidUSD <= 0 || bidUSD >= markUSD {
				bidUSD = markUSD * 0.985
			}
			if askUSD <= 0 || askUSD <= markUSD {
				askUSD = markUSD * 1.015
			}
		}
		intr := 0.0
		if optType == "C" && spotPx > strike {
			intr = spotPx - strike
		} else if optType == "P" && strike > spotPx {
			intr = strike - spotPx
		}

		contracts = append(contracts, domain.OptionContract{
			InstID:     d.InstID,
			Underlying: strings.ToUpper(underlying),
			Expiry:     expLabel,
			Strike:     strike,
			OptionType: optType,
			MarkPrice:  round2(markUSD),
			BidPrice:   round2(bidUSD),
			AskPrice:   round2(askUSD),
			IV:         round2(pf(d.MarkVol) * 100),
			Delta:      round3(pf(d.Delta)),
			Gamma:      pf(d.Gamma),
			Theta:      round2(pf(d.Theta)),
			Vega:       round2(pf(d.Vega)),
			Vol24h:     round2(tk[3]),
			SpotPrice:  spotPx,
			Intrinsic:  round2(intr),
			TimeValue:  round2(max0(markUSD - intr)),
		})
	}

	if len(contracts) < 6 {
		return nil, nil, fmt.Errorf("too few live option contracts")
	}
	expiries := make([]string, 0, len(expSet))
	for e := range expSet {
		expiries = append(expiries, e)
	}
	// Sort expiries chronologically
	for i := 0; i < len(expiries); i++ {
		for j := i + 1; j < len(expiries); j++ {
			if expiries[j] < expiries[i] {
				expiries[i], expiries[j] = expiries[j], expiries[i]
			}
		}
	}
	if len(expiries) > 5 {
		expiries = expiries[:5]
	}

	f.mu.Lock()
	f.optCache[uly] = optCacheEntry{contracts: contracts, expiries: expiries, fetchedAt: time.Now()}
	f.mu.Unlock()
	return contracts, expiries, nil
}

func (f *OKXFeed) periodicMetaLoop() {
	metaTick := time.NewTicker(25 * time.Second)
	bookTick := time.NewTicker(4 * time.Second)
	defer metaTick.Stop()
	defer bookTick.Stop()
	for {
		select {
		case <-f.stopCh:
			return
		case <-bookTick.C:
			f.mu.RLock()
			watched := make([]string, 0, len(f.activeSubs))
			for id := range f.activeSubs {
				watched = append(watched, id)
			}
			f.mu.RUnlock()
			for _, id := range watched {
				go f.fetchBookREST(id)
			}
		case <-metaTick.C:
			f.syncMarkAndOI()
			f.syncFundingRates()
		}
	}
}

func (f *OKXFeed) wsLoop() {
	backoff := 2 * time.Second
	for {
		select {
		case <-f.stopCh:
			return
		default:
		}

		dialer := websocket.Dialer{HandshakeTimeout: 8 * time.Second}
		conn, _, err := dialer.Dial(okxWSURL, nil)
		if err != nil {
			f.mu.Lock()
			f.connected = false
			f.mu.Unlock()
			select {
			case <-f.stopCh:
				return
			case <-time.After(backoff):
			}
			if backoff < 15*time.Second {
				backoff += 2 * time.Second
			}
			continue
		}

		backoff = 2 * time.Second
		f.mu.Lock()
		f.wsConn = conn
		f.connected = true
		watched := make([]string, 0, len(f.activeSubs))
		for id := range f.activeSubs {
			watched = append(watched, id)
		}
		f.mu.Unlock()

		// Subscribe to live tickers for all tracked real instruments + books5/trades for watched
		args := make([]map[string]string, 0, len(f.tracked)+len(watched)*2)
		for id, inst := range f.tracked {
			if inst.InstType == domain.InstPreMarket {
				continue
			}
			args = append(args, map[string]string{"channel": "tickers", "instId": id})
		}
		for _, id := range watched {
			args = append(args,
				map[string]string{"channel": "books5", "instId": id},
				map[string]string{"channel": "trades", "instId": id},
			)
		}
		_ = conn.WriteJSON(map[string]any{"op": "subscribe", "args": args})

		// Keepalive ping goroutine
		pingDone := make(chan struct{})
		go func(c *websocket.Conn) {
			pt := time.NewTicker(20 * time.Second)
			defer pt.Stop()
			for {
				select {
				case <-pingDone:
					return
				case <-f.stopCh:
					return
				case <-pt.C:
					_ = c.WriteMessage(websocket.TextMessage, []byte("ping"))
				}
			}
		}(conn)

		for {
			_ = conn.SetReadDeadline(time.Now().Add(45 * time.Second))
			_, raw, err := conn.ReadMessage()
			if err != nil {
				break
			}
			if string(raw) == "pong" {
				continue
			}
			f.handleWSMessage(raw)
		}

		close(pingDone)
		_ = conn.Close()
		f.mu.Lock()
		f.wsConn = nil
		f.mu.Unlock()
	}
}

func (f *OKXFeed) handleWSMessage(raw []byte) {
	var env struct {
		Arg struct {
			Channel string `json:"channel"`
			InstID  string `json:"instId"`
		} `json:"arg"`
		Data []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil || len(env.Data) == 0 {
		return
	}

	switch env.Arg.Channel {
	case "tickers":
		for _, item := range env.Data {
			var d struct {
				InstID    string `json:"instId"`
				Last      string `json:"last"`
				Open24h   string `json:"open24h"`
				High24h   string `json:"high24h"`
				Low24h    string `json:"low24h"`
				Vol24h    string `json:"vol24h"`
				VolCcy24h string `json:"volCcy24h"`
				BidPx     string `json:"bidPx"`
				AskPx     string `json:"askPx"`
				TS        string `json:"ts"`
			}
			if json.Unmarshal(item, &d) == nil && d.InstID != "" && f.cb.OnTicker != nil {
				last := pf(d.Last)
				vol24 := pf(d.Vol24h)
				volCcy := pf(d.VolCcy24h)
				if inst, ok := f.tracked[d.InstID]; ok && (inst.InstType == domain.InstSwap || inst.InstType == domain.InstFutures) && last > 0 && volCcy > 0 {
					vol24 = volCcy
					volCcy = volCcy * last
				}
				f.cb.OnTicker(RealTick{
					InstID:    d.InstID,
					Last:      last,
					Open24h:   pf(d.Open24h),
					High24h:   pf(d.High24h),
					Low24h:    pf(d.Low24h),
					Vol24h:    vol24,
					VolCcy24h: volCcy,
					BidPx:     pf(d.BidPx),
					AskPx:     pf(d.AskPx),
					Timestamp: pi(d.TS),
				})
			}
		}
	case "books5", "books":
		for _, item := range env.Data {
			var d struct {
				Bids [][]string `json:"bids"`
				Asks [][]string `json:"asks"`
				TS   string     `json:"ts"`
			}
			if json.Unmarshal(item, &d) == nil && f.cb.OnBook != nil {
				f.cb.OnBook(RealBook{
					InstID:    env.Arg.InstID,
					Bids:      parseLevels(d.Bids),
					Asks:      parseLevels(d.Asks),
					Timestamp: pi(d.TS),
				})
			}
		}
	case "trades":
		for _, item := range env.Data {
			var d struct {
				InstID  string `json:"instId"`
				TradeID string `json:"tradeId"`
				Px      string `json:"px"`
				Sz      string `json:"sz"`
				Side    string `json:"side"`
				TS      string `json:"ts"`
			}
			if json.Unmarshal(item, &d) == nil && f.cb.OnTrade != nil {
				side := domain.SideBuy
				if d.Side == "sell" {
					side = domain.SideSell
				}
				f.cb.OnTrade(RealTrade{
					InstID:    d.InstID,
					TradeID:   "OKX-" + d.TradeID,
					Price:     pf(d.Px),
					Size:      pf(d.Sz),
					Side:      side,
					Timestamp: pi(d.TS),
				})
			}
		}
	}
}

func parseLevels(raw [][]string) []domain.PriceLevel {
	out := make([]domain.PriceLevel, 0, len(raw))
	var cum float64
	for _, r := range raw {
		if len(r) < 2 {
			continue
		}
		px := pf(r[0])
		sz := pf(r[1])
		if px <= 0 || sz <= 0 {
			continue
		}
		cnt := 1
		if len(r) >= 4 {
			if c := int(pi(r[3])); c > 0 {
				cnt = c
			}
		}
		cum += sz
		out = append(out, domain.PriceLevel{Price: px, Size: sz, Total: cum, Count: cnt})
	}
	return out
}

func mapBarToOKX(bar string) string {
	switch bar {
	case "1s":
		return "1m" // OKX REST lowest bar is 1m; live ticks drive sub-minute updates
	case "1m", "3m", "5m", "15m", "30m", "1H", "2H", "4H", "6H", "12H", "1D", "1W":
		return bar
	default:
		return "15m"
	}
}

func formatOptExpiry(code string) string {
	if len(code) == 6 {
		return "20" + code[0:2] + "-" + code[2:4] + "-" + code[4:6]
	}
	return code
}

func pf(s string) float64 {
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

func pi(s string) int64 {
	v, _ := strconv.ParseInt(s, 10, 64)
	return v
}

func round2(v float64) float64 { return float64(int64(v*100+0.5)) / 100 }
func round3(v float64) float64 { return float64(int64(v*1000+0.5)) / 1000 }
func max0(v float64) float64 {
	if v < 0 {
		return 0
	}
	return v
}
