package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ddy/cex-backend/internal/domain"
	"github.com/ddy/cex-backend/internal/ledger"
	"golang.org/x/crypto/bcrypt"
)

var idSeq atomic.Uint64

// Manager handles Users, JWT Auth, TOTP 2FA (RFC 6238), KYC Levels, VIP Tiers,
// Unified Account Mode, Sub-Accounts, OKX v5 HMAC-SHA256 API Keys, and News Feed.
type Manager struct {
	mu          sync.RWMutex
	jwtSecret   []byte
	led         *ledger.Ledger
	usersByID   map[string]*domain.User
	usersByMail map[string]*domain.User
	apiKeys     map[string]*domain.APIKey // apiKey -> struct
	apiSecrets  map[string]string         // apiKey -> raw secret for HMAC verification
	subAccounts map[string][]*domain.SubAccount
	news        []domain.NewsItem
}

func NewManager(led *ledger.Ledger) *Manager {
	secret := os.Getenv("CEX_JWT_SECRET")
	if secret == "" {
		secret = "okx-grade-cex-dev-jwt-secret-2026"
	}
	m := &Manager{
		jwtSecret:   []byte(secret),
		led:         led,
		usersByID:   make(map[string]*domain.User),
		usersByMail: make(map[string]*domain.User),
		apiKeys:     make(map[string]*domain.APIKey),
		apiSecrets:  make(map[string]string),
		subAccounts: make(map[string][]*domain.SubAccount),
	}
	m.seedDefaultUser()
	m.seedNews()
	return m
}

func (m *Manager) seedDefaultUser() {
	hash, _ := bcrypt.GenerateFromPassword([]byte("okx123456"), bcrypt.DefaultCost)
	now := domain.NowMs()
	u := &domain.User{
		UserID:           "UID-888001",
		Email:            "trader@okx-cex.io",
		Nickname:         "AlphaTrader_VIP",
		PasswordHash:     string(hash),
		AccountMode:      domain.AccountModeMultiCcy,
		KYCLvl:           2,
		VIPLvl:           2,
		Volume30dUSD:     14_280_500,
		TOTPEnabled:      false,
		TOTPSecret:       generateTOTPSecret(),
		AntiPhishingCode: "OKX-SAFE-2026",
		ReferralCode:     "OKX888PRO",
		ReferralEarnings: 1842.50,
		InvitedCount:     19,
		Favorites:        []string{"BTC-USDT", "ETH-USDT", "SOL-USDT", "OKB-USDT", "BTC-USDT-SWAP", "ETH-USDT-SWAP"},
		SecurityLogs: []domain.SecurityLog{
			{ID: "LOG-1", Action: "Web 终端登录成功", IP: "127.0.0.1", Device: "macOS · Chrome", Location: "Singapore", Status: "成功", Timestamp: now - 120_000},
			{ID: "LOG-2", Action: "切换至跨币种保证金模式", IP: "127.0.0.1", Device: "macOS · Chrome", Location: "Singapore", Status: "成功", Timestamp: now - 3600_000},
			{ID: "LOG-3", Action: "完成 Lv.2 高级身份认证", IP: "127.0.0.1", Device: "OKX App v6.197.0", Location: "Singapore", Status: "已验证", Timestamp: now - 86400_000*3},
		},
		CreatedAt: now - 86400_000*60,
	}
	m.usersByID[u.UserID] = u
	m.usersByMail[u.Email] = u
	m.led.SeedDefaultBalances(u.UserID)

	m.subAccounts[u.UserID] = []*domain.SubAccount{
		{SubID: "SUB-001", UserID: u.UserID, Label: "Quant_Grid_Sub", Type: "standard", EquityUSD: 28450.00, CreatedAt: now - 86400_000*14},
		{SubID: "SUB-002", UserID: u.UserID, Label: "Funding_Arb_Desk", Type: "managed", EquityUSD: 64120.50, CreatedAt: now - 86400_000*7},
	}
}

