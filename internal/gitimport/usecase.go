package gitimport

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/CodeMachine0121/go-skill-manager/internal/adoption"
	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

const shortCommitLength = 7

// versionControlDirectory is where a clone keeps its history.
const versionControlDirectory = ".git"

// GitImportUseCase imports skills from git repositories and keeps them up to date. A repository's skills are kept
// in a clone of it: the plugin folder is the clone, whole and with its history.
type GitImportUseCase struct {
	git     iGitRepositoryProxy
	library *hub.LibraryUseCase
	// downloads holds clones only while an import or an update uses them; none is kept there.
	downloads string
	// legacyCache is where earlier versions kept their downloads; records that still name a file there are followed.
	legacyCache string
	// downloading lets one import or update at a time download, so two never race for the same library change.
	downloading *sync.Mutex
}

// NewGitImportUseCase builds the use case; metadata is the library's own folder, where clones wait while an import
// or an update uses them.
func NewGitImportUseCase(git iGitRepositoryProxy, library *hub.LibraryUseCase, metadata string) *GitImportUseCase {
	return &GitImportUseCase{git: git, library: library, downloads: filepath.Join(metadata, "downloads"),
		legacyCache: filepath.Join(metadata, "cache"), downloading: new(sync.Mutex)}
}

// Fetch clones the repository and reports the skills and slash commands it offers. The clone waits for Import or
// Discard; a repository with nothing to offer is not kept.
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
	download, err := useCase.clone(ctx, reference.URL, reference.Ref, reference.CacheKey(), true)
	if err != nil {
		return ImportPreviewDto{}, err
	}
	root := filepath.Join(download.directory, filepath.FromSlash(reference.Subpath))
	preview := ImportPreviewDto{
		Repository: reference.DisplayName(), URL: reference.URL, Ref: reference.Ref, Commit: download.commit, Root: root,
		Download: download.directory, Downloads: []string{download.directory},
	}
	if _, err := os.Stat(root); err != nil {
		useCase.Discard(preview)
		return ImportPreviewDto{}, fmt.Errorf("%s/%s: %w", reference.DisplayName(), reference.Subpath, ErrSubpathNotFound)
	}
	if marketplace, found := skill.NewSourceTreeDomain(root).Marketplace(); found {
		preview.Kind, preview.Bundles = skill.SourceKindMarketplace, NewMarketplaceDomain(marketplace, reference, download.directory).Bundles()
		return preview, nil
	}
	inspection, err := skill.NewSourceTreeDomain(root).Inspect()
	if err != nil {
		useCase.Discard(preview)
		return ImportPreviewDto{}, err
	}
	if inspection.Kind == skill.SourceKindNone {
		useCase.Discard(preview)
		return ImportPreviewDto{}, fmt.Errorf("%s (looked for: %s): %w", reference.DisplayName(), strings.Join(skill.SearchedLocations, "; "), ErrNoSkillsFound)
	}
	preview.Kind, preview.Excluded = inspection.Kind, inspection.Excluded
	preview.Skills, preview.Commands = download.Offered(inspection, ImportableSourceVo{})
	return preview, nil
}

// Discard removes the clones a preview was read from, when the developer does not import from it.
func (useCase *GitImportUseCase) Discard(preview ImportPreviewDto) {
	for _, directory := range preview.Downloads {
		_ = os.RemoveAll(directory)
	}
}

