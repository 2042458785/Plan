package execution

import (
	"context"
	"time"

	"Polymarket/internal/advisor"
	"Polymarket/internal/feeds"
	"Polymarket/internal/polymarket"
	"Polymarket/internal/strategy"

	"github.com/shopspring/decimal"
)

// RunMode determines data source and execution behavior.
type RunMode string

const (
	ModeScanPaper   RunMode = "scan_paper"
	ModeScanObserve RunMode = "scan_observe"
	ModeManualPaper RunMode = "manual_paper"
	ModeLiveScan    RunMode = "live_scan"
	ModeDemoArb     RunMode = "demo_arb"
	ModeDemoLegging RunMode = "demo_leg"
)

// RiskConfig defines hard guardrails for both paper validation and $50 live trading.
type RiskConfig struct {
	InitialCapital   decimal.Decimal
	MaxTradeUSD      decimal.Decimal
	MinEdgeBps       decimal.Decimal
	FixedShares      decimal.Decimal // 0 = dynamic sizing
	MaxDailyLoss     decimal.Decimal
	MaxOpenPositions int
	Cooldown         time.Duration
}

// EngineConfig combines mode, strategy toggles, risk guardrails, and optional manual pair.
type EngineConfig struct {
	Mode         RunMode
	Strategy     strategy.Config
	Risk         RiskConfig
	ManualSlugA  string
	ManualOutA   string
	ManualSlugB  string
	ManualOutB   string
	ManualPayout decimal.Decimal
	ObserveOnly  bool
}

// OrderRequest is a normalized single-leg order sent to an Executor (Paper or Live CLOB).
type OrderRequest struct {
	RequestID string
	Token     string
	Slug      string
	Outcome   string
	Side      string // "buy" or "sell"
	Shares    decimal.Decimal
	Limit     decimal.Decimal
	FeeRate   decimal.Decimal
	MinSize   decimal.Decimal
	NegRisk   bool
}

// OrderReceipt is the atomic execution result for one leg.
type OrderReceipt struct {
	RequestID string               `json:"request_id"`
	Token     string               `json:"token"`
	Slug      string               `json:"slug"`
	Outcome   string               `json:"outcome"`
	Side      string               `json:"side"`
	Filled    bool                 `json:"filled"`
	Shares    decimal.Decimal      `json:"shares"`
	Notional  decimal.Decimal      `json:"notional"`
	Fees      decimal.Decimal      `json:"fees"`
	AvgPrice  decimal.Decimal      `json:"avg_price"`
	Fills     []strategy.FillLevel `json:"fills,omitempty"`
	Reason    string               `json:"reason,omitempty"`
	LatencyMS int64                `json:"latency_ms"`
}

// Executor abstracts order routing so Paper and Live CLOB EIP-712 share identical strategy/risk code.
type Executor interface {
	SubmitFOK(ctx context.Context, req OrderRequest) (OrderReceipt, error)
	SubmitPostOnly(ctx context.Context, req OrderRequest) (OrderReceipt, error)
	CancelAll(ctx context.Context) error
}

// Position represents an open hedged multi-leg bundle held until settlement or merge.
type Position struct {
	ID            string          `json:"id"`
	OpenedAt      time.Time       `json:"opened_at"`
	Kind          strategy.Kind   `json:"kind"`
	EventTitle    string          `json:"event_title"`
	Summary       string          `json:"summary"`
	Shares        decimal.Decimal `json:"shares"`
	CostBasis     decimal.Decimal `json:"cost_basis"`
	PayoutFloor   decimal.Decimal `json:"payout_floor"`
	LockedProfit  decimal.Decimal `json:"locked_profit"`
	Legs          []OrderReceipt  `json:"legs"`
}

// TradeRecord captures full forensic detail of every attempted/completed arbitrage execution.
type TradeRecord struct {
	ID           string          `json:"id"`
	Timestamp    time.Time       `json:"timestamp"`
	Kind         strategy.Kind   `json:"kind"`
	EventTitle   string          `json:"event_title"`
	Summary      string          `json:"summary"`
	Status       string          `json:"status"` // "MERGED", "HOLD_HEDGED", "UNWOUND_LOSS", "HEDGE_FAILED", "CANCELLED"
	Shares       decimal.Decimal `json:"shares"`
	QuotedEdge   decimal.Decimal `json:"quoted_edge_bps"`
	TotalCost    decimal.Decimal `json:"total_cost"`
	TotalFees    decimal.Decimal `json:"total_fees"`
	Payout       decimal.Decimal `json:"payout"`
	RealizedPnL  decimal.Decimal `json:"realized_pnl"`
	LockedPnL    decimal.Decimal `json:"locked_pnl"`
	Reason       string          `json:"reason"`
	Legs         []OrderReceipt  `json:"legs"`
	HedgeLegs    []OrderReceipt  `json:"hedge_legs,omitempty"`
}

// PortfolioSnapshot is an immutable view of the multi-position ledger.
type PortfolioSnapshot struct {
	InitialCapital  decimal.Decimal
	Cash            decimal.Decimal
	RealizedPnL     decimal.Decimal
	LockedArbPnL    decimal.Decimal
	TotalFees       decimal.Decimal
	OpenCostBasis   decimal.Decimal
	OpenPositions   []Position
	Trades          []TradeRecord
	CircuitTripped  bool
	CircuitReason   string
	ExecutionsTotal int
	MergedCount     int
	UnwoundCount    int
}

// LogEntry is a structured timestamped event shown in the TUI log panel.
type LogEntry struct {
	At      time.Time
	Level   string // "INFO", "FILL", "WARN", "ERR"
	Tag     string // "SCAN", "SIGNAL", "FILL", "MERGE", "HEDGE", "RISK", "WS"
	Message string
}

// EngineSnapshot is the complete read-only state pushed to the TUI at 100ms intervals.
type EngineSnapshot struct {
	Mode              RunMode
	Phase             string // "STARTING", "SCANNING", "EXECUTING", "COOLDOWN", "PAUSED", "CIRCUIT_STOP", "OBSERVE"
	Paused            bool
	ObserveOnly       bool
	WS                polymarket.WSStatus
	Scan              strategy.ScanSummary
	Portfolio         PortfolioSnapshot
	RecentTrades      []polymarket.PublicTrade
	Logs              []LogEntry
	OpportunitiesSeen int
	NearMissSeen      int
	CooldownUntil     time.Time
	LastScanAt        time.Time
	TelemetryDir      string
	LiveStatus        string
	CryptoQuotes      map[string]feeds.CryptoQuote
	NewsItems         []feeds.NewsItem
	ActiveShields     int
	AuditFindings     []advisor.AuditFinding
}
