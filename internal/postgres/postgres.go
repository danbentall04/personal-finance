// Package postgres connects to PostgreSQL, runs migrations and describes
// database errors without including financial data.
package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Open creates a connection pool. It doesn't wait for a connection, so the API
// can start and report that it's unhealthy while the database is unavailable.
func Open(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		// Don't wrap this error, as it can include parts of the URL.
		return nil, errors.New("the database URL is not valid")
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}
