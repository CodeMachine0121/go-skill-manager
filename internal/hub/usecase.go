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

// LibraryUseCase is the only writer of the skill library and of assistant skill folders.
type LibraryUseCase struct {
	repository iRegistryRepository
	catalog    provider.CatalogDomain
	root       string
	// automaticActions keeps every assistant's automatic actions in line with the library.
	automaticActions AutomaticActionPlanDomain
	// lock lets one change at a time, in this skillmgr or another, load the registry, change it and save it, so no
	// change overwrites another's save.
	lock LibraryLockDomain
}

// NewLibraryUseCase builds the library rooted at root; forms are the assistants whose automatic actions it keeps.
func NewLibraryUseCase(repository iRegistryRepository, catalog provider.CatalogDomain, root string, forms ...iAutomaticActionForm) *LibraryUseCase {
	return &LibraryUseCase{repository: repository, catalog: catalog, root: root, automaticActions: NewAutomaticActionPlanDomain(forms),
		lock: NewLibraryLockDomain(root)}
}

// Admit takes skills into the library and connects them. Skills that break a rule are rejected and reported in
// the returned error; the others are still taken in, all together or not at all.
func (useCase *LibraryUseCase) Admit(ctx context.Context, request AdmitRequest) (ChangeReportDto, error) {
	release, err := useCase.lock.Acquire(ctx)
	if err != nil {
		return ChangeReportDto{}, err
	}
	defer release()
	library, previous, err := useCase.load(ctx)
	if err != nil {
		return ChangeReportDto{}, err
	}
	plan := &ChangePlanDomain{}
	report := ChangeReportDto{DryRun: request.DryRun}
	rejections := []error{}
	hashed := hashedVo{}
	placed := []AdmissionVo{}
	for _, admission := range request.Skills {
		hashedSkill, err := useCase.planAdmission(library, plan, &report, &hashed, admission)
		if err != nil {
			rejections = append(rejections, err)
			continue
		}
		if hashedSkill {
			hashed.skills = append(hashed.skills, admission.TargetName())
		}
		if admission.Plugin != nil && !admission.Plugin.KeepsAlone() {
			placed = append(placed, admission)
		}
	}
	for _, admission := range placed {
		report.Notes = append(report.Notes, library.MissingFilesNotes(admission.TargetName(), *admission.Plugin)...)
	}
	if !plan.Empty() || len(rejections) < len(request.Skills) {
		report, err = useCase.run(ctx, plan, report, library, previous, hashed)
		if err != nil {
			return report, err
		}
	}
	return report, errors.Join(rejections...)
}

// Connect gives a library skill to assistants.
func (useCase *LibraryUseCase) Connect(ctx context.Context, request ConnectionRequest) (ChangeReportDto, error) {
	release, err := useCase.lock.Acquire(ctx)
	if err != nil {
		return ChangeReportDto{}, err
	}
	defer release()
	library, previous, err := useCase.load(ctx)
	if err != nil {
		return ChangeReportDto{}, err
	}
	plan := &ChangePlanDomain{}
	report := ChangeReportDto{DryRun: request.DryRun}
	recorded, err := useCase.planConnections(library, plan, &report, request.Skill, request.Assistants, false)
	if err != nil {
		return ChangeReportDto{}, err
	}
	if plan.Empty() && !recorded {
		return report, nil
	}
	return useCase.run(ctx, plan, report, library, previous, hashedVo{})
}

