package admin

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
)

type dayStat struct {
	Day       string  `json:"day"` // YYYY-MM-DD, local
	Total     int32   `json:"total"`
	Completed int32   `json:"completed"`
	Cancelled int32   `json:"cancelled"`
	NoShow    int32   `json:"no_show"`
	KWh       float64 `json:"kwh"`
}

type dashboard struct {
	GeneratedAt  time.Time                  `json:"generated_at"`
	Timezone     string                     `json:"timezone"`
	Counts       db.AdminDashboardCountsRow `json:"counts"`
	Chargers     map[string]int32           `json:"chargers"` // live status → count
	Today        map[string]int32           `json:"today"`    // booking status → count (bookings starting today)
	EnergyToday  db.AdminEnergyBetweenRow   `json:"energy_today"`
	Energy30d    db.AdminEnergyBetweenRow   `json:"energy_30d"`
	ByDay        []dayStat                  `json:"by_day"`  // last 14 days, every day present
	ByHour       []int32                    `json:"by_hour"` // 24 buckets, last 30 days
	TopStations  []db.AdminTopStationsRow   `json:"top_stations"`
	NoShowRate   float64                    `json:"no_show_rate_30d"` // no-shows / bookings that have started, last 30 days
	LiveSessions int                        `json:"live_sessions"`
	Connections  int                        `json:"ws_connections"`
}

func (h *Handler) dashboard(c *gin.Context) {
	ctx := c.Request.Context()
	now := time.Now()
	ln := now.In(h.loc)
	today := time.Date(ln.Year(), ln.Month(), ln.Day(), 0, 0, 0, 0, h.loc)
	tomorrow := today.AddDate(0, 0, 1)
	from14 := today.AddDate(0, 0, -13)
	from30 := today.AddDate(0, 0, -29)
	tz := h.loc.String()

	out := dashboard{GeneratedAt: now.UTC(), Timezone: tz, Chargers: map[string]int32{}, Today: map[string]int32{},
		ByHour: make([]int32, 24)}
	var err error
	fail := func(e error) bool {
		if e != nil {
			httpx.Fail(c, e)
			return true
		}
		return false
	}
	if out.Counts, err = h.store.AdminDashboardCounts(ctx); fail(err) {
		return
	}
	cs, err := h.store.AdminChargerStatusCounts(ctx)
	if fail(err) {
		return
	}
	for _, s := range []string{"available", "reserved", "charging", "maintenance", "offline"} {
		out.Chargers[s] = 0
	}
	for _, r := range cs {
		out.Chargers[r.Status] = r.Count
	}
	ts, err := h.store.AdminBookingStatusCounts(ctx, db.AdminBookingStatusCountsParams{FromTime: today.UTC(), ToTime: tomorrow.UTC()})
	if fail(err) {
		return
	}
	for _, r := range ts {
		out.Today[r.Status] = r.Count
	}
	if out.EnergyToday, err = h.store.AdminEnergyBetween(ctx, db.AdminEnergyBetweenParams{FromTime: today.UTC(), ToTime: tomorrow.UTC()}); fail(err) {
		return
	}
	if out.Energy30d, err = h.store.AdminEnergyBetween(ctx, db.AdminEnergyBetweenParams{FromTime: from30.UTC(), ToTime: tomorrow.UTC()}); fail(err) {
		return
	}
	days, err := h.store.AdminBookingsByDay(ctx, db.AdminBookingsByDayParams{Tz: tz, FromTime: from14.UTC(), ToTime: tomorrow.UTC()})
	if fail(err) {
		return
	}
	byKey := map[string]db.AdminBookingsByDayRow{}
	for _, d := range days {
		byKey[d.Day] = d
	}
	for d := from14; d.Before(tomorrow); d = d.AddDate(0, 0, 1) {
		k := d.Format("2006-01-02")
		r := byKey[k]
		out.ByDay = append(out.ByDay, dayStat{Day: k, Total: r.Total, Completed: r.Completed, Cancelled: r.Cancelled,
			NoShow: r.NoShow, KWh: r.Kwh})
	}
	hours, err := h.store.AdminBookingsByHour(ctx, db.AdminBookingsByHourParams{Tz: tz, FromTime: from30.UTC(), ToTime: tomorrow.UTC()})
	if fail(err) {
		return
	}
	for _, r := range hours {
		if r.Hour >= 0 && r.Hour < 24 {
			out.ByHour[r.Hour] = r.Count
		}
	}
	if out.TopStations, err = h.store.AdminTopStations(ctx, db.AdminTopStationsParams{FromTime: from30.UTC(), ToTime: tomorrow.UTC()}); fail(err) {
		return
	}
	st30, err := h.store.AdminBookingStatusCounts(ctx, db.AdminBookingStatusCountsParams{FromTime: from30.UTC(), ToTime: now.UTC()})
	if fail(err) {
		return
	}
	var started, noShows int32
	for _, r := range st30 {
		switch r.Status {
		case "completed", "checked_in":
			started += r.Count
		case "no_show":
			started += r.Count
			noShows += r.Count
		}
	}
	if started > 0 {
		out.NoShowRate = float64(noShows) / float64(started)
	}
	out.LiveSessions = int(out.Counts.SessionsActive)
	out.Connections = h.hub.Clients()
	c.JSON(http.StatusOK, out)
}
