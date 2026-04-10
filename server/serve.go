// Package server provides the HTTP mux and handler for the triqui proxy.
package server

import "net/http"

// NewServer constructs an HTTP handler that routes OpenAI-compatible requests to the given Handler.
func NewServer(handler *Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/chat/completions", handler.Completions)
	mux.HandleFunc("GET /v1/models", handler.Models)

	return mux
}
