package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// previewID previews parts and returns the preview ID.
func (a importsAPI) previewID(t *testing.T, parts []part) string {
	t.Helper()
	w := a.preview(t, parts...)
	var body struct {
		PreviewID string `json:"preview_id"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != http.StatusOK || body.PreviewID == "" {
		t.Fatalf("preview = %d %s", w.Code, w.Body)
	}
	return body.PreviewID
}

// confirm previews parts, then confirms them with that preview's ID.
func (a importsAPI) confirm(t *testing.T, parts []part) *httptest.ResponseRecorder {
	t.Helper()
	return a.post(t, "/api/imports", append(slices.Clone(parts), part{"preview_id", a.previewID(t, parts)})...)
}

func (a importsAPI) get(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	return a.do(newRequest("GET", path))
}

func (a importsAPI) do(r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	a.handler.ServeHTTP(w, r)
	return w
}

type importBody struct {
	ID             string    `json:"id"`
	AccountID      string    `json:"account_id"`
	Profile        string    `json:"profile"`
	ProfileVersion int       `json:"profile_version"`
	FileHash       string    `json:"file_hash"`
	FirstDate      string    `json:"first_date"`
	LastDate       string    `json:"last_date"`
	RowCount       int       `json:"row_count"`
	ImportedAt     string    `json:"imported_at"`
	Header         *[]string `json:"header"`
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", w.Body, err)
	}
	return v
}

func TestConfirmImport(t *testing.T) {
	t.Parallel()
	a := newImportsAPI(t)
	parts := a.validParts(t)

	w := a.confirm(t, parts)
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d %s", w.Code, w.Body)
	}
	created := decode[importBody](t, w)
	if created.ID == "" || created.AccountID != a.accountID || created.Profile != "synthetic" || created.ProfileVersion != 1 ||
		created.FirstDate != "2026-01-05" || created.LastDate != "2026-01-06" || created.RowCount != 4 ||
		len(created.FileHash) != 64 || created.ImportedAt == "" || created.Header == nil ||
		!slices.Equal(*created.Header, []string{"Date", "Description", "Amount", "Balance"}) {
		t.Errorf("import = %+v", created)
	}

	// Confirming again returns the same import with 200.
	w = a.confirm(t, parts)
	if again := decode[importBody](t, w); w.Code != http.StatusOK || again.ID != created.ID {
		t.Errorf("second confirm = %d %s, want 200 with import %s", w.Code, w.Body, created.ID)
	}

	// Only the ID, row count and duration are logged.
	if logs := a.logs.String(); strings.Contains(logs, "EXAMPLE") || strings.Contains(logs, "2500") || !strings.Contains(logs, "import saved") {
		t.Errorf("logs = %s", logs)
	}
}

func TestConfirmImportConflicts(t *testing.T) {
	t.Parallel()

	t.Run("wrong preview ID", func(t *testing.T) {
		t.Parallel()
		a := newImportsAPI(t)
		w := a.post(t, "/api/imports", append(a.validParts(t), part{"preview_id", "old"})...)
		checkError(t, w, http.StatusConflict, "preview_changed")
		body := decode[struct {
			Preview struct {
				PreviewID string `json:"preview_id"`
				Status    string `json:"status"`
			} `json:"preview"`
		}](t, w)
		if body.Preview.PreviewID != a.previewID(t, a.validParts(t)) || body.Preview.Status != "ready" {
			t.Errorf("new preview = %+v", body.Preview)
		}
	})

	t.Run("overlapping import", func(t *testing.T) {
		t.Parallel()
		a := newImportsAPI(t)
		parts := a.validParts(t)
		id := a.previewID(t, parts)
		other := []part{{"account_id", a.accountID}, {"profile", "synthetic"}, {"file", csvHeader + "06/01/2026,EXAMPLE OTHER,-1.00,0.00,00000000\n"}}
		if w := a.confirm(t, other); w.Code != http.StatusCreated {
			t.Fatalf("other import = %d %s", w.Code, w.Body)
		}

		w := a.post(t, "/api/imports", append(parts, part{"preview_id", id})...)
		checkError(t, w, http.StatusConflict, "import_overlaps")
		body := decode[struct {
			Preview struct {
				Status         string `json:"status"`
				ExistingImport *struct {
					ID string `json:"id"`
				} `json:"existing_import"`
			} `json:"preview"`
		}](t, w)
		if body.Preview.Status != "overlaps" || body.Preview.ExistingImport == nil {
			t.Errorf("new preview = %+v", body.Preview)
		}
	})
}

func TestConfirmImportBadRequests(t *testing.T) {
	t.Parallel()
	a := newImportsAPI(t)
	valid := a.validParts(t)

	tests := []struct {
		name   string
		path   string
		parts  []part
		status int
		code   string
	}{
		{"missing preview ID", "/api/imports", valid, 422, "invalid_input"},
		{"empty preview ID", "/api/imports", append(slices.Clone(valid), part{"preview_id", ""}), 422, "invalid_input"},
		{"long preview ID", "/api/imports", append(slices.Clone(valid), part{"preview_id", strings.Repeat("a", maxFormValue+1)}), 400, "invalid_form"},
		{"invalid file", "/api/imports", []part{valid[0], valid[1], {"file", csvHeader + "bad,row,here,0,0\n"}, {"preview_id", "x"}}, 422, "invalid_file"},
		{"unknown account", "/api/imports", []part{{"account_id", "999999"}, valid[1], valid[2], {"preview_id", "x"}}, 422, "invalid_input"},
		// The preview doesn't accept a preview ID.
		{"preview with preview ID", "/api/imports/preview", append(slices.Clone(valid), part{"preview_id", "x"}), 400, "invalid_form"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkError(t, a.post(t, tt.path, tt.parts...), tt.status, tt.code)
		})
	}
	if w := a.get(t, "/api/imports"); !strings.Contains(w.Body.String(), `"imports":[]`) {
		t.Errorf("imports were saved: %s", w.Body)
	}
}

func TestConfirmImportChecksOrigin(t *testing.T) {
	t.Parallel()
	a := newImportsAPI(t)
	body, contentType := multipartBody(t, append(a.validParts(t), part{"preview_id", "x"})...)
	r := httptest.NewRequest("POST", "/api/imports", body)
	r.Host = testHost
	r.Header.Set("Origin", "https://evil.example")
	r.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	a.handler.ServeHTTP(w, r)
	checkError(t, w, http.StatusForbidden, "invalid_origin")
}

func TestListAndGetImports(t *testing.T) {
	t.Parallel()
	a := newImportsAPI(t)
	first := decode[importBody](t, a.confirm(t, a.validParts(t)))
	later := []part{{"account_id", a.accountID}, {"profile", "synthetic"}, {"file", csvHeader + "01/02/2026,EXAMPLE SHOP,-1.00,0.00,00000000\n"}}
	second := decode[importBody](t, a.confirm(t, later))

	w := a.get(t, "/api/imports")
	list := decode[struct {
		Imports []importBody `json:"imports"`
	}](t, w)
	if w.Code != http.StatusOK || len(list.Imports) != 2 || list.Imports[0].ID != second.ID || list.Imports[1].ID != first.ID {
		t.Fatalf("list = %d %s, want newest first", w.Code, w.Body)
	}
	if list.Imports[0].Header != nil {
		t.Errorf("list includes headers: %s", w.Body)
	}

	if w := a.get(t, "/api/imports?account_id="+a.accountID); len(decode[struct{ Imports []importBody }](t, w).Imports) != 2 {
		t.Errorf("filtered list = %s", w.Body)
	}
	if w := a.get(t, "/api/imports?account_id=999999"); !strings.Contains(w.Body.String(), `"imports":[]`) {
		t.Errorf("other account's list = %s", w.Body)
	}
	checkError(t, a.get(t, "/api/imports?account_id=abc"), http.StatusUnprocessableEntity, "invalid_input")

	w = a.get(t, "/api/imports/"+first.ID)
	got := decode[importBody](t, w)
	if w.Code != http.StatusOK || got.Header == nil || !slices.Equal(*got.Header, *first.Header) {
		t.Errorf("get = %d %s", w.Code, w.Body)
	}
	// The pointers differ, so compare the other fields separately.
	got.Header, first.Header = nil, nil
	if got != first {
		t.Errorf("get = %+v, want %+v", got, first)
	}
	for _, path := range []string{"/api/imports/999999", "/api/imports/abc", "/api/imports/0"} {
		checkError(t, a.get(t, path), http.StatusNotFound, "not_found")
	}
}
