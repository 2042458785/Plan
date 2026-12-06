package strategy

import (
	"fmt"
	"slices"
	"sync"

	"Polymarket/internal/orderbook"
	"Polymarket/internal/polymarket"

	"github.com/shopspring/decimal"
)

// ManualPair represents a user-specified pair of markets with a reviewed payout floor.
type ManualPair struct {
	MarketA     polymarket.Market
	OutcomeA    string
	MarketB     polymarket.Market
	OutcomeB    string
	PayoutFloor decimal.Decimal
}

// Config controls which arbitrage strategies are active and their thresholds.
type Config struct {
	EnableNegRiskYes     bool
	EnableNegRiskNo      bool
	EnableNegRiskConvert bool
	EnableThreshold      bool
	EnableMakerTaker     bool
	EnableExternalData   bool
	MaxTradeUSD          decimal.Decimal
	MinEdgeBps           decimal.Decimal
	FixedShares          decimal.Decimal // 0 = dynamic optimal sizing
}

// ScanSummary holds the ranked live opportunities and aggregate metrics for one scan cycle.
type ScanSummary struct {
	EventsTotal      int
	NegRiskClean     int
	NegRiskAugmented int
	ThresholdPairs   int
	MakerCandidates  int
	DataSignals      int
	BooksReady       int
	BooksTotal       int
	Evaluated        int
	RawPositive      int // Gross profit > 0 before fees (signals Maker opportunity!)
	Executable       int
	Opportunities    []Opportunity
}

// Scanner coordinates all configured arbitrage detectors against the shared in-memory OrderBook Manager.
type Scanner struct {
	mu             sync.RWMutex
	events         []polymarket.Event
	thresholdPairs []ThresholdPair
	manualPairs    []ManualPair
	aiPairs        []ManualPair
	externalOpps   []Opportunity
	riskFlags      map[string]string // eventSlug -> warning (e.g. UMA dispute risk)
	killSwitch     map[string]string // eventSlug -> breaking news shield reason
	cfg            Config
}

func NewScanner(cfg Config) *Scanner {
	return &Scanner{
		cfg:        cfg,
		riskFlags:  make(map[string]string),
		killSwitch: make(map[string]string),
	}
}

// Events returns a snapshot of the currently monitored events.
func (s *Scanner) Events() []polymarket.Event {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]polymarket.Event(nil), s.events...)
}

// SetExternalOpportunities updates external hard-data pricing signals (Binance/Deribit Crypto, Open-Meteo Weather).
func (s *Scanner) SetExternalOpportunities(opps []Opportunity) {
	s.mu.Lock()
	s.externalOpps = append([]Opportunity(nil), opps...)
	s.mu.Unlock()
}

// SetAIRiskFlags updates event-level resolution risk flags and AI-discovered logical pairs asynchronously.
func (s *Scanner) SetAIRiskFlags(flags map[string]string, pairs []ManualPair) {
	s.mu.Lock()
	s.riskFlags = make(map[string]string, len(flags))
	for k, v := range flags {
		s.riskFlags[k] = v
	}
	s.aiPairs = append([]ManualPair(nil), pairs...)
	s.mu.Unlock()
}

// SetKillSwitch activates or clears a news-driven adverse-selection shield on affected event slugs.
func (s *Scanner) SetKillSwitch(blocked map[string]string) {
	s.mu.Lock()
	s.killSwitch = make(map[string]string, len(blocked))
	for k, v := range blocked {
		s.killSwitch[k] = v
	}
	s.mu.Unlock()
}

// UpdateConfig hot-updates strategy parameters without dropping active books or positions.
func (s *Scanner) UpdateConfig(cfg Config) {
	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()
}

// Config returns the current strategy config.
func (s *Scanner) Config() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

