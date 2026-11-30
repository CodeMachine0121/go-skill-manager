# Test Plan — Updating Plugins from the Interactive Screen

**Mode:** code-first

Oracle frozen before BUILD. Messages are the PRD's sentences.

## skill

| ID | Story | Case | Expected outcome | Status |
|----|-------|------|------------------|--------|
| C1 | US-04 | `ContentHashAs(name)` on a folder whose SKILL.md already states `name` | equals the folder's `ContentHash()` | done |
| C2 | US-04 | `ContentHashAs("prd")` on a folder whose SKILL.md states another name or none | equals the `ContentHash()` of a copy whose SKILL.md is rewritten with `name: prd` | done |

## gitimport — sources, checks, refresh

| ID | Story | Case | Expected outcome | Status |
|----|-------|------|------------------|--------|
| C3 | US-01 | library: 2 skills + 1 generated from plugin sdd-skills of catalogue CodeMachine0121/SDD-Skill | `UpdateSources` = one source `sdd-skills`, from `CodeMachine0121/SDD-Skill`, 3 skills | done |
| C4 | US-01 | library: 2 skills from repository vercel-labs/agent-skills | one source `vercel-labs/agent-skills`, from "", 2 skills | done |
| C5 | US-01 | plugins tdd and review of catalogue alice/market | two sources `tdd`, `review`, both from `alice/market` | done |
| C6 | US-01 | skills taken in from an assistant / linked folder, plus one plugin skill | only the plugin's source | done |
| C7 | US-01 | nothing from a repository | empty list | done |
| C8 | US-02 | source with new changes to one skill | `CheckSource` mark update available; library unchanged | done |
| C9 | US-02 | source with nothing new | mark up to date | done |
| C10 | US-02 | repository unreachable | mark unreachable, reason contains "could not be reached" | done |
| C11 | US-02 | catalogue no longer lists tdd | mark no longer listed | done |
| C12 | US-02 | catalogue moved tdd to dave/tdd | mark update available, reason `tdd moved to dave/tdd` | done |
| C13 | US-03 | commit moved but only `prd` changed upstream; refresh dry-run of the source | `prd` would be updated; every other skill up to date; nothing written | done |
| C14 | US-03 | `Refresh{Sources: [sdd-skills]}` | only sdd-skills' skills refreshed; vercel's untouched (not downloaded) | done |
| C15 | US-03 | `Refresh{Sources: [a, b]}` | skills of both refreshed in one call | done |
| C16 | US-04 | edited `implement`, upstream changed `implement`; policy keep, `Overwrite` empty | implement kept-local-edits, content unchanged | done |
| C17 | US-04 | same, `Overwrite: [implement]` | implement updated to the upstream content | done |
| C18 | US-04 | edited `implement`, upstream changed only `prd`; policy ask | implement up to date (not conflict); content unchanged | done |
| C19 | US-04 | edited `implement`, upstream changed it; policy ask | conflict with changed files `SKILL.md` | done |
| C20 | US-03 | `Refresh{Sources: [unknown]}` | `ErrNotImported` | done |

## tui

| ID | Story | Case | Expected outcome | Status |
|----|-------|------|------------------|--------|
| C21 | US-01 | U with sdd-skills (9 skills from CodeMachine0121/SDD-Skill) | card lists `sdd-skills · 9 skills · CodeMachine0121/SDD-Skill` | done |
| C22 | US-01 | U with nothing imported from a repository | no card; status `Nothing imported from a repository to update` | done |
| C23 | US-02 | after load, one source has new changes, one not | status line `1 update available · press U`; card marks `update available` / `up to date` | done |
| C24 | US-02 | all up to date | status line has no update hint | done |
| C25 | US-02 | U before the check result arrives | source marked `checking…`, can be ticked; mark changes when the result arrives | done |
| C26 | US-02 | unreachable source | marked `unreachable` with reason; status line has no error | done |
| C27 | US-02 | no longer listed | marked `no longer listed`; space does not tick it; `a` does not tick it | done |
| C28 | US-02 | moved | marked `update available (moved to dave/tdd)` | done |
| C29 | US-02 | after updating sdd-skills (2 had updates) | sdd-skills `up to date`; status `1 update available · press U` | done |
| C30 | US-02 | `r` | every source `checking…` until re-checked | done |
| C31 | US-03 | U | sources with an update start ticked, others not | done |
| C32 | US-03 | enter on ticked sdd-skills (only prd changed) | changes view: `prd will be updated`, others `up to date`; library unchanged | done |
| C33 | US-03 | confirm | prd updated in library; status `Updated: prd` | done |
| C34 | US-03 | two sources ticked | changes view lists both sources' skills; one confirm updates both | done |
| C35 | US-03 | only an up-to-date source ticked | `Nothing would change`; confirm changes nothing | done |
| C36 | US-03 | nothing ticked, enter | `Choose at least one` | done |
| C37 | US-03 | esc in changes view | back to list with same ticks; library unchanged | done |
| C38 | US-03 | `a` then `n` | all but no-longer-listed ticked; then none | done |
| C39 | US-04 | edited implement, upstream changed implement and prd | implement `you edited it · kept` unticked; prd `will be updated`; after confirm implement unchanged, prd updated | done |
| C40 | US-04 | tick implement, confirm | implement replaced by upstream | done |
| C41 | US-04 | `d` on implement | `Files that differ: SKILL.md` | done |
| C42 | US-04 | edited implement, upstream changed only prd | implement `up to date`, cannot be ticked; stays the developer's | done |
| C43 | — | help (`?`) | lists `U` `update plugins` | done |
