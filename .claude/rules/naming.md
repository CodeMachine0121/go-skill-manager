# Naming

Casing and file-name format follow Go conventions (`PascalCase` exported, `camelCase` unexported, `snake_case.go` files). This file decides **what** things are called.

## General

- **Full words, no abbreviations**: `SkillDirectory`, not `SkillDir`; `ProviderConfiguration`, not `ProvCfg`. Accepted exceptions are Go-idiomatic short names with tiny scope (`i` in a loop, `ctx`, `err`, `t`) and established acronyms (`URL`, `JSON`, `TUI`, `CLI`).
- **Use the product vocabulary from [`DESIGN.md`](../../DESIGN.md)** — hub, provider, owned / linked / generated, adopt, import, link / unlink. Do not invent synonyms (`store`, `vault`, `target`, `backend`). A new business term goes into `DESIGN.md` first, then into code.

## Role suffixes

| Role | Suffix | Example |
| :--- | :--- | :--- |
| Business logic entry point | `UseCase` | `AdoptionUseCase` |
| CLI command constructor | `New...Command` | `NewAdoptionCommand` |
| Persistence of this tool's own data | `Repository` | `RegistryRepository` |
| Any other external resource (git, network, another process) | `Proxy` | `GitRepositoryProxy` |
| Cross-object orchestration with no single owner | `Service` | rare; prefer a domain model method |

**External resources always end in `Proxy`.** Never `Client`, `Gateway`, `Adapter`, `Api`, `Connector`, `Wrapper`.
One external resource, one proxy. The proxy normalises whatever the resource returns into this module's VOs — raw command output or wire formats never leak past it.

## Model suffixes

| Kind | Suffix | Behaviour? | Example |
| :--- | :--- | :--- | :--- |
| Entity — persisted shape | **none** | Shape conversions only | `SkillRecord` |
| Domain model — where behaviour lives | `Domain` | Yes | `SkillDomain` |
| Data returned by a use case | `Dto` | No | `InventoryRowDto` |
| Input to a use case | `Request` | No | `AdoptionRequest` |
| Immutable value | `Vo` | No | `FrontmatterVo`, `RepositoryReferenceVo` |

```text
SkillRecord          entity   what registry.json stores
SkillDomain          domain   owned / linked / generated rules, link planning
InventoryRowDto      output   one row of `skillmgr ls`
ProviderPathVo       value    a provider's skill directory, immutable
```

## Interfaces

- An interface abstracts **behaviour** that has more than one implementation (real + mock counts). **Data is always a struct**, never an interface.
- Declared **by the consumer**, **unexported**, `i` prefix, named after the **capability**, not the vendor:

```go
// internal/gitimport/proxy.go
type iGitRepositoryProxy interface {
    Clone(ctx context.Context, reference RepositoryReferenceVo, destination string) (CommitVo, error)
}
```

```text
✅ iGitRepositoryProxy   ← capability; works for GitHub, GitLab, a local mirror
❌ iGitHubProxy          ← vendor; breaks the day a second host is supported
```

- Implementations drop the `i`, carry no technology prefix (`RegistryRepository`, not `JSONRegistryRepository`), and add a vendor prefix only when two vendors implement the same interface.
- Use-case inputs with several parameters are wrapped in a `Request` struct, not an interface and not a `map`.
- Sealed interfaces are allowed for a closed set of data shapes (for example the three skill kinds) when a `switch` over them must be exhaustive. Document the closed set next to the interface.

## Files

- Inside a feature, files are named by **role**: `entity.go`, `domain.go`, `dto.go`, `usecase.go`, `cli.go`, `proxy.go`, `repository.go`.
- When a role file grows two main types, split by type: `domain_skill.go`, `domain_link_plan.go`.
- Mocks: `<interface file>_mock_test.go` (`proxy_mock_test.go`), type name `Mock` + implementation name (`MockGitRepositoryProxy`). The `_test.go` suffix keeps testify out of the shipped binary.
- Infrastructure files are named after the implementation: `git_repository_proxy.go`.
