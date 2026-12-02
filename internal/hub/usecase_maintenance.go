package hub

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

// Replace swaps an owned skill's content for a newer version, keeping its connections.
func (useCase *LibraryUseCase) Replace(ctx context.Context, request ReplacementRequest) (ChangeReportDto, error) {
	release, err := useCase.lock.Acquire(ctx)
	if err != nil {
		return ChangeReportDto{}, err
	}
	defer release()
	library, previous, err := useCase.load(ctx)
	if err != nil {
		return ChangeReportDto{}, err
	}
	record, found := library.Skill(request.Skill)
	if !found {
		return ChangeReportDto{}, fmt.Errorf("%s: %w", request.Skill, ErrSkillNotInLibrary)
	}
	if Kind(record.Kind) != KindOwned {
		return ChangeReportDto{}, fmt.Errorf("%s: %w", request.Skill, ErrNotOwned)
	}
	name, document, err := useCase.validatedDocument(skill.NewFolderDomain(request.Source).Document, request.Skill)
	if err != nil {
		return ChangeReportDto{}, err
	}
	skillPath := library.SkillPath(request.Skill)
	plan := &ChangePlanDomain{}
	plan.Add(removeTreeStep{path: skillPath, trash: library.TrashPath(request.Skill), description: ""})
	plan.Add(copyTreeStep{from: request.Source, to: skillPath, history: request.History,
		description: fmt.Sprintf("replace %s with %s", request.Skill, request.Source)})
	if document.Name() != name.String() {
		plan.Add(newWriteFileStep(filepath.Join(skillPath, skill.DocumentFileName), document.WithName(name).Bytes(), "", ""))
	}
	library.SetOrigin(request.Skill, request.Origin.ToRecord())
	return useCase.run(ctx, plan, ChangeReportDto{DryRun: request.DryRun}, library, previous, hashedVo{skills: []string{request.Skill}})
}

// Rebuild regenerates one generated skill from its slash command and records the commit it now comes from.
func (useCase *LibraryUseCase) Rebuild(ctx context.Context, request RebuildRequest) (ChangeReportDto, error) {
	release, err := useCase.lock.Acquire(ctx)
	if err != nil {
		return ChangeReportDto{}, err
	}
	defer release()
	library, previous, err := useCase.load(ctx)
	if err != nil {
		return ChangeReportDto{}, err
	}
	record, found := library.Skill(request.Skill)
	if !found || Kind(record.Kind) != KindGenerated {
		return ChangeReportDto{}, fmt.Errorf("%s: %w", request.Skill, ErrNotGenerated)
	}
	if request.Origin != nil {
		moved := request.Origin.ToRecord()
		moved.SourceHash = record.Origin.SourceHash
		record.Origin = moved
		library.SetOrigin(request.Skill, moved)
	}
	plan := &ChangePlanDomain{}
	report := ChangeReportDto{DryRun: request.DryRun}
	command := request.CommandPath
	if command == "" {
		command = record.Origin.Path
	}
	useCase.planRebuild(library, plan, &report, request.Skill, record, command)
	rebuilt, _ := library.Skill(request.Skill)
	origin := rebuilt.Origin
	origin.Commit = request.Commit
	library.SetOrigin(request.Skill, origin)
	return useCase.run(ctx, plan, report, library, previous, hashedVo{})
}

