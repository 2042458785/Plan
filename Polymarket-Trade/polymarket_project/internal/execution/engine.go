package execution

import (
	"context"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"Polymarket/internal/advisor"
	"Polymarket/internal/feeds"
	"Polymarket/internal/live"
	"Polymarket/internal/orderbook"
	"Polymarket/internal/polymarket"
	"Polymarket/internal/storage"
	"Polymarket/internal/strategy"

	"github.com/shopspring/decimal"
)

// Engine runs the pure-Go event-driven scanning, parallel execution, risk guardrails, and TUI view stream.
type Engine struct {
	cfg     EngineConfig
	gamma   *polymarket.GammaClient
	clob    *polymarket.CLOBClient
	books   *orderbook.Manager
	scanner *strategy.Scanner
	ledger  *Ledger
	exec    Executor
	paper   *PaperExecutor
	store   *storage.Store
	ws      *polymarket.WSClient
	crypto  *feeds.CryptoPricer
	weather *feeds.WeatherPricer
	news    *feeds.NewsShield
	auditor *advisor.RuleAuditor
	liveCfg live.Config

	mu            sync.RWMutex
	phase         string
	paused        bool
	observeOnly   bool
	riskCfg       RiskConfig
	cooldowns     map[string]time.Time
	globalCool    time.Time
	logs          []LogEntry
	lastScan      strategy.ScanSummary
	lastScanAt    time.Time
	oppsSeen      int
	nearMissSeen  int
	lastNearLog   map[string]time.Time
	cryptoQuotes  map[string]feeds.CryptoQuote
	auditFindings []advisor.AuditFinding
	executing     atomic.Bool
	tradeSeq      atomic.Uint64
	scanTrigger   chan struct{}
	views         chan EngineSnapshot
}

func NewEngine(cfg EngineConfig, store *storage.Store) *Engine {
	liveCfg := live.LoadFromEnv()
	e := &Engine{
		cfg:         cfg,
		gamma:       polymarket.NewGammaClient(),
		clob:        polymarket.NewCLOBClient(),
		scanner:     strategy.NewScanner(cfg.Strategy),
		ledger:      NewLedger(cfg.Risk.InitialCapital),
		store:       store,
		crypto:      feeds.NewCryptoPricer(),
		weather:     feeds.NewWeatherPricer(),
		news:        feeds.NewNewsShield(),
		auditor:     advisor.NewRuleAuditor(),
		liveCfg:     liveCfg,
		phase:       "STARTING",
		observeOnly: cfg.ObserveOnly || cfg.Mode == ModeScanObserve,
		riskCfg:     cfg.Risk,
		cooldowns:   make(map[string]time.Time),
		lastNearLog: make(map[string]time.Time),
		scanTrigger: make(chan struct{}, 1),
		views:       make(chan EngineSnapshot, 2),
	}
	if e.riskCfg.Cooldown <= 0 {
		e.riskCfg.Cooldown = 20 * time.Second
	}
	if e.riskCfg.MaxOpenPositions <= 0 {
		e.riskCfg.MaxOpenPositions = 5
	}
	e.books = orderbook.NewManager(func(string) {
		e.triggerScan()
	})
	e.paper = NewPaperExecutor(e.books)
	e.exec = e.paper
	return e
}

func (e *Engine) Views() <-chan EngineSnapshot { return e.views }
func (e *Engine) Gamma() *polymarket.GammaClient { return e.gamma }
func (e *Engine) CLOB() *polymarket.CLOBClient   { return e.clob }

func (e *Engine) TogglePause() {
	e.mu.Lock()
	e.paused = !e.paused
	p := e.paused
	e.mu.Unlock()
	e.addLog("INFO", "RISK", fmt.Sprintf("Auto-execution paused=%t", p))
	e.publishView()
}

func (e *Engine) Reconnect() {
	e.addLog("INFO", "WS", "Manual reconnect requested")
	if e.ws != nil {
		e.ws.Reconnect()
	}
	e.publishView()
}

