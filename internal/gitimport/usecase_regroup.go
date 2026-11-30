package gitimport

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/CodeMachine0121/go-skill-manager/internal/adoption"
	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
)

// Regroup moves every owned skill held alone that came from a plugin — imported from a repository, or taken in
// from a plugin an assistant installed — into its plugin folder with the plugin's shared files. A repository is
// downloaded again to bring the shared files; a skill whose source cannot be reached stays where it is, with the
// reason, and the others are still moved.
func (useCase *GitImportUseCase) Regroup(ctx context.Context, request RegroupRequest) (RegroupReportDto, error) {
	useCase.downloading.Lock()
	defer useCase.downloading.Unlock()
	snapshot, err := useCase.library.Snapshot(ctx)
	if err != nil {
		return RegroupReportDto{}, err
	}
	report := RegroupReportDto{DryRun: request.DryRun}
	downloads := map[string]downloadVo{}
	for _, librarySkill := range snapshot.Skills {
		origin := librarySkill.Origin
		if librarySkill.Kind != hub.KindOwned || librarySkill.Plugin != "" {
			continue
		}
		var placement *hub.PluginPlacementVo
		var problem string
		switch origin.Type {
		case hub.OriginRepository:
			placement, problem = useCase.repositoryPlacement(ctx, origin, downloads)
		case hub.OriginBundle:
			placement, problem = installedPlacement(librarySkill)
		default:
			continue
		}
		if problem != "" {
			report.Skipped = append(report.Skipped, hub.SkippedDto{Subject: librarySkill.Name, Reason: problem})
			continue
		}
		if placement == nil || placement.KeepsAlone() {
			continue
		}
		moved, err := useCase.library.Regroup(ctx, hub.RegroupRequest{Skill: librarySkill.Name, Plugin: *placement, DryRun: request.DryRun})
		if errors.Is(err, hub.ErrPluginFolderTaken) {
			report.Skipped = append(report.Skipped, hub.SkippedDto{Subject: librarySkill.Name, Reason: err.Error()})
			continue
		}
		if err != nil {
			return report, err
		}
		report.Moved = append(report.Moved, librarySkill.Name)
		for _, change := range moved.Changes {
			if !slices.Contains(report.Changes, change) {
				report.Changes = append(report.Changes, change)
			}
		}
	}
	return report, nil
}

// repositoryPlacement downloads the repository a skill was imported from, once per repository and ref, and says
// where in its plugin the skill belongs; or why it cannot.
func (useCase *GitImportUseCase) repositoryPlacement(ctx context.Context, origin hub.OriginVo, downloads map[string]downloadVo) (*hub.PluginPlacementVo, string) {
	place := NewBundlePlaceVo(origin.Repository, origin.Reference, "")
	download, done := downloads[place.CacheKey()]
	if !done {
		download.directory = filepath.Join(useCase.cacheRoot, place.CacheKey())
		if _, err := useCase.clone(ctx, origin.Repository, origin.Reference, download.directory); err != nil {
			download.problem = fmt.Sprintf("its repository could not be reached: %v", err)
		}
		downloads[place.CacheKey()] = download
	}
	if download.problem != "" {
		return nil, download.problem
	}
	pluginRoot := filepath.Join(download.directory, filepath.FromSlash(origin.BundlePath))
	placement, err := pluginPlacement(origin, download.directory, pluginRoot, filepath.Join(download.directory, filepath.FromSlash(origin.Subpath)), "")
	if err != nil {
		return nil, err.Error()
	}
	return &placement, ""
}

// installedPlacement says where in its installed plugin a skill taken in from it belongs; or why it cannot.
func installedPlacement(librarySkill hub.LibrarySkillDto) (*hub.PluginPlacementVo, string) {
	origin := librarySkill.Origin
	if _, err := os.Stat(origin.Path); err != nil {
		return nil, "its plugin is no longer installed at " + origin.Path
	}
	admission, err := adoption.NewCandidateDomain(adoption.CandidateDto{
		Name: librarySkill.Name, Form: adoption.FormBundleInstalled, Assistant: origin.Assistant, Path: origin.Path,
	}).ToAdmission(nil, "")
	if err != nil {
		return nil, err.Error()
	}
	return admission.Plugin, ""
}
