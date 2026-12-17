// Command voice is ChargeSpot's voice service. It runs on the Asterisk server, takes call
// requests from ChargeSpot over HTTP, places them through Asterisk's AMI, and reports call
// progress back to ChargeSpot.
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
	var mgr *calls.Manager
	amiClient := ami.New(ami.Config{
		Addr: cfg.AMIAddr, Username: cfg.AMIUsername, Secret: cfg.AMISecret,
		Events: "call", Log: log,
		OnEvent: func(m ami.Message) { mgr.HandleEvent(m) },
	})
	mgr = calls.NewManager(calls.Config{
		Endpoint: cfg.Endpoint, Context: cfg.DialContext,
		MaxConcurrent: cfg.MaxConcurrent, QueueSize: cfg.QueueSize,
		RingTimeout: cfg.RingTimeout, QueueTimeout: cfg.QueueTimeout, MaxCallTime: cfg.MaxCallTime,
		RememberFor: time.Hour,
	}, amiClient, reporter, log)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); amiClient.Run(ctx) }()
	go func() { defer wg.Done(); mgr.Run(ctx) }()

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           httpapi.New(mgr, amiClient.Connected, cfg.ServiceSecret, log),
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
	log.Info("voice service listening", "addr", cfg.ListenAddr, "tls", tls, "ami", cfg.AMIAddr, "endpoint", cfg.Endpoint, "context", cfg.DialContext)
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
