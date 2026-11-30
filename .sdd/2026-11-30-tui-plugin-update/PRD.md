# Product Requirements Document (PRD) — Updating Plugins from the Interactive Screen

**Status:** Finalized
**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Developer (sole user and maintainer)

---

## 1. Background & Goal

- **Problem Statement:** Skills imported from repositories can only be refreshed by typing a command, either one skill or everything at once. The developer thinks of them as update sources — "the sdd-skills plugin", "vercel-labs/agent-skills" — and has no way to see from the interactive screen that one of them has a newer version, nor to update one source without updating everything.
- **Expected Outcome:**
  - On opening the screen, the developer can tell within the time the check takes, without typing anything, how many update sources have a newer version.
  - The developer updates one or several update sources from the screen in one confirmation, seeing every change first.
  - No skill the developer edited is replaced without the developer ticking it.
- **Out of Scope:**
  - Changing how the update command behaves when typed, except one shared rule: a skill whose content did not change upstream is reported as up to date and left untouched, whether the update is typed or made from the screen (accepted after the contract check).
  - Adding skills a repository gained since the import (that remains an import).
  - Updating on a schedule or without the developer confirming.

---

## 2. User Personas

- **Primary Role:** Developer — the person at the keyboard who owns the computer and its assistants.
- **Usage Context:** In a terminal on their own computer, in the interactive screen; usually online, sometimes with a slow or missing network.

---

## 3. User Stories & Acceptance Criteria

Business rules that apply to every story (in addition to those of the earlier PRDs, which still hold):

- **Update source:** every library skill imported from a repository belongs to exactly one update source — the catalogue plugin it came through, or otherwise the repository it was imported from. Skills made from a plugin's slash commands belong to that plugin.
- **Checking changes nothing:** the update check only finds out what an update would do.
- **Nothing without confirming:** the library changes only after the developer confirms what is shown.
- **Edited skills are kept by default:** a skill the developer edited is replaced only when the developer ticks it.

### US-01 — See the update sources [P0]
**As a** developer, **I want** pressing U to list my update sources, **so that** I can update a whole plugin or repository instead of single skills.

```gherkin
Scenario: A catalogue plugin is one update source
  Given the library holds 9 skills from the plugin "sdd-skills" listed by the catalogue "CodeMachine0121/SDD-Skill"
  When the developer presses U
  Then the update list shows one source "sdd-skills" with "9 skills" from "CodeMachine0121/SDD-Skill"

Scenario: Another repository is one update source
  Given the library holds 2 skills imported from the repository "vercel-labs/agent-skills", which is not a catalogue
  When the developer presses U
  Then the update list shows one source "vercel-labs/agent-skills" with "2 skills"

Scenario: Two plugins of one catalogue are two update sources
  Given the plugins "tdd" and "review" were imported from the catalogue "alice/market"
  When the developer presses U
  Then the update list shows the sources "tdd" and "review", each from "alice/market"

Scenario: A skill made from a slash command belongs to its plugin
  Given the library holds "prd" and the skill "sdd-skills--review" made from a slash command, both from the plugin "sdd-skills"
  When the developer presses U
  Then the update list shows one source "sdd-skills" with "2 skills"
  And "sdd-skills--review" is not listed as a source of its own

Scenario: Skills not imported from a repository are not listed
  Given the library holds "my-notes" taken in from Claude Code and "prd" linked from a folder on the computer
  And the library holds "red-green" from the plugin "tdd"
  When the developer presses U
  Then the update list shows only the source "tdd"

Scenario: Nothing to update
  Given no library skill was imported from a repository
  When the developer presses U
  Then no update list opens
  And the status line says "Nothing imported from a repository to update"
```

### US-02 — Know about newer versions without asking [P0]
**As a** developer, **I want** the screen to check for newer versions by itself, **so that** I notice updates without remembering to look.

