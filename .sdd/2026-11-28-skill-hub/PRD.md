# Product Requirements Document (PRD) — Skill Hub

**Status:** Finalized
**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Developer (sole user and maintainer)

---

## 1. Background & Goal

- **Problem Statement:** A developer who works with Claude Code, Codex and Antigravity keeps separate copies of the same skills in each assistant. Copies drift apart, skills written for one assistant never reach the others, and there is no single view of which assistant has what.
- **Expected Outcome:**
  - Every managed skill exists exactly once, in the skill library in the home folder.
  - An edit to a library skill is seen by every assistant that uses it, with no extra step.
  - In one overview the developer can answer "which assistants have this skill?" for every skill.
  - A skill the developer already has, or one published on GitHub, can be made available to any assistant in a single action.
- **Out of Scope:**
  - Assistants other than Claude Code, Codex and Antigravity.
  - Translating hooks, tool-server settings or helper agents between assistants.
  - Per-project skill sets; switchable skill groups ("profiles").
  - Rewriting tool names that a skill mentions.
  - Running or checking any code a skill or repository contains.

---

## 2. User Personas

- **Primary Role:** Developer — the person at the keyboard who owns the computer and its assistants.
- **Usage Context:** In a terminal on their own computer, either typing single instructions (also from scripts, with no person to answer questions) or working in the interactive screen.

---

## 3. User Stories & Acceptance Criteria

Business rules that apply to every story:

