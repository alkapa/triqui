# Triqui OpenAI Proxy Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a CLI tool that proxies OpenAI-compatible HTTP requests to ACP-based agent CLIs (Claude Code, Codex, Gemini, etc.) running as local subprocesses.

**Architecture:** Cobra CLI with `init` and `serve` commands. `serve` launches agent subprocesses, communicates via ACP over stdio, and exposes `/v1/chat/completions` (streaming + non-streaming) and `/v1/models`. A registry of known CLIs provides defaults; `triqui.yaml` allows customization.

**Tech Stack:** Go 1.26, Cobra, ACP SDK (`github.com/coder/acp-go-sdk`), `gopkg.in/yaml.v3`

---

### Task 1: Registry of known CLIs

**Files:**
- Create: `registry/registry.go`
- Test: `registry/registry_test.go`

- [ ] **Step 1: Write the failing test**

```go
// registry/registry_test.go
package registry

import "testing"

func TestFindReturnsKnownCLI(t *testing.T) {
	cli, ok := Find("claude")
	if !ok {
		t.Fatal("expected to find claude")
	}
	if cli.Name != "claude" {
		t.Fatalf("expected name claude, got %s", cli.Name)
	}
	if len(cli.Models) != 5 {
		t.Fatalf("expected 5 models, got %d", len(cli.Models))
	}
}

func TestFindReturnsNotFoundForUnknown(t *testing.T) {
	_, ok := Find("unknown-cli")
	if ok {
		t.Fatal("expected not found for unknown CLI")
	}
}

func TestAllReturnsAllCLIs(t *testing.T) {
	all := All()
	if len(all) < 3 {
		t.Fatalf("expected at least 3 CLIs, got %d", len(all))
	}
}

func TestNamesReturnsAllNames(t *testing.T) {
	names := Names()
	if len(names) < 3 {
		t.Fatalf("expected at least 3 names, got %d", len(names))
	}
	found := false
	for _, n := range names {
		if n == "claude" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected claude in names")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd /var/home/alkapa/develop/triqui && go test ./registry/ -v`
Expected: FAIL — package does not exist

- [ ] **Step 3: Write minimal implementation**

```go
// registry/registry.go
package registry

type Model struct {
	ID    string
	Model string
}

type KnownCLI struct {
	Name    string
	Command string
	Models  []Model
}

var known = []KnownCLI{
	{
		Name:    "claude",
		Command: "npx -y @zed-industries/claude-agent-acp",
		Models: []Model{
			{ID: "claude/haiku", Model: "haiku"},
			{ID: "claude/sonnet", Model: "sonnet"},
			{ID: "claude/sonnet-1m", Model: "sonnet[1m]"},
			{ID: "claude/opus", Model: "opus"},
			{ID: "claude/opus-1m", Model: "opus[1m]"},
		},
	},
	{
		// Codex CLI no tiene ACP nativo. Requiere compilar el bridge
		// comunitario desde github.com/cola-io/codex-acp (Rust, make release).
		// El binario "codex-acp" debe estar en PATH.
		Name:    "codex",
		Command: "codex-acp",
		Models: []Model{
			{ID: "openai/gpt-5.4", Model: "gpt-5.4"},
			{ID: "openai/gpt-5.4-mini", Model: "gpt-5.4-mini"},
			{ID: "openai/gpt-5.3-codex", Model: "gpt-5.3-codex"},
		},
	},
	{
		Name:    "gemini",
		Command: "gemini --acp",
		Models: []Model{
			{ID: "google/gemini-3-pro", Model: "gemini-3-pro-preview"},
			{ID: "google/gemini-3-flash", Model: "gemini-3-flash-preview"},
			{ID: "google/gemini-2.5-pro", Model: "gemini-2.5-pro"},
			{ID: "google/gemini-2.5-flash", Model: "gemini-2.5-flash"},
		},
	},
}

func Find(name string) (KnownCLI, bool) {
	for _, cli := range known {
		if cli.Name == name {
			return cli, true
		}
	}
	return KnownCLI{}, false
}

func All() []KnownCLI {
	return known
}

func Names() []string {
	names := make([]string, len(known))
	for i, cli := range known {
		names[i] = cli.Name
	}
	return names
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd /var/home/alkapa/develop/triqui && go test ./registry/ -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add registry/
git commit -m "feat: add registry of known ACP CLIs with defaults"
```

---

### Task 2: Config structs, Load from YAML, and validation

**Files:**
- Create: `config/config.go`
- Test: `config/config_test.go`

