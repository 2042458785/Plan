package p2p

import (
	"fmt"
	"math"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/ddy/cex-backend/internal/domain"
	"github.com/ddy/cex-backend/internal/engine"
	"github.com/ddy/cex-backend/internal/ledger"
)

var p2pSeq atomic.Uint64

// Manager implements OKX P2P/C2C Escrow Marketplace (with live merchant chat)
// and 0-Fee Instant Convert (RFQ 8-second locked quotes).
type Manager struct {
	mu       sync.RWMutex
	eng      *engine.Engine
	led      *ledger.Ledger
	ads      []domain.P2PAd
	orders   map[string]*domain.P2POrder
	quotes   map[string]*domain.ConvertQuote
	converts map[string][]domain.ConvertRecord
}

func NewManager(eng *engine.Engine, led *ledger.Ledger) *Manager {
	m := &Manager{
		eng:      eng,
		led:      led,
		orders:   make(map[string]*domain.P2POrder),
		quotes:   make(map[string]*domain.ConvertQuote),
		converts: make(map[string][]domain.ConvertRecord),
	}
	m.seedAds()
	return m
}

func (m *Manager) seedAds() {
	m.ads = []domain.P2PAd{
		// User buys USDT with CNY
		{AdID: "AD-01", MerchantName: "星辰蓝盾商行", Verified: true, Orders30d: 4820, CompletionRate: 99.8, AvgReleaseMin: 2, Side: "buy", CryptoCcy: "USDT", FiatCcy: "CNY", Price: 7.24, Available: 185400, MinLimit: 500, MaxLimit: 200000, PaymentMethods: []string{"支付宝", "微信支付", "银行卡"}, Terms: "仅限本人实名账户转账，备注请勿填写BTC/USDT等敏感字眼，秒放币。"},
		{AdID: "AD-02", MerchantName: "金诚数字商贸", Verified: true, Orders30d: 3150, CompletionRate: 99.6, AvgReleaseMin: 3, Side: "buy", CryptoCcy: "USDT", FiatCcy: "CNY", Price: 7.25, Available: 96200, MinLimit: 100, MaxLimit: 100000, PaymentMethods: []string{"银行卡", "支付宝"}, Terms: "24小时在线，大额支持银行卡实时到账，蓝盾保障。"},
		{AdID: "AD-03", MerchantName: "极速秒放OTC", Verified: true, Orders30d: 6410, CompletionRate: 99.9, AvgReleaseMin: 1, Side: "buy", CryptoCcy: "USDT", FiatCcy: "CNY", Price: 7.26, Available: 320000, MinLimit: 1000, MaxLimit: 500000, PaymentMethods: []string{"微信支付", "支付宝"}, Terms: "极速核验，付款后点击我已付款 60 秒内放行。"},
		// User sells USDT for CNY
		{AdID: "AD-04", MerchantName: "华宇严选承兑", Verified: true, Orders30d: 5290, CompletionRate: 99.7, AvgReleaseMin: 2, Side: "sell", CryptoCcy: "USDT", FiatCcy: "CNY", Price: 7.21, Available: 250000, MinLimit: 500, MaxLimit: 300000, PaymentMethods: []string{"支付宝", "银行卡"}, Terms: "全额资金合规沉淀，冻结包赔，实名安全打款。"},
		{AdID: "AD-05", MerchantName: "瑞丰大宗商行", Verified: true, Orders30d: 2890, CompletionRate: 99.5, AvgReleaseMin: 3, Side: "sell", CryptoCcy: "USDT", FiatCcy: "CNY", Price: 7.20, Available: 410000, MinLimit: 2000, MaxLimit: 500000, PaymentMethods: []string{"银行卡", "微信支付"}, Terms: "支持大额，收款确认后立即放币。"},
		// USD / EUR Global P2P
		{AdID: "AD-06", MerchantName: "GlobalPrime_OTC", Verified: true, Orders30d: 4120, CompletionRate: 99.9, AvgReleaseMin: 2, Side: "buy", CryptoCcy: "USDT", FiatCcy: "USD", Price: 1.001, Available: 500000, MinLimit: 100, MaxLimit: 100000, PaymentMethods: []string{"Wise", "Revolut", "SEPA Instant"}, Terms: "Verified institutional desk. Instant release on settlement."},
		{AdID: "AD-07", MerchantName: "EuroDesk_Pro", Verified: true, Orders30d: 1940, CompletionRate: 99.4, AvgReleaseMin: 4, Side: "buy", CryptoCcy: "BTC", FiatCcy: "USD", Price: 0, Available: 6.5, MinLimit: 500, MaxLimit: 150000, PaymentMethods: []string{"Bank Transfer", "Wise"}, Terms: "Zero-fee BTC OTC desk. Price tracks live OKX spot +0.2%."},
		{AdID: "AD-08", MerchantName: "Pacific_OTC_HK", Verified: true, Orders30d: 2630, CompletionRate: 99.8, AvgReleaseMin: 2, Side: "sell", CryptoCcy: "USDT", FiatCcy: "USD", Price: 0.999, Available: 400000, MinLimit: 100, MaxLimit: 100000, PaymentMethods: []string{"FPS", "Wise", "Bank Transfer"}, Terms: "Same-day bank & FPS payout."},
	}
}

