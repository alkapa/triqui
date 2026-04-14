package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestContentPart_text(t *testing.T) {
	tests := []struct {
		name        string
		part        ContentPart
		assertValue assert.ValueAssertionFunc
	}{
		{
			name: "text content part",
			part: ContentPart{
				Kind: ContentText,
				Text: "hello world",
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				p := i.(ContentPart)
				return assert.Equal(t, ContentText, p.Kind) &&
					assert.Equal(t, "hello world", p.Text)
			},
		},
		{
			name: "image content part",
			part: ContentPart{
				Kind:     ContentImage,
				ImageB64: "aWRhdGE=",
				MimeType: "image/png",
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				p := i.(ContentPart)
				return assert.Equal(t, ContentImage, p.Kind) &&
					assert.Equal(t, "aWRhdGE=", p.ImageB64) &&
					assert.Equal(t, "image/png", p.MimeType)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.assertValue(t, tt.part)
		})
	}
}

func TestMessagePromptRequest_multiPartContent(t *testing.T) {
	tests := []struct {
		name        string
		msg         MessagePromptRequest
		assertValue assert.ValueAssertionFunc
	}{
		{
			name: "message with text and image parts",
			msg: MessagePromptRequest{
				Role: "user",
				Content: []ContentPart{
					{Kind: ContentText, Text: "describe this image"},
					{Kind: ContentImage, ImageB64: "base64data", MimeType: "image/jpeg"},
				},
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				m := i.(MessagePromptRequest)
				return assert.Equal(t, "user", m.Role) &&
					assert.Len(t, m.Content, 2) &&
					assert.Equal(t, ContentText, m.Content[0].Kind) &&
					assert.Equal(t, ContentImage, m.Content[1].Kind)
			},
		},
		{
			name: "message with empty content",
			msg: MessagePromptRequest{
				Role:    "assistant",
				Content: []ContentPart{},
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				m := i.(MessagePromptRequest)
				return assert.Equal(t, "assistant", m.Role) &&
					assert.Empty(t, m.Content)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.assertValue(t, tt.msg)
		})
	}
}

func TestSendPromptResponse_chunkKinds(t *testing.T) {
	tests := []struct {
		name        string
		resp        SendPromptResponse
		assertValue assert.ValueAssertionFunc
	}{
		{
			name: "text chunk",
			resp: SendPromptResponse{Kind: ChunkText, Text: "hello"},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				r := i.(SendPromptResponse)
				return assert.Equal(t, ChunkText, r.Kind) &&
					assert.Equal(t, "hello", r.Text)
			},
		},
		{
			name: "thought chunk",
			resp: SendPromptResponse{Kind: ChunkThought, Text: "thinking..."},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				r := i.(SendPromptResponse)
				return assert.Equal(t, ChunkThought, r.Kind) &&
					assert.Equal(t, "thinking...", r.Text)
			},
		},
		{
			name: "image chunk",
			resp: SendPromptResponse{Kind: ChunkImage, ImageB64: "imgdata", MimeType: "image/png"},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				r := i.(SendPromptResponse)
				return assert.Equal(t, ChunkImage, r.Kind) &&
					assert.Equal(t, "imgdata", r.ImageB64) &&
					assert.Equal(t, "image/png", r.MimeType)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.assertValue(t, tt.resp)
		})
	}
}

func TestChunkKind_values(t *testing.T) {
	tests := []struct {
		name        string
		kind        ChunkKind
		assertValue assert.ValueAssertionFunc
	}{
		{
			name: "ChunkText is zero value",
			kind: ChunkText,
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				return assert.Equal(t, ChunkKind(0), i)
			},
		},
		{
			name: "ChunkThought follows ChunkText",
			kind: ChunkThought,
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				return assert.Equal(t, ChunkKind(1), i)
			},
		},
		{
			name: "ChunkImage follows ChunkThought",
			kind: ChunkImage,
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				return assert.Equal(t, ChunkKind(2), i)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.assertValue(t, tt.kind)
		})
	}
}

func TestContentKind_values(t *testing.T) {
	tests := []struct {
		name        string
		kind        ContentKind
		assertValue assert.ValueAssertionFunc
	}{
		{
			name: "ContentText is zero value",
			kind: ContentText,
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				return assert.Equal(t, ContentKind(0), i)
			},
		},
		{
			name: "ContentImage follows ContentText",
			kind: ContentImage,
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				return assert.Equal(t, ContentKind(1), i)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.assertValue(t, tt.kind)
		})
	}
}

func TestNewHandler_setsPrompter(t *testing.T) {
	tests := []struct {
		name        string
		assertValue assert.ValueAssertionFunc
	}{
		{
			name: "handler stores prompter",
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				h := i.(*Handler)
				return assert.NotNil(t, h.prompter)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewHandler(stubPrompter{})
			tt.assertValue(t, h)
		})
	}
}

// stubPrompter is a minimal Prompter implementation for testing.
type stubPrompter struct{}

