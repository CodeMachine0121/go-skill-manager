# Contract Traceability Matrix — Skills Kept Together with Their Plugin

Contract: PRD.md
Design map: ARCH.md
Implementation: branch `feat/skill-outside-files` (internal/skill, internal/hub, internal/gitimport, internal/adoption, internal/inventory, internal/tui, internal/cli, cmd/skillmgr)
Oracle: Acceptance Criteria (27 scenarios) + Core Business Rules (6) + Non-Functional Requirements (3) = 36 clauses

## Clauses

`Test audit` / `Code audit` are Claude's shadow verdict. Jev was not run (see Summary), so `Status` comes from the shadow verdict.

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-1 | US-01 Skills from a catalogue plugin are kept in the plugin's folder with its shared files | sdd-skills folder holds clarify, prd and scripts/jev_client.py at their plugin places; Claude sees clarify; clarify's helper is found | `internal/gitimport/usecase.go` Import placement; `internal/hub/usecase.go` planAdmission + planPluginFolder | `usecase_plugin_folder_test.go` TestGitImportUseCase_ImportKeepsMarketplacePluginSkillsInThePluginFolder; `hub/usecase_plugin_test.go` TestLibraryUseCase_AdmitKeepsPluginSkillsInTheirPluginFolder | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-2 | US-01 Skills not chosen are not kept | the 7 others are not in the folder; overview lists only clarify and prd | `copyTreeStep.exclude` with SkillFolders | same two tests (absence + snapshot of 2) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-3 | US-01 A plain repository is kept in a folder named after the repository | agent-skills folder holds the 2 skills at their repository places | Import placement (plain repository) | `usecase_test.go` TestGitImportUseCase_ImportChosenSkillsFromACollection | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-4 | US-01 A skill from a plugin an assistant installed is kept in the plugin's folder | tdd folder holds red-green and scripts at plugin places; installed plugin unchanged | `internal/adoption/domain.go` FormBundleInstalled + `FolderDomain.EnclosingBundle` | `adoption/usecase_test.go` TestAdoptionUseCase_InstalledPluginSkillIsKeptInItsPluginFolder | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-5 | US-01 Later skills of the same plugin join its folder | contract added to the same folder; shared files kept once | `FolderTaken` same source; planPluginFolder skips existing | `hub/usecase_plugin_test.go` TestLibraryUseCase_AdmitJoinsThePluginFolderOfTheSameSource | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-6 | US-01 Skills not from a plugin keep their current place | my-notes kept on its own in the library | planAdmission with no placement | `adoption/usecase_test.go` TestAdoptionUseCase_StandaloneSkillIsMovedIntoTheLibrary; `hub/usecase_admit_test.go` TestLibraryUseCase_AdmitMovesAStandaloneSkill | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-7 | US-01 Two plugins with a skill of the same name | the developer is asked for another name for the new skill | `hub/usecase.go` planAdmission → ErrSkillExists | `usecase_marketplace_test.go` TestGitImportUseCase_ImportSameNameSkillsFromTwoPlugins | mis-asserted | diverges | not run | not run | 🔴 violation | escalate (violation) |
| AC-8 | US-01 A renamed skill keeps its place in the plugin | assistants see sdd-review; files at the plugin place of review | `SkillPath` follows Plugin/Place; `As` | `hub/usecase_plugin_test.go` TestLibraryUseCase_AdmitARenamedPluginSkillKeepsItsPlace | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-9 | US-02 A folder name taken by another source needs another name | asked for another folder name; answering tools-bob keeps the skills there | `cli/add.go` applyInPluginFolder; `FolderTaken` | `app_plugin_folder_test.go` "at a terminal: asked for another folder name" | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-10 | US-02 Nobody to ask about a taken folder name | nothing changes; message says folder "tools" is taken and names the option | applyInPluginFolder non-interactive | `app_plugin_folder_test.go` "nobody to ask" | shallow | produces-oracle | not run | not run | 🟠 mis-asserted | — |
| AC-11 | US-02 The same source is not a clash | joins tools without a question | `FolderTaken` compares Source | `hub/usecase_plugin_test.go` AdmitRefusesAPluginFolderThatIsTaken "the same source's plugin folder" | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-12 | US-02 A folder name taken by a skill held alone needs another name | asked for another folder name | `FolderTaken` (skill held alone) → CLI question | `hub/usecase_plugin_test.go` "a skill held alone" (refusal that the CLI turns into the question of AC-9) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-13 | US-03 A script reaching a shared file of its plugin is fine | no file reported missing | `PluginTreeDomain.MissingFiles` | gitimport ImportKeeps… (Notes empty); `skill` TestPluginTreeDomain_MissingFiles "a shared file of the plugin is kept" | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-14 | US-03 A script reaching outside its plugin is reported, not blocked | preview says red-green will not find scripts/helper.py; red-green imported; overview and screen mark it | `LibraryDomain.MissingFilesNotes`; inventory MissingFiles; tui view | `hub` TestLibraryUseCase_AdmitReportsFilesAScriptWillNotFind (dry run only); ls/TUI marks tested on other skills | shallow | produces-oracle | not run | not run | 🟠 mis-asserted | — |
| AC-15 | US-03 Instructions are not checked | no file reported missing | `ReachedPaths` skips Markdown | `skill` TestFolderDomain_ReachedPaths_SkipsInstructionsAndBinaries | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-16 | US-03 A script using only its own folder is fine | no file reported missing | MissingFiles ignores paths inside the folder | `skill` TestFolderDomain_MissingFiles "a script using only its own folder" | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-17 | US-04 An update brings the shared files up to date | preview lists scripts/jev_client.py as shared file to update; after confirming it matches upstream | `refreshShared` + `ReplaceShared` | `usecase_plugin_folder_test.go` TestGitImportUseCase_RefreshBringsSharedFilesUpToDate | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-18 | US-04 A shared file that only became runnable counts as changed | preview lists scripts/run.sh; after confirming it is runnable | `treeDigests` runnable mark; copyTree keeps mode | `skill` TestFolderDomain_Matches (hash differs); `hub` TestLibraryUseCase_ReplaceShared (runnable after) — the update preview listing is not asserted | shallow | produces-oracle | not run | not run | 🟠 mis-asserted | — |
| AC-19 | US-04 An edited skill of a plugin is kept by default | clarify shown "you edited it · kept", unchanged | `refreshSkill` with `Matches` | `usecase_refresh_marketplace_test.go` TestGitImportUseCase_RefreshOfAnEditedMarketplaceSkill (skill now in its plugin folder) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-20 | US-04 An edited shared file is kept by default | jev_client.py shown "you edited it · kept", unchanged unless chosen | `refreshShared` edited branch | TestGitImportUseCase_RefreshBringsSharedFilesUpToDate "edited shared files…" | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-21 | US-04 Removing one skill leaves the shared files for the others | clarify and its connections gone; prd and shared files stay | `Remove` (not last) | `hub` TestLibraryUseCase_RemovePluginSkills | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-22 | US-04 Removing the last skill removes the plugin's folder | no sdd-skills folder | `Remove` last-skill case | same test | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-23 | US-05 A skill held alone is moved into its plugin's folder | clarify in sdd-skills with shared files; assistants still have it | `GitImportUseCase.Regroup` + `hub.Regroup` | `usecase_plugin_folder_test.go` TestGitImportUseCase_Regroup; `app_plugin_folder_test.go` "confirmed" | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-24 | US-05 Regroup shows the plan and changes nothing without confirming | preview listed clarify moving; nothing changed | `NewRegroupCommand` | `app_plugin_folder_test.go` "declined at a terminal" | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-25 | US-05 Edits are kept when moving | clarify keeps the developer's edits | `hub.Regroup` moves content | TestGitImportUseCase_Regroup; `hub` TestLibraryUseCase_Regroup | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-26 | US-05 Skills not from a plugin are left alone | search not in the preview, unchanged | Regroup origin filter | TestGitImportUseCase_Regroup "skills not from a plugin…" | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-27 | US-05 A skill whose source cannot be reached stays where it is | clarify stays with "could not be reached"; agent-docs moved | `repositoryPlacement` problem → Skipped | TestGitImportUseCase_Regroup "a skill whose source cannot be reached…" | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| BR-1 | Plugin folder name: plugin's name, or the repository's; a name used by another source or a skill held alone needs another | folder named after plugin/repository; taken names refused | `UpdateSourceVo.Folder`; `FolderTaken` | AC-1, AC-3, AC-4, AC-9..12 tests | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| BR-2 | Same source: same catalogue plugin, same repository and ref, or same installed plugin | those share a folder; others do not | `UpdateSourceVo.PluginSource`; adoption "installed …" source | AC-5, AC-11 tests; adoption source asserted | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| BR-3 | Shared files: every file of the plugin outside every skill folder | skill edits do not change the shared files; a shared edit does | `PluginTreeDomain.sharedDigests` | `skill` TestPluginTreeDomain_SharedFiles, SharedChangesFrom | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| BR-4 | Missing file: neither in the skill's folder nor in the kept plugin | such files are reported | `PluginTreeDomain.MissingFiles`, `keeps` | `skill` TestPluginTreeDomain_MissingFiles | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| BR-5 | Edited: library copy differs from last written; a change of whether a file may be run counts | edits incl. mode-only changes count | `treeDigests` runnable mark; `Matches` | `skill` TestFolderDomain_Matches | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| BR-6 | Removal: only that skill; folder goes with its last skill | as stated | `Remove` | AC-21/22 test | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| NFR-1 | Performance: importing and updating take no noticeably longer; only the skill's own scripts are read | no measurable slowdown | `ReachedPaths` reads scripts ≤ 256 KiB | — | no-test | produces-oracle | not run | not run | 🟡 partial | — |
| NFR-2 | Security: only read, never run; files outside the library never changed; installed plugin copied | no script runs; installed plugin unchanged | static reading only; copy placement | adoption test asserts the installed plugin unchanged; nothing asserts "never run" (no code path runs content) | no-test | produces-oracle | not run | not run | 🟡 partial | — |
| NFR-3 | Compatibility: macOS and Linux; layout kept exactly incl. whether files may be run | mode kept; works on both | copyTree keeps perm | ReplaceShared runnable test (macOS only run) | shallow | produces-oracle | not run | not run | 🟡 partial | — |

