// Package ami is a small client for the Asterisk Manager Interface (AMI).
//
// AMI is a line-based text protocol over TCP. Every message is a block of "Key: Value" lines
// ended by an empty line. The client sends actions ("Action: Originate ...") and Asterisk
// answers each with a response carrying the same ActionID; independently, it pushes events
// ("Event: Newstate ...") about calls.
//
// The client keeps one logged-in connection open, reconnects with backoff when it drops,
// pings Asterisk to notice dead connections, and hands every event to a callback.
package ami

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Message is one AMI message (a response or an event). Repeated keys keep the last value,
// which is enough for the responses and call events this service reads.
type Message map[string]string

// Get returns a field, or "" when it is missing.
func (m Message) Get(key string) string { return m[key] }

// Header is one "Key: Value" line of an action. Actions are a list, not a map, because some
// keys repeat (Originate takes one "Variable" line per channel variable).
type Header struct{ Key, Value string }

var (
	// ErrNotConnected means there is no logged-in AMI connection right now.
	ErrNotConnected = errors.New("ami: not connected")
	// ErrDisconnected means the connection dropped before the response arrived.
	ErrDisconnected = errors.New("ami: connection lost before the response")
	errBadValue     = errors.New("ami: header contains a line break")
)

// Config configures a Client.
type Config struct {
	Addr     string // host:port, normally 127.0.0.1:5038
	Username string
	Secret   string
	// Events is the event mask sent at login ("call" for call events only).
	Events string
	// OnEvent receives every event, on the connection's reader goroutine: keep it short.
	OnEvent func(Message)
	Log     *slog.Logger

	DialTimeout  time.Duration // default 5s
	PingInterval time.Duration // default 20s
	MaxBackoff   time.Duration // default 30s
}

// Client is a self-reconnecting AMI connection. Create it with New and start it with Run.
type Client struct {
	cfg       Config
	seq       atomic.Uint64
	connected atomic.Bool

	mu      sync.Mutex // guards conn and pending
	conn    net.Conn
	pending map[string]chan Message

	writeMu sync.Mutex // one action is written at a time
}

// New returns a client; nothing connects until Run is called.
func New(cfg Config) *Client {
	if cfg.DialTimeout == 0 {
		cfg.DialTimeout = 5 * time.Second
	}
	if cfg.PingInterval == 0 {
		cfg.PingInterval = 20 * time.Second
	}
	if cfg.MaxBackoff == 0 {
		cfg.MaxBackoff = 30 * time.Second
	}
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if cfg.OnEvent == nil {
		cfg.OnEvent = func(Message) {}
	}
	return &Client{cfg: cfg, pending: map[string]chan Message{}}
}

// Connected reports whether the client is logged in right now.
func (c *Client) Connected() bool { return c.connected.Load() }

// Run keeps the connection up until ctx is cancelled.
func (c *Client) Run(ctx context.Context) {
	backoff := time.Second
	for {
		started := time.Now()
		err := c.session(ctx)
		if ctx.Err() != nil {
			return
		}
		// A session that lived a while was healthy: retry quickly next time.
		if time.Since(started) > time.Minute {
			backoff = time.Second
		}
		c.cfg.Log.Warn("ami: disconnected, will reconnect", "err", err, "retry_in", backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, c.cfg.MaxBackoff)
	}
}

// session runs one connection: dial, login, then ping until it fails or ctx ends.
func (c *Client) session(ctx context.Context) error {
	d := net.Dialer{Timeout: c.cfg.DialTimeout}
	conn, err := d.DialContext(ctx, "tcp", c.cfg.Addr)
	if err != nil {
		return err
	}
	defer conn.Close()

	r := bufio.NewReader(conn)
	_ = conn.SetReadDeadline(time.Now().Add(c.cfg.DialTimeout))
	banner, err := r.ReadString('\n')
	if err != nil {
		return fmt.Errorf("read banner: %w", err)
	}
	if !strings.HasPrefix(banner, "Asterisk Call Manager") {
		return fmt.Errorf("unexpected banner %q", strings.TrimSpace(banner))
	}
	_ = conn.SetReadDeadline(time.Time{})

	c.mu.Lock()
	c.conn = conn
	c.mu.Unlock()

	readerDone := make(chan error, 1)
	go func() { readerDone <- c.readLoop(r) }()
	defer func() {
		c.connected.Store(false)
		_ = conn.Close()
		c.mu.Lock()
		c.conn = nil
		for id, ch := range c.pending {
			close(ch)
			delete(c.pending, id)
		}
		c.mu.Unlock()
	}()

	login := []Header{H("Username", c.cfg.Username), H("Secret", c.cfg.Secret)}
	if c.cfg.Events != "" {
		login = append(login, H("Events", c.cfg.Events))
	}
	resp, err := c.send(ctx, "Login", login, 5*time.Second)
	if err != nil {
		return fmt.Errorf("login: %w", err)
	}
	if resp.Get("Response") != "Success" {
		// Never log the secret; Asterisk's message is just "Authentication failed".
		return fmt.Errorf("login refused: %s", resp.Get("Message"))
	}
	c.connected.Store(true)
	c.cfg.Log.Info("ami: connected", "addr", c.cfg.Addr, "user", c.cfg.Username)

	ping := time.NewTicker(c.cfg.PingInterval)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-readerDone:
			return err
		case <-ping.C:
			if _, err := c.send(ctx, "Ping", nil, 5*time.Second); err != nil {
				return fmt.Errorf("ping: %w", err)
			}
		}
	}
}

