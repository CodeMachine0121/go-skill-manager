# Product Requirements Document (PRD) — Skills Kept Together with Their Plugin

**Status:** Finalized
**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Developer (sole user and maintainer)

---

## 1. Background & Goal

- **Problem Statement:** Skill authors put helper scripts in a shared folder of their plugin and have a skill's own scripts reach out to it, counting on the plugin's layout. The library holds every skill alone, one folder per name, so those shared files are left behind and the skill breaks the first time an assistant runs its script — with nothing in the preview, the overview or the update saying so. The developer's own library shows it: the skills contract, clarify and implement imported from CodeMachine0121/SDD-Skill cannot find their shared helper.
- **Expected Outcome:**
  - A skill imported from a plugin whose scripts reach the plugin's shared files works in the library exactly as it does in the plugin.
  - When a skill's script reaches for a file that even its kept plugin does not have, the developer is told which file before and after the import.
  - Skills already held alone can be moved into their plugin's folder with one confirmed command, keeping the developer's edits.
- **Out of Scope:**
  - Skills an assistant holds itself, skills in a folder on the computer, and skills made from a plugin's slash commands keep their current place.
  - Paths mentioned in a skill's instructions or documents, and references between skills, are not checked.
  - Importing or updating does not move skills already held alone; only the regroup command does.
  - Shared files, including a plugin's hooks and slash commands, are only kept, never run.

---

## 2. User Personas

- **Primary Role:** Developer — the person at the keyboard who owns the computer and its assistants.
- **Usage Context:** In a terminal on their own computer, typing commands or on the interactive screen; sometimes from scripts with nobody to answer questions.

---

## 3. User Stories & Acceptance Criteria

Business rules that apply to every story (in addition to those of the earlier PRDs, which still hold):

- **Plugin folder:** every library skill that came from a plugin — a catalogue plugin, a plain repository, or a plugin an assistant installed — is kept in its plugin's folder in the library, at the same place inside it as in the plugin.
- **What a plugin folder holds:** the skills the developer chose from that plugin, and the plugin's shared files — every file of the plugin that belongs to no skill. Skills not chosen are not kept.
- **Assistants see names only:** an assistant sees a skill under its library name, wherever its files are kept.
- **Read, never run:** the tool reads a skill's scripts to find the files they reach for; it never runs them, nor any shared file.

### US-01 — Keep skills with their plugin [P0]
**As a** developer, **I want** skills from a plugin kept together with the plugin's shared files, laid out as in the plugin, **so that** their scripts keep finding what they need.

```gherkin
Scenario: Skills from a catalogue plugin are kept in the plugin's folder with its shared files
  Given the plugin "sdd-skills" holds 9 skills and a shared "scripts" folder with the helper "jev_client.py"
  When the developer imports "clarify" and "prd" from it
  Then the library's "sdd-skills" folder holds "clarify", "prd" and "scripts/jev_client.py", each at the same place as in the plugin
  And Claude Code sees a skill named "clarify"
  And the helper that "clarify"'s script reaches for is found

Scenario: Skills not chosen are not kept
  Given the plugin "sdd-skills" holds 9 skills
  When the developer imports "clarify" and "prd" from it
  Then none of the other 7 skills is in the library's "sdd-skills" folder
  And the overview lists only "clarify" and "prd" from it

Scenario: A plain repository is kept in a folder named after the repository
  Given the repository "vercel-labs/agent-skills" is not a catalogue
  When the developer imports 2 of its skills
  Then the library's "agent-skills" folder holds those 2 skills, each at the same place as in the repository

Scenario: A skill from a plugin an assistant installed is kept in the plugin's folder
  Given Claude Code installed the plugin "tdd", which holds the skill "red-green" and a shared "scripts" folder
  When the developer takes in "red-green"
  Then the library's "tdd" folder holds "red-green" and the shared "scripts" folder, at the same places as in the plugin
  And the installed plugin is unchanged

Scenario: Later skills of the same plugin join its folder
  Given the library's "sdd-skills" folder holds "clarify"
  When the developer imports "contract" from the same plugin
  Then "contract" is added to the same "sdd-skills" folder
  And the shared files are kept once

Scenario: Skills not from a plugin keep their current place
  Given Claude Code holds its own skill "my-notes"
  When the developer takes in "my-notes"
  Then "my-notes" is kept on its own in the library, as before

Scenario: Two plugins with a skill of the same name
  Given the library holds "review" from the plugin "tdd"
  When the developer imports the skill "review" from the plugin "sdd-skills"
  Then the new skill is refused with a hint to import it under another name, as for any skill whose name is taken
  # Amended 2026-12-01: a taken name is refused with a hint (--as), never asked about, so scripts get the same result.

Scenario: A renamed skill keeps its place in the plugin
  Given the library holds "review" from the plugin "tdd"
  When the developer imports "review" from the plugin "sdd-skills" under the name "sdd-review"
  Then assistants see a skill named "sdd-review"
  And its files are at the same place in the library's "sdd-skills" folder as "review" is in the plugin
```

