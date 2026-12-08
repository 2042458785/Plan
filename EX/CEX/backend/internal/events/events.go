package events

import (
	"fmt"
	"math"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ddy/cex-backend/internal/domain"
	"github.com/ddy/cex-backend/internal/engine"
	"github.com/ddy/cex-backend/internal/ledger"
)

var evtSeq atomic.Uint64

// Manager implements OKX Event Contracts (1m/5m/10m/30m/1H Up/Down prediction
// contracts auto-settled against real live OKX prices) AND real-time Price Alerts.
type Manager struct {
	mu        sync.RWMutex
	eng       *engine.Engine
	led       *ledger.Ledger
	contracts map[string]*domain.EventContract
	alerts    map[string]*domain.PriceAlert
	onAlert   func(domain.PriceAlert)
	stopCh    chan struct{}
}

func NewManager(eng *engine.Engine, led *ledger.Ledger) *Manager {
	return &Manager{
		eng:       eng,
		led:       led,
		contracts: make(map[string]*domain.EventContract),
		alerts:    make(map[string]*domain.PriceAlert),
		stopCh:    make(chan struct{}),
	}
}

func (m *Manager) SetAlertCallback(fn func(domain.PriceAlert)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onAlert = fn
}

func (m *Manager) Start() {
	go func() {
		tk := time.NewTicker(500 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-m.stopCh:
				return
			case <-tk.C:
				m.evaluateTick()
			}
		}
	}()
}

func (m *Manager) Stop() {
	select {
	case <-m.stopCh:
	default:
		close(m.stopCh)
	}
}

func (m *Manager) CreateContract(userID string, isDemo bool, instID, direction string, durationSec int, stake float64) (*domain.EventContract, error) {
	if direction != "up" && direction != "down" {
		return nil, fmt.Errorf("direction must be up or down")
	}
	if stake < 5 || stake > 10000 {
		return nil, fmt.Errorf("stake must be between 5 and 10,000 USDT")
	}
	if durationSec < 15 {
		durationSec = 60
	}
	entryPx := m.eng.GetPrice(instID)
	if entryPx <= 0 {
		return nil, fmt.Errorf("unknown instrument: %s", instID)
	}

	if err := m.led.Debit(userID, isDemo, domain.BucketTrading, "USDT", stake, "event_open", instID, "", fmt.Sprintf("Event Contract %s %s (%ds)", instID, direction, durationSec)); err != nil {
		return nil, err
	}

	now := domain.NowMs()
	c := &domain.EventContract{
		ContractID:  fmt.Sprintf("EVT%d", evtSeq.Add(1)),
		UserID:      userID,
		IsDemo:      isDemo,
		InstID:      instID,
		Direction:   direction,
		DurationSec: durationSec,
		Stake:       stake,
		PayoutRate:  1.80,
		EntryPrice:  entryPx,
		State:       "active",
		CreatedAt:   now,
		ExpiresAt:   now + int64(durationSec)*1000,
	}

	m.mu.Lock()
	m.contracts[c.ContractID] = c
	m.mu.Unlock()

	cp := *c
	return &cp, nil
}

func (m *Manager) UserContracts(userID string, isDemo bool) []domain.EventContract {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.EventContract, 0)
	for _, c := range m.contracts {
		if c.UserID == userID && c.IsDemo == isDemo {
			out = append(out, *c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out
}

func (m *Manager) CreateAlert(userID, instID string, targetPx float64, note string) (*domain.PriceAlert, error) {
	if targetPx <= 0 {
		return nil, fmt.Errorf("target price must be positive")
	}
	cur := m.eng.GetPrice(instID)
	if cur <= 0 {
		return nil, fmt.Errorf("unknown instrument: %s", instID)
	}
	dir := "gte"
	if targetPx < cur {
		dir = "lte"
	}
	a := &domain.PriceAlert{
		AlertID:     fmt.Sprintf("ALR%d", evtSeq.Add(1)),
		UserID:      userID,
		InstID:      instID,
		TargetPrice: targetPx,
		Direction:   dir,
		Note:        note,
		CreatedAt:   domain.NowMs(),
	}
	m.mu.Lock()
	m.alerts[a.AlertID] = a
	m.mu.Unlock()
	cp := *a
	return &cp, nil
}

func (m *Manager) DeleteAlert(userID, alertID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if a, ok := m.alerts[alertID]; ok && a.UserID == userID {
		delete(m.alerts, alertID)
	}
}

func (m *Manager) UserAlerts(userID string) []domain.PriceAlert {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.PriceAlert, 0)
	for _, a := range m.alerts {
		if a.UserID == userID {
			out = append(out, *a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out
}

func (m *Manager) evaluateTick() {
	now := domain.NowMs()
	var firedAlerts []domain.PriceAlert

	m.mu.Lock()
	for _, c := range m.contracts {
		if c.State != "active" || now < c.ExpiresAt {
			continue
		}
		px := m.eng.GetPrice(c.InstID)
		if px <= 0 {
			continue
		}
		c.SettlePrice = px
		diff := px - c.EntryPrice
		if math.Abs(diff) < 1e-12 {
			c.State = "tie"
			c.Payout = c.Stake
			_ = m.led.Credit(c.UserID, c.IsDemo, domain.BucketTrading, "USDT", c.Stake, "event_tie", c.InstID, c.ContractID, "Event Contract tie refund")
		} else if (c.Direction == "up" && diff > 0) || (c.Direction == "down" && diff < 0) {
			c.State = "won"
			c.Payout = math.Round(c.Stake*c.PayoutRate*100) / 100
			_ = m.led.Credit(c.UserID, c.IsDemo, domain.BucketTrading, "USDT", c.Payout, "event_win", c.InstID, c.ContractID, fmt.Sprintf("Event WON @ %.2f (+%.2f USDT)", px, c.Payout-c.Stake))
		} else {
			c.State = "lost"
			c.Payout = 0
		}
	}

	cb := m.onAlert
	for _, a := range m.alerts {
		if a.Triggered {
			continue
		}
		px := m.eng.GetPrice(a.InstID)
		if px <= 0 {
			continue
		}
		if (a.Direction == "gte" && px >= a.TargetPrice) || (a.Direction == "lte" && px <= a.TargetPrice) {
			a.Triggered = true
			a.TriggeredAt = now
			firedAlerts = append(firedAlerts, *a)
		}
	}
	m.mu.Unlock()

	if cb != nil {
		for _, fa := range firedAlerts {
			cb(fa)
		}
	}
}

type PersistedEvents struct {
	Contracts []domain.EventContract `json:"contracts"`
	Alerts    []domain.PriceAlert    `json:"alerts"`
}

func (m *Manager) ExportState() PersistedEvents {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := PersistedEvents{
		Contracts: make([]domain.EventContract, 0, len(m.contracts)),
		Alerts:    make([]domain.PriceAlert, 0, len(m.alerts)),
	}
	for _, c := range m.contracts {
		out.Contracts = append(out.Contracts, *c)
	}
	for _, a := range m.alerts {
		out.Alerts = append(out.Alerts, *a)
	}
	return out
}

func (m *Manager) ImportState(st PersistedEvents) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range st.Contracts {
		cp := c
		m.contracts[c.ContractID] = &cp
	}
	for _, a := range st.Alerts {
		cp := a
		m.alerts[a.AlertID] = &cp
	}
}