// SetEvents replaces the active event universe and precomputes valid threshold pairs.
func (s *Scanner) SetEvents(events []polymarket.Event) []string {
	var thr []ThresholdPair
	tokenSet := make(map[string]struct{})
	var tokens []string
	addTok := func(tok string) {
		if tok == "" {
			return
		}
		if _, ok := tokenSet[tok]; !ok {
			tokenSet[tok] = struct{}{}
			tokens = append(tokens, tok)
		}
	}

	for _, ev := range events {
		for _, m := range ev.Markets {
			if m.AcceptingOrders && !m.Closed {
				addTok(m.YesToken)
				addTok(m.NoToken)
			}
		}
		thr = append(thr, DiscoverThresholdPairs(ev)...)
	}

	s.mu.Lock()
	s.events = append([]polymarket.Event(nil), events...)
	s.thresholdPairs = thr
	for _, mp := range s.manualPairs {
		addTok(mp.MarketA.TokenFor(mp.OutcomeA))
		addTok(mp.MarketB.TokenFor(mp.OutcomeB))
	}
	s.mu.Unlock()
	return tokens
}

// SetManualPairs sets user-selected manual pairs.
func (s *Scanner) SetManualPairs(pairs []ManualPair) []string {
	s.mu.Lock()
	s.manualPairs = append([]ManualPair(nil), pairs...)
	s.mu.Unlock()

	var tokens []string
	seen := make(map[string]struct{})
	for _, mp := range pairs {
		for _, tok := range []string{mp.MarketA.TokenFor(mp.OutcomeA), mp.MarketB.TokenFor(mp.OutcomeB)} {
			if tok != "" {
				if _, ok := seen[tok]; !ok {
					seen[tok] = struct{}{}
					tokens = append(tokens, tok)
				}
			}
		}
	}
	return tokens
}

