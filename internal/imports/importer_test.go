package imports

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/danbentall04/personal-finance/internal/bankcsv"
	"github.com/danbentall04/personal-finance/internal/ledger"
	"github.com/danbentall04/personal-finance/internal/postgres/postgrestest"
)

const header = "Date,Description,Amount,Balance,Account Number\n"

func validFile(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "bankcsv", "testdata", "synthetic", "valid.csv"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

type fixture struct {
	importer  *Importer
	app       *pgxpool.Pool
	migrator  *pgxpool.Pool
	accountID int64
}

// setup creates a test database with one account. Tests use the app's
// limited permissions. addImport uses the migrator, to add an import with
// chosen dates and no rows.
func setup(t *testing.T) fixture {
	t.Helper()
	pg := postgrestest.New(t)
	account, err := ledger.New(pg.App).CreateAccount(t.Context(), ledger.NewAccount{Name: "Everyday", Type: ledger.TypeCurrent})
	if err != nil {
		t.Fatal(err)
	}
	return fixture{importer: NewImporter(pg.App, slog.New(slog.DiscardHandler)), app: pg.App, migrator: pg.Migrator, accountID: account.ID}
}

// addImport saves an earlier import directly.
func (f fixture) addImport(t *testing.T, data []byte, first, last string) int64 {
	t.Helper()
	hash := sha256.Sum256(data)
	var id int64
	err := f.migrator.QueryRow(t.Context(), `
		INSERT INTO imports (account_id, profile, profile_version, file_hash, header, first_date, last_date, row_count)
		VALUES ($1, 'synthetic', 1, $2, '{Date}', $3, $4, 1)
		RETURNING id`, f.accountID, hash[:], first, last).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestPreviewReady(t *testing.T) {
	t.Parallel()
	f := setup(t)
	p, err := f.importer.Preview(t.Context(), f.accountID, "synthetic", validFile(t))
	if err != nil {
		t.Fatal(err)
	}

	if p.Status != StatusReady || p.Existing != nil {
		t.Errorf("status = %s, existing = %v; want ready", p.Status, p.Existing)
	}
	if len(p.Rows) != 4 || p.Profile != "synthetic" || p.ProfileVersion != 1 || p.AccountID != f.accountID {
		t.Errorf("preview = %+v", p)
	}
	// 2500.00 in, and 12.50 + 3.00 + 3.00 out.
	if p.MoneyIn != 250000 || p.MoneyOut != -1850 {
		t.Errorf("money in %s, out %s; want 2500.00 and -18.50", p.MoneyIn, p.MoneyOut)
	}
	if p.FirstDate.String() != "2026-01-05" || p.LastDate.String() != "2026-01-06" {
		t.Errorf("dates %s to %s", p.FirstDate, p.LastDate)
	}
	if want := sha256.Sum256(validFile(t)); p.FileHash != hex.EncodeToString(want[:]) {
		t.Errorf("file hash = %s", p.FileHash)
	}
	if len(p.ID) != 64 {
		t.Errorf("preview ID = %q, want 64 hex characters", p.ID)
	}
}

func TestPreviewAlreadyImported(t *testing.T) {
	t.Parallel()
	f := setup(t)
	id := f.addImport(t, validFile(t), "2026-01-05", "2026-01-06")

	p, err := f.importer.Preview(t.Context(), f.accountID, "synthetic", validFile(t))
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != StatusAlreadyImported || p.Existing == nil || p.Existing.ID != id {
		t.Errorf("status = %s, existing = %+v; want already imported as %d", p.Status, p.Existing, id)
	}
}

func TestPreviewOverlaps(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, first, last string
		want              Status
	}{
		{"same dates", "2026-01-05", "2026-01-06", StatusOverlaps},
		{"ends on the first date", "2026-01-01", "2026-01-05", StatusOverlaps},
		{"starts on the last date", "2026-01-06", "2026-01-31", StatusOverlaps},
		{"covers the whole file", "2025-12-01", "2026-02-01", StatusOverlaps},
		{"ends the day before", "2026-01-01", "2026-01-04", StatusReady},
		{"starts the day after", "2026-01-07", "2026-01-31", StatusReady},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			// A different file, so it isn't the same import.
			f.addImport(t, []byte("a different file"), tt.first, tt.last)

			p, err := f.importer.Preview(t.Context(), f.accountID, "synthetic", validFile(t))
			if err != nil {
				t.Fatal(err)
			}
			if p.Status != tt.want {
				t.Errorf("status = %s, want %s", p.Status, tt.want)
			}
			if (p.Existing != nil) != (tt.want == StatusOverlaps) {
				t.Errorf("existing = %+v", p.Existing)
			}
		})
	}
}

