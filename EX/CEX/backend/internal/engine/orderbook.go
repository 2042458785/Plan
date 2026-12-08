package engine

import (
	"fmt"
	"math"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/ddy/cex-backend/internal/domain"
)

var tradeSeq atomic.Uint64

type orderQueue struct {
	price  float64
	orders []*domain.Order
	volume float64
}

// OrderBook implements a lock-protected Price-Time Priority (FIFO) matching engine
// supporting Limit, Market, Post-Only, IOC, FOK, Iceberg, Trigger, and Trailing Stop orders
// with Self-Trade Prevention (STP).
type OrderBook struct {
	mu         sync.RWMutex
	inst       domain.Instrument
	bids       map[int64]*orderQueue // key = priceTicks
	asks       map[int64]*orderQueue
	bidPrices  []int64 // descending
	askPrices  []int64 // ascending
	orderIndex map[string]*domain.Order
	triggers   map[string]*domain.Order // conditional trigger / trailing stop orders
	extBids    []domain.PriceLevel      // live external L2 market depth (OKX global)
	extAsks    []domain.PriceLevel
	lastPrice  float64
	trades     []domain.Trade // ring buffer of last 200 trades
}

func NewOrderBook(inst domain.Instrument) *OrderBook {
	return &OrderBook{
		inst:       inst,
		bids:       make(map[int64]*orderQueue),
		asks:       make(map[int64]*orderQueue),
		orderIndex: make(map[string]*domain.Order),
		triggers:   make(map[string]*domain.Order),
		lastPrice:  inst.InitPrice,
		trades:     make([]domain.Trade, 0, 200),
	}
}

func (ob *OrderBook) priceToTicks(px float64) int64 {
	if ob.inst.TickSize <= 0 {
		return int64(math.Round(px * 1e8))
	}
	return int64(math.Round(px / ob.inst.TickSize))
}

func (ob *OrderBook) ticksToPrice(ticks int64) float64 {
	return math.Round(float64(ticks)*ob.inst.TickSize*1e10) / 1e10
}

type MatchResult struct {
	Order        *domain.Order
	Trades       []domain.Trade
	AffectedOrds []*domain.Order
	Rejected     bool
	RejectReason string
}

// RestoreOrder re-inserts a persisted open or pending-trigger user order on startup
// without triggering immediate matching against the initial seed book.
func (ob *OrderBook) RestoreOrder(ord *domain.Order) {
	ob.mu.Lock()
	defer ob.mu.Unlock()
	if ord.State == domain.OrderPendingTrigger || ord.OrderType == domain.OrderTrigger || ord.OrderType == domain.OrderTrailingStop {
		ob.triggers[ord.OrderID] = ord
		return
	}
	ob.addRestingLocked(ord)
}

// Submit inserts or matches an order against the book atomically.
func (ob *OrderBook) Submit(ord *domain.Order) MatchResult {
	ob.mu.Lock()
	defer ob.mu.Unlock()

	now := domain.NowMs()
	if ord.CreatedAt == 0 {
		ord.CreatedAt = now
	}
	ord.UpdatedAt = now

	// Conditional order handling: Trigger / Trailing Stop
	if ord.OrderType == domain.OrderTrigger || ord.OrderType == domain.OrderTrailingStop {
		ord.State = domain.OrderPendingTrigger
		if ord.OrderType == domain.OrderTrailingStop {
			ord.CallbackAnchor = ob.lastPrice
		}
		ob.triggers[ord.OrderID] = ord
		return MatchResult{Order: ord}
	}

	// Normalize price to instrument tick size for priced orders
	if ord.OrderType != domain.OrderMarket {
		ord.Price = ob.ticksToPrice(ob.priceToTicks(ord.Price))
		if ord.Price <= 0 {
			ord.State = domain.OrderCanceled
			return MatchResult{Order: ord, Rejected: true, RejectReason: "invalid price"}
		}
	}

	// Iceberg slicing: keep visible slice on book, store hidden remainder
	if ord.OrderType == domain.OrderIceberg && ord.VisibleSize > 0 && ord.VisibleSize < ord.Size {
		ord.HiddenRemain = ord.Size - ord.VisibleSize
		ord.Size = ord.VisibleSize
	}

	// Post-Only check: reject immediately if order would cross the spread
	if ord.OrderType == domain.OrderPostOnly {
		if ob.wouldCrossLocked(ord) {
			ord.State = domain.OrderCanceled
			return MatchResult{Order: ord, Rejected: true, RejectReason: "post_only would take liquidity"}
		}
	}

	// FOK pre-check: ensure entire quantity can be filled at or better than limit price
	if ord.OrderType == domain.OrderFOK {
		if !ob.canFillAllLocked(ord) {
			ord.State = domain.OrderCanceled
			return MatchResult{Order: ord, Rejected: true, RejectReason: "fok insufficient liquidity"}
		}
	}

	res := ob.matchLocked(ord, now)
	return res
}

