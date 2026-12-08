package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func doReq(t *testing.T, h http.Handler, method, path string, body any) map[string]any {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("%s %s invalid json (status %d): %s", method, path, rec.Code, rec.Body.String())
	}
	if resp["code"] != "0" {
		t.Fatalf("%s %s failed: %+v", method, path, resp)
	}
	return resp
}

func TestEndToEndExchangeWorkflows(t *testing.T) {
	t.Setenv("CEX_OFFLINE", "1")
	srv := NewServer("")
	h := srv.Handler()

	// 1. Health & Market Data
	doReq(t, h, "GET", "/api/v5/system/status", nil)
	doReq(t, h, "GET", "/api/v5/market/tickers", nil)
	doReq(t, h, "GET", "/api/v5/market/books?instId=BTC-USDT&sz=10", nil)
	doReq(t, h, "GET", "/api/v5/market/candles?instId=BTC-USDT&bar=15m&limit=50", nil)

	// 2. Spot Market Order -> fills against MM depth and updates ledger
	doReq(t, h, "POST", "/api/v5/trade/order", map[string]any{
		"instId":  "BTC-USDT",
		"side":    "buy",
		"ordType": "market",
		"sz":      0.01,
	})

	// 3. Perpetual Futures 20x Long -> opens position -> set TP/SL -> close position
	doReq(t, h, "POST", "/api/v5/trade/order", map[string]any{
		"instId":  "BTC-USDT-SWAP",
		"side":    "buy",
		"posSide": "long",
		"tdMode":  "cross",
		"ordType": "market",
		"sz":      0.05,
		"lever":   20,
	})
	posResp := doReq(t, h, "GET", "/api/v5/account/positions", nil)
	posList, ok := posResp["data"].([]any)
	if !ok || len(posList) != 1 {
		t.Fatalf("expected 1 open BTC-USDT-SWAP position, got %+v", posResp["data"])
	}
	doReq(t, h, "POST", "/api/v5/account/position-tpsl", map[string]any{
		"instId": "BTC-USDT-SWAP", "posSide": "long", "tpTriggerPx": 120000, "slTriggerPx": 85000,
	})
	// Reverse Position (Long -> Short)
	doReq(t, h, "POST", "/api/v5/trade/reverse-position", map[string]any{
		"instId": "BTC-USDT-SWAP", "posSide": "long",
	})
	doReq(t, h, "POST", "/api/v5/trade/close-position", map[string]any{
		"instId": "BTC-USDT-SWAP", "posSide": "short", "ratio": 1.0,
	})
	// Real User Trade Fills & Real TWAP Scheduler
	doReq(t, h, "GET", "/api/v5/trade/fills", nil)
	twapResp := doReq(t, h, "POST", "/api/v5/trade/order", map[string]any{
		"instId": "BTC-USDT", "side": "buy", "ordType": "twap", "sz": 0.02, "twapSlices": 4, "twapIntervalSec": 10,
	})
	twapID := twapResp["data"].(map[string]any)["twap"].(map[string]any)["twapId"].(string)
	doReq(t, h, "GET", "/api/v5/trade/twap-orders", nil)
	doReq(t, h, "POST", "/api/v5/trade/twap-cancel", map[string]any{"twapId": twapID})
	// Publish P2P Merchant Ad
	doReq(t, h, "POST", "/api/v5/p2p/ad", map[string]any{
		"side": "sell", "cryptoCcy": "USDT", "fiatCcy": "CNY", "price": 7.23, "available": 5000, "minLimit": 100, "maxLimit": 30000,
	})

	// 4. Black-Scholes Options Chain & Trade
	optChain := doReq(t, h, "GET", "/api/v5/options/chain?uly=BTC", nil)
	if optChain["data"] == nil {
		t.Fatalf("expected option chain")
	}
	doReq(t, h, "POST", "/api/v5/options/order", map[string]any{
		"instId": "BTC-USD-TEST-98000-C", "uly": "BTC", "expiry": "2026-12-15", "optType": "C",
		"strike": 98000, "side": "buy", "contracts": 0.5,
	})

	// 5. Trading Bot Create & Stop
	botResp := doReq(t, h, "POST", "/api/v5/bots/create", map[string]any{
		"type": "spot_grid", "name": "Test BTC Grid", "instId": "BTC-USDT",
		"investment": 500, "lowerPx": 90000, "upperPx": 105000, "gridCount": 20,
	})
	botID := botResp["data"].(map[string]any)["botId"].(string)
	doReq(t, h, "POST", "/api/v5/bots/stop", map[string]any{"botId": botID})

	// 6. Copy Trading Follow & Stop
	cpyResp := doReq(t, h, "POST", "/api/v5/copytrading/follow", map[string]any{
		"traderId": "TRADER-01", "mode": "fixed_amount", "amountPerOrd": 100, "maxTotalAmt": 300,
	})
	cpyID := cpyResp["data"].(map[string]any)["copyId"].(string)
	doReq(t, h, "POST", "/api/v5/copytrading/stop", map[string]any{"copyId": cpyID})

	// 7. Earn Subscribe & Redeem + Crypto Loan Borrow & Repay
	earnResp := doReq(t, h, "POST", "/api/v5/earn/subscribe", map[string]any{
		"productId": "SE-USDT-FLEX", "amt": 500,
	})
	subID := earnResp["data"].(map[string]any)["subId"].(string)
	doReq(t, h, "POST", "/api/v5/earn/redeem", map[string]any{"subId": subID})

	loanResp := doReq(t, h, "POST", "/api/v5/loan/borrow", map[string]any{
		"borrowCcy": "USDT", "borrowAmt": 2000, "collateralCcy": "BTC", "collateralAmt": 0.05,
	})
	loanID := loanResp["data"].(map[string]any)["loanId"].(string)
	doReq(t, h, "POST", "/api/v5/loan/repay", map[string]any{"loanId": loanID})

	// 8. P2P Escrow Order Lifecycle + Chat + 0-Fee Convert
	p2pResp := doReq(t, h, "POST", "/api/v5/p2p/order", map[string]any{
		"adId": "AD-01", "fiatAmt": 1000, "paymentMethod": "支付宝",
	})
	p2pID := p2pResp["data"].(map[string]any)["orderId"].(string)
	doReq(t, h, "POST", "/api/v5/p2p/order/chat", map[string]any{"orderId": p2pID, "content": "已转账"})
	doReq(t, h, "POST", "/api/v5/p2p/order/action", map[string]any{"orderId": p2pID, "action": "mark_paid"})
	doReq(t, h, "POST", "/api/v5/p2p/order/action", map[string]any{"orderId": p2pID, "action": "release"})

	qResp := doReq(t, h, "POST", "/api/v5/convert/quote", map[string]any{
		"fromCcy": "USDT", "toCcy": "ETH", "fromAmt": 500,
	})
	qID := qResp["data"].(map[string]any)["quoteId"].(string)
	doReq(t, h, "POST", "/api/v5/convert/execute", map[string]any{"quoteId": qID})

	// 9. Proof of Reserves Merkle Verification + API Key Creation
	porResp := doReq(t, h, "GET", "/api/v5/asset/por", nil)
	if !porResp["data"].(map[string]any)["verified"].(bool) {
		t.Fatalf("Proof of Reserves failed verification")
	}
	doReq(t, h, "POST", "/api/v5/user/apikeys", map[string]any{
		"label": "MyQuantBot", "passphrase": "secret123", "permissions": []string{"read", "trade"},
	})

	// 10. Event Contracts, Price Alerts, Spot Margin Borrow/Repay & Big Data
	doReq(t, h, "POST", "/api/v5/events/create", map[string]any{
		"instId": "BTC-USDT", "direction": "up", "durationSec": 60, "stake": 50,
	})
	doReq(t, h, "GET", "/api/v5/events/list", nil)
	doReq(t, h, "POST", "/api/v5/alerts", map[string]any{
		"instId": "BTC-USDT", "targetPx": 100000, "note": "BTC breakout",
	})
	doReq(t, h, "GET", "/api/v5/alerts", nil)
	mbResp := doReq(t, h, "POST", "/api/v5/margin/borrow", map[string]any{"ccy": "USDT", "amt": 1000})
	mbID := mbResp["data"].(map[string]any)["loanId"].(string)
	doReq(t, h, "POST", "/api/v5/margin/repay", map[string]any{"loanId": mbID})
	doReq(t, h, "GET", "/api/v5/public/fear-greed", nil)
	doReq(t, h, "GET", "/api/v5/public/funding-history?instId=BTC-USDT-SWAP", nil)
	doReq(t, h, "GET", "/api/v5/public/long-short-ratio?ccy=BTC", nil)
}

