package ami

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeAsterisk is a minimal AMI server: it answers Login, Ping and Originate, and can push
// events. Each accepted connection is handled until it closes.
type fakeAsterisk struct {
	t      *testing.T
	ln     net.Listener
	secret string

	mu      sync.Mutex
	conns   []net.Conn
	actions []Message
	logins  int
}

func newFakeAsterisk(t *testing.T, secret string) *fakeAsterisk {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeAsterisk{t: t, ln: ln, secret: secret}
	go f.accept()
	t.Cleanup(func() { ln.Close(); f.dropAll() })
	return f
}

func (f *fakeAsterisk) accept() {
	for {
		c, err := f.ln.Accept()
		if err != nil {
			return
		}
		f.mu.Lock()
		f.conns = append(f.conns, c)
		f.mu.Unlock()
		go f.serve(c)
	}
}

func (f *fakeAsterisk) serve(c net.Conn) {
	defer c.Close()
	io.WriteString(c, "Asterisk Call Manager/11.0.0\r\n")
	r := bufio.NewReader(c)
	for {
		m, err := readMessage(r)
		if err != nil {
			return
		}
		f.mu.Lock()
		f.actions = append(f.actions, m)
		f.mu.Unlock()
		id := m.Get("ActionID")
		switch m.Get("Action") {
		case "Login":
			f.mu.Lock()
			f.logins++
			f.mu.Unlock()
			if m.Get("Secret") != f.secret {
				fmt.Fprintf(c, "Response: Error\r\nActionID: %s\r\nMessage: Authentication failed\r\n\r\n", id)
				continue
			}
			fmt.Fprintf(c, "Response: Success\r\nActionID: %s\r\nMessage: Authentication accepted\r\n\r\n", id)
		case "Ping":
			fmt.Fprintf(c, "Response: Success\r\nActionID: %s\r\nPing: Pong\r\n\r\n", id)
		default:
			fmt.Fprintf(c, "Response: Success\r\nActionID: %s\r\nMessage: Originate successfully queued\r\n\r\n", id)
		}
	}
}

func (f *fakeAsterisk) push(event string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.conns {
		io.WriteString(c, event)
	}
}

func (f *fakeAsterisk) dropAll() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.conns {
		c.Close()
	}
	f.conns = nil
}

func (f *fakeAsterisk) loginCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.logins
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestLoginActionAndEvents(t *testing.T) {
	f := newFakeAsterisk(t, "s3cret")
	events := make(chan Message, 4)
	c := New(Config{Addr: f.ln.Addr().String(), Username: "chargespot", Secret: "s3cret", Events: "call",
		Log: quietLog(), OnEvent: func(m Message) { events <- m }})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.Run(ctx)
	waitFor(t, "login", c.Connected)

	resp, err := c.Action(ctx, "Originate", []Header{H("ActionID", "abc"), H("Variable", "OTP=1234"), H("Variable", "X=1")})
	if err != nil || resp.Get("Response") != "Success" || resp.Get("ActionID") != "abc" {
		t.Fatalf("originate: %v %v", resp, err)
	}
	f.mu.Lock()
	login := f.actions[0]
	f.mu.Unlock()
	if login.Get("Events") != "call" || login.Get("Username") != "chargespot" {
		t.Fatalf("login headers: %v", login)
	}

	f.push("Event: Newstate\r\nUniqueid: abc\r\nChannelStateDesc: Ringing\r\n\r\n")
	select {
	case ev := <-events:
		if ev.Get("Event") != "Newstate" || ev.Get("ChannelStateDesc") != "Ringing" {
			t.Fatalf("event: %v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no event")
	}
}

func TestRejectsLineBreaksInValues(t *testing.T) {
	f := newFakeAsterisk(t, "s3cret")
	c := New(Config{Addr: f.ln.Addr().String(), Secret: "s3cret", Log: quietLog()})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.Run(ctx)
	waitFor(t, "login", c.Connected)

	_, err := c.Action(ctx, "Originate", []Header{H("Variable", "OTP=1234\r\nAction: Command")})
	if err != errBadValue {
		t.Fatalf("want errBadValue, got %v", err)
	}
}

func TestReconnectsAfterDrop(t *testing.T) {
	f := newFakeAsterisk(t, "s3cret")
	c := New(Config{Addr: f.ln.Addr().String(), Secret: "s3cret", Log: quietLog(), MaxBackoff: 50 * time.Millisecond})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.Run(ctx)
	waitFor(t, "first login", c.Connected)

	f.dropAll()
	waitFor(t, "disconnect noticed", func() bool { return !c.Connected() })
	waitFor(t, "second login", func() bool { return c.Connected() && f.loginCount() >= 2 })

	if _, err := c.Action(ctx, "Ping", nil); err != nil {
		t.Fatalf("action after reconnect: %v", err)
	}
}

func TestWrongSecretStaysDisconnected(t *testing.T) {
	f := newFakeAsterisk(t, "right")
	c := New(Config{Addr: f.ln.Addr().String(), Secret: "wrong", Log: quietLog(), MaxBackoff: 20 * time.Millisecond})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.Run(ctx)
	waitFor(t, "a few login attempts", func() bool { return f.loginCount() >= 2 })
	if c.Connected() {
		t.Fatal("connected with a wrong secret")
	}
	if _, err := c.Action(ctx, "Ping", nil); err != ErrNotConnected {
		t.Fatalf("want ErrNotConnected, got %v", err)
	}
}

func TestReadMessage(t *testing.T) {
	r := bufio.NewReader(strings.NewReader("\r\nEvent: Hangup\r\nCause: 16\r\nCause-txt: Normal Clearing\r\n\r\n"))
	m, err := readMessage(r)
	if err != nil || m.Get("Event") != "Hangup" || m.Get("Cause-txt") != "Normal Clearing" {
		t.Fatalf("%v %v", m, err)
	}
}
