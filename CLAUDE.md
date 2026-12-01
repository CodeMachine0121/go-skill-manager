# CLAUDE.md

`skillmgr` keeps AI-agent skills in one hub directory (`~/.skills/`) and symlinks them into Claude Code, Codex and Antigravity CLI.
Go 1.27, single binary, cobra CLI + Bubble Tea TUI.

This file only tells you **what to read when**. Product behaviour is in [`DESIGN.md`](DESIGN.md); implementation rules are in [`.claude/rules/`](.claude/rules/README.md).

## Before writing any code

Read these two first:

- [`DESIGN.md`](DESIGN.md) — what the tool does. Behaviour, vocabulary and data formats come from here; if code and design disagree, ask, then update one of them.
- [`.claude/rules/architecture.md`](.claude/rules/architecture.md) — where code goes and which way dependencies point.

## Which rule to read

| I am about to… | Read |
| :--- | :--- |
| Decide which package or file a piece of code belongs in | [architecture.md](.claude/rules/architecture.md) |
| Add a new feature package or command | [architecture.md](.claude/rules/architecture.md), [naming.md](.claude/rules/naming.md) |
| Name a type, interface, file or business term | [naming.md](.claude/rules/naming.md) |
| Add a model (entity, `Domain`, `Dto`, `Request`, `Vo`) | [architecture.md](.claude/rules/architecture.md), [naming.md](.claude/rules/naming.md) |
| Convert one model into another | [architecture.md](.claude/rules/architecture.md) (`a.ToB()`, never a free function) |
| Call git, the network or the registry file | [naming.md](.claude/rules/naming.md) (`Proxy` / `Repository`, consumer-declared interface) |
| Write an unexported helper or a `utils` package | [code-style.md](.claude/rules/code-style.md) (probably don't) |
| Handle or return an error | [code-style.md](.claude/rules/code-style.md) |
| Move, link, unlink or delete anything under a home directory | [filesystem-safety.md](.claude/rules/filesystem-safety.md) |
| Write a test or a mock | [testing.md](.claude/rules/testing.md) |

## Non-negotiables

1. **Never touch the real `$HOME`** in tests or local runs. Tests use `t.TempDir()`; manual runs use `HOME="$(mktemp -d)"`.
2. **Only delete what the registry says we created.** Unmanaged files at a target path are reported, never overwritten.
3. **Never move or edit a folder the developer named or a provider plugin** — those skills are `linked` (or copied). The one thing that moves is a real folder in an assistant's skill folder: it goes into the hub whole (`.git` included) and leaves a link behind, even when that assistant folder sits in a repository such as dotfiles — the developer asked for this (2026-12-01). A skill imported from a repository lives in a whole clone of it (`.git` included), never a copy; `update` swaps in a newer clone, takes in the skills the repository added, and leaves alone a clone with the developer's own commits (2026-12-01).
4. **Dependencies point to the core.** `skill` and `provider` import nothing from this module; `infrastructure/` implements interfaces declared by features; only `cmd/skillmgr/main.go` wires concrete types.
5. **Behaviour lives next to its data.** Domain logic is a method on a `Domain` model; conversions are `source.ToTarget()`.
6. **Interfaces describe behaviour, never data**, are declared by the consumer, and are named after the capability (`iGitRepositoryProxy`, not `iGitHubProxy`).
7. **Test business behaviour.** Mock only interfaces, only with `testify/mock`; no hand-written fakes.
8. **Never execute code from a skill or an imported repository.** Detection is static analysis only. The one exception is `skillmgr relay`, which runs a plugin's automatic action only when an assistant invokes it — what the assistant would do with a natively installed plugin, once the developer gave the plugin to that assistant (confirming a preview, or naming the assistant in `link`) — never while managing the library.

## Commands

```bash
make build    # go build -o bin/skillmgr ./cmd/skillmgr
make test     # go test -race ./...
make lint     # golangci-lint run
make check    # lint + test; run before calling work done
make demo     # run a realistic session in a throw-away Docker container
make test-linux  # run the suite on Linux in Docker
make dist VERSION=v1.2.3  # release archives + checksums into dist/ (pushing a v* tag does this in CI)
```

```bash
HOME="$(mktemp -d)" go run ./cmd/skillmgr --help   # safe manual run
```

## Workflow

- Work milestone by milestone as listed in `DESIGN.md` §9.
- When a rule in `.claude/rules/` conflicts with what the code needs, change the rule in the same commit and say why. Code and rules must not drift.
- Commit messages: English, Conventional Commits.
