# Contract Traceability Matrix — Plugin Automatic Actions Set Up with Their Skills

Contract: PRD.md
Design map: ARCH.md
Implementation: `internal/provider` (automatic-action files), `internal/hub` (reconciler, `run`, Snapshot), `internal/relay`, `internal/infrastructure/shell`, `internal/inventory`, `cmd/skillmgr`
Oracle: Acceptance Criteria (24 scenarios) + Core Business Rules (8) + Non-Functional Requirements (3; Analytics N/A)

## Clauses

`Test audit` / `Code audit` are Claude's shadow verdict, recorded before Jev ran. `Jev test` / `Jev code` are Jev's pick with its confidence. `Status` and `Route` come from `jev_audit.py` as returned.

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-1 | US-01 Automatic action turned on with the skill | Preview lists clarify and "will turn on in Claude Code" for the review; after confirming, clarify is usable and Claude Code runs the review after a file is saved | hub/usecase.go:585 `run` → domain_automatic_action_plan.go:60 `Reconcile` → domain_automatic_action_form_claude.go:58 `Apply` | usecase_automatic_actions_test.go:116 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | unclear 0.33 | ❔ unclear | escalate (disagree) |
| AC-2 | US-01 Cancelling at the preview changes nothing | clarify not in the library; Claude Code has no sdd-skills automatic action | usecase.go:585 (dry run returns before executing) | usecase_automatic_actions_test.go:116-125 | asserts-oracle | produces-oracle | asserts-oracle 0.29 | unclear 0.33 | ❔ unclear | escalate (disagree) |
| AC-3 | US-01 Plugin without automatic actions behaves as before | Preview mentions no automatic action; no assistant setting changes | domain_automatic_action_plan.go:191 `actionsOf` (none) | usecase_automatic_actions_test.go:134 | asserts-oracle | produces-oracle | asserts-oracle 0.73 | produces-oracle 0.27 | ✅ conforms | escalate (low confidence) |
| AC-4 | US-02 A second skill of the same plugin does not set it up twice | Exactly one copy in Claude Code; preview does not list it | Reconcile (desired = current) | usecase_automatic_actions_test.go:145-157 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.73 | ✅ conforms | recheck (mid confidence) |
| AC-5 | US-02 Taking away one of two skills keeps the automatic action | Still on in Claude Code | Reconcile (`GivenTo` still true) | usecase_automatic_actions_test.go:158-163 | asserts-oracle | produces-oracle | asserts-oracle 0.44 | produces-oracle 0.32 | ✅ conforms | escalate (low confidence) |
| AC-6 | US-02 Taking away the last skill turns it off in that assistant only | Preview "will turn off in Claude Code"; Claude Code has none; Antigravity still has it | Reconcile per form; describe "turn off" | usecase_automatic_actions_test.go:164-171 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.44 | ✅ conforms | escalate (low confidence) |
| AC-7 | US-02 Removing the plugin's last skill turns it off everywhere | Neither assistant has it; plugin folder gone | Reconcile (folder left library) + usecase.go:185 removeTreeStep | usecase_automatic_actions_test.go:172-178 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.69 | ✅ conforms | recheck (mid confidence) |
| AC-8 | US-03 Changed automatic action is replaced | Preview "will change in Claude Code"; new command runs | usecase.go `ReplaceShared` sources + Reconcile | usecase_automatic_actions_test.go:203 | asserts-oracle | produces-oracle | asserts-oracle 0.81 | produces-oracle 0.21 | ✅ conforms | escalate (low confidence) |
| AC-9 | US-03 Unchanged automatic action is left alone | Not listed; setting unchanged | Reconcile (not `Changed`) | usecase_automatic_actions_test.go:210 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.87 | ✅ conforms | accept |
| AC-10 | US-03 Hand edit is replaced and the preview says so | Preview "your edit will be replaced"; plugin's version runs | domain_automatic_action_plan.go:153 | usecase_automatic_actions_test.go:217 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.63 | ✅ conforms | recheck (mid confidence) |
| AC-11 | US-03 Dropped automatic action is turned off | "will turn off" for Claude Code and Antigravity; neither has it | Reconcile (no actions) | usecase_automatic_actions_test.go:225 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.33 | ✅ conforms | escalate (low confidence) |
| AC-12 | US-04 Assistant without the moment still gets the skill | clarify usable; preview and overview say "will not run in Antigravity: no such moment" | antigravity form `NotRunnable`; Reconcile notes + statuses | usecase_automatic_actions_test.go:239 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.64 | ✅ conforms | recheck (mid confidence) |
| AC-13 | US-04 Only the actions an assistant can run are set up | First on; second listed with reason | antigravity form per action | usecase_automatic_actions_test.go:250 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.56 | ✅ conforms | escalate (low confidence) |
| AC-14 | US-04 Assistant settings that cannot be read are left untouched | clarify usable; settings unchanged; preview **and overview** say "will not run in Claude Code: its settings cannot be read" | domain_automatic_action_plan.go:169 `reportUnreadable` | usecase_automatic_actions_test.go:259 | shallow | produces-oracle | asserts-oracle 0.89 | produces-oracle 0.55 | ✅ conforms | escalate (disagree) |
| AC-15 | US-05 Reminder when turned on for Codex | Set up for Codex; preview and final message carry the trust reminder | codex form `TrustReminder` → note | usecase_automatic_actions_test.go:270-279 | asserts-oracle | produces-oracle | asserts-oracle 0.64 | produces-oracle 0.92 | ✅ conforms | recheck (mid confidence) |
| AC-16 | US-05 Reminder when changed for Codex | Same reminder after a change | same | usecase_automatic_actions_test.go:281-289 | asserts-oracle | produces-oracle | asserts-oracle 0.43 | produces-oracle 0.85 | ✅ conforms | escalate (low confidence) |
| AC-17 | US-06 Assistant with its own installation is not set up again | Preview "Claude Code already runs sdd-skills itself", nothing for Claude Code; Antigravity on | claude form `RunsPlugin` + Reconcile | usecase_automatic_actions_test.go:291-303 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | unclear 0.41 | ❔ unclear | escalate (disagree) |
| AC-18 | US-06 Set up once the assistant's own installation is gone | Repair lists "will turn on in Claude Code"; then on | Reconcile in `Repair` / `run` | usecase_automatic_actions_test.go:304-309 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.53 | ✅ conforms | escalate (low confidence) |
| AC-19 | US-07 Set up on the next update or repair | "will turn on" listed; then on | Reconcile in `run` | usecase_automatic_actions_test.go:311 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.73 | ✅ conforms | recheck (mid confidence) |
| AC-20 | US-07 Overview tells how to set them up | Nothing changes; overview says "not set up yet — update or repair to set them up" | usecase.go:412 Snapshot statuses; inventory/cli.go `automaticActionNote` | usecase_automatic_actions_test.go:316-321; inventory/usecase_automatic_actions_test.go:49 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.49 | ✅ conforms | escalate (low confidence) |
| AC-21 | US-08 The developer's own automatic action is untouched | Developer's action exactly as before after on and off | domain_hook_table.go `Take`/`Put` (marked entries only) | usecase_automatic_actions_test.go:340 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.16 | ✅ conforms | escalate (low confidence) |
| AC-22 | US-08 Project settings are never read or changed | Project settings unchanged | forms know only `~/.claude`, `~/.codex`, `~/.gemini/config` | usecase_automatic_actions_test.go:340-347 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | diverges 0.23 | 🔴 violation | escalate (violation) |
| AC-23 | US-08 Repair restores a deleted automatic action | "will restore in Claude Code"; then on | domain_automatic_action_plan.go:149 | usecase_automatic_actions_test.go:354 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.41 | ✅ conforms | escalate (low confidence) |
| AC-24 | US-08 Repair removes a leftover automatic action | "will remove leftover in Claude Code"; gone; developer's kept | Reconcile leftover sweep (`Plugins`) | usecase_automatic_actions_test.go:366 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.55 | ✅ conforms | escalate (low confidence) |
| BR-1 | Where automatic actions come from | From the plugin's own description in its folder; none → nothing | domain_automatic_actions.go `NewAutomaticActionsDomain` | provider/domain_automatic_actions_test.go; hub test :134 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.88 | ✅ conforms | accept |
| BR-2 | Present while given | Present exactly while a skill is given and the assistant does not run the plugin itself | Reconcile `given && !runsItself` | hub tests :145, :291 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.96 | ✅ conforms | accept |
| BR-3 | Each assistant its own way | Own form per assistant, translated moments/tools, "will not run" with reason | three forms | provider/domain_automatic_actions_test.go | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.84 | ✅ conforms | recheck (mid confidence) |
| BR-4 | Talking back | Assistant receives a reported problem at the latest before its next reply | relay/usecase.go queue + `--deliver`; Codex/Claude exit 2 | relay/usecase_test.go:44, :137 | asserts-oracle | produces-oracle | asserts-oracle 0.79 | produces-oracle 0.53 | ✅ conforms | escalate (low confidence) |
| BR-5 | Recognising its own | Only marked entries are the library's | hook table marks; Antigravity `skillmgr:` keys | hub tests :337-378 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.81 | ✅ conforms | recheck (mid confidence) |
| BR-6 | Hand edits | Replaced on update, preview says so, replaced version not kept | describe :153 | hub test :217 | asserts-oracle | produces-oracle | asserts-oracle 0.76 | produces-oracle 0.91 | ✅ conforms | recheck (mid confidence) |
| BR-7 | Codex trust | Reminded, never trusted on the developer's behalf | codex form `TrustReminder` | hub test :270; provider test | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.69 | ✅ conforms | recheck (mid confidence) |
| BR-8 | All or nothing | Any failed change undoes every change of that action | `rewriteSettingsStep` in the plan; `ChangePlanDomain.Execute` rollback | hub/domain_rewrite_settings_step_test.go | shallow | produces-oracle | asserts-oracle 0.53 | produces-oracle 0.60 | ✅ conforms | escalate (disagree) |
| NFR-1 | Performance | No noticeable time added | Reconcile (two small file reads per assistant) | — | no-test | unclear | no-test 1.00 | unclear 0.25 | ❔ unclear | escalate (low confidence) |
| NFR-2 | Security | Nothing from a plugin runs during set-up; every action shown first; only own entries changed | Reconcile only writes settings; relay runs only when an assistant calls it | test/e2e_test.go:136 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.77 | ✅ conforms | recheck (mid confidence) |
| NFR-3 | Compatibility | Works with the three assistants on macOS and Linux | home-relative paths, POSIX shell | hub test :116 (macOS only) | no-test | unclear | shallow 0.13 | produces-oracle 0.37 | 🟠 mis-asserted | escalate (disagree) |