func (ob *OrderBook) wouldCrossLocked(ord *domain.Order) bool {
	ordTicks := ob.priceToTicks(ord.Price)
	if ord.Side == domain.SideBuy {
		if len(ob.askPrices) > 0 && ordTicks >= ob.askPrices[0] {
			return true
		}
	} else {
		if len(ob.bidPrices) > 0 && ordTicks <= ob.bidPrices[0] {
			return true
		}
	}
	return false
}

func (ob *OrderBook) canFillAllLocked(ord *domain.Order) bool {
	need := ord.Remaining()
	ordTicks := ob.priceToTicks(ord.Price)
	var avail float64
	if ord.Side == domain.SideBuy {
		for _, pt := range ob.askPrices {
			if ord.OrderType != domain.OrderMarket && pt > ordTicks {
				break
			}
			for _, m := range ob.asks[pt].orders {
				if m.UserID != ord.UserID {
					avail += m.Remaining()
				}
			}
			if avail >= need-1e-12 {
				return true
			}
		}
	} else {
		for _, pt := range ob.bidPrices {
			if ord.OrderType != domain.OrderMarket && pt < ordTicks {
				break
			}
			for _, m := range ob.bids[pt].orders {
				if m.UserID != ord.UserID {
					avail += m.Remaining()
				}
			}
			if avail >= need-1e-12 {
				return true
			}
		}
	}
	return false
}

