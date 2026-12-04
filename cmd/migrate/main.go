// Command migrate runs database migrations or shows their status. It doesn't
// support rollbacks, as they could delete financial data. Add a new migration
// to fix a mistake.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"

	"github.com/danbentall04/personal-finance/internal/config"
	"github.com/danbentall04/personal-finance/internal/postgres"
)

var errUsage = errors.New("usage: go run ./cmd/migrate up|status")

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Args[1:])
	stop()
	if err != nil {
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	if len(args) != 1 || (args[0] != "up" && args[0] != "status") {
		fmt.Fprintln(os.Stderr, errUsage)
		return errUsage
	}
	if err := config.LoadDotEnv(); err != nil {
		logger.Error("load settings", slog.Any("error", err))
		return err
	}
	databaseURL, err := config.MigratorDatabaseURL()
	if err != nil {
		logger.Error("load settings", slog.Any("error", err))
		return err
	}

	if args[0] == "status" {
		err = status(ctx, databaseURL)
	} else {
		err = up(ctx, databaseURL)
	}
	if err != nil {
		attrs := []any{postgres.ErrorAttr(err)}
		var migrationErr *postgres.MigrationError
		if errors.As(err, &migrationErr) {
			attrs = append(attrs, slog.String("file", migrationErr.File))
		}
		logger.Error("migration command failed", attrs...)
	}
	return err
}

func up(ctx context.Context, databaseURL string) error {
	files, err := postgres.Migrate(ctx, databaseURL)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		fmt.Println("No new migrations.")
	}
	for _, file := range files {
		fmt.Println("Applied", file)
	}
	return nil
}

func status(ctx context.Context, databaseURL string) error {
	list, err := postgres.MigrationStatus(ctx, databaseURL)
	if err != nil {
		return err
	}
	for _, m := range list {
		state := "pending"
		if m.Applied {
			state = "applied"
		}
		fmt.Printf("%-8s %s\n", state, m.File)
	}
	return nil
}
