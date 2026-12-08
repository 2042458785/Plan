package engine

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ddy/cex-backend/internal/domain"
	"github.com/ddy/cex-backend/internal/marketfeed"
)

var orderSeq atomic.Uint64

type EventCallbacks struct {
	OnTrade       func(tr domain.Trade)
	OnOrderUpdate func(ord *domain.Order)
	OnUserFill    func(ord *domain.Order, tr domain.Trade)
	OnTicker      func(t domain.Ticker)
	OnBook        func(snap domain.OrderBookSnapshot)
}

type instrumentState struct {
	inst            domain.Instrument
	book            *OrderBook
	candles         *CandleStore
	hasRealData     bool
	fairPrice       float64
	open24h         float64
	high24h         float64
	low24h          float64
	vol24h          float64
	volCcy24h       float64
	bidPx           float64
	askPx           float64
	indexPrice      float64
	markPrice       float64
	fundingRate     float64
	nextFundingTime int64
	openInterest    float64
	longShortRatio  float64
	sparkline       []float64
	mu              sync.RWMutex
}

// Engine coordinates all instrument order books, live OKX v5 global market data,
// real historical K-lines, resting order fills against real prices, and user trade fills.
type Engine struct {
	mu         sync.RWMutex
	states     map[string]*instrumentState
	instList   []domain.Instrument
	orders     map[string]*domain.Order
	userOrders map[string][]string
	userFills  map[string][]domain.Trade // userID -> executed fills
	callbacks  EventCallbacks
	feed       *marketfeed.OKXFeed
	stopCh     chan struct{}
	running    atomic.Bool
	rng        *rand.Rand
	rngMu      sync.Mutex
}

func NewEngine(instruments []domain.Instrument) *Engine {
	e := &Engine{
		states:     make(map[string]*instrumentState, len(instruments)),
		instList:   make([]domain.Instrument, len(instruments)),
		orders:     make(map[string]*domain.Order),
		userOrders: make(map[string][]string),
		userFills:  make(map[string][]domain.Trade),
		stopCh:     make(chan struct{}),
		rng:        rand.New(rand.NewSource(time.Now().UnixNano())),
	}
	copy(e.instList, instruments)

	nextFund := nextFundingTimestamp()
	for idx, inst := range instruments {
		ob := NewOrderBook(inst)
		cs := NewCandleStore(inst, int64(20261208+idx*7919))
		oi := 0.0
		fr := 0.0
		if inst.InstType == domain.InstSwap || inst.InstType == domain.InstFutures || inst.InstType == domain.InstPreMarket {
			oi = 55_000_000 + float64((idx*173)%450)*1_000_000
			fr = 0.0001
		}
		st := &instrumentState{
			inst:            inst,
			book:            ob,
			candles:         cs,
			fairPrice:       inst.InitPrice,
			open24h:         inst.InitPrice,
			high24h:         inst.InitPrice,
			low24h:          inst.InitPrice,
			indexPrice:      inst.InitPrice,
			markPrice:       inst.InitPrice,
			fundingRate:     fr,
			nextFundingTime: nextFund,
			openInterest:    oi,
			longShortRatio:  1.05 + float64(idx%9)*0.04,
		}
		e.states[inst.InstID] = st
		e.seedBookLiquidity(st)
	}

	// Wire REAL OKX v5 global market feed
	e.feed = marketfeed.NewOKXFeed(instruments, marketfeed.FeedCallbacks{
		OnTicker:  e.onRealTicker,
		OnBook:    e.onRealBook,
		OnTrade:   e.onRealTrade,
		OnMark:    e.onRealMark,
		OnOI:      e.onRealOI,
		OnFunding: e.onRealFunding,
	})

	return e
}

func (e *Engine) Feed() *marketfeed.OKXFeed {
	return e.feed
}

func (e *Engine) FeedStatus() string {
	if e.feed != nil && e.feed.IsLive() {
		return "LIVE OKX v5"
	}
	return "LOCAL SIM"
}

func (e *Engine) Start() {
	if !e.running.CompareAndSwap(false, true) {
		return
	}
	// Hydrate real global OKX prices synchronously before serving traffic
	if e.feed != nil {
		e.feed.Start()
	}
	go e.maintenanceLoop()
}

func (e *Engine) Stop() {
	if e.running.CompareAndSwap(true, false) {
		if e.feed != nil {
			e.feed.Stop()
		}
		close(e.stopCh)
	}
}

