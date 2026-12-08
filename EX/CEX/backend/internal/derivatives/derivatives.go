package derivatives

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

var posSeq atomic.Uint64

type posKey struct {
	userID string
	isDemo bool
	instID string
	side   domain.PosSide
}

// Manager handles Perpetual/Futures/Pre-Market positions, Cross/Isolated Margin,
// Liquidation Engine, Insurance Fund, Funding Settlements, and Black-Scholes Options.
type Manager struct {
	mu            sync.RWMutex
	eng           *engine.Engine
	led           *ledger.Ledger
	positions     map[posKey]*domain.Position
	optPositions  map[string]*domain.OptionPosition
	optQuotes     map[string]domain.OptionContract // instId -> latest live OKX option quote
	marginLoans   map[string]*domain.MarginBorrowRecord
	insuranceFund float64
	onPosUpdate   func(userID string, positions []domain.Position)
	stopCh        chan struct{}
}

func NewManager(eng *engine.Engine, led *ledger.Ledger) *Manager {
	return &Manager{
		eng:           eng,
		led:           led,
		positions:     make(map[posKey]*domain.Position),
		optPositions:  make(map[string]*domain.OptionPosition),
		optQuotes:     make(map[string]domain.OptionContract),
		marginLoans:   make(map[string]*domain.MarginBorrowRecord),
		insuranceFund: 184_520_000.0, // $184.52M OKX-grade Insurance Fund
		stopCh:        make(chan struct{}),
	}
}

func (m *Manager) HasOpenPosition(userID string, isDemo bool, instID string, side domain.PosSide) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	pos, ok := m.positions[posKey{userID: userID, isDemo: isDemo, instID: instID, side: side}]
	return ok && pos.Size > 1e-10
}

func (m *Manager) SetPositionCallback(fn func(userID string, positions []domain.Position)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onPosUpdate = fn
}

func (m *Manager) Start() {
	go func() {
		tk := time.NewTicker(1200 * time.Millisecond)
		fundTk := time.NewTicker(45 * time.Second)
		defer tk.Stop()
		defer fundTk.Stop()
		for {
			select {
			case <-m.stopCh:
				return
			case <-tk.C:
				m.markToMarketAndLiquidate()
			case <-fundTk.C:
				m.settlePeriodicFunding()
			}
		}
	}()
}

// settlePeriodicFunding settles funding fee debit/credit on open perpetual positions
// using the real live funding rate and records double-entry ledger entries.
func (m *Manager) settlePeriodicFunding() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, pos := range m.positions {
		if pos.InstType != domain.InstSwap || pos.Size <= 1e-10 {
			continue
		}
		fr, _ := m.eng.GetFundingRate(pos.InstID)
		if fr == 0 {
			continue
		}
		inst, ok := m.eng.GetInstrument(pos.InstID)
		if !ok {
			continue
		}
		// Pro-rated funding settlement tick (long pays positive funding, short receives)
		notional := pos.MarkPrice * pos.Size
		fee := notional * fr * 0.01 // scaled tick settlement for live interactive visibility
		if pos.PosSide == domain.PosLong {
			fee = -fee
		}
		pos.FundingFeeAcc = math.Round((pos.FundingFeeAcc+fee)*10000) / 10000
		if fee > 0 {
			_ = m.led.Credit(pos.UserID, pos.IsDemo, domain.BucketTrading, inst.SettleCcy, fee, "funding", pos.InstID, pos.PosID, fmt.Sprintf("Funding received (rate %.4f%%)", fr*100))
		} else if fee < 0 {
			_ = m.led.Debit(pos.UserID, pos.IsDemo, domain.BucketTrading, inst.SettleCcy, -fee, "funding", pos.InstID, pos.PosID, fmt.Sprintf("Funding paid (rate %.4f%%)", fr*100))
		}
	}
}

func (m *Manager) Stop() {
	select {
	case <-m.stopCh:
	default:
		close(m.stopCh)
	}
}

func (m *Manager) InsuranceFund() float64 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return math.Round(m.insuranceFund*100) / 100
}

