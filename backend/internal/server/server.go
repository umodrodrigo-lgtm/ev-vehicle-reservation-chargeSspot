// Package server wires dependencies and HTTP routes (/api/v1).
package server

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/chargespot/backend/internal/admin"
	"github.com/chargespot/backend/internal/audit"
	"github.com/chargespot/backend/internal/auth"
	"github.com/chargespot/backend/internal/charger"
	"github.com/chargespot/backend/internal/config"
	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
	"github.com/chargespot/backend/internal/jobs"
	"github.com/chargespot/backend/internal/middleware"
	"github.com/chargespot/backend/internal/notification"
	"github.com/chargespot/backend/internal/phoneverify"
	"github.com/chargespot/backend/internal/report"
	"github.com/chargespot/backend/internal/reservation"
	"github.com/chargespot/backend/internal/review"
	"github.com/chargespot/backend/internal/site"
	"github.com/chargespot/backend/internal/station"
	"github.com/chargespot/backend/internal/user"
	"github.com/chargespot/backend/internal/vehicle"
	"github.com/chargespot/backend/internal/ws"
)

type Deps struct {
	Config *config.Config
	Store  *db.Store
	Mailer notification.Mailer
}

// App is the HTTP router plus the background jobs that share its services.
type App struct {
	Router *gin.Engine
	Jobs   *jobs.Runner
}

