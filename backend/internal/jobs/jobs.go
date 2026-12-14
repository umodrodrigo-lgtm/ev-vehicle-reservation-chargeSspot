// Package jobs runs periodic background work inside the API process: the charging simulation
// (every few seconds) and the booking sweeps (every 30 s): expired holds, reminders, check-in
// window warnings and no-shows. Every job is safe to run from several processes at once.
package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/reservation"
)

type Runner struct {
	bookings     *reservation.Service
	store        *db.Store
	sweepEvery   time.Duration
	sessionEvery time.Duration
	lastCleanup  time.Time
}

func New(bookings *reservation.Service, store *db.Store) *Runner {
	return &Runner{bookings: bookings, store: store, sweepEvery: 30 * time.Second, sessionEvery: 5 * time.Second}
}

// Run ticks until ctx is cancelled.
func (r *Runner) Run(ctx context.Context) {
	sweep := time.NewTicker(r.sweepEvery)
	defer sweep.Stop()
	sessions := time.NewTicker(r.sessionEvery)
	defer sessions.Stop()
	r.sweep(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-sessions.C:
			r.sessions(ctx)
		case <-sweep.C:
			r.sweep(ctx)
		}
	}
}

func (r *Runner) sessions(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if n, err := r.bookings.TickSessions(ctx); err != nil {
		slog.Warn("job: charging sessions failed", "err", err)
	} else if n > 0 {
		slog.Info("job: charging sessions ended", "count", n)
	}
}

func (r *Runner) sweep(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	run := func(name string, f func(context.Context) (int, error)) {
		if n, err := f(ctx); err != nil {
			slog.Warn("job failed", "job", name, "err", err)
		} else if n > 0 {
			slog.Info("job done", "job", name, "count", n)
		}
	}
	run("release expired holds", func(ctx context.Context) (int, error) {
		n, err := r.bookings.ReleaseExpiredHolds(ctx)
		return int(n), err
	})
	run("booking reminders", r.bookings.SendDueReminders)
	run("check-in warnings", r.bookings.SendCheckInWarnings)
	run("no-shows", r.bookings.MarkNoShows)
	if time.Since(r.lastCleanup) > time.Hour {
		r.lastCleanup = time.Now()
		run("expired refresh tokens", func(ctx context.Context) (int, error) {
			n, err := r.store.DeleteExpiredRefreshTokens(ctx)
			return int(n), err
		})
	}
}