```gherkin
Scenario: One source has a newer version
  Given the repository of "sdd-skills" has new changes and "vercel-labs/agent-skills" has none
  When the screen opens and the update check finishes
  Then the status line says "1 update available · press U"
  And in the update list "sdd-skills" is marked "update available" and "vercel-labs/agent-skills" "up to date"

Scenario: Everything is up to date
  Given no update source has new changes
  When the update check finishes
  Then the status line says nothing about updates
  And every source in the update list is marked "up to date"

Scenario: The list opens before the check finishes
  Given the update check of "sdd-skills" has not finished
  When the developer presses U
  Then the update list opens with "sdd-skills" marked "checking…"
  And "sdd-skills" can be ticked
  And its mark changes to the check's outcome when the check finishes

Scenario: A repository cannot be reached
  Given the repository of "vercel-labs/agent-skills" cannot be reached
  When the update check finishes
  Then "vercel-labs/agent-skills" is marked "unreachable" with the reason
  And the other sources are marked by their own outcome
  And the status line shows no error

Scenario: A plugin is no longer listed
  Given the catalogue of "tdd" no longer lists it
  When the update check finishes
  Then "tdd" is marked "no longer listed" and cannot be ticked
  And the library's skills from "tdd" are unchanged

Scenario: A plugin was moved
  Given the catalogue now places "tdd" in "dave/tdd"
  When the update check finishes
  Then "tdd" is marked "update available (moved to dave/tdd)"

Scenario: The marks follow an update
  Given "sdd-skills" and "tdd" were marked "update available"
  When the developer updates "sdd-skills"
  Then "sdd-skills" is marked "up to date"
  And the status line says "1 update available · press U"

Scenario: Reloading checks again
  Given the update check finished
  When the developer reloads the screen
  Then every source is marked "checking…" until a new update check finishes
```

### US-03 — Choose sources, see the changes, confirm [P0]
**As a** developer, **I want** to tick sources and see what would change before anything changes, **so that** an update never surprises me.

```gherkin
Scenario: Sources with a newer version start ticked
  Given "sdd-skills" is marked "update available" and "vercel-labs/agent-skills" "up to date"
  When the developer presses U
  Then "sdd-skills" is ticked and "vercel-labs/agent-skills" is not

Scenario: The changes are shown before anything changes
  Given "sdd-skills" is ticked and its repository changed "prd" only
  When the developer continues
  Then the changes view lists "prd" as "will be updated" and the other 8 skills of "sdd-skills" as "up to date"
  And the library is unchanged

Scenario: Confirming applies the update
  Given the changes view lists "prd" as "will be updated"
  When the developer confirms
  Then the library's "prd" reads as it does in the repository now
  And every assistant that has "prd" sees the new version
  And the status line says "Updated: prd"

Scenario: Two sources in one confirmation
  Given "sdd-skills" and "tdd" are ticked and both have new changes
  When the developer continues and confirms
  Then the changes view lists the skills of both sources
  And both sources are updated by that one confirmation

Scenario: A source that is up to date
  Given only "vercel-labs/agent-skills" is ticked and it is up to date
  When the developer continues
  Then the changes view says "Nothing would change"
  And confirming leaves the library unchanged

Scenario: Nothing ticked
  Given no source is ticked
  When the developer continues
  Then the card says "Choose at least one"

Scenario: Stepping back from the changes
  Given the changes view is shown
  When the developer steps back
  Then the library is unchanged
  And the update list is shown again with the same ticks

Scenario: All and none
  Given "tdd" is marked "no longer listed"
  When the developer chooses all
  Then every source except "tdd" is ticked
  And when the developer chooses none, no source is ticked
```

### US-04 — Keep or replace skills I edited [P0]
**As a** developer, **I want** my edited skills kept unless I say otherwise, **so that** updating a plugin never silently throws my work away.

