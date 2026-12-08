package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ddy/cex-backend/internal/auth"
	"github.com/ddy/cex-backend/internal/bots"
	"github.com/ddy/cex-backend/internal/copytrading"
	"github.com/ddy/cex-backend/internal/derivatives"
	"github.com/ddy/cex-backend/internal/domain"
	"github.com/ddy/cex-backend/internal/earn"
	"github.com/ddy/cex-backend/internal/engine"
	"github.com/ddy/cex-backend/internal/events"
	"github.com/ddy/cex-backend/internal/ledger"
	"github.com/ddy/cex-backend/internal/p2p"
	"github.com/ddy/cex-backend/internal/store"
	"github.com/ddy/cex-backend/internal/ws"
)

var twapSeq atomic.Uint64

type frozenLock struct {
	Ccy    string  `json:"ccy"`
	Amount float64 `json:"amount"`
	IsDemo bool    `json:"isDemo"`
	UserID string  `json:"userId"`
}

type ipBucket struct {
	tokens   float64
	lastRef  time.Time
}

type Server struct {
	Engine      *engine.Engine
	Ledger      *ledger.Ledger
	Derivatives *derivatives.Manager
	Bots        *bots.Manager
	Copy        *copytrading.Manager
	Earn        *earn.Manager
	P2P         *p2p.Manager
	Auth        *auth.Manager
	Events      *events.Manager
	Hub         *ws.Hub
	Store       *store.FileStore
	StaticDir   string

	lockMu      sync.Mutex
	orderLocks  map[string]*frozenLock
	twapMu      sync.RWMutex
	twapJobs    map[string]*domain.TWAPJob
	rateMu      sync.Mutex
	rateBuckets map[string]*ipBucket
	stopCh      chan struct{}
}

func NewServer(staticDir string) *Server {
	return NewServerWithStore(staticDir, "")
}

func NewServerWithStore(staticDir, statePath string) *Server {
	eng := engine.NewEngine(domain.DefaultInstruments())
	led := ledger.NewLedger(eng)
	deriv := derivatives.NewManager(eng, led)
	botMgr := bots.NewManager(eng, led)
	copyMgr := copytrading.NewManager(eng, led)
	earnMgr := earn.NewManager(eng, led)
	p2pMgr := p2p.NewManager(eng, led)
	authMgr := auth.NewManager(led)
	evtMgr := events.NewManager(eng, led)
	hub := ws.NewHub()
	hub.SetAuth(authMgr.ValidateToken, authMgr.DefaultUserID(), os.Getenv("CEX_STRICT_AUTH") == "1")

	type fullSnapshot struct {
		SavedAt     int64                            `json:"savedAt"`
		Wallets     []ledger.PersistedWallet         `json:"wallets"`
		Derivatives derivatives.PersistedDerivatives `json:"derivatives"`
		Bots        []domain.TradingBot              `json:"bots"`
		Copies      []domain.CopyRelation            `json:"copies"`
		Earn        earn.PersistedEarn               `json:"earn"`
		P2P         p2p.PersistedP2P                 `json:"p2p"`
		Auth        auth.PersistedAuth               `json:"auth"`
		Events      events.PersistedEvents           `json:"events"`
		OpenOrders  []domain.Order                   `json:"openOrders,omitempty"`
		OrderLocks  map[string]frozenLock            `json:"orderLocks,omitempty"`
		TWAPJobs    []domain.TWAPJob                 `json:"twapJobs,omitempty"`
	}

	restoredLocks := make(map[string]*frozenLock)
	restoredTWAP := make(map[string]*domain.TWAPJob)
	var fs *store.FileStore
	if statePath != "" {
		fs = store.NewFileStore(statePath)
		var saved fullSnapshot
		if ok, err := fs.Load(&saved); err == nil && ok {
			led.ImportState(saved.Wallets)
			deriv.ImportState(saved.Derivatives)
			botMgr.ImportState(saved.Bots)
			copyMgr.ImportState(saved.Copies)
			earnMgr.ImportState(saved.Earn)
			p2pMgr.ImportState(saved.P2P)
			authMgr.ImportState(saved.Auth)
			evtMgr.ImportState(saved.Events)
			eng.ImportOpenOrders(saved.OpenOrders)
			for oid, lk := range saved.OrderLocks {
				cp := lk
				restoredLocks[oid] = &cp
			}
			for _, j := range saved.TWAPJobs {
				cp := j
				restoredTWAP[cp.TwapID] = &cp
			}
		}
	}

	s := &Server{
		Engine:      eng,
		Ledger:      led,
		Derivatives: deriv,
		Bots:        botMgr,
		Copy:        copyMgr,
		Earn:        earnMgr,
		P2P:         p2pMgr,
		Auth:        authMgr,
		Events:      evtMgr,
		Hub:         hub,
		Store:       fs,
		StaticDir:   staticDir,
		orderLocks:  restoredLocks,
		twapJobs:    restoredTWAP,
		rateBuckets: make(map[string]*ipBucket),
		stopCh:      make(chan struct{}),
	}

	evtMgr.SetAlertCallback(func(al domain.PriceAlert) {
		hub.BroadcastUser(al.UserID, "alerts", al.InstID, al)
	})

	eng.SetCallbacks(engine.EventCallbacks{
		OnTrade: func(tr domain.Trade) {
			hub.Broadcast("trades", tr.InstID, tr)
		},
		OnTicker: func(t domain.Ticker) {
			hub.Broadcast("tickers", t.InstID, t)
		},
		OnBook: func(snap domain.OrderBookSnapshot) {
			hub.Broadcast("books", snap.InstID, snap)
		},
		OnOrderUpdate: func(ord *domain.Order) {
			hub.BroadcastUser(ord.UserID, "orders", ord.InstID, ord)
		},
		OnUserFill: func(ord *domain.Order, tr domain.Trade) {
			s.settleDelayedFill(ord, tr)
		},
	})

	return s
}

func (s *Server) settleDelayedFill(ord *domain.Order, tr domain.Trade) {
	inst, ok := s.Engine.GetInstrument(ord.InstID)
	if !ok {
		return
	}
	if inst.InstType == domain.InstSpot {
		var consumed float64
		if ord.Side == domain.SideBuy {
			consumed = tr.Price*tr.Size + tr.MakerFee
			s.Ledger.ConsumeFrozen(ord.UserID, ord.IsDemo, domain.BucketTrading, inst.QuoteCcy, consumed, tr.MakerFee, "trade_buy", inst.InstID, tr.TradeID, fmt.Sprintf("Limit Fill Buy %.6f %s @ %.4f", tr.Size, inst.BaseCcy, tr.Price))
			_ = s.Ledger.Credit(ord.UserID, ord.IsDemo, domain.BucketTrading, inst.BaseCcy, tr.Size, "trade_buy", inst.InstID, tr.TradeID, fmt.Sprintf("Receive %.6f %s", tr.Size, inst.BaseCcy))
		} else {
			consumed = tr.Size
			s.Ledger.ConsumeFrozen(ord.UserID, ord.IsDemo, domain.BucketTrading, inst.BaseCcy, tr.Size, 0, "trade_sell", inst.InstID, tr.TradeID, fmt.Sprintf("Limit Fill Sell %.6f %s @ %.4f", tr.Size, inst.BaseCcy, tr.Price))
			proceeds := math.Max(0, tr.Price*tr.Size-tr.MakerFee)
			_ = s.Ledger.Credit(ord.UserID, ord.IsDemo, domain.BucketTrading, inst.QuoteCcy, proceeds, "trade_sell", inst.InstID, tr.TradeID, fmt.Sprintf("Proceeds %.2f %s", proceeds, inst.QuoteCcy))
		}

		// Update or release remaining frozen lock
		s.lockMu.Lock()
		if lk, exists := s.orderLocks[ord.OrderID]; exists {
			lk.Amount = math.Max(0, lk.Amount-consumed)
			if ord.State == domain.OrderFilled || ord.State == domain.OrderCanceled {
				rem := lk.Amount
				delete(s.orderLocks, ord.OrderID)
				s.lockMu.Unlock()
				if rem > 1e-10 {
					s.Ledger.Unfreeze(lk.UserID, lk.IsDemo, domain.BucketTrading, lk.Ccy, rem)
				}
				return
			}
		}
		s.lockMu.Unlock()
		return
	}

	// Derivatives delayed fill (Limit / Trigger / Trailing Stop):
	// Release proportional pre-frozen margin lock so ApplyFill can cleanly debit exact margin+fee.
	var unfreezeAmt float64
	var unfreezeLock frozenLock
	s.lockMu.Lock()
	if lk, exists := s.orderLocks[ord.OrderID]; exists {
		unfreezeLock = *lk
		if ord.State == domain.OrderFilled || ord.State == domain.OrderCanceled {
			unfreezeAmt = lk.Amount
			delete(s.orderLocks, ord.OrderID)
		} else if ord.Size > 0 {
			unfreezeAmt = math.Min(lk.Amount, lk.Amount*(tr.Size/ord.Size))
			lk.Amount = math.Max(0, lk.Amount-unfreezeAmt)
		}
	}
	s.lockMu.Unlock()
	if unfreezeAmt > 1e-10 {
		s.Ledger.Unfreeze(unfreezeLock.UserID, unfreezeLock.IsDemo, domain.BucketTrading, unfreezeLock.Ccy, unfreezeAmt)
	}
	if _, err := s.Derivatives.ApplyFill(ord, tr.Price, tr.Size, tr.MakerFee); err != nil {
		// Margin insufficient on delayed fill: ensure no orphan lock remains
		s.releaseOrderLock(ord.OrderID)
	}
}

