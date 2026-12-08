export type InstType = 'SPOT' | 'MARGIN' | 'SWAP' | 'FUTURES' | 'OPTION' | 'PREMARKET'
export type PageKey =
  | 'home'
  | 'markets'
  | 'trade'
  | 'options'
  | 'events'
  | 'convert'
  | 'bots'
  | 'copy'
  | 'earn'
  | 'p2p'
  | 'assets'
  | 'account'

export interface Ticker {
  instId: string
  instType: InstType
  baseCcy: string
  quoteCcy: string
  name: string
  sector: string
  last: number
  open24h: number
  high24h: number
  low24h: number
  vol24h: number
  volCcy24h: number
  change24h: number
  changePct24h: number
  bidPx: number
  askPx: number
  markPx: number
  indexPx: number
  fundingRate: number
  nextFundingTime: number
  openInterest: number
  longShortRatio: number
  lever: number
  isHot: boolean
  isNew: boolean
  priceDec: number
  sizeDec: number
  sparkline?: number[]
  ts: number
}

export interface PriceLevel {
  px: number
  sz: number
  total: number
  count: number
}

export interface OrderBookSnapshot {
  instId: string
  bids: PriceLevel[]
  asks: PriceLevel[]
  midPx: number
  spread: number
  spreadBps: number
  bidRatio: number
  ts: number
}

export interface TradeItem {
  tradeId: string
  instId: string
  px: number
  sz: number
  side: 'buy' | 'sell'
  ts: number
}

export interface Candle {
  ts: number
  o: number
  h: number
  l: number
  c: number
  vol: number
}

export interface Order {
  ordId: string
  instId: string
  instType: InstType
  side: 'buy' | 'sell'
  posSide: 'net' | 'long' | 'short'
  tdMode: 'cash' | 'cross' | 'isolated'
  ordType: string
  px: number
  sz: number
  accFillSz: number
  avgPx: number
  fee: number
  feeCcy: string
  lever: number
  reduceOnly: boolean
  state: string
  triggerPx?: number
  tpTriggerPx?: number
  slTriggerPx?: number
  cTime: number
  uTime: number
}

export interface Position {
  posId: string
  instId: string
  instType: InstType
  posSide: 'long' | 'short'
  mgnMode: 'cross' | 'isolated'
  pos: number
  avgPx: number
  markPx: number
  liqPx: number
  lever: number
  margin: number
  upl: number
  uplRatio: number
  realizedPnl: number
  mmr: number
  mgnRatio: number
  adl: number
  tpTriggerPx?: number
  slTriggerPx?: number
  uTime: number
}

export interface OptionContract {
  instId: string
  uly: string
  expiry: string
  expTime: number
  strike: number
  optType: 'C' | 'P'
  markPx: number
  bidPx: number
  askPx: number
  iv: number
  delta: number
  gamma: number
  theta: number
  vega: number
  oi: number
  vol24h: number
  spotPx: number
  intrinsic: number
  timeValue: number
}

export interface OptionPosition {
  id: string
  instId: string
  uly: string
  strike: number
  expiry: string
  optType: 'C' | 'P'
  side: 'buy' | 'sell'
  contracts: number
  entryPx: number
  markPx: number
  upl: number
  delta: number
  cTime: number
}

export interface Balance {
  ccy: string
  bucket: 'funding' | 'trading' | 'earn'
  availBal: number
  frozenBal: number
  liab: number
  eqUsd: number
  disEqRatio: number
}

export interface AccountOverview {
  totalEqUsd: number
  totalEqBtc: number
  fundingEqUsd: number
  tradingEqUsd: number
  earnEqUsd: number
  adjEqUsd: number
  todayPnlUsd: number
  todayPnlPct: number
  equityCurve?: number[]
  balances: Balance[]
}

export interface LedgerBill {
  billId: string
  ccy: string
  bucket: string
  type: string
  balChg: number
  bal: number
  fee: number
  instId?: string
  refId?: string
  notes?: string
  ts: number
}

export interface DepositWithdrawRecord {
  id: string
  type: 'deposit' | 'withdraw'
  ccy: string
  chain: string
  amt: number
  fee: number
  addr: string
  txId: string
  state: string
  confirmations: number
  reqConfs: number
  ts: number
}

export interface ProofOfReserves {
  auditId: string
  snapshotTime: number
  merkleRoot: string
  totalUsers: number
  reserveRatios: Record<string, number>
  exchangeHoldings: Record<string, number>
  userLiabilities: Record<string, number>
  userLeafHash: string
  userAssets: Record<string, number>
  merklePath: { hash: string; position: 'left' | 'right' }[]
  verified: boolean
}

export interface BotFill {
  fillId: string
  side: 'buy' | 'sell'
  px: number
  sz: number
  profit: number
  ts: number
}

export interface TWAPJob {
  twapId: string
  instId: string
  side: 'buy' | 'sell'
  posSide: string
  tdMode: string
  lever: number
  totalSz: number
  filledSz: number
  slices: number
  completedSlices: number
  intervalSec: number
  avgPx: number
  state: 'running' | 'completed' | 'canceled'
  cTime: number
  uTime: number
}

export interface TradingBot {
  botId: string
  type: string
  name: string
  instId: string
  direction: string
  state: 'running' | 'stopped'
  investment: number
  leverage: number
  lowerPx: number
  upperPx: number
  gridCount: number
  gridMode: string
  gridLevels?: number[]
  fills?: BotFill[]
  entryPx: number
  currentPx: number
  realizedPnl: number
  unrealizedPnl: number
  totalPnl: number
  roi: number
  apr: number
  matchedTrades: number
  allocations?: Record<string, number>
  copies: number
  cTime: number
}

