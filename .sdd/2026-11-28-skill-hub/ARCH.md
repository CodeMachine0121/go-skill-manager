# Skill Hub — Architecture Design

**Status:** Confirmed
**Source PRD:** `.sdd/2026-11-28-skill-hub/PRD.md`
**Tech context:** Go 1.27 · package by feature under `internal/` · cobra CLI · Bubble Tea TUI · rules in `.claude/rules/`

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** keep every managed skill once under `~/.skills/`, connect it to Claude Code / Codex / Antigravity with symlinks, and let skills enter from an assistant, a local folder, a GitHub repository or a bundle's slash commands — with every change previewable and rolled back on failure.
- **Guiding principle:** **one deep module owns every write to the library.** `hub.LibraryUseCase` is the only code that moves, copies, links, deletes or saves the registry. Features that *find* skills (`adoption`, `gitimport`) only describe an **admission** ("this folder, placed this way, from this origin, for these assistants") and hand it over. Validation, name collisions, compatibility, the change plan, preview and rollback therefore exist in exactly one place, and a new way to bring skills in is add-only.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `cmd/skillmgr/main.go`, `app.go` | **Modify** | Composition root: `main.go` reads process env / signals; `app.go` loads config and wires catalog → registry → use cases → commands. |
| `internal/cli` | **Modify** | Root command registers feature commands; `add` classifies input via `AddInputVo` (`vo_add_input.go`) and routes to adoption (`add.go`) or repository import (`add_repository.go`); no args + TTY → TUI. |
| `internal/skill` | **Add** | Shared domain: SKILL.md document, name rule, folder hashing, source-tree inspection, slash-command conversion. |
| `internal/provider` | **Add** | Shared domain: the three assistant profiles (where to write, where to read, where bundles live) and scanning their skill directories. |
| `internal/hub` | **Add** | The library: registry entity, change plan with rollback (`domain_plan_steps.go`, `domain_plan_steps_tree.go`, `domain_plan_steps_settings.go`), plugin/update identity VOs (`vo_plugin_identity.go`), admission / connect / disconnect / remove / replace / repair / snapshot (`usecase.go`, `usecase_admit.go`, `usecase_connect.go`, `usecase_remove.go`, `usecase_maintenance.go`). |
| `internal/adoption` | **Add** | Find a skill an assistant or a folder already has and decide how it is placed. |
| `internal/gitimport` | **Add** | Resolve repository references, clone, inspect, import (`usecase.go`), refresh (`usecase_refresh.go`, `usecase_refresh_folder.go`, `usecase_marketplace.go`, `usecase_update.go`, `usecase_regroup.go`). |
| `internal/inventory` | **Add** | The overview matrix. |
| `internal/terminal` | **Add** | Delivery support: interactive detection, prompts (select / multi-select / confirm), table writer. |
| `internal/tui` | **Add** | Bubble Tea overview screen (`model.go`, `model_actions.go`, `view.go`, plus cards). |
| `internal/infrastructure/git` | **Add** | `GitRepositoryProxy` (shells out to `git`). |
| `internal/infrastructure/registrystore` | **Add** | `RegistryRepository` (JSON file, atomic write). |
| Antigravity `skills.json` manifest connection | **Not needed** | ~~Undocumented symlink behaviour is a risk~~ — verified 2026-12-02 on `agy` 1.5.21: Antigravity follows directory symlinks under `~/.gemini/config/skills/` (including plugin-folder subpaths); the per-assistant seam (§6) remains if a manifest strategy is ever needed. |
| Hooks / MCP / subagents conversion, profiles, project scope | **Not touched** | Out of scope in the PRD. |
| Crash recovery across process death, file locking | **Not touched** | In-process rollback covers failures; a single-user CLI rarely runs concurrently. Revisit if a lock-file request appears. |

---

## 3. New Classes / Modules

### 3.1 `internal/skill` — shared domain (imports nothing from this module)

