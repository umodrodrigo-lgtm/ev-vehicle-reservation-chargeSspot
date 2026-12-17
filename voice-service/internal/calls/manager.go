// Package calls turns ChargeSpot's call requests into Asterisk calls and Asterisk's events
// back into call statuses for ChargeSpot.
//
// A request waits in a queue until one of MaxConcurrent workers takes it (the Telnyx
// connection allows 2 calls at once). The worker sends an AMI Originate with
// ChannelId = verification id, so every event Asterisk sends about that call carries the
// verification id as its Uniqueid. The worker holds its slot until the call ends.
package calls

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/chargespot/voice-service/internal/ami"
)

var (
	// ErrDuplicate means this verification id was already requested; it is never called twice.
	ErrDuplicate = errors.New("this verification was already requested")
	// ErrQueueFull means too many calls are waiting.
	ErrQueueFull = errors.New("too many calls waiting")
	// ErrUnavailable means Asterisk is not connected, so the call could not be placed now.
	ErrUnavailable = errors.New("asterisk is not connected")
	// ErrInvalid means the request failed validation.
	ErrInvalid = errors.New("invalid call request")
)

var (
	uuidFormat  = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	phoneFormat = regexp.MustCompile(`^\+947[0-9]{8}$`) // Sri Lankan mobiles only
	codeFormat  = regexp.MustCompile(`^[0-9]{4}$`)
)

// Request is one call to place.
type Request struct {
	VerificationID string `json:"verification_id"`
	Phone          string `json:"phone"`
	Code           string `json:"code"`
}

// Validate checks the request. The values end up in AMI headers and the dialplan, so only
// these strict formats are allowed.
func (r Request) Validate() error {
	if !uuidFormat.MatchString(r.VerificationID) || !phoneFormat.MatchString(r.Phone) || !codeFormat.MatchString(r.Code) {
		return ErrInvalid
	}
	return nil
}

// Report is one status update for ChargeSpot.
type Report struct {
	VerificationID string `json:"verification_id"`
	Status         string `json:"status"`
	CallID         string `json:"call_id,omitempty"`
	HangupCause    string `json:"hangup_cause,omitempty"`
}

// AMI is the part of the AMI client the manager needs.
type AMI interface {
	Connected() bool
	Action(ctx context.Context, action string, headers []ami.Header) (ami.Message, error)
}

// Reporter delivers a report to ChargeSpot, retrying as it sees fit.
type Reporter interface {
	Report(ctx context.Context, r Report)
}

// Config tunes the manager.
type Config struct {
	Endpoint      string        // PJSIP endpoint of the trunk ("telnyx")
	Context       string        // dialplan context that plays the code ("chargespot-otp")
	MaxConcurrent int           // calls at once (the trunk's channel limit)
	QueueSize     int           // requests allowed to wait
	RingTimeout   time.Duration // how long the phone rings before giving up
	QueueTimeout  time.Duration // a request waiting longer than this is dropped (the code expires anyway)
	MaxCallTime   time.Duration // safety net: a call with no Hangup event after this is closed
	RememberFor   time.Duration // how long a verification id is remembered to refuse duplicates
}

// Manager queues, places and tracks calls.
type Manager struct {
	cfg Config
	ami AMI
	rep Reporter
	log *slog.Logger

	queue  chan *call
	active atomic.Int32

	mu    sync.Mutex
	calls map[string]*call // by verification id: active, queued and recently finished
}

type call struct {
	id, phone string
	code      string // cleared as soon as Originate is sent
	created   time.Time

	mu       sync.Mutex
	channel  string
	ringing  bool
	answered bool
	final    bool
	reports  chan Report
	done     chan struct{}
}

// NewManager returns a manager; call Run to start its workers.
func NewManager(cfg Config, a AMI, rep Reporter, log *slog.Logger) *Manager {
	if log == nil {
		log = slog.Default()
	}
	return &Manager{
		cfg: cfg, ami: a, rep: rep, log: log,
		queue: make(chan *call, cfg.QueueSize),
		calls: map[string]*call{},
	}
}

// Submit validates and queues a call. It returns as soon as the call is queued.
func (m *Manager) Submit(req Request) error {
	if err := req.Validate(); err != nil {
		return err
	}
	if !m.ami.Connected() {
		return ErrUnavailable
	}
	c := &call{
		id: req.VerificationID, phone: req.Phone, code: req.Code, created: time.Now(),
		reports: make(chan Report, 8), done: make(chan struct{}),
	}
	m.mu.Lock()
	if _, seen := m.calls[c.id]; seen {
		m.mu.Unlock()
		return ErrDuplicate
	}
	select {
	case m.queue <- c:
	default:
		m.mu.Unlock()
		return ErrQueueFull
	}
	m.calls[c.id] = c
	m.mu.Unlock()

	go m.deliver(c)
	m.log.Info("call queued", "verification_id", c.id, "phone", MaskPhone(c.phone))
	return nil
}

// Stats is a snapshot for the health endpoint.
type Stats struct {
	Active int `json:"active"`
	Queued int `json:"queued"`
}

// Stats returns how many calls are in progress and waiting.
func (m *Manager) Stats() Stats {
	return Stats{Active: int(m.active.Load()), Queued: len(m.queue)}
}

// Run starts the workers and the cleanup loop, and blocks until ctx is cancelled.
func (m *Manager) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for range max(m.cfg.MaxConcurrent, 1) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m.worker(ctx)
		}()
	}
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			wg.Wait()
			return
		case <-t.C:
			m.forgetOld()
		}
	}
}

