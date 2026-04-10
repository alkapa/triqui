# Coding Style, Test Style & Local CI — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add coding style, test style, and local CI sections to `CLAUDE.md`, and create the supporting tooling files (`Makefile`, `.golangci.yml`, `.gitignore`, pre-commit hook).

**Architecture:** Four independent files plus CLAUDE.md edits. No code dependencies between tasks — only the final CLAUDE.md edit references the other files. Tasks ordered so tooling is in place before the CLAUDE.md update documents it.

**Tech Stack:** golangci-lint v2, GNU Make, goimports, git hooks, testify/assert.

---

### Task 1: Create `.gitignore`

**Files:**
- Create: `.gitignore`

- [ ] **Step 1: Create the file**

```gitignore
# Binary
triqui

# Test artifacts
*.test
*.out
cover.out

# IDE
.idea/
```

- [ ] **Step 2: Verify git recognizes it**

Run: `git status`
Expected: `.gitignore` shows as untracked. `.idea/` files no longer appear as untracked (previously `?? .idea/vcs.xml` was showing).

- [ ] **Step 3: Commit**

```bash
git add .gitignore
git commit -m "add .gitignore for binary, test artifacts, and IDE files"
```

---

### Task 2: Create `.golangci.yml`

**Files:**
- Create: `.golangci.yml`

- [ ] **Step 1: Create the config file**

```yaml
version: "2"

linters:
  default: standard
  enable:
    # Tier 1 — high-value, low-noise
    - revive
    - gosec
    - errorlint
    - bodyclose
    - noctx
    - unconvert
    - unparam
    - gocritic
    - nilerr
    - copyloopvar
    - durationcheck
    - errname
    - exhaustive
    - nolintlint
    - usestdlibvars
    - intrange
    - predeclared
    # Tier 2 — valuable with tuning
    - cyclop
    - funlen
    - gocognit
    - nakedret
    - nestif
    - goconst
    - dupl
    - makezero
    - musttag
    - reassign
    - wastedassign
    - perfsprint
    - fatcontext

  disable:
    - err113
    - wsl
    - nlreturn
    - lll
    - paralleltest
    - varnamelen
    - forcetypeassert
    - containedctx
    - dupword
    - prealloc
    - exhaustruct
    - tagliatelle
    - thelper

  settings:
    govet:
      enable-all: true
      disable:
        - fieldalignment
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
      check:
        - switch
        - map

    perfsprint:
      strconcat: false

  exclusions:
    warn-unused: true
    presets:
      - std-error-handling
      - common-false-positives
    rules:
      - path: '_test\.go'
        linters:
          - bodyclose
          - dupl
          - errcheck
          - funlen
          - goconst
          - gosec
          - noctx

formatters:
  enable:
    - goimports
  settings:
    goimports:
      local-prefixes:
        - triqui
```

- [ ] **Step 2: Verify the config is valid**

Run: `golangci-lint config verify`
Expected: No errors. If golangci-lint is not installed, run `go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest` first.

- [ ] **Step 3: Run the linter against the existing code**

Run: `golangci-lint run ./...`
Expected: Either clean output or known issues in the skeleton files. Fix any issues that appear in existing code before committing.

- [ ] **Step 4: Commit**

```bash
git add .golangci.yml
git commit -m "add golangci-lint v2 config with industry-recommended linters"
```

---

### Task 3: Create `Makefile`

**Files:**
- Create: `Makefile`

- [ ] **Step 1: Create the Makefile**

```makefile
.PHONY: fmt vet lint test check build hooks

fmt:
	goimports -w .

vet:
	go vet ./...

lint:
	golangci-lint run

test:
	go test ./... -v -race

check: fmt vet lint test

build:
	go build -o triqui .

hooks:
	@mkdir -p .git/hooks
	@cp scripts/pre-commit .git/hooks/pre-commit
	@chmod +x .git/hooks/pre-commit
	@echo "pre-commit hook installed"
```

Note: The indentation in Makefile MUST be tabs, not spaces. Verify after creating.

- [ ] **Step 2: Verify targets work**

Run each target:
```bash
make vet
make lint
make test
make build
```
Expected: All pass. `make build` produces a `triqui` binary in the project root. `make test` runs with `-race` flag.

- [ ] **Step 3: Verify `make check` runs the full pipeline**

Run: `make check`
Expected: Runs fmt, vet, lint, test in sequence. All pass.

- [ ] **Step 4: Commit**

```bash
git add Makefile
git commit -m "add Makefile with fmt, vet, lint, test, check, build, hooks targets"
```

---

### Task 4: Create pre-commit hook

**Files:**
- Create: `scripts/pre-commit`

- [ ] **Step 1: Create the scripts directory and hook**

```bash
#!/usr/bin/env bash
set -euo pipefail

echo "Running pre-commit checks..."
make check

echo "All checks passed."
```

- [ ] **Step 2: Make the script executable**

Run: `chmod +x scripts/pre-commit`

- [ ] **Step 3: Install the hook and verify**

Run: `make hooks`
Expected: Output `pre-commit hook installed`. File `.git/hooks/pre-commit` exists and is executable.

- [ ] **Step 4: Verify the hook runs on commit**

Run:
```bash
git add scripts/pre-commit
git commit -m "add pre-commit hook script that runs make check"
```
Expected: The pre-commit hook fires, runs `make check`, all checks pass, commit succeeds.

---

### Task 5: Update `CLAUDE.md`

**Files:**
- Modify: `CLAUDE.md`

- [ ] **Step 1: Add `make` commands to the Commands section**

Find the existing Commands section (after `## Commands`) and add make targets after the existing go commands. The section should read:

````markdown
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
````

- [ ] **Step 2: Add Coding Style section**

Insert after `## Key Design Decisions` section and before `## Spec and Plan`:

````markdown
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
````

- [ ] **Step 3: Add Test Style section**

Insert after the Coding Style section:

````markdown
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
````

- [ ] **Step 4: Add Local CI section**

Insert after the Test Style section:

````markdown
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
````

- [ ] **Step 5: Verify the full CLAUDE.md reads correctly**

Read the file top to bottom. Sections should appear in this order:
1. Project
2. Status
3. Commands (with both go and make blocks)
4. Architecture
5. Key Design Decisions
6. Coding Style
7. Test Style
8. Local CI
9. Spec and Plan
10. Dependencies

- [ ] **Step 6: Commit**

```bash
git add CLAUDE.md
git commit -m "add coding style, test style, and local CI sections to CLAUDE.md"
```