// HotUpdateParams applies new strategy/risk settings live without wiping the ledger.
func (e *Engine) HotUpdateParams(stratCfg strategy.Config, riskCfg RiskConfig, observeOnly bool) {
	e.scanner.UpdateConfig(stratCfg)
	e.mu.Lock()
	e.riskCfg.MaxTradeUSD = riskCfg.MaxTradeUSD
	e.riskCfg.MinEdgeBps = riskCfg.MinEdgeBps
	e.riskCfg.FixedShares = riskCfg.FixedShares
	e.riskCfg.MaxDailyLoss = riskCfg.MaxDailyLoss
	if riskCfg.MaxOpenPositions > 0 {
		e.riskCfg.MaxOpenPositions = riskCfg.MaxOpenPositions
	}
	e.observeOnly = observeOnly
	e.mu.Unlock()
	e.addLog("INFO", "CFG", fmt.Sprintf("Updated live params: MaxTrade=$%s MinEdge=%sbps Observe=%t",
		riskCfg.MaxTradeUSD.StringFixed(2), riskCfg.MinEdgeBps.StringFixed(0), observeOnly))
	e.triggerScan()
}

// PinManualPair adds a user-searched pair dynamically into the live scanner & subscribes its books.
func (e *Engine) PinManualPair(ctx context.Context, mA polymarket.Market, outA string, mB polymarket.Market, outB string, payout decimal.Decimal) {
	e.books.RegisterMarket(mA)
	e.books.RegisterMarket(mB)
	tokens := e.scanner.SetManualPairs([]strategy.ManualPair{{
		MarketA: mA, OutcomeA: outA, MarketB: mB, OutcomeB: outB, PayoutFloor: payout,
	}})
	go func() {
		fctx, cancel := context.WithTimeout(ctx, 6*time.Second)
		defer cancel()
		if books, err := e.clob.FetchBooks(fctx, tokens); err == nil {
			for _, b := range books {
				e.books.ApplyRESTBook(b)
			}
		}
	}()
	e.addLog("INFO", "PAIR", fmt.Sprintf("Pinned manual pair: %s(%s) + %s(%s)", mA.Slug, outA, mB.Slug, outB))
	e.triggerScan()
}

func (e *Engine) triggerScan() {
	select {
	case e.scanTrigger <- struct{}{}:
	default:
	}
}

func (e *Engine) addLog(level, tag, msg string) {
	e.mu.Lock()
	e.logs = append(e.logs, LogEntry{At: time.Now(), Level: level, Tag: tag, Message: msg})
	if len(e.logs) > 80 {
		e.logs = append([]LogEntry(nil), e.logs[len(e.logs)-80:]...)
	}
	e.mu.Unlock()
}

// Run starts market feeds (live Polymarket or built-in Demo) and runs the event-driven scan/execution loop until ctx ends.
func (e *Engine) Run(ctx context.Context) {
	e.publishView()

	switch e.cfg.Mode {
	case ModeDemoArb, ModeDemoLegging:
		go e.runDemoFeed(ctx, e.cfg.Mode == ModeDemoLegging)
	case ModeManualPaper:
		go e.runManualLiveFeed(ctx)
	case ModeLiveScan:
		liveExec, err := NewLiveExecutor(e.liveCfg)
		if err != nil {
			e.addLog("ERR", "LIVE", fmt.Sprintf("Live mode blocked: %v", err))
			e.mu.Lock()
			e.phase = "FEED_ERROR"
			e.observeOnly = true
			e.mu.Unlock()
			e.publishView()
			return
		}
		e.exec = liveExec
		e.addLog("WARN", "LIVE", fmt.Sprintf("Live Executor armed: %s", e.liveCfg.StatusSummary()))
		go e.runAutoScanLiveFeed(ctx)
		go e.runPhase3Sidecars(ctx)
	default:
		go e.runAutoScanLiveFeed(ctx)
		go e.runPhase3Sidecars(ctx)
	}

	scanTicker := time.NewTicker(250 * time.Millisecond)
	defer scanTicker.Stop()
	var lastEval time.Time

	for {
		select {
		case <-ctx.Done():
			return
		case <-e.scanTrigger:
			// Debounce bursts of WS updates to at most every 40ms for crisp <50ms reaction with low CPU.
			if time.Since(lastEval) >= 40*time.Millisecond {
				e.evaluateAndMaybeExecute(ctx)
				lastEval = time.Now()
			}
		case <-scanTicker.C:
			e.evaluateAndMaybeExecute(ctx)
			lastEval = time.Now()
		}
	}
}

