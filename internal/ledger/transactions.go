package ledger

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/danbentall04/personal-finance/internal/civil"
	"github.com/danbentall04/personal-finance/internal/money"
	"github.com/danbentall04/personal-finance/internal/postgres"
	"github.com/danbentall04/personal-finance/internal/postgres/db"
)

// PageSize is the number of transactions in each page of the API.
const PageSize = 100

var (
	ErrTransactionNotFound = errors.New("transaction not found")
	ErrInvalidCursor       = errors.New("invalid cursor")
)

// Transaction is a normalised transaction.
type Transaction struct {
	ID          int64
	AccountID   int64
	Date        civil.Date
	Description string
	Amount      money.Pence
	Currency    string
}

// Source is a saved row that a transaction came from.
type Source struct {
	ImportID int64
	Line     int
	// Header is the import's saved headings, in the same order as Cells.
	Header     []string
	Cells      []string
	ImportedAt time.Time
}

// TransactionDetails is a transaction with the rows it came from. In slice 1
// there's always one source. From slice 3, overlapping files can give a
// transaction several.
type TransactionDetails struct {
	Transaction
	Sources []Source
}

// Filter limits a transaction list. Zero values don't filter.
type Filter struct {
	AccountID int64
	ImportID  int64
}

// Cursor is where a page of transactions starts: after the transaction with
// this date and ID. The zero value means the first page.
type Cursor struct {
	Date civil.Date
	ID   int64
}

// IsZero reports whether c is the first page.
func (c Cursor) IsZero() bool { return c.ID == 0 }

// String returns the cursor as YYYY-MM-DD_id, or "" for the first page.
func (c Cursor) String() string {
	if c.IsZero() {
		return ""
	}
	return c.Date.String() + "_" + strconv.FormatInt(c.ID, 10)
}

// ParseCursor reads a cursor written by String. It only accepts exactly what
// String produces, so "+42" or a date without leading zeros is rejected.
func ParseCursor(s string) (Cursor, error) {
	date, id, ok := strings.Cut(s, "_")
	if !ok {
		return Cursor{}, ErrInvalidCursor
	}
	d, err := civil.Parse("2006-01-02", date)
	if err != nil {
		return Cursor{}, ErrInvalidCursor
	}
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil || n <= 0 {
		return Cursor{}, ErrInvalidCursor
	}
	c := Cursor{Date: d, ID: n}
	if c.String() != s {
		return Cursor{}, ErrInvalidCursor
	}
	return c, nil
}

// Page is one page of transactions.
type Page struct {
	Transactions []Transaction
	// Next starts the following page. It's zero on the last page.
	Next Cursor
}

// ListTransactions returns up to limit transactions after the cursor, newest
// first.
func (l *Ledger) ListTransactions(ctx context.Context, f Filter, after Cursor, limit int) (Page, error) {
	if limit < 1 || limit > PageSize {
		return Page{}, fmt.Errorf("limit %d is outside 1 to %d", limit, PageSize)
	}
	params := db.ListTransactionsParams{
		AccountID: optionalID(f.AccountID),
		ImportID:  optionalID(f.ImportID),
		// Load one extra row to find out whether there's another page.
		RowLimit: int32(limit + 1),
	}
	if !after.IsZero() {
		params.BeforeDate = postgres.ToDate(after.Date)
		params.BeforeID = optionalID(after.ID)
	}

	rows, err := l.queries.ListTransactions(ctx, params)
	if err != nil {
		return Page{}, fmt.Errorf("list transactions: %w", err)
	}
	page := Page{Transactions: make([]Transaction, 0, min(len(rows), limit))}
	for _, row := range rows[:min(len(rows), limit)] {
		t, err := toTransaction(db.GetTransactionRow(row))
		if err != nil {
			return Page{}, err
		}
		page.Transactions = append(page.Transactions, t)
	}
	if len(rows) > limit {
		last := page.Transactions[limit-1]
		page.Next = Cursor{Date: last.Date, ID: last.ID}
	}
	return page, nil
}

// GetTransaction returns one transaction and the rows it came from.
func (l *Ledger) GetTransaction(ctx context.Context, id int64) (TransactionDetails, error) {
	row, err := l.queries.GetTransaction(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return TransactionDetails{}, ErrTransactionNotFound
	}
	if err != nil {
		return TransactionDetails{}, fmt.Errorf("get transaction: %w", err)
	}
	t, err := toTransaction(row)
	if err != nil {
		return TransactionDetails{}, err
	}

	rows, err := l.queries.ListTransactionSources(ctx, id)
	if err != nil {
		return TransactionDetails{}, fmt.Errorf("list transaction sources: %w", err)
	}
	details := TransactionDetails{Transaction: t, Sources: make([]Source, 0, len(rows))}
	for _, r := range rows {
		details.Sources = append(details.Sources, Source{
			ImportID:   r.ImportID,
			Line:       int(r.Line),
			Header:     r.Header,
			Cells:      r.Cells,
			ImportedAt: r.ImportedAt,
		})
	}
	return details, nil
}

func toTransaction(row db.GetTransactionRow) (Transaction, error) {
	date, err := postgres.FromDate(row.Date)
	if err != nil {
		return Transaction{}, err
	}
	return Transaction{
		ID:          row.ID,
		AccountID:   row.AccountID,
		Date:        date,
		Description: row.Description,
		Amount:      money.Pence(row.AmountPence),
		Currency:    row.Currency,
	}, nil
}

// optionalID turns 0 into SQL NULL, which the queries treat as "any".
func optionalID(id int64) pgtype.Int8 {
	return pgtype.Int8{Int64: id, Valid: id != 0}
}