// ApplyFill updates or creates a leveraged derivative position when a SWAP/FUTURES/PREMARKET order fills.
func (m *Manager) ApplyFill(ord *domain.Order, fillPrice, fillSize, fee float64) (*domain.Position, error) {
	inst, ok := m.eng.GetInstrument(ord.InstID)
	if !ok {
		return nil, fmt.Errorf("unknown instrument: %s", ord.InstID)
	}
	if ord.Leverage <= 0 {
		ord.Leverage = 10
	}
	if ord.Leverage > float64(inst.MaxLeverage) {
		ord.Leverage = float64(inst.MaxLeverage)
	}
	posSide := ord.PosSide
	if posSide == "" || posSide == domain.PosNet {
		if ord.Side == domain.SideBuy {
			posSide = domain.PosLong
		} else {
			posSide = domain.PosShort
		}
	}
	mgnMode := ord.MarginMode
	if mgnMode == "" || mgnMode == domain.MarginCash {
		mgnMode = domain.MarginCross
	}

	k := posKey{userID: ord.UserID, isDemo: ord.IsDemo, instID: ord.InstID, side: posSide}
	isOpening := (posSide == domain.PosLong && ord.Side == domain.SideBuy) ||
		(posSide == domain.PosShort && ord.Side == domain.SideSell)

	m.mu.Lock()
	defer m.mu.Unlock()

	pos, exists := m.positions[k]

	if isOpening {
		notional := fillPrice * fillSize
		initMargin := notional / ord.Leverage
		if err := m.led.Debit(ord.UserID, ord.IsDemo, domain.BucketTrading, inst.SettleCcy, initMargin+fee, "margin_open", ord.InstID, ord.OrderID, "Open derivative position"); err != nil {
			return nil, err
		}
		if !exists {
			pos = &domain.Position{
				PosID:           fmt.Sprintf("POS%d", posSeq.Add(1)),
				UserID:          ord.UserID,
				IsDemo:          ord.IsDemo,
				InstID:          ord.InstID,
				InstType:        inst.InstType,
				PosSide:         posSide,
				MarginMode:      mgnMode,
				Size:            fillSize,
				AvgPrice:        fillPrice,
				MarkPrice:       fillPrice,
				Leverage:        ord.Leverage,
				Margin:          initMargin,
				MaintMarginRate: inst.MaintMarginRt,
				ADLScore:        2,
				TakeProfitPrice: ord.TakeProfitPrice,
				StopLossPrice:   ord.StopLossPrice,
				UpdatedAt:       domain.NowMs(),
			}
			m.positions[k] = pos
		} else {
			newSize := pos.Size + fillSize
			pos.AvgPrice = (pos.AvgPrice*pos.Size + fillPrice*fillSize) / newSize
			pos.Size = newSize
			pos.Margin += initMargin
			pos.Leverage = ord.Leverage
			if ord.TakeProfitPrice > 0 {
				pos.TakeProfitPrice = ord.TakeProfitPrice
			}
			if ord.StopLossPrice > 0 {
				pos.StopLossPrice = ord.StopLossPrice
			}
			pos.UpdatedAt = domain.NowMs()
		}
		m.recomputePositionLocked(pos, inst)
		cp := *pos
		return &cp, nil
	}

	// Closing existing position
	if !exists || pos.Size <= 1e-12 {
		return nil, fmt.Errorf("no open %s position to close on %s", posSide, ord.InstID)
	}
	closeQty := math.Min(fillSize, pos.Size)
	ratio := closeQty / pos.Size
	releasedMargin := pos.Margin * ratio
	var pnl float64
	if pos.PosSide == domain.PosLong {
		pnl = (fillPrice - pos.AvgPrice) * closeQty
	} else {
		pnl = (pos.AvgPrice - fillPrice) * closeQty
	}
	netReturn := math.Max(0, releasedMargin+pnl-fee)
	_ = m.led.Credit(ord.UserID, ord.IsDemo, domain.BucketTrading, inst.SettleCcy, netReturn, "margin_close", ord.InstID, ord.OrderID, fmt.Sprintf("Close %s PnL %.2f", pos.PosSide, pnl))

	pos.Size -= closeQty
	pos.Margin -= releasedMargin
	pos.RealizedPnL += pnl
	pos.UpdatedAt = domain.NowMs()

	if pos.Size <= 1e-10 {
		delete(m.positions, k)
		cp := *pos
		cp.Size = 0
		return &cp, nil
	}
	m.recomputePositionLocked(pos, inst)
	cp := *pos
	return &cp, nil
}

