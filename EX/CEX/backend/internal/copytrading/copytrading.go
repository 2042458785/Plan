package copytrading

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

var copySeq atomic.Uint64

// Manager implements OKX Copy Trading (Lead Trader discovery, real-time PnL
// mirroring, risk caps, and 10% profit-sharing settlement).
type Manager struct {
	mu      sync.RWMutex
	eng     *engine.Engine
	led     *ledger.Ledger
	traders []*domain.LeadTrader
	copies  map[string]*domain.CopyRelation
	stopCh  chan struct{}
}

func NewManager(eng *engine.Engine, led *ledger.Ledger) *Manager {
	m := &Manager{
		eng:    eng,
		led:    led,
		copies: make(map[string]*domain.CopyRelation),
		stopCh: make(chan struct{}),
	}
	m.seedLeadTraders()
	return m
}

func (m *Manager) seedLeadTraders() {
	m.traders = []*domain.LeadTrader{
		{
			TraderID: "TRADER-01", Nickname: "QuantAlpha_OKX", Avatar: "QA", Badge: "钻石带单员",
			Bio: "量化高频趋势 + BTC/ETH 永续资金费率套利，严控回撤 4.2%",
			ROI30d: 148.6, PnL30d: 412850, WinRate: 84.2, MaxDrawdown: 4.2, SharpeRatio: 3.85,
			AUM: 6_840_000, Followers: 942, MaxFollowers: 1000, ProfitShare: 0.10, TradingDays: 428,
			MainPairs: []string{"BTC-USDT-SWAP", "ETH-USDT-SWAP", "SOL-USDT-SWAP"},
			EquityCurve: []float64{100, 108, 114, 112, 125, 138, 146, 159, 174, 189, 212, 248.6},
			OpenPositions: []domain.Position{
				{InstID: "BTC-USDT-SWAP", PosSide: domain.PosLong, Leverage: 10, Size: 4.5},
				{InstID: "ETH-USDT-SWAP", PosSide: domain.PosLong, Leverage: 8, Size: 65},
			},
		},
		{
			TraderID: "TRADER-02", Nickname: "SolanaSniper_Pro", Avatar: "SS", Badge: "热门明星",
			Bio: "专注 SOL/SUI/TON 强势公链波段突破，快进快出不扛单",
			ROI30d: 264.3, PnL30d: 295400, WinRate: 76.5, MaxDrawdown: 11.8, SharpeRatio: 3.12,
			AUM: 4_120_000, Followers: 785, MaxFollowers: 800, ProfitShare: 0.12, TradingDays: 215,
			MainPairs: []string{"SOL-USDT-SWAP", "SUI-USDT-SWAP", "TON-USDT-SWAP"},
			EquityCurve: []float64{100, 115, 109, 134, 158, 149, 182, 215, 240, 290, 325, 364.3},
			OpenPositions: []domain.Position{
				{InstID: "SOL-USDT-SWAP", PosSide: domain.PosLong, Leverage: 15, Size: 820},
			},
		},
		{
			TraderID: "TRADER-03", Nickname: "MacroHedge_Desk", Avatar: "MH", Badge: "稳健低回撤",
			Bio: "机构宏观对冲团队：多空对冲 + 极端行情风控保护",
			ROI30d: 62.4, PnL30d: 685200, WinRate: 91.0, MaxDrawdown: 2.1, SharpeRatio: 4.62,
			AUM: 12_500_000, Followers: 1480, MaxFollowers: 1500, ProfitShare: 0.10, TradingDays: 680,
			MainPairs: []string{"BTC-USDT-SWAP", "ETH-USDT-SWAP", "OKB-USDT-SWAP"},
			EquityCurve: []float64{100, 105, 109, 113, 118, 124, 130, 136, 142, 149, 156, 162.4},
			OpenPositions: []domain.Position{
				{InstID: "BTC-USDT-SWAP", PosSide: domain.PosLong, Leverage: 5, Size: 12.0},
			},
		},
		{
			TraderID: "TRADER-04", Nickname: "MemeWave_King", Avatar: "MW", Badge: "高收益榜首",
			Bio: "DOGE / PEPE / WIF 情绪动能捕捉，高盈亏比右侧狙击",
			ROI30d: 392.8, PnL30d: 184600, WinRate: 68.4, MaxDrawdown: 18.5, SharpeRatio: 2.65,
			AUM: 2_380_000, Followers: 512, MaxFollowers: 600, ProfitShare: 0.15, TradingDays: 142,
			MainPairs: []string{"DOGE-USDT-SWAP", "PEPE-USDT-SWAP", "XRP-USDT-SWAP"},
			EquityCurve: []float64{100, 128, 112, 165, 210, 194, 260, 315, 385, 420, 455, 492.8},
			OpenPositions: []domain.Position{
				{InstID: "DOGE-USDT-SWAP", PosSide: domain.PosLong, Leverage: 10, Size: 250000},
			},
		},
		{
			TraderID: "TRADER-05", Nickname: "DeltaNeutral_AI", Avatar: "DN", Badge: "AI 量化",
			Bio: "全自动机器学习多因子组合，24/7 无情绪执行",
			ROI30d: 94.5, PnL30d: 318900, WinRate: 86.8, MaxDrawdown: 3.6, SharpeRatio: 4.10,
			AUM: 8_910_000, Followers: 890, MaxFollowers: 1000, ProfitShare: 0.10, TradingDays: 365,
			MainPairs: []string{"BTC-USDT-SWAP", "ETH-USDT-SWAP", "BNB-USDT-SWAP"},
			EquityCurve: []float64{100, 107, 115, 121, 129, 138, 145, 156, 164, 175, 184, 194.5},
			OpenPositions: []domain.Position{
				{InstID: "ETH-USDT-SWAP", PosSide: domain.PosLong, Leverage: 6, Size: 90},
			},
		},
	}
}

