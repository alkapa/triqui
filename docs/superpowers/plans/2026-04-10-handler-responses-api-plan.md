# Handler — OpenAI Responses API Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Implement `POST /v1/responses` and `GET /v1/models` in `server/handler.go`, with supporting changes to `server/acp/agent.go` and `server/acp/router.go`, so triqui translates OpenAI Responses API requests to ACP and streams back responses.

**Architecture:** The handler parses the OpenAI request, converts polymorphic `input` into `MessagePromptRequest` with `ContentPart` items (text/image), passes them through the `Prompter` interface to ACP agents via the router, and translates the chunked agent output (`ChunkText`/`ChunkThought`/`ChunkImage`) into OpenAI Responses JSON or SSE events.

**Tech Stack:** Go 1.26, `github.com/coder/acp-go-sdk`, `github.com/google/uuid`, `github.com/stretchr/testify`

**Spec:** `docs/superpowers/specs/2026-04-10-handler-responses-api-design.md`

---

### Task 1: Add dependencies

**Files:**
- Modify: `go.mod`

- [ ] **Step 1: Add uuid and testify**

```bash
go get github.com/google/uuid
go get github.com/stretchr/testify
```

- [ ] **Step 2: Tidy**

```bash
go mod tidy
```

- [ ] **Step 3: Verify build**

```bash
go build ./...
```

Expected: no errors.

- [ ] **Step 4: Commit**

```bash
git add go.mod go.sum
git commit -m "chore: add uuid and testify dependencies"
```

---

### Task 2: Update intermediate types in `handler.go`

Replace the stub types with the full types from the spec. This task only changes type definitions and interfaces — no method implementations yet.

**Files:**
- Modify: `server/handler.go:1-47`

- [ ] **Step 1: Write the failing test**

Create `server/handler_test.go` with a compilation test for the new types:

```go
package server

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestContentPartTextCreation(t *testing.T) {
	part := ContentPart{
		Kind: ContentText,
		Text: "hello",
	}
	assert.Equal(t, ContentText, part.Kind)
	assert.Equal(t, "hello", part.Text)
}

func TestContentPartImageCreation(t *testing.T) {
	part := ContentPart{
		Kind:     ContentImage,
		ImageB64: "iVBORw0KGgo=",
		MimeType: "image/png",
	}
	assert.Equal(t, ContentImage, part.Kind)
	assert.Equal(t, "iVBORw0KGgo=", part.ImageB64)
	assert.Equal(t, "image/png", part.MimeType)
}

func TestSendPromptResponseChunkKinds(t *testing.T) {
	chunks := []SendPromptResponse{
		{Kind: ChunkText, Text: "hello"},
		{Kind: ChunkThought, Text: "thinking..."},
		{Kind: ChunkImage, ImageB64: "data", MimeType: "image/png"},
	}
	assert.Equal(t, ChunkText, chunks[0].Kind)
	assert.Equal(t, ChunkThought, chunks[1].Kind)
	assert.Equal(t, ChunkImage, chunks[2].Kind)
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./server/ -run TestContentPart -v
```

Expected: FAIL — `ContentPart`, `ContentText`, `ContentImage` undefined.

- [ ] **Step 3: Replace the types section in `handler.go`**

Replace lines 1-47 of `server/handler.go` with:

```go
package server

import (
	"context"
	"net/http"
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

// ContentKind discriminates text vs image content parts in requests.
type ContentKind int

const (
	ContentText  ContentKind = iota
	ContentImage
)

// ContentPart is a single piece of content within a message (text or image).
type ContentPart struct {
	Kind     ContentKind
	Text     string // when Kind == ContentText
	ImageB64 string // when Kind == ContentImage
	MimeType string // when Kind == ContentImage
}

// SendPromptRequest carries the parsed messages to the agent layer.
type SendPromptRequest struct {
	Messages []MessagePromptRequest
}

// MessagePromptRequest is a single message with a role and heterogeneous content.
type MessagePromptRequest struct {
	Role    string
	Content []ContentPart
}

// ChunkKind discriminates text, thought, and image chunks in responses.
type ChunkKind int

const (
	ChunkText    ChunkKind = iota // agent text output
	ChunkThought                  // agent reasoning/thought
	ChunkImage                    // agent image output
)

// SendPromptResponse is a single chunk from the agent.
type SendPromptResponse struct {
	Kind     ChunkKind
	Text     string // ChunkText and ChunkThought
	ImageB64 string // ChunkImage
	MimeType string // ChunkImage
}

// Model describes a model exposed by the proxy.
type Model struct {
	ID       string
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
```

Keep everything below line 47 (the stubs for Models, ResponsesRequest, Responses, etc.) as-is for now.

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./server/ -run TestContentPart -v
go test ./server/ -run TestSendPromptResponse -v
```

Expected: PASS.

- [ ] **Step 5: Verify build**

```bash
go build ./...
```

Expected: FAIL — `router.go` will break because `Message` type changed. That's expected; we fix it in Task 4.

- [ ] **Step 6: Commit**

```bash
git add server/handler.go server/handler_test.go
git commit -m "feat: add ContentPart, ChunkKind, and updated intermediate types to handler"
```

---

### Task 3: Update `agent.go` — typed chunks channel

Change `chunks` from `chan string` to `chan Chunk` and capture text, thought, and image updates.

**Files:**
- Modify: `server/acp/agent.go:20-26,42-49,93-105,153-204`

- [ ] **Step 1: Define the `Chunk` type and update the `Agent` struct**

In `server/acp/agent.go`, replace the `Agent` struct (lines 20-26) with:

```go
// ChunkKind discriminates the type of content in a Chunk.
type ChunkKind int

