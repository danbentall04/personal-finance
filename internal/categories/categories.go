// Package categories manages categories. From 2.2 it also works out which
// category each transaction has.
package categories

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/danbentall04/personal-finance/internal/postgres/db"
)

// Category kinds. Savings is its own kind, so money moved to savings isn't
// spending. See decision 0004.
const (
	KindIncome   = "income"
	KindSpending = "spending"
	KindSavings  = "savings"
)

const maxNameLength = 50 // Characters, not bytes. Matches the database check.

// ErrDuplicateName means a category with the same name, ignoring case, already
// exists.
var ErrDuplicateName = errors.New("category name already exists")

// Category is an income, spending or savings category.
type Category struct {
	ID        int64
	Name      string
	Kind      string
	CreatedAt time.Time
}

// NewCategory contains the details needed to create a category.
type NewCategory struct {
	Name string
	Kind string
}

// ValidationError describes invalid input. Its message is safe to show to the
// user.
type ValidationError struct {
	Field  string
	Reason string
}

func (e *ValidationError) Error() string { return e.Field + ": " + e.Reason }

// Categories reads and saves categories.
type Categories struct {
	queries *db.Queries
}

// New returns a Categories that uses the given connection pool.
func New(pool *pgxpool.Pool) *Categories {
	return &Categories{queries: db.New(pool)}
}

// Create checks the details and saves a new category. Invalid details return a
// *ValidationError, and a name that's already used returns ErrDuplicateName.
func (c *Categories) Create(ctx context.Context, input NewCategory) (Category, error) {
	name, err := validate(input)
	if err != nil {
		return Category{}, err
	}
	row, err := c.queries.CreateCategory(ctx, db.CreateCategoryParams{Name: name, Kind: input.Kind})
	if err != nil {
		// The unique index is the only reliable check, as a check before
		// inserting could miss a category created at the same time.
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.ConstraintName == "categories_name_unique" {
			return Category{}, ErrDuplicateName
		}
		return Category{}, fmt.Errorf("create category: %w", err)
	}
	return Category(row), nil
}

// List returns every category, grouped by kind in the order income, spending,
// savings, and sorted by name.
func (c *Categories) List(ctx context.Context) ([]Category, error) {
	rows, err := c.queries.ListCategories(ctx)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	// Not nil, so JSON shows [] when the list is empty.
	list := make([]Category, 0, len(rows))
	for _, row := range rows {
		list = append(list, Category(row))
	}
	return list, nil
}

// validate returns the trimmed name if the input is valid.
func validate(input NewCategory) (string, error) {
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

	switch input.Kind {
	case KindIncome, KindSpending, KindSavings:
		return name, nil
	default:
		return "", &ValidationError{Field: "kind", Reason: "Choose income, spending or savings."}
	}
}