func (e *Engine) runAutoScanLiveFeed(ctx context.Context) {
	e.addLog("INFO", "SCAN", "Discovering low-fee NegRisk & threshold events from Polymarket Gamma API...")
	e.publishView()

	events, err := e.gamma.DiscoverEvents(ctx, 40, 280)
	if err != nil {
		e.addLog("ERR", "SCAN", fmt.Sprintf("Gamma discovery failed: %v", err))
		e.mu.Lock()
		e.phase = "FEED_ERROR"
		e.mu.Unlock()
		e.publishView()
		return
	}
	for _, ev := range events {
		for _, m := range ev.Markets {
			e.books.RegisterMarket(m)
		}
	}
	tokens := e.scanner.SetEvents(events)
	e.addLog("INFO", "SCAN", fmt.Sprintf("Loaded %d events (%d tokens). Bootstrapping CLOB books...", len(events), len(tokens)))
	e.publishView()

	// Initial full REST snapshot so all books are immediately ready.
	go e.syncRESTBooks(ctx, tokens)

	// Start resilient direct CLOB WebSocket stream.
	e.ws = polymarket.NewWSClient(tokens, e.books.ApplyWSEvent, func() {
		go e.syncRESTBooks(ctx, tokens)
	})
	go e.ws.Run(ctx)

	// Low-frequency background consistency sync (every 30s) without ever clearing WS freshness!
	syncTicker := time.NewTicker(30 * time.Second)
	defer syncTicker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-syncTicker.C:
			e.syncRESTBooks(ctx, tokens)
		}
	}
}

func (e *Engine) runManualLiveFeed(ctx context.Context) {
	e.addLog("INFO", "PAIR", fmt.Sprintf("Loading manual markets: %s & %s", e.cfg.ManualSlugA, e.cfg.ManualSlugB))
	mA, errA := e.gamma.FetchMarketBySlug(ctx, e.cfg.ManualSlugA)
	mB, errB := e.gamma.FetchMarketBySlug(ctx, e.cfg.ManualSlugB)
	if errA != nil || errB != nil {
		e.addLog("ERR", "PAIR", fmt.Sprintf("Market lookup failed: A=%v B=%v", errA, errB))
		e.mu.Lock()
		e.phase = "FEED_ERROR"
		e.mu.Unlock()
		e.publishView()
		return
	}
	e.books.RegisterMarket(mA)
	e.books.RegisterMarket(mB)
	payout := e.cfg.ManualPayout
	if !payout.IsPositive() {
		payout = decimal.NewFromInt(1)
	}
	tokens := e.scanner.SetManualPairs([]strategy.ManualPair{{
		MarketA: mA, OutcomeA: e.cfg.ManualOutA,
		MarketB: mB, OutcomeB: e.cfg.ManualOutB,
		PayoutFloor: payout,
	}})
	go e.syncRESTBooks(ctx, tokens)

	e.ws = polymarket.NewWSClient(tokens, e.books.ApplyWSEvent, func() {
		go e.syncRESTBooks(ctx, tokens)
	})
	go e.ws.Run(ctx)

	syncTicker := time.NewTicker(15 * time.Second)
	defer syncTicker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-syncTicker.C:
			e.syncRESTBooks(ctx, tokens)
		}
	}
}

func (e *Engine) syncRESTBooks(ctx context.Context, tokens []string) {
	if len(tokens) == 0 {
		return
	}
	sctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	books, err := e.clob.FetchBooks(sctx, tokens)
	if err != nil {
		e.addLog("WARN", "CLOB", fmt.Sprintf("REST book sync partial/err: %v", err))
		return
	}
	for _, b := range books {
		e.books.ApplyRESTBook(b)
	}
	e.triggerScan()
}