func (s stubPrompter) Resolve(_ string) (PromptRoute, error) { return nil, nil }
func (s stubPrompter) Models() []Model                       { return nil }

// fakePromptRoute returns pre-loaded chunks from a channel.
type fakePromptRoute struct {
	chunks []SendPromptResponse
	err    error
}

func (f *fakePromptRoute) SendPrompt(_ context.Context, _ *SendPromptRequest) (<-chan SendPromptResponse, error) {
	if f.err != nil {
		return nil, f.err
	}
	ch := make(chan SendPromptResponse, len(f.chunks))
	for _, c := range f.chunks {
		ch <- c
	}
	close(ch)
	return ch, nil
}

// fakePrompter implements Prompter with configurable behavior.
type fakePrompter struct {
	models     []Model
	route      PromptRoute
	resolveErr error
}

func (f *fakePrompter) Resolve(_ string) (PromptRoute, error) {
	if f.resolveErr != nil {
		return nil, f.resolveErr
	}
	return f.route, nil
}

func (f *fakePrompter) Models() []Model {
	return f.models
}

// --- parseInput tests ---

func TestParseInput_stringInput(t *testing.T) {
	type args struct {
		raw          json.RawMessage
		instructions *string
	}
	tests := []struct {
		name        string
		args        args
		assertValue assert.ValueAssertionFunc
		assertError assert.ErrorAssertionFunc
	}{
		{
			name: "simple string becomes single user message",
			args: args{
				raw:          json.RawMessage(`"Hello, world!"`),
				instructions: nil,
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				msgs := i.([]MessagePromptRequest)
				return assert.Len(t, msgs, 1) &&
					assert.Equal(t, "user", msgs[0].Role) &&
					assert.Len(t, msgs[0].Content, 1) &&
					assert.Equal(t, ContentText, msgs[0].Content[0].Kind) &&
					assert.Equal(t, "Hello, world!", msgs[0].Content[0].Text)
			},
			assertError: assert.NoError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseInput(tt.args.raw, tt.args.instructions)
			tt.assertError(t, err)
			tt.assertValue(t, got)
		})
	}
}

func TestParseInput_withInstructions(t *testing.T) {
	type args struct {
		raw          json.RawMessage
		instructions *string
	}
	instr := "You are helpful."
	tests := []struct {
		name        string
		args        args
		assertValue assert.ValueAssertionFunc
		assertError assert.ErrorAssertionFunc
	}{
		{
			name: "instructions prepended as developer message",
			args: args{
				raw:          json.RawMessage(`"Hi"`),
				instructions: &instr,
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				msgs := i.([]MessagePromptRequest)
				return assert.Len(t, msgs, 2) &&
					assert.Equal(t, "developer", msgs[0].Role) &&
					assert.Equal(t, "You are helpful.", msgs[0].Content[0].Text) &&
					assert.Equal(t, "user", msgs[1].Role) &&
					assert.Equal(t, "Hi", msgs[1].Content[0].Text)
			},
			assertError: assert.NoError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseInput(tt.args.raw, tt.args.instructions)
			tt.assertError(t, err)
			tt.assertValue(t, got)
		})
	}
}

func TestParseInput_messageArray_stringContent(t *testing.T) {
	type args struct {
		raw          json.RawMessage
		instructions *string
	}
	tests := []struct {
		name        string
		args        args
		assertValue assert.ValueAssertionFunc
		assertError assert.ErrorAssertionFunc
	}{
		{
			name: "array with string content",
			args: args{
				raw:          json.RawMessage(`[{"type":"message","role":"user","content":"Hello"}]`),
				instructions: nil,
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				msgs := i.([]MessagePromptRequest)
				return assert.Len(t, msgs, 1) &&
					assert.Equal(t, "user", msgs[0].Role) &&
					assert.Len(t, msgs[0].Content, 1) &&
					assert.Equal(t, ContentText, msgs[0].Content[0].Kind) &&
					assert.Equal(t, "Hello", msgs[0].Content[0].Text)
			},
			assertError: assert.NoError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseInput(tt.args.raw, tt.args.instructions)
			tt.assertError(t, err)
			tt.assertValue(t, got)
		})
	}
}

func TestParseInput_messageArray_contentParts(t *testing.T) {
	type args struct {
		raw          json.RawMessage
		instructions *string
	}
	tests := []struct {
		name        string
		args        args
		assertValue assert.ValueAssertionFunc
		assertError assert.ErrorAssertionFunc
	}{
		{
			name: "array with input_text and input_image content parts",
			args: args{
				raw: json.RawMessage(`[{"type":"message","role":"user","content":[
					{"type":"input_text","text":"Describe this"},
					{"type":"input_image","image_url":"data:image/png;base64,iVBOR"}
				]}]`),
				instructions: nil,
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				msgs := i.([]MessagePromptRequest)
				return assert.Len(t, msgs, 1) &&
					assert.Equal(t, "user", msgs[0].Role) &&
					assert.Len(t, msgs[0].Content, 2) &&
					assert.Equal(t, ContentText, msgs[0].Content[0].Kind) &&
					assert.Equal(t, "Describe this", msgs[0].Content[0].Text) &&
					assert.Equal(t, ContentImage, msgs[0].Content[1].Kind) &&
					assert.Equal(t, "iVBOR", msgs[0].Content[1].ImageB64) &&
					assert.Equal(t, "image/png", msgs[0].Content[1].MimeType)
			},
			assertError: assert.NoError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseInput(tt.args.raw, tt.args.instructions)
			tt.assertError(t, err)
			tt.assertValue(t, got)
		})
	}
}

