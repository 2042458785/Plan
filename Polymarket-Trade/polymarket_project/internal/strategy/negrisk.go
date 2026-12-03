package strategy

import (
	"fmt"

	"Polymarket/internal/orderbook"
	"Polymarket/internal/polymarket"

	"github.com/shopspring/decimal"
)

// ActiveNegRiskMarkets strictly validates a non-augmented NegRisk event and returns its live active legs.
// Already-eliminated outcomes (closed & resolved as YesPayout==0) safely drop out of the active probability simplex;
// any unresolved-closed, unknown-fee, placeholder/Other, or augmented event is strictly rejected.
func ActiveNegRiskMarkets(ev polymarket.Event, books *orderbook.Manager) ([]polymarket.Market, bool, string) {
	if !ev.NegRisk {
		return nil, false, "NOT_NEGRISK"
	}
	if ev.NegRiskAugmented {
		return nil, false, "AUGMENTED_NEGRISK"
	}
	if len(ev.Markets) < 2 {
		return nil, false, "TOO_FEW_LEGS"
	}
	if ev.TotalRawMarkets > 0 && len(ev.Markets) != ev.TotalRawMarkets {
		return nil, false, "INCOMPLETE_OUTCOMES"
	}
	seenCond := make(map[string]struct{}, len(ev.Markets))
	active := make([]polymarket.Market, 0, len(ev.Markets))
	for _, m := range ev.Markets {
		if m.NegRiskOther {
			return nil, false, "OTHER_PLACEHOLDER"
		}
		if _, dup := seenCond[m.ConditionID]; dup {
			return nil, false, "DUPLICATE_CONDITION"
		}
		seenCond[m.ConditionID] = struct{}{}
		if m.Closed {
			// Safely exclude an outcome only if officially resolved NO (0 payout).
			if m.YesPayout != nil && m.YesPayout.IsZero() {
				continue
			}
			return nil, false, "CLOSED_NONZERO_LEG"
		}
		if !m.AcceptingOrders || !m.FeeKnown {
			return nil, false, "INACTIVE_OR_UNKNOWN_FEE"
		}
		if books != nil && books.IsConditionClosed(m.ConditionID) {
			return nil, false, "MARKET_RESOLVED"
		}
		active = append(active, m)
	}
	if len(active) < 2 {
		return nil, false, "TOO_FEW_ACTIVE_LEGS"
	}
	return active, true, ""
}

// ValidateNegRiskComplete strictly verifies that an event is a complete, non-augmented NegRisk group.
func ValidateNegRiskComplete(ev polymarket.Event, books *orderbook.Manager) (bool, string) {
	_, ok, reason := ActiveNegRiskMarkets(ev, books)
	return ok, reason
}

// EvaluateNegRisk evaluates NR-YES, NR-NO, and NR-CONV on a single validated NegRisk event.
func EvaluateNegRisk(
	ev polymarket.Event,
	books *orderbook.Manager,
	enableYes, enableNo, enableConv bool,
	maxCapital, minEdgeBps, fixedShares decimal.Decimal,
) []Opportunity {
	active, ok, _ := ActiveNegRiskMarkets(ev, books)
	if !ok {
		return nil
	}

	n := len(active)
	out := make([]Opportunity, 0, 3)

	// 1. NR-YES: Buy Yes on all N active mutually exclusive outcomes -> Guaranteed $1 payout.
	if enableYes {
		legs := make([]LegSpec, n)
		for i, m := range active {
			snap, _ := books.Snapshot(m.YesToken)
			legs[i] = LegSpec{
				Market:  m,
				Outcome: "Yes",
				Token:   m.YesToken,
				Side:    "buy",
				Book:    snap,
			}
		}
		opp := EvaluateCandidate(
			fmt.Sprintf("nr-yes:%s", ev.Slug),
			KindNegRiskYes,
			ev.Slug, ev.Title,
			fmt.Sprintf("Buy all %d YES -> $1.00", n),
			legs, decOne, maxCapital, minEdgeBps, fixedShares,
		)
		out = append(out, opp)
	}

	// 2. NR-NO: Buy No on all N active outcomes (N >= 3) -> Guaranteed $(N-1) payout (convertible via NegRiskAdapter).
	if enableNo && n >= 3 {
		legs := make([]LegSpec, n)
		for i, m := range active {
			snap, _ := books.Snapshot(m.NoToken)
			legs[i] = LegSpec{
				Market:  m,
				Outcome: "No",
				Token:   m.NoToken,
				Side:    "buy",
				Book:    snap,
			}
		}
		payout := decimal.NewFromInt(int64(n - 1))
		opp := EvaluateCandidate(
			fmt.Sprintf("nr-no:%s", ev.Slug),
			KindNegRiskNo,
			ev.Slug, ev.Title,
			fmt.Sprintf("Buy all %d NO -> $%d.00", n, n-1),
			legs, payout, maxCapital, minEdgeBps, fixedShares,
		)
		out = append(out, opp)
	}

	// 3. NR-CONV: For each leg j, Buy No_j -> NegRiskAdapter.convertPositions -> Sell all other Yes_{i!=j}.
	// Keep only the single best-edge conversion candidate per event so the scanner table stays clean.
	if enableConv && n >= 3 {
		var bestConv *Opportunity
		for j, target := range active {
			legs := make([]LegSpec, 0, n)
			noSnap, _ := books.Snapshot(target.NoToken)
			legs = append(legs, LegSpec{
				Market:  target,
				Outcome: "No",
				Token:   target.NoToken,
				Side:    "buy",
				Book:    noSnap,
			})
			for i, other := range active {
				if i == j {
					continue
				}
				yesSnap, _ := books.Snapshot(other.YesToken)
				legs = append(legs, LegSpec{
					Market:  other,
					Outcome: "Yes",
					Token:   other.YesToken,
					Side:    "sell",
					Book:    yesSnap,
				})
			}
			cand := EvaluateCandidate(
				fmt.Sprintf("nr-conv:%s:%s", ev.Slug, target.Slug),
				KindNegRiskConvert,
				ev.Slug, ev.Title,
				fmt.Sprintf("Buy NO(%s) -> Convert -> Sell %d YES", target.DisplayLabel(), n-1),
				legs, decZero, maxCapital, minEdgeBps, fixedShares,
			)
			if bestConv == nil || cand.NetEdgeBps.GreaterThan(bestConv.NetEdgeBps) {
				cp := cand
				bestConv = &cp
			}
		}
		if bestConv != nil {
			out = append(out, *bestConv)
		}
	}

	return out
}