```gherkin
Scenario: An edited skill is kept by default
  Given the developer edited "implement" from "sdd-skills"
  And the repository of "sdd-skills" changed "implement" and "prd"
  When the changes view is shown
  Then "implement" is marked "you edited it · kept" and is not ticked
  And "prd" is listed as "will be updated"
  And after confirming, the library's "implement" is still the developer's version and "prd" is updated

Scenario: The developer chooses to replace an edited skill
  Given the changes view marks "implement" "you edited it · kept"
  When the developer ticks "implement" and confirms
  Then the library's "implement" reads as it does in the repository now

Scenario: Seeing the differences of an edited skill
  Given the changes view marks "implement" "you edited it · kept"
  And the developer's version differs from the repository's in "SKILL.md"
  When the developer asks to see the differences of "implement"
  Then the card shows "Files that differ: SKILL.md"

Scenario: An edited skill with no newer version
  Given the developer edited "implement" from "sdd-skills"
  And the repository of "sdd-skills" changed only "prd"
  When the changes view is shown
  Then "implement" is listed as "up to date" and cannot be ticked
  And after confirming, the library's "implement" is still the developer's version
```

---

## 4. Business Flow & Logic

```mermaid
flowchart TD
    O[Screen opens or reloads] --> C[Update check of every source in the background]
    C --> S[Status line: N updates available · press U]
    U[Developer presses U] --> L[Update list: sources with marks; newer ones ticked]
    L -->|continue| V[Changes view: each skill will be updated / up to date / you edited it · kept]
    V -->|tick edited skills, confirm| A[Apply; marks and status line follow]
    V -->|step back| L
    L -->|close| X[Nothing changes]
```

- **Core Business Rules:**
  - *Grouping:* an update source is a catalogue plugin (catalogue + plugin name) or, for any other import, the repository and its branch or tag.
  - *Marks:* "update available" when any of the source's skills would change or the catalogue moved the plugin or fixed it to another version; "up to date" when none would; "unreachable" when the catalogue or repository cannot be downloaded; "no longer listed" when the catalogue dropped the plugin; "checking…" until the check is done.
  - *Edited skills:* a skill whose library copy differs from what was last imported is "edited"; when its source has a newer version of it, it is kept unless ticked.
  - The update reuses the existing refresh rules: missing-upstream skills are kept, catalogue moves are followed.
- **Edge Cases:**
  - The developer closes the card while the changes are being worked out: nothing changes.
  - An update fails part-way: every step already done is undone; the status line shows the failure.
  - The repository changes again between the check and the confirmation: the update applies what the repository holds at confirmation time.
  - The screen is closed while the check runs: the check is abandoned; nothing changes.

---

## 5. UI/UX Design & Interaction

- **Prototype:** N/A — a card in the style of the import card.
- **Key Interactions:**
  - `U` (capital) opens the update list; lowercase `u` stays "unlink everywhere".
  - Update list: one row per source — tick box, name, skill count, from where, mark. `space` ticks, `a` all, `n` none, `enter` shows the changes, `esc` closes.
  - Changes view: one row per skill of the ticked sources; edited skills have a tick box (`space`), `d` shows the files that differ, `enter` or `y` confirms, `esc` goes back to the list.
  - Status line after the check: "N update(s) available · press U" when N > 0.
  - Help (`?`) lists `U  update plugins`.
  - Loading state: while the changes are worked out, the card shows "Checking what would change…".

---

## 6. Non-Functional Requirements

- **Performance:** opening the screen is not slower than before: the overview appears without waiting for the update check.
- **Security:** content from repositories is only read, never run; the update check changes nothing in the library or the assistants' folders.
- **Compatibility:** macOS and Linux terminals, as the rest of the screen.
- **Analytics / Tracking:** N/A.

---

## 7. Dependencies & Risks

- **External Dependencies:** every repository and catalogue an update source names must be reachable through the developer's own repository access.
- **Known Risks:**
  - Checking many sources downloads each of them on every opening; with many sources or a slow network the marks take a while to appear (they never block the screen).
  - Skills imported before catalogue support do not record their catalogue; they are grouped by their repository.

---

## 8. Appendix

- `.sdd/2026-11-30-tui-plugin-update/BRIEF.md` — requirements brief.
- `.sdd/2026-11-30-remote-marketplace-plugins/PRD.md` — catalogue import and refresh rules this builds on.
- `.sdd/2026-11-28-skill-hub/PRD.md` — the interactive screen and refresh rules.