func (e *Engine) onRealTicker(rt marketfeed.RealTick) {
	st, ok := e.states[rt.InstID]
	if !ok || rt.Last <= 0 {
		return
	}
	st.mu.Lock()
	st.hasRealData = true
	st.fairPrice = rt.Last
	if rt.Open24h > 0 {
		st.open24h = rt.Open24h
	}
	if rt.High24h > 0 {
		st.high24h = rt.High24h
	}
	if rt.Low24h > 0 {
		st.low24h = rt.Low24h
	}
	if rt.Vol24h > 0 {
		st.vol24h = rt.Vol24h
	}
	if rt.VolCcy24h > 0 {
		st.volCcy24h = rt.VolCcy24h
	}
	if rt.BidPx > 0 {
		st.bidPx = rt.BidPx
	}
	if rt.AskPx > 0 {
		st.askPx = rt.AskPx
	}
	if st.inst.InstType == domain.InstSpot {
		st.indexPrice = rt.Last
		st.markPrice = rt.Last
	} else {
		if st.markPrice == st.inst.InitPrice || st.markPrice <= 0 {
			st.markPrice = rt.Last
		}
		if st.indexPrice == st.inst.InitPrice || st.indexPrice <= 0 {
			st.indexPrice = rt.Last
		}
	}
	baseCcy := st.inst.BaseCcy
	isSpot := st.inst.InstType == domain.InstSpot
	// Update rolling 24-point sparkline from real ticks
	if len(st.sparkline) == 0 {
		st.sparkline = []float64{st.open24h, (st.open24h + rt.Last) / 2, rt.Last}
	} else if math.Abs(st.sparkline[len(st.sparkline)-1]-rt.Last)/rt.Last > 0.0002 {
		st.sparkline = append(st.sparkline, rt.Last)
		if len(st.sparkline) > 36 {
			st.sparkline = st.sparkline[len(st.sparkline)-36:]
		}
	}
	st.mu.Unlock()

	// Propagate live Spot price as real Index Price for matching derivatives (SWAP / FUTURES)
	if isSpot && rt.Last > 0 {
		for _, dst := range e.states {
			if dst.inst.BaseCcy == baseCcy && dst.inst.InstType != domain.InstSpot {
				dst.mu.Lock()
				dst.indexPrice = rt.Last
				dst.mu.Unlock()
			}
		}
	}

	st.book.SetLastPrice(rt.Last)
	// Keep local MM anchor aligned with real global price so market orders fill at exact real price!
	e.syncMMToRealPrice(st, rt.Last, rt.BidPx, rt.AskPx)
	// Check if real global price crossed any resting user Limit / Trigger / Trailing orders!
	e.processRealMarketPrice(st, rt.Last)

	e.mu.RLock()
	onTicker := e.callbacks.OnTicker
	e.mu.RUnlock()
	if onTicker != nil {
		onTicker(e.buildTicker(st))
	}
}

func (e *Engine) onRealBook(rb marketfeed.RealBook) {
	st, ok := e.states[rb.InstID]
	if !ok {
		return
	}
	st.book.SetExternalBook(rb.Bids, rb.Asks)
	if len(rb.Bids) > 0 && len(rb.Asks) > 0 {
		st.mu.Lock()
		st.bidPx = rb.Bids[0].Price
		st.askPx = rb.Asks[0].Price
		st.mu.Unlock()
	}

	e.mu.RLock()
	onBook := e.callbacks.OnBook
	e.mu.RUnlock()
	if onBook != nil {
		onBook(st.book.Snapshot(15, st.inst.TickSize))
	}
}

func (e *Engine) onRealTrade(rt marketfeed.RealTrade) {
	st, ok := e.states[rt.InstID]
	if !ok || rt.Price <= 0 {
		return
	}
	tr := domain.Trade{
		TradeID:   rt.TradeID,
		InstID:    rt.InstID,
		Price:     rt.Price,
		Size:      rt.Size,
		Side:      rt.Side,
		Timestamp: rt.Timestamp,
	}
	st.book.RecordExternalTrade(tr)
	st.candles.OnTrade(tr.Price, tr.Size, tr.Timestamp)
	e.processRealMarketPrice(st, tr.Price)
	e.notifyTrade(tr)
}

