// Command api starts the ChargeSpot REST API.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "time/tzdata" // embed tz database so Asia/Colombo works on Windows

	"github.com/chargespot/backend/internal/config"
	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/notification"
	"github.com/chargespot/backend/internal/server"
)

func main() {
	if err := run(); err != nil {
		slog.Error("api exited", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel})))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return err
	}
	poolCfg.ConnConfig.RuntimeParams["timezone"] = "UTC" // all timestamps are stored and compared in UTC
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return err
	}
	defer pool.Close()
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		return errors.Join(errors.New("database unreachable — is `make db-up` running?"), err)
	}

	mailer := notification.AsyncMailer{Next: notification.SMTPMailer{
		Addr: net.JoinHostPort(cfg.SMTPHost, cfg.SMTPPort), From: cfg.SMTPFrom,
		Username: cfg.SMTPUser, Password: cfg.SMTPPass,
	}}

	app, err := server.New(server.Deps{Config: cfg, Store: db.NewStore(pool), Mailer: mailer})
	if err != nil {
		return err
	}
	// Background jobs (hold expiry, booking reminders). Deferred after pool.Close, so on exit
	// they stop and finish before the pool closes.
	jobsCtx, stopJobs := context.WithCancel(ctx)
	jobsDone := make(chan struct{})
	go func() {
		app.Jobs.Run(jobsCtx)
		close(jobsDone)
	}()
	defer func() {
		stopJobs()
		<-jobsDone
	}()

	srv := &http.Server{
		Addr:              net.JoinHostPort(cfg.Host, cfg.Port),
		Handler:           app.Router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("api listening", "addr", srv.Addr, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	slog.Info("shutting down")
	return srv.Shutdown(shutdownCtx)
}
