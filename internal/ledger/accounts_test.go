package ledger

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/danbentall04/personal-finance/internal/postgres/postgrestest"
)

func TestValidate(t *testing.T) {
	tests := []struct {
		name      string
		input     NewAccount
		wantName  string
		wantField string
	}{
		{"current account", NewAccount{"Everyday", TypeCurrent}, "Everyday", ""},
		{"credit card", NewAccount{"Card", TypeCreditCard}, "Card", ""},
		{"trims spaces", NewAccount{"  Everyday \t", TypeCurrent}, "Everyday", ""},
		{"100 characters", NewAccount{strings.Repeat("é", 100), TypeCurrent}, strings.Repeat("é", 100), ""},
		{"empty name", NewAccount{"", TypeCurrent}, "", "name"},
		{"only spaces", NewAccount{"   ", TypeCurrent}, "", "name"},
		{"101 characters", NewAccount{strings.Repeat("é", 101), TypeCurrent}, "", "name"},
		{"line break", NewAccount{"Every\nday", TypeCurrent}, "", "name"},
		{"NUL character", NewAccount{"Every\x00day", TypeCurrent}, "", "name"},
		{"invalid UTF-8", NewAccount{"Every\xffday", TypeCurrent}, "", "name"},
		{"missing type", NewAccount{"Everyday", ""}, "", "type"},
		{"savings not supported yet", NewAccount{"Everyday", "savings"}, "", "type"},
		{"type is case-sensitive", NewAccount{"Everyday", "Current"}, "", "type"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := validate(tt.input)
			if tt.wantField == "" {
				if err != nil || got != tt.wantName {
					t.Fatalf("validate() = %q, %v; want %q, nil", got, err, tt.wantName)
				}
				return
			}
			var invalid *ValidationError
			if !errors.As(err, &invalid) || invalid.Field != tt.wantField || invalid.Reason == "" {
				t.Fatalf("validate() error = %v, want a ValidationError for %s", err, tt.wantField)
			}
		})
	}
}

func TestCreateAndListAccounts(t *testing.T) {
	t.Parallel()
	l := New(postgrestest.New(t).App)

	accounts, err := l.ListAccounts(t.Context())
	if err != nil || accounts == nil || len(accounts) != 0 {
		t.Fatalf("ListAccounts() = %#v, %v; want an empty, non-nil list", accounts, err)
	}

	for _, input := range []NewAccount{{"credit card", TypeCreditCard}, {" Everyday ", TypeCurrent}, {"bills", TypeCurrent}} {
		if _, err := l.CreateAccount(t.Context(), input); err != nil {
			t.Fatalf("CreateAccount(%v): %v", input, err)
		}
	}

	accounts, err = l.ListAccounts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, a := range accounts {
		names = append(names, a.Name)
		if a.ID <= 0 || a.Currency != "GBP" || a.CreatedAt.IsZero() {
			t.Errorf("account %+v is missing database values", a)
		}
	}
	// Sorted by name, ignoring case.
	if got := strings.Join(names, ","); got != "bills,credit card,Everyday" {
		t.Errorf("names = %s, want bills,credit card,Everyday", got)
	}
}

// The database must reject invalid accounts even if the Go validation is
// skipped or has a bug.
func TestDatabaseRejectsInvalidAccounts(t *testing.T) {
	t.Parallel()
	pool := postgrestest.New(t).App

	tests := []struct {
		sql, constraint string
		args            []any
	}{
		{"INSERT INTO accounts (name, type) VALUES ($1, 'current')", "accounts_name_valid", []any{""}},
		{"INSERT INTO accounts (name, type) VALUES ($1, 'current')", "accounts_name_valid", []any{" untrimmed"}},
		{"INSERT INTO accounts (name, type) VALUES ($1, 'current')", "accounts_name_valid", []any{strings.Repeat("a", 101)}},
		{"INSERT INTO accounts (name, type) VALUES ('Everyday', $1)", "accounts_type_valid", []any{"savings"}},
		{"INSERT INTO accounts (name, type, currency) VALUES ('Everyday', 'current', $1)", "accounts_currency_valid", []any{"USD"}},
	}
	for _, tt := range tests {
		_, err := pool.Exec(t.Context(), tt.sql, tt.args...)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.ConstraintName != tt.constraint {
			t.Errorf("%s %v: error = %v, want constraint %s", tt.sql, tt.args, err, tt.constraint)
		}
	}
}

func TestAppCantChangeAccounts(t *testing.T) {
	t.Parallel()
	pool := postgrestest.New(t).App
	if _, err := New(pool).CreateAccount(t.Context(), NewAccount{"Everyday", TypeCurrent}); err != nil {
		t.Fatal(err)
	}

	for _, sql := range []string{
		"UPDATE accounts SET name = 'Changed'",
		"DELETE FROM accounts",
		"TRUNCATE accounts",
		// GENERATED ALWAYS rejects IDs set by hand, unless the insert adds
		// OVERRIDING SYSTEM VALUE.
		"INSERT INTO accounts (id, name, type) VALUES (999, 'Chosen ID', 'current')",
	} {
		_, err := pool.Exec(t.Context(), sql)
		var pgErr *pgconn.PgError
		// 42501 is insufficient_privilege. 428C9 means an ID was set by hand.
		if !errors.As(err, &pgErr) || (pgErr.Code != "42501" && pgErr.Code != "428C9") {
			t.Errorf("%s: error = %v, want it to be refused", sql, err)
		}
	}
}