func (s *Server) Start() {
	s.Engine.Start()
	s.Derivatives.Start()
	s.Bots.Start()
	s.Copy.Start()
	s.Earn.Start()
	s.Events.Start()
	// Resume any unfinished persisted TWAP jobs
	s.twapMu.RLock()
	resumeJobs := make([]*domain.TWAPJob, 0)
	for _, j := range s.twapJobs {
		if j.State == "running" && j.CompletedSlices < j.Slices {
			resumeJobs = append(resumeJobs, j)
		}
	}
	s.twapMu.RUnlock()
	for _, j := range resumeJobs {
		go s.runTWAPJob(j)
	}
	if s.Store != nil {
		go func() {
			tk := time.NewTicker(4 * time.Second)
			defer tk.Stop()
			for {
				select {
				case <-s.stopCh:
					return
				case <-tk.C:
					s.persistState()
				}
			}
		}()
	}
}

func (s *Server) persistState() {
	if s.Store == nil {
		return
	}
	s.lockMu.Lock()
	locks := make(map[string]frozenLock, len(s.orderLocks))
	for oid, lk := range s.orderLocks {
		locks[oid] = *lk
	}
	s.lockMu.Unlock()

	s.twapMu.RLock()
	twaps := make([]domain.TWAPJob, 0, len(s.twapJobs))
	for _, j := range s.twapJobs {
		twaps = append(twaps, *j)
	}
	s.twapMu.RUnlock()

	_ = s.Store.Save(map[string]any{
		"savedAt":     domain.NowMs(),
		"wallets":     s.Ledger.ExportState(),
		"derivatives": s.Derivatives.ExportState(),
		"bots":        s.Bots.ExportState(),
		"copies":      s.Copy.ExportState(),
		"earn":        s.Earn.ExportState(),
		"p2p":         s.P2P.ExportState(),
		"auth":        s.Auth.ExportState(),
		"events":      s.Events.ExportState(),
		"openOrders":  s.Engine.ExportOpenOrders(),
		"orderLocks":  locks,
		"twapJobs":    twaps,
	})
}

func (s *Server) Stop() {
	select {
	case <-s.stopCh:
	default:
		close(s.stopCh)
	}
	s.persistState()
	s.Engine.Stop()
	s.Derivatives.Stop()
	s.Bots.Stop()
	s.Copy.Stop()
	s.Earn.Stop()
	s.Events.Stop()
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// WebSocket endpoint (OKX v5 style)
	mux.HandleFunc("/ws/v5/public", s.Hub.ServeWS)
	mux.HandleFunc("/ws/v5/private", s.Hub.ServeWS)

	// Health & System
	mux.HandleFunc("/api/v5/system/status", s.handleHealth)
	mux.HandleFunc("/api/v5/public/instruments", s.handleInstruments)
	mux.HandleFunc("/api/v5/public/vip-tiers", s.handleVIPTiers)
	mux.HandleFunc("/api/v5/public/chains", s.handleChains)
	mux.HandleFunc("/api/v5/public/news", s.handleNews)
	mux.HandleFunc("/api/v5/public/fear-greed", s.handleFearGreed)
	mux.HandleFunc("/api/v5/public/funding-history", s.handleFundingHistory)
	mux.HandleFunc("/api/v5/public/long-short-ratio", s.handleLongShortRatio)

	// Event Contracts & Real-Time Price Alerts
	mux.HandleFunc("/api/v5/events/create", s.handleEventCreate)
	mux.HandleFunc("/api/v5/events/list", s.handleEventsList)
	mux.HandleFunc("/api/v5/alerts", s.handleAlerts)

	// Spot Margin Borrow / Repay
	mux.HandleFunc("/api/v5/margin/borrow", s.handleMarginBorrow)
	mux.HandleFunc("/api/v5/margin/repay", s.handleMarginRepay)
	mux.HandleFunc("/api/v5/margin/liabilities", s.handleMarginLiabilities)

	// Market Data
	mux.HandleFunc("/api/v5/market/tickers", s.handleTickers)
	mux.HandleFunc("/api/v5/market/ticker", s.handleTicker)
	mux.HandleFunc("/api/v5/market/movers", s.handleMovers)
	mux.HandleFunc("/api/v5/market/books", s.handleOrderBook)
	mux.HandleFunc("/api/v5/market/trades", s.handleRecentTrades)
	mux.HandleFunc("/api/v5/market/candles", s.handleCandles)

	// Spot & Derivatives Trading
	mux.HandleFunc("/api/v5/trade/order", s.handlePlaceOrder)
	mux.HandleFunc("/api/v5/trade/cancel-order", s.handleCancelOrder)
	mux.HandleFunc("/api/v5/trade/cancel-all", s.handleCancelAll)
	mux.HandleFunc("/api/v5/trade/orders-pending", s.handlePendingOrders)
	mux.HandleFunc("/api/v5/trade/orders-history", s.handleOrderHistory)
	mux.HandleFunc("/api/v5/trade/fills", s.handleUserFills)
	mux.HandleFunc("/api/v5/trade/twap-orders", s.handleTWAPOrders)
	mux.HandleFunc("/api/v5/trade/twap-cancel", s.handleTWAPCancel)

	// Derivatives Positions & Options
	mux.HandleFunc("/api/v5/account/positions", s.handlePositions)
	mux.HandleFunc("/api/v5/trade/close-position", s.handleClosePosition)
	mux.HandleFunc("/api/v5/trade/reverse-position", s.handleReversePosition)
	mux.HandleFunc("/api/v5/account/position-tpsl", s.handlePositionTPSL)
	mux.HandleFunc("/api/v5/account/position-margin", s.handlePositionMargin)
	mux.HandleFunc("/api/v5/derivatives/insurance-fund", s.handleInsuranceFund)
	mux.HandleFunc("/api/v5/options/chain", s.handleOptionChain)
	mux.HandleFunc("/api/v5/options/order", s.handleOptionOrder)
	mux.HandleFunc("/api/v5/options/positions", s.handleOptionPositions)
	mux.HandleFunc("/api/v5/options/close", s.handleOptionClose)

	// Trading Bots
	mux.HandleFunc("/api/v5/bots/marketplace", s.handleBotsMarketplace)
	mux.HandleFunc("/api/v5/bots/create", s.handleBotCreate)
	mux.HandleFunc("/api/v5/bots/stop", s.handleBotStop)
	mux.HandleFunc("/api/v5/bots/list", s.handleBotsList)

	// Copy Trading
	mux.HandleFunc("/api/v5/copytrading/traders", s.handleLeadTraders)
	mux.HandleFunc("/api/v5/copytrading/follow", s.handleFollowTrader)
	mux.HandleFunc("/api/v5/copytrading/stop", s.handleStopCopy)
	mux.HandleFunc("/api/v5/copytrading/my", s.handleMyCopies)

	// Earn, Staking, Dual Invest, Shark Fin, Jumpstart & Crypto Loans
	mux.HandleFunc("/api/v5/earn/products", s.handleEarnProducts)
	mux.HandleFunc("/api/v5/earn/subscribe", s.handleEarnSubscribe)
	mux.HandleFunc("/api/v5/earn/redeem", s.handleEarnRedeem)
	mux.HandleFunc("/api/v5/earn/positions", s.handleEarnPositions)
	mux.HandleFunc("/api/v5/loan/borrow", s.handleLoanBorrow)
	mux.HandleFunc("/api/v5/loan/repay", s.handleLoanRepay)
	mux.HandleFunc("/api/v5/loan/positions", s.handleLoanPositions)

	// P2P C2C & 0-Fee Convert
	mux.HandleFunc("/api/v5/p2p/ads", s.handleP2PAds)
	mux.HandleFunc("/api/v5/p2p/ad", s.handleP2PPublishAd)
	mux.HandleFunc("/api/v5/p2p/order", s.handleP2PCreateOrder)
	mux.HandleFunc("/api/v5/p2p/order/action", s.handleP2POrderAction)
	mux.HandleFunc("/api/v5/p2p/order/chat", s.handleP2PChat)
	mux.HandleFunc("/api/v5/p2p/orders", s.handleP2POrders)
	mux.HandleFunc("/api/v5/convert/quote", s.handleConvertQuote)
	mux.HandleFunc("/api/v5/convert/execute", s.handleConvertExecute)
	mux.HandleFunc("/api/v5/convert/history", s.handleConvertHistory)

	// Assets, Transfer, Multi-Chain Deposit/Withdraw, Bills & Proof of Reserves
	mux.HandleFunc("/api/v5/asset/overview", s.handleAssetOverview)
	mux.HandleFunc("/api/v5/asset/transfer", s.handleAssetTransfer)
	mux.HandleFunc("/api/v5/asset/deposit-address", s.handleDepositAddress)
	mux.HandleFunc("/api/v5/asset/deposit", s.handleDeposit)
	mux.HandleFunc("/api/v5/asset/withdraw", s.handleWithdraw)
	mux.HandleFunc("/api/v5/asset/history", s.handleDWHistory)
	mux.HandleFunc("/api/v5/asset/bills", s.handleBills)
	mux.HandleFunc("/api/v5/asset/por", s.handleProofOfReserves)
	mux.HandleFunc("/api/v5/account/reset-demo", s.handleResetDemo)

	// Auth, Profile, Security, KYC, Sub-Accounts & API Keys
	mux.HandleFunc("/api/v5/auth/register", s.handleRegister)
	mux.HandleFunc("/api/v5/auth/login", s.handleLogin)
	mux.HandleFunc("/api/v5/user/profile", s.handleProfile)
	mux.HandleFunc("/api/v5/user/account-mode", s.handleAccountMode)
	mux.HandleFunc("/api/v5/user/kyc", s.handleKYCUpgrade)
	mux.HandleFunc("/api/v5/user/totp-enable", s.handleTOTPEnable)
	mux.HandleFunc("/api/v5/user/anti-phishing", s.handleAntiPhishing)
	mux.HandleFunc("/api/v5/user/favorites", s.handleToggleFavorite)
	mux.HandleFunc("/api/v5/user/apikeys", s.handleAPIKeys)
	mux.HandleFunc("/api/v5/user/subaccounts", s.handleSubAccounts)

	// Serve built frontend SPA when StaticDir exists
	if s.StaticDir != "" {
		mux.HandleFunc("/", s.serveSPA)
	}

	return corsMiddleware(s.rateLimitMiddleware(s.authGuardMiddleware(mux)))
}

