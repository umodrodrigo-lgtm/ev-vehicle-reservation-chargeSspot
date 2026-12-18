// Command voice is ChargeSpot's voice service. It runs on the Asterisk server, takes call
// requests from ChargeSpot over HTTP, places them through Asterisk (AMI or ARI, see
// CALL_CONTROL), and reports call progress back to ChargeSpot.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/chargespot/voice-service/internal/ami"
	"github.com/chargespot/voice-service/internal/ari"
	"github.com/chargespot/voice-service/internal/calls"
	"github.com/chargespot/voice-service/internal/config"
	"github.com/chargespot/voice-service/internal/httpapi"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(log)

	cfg, err := config.Load()
	if err != nil {
		log.Error("config", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	reporter := &calls.HTTPReporter{
		URL: cfg.EventsURL, Secret: cfg.EventsSecret, Log: log,
		Client: &http.Client{Timeout: 10 * time.Second},
	}
	// The dialer places and runs the calls; run keeps its connection to Asterisk up.
	var (
		dialer    calls.Dialer
		setEvents func(calls.Events)
		run       func(context.Context)
	)
	switch cfg.CallControl {
	case "ari":
		var d *ari.Dialer
		client, err := ari.New(ari.Config{
			URL: cfg.ARIURL, Username: cfg.ARIUsername, Password: cfg.ARIPassword, App: cfg.ARIApp, Log: log,
			OnEvent: func(ev ari.Event) { d.HandleEvent(ev) },
		})
		if err != nil {
			log.Error("config", "err", err)
			os.Exit(1)
		}
		d = ari.NewDialer(ari.DialerConfig{
			App: cfg.ARIApp, Endpoint: cfg.Endpoint, RingTimeout: cfg.RingTimeout, Sounds: cfg.Sounds,
			PressAnyKey: cfg.PressAnyKey, AnswerDelay: time.Second, KeyTimeout: 10 * time.Second,
			MenuTimeout: 8 * time.Second, MaxRepeats: 3, MaxBadKeys: 3,
		}, client, client.Connected, log)
		dialer, setEvents, run = d, func(e calls.Events) { d.Events = e }, client.Run
	default:
		d := &calls.AMIDialer{Endpoint: cfg.Endpoint, Context: cfg.DialContext, RingTimeout: cfg.RingTimeout}
		client := ami.New(ami.Config{
			Addr: cfg.AMIAddr, Username: cfg.AMIUsername, Secret: cfg.AMISecret,
			Events: "call", Log: log, OnEvent: d.HandleEvent,
		})
		d.AMI = client
		dialer, setEvents, run = d, func(e calls.Events) { d.Events = e }, client.Run
	}
	mgr := calls.NewManager(calls.Config{
		MaxConcurrent: cfg.MaxConcurrent, QueueSize: cfg.QueueSize,
		QueueTimeout: cfg.QueueTimeout, MaxCallTime: cfg.MaxCallTime, RememberFor: time.Hour,
	}, dialer, reporter, log)
	setEvents(mgr)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); run(ctx) }()
	go func() { defer wg.Done(); mgr.Run(ctx) }()

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           httpapi.New(mgr, dialer.Connected, cfg.ServiceSecret, log),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()

	tls := cfg.TLSCertFile != ""
	if cfg.CallControl == "ari" {
		log.Info("voice service listening", "addr", cfg.ListenAddr, "tls", tls, "call_control", "ari", "ari", cfg.ARIURL, "app", cfg.ARIApp, "endpoint", cfg.Endpoint, "press_any_key", cfg.PressAnyKey)
	} else {
		log.Info("voice service listening", "addr", cfg.ListenAddr, "tls", tls, "call_control", "ami", "ami", cfg.AMIAddr, "endpoint", cfg.Endpoint, "context", cfg.DialContext)
	}
	if tls {
		err = srv.ListenAndServeTLS(cfg.TLSCertFile, cfg.TLSKeyFile)
	} else {
		err = srv.ListenAndServe()
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("http server", "err", err)
		stop()
		wg.Wait()
		os.Exit(1)
	}
	wg.Wait()
	log.Info("voice service stopped")
}