### Recheck notes

- **AC-22** — re-read: the only settings paths in the code are `~/.claude/settings.json`, `~/.codex/hooks.json` and `~/.gemini/config/hooks.json`, built from the injected home; nothing builds a project path. Claude judges Jev's `diverges` (0.23) wrong; status kept as returned.
- **AC-1, AC-2, AC-17** — re-read the Admit → `run` → `Reconcile` path end to end; it produces the oracle, and the mapped tests are green. Jev's `unclear` stems from the code ranges given; status kept as returned.
- **AC-14** — the test asserted the preview note but not the overview status. Strengthened after this audit (see Summary).
- **BR-8** — the step-level test does not show a skill change being undone when a settings write fails. Strengthened after this audit.
- **NFR-3** — corroborated afterwards by running the suite on Linux in Docker (see Summary).

## Orphans (code with no clause)

| Code | Description | Verdict |
|------|-------------|---------|
| relay/domain.go `Answer` PreToolUse exit 0 → `{"decision":"ask"}` | An accepted tool falls back to Antigravity's usual permission, which may prompt where Antigravity would not have | undocumented in PRD (ARCH lists the Antigravity mapping); risk to confirm against Antigravity |
| provider/domain_hook_table.go `Bytes` | Rewriting Claude Code / Codex settings re-indents them and sorts top-level keys | undocumented; content preserved, formatting not |
| `skillmgr relay` hidden command | Runtime translator invoked by assistants | documented in ARCH and DESIGN; not in PRD (an implementation means for "Talking back") |