func TestParseInput_emptyInput(t *testing.T) {
	type args struct {
		raw          json.RawMessage
		instructions *string
	}
	tests := []struct {
		name        string
		args        args
		assertValue assert.ValueAssertionFunc
		assertError assert.ErrorAssertionFunc
	}{
		{
			name: "nil raw returns empty slice",
			args: args{
				raw:          nil,
				instructions: nil,
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				msgs := i.([]MessagePromptRequest)
				return assert.Empty(t, msgs)
			},
			assertError: assert.NoError,
		},
		{
			name: "null raw returns empty slice",
			args: args{
				raw:          json.RawMessage(`null`),
				instructions: nil,
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				msgs := i.([]MessagePromptRequest)
				return assert.Empty(t, msgs)
			},
			assertError: assert.NoError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseInput(tt.args.raw, tt.args.instructions)
			tt.assertError(t, err)
			tt.assertValue(t, got)
		})
	}
}

func TestParseInput_invalidJSON(t *testing.T) {
	type args struct {
		raw          json.RawMessage
		instructions *string
	}
	tests := []struct {
		name        string
		args        args
		assertValue assert.ValueAssertionFunc
		assertError assert.ErrorAssertionFunc
	}{
		{
			name: "invalid JSON returns error",
			args: args{
				raw:          json.RawMessage(`{invalid`),
				instructions: nil,
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				return assert.Nil(t, i)
			},
			assertError: assert.Error,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseInput(tt.args.raw, tt.args.instructions)
			tt.assertError(t, err)
			tt.assertValue(t, got)
		})
	}
}

// --- Models handler test ---

func TestModels_returnsListModelsResponse(t *testing.T) {
	tests := []struct {
		name        string
		models      []Model
		assertValue assert.ValueAssertionFunc
		assertError assert.ErrorAssertionFunc
	}{
		{
			name: "returns list of models",
			models: []Model{
				{ID: "claude-sonnet", OwnedBy: "anthropic"},
				{ID: "gpt-4", OwnedBy: "openai"},
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				rec := i.(*httptest.ResponseRecorder)
				if !assert.Equal(t, http.StatusOK, rec.Code) {
					return false
				}
				var resp modelsResponse
				err := json.Unmarshal(rec.Body.Bytes(), &resp)
				return assert.NoError(t, err) &&
					assert.Equal(t, "list", resp.Object) &&
					assert.Len(t, resp.Data, 2) &&
					assert.Equal(t, "claude-sonnet", resp.Data[0].ID) &&
					assert.Equal(t, "model", resp.Data[0].Object) &&
					assert.Equal(t, "anthropic", resp.Data[0].OwnedBy) &&
					assert.Equal(t, "gpt-4", resp.Data[1].ID)
			},
			assertError: func(t assert.TestingT, err error, _ ...interface{}) bool {
				return assert.NoError(t, err)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fp := &fakePrompter{models: tt.models}
			h := NewHandler(fp)
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
			h.Models(rec, req)
			tt.assertValue(t, rec)
		})
	}
}

// --- Responses handler tests ---

func TestResponses_invalidJSON(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		assertValue assert.ValueAssertionFunc
		assertError assert.ErrorAssertionFunc
	}{
		{
			name: "invalid JSON returns 400",
			body: `{not valid json`,
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				rec := i.(*httptest.ResponseRecorder)
				if !assert.Equal(t, http.StatusBadRequest, rec.Code) {
					return false
				}
				var resp errorResponse
				err := json.Unmarshal(rec.Body.Bytes(), &resp)
				return assert.NoError(t, err) &&
					assert.Equal(t, "invalid_request_error", resp.Error.Type)
			},
			assertError: func(t assert.TestingT, err error, _ ...interface{}) bool {
				return assert.NoError(t, err)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewHandler(&fakePrompter{})
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(tt.body))
			h.Responses(rec, req)
			tt.assertValue(t, rec)
		})
	}
}

