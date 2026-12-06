package polymarket

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

var (
	slugPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,249}$`)
	condPattern  = regexp.MustCompile(`^0x[0-9a-fA-F]{64}$`)
	tokenPattern = regexp.MustCompile(`^[1-9][0-9]{0,77}$`)
	decZero      = decimal.Zero
	decHalf      = decimal.New(5, -1)
	decOne       = decimal.NewFromInt(1)
)

// GammaClient queries Polymarket's public Gamma metadata API directly in Go.
type GammaClient struct {
	BaseURL string
	HTTP    *http.Client
}

func NewGammaClient() *GammaClient {
	return &GammaClient{
		BaseURL: GammaBaseURL,
		HTTP: &http.Client{
			Timeout: 10 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        64,
				MaxIdleConnsPerHost: 32,
				IdleConnTimeout:     60 * time.Second,
			},
		},
	}
}

type rawFeeSchedule struct {
	Rate     FlexDecimal `json:"rate"`
	Exponent int         `json:"exponent"`
}

type rawMarket struct {
	ID                    string          `json:"id"`
	Slug                  string          `json:"slug"`
	Question              string          `json:"question"`
	GroupItemTitle        string          `json:"groupItemTitle"`
	Description           string          `json:"description"`
	ResolutionSource      string          `json:"resolutionSource"`
	EndDate               string          `json:"endDate"`
	ConditionID           string          `json:"conditionId"`
	Outcomes              FlexStringSlice `json:"outcomes"`
	ClobTokenIDs          FlexStringSlice `json:"clobTokenIds"`
	OutcomePrices         FlexStringSlice `json:"outcomePrices"`
	OrderPriceMinTickSize FlexDecimal     `json:"orderPriceMinTickSize"`
	OrderMinSize          FlexDecimal     `json:"orderMinSize"`
	AcceptingOrders       bool            `json:"acceptingOrders"`
	Active                bool            `json:"active"`
	Closed                bool            `json:"closed"`
	EnableOrderBook       bool            `json:"enableOrderBook"`
	FeesEnabled           *bool           `json:"feesEnabled"`
	FeeSchedule           *rawFeeSchedule `json:"feeSchedule"`
	NegRisk               bool            `json:"negRisk"`
	NegRiskMarketID       string          `json:"negRiskMarketID"`
	NegRiskOther          bool            `json:"negRiskOther"`
	UMAResolutionStatus   string          `json:"umaResolutionStatus"`
	Volume24hr            FlexDecimal     `json:"volume24hr"`
	LiquidityNum          FlexDecimal     `json:"liquidityNum"`
	Version               string          `json:"version"`
}

type rawEvent struct {
	ID               string      `json:"id"`
	Slug             string      `json:"slug"`
	Title            string      `json:"title"`
	NegRisk          bool        `json:"negRisk"`
	EnableNegRisk    bool        `json:"enableNegRisk"`
	NegRiskAugmented bool        `json:"negRiskAugmented"`
	NegRiskMarketID  string      `json:"negRiskMarketID"`
	Active           bool        `json:"active"`
	Closed           bool        `json:"closed"`
	Volume24hr       FlexDecimal `json:"volume24hr"`
	Liquidity        FlexDecimal `json:"liquidity"`
	EndDate          string      `json:"endDate"`
	ResolutionSource string      `json:"resolutionSource"`
	Markets          []rawMarket `json:"markets"`
}

func parseRawMarket(rm rawMarket, ev *rawEvent) (Market, bool) {
	if !slugPattern.MatchString(rm.Slug) || !condPattern.MatchString(rm.ConditionID) {
		return Market{}, false
	}
	if len(rm.Outcomes) != 2 || len(rm.ClobTokenIDs) != 2 {
		return Market{}, false
	}
	yesIdx, noIdx := -1, -1
	for i, o := range rm.Outcomes {
		switch o {
		case "Yes":
			yesIdx = i
		case "No":
			noIdx = i
		}
	}
	if yesIdx == -1 || noIdx == -1 {
		return Market{}, false
	}
	yesToken, noToken := rm.ClobTokenIDs[yesIdx], rm.ClobTokenIDs[noIdx]
	if !tokenPattern.MatchString(yesToken) || !tokenPattern.MatchString(noToken) || yesToken == noToken {
		return Market{}, false
	}

	tick := rm.OrderPriceMinTickSize.Value
	if !rm.OrderPriceMinTickSize.Valid || !tick.IsPositive() || !tick.LessThan(decOne) {
		tick = decimal.New(1, -2) // fallback 0.01 for search/display; book snapshot overrides
	}
	minSize := rm.OrderMinSize.Value
	if !rm.OrderMinSize.Valid || !minSize.IsPositive() {
		minSize = decimal.NewFromInt(5)
	}

	feeRate := decZero
	feeKnown := false
	if rm.FeesEnabled != nil && !*rm.FeesEnabled {
		feeRate = decZero
		feeKnown = true
	} else if rm.FeesEnabled != nil && *rm.FeesEnabled && rm.FeeSchedule != nil && rm.FeeSchedule.Exponent == 1 && rm.FeeSchedule.Rate.Valid {
		r := rm.FeeSchedule.Rate.Value
		if r.IsPositive() && r.LessThan(decOne) {
			feeRate = r
			feeKnown = true
		}
	}

	var yesRef, noRef decimal.Decimal
	if len(rm.OutcomePrices) == 2 {
		if d, err := decimal.NewFromString(rm.OutcomePrices[yesIdx]); err == nil && !d.IsNegative() && !d.GreaterThan(decOne) {
			yesRef = d
		}
		if d, err := decimal.NewFromString(rm.OutcomePrices[noIdx]); err == nil && !d.IsNegative() && !d.GreaterThan(decOne) {
			noRef = d
		}
	}

	var yesPayout, noPayout *decimal.Decimal
	if rm.Closed && strings.EqualFold(rm.UMAResolutionStatus, "resolved") && len(rm.OutcomePrices) == 2 {
		yp, err1 := decimal.NewFromString(rm.OutcomePrices[yesIdx])
		np, err2 := decimal.NewFromString(rm.OutcomePrices[noIdx])
		if err1 == nil && err2 == nil && yp.Add(np).Equal(decOne) &&
			(yp.IsZero() || yp.Equal(decOne) || yp.Equal(decHalf)) {
			yesPayout = &yp
			noPayout = &np
		}
	}

	m := Market{
		ID:               rm.ID,
		Slug:             rm.Slug,
		Question:         rm.Question,
		GroupItemTitle:   rm.GroupItemTitle,
		ConditionID:      rm.ConditionID,
		YesToken:         yesToken,
		NoToken:          noToken,
		TickSize:         tick,
		MinOrderSize:     minSize,
		FeeRate:          feeRate,
		FeeKnown:         feeKnown,
		AcceptingOrders:  rm.AcceptingOrders && !rm.Closed && rm.Active && rm.EnableOrderBook,
		Closed:           rm.Closed,
		NegRisk:          rm.NegRisk,
		NegRiskMarketID:  rm.NegRiskMarketID,
		NegRiskOther:     rm.NegRiskOther,
		Volume24h:        rm.Volume24hr.Value,
		Liquidity:        rm.LiquidityNum.Value,
		YesRefPrice:      yesRef,
		NoRefPrice:       noRef,
		EndDate:          rm.EndDate,
		ResolutionSource: rm.ResolutionSource,
		Description:      rm.Description,
		RulesFingerprint: rulesHash(rm.Question, rm.Description, rm.ResolutionSource, rm.EndDate),
		YesPayout:        yesPayout,
		NoPayout:         noPayout,
	}
	if ev != nil {
		m.EventID = ev.ID
		m.EventSlug = ev.Slug
		m.EventTitle = ev.Title
		if m.NegRiskMarketID == "" {
			m.NegRiskMarketID = ev.NegRiskMarketID
		}
		if m.ResolutionSource == "" {
			m.ResolutionSource = ev.ResolutionSource
		}
		if m.EndDate == "" {
			m.EndDate = ev.EndDate
		}
	}
	return m, true
}

func parseRawEvent(re rawEvent) Event {
	ev := Event{
		ID:               re.ID,
		Slug:             re.Slug,
		Title:            re.Title,
		NegRisk:          re.NegRisk || re.EnableNegRisk,
		NegRiskAugmented: re.NegRiskAugmented,
		NegRiskMarketID:  re.NegRiskMarketID,
		Active:           re.Active,
		Closed:           re.Closed,
		Volume24h:        re.Volume24hr.Value,
		Liquidity:        re.Liquidity.Value,
		EndDate:          re.EndDate,
		ResolutionSource: re.ResolutionSource,
		TotalRawMarkets:  len(re.Markets),
	}
	seenCond := make(map[string]struct{}, len(re.Markets))
	for _, rm := range re.Markets {
		m, ok := parseRawMarket(rm, &re)
		if !ok {
			continue
		}
		if _, dup := seenCond[m.ConditionID]; dup {
			continue
		}
		seenCond[m.ConditionID] = struct{}{}
		ev.Markets = append(ev.Markets, m)
	}
	return ev
}

func (c *GammaClient) getJSON(ctx context.Context, path string, params url.Values, out any) error {
	endpoint := strings.TrimRight(c.BaseURL, "/") + path
	if len(params) > 0 {
		endpoint += "?" + params.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "polymarket-arb-terminal/2.0")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("gamma %s status %d: %s", path, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// DiscoverEvents fetches active multi-market events prioritized by low fees (0.00 -> 0.01 -> 0.05) and 24h volume.
// It fetches up to maxEvents events and caps total tokens to maxTokens so WebSocket subscriptions stay fast.
func (c *GammaClient) DiscoverEvents(ctx context.Context, maxEvents, maxTokens int) ([]Event, error) {
	if maxEvents <= 0 {
		maxEvents = 40
	}
	if maxTokens <= 0 {
		maxTokens = 300
	}

	var allRaw []rawEvent
	// Fetch top 150 active events by 24h volume in 2 pages to capture rich NegRisk & threshold universe.
	for _, offset := range []int{0, 100} {
		params := url.Values{
			"active":    {"true"},
			"closed":    {"false"},
			"order":     {"volume24hr"},
			"ascending": {"false"},
			"limit":     {"100"},
			"offset":    {fmt.Sprintf("%d", offset)},
		}
		var page []rawEvent
		if err := c.getJSON(ctx, "/events", params, &page); err != nil {
			if offset == 0 {
				return nil, err
			}
			break
		}
		allRaw = append(allRaw, page...)
		if len(page) < 100 {
			break
		}
	}

	candidates := make([]Event, 0, len(allRaw))
	for _, re := range allRaw {
		ev := parseRawEvent(re)
		activeCount := 0
		for _, m := range ev.Markets {
			if m.AcceptingOrders && m.FeeKnown {
				activeCount++
			}
		}
		if activeCount < 2 {
			continue
		}
		// Prefer compact 2-10 leg events so $50-$500 capital isn't blocked by 22-leg tail $1 minimums,
		// and our WebSocket token budget covers 30-50 diverse liquid events instead of 10 bloated ones.
		if activeCount > 10 {
			continue
		}
		candidates = append(candidates, ev)
	}

	// Score: prefer non-augmented clean NegRisk & threshold events with compact leg counts (2-6),
	// lower fees (0.00 -> 0.01 -> 0.05), and high 24h volume.
	eventFee := func(ev Event) decimal.Decimal {
		for _, m := range ev.Markets {
			if m.AcceptingOrders && m.FeeKnown {
				return m.FeeRate
			}
		}
		return decOne
	}
	activeLegs := func(ev Event) int {
		n := 0
		for _, m := range ev.Markets {
			if m.AcceptingOrders && m.FeeKnown {
				n++
			}
		}
		return n
	}
	isCleanNegRisk := func(ev Event) bool {
		return ev.NegRisk && !ev.NegRiskAugmented && activeLegs(ev) >= 2
	}

	var negRiskCands, otherCands []Event
	for _, ev := range candidates {
		if isCleanNegRisk(ev) {
			negRiskCands = append(negRiskCands, ev)
		} else {
			otherCands = append(otherCands, ev)
		}
	}

	sortEvents := func(list []Event) {
		sort.SliceStable(list, func(i, j int) bool {
			fi, fj := eventFee(list[i]), eventFee(list[j])
			if !fi.Equal(fj) {
				return fi.LessThan(fj) // 0.00 Geopolitics first, then 0.01, then 0.05!
			}
			li, lj := activeLegs(list[i]), activeLegs(list[j])
			compactI, compactJ := li <= 6, lj <= 6
			if compactI != compactJ {
				return compactI
			}
			return list[i].Volume24h.GreaterThan(list[j].Volume24h)
		})
	}
	sortEvents(negRiskCands)
	sortEvents(otherCands)

	// Balanced universe: up to 65% clean NegRisk events + up to 35% threshold/crypto/weather multi-market events!
	nrQuota := maxEvents * 65 / 100
	if nrQuota < 1 {
		nrQuota = maxEvents
	}
	selected := make([]Event, 0, maxEvents)
	tokenCount := 0
	addFrom := func(list []Event, limit int) {
		added := 0
		for _, ev := range list {
			if added >= limit || len(selected) >= maxEvents {
				break
			}
			needed := activeLegs(ev) * 2
			if tokenCount+needed > maxTokens && len(selected) > 0 {
				continue
			}
			selected = append(selected, ev)
			tokenCount += needed
			added++
		}
	}
	addFrom(negRiskCands, nrQuota)
	addFrom(otherCands, maxEvents-len(selected))
	// Fill any unused budget with remaining NegRisk events.
	if len(selected) < maxEvents && len(negRiskCands) > nrQuota {
		addFrom(negRiskCands[nrQuota:], maxEvents-len(selected))
	}
	return selected, nil
}

// FetchMarketBySlug retrieves a single binary market by its slug.
func (c *GammaClient) FetchMarketBySlug(ctx context.Context, slug string) (Market, error) {
	if !slugPattern.MatchString(slug) {
		return Market{}, fmt.Errorf("invalid market slug %q", slug)
	}
	var rm rawMarket
	if err := c.getJSON(ctx, "/markets/slug/"+url.PathEscape(slug), nil, &rm); err != nil {
		return Market{}, err
	}
	m, ok := parseRawMarket(rm, nil)
	if !ok {
		return Market{}, fmt.Errorf("market %q is not a supported Yes/No binary market", slug)
	}
	return m, nil
}

// SearchEvents searches Polymarket events by keyword, slug, or full Polymarket URL.
func (c *GammaClient) SearchEvents(ctx context.Context, query string) ([]SearchEvent, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	var targetSlug string
	if strings.HasPrefix(query, "http://") || strings.HasPrefix(query, "https://") {
		u, err := url.Parse(query)
		if err != nil {
			return nil, fmt.Errorf("invalid url: %w", err)
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		for i, p := range parts {
			if p == "event" && i+1 < len(parts) && slugPattern.MatchString(parts[i+1]) {
				targetSlug = parts[i+1]
				break
			}
		}
		if targetSlug == "" {
			return nil, fmt.Errorf("event slug not found in url")
		}
	} else if strings.Contains(query, "-") && slugPattern.MatchString(query) {
		targetSlug = query
	}

	var rawEvents []rawEvent
	if targetSlug != "" {
		var single rawEvent
		if err := c.getJSON(ctx, "/events/slug/"+url.PathEscape(targetSlug), nil, &single); err == nil && single.Slug != "" {
			rawEvents = []rawEvent{single}
		}
	}
	if len(rawEvents) == 0 {
		var resp struct {
			Events []rawEvent `json:"events"`
		}
		params := url.Values{
			"q":               {query},
			"limit_per_type":  {"15"},
			"search_profiles": {"false"},
			"search_tags":     {"false"},
		}
		if err := c.getJSON(ctx, "/public-search", params, &resp); err != nil {
			return nil, err
		}
		rawEvents = resp.Events
	}

	out := make([]SearchEvent, 0, len(rawEvents))
	for _, re := range rawEvents {
		ev := parseRawEvent(re)
		if len(ev.Markets) == 0 {
			continue
		}
		out = append(out, SearchEvent{
			Title:   ev.Title,
			Slug:    ev.Slug,
			NegRisk: ev.NegRisk,
			Markets: ev.Markets,
		})
	}
	return out, nil
}
