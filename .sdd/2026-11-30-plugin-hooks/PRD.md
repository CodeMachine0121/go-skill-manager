# Product Requirements Document (PRD) — Plugin Automatic Actions Set Up with Their Skills

**Status:** Finalized
**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Developer (sole user and maintainer)

---

## 1. Background & Goal

- **Problem Statement:** A plugin may ship automatic actions — commands an assistant runs on its own at set moments, such as reviewing a document right after it is saved. The library keeps those files in the plugin's folder but never sets them up, so the developer only sees "not included" and a skill that relies on one silently loses part of its behavior. The developer's own library shows it: the SDD plugin's "review a document after saving" never ran on Claude Code or Antigravity. Installing the same plugin through an assistant's own plugin system sets these up for free; the library must not be worse.
- **Expected Outcome:**
  - Giving a plugin's skill to Claude Code, Antigravity or Codex also sets up that plugin's automatic actions there, confirmed in the same preview, without the developer editing any assistant setting by hand.
  - Automatic actions stay in step with the plugin's skills through give, update, take away, remove and repair.
  - Wherever an assistant cannot run an automatic action, the developer is told which one and why, before and after the change.
- **Out of Scope:**
  - Settings that belong to a single project; only the developer-wide settings of each assistant are touched.
  - A plugin's tool-server settings and helper agents.
  - Trusting an automatic action inside Codex on the developer's behalf.
  - Keeping a hand edit of an automatic action across an update.

---

## 2. User Personas

- **Primary Role:** Developer — the person at the keyboard who owns the computer and its assistants.
- **Usage Context:** In a terminal on their own computer, typing commands or on the interactive screen; sometimes from scripts with nobody to answer questions.

---

## 3. User Stories & Acceptance Criteria

Business rules that apply to every story (in addition to those of the earlier PRDs, which still hold):

- **Automatic action:** a command a plugin asks an assistant to run on its own at a set moment (for example after a file is saved, or before the assistant replies). Plugin authors describe them once, in Claude Code's form; the library sets each assistant up in that assistant's own form.
- **Present while given:** a plugin's automatic actions are present in an assistant exactly while at least one of the plugin's library skills is given to that assistant, unless that assistant already runs the plugin through its own plugin installation.
- **One preview:** every automatic action to turn on, change or turn off is listed in the same preview as the skill changes; one confirmation covers both, and cancelling changes nothing. `link` and `unlink` ask nothing: naming the assistant is the developer's consent, and `--dry-run` shows the same list first. (Amended 2026-12-01.)
- **Only its own:** the library changes only automatic actions it set up itself, and only in each assistant's developer-wide settings.
- **Read, never run:** the library never runs an automatic action or any plugin file while setting it up.

### US-01 — Set up a plugin's automatic actions with its skills [P0]
**As a** developer, **I want** a plugin's automatic actions set up when I give its skill to an assistant, **so that** the skill behaves as its author intended without me editing assistant settings.

```gherkin
Scenario: Automatic action turned on with the skill
  Given plugin sdd-skills has the automatic action "review a document after it is saved"
  When the developer imports clarify from sdd-skills and gives it to Claude Code
  Then the preview lists clarify and "will turn on in Claude Code: after a file is saved, run the document review"
  And after confirming, clarify is available in Claude Code and the automatic action runs there after a file is saved

Scenario: Cancelling at the preview changes nothing
  Given plugin sdd-skills has the automatic action "review a document after it is saved"
  When the developer imports clarify, gives it to Claude Code and cancels at the preview
  Then clarify is not in the library
  And Claude Code has no automatic action from sdd-skills

Scenario: Plugin without automatic actions behaves as before
  Given a plugin with no automatic actions
  When the developer imports one of its skills and gives it to Claude Code
  Then the preview mentions no automatic action
  And no assistant setting is changed
```

### US-02 — Automatic actions follow the plugin's presence in each assistant [P0]
**As a** developer, **I want** automatic actions to come and go with the plugin's skills in each assistant, **so that** nothing runs for a plugin I no longer use there.

```gherkin
Scenario: A second skill of the same plugin does not set it up twice
  Given Claude Code has clarify from sdd-skills and its automatic action is on
  When the developer gives prd from sdd-skills to Claude Code
  Then Claude Code has exactly one copy of the sdd-skills automatic action
  And the preview does not list the automatic action

Scenario: Taking away one of two skills keeps the automatic action
  Given Claude Code has clarify and prd from sdd-skills and its automatic action is on
  When the developer takes prd away from Claude Code
  Then the sdd-skills automatic action is still on in Claude Code

Scenario: Taking away the last skill turns it off in that assistant only
  Given Claude Code and Antigravity have only clarify from sdd-skills, each with its automatic action on
  When the developer takes clarify away from Claude Code
  Then the preview lists "will turn off in Claude Code"
  And after confirming, Claude Code has no sdd-skills automatic action
  And Antigravity still has it

Scenario: Removing the plugin's last skill turns it off everywhere
  Given clarify is the only sdd-skills skill in the library and is given to Claude Code and Antigravity, each with the automatic action on
  When the developer removes clarify from the library
  Then neither Claude Code nor Antigravity has an sdd-skills automatic action
  And the library's sdd-skills folder is gone
```

