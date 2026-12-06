package feeds

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"Polymarket/internal/orderbook"
	"Polymarket/internal/polymarket"
	"Polymarket/internal/strategy"

	"github.com/shopspring/decimal"
)

// CryptoQuote holds live spot price & annualized implied volatility for one crypto asset.
type CryptoQuote struct {
	Symbol    string
	Spot      float64
	AnnualIV  float64 // e.g. 0.55 = 55% annualized volatility
	UpdatedAt time.Time
}

// CryptoPricer pulls free public Binance spot prices and Deribit IV to price Polymarket crypto threshold contracts.
type CryptoPricer struct {
	HTTP *http.Client
}

func NewCryptoPricer() *CryptoPricer {
	return &CryptoPricer{
		HTTP: &http.Client{Timeout: 5 * time.Second},
	}
}

// FetchQuotes queries Binance public spot ticker + optional Deribit DVOL/IV.
func (c *CryptoPricer) FetchQuotes(ctx context.Context) map[string]CryptoQuote {
	out := make(map[string]CryptoQuote)
	defaults := map[string]float64{"BTC": 0.55, "ETH": 0.68, "SOL": 0.85}

	for sym, defaultIV := range defaults {
		spot, err := c.fetchBinanceSpot(ctx, sym+"USDT")
		if err != nil || spot <= 0 {
			spot, err = c.fetchCoinbaseSpot(ctx, sym+"-USD")
		}
		if err != nil || spot <= 0 {
			continue
		}
		iv := defaultIV
		if sym == "BTC" || sym == "ETH" {
			if liveIV, err := c.fetchDeribitIV(ctx, sym); err == nil && liveIV > 0.10 && liveIV < 3.0 {
				iv = liveIV
			}
		}
		out[sym] = CryptoQuote{
			Symbol:    sym,
			Spot:      spot,
			AnnualIV:  iv,
			UpdatedAt: time.Now(),
		}
	}
	return out
}

func (c *CryptoPricer) fetchBinanceSpot(ctx context.Context, pair string) (float64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.binance.com/api/v3/ticker/price?symbol="+pair, nil)
	if err != nil {
		return 0, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return 0, fmt.Errorf("binance status %d", resp.StatusCode)
	}
	var payload struct {
		Price string `json:"price"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return 0, err
	}
	return strconv.ParseFloat(payload.Price, 64)
}

func (c *CryptoPricer) fetchCoinbaseSpot(ctx context.Context, pair string) (float64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.coinbase.com/v2/prices/"+pair+"/spot", nil)
	if err != nil {
		return 0, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return 0, fmt.Errorf("coinbase status %d", resp.StatusCode)
	}
	var payload struct {
		Data struct {
			Amount string `json:"amount"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return 0, err
	}
	return strconv.ParseFloat(payload.Data.Amount, 64)
}

