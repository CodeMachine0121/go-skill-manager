# Plugin Automatic Actions Set Up with Their Skills — Architecture Design

**Status:** Confirmed
**Source PRD:** `.sdd/2026-11-30-plugin-hooks/PRD.md`
**Tech context:** Go 1.27 · package by feature · `hub` is the only writer of the library and assistant folders · every change is a reversible `ChangePlanDomain` executed by `LibraryUseCase.run`

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** whenever the library changes, work out for every assistant which plugins' automatic actions (Claude-form `hooks/hooks.json` in the plugin folder) should be present, and turn the difference into reversible plan steps that rewrite only the library's own entries in each assistant's developer-wide hook settings — translated per assistant.
- **Guiding principle:** **reconcile, don't track events.** Automatic actions are derived state: *desired* (from the library after the change) vs *actual* (in each assistant's settings). One reconciliation runs inside `LibraryUseCase.run`, the single exit every change already goes through, so Admit / Connect / Disconnect / Remove / Replace / ReplaceShared / Regroup / Repair all stay in step without each knowing about hooks. Everything that differs per assistant lives behind one interface, `iAutomaticActionForm`, implemented once per assistant in `provider`. A new assistant is one new form; a new rule is one change in the reconciler.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `internal/provider` | **Add** `domain_automatic_actions.go`, `domain_automatic_action_form_claude.go`, `…_antigravity.go`, `…_codex.go`, `vo_automatic_action.go` | Parse the author form; one form per assistant: settings location, own-installation check, translation, merge into settings |
| `internal/hub` | **Add** `domain_automatic_action_plan.go`, `automatic_action_form.go` (consumer interface) | Reconciler: desired vs actual per assistant × plugin, emitting plan steps and report lines |
| `internal/hub/usecase.go`, `usecase_admit.go`, `usecase_maintenance.go` | **Modify** | `run` (`usecase.go`) calls the reconciler before describing the plan; `planPluginFolder` (`usecase_admit.go`) / `ReplacePluginFolder` (`usecase_maintenance.go`) record where a plugin's new files come from during this change; `Snapshot` (`usecase.go`) reports per-plugin automatic-action status *(split across `usecase_*.go` on 2026-12-02)* |
| `internal/hub/domain_plan_steps_settings.go` | **Add** `rewriteSettingsStep` | Writes a settings file only if it still holds the content the plan was computed from; restores it on undo *(extracted from `domain_plan_steps.go` on 2026-12-02)* |
| `internal/hub/entity.go` | **Modify** | `PluginRecord.AutomaticActions map[assistant]fingerprint` — what the library last wrote, to tell a hand edit from a plugin change |
| `internal/relay` (new feature) | **Add** | Hidden command `skillmgr relay <assistant> …` invoked *by an assistant* at run time to translate its call into the author's form and back (Antigravity, Codex tool moments) |
| `internal/skill/domain_source_tree.go` | **Modify** | Hooks no longer reported as "not included" |
| `internal/inventory`, `internal/cli`, `internal/tui` | **Modify** | Render automatic-action status and notes (rendering only) |
| `cmd/skillmgr/main.go` | **Modify** | Wire the three forms (with the skillmgr executable path) into `NewLibraryUseCase`; register `relay` |
| `DESIGN.md`, `.claude/rules/` | **Modify** | Hooks are now taken; non-negotiable #8 clarified (see §6) |
| Project-level settings, MCP / agents | **Not touched** | Out of scope (PRD §1) |
| `gitimport`, `adoption` use cases | **Not touched** | They already go through `hub`; reconciliation reaches them for free |

---

## 3. New Classes / Modules