// Import takes the chosen skills into the library in their plugin's folder, which is the repository's clone kept
// whole; generates skills from the chosen slash commands; and gives them to the chosen assistants. Once it has
// imported, the preview's clones are gone.
func (useCase *GitImportUseCase) Import(ctx context.Context, request ImportRequest) (hub.ChangeReportDto, error) {
	chosen := map[string]bool{}
	for _, name := range request.Names {
		chosen[name] = true
	}
	// Every skill a plugin offers, chosen or not, so an update can tell the skills it adds later.
	offeredIn := func(download, pluginRoot string) []string {
		offered := []string{}
		for _, importable := range request.Preview.Skills {
			inPlugin, err := filepath.Rel(pluginRoot, importable.Path)
			if err != nil || !filepath.IsLocal(inPlugin) {
				continue
			}
			if place, err := filepath.Rel(download, importable.Path); err == nil && filepath.IsLocal(place) {
				offered = append(offered, filepath.ToSlash(place))
			}
		}
		return offered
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
		download := filepath.Clean(strings.TrimSuffix(importable.Path, filepath.FromSlash(importable.RelativePath)))
		if importable.Command {
			admission, err := adoption.NewCandidateDomain(adoption.CandidateDto{
				Name: importable.Name, Form: adoption.FormCommand, Path: importable.Path, Bundle: importable.Bundle,
			}).ToAdmission(request.Assistants, request.As)
			if err != nil {
				return hub.ChangeReportDto{}, err
			}
			// The slash command is read again from a fresh clone on update; the clone it came from is not kept.
			admission.Origin.Path, admission.Origin.Subpath = "", importable.RelativePath
			admission.Origin.Repository, admission.Origin.Reference, admission.Origin.Commit = origin.Repository, origin.Reference, origin.Commit
			admission.Origin.BundlePath, admission.Origin.Marketplace, admission.Origin.MarketplaceReference =
				origin.BundlePath, origin.Marketplace, origin.MarketplaceReference
			admissions = append(admissions, admission)
			continue
		}
		origin.Type, origin.Subpath = hub.OriginRepository, importable.RelativePath
		pluginRoot := request.Preview.Root
		if origin.Marketplace != "" {
			pluginRoot = filepath.Join(download, filepath.FromSlash(origin.BundlePath))
		} else if bundlePath, _ := filepath.Rel(download, pluginRoot); bundlePath != "." {
			origin.BundlePath = filepath.ToSlash(bundlePath)
		}
		placement := clonePlacement(origin, download, importable.Path, request.PluginAs, offeredIn(download, pluginRoot))
		admissions = append(admissions, hub.AdmissionVo{
			Name: importable.Name, As: request.As, Source: importable.Path, Placement: hub.PlacementCopy, Assistants: request.Assistants,
			Origin: origin, Plugin: &placement,
		})
	}
	report, err := useCase.library.Admit(ctx, hub.AdmitRequest{Skills: admissions, DryRun: request.DryRun})
	if !request.DryRun {
		useCase.Discard(request.Preview)
	}
	return report, err
}

// Refresh brings imported skills up to date with their repositories. A plugin folder gets a newer clone, which
// also brings the skills the plugin added since; a skill the developer edited is kept, overwritten or reported as a
// conflict, according to the request's policy.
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
	downloads := map[string]downloadVo{}
	defer useCase.discardDownloads(downloads)
	folders := newFolderRefreshVo(snapshot)
	for _, key := range marketplaceOrder {
		if err := useCase.refreshMarketplace(ctx, marketplaces[key], request, &report, downloads, folders); err != nil {
			return report, err
		}
	}
	for _, key := range order {
		items, err := useCase.refreshRepository(ctx, groups[key], request, downloads, folders)
		report.Items = append(report.Items, items...)
		if err != nil {
			return report, err
		}
	}
	for _, folder := range *folders.order {
		items, err := useCase.refreshFolder(ctx, snapshot, folders.work[folder], request)
		report.Items = append(report.Items, items...)
		if err != nil {
			return report, err
		}
	}
	return report, nil
}

func (useCase *GitImportUseCase) refreshRepository(ctx context.Context, skills []hub.LibrarySkillDto, request RefreshRequest,
	downloads map[string]downloadVo, folders folderRefreshVo) ([]RefreshItemDto, error) {
	origin := skills[0].Origin
	download, problem := useCase.download(ctx, NewBundlePlaceVo(origin.Repository, origin.Reference, ""), downloadVo{}, downloads, !request.DryRun)
	items := []RefreshItemDto{}
	for _, librarySkill := range skills {
		followed := librarySkill.Origin
		if librarySkill.Kind == hub.KindGenerated {
			followed.Subpath, followed.Path = useCase.commandSubpath(followed), ""
		}
		var item RefreshItemDto
		var err error
		switch {
		case problem != "":
			item = RefreshItemDto{Skill: librarySkill.Name, Status: StatusUnreachable, Message: fmt.Sprintf("%s: %s", librarySkill.Name, problem)}
		case librarySkill.Kind == hub.KindGenerated:
			item, err = useCase.refreshGenerated(ctx, librarySkill, followed, download, false, request)
		case folders.note(librarySkill, followed, false, download):
			continue
		default:
			item, err = useCase.refreshSkill(ctx, librarySkill, followed, download, false, request)
		}
		if err != nil {
			return items, err
		}
		items = append(items, item)
	}
	return items, nil
}