const (
	ChunkText    ChunkKind = iota // agent text output
	ChunkThought                  // agent reasoning/thought
	ChunkImage                    // agent image output
)

// Chunk is a single piece of output from the agent.
type Chunk struct {
	Kind     ChunkKind
	Text     string // ChunkText and ChunkThought
	ImageB64 string // ChunkImage
	MimeType string // ChunkImage
}

// Agent wraps an ACP subprocess and implements acp.Client in deny-all mode.
type Agent struct {
	name   string
	conn   *acpsdk.ClientSideConnection
	cmd    *exec.Cmd
	mu     sync.Mutex
	chunks chan Chunk
}
```

- [ ] **Step 2: Update `SessionUpdate` to capture text, thought, and image**

Replace lines 42-49 with:

```go
// SessionUpdate captures text, thought, and image chunks from agent messages.
func (a *Agent) SessionUpdate(_ context.Context, params acpsdk.SessionNotification) error {
	u := params.Update
	if u.AgentMessageChunk != nil {
		c := u.AgentMessageChunk.Content
		if c.Text != nil {
			a.chunks <- Chunk{Kind: ChunkText, Text: c.Text.Text}
		}
		if c.Image != nil {
			a.chunks <- Chunk{Kind: ChunkImage, ImageB64: c.Image.Data, MimeType: c.Image.MimeType}
		}
	}
	if u.AgentThoughtChunk != nil && u.AgentThoughtChunk.Content.Text != nil {
		a.chunks <- Chunk{Kind: ChunkThought, Text: u.AgentThoughtChunk.Content.Text.Text}
	}
	return nil
}
```

- [ ] **Step 3: Remove old `Message` type and `buildPromptText`**

Delete the `Message` struct (lines 93-97) and `buildPromptText` function (lines 99-105). These are replaced by `ContentPart`-based translation in the router.

- [ ] **Step 4: Update `SendPrompt` to use `[]acpsdk.ContentBlock` directly and `chan Chunk`**

Replace the `SendPrompt` method (lines 153-204) with:

```go
// SendPrompt creates a new ACP session, sets the model, and sends a prompt.
// It returns a channel of Chunks that will be closed when the response is complete.
func (a *Agent) SendPrompt(ctx context.Context, model string, blocks []acpsdk.ContentBlock) (<-chan Chunk, error) {
	slog.Info("send prompt", "agent", a.name, "model", model, "blocks", len(blocks))
	a.mu.Lock()

	ch := make(chan Chunk, 100)
	a.chunks = ch

	sess, err := a.conn.NewSession(ctx, acpsdk.NewSessionRequest{
		Cwd:        mustCwd(),
		McpServers: []acpsdk.McpServer{},
	})
	if err != nil {
		a.chunks = nil
		a.mu.Unlock()
		slog.Error("new session failed", "agent", a.name, "error", err)
		return nil, fmt.Errorf("new session: %w", err)
	}
	slog.Info("session created", "agent", a.name, "session_id", sess.SessionId)

	if _, setErr := a.conn.SetSessionModel(ctx, acpsdk.SetSessionModelRequest{
		SessionId: sess.SessionId,
		ModelId:   acpsdk.ModelId(model),
	}); setErr != nil {
		a.chunks = nil
		a.mu.Unlock()
		slog.Error("set model failed", "agent", a.name, "model", model, "error", setErr)
		return nil, fmt.Errorf("set model: %w", setErr)
	}
	slog.Debug("model set", "agent", a.name, "model", model, "session_id", sess.SessionId)

	go func() {
		defer func() {
			close(ch)
			a.chunks = nil
			a.mu.Unlock()
			slog.Info("prompt complete", "agent", a.name, "session_id", sess.SessionId)
		}()
		_, promptErr := a.conn.Prompt(ctx, acpsdk.PromptRequest{
			SessionId: sess.SessionId,
			Prompt:    blocks,
		})
		if promptErr != nil {
			slog.Error("prompt error", "agent", a.name, "session_id", sess.SessionId, "error", promptErr)
		}
	}()

	return ch, nil
}
```

Key changes: accepts `[]acpsdk.ContentBlock` instead of `[]Message`, returns `<-chan Chunk` instead of `<-chan string`.

- [ ] **Step 5: Verify the file compiles standalone**

```bash
go vet ./server/acp/
```

Expected: may fail because `router.go` still references old types. That's OK — fixed in Task 4.

- [ ] **Step 6: Commit**

```bash
git add server/acp/agent.go
git commit -m "feat: agent captures text, thought, and image chunks via typed Chunk channel"
```

---

### Task 4: Update `router.go` — translate ContentPart to ContentBlock

Update `PromptRoute.SendPrompt` to translate `ContentPart` → `acpsdk.ContentBlock` and `Chunk` → `SendPromptResponse`.

**Files:**
- Modify: `server/acp/router.go:76-118`

- [ ] **Step 1: Rewrite `SendPrompt` in `PromptRoute`**

Replace lines 95-144 with:

```go
// SendPrompt translates ContentParts to ACP ContentBlocks, calls the agent, and
// converts Chunks back to SendPromptResponses.
func (p *PromptRoute) SendPrompt(ctx context.Context, in *server.SendPromptRequest) (<-chan server.SendPromptResponse, error) {
	var blocks []acpsdk.ContentBlock
	for _, msg := range in.Messages {
		for _, part := range msg.Content {
			switch part.Kind {
			case server.ContentText:
				blocks = append(blocks, acpsdk.TextBlock(fmt.Sprintf("[%s] %s", msg.Role, part.Text)))
			case server.ContentImage:
				blocks = append(blocks, acpsdk.ImageBlock(part.ImageB64, part.MimeType))
			}
		}
	}

	agentCh, err := p.agent.SendPrompt(ctx, p.model, blocks)
	if err != nil {
		return nil, err
	}

	out := make(chan server.SendPromptResponse)
	go func() {
		defer close(out)
		for chunk := range agentCh {
			var resp server.SendPromptResponse
			switch chunk.Kind {
			case ChunkText:
				resp = server.SendPromptResponse{Kind: server.ChunkText, Text: chunk.Text}
			case ChunkThought:
				resp = server.SendPromptResponse{Kind: server.ChunkThought, Text: chunk.Text}
			case ChunkImage:
				resp = server.SendPromptResponse{Kind: server.ChunkImage, ImageB64: chunk.ImageB64, MimeType: chunk.MimeType}
			}
			out <- resp
		}
	}()

	return out, nil
}
```

- [ ] **Step 2: Add the `fmt` import if not present**

Ensure `"fmt"` is in the imports (it already is for `GetAgent`).

- [ ] **Step 3: Also add the `acpsdk` import**

Add to imports:

```go
acpsdk "github.com/coder/acp-go-sdk"
```

- [ ] **Step 4: Verify full build**

```bash
go build ./...
```

Expected: PASS. All packages should compile now. The handler stubs still exist but compile (they reference updated types through the interfaces).

- [ ] **Step 5: Commit**

```bash
git add server/acp/router.go
git commit -m "feat: router translates ContentPart to ACP ContentBlock and Chunk to SendPromptResponse"
```

---

### Task 5: Implement `parseInput` and `Models` in `handler.go`

**Files:**
- Modify: `server/handler.go`
- Test: `server/handler_test.go`

- [ ] **Step 1: Write failing tests for `parseInput`**

Add to `server/handler_test.go`:

```go
func TestParseInput_stringInput(t *testing.T) {
	raw := json.RawMessage(`"Hello world"`)
	msgs, err := parseInput(raw, nil)
	assert.NoError(t, err)
	assert.Len(t, msgs, 1)
	assert.Equal(t, "user", msgs[0].Role)
	assert.Len(t, msgs[0].Content, 1)
	assert.Equal(t, ContentText, msgs[0].Content[0].Kind)
	assert.Equal(t, "Hello world", msgs[0].Content[0].Text)
}

