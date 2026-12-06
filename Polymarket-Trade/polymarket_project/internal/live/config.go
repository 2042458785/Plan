package live

import (
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"
)

// Config holds live Polymarket credentials strictly from environment variables (never saved to config.json).
type Config struct {
	Enabled         bool
	DryRun          bool
	PrivateKeyHex   string
	FunderAddress   string
	SignatureType   uint8  // 0=EOA, 1=POLY_PROXY, 2=GNOSIS_SAFE
	APIKey          string
	APISecret       string
	APIPassphrase   string
	ExchangeVersion string // "2" (default CLOB V2) or "1"
	CLOBBaseURL     string
	UserWSURL       string
	PolygonRPCURL   string
	MaxOrderUSD     decimal.Decimal
}

// LoadFromEnv reads live trading credentials from OS environment variables with strict safety defaults.
func LoadFromEnv() Config {
	cfg := Config{
		Enabled:         strings.EqualFold(strings.TrimSpace(os.Getenv("POLY_ENABLE_LIVE")), "true"),
		DryRun:          strings.EqualFold(strings.TrimSpace(os.Getenv("POLY_DRY_RUN")), "true"),
		PrivateKeyHex:   strings.TrimSpace(os.Getenv("POLY_PRIVATE_KEY")),
		FunderAddress:   strings.TrimSpace(os.Getenv("POLY_FUNDER_ADDRESS")),
		APIKey:          strings.TrimSpace(os.Getenv("POLY_API_KEY")),
		APISecret:       strings.TrimSpace(os.Getenv("POLY_API_SECRET")),
		APIPassphrase:   strings.TrimSpace(os.Getenv("POLY_API_PASSPHRASE")),
		ExchangeVersion: strings.TrimSpace(os.Getenv("POLY_EXCHANGE_VERSION")),
		CLOBBaseURL:     strings.TrimSpace(os.Getenv("POLY_CLOB_URL")),
		UserWSURL:       strings.TrimSpace(os.Getenv("POLY_USER_WS_URL")),
		PolygonRPCURL:   strings.TrimSpace(os.Getenv("POLY_RPC_URL")),
		MaxOrderUSD:     decimal.NewFromInt(15),
	}
	if st, err := strconv.Atoi(strings.TrimSpace(os.Getenv("POLY_SIGNATURE_TYPE"))); err == nil && st >= 0 && st <= 3 {
		cfg.SignatureType = uint8(st)
	}
	if cfg.ExchangeVersion != "1" && cfg.ExchangeVersion != "2" {
		cfg.ExchangeVersion = "2"
	}
	if cfg.CLOBBaseURL == "" {
		cfg.CLOBBaseURL = "https://clob.polymarket.com"
	}
	if cfg.UserWSURL == "" {
		cfg.UserWSURL = "wss://ws-subscriptions-clob.polymarket.com/ws/user"
	}
	if cfg.PolygonRPCURL == "" {
		cfg.PolygonRPCURL = "https://polygon-rpc.com"
	}
	if rawMax := strings.TrimSpace(os.Getenv("POLY_MAX_ORDER_USD")); rawMax != "" {
		if d, err := decimal.NewFromString(rawMax); err == nil && d.IsPositive() {
			cfg.MaxOrderUSD = d
		}
	}
	return cfg
}

// Validate checks whether all required live credentials are present before allowing live trading.
func (c Config) Validate() error {
	if !c.Enabled {
		return errors.New("live trading disabled: set POLY_ENABLE_LIVE=true to arm live execution")
	}
	if c.PrivateKeyHex == "" {
		return errors.New("missing POLY_PRIVATE_KEY environment variable")
	}
	if c.APIKey == "" || c.APISecret == "" || c.APIPassphrase == "" {
		return errors.New("missing POLY_API_KEY / POLY_API_SECRET / POLY_API_PASSPHRASE environment variables")
	}
	return nil
}

// StatusSummary returns a safe, secret-free summary suitable for TUI display.
func (c Config) StatusSummary() string {
	if !c.Enabled {
		return "DISARMED (set POLY_ENABLE_LIVE=true)"
	}
	if err := c.Validate(); err != nil {
		return "INCOMPLETE: " + err.Error()
	}
	if c.DryRun {
		return "ARMED-DRYRUN (V" + c.ExchangeVersion + ")"
	}
	return "ARMED-LIVE (V" + c.ExchangeVersion + " Max$" + c.MaxOrderUSD.StringFixed(0) + ")"
}
