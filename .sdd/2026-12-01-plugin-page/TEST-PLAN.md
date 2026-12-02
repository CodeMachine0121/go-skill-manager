# Test Plan — Plugin Page: See and Manage a Plugin as a Whole

**Mode:** code-first

Expected outcomes are pinned from `PRD.md` only (Section 3 scenarios, Section 4 rules and edge cases). The example
library used throughout: plugin **sdd-skills** (listed in the marketplace alice/market) holding **clarify** and
**prd**; plugin **tools** installed by Claude Code holding **setup**; repository **team/kit** whose skill **review**
was taken in before plugin folders and is held alone.

| ID | Story | Case | Expected outcome | Status |
|----|-------|------|------------------|--------|
| C1 | US-01 | Plugins are listed with what they hold and how they stand | `List` returns sdd-skills and tools. sdd-skills: from `alice/market`, skills `[clarify prd]`, given counts Claude Code 2 / Codex 0 / Antigravity 0, automatic actions `on` in Claude Code. tools: from `installed in Claude Code`, skills `[setup]`. The card shows `sdd-skills`, `alice/market`, `clarify, prd`, `Claude Code 2/2`, `Codex 0/2`, and the automatic-action state | done |
| C2 | US-01 | Skills held alone are listed under the plugin they came from | `List` has a plugin from `team/kit` with skills `[review]` and held alone `[review]`; the card row shows `review` and `held alone` | done |
| C3 | US-01 | No plugins | With only a skill taken in from an assistant, `List` is empty and the card says exactly `No plugins in the library — press g to import one` | done |
| C4 | US-01 | Closing the card changes nothing | After `p` then `esc` the skill matrix is shown without the card, and the registry file is byte-for-byte unchanged and every assistant's skill folder lists the same entries | done |
| C5 | US-01 (§4 rule) | Which plugin a skill belongs to | A skill linked in from a project folder that is a plugin belongs to that plugin (named by its plugin manifest); a skill from a folder that is no plugin, or moved in from an assistant, belongs to no plugin; a skill kept in a plugin folder belongs to that folder's plugin, named after the folder | done |
| C6 | US-02 | Remove a plugin and everything it set up | The preview lists deleting clarify, deleting prd with the plugin folder sdd-skills, removing both Claude Code connections and turning off the automatic actions of sdd-skills in Claude Code; after confirming, clarify and prd are not in the library, `~/.claude/skills/clarify` and `prd` are gone, Claude Code's settings hold no sdd-skills action, and `~/.skills/sdd-skills` is gone | done |
| C7 | US-02 | Cancelling the removal changes nothing | Cancelling at the plan dialog leaves clarify and prd in the library and both Claude Code connections in place; status `Cancelled; nothing changed` | done |
| C8 | US-02 | A linked skill only leaves the library | prd is not in the library; its project folder and its `SKILL.md` still exist | done |
| C9 | US-02 | Skills held alone go with their plugin | Removing team/kit leaves review out of the library and its folder `~/.skills/review` gone | done |
| C10 | US-02 | Remove a plugin from the command line (question) | Interactive run asks exactly `Remove the 2 skills of sdd-skills from the library and from every assistant?`; answering yes removes both; answering no prints `Nothing changed.` and removes nothing | done |
| C11 | US-02 | Remove from the command line with the no-questions option | `--yes` asks nothing and removes both skills | done |
| C12 | US-02 | Remove from the command line with the preview option | `--dry-run` lists the deletions and leaves both skills in the library | done |
| C13 | US-02 | Unknown plugin is refused | `remove --plugin ghost` fails with a message containing `ghost is not a plugin in the library`; nothing changes | done |
| C14 | US-02 | Naming a skill and a plugin at once is refused | `remove clarify --plugin sdd-skills` fails with `name a skill or a plugin, not both`; nothing changes | done |
| C15 | US-02 (§4 edge) | Nobody to answer without the no-questions option | Non-interactive `remove --plugin sdd-skills` fails with the confirmation-required error and `(run again with --yes)`; nothing is removed | done |
| C16 | US-02 (§4 rule) | Two plugins share a name | The command fails, naming both plugins with where each came from; nothing changes | done |
| C17 | US-02 (§4 edge) | A step fails part-way | When one connection cannot be removed, the removal fails and every skill, connection and the plugin folder are as before | done |
| C18 | US-03 | Give a plugin to an assistant | The preview lists connecting clarify and prd to Codex and turning on the automatic actions of sdd-skills in Codex, with the note that Codex runs them only after you trust them; afterwards `~/.codex/skills/clarify` and `prd` point to the library | done |
| C19 | US-03 | Only missing skills are given | Only prd is connected; the report lists no change and no skip for clarify; clarify's link is unchanged | done |
| C20 | US-03 | Nothing to give | The developer is told `Codex already has every skill of sdd-skills`; the report has no change and the registry is unchanged | done |
| C21 | US-03 | A skill the assistant has its own copy of is skipped | clarify is connected to Codex; prd is skipped with the reason `Codex already has its own prd; skipped`; Codex's own prd is untouched | done |
| C22 | US-03 | Take a plugin away from an assistant | Claude Code has neither clarify nor prd, the automatic actions of sdd-skills are turned off in Claude Code, and both are still in the library | done |
| C23 | US-03 | Give a plugin from the command line | `link --plugin sdd-skills --to codex` leaves Codex with clarify and prd | done |
| C24 | US-03 | Take a plugin away from the command line | `unlink --plugin sdd-skills --from claude` leaves Claude Code with neither; both are still in the library | done |
| C25 | US-03 (§4 rule) | Taking away from an assistant that has none | The developer is told `Codex has no skill of sdd-skills`; nothing changes | done |
| C26 | US-03 (§5) | On the card, space gives a plugin, or takes it away when the assistant has all of it | Space on Codex (0/2) opens the plan dialog for giving; space on Claude Code (2/2) opens the plan dialog for taking away; confirming does it and the card shows the new counts | done |
| C27 | US-04 | Update opens with only this plugin chosen | `U` on a plugin with a newer version opens the update card with that plugin ticked and every other source unticked; an edited skill shows as kept | done |
| C28 | US-04 | Up to date | The developer is told `<plugin> is up to date` and no update card opens | done |
| C29 | US-04 | Source cannot be reached | The developer is told `<plugin> cannot be reached`; no update card opens and nothing changes | done |
| C30 | US-04 | A plugin installed by an assistant cannot be updated here | The developer is told `tools came from a plugin an assistant installed; update it in that assistant` | done |
| C31 | US-01 (§5) | The help card lists the plugin key | The help card shows `p` with `plugins` | done |

