package strategy

import (
	"fmt"

	"github.com/shopspring/decimal"
)

// EvaluateMakerTaker converts a near-miss / fee-erased multi-leg opportunity into a $0-Maker-fee hybrid opportunity.
// Strategy: Rest a POST_ONLY passive limit order on the single highest-spread or highest-fee leg (paying $0 Maker fee!),
// and execute the remaining legs immediately via parallel FOK Taker once the Maker leg fills.
func EvaluateMakerTaker(base Opportunity, maxCapital, minEdgeBps decimal.Decimal) (Opportunity, bool) {
	if len(base.Legs) < 2 || base.RejectReason == "WAITING_BOOK" || base.RejectReason == "EMPTY_SIDE" {
		return Opportunity{}, false
	}
	// Only construct Maker-Taker for pure buy-bundle arb (NR-YES, NR-NO, MONO, PAIR) where Maker buys passively.
	if base.Kind != KindNegRiskYes && base.Kind != KindNegRiskNo && base.Kind != KindThreshold && base.Kind != KindManualPair {
		return Opportunity{}, false
	}

	// Pick the best candidate leg to quote passively as Maker:
	// Maximize (SpreadImprovement + TakerFeeSaved) while ensuring a valid post-only price strictly below BestAsk!
	bestIdx := -1
	bestSave := decZero
	var bestPostPrice decimal.Decimal

	for i, lg := range base.Legs {
		if lg.Side != "buy" || len(lg.Book.Asks) == 0 {
			continue
		}
		tick := lg.Book.TickSize
		if !tick.IsPositive() {
			tick = decimal.New(1, -2)
		}
		bestAsk := lg.Book.Asks[0].Price
		// Post-only buy price: improve BestBid by 1 tick, capped strictly at BestAsk - tick so it never crosses!
		postPrice := bestAsk.Sub(tick)
		if len(lg.Book.Bids) > 0 {
			bidPlus := lg.Book.Bids[0].Price.Add(tick)
			if bidPlus.LessThan(postPrice) {
				postPrice = bidPlus
			}
		}
		if !postPrice.IsPositive() || !postPrice.LessThan(bestAsk) {
			continue
		}
		// Per-share savings = (bestAsk - postPrice) + TakerFee(1, bestAsk, feeRate)
		saved := bestAsk.Sub(postPrice).Add(CalcFee(decOne, bestAsk, lg.Market.FeeRate))
		if saved.GreaterThan(bestSave) {
			bestSave = saved
			bestIdx = i
			bestPostPrice = postPrice
		}
	}
	if bestIdx < 0 {
		return Opportunity{}, false
	}

	// Determine feasible share quantity Q (at least minOrderSize and $1 notional on each leg).
	q := base.Shares
	if !q.IsPositive() {
		q = decimal.NewFromInt(5)
	}
	minQ := q
	for i, lg := range base.Legs {
		if lg.MinOrder.GreaterThan(minQ) {
			minQ = lg.MinOrder
		}
		p := bestPostPrice
		if i != bestIdx && len(lg.Book.Asks) > 0 {
			p = lg.Book.Asks[0].Price
		}
		if p.IsPositive() {
			req := minNotional.Div(p).Ceil()
			if req.GreaterThan(minQ) {
				minQ = req
			}
		}
	}
	q = minQ

	legs := make([]LegSpec, len(base.Legs))
	copy(legs, base.Legs)

	totalNotional := decZero
	totalFees := decZero
	for i := range legs {
		lg := &legs[i]
		if i == bestIdx {
			lg.IsMaker = true
			lg.MakerPrice = bestPostPrice
			notional := q.Mul(bestPostPrice)
			lg.Sweep = SweepResult{
				Fills:      []FillLevel{{Price: bestPostPrice, Shares: q, Fee: decZero}}, // $0 Maker fee!
				Shares:     q,
				Notional:   notional,
				Fees:       decZero,
				LimitPrice: bestPostPrice,
				VWAP:       bestPostPrice,
			}
			totalNotional = totalNotional.Add(notional)
			continue
		}
		sw := SweepBook(lg.Book.Asks, "buy", q, decZero, lg.Market.FeeRate)
		lg.Sweep = sw
		if !sw.Shares.Equal(q) {
			return Opportunity{}, false
		}
		totalNotional = totalNotional.Add(sw.Notional)
		totalFees = totalFees.Add(sw.Fees)
	}

	totalCost := totalNotional.Add(totalFees)
	payoutTotal := base.PayoutPerUnit.Mul(q)
	grossProfit := payoutTotal.Sub(totalNotional)
	netProfit := payoutTotal.Sub(totalCost)
	if !totalNotional.IsPositive() {
		return Opportunity{}, false
	}
	netEdgeBps := netProfit.Div(totalNotional).Mul(decTenK).Round(2)
	grossEdgeBps := grossProfit.Div(totalNotional).Mul(decTenK).Round(2)

	// Only surface Maker-Taker opportunities that are meaningfully positive or near-positive (> -25 bps).
	if netEdgeBps.LessThan(decimal.NewFromInt(-25)) {
		return Opportunity{}, false
	}

	opp := Opportunity{
		ID:            "mk:" + base.ID,
		Kind:          KindMakerTaker,
		EventSlug:     base.EventSlug,
		EventTitle:    base.EventTitle,
		Summary:       fmt.Sprintf("Maker(%s @%s, 0%% fee) + Taker %d legs", legs[bestIdx].Market.DisplayLabel(), bestPostPrice.StringFixed(3), len(legs)-1),
		Legs:          legs,
		Shares:        q,
		PayoutPerUnit: base.PayoutPerUnit,
		TotalCost:     totalCost,
		GrossCost:     totalNotional,
		TotalFees:     totalFees,
		GrossProfit:   grossProfit,
		NetProfit:     netProfit,
		NetEdgeBps:    netEdgeBps,
		GrossEdgeBps:  grossEdgeBps,
		FeeRateMax:    base.FeeRateMax,
	}

	switch {
	case !netProfit.IsPositive():
		opp.RejectReason = "NEGATIVE_EDGE"
	case netEdgeBps.LessThan(minEdgeBps):
		opp.RejectReason = "BELOW_MIN_EDGE"
	case maxCapital.IsPositive() && totalCost.GreaterThan(maxCapital):
		opp.RejectReason = "CAPITAL_LIMIT"
	default:
		opp.Executable = true
		opp.MaxExecutable = q
	}
	return opp, true
}