func (s *Server) rateLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			ip := r.RemoteAddr
			if idx := strings.LastIndex(ip, ":"); idx > 0 {
				ip = ip[:idx]
			}
			now := time.Now()
			s.rateMu.Lock()
			b, ok := s.rateBuckets[ip]
			if !ok {
				b = &ipBucket{tokens: 250, lastRef: now}
				s.rateBuckets[ip] = b
			}
			elapsed := now.Sub(b.lastRef).Seconds()
			b.tokens = math.Min(250, b.tokens+elapsed*120)
			b.lastRef = now
			if b.tokens < 1 {
				s.rateMu.Unlock()
				writeErr(w, http.StatusTooManyRequests, "rate limit exceeded")
				return
			}
			b.tokens -= 1
			s.rateMu.Unlock()
		}
		next.ServeHTTP(w, r)
	})
}

func isPublicRoute(path string) bool {
	return !strings.HasPrefix(path, "/api/v5/") ||
		strings.HasPrefix(path, "/api/v5/public/") ||
		strings.HasPrefix(path, "/api/v5/market/") ||
		strings.HasPrefix(path, "/api/v5/system/") ||
		strings.HasPrefix(path, "/api/v5/auth/")
}

func (s *Server) authGuardMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isPublicRoute(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		// Buffer body once so HMAC verification can read it without breaking handlers
		var raw []byte
		if r.Body != nil {
			raw, _ = io.ReadAll(io.LimitReader(r.Body, 2<<20))
			r.Body = io.NopCloser(bytes.NewReader(raw))
		}
		_, err := s.Auth.Authenticate(
			r.Header.Get("Authorization"),
			r.Header.Get("OK-ACCESS-KEY"),
			r.Header.Get("OK-ACCESS-SIGN"),
			r.Header.Get("OK-ACCESS-TIMESTAMP"),
			r.Header.Get("OK-ACCESS-PASSPHRASE"),
			r.Method,
			r.URL.RequestURI(),
			string(raw),
		)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, err.Error())
			return
		}
		next.ServeHTTP(w, r)
	})
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Demo-Mode, OK-ACCESS-KEY, OK-ACCESS-SIGN, OK-ACCESS-TIMESTAMP, OK-ACCESS-PASSPHRASE")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) serveSPA(w http.ResponseWriter, r *http.Request) {
	p := filepath.Join(s.StaticDir, filepath.Clean(r.URL.Path))
	if info, err := os.Stat(p); err == nil && !info.IsDir() {
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		http.ServeFile(w, r, p)
		return
	}
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
	http.ServeFile(w, r, filepath.Join(s.StaticDir, "index.html"))
}

func writeOK(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"code": "0",
		"msg":  "",
		"data": data,
	})
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"code": "1",
		"msg":  msg,
		"data": nil,
	})
}

func (s *Server) userContext(r *http.Request, rawBody []byte) (string, bool) {
	uid := s.Auth.ResolveUserID(
		r.Header.Get("Authorization"),
		r.Header.Get("OK-ACCESS-KEY"),
		r.Header.Get("OK-ACCESS-SIGN"),
		r.Header.Get("OK-ACCESS-TIMESTAMP"),
		r.Header.Get("OK-ACCESS-PASSPHRASE"),
		r.Method,
		r.URL.RequestURI(),
		string(rawBody),
	)
	isDemo := r.Header.Get("X-Demo-Mode") == "1" || r.URL.Query().Get("demo") == "1"
	return uid, isDemo
}

func readJSON(r *http.Request, dst any) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	if len(bytes.TrimSpace(raw)) == 0 {
		return raw, nil
	}
	return raw, json.Unmarshal(raw, dst)
}

// ===== PUBLIC & MARKET HANDLERS =====

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeOK(w, map[string]any{
		"status":        "operational",
		"engine":        "OKX-Grade FIFO Matching Engine v2.0",
		"feedStatus":    s.Engine.FeedStatus(),
		"instruments":   len(s.Engine.Instruments()),
		"insuranceFund": s.Derivatives.InsuranceFund(),
		"serverTimeMs":  domain.NowMs(),
	})
}

