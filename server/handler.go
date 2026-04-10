package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Prompter resolves model IDs and sends prompts to agents.
type Prompter interface {
	Resolve(modelID string) (PromptRoute, error)
	Models() []Model
}

// PromptRoute holds the send function and underlying model name for a resolved model.
type PromptRoute interface {
	SendPrompt(ctx context.Context, in *SendPromptRequest) (<-chan SendPromptResponse, error)
}

// ContentKind distinguishes text from image content parts.
type ContentKind int

const (
	// ContentText indicates a plain text content part.
	ContentText ContentKind = iota
	// ContentImage indicates a base64-encoded image content part.
	ContentImage
)

// ContentPart is a single piece of content within a message.
type ContentPart struct {
	Kind     ContentKind
	Text     string // when Kind == ContentText
	ImageB64 string // when Kind == ContentImage
	MimeType string // when Kind == ContentImage
}

// MessagePromptRequest represents a single chat message with multi-part content.
type MessagePromptRequest struct {
	Role    string
	Content []ContentPart
}

// SendPromptRequest holds the messages for a prompt.
type SendPromptRequest struct {
	Messages []MessagePromptRequest
}

// ChunkKind distinguishes the type of response chunk.
type ChunkKind int

const (
	// ChunkText is a text chunk from the agent's response.
	ChunkText ChunkKind = iota
	// ChunkThought is a thought/reasoning chunk from the agent.
	ChunkThought
	// ChunkImage is an image chunk from the agent's response.
	ChunkImage
)

// SendPromptResponse is a single chunk of a prompt response.
type SendPromptResponse struct {
	Kind     ChunkKind
	Text     string // ChunkText and ChunkThought
	ImageB64 string // ChunkImage
	MimeType string // ChunkImage
}

// Model describes a model exposed by the proxy.
type Model struct {
	ID      string
	OwnedBy string
}

// Handler implements the OpenAI-compatible HTTP endpoints.
type Handler struct {
	prompter Prompter
}

// NewHandler creates a Handler from a Prompter.
func NewHandler(prompter Prompter) *Handler {
	return &Handler{prompter: prompter}
}

// --- Request types ---

// responsesRequest is the request body for POST /v1/responses.
type responsesRequest struct {
	Model        string          `json:"model"`
	Input        json.RawMessage `json:"input"`
	Instructions *string         `json:"instructions,omitempty"`
	Stream       bool            `json:"stream"`
}

// inputItem is a single element in the input array.
type inputItem struct {
	Type    string          `json:"type"`
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

// inputContentPart is a structured content part within a message.
type inputContentPart struct {
	Type     string `json:"type"`
	Text     string `json:"text"`
	ImageURL string `json:"image_url"`
}

// --- Response types ---

type responseObject struct {
	ID               string       `json:"id"`
	Object           string       `json:"object"`
	CreatedAt        int64        `json:"created_at"`
	CompletedAt      *int64       `json:"completed_at,omitempty"`
	Status           string       `json:"status"`
	Error            *errorDetail `json:"error"`
	IncompleteDetail any          `json:"incomplete_details"`
	Model            string       `json:"model"`
	Output           []outputItem `json:"output"`
	Usage            usageObject  `json:"usage"`
}

type outputItem struct {
	ID      string          `json:"id"`
	Type    string          `json:"type"`
	Role    string          `json:"role"`
	Status  string          `json:"status"`
	Content []outputContent `json:"content"`
}

type outputContent struct {
	Type        string `json:"type"`
	Text        string `json:"text,omitempty"`
	Annotations []any  `json:"annotations"`
	ImageURL    string `json:"image_url,omitempty"`
}

type usageObject struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
	TotalTokens  int `json:"total_tokens"`
}

type errorDetail struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

type errorResponse struct {
	Error errorDetail `json:"error"`
}

// --- SSE event types ---

type responseEvent struct {
	SequenceNumber int            `json:"sequence_number"`
	Type           string         `json:"type"`
	Response       responseObject `json:"response"`
}

type outputItemEvent struct {
	SequenceNumber int        `json:"sequence_number"`
	Type           string     `json:"type"`
	OutputIndex    int        `json:"output_index"`
	Item           outputItem `json:"item"`
}

