# Contract Traceability Matrix — tui-plugin-update

Contract: PRD.md
Design map: ARCH.md
Implementation: `internal/skill`, `internal/gitimport`, `internal/tui`
Oracle: Acceptance Criteria — 33 clauses (26 acceptance scenarios, 4 business rules, 3 non-functional requirements; "Analytics: N/A" skipped)

> Static conformance audit: each clause's expected outcome comes from the PRD; tests and code were judged against it
> independently. It does not execute invented scenarios. Jev was **not run** (the audit helper could not load its
> client module), so every Status below is Claude's shadow verdict alone. The oracles were written by the same
> session that implemented the feature.

## Clauses

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-1 | A catalogue plugin is one update source | One source named after the plugin, with its skill count and its catalogue | `internal/gitimport/vo.go:160` | `internal/gitimport/usecase_update_test.go:36`<br>`internal/tui/model_update_test.go:74` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-2 | Another repository is one update source | One source named `owner/repo` with its skill count, no catalogue | `internal/gitimport/vo.go:160` | `internal/gitimport/usecase_update_test.go:51`<br>`internal/tui/model_update_test.go:74` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-3 | Two plugins of one catalogue are two update sources | Two sources, each naming the same catalogue | `internal/gitimport/vo.go:160` | `internal/gitimport/usecase_update_test.go:62` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-4 | A skill made from a slash command belongs to its plugin | Counted in the plugin's source; not a source of its own | `internal/gitimport/vo.go:160` | `internal/gitimport/usecase_update_test.go:36` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-5 | Skills not imported from a repository are not listed | Only the plugin's source listed; skills taken in from an assistant or a folder absent | `internal/gitimport/vo.go:160` | `internal/gitimport/usecase_update_test.go:72` | shallow | produces-oracle | not run | not run | 🟠 mis-asserted | — |
| AC-6 | Nothing to update | No list; status "Nothing imported from a repository to update" | `internal/tui/model_update.go:322` | `internal/tui/model_update_test.go:93` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-7 | One source has a newer version | Status "1 update available · press U"; marks "update available" / "up to date" | `internal/gitimport/usecase_update.go:39`<br>`internal/tui/view.go:321` | `internal/tui/model_update_test.go:74` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-8 | Everything is up to date | No update hint; every source "up to date" | `internal/tui/view.go:321` | `internal/tui/model_update_test.go:103`<br>`internal/gitimport/usecase_update_test.go:150` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-9 | The list opens before the check finishes | "checking…", tickable, mark changes when the check finishes | `internal/tui/model_update.go:186` | `internal/tui/model_update_test.go:111` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-10 | A repository cannot be reached | "unreachable" with reason; others by their outcome; no error in the status line | `internal/gitimport/usecase_update.go:39`<br>`internal/tui/model_update.go:186` | `internal/tui/model_update_test.go:130`<br>`internal/gitimport/usecase_update_test.go:168` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-11 | A plugin is no longer listed | "no longer listed", cannot be ticked; library unchanged | `internal/gitimport/usecase_update.go:39`<br>`internal/tui/model_update.go:58` | `internal/tui/model_update_test.go:130`<br>`internal/gitimport/usecase_update_test.go:176` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-12 | A plugin was moved | "update available (moved to dave/tdd)" | `internal/gitimport/usecase_update.go:39` | `internal/tui/model_update_test.go:130`<br>`internal/gitimport/usecase_update_test.go:183` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-13 | The marks follow an update | Updated source "up to date"; status count goes down | `internal/tui/model_update.go:354` | `internal/tui/model_update_test.go:161` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-14 | Reloading checks again | Every source "checking…" until a new check finishes | `internal/tui/model.go:193` | `internal/tui/model_update_test.go:74` | shallow | produces-oracle | not run | not run | 🟠 mis-asserted | — |
| AC-15 | Sources with a newer version start ticked | Newer ticked, others not | `internal/tui/model_update.go:49` | `internal/tui/model_update_test.go:74` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-16 | The changes are shown before anything changes | Changed skill "will be updated", others "up to date"; library unchanged | `internal/gitimport/usecase.go:195-215`<br>`internal/tui/model_update.go:223` | `internal/tui/model_update_test.go:161`<br>`internal/gitimport/usecase_update_test.go:278` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-17 | Confirming applies the update | Library copy matches the repository; status "Updated: prd" | `internal/tui/model_update.go:101`<br>`internal/tui/model_update.go:354` | `internal/tui/model_update_test.go:161` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-18 | Two sources in one confirmation | Both sources' skills shown and updated by one confirmation | `internal/gitimport/usecase.go:134` | `internal/tui/model_update_test.go:187`<br>`internal/gitimport/usecase_update_test.go:234` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-19 | A source that is up to date | "Nothing would change"; confirming changes nothing | `internal/tui/model_update.go:223` | `internal/tui/model_update_test.go:205` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-20 | Nothing ticked | "Choose at least one" | `internal/tui/model_update.go:58` | `internal/tui/model_update_test.go:205` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-21 | Stepping back from the changes | Library unchanged; list shown with the same ticks | `internal/tui/model_update.go:101` | `internal/tui/model_update_test.go:205` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-22 | All and none | All but "no longer listed" ticked; none ticks nothing | `internal/tui/model_update.go:58` | `internal/tui/model_update_test.go:130` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-23 | An edited skill is kept by default | "you edited it · kept", unticked; after confirming it is unchanged and the other skill updated | `internal/gitimport/usecase.go:221`<br>`internal/tui/model_update.go:223` | `internal/tui/model_update_test.go:229`<br>`internal/gitimport/usecase_update_test.go:308` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-24 | The developer chooses to replace an edited skill | Ticked edited skill replaced by the repository's version | `internal/gitimport/usecase.go:221`<br>`internal/tui/model_update.go:101` | `internal/tui/model_update_test.go:229`<br>`internal/gitimport/usecase_update_test.go:310` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-25 | Seeing the differences of an edited skill | "Files that differ: SKILL.md" | `internal/tui/model_update.go:101` | `internal/tui/model_update_test.go:229` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-26 | An edited skill with no newer version | Listed "up to date", cannot be ticked; stays the developer's | `internal/skill/domain_folder.go:61`<br>`internal/gitimport/usecase.go:211-215` | `internal/tui/model_update_test.go:268`<br>`internal/gitimport/usecase_update_test.go:314` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| BR-1 | Grouping: a catalogue plugin, or otherwise the repository and its branch or tag | Source per plugin; per repository + ref | `internal/gitimport/vo.go:160` | `internal/gitimport/usecase_update_test.go:29`<br>`internal/gitimport/usecase_update_test.go:110` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| BR-2 | Marks: update available / up to date / unreachable / no longer listed / checking… | Each mark from its condition, including an edited skill with a newer version | `internal/gitimport/usecase_update.go:39` | `internal/gitimport/usecase_update_test.go:134`<br>`internal/gitimport/usecase_update_test.go:343` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| BR-3 | Edited skills are kept unless ticked, when their source has a newer version of them | Kept / replaced / up to date as above | `internal/gitimport/usecase.go:205-230` | `internal/gitimport/usecase_update_test.go:298` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| BR-4 | The update reuses the existing refresh rules | Missing-upstream kept; catalogue moves followed | `internal/gitimport/usecase.go:114-160` | `internal/gitimport/usecase_refresh_marketplace_test.go:38`<br>`internal/gitimport/usecase_update_test.go:373` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| NFR-1 | Opening the screen is not slower: the overview appears without waiting for the check | Overview shown before checks run; checks never block | `internal/tui/model.go:90-100`<br>`internal/tui/model_update.go:277` | — | no-test | produces-oracle | not run | not run | 🟡 partial | — |
| NFR-2 | The update check changes nothing | No library or assistant change from a check | `internal/gitimport/usecase_update.go:34` | `internal/gitimport/usecase_update_test.go:395`<br>`internal/gitimport/usecase_update_test.go:134` | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| NFR-3 | macOS and Linux terminals | Works on both | — | — | no-test | produces-oracle | not run | not run | 🟡 partial | — |

