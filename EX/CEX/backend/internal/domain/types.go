package domain

import "time"

type InstType string

const (
	InstSpot      InstType = "SPOT"
	InstMargin    InstType = "MARGIN"
	InstSwap      InstType = "SWAP"
	InstFutures   InstType = "FUTURES"
	InstOption    InstType = "OPTION"
	InstPreMarket InstType = "PREMARKET"
)

type Side string

const (
	SideBuy  Side = "buy"
	SideSell Side = "sell"
)

type PosSide string

const (
	PosNet   PosSide = "net"
	PosLong  PosSide = "long"
	PosShort PosSide = "short"
)

type MarginMode string

const (
	MarginCash     MarginMode = "cash"
	MarginCross    MarginMode = "cross"
	MarginIsolated MarginMode = "isolated"
)

type AccountMode string

const (
	AccountModeSpot      AccountMode = "spot"
	AccountModeSingleCcy AccountMode = "single_ccy"
	AccountModeMultiCcy  AccountMode = "multi_ccy"
	AccountModePortfolio AccountMode = "portfolio"
)

type AccountBucket string

const (
	BucketFunding AccountBucket = "funding"
	BucketTrading AccountBucket = "trading"
	BucketEarn    AccountBucket = "earn"
)

type OrderType string

const (
	OrderLimit        OrderType = "limit"
	OrderMarket       OrderType = "market"
	OrderPostOnly     OrderType = "post_only"
	OrderIOC          OrderType = "ioc"
	OrderFOK          OrderType = "fok"
	OrderTrigger      OrderType = "trigger"
	OrderTrailingStop OrderType = "trailing_stop"
	OrderIceberg      OrderType = "iceberg"
	OrderTWAP         OrderType = "twap"
)

type OrderState string

const (
	OrderLive            OrderState = "live"
	OrderPartiallyFilled OrderState = "partially_filled"
	OrderFilled          OrderState = "filled"
	OrderCanceled        OrderState = "canceled"
	OrderPendingTrigger  OrderState = "pending_trigger"
)

type Instrument struct {
	InstID        string   `json:"instId"`
	InstType      InstType `json:"instType"`
	BaseCcy       string   `json:"baseCcy"`
	QuoteCcy      string   `json:"quoteCcy"`
	SettleCcy     string   `json:"settleCcy"`
	Name          string   `json:"name"`
	Sector        string   `json:"sector"`
	TickSize      float64  `json:"tickSz"`
	LotSize       float64  `json:"lotSz"`
	MinSize       float64  `json:"minSz"`
	MaxLeverage   int      `json:"lever"`
	ContractVal   float64  `json:"ctVal"`
	MaintMarginRt float64  `json:"mmr"`
	MakerFee      float64  `json:"makerFee"`
	TakerFee      float64  `json:"takerFee"`
	InitPrice     float64  `json:"initPx"`
	Volatility    float64  `json:"volatility"`
	ExpiryTS      int64    `json:"expTime,omitempty"`
	IsHot         bool     `json:"isHot"`
	IsNew         bool     `json:"isNew"`
	PriceDec      int      `json:"priceDec"`
	SizeDec       int      `json:"sizeDec"`
}

type Order struct {
	OrderID         string     `json:"ordId"`
	ClientOrderID   string     `json:"clOrdId,omitempty"`
	UserID          string     `json:"userId"`
	IsDemo          bool       `json:"isDemo"`
	InstID          string     `json:"instId"`
	InstType        InstType   `json:"instType"`
	Side            Side       `json:"side"`
	PosSide         PosSide    `json:"posSide"`
	MarginMode      MarginMode `json:"tdMode"`
	OrderType       OrderType  `json:"ordType"`
	Price           float64    `json:"px"`
	Size            float64    `json:"sz"`
	FilledSize      float64    `json:"accFillSz"`
	AvgFillPrice    float64    `json:"avgPx"`
	Fee             float64    `json:"fee"`
	FeeCcy          string     `json:"feeCcy"`
	Leverage        float64    `json:"lever"`
	ReduceOnly      bool       `json:"reduceOnly"`
	State           OrderState `json:"state"`
	TriggerPrice    float64    `json:"triggerPx,omitempty"`
	TriggerDir      string     `json:"triggerDir,omitempty"` // "gte" or "lte"
	CallbackRatio   float64    `json:"callbackRatio,omitempty"`
	CallbackAnchor  float64    `json:"callbackAnchor,omitempty"`
	TakeProfitPrice float64    `json:"tpTriggerPx,omitempty"`
	StopLossPrice   float64    `json:"slTriggerPx,omitempty"`
	VisibleSize     float64    `json:"visibleSz,omitempty"` // Iceberg
	HiddenRemain    float64    `json:"hiddenRemain,omitempty"`
	BotID           string     `json:"botId,omitempty"`
	CreatedAt       int64      `json:"cTime"`
	UpdatedAt       int64      `json:"uTime"`
}

