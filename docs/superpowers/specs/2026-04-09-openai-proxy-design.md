# Triqui — Proxy OpenAI-compatible sobre Claude Code vía ACP

## Resumen

Triqui es un servidor HTTP que expone una API compatible con OpenAI (`/v1/chat/completions`, `/v1/models`) y traduce los requests a sesiones ACP contra CLIs de agentes (Claude Code, Codex, Gemini, etc.) ejecutándose como subprocesses locales. No permite side effects: no aprueba permisos, no permite operaciones de archivo ni terminal. La configuración define qué agentes están disponibles y qué modelos expone cada uno.

## Arquitectura

```
Cliente (curl, SDK, Open WebUI)
        │
        ▼  HTTP
┌──────────────────────┐
│   Triqui HTTP Server │
│  POST /v1/chat/completions
│  GET  /v1/models     │
└──────────────────────┘
        │  model → agent routing
        ▼  ACP (stdio JSON-RPC)
┌──────────────┐  ┌──────────────┐
│ Claude Code  │  │ Codex / etc  │
│ (subprocess) │  │ (subprocess) │
└──────────────┘  └──────────────┘
```

## CLI (`cmd/`)

Triqui se ofrece como un CLI usando Cobra con dos comandos.

### Registro de CLIs conocidos (`registry/registry.go`)

Triqui mantiene un registro interno de CLIs ACP conocidos con sus defaults:

```go
type KnownCLI struct {
    Name    string
    Command string
    Models  []Model
}

var Registry = []KnownCLI{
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
        Name:    "codex",
        Command: "codex-acp",  // Requiere compilar el binario manualmente, ver nota abajo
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
```

Este registro se usa tanto por `init` como por `serve` (para los defaults cuando no hay yaml).

**Nota sobre Codex:** Codex CLI de OpenAI no tiene soporte ACP nativo. El bridge ACP es un proyecto comunitario en Rust (`github.com/cola-io/codex-acp`) que requiere compilación manual con `make release`. El binario resultante `codex-acp` se comunica vía stdio con el protocolo ACP. El usuario debe tener el binario compilado en su PATH para que `triqui serve -c codex` funcione.

### `triqui init`

Genera `triqui.yaml` en el directorio actual.

```
$ triqui init --cli claude,codex
Writing triqui.yaml with: claude, codex
Done! Edit triqui.yaml to customize model IDs.
```

**Flags:**
- `--cli` (requerido): lista de CLIs a configurar, separados por coma. Deben existir en el registro. Si un nombre no existe, falla con error listando los disponibles.

**Comportamiento:**
1. Valida que los nombres existan en el registro.
2. Genera `triqui.yaml` con los defaults del registro para los CLIs seleccionados.
3. Si `triqui.yaml` ya existe, falla con error (no sobreescribe). El usuario debe borrar el archivo manualmente.

### `triqui serve`

Levanta el servidor HTTP.

```
$ triqui serve
$ triqui serve -p 3000
$ triqui serve -c claude
$ triqui serve -c claude,codex -p 9090
$ triqui serve -a
```

**Flags:**
- `-p, --port` (int): puerto del servicio. Default: 8080.
- `-c, --cli` (string): CLIs específicos a levantar, separados por coma. Usa defaults del registro.
- `-a, --all`: levanta todos los CLIs del registro con defaults.

**Resolución de configuración (orden de precedencia):**

1. Si hay flags (`-c` o `-a`), usa los defaults del registro para esos CLIs. Si también hay `triqui.yaml`, los flags sobreescriben.
2. Si no hay flags pero existe `triqui.yaml`, usa el yaml.
3. Si no hay flags ni yaml, falla con error indicando que debe usar `init` o pasar `-c`/`-a`.

El flag `-p` siempre sobreescribe el puerto del yaml si se pasa.

## Componentes

### 1. Config (`config/config.go`)

Lee `triqui.yaml` desde el directorio de trabajo. También puede construirse desde el registro + flags.

**Estructura del archivo:**

```yaml
server:
  port: 8080

agents:
  - name: "claude"
    command: "npx -y @zed-industries/claude-agent-acp"
    models:
      - id: "claude/haiku"
        model: "haiku"
      - id: "claude/sonnet"
        model: "sonnet"
      - id: "claude/sonnet-1m"
        model: "sonnet[1m]"
      - id: "claude/opus"
        model: "opus"
      - id: "claude/opus-1m"
        model: "opus[1m]"
```

- `agents[].name`: identifica al agente internamente.
- `agents[].command`: comando para lanzar el subprocess ACP.
- `agents[].models[].id`: el nombre que el cliente OpenAI usa en `"model"` y que aparece en `GET /v1/models`.
- `agents[].models[].model`: el modelo real que se pasa al CLI vía ACP.

