package imports

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/danbentall04/personal-finance/internal/bankcsv"
	"github.com/danbentall04/personal-finance/internal/ledger"
	"github.com/danbentall04/personal-finance/internal/postgres"
)

// preview previews data and fails the test if it can't.
func (f fixture) preview(t *testing.T, data []byte) Preview {
	t.Helper()
	p, err := f.importer.Preview(t.Context(), f.accountID, "synthetic", data)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// confirm previews data, then confirms it with that preview's ID.
func (f fixture) confirm(t *testing.T, data []byte) Result {
	t.Helper()
	result, err := f.importer.Confirm(t.Context(), f.accountID, "synthetic", data, f.preview(t, data).ID)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// counts returns the number of rows in each table that imports write to.
func counts(t *testing.T, pool *pgxpool.Pool) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, table := range []string{"imports", "source_records", "transactions", "transaction_sources"} {
		var n int
		if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		out[table] = n
	}
	return out
}

func wantNothingSaved(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	for table, n := range counts(t, pool) {
		if n != 0 {
			t.Errorf("%s has %d rows, want none", table, n)
		}
	}
}

// fileOn returns a valid file with one transaction on the given date.
func fileOn(date, description string) []byte {
	return []byte(header + date + "," + description + ",-1.00,0.00,00000000\n")
}

func TestConfirmSavesRows(t *testing.T) {
	t.Parallel()
	f := setup(t)
	data := validFile(t)
	result := f.confirm(t, data)

	imp := result.Import
	if !result.Created || imp.ID == 0 || imp.RowCount != 4 || imp.AccountID != f.accountID {
		t.Fatalf("result = %+v", result)
	}
	if imp.FirstDate.String() != "2026-01-05" || imp.LastDate.String() != "2026-01-06" {
		t.Errorf("dates %s to %s", imp.FirstDate, imp.LastDate)
	}
	wantHeader := []string{"Date", "Description", "Amount", "Balance"}
	if !slices.Equal(imp.Header, wantHeader) {
		t.Errorf("header = %q, want %q without the account number", imp.Header, wantHeader)
	}

	// Read back what was saved, as the app.
	rows, err := f.app.Query(t.Context(), `
		SELECT sr.line, sr.cells, t.date, t.description, t.amount_pence, t.currency
		FROM source_records sr
		JOIN transaction_sources ts ON ts.source_record_id = sr.id
		JOIN transactions t ON t.id = ts.transaction_id
		WHERE sr.import_id = $1 AND t.account_id = $2
		ORDER BY sr.line`, imp.ID, f.accountID)
	if err != nil {
		t.Fatal(err)
	}
	type saved struct {
		line        int
		cells       []string
		date        string
		description string
		amount      int64
		currency    string
	}
	var got []saved
	for rows.Next() {
		var s saved
		var date pgtype.Date
		if err := rows.Scan(&s.line, &s.cells, &date, &s.description, &s.amount, &s.currency); err != nil {
			t.Fatal(err)
		}
		d, err := postgres.FromDate(date)
		if err != nil {
			t.Fatal(err)
		}
		s.date = d.String()
		got = append(got, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	want := []saved{
		{2, []string{"05/01/2026", "EXAMPLE EMPLOYER", "2500.00", "3000.00"}, "2026-01-05", "EXAMPLE EMPLOYER", 250000, "GBP"},
		{3, []string{"06/01/2026", "EXAMPLE SHOP, TOWN", "-12.50", "2987.50"}, "2026-01-06", "EXAMPLE SHOP, TOWN", -1250, "GBP"},
		// Both identical café purchases are genuine, so both are saved.
		{4, []string{"06/01/2026", "EXAMPLE CAFE", "-3.00", "2984.50"}, "2026-01-06", "EXAMPLE CAFE", -300, "GBP"},
		{5, []string{"06/01/2026", "EXAMPLE CAFE", "-3.00", "2981.50"}, "2026-01-06", "EXAMPLE CAFE", -300, "GBP"},
	}
	if len(got) != len(want) {
		t.Fatalf("saved %d rows, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		g, w := got[i], want[i]
		if g.line != w.line || !slices.Equal(g.cells, w.cells) || g.date != w.date ||
			g.description != w.description || g.amount != w.amount || g.currency != w.currency {
			t.Errorf("row %d = %+v, want %+v", i, g, w)
		}
		if len(g.cells) != len(imp.Header) {
			t.Errorf("row %d has %d cells for %d headings", i, len(g.cells), len(imp.Header))
		}
	}

	// The account number is never saved anywhere.
	var found bool
	err = f.app.QueryRow(t.Context(), `
		SELECT EXISTS (SELECT 1 FROM source_records WHERE '00000000' = ANY (cells))
		    OR EXISTS (SELECT 1 FROM imports WHERE 'Account Number' = ANY (header))`).Scan(&found)
	if err != nil || found {
		t.Errorf("account number saved = %v, %v", found, err)
	}

	if c := counts(t, f.app); c["transactions"] != 4 || c["transaction_sources"] != 4 {
		t.Errorf("counts = %v", c)
	}
}

func TestConfirmTwiceReturnsSameImport(t *testing.T) {
	t.Parallel()
	f := setup(t)
	data := validFile(t)
	first := f.confirm(t, data)
	// The second preview says it's already imported, and has a new ID.
	second := f.confirm(t, data)

	if second.Created || second.Import.ID != first.Import.ID {
		t.Errorf("second confirm = %+v, want the existing import %d", second, first.Import.ID)
	}
	if !slices.Equal(second.Import.Header, first.Import.Header) || second.Import.RowCount != 4 {
		t.Errorf("existing import = %+v", second.Import)
	}
	// The old preview ID returns the existing import too.
	again, err := f.importer.Confirm(t.Context(), f.accountID, "synthetic", data, "an old preview ID")
	if err != nil || again.Created || again.Import.ID != first.Import.ID {
		t.Errorf("confirm with old ID = %+v, %v", again, err)
	}
	if c := counts(t, f.app); c["imports"] != 1 || c["transactions"] != 4 {
		t.Errorf("counts = %v", c)
	}
}

func TestConfirmFailureSavesNothing(t *testing.T) {
	t.Parallel()
	for _, step := range []string{"lock", "import", "rows"} {
		t.Run(step, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			errStep := errors.New("failed on purpose")
			f.importer.failAfter = func(s string) error {
				if s == step {
					return errStep
				}
				return nil
			}

			data := validFile(t)
			_, err := f.importer.Confirm(t.Context(), f.accountID, "synthetic", data, f.preview(t, data).ID)
			if !errors.Is(err, errStep) {
				t.Fatalf("error = %v, want the failure after %s", err, step)
			}
			wantNothingSaved(t, f.app)
		})
	}
}

// A failed statement in the batch must roll back the whole import. Line
// numbers are unique within an import, so a duplicated row breaks the batch
// after the import and earlier rows were added.
func TestConfirmBatchFailureSavesNothing(t *testing.T) {
	t.Parallel()
	f := setup(t)
	p, err := f.importer.prepare(t.Context(), f.accountID, "synthetic", validFile(t))
	if err != nil {
		t.Fatal(err)
	}
	p.preview.Rows = append(p.preview.Rows, p.preview.Rows[0])

	tx, err := f.app.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	_, err = f.importer.save(t.Context(), f.importer.queries.WithTx(tx), p)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.ConstraintName != "source_records_line_unique" {
		t.Fatalf("error = %v, want source_records_line_unique", err)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	wantNothingSaved(t, f.app)
}

func TestConfirmChangedSincePreview(t *testing.T) {
	t.Parallel()

	t.Run("overlapping import saved after the preview", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		data := validFile(t)
		before := f.preview(t, data)
		other := f.confirm(t, fileOn("06/01/2026", "EXAMPLE OTHER"))

		_, err := f.importer.Confirm(t.Context(), f.accountID, "synthetic", data, before.ID)
		var conflict *ConflictError
		if !errors.As(err, &conflict) || conflict.Code != ConflictOverlaps {
			t.Fatalf("error = %v, want %s", err, ConflictOverlaps)
		}
		if p := conflict.Preview; p.Status != StatusOverlaps || p.Existing == nil || p.Existing.ID != other.Import.ID || p.ID == before.ID {
			t.Errorf("new preview = %+v", p)
		}
		if c := counts(t, f.app); c["imports"] != 1 || c["transactions"] != 1 {
			t.Errorf("counts = %v, want only the other import", c)
		}
	})

	t.Run("wrong preview ID", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		data := validFile(t)
		_, err := f.importer.Confirm(t.Context(), f.accountID, "synthetic", data, "not the preview ID")
		var conflict *ConflictError
		if !errors.As(err, &conflict) || conflict.Code != ConflictPreviewChanged {
			t.Fatalf("error = %v, want %s", err, ConflictPreviewChanged)
		}
		if conflict.Preview.ID != f.preview(t, data).ID || conflict.Preview.Status != StatusReady {
			t.Errorf("new preview = %+v", conflict.Preview)
		}
		wantNothingSaved(t, f.app)
	})
}

func TestConfirmErrors(t *testing.T) {
	t.Parallel()
	f := setup(t)

	_, err := f.importer.Confirm(t.Context(), f.accountID, "synthetic", []byte(header+"bad,row,here,0,0\n"), "id")
	var invalid *bankcsv.InvalidFileError
	if !errors.As(err, &invalid) {
		t.Errorf("invalid file: error = %v, want an InvalidFileError", err)
	}
	if _, err := f.importer.Confirm(t.Context(), f.accountID+1000, "synthetic", validFile(t), "id"); !errors.Is(err, ErrAccountNotFound) {
		t.Errorf("unknown account: error = %v", err)
	}
	if _, err := f.importer.Confirm(t.Context(), f.accountID, "unknown", validFile(t), "id"); !errors.Is(err, ErrUnknownProfile) {
		t.Errorf("unknown profile: error = %v", err)
	}
	wantNothingSaved(t, f.app)
}

// pauseFirstCommit makes the first confirmation wait just before it
// commits, so the others start while its transaction is still open. Without
// the account lock, they would then pass the checks and save too. The
// returned channel is closed once the first one is waiting.
func pauseFirstCommit(im *Importer) <-chan struct{} {
	waiting := make(chan struct{})
	var once sync.Once
	im.failAfter = func(step string) error {
		if step == "rows" {
			once.Do(func() {
				close(waiting)
				time.Sleep(300 * time.Millisecond)
			})
		}
		return nil
	}
	return waiting
}

func TestConfirmSameFileAtOnce(t *testing.T) {
	t.Parallel()
	f := setup(t)
	data := validFile(t)
	id := f.preview(t, data).ID

	const n = 4
	results := make([]Result, n)
	errs := make([]error, n)
	waiting := pauseFirstCommit(f.importer)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			results[i], errs[i] = f.importer.Confirm(t.Context(), f.accountID, "synthetic", data, id)
		})
		if i == 0 {
			<-waiting
		}
	}
	wg.Wait()

	created := 0
	for i := range n {
		if errs[i] != nil {
			t.Fatalf("confirm %d: %v", i, errs[i])
		}
		if results[i].Import.ID != results[0].Import.ID {
			t.Errorf("confirm %d gave import %d, want %d", i, results[i].Import.ID, results[0].Import.ID)
		}
		if results[i].Created {
			created++
		}
	}
	if created != 1 {
		t.Errorf("%d confirmations created an import, want 1", created)
	}
	if c := counts(t, f.app); c["imports"] != 1 || c["transactions"] != 4 {
		t.Errorf("counts = %v", c)
	}
}