func (m *Manager) effectiveAdPrice(a domain.P2PAd) float64 {
	// Always anchor seeded non-stablecoin OTC ads (e.g. AD-07 BTC/USD) to live spot price,
	// even if an older static price was loaded from persisted disk snapshots.
	isSeededVolatile := len(a.AdID) >= 4 && a.AdID[:3] == "AD-" && a.AdID[3] != 'U' && a.CryptoCcy != "USDT" && a.CryptoCcy != "USDC"
	if a.Price > 0 && !isSeededVolatile {
		return a.Price
	}
	spot := m.eng.GetUSDPrice(a.CryptoCcy)
	if spot <= 0 {
		spot = 1
	}
	if a.FiatCcy == "CNY" {
		return math.Round(spot*7.24*100) / 100
	}
	return math.Round(spot*1.002*100) / 100
}

func (m *Manager) ListAds(side, cryptoCcy, fiatCcy string) []domain.P2PAd {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.P2PAd, 0)
	for _, a := range m.ads {
		if side != "" && a.Side != side {
			continue
		}
		if cryptoCcy != "" && a.CryptoCcy != cryptoCcy {
			continue
		}
		if fiatCcy != "" && a.FiatCcy != fiatCcy {
			continue
		}
		a.Price = m.effectiveAdPrice(a)
		out = append(out, a)
	}
	return out
}

// PublishAd allows a user to publish their own P2P Buy or Sell merchant advertisement.
func (m *Manager) PublishAd(merchantName, side, cryptoCcy, fiatCcy string, price, available, minLimit, maxLimit float64, methods []string, terms string) (*domain.P2PAd, error) {
	if price <= 0 || available <= 0 {
		return nil, fmt.Errorf("price and available quantity must be positive")
	}
	if side != "buy" && side != "sell" {
		return nil, fmt.Errorf("side must be buy or sell")
	}
	if len(methods) == 0 {
		methods = []string{"支付宝", "银行卡"}
	}
	if terms == "" {
		terms = "实名安全交易，在线秒放币。"
	}
	ad := domain.P2PAd{
		AdID:           fmt.Sprintf("AD-U%d", p2pSeq.Add(1)),
		MerchantName:   merchantName,
		Verified:       true,
		Orders30d:      1,
		CompletionRate: 100.0,
		AvgReleaseMin:  2,
		Side:           side,
		CryptoCcy:      cryptoCcy,
		FiatCcy:        fiatCcy,
		Price:          price,
		Available:      available,
		MinLimit:       minLimit,
		MaxLimit:       maxLimit,
		PaymentMethods: methods,
		Terms:          terms,
	}
	m.mu.Lock()
	m.ads = append([]domain.P2PAd{ad}, m.ads...)
	m.mu.Unlock()
	return &ad, nil
}