type contentPartEvent struct {
	SequenceNumber int           `json:"sequence_number"`
	Type           string        `json:"type"`
	ItemID         string        `json:"item_id"`
	OutputIndex    int           `json:"output_index"`
	ContentIndex   int           `json:"content_index"`
	Part           outputContent `json:"part"`
}

type textDeltaEvent struct {
	SequenceNumber int    `json:"sequence_number"`
	Type           string `json:"type"`
	ItemID         string `json:"item_id"`
	OutputIndex    int    `json:"output_index"`
	ContentIndex   int    `json:"content_index"`
	Delta          string `json:"delta"`
}

type textDoneEvent struct {
	SequenceNumber int    `json:"sequence_number"`
	Type           string `json:"type"`
	ItemID         string `json:"item_id"`
	OutputIndex    int    `json:"output_index"`
	ContentIndex   int    `json:"content_index"`
	Text           string `json:"text"`
}

// --- Models response types ---

type modelsResponse struct {
	Object string      `json:"object"`
	Data   []modelData `json:"data"`
}

type modelData struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
}

// --- Helper functions ---

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("failed to write JSON response", "error", err)
	}
}

func writeError(w http.ResponseWriter, status int, errType string, msg string) {
	writeJSON(w, status, errorResponse{
		Error: errorDetail{
			Type:    errType,
			Message: msg,
		},
	})
}

func writeSSE(w http.ResponseWriter, event string, data any) {
	b, err := json.Marshal(data)
	if err != nil {
		slog.Error("failed to marshal SSE data", "error", err)
		return
	}
	fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
}

// --- parseInput ---

func parseImageURL(imageURL string) (b64, mimeType string, err error) {
	// Expected format: data:image/png;base64,iVBORw0KGgo=
	if !strings.HasPrefix(imageURL, "data:") {
		return "", "", errors.New("parseImageURL: unsupported image URL scheme, only data URIs are supported")
	}

	// Remove "data:" prefix
	rest := imageURL[len("data:"):]

	// Split on comma to separate header from data
	commaIdx := strings.Index(rest, ",")
	if commaIdx < 0 {
		return "", "", errors.New("parseImageURL: malformed data URI, missing comma separator")
	}

	header := rest[:commaIdx]
	data := rest[commaIdx+1:]

	// header should be like "image/png;base64"
	if !strings.HasSuffix(header, ";base64") {
		return "", "", errors.New("parseImageURL: data URI must use base64 encoding")
	}

	mime := strings.TrimSuffix(header, ";base64")
	if mime == "" {
		return "", "", errors.New("parseImageURL: missing MIME type in data URI")
	}

	return data, mime, nil
}

func parseInput(raw json.RawMessage, instructions *string) ([]MessagePromptRequest, error) {
	var msgs []MessagePromptRequest

	// Prepend developer/instructions message if provided.
	if instructions != nil && *instructions != "" {
		msgs = append(msgs, MessagePromptRequest{
			Role:    "developer",
			Content: []ContentPart{{Kind: ContentText, Text: *instructions}},
		})
	}

	// If raw is empty or null, return just instructions (if any).
	if len(raw) == 0 || string(raw) == "null" {
		return msgs, nil
	}

	// Try unmarshal as string first.
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		msgs = append(msgs, MessagePromptRequest{
			Role:    "user",
			Content: []ContentPart{{Kind: ContentText, Text: s}},
		})
		return msgs, nil
	}

	// Try unmarshal as array of inputItems.
	var items []inputItem
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("parseInput: input must be a string or array of message objects: %w", err)
	}

	for _, item := range items {
		msg := MessagePromptRequest{Role: item.Role}

		// Try content as string.
		var contentStr string
		if err := json.Unmarshal(item.Content, &contentStr); err == nil {
			msg.Content = []ContentPart{{Kind: ContentText, Text: contentStr}}
			msgs = append(msgs, msg)
			continue
		}

		// Try content as array of content parts.
		var parts []inputContentPart
		if err := json.Unmarshal(item.Content, &parts); err != nil {
			return nil, fmt.Errorf("parseInput: content must be a string or array of content parts: %w", err)
		}

		for _, p := range parts {
			switch p.Type {
			case "input_text", "text":
				msg.Content = append(msg.Content, ContentPart{Kind: ContentText, Text: p.Text})
			case "input_image":
				b64, mime, err := parseImageURL(p.ImageURL)
				if err != nil {
					return nil, fmt.Errorf("parseInput: %w", err)
				}
				msg.Content = append(msg.Content, ContentPart{Kind: ContentImage, ImageB64: b64, MimeType: mime})
			default:
				// Skip unknown content part types.
			}
		}

		msgs = append(msgs, msg)
	}

	return msgs, nil
}

