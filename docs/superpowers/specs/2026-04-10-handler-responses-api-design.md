# Handler — OpenAI Responses API Implementation

Date: 2026-04-10
Status: Approved

## Context

`server/handler.go` exposes the OpenAI-compatible HTTP endpoints for triqui. The endpoint `POST /v1/responses` and `GET /v1/models` are registered in `serve.go` but the handler methods are stubs (TODOs). This spec defines the implementation of those methods, including how OpenAI Responses API requests translate to ACP and back.

## Scope

### In scope

- Parse `POST /v1/responses` request body (fields: `model`, `input`, `instructions`, `stream`).
- Translate polymorphic `input` to ACP `ContentBlock` (text, images via base64 and URL).
- Capture agent output: text, reasoning (thoughts), and images.
- Write OpenAI Responses-format JSON (non-stream) and SSE events (stream).
- Implement `GET /v1/models`.
- Fix `NewHandler` to assign `prompter`.

### Out of scope

- Fields not used by triqui (`temperature`, `tools`, `tool_choice`, `metadata`, `reasoning`, `truncation`, `previous_response_id`, etc.) — accepted silently, ignored.
- Audio input/output.
- Tool call passthrough (triqui denies all tool calls via ACP).
- Usage/token counting (returned as zeros).

## Design

### 1. Request Parsing

Only relevant fields are deserialized:

```go
type responsesRequest struct {
    Model        string          `json:"model"`
    Input        json.RawMessage `json:"input"`
    Instructions *string         `json:"instructions,omitempty"`
    Stream       bool            `json:"stream"`
}
```

All other fields in the request body are ignored silently by `json.Decoder`.

### 2. Input Translation (OpenAI → ACP)

The `input` field is polymorphic per the OpenAI spec (`InputParam`):

| OpenAI format | ACP translation |
|---|---|
| `"input": "text"` | Single `TextBlock` with implicit user role |
| `"input": [{type:"message", role, content:"text"}]` | `TextBlock` per message |
| `"input": [{type:"message", content:[{type:"input_text", text}]}]` | `TextBlock` per content part |
| `"input": [{type:"message", content:[{type:"input_image", image_url}]}]` | `ImageBlock(data, mime)` — parse data URI or download URL |

If `instructions` is present, it is prepended as a developer-role message (first `TextBlock` in the prompt).

The function `parseInput(raw json.RawMessage, instructions *string) → ([]MessagePromptRequest, error)` handles all variants.

### 3. Intermediate Types

Types in `server/handler.go` that bridge the handler and the ACP layer:

**Request side — `MessagePromptRequest`:**

```go
type ContentKind int

const (
    ContentText  ContentKind = iota
    ContentImage
)

type ContentPart struct {
    Kind     ContentKind
    Text     string  // when Kind == ContentText
    ImageB64 string  // when Kind == ContentImage
    MimeType string  // when Kind == ContentImage
}

type MessagePromptRequest struct {
    Role    string
    Content []ContentPart
}
```

**Response side — `SendPromptResponse`:**

```go
type ChunkKind int

const (
    ChunkText    ChunkKind = iota  // agent text output
    ChunkThought                    // agent reasoning/thought
    ChunkImage                      // agent image output
)

type SendPromptResponse struct {
    Kind     ChunkKind
    Text     string  // ChunkText and ChunkThought
    ImageB64 string  // ChunkImage
    MimeType string  // ChunkImage
}
```

### 4. Agent Changes (`server/acp/agent.go`)

The `chunks` channel changes from `chan string` to `chan Chunk` where `Chunk` is an internal type equivalent to `SendPromptResponse`.

`SessionUpdate` captures three update types:

- `AgentMessageChunk` with `Content.Text` → `ChunkText`
- `AgentMessageChunk` with `Content.Image` → `ChunkImage`
- `AgentThoughtChunk` with `Content.Text` → `ChunkThought`

### 5. Router Changes (`server/acp/router.go`)

`PromptRoute.SendPrompt` translates:
- Each `ContentPart` with `ContentText` → `acpsdk.TextBlock(text)`
- Each `ContentPart` with `ContentImage` → `acpsdk.ImageBlock(data, mime)`
- Each `Chunk` from the agent → `SendPromptResponse` with the corresponding `ChunkKind`

### 6. GET /v1/models

Returns the OpenAI `ListModelsResponse` format:

```json
{
  "object": "list",
  "data": [
    {"id": "claude/sonnet", "object": "model", "created": 1234567890, "owned_by": "claude"},
    ...
  ]
}
```

Built from `h.prompter.Models()`.

### 7. POST /v1/responses — Non-Streaming

Consumes all chunks from the channel, groups by type, returns a single JSON `Response` object:

```json
{
  "id": "resp_<uuid>",
  "object": "response",
  "created_at": <unix>,
  "completed_at": <unix>,
  "status": "completed",
  "model": "<model>",
  "output": [
    {
      "id": "msg_<uuid>",
      "type": "message",
      "role": "assistant",
      "status": "completed",
      "content": [
        {"type": "output_text", "text": "...", "annotations": []}
      ]
    }
  ],
  "usage": {"input_tokens": 0, "output_tokens": 0, "total_tokens": 0}
}
```

Images are added as additional content parts within the same message. Thoughts are not included in non-stream responses (OpenAI spec does not expose them without `reasoning.summary`).

### 8. POST /v1/responses — Streaming

SSE event sequence following the OpenAI Responses spec:

**Opening (fixed):**
1. `event: response.created` — response with status `in_progress`, empty output
2. `event: response.in_progress` — same
3. `event: response.output_item.added` — message item with empty content
4. `event: response.content_part.added` — empty `output_text` part

**Per chunk:**
- `ChunkText` → `event: response.output_text.delta` with the text delta
- `ChunkThought` → accumulated, not streamed as deltas (no spec equivalent for inline thought streaming)
- `ChunkImage` → accumulated, emitted at close as separate output items

**Closing (fixed, when channel closes):**
1. `event: response.output_text.done` — full accumulated text
2. `event: response.content_part.done` — content part with final text
3. `event: response.output_item.done` — completed message item
4. For each accumulated image: `event: response.output_item.added` + `event: response.output_item.done`
5. `event: response.completed` — final response object with all output

Each event carries an incrementing `sequence_number`.

### 9. Error Handling

| Condition | Status | Error type |
|---|---|---|
| Invalid JSON body | 400 | `invalid_request_error` |
| Missing `model` | 400 | `invalid_request_error` |
| Invalid `input` format | 400 | `invalid_request_error` |
| Model not found | 404 | `model_not_found` |
| Agent prompt failure | 500 | `server_error` |
| Streaming not supported | 500 | `server_error` |

Error response format:
```json
{"error": {"type": "<type>", "message": "<message>"}}
```

### 10. Files Impacted

| File | Change |
|---|---|
| `server/handler.go` | Full implementation: types, parsing, Models, Responses, stream, non-stream, errors |
| `server/acp/agent.go` | `chunks` channel from `chan string` to `chan Chunk`, `SessionUpdate` captures text/thought/image |
| `server/acp/router.go` | `SendPrompt` translates `[]ContentPart` → `[]ContentBlock`, converts `Chunk` → `SendPromptResponse` |

No new files created. `serve.go`, `cmd/`, `config/`, `registry/` are not modified.