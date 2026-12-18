package calls

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/chargespot/voice-service/internal/ami"
)

// AMI is the part of the AMI client the AMI dialer needs.
type AMI interface {
	Connected() bool
	Action(ctx context.Context, action string, headers []ami.Header) (ami.Message, error)
}

// AMIDialer places calls with AMI Originate into a dialplan context that plays the code
// (CALL_CONTROL=ami). The dialplan runs the IVR; this only watches the call's events.
type AMIDialer struct {
	AMI         AMI
	Endpoint    string        // PJSIP endpoint of the trunk ("telnyx")
	Context     string        // dialplan context that plays the code ("chargespot-otp")
	RingTimeout time.Duration // how long the phone rings before giving up
	Events      Events        // set to the Manager before the first call
}

// Connected implements Dialer.
func (d *AMIDialer) Connected() bool { return d.AMI.Connected() }

// Dial implements Dialer. The code goes to Asterisk as the OTP channel variable.
func (d *AMIDialer) Dial(ctx context.Context, c Dial) error {
	headers := []ami.Header{
		ami.H("ActionID", c.ID), // OriginateResponse carries it back
		ami.H("Channel", "PJSIP/"+c.Phone+"@"+d.Endpoint),
		ami.H("Context", d.Context),
		ami.H("Exten", "s"),
		ami.H("Priority", "1"),
		ami.H("Timeout", strconv.FormatInt(d.RingTimeout.Milliseconds(), 10)),
		ami.H("Async", "true"),
		ami.H("ChannelId", c.ID), // the channel's Uniqueid: every event names the verification
		ami.H("Variable", "OTP="+c.Code),
		ami.H("Variable", "VERIFICATION_ID="+c.ID),
	}
	resp, err := d.AMI.Action(ctx, "Originate", headers)
	if err != nil {
		return err
	}
	if resp.Get("Response") != "Success" {
		return fmt.Errorf("originate refused: %s", resp.Get("Message"))
	}
	return nil
}

// Hangup implements Dialer.
func (d *AMIDialer) Hangup(ctx context.Context, _, channel string) {
	if channel != "" {
		_, _ = d.AMI.Action(ctx, "Hangup", []ami.Header{ami.H("Channel", channel)})
	}
}

// HandleEvent receives every AMI event (it is the AMI client's OnEvent).
func (d *AMIDialer) HandleEvent(ev ami.Message) {
	switch ev.Get("Event") {
	case "Newstate":
		switch ev.Get("ChannelStateDesc") {
		case "Ringing":
			d.Events.Progress(ev.Get("Uniqueid"), ev.Get("Channel"), StatusRinging)
		case "Up":
			d.Events.Progress(ev.Get("Uniqueid"), ev.Get("Channel"), StatusAnswered)
		}
	case "Hangup":
		d.Events.HungUp(ev.Get("Uniqueid"), ev.Get("Channel"), ev.Get("Cause"))
	case "OriginateResponse":
		if ev.Get("Response") != "Failure" {
			return
		}
		id := ev.Get("ActionID")
		status, cause := OriginateFailure(ev.Get("Reason"))
		// When a channel was created, its Hangup event follows with the exact cause: give it a
		// moment to arrive first. The manager keeps whichever comes first.
		time.AfterFunc(time.Second, func() { d.Events.Failed(id, status, cause) })
	}
}
