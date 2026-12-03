package orderbook

import (
	"slices"
	"sync"
	"time"

	"Polymarket/internal/polymarket"

	"github.com/shopspring/decimal"
)

// BookSnapshot is an immutable sorted view of one token's order book ready for strategy evaluation.
type BookSnapshot struct {
	Token        string
	ConditionID  string
	TickSize     decimal.Decimal
	MinOrderSize decimal.Decimal
	ExchangeMS   int64
	UpdatedAt    time.Time
	Ready        bool
	Asks         []polymarket.Level // Ascending by price (best ask first)
	Bids         []polymarket.Level // Descending by price (best bid first)
}

type bookState struct {
	token       string
	conditionID string
	tick        decimal.Decimal
	minSize     decimal.Decimal
	exchangeMS  int64
	updatedAt   time.Time
	ready       bool
	asks        map[string]polymarket.Level
	bids        map[string]polymarket.Level
}

type consumedKey struct {
	token string
	side  string // "buy" consumes asks, "sell" consumes bids
	price string
}

// Manager maintains real-time, thread-safe in-memory order books for hundreds of tokens.
// Unlike the legacy Python adapter, WebSocket updates NEVER invalidate book readiness!
type Manager struct {
	mu           sync.RWMutex
	books        map[string]*bookState
	consumed     map[consumedKey]decimal.Decimal
	closedConds  map[string]bool
	recentTrades []polymarket.PublicTrade
	onUpdate     func(token string)
}

func NewManager(onUpdate func(token string)) *Manager {
	return &Manager{
		books:       make(map[string]*bookState),
		consumed:    make(map[consumedKey]decimal.Decimal),
		closedConds: make(map[string]bool),
		onUpdate:    onUpdate,
	}
}

// RegisterMarket initializes metadata defaults for a binary market's Yes/No tokens.
func (m *Manager) RegisterMarket(mkt polymarket.Market) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, tok := range []string{mkt.YesToken, mkt.NoToken} {
		if tok == "" {
			continue
		}
		if existing, ok := m.books[tok]; ok {
			existing.conditionID = mkt.ConditionID
			if existing.tick.IsZero() {
				existing.tick = mkt.TickSize
			}
			if existing.minSize.IsZero() {
				existing.minSize = mkt.MinOrderSize
			}
			continue
		}
		m.books[tok] = &bookState{
			token:       tok,
			conditionID: mkt.ConditionID,
			tick:        mkt.TickSize,
			minSize:     mkt.MinOrderSize,
			asks:        make(map[string]polymarket.Level),
			bids:        make(map[string]polymarket.Level),
		}
	}
}

// ApplyRESTBook applies a full REST snapshot without clobbering a strictly newer WS timestamp.
func (m *Manager) ApplyRESTBook(rb polymarket.RESTBook) {
	if rb.AssetID == "" {
		return
	}
	now := time.Now()
	m.mu.Lock()
	st := m.ensureLocked(rb.AssetID, rb.Market)
	if st.ready && rb.TimestampMS > 0 && st.exchangeMS > 0 && rb.TimestampMS < st.exchangeMS {
		m.mu.Unlock()
		return
	}
	if rb.TickSize.IsPositive() {
		st.tick = rb.TickSize
	}
	if rb.MinOrderSize.IsPositive() {
		st.minSize = rb.MinOrderSize
	}
	if rb.Market != "" {
		st.conditionID = rb.Market
	}
	st.asks = make(map[string]polymarket.Level, len(rb.Asks))
	for _, lv := range rb.Asks {
		st.asks[lv.Price.String()] = lv
	}
	st.bids = make(map[string]polymarket.Level, len(rb.Bids))
	for _, lv := range rb.Bids {
		st.bids[lv.Price.String()] = lv
	}
	if rb.TimestampMS > 0 {
		st.exchangeMS = rb.TimestampMS
	}
	st.updatedAt = now
	st.ready = true
	m.pruneConsumedLocked(rb.AssetID, st)
	cb := m.onUpdate
	m.mu.Unlock()

	if cb != nil {
		cb(rb.AssetID)
	}
}

