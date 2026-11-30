# Plugin Automatic Actions Set Up with Their Skills — Requirements Brief

## Goal
A plugin may ship automatic actions: commands an assistant runs on its own at set moments, such as reviewing a document right after it is saved. Today the library keeps those files with the plugin but never sets them up, so a skill that relies on one silently loses part of its behavior, and the developer is only told "not included". When the library gives a plugin's skills to Claude Code, Antigravity or Codex, it also sets up the plugin's automatic actions for that assistant, for the developer as a whole (never for a single project), in the way that assistant expects. It keeps them in step whenever skills are given, updated, taken away, removed or repaired, and says plainly where an assistant cannot run one.

## Requirements
- **Set up with the skills, confirmed in the preview**
  - When a skill is given to an assistant, the automatic actions of the plugin it came from are set up for that assistant as well.
  - The preview lists each automatic action to be set up, changed or removed, per assistant, next to the skill changes; one confirmation covers both. Cancelling changes nothing.
  - A plugin without automatic actions behaves exactly as today.
- **Follow the plugin's presence in each assistant**
  - A plugin's automatic actions are present in an assistant while at least one of that plugin's skills is given to it.
  - Giving a second skill of the same plugin does not set them up twice.
  - Taking the plugin's last skill away from an assistant removes them from that assistant only.
  - Removing the plugin's last skill from the library removes them from every assistant.
- **Follow the plugin's updates**
  - Updating a plugin brings its automatic actions in every assistant in line with the new version: changed ones are replaced, dropped ones are removed, unchanged ones are left alone and not listed.
  - An automatic action the developer edited by hand is replaced by the new version; the preview says the edit will be replaced.
- **Say plainly what will not run**
  - When an assistant cannot run an automatic action (it has no matching moment, or no such mechanism), the skill is still given, and the preview and the overview say which action will not run there and why. The other actions of the plugin are still set up.
- **Codex asks the developer to trust**
  - Codex runs a new or changed automatic action only after the developer trusts it inside Codex. Whenever one is set up or changed for Codex, the preview and the final message remind the developer to do that.
- **Never twice**
  - When an assistant already runs the plugin through its own plugin installation, the library does not set the automatic actions up again for that assistant, and the preview says why. Other assistants are set up as usual.
- **Plugins already in the library**
  - Automatic actions of a plugin taken in before this feature are set up the next time the plugin is updated or repaired, through the preview.
  - Until then the overview says they are not set up yet and how to set them up.
- **Only its own, only for the developer as a whole**
  - The library changes only the automatic actions it set up itself; the developer's own automatic actions are never changed.
  - Settings that belong to a single project are never read or changed.
  - Repair restores an automatic action the library set up that has gone missing, and removes one left behind by a plugin no longer in the library, both through the preview.

## Examples (Specification by Example)
Each example lists **only** the data that affects the behavior — nothing more.

### Rule: A plugin's automatic actions are set up with its skills, confirmed in the preview
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | sdd-skills has one automatic action: review a document after it is saved | The developer imports clarify and gives it to Claude Code | The preview lists clarify and "will turn on in Claude Code: review a document after it is saved"; after confirming, both are in place |
| 2 (boundary) | Same | The developer cancels at the preview | Neither the skill nor the automatic action is set up |
| 3 (boundary) | A plugin with no automatic actions | The developer imports one of its skills | Same as today; the preview mentions no automatic action |

### Rule: Automatic actions follow the plugin's presence in each assistant
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | Claude Code has clarify from sdd-skills; its automatic action is on | The developer gives prd (also sdd-skills) to Claude Code | The automatic action stays as one; nothing is set up twice |
| 2 (boundary) | Claude Code has clarify and prd | The developer takes prd away from Claude Code | clarify remains, so the automatic action stays |
| 3 (boundary) | Claude Code has only clarify | The developer takes clarify away from Claude Code | The automatic action is removed from Claude Code; other assistants keep theirs |
| 4 (boundary) | Claude Code and Antigravity both have clarify, the plugin's only skill in the library | The developer removes clarify from the library | The automatic action is removed from both, and the plugin's folder is removed |