func (m *Manager) recomputePositionLocked(pos *domain.Position, inst domain.Instrument) {
	mark := m.eng.GetMarkPrice(pos.InstID)
	if mark <= 0 {
		mark = pos.AvgPrice
	}
	pos.MarkPrice = mark
	if pos.PosSide == domain.PosLong {
		pos.UnrealizedPnL = (mark - pos.AvgPrice) * pos.Size
	} else {
		pos.UnrealizedPnL = (pos.AvgPrice - mark) * pos.Size
	}
	if pos.Margin > 0 {
		pos.UnrealizedRatio = (pos.UnrealizedPnL / pos.Margin) * 100
	}
	mmr := inst.MaintMarginRt
	if mmr <= 0 {
		mmr = 0.005
	}
	pos.MaintMarginRate = mmr
	notional := mark * pos.Size
	maintReq := notional * mmr
	// Cross Margin shares the Trading account's available settle-currency balance as additional equity buffer
	effectiveMargin := pos.Margin
	if pos.MarginMode == domain.MarginCross {
		avail := m.led.Available(pos.UserID, pos.IsDemo, domain.BucketTrading, inst.SettleCcy)
		if avail > 0 {
			effectiveMargin += avail
		}
	}
	equity := effectiveMargin + pos.UnrealizedPnL
	if maintReq > 0 {
		pos.MarginRatio = equity / maintReq
	} else {
		pos.MarginRatio = 999
	}

	// Calculate Liquidation Price (Cross uses shared effective margin; Isolated uses position margin only)
	if pos.Size > 0 {
		if pos.PosSide == domain.PosLong {
			liq := pos.AvgPrice - (effectiveMargin-maintReq)/pos.Size
			pos.LiqPrice = math.Max(0, liq)
		} else {
			liq := pos.AvgPrice + (effectiveMargin-maintReq)/pos.Size
			pos.LiqPrice = math.Max(0, liq)
		}
	}

	// ADL score (1-5 lights)
	switch {
	case pos.UnrealizedRatio > 150:
		pos.ADLScore = 5
	case pos.UnrealizedRatio > 80:
		pos.ADLScore = 4
	case pos.UnrealizedRatio > 25:
		pos.ADLScore = 3
	case pos.UnrealizedRatio > 0:
		pos.ADLScore = 2
	default:
		pos.ADLScore = 1
	}
}

func (m *Manager) markToMarketAndLiquidate() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for k, pos := range m.positions {
		inst, ok := m.eng.GetInstrument(pos.InstID)
		if !ok {
			continue
		}
		m.recomputePositionLocked(pos, inst)

		// Check TP / SL auto triggers
		hitTP := pos.TakeProfitPrice > 0 && ((pos.PosSide == domain.PosLong && pos.MarkPrice >= pos.TakeProfitPrice) || (pos.PosSide == domain.PosShort && pos.MarkPrice <= pos.TakeProfitPrice))
		hitSL := pos.StopLossPrice > 0 && ((pos.PosSide == domain.PosLong && pos.MarkPrice <= pos.StopLossPrice) || (pos.PosSide == domain.PosShort && pos.MarkPrice >= pos.StopLossPrice))

		if hitTP || hitSL {
			net := math.Max(0, pos.Margin+pos.UnrealizedPnL)
			reason := "Take Profit triggered"
			if hitSL {
				reason = "Stop Loss triggered"
			}
			_ = m.led.Credit(pos.UserID, pos.IsDemo, domain.BucketTrading, inst.SettleCcy, net, "tpsl_close", pos.InstID, pos.PosID, reason)
			delete(m.positions, k)
			continue
		}

		// Liquidation trigger when MarginRatio <= 1.0 (equity <= maintenance margin)
		if pos.MarginRatio <= 1.0 && pos.Size > 0 {
			// In Cross Margin mode, absorb losses exceeding isolated pos.Margin from shared Trading balance
			if pos.MarginMode == domain.MarginCross && pos.Margin+pos.UnrealizedPnL < 0 {
				deficit := -(pos.Margin + pos.UnrealizedPnL)
				avail := m.led.Available(pos.UserID, pos.IsDemo, domain.BucketTrading, inst.SettleCcy)
				deduct := math.Min(deficit, avail)
				if deduct > 0 {
					_ = m.led.Debit(pos.UserID, pos.IsDemo, domain.BucketTrading, inst.SettleCcy, deduct, "liquidation", pos.InstID, pos.PosID, "Cross margin liquidation deficit settlement")
				}
			}
			m.insuranceFund += math.Max(0, pos.Margin+pos.UnrealizedPnL)
			_ = m.led.Credit(pos.UserID, pos.IsDemo, domain.BucketTrading, inst.SettleCcy, 0, "liquidation", pos.InstID, pos.PosID, fmt.Sprintf("Liquidated %s (%s) at %.2f", pos.PosSide, pos.MarginMode, pos.MarkPrice))
			delete(m.positions, k)
		}
	}

	// Spot Margin 5x LTV auto-liquidation monitor (triggers when debt/collateral >= 90%)
	type userDemoKey struct {
		uid    string
		isDemo bool
	}
	debtByUser := make(map[userDemoKey]float64)
	for _, ln := range m.marginLoans {
		if ln.State != "active" {
			continue
		}
		hrs := math.Max(0.1, float64(domain.NowMs()-ln.CreatedAt)/3600_000.0)
		ln.Interest = math.Round(ln.Principal*ln.HourlyRt*hrs*1e8) / 1e8
		debtByUser[userDemoKey{ln.UserID, ln.IsDemo}] += (ln.Principal + ln.Interest) * m.eng.GetUSDPrice(ln.Currency)
	}
	for uk, totalDebtUSD := range debtByUser {
		ov := m.led.AccountOverview(uk.uid, uk.isDemo, domain.BucketTrading)
		if ov.AdjustedEquityUSD <= 0 || totalDebtUSD/ov.AdjustedEquityUSD >= 0.90 {
			for _, ln := range m.marginLoans {
				if ln.UserID == uk.uid && ln.IsDemo == uk.isDemo && ln.State == "active" {
					repayAmt := ln.Principal + ln.Interest
					avail := m.led.Available(uk.uid, uk.isDemo, domain.BucketTrading, ln.Currency)
					if avail > 0 {
						_ = m.led.Debit(uk.uid, uk.isDemo, domain.BucketTrading, ln.Currency, math.Min(avail, repayAmt), "margin_liquidation", "", ln.LoanID, "Spot Margin LTV >= 90% auto-liquidation")
					}
					ln.State = "liquidated"
				}
			}
		}
	}

	// Update Option positions mark price using live OKX cached quote first, falling back to exact-expiry BS
	for _, op := range m.optPositions {
		if q, ok := m.optQuotes[op.InstID]; ok && q.MarkPrice > 0 {
			op.MarkPrice = q.MarkPrice
			op.Delta = q.Delta
		} else {
			spot := m.eng.GetUSDPrice(op.Underlying)
			if spot <= 0 {
				continue
			}
			T := expiryYears(op.Expiry)
			px, delta, _, _, _ := BlackScholes(op.OptionType == "C", spot, op.Strike, T, 0.04, 0.58)
			op.MarkPrice = math.Round(px*100) / 100
			op.Delta = math.Round(delta*1000) / 1000
		}
		mult := 1.0
		if op.Side == domain.SideSell {
			mult = -1.0
		}
		op.UnrealizedPnL = math.Round((op.MarkPrice-op.EntryPrice)*op.Contracts*mult*100) / 100
	}
}