func (ob *OrderBook) matchLocked(ord *domain.Order, now int64) MatchResult {
	res := MatchResult{Order: ord}
	ordTicks := ob.priceToTicks(ord.Price)

	for ord.Remaining() > 1e-12 {
		var oppPrices *[]int64
		var oppMap map[int64]*orderQueue
		if ord.Side == domain.SideBuy {
			oppPrices = &ob.askPrices
			oppMap = ob.asks
		} else {
			oppPrices = &ob.bidPrices
			oppMap = ob.bids
		}
		if len(*oppPrices) == 0 {
			break
		}

		bestTicks := (*oppPrices)[0]
		if ord.OrderType != domain.OrderMarket {
			if ord.Side == domain.SideBuy && bestTicks > ordTicks {
				break
			}
			if ord.Side == domain.SideSell && bestTicks < ordTicks {
				break
			}
		}

		level := oppMap[bestTicks]
		matchedAtLevel := false

		for len(level.orders) > 0 && ord.Remaining() > 1e-12 {
			maker := level.orders[0]

			// Self-Trade Prevention (STP): cancel resting maker order if same user (skip for MM bot)
			if maker.UserID == ord.UserID && ord.UserID != "system-mm" {
				level.orders = level.orders[1:]
				level.volume -= maker.Remaining()
				delete(ob.orderIndex, maker.OrderID)
				maker.State = domain.OrderCanceled
				maker.UpdatedAt = now
				res.AffectedOrds = append(res.AffectedOrds, maker)
				continue
			}

			fillQty := math.Min(ord.Remaining(), maker.Remaining())
			fillPx := level.price

			// Update weighted average fill prices
			ord.AvgFillPrice = (ord.AvgFillPrice*ord.FilledSize + fillPx*fillQty) / (ord.FilledSize + fillQty)
			ord.FilledSize += fillQty
			ord.UpdatedAt = now

			maker.AvgFillPrice = (maker.AvgFillPrice*maker.FilledSize + fillPx*fillQty) / (maker.FilledSize + fillQty)
			maker.FilledSize += fillQty
			maker.UpdatedAt = now

			level.volume -= fillQty
			if level.volume < 1e-12 {
				level.volume = 0
			}

			makerFee := fillQty * fillPx * ob.inst.MakerFee
			takerFee := fillQty * fillPx * ob.inst.TakerFee
			maker.Fee += makerFee
			ord.Fee += takerFee
			maker.FeeCcy = ob.inst.QuoteCcy
			ord.FeeCcy = ob.inst.QuoteCcy

			tr := domain.Trade{
				TradeID:      fmt.Sprintf("T%d", tradeSeq.Add(1)),
				InstID:       ob.inst.InstID,
				Price:        fillPx,
				Size:         fillQty,
				Side:         ord.Side,
				MakerOrderID: maker.OrderID,
				TakerOrderID: ord.OrderID,
				MakerUserID:  maker.UserID,
				TakerUserID:  ord.UserID,
				MakerFee:     makerFee,
				TakerFee:     takerFee,
				IsDemo:       ord.IsDemo,
				Timestamp:    now,
			}
			res.Trades = append(res.Trades, tr)
			ob.lastPrice = fillPx
			ob.recordTradeLocked(tr)
			matchedAtLevel = true

			if maker.Remaining() <= 1e-12 {
				level.orders = level.orders[1:]
				delete(ob.orderIndex, maker.OrderID)
				// Iceberg refill: replenish visible slice at back of queue
				if maker.HiddenRemain > 1e-12 {
					refill := math.Min(maker.VisibleSize, maker.HiddenRemain)
					maker.HiddenRemain -= refill
					maker.Size += refill
					maker.State = domain.OrderPartiallyFilled
					level.orders = append(level.orders, maker)
					level.volume += refill
					ob.orderIndex[maker.OrderID] = maker
				} else {
					maker.State = domain.OrderFilled
				}
			} else {
				maker.State = domain.OrderPartiallyFilled
			}
			res.AffectedOrds = append(res.AffectedOrds, maker)
		}

		if len(level.orders) == 0 {
			delete(oppMap, bestTicks)
			*oppPrices = (*oppPrices)[1:]
		} else if !matchedAtLevel {
			break
		}
	}

	// Determine resting/final state of incoming order
	if ord.Remaining() <= 1e-12 {
		if ord.HiddenRemain > 1e-12 {
			refill := math.Min(ord.VisibleSize, ord.HiddenRemain)
			ord.HiddenRemain -= refill
			ord.Size += refill
			ord.State = domain.OrderPartiallyFilled
			ob.addRestingLocked(ord)
		} else {
			ord.State = domain.OrderFilled
		}
	} else {
		switch ord.OrderType {
		case domain.OrderMarket, domain.OrderIOC, domain.OrderFOK:
			// Cancel unfilled remainder
			if ord.FilledSize > 0 {
				ord.State = domain.OrderFilled
			} else {
				ord.State = domain.OrderCanceled
			}
		default:
			if ord.FilledSize > 0 {
				ord.State = domain.OrderPartiallyFilled
			} else {
				ord.State = domain.OrderLive
			}
			ob.addRestingLocked(ord)
		}
	}

	return res
}

func (ob *OrderBook) addRestingLocked(ord *domain.Order) {
	ticks := ob.priceToTicks(ord.Price)
	px := ob.ticksToPrice(ticks)
	ord.Price = px
	if ord.Side == domain.SideBuy {
		q, exists := ob.bids[ticks]
		if !exists {
			q = &orderQueue{price: px}
			ob.bids[ticks] = q
			ob.bidPrices = append(ob.bidPrices, ticks)
			sort.Slice(ob.bidPrices, func(i, j int) bool { return ob.bidPrices[i] > ob.bidPrices[j] })
		}
		q.orders = append(q.orders, ord)
		q.volume += ord.Remaining()
	} else {
		q, exists := ob.asks[ticks]
		if !exists {
			q = &orderQueue{price: px}
			ob.asks[ticks] = q
			ob.askPrices = append(ob.askPrices, ticks)
			sort.Slice(ob.askPrices, func(i, j int) bool { return ob.askPrices[i] < ob.askPrices[j] })
		}
		q.orders = append(q.orders, ord)
		q.volume += ord.Remaining()
	}
	ob.orderIndex[ord.OrderID] = ord
}

