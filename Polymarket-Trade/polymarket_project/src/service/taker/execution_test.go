package taker

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"Polymarket/src/pkg/papermcp"
)

func fillReceipt(t *testing.T, req papermcp.FillRequest, book papermcp.Leg) papermcp.FillResult {
	t.Helper()
	sweep, err := bookSweep(book, req.Side, req.Shares, req.Limit, req.Intent)
	if err != nil {
		t.Fatal(err)
	}
	status := "filled"
	if !sweep.Shares.Equal(req.Shares) {
		status, sweep = "unfilled", Sweep{}
	}
	return papermcp.FillResult{RequestID: req.RequestID, Generation: req.Generation,
		SnapshotID: req.SnapshotID, Token: req.Token, Side: req.Side,
		ExecutionSnapshotID: "execution", ExecutionBook: &book, Status: status, Fills: sweep.Fills}
}

func TestFOKUsesExecutionDepthAndOriginalLimit(t *testing.T) {
	s := testSnapshot(time.Now())
	req := fillRequest(1, "a", s, s.Legs[0], "buy", d("5"), d("0.48"))
	current := s.Legs[0]
	current.Asks = []papermcp.Level{level("0.47", "3"), level("0.48", "2")}
	r := fillReceipt(t, req, current)
	sweep, err := checkFill(req, s.Legs[0], r)
	if err != nil {
		t.Fatal(err)
	}
	requireAmount(t, sweep.Notional, "2.37")
	current.Asks = []papermcp.Level{level("0.48", "4"), level("0.49", "100")}
	r = fillReceipt(t, req, current)
	sweep, err = checkFill(req, s.Legs[0], r)
	if err != nil || !sweep.Shares.IsZero() {
		t.Fatalf("insufficient FOK depth must cancel: %+v %v", sweep, err)
	}
	r.Status = "partial"
	r.Fills = []papermcp.Fill{{Price: d("0.48"), Shares: d("4"), Fee: d("0.04992")}}
	if _, err := checkFill(req, s.Legs[0], r); err == nil {
		t.Fatal("partial execution accepted for FOK")
	}
	// A receipt cannot replace disappeared liquidity with the old quoted fill.
	r = fillReceipt(t, req, s.Legs[0])
	r.ExecutionBook = &current
	if _, err := checkFill(req, s.Legs[0], r); err == nil {
		t.Fatal("old quote was accepted as current execution")
	}
}

func TestPositiveVWAPQuoteCannotTradeWhenLimitCostMayExceedPayoutOrCash(t *testing.T) {
	now := time.Now()
	snap := testSnapshot(now)
	snap.Legs[0].Asks = []papermcp.Level{level("0.30", "4"), level("0.52", "5")}
	snap.Legs[1].Asks = []papermcp.Level{level("0.49", "5")}
	cfg := Config{Shares: d("5"), PayoutFloor: one, MaxAge: time.Second, Reviewed: true, ObserveOnly: true}
	for _, tc := range []struct{ cash, reason string }{
		{"1000", "order limits may erase quoted profit"},
		{"4.9", "order limits may exceed virtual balance"},
	} {
		s := runState{View: View{Phase: idle, Ledger: Ledger{Cash: d(tc.cash)}}}
		s.onSnapshot(context.Background(), nil, cfg, event{snapshot: snap, finished: now}, nil)
		if s.Quote == nil || !s.Quote.NetFloor.IsPositive() || s.Profitable != 0 || s.Reason != tc.reason {
			t.Fatalf("profitable-looking quote at cash %s must be blocked: %+v", tc.cash, s.View)
		}
	}
}

func TestUnfilledAReportsCancellationAndKeepsCash(t *testing.T) {
	s := runState{View: View{Phase: pendingA, Ledger: Ledger{Cash: d("1000")}}}
	s.onExecution(context.Background(), nil, Config{}, event{kind: "a"}, nil)
	if s.Phase != idle || s.Reason != "a FOK unfilled; waiting for new quote" ||
		len(s.Logs) != 1 || !strings.Contains(s.Logs[0], "[A UNFILLED]") {
		t.Fatalf("unfilled A did not report cancellation: %+v", s.View)
	}
	requireAmount(t, s.Ledger.Cash, "1000")
	requireAmount(t, s.Ledger.Exposure.Shares, "0")
}