### US-02 — Name the plugin folder [P0]
**As a** developer, **I want** a plugin folder named after its plugin and never mixed with another source, **so that** I can tell where each skill came from.

```gherkin
Scenario: A folder name taken by another source needs another name
  Given the library's "tools" folder holds skills from alice's plugin "tools"
  When the developer imports skills from bob's plugin "tools" at a terminal
  Then the developer is asked for another folder name
  And after answering "tools-bob" the skills are kept in the library's "tools-bob" folder

Scenario: Nobody to ask about a taken folder name
  Given the library's "tools" folder holds skills from alice's plugin "tools"
  When bob's plugin "tools" is imported from a script, with nobody to answer
  Then nothing changes
  And the message says the folder name "tools" is taken and names the option that gives another

Scenario: The same source is not a clash
  Given the library's "tools" folder holds skills from alice's plugin "tools"
  When the developer imports more skills from alice's plugin "tools"
  Then they join the library's "tools" folder without a question

Scenario: A folder name taken by a skill held alone needs another name
  Given the library holds the skill "tools" on its own
  When the developer imports skills from the plugin "tools" at a terminal
  Then the developer is asked for another folder name
```

### US-03 — Know about files a skill will not find [P1]
**As a** developer, **I want** to be told when a skill's script reaches for a file its plugin does not have, **so that** I know the skill will fail before an assistant runs it.

```gherkin
Scenario: A script reaching a shared file of its plugin is fine
  Given the script of "clarify" reaches for "scripts/jev_client.py" of its plugin
  And the plugin has that file
  When the developer imports "clarify"
  Then no file is reported missing

Scenario: A script reaching outside its plugin is reported, not blocked
  Given the plugin "tdd" lives in the folder "plugins/tdd" of its repository
  And the script of "red-green" reaches for "scripts/helper.py" at the top of the repository, outside the plugin
  When the developer imports "red-green"
  Then the preview says "red-green" will not find "scripts/helper.py"
  And "red-green" is imported
  And the overview and the interactive screen mark "red-green" as missing a file

Scenario: Instructions are not checked
  Given the instructions of "architecture" mention a document of the skill "improve-codebase"
  When the developer imports "architecture" without "improve-codebase"
  Then no file is reported missing

Scenario: A script using only its own folder is fine
  Given the script of "prd" reaches only for files in the folder of "prd"
  When the developer imports "prd"
  Then no file is reported missing
```

### US-04 — Update and remove skill by skill [P0]
**As a** developer, **I want** shared files to follow their plugin when I update or remove its skills, **so that** they stay current and leave with the last skill.

```gherkin
Scenario: An update brings the shared files up to date
  Given the library's "sdd-skills" folder holds "clarify"
  And upstream changed the shared "scripts/jev_client.py"
  When the developer updates "sdd-skills"
  Then the preview lists "scripts/jev_client.py" as a shared file that will be updated
  And after confirming, the library's copy matches upstream

Scenario: A shared file that only became runnable counts as changed
  Given upstream made the shared "scripts/run.sh" runnable without changing its content
  When the developer updates its plugin
  Then the preview lists "scripts/run.sh" as a shared file that will be updated
  And after confirming, the library's copy is runnable

Scenario: An edited skill of a plugin is kept by default
  Given the developer edited the instructions of "clarify" in the library's "sdd-skills" folder
  And upstream changed them too
  When the developer updates "sdd-skills"
  Then "clarify" is shown as "you edited it · kept" and is unchanged unless the developer chooses to replace it

Scenario: An edited shared file is kept by default
  Given the developer edited the library's "scripts/jev_client.py" in the "sdd-skills" folder
  And upstream changed it too
  When the developer updates "sdd-skills"
  Then "scripts/jev_client.py" is shown as "you edited it · kept" and is unchanged unless the developer chooses to replace it

Scenario: Removing one skill leaves the shared files for the others
  Given the library's "sdd-skills" folder holds "clarify" and "prd"
  When the developer removes "clarify"
  Then "clarify" and every assistant's connection to it are gone
  And "prd" and the shared files are still in the "sdd-skills" folder

Scenario: Removing the last skill removes the plugin's folder
  Given the library's "sdd-skills" folder holds only "prd"
  When the developer removes "prd"
  Then the library has no "sdd-skills" folder, shared files included
```

### US-05 — Move skills already held alone [P1]
**As a** developer, **I want** one command that moves skills I imported earlier into their plugin's folder, **so that** they get their shared files without importing them again.