func TestConfirmOverlappingFilesAtOnce(t *testing.T) {
	t.Parallel()
	f := setup(t)
	files := [][]byte{validFile(t), fileOn("06/01/2026", "EXAMPLE OTHER")}
	ids := []string{f.preview(t, files[0]).ID, f.preview(t, files[1]).ID}

	errs := make([]error, len(files))
	waiting := pauseFirstCommit(f.importer)
	var wg sync.WaitGroup
	for i := range files {
		wg.Go(func() {
			_, errs[i] = f.importer.Confirm(t.Context(), f.accountID, "synthetic", files[i], ids[i])
		})
		if i == 0 {
			<-waiting
		}
	}
	wg.Wait()

	saved, conflicts := 0, 0
	for _, err := range errs {
		var conflict *ConflictError
		switch {
		case err == nil:
			saved++
		case errors.As(err, &conflict) && conflict.Code == ConflictOverlaps:
			conflicts++
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	if saved != 1 || conflicts != 1 || errs[0] != nil {
		t.Errorf("errors = %v, want the first saved and the second to conflict", errs)
	}
	if c := counts(t, f.app); c["imports"] != 1 {
		t.Errorf("counts = %v", c)
	}
}

func TestConfirmLargestFile(t *testing.T) {
	t.Parallel()
	f := setup(t)

	var b strings.Builder
	b.WriteString(header)
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range bankcsv.MaxRows {
		date := start.AddDate(0, 0, i/50).Format("02/01/2006")
		fmt.Fprintf(&b, "%s,EXAMPLE SHOP %d,-%d.%02d,0.00,00000000\n", date, i%7, 1+i%90, i%100)
	}

	began := time.Now()
	result := f.confirm(t, []byte(b.String()))
	elapsed := time.Since(began)
	t.Logf("preview and confirm of %d rows took %s", bankcsv.MaxRows, elapsed)

	if result.Import.RowCount != bankcsv.MaxRows {
		t.Errorf("row count = %d", result.Import.RowCount)
	}
	if c := counts(t, f.app); c["transactions"] != bankcsv.MaxRows || c["transaction_sources"] != bankcsv.MaxRows {
		t.Errorf("counts = %v", c)
	}
	// Generous, so a slow CI runner doesn't fail. It's usually a few seconds.
	if elapsed > 30*time.Second {
		t.Errorf("took %s, want under 30s", elapsed)
	}
}

// Saved rows never change, so the app can't update or delete them.
func TestAppCantChangeImports(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.confirm(t, validFile(t))

	for _, table := range []string{"imports", "source_records", "transactions", "transaction_sources"} {
		for _, sql := range []string{
			"UPDATE " + table + " SET " + firstColumn(table) + " = " + firstColumn(table),
			"DELETE FROM " + table,
			"TRUNCATE " + table,
		} {
			_, err := f.app.Exec(t.Context(), sql)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
				t.Errorf("%s: error = %v, want insufficient_privilege", sql, err)
			}
		}
	}
}

// firstColumn names a column that isn't an identity column, as PostgreSQL
// rejects updates to those before checking permissions.
func firstColumn(table string) string {
	return map[string]string{
		"imports":             "row_count",
		"source_records":      "line",
		"transactions":        "description",
		"transaction_sources": "transaction_id",
	}[table]
}

// Imports into other accounts are separate.
func TestConfirmSameFileInAnotherAccount(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.confirm(t, validFile(t))

	other, err := ledger.New(f.app).CreateAccount(t.Context(), ledger.NewAccount{Name: "Card", Type: ledger.TypeCreditCard})
	if err != nil {
		t.Fatal(err)
	}
	g := fixture{importer: f.importer, app: f.app, migrator: f.migrator, accountID: other.ID}
	if r := g.confirm(t, validFile(t)); !r.Created {
		t.Errorf("result = %+v, want a new import", r)
	}
}
