package reservation

import (
	"math"
	"regexp"
	"testing"
	"time"

	"github.com/chargespot/backend/internal/testutil"
)

var colombo, _ = time.LoadLocation("Asia/Colombo")

func at(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, colombo)
	if err != nil {
		panic(err)
	}
	return t
}

func TestEstimateCharge(t *testing.T) {
	// 60 kWh usable, 20% → 80% = 36 kWh on 11 kW AC at 90% efficiency ≈ 218 min.
	e := EstimateCharge(60, 11, "AC", 20, 80)
	if e.EnergyKWh != 36 || math.Abs(e.Minutes-218.2) > 0.1 {
		t.Fatalf("AC: %+v", e)
	}
	// DC 50 kW, 20% → 80%: no taper. 36 / (50 × 0.92) h ≈ 47 min.
	fast := EstimateCharge(60, 50, "DC", 20, 80)
	// 20% → 100%: the last 20% (12 kWh) runs at half speed: 12 / (50 × 0.92 × 0.5) h ≈ 31.3 min more.
	full := EstimateCharge(60, 50, "DC", 20, 100)
	if math.Abs(fast.Minutes-46.96) > 0.1 || math.Abs(full.Minutes-fast.Minutes-31.30) > 0.1 {
		t.Fatalf("DC: fast=%+v full=%+v", fast, full)
	}
	if e := EstimateCharge(60, 11, "AC", 80, 80); e.Minutes != 0 || e.EnergyKWh != 0 {
		t.Fatalf("no charge needed: %+v", e)
	}
}

func TestDurationBoundsAndSuggest(t *testing.T) {
	if lo, hi := DurationBounds(15, 15, 240); lo != 15 || hi != 240 {
		t.Fatalf("15/15/240 → %d..%d", lo, hi)
	}
	if lo, hi := DurationBounds(20, 15, 250); lo != 20 || hi != 240 {
		t.Fatalf("20/15/250 → %d..%d", lo, hi)
	}
	cases := []struct {
		minutes  float64
		want     int32
		reaching bool
	}{{3, 15, true}, {47, 60, true}, {60, 60, true}, {61, 75, true}, {500, 240, false}}
	for _, c := range cases {
		if got, ok := SuggestDuration(c.minutes, 15, 15, 240); got != c.want || ok != c.reaching {
			t.Errorf("SuggestDuration(%v) = %d,%v want %d,%v", c.minutes, got, ok, c.want, c.reaching)
		}
	}
}

func TestSlotHelpers(t *testing.T) {
	slot := 15 * time.Minute
	if got := slotCeil(at("2026-12-14 10:07"), slot, colombo); !got.Equal(at("2026-12-14 10:15")) {
		t.Fatalf("slotCeil 10:07 → %v", got)
	}
	if got := slotCeil(at("2026-12-14 10:15"), slot, colombo); !got.Equal(at("2026-12-14 10:15")) {
		t.Fatalf("slotCeil on boundary moved: %v", got)
	}
	// Slots are counted in Sri Lanka time (UTC+5:30), not UTC.
	if !onSlot(at("2026-12-14 10:30"), slot, colombo) || onSlot(at("2026-12-14 10:20"), slot, colombo) {
		t.Fatal("onSlot")
	}
}

func TestOpenIntervals(t *testing.T) {
	day, err := OpenIntervals([]byte(testutil.HoursDay), at("2026-12-14 00:00"), at("2026-12-15 00:00"), colombo)
	if err != nil {
		t.Fatal(err)
	}
	if len(day) != 1 || !day[0].Start.Equal(at("2026-12-14 06:00")) || !day[0].End.Equal(at("2026-12-14 22:00")) {
		t.Fatalf("day station: %+v", day)
	}
	if !Covers(day, at("2026-12-14 21:00"), at("2026-12-14 22:00")) || Covers(day, at("2026-12-14 21:30"), at("2026-12-14 22:30")) {
		t.Fatal("day station: a booking must end by closing time")
	}

	// 24-hour days merge across midnight, so an overnight booking fits.
	allDay, err := OpenIntervals([]byte(testutil.Hours24), at("2026-12-14 20:00"), at("2026-12-15 04:00"), colombo)
	if err != nil {
		t.Fatal(err)
	}
	if !Covers(allDay, at("2026-12-14 23:00"), at("2026-12-15 01:00")) {
		t.Fatalf("24h station should cover midnight: %+v", allDay)
	}

	// Closed on Sunday (2026-12-13 is a Sunday).
	closedSun := `{"mon":[{"open":"09:00","close":"17:00"}],"sun":[]}`
	sun, err := OpenIntervals([]byte(closedSun), at("2026-12-13 00:00"), at("2026-12-14 00:00"), colombo)
	if err != nil || len(sun) != 0 {
		t.Fatalf("closed Sunday: %+v %v", sun, err)
	}
}

func TestCodesAndPins(t *testing.T) {
	code := regexp.MustCompile(`^CS-[A-HJ-KM-NP-Z2-9]{6}$`)
	seen := map[string]bool{}
	for range 200 {
		c := newCode()
		if !code.MatchString(c) {
			t.Fatalf("bad code %q", c)
		}
		seen[c] = true
		if p := newPIN(); len(p) != 6 || !regexp.MustCompile(`^\d{6}$`).MatchString(p) {
			t.Fatalf("bad pin %q", p)
		}
	}
	if len(seen) < 199 {
		t.Fatalf("codes repeat too often: %d unique of 200", len(seen))
	}
}