func (m *Manager) Start() {
	go func() {
		tk := time.NewTicker(2 * time.Second)
		defer tk.Stop()
		for {
			select {
			case <-m.stopCh:
				return
			case <-tk.C:
				m.stepMirroring()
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

func (m *Manager) stepMirroring() {
	m.mu.Lock()
	defer m.mu.Unlock()

	traderMap := make(map[string]*domain.LeadTrader, len(m.traders))
	for tIdx, t := range m.traders {
		traderMap[t.TraderID] = t
		for i := range t.OpenPositions {
			p := &t.OpenPositions[i]
			mark := m.eng.GetMarkPrice(p.InstID)
			if mark > 0 {
				// Anchor lead position entry dynamically to live market price on first tick or if drifted > 20%
				if p.AvgPrice <= 0 || math.Abs(p.AvgPrice-mark)/mark > 0.20 {
					offset := 0.012 + float64((tIdx+i)%4)*0.005
					if p.PosSide == domain.PosLong {
						p.AvgPrice = math.Round(mark*(1-offset)*10000) / 10000
					} else {
						p.AvgPrice = math.Round(mark*(1+offset)*10000) / 10000
					}
					if p.Leverage <= 0 {
						p.Leverage = 10
					}
					p.Margin = math.Round((p.AvgPrice*p.Size/p.Leverage)*100) / 100
				}
				p.MarkPrice = mark
				if p.PosSide == domain.PosLong {
					p.UnrealizedPnL = math.Round((mark-p.AvgPrice)*p.Size*100) / 100
				} else {
					p.UnrealizedPnL = math.Round((p.AvgPrice-mark)*p.Size*100) / 100
				}
				if p.Margin > 0 {
					p.UnrealizedRatio = math.Round((p.UnrealizedPnL/p.Margin)*10000) / 100
				}
			}
		}
	}

	for _, c := range m.copies {
		if c.State != "active" {
			continue
		}
		t, ok := traderMap[c.TraderID]
		if !ok || len(t.OpenPositions) == 0 {
			continue
		}
		var avgROE float64
		for _, p := range t.OpenPositions {
			avgROE += p.UnrealizedRatio
		}
		avgROE /= float64(len(t.OpenPositions))
		c.CurrentPnL = math.Round((c.Invested*(avgROE/100.0))*100) / 100
		c.ROI = math.Round(avgROE*100) / 100
		if c.CurrentPnL > 0 {
			c.ProfitShared = math.Round(c.CurrentPnL*t.ProfitShare*100) / 100
		} else {
			c.ProfitShared = 0
		}
		c.CopiedTrades = len(t.OpenPositions)
	}
}

func (m *Manager) LeadTraders(sortBy string) []domain.LeadTrader {
	m.stepMirroring()
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.LeadTrader, len(m.traders))
	for i, t := range m.traders {
		out[i] = *t
	}
	switch sortBy {
	case "aum":
		sort.Slice(out, func(i, j int) bool { return out[i].AUM > out[j].AUM })
	case "winRate":
		sort.Slice(out, func(i, j int) bool { return out[i].WinRate > out[j].WinRate })
	case "sharpe":
		sort.Slice(out, func(i, j int) bool { return out[i].SharpeRatio > out[j].SharpeRatio })
	default:
		sort.Slice(out, func(i, j int) bool { return out[i].ROI30d > out[j].ROI30d })
	}
	return out
}

type FollowRequest struct {
	TraderID      string  `json:"traderId"`
	Mode          string  `json:"mode"`
	AmountPerOrd  float64 `json:"amountPerOrd"`
	MaxTotalAmt   float64 `json:"maxTotalAmt"`
	StopLossPct   float64 `json:"slPct"`
	TakeProfitPct float64 `json:"tpPct"`
}

func (m *Manager) FollowTrader(userID string, isDemo bool, req FollowRequest) (*domain.CopyRelation, error) {
	if req.MaxTotalAmt < 50 {
		return nil, fmt.Errorf("minimum copy allocation is 50 USDT")
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	var target *domain.LeadTrader
	for _, t := range m.traders {
		if t.TraderID == req.TraderID {
			target = t
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("lead trader not found")
	}

	if err := m.led.Debit(userID, isDemo, domain.BucketTrading, "USDT", req.MaxTotalAmt, "copy_follow", "", target.TraderID, "Copy trade "+target.Nickname); err != nil {
		return nil, err
	}

	if req.Mode == "" {
		req.Mode = "fixed_amount"
	}
	if req.AmountPerOrd <= 0 {
		req.AmountPerOrd = req.MaxTotalAmt * 0.25
	}
	rel := &domain.CopyRelation{
		CopyID:        fmt.Sprintf("CPY%d", copySeq.Add(1)),
		UserID:        userID,
		IsDemo:        isDemo,
		TraderID:      target.TraderID,
		TraderName:    target.Nickname,
		Mode:          req.Mode,
		AmountPerOrd:  req.AmountPerOrd,
		MaxTotalAmt:   req.MaxTotalAmt,
		StopLossPct:   req.StopLossPct,
		TakeProfitPct: req.TakeProfitPct,
		Invested:      req.MaxTotalAmt,
		CopiedTrades:  len(target.OpenPositions),
		State:         "active",
		CreatedAt:     domain.NowMs(),
	}
	m.copies[rel.CopyID] = rel
	target.Followers++
	target.AUM += req.MaxTotalAmt

	cp := *rel
	return &cp, nil
}

func (m *Manager) StopCopy(userID string, isDemo bool, copyID string) (*domain.CopyRelation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rel, ok := m.copies[copyID]
	if !ok || rel.UserID != userID || rel.IsDemo != isDemo {
		return nil, fmt.Errorf("copy relation not found")
	}
	if rel.State != "active" {
		cp := *rel
		return &cp, nil
	}
	rel.State = "stopped"
	netPayout := math.Max(0, rel.Invested+rel.CurrentPnL-rel.ProfitShared)
	_ = m.led.Credit(userID, isDemo, domain.BucketTrading, "USDT", netPayout, "copy_settle", "", rel.CopyID, fmt.Sprintf("Stop copying %s (ProfitShare %.2f)", rel.TraderName, rel.ProfitShared))
	cp := *rel
	return &cp, nil
}

func (m *Manager) UserCopies(userID string, isDemo bool) []domain.CopyRelation {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.CopyRelation, 0)
	for _, c := range m.copies {
		if c.UserID == userID && c.IsDemo == isDemo {
			out = append(out, *c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out
}

func (m *Manager) ExportState() []domain.CopyRelation {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.CopyRelation, 0, len(m.copies))
	for _, c := range m.copies {
		out = append(out, *c)
	}
	return out
}

func (m *Manager) ImportState(list []domain.CopyRelation) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range list {
		cp := c
		m.copies[c.CopyID] = &cp
	}
}