func (o *Order) Remaining() float64 {
	rem := o.Size - o.FilledSize
	if rem < 1e-12 {
		return 0
	}
	return rem
}

type Trade struct {
	TradeID      string  `json:"tradeId"`
	InstID       string  `json:"instId"`
	Price        float64 `json:"px"`
	Size         float64 `json:"sz"`
	Side         Side    `json:"side"` // taker side
	MakerOrderID string  `json:"makerOrdId"`
	TakerOrderID string  `json:"takerOrdId"`
	MakerUserID  string  `json:"makerUserId"`
	TakerUserID  string  `json:"takerUserId"`
	MakerFee     float64 `json:"makerFee"`
	TakerFee     float64 `json:"takerFee"`
	IsDemo       bool    `json:"isDemo"`
	Timestamp    int64   `json:"ts"`
}

type PriceLevel struct {
	Price float64 `json:"px"`
	Size  float64 `json:"sz"`
	Total float64 `json:"total"`
	Count int     `json:"count"`
}

type OrderBookSnapshot struct {
	InstID    string       `json:"instId"`
	Bids      []PriceLevel `json:"bids"`
	Asks      []PriceLevel `json:"asks"`
	MidPrice  float64      `json:"midPx"`
	Spread    float64      `json:"spread"`
	SpreadBps float64      `json:"spreadBps"`
	BidRatio  float64      `json:"bidRatio"`
	Timestamp int64        `json:"ts"`
}

type Ticker struct {
	InstID          string    `json:"instId"`
	InstType        InstType  `json:"instType"`
	BaseCcy         string    `json:"baseCcy"`
	QuoteCcy        string    `json:"quoteCcy"`
	Name            string    `json:"name"`
	Sector          string    `json:"sector"`
	Last            float64   `json:"last"`
	Open24h         float64   `json:"open24h"`
	High24h         float64   `json:"high24h"`
	Low24h          float64   `json:"low24h"`
	Vol24h          float64   `json:"vol24h"`
	VolCcy24h       float64   `json:"volCcy24h"`
	Change24h       float64   `json:"change24h"`
	ChangePct24h    float64   `json:"changePct24h"`
	BidPx           float64   `json:"bidPx"`
	AskPx           float64   `json:"askPx"`
	MarkPx          float64   `json:"markPx"`
	IndexPx         float64   `json:"indexPx"`
	FundingRate     float64   `json:"fundingRate"`
	NextFundingTime int64     `json:"nextFundingTime"`
	OpenInterest    float64   `json:"openInterest"`
	LongShortRatio  float64   `json:"longShortRatio"`
	MaxLeverage     int       `json:"lever"`
	IsHot           bool      `json:"isHot"`
	IsNew           bool      `json:"isNew"`
	PriceDec        int       `json:"priceDec"`
	SizeDec         int       `json:"sizeDec"`
	Sparkline       []float64 `json:"sparkline"`
	Timestamp       int64     `json:"ts"`
}

type Candle struct {
	Time   int64   `json:"ts"` // unix seconds for TradingView Lightweight Charts
	Open   float64 `json:"o"`
	High   float64 `json:"h"`
	Low    float64 `json:"l"`
	Close  float64 `json:"c"`
	Volume float64 `json:"vol"`
}

