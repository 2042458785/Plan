package taker

import (
	"context"
	"errors"
	"fmt"
	"time"

	"Polymarket/src/pkg/papermcp"

	"github.com/shopspring/decimal"
)

type MarketIO interface {
	Status() papermcp.Status
	Snapshot(context.Context) (papermcp.Snapshot, error)
	Fill(context.Context, papermcp.FillRequest) (papermcp.FillResult, error)
	Reconnect()
}

type FillResolver interface {
	ResolveFill(context.Context, papermcp.FillRequest) (papermcp.ResolveResult, error)
}

var ErrExecutionUnknown = errors.New("execution outcome unknown; reconciliation required")

type Config struct {
	Balance      decimal.Decimal
	Shares       decimal.Decimal
	PayoutFloor  decimal.Decimal
	MaxAge       time.Duration
	HedgeTimeout time.Duration
	Reviewed     bool
	ObserveOnly  bool
	AutoScan     bool
}

type View struct {
	Quote          *Quote
	StaleRejected  int
	MCP            papermcp.Status
	Snapshot       papermcp.Snapshot
	Ledger         Ledger
	Phase          string
	Paused         bool
	CooldownUntil  time.Time
	Sync           time.Duration
	Reason         string
	LocalTS        bool
	Checked        int
	Eligible       int
	Profitable     int
	ScanMarkets    int
	ScanEligible   int
	ScanProfitable int
	TotalRTT       time.Duration
	MaxRTT         time.Duration
	Logs           []string
}

type Command int

const (
	TogglePause Command = iota
	Reconnect
)

const (
	idle     = "IDLE"
	pendingA = "A PENDING"
	pendingB = "B PENDING"
	hedging  = "HEDGING"
	failed   = "HEDGE FAILED"
	cooldown = "COOLDOWN"
	unknown  = "EXECUTION UNKNOWN"
)

const hedgeCooldown = 30 * time.Second

const residualMinimumReason = "residual exposure below minimum order size; manual reconciliation required"

type event struct {
	kind     string
	id       uint64
	snapshot papermcp.Snapshot
	sweep    Sweep
	finished time.Time
	err      error
	scan     bool
}

type runState struct {
	rules         [2]string
	rulesChanged  bool
	lastFeedError string
	View
	orderID         uint64
	deadline        time.Time
	timer           *time.Timer
	cancelB         context.CancelFunc
	lastSnapshot    string
	scanAttempts    map[string]string
	scanSpent       map[string]uint64
	lastSignal      time.Time
	lastPollError   string
	lastMCPError    string
	pending         pendingTrade
	polling         bool
	recoverExposure bool
	bProcessed      bool
	hedgeAttempt    uint64
}

func (s *runState) log(format string, args ...any) {
	line := time.Now().Format("15:04:05.000") + " " + fmt.Sprintf(format, args...)
	s.Logs = append(s.Logs, line)
	if len(s.Logs) > 80 {
		s.Logs = append([]string(nil), s.Logs[len(s.Logs)-80:]...)
	}
}

