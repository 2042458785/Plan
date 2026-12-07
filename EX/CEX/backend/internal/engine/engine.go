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
)

var orderSeq atomic.Uint64

type EventCallbacks struct {
	OnTrade       func(tr domain.Trade)
	OnOrderUpdate func(ord *domain.Order)
	OnTicker      func(t domain.Ticker)
	OnBook        func(snap domain.OrderBookSnapshot)
}

type instrumentState struct {
	inst            domain.Instrument
	book            *OrderBook
	candles         *CandleStore
	fairPrice       float64
	indexPrice      float64
	markPrice       float64
	fundingRate     float64
	nextFundingTime int64
	openInterest    float64
	longShortRatio  float64
	mu              sync.RWMutex
}

// Engine coordinates all instrument order books, candle aggregation, conditional
// trigger evaluation, order lifecycle tracking, and institutional liquidity market making.
type Engine struct {
	mu          sync.RWMutex
	states      map[string]*instrumentState
	instList    []domain.Instrument
	orders      map[string]*domain.Order
	userOrders  map[string][]string // userID -> orderIDs
	callbacks   EventCallbacks
	stopCh      chan struct{}
	running     atomic.Bool
	rng         *rand.Rand
	rngMu       sync.Mutex
}

func NewEngine(instruments []domain.Instrument) *Engine {
	e := &Engine{
		states:     make(map[string]*instrumentState, len(instruments)),
		instList:   make([]domain.Instrument, len(instruments)),
		orders:     make(map[string]*domain.Order),
		userOrders: make(map[string][]string),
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
			oi = (55_000_000 + float64((idx*173)%450)*1_000_000) / math.Max(inst.InitPrice, 0.00001)
			fr = 0.0001 + float64((idx%7)-3)*0.00003
		}
		st := &instrumentState{
			inst:            inst,
			book:            ob,
			candles:         cs,
			fairPrice:       inst.InitPrice,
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
	return e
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

func (e *Engine) Start() {
	if !e.running.CompareAndSwap(false, true) {
		return
	}
	go e.marketMakerLoop()
}

func (e *Engine) Stop() {
	if e.running.CompareAndSwap(true, false) {
		close(e.stopCh)
	}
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
	return st.markPrice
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

	res := st.book.Submit(ord)

	if ord.UserID != "system-mm" {
		e.mu.Lock()
		e.orders[ord.OrderID] = ord
		e.userOrders[ord.UserID] = append(e.userOrders[ord.UserID], ord.OrderID)
		e.mu.Unlock()
	}

	// Process trade side-effects
	for _, tr := range res.Trades {
		st.candles.OnTrade(tr.Price, tr.Size, tr.Timestamp)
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

	// Evaluate conditional triggers if price moved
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
	return st.book.Snapshot(depth, precision), nil
}

func (e *Engine) RecentTrades(instID string, limit int) ([]domain.Trade, error) {
	st, ok := e.states[instID]
	if !ok {
		return nil, fmt.Errorf("unknown instrument: %s", instID)
	}
	return st.book.RecentTrades(limit), nil
}

func (e *Engine) Candles(instID, interval string, limit int) ([]domain.Candle, error) {
	st, ok := e.states[instID]
	if !ok {
		return nil, fmt.Errorf("unknown instrument: %s", instID)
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
	open24, high24, low24, vol24 := st.candles.Stats24h()
	last := st.book.LastPrice()
	bid, ask := st.book.BestBidAsk()
	if last > high24 {
		high24 = last
	}
	if last < low24 && last > 0 {
		low24 = last
	}
	chg := last - open24
	chgPct := 0.0
	if open24 > 0 {
		chgPct = (chg / open24) * 100
	}
	st.mu.RLock()
	mark := st.markPrice
	index := st.indexPrice
	fr := st.fundingRate
	nextFund := st.nextFundingTime
	oi := st.openInterest
	ls := st.longShortRatio
	st.mu.RUnlock()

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
		VolCcy24h:       math.Round(vol24*last*100) / 100,
		Change24h:       chg,
		ChangePct24h:    math.Round(chgPct*100) / 100,
		BidPx:           bid,
		AskPx:           ask,
		MarkPx:          mark,
		IndexPx:         index,
		FundingRate:     fr,
		NextFundingTime: nextFund,
		OpenInterest:    math.Round(oi*last*100) / 100,
		LongShortRatio:  math.Round(ls*100) / 100,
		MaxLeverage:     st.inst.MaxLeverage,
		IsHot:           st.inst.IsHot,
		IsNew:           st.inst.IsNew,
		PriceDec:        st.inst.PriceDec,
		SizeDec:         st.inst.SizeDec,
		Sparkline:       st.candles.Sparkline24h(),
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

func (e *Engine) seedBookLiquidity(st *instrumentState) {
	st.mu.RLock()
	mid := st.fairPrice
	st.mu.RUnlock()
	if mid <= 0 {
		mid = st.inst.InitPrice
	}

	st.book.CancelByUser("system-mm")

	// Build 18 rich levels on each side around fairPrice
	baseSpread := math.Max(st.inst.TickSize, mid*0.00012)
	baseNotional := 45000.0
	if st.inst.BaseCcy == "BTC" || st.inst.BaseCcy == "ETH" {
		baseNotional = 180000.0
	}

	e.rngMu.Lock()
	defer e.rngMu.Unlock()

	for lvl := 1; lvl <= 18; lvl++ {
		step := baseSpread * float64(lvl) * (1.0 + float64(lvl)*0.08)
		bidPx := mid - step
		askPx := mid + step
		if bidPx <= st.inst.TickSize {
			bidPx = st.inst.TickSize
		}
		depthWeight := (0.6 + e.rng.Float64()*1.9) * (1.0 + float64(lvl)*0.18)
		qtyBid := math.Max(st.inst.MinSize, (baseNotional*depthWeight)/mid)
		qtyAsk := math.Max(st.inst.MinSize, (baseNotional*(0.6+e.rng.Float64()*1.9)*(1.0+float64(lvl)*0.18))/mid)

		qtyBid = roundLot(qtyBid, st.inst.LotSize)
		qtyAsk = roundLot(qtyAsk, st.inst.LotSize)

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

// marketMakerLoop drives realistic correlated price discovery, book replenishment,
// organic trade tape, funding rate updates, and WebSocket push callbacks.
func (e *Engine) marketMakerLoop() {
	tick := time.NewTicker(450 * time.Millisecond)
	defer tick.Stop()

	cycle := 0
	for {
		select {
		case <-e.stopCh:
			return
		case <-tick.C:
			cycle++
			e.stepMarket(cycle)
		}
	}
}

func (e *Engine) stepMarket(cycle int) {
	// Common macro BTC factor for realistic cross-asset correlation
	e.rngMu.Lock()
	btcShock := e.rng.NormFloat64() * 0.00028
	e.rngMu.Unlock()

	// Update spot instruments first so derivatives track their index smoothly
	spotPrices := make(map[string]float64, 24)
	for _, inst := range e.instList {
		if inst.InstType != domain.InstSpot {
			continue
		}
		st := e.states[inst.InstID]
		e.rngMu.Lock()
		idio := e.rng.NormFloat64() * inst.Volatility * 0.55
		shouldTrade := e.rng.Float64() < 0.72 || inst.IsHot
		sideBuy := e.rng.Float64() < 0.5
		sizeMult := 0.12 + e.rng.Float64()*0.95
		e.rngMu.Unlock()

		st.mu.Lock()
		meanRev := (inst.InitPrice - st.fairPrice) / inst.InitPrice * 0.0005
		beta := 0.65
		if inst.BaseCcy == "BTC" {
			beta = 1.0
		}
		st.fairPrice = math.Max(inst.TickSize*10, st.fairPrice*math.Exp(btcShock*beta+idio+meanRev))
		st.indexPrice = st.fairPrice
		st.markPrice = st.fairPrice
		fair := st.fairPrice
		st.mu.Unlock()

		spotPrices[inst.BaseCcy] = fair
		e.refreshAndTrade(st, fair, shouldTrade, sideBuy, sizeMult, cycle)
	}

	// Update swaps, delivery futures, and pre-market contracts anchored to spot index
	for _, inst := range e.instList {
		if inst.InstType == domain.InstSpot {
			continue
		}
		st := e.states[inst.InstID]
		e.rngMu.Lock()
		basisNoise := e.rng.NormFloat64() * inst.Volatility * 0.25
		shouldTrade := e.rng.Float64() < 0.78 || inst.IsHot
		sideBuy := e.rng.Float64() < 0.5
		sizeMult := 0.15 + e.rng.Float64()*1.1
		e.rngMu.Unlock()

		st.mu.Lock()
		if spotPx, ok := spotPrices[inst.BaseCcy]; ok && spotPx > 0 {
			st.indexPrice = spotPx
			premium := 0.0004
			if inst.InstType == domain.InstFutures {
				premium = 0.0095 // quarterly futures contango basis
			}
			target := spotPx * (1 + premium)
			st.fairPrice = st.fairPrice*0.7 + target*0.3 + st.fairPrice*basisNoise
		} else {
			st.fairPrice = math.Max(inst.TickSize*10, st.fairPrice*math.Exp(btcShock*0.5+basisNoise))
			st.indexPrice = st.fairPrice
		}
		st.markPrice = st.indexPrice*0.5 + st.fairPrice*0.5
		// OKX funding rate formula: clamp(premiumIndex + clamp(interestRate - premiumIndex, -0.05%, 0.05%))
		if st.indexPrice > 0 {
			premIdx := (st.fairPrice - st.indexPrice) / st.indexPrice
			fr := premIdx*0.25 + 0.0001
			if fr > 0.00375 {
				fr = 0.00375
			} else if fr < -0.00375 {
				fr = -0.00375
			}
			st.fundingRate = math.Round(fr*1e6) / 1e6
		}
		st.nextFundingTime = nextFundingTimestamp()
		fair := st.fairPrice
		st.mu.Unlock()

		e.refreshAndTrade(st, fair, shouldTrade, sideBuy, sizeMult, cycle)
	}
}

func (e *Engine) refreshAndTrade(st *instrumentState, fair float64, shouldTrade, sideBuy bool, sizeMult float64, cycle int) {
	// Refresh resting MM depth periodically or if fair price drifted past top-of-book
	bid, ask := st.book.BestBidAsk()
	needRefresh := bid == 0 || ask == 0 || fair <= bid || fair >= ask || cycle%6 == 0
	if needRefresh {
		e.seedBookLiquidity(st)
	}

	if shouldTrade {
		notional := 2500.0 * sizeMult
		if st.inst.BaseCcy == "BTC" || st.inst.BaseCcy == "ETH" {
			notional = 18000.0 * sizeMult
		}
		qty := roundLot(math.Max(st.inst.MinSize, notional/fair), st.inst.LotSize)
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
			e.evaluateTriggers(st, res.Trades[len(res.Trades)-1].Price)
		}
	}

	// Emit real-time book & ticker updates
	e.mu.RLock()
	onTicker := e.callbacks.OnTicker
	onBook := e.callbacks.OnBook
	e.mu.RUnlock()

	if onTicker != nil && (st.inst.IsHot || cycle%2 == 0) {
		onTicker(e.buildTicker(st))
	}
	if onBook != nil && (st.inst.IsHot || cycle%3 == 0) {
		onBook(st.book.Snapshot(15, st.inst.TickSize))
	}
}

// GetTopMovers returns hot, gainers, losers, and top volume tickers sorted cleanly.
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

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
