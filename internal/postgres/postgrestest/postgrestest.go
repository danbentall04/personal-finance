// Package postgrestest creates temporary databases for tests on the server in
// compose.test.yaml. It doesn't read .env, so tests never use the development
// database settings.
package postgrestest

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/danbentall04/personal-finance/internal/postgres"
)

const (
	defaultAddr = "127.0.0.1:5433"
	password    = "test-only" // Matches compose.test.yaml. It isn't a secret.
	prefix      = "finance_test_"
)

// DB is a temporary database with all migrations applied.
type DB struct {
	// App connects as finance_app. Use it to test application queries, so
	// missing permissions cause the test to fail.
	App *pgxpool.Pool
	// Migrator connects as finance_migrator, which owns the schema.
	Migrator *pgxpool.Pool
}

// New creates a database for one test and deletes it afterwards. If the test
// server isn't available, the test fails rather than being skipped.
func New(t *testing.T) DB {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	name := prefix + strings.ToLower(rand.Text())
	if err := execAsAdmin(ctx, "CREATE DATABASE "+quote(name)+" OWNER finance_migrator"); err != nil {
		t.Fatalf("create test database (run: docker compose -f compose.test.yaml up -d --wait): %v", err)
	}
	// Cleanup functions run in reverse order, so the pools close before the
	// database is deleted. t.Context() has already been cancelled by then.
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := drop(ctx, name); err != nil {
			t.Errorf("delete test database: %v", err)
		}
	})

	migratorURL := databaseURL("finance_migrator", name)
	if _, err := postgres.Migrate(ctx, migratorURL); err != nil {
		t.Fatalf("run migrations: %v", err)
	}
	return DB{
		App:      open(t, databaseURL("finance_app", name)),
		Migrator: open(t, migratorURL),
	}
}

func open(t *testing.T, databaseURL string) *pgxpool.Pool {
	t.Helper()
	pool, err := postgres.Open(context.Background(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// drop only deletes databases created by this package.
func drop(ctx context.Context, name string) error {
	if !strings.HasPrefix(name, prefix) {
		return fmt.Errorf("refusing to delete %q: its name doesn't start with %s", name, prefix)
	}
	return execAsAdmin(ctx, "DROP DATABASE "+quote(name))
}

func execAsAdmin(ctx context.Context, sql string) error {
	conn, err := pgx.Connect(ctx, databaseURL("postgres", "postgres"))
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, sql)
	return err
}

// quote is needed because database names can't be passed as query parameters.
func quote(name string) string { return pgx.Identifier{name}.Sanitize() }

func databaseURL(user, database string) string {
	addr := os.Getenv("FINANCE_TEST_POSTGRES_ADDR")
	if addr == "" {
		addr = defaultAddr
	}
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(user, password),
		Host:     addr,
		Path:     database,
		RawQuery: "sslmode=disable",
	}
	return u.String()
}