| Name | Kind | Responsibility (purpose) | Collaborators | Satisfies |
| :--- | :--- | :--- | :--- | :--- |
| `NameVo` | VO | A valid skill name (1–64, `[a-z0-9]` and `-`, no edge hyphen); built by `NewNameVo`, which returns `ErrInvalidName` | — | US-03 invalid name; US-04 rename |
| `DocumentDomain` | Domain | Parsed `SKILL.md` (YAML frontmatter as `yaml.Node` + body). `Name()`, `Description()`, `HasStatedName()`, `WithName(NameVo)` (preserves every other key and order), `MentionedForeignTools()`, `Bytes()` | `gopkg.in/yaml.v3` | US-03 all |
| `FolderDomain` | Domain | A skill folder on disk: `Document()`, `ContentHash()` (sha256 of sorted relative paths + bytes, ignoring `.git`), `InsideVersionControl()` (walks up for `.git`) | `DocumentDomain` | US-01 project; US-09 edited detection |
| `SourceTreeDomain` | Domain | Inspects any directory (local folder or cloned repo): `Inspect() (SourceInspectionVo, error)` → kind (single skill / collection / bundle / marketplace / none), skills found (≤3 deep, skipping `.git`, `node_modules`, `vendor`), bundle name, slash commands, excluded bundle parts | `FolderDomain`, `CommandDomain` | US-01 folder; US-05 all detection; US-06 all |
| `CommandDomain` | Domain | A slash-command file: `Description()`, `ToDocument(bundle string) DocumentDomain` — names it `<bundle>--<command>`, rewrites `$ARGUMENTS` / `$1..$9` / `$NAME` placeholders into prose ("the text the user wrote with the request") | `DocumentDomain` | US-06 command, typed input |

### 3.2 `internal/provider` — shared domain

| Name | Kind | Responsibility | Collaborators | Satisfies |
| :--- | :--- | :--- | :--- | :--- |
| `Assistant` | VO (string enum) | `claude`, `codex`, `antigravity`; `DisplayName()`, `RequiresStatedName()` (true for Codex) | — | US-03 Codex rule |
| `AssistantProfileVo` | VO | Per assistant: write directory, extra read-only directories, bundle roots | — | §6 seam |
| `CatalogDomain` | Domain | Built with `NewCatalogDomain(home, overrides)`. `Profiles()`, `ConnectionPath(assistant, name)`, `Scan() []PresenceVo` (every skill each assistant can see, with its form: standalone folder / reference elsewhere / broken reference / bundle-installed), `IsBundleInstalled(path)` | `AssistantProfileVo` | US-01 all; US-07 own/broken |

Default profiles (overridable in `~/.skills/.skillmgr/config.json`):

| Assistant | Write (connections) | Also read | Bundle roots |
| :--- | :--- | :--- | :--- |
| Claude Code | `~/.claude/skills` | — | `~/.claude/plugins/cache` |
| Codex | `~/.agents/skills` | `~/.codex/skills` | `~/.codex/plugins/cache` |
| Antigravity | `~/.gemini/config/skills` | `~/.gemini/antigravity-cli/skills`, `~/.gemini/skills` | `~/.gemini/config/plugins` |

### 3.3 `internal/hub` — the library (deep module)

| Name | Kind | Responsibility | Collaborators | Satisfies |
| :--- | :--- | :--- | :--- | :--- |
| `RegistryRecord`, `SkillRecord`, `OriginRecord`, `ConnectionRecord` | Entity | What `registry.json` stores: per skill kind + origin (assistant path / folder / repository + ref + subpath + commit + content hash / command file + source hash / bundle), and every connection the tool created | — | all |
| `LibraryDomain` | Domain | In-memory view of the registry + library root. Answers `Has`, `Skill`, `ConnectionsOf`, `IsManagedConnection(path)`; records admissions, connections, removals. `ToEntity()` | entities | US-02, US-04, US-11 ownership |
| `ChangePlanDomain` | Domain | Ordered steps (`moveTree`, `copyTree`, `writeFile`, `createSymlink`, `removeSymlink`, `removeTree`, `saveRegistry`), each with `apply` / `undo` / `describe`. `Describe() []string`; `Execute(ctx) error` runs steps and undoes completed ones in reverse on failure. Cross-device move = copy → verify hash → delete | `skill.FolderDomain` | US-11 preview, rollback |
| `LibraryUseCase` | UseCase | **The only writer.** `Admit`, `Connect`, `Disconnect`, `Remove`, `Replace`, `Repair`, `Snapshot`. Each builds a plan, honours `DryRun`, returns a `ChangeReportDto` (planned/applied lines, skipped items with reasons) | `iRegistryRepository`, `provider.CatalogDomain` | US-02/03/04/08/10/11 |
| `AdmissionRequest` | Request | Name, `as` rename, source folder, placement (`move` / `link` / `copy` / `generate`), generated content, origin, assistants to connect, original assistant path to replace with a connection | — | US-01, US-05, US-06 |
| `iRegistryRepository` | Interface | `Load(ctx)`, `Save(ctx, RegistryRecord)` | — | — |

