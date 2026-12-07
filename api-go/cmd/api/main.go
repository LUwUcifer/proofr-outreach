// Command api runs the outreach HTTP API.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/luwucifer/proofr-outreach/api-go/internal/config"
	"github.com/luwucifer/proofr-outreach/api-go/internal/db"
	"github.com/luwucifer/proofr-outreach/api-go/internal/server"
	"github.com/luwucifer/proofr-outreach/api-go/internal/store"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := os.MkdirAll(filepath.Dir(cfg.DBPath), 0o755); err != nil {
		return err
	}
	database, err := db.Open(ctx, db.DriverName, cfg.DBPath)
	if err != nil {
		return err
	}
	defer database.Close()
	if err := db.Migrate(ctx, database); err != nil {
		return err
	}
	log.Info("database ready", "path", cfg.DBPath)

	log.Info("smtp",
		"host", cfg.SMTPHost,
		"port", cfg.SMTPPort,
		"from", cfg.FromAddress,
		"test_recipient", cfg.TestRecipient,
		"mailpit_ui", cfg.MailpitUIURL,
	)
	if cfg.EnableOllama {
		log.Info("ollama enabled", "url", cfg.OllamaURL)
	} else {
		log.Info("ollama disabled; drafts will use the template generator")
	}

	srv := &http.Server{
		Addr: cfg.Addr,
		Handler: server.New(server.Deps{
			DB:            database,
			Store:         store.NewSQL(database),
			MLURL:         cfg.MLURL,
			AllowedOrigin: cfg.AllowedOrigin,
			Logger:        log,

			SMTPHost:      cfg.SMTPHost,
			SMTPPort:      cfg.SMTPPort,
			FromAddress:   cfg.FromAddress,
			TestRecipient: cfg.TestRecipient,
			MailpitUIURL:  cfg.MailpitUIURL,
			EnableOllama:  cfg.EnableOllama,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second, // CV uploads
		WriteTimeout:      60 * time.Second, // ML /parse and /draft, plus SMTP
		IdleTimeout:       120 * time.Second,
	}

	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.Addr)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("shutting down")
		shutCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownGrace)
		defer cancel()
		return srv.Shutdown(shutCtx)
	}
	return nil
}
