// Package server provides the HTTP mux and handler for the triqui proxy.
package server

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
)

// NewServer constructs an HTTP handler that routes OpenAI-compatible requests to the given Handler.
func NewServer(handler *Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/responses", handler.Responses)
	mux.HandleFunc("POST /v1/chat/completions", handler.Completions)
	mux.HandleFunc("GET /v1/models", handler.Models)
	mux.HandleFunc("/v1", handler.CatchAll)

	return logMiddleware(dumpRequestMiddleware(mux))
}

type responseRecorder struct {
	http.ResponseWriter
	status int
}

func (r *responseRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func dumpRequestMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body []byte
		if r.Body != nil {
			body, _ = io.ReadAll(r.Body)
			r.Body = io.NopCloser(bytes.NewReader(body))
		}

		var buf bytes.Buffer
		fmt.Fprintf(&buf, "%s %s %s\r\n", r.Method, r.URL.RequestURI(), r.Proto)
		fmt.Fprintf(&buf, "Host: %s\r\n", r.Host)
		_ = r.Header.Write(&buf)
		buf.WriteString("\r\n")
		if len(body) > 0 {
			buf.Write(body)
		}

		fmt.Printf("\n--- Incoming Request ---\n%s\n--- End Request ---\n\n", buf.String())

		next.ServeHTTP(w, r)
	})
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