func TestParseInput_withInstructions(t *testing.T) {
	raw := json.RawMessage(`"Hello"`)
	instr := "You are a helpful assistant"
	msgs, err := parseInput(raw, &instr)
	assert.NoError(t, err)
	assert.Len(t, msgs, 2)
	assert.Equal(t, "developer", msgs[0].Role)
	assert.Equal(t, "You are a helpful assistant", msgs[0].Content[0].Text)
	assert.Equal(t, "user", msgs[1].Role)
}

func TestParseInput_messageArray_stringContent(t *testing.T) {
	raw := json.RawMessage(`[
		{"type":"message","role":"user","content":"What is Go?"},
		{"type":"message","role":"assistant","content":"Go is a programming language."},
		{"type":"message","role":"user","content":"Tell me more."}
	]`)
	msgs, err := parseInput(raw, nil)
	assert.NoError(t, err)
	assert.Len(t, msgs, 3)
	assert.Equal(t, "user", msgs[0].Role)
	assert.Equal(t, "What is Go?", msgs[0].Content[0].Text)
	assert.Equal(t, "assistant", msgs[1].Role)
	assert.Equal(t, "user", msgs[2].Role)
}

func TestParseInput_messageArray_contentParts(t *testing.T) {
	raw := json.RawMessage(`[
		{"type":"message","role":"user","content":[
			{"type":"input_text","text":"Describe this image"},
			{"type":"input_image","image_url":"data:image/png;base64,iVBORw0KGgo="}
		]}
	]`)
	msgs, err := parseInput(raw, nil)
	assert.NoError(t, err)
	assert.Len(t, msgs, 1)
	assert.Len(t, msgs[0].Content, 2)
	assert.Equal(t, ContentText, msgs[0].Content[0].Kind)
	assert.Equal(t, "Describe this image", msgs[0].Content[0].Text)
	assert.Equal(t, ContentImage, msgs[0].Content[1].Kind)
	assert.Equal(t, "iVBORw0KGgo=", msgs[0].Content[1].ImageB64)
	assert.Equal(t, "image/png", msgs[0].Content[1].MimeType)
}

