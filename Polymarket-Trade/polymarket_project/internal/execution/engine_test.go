package execution

import (
	"context"
	"os"
	"testing"
	"time"

	"Polymarket/internal/storage"
	"Polymarket/internal/strategy"

	"github.com/shopspring/decimal"
)

func TestDemoArbExecutesAndRealizesProfit(t *testing.T) {
	dir := t.TempDir()
	store := storage.NewStore(dir)
	cfg := EngineConfig{
		Mode: ModeDemoArb,
		Strategy: strategy.Config{
			EnableNegRiskYes: true, EnableNegRiskNo: true,
			EnableNegRiskConvert: true, EnableThreshold: true,
			MaxTradeUSD: decimal.NewFromInt(20),
			MinEdgeBps:  decimal.NewFromInt(10),
		},
		Risk: RiskConfig{
			InitialCapital:   decimal.NewFromInt(50),
			MaxTradeUSD:      decimal.NewFromInt(20),
			MinEdgeBps:       decimal.NewFromInt(10),
			MaxDailyLoss:     decimal.NewFromInt(5),
			MaxOpenPositions: 5,
			Cooldown:         time.Second,
		},
	}

	eng := NewEngine(cfg, store)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	go eng.Run(ctx)

	for {
		select {
		case <-ctx.Done():
			t.Fatalf("timed out waiting for demo arb execution")
		case snap := <-eng.Views():
			if snap.Portfolio.MergedCount >= 1 {
				if !snap.Portfolio.RealizedPnL.IsPositive() {
					t.Fatalf("expected positive realized PnL after NegRisk merge, got %s", snap.Portfolio.RealizedPnL)
				}
				if !snap.Portfolio.Cash.GreaterThan(decimal.NewFromInt(50)) {
					t.Fatalf("expected cash > $50 after merge, got %s", snap.Portfolio.Cash)
				}
				return
			}
		}
	}
}

func TestDemoLeggingUnwindsAndTripsCircuitBreaker(t *testing.T) {
	dir := t.TempDir()
	store := storage.NewStore(dir)
	cfg := EngineConfig{
		Mode: ModeDemoLegging,
		Strategy: strategy.Config{
			EnableNegRiskYes: true,
			MaxTradeUSD:      decimal.NewFromInt(20),
			MinEdgeBps:       decimal.NewFromInt(10),
		},
		Risk: RiskConfig{
			InitialCapital:   decimal.NewFromInt(50),
			MaxTradeUSD:      decimal.NewFromInt(20),
			MinEdgeBps:       decimal.NewFromInt(10),
			MaxDailyLoss:     decimal.New(1, -1), // $0.10 stop loss -> must trip immediately on unwind loss!
			MaxOpenPositions: 5,
			Cooldown:         2 * time.Second,
		},
	}

	eng := NewEngine(cfg, store)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	go eng.Run(ctx)

	for {
		select {
		case <-ctx.Done():
			t.Fatalf("timed out waiting for demo legging unwind")
		case snap := <-eng.Views():
			if snap.Portfolio.UnwoundCount >= 1 {
				if !snap.Portfolio.RealizedPnL.IsNegative() {
					t.Fatalf("expected negative realized PnL from bid/ask unwind slippage, got %s", snap.Portfolio.RealizedPnL)
				}
				if !snap.Portfolio.CircuitTripped {
					t.Fatalf("expected daily loss circuit breaker to trip, realized=%s", snap.Portfolio.RealizedPnL)
				}
				return
			}
		}
	}
}

func TestLiveSmoke(t *testing.T) {
	if os.Getenv("POLYMARKET_LIVE_TEST") != "1" {
		t.Skip("set POLYMARKET_LIVE_TEST=1 to run live Polymarket smoke probe")
	}
	store := storage.NewStore(t.TempDir())
	cfg := EngineConfig{
		Mode: ModeScanObserve,
		Strategy: strategy.Config{
			EnableNegRiskYes: true, EnableNegRiskNo: true,
			EnableNegRiskConvert: true, EnableThreshold: true,
			EnableMakerTaker: true, EnableExternalData: true,
			MaxTradeUSD: decimal.NewFromInt(25),
			MinEdgeBps:  decimal.NewFromInt(10),
		},
		Risk: RiskConfig{
			InitialCapital:   decimal.NewFromInt(50),
			MaxTradeUSD:      decimal.NewFromInt(25),
			MinEdgeBps:       decimal.NewFromInt(10),
			MaxDailyLoss:     decimal.NewFromInt(5),
			MaxOpenPositions: 5,
		},
		ObserveOnly: true,
	}
	eng := NewEngine(cfg, store)
	ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
	defer cancel()
	go eng.Run(ctx)

	var last EngineSnapshot
	for {
		select {
		case <-ctx.Done():
			t.Logf("LIVE PROBE SUMMARY: WS=%t RTT=%dms Events=%d CleanNR=%d AugNR=%d Threshold=%d Maker0%%=%d ExtData=%d Books=%d/%d Quoted=%d RawPos=%d Exec=%d News=%d Audits=%d CryptoQuotes=%d",
				last.WS.Connected, last.WS.RTTMS, last.Scan.EventsTotal, last.Scan.NegRiskClean,
				last.Scan.NegRiskAugmented, last.Scan.ThresholdPairs, last.Scan.MakerCandidates, last.Scan.DataSignals,
				last.Scan.BooksReady, last.Scan.BooksTotal, last.Scan.Evaluated, last.Scan.RawPositive, last.Scan.Executable,
				len(last.NewsItems), len(last.AuditFindings), len(last.CryptoQuotes))
			for i := 0; i < min(8, len(last.Scan.Opportunities)); i++ {
				o := last.Scan.Opportunities[i]
				t.Logf("  TOP #%d [%s] %s | legs=%d Q=%s cost=$%s gross=%sbps net=%sbps exec=%t status=%s",
					i+1, o.Kind, o.EventTitle, len(o.Legs), o.Shares.StringFixed(0), o.TotalCost.StringFixed(4),
					o.GrossEdgeBps.StringFixed(1), o.NetEdgeBps.StringFixed(1), o.Executable, o.RejectReason)
			}
			if last.Scan.BooksReady == 0 {
				t.Fatalf("expected live Polymarket books to load; logs=%+v", last.Logs)
			}
			return
		case snap := <-eng.Views():
			last = snap
		}
	}
}