// Evaluate computes all active opportunities against the latest order books, ranked best-edge first.
func (s *Scanner) Evaluate(books *orderbook.Manager, availableCash decimal.Decimal) ScanSummary {
	s.mu.RLock()
	events := s.events
	thrPairs := s.thresholdPairs
	manualPairs := s.manualPairs
	aiPairs := s.aiPairs
	extOpps := s.externalOpps
	riskFlags := make(map[string]string, len(s.riskFlags))
	for k, v := range s.riskFlags {
		riskFlags[k] = v
	}
	killSwitch := make(map[string]string, len(s.killSwitch))
	for k, v := range s.killSwitch {
		killSwitch[k] = v
	}
	cfg := s.cfg
	s.mu.RUnlock()

	maxCap := availableCash
	if cfg.MaxTradeUSD.IsPositive() && (maxCap.IsZero() || cfg.MaxTradeUSD.LessThan(maxCap)) {
		maxCap = cfg.MaxTradeUSD
	}

	ready, total := books.ReadyCount()
	summary := ScanSummary{
		EventsTotal:    len(events),
		ThresholdPairs: len(thrPairs),
		BooksReady:     ready,
		BooksTotal:     total,
	}

	var opps []Opportunity
	var baseForMaker []Opportunity

	// 1. NegRisk Events
	for _, ev := range events {
		if ev.NegRisk {
			if ev.NegRiskAugmented {
				summary.NegRiskAugmented++
				continue
			}
			if ok, _ := ValidateNegRiskComplete(ev, books); ok {
				summary.NegRiskClean++
				res := EvaluateNegRisk(ev, books, cfg.EnableNegRiskYes, cfg.EnableNegRiskNo, cfg.EnableNegRiskConvert,
					maxCap, cfg.MinEdgeBps, cfg.FixedShares)
				opps = append(opps, res...)
				baseForMaker = append(baseForMaker, res...)
			}
		}
	}

	// 2. Auto-discovered Threshold / Monotonicity pairs
	if cfg.EnableThreshold {
		for _, tp := range thrPairs {
			o := EvaluateThresholdPair(tp, books, maxCap, cfg.MinEdgeBps, cfg.FixedShares)
			opps = append(opps, o)
			baseForMaker = append(baseForMaker, o)
		}
	}

	// 3. Manual & AI-discovered logical pairs
	allPairs := make([]ManualPair, 0, len(manualPairs)+len(aiPairs))
	allPairs = append(allPairs, manualPairs...)
	allPairs = append(allPairs, aiPairs...)
	for _, mp := range allPairs {
		tokA := mp.MarketA.TokenFor(mp.OutcomeA)
		tokB := mp.MarketB.TokenFor(mp.OutcomeB)
		snapA, _ := books.Snapshot(tokA)
		snapB, _ := books.Snapshot(tokB)
		legs := []LegSpec{
			{Market: mp.MarketA, Outcome: mp.OutcomeA, Token: tokA, Side: "buy", Book: snapA},
			{Market: mp.MarketB, Outcome: mp.OutcomeB, Token: tokB, Side: "buy", Book: snapB},
		}
		id := fmt.Sprintf("pair:%s:%s:%s:%s", mp.MarketA.Slug, mp.OutcomeA, mp.MarketB.Slug, mp.OutcomeB)
		title := mp.MarketA.DisplayLabel() + " + " + mp.MarketB.DisplayLabel()
		opp := EvaluateCandidate(id, KindManualPair, mp.MarketA.EventSlug, title,
			fmt.Sprintf("Pair %s(%s) + %s(%s) >= $%s", mp.MarketA.Slug, mp.OutcomeA, mp.MarketB.Slug, mp.OutcomeB, mp.PayoutFloor.StringFixed(2)),
			legs, mp.PayoutFloor, maxCap, cfg.MinEdgeBps, cfg.FixedShares)
		opps = append(opps, opp)
		baseForMaker = append(baseForMaker, opp)
	}

	// 4. Maker-Taker $0-Fee Hybrid Opportunities (unlocks FEE_ERASED_EDGE & tight spreads!)
	if cfg.EnableMakerTaker {
		for _, base := range baseForMaker {
			if base.Executable {
				continue // Pure Taker already executable, no need to rest Maker
			}
			if mk, ok := EvaluateMakerTaker(base, maxCap, cfg.MinEdgeBps); ok {
				summary.MakerCandidates++
				opps = append(opps, mk)
			}
		}
	}

	// 5. External Hard-Data Pricing Signals (Binance/Deribit Crypto + Open-Meteo Weather)
	if cfg.EnableExternalData && len(extOpps) > 0 {
		for _, eo := range extOpps {
			summary.DataSignals++
			opps = append(opps, eo)
		}
	}

	// Apply AI Rule Risk Flags & Breaking-News Kill-Switch Protection!
	for i := range opps {
		o := &opps[i]
		if note, ok := riskFlags[o.EventSlug]; ok && note != "" {
			o.RiskNote = "AI:" + note
			if o.Executable {
				o.Executable = false
				o.RejectReason = "AI_RULE_RISK"
			}
		}
		if reason, ok := killSwitch[o.EventSlug]; ok && reason != "" {
			o.RiskNote = "NEWS:" + reason
			if o.Executable {
				o.Executable = false
				o.RejectReason = "NEWS_SHIELD"
			}
		}
		if o.RejectReason != "WAITING_BOOK" && o.RejectReason != "EMPTY_SIDE" {
			summary.Evaluated++
		}
		if o.GrossProfit.IsPositive() {
			summary.RawPositive++
		}
		if o.Executable {
			summary.Executable++
		}
	}

	// Rank: Executable first -> valid priced before waiting -> highest NetEdgeBps -> highest GrossEdgeBps -> ID.
	slices.SortFunc(opps, func(a, b Opportunity) int {
		if a.Executable != b.Executable {
			if a.Executable {
				return -1
			}
			return 1
		}
		aReady := a.RejectReason != "WAITING_BOOK" && a.RejectReason != "EMPTY_SIDE"
		bReady := b.RejectReason != "WAITING_BOOK" && b.RejectReason != "EMPTY_SIDE"
		if aReady != bReady {
			if aReady {
				return -1
			}
			return 1
		}
		if cmp := b.NetEdgeBps.Cmp(a.NetEdgeBps); cmp != 0 {
			return cmp
		}
		if cmp := b.GrossEdgeBps.Cmp(a.GrossEdgeBps); cmp != 0 {
			return cmp
		}
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})

	summary.Opportunities = opps
	return summary
}