func Run(ctx context.Context, io MarketIO, cfg Config, controls <-chan Command, output chan View) {
	ticker := time.NewTicker(PollInterval)
	defer ticker.Stop()
	events := make(chan event, 8)
	state := runState{View: View{Phase: idle, Ledger: Ledger{Cash: cfg.Balance}}}
	if cfg.AutoScan {
		cfg.PayoutFloor = one
		state.scanAttempts = make(map[string]string)
		state.scanSpent = make(map[string]uint64)
	}
	defer state.clearDeadline()
	send := func(result event) {
		select {
		case events <- result:
		case <-ctx.Done():
		}
	}
	publish := func() {
		view := state.View
		view.Logs = append([]string(nil), view.Logs...)
		select {
		case output <- view:
		default:
			select {
			case <-output:
			default:
			}
			select {
			case output <- view:
			default:
			}
		}
	}
	for {
		select {
		case <-ctx.Done():
			return
		case control, open := <-controls:
			if !open {
				controls = nil
				continue
			}
			switch control {
			case TogglePause:
				if state.rulesChanged {
					state.log("Market rules changed; review again before restarting")
				} else if state.Phase == unknown {
					state.log("Execution outcome unknown; restart only after reconciliation")
				} else if state.Phase == failed {
					state.log("Risk paused; reconnect to retry outstanding hedge")
				} else {
					state.Paused = !state.Paused
					state.log("New signals paused=%t", state.Paused)
				}
			case Reconnect:
				io.Reconnect()
				state.recoverExposure = state.Phase == failed
				state.Snapshot = papermcp.Snapshot{}
				state.Quote = nil
				state.log("MCP reconnect requested")
			}
		case <-ticker.C:
			status := io.Status()
			if status.Error != "" && status.Error != state.lastMCPError {
				state.log("MCP: DEAD %s", status.Error)
			}
			state.lastMCPError = status.Error
			if status.Session != state.MCP.Session || !status.Ready {
				state.Snapshot = papermcp.Snapshot{}
				state.Quote = nil
				state.ScanMarkets, state.ScanEligible, state.ScanProfitable = 0, 0, 0
				if state.Phase != unknown {
					state.Reason = "waiting for new session"
				}
				state.LocalTS = false
			}
			state.MCP = status
			if status.Ready && !state.polling {
				state.polling = true
				pinned := state.pinnedSlug()
				scan := cfg.AutoScan && pinned == ""
				go func() {
					call, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
					defer cancel()
					var s papermcp.Snapshot
					var err error
					if scan {
						s, err = readScan(call, io)
					} else {
						s, err = readPair(call, io, pinned)
					}
					send(event{kind: "snapshot", snapshot: s, finished: time.Now(), err: err, scan: scan})
				}()
			}
		case result := <-events:
			if result.kind == "snapshot" {
				state.polling = false
				if result.err != nil {
					state.Snapshot = papermcp.Snapshot{}
					state.Quote = nil
					if result.scan {
						state.ScanMarkets, state.ScanEligible, state.ScanProfitable = 0, 0, 0
					}
					if state.Phase != unknown {
						state.Reason = "snapshot unavailable"
					}
					message := result.err.Error()
					if message != state.lastPollError && !errors.Is(result.err, papermcp.ErrUnavailable) {
						state.log("Snapshot unavailable: %s", message)
					}
					state.lastPollError = message
				} else if status := io.Status(); status.Ready && status.Session == result.snapshot.Session {
					state.MCP = status
					state.lastPollError = ""
					state.onSnapshot(ctx, io, cfg, result, send)
				}
			} else if result.id == state.orderID {
				// A validated receipt remains a fill even if the connection changes
				// before this event is handled. Discarding it would lose inventory.
				state.onExecution(ctx, io, cfg, result, send)
				if cfg.AutoScan && state.pinnedSlug() == "" {
					setRecoveryMarket(io, "")
				}
			}
		}
		publish()
	}
}

