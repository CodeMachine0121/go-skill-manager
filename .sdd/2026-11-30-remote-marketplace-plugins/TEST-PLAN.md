# Test Plan — Bundles Listed by a Catalogue

**Mode:** code-first

Oracle frozen before BUILD. Messages are the PRD's sentences; `<reason>` is the download error text.

## skill — reading a marketplace

| ID | Story | Case | Expected outcome | Status |
|----|-------|------|------------------|--------|
| C1 | US-02 | string source `"./plugins/one"` (folder exists) | local place, path `<root>/plugins/one` | done |
| C2 | US-02 | string source to a missing folder / outside the repository | unsupported, reason `the folder plugins/missing does not exist` / `outside the repository` | done |
| C3 | US-02 | `{"source":"github","repo":"bob/tdd-plugin"}` | repository place, URL `https://github.com/bob/tdd-plugin.git`, no ref, no sub-folder | done |
| C4 | US-02 | `{"source":"url","url":"https://gitlab.com/carol/review.git"}` | repository place with that URL | done |
| C5 | US-02 | `{"source":"git-subdir","url":"…/x/y.git","path":"plugins/docs"}` | repository place, sub-folder `plugins/docs` | done |
| C6 | US-02 | `ref: "v1.2"`; `ref` + `sha` | ref `v1.2`; ref = the sha when both are given | done |
| C7 | US-02 | `{"source":"npm","package":"lint"}` and an unknown form | unsupported, reason `not kept in a repository` | done |
| C8 | US-01 | marketplace lists tdd, review, docs (with descriptions) | `Marketplace()` found; plugins in file order with names, descriptions | done |
| C9 | US-01 | same plugin name listed twice | first entry kept, second dropped | done |
| C10 | US-01 | marketplace with `plugins: []` / unreadable file | not found | done |
| C11 | US-04 | `InspectBundle("tdd")` on a folder with `commands/go.md` | command named `tdd--go` | done |

## gitimport — choosing and importing

| ID | Story | Case | Expected outcome | Status |
|----|-------|------|------------------|--------|
| C55 | US-01 | Fetch a marketplace listing one plugin | kind marketplace; `Bundles` holds that one plugin; Plugins step shown with it ticked | done |
| C12 | US-01 | Fetch a marketplace listing tdd, review, docs | kind marketplace; `Bundles` tdd, review, docs (supported, with descriptions); no skills offered yet | done |
| C13 | US-01 | ChooseBundles tdd + review | only tdd's and review's repositories downloaded; their skills offered | done |
| C14 | US-01 | ChooseBundles with no names | every supported plugin downloaded and offered | done |
| C15 | US-01 | ChooseBundles `lint` (not listed) | `ErrBundleNotListed`, message contains `lint is not listed in the catalogue; it lists: tdd, review`; nothing downloaded | done |
| C16 | US-01 | chosen plugin holds no skills and no slash commands | `ErrNoSkillsFound`; library unchanged | done |
| C17 | US-02 | tdd in GitHub `bob/tdd-plugin` with `red-green` and hooks | `red-green` offered; excluded parts list `hooks` | done |
| C18 | US-02 | review at a URL on another site with `pr-review` | `pr-review` offered | done |
| C19 | US-02 | docs = folder `plugins/docs`; repository also has `other` outside it | only `write-docs` offered | done |
| C20 | US-02 | tdd fixed to `v1.2` | download asked for ref `v1.2`; imported `red-green` has the `v1.2` content | done |
| C21 | US-02 | marketplace has local plugin `local` and remote `tdd` | both listed; skills of both offered together | done |
| C22 | US-02 | plugin source is the marketplace's own repository | offered as local; the repository is downloaded once (by Fetch only) | done |
| C23 | US-02 | chosen `suite` is itself a marketplace (`carol/suite`) | nothing from it offered; notice `suite is another catalogue; import carol/suite on its own` | done |
| C24 | US-02 | `lint` kept in a package store | listed, `Supported` false, reason `not supported: not kept in a repository`; ChooseBundles with no names skips it | done |
| C25 | US-03 | tdd + review chosen, review unreachable | preview offers tdd's skills; `Unreachable` = review with `<reason>` | done |
| C26 | US-03 | import after skipping review | tdd's chosen skills in the library; nothing from review | done |
| C27 | US-03 | tdd + review chosen, both unreachable | `ErrBundlesUnreachable`; message names tdd and review each with its reason | done |
| C28 | US-02 | import a skill from tdd | origin: repository `https://github.com/bob/tdd-plugin.git`, sub-folder `skills/red-green`, commit of that download, marketplace = catalogue URL, bundle `tdd` | done |
| C29 | US-04 | tdd and review both hold `checklist`, both chosen | one `checklist` in the library; import error `ErrSkillExists` for the other | done |
| C30 | US-04 | tdd and review both have slash command `go` | library holds `tdd--go` and `review--go` | done |

