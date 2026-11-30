# Skills Kept Together with Their Plugin — Architecture Design

**Status:** Confirmed
**Source PRD:** `.sdd/2026-11-30-plugin-grouped-library/PRD.md`
**Tech context:** Go 1.27 · package by feature under `internal/` · cobra CLI + Bubble Tea TUI · builds on `.sdd/2026-11-30-remote-marketplace-plugins/ARCH.md` and `.sdd/2026-11-30-tui-plugin-update/ARCH.md`

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** a library skill that comes from a plugin is kept at `~/.skills/<plugin folder>/<place>` — its place inside the plugin — next to a copy of the plugin's shared files, so a script that walks up from itself finds what it found in the plugin; the hub records the folder and place, the callers (`gitimport`, `adoption`) say what the plugin is, and update, remove and regroup move skills and shared files as one unit per plugin folder.
- **Guiding principle:** **only `LibraryDomain.SkillPath` knows where a skill lives.** Every place that today joins `root/name` (connections, remove, replace, repair, snapshot, rebuild) goes through `SkillPath(name)`, which reads the record's `Plugin` and `Place`. Callers describe a plugin once as a `PluginPlacementVo`; the hub owns every filesystem step (copy shared files, move a skill into a folder, swap shared files, remove a folder with its last skill). Grouping, therefore, is one new value and a handful of hub plan steps, not a second library.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `internal/skill` | **Add / Modify** | `PluginTreeDomain` (a plugin's folder: its skill folders, its shared files, their hash and differences, the files a skill's scripts will not find); `ScriptReferenceReader` patterns (static reading of scripts, never running them); `FolderDomain.ContentHash` counts whether each file may be run, `FolderDomain.Matches(recorded)` also accepts the older hash; `FolderDomain.EnclosingBundle()` finds an installed plugin's root and name; `SourceTreeDomain.SkillFolders()` exports the existing discovery. |
| `internal/hub` | **Modify** | Registry: `SkillRecord.Plugin/Place`, `RegistryRecord.Plugins` (`PluginRecord{Source, ContentHash}`). `LibraryDomain.SkillPath` follows them; folder names (plugin folders and skills held alone) share one namespace. `Admit` places plugin skills (new or joined folder, missing-file notes); `Remove` deletes the folder with its last skill; new `ReplaceShared` and `Regroup`; `Snapshot` reports plugin folders. |
| `internal/gitimport` | **Modify / Add** | `Import` builds a `PluginPlacementVo` per skill; `ImportRequest.PluginAs`; refresh adds one shared-files item per plugin folder; new `Regroup` use-case method (downloads each source, then asks the hub to move); `regroup` command. |
| `internal/adoption` | **Modify** | A skill from an installed plugin gets a `PluginPlacementVo` from `EnclosingBundle`; `AdoptionRequest.PluginAs`. |
| `internal/inventory` | **Modify** | Each row carries the files its skill will not find (read on disk); `ls` prints them. |
| `internal/cli` (`add`) | **Modify** | `--plugin-as`; on a taken folder name, asks at a terminal and retries, otherwise fails naming the flag. |
| `internal/tui` | **Modify** | Import wizard asks for a folder name when it is taken; overview marks skills missing a file and lists them in the details; update changes view shows shared-file items with the edited tick box. |
| Generated skills, linked skills, skills held alone from assistants or folders | **Not touched** | Out of scope (PRD). They keep `Plugin == ""` and `SkillPath = root/name`. |
| `internal/provider` | **Not touched** | Connections still go to `SkillPath`; assistants only see names. |
| Registry format version | **Not touched** | New fields are optional (`omitempty`); an old registry reads as "every skill held alone". |

---

## 3. New Classes / Modules