func TestParseInput_emptyInput(t *testing.T) {
	msgs, err := parseInput(nil, nil)
	assert.NoError(t, err)
	assert.Empty(t, msgs)
}

func TestParseInput_invalidJSON(t *testing.T) {
	raw := json.RawMessage(`{invalid}`)
	_, err := parseInput(raw, nil)
	assert.Error(t, err)
}
```

Add `"encoding/json"` to the test imports.

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./server/ -run TestParseInput -v
```

Expected: FAIL — `parseInput` undefined.

- [ ] **Step 3: Implement `parseInput` and supporting types**

Add to `server/handler.go` (after the `NewHandler` function, replacing the `ResponsesRequest` struct and everything below):

```go
// --- Request types ---

// responsesRequest is the subset of POST /v1/responses that triqui handles.
type responsesRequest struct {
	Model        string          `json:"model"`
	Input        json.RawMessage `json:"input"`
	Instructions *string         `json:"instructions,omitempty"`
	Stream       bool            `json:"stream"`
}

type inputItem struct {
	Type    string          `json:"type"`
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

type inputContentPart struct {
	Type     string `json:"type"`
	Text     string `json:"text"`
	ImageURL string `json:"image_url"`
}

// parseInput converts the polymorphic "input" field into MessagePromptRequests.
// Input can be a plain string or an array of input items per the OpenAI spec.
func parseInput(raw json.RawMessage, instructions *string) ([]MessagePromptRequest, error) {
	var msgs []MessagePromptRequest

	if instructions != nil && *instructions != "" {
		msgs = append(msgs, MessagePromptRequest{
			Role:    "developer",
			Content: []ContentPart{{Kind: ContentText, Text: *instructions}},
		})
	}

	if len(raw) == 0 {
		return msgs, nil
	}

	// Try string first.
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		msgs = append(msgs, MessagePromptRequest{
			Role:    "user",
			Content: []ContentPart{{Kind: ContentText, Text: text}},
		})
		return msgs, nil
	}

	// Try array of input items.
	var items []inputItem
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("invalid input: expected string or array: %w", err)
	}

	for _, item := range items {
		parts, err := extractContentParts(item)
		if err != nil {
			return nil, err
		}
		if len(parts) == 0 {
			continue
		}
		msgs = append(msgs, MessagePromptRequest{
			Role:    item.Role,
			Content: parts,
		})
	}

	return msgs, nil
}

// extractContentParts handles content that is either a string or an array of content parts.
func extractContentParts(item inputItem) ([]ContentPart, error) {
	if len(item.Content) == 0 {
		return nil, nil
	}

	// Try as a plain string.
	var text string
	if err := json.Unmarshal(item.Content, &text); err == nil {
		return []ContentPart{{Kind: ContentText, Text: text}}, nil
	}

	// Try as an array of content parts.
	var rawParts []inputContentPart
	if err := json.Unmarshal(item.Content, &rawParts); err != nil {
		return nil, fmt.Errorf("invalid content for role %q: %w", item.Role, err)
	}

	var parts []ContentPart
	for _, p := range rawParts {
		switch p.Type {
		case "input_text", "text":
			parts = append(parts, ContentPart{Kind: ContentText, Text: p.Text})
		case "input_image":
			b64, mime, err := parseImageURL(p.ImageURL)
			if err != nil {
				return nil, fmt.Errorf("invalid image in role %q: %w", item.Role, err)
			}
			parts = append(parts, ContentPart{Kind: ContentImage, ImageB64: b64, MimeType: mime})
		}
	}
	return parts, nil
}

// parseImageURL extracts base64 data and mime type from a data URI.
// If the URL is not a data URI, it returns an error (URL download not yet supported).
func parseImageURL(imageURL string) (b64 string, mimeType string, err error) {
	// data:image/png;base64,iVBORw0KGgo=
	if !strings.HasPrefix(imageURL, "data:") {
		return "", "", fmt.Errorf("only data URIs are supported, got: %s", imageURL)
	}
	// Remove "data:" prefix
	rest := strings.TrimPrefix(imageURL, "data:")
	// Split on ";base64,"
	parts := strings.SplitN(rest, ";base64,", 2)
	if len(parts) != 2 {
		return "", "", fmt.Errorf("invalid data URI format: %s", imageURL)
	}
	return parts[1], parts[0], nil
}
```

Add these imports to `handler.go`:

```go
import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./server/ -run TestParseInput -v
```

Expected: all 6 PASS.

- [ ] **Step 5: Write test for `Models` handler**

Add to `server/handler_test.go`:

```go
func TestModels_returnsListModelsResponse(t *testing.T) {
	h := NewHandler(&fakePrompter{
		models: []Model{
			{ID: "claude/sonnet", OwnedBy: "claude"},
			{ID: "openai/gpt-5.4", OwnedBy: "codex"},
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	rec := httptest.NewRecorder()

	h.Models(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

	var resp map[string]any
	err := json.Unmarshal(rec.Body.Bytes(), &resp)
	assert.NoError(t, err)
	assert.Equal(t, "list", resp["object"])

	data := resp["data"].([]any)
	assert.Len(t, data, 2)
	first := data[0].(map[string]any)
	assert.Equal(t, "claude/sonnet", first["id"])
	assert.Equal(t, "model", first["object"])
	assert.Equal(t, "claude", first["owned_by"])
}
```