export interface LeadTrader {
  traderId: string
  nickname: string
  avatar: string
  badge: string
  bio: string
  roi30d: number
  pnl30d: number
  winRate: number
  maxDrawdown: number
  sharpeRatio: number
  aum: number
  followers: number
  maxFollowers: number
  profitShare: number
  tradingDays: number
  mainPairs: string[]
  equityCurve: number[]
  openPositions: Position[]
}

export interface CopyRelation {
  copyId: string
  traderId: string
  traderName: string
  mode: string
  amountPerOrd: number
  maxTotalAmt: number
  slPct: number
  tpPct: number
  invested: number
  pnl: number
  roi: number
  copiedTrades: number
  profitShared: number
  state: 'active' | 'stopped'
  cTime: number
}

export interface EarnProduct {
  productId: string
  category: string
  ccy: string
  name: string
  apr: number
  maxApr?: number
  termDays: number
  minAmt: number
  targetPx?: number
  direction?: string
  rangeLow?: number
  rangeHigh?: number
  rewardCcy?: string
  totalStaked: number
  riskLevel: string
  tag: string
}

export interface EarnSubscription {
  subId: string
  productId: string
  category: string
  ccy: string
  productName: string
  principal: number
  apr: number
  accruedYield: number
  rewardCcy: string
  termDays: number
  maturityTime?: number
  state: 'earning' | 'redeemed'
  cTime: number
}

export interface LoanPosition {
  loanId: string
  borrowCcy: string
  borrowAmt: number
  collateralCcy: string
  collateralAmt: number
  annualRate: number
  accruedInterest: number
  currentLtv: number
  initialLtv: number
  marginCallLtv: number
  liquidationLtv: number
  state: string
  cTime: number
}

export interface P2PAd {
  adId: string
  merchantName: string
  verified: boolean
  orders30d: number
  completionRate: number
  avgReleaseMin: number
  side: 'buy' | 'sell'
  cryptoCcy: string
  fiatCcy: string
  price: number
  available: number
  minLimit: number
  maxLimit: number
  paymentMethods: string[]
  terms: string
}

export interface P2POrder {
  orderId: string
  adId: string
  merchantName: string
  side: 'buy' | 'sell'
  cryptoCcy: string
  fiatCcy: string
  price: number
  cryptoAmt: number
  fiatAmt: number
  paymentMethod: string
  state: string
  escrowLocked: boolean
  messages: { id: string; sender: string; content: string; ts: number }[]
  expiresAt: number
  cTime: number
}

export interface ConvertQuote {
  quoteId: string
  fromCcy: string
  toCcy: string
  fromAmt: number
  toAmt: number
  rate: number
  inverseRate: number
  fee: number
  expiresAt: number
}

export interface ConvertRecord {
  id: string
  fromCcy: string
  toCcy: string
  fromAmt: number
  toAmt: number
  rate: number
  ts: number
}

export interface UserProfile {
  uid: string
  email: string
  nickname: string
  acctLv: 'spot' | 'single_ccy' | 'multi_ccy' | 'portfolio'
  kycLv: number
  vipLv: number
  vol30dUsd: number
  totpEnabled: boolean
  totpSecret?: string
  antiPhishingCode: string
  referralCode: string
  referralEarnings: number
  invitedCount: number
  favorites: string[]
  securityLogs: { id: string; action: string; ip: string; device: string; location: string; status: string; ts: number }[]
  cTime: number
}

export interface APIKeyItem {
  keyId: string
  label: string
  apiKey: string
  secretMask: string
  secretPlain?: string
  permissions: string[]
  ipWhitelist?: string[]
  cTime: number
}

export interface SubAccountItem {
  subId: string
  label: string
  type: string
  frozen: boolean
  eqUsd: number
  cTime: number
}

export interface NewsItem {
  id: string
  category: string
  title: string
  summary: string
  url?: string
  sentiment: 'bullish' | 'bearish' | 'neutral'
  coins: string[]
  source: string
  ts: number
}

export interface FundingHistoryPoint {
  instId: string
  fundingRate: number
  realizedRate: number
  ts: number
}

export interface LongShortPoint {
  ts: number
  ratio: number
}

export interface FearGreedPoint {
  value: number
  classification: string
  ts: number
}

export interface EventContract {
  contractId: string
  instId: string
  direction: 'up' | 'down'
  durationSec: number
  stake: number
  payoutRate: number
  entryPx: number
  settlePx?: number
  payout: number
  state: 'active' | 'won' | 'lost' | 'tie'
  cTime: number
  expTime: number
}

export interface PriceAlert {
  alertId: string
  instId: string
  targetPx: number
  direction: 'gte' | 'lte'
  note?: string
  triggered: boolean
  triggeredAt?: number
  cTime: number
}

export interface MarginBorrowRecord {
  loanId: string
  ccy: string
  principal: number
  interest: number
  hourlyRate: number
  state: 'active' | 'repaid'
  cTime: number
}

export interface VIPTier {
  level: number
  name: string
  minVol30d: number
  minOkb: number
  spotMaker: number
  spotTaker: number
  futuresMaker: number
  futuresTaker: number
  withdrawCap: string
}

export interface ChainNetwork {
  chain: string
  displayName: string
  fee: number
  minDeposit: number
  minWithdraw: number
  confirmations: number
  estMinutes: number
}
