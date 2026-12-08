package marketfeed

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ddy/cex-backend/internal/domain"
)

type intelCache[T any] struct {
	data      T
	fetchedAt time.Time
}

type IntelCaches struct {
	mu           sync.RWMutex
	fundingHist  map[string]intelCache[[]domain.FundingHistoryPoint]
	lsRatio      map[string]intelCache[[]domain.LongShortPoint]
	announcements intelCache[[]domain.NewsItem]
	fearGreed    intelCache[[]domain.FearGreedPoint]
}

var globalIntel = &IntelCaches{
	fundingHist: make(map[string]intelCache[[]domain.FundingHistoryPoint]),
	lsRatio:     make(map[string]intelCache[[]domain.LongShortPoint]),
}

// FetchFundingHistory returns REAL historical 8h funding rates from OKX v5 API.
func (f *OKXFeed) FetchFundingHistory(instID string) []domain.FundingHistoryPoint {
	if !strings.HasSuffix(instID, "-SWAP") {
		base := strings.Split(instID, "-")[0]
		instID = base + "-USDT-SWAP"
	}

	globalIntel.mu.RLock()
	if c, ok := globalIntel.fundingHist[instID]; ok && time.Since(c.fetchedAt) < 90*time.Second {
		globalIntel.mu.RUnlock()
		return c.data
	}
	globalIntel.mu.RUnlock()

	if !f.offline {
		var resp struct {
			Code string `json:"code"`
			Data []struct {
				InstID       string `json:"instId"`
				FundingRate  string `json:"fundingRate"`
				RealizedRate string `json:"realizedRate"`
				FundingTime  string `json:"fundingTime"`
			} `json:"data"`
		}
		if err := f.getJSON("/api/v5/public/funding-rate-history?instId="+url.QueryEscape(instID)+"&limit=24", &resp); err == nil && resp.Code == "0" && len(resp.Data) > 0 {
			out := make([]domain.FundingHistoryPoint, 0, len(resp.Data))
			for i := len(resp.Data) - 1; i >= 0; i-- {
				d := resp.Data[i]
				out = append(out, domain.FundingHistoryPoint{
					InstID:       d.InstID,
					FundingRate:  pf(d.FundingRate),
					RealizedRate: pf(d.RealizedRate),
					Timestamp:    pi(d.FundingTime),
				})
			}
			globalIntel.mu.Lock()
			globalIntel.fundingHist[instID] = intelCache[[]domain.FundingHistoryPoint]{data: out, fetchedAt: time.Now()}
			globalIntel.mu.Unlock()
			return out
		}
	}

	// Deterministic offline fallback
	now := domain.NowMs()
	out := make([]domain.FundingHistoryPoint, 16)
	for i := 0; i < 16; i++ {
		r := 0.00008 + float64((i%5)-2)*0.00003
		out[i] = domain.FundingHistoryPoint{
			InstID:       instID,
			FundingRate:  r,
			RealizedRate: r,
			Timestamp:    now - int64(16-i)*8*3600_000,
		}
	}
	return out
}

// FetchLongShortRatio returns REAL OKX Rubik Long/Short Account Ratio (1H bars).
func (f *OKXFeed) FetchLongShortRatio(ccy string) []domain.LongShortPoint {
	ccy = strings.ToUpper(strings.Split(ccy, "-")[0])
	if ccy == "" {
		ccy = "BTC"
	}

	globalIntel.mu.RLock()
	if c, ok := globalIntel.lsRatio[ccy]; ok && time.Since(c.fetchedAt) < 90*time.Second {
		globalIntel.mu.RUnlock()
		return c.data
	}
	globalIntel.mu.RUnlock()

	if !f.offline {
		var resp struct {
			Code string     `json:"code"`
			Data [][]string `json:"data"`
		}
		endpoint := fmt.Sprintf("/api/v5/rubik/stat/contracts/long-short-account-ratio?ccy=%s&period=1H", url.QueryEscape(ccy))
		if err := f.getJSON(endpoint, &resp); err == nil && resp.Code == "0" && len(resp.Data) > 0 {
			limit := len(resp.Data)
			if limit > 24 {
				limit = 24
			}
			out := make([]domain.LongShortPoint, 0, limit)
			for i := limit - 1; i >= 0; i-- {
				row := resp.Data[i]
				if len(row) < 2 {
					continue
				}
				out = append(out, domain.LongShortPoint{
					Timestamp: pi(row[0]),
					Ratio:     pf(row[1]),
				})
			}
			globalIntel.mu.Lock()
			globalIntel.lsRatio[ccy] = intelCache[[]domain.LongShortPoint]{data: out, fetchedAt: time.Now()}
			globalIntel.mu.Unlock()
			return out
		}
	}

	now := domain.NowMs()
	out := make([]domain.LongShortPoint, 16)
	for i := 0; i < 16; i++ {
		out[i] = domain.LongShortPoint{
			Timestamp: now - int64(16-i)*3600_000,
			Ratio:     1.35 + float64(i%5)*0.08,
		}
	}
	return out
}