### US-03 — Updating a plugin updates its automatic actions [P0]
**As a** developer, **I want** a plugin update to bring its automatic actions in line with the new version, **so that** every assistant runs what the author ships now.

```gherkin
Scenario: Changed automatic action is replaced
  Given Claude Code has the sdd-skills automatic action on
  And the new version of sdd-skills changes the review command
  When the developer updates sdd-skills
  Then the preview lists "will change in Claude Code"
  And after confirming, Claude Code runs the new review command

Scenario: Unchanged automatic action is left alone
  Given Claude Code has the sdd-skills automatic action on
  And the new version of sdd-skills leaves it unchanged
  When the developer updates sdd-skills
  Then the preview does not list the automatic action
  And Claude Code's setting for it is unchanged

Scenario: Hand edit is replaced and the preview says so
  Given the developer edited the sdd-skills automatic action by hand in Claude Code
  When the developer updates sdd-skills
  Then the preview lists "will change in Claude Code — your edit will be replaced"
  And after confirming, Claude Code runs the plugin's version

Scenario: Dropped automatic action is turned off
  Given Claude Code and Antigravity have the sdd-skills automatic action on
  And the new version of sdd-skills no longer has it
  When the developer updates sdd-skills
  Then the preview lists "will turn off" for Claude Code and Antigravity
  And after confirming, neither has it
```

### US-04 — Know what will not run [P0]
**As a** developer, **I want** to be told where an automatic action cannot run, **so that** I know which assistant behaves differently and why.

```gherkin
Scenario: Assistant without the moment still gets the skill
  Given the sdd-skills automatic action runs at a moment Antigravity does not offer
  When the developer gives clarify to Antigravity
  Then clarify is available in Antigravity
  And the preview and the overview say "will not run in Antigravity: no such moment"

Scenario: Only the actions an assistant can run are set up
  Given a plugin has two automatic actions and Antigravity can run only the first
  When the developer gives one of its skills to Antigravity
  Then the first automatic action is on in Antigravity
  And the second is listed as "will not run in Antigravity" with its reason

Scenario: Assistant settings that cannot be read are left untouched
  Given Claude Code's developer-wide settings cannot be read
  When the developer gives clarify from sdd-skills to Claude Code
  Then clarify is available in Claude Code
  And Claude Code's settings are unchanged
  And the preview and the overview say "will not run in Claude Code: its settings cannot be read"
```

### US-05 — Codex trust reminder [P1]
**As a** developer, **I want** to be reminded that Codex waits for my trust, **so that** I do not think an automatic action runs when Codex is still holding it back.

```gherkin
Scenario: Reminder when turned on for Codex
  When the developer gives clarify from sdd-skills to Codex
  Then the sdd-skills automatic action is set up for Codex
  And the preview and the final message say "Codex runs it only after you trust it in Codex"

Scenario: Reminder when changed for Codex
  Given Codex has the sdd-skills automatic action set up
  And the new version of sdd-skills changes it
  When the developer updates sdd-skills
  Then the preview and the final message say "Codex runs it only after you trust it in Codex"
```

### US-06 — Never run a plugin's automatic action twice [P1]
**As a** developer, **I want** an assistant that already runs the plugin itself to be left alone, **so that** the same automatic action never runs twice.

```gherkin
Scenario: Assistant with its own installation is not set up again
  Given Claude Code has installed sdd-skills through its own plugins
  When the developer gives clarify from sdd-skills to Claude Code and Antigravity
  Then the preview says "Claude Code already runs sdd-skills itself" and lists no automatic action for Claude Code
  And after confirming, Antigravity has the sdd-skills automatic action on

Scenario: Set up once the assistant's own installation is gone
  Given Claude Code has clarify from sdd-skills and was skipped because it ran sdd-skills itself
  And the developer has since uninstalled Claude Code's own sdd-skills
  When the developer repairs
  Then the preview lists "will turn on in Claude Code"
  And after confirming, Claude Code has the sdd-skills automatic action on
```

### US-07 — Plugins taken in before this feature [P1]
**As a** developer, **I want** plugins already in my library to get their automatic actions, **so that** I do not have to import them again.

```gherkin
Scenario: Set up on the next update or repair
  Given sdd-skills was taken in before this feature and its automatic action was never set up
  When the developer updates sdd-skills or repairs
  Then the preview lists "will turn on" for every assistant clarify is given to
  And after confirming, the automatic action is on in those assistants

Scenario: Overview tells how to set them up
  Given sdd-skills was taken in before this feature and its automatic action was never set up
  When the developer looks at the overview
  Then nothing changes
  And the overview says "automatic actions not set up yet — update or repair to set them up"
```