func (e *Engine) evaluateAndMaybeExecute(ctx context.Context) {
	cash := e.ledger.Cash()
	summary := e.scanner.Evaluate(e.books, cash)
	now := time.Now()

	// Record near-miss telemetry (throttled once per 15s per opportunity ID).
	for _, opp := range summary.Opportunities {
		if opp.Executable {
			e.mu.Lock()
			e.oppsSeen++
			e.mu.Unlock()
		} else if opp.RejectReason != "WAITING_BOOK" && opp.RejectReason != "EMPTY_SIDE" &&
			(opp.GrossProfit.IsPositive() || opp.NetEdgeBps.GreaterThanOrEqual(decimal.NewFromInt(-100))) {
			e.mu.Lock()
			prev := e.lastNearLog[opp.ID]
			shouldLog := prev.IsZero() || now.Sub(prev) > 15*time.Second
			if shouldLog {
				e.lastNearLog[opp.ID] = now
				e.nearMissSeen++
			}
			e.mu.Unlock()
			if shouldLog && e.store != nil {
				_ = e.store.AppendOpportunity(opp)
			}
		}
	}

	e.mu.Lock()
	e.lastScan = summary
	e.lastScanAt = now
	paused := e.paused
	observeOnly := e.observeOnly
	globalCool := e.globalCool
	riskCfg := e.riskCfg
	tripped := e.ledger.IsCircuitTripped()

	switch {
	case tripped:
		e.phase = "CIRCUIT_STOP"
	case paused:
		e.phase = "PAUSED"
	case observeOnly:
		e.phase = "OBSERVE"
	case now.Before(globalCool):
		e.phase = "COOLDOWN"
	case e.executing.Load():
		e.phase = "EXECUTING"
	default:
		e.phase = "SCANNING"
	}
	e.mu.Unlock()

	if !tripped && !paused && !observeOnly && !now.Before(globalCool) && !e.executing.Load() {
		for _, opp := range summary.Opportunities {
			if !opp.Executable {
				break // sorted Executable first
			}
			// Enforce max open positions for held strategies (MONO/PAIR).
			isInstantMerge := opp.Kind == strategy.KindNegRiskYes || opp.Kind == strategy.KindNegRiskNo || opp.Kind == strategy.KindNegRiskConvert
			if !isInstantMerge && e.ledger.OpenPositionCount() >= riskCfg.MaxOpenPositions {
				continue
			}
			e.mu.RLock()
			cd := e.cooldowns[opp.ID]
			e.mu.RUnlock()
			if now.Before(cd) {
				continue
			}
			if e.executing.CompareAndSwap(false, true) {
				cp := opp
				go e.executeOpportunity(ctx, cp)
				break
			}
		}
	}

	e.publishView()
}