func (m *Manager) Positions(userID string, isDemo bool) []domain.Position {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]domain.Position, 0)
	for _, pos := range m.positions {
		if pos.UserID != userID || pos.IsDemo != isDemo || pos.Size <= 1e-10 {
			continue
		}
		if inst, ok := m.eng.GetInstrument(pos.InstID); ok {
			m.recomputePositionLocked(pos, inst)
		}
		out = append(out, *pos)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
	return out
}

func (m *Manager) SetPositionTPSL(userID string, isDemo bool, instID string, side domain.PosSide, tp, sl float64) (*domain.Position, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := posKey{userID: userID, isDemo: isDemo, instID: instID, side: side}
	pos, ok := m.positions[k]
	if !ok {
		return nil, fmt.Errorf("position not found")
	}
	pos.TakeProfitPrice = tp
	pos.StopLossPrice = sl
	pos.UpdatedAt = domain.NowMs()
	cp := *pos
	return &cp, nil
}

func (m *Manager) AdjustMargin(userID string, isDemo bool, instID string, side domain.PosSide, delta float64) (*domain.Position, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := posKey{userID: userID, isDemo: isDemo, instID: instID, side: side}
	pos, ok := m.positions[k]
	if !ok {
		return nil, fmt.Errorf("position not found")
	}
	inst, _ := m.eng.GetInstrument(instID)
	if delta > 0 {
		if err := m.led.Debit(userID, isDemo, domain.BucketTrading, inst.SettleCcy, delta, "margin_add", instID, pos.PosID, "Add position margin"); err != nil {
			return nil, err
		}
		pos.Margin += delta
	} else if delta < 0 {
		remove := -delta
		if pos.Margin-remove < pos.MarkPrice*pos.Size*inst.MaintMarginRt*1.5 {
			return nil, fmt.Errorf("cannot reduce margin below safety threshold")
		}
		pos.Margin -= remove
		_ = m.led.Credit(userID, isDemo, domain.BucketTrading, inst.SettleCcy, remove, "margin_reduce", instID, pos.PosID, "Reduce position margin")
	}
	m.recomputePositionLocked(pos, inst)
	cp := *pos
	return &cp, nil
}

