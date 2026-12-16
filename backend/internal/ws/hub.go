// Package ws pushes live updates to browsers over WebSockets (GET /ws).
//
// Anyone may connect and receive public events (charger status). To also get their own
// events (booking and charging updates, new notifications), a client sends its access token
// as the first message: {"type":"auth","token":"<jwt>"}. Tokens never go in the URL, so they
// don't end up in logs. Admin-app sessions additionally get the admin feed.
//
// The hub is in-memory, so events reach clients connected to this API process only. Every
// event is a hint to refetch: the REST API stays the source of truth.
package ws

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Event types.
const (
	ChargerStatus      = "charger.status"      // public: {charger_id, station_id}
	ReservationUpdated = "reservation.updated" // owner + admins: {id, status}
	SessionProgress    = "session.progress"    // owner + admins: session view
	NotificationNew    = "notification.new"    // owner: {id, type, title}
	AdminActivity      = "admin.activity"      // admins: {kind, ...}
	PhoneCall          = "phone.call"          // owner + admins: {verification_id, call_status}
)

type Event struct {
	Type string `json:"type"`
	Data any    `json:"data,omitempty"`
}

const (
	sendBuffer   = 32
	writeTimeout = 10 * time.Second
	pingEvery    = 30 * time.Second
	maxMessage   = 8 << 10
)

type client struct {
	send chan []byte
	mu   sync.RWMutex
	user uuid.UUID
	exp  time.Time // the access token's expiry; after it, private events stop until re-auth
	adm  bool
}

func (c *client) identity() (uuid.UUID, bool, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.user == uuid.Nil || time.Now().After(c.exp) {
		return uuid.Nil, false, false
	}
	return c.user, c.adm, true
}

// Hub fans events out to connected clients. A nil *Hub is valid and drops everything, which
// keeps services usable in tests without a hub.
// Identity is who an access token belongs to.
type Identity struct {
	UserID  uuid.UUID
	Admin   bool // an admin-app session
	Expires time.Time
}

// Verifier checks an access token (wired to the auth package by the server).
type Verifier func(token string) (Identity, error)

type Hub struct {
	verify  Verifier
	origins []string

	mu      sync.RWMutex
	clients map[*client]struct{}
}

// NewHub accepts browser connections from the given origins (e.g. http://localhost:5173).
func NewHub(verify Verifier, allowedOrigins []string) *Hub {
	var hosts []string
	for _, o := range allowedOrigins {
		if u, err := url.Parse(o); err == nil && u.Host != "" {
			hosts = append(hosts, u.Host)
		}
	}
	return &Hub{verify: verify, origins: hosts, clients: map[*client]struct{}{}}
}

// Broadcast sends ev to every connected client.
func (h *Hub) Broadcast(ev Event) { h.publish(ev, func(*client) bool { return true }) }

// ToUser sends ev to the signed-in user's connections.
func (h *Hub) ToUser(id uuid.UUID, ev Event) {
	h.publish(ev, func(c *client) bool { u, _, ok := c.identity(); return ok && u == id })
}

// ToAdmins sends ev to admin-app connections.
func (h *Hub) ToAdmins(ev Event) {
	h.publish(ev, func(c *client) bool { _, adm, ok := c.identity(); return ok && adm })
}

// ToUserAndAdmins sends ev to the user and to admins (once each).
func (h *Hub) ToUserAndAdmins(id uuid.UUID, ev Event) {
	h.publish(ev, func(c *client) bool { u, adm, ok := c.identity(); return ok && (adm || u == id) })
}

// Clients returns the number of open connections.
func (h *Hub) Clients() int {
	if h == nil {
		return 0
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

func (h *Hub) publish(ev Event, match func(*client) bool) {
	if h == nil {
		return
	}
	msg, err := json.Marshal(ev)
	if err != nil {
		slog.Warn("ws: marshal event failed", "err", err, "type", ev.Type)
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.clients {
		if !match(c) {
			continue
		}
		select {
		case c.send <- msg:
		default: // a slow client misses events; it refetches on reconnect anyway
		}
	}
}

// Handle upgrades GET /ws.
func (h *Hub) Handle(c *gin.Context) {
	// http.Server's read/write timeouts would otherwise cut long-lived connections.
	rc := http.NewResponseController(c.Writer)
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Time{})

	conn, err := websocket.Accept(c.Writer, c.Request, &websocket.AcceptOptions{OriginPatterns: h.origins})
	if err != nil {
		return // Accept has written the error response
	}
	c.Abort()
	conn.SetReadLimit(maxMessage)

	cl := &client{send: make(chan []byte, sendBuffer)}
	h.mu.Lock()
	h.clients[cl] = struct{}{}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.clients, cl)
		h.mu.Unlock()
	}()

	ctx, cancel := context.WithCancel(c.Request.Context())
	defer cancel()
	go h.writeLoop(ctx, cancel, conn, cl)
	h.readLoop(ctx, conn, cl)
	_ = conn.Close(websocket.StatusNormalClosure, "")
}

type inbound struct {
	Type  string `json:"type"`
	Token string `json:"token"`
}

func (h *Hub) readLoop(ctx context.Context, conn *websocket.Conn, cl *client) {
	for {
		var in inbound
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		if json.Unmarshal(data, &in) != nil {
			continue
		}
		switch in.Type {
		case "auth":
			reply := Event{Type: "auth.ok"}
			if who, err := h.verify(in.Token); err != nil {
				reply = Event{Type: "auth.error"}
			} else {
				cl.mu.Lock()
				cl.user, cl.adm, cl.exp = who.UserID, who.Admin, who.Expires
				cl.mu.Unlock()
			}
			h.direct(cl, reply)
		case "logout":
			cl.mu.Lock()
			cl.user, cl.adm = uuid.Nil, false
			cl.mu.Unlock()
		case "ping":
			h.direct(cl, Event{Type: "pong"})
		}
	}
}

func (h *Hub) direct(cl *client, ev Event) {
	if msg, err := json.Marshal(ev); err == nil {
		select {
		case cl.send <- msg:
		default:
		}
	}
}

func (h *Hub) writeLoop(ctx context.Context, cancel context.CancelFunc, conn *websocket.Conn, cl *client) {
	defer cancel()
	ping := time.NewTicker(pingEvery)
	defer ping.Stop()
	h.direct(cl, Event{Type: "hello"})
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-cl.send:
			wctx, done := context.WithTimeout(ctx, writeTimeout)
			err := conn.Write(wctx, websocket.MessageText, msg)
			done()
			if err != nil {
				return
			}
		case <-ping.C:
			wctx, done := context.WithTimeout(ctx, writeTimeout)
			err := conn.Ping(wctx)
			done()
			if err != nil {
				return
			}
		}
	}
}
