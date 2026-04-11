// Package acp implements ACP (Agent Client Protocol) client adapters for agent CLIs.
package acp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"sync"

	acpsdk "github.com/coder/acp-go-sdk"
)

var errNotPermitted = errors.New("operation not permitted: triqui runs in read-only proxy mode")

// ChunkKind distinguishes the type of response chunk from an agent.
type ChunkKind int

const (
	// ChunkText is a text chunk from the agent's response.
	ChunkText ChunkKind = iota
	// ChunkThought is a thought/reasoning chunk from the agent.
	ChunkThought
	// ChunkImage is an image chunk from the agent's response.
	ChunkImage
)

// Chunk is a single piece of agent output captured from SessionUpdate events.
type Chunk struct {
	Kind     ChunkKind
	Text     string // ChunkText and ChunkThought
	ImageB64 string // ChunkImage
	MimeType string // ChunkImage
}

// sessionEntry holds the ACP session ID and model for a cached session.
type sessionEntry struct {
	sessionID acpsdk.SessionId
	model     string
}

// Agent wraps an ACP subprocess and implements acp.Client in deny-all mode.
type Agent struct {
	name     string
	conn     *acpsdk.ClientSideConnection
	cmd      *exec.Cmd
	mu       sync.Mutex
	chunks   chan Chunk
	sessions map[string]*sessionEntry
}

// RequestPermission always cancels — triqui is a read-only proxy.
func (a *Agent) RequestPermission(_ context.Context, req acpsdk.RequestPermissionRequest) (acpsdk.RequestPermissionResponse, error) {
	title := ""
	if req.ToolCall.Title != nil {
		title = *req.ToolCall.Title
	}
	slog.Info("permission denied (read-only mode)", "agent", a.name, "tool", title)
	return acpsdk.RequestPermissionResponse{
		Outcome: acpsdk.RequestPermissionOutcome{
			Cancelled: &acpsdk.RequestPermissionOutcomeCancelled{},
		},
	}, nil
}

// SessionUpdate captures chunks from agent messages and thoughts.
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

	if u.AgentThoughtChunk != nil {
		c := u.AgentThoughtChunk.Content
		if c.Text != nil {
			a.chunks <- Chunk{Kind: ChunkThought, Text: c.Text.Text}
		}
	}

	return nil
}

// WriteTextFile is denied — triqui does not allow file writes.
func (a *Agent) WriteTextFile(_ context.Context, req acpsdk.WriteTextFileRequest) (acpsdk.WriteTextFileResponse, error) {
	slog.Warn("file write denied", "agent", a.name, "path", req.Path)
	return acpsdk.WriteTextFileResponse{}, errNotPermitted
}

// ReadTextFile is denied — triqui does not allow file reads.
func (a *Agent) ReadTextFile(_ context.Context, req acpsdk.ReadTextFileRequest) (acpsdk.ReadTextFileResponse, error) {
	slog.Warn("file read denied", "agent", a.name, "path", req.Path)
	return acpsdk.ReadTextFileResponse{}, errNotPermitted
}

// CreateTerminal is denied — triqui does not allow terminal access.
func (a *Agent) CreateTerminal(_ context.Context, _ acpsdk.CreateTerminalRequest) (acpsdk.CreateTerminalResponse, error) {
	slog.Warn("terminal create denied", "agent", a.name)
	return acpsdk.CreateTerminalResponse{}, errNotPermitted
}

// KillTerminalCommand is denied.
func (a *Agent) KillTerminalCommand(_ context.Context, _ acpsdk.KillTerminalCommandRequest) (acpsdk.KillTerminalCommandResponse, error) {
	slog.Warn("terminal kill denied", "agent", a.name)
	return acpsdk.KillTerminalCommandResponse{}, errNotPermitted
}

// TerminalOutput is denied.
func (a *Agent) TerminalOutput(_ context.Context, _ acpsdk.TerminalOutputRequest) (acpsdk.TerminalOutputResponse, error) {
	slog.Warn("terminal output denied", "agent", a.name)
	return acpsdk.TerminalOutputResponse{}, errNotPermitted
}

// ReleaseTerminal is denied.
func (a *Agent) ReleaseTerminal(_ context.Context, _ acpsdk.ReleaseTerminalRequest) (acpsdk.ReleaseTerminalResponse, error) {
	slog.Warn("terminal release denied", "agent", a.name)
	return acpsdk.ReleaseTerminalResponse{}, errNotPermitted
}

// WaitForTerminalExit is denied.
func (a *Agent) WaitForTerminalExit(_ context.Context, _ acpsdk.WaitForTerminalExitRequest) (acpsdk.WaitForTerminalExitResponse, error) {
	slog.Warn("terminal wait denied", "agent", a.name)
	return acpsdk.WaitForTerminalExitResponse{}, errNotPermitted
}

