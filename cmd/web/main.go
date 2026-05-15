package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "modernc.org/sqlite"

	"github.com/gurch101/goweb/internal/domain/auth"
	"github.com/gurch101/goweb/internal/domain/billing"
	"github.com/gurch101/goweb/internal/domain/team"
	"github.com/gurch101/goweb/internal/domain/user"
	"github.com/gurch101/goweb/internal/mailer"
	"github.com/gurch101/goweb/internal/platform/background"
	"github.com/gurch101/goweb/internal/platform/database"
	"github.com/gurch101/goweb/internal/platform/session"
	"github.com/gurch101/goweb/internal/platform/sse"
	"github.com/gurch101/goweb/migrations"
	"github.com/gurch101/goweb/ui"
	"github.com/stripe/stripe-go/v82"
)

type config struct {
	addr                  string
	dsn                   string
	env                   string
	migrate               string
	migrateDry            bool
	sessionKey            string
	rateRPS               float64
	rateBurst             int
	appURL                string
	stripeKey             string
	stripeWebhookSecret   string
	stripeMonthlyProPrice string
	stripeAnnualProPrice  string
}

// @title Goweb API
// @version 1.0
// @description Multi-tenant application API.
func main() {
	var cfg config
	flag.StringVar(&cfg.addr, "addr", ":4000", "HTTP network address")
	flag.StringVar(&cfg.dsn, "dsn", "./tmp/goweb.db", "SQLite DSN")
	flag.StringVar(&cfg.env, "env", "development", "Application environment")
	flag.StringVar(&cfg.migrate, "migrate", "", "Migration command to run and exit: up")
	flag.BoolVar(&cfg.migrateDry, "migrate-dry-run", false, "Log pending migrations without executing them")
	flag.StringVar(&cfg.sessionKey, "session-key", "0123456789abcdef0123456789abcdef", "AES session encryption key, 16/24/32 bytes")
	flag.Float64Var(&cfg.rateRPS, "rate-rps", 2, "Per-IP request rate limit in requests per second")
	flag.IntVar(&cfg.rateBurst, "rate-burst", 4, "Per-IP rate limit burst size")
	flag.StringVar(&cfg.appURL, "app-url", "http://localhost:4000", "Public application URL")
	flag.StringVar(&cfg.stripeKey, "stripe-key", "", "Stripe API key")
	flag.StringVar(&cfg.stripeWebhookSecret, "stripe-webhook-secret", "", "Stripe webhook signing secret")
	flag.StringVar(&cfg.stripeMonthlyProPrice, "stripe-monthly-pro-price", "", "Stripe monthly Pro price ID")
	flag.StringVar(&cfg.stripeAnnualProPrice, "stripe-annual-pro-price", "", "Stripe annual Pro price ID")
	flag.Parse()

	logger := newLogger(cfg.env)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	db, err := openDB(ctx, cfg.dsn)
	if err != nil {
		logger.Error("open database", "error", err)
		os.Exit(1)
	}
	defer func() {
		if err := db.Close(); err != nil {
			logger.Error("close database", "error", err)
		}
	}()

	migrator := database.Migrator{DB: db, FS: migrations.Files, Logger: logger}
	if cfg.migrate != "" {
		if err := runMigrationCommand(ctx, migrator, cfg); err != nil {
			logger.Error("run migration command", "error", err)
			os.Exit(1)
		}
		return
	}

	if err := migrator.ValidateSchema(ctx); err != nil {
		logger.Error("database schema validation failed", "error", err)
		os.Exit(1)
	}

	templateCache, err := newTemplateCache()
	if err != nil {
		logger.Error("create template cache", "error", err)
		os.Exit(1)
	}
	emailRenderer, err := mailer.NewRenderer(ui.Files)
	if err != nil {
		logger.Error("create email renderer", "error", err)
		os.Exit(1)
	}
	sessionKey, err := session.KeyFromString(cfg.sessionKey)
	if err != nil {
		logger.Error("configure session encryption", "error", err)
		os.Exit(1)
	}

	app := &application{
		logger:              logger,
		db:                  db,
		users:               user.Model{DB: db},
		teams:               team.Model{DB: db},
		auth:                auth.Model{DB: db},
		billing:             newBillingService(cfg),
		stripeWebhookSecret: cfg.stripeWebhookSecret,
		mailer:              mailer.LogSender{},
		emailRenderer:       emailRenderer,
		background:          background.NewBackground(logger),
		sessions:            session.Manager{DB: db, Key: sessionKey, CookieName: "goweb_session", Lifetime: 12 * time.Hour, Secure: true},
		events:              sse.NewBroker(),
		sseHeartbeat:        20 * time.Second,
		rateLimiter:         newIPRateLimiter(cfg.rateRPS, cfg.rateBurst),
		templateCache:       templateCache,
	}
	app.Background(app.events.Run)

	if err := serve(app, cfg); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func newBillingService(cfg config) billing.Service {
	if cfg.stripeKey != "" {
		stripe.Key = cfg.stripeKey
	}
	prices := map[string]billing.Price{}
	if cfg.stripeMonthlyProPrice != "" {
		prices[cfg.stripeMonthlyProPrice] = billing.Price{ID: cfg.stripeMonthlyProPrice, Tier: billing.TierPro, Interval: "month"}
	}
	if cfg.stripeAnnualProPrice != "" {
		prices[cfg.stripeAnnualProPrice] = billing.Price{ID: cfg.stripeAnnualProPrice, Tier: billing.TierPro, Interval: "year"}
	}
	config := billing.Config{
		SuccessURL: cfg.appURL + "/billing/success",
		CancelURL:  cfg.appURL + "/billing/cancel",
		Prices:     prices,
	}
	return billing.Service{Config: config, Provider: billing.StripeProvider{Config: config}}
}

func newLogger(env string) *slog.Logger {
	if env == "production" {
		return slog.New(slog.NewJSONHandler(os.Stdout, nil))
	}

	return slog.New(slog.NewTextHandler(os.Stdout, nil))
}

func openDB(ctx context.Context, dsn string) (*sql.DB, error) {
	return database.Open(ctx, dsn)
}

func runMigrationCommand(ctx context.Context, migrator database.Migrator, cfg config) error {
	switch cfg.migrate {
	case "up":
		return migrator.MigrateUp(ctx, cfg.migrateDry)
	default:
		return errors.New("unsupported migration command")
	}
}

func serve(app *application, cfg config) error {
	srv := newServer(app, cfg)

	shutdownError := make(chan error)
	go func() {
		quit := make(chan os.Signal, 1)
		signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
		s := <-quit

		app.logger.Info("shutting down server", "signal", s.String())
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		shutdownError <- srv.Shutdown(ctx)
	}()

	app.logger.Info("starting server", "addr", srv.Addr, "env", cfg.env)
	err := srv.ListenAndServe()
	if !errors.Is(err, http.ErrServerClosed) {
		return err
	}

	if err := <-shutdownError; err != nil {
		return err
	}

	app.events.Close()
	app.background.Wait()
	app.logger.Info("server stopped")
	return nil
}

func newServer(app *application, cfg config) *http.Server {
	return &http.Server{
		Addr:         cfg.addr,
		Handler:      app.routes(),
		ErrorLog:     slog.NewLogLogger(app.logger.Handler(), slog.LevelError),
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  1 * time.Minute,
	}
}