type Position struct {
	PosID           string     `json:"posId"`
	UserID          string     `json:"userId"`
	IsDemo          bool       `json:"isDemo"`
	InstID          string     `json:"instId"`
	InstType        InstType   `json:"instType"`
	PosSide         PosSide    `json:"posSide"`
	MarginMode      MarginMode `json:"mgnMode"`
	Size            float64    `json:"pos"`
	AvgPrice        float64    `json:"avgPx"`
	MarkPrice       float64    `json:"markPx"`
	LiqPrice        float64    `json:"liqPx"`
	Leverage        float64    `json:"lever"`
	Margin          float64    `json:"margin"`
	UnrealizedPnL   float64    `json:"upl"`
	UnrealizedRatio float64    `json:"uplRatio"`
	RealizedPnL     float64    `json:"realizedPnl"`
	MaintMarginRate float64    `json:"mmr"`
	MarginRatio     float64    `json:"mgnRatio"`
	ADLScore        int        `json:"adl"` // 1..5 lights
	TakeProfitPrice float64    `json:"tpTriggerPx,omitempty"`
	StopLossPrice   float64    `json:"slTriggerPx,omitempty"`
	FundingFeeAcc   float64    `json:"fundingFee"`
	UpdatedAt       int64      `json:"uTime"`
}

type OptionContract struct {
	InstID      string  `json:"instId"`
	Underlying  string  `json:"uly"`
	Expiry      string  `json:"expiry"`
	ExpiryTS    int64   `json:"expTime"`
	Strike      float64 `json:"strike"`
	OptionType  string  `json:"optType"` // "C" or "P"
	MarkPrice   float64 `json:"markPx"`
	BidPrice    float64 `json:"bidPx"`
	AskPrice    float64 `json:"askPx"`
	IV          float64 `json:"iv"`
	Delta       float64 `json:"delta"`
	Gamma       float64 `json:"gamma"`
	Theta       float64 `json:"theta"`
	Vega        float64 `json:"vega"`
	OpenInt     float64 `json:"oi"`
	Vol24h      float64 `json:"vol24h"`
	SpotPrice   float64 `json:"spotPx"`
	Intrinsic   float64 `json:"intrinsic"`
	TimeValue   float64 `json:"timeValue"`
}

type OptionPosition struct {
	ID            string  `json:"id"`
	UserID        string  `json:"userId"`
	IsDemo        bool    `json:"isDemo"`
	InstID        string  `json:"instId"`
	Underlying    string  `json:"uly"`
	Strike        float64 `json:"strike"`
	Expiry        string  `json:"expiry"`
	OptionType    string  `json:"optType"`
	Side          Side    `json:"side"`
	Contracts     float64 `json:"contracts"`
	EntryPrice    float64 `json:"entryPx"`
	MarkPrice     float64 `json:"markPx"`
	Margin        float64 `json:"margin,omitempty"`
	UnrealizedPnL float64 `json:"upl"`
	Delta         float64 `json:"delta"`
	CreatedAt     int64   `json:"cTime"`
}

type Balance struct {
	Currency  string        `json:"ccy"`
	Bucket    AccountBucket `json:"bucket"`
	Available float64       `json:"availBal"`
	Frozen    float64       `json:"frozenBal"`
	Borrowed  float64       `json:"liab"`
	Interest  float64       `json:"interest"`
	EquityUSD float64       `json:"eqUsd"`
	Haircut   float64       `json:"disEqRatio"`
}

type LedgerEntry struct {
	BillID    string        `json:"billId"`
	UserID    string        `json:"userId"`
	IsDemo    bool          `json:"isDemo"`
	Currency  string        `json:"ccy"`
	Bucket    AccountBucket `json:"bucket"`
	Type      string        `json:"type"` // trade, fee, funding, transfer, deposit, withdraw, earn_interest, bot, copy_profit, loan, p2p, convert
	Amount    float64       `json:"balChg"`
	BalAfter  float64       `json:"bal"`
	Fee       float64       `json:"fee"`
	InstID    string        `json:"instId,omitempty"`
	RefID     string        `json:"refId,omitempty"`
	Notes     string        `json:"notes,omitempty"`
	Timestamp int64         `json:"ts"`
}

type DepositWithdrawRecord struct {
	ID            string  `json:"id"`
	UserID        string  `json:"userId"`
	Type          string  `json:"type"` // deposit or withdraw
	Currency      string  `json:"ccy"`
	Chain         string  `json:"chain"`
	Amount        float64 `json:"amt"`
	Fee           float64 `json:"fee"`
	Address       string  `json:"addr"`
	TxHash        string  `json:"txId"`
	State         string  `json:"state"` // confirming, completed, failed
	Confirmations int     `json:"confirmations"`
	ReqConfs      int     `json:"reqConfs"`
	CreatedAt     int64   `json:"ts"`
}