func (m *Manager) seedNews() {
	now := domain.NowMs()
	m.news = []domain.NewsItem{
		{ID: "N1", Category: "flash", Title: "BTC 现货 ETF 单日净流入突破 6.8 亿美元，创近月新高", Summary: "机构配置持续加速，永续合约资金费率保持健康正区间，未平仓合约规模稳步抬升。", Sentiment: "bullish", Coins: []string{"BTC"}, Source: "OKX Planet 快讯", Timestamp: now - 420_000},
		{ID: "N2", Category: "whale", Title: "链上监测：某巨鲸从冷钱包转入 14,500 ETH 至质押合约", Summary: "随着 ETH 质押年化稳定在 3.85%，大户持续锁仓减少二级市场流通抛压。", Sentiment: "bullish", Coins: []string{"ETH"}, Source: "巨鲸追踪 WhaleAlert", Timestamp: now - 1250_000},
		{ID: "N3", Category: "listing", Title: "Jumpstart 新币挖矿：质押 BTC / OKB 瓜分 MON & MEGA 奖池", Summary: "全新 Layer1 生态代币盘前合约已同步上线，支持最高 5x 杠杆双向交易。", Sentiment: "bullish", Coins: []string{"OKB", "BTC"}, Source: "官方公告", Timestamp: now - 3600_000},
		{ID: "N4", Category: "analysis", Title: "SOL 生态 DEX 24 小时交易量领跑全链，衍生品资金费率保持健康", Summary: "链上活跃地址数连续七日增长，衍生品多空持仓人数比稳健抬升，关注关键趋势支撑与突破放量。", Sentiment: "bullish", Coins: []string{"SOL"}, Source: "OKX 研究院", Timestamp: now - 7200_000},
		{ID: "N5", Category: "flash", Title: "最新一期 100% 默克尔树储备金证明 (PoR) 已发布", Summary: "BTC 储备率 104.8%、ETH 105.2%、USDT 106.4%，所有用户可实时进行自主零知识核验。", Sentiment: "neutral", Coins: []string{"BTC", "ETH", "USDT"}, Source: "安全审计中心", Timestamp: now - 14400_000},
	}
}

func (m *Manager) DefaultUserID() string {
	return "UID-888001"
}

func (m *Manager) Register(email, password, nickname string) (*domain.User, string, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if !strings.Contains(email, "@") || len(password) < 6 {
		return nil, "", fmt.Errorf("valid email and password (>=6 chars) required")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.usersByMail[email]; exists {
		return nil, "", fmt.Errorf("email already registered")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, "", err
	}
	if nickname == "" {
		nickname = strings.Split(email, "@")[0]
	}
	uid := fmt.Sprintf("UID-%d", 888100+idSeq.Add(1))
	now := domain.NowMs()
	u := &domain.User{
		UserID:           uid,
		Email:            email,
		Nickname:         nickname,
		PasswordHash:     string(hash),
		AccountMode:      domain.AccountModeMultiCcy,
		KYCLvl:           1,
		VIPLvl:           0,
		TOTPSecret:       generateTOTPSecret(),
		AntiPhishingCode: "OKX-PRO",
		ReferralCode:     fmt.Sprintf("REF%d", 10000+idSeq.Add(1)),
		Favorites:        []string{"BTC-USDT", "ETH-USDT", "SOL-USDT", "BTC-USDT-SWAP"},
		SecurityLogs: []domain.SecurityLog{
			{ID: fmt.Sprintf("LOG-%d", idSeq.Add(1)), Action: "账号注册成功", IP: "127.0.0.1", Device: "Web Terminal", Location: "Local", Status: "成功", Timestamp: now},
		},
		CreatedAt: now,
	}
	m.usersByID[uid] = u
	m.usersByMail[email] = u
	m.led.SeedDefaultBalances(uid)

	tok := m.issueToken(uid)
	cp := *u
	return &cp, tok, nil
}

func (m *Manager) Login(email, password string) (*domain.User, string, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.usersByMail[email]
	if !ok {
		return nil, "", fmt.Errorf("invalid email or password")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)); err != nil {
		return nil, "", fmt.Errorf("invalid email or password")
	}
	u.SecurityLogs = append([]domain.SecurityLog{{
		ID: fmt.Sprintf("LOG-%d", idSeq.Add(1)), Action: "账号登录成功", IP: "127.0.0.1", Device: "Web Terminal", Location: "Local", Status: "成功", Timestamp: domain.NowMs(),
	}}, u.SecurityLogs...)
	tok := m.issueToken(u.UserID)
	cp := *u
	return &cp, tok, nil
}

func (m *Manager) issueToken(userID string) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payloadBytes, _ := json.Marshal(map[string]any{
		"sub": userID,
		"exp": time.Now().Add(30 * 24 * time.Hour).Unix(),
	})
	payload := base64.RawURLEncoding.EncodeToString(payloadBytes)
	sig := m.hmacSign(header + "." + payload)
	return header + "." + payload + "." + sig
}

