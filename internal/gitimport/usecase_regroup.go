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
// from a plugin an assistant installed — into its plugin folder: a clone of the repository, or the installed
// plugin's shared files. A skill whose source cannot be reached stays where it is, with the reason, and the others
// are still moved.
func (useCase *GitImportUseCase) Regroup(ctx context.Context, request RegroupRequest) (RegroupReportDto, error) {
	useCase.downloading.Lock()
	defer useCase.downloading.Unlock()
	snapshot, err := useCase.library.Snapshot(ctx)
	if err != nil {
		return RegroupReportDto{}, err
	}
	report := RegroupReportDto{DryRun: request.DryRun}
	downloads := map[string]downloadVo{}
	defer useCase.discardDownloads(downloads)
	for _, librarySkill := range snapshot.Skills {
		origin := librarySkill.Origin
		if librarySkill.Kind != hub.KindOwned || librarySkill.Plugin != "" {
			continue
		}
		var placement *hub.PluginPlacementVo
		var problem string
		switch origin.Type {
		case hub.OriginRepository:
			placement, problem = useCase.repositoryPlacement(ctx, origin, downloads, !request.DryRun)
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

// repositoryPlacement clones the repository a skill was imported from, once per repository and ref, and says where
// in the clone the skill belongs; or why it cannot.
func (useCase *GitImportUseCase) repositoryPlacement(ctx context.Context, origin hub.OriginVo, downloads map[string]downloadVo,
	history bool) (*hub.PluginPlacementVo, string) {
	download, problem := useCase.download(ctx, NewBundlePlaceVo(origin.Repository, origin.Reference, ""), downloadVo{}, downloads, history)
	if problem != "" {
		return nil, "its repository could not be reached: " + problem
	}
	if _, err := os.Stat(filepath.Join(download.directory, filepath.FromSlash(origin.BundlePath))); err != nil {
		return nil, fmt.Sprintf("its plugin is no longer at %s in its repository", origin.BundlePath)
	}
	work := folderWorkVo{download: download, root: origin.BundlePath, bundle: origin.Bundle}
	if origin.Marketplace == "" {
		work.bundle = ""
	}
	offered, err := work.offered()
	if err != nil {
		return nil, err.Error()
	}
	origin.Commit = download.commit
	placement := clonePlacement(origin, download.directory, filepath.Join(download.directory, filepath.FromSlash(origin.Subpath)), "", offered)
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