func (e *Engine) executeOpportunity(ctx context.Context, opp strategy.Opportunity) {
	defer e.executing.Store(false)

	seq := e.tradeSeq.Add(1)
	tradeID := fmt.Sprintf("T%04d", seq)
	e.addLog("INFO", "SIGNAL", fmt.Sprintf("[%s] %s | Q=%s NetEdge=%sbps EstPnL=$%s",
		opp.Kind, opp.Summary, opp.Shares.String(), opp.NetEdgeBps.StringFixed(1), opp.NetProfit.StringFixed(4)))

	// Check if this is a Maker-Taker ($0 Maker fee) hybrid opportunity.
	makerIdx := -1
	for i, lg := range opp.Legs {
		if lg.IsMaker {
			makerIdx = i
			break
		}
	}

	receipts := make([]OrderReceipt, len(opp.Legs))
	if makerIdx >= 0 {
		// Stage 1: Submit POST_ONLY passive Maker leg ($0 fee!).
		mlg := opp.Legs[makerIdx]
		mCtx, mCancel := context.WithTimeout(ctx, 2200*time.Millisecond)
		mReq := OrderRequest{
			RequestID: fmt.Sprintf("%s-M%d", tradeID, makerIdx+1),
			Token:     mlg.Token, Slug: mlg.Market.Slug, Outcome: mlg.Outcome,
			Side: mlg.Side, Shares: opp.Shares, Limit: mlg.MakerPrice,
			FeeRate: decimal.Zero, MinSize: mlg.MinOrder, NegRisk: mlg.Market.NegRisk,
		}
		mRec, err := e.exec.SubmitPostOnly(mCtx, mReq)
		mCancel()
		if err != nil {
			mRec.Filled = false
			mRec.Reason = err.Error()
		}
		receipts[makerIdx] = mRec
		if !mRec.Filled {
			e.addLog("INFO", "MAKER", fmt.Sprintf("%s Maker leg %s @%s cancelled (%s)", tradeID, mlg.Market.DisplayLabel(), mlg.MakerPrice.StringFixed(3), mRec.Reason))
			e.mu.Lock()
			e.cooldowns[opp.ID] = time.Now().Add(4 * time.Second)
			e.mu.Unlock()
			return
		}
		e.addLog("FILL", "MAKER", fmt.Sprintf("%s Maker leg filled @%s (0%% fee)! Firing %d Taker legs...", tradeID, mRec.AvgPrice.StringFixed(3), len(opp.Legs)-1))

		// Stage 2: Maker leg filled -> fire remaining legs concurrently via FOK Taker!
		var wg sync.WaitGroup
		tCtx, tCancel := context.WithTimeout(ctx, 900*time.Millisecond)
		defer tCancel()
		for i, leg := range opp.Legs {
			if i == makerIdx {
				continue
			}
			wg.Add(1)
			go func(idx int, lg strategy.LegSpec) {
				defer wg.Done()
				req := OrderRequest{
					RequestID: fmt.Sprintf("%s-T%d", tradeID, idx+1),
					Token:     lg.Token, Slug: lg.Market.Slug, Outcome: lg.Outcome,
					Side: lg.Side, Shares: opp.Shares, Limit: lg.Sweep.LimitPrice,
					FeeRate: lg.Market.FeeRate, MinSize: lg.MinOrder, NegRisk: lg.Market.NegRisk,
				}
				rec, err := e.exec.SubmitFOK(tCtx, req)
				if err != nil {
					rec.Filled = false
					rec.Reason = err.Error()
				}
				receipts[idx] = rec
			}(i, leg)
		}
		wg.Wait()
	} else {
		// Pure Taker Arb: Parallel FOK submission across all legs (no sequential RTT waste!).
		var wg sync.WaitGroup
		execCtx, cancel := context.WithTimeout(ctx, 800*time.Millisecond)
		defer cancel()

		for i, leg := range opp.Legs {
			wg.Add(1)
			go func(idx int, lg strategy.LegSpec) {
				defer wg.Done()
				req := OrderRequest{
					RequestID: fmt.Sprintf("%s-L%d", tradeID, idx+1),
					Token:     lg.Token, Slug: lg.Market.Slug, Outcome: lg.Outcome,
					Side: lg.Side, Shares: opp.Shares, Limit: lg.Sweep.LimitPrice,
					FeeRate: lg.Market.FeeRate, MinSize: lg.MinOrder, NegRisk: lg.Market.NegRisk,
				}
				rec, err := e.exec.SubmitFOK(execCtx, req)
				if err != nil {
					rec.Filled = false
					rec.Reason = err.Error()
				}
				receipts[idx] = rec
			}(i, leg)
		}
		wg.Wait()
	}

	var filled, failed []OrderReceipt
	for _, r := range receipts {
		if r.Filled {
			filled = append(filled, r)
		} else {
			failed = append(failed, r)
		}
	}

	e.mu.RLock()
	riskCfg := e.riskCfg
	e.mu.RUnlock()

	// Case 1: Zero legs filled -> clean FOK miss, zero exposure.
	if len(filled) == 0 {
		e.addLog("WARN", "FILL", fmt.Sprintf("%s all %d legs FOK unfilled (%s)", tradeID, len(failed), failed[0].Reason))
		e.mu.Lock()
		e.cooldowns[opp.ID] = time.Now().Add(3 * time.Second)
		e.mu.Unlock()
		return
	}

	// Case 2: All legs filled -> Book merged/converted profit OR held hedged position!
	if len(failed) == 0 {
		isInstantMerge := opp.Kind == strategy.KindNegRiskYes || opp.Kind == strategy.KindNegRiskNo || opp.Kind == strategy.KindNegRiskConvert || opp.Kind == strategy.KindMakerTaker
		payoutTotal := opp.PayoutPerUnit.Mul(opp.Shares)
		var rec TradeRecord
		if isInstantMerge {
			reason := fmt.Sprintf("All %d legs filled & merged/converted atomically", len(filled))
			rec = e.ledger.RecordMergedArb(tradeID, opp, filled, payoutTotal, reason)
			e.addLog("FILL", "MERGE", fmt.Sprintf("%s [%s] Q=%s Realized=+$%s Fees=$%s",
				tradeID, opp.Kind, opp.Shares.String(), rec.RealizedPnL.StringFixed(4), rec.TotalFees.StringFixed(4)))
		} else {
			reason := fmt.Sprintf("All %d legs filled; held hedged for >=$%s payout", len(filled), payoutTotal.StringFixed(2))
			rec = e.ledger.RecordHeldArb(tradeID, opp, filled, payoutTotal, reason)
			e.addLog("FILL", "FILL", fmt.Sprintf("%s [%s] Q=%s Cost=$%s Locked=+$%s",
				tradeID, opp.Kind, opp.Shares.String(), rec.TotalCost.StringFixed(4), rec.LockedPnL.StringFixed(4)))
		}
		if e.store != nil {
			_ = e.store.AppendTrade(rec)
		}
		e.mu.Lock()
		e.cooldowns[opp.ID] = time.Now().Add(5 * time.Second)
		e.mu.Unlock()
		e.publishView()
		return
	}

	// Case 3: Partial-group legging! Immediately unwind all filled legs back to flat.
	e.addLog("WARN", "HEDGE", fmt.Sprintf("%s LEGGING! %d/%d filled (%s). Unwinding filled legs...",
		tradeID, len(filled), len(receipts), failed[0].Reason))

	hedgeCtx, hCancel := context.WithTimeout(ctx, 1200*time.Millisecond)
	defer hCancel()
	hedgeReceipts := make([]OrderReceipt, len(filled))
	allHedged := true
	for i, fl := range filled {
		unwindSide := "sell"
		if fl.Side == "sell" {
			unwindSide = "buy"
		}
		// Find leg metadata for fee rate.
		var feeRate decimal.Decimal
		for _, lg := range opp.Legs {
			if lg.Token == fl.Token {
				feeRate = lg.Market.FeeRate
				break
			}
		}
		hReq := OrderRequest{
			RequestID: fmt.Sprintf("%s-H%d", tradeID, i+1),
			Token:     fl.Token,
			Slug:      fl.Slug,
			Outcome:   fl.Outcome,
			Side:      unwindSide,
			Shares:    fl.Shares,
			Limit:     decimal.Zero, // market FOK sweep to exit exposure immediately
			FeeRate:   feeRate,
		}
		hr, err := e.exec.SubmitFOK(hedgeCtx, hReq)
		if err != nil || !hr.Filled {
			allHedged = false
			if err != nil {
				hr.Reason = err.Error()
			}
		}
		hedgeReceipts[i] = hr
	}

	reason := fmt.Sprintf("Legging (%d/%d filled, miss=%s); unwound=%t", len(filled), len(receipts), failed[0].Reason, allHedged)
	rec := e.ledger.RecordUnwoundLegging(tradeID, opp, filled, hedgeReceipts, allHedged, reason, riskCfg.MaxDailyLoss)
	e.addLog("ERR", "HEDGE", fmt.Sprintf("%s unwound PnL=$%s | Cooldown %s",
		tradeID, rec.RealizedPnL.StringFixed(4), riskCfg.Cooldown))
	if e.store != nil {
		_ = e.store.AppendTrade(rec)
	}

	e.mu.Lock()
	e.globalCool = time.Now().Add(riskCfg.Cooldown)
	e.cooldowns[opp.ID] = time.Now().Add(riskCfg.Cooldown)
	e.mu.Unlock()
	e.publishView()
}