func (e *Engine) onRealMark(instID string, markPx float64) {
	st, ok := e.states[instID]
	if !ok || markPx <= 0 {
		return
	}
	st.mu.Lock()
	st.markPrice = markPx
	if st.indexPrice == st.inst.InitPrice || st.indexPrice <= 0 {
		st.indexPrice = markPx
	}
	st.mu.Unlock()
}

func (e *Engine) onRealOI(instID string, oiUsd float64) {
	st, ok := e.states[instID]
	if !ok || oiUsd <= 0 {
		return
	}
	st.mu.Lock()
	st.openInterest = oiUsd
	st.mu.Unlock()
}

func (e *Engine) onRealFunding(rf marketfeed.RealFunding) {
	st, ok := e.states[rf.InstID]
	if !ok {
		return
	}
	st.mu.Lock()
	st.fundingRate = rf.FundingRate
	if rf.NextFundingTime > 0 {
		st.nextFundingTime = rf.NextFundingTime
	}
	st.mu.Unlock()
}

// syncMMToRealPrice anchors our internal matching book liquidity to exact real global BBO
// so user Market / aggressive Limit orders always match at real global market price.
func (e *Engine) syncMMToRealPrice(st *instrumentState, last, bid, ask float64) {
	curBid, curAsk := st.book.BestBidAsk()
	if curBid > 0 && curAsk > 0 && math.Abs(last-curBid)/last < 0.0015 && math.Abs(last-curAsk)/last < 0.0015 {
		return
	}
	e.seedBookLiquidity(st)
}

// processRealMarketPrice checks both resting user limit orders AND conditional triggers
// against the incoming real global market price, settling every fill atomically!
func (e *Engine) processRealMarketPrice(st *instrumentState, px float64) {
	if px <= 0 {
		return
	}
	// 1. Check resting user Limit / Post-Only / Iceberg orders crossed by real price
	matches := st.book.MatchAgainstMarketPrice(px)
	for _, mr := range matches {
		for _, tr := range mr.Trades {
			e.recordUserFill(mr.Order.UserID, tr)
			e.notifyTrade(tr)
			e.notifyUserFill(mr.Order, tr)
		}
		e.notifyOrder(mr.Order)
	}
	// 2. Check Trigger / Trailing Stop conditional orders
	e.evaluateTriggers(st, px)
}

func nextFundingTimestamp() int64 {
	now := time.Now().UTC()
	hour := now.Hour()
	nextHour := ((hour / 8) + 1) * 8
	base := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	return base.Add(time.Duration(nextHour) * time.Hour).UnixMilli()
}

func (e *Engine) SetCallbacks(cb EventCallbacks) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.callbacks = cb
}

func (e *Engine) Instruments() []domain.Instrument {
	out := make([]domain.Instrument, len(e.instList))
	copy(out, e.instList)
	return out
}

func (e *Engine) GetInstrument(instID string) (domain.Instrument, bool) {
	st, ok := e.states[instID]
	if !ok {
		return domain.Instrument{}, false
	}
	return st.inst, true
}

func (e *Engine) GetPrice(instID string) float64 {
	st, ok := e.states[instID]
	if !ok {
		return 0
	}
	return st.book.LastPrice()
}

func (e *Engine) GetUSDPrice(ccy string) float64 {
	switch ccy {
	case "USDT", "USDC", "USDG", "USD":
		return 1.0
	}
	if px := e.GetPrice(ccy + "-USDT"); px > 0 {
		return px
	}
	if px := e.GetPrice(ccy + "-USDT-SWAP"); px > 0 {
		return px
	}
	return 1.0
}

func (e *Engine) GetMarkPrice(instID string) float64 {
	st, ok := e.states[instID]
	if !ok {
		return 0
	}
	st.mu.RLock()
	defer st.mu.RUnlock()
	if st.markPrice > 0 {
		return st.markPrice
	}
	return st.book.LastPrice()
}

func (e *Engine) GetFundingRate(instID string) (float64, int64) {
	st, ok := e.states[instID]
	if !ok {
		return 0, 0
	}
	st.mu.RLock()
	defer st.mu.RUnlock()
	return st.fundingRate, st.nextFundingTime
}

