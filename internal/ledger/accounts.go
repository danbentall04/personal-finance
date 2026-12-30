// Package ledger manages accounts and, from 1.5, their transactions.
package ledger

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/danbentall04/personal-finance/internal/postgres/db"
)

// Account types. Savings accounts without statements aren't accounts: money
// moved to them uses a savings category. See decision 0004.
const (
	TypeCurrent    = "current"
	TypeCreditCard = "credit_card"
)

const maxNameLength = 100 // Characters, not bytes. Matches the database check.

// Account is one of the user's bank accounts.
type Account struct {
	ID        int64
	Name      string
	Type      string
	Currency  string
	CreatedAt time.Time
}

// NewAccount contains the details needed to create an account.
type NewAccount struct {
	Name string
	Type string
}

// ValidationError describes invalid input. Its message is safe to show to the
// user.
type ValidationError struct {
	Field  string
	Reason string
}

func (e *ValidationError) Error() string { return e.Field + ": " + e.Reason }

// Ledger reads and saves accounts.
type Ledger struct {
	queries *db.Queries
}

// New returns a Ledger that uses the given connection pool.
func New(pool *pgxpool.Pool) *Ledger {
	return &Ledger{queries: db.New(pool)}
}

// CreateAccount checks the details and saves a new account. Invalid details
// return a *ValidationError.
func (l *Ledger) CreateAccount(ctx context.Context, input NewAccount) (Account, error) {
	name, err := validate(input)
	if err != nil {
		return Account{}, err
	}
	row, err := l.queries.CreateAccount(ctx, db.CreateAccountParams{Name: name, Type: input.Type})
	if err != nil {
		return Account{}, fmt.Errorf("create account: %w", err)
	}
	return Account(row), nil
}

// ListAccounts returns all accounts, sorted by name.
func (l *Ledger) ListAccounts(ctx context.Context) ([]Account, error) {
	rows, err := l.queries.ListAccounts(ctx)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	// Create an empty slice rather than nil, so JSON shows [] when there are no
	// accounts.
	accounts := make([]Account, 0, len(rows))
	for _, row := range rows {
		// The two struct types have the same fields, so Go can convert between
		// them directly.
		accounts = append(accounts, Account(row))
	}
	return accounts, nil
}

// validate returns the trimmed name if the input is valid.
func validate(input NewAccount) (string, error) {
	name := strings.TrimSpace(input.Name)
	switch {
	case !utf8.ValidString(name):
		return "", &ValidationError{Field: "name", Reason: "Name must be valid text."}
	case name == "":
		return "", &ValidationError{Field: "name", Reason: "Enter a name."}
	case utf8.RuneCountInString(name) > maxNameLength:
		return "", &ValidationError{Field: "name", Reason: fmt.Sprintf("Name must be %d characters or fewer.", maxNameLength)}
	case strings.ContainsFunc(name, unicode.IsControl):
		return "", &ValidationError{Field: "name", Reason: "Name can't contain control characters, such as line breaks."}
	}

	if input.Type != TypeCurrent && input.Type != TypeCreditCard {
		return "", &ValidationError{Field: "type", Reason: "Choose current or credit card."}
	}
	return name, nil
}