func (e *Engine) publishView() {
	e.mu.RLock()
	wsStatus := polymarket.WSStatus{Connected: e.cfg.Mode == ModeDemoArb || e.cfg.Mode == ModeDemoLegging, RTTMS: 12}
	if e.ws != nil {
		wsStatus = e.ws.Status()
	}
	logsCopy := append([]LogEntry(nil), e.logs...)
	cryptoCopy := make(map[string]feeds.CryptoQuote, len(e.cryptoQuotes))
	for k, v := range e.cryptoQuotes {
		cryptoCopy[k] = v
	}
	auditCopy := append([]advisor.AuditFinding(nil), e.auditFindings...)
	shields := e.news.ActiveShields()
	snap := EngineSnapshot{
		Mode:              e.cfg.Mode,
		Phase:             e.phase,
		Paused:            e.paused,
		ObserveOnly:       e.observeOnly,
		WS:                wsStatus,
		Scan:              e.lastScan,
		Portfolio:         e.ledger.Snapshot(),
		RecentTrades:      e.books.RecentTrades(10),
		Logs:              logsCopy,
		OpportunitiesSeen: e.oppsSeen,
		NearMissSeen:      e.nearMissSeen,
		CooldownUntil:     e.globalCool,
		LastScanAt:        e.lastScanAt,
		LiveStatus:        e.liveCfg.StatusSummary(),
		CryptoQuotes:      cryptoCopy,
		NewsItems:         e.news.RecentItems(15),
		ActiveShields:     len(shields),
		AuditFindings:     auditCopy,
	}
	if e.store != nil {
		snap.TelemetryDir = e.store.Dir()
	}
	e.mu.RUnlock()

	select {
	case e.views <- snap:
	default:
		select {
		case <-e.views:
		default:
		}
		select {
		case e.views <- snap:
		default:
		}
	}
}

