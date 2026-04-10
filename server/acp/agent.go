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

// Agent wraps an ACP subprocess and implements acp.Client in deny-all mode.
type Agent struct {
	name   string
	conn   *acpsdk.ClientSideConnection
	cmd    *exec.Cmd
	mu     sync.Mutex
	chunks chan string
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

// SessionUpdate captures text chunks from agent messages.
func (a *Agent) SessionUpdate(_ context.Context, params acpsdk.SessionNotification) error {
	u := params.Update
	if u.AgentMessageChunk != nil && u.AgentMessageChunk.Content.Text != nil {
		a.chunks <- u.AgentMessageChunk.Content.Text.Text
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

// Message represents a chat message for prompt translation.
type Message struct {
	Role    string
	Content string
}

func buildPromptText(messages []Message) string {
	parts := make([]string, len(messages))
	for i, m := range messages {
		parts[i] = fmt.Sprintf("[%s] %s", m.Role, m.Content)
	}
	return strings.Join(parts, "\n\n")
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
		name: name,
		cmd:  cmd,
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

// SendPrompt creates a new ACP session, sets the model, and sends a prompt.
// It returns a channel of text chunks that will be closed when the response is complete.
func (a *Agent) SendPrompt(ctx context.Context, model string, messages []Message) (<-chan string, error) {
	slog.Info("send prompt", "agent", a.name, "model", model, "messages", len(messages))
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

	promptText := buildPromptText(messages)

	go func() {
		defer func() {
			close(ch)
			a.chunks = nil
			a.mu.Unlock()
			slog.Info("prompt complete", "agent", a.name, "session_id", sess.SessionId)
		}()
		_, promptErr := a.conn.Prompt(ctx, acpsdk.PromptRequest{
			SessionId: sess.SessionId,
			Prompt:    []acpsdk.ContentBlock{acpsdk.TextBlock(promptText)},
		})
		if promptErr != nil {
			slog.Error("prompt error", "agent", a.name, "session_id", sess.SessionId, "error", promptErr)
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

func mustCwd() string {
	wd, err := os.Getwd()
	if err != nil {
		return "/"
	}
	return wd
}