func TestResponses_missingModel(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		assertValue assert.ValueAssertionFunc
		assertError assert.ErrorAssertionFunc
	}{
		{
			name: "empty model returns 400",
			body: `{"model":"","input":"hi"}`,
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				rec := i.(*httptest.ResponseRecorder)
				if !assert.Equal(t, http.StatusBadRequest, rec.Code) {
					return false
				}
				var resp errorResponse
				err := json.Unmarshal(rec.Body.Bytes(), &resp)
				return assert.NoError(t, err) &&
					assert.Equal(t, "invalid_request_error", resp.Error.Type) &&
					assert.Contains(t, resp.Error.Message, "model is required")
			},
			assertError: func(t assert.TestingT, err error, _ ...interface{}) bool {
				return assert.NoError(t, err)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewHandler(&fakePrompter{})
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(tt.body))
			h.Responses(rec, req)
			tt.assertValue(t, rec)
		})
	}
}

func TestResponses_modelNotFound(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		assertValue assert.ValueAssertionFunc
		assertError assert.ErrorAssertionFunc
	}{
		{
			name: "unknown model returns 404",
			body: `{"model":"unknown-model","input":"hello"}`,
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				rec := i.(*httptest.ResponseRecorder)
				if !assert.Equal(t, http.StatusNotFound, rec.Code) {
					return false
				}
				var resp errorResponse
				err := json.Unmarshal(rec.Body.Bytes(), &resp)
				return assert.NoError(t, err) &&
					assert.Equal(t, "model_not_found", resp.Error.Type)
			},
			assertError: func(t assert.TestingT, err error, _ ...interface{}) bool {
				return assert.NoError(t, err)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fp := &fakePrompter{resolveErr: errors.New("not found")}
			h := NewHandler(fp)
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(tt.body))
			h.Responses(rec, req)
			tt.assertValue(t, rec)
		})
	}
}

func TestResponses_nonStream_textOnly(t *testing.T) {
	tests := []struct {
		name        string
		chunks      []SendPromptResponse
		assertValue assert.ValueAssertionFunc
		assertError assert.ErrorAssertionFunc
	}{
		{
			name: "text chunks collected into single output_text",
			chunks: []SendPromptResponse{
				{Kind: ChunkText, Text: "Hello"},
				{Kind: ChunkText, Text: ", world!"},
				{Kind: ChunkThought, Text: "thinking"}, // should be ignored
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				rec := i.(*httptest.ResponseRecorder)
				if !assert.Equal(t, http.StatusOK, rec.Code) {
					return false
				}
				var resp responseObject
				err := json.Unmarshal(rec.Body.Bytes(), &resp)
				return assert.NoError(t, err) &&
					assert.Equal(t, "response", resp.Object) &&
					assert.Equal(t, "completed", resp.Status) &&
					assert.Equal(t, "test-model", resp.Model) &&
					assert.Len(t, resp.Output, 1) &&
					assert.Equal(t, "message", resp.Output[0].Type) &&
					assert.Equal(t, "assistant", resp.Output[0].Role) &&
					assert.Equal(t, "completed", resp.Output[0].Status) &&
					assert.Len(t, resp.Output[0].Content, 1) &&
					assert.Equal(t, "output_text", resp.Output[0].Content[0].Type) &&
					assert.Equal(t, "Hello, world!", resp.Output[0].Content[0].Text) &&
					assert.NotNil(t, resp.Output[0].Content[0].Annotations) &&
					assert.NotNil(t, resp.CompletedAt) &&
					assert.Contains(t, resp.ID, "resp_") &&
					assert.Contains(t, resp.Output[0].ID, "msg_")
			},
			assertError: func(t assert.TestingT, err error, _ ...interface{}) bool {
				return assert.NoError(t, err)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			route := &fakePromptRoute{chunks: tt.chunks}
			fp := &fakePrompter{route: route}
			h := NewHandler(fp)
			rec := httptest.NewRecorder()
			body := `{"model":"test-model","input":"hi","stream":false}`
			req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
			h.Responses(rec, req)
			tt.assertValue(t, rec)
		})
	}
}

func TestResponses_nonStream_withImage(t *testing.T) {
	tests := []struct {
		name        string
		chunks      []SendPromptResponse
		assertValue assert.ValueAssertionFunc
		assertError assert.ErrorAssertionFunc
	}{
		{
			name: "text and image chunks in output",
			chunks: []SendPromptResponse{
				{Kind: ChunkText, Text: "Here is an image:"},
				{Kind: ChunkImage, ImageB64: "iVBOR", MimeType: "image/png"},
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				rec := i.(*httptest.ResponseRecorder)
				if !assert.Equal(t, http.StatusOK, rec.Code) {
					return false
				}
				var resp responseObject
				err := json.Unmarshal(rec.Body.Bytes(), &resp)
				return assert.NoError(t, err) &&
					assert.Len(t, resp.Output[0].Content, 2) &&
					assert.Equal(t, "output_text", resp.Output[0].Content[0].Type) &&
					assert.Equal(t, "Here is an image:", resp.Output[0].Content[0].Text) &&
					assert.Equal(t, "output_image", resp.Output[0].Content[1].Type) &&
					assert.Equal(t, "data:image/png;base64,iVBOR", resp.Output[0].Content[1].ImageURL)
			},
			assertError: func(t assert.TestingT, err error, _ ...interface{}) bool {
				return assert.NoError(t, err)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			route := &fakePromptRoute{chunks: tt.chunks}
			fp := &fakePrompter{route: route}
			h := NewHandler(fp)
			rec := httptest.NewRecorder()
			body := `{"model":"test-model","input":"hi","stream":false}`
			req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
			h.Responses(rec, req)
			tt.assertValue(t, rec)
		})
	}
}

