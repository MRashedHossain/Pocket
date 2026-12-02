package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/MRashedHossain/pocket/internal/config"
	"github.com/MRashedHossain/pocket/internal/db"
	"github.com/MRashedHossain/pocket/internal/mail"
	"github.com/MRashedHossain/pocket/internal/notify"
	"github.com/MRashedHossain/pocket/internal/server"
	"github.com/joho/godotenv"
)

// shutdownGrace is how long in-flight requests get to finish after SIGTERM.
// systemd's default TimeoutStopSec is 90s, so this stays well inside it.
const shutdownGrace = 20 * time.Second

func main() {
	_ = godotenv.Load()
	cfg := config.Load()
	slog.SetDefault(newLogger(cfg.Release))

	if err := cfg.Validate(); err != nil {
		fatal("invalid configuration", err)
	}
	if cfg.SMTPURL != "" {
		m, err := mail.Parse(cfg.SMTPURL) // checked by Validate
		if err != nil {
			fatal("invalid SMTP_URL", err)
		}
		cfg.Mailer = m
	}
	database, err := db.Connect(cfg.DatabaseURL)
	if err != nil {
		fatal("database setup failed", err)
	}
	if err := db.EnsureAdmins(database, cfg.AdminEmails); err != nil {
		fatal("admin setup failed", err)
	}

	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: server.NewRouter(cfg, database),
		// Slow or stuck clients can't hold a connection open forever.
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		ErrorLog:          slog.NewLogLogger(slog.Default().Handler(), slog.LevelWarn),
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Background jobs get their own context: they stop after the HTTP server
	// has drained, before the database pool closes.
	jobsCtx, cancelJobs := context.WithCancel(context.Background())
	var jobsDone <-chan struct{}
	if cfg.NotifyDailyAt != "off" {
		loc, _ := time.LoadLocation(cfg.AppTimezone) // checked by Validate
		jobsDone = notify.StartDaily(jobsCtx, database, cfg.NotifyDailyAt, loc)
	}
	notify.SetJobsContext(jobsCtx)
	notify.ResumeAnnouncements(database, cfg.ActiveDays)
	waits := []<-chan struct{}{notify.StartMetrics(jobsCtx, time.Hour)}
	if cfg.PushEnabled() {
		wp := notify.NewWebPush(database, notify.WebPushConfig{
			PublicKey: cfg.VAPIDPublicKey, PrivateKey: cfg.VAPIDPrivateKey, Subject: cfg.VAPIDSubject,
		})
		notify.SetDeliverer(wp)
		waits = append(waits, wp.Start(jobsCtx))
		slog.Info("web push enabled")
	} else {
		slog.Info("web push off (no VAPID keys); notifications stay in-app")
	}
	stopJobs := func() {
		cancelJobs()
		if jobsDone != nil {
			<-jobsDone
		}
		for _, w := range waits {
			<-w
		}
		notify.WaitJobs()
	}

	errc := make(chan error, 1)
	go func() {
		slog.Info("pocket listening", "addr", srv.Addr, "static_dir", cfg.StaticDir)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			fatal("server stopped", err)
		}
	case <-ctx.Done():
		stop() // a second signal kills the process at once
		slog.Info("shutting down", "grace", shutdownGrace.String())
		sctx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
		defer cancel()
		if err := srv.Shutdown(sctx); err != nil {
			slog.Error("graceful shutdown timed out", "err", err)
		}
	}
	stopJobs()
	if sqlDB, err := database.DB(); err == nil {
		_ = sqlDB.Close()
	}
	slog.Info("stopped")
}

// newLogger writes JSON lines in release (journald and log tools parse them)
// and readable text in development.
func newLogger(release bool) *slog.Logger {
	if release {
		return slog.New(slog.NewJSONHandler(os.Stdout, nil))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, nil))
}

func fatal(msg string, err error) {
	slog.Error(msg, "err", err)
	os.Exit(1)
}
