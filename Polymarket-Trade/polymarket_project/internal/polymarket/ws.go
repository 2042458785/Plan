package polymarket

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/shopspring/decimal"
)

// WSStatus captures connection health and live round-trip latency.
type WSStatus struct {
	Connected    bool
	RTTMS        int64 // -1 if unknown
	LastFrameAt  time.Time
	MessagesRecv uint64
	Reconnects   uint64
	LastError    string
}

// WSClient maintains a resilient direct connection to Polymarket's CLOB Market WebSocket.
type WSClient struct {
	URL     string
	OnEvent func(WSEvent)
	OnReset func() // Called upon reconnect before re-subscribing

	mu           sync.RWMutex
	tokens       []string
	status       WSStatus
	reconnectCh  chan struct{}
	msgsRecv     atomic.Uint64
	reconnectCnt atomic.Uint64
}

func NewWSClient(tokens []string, onEvent func(WSEvent), onReset func()) *WSClient {
	cp := append([]string(nil), tokens...)
	return &WSClient{
		URL:         CLOBWSURL,
		tokens:      cp,
		OnEvent:     onEvent,
		OnReset:     onReset,
		reconnectCh: make(chan struct{}, 1),
		status:      WSStatus{RTTMS: -1},
	}
}

// UpdateTokens updates the subscription list and triggers a fast reconnect.
func (c *WSClient) UpdateTokens(tokens []string) {
	c.mu.Lock()
	c.tokens = append([]string(nil), tokens...)
	c.mu.Unlock()
	c.Reconnect()
}

// Reconnect forces the active connection to drop and re-establish immediately.
func (c *WSClient) Reconnect() {
	select {
	case c.reconnectCh <- struct{}{}:
	default:
	}
}

// Status returns a consistent snapshot of WebSocket health.
func (c *WSClient) Status() WSStatus {
	c.mu.RLock()
	st := c.status
	c.mu.RUnlock()
	st.MessagesRecv = c.msgsRecv.Load()
	st.Reconnects = c.reconnectCnt.Load()
	return st
}

// Run blocks until ctx is cancelled, automatically reconnecting with exponential backoff.
func (c *WSClient) Run(ctx context.Context) {
	backoff := time.Second
	for ctx.Err() == nil {
		started := time.Now()
		err := c.runOnce(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			c.setDown(err.Error())
		} else {
			c.setDown("reconnecting")
		}
		c.reconnectCnt.Add(1)
		if time.Since(started) > 15*time.Second {
			backoff = time.Second
		}
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-c.reconnectCh:
			timer.Stop()
			backoff = time.Second
		case <-timer.C:
			backoff = min(backoff*2, 16*time.Second)
		}
	}
}

func (c *WSClient) setDown(errMsg string) {
	c.mu.Lock()
	c.status.Connected = false
	c.status.RTTMS = -1
	c.status.LastError = errMsg
	c.mu.Unlock()
}

func (c *WSClient) runOnce(ctx context.Context) error {
	c.mu.RLock()
	tokens := append([]string(nil), c.tokens...)
	c.mu.RUnlock()
	if len(tokens) == 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-c.reconnectCh:
			return nil
		case <-time.After(time.Second):
			return nil
		}
	}

	dialer := websocket.Dialer{
		HandshakeTimeout: 8 * time.Second,
		Proxy:            http.ProxyFromEnvironment,
	}
	conn, _, err := dialer.DialContext(ctx, c.URL, nil)
	if err != nil {
		return err
	}
	defer conn.Close()

	if c.OnReset != nil {
		c.OnReset()
	}

	// Track protocol-level Ping/Pong RTT accurately.
	var pingSent atomic.Int64
	conn.SetPongHandler(func(string) error {
		sent := pingSent.Load()
		if sent > 0 {
			rtt := time.Since(time.Unix(0, sent)).Milliseconds()
			c.mu.Lock()
			c.status.RTTMS = rtt
			c.status.LastFrameAt = time.Now()
			c.mu.Unlock()
		}
		_ = conn.SetReadDeadline(time.Now().Add(25 * time.Second))
		return nil
	})

	// Subscribe in chunks if needed (Polymarket market channel accepts arrays of asset_ids).
	var writeMu sync.Mutex
	writeJSON := func(v any) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		return conn.WriteJSON(v)
	}
	writeText := func(msg string) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		return conn.WriteMessage(websocket.TextMessage, []byte(msg))
	}
	writePing := func() error {
		writeMu.Lock()
		defer writeMu.Unlock()
		pingSent.Store(time.Now().UnixNano())
		_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		return conn.WriteControl(websocket.PingMessage, []byte("rtt"), time.Now().Add(5*time.Second))
	}

	const subChunk = 100
	for start := 0; start < len(tokens); start += subChunk {
		end := min(len(tokens), start+subChunk)
		sub := map[string]any{
			"type":                   "market",
			"assets_ids":             tokens[start:end],
			"custom_feature_enabled": true,
		}
		if err := writeJSON(sub); err != nil {
			return err
		}
	}

	now := time.Now()
	c.mu.Lock()
	c.status.Connected = true
	c.status.LastError = ""
	c.status.LastFrameAt = now
	c.mu.Unlock()

	// Fire an initial RTT ping immediately so TUI displays latency right away.
	_ = writePing()

	stop := make(chan struct{})
	defer close(stop)

	// Heartbeat + reconnect watcher goroutine.
	go func() {
		hb := time.NewTicker(10 * time.Second)
		defer hb.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ctx.Done():
				_ = conn.Close()
				return
			case <-c.reconnectCh:
				_ = conn.Close()
				return
			case <-hb.C:
				if err := writeText("PING"); err != nil {
					_ = conn.Close()
					return
				}
				_ = writePing()
			}
		}
	}()

	for {
		_ = conn.SetReadDeadline(time.Now().Add(25 * time.Second))
		_, payload, err := conn.ReadMessage()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		recvAt := time.Now()
		c.msgsRecv.Add(1)
		c.mu.Lock()
		c.status.LastFrameAt = recvAt
		c.mu.Unlock()

		text := string(payload)
		if text == "PONG" || text == "" {
			continue
		}
		events := parseWSMessage(payload, recvAt)
		if c.OnEvent != nil {
			for _, ev := range events {
				c.OnEvent(ev)
			}
		}
	}
}

