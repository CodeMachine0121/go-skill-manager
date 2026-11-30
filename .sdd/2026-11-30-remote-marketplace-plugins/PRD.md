# Product Requirements Document (PRD) — Bundles Listed by a Catalogue

**Status:** Finalized
**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Developer (sole user and maintainer)

---

## 1. Background & Goal

- **Problem Statement:** A bundle catalogue (a "marketplace") lists assistant bundles, and many catalogues keep those bundles in other repositories. Today only bundles kept inside the catalogue's own repository are seen, so importing such a catalogue offers nothing, and the developer has to find and import each bundle's repository by hand — losing the link to the catalogue that tells them where each bundle lives now.
- **Expected Outcome:**
  - Importing any catalogue first offers its bundles, then the skills and slash commands of the chosen bundles, wherever each bundle lives.
  - A refresh brings every skill that came from a catalogue up to date from the place the catalogue names at that moment.
  - No catalogue import ever leaves the library half-changed without the developer knowing.
- **Out of Scope:**
  - Bundles kept anywhere other than a repository.
  - Following a catalogue listed inside another catalogue.
  - Signing in to private repositories.
  - Installing a bundle's automatic triggers, tool-server settings or helper agents.

---

## 2. User Personas

- **Primary Role:** Developer — the person at the keyboard who owns the computer and its assistants.
- **Usage Context:** In a terminal on their own computer, either typing single instructions (also from scripts, with no person to answer questions) or working in the interactive screen.

---

## 3. User Stories & Acceptance Criteria

Business rules that apply to every story (in addition to those of the skill-hub PRD, which still hold):

- **Every catalogue offers bundles first:** whether its bundles live inside its repository or elsewhere, the developer chooses bundles before skills.
- **Only chosen bundles are downloaded:** a bundle the developer did not choose is never downloaded.
- **Nothing is run:** content from a catalogue or a bundle is only read, never run.
- **No person at the keyboard:** a bundle choice not given up front means every bundle; a bundle that cannot be downloaded cancels the whole import.
- **All or nothing:** an import that is cancelled, or that fails part-way, leaves the library exactly as it was.

### US-01 — Choose bundles from a catalogue [P0]
**As a** developer, **I want** to choose which bundles of a catalogue I take before choosing skills, **so that** I only download and look through the bundles I care about.

```gherkin
Scenario: The developer chooses some of the listed bundles on the screen
  Given a catalogue lists the bundles "tdd", "review" and "docs"
  When the developer imports the catalogue on the interactive screen
  Then the bundles "tdd", "review" and "docs" are shown, each with its description
  And after the developer ticks "tdd" and "review", only "tdd" and "review" are downloaded
  And the skills and slash commands of "tdd" and "review" are offered for choosing

Scenario: A catalogue with one bundle still offers the bundle
  Given a catalogue lists only the bundle "tdd"
  When the developer imports the catalogue
  Then the bundle list is shown with "tdd" as the only bundle to choose

Scenario: Bundles named up front are taken without asking
  Given a catalogue lists the bundles "tdd", "review" and "docs"
  And the developer names the bundle "review" in the command
  When the developer imports the catalogue by typing a command
  Then the developer is not asked which bundles to take
  And only "review" is downloaded

Scenario: Without a choice up front the developer is asked, with every bundle ticked
  Given a catalogue lists the bundles "tdd", "review" and "docs"
  And the developer names no bundle
  And the developer can be asked
  When the developer imports the catalogue by typing a command
  Then the developer is asked which bundles to take
  And "tdd", "review" and "docs" are all ticked to begin with

Scenario: With nobody to ask every bundle is taken
  Given a catalogue lists the bundles "tdd", "review" and "docs"
  And the developer names no bundle
  And nobody can be asked
  When the developer imports the catalogue by typing a command
  Then "tdd", "review" and "docs" are all downloaded and offered

Scenario: A named bundle the catalogue does not list
  Given a catalogue lists the bundles "tdd" and "review"
  And the developer names the bundle "lint" in the command
  When the developer imports the catalogue
  Then nothing is downloaded and the library is unchanged
  And the developer is told "lint is not listed in the catalogue; it lists: tdd, review"

Scenario: The chosen bundles hold no skills
  Given the developer chooses the bundle "docs"
  And "docs" holds no skills and no slash commands
  When the developer imports the catalogue
  Then the library is unchanged
  And the developer is told "The chosen bundles hold no skills or slash commands"
```