func (s *Server) handleInstruments(w http.ResponseWriter, r *http.Request) {
	instType := domain.InstType(strings.ToUpper(r.URL.Query().Get("instType")))
	all := s.Engine.Instruments()
	if instType == "" {
		writeOK(w, all)
		return
	}
	out := make([]domain.Instrument, 0)
	for _, i := range all {
		if i.InstType == instType {
			out = append(out, i)
		}
	}
	writeOK(w, out)
}

func (s *Server) handleVIPTiers(w http.ResponseWriter, r *http.Request) {
	writeOK(w, domain.VIPTiers)
}

func (s *Server) handleChains(w http.ResponseWriter, r *http.Request) {
	writeOK(w, domain.SupportedChains)
}

func (s *Server) handleNews(w http.ResponseWriter, r *http.Request) {
	if feed := s.Engine.Feed(); feed != nil {
		if live := feed.FetchOKXAnnouncements(); len(live) > 0 {
			writeOK(w, live)
			return
		}
	}
	writeOK(w, s.Auth.NewsFeed())
}

func (s *Server) handleFearGreed(w http.ResponseWriter, r *http.Request) {
	if feed := s.Engine.Feed(); feed != nil {
		writeOK(w, feed.FetchFearGreed())
		return
	}
	writeOK(w, []domain.FearGreedPoint{{Value: 50, Classification: "Neutral", Timestamp: domain.NowMs()}})
}

func (s *Server) handleFundingHistory(w http.ResponseWriter, r *http.Request) {
	instID := r.URL.Query().Get("instId")
	if instID == "" {
		instID = "BTC-USDT-SWAP"
	}
	writeOK(w, s.Engine.Feed().FetchFundingHistory(instID))
}

func (s *Server) handleLongShortRatio(w http.ResponseWriter, r *http.Request) {
	ccy := r.URL.Query().Get("ccy")
	if ccy == "" {
		ccy = "BTC"
	}
	writeOK(w, s.Engine.Feed().FetchLongShortRatio(ccy))
}

func (s *Server) handleEventCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		InstID      string  `json:"instId"`
		Direction   string  `json:"direction"`
		DurationSec int     `json:"durationSec"`
		Stake       float64 `json:"stake"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, isDemo := s.userContext(r, raw)
	c, err := s.Events.CreateContract(uid, isDemo, req.InstID, req.Direction, req.DurationSec, req.Stake)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, c)
}

func (s *Server) handleEventsList(w http.ResponseWriter, r *http.Request) {
	uid, isDemo := s.userContext(r, nil)
	writeOK(w, s.Events.UserContracts(uid, isDemo))
}

func (s *Server) handleAlerts(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		uid, _ := s.userContext(r, nil)
		writeOK(w, s.Events.UserAlerts(uid))
	case http.MethodPost:
		var req struct {
			InstID   string  `json:"instId"`
			TargetPx float64 `json:"targetPx"`
			Note     string  `json:"note"`
		}
		raw, err := readJSON(r, &req)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		uid, _ := s.userContext(r, raw)
		a, err := s.Events.CreateAlert(uid, req.InstID, req.TargetPx, req.Note)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeOK(w, a)
	case http.MethodDelete:
		uid, _ := s.userContext(r, nil)
		s.Events.DeleteAlert(uid, r.URL.Query().Get("alertId"))
		writeOK(w, map[string]any{"deleted": true})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "GET/POST/DELETE")
	}
}

func (s *Server) handleMarginBorrow(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Ccy    string  `json:"ccy"`
		Amount float64 `json:"amt"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, isDemo := s.userContext(r, raw)
	rec, err := s.Derivatives.MarginBorrow(uid, isDemo, req.Ccy, req.Amount)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, rec)
}

