package strategy

import (
	"slices"

	"Polymarket/internal/orderbook"
	"Polymarket/internal/polymarket"

	"github.com/shopspring/decimal"
)

var (
	decZero     = decimal.Zero
	decOne      = decimal.NewFromInt(1)
	decTenK     = decimal.NewFromInt(10000)
	minNotional = decimal.NewFromInt(1) // Polymarket $1 minimum notional on market buys
)

// Kind identifies which structural arbitrage strategy produced an opportunity.
type Kind string

const (
	KindNegRiskYes     Kind = "NR-YES"
	KindNegRiskNo      Kind = "NR-NO"
	KindNegRiskConvert Kind = "NR-CONV"
	KindThreshold      Kind = "MONO"
	KindManualPair     Kind = "PAIR"
	KindMakerTaker     Kind = "MK-HYB"
	KindDataCrypto     Kind = "DATA-CR"
	KindDataWeather    Kind = "DATA-WX"
)

// LegSpec describes one required leg of a multi-leg arbitrage trade.
type LegSpec struct {
	Market     polymarket.Market
	Outcome    string // "Yes" or "No"
	Token      string
	Side       string // "buy" or "sell"
	IsMaker    bool   // true = POST_ONLY passive limit order ($0 Maker fee!)
	MakerPrice decimal.Decimal
	Book       orderbook.BookSnapshot
	Sweep      SweepResult
	MinOrder   decimal.Decimal
}

// SweepResult is the exact decimal execution cost/proceeds of sweeping a book side for Shares.
type SweepResult struct {
	Fills      []FillLevel
	Shares     decimal.Decimal
	Notional   decimal.Decimal
	Fees       decimal.Decimal
	LimitPrice decimal.Decimal
	VWAP       decimal.Decimal
}

// FillLevel is a single price-level fill inside a sweep.
type FillLevel struct {
	Price  decimal.Decimal
	Shares decimal.Decimal
	Fee    decimal.Decimal
}

// CashCost returns net cash outflow (positive for buy, negative for sell proceeds).
func (s SweepResult) BuyTotalCost() decimal.Decimal {
	return s.Notional.Add(s.Fees)
}

func (s SweepResult) SellNetProceeds() decimal.Decimal {
	return s.Notional.Sub(s.Fees)
}

// Opportunity is a fully evaluated multi-leg arbitrage candidate (executable or near-miss diagnostic).
type Opportunity struct {
	ID            string          `json:"id"`
	Kind          Kind            `json:"kind"`
	EventSlug     string          `json:"event_slug"`
	EventTitle    string          `json:"event_title"`
	Summary       string          `json:"summary"`
	Legs          []LegSpec       `json:"-"`
	Shares        decimal.Decimal `json:"shares"`
	PayoutPerUnit decimal.Decimal `json:"payout_per_unit"`
	TotalCost     decimal.Decimal `json:"total_cost"`   // Net cash required (buy cost - sell proceeds)
	GrossCost     decimal.Decimal `json:"gross_cost"`   // Before fees
	TotalFees     decimal.Decimal `json:"total_fees"`
	GrossProfit   decimal.Decimal `json:"gross_profit"` // Payout*Shares - GrossCost
	NetProfit     decimal.Decimal `json:"net_profit"`   // Payout*Shares - TotalCost
	NetEdgeBps    decimal.Decimal `json:"net_edge_bps"` // NetProfit / max(BuyNotional, Payout*Shares) * 10000
	GrossEdgeBps  decimal.Decimal `json:"gross_edge_bps"`
	MaxExecutable decimal.Decimal `json:"max_executable"`
	FeeRateMax    decimal.Decimal `json:"fee_rate_max"`
	FairProb      decimal.Decimal `json:"fair_prob,omitempty"` // For DATA-CR / DATA-WX external fair-value models
	RiskNote      string          `json:"risk_note,omitempty"` // AI rule audit warning or News kill-switch note
	Executable    bool            `json:"executable"`
	RejectReason  string          `json:"reject_reason"`
}