// ConnectSkills gives a set of library skills to assistants in one change. A skill an assistant already has from
// the library is left as it is and not reported; an empty report means there was nothing to give.
func (useCase *LibraryUseCase) ConnectSkills(ctx context.Context, request SkillsConnectionRequest) (ChangeReportDto, error) {
	release, err := useCase.lock.Acquire(ctx)
	if err != nil {
		return ChangeReportDto{}, err
	}
	defer release()
	library, previous, err := useCase.load(ctx)
	if err != nil {
		return ChangeReportDto{}, err
	}
	plan := &ChangePlanDomain{}
	report := ChangeReportDto{DryRun: request.DryRun}
	recorded := false
	for _, name := range request.Skills {
		connected, err := useCase.planConnections(library, plan, &report, name, request.Assistants, true)
		if err != nil {
			return ChangeReportDto{}, err
		}
		recorded = connected || recorded
	}
	if plan.Empty() && !recorded {
		return report, nil
	}
	return useCase.run(ctx, plan, report, library, previous, hashedVo{})
}

// Disconnect takes a library skill away from assistants; the skill stays in the library.
func (useCase *LibraryUseCase) Disconnect(ctx context.Context, request DisconnectionRequest) (ChangeReportDto, error) {
	release, err := useCase.lock.Acquire(ctx)
	if err != nil {
		return ChangeReportDto{}, err
	}
	defer release()
	library, previous, err := useCase.load(ctx)
	if err != nil {
		return ChangeReportDto{}, err
	}
	plan := &ChangePlanDomain{}
	report := ChangeReportDto{DryRun: request.DryRun}
	forgotten, err := useCase.planDisconnections(library, plan, &report, request.Skill, request.Assistants, false)
	if err != nil {
		return ChangeReportDto{}, err
	}
	if !forgotten {
		return report, nil
	}
	return useCase.run(ctx, plan, report, library, previous, hashedVo{})
}

// DisconnectSkills takes a set of library skills away from assistants in one change; the skills stay in the
// library. A skill an assistant does not have from the library is not reported; an empty report means there was
// nothing to take away.
func (useCase *LibraryUseCase) DisconnectSkills(ctx context.Context, request SkillsDisconnectionRequest) (ChangeReportDto, error) {
	release, err := useCase.lock.Acquire(ctx)
	if err != nil {
		return ChangeReportDto{}, err
	}
	defer release()
	library, previous, err := useCase.load(ctx)
	if err != nil {
		return ChangeReportDto{}, err
	}
	plan := &ChangePlanDomain{}
	report := ChangeReportDto{DryRun: request.DryRun}
	forgotten := false
	for _, name := range request.Skills {
		disconnected, err := useCase.planDisconnections(library, plan, &report, name, request.Assistants, true)
		if err != nil {
			return ChangeReportDto{}, err
		}
		forgotten = disconnected || forgotten
	}
	if !forgotten {
		return report, nil
	}
	return useCase.run(ctx, plan, report, library, previous, hashedVo{})
}

// Remove takes a skill out of the library: every connection goes, and the skill is deleted or returned to where it came from.
func (useCase *LibraryUseCase) Remove(ctx context.Context, request RemovalRequest) (ChangeReportDto, error) {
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
	if request.Restore {
		origin := record.Origin
		if origin.Type != string(OriginAssistant) || origin.Path == "" {
			return ChangeReportDto{}, fmt.Errorf("%s: %w", request.Skill, ErrNothingToRestore)
		}
		if _, err := os.Lstat(origin.Path); err == nil && !pointsTo(origin.Path, library.SkillPath(request.Skill)) && !library.LinkedInPlace(request.Skill) {
			return ChangeReportDto{}, fmt.Errorf("%s: %s: %w", request.Skill, origin.Path, ErrOriginOccupied)
		}
	} else if Kind(record.Kind) == KindOwned && !request.Confirmed && !request.DryRun {
		return ChangeReportDto{}, fmt.Errorf("%s: %w", request.Skill, ErrConfirmationRequired)
	}
	plan := &ChangePlanDomain{}
	useCase.planRemoval(library, plan, request.Skill, request.Restore)
	return useCase.run(ctx, plan, ChangeReportDto{DryRun: request.DryRun}, library, previous, hashedVo{})
}