func (m *Manager) worker(ctx context.Context) {
	for {
		var c *call
		select {
		case <-ctx.Done():
			return
		case c = <-m.queue:
		}
		if time.Since(c.created) > m.cfg.QueueTimeout {
			c.code = ""
			m.finish(c, StatusFailed, "QUEUE_TIMEOUT")
			continue
		}
		m.active.Add(1)
		m.place(ctx, c)
		select {
		case <-c.done:
		case <-ctx.Done():
		case <-time.After(m.cfg.MaxCallTime):
			m.log.Warn("call: no hangup event in time, closing it", "verification_id", c.id)
			if ch := c.channelName(); ch != "" {
				hctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				_, _ = m.ami.Action(hctx, "Hangup", []ami.Header{ami.H("Channel", ch)})
				cancel()
			}
			status := StatusFailed
			if c.wasAnswered() {
				status = StatusCompleted
			}
			m.finish(c, status, "MAX_CALL_TIME")
		}
		m.active.Add(-1)
	}
}

// place sends the Originate. The code goes to Asterisk as the OTP channel variable and is
// then dropped from memory; it is never logged.
func (m *Manager) place(ctx context.Context, c *call) {
	headers := []ami.Header{
		ami.H("ActionID", c.id), // OriginateResponse carries it back
		ami.H("Channel", "PJSIP/"+c.phone+"@"+m.cfg.Endpoint),
		ami.H("Context", m.cfg.Context),
		ami.H("Exten", "s"),
		ami.H("Priority", "1"),
		ami.H("Timeout", strconv.FormatInt(m.cfg.RingTimeout.Milliseconds(), 10)),
		ami.H("Async", "true"),
		ami.H("ChannelId", c.id), // the channel's Uniqueid: every event names the verification
		ami.H("Variable", "OTP="+c.code),
		ami.H("Variable", "VERIFICATION_ID="+c.id),
	}
	c.code = ""
	resp, err := m.ami.Action(ctx, "Originate", headers)
	if err != nil {
		m.log.Error("call: originate failed", "verification_id", c.id, "err", err)
		m.finish(c, StatusFailed, "ORIGINATE_ERROR")
		return
	}
	if resp.Get("Response") != "Success" {
		m.log.Error("call: originate refused", "verification_id", c.id, "message", resp.Get("Message"))
		m.finish(c, StatusFailed, "ORIGINATE_ERROR")
		return
	}
	m.log.Info("call: dialling", "verification_id", c.id)
}

// HandleEvent receives every AMI event (it is the AMI client's OnEvent).
func (m *Manager) HandleEvent(ev ami.Message) {
	switch ev.Get("Event") {
	case "Newstate":
		c := m.lookup(ev.Get("Uniqueid"))
		if c == nil {
			return
		}
		c.setChannel(ev.Get("Channel"))
		switch ev.Get("ChannelStateDesc") {
		case "Ringing":
			m.progress(c, StatusRinging)
		case "Up":
			m.progress(c, StatusAnswered)
		}
	case "Hangup":
		c := m.lookup(ev.Get("Uniqueid"))
		if c == nil {
			return
		}
		c.setChannel(ev.Get("Channel"))
		cause := ev.Get("Cause")
		m.finish(c, HangupStatus(c.wasAnswered(), cause), CauseName(cause))
	case "OriginateResponse":
		if ev.Get("Response") != "Failure" {
			return
		}
		c := m.lookup(ev.Get("ActionID"))
		if c == nil {
			return
		}
		status, cause := OriginateFailure(ev.Get("Reason"))
		// When a channel was created, its Hangup event follows with the exact cause: give it a
		// moment to arrive first. finish keeps whichever comes first.
		time.AfterFunc(time.Second, func() { m.finish(c, status, cause) })
	}
}

func (m *Manager) lookup(id string) *call {
	if id == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.calls[id]
}

// progress reports ringing or answered, each once and in order.
func (m *Manager) progress(c *call, status string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.final {
		return
	}
	switch status {
	case StatusRinging:
		if c.ringing || c.answered {
			return
		}
		c.ringing = true
	case StatusAnswered:
		if c.answered {
			return
		}
		c.answered = true
	}
	m.log.Info("call: "+status, "verification_id", c.id)
	c.reports <- Report{VerificationID: c.id, Status: status, CallID: c.channel}
}

// finish reports the final status once; later calls are ignored.
func (m *Manager) finish(c *call, status, cause string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.final {
		return
	}
	c.final = true
	m.log.Info("call: ended", "verification_id", c.id, "status", status, "cause", cause)
	c.reports <- Report{VerificationID: c.id, Status: status, CallID: c.channel, HangupCause: cause}
	close(c.reports)
	close(c.done)
}

// deliver sends a call's reports to ChargeSpot one by one, so they arrive in order.
func (m *Manager) deliver(c *call) {
	for r := range c.reports {
		m.rep.Report(context.Background(), r)
	}
}

// forgetOld drops finished calls after RememberFor.
func (m *Manager) forgetOld() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, c := range m.calls {
		if time.Since(c.created) > m.cfg.RememberFor && c.isFinal() {
			delete(m.calls, id)
		}
	}
}

func (c *call) setChannel(ch string) {
	if ch == "" {
		return
	}
	c.mu.Lock()
	c.channel = ch
	c.mu.Unlock()
}

func (c *call) channelName() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.channel
}

func (c *call) wasAnswered() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.answered
}

func (c *call) isFinal() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.final
}

// MaskPhone hides the middle of a number in logs: +94712777453 -> +9471*****53.
func MaskPhone(p string) string {
	if len(p) < 8 {
		return "***"
	}
	return p[:5] + "*****" + p[len(p)-2:]
}
