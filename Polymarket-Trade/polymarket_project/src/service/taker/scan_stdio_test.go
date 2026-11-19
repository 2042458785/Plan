package taker_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"Polymarket/src/pkg/papermcp"
	"Polymarket/src/service/taker"

	"github.com/shopspring/decimal"
)

// Exercise the real MCP adapter and runner together. The fixture produces a
// tradeable market and other markets, so a merge requires live-style selection,
// two validated FOK receipts, and release of the paired virtual collateral.
func TestScanMergesThroughStdio(t *testing.T) {
	adapter := os.Getenv("PAPER_ADAPTER_PATH")
	if adapter == "" {
		t.Skip("set PAPER_ADAPTER_PATH to the project's Python adapter")
	}
	if !filepath.IsAbs(adapter) {
		t.Fatal("PAPER_ADAPTER_PATH must be absolute")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	p := papermcp.New(adapter, "--scan", "--scan-shares", "5", "--fixture")
	balance := decimal.NewFromInt(1000)
	views := make(chan taker.View, 1)
	controls := make(chan taker.Command, 1)
	providerDone, runnerDone := make(chan struct{}), make(chan struct{})
	go func() { defer close(providerDone); p.Run(ctx) }()
	go func() {
		defer close(runnerDone)
		taker.Run(ctx, p, taker.Config{
			AutoScan: true, Reviewed: true, Balance: balance,
			PayoutFloor: decimal.NewFromInt(1), Shares: decimal.NewFromInt(5),
			MaxAge: 2 * time.Second, HedgeTimeout: 300 * time.Millisecond,
		}, controls, views)
	}()
	defer func() { cancel(); <-runnerDone; <-providerDone }()
	var view taker.View
	var mergedAt int
	var reconnectFrom uint64
	for {
		select {
		case <-ctx.Done():
			t.Fatalf("no merge through scan mode: status=%+v phase=%s reason=%q scanned=%d logs=%v",
				p.Status(), view.Phase, view.Reason, view.ScanMarkets, view.Logs)
		case view = <-views:
			logs := strings.Join(view.Logs, "\n")
			if !strings.Contains(logs, "[MERGED]") {
				continue
			}
			if reconnectFrom != 0 && (view.Snapshot.Session <= reconnectFrom || view.ScanMarkets == 0) {
				continue
			}
			if view.ScanMarkets != 2 || !strings.Contains(logs, "[A FILL]") || !strings.Contains(logs, "[B FILL]") ||
				!strings.Contains(logs, "[MERGED] market=fixture-complete-set") {
				t.Fatalf("merge without a multi-market scan and two FOK fills: %d %s", view.ScanMarkets, logs)
			}
			l := view.Ledger
			if !l.Realized.Equal(decimal.RequireFromString("0.07520")) || !l.Cash.Equal(balance.Add(l.Realized)) ||
				!l.Paired.Shares.IsZero() || !l.Exposure.Shares.IsZero() {
				t.Fatalf("merged collateral not booked correctly: %+v", l)
			}
			if mergedAt == 0 {
				mergedAt = view.Checked
			}
			if view.Checked >= mergedAt+5 {
				if strings.Count(logs, "[MERGED]") != 1 || view.ScanProfitable != 0 {
					t.Fatalf("consumed depth reopened a position: %+v", view)
				}
				if reconnectFrom == 0 {
					reconnectFrom = view.Snapshot.Session
					mergedAt = view.Checked
					controls <- taker.Reconnect
					continue
				}
				return
			}
		}
	}
}
