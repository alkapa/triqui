package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type mockPrompter struct {
	models []ModelInfo
	chunks []string
}

func (m *mockPrompter) Resolve(modelID string) (PromptRoute, error) {
	for _, mod := range m.models {
		if mod.ID == modelID {
			chunks := m.chunks
			return PromptRoute{
				Model: "real-model",
				SendPrompt: func(_ context.Context, _ string, _ []Message) (<-chan string, error) {
					ch := make(chan string, len(chunks))
					for _, c := range chunks {
						ch <- c
					}
					close(ch)
					return ch, nil
				},
			}, nil
		}
	}
	return PromptRoute{}, fmt.Errorf("model %q not found", modelID)
}

func (m *mockPrompter) AllModels() []ModelInfo {
	return m.models
}

func TestModelsHandler(t *testing.T) {
	h := NewHandler(&mockPrompter{
		models: []ModelInfo{{ID: "claude/opus", OwnedBy: "claude"}},
	})

	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	w := httptest.NewRecorder()
	h.Models(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var body ModelsResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if body.Object != "list" {
		t.Fatalf("expected object list, got %s", body.Object)
	}
	if len(body.Data) != 1 || body.Data[0].ID != "claude/opus" {
		t.Fatalf("unexpected models: %+v", body.Data)
	}
}

func TestCompletionsNonStreamingSuccess(t *testing.T) {
	h := NewHandler(&mockPrompter{
		models: []ModelInfo{{ID: "claude/opus", OwnedBy: "claude"}},
		chunks: []string{"Hello", " world"},
	})

	body := `{"model":"claude/opus","messages":[{"role":"user","content":"hi"}],"stream":false}`
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.Completions(w, req)

	if w.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Result().StatusCode)
	}

	var resp ChatCompletionResponse
	if err := json.NewDecoder(w.Result().Body).Decode(&resp); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if resp.Object != "chat.completion" {
		t.Fatalf("expected chat.completion, got %s", resp.Object)
	}
	if len(resp.Choices) != 1 || resp.Choices[0].Message.Content != "Hello world" {
		t.Fatalf("unexpected choices: %+v", resp.Choices)
	}
	if resp.Choices[0].FinishReason != "stop" {
		t.Fatalf("expected finish_reason stop, got %s", resp.Choices[0].FinishReason)
	}
}

func TestCompletionsStreamingSuccess(t *testing.T) {
	h := NewHandler(&mockPrompter{
		models: []ModelInfo{{ID: "claude/opus", OwnedBy: "claude"}},
		chunks: []string{"Hello", " world"},
	})

	body := `{"model":"claude/opus","messages":[{"role":"user","content":"hi"}],"stream":true}`
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.Completions(w, req)

	if w.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Result().StatusCode)
	}
	if ct := w.Result().Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("expected text/event-stream, got %s", ct)
	}

	result := w.Body.String()
	if !strings.Contains(result, "data: [DONE]") {
		t.Fatal("expected data: [DONE] in stream")
	}
	if !strings.Contains(result, `"role":"assistant"`) {
		t.Fatal("expected role assistant in first chunk")
	}
	if !strings.Contains(result, `"finish_reason":"stop"`) {
		t.Fatal("expected finish_reason stop in final chunk")
	}
}

func TestCompletionsBadJSON(t *testing.T) {
	h := NewHandler(&mockPrompter{})
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader("not json"))
	w := httptest.NewRecorder()
	h.Completions(w, req)
	if w.Result().StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Result().StatusCode)
	}
}

func TestCompletionsEmptyMessages(t *testing.T) {
	h := NewHandler(&mockPrompter{})
	body := `{"model":"x","messages":[],"stream":false}`
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.Completions(w, req)
	if w.Result().StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Result().StatusCode)
	}
}

func TestCompletionsUnknownModel(t *testing.T) {
	h := NewHandler(&mockPrompter{models: []ModelInfo{{ID: "claude/opus", OwnedBy: "x"}}})
	body := `{"model":"nonexistent","messages":[{"role":"user","content":"hi"}],"stream":false}`
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.Completions(w, req)
	if w.Result().StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Result().StatusCode)
	}
}