// RemoveSkills takes a set of skills out of the library in one change: every connection goes, each skill is
// deleted (a linked skill only leaves the library), and a plugin folder goes with its last skill. Deleting an
// owned skill needs the batch to be confirmed.
func (useCase *LibraryUseCase) RemoveSkills(ctx context.Context, request SkillsRemovalRequest) (ChangeReportDto, error) {
	release, err := useCase.lock.Acquire(ctx)
	if err != nil {
		return ChangeReportDto{}, err
	}
	defer release()
	library, previous, err := useCase.load(ctx)
	if err != nil {
		return ChangeReportDto{}, err
	}
	for _, name := range request.Skills {
		record, found := library.Skill(name)
		if !found {
			return ChangeReportDto{}, fmt.Errorf("%s: %w", name, ErrSkillNotInLibrary)
		}
		if Kind(record.Kind) == KindOwned && !request.Confirmed && !request.DryRun {
			return ChangeReportDto{}, fmt.Errorf("%s: %w", name, ErrConfirmationRequired)
		}
	}
	plan := &ChangePlanDomain{}
	for _, name := range request.Skills {
		useCase.planRemoval(library, plan, name, false)
	}
	return useCase.run(ctx, plan, ChangeReportDto{DryRun: request.DryRun}, library, previous, hashedVo{})
}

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

// Snapshot describes the whole library.
func (useCase *LibraryUseCase) Snapshot(ctx context.Context) (LibrarySnapshotDto, error) {
	library, _, err := useCase.load(ctx)
	if err != nil {
		return LibrarySnapshotDto{}, err
	}
	snapshot := LibrarySnapshotDto{Root: library.Root()}
	for _, name := range library.Names() {
		record, _ := library.Skill(name)
		connections := []ConnectionDto{}
		for _, connection := range library.ConnectionsOf(name) {
			_, statErr := os.Stat(library.SkillPath(name))
			connections = append(connections, ConnectionDto{
				Assistant: provider.Assistant(connection.Assistant), Path: connection.Path,
				Intact: statErr == nil && pointsTo(connection.Path, library.SkillPath(name)),
			})
		}
		snapshot.Skills = append(snapshot.Skills, LibrarySkillDto{
			Name:        name,
			Kind:        Kind(record.Kind),
			Path:        library.SkillPath(name),
			Target:      record.Target,
			Origin:      record.Origin.ToVo(),
			Connections: connections,
			Plugin:      record.Plugin,
			Place:       record.Place,
		})
	}
	statuses := useCase.automaticActions.Reconcile(library, nil, nil).statuses
	for _, folder := range library.PluginNames() {
		plugin, _ := library.Plugin(folder)
		snapshot.Plugins = append(snapshot.Plugins, PluginFolderDto{
			Name: folder, Path: library.PluginPath(folder), Source: plugin.Source, ContentHash: plugin.ContentHash, Skills: library.SkillsIn(folder),
			AutomaticActions: statuses[folder], Commit: plugin.Commit, Root: plugin.Root, Offered: plugin.Offered,
		})
	}
	return snapshot, nil
}