**Dependencies:** Task 1 (uses `registry.Model` type — but config defines its own types to avoid coupling; registry converts to config types at the boundary)

- [ ] **Step 1: Write the failing tests**

```go
// config/config_test.go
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
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /var/home/alkapa/develop/triqui && go test ./config/ -v`
Expected: FAIL — package does not exist

- [ ] **Step 3: Add yaml.v3 dependency**

Run: `cd /var/home/alkapa/develop/triqui && go get gopkg.in/yaml.v3`

- [ ] **Step 4: Write minimal implementation**

```go
// config/config.go
package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server ServerConfig `yaml:"server"`
	Agents []Agent      `yaml:"agents"`
}

type ServerConfig struct {
	Port int `yaml:"port"`
}

type Agent struct {
	Name    string  `yaml:"name"`
	Command string  `yaml:"command"`
	Models  []Model `yaml:"models"`
}

type Model struct {
	ID    string `yaml:"id"`
	Model string `yaml:"model"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config: %w", err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (c *Config) Validate() error {
	if len(c.Agents) == 0 {
		return fmt.Errorf("at least one agent must be configured")
	}
	seen := make(map[string]string) // model id → agent name
	for _, agent := range c.Agents {
		if agent.Name == "" {
			return fmt.Errorf("agent name is required")
		}
		if agent.Command == "" {
			return fmt.Errorf("agent %q: command is required", agent.Name)
		}
		if len(agent.Models) == 0 {
			return fmt.Errorf("agent %q: at least one model is required", agent.Name)
		}
		for _, model := range agent.Models {
			if model.ID == "" {
				return fmt.Errorf("agent %q: model id is required", agent.Name)
			}
			if model.Model == "" {
				return fmt.Errorf("agent %q: model %q: model name is required", agent.Name, model.ID)
			}
			if owner, exists := seen[model.ID]; exists {
				return fmt.Errorf("duplicate model id %q (in agents %q and %q)", model.ID, owner, agent.Name)
			}
			seen[model.ID] = agent.Name
		}
	}
	return nil
}
```

- [ ] **Step 5: Run tests to verify they pass**

Run: `cd /var/home/alkapa/develop/triqui && go test ./config/ -v`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add config/
git commit -m "feat: add config loading and validation from triqui.yaml"
```

---

### Task 3: OpenAI-compatible types

**Files:**
- Create: `server/types.go`
- Test: `server/types_test.go`

- [ ] **Step 1: Write the failing test**

```go
// server/types_test.go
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
	json.Unmarshal(data, &m)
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
	json.Unmarshal(data, &m)
	if m["object"] != "list" {
		t.Fatalf("expected object list, got %v", m["object"])
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd /var/home/alkapa/develop/triqui && go test ./server/ -v`
Expected: FAIL — types not defined

- [ ] **Step 3: Write minimal implementation**

```go
// server/types.go
package server

type ChatCompletionRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Stream      bool      `json:"stream"`
	Temperature *float64  `json:"temperature,omitempty"`
	MaxTokens   *int      `json:"max_tokens,omitempty"`
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatCompletionResponse struct {
	ID      string   `json:"id"`
	Object  string   `json:"object"`
	Created int64    `json:"created"`
	Model   string   `json:"model"`
	Choices []Choice `json:"choices"`
	Usage   *Usage   `json:"usage"`
}

type Choice struct {
	Index        int     `json:"index"`
	Message      Message `json:"message"`
	FinishReason string  `json:"finish_reason"`
}

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type ChatCompletionChunk struct {
	ID      string        `json:"id"`
	Object  string        `json:"object"`
	Created int64         `json:"created"`
	Model   string        `json:"model"`
	Choices []ChunkChoice `json:"choices"`
}

type ChunkChoice struct {
	Index        int     `json:"index"`
	Delta        Delta   `json:"delta"`
	FinishReason *string `json:"finish_reason"`
}

type Delta struct {
	Role    string `json:"role,omitempty"`
	Content string `json:"content,omitempty"`
}

type ModelsResponse struct {
	Object string        `json:"object"`
	Data   []ModelObject `json:"data"`
}

type ModelObject struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
}

type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    string `json:"code"`
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /var/home/alkapa/develop/triqui && go test ./server/ -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add server/types.go server/types_test.go
git commit -m "feat: add OpenAI-compatible request/response types"
```

---

### Task 4: ACP Agent — struct and `acp.Client` implementation

**Files:**
- Create: `server/acp/agent.go`
- Test: `server/acp/agent_test.go`
- Remove: `server/acp/claude.go`

