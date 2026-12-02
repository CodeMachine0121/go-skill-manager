package hub

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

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
