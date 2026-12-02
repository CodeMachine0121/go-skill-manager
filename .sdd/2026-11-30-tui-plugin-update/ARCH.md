# Updating Plugins from the Interactive Screen — Architecture Design

**Status:** Confirmed
**Source PRD:** `.sdd/2026-11-30-tui-plugin-update/PRD.md`
**Tech context:** Go 1.27 · package by feature under `internal/` · Bubble Tea TUI · builds on `.sdd/2026-11-30-remote-marketplace-plugins/ARCH.md`

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** group imported skills into update sources (a marketplace plugin, or a repository at a ref), let the screen check each source in the background with a dry-run refresh, and let the developer refresh the chosen sources in one confirmation, choosing which edited skills to overwrite.
- **Guiding principle:** **the screen never re-implements refresh.** Listing, checking, previewing and applying are all `GitImportUseCase.Refresh` with a narrower request (`Sources`, `Overwrite`, `DryRun`, `Policy`), so the command line and the screen cannot drift. The only new rule (a skill whose upstream did not change is up to date even when the commit moved) is added once, inside `refreshSkill`, and both get it.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `internal/skill` (`FolderDomain`) | **Add** | `ContentHashAs(name NameVo)` — the content hash this folder would have once written into the library under `name` (SKILL.md's stated name rewritten as `hub.Replace` does). Lets refresh tell "upstream did not change this skill" from "commit moved". |
| `internal/gitimport` | **Modify / Add** | `UpdateSources(ctx)`; `CheckSource(ctx, key)`; `RefreshRequest.Sources` and `.Overwrite`; up-to-date shortcut in `refreshSkill` (`usecase_refresh.go`); a mutex serialising downloads (`Fetch`, `ChooseBundles`, `Refresh`). *(Note: `UpdateSourceVo` moved to `internal/hub/vo_plugin_identity.go` on 2026-12-02 alongside `PluginIdentityVo`.)* |
| `internal/tui` | **Modify / Add** | `updateModel` card (sources list → changes view); background checks on load and reload; status-line hint; `U` key; help line. |
| `internal/gitimport/cli.go` (`update`) | **Not touched** | Same request as before; only its outcome for unchanged skills becomes "up to date" (shared rule). |
| `internal/hub` | **Not touched** | `Replace` / `Rebuild` / `Snapshot` already provide everything. |
| `internal/inventory` | **Not touched** | The matrix is not marked (PRD). |

---

## 3. New Classes / Modules

| Name | Kind | Responsibility (purpose) | Collaborators | Satisfies (PRD scenario) |
| :--- | :--- | :--- | :--- | :--- |
| `skill.FolderDomain.ContentHashAs(name)` | Domain method | Hash of the folder as the library would hold it under `name`. | `DocumentDomain.WithName` | US-04 "An edited skill with no newer version"; US-03 "The changes are shown…" (other 8 up to date) |
| `hub.UpdateSourceVo` | Value | `NewUpdateSourceVo(hub.LibrarySkillDto) (UpdateSourceVo, bool)`: key + display name + from. Marketplace skill → key `marketplace#ref#bundle`, name = bundle, from = marketplace `owner/repo`. Other repository skill → key `repository#ref`, name = `owner/repo` (`@ref` when set). Not from a repository → false. *(Moved from `gitimport` to `hub` on 2026-12-02.)* | `hub.RepositoryReferenceVo` | US-01 all |
| `GitImportUseCase.UpdateSources(ctx)` | Use-case method | `[]UpdateSourceDto{Key, Name, From, Skills}` from the library snapshot, no network, in first-seen order. | `hub.LibraryUseCase.Snapshot` | US-01 all |
| `GitImportUseCase.CheckSource(ctx, key)` | Use-case method | Dry-run `Refresh{Sources: [key], Policy: Ask, DryRun: true}` and derive `SourceCheckDto{Mark, Reason, Items, Notices}`: `MarkNoLongerListed` if any item not-listed, `MarkUnreachable` if every item unreachable (reason from the first), `MarkUpdateAvailable` if any item updated / conflict or a notice, else `MarkUpToDate`. | `Refresh` | US-02 all |
| `RefreshRequest.Sources`, `.Overwrite` | Request fields | Limit a refresh to some sources; overwrite the named edited skills even under `PolicyKeep`. | — | US-03, US-04 |
| `tui.updateModel` | Delivery (card) | Step 1: sources with tick boxes and marks (newer ones pre-ticked; `space`/`a`/`n`; `enter` → preview via dry-run `Refresh`). Step 2: changes view per skill; conflict items get a tick box (default off), `d` shows `ChangedFiles`, `enter`/`y` applies `Refresh{Sources, Policy: Keep, Overwrite: ticked}`; `esc` back. | `GitImportUseCase` | US-03, US-04 |
| `tui.Model.checks` | Delivery state | `map[key]SourceCheckDto` plus a queue: after each overview load, check sources one at a time (`sourceCheckedMsg`), so downloads never overlap; `r` restarts; after an update the applied sources are re-checked. Status line: "N update(s) available · press U". | `CheckSource` | US-02 all |

> Depth check: the screen makes three calls (`UpdateSources`, `CheckSource`, `Refresh`), each one business action; grouping, marketplace following, edit detection and rollback stay inside `gitimport` / `hub`.

---

## 4. Modified Components

| Component | Current role | Change needed |
| :--- | :--- | :--- |
| `GitImportUseCase.Refresh` | Refresh one skill or all | Skip skills whose `UpdateSourceVo.Key` is not in `request.Sources` (when set). `ErrNotImported` also when `Sources` match nothing. |
| `GitImportUseCase.refreshSkill` | Compare commit, detect edits, replace | After "commit unchanged": if the skill's place did not move and `upstream.ContentHashAs(name) == origin.ContentHash`, return `StatusUpToDate` without writing. Effective policy is `PolicyOverwrite` when the skill is in `request.Overwrite`. |
| `GitImportUseCase.refreshMarketplace` | Follow the marketplace | Pass whether the place moved to `refreshSkill` (a moved skill is always rewritten so its origin follows). |
| `GitImportUseCase` | Stateless | `downloading sync.Mutex` held by `Fetch`, `ChooseBundles`, `Refresh` around their downloads, as `hub.LibraryUseCase` serialises changes. |
| `tui.Model` | Overview, dialogs, import wizard | `U` opens `updateModel` (or status "Nothing imported from a repository to update"); background checks; status-line hint; new messages routed. |
| `tui/view.go` help & key line | Lists keys | Add `U  update plugins`. |

---

## 5. Component Relationships

```mermaid
flowchart TD
    Load[overview loaded / r] --> Queue[Model.checks queue]
    Queue --> Check[GitImportUseCase.CheckSource]
    Check --> Refresh[GitImportUseCase.Refresh dry-run]
    U[U key] --> Sources[GitImportUseCase.UpdateSources]
    Sources --> Card[tui.updateModel]
    Card -->|preview| Refresh
    Card -->|apply| Refresh
    Refresh --> Skill[refreshSkill + FolderDomain.ContentHashAs]
    Refresh --> Hub[hub.LibraryUseCase.Replace / Rebuild]
    CLI[update command] --> Refresh
```

---

## 6. Extensibility & Handoff Notes

- **Most likely next requirement:** mark skills in the matrix, update a single skill from the screen, or check on a schedule.
- **Where it lands:** `Model.checks` already holds every source's `SourceCheckDto` with its items; a matrix mark is a view change reading it. A single-skill update is `Refresh{Skill}` from a key binding.
- **How to add it:** new views read `Model.checks`; new scopes are new `RefreshRequest` filters, never a second refresh path.
- **Patterns applied & why:** one use case behind every entry point (CLI, screen) so behaviour cannot fork; checks are sequential to avoid concurrent writes to the shared download cache.
- **Do not hardcode:** the grouping rule lives only in `NewUpdateSourceVo`.
- **Known debt / deferred:** checks are sequential (slow with many sources); a per-directory lock would allow parallel checks later.

---

## 7. Traceability

| PRD Scenario | Fulfilled by |
| :--- | :--- |
| US-01 A catalogue plugin is one update source | `NewUpdateSourceVo` (marketplace key, bundle name, marketplace from) + `UpdateSources` |
| US-01 Another repository is one update source | `NewUpdateSourceVo` (repository key, `owner/repo`) |
| US-01 Two plugins of one catalogue are two update sources | `NewUpdateSourceVo` (key includes bundle) |
| US-01 A skill made from a slash command belongs to its plugin | `NewUpdateSourceVo` on a generated skill (same marketplace + bundle, or same repository) |
| US-01 Skills not imported from a repository are not listed | `NewUpdateSourceVo` returns false for other origins |
| US-01 Nothing to update | `tui.Model` on `U` with no sources → status line |
| US-02 One source has a newer version | `CheckSource` → `MarkUpdateAvailable` / `MarkUpToDate`; `Model.checks` status hint |
| US-02 Everything is up to date | `CheckSource` → `MarkUpToDate`; no hint |
| US-02 The list opens before the check finishes | `updateModel` reads `Model.checks` live; missing = "checking…"; tickable |
| US-02 A repository cannot be reached | `CheckSource` → `MarkUnreachable` with reason; status line untouched |
| US-02 A plugin is no longer listed | `CheckSource` → `MarkNoLongerListed`; `updateModel` refuses to tick |
| US-02 A plugin was moved | `CheckSource` → notice → `MarkUpdateAvailable` with the notice as reason |
| US-02 The marks follow an update | `tui.Model` re-checks applied sources after `Refresh` |
| US-02 Reloading checks again | `r` clears `Model.checks` and restarts the queue |
| US-03 Sources with a newer version start ticked | `updateModel` initial ticks from `Model.checks` |
| US-03 The changes are shown before anything changes | `Refresh{Sources, Ask, DryRun}` + `refreshSkill` up-to-date shortcut |
| US-03 Confirming applies the update | `Refresh{Sources, Keep, Overwrite}` → `hub.Replace`; status "Updated: …" |
| US-03 Two sources in one confirmation | `RefreshRequest.Sources` with two keys |
| US-03 A source that is up to date | dry-run items all up to date → "Nothing would change" |
| US-03 Nothing ticked | `updateModel` → "Choose at least one" |
| US-03 Stepping back from the changes | `updateModel` esc → list, ticks kept |
| US-03 All and none | `updateModel` `a` / `n` skip no-longer-listed |
| US-04 An edited skill is kept by default | conflict item unticked → `PolicyKeep` → kept-local-edits |
| US-04 The developer chooses to replace an edited skill | `RefreshRequest.Overwrite` |
| US-04 Seeing the differences of an edited skill | conflict item `ChangedFiles` shown on `d` |
| US-04 An edited skill with no newer version | `FolderDomain.ContentHashAs` shortcut → up to date |

---

## 8. Risks & Open Decisions

- **Risks / trade-offs:** the update check downloads every source on each opening; it never blocks the screen but uses the network. The up-to-date shortcut changes the command-line `update` output for unchanged skills from "updated to …" to "is up to date" — more accurate, and no file is rewritten.
- **Open decisions (for implementation):** exact column widths of the card.
