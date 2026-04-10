package server

import (
	"encoding/json"
	"testing"
)

func TestChatCompletionRequestUnmarshal(t *testing.T) {
	raw := `{"model":"claude/opus","messages":[{"role":"user","content":"hello"}],"stream":true}`
	var req ChatCompletionRequest
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if req.Model != "claude/opus" {
		t.Fatalf("expected model claude/opus, got %s", req.Model)
	}
	if !req.Stream {
		t.Fatal("expected stream true")
	}
	if len(req.Messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(req.Messages))
	}
	if req.Messages[0].Role != "user" || req.Messages[0].Content != "hello" {
		t.Fatalf("unexpected message: %+v", req.Messages[0])
	}
}

func TestChatCompletionResponseMarshal(t *testing.T) {
	resp := ChatCompletionResponse{
		ID:      "chatcmpl-abc",
		Object:  "chat.completion",
		Created: 1234567890,
		Model:   "claude/opus",
		Choices: []Choice{
			{Index: 0, Message: Message{Role: "assistant", Content: "hi"}, FinishReason: "stop"},
		},
	}
	data, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	var m map[string]any
	if unmarshalErr := json.Unmarshal(data, &m); unmarshalErr != nil {
		t.Fatalf("unmarshal failed: %v", unmarshalErr)
	}
	if m["object"] != "chat.completion" {
		t.Fatalf("expected object chat.completion, got %v", m["object"])
	}
	if m["usage"] != nil {
		t.Fatalf("expected usage to be null, got %v", m["usage"])
	}
}

func TestChatCompletionChunkMarshal(t *testing.T) {
	stop := "stop"
	chunk := ChatCompletionChunk{
		ID:      "chatcmpl-abc",
		Object:  "chat.completion.chunk",
		Created: 1234567890,
		Model:   "claude/opus",
		Choices: []ChunkChoice{
			{Index: 0, Delta: Delta{Content: "hello"}, FinishReason: &stop},
		},
	}
	data, err := json.Marshal(chunk)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	if !json.Valid(data) {
		t.Fatal("invalid JSON output")
	}
}

func TestModelsResponseMarshal(t *testing.T) {
	resp := ModelsResponse{
		Object: "list",
		Data: []ModelObject{
			{ID: "claude/opus", Object: "model", Created: 1234567890, OwnedBy: "claude"},
		},
	}
	data, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	var m map[string]any
	if unmarshalErr := json.Unmarshal(data, &m); unmarshalErr != nil {
		t.Fatalf("unmarshal failed: %v", unmarshalErr)
	}
	if m["object"] != "list" {
		t.Fatalf("expected object list, got %v", m["object"])
	}
}
