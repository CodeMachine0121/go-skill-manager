# Plugin Page: See and Manage a Plugin as a Whole — Architecture Design

**Status:** Confirmed
**Source PRD:** `.sdd/2026-12-01-plugin-page/PRD.md`
**Tech context:** Go 1.27 · package by feature · `hub` is the only writer and plans every change as one reversible `ChangePlanDomain` (automatic actions reconciled in `run`) · `gitimport` already knows which plugin or repository a skill came from (`NewUpdateSourceVo`, regroup placement) · Bubble Tea screen with centred cards

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** add a `plugins` feature that groups the library's skills into plugins (placed or held alone) and acts on a plugin as one batch through new multi-skill operations in `hub`, surfaced as a `p` card on the screen and as `--plugin` on `remove`, `link` and `unlink`.
- **Guiding principle:** **a plugin action is a skill action over a set.** `hub` gains batch operations that plan many skills into *one* plan (one preview, all or nothing, one reconciliation of automatic actions); the single-skill operations become the one-element case of the same planning code. Who belongs to a plugin is decided in exactly one place, in `hub` (`hub.NewPluginIdentityVo` / `hub.NewUpdateSourceVo`), right next to `LibrarySkillDto` and `OriginVo` so `plugins` does not depend on `gitimport` *(moved from `gitimport` to `hub` on 2026-12-02)*.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `internal/hub/usecase_connect.go`, `usecase_remove.go` | **Modify** | Extract per-skill planning from `Remove`, `Connect`, `Disconnect` into `planRemoval`, `planConnection` (exists), `planDisconnection`; add `RemoveSkills`, `ConnectSkills`, `DisconnectSkills` that plan a set into one plan and one `run` *(split from `usecase.go` on 2026-12-02)* |
| `internal/hub/dto.go` | **Modify** | `SkillsRemovalRequest{Skills, DryRun}`, `SkillsConnectionRequest{Skills, Assistants, DryRun}`, `SkillsDisconnectionRequest{Skills, Assistants, DryRun}` |
| `internal/hub/cli.go` | **Modify** | `remove`, `link`, `unlink` accept `--plugin <name>` (exclusive with the skill argument); a consumer interface `iPluginSkills` resolves the name |
| `internal/hub/vo_plugin_identity.go` | **Add** `NewPluginIdentityVo(LibrarySkillDto) (PluginIdentityVo, bool)` & `NewUpdateSourceVo` | One rule for "which plugin a skill belongs to" (moved from `internal/gitimport` on 2026-12-02 so `plugins` has no dependency on `gitimport`): placed skills by their folder's source; held-alone repository/catalogue skills by `NewUpdateSourceVo(...).PluginSource`; held-alone skills from an assistant-installed plugin by the installed placement's source; generated skills by their bundle |
| `internal/plugins` (new feature) | **Add** | `PluginsUseCase`: `List`, `Remove`, `Give`, `TakeAway`, `SkillsOf` (implements hub's `iPluginSkills`), `UpdateSource` (the update-source key for a plugin, or why it has none) |
| `internal/tui` | **Add** `model_plugins.go`, `model_plugins_actions.go`, `view_plugins.go`; **Modify** `model.go`, `model_actions.go`, `view.go`, `model_update.go` | `p` opens the plugin card; `space` / `d` / `U` act through the plan dialog; the update card can open with one source chosen |
| `cmd/skillmgr/app.go` | **Modify** | Wire `PluginsUseCase`; pass it to the three hub commands and the screen |
| `DESIGN.md`, `README.md` | **Modify** | Document the card, its keys and `--plugin` |
| Automatic actions, update logic | **Not touched** | Batch operations go through `run`, so automatic actions follow; update reuses the existing card and `Refresh` |
| `update` command | **Not touched** | Out of scope (PRD §1) |

---

## 3. New Classes / Modules

| Name | Kind | Responsibility (purpose) | Collaborators | Satisfies |
| :--- | :--- | :--- | :--- | :--- |
| `hub.PluginIdentityVo` | Value | `Key` (stable identity: the plugin folder's source), `Name`, `From`, `Repository`, `UpdateSource` + `NotUpdatableReason` | — | US-01, US-04 |
| `hub.NewPluginIdentityVo` | Value constructor | The single rule mapping a library skill to its plugin identity; `false` for skills from no plugin *(moved from `gitimport` on 2026-12-02)* | `hub.NewUpdateSourceVo`, `skill.FolderDomain` | US-01 rule "which plugin" |
| `plugins.PluginsUseCase` | Use case | Group the snapshot into plugins and act on one as a whole | `hub.LibraryUseCase`, `provider.CatalogDomain` | US-01…US-04 |
| `plugins.PluginDto` | Output | `Key`, `Name`, `From`, `Folder` (empty when only held alone), `HeldAlone []string`, `Skills []string`, `Given map[Assistant]int`, `AutomaticActions []hub.AutomaticActionStatusDto`, `UpdateSource` (key or empty) + `NotUpdatableReason` | — | US-01 |
| `plugins.PluginRequest` / `PluginAssistantsRequest` | Input | plugin name or key, assistants, dry run | — | US-02, US-03 |
| `hub.iPluginSkills` | Consumer interface | `SkillsOf(ctx, name) (PluginSkillsVo{Name, Skills}, error)` for the CLI; errors `ErrUnknownPlugin`, `ErrAmbiguousPlugin` (lists candidates with where each came from) | implemented by `PluginsUseCase` | US-02 CLI, US-03 CLI |
| `tui.pluginsModel` | Card | List plugins, cursor plugin × assistant, dispatch `space` / `d` / `U`, refresh after an action | `PluginsUseCase`, plan dialog, update card | US-01…US-04 |

> Batch operations keep one interface per business action: `RemoveSkills(ctx, request)`, `ConnectSkills(ctx, request)`, `DisconnectSkills(ctx, request)`. Callers never sequence per-skill calls.

---

## 4. Modified Components

| Component | Current role | Change needed |
| :--- | :--- | :--- |
| `LibraryUseCase.Remove` | Removes one skill | Body moves into `planRemoval(library, plan, report, name, restore)`; `Remove` and `RemoveSkills` both use it. Confirmation rule (`Confirmed` for owned) applies to the batch as a whole |
| `LibraryUseCase.Connect` / `Disconnect` | One skill × assistants | Loop moved into helpers reused by `ConnectSkills` / `DisconnectSkills`; a batch with nothing to do returns a report with a single note ("<assistant> already has every skill of <plugin>" is worded by the caller) and no plan |
| `hub` CLI commands | `<skill>` argument | `--plugin` flag; exactly one of skill / plugin; confirmation text "Remove the N skills of <plugin> from the library and from every assistant?" |
| `updateModel` | Opens with sources ticked by update state | `newUpdateModel(..., only string)` ticks only that source when given; checks already known decide "up to date" / "cannot be reached" messages before opening |
| Help card (`view.go`) | Lists keys | Adds `p plugins` |

---

## 5. Component Relationships

```mermaid
flowchart TD
    TUI[tui: p card] --> PU[plugins.PluginsUseCase]
    CLI[hub cli: remove/link/unlink --plugin] -->|iPluginSkills| PU
    PU --> HUB[hub.NewPluginIdentityVo / RemoveSkills / ConnectSkills / DisconnectSkills]
    CLI --> HUB
    HUB --> RUN[run: one plan + automatic-action reconcile]
    TUI -->|U| UPD[update card, one source chosen]
```

---

## 6. Extensibility & Handoff Notes

- **Most likely next requirement:** `update --plugin` on the command line, or returning a plugin's skills to their assistants.
- **Where it lands:** `PluginsUseCase` already resolves a plugin to its skills and update source; `update --plugin` maps to `Refresh{Sources: [UpdateSource]}`; returning maps to `RemoveSkills` with a `Restore` field.
- **How to add it:** add the field to the request and the flag to the command; no new grouping logic.
- **Patterns applied & why:** batch-as-set over existing per-skill planning keeps one preview and one rollback per action; consumer interface `iPluginSkills` keeps `hub` from depending on `plugins`.
- **Do not hardcode:** plugin identity (always `PluginOf`); confirmation wording lives in the CLI / TUI.
- **Known debt / deferred:** two plugins sharing a name are disambiguated by error on the CLI only; the card always uses keys.

---

## 7. Traceability

| PRD Scenario | Fulfilled by |
| :--- | :--- |
| US-01 Plugins are listed with what they hold and how they stand | `PluginsUseCase.List` + `pluginsModel` view |
| US-01 Skills held alone are listed under the plugin they came from | `gitimport.PluginOf` + `PluginDto.HeldAlone` |
| US-01 No plugins | `pluginsModel` empty state |
| US-01 Closing the card changes nothing | `pluginsModel` `esc` |
| US-02 Remove a plugin and everything it set up | `PluginsUseCase.Remove` → `hub.RemoveSkills` → `run` (folder removal + reconcile) |
| US-02 Cancelling the removal changes nothing | plan dialog dry run / CLI `--dry-run` |
| US-02 A linked skill only leaves the library | `planRemoval` (linked branch) |
| US-02 Skills held alone go with their plugin | `PluginOf` grouping + `RemoveSkills` |
| US-02 Remove a plugin from the command line | `hub` `remove --plugin` + `iPluginSkills` |
| US-02 Unknown plugin is refused | `PluginsUseCase.SkillsOf` → `ErrUnknownPlugin` |
| US-02 Naming a skill and a plugin at once is refused | `hub` CLI argument check |
| US-03 Give a plugin to an assistant | `PluginsUseCase.Give` → `hub.ConnectSkills` |
| US-03 Only missing skills are given | `planConnection` (already-connected skip, not listed as change) |
| US-03 Nothing to give | `ConnectSkills` empty plan → message |
| US-03 A skill the assistant has its own copy of is skipped | `planConnection` own-copy skip |
| US-03 Take a plugin away from an assistant | `PluginsUseCase.TakeAway` → `hub.DisconnectSkills` |
| US-03 Give a plugin from the command line | `link --plugin` |
| US-03 Take a plugin away from the command line | `unlink --plugin` |
| US-04 Update opens with only this plugin chosen | `pluginsModel` `U` → `newUpdateModel(only)` |
| US-04 Up to date | `pluginsModel` + update checks |
| US-04 Source cannot be reached | `pluginsModel` + update checks |
| US-04 A plugin installed by an assistant cannot be updated here | `PluginIdentityVo.Updatable` / reason |

---

## 8. Risks & Open Decisions

- **Risks / trade-offs:** refactoring `Remove` into `planRemoval` touches a well-tested path; its existing tests are the safety net. Removing a plugin deletes several owned skills at once — the dialog must list every deletion.
- **Open decisions (for implementation):** the card's exact column layout follows the update card's style; choose widths at implementation.