type MerkleProofStep struct {
	Hash     string `json:"hash"`
	Position string `json:"position"` // "left" or "right"
}

type ProofOfReserves struct {
	AuditID          string             `json:"auditId"`
	SnapshotTime     int64              `json:"snapshotTime"`
	MerkleRoot       string             `json:"merkleRoot"`
	TotalUsers       int                `json:"totalUsers"`
	ReserveRatios    map[string]float64 `json:"reserveRatios"`
	ExchangeHoldings map[string]float64 `json:"exchangeHoldings"`
	UserLiabilities  map[string]float64 `json:"userLiabilities"`
	UserLeafHash     string             `json:"userLeafHash"`
	UserAssets       map[string]float64 `json:"userAssets"`
	MerklePath       []MerkleProofStep  `json:"merklePath"`
	Verified         bool               `json:"verified"`
}

type BotType string

const (
	BotSpotGrid       BotType = "spot_grid"
	BotFuturesGrid    BotType = "futures_grid"
	BotSpotDCA        BotType = "spot_dca"
	BotFuturesDCA     BotType = "futures_dca"
	BotRecurringBuy   BotType = "recurring_buy"
	BotSmartPortfolio BotType = "smart_portfolio"
	BotArbitrage      BotType = "arbitrage"
	BotSignal         BotType = "signal"
)

type BotFill struct {
	FillID    string  `json:"fillId"`
	Side      Side    `json:"side"`
	Price     float64 `json:"px"`
	Size      float64 `json:"sz"`
	Profit    float64 `json:"profit"`
	Timestamp int64   `json:"ts"`
}

type TWAPJob struct {
	TwapID          string     `json:"twapId"`
	UserID          string     `json:"userId"`
	IsDemo          bool       `json:"isDemo"`
	InstID          string     `json:"instId"`
	Side            Side       `json:"side"`
	PosSide         PosSide    `json:"posSide"`
	MarginMode      MarginMode `json:"tdMode"`
	Leverage        float64    `json:"lever"`
	TotalSize       float64    `json:"totalSz"`
	FilledSize      float64    `json:"filledSz"`
	Slices          int        `json:"slices"`
	CompletedSlices int        `json:"completedSlices"`
	IntervalSec     int        `json:"intervalSec"`
	AvgPrice        float64    `json:"avgPx"`
	State           string     `json:"state"` // running, completed, canceled
	CreatedAt       int64      `json:"cTime"`
	UpdatedAt       int64      `json:"uTime"`
}

type TradingBot struct {
	BotID          string             `json:"botId"`
	UserID         string             `json:"userId"`
	IsDemo         bool               `json:"isDemo"`
	Type           BotType            `json:"type"`
	Name           string             `json:"name"`
	InstID         string             `json:"instId"`
	Direction      string             `json:"direction"` // long, short, neutral
	State          string             `json:"state"`     // running, stopped
	Investment     float64            `json:"investment"`
	Leverage       float64            `json:"leverage"`
	LowerPrice     float64            `json:"lowerPx"`
	UpperPrice     float64            `json:"upperPx"`
	GridCount      int                `json:"gridCount"`
	GridMode       string             `json:"gridMode"` // arithmetic, geometric
	GridLevels     []float64          `json:"gridLevels,omitempty"`
	Fills          []BotFill          `json:"fills,omitempty"`
	TriggerPrice   float64            `json:"triggerPx,omitempty"`
	StopLoss       float64            `json:"slPx,omitempty"`
	TakeProfit     float64            `json:"tpPx,omitempty"`
	EntryPrice     float64            `json:"entryPx"`
	CurrentPrice   float64            `json:"currentPx"`
	RealizedPnL    float64            `json:"realizedPnl"`
	UnrealizedPnL  float64            `json:"unrealizedPnl"`
	TotalPnL       float64            `json:"totalPnl"`
	ROI            float64            `json:"roi"`
	AnnualizedAPR  float64            `json:"apr"`
	MatchedTrades  int                `json:"matchedTrades"`
	Allocations    map[string]float64 `json:"allocations,omitempty"` // Smart Portfolio
	IntervalSec    int                `json:"intervalSec,omitempty"` // Recurring buy
	Copies         int                `json:"copies"`
	CreatedAt      int64              `json:"cTime"`
	UpdatedAt      int64              `json:"uTime"`
}