// Cancel removes an active or pending-trigger order from the book.
func (ob *OrderBook) Cancel(orderID string) (*domain.Order, bool) {
	ob.mu.Lock()
	defer ob.mu.Unlock()

	if trig, ok := ob.triggers[orderID]; ok {
		delete(ob.triggers, orderID)
		trig.State = domain.OrderCanceled
		trig.UpdatedAt = domain.NowMs()
		return trig, true
	}

	ord, ok := ob.orderIndex[orderID]
	if !ok {
		return nil, false
	}
	delete(ob.orderIndex, orderID)

	ticks := ob.priceToTicks(ord.Price)
	var m map[int64]*orderQueue
	var prices *[]int64
	if ord.Side == domain.SideBuy {
		m = ob.bids
		prices = &ob.bidPrices
	} else {
		m = ob.asks
		prices = &ob.askPrices
	}

	if q, exists := m[ticks]; exists {
		for i, o := range q.orders {
			if o.OrderID == orderID {
				q.orders = append(q.orders[:i], q.orders[i+1:]...)
				q.volume -= o.Remaining()
				if q.volume < 1e-12 {
					q.volume = 0
				}
				break
			}
		}
		if len(q.orders) == 0 {
			delete(m, ticks)
			for i, pt := range *prices {
				if pt == ticks {
					*prices = append((*prices)[:i], (*prices)[i+1:]...)
					break
				}
			}
		}
	}

	ord.State = domain.OrderCanceled
	ord.UpdatedAt = domain.NowMs()
	return ord, true
}

// CancelByUser cancels all orders belonging to a given user (used by MM refresh & cancel-all).
func (ob *OrderBook) CancelByUser(userID string) []*domain.Order {
	ob.mu.Lock()
	defer ob.mu.Unlock()

	var canceled []*domain.Order
	for id, ord := range ob.orderIndex {
		if ord.UserID == userID {
			delete(ob.orderIndex, id)
			ord.State = domain.OrderCanceled
			ord.UpdatedAt = domain.NowMs()
			canceled = append(canceled, ord)
		}
	}
	if len(canceled) > 0 {
		ob.rebuildSideLocked(ob.bids, &ob.bidPrices, true)
		ob.rebuildSideLocked(ob.asks, &ob.askPrices, false)
	}
	for id, trig := range ob.triggers {
		if trig.UserID == userID {
			delete(ob.triggers, id)
			trig.State = domain.OrderCanceled
			trig.UpdatedAt = domain.NowMs()
			canceled = append(canceled, trig)
		}
	}
	return canceled
}

func (ob *OrderBook) rebuildSideLocked(m map[int64]*orderQueue, prices *[]int64, desc bool) {
	newPrices := make([]int64, 0, len(*prices))
	for pt, q := range m {
		kept := q.orders[:0]
		var vol float64
		for _, o := range q.orders {
			if _, ok := ob.orderIndex[o.OrderID]; ok {
				kept = append(kept, o)
				vol += o.Remaining()
			}
		}
		if len(kept) == 0 {
			delete(m, pt)
		} else {
			q.orders = kept
			q.volume = vol
			newPrices = append(newPrices, pt)
		}
	}
	sort.Slice(newPrices, func(i, j int) bool {
		if desc {
			return newPrices[i] > newPrices[j]
		}
		return newPrices[i] < newPrices[j]
	})
	*prices = newPrices
}

// CheckTriggers evaluates pending conditional & trailing stop orders at the latest market price.
func (ob *OrderBook) CheckTriggers(price float64) []*domain.Order {
	ob.mu.Lock()
	defer ob.mu.Unlock()

	var fired []*domain.Order
	for id, ord := range ob.triggers {
		triggered := false
		if ord.OrderType == domain.OrderTrigger {
			if ord.TriggerDir == "gte" && price >= ord.TriggerPrice {
				triggered = true
			} else if ord.TriggerDir == "lte" && price <= ord.TriggerPrice {
				triggered = true
			}
		} else if ord.OrderType == domain.OrderTrailingStop {
			ratio := ord.CallbackRatio
			if ratio <= 0 {
				ratio = 0.01
			}
			if ord.Side == domain.SideSell {
				if price > ord.CallbackAnchor {
					ord.CallbackAnchor = price
				}
				if price <= ord.CallbackAnchor*(1-ratio) {
					triggered = true
				}
			} else {
				if price < ord.CallbackAnchor || ord.CallbackAnchor == 0 {
					ord.CallbackAnchor = price
				}
				if price >= ord.CallbackAnchor*(1+ratio) {
					triggered = true
				}
			}
		}
		if triggered {
			delete(ob.triggers, id)
			if ord.Price > 0 {
				ord.OrderType = domain.OrderLimit
			} else {
				ord.OrderType = domain.OrderMarket
			}
			fired = append(fired, ord)
		}
	}
	return fired
}