- [ ] **Step 1: Delete `server/acp/claude.go`**

Run: `rm /var/home/alkapa/develop/triqui/server/acp/claude.go`

- [ ] **Step 2: Write the failing test**

```go
// server/acp/agent_test.go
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
```

- [ ] **Step 3: Run tests to verify they fail**

Run: `cd /var/home/alkapa/develop/triqui && go test ./server/acp/ -v`
Expected: FAIL — Agent type not defined

- [ ] **Step 4: Write minimal implementation**

```go
// server/acp/agent.go
package acp

import (
	"context"
	"fmt"
	"os/exec"
	"sync"

	acpsdk "github.com/coder/acp-go-sdk"
)

var errNotPermitted = fmt.Errorf("operation not permitted: triqui runs in read-only proxy mode")

type Agent struct {
	name   string
	conn   *acpsdk.ClientSideConnection
	cmd    *exec.Cmd
	mu     sync.Mutex
	chunks chan string
}

func (a *Agent) RequestPermission(_ context.Context, _ acpsdk.RequestPermissionRequest) (acpsdk.RequestPermissionResponse, error) {
	return acpsdk.RequestPermissionResponse{
		Outcome: acpsdk.RequestPermissionOutcome{
			Cancelled: &acpsdk.RequestPermissionOutcomeCancelled{},
		},
	}, nil
}

func (a *Agent) SessionUpdate(_ context.Context, params acpsdk.SessionNotification) error {
	u := params.Update
	if u.AgentMessageChunk != nil && u.AgentMessageChunk.Content.Text != nil {
		a.chunks <- u.AgentMessageChunk.Content.Text.Text
	}
	return nil
}

func (a *Agent) WriteTextFile(_ context.Context, _ acpsdk.WriteTextFileRequest) (acpsdk.WriteTextFileResponse, error) {
	return acpsdk.WriteTextFileResponse{}, errNotPermitted
}

func (a *Agent) ReadTextFile(_ context.Context, _ acpsdk.ReadTextFileRequest) (acpsdk.ReadTextFileResponse, error) {
	return acpsdk.ReadTextFileResponse{}, errNotPermitted
}

func (a *Agent) CreateTerminal(_ context.Context, _ acpsdk.CreateTerminalRequest) (acpsdk.CreateTerminalResponse, error) {
	return acpsdk.CreateTerminalResponse{}, errNotPermitted
}

func (a *Agent) KillTerminalCommand(_ context.Context, _ acpsdk.KillTerminalCommandRequest) (acpsdk.KillTerminalCommandResponse, error) {
	return acpsdk.KillTerminalCommandResponse{}, errNotPermitted
}

func (a *Agent) TerminalOutput(_ context.Context, _ acpsdk.TerminalOutputRequest) (acpsdk.TerminalOutputResponse, error) {
	return acpsdk.TerminalOutputResponse{}, errNotPermitted
}

func (a *Agent) ReleaseTerminal(_ context.Context, _ acpsdk.ReleaseTerminalRequest) (acpsdk.ReleaseTerminalResponse, error) {
	return acpsdk.ReleaseTerminalResponse{}, errNotPermitted
}

func (a *Agent) WaitForTerminalExit(_ context.Context, _ acpsdk.WaitForTerminalExitRequest) (acpsdk.WaitForTerminalExitResponse, error) {
	return acpsdk.WaitForTerminalExitResponse{}, errNotPermitted
}
```

- [ ] **Step 5: Run tests to verify they pass**

Run: `cd /var/home/alkapa/develop/triqui && go test ./server/acp/ -v`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git rm server/acp/claude.go
git add server/acp/agent.go server/acp/agent_test.go
git commit -m "feat: add ACP Agent with deny-all permissions and chunk capture"
```

---

### Task 5: ACP Agent — subprocess lifecycle and SendPrompt

**Files:**
- Modify: `server/acp/agent.go`
- Test: `server/acp/agent_test.go` (add integration-style test)

This task adds `NewAgent` (launches subprocess, initializes ACP connection) and `SendPrompt` (creates session, sets model, sends prompt, returns chunk channel). These cannot be unit tested without a real ACP subprocess, so we test the message translation logic separately and verify compilation.

- [ ] **Step 1: Write the failing test for message translation**

```go
// Add to server/acp/agent_test.go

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
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /var/home/alkapa/develop/triqui && go test ./server/acp/ -v`
Expected: FAIL — `buildPromptText` and `Message` not defined

- [ ] **Step 3: Write implementation**

Add the `Message` type and `buildPromptText` to `server/acp/agent.go`, plus `NewAgent`, `SendPrompt`, and `Stop`:

```go
// Add to server/acp/agent.go

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
	// ... existing imports
)

