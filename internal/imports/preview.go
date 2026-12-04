// Package imports checks statement files before they're saved, and from 1.5
// saves them. See "CSV import" in docs/design.md.
package imports

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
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

// Errors for requests that can't be previewed. Invalid files return a
// *bankcsv.InvalidFileError instead.
var (
	ErrAccountNotFound = errors.New("account not found")
	ErrUnknownProfile  = errors.New("unknown profile")
	ErrNoTransactions  = errors.New("the file has no transactions")
)

// Status says whether a previewed file can be imported.
type Status string

const (
	// StatusReady means the file can be imported.
	StatusReady Status = "ready"
	// StatusAlreadyImported means this exact file was already imported into
	// the account. Confirming it will return the existing import.
	StatusAlreadyImported Status = "already_imported"
	// StatusOverlaps means a different file for the account covers some of
	// the same dates. Until slice 2 adds duplicate matching, it can't be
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
	// ID identifies these exact results. 1.5 compares it when the import is
	// confirmed, to catch anything that changed since the preview. It's not
	// a security check.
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

// Previewer creates import previews.
type Previewer struct {
	queries *db.Queries
}

// NewPreviewer returns a Previewer that uses the given connection pool.
func NewPreviewer(pool *pgxpool.Pool) *Previewer {
	return &Previewer{queries: db.New(pool)}
}

// Preview checks a file for an account without saving anything.
func (p *Previewer) Preview(ctx context.Context, accountID int64, profileName string, data []byte) (Preview, error) {
	profile, ok := bankcsv.LookupProfile(profileName)
	if !ok {
		return Preview{}, ErrUnknownProfile
	}
	if _, err := p.queries.GetAccount(ctx, accountID); errors.Is(err, pgx.ErrNoRows) {
		return Preview{}, ErrAccountNotFound
	} else if err != nil {
		return Preview{}, fmt.Errorf("get account: %w", err)
	}

	file, err := bankcsv.Parse(data, profile)
	if err != nil {
		return Preview{}, err
	}
	if len(file.Rows) == 0 {
		return Preview{}, ErrNoTransactions
	}

	fileHash := sha256.Sum256(data)
	preview := Preview{
		AccountID:      accountID,
		Profile:        file.Profile,
		ProfileVersion: file.ProfileVersion,
		FileHash:       hex.EncodeToString(fileHash[:]),
		Status:         StatusReady,
		Rows:           file.Rows,
	}
	if err := addTotals(&preview); err != nil {
		return Preview{}, err
	}

	existing, err := p.related(ctx, accountID, fileHash[:], preview.FirstDate, preview.LastDate)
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
func (p *Previewer) related(ctx context.Context, accountID int64, fileHash []byte, first, last civil.Date) (*relatedImport, error) {
	same, err := p.queries.FindImportByHash(ctx, db.FindImportByHashParams{AccountID: accountID, FileHash: fileHash})
	if err == nil {
		return toRelated(same.ID, same.FirstDate, same.LastDate, same.CreatedAt, StatusAlreadyImported)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("find import by hash: %w", err)
	}

	overlap, err := p.queries.FindOverlappingImport(ctx, db.FindOverlappingImportParams{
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
