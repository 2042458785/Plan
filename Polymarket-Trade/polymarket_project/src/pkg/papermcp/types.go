package papermcp

import (
	"time"

	"github.com/shopspring/decimal"
)

type Level struct {
	Price decimal.Decimal `json:"price"`
	Size  decimal.Decimal `json:"size"`
}

type Leg struct {
	BookReady         bool             `json:"book_ready"`
	VerifiedAgeMS     *int64           `json:"verified_age_ms"`
	VerificationBatch string           `json:"verification_batch"`
	RulesFingerprint  string           `json:"rules_fingerprint"`
	ConditionID       string           `json:"condition_id"`
	Slug              string           `json:"slug"`
	Outcome           string           `json:"outcome"`
	Token             string           `json:"token"`
	ExchangeMS        *int64           `json:"exchange_ms"`
	ReceiveAgeMS      *int64           `json:"receive_age_ms"`
	Tick              decimal.Decimal  `json:"tick_size"`
	Minimum           decimal.Decimal  `json:"min_order_size"`
	Rate              *decimal.Decimal `json:"fee_rate"`
	Accepting         bool             `json:"accepting"`
	Payout            *decimal.Decimal `json:"payout"`
	Asks              []Level          `json:"asks"`
	Bids              []Level          `json:"bids"`
}

type MarketTrade struct {
	Token      string           `json:"token"`
	Side       string           `json:"side"`
	Price      decimal.Decimal  `json:"price"`
	Size       *decimal.Decimal `json:"size"`
	ExchangeMS int64            `json:"exchange_ms"`
}

type Snapshot struct {
	StreamAgeMS *int64        `json:"stream_age_ms"`
	Trades      []MarketTrade `json:"trades"`
	WSRTTMS     *int64        `json:"ws_rtt_ms"`
	FeedError   string        `json:"feed_error"`
	Session     uint64        `json:"-"`
	RequestedAt time.Time     `json:"-"`
	Generation  string        `json:"generation"`
	ID          string        `json:"snapshot_id"`
	WS          bool          `json:"ws_ok"`
	Legs        []Leg         `json:"legs"`
}

type FillRequest struct {
	OrderType  string          `json:"order_type"`
	RequestID  string          `json:"request_id"`
	Session    uint64          `json:"-"`
	Generation string          `json:"generation"`
	SnapshotID string          `json:"snapshot_id"`
	Token      string          `json:"token"`
	Side       string          `json:"side"`
	Shares     decimal.Decimal `json:"shares"`
	Limit      decimal.Decimal `json:"limit"`
	Intent     string          `json:"intent"`
}

type Fill struct {
	Price  decimal.Decimal `json:"price"`
	Shares decimal.Decimal `json:"shares"`
	Fee    decimal.Decimal `json:"fee"`
}

type FillResult struct {
	ExecutionSnapshotID string `json:"execution_snapshot_id"`
	ExecutionBook       *Leg   `json:"execution_book"`
	RequestID           string `json:"request_id"`
	Generation          string `json:"generation"`
	SnapshotID          string `json:"snapshot_id"`
	Token               string `json:"token"`
	Side                string `json:"side"`
	Status              string `json:"status"`
	Fills               []Fill `json:"fills"`
}

// ResolveResult is an atomic receipt lookup or cancellation acknowledgement.
// A cancelled request cannot subsequently consume simulated liquidity.
type ResolveResult struct {
	Status  string      `json:"status"`
	Receipt *FillResult `json:"receipt,omitempty"`
}