| Name | Kind | Responsibility (purpose) | Collaborators | Satisfies |
| :--- | :--- | :--- | :--- | :--- |
| `provider.AutomaticActionVo` | Value | One author-form action: `Moment` (Claude event name), `Tools` (matcher), `Command`, `Timeout` | — | all |
| `provider.NewAutomaticActionsDomain(content)` | Domain | Parse a plugin's Claude-form hooks file into `[]AutomaticActionVo`; empty for no file | — | US-01 |
| `provider.AppliedActionsVo` | Value | Result of applying a plugin's actions to one settings file: new content, `Changed`, `NotRunnable []NotRunnableVo{Action, Reason}`, `CurrentFingerprint`, `DesiredFingerprint`, `TrustReminder` | — | US-03, US-04, US-05 |
| `hub.iAutomaticActionForm` | Interface (consumer) | Everything that differs per assistant: `Settings() string`, `RunsPlugin(name string) bool`, `Apply(settings []byte, plugin provider.PluginLocationVo, actions []AutomaticActionVo) (AppliedActionsVo, error)` — `actions` empty means "remove this plugin's entries" | — | US-01…US-08 |
| `provider.ClaudeAutomaticActionForm` | Form | `~/.claude/settings.json` → `hooks`; commands written directly with `${CLAUDE_PLUGIN_ROOT}` substituted and `CLAUDE_PLUGIN_ROOT='<plugin path>'` prefixed (the prefix is the ownership mark); every Claude moment supported; own installation = a plugin of that name under `~/.claude/plugins/cache/*/<name>/` listed in `installed_plugins.json` | — | US-01, US-02, US-06, US-08 |
| `provider.CodexAutomaticActionForm` | Form | `~/.codex/hooks.json` → `hooks`; same shape as Claude; tool moments go through `skillmgr relay codex` so `apply_patch` reaches the action as `Write`/`Edit` with `tool_input.file_path` per patched file; moments Codex lacks → not runnable; always `TrustReminder` when changed | — | US-04, US-05 |
| `provider.AntigravityAutomaticActionForm` | Form | `~/.gemini/config/hooks.json`, one named key `skillmgr:<folder>` per plugin (the ownership mark); every handler runs `skillmgr relay antigravity …`; maps moments (`UserPromptSubmit`→`PreInvocation`, `SessionStart`, `PreToolUse`, `PostToolUse`, `Stop`) and tools (`Write`→`write_to_file`, `Edit`/`MultiEdit`→`edit_file`, `Bash`→`run_command`, `Read`→`view_file`); adds one `PreInvocation` handler that delivers queued feedback; other moments/tools → not runnable | — | US-04 |
| `hub.AutomaticActionPlanDomain` | Domain | For the library *as it will be after this change*: per assistant × plugin folder decide desired actions (none unless a skill of the folder is connected to that assistant and the assistant does not run the plugin itself), call `form.Apply`, add `rewriteSettingsStep`s and report lines, and return per-plugin status | `iAutomaticActionForm`s, plugin folder files | US-01…US-08 |
| `hub.rewriteSettingsStep` | Plan step | Compare-and-write a settings file (fails if it changed since planning); undo restores the previous bytes or removes a file it created | — | US-08, PRD edge cases |
| `relay.RelayUseCase` + `relay` command | Feature | Run time only, invoked by the assistant: read the assistant's call, translate to Claude form (names, fields, file paths), run the author's command with `CLAUDE_PLUGIN_ROOT`, translate the exit code / stdout back; for Antigravity queue exit-2 feedback per conversation under `~/.skills/.skillmgr/relay/` and deliver it at the next `PreInvocation` | `provider` mapping tables | PRD "Talking back" |

> `Apply` is the deep part: one call per assistant × plugin; parsing the settings, finding the library's own entries by their mark, translating, merging and fingerprinting stay inside the form.

---

## 4. Modified Components

| Component | Current role | Change needed |
| :--- | :--- | :--- |
| `LibraryUseCase.run` | Describe plan, save registry, execute | Before `Describe`: `AutomaticActionPlanDomain.Reconcile(library, pending)` adds steps + notes; fingerprints recorded into `PluginRecord.AutomaticActions` |
| `planPluginFolder`, `ReplaceShared` | Copy a plugin's shared files | Record `pending[folder] = source root` so the reconciler reads the hooks file the folder *will* hold |
| `Repair` | Fix connections, rebuild generated skills | Unchanged logic; reconciliation in `run` restores missing / removes leftover actions. "Everything is in order" only when reconciliation is also empty |
| `Snapshot` / `PluginFolderDto` | Describe plugin folders | Add `AutomaticActions []AutomaticActionStatusDto{Assistant, State(on, not set up yet, will not run, runs itself), Reason}` computed by the reconciler without writing |
| `PluginRecord` | Source + shared-files hash | Add `AutomaticActions map[string]string` (assistant → fingerprint last written) |
| `NewLibraryUseCase` | repository, catalog, root | Add `forms []iAutomaticActionForm` |
| `skill` excluded parts | Reports hooks as not included | Drop `ExcludedHooks` |

---

## 5. Component Relationships

```mermaid
flowchart TD
    UC[LibraryUseCase: Admit / Connect / Disconnect / Remove / Replace / ReplaceShared / Regroup / Repair] --> RUN[run]
    RUN --> REC[AutomaticActionPlanDomain.Reconcile]
    REC --> PARSE[provider.NewAutomaticActionsDomain<br/>plugin hooks/hooks.json]
    REC --> F{{iAutomaticActionForm}}
    F --> C[ClaudeAutomaticActionForm<br/>~/.claude/settings.json]
    F --> A[AntigravityAutomaticActionForm<br/>~/.gemini/config/hooks.json]
    F --> X[CodexAutomaticActionForm<br/>~/.codex/hooks.json]
    REC --> STEP[rewriteSettingsStep]
    RUN --> SAVE[saveRegistryStep]
    A -. run time .-> RELAY[skillmgr relay]
    X -. run time .-> RELAY
```

### Reconciliation rules (per assistant × plugin folder)

