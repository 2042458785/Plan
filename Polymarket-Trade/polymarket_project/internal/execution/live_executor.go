package execution

import (
	"context"
	"fmt"
	"time"

	"Polymarket/internal/live"

	"github.com/shopspring/decimal"
)

// LiveExecutor routes real EIP-712 signed CLOB V2/V1 orders with strict $50-friendly per-order safety caps.
// When POLY_DRY_RUN=true, it performs full real cryptographic EIP-712 signing & L2 header verification without broadcasting.
type LiveExecutor struct {
	cfg    live.Config
	signer *live.Signer
	client *live.AuthCLOBClient
}

func NewLiveExecutor(cfg live.Config) (*LiveExecutor, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	signer, err := live.NewSigner(cfg.PrivateKeyHex)
	if err != nil {
		return nil, err
	}
	return &LiveExecutor{
		cfg:    cfg,
		signer: signer,
		client: live.NewAuthCLOBClient(cfg, signer),
	}, nil
}

func (l *LiveExecutor) SubmitFOK(ctx context.Context, req OrderRequest) (OrderReceipt, error) {
	return l.submit(ctx, req, "FOK", false)
}

func (l *LiveExecutor) SubmitPostOnly(ctx context.Context, req OrderRequest) (OrderReceipt, error) {
	return l.submit(ctx, req, "GTC", true)
}

func (l *LiveExecutor) CancelAll(ctx context.Context) error {
	if l.cfg.DryRun {
		return nil
	}
	return l.client.CancelAll(ctx)
}

func (l *LiveExecutor) submit(ctx context.Context, req OrderRequest, orderType string, postOnly bool) (OrderReceipt, error) {
	started := time.Now()
	notional := req.Shares.Mul(req.Limit)
	if l.cfg.MaxOrderUSD.IsPositive() && notional.GreaterThan(l.cfg.MaxOrderUSD) {
		return OrderReceipt{
			RequestID: req.RequestID, Token: req.Token, Slug: req.Slug, Outcome: req.Outcome, Side: req.Side,
			Filled: false, Reason: fmt.Sprintf("LIVE_CAP_EXCEEDED ($%s > $%s)", notional.StringFixed(2), l.cfg.MaxOrderUSD.StringFixed(2)),
			LatencyMS: time.Since(started).Milliseconds(),
		}, nil
	}

	signed, _, err := l.signer.BuildAndSignOrder(live.OrderBuildParams{
		TokenID:         req.Token,
		Side:            req.Side,
		Price:           req.Limit,
		Shares:          req.Shares,
		NegRisk:         req.NegRisk,
		ExchangeVersion: l.cfg.ExchangeVersion,
		FunderAddress:   l.cfg.FunderAddress,
		SignatureType:   l.cfg.SignatureType,
	})
	if err != nil {
		return OrderReceipt{
			RequestID: req.RequestID, Token: req.Token, Slug: req.Slug, Outcome: req.Outcome, Side: req.Side,
			Filled: false, Reason: "SIGN_ERR: " + err.Error(),
			LatencyMS: time.Since(started).Milliseconds(),
		}, err
	}

	if l.cfg.DryRun {
		return OrderReceipt{
			RequestID: req.RequestID, Token: req.Token, Slug: req.Slug, Outcome: req.Outcome, Side: req.Side,
			Filled:    false,
			Reason:    fmt.Sprintf("DRY_RUN_SIGNED (%s sig=%s...)", orderType, signed.Signature[:14]),
			LatencyMS: time.Since(started).Milliseconds(),
		}, nil
	}

	resp, err := l.client.PostOrder(ctx, live.OrderPayload{
		Order:     signed,
		Owner:     l.cfg.APIKey,
		OrderType: orderType,
		PostOnly:  postOnly,
	})
	if err != nil {
		return OrderReceipt{
			RequestID: req.RequestID, Token: req.Token, Slug: req.Slug, Outcome: req.Outcome, Side: req.Side,
			Filled: false, Reason: err.Error(), LatencyMS: time.Since(started).Milliseconds(),
		}, err
	}
	if !resp.Success {
		return OrderReceipt{
			RequestID: req.RequestID, Token: req.Token, Slug: req.Slug, Outcome: req.Outcome, Side: req.Side,
			Filled: false, Reason: resp.ErrorMsg, LatencyMS: time.Since(started).Milliseconds(),
		}, nil
	}
	filled := resp.Status == "matched" || resp.Status == "MATCHED"
	if postOnly && !filled && resp.OrderID != "" {
		// Passive resting order: cancel cleanly on context deadline if still resting.
		_ = l.client.CancelOrder(context.Background(), resp.OrderID)
	}
	fee := decimal.Zero
	if !postOnly {
		fee = req.Shares.Mul(req.FeeRate).Mul(req.Limit).Mul(decimal.NewFromInt(1).Sub(req.Limit)).Round(5)
	}
	return OrderReceipt{
		RequestID: req.RequestID,
		Token:     req.Token,
		Slug:      req.Slug,
		Outcome:   req.Outcome,
		Side:      req.Side,
		Filled:    filled,
		Shares:    req.Shares,
		Notional:  notional,
		Fees:      fee,
		AvgPrice:  req.Limit,
		Reason:    resp.Status,
		LatencyMS: time.Since(started).Milliseconds(),
	}, nil
}
