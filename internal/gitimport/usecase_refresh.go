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

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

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
		source, imported := hub.NewUpdateSourceVo(librarySkill)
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

func updatedMessage(name, commit string, dryRun bool) string {
	if dryRun {
		return fmt.Sprintf("%s would be updated to %s", name, ShortCommit(commit))
	}
	return fmt.Sprintf("%s updated to %s", name, ShortCommit(commit))
}