func TestResponses_stream_textOnly(t *testing.T) {
	tests := []struct {
		name        string
		chunks      []SendPromptResponse
		assertValue assert.ValueAssertionFunc
		assertError assert.ErrorAssertionFunc
	}{
		{
			name: "SSE event sequence for text-only streaming",
			chunks: []SendPromptResponse{
				{Kind: ChunkText, Text: "Hello"},
				{Kind: ChunkText, Text: " world"},
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				rec := i.(*httptest.ResponseRecorder)

				// Check SSE headers.
				if !assert.Equal(t, "text/event-stream", rec.Header().Get("Content-Type")) {
					return false
				}

				body := rec.Body.String()
				events := parseSSEEvents(body)

				// Expect: created, in_progress, output_item.added, content_part.added,
				//         2x output_text.delta, output_text.done, content_part.done,
				//         output_item.done, completed = 10 events
				if !assert.Len(t, events, 10) {
					return false
				}

				return assert.Equal(t, "response.created", events[0].eventType) &&
					assert.Equal(t, "response.in_progress", events[1].eventType) &&
					assert.Equal(t, "response.output_item.added", events[2].eventType) &&
					assert.Equal(t, "response.content_part.added", events[3].eventType) &&
					assert.Equal(t, "response.output_text.delta", events[4].eventType) &&
					assert.Equal(t, "response.output_text.delta", events[5].eventType) &&
					assert.Equal(t, "response.output_text.done", events[6].eventType) &&
					assert.Equal(t, "response.content_part.done", events[7].eventType) &&
					assert.Equal(t, "response.output_item.done", events[8].eventType) &&
					assert.Equal(t, "response.completed", events[9].eventType) &&
					// Check delta content
					assert.Contains(t, events[4].data, `"delta":"Hello"`) &&
					assert.Contains(t, events[5].data, `"delta":" world"`) &&
					// Check final text
					assert.Contains(t, events[6].data, `"text":"Hello world"`)
			},
			assertError: func(t assert.TestingT, err error, _ ...interface{}) bool {
				return assert.NoError(t, err)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			route := &fakePromptRoute{chunks: tt.chunks}
			fp := &fakePrompter{route: route}
			h := NewHandler(fp)
			rec := httptest.NewRecorder()
			body := `{"model":"test-model","input":"hi","stream":true}`
			req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
			h.Responses(rec, req)
			tt.assertValue(t, rec)
		})
	}
}

func TestResponses_stream_eventSequenceNumbers(t *testing.T) {
	tests := []struct {
		name        string
		chunks      []SendPromptResponse
		assertValue assert.ValueAssertionFunc
		assertError assert.ErrorAssertionFunc
	}{
		{
			name: "sequence numbers are monotonically increasing",
			chunks: []SendPromptResponse{
				{Kind: ChunkText, Text: "A"},
				{Kind: ChunkText, Text: "B"},
				{Kind: ChunkText, Text: "C"},
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				rec := i.(*httptest.ResponseRecorder)
				body := rec.Body.String()
				events := parseSSEEvents(body)

				for idx, ev := range events {
					var raw map[string]json.RawMessage
					if err := json.Unmarshal([]byte(ev.data), &raw); err != nil {
						return assert.Fail(t, "failed to parse event data", "event %d: %v", idx, err)
					}
					var seqNum int
					if err := json.Unmarshal(raw["sequence_number"], &seqNum); err != nil {
						return assert.Fail(t, "failed to parse sequence_number", "event %d: %v", idx, err)
					}
					if !assert.Equal(t, idx, seqNum, "event %d has wrong sequence_number", idx) {
						return false
					}
				}
				return true
			},
			assertError: func(t assert.TestingT, err error, _ ...interface{}) bool {
				return assert.NoError(t, err)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			route := &fakePromptRoute{chunks: tt.chunks}
			fp := &fakePrompter{route: route}
			h := NewHandler(fp)
			rec := httptest.NewRecorder()
			body := `{"model":"test-model","input":"hi","stream":true}`
			req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
			h.Responses(rec, req)
			tt.assertValue(t, rec)
		})
	}
}

// sseEvent holds a parsed SSE event.
type sseEvent struct {
	eventType string
	data      string
}