func (useCase *LibraryUseCase) planAdmission(library *LibraryDomain, plan *ChangePlanDomain, report *ChangeReportDto,
	hashed *hashedVo, admission AdmissionVo) (bool, error) {
	readDocument := skill.NewFolderDomain(admission.Source).Document
	if admission.Placement == PlacementGenerate {
		readDocument = func() (skill.DocumentDomain, error) { return skill.NewDocumentDomain(admission.Content) }
	}
	name, document, err := useCase.validatedDocument(readDocument, admission.TargetName())
	if err != nil {
		return false, err
	}
	if library.Has(name.String()) {
		return false, fmt.Errorf("%s: %w", name, ErrSkillExists)
	}
	placement := admission.Plugin
	// A clone that is nothing but the skill is the skill's own folder, history included.
	history := placement != nil && placement.Clone && placement.KeepsAlone() && admission.Placement == PlacementCopy
	if placement != nil && (placement.KeepsAlone() || admission.Placement != PlacementCopy) {
		placement = nil
	}
	switch {
	case placement == nil:
		if _, found := library.Plugin(name.String()); found {
			return false, fmt.Errorf("%s: %w", name, ErrSkillExists)
		}
	case !placement.StaysInLibrary():
		return false, fmt.Errorf("%q: %w", placement.Folder, ErrInvalidPluginFolder)
	case library.FolderTaken(placement.Folder, placement.Source):
		return false, fmt.Errorf("%s: %w", placement.Folder, ErrPluginFolderTaken)
	}
	if admission.Placement == PlacementLink && document.HasStatedName() && document.Name() != name.String() {
		return false, fmt.Errorf("%s (states %q): %w", name, document.Name(), ErrLinkedNameMismatch)
	}
	// A skill whose clone the plugin folder is, or already holds, comes with it.
	broughtByClone := false
	if placement != nil {
		existing, existed := library.Plugin(placement.Folder)
		planPluginFolder(library, plan, hashed, *placement)
		place := placement.Place
		if existed {
			place = placedIn(existing, *placement)
		}
		library.AddSkill(name.String(), SkillRecord{Plugin: placement.Folder, Place: place})
		created := slices.Contains(hashed.plugins, placement.Folder)
		_, statErr := os.Lstat(library.SkillPath(name.String()))
		broughtByClone = placement.Clone && (created || (existing.Commit != "" && statErr == nil))
		placed := *placement
		placed.Place = place
		placement = &placed
	}
	skillPath := library.SkillPath(name.String())
	documentPath := filepath.Join(skillPath, skill.DocumentFileName)
	kind := KindOwned
	switch admission.Placement {
	case PlacementMove:
		plan.Add(moveTreeStep{from: admission.Source, to: skillPath, description: fmt.Sprintf("move %s into the library as %s", admission.Source, skillPath)})
	case PlacementCopy:
		if !broughtByClone {
			plan.Add(copyTreeStep{from: admission.Source, to: skillPath, history: history,
				description: fmt.Sprintf("copy %s into the library as %s", admission.Source, skillPath)})
		}
	case PlacementLink:
		kind = KindLinked
		plan.Add(createSymlinkStep{path: skillPath, target: admission.Source, description: fmt.Sprintf("link %s into the library from %s", name, admission.Source)})
	case PlacementGenerate:
		kind = KindGenerated
		plan.Add(newWriteFileStep(documentPath, document.WithName(name).Bytes(), skillPath, fmt.Sprintf("generate %s in the library", name)))
	}
	if kind == KindOwned && document.Name() != name.String() {
		plan.Add(newWriteFileStep(documentPath, document.WithName(name).Bytes(), "",
			fmt.Sprintf("state the name %q in %s", name, documentPath)))
	}
	record := SkillRecord{Kind: string(kind), Origin: admission.Origin.ToRecord()}
	if kind == KindLinked {
		record.Target = admission.Source
	}
	if placement != nil {
		record.Plugin, record.Place = placement.Folder, placement.Place
	}
	library.AddSkill(name.String(), record)
	if admission.OriginPath != "" {
		if kind == KindLinked {
			plan.Add(newRemoveSymlinkStep(admission.OriginPath, ""))
		}
		plan.Add(createSymlinkStep{path: admission.OriginPath, target: skillPath,
			description: fmt.Sprintf("connect %s: %s → %s", admission.OriginAssistant.DisplayName(), admission.OriginPath, skillPath)})
		library.AddConnection(ConnectionRecord{Skill: name.String(), Assistant: string(admission.OriginAssistant), Path: admission.OriginPath})
	}
	for _, assistant := range admission.Assistants {
		if assistant == admission.OriginAssistant && admission.OriginPath != "" {
			continue
		}
		useCase.planConnection(library, plan, report, name.String(), kind, document, assistant)
	}
	return kind != KindLinked, nil
}

