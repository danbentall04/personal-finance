// The _test package name means these tests can only use the package's exported
// API. It also avoids an import cycle, as postgrestest imports postgres.
package postgres_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/danbentall04/personal-finance/internal/postgres"
	"github.com/danbentall04/personal-finance/internal/postgres/db"
	"github.com/danbentall04/personal-finance/internal/postgres/postgrestest"
)

func TestHealthCheckAsApp(t *testing.T) {
	t.Parallel()
	pg := postgrestest.New(t)

	got, err := db.New(pg.App).HealthCheck(t.Context())
	if err != nil || got != 1 {
		t.Fatalf("HealthCheck() = %d, %v; want 1, nil", got, err)
	}
}

func TestMigrateCanRunAgain(t *testing.T) {
	t.Parallel()
	pg := postgrestest.New(t)
	databaseURL := pg.Migrator.Config().ConnString()

	files, err := postgres.Migrate(t.Context(), databaseURL)
	if err != nil || len(files) != 0 {
		t.Fatalf("second Migrate() = %v, %v; want no files and no error", files, err)
	}
	list, err := postgres.MigrationStatus(t.Context(), databaseURL)
	if err != nil || len(list) == 0 {
		t.Fatalf("MigrationStatus() = %v, %v; want at least one migration", list, err)
	}
	for _, m := range list {
		if !m.Applied {
			t.Errorf("%s hasn't been applied", m.File)
		}
	}
}

func TestRolesHaveLimitedAccess(t *testing.T) {
	t.Parallel()
	pg := postgrestest.New(t)

	var found, elevated int
	err := pg.App.QueryRow(t.Context(), `
		SELECT count(*), count(*) FILTER (
			WHERE rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls
		)
		FROM pg_roles
		WHERE rolname IN ('finance_app', 'finance_migrator')`).Scan(&found, &elevated)
	if err != nil {
		t.Fatal(err)
	}
	if found != 2 || elevated != 0 {
		t.Errorf("found %d roles, %d with elevated permissions; want 2 and 0", found, elevated)
	}

	for _, sql := range []string{
		"CREATE TABLE not_allowed (id integer)",
		"CREATE TEMPORARY TABLE not_allowed (id integer)",
		"CREATE SCHEMA not_allowed",
		"SELECT * FROM goose_db_version",
		"SET ROLE finance_migrator",
	} {
		_, err := pg.App.Exec(t.Context(), sql)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" { // insufficient_privilege
			t.Errorf("%s: error = %v, want permission denied", sql, err)
		}
	}
}

// compose.yaml and compose.test.yaml share these settings, so this also checks
// the configuration used in development.
func TestServerLogSettings(t *testing.T) {
	t.Parallel()
	pg := postgrestest.New(t)

	for name, want := range map[string]string{
		"log_min_messages":                  "log",
		"log_min_error_statement":           "panic",
		"log_error_verbosity":               "terse",
		"log_statement":                     "none",
		"log_min_duration_statement":        "-1",
		"log_min_duration_sample":           "-1",
		"log_transaction_sample_rate":       "0",
		"log_parameter_max_length":          "0",
		"log_parameter_max_length_on_error": "0",
	} {
		var got string
		if err := pg.App.QueryRow(t.Context(), "SELECT current_setting($1)", name).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestErrorAttrHidesValues(t *testing.T) {
	t.Parallel()
	pg := postgrestest.New(t)
	const private = "PRIVATE MERCHANT"

	if _, err := pg.Migrator.Exec(t.Context(),
		"CREATE TABLE sample (description text CONSTRAINT sample_unique UNIQUE)"); err != nil {
		t.Fatal(err)
	}
	const insert = "INSERT INTO sample (description) VALUES ($1)"
	if _, err := pg.Migrator.Exec(t.Context(), insert, private); err != nil {
		t.Fatal(err)
	}
	_, err := pg.Migrator.Exec(t.Context(), insert, private)

	// Check that the original error includes the value, so this test proves
	// that ErrorAttr removes it.
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || !strings.Contains(pgErr.Detail, private) {
		t.Fatalf("error = %v, want a unique violation with the value in its detail", err)
	}

	got := logged(fmt.Errorf("save: %w", err))
	if strings.Contains(got, private) {
		t.Errorf("log includes the value: %s", got)
	}
	for _, want := range []string{"23505", "sample_unique"} {
		if !strings.Contains(got, want) {
			t.Errorf("log = %s, want it to include %s", got, want)
		}
	}
}

func TestErrorAttrForOtherErrors(t *testing.T) {
	for _, tt := range []struct {
		err  error
		want string
	}{
		{fmt.Errorf("query: %w", context.DeadlineExceeded), "timed out"},
		{fmt.Errorf("query: %w", context.Canceled), "cancelled"},
		{errors.New("PRIVATE"), "*errors.errorString"},
	} {
		got := logged(tt.err)
		if !strings.Contains(got, tt.want) || strings.Contains(got, "PRIVATE") {
			t.Errorf("log = %s, want %q without the error message", got, tt.want)
		}
	}
}

func TestOpenHidesInvalidURL(t *testing.T) {
	_, err := postgres.Open(t.Context(), "postgres://user:SECRET@127.0.0.1:notaport/finance")
	if err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Errorf("error = %v, want one without the password", err)
	}
}

func logged(err error) string {
	var buf bytes.Buffer
	slog.New(slog.NewTextHandler(&buf, nil)).Error("test", postgres.ErrorAttr(err))
	return buf.String()
}
