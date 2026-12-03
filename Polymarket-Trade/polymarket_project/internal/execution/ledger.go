package execution

import (
	"fmt"
	"sync"
	"time"

	"Polymarket/internal/strategy"

	"github.com/shopspring/decimal"
)

// Ledger tracks multi-position portfolio cash, fees, locked arb profits, realized PnL, and circuit breaker state.
type Ledger struct {
	mu             sync.RWMutex
	initialCapital decimal.Decimal
	cash           decimal.Decimal
	realizedPnL    decimal.Decimal
	totalFees      decimal.Decimal
	positions      []Position
	trades         []TradeRecord
	circuitTripped bool
	circuitReason  string
	mergedCount    int
	unwoundCount   int
}

func NewLedger(initialCapital decimal.Decimal) *Ledger {
	return &Ledger{
		initialCapital: initialCapital,
		cash:           initialCapital,
	}
}

func (l *Ledger) Cash() decimal.Decimal {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.cash
}

func (l *Ledger) OpenPositionCount() int {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return len(l.positions)
}

func (l *Ledger) IsCircuitTripped() bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.circuitTripped
}

// RecordMergedArb books an immediately settled/converted arbitrage (NR-YES, NR-NO, NR-CONV).
func (l *Ledger) RecordMergedArb(
	id string,
	opp strategy.Opportunity,
	legs []OrderReceipt,
	payoutTotal decimal.Decimal,
	reason string,
) TradeRecord {
	l.mu.Lock()
	defer l.mu.Unlock()

	buyCost := decimal.Zero
	sellProceeds := decimal.Zero
	fees := decimal.Zero
	for _, lg := range legs {
		fees = fees.Add(lg.Fees)
		if lg.Side == "buy" {
			buyCost = buyCost.Add(lg.Notional).Add(lg.Fees)
		} else {
			sellProceeds = sellProceeds.Add(lg.Notional).Sub(lg.Fees)
		}
	}
	netCost := buyCost.Sub(sellProceeds)
	realized := payoutTotal.Sub(netCost)

	l.cash = l.cash.Add(realized)
	l.realizedPnL = l.realizedPnL.Add(realized)
	l.totalFees = l.totalFees.Add(fees)
	l.mergedCount++

	rec := TradeRecord{
		ID:          id,
		Timestamp:   time.Now(),
		Kind:        opp.Kind,
		EventTitle:  opp.EventTitle,
		Summary:     opp.Summary,
		Status:      "MERGED",
		Shares:      opp.Shares,
		QuotedEdge:  opp.NetEdgeBps,
		TotalCost:   netCost,
		TotalFees:   fees,
		Payout:      payoutTotal,
		RealizedPnL: realized,
		Reason:      reason,
		Legs:        legs,
	}
	l.appendTradeLocked(rec)
	return rec
}

// RecordHeldArb books a fully hedged bundle held until market resolution (MONO / PAIR).
func (l *Ledger) RecordHeldArb(
	id string,
	opp strategy.Opportunity,
	legs []OrderReceipt,
	payoutFloor decimal.Decimal,
	reason string,
) TradeRecord {
	l.mu.Lock()
	defer l.mu.Unlock()

	totalCost := decimal.Zero
	fees := decimal.Zero
	for _, lg := range legs {
		fees = fees.Add(lg.Fees)
		if lg.Side == "buy" {
			totalCost = totalCost.Add(lg.Notional).Add(lg.Fees)
		} else {
			totalCost = totalCost.Sub(lg.Notional.Sub(lg.Fees))
		}
	}
	locked := payoutFloor.Sub(totalCost)

	l.cash = l.cash.Sub(totalCost)
	l.totalFees = l.totalFees.Add(fees)
	l.positions = append(l.positions, Position{
		ID:           id,
		OpenedAt:     time.Now(),
		Kind:         opp.Kind,
		EventTitle:   opp.EventTitle,
		Summary:      opp.Summary,
		Shares:       opp.Shares,
		CostBasis:    totalCost,
		PayoutFloor:  payoutFloor,
		LockedProfit: locked,
		Legs:         legs,
	})

	rec := TradeRecord{
		ID:         id,
		Timestamp:  time.Now(),
		Kind:       opp.Kind,
		EventTitle: opp.EventTitle,
		Summary:    opp.Summary,
		Status:     "HOLD_HEDGED",
		Shares:     opp.Shares,
		QuotedEdge: opp.NetEdgeBps,
		TotalCost:  totalCost,
		TotalFees:  fees,
		Payout:     payoutFloor,
		LockedPnL:  locked,
		Reason:     reason,
		Legs:       legs,
	}
	l.appendTradeLocked(rec)
	return rec
}