// runPhase3Sidecars runs asynchronous external hard-data pricing (Binance/Deribit + Open-Meteo),
// breaking-news kill-switch shield, and offline AI resolution-rule auditing without ever touching hot-path latency.
func (e *Engine) runPhase3Sidecars(ctx context.Context) {
	// Wait briefly for initial event discovery to populate.
	select {
	case <-ctx.Done():
		return
	case <-time.After(3 * time.Second):
	}

	runData := func() {
		events := e.scanner.Events()
		if len(events) == 0 {
			return
		}
		fctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		quotes := e.crypto.FetchQuotes(fctx)
		if len(quotes) > 0 {
			e.mu.Lock()
			e.cryptoQuotes = quotes
			e.mu.Unlock()
		}
		cfg := e.scanner.Config()
		extOpps := feeds.EvaluateCryptoFairValue(events, e.books, quotes, cfg.MaxTradeUSD, cfg.MinEdgeBps)
		wxOpps := feeds.EvaluateWeatherFairValue(fctx, e.weather, events, e.books)
		extOpps = append(extOpps, wxOpps...)
		e.scanner.SetExternalOpportunities(extOpps)
		e.triggerScan()
	}

	runNewsAndAudit := func(doAudit bool) {
		events := e.scanner.Events()
		if len(events) == 0 {
			return
		}
		nctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		e.news.PollOnce(nctx, events)
		shields := e.news.ActiveShields()
		e.scanner.SetKillSwitch(shields)
		if len(shields) > 0 {
			_ = e.exec.CancelAll(nctx)
			e.addLog("WARN", "NEWS", fmt.Sprintf("News Kill-Switch active on %d event(s); passive orders cancelled", len(shields)))
		}
		if doAudit {
			flags, findings := e.auditor.AuditEvents(nctx, events)
			e.scanner.SetAIRiskFlags(flags, nil)
			e.mu.Lock()
			e.auditFindings = findings
			e.mu.Unlock()
			if len(findings) > 0 {
				e.addLog("INFO", "AUDIT", fmt.Sprintf("Rule audit complete: %d warning(s), %d high-risk blocked (LLM=%t)",
					len(findings), len(flags), e.auditor.LLMEnabled()))
			}
		}
		e.triggerScan()
	}

	go runData()
	go runNewsAndAudit(true)

	dataTick := time.NewTicker(25 * time.Second)
	newsTick := time.NewTicker(45 * time.Second)
	auditTick := time.NewTicker(10 * time.Minute)
	defer dataTick.Stop()
	defer newsTick.Stop()
	defer auditTick.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-dataTick.C:
			go runData()
		case <-newsTick.C:
			go runNewsAndAudit(false)
		case <-auditTick.C:
			go runNewsAndAudit(true)
		}
	}
}