// Repair rebuilds generated skills whose slash command changed, forgets skills whose folder is gone, and fixes
// the connections skillmgr created.
func (useCase *LibraryUseCase) Repair(ctx context.Context, request RepairRequest) (ChangeReportDto, error) {
	release, err := useCase.lock.Acquire(ctx)
	if err != nil {
		return ChangeReportDto{}, err
	}
	defer release()
	report := ChangeReportDto{DryRun: request.DryRun}
	if journal := NewChangeJournalDomain(useCase.root); journal.Interrupted() {
		if request.DryRun {
			steps, err := journal.Steps()
			if err != nil {
				return report, err
			}
			report.Changes = []string{fmt.Sprintf("roll back the interrupted change (%d steps)", len(steps))}
			return report, nil
		}
		undone, err := journal.RollBack(ctx, useCase.repository)
		report.Changes = append(report.Changes, undone...)
		if err != nil {
			return report, err
		}
		report.Notes = append(report.Notes, "rolled back a change that was interrupted")
	}
	if !request.DryRun {
		// What a finished change still had in the trash or staging, when it was stopped before tidying up, is
		// nothing anyone needs any more.
		// Downloads only live while an import or update uses them; "cache" is where earlier versions kept them.
		for _, leftover := range []string{"trash", "staging", "downloads", "cache"} {
			if err := removeAll(filepath.Join(useCase.root, MetadataDirectory, leftover)); err != nil {
				report.Notes = append(report.Notes, err.Error())
			}
		}
	}
	library, previous, err := useCase.load(ctx)
	if err != nil {
		return report, err
	}
	plan := &ChangePlanDomain{}
	changed := false
	for _, name := range library.Names() {
		record, _ := library.Skill(name)
		skillPath := library.SkillPath(name)
		if _, err := os.Lstat(skillPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
			report.Notes = append(report.Notes, fmt.Sprintf("left %s as it is: its folder %s cannot be read (%v)", name, skillPath, err))
			continue
		} else if err != nil {
			for _, connection := range library.ConnectionsOf(name) {
				if pointsTo(connection.Path, skillPath) {
					plan.Add(newRemoveSymlinkStep(connection.Path, fmt.Sprintf("remove connection %s", connection.Path)))
				}
			}
			if record.Plugin != "" && len(library.SkillsIn(record.Plugin)) == 1 {
				useCase.planLeftPluginFolder(library, plan, record.Plugin)
			}
			library.RemoveSkill(name)
			report.Notes = append(report.Notes, fmt.Sprintf("forgot %s: its folder %s is missing", name, skillPath))
			changed = true
			continue
		}
		if Kind(record.Kind) == KindLinked {
			if _, err := os.Stat(skillPath); err != nil {
				report.Notes = append(report.Notes, fmt.Sprintf("%s is broken: %s no longer exists", name, record.Target))
			}
		}
		// A skill made from a repository's slash command is brought up to date by update, from a fresh download;
		// the download it was read from may be one an update check has since replaced.
		if Kind(record.Kind) == KindGenerated && record.Origin.Repository == "" {
			changed = useCase.planRebuild(library, plan, &report, name, record, record.Origin.Path) || changed
		}
	}
	for _, connection := range library.Connections() {
		assistant := provider.Assistant(connection.Assistant)
		skillPath := library.SkillPath(connection.Skill)
		if !library.Has(connection.Skill) {
			if pointsTo(connection.Path, skillPath) {
				plan.Add(newRemoveSymlinkStep(connection.Path, fmt.Sprintf("remove connection %s", connection.Path)))
			}
			library.RemoveConnection(assistant, connection.Skill)
			changed = true
			continue
		}
		if _, err := os.Lstat(connection.Path); err != nil {
			plan.Add(createSymlinkStep{path: connection.Path, target: skillPath,
				description: fmt.Sprintf("reconnect %s: %s → %s", assistant.DisplayName(), connection.Path, skillPath)})
			continue
		}
		if !pointsTo(connection.Path, skillPath) {
			library.RemoveConnection(assistant, connection.Skill)
			report.Notes = append(report.Notes, fmt.Sprintf("%s is no longer managed: it does not point to the library", connection.Path))
			changed = true
		}
	}
	if plan.Empty() && !changed && len(useCase.automaticActions.Reconcile(library, nil, previous.Plugins).steps) == 0 {
		report.Notes = append(report.Notes, "Everything is in order")
		return report, nil
	}
	return useCase.run(ctx, plan, report, library, previous, hashedVo{})
}