// parseSSEEvents parses SSE-formatted text into individual events.
func parseSSEEvents(body string) []sseEvent {
	var events []sseEvent
	blocks := strings.Split(body, "\n\n")
	for _, block := range blocks {
		block = strings.TrimSpace(block)
		if block == "" {
			continue
		}
		var ev sseEvent
		for _, line := range strings.Split(block, "\n") {
			if strings.HasPrefix(line, "event: ") {
				ev.eventType = strings.TrimPrefix(line, "event: ")
			} else if strings.HasPrefix(line, "data: ") {
				ev.data = strings.TrimPrefix(line, "data: ")
			}
		}
		if ev.eventType != "" {
			events = append(events, ev)
		}
	}
	return events
}

// --- Chat Completions tests ---

func TestParseChatMessages_stringContent(t *testing.T) {
	tests := []struct {
		name        string
		messages    []chatMessage
		assertValue assert.ValueAssertionFunc
		assertError assert.ErrorAssertionFunc
	}{
		{
			name: "single user message with string content",
			messages: []chatMessage{
				{Role: "user", Content: json.RawMessage(`"Hello"`)},
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				msgs := i.([]MessagePromptRequest)
				return assert.Len(t, msgs, 1) &&
					assert.Equal(t, "user", msgs[0].Role) &&
					assert.Len(t, msgs[0].Content, 1) &&
					assert.Equal(t, ContentText, msgs[0].Content[0].Kind) &&
					assert.Equal(t, "Hello", msgs[0].Content[0].Text)
			},
			assertError: assert.NoError,
		},
		{
			name: "multi-turn conversation",
			messages: []chatMessage{
				{Role: "system", Content: json.RawMessage(`"You are helpful"`)},
				{Role: "user", Content: json.RawMessage(`"Hi"`)},
				{Role: "assistant", Content: json.RawMessage(`"Hello!"`)},
				{Role: "user", Content: json.RawMessage(`"How are you?"`)},
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				msgs := i.([]MessagePromptRequest)
				return assert.Len(t, msgs, 4) &&
					assert.Equal(t, "system", msgs[0].Role) &&
					assert.Equal(t, "user", msgs[1].Role) &&
					assert.Equal(t, "assistant", msgs[2].Role) &&
					assert.Equal(t, "user", msgs[3].Role)
			},
			assertError: assert.NoError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseChatMessages(tt.messages)
			tt.assertError(t, err)
			tt.assertValue(t, got)
		})
	}
}

func TestParseChatMessages_multimodalContent(t *testing.T) {
	tests := []struct {
		name        string
		messages    []chatMessage
		assertValue assert.ValueAssertionFunc
		assertError assert.ErrorAssertionFunc
	}{
		{
			name: "text and image_url content parts",
			messages: []chatMessage{
				{Role: "user", Content: json.RawMessage(`[
					{"type":"text","text":"Describe this"},
					{"type":"image_url","image_url":{"url":"data:image/png;base64,abc123"}}
				]`)},
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				msgs := i.([]MessagePromptRequest)
				return assert.Len(t, msgs, 1) &&
					assert.Len(t, msgs[0].Content, 2) &&
					assert.Equal(t, ContentText, msgs[0].Content[0].Kind) &&
					assert.Equal(t, "Describe this", msgs[0].Content[0].Text) &&
					assert.Equal(t, ContentImage, msgs[0].Content[1].Kind) &&
					assert.Equal(t, "abc123", msgs[0].Content[1].ImageB64) &&
					assert.Equal(t, "image/png", msgs[0].Content[1].MimeType)
			},
			assertError: assert.NoError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseChatMessages(tt.messages)
			tt.assertError(t, err)
			tt.assertValue(t, got)
		})
	}
}

func TestCompletions_invalidJSON(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		assertValue assert.ValueAssertionFunc
	}{
		{
			name: "invalid JSON returns 400",
			body: "{invalid",
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				rec := i.(*httptest.ResponseRecorder)
				return assert.Equal(t, http.StatusBadRequest, rec.Code)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewHandler(&fakePrompter{})
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(tt.body))
			h.Completions(rec, req)
			tt.assertValue(t, rec)
		})
	}
}

func TestCompletions_missingMessages(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		assertValue assert.ValueAssertionFunc
	}{
		{
			name: "empty messages returns 400",
			body: `{"model":"test","messages":[]}`,
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				rec := i.(*httptest.ResponseRecorder)
				return assert.Equal(t, http.StatusBadRequest, rec.Code)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewHandler(&fakePrompter{})
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(tt.body))
			h.Completions(rec, req)
			tt.assertValue(t, rec)
		})
	}
}