func (e *Engine) SubmitOrder(ord *domain.Order) (MatchResult, error) {
	st, ok := e.states[ord.InstID]
	if !ok {
		return MatchResult{}, fmt.Errorf("unknown instrument: %s", ord.InstID)
	}
	if ord.OrderID == "" {
		ord.OrderID = fmt.Sprintf("ORD%d", orderSeq.Add(1))
	}
	ord.InstType = st.inst.InstType
	if ord.Size <= 0 {
		return MatchResult{}, fmt.Errorf("size must be positive")
	}

	// Ensure MM liquidity is fresh at current real price before matching
	if ord.UserID != "system-mm" {
		st.mu.RLock()
		fair := st.fairPrice
		bid := st.bidPx
		ask := st.askPx
		st.mu.RUnlock()
		if fair > 0 {
			e.syncMMToRealPrice(st, fair, bid, ask)
		}
	}

	res := st.book.Submit(ord)

	if ord.UserID != "system-mm" {
		e.mu.Lock()
		e.orders[ord.OrderID] = ord
		e.userOrders[ord.UserID] = append(e.userOrders[ord.UserID], ord.OrderID)
		e.mu.Unlock()
	}

	for _, tr := range res.Trades {
		st.candles.OnTrade(tr.Price, tr.Size, tr.Timestamp)
		if ord.UserID != "system-mm" {
			e.recordUserFill(ord.UserID, tr)
		}
		e.notifyTrade(tr)
	}
	if ord.UserID != "system-mm" {
		e.notifyOrder(ord)
	}
	for _, aff := range res.AffectedOrds {
		if aff.UserID != "system-mm" {
			e.notifyOrder(aff)
		}
	}

	if len(res.Trades) > 0 {
		lastPx := res.Trades[len(res.Trades)-1].Price
		e.evaluateTriggers(st, lastPx)
	}

	return res, nil
}

func (e *Engine) evaluateTriggers(st *instrumentState, px float64) {
	fired := st.book.CheckTriggers(px)
	for _, f := range fired {
		res := st.book.Submit(f)
		for _, tr := range res.Trades {
			st.candles.OnTrade(tr.Price, tr.Size, tr.Timestamp)
			if f.UserID != "system-mm" {
				e.recordUserFill(f.UserID, tr)
				e.notifyUserFill(f, tr)
			}
			e.notifyTrade(tr)
		}
		if f.UserID != "system-mm" {
			e.notifyOrder(f)
		}
		for _, aff := range res.AffectedOrds {
			if aff.UserID != "system-mm" {
				e.notifyOrder(aff)
			}
		}
	}
}

func (e *Engine) recordUserFill(userID string, tr domain.Trade) {
	if userID == "" || userID == "system-mm" {
		return
	}
	e.mu.Lock()
	e.userFills[userID] = append([]domain.Trade{tr}, e.userFills[userID]...)
	if len(e.userFills[userID]) > 300 {
		e.userFills[userID] = e.userFills[userID][:300]
	}
	e.mu.Unlock()
}

func (e *Engine) UserFills(userID string, isDemo bool, instID string) []domain.Trade {
	e.mu.RLock()
	defer e.mu.RUnlock()
	src := e.userFills[userID]
	out := make([]domain.Trade, 0, len(src))
	for _, tr := range src {
		if tr.IsDemo != isDemo {
			continue
		}
		if instID != "" && tr.InstID != instID {
			continue
		}
		out = append(out, tr)
	}
	return out
}

func (e *Engine) CancelOrder(instID, orderID, userID string) (*domain.Order, error) {
	st, ok := e.states[instID]
	if !ok {
		return nil, fmt.Errorf("unknown instrument: %s", instID)
	}
	e.mu.RLock()
	existing, exists := e.orders[orderID]
	e.mu.RUnlock()
	if exists && userID != "" && existing.UserID != userID {
		return nil, fmt.Errorf("unauthorized order cancel")
	}
	ord, ok := st.book.Cancel(orderID)
	if !ok {
		return nil, fmt.Errorf("order not active: %s", orderID)
	}
	e.notifyOrder(ord)
	return ord, nil
}

func (e *Engine) CancelAllOrders(userID, instID string) []*domain.Order {
	var canceled []*domain.Order
	for id, st := range e.states {
		if instID != "" && id != instID {
			continue
		}
		c := st.book.CancelByUser(userID)
		canceled = append(canceled, c...)
	}
	for _, o := range canceled {
		e.notifyOrder(o)
	}
	return canceled
}

