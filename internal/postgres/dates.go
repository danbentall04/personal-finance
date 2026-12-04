package postgres

import (
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/danbentall04/personal-finance/internal/civil"
)

// ToDate converts a civil.Date to a PostgreSQL date. These conversions live
// here, so the civil package doesn't depend on pgx.
func ToDate(d civil.Date) pgtype.Date {
	if d.IsZero() {
		return pgtype.Date{}
	}
	return pgtype.Date{
		Time:  time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC),
		Valid: true,
	}
}

// FromDate converts a PostgreSQL date to a civil.Date. Statement dates are
// never null or infinite, so those return an error.
func FromDate(d pgtype.Date) (civil.Date, error) {
	if !d.Valid || d.InfinityModifier != pgtype.Finite {
		return civil.Date{}, errors.New("date is null or infinite")
	}
	// pgx returns dates as midnight UTC, so the parts don't depend on the
	// computer's time zone.
	return civil.New(d.Time.Year(), d.Time.Month(), d.Time.Day())
}
