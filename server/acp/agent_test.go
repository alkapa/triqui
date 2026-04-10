package acp

import (
	"context"
	"testing"

	acpsdk "github.com/coder/acp-go-sdk"
)

func TestRequestPermissionAlwaysCancels(t *testing.T) {
	agent := &Agent{}
	resp, err := agent.RequestPermission(context.Background(), acpsdk.RequestPermissionRequest{
		ToolCall: acpsdk.RequestPermissionToolCall{},
		Options: []acpsdk.PermissionOption{
			{OptionId: "opt-1", Name: "Allow", Kind: acpsdk.PermissionOptionKindAllowOnce},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Outcome.Cancelled == nil {
		t.Fatal("expected permission to be cancelled")
	}
}

func TestWriteTextFileReturnsError(t *testing.T) {
	agent := &Agent{}
	_, err := agent.WriteTextFile(context.Background(), acpsdk.WriteTextFileRequest{Path: "/tmp/test", Content: "x"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestReadTextFileReturnsError(t *testing.T) {
	agent := &Agent{}
	_, err := agent.ReadTextFile(context.Background(), acpsdk.ReadTextFileRequest{Path: "/tmp/test"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestCreateTerminalReturnsError(t *testing.T) {
	agent := &Agent{}
	_, err := agent.CreateTerminal(context.Background(), acpsdk.CreateTerminalRequest{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestSessionUpdateCapturesTextChunks(t *testing.T) {
	chunks := make(chan string, 10)
	agent := &Agent{chunks: chunks}

	err := agent.SessionUpdate(context.Background(), acpsdk.SessionNotification{
		Update: acpsdk.SessionUpdate{
			AgentMessageChunk: &acpsdk.SessionUpdateAgentMessageChunk{
				Content: acpsdk.ContentBlock{
					Text: &acpsdk.ContentBlockText{Text: "hello world"},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	select {
	case chunk := <-chunks:
		if chunk != "hello world" {
			t.Fatalf("expected 'hello world', got %q", chunk)
		}
	default:
		t.Fatal("expected chunk in channel")
	}
}

func TestBuildPromptText(t *testing.T) {
	messages := []Message{
		{Role: "system", Content: "You are helpful."},
		{Role: "user", Content: "Hello"},
		{Role: "assistant", Content: "Hi there!"},
		{Role: "user", Content: "What is Go?"},
	}
	result := buildPromptText(messages)
	expected := "[system] You are helpful.\n\n[user] Hello\n\n[assistant] Hi there!\n\n[user] What is Go?"
	if result != expected {
		t.Fatalf("unexpected prompt text:\ngot:  %q\nwant: %q", result, expected)
	}
}

func TestBuildPromptTextSingleMessage(t *testing.T) {
	messages := []Message{
		{Role: "user", Content: "hi"},
	}
	result := buildPromptText(messages)
	if result != "[user] hi" {
		t.Fatalf("unexpected: %q", result)
	}
}

func TestSessionUpdateIgnoresNonTextUpdates(t *testing.T) {
	chunks := make(chan string, 10)
	agent := &Agent{chunks: chunks}

	err := agent.SessionUpdate(context.Background(), acpsdk.SessionNotification{
		Update: acpsdk.SessionUpdate{
			Plan: &acpsdk.SessionUpdatePlan{},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	select {
	case chunk := <-chunks:
		t.Fatalf("did not expect chunk, got %q", chunk)
	default:
		// good
	}
}