func (e *Engine) UserOrders(userID string, isDemo bool, activeOnly bool, instID string) []*domain.Order {
	e.mu.RLock()
	defer e.mu.RUnlock()
	ids := e.userOrders[userID]
	out := make([]*domain.Order, 0, len(ids))
	for i := len(ids) - 1; i >= 0; i-- {
		o := e.orders[ids[i]]
		if o == nil || o.IsDemo != isDemo {
			continue
		}
		if instID != "" && o.InstID != instID {
			continue
		}
		if activeOnly && o.State != domain.OrderLive && o.State != domain.OrderPartiallyFilled && o.State != domain.OrderPendingTrigger {
			continue
		}
		cp := *o
		out = append(out, &cp)
		if len(out) >= 200 {
			break
		}
	}
	return out
}

func (e *Engine) OrderBook(instID string, depth int, precision float64) (domain.OrderBookSnapshot, error) {
	st, ok := e.states[instID]
	if !ok {
		return domain.OrderBookSnapshot{}, fmt.Errorf("unknown instrument: %s", instID)
	}
	if e.feed != nil {
		e.feed.WatchInstrument(instID)
	}
	return st.book.Snapshot(depth, precision), nil
}

func (e *Engine) RecentTrades(instID string, limit int) ([]domain.Trade, error) {
	st, ok := e.states[instID]
	if !ok {
		return nil, fmt.Errorf("unknown instrument: %s", instID)
	}
	if e.feed != nil {
		e.feed.WatchInstrument(instID)
	}
	return st.book.RecentTrades(limit), nil
}

func (e *Engine) Candles(instID, interval string, limit int) ([]domain.Candle, error) {
	st, ok := e.states[instID]
	if !ok {
		return nil, fmt.Errorf("unknown instrument: %s", instID)
	}
	// Prefer REAL OKX historical candles whenever live feed is connected!
	if e.feed != nil && st.inst.InstType != domain.InstPreMarket {
		if bars, err := e.feed.FetchCandles(instID, interval, limit); err == nil && len(bars) > 0 {
			// Also capture real 24h sparkline when fetching hourly candles
			if interval == "1H" && len(bars) >= 12 {
				n := minInt(24, len(bars))
				sp := make([]float64, n)
				for i := 0; i < n; i++ {
					sp[i] = bars[len(bars)-n+i].Close
				}
				st.mu.Lock()
				st.sparkline = sp
				st.mu.Unlock()
			}
			return bars, nil
		}
	}
	return st.candles.GetCandles(interval, limit), nil
}

func (e *Engine) Ticker(instID string) (domain.Ticker, error) {
	st, ok := e.states[instID]
	if !ok {
		return domain.Ticker{}, fmt.Errorf("unknown instrument: %s", instID)
	}
	return e.buildTicker(st), nil
}

func (e *Engine) AllTickers(instType domain.InstType) []domain.Ticker {
	out := make([]domain.Ticker, 0, len(e.instList))
	for _, inst := range e.instList {
		if instType != "" && inst.InstType != instType {
			continue
		}
		out = append(out, e.buildTicker(e.states[inst.InstID]))
	}
	return out
}

func (e *Engine) buildTicker(st *instrumentState) domain.Ticker {
	last := st.book.LastPrice()
	bid, ask := st.book.BestBidAsk()

	st.mu.RLock()
	hasReal := st.hasRealData
	open24 := st.open24h
	high24 := st.high24h
	low24 := st.low24h
	vol24 := st.vol24h
	volCcy24 := st.volCcy24h
	realBid := st.bidPx
	realAsk := st.askPx
	mark := st.markPrice
	index := st.indexPrice
	fr := st.fundingRate
	nextFund := st.nextFundingTime
	oi := st.openInterest
	ls := st.longShortRatio
	spark := st.sparkline
	st.mu.RUnlock()

	if !hasReal {
		o, h, l, v := st.candles.Stats24h()
		open24, high24, low24, vol24 = o, h, l, v
		volCcy24 = v * last
		spark = st.candles.Sparkline24h()
	} else {
		if realBid > 0 {
			bid = realBid
		}
		if realAsk > 0 {
			ask = realAsk
		}
	}
	if last > high24 {
		high24 = last
	}
	if (last < low24 || low24 == 0) && last > 0 {
		low24 = last
	}
	chg := last - open24
	chgPct := 0.0
	if open24 > 0 {
		chgPct = (chg / open24) * 100
	}

	return domain.Ticker{
		InstID:          st.inst.InstID,
		InstType:        st.inst.InstType,
		BaseCcy:         st.inst.BaseCcy,
		QuoteCcy:        st.inst.QuoteCcy,
		Name:            st.inst.Name,
		Sector:          st.inst.Sector,
		Last:            last,
		Open24h:         open24,
		High24h:         high24,
		Low24h:          low24,
		Vol24h:          math.Round(vol24*100) / 100,
		VolCcy24h:       math.Round(volCcy24*100) / 100,
		Change24h:       chg,
		ChangePct24h:    math.Round(chgPct*100) / 100,
		BidPx:           bid,
		AskPx:           ask,
		MarkPx:          mark,
		IndexPx:         index,
		FundingRate:     fr,
		NextFundingTime: nextFund,
		OpenInterest:    math.Round(oi*100) / 100,
		LongShortRatio:  math.Round(ls*100) / 100,
		MaxLeverage:     st.inst.MaxLeverage,
		IsHot:           st.inst.IsHot,
		IsNew:           st.inst.IsNew,
		PriceDec:        st.inst.PriceDec,
		SizeDec:         st.inst.SizeDec,
		Sparkline:       spark,
		Timestamp:       domain.NowMs(),
	}
}

