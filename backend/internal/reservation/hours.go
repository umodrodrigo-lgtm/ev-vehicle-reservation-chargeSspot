package reservation

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

// Interval is a half-open time range [Start, End).
type Interval struct {
	Start, End time.Time
}

type dayRange struct {
	Open  string `json:"open"`
	Close string `json:"close"`
}

// Indexed by time.Weekday (Sunday = 0).
var dayKeys = [...]string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}

func parseHM(s string) (h, m int, err error) {
	if _, err = fmt.Sscanf(s, "%d:%d", &h, &m); err != nil || h < 0 || h > 24 || m < 0 || m > 59 || (h == 24 && m != 0) {
		return 0, 0, fmt.Errorf("bad time %q", s)
	}
	return h, m, nil
}

// OpenIntervals turns a station's opening_hours (local times in loc) into absolute open periods
// overlapping [from, to). Back-to-back periods (e.g. "…–24:00" then "00:00–…") are merged, so a
// booking may run past midnight at a 24-hour station.
func OpenIntervals(hoursJSON []byte, from, to time.Time, loc *time.Location) ([]Interval, error) {
	var hours map[string][]dayRange
	if err := json.Unmarshal(hoursJSON, &hours); err != nil {
		return nil, fmt.Errorf("opening_hours: %w", err)
	}
	lf, lt := from.In(loc), to.In(loc)
	first := time.Date(lf.Year(), lf.Month(), lf.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, -1)
	last := time.Date(lt.Year(), lt.Month(), lt.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1)

	var all []Interval
	for d := first; !d.After(last); d = d.AddDate(0, 0, 1) {
		for _, r := range hours[dayKeys[d.Weekday()]] {
			oh, om, err := parseHM(r.Open)
			if err != nil {
				return nil, err
			}
			ch, cm, err := parseHM(r.Close)
			if err != nil {
				return nil, err
			}
			// time.Date normalises 24:00 to 00:00 the next day.
			s := time.Date(d.Year(), d.Month(), d.Day(), oh, om, 0, 0, loc)
			e := time.Date(d.Year(), d.Month(), d.Day(), ch, cm, 0, 0, loc)
			if e.After(s) {
				all = append(all, Interval{s, e})
			}
		}
	}
	slices.SortFunc(all, func(a, b Interval) int { return a.Start.Compare(b.Start) })

	var merged []Interval
	for _, iv := range all {
		if n := len(merged); n > 0 && !iv.Start.After(merged[n-1].End) {
			if iv.End.After(merged[n-1].End) {
				merged[n-1].End = iv.End
			}
			continue
		}
		merged = append(merged, iv)
	}
	out := merged[:0]
	for _, iv := range merged {
		if iv.Start.Before(to) && iv.End.After(from) {
			out = append(out, iv)
		}
	}
	return out, nil
}

// Covers reports whether one open interval contains all of [start, end).
func Covers(open []Interval, start, end time.Time) bool {
	for _, iv := range open {
		if !start.Before(iv.Start) && !end.After(iv.End) {
			return true
		}
	}
	return false
}

// isOpenAt reports whether t falls inside an open interval.
func isOpenAt(open []Interval, t time.Time) bool {
	for _, iv := range open {
		if !t.Before(iv.Start) && t.Before(iv.End) {
			return true
		}
	}
	return false
}
