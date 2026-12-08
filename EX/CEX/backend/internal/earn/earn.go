package earn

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

var earnSeq atomic.Uint64

// Manager powers OKX Grow/Earn (Simple Earn Flexible/Fixed, On-Chain Staking,
// Dual Investment, Shark Fin, Jumpstart Launchpad) and Crypto Loans (LTV engine).
type Manager struct {
	mu       sync.RWMutex
	eng      *engine.Engine
	led      *ledger.Ledger
	products []domain.EarnProduct
	subs     map[string]*domain.EarnSubscription
	loans    map[string]*domain.LoanPosition
	stopCh   chan struct{}
}

func NewManager(eng *engine.Engine, led *ledger.Ledger) *Manager {
	m := &Manager{
		eng:    eng,
		led:    led,
		subs:   make(map[string]*domain.EarnSubscription),
		loans:  make(map[string]*domain.LoanPosition),
		stopCh: make(chan struct{}),
	}
	m.seedProducts()
	return m
}

func (m *Manager) seedProducts() {
	btcPx := m.eng.GetUSDPrice("BTC")
	ethPx := m.eng.GetUSDPrice("ETH")
	m.products = []domain.EarnProduct{
		// Simple Earn Flexible & Fixed
		{ProductID: "SE-USDT-FLEX", Category: "simple_flexible", Currency: "USDT", Name: "USDT 简单赚币 · 活期", APR: 8.65, TermDays: 0, MinAmount: 1, RewardCcy: "USDT", TotalStaked: 1_820_000_000, RiskLevel: "低风险", Tag: "热门高息"},
		{ProductID: "SE-USDC-FLEX", Category: "simple_flexible", Currency: "USDC", Name: "USDC 简单赚币 · 活期", APR: 7.40, TermDays: 0, MinAmount: 1, RewardCcy: "USDC", TotalStaked: 640_000_000, RiskLevel: "低风险", Tag: "随存随取"},
		{ProductID: "SE-BTC-FLEX", Category: "simple_flexible", Currency: "BTC", Name: "BTC 简单赚币 · 活期", APR: 2.20, TermDays: 0, MinAmount: 0.0001, RewardCcy: "BTC", TotalStaked: 42_500, RiskLevel: "低风险", Tag: "保本"},
		{ProductID: "SE-ETH-FLEX", Category: "simple_flexible", Currency: "ETH", Name: "ETH 简单赚币 · 活期", APR: 3.15, TermDays: 0, MinAmount: 0.001, RewardCcy: "ETH", TotalStaked: 385_000, RiskLevel: "低风险", Tag: "保本"},
		{ProductID: "SE-USDT-30D", Category: "simple_fixed", Currency: "USDT", Name: "USDT 定期赚币 · 30天", APR: 11.80, TermDays: 30, MinAmount: 100, RewardCcy: "USDT", TotalStaked: 520_000_000, RiskLevel: "低风险", Tag: "稳健固收"},
		{ProductID: "SE-OKB-30D", Category: "simple_fixed", Currency: "OKB", Name: "OKB 定期尊享 · 30天", APR: 6.50, TermDays: 30, MinAmount: 1, RewardCcy: "OKB", TotalStaked: 18_400_000, RiskLevel: "低风险", Tag: "平台币加成"},

		// On-chain Staking
		{ProductID: "STK-ETH", Category: "onchain_staking", Currency: "ETH", Name: "ETH 2.0 链上质押 (BETH)", APR: 3.85, TermDays: 0, MinAmount: 0.01, RewardCcy: "ETH", TotalStaked: 612_000, RiskLevel: "低风险", Tag: "链上原生"},
		{ProductID: "STK-SOL", Category: "onchain_staking", Currency: "SOL", Name: "SOL 链上质押 (OKSOL)", APR: 7.95, TermDays: 0, MinAmount: 0.1, RewardCcy: "SOL", TotalStaked: 4_820_000, RiskLevel: "低风险", Tag: "MEV 加成"},
		{ProductID: "STK-TON", Category: "onchain_staking", Currency: "TON", Name: "TON 链上验证节点质押", APR: 5.60, TermDays: 7, MinAmount: 1, RewardCcy: "TON", TotalStaked: 28_500_000, RiskLevel: "低风险", Tag: "生态精选"},

		// Dual Investment (双币赢 — prices dynamically anchored to live OKX spot in Products())
		{ProductID: "DUAL-BTC-BUY", Category: "dual_invest", Currency: "USDT", Name: "BTC 双币赢 · 低买", APR: 64.5, TermDays: 7, MinAmount: 50, TargetPrice: math.Round(btcPx*0.955), Direction: "buy_low", RewardCcy: "BTC/USDT", TotalStaked: 95_000_000, RiskLevel: "中高风险", Tag: "高年化"},
		{ProductID: "DUAL-BTC-SELL", Category: "dual_invest", Currency: "BTC", Name: "BTC 双币赢 · 高卖", APR: 58.2, TermDays: 7, MinAmount: 0.005, TargetPrice: math.Round(btcPx*1.048), Direction: "sell_high", RewardCcy: "USDT/BTC", TotalStaked: 1_240, RiskLevel: "中高风险", Tag: "止盈增强"},
		{ProductID: "DUAL-ETH-BUY", Category: "dual_invest", Currency: "USDT", Name: "ETH 双币赢 · 低买", APR: 78.4, TermDays: 5, MinAmount: 50, TargetPrice: math.Round(ethPx*0.95), Direction: "buy_low", RewardCcy: "ETH/USDT", TotalStaked: 48_000_000, RiskLevel: "中高风险", Tag: "热门"},

		// Shark Fin (鲨鱼鳍)
		{ProductID: "SF-BTC-BULL", Category: "shark_fin", Currency: "USDT", Name: "BTC 看涨鲨鱼鳍 · 7天保本", APR: 5.0, MaxAPR: 26.8, TermDays: 7, MinAmount: 100, Direction: "bullish", RangeLow: math.Round(btcPx*1.01), RangeHigh: math.Round(btcPx*1.09), RewardCcy: "USDT", TotalStaked: 210_000_000, RiskLevel: "保本结构化", Tag: "100%保本"},
		{ProductID: "SF-ETH-BULL", Category: "shark_fin", Currency: "USDT", Name: "ETH 看涨鲨鱼鳍 · 7天保本", APR: 5.0, MaxAPR: 29.5, TermDays: 7, MinAmount: 100, Direction: "bullish", RangeLow: math.Round(ethPx*1.01), RangeHigh: math.Round(ethPx*1.10), RewardCcy: "USDT", TotalStaked: 135_000_000, RiskLevel: "保本结构化", Tag: "100%保本"},

		// Jumpstart Launchpad
		{ProductID: "JS-MON-BTC", Category: "jumpstart", Currency: "BTC", Name: "Jumpstart · 质押 BTC 挖矿 MON", APR: 48.0, TermDays: 5, MinAmount: 0.001, RewardCcy: "MON", TotalStaked: 18_250, RiskLevel: "无损打新", Tag: "进行中"},
		{ProductID: "JS-MEGA-OKB", Category: "jumpstart", Currency: "OKB", Name: "Jumpstart · 质押 OKB 挖矿 MEGA", APR: 62.0, TermDays: 5, MinAmount: 1, RewardCcy: "MEGA", TotalStaked: 9_420_000, RiskLevel: "无损打新", Tag: "OKB 专属"},
	}
}