```gherkin
Scenario: A skill held alone is moved into its plugin's folder
  Given "clarify" was imported from the plugin "sdd-skills" and is held alone in the library
  When the developer runs regroup and confirms the preview
  Then "clarify" is in the library's "sdd-skills" folder with the plugin's shared files
  And every assistant that had "clarify" still has it

Scenario: Regroup shows the plan and changes nothing without confirming
  Given "clarify" was imported from the plugin "sdd-skills" and is held alone
  When the developer runs regroup and declines
  Then the preview listed "clarify" moving into "sdd-skills"
  And nothing changed

Scenario: Edits are kept when moving
  Given the developer edited "clarify", held alone in the library
  When the developer runs regroup and confirms
  Then "clarify" in the "sdd-skills" folder still holds the developer's edits

Scenario: Skills not from a plugin are left alone
  Given "search" was taken in from Claude Code's own skills
  When the developer runs regroup
  Then "search" is not in the preview and is unchanged

Scenario: A skill whose source cannot be reached stays where it is
  Given "clarify" and "agent-docs" are held alone
  And the repository "clarify" came from can no longer be reached
  When the developer runs regroup and confirms
  Then "clarify" stays where it was and the result says its source could not be reached
  And "agent-docs" is moved into its plugin's folder
```

---

## 4. Business Flow & Logic

```mermaid
flowchart TD
    I[Import or take in a skill from a plugin] --> F{Plugin folder name free or same source?}
    F -->|taken by another| Q[Ask for another name / stop when nobody can answer]
    F -->|yes| K[Keep chosen skills and shared files, laid out as in the plugin]
    K --> R[Read the skill's scripts: files they reach for]
    R -->|not in the kept plugin| W[Report the missing file; import anyway]
    R -->|all found| D[Done]
    W --> D
    G[regroup] --> P[Preview skills held alone that came from a plugin]
    P -->|confirm| M[Move each into its plugin's folder, keep edits]
    M -->|source unreachable| S[Skip with reason]
```

- **Core Business Rules:**
  - *Plugin folder name:* the plugin's name for a catalogue plugin or an installed plugin; the repository's name for a plain repository. A name already used in the library — by another source's folder or by a skill held alone — needs another name.
  - *Same source:* a folder is the same source when its skills came from the same plugin of the same catalogue, or the same repository and branch or tag, or the same installed plugin.
  - *Shared files:* every file of the plugin outside every skill folder of the plugin, wherever it sits in the plugin.
  - *Missing file:* a file a skill's script reaches for that is neither in the skill's own folder nor among the kept plugin's files.
  - *Edited:* a skill or a shared file whose library copy differs from what was last brought in; a change of whether a file may be run counts.
  - *Removal:* removing a skill removes only that skill; the plugin folder goes with its last skill.
- **Edge Cases:**
  - An import, update, removal or regroup fails part-way: every step already done is undone.
  - A plugin gains a shared file upstream: the update brings it in. A shared file removed upstream is removed, unless the developer edited it.
  - regroup on a library with nothing held alone from a plugin: the result says there is nothing to move and nothing changes.

---

## 5. UI/UX Design & Interaction

- **Prototype:** N/A — reuses the existing preview, overview and update screens.
- **Key Interactions:**
  - Import preview: a line per skill missing a file — "red-green will not find scripts/helper.py".
  - Overview and interactive screen: a skill missing a file carries a mark and the file in its details.
  - Update preview: shared files are listed under their plugin, with the same "will be updated" / "you edited it · kept" wording as skills.
  - regroup: a command like the others that change the library — preview first, `--dry-run`, `--yes` to skip the question; from a script without `--yes` it changes nothing and says so.
  - Folder name question: asked at a terminal or on the screen like the existing same-name question; an option gives the name when nobody can answer.

---

## 6. Non-Functional Requirements

- **Performance:** importing and updating take no noticeably longer than before; finding the files a script reaches for reads only the skill's own scripts.
- **Security:** content from repositories and plugins is only read, never run. Files outside the library are never changed; an installed plugin is copied, never moved.
- **Compatibility:** macOS and Linux, as the rest of the tool. The plugin's layout is kept exactly, including whether each file may be run.
- **Analytics / Tracking:** N/A.

---

## 7. Dependencies & Risks

- **External Dependencies:** regroup needs each skill's source repository to be reachable to bring in the shared files.
- **Known Risks:**
  - A script that builds the path it reaches for in a way that cannot be read without running it is not detected; the skill may still miss a file without a report.
  - Plugins with large shared folders take that space once per plugin in the library.
  - Skills imported before the tool recorded their plugin can only be grouped by their repository.

---

## 8. Appendix

- `.sdd/2026-11-30-plugin-grouped-library/BRIEF.md` — requirements brief.
- Earlier PRDs: `.sdd/2026-11-28-skill-hub/`, `.sdd/2026-11-30-remote-marketplace-plugins/`, `.sdd/2026-11-30-tui-plugin-update/`.
