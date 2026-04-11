# Triqui

OpenAI-compatible HTTP proxy that bridges to [ACP](https://github.com/coder/acp-go-sdk) (Agent Client Protocol) CLIs running as local subprocesses.

Point any OpenAI-compatible client (Zed, Continue, curl) at Triqui and talk to Claude Code, Codex, Gemini, or any CLI that implements ACP — no provider SDK needed.

## How it works

```
Client ─── POST /v1/chat/completions ───▶ Triqui ───▶ ACP stdio ───▶ Claude Code
       ─── POST /v1/responses ──────────▶       ───▶            ───▶ Codex
       ─── GET  /v1/models ─────────────▶       ───▶            ───▶ Gemini
```

Each HTTP request spawns an ACP session against the target CLI subprocess. Messages are translated, streamed back as SSE, and the subprocess runs in **deny-all** mode (no file writes, no terminal, no permission grants).

## Supported CLIs

| CLI | Command | Models |
|-----|---------|--------|
| Claude | `npx -y @agentclientprotocol/claude-agent-acp` | `claude/haiku`, `claude/sonnet`, `claude/opus`, ... |
| Codex | `codex-acp` | `openai/gpt-5.4`, `openai/gpt-5.4-mini`, ... |
| Gemini | `gemini --acp` | `google/gemini-3-pro`, `google/gemini-3-flash`, ... |

## Quick start

```bash
# Build
go build -o triqui .

# Generate config for Claude
./triqui init --cli claude

# Start the proxy
./triqui serve
```

The server starts on `:8080` by default. Override with flags:

```bash
./triqui serve -p 3000 -c claude    # skip config file, use registry defaults
```

## Configuration

`triqui init` generates a `triqui.yaml`:

```yaml
server:
  port: 8080

agents:
  - name: claude
    command: "npx -y @agentclientprotocol/claude-agent-acp"
    models:
      - id: claude/sonnet
        model: sonnet
      - id: claude/opus
        model: opus
```

CLI flags (`-p`, `-c`) override the config file.

## API endpoints

### `POST /v1/chat/completions`

Standard OpenAI chat completions. Supports `stream: true` for SSE.

```bash
curl http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "claude/sonnet",
    "messages": [{"role": "user", "content": "Hello"}],
    "stream": true
  }'
```

### `POST /v1/responses`

OpenAI Responses API format with SSE streaming.

### `GET /v1/models`

Lists all configured models.

## Development

```bash
# Prerequisites
go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
make hooks    # install pre-commit hook

# Workflow
make check    # fmt + vet + lint + test (runs on pre-commit)
make test     # tests only
make build    # build binary
```

## License

TODO