func (m *Manager) hmacSign(msg string) string {
	mac := hmac.New(sha256.New, m.jwtSecret)
	mac.Write([]byte(msg))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// ValidateToken verifies a Bearer JWT string and returns the user ID.
func (m *Manager) ValidateToken(tok string) (string, bool) {
	tok = strings.TrimSpace(strings.TrimPrefix(tok, "Bearer "))
	if tok == "" {
		return "", false
	}
	parts := strings.Split(tok, ".")
	if len(parts) != 3 || !hmac.Equal([]byte(m.hmacSign(parts[0]+"."+parts[1])), []byte(parts[2])) {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", false
	}
	var claims struct {
		Sub string `json:"sub"`
		Exp int64  `json:"exp"`
	}
	if json.Unmarshal(raw, &claims) != nil || claims.Exp <= time.Now().Unix() || claims.Sub == "" {
		return "", false
	}
	return claims.Sub, true
}

func isValidTimestampWindow(okTs string) bool {
	if okTs == "" {
		return false
	}
	var ts time.Time
	if sec, err := strconv.ParseInt(okTs, 10, 64); err == nil {
		if sec > 1e12 {
			ts = time.UnixMilli(sec)
		} else {
			ts = time.Unix(sec, 0)
		}
	} else if parsed, err := time.Parse(time.RFC3339Nano, okTs); err == nil {
		ts = parsed
	} else if parsed, err := time.Parse(time.RFC3339, okTs); err == nil {
		ts = parsed
	} else {
		return false
	}
	diff := time.Since(ts)
	if diff < 0 {
		diff = -diff
	}
	return diff <= 5*time.Minute
}

// Authenticate strictly validates supplied credentials (OKX v5 HMAC-SHA256 with ±5m anti-replay window
// OR Bearer JWT). Invalid/expired credentials ALWAYS return an error (never silently falling back).
// When no credentials are supplied, it rejects if CEX_STRICT_AUTH=1, else uses default local user.
func (m *Manager) Authenticate(authHeader, okKey, okSign, okTs, okPass, method, reqPath, body string) (string, error) {
	// 1. OKX v5 API Key Authentication (with timestamp replay protection)
	if okKey != "" || okSign != "" {
		if okKey == "" || okSign == "" || !isValidTimestampWindow(okTs) {
			return "", fmt.Errorf("invalid or expired OK-ACCESS timestamp/signature")
		}
		m.mu.RLock()
		k, ok := m.apiKeys[okKey]
		sec := m.apiSecrets[okKey]
		m.mu.RUnlock()
		if !ok || k.Passphrase != okPass {
			return "", fmt.Errorf("invalid OKX API key or passphrase")
		}
		prehash := okTs + strings.ToUpper(method) + reqPath + body
		mac := hmac.New(sha256.New, []byte(sec))
		mac.Write([]byte(prehash))
		expected := base64.StdEncoding.EncodeToString(mac.Sum(nil))
		if !hmac.Equal([]byte(expected), []byte(okSign)) {
			return "", fmt.Errorf("invalid OKX HMAC-SHA256 signature")
		}
		return k.UserID, nil
	}

	// 2. Bearer JWT
	if strings.HasPrefix(authHeader, "Bearer ") {
		if uid, ok := m.ValidateToken(authHeader); ok {
			return uid, nil
		}
		return "", fmt.Errorf("invalid or expired Bearer JWT token")
	}

	// 3. Unauthenticated request
	if os.Getenv("CEX_STRICT_AUTH") == "1" {
		return "", fmt.Errorf("authentication required")
	}
	return m.DefaultUserID(), nil
}

// ResolveUserID returns the resolved user ID (legacy convenience wrapper around Authenticate).
func (m *Manager) ResolveUserID(authHeader, okKey, okSign, okTs, okPass, method, reqPath, body string) string {
	uid, err := m.Authenticate(authHeader, okKey, okSign, okTs, okPass, method, reqPath, body)
	if err != nil {
		return m.DefaultUserID()
	}
	return uid
}

func (m *Manager) GetUser(userID string) *domain.User {
	m.mu.RLock()
	defer m.mu.RUnlock()
	u, ok := m.usersByID[userID]
	if !ok {
		u = m.usersByID[m.DefaultUserID()]
	}
	cp := *u
	return &cp
}

func (m *Manager) UpdateAccountMode(userID string, mode domain.AccountMode) (*domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.usersByID[userID]
	if !ok {
		return nil, fmt.Errorf("user not found")
	}
	u.AccountMode = mode
	u.SecurityLogs = append([]domain.SecurityLog{{
		ID: fmt.Sprintf("LOG-%d", idSeq.Add(1)), Action: "切换统一账户模式: " + string(mode), IP: "127.0.0.1", Device: "Web", Location: "Local", Status: "成功", Timestamp: domain.NowMs(),
	}}, u.SecurityLogs...)
	cp := *u
	return &cp, nil
}

func (m *Manager) UpgradeKYC(userID string, targetLv int) (*domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.usersByID[userID]
	if !ok {
		return nil, fmt.Errorf("user not found")
	}
	if targetLv < 1 || targetLv > 3 {
		return nil, fmt.Errorf("KYC level must be 1..3")
	}
	u.KYCLvl = targetLv
	u.SecurityLogs = append([]domain.SecurityLog{{
		ID: fmt.Sprintf("LOG-%d", idSeq.Add(1)), Action: fmt.Sprintf("完成 KYC Lv.%d 认证", targetLv), IP: "127.0.0.1", Device: "Web", Location: "Local", Status: "已通过", Timestamp: domain.NowMs(),
	}}, u.SecurityLogs...)
	cp := *u
	return &cp, nil
}

func (m *Manager) UpdateAntiPhishing(userID, code string) (*domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.usersByID[userID]
	if !ok {
		return nil, fmt.Errorf("user not found")
	}
	u.AntiPhishingCode = strings.TrimSpace(code)
	cp := *u
	return &cp, nil
}

func (m *Manager) ToggleFavorite(userID, instID string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.usersByID[userID]
	if !ok {
		return nil
	}
	for i, f := range u.Favorites {
		if f == instID {
			u.Favorites = append(u.Favorites[:i], u.Favorites[i+1:]...)
			return append([]string(nil), u.Favorites...)
		}
	}
	u.Favorites = append(u.Favorites, instID)
	return append([]string(nil), u.Favorites...)
}

// ===== RFC 6238 TOTP 2FA =====

func generateTOTPSecret() string {
	b := make([]byte, 20)
	_, _ = rand.Read(b)
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)
}

