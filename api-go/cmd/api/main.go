// Command api runs the outreach HTTP API.
package main

import (
	"context"
	"database/sql"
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
	defer func(database *sql.DB) {
		err := database.Close()
		if err != nil {
			log.Error("fatal", "err", err)
		}
	}(database)
	if err := db.Migrate(ctx, database); err != nil {
		return err
	}
	log.Info("database ready", "path", cfg.DBPath)

	srv := &http.Server{
		Addr: cfg.Addr,
		Handler: server.New(server.Deps{
			DB:            database,
			MLURL:         cfg.MLURL,
			AllowedOrigin: cfg.AllowedOrigin,
			Logger:        log,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second, // CV uploads
		WriteTimeout:      60 * time.Second,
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
