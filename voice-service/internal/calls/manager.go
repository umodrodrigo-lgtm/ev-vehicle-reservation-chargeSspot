// Package calls turns ChargeSpot's call requests into Asterisk calls and Asterisk's events
// back into call statuses for ChargeSpot.
//
// A request waits in a queue until one of MaxConcurrent workers takes it (the Telnyx
// connection allows 2 calls at once). The worker hands it to a Dialer, which places the call
// with channel id = verification id, so everything Asterisk says about the call names the
// verification. The worker holds its slot until the call ends.
//
// Two dialers exist: AMIDialer (AMI Originate into a dialplan that plays the code) and
// ari.Dialer (the service runs the call itself over ARI). Both report back through the
// Manager's Progress, HungUp and Failed methods.
package calls

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"sync"
	"sync/atomic"
	"time"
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

// Validate checks the request. The values end up in AMI headers, ARI URLs and sound file
// names, so only these strict formats are allowed.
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

// Dial is one call for a Dialer to place. ID is the verification id and becomes the
// channel's id in Asterisk.
type Dial struct {
	ID, Phone, Code string
}

// Dialer places calls on Asterisk and reports what happens to them through Events.
type Dialer interface {
	// Connected reports whether Asterisk can take a call right now.
	Connected() bool
	// Dial starts the call and returns once Asterisk accepted it (not when it ends). The
	// error must never contain the code.
	Dial(ctx context.Context, d Dial) error
	// Hangup ends a call that is taking too long. channel is the last channel name reported.
	Hangup(ctx context.Context, id, channel string)
}

// Events is how a Dialer tells the Manager what happened to a call. The Manager implements it.
type Events interface {
	// Progress reports StatusRinging or StatusAnswered. callID is Asterisk's channel name.
	Progress(id, callID, status string)
	// HungUp reports the end of a call with its Q.850 cause number ("16").
	HungUp(id, callID, cause string)
	// Failed ends a call that never got a channel, with a final status and a cause name.
	Failed(id, status, cause string)
}

// Reporter delivers a report to ChargeSpot, retrying as it sees fit.
type Reporter interface {
	Report(ctx context.Context, r Report)
}

// Config tunes the manager.
type Config struct {
	MaxConcurrent int           // calls at once (the trunk's channel limit)
	QueueSize     int           // requests allowed to wait
	QueueTimeout  time.Duration // a request waiting longer than this is dropped (the code expires anyway)
	MaxCallTime   time.Duration // safety net: a call with no hangup after this is closed
	RememberFor   time.Duration // how long a verification id is remembered to refuse duplicates
}

// Manager queues, places and tracks calls.
type Manager struct {
	cfg    Config
	dialer Dialer
	rep    Reporter
	log    *slog.Logger

	queue  chan *call
	active atomic.Int32

	mu    sync.Mutex
	calls map[string]*call // by verification id: active, queued and recently finished
}

type call struct {
	id, phone string
	code      string // cleared as soon as the call is handed to the dialer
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
func NewManager(cfg Config, d Dialer, rep Reporter, log *slog.Logger) *Manager {
	if log == nil {
		log = slog.Default()
	}
	return &Manager{
		cfg: cfg, dialer: d, rep: rep, log: log,
		queue: make(chan *call, cfg.QueueSize),
		calls: map[string]*call{},
	}
}

// Submit validates and queues a call. It returns as soon as the call is queued.
func (m *Manager) Submit(req Request) error {
	if err := req.Validate(); err != nil {
		return err
	}
	if !m.dialer.Connected() {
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
			m.log.Warn("call: no hangup in time, closing it", "verification_id", c.id)
			hctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			m.dialer.Hangup(hctx, c.id, c.channelName())
			cancel()
			status := StatusFailed
			if c.wasAnswered() {
				status = StatusCompleted
			}
			m.finish(c, status, "MAX_CALL_TIME")
		}
		m.active.Add(-1)
	}
}

// place hands the call to the dialer. The code is then dropped from the manager's memory; it
// is never logged.
func (m *Manager) place(ctx context.Context, c *call) {
	d := Dial{ID: c.id, Phone: c.phone, Code: c.code}
	c.code = ""
	if err := m.dialer.Dial(ctx, d); err != nil {
		m.log.Error("call: dial failed", "verification_id", c.id, "err", err)
		m.finish(c, StatusFailed, "ORIGINATE_ERROR")
		return
	}
	m.log.Info("call: dialling", "verification_id", c.id)
}

// Progress implements Events.
func (m *Manager) Progress(id, callID, status string) {
	if c := m.lookup(id); c != nil {
		c.setChannel(callID)
		m.progress(c, status)
	}
}

// HungUp implements Events.
func (m *Manager) HungUp(id, callID, cause string) {
	if c := m.lookup(id); c != nil {
		c.setChannel(callID)
		m.finish(c, HangupStatus(c.wasAnswered(), cause), CauseName(cause))
	}
}

// Failed implements Events.
func (m *Manager) Failed(id, status, cause string) {
	if c := m.lookup(id); c != nil {
		m.finish(c, status, cause)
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
	default:
		return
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