// CalcFee computes Polymarket's exact taker fee: C * feeRate * p * (1 - p), rounded to 5 decimals.
func CalcFee(shares, price, rate decimal.Decimal) decimal.Decimal {
	if !rate.IsPositive() || !shares.IsPositive() {
		return decZero
	}
	return shares.Mul(rate).Mul(price).Mul(decOne.Sub(price)).Round(5)
}

// SweepBook simulates a taker sweep against sorted levels (asks ascending for "buy", bids descending for "sell").
func SweepBook(levels []polymarket.Level, side string, shares, limit, feeRate decimal.Decimal) SweepResult {
	var res SweepResult
	if !shares.IsPositive() || len(levels) == 0 {
		return res
	}
	remaining := shares
	for _, lv := range levels {
		if !lv.Price.IsPositive() || !lv.Price.LessThan(decOne) || !lv.Size.IsPositive() {
			continue
		}
		if limit.IsPositive() {
			if side == "buy" && lv.Price.GreaterThan(limit) {
				break
			}
			if side == "sell" && lv.Price.LessThan(limit) {
				break
			}
		}
		take := decimal.Min(remaining, lv.Size)
		fee := CalcFee(take, lv.Price, feeRate)
		res.Fills = append(res.Fills, FillLevel{Price: lv.Price, Shares: take, Fee: fee})
		res.Shares = res.Shares.Add(take)
		res.Notional = res.Notional.Add(take.Mul(lv.Price))
		res.Fees = res.Fees.Add(fee)
		res.LimitPrice = lv.Price
		remaining = remaining.Sub(take)
		if remaining.IsZero() {
			break
		}
	}
	if res.Shares.IsPositive() {
		res.VWAP = res.Notional.DivRound(res.Shares, 6)
	}
	return res
}