func New(d Deps) (*App, error) {
	cfg := d.Config
	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		return nil, err
	}
	if cfg.Env != "development" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.HandleMethodNotAllowed = true
	// Behind nginx, trust its X-Forwarded-For so rate limits and audit logs see the real client IP.
	// Without TRUSTED_PROXIES (local dev) the socket address is used.
	if len(cfg.TrustedProxies) > 0 {
		if err := r.SetTrustedProxies(cfg.TrustedProxies); err != nil {
			return nil, fmt.Errorf("TRUSTED_PROXIES: %w", err)
		}
	} else {
		_ = r.SetTrustedProxies(nil)
	}

	r.Use(middleware.RequestID(), middleware.Logger(), middleware.Recovery(),
		middleware.SecurityHeaders(), middleware.CORS(cfg.CORSOrigins), middleware.BodyLimit(1<<20))

	r.NoRoute(func(c *gin.Context) { httpx.Fail(c, httpx.New(http.StatusNotFound, "not_found", "Route not found.")) })
	r.NoMethod(func(c *gin.Context) {
		httpx.Fail(c, httpx.New(http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed."))
	})

	r.GET("/healthz", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		dbStatus := "ok"
		if err := d.Store.Pool.Ping(ctx); err != nil {
			dbStatus = "unavailable"
		}
		code := http.StatusOK
		if dbStatus != "ok" {
			code = http.StatusServiceUnavailable
		}
		c.JSON(code, gin.H{"status": dbStatus, "time": time.Now().UTC()})
	})

	auditLog := audit.New(d.Store.Queries)
	tokens := auth.NewTokenManager(cfg.JWTAccessSecret, cfg.JWTRefreshSecret, cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
	authSvc := auth.NewService(d.Store, tokens, auditLog, d.Mailer, cfg.WebBaseURL)
	userSvc := user.NewService(d.Store, auditLog)

	authLimit := middleware.NewRateLimiter(cfg.AuthRatePerMinute, cfg.AuthRateBurst).Middleware()
	refreshLimit := middleware.NewRateLimiter(60, 20).Middleware()

	api := r.Group("/api/v1")
	auth.NewHandler(authSvc, cfg.CookieSecure).Register(api, authLimit, refreshLimit)

	vehicleSvc := vehicle.NewService(d.Store)
	chargerSvc := charger.NewService(d.Store)
	stationSvc := station.NewService(d.Store, chargerSvc)
	vehicleH := vehicle.NewHandler(vehicleSvc, middleware.UserID)
	stationH := station.NewHandler(stationSvc, vehicleSvc, middleware.UserID)
	optionalAuth := middleware.OptionalAuth(tokens)

	vehicleH.RegisterPublic(api)
	contactLimit := middleware.NewRateLimiter(5, 3).Middleware()
	site.NewHandler(site.NewService(d.Store)).Register(api, contactLimit)
	stationH.RegisterPublic(api, optionalAuth)
	charger.NewHandler(chargerSvc, stationH.ResolveSpec).Register(api.Group("", optionalAuth))
	reviewH := review.NewHandler(review.NewService(d.Store), middleware.UserID)
	reviewH.RegisterPublic(api.Group("", optionalAuth))

	// signedIn: any signed-in account (profile, phone verification).
	// authed: client accounts must have a verified mobile number.
	signedIn := api.Group("", middleware.RequireAuth(tokens))
	user.NewHandler(userSvc, middleware.UserID).Register(signedIn)
	authed := signedIn.Group("", middleware.RequirePhoneVerified(d.Store))
	vehicleH.RegisterMe(authed)
	stationH.RegisterMe(authed)
	reviewH.RegisterMe(authed)

	// Live updates over WebSockets (GET /ws).
	hub := ws.NewHub(func(token string) (ws.Identity, error) {
		claims, err := tokens.ParseAccess(token)
		if err != nil {
			return ws.Identity{}, err
		}
		id, err := claims.UserID()
		if err != nil {
			return ws.Identity{}, err
		}
		who := ws.Identity{UserID: id, Admin: claims.Role == "admin" && claims.Scope == auth.ScopeAdmin, Expires: time.Now().Add(cfg.AccessTokenTTL)}
		if claims.ExpiresAt != nil {
			who.Expires = claims.ExpiresAt.Time
		}
		return who, nil
	}, cfg.CORSOrigins)
	r.GET("/ws", hub.Handle)

	// Phone verification by voice call: the voice service on the Asterisk server places the
	// call (VOICE_CALLER=http), or a fake caller simulates it (development).
	var caller phoneverify.Caller
	var fakeCaller *phoneverify.FakeCaller
	if cfg.VoiceCaller == "http" {
		caller = phoneverify.NewHTTPCaller(cfg.VoiceServiceURL, cfg.VoiceServiceSecret)
		slog.Info("phone verification calls go to the voice service", "url", cfg.VoiceServiceURL)
	} else {
		fakeCaller = &phoneverify.FakeCaller{Log: slog.Default(), ShowCode: cfg.Env == "development"}
		caller = fakeCaller
	}
	phoneSvc := phoneverify.NewService(d.Store, caller, auditLog, hub, cfg.JWTRefreshSecret)
	if fakeCaller != nil {
		fakeCaller.Report = phoneSvc.HandleEvent
	}
	phoneH := phoneverify.NewHandler(phoneSvc, middleware.UserID)
	phoneH.RegisterMe(signedIn, authLimit)
	if cfg.VoiceEventsSecret != "" {
		phoneH.RegisterEvents(r, cfg.VoiceEventsSecret)
	}

	notifier := notification.NewNotifier(d.Store.Queries, d.Mailer, cfg.WebBaseURL, hub)
	notification.NewHandler(d.Store, middleware.UserID).Register(authed)
	bookingSvc := reservation.NewService(d.Store, vehicleSvc, notifier, loc)
	bookingSvc.SetHub(hub)
	bookingSvc.SetSimSpeed(cfg.ChargingSimSpeed)
	bookingH := reservation.NewHandler(bookingSvc, middleware.UserID)
	bookingH.RegisterPublic(api)
	bookingH.RegisterMe(authed)
	kioskLimit := middleware.NewRateLimiter(10, 5).Middleware()
	bookingH.RegisterKiosk(api, kioskLimit)
	report.NewHandler(d.Store, hub, middleware.UserID).Register(authed)

	adminGroup := api.Group("/admin", middleware.RequireAuth(tokens), middleware.RequireRole("admin"))
	admin.NewHandler(admin.Deps{Store: d.Store, Audit: auditLog, Bookings: bookingSvc, Chargers: chargerSvc, Hub: hub,
		Notify: notifier, Loc: loc, UserID: middleware.UserID}).Register(adminGroup)

	return &App{Router: r, Jobs: jobs.New(bookingSvc, d.Store)}, nil
}