// refreshSkill brings one skill held alone up to date with its download. A skill that is a clone of its own is
// replaced by the newer clone, unless it has commits of the developer's.
func (useCase *GitImportUseCase) refreshSkill(ctx context.Context, librarySkill hub.LibrarySkillDto, followed hub.OriginVo,
	download downloadVo, moved bool, request RefreshRequest) (RefreshItemDto, error) {
	item, upstream, take, err := useCase.assessSkill(librarySkill, followed, download, moved, request)
	if err != nil || !take {
		return item, err
	}
	if _, err := os.Stat(filepath.Join(librarySkill.Path, versionControlDirectory)); err == nil {
		if head, err := useCase.git.Head(ctx, librarySkill.Path); err != nil || head != librarySkill.Origin.Commit {
			return RefreshItemDto{Skill: librarySkill.Name, Status: StatusKeptLocalEdits,
				Message: librarySkill.Name + " was not updated: its clone has commits of your own; update it with git"}, nil
		}
	}
	followed.Commit = download.commit
	if _, err := useCase.library.Replace(ctx, hub.ReplacementRequest{Skill: librarySkill.Name, Source: upstream, Origin: followed,
		History: upstream == download.directory, DryRun: request.DryRun}); err != nil {
		return RefreshItemDto{}, err
	}
	return item, nil
}

// assessSkill compares one library skill with its newer version in download, where it now lives at followed. It
// tells whether the library should take the newer version, and where it is. A skill whose place did not move and
// whose upstream content is what the library last wrote is up to date even when the commit moved on.
func (useCase *GitImportUseCase) assessSkill(librarySkill hub.LibrarySkillDto, followed hub.OriginVo, download downloadVo, moved bool,
	request RefreshRequest) (RefreshItemDto, string, bool, error) {
	name := librarySkill.Name
	upToDate := RefreshItemDto{Skill: name, Status: StatusUpToDate, Message: name + " is up to date"}
	if download.commit == followed.Commit && !moved {
		return upToDate, "", false, nil
	}
	upstream := filepath.Join(download.directory, filepath.FromSlash(followed.Subpath))
	if _, err := os.Stat(filepath.Join(upstream, skill.DocumentFileName)); errors.Is(err, fs.ErrNotExist) {
		return RefreshItemDto{Skill: name, Status: StatusMissingUpstream, Message: name + " no longer exists in the repository; the library copy is kept"}, "", false, nil
	}
	if libraryName, err := skill.NewNameVo(name); err == nil && !moved {
		if unchanged, err := skill.NewFolderDomain(upstream).MatchesAs(libraryName, followed.ContentHash); err == nil && unchanged {
			return upToDate, "", false, nil
		}
	}
	unedited, err := skill.NewFolderDomain(librarySkill.Path).Matches(followed.ContentHash)
	if err != nil {
		return RefreshItemDto{}, "", false, err
	}
	if !unedited && request.Policy != PolicyOverwrite && !slices.Contains(request.Overwrite, name) {
		changed, err := skill.NewFolderDomain(librarySkill.Path).ChangedFiles(skill.NewFolderDomain(upstream))
		if err != nil {
			return RefreshItemDto{}, "", false, err
		}
		if request.Policy == PolicyAsk {
			return RefreshItemDto{Skill: name, Status: StatusConflict, ChangedFiles: changed,
				Message: name + " has local edits and a newer version in the repository"}, "", false, nil
		}
		return RefreshItemDto{Skill: name, Status: StatusKeptLocalEdits, ChangedFiles: changed,
			Message: name + " was skipped because it has local edits"}, "", false, nil
	}
	return RefreshItemDto{Skill: name, Status: StatusUpdated, Message: updatedMessage(name, download.commit, request.DryRun)}, upstream, true, nil
}

