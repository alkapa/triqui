# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project

Triqui is an OpenAI-compatible HTTP proxy that translates requests to ACP (Agent Client Protocol) sessions against agent CLIs (Claude Code, Codex, Gemini, etc.) running as local subprocesses. It exposes `POST /v1/chat/completions`, `POST /v1/responses`, and `GET /v1/models`.

## Status

Core implementation complete. The proxy is functional end-to-end: CLI commands, config loading, HTTP handlers with streaming SSE, and ACP subprocess management all work.

**Implemented:**
- `main.go` — Cobra root command entry point
- `cmd/init.go` — `triqui init` generates `triqui.yaml` from registry
- `cmd/serve.go` — `triqui serve` starts the HTTP proxy with graceful shutdown
- `config/config.go` — Loads and validates `triqui.yaml`
- `registry/registry.go` — Hardcoded known CLIs (Claude, Codex, Gemini) with default models
- `server/serve.go` — HTTP mux with logging and request-dump middleware
- `server/handler.go` — OpenAI-compatible handlers for `/v1/chat/completions`, `/v1/responses`, and `/v1/models` (streaming + non-streaming)
- `server/acp/agent.go` — ACP subprocess wrapper with deny-all permissions and chunk streaming
- `server/acp/router.go` — Model ID to agent routing, content translation to ACP blocks

## Commands

```bash
go build ./...              # Build all packages
go test ./... -v            # Run all tests
go test ./server/ -v        # Run tests for a specific package
go test ./server/ -run TestCompletionsStreaming -v  # Run a single test
go build -o triqui .        # Build the binary
./triqui init --cli claude    # Generate triqui.yaml
./triqui serve -c claude      # Start server with defaults
./triqui serve                     # Start server from triqui.yaml
```

```bash
make check    # fmt + vet + lint + test (runs on pre-commit)
make test     # tests only
make lint     # golangci-lint only
make build    # build binary
make hooks    # install pre-commit hook
```

## Architecture

```
HTTP Client -> server.Handler -> acp.Router -> acp.Agent -> CLI subprocess (via ACP stdio)
```

- **`registry/`** — Hardcoded registry of known ACP CLIs (claude, codex, gemini) with their commands and default models. Used by both `init` and `serve`.
- **`config/`** — Loads and validates `triqui.yaml`. Config can also be built from registry defaults when using CLI flags.
- **`server/`** — HTTP mux (`serve.go`) and request handler (`handler.go`) with OpenAI-compatible types defined inline.
- **`server/acp/`** — `Agent` struct implements `acp.Client` in deny-all mode (no file ops, no terminal, no permissions). `Router` maps model IDs to agents. Each agent owns one subprocess and serializes requests via mutex.
- **`cmd/`** — Cobra commands: `init` generates yaml, `serve` starts the proxy.

## Key Design Decisions

- **CLI-agnostic**: The ACP bridge has no provider-specific code. Any CLI implementing ACP works.
- **Deny-all permissions**: `RequestPermission` always cancels. File/terminal methods return errors. Triqui is a read-only chat proxy.
- **One session per request**: Each HTTP request creates a new ACP session. The full OpenAI `messages` array is translated to a single ACP prompt with `[role] content` formatting.
- **Flags override config**: `triqui serve -p 3000 -c claude` overrides `triqui.yaml`.
- **Streaming via SSE**: `SessionUpdate.AgentMessageChunk` events are forwarded as `text/event-stream` chunks.

## Coding Style

Follow the [Uber Go Style Guide](https://github.com/uber-go/guide/blob/master/style.md) as the baseline.

Local rules:
- Run `gofmt` / `goimports` before committing. The Makefile handles this.
- Imports in 3 groups separated by blank line: stdlib, external, local (`triqui/...`).
- No naked returns.
- No init() functions.
- No global mutable state.
- Wrap external errors with `fmt.Errorf("context: %w", err)`.
- `context.Context` is always the first parameter.
- Prefer returning `error` over panicking. Reserve `panic` for truly unrecoverable programmer bugs.

## Test Style

Use table-driven tests with `testify/assert`. Follow this canonical pattern:

```go
func TestFunctionName_scenario(t *testing.T) {
    type args struct {
        ctx context.Context
        in  *SomeRequest
    }
    tests := []struct {
        name        string
        args        args
        assertValue assert.ValueAssertionFunc
        assertError assert.ErrorAssertionFunc
    }{
        {
            name: "Success",
            args: args{
                ctx: context.Background(),
                in:  &SomeRequest{},
            },
            assertValue: func(t assert.TestingT, i interface{}, i2 ...interface{}) bool {
                return assert.NotNil(t, i)
            },
            assertError: func(t assert.TestingT, err error, i2 ...interface{}) bool {
                return assert.NoError(t, err)
            },
        },
    }
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            got, err := FunctionUnderTest(tt.args.ctx, tt.args.in)
            tt.assertError(t, err)
            tt.assertValue(t, got)
        })
    }
}
```

Rules:
- Tests live in `_test.go` next to the code they test, same package.
- Name tests `TestType_Method_scenario` or `TestFunction_scenario`.
- Use `assert.ValueAssertionFunc` and `assert.ErrorAssertionFunc` as struct fields for per-case assertions.
- TDD: write the failing test first, then implement.
- No mocks for simple dependencies — prefer fakes or real implementations. Mock only external I/O boundaries (subprocesses, network).

## Local CI

Run `make check` before committing. A pre-commit hook enforces this automatically.

### Setup

```bash
# Install golangci-lint (required)
go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest

# Install git pre-commit hook
make hooks
```

### Makefile targets

| Target       | What it does                                   |
|--------------|------------------------------------------------|
| `make fmt`   | `goimports -w .`                               |
| `make vet`   | `go vet ./...`                                 |
| `make lint`  | `golangci-lint run`                            |
| `make test`  | `go test ./... -v -race`                       |
| `make check` | `fmt` + `vet` + `lint` + `test` (in sequence) |
| `make build` | `go build -o triqui .`                         |
| `make hooks` | Installs pre-commit hook to `.git/hooks/`      |

## Spec and Plan

- Design spec: `docs/superpowers/specs/2026-04-09-openai-proxy-design.md`
- Implementation plan: `docs/superpowers/plans/2026-04-09-openai-proxy-plan.md`
- Responses API spec: `docs/superpowers/specs/2026-04-10-handler-responses-api-design.md`
- Responses API plan: `docs/superpowers/plans/2026-04-10-handler-responses-api-plan.md`

## Dependencies

- `github.com/coder/acp-go-sdk` — ACP protocol SDK (stdio JSON-RPC)
- `github.com/spf13/cobra` — CLI framework
- `gopkg.in/yaml.v3` — YAML config parsing
- `github.com/google/uuid` — UUID generation for response/message IDs
- `github.com/stretchr/testify` — Test assertions (dev only)