// planConnection plans one assistant's connection; it reports whether it recorded an existing link without a step.
func (useCase *LibraryUseCase) planConnection(library *LibraryDomain, plan *ChangePlanDomain, report *ChangeReportDto,
	name string, kind Kind, document skill.DocumentDomain, assistant provider.Assistant) bool {
	if _, found := library.Connection(assistant, name); found {
		report.Skipped = append(report.Skipped, SkippedDto{Subject: name, Reason: fmt.Sprintf("%s is already available to %s", name, assistant.DisplayName())})
		return false
	}
	if assistant.RequiresStatedName() && kind == KindLinked && !document.HasStatedName() {
		report.Skipped = append(report.Skipped, SkippedDto{Subject: name, Reason: fmt.Sprintf(
			"%s needs a name stated in the skill's own SKILL.md (%s)", assistant.DisplayName(), filepath.Join(library.SkillPath(name), skill.DocumentFileName))})
		return false
	}
	skillPath := library.SkillPath(name)
	path := useCase.catalog.ConnectionPath(assistant, name)
	connection := ConnectionRecord{Skill: name, Assistant: string(assistant), Path: path}
	if _, err := os.Lstat(path); err == nil {
		if pointsTo(path, skillPath) {
			library.AddConnection(connection)
			return true
		}
		report.Skipped = append(report.Skipped, SkippedDto{Subject: name, Reason: fmt.Sprintf("%s already has its own %s; skipped", assistant.DisplayName(), name)})
		return false
	}
	plan.Add(createSymlinkStep{path: path, target: skillPath, description: fmt.Sprintf("connect %s: %s → %s", assistant.DisplayName(), path, skillPath)})
	library.AddConnection(connection)
	return false
}

// planRemoval plans taking library skill name out of the library, deleting it or, when restore is set, returning
// it to where it came from (the caller has checked that it can be returned).
func (useCase *LibraryUseCase) planRemoval(library *LibraryDomain, plan *ChangePlanDomain, name string, restore bool) {
	record, _ := library.Skill(name)
	skillPath := library.SkillPath(name)
	origin := record.Origin
	linkedInPlace := library.LinkedInPlace(name)
	for _, connection := range library.ConnectionsOf(name) {
		if pointsTo(connection.Path, skillPath) {
			plan.Add(newRemoveSymlinkStep(connection.Path, fmt.Sprintf("disconnect %s: remove %s",
				provider.Assistant(connection.Assistant).DisplayName(), connection.Path)))
		}
	}
	_, statErr := os.Lstat(skillPath)
	lastOfPlugin := record.Plugin != "" && len(library.SkillsIn(record.Plugin)) == 1
	pluginFolderRemoved := false
	switch {
	case statErr != nil:
	case restore && Kind(record.Kind) == KindOwned:
		plan.Add(moveTreeStep{from: skillPath, to: origin.Path, description: fmt.Sprintf("return %s to %s", name, origin.Path)})
	case restore && linkedInPlace:
		plan.Add(newRemoveSymlinkStep(skillPath, fmt.Sprintf("remove %s from the library (it stays at %s)", name, origin.Path)))
	case restore:
		plan.Add(newRemoveSymlinkStep(skillPath, fmt.Sprintf("remove %s from the library", name)))
		plan.Add(createSymlinkStep{path: origin.Path, target: record.Target, description: fmt.Sprintf("return %s to %s", name, origin.Path)})
	case Kind(record.Kind) == KindLinked:
		plan.Add(newRemoveSymlinkStep(skillPath, fmt.Sprintf("remove %s from the library (its folder %s is kept)", name, record.Target)))
	case lastOfPlugin:
		plan.Add(removeTreeStep{path: library.PluginPath(record.Plugin), trash: library.TrashPath(record.Plugin),
			description: fmt.Sprintf("delete %s from the library, with the plugin folder %s it was the last skill of", name, record.Plugin)})
		pluginFolderRemoved = true
	default:
		plan.Add(removeTreeStep{path: skillPath, trash: library.TrashPath(name), description: fmt.Sprintf("delete %s from the library", name)})
	}
	if lastOfPlugin && !pluginFolderRemoved {
		useCase.planLeftPluginFolder(library, plan, record.Plugin)
	}
	library.RemoveSkill(name)
}

