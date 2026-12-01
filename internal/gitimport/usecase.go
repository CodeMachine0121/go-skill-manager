package gitimport

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/CodeMachine0121/go-skill-manager/internal/adoption"
	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

const shortCommitLength = 7

// GitImportUseCase imports and refreshes skills from git repositories.
type GitImportUseCase struct {
	git       iGitRepositoryProxy
	library   *hub.LibraryUseCase
	cacheRoot string
	// downloading lets one operation at a time write the download cache, which marketplaces and plugins share.
	downloading *sync.Mutex
}

// NewGitImportUseCase builds the use case; downloads are kept under cacheRoot.
func NewGitImportUseCase(git iGitRepositoryProxy, library *hub.LibraryUseCase, cacheRoot string) *GitImportUseCase {
	return &GitImportUseCase{git: git, library: library, cacheRoot: cacheRoot, downloading: new(sync.Mutex)}
}

// Fetch downloads the repository and reports the skills and slash commands it offers. A repository with
// nothing to offer is not kept.
func (useCase *GitImportUseCase) Fetch(ctx context.Context, request FetchRequest) (ImportPreviewDto, error) {
	useCase.downloading.Lock()
	defer useCase.downloading.Unlock()
	reference, err := NewReferenceVo(request.Reference)
	if err != nil {
		return ImportPreviewDto{}, err
	}
	if request.Ref != "" {
		reference.Ref = request.Ref
	}
	directory := filepath.Join(useCase.cacheRoot, reference.CacheKey())
	commit, err := useCase.clone(ctx, reference.URL, reference.Ref, directory)
	if err != nil {
		return ImportPreviewDto{}, err
	}
	root := filepath.Join(directory, filepath.FromSlash(reference.Subpath))
	if _, err := os.Stat(root); err != nil {
		_ = os.RemoveAll(directory)
		return ImportPreviewDto{}, fmt.Errorf("%s/%s: %w", reference.DisplayName(), reference.Subpath, ErrSubpathNotFound)
	}
	if marketplace, found := skill.NewSourceTreeDomain(root).Marketplace(); found {
		return ImportPreviewDto{
			Repository: reference.DisplayName(), URL: reference.URL, Ref: reference.Ref, Commit: commit, Root: root,
			Kind: skill.SourceKindMarketplace, Bundles: NewMarketplaceDomain(marketplace, reference, directory).Bundles(),
		}, nil
	}
	inspection, err := skill.NewSourceTreeDomain(root).Inspect()
	if err != nil {
		_ = os.RemoveAll(directory)
		return ImportPreviewDto{}, err
	}
	if inspection.Kind == skill.SourceKindNone {
		_ = os.RemoveAll(directory)
		return ImportPreviewDto{}, fmt.Errorf("%s (looked for: %s): %w", reference.DisplayName(), strings.Join(skill.SearchedLocations, "; "), ErrNoSkillsFound)
	}
	preview := ImportPreviewDto{
		Repository: reference.DisplayName(), URL: reference.URL, Ref: reference.Ref, Commit: commit, Root: root,
		Kind: inspection.Kind, Excluded: inspection.Excluded,
	}
	preview.Skills, preview.Commands = downloadVo{directory: directory, commit: commit}.Offered(inspection, ImportableSourceVo{})
	return preview, nil
}