`Admit` in one call: validate name (`NameVo`) → refuse clash (`ErrSkillExists`) → require description → place (move / link / copy / write generated) → fill missing name for owned and generated skills → connect each requested assistant (skip with reason if the assistant already has its own item there; skip Codex if a linked skill has no stated name) → save registry — all as one plan.

### 3.4 Features

| Name | Kind | Responsibility | Collaborators | Satisfies |
| :--- | :--- | :--- | :--- | :--- |
| `adoption.AdoptionUseCase` | UseCase | `Resolve(ctx, ResolveRequest) []CandidateDto` (by name across assistants, by folder path, or every unmanaged skill); `Adopt(ctx, AdoptionRequest)` decides placement per candidate and calls `hub.Admit` | `provider.CatalogDomain`, `skill.SourceTreeDomain`, `hub.LibraryUseCase` | US-01 all, US-02 keep origin |
| `adoption.CandidateDomain` | Domain | `Placement()` from the candidate's form: standalone folder in an assistant → move + replace with connection; reference elsewhere → link to the resolved target + replace; inside version control → link; bundle-installed → copy, do not connect that assistant | — | US-01 rules |
| `gitimport.ReferenceVo` | VO | Parsed `owner/repo`, `https://github.com/o/r[/tree/<ref>/<subpath>]`, `git@host:o/r.git`, or any git URL; cache key `<owner>__<repo>` | — | US-05 address |
| `gitimport.GitImportUseCase` | UseCase | `Fetch(ctx, FetchRequest) ImportPreviewDto` (clone into cache, inspect, discard cache if no skills); `Import(ctx, ImportRequest)` (copy chosen skills, generate commands via `hub.Admit`); `Refresh(ctx, RefreshRequest) RefreshReportDto` (pull, compare commit, detect local edits by content hash, apply keep / overwrite policy, report missing upstream) | `iGitRepositoryProxy`, `skill.SourceTreeDomain`, `hub.LibraryUseCase` | US-05, US-06 remote, US-09 |
| `gitimport.iGitRepositoryProxy` | Interface | `Clone(ctx, url, ref, destination) (commit, error)`, `Pull(ctx, directory) (commit, error)`; maps failures to `ErrRepositoryUnreachable` | — | US-05 unreachable |
| `inventory.InventoryUseCase` | UseCase | `Overview(ctx, OverviewRequest) OverviewDto` — library rows (kind, per-assistant state ✓ ● · ⚠ ✗, notes) + not-in-library rows; filters `Missing`, `Assistant`, `Unmanaged` | `hub.LibraryUseCase`, `provider.CatalogDomain` | US-07 all |
| `inventory.CellDomain` | Domain | The state of one skill × assistant from connection record, disk state, own item and Codex name rule | — | US-07 |
| `terminal.Prompter` | Delivery | `Interactive()`, `Select`, `MultiSelect`, `Confirm`; non-interactive calls return the default and report it | `golang.org/x/term` | PRD "no person at the keyboard" |
| `terminal.TableWriter` | Delivery | Aligned columns for `ls` and reports | — | US-07 |
| `tui.Model` | Delivery | Bubble Tea matrix: cursor, filter, toggle → `Connect`/`Disconnect`, enter → `Adopt`, `g` → `Fetch` + `Import`, status line | use cases | US-12 all |
| `registrystore.RegistryRepository` | Infrastructure | Read / write `~/.skills/.skillmgr/registry.json` (missing file = empty registry; write via temp file + rename) | — | — |
| `git.GitRepositoryProxy` | Infrastructure | `git clone --depth 1 [--branch ref]`, `git -C dir pull --ff-only`, `git rev-parse HEAD`; `GIT_TERMINAL_PROMPT=0` | `os/exec` | US-05, US-09 |