func (s *runState) onSnapshot(ctx context.Context, io MarketIO, cfg Config, result event, send func(event)) {
	snapshot := result.snapshot
	now := time.Now()
	var scan scanSelection
	if result.scan {
		scan = selectCompleteSet(snapshot, cfg.Shares, s.Ledger.Cash, now, cfg.MaxAge, s.scanAttempts, s.scanSpent)
		s.ScanMarkets, s.ScanEligible, s.ScanProfitable = scan.markets, scan.eligible, scan.profitable
		snapshot.Legs = scan.best.legs
		if snapshot.Legs == nil {
			snapshot.Legs = scan.display.legs
		}
	}
	s.Snapshot = snapshot
	s.Quote = nil
	if snapshot.FeedError != "" && snapshot.FeedError != s.lastFeedError {
		s.log("WS: DOWN %s", snapshot.FeedError)
	}
	s.lastFeedError = snapshot.FeedError
	if cfg.Reviewed && !cfg.AutoScan && len(snapshot.Legs) == 2 {
		rules := [2]string{snapshot.Legs[0].RulesFingerprint, snapshot.Legs[1].RulesFingerprint}
		if s.rules == [2]string{} {
			s.rules = rules
		} else if rules != s.rules && !s.rulesChanged {
			s.rulesChanged, s.Paused = true, true
			s.log("Market rules changed; new signals paused")
		}
	}
	if !cfg.AutoScan {
		if pnl, ok := s.Ledger.settle(snapshot); ok {
			s.log("[SETTLED] pair realized %s", pnl.StringFixed(5))
		}
	}
	s.Checked++
	rtt := result.finished.Sub(snapshot.RequestedAt)
	if rtt >= 0 {
		s.TotalRTT += rtt
		s.MaxRTT = max(s.MaxRTT, rtt)
	}
	if result.scan && s.Phase == cooldown && !now.Before(s.CooldownUntil) {
		s.Phase, s.CooldownUntil = idle, time.Time{}
	}
	if result.scan && len(snapshot.Legs) == 0 {
		s.LocalTS, s.Sync = false, 0
		switch {
		case s.Phase == cooldown:
			s.Reason = "cooldown after hedge"
		case s.Paused:
			s.Reason = "new signals paused"
		case scan.markets == 0 || !snapshot.WS:
			s.Reason = "waiting for scan markets"
		default:
			s.Reason = "no complete set meets quote checks"
		}
		return
	}
	skew, err := Sync(snapshot)
	s.Sync = skew
	previousLocalTS := s.LocalTS
	s.LocalTS = errors.Is(err, ErrLocalTS)
	if s.LocalTS && !previousLocalTS {
		s.log("[LOCAL_TS] exchange timestamp missing; strategy skipped")
	}
	if s.recoverExposure && s.Phase == failed && snapshot.WS && len(snapshot.Legs) == 2 {
		if ValidateLeg(snapshot, snapshot.Legs[0], now, cfg.MaxAge) == nil {
			s.recoverExposure = false
			s.startHedge(ctx, io, cfg, send)
		}
	}
	if err == nil {
		for _, leg := range snapshot.Legs {
			if err = ValidateLeg(snapshot, leg, now, cfg.MaxAge); err != nil {
				break
			}
		}
	}
	if err != nil {
		if errors.Is(err, ErrStale) {
			s.StaleRejected++
		}
		if s.Phase != unknown {
			s.Reason = err.Error()
		}
		return
	}
	s.Eligible++
	if s.Phase == unknown {
		s.Reason = ErrExecutionUnknown.Error()
		return
	}
	if s.Phase == failed {
		if s.Reason == "" {
			s.Reason = "hedge failed; trading paused"
		}
		return
	}
	if s.rulesChanged {
		s.Reason = "market rules changed; review required"
		return
	}
	if s.Paused {
		s.Reason = "new signals paused"
		return
	}
	if s.Phase == cooldown {
		if now.Before(s.CooldownUntil) {
			s.Reason = "cooldown after hedge"
			return
		}
		s.Phase, s.CooldownUntil = idle, time.Time{}
	}
	if s.Phase != idle {
		s.Reason = "waiting for outstanding execution"
		return
	}
	if cfg.AutoScan && !result.scan {
		// A pinned request can return after the last leg completed. It updates
		// the display only; the next universe scan must nominate any new order.
		return
	}
	if s.Ledger.Paired.Shares.IsPositive() {
		s.Reason = "paired position awaiting settlement"
		return
	}
	if !cfg.Reviewed {
		s.Reason = "observe only: verify settlement rules before simulating"
		return
	}
	var quote Quote
	if result.scan {
		if scan.best.legs == nil {
			s.Quote = &scan.display.quote
			s.Reason = "no executable complete-set opportunity"
			return
		}
		quote = scan.best.quote
	} else {
		quote, err = CalculateVWAP(snapshot, cfg.Shares, cfg.PayoutFloor, s.Ledger.Cash, now, cfg.MaxAge)
		if err != nil {
			s.Reason = err.Error()
			return
		}
	}
	s.Quote = &quote
	if !quote.NetFloor.IsPositive() {
		s.Reason = "no positive net payout floor"
		return
	}
	if quote.limitCost.GreaterThan(s.Ledger.Cash) {
		s.Reason = "order limits may exceed virtual balance"
		return
	}
	if !quote.limitCost.LessThan(cfg.Shares.Mul(cfg.PayoutFloor)) {
		s.Reason = "order limits may erase quoted profit"
		return
	}
	s.Profitable++
	s.Reason = "net floor $" + quote.NetFloor.StringFixed(5)
	if s.lastSignal.IsZero() || now.Sub(s.lastSignal) >= 10*time.Second {
		s.lastSignal = now
		s.log("[SIGNAL] net floor=%s | A VWAP=%s B VWAP=%s", quote.NetFloor.StringFixed(5),
			quote.Legs[0].VWAP().String(), quote.Legs[1].VWAP().String())
	}
	key := snapshot.Generation + "/" + snapshot.ID
	if cfg.ObserveOnly || s.Paused || s.Phase != idle || !s.Ledger.Paired.Shares.IsZero() || (!cfg.AutoScan && key == s.lastSnapshot) {
		return
	}
	s.lastSnapshot = key
	s.orderID++
	s.Phase = pendingA
	request := fillRequest(s.orderID, "a", snapshot, snapshot.Legs[0], "buy", cfg.Shares, quote.Legs[0].Limit())
	tokens := [2]string{snapshot.Legs[0].Token, snapshot.Legs[1].Token}
	// Preserve the target and B price limit across async calls.
	s.pending = pendingTrade{tokens: tokens, bLimit: quote.Legs[1].Limit(), bLeg: snapshot.Legs[1]}
	if result.scan {
		s.pending.slug = snapshot.Legs[0].Slug
		s.pending.scanSession = snapshot.Session
		setRecoveryMarket(io, s.pending.slug)
		if s.scanAttempts == nil {
			s.scanAttempts = make(map[string]string)
		}
		s.scanAttempts[snapshot.Legs[0].ConditionID] = scan.best.key
	}
	pending, cash := s.pending, s.Ledger.Cash
	id := s.orderID
	go func() {
		call, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
		defer cancel()
		var sweep Sweep
		var err error
		if pending.slug != "" {
			sweep, err = executeScanA(call, io, cfg, request, snapshot.Legs, pending.bLimit, cash)
		} else {
			sweep, err = execute(call, io, request, snapshot.Legs[0])
		}
		send(event{kind: "a", id: id, sweep: sweep, err: err})
	}()
}

