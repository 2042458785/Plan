package feeds

import (
	"context"
	"encoding/json"
	"fmt"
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

type cityCoords struct {
	Name string
	Lat  float64
	Lon  float64
	Unit string // "F" or "C"
}

var trackedCities = []cityCoords{
	{Name: "nyc", Lat: 40.7128, Lon: -74.0060, Unit: "F"},
	{Name: "new york", Lat: 40.7128, Lon: -74.0060, Unit: "F"},
	{Name: "chicago", Lat: 41.8781, Lon: -87.6298, Unit: "F"},
	{Name: "miami", Lat: 25.7617, Lon: -80.1918, Unit: "F"},
	{Name: "dallas", Lat: 32.7767, Lon: -96.7970, Unit: "F"},
	{Name: "atlanta", Lat: 33.7490, Lon: -84.3880, Unit: "F"},
	{Name: "seattle", Lat: 47.6062, Lon: -122.3321, Unit: "F"},
	{Name: "london", Lat: 51.5074, Lon: -0.1278, Unit: "C"},
	{Name: "seoul", Lat: 37.5665, Lon: 126.9780, Unit: "C"},
	{Name: "toronto", Lat: 43.6532, Lon: -79.3832, Unit: "C"},
}

// WeatherForecast holds Open-Meteo daily high temperature forecasts by ISO date (YYYY-MM-DD).
type WeatherForecast struct {
	City      string
	Unit      string
	DailyMax  map[string]float64
	UpdatedAt time.Time
}

// WeatherPricer queries the free, zero-API-key Open-Meteo API to price Polymarket temperature markets.
type WeatherPricer struct {
	HTTP *http.Client
}

func NewWeatherPricer() *WeatherPricer {
	return &WeatherPricer{HTTP: &http.Client{Timeout: 6 * time.Second}}
}

func (w *WeatherPricer) FetchCity(ctx context.Context, city cityCoords) (WeatherForecast, error) {
	unitParam := "celsius"
	if city.Unit == "F" {
		unitParam = "fahrenheit"
	}
	u := fmt.Sprintf("https://api.open-meteo.com/v1/forecast?latitude=%.4f&longitude=%.4f&daily=temperature_2m_max&temperature_unit=%s&timezone=auto&forecast_days=4",
		city.Lat, city.Lon, unitParam)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return WeatherForecast{}, err
	}
	resp, err := w.HTTP.Do(req)
	if err != nil {
		return WeatherForecast{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return WeatherForecast{}, fmt.Errorf("open-meteo status %d", resp.StatusCode)
	}
	var payload struct {
		Daily struct {
			Time   []string  `json:"time"`
			MaxTmp []float64 `json:"temperature_2m_max"`
		} `json:"daily"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return WeatherForecast{}, err
	}
	dm := make(map[string]float64, len(payload.Daily.Time))
	for i := 0; i < len(payload.Daily.Time) && i < len(payload.Daily.MaxTmp); i++ {
		dm[payload.Daily.Time[i]] = payload.Daily.MaxTmp[i]
	}
	return WeatherForecast{City: city.Name, Unit: city.Unit, DailyMax: dm, UpdatedAt: time.Now()}, nil
}

// GaussianBucketProb computes P(low <= T <= high) under N(mean, sigma^2).
func GaussianBucketProb(mean, sigma, low, high float64) float64 {
	if sigma <= 0 {
		sigma = 2.5
	}
	return normCDF((high-mean)/sigma) - normCDF((low-mean)/sigma)
}

var (
	reTempRange = regexp.MustCompile(`(?i)(-?[0-9]+(?:\.[0-9]+)?)\s*(?:-|to)\s*(-?[0-9]+(?:\.[0-9]+)?)\s*°?\s*([fc])`)
	reTempAbove = regexp.MustCompile(`(?i)(above|or higher|at least|>=|over)\s*(-?[0-9]+(?:\.[0-9]+)?)\s*°?\s*([fc])|(-?[0-9]+(?:\.[0-9]+)?)\s*°?\s*([fc])\s*(or higher|or above|\+)`)
	reTempBelow = regexp.MustCompile(`(?i)(below|or lower|under|less than|<=)\s*(-?[0-9]+(?:\.[0-9]+)?)\s*°?\s*([fc])|(-?[0-9]+(?:\.[0-9]+)?)\s*°?\s*([fc])\s*(or lower|or below)`)
)

// EvaluateWeatherFairValue prices Polymarket daily temperature buckets against Open-Meteo forecasts.
func EvaluateWeatherFairValue(
	ctx context.Context,
	pricer *WeatherPricer,
	events []polymarket.Event,
	books *orderbook.Manager,
) []strategy.Opportunity {
	cache := make(map[string]WeatherForecast)
	var opps []strategy.Opportunity

	for _, ev := range events {
		lowTitle := strings.ToLower(ev.Title)
		if !strings.Contains(lowTitle, "temperature") && !strings.Contains(lowTitle, "weather") && !strings.Contains(lowTitle, "°") {
			continue
		}
		var matchedCity *cityCoords
		for i := range trackedCities {
			if strings.Contains(lowTitle, trackedCities[i].Name) {
				matchedCity = &trackedCities[i]
				break
			}
		}
		if matchedCity == nil {
			continue
		}
		fc, ok := cache[matchedCity.Name]
		if !ok {
			fetched, err := pricer.FetchCity(ctx, *matchedCity)
			if err != nil {
				continue
			}
			fc = fetched
			cache[matchedCity.Name] = fc
		}

		for _, m := range ev.Markets {
			if !m.AcceptingOrders || m.Closed || !m.FeeKnown {
				continue
			}
			endAt, err := parseEndDate(m.EndDate)
			if err != nil {
				continue
			}
			dayKey := endAt.Format("2006-01-02")
			mean, ok := fc.DailyMax[dayKey]
			if !ok {
				continue
			}
			sigma := 2.8 // ~2.8°F standard 24h forecast uncertainty
			if fc.Unit == "C" {
				sigma = 1.6
			}
			txt := m.GroupItemTitle + " " + m.Question
			prob, parsed := parseTempProb(txt, mean, sigma)
			if !parsed {
				continue
			}

			snap, ok := books.Snapshot(m.YesToken)
			if !ok || len(snap.Asks) == 0 {
				continue
			}
			ask := snap.Asks[0].Price
			fairDec := decimal.NewFromFloat(prob).Round(4)
			fee1 := strategy.CalcFee(decimal.NewFromInt(1), ask, m.FeeRate)
			cost1 := ask.Add(fee1)
			if !cost1.IsPositive() {
				continue
			}
			edgeBps := fairDec.Sub(cost1).Div(cost1).Mul(decimal.NewFromInt(10000)).Round(1)
			if edgeBps.LessThan(decimal.NewFromInt(200)) {
				continue
			}
			shares := decimal.NewFromInt(5)
			sw := strategy.SweepBook(snap.Asks, "buy", shares, decimal.Zero, m.FeeRate)
			if !sw.Shares.Equal(shares) {
				continue
			}
			opps = append(opps, strategy.Opportunity{
				ID:            fmt.Sprintf("data-wx:%s", m.Slug),
				Kind:          strategy.KindDataWeather,
				EventSlug:     ev.Slug,
				EventTitle:    ev.Title,
				Summary:       fmt.Sprintf("OpenMeteo %.1f°%s Fair=%.1f%% vs Ask=%.1f%% (%s)", mean, fc.Unit, prob*100, ask.InexactFloat64()*100, m.DisplayLabel()),
				Legs:          []strategy.LegSpec{{Market: m, Outcome: "Yes", Token: m.YesToken, Side: "buy", Book: snap, Sweep: sw, MinOrder: m.MinOrderSize}},
				Shares:        shares,
				PayoutPerUnit: fairDec,
				TotalCost:     sw.BuyTotalCost(),
				GrossCost:     sw.Notional,
				TotalFees:     sw.Fees,
				GrossProfit:   fairDec.Mul(shares).Sub(sw.Notional),
				NetProfit:     fairDec.Mul(shares).Sub(sw.BuyTotalCost()),
				NetEdgeBps:    edgeBps,
				GrossEdgeBps:  fairDec.Sub(ask).Div(ask).Mul(decimal.NewFromInt(10000)).Round(1),
				FeeRateMax:    m.FeeRate,
				FairProb:      fairDec,
				Executable:    false,
				RejectReason:  "ADVISORY_EV",
			})
		}
	}
	return opps
}

func parseTempProb(txt string, mean, sigma float64) (float64, bool) {
	if m := reTempRange.FindStringSubmatch(txt); m != nil {
		lo, err1 := strconv.ParseFloat(m[1], 64)
		hi, err2 := strconv.ParseFloat(m[2], 64)
		if err1 == nil && err2 == nil && hi >= lo {
			return GaussianBucketProb(mean, sigma, lo-0.5, hi+0.5), true
		}
	}
	if m := reTempAbove.FindStringSubmatch(txt); m != nil {
		numStr := m[2]
		if numStr == "" {
			numStr = m[4]
		}
		if v, err := strconv.ParseFloat(numStr, 64); err == nil {
			return 1.0 - normCDF((v-0.5-mean)/sigma), true
		}
	}
	if m := reTempBelow.FindStringSubmatch(txt); m != nil {
		numStr := m[2]
		if numStr == "" {
			numStr = m[4]
		}
		if v, err := strconv.ParseFloat(numStr, 64); err == nil {
			return normCDF((v+0.5-mean)/sigma), true
		}
	}
	return 0, false
}
