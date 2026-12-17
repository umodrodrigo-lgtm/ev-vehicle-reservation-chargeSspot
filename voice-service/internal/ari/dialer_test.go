package ari

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/chargespot/voice-service/internal/calls"
)

const vid = "8f3c2a10-4b5e-4c6d-9e7f-0a1b2c3d4e5f"

// fakeAsterisk is a tiny ARI: it records REST requests and pushes events on the WebSocket.
type fakeAsterisk struct {
	t    *testing.T
	srv  *httptest.Server
	reqs chan request

	mu         sync.Mutex
	conn       *websocket.Conn
	failDial   bool
	connects   int
	wsUsername string
}

type request struct {
	Method, Path string
	Query        url.Values
}

func newFakeAsterisk(t *testing.T) *fakeAsterisk {
	f := &fakeAsterisk{t: t, reqs: make(chan request, 64)}
	up := websocket.Upgrader{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "chargespot" || pass != "pw" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/ari/events" {
			if r.URL.Query().Get("app") != "chargespot-otp" {
				http.Error(w, "bad app", http.StatusBadRequest)
				return
			}
			c, err := up.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			f.mu.Lock()
			f.conn, f.connects, f.wsUsername = c, f.connects+1, user
			f.mu.Unlock()
			go func() { // drain, so pings get their pongs
				for {
					if _, _, err := c.ReadMessage(); err != nil {
						return
					}
				}
			}()
			return
		}
		f.reqs <- request{r.Method, r.URL.Path, r.URL.Query()}
		f.mu.Lock()
		fail := f.failDial && r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/ari/channels/") && !strings.Contains(r.URL.Path, "/play/")
		f.mu.Unlock()
		if fail {
			http.Error(w, `{"message":"Allocation failed"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeAsterisk) send(ev Event) {
	f.t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.conn.WriteJSON(ev); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fakeAsterisk) next(t *testing.T) request {
	t.Helper()
	select {
	case r := <-f.reqs:
		return r
	case <-time.After(3 * time.Second):
		t.Fatal("no request to Asterisk")
		return request{}
	}
}

// expectPlay waits for a play request and returns its playback id and media.
func (f *fakeAsterisk) expectPlay(t *testing.T) (id, media string) {
	t.Helper()
	r := f.next(t)
	prefix := "/ari/channels/" + vid + "/play/"
	if r.Method != http.MethodPost || !strings.HasPrefix(r.Path, prefix) {
		t.Fatalf("want a play request, got %s %s", r.Method, r.Path)
	}
	return strings.TrimPrefix(r.Path, prefix), r.Query.Get("media")
}

func (f *fakeAsterisk) finished(id string) {
	f.send(Event{Type: "PlaybackFinished", Playback: &Playback{ID: id, TargetURI: "channel:" + vid, State: "done"}})
}

func (f *fakeAsterisk) key(d string) {
	f.send(Event{Type: "ChannelDtmfReceived", Digit: d, Channel: &Channel{ID: vid, Name: "PJSIP/telnyx-00000001"}})
}

func (f *fakeAsterisk) quiet(t *testing.T) {
	t.Helper()
	select {
	case r := <-f.reqs:
		t.Fatalf("unexpected request %s %s %v", r.Method, r.Path, r.Query)
	case <-time.After(60 * time.Millisecond):
	}
}

// events records what the dialer tells the manager.
type events struct{ ch chan string }

func (e *events) Progress(id, callID, status string) { e.ch <- "progress " + id + " " + callID + " " + status }
func (e *events) HungUp(id, callID, cause string)    { e.ch <- "hungup " + id + " " + callID + " " + cause }
func (e *events) Failed(id, status, cause string)    { e.ch <- "failed " + id + " " + status + " " + cause }

func (e *events) next(t *testing.T) string {
	t.Helper()
	select {
	case s := <-e.ch:
		return s
	case <-time.After(3 * time.Second):
		t.Fatal("no event for the manager")
		return ""
	}
}

func setup(t *testing.T, pressAnyKey bool) (*fakeAsterisk, *Dialer, *events) {
	t.Helper()
	f := newFakeAsterisk(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	var d *Dialer
	client, err := New(Config{URL: f.srv.URL, Username: "chargespot", Password: "pw", App: "chargespot-otp", Log: log,
		OnEvent: func(ev Event) { d.HandleEvent(ev) }})
	if err != nil {
		t.Fatal(err)
	}
	d = NewDialer(DialerConfig{App: "chargespot-otp", Endpoint: "telnyx", RingTimeout: 30 * time.Second, Sounds: "chargespot",
		PressAnyKey: pressAnyKey, KeyTimeout: 80 * time.Millisecond, MenuTimeout: 80 * time.Millisecond,
		MaxRepeats: 3, MaxBadKeys: 3}, client, client.Connected, log)
	ev := &events{ch: make(chan string, 32)}
	d.Events = ev
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go client.Run(ctx)
	deadline := time.Now().Add(3 * time.Second)
	for !d.Connected() {
		if time.Now().After(deadline) {
			t.Fatal("never connected")
		}
		time.Sleep(5 * time.Millisecond)
	}
	return f, d, ev
}

func dial(t *testing.T, f *fakeAsterisk, d *Dialer) {
	t.Helper()
	if err := d.Dial(context.Background(), calls.Dial{ID: vid, Phone: "+94712777453", Code: "5731"}); err != nil {
		t.Fatal(err)
	}
	r := f.next(t)
	if r.Method != http.MethodPost || r.Path != "/ari/channels/"+vid {
		t.Fatalf("originate: got %s %s", r.Method, r.Path)
	}
	for k, want := range map[string]string{"endpoint": "PJSIP/+94712777453@telnyx", "app": "chargespot-otp", "timeout": "30"} {
		if got := r.Query.Get(k); got != want {
			t.Fatalf("originate %s = %q, want %q", k, got, want)
		}
	}
	for k, v := range r.Query {
		if strings.Contains(strings.Join(v, ","), "5731") {
			t.Fatalf("the code was sent to Asterisk in %s", k)
		}
	}
}

func answer(f *fakeAsterisk) {
	ch := &Channel{ID: vid, Name: "PJSIP/telnyx-00000001", State: "Ringing"}
	f.send(Event{Type: "ChannelStateChange", Channel: ch})
	up := *ch
	up.State = "Up"
	f.send(Event{Type: "ChannelStateChange", Channel: &up})
	f.send(Event{Type: "StasisStart", Application: "chargespot-otp", Channel: &up})
}

const code = "sound:chargespot/intro,sound:chargespot/digit-5,sound:chargespot/digit-7,sound:chargespot/digit-3,sound:chargespot/digit-1"

func TestAnsweredCallPlaysCodeRepeatsAndHangsUp(t *testing.T) {
	f, d, ev := setup(t, true)
	dial(t, f, d)
	answer(f)
	for _, want := range []string{
		"progress " + vid + " PJSIP/telnyx-00000001 ringing",
		"progress " + vid + " PJSIP/telnyx-00000001 answered",
		"progress " + vid + " PJSIP/telnyx-00000001 answered", // StasisStart too; the manager keeps one
	} {
		if got := ev.next(t); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}

	// Press any key: a key interrupts the prompt.
	id, media := f.expectPlay(t)
	if media != "sound:chargespot/press-any-key" {
		t.Fatalf("first sound %q", media)
	}
	f.key("9")
	if r := f.next(t); r.Method != http.MethodDelete || r.Path != "/ari/playbacks/"+id {
		t.Fatalf("prompt not stopped: %s %s", r.Method, r.Path)
	}

	// The code, in one playback; keys pressed meanwhile are ignored.
	id, media = f.expectPlay(t)
	if media != code {
		t.Fatalf("code sounds %q", media)
	}
	f.key("1")
	f.quiet(t)
	f.finished(id)

	// Menu: 1 repeats the code.
	id, media = f.expectPlay(t)
	if media != "sound:chargespot/repeat-menu" {
		t.Fatalf("menu sound %q", media)
	}
	f.finished(id)
	f.key("1")
	id, media = f.expectPlay(t)
	if media != code {
		t.Fatalf("repeat: %q", media)
	}
	f.finished(id)

	// Menu again: no key -> goodbye -> hang up.
	id, _ = f.expectPlay(t)
	f.finished(id)
	id, media = f.expectPlay(t)
	if media != "sound:chargespot/goodbye" {
		t.Fatalf("want goodbye, got %q", media)
	}
	f.finished(id)
	if r := f.next(t); r.Method != http.MethodDelete || r.Path != "/ari/channels/"+vid {
		t.Fatalf("want hangup, got %s %s", r.Method, r.Path)
	}

	f.send(Event{Type: "ChannelDestroyed", Cause: 16, CauseTxt: "Normal Clearing", Channel: &Channel{ID: vid, Name: "PJSIP/telnyx-00000001"}})
	if got := ev.next(t); got != "hungup "+vid+" PJSIP/telnyx-00000001 16" {
		t.Fatalf("got %q", got)
	}
}

func TestNoKeyMeansVoicemailAndTheCodeIsNeverPlayed(t *testing.T) {
	f, d, _ := setup(t, true)
	dial(t, f, d)
	answer(f)
	id, _ := f.expectPlay(t)
	f.finished(id)
	if r := f.next(t); r.Method != http.MethodDelete || r.Path != "/ari/channels/"+vid {
		t.Fatalf("want hangup, got %s %s %v", r.Method, r.Path, r.Query)
	}
}

func TestWithoutPressAnyKeyTheCodePlaysAtOnce(t *testing.T) {
	f, d, _ := setup(t, false)
	dial(t, f, d)
	answer(f)
	if _, media := f.expectPlay(t); media != code {
		t.Fatalf("first sound %q", media)
	}
}

func TestWrongKeysThenGoodbye(t *testing.T) {
	f, d, _ := setup(t, false)
	dial(t, f, d)
	answer(f)
	id, _ := f.expectPlay(t) // code
	f.finished(id)
	for i := 1; i <= 3; i++ {
		id, media := f.expectPlay(t)
		if media != "sound:chargespot/repeat-menu" {
			t.Fatalf("round %d: want menu, got %q", i, media)
		}
		f.key("7")
		f.next(t) // stop the menu prompt
		if i == 3 {
			break
		}
		id, media = f.expectPlay(t)
		if media != "sound:chargespot/invalid" {
			t.Fatalf("round %d: want invalid, got %q", i, media)
		}
		f.finished(id)
	}
	if _, media := f.expectPlay(t); media != "sound:chargespot/goodbye" {
		t.Fatalf("want goodbye, got %q", media)
	}
}

func TestBusyCallReportsCauseWithoutPlaying(t *testing.T) {
	f, d, ev := setup(t, true)
	dial(t, f, d)
	f.send(Event{Type: "ChannelDestroyed", Cause: 17, CauseTxt: "User busy", Channel: &Channel{ID: vid, Name: "PJSIP/telnyx-00000002"}})
	if got := ev.next(t); got != "hungup "+vid+" PJSIP/telnyx-00000002 17" {
		t.Fatalf("got %q", got)
	}
	// A late StasisStart for a gone channel starts nothing.
	f.send(Event{Type: "StasisStart", Channel: &Channel{ID: vid, State: "Up"}})
	f.quiet(t)
}

func TestOriginateErrorNeverShowsTheCode(t *testing.T) {
	f, d, _ := setup(t, true)
	f.mu.Lock()
	f.failDial = true
	f.mu.Unlock()
	err := d.Dial(context.Background(), calls.Dial{ID: vid, Phone: "+94712777453", Code: "5731"})
	if err == nil || strings.Contains(err.Error(), "5731") || strings.Contains(err.Error(), "+9471") {
		t.Fatalf("got %v", err)
	}
	if d.get(vid) != nil {
		t.Fatal("failed call kept")
	}
}

func TestClientReconnects(t *testing.T) {
	f, d, _ := setup(t, true)
	f.mu.Lock()
	_ = f.conn.Close()
	f.mu.Unlock()
	deadline := time.Now().Add(4 * time.Second)
	for {
		f.mu.Lock()
		n := f.connects
		f.mu.Unlock()
		if n == 2 && d.Connected() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("did not reconnect (connects=%d)", n)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestWrongPasswordIsReported(t *testing.T) {
	f := newFakeAsterisk(t)
	c, _ := New(Config{URL: f.srv.URL, Username: "chargespot", Password: "nope", App: "chargespot-otp"})
	err := c.stream(context.Background())
	if err == nil || !strings.Contains(err.Error(), "password") {
		t.Fatalf("got %v", err)
	}
}