// ReplacePluginFolder puts a newer clone of a plugin folder's repository in the folder's place. The skills and
// shared files the developer keeps are laid over the new clone, where git shows them as their own changes; every
// connection follows a skill whose place in the folder moved; and the skills the plugin added are taken in and given
// to every assistant the plugin is given to. The old folder goes only once the new one is whole.
func (useCase *LibraryUseCase) ReplacePluginFolder(ctx context.Context, request PluginFolderReplacementRequest) (ChangeReportDto, error) {
	release, err := useCase.lock.Acquire(ctx)
	if err != nil {
		return ChangeReportDto{}, err
	}
	defer release()
	library, previous, err := useCase.load(ctx)
	if err != nil {
		return ChangeReportDto{}, err
	}
	folder := request.Folder
	plugin, found := library.Plugin(folder)
	if !found {
		return ChangeReportDto{}, fmt.Errorf("%s: %w", folder, ErrNotPluginFolder)
	}
	report := ChangeReportDto{DryRun: request.DryRun}
	pluginPath := library.PluginPath(folder)
	staging := library.StagingPath(folder)
	plan := &ChangePlanDomain{}
	plan.Add(copyTreeStep{from: request.Clone, to: staging, history: true,
		description: fmt.Sprintf("put a newer clone of %s in %s", folder, pluginPath)})
	// A folder copied by an earlier version holds the plugin itself; in the clone the plugin sits at its root.
	offset := ""
	if plugin.Commit == "" {
		offset = request.PluginRoot
	}
	given := []provider.Assistant{}
	for _, assistant := range useCase.catalog.Assistants() {
		if library.GivenTo(folder, assistant) {
			given = append(given, assistant)
		}
	}
	oldPaths := map[string]string{}
	oldPlaces := []string{}
	for _, name := range library.SkillsIn(folder) {
		record, _ := library.Skill(name)
		oldPaths[name] = library.SkillPath(name)
		oldPlaces = append(oldPlaces, record.Place)
	}
	hashed := hashedVo{sources: map[string]string{folder: filepath.Join(request.Clone, filepath.FromSlash(request.PluginRoot))}}
	if request.KeepShared {
		plan.Add(overlayTreeStep{from: pluginPath, to: filepath.Join(staging, filepath.FromSlash(offset)), exclude: oldPlaces,
			description: fmt.Sprintf("keep your edits to the shared files of %s", folder)})
	} else {
		hashed.plugins = append(hashed.plugins, folder)
	}
	placed := map[string]PluginFolderSkillVo{}
	for _, skillVo := range request.Skills {
		placed[skillVo.Name] = skillVo
	}
	// A skill taken from the clone states its library name, as a skill copied in does; written once it is in place.
	named := []writeFileStep{}
	for _, name := range library.SkillsIn(folder) {
		record, _ := library.Skill(name)
		skillVo, listed := placed[name]
		if !listed {
			skillVo = PluginFolderSkillVo{Name: name, Place: path.Join(offset, record.Place), Keep: true}
		}
		if !filepath.IsLocal(filepath.FromSlash(skillVo.Place)) {
			return ChangeReportDto{}, fmt.Errorf("%q: %w", skillVo.Place, ErrInvalidPluginFolder)
		}
		if skillVo.Keep {
			plan.Add(overlayTreeStep{from: oldPaths[name], to: filepath.Join(staging, filepath.FromSlash(skillVo.Place)), replace: true,
				description: fmt.Sprintf("keep your version of %s", name)})
		} else {
			skillName, document, err := useCase.validatedDocument(
				skill.NewFolderDomain(filepath.Join(request.Clone, filepath.FromSlash(skillVo.Place))).Document, name)
			if err != nil {
				return ChangeReportDto{}, err
			}
			if document.Name() != name {
				documentPath := filepath.Join(pluginPath, filepath.FromSlash(skillVo.Place), skill.DocumentFileName)
				named = append(named, newWriteFileStep(documentPath, document.WithName(skillName).Bytes(), "", ""))
			}
			library.SetOrigin(name, skillVo.Origin.ToRecord())
			hashed.skills = append(hashed.skills, name)
		}
		library.PlaceSkill(name, folder, skillVo.Place)
	}
	plan.Add(removeTreeStep{path: pluginPath, trash: library.TrashPath(folder)})
	plan.Add(moveTreeStep{from: staging, to: pluginPath})
	for _, step := range named {
		plan.Add(step)
	}
	for name, oldPath := range oldPaths {
		newPath := library.SkillPath(name)
		if newPath == oldPath {
			continue
		}
		for _, connection := range library.ConnectionsOf(name) {
			if !pointsTo(connection.Path, oldPath) {
				continue
			}
			plan.Add(newRemoveSymlinkStep(connection.Path, ""))
			plan.Add(createSymlinkStep{path: connection.Path, target: newPath, description: fmt.Sprintf("reconnect %s: %s → %s",
				provider.Assistant(connection.Assistant).DisplayName(), connection.Path, newPath)})
		}
	}
	library.KeepClone(folder, request.Commit, request.PluginRoot, request.Offered)
	for _, skillVo := range request.New {
		if !filepath.IsLocal(filepath.FromSlash(skillVo.Place)) {
			return ChangeReportDto{}, fmt.Errorf("%q: %w", skillVo.Place, ErrInvalidPluginFolder)
		}
		name, document, err := useCase.validatedDocument(skill.NewFolderDomain(filepath.Join(request.Clone, filepath.FromSlash(skillVo.Place))).Document, skillVo.Name)
		if err == nil && library.Has(name.String()) {
			err = fmt.Errorf("%s: %w", name, ErrSkillExists)
		}
		if err != nil {
			report.Skipped = append(report.Skipped, SkippedDto{Subject: skillVo.Name, Reason: err.Error()})
			continue
		}
		library.AddSkill(name.String(), SkillRecord{Kind: string(KindOwned), Origin: skillVo.Origin.ToRecord(), Plugin: folder, Place: skillVo.Place})
		hashed.skills = append(hashed.skills, name.String())
		skillPath := library.SkillPath(name.String())
		if document.Name() != name.String() {
			documentPath := filepath.Join(skillPath, skill.DocumentFileName)
			plan.Add(newWriteFileStep(documentPath, document.WithName(name).Bytes(), "", fmt.Sprintf("state the name %q in %s", name, documentPath)))
		}
		report.Notes = append(report.Notes, fmt.Sprintf("took in %s, new in %s", name, folder))
		for _, assistant := range given {
			useCase.planConnection(library, plan, &report, name.String(), KindOwned, document, assistant)
		}
	}
	return useCase.run(ctx, plan, report, library, previous, hashed)
}