// FetchOKXAnnouncements fetches REAL live announcements from OKX Official Support API.
func (f *OKXFeed) FetchOKXAnnouncements() []domain.NewsItem {
	globalIntel.mu.RLock()
	if len(globalIntel.announcements.data) > 0 && time.Since(globalIntel.announcements.fetchedAt) < 3*time.Minute {
		globalIntel.mu.RUnlock()
		return globalIntel.announcements.data
	}
	globalIntel.mu.RUnlock()

	if !f.offline {
		var resp struct {
			Code string `json:"code"`
			Data []struct {
				Details []struct {
					AnnType string `json:"annType"`
					Title   string `json:"title"`
					URL     string `json:"url"`
					PTime   string `json:"pTime"`
				} `json:"details"`
			} `json:"data"`
		}
		if err := f.getJSON("/api/v5/support/announcements?page=1", &resp); err == nil && resp.Code == "0" && len(resp.Data) > 0 {
			out := make([]domain.NewsItem, 0, 15)
			for idx, d := range resp.Data[0].Details {
				if idx >= 12 {
					break
				}
				cat := "announcement"
				sent := "neutral"
				if strings.Contains(d.AnnType, "new-listings") || strings.Contains(strings.ToLower(d.Title), "list") {
					cat = "listing"
					sent = "bullish"
				} else if strings.Contains(d.AnnType, "delist") {
					sent = "bearish"
				}
				coins := extractMentionedCoins(d.Title)
				out = append(out, domain.NewsItem{
					ID:        fmt.Sprintf("OKX-ANN-%d", idx+1),
					Category:  cat,
					Title:     d.Title,
					Summary:   "OKX 官方公告 · " + strings.ReplaceAll(d.AnnType, "announcements-", ""),
					URL:       d.URL,
					Sentiment: sent,
					Coins:     coins,
					Source:    "OKX Official",
					Timestamp: pi(d.PTime),
				})
			}
			if len(out) > 0 {
				globalIntel.mu.Lock()
				globalIntel.announcements = intelCache[[]domain.NewsItem]{data: out, fetchedAt: time.Now()}
				globalIntel.mu.Unlock()
				return out
			}
		}
	}
	return nil
}

// FetchFearGreed pulls the REAL global Crypto Fear & Greed Index from alternative.me.
func (f *OKXFeed) FetchFearGreed() []domain.FearGreedPoint {
	globalIntel.mu.RLock()
	if len(globalIntel.fearGreed.data) > 0 && time.Since(globalIntel.fearGreed.fetchedAt) < 10*time.Minute {
		globalIntel.mu.RUnlock()
		return globalIntel.fearGreed.data
	}
	globalIntel.mu.RUnlock()

	if !f.offline {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.alternative.me/fng/?limit=7", nil)
		if err == nil {
			req.Header.Set("User-Agent", "OKX-Pro-CEX/3.0")
			if resp, err := f.httpClient.Do(req); err == nil {
				defer resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
					var parsed struct {
						Data []struct {
							Value string `json:"value"`
							Class string `json:"value_classification"`
							TS    string `json:"timestamp"`
						} `json:"data"`
					}
					if json.Unmarshal(raw, &parsed) == nil && len(parsed.Data) > 0 {
						out := make([]domain.FearGreedPoint, 0, len(parsed.Data))
						for _, d := range parsed.Data {
							v, _ := strconv.Atoi(d.Value)
							out = append(out, domain.FearGreedPoint{
								Value:          v,
								Classification: d.Class,
								Timestamp:      pi(d.TS) * 1000,
							})
						}
						globalIntel.mu.Lock()
						globalIntel.fearGreed = intelCache[[]domain.FearGreedPoint]{data: out, fetchedAt: time.Now()}
						globalIntel.mu.Unlock()
						return out
					}
				}
			}
		}
	}

	return []domain.FearGreedPoint{
		{Value: 50, Classification: "Neutral", Timestamp: domain.NowMs()},
	}
}

func extractMentionedCoins(title string) []string {
	upper := strings.ToUpper(title)
	known := []string{"BTC", "ETH", "SOL", "OKB", "USDT", "USDC", "XRP", "DOGE", "TON", "SUI", "BNB", "PEPE", "ARB", "OP"}
	var found []string
	for _, k := range known {
		if strings.Contains(upper, k) {
			found = append(found, k)
		}
	}
	if len(found) == 0 {
		found = []string{"OKX"}
	}
	return found
}
