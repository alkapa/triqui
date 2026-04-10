// Package server provides the HTTP mux and handler for the triqui proxy.
package server

import (
	"log/slog"
	"net/http"
	"time"
)

// NewServer constructs an HTTP handler that routes OpenAI-compatible requests to the given Handler.
func NewServer(handler *Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/responses", handler.Responses)
	mux.HandleFunc("GET /v1/models", handler.Models)

	return logMiddleware(mux)
}

type responseRecorder struct {
	http.ResponseWriter
	status int
}

func (r *responseRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func logMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &responseRecorder{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(rec, r)

		slog.Info("http request", //nolint:gosec // logged values are standard HTTP metadata, not user-controlled injection vectors
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration", time.Since(start),
			"remote", r.RemoteAddr,
		)
	})
}