func (ob *OrderBook) recordTradeLocked(tr domain.Trade) {
	ob.trades = append(ob.trades, tr)
	if len(ob.trades) > 200 {
		ob.trades = ob.trades[len(ob.trades)-200:]
	}
}

func (ob *OrderBook) RecentTrades(limit int) []domain.Trade {
	ob.mu.RLock()
	defer ob.mu.RUnlock()
	if limit <= 0 || limit > len(ob.trades) {
		limit = len(ob.trades)
	}
	out := make([]domain.Trade, limit)
	for i := 0; i < limit; i++ {
		out[i] = ob.trades[len(ob.trades)-1-i]
	}
	return out
}

func (ob *OrderBook) BestBidAsk() (float64, float64) {
	ob.mu.RLock()
	defer ob.mu.RUnlock()
	var bid, ask float64
	if len(ob.bidPrices) > 0 {
		bid = ob.bids[ob.bidPrices[0]].price
	}
	if len(ob.askPrices) > 0 {
		ask = ob.asks[ob.askPrices[0]].price
	}
	return bid, ask
}

func (ob *OrderBook) LastPrice() float64 {
	ob.mu.RLock()
	defer ob.mu.RUnlock()
	return ob.lastPrice
}

func (ob *OrderBook) SetLastPrice(px float64) {
	ob.mu.Lock()
	defer ob.mu.Unlock()
	if px > 0 {
		ob.lastPrice = px
	}
}

func (ob *OrderBook) SetExternalBook(bids, asks []domain.PriceLevel) {
	ob.mu.Lock()
	defer ob.mu.Unlock()
	// When fast WS books5 (5 levels) arrives, update top-5 levels while preserving
	// deeper levels (6..25) from REST snapshot so the order book never shrinks to 5 rows!
	if len(bids) > 0 {
		if len(bids) <= 5 && len(ob.extBids) > 5 {
			tail := make([]domain.PriceLevel, 0, len(ob.extBids))
			minTopBid := bids[len(bids)-1].Price
			for _, lv := range ob.extBids {
				if lv.Price < minTopBid {
					tail = append(tail, lv)
				}
			}
			ob.extBids = append(bids, tail...)
		} else {
			ob.extBids = bids
		}
	}
	if len(asks) > 0 {
		if len(asks) <= 5 && len(ob.extAsks) > 5 {
			tail := make([]domain.PriceLevel, 0, len(ob.extAsks))
			maxTopAsk := asks[len(asks)-1].Price
			for _, lv := range ob.extAsks {
				if lv.Price > maxTopAsk {
					tail = append(tail, lv)
				}
			}
			ob.extAsks = append(asks, tail...)
		} else {
			ob.extAsks = asks
		}
	}
}

func (ob *OrderBook) RecordExternalTrade(tr domain.Trade) {
	ob.mu.Lock()
	defer ob.mu.Unlock()
	if tr.Price > 0 {
		ob.lastPrice = tr.Price
	}
	ob.recordTradeLocked(tr)
}