func (s *Server) handleMarginRepay(w http.ResponseWriter, r *http.Request) {
	var req struct {
		LoanID string `json:"loanId"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, isDemo := s.userContext(r, raw)
	rec, err := s.Derivatives.MarginRepay(uid, isDemo, req.LoanID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, rec)
}

func (s *Server) handleMarginLiabilities(w http.ResponseWriter, r *http.Request) {
	uid, isDemo := s.userContext(r, nil)
	writeOK(w, s.Derivatives.MarginLiabilities(uid, isDemo))
}

func (s *Server) handleTickers(w http.ResponseWriter, r *http.Request) {
	instType := domain.InstType(strings.ToUpper(r.URL.Query().Get("instType")))
	writeOK(w, s.Engine.AllTickers(instType))
}

func (s *Server) handleTicker(w http.ResponseWriter, r *http.Request) {
	instID := r.URL.Query().Get("instId")
	if instID == "" {
		instID = "BTC-USDT"
	}
	t, err := s.Engine.Ticker(instID)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeOK(w, t)
}

func (s *Server) handleMovers(w http.ResponseWriter, r *http.Request) {
	writeOK(w, s.Engine.GetTopMovers())
}

func (s *Server) handleOrderBook(w http.ResponseWriter, r *http.Request) {
	instID := r.URL.Query().Get("instId")
	if instID == "" {
		instID = "BTC-USDT"
	}
	depth, _ := strconv.Atoi(r.URL.Query().Get("sz"))
	if depth <= 0 {
		depth = 20
	}
	prec, _ := strconv.ParseFloat(r.URL.Query().Get("precision"), 64)
	snap, err := s.Engine.OrderBook(instID, depth, prec)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeOK(w, snap)
}

func (s *Server) handleRecentTrades(w http.ResponseWriter, r *http.Request) {
	instID := r.URL.Query().Get("instId")
	if instID == "" {
		instID = "BTC-USDT"
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = 40
	}
	trades, err := s.Engine.RecentTrades(instID, limit)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeOK(w, trades)
}

func (s *Server) handleCandles(w http.ResponseWriter, r *http.Request) {
	instID := r.URL.Query().Get("instId")
	if instID == "" {
		instID = "BTC-USDT"
	}
	bar := r.URL.Query().Get("bar")
	if bar == "" {
		bar = "15m"
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = 200
	}
	bars, err := s.Engine.Candles(instID, bar, limit)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeOK(w, bars)
}

// ===== CORE TRADING HANDLERS (SPOT + MARGIN + PERP + FUTURES) =====

type placeOrderReq struct {
	InstID          string            `json:"instId"`
	Side            domain.Side       `json:"side"`
	PosSide         domain.PosSide    `json:"posSide"`
	MarginMode      domain.MarginMode `json:"tdMode"`
	OrderType       domain.OrderType  `json:"ordType"`
	Price           float64           `json:"px"`
	Size            float64           `json:"sz"`
	Leverage        float64           `json:"lever"`
	ReduceOnly      bool              `json:"reduceOnly"`
	TriggerPrice    float64           `json:"triggerPx"`
	TriggerDir      string            `json:"triggerDir"`
	CallbackRatio   float64           `json:"callbackRatio"`
	TakeProfitPrice float64           `json:"tpTriggerPx"`
	StopLossPrice   float64           `json:"slTriggerPx"`
	VisibleSize     float64           `json:"visibleSz"`
	TWAPSlices      int               `json:"twapSlices"`
	TWAPIntervalSec int               `json:"twapIntervalSec"`
}

func (s *Server) handlePlaceOrder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var req placeOrderReq
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json: "+err.Error())
		return
	}
	uid, isDemo := s.userContext(r, raw)

	inst, ok := s.Engine.GetInstrument(req.InstID)
	if !ok {
		writeErr(w, http.StatusBadRequest, "unknown instrument: "+req.InstID)
		return
	}
	if req.Size <= 0 {
		writeErr(w, http.StatusBadRequest, "order size must be > 0")
		return
	}
	if req.OrderType == "" {
		req.OrderType = domain.OrderLimit
	}
	if req.OrderType == domain.OrderTWAP {
		// Launch a real time-sliced TWAP scheduler job!
		slices := req.TWAPSlices
		if slices < 2 || slices > 50 {
			slices = 5
		}
		ivSec := req.TWAPIntervalSec
		if ivSec < 2 || ivSec > 300 {
			ivSec = 4
		}
		job := s.startTWAPJob(uid, isDemo, req, slices, ivSec)
		writeOK(w, map[string]any{
			"order": domain.Order{
				OrderID:   job.TwapID,
				InstID:    job.InstID,
				Side:      job.Side,
				OrderType: domain.OrderTWAP,
				Size:      job.TotalSize,
				State:     domain.OrderLive,
				CreatedAt: job.CreatedAt,
			},
			"twap": job,
		})
		return
	}
	lastPx := s.Engine.GetPrice(req.InstID)
	if req.OrderType == domain.OrderLimit && req.Price <= 0 {
		req.Price = lastPx
	}

	ord := &domain.Order{
		UserID:          uid,
		IsDemo:          isDemo,
		InstID:          req.InstID,
		InstType:        inst.InstType,
		Side:            req.Side,
		PosSide:         req.PosSide,
		MarginMode:      req.MarginMode,
		OrderType:       req.OrderType,
		Price:           req.Price,
		Size:            req.Size,
		Leverage:        req.Leverage,
		ReduceOnly:      req.ReduceOnly,
		TriggerPrice:    req.TriggerPrice,
		TriggerDir:      req.TriggerDir,
		CallbackRatio:   req.CallbackRatio,
		TakeProfitPrice: req.TakeProfitPrice,
		StopLossPrice:   req.StopLossPrice,
		VisibleSize:     req.VisibleSize,
	}

	// SPOT settlement flow with strict freeze/settle/refund
	if inst.InstType == domain.InstSpot {
		lockCcy := inst.QuoteCcy
		var lockAmt float64
		if ord.Side == domain.SideBuy {
			refPx := ord.Price
			if ord.OrderType == domain.OrderMarket || refPx <= 0 {
				refPx = lastPx * 1.03
			}
			lockAmt = refPx * ord.Size * (1 + inst.TakerFee)
		} else {
			lockCcy = inst.BaseCcy
			lockAmt = ord.Size
		}

		if err := s.Ledger.Freeze(uid, isDemo, domain.BucketTrading, lockCcy, lockAmt); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}

		res, err := s.Engine.SubmitOrder(ord)
		if err != nil || res.Rejected {
			s.Ledger.Unfreeze(uid, isDemo, domain.BucketTrading, lockCcy, lockAmt)
			msg := res.RejectReason
			if err != nil {
				msg = err.Error()
			}
			writeErr(w, http.StatusBadRequest, msg)
			return
		}

		// Settle immediate fills against locked balance
		consumed := 0.0
		for _, tr := range res.Trades {
			if ord.Side == domain.SideBuy {
				cost := tr.Price*tr.Size + tr.TakerFee
				consumed += cost
				s.Ledger.ConsumeFrozen(uid, isDemo, domain.BucketTrading, inst.QuoteCcy, cost, tr.TakerFee, "trade_buy", inst.InstID, tr.TradeID, fmt.Sprintf("Buy %.6f %s @ %.4f", tr.Size, inst.BaseCcy, tr.Price))
				_ = s.Ledger.Credit(uid, isDemo, domain.BucketTrading, inst.BaseCcy, tr.Size, "trade_buy", inst.InstID, tr.TradeID, fmt.Sprintf("Receive %.6f %s", tr.Size, inst.BaseCcy))
			} else {
				consumed += tr.Size
				s.Ledger.ConsumeFrozen(uid, isDemo, domain.BucketTrading, inst.BaseCcy, tr.Size, 0, "trade_sell", inst.InstID, tr.TradeID, fmt.Sprintf("Sell %.6f %s @ %.4f", tr.Size, inst.BaseCcy, tr.Price))
				proceeds := math.Max(0, tr.Price*tr.Size-tr.TakerFee)
				_ = s.Ledger.Credit(uid, isDemo, domain.BucketTrading, inst.QuoteCcy, proceeds, "trade_sell", inst.InstID, tr.TradeID, fmt.Sprintf("Proceeds %.2f %s", proceeds, inst.QuoteCcy))
			}
		}

		leftLock := math.Max(0, lockAmt-consumed)
		if ord.State == domain.OrderFilled || ord.State == domain.OrderCanceled {
			if leftLock > 1e-10 {
				s.Ledger.Unfreeze(uid, isDemo, domain.BucketTrading, lockCcy, leftLock)
			}
		} else if leftLock > 1e-10 {
			s.lockMu.Lock()
			s.orderLocks[ord.OrderID] = &frozenLock{Ccy: lockCcy, Amount: leftLock, IsDemo: isDemo, UserID: uid}
			s.lockMu.Unlock()
		}

		writeOK(w, map[string]any{
			"order":  ord,
			"trades": res.Trades,
		})
		return
	}

	// DERIVATIVES (SWAP / FUTURES / PREMARKET) settlement flow with pre-order initial margin freezing
	posSide := ord.PosSide
	if posSide == "" || posSide == domain.PosNet {
		if ord.Side == domain.SideBuy {
			posSide = domain.PosLong
		} else {
			posSide = domain.PosShort
		}
	}
	isOpening := !ord.ReduceOnly && ((posSide == domain.PosLong && ord.Side == domain.SideBuy) ||
		(posSide == domain.PosShort && ord.Side == domain.SideSell))

	var derivLockAmt float64
	if isOpening {
		lev := ord.Leverage
		if lev <= 0 {
			lev = 10
		}
		if lev > float64(inst.MaxLeverage) {
			lev = float64(inst.MaxLeverage)
		}
		refPx := ord.Price
		if refPx <= 0 {
			refPx = ord.TriggerPrice
		}
		if refPx <= 0 {
			refPx = lastPx * 1.02
		}
		notional := refPx * ord.Size
		derivLockAmt = notional/lev + notional*inst.TakerFee
		if err := s.Ledger.Freeze(uid, isDemo, domain.BucketTrading, inst.SettleCcy, derivLockAmt); err != nil {
			writeErr(w, http.StatusBadRequest, "insufficient margin to place derivative order: "+err.Error())
			return
		}
	}

	res, err := s.Engine.SubmitOrder(ord)
	if err != nil || res.Rejected {
		if derivLockAmt > 0 {
			s.Ledger.Unfreeze(uid, isDemo, domain.BucketTrading, inst.SettleCcy, derivLockAmt)
		}
		msg := res.RejectReason
		if err != nil {
			msg = err.Error()
		}
		writeErr(w, http.StatusBadRequest, msg)
		return
	}

	// Release frozen margin proportionally for immediate fills before ApplyFill debits exact margin
	var releasedImmediate float64
	if derivLockAmt > 0 {
		if ord.State == domain.OrderFilled || ord.State == domain.OrderCanceled {
			releasedImmediate = derivLockAmt
		} else if ord.FilledSize > 0 && ord.Size > 0 {
			releasedImmediate = math.Min(derivLockAmt, derivLockAmt*(ord.FilledSize/ord.Size))
		}
		if releasedImmediate > 1e-10 {
			s.Ledger.Unfreeze(uid, isDemo, domain.BucketTrading, inst.SettleCcy, releasedImmediate)
		}
		leftLock := math.Max(0, derivLockAmt-releasedImmediate)
		if leftLock > 1e-10 && (ord.State == domain.OrderLive || ord.State == domain.OrderPartiallyFilled || ord.State == domain.OrderPendingTrigger) {
			s.lockMu.Lock()
			s.orderLocks[ord.OrderID] = &frozenLock{Ccy: inst.SettleCcy, Amount: leftLock, IsDemo: isDemo, UserID: uid}
			s.lockMu.Unlock()
		}
	}

	var updatedPos *domain.Position
	for _, tr := range res.Trades {
		pos, derr := s.Derivatives.ApplyFill(ord, tr.Price, tr.Size, tr.TakerFee)
		if derr != nil {
			s.releaseOrderLock(ord.OrderID)
			writeErr(w, http.StatusBadRequest, derr.Error())
			return
		}
		updatedPos = pos
	}

	writeOK(w, map[string]any{
		"order":    ord,
		"trades":   res.Trades,
		"position": updatedPos,
	})
}

func (s *Server) handleCancelOrder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var req struct {
		InstID  string `json:"instId"`
		OrderID string `json:"ordId"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, _ := s.userContext(r, raw)
	ord, err := s.Engine.CancelOrder(req.InstID, req.OrderID, uid)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.releaseOrderLock(req.OrderID)
	writeOK(w, ord)
}

func (s *Server) handleCancelAll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var req struct {
		InstID string `json:"instId"`
	}
	raw, _ := readJSON(r, &req)
	uid, _ := s.userContext(r, raw)
	canceled := s.Engine.CancelAllOrders(uid, req.InstID)
	for _, o := range canceled {
		s.releaseOrderLock(o.OrderID)
	}
	writeOK(w, map[string]any{"canceled": len(canceled)})
}