// ApplyWSEvent processes a real-time WebSocket message directly in memory (<1ms).
func (m *Manager) ApplyWSEvent(ev polymarket.WSEvent) {
	var updatedTokens []string
	m.mu.Lock()
	switch ev.Type {
	case "book":
		st := m.ensureLocked(ev.AssetID, ev.ConditionID)
		if ev.TimestampMS > 0 && st.exchangeMS > 0 && ev.TimestampMS < st.exchangeMS {
			m.mu.Unlock()
			return
		}
		st.asks = make(map[string]polymarket.Level, len(ev.Asks))
		for _, lv := range ev.Asks {
			st.asks[lv.Price.String()] = lv
		}
		st.bids = make(map[string]polymarket.Level, len(ev.Bids))
		for _, lv := range ev.Bids {
			st.bids[lv.Price.String()] = lv
		}
		if ev.TimestampMS > 0 {
			st.exchangeMS = ev.TimestampMS
		}
		st.updatedAt = ev.ReceivedAt
		st.ready = true
		m.pruneConsumedLocked(ev.AssetID, st)
		updatedTokens = append(updatedTokens, ev.AssetID)

	case "price_change":
		for _, ch := range ev.Changes {
			st, ok := m.books[ch.AssetID]
			if !ok || !st.ready {
				continue
			}
			if ev.TimestampMS > 0 && st.exchangeMS > 0 && ev.TimestampMS < st.exchangeMS {
				continue
			}
			key := ch.Price.String()
			target := st.asks
			if ch.Side == "BUY" {
				target = st.bids
			}
			if ch.Size.IsPositive() {
				target[key] = polymarket.Level{Price: ch.Price, Size: ch.Size}
			} else {
				delete(target, key)
			}
			if ev.TimestampMS > 0 {
				st.exchangeMS = ev.TimestampMS
			}
			st.updatedAt = ev.ReceivedAt
			m.pruneConsumedLocked(ch.AssetID, st)
			updatedTokens = append(updatedTokens, ch.AssetID)
		}

	case "tick_size_change":
		if st, ok := m.books[ev.AssetID]; ok {
			st.tick = ev.NewTickSize
			if ev.TimestampMS > 0 {
				st.exchangeMS = ev.TimestampMS
			}
			st.updatedAt = ev.ReceivedAt
			updatedTokens = append(updatedTokens, ev.AssetID)
		}

	case "last_trade_price":
		if ev.Trade != nil {
			m.recentTrades = append([]polymarket.PublicTrade{*ev.Trade}, m.recentTrades...)
			if len(m.recentTrades) > 30 {
				m.recentTrades = m.recentTrades[:30]
			}
		}

	case "market_resolved":
		if ev.ConditionID != "" {
			m.closedConds[ev.ConditionID] = true
		}
	}
	cb := m.onUpdate
	m.mu.Unlock()

	if cb != nil {
		for _, tok := range updatedTokens {
			cb(tok)
		}
	}
}

// ReservePaperFill deducts simulated filled liquidity so paper trades cannot double-fill the same level.
func (m *Manager) ReservePaperFill(token, side string, price, shares decimal.Decimal) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := consumedKey{token: token, side: side, price: price.String()}
	m.consumed[k] = m.consumed[k].Add(shares)
}

// IsConditionClosed reports whether WS signalled market_resolved for this condition.
func (m *Manager) IsConditionClosed(conditionID string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.closedConds[conditionID]
}

// ReadyCount returns (readyBooks, totalBooks).
func (m *Manager) ReadyCount() (int, int) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ready := 0
	for _, st := range m.books {
		if st.ready {
			ready++
		}
	}
	return ready, len(m.books)
}

// RecentTrades returns a copy of the latest public fills.
func (m *Manager) RecentTrades(limit int) []polymarket.PublicTrade {
	m.mu.RLock()
	defer m.mu.RUnlock()
	n := min(limit, len(m.recentTrades))
	out := make([]polymarket.PublicTrade, n)
	copy(out, m.recentTrades[:n])
	return out
}

// Snapshot returns a sorted, available-depth (post paper-reservation) copy of a token's book.
func (m *Manager) Snapshot(token string) (BookSnapshot, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	st, ok := m.books[token]
	if !ok || !st.ready {
		return BookSnapshot{}, false
	}
	asks := make([]polymarket.Level, 0, len(st.asks))
	for key, lv := range st.asks {
		avail := lv.Size.Sub(m.consumed[consumedKey{token: token, side: "buy", price: key}])
		if avail.IsPositive() {
			asks = append(asks, polymarket.Level{Price: lv.Price, Size: avail})
		}
	}
	bids := make([]polymarket.Level, 0, len(st.bids))
	for key, lv := range st.bids {
		avail := lv.Size.Sub(m.consumed[consumedKey{token: token, side: "sell", price: key}])
		if avail.IsPositive() {
			bids = append(bids, polymarket.Level{Price: lv.Price, Size: avail})
		}
	}
	slices.SortFunc(asks, func(a, b polymarket.Level) int { return a.Price.Cmp(b.Price) })
	slices.SortFunc(bids, func(a, b polymarket.Level) int { return b.Price.Cmp(a.Price) })

	return BookSnapshot{
		Token:        st.token,
		ConditionID:  st.conditionID,
		TickSize:     st.tick,
		MinOrderSize: st.minSize,
		ExchangeMS:   st.exchangeMS,
		UpdatedAt:    st.updatedAt,
		Ready:        st.ready,
		Asks:         asks,
		Bids:         bids,
	}, true
}

func (m *Manager) ensureLocked(token, conditionID string) *bookState {
	st, ok := m.books[token]
	if !ok {
		st = &bookState{
			token:       token,
			conditionID: conditionID,
			tick:        decimal.New(1, -2),
			minSize:     decimal.NewFromInt(5),
			asks:        make(map[string]polymarket.Level),
			bids:        make(map[string]polymarket.Level),
		}
		m.books[token] = st
	} else if conditionID != "" && st.conditionID == "" {
		st.conditionID = conditionID
	}
	return st
}

func (m *Manager) pruneConsumedLocked(token string, st *bookState) {
	for k := range m.consumed {
		if k.token != token {
			continue
		}
		if k.side == "buy" {
			if _, ok := st.asks[k.price]; !ok {
				delete(m.consumed, k)
			}
		} else {
			if _, ok := st.bids[k.price]; !ok {
				delete(m.consumed, k)
			}
		}
	}
}
