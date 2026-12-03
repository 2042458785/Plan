package strategy

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"Polymarket/internal/orderbook"
	"Polymarket/internal/polymarket"

	"github.com/shopspring/decimal"
)

// ThresholdPair represents two markets inside the same event with a mathematically guaranteed minimum $1 payout.
type ThresholdPair struct {
	EventSlug  string
	EventTitle string
	MarketA    polymarket.Market
	OutcomeA   string // "Yes" or "No"
	MarketB    polymarket.Market
	OutcomeB   string // "Yes" or "No"
	Relation   string // Human-readable proof, e.g. "Mono: >=$100k YES + >=$110k NO >= $1"
}

type parsedThreshold struct {
	market   polymarket.Market
	dir      string // "GTE" (above/at least/>=/>) or "LT" (below/less than/under/<)
	value    decimal.Decimal
	template string
}

var (
	reThreshold = regexp.MustCompile(`(?i)\b(at least|greater than or equal to|more than|greater than|above|over|reach|hit|exceed|less than|below|under|fewer than|dip to|drop to|fall below)\s+\$?([0-9][0-9,]*(?:\.[0-9]+)?)\s*([kmb]|thousand|million|billion|%)?`)
)

func parseNumericWithSuffix(numStr, suffix string) (decimal.Decimal, bool) {
	clean := strings.ReplaceAll(numStr, ",", "")
	val, err := decimal.NewFromString(clean)
	if err != nil {
		return decZero, false
	}
	switch strings.ToLower(strings.TrimSpace(suffix)) {
	case "k", "thousand":
		val = val.Mul(decimal.NewFromInt(1_000))
	case "m", "million":
		val = val.Mul(decimal.NewFromInt(1_000_000))
	case "b", "billion":
		val = val.Mul(decimal.NewFromInt(1_000_000_000))
	}
	return val, true
}

func classifyDirection(phrase string) string {
	p := strings.ToLower(strings.TrimSpace(phrase))
	switch p {
	case "less than", "below", "under", "fewer than", "dip to", "drop to", "fall below":
		return "LT"
	default:
		return "GTE"
	}
}

func parseMarketThreshold(m polymarket.Market) (parsedThreshold, bool) {
	text := strings.TrimSpace(m.Question)
	if text == "" {
		text = strings.TrimSpace(m.GroupItemTitle)
	}
	loc := reThreshold.FindStringSubmatchIndex(text)
	if loc == nil {
		return parsedThreshold{}, false
	}
	phrase := text[loc[2]:loc[3]]
	numStr := text[loc[4]:loc[5]]
	suffix := ""
	if loc[6] >= 0 && loc[7] >= 0 {
		suffix = text[loc[6]:loc[7]]
	}
	val, ok := parseNumericWithSuffix(numStr, suffix)
	if !ok {
		return parsedThreshold{}, false
	}
	// Replace the matched comparator + number with a canonical placeholder so we only pair identical questions.
	tmpl := strings.ToLower(strings.TrimSpace(text[:loc[0]] + "<THR>" + text[loc[1]:]))
	return parsedThreshold{
		market:   m,
		dir:      classifyDirection(phrase),
		value:    val,
		template: tmpl,
	}, true
}

