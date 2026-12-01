# Product Requirements Document (PRD) — Plugin Page: See and Manage a Plugin as a Whole

**Status:** Finalized
**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Developer (sole user and maintainer)

---

## 1. Background & Goal

- **Problem Statement:** The library keeps a plugin's skills together in its plugin folder, yet every action works skill by skill. Removing a plugin means finding and removing each of its skills; giving a plugin to another assistant means giving each skill. There is no view of the library's plugins at all, so the developer cannot see at a glance what a plugin holds, where it came from, which assistants have it and how its automatic actions stand.
- **Expected Outcome:**
  - One key on the interactive screen opens a plugin card that lists every plugin the library holds skills from, including skills held alone that came from a plugin.
  - From the card, a plugin is removed, given to an assistant, taken from an assistant, or updated, each in one preview and one confirmation.
  - On the command line, remove, link and unlink accept a plugin instead of a skill.
- **Out of Scope:**
  - Updating a single plugin from the command line.
  - Returning a whole plugin's skills to the assistants they came from.
  - Editing a plugin's contents.

---

## 2. User Personas

- **Primary Role:** Developer — the person at the keyboard who owns the computer and its assistants.
- **Usage Context:** In a terminal on their own computer, on the interactive screen or typing commands; sometimes from scripts with nobody to answer questions.

---

## 3. User Stories & Acceptance Criteria

Business rules that apply to every story (in addition to those of the earlier PRDs, which still hold):

- **A plugin in the library:** the skills that came from one plugin (a catalogue plugin, a plain repository, or a plugin an assistant installed), whether kept in its plugin folder or held alone, including skills made from its slash commands.
- **One step:** every plugin action is one preview and one confirmation, all or nothing, exactly as a skill action is.
- **Automatic actions follow:** giving, taking away and removing a plugin set its automatic actions up or turn them off as already specified.

### US-01 — See the library's plugins [P0]
**As a** developer, **I want** a card listing the library's plugins, **so that** I see what each holds and how it stands without reading skill by skill.

```gherkin
Scenario: Plugins are listed with what they hold and how they stand
  Given the library holds clarify and prd from sdd-skills and setup from tools
  When the developer opens the plugin card
  Then the card lists sdd-skills and tools
  And each shows where it came from, its skills, how many of them each assistant has, and its automatic-action state

Scenario: Skills held alone are listed under the plugin they came from
  Given review was taken in from team/kit before plugin folders and is held alone
  When the developer opens the plugin card
  Then team/kit is listed with review, marked "held alone"

Scenario: No plugins
  Given the library holds no skill from any plugin
  When the developer opens the plugin card
  Then the card says "No plugins in the library — press g to import one"

Scenario: Closing the card changes nothing
  Given the plugin card is open
  When the developer closes it
  Then the skill matrix is shown again
  And nothing in the library or any assistant changed
```

### US-02 — Remove a plugin [P0]
**As a** developer, **I want** to remove a plugin in one step, **so that** I do not hunt down each of its skills.

```gherkin
Scenario: Remove a plugin and everything it set up
  Given sdd-skills has clarify and prd, both given to Claude Code, with its automatic action on
  When the developer removes sdd-skills and confirms
  Then the preview listed deleting clarify and prd, removing their connections, turning off the automatic action and deleting the plugin folder
  And afterwards clarify and prd are not in the library, Claude Code has neither, its sdd-skills automatic action is off, and the sdd-skills folder is gone

Scenario: Cancelling the removal changes nothing
  Given sdd-skills has clarify and prd
  When the developer removes sdd-skills and cancels at the preview
  Then clarify and prd are still in the library and still given as before

Scenario: A linked skill only leaves the library
  Given prd of sdd-skills is linked in from a project folder
  When the developer removes sdd-skills and confirms
  Then prd is not in the library
  And the project folder of prd still exists with its files

Scenario: Skills held alone go with their plugin
  Given team/kit has only review, held alone
  When the developer removes team/kit and confirms
  Then review is not in the library

Scenario: Remove a plugin from the command line
  Given sdd-skills has clarify and prd
  When the developer runs the remove command for plugin sdd-skills
  Then the developer is asked once "Remove the 2 skills of sdd-skills from the library and from every assistant?"
  And with the no-questions option nothing is asked and the plugin is removed
  And with the preview option the changes are listed and nothing changes

Scenario: Unknown plugin is refused
  Given no plugin in the library is called ghost
  When the developer runs the remove command for plugin ghost
  Then the removal is refused with "ghost is not a plugin in the library"
  And nothing changes

Scenario: Naming a skill and a plugin at once is refused
  When the developer runs the remove command naming skill clarify and plugin sdd-skills
  Then the command fails with "name a skill or a plugin, not both"
  And nothing changes
```

### US-03 — Give a plugin to an assistant or take it away [P0]
**As a** developer, **I want** to give or take a whole plugin per assistant, **so that** an assistant has all of a plugin or none of it in one step.