func (m *Manager) CreateOrder(userID string, isDemo bool, adID string, fiatAmount float64, paymentMethod string) (*domain.P2POrder, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var ad *domain.P2PAd
	for i := range m.ads {
		if m.ads[i].AdID == adID {
			ad = &m.ads[i]
			break
		}
	}
	if ad == nil {
		return nil, fmt.Errorf("P2P ad not found")
	}
	if fiatAmount < ad.MinLimit || fiatAmount > ad.MaxLimit {
		return nil, fmt.Errorf("amount %.2f outside merchant limits [%.0f - %.0f] %s", fiatAmount, ad.MinLimit, ad.MaxLimit, ad.FiatCcy)
	}
	effPx := m.effectiveAdPrice(*ad)
	cryptoAmt := math.Round((fiatAmount/effPx)*1e6) / 1e6
	if cryptoAmt > ad.Available {
		return nil, fmt.Errorf("merchant available quantity insufficient")
	}
	if paymentMethod == "" && len(ad.PaymentMethods) > 0 {
		paymentMethod = ad.PaymentMethods[0]
	}

	// If user is selling crypto, lock user's crypto into Escrow immediately
	if ad.Side == "sell" {
		if err := m.led.Freeze(userID, isDemo, domain.BucketFunding, ad.CryptoCcy, cryptoAmt); err != nil {
			return nil, fmt.Errorf("insufficient %s in Funding account to sell: %w", ad.CryptoCcy, err)
		}
	}

	now := domain.NowMs()
	ord := &domain.P2POrder{
		OrderID:       fmt.Sprintf("P2P%d", p2pSeq.Add(1)),
		AdID:          ad.AdID,
		UserID:        userID,
		MerchantName:  ad.MerchantName,
		Side:          ad.Side,
		CryptoCcy:     ad.CryptoCcy,
		FiatCcy:       ad.FiatCcy,
		Price:         effPx,
		CryptoAmount:  cryptoAmt,
		FiatAmount:    fiatAmount,
		PaymentMethod: paymentMethod,
		State:         "unpaid",
		EscrowLocked:  true,
		ExpiresAt:     now + 15*60_000,
		CreatedAt:     now,
		UpdatedAt:     now,
		Messages: []domain.P2PChatMessage{
			{ID: fmt.Sprintf("MSG%d", p2pSeq.Add(1)), Sender: "system", Content: fmt.Sprintf("平台已托管锁定 %.4f %s，请在 15 分钟内完成 %s 转账。", cryptoAmt, ad.CryptoCcy, paymentMethod), Timestamp: now},
			{ID: fmt.Sprintf("MSG%d", p2pSeq.Add(1)), Sender: "merchant", Content: "您好！我是认证蓝盾商家，已在线，请放心转账并点击“我已付款”，核实后立即放币。", Timestamp: now + 500},
		},
	}
	m.orders[ord.OrderID] = ord
	cp := *ord
	return &cp, nil
}