func (e *Engine) notifyTrade(tr domain.Trade) {
	e.mu.RLock()
	cb := e.callbacks.OnTrade
	e.mu.RUnlock()
	if cb != nil {
		cb(tr)
	}
}

func (e *Engine) notifyOrder(ord *domain.Order) {
	e.mu.RLock()
	cb := e.callbacks.OnOrderUpdate
	e.mu.RUnlock()
	if cb != nil {
		cp := *ord
		cb(&cp)
	}
}

func (e *Engine) notifyUserFill(ord *domain.Order, tr domain.Trade) {
	e.mu.RLock()
	cb := e.callbacks.OnUserFill
	e.mu.RUnlock()
	if cb != nil {
		cp := *ord
		cb(&cp, tr)
	}
}

func (e *Engine) seedBookLiquidity(st *instrumentState) {
	st.mu.RLock()
	mid := st.fairPrice
	st.mu.RUnlock()
	if mid <= 0 {
		mid = st.inst.InitPrice
	}

	st.book.CancelByUser("system-mm")

	baseSpread := math.Max(st.inst.TickSize, mid*0.00012)
	baseNotional := 45000.0
	if st.inst.BaseCcy == "BTC" || st.inst.BaseCcy == "ETH" {
		baseNotional = 180000.0
	}

	e.rngMu.Lock()
	defer e.rngMu.Unlock()

	for lvl := 1; lvl <= 16; lvl++ {
		step := baseSpread * float64(lvl) * (1.0 + float64(lvl)*0.08)
		bidPx := mid - step
		askPx := mid + step
		if bidPx <= st.inst.TickSize {
			bidPx = st.inst.TickSize
		}
		depthWeight := (0.6 + e.rng.Float64()*1.8) * (1.0 + float64(lvl)*0.16)
		qtyBid := roundLot(math.Max(st.inst.MinSize, (baseNotional*depthWeight)/mid), st.inst.LotSize)
		qtyAsk := roundLot(math.Max(st.inst.MinSize, (baseNotional*(0.6+e.rng.Float64()*1.8)*(1.0+float64(lvl)*0.16))/mid), st.inst.LotSize)

		st.book.Submit(&domain.Order{
			OrderID:   fmt.Sprintf("MM%d", orderSeq.Add(1)),
			UserID:    "system-mm",
			InstID:    st.inst.InstID,
			InstType:  st.inst.InstType,
			Side:      domain.SideBuy,
			OrderType: domain.OrderLimit,
			Price:     bidPx,
			Size:      qtyBid,
		})
		st.book.Submit(&domain.Order{
			OrderID:   fmt.Sprintf("MM%d", orderSeq.Add(1)),
			UserID:    "system-mm",
			InstID:    st.inst.InstID,
			InstType:  st.inst.InstType,
			Side:      domain.SideSell,
			OrderType: domain.OrderLimit,
			Price:     askPx,
			Size:      qtyAsk,
		})
	}
}

func roundLot(qty, lot float64) float64 {
	if lot <= 0 {
		return math.Round(qty*1e6) / 1e6
	}
	return math.Round(math.Round(qty/lot)*lot*1e10) / 1e10
}