// RecordUnwoundLegging books a partial-group failure that was immediately unwound/hedged back to flat.
func (l *Ledger) RecordUnwoundLegging(
	id string,
	opp strategy.Opportunity,
	filledLegs []OrderReceipt,
	hedgeLegs []OrderReceipt,
	allHedged bool,
	reason string,
	maxDailyLoss decimal.Decimal,
) TradeRecord {
	l.mu.Lock()
	defer l.mu.Unlock()

	cashDelta := decimal.Zero
	fees := decimal.Zero
	for _, lg := range filledLegs {
		fees = fees.Add(lg.Fees)
		if lg.Side == "buy" {
			cashDelta = cashDelta.Sub(lg.Notional).Sub(lg.Fees)
		} else {
			cashDelta = cashDelta.Add(lg.Notional).Sub(lg.Fees)
		}
	}
	for _, hg := range hedgeLegs {
		if !hg.Filled {
			continue
		}
		fees = fees.Add(hg.Fees)
		if hg.Side == "sell" {
			cashDelta = cashDelta.Add(hg.Notional).Sub(hg.Fees)
		} else {
			cashDelta = cashDelta.Sub(hg.Notional).Sub(hg.Fees)
		}
	}

	l.cash = l.cash.Add(cashDelta)
	l.realizedPnL = l.realizedPnL.Add(cashDelta)
	l.totalFees = l.totalFees.Add(fees)
	l.unwoundCount++

	status := "UNWOUND_LOSS"
	if !allHedged {
		status = "HEDGE_FAILED"
		l.circuitTripped = true
		l.circuitReason = "Unhedged residual leg exposure; manual check required"
	} else if maxDailyLoss.IsPositive() && l.realizedPnL.LessThanOrEqual(maxDailyLoss.Neg()) {
		l.circuitTripped = true
		l.circuitReason = fmt.Sprintf("Daily loss limit -$%s reached (PnL $%s)", maxDailyLoss.StringFixed(2), l.realizedPnL.StringFixed(4))
	}

	rec := TradeRecord{
		ID:          id,
		Timestamp:   time.Now(),
		Kind:        opp.Kind,
		EventTitle:  opp.EventTitle,
		Summary:     opp.Summary,
		Status:      status,
		Shares:      opp.Shares,
		QuotedEdge:  opp.NetEdgeBps,
		TotalFees:   fees,
		RealizedPnL: cashDelta,
		Reason:      reason,
		Legs:        filledLegs,
		HedgeLegs:   hedgeLegs,
	}
	l.appendTradeLocked(rec)
	return rec
}

func (l *Ledger) appendTradeLocked(rec TradeRecord) {
	l.trades = append([]TradeRecord{rec}, l.trades...)
	if len(l.trades) > 200 {
		l.trades = l.trades[:200]
	}
}

func (l *Ledger) Snapshot() PortfolioSnapshot {
	l.mu.RLock()
	defer l.mu.RUnlock()

	locked := decimal.Zero
	costBasis := decimal.Zero
	for _, p := range l.positions {
		locked = locked.Add(p.LockedProfit)
		costBasis = costBasis.Add(p.CostBasis)
	}
	posCopy := append([]Position(nil), l.positions...)
	trCopy := append([]TradeRecord(nil), l.trades...)

	return PortfolioSnapshot{
		InitialCapital:  l.initialCapital,
		Cash:            l.cash,
		RealizedPnL:     l.realizedPnL,
		LockedArbPnL:    locked,
		TotalFees:       l.totalFees,
		OpenCostBasis:   costBasis,
		OpenPositions:   posCopy,
		Trades:          trCopy,
		CircuitTripped:  l.circuitTripped,
		CircuitReason:   l.circuitReason,
		ExecutionsTotal: len(l.trades),
		MergedCount:     l.mergedCount,
		UnwoundCount:    l.unwoundCount,
	}
}