func (m *Manager) Start() {
	go func() {
		tk := time.NewTicker(3 * time.Second)
		defer tk.Stop()
		for {
			select {
			case <-m.stopCh:
				return
			case <-tk.C:
				m.accrueYieldAndLTV()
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

func (m *Manager) accrueYieldAndLTV() {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := domain.NowMs()

	for _, s := range m.subs {
		if s.State != "earning" {
			continue
		}
		elapsedSec := float64(now-s.LastAccrualAt) / 1000.0
		if elapsedSec <= 0 {
			continue
		}
		// Accelerated yield visualization (x600 time compression in interactive sandbox so user sees live yield ticking!)
		yield := s.Principal * (s.APR / 100.0) * (elapsedSec / (365.0 * 86400.0)) * 600.0
		s.AccruedYield += yield
		s.LastAccrualAt = now
	}

	for _, ln := range m.loans {
		if ln.State != "active" {
			continue
		}
		borrowUSD := (ln.BorrowAmount + ln.AccruedInterest) * m.eng.GetUSDPrice(ln.BorrowCcy)
		collatUSD := ln.CollateralAmt * m.eng.GetUSDPrice(ln.CollateralCcy)
		if collatUSD > 0 {
			ln.CurrentLTV = math.Round((borrowUSD/collatUSD)*10000) / 100
		}
		ln.AccruedInterest += ln.BorrowAmount * (ln.AnnualRate / 100.0) * (3.0 / (365.0 * 86400.0)) * 100.0
	}
}

func (m *Manager) Products(category string) []domain.EarnProduct {
	m.mu.RLock()
	defer m.mu.RUnlock()
	btcPx := m.eng.GetUSDPrice("BTC")
	ethPx := m.eng.GetUSDPrice("ETH")
	out := make([]domain.EarnProduct, 0, len(m.products))
	for _, p := range m.products {
		if category != "" && p.Category != category {
			continue
		}
		// Dynamically anchor structured product strike/range to real live OKX spot price
		switch p.ProductID {
		case "DUAL-BTC-BUY":
			if btcPx > 0 {
				p.TargetPrice = math.Round(btcPx*0.955/100) * 100
				p.Name = fmt.Sprintf("BTC 双币赢 · 低买 (目标价 $%.0f)", p.TargetPrice)
			}
		case "DUAL-BTC-SELL":
			if btcPx > 0 {
				p.TargetPrice = math.Round(btcPx*1.048/100) * 100
				p.Name = fmt.Sprintf("BTC 双币赢 · 高卖 (目标价 $%.0f)", p.TargetPrice)
			}
		case "DUAL-ETH-BUY":
			if ethPx > 0 {
				p.TargetPrice = math.Round(ethPx*0.95/10) * 10
				p.Name = fmt.Sprintf("ETH 双币赢 · 低买 (目标价 $%.0f)", p.TargetPrice)
			}
		case "SF-BTC-BULL":
			if btcPx > 0 {
				p.RangeLow = math.Round(btcPx*1.01/100) * 100
				p.RangeHigh = math.Round(btcPx*1.09/100) * 100
			}
		case "SF-ETH-BULL":
			if ethPx > 0 {
				p.RangeLow = math.Round(ethPx*1.01/10) * 10
				p.RangeHigh = math.Round(ethPx*1.10/10) * 10
			}
		}
		out = append(out, p)
	}
	return out
}

func (m *Manager) Subscribe(userID string, isDemo bool, productID string, amount float64) (*domain.EarnSubscription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var prod *domain.EarnProduct
	for i := range m.products {
		if m.products[i].ProductID == productID {
			prod = &m.products[i]
			break
		}
	}
	if prod == nil {
		return nil, fmt.Errorf("earn product not found")
	}
	if amount < prod.MinAmount {
		return nil, fmt.Errorf("minimum subscription is %.6f %s", prod.MinAmount, prod.Currency)
	}

	// Try debiting from Earn -> Funding -> Trading seamlessly (OKX Auto-Deduct UX)
	if err := m.led.Debit(userID, isDemo, domain.BucketFunding, prod.Currency, amount, "earn_subscribe", "", productID, "Subscribe "+prod.Name); err != nil {
		if err2 := m.led.Debit(userID, isDemo, domain.BucketTrading, prod.Currency, amount, "earn_subscribe", "", productID, "Subscribe "+prod.Name); err2 != nil {
			if err3 := m.led.Debit(userID, isDemo, domain.BucketEarn, prod.Currency, amount, "earn_subscribe", "", productID, "Subscribe "+prod.Name); err3 != nil {
				return nil, fmt.Errorf("insufficient %s balance across Funding/Trading/Earn accounts", prod.Currency)
			}
		}
	}

	now := domain.NowMs()
	var mat int64
	if prod.TermDays > 0 {
		mat = now + int64(prod.TermDays)*86400_000
	}
	sub := &domain.EarnSubscription{
		SubID:         fmt.Sprintf("ERN%d", earnSeq.Add(1)),
		UserID:        userID,
		IsDemo:        isDemo,
		ProductID:     prod.ProductID,
		Category:      prod.Category,
		Currency:      prod.Currency,
		ProductName:   prod.Name,
		Principal:     amount,
		APR:           prod.APR,
		RewardCcy:     prod.RewardCcy,
		TermDays:      prod.TermDays,
		MaturityTime:  mat,
		State:         "earning",
		CreatedAt:     now,
		LastAccrualAt: now,
	}
	m.subs[sub.SubID] = sub
	prod.TotalStaked += amount
	cp := *sub
	return &cp, nil
}

func (m *Manager) Redeem(userID string, isDemo bool, subID string) (*domain.EarnSubscription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sub, ok := m.subs[subID]
	if !ok || sub.UserID != userID || sub.IsDemo != isDemo {
		return nil, fmt.Errorf("subscription not found")
	}
	if sub.State != "earning" {
		cp := *sub
		return &cp, nil
	}
	sub.State = "redeemed"
	totalReturn := sub.Principal + sub.AccruedYield
	_ = m.led.Credit(userID, isDemo, domain.BucketFunding, sub.Currency, totalReturn, "earn_redeem", "", sub.SubID, fmt.Sprintf("Redeem %s (Yield %.6f)", sub.ProductName, sub.AccruedYield))
	cp := *sub
	return &cp, nil
}

func (m *Manager) Subscriptions(userID string, isDemo bool) []domain.EarnSubscription {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.EarnSubscription, 0)
	for _, s := range m.subs {
		if s.UserID == userID && s.IsDemo == isDemo {
			out = append(out, *s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out
}

// ===== CRYPTO LOANS =====

type BorrowRequest struct {
	BorrowCcy     string  `json:"borrowCcy"`
	BorrowAmount  float64 `json:"borrowAmt"`
	CollateralCcy string  `json:"collateralCcy"`
	CollateralAmt float64 `json:"collateralAmt"`
}

func (m *Manager) Borrow(userID string, isDemo bool, req BorrowRequest) (*domain.LoanPosition, error) {
	if req.BorrowAmount <= 0 || req.CollateralAmt <= 0 {
		return nil, fmt.Errorf("borrow and collateral amounts must be positive")
	}
	borrowUSD := req.BorrowAmount * m.eng.GetUSDPrice(req.BorrowCcy)
	collatUSD := req.CollateralAmt * m.eng.GetUSDPrice(req.CollateralCcy)
	if collatUSD <= 0 {
		return nil, fmt.Errorf("invalid collateral asset")
	}
	ltv := (borrowUSD / collatUSD) * 100
	if ltv > 70.0 {
		return nil, fmt.Errorf("initial LTV %.1f%% exceeds max 70.0%% limit", ltv)
	}

	if err := m.led.Debit(userID, isDemo, domain.BucketTrading, req.CollateralCcy, req.CollateralAmt, "loan_collateral", "", "", "Lock loan collateral"); err != nil {
		if err2 := m.led.Debit(userID, isDemo, domain.BucketFunding, req.CollateralCcy, req.CollateralAmt, "loan_collateral", "", "", "Lock loan collateral"); err2 != nil {
			return nil, fmt.Errorf("insufficient %s collateral", req.CollateralCcy)
		}
	}
	_ = m.led.Credit(userID, isDemo, domain.BucketTrading, req.BorrowCcy, req.BorrowAmount, "loan_borrow", "", "", fmt.Sprintf("Crypto Loan %.2f %s", req.BorrowAmount, req.BorrowCcy))

	ln := &domain.LoanPosition{
		LoanID:         fmt.Sprintf("LN%d", earnSeq.Add(1)),
		UserID:         userID,
		IsDemo:         isDemo,
		BorrowCcy:      req.BorrowCcy,
		BorrowAmount:   req.BorrowAmount,
		CollateralCcy:  req.CollateralCcy,
		CollateralAmt:  req.CollateralAmt,
		AnnualRate:     6.25,
		CurrentLTV:     math.Round(ltv*100) / 100,
		InitialLTV:     65.0,
		MarginCallLTV:  78.0,
		LiquidationLTV: 85.0,
		State:          "active",
		CreatedAt:      domain.NowMs(),
	}
	m.mu.Lock()
	m.loans[ln.LoanID] = ln
	m.mu.Unlock()
	cp := *ln
	return &cp, nil
}

func (m *Manager) RepayLoan(userID string, isDemo bool, loanID string) (*domain.LoanPosition, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ln, ok := m.loans[loanID]
	if !ok || ln.UserID != userID || ln.IsDemo != isDemo || ln.State != "active" {
		return nil, fmt.Errorf("active loan not found")
	}
	totalDue := ln.BorrowAmount + ln.AccruedInterest
	if err := m.led.Debit(userID, isDemo, domain.BucketTrading, ln.BorrowCcy, totalDue, "loan_repay", "", ln.LoanID, "Repay crypto loan"); err != nil {
		if err2 := m.led.Debit(userID, isDemo, domain.BucketFunding, ln.BorrowCcy, totalDue, "loan_repay", "", ln.LoanID, "Repay crypto loan"); err2 != nil {
			return nil, fmt.Errorf("insufficient %s to repay %.6f", ln.BorrowCcy, totalDue)
		}
	}
	_ = m.led.Credit(userID, isDemo, domain.BucketTrading, ln.CollateralCcy, ln.CollateralAmt, "loan_release", "", ln.LoanID, "Release loan collateral")
	ln.State = "repaid"
	cp := *ln
	return &cp, nil
}

func (m *Manager) Loans(userID string, isDemo bool) []domain.LoanPosition {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.LoanPosition, 0)
	for _, ln := range m.loans {
		if ln.UserID == userID && ln.IsDemo == isDemo {
			out = append(out, *ln)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out
}

type PersistedEarn struct {
	Subs  []domain.EarnSubscription `json:"subs"`
	Loans []domain.LoanPosition     `json:"loans"`
}

func (m *Manager) ExportState() PersistedEarn {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := PersistedEarn{
		Subs:  make([]domain.EarnSubscription, 0, len(m.subs)),
		Loans: make([]domain.LoanPosition, 0, len(m.loans)),
	}
	for _, s := range m.subs {
		out.Subs = append(out.Subs, *s)
	}
	for _, l := range m.loans {
		out.Loans = append(out.Loans, *l)
	}
	return out
}

func (m *Manager) ImportState(st PersistedEarn) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range st.Subs {
		cp := s
		m.subs[s.SubID] = &cp
	}
	for _, l := range st.Loans {
		cp := l
		m.loans[l.LoanID] = &cp
	}
}
