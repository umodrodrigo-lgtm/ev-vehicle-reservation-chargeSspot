package reservation

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"math"
	"math/big"
	"time"
)

// Charging model used for estimates (shown to users as an estimate, never billed).
const (
	acEfficiency  = 0.90 // on-board charger losses
	dcEfficiency  = 0.92
	dcTaperSoC    = 80  // DC power drops above this state of charge…
	dcTaperFactor = 0.5 // …to roughly half
)

// Estimate is the energy a charge adds to the battery and the time it takes.
type Estimate struct {
	EnergyKWh float64
	Minutes   float64
}

// EstimateCharge returns the energy needed to go from startSoC to targetSoC (percent) on a
// battery with usableKWh, and the charging time at powerKW. DC charging slows above 80%.
func EstimateCharge(usableKWh, powerKW float64, currentType string, startSoC, targetSoC int) Estimate {
	if targetSoC <= startSoC || usableKWh <= 0 || powerKW <= 0 {
		return Estimate{}
	}
	energy := usableKWh * float64(targetSoC-startSoC) / 100
	var hours float64
	if currentType == "DC" {
		fast := usableKWh * float64(max(0, min(targetSoC, dcTaperSoC)-startSoC)) / 100
		slow := energy - fast
		hours = fast/(powerKW*dcEfficiency) + slow/(powerKW*dcEfficiency*dcTaperFactor)
	} else {
		hours = energy / (powerKW * acEfficiency)
	}
	return Estimate{EnergyKWh: math.Round(energy*10) / 10, Minutes: hours * 60}
}

// DurationBounds returns the shortest and longest bookable durations: multiples of the slot
// length within the admin's min/max booking length.
func DurationBounds(slot, minMinutes, maxMinutes int32) (lo, hi int32) {
	lo = ((minMinutes + slot - 1) / slot) * slot
	hi = (maxMinutes / slot) * slot
	if hi < lo {
		hi = lo
	}
	return lo, hi
}

// SuggestDuration rounds the estimated charging time up to whole slots, within bounds.
// reaches is false when even the longest booking is too short to reach the target.
func SuggestDuration(minutes float64, slot, lo, hi int32) (suggested int32, reaches bool) {
	need := int32(math.Ceil(minutes/float64(slot))) * slot
	switch {
	case need < lo:
		return lo, true
	case need > hi:
		return hi, false
	default:
		return need, true
	}
}

// slotCeil rounds t up to the next slot boundary, counted from local midnight.
func slotCeil(t time.Time, slot time.Duration, loc *time.Location) time.Time {
	lt := t.In(loc)
	midnight := time.Date(lt.Year(), lt.Month(), lt.Day(), 0, 0, 0, 0, loc)
	since := lt.Sub(midnight)
	n := (since + slot - 1) / slot
	return midnight.Add(n * slot)
}

// onSlot reports whether t sits exactly on a slot boundary (local time).
func onSlot(t time.Time, slot time.Duration, loc *time.Location) bool {
	lt := t.In(loc)
	midnight := time.Date(lt.Year(), lt.Month(), lt.Day(), 0, 0, 0, 0, loc)
	return lt.Sub(midnight)%slot == 0
}

// ===== Booking reference, PIN and QR token =====

const codeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789" // no 0/O, 1/I/L

func randInt(n int64) int64 {
	v, err := rand.Int(rand.Reader, big.NewInt(n))
	if err != nil {
		panic(err) // crypto/rand never fails on supported platforms
	}
	return v.Int64()
}

// newCode returns a booking reference such as CS-7K2P9Q.
func newCode() string {
	b := make([]byte, 6)
	for i := range b {
		b[i] = codeAlphabet[randInt(int64(len(codeAlphabet)))]
	}
	return "CS-" + string(b)
}

// newPIN returns a 6-digit check-in PIN.
func newPIN() string { return fmt.Sprintf("%06d", randInt(1_000_000)) }

// newQRToken returns an unguessable token for the check-in QR code (Phase 6).
func newQRToken() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