### US-02 — Take skills from bundles that live elsewhere [P0]
**As a** developer, **I want** a catalogue's bundles to be offered wherever they live, **so that** one import gives me every bundle the catalogue lists.

```gherkin
Scenario: A bundle in a GitHub repository
  Given the catalogue says the bundle "tdd" lives in the GitHub repository "bob/tdd-plugin"
  And "bob/tdd-plugin" holds the skill "red-green" and automatic triggers
  When the developer chooses "tdd"
  Then "bob/tdd-plugin" is downloaded
  And the skill "red-green" is offered for choosing
  And the developer is told that automatic triggers are not taken

Scenario: A bundle in a repository on another site
  Given the catalogue says the bundle "review" lives in a repository on another site
  And that repository holds the skill "pr-review"
  When the developer chooses "review"
  Then that repository is downloaded
  And the skill "pr-review" is offered for choosing

Scenario: A bundle that is one folder within a repository
  Given the catalogue says the bundle "docs" is the folder "plugins/docs" of a repository
  And that repository holds the skill "write-docs" inside "plugins/docs" and the skill "other" outside it
  When the developer chooses "docs"
  Then only "write-docs" is offered for choosing

Scenario: A bundle fixed to a version
  Given the catalogue fixes the bundle "tdd" to the version "v1.2"
  And the skill "red-green" reads differently in "v1.2" and in the latest version
  When the developer chooses "tdd" and imports "red-green"
  Then the library holds "red-green" as it reads in "v1.2"

Scenario: Bundles inside and outside the catalogue's repository are offered together
  Given the catalogue lists the bundle "local" kept inside its own repository
  And the bundle "tdd" kept in another repository
  When the developer imports the catalogue
  Then "local" and "tdd" are listed together in one bundle list
  And the skills of both chosen bundles are offered together in one skill list

Scenario: A bundle that points back at the catalogue's own repository
  Given the catalogue in "CodeMachine0121/SDD-Skill" says the bundle "sdd-skills" lives in "CodeMachine0121/SDD-Skill"
  When the developer imports the catalogue
  Then "sdd-skills" is offered as a bundle inside the catalogue
  And "CodeMachine0121/SDD-Skill" is downloaded only once

Scenario: A chosen bundle that is itself another catalogue
  Given the catalogue says the bundle "suite" lives in the repository "carol/suite"
  And "carol/suite" is itself a bundle catalogue
  When the developer chooses "suite"
  Then nothing from "carol/suite" is offered
  And the developer is told "suite is another catalogue; import carol/suite on its own"

Scenario: A bundle kept somewhere other than a repository
  Given the catalogue says the bundle "lint" is kept in a package store, not a repository
  When the developer imports the catalogue
  Then "lint" is listed but cannot be chosen
  And "lint" is marked "not supported: not kept in a repository"
```

### US-03 — A bundle that cannot be downloaded [P0]
**As a** developer, **I want** to decide what happens when a chosen bundle cannot be downloaded, **so that** I never end up with half an import without knowing it.

```gherkin
Scenario: The developer is asked what to do
  Given the developer chose the bundles "tdd" and "review"
  And the repository of "review" cannot be reached
  And the developer can be asked
  When the developer imports the catalogue
  Then the developer is told "review could not be downloaded" together with the reason
  And the developer is asked to choose between skipping "review" and cancelling the import

Scenario: The developer skips the bundle
  Given the developer was asked about "review", which could not be downloaded
  When the developer chooses to skip "review"
  Then the skills chosen from "tdd" enter the library
  And the result says "review was skipped: it could not be downloaded"

Scenario: Nobody can be asked
  Given the developer chose the bundles "tdd" and "review"
  And the repository of "review" cannot be reached
  And nobody can be asked
  When the developer imports the catalogue
  Then the library is unchanged
  And the developer is told "Import cancelled: review could not be downloaded" together with the reason

Scenario: No chosen bundle can be downloaded
  Given the developer chose the bundles "tdd" and "review"
  And neither repository can be reached
  And the developer can be asked
  When the developer imports the catalogue
  Then the developer is not asked anything
  And the library is unchanged
  And the developer is told that "tdd" and "review" could not be downloaded, each with its reason
```

