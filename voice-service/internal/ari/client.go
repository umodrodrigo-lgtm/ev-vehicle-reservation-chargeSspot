// Package ari talks to the Asterisk REST Interface (ARI) and runs ChargeSpot's verification
// call over it (CALL_CONTROL=ari).
//
// ARI has two halves. Requests ("originate a call", "play these sounds", "hang up") are
// plain HTTP calls to /ari/... Events ("the phone is ringing", "a key was pressed", "the
// sound finished") arrive as JSON messages on one WebSocket, /ari/events?app=<name>. A call
// that is answered enters the named Stasis application, and from then on this service, not
// the dialplan, decides what the caller hears.
//
// Client keeps the WebSocket up (reconnecting with backoff, pinging to notice dead
// connections) and hands every event to a callback. Dialer is the call flow.
package ari

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// Event is one ARI event, with the fields this service reads.
type Event struct {
	Type        string    `json:"type"`
	Application string    `json:"application,omitempty"`
	Channel     *Channel  `json:"channel,omitempty"`
	Playback    *Playback `json:"playback,omitempty"`
	Digit       string    `json:"digit,omitempty"`     // ChannelDtmfReceived
	Cause       int       `json:"cause,omitempty"`     // ChannelDestroyed: Q.850 cause
	CauseTxt    string    `json:"cause_txt,omitempty"` // ChannelDestroyed
}

// Channel is the channel object inside an event.
type Channel struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State string `json:"state"` // Down, Ring, Ringing, Up, ...
}

// Playback is the playback object inside PlaybackStarted / PlaybackFinished.
type Playback struct {
	ID        string `json:"id"`
	TargetURI string `json:"target_uri"` // "channel:<channel id>"
	State     string `json:"state"`      // done, failed, ...
}

// Config configures a Client.
type Config struct {
	URL      string // Asterisk's HTTP server, normally http://127.0.0.1:8088
	Username string // ari.conf user
	Password string
	App      string // Stasis application name ("chargespot-otp")
	// OnEvent receives every event, on the WebSocket reader goroutine: keep it short.
	OnEvent func(Event)
	Log     *slog.Logger

	HTTPTimeout  time.Duration // per REST request, default 5s
	PingInterval time.Duration // default 20s
	MaxBackoff   time.Duration // default 30s
}

// Client is an ARI connection. Create it with New and start the event stream with Run.
type Client struct {
	cfg       Config
	base      *url.URL
	http      *http.Client
	connected atomic.Bool
}

// StatusError is a REST request Asterisk answered with an error status.
type StatusError struct {
	Method, Path string
	Code         int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("ari: %s %s: HTTP %d", e.Method, e.Path, e.Code)
}

// IsNotFound reports whether err is a 404 (for example hanging up a channel that is gone).
func IsNotFound(err error) bool {
	var se *StatusError
	return errors.As(err, &se) && se.Code == http.StatusNotFound
}

// New returns a client; the event stream starts when Run is called.
func New(cfg Config) (*Client, error) {
	u, err := url.Parse(strings.TrimRight(cfg.URL, "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("ari: URL must look like http://127.0.0.1:8088")
	}
	if cfg.HTTPTimeout == 0 {
		cfg.HTTPTimeout = 5 * time.Second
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
		cfg.OnEvent = func(Event) {}
	}
	return &Client{cfg: cfg, base: u, http: &http.Client{Timeout: cfg.HTTPTimeout}}, nil
}

// Connected reports whether the event stream is up, which is also when Asterisk has the
// Stasis application registered and can take calls for it.
func (c *Client) Connected() bool { return c.connected.Load() }

// Do sends one REST request to /ari<path>. Errors name the path but never the query, which
// can hold the sound files that spell out the code.
func (c *Client) Do(ctx context.Context, method, path string, query url.Values) error {
	u := *c.base
	u.Path += "/ari" + path
	u.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, method, u.String(), nil)
	if err != nil {
		return fmt.Errorf("ari: %s %s: bad request", method, path)
	}
	req.SetBasicAuth(c.cfg.Username, c.cfg.Password)
	resp, err := c.http.Do(req)
	if err != nil {
		// The *url.Error would print the full URL, query included: keep only the cause.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("ari: %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode >= 300 {
		return &StatusError{Method: method, Path: path, Code: resp.StatusCode}
	}
	return nil
}

// Run keeps the event stream up until ctx is cancelled.
func (c *Client) Run(ctx context.Context) {
	backoff := time.Second
	for {
		started := time.Now()
		err := c.stream(ctx)
		if ctx.Err() != nil {
			return
		}
		if time.Since(started) > time.Minute {
			backoff = time.Second
		}
		c.cfg.Log.Warn("ari: disconnected, will reconnect", "err", err, "retry_in", backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, c.cfg.MaxBackoff)
	}
}

func (c *Client) stream(ctx context.Context) error {
	u := *c.base
	if u.Scheme == "https" {
		u.Scheme = "wss"
	} else {
		u.Scheme = "ws"
	}
	u.Path += "/ari/events"
	u.RawQuery = url.Values{"app": {c.cfg.App}}.Encode()

	auth := "Basic " + base64.StdEncoding.EncodeToString([]byte(c.cfg.Username+":"+c.cfg.Password))
	dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	conn, resp, err := dialer.DialContext(ctx, u.String(), http.Header{"Authorization": {auth}})
	if err != nil {
		if resp != nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusUnauthorized {
				return fmt.Errorf("wrong ARI user name or password (check ari.conf and ARI_PASSWORD)")
			}
			return fmt.Errorf("%w (HTTP %d)", err, resp.StatusCode)
		}
		return err
	}
	defer conn.Close()

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()

	wait := 3 * c.cfg.PingInterval
	_ = conn.SetReadDeadline(time.Now().Add(wait))
	conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(wait)) })
	go func() {
		t := time.NewTicker(c.cfg.PingInterval)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				// WriteControl may run alongside the reader; nothing else writes.
				if conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)) != nil {
					_ = conn.Close()
					return
				}
			}
		}
	}()

	conn.SetReadLimit(1 << 20)
	c.connected.Store(true)
	defer c.connected.Store(false)
	c.cfg.Log.Info("ari: connected", "app", c.cfg.App)

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return err
		}
		_ = conn.SetReadDeadline(time.Now().Add(wait))
		var ev Event
		if err := json.Unmarshal(data, &ev); err != nil {
			c.cfg.Log.Warn("ari: unreadable event", "err", err)
			continue
		}
		c.cfg.OnEvent(ev)
	}
}
