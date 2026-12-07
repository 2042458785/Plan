package engine

import (
	"fmt"
	"testing"

	"github.com/ddy/cex-backend/internal/domain"
)

func testInstrument() domain.Instrument {
	return domain.Instrument{
		InstID:    "BTC-USDT",
		InstType:  domain.InstSpot,
		BaseCcy:   "BTC",
		QuoteCcy:  "USDT",
		TickSize:  0.1,
		LotSize:   0.001,
		MinSize:   0.001,
		MakerFee:  0.0008,
		TakerFee:  0.0010,
		InitPrice: 97000,
	}
}

func TestOrderBookPriceTimePriorityAndTypes(t *testing.T) {
	ob := NewOrderBook(testInstrument())

	// 1. Add two asks at same price -> FIFO order
	r1 := ob.Submit(&domain.Order{OrderID: "A1", UserID: "u1", Side: domain.SideSell, OrderType: domain.OrderLimit, Price: 97010, Size: 1.0})
	r2 := ob.Submit(&domain.Order{OrderID: "A2", UserID: "u2", Side: domain.SideSell, OrderType: domain.OrderLimit, Price: 97010, Size: 2.0})
	if r1.Order.State != domain.OrderLive || r2.Order.State != domain.OrderLive {
		t.Fatalf("expected live asks, got %s, %s", r1.Order.State, r2.Order.State)
	}

	// 2. Post-Only crossing ask must be rejected
	po := ob.Submit(&domain.Order{OrderID: "PO1", UserID: "u3", Side: domain.SideBuy, OrderType: domain.OrderPostOnly, Price: 97010, Size: 0.5})
	if !po.Rejected {
		t.Fatalf("expected post_only rejection")
	}

	// 3. FOK larger than book depth must be rejected
	fok := ob.Submit(&domain.Order{OrderID: "FOK1", UserID: "u3", Side: domain.SideBuy, OrderType: domain.OrderFOK, Price: 97010, Size: 5.0})
	if !fok.Rejected {
		t.Fatalf("expected FOK rejection for insufficient liquidity")
	}

	// 4. Incoming buy of 1.5 fills A1 completely first (FIFO) and 0.5 of A2
	buy := ob.Submit(&domain.Order{OrderID: "B1", UserID: "u3", Side: domain.SideBuy, OrderType: domain.OrderLimit, Price: 97010, Size: 1.5})
	if len(buy.Trades) != 2 {
		t.Fatalf("expected 2 fills, got %d", len(buy.Trades))
	}
	if buy.Trades[0].MakerOrderID != "A1" || buy.Trades[0].Size != 1.0 {
		t.Fatalf("FIFO violated: first fill was %+v", buy.Trades[0])
	}
	if buy.Trades[1].MakerOrderID != "A2" || buy.Trades[1].Size != 0.5 {
		t.Fatalf("second fill mismatch: %+v", buy.Trades[1])
	}
	if buy.Order.State != domain.OrderFilled {
		t.Fatalf("expected buy filled, got %s", buy.Order.State)
	}

	// 5. Self-Trade Prevention (STP): u2 buys at 97010 -> cancels own resting A2
	stp := ob.Submit(&domain.Order{OrderID: "B2", UserID: "u2", Side: domain.SideBuy, OrderType: domain.OrderLimit, Price: 97010, Size: 1.0})
	if len(stp.Trades) != 0 {
		t.Fatalf("STP failed: self-trade occurred")
	}
	if len(stp.AffectedOrds) != 1 || stp.AffectedOrds[0].OrderID != "A2" || stp.AffectedOrds[0].State != domain.OrderCanceled {
		t.Fatalf("expected resting self-order A2 to be canceled by STP")
	}
}

func TestIcebergAndTriggerAndTrailingStop(t *testing.T) {
	ob := NewOrderBook(testInstrument())

	// Iceberg order: total 5.0, visible 1.0
	ice := ob.Submit(&domain.Order{OrderID: "ICE1", UserID: "u1", Side: domain.SideSell, OrderType: domain.OrderIceberg, Price: 97100, Size: 5.0, VisibleSize: 1.0})
	snap := ob.Snapshot(5, 0.1)
	if len(snap.Asks) != 1 || snap.Asks[0].Size != 1.0 {
		t.Fatalf("expected visible iceberg size 1.0, got %+v", snap.Asks)
	}

	// Hit first visible slice -> should auto-refill 1.0
	ob.Submit(&domain.Order{OrderID: "HIT1", UserID: "u2", Side: domain.SideBuy, OrderType: domain.OrderMarket, Size: 1.0})
	snap = ob.Snapshot(5, 0.1)
	if len(snap.Asks) != 1 || snap.Asks[0].Size != 1.0 || ice.Order.HiddenRemain != 3.0 {
		t.Fatalf("expected iceberg refill to 1.0 with 3.0 hidden, got asks=%+v hidden=%.2f", snap.Asks, ice.Order.HiddenRemain)
	}

	// Conditional trigger order
	ob.Submit(&domain.Order{OrderID: "TRG1", UserID: "u3", Side: domain.SideSell, OrderType: domain.OrderTrigger, TriggerPrice: 96000, TriggerDir: "lte", Size: 0.5})
	if fired := ob.CheckTriggers(96500); len(fired) != 0 {
		t.Fatalf("trigger should not fire above trigger price")
	}
	if fired := ob.CheckTriggers(95900); len(fired) != 1 || fired[0].OrderID != "TRG1" {
		t.Fatalf("trigger should fire at 95900")
	}

	// Trailing stop sell: 2% callback from high water mark
	ob.SetLastPrice(97000)
	ob.Submit(&domain.Order{OrderID: "TS1", UserID: "u4", Side: domain.SideSell, OrderType: domain.OrderTrailingStop, CallbackRatio: 0.02, Size: 1.0})
	ob.CheckTriggers(100000) // moves anchor to 100000
	if fired := ob.CheckTriggers(98500); len(fired) != 0 {
		t.Fatalf("trailing stop should not fire at 1.5%% pullback")
	}
	if fired := ob.CheckTriggers(97900); len(fired) != 1 || fired[0].OrderID != "TS1" {
		t.Fatalf("trailing stop should fire at >2%% pullback from 100000")
	}
}

func BenchmarkOrderBookMatching(b *testing.B) {
	ob := NewOrderBook(testInstrument())
	for i := 0; i < b.N; i++ {
		ob.Submit(&domain.Order{
			OrderID:   fmt.Sprintf("S%d", i),
			UserID:    "maker",
			Side:      domain.SideSell,
			OrderType: domain.OrderLimit,
			Price:     97000,
			Size:      0.1,
		})
		ob.Submit(&domain.Order{
			OrderID:   fmt.Sprintf("B%d", i),
			UserID:    "taker",
			Side:      domain.SideBuy,
			OrderType: domain.OrderLimit,
			Price:     97000,
			Size:      0.1,
		})
	}
}
