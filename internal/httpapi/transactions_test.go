package httpapi

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
)

type transactionBody struct {
	ID          string `json:"id"`
	AccountID   string `json:"account_id"`
	Date        string `json:"date"`
	Description string `json:"description"`
	Amount      string `json:"amount"`
	Currency    string `json:"currency"`
}

type transactionPageBody struct {
	Transactions []transactionBody `json:"transactions"`
	NextCursor   *string           `json:"next_cursor"`
}

func TestListTransactions(t *testing.T) {
	t.Parallel()
	a := newImportsAPI(t)
	imp := decode[importBody](t, a.confirm(t, a.validParts(t)))

	w := a.get(t, "/api/transactions")
	page := decode[transactionPageBody](t, w)
	if w.Code != http.StatusOK || len(page.Transactions) != 4 || page.NextCursor != nil {
		t.Fatalf("list = %d %s", w.Code, w.Body)
	}
	if !strings.Contains(w.Body.String(), `"next_cursor":null`) {
		t.Errorf("next_cursor isn't null on the last page: %s", w.Body)
	}
	// Newest first: the employer payment on 5 January is last.
	want := transactionBody{AccountID: a.accountID, Date: "2026-01-05", Description: "EXAMPLE EMPLOYER", Amount: "250000", Currency: "GBP"}
	last := page.Transactions[3]
	last.ID = ""
	if last != want {
		t.Errorf("last transaction = %+v, want %+v", last, want)
	}

	for _, path := range []string{
		"/api/transactions?account_id=" + a.accountID,
		"/api/transactions?import_id=" + imp.ID,
		"/api/transactions?account_id=" + a.accountID + "&import_id=" + imp.ID,
	} {
		if got := decode[transactionPageBody](t, a.get(t, path)); len(got.Transactions) != 4 {
			t.Errorf("%s: %d transactions, want 4", path, len(got.Transactions))
		}
	}
	for _, path := range []string{"/api/transactions?account_id=999999", "/api/transactions?import_id=999999"} {
		if w := a.get(t, path); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"transactions":[]`) {
			t.Errorf("%s = %d %s, want an empty list", path, w.Code, w.Body)
		}
	}
}

func TestListTransactionsPagesAPI(t *testing.T) {
	t.Parallel()
	a := newImportsAPI(t)
	var b strings.Builder
	b.WriteString(csvHeader)
	for i := range 150 {
		// Three days, so pages split a date.
		fmt.Fprintf(&b, "0%d/01/2026,EXAMPLE SHOP,-1.%02d,0.00,00000000\n", 1+i%3, i%100)
	}
	a.confirm(t, []part{{"account_id", a.accountID}, {"profile", "synthetic"}, {"file", b.String()}})

	first := decode[transactionPageBody](t, a.get(t, "/api/transactions"))
	if len(first.Transactions) != 100 || first.NextCursor == nil {
		t.Fatalf("first page has %d transactions, next %v", len(first.Transactions), first.NextCursor)
	}
	second := decode[transactionPageBody](t, a.get(t, "/api/transactions?cursor="+*first.NextCursor))
	if len(second.Transactions) != 50 || second.NextCursor != nil {
		t.Fatalf("second page has %d transactions, next %v", len(second.Transactions), second.NextCursor)
	}
	var seen []string
	for _, tx := range slices.Concat(first.Transactions, second.Transactions) {
		seen = append(seen, tx.ID)
	}
	slices.Sort(seen)
	if len(slices.Compact(seen)) != 150 {
		t.Errorf("pages repeated or skipped transactions")
	}
}

func TestListTransactionsBadQuery(t *testing.T) {
	t.Parallel()
	a := newImportsAPI(t)
	for _, tt := range []struct{ query, field string }{
		{"account_id=abc", "account_id"},
		{"account_id=0", "account_id"},
		{"import_id=-1", "import_id"},
		{"cursor=bad", "cursor"},
		{"cursor=2026-01-06", "cursor"},
		{"cursor=2026-1-6_1", "cursor"},
	} {
		w := a.get(t, "/api/transactions?"+tt.query)
		checkError(t, w, http.StatusUnprocessableEntity, "invalid_input")
		body := decode[errorResponse](t, w)
		if len(body.Error.Fields) != 1 || body.Error.Fields[0].Field != tt.field {
			t.Errorf("%s: fields = %+v, want %s", tt.query, body.Error.Fields, tt.field)
		}
		if strings.Contains(w.Body.String(), "abc") || strings.Contains(w.Body.String(), "bad") {
			t.Errorf("%s: response includes the value: %s", tt.query, w.Body)
		}
	}
}

func TestGetTransaction(t *testing.T) {
	t.Parallel()
	a := newImportsAPI(t)
	imp := decode[importBody](t, a.confirm(t, a.validParts(t)))
	page := decode[transactionPageBody](t, a.get(t, "/api/transactions"))
	shop := page.Transactions[2] // 6 January, line 3

	w := a.get(t, "/api/transactions/"+shop.ID)
	got := decode[struct {
		transactionBody
		Sources []struct {
			ImportID   string   `json:"import_id"`
			Line       int      `json:"line"`
			Header     []string `json:"header"`
			Cells      []string `json:"cells"`
			ImportedAt string   `json:"imported_at"`
		} `json:"sources"`
	}](t, w)
	if w.Code != http.StatusOK || got.transactionBody != shop || len(got.Sources) != 1 {
		t.Fatalf("details = %d %s", w.Code, w.Body)
	}
	s := got.Sources[0]
	if s.ImportID != imp.ID || s.Line != 3 || s.ImportedAt == "" ||
		!slices.Equal(s.Header, []string{"Date", "Description", "Amount", "Balance"}) ||
		!slices.Equal(s.Cells, []string{"06/01/2026", "EXAMPLE SHOP, TOWN", "-12.50", "2987.50"}) {
		t.Errorf("source = %+v", s)
	}

	for _, path := range []string{"/api/transactions/999999", "/api/transactions/abc", "/api/transactions/0"} {
		checkError(t, a.get(t, path), http.StatusNotFound, "not_found")
	}
}

// The transaction routes only read data.
func TestTransactionsRoutesOnlyRead(t *testing.T) {
	t.Parallel()
	a := newImportsAPI(t)
	for _, path := range []string{"/api/transactions", "/api/transactions/1"} {
		r := newRequest("DELETE", path)
		r.Header.Set("Origin", testOrigin)
		w := a.do(r)
		checkError(t, w, http.StatusMethodNotAllowed, "method_not_allowed")
	}
}
