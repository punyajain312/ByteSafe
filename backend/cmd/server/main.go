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

	"github.com/punyajain312/bytesafe/backend/internal/config"
	"github.com/punyajain312/bytesafe/backend/internal/db"
	"github.com/punyajain312/bytesafe/backend/internal/demo"
	"github.com/punyajain312/bytesafe/backend/internal/httpapi"
	"github.com/punyajain312/bytesafe/backend/internal/storage"
	"github.com/punyajain312/bytesafe/backend/migrations"

	"github.com/joho/godotenv"
)

func main() {
	// JSON logs: one object per line, which log tools can search and filter.
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	if err := run(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	// .env is a local-development convenience. In production the host sets
	// real environment variables and this file does not exist.
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// ctx is cancelled on SIGINT/SIGTERM, which is what a host sends on redeploy.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	database, err := db.Connect(ctx, cfg.DSN)
	if err != nil {
		return err
	}
	defer database.Close()

	if err := db.Migrate(ctx, database, migrations.FS); err != nil {
		return err
	}

	handler, err := httpapi.New(ctx, cfg, database, httpapi.DefaultLimits())
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: handler,
		// Without these, a client that sends its headers very slowly can hold
		// a connection open forever. There is no overall read or write
		// timeout because large uploads and downloads legitimately take long.
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	if cfg.DemoData {
		// Runs beside the server: generating the sample files takes a few
		// seconds and must not delay the health check.
		go func() {
			blobs, err := storage.NewLocal(cfg.UploadDir)
			if err == nil {
				err = demo.Ensure(ctx, database, blobs)
			}
			if err != nil {
				slog.Error("demo data", "error", err)
			}
		}()
	}

	serverErr := make(chan error, 1)
	go func() {
		slog.Info("listening", "port", cfg.Port)
		serverErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
	}

	// Stop accepting new requests and give in-flight ones 20 seconds to finish.
	slog.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
