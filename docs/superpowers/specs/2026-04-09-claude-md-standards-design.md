# Coding Style, Test Style & Local CI — Design Spec

**Date:** 2026-04-09
**Status:** Draft
**Scope:** Add coding style, test style, and local CI sections to `CLAUDE.md`, plus supporting files.

---

## 1. Coding Style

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

---

## 2. Test Style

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

---

## 3. Local CI

Run `make check` before committing. A pre-commit hook enforces this automatically.

```bash
make check    # fmt + vet + lint + test (runs on pre-commit)
make test     # tests only
make lint     # golangci-lint only
make build    # build binary
```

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

---

## 4. Files to Create

### 4.1 Makefile

Targets as described above. `check` runs `fmt`, `vet`, `lint`, `test` in sequence. `hooks` target writes the pre-commit script and makes it executable.

### 4.2 .golangci.yml

golangci-lint v2 config with industry-recommended linters:

**Tier 1 (high-value, low-noise):**
revive, gosec, errorlint, bodyclose, noctx, unconvert, unparam, gocritic, nilerr, copyloopvar, durationcheck, errname, exhaustive, nolintlint, usestdlibvars, intrange, predeclared.

**Tier 2 (valuable with tuning):**
cyclop (max-complexity: 30), funlen (lines: 100, statements: 50), gocognit (min-complexity: 20), nakedret (max-func-lines: 0), nestif, goconst, dupl, makezero, musttag, reassign, wastedassign, perfsprint, fatcontext.

**Disabled explicitly:**
err113, wsl, nlreturn, lll, paralleltest, varnamelen, forcetypeassert, containedctx, dupword, prealloc, exhaustruct, tagliatelle, thelper.

**Exclusions:**
- Preset: `std-error-handling`, `common-false-positives`.
- Relaxed rules in `_test.go`: disable bodyclose, dupl, errcheck, funlen, goconst, gosec, noctx.

**Formatters:**
- goimports with local prefix `triqui/`.

**Key linter settings:**

```yaml
govet:
  enable-all: true
  disable: [fieldalignment]
  settings:
    shadow:
      strict: true

errcheck:
  check-type-assertions: true

cyclop:
  max-complexity: 30

funlen:
  lines: 100
  statements: 50

gocognit:
  min-complexity: 20

nakedret:
  max-func-lines: 0

nolintlint:
  require-explanation: true
  require-specific: true

exhaustive:
  check: [switch, map]

perfsprint:
  strconcat: false
```

### 4.3 .gitignore

```
triqui
*.exe
*.test
*.out
.idea/
```

### 4.4 scripts/pre-commit

Shell script that runs `make check`. Installed via `make hooks` which copies it to `.git/hooks/pre-commit` and sets executable bit.

---

## 5. Changes to CLAUDE.md

Add the three sections (Coding Style, Test Style, Local CI) after the existing "Key Design Decisions" section and before "Spec and Plan". Update the Commands section to include `make` targets alongside the existing `go` commands.
