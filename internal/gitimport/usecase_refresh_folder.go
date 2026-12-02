package gitimport

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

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
		source, _ := hub.NewUpdateSourceVo(librarySkill)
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

func addedMessage(name, folder string, dryRun bool) string {
	if dryRun {
		return fmt.Sprintf("%s is new in %s and would be added", name, folder)
	}
	return fmt.Sprintf("%s is new in %s and was added", name, folder)
}
