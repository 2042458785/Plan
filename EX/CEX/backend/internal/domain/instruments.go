package domain

import "time"

// CollateralHaircuts mirrors OKX Multi-Currency Margin collateral discount rates.
var CollateralHaircuts = map[string]float64{
	"USDT": 1.00,
	"USDC": 1.00,
	"USDG": 1.00,
	"BTC":  0.98,
	"ETH":  0.97,
	"SOL":  0.93,
	"OKB":  0.92,
	"BNB":  0.92,
	"XRP":  0.90,
	"TON":  0.88,
	"SUI":  0.85,
	"DOGE": 0.85,
	"ADA":  0.85,
	"AVAX": 0.85,
	"LINK": 0.88,
	"ARB":  0.82,
	"OP":   0.82,
	"NEAR": 0.82,
	"AAVE": 0.85,
	"PEPE": 0.70,
	"WIF":  0.70,
}

type VIPTier struct {
	Level       int     `json:"level"`
	Name        string  `json:"name"`
	MinVol30d   float64 `json:"minVol30d"`
	MinOKB      float64 `json:"minOkb"`
	SpotMaker   float64 `json:"spotMaker"`
	SpotTaker   float64 `json:"spotTaker"`
	FuturesMaker float64 `json:"futuresMaker"`
	FuturesTaker float64 `json:"futuresTaker"`
	WithdrawCap string  `json:"withdrawCap"`
}

var VIPTiers = []VIPTier{
	{Level: 0, Name: "Lv1", MinVol30d: 0, MinOKB: 0, SpotMaker: 0.0008, SpotTaker: 0.0010, FuturesMaker: 0.0002, FuturesTaker: 0.0005, WithdrawCap: "10,000,000 USDT"},
	{Level: 1, Name: "VIP1", MinVol30d: 5_000_000, MinOKB: 500, SpotMaker: 0.0006, SpotTaker: 0.0008, FuturesMaker: 0.00015, FuturesTaker: 0.0004, WithdrawCap: "20,000,000 USDT"},
	{Level: 2, Name: "VIP2", MinVol30d: 10_000_000, MinOKB: 1000, SpotMaker: 0.0004, SpotTaker: 0.0007, FuturesMaker: 0.00012, FuturesTaker: 0.00035, WithdrawCap: "30,000,000 USDT"},
	{Level: 3, Name: "VIP3", MinVol30d: 20_000_000, MinOKB: 2000, SpotMaker: 0.0002, SpotTaker: 0.0006, FuturesMaker: 0.0001, FuturesTaker: 0.0003, WithdrawCap: "40,000,000 USDT"},
	{Level: 4, Name: "VIP4", MinVol30d: 100_000_000, MinOKB: 5000, SpotMaker: 0.0000, SpotTaker: 0.0005, FuturesMaker: 0.00005, FuturesTaker: 0.00025, WithdrawCap: "50,000,000 USDT"},
	{Level: 5, Name: "VIP5", MinVol30d: 200_000_000, MinOKB: 10000, SpotMaker: -0.00005, SpotTaker: 0.0004, FuturesMaker: 0.0000, FuturesTaker: 0.0002, WithdrawCap: "80,000,000 USDT"},
}

type ChainNetwork struct {
	Chain        string  `json:"chain"`
	DisplayName  string  `json:"displayName"`
	Fee          float64 `json:"fee"`
	MinDeposit   float64 `json:"minDeposit"`
	MinWithdraw  float64 `json:"minWithdraw"`
	Confirmations int    `json:"confirmations"`
	EstMinutes   int     `json:"estMinutes"`
}