| Name | Kind | Responsibility (purpose) | Collaborators | Satisfies (PRD scenario) |
| :--- | :--- | :--- | :--- | :--- |
| `hub.PluginPlacementVo` | Value | What a caller says about a plugin skill: `Folder` (wanted folder name), `Source` (identity key: same key ⇒ same source), `Root` (the plugin's folder in the download or installation), `Place` (skill folder relative to `Root`, slash form), `SkillFolders` (every skill folder of the plugin relative to `Root`, chosen or not — they are never shared files), `DisplayRoot` (top of the download, for messages). `AdmissionVo.Plugin *PluginPlacementVo`; nil ⇒ held alone as today. | — | US-01 all; US-02 all |
| `hub.PluginRecord` | Entity | `Plugins map[folder]PluginRecord{Source, ContentHash}` in the registry: which source owns a folder, and the shared files' hash as last written. | — | US-02; US-04 edited shared file |
| `LibraryDomain.SkillPath / PluginPath / FolderTaken / PluginOf / SkillsIn` | Domain methods | `SkillPath(name)` = `root/Plugin/Place` or `root/name`; `FolderTaken(folder, source)` true when the folder is a skill held alone, a plugin folder of another source, or used on disk; `SkillsIn(folder)` lists a folder's skills (for last-skill removal and shared-file swaps). | registry | US-01, US-02, US-04 |
| `hub` plan steps | Domain steps | `copyTreeStep.exclude` (copy a plugin's shared files: everything under `Root` but `.git` and `SkillFolders`); existing `moveTreeStep` / `removeTreeStep` / `createSymlinkStep` reused for regroup and swaps. | filesystem | US-01, US-04, US-05 |
| `LibraryUseCase.ReplaceShared(ctx, SharedReplacementRequest{Folder, Source, DryRun})` | Use-case method | Replace a plugin folder's shared files with `Source`'s, keeping its skills: copy shared files into a fresh folder in `.skillmgr`, move every skill of the folder into it at its place, swap the folders (old one to trash), record the new shared hash. All steps undoable. | plan steps | US-04 "An update brings the shared files up to date", "only became runnable" |
| `LibraryUseCase.Regroup(ctx, RegroupRequest{Skill, Plugin PluginPlacementVo, DryRun})` | Use-case method | Move one skill held alone into its plugin folder: move it aside into `.skillmgr`, create the folder with shared files if new (or join it if same source; error if taken), move it to its place, re-point every connection, record `Plugin/Place`. Content is moved, never re-copied ⇒ edits kept. | plan steps | US-05 all |
| `skill.PluginTreeDomain` | Domain | `NewPluginTreeDomain(root, skillFolders)`. `SharedContentHash()`; `ChangedSharedFiles(other)`; `MissingFiles(place, kept []string, displayRoot)` — the files the scripts of the skill at `place` reach for that lie outside its folder and are not among what is kept (shared files + `kept` skill places), named relative to `displayRoot` when inside it. | `ScriptReferenceReader` | US-03 all |
| `skill.ScriptReferenceReader` | Domain (stateless) | Reads every script of a folder (regular, non-Markdown, text, ≤ 256 KiB; never run) and returns the paths it reaches for, resolved from the script's own place: Python `Path(__file__)[.resolve()].parents[N]` / `.parent…` followed by `/ "segment"`; `os.path.dirname(...__file__)` nesting with `os.path.join(…, "seg")`; `__dirname` with `path.join/resolve(…, "seg")`; any literal starting with `../`. A table of patterns — adding a language is adding a row. | — | US-03 all |
| `skill.FolderDomain.MissingFiles()` | Domain method | On disk: the paths the folder's scripts reach for outside it that do not exist, relative to the folder. Used by the overview for any owned skill. | `ScriptReferenceReader` | US-03 "marks red-green as missing a file" |
| `skill.FolderDomain.EnclosingBundle()` | Domain method | Walk up from an installed skill to the nearest folder with a plugin manifest (≤ 8 levels): its root and name. | bundle manifests | US-01 "installed plugin" |
| `GitImportUseCase.Regroup(ctx, RegroupRequest{DryRun})` | Use-case method | For every owned skill held alone with a repository or installed-plugin origin whose plugin is more than the skill itself: build its placement (repository: download it again; installed: `EnclosingBundle` of its origin path), call `hub.Regroup`. Unreachable source ⇒ skipped with the reason; others go on. Returns `RegroupReportDto{Moved, Skipped, Changes}`. | `hub.LibraryUseCase`, `iGitRepositoryProxy` | US-05 all |
| `gitimport.NewRegroupCommand` | CLI | `skillmgr regroup [--dry-run] [--yes]`: preview, confirm (or `--yes`), apply; without a terminal and without `--yes` it changes nothing and says so. | `Regroup` | US-05 "declines" |

> Interfaces stay simple: callers pass one placement per skill; the hub decides join / create / clash and sequences every step.

---

## 4. Modified Components

| Component | Current role | Change needed |
| :--- | :--- | :--- |
| `hub.SkillRecord`, `RegistryRecord` | Kind, target, origin per skill | `Plugin`, `Place` per skill; `Plugins` map. |
| `hub.LibraryDomain` | Skills, connections, `SkillPath = root/name` | `SkillPath` follows `Plugin/Place`; `Has`-style checks consider folder names; `RemoveSkill` drops the plugin record with the last skill; `ToEntity` keeps plugins. |
| `LibraryUseCase.planAdmission` | Copy/move/link/generate into `root/name` | With `Plugin`: resolve folder (`As`-like override comes in `Folder`), reject `ErrPluginFolderTaken` (names the folder), create folder + shared copy when new, copy the skill to its place, record plugin; notes for missing files (`<skill> will not find <file>`). A skill held alone whose name is a plugin folder ⇒ `ErrSkillExists`. A plugin whose `Place` is `.` (the plugin is the skill) is held alone. |
| `LibraryUseCase.Remove` | Delete/return skill folder | Plugin skill: remove `SkillPath`; last skill of the folder: remove the whole folder. |
| `LibraryUseCase.Replace` | Swap content at `root/name` | Unchanged logic, at `SkillPath`. |
| `saveRegistryStep` | Records content hashes of changed skills | Also records shared hashes of changed plugin folders. |
| `skill.FolderDomain.fileDigests` | Content digests | Digest gains `+x` when the file may be run; `Matches(recorded)` accepts the digest without it (older records). |
| `GitImportUseCase.Import` | Copy admissions | Placement per skill: marketplace ⇒ `Root = download/BundlePath`, `Folder = Bundle`, `Source = update-source key`; plain repository ⇒ `Root = preview.Root`, `Folder = repository name`, `Source = repository#ref#subpath`, `BundlePath` recorded as the subpath. `PluginAs` overrides `Folder`. |
| `GitImportUseCase.refreshSkill` | Edited check by hash equality | Uses `Matches` for "edited" and "up to date". |
| `refreshRepository` / `refreshMarketplace` | Refresh skills | After a folder's skills, one shared-files item per plugin folder touched: up to date / will be updated (changed files) / edited (kept, or conflict under ask, or replaced when `Overwrite` names the folder) via `ReplaceShared`. `RefreshItemDto.Shared bool`. |
| `adoption.CandidateDomain` | Bundle skill copied alone | `FormBundleInstalled` ⇒ placement from `EnclosingBundle` (`Source = installed <assistant> <name>`). |
| `inventory` rows, `ls` | Matrix | `RowDto.MissingFiles`; `ls` prints `<skill> will not find <file>` lines under the table. |
| `cli.add` | Import / take in | `--plugin-as`; catch `ErrPluginFolderTaken` on the preview: ask (`Prompter.Ask`) and retry, or fail naming `--plugin-as`. |
| `tui` import wizard, overview, update card | — | Folder-name step on `ErrPluginFolderTaken`; `missing file` mark + details lines; shared items in the changes view (tick box when edited, `d` shows files). |

---

## 5. Component Relationships

```mermaid
flowchart TD
    CLI[cli add / regroup / update] --> GI[GitImportUseCase]
    CLI --> AD[AdoptionUseCase]
    TUI[tui] --> GI
    TUI --> INV[InventoryUseCase]
    GI -->|PluginPlacementVo| HUB[LibraryUseCase]
    AD -->|PluginPlacementVo| HUB
    GI --> PT[skill.PluginTreeDomain]
    HUB --> PT
    PT --> SR[skill.ScriptReferenceReader]
    INV --> FD[skill.FolderDomain.MissingFiles]
    FD --> SR
    HUB --> LD[LibraryDomain.SkillPath]
    HUB --> REG[(registry.json)]
```

---

## 6. Extensibility & Handoff Notes

- **Most likely next requirement:** generated skills (from slash commands) also kept in their plugin folder; or a newer installed plugin version followed by update.
- **Where it lands:** `PluginPlacementVo` built by the caller. Generated skills would pass a placement with a `Place` under `commands/`; installed-plugin updates would be a new update source kind using `ReplaceShared` and `Replace` unchanged.
- **How to add it:** build the placement in the caller; the hub needs no change. A new script language for missing files is one more row in `ScriptReferenceReader`'s pattern table.
- **Patterns applied & why:** value object for "what a plugin is" (callers know it, the hub does not); one path authority (`SkillPath`) so the layout can change again without touching every use case; reversible plan steps for every filesystem change (existing journal).
- **Do not hardcode:** `skills/` as the place of skills — the place is whatever the plugin uses; folder names — always through `FolderTaken`.
- **Known debt / deferred:** shared files are treated as one unit per folder for "edited" (not per file); the reference reader is pattern-based and misses computed paths (PRD risk); joined skills do not refresh the folder's shared files until the next update.

---

## 7. Traceability

| PRD Scenario | Fulfilled by |
| :--- | :--- |
| US-01 Skills from a catalogue plugin are kept in the plugin's folder with its shared files | `GitImportUseCase.Import` placement + `planAdmission` (create folder, `copyTreeStep.exclude`, skill copy at `Place`) + `SkillPath` for the connection |
| US-01 Skills not chosen are not kept | `copyTreeStep.exclude` with `SkillFolders`; only admitted skills copied |
| US-01 A plain repository is kept in a folder named after the repository | `Import` placement for plain repositories |
| US-01 A skill from a plugin an assistant installed is kept in the plugin's folder | `FolderDomain.EnclosingBundle` + `adoption.CandidateDomain` placement + `planAdmission` (copy, source untouched) |
| US-01 Later skills of the same plugin join its folder | `FolderTaken` false for same `Source`; `planAdmission` joins without copying shared files |
| US-01 Skills not from a plugin keep their current place | `AdmissionVo.Plugin == nil` ⇒ unchanged path |
| US-01 Two plugins with a skill of the same name | Existing `ErrSkillExists` (skill names stay unique) |
| US-01 A renamed skill keeps its place in the plugin | `As` sets the library name; `Place` unchanged; `SkillPath` |
| US-02 A folder name taken by another source needs another name | `FolderTaken` ⇒ `ErrPluginFolderTaken`; `cli.add` asks and retries with `PluginAs` |
| US-02 Nobody to ask about a taken folder name | `cli.add` non-interactive ⇒ error naming `--plugin-as`; nothing applied (preview failed) |
| US-02 The same source is not a clash | `FolderTaken` compares `PluginRecord.Source` |
| US-02 A folder name taken by a skill held alone needs another name | `FolderTaken` checks skills held alone |
| US-03 A script reaching a shared file of its plugin is fine | `PluginTreeDomain.MissingFiles` (kept shared file ⇒ not missing) |
| US-03 A script reaching outside its plugin is reported, not blocked | `MissingFiles` (outside `Root`) ⇒ admission note; inventory `MissingFiles` ⇒ `ls` / TUI mark |
| US-03 Instructions are not checked | `ScriptReferenceReader` skips Markdown |
| US-03 A script using only its own folder is fine | `MissingFiles` ignores paths inside the skill folder |
| US-04 An update brings the shared files up to date | refresh shared item + `ReplaceShared` |
| US-04 A shared file that only became runnable counts as changed | `fileDigests` `+x`; copy keeps the mode |
| US-04 An edited skill of a plugin is kept by default | existing edited rule at `SkillPath` (`Matches`) |
| US-04 An edited shared file is kept by default | shared item edited ⇒ kept / conflict unless `Overwrite` names the folder |
| US-04 Removing one skill leaves the shared files for the others | `Remove` with other skills in the folder |
| US-04 Removing the last skill removes the plugin's folder | `Remove` + `SkillsIn` ⇒ folder removal; plugin record dropped |
| US-05 A skill held alone is moved into its plugin's folder | `GitImportUseCase.Regroup` + `hub.Regroup` (move, shared copy, re-point connections) |
| US-05 Regroup shows the plan and changes nothing without confirming | `regroup` command: dry-run preview, confirm |
| US-05 Edits are kept when moving | `hub.Regroup` moves content |
| US-05 Skills not from a plugin are left alone | `Regroup` selects repository / installed-plugin origins only |
| US-05 A skill whose source cannot be reached stays where it is | `Regroup` skip with reason, continues |

---

## 8. Risks & Open Decisions

- **Risks / trade-offs:**
  - A plain repository's shared files are everything outside its skills (README, docs, CI files): more disk, accepted by the PRD.
  - Counting "may be run" in the hash would make every executable-script skill look edited after upgrading; `Matches` accepting the older hash avoids that, at the cost of not noticing a mode-only change against an old record.
  - Regroup downloads the current upstream: the shared files may be newer than the skill they sit next to until the next update.
  - A single-skill plugin (the plugin's folder is the skill) has nothing to share and stays held alone — documented, not asked.
- **Open decisions (for implementation):** exact wording of the overview mark (row suffix vs. column) — follow the existing mark style.
