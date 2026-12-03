package orderbook

import (
	"testing"
	"time"

	"Polymarket/internal/polymarket"

	"github.com/shopspring/decimal"
)

func TestWSUpdatePreservesReadinessAndAppliesDelta(t *testing.T) {
	updates := 0
	mgr := NewManager(func(string) { updates++ })

	tok := "1001"
	cond := "0x1111"
	mgr.ApplyRESTBook(polymarket.RESTBook{
		AssetID:      tok,
		Market:       cond,
		TimestampMS:  1000,
		TickSize:     decimal.New(1, -2),
		MinOrderSize: decimal.NewFromInt(5),
		Asks:         []polymarket.Level{{Price: decimal.New(45, -2), Size: decimal.NewFromInt(20)}},
		Bids:         []polymarket.Level{{Price: decimal.New(43, -2), Size: decimal.NewFromInt(30)}},
	})

	// Apply live WS price_change: must remain Ready=true (fixing legacy adapter bug).
	mgr.ApplyWSEvent(polymarket.WSEvent{
		Type:        "price_change",
		ConditionID: cond,
		TimestampMS: 1050,
		ReceivedAt:  time.Now(),
		Changes: []polymarket.WSPriceChange{
			{AssetID: tok, Side: "SELL", Price: decimal.New(44, -2), Size: decimal.NewFromInt(15)},
		},
	})

	snap, ok := mgr.Snapshot(tok)
	if !ok || !snap.Ready {
		t.Fatalf("expected book ready after WS price_change")
	}
	if len(snap.Asks) != 2 || !snap.Asks[0].Price.Equal(decimal.New(44, -2)) {
		t.Fatalf("expected best ask 0.44, got %+v", snap.Asks)
	}
	if updates < 2 {
		t.Fatalf("expected update callbacks, got %d", updates)
	}

	// Out-of-order older REST snapshot must NOT overwrite newer WS state.
	mgr.ApplyRESTBook(polymarket.RESTBook{
		AssetID:     tok,
		Market:      cond,
		TimestampMS: 900,
		Asks:        []polymarket.Level{{Price: decimal.New(99, -2), Size: decimal.NewFromInt(1)}},
	})
	snap2, _ := mgr.Snapshot(tok)
	if !snap2.Asks[0].Price.Equal(decimal.New(44, -2)) {
		t.Fatalf("stale REST overwrote newer WS ask: %+v", snap2.Asks)
	}
}

func TestPaperReservationDeductsAndPrunes(t *testing.T) {
	mgr := NewManager(nil)
	tok := "2002"
	mgr.ApplyRESTBook(polymarket.RESTBook{
		AssetID:     tok,
		Market:      "0x2222",
		TimestampMS: 1000,
		Asks: []polymarket.Level{
			{Price: decimal.New(50, -2), Size: decimal.NewFromInt(10)},
			{Price: decimal.New(52, -2), Size: decimal.NewFromInt(20)},
		},
	})

	mgr.ReservePaperFill(tok, "buy", decimal.New(50, -2), decimal.NewFromInt(6))
	snap, _ := mgr.Snapshot(tok)
	if !snap.Asks[0].Size.Equal(decimal.NewFromInt(4)) {
		t.Fatalf("expected 4 remaining at 0.50, got %s", snap.Asks[0].Size)
	}

	// Consuming rest removes the level from available snapshot.
	mgr.ReservePaperFill(tok, "buy", decimal.New(50, -2), decimal.NewFromInt(4))
	snap2, _ := mgr.Snapshot(tok)
	if len(snap2.Asks) != 1 || !snap2.Asks[0].Price.Equal(decimal.New(52, -2)) {
		t.Fatalf("expected 0.50 exhausted and 0.52 next, got %+v", snap2.Asks)
	}
}
