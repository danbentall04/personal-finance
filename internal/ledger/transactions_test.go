// This is an external test package (ledger_test), so it can save data with
// the real importer. The imports package imports ledger, so a test inside
// package ledger couldn't import it back.
package ledger_test

import (
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/danbentall04/personal-finance/internal/imports"
	"github.com/danbentall04/personal-finance/internal/ledger"
	"github.com/danbentall04/personal-finance/internal/postgres/postgrestest"
)

const csvHeader = "Date,Description,Amount,Balance,Account Number\n"

type fixture struct {
	pool     *pgxpool.Pool
	ledger   *ledger.Ledger
	importer *imports.Importer
}

func setup(t *testing.T) fixture {
	t.Helper()
	pool := postgrestest.New(t).App
	return fixture{
		pool:     pool,
		ledger:   ledger.New(pool),
		importer: imports.NewImporter(pool, slog.New(slog.DiscardHandler)),
	}
}

func (f fixture) account(t *testing.T, name string) int64 {
	t.Helper()
	a, err := f.ledger.CreateAccount(t.Context(), ledger.NewAccount{Name: name, Type: ledger.TypeCurrent})
	if err != nil {
		t.Fatal(err)
	}
	return a.ID
}

// importRows saves a synthetic file with one row per date, in the given order,
// and returns the import ID.
func (f fixture) importRows(t *testing.T, accountID int64, dates ...string) int64 {
	t.Helper()
	var b strings.Builder
	b.WriteString(csvHeader)
	for i, d := range dates {
		fmt.Fprintf(&b, "%s,EXAMPLE SHOP %d,-%d.00,0.00,00000000\n", d, i, i+1)
	}
	data := []byte(b.String())
	p, err := f.importer.Preview(t.Context(), accountID, "synthetic", data)
	if err != nil {
		t.Fatal(err)
	}
	r, err := f.importer.Confirm(t.Context(), accountID, "synthetic", data, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	return r.Import.ID
}

// all walks every page, failing the test if a page is the wrong size.
func (f fixture) all(t *testing.T, filter ledger.Filter, limit int) []ledger.Transaction {
	t.Helper()
	var out []ledger.Transaction
	var cursor ledger.Cursor
	for {
		page, err := f.ledger.ListTransactions(t.Context(), filter, cursor, limit)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Transactions) > limit || (!page.Next.IsZero() && len(page.Transactions) != limit) {
			t.Fatalf("page of %d with next %q, limit %d", len(page.Transactions), page.Next, limit)
		}
		out = append(out, page.Transactions...)
		if page.Next.IsZero() {
			return out
		}
		cursor = page.Next
	}
}

func ids(list []ledger.Transaction) []int64 {
	out := make([]int64, len(list))
	for i, t := range list {
		out[i] = t.ID
	}
	return out
}

// checkOrder checks the list is sorted by date and then ID, newest first.
func checkOrder(t *testing.T, list []ledger.Transaction) {
	t.Helper()
	for i := 1; i < len(list); i++ {
		a, b := list[i-1], list[i]
		if a.Date.Before(b.Date) || (a.Date == b.Date && a.ID < b.ID) {
			t.Errorf("transaction %d (%s, %d) is before %d (%s, %d)", i-1, a.Date, a.ID, i, b.Date, b.ID)
		}
	}
}

func TestParseCursor(t *testing.T) {
	c, err := ledger.ParseCursor("2026-01-06_42")
	if err != nil || c.Date.String() != "2026-01-06" || c.ID != 42 || c.String() != "2026-01-06_42" {
		t.Errorf("ParseCursor = %+v, %v", c, err)
	}
	for _, bad := range []string{
		"", "_", "2026-01-06", "2026-01-06_", "_42", "2026-1-6_42", "2026-01-06_+42", "2026-01-06_042",
		"2026-01-06_0", "2026-01-06_-1", "2026-02-30_42", "06/01/2026_42", "2026-01-06_42_1",
		"2026-01-06_9223372036854775808", " 2026-01-06_42",
	} {
		if _, err := ledger.ParseCursor(bad); !errors.Is(err, ledger.ErrInvalidCursor) {
			t.Errorf("ParseCursor(%q) error = %v, want ErrInvalidCursor", bad, err)
		}
	}
	if (ledger.Cursor{}).String() != "" {
		t.Error("the first page's cursor isn't empty")
	}
}

// Several transactions share each date, and pages split them.
func TestListTransactionsPages(t *testing.T) {
	t.Parallel()
	f := setup(t)
	account := f.account(t, "Everyday")
	f.importRows(t, account,
		"01/02/2026", "02/02/2026", "02/02/2026", "02/02/2026", "03/02/2026", "02/02/2026", "01/02/2026")

	full := f.all(t, ledger.Filter{}, ledger.PageSize)
	if len(full) != 7 {
		t.Fatalf("got %d transactions, want 7", len(full))
	}
	checkOrder(t, full)

	for _, limit := range []int{1, 2, 3, 4, 7} {
		if got := ids(f.all(t, ledger.Filter{}, limit)); !slices.Equal(got, ids(full)) {
			t.Errorf("limit %d gave %v, want %v", limit, got, ids(full))
		}
	}

	// A full last page has no next page.
	page, err := f.ledger.ListTransactions(t.Context(), ledger.Filter{}, ledger.Cursor{}, 7)
	if err != nil || len(page.Transactions) != 7 || !page.Next.IsZero() {
		t.Errorf("page = %d transactions, next %q, %v", len(page.Transactions), page.Next, err)
	}

	for _, limit := range []int{0, -1, ledger.PageSize + 1} {
		if _, err := f.ledger.ListTransactions(t.Context(), ledger.Filter{}, ledger.Cursor{}, limit); err == nil {
			t.Errorf("limit %d was accepted", limit)
		}
	}
}