// refreshGenerated rebuilds a skill made from one of the repository's slash commands from the command in the newer
// download, which followed names.
func (useCase *GitImportUseCase) refreshGenerated(ctx context.Context, librarySkill hub.LibrarySkillDto, followed hub.OriginVo,
	download downloadVo, moved bool, request RefreshRequest) (RefreshItemDto, error) {
	name := librarySkill.Name
	missing := RefreshItemDto{Skill: name, Status: StatusMissingUpstream, Message: name + " no longer exists in the repository; the library copy is kept"}
	if followed.Subpath == "" {
		return missing, nil
	}
	path := filepath.Join(download.directory, filepath.FromSlash(followed.Subpath))
	command, err := skill.NewCommandFileDomain(path)
	if errors.Is(err, fs.ErrNotExist) {
		return missing, nil
	}
	rebuild := hub.RebuildRequest{Skill: name, Commit: download.commit, Origin: &followed, CommandPath: path, DryRun: request.DryRun}
	if err == nil && !moved && command.Fingerprint() == librarySkill.Origin.SourceHash {
		// A skill an earlier version recorded with its command in the download cache now records where the
		// command sits in the repository instead; its content stays as it is.
		if librarySkill.Origin.Path != "" && !request.DryRun {
			rebuild.Commit = librarySkill.Origin.Commit
			if _, err := useCase.library.Rebuild(ctx, rebuild); err != nil {
				return RefreshItemDto{}, err
			}
		}
		return RefreshItemDto{Skill: name, Status: StatusUpToDate, Message: name + " is up to date"}, nil
	}
	if _, err := useCase.library.Rebuild(ctx, rebuild); err != nil {
		return RefreshItemDto{}, err
	}
	return RefreshItemDto{Skill: name, Status: StatusUpdated, Message: updatedMessage(name, download.commit, request.DryRun)}, nil
}

// commandSubpath is where a generated skill's slash command sits in its repository. A skill an earlier version
// imported recorded the command's file in its download cache instead, which tells the same.
func (useCase *GitImportUseCase) commandSubpath(origin hub.OriginVo) string {
	if origin.Subpath != "" || origin.Path == "" {
		return origin.Subpath
	}
	place := NewBundlePlaceVo(origin.Repository, origin.Reference, "")
	for _, key := range []string{place.CacheKey(), place.Reference().LegacyCacheKey()} {
		if relative, err := filepath.Rel(filepath.Join(useCase.legacyCache, key), origin.Path); err == nil && filepath.IsLocal(relative) {
			return filepath.ToSlash(relative)
		}
	}
	return ""
}

// folderRefreshVo collects, while a refresh downloads skills, the plugin folders to put a newer clone in: for each,
// the clone, where the plugin sits in it, and the folder's skills this refresh covers.
type folderRefreshVo struct {
	folders map[string]hub.PluginFolderDto
	work    map[string]*folderWorkVo
	order   *[]string
}

// folderWorkVo is one plugin folder a refresh puts a newer clone in.
type folderWorkVo struct {
	folder   hub.PluginFolderDto
	download downloadVo
	// root is the plugin's folder in the clone; bundle names a marketplace plugin.
	root   string
	bundle string
	source string
	skills map[string]followedSkillVo
	order  []string
}

// followedSkillVo is where a skill of the folder lives now, and whether its plugin moved there.
type followedSkillVo struct {
	origin hub.OriginVo
	moved  bool
}

func newFolderRefreshVo(snapshot hub.LibrarySnapshotDto) folderRefreshVo {
	refresh := folderRefreshVo{folders: map[string]hub.PluginFolderDto{}, work: map[string]*folderWorkVo{}, order: &[]string{}}
	for _, folder := range snapshot.Plugins {
		refresh.folders[folder.Name] = folder
	}
	return refresh
}