type LeadTrader struct {
	TraderID      string    `json:"traderId"`
	Nickname      string    `json:"nickname"`
	Avatar        string    `json:"avatar"`
	Badge         string    `json:"badge"`
	Bio           string    `json:"bio"`
	ROI30d        float64   `json:"roi30d"`
	PnL30d        float64   `json:"pnl30d"`
	WinRate       float64   `json:"winRate"`
	MaxDrawdown   float64   `json:"maxDrawdown"`
	SharpeRatio   float64   `json:"sharpeRatio"`
	AUM           float64   `json:"aum"`
	Followers     int       `json:"followers"`
	MaxFollowers  int       `json:"maxFollowers"`
	ProfitShare   float64   `json:"profitShare"` // e.g. 0.10 = 10%
	TradingDays   int       `json:"tradingDays"`
	MainPairs     []string  `json:"mainPairs"`
	EquityCurve   []float64 `json:"equityCurve"`
	OpenPositions []Position `json:"openPositions"`
}

type CopyRelation struct {
	CopyID        string  `json:"copyId"`
	UserID        string  `json:"userId"`
	IsDemo        bool    `json:"isDemo"`
	TraderID      string  `json:"traderId"`
	TraderName    string  `json:"traderName"`
	Mode          string  `json:"mode"` // fixed_amount, ratio
	AmountPerOrd  float64 `json:"amountPerOrd"`
	MaxTotalAmt   float64 `json:"maxTotalAmt"`
	StopLossPct   float64 `json:"slPct"`
	TakeProfitPct float64 `json:"tpPct"`
	Invested      float64 `json:"invested"`
	CurrentPnL    float64 `json:"pnl"`
	ROI           float64 `json:"roi"`
	CopiedTrades  int     `json:"copiedTrades"`
	ProfitShared  float64 `json:"profitShared"`
	State         string  `json:"state"` // active, stopped
	CreatedAt     int64   `json:"cTime"`
}

type EarnProduct struct {
	ProductID     string  `json:"productId"`
	Category      string  `json:"category"` // simple_flexible, simple_fixed, onchain_staking, dual_invest, shark_fin, jumpstart
	Currency      string  `json:"ccy"`
	Name          string  `json:"name"`
	APR           float64 `json:"apr"`
	MaxAPR        float64 `json:"maxApr,omitempty"`
	TermDays      int     `json:"termDays"` // 0 = flexible
	MinAmount     float64 `json:"minAmt"`
	TargetPrice   float64 `json:"targetPx,omitempty"`   // Dual Investment
	Direction     string  `json:"direction,omitempty"`  // buy_low / sell_high / bullish / bearish
	RangeLow      float64 `json:"rangeLow,omitempty"`   // Shark Fin
	RangeHigh     float64 `json:"rangeHigh,omitempty"`  // Shark Fin
	RewardCcy     string  `json:"rewardCcy,omitempty"`  // Jumpstart
	TotalStaked   float64 `json:"totalStaked"`
	RiskLevel     string  `json:"riskLevel"`
	Tag           string  `json:"tag"`
}

type EarnSubscription struct {
	SubID         string  `json:"subId"`
	UserID        string  `json:"userId"`
	IsDemo        bool    `json:"isDemo"`
	ProductID     string  `json:"productId"`
	Category      string  `json:"category"`
	Currency      string  `json:"ccy"`
	ProductName   string  `json:"productName"`
	Principal     float64 `json:"principal"`
	APR           float64 `json:"apr"`
	AccruedYield  float64 `json:"accruedYield"`
	RewardCcy     string  `json:"rewardCcy"`
	TermDays      int     `json:"termDays"`
	MaturityTime  int64   `json:"maturityTime,omitempty"`
	State         string  `json:"state"` // earning, redeemed
	CreatedAt     int64   `json:"cTime"`
	LastAccrualAt int64   `json:"lastAccrualAt"`
}

