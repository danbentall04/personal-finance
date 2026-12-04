package imports

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/danbentall04/personal-finance/internal/postgres"
	"github.com/danbentall04/personal-finance/internal/postgres/db"
)

// Get returns one saved import.
func (im *Importer) Get(ctx context.Context, id int64) (Import, error) {
	return getImport(ctx, im.queries, id)
}

// List returns saved imports, newest first. If accountID is 0, it lists
// imports for every account.
func (im *Importer) List(ctx context.Context, accountID int64) ([]Import, error) {
	rows, err := im.queries.ListImports(ctx, pgtype.Int8{Int64: accountID, Valid: accountID != 0})
	if err != nil {
		return nil, fmt.Errorf("list imports: %w", err)
	}
	list := make([]Import, 0, len(rows))
	for _, row := range rows {
		imp, err := toImport(row)
		if err != nil {
			return nil, err
		}
		list = append(list, imp)
	}
	return list, nil
}

func getImport(ctx context.Context, q *db.Queries, id int64) (Import, error) {
	row, err := q.GetImport(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Import{}, ErrImportNotFound
	}
	if err != nil {
		return Import{}, fmt.Errorf("get import: %w", err)
	}
	return toImport(row)
}

func toImport(row db.Import) (Import, error) {
	first, err := postgres.FromDate(row.FirstDate)
	if err != nil {
		return Import{}, err
	}
	last, err := postgres.FromDate(row.LastDate)
	if err != nil {
		return Import{}, err
	}
	return Import{
		ID:             row.ID,
		AccountID:      row.AccountID,
		Profile:        row.Profile,
		ProfileVersion: int(row.ProfileVersion),
		FileHash:       hex.EncodeToString(row.FileHash),
		Header:         row.Header,
		FirstDate:      first,
		LastDate:       last,
		RowCount:       int(row.RowCount),
		ImportedAt:     row.CreatedAt,
	}, nil
}