// Import copies the chosen skills into the library, generates skills from the chosen slash commands, and gives
// them to the chosen assistants.
func (useCase *GitImportUseCase) Import(ctx context.Context, request ImportRequest) (hub.ChangeReportDto, error) {
	chosen := map[string]bool{}
	for _, name := range request.Names {
		chosen[name] = true
	}
	admissions := []hub.AdmissionVo{}
	for _, importable := range append(append([]ImportableDto{}, request.Preview.Skills...), request.Preview.Commands...) {
		if len(chosen) > 0 && !chosen[importable.Name] {
			continue
		}
		origin := hub.OriginVo{Repository: request.Preview.URL, Reference: request.Preview.Ref, Commit: request.Preview.Commit}
		if source := importable.Source; source.Repository != "" {
			origin = hub.OriginVo{Repository: source.Repository, Reference: source.Ref, Commit: source.Commit, Bundle: source.Bundle,
				BundlePath: source.BundlePath, Marketplace: request.Preview.URL, MarketplaceReference: request.Preview.Ref}
		}
		if importable.Command {
			admission, err := adoption.NewCandidateDomain(adoption.CandidateDto{
				Name: importable.Name, Form: adoption.FormCommand, Path: importable.Path, Bundle: importable.Bundle,
			}).ToAdmission(request.Assistants, request.As)
			if err != nil {
				return hub.ChangeReportDto{}, err
			}
			admission.Origin.Repository, admission.Origin.Reference, admission.Origin.Commit = origin.Repository, origin.Reference, origin.Commit
			admission.Origin.BundlePath, admission.Origin.Marketplace, admission.Origin.MarketplaceReference =
				origin.BundlePath, origin.Marketplace, origin.MarketplaceReference
			admissions = append(admissions, admission)
			continue
		}
		origin.Type, origin.Subpath = hub.OriginRepository, importable.RelativePath
		download := filepath.Clean(strings.TrimSuffix(importable.Path, filepath.FromSlash(importable.RelativePath)))
		pluginRoot := request.Preview.Root
		if origin.Marketplace != "" {
			pluginRoot = filepath.Join(download, filepath.FromSlash(origin.BundlePath))
		} else if bundlePath, _ := filepath.Rel(download, pluginRoot); bundlePath != "." {
			origin.BundlePath = filepath.ToSlash(bundlePath)
		}
		placement, err := pluginPlacement(origin, download, pluginRoot, importable.Path, request.PluginAs)
		if err != nil {
			return hub.ChangeReportDto{}, err
		}
		admissions = append(admissions, hub.AdmissionVo{
			Name: importable.Name, As: request.As, Source: importable.Path, Placement: hub.PlacementCopy, Assistants: request.Assistants,
			Origin: origin, Plugin: &placement,
		})
	}
	return useCase.library.Admit(ctx, hub.AdmitRequest{Skills: admissions, DryRun: request.DryRun})
}

// Refresh brings imported skills up to date with their repositories. A skill the developer edited in the library
// is kept, overwritten or reported as a conflict, according to the request's policy.
func (useCase *GitImportUseCase) Refresh(ctx context.Context, request RefreshRequest) (RefreshReportDto, error) {
	useCase.downloading.Lock()
	defer useCase.downloading.Unlock()
	snapshot, err := useCase.library.Snapshot(ctx)
	if err != nil {
		return RefreshReportDto{}, err
	}
	groups := map[string][]hub.LibrarySkillDto{}
	order := []string{}
	marketplaces := map[string][]hub.LibrarySkillDto{}
	marketplaceOrder := []string{}
	for _, librarySkill := range snapshot.Skills {
		source, imported := NewUpdateSourceVo(librarySkill)
		if !imported || (request.Skill != "" && librarySkill.Name != request.Skill) ||
			(len(request.Sources) > 0 && !slices.Contains(request.Sources, source.Key)) {
			continue
		}
		if marketplace := librarySkill.Origin.Marketplace; marketplace != "" {
			key := marketplace + "#" + librarySkill.Origin.MarketplaceReference
			if _, found := marketplaces[key]; !found {
				marketplaceOrder = append(marketplaceOrder, key)
			}
			marketplaces[key] = append(marketplaces[key], librarySkill)
			continue
		}
		key := librarySkill.Origin.Repository + "#" + librarySkill.Origin.Reference
		if _, found := groups[key]; !found {
			order = append(order, key)
		}
		groups[key] = append(groups[key], librarySkill)
	}
	if (request.Skill != "" || len(request.Sources) > 0) && len(order) == 0 && len(marketplaceOrder) == 0 {
		return RefreshReportDto{}, fmt.Errorf("%s: %w", strings.TrimSpace(request.Skill+" "+strings.Join(request.Sources, ", ")), ErrNotImported)
	}
	report := RefreshReportDto{}
	shared := sharedRefreshVo{folders: map[string]hub.PluginFolderDto{}, places: map[string][]string{}, roots: map[string]string{},
		sources: map[string]string{}, order: &[]string{}}
	for _, folder := range snapshot.Plugins {
		shared.folders[folder.Name] = folder
	}
	for _, librarySkill := range snapshot.Skills {
		if librarySkill.Plugin != "" {
			shared.places[librarySkill.Plugin] = append(shared.places[librarySkill.Plugin], librarySkill.Place)
		}
	}
	for _, key := range marketplaceOrder {
		if err := useCase.refreshMarketplace(ctx, marketplaces[key], request, &report, shared); err != nil {
			return report, err
		}
	}
	for _, key := range order {
		items, err := useCase.refreshRepository(ctx, groups[key], request, shared)
		if err != nil {
			return report, err
		}
		report.Items = append(report.Items, items...)
	}
	for _, folder := range *shared.order {
		item, err := useCase.refreshShared(ctx, shared.folders[folder], shared.places[folder], shared.roots[folder], shared.sources[folder], request)
		if err != nil {
			return report, err
		}
		if item.Status != StatusUpToDate {
			report.Items = append(report.Items, item)
		}
	}
	return report, nil
}

