package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadValidConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "triqui.yaml")
	data := []byte(`server:
  port: 9090
agents:
  - name: "claude"
    command: "npx -y @zed-industries/claude-agent-acp"
    models:
      - id: "claude/opus"
        model: "opus"
`)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Server.Port != 9090 {
		t.Fatalf("expected port 9090, got %d", cfg.Server.Port)
	}
	if len(cfg.Agents) != 1 {
		t.Fatalf("expected 1 agent, got %d", len(cfg.Agents))
	}
	if cfg.Agents[0].Models[0].ID != "claude/opus" {
		t.Fatalf("expected model id claude/opus, got %s", cfg.Agents[0].Models[0].ID)
	}
}

func TestLoadMissingFileFails(t *testing.T) {
	_, err := Load("/nonexistent/triqui.yaml")
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestValidateDuplicateModelIDsFails(t *testing.T) {
	cfg := &Config{
		Server: ServerConfig{Port: 8080},
		Agents: []Agent{
			{
				Name:    "a",
				Command: "cmd-a",
				Models:  []Model{{ID: "dup", Model: "m1"}},
			},
			{
				Name:    "b",
				Command: "cmd-b",
				Models:  []Model{{ID: "dup", Model: "m2"}},
			},
		},
	}
	err := cfg.Validate()
	if err == nil {
		t.Fatal("expected error for duplicate model IDs")
	}
}

func TestValidateEmptyAgentsFails(t *testing.T) {
	cfg := &Config{
		Server: ServerConfig{Port: 8080},
		Agents: []Agent{},
	}
	err := cfg.Validate()
	if err == nil {
		t.Fatal("expected error for empty agents")
	}
}

func TestValidateEmptyModelsFails(t *testing.T) {
	cfg := &Config{
		Server: ServerConfig{Port: 8080},
		Agents: []Agent{
			{Name: "a", Command: "cmd", Models: []Model{}},
		},
	}
	err := cfg.Validate()
	if err == nil {
		t.Fatal("expected error for agent with no models")
	}
}

func TestValidateMissingCommandFails(t *testing.T) {
	cfg := &Config{
		Server: ServerConfig{Port: 8080},
		Agents: []Agent{
			{Name: "a", Command: "", Models: []Model{{ID: "x", Model: "y"}}},
		},
	}
	err := cfg.Validate()
	if err == nil {
		t.Fatal("expected error for missing command")
	}
}
