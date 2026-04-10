package server

import "net/http"

type Handler interface {
	Completions(w http.ResponseWriter, r *http.Request)
	Models(w http.ResponseWriter, r *http.Request)
}

func NewServer(handler Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/chat/completions", handler.Completions)
	mux.HandleFunc("GET /v1/models",handler.Models)

	return mux
}
