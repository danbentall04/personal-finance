package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/danbentall04/personal-finance/internal/ledger"
	"github.com/danbentall04/personal-finance/internal/postgres/postgrestest"
)

// newAccountsAPI returns an API that uses a real temporary database.
func newAccountsAPI(t *testing.T) http.Handler {
	t.Helper()
	cfg := testConfig(io.Discard, nil)
	cfg.Ledger = ledger.New(postgrestest.New(t).App)
	return New(cfg)
}

func postJSON(h http.Handler, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/api/accounts", strings.NewReader(body))
	r.Host = testHost
	r.Header.Set("Origin", testOrigin)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestCreateAndListAccountsAPI(t *testing.T) {
	t.Parallel()
	h := newAccountsAPI(t)

	w := postJSON(h, `{"name":" Everyday ","type":"current"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	var created map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	// The ID must be a JSON string, not a number.
	if _, ok := created["id"].(string); !ok || created["name"] != "Everyday" || created["currency"] != "GBP" {
		t.Errorf("created = %v, want a string ID, trimmed name and GBP", created)
	}

	w = httptest.NewRecorder()
	h.ServeHTTP(w, newRequest("GET", "/api/accounts"))
	var list struct {
		Accounts []accountJSON `json:"accounts"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || w.Code != http.StatusOK {
		t.Fatalf("list: %d %s %v", w.Code, w.Body, err)
	}
	if len(list.Accounts) != 1 || list.Accounts[0].ID != created["id"] {
		t.Errorf("list = %+v, want the created account", list.Accounts)
	}
}

func TestListAccountsWhenEmpty(t *testing.T) {
	t.Parallel()
	w := httptest.NewRecorder()
	newAccountsAPI(t).ServeHTTP(w, newRequest("GET", "/api/accounts"))
	if w.Code != http.StatusOK || w.Body.String() != `{"accounts":[]}` {
		t.Errorf("response = %d %s, want an empty list", w.Code, w.Body)
	}
}

func TestCreateAccountRejectsBadRequests(t *testing.T) {
	t.Parallel()
	h := newAccountsAPI(t)

	tests := []struct {
		name, body string
		status     int
		code       string
	}{
		{"missing name", `{"type":"current"}`, 422, "invalid_input"},
		{"invalid type", `{"name":"Everyday","type":"savings"}`, 422, "invalid_input"},
		{"unknown field", `{"name":"Everyday","type":"current","currency":"USD"}`, 400, "invalid_json"},
		{"wrong field type", `{"name":123,"type":"current"}`, 400, "invalid_json"},
		{"not JSON", `name=Everyday`, 400, "invalid_json"},
		{"two objects", `{"name":"A","type":"current"}{"name":"B","type":"current"}`, 400, "invalid_json"},
		{"empty body", ``, 400, "invalid_json"},
		{"too large", `{"name":"` + strings.Repeat("a", maxJSONBody) + `","type":"current"}`, 413, "request_too_large"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkError(t, postJSON(h, tt.body), tt.status, tt.code)
		})
	}

	// Nothing should have been saved.
	w := httptest.NewRecorder()
	h.ServeHTTP(w, newRequest("GET", "/api/accounts"))
	if w.Body.String() != `{"accounts":[]}` {
		t.Errorf("accounts were saved: %s", w.Body)
	}
}

func TestCreateAccountFieldError(t *testing.T) {
	t.Parallel()
	w := postJSON(newAccountsAPI(t), `{"name":"","type":"current"}`)
	var body errorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Error.Fields) != 1 || body.Error.Fields[0].Field != "name" || body.Error.Fields[0].Reason == "" {
		t.Errorf("fields = %+v, want one error for name", body.Error.Fields)
	}
}

func TestCreateAccountRequiresJSONContentType(t *testing.T) {
	t.Parallel()
	h := newAccountsAPI(t)
	for _, contentType := range []string{"", "text/plain", "application/x-www-form-urlencoded", "multipart/form-data"} {
		r := httptest.NewRequest("POST", "/api/accounts", strings.NewReader(`{"name":"Everyday","type":"current"}`))
		r.Host = testHost
		r.Header.Set("Origin", testOrigin)
		r.Header.Set("Content-Type", contentType)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		checkError(t, w, http.StatusUnsupportedMediaType, "unsupported_media_type")
	}

	r := httptest.NewRequest("POST", "/api/accounts", strings.NewReader(`{"name":"Everyday","type":"current"}`))
	r.Host = testHost
	r.Header.Set("Origin", testOrigin)
	r.Header.Set("Content-Type", "application/json; charset=utf-8")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusCreated {
		t.Errorf("JSON with a charset: %d %s", w.Code, w.Body)
	}
}

// Requests from other websites must be rejected before anything is saved.
func TestCreateAccountChecksOrigin(t *testing.T) {
	t.Parallel()
	h := newAccountsAPI(t)
	for _, origin := range []string{"", "https://evil.example"} {
		r := httptest.NewRequest("POST", "/api/accounts", strings.NewReader(`{"name":"Everyday","type":"current"}`))
		r.Host = testHost
		r.Header.Set("Content-Type", "application/json")
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		checkError(t, w, http.StatusForbidden, "invalid_origin")
	}

	w := httptest.NewRecorder()
	h.ServeHTTP(w, newRequest("GET", "/api/accounts"))
	if w.Body.String() != `{"accounts":[]}` {
		t.Errorf("an account was saved: %s", w.Body)
	}
}

func TestAccountErrorsHideValues(t *testing.T) {
	t.Parallel()
	var logs bytes.Buffer
	cfg := testConfig(&logs, nil)
	cfg.Ledger = ledger.New(postgrestest.New(t).App)
	cfg.Logger = slog.New(slog.NewTextHandler(&logs, nil))
	h := New(cfg)

	for _, body := range []string{
		`{"name":"PRIVATE","type":"PRIVATE"}`,
		`{"name":"PRIVATE","type":"current","PRIVATE":1}`,
		`{"name":["PRIVATE"]}`,
	} {
		w := postJSON(h, body)
		if strings.Contains(w.Body.String(), "PRIVATE") {
			t.Errorf("response includes a request value: %s", w.Body)
		}
	}
	if strings.Contains(logs.String(), "PRIVATE") {
		t.Errorf("logs include a request value: %s", &logs)
	}
}