**Structs Go:**

```go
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
```

- Si `triqui.yaml` no existe, el programa falla con un error claro.
- No hay valores por defecto implícitos.
- Los `id` de modelos deben ser únicos globalmente (entre todos los agents). El programa falla al arrancar si hay duplicados.

### 2. ACP Bridge (`server/acp/`)

Cada agent configurado tiene su propia instancia de conexión ACP y subprocess.

**`server/acp/agent.go` — Struct por agente:**

```go
type Agent struct {
    name   string
    conn   *acp.ClientSideConnection
    cmd    *exec.Cmd
    mu     sync.Mutex
    chunks chan string
}
```

**Métodos de `acp.Client` (implementados por `Agent`):**

| Método | Comportamiento |
|---|---|
| `RequestPermission` | Siempre cancela (deniega) |
| `SessionUpdate` | Captura `AgentMessageChunk.Content.Text` y lo envía al channel `chunks` |
| `WriteTextFile` | Retorna error: operación no permitida |
| `ReadTextFile` | Retorna error: operación no permitida |
| `CreateTerminal` | Retorna error: operación no permitida |
| `TerminalOutput` | Retorna error: operación no permitida |
| `ReleaseTerminal` | Retorna error: operación no permitida |
| `WaitForTerminalExit` | Retorna error: operación no permitida |
| `KillTerminalCommand` | Retorna error: operación no permitida |

**Método principal — `SendPrompt`:**

```go
func (a *Agent) SendPrompt(ctx context.Context, messages []Message) (<-chan string, error)
```

1. Crea una nueva sesión ACP: `conn.NewSession(ctx, NewSessionRequest{Cwd: cwd})`
2. Construye el prompt a partir de los `messages` (ver sección Traducción)
3. Inicializa el channel `chunks`
4. Lanza `conn.Prompt(ctx, PromptRequest{...})` en una goroutine
5. Los chunks llegan vía `SessionUpdate` → se escriben al channel
6. Al completar `Prompt`, cierra el channel
7. Retorna el channel al caller

**Concurrencia:** Cada agent tiene su propio subprocess y mutex. Requests al mismo agent se serializan. Requests a agents distintos corren en paralelo.

**`server/acp/router.go` — Router de modelos:**

```go
type Router struct {
    agents map[string]*Agent   // name → agent
    models map[string]Route    // model id → route
}

type Route struct {
    Agent *Agent
    Model string // modelo real del CLI
}
```

- Se construye al inicio a partir del config.
- Dado un `model` id del request, resuelve a qué `Agent` enviarlo y con qué modelo real.
- Si el model id no existe, retorna error.

### 3. HTTP Handlers

Implementan la interfaz `Handler` definida en `server/serve.go`.

#### `GET /v1/models`

Retorna todos los modelos de todos los agents configurados.

**Response:**

```json
{
  "object": "list",
  "data": [
    {
      "id": "claude/haiku",
      "object": "model",
      "created": 1677610602,
      "owned_by": "claude"
    },
    {
      "id": "claude/opus",
      "object": "model",
      "created": 1677610602,
      "owned_by": "claude"
    }
  ]
}
```

El campo `owned_by` se llena con el `name` del agent al que pertenece el modelo.

#### `POST /v1/chat/completions`

**Request body:**

```go
type ChatCompletionRequest struct {
    Model       string    `json:"model"`
    Messages    []Message `json:"messages"`
    Stream      bool      `json:"stream"`
    Temperature *float64  `json:"temperature,omitempty"`
    MaxTokens   *int      `json:"max_tokens,omitempty"`
}

type Message struct {
    Role    string `json:"role"` // "system", "user", "assistant"
    Content string `json:"content"`
}
```

- `Temperature` y `MaxTokens` se parsean pero se ignoran (ACP no los soporta directamente).
- `Model` se valida contra la lista de `id` del config. Si no existe, retorna 400. El campo `model` del config correspondiente se pasa a la sesión ACP para seleccionar el modelo real del CLI.

**Response no-streaming (`stream: false`):**

```go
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
```

- Acumula todos los chunks del channel hasta que se cierra.
- Concatena el texto y devuelve un solo `Choice` con `finish_reason: "stop"`.
- `Usage` es siempre `null`. ACP no provee conteo de tokens.

**Response streaming (`stream: true`):**

Headers:
```
Content-Type: text/event-stream
Cache-Control: no-cache
Connection: keep-alive
```

Cada chunk del channel se envía como SSE:

```go
type ChatCompletionChunk struct {
    ID      string        `json:"id"`
    Object  string        `json:"object"`
    Created int64         `json:"created"`
    Model   string        `json:"model"`
    Choices []ChunkChoice `json:"choices"`
}

type ChunkChoice struct {
    Index        int          `json:"index"`
    Delta        Delta        `json:"delta"`
    FinishReason *string      `json:"finish_reason"`
}

type Delta struct {
    Role    string `json:"role,omitempty"`
    Content string `json:"content,omitempty"`
}
```

Formato SSE:
```
data: {"id":"chatcmpl-xxx","object":"chat.completion.chunk",...}\n\n
```

- Primer chunk: `delta.role = "assistant"`, `delta.content = ""`.
- Chunks intermedios: `delta.content = "texto parcial"`.
- Último chunk: `finish_reason = "stop"`, `delta = {}`.
- Cierre: `data: [DONE]\n\n`.

**Generación de IDs:** `fmt.Sprintf("chatcmpl-%s", uuid)` usando `crypto/rand` para generar un ID único por request.

### 4. Lifecycle (comando `serve`)

```
serve()
  ├── Resuelve config (flags > yaml > error)
  ├── Por cada agent en config:
  │   ├── Lanza subprocess con agent.command
  │   ├── Crea conexión ACP: acp.NewClientSideConnection(...)
  │   └── Inicializa ACP: conn.Initialize(ctx, InitializeRequest{...})
  ├── Crea router: acp.NewRouter(agents, config)
  ├── Crea handler: server handler que usa el router
  ├── Crea HTTP server: server.NewServer(handler)
  ├── Escucha en :port
  └── Graceful shutdown:
      ├── Captura SIGINT/SIGTERM
      ├── Cierra HTTP server con timeout
      └── Mata todos los subprocesses
```

## Traducción OpenAI Messages → ACP Prompt

Los `messages` del request OpenAI se traducen a un prompt ACP de la siguiente forma:

1. Se concatenan todos los mensajes en un string con formato:
   ```
   [system] Eres un asistente útil.

   [user] Hola, ¿cómo estás?

   [assistant] ¡Hola! Estoy bien, gracias.

   [user] ¿Qué es Go?
   ```

2. Este string completo se envía como un solo `acp.TextBlock` en el `PromptRequest`.

El formato con prefijos de rol permite que Claude Code entienda el contexto conversacional completo.

## Estructura de archivos resultante

```
triqui/
├── main.go                     (cobra root + subcommands)
├── triqui.yaml                 (generado por init, opcional)
├── cmd/
│   ├── init.go                 (comando init)
│   └── serve.go                (comando serve)
├── config/
│   └── config.go               (structs, Load, validación)
├── registry/
│   └── registry.go             (CLIs conocidos con defaults)
├── server/
│   ├── serve.go                (HTTP mux, sin cambios)
│   ├── types.go                (tipos OpenAI request/response)
│   └── acp/
│       ├── agent.go            (struct Agent, implementa acp.Client, SendPrompt)
│       └── router.go           (Router: model id → agent + model)
└── docs/
    └── superpowers/
        └── specs/
            └── 2026-04-09-openai-proxy-design.md
```

`server/acp/claude.go` se elimina. Su lógica se migra a `agent.go` de forma agnóstica.

## Decisiones explícitas

- **Una sesión ACP por request.** Si la latencia de crear sesiones es alta, se migrará a sesiones reutilizables con cleanup post-respuesta.
- **Un request a la vez por agent.** Cada agent tiene su propio subprocess y mutex. Requests a agents distintos corren en paralelo.
- **Sin side effects.** Todos los métodos de `acp.Client` que implican operaciones (archivos, terminales, permisos) retornan error o cancelan.
- **`Temperature` y `MaxTokens` se ignoran.** Se aceptan en el request para compatibilidad pero no se pasan a ACP.
- **Implementación agnóstica de CLI.** El código no tiene lógica específica de ningún provider. Cualquier CLI que implemente el protocolo ACP funciona. Los ejemplos del spec usan Claude Code por claridad.
- **No hay autenticación.** Triqui es para uso local.
- **Flags sobreescriben config.** Cuando se pasan flags a `serve`, estos tienen precedencia sobre `triqui.yaml`.
- **Registro de CLIs conocidos.** Los defaults de cada CLI viven en código (`registry/`). `init` y `serve` los usan para generar config o arrancar sin yaml.

## Dependencias

- `github.com/coder/acp-go-sdk v0.6.3` (ya presente)
- `github.com/spf13/cobra` (nueva, para CLI)
- `gopkg.in/yaml.v3` (nueva, para leer triqui.yaml)
- `crypto/rand` (stdlib, para generar IDs)

## Errores HTTP

| Código | Cuándo |
|---|---|
| 400 | JSON inválido, modelo no existe en config, messages vacío |
| 405 | Método HTTP incorrecto (manejado por ServeMux) |
| 500 | Error de conexión ACP, subprocess caído |