func (m *Manager) ClosePositionMarket(userID string, isDemo bool, instID string, side domain.PosSide, closeRatio float64) (*domain.Position, error) {
	if closeRatio <= 0 || closeRatio > 1 {
		closeRatio = 1
	}
	m.mu.RLock()
	k := posKey{userID: userID, isDemo: isDemo, instID: instID, side: side}
	pos, ok := m.positions[k]
	if !ok {
		m.mu.RUnlock()
		return nil, fmt.Errorf("position not found")
	}
	qty := pos.Size * closeRatio
	mark := m.eng.GetMarkPrice(instID)
	mgnMode := pos.MarginMode
	lever := pos.Leverage
	m.mu.RUnlock()

	closeSide := domain.SideSell
	if side == domain.PosShort {
		closeSide = domain.SideBuy
	}
	ord := &domain.Order{
		OrderID:    fmt.Sprintf("CL%d", posSeq.Add(1)),
		UserID:     userID,
		IsDemo:     isDemo,
		InstID:     instID,
		Side:       closeSide,
		PosSide:    side,
		MarginMode: mgnMode,
		OrderType:  domain.OrderMarket,
		Size:       qty,
		Leverage:   lever,
		ReduceOnly: true,
	}
	inst, _ := m.eng.GetInstrument(instID)
	fee := mark * qty * inst.TakerFee
	return m.ApplyFill(ord, mark, qty, fee)
}

// ReversePosition atomically closes an open Long/Short at live mark price and
// immediately opens an equal-sized position in the opposite direction (OKX 一键反手).
func (m *Manager) ReversePosition(userID string, isDemo bool, instID string, side domain.PosSide) (*domain.Position, error) {
	m.mu.RLock()
	k := posKey{userID: userID, isDemo: isDemo, instID: instID, side: side}
	pos, ok := m.positions[k]
	if !ok {
		m.mu.RUnlock()
		return nil, fmt.Errorf("position not found")
	}
	qty := pos.Size
	mgnMode := pos.MarginMode
	lever := pos.Leverage
	m.mu.RUnlock()

	if _, err := m.ClosePositionMarket(userID, isDemo, instID, side, 1.0); err != nil {
		return nil, err
	}

	oppPosSide := domain.PosShort
	oppSide := domain.SideSell
	if side == domain.PosShort {
		oppPosSide = domain.PosLong
		oppSide = domain.SideBuy
	}
	mark := m.eng.GetMarkPrice(instID)
	inst, _ := m.eng.GetInstrument(instID)
	ord := &domain.Order{
		OrderID:    fmt.Sprintf("REV%d", posSeq.Add(1)),
		UserID:     userID,
		IsDemo:     isDemo,
		InstID:     instID,
		Side:       oppSide,
		PosSide:    oppPosSide,
		MarginMode: mgnMode,
		OrderType:  domain.OrderMarket,
		Size:       qty,
		Leverage:   lever,
	}
	return m.ApplyFill(ord, mark, qty, mark*qty*inst.TakerFee)
}

// ===== BLACK-SCHOLES EUROPEAN OPTIONS ENGINE =====

func normCDF(x float64) float64 {
	return 0.5 * (1.0 + math.Erf(x/math.Sqrt2))
}

func normPDF(x float64) float64 {
	return math.Exp(-0.5*x*x) / math.Sqrt(2*math.Pi)
}

// BlackScholes returns (price, delta, gamma, thetaPerDay, vegaPer1PctIV).
func BlackScholes(isCall bool, S, K, T, r, sigma float64) (float64, float64, float64, float64, float64) {
	if T <= 1e-6 || sigma <= 1e-6 || S <= 0 || K <= 0 {
		intr := math.Max(0, S-K)
		if !isCall {
			intr = math.Max(0, K-S)
		}
		return intr, 0, 0, 0, 0
	}
	sqrtT := math.Sqrt(T)
	d1 := (math.Log(S/K) + (r+0.5*sigma*sigma)*T) / (sigma * sqrtT)
	d2 := d1 - sigma*sqrtT
	nd1 := normPDF(d1)
	disc := math.Exp(-r * T)

	var price, delta, theta float64
	if isCall {
		price = S*normCDF(d1) - K*disc*normCDF(d2)
		delta = normCDF(d1)
		theta = (-(S*nd1*sigma)/(2*sqrtT) - r*K*disc*normCDF(d2)) / 365.0
	} else {
		price = K*disc*normCDF(-d2) - S*normCDF(-d1)
		delta = normCDF(d1) - 1.0
		theta = (-(S*nd1*sigma)/(2*sqrtT) + r*K*disc*normCDF(-d2)) / 365.0
	}
	gamma := nd1 / (S * sigma * sqrtT)
	vega := (S * nd1 * sqrtT) / 100.0
	return math.Max(0.01, price), delta, gamma, theta, vega
}