Add the `fakePrompter` helper at the top of the test file:

```go
type fakePrompter struct {
	models   []Model
	route    PromptRoute
	resolveErr error
}

func (f *fakePrompter) Resolve(modelID string) (PromptRoute, error) {
	if f.resolveErr != nil {
		return nil, f.resolveErr
	}
	return f.route, nil
}

func (f *fakePrompter) Models() []Model {
	return f.models
}
```

Add `"net/http"` and `"net/http/httptest"` to the test imports.

- [ ] **Step 6: Run test to verify it fails**

```bash
go test ./server/ -run TestModels -v
```

Expected: FAIL — `Models` is a stub.

- [ ] **Step 7: Implement `Models` handler**

Replace the `Models` stub in `handler.go` with:

```go
// Models handles GET /v1/models.
func (h *Handler) Models(w http.ResponseWriter, _ *http.Request) {
	models := h.prompter.Models()
	data := make([]modelObject, len(models))
	now := time.Now().Unix()
	for i, m := range models {
		data[i] = modelObject{
			ID:      m.ID,
			Object:  "model",
			Created: now,
			OwnedBy: m.OwnedBy,
		}
	}
	writeJSON(w, http.StatusOK, listModelsResponse{
		Object: "list",
		Data:   data,
	})
}

type modelObject struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
}

type listModelsResponse struct {
	Object string        `json:"object"`
	Data   []modelObject `json:"data"`
}
```

Also add the `writeJSON` and `writeError` helpers:

```go
// --- helpers ---

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("failed to write JSON response", "error", err)
	}
}

func writeError(w http.ResponseWriter, status int, errType string, msg string) {
	writeJSON(w, status, errorResponse{
		Error: errorDetail{Type: errType, Message: msg},
	})
}

type errorDetail struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

type errorResponse struct {
	Error errorDetail `json:"error"`
}
```

Add `"log/slog"` and `"time"` to the imports.

- [ ] **Step 8: Run test to verify it passes**

```bash
go test ./server/ -run TestModels -v
```

Expected: PASS.

- [ ] **Step 9: Commit**

```bash
git add server/handler.go server/handler_test.go
git commit -m "feat: implement parseInput and GET /v1/models handler"
```

---

### Task 6: Implement `Responses` handler (request parsing, validation, dispatch)

**Files:**
- Modify: `server/handler.go`
- Test: `server/handler_test.go`

- [ ] **Step 1: Write failing tests for error cases**

Add to `server/handler_test.go`:

```go
func TestResponses_invalidJSON(t *testing.T) {
	h := NewHandler(&fakePrompter{})
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader("{invalid"))
	rec := httptest.NewRecorder()

	h.Responses(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	var resp errorResponse
	json.Unmarshal(rec.Body.Bytes(), &resp)
	assert.Equal(t, "invalid_request_error", resp.Error.Type)
}

func TestResponses_missingModel(t *testing.T) {
	h := NewHandler(&fakePrompter{})
	body := `{"input": "hello"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Responses(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	var resp errorResponse
	json.Unmarshal(rec.Body.Bytes(), &resp)
	assert.Contains(t, resp.Error.Message, "model is required")
}

func TestResponses_modelNotFound(t *testing.T) {
	h := NewHandler(&fakePrompter{
		resolveErr: fmt.Errorf("not found"),
	})
	body := `{"model": "unknown/model", "input": "hello"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Responses(rec, req)

	assert.Equal(t, http.StatusNotFound, rec.Code)
}
```

Add `"strings"` and `"fmt"` to the test imports.

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./server/ -run TestResponses_ -v
```

Expected: FAIL — `Responses` is a stub.

- [ ] **Step 3: Implement the `Responses` handler**

Replace the entire `Responses` stub (and the old `ResponsesRequest` struct with the big JSON comment, and the `ResponsesWriteNonStream`/`ResponsesWriteStream` stubs) with:

```go
// Responses handles POST /v1/responses.
func (h *Handler) Responses(w http.ResponseWriter, r *http.Request) {
	var req responsesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request_error", "invalid JSON body: "+err.Error())
		return
	}

	if req.Model == "" {
		writeError(w, http.StatusBadRequest, "invalid_request_error", "model is required")
		return
	}

	messages, err := parseInput(req.Input, req.Instructions)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request_error", err.Error())
		return
	}

	pr, err := h.prompter.Resolve(req.Model)
	if err != nil {
		writeError(w, http.StatusNotFound, "model_not_found", fmt.Sprintf("model %q not found", req.Model))
		return
	}

	resCh, err := pr.SendPrompt(r.Context(), &SendPromptRequest{Messages: messages})
	if err != nil {
		slog.Error("send prompt failed", "model", req.Model, "error", err)
		writeError(w, http.StatusInternalServerError, "server_error", "failed to send prompt to agent")
		return
	}

	if req.Stream {
		h.responsesWriteStream(w, resCh, req.Model)
	} else {
		h.responsesWriteNonStream(w, resCh, req.Model)
	}
}