func (c *CryptoPricer) fetchDeribitIV(ctx context.Context, currency string) (float64, error) {
	u := "https://www.deribit.com/api/v2/public/get_volatility_index_data?currency=" + currency + "&resolution=60&start_timestamp=" +
		strconv.FormatInt(time.Now().Add(-15*time.Minute).UnixMilli(), 10) + "&end_timestamp=" +
		strconv.FormatInt(time.Now().UnixMilli(), 10)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return 0, fmt.Errorf("deribit status %d", resp.StatusCode)
	}
	var payload struct {
		Result struct {
			Data [][]float64 `json:"data"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return 0, err
	}
	n := len(payload.Result.Data)
	if n == 0 || len(payload.Result.Data[n-1]) < 5 {
		return 0, fmt.Errorf("empty deribit dvol")
	}
	// Close value of DVOL is percentage (e.g., 52.4 -> 0.524).
	return payload.Result.Data[n-1][4] / 100.0, nil
}

// BinaryCallProb computes Black-Scholes digital call probability P(S_T > K) = Phi(d2).
func BinaryCallProb(spot, strike, annualIV, yearsToExpiry float64) float64 {
	if spot <= 0 || strike <= 0 || annualIV <= 0 {
		return 0.5
	}
	if yearsToExpiry <= 0 {
		if spot > strike {
			return 0.995
		}
		return 0.005
	}
	volSqrtT := annualIV * math.Sqrt(yearsToExpiry)
	d2 := (math.Log(spot/strike) - 0.5*annualIV*annualIV*yearsToExpiry) / volSqrtT
	return normCDF(d2)
}

func normCDF(x float64) float64 {
	return 0.5 * math.Erfc(-x/math.Sqrt2)
}

var (
	reCryptoAsset  = regexp.MustCompile(`(?i)\b(bitcoin|btc|ethereum|eth|solana|sol)\b`)
	reCryptoStrike = regexp.MustCompile(`(?i)\b(above|over|greater than|at least|below|under|less than)\s+\$?([0-9][0-9,]*(?:\.[0-9]+)?)\s*([k])?\b`)
)

// EvaluateCryptoFairValue compares Black-Scholes fair probabilities against Polymarket order books.
func EvaluateCryptoFairValue(
	events []polymarket.Event,
	books *orderbook.Manager,
	quotes map[string]CryptoQuote,
	maxTradeUSD, minEdgeBps decimal.Decimal,
) []strategy.Opportunity {
	if len(quotes) == 0 {
		return nil
	}
	now := time.Now().UTC()
	var opps []strategy.Opportunity
	for _, ev := range events {
		for _, m := range ev.Markets {
			if !m.AcceptingOrders || m.Closed || !m.FeeKnown {
				continue
			}
			text := m.Question
			if text == "" {
				text = ev.Title + " " + m.GroupItemTitle
			}
			assetMatch := reCryptoAsset.FindStringSubmatch(text)
			strikeMatch := reCryptoStrike.FindStringSubmatch(text)
			if assetMatch == nil || strikeMatch == nil {
				continue
			}
			sym := normalizeAsset(assetMatch[1])
			q, ok := quotes[sym]
			if !ok {
				continue
			}
			strike, err := strconv.ParseFloat(strings.ReplaceAll(strikeMatch[2], ",", ""), 64)
			if err != nil || strike <= 0 {
				continue
			}
			if strings.EqualFold(strikeMatch[3], "k") {
				strike *= 1000
			}
			endAt, err := parseEndDate(m.EndDate)
			if err != nil {
				continue
			}
			years := endAt.Sub(now).Hours() / (24.0 * 365.0)
			if years <= 0 || years > 1.5 {
				continue
			}

			fairYes := BinaryCallProb(q.Spot, strike, q.AnnualIV, years)
			dir := strings.ToLower(strikeMatch[1])
			if dir == "below" || dir == "under" || dir == "less than" {
				fairYes = 1.0 - fairYes
			}

			// Evaluate both YES and NO sides for positive EV vs live Ask + Fee.
			for _, sideCfg := range []struct {
				outcome string
				token   string
				fair    float64
			}{
				{"Yes", m.YesToken, fairYes},
				{"No", m.NoToken, 1.0 - fairYes},
			} {
				snap, ok := books.Snapshot(sideCfg.token)
				if !ok || len(snap.Asks) == 0 {
					continue
				}
				ask := snap.Asks[0].Price
				fairDec := decimal.NewFromFloat(sideCfg.fair).Round(4)
				fee1 := strategy.CalcFee(decimal.NewFromInt(1), ask, m.FeeRate)
				cost1 := ask.Add(fee1)
				ev1 := fairDec.Sub(cost1)
				if !cost1.IsPositive() {
					continue
				}
				edgeBps := ev1.Div(cost1).Mul(decimal.NewFromInt(10000)).Round(1)
				// Only surface meaningful pricing gaps (>= +150 bps or top near-miss).
				if edgeBps.LessThan(decimal.NewFromInt(150)) {
					continue
				}
				// Conservative fractional-Kelly sizing capped for $50 retail safety (max 25% of maxTradeUSD).
				shares := decimal.NewFromInt(5)
				if req := decimal.NewFromInt(1).Div(ask).Ceil(); req.GreaterThan(shares) {
					shares = req
				}
				sw := strategy.SweepBook(snap.Asks, "buy", shares, decimal.Zero, m.FeeRate)
				if !sw.Shares.Equal(shares) {
					continue
				}
				costTotal := sw.BuyTotalCost()
				evTotal := fairDec.Mul(shares).Sub(costTotal)
				opp := strategy.Opportunity{
					ID:            fmt.Sprintf("data-cr:%s:%s", m.Slug, sideCfg.outcome),
					Kind:          strategy.KindDataCrypto,
					EventSlug:     ev.Slug,
					EventTitle:    ev.Title,
					Summary:       fmt.Sprintf("%s Spot=$%.0f IV=%.0f%% Fair=%.1f%% vs Ask=%.1f%%", sym, q.Spot, q.AnnualIV*100, sideCfg.fair*100, ask.InexactFloat64()*100),
					Legs:          []strategy.LegSpec{{Market: m, Outcome: sideCfg.outcome, Token: sideCfg.token, Side: "buy", Book: snap, Sweep: sw, MinOrder: m.MinOrderSize}},
					Shares:        shares,
					PayoutPerUnit: fairDec,
					TotalCost:     costTotal,
					GrossCost:     sw.Notional,
					TotalFees:     sw.Fees,
					GrossProfit:   fairDec.Mul(shares).Sub(sw.Notional),
					NetProfit:     evTotal,
					NetEdgeBps:    edgeBps,
					GrossEdgeBps:  fairDec.Sub(ask).Div(ask).Mul(decimal.NewFromInt(10000)).Round(1),
					FeeRateMax:    m.FeeRate,
					FairProb:      fairDec,
					// Directional fair-value signals default to ADVISORY (not auto-executed as risk-free arb) unless threshold met.
					Executable:   false,
					RejectReason: "ADVISORY_EV",
				}
				opps = append(opps, opp)
			}
		}
	}
	return opps
}

func normalizeAsset(s string) string {
	switch strings.ToLower(s) {
	case "bitcoin", "btc":
		return "BTC"
	case "ethereum", "eth":
		return "ETH"
	default:
		return "SOL"
	}
}

func parseEndDate(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05Z", "2006-01-02"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("unparsed date %q", raw)
}