func TestExecutionProofRejectsMissingStaleOrChangedMetadata(t *testing.T) {
	s := testSnapshot(time.Now())
	req := fillRequest(1, "a", s, s.Legs[0], "buy", d("5"), d("0.48"))
	for _, change := range []func(*papermcp.FillResult){
		func(r *papermcp.FillResult) { r.ExecutionBook = nil },
		func(r *papermcp.FillResult) { r.ExecutionSnapshotID = "" },
		func(r *papermcp.FillResult) { age := int64(2001); r.ExecutionBook.VerifiedAgeMS = &age },
		func(r *papermcp.FillResult) { r.ExecutionBook.RulesFingerprint = "changed" },
		func(r *papermcp.FillResult) { r.ExecutionBook.Tick = d("0.001") },
	} {
		r := fillReceipt(t, req, s.Legs[0])
		change(&r)
		if _, err := checkFill(req, s.Legs[0], r); err == nil {
			t.Fatalf("invalid execution proof accepted: %+v", r)
		}
	}
}

type resolvingIO struct {
	snapshot papermcp.Snapshot
	fill     func(context.Context, papermcp.FillRequest) (papermcp.FillResult, error)
	resolve  func(context.Context, papermcp.FillRequest) (papermcp.ResolveResult, error)
}

func (p *resolvingIO) Status() papermcp.Status                             { return papermcp.Status{Ready: true, Session: 1} }
func (p *resolvingIO) Reconnect()                                          {}
func (p *resolvingIO) Snapshot(context.Context) (papermcp.Snapshot, error) { return p.snapshot, nil }
func (p *resolvingIO) Fill(ctx context.Context, r papermcp.FillRequest) (papermcp.FillResult, error) {
	return p.fill(ctx, r)
}
func (p *resolvingIO) ResolveFill(ctx context.Context, r papermcp.FillRequest) (papermcp.ResolveResult, error) {
	return p.resolve(ctx, r)
}

