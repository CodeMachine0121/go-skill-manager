# Plugin Automatic Actions — Test Plan

**Mode:** code-first
**Oracle frozen:** 2026-11-30 (before build)

Fixture: plugin `sdd-skills` whose `hooks/hooks.json` is
`{"hooks":{"PostToolUse":[{"matcher":"Write|Edit","hooks":[{"type":"command","command":"python3 \"${CLAUDE_PLUGIN_ROOT}/scripts/review.py\"","timeout":120}]}]}}`.
"On in Claude" means `~/.claude/settings.json` has, under `hooks.PostToolUse`, a group with matcher `Write|Edit` whose
handler command is `CLAUDE_PLUGIN_ROOT='<home>/.skills/sdd-skills' python3 "<home>/.skills/sdd-skills/scripts/review.py"` and timeout 120.

| Case | PRD scenario | Component | Expected outcome (from spec) | Status |
| :--- | :--- | :--- | :--- | :--- |
| C1 | Automatic action turned on with the skill | hub Admit + Claude form | Preview (dry run) lists a change containing "turn on" and "Claude Code"; after run, "on in Claude" exactly as above | done |
| C2 | Cancelling at the preview changes nothing | hub Admit dry run | `~/.claude/settings.json` does not exist; clarify not in library | done |
| C3 | Plugin without automatic actions behaves as before | hub Admit | no change mentions an automatic action; `~/.claude/settings.json` does not exist | done |
| C4 | A second skill of the same plugin does not set it up twice | hub Connect | exactly one sdd-skills handler in Claude settings; report lists no automatic-action change | done |
| C5 | Taking away one of two skills keeps the automatic action | hub Disconnect | still exactly one sdd-skills handler in Claude settings | done |
| C6 | Taking away the last skill turns it off in that assistant only | hub Disconnect | report has a change containing "turn off" and "Claude Code"; Claude settings has no sdd-skills handler; Antigravity hooks.json still has key `skillmgr:sdd-skills` | done |
| C7 | Removing the plugin's last skill turns it off everywhere | hub Remove | Claude settings: no sdd-skills handler; Antigravity: no `skillmgr:sdd-skills` key; plugin folder gone | done |
| C8 | Changed automatic action is replaced | hub ReplaceShared | change contains "change" and "Claude Code"; Claude handler command now references `review2.py` | done |
| C9 | Unchanged automatic action is left alone | hub ReplaceShared | no change mentions Claude Code's automatic action; settings bytes unchanged | done |
| C10 | Hand edit is replaced and the preview says so | hub ReplaceShared | a change contains "your edit will be replaced"; handler is back to the plugin's version | done |
| C11 | Dropped automatic action is turned off | hub ReplaceShared | changes contain "turn off" for Claude Code and Antigravity; neither has it | done |
| C12 | Assistant without the moment still gets the skill | Antigravity form + hub | action at `Notification`: clarify connected to Antigravity; notes contain "will not run in Antigravity" and "no such moment"; Snapshot status for Antigravity = will not run with that reason | done |
| C13 | Only the actions an assistant can run are set up | Antigravity form | two actions (PostToolUse + Notification): hooks.json key has PostToolUse only; note lists the Notification one | done |
| C14 | Assistant settings that cannot be read are left untouched | hub + Claude form | Claude settings content `{not json` stays byte-identical; skill connected; note contains "will not run in Claude Code" and "cannot be read" | done |
| C15 | Reminder when turned on for Codex | Codex form + hub | `~/.codex/hooks.json` has the action; notes contain "only after you trust it in Codex" | done |
| C16 | Reminder when changed for Codex | Codex form + hub ReplaceShared | same note after a change | done |
| C17 | Assistant with its own installation is not set up again | Claude form RunsPlugin + hub | Claude installed sdd-skills itself: Claude settings untouched; note contains "already runs sdd-skills itself"; Antigravity has the key | done |
| C18 | Set up once the assistant's own installation is gone | hub Repair | change "turn on" + "Claude Code"; on in Claude | done |
| C19 | Set up on the next update or repair | hub Repair / ReplaceShared | library has sdd-skills connected to Claude, settings empty: Repair lists "turn on" and turns it on | done |
| C20 | Overview tells how to set them up | hub Snapshot | plugin status for Claude Code = not set up yet; nothing written | done |
| C21 | The developer's own automatic action is untouched | Claude form | developer handler `echo mine` under PostToolUse plus other top-level keys survive turn on and turn off unchanged | done |
| C22 | Project settings are never read or changed | forms | `<project>/.claude/settings.json` untouched (forms only know developer-wide paths) | done |
| C23 | Repair restores a deleted automatic action | hub Repair | change contains "restore"; on in Claude again | done |
| C24 | Repair removes a leftover automatic action | hub Repair | Claude has a handler marked for `<library>/old-plugin` not in library: change contains "leftover"; handler removed, developer's kept | done |
| C25 | (rule) Antigravity translation | Antigravity form | Write\|Edit → matcher `write_to_file\|edit_file`; command runs `<skillmgr> relay antigravity`; extra PreInvocation delivery handler present | done |
| C26 | (rule) Codex translation | Codex form | Write\|Edit → matcher `apply_patch`; command runs `<skillmgr> relay codex` | done |
| C27 | (rule) Relay Antigravity PostToolUse feedback | relay | author command exits 2 with "fix A": relay prints `{}`; next delivery prints injectSteps systemMessage containing "fix A"; second delivery prints `{}` | done |
| C28 | (rule) Relay Antigravity tool payload | relay | `write_to_file` call with `TargetFile` reaches the author as tool_name `Write`, `tool_input.file_path` = that path, env CLAUDE_PLUGIN_ROOT set | done |
| C29 | (rule) Relay Codex apply_patch | relay | patch adding `a.md` and updating `b.md` runs the author twice (Write a.md, Edit b.md); any exit 2 → relay exits 2 with its stderr | done |
| C30 | (rule) Import no longer reports hooks as not included | skill | inspection Excluded does not contain "hooks" | done |
| C31 | (rule) Settings changed between plan and execute | rewriteSettingsStep | execute fails, settings keep the newer content, nothing else applied | done |