| Situation | Outcome |
| :--- | :--- |
| No skill of the folder connected to the assistant, or folder gone | desired = none → remove the folder's marked entries ("will turn off" / "will remove leftover") |
| Assistant `RunsPlugin(name)` | desired = none, note "already runs `<name>` itself" |
| Settings unreadable | no step; status "will not run: its settings cannot be read" |
| current fingerprint ≠ recorded and ≠ desired | "will change — your edit will be replaced" |
| desired ≠ recorded | "will change" (or "will turn on" when nothing marked yet; "will restore" when recorded but missing) |
| desired = current | nothing |
| `NotRunnable` entries | note "will not run in X: reason" |
| `TrustReminder` | note "Codex runs it only after you trust it in Codex" |

Leftovers: entries marked with the library root but whose folder is not in the library are removed on every reconciliation (surfaced as "will remove leftover").

---

## 6. Extensibility & Handoff Notes

- **Most likely next requirement:** a fourth assistant, or a plugin using a moment / tool an assistant now lacks.
- **Where it lands:** a new `provider.<Name>AutomaticActionForm` wired in `main.go`; mapping tables (moments, tools) live in each form; relay translation in `relay` keyed by assistant.
- **How to add it:** implement `Settings`, `RunsPlugin`, `Apply`; if the assistant's call shape differs from Claude's, add a translator to `relay`. Nothing in `hub` changes.
- **Patterns applied & why:** Strategy (`iAutomaticActionForm`) on the axis that varies — assistants; reconciliation (desired vs actual) so every existing and future library operation stays consistent without per-flow code.
- **Do not hardcode:** settings paths (from the injected home), the skillmgr executable path (from `main.go`), the ownership marks (one constant per form).
- **Rule change (non-negotiable #8):** skillmgr still never runs plugin code while managing the library. `relay` runs an author's command only when the *assistant* invokes it, with the developer's consent given in the preview — the same thing the assistant would do with a natively installed plugin. Document this in `CLAUDE.md` and `DESIGN.md`.
- **Known debt / deferred:** relay feedback for Antigravity arrives before the next reply, not immediately; `RunsPlugin` relies on the assistant's install records and may need refinement per assistant.

---

## 7. Traceability

| PRD Scenario | Fulfilled by |
| :--- | :--- |
| US-01 Automatic action turned on with the skill | `planPluginFolder` pending source + `AutomaticActionPlanDomain` + `ClaudeAutomaticActionForm.Apply` + `rewriteSettingsStep` |
| US-01 Cancelling at the preview changes nothing | `run` (dry run returns before executing) |
| US-01 Plugin without automatic actions behaves as before | `NewAutomaticActionsDomain` (empty) → reconciler emits nothing |
| US-02 A second skill of the same plugin does not set it up twice | Reconciler (desired = current → nothing) |
| US-02 Taking away one of two skills keeps the automatic action | Reconciler (another connected skill keeps desired) |
| US-02 Taking away the last skill turns it off in that assistant only | Reconciler per assistant (desired = none) |
| US-02 Removing the plugin's last skill turns it off everywhere | Reconciler (folder gone → none for all) + existing `removeTreeStep` |
| US-03 Changed automatic action is replaced | `ReplaceShared` pending source + reconciler "will change" |
| US-03 Unchanged automatic action is left alone | Reconciler (desired = current) |
| US-03 Hand edit is replaced and the preview says so | `PluginRecord.AutomaticActions` fingerprint vs current |
| US-03 Dropped automatic action is turned off | Reconciler (desired none for that action) |
| US-04 Assistant without the moment still gets the skill | `AntigravityAutomaticActionForm` `NotRunnable` + notes + `Snapshot` status |
| US-04 Only the actions an assistant can run are set up | Form translates per action |
| US-04 Assistant settings that cannot be read are left untouched | Form `Apply` error → reconciler status, no step |
| US-05 Reminder when turned on for Codex | `CodexAutomaticActionForm` `TrustReminder` → notes |
| US-05 Reminder when changed for Codex | Same |
| US-06 Assistant with its own installation is not set up again | `RunsPlugin` → desired none + note |
| US-06 Set up once the assistant's own installation is gone | Reconciler on `Repair` |
| US-07 Set up on the next update or repair | Reconciler in `run` of `ReplaceShared` / `Repair` |
| US-07 Overview tells how to set them up | `Snapshot` status "not set up yet" + inventory rendering |
| US-08 The developer's own automatic action is untouched | Forms touch only marked entries |
| US-08 Project settings are never read or changed | Forms know only developer-wide paths |
| US-08 Repair restores a deleted automatic action | Reconciler "will restore" |
| US-08 Repair removes a leftover automatic action | Reconciler leftover sweep |

---

## 8. Risks & Open Decisions

- **Risks / trade-offs:**
  - Assistant formats are owned by other products; unreadable settings are reported, never overwritten.
  - Verify before release: Antigravity file-edit tool names and argument field for the file path; Codex `apply_patch` payload and whether `Write`/`Edit` matcher aliases exist; whether `~/.codex/hooks.json` entries require trust (assumed yes).
  - Relay depends on the skillmgr executable staying at the path recorded; moving it breaks Antigravity / Codex actions until the next repair (repair rewrites the path).
- **Open decisions (for implementation):** none beyond the verification list above.