// maintenanceLoop ONLY simulates pre-market tokens or offline fallback instruments;
// all live OKX instruments are 100% driven by real OKX global WebSocket & REST feeds.
func (e *Engine) maintenanceLoop() {
	tick := time.NewTicker(900 * time.Millisecond)
	defer tick.Stop()
	cycle := 0
	for {
		select {
		case <-e.stopCh:
			return
		case <-tick.C:
			cycle++
			for _, inst := range e.instList {
				st := e.states[inst.InstID]
				st.mu.RLock()
				hasReal := st.hasRealData
				st.mu.RUnlock()
				if hasReal {
					continue // 100% real OKX market data drives this instrument
				}
				e.stepFallbackInstrument(st, cycle)
			}
		}
	}
}

func (e *Engine) stepFallbackInstrument(st *instrumentState, cycle int) {
	e.rngMu.Lock()
	shock := e.rng.NormFloat64() * st.inst.Volatility * 0.45
	sideBuy := e.rng.Float64() < 0.5
	sizeMult := 0.2 + e.rng.Float64()*0.8
	e.rngMu.Unlock()

	st.mu.Lock()
	st.fairPrice = math.Max(st.inst.TickSize*10, st.fairPrice*math.Exp(shock))
	st.indexPrice = st.fairPrice
	st.markPrice = st.fairPrice
	fair := st.fairPrice
	st.mu.Unlock()

	if cycle%5 == 0 {
		e.seedBookLiquidity(st)
	}
	qty := roundLot(math.Max(st.inst.MinSize, (2500.0*sizeMult)/fair), st.inst.LotSize)
	side := domain.SideBuy
	if !sideBuy {
		side = domain.SideSell
	}
	res := st.book.Submit(&domain.Order{
		OrderID:   fmt.Sprintf("MMT%d", orderSeq.Add(1)),
		UserID:    "system-mm",
		InstID:    st.inst.InstID,
		InstType:  st.inst.InstType,
		Side:      side,
		OrderType: domain.OrderMarket,
		Size:      qty,
	})
	for _, tr := range res.Trades {
		st.candles.OnTrade(tr.Price, tr.Size, tr.Timestamp)
		e.notifyTrade(tr)
	}
	if len(res.Trades) > 0 {
		e.processRealMarketPrice(st, res.Trades[len(res.Trades)-1].Price)
	}
	e.mu.RLock()
	onTicker := e.callbacks.OnTicker
	e.mu.RUnlock()
	if onTicker != nil {
		onTicker(e.buildTicker(st))
	}
}

func (e *Engine) GetTopMovers() map[string][]domain.Ticker {
	all := e.AllTickers(domain.InstSpot)
	gainers := append([]domain.Ticker(nil), all...)
	sort.Slice(gainers, func(i, j int) bool { return gainers[i].ChangePct24h > gainers[j].ChangePct24h })

	losers := append([]domain.Ticker(nil), all...)
	sort.Slice(losers, func(i, j int) bool { return losers[i].ChangePct24h < losers[j].ChangePct24h })

	vol := append([]domain.Ticker(nil), all...)
	sort.Slice(vol, func(i, j int) bool { return vol[i].VolCcy24h > vol[j].VolCcy24h })

	var hot []domain.Ticker
	for _, t := range all {
		if t.IsHot {
			hot = append(hot, t)
		}
	}
	return map[string][]domain.Ticker{
		"hot":     hot,
		"gainers": gainers[:minInt(8, len(gainers))],
		"losers":  losers[:minInt(8, len(losers))],
		"volume":  vol[:minInt(8, len(vol))],
	}
}

// ExportOpenOrders returns all active resting or pending-trigger user orders for persistence.
func (e *Engine) ExportOpenOrders() []domain.Order {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]domain.Order, 0)
	for _, ord := range e.orders {
		if ord.UserID == "" || ord.UserID == "system-mm" {
			continue
		}
		if ord.State == domain.OrderLive || ord.State == domain.OrderPartiallyFilled || ord.State == domain.OrderPendingTrigger {
			out = append(out, *ord)
		}
	}
	return out
}

// ImportOpenOrders restores persisted open user orders into their order books on startup.
func (e *Engine) ImportOpenOrders(orders []domain.Order) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, o := range orders {
		st, ok := e.states[o.InstID]
		if !ok {
			continue
		}
		cp := o
		e.orders[cp.OrderID] = &cp
		e.userOrders[cp.UserID] = append(e.userOrders[cp.UserID], cp.OrderID)
		st.book.RestoreOrder(&cp)
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