// --- Handlers ---

// Models handles GET /v1/models.
func (h *Handler) Models(w http.ResponseWriter, _ *http.Request) {
	models := h.prompter.Models()
	now := time.Now().Unix()

	data := make([]modelData, len(models))
	for i, m := range models {
		data[i] = modelData{
			ID:      m.ID,
			Object:  "model",
			Created: now,
			OwnedBy: m.OwnedBy,
		}
	}

	writeJSON(w, http.StatusOK, modelsResponse{
		Object: "list",
		Data:   data,
	})
}

// Responses handles POST /v1/responses.
func (h *Handler) Responses(w http.ResponseWriter, r *http.Request) {
	var req responsesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request_error",
			fmt.Sprintf("invalid JSON body: %v", err))
		return
	}

	if req.Model == "" {
		writeError(w, http.StatusBadRequest, "invalid_request_error", "model is required")
		return
	}

	msgs, err := parseInput(req.Input, req.Instructions)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request_error", err.Error())
		return
	}

	pr, err := h.prompter.Resolve(req.Model)
	if err != nil {
		writeError(w, http.StatusNotFound, "model_not_found",
			fmt.Sprintf("model %q not found: %v", req.Model, err))
		return
	}

	resCh, err := pr.SendPrompt(r.Context(), &SendPromptRequest{Messages: msgs})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error",
			fmt.Sprintf("failed to send prompt: %v", err))
		return
	}

	if req.Stream {
		h.responsesWriteStream(w, req.Model, resCh)
	} else {
		h.responsesWriteNonStream(w, req.Model, resCh)
	}
}

// responsesWriteNonStream collects all chunks and writes a complete JSON response.
func (h *Handler) responsesWriteNonStream(w http.ResponseWriter, model string, ch <-chan SendPromptResponse) {
	var textBuilder strings.Builder
	var imageContents []outputContent

	for chunk := range ch {
		switch chunk.Kind {
		case ChunkText:
			textBuilder.WriteString(chunk.Text)
		case ChunkThought:
			// Ignored in non-stream responses per spec.
		case ChunkImage:
			imageContents = append(imageContents, outputContent{
				Type:     "output_image",
				ImageURL: fmt.Sprintf("data:%s;base64,%s", chunk.MimeType, chunk.ImageB64),
			})
		}
	}

	now := time.Now().Unix()
	respID := "resp_" + uuid.NewString()
	msgID := "msg_" + uuid.NewString()

	var content []outputContent
	text := textBuilder.String()
	if text != "" {
		content = append(content, outputContent{
			Type:        "output_text",
			Text:        text,
			Annotations: []any{},
		})
	}
	content = append(content, imageContents...)

	completedAt := now
	resp := responseObject{
		ID:          respID,
		Object:      "response",
		CreatedAt:   now,
		CompletedAt: &completedAt,
		Status:      "completed",
		Model:       model,
		Output: []outputItem{
			{
				ID:      msgID,
				Type:    "message",
				Role:    "assistant",
				Status:  "completed",
				Content: content,
			},
		},
		Usage: usageObject{},
	}

	writeJSON(w, http.StatusOK, resp)
}

// streamState holds the mutable state for an SSE streaming response.
type streamState struct {
	w      http.ResponseWriter
	respID string
	msgID  string
	model  string
	now    int64
	seq    int
}

func (s *streamState) nextSeq() int {
	n := s.seq
	s.seq++
	return n
}