## gitimport — refresh

| ID | Story | Case | Expected outcome | Status |
|----|-------|------|------------------|--------|
| C31 | US-05 | tdd's repository has new `red-green`, not edited | item updated, message `red-green updated to 2222222`; library content is the new one | done |
| C32 | US-05 | nothing changed | item up-to-date, message `red-green is up to date` | done |
| C33 | US-05 | marketplace now places tdd in `dave/tdd` | notice `tdd moved to dave/tdd`; content from `dave/tdd`; recorded repository is `dave/tdd`'s URL | done |
| C34 | US-05 | marketplace now fixes tdd to `v1.0` (was latest) | notice `tdd now follows v1.0 instead of the latest version`; download asked for ref `v1.0`; content is v1.0's | done |
| C35 | US-05 | tdd no longer listed | item not-listed, message `red-green kept: tdd is no longer listed in the catalogue`; library unchanged | done |
| C36 | US-05 | marketplace unreachable | every skill of it unreachable, message `<skill>: <reason>`; library unchanged | done |
| C37 | US-05 | marketplace reachable, tdd's repository unreachable, review's changed | `red-green` unreachable with reason; `pr-review` updated | done |
| C38 | US-05 | developer edited `red-green`, tdd changed | keep policy: kept-local-edits, content unchanged; ask policy: conflict | done |
| C54 | US-05 | developer edited `red-green`, tdd changed, overwrite asked for (policy, and `update` answered `o`) | item updated; library content is the repository's new version | done |
| C39 | US-05 | generated `tdd--go` whose plugin moved | rebuilt from the new place's command; recorded repository is the new one | done |

## cli — `add` and `update`

| ID | Story | Case | Expected outcome | Status |
|----|-------|------|------------------|--------|
| C40 | US-01 | `add <catalogue> --plugins review --yes` | not asked; only review downloaded; its skills imported | done |
| C41 | US-01 | no `--plugins`, interactive | asked `Plugins to import:` with every supported plugin ticked | done |
| C42 | US-01 | no `--plugins`, not interactive | every supported plugin downloaded | done |
| C43 | US-02 | catalogue lists an unsupported plugin | output line `lint: not supported: not kept in a repository` | done |
| C44 | US-03 | review unreachable, interactive, developer answers skip | tdd's skills imported; output `review was skipped: it could not be downloaded` | done |
| C56 | US-03 | review unreachable, skipped; tdd offers alpha and beta, developer chooses only alpha | alpha imported, beta not; output `review was skipped: it could not be downloaded` | done |
| C45 | US-03 | review unreachable, interactive, developer answers cancel | `ErrImportCancelled`; library unchanged | done |
| C46 | US-03 | review unreachable, not interactive (or `--yes`) | `ErrImportCancelled`, message `Import cancelled: review could not be downloaded (<reason>)`; library unchanged | done |
| C47 | US-01 | `--plugins` on a repository that is not a marketplace | error `ErrNotMarketplace`; nothing imported | done |
| C48 | US-05 | `update` prints refresh notices | notice lines printed before item lines | done |

## tui — import card

| ID | Story | Case | Expected outcome | Status |
|----|-------|------|------------------|--------|
| C49 | US-01 | Fetch returns a marketplace | card goes to a `Plugins` step listing every plugin, supported ones ticked | done |
| C50 | US-01 | untick docs, enter | ChooseBundles gets tdd + review; card moves to the Skills step | done |
| C51 | US-02 | unsupported plugin row | shown with its reason; space does not tick it | done |
| C52 | US-03 | ChooseBundles reports review unreachable | card asks `Skip review` / `Cancel import`; skip → Skills step without review; cancel → card closes, library unchanged | done |

## infrastructure — git

| ID | Story | Case | Expected outcome | Status |
|----|-------|------|------------------|--------|
| C53 | US-02 | Clone with a 40-character commit hash as ref (local bare repository, hash of an older commit) | returns that hash; checked-out content is that commit's | done |
