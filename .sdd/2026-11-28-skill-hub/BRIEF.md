# Skill Hub — Requirements Brief

## Goal
A developer who uses three AI coding assistants — Claude Code, Codex and Antigravity — wants every skill they own to exist exactly once, in a single personal **skill library** in their home folder, and to decide per assistant which skills that assistant can use. Editing a skill once must change it for every assistant that uses it. Skills can enter the library in two ways: by taking in a skill the developer already has in one assistant, or by importing skills published in a GitHub repository. The developer can see at a glance which assistants have which skills, and manage all of this either through commands or through an interactive screen.

## Requirements
- Keep one personal skill library in the home folder; each skill in it appears once.
- Let an assistant use a library skill, or stop using it, without copying the skill.
- Take in a skill that one assistant already has, by its name or by picking it from a list, so the other assistants can use it too.
- Take in skills from a folder on the computer, such as a project the developer is still writing.
- Import skills from a GitHub repository given as "owner/name" or as a web address; tell the developer when the repository holds no skills.
- From an assistant bundle (a "plugin"), take its skills, turn its typed shortcuts ("slash commands") into skills, and report the other parts that are not taken.
- Make sure every skill in the library can be read by all three assistants; when a skill cannot be fixed without changing someone else's project, say which assistant cannot use it and why.
- Show an overview: every library skill, what kind it is, and for each assistant whether it can use it; also list skills that assistants have but the library does not yet hold.
- Remove a skill from the library, either discarding it or returning it to where it came from.
- Refresh imported skills from GitHub without silently losing the developer's own edits.
- Repair broken connections and rebuild skills made from slash commands when their originals change.
- Never delete, overwrite or alter anything the tool did not create itself; never change files inside another project or inside an assistant bundle.
- Every change can be previewed before it happens, and a change that fails part-way leaves everything as it was.
- Offer an interactive screen with the same overview and the same actions.

## Examples (Specification by Example)
Each example lists **only** the data that affects the behavior — nothing more.

### Rule: Taking in a skill an assistant already has
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | Claude Code has "my-notes" as its own standalone folder | The developer takes in "my-notes" | "my-notes" now lives in the library; Claude Code still has it, now through the library |
| 2 (boundary) | "my-notes" in Claude Code is already a pointer to a project folder elsewhere | The developer takes in "my-notes" | The library points to that project folder; nothing is moved; Claude Code now reaches it through the library |
| 3 (boundary) | "prd" sits inside a project that is under version control | The developer takes in "prd" | The library points to it; the project is untouched; edits in the project show up immediately |
| 4 (boundary) | "review-pr" was installed into Claude Code as part of an assistant bundle | The developer takes in "review-pr" | A copy is placed in the library; the bundle is untouched; Claude Code is not given a second copy |
| 5 (exception) | No assistant has a skill called "missing" | The developer takes in "missing" | Nothing changes; the developer is told no assistant has that skill |
| 6 (exception) | Claude Code and Codex both have a different "commit" skill | The developer takes in "commit" by name | The developer is asked which one to take |
| 7 (happy) | Claude Code has "my-notes", Codex has "pdf", neither in the library | The developer asks to pick from a list | Both are listed with the assistant they come from; the chosen ones are taken in |

### Rule: Choosing which assistants use a library skill
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | "clarify" is in the library, used by no assistant | The developer gives it to Codex and Antigravity | Both can use "clarify"; editing it in the library changes it for both |
| 2 (boundary) | "clarify" is already used by Codex | The developer gives it to Codex again | Nothing changes; the developer is told it is already there |
| 3 (happy) | "clarify" is used by Codex | The developer takes it away from Codex | Codex can no longer use it; it stays in the library and with other assistants |
| 4 (exception) | Codex already has its own unrelated "clarify" that the tool did not create | The developer gives the library "clarify" to Codex | Codex's own "clarify" is left untouched; the developer is told why it was skipped |
| 5 (boundary) | "clarify" was taken in from Claude Code | The developer takes it in without naming assistants | Claude Code keeps it; the developer chooses whether Codex and Antigravity also get it |

### Rule: Every library skill must be readable by all three assistants
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | A standalone skill has a name and a description | It is taken in | It is taken in unchanged |
| 2 (boundary) | A standalone skill has a description but no stated name | It is taken in | Its folder name is written in as its name, because Codex needs one |
| 3 (exception) | A standalone skill has no description | It is taken in | Nothing changes; the developer is asked to add a description first |
| 4 (exception) | A skill inside a version-controlled project has no stated name | It is taken in and offered to Codex | It is taken in for the other assistants; Codex is refused, with the reason and where to fix it |
| 5 (exception) | A skill's name contains capitals or spaces, e.g. "My Notes" | It is taken in | It is refused and the developer is told the naming rule (lowercase words joined by hyphens) |
| 6 (boundary) | A skill mentions tools by one assistant's names, e.g. "Bash" | It is taken in | It is taken in unchanged; the overview notes it as information only |

### Rule: Two skills with the same name
| # | Given | When | Then |
|---|---|---|---|
| 1 (exception) | The library already holds "commit" | The developer imports another "commit" | It is not taken in; the developer is told, and can take it in under a different name |
| 2 (happy) | The library already holds "commit" | The developer imports the other one under the name "commit-alt" | It is taken in as "commit-alt", with that name written into the skill |