// EvaluateCandidate performs dynamic optimal sizing over a set of legs and returns a complete Opportunity diagnostic.
func EvaluateCandidate(
	id string,
	kind Kind,
	eventSlug, eventTitle, summary string,
	legs []LegSpec,
	payoutPerUnit decimal.Decimal,
	maxCapital decimal.Decimal,
	minEdgeBps decimal.Decimal,
	fixedShares decimal.Decimal,
) Opportunity {
	opp := Opportunity{
		ID:            id,
		Kind:          kind,
		EventSlug:     eventSlug,
		EventTitle:    eventTitle,
		Summary:       summary,
		Legs:          legs,
		PayoutPerUnit: payoutPerUnit,
	}

	// Verify all books ready and collect fee/depth bounds.
	minQ := decZero
	maxDepthQ := decimal.NewFromInt(1_000_000)
	topBuySum := decZero
	for i := range legs {
		leg := &legs[i]
		if leg.Market.FeeRate.GreaterThan(opp.FeeRateMax) {
			opp.FeeRateMax = leg.Market.FeeRate
		}
		if !leg.Book.Ready {
			opp.RejectReason = "WAITING_BOOK"
			return opp
		}
		levels := leg.Book.Asks
		if leg.Side == "sell" {
			levels = leg.Book.Bids
		}
		if len(levels) == 0 {
			opp.RejectReason = "EMPTY_SIDE"
			return opp
		}
		legMin := leg.Book.MinOrderSize
		if !legMin.IsPositive() {
			legMin = leg.Market.MinOrderSize
		}
		if !legMin.IsPositive() {
			legMin = decimal.NewFromInt(5)
		}
		leg.MinOrder = legMin
		if legMin.GreaterThan(minQ) {
			minQ = legMin
		}
		if leg.Side == "buy" {
			topPrice := levels[0].Price
			topBuySum = topBuySum.Add(topPrice)
			// Need at least ceil($1 / topPrice) shares so buy notional meets Polymarket $1 floor.
			if topPrice.IsPositive() {
				reqNotionalQ := minNotional.Div(topPrice).Ceil()
				if reqNotionalQ.GreaterThan(minQ) {
					minQ = reqNotionalQ
				}
			}
		}
		totalAvail := decZero
		for _, lv := range levels {
			totalAvail = totalAvail.Add(lv.Size)
		}
		if totalAvail.LessThan(maxDepthQ) {
			maxDepthQ = totalAvail
		}
	}

	// Determine candidate share sizes to test.
	var candidates []decimal.Decimal
	if fixedShares.IsPositive() {
		candidates = []decimal.Decimal{fixedShares}
	} else {
		// Dynamic sizing: gather cumulative depth breakpoints across all legs bounded by maxCapital.
		capQ := maxDepthQ
		if maxCapital.IsPositive() && topBuySum.IsPositive() {
			byCap := maxCapital.Div(topBuySum).Floor()
			if byCap.LessThan(capQ) {
				capQ = byCap
			}
		}
		seen := make(map[string]struct{})
		addQ := func(q decimal.Decimal) {
			q = q.Floor()
			if q.LessThan(minQ) || q.GreaterThan(capQ) {
				return
			}
			k := q.String()
			if _, ok := seen[k]; !ok {
				seen[k] = struct{}{}
				candidates = append(candidates, q)
			}
		}
		addQ(minQ)
		addQ(capQ)
		for _, leg := range legs {
			levels := leg.Book.Asks
			if leg.Side == "sell" {
				levels = leg.Book.Bids
			}
			cum := decZero
			for j, lv := range levels {
				if j >= 8 {
					break
				}
				cum = cum.Add(lv.Size)
				addQ(cum)
			}
		}
		slices.SortFunc(candidates, func(a, b decimal.Decimal) int { return a.Cmp(b) })
	}

	// Helper to evaluate a specific share quantity Q.
	evalAt := func(q decimal.Decimal) (Opportunity, bool) {
		trial := opp
		trial.Legs = make([]LegSpec, len(legs))
		copy(trial.Legs, legs)
		trial.Shares = q

		buyNotional := decZero
		buyFees := decZero
		sellNotional := decZero
		sellFees := decZero

		for i := range trial.Legs {
			leg := &trial.Legs[i]
			levels := leg.Book.Asks
			if leg.Side == "sell" {
				levels = leg.Book.Bids
			}
			sw := SweepBook(levels, leg.Side, q, decZero, leg.Market.FeeRate)
			leg.Sweep = sw
			if !sw.Shares.Equal(q) {
				trial.RejectReason = "INSUFFICIENT_DEPTH"
				return trial, false
			}
			if q.LessThan(leg.MinOrder) {
				trial.RejectReason = "BELOW_MIN_SIZE"
				return trial, false
			}
			if leg.Side == "buy" {
				if sw.Notional.LessThan(minNotional) {
					trial.RejectReason = "BELOW_1USD_MIN"
					return trial, false
				}
				buyNotional = buyNotional.Add(sw.Notional)
				buyFees = buyFees.Add(sw.Fees)
			} else {
				sellNotional = sellNotional.Add(sw.Notional)
				sellFees = sellFees.Add(sw.Fees)
			}
		}

		payoutTotal := payoutPerUnit.Mul(q)
		trial.TotalFees = buyFees.Add(sellFees)
		trial.GrossCost = buyNotional.Sub(sellNotional)
		trial.TotalCost = buyNotional.Add(buyFees).Sub(sellNotional.Sub(sellFees))
		trial.GrossProfit = payoutTotal.Sub(trial.GrossCost)
		trial.NetProfit = payoutTotal.Sub(trial.TotalCost)

		denom := buyNotional
		if !denom.IsPositive() {
			denom = payoutTotal
		}
		if denom.IsPositive() {
			trial.NetEdgeBps = trial.NetProfit.Div(denom).Mul(decTenK).Round(2)
			trial.GrossEdgeBps = trial.GrossProfit.Div(denom).Mul(decTenK).Round(2)
		}

		if !trial.NetProfit.IsPositive() {
			if trial.GrossProfit.IsPositive() {
				trial.RejectReason = "FEE_ERASED_EDGE"
			} else {
				trial.RejectReason = "NEGATIVE_EDGE"
			}
			return trial, false
		}
		if trial.NetEdgeBps.LessThan(minEdgeBps) {
			trial.RejectReason = "BELOW_MIN_EDGE"
			return trial, false
		}
		buyCashNeeded := buyNotional.Add(buyFees)
		if maxCapital.IsPositive() && buyCashNeeded.GreaterThan(maxCapital) {
			trial.RejectReason = "CAPITAL_LIMIT"
			return trial, false
		}
		trial.Executable = true
		trial.MaxExecutable = q
		trial.RejectReason = ""
		return trial, true
	}

	// Find the executable candidate with maximum net profit.
	var bestExec *Opportunity
	for _, q := range candidates {
		trial, ok := evalAt(q)
		if ok {
			if bestExec == nil || trial.NetProfit.GreaterThan(bestExec.NetProfit) {
				cp := trial
				bestExec = &cp
			}
		}
	}
	if bestExec != nil {
		return *bestExec
	}

	// No executable Q: compute diagnostic quote at reference Q so user sees exact bps & reject reason!
	refQ := fixedShares
	if !refQ.IsPositive() {
		refQ = minQ
		if refQ.GreaterThan(maxDepthQ) && maxDepthQ.IsPositive() {
			refQ = maxDepthQ.Floor()
		}
		if !refQ.IsPositive() {
			refQ = decimal.NewFromInt(5)
		}
	}
	diag, _ := evalAt(refQ)
	// If depth was too shallow even for minQ, still show top-of-book bps for visibility.
	if diag.RejectReason == "INSUFFICIENT_DEPTH" || diag.RejectReason == "BELOW_1USD_MIN" {
		unitDiag := computeTopOfBookDiagnostic(opp, legs, payoutPerUnit)
		unitDiag.RejectReason = diag.RejectReason
		unitDiag.Shares = refQ
		return unitDiag
	}
	return diag
}

