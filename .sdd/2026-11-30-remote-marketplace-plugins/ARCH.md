# Bundles Listed by a Catalogue — Architecture Design

**Status:** Confirmed — updated during implementation (refresh notices instead of extra statuses; `RebuildRequest.Origin` instead of a command path)
**Source PRD:** `.sdd/2026-11-30-remote-marketplace-plugins/PRD.md`
**Tech context:** Go 1.27 · package by feature under `internal/` · cobra CLI · Bubble Tea TUI · rules in `.claude/rules/` · builds on `.sdd/2026-11-28-skill-hub/ARCH.md`

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** when a downloaded repository holds a `marketplace.json`, list its plugins with where each lives (inside the repository, another git repository, a folder of one, optionally fixed to a ref or commit), download only the plugins the developer chooses, offer their skills and slash commands through the existing import, and record enough origin that `skillmgr update` can re-read the marketplace and refresh each skill from the plugin's *current* place.
- **Guiding principle:** **one value owns "where a plugin lives".** `skill.PluginSourceVo` is the only code that understands the marketplace `source` forms; everything downstream (choosing, downloading, recording, refreshing) works on its normalised shape. A new source form (a new host shorthand, a new assistant's marketplace format) is then a change in one parser, and an unsupported form degrades to "listed, not supported" instead of breaking the import. `hub.LibraryUseCase` stays the only writer of the library, as in the skill-hub design.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `internal/skill` | **Modify / Add** | Read a marketplace listing *with places*: `SourceTreeDomain.Marketplace()`, `MarketplaceVo`, `PluginSourceVo`. Export bundle inspection (`InspectBundle`) so a single chosen plugin folder can be inspected under the plugin's name. `Inspect()` keeps its current meaning (used by `adoption` for local folders). |
| `internal/gitimport` | **Modify / Add** | `Fetch` returns the plugin list for a marketplace; new `ChooseBundles` downloads the chosen plugins and fills the preview with their skills; `Import` records per-skill plugin origin; `Refresh` re-reads the marketplace first. New `MarketplaceDomain` resolves plugin places against the marketplace's own repository and compares them with a recorded origin. |
| `internal/hub` | **Modify** | `OriginVo` / `OriginRecord` gain `Marketplace`, `MarketplaceReference`, `BundlePath`; `RebuildRequest` gains an optional `Origin` (where the slash command lives now) so a generated skill whose plugin moved can be rebuilt from its new place. No change to planning, rollback or connections. |
| `internal/infrastructure/git` | **Modify** | `Clone` accepts a full commit hash as `ref` (a marketplace may pin a plugin to a `sha`). |
| `internal/cli` (`add`) | **Modify** | `--plugins` flag; choose plugins (flag → ask with all ticked → all); ask skip / cancel for plugins that could not be downloaded, cancel when nobody can be asked. |
| `internal/gitimport/cli.go` (`update`) | **Modify** | Print the refresh notices (moved, fixed to another version) before the items. |
| `internal/tui` (import card) | **Modify** | A "Plugins" step between Repository and Skills, shown only for marketplaces; a skip / cancel question when plugins could not be downloaded. |
| `DESIGN.md` §2.2, §4.2, §6 | **Modify** | Registry origin fields, marketplace import and refresh behaviour, `--plugins`. |
| `internal/adoption` | **Not touched** | Taking in a local folder keeps using `Inspect()`; following remote plugins from a local folder is out of scope. |
| `hub` planning / rollback / name rules | **Not touched** | Same-name skills in one batch are already rejected with `ErrSkillExists` while the rest are kept — exactly US-04. |
| `internal/inventory` | **Not touched** | `ls` already shows the source repository; a plugin's repository is just that. |

---

## 3. New Classes / Modules

| Name | Kind | Responsibility (purpose) | Collaborators | Satisfies (PRD scenario) |
| :--- | :--- | :--- | :--- | :--- |
| `skill.PluginSourceVo` | Value | Normalise one marketplace `source` into a place: `PluginSourceLocal{Path}`, `PluginSourceRepository{URL, Ref, Subpath}` or `PluginSourceUnsupported{Reason}`. Understands the string form, `github` (`repo`), `url`, `git-subdir` (`url`/`repo` + `path`), with `ref` / `sha` (`sha` wins). Built by `NewPluginSourceVo(raw json.RawMessage, root string)`. | — | US-02 all; US-01 "with every bundle ticked" (supported only) |
| `skill.MarketplaceVo` / `MarketplacePluginVo` | Value | The listing: plugins in file order, each with name, description and `PluginSourceVo`; duplicate names keep the first. | `PluginSourceVo` | US-01 all; PRD edge "same bundle name twice" |
| `SourceTreeDomain.Marketplace()` | Domain method | Read `.claude-plugin/marketplace.json` or `.agents/plugins/marketplace.json`; `found` only when it lists at least one plugin (keeps today's fix: an empty or unreadable listing is no marketplace). | `MarketplaceVo` | US-01; US-02 "another catalogue" (used on a downloaded plugin) |
| `SourceTreeDomain.InspectBundle(name)` | Domain method | Export of today's `inspectBundle`: skills, slash commands (named `<name>--<command>`) and excluded parts of one plugin folder. | `FolderDomain`, `CommandDomain` | US-02 #1–#3; US-04 #2 |
| `gitimport.MarketplaceDomain` | Domain | Built from a `MarketplaceVo` and the marketplace's own `ReferenceVo`. `Bundles() []BundleChoiceDto` (what the developer sees); `Place(name) (BundlePlaceVo, bool)` resolving a repository source that points at the marketplace's own repository to a local place; `Compare(origin hub.OriginVo) PlaceChangeVo` (same / moved / re-pinned / not listed); `Follow(origin, change)` rewrites an origin to the plugin's current place (repository, ref, folder, and a generated skill's slash-command file). | `skill.MarketplaceVo`, `ReferenceVo` | US-02 #5, #6; US-05 #3–#5 |
| `gitimport.BundlePlaceVo` | Value | A resolved place: local folder in the marketplace download, or `{URL, Ref, Subpath}`; `CacheKey()` includes the ref so two pins of one repository do not share a download. | `ReferenceVo` | US-02 #4; NFR "downloaded at most once" |
| `GitImportUseCase.ChooseBundles` | Use-case method | `ChooseBundles(ctx, BundleChoiceRequest{Preview, Bundles []string}) (ImportPreviewDto, error)`: validate names (`ErrBundleNotListed`, listing the names), empty = every supported plugin; download each distinct place once; inspect each plugin (`Marketplace()` found → notice "another catalogue"); return the preview with `Skills`, `Commands`, `Excluded`, `Unreachable []BundleProblemDto`, `Notices []BundleProblemDto`. All chosen unreachable → `ErrBundlesUnreachable`; nothing offered → `ErrNoSkillsFound`. Never asks: the caller decides skip / cancel from `Unreachable`. | `iGitRepositoryProxy`, `MarketplaceDomain`, `skill.SourceTreeDomain` | US-01 #1, #3–#7; US-02 all; US-03 all |
| `gitimport.ErrBundleNotListed`, `ErrBundlesUnreachable`, `ErrImportCancelled` | Errors | Module errors for the CLI / TUI to map to messages and exit codes. | — | US-01 #6; US-03 #3, #4 |

> Depth check: the CLI and the TUI make the same two calls they make today plus one (`Fetch` → `ChooseBundles` → `Import`), and only for marketplaces. Downloading, de-duplicating places, self-reference, nested marketplaces and per-skill origin are all hidden inside `ChooseBundles` / `Import`. The only decision left to callers is the one the PRD gives to the developer: skip or cancel.

---

## 4. Modified Components

| Component | Current role | Change needed |
| :--- | :--- | :--- |
| `gitimport.ImportPreviewDto` | What a repository offers | Add `Bundles []BundleChoiceDto` (name, description, place text, `Supported`, `Reason`), `Unreachable`, `Notices`; keep `Kind = SourceKindMarketplace` for marketplaces. |
| `gitimport.ImportableDto` | One skill / command offered | Add `Origin importableOriginVo` (repository URL, ref, commit, subpath inside that repository, plugin name, plugin path) so `Import` records the plugin's repository, not the marketplace's. |
| `GitImportUseCase.Fetch` | Download + `Inspect()` | After download, `Marketplace()` first: found → return the plugin list (no skills yet). Otherwise unchanged. |
| `GitImportUseCase.Import` | Build admissions from the preview | Take repository / ref / commit / subpath from each `ImportableDto.Origin` when set; also fill `Marketplace`, `MarketplaceReference`, `Bundle`, `BundlePath`. |
| `GitImportUseCase.Refresh` | Group by repository + ref, clone, compare | Skills whose origin has `Marketplace` are grouped by marketplace first: clone it, build `MarketplaceDomain`, `Compare` each skill's origin. Not listed → `StatusNotListed` (kept). Moved / re-pinned → `MarketplaceDomain.Follow` rewrites the origin to the new place and a line is added to `RefreshReportDto.Notices` (once per plugin); the item keeps reporting the content outcome. Implemented in `refreshMarketplace`, which downloads each plugin place once and reuses `refreshSkill`. Marketplace unreachable → every skill of it `StatusUnreachable`. Then the existing per-repository refresh runs on the (possibly rewritten) origins, so edit detection, keep / overwrite / ask, and missing-upstream are reused unchanged. Skills without `Marketplace` (older records) refresh exactly as today. |
| `hub.OriginVo` / `OriginRecord` | Where a skill came from | Add `Marketplace`, `MarketplaceReference`, `BundlePath` (`omitempty`, so old registries read unchanged). |
| `hub.RebuildRequest` | Rebuild a generated skill | Add `Origin *OriginVo` (optional): when set, it replaces the recorded origin (keeping the fingerprint the skill was built from) and the skill is rebuilt from that slash-command file if it changed. |
| `infrastructure/git.GitRepositoryProxy.Clone` | `clone --depth 1 --branch ref` | When `ref` is a 40-character hash: shallow clone, then `fetch --depth 1 origin <sha>` and `checkout`; fall back to a full clone + checkout when the server refuses fetching by hash. |
| `cli.addFlow.addFromRepository` | Fetch → choose skills → assistants → apply | For a marketplace: print unsupported plugins, choose plugins (`--plugins` → ask with all ticked → all), `ChooseBundles`; if `Unreachable`: interactive and not `--yes` → `Select` skip / cancel, otherwise return `ErrImportCancelled` listing each plugin and reason. `--plugins` on a repository that is not a marketplace → error. |
| `tui.importModel` | Repository → Skills → Assistants → Review | `stepPlugins` after Repository when `preview.Kind` is a marketplace; unsupported rows dimmed with the reason; a modal line "Skip <plugin> / Cancel import" when `Unreachable` is not empty; while downloading, the waiting text names the plugins. |
| `gitimport/cli.go` (`update`) | Print refresh items | Print `RefreshReportDto.Notices` before the items. |

---

## 5. Component Relationships

```mermaid
flowchart TD
    CLI[cli add] --> Fetch
    TUI[tui import card] --> Fetch
    Fetch[GitImportUseCase.Fetch] --> Tree[skill.SourceTreeDomain.Marketplace]
    Tree --> Source[skill.PluginSourceVo]
    CLI --> Choose[GitImportUseCase.ChooseBundles]
    TUI --> Choose
    Choose --> MD[gitimport.MarketplaceDomain]
    Choose --> Git[(iGitRepositoryProxy)]
    Choose --> Bundle[skill.SourceTreeDomain.InspectBundle]
    CLI --> Import[GitImportUseCase.Import]
    TUI --> Import
    Import --> Hub[hub.LibraryUseCase.Admit]
    Update[update command] --> Refresh[GitImportUseCase.Refresh]
    Refresh --> MD
    Refresh --> Git
    Refresh --> Replace[hub.LibraryUseCase.Replace / Rebuild]
```

---

## 6. Extensibility & Handoff Notes

- **Most likely next requirement:** another marketplace `source` form or another assistant's marketplace file (for example a new host shorthand, or Codex adding fields), or "also follow a nested marketplace".
- **Where it lands:** `skill.NewPluginSourceVo` (source forms) and the `marketplaceManifests` list in `domain_source_tree.go` (file locations). A nested marketplace would be one more branch in `ChooseBundles` where it currently produces a notice.
- **How to add it:** add a case to `NewPluginSourceVo` that returns `PluginSourceRepository` (or a new kind with its own download path) plus a table row in its test; callers do not change. Unknown forms already return `PluginSourceUnsupported` with a reason, so a new format never breaks an import.
- **Patterns applied & why:** a normalising value object at the boundary of the file format (one parser, many consumers); a domain object (`MarketplaceDomain`) for the two place decisions that both import and refresh need (self-reference, comparison with a recorded origin) so they cannot drift apart.
- **Do not hardcode:** the marketplace's own repository when deciding self-reference — compare normalised `ReferenceVo`s (scheme, host, owner, repository, trailing `.git` ignored), never string equality of URLs.
- **Known debt / deferred:** cancelling an import keeps the downloads in the cache (they are replaced on the next download, and generated skills are rebuilt from them); skills imported from a marketplace before this change keep refreshing from their recorded repository because they lack `Marketplace`.

---

## 7. Traceability

| PRD Scenario | Fulfilled by |
| :--- | :--- |
| US-01 The developer chooses some of the listed bundles on the screen | `Fetch` (plugin list) + `tui.importModel` `stepPlugins` + `ChooseBundles` (only chosen downloaded) |
| US-01 A catalogue with one bundle still offers the bundle | `Fetch` returns the list for any marketplace with ≥1 plugin; `stepPlugins` always shown for marketplaces |
| US-01 Bundles named up front are taken without asking | `cli.addFlow` `--plugins` → `ChooseBundles{Bundles}` |
| US-01 Without a choice up front the developer is asked, with every bundle ticked | `cli.addFlow.chooseNames` (all ticked) |
| US-01 With nobody to ask every bundle is taken | `cli.addFlow` non-interactive → `ChooseBundles{Bundles: empty}` = every supported plugin |
| US-01 A named bundle the catalogue does not list | `ChooseBundles` → `ErrBundleNotListed` with the listed names; nothing downloaded |
| US-01 The chosen bundles hold no skills | `ChooseBundles` → `ErrNoSkillsFound` |
| US-02 A bundle in a GitHub repository | `PluginSourceVo` (`github`) + `ChooseBundles` download + `InspectBundle` (excluded parts) |
| US-02 A bundle in a repository on another site | `PluginSourceVo` (`url`) + `ChooseBundles` |
| US-02 A bundle that is one folder within a repository | `PluginSourceVo` (`git-subdir` / `path`) + `InspectBundle` on the sub-folder |
| US-02 A bundle fixed to a version | `PluginSourceVo` (`ref` / `sha`) + `GitRepositoryProxy.Clone` (hash support) + `BundlePlaceVo.CacheKey` |
| US-02 Bundles inside and outside the catalogue's repository are offered together | `MarketplaceDomain.Bundles` + `ChooseBundles` merging local and downloaded plugins |
| US-02 A bundle that points back at the catalogue's own repository | `MarketplaceDomain.Place` (self-reference → local, no second download) |
| US-02 A chosen bundle that is itself another catalogue | `ChooseBundles` (`Marketplace()` found on the plugin → `Notices`) |
| US-02 A bundle kept somewhere other than a repository | `PluginSourceUnsupported` → `BundleChoiceDto{Supported: false, Reason}`; dimmed in TUI, listed in CLI |
| US-03 The developer is asked what to do | `ChooseBundles.Unreachable` + `cli.addFlow` `Select` / `tui` skip-or-cancel line |
| US-03 The developer skips the bundle | preview without the skipped plugin → `Import`; result mentions the skipped plugin |
| US-03 Nobody can be asked | `cli.addFlow` → `ErrImportCancelled`; `Import` never called |
| US-03 No chosen bundle can be downloaded | `ChooseBundles` → `ErrBundlesUnreachable` (reasons per plugin) |
| US-04 Two chosen bundles hold a skill of the same name | existing `hub.LibraryUseCase.Admit` (`ErrSkillExists` for the second, others kept) |
| US-04 Same-name slash commands do not clash | `InspectBundle(name)` → `CommandDomain.GeneratedName(bundle)` |
| US-05 The bundle's repository has new changes | `Refresh` → existing `refreshSkill` → `hub.Replace` |
| US-05 Nothing changed | `Refresh` → `StatusUpToDate` |
| US-05 The catalogue moved the bundle | `MarketplaceDomain.Compare` → moved → `Follow` rewrites the origin → notice `tdd moved to …` + refresh |
| US-05 The catalogue fixed the bundle to another version, even an older one | `MarketplaceDomain.Compare` → re-pinned → notice `tdd now follows … instead of …` + refresh at the pinned ref |
| US-05 The bundle is no longer listed | `MarketplaceDomain.Compare` → not listed → `StatusNotListed`, library unchanged |
| US-05 The catalogue cannot be reached | `Refresh` marketplace clone fails → `StatusUnreachable` for each of its skills |
| US-05 One bundle's repository cannot be reached | existing per-repository `refreshRepository` → `StatusUnreachable` for that plugin only |
| US-05 The developer edited the skill and the bundle changed too | existing `refreshSkill` edit detection + `EditPolicy` |

---

## 8. Risks & Open Decisions

- **Risks / trade-offs:**
  - Fetching a commit by hash needs server support; GitHub allows it, some servers do not. The proxy falls back to a full clone, which is slower but correct.
  - Marketplace formats are not formally versioned; unknown `source` forms are listed as unsupported rather than failing.
  - Refresh now clones the marketplace as well as each plugin repository: one extra download per marketplace per refresh.
- **Open decisions (for implementation):**
  - Exact wording of the new refresh messages, within the PRD's sentences.
  - Whether `ChooseBundles` downloads plugins concurrently; sequential is acceptable for the first version (TUI shows progress per plugin).