func (m *Manager) UpdateOrderState(userID string, isDemo bool, orderID, action string) (*domain.P2POrder, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	ord, ok := m.orders[orderID]
	if !ok || ord.UserID != userID {
		return nil, fmt.Errorf("P2P order not found")
	}
	now := domain.NowMs()
	switch action {
	case "mark_paid":
		if ord.State != "unpaid" {
			return nil, fmt.Errorf("order is not in unpaid state")
		}
		ord.State = "paid"
		ord.Messages = append(ord.Messages,
			domain.P2PChatMessage{ID: fmt.Sprintf("MSG%d", p2pSeq.Add(1)), Sender: "system", Content: "买家已确认付款，正在等待收款方核验放币。", Timestamp: now},
			domain.P2PChatMessage{ID: fmt.Sprintf("MSG%d", p2pSeq.Add(1)), Sender: "merchant", Content: "已收到您的付款通知！正在核对流水，您可以点击“确认放行”完成交易验收。", Timestamp: now + 300},
		)
	case "release":
		if ord.State != "paid" && ord.State != "unpaid" {
			return nil, fmt.Errorf("cannot release order in state %s", ord.State)
		}
		ord.State = "completed"
		ord.EscrowLocked = false
		if ord.Side == "buy" {
			_ = m.led.Credit(userID, isDemo, domain.BucketFunding, ord.CryptoCcy, ord.CryptoAmount, "p2p_buy", "", ord.OrderID, fmt.Sprintf("P2P Buy %.4f %s from %s", ord.CryptoAmount, ord.CryptoCcy, ord.MerchantName))
		} else {
			m.led.ConsumeFrozen(userID, isDemo, domain.BucketFunding, ord.CryptoCcy, ord.CryptoAmount, 0, "p2p_sell", "", ord.OrderID, fmt.Sprintf("P2P Sell %.4f %s to %s", ord.CryptoAmount, ord.CryptoCcy, ord.MerchantName))
		}
		ord.Messages = append(ord.Messages, domain.P2PChatMessage{ID: fmt.Sprintf("MSG%d", p2pSeq.Add(1)), Sender: "system", Content: fmt.Sprintf("交易已完成！%.4f %s 已划入资金账户。", ord.CryptoAmount, ord.CryptoCcy), Timestamp: now})
	case "cancel":
		if ord.State == "completed" {
			return nil, fmt.Errorf("cannot cancel completed order")
		}
		ord.State = "canceled"
		ord.EscrowLocked = false
		if ord.Side == "sell" {
			m.led.Unfreeze(userID, isDemo, domain.BucketFunding, ord.CryptoCcy, ord.CryptoAmount)
		}
		ord.Messages = append(ord.Messages, domain.P2PChatMessage{ID: fmt.Sprintf("MSG%d", p2pSeq.Add(1)), Sender: "system", Content: "订单已取消，托管资产已原路退回。", Timestamp: now})
	case "appeal":
		ord.State = "appealed"
		ord.Messages = append(ord.Messages, domain.P2PChatMessage{ID: fmt.Sprintf("MSG%d", p2pSeq.Add(1)), Sender: "system", Content: "申诉已提交，OKX 专属客服将在 3 分钟内介入处理。", Timestamp: now})
	default:
		return nil, fmt.Errorf("unknown action: %s", action)
	}
	ord.UpdatedAt = now
	cp := *ord
	return &cp, nil
}

func (m *Manager) SendChat(userID, orderID, content string) (*domain.P2POrder, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ord, ok := m.orders[orderID]
	if !ok || ord.UserID != userID {
		return nil, fmt.Errorf("P2P order not found")
	}
	now := domain.NowMs()
	ord.Messages = append(ord.Messages, domain.P2PChatMessage{
		ID: fmt.Sprintf("MSG%d", p2pSeq.Add(1)), Sender: "user", Content: content, Timestamp: now,
	})
	ord.Messages = append(ord.Messages, domain.P2PChatMessage{
		ID: fmt.Sprintf("MSG%d", p2pSeq.Add(1)), Sender: "merchant", Content: "收到您的消息，这边正在为您快速处理中，请稍候！", Timestamp: now + 400,
	})
	ord.UpdatedAt = now
	cp := *ord
	return &cp, nil
}