type Message struct {
	Role    string
	Content string
}

func buildPromptText(messages []Message) string {
	var parts []string
	for _, m := range messages {
		parts = append(parts, fmt.Sprintf("[%s] %s", m.Role, m.Content))
	}
	return strings.Join(parts, "\n\n")
}

func NewAgent(ctx context.Context, name string, command string) (*Agent, error) {
	parts := strings.Fields(command)
	cmd := exec.CommandContext(ctx, parts[0], parts[1:]...)
	cmd.Stderr = os.Stderr

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("agent %s: stdin pipe: %w", name, err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("agent %s: stdout pipe: %w", name, err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("agent %s: start: %w", name, err)
	}

	agent := &Agent{
		name: name,
		cmd:  cmd,
	}

	conn := acpsdk.NewClientSideConnection(agent, stdin, stdout)
	conn.SetLogger(slog.Default())
	agent.conn = conn

	_, err = conn.Initialize(ctx, acpsdk.InitializeRequest{
		ProtocolVersion:    acpsdk.ProtocolVersionNumber,
		ClientCapabilities: acpsdk.ClientCapabilities{},
	})
	if err != nil {
		_ = cmd.Process.Kill()
		return nil, fmt.Errorf("agent %s: initialize: %w", name, err)
	}

	return agent, nil
}

func (a *Agent) SendPrompt(ctx context.Context, model string, messages []Message) (<-chan string, error) {
	a.mu.Lock()

	ch := make(chan string, 100)
	a.chunks = ch

	sess, err := a.conn.NewSession(ctx, acpsdk.NewSessionRequest{
		Cwd:        mustCwd(),
		McpServers: []acpsdk.McpServer{},
	})
	if err != nil {
		a.chunks = nil
		a.mu.Unlock()
		return nil, fmt.Errorf("new session: %w", err)
	}

	if _, err := a.conn.SetSessionModel(ctx, acpsdk.SetSessionModelRequest{
		SessionId: sess.SessionId,
		ModelId:   acpsdk.ModelId(model),
	}); err != nil {
		a.chunks = nil
		a.mu.Unlock()
		return nil, fmt.Errorf("set model: %w", err)
	}

	promptText := buildPromptText(messages)

	go func() {
		defer func() {
			close(ch)
			a.chunks = nil
			a.mu.Unlock()
		}()
		_, _ = a.conn.Prompt(ctx, acpsdk.PromptRequest{
			SessionId: sess.SessionId,
			Prompt:    []acpsdk.ContentBlock{acpsdk.TextBlock(promptText)},
		})
	}()

	return ch, nil
}

func (a *Agent) Stop() {
	if a.cmd != nil && a.cmd.Process != nil {
		_ = a.cmd.Process.Kill()
		_ = a.cmd.Wait()
	}
}

func mustCwd() string {
	wd, err := os.Getwd()
	if err != nil {
		return "/"
	}
	return wd
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /var/home/alkapa/develop/triqui && go test ./server/acp/ -v`
Expected: PASS (unit tests for buildPromptText and deny-all methods)

- [ ] **Step 5: Commit**

```bash
git add server/acp/agent.go server/acp/agent_test.go
git commit -m "feat: add Agent subprocess lifecycle and SendPrompt with message translation"
```

---

### Task 6: Router — model ID to agent routing

**Files:**
- Create: `server/acp/router.go`
- Test: `server/acp/router_test.go`

- [ ] **Step 1: Write the failing test**

```go
// server/acp/router_test.go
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
	if route.Agent != agent {
		t.Fatal("wrong agent")
	}
	if route.Model != "opus" {
		t.Fatalf("expected model opus, got %s", route.Model)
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
```

Note: Task 8 will refactor `Router` to use `server.ModelInfo` and `server.PromptRoute` types. The tests in this task verify the routing logic works; the type changes in Task 8 are mechanical.
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /var/home/alkapa/develop/triqui && go test ./server/acp/ -v`
Expected: FAIL — `NewRouter`, `Route` not defined

- [ ] **Step 3: Write minimal implementation**

```go
// server/acp/router.go
package acp

import (
	"fmt"

	"triqui/config"
)

type Route struct {
	Agent *Agent
	Model string
}

type ModelInfo struct {
	ID      string
	OwnedBy string
}

type Router struct {
	models    map[string]Route
	allModels []ModelInfo
}

func NewRouter(agents map[string]*Agent, cfg *config.Config) *Router {
	models := make(map[string]Route)
	var allModels []ModelInfo

	for _, agentCfg := range cfg.Agents {
		agent := agents[agentCfg.Name]
		for _, m := range agentCfg.Models {
			models[m.ID] = Route{
				Agent: agent,
				Model: m.Model,
			}
			allModels = append(allModels, ModelInfo{
				ID:      m.ID,
				OwnedBy: agentCfg.Name,
			})
		}
	}

	return &Router{
		models:    models,
		allModels: allModels,
	}
}

func (r *Router) Resolve(modelID string) (Route, error) {
	route, ok := r.models[modelID]
	if !ok {
		return Route{}, fmt.Errorf("model %q not found", modelID)
	}
	return route, nil
}

func (r *Router) AllModels() []ModelInfo {
	return r.allModels
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /var/home/alkapa/develop/triqui && go test ./server/acp/ -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add server/acp/router.go server/acp/router_test.go
git commit -m "feat: add Router for model ID to agent routing"
```

---

### Task 7: HTTP Handlers — Models and Completions

**Files:**
- Modify: `server/serve.go`
- Create: `server/handler.go`
- Test: `server/handler_test.go`

- [ ] **Step 1: Write the failing tests**

```go
// server/handler_test.go
package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// mockRouter implements the interface that handler needs
type mockRouter struct {
	models    []modelInfo
	resolveOK bool
	chunks    []string
}

type modelInfo struct {
	ID      string
	OwnedBy string
}

func (m *mockRouter) AllModels() []modelInfo {
	return m.models
}

func (m *mockRouter) SendPrompt(model string, messages []Message) (<-chan string, error) {
	ch := make(chan string, len(m.chunks))
	for _, c := range m.chunks {
		ch <- c
	}
	close(ch)
	return ch, nil
}

func TestModelsHandler(t *testing.T) {
	h := &Handler{
		models: []ModelObject{
			{ID: "claude/opus", Object: "model", Created: 1234567890, OwnedBy: "claude"},
		},
	}

	req := httptest.NewRequest("GET", "/v1/models", nil)
	w := httptest.NewRecorder()
	h.Models(w, req)

	resp := w.Result()
	if resp.StatusCode != 200 {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var body ModelsResponse
	json.NewDecoder(resp.Body).Decode(&body)
	if body.Object != "list" {
		t.Fatalf("expected object list, got %s", body.Object)
	}
	if len(body.Data) != 1 {
		t.Fatalf("expected 1 model, got %d", len(body.Data))
	}
	if body.Data[0].ID != "claude/opus" {
		t.Fatalf("expected claude/opus, got %s", body.Data[0].ID)
	}
}

func TestCompletionsNonStreamingBadJSON(t *testing.T) {
	h := &Handler{}
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader("not json"))
	w := httptest.NewRecorder()
	h.Completions(w, req)

	if w.Result().StatusCode != 400 {
		t.Fatalf("expected 400, got %d", w.Result().StatusCode)
	}
}

func TestCompletionsNonStreamingEmptyMessages(t *testing.T) {
	h := &Handler{}
	body := `{"model":"claude/opus","messages":[],"stream":false}`
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.Completions(w, req)

	if w.Result().StatusCode != 400 {
		t.Fatalf("expected 400, got %d", w.Result().StatusCode)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /var/home/alkapa/develop/triqui && go test ./server/ -v -run TestModels`
Expected: FAIL — `Handler` struct not defined

- [ ] **Step 3: Write the Handler implementation**

```go
// server/handler.go
package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type Prompter interface {
	Resolve(modelID string) (PromptRoute, error)
	AllModels() []ModelInfo
}

type PromptRoute struct {
	SendPrompt func(ctx context.Context, model string, messages []Message) (<-chan string, error)
	Model      string
}

type ModelInfo struct {
	ID      string
	OwnedBy string
}

type Handler struct {
	models   []ModelObject
	prompter Prompter
}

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

func (h *Handler) Models(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(ModelsResponse{
		Object: "list",
		Data:   h.models,
	})
}

func (h *Handler) Completions(w http.ResponseWriter, r *http.Request) {
	var req ChatCompletionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "invalid JSON: "+err.Error())
		return
	}
	if len(req.Messages) == 0 {
		writeError(w, 400, "messages must not be empty")
		return
	}

	route, err := h.prompter.Resolve(req.Model)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}

	msgs := make([]Message, len(req.Messages))
	copy(msgs, req.Messages)

	chunks, err := route.SendPrompt(r.Context(), route.Model, msgs)
	if err != nil {
		writeError(w, 500, "prompt failed: "+err.Error())
		return
	}

	id := generateID()

	if req.Stream {
		h.writeStream(w, id, req.Model, chunks)
	} else {
		h.writeNonStream(w, id, req.Model, chunks)
	}
}

func (h *Handler) writeNonStream(w http.ResponseWriter, id string, model string, chunks <-chan string) {
	var content string
	for chunk := range chunks {
		content += chunk
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(ChatCompletionResponse{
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
		writeError(w, 500, "streaming not supported")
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
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(ErrorResponse{
		Error: ErrorDetail{
			Message: msg,
			Type:    "invalid_request_error",
			Code:    http.StatusText(status),
		},
	})
}

func generateID() string {
	b := make([]byte, 12)
	rand.Read(b)
	return fmt.Sprintf("chatcmpl-%x", b)
}
```

- [ ] **Step 4: Update tests to use the real Handler with a mock Prompter**

Replace the test file content:

```go
// server/handler_test.go
package server

import (
	"context"
	"encoding/json"
	"fmt"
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

	req := httptest.NewRequest("GET", "/v1/models", nil)
	w := httptest.NewRecorder()
	h.Models(w, req)

	resp := w.Result()
	if resp.StatusCode != 200 {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var body ModelsResponse
	json.NewDecoder(resp.Body).Decode(&body)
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
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.Completions(w, req)

	if w.Result().StatusCode != 200 {
		t.Fatalf("expected 200, got %d", w.Result().StatusCode)
	}

	var resp ChatCompletionResponse
	json.NewDecoder(w.Result().Body).Decode(&resp)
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
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.Completions(w, req)

	if w.Result().StatusCode != 200 {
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
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader("not json"))
	w := httptest.NewRecorder()
	h.Completions(w, req)
	if w.Result().StatusCode != 400 {
		t.Fatalf("expected 400, got %d", w.Result().StatusCode)
	}
}

func TestCompletionsEmptyMessages(t *testing.T) {
	h := NewHandler(&mockPrompter{})
	body := `{"model":"x","messages":[],"stream":false}`
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.Completions(w, req)
	if w.Result().StatusCode != 400 {
		t.Fatalf("expected 400, got %d", w.Result().StatusCode)
	}
}

func TestCompletionsUnknownModel(t *testing.T) {
	h := NewHandler(&mockPrompter{models: []ModelInfo{{ID: "claude/opus", OwnedBy: "x"}}})
	body := `{"model":"nonexistent","messages":[{"role":"user","content":"hi"}],"stream":false}`
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.Completions(w, req)
	if w.Result().StatusCode != 400 {
		t.Fatalf("expected 400, got %d", w.Result().StatusCode)
	}
}
```

- [ ] **Step 5: Update `server/serve.go` to accept `Handler` interface**

The existing `server/serve.go` already defines the `Handler` interface with `Completions` and `Models` methods — no changes needed. The new `Handler` struct in `handler.go` satisfies this interface.

- [ ] **Step 6: Run tests to verify they pass**

Run: `cd /var/home/alkapa/develop/triqui && go test ./server/ -v`
Expected: PASS

- [ ] **Step 7: Commit**

```bash
git add server/handler.go server/handler_test.go
git commit -m "feat: add HTTP handlers for /v1/models and /v1/chat/completions with streaming"
```

---

### Task 8: Cobra CLI — root, init, and serve commands

**Files:**
- Modify: `main.go`
- Create: `cmd/init.go`
- Create: `cmd/serve.go`

**Dependencies:** Tasks 1-7

- [ ] **Step 1: Add Cobra dependency**

Run: `cd /var/home/alkapa/develop/triqui && go get github.com/spf13/cobra`

- [ ] **Step 2: Write `cmd/init.go`**

```go
// cmd/init.go
package cmd

import (
	"fmt"
	"os"
	"strings"

	"triqui/config"
	"triqui/registry"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

func NewInitCmd() *cobra.Command {
	var cliFlag string

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Generate triqui.yaml configuration file",
		RunE: func(cmd *cobra.Command, args []string) error {
			if cliFlag == "" {
				return fmt.Errorf("--cli is required. Available: %s", strings.Join(registry.Names(), ", "))
			}

			if _, err := os.Stat("triqui.yaml"); err == nil {
				return fmt.Errorf("triqui.yaml already exists. Remove it first to reinitialize")
			}

			names := strings.Split(cliFlag, ",")
			var agents []config.Agent
			for _, name := range names {
				name = strings.TrimSpace(name)
				cli, ok := registry.Find(name)
				if !ok {
					return fmt.Errorf("unknown CLI %q. Available: %s", name, strings.Join(registry.Names(), ", "))
				}
				var models []config.Model
				for _, m := range cli.Models {
					models = append(models, config.Model{ID: m.ID, Model: m.Model})
				}
				agents = append(agents, config.Agent{
					Name:    cli.Name,
					Command: cli.Command,
					Models:  models,
				})
			}

			cfg := config.Config{
				Server: config.ServerConfig{Port: 8080},
				Agents: agents,
			}

			data, err := yaml.Marshal(cfg)
			if err != nil {
				return fmt.Errorf("marshaling config: %w", err)
			}
			if err := os.WriteFile("triqui.yaml", data, 0o644); err != nil {
				return fmt.Errorf("writing triqui.yaml: %w", err)
			}

			fmt.Printf("Writing triqui.yaml with: %s\n", strings.Join(names, ", "))
			fmt.Println("Done! Edit triqui.yaml to customize model IDs.")
			return nil
		},
	}

	cmd.Flags().StringVar(&cliFlag, "cli", "", "CLIs to configure (comma-separated)")
	return cmd
}
```

- [ ] **Step 3: Write `cmd/serve.go`**

```go
// cmd/serve.go
package cmd

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"triqui/config"
	"triqui/registry"
	acpbridge "triqui/server/acp"
	"triqui/server"

	"github.com/spf13/cobra"
)

func NewServeCmd() *cobra.Command {
	var (
		portFlag int
		cliFlag  string
		allFlag  bool
	)

	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Start the OpenAI-compatible proxy server",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := resolveConfig(portFlag, cliFlag, allFlag)
			if err != nil {
				return err
			}

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			agents := make(map[string]*acpbridge.Agent)
			for _, agentCfg := range cfg.Agents {
				fmt.Printf("Starting agent: %s\n", agentCfg.Name)
				agent, err := acpbridge.NewAgent(ctx, agentCfg.Name, agentCfg.Command)
				if err != nil {
					// Stop already started agents
					for _, a := range agents {
						a.Stop()
					}
					return fmt.Errorf("failed to start agent %s: %w", agentCfg.Name, err)
				}
				agents[agentCfg.Name] = agent
			}

			router := acpbridge.NewRouter(agents, cfg)
			handler := server.NewHandler(router)
			srv := &http.Server{
				Addr:    fmt.Sprintf(":%d", cfg.Server.Port),
				Handler: server.NewServer(handler),
			}

			sigCh := make(chan os.Signal, 1)
			signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

			go func() {
				fmt.Printf("Triqui listening on :%d\n", cfg.Server.Port)
				if err := srv.ListenAndServe(); err != http.ErrServerClosed {
					log.Fatalf("server error: %v", err)
				}
			}()

			<-sigCh
			fmt.Println("\nShutting down...")

			shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer shutdownCancel()
			srv.Shutdown(shutdownCtx)

			for _, a := range agents {
				a.Stop()
			}

			fmt.Println("Stopped.")
			return nil
		},
	}

	cmd.Flags().IntVarP(&portFlag, "port", "p", 0, "Server port (default 8080)")
	cmd.Flags().StringVarP(&cliFlag, "cli", "c", "", "CLIs to start (comma-separated)")
	cmd.Flags().BoolVarP(&allFlag, "all", "a", false, "Start all known CLIs")
	return cmd
}

func resolveConfig(port int, cliFlag string, allFlag bool) (*config.Config, error) {
	hasCLIFlags := cliFlag != "" || allFlag

	if hasCLIFlags {
		cfg := buildConfigFromFlags(cliFlag, allFlag)
		if port > 0 {
			cfg.Server.Port = port
		} else if cfg.Server.Port == 0 {
			cfg.Server.Port = 8080
		}
		return cfg, cfg.Validate()
	}

	// Try loading yaml
	if _, err := os.Stat("triqui.yaml"); err == nil {
		cfg, err := config.Load("triqui.yaml")
		if err != nil {
			return nil, err
		}
		if port > 0 {
			cfg.Server.Port = port
		}
		return cfg, nil
	}

	return nil, fmt.Errorf("no configuration found. Use 'triqui init --cli <names>' or 'triqui serve -c <names>' or 'triqui serve -a'")
}

func buildConfigFromFlags(cliFlag string, allFlag bool) *config.Config {
	var agents []config.Agent

	var clis []registry.KnownCLI
	if allFlag {
		clis = registry.All()
	} else {
		for _, name := range strings.Split(cliFlag, ",") {
			name = strings.TrimSpace(name)
			if cli, ok := registry.Find(name); ok {
				clis = append(clis, cli)
			}
		}
	}

	for _, cli := range clis {
		var models []config.Model
		for _, m := range cli.Models {
			models = append(models, config.Model{ID: m.ID, Model: m.Model})
		}
		agents = append(agents, config.Agent{
			Name:    cli.Name,
			Command: cli.Command,
			Models:  models,
		})
	}

	return &config.Config{
		Server: config.ServerConfig{Port: 8080},
		Agents: agents,
	}
}
```

- [ ] **Step 4: Update `main.go`**

```go
// main.go
package main

import (
	"fmt"
	"os"

	"triqui/cmd"

	"github.com/spf13/cobra"
)

func main() {
	root := &cobra.Command{
		Use:   "triqui",
		Short: "OpenAI-compatible proxy for ACP agent CLIs",
	}

	root.AddCommand(cmd.NewInitCmd())
	root.AddCommand(cmd.NewServeCmd())

	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
```

- [ ] **Step 5: Make Router implement the Prompter interface**

The `Router` in `server/acp/router.go` needs to satisfy the `Prompter` interface from `server/handler.go`. Update `router.go`:

```go
// Add to server/acp/router.go — update Resolve to return server.PromptRoute

import (
	"context"
	"fmt"

	"triqui/config"
	"triqui/server"
)

type route struct {
	agent *Agent
	model string
}

type Router struct {
	models    map[string]route
	allModels []server.ModelInfo
}

func NewRouter(agents map[string]*Agent, cfg *config.Config) *Router {
	models := make(map[string]route)
	var allModels []server.ModelInfo

	for _, agentCfg := range cfg.Agents {
		agent := agents[agentCfg.Name]
		for _, m := range agentCfg.Models {
			models[m.ID] = route{
				agent: agent,
				model: m.Model,
			}
			allModels = append(allModels, server.ModelInfo{
				ID:      m.ID,
				OwnedBy: agentCfg.Name,
			})
		}
	}

	return &Router{
		models:    models,
		allModels: allModels,
	}
}

func (r *Router) Resolve(modelID string) (server.PromptRoute, error) {
	rt, ok := r.models[modelID]
	if !ok {
		return server.PromptRoute{}, fmt.Errorf("model %q not found", modelID)
	}
	return server.PromptRoute{
		Model: rt.model,
		SendPrompt: func(ctx context.Context, model string, messages []server.Message) (<-chan string, error) {
			acpMsgs := make([]Message, len(messages))
			for i, m := range messages {
				acpMsgs[i] = Message{Role: m.Role, Content: m.Content}
			}
			return rt.agent.SendPrompt(ctx, model, acpMsgs)
		},
	}, nil
}

func (r *Router) AllModels() []server.ModelInfo {
	return r.allModels
}
```

- [ ] **Step 6: Run go mod tidy and verify compilation**

Run: `cd /var/home/alkapa/develop/triqui && go mod tidy && go build ./...`
Expected: Success, no errors

- [ ] **Step 7: Run all tests**

Run: `cd /var/home/alkapa/develop/triqui && go test ./... -v`
Expected: All tests PASS

- [ ] **Step 8: Commit**

```bash
git add main.go cmd/ server/acp/router.go server/handler.go go.mod go.sum
git commit -m "feat: add Cobra CLI with init and serve commands, wire up full proxy"
```

---

### Task 9: Integration verification

**Files:** None new — verify everything works together.

- [ ] **Step 1: Run full test suite**

Run: `cd /var/home/alkapa/develop/triqui && go test ./... -v -count=1`
Expected: All tests PASS

- [ ] **Step 2: Verify build produces binary**

Run: `cd /var/home/alkapa/develop/triqui && go build -o triqui . && ./triqui --help`
Expected: Shows help with `init` and `serve` subcommands

- [ ] **Step 3: Verify init command**

Run: `cd /tmp && /var/home/alkapa/develop/triqui/triqui init --cli claude && cat triqui.yaml && rm triqui.yaml`
Expected: Generates valid `triqui.yaml` with claude agent and 5 models

- [ ] **Step 4: Verify serve help**

Run: `/var/home/alkapa/develop/triqui/triqui serve --help`
Expected: Shows `-p`, `-c`, `-a` flags

- [ ] **Step 5: Commit binary ignore and cleanup**

```bash
echo "triqui" >> .gitignore
git add .gitignore
git commit -m "chore: add binary to .gitignore"
```