// Regroup moves an owned skill held alone into its plugin folder, with the plugin's shared files, and points every
// connection to it there. Its content is moved, not copied again, so the developer's edits stay.
func (useCase *LibraryUseCase) Regroup(ctx context.Context, request RegroupRequest) (ChangeReportDto, error) {
	release, err := useCase.lock.Acquire(ctx)
	if err != nil {
		return ChangeReportDto{}, err
	}
	defer release()
	library, previous, err := useCase.load(ctx)
	if err != nil {
		return ChangeReportDto{}, err
	}
	record, found := library.Skill(request.Skill)
	if !found {
		return ChangeReportDto{}, fmt.Errorf("%s: %w", request.Skill, ErrSkillNotInLibrary)
	}
	placement := request.Plugin
	if Kind(record.Kind) != KindOwned || record.Plugin != "" || placement.KeepsAlone() {
		return ChangeReportDto{}, fmt.Errorf("%s: %w", request.Skill, ErrNotHeldAlone)
	}
	if !placement.StaysInLibrary() {
		return ChangeReportDto{}, fmt.Errorf("%q: %w", placement.Folder, ErrInvalidPluginFolder)
	}
	if placement.Folder != request.Skill && library.FolderTaken(placement.Folder, placement.Source) {
		return ChangeReportDto{}, fmt.Errorf("%s: %w", placement.Folder, ErrPluginFolderTaken)
	}
	oldPath := library.SkillPath(request.Skill)
	aside := library.StagingPath(request.Skill)
	plan := &ChangePlanDomain{}
	plan.Add(moveTreeStep{from: oldPath, to: aside})
	hashed := hashedVo{}
	existing, existed := library.Plugin(placement.Folder)
	planPluginFolder(library, plan, &hashed, placement)
	place := placement.Place
	if existed {
		place = placedIn(existing, placement)
	}
	library.PlaceSkill(request.Skill, placement.Folder, place)
	newPath := library.SkillPath(request.Skill)
	// A clone brings the repository's version of the skill; the library's own version, edits and all, takes its place.
	if _, err := os.Lstat(newPath); placement.Clone && (slices.Contains(hashed.plugins, placement.Folder) || (existing.Commit != "" && err == nil)) {
		plan.Add(removeTreeStep{path: newPath, trash: library.TrashPath(request.Skill)})
	}
	plan.Add(moveTreeStep{from: aside, to: newPath, description: fmt.Sprintf("move %s from %s to %s", request.Skill, oldPath, newPath)})
	for _, connection := range library.ConnectionsOf(request.Skill) {
		if !pointsTo(connection.Path, oldPath) {
			continue
		}
		plan.Add(newRemoveSymlinkStep(connection.Path, ""))
		plan.Add(createSymlinkStep{path: connection.Path, target: newPath, description: fmt.Sprintf("reconnect %s: %s → %s",
			provider.Assistant(connection.Assistant).DisplayName(), connection.Path, newPath)})
	}
	return useCase.run(ctx, plan, ChangeReportDto{DryRun: request.DryRun}, library, previous, hashed)
}

// planRebuild plans regenerating generated skill name from the slash command at path.
func (useCase *LibraryUseCase) planRebuild(library *LibraryDomain, plan *ChangePlanDomain, report *ChangeReportDto, name string,
	record SkillRecord, path string) bool {
	command, err := skill.NewCommandFileDomain(path)
	if errors.Is(err, fs.ErrNotExist) {
		report.Notes = append(report.Notes, fmt.Sprintf("%s: its slash command %s can no longer be read", name, path))
		return false
	}
	if err != nil {
		report.Notes = append(report.Notes, fmt.Sprintf("%s: %v", name, err))
		return false
	}
	if command.Fingerprint() == record.Origin.SourceHash {
		return false
	}
	document, err := command.ToDocument(record.Origin.Bundle)
	if err != nil {
		report.Notes = append(report.Notes, fmt.Sprintf("%s: %v", name, err))
		return false
	}
	skillName, _ := skill.NewNameVo(name)
	plan.Add(newWriteFileStep(filepath.Join(library.SkillPath(name), skill.DocumentFileName), document.WithName(skillName).Bytes(), "",
		fmt.Sprintf("rebuild %s from %s", name, path)))
	origin := record.Origin
	origin.SourceHash = command.Fingerprint()
	library.SetOrigin(name, origin)
	return true
}