// OptionChain pulls REAL live OKX Options market summary & IVs first, and seamlessly
// falls back to real-spot Black-Scholes pricing when offline or for unlisted assets.
func (m *Manager) OptionChain(underlying string) ([]domain.OptionContract, []string) {
	if underlying == "" {
		underlying = "BTC"
	}
	spot := m.eng.GetUSDPrice(underlying)
	if spot <= 0 {
		spot = 48000
	}
	if feed := m.eng.Feed(); feed != nil {
		if liveContracts, liveExps, err := feed.FetchRealOptionChain(underlying, spot); err == nil && len(liveContracts) > 0 {
			m.mu.Lock()
			for _, c := range liveContracts {
				m.optQuotes[c.InstID] = c
			}
			m.mu.Unlock()
			return liveContracts, liveExps
		}
	}
	now := time.Now().UTC()
	expiries := []struct {
		label string
		days  int
	}{
		{now.AddDate(0, 0, 7).Format("2006-01-02"), 7},
		{now.AddDate(0, 0, 21).Format("2006-01-02"), 21},
		{now.AddDate(0, 0, 60).Format("2006-01-02"), 60},
	}

	step := 2000.0
	baseIV := 0.56
	if underlying == "ETH" {
		step = 100.0
		baseIV = 0.64
	} else if underlying == "SOL" {
		step = 10.0
		baseIV = 0.82
	}
	atm := math.Round(spot/step) * step

	expLabels := make([]string, 0, len(expiries))
	contracts := make([]domain.OptionContract, 0, len(expiries)*18)

	for _, exp := range expiries {
		expLabels = append(expLabels, exp.label)
		T := float64(exp.days) / 365.0
		expTS := now.AddDate(0, 0, exp.days).UnixMilli()

		for kIdx := -4; kIdx <= 4; kIdx++ {
			strike := atm + float64(kIdx)*step
			if strike <= 0 {
				continue
			}
			// Volatility smile: OTM wings carry higher IV
			moneyness := math.Abs(math.Log(strike / spot))
			iv := baseIV + moneyness*0.42 + float64(exp.days)*0.0005

			for _, optType := range []string{"C", "P"} {
				isCall := optType == "C"
				px, delta, gamma, theta, vega := BlackScholes(isCall, spot, strike, T, 0.04, iv)
				spread := math.Max(0.5, px*0.015)
				intr := math.Max(0, spot-strike)
				if !isCall {
					intr = math.Max(0, strike-spot)
				}
				contracts = append(contracts, domain.OptionContract{
					InstID:     fmt.Sprintf("%s-USD-%s-%.0f-%s", underlying, exp.label, strike, optType),
					Underlying: underlying,
					Expiry:     exp.label,
					ExpiryTS:   expTS,
					Strike:     strike,
					OptionType: optType,
					MarkPrice:  math.Round(px*100) / 100,
					BidPrice:   math.Round(math.Max(0.01, px-spread/2)*100) / 100,
					AskPrice:   math.Round((px+spread/2)*100) / 100,
					IV:         math.Round(iv*10000) / 100, // percent e.g. 58.42%
					Delta:      math.Round(delta*1000) / 1000,
					Gamma:      math.Round(gamma*1000000) / 1000000,
					Theta:      math.Round(theta*100) / 100,
					Vega:       math.Round(vega*100) / 100,
					OpenInt:    math.Round((120 + float64(5-absInt(kIdx))*85) * 10) / 10,
					Vol24h:     math.Round((40 + float64(5-absInt(kIdx))*32) * 10) / 10,
					SpotPrice:  spot,
					Intrinsic:  math.Round(intr*100) / 100,
					TimeValue:  math.Round(math.Max(0, px-intr)*100) / 100,
				})
			}
		}
	}
	return contracts, expLabels
}

func expiryYears(expiry string) float64 {
	if expiry != "" {
		if t, err := time.Parse("2006-01-02", expiry); err == nil {
			days := time.Until(t).Hours() / 24.0
			if days > 0.1 {
				return days / 365.0
			}
			return 0.5 / 365.0
		}
	}
	return 14.0 / 365.0
}