Notes:
- AC-7: the code refuses the second `review` and tells the developer to take it in under another name (`--as`); it does not ask. The test pins that refusal. This is the pre-existing rule for every same-name skill (unchanged by this branch); the PRD's "asked … as for any skill whose name is taken" describes it as a question. Either the PRD wording or the same-name rule should change.
- AC-10: the test checks that `--plugin-as` is named and nothing changed, not that the message names the folder "tools" (it does: `tools: the library already uses this folder name …`).
- AC-14: the hub test pins the preview note in a dry run; "imported anyway" and the overview/screen marks are proven on other skills, not on this scenario end to end.
- AC-18: the update preview line for a mode-only change is not asserted; only the hash difference and the runnable result after replacing.

## Orphans (code with no clause)

| Code | Description | Verdict |
|------|-------------|---------|
| `internal/skill/domain_folder.go` Matches / MatchesAs | A hash recorded before modes were counted still matches, so existing skills with runnable scripts are not flagged as edited after upgrading (ARCH §8). | undocumented in the PRD (documented in ARCH) |
| `internal/hub/vo.go` KeepsAlone | A plugin that is nothing but the skill itself keeps the skill held alone (ARCH §8). | undocumented in the PRD (documented in ARCH) |
| `internal/gitimport/usecase.go` Refresh | Shared files that are up to date produce no item, so `update` prints nothing about them. | undocumented |
| `internal/gitimport/usecase_regroup.go` | regroup also moves skills taken in from an installed plugin, using the installed copy. | undocumented (consistent with US-05 "came from a plugin") |

No orphan matches an Out of Scope item: imports and updates never move skills held alone; generated, linked and assistant skills keep their place; instructions are not read; shared files are never run.

## Summary

- Conforms: 28/36 clauses ✅ (78%)
- Violations: AC-7 (pre-existing same-name rule refuses instead of asking)
- Mis-asserted: AC-10, AC-14, AC-18
- Partial: NFR-1, NFR-2, NFR-3
- Gaps: none
- Unclear: none
- Orphans: 4 (none out of scope)
- Jev: not run (`jev_audit.py --check` fails with ModuleNotFoundError: jev_client — the missing shared helper this feature is about)
- Needs James: AC-7 (violation) — change the PRD wording to "refused with a hint to take it in under another name", or make same-name imports ask