func TestCompletions_nonStream(t *testing.T) {
	tests := []struct {
		name        string
		chunks      []SendPromptResponse
		assertValue assert.ValueAssertionFunc
	}{
		{
			name: "text chunks collected into single choice",
			chunks: []SendPromptResponse{
				{Kind: ChunkText, Text: "Hello "},
				{Kind: ChunkText, Text: "world!"},
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				rec := i.(*httptest.ResponseRecorder)
				if !assert.Equal(t, http.StatusOK, rec.Code) {
					return false
				}
				var resp map[string]any
				json.Unmarshal(rec.Body.Bytes(), &resp)
				return assert.Equal(t, "chat.completion", resp["object"]) &&
					assert.Len(t, resp["choices"].([]any), 1) &&
					assert.Equal(t, "Hello world!",
						resp["choices"].([]any)[0].(map[string]any)["message"].(map[string]any)["content"]) &&
					assert.Equal(t, "stop",
						resp["choices"].([]any)[0].(map[string]any)["finish_reason"])
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			route := &fakePromptRoute{chunks: tt.chunks}
			h := NewHandler(&fakePrompter{route: route})
			body := `{"model":"test/m","messages":[{"role":"user","content":"hi"}],"stream":false}`
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
			h.Completions(rec, req)
			tt.assertValue(t, rec)
		})
	}
}

func TestCompletions_stream(t *testing.T) {
	tests := []struct {
		name        string
		chunks      []SendPromptResponse
		assertValue assert.ValueAssertionFunc
	}{
		{
			name: "SSE stream with role, content deltas, finish_reason, and DONE",
			chunks: []SendPromptResponse{
				{Kind: ChunkText, Text: "Hi"},
				{Kind: ChunkText, Text: " there"},
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				rec := i.(*httptest.ResponseRecorder)
				if !assert.Equal(t, "text/event-stream", rec.Header().Get("Content-Type")) {
					return false
				}
				body := rec.Body.String()
				// Should have role chunk, 2 content chunks, finish chunk, DONE
				lines := strings.Split(body, "\n")
				var dataLines []string
				for _, l := range lines {
					if strings.HasPrefix(l, "data: ") {
						dataLines = append(dataLines, l)
					}
				}
				// 1 role + 2 content + 1 finish + 1 DONE = 5 data lines
				if !assert.Len(t, dataLines, 5) {
					return false
				}
				// First data line: role
				assert.Contains(t, dataLines[0], `"role":"assistant"`)
				// Content deltas
				assert.Contains(t, dataLines[1], `"content":"Hi"`)
				assert.Contains(t, dataLines[2], `"content":" there"`)
				// Finish reason
				assert.Contains(t, dataLines[3], `"finish_reason":"stop"`)
				// DONE
				assert.Equal(t, "data: [DONE]", dataLines[4])
				return true
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			route := &fakePromptRoute{chunks: tt.chunks}
			h := NewHandler(&fakePrompter{route: route})
			body := `{"model":"test/m","messages":[{"role":"user","content":"hi"}],"stream":true}`
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
			h.Completions(rec, req)
			tt.assertValue(t, rec)
		})
	}
}

// --- Tool call parsing tests ---

func TestParseChatMessages_toolRole(t *testing.T) {
	tests := []struct {
		name        string
		messages    []chatMessage
		assertValue assert.ValueAssertionFunc
		assertError assert.ErrorAssertionFunc
	}{
		{
			name: "tool result message",
			messages: []chatMessage{
				{
					Role:       "tool",
					Content:    json.RawMessage(`"temp is 18C"`),
					ToolCallID: "call_1",
				},
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				msgs := i.([]MessagePromptRequest)
				return assert.Len(t, msgs, 1) &&
					assert.Equal(t, "tool", msgs[0].Role) &&
					assert.Len(t, msgs[0].Content, 1) &&
					assert.Equal(t, ContentToolResult, msgs[0].Content[0].Kind) &&
					assert.Equal(t, "call_1", msgs[0].Content[0].ToolCallID) &&
					assert.Equal(t, "temp is 18C", msgs[0].Content[0].Text)
			},
			assertError: assert.NoError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseChatMessages(tt.messages)
			tt.assertError(t, err)
			tt.assertValue(t, got)
		})
	}
}

func TestParseChatMessages_assistantWithToolCalls(t *testing.T) {
	tests := []struct {
		name        string
		messages    []chatMessage
		assertValue assert.ValueAssertionFunc
		assertError assert.ErrorAssertionFunc
	}{
		{
			name: "assistant with tool_calls is preserved as text context",
			messages: []chatMessage{
				{
					Role:      "assistant",
					Content:   json.RawMessage(`null`),
					ToolCalls: json.RawMessage(`[{"id":"call_1","type":"function","function":{"name":"get_weather","arguments":"{\"location\":\"Paris\"}"}}]`),
				},
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				msgs := i.([]MessagePromptRequest)
				return assert.Len(t, msgs, 1) &&
					assert.Equal(t, "assistant", msgs[0].Role) &&
					assert.Len(t, msgs[0].Content, 1) &&
					assert.Equal(t, ContentText, msgs[0].Content[0].Kind) &&
					assert.Contains(t, msgs[0].Content[0].Text, "get_weather") &&
					assert.Contains(t, msgs[0].Content[0].Text, "call_1")
			},
			assertError: assert.NoError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseChatMessages(tt.messages)
			tt.assertError(t, err)
			tt.assertValue(t, got)
		})
	}
}