// sharedRefreshVo collects, while a refresh downloads skills, the plugin folders whose shared files to refresh
// afterwards: each folder's skill places, its newer version of the plugin, and the update source it follows.
type sharedRefreshVo struct {
	folders map[string]hub.PluginFolderDto
	places  map[string][]string
	roots   map[string]string
	sources map[string]string
	order   *[]string
}

// note remembers that librarySkill's plugin folder now has its plugin at root in a download.
func (shared sharedRefreshVo) note(librarySkill hub.LibrarySkillDto, root string) {
	source, _ := NewUpdateSourceVo(librarySkill)
	if _, known := shared.folders[librarySkill.Plugin]; !known || shared.roots[librarySkill.Plugin] != "" {
		return
	}
	shared.roots[librarySkill.Plugin] = root
	shared.sources[librarySkill.Plugin] = source.Key
	*shared.order = append(*shared.order, librarySkill.Plugin)
}

// refreshShared brings a plugin folder's shared files up to date with the plugin at root. Shared files the developer
// edited are kept, overwritten or reported as a conflict like an edited skill.
func (useCase *GitImportUseCase) refreshShared(ctx context.Context, folder hub.PluginFolderDto, places []string, root, source string,
	request RefreshRequest) (RefreshItemDto, error) {
	item := RefreshItemDto{Skill: folder.Name, Shared: true, Source: source, Status: StatusUpToDate}
	if _, err := os.Stat(root); err != nil {
		return item, nil
	}
	changes, err := skill.NewPluginTreeDomain(folder.Path, places).SharedChangesFrom(root, folder.ContentHash)
	if err != nil || changes.UpToDate {
		return item, err
	}
	item.ChangedFiles = changes.Changed
	if changes.Edited && request.Policy != PolicyOverwrite && !slices.Contains(request.Overwrite, folder.Name) {
		if request.Policy == PolicyAsk {
			item.Status, item.Message = StatusConflict, "the shared files of "+folder.Name+" have local edits and a newer version in the repository"
			return item, nil
		}
		item.Status, item.Message = StatusKeptLocalEdits, "the shared files of "+folder.Name+" were skipped because they have local edits"
		return item, nil
	}
	if _, err := useCase.library.ReplaceShared(ctx, hub.SharedReplacementRequest{Folder: folder.Name, Root: root,
		SkillFolders: changes.UpstreamSkillFolders, DryRun: request.DryRun}); err != nil {
		return RefreshItemDto{}, err
	}
	item.Status, item.Message = StatusUpdated, "the shared files of "+folder.Name+" were updated: "+strings.Join(changes.Changed, ", ")
	if request.DryRun {
		item.Message = "the shared files of " + folder.Name + " would be updated: " + strings.Join(changes.Changed, ", ")
	}
	return item, nil
}

