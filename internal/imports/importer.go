// Package imports previews and saves statement files. See "CSV import" in
// docs/design.md.
package imports

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/danbentall04/personal-finance/internal/bankcsv"
	"github.com/danbentall04/personal-finance/internal/civil"
	"github.com/danbentall04/personal-finance/internal/money"
	"github.com/danbentall04/personal-finance/internal/postgres"
	"github.com/danbentall04/personal-finance/internal/postgres/db"
)

// Errors for requests that can't be previewed or confirmed. Invalid files
// return a *bankcsv.InvalidFileError instead, and results that changed since
// the preview return a *ConflictError.
var (
	ErrAccountNotFound = errors.New("account not found")
	ErrUnknownProfile  = errors.New("unknown profile")
	ErrNoTransactions  = errors.New("the file has no transactions")
	ErrImportNotFound  = errors.New("import not found")
)

// Status says whether a previewed file can be imported.
type Status string

const (
	// StatusReady means the file can be imported.
	StatusReady Status = "ready"
	// StatusAlreadyImported means this exact file was already imported into
	// the account. Confirming it returns the existing import.
	StatusAlreadyImported Status = "already_imported"
	// StatusOverlaps means a different file for the account covers some of
	// the same dates. Until slice 3 adds duplicate matching, it can't be
	// imported.
	StatusOverlaps Status = "overlaps"
)

// ExistingImport is a saved import related to the previewed file.
type ExistingImport struct {
	ID         int64
	FirstDate  civil.Date
	LastDate   civil.Date
	ImportedAt time.Time
}

// Preview describes what importing a file would do. Nothing is saved.
type Preview struct {
	// ID identifies these exact results. Confirm compares it to catch
	// anything that changed since the preview. It's not a security check.
	ID             string
	AccountID      int64
	Profile        string
	ProfileVersion int
	// FileHash is the hex SHA-256 of the file's exact bytes.
	FileHash string
	Status   Status
	// Existing is the matching or overlapping import. It's nil when Status
	// is StatusReady.
	Existing *ExistingImport

	// MoneyIn is the total of positive amounts. MoneyOut is the total of
	// negative amounts, so it's negative, like the transactions themselves.
	MoneyIn   money.Pence
	MoneyOut  money.Pence
	FirstDate civil.Date
	LastDate  civil.Date
	Rows      []bankcsv.Row
}

// Import is a saved file.
type Import struct {
	ID             int64
	AccountID      int64
	Profile        string
	ProfileVersion int
	FileHash       string
	// Header is the stored column headings, without excluded columns.
	Header     []string
	FirstDate  civil.Date
	LastDate   civil.Date
	RowCount   int
	ImportedAt time.Time
}

// Result is the outcome of a confirmed import.
type Result struct {
	Import Import
	// Created is false if the file had already been imported, in which case
	// Import is the earlier import and nothing was saved.
	Created bool
}

// Conflict says why a confirmation no longer matches its preview.
type Conflict string

const (
	// ConflictOverlaps means a different file for the account now covers
	// some of the same dates.
	ConflictOverlaps Conflict = "import_overlaps"
	// ConflictPreviewChanged means the results differ from the preview the
	// user confirmed, or the preview ID is wrong.
	ConflictPreviewChanged Conflict = "preview_changed"
)

// ConflictError is returned by Confirm when the file can't be saved as
// previewed. Preview holds the new results. Nothing was saved.
type ConflictError struct {
	Code    Conflict
	Preview Preview
}

func (e *ConflictError) Error() string { return "import conflict: " + string(e.Code) }

// Importer previews and saves imports.
type Importer struct {
	pool    *pgxpool.Pool
	queries *db.Queries
	logger  *slog.Logger

	// failAfter lets tests make Confirm fail after each step, to check that
	// nothing is saved. It's nil outside tests.
	failAfter func(step string) error
}

// NewImporter returns an Importer that uses the given connection pool.
func NewImporter(pool *pgxpool.Pool, logger *slog.Logger) *Importer {
	return &Importer{pool: pool, queries: db.New(pool), logger: logger}
}

// prepared is a parsed file with its totals, before it's compared with saved
// imports.
type prepared struct {
	file     *bankcsv.File
	fileHash []byte
	// preview has everything except the status, existing import and ID.
	preview Preview
}

// Preview checks a file for an account without saving anything.
func (im *Importer) Preview(ctx context.Context, accountID int64, profileName string, data []byte) (Preview, error) {
	p, err := im.prepare(ctx, accountID, profileName, data)
	if err != nil {
		return Preview{}, err
	}
	return compare(ctx, im.queries, p)
}

