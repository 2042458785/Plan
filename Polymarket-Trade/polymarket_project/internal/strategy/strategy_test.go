package strategy

import (
	"testing"

	"Polymarket/internal/orderbook"
	"Polymarket/internal/polymarket"

	"github.com/shopspring/decimal"
)

func makeMarket(slug, q, cond, yesTok, noTok string, fee float64, negRisk bool) polymarket.Market {
	return polymarket.Market{
		Slug: slug, Question: q, GroupItemTitle: slug, ConditionID: cond,
		YesToken: yesTok, NoToken: noTok, TickSize: decimal.New(1, -2),
		MinOrderSize: decimal.NewFromInt(5), FeeRate: decimal.NewFromFloat(fee),
		FeeKnown: true, AcceptingOrders: true, NegRisk: negRisk,
		EndDate: "2026-12-31", ResolutionSource: "Official",
	}
}

func seedBook(mgr *orderbook.Manager, tok, cond string, bidP, bidSz, askP, askSz float64) {
	mgr.ApplyRESTBook(polymarket.RESTBook{
		AssetID: tok, Market: cond, TimestampMS: 1000,
		TickSize: decimal.New(1, -2), MinOrderSize: decimal.NewFromInt(5),
		Bids: []polymarket.Level{{Price: decimal.NewFromFloat(bidP), Size: decimal.NewFromFloat(bidSz)}},
		Asks: []polymarket.Level{{Price: decimal.NewFromFloat(askP), Size: decimal.NewFromFloat(askSz)}},
	})
}

func TestNegRiskYesNoAndConvert(t *testing.T) {
	mgr := orderbook.NewManager(nil)
	ev := polymarket.Event{
		ID: "ev1", Slug: "geo-3way", Title: "3-Way Geopolitics", NegRisk: true,
		Active: true, TotalRawMarkets: 3,
		Markets: []polymarket.Market{
			makeMarket("a", "A?", "0x1", "101", "102", 0.0, true),
			makeMarket("b", "B?", "0x2", "201", "202", 0.0, true),
			makeMarket("c", "C?", "0x3", "301", "302", 0.0, true),
		},
	}

	// NR-YES sum = 0.30 + 0.32 + 0.34 = 0.96 (< $1.00 -> +416.7 bps!)
	seedBook(mgr, "101", "0x1", 0.29, 50, 0.30, 20)
	seedBook(mgr, "201", "0x2", 0.31, 50, 0.32, 15)
	seedBook(mgr, "301", "0x3", 0.33, 50, 0.34, 30)
	// NR-NO sum = 0.65 + 0.66 + 0.65 = 1.96 (< $2.00 -> +204.1 bps!)
	// NR-CONV on leg A: buy No_A at 0.62, sell Yes_B bid 0.31 + Yes_C bid 0.33 = 0.64 -> +$0.02/share!
	seedBook(mgr, "102", "0x1", 0.60, 50, 0.62, 25)
	seedBook(mgr, "202", "0x2", 0.64, 50, 0.66, 25)
	seedBook(mgr, "302", "0x3", 0.63, 50, 0.65, 25)

	opps := EvaluateNegRisk(ev, mgr, true, true, true, decimal.NewFromInt(100), decimal.NewFromInt(10), decimal.Zero)
	if len(opps) != 3 {
		t.Fatalf("expected 3 NegRisk opportunities, got %d", len(opps))
	}
	byKind := map[Kind]Opportunity{}
	for _, o := range opps {
		byKind[o.Kind] = o
	}
	if !byKind[KindNegRiskYes].Executable || !byKind[KindNegRiskYes].Shares.Equal(decimal.NewFromInt(15)) {
		t.Fatalf("NR-YES should dynamically size to 15 shares (bottleneck leg B), got %+v", byKind[KindNegRiskYes])
	}
	if !byKind[KindNegRiskNo].Executable || !byKind[KindNegRiskNo].NetProfit.IsPositive() {
		t.Fatalf("NR-NO should be executable with positive profit, got %+v", byKind[KindNegRiskNo])
	}
	if !byKind[KindNegRiskConvert].Executable || !byKind[KindNegRiskConvert].NetProfit.IsPositive() {
		t.Fatalf("NR-CONV should be executable (0.64 bids > 0.62 No ask), got %+v", byKind[KindNegRiskConvert])
	}
}