// MatchAgainstMarketPrice fills any resting user Limit / Post-Only / Iceberg orders
// whose limit price is crossed by the real live global market price.
func (ob *OrderBook) MatchAgainstMarketPrice(marketPx float64) []MatchResult {
	if marketPx <= 0 {
		return nil
	}
	ob.mu.Lock()
	defer ob.mu.Unlock()

	now := domain.NowMs()
	var results []MatchResult
	mktTicks := ob.priceToTicks(marketPx)

	// Fill resting user BUYs where bid >= marketPx
	for len(ob.bidPrices) > 0 && ob.bidPrices[0] >= mktTicks {
		pt := ob.bidPrices[0]
		q := ob.bids[pt]
		kept := q.orders[:0]
		var remVol float64
		for _, ord := range q.orders {
			if ord.UserID == "system-mm" {
				kept = append(kept, ord)
				remVol += ord.Remaining()
				continue
			}
			fillQty := ord.Remaining()
			fillPx := math.Min(ord.Price, marketPx)
			ord.AvgFillPrice = (ord.AvgFillPrice*ord.FilledSize + fillPx*fillQty) / (ord.FilledSize + fillQty)
			ord.FilledSize += fillQty
			fee := fillQty * fillPx * ob.inst.MakerFee
			ord.Fee += fee
			ord.FeeCcy = ob.inst.QuoteCcy
			ord.UpdatedAt = now
			delete(ob.orderIndex, ord.OrderID)

			tr := domain.Trade{
				TradeID:      fmt.Sprintf("T%d", tradeSeq.Add(1)),
				InstID:       ob.inst.InstID,
				Price:        fillPx,
				Size:         fillQty,
				Side:         ord.Side,
				MakerOrderID: ord.OrderID,
				TakerOrderID: "GLOBAL-MKT",
				MakerUserID:  ord.UserID,
				TakerUserID:  "global-liquidity",
				MakerFee:     fee,
				TakerFee:     fee,
				IsDemo:       ord.IsDemo,
				Timestamp:    now,
			}
			ob.recordTradeLocked(tr)

			if ord.HiddenRemain > 1e-12 {
				refill := math.Min(ord.VisibleSize, ord.HiddenRemain)
				ord.HiddenRemain -= refill
				ord.Size += refill
				ord.State = domain.OrderPartiallyFilled
				kept = append(kept, ord)
				remVol += refill
				ob.orderIndex[ord.OrderID] = ord
			} else {
				ord.State = domain.OrderFilled
			}
			results = append(results, MatchResult{Order: ord, Trades: []domain.Trade{tr}})
		}
		if len(kept) == 0 {
			delete(ob.bids, pt)
			ob.bidPrices = ob.bidPrices[1:]
		} else {
			q.orders = kept
			q.volume = remVol
			break
		}
	}

	// Fill resting user SELLs where ask <= marketPx
	for len(ob.askPrices) > 0 && ob.askPrices[0] <= mktTicks {
		pt := ob.askPrices[0]
		q := ob.asks[pt]
		kept := q.orders[:0]
		var remVol float64
		for _, ord := range q.orders {
			if ord.UserID == "system-mm" {
				kept = append(kept, ord)
				remVol += ord.Remaining()
				continue
			}
			fillQty := ord.Remaining()
			fillPx := math.Max(ord.Price, marketPx)
			ord.AvgFillPrice = (ord.AvgFillPrice*ord.FilledSize + fillPx*fillQty) / (ord.FilledSize + fillQty)
			ord.FilledSize += fillQty
			fee := fillQty * fillPx * ob.inst.MakerFee
			ord.Fee += fee
			ord.FeeCcy = ob.inst.QuoteCcy
			ord.UpdatedAt = now
			delete(ob.orderIndex, ord.OrderID)

			tr := domain.Trade{
				TradeID:      fmt.Sprintf("T%d", tradeSeq.Add(1)),
				InstID:       ob.inst.InstID,
				Price:        fillPx,
				Size:         fillQty,
				Side:         ord.Side,
				MakerOrderID: ord.OrderID,
				TakerOrderID: "GLOBAL-MKT",
				MakerUserID:  ord.UserID,
				TakerUserID:  "global-liquidity",
				MakerFee:     fee,
				TakerFee:     fee,
				IsDemo:       ord.IsDemo,
				Timestamp:    now,
			}
			ob.recordTradeLocked(tr)

			if ord.HiddenRemain > 1e-12 {
				refill := math.Min(ord.VisibleSize, ord.HiddenRemain)
				ord.HiddenRemain -= refill
				ord.Size += refill
				ord.State = domain.OrderPartiallyFilled
				kept = append(kept, ord)
				remVol += refill
				ob.orderIndex[ord.OrderID] = ord
			} else {
				ord.State = domain.OrderFilled
			}
			results = append(results, MatchResult{Order: ord, Trades: []domain.Trade{tr}})
		}
		if len(kept) == 0 {
			delete(ob.asks, pt)
			ob.askPrices = ob.askPrices[1:]
		} else {
			q.orders = kept
			q.volume = remVol
			break
		}
	}

	return results
}