// note takes a skill kept in a plugin folder into the folder's refresh, and tells whether it did; a skill held alone
// is refreshed on its own.
func (refresh folderRefreshVo) note(librarySkill hub.LibrarySkillDto, followed hub.OriginVo, moved bool, download downloadVo) bool {
	folder, found := refresh.folders[librarySkill.Plugin]
	if librarySkill.Plugin == "" || !found {
		return false
	}
	work, started := refresh.work[folder.Name]
	if !started {
		source, _ := NewUpdateSourceVo(librarySkill)
		work = &folderWorkVo{folder: folder, download: download, root: followed.BundlePath, bundle: followed.Bundle, source: source.Key,
			skills: map[string]followedSkillVo{}}
		if followed.Marketplace == "" {
			work.bundle = ""
		}
		refresh.work[folder.Name] = work
		*refresh.order = append(*refresh.order, folder.Name)
	}
	work.skills[librarySkill.Name] = followedSkillVo{origin: followed, moved: moved}
	work.order = append(work.order, librarySkill.Name)
	return true
}

// refreshFolder puts a newer clone in a plugin folder. Each skill the refresh covers is taken from the clone or kept
// as the library has it; the folder's shared files likewise; and the skills the plugin offers that it did not
// offer before are taken in. A folder made by an earlier version, a copy of the plugin, becomes a clone. A clone
// with commits of the developer's is left alone.
func (useCase *GitImportUseCase) refreshFolder(ctx context.Context, snapshot hub.LibrarySnapshotDto, work *folderWorkVo,
	request RefreshRequest) ([]RefreshItemDto, error) {
	folder, download := work.folder, work.download
	clone := folder.Commit != ""
	items := []RefreshItemDto{}
	if _, err := os.Stat(filepath.Join(folder.Path, versionControlDirectory)); clone && err == nil {
		if head, err := useCase.git.Head(ctx, folder.Path); err != nil || head != folder.Commit {
			for _, name := range work.order {
				items = append(items, RefreshItemDto{Skill: name, Status: StatusKeptLocalEdits,
					Message: fmt.Sprintf("%s was not updated: %s has commits of your own; update it with git", name, folder.Name)})
			}
			return items, nil
		}
	}
	if _, err := os.Stat(filepath.Join(download.directory, filepath.FromSlash(work.root))); err != nil {
		for _, name := range work.order {
			items = append(items, RefreshItemDto{Skill: name, Status: StatusMissingUpstream,
				Message: fmt.Sprintf("%s no longer exists in the repository: its plugin is no longer at %s; the library copy is kept", name, work.root)})
		}
		return items, nil
	}
	// A folder copied by an earlier version holds the plugin itself; a clone holds the plugin at its root.
	oldRoot := ""
	if clone {
		oldRoot = folder.Root
	}
	changing := !clone
	skills := []hub.PluginFolderSkillVo{}
	oldPlaces, newPlaces := []string{}, []string{}
	var template hub.OriginVo
	for _, member := range snapshot.Skills {
		if member.Plugin != folder.Name {
			continue
		}
		within, _ := filepath.Rel(filepath.FromSlash("/"+oldRoot), filepath.FromSlash("/"+member.Place))
		place := path.Join(work.root, filepath.ToSlash(within))
		followed, covered := work.skills[member.Name]
		if covered {
			place = followed.origin.Subpath
		}
		oldPlaces, newPlaces = append(oldPlaces, member.Place), append(newPlaces, place)
		if !covered {
			skills = append(skills, hub.PluginFolderSkillVo{Name: member.Name, Place: place, Keep: true})
			continue
		}
		item, _, take, err := useCase.assessSkill(member, followed.origin, download, followed.moved, request)
		if err != nil {
			return items, err
		}
		items = append(items, item)
		origin := followed.origin
		origin.Commit = download.commit
		if template.Type == "" {
			template = origin
		}
		if take {
			changing = true
			skills = append(skills, hub.PluginFolderSkillVo{Name: member.Name, Place: place, Origin: origin})
			continue
		}
		skills = append(skills, hub.PluginFolderSkillVo{Name: member.Name, Place: place, Keep: true})
	}
	offered, err := work.offered()
	if err != nil {
		return items, err
	}
	added := []hub.PluginFolderSkillVo{}
	if request.Skill == "" {
		known := map[string]bool{}
		for _, place := range newPlaces {
			known[place] = true
		}
		if clone {
			for _, place := range folder.Offered {
				known[place] = true
			}
		}
		taken := map[string]bool{}
		for _, librarySkill := range snapshot.Skills {
			taken[librarySkill.Name] = true
		}
		for _, place := range offered {
			if known[place] {
				continue
			}
			name := skill.NewFolderDomain(filepath.Join(download.directory, filepath.FromSlash(place))).Name()
			if slices.Contains(request.Skip, name) {
				items = append(items, RefreshItemDto{Skill: name, Status: StatusSkipped, Message: fmt.Sprintf("%s is new in %s and was left out", name, folder.Name)})
				continue
			}
			if taken[name] {
				items = append(items, RefreshItemDto{Skill: name, Status: StatusSkipped,
					Message: fmt.Sprintf("%s is new in %s, but the library already has a skill named %s; import it with --as", name, folder.Name, name)})
				continue
			}
			origin := template
			origin.Subpath, origin.ContentHash = place, ""
			added = append(added, hub.PluginFolderSkillVo{Name: name, Place: place, Origin: origin})
			items = append(items, RefreshItemDto{Skill: name, Status: StatusAdded, Message: addedMessage(name, folder.Name, request.DryRun)})
			changing = true
		}
	}
	// The skills the plugin added are skills, not shared files.
	upstreamPlaces := slices.Clone(newPlaces)
	for _, skillVo := range added {
		upstreamPlaces = append(upstreamPlaces, skillVo.Place)
	}
	shared, keepShared, err := work.sharedItem(oldPlaces, upstreamPlaces, request)
	if err != nil {
		return items, err
	}
	if shared.Status != StatusUpToDate {
		items = append(items, shared)
		changing = changing || shared.Status == StatusUpdated
	}
	if !changing {
		return items, nil
	}
	replaced, err := useCase.library.ReplacePluginFolder(ctx, hub.PluginFolderReplacementRequest{
		Folder: folder.Name, Clone: download.directory, PluginRoot: work.root, Commit: download.commit, Offered: offered,
		Skills: skills, KeepShared: keepShared, New: added, DryRun: request.DryRun,
	})
	if err != nil {
		return items, err
	}
	for _, skipped := range replaced.Skipped {
		for index, item := range items {
			if item.Status == StatusAdded && item.Skill == skipped.Subject {
				items[index].Status, items[index].Message = StatusSkipped, fmt.Sprintf("%s is new in %s, but cannot be taken in: %s", item.Skill, folder.Name, skipped.Reason)
			}
		}
	}
	return items, nil
}

