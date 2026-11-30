# Test Plan — Skills Kept Together with Their Plugin

**Mode:** code-first

Oracle frozen before BUILD. Expected outcomes come from the PRD's `Then` lines.

## skill

| ID | Story | Case | Expected outcome | Status |
|----|-------|------|------------------|--------|
| C1 | US-03 | script `scripts/a.py` with `Path(__file__).resolve().parents[3] / "scripts"` in `<plugin>/skills/clarify` | reaches `<plugin>/scripts` | done |
| C2 | US-03 | shell script with `"$(dirname "$0")/../../shared/run.sh"` | reaches `<skill>/../shared/run.sh` resolved from the script's folder | done |
| C3 | US-03 | JS `path.join(__dirname, '..', '..', 'lib')` | reaches the folder two levels above the script | done |
| C4 | US-03 | Python `os.path.join(os.path.dirname(os.path.dirname(__file__)), "..", "x")` | reaches `x` resolved from two dirname levels then `..` | done |
| C5 | US-03 | SKILL.md / references/*.md mention `../improve-codebase/x.md` | nothing reached (Markdown not read) | done |
| C6 | US-03 | script reaching only `./data.json` in its own folder | no missing file | done |
| C7 | US-03 | `PluginTreeDomain.MissingFiles`: script reaches `scripts/jev_client.py`, which is a shared file | none | done |
| C8 | US-03 | plugin root `plugins/tdd`, script reaches the repository's top `scripts/helper.py` | `scripts/helper.py` (named from the top of the download) | done |
| C9 | US-03 | script reaches a file inside another skill of the plugin that is not kept | that file is missing | done |
| C10 | US-04 | file content same, one copy may be run | content hashes differ; `Matches` of the older hash (without mode) is true | done |
| C11 | US-04 | shared hash of a plugin folder ignores its skill folders and `.git` | editing a skill does not change the shared hash; editing `scripts/x` does | done |
| C12 | US-04 | `ChangedSharedFiles` between library folder and upstream | lists `scripts/jev_client.py` | done |
| C13 | US-01 | `EnclosingBundle` from `<cache>/tdd/1.0.0/skills/red-green` with `.claude-plugin/plugin.json` name `tdd` | root `<cache>/tdd/1.0.0`, name `tdd` | done |
| C14 | US-03 | `FolderDomain.MissingFiles` of a skill held alone whose script reaches `parents[3]/scripts` | `../../scripts` | done |

## hub

| ID | Story | Case | Expected outcome | Status |
|----|-------|------|------------------|--------|
| C15 | US-01 | admit clarify + prd with placement folder `sdd-skills`, plugin root holding 9 skills + `scripts/jev_client.py` | `~/.skills/sdd-skills/skills/clarify`, `/skills/prd`, `/scripts/jev_client.py` exist; other 7 skills absent; Claude's `clarify` → `~/.skills/sdd-skills/skills/clarify` | done |
| C16 | US-01 | later admit contract from the same source | joins `sdd-skills`; shared files not copied again (an edit to them survives) | done |
| C17 | US-01 | admission without placement | `~/.skills/my-notes` as before | done |
| C18 | US-01 | admit `review` as `sdd-review` with place `skills/review` | Claude has `sdd-review` → `~/.skills/sdd-skills/skills/review` | done |
| C19 | US-02 | folder `tools` held by source alice, admit from source bob | `ErrPluginFolderTaken`, nothing changed | done |
| C20 | US-02 | folder `tools` from alice, admit more from alice | joins | done |
| C21 | US-02 | skill `tools` held alone, admit plugin folder `tools` | `ErrPluginFolderTaken` | done |
| C22 | US-03 | admit with a script reaching outside the plugin | admitted; report note `red-green will not find scripts/helper.py` | done |
| C23 | US-04 | remove clarify while prd remains | `skills/clarify` and its connections gone; `skills/prd`, `scripts/` remain | done |
| C24 | US-04 | remove the last skill | `~/.skills/sdd-skills` gone; snapshot lists no plugin folder | done |
| C25 | US-04 | `ReplaceShared` with upstream changed `scripts/jev_client.py` | library copy matches upstream; skills untouched; connections intact | done |
| C26 | US-04 | `ReplaceShared` with upstream `scripts/run.sh` made runnable | library copy runnable | done |
| C27 | US-05 | `Regroup` clarify held alone (edited) with connections | at `~/.skills/sdd-skills/skills/clarify` with edits and shared files; every connection points there | done |
| C28 | US-05 | `Regroup` dry run | nothing changes; report lists the move | done |
| C29 | US-01 | snapshot of a plugin skill | path `~/.skills/sdd-skills/skills/clarify`, plugin `sdd-skills` | done |

## gitimport / adoption

| ID | Story | Case | Expected outcome | Status |
|----|-------|------|------------------|--------|
| C30 | US-01 | import clarify, prd from marketplace plugin `sdd-skills` (repo with `scripts/`) | kept in `sdd-skills` folder with `scripts/`; 7 others absent; overview lists only 2 | todo |
| C31 | US-01 | import 2 skills from plain repo `agent-skills` | `~/.skills/agent-skills/<place>` | todo |
| C32 | US-02 | import with `PluginAs: tools-bob` | kept under `tools-bob` | todo |
| C33 | US-01 | take in `red-green` from installed plugin `tdd` | `~/.skills/tdd/skills/red-green` + `scripts/`; installed plugin unchanged | todo |
| C34 | US-04 | update after upstream changed shared helper | preview item shared `sdd-skills` with changed `scripts/jev_client.py`; after apply library copy matches | todo |
| C35 | US-04 | edited shared helper + upstream changed it, policy keep | shared item kept, file unchanged; with `Overwrite: [sdd-skills]` replaced | todo |
| C36 | US-04 | edited clarify in folder + upstream changed it | kept-local-edits as before | todo |
| C37 | US-05 | regroup clarify held alone from SDD-Skill | moved into `sdd-skills` with shared files; connections intact | todo |
| C38 | US-05 | regroup: `search` from an assistant | not in report, unchanged | todo |
| C39 | US-05 | regroup: one source unreachable, another reachable | first skipped with "could not be reached", second moved | todo |
| C40 | US-05 | regroup with nothing to move | "nothing to move", nothing changes | todo |

## cli / inventory / tui

| ID | Story | Case | Expected outcome | Status |
|----|-------|------|------------------|--------|
| C41 | US-02 | `add` at a terminal, folder taken, answer `tools-bob` | kept under `tools-bob` | todo |
| C42 | US-02 | `add` without a terminal, folder taken | error names `--plugin-as`; nothing changed | todo |
| C43 | US-03 | `ls` with a skill missing a file | prints `red-green will not find …` | todo |
| C44 | US-05 | `regroup` declined | nothing changed; preview listed clarify | todo |
| C45 | US-03 | TUI overview, skill missing a file | row marked; details list the file | todo |
| C46 | US-04 | TUI update changes view with a shared item | shows `shared files of sdd-skills will be updated` | todo |
| C47 | US-02 | TUI import, folder taken | wizard asks for a folder name; answering imports under it | todo |
