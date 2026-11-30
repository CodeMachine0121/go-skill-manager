# Ubiquitous Language Map

**Project:** skillmgr (Skill Manager)
**Bounded Context:** Personal AI-assistant skill management
**Maintainer:** CodeMachine0121
**Last Updated:** 2026-11-30

---

## 1. Nouns & Concepts

| Domain Term | Technical Name | User-Facing Label | Definition & Business Rules | Status |
| :--- | :--- | :--- | :--- | :--- |
| Skill | `Skill`, `SKILL.md` | skill | A folder of instructions an assistant can use. Has a name and a description. | Confirmed |
| Skill library | hub, `~/.skills` | library / `~/.skills` | The single personal place in the home folder where every managed skill exists once. | Confirmed |
| Assistant | provider (`claude`, `codex`, `antigravity`) | Claude Code / Codex / Antigravity | An AI coding assistant that can use skills. Exactly three are supported. | Confirmed |
| Owned skill | `owned` | owned | A skill whose content physically lives in the library (moved in or downloaded). | Confirmed |
| Linked skill | `linked` | linked | A library entry that refers to a skill living elsewhere (a project under version control, a local bundle). Its files are never changed. | Confirmed |
| Generated skill | `generated` | generated | A skill the tool made from a slash command. Rebuilt when the command changes. | Confirmed |
| Assistant's own skill | unmanaged / native | own | A skill an assistant has that the library does not hold. Never removed by the tool. | Confirmed |
| Connection | managed link | — | What lets an assistant use a library skill. Only connections the tool created may be removed. | Confirmed |
| Assistant bundle | plugin | plugin | A package for an assistant that may contain skills, slash commands, hooks, tool-server settings and helper agents. Skills, slash commands and automatic actions (hooks) are taken. | Confirmed |
| Bundle catalogue | marketplace (`marketplace.json`) | marketplace | A list of assistant bundles kept in a repository. Each listed bundle may live in that repository or in another one (any repository, or one folder of it, optionally fixed to a version). The developer chooses bundles first, then skills. A catalogue listed inside another catalogue is not followed. | Confirmed |
| Bundle place | plugin source | from | Where a catalogue says a bundle lives: inside the catalogue's repository, or in another repository. A place that is not a repository is listed as not supported. | Confirmed |
| Update source | refresh group (plugin or repository) | plugin / `owner/repo` | What the developer updates on the screen: a plugin listed by a bundle catalogue, or any other repository skills were imported from. Holds every library skill that came from it, including skills made from its slash commands. | Confirmed |
| Update check | background refresh preview | update available / up to date / checking / unreachable / no longer listed | Done in the background when the screen opens or reloads; changes nothing, only tells what an update would do. | Confirmed |
| Slash command | command | slash command | A typed shortcut inside a bundle. Turned into a generated skill named `<bundle>--<command>`. | Confirmed |
| Skill name | `name` | name | Lowercase letters, digits and hyphens; must match the skill's folder name; unique in the library. | Confirmed |
| Skill origin | origin | from | Where a skill came from: an assistant, a folder on the computer, a GitHub repository, or a slash command. Needed to return or refresh it. | Confirmed |
| Overview | inventory, `ls` | overview | Every library skill × every assistant, plus assistants' own skills not yet in the library. | Confirmed |
| Preview | plan, `--dry-run` | preview | The list of changes shown before anything is changed. | Confirmed |
| Plugin folder | group folder (`~/.skills/<plugin>/`) | plugin folder | The library folder that keeps every chosen skill of one plugin (catalogue plugin, plain repository or installed plugin) with the plugin's shared files, laid out as in the plugin. Named after the plugin (or repository); a name used by another source or a skill held alone needs another name. Removed with its last skill. | Confirmed |
| Shared files | plugin files outside every skill folder | shared files | Files of a plugin that belong to no skill (helper scripts, hooks, slash commands). Kept and updated with the plugin's skills, never run; edited ones are kept by default. | Confirmed |
| Missing file | unresolved script reference | will not find … | A file a skill's script reaches for that is neither in the skill's folder nor in its kept plugin. Reported, never blocking. | Confirmed |
| Skill held alone | flat library skill | — | A library skill kept in its own folder directly in the library, as every skill was before plugin folders. | Confirmed |
| Automatic action | hook (`hooks/hooks.json`, assistant hook settings) | automatic action | A command a plugin asks an assistant to run on its own at a set moment (after a tool runs, before a reply…). Authors describe it once in Claude Code's form; the library sets each assistant up in its own form, at the developer-wide level only. Present in an assistant while one of the plugin's skills is given to it, unless the assistant runs the plugin through its own installation. | Confirmed |
| Will not run | unsupported hook | will not run: <reason> | An automatic action an assistant cannot run (no such moment, unreadable settings). The skill is still given; the reason is shown in the preview and the overview. | Confirmed |
| Plugin in the library | plugin group (plugin folder, or origin bundle / repository of skills held alone) | plugin | Every library skill that came from one plugin, kept in its plugin folder or held alone, including skills made from its slash commands. Removed, given, taken away or updated as a whole from the plugin card or with `--plugin`. | Confirmed |
| Plugin card | TUI plugin view (`p`) | plugins | The card listing the library's plugins with their skills, source, per-assistant counts and automatic-action state; where a plugin is removed, given, taken away or updated. | Confirmed |