type pendingTrade struct {
	tokens      [2]string
	bLimit      decimal.Decimal
	bLeg        papermcp.Leg
	slug        string
	scanSession uint64
}

func setRecoveryMarket(io MarketIO, slug string) {
	if recovery, ok := io.(interface{ SetRecoveryMarket(string) }); ok {
		recovery.SetRecoveryMarket(slug)
	}
}

func (s *runState) pinnedSlug() string {
	if s.Ledger.Exposure.Shares.IsPositive() || s.Ledger.Paired.Shares.IsPositive() {
		return s.pending.slug
	}
	switch s.Phase {
	case pendingA, pendingB, hedging, failed, unknown:
		return s.pending.slug
	default:
		return ""
	}
}

func fillRequest(id uint64, suffix string, snapshot papermcp.Snapshot, leg papermcp.Leg, side string, shares, limit decimal.Decimal) papermcp.FillRequest {
	return papermcp.FillRequest{RequestID: fmt.Sprintf("%d-%s", id, suffix), Session: snapshot.Session,
		Generation: snapshot.Generation, SnapshotID: snapshot.ID, Token: leg.Token,
		Side: side, Shares: shares, Limit: limit, Intent: "taker", OrderType: "FOK"}
}

func execute(ctx context.Context, io MarketIO, request papermcp.FillRequest, leg papermcp.Leg) (Sweep, error) {
	result, err := io.Fill(ctx, request)
	if err != nil {
		resolver, ok := io.(FillResolver)
		if !ok {
			return Sweep{}, fmt.Errorf("%w: %v", ErrExecutionUnknown, err)
		}
		// Cancellation of a local RPC does not prove that the simulator did not
		// commit. Resolve atomically before booking a zero fill or hedging.
		resolveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 200*time.Millisecond)
		defer cancel()
		resolved, resolveErr := resolver.ResolveFill(resolveCtx, request)
		if resolveErr != nil {
			return Sweep{}, fmt.Errorf("%w: %v", ErrExecutionUnknown, resolveErr)
		}
		switch resolved.Status {
		case "cancelled":
			if resolved.Receipt != nil {
				return Sweep{}, fmt.Errorf("%w: cancellation contains a receipt", ErrExecutionUnknown)
			}
			return Sweep{}, nil
		case "completed":
			if resolved.Receipt == nil {
				return Sweep{}, fmt.Errorf("%w: missing resolved receipt", ErrExecutionUnknown)
			}
			result = *resolved.Receipt
		default:
			return Sweep{}, fmt.Errorf("%w: invalid resolution status", ErrExecutionUnknown)
		}
	}
	sweep, err := checkFill(request, leg, result)
	if err != nil {
		return Sweep{}, fmt.Errorf("%w: %v", ErrExecutionUnknown, err)
	}
	return sweep, nil
}