// New imports between page requests don't repeat or skip transactions.
func TestListTransactionsImportBetweenPages(t *testing.T) {
	t.Parallel()
	f := setup(t)
	account := f.account(t, "Everyday")
	// Pages of 2 split 11 February's three transactions across two pages.
	f.importRows(t, account, "10/02/2026", "11/02/2026", "11/02/2026", "11/02/2026", "12/02/2026")
	before := f.all(t, ledger.Filter{}, ledger.PageSize)

	first, err := f.ledger.ListTransactions(t.Context(), ledger.Filter{}, ledger.Cursor{}, 2)
	if err != nil {
		t.Fatal(err)
	}
	// Later dates and higher IDs: they belong before the first page, so they
	// don't move the later pages.
	f.importRows(t, account, "01/03/2026", "02/03/2026")

	second, err := f.ledger.ListTransactions(t.Context(), ledger.Filter{}, first.Next, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := ids(second.Transactions), ids(before[2:4]); !slices.Equal(got, want) {
		t.Errorf("second page = %v, want %v", got, want)
	}

	// Earlier dates: they appear in their place, after the existing rows.
	f.importRows(t, account, "01/01/2026", "02/01/2026")
	var rest []ledger.Transaction
	for cursor := second.Next; !cursor.IsZero(); {
		page, err := f.ledger.ListTransactions(t.Context(), ledger.Filter{}, cursor, 2)
		if err != nil {
			t.Fatal(err)
		}
		rest = append(rest, page.Transactions...)
		cursor = page.Next
	}
	if len(rest) != 3 || rest[0].ID != before[4].ID || rest[1].Date.String() != "2026-01-02" || rest[2].Date.String() != "2026-01-01" {
		t.Errorf("remaining pages = %+v", rest)
	}

	seen := ids(slices.Concat(first.Transactions, second.Transactions, rest))
	slices.Sort(seen)
	if len(slices.Compact(seen)) != 7 {
		t.Errorf("transactions repeated or skipped: %v", seen)
	}
}

func TestListTransactionsFilters(t *testing.T) {
	t.Parallel()
	f := setup(t)
	everyday, card := f.account(t, "Everyday"), f.account(t, "Card")
	jan := f.importRows(t, everyday, "05/01/2026", "06/01/2026")
	feb := f.importRows(t, everyday, "05/02/2026")
	cardImport := f.importRows(t, card, "05/01/2026", "07/01/2026", "08/01/2026")

	tests := []struct {
		name   string
		filter ledger.Filter
		want   int
	}{
		{"all", ledger.Filter{}, 6},
		{"account", ledger.Filter{AccountID: everyday}, 3},
		{"other account", ledger.Filter{AccountID: card}, 3},
		{"import", ledger.Filter{ImportID: jan}, 2},
		{"other import", ledger.Filter{ImportID: feb}, 1},
		{"account and its import", ledger.Filter{AccountID: card, ImportID: cardImport}, 3},
		{"account and another account's import", ledger.Filter{AccountID: everyday, ImportID: cardImport}, 0},
		{"unknown account", ledger.Filter{AccountID: 999999}, 0},
		{"unknown import", ledger.Filter{ImportID: 999999}, 0},
	}
	for _, tt := range tests {
		got := f.all(t, tt.filter, 2)
		if len(got) != tt.want {
			t.Errorf("%s: got %d transactions, want %d", tt.name, len(got), tt.want)
		}
		checkOrder(t, got)
		for _, tx := range got {
			if tt.filter.AccountID != 0 && tx.AccountID != tt.filter.AccountID {
				t.Errorf("%s: transaction %d is in account %d", tt.name, tx.ID, tx.AccountID)
			}
		}
	}
}

// Every transaction leads back to its saved row, which doesn't include the
// account number.
func TestGetTransactionSources(t *testing.T) {
	t.Parallel()
	f := setup(t)
	account := f.account(t, "Everyday")
	importID := f.importRows(t, account, "05/01/2026", "06/01/2026", "06/01/2026")

	for _, tx := range f.all(t, ledger.Filter{}, ledger.PageSize) {
		d, err := f.ledger.GetTransaction(t.Context(), tx.ID)
		if err != nil {
			t.Fatal(err)
		}
		if d.Transaction != tx {
			t.Errorf("details = %+v, want %+v", d.Transaction, tx)
		}
		if len(d.Sources) != 1 {
			t.Fatalf("transaction %d has %d sources, want 1", tx.ID, len(d.Sources))
		}
		s := d.Sources[0]
		if s.ImportID != importID || s.Line < 2 || s.ImportedAt.IsZero() {
			t.Errorf("source = %+v", s)
		}
		if want := []string{"Date", "Description", "Amount", "Balance"}; !slices.Equal(s.Header, want) {
			t.Errorf("header = %q, want %q", s.Header, want)
		}
		if len(s.Cells) != len(s.Header) || slices.Contains(s.Cells, "00000000") {
			t.Errorf("cells = %q", s.Cells)
		}
		// The saved cells match the transaction.
		if s.Cells[1] != tx.Description || s.Cells[0] != fmt.Sprintf("%02d/%02d/%d", tx.Date.Day(), tx.Date.Month(), tx.Date.Year()) {
			t.Errorf("cells %q don't match %+v", s.Cells, tx)
		}
	}

	if _, err := f.ledger.GetTransaction(t.Context(), 999999); !errors.Is(err, ledger.ErrTransactionNotFound) {
		t.Errorf("unknown transaction: error = %v", err)
	}
}