### Rule: Importing from GitHub
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | Repository "vercel-labs/agent-skills" has six skills in a skills folder | The developer imports it | The six skills are listed; the chosen ones are copied into the library; the developer chooses which assistants get them |
| 2 (boundary) | A web address that points to one sub-folder and branch of the repository | The developer imports it | Only that sub-folder of that branch is considered |
| 3 (boundary) | The repository itself is a single skill | The developer imports it | That one skill is offered |
| 4 (happy) | The repository is an assistant bundle | The developer imports it | Its skills and slash commands are offered; the parts not taken are listed |
| 5 (exception) | The repository holds no skills | The developer imports it | Nothing is added; the developer is told what was looked for; the download is discarded |
| 6 (exception) | The repository does not exist or cannot be reached | The developer imports it | Nothing is added; the developer is told it could not be reached |
| 7 (happy) | The developer names the skills and assistants up front and asks not to be prompted | The developer imports | Exactly those skills go to exactly those assistants, with no questions |

### Rule: Assistant bundles (plugins)
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | A bundle on the computer, in a version-controlled project, with nine skills | The developer takes it in | The library points to each of the nine skills; the project is untouched |
| 2 (happy) | The bundle has a slash command "review" | The developer takes it in | A skill called "<bundle>--review" is made from it, described as the command was |
| 3 (boundary) | The command expects text typed after it | It is turned into a skill | The skill explains in words that it acts on what the user wrote with the request |
| 4 (exception) | The bundle also has automatic triggers ("hooks"), tool-server settings and helper agents | The developer takes it in | Those parts are not taken; the developer is told each part that was left out |

### Rule: Overview
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | "clarify" is in the library and used by all three | The developer asks for the overview | "clarify" shows as available in all three |
| 2 (boundary) | Codex has "pdf" on its own, not in the library | The developer asks for the overview | "pdf" appears under "not in library", marked as Codex's own |
| 3 (exception) | A connection to "old-helper" is broken because its original folder was deleted | The developer asks for the overview | "old-helper" is marked broken for that assistant |
| 4 (exception) | "prd" lacks a name and lives in a project | The developer asks for the overview | "prd" is marked as unusable for Codex |
| 5 (happy) | The developer asks only for what Codex is missing | The developer asks for the overview | Only skills Codex does not have are shown |
| 6 (happy) | The developer wants to feed the overview to another program | The developer asks for machine-readable output | The same information is produced in a structured form |

### Rule: Removing a skill from the library
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | "my-notes" was taken in from Claude Code and is used by three assistants | The developer removes it and asks to return it | All three lose it from the library; it goes back to Claude Code as it was before |
| 2 (happy) | "react-best-practices" was imported from GitHub | The developer removes it | All assistants lose it and it is deleted from the library after the developer confirms |
| 3 (boundary) | "prd" is a pointer to a project | The developer removes it | The pointer goes away; the project is untouched |
| 4 (exception) | The original place of "my-notes" is now occupied by something else | The developer asks to return it | Nothing changes; the developer is told the original place is taken |

### Rule: Refreshing skills imported from GitHub
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | The repository has new changes; the developer did not edit the skill | The developer refreshes | The skill is updated; assistants see the new version |
| 2 (boundary) | The repository has no new changes | The developer refreshes | Nothing changes; the developer is told it is up to date |
| 3 (exception) | The developer edited the skill in the library and the repository changed too | The developer refreshes | The developer chooses to overwrite, keep their version, or see the differences; without a choice their version is kept |
| 4 (exception) | The skill was removed from the repository | The developer refreshes | The library copy is kept; the developer is told it no longer exists upstream |

### Rule: Repairing and rebuilding
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | The slash command behind "<bundle>--review" was edited | The developer asks to repair | The skill is rebuilt from the edited command |
| 2 (happy) | A connection the tool made points to a library skill that no longer exists | The developer asks to repair | That connection is removed and reported |
| 3 (boundary) | Everything is consistent | The developer asks to repair | Nothing changes; the developer is told all is well |

### Rule: Safety
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | Any change is requested | The developer asks for a preview | The full list of changes is shown and nothing is changed |
| 2 (exception) | Moving "my-notes" into the library succeeds but giving it back to Claude Code fails | The change runs | "my-notes" is put back exactly where it was; the developer is told what failed |
| 3 (exception) | Something the tool did not create sits where a connection should go | Any change, repair or removal runs | That item is never deleted or replaced |

### Rule: Interactive screen
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | The developer starts the tool with no instructions | — | The overview opens as an interactive screen |
| 2 (happy) | The cursor is on "clarify" under Codex, which does not have it | The developer toggles it | Codex gets "clarify" and the screen updates |
| 3 (happy) | The cursor is on "my-notes", not in the library | The developer chooses to take it in | It is taken in by the same rules as above |
| 4 (boundary) | The cursor is on a skill an assistant owns on its own | The developer toggles it | Nothing is removed; the developer is told it must be taken in first |
| 5 (happy) | The developer types part of a name | — | Only matching skills are shown |

## Out of Scope
- Assistants other than Claude Code, Codex and Antigravity.
- Translating automatic triggers ("hooks"), tool-server settings or helper agents between assistants.
- Per-project skill sets (only the developer's personal, home-wide setup).
- Switchable groups of skills ("profiles").
- Rewriting the tool names a skill mentions to another assistant's names.
- Running or checking any code that a skill or repository contains.

## Open Decisions
Items the PRD author should resolve:
- How Antigravity is pointed at the library (individual connections versus one listing that names the library), given its handling of connections is not documented.
- The exact limits for skill names (maximum length, allowed characters beyond lowercase letters, digits and hyphens).
- What the tool asks when it cannot ask (running without a person at the keyboard): refuse, or take the safe default.

## Context / Background
- Source: `DESIGN.md` v3 and the conversation that produced it. The developer asked that all clarification questions be answered with industry best practice rather than asked; the answers above reflect that.
- Taking in from a standalone folder moves it into the library and leaves a connection behind (confirmed by the developer). Bundles contribute only skills and slash commands (confirmed by the developer).
- Jev sized this as large (0.97). Chosen stages: clarify → prd → architecture → implement (code-first) → improve-codebase → contract.