func (s *runState) onExecution(ctx context.Context, io MarketIO, cfg Config, result event, send func(event)) {
	switch result.kind {
	case "a":
		if s.Phase != pendingA {
			return
		}
		if errors.Is(result.err, ErrExecutionUnknown) {
			s.failUnknown(result.err)
			return
		}
		if result.err != nil || result.sweep.Shares.IsZero() {
			s.Phase = idle
			if result.err != nil {
				s.log("[A REJECTED] %s", result.err)
			} else {
				s.Reason = "a FOK unfilled; waiting for new quote"
				s.log("[A UNFILLED] FOK cancelled; waiting for new quote")
			}
			return
		}
		s.Ledger.confirmA(s.pending.tokens, result.sweep)
		if s.pending.slug != "" && s.scanSpent != nil {
			s.scanSpent[s.pending.bLeg.ConditionID] = s.pending.scanSession
		}
		s.log("[A FILL] shares=%s cost=%s", result.sweep.Shares, result.sweep.Cost())
		if s.residualBelowMinimum() {
			s.failHedge(errors.New(residualMinimumReason))
			return
		}
		s.Phase = pendingB
		s.bProcessed = false
		s.deadline = time.Now().Add(HedgeAfter)
		id := s.orderID
		s.timer = time.AfterFunc(time.Until(s.deadline), func() {
			send(event{kind: "deadline", id: id})
		})
		s.startB(ctx, io, cfg, send)
	case "b":
		if s.Phase != pendingB || s.bProcessed {
			return
		}
		s.bProcessed = true
		if errors.Is(result.err, ErrExecutionUnknown) {
			s.failUnknown(result.err)
			return
		}
		if result.err != nil {
			s.log("[B UNCONFIRMED] %s", result.err)
			if !time.Now().Before(s.deadline) {
				s.startHedge(ctx, io, cfg, send)
			}
			return
		}
		if result.sweep.Shares.GreaterThan(s.Ledger.Exposure.Shares) {
			s.failHedge(errors.New("B fill exceeds outstanding exposure"))
			return
		}
		s.Ledger.confirmB(result.sweep)
		if result.sweep.Shares.IsZero() {
			s.log("[B UNFILLED] FOK cancelled; waiting for hedge deadline")
		} else {
			s.log("[B FILL] shares=%s unpaired=%s", result.sweep.Shares, s.Ledger.Exposure.Shares)
		}
		if s.Ledger.Exposure.Shares.IsZero() {
			s.clearDeadline()
			s.Phase = idle
			s.Reason = "paired position awaiting settlement"
			if cfg.AutoScan && s.mergeScanPosition() {
				s.Reason = "complete set merged"
			}
		} else if s.residualBelowMinimum() {
			s.failHedge(errors.New(residualMinimumReason))
		} else if !time.Now().Before(s.deadline) {
			s.startHedge(ctx, io, cfg, send)
		}
	case "deadline":
		if s.Phase == pendingB {
			if s.cancelB != nil {
				s.cancelB()
			}
			if s.bProcessed {
				s.startHedge(ctx, io, cfg, send)
			} else {
				s.Reason = "confirming B cancellation before hedge"
			}
		}
	case "hedge":
		if s.Phase != hedging {
			return
		}
		if result.err != nil {
			if errors.Is(result.err, ErrExecutionUnknown) {
				s.failUnknown(result.err)
			} else {
				s.failHedge(result.err)
			}
			return
		}
		if result.sweep.Shares.GreaterThan(s.Ledger.Exposure.Shares) || result.sweep.Shares.IsNegative() {
			s.failHedge(errors.New("hedge fill exceeds outstanding exposure"))
			return
		}
		pnl := s.Ledger.hedge(result.sweep)
		if result.sweep.Shares.IsPositive() {
			s.log("[HEDGE_LOSS] realized=%s remaining=%s", pnl.StringFixed(5), s.Ledger.Exposure.Shares)
		}
		if s.Ledger.Exposure.Shares.IsPositive() {
			reason := "hedge incomplete; trading paused"
			if s.residualBelowMinimum() {
				reason = residualMinimumReason
			}
			s.failHedge(errors.New(reason))
			return
		}
		if cfg.AutoScan {
			s.mergeScanPosition()
		}
		s.Phase, s.CooldownUntil = cooldown, time.Now().Add(hedgeCooldown)
		s.Reason = "cooldown after hedge"
		s.log("[COOLDOWN] trading suspended for 30s after hedge")
	}
}

func (s *runState) residualBelowMinimum() bool {
	return s.Ledger.Exposure.Shares.IsPositive() && len(s.Snapshot.Legs) == 2 &&
		s.Ledger.Exposure.Shares.LessThan(s.Snapshot.Legs[0].Minimum)
}