### US-04 — Same-name skills in different bundles [P1]
**As a** developer, **I want** same-name skills from different bundles handled like any name clash, **so that** no skill silently replaces another.

```gherkin
Scenario: Two chosen bundles hold a skill of the same name
  Given the bundles "tdd" and "review" both hold the skill "checklist"
  And the developer chose both bundles and both "checklist" skills
  When the developer imports the catalogue
  Then one "checklist" enters the library
  And the other "checklist" is not taken, as for any name already in the library
  And the developer is told "checklist: the library already holds a skill with this name; take it in under another name"

Scenario: Same-name slash commands do not clash
  Given the bundles "tdd" and "review" both have the slash command "go"
  When the developer imports both slash commands
  Then the library holds two generated skills, each named after its bundle and the command
  And they are "tdd--go" and "review--go"
```

### US-05 — Refresh skills that came from a catalogue [P0]
**As a** developer, **I want** a refresh to follow the catalogue as it is now, **so that** my skills stay current even when a bundle moves or is fixed to a version.

```gherkin
Scenario: The bundle's repository has new changes
  Given the skill "red-green" came from the bundle "tdd" of a catalogue
  And the repository of "tdd" has new changes to "red-green"
  And the developer did not edit "red-green"
  When the developer refreshes
  Then the library's "red-green" reads as it does in the repository now
  And the developer is told "red-green updated"

Scenario: Nothing changed
  Given the skill "red-green" came from the bundle "tdd" of a catalogue
  And neither the catalogue nor the repository of "tdd" changed since the import
  When the developer refreshes
  Then "red-green" is unchanged
  And the developer is told "red-green is up to date"

Scenario: The catalogue moved the bundle
  Given the skill "red-green" came from the bundle "tdd" of a catalogue
  And the catalogue now says "tdd" lives in the repository "dave/tdd"
  When the developer refreshes
  Then the library's "red-green" reads as it does in "dave/tdd"
  And the developer is told "tdd moved to dave/tdd"

Scenario: The catalogue fixed the bundle to another version, even an older one
  Given the skill "red-green" came from the bundle "tdd" of a catalogue, at the latest version
  And the catalogue now fixes "tdd" to the version "v1.0", older than the library's copy
  When the developer refreshes
  Then the library's "red-green" reads as it does in "v1.0"
  And the developer is told "tdd now follows v1.0 instead of the latest version"

Scenario: The bundle is no longer listed
  Given the skill "red-green" came from the bundle "tdd" of a catalogue
  And the catalogue no longer lists "tdd"
  When the developer refreshes
  Then the library's "red-green" is unchanged
  And the developer is told "red-green kept: tdd is no longer listed in the catalogue"

Scenario: The catalogue cannot be reached
  Given the skills "red-green" and "pr-review" came from bundles of one catalogue
  And the catalogue's repository cannot be reached
  When the developer refreshes
  Then "red-green" and "pr-review" are unchanged
  And the developer is told that the catalogue could not be reached, together with the reason

Scenario: One bundle's repository cannot be reached
  Given the skill "red-green" came from the bundle "tdd" and "pr-review" from the bundle "review" of one catalogue
  And the catalogue can be reached but the repository of "tdd" cannot
  And the repository of "review" has new changes to "pr-review"
  When the developer refreshes
  Then "red-green" is unchanged and the developer is told why
  And the library's "pr-review" reads as it does in the repository now

Scenario: The developer edited the skill and the bundle changed too
  Given the skill "red-green" came from the bundle "tdd" of a catalogue
  And the developer edited "red-green" in the library
  And the repository of "tdd" has new changes to "red-green"
  When the developer refreshes
  Then the developer chooses to overwrite, keep their version, or see the differences
  And without a choice the developer's version of "red-green" is kept
```

