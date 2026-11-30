# Bundles Listed by a Catalogue — Requirements Brief

## Goal
Some repositories are a **bundle catalogue** (a "marketplace"): a list of assistant bundles ("plugins") whose contents live in other repositories. Today the developer cannot import skills from such a catalogue, because only bundles kept inside the catalogue's own repository are seen. The developer wants to import any catalogue the same way: first choose which bundles they want, then choose which of those bundles' skills and slash commands enter the library — wherever each bundle lives. Later, refreshing those skills must follow the catalogue as it is at that moment and bring each skill up to date from the place the catalogue now names.

## Requirements
- When importing any catalogue, first show its bundles (name and description) and let the developer choose which ones to take; only the chosen bundles are downloaded, then the developer chooses skills and slash commands from them.
- When typing a command instead of using the interactive screen, the developer can name the bundles up front; otherwise they are asked, with every bundle ticked; when nobody can be asked, every bundle is taken.
- A bundle may live in a GitHub repository, in a repository on any other site (including one the developer's company runs itself), or in one folder within a repository; when the catalogue fixes a bundle to a particular version, that version is used.
- A bundle that points back at the catalogue's own repository is treated as part of it and is not downloaded a second time.
- A bundle kept somewhere other than a repository is listed but cannot be chosen, and is marked as not supported.
- A chosen bundle that is itself another catalogue is not followed; the developer is told to import that catalogue on its own.
- When a chosen bundle cannot be downloaded, the developer is told which one and why, and chooses between skipping it and cancelling the whole import; when nobody can be asked, the whole import is cancelled; when no chosen bundle can be downloaded, the import is cancelled without asking.
- Two chosen bundles holding a skill of the same name follow the existing same-name rule: the first enters, the second is not taken and the developer is told to take it in under another name.
- Refreshing skills that came from a catalogue first reads the catalogue as it is now: a bundle that moved is refreshed from its new place, a bundle fixed to a version is brought to that version, and a bundle no longer listed keeps its library copy; the developer is told about each of these.
- Refreshing never stops to ask when a catalogue or a bundle cannot be reached; it reports it and carries on with the rest. The existing rule for skills the developer edited still applies.
- Existing principles still hold: nothing a repository contains is ever run; only skills and slash commands are taken from a bundle, and the other parts are listed as not taken; every change can be previewed first and is undone if it fails.

## Examples (Specification by Example)
Each example lists **only** the data that affects the behavior — nothing more.

### Rule: Choosing bundles from a catalogue (every catalogue)
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | A catalogue lists three bundles: "tdd", "review", "docs" | The developer imports it on the interactive screen | The three bundles are shown with their descriptions; the developer ticks "tdd" and "review"; only those two are downloaded, and the developer then chooses skills from them |
| 2 (boundary) | A catalogue lists one bundle | The developer imports it | The bundle list is still shown, with one bundle to choose |
| 3 (happy) | The developer names bundle "review" in the command | The developer imports the catalogue by typing a command | Nobody is asked; only "review" is downloaded |
| 4 (happy) | No bundle named; the developer can be asked | The developer imports by typing a command | The developer is asked which bundles to take, every bundle ticked |
| 5 (boundary) | No bundle named; nobody can be asked | The developer imports by typing a command | Every bundle is taken |
| 6 (exception) | The developer names bundle "lint", which the catalogue does not list | The developer imports by typing a command | Nothing is added; the developer is told "lint" is not listed and which bundles are |
| 7 (exception) | The chosen bundles hold no skills and no slash commands | The developer imports | Nothing is added; the developer is told the chosen bundles hold no skills |

### Rule: Bundles that live elsewhere
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | Bundle "tdd" lives in GitHub repository "bob/tdd-plugin" | The developer chooses "tdd" | That repository is downloaded; its skills and slash commands are offered; parts not taken (such as automatic triggers) are listed |
| 2 (happy) | Bundle "review" lives in a repository on another site | The developer chooses "review" | It is downloaded and offered the same way |
| 3 (boundary) | Bundle "docs" is one folder within a repository | The developer chooses "docs" | Only that folder is considered |
| 4 (boundary) | The catalogue fixes a bundle to a particular version | The developer chooses it | That version is what is offered |
| 5 (boundary) | One catalogue lists some bundles inside its own repository and some elsewhere | The developer imports it | All of them are listed and chosen together; the developer sees no difference |
| 6 (boundary) | A bundle points back at the catalogue's own repository | The developer imports the catalogue | It is treated as a bundle inside the catalogue; nothing is downloaded a second time |
| 7 (exception) | A chosen bundle's repository is itself another catalogue | The developer chooses it | It is not followed; the developer is told it is a catalogue to import on its own |
| 8 (exception) | A bundle is kept somewhere other than a repository | The developer imports the catalogue | It is listed but cannot be chosen, marked as not supported |

### Rule: A bundle that cannot be downloaded
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (exception) | "tdd" and "review" chosen; "review" cannot be reached; the developer can be asked | The developer imports | The developer is told "review" could not be downloaded and why, and chooses between skipping "review" and cancelling the whole import |
| 2 (exception) | As above, and the developer chooses to skip | — | Only "tdd" is imported; the result notes that "review" was skipped |
| 3 (exception) | As above, but nobody can be asked (the developer said not to ask, or nobody is at the screen) | The developer imports | Nothing is added; the bundles that could not be downloaded are listed with the reason |
| 4 (boundary) | No chosen bundle can be downloaded; the developer can be asked | The developer imports | Nobody is asked; nothing is added, and the reasons are given |

### Rule: Same-name skills in different bundles
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (exception) | Bundles "tdd" and "review" both hold skill "checklist"; both chosen | The developer imports | The first enters as usual; the second is not taken and the developer is told to take it in under another name, as with any name already in the library |
| 2 (boundary) | Both bundles have slash command "go" | The developer imports | No clash: each is named after its bundle: "tdd--go" and "review--go" |

### Rule: Refreshing skills that came from a catalogue (the catalogue is read first, every time)
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | "tdd"'s repository has new changes; the developer did not edit the skill | The developer refreshes | The skill is updated |
| 2 (boundary) | Neither the catalogue nor "tdd"'s repository changed | The developer refreshes | Nothing changes; the developer is told it is up to date |
| 3 (happy) | The catalogue now places "tdd" in a different repository | The developer refreshes | The skill is refreshed from the new place; the developer is told "tdd" moved |
| 4 (boundary) | The catalogue now fixes "tdd" to a version | The developer refreshes | The skill is brought to that version, even when it is older than the library copy |
| 5 (exception) | "tdd" is no longer in the catalogue | The developer refreshes | The library copy is kept; the developer is told "tdd" is no longer listed |
| 6 (exception) | The catalogue's repository cannot be reached | The developer refreshes | Skills from that catalogue are left as they are; the developer is told it could not be reached |
| 7 (exception) | The catalogue can be reached but "tdd"'s repository cannot | The developer refreshes | "tdd"'s skills are left as they are, with the reason; the others are refreshed |
| 8 (exception) | The developer edited the skill and "tdd"'s repository changed too | The developer refreshes | As today: the developer chooses to overwrite, keep their version, or see the differences; without a choice their version is kept |

## Out of Scope
- Bundles kept anywhere other than a repository.
- Following a catalogue listed inside another catalogue.
- Signing in to private repositories; one that cannot be downloaded follows the "cannot be downloaded" rule.
- Installing a bundle's automatic triggers, tool-server settings or helper agents.

## Open Decisions
Items the PRD author should resolve:
- How the developer names bundles in a command, and what the bundle list shows for each bundle.
- How a refresh words and presents "moved to a new place" and "no longer listed".
- Whether to warn the developer when the catalogue fixes a bundle to a version older than the library copy (Refresh rule, example 4).

## Context / Background
- Before this work a catalogue was only followed for bundles kept inside its own repository; a catalogue whose bundles all lived elsewhere used to hide even the skills kept beside it. That detection fault was fixed separately; this brief covers actually taking skills from bundles that live elsewhere.
- The product design already states that a catalogue first lists its bundles for the developer to choose; the current screen skips that step and lists skills directly. This work brings every catalogue in line with the design.
- Decisions confirmed by the developer: bundles in any repository are supported; bundles are chosen before skills, for every catalogue; an undownloadable bundle is asked about, and cancels the import when nobody can be asked; same-name skills follow the existing rule; refresh follows the catalogue as it is now; choosing bundles by typing a command mirrors how skills are chosen today.
- Stages (Jev sized this as large, 0.44; the developer accepted its recommendation): clarify → prd → architecture → implement (code-first) → improve-codebase → contract.
