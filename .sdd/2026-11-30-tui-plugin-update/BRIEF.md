# Updating Plugins from the Interactive Screen — Requirements Brief

## Goal
Skills imported from repositories can only be refreshed by typing a command today, one skill or everything at once. The developer thinks of these skills in groups — "the sdd-skills plugin", "the vercel-labs/agent-skills repository" — and wants to refresh them group by group from the interactive screen. Pressing capital U opens a list of these groups with what is known about each (a newer version exists, up to date, still checking, cannot be reached, no longer listed). The screen checks for newer versions on its own when it opens, so the developer sees at a glance that something can be updated. The developer ticks the groups to update, sees what would change, and confirms; skills the developer edited in the library are kept unless the developer ticks them to be replaced.

## Requirements
- Group every skill imported from a repository into an updatable item: each plugin listed by a bundle catalogue (a "marketplace") is one item; any other repository is one item. Skills made from a plugin's slash commands belong to that plugin's item. Skills taken in from an assistant or a folder on the computer are not listed.
- When the screen opens, and whenever the developer reloads it, check in the background whether each item has a newer version. The status line says how many items have a newer version; the list marks each item: newer version (including a plugin the catalogue moved), up to date, checking, cannot be reached (with the reason), no longer listed.
- Pressing capital U opens the list. Items can be ticked several at a time; items with a newer version start ticked; "all" and "none" shortcuts work as in the import card. An item no longer listed cannot be ticked.
- Before anything changes, the developer sees what would happen to each skill of the ticked items, and confirms; after confirming, the marks and the status line follow the new state. Ticking nothing, or stepping back, changes nothing.
- A skill the developer edited in the library whose item has a newer version is marked in that view and kept by default; the developer can tick it to be replaced, and can see which of its files differ.
- Existing principles still hold: nothing a repository contains is ever run; every change is shown before it is made and is undone if it fails.

## Examples (Specification by Example)
Each example lists **only** the data that affects the behavior — nothing more.

### Rule: What appears in the list of updatable items
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | The library holds 9 skills from plugin "sdd-skills", listed by the catalogue CodeMachine0121/SDD-Skill | The developer presses U | The list shows one item "sdd-skills", with 9 skills, from CodeMachine0121/SDD-Skill |
| 2 (happy) | The library holds 2 skills imported from the repository vercel-labs/agent-skills, which is not a catalogue | The developer presses U | The list shows one item "vercel-labs/agent-skills" with 2 skills |
| 3 (boundary) | Two plugins, "tdd" and "review", were imported from the same catalogue | The developer presses U | They are two items, each naming the same catalogue |
| 4 (boundary) | The skill "sdd-skills--review" was made from a slash command of "sdd-skills" | The developer presses U | It is counted in the "sdd-skills" item, not listed on its own |
| 5 (exception) | Skills taken in from an assistant or linked from a folder on the computer | The developer presses U | They are not in the list |
| 6 (exception) | No skill in the library came from a repository | The developer presses U | No list opens; the status line says there is nothing imported from a repository to update |

### Rule: Checking for newer versions in the background
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | "sdd-skills" has a newer version; "vercel-labs/agent-skills" does not | The screen opens and the check finishes | The status line says 1 item has a newer version and U updates it; in the list "sdd-skills" is marked "newer version" and the other "up to date" |
| 2 (boundary) | Every item is up to date | The check finishes | The status line says nothing about updates; every item is marked "up to date" |
| 3 (boundary) | The check has not finished for "sdd-skills" | The developer presses U | The list opens; "sdd-skills" is marked "checking" and its mark changes when the check finishes; it can be ticked meanwhile |
| 4 (exception) | The repository of one item cannot be reached | The check finishes | That item is marked "cannot be reached" with the reason; the others are marked as usual; the status line shows no error for it |
| 5 (exception) | The catalogue no longer lists "tdd" | The check finishes | "tdd" is marked "no longer listed" and cannot be ticked; its skills stay in the library |
| 6 (boundary) | The catalogue moved "tdd" to dave/tdd | The check finishes | "tdd" is marked "newer version (moved to dave/tdd)" |
| 7 (happy) | "sdd-skills" was just updated | — | Its "newer version" mark disappears and the status line count goes down |
| 8 (boundary) | — | The developer reloads the screen | The check runs again in the background |

### Rule: Choosing items, seeing the changes, confirming
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | "sdd-skills" has a newer version | The developer presses U, then continues | "sdd-skills" starts ticked; the developer sees each of its 9 skills with what would happen (updated / up to date) |
| 2 (happy) | The changes are shown | The developer confirms | The skills are updated; every assistant sees the new version; the marks disappear |
| 3 (boundary) | Two items are ticked | The developer continues | One view shows the changes of both; one confirmation applies them |
| 4 (boundary) | An item that is up to date is ticked | The developer continues | The view says nothing would change; confirming changes nothing |
| 5 (exception) | No item is ticked | The developer continues | The card says to choose at least one item |
| 6 (exception) | The changes are shown | The developer steps back | Nothing changes; the list is shown again |
| 7 (happy) | — | The developer chooses all / none | Every item that can be ticked is ticked / none is; "no longer listed" items are never ticked |

### Rule: Skills the developer edited in the library
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | The developer edited "implement" from "sdd-skills", and "sdd-skills" has a newer version | The changes are shown | "implement" is marked "you edited it" and starts unticked (the developer's version is kept); the other skills are updated as usual |
| 2 (happy) | As above | The developer ticks "implement" and confirms | "implement" is replaced by the repository's newer version |
| 3 (boundary) | As above | The developer asks to see the differences of "implement" | The files that differ are listed |
| 4 (boundary) | The developer edited "implement", and "sdd-skills" has no newer version | The changes are shown | "implement" is not among the skills to update; the developer's version stays |

## Out of Scope
- Changing how the update command behaves when typed.
- Adding skills a repository gained since the import (that remains an import).
- Updating on a schedule or without the developer confirming.

## Open Decisions
Items the PRD author should resolve:
- Layout of the card and the wording and colours of each mark.
- Whether the background check looks at several items at once, and how long it waits before marking an item "cannot be reached".

## Context / Background
- The update command already refreshes one skill or every imported skill, keeps the developer's edits unless told to overwrite, and follows a catalogue that moved a plugin or fixed it to another version. This work brings that to the interactive screen, grouped by plugin or repository.
- Decisions confirmed by the developer: capital U opens the list (lowercase u stays "take away from every assistant"); the unit is the plugin or, for other repositories, the whole repository; the list is a card like the import card; the check runs in the background when the screen opens; the status line and the list show newer versions, the skill matrix is not marked; several items can be ticked, newer ones start ticked; edited skills are chosen in the view of the changes, kept by default.
- Sizing could not be run (the sizing helper was unavailable). Stages, as for the previous feature: clarify → prd → architecture → implement (code-first) → improve-codebase → contract.
