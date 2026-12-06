package polymarket

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

const (
	GammaBaseURL = "https://gamma-api.polymarket.com"
	CLOBBaseURL  = "https://clob.polymarket.com"
	CLOBWSURL    = "wss://ws-subscriptions-clob.polymarket.com/ws/market"
)

// Level is a single price/size level on an order book.
type Level struct {
	Price decimal.Decimal `json:"price"`
	Size  decimal.Decimal `json:"size"`
}

// Market represents a validated binary Polymarket market (Yes/No tokens).
type Market struct {
	ID               string          `json:"id"`
	Slug             string          `json:"slug"`
	Question         string          `json:"question"`
	GroupItemTitle   string          `json:"group_item_title"`
	ConditionID      string          `json:"condition_id"`
	EventID          string          `json:"event_id"`
	EventSlug        string          `json:"event_slug"`
	EventTitle       string          `json:"event_title"`
	YesToken         string          `json:"yes_token"`
	NoToken          string          `json:"no_token"`
	TickSize         decimal.Decimal `json:"tick_size"`
	MinOrderSize     decimal.Decimal `json:"min_order_size"`
	FeeRate          decimal.Decimal `json:"fee_rate"`
	FeeKnown         bool            `json:"fee_known"`
	AcceptingOrders  bool            `json:"accepting_orders"`
	Closed           bool            `json:"closed"`
	NegRisk          bool            `json:"neg_risk"`
	NegRiskMarketID  string          `json:"neg_risk_market_id"`
	NegRiskOther     bool            `json:"neg_risk_other"`
	Volume24h        decimal.Decimal `json:"volume_24h"`
	Liquidity        decimal.Decimal `json:"liquidity"`
	YesRefPrice      decimal.Decimal `json:"yes_ref_price"`
	NoRefPrice       decimal.Decimal `json:"no_ref_price"`
	EndDate          string          `json:"end_date"`
	ResolutionSource string          `json:"resolution_source"`
	Description      string          `json:"description"`
	RulesFingerprint string          `json:"rules_fingerprint"`
	YesPayout        *decimal.Decimal `json:"yes_payout,omitempty"`
	NoPayout         *decimal.Decimal `json:"no_payout,omitempty"`
}

// TokenFor returns the CLOB token ID for "Yes" or "No".
func (m Market) TokenFor(outcome string) string {
	if strings.EqualFold(outcome, "Yes") {
		return m.YesToken
	}
	return m.NoToken
}

// PayoutFor returns the resolved payout for "Yes" or "No" if resolved.
func (m Market) PayoutFor(outcome string) *decimal.Decimal {
	if strings.EqualFold(outcome, "Yes") {
		return m.YesPayout
	}
	return m.NoPayout
}

// DisplayLabel returns a compact label suitable for TUI tables.
func (m Market) DisplayLabel() string {
	if m.GroupItemTitle != "" {
		return m.GroupItemTitle
	}
	if m.Question != "" {
		return m.Question
	}
	return m.Slug
}

// Event represents a Polymarket event grouping one or more binary markets.
type Event struct {
	ID               string          `json:"id"`
	Slug             string          `json:"slug"`
	Title            string          `json:"title"`
	NegRisk          bool            `json:"neg_risk"`
	NegRiskAugmented bool            `json:"neg_risk_augmented"`
	NegRiskMarketID  string          `json:"neg_risk_market_id"`
	Active           bool            `json:"active"`
	Closed           bool            `json:"closed"`
	Volume24h        decimal.Decimal `json:"volume_24h"`
	Liquidity        decimal.Decimal `json:"liquidity"`
	EndDate          string          `json:"end_date"`
	ResolutionSource string          `json:"resolution_source"`
	TotalRawMarkets  int             `json:"total_raw_markets"`
	Markets          []Market        `json:"markets"`
}

// PublicTrade represents a public last_trade_price event from the CLOB WebSocket.
type PublicTrade struct {
	Token      string          `json:"token"`
	Condition  string          `json:"condition"`
	Side       string          `json:"side"`
	Price      decimal.Decimal `json:"price"`
	Size       decimal.Decimal `json:"size"`
	ExchangeMS int64           `json:"exchange_ms"`
	ReceivedAt time.Time       `json:"received_at"`
}

// RESTBook is a full order book snapshot returned by CLOB REST /book or /books.
type RESTBook struct {
	Market       string          `json:"market"`
	AssetID      string          `json:"asset_id"`
	TimestampMS  int64           `json:"timestamp_ms"`
	TickSize     decimal.Decimal `json:"tick_size"`
	MinOrderSize decimal.Decimal `json:"min_order_size"`
	Bids         []Level         `json:"bids"`
	Asks         []Level         `json:"asks"`
}

// WSEvent is a normalized event parsed from Polymarket CLOB WebSocket messages.
type WSEvent struct {
	Type        string // "book", "price_change", "tick_size_change", "last_trade_price", "market_resolved"
	ConditionID string
	AssetID     string
	TimestampMS int64
	ReceivedAt  time.Time
	Bids        []Level
	Asks        []Level
	Changes     []WSPriceChange
	NewTickSize decimal.Decimal
	Trade       *PublicTrade
}

// WSPriceChange is a single incremental order book delta.
type WSPriceChange struct {
	AssetID string
	Side    string // "BUY" or "SELL"
	Price   decimal.Decimal
	Size    decimal.Decimal
}

// SearchEvent is a lightweight search result for the TUI search modal.
type SearchEvent struct {
	Title   string
	Slug    string
	NegRisk bool
	Markets []Market
}

// FlexStringSlice parses either a JSON array of strings or a JSON-encoded string containing an array.
type FlexStringSlice []string

func (f *FlexStringSlice) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*f = nil
		return nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var raw []json.RawMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			return err
		}
		out := make([]string, 0, len(raw))
		for _, item := range raw {
			out = append(out, unquoteOrRaw(item))
		}
		*f = out
		return nil
	}
	var encoded string
	if err := json.Unmarshal(data, &encoded); err != nil {
		return err
	}
	encoded = strings.TrimSpace(encoded)
	if encoded == "" {
		*f = nil
		return nil
	}
	var raw []json.RawMessage
	if err := json.Unmarshal([]byte(encoded), &raw); err != nil {
		return err
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		out = append(out, unquoteOrRaw(item))
	}
	*f = out
	return nil
}

func unquoteOrRaw(item json.RawMessage) string {
	var s string
	if err := json.Unmarshal(item, &s); err == nil {
		return s
	}
	return strings.TrimSpace(string(item))
}

// FlexDecimal parses numbers, quoted decimal strings, or null into decimal.Decimal.
type FlexDecimal struct {
	Value decimal.Decimal
	Valid bool
}

func (f *FlexDecimal) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" || trimmed == `""` {
		f.Value = decimal.Zero
		f.Valid = false
		return nil
	}
	if strings.HasPrefix(trimmed, `"`) {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		trimmed = strings.TrimSpace(s)
		if trimmed == "" {
			f.Value = decimal.Zero
			f.Valid = false
			return nil
		}
	}
	d, err := decimal.NewFromString(trimmed)
	if err != nil {
		return fmt.Errorf("invalid decimal %q: %w", trimmed, err)
	}
	f.Value = d
	f.Valid = true
	return nil
}

func rulesHash(question, description, resolutionSource, endDate string) string {
	payload, _ := json.Marshal([]string{question, description, resolutionSource, endDate})
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}
