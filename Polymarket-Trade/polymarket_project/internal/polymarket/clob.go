package polymarket

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// CLOBClient queries Polymarket's public CLOB REST order book endpoints directly in Go.
type CLOBClient struct {
	BaseURL string
	HTTP    *http.Client
}

func NewCLOBClient() *CLOBClient {
	return &CLOBClient{
		BaseURL: CLOBBaseURL,
		HTTP: &http.Client{
			Timeout: 6 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        64,
				MaxIdleConnsPerHost: 32,
				IdleConnTimeout:     60 * time.Second,
			},
		},
	}
}

type rawLevel struct {
	Price FlexDecimal `json:"price"`
	Size  FlexDecimal `json:"size"`
}

type rawRESTBook struct {
	Market       string      `json:"market"`
	AssetID      string      `json:"asset_id"`
	Timestamp    any         `json:"timestamp"`
	TickSize     FlexDecimal `json:"tick_size"`
	MinOrderSize FlexDecimal `json:"min_order_size"`
	Bids         []rawLevel  `json:"bids"`
	Asks         []rawLevel  `json:"asks"`
}

func parseTimestampMS(v any) int64 {
	switch x := v.(type) {
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		if err == nil && n > 0 && n < 1e14 {
			return n
		}
	case float64:
		n := int64(x)
		if n > 0 && n < 1e14 {
			return n
		}
	case json.Number:
		n, err := x.Int64()
		if err == nil && n > 0 && n < 1e14 {
			return n
		}
	}
	return 0
}

func convertLevels(raw []rawLevel) []Level {
	out := make([]Level, 0, len(raw))
	for _, r := range raw {
		if !r.Price.Valid || !r.Size.Valid {
			continue
		}
		if r.Price.Value.IsPositive() && r.Price.Value.LessThan(decOne) && r.Size.Value.IsPositive() {
			out = append(out, Level{Price: r.Price.Value, Size: r.Size.Value})
		}
	}
	return out
}

func convertRESTBook(rb rawRESTBook) RESTBook {
	return RESTBook{
		Market:       rb.Market,
		AssetID:      rb.AssetID,
		TimestampMS:  parseTimestampMS(rb.Timestamp),
		TickSize:     rb.TickSize.Value,
		MinOrderSize: rb.MinOrderSize.Value,
		Bids:         convertLevels(rb.Bids),
		Asks:         convertLevels(rb.Asks),
	}
}

// FetchBook fetches a single token's full order book.
func (c *CLOBClient) FetchBook(ctx context.Context, tokenID string) (RESTBook, error) {
	endpoint := strings.TrimRight(c.BaseURL, "/") + "/book?token_id=" + url.QueryEscape(tokenID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return RESTBook{}, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return RESTBook{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return RESTBook{}, fmt.Errorf("clob /book status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var rb rawRESTBook
	if err := json.NewDecoder(resp.Body).Decode(&rb); err != nil {
		return RESTBook{}, err
	}
	return convertRESTBook(rb), nil
}

// FetchBooks fetches full order books in batches (Polymarket supports POST /books up to ~100 tokens/call).
func (c *CLOBClient) FetchBooks(ctx context.Context, tokenIDs []string) ([]RESTBook, error) {
	if len(tokenIDs) == 0 {
		return nil, nil
	}
	const batchSize = 80
	result := make([]RESTBook, 0, len(tokenIDs))
	endpoint := strings.TrimRight(c.BaseURL, "/") + "/books"

	for start := 0; start < len(tokenIDs); start += batchSize {
		end := min(len(tokenIDs), start+batchSize)
		batch := make([]map[string]string, 0, end-start)
		for _, id := range tokenIDs[start:end] {
			batch = append(batch, map[string]string{"token_id": id})
		}
		payload, err := json.Marshal(batch)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return result, err
		}
		var rows []rawRESTBook
		status := resp.StatusCode
		if status >= 200 && status < 300 {
			err = json.NewDecoder(resp.Body).Decode(&rows)
		} else {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			err = fmt.Errorf("clob /books status %d: %s", status, strings.TrimSpace(string(body)))
		}
		resp.Body.Close()
		if err != nil {
			return result, err
		}
		for _, rb := range rows {
			if rb.AssetID != "" {
				result = append(result, convertRESTBook(rb))
			}
		}
	}
	return result, nil
}
