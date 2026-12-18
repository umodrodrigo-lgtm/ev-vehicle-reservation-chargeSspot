package ari

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chargespot/voice-service/internal/calls"
)

// REST is the part of the Client the Dialer uses to send requests.
type REST interface {
	Do(ctx context.Context, method, path string, query url.Values) error
}

// DialerConfig tunes the call flow.
type DialerConfig struct {
	App         string        // Stasis application ("chargespot-otp")
	Endpoint    string        // PJSIP endpoint of the trunk ("telnyx")
	RingTimeout time.Duration // how long the phone rings before giving up
	Sounds      string        // sound folder under sounds/en ("chargespot")
	// PressAnyKey plays "press any key to hear your code" first and hangs up if nobody
	// presses one, so a voicemail box never records the code.
	PressAnyKey bool

	AnswerDelay time.Duration // pause after answering before the first sound (1s)
	KeyTimeout  time.Duration // wait for "press any key" (10s)
	MenuTimeout time.Duration // wait for 1 (repeat) or 2 (goodbye) after the menu (8s)
	MaxRepeats  int           // how many times the code can be repeated (3)
	MaxBadKeys  int           // wrong menu keys before saying goodbye (3)
}

// Dialer places calls with ARI and runs the call flow itself (CALL_CONTROL=ari):
//
//	answer -> [press any key] -> "your code is" 5 7 3 1 -> "press 1 to repeat, 2 to end"
//	   1: say the code again (up to MaxRepeats times)   2 or nothing: goodbye, hang up
//	   another key: "invalid option" and the menu again (up to MaxBadKeys times)
//
// Unlike the AMI version, the code is never handed to Asterisk as a variable: Asterisk is
// only told which sound files to play, one per digit.
type Dialer struct {
	cfg       DialerConfig
	rest      REST
	connected func() bool
	log       *slog.Logger

	// Events is set to the Manager before the first call.
	Events calls.Events

	mu       sync.Mutex
	sessions map[string]*session // by channel id (= verification id)
}

type session struct {
	id      string
	code    string // guarded by Dialer.mu; taken by the call flow, cleared when the call ends
	started bool   // guarded by Dialer.mu: the call flow is running
	events  chan Event
	ctx     context.Context // cancelled when the channel is gone
	cancel  context.CancelFunc
}

var errHungUp = errors.New("caller hung up")

// NewDialer returns a dialer that sends requests with rest and is up while connected says so.
// Feed it every ARI event through HandleEvent.
func NewDialer(cfg DialerConfig, rest REST, connected func() bool, log *slog.Logger) *Dialer {
	if log == nil {
		log = slog.Default()
	}
	return &Dialer{cfg: cfg, rest: rest, connected: connected, log: log, sessions: map[string]*session{}}
}

// Connected implements calls.Dialer.
func (d *Dialer) Connected() bool { return d.connected() }

// Dial implements calls.Dialer: originate with our own channel id, straight into the Stasis
// application when answered. No dialplan is involved.
func (d *Dialer) Dial(ctx context.Context, c calls.Dial) error {
	sctx, cancel := context.WithCancel(context.Background())
	s := &session{id: c.ID, code: c.Code, events: make(chan Event, 64), ctx: sctx, cancel: cancel}
	d.mu.Lock()
	d.sessions[c.ID] = s
	d.mu.Unlock()

	q := url.Values{
		"endpoint": {"PJSIP/" + c.Phone + "@" + d.cfg.Endpoint},
		"app":      {d.cfg.App},
		"timeout":  {strconv.Itoa(int(d.cfg.RingTimeout.Seconds()))},
	}
	if err := d.rest.Do(ctx, http.MethodPost, "/channels/"+c.ID, q); err != nil {
		d.drop(c.ID)
		return err
	}
	return nil
}

// Hangup implements calls.Dialer.
func (d *Dialer) Hangup(ctx context.Context, id, _ string) {
	if err := d.rest.Do(ctx, http.MethodDelete, "/channels/"+id, nil); err != nil && !IsNotFound(err) {
		d.log.Warn("ari: hangup failed", "verification_id", id, "err", err)
	}
}

// HandleEvent receives every ARI event (it is the Client's OnEvent).
func (d *Dialer) HandleEvent(ev Event) {
	switch ev.Type {
	case "ChannelStateChange":
		if ev.Channel == nil || d.get(ev.Channel.ID) == nil {
			return
		}
		switch ev.Channel.State {
		case "Ringing":
			d.Events.Progress(ev.Channel.ID, ev.Channel.Name, calls.StatusRinging)
		case "Up":
			d.Events.Progress(ev.Channel.ID, ev.Channel.Name, calls.StatusAnswered)
		}
	case "StasisStart": // answered and now ours
		if ev.Channel == nil {
			return
		}
		d.mu.Lock()
		s := d.sessions[ev.Channel.ID]
		start := s != nil && !s.started
		if start {
			s.started = true
		}
		d.mu.Unlock()
		if s == nil {
			return
		}
		d.Events.Progress(ev.Channel.ID, ev.Channel.Name, calls.StatusAnswered)
		if start {
			go d.run(s)
		}
	case "ChannelDtmfReceived":
		if ev.Channel != nil {
			d.push(ev.Channel.ID, ev)
		}
	case "PlaybackFinished", "PlaybackFailed":
		if ev.Playback != nil {
			d.push(strings.TrimPrefix(ev.Playback.TargetURI, "channel:"), ev)
		}
	case "ChannelDestroyed":
		if ev.Channel == nil {
			return
		}
		d.drop(ev.Channel.ID)
		d.Events.HungUp(ev.Channel.ID, ev.Channel.Name, strconv.Itoa(ev.Cause))
	}
}

