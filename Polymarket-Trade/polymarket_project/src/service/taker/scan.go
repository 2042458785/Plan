package taker

import (
	"context"
	"errors"
	"strings"
	"time"

	"Polymarket/src/pkg/papermcp"

	"github.com/shopspring/decimal"
)

// ScanMarketIO supplies the scan universe and a fresh full pair for execution.
type ScanMarketIO interface {
	Scan(context.Context) (papermcp.Snapshot, error)
	SnapshotFor(context.Context, string) (papermcp.Snapshot, error)
}

var errScanUnavailable = errors.New("market adapter does not support scanning")

func readScan(ctx context.Context, io MarketIO) (papermcp.Snapshot, error) {
	if scanner, ok := io.(ScanMarketIO); ok {
		return scanner.Scan(ctx)
	}
	return papermcp.Snapshot{}, errScanUnavailable
}

func readPair(ctx context.Context, io MarketIO, slug string) (papermcp.Snapshot, error) {
	if slug == "" {
		return io.Snapshot(ctx)
	}
	scanner, ok := io.(ScanMarketIO)
	if !ok {
		return papermcp.Snapshot{}, errScanUnavailable
	}
	snapshot, err := scanner.SnapshotFor(ctx, slug)
	if err != nil {
		return snapshot, err
	}
	legs, ok := completeSet(snapshot.Legs)
	if !ok || legs[0].Slug != slug {
		return papermcp.Snapshot{}, errors.New("pinned complete set unavailable")
	}
	snapshot.Legs = legs
	return snapshot, nil
}

// completeSet checks market identity before applying the $1 collateral value.
// Returning Yes first keeps A/B and reconciliation stable across responses.
func completeSet(legs []papermcp.Leg) ([]papermcp.Leg, bool) {
	if len(legs) != 2 {
		return nil, false
	}
	a, b := legs[0], legs[1]
	if a.Outcome == "No" {
		a, b = b, a
	}
	if a.Outcome != "Yes" || b.Outcome != "No" || a.Token == "" || b.Token == "" || a.Token == b.Token ||
		a.ConditionID == "" || a.ConditionID != b.ConditionID || a.Slug == "" || a.Slug != b.Slug ||
		a.RulesFingerprint == "" || a.RulesFingerprint != b.RulesFingerprint {
		return nil, false
	}
	return []papermcp.Leg{a, b}, true
}

type scanSelection struct {
	best, display                 scanCandidate
	markets, eligible, profitable int
}

type scanCandidate struct {
	legs  []papermcp.Leg
	quote Quote
	key   string
}

func selectCompleteSet(snapshot papermcp.Snapshot, shares, cash decimal.Decimal, now time.Time, maxAge time.Duration, attempted map[string]string, spent map[string]uint64) scanSelection {
	var result scanSelection
	conditions := make(map[string][]papermcp.Leg)
	tokens := make(map[string]int)
	slugs := make(map[string]int)
	for _, leg := range snapshot.Legs {
		conditions[leg.ConditionID] = append(conditions[leg.ConditionID], leg)
		tokens[leg.Token]++
		slugs[leg.Slug]++
	}
	for _, group := range conditions {
		legs, ok := completeSet(group)
		if !ok || tokens[legs[0].Token] != 1 || tokens[legs[1].Token] != 1 || slugs[legs[0].Slug] != 2 {
			continue
		}
		result.markets++
		pair := snapshot
		pair.Legs = legs
		quote, err := CalculateVWAP(pair, shares, one, cash, now, maxAge)
		if err != nil {
			continue
		}
		result.eligible++
		candidate := scanCandidate{legs: legs, quote: quote}
		if result.display.legs == nil || quote.NetFloor.GreaterThan(result.display.quote.NetFloor) ||
			(quote.NetFloor.Equal(result.display.quote.NetFloor) && legs[0].Slug < result.display.legs[0].Slug) {
			result.display = candidate
		}
		if !pairedVerification(legs) || !quote.limitCost.LessThan(shares) || quote.limitCost.GreaterThan(cash) {
			continue
		}
		if session, ok := spent[legs[0].ConditionID]; ok && session != snapshot.Session {
			// Public-depth reservations live in the adapter process. A replacement
			// cannot replay a previously used market in the same Go session.
			continue
		}
		candidate.key = scanOrderKey(snapshot.Generation, legs)
		if attempted[legs[0].ConditionID] == candidate.key {
			continue
		}
		result.profitable++
		// Less exposure to repricing under the chosen limits ranks first.
		if result.best.legs == nil || quote.limitCost.LessThan(result.best.quote.limitCost) ||
			(quote.limitCost.Equal(result.best.quote.limitCost) && legs[0].Slug < result.best.legs[0].Slug) {
			result.best = candidate
		}
	}
	return result
}

