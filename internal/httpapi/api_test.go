package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	testHost   = "127.0.0.1:8080"
	testOrigin = "http://127.0.0.1:3000"
)

type fakeHealth struct{ err error }

func (f fakeHealth) HealthCheck(context.Context) (int32, error) { return 1, f.err }

func testConfig(logs io.Writer, healthErr error) Config {
	return Config{
		Host:           testHost,
		FrontendOrigin: testOrigin,
		Logger:         slog.New(slog.NewTextHandler(logs, nil)),
		Health:         fakeHealth{err: healthErr},
	}
}

func newRequest(method, path string) *http.Request {
	r := httptest.NewRequest(method, path, nil)
	r.Host = testHost
	return r
}

// checkError checks the status and JSON error code, and that there are no CORS
// headers.
func checkError(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if w.Code != status {
		t.Errorf("status = %d, want %d", w.Code, status)
	}
	if got := w.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	var body errorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("response isn't valid JSON: %v", err)
	}
	if body.Error.Code != code || body.Error.Message == "" {
		t.Errorf("error = %+v, want code %q and a message", body.Error, code)
	}
	checkNoCORS(t, w)
}

func checkNoCORS(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	for name := range w.Header() {
		if strings.HasPrefix(name, "Access-Control-") {
			t.Errorf("response includes CORS header %s", name)
		}
	}
}

func TestHealth(t *testing.T) {
	w := httptest.NewRecorder()
	New(testConfig(io.Discard, nil)).ServeHTTP(w, newRequest("GET", "/api/health"))

	if w.Code != http.StatusOK || w.Body.String() != `{"status":"ok"}` {
		t.Errorf("response = %d %s", w.Code, w.Body)
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	checkNoCORS(t, w)
}

func TestHealthWhenDatabaseFails(t *testing.T) {
	var logs bytes.Buffer
	w := httptest.NewRecorder()
	New(testConfig(&logs, errors.New("PRIVATE"))).ServeHTTP(w, newRequest("GET", "/api/health"))

	checkError(t, w, http.StatusServiceUnavailable, "database_unavailable")
	if strings.Contains(logs.String()+w.Body.String(), "PRIVATE") {
		t.Error("the original error was included in the logs or response")
	}
}

func TestUnknownRoutesAndMethods(t *testing.T) {
	h := New(testConfig(io.Discard, nil))

	w := httptest.NewRecorder()
	h.ServeHTTP(w, newRequest("GET", "/api/unknown"))
	checkError(t, w, http.StatusNotFound, "not_found")

	w = httptest.NewRecorder()
	r := newRequest("POST", "/api/health")
	r.Header.Set("Origin", testOrigin)
	h.ServeHTTP(w, r)
	checkError(t, w, http.StatusMethodNotAllowed, "method_not_allowed")
	if got := w.Header().Get("Allow"); got != "GET, HEAD" {
		t.Errorf("Allow = %q, want GET, HEAD", got)
	}
}

func TestHostCheck(t *testing.T) {
	for _, host := range []string{"", "127.0.0.1", "localhost:8080", "127.0.0.1:3000", "evil.example:8080", "127.0.0.1:8080.evil.example"} {
		for _, method := range []string{"GET", "HEAD", "POST"} {
			t.Run(method+" "+host, func(t *testing.T) {
				r := newRequest(method, "/api/health")
				r.Host = host
				r.Header.Set("Origin", testOrigin)
				w := httptest.NewRecorder()
				New(testConfig(io.Discard, nil)).ServeHTTP(w, r)
				checkError(t, w, http.StatusForbidden, "invalid_host")
			})
		}
	}
}

func TestOriginCheck(t *testing.T) {
	tests := []struct {
		name    string
		origins []string
		allowed bool
	}{
		{"frontend", []string{testOrigin}, true},
		{"missing", nil, false},
		{"empty", []string{""}, false},
		{"null", []string{"null"}, false},
		{"localhost", []string{"http://localhost:3000"}, false},
		{"another port", []string{"http://127.0.0.1:8080"}, false},
		{"another website", []string{"https://evil.example"}, false},
		{"similar address", []string{testOrigin + ".evil.example"}, false},
		{"two values", []string{testOrigin, "https://evil.example"}, false},
	}
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE", "OPTIONS"} {
		for _, tt := range tests {
			t.Run(method+" "+tt.name, func(t *testing.T) {
				called := false
				h := protect(testConfig(io.Discard, nil), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					called = true
					w.WriteHeader(http.StatusNoContent)
				}))
				r := newRequest(method, "/")
				for _, origin := range tt.origins {
					r.Header.Add("Origin", origin)
				}
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)

				if called != tt.allowed {
					t.Errorf("handler called = %t, want %t", called, tt.allowed)
				}
				if !tt.allowed {
					checkError(t, w, http.StatusForbidden, "invalid_origin")
				}
			})
		}
	}
}

func TestPanicHidesValue(t *testing.T) {
	var logs bytes.Buffer
	h := protect(testConfig(&logs, nil), http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("PRIVATE")
	}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, newRequest("GET", "/"))

	checkError(t, w, http.StatusInternalServerError, "internal_error")
	if strings.Contains(logs.String()+w.Body.String(), "PRIVATE") {
		t.Error("the panic value was included in the logs or response")
	}
	for _, want := range []string{"TestPanicHidesValue", "type=string", "status=500"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("logs don't include %q: %s", want, &logs)
		}
	}
}

func TestPanicAfterResponseStarts(t *testing.T) {
	h := protect(testConfig(io.Discard, nil), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("partial"))
		panic("PRIVATE")
	}))
	w := httptest.NewRecorder()
	defer func() {
		if v := recover(); v != http.ErrAbortHandler {
			t.Errorf("panic = %v, want http.ErrAbortHandler", v)
		}
		if got := w.Body.String(); got != "partial" {
			t.Errorf("body = %q, want no error added", got)
		}
	}()
	h.ServeHTTP(w, newRequest("GET", "/"))
}

func TestRequestLogHidesURL(t *testing.T) {
	var logs bytes.Buffer
	h := New(testConfig(&logs, nil))
	for _, path := range []string{"/api/health?search=PRIVATE", "/api/PRIVATE"} {
		h.ServeHTTP(httptest.NewRecorder(), newRequest("GET", path))
	}

	if strings.Contains(logs.String(), "PRIVATE") {
		t.Errorf("logs include the URL: %s", &logs)
	}
	if !strings.Contains(logs.String(), `route="GET /api/health"`) {
		t.Errorf("logs don't include the route: %s", &logs)
	}
}