func TestAugmentedNegRiskRejectedForSafety(t *testing.T) {
	ev := polymarket.Event{
		ID: "ev-aug", Slug: "aug-election", NegRisk: true, NegRiskAugmented: true,
		Active: true, TotalRawMarkets: 2,
		Markets: []polymarket.Market{
			makeMarket("a", "A?", "0x1", "101", "102", 0.0, true),
			makeMarket("b", "B?", "0x2", "201", "202", 0.0, true),
		},
	}
	ok, reason := ValidateNegRiskComplete(ev, nil)
	if ok || reason != "AUGMENTED_NEGRISK" {
		t.Fatalf("expected augmented NegRisk to be rejected, got ok=%t reason=%s", ok, reason)
	}
}

func TestThresholdDiscoveryAndFeeErasedFlag(t *testing.T) {
	ev := polymarket.Event{
		ID: "ev-thr", Slug: "btc-year-end", Title: "BTC Price",
		Markets: []polymarket.Market{
			makeMarket("btc-100k", "Will BTC be above $100,000?", "0x1", "11", "12", 0.05, false),
			makeMarket("btc-110k", "Will BTC be above $110,000?", "0x2", "21", "22", 0.05, false),
		},
	}
	pairs := DiscoverThresholdPairs(ev)
	if len(pairs) != 1 {
		t.Fatalf("expected 1 monotonicity pair, got %d", len(pairs))
	}
	if pairs[0].OutcomeA != "Yes" || pairs[0].OutcomeB != "No" {
		t.Fatalf("expected Yes(>=100k) + No(>=110k), got %+v", pairs[0])
	}

	// Gross cost = 0.50 + 0.49 = 0.99 (raw +$0.01/share), but 5% taker fee rate erases edge -> FEE_ERASED_EDGE!
	mgr := orderbook.NewManager(nil)
	seedBook(mgr, "11", "0x1", 0.48, 50, 0.50, 50)
	seedBook(mgr, "22", "0x2", 0.47, 50, 0.49, 50)

	opp := EvaluateThresholdPair(pairs[0], mgr, decimal.NewFromInt(50), decimal.NewFromInt(5), decimal.NewFromInt(10))
	if opp.Executable {
		t.Fatalf("expected fee-erased opportunity NOT to be executable: %+v", opp)
	}
	if opp.RejectReason != "FEE_ERASED_EDGE" {
		t.Fatalf("expected FEE_ERASED_EDGE, got %s (gross=%s net=%s)", opp.RejectReason, opp.GrossProfit, opp.NetProfit)
	}

	// Maker-Taker ($0 Maker fee) must unlock this FEE_ERASED_EDGE opportunity into an executable positive-edge opp!
	mk, ok := EvaluateMakerTaker(opp, decimal.NewFromInt(50), decimal.NewFromInt(5))
	if !ok || !mk.Executable || !mk.NetProfit.IsPositive() {
		t.Fatalf("expected Maker-Taker to unlock fee-erased pair into positive edge, got ok=%t opp=%+v", ok, mk)
	}
}

func TestComplementaryBoxOfficeThresholdPair(t *testing.T) {
	ev := polymarket.Event{
		ID: "ev-box", Slug: "hunger-games", Title: "Box Office",
		Markets: []polymarket.Market{
			makeMarket("lt-105", "Will opening weekend be less than $105M?", "0x1", "11", "12", 0.01, false),
			makeMarket("gte-105", "Will opening weekend be at least $105M?", "0x2", "21", "22", 0.01, false),
		},
	}
	pairs := DiscoverThresholdPairs(ev)
	if len(pairs) != 2 {
		t.Fatalf("expected 2 complementary pairs (No+No and Yes+Yes), got %d", len(pairs))
	}
}
