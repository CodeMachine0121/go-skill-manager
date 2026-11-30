# Plugin Page: See and Manage a Plugin as a Whole — Requirements Brief

## Goal
The library keeps a plugin's skills together, but the developer can still only act on them one skill at a time: to remove a plugin they must find and remove each of its skills, and to give a plugin to another assistant they must give each skill. The developer wants to see the library's plugins as plugins — what each holds, where it came from, which assistants have it and how its automatic actions stand — and to remove it, give it to or take it from an assistant, or update it, in one confirmed step, on the interactive screen and on the command line.

## Requirements
- **See the plugins**
  - On the interactive screen, a key opens a plugin card listing every plugin the library holds skills from.
  - Each plugin shows its name, where it came from, its skills, how many of them each assistant has, and how its automatic actions stand.
  - Skills taken in before plugin folders existed, still held alone, are listed under the plugin they came from and marked as held alone.
  - With no plugin at all, the card says so and how to import one.
- **Remove a plugin**
  - Removing a plugin removes all of its skills in one preview and one confirmation: every assistant loses them, the plugin folder and its automatic actions go.
  - A skill linked in from a project folder only leaves the library; its folder stays.
  - Skills held alone that came from the plugin are removed with it.
- **Give a plugin to an assistant, or take it away**
  - Giving a plugin to an assistant gives it every skill of the plugin it does not have yet, with the plugin's automatic actions, in one preview.
  - Skills the assistant already has from the library are left as they are; a skill the assistant has its own copy of is skipped with the reason, as for a single skill.
  - Taking a plugin away from an assistant takes every one of its skills away from that assistant; the skills stay in the library.
  - When there is nothing to change, the developer is told so.
- **Update a plugin from its card**
  - Updating from the plugin card opens the usual update view with only that plugin chosen; edited skills are kept by default as today.
  - A plugin that cannot be updated from a repository says why.
- **Command line**
  - Removing, giving and taking away accept a plugin instead of a skill, with the same preview, confirmation and "no questions" options as for a skill.
  - A plugin name the library does not know is refused with a clear message; naming a skill and a plugin at once is refused.

## Examples (Specification by Example)
Each example lists **only** the data that affects the behavior — nothing more.

### Rule: The plugin card lists every plugin the library holds skills from
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | The library holds clarify and prd from sdd-skills, and setup from tools | The developer opens the plugin card | It lists sdd-skills and tools, each with where it came from, its skills, how many each assistant has, and its automatic-action state |
| 2 (boundary) | review was taken in from team/kit before plugin folders and is held alone | The developer opens the plugin card | team/kit is listed with review, marked held alone |
| 3 (boundary) | The library holds no skill from any plugin | The developer opens the plugin card | It says there are no plugins and that one can be imported with the import key |
| 4 (boundary) | The plugin card is open | The developer closes it | The skill matrix is back; nothing changed |

### Rule: Removing a plugin removes all of its skills in one confirmed step
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | sdd-skills has clarify and prd, given to Claude Code, its automatic action on | The developer removes sdd-skills and confirms | The preview lists deleting clarify and prd, their connections, turning off the automatic action and deleting the plugin folder; afterwards all of that is done |
| 2 (boundary) | Same | The developer cancels at the preview | Nothing changes |
| 3 (exception) | prd of sdd-skills is linked in from a project folder | The developer removes sdd-skills | prd leaves the library; the project folder stays |
| 4 (boundary) | team/kit has only review, held alone | The developer removes team/kit | review is deleted |
| 5 (happy) | — | On the command line, the developer removes plugin sdd-skills | One question "Remove the 2 skills of sdd-skills?"; with the no-questions option nothing is asked; with the preview option nothing changes |
| 6 (exception) | No plugin is called ghost | On the command line, the developer removes plugin ghost | Refused: "ghost is not a plugin in the library"; nothing changes |
| 7 (exception) | — | The developer names a skill and a plugin at once | Refused: name a skill or a plugin, not both |

### Rule: Giving a plugin to an assistant, or taking it away, acts on all of its skills
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | Neither clarify nor prd of sdd-skills is given to Codex | The developer gives sdd-skills to Codex | The preview lists both skills and Codex's automatic action with its trust reminder; afterwards both are usable in Codex |
| 2 (boundary) | clarify is already given to Codex, prd is not | The developer gives sdd-skills to Codex | Only prd is added |
| 3 (boundary) | Both are already given to Codex | The developer gives sdd-skills to Codex | The developer is told there is nothing to change |
| 4 (exception) | Codex has its own skill called prd | The developer gives sdd-skills to Codex | clarify is given; prd is skipped with the reason |
| 5 (happy) | Both are given to Claude Code | The developer takes sdd-skills away from Claude Code | Both connections go and Claude Code's automatic action is turned off; both stay in the library |
| 6 (happy) | — | On the command line, the developer gives or takes away plugin sdd-skills for chosen assistants | Same outcome as on the card |

### Rule: Updating from the plugin card updates only that plugin
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | sdd-skills has a newer version | The developer updates from its card | The update view opens with only sdd-skills chosen; edited skills are kept by default |
| 2 (boundary) | sdd-skills is up to date | The developer updates from its card | The developer is told sdd-skills is up to date |
| 3 (exception) | sdd-skills' repository cannot be reached | The developer updates from its card | The developer is told it cannot be reached; nothing changes |
| 4 (exception) | tools was taken in from a plugin an assistant installed, not from a repository | The developer updates from its card | The developer is told this plugin cannot be updated from here, and why |

## Out of Scope
- Updating a single plugin from the command line (the screen only, this time).
- Returning a whole plugin's skills to the assistants they came from (removal deletes).
- Editing a plugin's contents.

## Open Decisions
Items the PRD author should resolve:
- The exact layout of the plugin card and the keys inside it.
- How a plugin is named on the command line when two plugins share a name.

## Context / Background
- The developer asked how to open a plugin page to remove skills by plugin; there was none. Choices made: delete all on removal; the card offers list, remove, give / take away and update; opened with a key as a card like the update card; command line gets a plugin option on remove, link and unlink; skills held alone are listed under the plugin they came from.
- Jev sized this as medium (0.91). Stages: clarify → prd → architecture → implement (code-first) → improve-codebase → contract. Documents are written here; implementation and review run in separate agents.
