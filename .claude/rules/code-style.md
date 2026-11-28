# Code style

Formatting and linting are owned by tools: `gofmt` / `goimports` and `golangci-lint` (config in `.golangci.yml`). Run `make lint` before considering work done. This file covers what tools cannot enforce.

## Explicit types

- **No `any` / `interface{}` / `map[string]any` as a way to pass data around.** Use a named struct or a sealed interface.
- Allowed only for generic type parameters and at the edge where a library demands it (for example decoding unknown YAML frontmatter keys) — and the loose value is turned into a typed VO before it leaves that function.

## Declare and assign at once

```go
// ❌
var skillDirectory string
skillDirectory = filepath.Join(hub.Root, name)

// ✅
skillDirectory := filepath.Join(hub.Root, name)
```

Exception: a zero value that a decoder fills (`var record SkillRecord; json.Unmarshal(data, &record)`).

## Behaviour on objects

- Business calculations are **methods on a domain model**, not free functions.
- No package-level functions that operate on a model's fields — see [architecture.md](architecture.md#behaviour-lives-next-to-its-data).
- Unexported helpers only when shared by two or more callers; otherwise inline.
- Truly stateless technical transforms (a parser, a formatter) may be plain functions — see below.

### No helper packages

**No `helpers`, `utils`, `common`, `misc` packages, and no `XxxHelper` / `XxxUtils` / `XxxManager` types.** The urge to write one almost always means a behaviour has not been moved next to its data.

A helper is allowed only when **all** of these hold:

1. Stateless, and it does not touch domain data (if it does, it is a domain method).
2. No existing type owns the behaviour.
3. Purely technical: parsing, encoding, string normalisation, terminal width calculation.

Then it goes in `internal/utilities/`, with a specific name (`PathExpander`, not `Common`), and no business rules.

## Errors

- Errors crossing a boundary (git, the registry file, filesystem moves) are **wrapped into errors this module defines**, so the CLI can map them to messages and exit codes:

```go
var ErrSkillNotFound = errors.New("skill not found")
// ...
return fmt.Errorf("adopt %q: %w", name, ErrSkillNotFound)
```

- Wrap with `%w` and context (`"clone %s: %w"`); never discard an error, never `panic` for expected failures.
- User-facing messages are produced in `cli.go` / `tui/`, not in use cases.

## Context and output

- Every use-case method that does I/O takes `ctx context.Context` first.
- Use cases never print. They return DTOs; `cli.go` decides between table, `--json` and TUI output.
- Write to `io.Writer`s injected by the command (`cmd.OutOrStdout()`), never directly to `os.Stdout`, so output is testable.