func (s *Server) releaseOrderLock(orderID string) {
	s.lockMu.Lock()
	lk, ok := s.orderLocks[orderID]
	if ok {
		delete(s.orderLocks, orderID)
	}
	s.lockMu.Unlock()
	if ok && lk.Amount > 0 {
		s.Ledger.Unfreeze(lk.UserID, lk.IsDemo, domain.BucketTrading, lk.Ccy, lk.Amount)
	}
}

func (s *Server) handlePendingOrders(w http.ResponseWriter, r *http.Request) {
	uid, isDemo := s.userContext(r, nil)
	instID := r.URL.Query().Get("instId")
	writeOK(w, s.Engine.UserOrders(uid, isDemo, true, instID))
}

func (s *Server) handleOrderHistory(w http.ResponseWriter, r *http.Request) {
	uid, isDemo := s.userContext(r, nil)
	instID := r.URL.Query().Get("instId")
	writeOK(w, s.Engine.UserOrders(uid, isDemo, false, instID))
}

func (s *Server) handleUserFills(w http.ResponseWriter, r *http.Request) {
	uid, isDemo := s.userContext(r, nil)
	instID := r.URL.Query().Get("instId")
	writeOK(w, s.Engine.UserFills(uid, isDemo, instID))
}

func (s *Server) startTWAPJob(uid string, isDemo bool, req placeOrderReq, slices, intervalSec int) *domain.TWAPJob {
	now := domain.NowMs()
	job := &domain.TWAPJob{
		TwapID:      fmt.Sprintf("TWAP%d", twapSeq.Add(1)),
		UserID:      uid,
		IsDemo:      isDemo,
		InstID:      req.InstID,
		Side:        req.Side,
		PosSide:     req.PosSide,
		MarginMode:  req.MarginMode,
		Leverage:    req.Leverage,
		TotalSize:   req.Size,
		Slices:      slices,
		IntervalSec: intervalSec,
		State:       "running",
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	s.twapMu.Lock()
	s.twapJobs[job.TwapID] = job
	s.twapMu.Unlock()

	go s.runTWAPJob(job)

	cp := *job
	return &cp
}

func (s *Server) runTWAPJob(job *domain.TWAPJob) {
	sliceQty := job.TotalSize / float64(job.Slices)
	s.twapMu.RLock()
	startIdx := job.CompletedSlices
	s.twapMu.RUnlock()
	for i := startIdx; i < job.Slices; i++ {
		if i > startIdx {
			select {
			case <-s.stopCh:
				return
			case <-time.After(time.Duration(job.IntervalSec) * time.Second):
			}
		}
		s.twapMu.RLock()
		canceled := job.State != "running"
		s.twapMu.RUnlock()
		if canceled {
			return
		}
		inst, ok := s.Engine.GetInstrument(job.InstID)
		if !ok {
			return
		}
		ord := &domain.Order{
			UserID:     job.UserID,
			IsDemo:     job.IsDemo,
			InstID:     job.InstID,
			InstType:   inst.InstType,
			Side:       job.Side,
			PosSide:    job.PosSide,
			MarginMode: job.MarginMode,
			OrderType:  domain.OrderMarket,
			Size:       sliceQty,
			Leverage:   job.Leverage,
		}
		if inst.InstType == domain.InstSpot {
			lastPx := s.Engine.GetPrice(job.InstID)
			lockCcy := inst.BaseCcy
			lockAmt := sliceQty
			if ord.Side == domain.SideBuy {
				lockCcy = inst.QuoteCcy
				lockAmt = lastPx * 1.03 * sliceQty * (1 + inst.TakerFee)
			}
			if err := s.Ledger.Freeze(job.UserID, job.IsDemo, domain.BucketTrading, lockCcy, lockAmt); err != nil {
				continue
			}
			res, err := s.Engine.SubmitOrder(ord)
			if err != nil {
				s.Ledger.Unfreeze(job.UserID, job.IsDemo, domain.BucketTrading, lockCcy, lockAmt)
				continue
			}
			consumed := 0.0
			for _, tr := range res.Trades {
				if ord.Side == domain.SideBuy {
					cost := tr.Price*tr.Size + tr.TakerFee
					consumed += cost
					s.Ledger.ConsumeFrozen(job.UserID, job.IsDemo, domain.BucketTrading, inst.QuoteCcy, cost, tr.TakerFee, "twap_buy", inst.InstID, tr.TradeID, "TWAP slice buy")
					_ = s.Ledger.Credit(job.UserID, job.IsDemo, domain.BucketTrading, inst.BaseCcy, tr.Size, "twap_buy", inst.InstID, tr.TradeID, "TWAP slice receive")
				} else {
					consumed += tr.Size
					s.Ledger.ConsumeFrozen(job.UserID, job.IsDemo, domain.BucketTrading, inst.BaseCcy, tr.Size, 0, "twap_sell", inst.InstID, tr.TradeID, "TWAP slice sell")
					_ = s.Ledger.Credit(job.UserID, job.IsDemo, domain.BucketTrading, inst.QuoteCcy, math.Max(0, tr.Price*tr.Size-tr.TakerFee), "twap_sell", inst.InstID, tr.TradeID, "TWAP slice proceeds")
				}
				s.updateTWAPStats(job, tr.Price, tr.Size)
			}
			if left := math.Max(0, lockAmt-consumed); left > 1e-10 {
				s.Ledger.Unfreeze(job.UserID, job.IsDemo, domain.BucketTrading, lockCcy, left)
			}
		} else {
			res, err := s.Engine.SubmitOrder(ord)
			if err == nil {
				for _, tr := range res.Trades {
					_, _ = s.Derivatives.ApplyFill(ord, tr.Price, tr.Size, tr.TakerFee)
					s.updateTWAPStats(job, tr.Price, tr.Size)
				}
			}
		}
		s.twapMu.Lock()
		job.CompletedSlices++
		job.UpdatedAt = domain.NowMs()
		if job.CompletedSlices >= job.Slices && job.State == "running" {
			job.State = "completed"
		}
		s.twapMu.Unlock()
	}
}

func (s *Server) updateTWAPStats(job *domain.TWAPJob, px, sz float64) {
	s.twapMu.Lock()
	defer s.twapMu.Unlock()
	job.AvgPrice = (job.AvgPrice*job.FilledSize + px*sz) / (job.FilledSize + sz)
	job.FilledSize += sz
	job.UpdatedAt = domain.NowMs()
}

func (s *Server) handleTWAPOrders(w http.ResponseWriter, r *http.Request) {
	uid, isDemo := s.userContext(r, nil)
	s.twapMu.RLock()
	out := make([]domain.TWAPJob, 0)
	for _, j := range s.twapJobs {
		if j.UserID == uid && j.IsDemo == isDemo {
			out = append(out, *j)
		}
	}
	s.twapMu.RUnlock()
	writeOK(w, out)
}

func (s *Server) handleTWAPCancel(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TwapID string `json:"twapId"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, _ := s.userContext(r, raw)
	s.twapMu.Lock()
	j, ok := s.twapJobs[req.TwapID]
	if !ok || j.UserID != uid {
		s.twapMu.Unlock()
		writeErr(w, http.StatusNotFound, "TWAP job not found")
		return
	}
	j.State = "canceled"
	j.UpdatedAt = domain.NowMs()
	cp := *j
	s.twapMu.Unlock()
	writeOK(w, cp)
}

func (s *Server) handleReversePosition(w http.ResponseWriter, r *http.Request) {
	var req struct {
		InstID  string         `json:"instId"`
		PosSide domain.PosSide `json:"posSide"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, isDemo := s.userContext(r, raw)
	pos, err := s.Derivatives.ReversePosition(uid, isDemo, req.InstID, req.PosSide)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, pos)
}