// sharedItem compares the folder's shared files, everything outside the skills at oldPlaces, with the clone's
// outside newPlaces; it tells what happens to them and whether the folder keeps its own.
func (work *folderWorkVo) sharedItem(oldPlaces, newPlaces []string, request RefreshRequest) (RefreshItemDto, bool, error) {
	folder := work.folder
	item := RefreshItemDto{Skill: folder.Name, Shared: true, Source: work.source, Status: StatusUpToDate}
	changes, err := skill.NewPluginTreeDomain(folder.Path, oldPlaces).SharedChangesFrom(skill.NewPluginTreeDomain(work.download.directory, newPlaces), folder.ContentHash)
	if err != nil {
		return item, false, err
	}
	switch {
	case folder.Commit == "":
		item.Status, item.Message = StatusUpdated, folder.Name+" becomes a clone of its repository, with its history"
		if request.DryRun {
			item.Message = folder.Name + " would become a clone of its repository, with its history"
		}
		if changes.Edited {
			item.Message += "; your edits to its shared files are kept"
		}
		return item, changes.Edited, nil
	case changes.UpToDate:
		return item, changes.Edited, nil
	case changes.Edited && request.Policy != PolicyOverwrite && !slices.Contains(request.Overwrite, folder.Name):
		item.ChangedFiles = changes.Changed
		if request.Policy == PolicyAsk {
			item.Status, item.Message = StatusConflict, "the shared files of "+folder.Name+" have local edits and a newer version in the repository"
			return item, true, nil
		}
		item.Status, item.Message = StatusKeptLocalEdits, "the shared files of "+folder.Name+" were skipped because they have local edits"
		return item, true, nil
	}
	item.ChangedFiles = changes.Changed
	item.Status, item.Message = StatusUpdated, "the shared files of "+folder.Name+" were updated: "+strings.Join(changes.Changed, ", ")
	if request.DryRun {
		item.Message = "the shared files of " + folder.Name + " would be updated: " + strings.Join(changes.Changed, ", ")
	}
	return item, false, nil
}