// --- Tool call response tests ---

func TestCompletions_nonStream_toolCalls(t *testing.T) {
	tests := []struct {
		name        string
		chunks      []SendPromptResponse
		assertValue assert.ValueAssertionFunc
	}{
		{
			name: "tool calls returned with finish_reason tool_calls",
			chunks: []SendPromptResponse{
				{
					Kind: ChunkToolCall,
					ToolCalls: []ToolCall{
						{ID: "call_1", Name: "get_weather", Arguments: `{"location":"Paris"}`},
					},
				},
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				rec := i.(*httptest.ResponseRecorder)
				var resp chatCompletionResponse
				if !assert.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp)) {
					return false
				}
				if !assert.Len(t, resp.Choices, 1) {
					return false
				}
				c := resp.Choices[0]
				return assert.Equal(t, "tool_calls", c.FinishReason) &&
					assert.Nil(t, c.Message.Content) &&
					assert.Len(t, c.Message.ToolCalls, 1) &&
					assert.Equal(t, "call_1", c.Message.ToolCalls[0].ID) &&
					assert.Equal(t, "function", c.Message.ToolCalls[0].Type) &&
					assert.Equal(t, "get_weather", c.Message.ToolCalls[0].Function.Name) &&
					assert.Equal(t, `{"location":"Paris"}`, c.Message.ToolCalls[0].Function.Arguments)
			},
		},
		{
			name: "multiple tool calls in single response",
			chunks: []SendPromptResponse{
				{
					Kind: ChunkToolCall,
					ToolCalls: []ToolCall{
						{ID: "call_1", Name: "get_weather", Arguments: `{"location":"Paris"}`},
						{ID: "call_2", Name: "search", Arguments: `{"query":"restaurants"}`},
					},
				},
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				rec := i.(*httptest.ResponseRecorder)
				var resp chatCompletionResponse
				if !assert.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp)) {
					return false
				}
				c := resp.Choices[0]
				return assert.Equal(t, "tool_calls", c.FinishReason) &&
					assert.Len(t, c.Message.ToolCalls, 2) &&
					assert.Equal(t, "get_weather", c.Message.ToolCalls[0].Function.Name) &&
					assert.Equal(t, "search", c.Message.ToolCalls[1].Function.Name)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			route := &fakePromptRoute{chunks: tt.chunks}
			h := NewHandler(&fakePrompter{route: route})
			body := `{"model":"test/m","messages":[{"role":"user","content":"hi"}]}`
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
			h.Completions(rec, req)
			tt.assertValue(t, rec)
		})
	}
}

func TestCompletions_stream_toolCalls(t *testing.T) {
	tests := []struct {
		name        string
		chunks      []SendPromptResponse
		assertValue assert.ValueAssertionFunc
	}{
		{
			name: "streamed tool calls with finish_reason tool_calls",
			chunks: []SendPromptResponse{
				{
					Kind: ChunkToolCall,
					ToolCalls: []ToolCall{
						{ID: "call_1", Name: "get_weather", Arguments: `{"location":"Paris"}`},
					},
				},
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				rec := i.(*httptest.ResponseRecorder)
				body := rec.Body.String()
				lines := strings.Split(body, "\n")
				var dataLines []string
				for _, l := range lines {
					if strings.HasPrefix(l, "data: ") {
						dataLines = append(dataLines, l)
					}
				}
				// Expect: role chunk, tool_calls chunk, finish chunk, [DONE]
				if !assert.GreaterOrEqual(t, len(dataLines), 3) {
					return false
				}
				// Check tool_calls chunk contains the tool call.
				var foundToolCall bool
				var foundFinish bool
				for _, dl := range dataLines {
					if dl == "data: [DONE]" {
						continue
					}
					raw := strings.TrimPrefix(dl, "data: ")
					var chunk chatCompletionChunk
					if json.Unmarshal([]byte(raw), &chunk) != nil {
						continue
					}
					if len(chunk.Choices) > 0 && len(chunk.Choices[0].Delta.ToolCalls) > 0 {
						tc := chunk.Choices[0].Delta.ToolCalls[0]
						foundToolCall = assert.Equal(t, "call_1", tc.ID) &&
							assert.Equal(t, "get_weather", tc.Function.Name)
					}
					if len(chunk.Choices) > 0 && chunk.Choices[0].FinishReason != nil && *chunk.Choices[0].FinishReason == "tool_calls" {
						foundFinish = true
					}
				}
				return assert.True(t, foundToolCall, "expected tool_call delta chunk") &&
					assert.True(t, foundFinish, "expected finish_reason tool_calls")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			route := &fakePromptRoute{chunks: tt.chunks}
			h := NewHandler(&fakePrompter{route: route})
			body := `{"model":"test/m","messages":[{"role":"user","content":"hi"}],"stream":true}`
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
			h.Completions(rec, req)
			tt.assertValue(t, rec)
		})
	}
}
