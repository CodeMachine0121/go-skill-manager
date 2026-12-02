# Architecture — Go CLI, package by feature

All code for one business capability — its models, behaviour, the interfaces it consumes, its CLI entry point and its tests — lives in **one package under `internal/`**. High cohesion, no cross-folder jumping, no import cycles.

## Directory layout

```text
skill-manager/
├── cmd/
│   └── skillmgr/
│       ├── main.go          # process entry point: read env, handle signals and exit codes
│       └── app.go           # composition root: load config, wire concrete types, build root command
├── internal/
│   ├── skill/               # shared domain: SKILL.md parsing, frontmatter, compatibility checks, plugin/marketplace trees
│   ├── provider/            # shared domain: Claude Code / Codex / Antigravity paths, link rules, automatic-action forms
│   ├── hub/                 # feature: ~/.skills, registry, lock, journal, change plan, link / unlink / remove / sync
│   ├── adoption/            # feature: bring an existing provider skill or local folder into the hub
│   ├── gitimport/           # feature: analyse a git repository / marketplace and import or update its skills
│   ├── inventory/           # feature: `ls` — skills × providers matrix
│   ├── plugins/             # feature: library skills grouped by plugin; remove / give / take away a whole plugin
│   ├── relay/               # feature: runtime hook relay translating plugin automatic actions for Codex / Antigravity
│   ├── terminal/            # delivery: TTY prompter, assistant chooser, home-abbreviating writer, table writer
│   ├── tui/                 # delivery: Bubble Tea matrix, import wizard, update and plugin cards (owns no business rules)
│   ├── cli/                 # delivery: root cobra command and `add` router across adoption / gitimport
│   ├── infrastructure/      # implementations of interfaces declared by features
│   │   ├── git/             #   GitRepositoryProxy (shells out to git)
│   │   ├── registrystore/   #   RegistryRepository (JSON file under ~/.skills/.skillmgr/)
│   │   └── shell/           #   CommandProxy (runs plugin automatic-action commands for relay)
│   └── utilities/           # last-resort technical helpers only (see code-style.md); empty by default
├── test/                    # end-to-end tests: build the binary, run it against a temp $HOME
├── testdata/                # fixture skills, plugins and repositories
├── docs/                    # human-facing documents (overview page, ADRs)
├── DESIGN.md                # product design — the source of truth for behaviour
├── Makefile
├── .golangci.yml
└── go.mod
```

- **No `pkg/`.** This is an application, not a library. Everything is under `internal/`.
- A new feature gets a new folder under `internal/`. Do not grow a package called `common`, `shared`, `core`, `base` or `misc`.

## Files inside a feature package

| File | Role | Rule |
| :--- | :--- | :--- |
| `entity.go` | Entity | Persisted shape (e.g. a registry record). **Fields and serialization tags only.** May carry `ToDomain()` / `ToDto()` shape conversions. |
| `domain.go` | Domain model | `XxxDomain` suffix. **All calculations, validation and state transitions live here.** Built with `NewXxxDomain(...)`, which normalises its input. No interface for it. |
| `dto.go` | Input / output shapes | Data only. `XxxRequest` for what a command receives, `XxxDto` for what a use case returns. |
| `repository.go` / `proxy.go` | Consumed interfaces | Declared by **the consumer** (this package). Unexported. See [naming.md](naming.md). |
| `*_mock_test.go` | Mocks | `testify/mock` mocks of the interfaces above; test-only so they never ship in the binary. |
| `usecase.go` | Business logic | **struct + methods**, built with `NewXxxUseCase(...)`, dependencies injected. |
| `cli.go` | CLI entry point | `NewXxxCommand(useCase) *cobra.Command`. Parses flags into a `Request`, calls the use case, renders the DTO. No business rules. |
| `*_test.go` | Tests | Same package. See [testing.md](testing.md). |

A file only exists when it has something to hold. A feature with nothing persisted has no `entity.go`.

Call chain inside a use case:

```text
cli.go → Request → UseCase
UseCase → repository/proxy interface → entity → entity.ToDomain() → domain behaviour
        → domain.ToEntity() to persist / domain.ToDto() to return → cli.go renders it
```

Entities and domain models never reach `cli.go` or `tui/`; they are converted to DTOs first.

## Dependency direction

```text
cmd/skillmgr ──► cli, tui ──► features (hub, adoption, gitimport, inventory, plugins, relay) ──► skill, provider
                                      ▲                                                            ▲
infrastructure (git, registrystore, shell) ──┘   (implements interfaces declared by features)      │
cli, hub, gitimport, inventory ──► terminal ───────────────────────────────────────────────────────┘
```

- Dependencies point **towards the business core**. `skill` and `provider` import nothing from this module.
- Features may import `skill` and `provider`, and may call another feature's **use case** when it is genuinely the same operation (for example, `gitimport` reuses `hub` to link a freshly imported skill). They never import each other's entities.
- `infrastructure/` imports features to implement their interfaces; features never import `infrastructure/`.
- **`cmd/skillmgr/` is the only composition root.** `main.go` reads process environment/signals, and `app.go` is the only place that knows concrete types, reads configuration, and wires `Repository / Proxy → UseCase → Command`. Nothing else constructs its own dependencies.
- The word "port" is not used. Abstractions are called interfaces.

## What gets an interface

"Accept interfaces, return structs."

| Thing | Interface? | Injected as |
| :--- | :--- | :--- |
| Talks to something outside the process: git, network, the registry file | **Yes**, declared in the consuming package | Real implementation from `cmd/skillmgr/app.go`; `testify/mock` in tests |
| The filesystem under the user's home (skills, provider directories, symlinks) | **No** — it *is* the business domain of this tool | Real `os` calls against a configurable root; tests point the root at `t.TempDir()` |
| Internal business logic (planners, frontmatter normalisation, detectors) | **No** | Real instances |

Injected internal components must be **stateless** so the TUI can call them concurrently.

All home-relative paths (`~/.skills`, `~/.claude/skills`, …) are resolved from a single `HomeDirectory` value read in `cmd/skillmgr/main.go` and wired through `app.go`. Never call `os.UserHomeDir()` anywhere else.

## Behaviour lives next to its data

### No package-level functions acting on a model

Go has no `static`, but a package-level function that takes a model and works on its fields is the same smell. Make it a method on that model.

```go
// ❌ conversion on the target, as a free function
func SkillDomainFromEntity(record SkillRecord) SkillDomain

// ✅ conversion on the source
func (record SkillRecord) ToDomain() SkillDomain
```

- **To turn A into B, write `ToB()` on A.**
- Construction-time validation and normalisation go in `NewXxx(...)`. That is Go's constructor, not a factory.

### Unexported helpers must earn their place

Before adding an unexported function or method:

1. **Look at where its parameters come from.** If they all belong to one type, it is that type's method — move it there and let it read its own fields.
2. **Count its callers.**

| Used by | Do |
| :--- | :--- |
| 2+ methods | Keep it as an unexported helper |
| 1 method | **Inline it** |

Extract only to remove duplication or because the behaviour belongs to another type. "This function is long" means a type is missing, not that a helper is.

**Exception — screen regions in `tui/`.** A screen's `View` may be split into one method per visible region (title bar, tiles, rows, status line, key line, cards), even when each has a single caller. A region is a named part of the screen the user can point at, not a helper: inlining them all would turn `View` into one function hundreds of lines long, with no type to move the behaviour to. Anything below region level (a formatting step, a calculation) still follows the table above.

## `utilities/`

The only place a helper package may live, and only for purely technical code that passes every test in [code-style.md](code-style.md#no-helper-packages). It is expected to stay empty.
