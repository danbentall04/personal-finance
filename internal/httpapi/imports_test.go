package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danbentall04/personal-finance/internal/bankcsv"
	"github.com/danbentall04/personal-finance/internal/imports"
	"github.com/danbentall04/personal-finance/internal/ledger"
	"github.com/danbentall04/personal-finance/internal/postgres/postgrestest"
)

const csvHeader = "Date,Description,Amount,Balance,Account Number\n"

type importsAPI struct {
	handler   http.Handler
	accountID string
	logs      *bytes.Buffer
}

func newImportsAPI(t *testing.T) importsAPI {
	t.Helper()
	pool := postgrestest.New(t).App
	account, err := ledger.New(pool).CreateAccount(t.Context(), ledger.NewAccount{Name: "Everyday", Type: ledger.TypeCurrent})
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	cfg := testConfig(&logs, nil)
	cfg.Ledger = ledger.New(pool)
	cfg.Importer = imports.NewImporter(pool, cfg.Logger)
	return importsAPI{handler: New(cfg), accountID: fmt.Sprint(account.ID), logs: &logs}
}

type part struct{ name, value string }

// multipartBody builds a form like a browser would send.
func multipartBody(t *testing.T, parts ...part) (io.Reader, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for _, p := range parts {
		var err error
		if p.name == "file" {
			var fw io.Writer
			fw, err = mw.CreateFormFile("file", "../../statement.csv")
			if err == nil {
				_, err = io.WriteString(fw, p.value)
			}
		} else {
			err = mw.WriteField(p.name, p.value)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf, mw.FormDataContentType()
}

func (a importsAPI) preview(t *testing.T, parts ...part) *httptest.ResponseRecorder {
	t.Helper()
	return a.post(t, "/api/imports/preview", parts...)
}

func (a importsAPI) post(t *testing.T, path string, parts ...part) *httptest.ResponseRecorder {
	t.Helper()
	body, contentType := multipartBody(t, parts...)
	r := httptest.NewRequest("POST", path, body)
	r.Host = testHost
	r.Header.Set("Origin", testOrigin)
	r.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	a.handler.ServeHTTP(w, r)
	return w
}

func (a importsAPI) validParts(t *testing.T) []part {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "bankcsv", "testdata", "synthetic", "valid.csv"))
	if err != nil {
		t.Fatal(err)
	}
	return []part{{"account_id", a.accountID}, {"profile", "synthetic"}, {"file", string(data)}}
}

func TestListProfiles(t *testing.T) {
	w := httptest.NewRecorder()
	New(testConfig(io.Discard, nil)).ServeHTTP(w, newRequest("GET", "/api/import-profiles"))
	want := `{"profiles":[{"name":"synthetic","label":"Synthetic test format","version":1}]}`
	if w.Code != http.StatusOK || w.Body.String() != want {
		t.Errorf("response = %d %s", w.Code, w.Body)
	}
}

func TestPreviewImport(t *testing.T) {
	t.Parallel()
	a := newImportsAPI(t)
	w := a.preview(t, a.validParts(t)...)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d %s", w.Code, w.Body)
	}

	var got map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]any{
		"account_id":      a.accountID,
		"profile":         "synthetic",
		"profile_version": float64(1),
		"status":          "ready",
		"existing_import": nil,
		"currency":        "GBP",
		"money_in":        "250000",
		"money_out":       "-1850",
		"first_date":      "2026-01-05",
		"last_date":       "2026-01-06",
	} {
		if got[key] != want {
			t.Errorf("%s = %#v, want %#v", key, got[key], want)
		}
	}
	rows, _ := got["transactions"].([]any)
	if len(rows) != 4 {
		t.Fatalf("got %d transactions, want 4", len(rows))
	}
	first, _ := rows[1].(map[string]any)
	if first["line"] != float64(3) || first["date"] != "2026-01-06" || first["description"] != "EXAMPLE SHOP, TOWN" || first["amount"] != "-1250" {
		t.Errorf("second transaction = %v", first)
	}
	// The excluded column isn't returned.
	if strings.Contains(w.Body.String(), "Account Number") {
		t.Error("the response includes the excluded column")
	}
}

func TestPreviewImportInvalidFile(t *testing.T) {
	t.Parallel()
	a := newImportsAPI(t)
	file := csvHeader + "31/02/2026,EXAMPLE,-1.00,0,0\n05/01/2026,EXAMPLE,1.5,0,0\n"
	w := a.preview(t, part{"account_id", a.accountID}, part{"profile", "synthetic"}, part{"file", file})
	checkError(t, w, http.StatusUnprocessableEntity, "invalid_file")

	var body errorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	want := []fieldError{
		{Line: 2, Field: "Date", Reason: "Enter a real date in the profile's format."},
		{Line: 3, Field: "Amount", Reason: "The amount must look like -12.50 or 1,234.56."},
	}
	if fmt.Sprint(body.Error.Fields) != fmt.Sprint(want) || body.Error.Total != 2 {
		t.Errorf("fields = %+v (total %d), want %+v", body.Error.Fields, body.Error.Total, want)
	}
}