func computeTopOfBookDiagnostic(base Opportunity, legs []LegSpec, payoutPerUnit decimal.Decimal) Opportunity {
	out := base
	out.Legs = make([]LegSpec, len(legs))
	copy(out.Legs, legs)
	buySum := decZero
	sellSum := decZero
	fees := decZero
	for i := range out.Legs {
		leg := &out.Legs[i]
		levels := leg.Book.Asks
		if leg.Side == "sell" {
			levels = leg.Book.Bids
		}
		if len(levels) == 0 {
			return out
		}
		p := levels[0].Price
		f := CalcFee(decOne, p, leg.Market.FeeRate)
		leg.Sweep = SweepResult{
			Fills:      []FillLevel{{Price: p, Shares: decOne, Fee: f}},
			Shares:     decOne,
			Notional:   p,
			Fees:       f,
			LimitPrice: p,
			VWAP:       p,
		}
		fees = fees.Add(f)
		if leg.Side == "buy" {
			buySum = buySum.Add(p)
		} else {
			sellSum = sellSum.Add(p)
		}
	}
	out.TotalFees = fees
	out.GrossCost = buySum.Sub(sellSum)
	out.TotalCost = out.GrossCost.Add(fees)
	out.GrossProfit = payoutPerUnit.Sub(out.GrossCost)
	out.NetProfit = payoutPerUnit.Sub(out.TotalCost)
	denom := buySum
	if !denom.IsPositive() {
		denom = payoutPerUnit
	}
	if denom.IsPositive() {
		out.NetEdgeBps = out.NetProfit.Div(denom).Mul(decTenK).Round(2)
		out.GrossEdgeBps = out.GrossProfit.Div(denom).Mul(decTenK).Round(2)
	}
	return out
}