### Notes

- **AC-5** — only a skill linked from a folder is tested; a skill taken in from an assistant goes through the same branch of `NewUpdateSourceVo` but no test pins it.
- **AC-14** — the test proves `r` re-checks (an old "up to date" is replaced by "update available"), but the screen's tests run commands synchronously, so the intermediate "checking…" after `r` is never observed.
- **NFR-1** — by construction (checks are separate commands issued after the overview message, and they do not set the busy line); no timing test.
- **NFR-3** — not exercised beyond the developer's macOS run; `make test-linux` exists but was not run for this audit.

## Orphans (code with no clause)

| Code | Description | Verdict |
|------|-------------|---------|
| `internal/gitimport/usecase.go:211-215` | `skillmgr update` (typed) now reports a skill whose upstream content did not change as "is up to date" instead of "updated to …", and no longer rewrites it | **violation (out-of-scope)**: PRD Out of Scope says "Changing how the update command behaves when typed". ARCH §8 accepted it as a shared rule; James to decide whether to keep it or amend the PRD. |
| `internal/tui/model_update.go:331-352` | Closing the card says "Update cancelled; nothing changed" | undocumented |
| `internal/tui/model_update.go:58-63` | Esc while the changes are being worked out closes the card | undocumented (PRD edge case says "nothing changes", which holds) |
| `internal/tui/model_update.go:268-297` | A source that appears after an import is checked without a reload | undocumented |

## Summary

- Conforms: 29/33 clauses ✅ (88%)
- Violations: none among clauses (one out-of-scope orphan, see above)
- Mis-asserted: AC-5, AC-14
- Partial: NFR-1, NFR-3
- Gaps: none
- Unclear: none
- Orphans: 4 (1 out-of-scope)
- Jev: not run (audit helper missing its client module)
- Needs James: the out-of-scope change to typed `update` output
