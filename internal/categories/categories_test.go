package categories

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
		input     NewCategory
		wantName  string
		wantField string
	}{
		{"spending", NewCategory{"Pets", KindSpending}, "Pets", ""},
		{"income", NewCategory{"Interest", KindIncome}, "Interest", ""},
		{"savings", NewCategory{"ISA", KindSavings}, "ISA", ""},
		{"trims spaces", NewCategory{"  Pets \t", KindSpending}, "Pets", ""},
		{"50 characters", NewCategory{strings.Repeat("é", 50), KindSpending}, strings.Repeat("é", 50), ""},
		{"empty name", NewCategory{"", KindSpending}, "", "name"},
		{"only spaces", NewCategory{"   ", KindSpending}, "", "name"},
		{"51 characters", NewCategory{strings.Repeat("é", 51), KindSpending}, "", "name"},
		{"line break", NewCategory{"Pe\nts", KindSpending}, "", "name"},
		{"invalid UTF-8", NewCategory{"Pe\xffts", KindSpending}, "", "name"},
		{"missing kind", NewCategory{"Pets", ""}, "", "kind"},
		{"unknown kind", NewCategory{"Pets", "transfer"}, "", "kind"},
		{"kind is case-sensitive", NewCategory{"Pets", "Spending"}, "", "kind"},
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

func names(list []Category) string {
	var s []string
	for _, c := range list {
		s = append(s, c.Kind+":"+c.Name)
	}
	return strings.Join(s, ",")
}

func TestDefaultCategories(t *testing.T) {
	t.Parallel()
	list, err := New(postgrestest.New(t).App).List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := "income:Income," +
		"spending:Bills,spending:Clothes,spending:Eating out,spending:Groceries,spending:Holiday,spending:Transport," +
		"savings:Savings"
	if got := names(list); got != want {
		t.Errorf("categories = %s\nwant %s", got, want)
	}
	for _, c := range list {
		if c.ID <= 0 || c.CreatedAt.IsZero() {
			t.Errorf("category %+v is missing database values", c)
		}
	}
}

func TestCreateCategory(t *testing.T) {
	t.Parallel()
	c := New(postgrestest.New(t).App)

	created, err := c.Create(t.Context(), NewCategory{" ISA ", KindSavings})
	if err != nil {
		t.Fatal(err)
	}
	if created.ID <= 0 || created.Name != "ISA" || created.Kind != KindSavings {
		t.Errorf("created = %+v, want a saved, trimmed savings category", created)
	}
	if _, err := c.Create(t.Context(), NewCategory{"pets", KindSpending}); err != nil {
		t.Fatal(err)
	}

	list, err := c.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	// Sorted by name within each kind, ignoring case.
	if got := names(list); !strings.Contains(got, "spending:Holiday,spending:pets,spending:Transport") ||
		!strings.HasSuffix(got, "savings:ISA,savings:Savings") {
		t.Errorf("categories = %s, want the new ones sorted within their kinds", got)
	}
}

func TestCreateCategoryRejectsDuplicateNames(t *testing.T) {
	t.Parallel()
	c := New(postgrestest.New(t).App)

	// Different case and kind still count as the same name.
	for _, input := range []NewCategory{{"Groceries", KindSpending}, {"groceries", KindSpending}, {" GROCERIES ", KindIncome}} {
		if _, err := c.Create(t.Context(), input); !errors.Is(err, ErrDuplicateName) {
			t.Errorf("Create(%+v) error = %v, want ErrDuplicateName", input, err)
		}
	}
	var invalid *ValidationError
	if _, err := c.Create(t.Context(), NewCategory{"", KindSpending}); !errors.As(err, &invalid) {
		t.Errorf("Create with no name: error = %v, want a ValidationError", err)
	}
}

// The database must reject invalid categories even if the Go validation is
// skipped or has a bug.
func TestDatabaseRejectsInvalidCategories(t *testing.T) {
	t.Parallel()
	pool := postgrestest.New(t).App

	tests := []struct {
		name, kind, constraint string
	}{
		{"", KindSpending, "categories_name_valid"},
		{" untrimmed", KindSpending, "categories_name_valid"},
		{strings.Repeat("a", 51), KindSpending, "categories_name_valid"},
		{"Pets", "transfer", "categories_kind_valid"},
		{"Pets", "Spending", "categories_kind_valid"},
		{"TRANSPORT", KindSpending, "categories_name_unique"},
	}
	for _, tt := range tests {
		_, err := pool.Exec(t.Context(), "INSERT INTO categories (name, kind) VALUES ($1, $2)", tt.name, tt.kind)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.ConstraintName != tt.constraint {
			t.Errorf("insert %q, %q: error = %v, want constraint %s", tt.name, tt.kind, err, tt.constraint)
		}
	}
}

func TestAppCantChangeCategories(t *testing.T) {
	t.Parallel()
	pool := postgrestest.New(t).App

	for _, sql := range []string{
		"UPDATE categories SET name = 'Changed'",
		"DELETE FROM categories",
		"TRUNCATE categories",
		"INSERT INTO categories (id, name, kind) VALUES (999, 'Chosen ID', 'spending')",
	} {
		_, err := pool.Exec(t.Context(), sql)
		var pgErr *pgconn.PgError
		// 42501 is insufficient_privilege. 428C9 means an ID was set by hand.
		if !errors.As(err, &pgErr) || (pgErr.Code != "42501" && pgErr.Code != "428C9") {
			t.Errorf("%s: error = %v, want it to be refused", sql, err)
		}
	}
}