// Placeholder — implemented in Task 7
func (h *Handler) responsesWriteNonStream(w http.ResponseWriter, chunks <-chan SendPromptResponse, model string) {
	writeError(w, http.StatusNotImplemented, "server_error", "not implemented")
}

// Placeholder — implemented in Task 8
func (h *Handler) responsesWriteStream(w http.ResponseWriter, chunks <-chan SendPromptResponse, model string) {
	writeError(w, http.StatusNotImplemented, "server_error", "not implemented")
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./server/ -run TestResponses_ -v
```

Expected: all 3 PASS.

- [ ] **Step 5: Verify full build**

```bash
go build ./...
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add server/handler.go server/handler_test.go
git commit -m "feat: implement Responses handler with request parsing, validation, and dispatch"
```

---

### Task 7: Implement `responsesWriteNonStream`

**Files:**
- Modify: `server/handler.go`
- Test: `server/handler_test.go`

- [ ] **Step 1: Add `fakePromptRoute` and write failing test**

Add to `server/handler_test.go`:

```go
type fakePromptRoute struct {
	chunks []SendPromptResponse
}

func (f *fakePromptRoute) SendPrompt(_ context.Context, _ *SendPromptRequest) (<-chan SendPromptResponse, error) {
	ch := make(chan SendPromptResponse, len(f.chunks))
	for _, c := range f.chunks {
		ch <- c
	}
	close(ch)
	return ch, nil
}

func TestResponses_nonStream_textOnly(t *testing.T) {
	route := &fakePromptRoute{
		chunks: []SendPromptResponse{
			{Kind: ChunkText, Text: "Hello "},
			{Kind: ChunkText, Text: "world!"},
		},
	}
	h := NewHandler(&fakePrompter{route: route})
	body := `{"model": "test/model", "input": "hi", "stream": false}`
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Responses(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)

	var resp map[string]any
	json.Unmarshal(rec.Body.Bytes(), &resp)
	assert.Equal(t, "response", resp["object"])
	assert.Equal(t, "completed", resp["status"])
	assert.Equal(t, "test/model", resp["model"])

	output := resp["output"].([]any)
	assert.Len(t, output, 1)
	msg := output[0].(map[string]any)
	assert.Equal(t, "message", msg["type"])
	assert.Equal(t, "assistant", msg["role"])

	content := msg["content"].([]any)
	assert.Len(t, content, 1)
	textPart := content[0].(map[string]any)
	assert.Equal(t, "output_text", textPart["type"])
	assert.Equal(t, "Hello world!", textPart["text"])
}

func TestResponses_nonStream_withImage(t *testing.T) {
	route := &fakePromptRoute{
		chunks: []SendPromptResponse{
			{Kind: ChunkText, Text: "Here is the image: "},
			{Kind: ChunkImage, ImageB64: "iVBORw0KGgo=", MimeType: "image/png"},
		},
	}
	h := NewHandler(&fakePrompter{route: route})
	body := `{"model": "test/model", "input": "draw something", "stream": false}`
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Responses(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)

	var resp map[string]any
	json.Unmarshal(rec.Body.Bytes(), &resp)
	output := resp["output"].([]any)
	msg := output[0].(map[string]any)
	content := msg["content"].([]any)
	// Text + image = 2 content parts
	assert.Len(t, content, 2)
	assert.Equal(t, "output_text", content[0].(map[string]any)["type"])
	assert.Equal(t, "output_image", content[1].(map[string]any)["type"])
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./server/ -run TestResponses_nonStream -v
```

Expected: FAIL — `responsesWriteNonStream` returns 501.

- [ ] **Step 3: Implement `responsesWriteNonStream`**

Replace the placeholder with:

```go
// responsesWriteNonStream collects all chunks and writes a single Response JSON.
func (h *Handler) responsesWriteNonStream(w http.ResponseWriter, chunks <-chan SendPromptResponse, model string) {
	var textParts strings.Builder
	var images []SendPromptResponse

	for chunk := range chunks {
		switch chunk.Kind {
		case ChunkText:
			textParts.WriteString(chunk.Text)
		case ChunkThought:
			// Thoughts not included in non-stream responses per spec.
		case ChunkImage:
			images = append(images, chunk)
		}
	}

	respID := "resp_" + uuid.New().String()
	msgID := "msg_" + uuid.New().String()
	now := time.Now().Unix()

	var content []outputContent
	content = append(content, outputContent{
		Type:        "output_text",
		Text:        textParts.String(),
		Annotations: []any{},
	})
	for _, img := range images {
		content = append(content, outputContent{
			Type:     "output_image",
			ImageB64: img.ImageB64,
			MimeType: img.MimeType,
		})
	}

	resp := responseObject{
		ID:          respID,
		Object:      "response",
		CreatedAt:   now,
		CompletedAt: &now,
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
```

Also add the response types:

```go
// --- Response types ---

type responseObject struct {
	ID               string       `json:"id"`
	Object           string       `json:"object"`
	CreatedAt        int64        `json:"created_at"`
	CompletedAt      *int64       `json:"completed_at"`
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
	Annotations []any  `json:"annotations,omitempty"`
	ImageB64    string `json:"image_url,omitempty"`
	MimeType    string `json:"mime_type,omitempty"`
}

type usageObject struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
	TotalTokens  int `json:"total_tokens"`
}
```

Add `"github.com/google/uuid"` to the imports.

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./server/ -run TestResponses_nonStream -v
```

Expected: all PASS.

- [ ] **Step 5: Commit**

```bash
git add server/handler.go server/handler_test.go
git commit -m "feat: implement non-streaming POST /v1/responses handler"
```

---

### Task 8: Implement `responsesWriteStream`

**Files:**
- Modify: `server/handler.go`
- Test: `server/handler_test.go`

- [ ] **Step 1: Write failing test**

Add to `server/handler_test.go`:

```go
func TestResponses_stream_textOnly(t *testing.T) {
	route := &fakePromptRoute{
		chunks: []SendPromptResponse{
			{Kind: ChunkText, Text: "Hello "},
			{Kind: ChunkText, Text: "world!"},
		},
	}
	h := NewHandler(&fakePrompter{route: route})
	body := `{"model": "test/model", "input": "hi", "stream": true}`
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Responses(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "text/event-stream", rec.Header().Get("Content-Type"))

	body_str := rec.Body.String()

	// Verify the SSE event sequence
	assert.Contains(t, body_str, "event: response.created")
	assert.Contains(t, body_str, "event: response.in_progress")
	assert.Contains(t, body_str, "event: response.output_item.added")
	assert.Contains(t, body_str, "event: response.content_part.added")
	assert.Contains(t, body_str, "event: response.output_text.delta")
	assert.Contains(t, body_str, "event: response.output_text.done")
	assert.Contains(t, body_str, "event: response.content_part.done")
	assert.Contains(t, body_str, "event: response.output_item.done")
	assert.Contains(t, body_str, "event: response.completed")

	// Verify deltas contain the text
	assert.Contains(t, body_str, `"delta":"Hello "`)
	assert.Contains(t, body_str, `"delta":"world!"`)

	// Verify final text is complete
	assert.Contains(t, body_str, `"text":"Hello world!"`)
}

func TestResponses_stream_eventSequenceNumbers(t *testing.T) {
	route := &fakePromptRoute{
		chunks: []SendPromptResponse{
			{Kind: ChunkText, Text: "hi"},
		},
	}
	h := NewHandler(&fakePrompter{route: route})
	body := `{"model": "m", "input": "x", "stream": true}`
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Responses(rec, req)

	// Parse all SSE events and verify sequence numbers are monotonically increasing
	lines := strings.Split(rec.Body.String(), "\n")
	lastSeq := -1
	for _, line := range lines {
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		var evt map[string]any
		if json.Unmarshal([]byte(data), &evt) != nil {
			continue
		}
		if seq, ok := evt["sequence_number"]; ok {
			seqInt := int(seq.(float64))
			assert.Greater(t, seqInt, lastSeq)
			lastSeq = seqInt
		}
	}
	assert.Greater(t, lastSeq, 0, "should have found sequence numbers")
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./server/ -run TestResponses_stream -v
```

Expected: FAIL — `responsesWriteStream` returns 501.

- [ ] **Step 3: Implement `responsesWriteStream`**

Replace the placeholder with:

```go
// --- SSE event types ---

type responseEvent struct {
	Type           string         `json:"type"`
	Response       responseObject `json:"response"`
	SequenceNumber int            `json:"sequence_number"`
}

type outputItemEvent struct {
	Type           string     `json:"type"`
	OutputIndex    int        `json:"output_index"`
	Item           outputItem `json:"item"`
	SequenceNumber int        `json:"sequence_number"`
}

type contentPartEvent struct {
	Type           string        `json:"type"`
	ItemID         string        `json:"item_id"`
	OutputIndex    int           `json:"output_index"`
	ContentIndex   int           `json:"content_index"`
	Part           outputContent `json:"part"`
	SequenceNumber int           `json:"sequence_number"`
}

type textDeltaEvent struct {
	Type           string `json:"type"`
	ItemID         string `json:"item_id"`
	OutputIndex    int    `json:"output_index"`
	ContentIndex   int    `json:"content_index"`
	Delta          string `json:"delta"`
	SequenceNumber int    `json:"sequence_number"`
}

type textDoneEvent struct {
	Type           string `json:"type"`
	ItemID         string `json:"item_id"`
	OutputIndex    int    `json:"output_index"`
	ContentIndex   int    `json:"content_index"`
	Text           string `json:"text"`
	SequenceNumber int    `json:"sequence_number"`
}

func writeSSE(w http.ResponseWriter, event string, data any) {
	payload, err := json.Marshal(data)
	if err != nil {
		slog.Error("failed to marshal SSE event", "event", event, "error", err)
		return
	}
	fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, payload)
}

// responsesWriteStream writes the full OpenAI Responses streaming event sequence.
func (h *Handler) responsesWriteStream(w http.ResponseWriter, chunks <-chan SendPromptResponse, model string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "server_error", "streaming not supported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	respID := "resp_" + uuid.New().String()
	msgID := "msg_" + uuid.New().String()
	now := time.Now().Unix()
	seq := 0

	emptyResp := responseObject{
		ID:        respID,
		Object:    "response",
		CreatedAt: now,
		Status:    "in_progress",
		Model:     model,
		Output:    []outputItem{},
		Usage:     usageObject{},
	}

	// response.created
	writeSSE(w, "response.created", responseEvent{Type: "response.created", Response: emptyResp, SequenceNumber: seq})
	seq++
	flusher.Flush()

	// response.in_progress
	writeSSE(w, "response.in_progress", responseEvent{Type: "response.in_progress", Response: emptyResp, SequenceNumber: seq})
	seq++
	flusher.Flush()

	// response.output_item.added
	msgItem := outputItem{
		ID:      msgID,
		Type:    "message",
		Role:    "assistant",
		Status:  "in_progress",
		Content: []outputContent{},
	}
	writeSSE(w, "response.output_item.added", outputItemEvent{
		Type:           "response.output_item.added",
		OutputIndex:    0,
		Item:           msgItem,
		SequenceNumber: seq,
	})
	seq++
	flusher.Flush()

	// response.content_part.added
	writeSSE(w, "response.content_part.added", contentPartEvent{
		Type:           "response.content_part.added",
		ItemID:         msgID,
		OutputIndex:    0,
		ContentIndex:   0,
		Part:           outputContent{Type: "output_text", Text: "", Annotations: []any{}},
		SequenceNumber: seq,
	})
	seq++
	flusher.Flush()

	// Stream text deltas; accumulate thoughts and images.
	var fullText strings.Builder
	var images []SendPromptResponse

	for chunk := range chunks {
		switch chunk.Kind {
		case ChunkText:
			fullText.WriteString(chunk.Text)
			writeSSE(w, "response.output_text.delta", textDeltaEvent{
				Type:           "response.output_text.delta",
				ItemID:         msgID,
				OutputIndex:    0,
				ContentIndex:   0,
				Delta:          chunk.Text,
				SequenceNumber: seq,
			})
			seq++
			flusher.Flush()
		case ChunkThought:
			// Accumulated, not streamed as deltas.
		case ChunkImage:
			images = append(images, chunk)
		}
	}

	// response.output_text.done
	writeSSE(w, "response.output_text.done", textDoneEvent{
		Type:           "response.output_text.done",
		ItemID:         msgID,
		OutputIndex:    0,
		ContentIndex:   0,
		Text:           fullText.String(),
		SequenceNumber: seq,
	})
	seq++
	flusher.Flush()

	// response.content_part.done
	writeSSE(w, "response.content_part.done", contentPartEvent{
		Type:           "response.content_part.done",
		ItemID:         msgID,
		OutputIndex:    0,
		ContentIndex:   0,
		Part:           outputContent{Type: "output_text", Text: fullText.String(), Annotations: []any{}},
		SequenceNumber: seq,
	})
	seq++
	flusher.Flush()

	// Build completed message content (text + images).
	msgContent := []outputContent{
		{Type: "output_text", Text: fullText.String(), Annotations: []any{}},
	}
	for _, img := range images {
		msgContent = append(msgContent, outputContent{
			Type:     "output_image",
			ImageB64: img.ImageB64,
			MimeType: img.MimeType,
		})
	}

	// response.output_item.done
	completedMsg := outputItem{
		ID:      msgID,
		Type:    "message",
		Role:    "assistant",
		Status:  "completed",
		Content: msgContent,
	}
	writeSSE(w, "response.output_item.done", outputItemEvent{
		Type:           "response.output_item.done",
		OutputIndex:    0,
		Item:           completedMsg,
		SequenceNumber: seq,
	})
	seq++
	flusher.Flush()

	// response.completed
	completedAt := time.Now().Unix()
	completedResp := responseObject{
		ID:          respID,
		Object:      "response",
		CreatedAt:   now,
		CompletedAt: &completedAt,
		Status:      "completed",
		Model:       model,
		Output:      []outputItem{completedMsg},
		Usage:       usageObject{},
	}
	writeSSE(w, "response.completed", responseEvent{Type: "response.completed", Response: completedResp, SequenceNumber: seq})
	flusher.Flush()
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./server/ -run TestResponses_stream -v
```

Expected: all PASS.

- [ ] **Step 5: Commit**

```bash
git add server/handler.go server/handler_test.go
git commit -m "feat: implement streaming POST /v1/responses handler with SSE events"
```

---

### Task 9: Full build and test suite

**Files:**
- None (verification only)

- [ ] **Step 1: Run full build**

```bash
go build ./...
```

Expected: PASS.

- [ ] **Step 2: Run full test suite**

```bash
go test ./... -v -race
```

Expected: all tests PASS.

- [ ] **Step 3: Run vet**

```bash
go vet ./...
```

Expected: no issues.

- [ ] **Step 4: Run lint (if available)**

```bash
make lint 2>/dev/null || golangci-lint run 2>/dev/null || echo "lint skipped"
```

Expected: clean or minor style warnings.

- [ ] **Step 5: Run format**

```bash
goimports -w . 2>/dev/null || gofmt -w .
```

- [ ] **Step 6: Final commit if formatting changed anything**

```bash
git diff --quiet || (git add -A && git commit -m "style: format code")
```