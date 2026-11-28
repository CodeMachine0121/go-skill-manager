package adoption

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/CodeMachine0121/skill-manager/internal/hub"
	"github.com/CodeMachine0121/skill-manager/internal/provider"
	"github.com/CodeMachine0121/skill-manager/internal/skill"
)

// AdoptionUseCase finds skills the developer already has and takes them into the library.
type AdoptionUseCase struct {
	catalog provider.CatalogDomain
	library *hub.LibraryUseCase
}

// NewAdoptionUseCase builds the use case.
func NewAdoptionUseCase(catalog provider.CatalogDomain, library *hub.LibraryUseCase) *AdoptionUseCase {
	return &AdoptionUseCase{catalog: catalog, library: library}
}

// Resolve finds the skills a request refers to.
func (useCase *AdoptionUseCase) Resolve(ctx context.Context, request ResolveRequest) (ResolutionDto, error) {
	snapshot, err := useCase.library.Snapshot(ctx)
	if err != nil {
		return ResolutionDto{}, err
	}
	if request.Path != "" {
		return useCase.resolveFolder(request.Path)
	}
	held := map[string]bool{}
	for _, librarySkill := range snapshot.Skills {
		held[librarySkill.Name] = true
	}
	if request.Name != "" && held[request.Name] {
		return ResolutionDto{}, fmt.Errorf("%w %s", ErrAlreadyInLibrary, request.Name)
	}
	presences, err := useCase.catalog.Scan()
	if err != nil {
		return ResolutionDto{}, fmt.Errorf("scan assistants: %w", err)
	}
	candidates := []CandidateDto{}
	seen := map[string]bool{}
	for _, presence := range presences {
		if presence.Form == provider.FormBroken || isInside(presence.Target, snapshot.Root) || held[presence.Name] {
			continue
		}
		if request.Name != "" && (presence.Name != request.Name || (request.From != "" && presence.Assistant != request.From)) {
			continue
		}
		physical := presence.Path
		if presence.Form == provider.FormReference {
			physical = presence.Target
		}
		if seen[physical] {
			continue
		}
		seen[physical] = true
		candidates = append(candidates, CandidateDto{
			Name: presence.Name, Form: CandidateForm(presence.Form), Assistant: presence.Assistant, Path: presence.Path, Target: presence.Target,
		})
	}
	if request.Name != "" && len(candidates) == 0 {
		return ResolutionDto{}, fmt.Errorf("%w %s", ErrSkillNotFound, request.Name)
	}
	return ResolutionDto{Candidates: candidates}, nil
}

// Adopt takes the chosen candidates into the library and gives them to the chosen assistants.
func (useCase *AdoptionUseCase) Adopt(ctx context.Context, request AdoptionRequest) (hub.ChangeReportDto, error) {
	if request.As != "" && len(request.Candidates) != 1 {
		return hub.ChangeReportDto{}, ErrRenameNeedsOneSkill
	}
	admissions := []hub.AdmissionVo{}
	for _, candidate := range request.Candidates {
		admission, err := NewCandidateDomain(candidate).ToAdmission(request.Assistants, request.As)
		if err != nil {
			return hub.ChangeReportDto{}, err
		}
		admissions = append(admissions, admission)
	}
	return useCase.library.Admit(ctx, hub.AdmitRequest{Skills: admissions, DryRun: request.DryRun})
}

func (useCase *AdoptionUseCase) resolveFolder(path string) (ResolutionDto, error) {
	inspection, err := skill.NewSourceTreeDomain(path).Inspect()
	if err != nil {
		return ResolutionDto{}, err
	}
	if inspection.Kind == skill.SourceKindNone {
		return ResolutionDto{}, fmt.Errorf("%w %s", ErrNoSkillsFound, path)
	}
	resolution := ResolutionDto{Kind: inspection.Kind, Excluded: inspection.Excluded}
	for _, found := range inspection.Skills {
		source, _ := filepath.EvalSymlinks(found.Path)
		name := found.Name
		if document, err := skill.NewFolderDomain(source).Document(); err == nil && document.HasStatedName() {
			name = document.Name()
		}
		resolution.Candidates = append(resolution.Candidates, CandidateDto{Name: name, Form: FormFolder, Path: source})
	}
	for _, command := range inspection.Commands {
		resolution.Candidates = append(resolution.Candidates, CandidateDto{
			Name: command.Command.GeneratedName(command.Bundle), Form: FormCommand, Path: command.Path, Bundle: command.Bundle,
		})
	}
	return resolution, nil
}

func isInside(path, root string) bool {
	if path == "" {
		return false
	}
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		resolvedRoot = root
	}
	return strings.HasPrefix(path, resolvedRoot+string(filepath.Separator)) || strings.HasPrefix(path, root+string(filepath.Separator))
}