// ===== DERIVATIVES & OPTIONS HANDLERS =====

func (s *Server) handlePositions(w http.ResponseWriter, r *http.Request) {
	uid, isDemo := s.userContext(r, nil)
	writeOK(w, s.Derivatives.Positions(uid, isDemo))
}

func (s *Server) handleClosePosition(w http.ResponseWriter, r *http.Request) {
	var req struct {
		InstID  string         `json:"instId"`
		PosSide domain.PosSide `json:"posSide"`
		Ratio   float64        `json:"ratio"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, isDemo := s.userContext(r, raw)
	pos, err := s.Derivatives.ClosePositionMarket(uid, isDemo, req.InstID, req.PosSide, req.Ratio)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, pos)
}

func (s *Server) handlePositionTPSL(w http.ResponseWriter, r *http.Request) {
	var req struct {
		InstID  string         `json:"instId"`
		PosSide domain.PosSide `json:"posSide"`
		TP      float64        `json:"tpTriggerPx"`
		SL      float64        `json:"slTriggerPx"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, isDemo := s.userContext(r, raw)
	pos, err := s.Derivatives.SetPositionTPSL(uid, isDemo, req.InstID, req.PosSide, req.TP, req.SL)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, pos)
}

func (s *Server) handlePositionMargin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		InstID  string         `json:"instId"`
		PosSide domain.PosSide `json:"posSide"`
		Delta   float64        `json:"delta"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, isDemo := s.userContext(r, raw)
	pos, err := s.Derivatives.AdjustMargin(uid, isDemo, req.InstID, req.PosSide, req.Delta)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, pos)
}

func (s *Server) handleInsuranceFund(w http.ResponseWriter, r *http.Request) {
	writeOK(w, map[string]any{"balanceUsd": s.Derivatives.InsuranceFund(), "ccy": "USDT"})
}

func (s *Server) handleOptionChain(w http.ResponseWriter, r *http.Request) {
	uly := r.URL.Query().Get("uly")
	if uly == "" {
		uly = "BTC"
	}
	contracts, expiries := s.Derivatives.OptionChain(uly)
	writeOK(w, map[string]any{
		"underlying": uly,
		"spotPx":     s.Engine.GetUSDPrice(uly),
		"expiries":   expiries,
		"contracts":  contracts,
	})
}

func (s *Server) handleOptionOrder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		InstID     string      `json:"instId"`
		Underlying string      `json:"uly"`
		Expiry     string      `json:"expiry"`
		OptionType string      `json:"optType"`
		Strike     float64     `json:"strike"`
		Side       domain.Side `json:"side"`
		Contracts  float64     `json:"contracts"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, isDemo := s.userContext(r, raw)
	op, err := s.Derivatives.TradeOption(uid, isDemo, req.InstID, req.Underlying, req.Expiry, req.OptionType, req.Strike, req.Side, req.Contracts)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, op)
}

func (s *Server) handleOptionPositions(w http.ResponseWriter, r *http.Request) {
	uid, isDemo := s.userContext(r, nil)
	writeOK(w, s.Derivatives.OptionPositions(uid, isDemo))
}

func (s *Server) handleOptionClose(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, isDemo := s.userContext(r, raw)
	if err := s.Derivatives.CloseOptionPosition(uid, isDemo, req.ID); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, map[string]any{"closed": req.ID})
}

// ===== BOTS HANDLERS =====

func (s *Server) handleBotsMarketplace(w http.ResponseWriter, r *http.Request) {
	writeOK(w, s.Bots.Marketplace())
}

func (s *Server) handleBotCreate(w http.ResponseWriter, r *http.Request) {
	var req bots.CreateBotRequest
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, isDemo := s.userContext(r, raw)
	bot, err := s.Bots.CreateBot(uid, isDemo, req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, bot)
}

func (s *Server) handleBotStop(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BotID string `json:"botId"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, isDemo := s.userContext(r, raw)
	bot, err := s.Bots.StopBot(uid, isDemo, req.BotID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, bot)
}

func (s *Server) handleBotsList(w http.ResponseWriter, r *http.Request) {
	uid, isDemo := s.userContext(r, nil)
	writeOK(w, s.Bots.UserBots(uid, isDemo))
}

// ===== COPY TRADING HANDLERS =====

func (s *Server) handleLeadTraders(w http.ResponseWriter, r *http.Request) {
	writeOK(w, s.Copy.LeadTraders(r.URL.Query().Get("sort")))
}

func (s *Server) handleFollowTrader(w http.ResponseWriter, r *http.Request) {
	var req copytrading.FollowRequest
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, isDemo := s.userContext(r, raw)
	rel, err := s.Copy.FollowTrader(uid, isDemo, req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, rel)
}

func (s *Server) handleStopCopy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CopyID string `json:"copyId"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, isDemo := s.userContext(r, raw)
	rel, err := s.Copy.StopCopy(uid, isDemo, req.CopyID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, rel)
}

func (s *Server) handleMyCopies(w http.ResponseWriter, r *http.Request) {
	uid, isDemo := s.userContext(r, nil)
	writeOK(w, s.Copy.UserCopies(uid, isDemo))
}

// ===== EARN & LOANS HANDLERS =====

func (s *Server) handleEarnProducts(w http.ResponseWriter, r *http.Request) {
	writeOK(w, s.Earn.Products(r.URL.Query().Get("category")))
}

func (s *Server) handleEarnSubscribe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProductID string  `json:"productId"`
		Amount    float64 `json:"amt"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, isDemo := s.userContext(r, raw)
	sub, err := s.Earn.Subscribe(uid, isDemo, req.ProductID, req.Amount)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, sub)
}

func (s *Server) handleEarnRedeem(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SubID string `json:"subId"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, isDemo := s.userContext(r, raw)
	sub, err := s.Earn.Redeem(uid, isDemo, req.SubID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, sub)
}

func (s *Server) handleEarnPositions(w http.ResponseWriter, r *http.Request) {
	uid, isDemo := s.userContext(r, nil)
	writeOK(w, s.Earn.Subscriptions(uid, isDemo))
}

func (s *Server) handleLoanBorrow(w http.ResponseWriter, r *http.Request) {
	var req earn.BorrowRequest
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, isDemo := s.userContext(r, raw)
	ln, err := s.Earn.Borrow(uid, isDemo, req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, ln)
}

func (s *Server) handleLoanRepay(w http.ResponseWriter, r *http.Request) {
	var req struct {
		LoanID string `json:"loanId"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, isDemo := s.userContext(r, raw)
	ln, err := s.Earn.RepayLoan(uid, isDemo, req.LoanID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, ln)
}

func (s *Server) handleLoanPositions(w http.ResponseWriter, r *http.Request) {
	uid, isDemo := s.userContext(r, nil)
	writeOK(w, s.Earn.Loans(uid, isDemo))
}

// ===== P2P & CONVERT HANDLERS =====

func (s *Server) handleP2PAds(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	writeOK(w, s.P2P.ListAds(q.Get("side"), q.Get("crypto"), q.Get("fiat")))
}

func (s *Server) handleP2PPublishAd(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Side           string   `json:"side"`
		CryptoCcy      string   `json:"cryptoCcy"`
		FiatCcy        string   `json:"fiatCcy"`
		Price          float64  `json:"price"`
		Available      float64  `json:"available"`
		MinLimit       float64  `json:"minLimit"`
		MaxLimit       float64  `json:"maxLimit"`
		PaymentMethods []string `json:"paymentMethods"`
		Terms          string   `json:"terms"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, _ := s.userContext(r, raw)
	u := s.Auth.GetUser(uid)
	ad, err := s.P2P.PublishAd(u.Nickname, req.Side, req.CryptoCcy, req.FiatCcy, req.Price, req.Available, req.MinLimit, req.MaxLimit, req.PaymentMethods, req.Terms)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, ad)
}