---

## 2. Actions & Processes

| Business Action | Technical Method | Trigger | Business Impact | Notes |
| :--- | :--- | :--- | :--- | :--- |
| Take in a skill | adopt (`skillmgr add <name\|path>`) | Developer names or picks a skill, or gives a folder | Skill enters the library (moved, referenced or copied); its assistant keeps it | Standalone folders are moved; project / bundle skills are referenced |
| Import from GitHub | import (`skillmgr add <owner/repo\|url>`) | Developer gives a repository | Chosen skills are copied into the library | Repository content is never run |
| Choose bundles | marketplace plugin selection (`skillmgr add <catalogue> --plugins`) | Developer imports a bundle catalogue | Only the chosen bundles are downloaded and offered | Every catalogue; all ticked by default; a bundle that cannot be downloaded is asked about |
| Give to an assistant | link (`skillmgr link`) | Developer chooses assistants | Assistant can use the library skill | Skipped if the assistant already has its own skill of that name |
| Take away from an assistant | unlink (`skillmgr unlink`) | Developer chooses assistants | Assistant can no longer use it; library keeps it | |
| Remove from library | remove (`skillmgr remove [--restore]`) | Developer removes a skill | All connections removed; owned skill deleted or returned to its origin | Linked skill's project is untouched |
| Refresh | update (`skillmgr update`) | Developer refreshes GitHub skills | Library copy matches the repository unless the developer edited it | Developer's edits are kept by default; skills from a bundle catalogue follow the catalogue as it is now |
| Update from the screen | `U` on the interactive screen | Developer presses U, ticks update sources, confirms | Chosen sources' skills match their repositories; edited skills kept unless ticked | Preview first; newer sources start ticked |
| Regroup | `skillmgr regroup` | Developer runs it | Skills held alone that came from a plugin move into their plugin folder with its shared files | Preview first; edits kept; unreachable sources skipped |
| Repair | sync (`skillmgr sync`) | Developer asks to repair | Generated skills rebuilt, broken tool-made connections removed | |
| Set up automatic actions | hook install / remove (part of add, link, unlink, update, remove, sync) | Developer gives, takes away, updates, removes or repairs | Each assistant's automatic actions match the plugins it is given; changes listed in the same preview | Codex holds new or changed ones until the developer trusts them in Codex |
| Show overview | `skillmgr ls`, TUI | Developer asks | Nothing changes | |

---

## 3. Ambiguities & Conflicts

| Ambiguous Term | Meaning in Context A | Meaning in Context B | Resolution |
| :--- | :--- | :--- | :--- |
| add | Take in an existing skill | Import from GitHub | One command; the input decides which. In prose use "take in" vs "import". |
| provider | Assistant (Claude Code, Codex, Antigravity) | — | Use "assistant" in business documents; `provider` in code. |
| link | A connection to an assistant | A linked skill in the library | "Connection" for assistant access; "linked skill" for the library kind. |

---

## 4. External & Enum Mapping

| Category | Code Value / Key | Domain Label | Description |
| :--- | :--- | :--- | :--- |
| Assistant | `claude` | Claude Code | Skills folder `~/.claude/skills` |
| Assistant | `codex` | Codex | Skills folder `~/.agents/skills` |
| Assistant | `antigravity` | Antigravity | Skills folder `~/.gemini/config/skills` |
| Skill kind | `owned` / `linked` / `generated` | owned / linked / generated | See Nouns |
| Overview mark | `✓` / `●` / `·` / `⚠` / `✗` | available / assistant's own / absent / unusable / broken | |