// Confirm saves a file, if it gives the same results as the preview with the
// given ID. Saving the same file again returns the existing import. If
// anything fails, nothing is saved.
func (im *Importer) Confirm(ctx context.Context, accountID int64, profileName string, data []byte, previewID string) (Result, error) {
	start := time.Now()

	// Parse before starting the transaction, so the account's lock isn't
	// held while the file is checked.
	p, err := im.prepare(ctx, accountID, profileName, data)
	if err != nil {
		return Result{}, err
	}

	tx, err := im.pool.Begin(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("begin: %w", err)
	}
	// Rollback does nothing after a successful Commit, so it's safe to defer.
	defer tx.Rollback(ctx)
	q := im.queries.WithTx(tx)

	// Imports for one account are confirmed one at a time, so two requests
	// can't both pass the checks below and then both save.
	if err := q.LockAccount(ctx, accountID); err != nil {
		return Result{}, fmt.Errorf("lock account: %w", err)
	}
	if err := im.step("lock"); err != nil {
		return Result{}, err
	}

	preview, err := compare(ctx, q, p)
	if err != nil {
		return Result{}, err
	}
	switch {
	case preview.Status == StatusAlreadyImported:
		existing, err := getImport(ctx, q, preview.Existing.ID)
		if err != nil {
			return Result{}, err
		}
		return Result{Import: existing}, nil
	case preview.Status == StatusOverlaps:
		return Result{}, &ConflictError{Code: ConflictOverlaps, Preview: preview}
	case preview.ID != previewID:
		return Result{}, &ConflictError{Code: ConflictPreviewChanged, Preview: preview}
	}

	saved, err := im.save(ctx, q, p)
	if err != nil {
		return Result{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Result{}, fmt.Errorf("commit: %w", err)
	}

	// Never log values from the file.
	im.logger.InfoContext(ctx, "import saved",
		slog.Int64("import_id", saved.ID),
		slog.Int("rows", saved.RowCount),
		slog.Duration("duration", time.Since(start)))
	return Result{Import: saved, Created: true}, nil
}

// save adds the import and its rows inside the caller's transaction.
func (im *Importer) save(ctx context.Context, q *db.Queries, p prepared) (Import, error) {
	pv := p.preview
	created, err := q.CreateImport(ctx, db.CreateImportParams{
		AccountID:      pv.AccountID,
		Profile:        pv.Profile,
		ProfileVersion: int32(pv.ProfileVersion),
		FileHash:       p.fileHash,
		Header:         p.file.Header,
		FirstDate:      postgres.ToDate(pv.FirstDate),
		LastDate:       postgres.ToDate(pv.LastDate),
		// bankcsv limits files to 10,000 rows, so this can't overflow.
		RowCount: int32(len(pv.Rows)),
	})
	if err != nil {
		return Import{}, fmt.Errorf("create import: %w", err)
	}
	if err := im.step("import"); err != nil {
		return Import{}, err
	}

	rows := make([]db.InsertImportRowParams, len(pv.Rows))
	for i, row := range pv.Rows {
		rows[i] = db.InsertImportRowParams{
			ImportID:    created.ID,
			Line:        int32(row.Line),
			Cells:       row.Cells,
			AccountID:   pv.AccountID,
			Date:        postgres.ToDate(row.Date),
			Description: row.Description,
			AmountPence: int64(row.Amount),
		}
	}
	// The batch sends every statement in one round trip. Keep the first
	// error: once one statement fails, PostgreSQL rejects the rest of the
	// transaction.
	var batchErr error
	q.InsertImportRow(ctx, rows).Exec(func(_ int, err error) {
		if err != nil && batchErr == nil {
			batchErr = err
		}
	})
	if batchErr != nil {
		return Import{}, fmt.Errorf("save rows: %w", batchErr)
	}
	if err := im.step("rows"); err != nil {
		return Import{}, err
	}

	return Import{
		ID:             created.ID,
		AccountID:      pv.AccountID,
		Profile:        pv.Profile,
		ProfileVersion: pv.ProfileVersion,
		FileHash:       pv.FileHash,
		Header:         p.file.Header,
		FirstDate:      pv.FirstDate,
		LastDate:       pv.LastDate,
		RowCount:       len(pv.Rows),
		ImportedAt:     created.CreatedAt,
	}, nil
}

func (im *Importer) step(name string) error {
	if im.failAfter == nil {
		return nil
	}
	return im.failAfter(name)
}

// prepare parses a file and calculates its totals. It only reads the account,
// which can't be deleted, so it doesn't need the account's lock.
func (im *Importer) prepare(ctx context.Context, accountID int64, profileName string, data []byte) (prepared, error) {
	profile, ok := bankcsv.LookupProfile(profileName)
	if !ok {
		return prepared{}, ErrUnknownProfile
	}
	if _, err := im.queries.GetAccount(ctx, accountID); errors.Is(err, pgx.ErrNoRows) {
		return prepared{}, ErrAccountNotFound
	} else if err != nil {
		return prepared{}, fmt.Errorf("get account: %w", err)
	}

	file, err := bankcsv.Parse(data, profile)
	if err != nil {
		return prepared{}, err
	}
	if len(file.Rows) == 0 {
		return prepared{}, ErrNoTransactions
	}

	fileHash := sha256.Sum256(data)
	p := prepared{
		file:     file,
		fileHash: fileHash[:],
		preview: Preview{
			AccountID:      accountID,
			Profile:        file.Profile,
			ProfileVersion: file.ProfileVersion,
			FileHash:       hex.EncodeToString(fileHash[:]),
			Rows:           file.Rows,
		},
	}
	if err := addTotals(&p.preview); err != nil {
		return prepared{}, err
	}
	return p, nil
}

// compare finds related saved imports and completes the preview. Preview
// runs it with the connection pool, and Confirm runs it inside the database
// transaction, so their checks can't drift apart.
func compare(ctx context.Context, q *db.Queries, p prepared) (Preview, error) {
	preview := p.preview
	preview.Status = StatusReady

	existing, err := related(ctx, q, preview.AccountID, p.fileHash, preview.FirstDate, preview.LastDate)
	if err != nil {
		return Preview{}, err
	}
	if existing != nil {
		preview.Existing = &existing.ExistingImport
		preview.Status = existing.status
	}

	preview.ID = previewID(preview)
	return preview, nil
}

// addTotals calculates the totals and date range.
func addTotals(p *Preview) error {
	for i, row := range p.Rows {
		var err error
		if row.Amount > 0 {
			p.MoneyIn, err = money.Add(p.MoneyIn, row.Amount)
		} else {
			p.MoneyOut, err = money.Add(p.MoneyOut, row.Amount)
		}
		if err != nil {
			return fmt.Errorf("add amounts: %w", err)
		}
		if i == 0 || row.Date.Before(p.FirstDate) {
			p.FirstDate = row.Date
		}
		if i == 0 || row.Date.After(p.LastDate) {
			p.LastDate = row.Date
		}
	}
	return nil
}

type relatedImport struct {
	ExistingImport
	status Status
}

// related finds an earlier import of the same file or, failing that, one whose
// dates overlap. It returns nil if there's neither.
func related(ctx context.Context, q *db.Queries, accountID int64, fileHash []byte, first, last civil.Date) (*relatedImport, error) {
	same, err := q.FindImportByHash(ctx, db.FindImportByHashParams{AccountID: accountID, FileHash: fileHash})
	if err == nil {
		return toRelated(same.ID, same.FirstDate, same.LastDate, same.CreatedAt, StatusAlreadyImported)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("find import by hash: %w", err)
	}

	overlap, err := q.FindOverlappingImport(ctx, db.FindOverlappingImportParams{
		AccountID: accountID,
		FirstDate: postgres.ToDate(first),
		LastDate:  postgres.ToDate(last),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find overlapping import: %w", err)
	}
	return toRelated(overlap.ID, overlap.FirstDate, overlap.LastDate, overlap.CreatedAt, StatusOverlaps)
}

func toRelated(id int64, first, last pgtype.Date, importedAt time.Time, status Status) (*relatedImport, error) {
	firstDate, err := postgres.FromDate(first)
	if err != nil {
		return nil, err
	}
	lastDate, err := postgres.FromDate(last)
	if err != nil {
		return nil, err
	}
	return &relatedImport{
		ExistingImport: ExistingImport{ID: id, FirstDate: firstDate, LastDate: lastDate, ImportedAt: importedAt},
		status:         status,
	}, nil
}

// previewID hashes everything that confirming the import depends on. Each
// value has its length written first, so different values can't produce the
// same input to the hash.
func previewID(p Preview) string {
	h := sha256.New()
	write := func(s string) {
		writeLength(h, len(s))
		h.Write([]byte(s))
	}

	write("preview v1")
	write(fmt.Sprint(p.AccountID))
	write(p.Profile)
	write(fmt.Sprint(p.ProfileVersion))
	write(p.FileHash)
	write(string(p.Status))
	if p.Existing != nil {
		write(fmt.Sprint(p.Existing.ID))
	}
	writeLength(h, len(p.Rows))
	for _, row := range p.Rows {
		write(fmt.Sprint(row.Line))
		write(row.Date.String())
		write(fmt.Sprint(int64(row.Amount)))
		write(row.Description)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func writeLength(h hash.Hash, n int) {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], uint64(n))
	h.Write(b[:])
}
