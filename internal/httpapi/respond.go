package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
)

// maxJSONBody is the largest JSON request body accepted. File uploads will have
// their own limit.
const maxJSONBody = 64 << 10 // 64 KB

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
	// Fields lists problems with specific fields or file rows. omitempty
	// leaves it out of the JSON when it's empty.
	Fields []fieldError `json:"fields,omitempty"`
	// Total is the number of problems found, when Fields only lists some of
	// them.
	Total int `json:"total,omitempty"`
}

type fieldError struct {
	// Line is the line in an uploaded file. It's left out for form fields and
	// problems with the whole file.
	Line int `json:"line,omitempty"`
	// Field is a form field or file column, or "" for the whole row or file.
	Field  string `json:"field"`
	Reason string `json:"reason"`
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorResponse{Error: errorBody{Code: code, Message: message}})
}

func writeFieldError(w http.ResponseWriter, field, reason string) {
	writeJSON(w, http.StatusUnprocessableEntity, errorResponse{Error: errorBody{
		Code:    "invalid_input",
		Message: "Check the highlighted fields.",
		Fields:  []fieldError{{Field: field, Reason: reason}},
	}})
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

// readJSON decodes a request body containing one JSON object into dst. If it
// returns false, it has already sent an error response.
func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Send the request as JSON.")
		return false
	}

	// Stops reading once the limit is reached, so large bodies can't use up
	// memory.
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBody)
	dec := json.NewDecoder(r.Body)
	// Like strong parameters, but it rejects unknown fields instead of
	// ignoring them.
	dec.DisallowUnknownFields()

	err = dec.Decode(dst)
	if err == nil {
		// Reject anything after the first JSON value.
		if dec.Decode(&struct{}{}) != io.EOF {
			err = errors.New("unexpected data after JSON")
		}
	}
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "request_too_large", "The request is too large.")
			return false
		}
		// Decoding errors can include values from the request, so don't
		// return or log their text.
		writeError(w, http.StatusBadRequest, "invalid_json", "The request isn't valid JSON for this action.")
		return false
	}
	return true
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
