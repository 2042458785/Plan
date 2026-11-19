package taker

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"Polymarket/src/pkg/papermcp"
)

func scanPair(now time.Time, slug string) papermcp.Snapshot {
	s := testSnapshot(now)
	free := d("0")
	for i, outcome := range []string{"Yes", "No"} {
		leg := &s.Legs[i]
		leg.Slug, leg.ConditionID, leg.RulesFingerprint = slug, slug+"-condition", slug+"-rules"
		leg.VerificationBatch = "fixture-batch"
		leg.Token, leg.Outcome = slug+"-"+outcome, outcome
		leg.Rate = &free
		leg.Asks = []papermcp.Level{level("0.40", "20")}
		leg.Bids = []papermcp.Level{level("0.35", "20")}
	}
	return s
}

func TestScanRanksWorstCaseCostAndSkipsRepeatedDepth(t *testing.T) {
	now := time.Now()
	steady := scanPair(now, "steady")
	cheap := scanPair(now, "cheap")
	cheap.Legs[0].Asks = []papermcp.Level{level("0.20", "4"), level("0.55", "10")}
	cheap.Legs[1].Asks = []papermcp.Level{level("0.44", "10")}
	risky := scanPair(now, "risky")
	risky.Legs[0].Asks = []papermcp.Level{level("0.20", "4"), level("0.58", "10")}
	risky.Legs[1].Asks = []papermcp.Level{level("0.44", "10")}
	bad := scanPair(now, "bad")
	bad.Legs[1].ConditionID = "other-condition"
	batch := steady
	batch.Legs = []papermcp.Leg{risky.Legs[0], cheap.Legs[1], bad.Legs[0], steady.Legs[1],
		bad.Legs[1], steady.Legs[0], risky.Legs[1], cheap.Legs[0]}
	got := selectCompleteSet(batch, d("5"), d("100"), now, time.Second, nil, nil)
	if got.markets != 3 || got.eligible != 3 || got.profitable != 2 || got.best.legs[0].Slug != "steady" ||
		got.display.legs[0].Slug != "cheap" || got.best.legs[0].Outcome != "Yes" {
		t.Fatalf("unexpected selection: %+v", got)
	}
	attempted := map[string]string{steady.Legs[0].ConditionID: got.best.key}
	batch.ID = "another-market-changed"
	got = selectCompleteSet(batch, d("5"), d("100"), now, time.Second, attempted, nil)
	if got.profitable != 1 || got.best.legs[0].Slug != "cheap" {
		t.Fatalf("unchanged depth was eligible again: %+v", got)
	}
	batch.Legs[5].Asks = []papermcp.Level{level("0.40", "15")}
	got = selectCompleteSet(batch, d("5"), d("100"), now, time.Second, attempted, nil)
	if got.profitable != 2 || got.best.legs[0].Slug != "steady" {
		t.Fatalf("remaining changed depth did not become eligible: %+v", got)
	}
}

func TestScanRejectsAmbiguousIdentityAndUnknownFees(t *testing.T) {
	now := time.Now()
	for _, change := range []func([]papermcp.Leg){
		func(legs []papermcp.Leg) { legs[0].ConditionID = "" },
		func(legs []papermcp.Leg) { legs[0].Token = legs[1].Token },
		func(legs []papermcp.Leg) { legs[0].Outcome = "No" },
		func(legs []papermcp.Leg) { legs[0].Slug = "other-slug" },
		func(legs []papermcp.Leg) { legs[0].RulesFingerprint = "" },
		func(legs []papermcp.Leg) { legs[0].Rate = nil },
	} {
		s := scanPair(now, "fixture")
		change(s.Legs)
		got := selectCompleteSet(s, d("5"), d("100"), now, time.Second, nil, nil)
		if got.eligible != 0 || got.profitable != 0 || got.best.legs != nil {
			t.Fatalf("invalid complete set became eligible: %+v", got)
		}
	}
}

func TestScanRejectsMixedBatchesAndSpentDepthAfterAdapterRestart(t *testing.T) {
	now := time.Now()
	s := scanPair(now, "pinned")
	spent := map[string]uint64{s.Legs[0].ConditionID: s.Session}
	s.Legs[0].VerificationBatch = "different-batch"
	got := selectCompleteSet(s, d("5"), d("100"), now, time.Second, nil, spent)
	if got.eligible != 1 || got.profitable != 0 {
		t.Fatalf("mixed verification must allow quoting only: %+v", got)
	}
	s.Legs[0].VerificationBatch = s.Legs[1].VerificationBatch
	s.Session++
	got = selectCompleteSet(s, d("5"), d("100"), now, time.Second, nil, spent)
	if got.profitable != 0 || got.best.legs != nil {
		t.Fatalf("adapter restart could replay consumed depth: %+v", got)
	}
}

func TestScanShowsNegativeQuoteWithoutOpeningPosition(t *testing.T) {
	now := time.Now()
	batch := scanPair(now, "expensive")
	batch.Legs[1].Asks = []papermcp.Level{level("0.61", "20")}
	s := runState{View: View{Phase: idle, Ledger: Ledger{Cash: d("100")}}}
	cfg := Config{AutoScan: true, Reviewed: true, Shares: d("5"), MaxAge: time.Second}
	s.onSnapshot(context.Background(), nil, cfg, event{scan: true, snapshot: batch, finished: now}, nil)
	if s.Quote == nil || !s.Quote.NetFloor.IsNegative() || s.ScanEligible != 1 || s.ScanProfitable != 0 ||
		s.orderID != 0 || s.Reason != "no executable complete-set opportunity" {
		t.Fatalf("negative quote lost or treated as a signal: %+v", s.View)
	}
}