// Snapshot returns aggregated L2 order book depth up to `depth` levels per side.
func (ob *OrderBook) Snapshot(depth int, precision float64) domain.OrderBookSnapshot {
	ob.mu.RLock()
	defer ob.mu.RUnlock()

	if depth <= 0 {
		depth = 20
	}
	if precision <= 0 {
		precision = ob.inst.TickSize
	}

	bids := aggregateLevels(ob.bids, ob.bidPrices, depth, precision, true)
	asks := aggregateLevels(ob.asks, ob.askPrices, depth, precision, false)

	// When real live global depth from OKX is available, merge external depth + local user resting orders
	if len(ob.extBids) > 0 && len(ob.extAsks) > 0 {
		bids = mergeAndAggregate(ob.extBids, ob.bids, ob.bidPrices, depth, precision, true)
		asks = mergeAndAggregate(ob.extAsks, ob.asks, ob.askPrices, depth, precision, false)
	}

	var bestBid, bestAsk float64
	if len(bids) > 0 {
		bestBid = bids[0].Price
	}
	if len(asks) > 0 {
		bestAsk = asks[0].Price
	}
	mid := ob.lastPrice
	var spread, spreadBps float64
	if bestBid > 0 && bestAsk > 0 {
		mid = (bestBid + bestAsk) / 2
		spread = bestAsk - bestBid
		if mid > 0 {
			spreadBps = (spread / mid) * 10000
		}
	}

	var totalBid, totalAsk float64
	for _, b := range bids {
		totalBid += b.Size
	}
	for _, a := range asks {
		totalAsk += a.Size
	}
	bidRatio := 0.5
	if totalBid+totalAsk > 0 {
		bidRatio = totalBid / (totalBid + totalAsk)
	}

	return domain.OrderBookSnapshot{
		InstID:    ob.inst.InstID,
		Bids:      bids,
		Asks:      asks,
		MidPrice:  mid,
		Spread:    spread,
		SpreadBps: spreadBps,
		BidRatio:  bidRatio,
		Timestamp: domain.NowMs(),
	}
}

func aggregateLevels(m map[int64]*orderQueue, prices []int64, depth int, precision float64, isBid bool) []domain.PriceLevel {
	out := make([]domain.PriceLevel, 0, depth)
	var cum float64
	for _, pt := range prices {
		q := m[pt]
		if q.volume <= 1e-12 {
			continue
		}
		var bucketPx float64
		if isBid {
			bucketPx = math.Floor(q.price/precision+1e-9) * precision
		} else {
			bucketPx = math.Ceil(q.price/precision-1e-9) * precision
		}
		bucketPx = math.Round(bucketPx*1e10) / 1e10

		if len(out) > 0 && math.Abs(out[len(out)-1].Price-bucketPx) < 1e-12 {
			out[len(out)-1].Size += q.volume
			out[len(out)-1].Count += len(q.orders)
			cum += q.volume
			out[len(out)-1].Total = cum
		} else {
			if len(out) >= depth {
				break
			}
			cum += q.volume
			out = append(out, domain.PriceLevel{
				Price: bucketPx,
				Size:  q.volume,
				Total: cum,
				Count: len(q.orders),
			})
		}
	}
	return out
}

func mergeAndAggregate(ext []domain.PriceLevel, local map[int64]*orderQueue, localPrices []int64, depth int, precision float64, isBid bool) []domain.PriceLevel {
	buckets := make(map[float64]*domain.PriceLevel, depth*2)
	add := func(px, sz float64, cnt int) {
		if sz <= 1e-12 || px <= 0 {
			return
		}
		var bpx float64
		if isBid {
			bpx = math.Floor(px/precision+1e-9) * precision
		} else {
			bpx = math.Ceil(px/precision-1e-9) * precision
		}
		bpx = math.Round(bpx*1e10) / 1e10
		if cur, ok := buckets[bpx]; ok {
			cur.Size += sz
			cur.Count += cnt
		} else {
			buckets[bpx] = &domain.PriceLevel{Price: bpx, Size: sz, Count: cnt}
		}
	}

	for _, lvl := range ext {
		add(lvl.Price, lvl.Size, lvl.Count)
	}
	// Overlay resting user orders (excluding system-mm) so user orders appear in the real live book
	for _, pt := range localPrices {
		q := local[pt]
		for _, o := range q.orders {
			if o.UserID != "system-mm" {
				add(o.Price, o.Remaining(), 1)
			}
		}
	}

	keys := make([]float64, 0, len(buckets))
	for k := range buckets {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if isBid {
			return keys[i] > keys[j]
		}
		return keys[i] < keys[j]
	})
	if len(keys) > depth {
		keys = keys[:depth]
	}
	out := make([]domain.PriceLevel, 0, len(keys))
	var cum float64
	for _, k := range keys {
		lvl := buckets[k]
		cum += lvl.Size
		lvl.Total = cum
		out = append(out, *lvl)
	}
	return out
}