type LoanPosition struct {
	LoanID          string  `json:"loanId"`
	UserID          string  `json:"userId"`
	IsDemo          bool    `json:"isDemo"`
	BorrowCcy       string  `json:"borrowCcy"`
	BorrowAmount    float64 `json:"borrowAmt"`
	CollateralCcy   string  `json:"collateralCcy"`
	CollateralAmt   float64 `json:"collateralAmt"`
	AnnualRate      float64 `json:"annualRate"`
	AccruedInterest float64 `json:"accruedInterest"`
	CurrentLTV      float64 `json:"currentLtv"`
	InitialLTV      float64 `json:"initialLtv"`
	MarginCallLTV   float64 `json:"marginCallLtv"`
	LiquidationLTV  float64 `json:"liquidationLtv"`
	State           string  `json:"state"` // active, repaid, liquidated
	CreatedAt       int64   `json:"cTime"`
}

type P2PAd struct {
	AdID           string   `json:"adId"`
	MerchantName   string   `json:"merchantName"`
	Verified       bool     `json:"verified"`
	Orders30d      int      `json:"orders30d"`
	CompletionRate float64  `json:"completionRate"`
	AvgReleaseMin  int      `json:"avgReleaseMin"`
	Side           string   `json:"side"` // merchant sells (user buys) or merchant buys (user sells)
	CryptoCcy      string   `json:"cryptoCcy"`
	FiatCcy        string   `json:"fiatCcy"`
	Price          float64  `json:"price"`
	Available      float64  `json:"available"`
	MinLimit       float64  `json:"minLimit"`
	MaxLimit       float64  `json:"maxLimit"`
	PaymentMethods []string `json:"paymentMethods"`
	Terms          string   `json:"terms"`
}

type P2PChatMessage struct {
	ID        string `json:"id"`
	Sender    string `json:"sender"` // user, merchant, system
	Content   string `json:"content"`
	Timestamp int64  `json:"ts"`
}

type P2POrder struct {
	OrderID       string           `json:"orderId"`
	AdID          string           `json:"adId"`
	UserID        string           `json:"userId"`
	MerchantName  string           `json:"merchantName"`
	Side          string           `json:"side"` // user side: buy or sell
	CryptoCcy     string           `json:"cryptoCcy"`
	FiatCcy       string           `json:"fiatCcy"`
	Price         float64          `json:"price"`
	CryptoAmount  float64          `json:"cryptoAmt"`
	FiatAmount    float64          `json:"fiatAmt"`
	PaymentMethod string           `json:"paymentMethod"`
	State         string           `json:"state"` // unpaid, paid, completed, canceled, appealed
	EscrowLocked  bool             `json:"escrowLocked"`
	Messages      []P2PChatMessage `json:"messages"`
	ExpiresAt     int64            `json:"expiresAt"`
	CreatedAt     int64            `json:"cTime"`
	UpdatedAt     int64            `json:"uTime"`
}

type ConvertQuote struct {
	QuoteID   string  `json:"quoteId"`
	FromCcy   string  `json:"fromCcy"`
	ToCcy     string  `json:"toCcy"`
	FromAmt   float64 `json:"fromAmt"`
	ToAmt     float64 `json:"toAmt"`
	Rate      float64 `json:"rate"`
	InverseRt float64 `json:"inverseRate"`
	Fee       float64 `json:"fee"`
	ExpiresAt int64   `json:"expiresAt"`
}

type ConvertRecord struct {
	ID        string  `json:"id"`
	UserID    string  `json:"userId"`
	IsDemo    bool    `json:"isDemo"`
	FromCcy   string  `json:"fromCcy"`
	ToCcy     string  `json:"toCcy"`
	FromAmt   float64 `json:"fromAmt"`
	ToAmt     float64 `json:"toAmt"`
	Rate      float64 `json:"rate"`
	Timestamp int64   `json:"ts"`
}

type APIKey struct {
	KeyID       string   `json:"keyId"`
	UserID      string   `json:"userId"`
	Label       string   `json:"label"`
	APIKey      string   `json:"apiKey"`
	SecretMask  string   `json:"secretMask"`
	SecretPlain string   `json:"secretPlain,omitempty"` // shown only at creation
	Passphrase  string   `json:"-"`
	Permissions []string `json:"permissions"` // read, trade, withdraw
	IPWhitelist []string `json:"ipWhitelist"`
	CreatedAt   int64    `json:"cTime"`
}