No orphan matches an Out of Scope item (no project settings, no MCP / helper agents, no Codex trust on the developer's behalf, hand edits not kept).

## Summary

- Conforms: 29/35 clauses ✅ (83%)
- Violations: AC-22 (Jev 0.23; Claude's recheck finds no project path anywhere — needs your call)
- Mis-asserted: NFR-3 (no Linux run)
- Partial: none
- Gaps: none
- Unclear: AC-1, AC-2, AC-17, NFR-1
- Orphans: 3 (none out of scope)
- Jev: ran on 35 clauses
- Needs James: AC-22 (violation, low confidence), AC-1 / AC-2 / AC-17 / AC-14 / BR-8 / NFR-3 (disagree), NFR-1 and 17 further clauses routed `escalate` for low Jev confidence on the code audit

## After the audit

Fixes made in response to this matrix (the matrix above is the audit as it stood; it is not rewritten):

- **AC-14** — the test now also asserts the overview status "will not run: its settings cannot be read"; falsified by blanking the reason.
- **BR-8** — new test: a Claude Code settings file that cannot be written makes the whole change fail, and the skill's connection and plugin folder are undone; falsified by ignoring the write error.
- **NFR-3** — `make test-linux` (Docker, non-root) passes the whole suite on Linux.
- **AC-22** — no change: no project path exists in the code (see Recheck notes). Left for your call because Jev routed it as a violation.