```gherkin
Scenario: Give a plugin to an assistant
  Given neither clarify nor prd of sdd-skills is given to Codex
  When the developer gives sdd-skills to Codex and confirms
  Then the preview listed connecting clarify and prd to Codex and turning on the sdd-skills automatic action in Codex with the reminder to trust it in Codex
  And afterwards Codex has clarify and prd

Scenario: Only missing skills are given
  Given clarify of sdd-skills is given to Codex and prd is not
  When the developer gives sdd-skills to Codex and confirms
  Then only prd is connected
  And clarify's connection is unchanged

Scenario: Nothing to give
  Given clarify and prd of sdd-skills are both given to Codex
  When the developer gives sdd-skills to Codex
  Then the developer is told "Codex already has every skill of sdd-skills"
  And nothing changes

Scenario: A skill the assistant has its own copy of is skipped
  Given Codex has its own skill called prd
  When the developer gives sdd-skills to Codex and confirms
  Then clarify is connected to Codex
  And prd is skipped with the reason that Codex has its own prd

Scenario: Take a plugin away from an assistant
  Given clarify and prd of sdd-skills are given to Claude Code with its automatic action on
  When the developer takes sdd-skills away from Claude Code and confirms
  Then Claude Code has neither clarify nor prd and its sdd-skills automatic action is off
  And clarify and prd are still in the library

Scenario: Give a plugin from the command line
  Given neither clarify nor prd of sdd-skills is given to Codex
  When the developer runs the link command for plugin sdd-skills with Codex and confirms
  Then Codex has clarify and prd

Scenario: Take a plugin away from the command line
  Given clarify and prd of sdd-skills are given to Claude Code
  When the developer runs the unlink command for plugin sdd-skills with Claude Code and confirms
  Then Claude Code has neither clarify nor prd
  And clarify and prd are still in the library
```

### US-04 — Update a plugin from its card [P1]
**As a** developer, **I want** to update one plugin from its card, **so that** I do not pick it out of every update source.

```gherkin
Scenario: Update opens with only this plugin chosen
  Given sdd-skills has a newer version
  When the developer updates sdd-skills from the plugin card
  Then the update view opens with sdd-skills chosen and no other source chosen
  And edited skills are kept by default

Scenario: Up to date
  Given sdd-skills is up to date
  When the developer updates sdd-skills from the plugin card
  Then the developer is told "sdd-skills is up to date"

Scenario: Source cannot be reached
  Given the repository of sdd-skills cannot be reached
  When the developer updates sdd-skills from the plugin card
  Then the developer is told "sdd-skills cannot be reached"
  And nothing changes

Scenario: A plugin installed by an assistant cannot be updated here
  Given tools was taken in from a plugin an assistant installed
  When the developer updates tools from the plugin card
  Then the developer is told "tools came from a plugin an assistant installed; update it in that assistant"
```

---

## 4. Business Flow & Logic

- **Flow:** open the plugin card → choose a plugin (and, for give / take away, an assistant) → choose an action → preview → confirm or cancel → the card shows the plugin as it now stands.
- **Core Business Rules:**
  - **Which plugin a skill belongs to:** a skill kept in a plugin folder belongs to that folder's plugin; a skill held alone belongs to the plugin or repository it came from; a skill made from a slash command belongs to the plugin the command came from. Skills taken in from an assistant or a folder that is no plugin belong to no plugin and are not listed.
  - **Plugin name on the command line:** the plugin folder's name, or for skills held alone the plugin's name; when two plugins share a name the command fails and lists them with where each came from.
  - **Give:** connects every skill of the plugin the assistant does not have from the library; skips skills the assistant has its own copy of, with the reason; tells the developer when there is nothing to give.
  - **Take away:** removes every connection of the plugin's skills to that assistant; tells the developer when the assistant has none.
  - **Remove:** deletes every skill of the plugin as a single skill removal would (a linked skill only leaves the library), plus the plugin folder and its automatic actions.
  - **Update:** only plugins that came from a repository or catalogue can be updated from the card.
- **Edge Cases:**
  - A step fails part-way → every change of that action is undone.
  - Nobody to answer on the command line without the no-questions option → nothing is removed and the message says how to proceed, as for a skill.

---

## 5. UI/UX Design & Interaction

- **Prototype Link:** N/A — a centred card over the matrix, like the update card.
- **Key Interactions:**
  - `p` opens the plugin card; `esc` closes it.
  - In the card: `↑↓` choose a plugin; `←→` choose an assistant; `space` gives the plugin to the chosen assistant, or takes it away when the assistant already has all of it; `d` removes the plugin; `U` updates it.
  - Each row: plugin name, where it came from, "held alone" when it applies, skills, per-assistant counts (for example 2/2, 0/2), automatic-action state per assistant.
  - Every action shows the usual plan dialog before anything changes; after it, the card shows the plugin as it now stands, or the status line says what happened.
  - The help card lists `p`.

---

## 6. Non-Functional Requirements

- **Performance:** opening the plugin card adds no noticeable delay over opening the screen.
- **Security:** nothing from a plugin is run; every change can be previewed first. Giving or taking away on the command line (`link` / `unlink --plugin`) names the assistant explicitly and counts as the developer's consent; `--dry-run` shows the plan. (Amended 2026-12-01.)
- **Compatibility:** macOS and Linux, as the rest of the tool.
- **Analytics / Tracking:** N/A.

---

## 7. Dependencies & Risks

- **External Dependencies:** none beyond the existing update and automatic-action features.
- **Known Risks:** removing a plugin deletes several owned skills at once; the single preview must make every deletion visible.

---

## 8. Appendix

- Requirements brief: `BRIEF.md` in this folder.
- Related: `.sdd/2026-11-30-plugin-grouped-library/`, `.sdd/2026-11-30-tui-plugin-update/`, `.sdd/2026-11-30-plugin-hooks/`.
