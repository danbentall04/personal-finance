package httpapi

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime"
	"time"
)

// requireHost rejects requests sent to an unexpected host name. This protects
// against DNS rebinding, where another website makes its own domain point to
// 127.0.0.1 so the browser lets it read the API's responses.
func requireHost(host string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			writeError(w, http.StatusForbidden, "invalid_host", "This host isn't allowed.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireOrigin requires the frontend's Origin on every request except GET and
// HEAD, so those handlers must never change data. Browsers don't let websites
// fake this header. This is stricter than http.CrossOriginProtection, which
// allows requests that don't include any of the browser's origin headers.
func requireOrigin(origin string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			// Get would ignore any extra Origin headers, so check them all.
			values := r.Header.Values("Origin")
			if len(values) != 1 || values[0] != origin {
				writeError(w, http.StatusForbidden, "invalid_origin", "This origin isn't allowed.")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// recoverPanics returns a JSON error after a panic. net/http would log the
// panic value, which could include financial data. This only logs its type and
// where it happened.
func recoverPanics(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			// net/http uses this value to stop a response without logging it.
			if v == http.ErrAbortHandler {
				panic(v)
			}
			logger.ErrorContext(r.Context(), "panic",
				slog.String("type", fmt.Sprintf("%T", v)),
				slog.Any("stack", callers()))

			// If the response has already started, it can't become a valid
			// error response, so close the connection instead.
			if rec, ok := w.(*statusRecorder); ok && rec.status != 0 {
				panic(http.ErrAbortHandler)
			}
			writeError(w, http.StatusInternalServerError, "internal_error", "Something went wrong.")
		}()
		next.ServeHTTP(w, r)
	})
}

// callers returns the functions and line numbers that led to a panic. Unlike
// debug.Stack, it leaves out function arguments, which could include amounts.
func callers() []string {
	pcs := make([]uintptr, 32)
	// Skip runtime.Callers, this function and the deferred function.
	frames := runtime.CallersFrames(pcs[:runtime.Callers(3, pcs)])
	var stack []string
	for {
		frame, more := frames.Next()
		stack = append(stack, fmt.Sprintf("%s:%d", frame.Function, frame.Line))
		if !more {
			return stack
		}
	}
}

// logRequests logs the matching route, not the URL, because URLs can include
// search text or other private values.
func logRequests(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		// A deferred call still runs if the handler stops with a panic.
		defer func() {
			status := rec.status
			if status == 0 {
				status = http.StatusOK
			}
			// ServeMux sets Pattern on this same request, so it's available
			// here. It's empty if the request was rejected or didn't match.
			logger.InfoContext(r.Context(), "request",
				slog.String("route", r.Pattern),
				slog.Int("status", status),
				slog.Duration("duration", time.Since(start)))
		}()
		next.ServeHTTP(rec, r)
	})
}

// statusRecorder saves the response status. Embedding ResponseWriter gives it
// the other methods it needs.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController use features of the original writer.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
