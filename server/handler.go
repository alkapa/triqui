package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// Prompter resolves model IDs and sends prompts to agents.
type Prompter interface {
	Resolve(modelID string) (PromptRoute, error)
	AllModels() []ModelInfo
}

// PromptRoute holds the send function and underlying model name for a resolved model.
type PromptRoute struct {
	SendPrompt func(ctx context.Context, model string, messages []Message) (<-chan string, error)
	Model      string
}

// ModelInfo describes a model exposed by the proxy.
type ModelInfo struct {
	ID      string
	OwnedBy string
}

// Handler implements the OpenAI-compatible HTTP endpoints.
type Handler struct {
	models   []ModelObject
	prompter Prompter
}

// NewHandler creates a Handler from a Prompter.
func NewHandler(prompter Prompter) *Handler {
	var models []ModelObject
	now := time.Now().Unix()
	for _, m := range prompter.AllModels() {
		models = append(models, ModelObject{
			ID:      m.ID,
			Object:  "model",
			Created: now,
			OwnedBy: m.OwnedBy,
		})
	}
	return &Handler{
		models:   models,
		prompter: prompter,
	}
}

// Models handles GET /v1/models.
func (h *Handler) Models(w http.ResponseWriter, _ *http.Request) {
	slog.Info("models request", "count", len(h.models))
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(ModelsResponse{
		Object: "list",
		Data:   h.models,
	})
}

// Completions handles POST /v1/chat/completions.
func (h *Handler) Completions(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	var req ChatCompletionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		slog.Warn("completions: invalid JSON", "error", err)
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}

	slog.Info("completions request",
		"model", req.Model,
		"messages", len(req.Messages),
		"stream", req.Stream,
	)

	if len(req.Messages) == 0 {
		slog.Warn("completions: empty messages", "model", req.Model)
		writeError(w, http.StatusBadRequest, "messages must not be empty")
		return
	}

	route, err := h.prompter.Resolve(req.Model)
	if err != nil {
		slog.Warn("completions: model not found", "model", req.Model, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	msgs := make([]Message, len(req.Messages))
	copy(msgs, req.Messages)

	chunks, promptErr := route.SendPrompt(r.Context(), route.Model, msgs)
	if promptErr != nil {
		slog.Error("completions: prompt failed", "model", req.Model, "error", promptErr)
		writeError(w, http.StatusInternalServerError, "prompt failed: "+promptErr.Error())
		return
	}

	id := generateID()

	if req.Stream {
		h.writeStream(w, id, req.Model, chunks)
	} else {
		h.writeNonStream(w, id, req.Model, chunks)
	}

	slog.Info("completions complete",
		"id", id,
		"model", req.Model,
		"stream", req.Stream,
		"duration", time.Since(start),
	)
}

func (h *Handler) writeNonStream(w http.ResponseWriter, id string, model string, chunks <-chan string) {
	var b strings.Builder
	for chunk := range chunks {
		b.WriteString(chunk)
	}
	content := b.String()

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(ChatCompletionResponse{
		ID:      id,
		Object:  "chat.completion",
		Created: time.Now().Unix(),
		Model:   model,
		Choices: []Choice{
			{
				Index:        0,
				Message:      Message{Role: "assistant", Content: content},
				FinishReason: "stop",
			},
		},
	})
}

func (h *Handler) writeStream(w http.ResponseWriter, id string, model string, chunks <-chan string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming not supported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	created := time.Now().Unix()

	// First chunk: role
	first := ChatCompletionChunk{
		ID:      id,
		Object:  "chat.completion.chunk",
		Created: created,
		Model:   model,
		Choices: []ChunkChoice{
			{Index: 0, Delta: Delta{Role: "assistant"}},
		},
	}
	writeSSE(w, first)
	flusher.Flush()

	// Content chunks
	for text := range chunks {
		chunk := ChatCompletionChunk{
			ID:      id,
			Object:  "chat.completion.chunk",
			Created: created,
			Model:   model,
			Choices: []ChunkChoice{
				{Index: 0, Delta: Delta{Content: text}},
			},
		}
		writeSSE(w, chunk)
		flusher.Flush()
	}

	// Final chunk
	stop := "stop"
	final := ChatCompletionChunk{
		ID:      id,
		Object:  "chat.completion.chunk",
		Created: created,
		Model:   model,
		Choices: []ChunkChoice{
			{Index: 0, Delta: Delta{}, FinishReason: &stop},
		},
	}
	writeSSE(w, final)
	fmt.Fprintf(w, "data: [DONE]\n\n")
	flusher.Flush()
}

func writeSSE(w http.ResponseWriter, v any) {
	data, _ := json.Marshal(v)
	fmt.Fprintf(w, "data: %s\n\n", data)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	slog.Warn("http error response", "status", status, "message", msg)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(ErrorResponse{
		Error: ErrorDetail{
			Message: msg,
			Type:    "invalid_request_error",
			Code:    http.StatusText(status),
		},
	})
}

func generateID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return fmt.Sprintf("chatcmpl-%x", b)
}