var SupportedChains = map[string][]ChainNetwork{
	"USDT": {
		{Chain: "TRC20", DisplayName: "USDT-TRC20 (Tron)", Fee: 1.0, MinDeposit: 1, MinWithdraw: 2, Confirmations: 20, EstMinutes: 2},
		{Chain: "ERC20", DisplayName: "USDT-ERC20 (Ethereum)", Fee: 4.5, MinDeposit: 10, MinWithdraw: 10, Confirmations: 12, EstMinutes: 5},
		{Chain: "Arbitrum", DisplayName: "USDT-Arbitrum One", Fee: 0.2, MinDeposit: 1, MinWithdraw: 1, Confirmations: 40, EstMinutes: 1},
		{Chain: "Optimism", DisplayName: "USDT-Optimism", Fee: 0.2, MinDeposit: 1, MinWithdraw: 1, Confirmations: 30, EstMinutes: 1},
		{Chain: "SOL", DisplayName: "USDT-Solana", Fee: 0.5, MinDeposit: 1, MinWithdraw: 2, Confirmations: 32, EstMinutes: 1},
		{Chain: "TON", DisplayName: "USDT-TON", Fee: 0.1, MinDeposit: 1, MinWithdraw: 1, Confirmations: 10, EstMinutes: 1},
	},
	"BTC": {
		{Chain: "Bitcoin", DisplayName: "BTC-Bitcoin", Fee: 0.00015, MinDeposit: 0.0001, MinWithdraw: 0.0005, Confirmations: 2, EstMinutes: 20},
		{Chain: "Lightning", DisplayName: "BTC-Lightning Network", Fee: 0.000005, MinDeposit: 0.00001, MinWithdraw: 0.00005, Confirmations: 1, EstMinutes: 1},
	},
	"ETH": {
		{Chain: "ERC20", DisplayName: "ETH-Ethereum", Fee: 0.0012, MinDeposit: 0.001, MinWithdraw: 0.005, Confirmations: 12, EstMinutes: 4},
		{Chain: "Arbitrum", DisplayName: "ETH-Arbitrum One", Fee: 0.0001, MinDeposit: 0.0005, MinWithdraw: 0.001, Confirmations: 40, EstMinutes: 1},
		{Chain: "Base", DisplayName: "ETH-Base", Fee: 0.00008, MinDeposit: 0.0005, MinWithdraw: 0.001, Confirmations: 30, EstMinutes: 1},
	},
	"SOL": {
		{Chain: "SOL", DisplayName: "SOL-Solana", Fee: 0.008, MinDeposit: 0.01, MinWithdraw: 0.05, Confirmations: 32, EstMinutes: 1},
	},
	"OKB": {
		{Chain: "XLayer", DisplayName: "OKB-X Layer", Fee: 0.001, MinDeposit: 0.01, MinWithdraw: 0.1, Confirmations: 16, EstMinutes: 1},
		{Chain: "ERC20", DisplayName: "OKB-Ethereum", Fee: 0.08, MinDeposit: 0.1, MinWithdraw: 0.5, Confirmations: 12, EstMinutes: 4},
	},
}