// runDemoFeed creates a realistic multi-event NegRisk (0% Geopolitics) + Threshold feed
// so users can verify dynamic sizing, parallel multi-leg fills, merges, and legging unwinds offline.
func (e *Engine) runDemoFeed(ctx context.Context, triggerLegging bool) {
	evNegRisk := polymarket.Event{
		ID: "demo-ev-geo", Slug: "demo-geopolitics-summit-outcome", Title: "[DEMO] Geopolitics Summit Outcome (0% Fee NegRisk)",
		NegRisk: true, Active: true, TotalRawMarkets: 3,
		Markets: []polymarket.Market{
			{ID: "m1", Slug: "demo-geo-a", GroupItemTitle: "Option A", Question: "Summit Outcome A?", ConditionID: "0x" + "1111111111111111111111111111111111111111111111111111111111111111",
				YesToken: "9001", NoToken: "9002", TickSize: decimal.New(1, -2), MinOrderSize: decimal.NewFromInt(5), FeeRate: decimal.Zero, FeeKnown: true, AcceptingOrders: true, NegRisk: true},
			{ID: "m2", Slug: "demo-geo-b", GroupItemTitle: "Option B", Question: "Summit Outcome B?", ConditionID: "0x" + "2222222222222222222222222222222222222222222222222222222222222222",
				YesToken: "9003", NoToken: "9004", TickSize: decimal.New(1, -2), MinOrderSize: decimal.NewFromInt(5), FeeRate: decimal.Zero, FeeKnown: true, AcceptingOrders: true, NegRisk: true},
			{ID: "m3", Slug: "demo-geo-c", GroupItemTitle: "Option C", Question: "Summit Outcome C?", ConditionID: "0x" + "3333333333333333333333333333333333333333333333333333333333333333",
				YesToken: "9005", NoToken: "9006", TickSize: decimal.New(1, -2), MinOrderSize: decimal.NewFromInt(5), FeeRate: decimal.Zero, FeeKnown: true, AcceptingOrders: true, NegRisk: true},
		},
	}
	evThresh := polymarket.Event{
		ID: "demo-ev-btc", Slug: "demo-btc-year-end-price", Title: "[DEMO] BTC Year-End Thresholds (1% Fee Mono)",
		NegRisk: false, Active: true, TotalRawMarkets: 2, EndDate: "2026-12-31", ResolutionSource: "Binance",
		Markets: []polymarket.Market{
			{ID: "m4", Slug: "demo-btc-100k", GroupItemTitle: "Above $100k", Question: "Will BTC close above $100k?", ConditionID: "0x" + "4444444444444444444444444444444444444444444444444444444444444444",
				YesToken: "9007", NoToken: "9008", TickSize: decimal.New(1, -2), MinOrderSize: decimal.NewFromInt(5), FeeRate: decimal.New(1, -2), FeeKnown: true, AcceptingOrders: true, EndDate: "2026-12-31", ResolutionSource: "Binance"},
			{ID: "m5", Slug: "demo-btc-110k", GroupItemTitle: "Above $110k", Question: "Will BTC close above $110k?", ConditionID: "0x" + "5555555555555555555555555555555555555555555555555555555555555555",
				YesToken: "9009", NoToken: "9010", TickSize: decimal.New(1, -2), MinOrderSize: decimal.NewFromInt(5), FeeRate: decimal.New(1, -2), FeeKnown: true, AcceptingOrders: true, EndDate: "2026-12-31", ResolutionSource: "Binance"},
		},
	}

	events := []polymarket.Event{evNegRisk, evThresh}
	for _, ev := range events {
		for _, m := range ev.Markets {
			e.books.RegisterMarket(m)
		}
	}
	e.scanner.SetEvents(events)
	if triggerLegging {
		e.paper.SetFailToken("9005") // Force 3rd leg of NegRisk YES bundle to miss FOK!
		e.addLog("WARN", "DEMO", "Legging Demo active: leg 3 (token 9005) will miss FOK to test auto-unwind")
	} else {
		e.addLog("INFO", "DEMO", "Arb Demo active: simulating live NegRisk (0% fee) & Threshold books")
	}

	tick := time.NewTicker(400 * time.Millisecond)
	defer tick.Stop()
	step := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			step++
			nowMS := time.Now().UnixMilli()
			// Oscillate NegRisk YES sum between $0.975 (arb!) and $1.02 (no arb).
			wave := math.Sin(float64(step) * 0.45)
			askA := 0.34
			askB := 0.33
			askC := 0.33
			if wave > 0.35 {
				askA, askB, askC = 0.32, 0.32, 0.33 // Sum = 0.97 -> +309 bps arb!
			}
			push := func(tok, cond string, askP float64) {
				pAsk := decimal.NewFromFloat(askP).Round(2)
				pBid := pAsk.Sub(decimal.New(2, -2))
				if !pBid.IsPositive() {
					pBid = decimal.New(1, -2)
				}
				e.books.ApplyRESTBook(polymarket.RESTBook{
					AssetID: tok, Market: cond, TimestampMS: nowMS,
					TickSize: decimal.New(1, -2), MinOrderSize: decimal.NewFromInt(5),
					Asks: []polymarket.Level{
						{Price: pAsk, Size: decimal.NewFromInt(12)},
						{Price: pAsk.Add(decimal.New(2, -2)), Size: decimal.NewFromInt(40)},
						{Price: pAsk.Add(decimal.New(4, -2)), Size: decimal.NewFromInt(85)},
					},
					Bids: []polymarket.Level{
						{Price: pBid, Size: decimal.NewFromInt(25)},
						{Price: pBid.Sub(decimal.New(2, -2)), Size: decimal.NewFromInt(60)},
					},
				})
			}
			push("9001", evNegRisk.Markets[0].ConditionID, askA)
			push("9002", evNegRisk.Markets[0].ConditionID, 1.01-askA)
			push("9003", evNegRisk.Markets[1].ConditionID, askB)
			push("9004", evNegRisk.Markets[1].ConditionID, 1.01-askB)
			push("9005", evNegRisk.Markets[2].ConditionID, askC)
			push("9006", evNegRisk.Markets[2].ConditionID, 1.01-askC)

			// Threshold pair: BTC >100k YES + BTC >110k NO
			push("9007", evThresh.Markets[0].ConditionID, 0.56)
			push("9008", evThresh.Markets[0].ConditionID, 0.46)
			push("9009", evThresh.Markets[1].ConditionID, 0.54)
			push("9010", evThresh.Markets[1].ConditionID, 0.45) // 0.56 + 0.45 = 1.01 (-100bps near-miss!)
		}
	}
}
