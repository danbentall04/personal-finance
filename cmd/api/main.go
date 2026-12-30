// Command api runs the finance API on this computer.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/danbentall04/personal-finance/internal/categories"
	"github.com/danbentall04/personal-finance/internal/config"
	"github.com/danbentall04/personal-finance/internal/httpapi"
	"github.com/danbentall04/personal-finance/internal/imports"
	"github.com/danbentall04/personal-finance/internal/ledger"
	"github.com/danbentall04/personal-finance/internal/postgres"
	"github.com/danbentall04/personal-finance/internal/postgres/db"
)

const shutdownTimeout = 10 * time.Second

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	// Ctrl+C or SIGTERM cancels ctx, which starts a clean shutdown.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, logger)
	stop()

	// os.Exit skips deferred functions, so run does the work and main only
	// exits once run has finished cleaning up.
	if err != nil {
		logger.Error("API stopped", slog.Any("error", err))
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	if err := config.LoadDotEnv(); err != nil {
		return err
	}
	cfg, err := config.LoadAPI()
	if err != nil {
		return err
	}

	// The pool uses its own context, so requests that are still running during
	// shutdown can finish their database work.
	pool, err := postgres.Open(context.Background(), cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	server := &http.Server{
		Handler: httpapi.New(httpapi.Config{
			Host:           cfg.Addr,
			FrontendOrigin: cfg.FrontendOrigin,
			Logger:         logger,
			Health:         db.New(pool),
			Ledger:         ledger.New(pool),
			Importer:       imports.NewImporter(pool, logger),
			Categories:     categories.New(pool),
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}

	// Listen before logging, so the message only appears if the port is free.
	listener, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	logger.Info("API started", slog.String("address", cfg.Addr))

	// Serve blocks, so run it in a goroutine. The channel has room for one
	// value, so the goroutine can always finish.
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	logger.Info("API shutting down")
	// ctx has already been cancelled, so shutdown needs a new one.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		// Close any requests that didn't finish in time, or pool.Close could
		// wait for them forever.
		return errors.Join(fmt.Errorf("shut down: %w", err), server.Close())
	}
	return nil
}
