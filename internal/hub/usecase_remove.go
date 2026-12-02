package hub

import (
	"context"
	"fmt"
	"os"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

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
