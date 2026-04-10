package acp

import (
	"testing"

	"triqui/config"
)

func TestRouterResolveFindsModel(t *testing.T) {
	agent := &Agent{name: "test-agent"}
	r := NewRouter(
		map[string]*Agent{"test-agent": agent},
		&config.Config{
			Agents: []config.Agent{
				{
					Name: "test-agent",
					Models: []config.Model{
						{ID: "claude/opus", Model: "opus"},
						{ID: "claude/haiku", Model: "haiku"},
					},
				},
			},
		},
	)

	route, err := r.Resolve("claude/opus")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if route.Model != "opus" {
		t.Fatalf("expected model opus, got %s", route.Model)
	}
	if route.SendPrompt == nil {
		t.Fatal("expected SendPrompt to be set")
	}
}

func TestRouterResolveUnknownModelFails(t *testing.T) {
	r := NewRouter(map[string]*Agent{}, &config.Config{Agents: []config.Agent{}})
	_, err := r.Resolve("nonexistent")
	if err == nil {
		t.Fatal("expected error for unknown model")
	}
}

func TestRouterAllModelsReturnsList(t *testing.T) {
	agent := &Agent{name: "test-agent"}
	r := NewRouter(
		map[string]*Agent{"test-agent": agent},
		&config.Config{
			Agents: []config.Agent{
				{
					Name: "test-agent",
					Models: []config.Model{
						{ID: "claude/opus", Model: "opus"},
						{ID: "claude/haiku", Model: "haiku"},
					},
				},
			},
		},
	)

	models := r.AllModels()
	if len(models) != 2 {
		t.Fatalf("expected 2 models, got %d", len(models))
	}
}