type scanTestFeed struct {
	mu          sync.Mutex
	orders      []papermcp.FillRequest
	exposed     bool
	scanExposed bool
	timeoutB    bool
	repriceB    bool
}

func (f *scanTestFeed) Status() papermcp.Status { return papermcp.Status{Ready: true, Session: 1} }
func (f *scanTestFeed) Reconnect()              {}

func (f *scanTestFeed) Snapshot(context.Context) (papermcp.Snapshot, error) {
	return papermcp.Snapshot{}, errors.New("auto scan must use market scope")
}

func (f *scanTestFeed) Scan(context.Context) (papermcp.Snapshot, error) {
	f.mu.Lock()
	f.scanExposed = f.scanExposed || f.exposed
	f.mu.Unlock()
	s := scanPair(time.Now(), "target")
	s.ID = "universe"
	fallback := scanPair(time.Now(), "expensive")
	fallback.Legs[1].Asks = []papermcp.Level{level("0.61", "20")}
	s.Legs = append(s.Legs, fallback.Legs...)
	return s, nil
}

func (f *scanTestFeed) SnapshotFor(_ context.Context, slug string) (papermcp.Snapshot, error) {
	if slug != "target" {
		return papermcp.Snapshot{}, errors.New("wrong pinned market")
	}
	s := scanPair(time.Now(), slug)
	s.ID = "pinned"
	if f.repriceB {
		s.Legs[1].Asks = []papermcp.Level{level("0.41", "20")}
	}
	// A and B are routed by outcome even if the adapter returns reversed rows.
	s.Legs[0], s.Legs[1] = s.Legs[1], s.Legs[0]
	return s, nil
}

func (f *scanTestFeed) Fill(ctx context.Context, request papermcp.FillRequest) (papermcp.FillResult, error) {
	if request.SnapshotID != "pinned" {
		return papermcp.FillResult{}, errors.New("trade was not checked against a full pair")
	}
	s := scanPair(time.Now(), "target")
	leg := s.Legs[0]
	if request.Token == s.Legs[1].Token {
		leg = s.Legs[1]
	}
	if request.Token != leg.Token {
		return papermcp.FillResult{}, errors.New("unexpected fill token")
	}
	f.mu.Lock()
	f.orders = append(f.orders, request)
	if request.Side == "buy" && leg.Outcome == "Yes" {
		f.exposed = true
	} else if request.Side == "sell" || !f.timeoutB {
		f.exposed = false
	}
	f.mu.Unlock()
	if f.timeoutB && leg.Outcome == "No" {
		<-ctx.Done()
		return papermcp.FillResult{}, ctx.Err()
	}
	sweep, err := bookSweep(leg, request.Side, request.Shares, request.Limit, request.Intent)
	if err != nil {
		return papermcp.FillResult{}, err
	}
	return papermcp.FillResult{RequestID: request.RequestID, Generation: request.Generation,
		SnapshotID: request.SnapshotID, Token: request.Token, Side: request.Side, Status: "filled",
		ExecutionSnapshotID: "current", ExecutionBook: &leg, Fills: sweep.Fills}, nil
}

func (f *scanTestFeed) ResolveFill(context.Context, papermcp.FillRequest) (papermcp.ResolveResult, error) {
	return papermcp.ResolveResult{Status: "cancelled"}, nil
}

func TestScanRechecksBothLegsBeforeFirstFill(t *testing.T) {
	f := &scanTestFeed{repriceB: true}
	s := scanPair(time.Now(), "target")
	request := fillRequest(1, "a", s, s.Legs[0], "buy", d("5"), d("0.40"))
	cfg := Config{MaxAge: time.Second}
	_, err := executeScanA(context.Background(), f, cfg, request, s.Legs, d("0.40"), d("100"))
	if err == nil || err.Error() != "complete-set price moved beyond quote" || len(f.orders) != 0 {
		t.Fatalf("A sent after B moved: %v, orders: %+v", err, f.orders)
	}
}

func TestScanRunnerMergesBothFillsOrHedgesTimedOutB(t *testing.T) {
	for _, tc := range []struct {
		name, log, cash, pnl string
		timeoutB             bool
		orders               int
	}{
		{"merge and resume", "[MERGED]", "101", "1", false, 2},
		{"timeout and hedge", "[COOLDOWN]", "99.75", "-0.25", true, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &scanTestFeed{timeoutB: tc.timeoutB}
			cfg := Config{AutoScan: true, Reviewed: true, Balance: d("100"), Shares: d("5"), MaxAge: time.Second,
				HedgeTimeout: time.Second}
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			defer cancel()
			views := make(chan View, 1)
			done := make(chan struct{})
			go func() {
				defer close(done)
				Run(ctx, f, cfg, nil, views)
			}()
			defer func() { cancel(); <-done }()
			for {
				select {
				case <-ctx.Done():
					t.Fatalf("did not reach %s", tc.log)
				case v := <-views:
					if !strings.Contains(strings.Join(v.Logs, "\n"), tc.log) || v.Checked < 4 {
						continue
					}
					requireAmount(t, v.Ledger.Cash, tc.cash)
					requireAmount(t, v.Ledger.Realized, tc.pnl)
					requireAmount(t, v.Ledger.Exposure.Shares, "0")
					requireAmount(t, v.Ledger.Paired.Shares, "0")
					f.mu.Lock()
					orderCount, scannedExposed := len(f.orders), f.scanExposed
					f.mu.Unlock()
					if orderCount != tc.orders || scannedExposed {
						t.Fatalf("orders=%d, scanned during exposure=%t, logs=%v", orderCount, scannedExposed, v.Logs)
					}
					return
				}
			}
		})
	}
}
