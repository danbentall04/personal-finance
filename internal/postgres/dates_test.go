package postgres_test

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/danbentall04/personal-finance/internal/civil"
	"github.com/danbentall04/personal-finance/internal/postgres"
	"github.com/danbentall04/personal-finance/internal/postgres/postgrestest"
)

// Dates must stay the same when PostgreSQL uses a time zone far from UTC.
//
// This doesn't change Go's time.Local, because the connection pool's
// background goroutines read it, which the race detector reports. ToDate and
// FromDate always use UTC, and the civil tests cover Go's local time zone.
func TestDatesSurviveTimeZones(t *testing.T) {
	pg := postgrestest.New(t)
	conn, err := pg.Migrator.Acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()

	for _, zone := range []string{"Pacific/Kiritimati", "Pacific/Pago_Pago", "Europe/London"} {
		if _, err := conn.Exec(t.Context(), "SELECT set_config('TimeZone', $1, false)", zone); err != nil {
			t.Fatal(err)
		}

		for _, want := range []string{"2026-01-01", "2024-02-29", "2026-12-31"} {
			d, err := civil.Parse("2006-01-02", want)
			if err != nil {
				t.Fatal(err)
			}
			var asText string
			var back pgtype.Date
			err = conn.QueryRow(t.Context(), "SELECT $1::date::text, $1::date", postgres.ToDate(d)).Scan(&asText, &back)
			if err != nil {
				t.Fatal(err)
			}
			got, err := postgres.FromDate(back)
			if err != nil || asText != want || got != d {
				t.Errorf("%s: %s stored as %s and read as %v, %v", zone, want, asText, got, err)
			}
		}
	}
}

func TestFromDateRejectsMissingDates(t *testing.T) {
	for _, d := range []pgtype.Date{{}, {Valid: true, InfinityModifier: pgtype.Infinity}} {
		if _, err := postgres.FromDate(d); err == nil {
			t.Errorf("FromDate(%+v) didn't return an error", d)
		}
	}
	if postgres.ToDate(civil.Date{}).Valid {
		t.Error("ToDate(zero date) is valid, want null")
	}
}