func (m *Manager) UserOrders(userID string) []domain.P2POrder {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.P2POrder, 0)
	for _, o := range m.orders {
		if o.UserID == userID {
			out = append(out, *o)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out
}

// ===== 0-FEE INSTANT CONVERT (RFQ 8-SECOND QUOTE LOCK) =====

func (m *Manager) RequestConvertQuote(fromCcy, toCcy string, fromAmt float64) (*domain.ConvertQuote, error) {
	if fromCcy == toCcy {
		return nil, fmt.Errorf("currencies must differ")
	}
	if fromAmt <= 0 {
		return nil, fmt.Errorf("amount must be positive")
	}
	fromUSD := m.eng.GetUSDPrice(fromCcy)
	toUSD := m.eng.GetUSDPrice(toCcy)
	if fromUSD <= 0 || toUSD <= 0 {
		return nil, fmt.Errorf("unsupported currency pair %s/%s", fromCcy, toCcy)
	}
	// Slight institutional RFQ spread (0.04%), 0 explicit fee just like OKX Convert
	rate := (fromUSD / toUSD) * 0.9996
	toAmt := fromAmt * rate
	q := &domain.ConvertQuote{
		QuoteID:   fmt.Sprintf("QT%d", p2pSeq.Add(1)),
		FromCcy:   fromCcy,
		ToCcy:     toCcy,
		FromAmt:   fromAmt,
		ToAmt:     math.Round(toAmt*1e8) / 1e8,
		Rate:      math.Round(rate*1e8) / 1e8,
		InverseRt: math.Round((1/rate)*1e8) / 1e8,
		Fee:       0,
		ExpiresAt: domain.NowMs() + 10_000,
	}
	m.mu.Lock()
	m.quotes[q.QuoteID] = q
	m.mu.Unlock()
	cp := *q
	return &cp, nil
}

func (m *Manager) ExecuteConvert(userID string, isDemo bool, quoteID string) (*domain.ConvertRecord, error) {
	m.mu.Lock()
	q, ok := m.quotes[quoteID]
	if ok {
		delete(m.quotes, quoteID)
	}
	m.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("quote expired or not found, please refresh quote")
	}
	if domain.NowMs() > q.ExpiresAt+5000 {
		return nil, fmt.Errorf("quote expired, please request a new quote")
	}

	// Debit from Trading or Funding
	bucket := domain.BucketTrading
	if err := m.led.Debit(userID, isDemo, bucket, q.FromCcy, q.FromAmt, "convert_out", "", quoteID, fmt.Sprintf("Convert %s -> %s", q.FromCcy, q.ToCcy)); err != nil {
		bucket = domain.BucketFunding
		if err2 := m.led.Debit(userID, isDemo, bucket, q.FromCcy, q.FromAmt, "convert_out", "", quoteID, fmt.Sprintf("Convert %s -> %s", q.FromCcy, q.ToCcy)); err2 != nil {
			return nil, fmt.Errorf("insufficient %s balance", q.FromCcy)
		}
	}
	_ = m.led.Credit(userID, isDemo, bucket, q.ToCcy, q.ToAmt, "convert_in", "", quoteID, fmt.Sprintf("Convert %s -> %s @ %.6f", q.FromCcy, q.ToCcy, q.Rate))

	rec := domain.ConvertRecord{
		ID:        fmt.Sprintf("CVT%d", p2pSeq.Add(1)),
		UserID:    userID,
		IsDemo:    isDemo,
		FromCcy:   q.FromCcy,
		ToCcy:     q.ToCcy,
		FromAmt:   q.FromAmt,
		ToAmt:     q.ToAmt,
		Rate:      q.Rate,
		Timestamp: domain.NowMs(),
	}
	m.mu.Lock()
	m.converts[userID] = append([]domain.ConvertRecord{rec}, m.converts[userID]...)
	m.mu.Unlock()
	return &rec, nil
}

func (m *Manager) ConvertHistory(userID string) []domain.ConvertRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.ConvertRecord, len(m.converts[userID]))
	copy(out, m.converts[userID])
	return out
}

type PersistedP2P struct {
	Ads      []domain.P2PAd                    `json:"ads"`
	Orders   []domain.P2POrder                 `json:"orders"`
	Converts map[string][]domain.ConvertRecord `json:"converts"`
}

func (m *Manager) ExportState() PersistedP2P {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := PersistedP2P{
		Ads:      append([]domain.P2PAd(nil), m.ads...),
		Orders:   make([]domain.P2POrder, 0, len(m.orders)),
		Converts: make(map[string][]domain.ConvertRecord, len(m.converts)),
	}
	for _, o := range m.orders {
		out.Orders = append(out.Orders, *o)
	}
	for uid, list := range m.converts {
		out.Converts[uid] = append([]domain.ConvertRecord(nil), list...)
	}
	return out
}

func (m *Manager) ImportState(st PersistedP2P) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(st.Ads) > 0 {
		m.ads = st.Ads
	}
	for _, o := range st.Orders {
		cp := o
		m.orders[o.OrderID] = &cp
	}
	for uid, list := range st.Converts {
		m.converts[uid] = list
	}
}