// planLeftPluginFolder deletes a plugin folder whose last skill is leaving the library some other way (returned to
// where it came from, or already gone), so its shared files are not left behind under a name nothing records.
func (useCase *LibraryUseCase) planLeftPluginFolder(library *LibraryDomain, plan *ChangePlanDomain, folder string) {
	if _, err := os.Lstat(library.PluginPath(folder)); err != nil {
		return
	}
	plan.Add(removeTreeStep{path: library.PluginPath(folder), trash: library.TrashPath(folder),
		description: fmt.Sprintf("delete the plugin folder %s, which no longer holds any skill", folder)})
}

// planConnections plans giving library skill name to assistants; quiet leaves out an assistant that already has it.
// It reports whether it recorded an existing link without a step.
func (useCase *LibraryUseCase) planConnections(library *LibraryDomain, plan *ChangePlanDomain, report *ChangeReportDto,
	name string, assistants []provider.Assistant, quiet bool) (bool, error) {
	record, found := library.Skill(name)
	if !found {
		return false, fmt.Errorf("%s: %w", name, ErrSkillNotInLibrary)
	}
	document, err := skill.NewFolderDomain(library.SkillPath(name)).Document()
	if err != nil {
		return false, err
	}
	recorded := false
	for _, assistant := range assistants {
		if _, connected := library.Connection(assistant, name); quiet && connected {
			continue
		}
		recorded = useCase.planConnection(library, plan, report, name, Kind(record.Kind), document, assistant) || recorded
	}
	return recorded, nil
}