### US-08 — Only the library's own, only developer-wide [P0]
**As a** developer, **I want** the library to touch only what it set up, **so that** my own automatic actions and project settings are safe.

```gherkin
Scenario: The developer's own automatic action is untouched
  Given the developer has their own automatic action in Claude Code
  When the library turns the sdd-skills automatic action on and later off in Claude Code
  Then the developer's own automatic action is exactly as before

Scenario: Project settings are never read or changed
  Given a project has its own automatic actions
  When the developer gives, updates, takes away or removes any skill
  Then the project's settings are unchanged

Scenario: Repair restores a deleted automatic action
  Given the developer deleted by hand the sdd-skills automatic action the library set up in Claude Code
  When the developer repairs
  Then the preview lists "will restore in Claude Code"
  And after confirming, it is on again

Scenario: Repair removes a leftover automatic action
  Given sdd-skills is no longer in the library but Claude Code still has the automatic action the library set up for it
  When the developer repairs
  Then the preview lists "will remove leftover in Claude Code"
  And after confirming, it is gone
```

---

## 4. Business Flow & Logic

- **Flow:** developer gives, updates, takes away, removes or repairs → the library works out, per assistant, which plugins should have their automatic actions present → compares with what it set up before → lists every turn on / change / turn off / will not run in the preview → developer confirms → skills and automatic actions change together.
- **Core Business Rules:**
  - **Where automatic actions come from:** the plugin's own description of its automatic actions, kept in the plugin's folder with its shared files. A plugin with none has nothing to set up.
  - **Present while given:** an assistant should have a plugin's automatic actions exactly when at least one of the plugin's library skills is given to it and the assistant does not run the plugin through its own installation.
  - **Each assistant its own way:** the same automatic action is set up in Claude Code, Antigravity and Codex in that assistant's own form, pointing at the plugin's folder in the library; the moments and tools the author named are translated to the assistant's equivalents. When an assistant has no equivalent moment, the action is "will not run" there, with the reason.
  - **Talking back:** when an automatic action reports a problem back to the assistant (for example "fix these items"), the assistant receives it, at the latest before its next reply, in every assistant that can receive it.
  - **Recognising its own:** the library remembers what it set up per assistant and plugin; anything else in an assistant's settings is the developer's.
  - **Hand edits:** an automatic action that no longer matches what the library set up counts as edited by hand; an update replaces it and the preview says so. The replaced version is not kept.
  - **Codex trust:** Codex holds back new or changed automatic actions until the developer trusts them inside Codex; the library reminds, never trusts on the developer's behalf.
  - **All or nothing:** if any skill change or automatic-action change cannot be made, every change of that action is undone.
- **Edge Cases:**
  - An assistant's developer-wide settings cannot be read → its automatic actions are reported as will not run; skills are still given; the settings stay untouched.
  - An assistant's developer-wide settings do not exist yet → they are created holding only the library's automatic actions.
  - Nobody to answer at the preview (run from a script) → same as for skills today: the change proceeds only when the developer asked to proceed without questions.
  - The developer's settings change between preview and confirmation → the change stops and nothing is changed.

---

## 5. UI/UX Design & Interaction

- **Prototype Link:** N/A — follows the existing preview, overview and interactive screen.
- **Key Interactions:**
  - Preview lines per assistant: "will turn on", "will change", "will change — your edit will be replaced", "will turn off", "will restore", "will remove leftover", "will not run: <reason>", "already runs <plugin> itself". Each names the moment and the command in plain words.
  - A Codex line adds "Codex runs it only after you trust it in Codex"; the final message repeats it.
  - Overview: per plugin and assistant, whether its automatic actions are on, will not run (with reason), or not set up yet.
  - The import screen no longer lists automatic actions under "not included"; tool-server settings and helper agents still are.

---

## 6. Non-Functional Requirements

- **Performance:** setting up automatic actions adds no noticeable time to give, update, take away, remove or repair.
- **Security:** nothing from a plugin is run while setting it up; every automatic action is shown before it is turned on; only the library's own entries are changed.
- **Compatibility:** Claude Code, Antigravity and Codex at their developer-wide settings, on macOS and Linux.
- **Analytics / Tracking:** N/A.

---

## 7. Dependencies & Risks

- **External Dependencies:** the developer-wide automatic-action settings of Claude Code, Antigravity and Codex, whose forms are owned by those products.
- **Known Risks:**
  - The assistants' forms may change; a form the library cannot read is reported, never overwritten.
  - Antigravity cannot take a problem report right after a tool runs; the report reaches the assistant before its next reply instead.
  - Codex tool names and Antigravity tool names for file edits must be confirmed against the products before release.

---

## 8. Appendix

- Requirements brief: `BRIEF.md` in this folder.
- Related: `.sdd/2026-11-30-plugin-grouped-library/` (plugin folders and shared files).