### Rule: Updating a plugin brings its automatic actions in line with the new version
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | The new version of sdd-skills changes the review command | The developer updates sdd-skills | The preview lists "will change in Claude Code"; after confirming, the new version is in place |
| 2 (boundary) | The new version leaves the automatic action unchanged | The developer updates | The automatic action is left alone and not listed |
| 3 (exception) | The developer edited the automatic action by hand in Claude Code | The developer updates | It is replaced by the new version; the preview says "your edit will be replaced" |
| 4 (boundary) | The new version no longer has the automatic action | The developer updates | It is removed from every assistant that had it |

### Rule: When an assistant cannot run an automatic action, the skill is still given and the reason is shown
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | The automatic action runs at a moment Antigravity does not offer | The developer gives clarify to Antigravity | clarify is usable; the preview and the overview say "review after save will not run in Antigravity: no such moment" |
| 2 (boundary) | The plugin has two automatic actions; Antigravity can run only one | The developer gives clarify to Antigravity | The one it can run is set up; the other is listed with its reason |

### Rule: Codex needs the developer to trust new or changed automatic actions
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | — | The developer gives clarify to Codex | The automatic action is set up; the preview and the final message remind the developer to trust it in Codex before it runs |
| 2 (boundary) | An update changes the automatic action | The developer updates sdd-skills | The same reminder is shown for Codex |

### Rule: An assistant that already runs the plugin itself is not set up again
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | Claude Code has installed sdd-skills through its own plugins | The developer gives clarify to Claude Code and Antigravity | Claude Code is not set up again and the preview says it already runs the plugin itself; Antigravity is set up |
| 2 (boundary) | Later the developer uninstalls Claude Code's own sdd-skills | The developer repairs | The preview lists "will turn on in Claude Code"; after confirming, it is set up |

### Rule: Plugins already in the library are set up on their next update or repair
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | sdd-skills was taken in before this feature; its automatic action was never set up | The developer updates or repairs | The preview lists "will turn on"; after confirming, it is set up |
| 2 (boundary) | Same | The developer only looks at the overview | Nothing changes; the overview says the automatic action is not set up yet and that an update or repair will set it up |

### Rule: Only the library's own automatic actions are changed, only for the developer as a whole
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | The developer has their own automatic action in Claude Code | The library sets up or removes sdd-skills' automatic action | The developer's own automatic action is unchanged |
| 2 (boundary) | A project has its own automatic actions | Any library action | They are neither read nor changed |
| 3 (exception) | The developer deleted, by hand, an automatic action the library set up | The developer repairs | The preview lists "will restore"; after confirming, it is back |
| 4 (exception) | The plugin is no longer in the library, but an assistant still has its automatic action | The developer repairs | The preview lists "will remove leftover"; after confirming, it is gone |

## Out of Scope
- Settings that belong to a single project.
- The plugin's other parts: tool-server settings and helper agents.
- Trusting an automatic action inside Codex on the developer's behalf.
- Asking whether to keep a hand edit (edits are always replaced, as decided).

## Open Decisions
Items the PRD author should resolve:
- The exact wording and marks for automatic actions in the preview and the overview.
- How a hand edit is recognised, and whether the replaced version is kept anywhere.

## Context / Background
- Trigger: the SDD plugin's "review a document after saving" action never ran for developers who got the plugin through the library, on either Claude Code or Antigravity, with no sign of it. The developer's view: people using the library should never have to edit assistant settings by hand; when a plugin installed through an assistant's own plugin system gets its automatic actions for free, the library must do the same.
- Plugin authors write automatic actions in Claude Code's format; the library takes that as the one input and sets each assistant up in its own way. Antigravity and Codex both have a mechanism at the developer level; they differ in how an action receives what happened and how it talks back.
- The plugin's automatic-action files are already kept in the plugin's folder as shared files; only setting them up is new.
- Decisions from clarification: confirm in the same preview; give the skill and report what will not run; support Codex in this round; replace hand edits on update; set up existing plugins on the next update or repair; do not set up an assistant that already runs the plugin itself.
- Jev sized this as large (0.89). Stages: clarify → prd → architecture → implement (code-first) → improve-codebase → contract.