func (s *Server) handleP2PCreateOrder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AdID          string  `json:"adId"`
		FiatAmount    float64 `json:"fiatAmt"`
		PaymentMethod string  `json:"paymentMethod"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, isDemo := s.userContext(r, raw)
	ord, err := s.P2P.CreateOrder(uid, isDemo, req.AdID, req.FiatAmount, req.PaymentMethod)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, ord)
}

func (s *Server) handleP2POrderAction(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OrderID string `json:"orderId"`
		Action  string `json:"action"` // mark_paid, release, cancel, appeal
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, isDemo := s.userContext(r, raw)
	ord, err := s.P2P.UpdateOrderState(uid, isDemo, req.OrderID, req.Action)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, ord)
}

func (s *Server) handleP2PChat(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OrderID string `json:"orderId"`
		Content string `json:"content"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, _ := s.userContext(r, raw)
	ord, err := s.P2P.SendChat(uid, req.OrderID, req.Content)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, ord)
}

func (s *Server) handleP2POrders(w http.ResponseWriter, r *http.Request) {
	uid, _ := s.userContext(r, nil)
	writeOK(w, s.P2P.UserOrders(uid))
}

func (s *Server) handleConvertQuote(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FromCcy string  `json:"fromCcy"`
		ToCcy   string  `json:"toCcy"`
		FromAmt float64 `json:"fromAmt"`
	}
	if _, err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	q, err := s.P2P.RequestConvertQuote(req.FromCcy, req.ToCcy, req.FromAmt)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, q)
}

func (s *Server) handleConvertExecute(w http.ResponseWriter, r *http.Request) {
	var req struct {
		QuoteID string `json:"quoteId"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, isDemo := s.userContext(r, raw)
	rec, err := s.P2P.ExecuteConvert(uid, isDemo, req.QuoteID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, rec)
}

func (s *Server) handleConvertHistory(w http.ResponseWriter, r *http.Request) {
	uid, _ := s.userContext(r, nil)
	writeOK(w, s.P2P.ConvertHistory(uid))
}

// ===== ASSETS, TRANSFER, DEPOSIT/WITHDRAW & POR HANDLERS =====

func (s *Server) handleAssetOverview(w http.ResponseWriter, r *http.Request) {
	uid, isDemo := s.userContext(r, nil)
	bucket := domain.AccountBucket(r.URL.Query().Get("bucket"))
	writeOK(w, s.Ledger.AccountOverview(uid, isDemo, bucket))
}

func (s *Server) handleAssetTransfer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Ccy    string               `json:"ccy"`
		From   domain.AccountBucket `json:"from"`
		To     domain.AccountBucket `json:"to"`
		Amount float64              `json:"amt"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, isDemo := s.userContext(r, raw)
	if err := s.Ledger.Transfer(uid, isDemo, req.Ccy, req.From, req.To, req.Amount); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, s.Ledger.AccountOverview(uid, isDemo, ""))
}

func (s *Server) handleDepositAddress(w http.ResponseWriter, r *http.Request) {
	uid, _ := s.userContext(r, nil)
	ccy := r.URL.Query().Get("ccy")
	if ccy == "" {
		ccy = "USDT"
	}
	chain := r.URL.Query().Get("chain")
	if chain == "" {
		chain = "TRC20"
	}
	writeOK(w, map[string]any{
		"ccy":     ccy,
		"chain":   chain,
		"address": ledger.DepositAddressFor(uid, ccy, chain),
	})
}

func (s *Server) handleDeposit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Ccy    string  `json:"ccy"`
		Chain  string  `json:"chain"`
		Amount float64 `json:"amt"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, isDemo := s.userContext(r, raw)
	rec, err := s.Ledger.SimulateDeposit(uid, isDemo, req.Ccy, req.Chain, req.Amount)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, rec)
}

func (s *Server) handleWithdraw(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Ccy     string  `json:"ccy"`
		Chain   string  `json:"chain"`
		Address string  `json:"addr"`
		Amount  float64 `json:"amt"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, isDemo := s.userContext(r, raw)
	rec, err := s.Ledger.Withdraw(uid, isDemo, req.Ccy, req.Chain, req.Address, req.Amount)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, rec)
}

func (s *Server) handleDWHistory(w http.ResponseWriter, r *http.Request) {
	uid, isDemo := s.userContext(r, nil)
	writeOK(w, s.Ledger.DepositWithdrawHistory(uid, isDemo))
}

func (s *Server) handleBills(w http.ResponseWriter, r *http.Request) {
	uid, isDemo := s.userContext(r, nil)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = 80
	}
	writeOK(w, s.Ledger.Bills(uid, isDemo, limit))
}

func (s *Server) handleProofOfReserves(w http.ResponseWriter, r *http.Request) {
	uid, _ := s.userContext(r, nil)
	writeOK(w, s.Ledger.GenerateProofOfReserves(uid))
}

func (s *Server) handleResetDemo(w http.ResponseWriter, r *http.Request) {
	uid, _ := s.userContext(r, nil)
	s.Ledger.ResetDemo(uid)
	writeOK(w, s.Ledger.AccountOverview(uid, true, ""))
}

// ===== AUTH, SECURITY, KYC, SUB-ACCOUNTS & API KEYS =====

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Nickname string `json:"nickname"`
	}
	if _, err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	u, tok, err := s.Auth.Register(req.Email, req.Password, req.Nickname)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, map[string]any{"user": u, "token": tok})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if _, err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	u, tok, err := s.Auth.Login(req.Email, req.Password)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, err.Error())
		return
	}
	writeOK(w, map[string]any{"user": u, "token": tok})
}

func (s *Server) handleProfile(w http.ResponseWriter, r *http.Request) {
	uid, _ := s.userContext(r, nil)
	writeOK(w, s.Auth.GetUser(uid))
}

func (s *Server) handleAccountMode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mode domain.AccountMode `json:"acctLv"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, _ := s.userContext(r, raw)
	u, err := s.Auth.UpdateAccountMode(uid, req.Mode)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, u)
}

func (s *Server) handleKYCUpgrade(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Level int `json:"kycLv"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, _ := s.userContext(r, raw)
	u, err := s.Auth.UpgradeKYC(uid, req.Level)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, u)
}

func (s *Server) handleTOTPEnable(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, _ := s.userContext(r, raw)
	ok, curCode, err := s.Auth.EnableTOTP(uid, req.Code)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error()+" (demo code: "+curCode+" or 123456)")
		return
	}
	writeOK(w, map[string]any{"enabled": ok})
}

func (s *Server) handleAntiPhishing(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, _ := s.userContext(r, raw)
	u, err := s.Auth.UpdateAntiPhishing(uid, req.Code)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeOK(w, u)
}

func (s *Server) handleToggleFavorite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		InstID string `json:"instId"`
	}
	raw, err := readJSON(r, &req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	uid, _ := s.userContext(r, raw)
	writeOK(w, s.Auth.ToggleFavorite(uid, req.InstID))
}

func (s *Server) handleAPIKeys(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		uid, _ := s.userContext(r, nil)
		writeOK(w, s.Auth.ListAPIKeys(uid))
	case http.MethodPost:
		var req struct {
			Label       string   `json:"label"`
			Passphrase  string   `json:"passphrase"`
			Permissions []string `json:"permissions"`
			IPWhitelist []string `json:"ipWhitelist"`
		}
		raw, err := readJSON(r, &req)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		uid, _ := s.userContext(r, raw)
		k, err := s.Auth.CreateAPIKey(uid, req.Label, req.Passphrase, req.Permissions, req.IPWhitelist)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeOK(w, k)
	case http.MethodDelete:
		uid, _ := s.userContext(r, nil)
		keyID := r.URL.Query().Get("keyId")
		if err := s.Auth.DeleteAPIKey(uid, keyID); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeOK(w, map[string]any{"deleted": keyID})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "GET/POST/DELETE")
	}
}

func (s *Server) handleSubAccounts(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		uid, _ := s.userContext(r, nil)
		writeOK(w, s.Auth.ListSubAccounts(uid))
	case http.MethodPost:
		var req struct {
			Label string `json:"label"`
			Type  string `json:"type"`
		}
		raw, err := readJSON(r, &req)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		uid, _ := s.userContext(r, raw)
		sub, err := s.Auth.CreateSubAccount(uid, req.Label, req.Type)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeOK(w, sub)
	default:
		writeErr(w, http.StatusMethodNotAllowed, "GET/POST")
	}
}
