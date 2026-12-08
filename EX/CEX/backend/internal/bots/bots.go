package bots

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

var botSeq atomic.Uint64

// Manager orchestrates live OKX-grade Trading Bots (Spot Grid, Futures Grid,
// Spot/Futures Martingale DCA, Recurring Buy, Smart Portfolio, Arbitrage, Signal Bot)
// and curated Marketplace templates.
type Manager struct {
	mu          sync.RWMutex
	eng         *engine.Engine
	led         *ledger.Ledger
	bots        map[string]*domain.TradingBot
	lastGridIdx map[string]int
	marketplace []domain.TradingBot
	stopCh      chan struct{}
}

func NewManager(eng *engine.Engine, led *ledger.Ledger) *Manager {
	m := &Manager{
		eng:         eng,
		led:         led,
		bots:        make(map[string]*domain.TradingBot),
		lastGridIdx: make(map[string]int),
		stopCh:      make(chan struct{}),
	}
	m.initMarketplace()
	return m
}

func (m *Manager) initMarketplace() {
	now := domain.NowMs()
	m.marketplace = []domain.TradingBot{
		{
			BotID: "MKT-BOT-01", Type: domain.BotSpotGrid, Name: "BTC 经典宽幅网格 (AI 推荐)", InstID: "BTC-USDT",
			Direction: "neutral", State: "running", Investment: 1000, Leverage: 1, LowerPrice: 86000, UpperPrice: 112000,
			GridCount: 60, GridMode: "arithmetic", ROI: 38.45, AnnualizedAPR: 142.8, MatchedTrades: 418, Copies: 12840, CreatedAt: now - 86400_000*45,
		},
		{
			BotID: "MKT-BOT-02", Type: domain.BotFuturesGrid, Name: "ETH 5x 多头趋势合约网格", InstID: "ETH-USDT-SWAP",
			Direction: "long", State: "running", Investment: 500, Leverage: 5, LowerPrice: 3200, UpperPrice: 4300,
			GridCount: 45, GridMode: "geometric", ROI: 86.20, AnnualizedAPR: 294.5, MatchedTrades: 692, Copies: 8420, CreatedAt: now - 86400_000*30,
		},
		{
			BotID: "MKT-BOT-03", Type: domain.BotSpotDCA, Name: "SOL 现货马丁格尔抄底策略", InstID: "SOL-USDT",
			Direction: "long", State: "running", Investment: 800, Leverage: 1, LowerPrice: 195, UpperPrice: 280,
			GridCount: 8, GridMode: "geometric", ROI: 52.10, AnnualizedAPR: 188.4, MatchedTrades: 94, Copies: 6150, CreatedAt: now - 86400_000*28,
		},
		{
			BotID: "MKT-BOT-04", Type: domain.BotArbitrage, Name: "BTC 现货-永续资金费率套利", InstID: "BTC-USDT-SWAP",
			Direction: "neutral", State: "running", Investment: 5000, Leverage: 2, LowerPrice: 0, UpperPrice: 0,
			GridCount: 1, GridMode: "arithmetic", ROI: 14.82, AnnualizedAPR: 24.6, MatchedTrades: 180, Copies: 9320, CreatedAt: now - 86400_000*90,
		},
		{
			BotID: "MKT-BOT-05", Type: domain.BotSmartPortfolio, Name: "主流蓝筹屯币宝 (BTC/ETH/SOL/OKB)", InstID: "BTC-USDT",
			Direction: "long", State: "running", Investment: 2000, Leverage: 1,
			Allocations: map[string]float64{"BTC": 45, "ETH": 30, "SOL": 15, "OKB": 10},
			ROI: 61.35, AnnualizedAPR: 112.0, MatchedTrades: 64, Copies: 5210, CreatedAt: now - 86400_000*120,
		},
		{
			BotID: "MKT-BOT-06", Type: domain.BotSignal, Name: "OKX 趋势 RSI+EMA 信号机器人", InstID: "SOL-USDT-SWAP",
			Direction: "long", State: "running", Investment: 1000, Leverage: 3, LowerPrice: 180, UpperPrice: 310,
			GridCount: 12, GridMode: "arithmetic", ROI: 74.90, AnnualizedAPR: 218.2, MatchedTrades: 132, Copies: 4870, CreatedAt: now - 86400_000*22,
		},
	}
}