type rawWSEvent struct {
	EventType    string           `json:"event_type"`
	Market       string           `json:"market"`
	AssetID      string           `json:"asset_id"`
	Timestamp    any              `json:"timestamp"`
	Bids         []rawLevel       `json:"bids"`
	Asks         []rawLevel       `json:"asks"`
	NewTickSize  FlexDecimal      `json:"new_tick_size"`
	Side         string           `json:"side"`
	Price        FlexDecimal      `json:"price"`
	Size         FlexDecimal      `json:"size"`
	PriceChanges []rawPriceChange `json:"price_changes"`
}

type rawPriceChange struct {
	AssetID string      `json:"asset_id"`
	Side    string      `json:"side"`
	Price   FlexDecimal `json:"price"`
	Size    FlexDecimal `json:"size"`
}

func parseWSMessage(payload []byte, recvAt time.Time) []WSEvent {
	var rawList []rawWSEvent
	if len(payload) > 0 && payload[0] == '[' {
		if err := json.Unmarshal(payload, &rawList); err != nil {
			return nil
		}
	} else {
		var single rawWSEvent
		if err := json.Unmarshal(payload, &single); err != nil {
			return nil
		}
		rawList = []rawWSEvent{single}
	}

	out := make([]WSEvent, 0, len(rawList))
	for _, r := range rawList {
		ev, err := normalizeWSEvent(r, recvAt)
		if err == nil {
			out = append(out, ev)
		}
	}
	return out
}

func normalizeWSEvent(r rawWSEvent, recvAt time.Time) (WSEvent, error) {
	ts := parseTimestampMS(r.Timestamp)
	ev := WSEvent{
		Type:        r.EventType,
		ConditionID: r.Market,
		AssetID:     r.AssetID,
		TimestampMS: ts,
		ReceivedAt:  recvAt,
	}
	switch r.EventType {
	case "book":
		if r.AssetID == "" {
			return WSEvent{}, errors.New("missing asset_id")
		}
		ev.Bids = convertLevels(r.Bids)
		ev.Asks = convertLevels(r.Asks)
		return ev, nil
	case "price_change":
		for _, ch := range r.PriceChanges {
			if ch.AssetID == "" || !ch.Price.Valid || !ch.Size.Valid {
				continue
			}
			if ch.Side != "BUY" && ch.Side != "SELL" {
				continue
			}
			if !ch.Price.Value.IsPositive() || !ch.Price.Value.LessThan(decOne) || ch.Size.Value.IsNegative() {
				continue
			}
			ev.Changes = append(ev.Changes, WSPriceChange{
				AssetID: ch.AssetID,
				Side:    ch.Side,
				Price:   ch.Price.Value,
				Size:    ch.Size.Value,
			})
		}
		if len(ev.Changes) == 0 {
			return WSEvent{}, errors.New("empty price_changes")
		}
		return ev, nil
	case "tick_size_change":
		if r.AssetID == "" || !r.NewTickSize.Valid || !r.NewTickSize.Value.IsPositive() {
			return WSEvent{}, errors.New("invalid tick_size_change")
		}
		ev.NewTickSize = r.NewTickSize.Value
		return ev, nil
	case "last_trade_price":
		if r.AssetID == "" || !r.Price.Valid || !r.Price.Value.IsPositive() || !r.Price.Value.LessThan(decOne) {
			return WSEvent{}, errors.New("invalid trade")
		}
		size := decimal.Zero
		if r.Size.Valid && r.Size.Value.IsPositive() {
			size = r.Size.Value
		}
		ev.Trade = &PublicTrade{
			Token:      r.AssetID,
			Condition:  r.Market,
			Side:       r.Side,
			Price:      r.Price.Value,
			Size:       size,
			ExchangeMS: ts,
			ReceivedAt: recvAt,
		}
		return ev, nil
	case "market_resolved":
		if r.Market == "" {
			return WSEvent{}, errors.New("missing resolved condition")
		}
		return ev, nil
	default:
		return WSEvent{}, errors.New("ignored event type")
	}
}