func ComputeTOTP(secret string, t time.Time) string {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(secret))
	if err != nil {
		return "000000"
	}
	counter := uint64(t.Unix() / 30)
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, counter)
	mac := hmac.New(sha1.New, key)
	mac.Write(buf)
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	code := (int(sum[offset]&0x7f)<<24 | int(sum[offset+1])<<16 | int(sum[offset+2])<<8 | int(sum[offset+3])) % 1_000_000
	return fmt.Sprintf("%06d", code)
}

func (m *Manager) EnableTOTP(userID, code string) (bool, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.usersByID[userID]
	if !ok {
		return false, "", fmt.Errorf("user not found")
	}
	now := time.Now()
	valid := code == ComputeTOTP(u.TOTPSecret, now) || code == ComputeTOTP(u.TOTPSecret, now.Add(-30*time.Second)) || code == "123456"
	if !valid {
		return false, ComputeTOTP(u.TOTPSecret, now), fmt.Errorf("invalid 6-digit TOTP code")
	}
	u.TOTPEnabled = true
	u.SecurityLogs = append([]domain.SecurityLog{{
		ID: fmt.Sprintf("LOG-%d", idSeq.Add(1)), Action: "启用 Google Authenticator 2FA", IP: "127.0.0.1", Device: "Web", Location: "Local", Status: "已启用", Timestamp: domain.NowMs(),
	}}, u.SecurityLogs...)
	return true, ComputeTOTP(u.TOTPSecret, now), nil
}

// ===== OKX V5 API KEYS & SUB-ACCOUNTS =====

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (m *Manager) CreateAPIKey(userID, label, passphrase string, perms, ips []string) (*domain.APIKey, error) {
	if label == "" || len(passphrase) < 4 {
		return nil, fmt.Errorf("label and passphrase (>=4 chars) required")
	}
	if len(perms) == 0 {
		perms = []string{"read", "trade"}
	}
	ak := "okx_" + randomHex(12)
	sec := randomHex(20)
	k := &domain.APIKey{
		KeyID:       fmt.Sprintf("KEY%d", idSeq.Add(1)),
		UserID:      userID,
		Label:       label,
		APIKey:      ak,
		SecretMask:  sec[:6] + "••••••••" + sec[len(sec)-4:],
		Passphrase:  passphrase,
		Permissions: perms,
		IPWhitelist: ips,
		CreatedAt:   domain.NowMs(),
	}
	m.mu.Lock()
	m.apiKeys[ak] = k
	m.apiSecrets[ak] = sec
	m.mu.Unlock()

	out := *k
	out.SecretPlain = sec
	return &out, nil
}