func (s *runState) failHedge(err error) {
	s.clearDeadline()
	s.Phase, s.Paused = failed, true
	s.Reason = err.Error()
	s.log("[HEDGE_FAILED] unpaired=%s reason=%s", s.Ledger.Exposure.Shares, err)
}

func (s *runState) failUnknown(err error) {
	s.clearDeadline()
	s.Phase, s.Paused = unknown, true
	s.Reason = ErrExecutionUnknown.Error()
	s.log("[EXECUTION_UNKNOWN] confirmed_unpaired=%s reason=%s", s.Ledger.Exposure.Shares, err)
}

func (s *runState) clearDeadline() {
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	if s.cancelB != nil {
		s.cancelB()
		s.cancelB = nil
	}
}

func (s *runState) startB(ctx context.Context, io MarketIO, cfg Config, send func(event)) {
	call, cancel := context.WithDeadline(ctx, s.deadline)
	s.cancelB = cancel
	id, target, pending := s.orderID, s.Ledger.Exposure.Shares, s.pending
	go func() {
		defer cancel()
		sweep, err := executeB(call, io, cfg, id, target, pending)
		send(event{kind: "b", id: id, sweep: sweep, err: err})
	}()
}

func executeB(ctx context.Context, io MarketIO, cfg Config, id uint64, target decimal.Decimal, pending pendingTrade) (Sweep, error) {
	snapshot, err := readPair(ctx, io, pending.slug)
	if err != nil {
		return Sweep{}, err
	}
	if _, err := Sync(snapshot); err != nil {
		return Sweep{}, err
	}
	for i, leg := range snapshot.Legs {
		if leg.Token != pending.tokens[i] {
			return Sweep{}, errors.New("market token changed")
		}
		if err := ValidateLeg(snapshot, leg, time.Now(), cfg.MaxAge); err != nil {
			return Sweep{}, err
		}
	}
	leg := snapshot.Legs[1]
	if !sameTradingParameters(leg, pending.bLeg) {
		return Sweep{}, errors.New("B market parameters changed after quote")
	}
	request := fillRequest(id, "b", snapshot, leg, "buy", target, pending.bLimit)
	expected, err := bookSweep(leg, "buy", target, pending.bLimit, "taker")
	if err != nil {
		return Sweep{}, err
	}
	if expected.Notional.LessThan(one) {
		return Sweep{}, errors.New("available B execution below $1")
	}
	if pending.slug != "" && !expected.Shares.Equal(target) {
		return Sweep{}, ErrDepth
	}
	return execute(ctx, io, request, leg)
}

func (s *runState) startHedge(ctx context.Context, io MarketIO, cfg Config, send func(event)) {
	s.clearDeadline()
	if s.residualBelowMinimum() {
		s.failHedge(errors.New(residualMinimumReason))
		return
	}
	s.Phase = hedging
	s.hedgeAttempt++
	id, exposure := s.orderID, s.Ledger.Exposure
	attempt, slug := s.hedgeAttempt, s.pending.slug
	go func() {
		call, cancel := context.WithTimeout(ctx, cfg.HedgeTimeout)
		defer cancel()
		sweep, err := executeHedge(call, io, cfg, id, attempt, exposure, slug)
		send(event{kind: "hedge", id: id, sweep: sweep, err: err})
	}()
}

func executeHedge(ctx context.Context, io MarketIO, cfg Config, id, attempt uint64, exposure Position, slug string) (Sweep, error) {
	snapshot, err := readPair(ctx, io, slug)
	if err != nil {
		return Sweep{}, err
	}
	if len(snapshot.Legs) != 2 || snapshot.Legs[0].Token != exposure.Tokens[0] {
		return Sweep{}, errors.New("missing current hedge book")
	}
	leg := snapshot.Legs[0]
	if err := ValidateLeg(snapshot, leg, time.Now(), cfg.MaxAge); err != nil {
		return Sweep{}, err
	}
	sweep, err := bookSweep(leg, "sell", exposure.Shares, decimal.Zero, "taker")
	if err != nil {
		return Sweep{}, err
	}
	if !sweep.Shares.Equal(exposure.Shares) {
		return Sweep{}, ErrDepth
	}
	request := fillRequest(id, fmt.Sprintf("hedge-%d", attempt), snapshot, leg, "sell", exposure.Shares, sweep.Limit())
	return execute(ctx, io, request, leg)
}