func DefaultInstruments() []Instrument {
	q4Expiry := time.Now().AddDate(0, 0, 17).UnixMilli()
	return []Instrument{
		// ===== SPOT (18 Major Pairs) =====
		{InstID: "BTC-USDT", InstType: InstSpot, BaseCcy: "BTC", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "Bitcoin", Sector: "Layer1", TickSize: 0.1, LotSize: 0.00001, MinSize: 0.00005, MaxLeverage: 10, ContractVal: 1, MaintMarginRt: 0.004, MakerFee: 0.0008, TakerFee: 0.0010, InitPrice: 97420.5, Volatility: 0.00045, IsHot: true, PriceDec: 1, SizeDec: 5},
		{InstID: "ETH-USDT", InstType: InstSpot, BaseCcy: "ETH", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "Ethereum", Sector: "Layer1", TickSize: 0.01, LotSize: 0.0001, MinSize: 0.001, MaxLeverage: 10, ContractVal: 1, MaintMarginRt: 0.005, MakerFee: 0.0008, TakerFee: 0.0010, InitPrice: 3685.40, Volatility: 0.00055, IsHot: true, PriceDec: 2, SizeDec: 4},
		{InstID: "SOL-USDT", InstType: InstSpot, BaseCcy: "SOL", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "Solana", Sector: "Layer1", TickSize: 0.01, LotSize: 0.01, MinSize: 0.05, MaxLeverage: 10, ContractVal: 1, MaintMarginRt: 0.008, MakerFee: 0.0008, TakerFee: 0.0010, InitPrice: 234.80, Volatility: 0.00075, IsHot: true, PriceDec: 2, SizeDec: 2},
		{InstID: "OKB-USDT", InstType: InstSpot, BaseCcy: "OKB", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "OKB", Sector: "Exchange", TickSize: 0.01, LotSize: 0.01, MinSize: 0.1, MaxLeverage: 5, ContractVal: 1, MaintMarginRt: 0.01, MakerFee: 0.0008, TakerFee: 0.0010, InitPrice: 54.65, Volatility: 0.00050, IsHot: true, PriceDec: 2, SizeDec: 2},
		{InstID: "BNB-USDT", InstType: InstSpot, BaseCcy: "BNB", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "BNB", Sector: "Exchange", TickSize: 0.1, LotSize: 0.001, MinSize: 0.01, MaxLeverage: 5, ContractVal: 1, MaintMarginRt: 0.008, MakerFee: 0.0008, TakerFee: 0.0010, InitPrice: 718.4, Volatility: 0.00050, PriceDec: 1, SizeDec: 3},
		{InstID: "XRP-USDT", InstType: InstSpot, BaseCcy: "XRP", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "XRP", Sector: "Payments", TickSize: 0.0001, LotSize: 1, MinSize: 5, MaxLeverage: 10, ContractVal: 1, MaintMarginRt: 0.008, MakerFee: 0.0008, TakerFee: 0.0010, InitPrice: 2.4820, Volatility: 0.00085, IsHot: true, PriceDec: 4, SizeDec: 1},
		{InstID: "DOGE-USDT", InstType: InstSpot, BaseCcy: "DOGE", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "Dogecoin", Sector: "Meme", TickSize: 0.00001, LotSize: 1, MinSize: 10, MaxLeverage: 10, ContractVal: 1, MaintMarginRt: 0.01, MakerFee: 0.0008, TakerFee: 0.0010, InitPrice: 0.42350, Volatility: 0.00095, IsHot: true, PriceDec: 5, SizeDec: 0},
		{InstID: "TON-USDT", InstType: InstSpot, BaseCcy: "TON", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "Toncoin", Sector: "Layer1", TickSize: 0.001, LotSize: 0.1, MinSize: 1, MaxLeverage: 5, ContractVal: 1, MaintMarginRt: 0.01, MakerFee: 0.0008, TakerFee: 0.0010, InitPrice: 6.428, Volatility: 0.00075, PriceDec: 3, SizeDec: 1},
		{InstID: "SUI-USDT", InstType: InstSpot, BaseCcy: "SUI", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "Sui", Sector: "Layer1", TickSize: 0.0001, LotSize: 0.1, MinSize: 1, MaxLeverage: 5, ContractVal: 1, MaintMarginRt: 0.01, MakerFee: 0.0008, TakerFee: 0.0010, InitPrice: 4.1850, Volatility: 0.00090, IsHot: true, IsNew: true, PriceDec: 4, SizeDec: 1},
		{InstID: "ADA-USDT", InstType: InstSpot, BaseCcy: "ADA", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "Cardano", Sector: "Layer1", TickSize: 0.0001, LotSize: 1, MinSize: 5, MaxLeverage: 5, ContractVal: 1, MaintMarginRt: 0.01, MakerFee: 0.0008, TakerFee: 0.0010, InitPrice: 1.1420, Volatility: 0.00075, PriceDec: 4, SizeDec: 1},
		{InstID: "AVAX-USDT", InstType: InstSpot, BaseCcy: "AVAX", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "Avalanche", Sector: "Layer1", TickSize: 0.01, LotSize: 0.01, MinSize: 0.1, MaxLeverage: 5, ContractVal: 1, MaintMarginRt: 0.01, MakerFee: 0.0008, TakerFee: 0.0010, InitPrice: 48.92, Volatility: 0.00080, PriceDec: 2, SizeDec: 2},
		{InstID: "LINK-USDT", InstType: InstSpot, BaseCcy: "LINK", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "Chainlink", Sector: "DeFi", TickSize: 0.001, LotSize: 0.01, MinSize: 0.1, MaxLeverage: 5, ContractVal: 1, MaintMarginRt: 0.01, MakerFee: 0.0008, TakerFee: 0.0010, InitPrice: 24.650, Volatility: 0.00075, PriceDec: 3, SizeDec: 2},
		{InstID: "ARB-USDT", InstType: InstSpot, BaseCcy: "ARB", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "Arbitrum", Sector: "Layer2", TickSize: 0.0001, LotSize: 1, MinSize: 5, MaxLeverage: 5, ContractVal: 1, MaintMarginRt: 0.01, MakerFee: 0.0008, TakerFee: 0.0010, InitPrice: 1.0840, Volatility: 0.00080, PriceDec: 4, SizeDec: 1},
		{InstID: "OP-USDT", InstType: InstSpot, BaseCcy: "OP", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "Optimism", Sector: "Layer2", TickSize: 0.001, LotSize: 0.1, MinSize: 1, MaxLeverage: 5, ContractVal: 1, MaintMarginRt: 0.01, MakerFee: 0.0008, TakerFee: 0.0010, InitPrice: 2.385, Volatility: 0.00080, PriceDec: 3, SizeDec: 1},
		{InstID: "NEAR-USDT", InstType: InstSpot, BaseCcy: "NEAR", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "NEAR Protocol", Sector: "AI", TickSize: 0.001, LotSize: 0.1, MinSize: 1, MaxLeverage: 5, ContractVal: 1, MaintMarginRt: 0.01, MakerFee: 0.0008, TakerFee: 0.0010, InitPrice: 7.420, Volatility: 0.00085, PriceDec: 3, SizeDec: 1},
		{InstID: "AAVE-USDT", InstType: InstSpot, BaseCcy: "AAVE", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "Aave", Sector: "DeFi", TickSize: 0.01, LotSize: 0.001, MinSize: 0.01, MaxLeverage: 5, ContractVal: 1, MaintMarginRt: 0.01, MakerFee: 0.0008, TakerFee: 0.0010, InitPrice: 268.50, Volatility: 0.00075, PriceDec: 2, SizeDec: 3},
		{InstID: "PEPE-USDT", InstType: InstSpot, BaseCcy: "PEPE", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "Pepe", Sector: "Meme", TickSize: 0.00000001, LotSize: 1000, MinSize: 100000, MaxLeverage: 5, ContractVal: 1, MaintMarginRt: 0.015, MakerFee: 0.0008, TakerFee: 0.0010, InitPrice: 0.00002145, Volatility: 0.00120, IsHot: true, PriceDec: 8, SizeDec: 0},
		{InstID: "WIF-USDT", InstType: InstSpot, BaseCcy: "WIF", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "dogwifhat", Sector: "Meme", TickSize: 0.0001, LotSize: 0.1, MinSize: 1, MaxLeverage: 5, ContractVal: 1, MaintMarginRt: 0.015, MakerFee: 0.0008, TakerFee: 0.0010, InitPrice: 3.2640, Volatility: 0.00110, IsNew: true, PriceDec: 4, SizeDec: 1},

		// ===== USDT-M PERPETUAL SWAPS (10 Pairs, up to 125x) =====
		{InstID: "BTC-USDT-SWAP", InstType: InstSwap, BaseCcy: "BTC", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "BTC 永续", Sector: "Layer1", TickSize: 0.1, LotSize: 0.001, MinSize: 0.001, MaxLeverage: 125, ContractVal: 1, MaintMarginRt: 0.004, MakerFee: 0.0002, TakerFee: 0.0005, InitPrice: 97468.2, Volatility: 0.00048, IsHot: true, PriceDec: 1, SizeDec: 3},
		{InstID: "ETH-USDT-SWAP", InstType: InstSwap, BaseCcy: "ETH", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "ETH 永续", Sector: "Layer1", TickSize: 0.01, LotSize: 0.01, MinSize: 0.01, MaxLeverage: 100, ContractVal: 1, MaintMarginRt: 0.005, MakerFee: 0.0002, TakerFee: 0.0005, InitPrice: 3688.15, Volatility: 0.00058, IsHot: true, PriceDec: 2, SizeDec: 2},
		{InstID: "SOL-USDT-SWAP", InstType: InstSwap, BaseCcy: "SOL", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "SOL 永续", Sector: "Layer1", TickSize: 0.01, LotSize: 0.1, MinSize: 0.1, MaxLeverage: 75, ContractVal: 1, MaintMarginRt: 0.006, MakerFee: 0.0002, TakerFee: 0.0005, InitPrice: 235.05, Volatility: 0.00078, IsHot: true, PriceDec: 2, SizeDec: 1},
		{InstID: "OKB-USDT-SWAP", InstType: InstSwap, BaseCcy: "OKB", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "OKB 永续", Sector: "Exchange", TickSize: 0.01, LotSize: 0.1, MinSize: 0.1, MaxLeverage: 50, ContractVal: 1, MaintMarginRt: 0.008, MakerFee: 0.0002, TakerFee: 0.0005, InitPrice: 54.70, Volatility: 0.00052, PriceDec: 2, SizeDec: 1},
		{InstID: "XRP-USDT-SWAP", InstType: InstSwap, BaseCcy: "XRP", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "XRP 永续", Sector: "Payments", TickSize: 0.0001, LotSize: 1, MinSize: 1, MaxLeverage: 75, ContractVal: 1, MaintMarginRt: 0.006, MakerFee: 0.0002, TakerFee: 0.0005, InitPrice: 2.4842, Volatility: 0.00088, IsHot: true, PriceDec: 4, SizeDec: 0},
		{InstID: "DOGE-USDT-SWAP", InstType: InstSwap, BaseCcy: "DOGE", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "DOGE 永续", Sector: "Meme", TickSize: 0.00001, LotSize: 10, MinSize: 10, MaxLeverage: 75, ContractVal: 1, MaintMarginRt: 0.008, MakerFee: 0.0002, TakerFee: 0.0005, InitPrice: 0.42410, Volatility: 0.00098, IsHot: true, PriceDec: 5, SizeDec: 0},
		{InstID: "TON-USDT-SWAP", InstType: InstSwap, BaseCcy: "TON", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "TON 永续", Sector: "Layer1", TickSize: 0.001, LotSize: 1, MinSize: 1, MaxLeverage: 50, ContractVal: 1, MaintMarginRt: 0.008, MakerFee: 0.0002, TakerFee: 0.0005, InitPrice: 6.435, Volatility: 0.00078, PriceDec: 3, SizeDec: 0},
		{InstID: "SUI-USDT-SWAP", InstType: InstSwap, BaseCcy: "SUI", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "SUI 永续", Sector: "Layer1", TickSize: 0.0001, LotSize: 1, MinSize: 1, MaxLeverage: 50, ContractVal: 1, MaintMarginRt: 0.008, MakerFee: 0.0002, TakerFee: 0.0005, InitPrice: 4.1910, Volatility: 0.00092, IsHot: true, PriceDec: 4, SizeDec: 0},
		{InstID: "BNB-USDT-SWAP", InstType: InstSwap, BaseCcy: "BNB", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "BNB 永续", Sector: "Exchange", TickSize: 0.1, LotSize: 0.01, MinSize: 0.01, MaxLeverage: 75, ContractVal: 1, MaintMarginRt: 0.006, MakerFee: 0.0002, TakerFee: 0.0005, InitPrice: 719.2, Volatility: 0.00052, PriceDec: 1, SizeDec: 2},
		{InstID: "PEPE-USDT-SWAP", InstType: InstSwap, BaseCcy: "PEPE", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "PEPE 永续", Sector: "Meme", TickSize: 0.000000001, LotSize: 1000, MinSize: 100000, MaxLeverage: 50, ContractVal: 1, MaintMarginRt: 0.01, MakerFee: 0.0002, TakerFee: 0.0005, InitPrice: 0.00000360, Volatility: 0.00125, IsHot: true, PriceDec: 9, SizeDec: 0},

		// ===== COIN-M PERPETUAL & DELIVERY FUTURES =====
		{InstID: "BTC-USD-SWAP", InstType: InstSwap, BaseCcy: "BTC", QuoteCcy: "USD", SettleCcy: "BTC", Name: "BTC 币本位永续", Sector: "Layer1", TickSize: 0.1, LotSize: 0.001, MinSize: 0.001, MaxLeverage: 100, ContractVal: 1, MaintMarginRt: 0.005, MakerFee: 0.0002, TakerFee: 0.0005, InitPrice: 97490.0, Volatility: 0.00048, PriceDec: 1, SizeDec: 3},
		{InstID: "BTC-USDT-261225", InstType: InstFutures, BaseCcy: "BTC", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "BTC 当季交割", Sector: "Layer1", TickSize: 0.1, LotSize: 0.001, MinSize: 0.001, MaxLeverage: 100, ContractVal: 1, MaintMarginRt: 0.005, MakerFee: 0.0002, TakerFee: 0.0005, InitPrice: 98350.0, Volatility: 0.00050, ExpiryTS: q4Expiry, PriceDec: 1, SizeDec: 3},
		{InstID: "ETH-USDT-261225", InstType: InstFutures, BaseCcy: "ETH", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "ETH 当季交割", Sector: "Layer1", TickSize: 0.01, LotSize: 0.01, MinSize: 0.01, MaxLeverage: 75, ContractVal: 1, MaintMarginRt: 0.006, MakerFee: 0.0002, TakerFee: 0.0005, InitPrice: 3732.50, Volatility: 0.00060, ExpiryTS: q4Expiry, PriceDec: 2, SizeDec: 2},

		// ===== PRE-MARKET FUTURES (OKX business.premarket) =====
		{InstID: "MON-USDT-PRE", InstType: InstPreMarket, BaseCcy: "MON", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "Monad 盘前合约", Sector: "Layer1", TickSize: 0.001, LotSize: 1, MinSize: 1, MaxLeverage: 5, ContractVal: 1, MaintMarginRt: 0.05, MakerFee: 0.0004, TakerFee: 0.0008, InitPrice: 3.850, Volatility: 0.00140, IsNew: true, IsHot: true, PriceDec: 3, SizeDec: 0},
		{InstID: "MEGA-USDT-PRE", InstType: InstPreMarket, BaseCcy: "MEGA", QuoteCcy: "USDT", SettleCcy: "USDT", Name: "MegaETH 盘前合约", Sector: "Layer2", TickSize: 0.001, LotSize: 1, MinSize: 1, MaxLeverage: 5, ContractVal: 1, MaintMarginRt: 0.05, MakerFee: 0.0004, TakerFee: 0.0008, InitPrice: 1.920, Volatility: 0.00130, IsNew: true, PriceDec: 3, SizeDec: 0},
	}
}