// Imports into other accounts don't count.
func TestPreviewIgnoresOtherAccounts(t *testing.T) {
	t.Parallel()
	f := setup(t)
	other, err := ledger.New(f.migrator).CreateAccount(t.Context(), ledger.NewAccount{Name: "Card", Type: ledger.TypeCreditCard})
	if err != nil {
		t.Fatal(err)
	}
	(fixture{migrator: f.migrator, accountID: other.ID}).addImport(t, validFile(t), "2026-01-05", "2026-01-06")

	p, err := f.importer.Preview(t.Context(), f.accountID, "synthetic", validFile(t))
	if err != nil || p.Status != StatusReady {
		t.Errorf("Preview() = %s, %v; want ready", p.Status, err)
	}
}

func TestPreviewErrors(t *testing.T) {
	t.Parallel()
	f := setup(t)

	tests := []struct {
		name      string
		accountID int64
		profile   string
		data      []byte
		want      error
	}{
		{"unknown account", f.accountID + 1000, "synthetic", validFile(t), ErrAccountNotFound},
		{"unknown profile", f.accountID, "unknown", validFile(t), ErrUnknownProfile},
		{"header only", f.accountID, "synthetic", []byte(header), ErrNoTransactions},
	}
	for _, tt := range tests {
		_, err := f.importer.Preview(t.Context(), tt.accountID, tt.profile, tt.data)
		if !errors.Is(err, tt.want) {
			t.Errorf("%s: error = %v, want %v", tt.name, err, tt.want)
		}
	}

	_, err := f.importer.Preview(t.Context(), f.accountID, "synthetic", []byte(header+"bad,row,here,0,0\n"))
	var invalid *bankcsv.InvalidFileError
	if !errors.As(err, &invalid) {
		t.Errorf("invalid file: error = %v, want an InvalidFileError", err)
	}
}

func TestPreviewIDChangesWithResults(t *testing.T) {
	t.Parallel()
	f := setup(t)
	data := validFile(t)

	first, err := f.importer.Preview(t.Context(), f.accountID, "synthetic", data)
	if err != nil {
		t.Fatal(err)
	}
	again, err := f.importer.Preview(t.Context(), f.accountID, "synthetic", data)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != again.ID {
		t.Error("the same preview gave different IDs")
	}

	// An overlapping import added after the preview changes the result.
	f.addImport(t, []byte("another file"), "2026-01-06", "2026-01-06")
	later, err := f.importer.Preview(t.Context(), f.accountID, "synthetic", data)
	if err != nil {
		t.Fatal(err)
	}
	if later.ID == first.ID {
		t.Error("the preview ID didn't change when the result changed")
	}

	// A file that differs only in a column that isn't stored still has a
	// different hash, so its ID differs too.
	changed := []byte(strings.Replace(string(data), "00000000", "00000001", 1))
	other, err := f.importer.Preview(t.Context(), f.accountID, "synthetic", changed)
	if err != nil {
		t.Fatal(err)
	}
	if other.FileHash == later.FileHash || other.ID == later.ID {
		t.Error("a different file gave the same hash or preview ID")
	}
}
