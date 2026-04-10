// Package server provides the HTTP mux and handler interface for the triqui proxy.
package server

import "net/http"

// Handler implements the OpenAI-compatible endpoints served by triqui.
type Handler interface {
	Completions(w http.ResponseWriter, r *http.Request)
	Models(w http.ResponseWriter, r *http.Request)
}

// NewServer constructs an HTTP handler that routes OpenAI-compatible requests to the given Handler.
func NewServer(handler Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/chat/completions", handler.Completions)
	mux.HandleFunc("GET /v1/models", handler.Models)

	return mux
}