func (m *Manager) resolveOptionQuote(instID, underlying, expiry, optType string, strike float64) (bid, mark, ask, delta float64) {
	m.mu.RLock()
	q, ok := m.optQuotes[instID]
	m.mu.RUnlock()
	if !ok && underlying != "" {
		// Populate live cache on demand if user trades before viewing chain
		_, _ = m.OptionChain(underlying)
		m.mu.RLock()
		q, ok = m.optQuotes[instID]
		m.mu.RUnlock()
	}
	if ok && q.MarkPrice > 0 {
		bid = q.BidPrice
		mark = q.MarkPrice
		ask = q.AskPrice
		if bid <= 0 {
			bid = math.Max(0.01, mark*0.98)
		}
		if ask <= 0 {
			ask = mark * 1.02
		}
		return bid, mark, ask, q.Delta
	}
	spot := m.eng.GetUSDPrice(underlying)
	if spot <= 0 {
		spot = 48000
	}
	px, d, _, _, _ := BlackScholes(optType == "C", spot, strike, expiryYears(expiry), 0.04, 0.58)
	spread := math.Max(0.5, px*0.015)
	return math.Max(0.01, px-spread/2), px, px + spread/2, d
}

func (m *Manager) TradeOption(userID string, isDemo bool, instID, underlying, expiry, optType string, strike float64, side domain.Side, contracts float64) (*domain.OptionPosition, error) {
	if contracts <= 0 {
		return nil, fmt.Errorf("contracts must be positive")
	}
	spot := m.eng.GetUSDPrice(underlying)
	bidPx, markPx, askPx, delta := m.resolveOptionQuote(instID, underlying, expiry, optType, strike)

	var entryPx, marginLock float64
	if side == domain.SideBuy {
		entryPx = askPx
		cost := entryPx * contracts
		fee := math.Min(cost*0.125, spot*contracts*0.0003)
		if err := m.led.Debit(userID, isDemo, domain.BucketTrading, "USDT", cost+fee, "option_buy", instID, "", fmt.Sprintf("Buy %.2f %s @ $%.2f", contracts, instID, entryPx)); err != nil {
			return nil, err
		}
	} else {
		// Short option: lock initial margin (OKX-style max(15% spot, 10% spot + mark)) and credit received bid premium
		entryPx = bidPx
		premium := entryPx * contracts
		fee := math.Min(premium*0.125, spot*contracts*0.0003)
		marginLock = math.Round(math.Max(0.15*spot, 0.10*spot+markPx)*contracts*100) / 100
		if err := m.led.Debit(userID, isDemo, domain.BucketTrading, "USDT", marginLock+fee, "option_sell_margin", instID, "", fmt.Sprintf("Lock short option margin for %.2f %s", contracts, instID)); err != nil {
			return nil, err
		}
		_ = m.led.Credit(userID, isDemo, domain.BucketTrading, "USDT", premium, "option_premium", instID, "", fmt.Sprintf("Receive premium %.2f %s @ $%.2f", contracts, instID, entryPx))
	}

	op := &domain.OptionPosition{
		ID:            fmt.Sprintf("OPT%d", posSeq.Add(1)),
		UserID:        userID,
		IsDemo:        isDemo,
		InstID:        instID,
		Underlying:    underlying,
		Strike:        strike,
		Expiry:        expiry,
		OptionType:    optType,
		Side:          side,
		Contracts:     contracts,
		EntryPrice:    math.Round(entryPx*100) / 100,
		MarkPrice:     math.Round(markPx*100) / 100,
		Margin:        marginLock,
		UnrealizedPnL: math.Round((markPx-entryPx)*contracts*func() float64 { if side == domain.SideSell { return -1 }; return 1 }()*100) / 100,
		Delta:         math.Round(delta*1000) / 1000,
		CreatedAt:     domain.NowMs(),
	}
	m.mu.Lock()
	m.optPositions[op.ID] = op
	m.mu.Unlock()
	cp := *op
	return &cp, nil
}

func (m *Manager) OptionPositions(userID string, isDemo bool) []domain.OptionPosition {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.OptionPosition, 0)
	for _, op := range m.optPositions {
		if op.UserID == userID && op.IsDemo == isDemo {
			out = append(out, *op)
		}
	}
	return out
}

func (m *Manager) CloseOptionPosition(userID string, isDemo bool, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	op, ok := m.optPositions[id]
	if !ok || op.UserID != userID || op.IsDemo != isDemo {
		return fmt.Errorf("option position not found")
	}
	if op.Side == domain.SideSell {
		// Seller buys back option at mark price from locked margin; round-trip PnL = (entry - mark)*contracts
		buyback := op.MarkPrice * op.Contracts
		netReturn := math.Max(0, op.Margin-buyback)
		_ = m.led.Credit(userID, isDemo, domain.BucketTrading, "USDT", netReturn, "option_close_short", op.InstID, op.ID, fmt.Sprintf("Close short option (buyback $%.2f)", buyback))
	} else {
		payout := math.Max(0, op.MarkPrice*op.Contracts)
		_ = m.led.Credit(userID, isDemo, domain.BucketTrading, "USDT", payout, "option_close_long", op.InstID, op.ID, fmt.Sprintf("Close long option ($%.2f)", payout))
	}
	delete(m.optPositions, id)
	return nil
}