type SubAccount struct {
	SubID     string  `json:"subId"`
	UserID    string  `json:"userId"`
	Label     string  `json:"label"`
	Type      string  `json:"type"` // standard, managed
	Frozen    bool    `json:"frozen"`
	EquityUSD float64 `json:"eqUsd"`
	CreatedAt int64   `json:"cTime"`
}

type SecurityLog struct {
	ID        string `json:"id"`
	Action    string `json:"action"`
	IP        string `json:"ip"`
	Device    string `json:"device"`
	Location  string `json:"location"`
	Status    string `json:"status"`
	Timestamp int64  `json:"ts"`
}

type User struct {
	UserID           string        `json:"uid"`
	Email            string        `json:"email"`
	Nickname         string        `json:"nickname"`
	PasswordHash     string        `json:"-"`
	AccountMode      AccountMode   `json:"acctLv"`
	KYCLvl           int           `json:"kycLv"` // 0, 1, 2, 3
	VIPLvl           int           `json:"vipLv"` // 0..8
	Volume30dUSD     float64       `json:"vol30dUsd"`
	TOTPEnabled      bool          `json:"totpEnabled"`
	TOTPSecret       string        `json:"totpSecret,omitempty"`
	AntiPhishingCode string        `json:"antiPhishingCode"`
	ReferralCode     string        `json:"referralCode"`
	ReferralEarnings float64       `json:"referralEarnings"`
	InvitedCount     int           `json:"invitedCount"`
	Favorites        []string      `json:"favorites"`
	SecurityLogs     []SecurityLog `json:"securityLogs"`
	CreatedAt        int64         `json:"cTime"`
}

type NewsItem struct {
	ID        string   `json:"id"`
	Category  string   `json:"category"` // flash, whale, analysis, listing, announcement
	Title     string   `json:"title"`
	Summary   string   `json:"summary"`
	URL       string   `json:"url,omitempty"`
	Sentiment string   `json:"sentiment"` // bullish, bearish, neutral
	Coins     []string `json:"coins"`
	Source    string   `json:"source"`
	Timestamp int64    `json:"ts"`
}

type FundingHistoryPoint struct {
	InstID       string  `json:"instId"`
	FundingRate  float64 `json:"fundingRate"`
	RealizedRate float64 `json:"realizedRate"`
	Timestamp    int64   `json:"ts"`
}

type LongShortPoint struct {
	Timestamp int64   `json:"ts"`
	Ratio     float64 `json:"ratio"`
}

type FearGreedPoint struct {
	Value          int    `json:"value"`
	Classification string `json:"classification"`
	Timestamp      int64  `json:"ts"`
}

type EventContract struct {
	ContractID  string  `json:"contractId"`
	UserID      string  `json:"userId"`
	IsDemo      bool    `json:"isDemo"`
	InstID      string  `json:"instId"`
	Direction   string  `json:"direction"` // "up" or "down"
	DurationSec int     `json:"durationSec"`
	Stake       float64 `json:"stake"`
	PayoutRate  float64 `json:"payoutRate"` // e.g. 1.80
	EntryPrice  float64 `json:"entryPx"`
	SettlePrice float64 `json:"settlePx,omitempty"`
	Payout      float64 `json:"payout"`
	State       string  `json:"state"` // active, won, lost, tie
	CreatedAt   int64   `json:"cTime"`
	ExpiresAt   int64   `json:"expTime"`
}

type PriceAlert struct {
	AlertID     string  `json:"alertId"`
	UserID      string  `json:"userId"`
	InstID      string  `json:"instId"`
	TargetPrice float64 `json:"targetPx"`
	Direction   string  `json:"direction"` // "gte" or "lte"
	Note        string  `json:"note,omitempty"`
	Triggered   bool    `json:"triggered"`
	TriggeredAt int64   `json:"triggeredAt,omitempty"`
	CreatedAt   int64   `json:"cTime"`
}

type MarginBorrowRecord struct {
	LoanID    string  `json:"loanId"`
	UserID    string  `json:"userId"`
	IsDemo    bool    `json:"isDemo"`
	Currency  string  `json:"ccy"`
	Principal float64 `json:"principal"`
	Interest  float64 `json:"interest"`
	HourlyRt  float64 `json:"hourlyRate"`
	State     string  `json:"state"` // active, repaid
	CreatedAt int64   `json:"cTime"`
}

func NowMs() int64 {
	return time.Now().UnixMilli()
}