// DiscoverThresholdPairs automatically finds mathematically guaranteed pairs within one event.
// Safety rules:
//   - Same Event, same ResolutionSource, same EndDate
//   - Identical question template outside the numeric comparator
//   - Both markets active, accepting orders, with known fee rate
func DiscoverThresholdPairs(ev polymarket.Event) []ThresholdPair {
	if len(ev.Markets) < 2 {
		return nil
	}
	type groupKey struct {
		template   string
		endDate    string
		resSource  string
	}
	groups := make(map[groupKey][]parsedThreshold)
	for _, m := range ev.Markets {
		if !m.AcceptingOrders || m.Closed || !m.FeeKnown {
			continue
		}
		pt, ok := parseMarketThreshold(m)
		if !ok {
			continue
		}
		k := groupKey{
			template:  pt.template,
			endDate:   m.EndDate,
			resSource: m.ResolutionSource,
		}
		groups[k] = append(groups[k], pt)
	}

	var pairs []ThresholdPair
	for _, items := range groups {
		if len(items) < 2 {
			continue
		}
		var gtes, lts []parsedThreshold
		for _, it := range items {
			if it.dir == "GTE" {
				gtes = append(gtes, it)
			} else {
				lts = append(lts, it)
			}
		}

		// 1. Complementary same-threshold pairs: (< X) vs (>= X) -> No+No pays $1 and Yes+Yes pays $1.
		for _, lt := range lts {
			for _, gte := range gtes {
				if lt.value.Equal(gte.value) && lt.market.ConditionID != gte.market.ConditionID {
					pairs = append(pairs,
						ThresholdPair{
							EventSlug: ev.Slug, EventTitle: ev.Title,
							MarketA: lt.market, OutcomeA: "No",
							MarketB: gte.market, OutcomeB: "No",
							Relation: fmt.Sprintf("Comp <%s NO + >=%s NO = $1", lt.value, gte.value),
						},
						ThresholdPair{
							EventSlug: ev.Slug, EventTitle: ev.Title,
							MarketA: lt.market, OutcomeA: "Yes",
							MarketB: gte.market, OutcomeB: "Yes",
							Relation: fmt.Sprintf("Comp <%s YES + >=%s YES = $1", lt.value, gte.value),
						},
					)
				}
			}
		}

		// 2. Monotonic GTE ladder: for X < Y, Yes(>= X) + No(>= Y) >= $1 ALWAYS (and $2 if X <= S < Y).
		sort.Slice(gtes, func(i, j int) bool { return gtes[i].value.LessThan(gtes[j].value) })
		for i := 0; i < len(gtes)-1; i++ {
			low, high := gtes[i], gtes[i+1]
			if low.value.LessThan(high.value) && low.market.ConditionID != high.market.ConditionID {
				pairs = append(pairs, ThresholdPair{
					EventSlug: ev.Slug, EventTitle: ev.Title,
					MarketA: low.market, OutcomeA: "Yes",
					MarketB: high.market, OutcomeB: "No",
					Relation: fmt.Sprintf("Mono >=%s YES + >=%s NO >= $1", low.value, high.value),
				})
			}
		}

		// 3. Monotonic LT ladder: for X < Y, No(< X) + Yes(< Y) >= $1 ALWAYS (and $2 if X <= S < Y).
		sort.Slice(lts, func(i, j int) bool { return lts[i].value.LessThan(lts[j].value) })
		for i := 0; i < len(lts)-1; i++ {
			low, high := lts[i], lts[i+1]
			if low.value.LessThan(high.value) && low.market.ConditionID != high.market.ConditionID {
				pairs = append(pairs, ThresholdPair{
					EventSlug: ev.Slug, EventTitle: ev.Title,
					MarketA: low.market, OutcomeA: "No",
					MarketB: high.market, OutcomeB: "Yes",
					Relation: fmt.Sprintf("Mono <%s NO + <%s YES >= $1", low.value, high.value),
				})
			}
		}
	}
	return pairs
}

// EvaluateThresholdPair evaluates a guaranteed threshold pair against live books.
func EvaluateThresholdPair(
	p ThresholdPair,
	books *orderbook.Manager,
	maxCapital, minEdgeBps, fixedShares decimal.Decimal,
) Opportunity {
	tokA := p.MarketA.TokenFor(p.OutcomeA)
	tokB := p.MarketB.TokenFor(p.OutcomeB)
	snapA, _ := books.Snapshot(tokA)
	snapB, _ := books.Snapshot(tokB)
	legs := []LegSpec{
		{Market: p.MarketA, Outcome: p.OutcomeA, Token: tokA, Side: "buy", Book: snapA},
		{Market: p.MarketB, Outcome: p.OutcomeB, Token: tokB, Side: "buy", Book: snapB},
	}
	id := fmt.Sprintf("mono:%s:%s:%s:%s", p.MarketA.Slug, p.OutcomeA, p.MarketB.Slug, p.OutcomeB)
	return EvaluateCandidate(id, KindThreshold, p.EventSlug, p.EventTitle, p.Relation, legs, decOne, maxCapital, minEdgeBps, fixedShares)
}