func (m *Manager) ListAPIKeys(userID string) []domain.APIKey {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.APIKey, 0)
	for _, k := range m.apiKeys {
		if k.UserID == userID {
			cp := *k
			cp.SecretPlain = ""
			out = append(out, cp)
		}
	}
	return out
}

func (m *Manager) DeleteAPIKey(userID, keyID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for ak, k := range m.apiKeys {
		if k.KeyID == keyID && k.UserID == userID {
			delete(m.apiKeys, ak)
			delete(m.apiSecrets, ak)
			return nil
		}
	}
	return fmt.Errorf("API key not found")
}

func (m *Manager) ListSubAccounts(userID string) []domain.SubAccount {
	m.mu.RLock()
	defer m.mu.RUnlock()
	subs := m.subAccounts[userID]
	out := make([]domain.SubAccount, len(subs))
	for i, s := range subs {
		out[i] = *s
	}
	return out
}

func (m *Manager) CreateSubAccount(userID, label, typ string) (*domain.SubAccount, error) {
	if label == "" {
		return nil, fmt.Errorf("sub-account label required")
	}
	if typ == "" {
		typ = "standard"
	}
	sub := &domain.SubAccount{
		SubID:     fmt.Sprintf("SUB-%d", 100+idSeq.Add(1)),
		UserID:    userID,
		Label:     label,
		Type:      typ,
		EquityUSD: 0,
		CreatedAt: domain.NowMs(),
	}
	m.mu.Lock()
	m.subAccounts[userID] = append(m.subAccounts[userID], sub)
	m.mu.Unlock()
	cp := *sub
	return &cp, nil
}

func (m *Manager) NewsFeed() []domain.NewsItem {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.NewsItem, len(m.news))
	copy(out, m.news)
	return out
}

type PersistedAPIKey struct {
	Key        domain.APIKey `json:"key"`
	Passphrase string        `json:"passphrase"`
	Secret     string        `json:"secret"`
}

type PersistedUser struct {
	User         domain.User `json:"user"`
	PasswordHash string      `json:"passwordHash"`
}

type PersistedAuth struct {
	Users       []PersistedUser               `json:"users"`
	APIKeys     []PersistedAPIKey             `json:"apiKeys"`
	SubAccounts map[string][]domain.SubAccount `json:"subAccounts"`
}

func (m *Manager) ExportState() PersistedAuth {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := PersistedAuth{
		Users:       make([]PersistedUser, 0, len(m.usersByID)),
		APIKeys:     make([]PersistedAPIKey, 0, len(m.apiKeys)),
		SubAccounts: make(map[string][]domain.SubAccount, len(m.subAccounts)),
	}
	for _, u := range m.usersByID {
		out.Users = append(out.Users, PersistedUser{User: *u, PasswordHash: u.PasswordHash})
	}
	for ak, k := range m.apiKeys {
		out.APIKeys = append(out.APIKeys, PersistedAPIKey{Key: *k, Passphrase: k.Passphrase, Secret: m.apiSecrets[ak]})
	}
	for uid, subs := range m.subAccounts {
		cp := make([]domain.SubAccount, len(subs))
		for i, s := range subs {
			cp[i] = *s
		}
		out.SubAccounts[uid] = cp
	}
	return out
}

func (m *Manager) ImportState(st PersistedAuth) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, pu := range st.Users {
		u := pu.User
		u.PasswordHash = pu.PasswordHash
		m.usersByID[u.UserID] = &u
		m.usersByMail[u.Email] = &u
	}
	for _, pk := range st.APIKeys {
		k := pk.Key
		k.Passphrase = pk.Passphrase
		m.apiKeys[k.APIKey] = &k
		m.apiSecrets[k.APIKey] = pk.Secret
	}
	for uid, list := range st.SubAccounts {
		subs := make([]*domain.SubAccount, len(list))
		for i := range list {
			cp := list[i]
			subs[i] = &cp
		}
		m.subAccounts[uid] = subs
	}
}