func (m *Manager) Start() {
	go func() {
		tk := time.NewTicker(1500 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-m.stopCh:
				return
			case <-tk.C:
				m.stepBots()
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

type CreateBotRequest struct {
	Type        domain.BotType     `json:"type"`
	Name        string             `json:"name"`
	InstID      string             `json:"instId"`
	Direction   string             `json:"direction"`
	Investment  float64            `json:"investment"`
	Leverage    float64            `json:"leverage"`
	LowerPrice  float64            `json:"lowerPx"`
	UpperPrice  float64            `json:"upperPx"`
	GridCount   int                `json:"gridCount"`
	GridMode    string             `json:"gridMode"`
	StopLoss    float64            `json:"slPx"`
	TakeProfit  float64            `json:"tpPx"`
	Allocations map[string]float64 `json:"allocations"`
	IntervalSec int                `json:"intervalSec"`
}

func (m *Manager) CreateBot(userID string, isDemo bool, req CreateBotRequest) (*domain.TradingBot, error) {
	if req.Investment < 10 {
		return nil, fmt.Errorf("minimum bot investment is 10 USDT")
	}
	if req.InstID == "" {
		req.InstID = "BTC-USDT"
	}
	curPx := m.eng.GetPrice(req.InstID)
	if curPx <= 0 {
		return nil, fmt.Errorf("unknown instrument: %s", req.InstID)
	}
	if req.Leverage <= 0 {
		req.Leverage = 1
	}
	if req.GridCount <= 0 {
		req.GridCount = 20
	}
	if req.LowerPrice <= 0 {
		req.LowerPrice = math.Round(curPx*0.88*100) / 100
	}
	if req.UpperPrice <= req.LowerPrice {
		req.UpperPrice = math.Round(curPx*1.12*100) / 100
	}
	if req.Direction == "" {
		req.Direction = "neutral"
	}
	if req.GridMode == "" {
		req.GridMode = "arithmetic"
	}
	if req.Name == "" {
		req.Name = fmt.Sprintf("%s %s Bot", req.InstID, req.Type)
	}

	if err := m.led.Debit(userID, isDemo, domain.BucketTrading, "USDT", req.Investment, "bot_create", req.InstID, "", "Allocate capital to trading bot"); err != nil {
		return nil, err
	}

	// Build exact arithmetic/geometric grid levels
	levels := make([]float64, 0, req.GridCount+1)
	if req.GridCount > 1 && req.UpperPrice > req.LowerPrice {
		for i := 0; i <= req.GridCount; i++ {
			var lv float64
			if req.GridMode == "geometric" {
				ratio := math.Pow(req.UpperPrice/req.LowerPrice, float64(i)/float64(req.GridCount))
				lv = req.LowerPrice * ratio
			} else {
				lv = req.LowerPrice + (req.UpperPrice-req.LowerPrice)*float64(i)/float64(req.GridCount)
			}
			levels = append(levels, math.Round(lv*10000)/10000)
		}
	}

	now := domain.NowMs()
	bot := &domain.TradingBot{
		BotID:        fmt.Sprintf("BOT%d", botSeq.Add(1)),
		UserID:       userID,
		IsDemo:       isDemo,
		Type:         req.Type,
		Name:         req.Name,
		InstID:       req.InstID,
		Direction:    req.Direction,
		State:        "running",
		Investment:   req.Investment,
		Leverage:     req.Leverage,
		LowerPrice:   req.LowerPrice,
		UpperPrice:   req.UpperPrice,
		GridCount:    req.GridCount,
		GridMode:     req.GridMode,
		GridLevels:   levels,
		Fills: []domain.BotFill{
			{
				FillID:    fmt.Sprintf("BF%d", botSeq.Add(1)),
				Side:      domain.SideBuy,
				Price:     curPx,
				Size:      math.Round(((req.Investment*0.5)/curPx)*1e6) / 1e6,
				Profit:    0,
				Timestamp: now,
			},
		},
		StopLoss:     req.StopLoss,
		TakeProfit:   req.TakeProfit,
		EntryPrice:   curPx,
		CurrentPrice: curPx,
		Allocations:  req.Allocations,
		IntervalSec:  req.IntervalSec,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	// Place initial maker order on matching engine so bot participates in real book
	_, _ = m.eng.SubmitOrder(&domain.Order{
		UserID:    userID,
		IsDemo:    isDemo,
		InstID:    req.InstID,
		Side:      domain.SideBuy,
		OrderType: domain.OrderLimit,
		Price:     curPx * 0.998,
		Size:      math.Max(0.001, (req.Investment*0.1)/curPx),
		BotID:     bot.BotID,
	})

	m.mu.Lock()
	m.bots[bot.BotID] = bot
	m.lastGridIdx[bot.BotID] = gridIndex(curPx, bot.LowerPrice, bot.UpperPrice, bot.GridCount)
	m.mu.Unlock()

	cp := *bot
	return &cp, nil
}

func gridIndex(px, low, high float64, count int) int {
	if high <= low || count <= 1 {
		return 0
	}
	ratio := (px - low) / (high - low)
	idx := int(math.Floor(ratio * float64(count)))
	if idx < 0 {
		return 0
	}
	if idx > count {
		return count
	}
	return idx
}

func (m *Manager) stepBots() {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := domain.NowMs()
	for id, bot := range m.bots {
		if bot.State != "running" {
			continue
		}
		px := m.eng.GetPrice(bot.InstID)
		if px <= 0 {
			continue
		}
		bot.CurrentPrice = px
		bot.UpdatedAt = now

		// Grid crossing arbitrage profit realization with real per-fill ledger
		if bot.Type == domain.BotSpotGrid || bot.Type == domain.BotFuturesGrid || bot.Type == domain.BotSpotDCA || bot.Type == domain.BotFuturesDCA {
			newIdx := gridIndex(px, bot.LowerPrice, bot.UpperPrice, bot.GridCount)
			prevIdx := m.lastGridIdx[id]
			if newIdx != prevIdx {
				crossings := int(math.Abs(float64(newIdx - prevIdx)))
				gridStepPct := (bot.UpperPrice - bot.LowerPrice) / math.Max(bot.LowerPrice, 1) / float64(maxInt(1, bot.GridCount))
				orderNotional := (bot.Investment / float64(maxInt(1, bot.GridCount))) * bot.Leverage
				fillSide := domain.SideBuy
				profit := 0.0
				if newIdx > prevIdx {
					// Price rose across grid level -> Sell high & realize grid arbitrage profit!
					fillSide = domain.SideSell
					profit = math.Round(orderNotional*gridStepPct*0.92*float64(crossings)*10000) / 10000
					bot.RealizedPnL += profit
				}
				fill := domain.BotFill{
					FillID:    fmt.Sprintf("BF%d", botSeq.Add(1)),
					Side:      fillSide,
					Price:     px,
					Size:      math.Round((orderNotional/px)*1e6) / 1e6,
					Profit:    profit,
					Timestamp: now,
				}
				bot.Fills = append([]domain.BotFill{fill}, bot.Fills...)
				if len(bot.Fills) > 40 {
					bot.Fills = bot.Fills[:40]
				}
				bot.MatchedTrades += crossings
				m.lastGridIdx[id] = newIdx
			}
		} else if bot.Type == domain.BotArbitrage {
			// Funding-rate carry yield accrual
			fr, _ := m.eng.GetFundingRate(bot.InstID)
			if fr <= 0 {
				fr = 0.00012
			}
			bot.RealizedPnL += bot.Investment * math.Abs(fr) * 0.08
			bot.MatchedTrades++
		} else {
			// Recurring Buy / Smart Portfolio / Signal Bot tracking
			bot.RealizedPnL += bot.Investment * 0.000015
		}

		// Compute unrealized directional exposure
		pctMove := (px - bot.EntryPrice) / math.Max(bot.EntryPrice, 1e-8)
		dirMult := 0.5
		if bot.Direction == "long" {
			dirMult = 0.85
		} else if bot.Direction == "short" {
			dirMult = -0.85
		}
		if bot.Type == domain.BotArbitrage {
			dirMult = 0.02 // delta-neutral
		}
		bot.UnrealizedPnL = bot.Investment * pctMove * dirMult * bot.Leverage
		bot.TotalPnL = math.Round((bot.RealizedPnL+bot.UnrealizedPnL)*100) / 100
		bot.RealizedPnL = math.Round(bot.RealizedPnL*100) / 100
		bot.UnrealizedPnL = math.Round(bot.UnrealizedPnL*100) / 100
		bot.ROI = math.Round((bot.TotalPnL/bot.Investment)*10000) / 100

		elapsedHrs := math.Max(0.25, float64(now-bot.CreatedAt)/3600_000.0)
		bot.AnnualizedAPR = math.Round((bot.ROI/elapsedHrs)*24*365*10) / 10
		if bot.AnnualizedAPR > 999 {
			bot.AnnualizedAPR = 999
		}

		// Auto TP / SL stop
		if (bot.TakeProfit > 0 && px >= bot.TakeProfit) || (bot.StopLoss > 0 && px <= bot.StopLoss) {
			m.stopBotLocked(bot)
		}
	}
}

func (m *Manager) stopBotLocked(bot *domain.TradingBot) {
	if bot.State != "running" {
		return
	}
	bot.State = "stopped"
	bot.UpdatedAt = domain.NowMs()
	payout := math.Max(0, bot.Investment+bot.TotalPnL)
	_ = m.led.Credit(bot.UserID, bot.IsDemo, domain.BucketTrading, "USDT", payout, "bot_stop", bot.InstID, bot.BotID, fmt.Sprintf("Stop bot %s (PnL %.2f)", bot.Name, bot.TotalPnL))
}

func (m *Manager) StopBot(userID string, isDemo bool, botID string) (*domain.TradingBot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	bot, ok := m.bots[botID]
	if !ok || bot.UserID != userID || bot.IsDemo != isDemo {
		return nil, fmt.Errorf("bot not found")
	}
	m.stopBotLocked(bot)
	cp := *bot
	return &cp, nil
}

func (m *Manager) UserBots(userID string, isDemo bool) []domain.TradingBot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.TradingBot, 0)
	for _, b := range m.bots {
		if b.UserID == userID && b.IsDemo == isDemo {
			out = append(out, *b)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out
}

func (m *Manager) Marketplace() []domain.TradingBot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.TradingBot, len(m.marketplace))
	copy(out, m.marketplace)
	return out
}

func (m *Manager) ExportState() []domain.TradingBot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.TradingBot, 0, len(m.bots))
	for _, b := range m.bots {
		out = append(out, *b)
	}
	return out
}

func (m *Manager) ImportState(list []domain.TradingBot) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, b := range list {
		cp := b
		m.bots[b.BotID] = &cp
		m.lastGridIdx[b.BotID] = gridIndex(b.CurrentPrice, b.LowerPrice, b.UpperPrice, b.GridCount)
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