func (d *Dialer) get(id string) *session {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.sessions[id]
}

func (d *Dialer) push(id string, ev Event) {
	if s := d.get(id); s != nil {
		select {
		case s.events <- ev:
		default: // a stuck call flow must not block the event reader
		}
	}
}

// drop forgets a call: its code is cleared and its call flow stops.
func (d *Dialer) drop(id string) {
	d.mu.Lock()
	s := d.sessions[id]
	delete(d.sessions, id)
	if s != nil {
		s.code = ""
	}
	d.mu.Unlock()
	if s != nil {
		s.cancel()
	}
}

// run is the call flow of one answered call. It ends by hanging up; the ChannelDestroyed
// event that follows reports the call as completed.
func (d *Dialer) run(s *session) {
	d.mu.Lock()
	code := s.code
	s.code = ""
	d.mu.Unlock()
	defer func() {
		if s.ctx.Err() == nil { // still up: we end it
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			d.Hangup(ctx, s.id, "")
			cancel()
		}
	}()
	if len(code) != 4 {
		return // never play anything but a valid code
	}

	if !sleep(s.ctx, d.cfg.AnswerDelay) {
		return
	}
	if d.cfg.PressAnyKey {
		key, err := d.prompt(s, d.sound("press-any-key"), d.cfg.KeyTimeout)
		if err != nil {
			return
		}
		if key == "" {
			d.log.Info("ari: no key pressed, hanging up (voicemail?)", "verification_id", s.id)
			return
		}
	}

	sayCode := []string{d.sound("intro")}
	for _, digit := range code {
		sayCode = append(sayCode, d.sound("digit-"+string(digit)))
	}
	for repeats := 0; ; repeats++ {
		if _, err := d.play(s, false, sayCode...); err != nil {
			return
		}
		again, err := d.menu(s)
		if err != nil {
			return
		}
		if !again || repeats >= d.cfg.MaxRepeats {
			break
		}
	}
	_, _ = d.play(s, false, d.sound("goodbye"))
}

// menu plays "press 1 to repeat, 2 to end" and reports whether to say the code again.
func (d *Dialer) menu(s *session) (bool, error) {
	for bad := 1; ; bad++ {
		key, err := d.prompt(s, d.sound("repeat-menu"), d.cfg.MenuTimeout)
		if err != nil {
			return false, err
		}
		switch key {
		case "1":
			return true, nil
		case "2", "":
			return false, nil
		}
		if bad >= d.cfg.MaxBadKeys {
			return false, nil
		}
		if _, err := d.play(s, false, d.sound("invalid")); err != nil {
			return false, err
		}
	}
}

// prompt plays a sound a key can interrupt, then waits up to timeout for a key. "" means
// no key was pressed.
func (d *Dialer) prompt(s *session, sound string, timeout time.Duration) (string, error) {
	key, err := d.play(s, true, sound)
	if err != nil || key != "" {
		return key, err
	}
	return d.waitKey(s, timeout)
}

// play plays the sounds one after another and waits until they finish. With interruptible,
// a key stops the sound and is returned; otherwise keys pressed meanwhile are ignored.
func (d *Dialer) play(s *session, interruptible bool, media ...string) (string, error) {
	id := newID()
	q := url.Values{"media": {strings.Join(media, ",")}}
	if err := d.rest.Do(s.ctx, http.MethodPost, "/channels/"+s.id+"/play/"+id, q); err != nil {
		if s.ctx.Err() != nil || IsNotFound(err) {
			return "", errHungUp
		}
		d.log.Warn("ari: play failed", "verification_id", s.id, "err", err)
		return "", err
	}
	for {
		select {
		case <-s.ctx.Done():
			return "", errHungUp
		case ev := <-s.events:
			switch ev.Type {
			case "PlaybackFinished", "PlaybackFailed":
				if ev.Playback.ID != id {
					continue // a stopped earlier sound
				}
				if ev.Type == "PlaybackFailed" || ev.Playback.State == "failed" {
					// Usually a missing sound file. The names spell out the code: don't log them.
					d.log.Warn("ari: a sound failed to play (missing file under sounds/en/"+d.cfg.Sounds+"?)", "verification_id", s.id)
				}
				return "", nil
			case "ChannelDtmfReceived":
				if interruptible && ev.Digit != "" {
					ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
					_ = d.rest.Do(ctx, http.MethodDelete, "/playbacks/"+id, nil) // may have just ended
					cancel()
					return ev.Digit, nil
				}
			}
		}
	}
}

// waitKey waits up to timeout for a key press.
func (d *Dialer) waitKey(s *session, timeout time.Duration) (string, error) {
	t := time.NewTimer(timeout)
	defer t.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return "", errHungUp
		case <-t.C:
			return "", nil
		case ev := <-s.events:
			if ev.Type == "ChannelDtmfReceived" && ev.Digit != "" {
				return ev.Digit, nil
			}
		}
	}
}

func (d *Dialer) sound(name string) string { return "sound:" + d.cfg.Sounds + "/" + name }

func sleep(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func newID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
