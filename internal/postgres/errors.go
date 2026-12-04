package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgconn"
)

// ErrorAttr describes a database error for logging. Don't log database errors
// directly: PostgreSQL messages and details can include values from rows.
func ErrorAttr(err error) slog.Attr {
	// errors.As finds a matching error even if it has been wrapped with %w.
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		attrs := []any{slog.String("sqlstate", pgErr.Code)}
		if pgErr.ConstraintName != "" {
			attrs = append(attrs, slog.String("constraint", pgErr.ConstraintName))
		}
		return slog.Group("db_error", attrs...)
	}

	var connectErr *pgconn.ConnectError
	var kind string
	switch {
	case errors.As(err, &connectErr):
		kind = "connection failed"
	case errors.Is(err, context.DeadlineExceeded):
		kind = "timed out"
	case errors.Is(err, context.Canceled):
		kind = "cancelled"
	default:
		kind = fmt.Sprintf("%T", err)
	}
	return slog.Group("db_error", slog.String("kind", kind))
}
