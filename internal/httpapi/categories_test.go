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

	"github.com/danbentall04/personal-finance/internal/categories"
	"github.com/danbentall04/personal-finance/internal/postgres/postgrestest"
)

// newCategoriesAPI returns an API that uses a real temporary database.
func newCategoriesAPI(t *testing.T) http.Handler {
	t.Helper()
	cfg := testConfig(io.Discard, nil)
	cfg.Categories = categories.New(postgrestest.New(t).App)
	return New(cfg)
}

func postCategory(h http.Handler, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/api/categories", strings.NewReader(body))
	r.Host = testHost
	r.Header.Set("Origin", testOrigin)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func listCategoriesJSON(t *testing.T, h http.Handler) []categoryJSON {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, newRequest("GET", "/api/categories"))
	var list struct {
		Categories []categoryJSON `json:"categories"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || w.Code != http.StatusOK {
		t.Fatalf("list: %d %s %v", w.Code, w.Body, err)
	}
	return list.Categories
}

func TestCreateAndListCategoriesAPI(t *testing.T) {
	t.Parallel()
	h := newCategoriesAPI(t)

	if got := len(listCategoriesJSON(t, h)); got != 8 {
		t.Fatalf("got %d categories, want the 8 defaults", got)
	}

	w := postCategory(h, `{"name":" ISA ","kind":"savings"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	var created map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	// The ID must be a JSON string, not a number.
	if _, ok := created["id"].(string); !ok || created["name"] != "ISA" || created["kind"] != "savings" {
		t.Errorf("created = %v, want a string ID, trimmed name and savings", created)
	}

	list := listCategoriesJSON(t, h)
	if len(list) != 9 || list[7].ID != created["id"] || list[8].Name != "Savings" {
		t.Errorf("list = %+v, want ISA before Savings at the end", list)
	}
}

func TestCreateCategoryRejectsBadRequests(t *testing.T) {
	t.Parallel()
	h := newCategoriesAPI(t)

	tests := []struct {
		name, body string
		status     int
		code       string
	}{
		{"missing name", `{"kind":"spending"}`, 422, "invalid_input"},
		{"invalid kind", `{"name":"Pets","kind":"transfer"}`, 422, "invalid_input"},
		{"duplicate name", `{"name":"groceries","kind":"spending"}`, 409, "category_exists"},
		{"unknown field", `{"name":"Pets","kind":"spending","colour":"red"}`, 400, "invalid_json"},
		{"wrong field type", `{"name":1,"kind":"spending"}`, 400, "invalid_json"},
		{"empty body", ``, 400, "invalid_json"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkError(t, postCategory(h, tt.body), tt.status, tt.code)
		})
	}

	if got := len(listCategoriesJSON(t, h)); got != 8 {
		t.Errorf("got %d categories, want nothing saved", got)
	}
}

func TestDuplicateCategoryNamesTheField(t *testing.T) {
	t.Parallel()
	w := postCategory(newCategoriesAPI(t), `{"name":"TRANSPORT","kind":"spending"}`)
	var body errorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Error.Fields) != 1 || body.Error.Fields[0].Field != "name" || body.Error.Fields[0].Reason == "" {
		t.Errorf("fields = %+v, want one error for name", body.Error.Fields)
	}
}

// Requests from other websites must be rejected before anything is saved.
func TestCreateCategoryChecksOrigin(t *testing.T) {
	t.Parallel()
	h := newCategoriesAPI(t)
	for _, origin := range []string{"", "https://evil.example"} {
		r := httptest.NewRequest("POST", "/api/categories", strings.NewReader(`{"name":"Pets","kind":"spending"}`))
		r.Host = testHost
		r.Header.Set("Content-Type", "application/json")
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		checkError(t, w, http.StatusForbidden, "invalid_origin")
	}
	if got := len(listCategoriesJSON(t, h)); got != 8 {
		t.Errorf("got %d categories, want nothing saved", got)
	}
}

func TestCategoryErrorsHideValues(t *testing.T) {
	t.Parallel()
	var logs bytes.Buffer
	cfg := testConfig(&logs, nil)
	cfg.Categories = categories.New(postgrestest.New(t).App)
	cfg.Logger = slog.New(slog.NewTextHandler(&logs, nil))
	h := New(cfg)

	// Only failing requests: a created category's name is meant to be returned.
	// The last one is a duplicate of the default Groceries category.
	for _, body := range []string{
		`{"name":"PRIVATE","kind":"PRIVATE"}`,
		`{"name":"PRIVATE","kind":"spending","PRIVATE":1}`,
		`{"name":"gROCERIEs","kind":"spending"}`,
	} {
		w := postCategory(h, body)
		if w.Code < 400 {
			t.Fatalf("%s: status %d, want an error", body, w.Code)
		}
		if strings.Contains(w.Body.String(), "PRIVATE") || strings.Contains(w.Body.String(), "gROCERIEs") {
			t.Errorf("response includes a request value: %s", w.Body)
		}
	}
	if strings.Contains(logs.String(), "PRIVATE") || strings.Contains(logs.String(), "gROCERIEs") {
		t.Errorf("logs include a request value: %s", &logs)
	}
}