---

## 4. Business Flow & Logic

- **Flow:** see `DESIGN.md` §4.2 (GitHub import sequence and catalogue detection).

```mermaid
flowchart TD
    A[Developer imports a repository] --> B{Is it a bundle catalogue?}
    B -->|no| S[Offer its skills as today]
    B -->|yes| C[List bundles; places that are not repositories cannot be chosen]
    C --> D[Developer chooses bundles]
    D --> E[Download each chosen bundle that lives elsewhere]
    E -->|some cannot be downloaded| F{Can the developer be asked?}
    F -->|yes| G[Skip them or cancel]
    F -->|no| X[Cancel; library unchanged]
    E --> H[Offer skills and slash commands of the chosen bundles]
    G -->|skip| H
    H --> I[Developer chooses skills and assistants; preview; import]
```

- **Core Business Rules:**
  - *Where a bundle lives* is read from the catalogue: inside its own repository, a GitHub repository, a repository on any other site, or one folder of a repository; any of these may be fixed to a version. A bundle pointing at the catalogue's own repository counts as inside it.
  - *What a skill remembers:* a skill taken from a catalogue bundle remembers the catalogue and the bundle's name, as well as where the bundle lived when it was imported, so a refresh can find the bundle again even after it moves.
  - *Refreshing* reads the catalogue first. The bundle's current place decides where the skill is refreshed from; a bundle no longer listed is left alone. After that, the existing refresh rules apply unchanged (edit detection, keep / overwrite / see differences, missing upstream).
  - *Skipped bundles* are reported in the import result; skipping never changes what was chosen from the other bundles.
- **Edge Cases:**
  - Interrupted import (failure or the developer cancels): nothing has entered the library.
  - Two chosen bundles live in the same repository: that repository is downloaded once.
  - The catalogue lists the same bundle name twice: the first entry is used.
  - Network unavailable during refresh: each catalogue or bundle that cannot be reached is reported; nothing it covers changes.

---

## 5. UI/UX Design & Interaction

- **Prototype:** N/A — follows the existing import wizard on the interactive screen (Repository → Skills → Assistants → Review), with a "Bundles" step added between Repository and Skills when the repository is a catalogue.
- **Key Interactions:**
  - The bundle list shows each bundle's name, description and where it lives; a bundle that cannot be chosen is shown dimmed with the reason.
  - All bundles start ticked; space toggles one; enter continues.
  - While chosen bundles are being downloaded, the screen shows which bundle is being downloaded.
  - When a bundle cannot be downloaded, the screen asks "Skip <bundle>" or "Cancel import".
  - Empty state: when no bundle can be chosen, the screen says "This catalogue lists no bundle that can be imported" and offers only closing.

---

## 6. Non-Functional Requirements

- **Performance:** each chosen bundle's repository is downloaded at most once per import or refresh; unchosen bundles are never downloaded.
- **Security:** content from catalogues and bundles is only read, never run; downloads stay in the tool's own download area.
- **Compatibility:** catalogues in the formats Claude Code and Codex use as of November 2026.
- **Analytics / Tracking:** N/A.

---

## 7. Dependencies & Risks

- **External Dependencies:** every repository a chosen bundle lives in must be reachable through the developer's own repository access.
- **Known Risks:**
  - Catalogue formats differ between assistants and may change; places the tool does not understand must be listed as not supported rather than failing the import.
  - Older library skills imported from a catalogue before this work do not remember their catalogue; they keep refreshing from the repository they were imported from.
  - A catalogue with many bundles may take long to download when every bundle is taken unattended.

---

## 8. Appendix

- `.sdd/2026-11-30-remote-marketplace-plugins/BRIEF.md` — requirements brief.
- `.sdd/2026-11-28-skill-hub/PRD.md` — the skill-hub PRD whose rules still apply.
- `DESIGN.md` §4.2 — repository detection and import.