func (useCase *GitImportUseCase) refreshRepository(ctx context.Context, skills []hub.LibrarySkillDto, request RefreshRequest, shared sharedRefreshVo) ([]RefreshItemDto, error) {
	origin := skills[0].Origin
	reference, err := NewReferenceVo(origin.Repository)
	if err != nil {
		reference = ReferenceVo{URL: origin.Repository, Owner: "repository", Repository: filepath.Base(origin.Repository)}
	}
	reference.Ref = origin.Reference
	directory := filepath.Join(useCase.cacheRoot, reference.CacheKey())
	legacy := filepath.Join(useCase.cacheRoot, reference.LegacyCacheKey())
	commit, cloneErr := useCase.clone(ctx, origin.Repository, origin.Reference, directory)
	items := []RefreshItemDto{}
	for _, librarySkill := range skills {
		if cloneErr == nil {
			shared.note(librarySkill, filepath.Join(directory, filepath.FromSlash(librarySkill.Origin.BundlePath)))
		}
		// A skill made from a slash command reads it from the download; one downloaded before hosts and refs named
		// the download folder follows its command into the new folder.
		moved := false
		if relative, err := filepath.Rel(legacy, librarySkill.Origin.Path); librarySkill.Kind == hub.KindGenerated && legacy != directory &&
			err == nil && filepath.IsLocal(relative) {
			librarySkill.Origin.Path, moved = filepath.Join(directory, relative), true
		}
		item, err := useCase.refreshSkill(ctx, librarySkill, directory, commit, cloneErr, moved, request)
		if err != nil {
			return items, err
		}
		items = append(items, item)
	}
	return items, nil
}

// refreshSkill brings one skill up to date with its download. A skill whose place did not move and whose upstream
// content is what the library last wrote is up to date even when the commit moved on.
func (useCase *GitImportUseCase) refreshSkill(ctx context.Context, librarySkill hub.LibrarySkillDto, directory, commit string,
	cloneErr error, moved bool, request RefreshRequest) (RefreshItemDto, error) {
	name := librarySkill.Name
	origin := librarySkill.Origin
	upToDate := RefreshItemDto{Skill: name, Status: StatusUpToDate, Message: name + " is up to date"}
	switch {
	case cloneErr != nil:
		return RefreshItemDto{Skill: name, Status: StatusUnreachable, Message: fmt.Sprintf("%s: %v", name, cloneErr)}, nil
	case commit == origin.Commit && !moved:
		return upToDate, nil
	}
	if librarySkill.Kind == hub.KindGenerated {
		if command, err := skill.NewCommandFileDomain(origin.Path); err == nil && !moved && command.Fingerprint() == origin.SourceHash {
			return upToDate, nil
		}
		return useCase.refreshGenerated(ctx, librarySkill, commit, request)
	}
	upstream := filepath.Join(directory, filepath.FromSlash(origin.Subpath))
	if _, err := os.Stat(filepath.Join(upstream, skill.DocumentFileName)); errors.Is(err, fs.ErrNotExist) {
		return RefreshItemDto{Skill: name, Status: StatusMissingUpstream, Message: name + " no longer exists in the repository; the library copy is kept"}, nil
	}
	if libraryName, err := skill.NewNameVo(name); err == nil && !moved {
		if unchanged, err := skill.NewFolderDomain(upstream).MatchesAs(libraryName, origin.ContentHash); err == nil && unchanged {
			return upToDate, nil
		}
	}
	unedited, err := skill.NewFolderDomain(librarySkill.Path).Matches(origin.ContentHash)
	if err != nil {
		return RefreshItemDto{}, err
	}
	if !unedited && request.Policy != PolicyOverwrite && !slices.Contains(request.Overwrite, name) {
		changed, err := skill.NewFolderDomain(librarySkill.Path).ChangedFiles(skill.NewFolderDomain(upstream))
		if err != nil {
			return RefreshItemDto{}, err
		}
		if request.Policy == PolicyAsk {
			return RefreshItemDto{Skill: name, Status: StatusConflict, ChangedFiles: changed,
				Message: name + " has local edits and a newer version in the repository"}, nil
		}
		return RefreshItemDto{Skill: name, Status: StatusKeptLocalEdits, ChangedFiles: changed,
			Message: name + " was skipped because it has local edits"}, nil
	}
	origin.Commit = commit
	if _, err := useCase.library.Replace(ctx, hub.ReplacementRequest{Skill: name, Source: upstream, Origin: origin, DryRun: request.DryRun}); err != nil {
		return RefreshItemDto{}, err
	}
	return RefreshItemDto{Skill: name, Status: StatusUpdated, Message: updatedMessage(name, commit, request.DryRun)}, nil
}