Commands (`cli.go` per feature, `add` in `cli` because it routes to two features):

| Command | Owner | Notes |
| :--- | :--- | :--- |
| `skillmgr` (no args) | `cli` | TUI when interactive, help otherwise |
| `skillmgr add [name\|path\|repo\|url]` | `cli` | `--assistants`, `--skills`, `--as`, `--from <assistant>`, `--dry-run`, `--yes` |
| `skillmgr link / unlink <skill>` | `hub` | `--to` / `--from`, `--dry-run` |
| `skillmgr remove <skill>` | `hub` | `--restore`, `--yes`, `--dry-run` |
| `skillmgr sync` | `hub` | `--dry-run` |
| `skillmgr update [skill]` | `gitimport` | `--overwrite`, `--keep`, `--dry-run` |
| `skillmgr ls` | `inventory` | `--missing`, `--assistant`, `--unmanaged`, `--json` |
| `skillmgr tui` | `tui` | |

---

## 4. Modified Components

| Component | Current role | Change needed |
| :--- | :--- | :--- |
| `cmd/skillmgr/main.go` | Resolves home, builds root command | Load config, build catalog, repository, proxy, use cases; pass them to `cli.NewRootCommand` |
| `cli.RootRequest` / `NewRootCommand` | Version only | Carries the use cases; registers subcommands; no-args → TUI |

---

## 5. Component Relationships

```mermaid
flowchart TD
    main[cmd/skillmgr main] --> cli
    cli --> add[add router]
    add --> adoption[adoption.AdoptionUseCase]
    add --> gitimport[gitimport.GitImportUseCase]
    cli --> tui[tui.Model]
    cli --> inventory[inventory.InventoryUseCase]
    adoption --> hub[hub.LibraryUseCase]
    gitimport --> hub
    tui --> hub
    tui --> adoption
    tui --> gitimport
    tui --> inventory
    inventory --> hub
    hub --> plan[hub.ChangePlanDomain]
    hub --> catalog[provider.CatalogDomain]
    adoption --> catalog
    inventory --> catalog
    adoption --> tree[skill.SourceTreeDomain]
    gitimport --> tree
    hub --> skilldoc[skill.DocumentDomain / FolderDomain]
    hub -.iRegistryRepository.-> store[(registrystore)]
    gitimport -.iGitRepositoryProxy.-> git[(git proxy)]
```

---

## 6. Extensibility & Handoff Notes

- **Most likely next requirement:** a fourth assistant *(connecting Antigravity through `skills.json` is no longer needed — verified 2026-12-02 on `agy` 1.5.21)*.
- **Where it lands:** `provider.AssistantProfileVo` (paths, bundle roots, `RequiresStatedName`) and the `createSymlink` / `removeSymlink` steps that `LibraryUseCase` emits for a connection.
- **How to add it:**
  - New assistant → add one `Assistant` value and one profile in `provider`; overview, TUI columns, flags and connections follow from `Profiles()`.
  - Manifest connection → add a `connectionMethod` to the profile and a pair of plan steps (`addManifestEntry` / `removeManifestEntry`); `LibraryUseCase` picks the step pair by method. Nothing in adoption, import or inventory changes.
