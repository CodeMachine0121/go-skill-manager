package hub

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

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
