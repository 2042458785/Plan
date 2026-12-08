package ws

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 8192,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

type ClientMessage struct {
	Op    string     `json:"op"` // subscribe, unsubscribe, ping, login
	Token string     `json:"token,omitempty"`
	Args  []SubTopic `json:"args,omitempty"`
}

type SubTopic struct {
	Channel string `json:"channel"` // tickers, books, trades, orders, alerts
	InstID  string `json:"instId,omitempty"`
	Token   string `json:"token,omitempty"`
}

type PushMessage struct {
	Arg  SubTopic `json:"arg"`
	Data any      `json:"data"`
}

type client struct {
	conn   *websocket.Conn
	send   chan []byte
	mu     sync.RWMutex
	userID string
	subs   map[string]bool // "channel:instId" or "channel:*"
}

func (c *client) subscribed(channel, instID string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.subs[channel+":*"] || c.subs[channel+":"+instID]
}

func (c *client) getUserID() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.userID
}

// Hub manages concurrent WebSocket connections with OKX v5 channel semantics
// and per-user isolation on private channels (orders, alerts).
type Hub struct {
	mu            sync.RWMutex
	clients       map[*client]bool
	validateToken func(token string) (string, bool)
	defaultUserID string
	strictAuth    bool
}

func NewHub() *Hub {
	return &Hub{
		clients: make(map[*client]bool),
	}
}

func (h *Hub) SetAuth(validate func(token string) (string, bool), defaultUserID string, strict bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.validateToken = validate
	h.defaultUserID = defaultUserID
	h.strictAuth = strict
}

func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	uid := ""
	tok := r.URL.Query().Get("token")
	if tok == "" {
		tok = r.Header.Get("Authorization")
	}
	h.mu.RLock()
	validator := h.validateToken
	defUID := h.defaultUserID
	strict := h.strictAuth
	h.mu.RUnlock()

	if tok != "" && validator != nil {
		if resolved, ok := validator(tok); ok {
			uid = resolved
		}
	} else if !strict {
		uid = defUID
	}

	c := &client{
		conn:   conn,
		send:   make(chan []byte, 256),
		userID: uid,
		subs: map[string]bool{
			"tickers:*": true,
		},
	}

	h.mu.Lock()
	h.clients[c] = true
	h.mu.Unlock()

	go h.writePump(c)
	h.readPump(c)
}

func (h *Hub) readPump(c *client) {
	defer func() {
		h.mu.Lock()
		delete(h.clients, c)
		h.mu.Unlock()
		close(c.send)
		_ = c.conn.Close()
	}()
	c.conn.SetReadLimit(65536)
	_ = c.conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	c.conn.SetPongHandler(func(string) error {
		_ = c.conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		return nil
	})

	for {
		_, raw, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		_ = c.conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		if string(raw) == "ping" {
			select {
			case c.send <- []byte("pong"):
			default:
			}
			continue
		}
		var msg ClientMessage
		if err := json.Unmarshal(raw, &msg); err != nil {
			continue
		}
		switch msg.Op {
		case "ping":
			select {
			case c.send <- []byte(`{"event":"pong"}`):
			default:
			}
		case "login":
			tok := msg.Token
			if tok == "" && len(msg.Args) > 0 {
				tok = msg.Args[0].Token
			}
			h.mu.RLock()
			validator := h.validateToken
			h.mu.RUnlock()
			if validator != nil {
				if uid, ok := validator(tok); ok {
					c.mu.Lock()
					c.userID = uid
					c.mu.Unlock()
					select {
					case c.send <- []byte(`{"event":"login","code":"0"}`):
					default:
					}
					continue
				}
			}
			select {
			case c.send <- []byte(`{"event":"login","code":"1","msg":"invalid token"}`):
			default:
			}
		case "subscribe":
			c.mu.Lock()
			for _, arg := range msg.Args {
				if (arg.Channel == "orders" || arg.Channel == "alerts") && c.userID == "" {
					continue
				}
				inst := arg.InstID
				if inst == "" {
					inst = "*"
				}
				c.subs[arg.Channel+":"+inst] = true
			}
			c.mu.Unlock()
		case "unsubscribe":
			c.mu.Lock()
			for _, arg := range msg.Args {
				inst := arg.InstID
				if inst == "" {
					inst = "*"
				}
				delete(c.subs, arg.Channel+":"+inst)
			}
			c.mu.Unlock()
		}
	}
}

func (h *Hub) writePump(c *client) {
	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(8 * time.Second))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, nil)
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(8 * time.Second))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func (h *Hub) Broadcast(channel, instID string, data any) {
	h.mu.RLock()
	if len(h.clients) == 0 {
		h.mu.RUnlock()
		return
	}
	payload, err := json.Marshal(PushMessage{
		Arg:  SubTopic{Channel: channel, InstID: instID},
		Data: data,
	})
	if err != nil {
		h.mu.RUnlock()
		return
	}
	for c := range h.clients {
		if c.subscribed(channel, instID) {
			select {
			case c.send <- payload:
			default:
			}
		}
	}
	h.mu.RUnlock()
}

// BroadcastUser delivers private channel payloads (orders, alerts) strictly to sockets
// authenticated as targetUserID.
func (h *Hub) BroadcastUser(targetUserID, channel, instID string, data any) {
	if targetUserID == "" {
		return
	}
	h.mu.RLock()
	if len(h.clients) == 0 {
		h.mu.RUnlock()
		return
	}
	payload, err := json.Marshal(PushMessage{
		Arg:  SubTopic{Channel: channel, InstID: instID},
		Data: data,
	})
	if err != nil {
		h.mu.RUnlock()
		return
	}
	for c := range h.clients {
		if c.getUserID() == targetUserID && c.subscribed(channel, instID) {
			select {
			case c.send <- payload:
			default:
			}
		}
	}
	h.mu.RUnlock()
}