func TestFullDomainDiskPersistenceAcrossRestart(t *testing.T) {
	t.Setenv("CEX_OFFLINE", "1")
	stateFile := t.TempDir() + "/cex_state.json"

	// Boot #1: open a position, create a bot, create an event contract & API key, then Stop()
	s1 := NewServerWithStore("", stateFile)
	h1 := s1.Handler()
	doReq(t, h1, "POST", "/api/v5/trade/order", map[string]any{
		"instId": "BTC-USDT-SWAP", "side": "buy", "posSide": "long", "tdMode": "cross", "ordType": "market", "sz": 0.05, "lever": 10,
	})
	doReq(t, h1, "POST", "/api/v5/bots/create", map[string]any{
		"type": "spot_grid", "name": "Persist Grid", "instId": "BTC-USDT", "investment": 300, "lowerPx": 80000, "upperPx": 110000, "gridCount": 15,
	})
	doReq(t, h1, "POST", "/api/v5/events/create", map[string]any{
		"instId": "BTC-USDT", "direction": "up", "durationSec": 300, "stake": 25,
	})
	doReq(t, h1, "POST", "/api/v5/user/apikeys", map[string]any{
		"label": "PersistKey", "passphrase": "pass1234", "permissions": []string{"read", "trade"},
	})
	s1.Stop()

	// Boot #2: verify ALL domain state restored from disk!
	s2 := NewServerWithStore("", stateFile)
	h2 := s2.Handler()
	if len(doReq(t, h2, "GET", "/api/v5/account/positions", nil)["data"].([]any)) != 1 {
		t.Fatalf("expected persisted derivative position after restart")
	}
	if len(doReq(t, h2, "GET", "/api/v5/bots/list", nil)["data"].([]any)) != 1 {
		t.Fatalf("expected persisted trading bot after restart")
	}
	if len(doReq(t, h2, "GET", "/api/v5/events/list", nil)["data"].([]any)) != 1 {
		t.Fatalf("expected persisted event contract after restart")
	}
	if len(doReq(t, h2, "GET", "/api/v5/user/apikeys", nil)["data"].([]any)) != 1 {
		t.Fatalf("expected persisted API key after restart")
	}
}