// planDisconnections plans taking library skill name away from assistants; quiet leaves out an assistant that does
// not have it. It reports whether a connection was forgotten.
func (useCase *LibraryUseCase) planDisconnections(library *LibraryDomain, plan *ChangePlanDomain, report *ChangeReportDto,
	name string, assistants []provider.Assistant, quiet bool) (bool, error) {
	if !library.Has(name) {
		return false, fmt.Errorf("%s: %w", name, ErrSkillNotInLibrary)
	}
	forgotten := false
	for _, assistant := range assistants {
		connection, found := library.Connection(assistant, name)
		if !found {
			if !quiet {
				report.Skipped = append(report.Skipped, SkippedDto{
					Subject: name,
					Reason:  fmt.Sprintf("%s does not use %s from the library", assistant.DisplayName(), name),
				})
			}
			continue
		}
		library.RemoveConnection(assistant, name)
		forgotten = true
		if !pointsTo(connection.Path, library.SkillPath(name)) {
			report.Notes = append(report.Notes, fmt.Sprintf("left %s alone: it no longer points to the library", connection.Path))
			continue
		}
		plan.Add(newRemoveSymlinkStep(connection.Path, fmt.Sprintf("disconnect %s: remove %s", assistant.DisplayName(), connection.Path)))
	}
	return forgotten, nil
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

func (useCase *LibraryUseCase) validatedDocument(read func() (skill.DocumentDomain, error), requestedName string) (skill.NameVo, skill.DocumentDomain, error) {
	name, err := skill.NewNameVo(requestedName)
	if err != nil {
		return skill.NameVo{}, skill.DocumentDomain{}, err
	}
	document, err := read()
	if err != nil {
		return skill.NameVo{}, skill.DocumentDomain{}, fmt.Errorf("%s: %w", name, err)
	}
	if document.Description() == "" {
		return skill.NameVo{}, skill.DocumentDomain{}, fmt.Errorf("%s: %w", name, ErrMissingDescription)
	}
	return name, document, nil
}

func (useCase *LibraryUseCase) load(ctx context.Context) (*LibraryDomain, RegistryRecord, error) {
	if NewChangeJournalDomain(useCase.root).Interrupted() {
		return nil, RegistryRecord{}, ErrInterruptedChange
	}
	record, err := useCase.repository.Load(ctx)
	if err != nil {
		return nil, RegistryRecord{}, fmt.Errorf("load registry: %w", err)
	}
	return record.ToDomain(useCase.root), record, nil
}

// hashedVo names what a change writes afresh, to fingerprint once it is written: skills, and plugin folders'
// shared files.
type hashedVo struct {
	skills  []string
	plugins []string
	// sources names where a plugin folder's files come from when the change writes them afresh.
	sources map[string]string
}

func (useCase *LibraryUseCase) run(ctx context.Context, plan *ChangePlanDomain, report ChangeReportDto,
	library *LibraryDomain, previous RegistryRecord, hashed hashedVo) (ChangeReportDto, error) {
	automaticActions := useCase.automaticActions.Reconcile(library, hashed.sources, previous.Plugins)
	for _, step := range automaticActions.steps {
		plan.Add(step)
	}
	automaticActions.Record(library)
	report.Notes = append(report.Notes, automaticActions.notes...)
	report.Changes = plan.Describe()
	if report.DryRun {
		return report, nil
	}
	plan.Add(saveRegistryStep{ctx: ctx, repository: useCase.repository, library: library, previous: previous,
		hashSkills: hashed.skills, hashPlugins: hashed.plugins})
	if err := plan.Execute(NewChangeJournalDomain(useCase.root)); err != nil {
		report.Changes = nil
		return report, err
	}
	return report, nil
}

// planPluginFolder plans a new plugin folder, unless the library has it already: a clone is copied whole, history
// included; any other plugin brings its shared files only.
func planPluginFolder(library *LibraryDomain, plan *ChangePlanDomain, hashed *hashedVo, placement PluginPlacementVo) {
	if _, found := library.Plugin(placement.Folder); found {
		return
	}
	pluginPath := library.PluginPath(placement.Folder)
	root := placement.Root
	if placement.Clone {
		plan.Add(copyTreeStep{from: placement.Root, to: pluginPath, history: true,
			description: fmt.Sprintf("clone %s into %s", placement.Folder, pluginPath)})
		root = filepath.Join(placement.Root, filepath.FromSlash(placement.PluginRoot))
	} else {
		plan.Add(copyTreeStep{from: placement.Root, to: pluginPath, exclude: placement.SkillFolders,
			description: fmt.Sprintf("copy the shared files of %s into %s", placement.Folder, pluginPath)})
	}
	library.AddPlugin(placement.Folder, PluginRecord{Source: placement.Source})
	if placement.Clone {
		library.KeepClone(placement.Folder, placement.Commit, placement.PluginRoot, placement.Offered)
	}
	hashed.plugins = append(hashed.plugins, placement.Folder)
	if hashed.sources == nil {
		hashed.sources = map[string]string{}
	}
	hashed.sources[placement.Folder] = root
}

// placedIn is where placement keeps its skill in the library's plugin folder record: a folder copied by an earlier
// version holds the plugin itself, not its whole clone, so a place inside a clone is read from the plugin's own
// folder there.
func placedIn(record PluginRecord, placement PluginPlacementVo) string {
	if !placement.Clone || record.Commit != "" || placement.PluginRoot == "" {
		return placement.Place
	}
	place, err := filepath.Rel(filepath.FromSlash(placement.PluginRoot), filepath.FromSlash(placement.Place))
	if err != nil {
		return placement.Place
	}
	return filepath.ToSlash(place)
}

func pointsTo(path, target string) bool {
	linkTarget, err := os.Readlink(path)
	return err == nil && linkTarget == target
}