func TestTimedOutFillIsResolvedBeforeAccounting(t *testing.T) {
	s := testSnapshot(time.Now())
	req := fillRequest(1, "a", s, s.Legs[0], "buy", d("5"), d("0.48"))
	receipt := fillReceipt(t, req, s.Legs[0])
	for _, status := range []string{"completed", "cancelled", "unknown"} {
		t.Run(status, func(t *testing.T) {
			io := &resolvingIO{fill: func(context.Context, papermcp.FillRequest) (papermcp.FillResult, error) {
				return papermcp.FillResult{}, context.DeadlineExceeded
			},
				resolve: func(ctx context.Context, r papermcp.FillRequest) (papermcp.ResolveResult, error) {
					if ctx.Err() != nil {
						t.Fatal("resolution inherited expired RPC context")
					}
					if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 200*time.Millisecond {
						t.Fatal("unbounded resolution")
					}
					if r.RequestID != req.RequestID {
						t.Fatal("resolved a different request")
					}
					if status == "completed" {
						return papermcp.ResolveResult{Status: status, Receipt: &receipt}, nil
					}
					return papermcp.ResolveResult{Status: status}, nil
				}}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			sweep, err := execute(ctx, io, req, s.Legs[0])
			if status == "unknown" {
				if !errors.Is(err, ErrExecutionUnknown) {
					t.Fatal(err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if status == "completed" {
				requireAmount(t, sweep.Shares, "5")
			} else {
				requireAmount(t, sweep.Shares, "0")
			}
		})
	}
}

func TestDeadlineWaitsForCancellationAndBooksLateCommittedB(t *testing.T) {
	now := time.Now()
	s := runState{View: View{Phase: pendingB, Ledger: Ledger{Cash: d("1000")}}, deadline: now.Add(-time.Millisecond)}
	a, _ := bookSweep(testSnapshot(now).Legs[0], "buy", d("5"), d("0.48"), "taker")
	s.Ledger.confirmA([2]string{"a", "b"}, a)
	cancelled := false
	s.cancelB = func() { cancelled = true }
	s.onExecution(context.Background(), nil, Config{}, event{kind: "deadline"}, nil)
	if !cancelled || s.Phase != pendingB {
		t.Fatalf("hedged before cancellation confirmation: %+v", s.View)
	}
	s.onExecution(context.Background(), nil, Config{}, event{kind: "b", finished: now, sweep: a}, nil)
	requireAmount(t, s.Ledger.Paired.Shares, "5")
	requireAmount(t, s.Ledger.Exposure.Shares, "0")
	requireAmount(t, s.Ledger.Cash, "995.07520")
	if s.Phase != idle {
		t.Fatal(s.Phase)
	}
}

func TestUnknownFillPausesWithoutFabricatingZeroFill(t *testing.T) {
	for _, kind := range []string{"a", "b", "hedge"} {
		phase := map[string]string{"a": pendingA, "b": pendingB, "hedge": hedging}[kind]
		s := runState{View: View{Phase: phase, Ledger: Ledger{Cash: d("1000"), Exposure: Position{Shares: d("5"), Cost: d("2.46240")}}}}
		s.onExecution(context.Background(), nil, Config{}, event{kind: kind, err: ErrExecutionUnknown}, nil)
		if s.Phase != unknown || !s.Paused || !strings.Contains(s.Logs[0], "[EXECUTION_UNKNOWN]") {
			t.Fatalf("%s: %+v", kind, s.View)
		}
		s.onSnapshot(context.Background(), nil, Config{}, event{}, nil)
		if s.Reason != ErrExecutionUnknown.Error() {
			t.Fatalf("lost pending execution warning on unavailable snapshot: %s", s.Reason)
		}
		requireAmount(t, s.Ledger.Exposure.Shares, "5")
		requireAmount(t, s.Ledger.Cash, "1000")
	}
}

func TestPartialLegacyHedgeBooksSoldQuantityAndPausesResidual(t *testing.T) {
	snap := testSnapshot(time.Now())
	a, _ := bookSweep(snap.Legs[0], "buy", d("10"), d("0.48"), "taker")
	h, _ := bookSweep(snap.Legs[0], "sell", d("6"), d("0.45"), "taker")
	s := runState{View: View{Phase: hedging, Snapshot: snap, Ledger: Ledger{Cash: d("1000")}}}
	s.Ledger.confirmA([2]string{"a", "b"}, a)
	s.onExecution(context.Background(), nil, Config{}, event{kind: "hedge", sweep: h}, nil)
	requireAmount(t, s.Ledger.Cash, "997.70095")
	requireAmount(t, s.Ledger.Exposure.Shares, "4")
	requireAmount(t, s.Ledger.Exposure.Cost, "1.96992")
	requireAmount(t, s.Ledger.Realized, "-0.32913")
	if !s.Paused || s.Reason != residualMinimumReason {
		t.Fatalf("residual did not pause: %+v", s.View)
	}
}

func TestHedgeCooldownBlocksRepeatedEntryAndRetryUsesNewID(t *testing.T) {
	snap := testSnapshot(time.Now())
	a, _ := bookSweep(snap.Legs[0], "buy", d("5"), d("0.48"), "taker")
	h, _ := bookSweep(snap.Legs[0], "sell", d("5"), d("0.45"), "taker")
	s := runState{View: View{Phase: hedging, Snapshot: snap, Ledger: Ledger{Cash: d("1000")}}}
	s.Ledger.confirmA([2]string{"a", "b"}, a)
	s.onExecution(context.Background(), nil, Config{}, event{kind: "hedge", sweep: h}, nil)
	if s.Phase != cooldown || time.Until(s.CooldownUntil) < 29*time.Second {
		t.Fatalf("missing cooldown: %+v", s.View)
	}
	cfg := Config{Shares: d("5"), PayoutFloor: one, MaxAge: time.Second, Reviewed: true}
	s.onSnapshot(context.Background(), nil, cfg, event{snapshot: snap, finished: time.Now()}, nil)
	if s.Phase != cooldown || s.Profitable != 0 || s.Reason != "cooldown after hedge" {
		t.Fatalf("cooldown opened an entry: %+v", s.View)
	}
	requests := make(chan papermcp.FillRequest, 2)
	io := &resolvingIO{snapshot: snap, fill: func(_ context.Context, r papermcp.FillRequest) (papermcp.FillResult, error) {
		requests <- r
		return fillReceipt(t, r, snap.Legs[0]), nil
	}}
	position := Position{Tokens: [2]string{"a", "b"}, Shares: d("5"), Cost: a.Cost()}
	for _, attempt := range []uint64{1, 2} {
		if _, err := executeHedge(context.Background(), io, cfg, 1, attempt, position, ""); err != nil {
			t.Fatal(err)
		}
	}
	if first, second := <-requests, <-requests; first.RequestID == second.RequestID {
		t.Fatal("hedge retry reused idempotency key")
	}
}