func TestV4SecurityRiskAndDynamicPricing(t *testing.T) {
	t.Setenv("CEX_OFFLINE", "1")
	stateFile := t.TempDir() + "/cex_v4_state.json"
	s := NewServerWithStore("", stateFile)
	h := s.Handler()

	// 1. Forged Bearer JWT MUST return 401 Unauthorized (never fall back to default user)
	req := httptest.NewRequest("GET", "/api/v5/asset/overview", nil)
	req.Header.Set("Authorization", "Bearer forged.invalid.token")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for forged JWT, got %d", rec.Code)
	}

	// 2. Derivative resting limit order pre-freezes margin & rejects oversized resting orders
	availBefore := s.Ledger.Available("UID-888001", false, "trading", "USDT")
	ordResp := doReq(t, h, "POST", "/api/v5/trade/order", map[string]any{
		"instId": "BTC-USDT-SWAP", "side": "buy", "posSide": "long", "tdMode": "isolated",
		"ordType": "limit", "px": 30000.0, "sz": 1.0, "lever": 10.0,
	})
	ordID := ordResp["data"].(map[string]any)["order"].(map[string]any)["ordId"].(string)
	availAfter := s.Ledger.Available("UID-888001", false, "trading", "USDT")
	if availBefore-availAfter < 2900 {
		t.Fatalf("expected resting derivative limit order to freeze ~$3000+ margin, delta=%.2f", availBefore-availAfter)
	}

	// Oversized resting derivative order must be rejected immediately
	bigBody, _ := json.Marshal(map[string]any{
		"instId": "BTC-USDT-SWAP", "side": "buy", "posSide": "long", "tdMode": "isolated",
		"ordType": "limit", "px": 30000.0, "sz": 5000.0, "lever": 10.0,
	})
	bigReq := httptest.NewRequest("POST", "/api/v5/trade/order", bytes.NewReader(bigBody))
	bigRec := httptest.NewRecorder()
	h.ServeHTTP(bigRec, bigReq)
	if bigRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for oversized resting derivative order, got %d", bigRec.Code)
	}

	// 3. Persist & restart: resting order survives disk reload and cancel releases frozen margin
	s.Stop()
	s2 := NewServerWithStore("", stateFile)
	h2 := s2.Handler()
	pending := doReq(t, h2, "GET", "/api/v5/trade/orders-pending?instId=BTC-USDT-SWAP", nil)["data"].([]any)
	if len(pending) != 1 {
		t.Fatalf("expected 1 persisted resting order after restart, got %d", len(pending))
	}
	doReq(t, h2, "POST", "/api/v5/trade/cancel-order", map[string]any{
		"instId": "BTC-USDT-SWAP", "ordId": ordID,
	})
	availRestored := s2.Ledger.Available("UID-888001", false, "trading", "USDT")
	if availRestored < availBefore-1.0 {
		t.Fatalf("expected frozen margin restored on cancel after restart: before=%.2f restored=%.2f", availBefore, availRestored)
	}

	// 4. Short Option locks margin + credits bid premium and closes cleanly
	optResp := doReq(t, h2, "POST", "/api/v5/options/order", map[string]any{
		"instId": "BTC-USD-2026-12-25-50000-C", "uly": "BTC", "expiry": "2026-12-25",
		"optType": "C", "strike": 50000.0, "side": "sell", "contracts": 0.1,
	})
	optData := optResp["data"].(map[string]any)
	if optData["margin"].(float64) <= 0 {
		t.Fatalf("expected short option to lock positive initial margin, got %v", optData["margin"])
	}
	doReq(t, h2, "POST", "/api/v5/options/close", map[string]any{"id": optData["id"].(string)})

	// 5. Dynamic live pricing on CopyTrading, Earn, and P2P BTC ad
	traders := doReq(t, h2, "GET", "/api/v5/copytrading/traders", nil)["data"].([]any)
	firstPos := traders[0].(map[string]any)["openPositions"].([]any)[0].(map[string]any)
	if firstPos["avgPx"].(float64) <= 0 {
		t.Fatalf("expected live-anchored lead trader avgPx > 0")
	}
	earnProds := doReq(t, h2, "GET", "/api/v5/earn/products?category=dual_invest", nil)["data"].([]any)
	if len(earnProds) == 0 || earnProds[0].(map[string]any)["targetPx"].(float64) <= 0 {
		t.Fatalf("expected dynamically priced dual_invest earn products")
	}
	ads := doReq(t, h2, "GET", "/api/v5/p2p/ads?crypto=BTC&fiat=USD", nil)["data"].([]any)
	if len(ads) == 0 || ads[0].(map[string]any)["price"].(float64) <= 0 {
		t.Fatalf("expected dynamically priced BTC/USD P2P ad")
	}
}