// NewAgent launches a CLI subprocess and initializes an ACP connection.
func NewAgent(ctx context.Context, name string, command string) (*Agent, error) {
	slog.Info("starting agent subprocess", "agent", name, "command", command)

	parts := strings.Fields(command)
	cmd := exec.CommandContext(ctx, parts[0], parts[1:]...) //nolint:gosec // command comes from trusted config/registry
	cmd.Stderr = os.Stderr

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("agent %s: stdin pipe: %w", name, err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("agent %s: stdout pipe: %w", name, err)
	}

	if startErr := cmd.Start(); startErr != nil {
		slog.Error("agent subprocess failed to start", "agent", name, "error", startErr)
		return nil, fmt.Errorf("agent %s: start: %w", name, startErr)
	}
	slog.Info("agent subprocess started", "agent", name, "pid", cmd.Process.Pid)

	agent := &Agent{
		name:     name,
		cmd:      cmd,
		sessions: make(map[string]*sessionEntry),
	}

	conn := acpsdk.NewClientSideConnection(agent, stdin, stdout)
	conn.SetLogger(slog.Default())
	agent.conn = conn

	_, initErr := conn.Initialize(ctx, acpsdk.InitializeRequest{
		ProtocolVersion:    acpsdk.ProtocolVersionNumber,
		ClientCapabilities: acpsdk.ClientCapabilities{},
	})
	if initErr != nil {
		slog.Error("agent ACP initialization failed", "agent", name, "error", initErr)
		_ = cmd.Process.Kill()
		return nil, fmt.Errorf("agent %s: initialize: %w", name, initErr)
	}

	slog.Info("agent ACP initialized", "agent", name)
	return agent, nil
}

// newSessionMeta returns the _meta payload that launches Claude Code in headless mode.
func newSessionMeta() map[string]any {
	return map[string]any{
		"disableBuiltInTools": true,
		"claudeCode": map[string]any{
			"options": map[string]any{
				"tools": []any{},
			},
		},
	}
}

// getOrCreateSession returns a cached ACP session for the given key and model,
// creating one if it doesn't exist or if the model changed.
func (a *Agent) getOrCreateSession(ctx context.Context, model, sessionKey string) (acpsdk.SessionId, error) {
	if entry, ok := a.sessions[sessionKey]; ok && entry.model == model {
		slog.Info("reusing session", "agent", a.name, "session_key", sessionKey, "session_id", entry.sessionID)
		return entry.sessionID, nil
	}

	sess, err := a.conn.NewSession(ctx, acpsdk.NewSessionRequest{
		Cwd:        homeDir(),
		McpServers: []acpsdk.McpServer{},
		Meta:       newSessionMeta(),
	})
	if err != nil {
		return "", fmt.Errorf("new session: %w", err)
	}
	slog.Info("session created", "agent", a.name, "session_key", sessionKey, "session_id", sess.SessionId)

	if _, setErr := a.conn.SetSessionModel(ctx, acpsdk.SetSessionModelRequest{
		SessionId: sess.SessionId,
		ModelId:   acpsdk.ModelId(model),
	}); setErr != nil {
		return "", fmt.Errorf("set model: %w", setErr)
	}
	slog.Debug("model set", "agent", a.name, "model", model, "session_id", sess.SessionId)

	a.sessions[sessionKey] = &sessionEntry{sessionID: sess.SessionId, model: model}
	return sess.SessionId, nil
}

// SendPrompt resolves or creates an ACP session and sends a prompt.
// When sessionKey is non-empty, the session is cached and reused across requests.
// It returns a channel of Chunk values that will be closed when the response is complete.
func (a *Agent) SendPrompt(ctx context.Context, model, sessionKey string, blocks []acpsdk.ContentBlock) (<-chan Chunk, error) {
	slog.Info("send prompt", "agent", a.name, "model", model, "session_key", sessionKey, "blocks", len(blocks))
	a.mu.Lock()

	ch := make(chan Chunk, 100)
	a.chunks = ch

	// Use a per-request key when no explicit session key is provided.
	key := sessionKey
	reusable := key != ""
	if !reusable {
		key = fmt.Sprintf("_ephemeral_%p_%d", a, len(a.sessions))
	}

	sessID, err := a.getOrCreateSession(ctx, model, key)
	if err != nil {
		a.chunks = nil
		a.mu.Unlock()
		slog.Error("session setup failed", "agent", a.name, "error", err)
		return nil, err
	}

	go func() {
		defer func() {
			close(ch)
			a.chunks = nil
			if !reusable {
				delete(a.sessions, key)
			}
			a.mu.Unlock()
			slog.Info("prompt complete", "agent", a.name, "session_id", sessID)
		}()
		_, promptErr := a.conn.Prompt(ctx, acpsdk.PromptRequest{
			SessionId: sessID,
			Prompt:    blocks,
		})
		if promptErr != nil {
			slog.Error("prompt error", "agent", a.name, "session_id", sessID, "error", promptErr)
		}
	}()

	return ch, nil
}

// Stop kills the agent subprocess.
func (a *Agent) Stop() {
	if a.cmd != nil && a.cmd.Process != nil {
		slog.Info("stopping agent", "agent", a.name, "pid", a.cmd.Process.Pid)
		_ = a.cmd.Process.Kill()
		_ = a.cmd.Wait()
		slog.Info("agent stopped", "agent", a.name)
	}
}

func homeDir() string {
	if h, err := os.UserHomeDir(); err == nil {
		return h
	}
	return "/"
}