// writeStreamOpening emits the fixed opening events: created, in_progress, output_item.added, content_part.added.
func (s *streamState) writeStreamOpening() {
	baseResp := responseObject{
		ID: s.respID, Object: "response", CreatedAt: s.now,
		Status: "in_progress", Model: s.model, Output: []outputItem{}, Usage: usageObject{},
	}

	writeSSE(s.w, "response.created", responseEvent{SequenceNumber: s.nextSeq(), Type: "response.created", Response: baseResp})
	writeSSE(s.w, "response.in_progress", responseEvent{SequenceNumber: s.nextSeq(), Type: "response.in_progress", Response: baseResp})

	emptyMsg := outputItem{ID: s.msgID, Type: "message", Role: "assistant", Status: "in_progress", Content: []outputContent{}}
	writeSSE(s.w, "response.output_item.added", outputItemEvent{SequenceNumber: s.nextSeq(), Type: "response.output_item.added", OutputIndex: 0, Item: emptyMsg})

	emptyPart := outputContent{Type: "output_text", Text: "", Annotations: []any{}}
	writeSSE(s.w, "response.content_part.added", contentPartEvent{SequenceNumber: s.nextSeq(), Type: "response.content_part.added", ItemID: s.msgID, OutputIndex: 0, ContentIndex: 0, Part: emptyPart})
}

// writeStreamClosing emits the fixed closing events after all chunks have been consumed.
func (s *streamState) writeStreamClosing(fullText string, imageContents []outputContent) {
	writeSSE(s.w, "response.output_text.done", textDoneEvent{SequenceNumber: s.nextSeq(), Type: "response.output_text.done", ItemID: s.msgID, OutputIndex: 0, ContentIndex: 0, Text: fullText})

	donePart := outputContent{Type: "output_text", Text: fullText, Annotations: []any{}}
	writeSSE(s.w, "response.content_part.done", contentPartEvent{SequenceNumber: s.nextSeq(), Type: "response.content_part.done", ItemID: s.msgID, OutputIndex: 0, ContentIndex: 0, Part: donePart})

	var content []outputContent
	if fullText != "" {
		content = append(content, outputContent{Type: "output_text", Text: fullText, Annotations: []any{}})
	}
	content = append(content, imageContents...)

	doneMsg := outputItem{ID: s.msgID, Type: "message", Role: "assistant", Status: "completed", Content: content}
	writeSSE(s.w, "response.output_item.done", outputItemEvent{SequenceNumber: s.nextSeq(), Type: "response.output_item.done", OutputIndex: 0, Item: doneMsg})

	completedAt := time.Now().Unix()
	completedResp := responseObject{
		ID: s.respID, Object: "response", CreatedAt: s.now, CompletedAt: &completedAt,
		Status: "completed", Model: s.model, Output: []outputItem{doneMsg}, Usage: usageObject{},
	}
	writeSSE(s.w, "response.completed", responseEvent{SequenceNumber: s.nextSeq(), Type: "response.completed", Response: completedResp})
}

// responsesWriteStream writes SSE events as chunks arrive from the prompt response channel.
func (h *Handler) responsesWriteStream(w http.ResponseWriter, model string, ch <-chan SendPromptResponse) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	s := &streamState{
		w: w, respID: "resp_" + uuid.NewString(), msgID: "msg_" + uuid.NewString(),
		model: model, now: time.Now().Unix(),
	}

	s.writeStreamOpening()

	var textBuilder strings.Builder
	var imageContents []outputContent

	for chunk := range ch {
		switch chunk.Kind {
		case ChunkText:
			textBuilder.WriteString(chunk.Text)
			writeSSE(w, "response.output_text.delta", textDeltaEvent{
				SequenceNumber: s.nextSeq(), Type: "response.output_text.delta",
				ItemID: s.msgID, OutputIndex: 0, ContentIndex: 0, Delta: chunk.Text,
			})
		case ChunkThought:
			// Accumulated but not streamed per spec.
		case ChunkImage:
			imageContents = append(imageContents, outputContent{
				Type:     "output_image",
				ImageURL: fmt.Sprintf("data:%s;base64,%s", chunk.MimeType, chunk.ImageB64),
			})
		}
	}

	s.writeStreamClosing(textBuilder.String(), imageContents)
}
