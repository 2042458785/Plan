package live

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// AuthCLOBClient performs L2-authenticated Polymarket CLOB order placement, batch submission, and cancellation.
type AuthCLOBClient struct {
	cfg    Config
	signer *Signer
	http   *http.Client
}

func NewAuthCLOBClient(cfg Config, signer *Signer) *AuthCLOBClient {
	return &AuthCLOBClient{
		cfg:    cfg,
		signer: signer,
		http: &http.Client{
			Timeout: 6 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        32,
				MaxIdleConnsPerHost: 16,
				IdleConnTimeout:     60 * time.Second,
			},
		},
	}
}

// BuildL2Headers computes Polymarket's exact L2 HMAC-SHA256 authentication headers.
// message = timestamp(sec) + METHOD + requestPath + compactBody
func BuildL2Headers(apiKey, secret, passphrase, address, method, requestPath, body string, unixSec int64) (map[string]string, error) {
	ts := strconv.FormatInt(unixSec, 10)
	msg := ts + strings.ToUpper(method) + requestPath + body

	secretBytes, err := decodeBase64Secret(secret)
	if err != nil {
		return nil, fmt.Errorf("decode POLY_API_SECRET: %w", err)
	}
	mac := hmac.New(sha256.New, secretBytes)
	_, _ = mac.Write([]byte(msg))
	sig := base64.URLEncoding.EncodeToString(mac.Sum(nil))

	return map[string]string{
		"POLY_API_KEY":    apiKey,
		"POLY_SIGNATURE":  sig,
		"POLY_TIMESTAMP":  ts,
		"POLY_PASSPHRASE": passphrase,
		"POLY_ADDRESS":    address,
	}, nil
}

func decodeBase64Secret(secret string) ([]byte, error) {
	s := strings.TrimSpace(secret)
	s = strings.ReplaceAll(s, "-", "+")
	s = strings.ReplaceAll(s, "_", "/")
	if rem := len(s) % 4; rem != 0 {
		s += strings.Repeat("=", 4-rem)
	}
	return base64.StdEncoding.DecodeString(s)
}

// OrderPayload is the wire JSON sent to POST /order (or array element of POST /orders).
type OrderPayload struct {
	Order     SignedOrder `json:"order"`
	Owner     string      `json:"owner"`
	OrderType string      `json:"orderType"` // "FOK", "FAK", "GTC", "GTD"
	PostOnly  bool        `json:"postOnly"`
}

// OrderAPIResponse captures Polymarket CLOB's response to order placement.
type OrderAPIResponse struct {
	Success          bool     `json:"success"`
	ErrorMsg         string   `json:"errorMsg"`
	OrderID          string   `json:"orderID"`
	Status           string   `json:"status"`
	TakingAmount     string   `json:"takingAmount"`
	MakingAmount     string   `json:"makingAmount"`
	TransactionsHash []string `json:"transactionsHashes"`
}

// PostOrder submits a single signed order via POST /order.
func (c *AuthCLOBClient) PostOrder(ctx context.Context, payload OrderPayload) (OrderAPIResponse, error) {
	var resp OrderAPIResponse
	err := c.doL2(ctx, http.MethodPost, "/order", payload, &resp)
	return resp, err
}

// PostBatchOrders submits multiple signed orders atomically in a single HTTP/2 round-trip via POST /orders.
func (c *AuthCLOBClient) PostBatchOrders(ctx context.Context, payloads []OrderPayload) ([]OrderAPIResponse, error) {
	var resp []OrderAPIResponse
	err := c.doL2(ctx, http.MethodPost, "/orders", payloads, &resp)
	return resp, err
}

// CancelOrder cancels a resting Maker order by ID.
func (c *AuthCLOBClient) CancelOrder(ctx context.Context, orderID string) error {
	body := map[string]string{"orderID": orderID}
	return c.doL2(ctx, http.MethodDelete, "/order", body, nil)
}

// CancelAll triggers an emergency cancel-all across all open orders (used by News Kill-Switch & Circuit Breaker).
func (c *AuthCLOBClient) CancelAll(ctx context.Context) error {
	return c.doL2(ctx, http.MethodDelete, "/cancel-all", nil, nil)
}

func (c *AuthCLOBClient) doL2(ctx context.Context, method, path string, reqBody any, out any) error {
	var bodyBytes []byte
	if reqBody != nil {
		var err error
		bodyBytes, err = json.Marshal(reqBody)
		if err != nil {
			return err
		}
	}
	headers, err := BuildL2Headers(c.cfg.APIKey, c.cfg.APISecret, c.cfg.APIPassphrase,
		c.signer.Address(), method, path, string(bodyBytes), time.Now().Unix())
	if err != nil {
		return err
	}
	endpoint := strings.TrimRight(c.cfg.CLOBBaseURL, "/") + path
	var reader io.Reader
	if len(bodyBytes) > 0 {
		reader = bytes.NewReader(bodyBytes)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if len(bodyBytes) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("clob %s %s status %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out != nil && len(raw) > 0 {
		return json.Unmarshal(raw, out)
	}
	return nil
}