func pairedVerification(legs []papermcp.Leg) bool {
	return len(legs) == 2 && legs[0].VerificationBatch != "" && legs[0].VerificationBatch == legs[1].VerificationBatch
}

func scanOrderKey(generation string, legs []papermcp.Leg) string {
	var key strings.Builder
	key.WriteString(generation)
	for _, leg := range legs {
		key.WriteByte('|')
		key.WriteString(leg.Token)
		key.WriteByte('/')
		key.WriteString(leg.RulesFingerprint)
		key.WriteByte('/')
		key.WriteString(leg.Tick.String())
		key.WriteByte('/')
		key.WriteString(leg.Minimum.String())
		key.WriteByte('/')
		key.WriteString(leg.Rate.String())
		for _, level := range leg.Asks {
			key.WriteByte('/')
			key.WriteString(level.Price.String())
			key.WriteByte(':')
			key.WriteString(level.Size.String())
		}
	}
	return key.String()
}

func sameTradingParameters(a, b papermcp.Leg) bool {
	return a.Token == b.Token && a.Slug == b.Slug && a.ConditionID == b.ConditionID && a.Outcome == b.Outcome &&
		a.RulesFingerprint == b.RulesFingerprint && a.Tick.Equal(b.Tick) && a.Minimum.Equal(b.Minimum) &&
		a.Rate != nil && b.Rate != nil && a.Rate.Equal(*b.Rate)
}

// The scan book only nominates a market. Recheck both legs on a full, current
// pair before buying A, and retain the original upper price bounds.
func executeScanA(ctx context.Context, io MarketIO, cfg Config, req papermcp.FillRequest, quoted []papermcp.Leg, bLimit, cash decimal.Decimal) (Sweep, error) {
	pair, err := readPair(ctx, io, quoted[0].Slug)
	if err != nil {
		return Sweep{}, err
	}
	if pair.Session != req.Session || pair.Generation != req.Generation || !pairedVerification(pair.Legs) {
		return Sweep{}, errors.New("complete-set pair verification expired")
	}
	for i, leg := range pair.Legs {
		if !sameTradingParameters(leg, quoted[i]) {
			return Sweep{}, errors.New("complete-set market changed after quote")
		}
	}
	quote, err := CalculateVWAP(pair, req.Shares, one, cash, time.Now(), cfg.MaxAge)
	if err != nil {
		return Sweep{}, err
	}
	if quote.Legs[0].Limit().GreaterThan(req.Limit) || quote.Legs[1].Limit().GreaterThan(bLimit) {
		return Sweep{}, errors.New("complete-set price moved beyond quote")
	}
	req.Session, req.Generation, req.SnapshotID = pair.Session, pair.Generation, pair.ID
	return execute(ctx, io, req, pair.Legs[0])
}

func (s *runState) mergeScanPosition() bool {
	position := s.Ledger.Paired
	pinned := s.pending.bLeg
	if s.pending.slug == "" || pinned.Slug != s.pending.slug || pinned.ConditionID == "" ||
		position.Tokens != s.pending.tokens || !position.Shares.IsPositive() || !s.Ledger.Exposure.Shares.IsZero() {
		return false
	}
	// This virtual ledger operation releases $1 per complete pair. Both buys
	// have already been confirmed and included in the paired cost basis.
	pnl := position.Shares.Sub(position.Cost)
	s.Ledger.Cash = s.Ledger.Cash.Add(position.Shares)
	s.Ledger.Realized = s.Ledger.Realized.Add(pnl)
	s.Ledger.Paired = Position{}
	s.Ledger.Exposure = Position{}
	s.log("[MERGED] market=%s pairs=%s realized=%s", pinned.Slug, position.Shares, pnl.StringFixed(5))
	return true
}
