package calls

import "strconv"

// Call statuses, as ChargeSpot's POST /internal/voice/events accepts them.
const (
	StatusRinging   = "ringing"
	StatusAnswered  = "answered"
	StatusCompleted = "completed"
	StatusNoAnswer  = "no_answer"
	StatusBusy      = "busy"
	StatusFailed    = "failed"
)

// Q.850 hangup causes Asterisk reports in the Hangup event's Cause field.
var causeNames = map[int]string{
	0:   "UNKNOWN",
	1:   "UNALLOCATED_NUMBER",
	3:   "NO_ROUTE_DESTINATION",
	16:  "NORMAL_CLEARING",
	17:  "USER_BUSY",
	18:  "NO_USER_RESPONSE",
	19:  "NO_ANSWER",
	20:  "SUBSCRIBER_ABSENT",
	21:  "CALL_REJECTED",
	22:  "NUMBER_CHANGED",
	27:  "DESTINATION_OUT_OF_ORDER",
	28:  "INVALID_NUMBER_FORMAT",
	31:  "NORMAL_UNSPECIFIED",
	34:  "NORMAL_CIRCUIT_CONGESTION",
	38:  "NETWORK_OUT_OF_ORDER",
	41:  "NORMAL_TEMPORARY_FAILURE",
	42:  "SWITCH_CONGESTION",
	102: "RECOVERY_ON_TIMER_EXPIRE",
	127: "INTERWORKING",
}

// CauseName turns a numeric Q.850 cause ("17") into its name ("USER_BUSY").
func CauseName(cause string) string {
	n, err := strconv.Atoi(cause)
	if err != nil {
		return "UNKNOWN"
	}
	if name, ok := causeNames[n]; ok {
		return name
	}
	return "CAUSE_" + strconv.Itoa(n)
}

// HangupStatus decides the final status from a Hangup event.
//
// Once the call was answered the code was played, so any hangup counts as completed. Before
// that, the cause says why it never connected. Normal clearing before an answer means the
// ring timeout ran out (Asterisk cancels the call), which is a missed call too.
func HangupStatus(answered bool, cause string) string {
	if answered {
		return StatusCompleted
	}
	n, _ := strconv.Atoi(cause)
	switch n {
	case 17:
		return StatusBusy
	case 16, 18, 19, 20, 21, 31:
		return StatusNoAnswer
	default:
		return StatusFailed
	}
}

// OriginateFailure maps the Reason of a failed OriginateResponse (Asterisk's control frame
// that ended the attempt) to a final status and a cause name.
func OriginateFailure(reason string) (status, cause string) {
	switch reason {
	case "1": // hung up before answering (declined)
		return StatusNoAnswer, "CALL_REJECTED"
	case "3": // still ringing when the timeout ran out
		return StatusNoAnswer, "NO_ANSWER"
	case "5":
		return StatusBusy, "USER_BUSY"
	case "8":
		return StatusFailed, "CONGESTION"
	default: // 0: the channel could not be created or dialled at all
		return StatusFailed, "ORIGINATE_FAILED"
	}
}