// offered lists the skill folders the plugin offers in the clone, as slash paths relative to the clone.
func (work *folderWorkVo) offered() ([]string, error) {
	tree := skill.NewSourceTreeDomain(filepath.Join(work.download.directory, filepath.FromSlash(work.root)))
	inspect := tree.Inspect
	if work.bundle != "" {
		inspect = func() (skill.SourceInspectionVo, error) { return tree.InspectBundle(work.bundle) }
	}
	inspection, err := inspect()
	if err != nil {
		return nil, err
	}
	offered := []string{}
	for _, found := range inspection.Skills {
		relative, _ := filepath.Rel(work.download.directory, found.Path)
		offered = append(offered, filepath.ToSlash(relative))
	}
	return offered, nil
}

// clone clones url at ref into a folder of its own among the downloads, named after key.
func (useCase *GitImportUseCase) clone(ctx context.Context, url, ref, key string, history bool) (downloadVo, error) {
	if err := os.MkdirAll(useCase.downloads, 0o755); err != nil {
		return downloadVo{}, fmt.Errorf("create %s: %w", useCase.downloads, err)
	}
	directory, err := os.MkdirTemp(useCase.downloads, key+"-")
	if err != nil {
		return downloadVo{}, fmt.Errorf("create a folder in %s: %w", useCase.downloads, err)
	}
	commit, err := useCase.git.Clone(ctx, url, ref, directory, history)
	if err != nil {
		_ = os.RemoveAll(directory)
		return downloadVo{}, err
	}
	return downloadVo{directory: directory, commit: commit}, nil
}

// discardDownloads removes the clones an update used.
func (useCase *GitImportUseCase) discardDownloads(downloads map[string]downloadVo) {
	for _, download := range downloads {
		if download.directory != "" {
			_ = os.RemoveAll(download.directory)
		}
	}
}

// clonePlacement says where a skill imported from origin is kept: in its plugin folder (named folderAs when given),
// which is the clone at download kept whole, at the skill's place in it. offered are the plugin's skill folders.
func clonePlacement(origin hub.OriginVo, download, skillFolder, folderAs string, offered []string) hub.PluginPlacementVo {
	source, _ := NewUpdateSourceVo(hub.LibrarySkillDto{Kind: hub.KindOwned, Origin: origin})
	place, _ := filepath.Rel(download, skillFolder)
	folder := source.Folder
	if folderAs != "" {
		folder = folderAs
	}
	return hub.PluginPlacementVo{Folder: folder, Source: source.PluginSource, Root: download, Place: filepath.ToSlash(place),
		DisplayRoot: download, Clone: true, Commit: origin.Commit, PluginRoot: origin.BundlePath, Offered: offered}
}

func updatedMessage(name, commit string, dryRun bool) string {
	if dryRun {
		return fmt.Sprintf("%s would be updated to %s", name, ShortCommit(commit))
	}
	return fmt.Sprintf("%s updated to %s", name, ShortCommit(commit))
}

func addedMessage(name, folder string, dryRun bool) string {
	if dryRun {
		return fmt.Sprintf("%s is new in %s and would be added", name, folder)
	}
	return fmt.Sprintf("%s is new in %s and was added", name, folder)
}

// ShortCommit is the abbreviated form of a commit people see.
func ShortCommit(commit string) string {
	if len(commit) > shortCommitLength {
		return commit[:shortCommitLength]
	}
	return commit
}