// refreshGenerated rebuilds a skill made from one of the repository's slash commands, which the new download
// has just replaced in place.
func (useCase *GitImportUseCase) refreshGenerated(ctx context.Context, librarySkill hub.LibrarySkillDto, commit string, request RefreshRequest) (RefreshItemDto, error) {
	name := librarySkill.Name
	if _, err := os.Stat(librarySkill.Origin.Path); errors.Is(err, fs.ErrNotExist) {
		return RefreshItemDto{Skill: name, Status: StatusMissingUpstream, Message: name + " no longer exists in the repository; the library copy is kept"}, nil
	}
	rebuild := hub.RebuildRequest{Skill: name, Commit: commit, DryRun: request.DryRun, Origin: &librarySkill.Origin}
	if _, err := useCase.library.Rebuild(ctx, rebuild); err != nil {
		return RefreshItemDto{}, err
	}
	return RefreshItemDto{Skill: name, Status: StatusUpdated, Message: updatedMessage(name, commit, request.DryRun)}, nil
}

// clone downloads into a fresh folder and only then replaces the previous download, so a failed download never
// destroys the copy that skills made from slash commands are rebuilt from.
func (useCase *GitImportUseCase) clone(ctx context.Context, url, ref, directory string) (string, error) {
	// Two skillmgr may download the same repository at once; each works in folders of its own until the rename.
	download := fmt.Sprintf("%s.download-%d", directory, os.Getpid())
	if err := os.RemoveAll(download); err != nil {
		return "", fmt.Errorf("clear %s: %w", download, err)
	}
	commit, err := useCase.git.Clone(ctx, url, ref, download)
	if err != nil {
		_ = os.RemoveAll(download)
		return "", err
	}
	// The previous download is set aside, not deleted, until the new one is in place, so a failure in between
	// leaves the previous one where it was.
	previous := fmt.Sprintf("%s.previous-%d", directory, os.Getpid())
	if err := os.RemoveAll(previous); err != nil {
		_ = os.RemoveAll(download)
		return "", fmt.Errorf("clear %s: %w", previous, err)
	}
	if err := os.Rename(directory, previous); err != nil && !errors.Is(err, fs.ErrNotExist) {
		_ = os.RemoveAll(download)
		return "", fmt.Errorf("set %s aside: %w", directory, err)
	}
	if err := os.Rename(download, directory); err != nil {
		_ = os.Rename(previous, directory)
		_ = os.RemoveAll(download)
		return "", fmt.Errorf("replace %s: %w", directory, err)
	}
	_ = os.RemoveAll(previous)
	return commit, nil
}

// pluginPlacement says where a skill imported from origin is kept: in its plugin's folder (named folderAs when
// given), at its place inside the plugin found at pluginRoot in the download.
func pluginPlacement(origin hub.OriginVo, download, pluginRoot, skillFolder, folderAs string) (hub.PluginPlacementVo, error) {
	source, _ := NewUpdateSourceVo(hub.LibrarySkillDto{Kind: hub.KindOwned, Origin: origin})
	place, err := skill.NewSourceTreeDomain(pluginRoot).PlaceOf(skillFolder)
	if err != nil {
		return hub.PluginPlacementVo{}, err
	}
	folder := source.Folder
	if folderAs != "" {
		folder = folderAs
	}
	return hub.PluginPlacementVo{Folder: folder, Source: source.PluginSource, Root: pluginRoot, Place: place.Place,
		SkillFolders: place.SkillFolders, DisplayRoot: download}, nil
}

func updatedMessage(name, commit string, dryRun bool) string {
	if dryRun {
		return fmt.Sprintf("%s would be updated to %s", name, ShortCommit(commit))
	}
	return fmt.Sprintf("%s updated to %s", name, ShortCommit(commit))
}

// ShortCommit is the abbreviated form of a commit people see.
func ShortCommit(commit string) string {
	if len(commit) > shortCommitLength {
		return commit[:shortCommitLength]
	}
	return commit
}