// Action sends an action and waits for its response. A Header named ActionID sets the id
// (so events such as OriginateResponse can be matched to it); otherwise one is generated.
func (c *Client) Action(ctx context.Context, action string, headers []Header) (Message, error) {
	if !c.Connected() {
		return nil, ErrNotConnected
	}
	return c.send(ctx, action, headers, 10*time.Second)
}

func (c *Client) send(ctx context.Context, action string, headers []Header, timeout time.Duration) (Message, error) {
	id := ""
	var b strings.Builder
	b.WriteString("Action: " + action + "\r\n")
	for _, h := range headers {
		// A line break in a value would let it smuggle extra headers or actions.
		if strings.ContainsAny(h.Key, "\r\n:") || strings.ContainsAny(h.Value, "\r\n") {
			return nil, errBadValue
		}
		if strings.EqualFold(h.Key, "ActionID") {
			id = h.Value
			continue
		}
		b.WriteString(h.Key + ": " + h.Value + "\r\n")
	}
	if id == "" {
		id = "cs-" + strconv.FormatUint(c.seq.Add(1), 10)
	}
	b.WriteString("ActionID: " + id + "\r\n\r\n")

	ch := make(chan Message, 1)
	c.mu.Lock()
	conn := c.conn
	if conn == nil {
		c.mu.Unlock()
		return nil, ErrNotConnected
	}
	if _, dup := c.pending[id]; dup {
		c.mu.Unlock()
		return nil, fmt.Errorf("ami: action id %q already in flight", id)
	}
	c.pending[id] = ch
	c.mu.Unlock()
	forget := func() {
		c.mu.Lock()
		if c.pending[id] == ch {
			delete(c.pending, id)
		}
		c.mu.Unlock()
	}

	c.writeMu.Lock()
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, err := io.WriteString(conn, b.String())
	c.writeMu.Unlock()
	if err != nil {
		forget()
		_ = conn.Close() // the reader notices and the session reconnects
		return nil, fmt.Errorf("ami: write: %w", err)
	}

	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case msg, ok := <-ch:
		if !ok {
			return nil, ErrDisconnected
		}
		return msg, nil
	case <-t.C:
		forget()
		return nil, fmt.Errorf("ami: no response to %s within %s", action, timeout)
	case <-ctx.Done():
		forget()
		return nil, ctx.Err()
	}
}

// readLoop reads messages until the connection fails, routing responses to the waiting
// action and events to OnEvent.
func (c *Client) readLoop(r *bufio.Reader) error {
	for {
		msg, err := readMessage(r)
		if err != nil {
			return err
		}
		if msg.Get("Event") != "" {
			c.cfg.OnEvent(msg)
			continue
		}
		if msg.Get("Response") == "" {
			continue
		}
		id := msg.Get("ActionID")
		c.mu.Lock()
		ch := c.pending[id]
		delete(c.pending, id)
		c.mu.Unlock()
		if ch != nil {
			ch <- msg
		}
	}
}

// readMessage reads one block of "Key: Value" lines ended by an empty line.
func readMessage(r *bufio.Reader) (Message, error) {
	msg := Message{}
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			if len(msg) == 0 {
				continue // stray blank line between messages
			}
			return msg, nil
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue // e.g. free text from a Command action; not used here
		}
		msg[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
}

// H builds a Header.
func H(key, value string) Header { return Header{Key: key, Value: value} }
