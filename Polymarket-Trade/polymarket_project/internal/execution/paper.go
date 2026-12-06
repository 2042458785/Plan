package execution

import (
	"context"
	"sync"
	"time"

	"Polymarket/internal/orderbook"
	"Polymarket/internal/strategy"

	"github.com/shopspring/decimal"
)

// PaperExecutor simulates conservative FOK execution against real-time OrderBook snapshots.
// Filled depth is immediately reserved in the OrderBook Manager so levels cannot be double-filled.
type PaperExecutor struct {
	books *orderbook.Manager

	mu          sync.Mutex
	failToken   string // Optional: force FOK miss on a specific token (used in ModeDemoLegging)
	failCounter int
}

func NewPaperExecutor(books *orderbook.Manager) *PaperExecutor {
	return &PaperExecutor{books: books}
}

// SetFailToken forces FOK failure on the specified token for deterministic legging-risk demos/tests.
func (p *PaperExecutor) SetFailToken(token string) {
	p.mu.Lock()
	p.failToken = token
	p.mu.Unlock()
}

func (p *PaperExecutor) SubmitFOK(ctx context.Context, req OrderRequest) (OrderReceipt, error) {
	started := time.Now()
	if err := ctx.Err(); err != nil {
		return OrderReceipt{
			RequestID: req.RequestID, Token: req.Token, Slug: req.Slug,
			Outcome: req.Outcome, Side: req.Side, Reason: err.Error(),
		}, err
	}

	p.mu.Lock()
	forceFail := p.failToken != "" && req.Token == p.failToken && req.Side == "buy"
	if forceFail {
		p.failCounter++
	}
	p.mu.Unlock()

	if forceFail {
		// Simulate slight network wait before FOK cancellation.
		select {
		case <-time.After(120 * time.Millisecond):
		case <-ctx.Done():
			return OrderReceipt{RequestID: req.RequestID, Token: req.Token, Reason: ctx.Err().Error()}, ctx.Err()
		}
		return OrderReceipt{
			RequestID: req.RequestID,
			Token:     req.Token,
			Slug:      req.Slug,
			Outcome:   req.Outcome,
			Side:      req.Side,
			Filled:    false,
			Reason:    "FOK_CANCELLED_LIQUIDITY_GONE",
			LatencyMS: time.Since(started).Milliseconds(),
		}, nil
	}

	snap, ok := p.books.Snapshot(req.Token)
	if !ok || !snap.Ready {
		return OrderReceipt{
			RequestID: req.RequestID, Token: req.Token, Slug: req.Slug,
			Outcome: req.Outcome, Side: req.Side, Filled: false,
			Reason:    "BOOK_NOT_READY",
			LatencyMS: time.Since(started).Milliseconds(),
		}, nil
	}

	levels := snap.Asks
	if req.Side == "sell" {
		levels = snap.Bids
	}
	sweep := strategy.SweepBook(levels, req.Side, req.Shares, req.Limit, req.FeeRate)
	if !sweep.Shares.Equal(req.Shares) {
		return OrderReceipt{
			RequestID: req.RequestID, Token: req.Token, Slug: req.Slug,
			Outcome: req.Outcome, Side: req.Side, Filled: false,
			Reason:    "FOK_INSUFFICIENT_DEPTH_AT_LIMIT",
			LatencyMS: time.Since(started).Milliseconds(),
		}, nil
	}
	if req.Side == "buy" && sweep.Notional.LessThan(decimal.NewFromInt(1)) {
		return OrderReceipt{
			RequestID: req.RequestID, Token: req.Token, Slug: req.Slug,
			Outcome: req.Outcome, Side: req.Side, Filled: false,
			Reason:    "BUY_NOTIONAL_BELOW_1USD",
			LatencyMS: time.Since(started).Milliseconds(),
		}, nil
	}

	// Reserve consumed depth atomically against this paper book.
	for _, lv := range sweep.Fills {
		p.books.ReservePaperFill(req.Token, req.Side, lv.Price, lv.Shares)
	}

	return OrderReceipt{
		RequestID: req.RequestID,
		Token:     req.Token,
		Slug:      req.Slug,
		Outcome:   req.Outcome,
		Side:      req.Side,
		Filled:    true,
		Shares:    sweep.Shares,
		Notional:  sweep.Notional,
		Fees:      sweep.Fees,
		AvgPrice:  sweep.VWAP,
		Fills:     sweep.Fills,
		LatencyMS: time.Since(started).Milliseconds(),
	}, nil
}

// SubmitPostOnly conservatively simulates a $0-fee passive Maker order.
// It ONLY fills if a subsequent live ask drops to/below Limit OR a live public trade prints at/through Limit!
func (p *PaperExecutor) SubmitPostOnly(ctx context.Context, req OrderRequest) (OrderReceipt, error) {
	started := time.Now()
	// Check post-only invariant: buy limit must start strictly below current best ask.
	snap, ok := p.books.Snapshot(req.Token)
	if !ok || !snap.Ready {
		return OrderReceipt{RequestID: req.RequestID, Token: req.Token, Slug: req.Slug, Outcome: req.Outcome, Side: req.Side, Reason: "BOOK_NOT_READY"}, nil
	}
	if req.Side == "buy" && len(snap.Asks) > 0 && !req.Limit.LessThan(snap.Asks[0].Price) {
		return OrderReceipt{RequestID: req.RequestID, Token: req.Token, Slug: req.Slug, Outcome: req.Outcome, Side: req.Side, Reason: "POST_ONLY_WOULD_CROSS"}, nil
	}

	// Wait up to ctx deadline (typically 1.5s-2.5s) for real market trade-through.
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return OrderReceipt{
				RequestID: req.RequestID, Token: req.Token, Slug: req.Slug, Outcome: req.Outcome, Side: req.Side,
				Filled: false, Reason: "MAKER_REST_TIMEOUT_CANCELLED", LatencyMS: time.Since(started).Milliseconds(),
			}, nil
		case <-ticker.C:
			cur, ok := p.books.Snapshot(req.Token)
			if !ok {
				continue
			}
			crossed := false
			if req.Side == "buy" && len(cur.Asks) > 0 && cur.Asks[0].Price.LessThanOrEqual(req.Limit) {
				crossed = true
			}
			if !crossed {
				for _, tr := range p.books.RecentTrades(8) {
					if tr.Token == req.Token && tr.ReceivedAt.After(started) {
						if req.Side == "buy" && tr.Price.LessThanOrEqual(req.Limit) {
							crossed = true
							break
						}
					}
				}
			}
			if crossed {
				notional := req.Shares.Mul(req.Limit)
				return OrderReceipt{
					RequestID: req.RequestID, Token: req.Token, Slug: req.Slug, Outcome: req.Outcome, Side: req.Side,
					Filled: true, Shares: req.Shares, Notional: notional,
					Fees: decimal.Zero, // $0 Maker fee!
					AvgPrice: req.Limit,
					Fills:    []strategy.FillLevel{{Price: req.Limit, Shares: req.Shares, Fee: decimal.Zero}},
					Reason:   "MAKER_FILLED_0_FEE", LatencyMS: time.Since(started).Milliseconds(),
				}, nil
			}
		}
	}
}

func (p *PaperExecutor) CancelAll(context.Context) error { return nil }