- **Name rule:** a skill name is 1–64 characters of lowercase letters, digits and hyphens, does not start or end with a hyphen, and equals the skill's folder name. (A double hyphen is allowed so that skills made from slash commands can be named `<bundle>--<command>`.)
- **Readable everywhere:** a library skill states its name and its description, because Codex requires the name and all three assistants require the description.
- **Ownership:** the tool only removes or replaces connections it created itself. Anything else at a place it wants to use is left alone and reported.
- **Untouchable places:** files inside a project under version control or inside an assistant bundle are never moved or changed.
- **No person at the keyboard:** when a choice is needed and none was given up front, the tool takes the safe default (keep the developer's version, change nothing) and says so; it never deletes without an explicit yes.

### US-01 — Take in a skill an assistant already has [P0]
**As a** developer, **I want** to take a skill that one assistant already has into the library, **so that** the other assistants can use the same skill.

```gherkin
Scenario: A standalone skill is moved into the library
  Given Claude Code has "my-notes" as its own standalone folder
  When the developer takes in "my-notes"
  Then "my-notes" is in the library as an owned skill
  And Claude Code can still use "my-notes", now from the library

Scenario: A skill that already refers to a project folder is not moved
  Given "my-notes" in Claude Code refers to a project folder elsewhere
  When the developer takes in "my-notes"
  Then "my-notes" is in the library as a linked skill referring to that project folder
  And the project folder is unchanged
  And Claude Code can use "my-notes" from the library

Scenario: A skill inside a version-controlled project stays in the project
  Given "prd" is inside a project under version control
  When the developer takes in "prd"
  Then "prd" is in the library as a linked skill
  And the project is unchanged
  And an edit made to "prd" in the project is seen through the library immediately

Scenario: A skill installed with an assistant bundle is copied
  Given "review-pr" reached Claude Code as part of an assistant bundle
  When the developer takes in "review-pr"
  Then "review-pr" is in the library as an owned copy
  And the bundle is unchanged
  And Claude Code is not given a second "review-pr"

Scenario: The named skill does not exist
  Given no assistant has a skill called "missing"
  When the developer takes in "missing"
  Then nothing changes
  And the developer is told "No assistant has a skill named missing"

Scenario: Two assistants have different skills with the same name
  Given Claude Code and Codex each have their own different "commit"
  When the developer takes in "commit" by name
  Then the developer is asked to choose between the Claude Code "commit" and the Codex "commit"

Scenario: Picking from a list
  Given Claude Code has "my-notes" and Codex has "pdf", and neither is in the library
  When the developer asks to pick skills to take in
  Then "my-notes" is listed as from Claude Code and "pdf" as from Codex
  And only the skills the developer picks are taken in

Scenario: Taking in a folder on the computer
  Given a folder on the computer holds the skills "alpha" and "beta"
  When the developer takes in that folder
  Then "alpha" and "beta" are offered and the chosen ones are taken in by the same rules
```

### US-02 — Choose which assistants use a library skill [P0]
**As a** developer, **I want** to give a library skill to an assistant or take it away, **so that** each assistant has exactly the skills I want.

```gherkin
Scenario: Giving a skill to two assistants
  Given "clarify" is in the library and no assistant uses it
  When the developer gives "clarify" to Codex and Antigravity
  Then Codex and Antigravity can both use "clarify"
  And an edit to "clarify" in the library is seen by both

Scenario: Giving a skill an assistant already has from the library
  Given Codex already uses "clarify" from the library
  When the developer gives "clarify" to Codex
  Then nothing changes
  And the developer is told "clarify is already available to Codex"

Scenario: Taking a skill away from one assistant
  Given Codex and Claude Code use "clarify" from the library
  When the developer takes "clarify" away from Codex
  Then Codex can no longer use "clarify"
  And "clarify" stays in the library
  And Claude Code can still use "clarify"

Scenario: The assistant has its own unrelated skill with that name
  Given Codex has its own "clarify" that the tool did not create
  When the developer gives the library "clarify" to Codex
  Then Codex's own "clarify" is unchanged
  And the developer is told "Codex already has its own clarify; skipped"

Scenario: The original assistant keeps a skill that was taken in
  Given "clarify" was taken in from Claude Code
  When the developer takes it in without naming assistants
  Then Claude Code can still use "clarify"
  And the developer is asked whether Codex and Antigravity should also get it
```

### US-03 — Every library skill is readable by all three assistants [P0]
**As a** developer, **I want** every skill in the library to be usable by every assistant, **so that** sharing a skill never silently fails.

```gherkin
Scenario: A complete skill is taken in unchanged
  Given a standalone skill states its name and its description
  When it is taken in
  Then its content in the library is identical to the original

Scenario: A missing name is filled in
  Given a standalone skill "my-notes" states a description but no name
  When it is taken in
  Then the library skill states the name "my-notes"

Scenario: A missing description stops the skill
  Given a standalone skill states no description
  When it is taken in
  Then nothing changes
  And the developer is told to add a description to that skill first

Scenario: A project skill without a name is not given to Codex
  Given "prd" inside a version-controlled project states no name
  When "prd" is taken in and offered to Codex and Claude Code
  Then Claude Code can use "prd"
  And Codex is not given "prd"
  And the developer is told Codex needs a name stated in the project's copy of "prd"

Scenario: An invalid name is refused
  Given a skill named "My Notes"
  When it is taken in
  Then nothing changes
  And the developer is told names use lowercase letters, digits and hyphens

Scenario: Mentions of another assistant's tool names are only noted
  Given a skill mentions "Bash"
  When it is taken in
  Then its content is unchanged
  And the overview shows a note that it mentions Claude Code tool names
```

### US-04 — Two skills with the same name [P0]
**As a** developer, **I want** name clashes to be caught, **so that** one skill never replaces another by accident.

```gherkin
Scenario: A clashing skill is refused
  Given the library holds "commit"
  When the developer imports another skill called "commit"
  Then the library "commit" is unchanged
  And the developer is told "commit" already exists and can be taken in under another name

Scenario: Taking in under a different name
  Given the library holds "commit"
  When the developer imports the other "commit" under the name "commit-alt"
  Then the library holds both "commit" and "commit-alt"
  And "commit-alt" states the name "commit-alt"
```

### US-05 — Import skills from GitHub [P0]
**As a** developer, **I want** to import skills from a GitHub repository, **so that** I can use published skills in any assistant.

```gherkin
Scenario: Importing chosen skills from a skill collection
  Given repository "vercel-labs/agent-skills" holds six skills in its skills folder
  When the developer imports "vercel-labs/agent-skills" and picks two skills and Claude Code
  Then the two skills are in the library as owned skills
  And Claude Code can use both
  And the library remembers the repository and the version they came from

Scenario: A web address narrows the import to one branch and sub-folder
  Given a web address pointing to the "skills" sub-folder on branch "main" of a repository
  When the developer imports that address
  Then only skills inside that sub-folder of that branch are offered

Scenario: A repository that is itself one skill
  Given a repository whose top level is a single skill
  When the developer imports it
  Then exactly that one skill is offered

Scenario: A repository that is an assistant bundle
  Given a repository that is an assistant bundle with skills and slash commands
  When the developer imports it
  Then its skills and slash commands are offered
  And the developer is told which other parts of the bundle are not taken

Scenario: A repository with no skills
  Given a repository that holds no skills
  When the developer imports it
  Then the library is unchanged
  And the developer is told no skills were found and what was looked for
  And no downloaded copy is kept

Scenario: An unreachable repository
  Given a repository that does not exist or cannot be reached
  When the developer imports it
  Then the library is unchanged
  And the developer is told the repository could not be reached

Scenario: Importing without questions
  Given the developer names the skills "react-best-practices" and the assistants Claude Code and Antigravity up front and asks not to be prompted
  When the developer imports the repository
  Then exactly "react-best-practices" is taken in
  And exactly Claude Code and Antigravity can use it
  And no question is asked
```

### US-06 — Take in an assistant bundle [P1]
**As a** developer, **I want** to take in the skills and slash commands of an assistant bundle, **so that** bundle skills reach every assistant.

```gherkin
Scenario: Bundle skills in a version-controlled project are referenced
  Given a bundle on the computer, inside a version-controlled project, with nine skills
  When the developer takes in the bundle
  Then all nine skills are in the library as linked skills
  And the project is unchanged

Scenario: A slash command becomes a skill
  Given bundle "sdd-skills" has a slash command "review" described as "Review the current change"
  When the developer takes in the bundle
  Then the library holds a generated skill "sdd-skills--review" described as "Review the current change"

Scenario: A slash command that takes typed input
  Given the slash command "review" uses the text typed after it
  When it becomes a skill
  Then the skill's instructions say it acts on what the user wrote with the request

Scenario: Bundle parts that are not taken are reported
  Given the bundle also has hooks, tool-server settings and helper agents
  When the developer takes in the bundle
  Then none of those parts are taken
  And the developer is told "not included: hooks, tool-server settings, helper agents"
```

### US-07 — See the overview [P0]
**As a** developer, **I want** to see every skill against every assistant, **so that** I know what each assistant can use.

```gherkin
Scenario: A skill available everywhere
  Given "clarify" is in the library and used by all three assistants
  When the developer asks for the overview
  Then "clarify" is shown as available for Claude Code, Codex and Antigravity

Scenario: An assistant's own skill not in the library
  Given Codex has its own "pdf" and the library does not hold it
  When the developer asks for the overview
  Then "pdf" appears under "not in library" and is shown as Codex's own

Scenario: A broken connection
  Given Claude Code's connection to "old-helper" leads nowhere because the skill's folder was deleted
  When the developer asks for the overview
  Then "old-helper" is shown as broken for Claude Code

Scenario: A skill Codex cannot use
  Given the linked skill "prd" states no name
  When the developer asks for the overview
  Then "prd" is shown as unusable for Codex

Scenario: Only what one assistant is missing
  Given Codex lacks "commit" and "my-notes" but has "clarify"
  When the developer asks for the overview of what Codex is missing
  Then only "commit" and "my-notes" are shown

Scenario: Overview for another program
  Given the library holds "clarify"
  When the developer asks for the overview in machine-readable form
  Then the same skills, kinds and per-assistant states are produced in a structured form
```

### US-08 — Remove a skill from the library [P1]
**As a** developer, **I want** to remove a skill from the library, **so that** I can undo taking it in or discard it.

```gherkin
Scenario: Returning a skill to where it came from
  Given "my-notes" was taken in from Claude Code and is used by all three assistants
  When the developer removes "my-notes" and asks to return it
  Then no assistant uses "my-notes" from the library
  And Claude Code has "my-notes" as its own standalone folder again, with the same content

Scenario: Discarding an imported skill
  Given "react-best-practices" was imported from GitHub
  When the developer removes it and confirms
  Then no assistant can use "react-best-practices"
  And the library no longer holds it

Scenario: Removing a linked skill leaves the project alone
  Given "prd" is a linked skill referring to a project
  When the developer removes "prd"
  Then the library no longer holds "prd"
  And the project's "prd" is unchanged

Scenario: The original place is now taken
  Given something else now sits where "my-notes" originally was
  When the developer removes "my-notes" and asks to return it
  Then nothing changes
  And the developer is told the original place is occupied

Scenario: Removing without confirmation when nobody can answer
  Given "react-best-practices" is an owned skill
  When the developer removes it without confirming and without a person to answer
  Then nothing changes
  And the developer is told removal needs an explicit yes
```

### US-09 — Refresh skills imported from GitHub [P1]
**As a** developer, **I want** imported skills to follow their repository, **so that** I get improvements without losing my own edits.

```gherkin
Scenario: An unedited skill is updated
  Given the repository of "react-best-practices" has a newer version
  And the developer has not edited the library copy
  When the developer refreshes
  Then the library copy matches the newer version

Scenario: Nothing new
  Given the repository of "react-best-practices" has no newer version
  When the developer refreshes
  Then nothing changes
  And the developer is told "react-best-practices is up to date"

Scenario: The developer edited the library copy
  Given the developer edited the library copy of "react-best-practices"
  And its repository has a newer version
  When the developer refreshes and chooses to keep their version
  Then the library copy keeps the developer's edits

Scenario: Overwriting the developer's edits on request
  Given the developer edited the library copy of "react-best-practices"
  And its repository has a newer version
  When the developer refreshes and chooses to overwrite
  Then the library copy matches the newer version

Scenario: Edited copy with nobody to answer
  Given the developer edited the library copy of "react-best-practices"
  And its repository has a newer version
  When the developer refreshes without a person to answer
  Then the library copy keeps the developer's edits
  And the developer is told the skill was skipped because it has local edits

Scenario: The skill disappeared from the repository
  Given the repository no longer contains "react-best-practices"
  When the developer refreshes
  Then the library copy is kept
  And the developer is told it no longer exists in the repository
```

### US-10 — Repair and rebuild [P1]
**As a** developer, **I want** to repair the library, **so that** generated skills follow their commands and dead connections disappear.

```gherkin
Scenario: A generated skill follows its edited command
  Given the slash command behind "sdd-skills--review" was edited
  When the developer asks to repair
  Then "sdd-skills--review" reflects the edited command

Scenario: A dead tool-made connection is removed
  Given a connection the tool made leads to a library skill that no longer exists
  When the developer asks to repair
  Then that connection is removed
  And the developer is told which connection was removed

Scenario: Everything is consistent
  Given every connection and generated skill is up to date
  When the developer asks to repair
  Then nothing changes
  And the developer is told everything is in order
```

### US-11 — Safety [P0]
**As a** developer, **I want** every change to be previewable and reversible on failure, **so that** I never lose a skill.

```gherkin
Scenario: Preview changes nothing
  Given Claude Code has "my-notes" as a standalone folder
  When the developer previews taking in "my-notes"
  Then the developer sees: move "my-notes" into the library, connect Claude Code to it
  And nothing has changed

Scenario: A failed change is undone
  Given moving "my-notes" into the library succeeds
  And connecting Claude Code to it fails
  When the change runs
  Then "my-notes" is back in Claude Code exactly as before
  And the library does not hold "my-notes"
  And the developer is told which step failed

Scenario: Items the tool did not create are never touched
  Given Antigravity has its own "clarify" that the tool did not create
  When the developer gives, repairs, takes away or removes "clarify"
  Then Antigravity's own "clarify" is unchanged
```

### US-12 — Interactive screen [P2]
**As a** developer, **I want** an interactive screen of the overview, **so that** I can manage skills without remembering instructions.

```gherkin
Scenario: The screen opens by default
  Given the developer starts the tool with no instructions
  When it starts
  Then the overview is shown as an interactive screen

Scenario: Toggling gives a skill to an assistant
  Given the cursor is on "clarify" in the Codex column and Codex does not have it
  When the developer toggles
  Then Codex can use "clarify"
  And the screen shows "clarify" as available for Codex

Scenario: Taking in from the screen
  Given the cursor is on "my-notes" under "not in library"
  When the developer chooses to take it in
  Then "my-notes" is taken in by the US-01 rules
  And it moves to the library section of the screen

Scenario: An assistant's own skill cannot be toggled off
  Given the cursor is on Codex's own "pdf"
  When the developer toggles
  Then Codex's "pdf" is unchanged
  And the developer is told it must be taken in first

Scenario: Filtering by name
  Given the library holds "clarify", "commit" and "prd"
  When the developer types "c"
  Then only "clarify" and "commit" are shown
```

---

## 4. Business Flow & Logic

- **Flow:** see `DESIGN.md` §1 (library and connections) and §4.2 (GitHub import sequence).
- **Core Business Rules:**
  - *How a skill is taken in* depends only on where it is: a standalone folder in an assistant → moved (owned); something that already refers elsewhere → linked to the final place; inside a version-controlled project → linked; installed with an assistant bundle → copied (owned); from GitHub → copied (owned); from a slash command → generated.
  - *Who keeps a skill:* after taking in, the assistant it came from keeps access, except when the skill came from a bundle that already gives it to that assistant.
  - *Refreshing* compares the library copy with what was originally imported; a difference means the developer edited it.
  - *Repair* rebuilds a generated skill when its slash command differs from what it was built from.
- **Edge Cases:**
  - Interrupted change (failure or the developer stops it): every step already done is undone, in reverse order.
  - The library or an assistant folder does not exist yet: it is created when first needed.
  - Network unavailable during import or refresh: nothing changes, and the developer is told.
  - A record of the library exists but a skill folder is missing: shown as broken; repair offers to forget it.

---

## 5. UI/UX Design & Interaction

- **Prototype:** `docs/skillmgr-overview.html` (terminal mock-ups of the overview, import and screen).
- **Key Interactions:**
  - Overview marks: available `✓`, assistant's own `●`, absent `·`, unusable `⚠`, broken `✗`.
  - Every change shows a preview and asks for confirmation; the developer can approve everything up front.
  - Interactive screen: arrow keys move between skills and assistant columns; space toggles; enter takes in; `/` filters; `g` imports from GitHub; `q` quits.
  - Empty state: "The library is empty. Take in a skill or import one from GitHub."
  - Loading state: while downloading a repository, the screen shows that the download is in progress.

---

## 6. Non-Functional Requirements

- **Performance:** the overview of 200 skills appears in under one second.
- **Security:** content from repositories and skills is only read, never run; the tool changes nothing outside the library and the three assistants' skill places, except a folder the developer explicitly takes in, which is only read.
- **Compatibility:** macOS and Linux. Claude Code, Codex and Antigravity as of November 2026.
- **Analytics / Tracking:** N/A.

---

## 7. Dependencies & Risks

- **External Dependencies:** GitHub (or any reachable git host) for imports and refreshes; the developer's git installation.
- **Known Risks:**
  - ~~Antigravity's handling of skills that live elsewhere is undocumented; how Antigravity is pointed at the library must be verified.~~ — Verified 2026-12-02: Antigravity discovers and loads skills connected to the library.
  - Moving a skill out of an assistant is destructive if it fails half-way; every move must be undoable.
  - Assistants may change where they look for skills; the places must be configurable.

---

## 8. Appendix

- `DESIGN.md` v3 — product design.
- `docs/skillmgr-overview.html` — overview page.
- `.sdd/2026-11-28-skill-hub/BRIEF.md` — requirements brief.