// ===== SPOT MARGIN BORROW / REPAY =====

func (m *Manager) MarginBorrow(userID string, isDemo bool, ccy string, amount float64) (*domain.MarginBorrowRecord, error) {
	if amount <= 0 {
		return nil, fmt.Errorf("borrow amount must be positive")
	}
	ov := m.led.AccountOverview(userID, isDemo, domain.BucketTrading)
	borrowUSD := amount * m.eng.GetUSDPrice(ccy)
	if ov.AdjustedEquityUSD*4.0 < borrowUSD {
		return nil, fmt.Errorf("exceeds 5x Spot Margin borrowing capacity (available collateral $%.2f)", ov.AdjustedEquityUSD)
	}
	if err := m.led.Credit(userID, isDemo, domain.BucketTrading, ccy, amount, "margin_borrow", "", "", fmt.Sprintf("Spot Margin borrow %.4f %s", amount, ccy)); err != nil {
		return nil, err
	}
	rec := &domain.MarginBorrowRecord{
		LoanID:    fmt.Sprintf("MB%d", posSeq.Add(1)),
		UserID:    userID,
		IsDemo:    isDemo,
		Currency:  ccy,
		Principal: amount,
		HourlyRt:  0.000012, // ~10.5% APR
		State:     "active",
		CreatedAt: domain.NowMs(),
	}
	m.mu.Lock()
	m.marginLoans[rec.LoanID] = rec
	m.mu.Unlock()
	cp := *rec
	return &cp, nil
}

func (m *Manager) MarginRepay(userID string, isDemo bool, loanID string) (*domain.MarginBorrowRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.marginLoans[loanID]
	if !ok || rec.UserID != userID || rec.IsDemo != isDemo || rec.State != "active" {
		return nil, fmt.Errorf("active margin loan not found")
	}
	hrs := math.Max(1, float64(domain.NowMs()-rec.CreatedAt)/3600_000.0)
	interest := math.Round(rec.Principal*rec.HourlyRt*hrs*1e8) / 1e8
	total := rec.Principal + interest
	if err := m.led.Debit(userID, isDemo, domain.BucketTrading, rec.Currency, total, "margin_repay", "", rec.LoanID, fmt.Sprintf("Spot Margin repay %.4f %s", total, rec.Currency)); err != nil {
		return nil, err
	}
	rec.Interest = interest
	rec.State = "repaid"
	cp := *rec
	return &cp, nil
}

func (m *Manager) MarginLiabilities(userID string, isDemo bool) []domain.MarginBorrowRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.MarginBorrowRecord, 0)
	for _, r := range m.marginLoans {
		if r.UserID == userID && r.IsDemo == isDemo {
			out = append(out, *r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out
}

type PersistedDerivatives struct {
	Positions    []domain.Position           `json:"positions"`
	OptPositions []domain.OptionPosition     `json:"optPositions"`
	MarginLoans  []domain.MarginBorrowRecord `json:"marginLoans"`
}

func (m *Manager) ExportState() PersistedDerivatives {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := PersistedDerivatives{
		Positions:    make([]domain.Position, 0, len(m.positions)),
		OptPositions: make([]domain.OptionPosition, 0, len(m.optPositions)),
		MarginLoans:  make([]domain.MarginBorrowRecord, 0, len(m.marginLoans)),
	}
	for _, p := range m.positions {
		out.Positions = append(out.Positions, *p)
	}
	for _, o := range m.optPositions {
		out.OptPositions = append(out.OptPositions, *o)
	}
	for _, r := range m.marginLoans {
		out.MarginLoans = append(out.MarginLoans, *r)
	}
	return out
}

func (m *Manager) ImportState(st PersistedDerivatives) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range st.Positions {
		cp := p
		m.positions[posKey{userID: p.UserID, isDemo: p.IsDemo, instID: p.InstID, side: p.PosSide}] = &cp
	}
	for _, o := range st.OptPositions {
		cp := o
		m.optPositions[o.ID] = &cp
	}
	for _, r := range st.MarginLoans {
		cp := r
		m.marginLoans[r.LoanID] = &cp
	}
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