func TestPreviewImportBadForms(t *testing.T) {
	t.Parallel()
	a := newImportsAPI(t)
	valid := a.validParts(t)
	account, profile, file := valid[0], valid[1], valid[2]

	tests := []struct {
		name   string
		parts  []part
		status int
		code   string
		field  string
	}{
		{"missing account", []part{profile, file}, 422, "invalid_input", "account_id"},
		{"missing profile", []part{account, file}, 422, "invalid_input", "profile"},
		{"missing file", []part{account, profile}, 422, "invalid_input", "file"},
		{"empty file", []part{account, profile, {"file", ""}}, 422, "invalid_input", "file"},
		{"header only", []part{account, profile, {"file", csvHeader}}, 422, "invalid_input", "file"},
		{"account isn't a number", []part{{"account_id", "abc"}, profile, file}, 422, "invalid_input", "account_id"},
		{"account doesn't exist", []part{{"account_id", "999999"}, profile, file}, 422, "invalid_input", "account_id"},
		{"unknown profile", []part{account, {"profile", "unknown"}, file}, 422, "invalid_input", "profile"},
		{"unexpected field", []part{account, profile, file, {"extra", "x"}}, 400, "invalid_form", ""},
		{"field sent twice", []part{account, account, profile, file}, 400, "invalid_form", ""},
		{"long form value", []part{{"account_id", strings.Repeat("1", maxFormValue+1)}, profile, file}, 400, "invalid_form", ""},
		// The file's own limit is reached first, which gives a clearer error.
		{"file over 5 MB", []part{account, profile, {"file", strings.Repeat("a", bankcsv.MaxFileBytes+1)}}, 422, "invalid_input", "file"},
		{"file far over 5 MB", []part{account, profile, {"file", strings.Repeat("a", maxUploadRequest)}}, 422, "invalid_input", "file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := a.preview(t, tt.parts...)
			checkError(t, w, tt.status, tt.code)
			if tt.field == "" {
				return
			}
			var body errorResponse
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || len(body.Error.Fields) != 1 || body.Error.Fields[0].Field != tt.field {
				t.Errorf("fields = %+v, want one for %s", body.Error.Fields, tt.field)
			}
		})
	}
}

// The overall limit stops large data that isn't in a form field, such as data
// before the first field.
func TestPreviewImportRequestLimit(t *testing.T) {
	t.Parallel()
	a := newImportsAPI(t)
	// Use short lines, as the reader stops early at one very long line.
	body := strings.Repeat("a\r\n", maxUploadRequest/3+1)
	r := httptest.NewRequest("POST", "/api/imports/preview", strings.NewReader(body))
	r.Host = testHost
	r.Header.Set("Origin", testOrigin)
	r.Header.Set("Content-Type", "multipart/form-data; boundary=xyz")
	w := httptest.NewRecorder()
	a.handler.ServeHTTP(w, r)
	checkError(t, w, http.StatusRequestEntityTooLarge, "request_too_large")
}

func TestPreviewImportRequiresForm(t *testing.T) {
	t.Parallel()
	a := newImportsAPI(t)
	for _, contentType := range []string{"", "application/json", "text/csv", "multipart/form-data"} {
		r := httptest.NewRequest("POST", "/api/imports/preview", strings.NewReader("Date\n"))
		r.Host = testHost
		r.Header.Set("Origin", testOrigin)
		r.Header.Set("Content-Type", contentType)
		w := httptest.NewRecorder()
		a.handler.ServeHTTP(w, r)
		// multipart/form-data without a boundary isn't a valid form.
		if contentType == "multipart/form-data" {
			checkError(t, w, http.StatusBadRequest, "invalid_form")
		} else {
			checkError(t, w, http.StatusUnsupportedMediaType, "unsupported_media_type")
		}
	}
}

func TestPreviewImportChecksOrigin(t *testing.T) {
	t.Parallel()
	a := newImportsAPI(t)
	body, contentType := multipartBody(t, a.validParts(t)...)
	r := httptest.NewRequest("POST", "/api/imports/preview", body)
	r.Host = testHost
	r.Header.Set("Origin", "https://evil.example")
	r.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	a.handler.ServeHTTP(w, r)
	checkError(t, w, http.StatusForbidden, "invalid_origin")
}

func TestPreviewImportHidesValues(t *testing.T) {
	t.Parallel()
	a := newImportsAPI(t)
	file := csvHeader + "PRIVATE1,EXAMPLE,-1.00,0,0\n05/01/2026,EXAMPLE,PRIVATE2,0,0\n05/01/2026,\"PRIVATE3\"x,-1.00,0,0\n"
	for _, parts := range [][]part{
		{{"account_id", a.accountID}, {"profile", "synthetic"}, {"file", file}},
		{{"account_id", "PRIVATE4"}, {"profile", "synthetic"}, {"file", file}},
		{{"account_id", a.accountID}, {"profile", "PRIVATE5"}, {"file", file}},
		{{"account_id", a.accountID}, {"PRIVATE6", "x"}},
	} {
		w := a.preview(t, parts...)
		if strings.Contains(w.Body.String(), "PRIVATE") {
			t.Errorf("response includes a value from the request: %s", w.Body)
		}
	}
	if strings.Contains(a.logs.String(), "PRIVATE") || strings.Contains(a.logs.String(), "statement.csv") {
		t.Errorf("logs include a value from the request: %s", a.logs)
	}
}
