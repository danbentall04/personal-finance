package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/danbentall04/personal-finance/internal/civil"
	"github.com/danbentall04/personal-finance/internal/ledger"
)

type transactionJSON struct {
	ID          string     `json:"id"`
	AccountID   string     `json:"account_id"`
	Date        civil.Date `json:"date"`
	Description string     `json:"description"`
	// Amounts are strings of whole pence. See decision 0002.
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

type sourceJSON struct {
	ImportID   string    `json:"import_id"`
	Line       int       `json:"line"`
	Header     []string  `json:"header"`
	Cells      []string  `json:"cells"`
	ImportedAt time.Time `json:"imported_at"`
}

type transactionDetailsJSON struct {
	transactionJSON
	Sources []sourceJSON `json:"sources"`
}

type transactionPageJSON struct {
	Transactions []transactionJSON `json:"transactions"`
	// NextCursor is null on the last page. A pointer encodes nil as null.
	NextCursor *string `json:"next_cursor"`
}

func toTransactionJSON(t ledger.Transaction) transactionJSON {
	return transactionJSON{
		ID:          strconv.FormatInt(t.ID, 10),
		AccountID:   strconv.FormatInt(t.AccountID, 10),
		Date:        t.Date,
		Description: t.Description,
		Amount:      strconv.FormatInt(int64(t.Amount), 10),
		Currency:    t.Currency,
	}
}

func (a *api) listTransactions(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	var filter ledger.Filter
	for _, f := range []struct {
		name string
		dst  *int64
	}{{"account_id", &filter.AccountID}, {"import_id", &filter.ImportID}} {
		v := query.Get(f.name)
		if v == "" {
			continue
		}
		id, ok := parseID(v)
		if !ok {
			writeFieldError(w, f.name, "This isn't a valid ID.")
			return
		}
		*f.dst = id
	}

	var cursor ledger.Cursor
	if v := query.Get("cursor"); v != "" {
		c, err := ledger.ParseCursor(v)
		if err != nil {
			writeFieldError(w, "cursor", "This isn't a valid page. Start again from the newest transactions.")
			return
		}
		cursor = c
	}

	page, err := a.ledger.ListTransactions(r.Context(), filter, cursor, ledger.PageSize)
	if err != nil {
		a.internalError(w, r, "list transactions failed", err)
		return
	}
	out := transactionPageJSON{Transactions: make([]transactionJSON, 0, len(page.Transactions))}
	for _, t := range page.Transactions {
		out.Transactions = append(out.Transactions, toTransactionJSON(t))
	}
	if !page.Next.IsZero() {
		next := page.Next.String()
		out.NextCursor = &next
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) getTransaction(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	d, err := a.ledger.GetTransaction(r.Context(), id)
	switch {
	case errors.Is(err, ledger.ErrTransactionNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	case err != nil:
		a.internalError(w, r, "get transaction failed", err)
		return
	}

	out := transactionDetailsJSON{transactionJSON: toTransactionJSON(d.Transaction), Sources: make([]sourceJSON, 0, len(d.Sources))}
	for _, s := range d.Sources {
		out.Sources = append(out.Sources, sourceJSON{
			ImportID:   strconv.FormatInt(s.ImportID, 10),
			Line:       s.Line,
			Header:     s.Header,
			Cells:      s.Cells,
			ImportedAt: s.ImportedAt.UTC(),
		})
	}
	writeJSON(w, http.StatusOK, out)
}