- **Second most likely:** another way to bring skills in (e.g. a skills registry website). Add a feature that produces `hub.AdmissionRequest`s; `hub` needs no change.
- **Patterns applied & why:** Command objects with undo (`ChangePlanDomain` steps) because preview and rollback are the PRD's safety requirement; Strategy-by-data (assistant profiles) because assistants are the axis of change; consumer-declared interfaces only at true process boundaries (git, registry file).
- **Do not hardcode:** assistant directories (always via `CatalogDomain`), the library root, `os.UserHomeDir()` (only `main.go`).
- **Known debt / deferred:**
  - ~~No cross-process lock~~ — done 2026-12-01: `LibraryLockDomain` holds `~/.skills/.skillmgr/lock` for every change, and `ChangeJournalDomain` journals each step on disk so `sync` rolls back an interrupted change.
  - "See the differences" on refresh lists changed files, not line diffs — revisit if asked.
  - ~~Antigravity symlink following is unverified; if a user reports skills missing in Antigravity, implement the manifest connection above.~~ — verified 2026-12-02 on `agy` 1.5.21: directory symlinks under `~/.gemini/config/skills/` are discovered and loaded without `skills.json`.

---

## 7. Traceability

| PRD Scenario | Fulfilled by |
| :--- | :--- |
| US-01 A standalone skill is moved into the library | `adoption.CandidateDomain` (move) + `hub.LibraryUseCase.Admit` (`moveTree`, `createSymlink`) |
| US-01 A skill that already refers to a project folder is not moved | `provider.CatalogDomain.Scan` (reference form) + `CandidateDomain` (link to resolved target, replace reference) |
| US-01 A skill inside a version-controlled project stays in the project | `skill.FolderDomain.InsideVersionControl` + `CandidateDomain` (link) |
| US-01 A skill installed with an assistant bundle is copied | `CatalogDomain.IsBundleInstalled` + `CandidateDomain` (copy, no connection for that assistant) |
| US-01 The named skill does not exist | `AdoptionUseCase.Resolve` → `ErrSkillNotFound` |
| US-01 Two assistants have different skills with the same name | `AdoptionUseCase.Resolve` (several candidates) + `terminal.Prompter.Select` in `add` |
| US-01 Picking from a list | `AdoptionUseCase.Resolve` (unmanaged) + `Prompter.MultiSelect` |
| US-01 Taking in a folder on the computer | `skill.SourceTreeDomain.Inspect` + `AdoptionUseCase.Adopt` |
| US-02 Giving a skill to two assistants | `LibraryUseCase.Connect` |
| US-02 Giving a skill an assistant already has from the library | `LibraryUseCase.Connect` (already connected → skipped item) |
| US-02 Taking a skill away from one assistant | `LibraryUseCase.Disconnect` |
| US-02 The assistant has its own unrelated skill with that name | `LibraryUseCase.Connect` (unmanaged item at path → skipped with reason) |
| US-02 The original assistant keeps a skill that was taken in | `CandidateDomain` (replace original with connection) + `add` preselects the origin assistant |
| US-03 A complete skill is taken in unchanged | `LibraryUseCase.Admit` (no `writeFile` when name stated) |
| US-03 A missing name is filled in | `skill.DocumentDomain.WithName` + `writeFile` step |
| US-03 A missing description stops the skill | `LibraryUseCase.Admit` → `ErrMissingDescription` |
| US-03 A project skill without a name is not given to Codex | `Admit` connection loop + `Assistant.RequiresStatedName` |
| US-03 An invalid name is refused | `skill.NewNameVo` → `ErrInvalidName` |
| US-03 Mentions of another assistant's tool names are only noted | `DocumentDomain.MentionedForeignTools` + `inventory` notes |
| US-04 A clashing skill is refused | `LibraryUseCase.Admit` → `ErrSkillExists` |
| US-04 Taking in under a different name | `AdmissionRequest.As` + `DocumentDomain.WithName` |
| US-05 Importing chosen skills from a skill collection | `GitImportUseCase.Fetch` + `Import` + `OriginRecord` (repository, commit) |
| US-05 A web address narrows the import to one branch and sub-folder | `gitimport.ReferenceVo` + `SourceTreeDomain` rooted at subpath |
| US-05 A repository that is itself one skill | `SourceTreeDomain.Inspect` (single skill) |
| US-05 A repository that is an assistant bundle | `SourceTreeDomain.Inspect` (bundle, commands, excluded parts) |
| US-05 A repository with no skills | `GitImportUseCase.Fetch` → `ErrNoSkillsFound`, cache removed |
| US-05 An unreachable repository | `GitRepositoryProxy` → `ErrRepositoryUnreachable` |
| US-05 Importing without questions | `add --skills --assistants --yes` + `Import` |
| US-06 Bundle skills in a version-controlled project are referenced | `SourceTreeDomain` + `CandidateDomain` (link) |
| US-06 A slash command becomes a skill | `skill.CommandDomain.ToDocument` + `Admit` (generate) |
| US-06 A slash command that takes typed input | `CommandDomain.ToDocument` placeholder rewrite |
| US-06 Bundle parts that are not taken are reported | `SourceInspectionVo.Excluded` rendered by `add` |
| US-07 A skill available everywhere | `inventory.CellDomain` (✓) |
| US-07 An assistant's own skill not in the library | `CatalogDomain.Scan` − library → not-in-library rows (●) |
| US-07 A broken connection | `CellDomain` (✗) |
| US-07 A skill Codex cannot use | `CellDomain` (⚠ via `RequiresStatedName`) |
| US-07 Only what one assistant is missing | `OverviewRequest.Missing` |
| US-07 Overview for another program | `ls --json` rendering `OverviewDto` |
| US-08 Returning a skill to where it came from | `LibraryUseCase.Remove` (restore: `removeSymlink`… then `moveTree` back) |
| US-08 Discarding an imported skill | `LibraryUseCase.Remove` (`removeTree` after confirmation) |
| US-08 Removing a linked skill leaves the project alone | `LibraryUseCase.Remove` (`removeSymlink` of library entry only) |
| US-08 The original place is now taken | `LibraryUseCase.Remove` → `ErrOriginOccupied` before any step |
| US-08 Removing without confirmation when nobody can answer | `RemovalRequest.Confirmed=false` → `ErrConfirmationRequired` |
| US-09 An unedited skill is updated | `GitImportUseCase.Refresh` + `LibraryUseCase.Replace` |
| US-09 Nothing new | `Refresh` (commit unchanged) |
| US-09 The developer edited the library copy | `Refresh` (hash differs, policy keep) |
| US-09 Overwriting the developer's edits on request | `Refresh` (policy overwrite) + `Replace` |
| US-09 Edited copy with nobody to answer | `update` non-interactive → policy keep, reported |
| US-09 The skill disappeared from the repository | `Refresh` (missing upstream → kept, reported) |
| US-10 A generated skill follows its edited command | `LibraryUseCase.Repair` (source hash differs → regenerate) |
| US-10 A dead tool-made connection is removed | `LibraryUseCase.Repair` |
| US-10 Everything is consistent | `LibraryUseCase.Repair` (empty plan) |
| US-11 Preview changes nothing | `DryRun` → `ChangePlanDomain.Describe` only |
| US-11 A failed change is undone | `ChangePlanDomain.Execute` reverse undo |
| US-11 Items the tool did not create are never touched | `LibraryDomain.IsManagedConnection` checks in every step builder |
| US-12 The screen opens by default | `cli` root with no args + interactive → `tui` |
| US-12 Toggling gives a skill to an assistant | `tui.Model` → `LibraryUseCase.Connect` → refresh `Overview` |
| US-12 Taking in from the screen | `tui.Model` → `AdoptionUseCase.Adopt` |
| US-12 An assistant's own skill cannot be toggled off | `tui.Model` (own cell → status message) |
| US-12 Filtering by name | `tui.Model` filter |

---

## 8. Risks & Open Decisions

- **Risks / trade-offs:**
  - ~~Antigravity may not follow symlinks; accepted to match the developer's design, with the manifest seam ready.~~ — verified 2026-12-02 on `agy` 1.5.21: Antigravity follows directory symlinks under `~/.gemini/config/skills/`.
  - Replacing a user's existing reference (US-01 reference form) touches a non-managed item; allowed only inside an explicit adoption of that exact skill, recorded as a managed connection, and undone on failure.
  - Mocked registry in use-case tests means the JSON format is verified only in `registrystore` tests and end-to-end tests.
- **Open decisions (for implementation):** none blocking. Defaults chosen: names ≤ 64 characters; non-interactive choice = safe default; removing an owned skill requires confirmation, linked and generated do not.
