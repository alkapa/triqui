// Package registry provides a hardcoded catalog of known ACP-compatible CLIs.
package registry

// Model maps a public model ID to the underlying CLI model name.
type Model struct {
	ID    string
	Model string
}

// KnownCLI describes a CLI that implements the ACP protocol.
type KnownCLI struct {
	Name    string
	Command string
	Models  []Model
}

var known = []KnownCLI{
	{
		Name:    "claude",
		Command: "npx -y @agentclientprotocol/claude-agent-acp",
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

// Find returns the KnownCLI with the given name, if it exists.
func Find(name string) (KnownCLI, bool) {
	for _, cli := range known {
		if cli.Name == name {
			return cli, true
		}
	}
	return KnownCLI{}, false
}

// All returns every known CLI.
func All() []KnownCLI {
	return known
}

// Names returns the names of all known CLIs.
func Names() []string {
	names := make([]string, len(known))
	for i, cli := range known {
		names[i] = cli.Name
	}
	return names
}
