package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/danbentall04/personal-finance/db/migrations"
)

// Migration is a migration and whether it has been applied.
type Migration struct {
	File    string
	Applied bool
}

// MigrationError identifies the migration that failed. Its message leaves out
// the database error, which might include values from rows. Use ErrorAttr to
// log the wrapped error.
type MigrationError struct {
	File string
	Err  error
}

func (e *MigrationError) Error() string { return "migration failed: " + e.File }

// Unwrap lets errors.Is and errors.As check the original error.
func (e *MigrationError) Unwrap() error { return e.Err }

// Migrate runs any new migrations and returns their filenames.
func Migrate(ctx context.Context, databaseURL string) ([]string, error) {
	var files []string
	err := withGoose(databaseURL, func(p *goose.Provider) error {
		results, err := p.Up(ctx)
		var partial *goose.PartialError
		if errors.As(err, &partial) {
			return &MigrationError{File: partial.Failed.Source.Path, Err: partial.Err}
		}
		if err != nil {
			return err
		}
		for _, r := range results {
			files = append(files, r.Source.Path)
		}
		return nil
	})
	return files, err
}

// MigrationStatus lists all migrations, oldest first.
func MigrationStatus(ctx context.Context, databaseURL string) ([]Migration, error) {
	var list []Migration
	err := withGoose(databaseURL, func(p *goose.Provider) error {
		statuses, err := p.Status(ctx)
		if err != nil {
			return err
		}
		for _, s := range statuses {
			list = append(list, Migration{File: s.Source.Path, Applied: s.State == goose.StateApplied})
		}
		return nil
	})
	return list, err
}

// withGoose uses database/sql because Goose doesn't support pgx pools. The rest
// of the app uses pgx directly.
func withGoose(databaseURL string, fn func(*goose.Provider) error) (err error) {
	cfg, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		return errors.New("the database URL is not valid")
	}
	conn := stdlib.OpenDB(*cfg)
	// err is a named result, so this deferred function can add a close error
	// to the value being returned.
	defer func() { err = errors.Join(err, conn.Close()) }()

	provider, err := goose.NewProvider(goose.DialectPostgres, conn, migrations.FS)
	if err != nil {
		return fmt.Errorf("load migrations: %w", err)
	}
	return fn(provider)
}
