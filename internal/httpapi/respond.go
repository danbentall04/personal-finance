package httpapi

import (
	"encoding/json"
	"net/http"
)

// errorResponse is the JSON format for every API error.
type errorResponse struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	// Code is a fixed value for the frontend to check.
	Code string `json:"code"`
	// Message is safe to show to the user. It must never include imported
	// values or the text of an internal error.
	Message string `json:"message"`
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorResponse{Error: errorBody{Code: code, Message: message}})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	// Encode before sending the status, so an encoding error can still return
	// a 500 response.
	data, err := json.Marshal(body)
	if err != nil {
		status = http.StatusInternalServerError
		data = []byte(`{"error":{"code":"internal_error","message":"Something went wrong."}}`)
	}

	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	// If this fails, the client has usually disconnected.
	_, _ = w.Write(data)
}

// jsonErrors replaces ServeMux's plain-text 404 and 405 responses with JSON.
// A catch-all "/" route wouldn't work, as it would turn every 405 into a 404.
func jsonErrors(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h, pattern := mux.Handler(r)
		if pattern != "" {
			// Use the mux, not h, because the mux also sets r.Pattern and the
			// path values.
			mux.ServeHTTP(w, r)
			return
		}

		// No route matched, so h is ServeMux's own error handler. Run it
		// without sending its response to get the status and Allow header.
		probe := &discardWriter{header: make(http.Header)}
		h.ServeHTTP(probe, r)
		if probe.status == http.StatusMethodNotAllowed {
			w.Header().Set("Allow", probe.header.Get("Allow"))
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "This method isn't supported here.")
			return
		}
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
	})
}

// discardWriter keeps a response's status and headers, but not its body.
type discardWriter struct {
	header http.Header
	status int
}

func (w *discardWriter) Header() http.Header         { return w.header }
func (w *discardWriter) WriteHeader(status int)      { w.status = status }
func (w *discardWriter) Write(b []byte) (int, error) { return len(b), nil }
