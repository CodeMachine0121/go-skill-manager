# Skills Kept Together with Their Plugin — Requirements Brief

## Goal
Skill authors often put helper scripts in a shared folder of their plugin and have a skill's own scripts reach out to it. Today the library holds each skill alone, so those shared files are left behind and the skill breaks without any sign. Skills that come from a plugin or a repository are instead kept in the library inside a folder named after their plugin, laid out exactly as the plugin lays them out, together with the plugin's shared files, so that a skill reaching out to them keeps working. Assistants still see each skill under its own name, and the developer still chooses, updates and removes skill by skill.

## Requirements
- A skill imported from a marketplace plugin, from a plain repository, or taken in from a plugin an assistant has installed is kept in the library inside its plugin's folder, laid out as in the plugin.
  - The plugin's folder holds only the skills the developer chose, plus every file of the plugin that belongs to no skill (its shared files).
  - Assistants still see the skill under its own name.
- The plugin's folder is named after the plugin; for a plain repository, after the repository. When that name is already taken by a different source, the developer is asked for another name; when nobody can be asked, nothing changes and the message says how to give the name.
- When a skill comes in, only the scripts inside the skill's own folder (and its sub-folders) are read, never run. When one of them reaches for a file that is not in the kept plugin either, the skill is still imported, and the preview, the list and the interactive screen say which file it will not find.
- Updating a skill also brings the plugin's shared files up to date. A shared file the developer edited is treated like an edited skill: kept unless the developer chooses to replace it.
- Removing a skill removes only that skill; the shared files stay while another skill of the plugin is still in the library. Removing the plugin's last skill removes the plugin's whole folder.
- A separate command moves skills already in the library, held alone, into their plugin's folder:
  - it shows what will happen and asks before changing anything;
  - the developer's edits are kept;
  - a skill whose source cannot be reached is left where it is, with the reason, while the others are moved.

## Examples (Specification by Example)
Each example lists **only** the data that affects the behavior — nothing more.

### Rule: Skills from a plugin are kept inside their plugin's folder, laid out as in the plugin
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | Plugin sdd-skills holds 9 skills and a shared scripts folder | The developer imports clarify and prd | The library's sdd-skills folder holds clarify, prd and the shared scripts folder; Claude sees clarify; clarify's script finds the shared helper |
| 2 (boundary) | Same plugin | After that import | The 7 skills not chosen are not on disk and are not listed |
| 3 (boundary) | Plain repository agent-skills (not a marketplace) | The developer imports 2 of its skills | They are kept in the library's agent-skills folder, laid out as in the repository |
| 4 (boundary) | Plugin tdd installed by an assistant | The developer takes in its skill red-green | A copy is kept in the library's tdd folder, laid out as in the plugin; the installed plugin is untouched |
| 5 (boundary) | clarify already imported from sdd-skills | The developer later imports contract from the same plugin | contract joins the same sdd-skills folder; nothing is kept twice |
| 6 (unchanged) | A skill an assistant holds itself, or a skill in a local folder | The developer takes it in | Kept as today, on its own in the library or linked where it lives |
| 7 (unchanged) | Two plugins both have a skill named review | The developer imports the second | The existing same-name rule applies, since assistants still see only the name review |

### Rule: A plugin folder name already taken by another source needs another name
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | The library holds tools from alice; the developer imports tools from bob | Importing at a terminal or on the screen | The developer is asked for another name, for example tools-bob, and the plugin is kept under it |
| 2 (exception) | Same | Importing from a script, nobody to ask | Nothing changes; the message says how to give the name |
| 3 (boundary) | The library holds tools from alice | The developer imports more from alice's tools | Not a clash; the skills join the existing folder |

### Rule: Only scripts inside the skill's folder are checked; a file not found even in the kept plugin is reported, not blocking
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | clarify's script reaches for the shared helper, which is in the plugin | Import | No warning |
| 2 (exception) | The plugin lives in one folder of the repository; its script reaches for a folder at the repository's top, outside the plugin | Import | Imported anyway; the preview, the list and the screen say which file it will not find |
| 3 (boundary) | clarify's instructions mention a sibling skill's document outside its folder | Import | Not checked, no warning |
| 4 (boundary) | The script only reads files in its own folder | Import | No warning |

### Rule: Update and removal work skill by skill; shared files follow the plugin
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | Upstream changed the shared helper | Update | The shared helper is brought up to date; the preview lists it as a shared file that will be updated |
| 2 (boundary) | The developer edited clarify's instructions | Update | As today: "you edited it, kept" unless the developer chooses to replace it |
| 3 (boundary) | The developer edited the shared helper | Update | Also "you edited it, kept" unless the developer chooses to replace it |
| 4 (happy) | sdd-skills holds clarify and prd | Remove clarify | Only clarify and the assistants' access to it go; the shared files stay for prd |
| 5 (boundary) | sdd-skills holds only prd | Remove prd | The whole sdd-skills folder goes, shared files included |

### Rule: A separate command moves skills held alone into their plugin's folder
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | clarify, imported from SDD-Skill, is held alone in the library | The developer runs the move | After showing the plan and confirming, clarify is in the sdd-skills folder with the shared files, and every assistant still sees clarify |
| 2 (boundary) | The developer edited clarify | Move | The edits are kept, not replaced by the upstream version |
| 3 (unchanged) | search is a skill an assistant held itself | Move | Left as it is |
| 4 (exception) | The source repository of clarify can no longer be reached | Move | clarify stays where it is and the reason is shown; the other skills are moved |

## Out of Scope
- Skills an assistant holds itself, skills in a local folder, and skills made from a plugin's slash commands keep their current place.
- Paths mentioned in a skill's instructions or documents, and references between skills, are not checked.
- Skills already in the library are not changed by an import or an update; only the move command changes them.
- Shared files, including a plugin's hooks and commands, are only kept, never run.

## Open Decisions
Items the PRD author should resolve:
- The name and shape of the move command.
- Whether a file whose permission to run changed, with the same content, counts as a change to update.

## Context / Background
- Found while running the SDD workflow: the library's contract, clarify and implement skills (imported from CodeMachine0121/SDD-Skill) fail with a missing shared helper, because their scripts reach the plugin's top-level scripts folder, which was never brought into the library.
- Today the library holds every skill alone, one folder per skill name. A skill's script that goes a fixed number of folders up from itself only works when the plugin's layout is kept exactly, so grouping by plugin without keeping the layout is not enough.
- Alternatives considered: warning only (rejected, the skill would stay broken); keeping the plugin hidden in the tool's own data folder and pointing the library at it (rejected in favour of a visible folder per plugin, which matches how the developer expects the library to look).
- Questions were asked interactively, in Chinese. Jev sizing was not run (its helper is missing for the same reason this feature exists).
- Planned stages: clarify → prd → architecture → implement (code-first) → improve-codebase → contract, on branch feat/skill-outside-files.