## Deviations from ARCH

- **Plugin identity is a value constructor in `hub`, not a use-case method in `gitimport`.** ARCH originally named
  `(*GitImportUseCase).PluginOf`. The rule needs no state of the use case, and moving `NewPluginIdentityVo` together
  with `NewUpdateSourceVo` into `internal/hub/vo_plugin_identity.go` (2026-12-02) keeps plugin identity next to
  `hub.LibrarySkillDto` and removes `plugins`' dependency on `gitimport`. It is therefore
  `hub.NewPluginIdentityVo(hub.LibrarySkillDto)`, still the one place that decides plugin membership.
- **`SkillsRemovalRequest` carries `Confirmed`.** ARCH lists `{Skills, DryRun}` but also says the confirmation rule
  for owned skills applies to the batch as a whole, which needs the field.
- **No separate `UpdateSource` method on the plugins use case.** ARCH lists one; `PluginDto` already carries the
  update source key or the reason it has none, which is all the card needs.
- **`hub/cli.go` takes the plugins use case in the CLI commit.** The command constructors changed signature, so
  `cmd/skillmgr/app.go` passes it there to keep that commit building; the screen wiring is its own commit.
- **Batch connect and disconnect leave quietly what needs no change.** A skill an assistant already has (give) or
  does not have (take away) is neither a change nor a skip in the batch report, so "only missing skills are given"
  reports only what is done, and an empty report is what the caller words as "nothing to give / take away".

## Results

- Every case is covered by a test: hub batch operations (`internal/hub/usecase_batch_test.go`), plugin identity
  (`internal/gitimport/vo_test.go`), the plugins feature (`internal/plugins/*_test.go`), the commands
  (`internal/hub/cli_*_test.go`, `cmd/skillmgr/app_plugin_page_test.go`) and the card (`internal/tui/model_plugins*_test.go`).
- Falsified by hand (the project has no mutation tool): 67 mutants over the changed code, all killed after three
  tests were strengthened (an empty change must not save the registry; the plugin domain test's input order; a real
  give must not print "nothing to give").
- Coverage of changed statements, per slice, measured with `go test -coverprofile` against the diff: 100%.

## Oracle check

Jev compared each pinned outcome with its scenario's `Then`: 5 `ok`, 19 `review`. Reviewed by hand:

- `invented` rows add concrete detail the PRD leaves to the implementation — file paths, the existing wording of
  skip reasons and plan lines, the update card's tick boxes — and contradict no `Then`; kept.
- `weaker` on C10–C12 is the one command-line scenario split into three cases; together they cover its `Then`.
- `weaker` on C4: strengthened to assert every assistant folder as well as the library.
