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
	"sync"

	"github.com/CodeMachine0121/go-skill-manager/internal/adoption"
	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

const shortCommitLength = 7

// GitImportUseCase imports and refreshes skills from git repositories.
type GitImportUseCase struct {
	git       iGitRepositoryProxy
	library   *hub.LibraryUseCase
	cacheRoot string
	// downloading lets one operation at a time write the download cache, which marketplaces and plugins share.
	downloading *sync.Mutex
}

// NewGitImportUseCase builds the use case; downloads are kept under cacheRoot.
func NewGitImportUseCase(git iGitRepositoryProxy, library *hub.LibraryUseCase, cacheRoot string) *GitImportUseCase {
	return &GitImportUseCase{git: git, library: library, cacheRoot: cacheRoot, downloading: new(sync.Mutex)}
}

// Fetch downloads the repository and reports the skills and slash commands it offers. A repository with
// nothing to offer is not kept.
func (useCase *GitImportUseCase) Fetch(ctx context.Context, request FetchRequest) (ImportPreviewDto, error) {
	useCase.downloading.Lock()
	defer useCase.downloading.Unlock()
	reference, err := NewReferenceVo(request.Reference)
	if err != nil {
		return ImportPreviewDto{}, err
	}
	if request.Ref != "" {
		reference.Ref = request.Ref
	}
	directory := filepath.Join(useCase.cacheRoot, reference.CacheKey())
	commit, err := useCase.clone(ctx, reference.URL, reference.Ref, directory)
	if err != nil {
		return ImportPreviewDto{}, err
	}
	root := filepath.Join(directory, filepath.FromSlash(reference.Subpath))
	if _, err := os.Stat(root); err != nil {
		_ = os.RemoveAll(directory)
		return ImportPreviewDto{}, fmt.Errorf("%s/%s: %w", reference.DisplayName(), reference.Subpath, ErrSubpathNotFound)
	}
	if marketplace, found := skill.NewSourceTreeDomain(root).Marketplace(); found {
		return ImportPreviewDto{
			Repository: reference.DisplayName(), URL: reference.URL, Ref: reference.Ref, Commit: commit, Root: root,
			Kind: skill.SourceKindMarketplace, Bundles: NewMarketplaceDomain(marketplace, reference, directory).Bundles(),
		}, nil
	}
	inspection, err := skill.NewSourceTreeDomain(root).Inspect()
	if err != nil {
		_ = os.RemoveAll(directory)
		return ImportPreviewDto{}, err
	}
	if inspection.Kind == skill.SourceKindNone {
		_ = os.RemoveAll(directory)
		return ImportPreviewDto{}, fmt.Errorf("%s (looked for: %s): %w", reference.DisplayName(), strings.Join(skill.SearchedLocations, "; "), ErrNoSkillsFound)
	}
	preview := ImportPreviewDto{
		Repository: reference.DisplayName(), URL: reference.URL, Ref: reference.Ref, Commit: commit, Root: root,
		Kind: inspection.Kind, Excluded: inspection.Excluded,
	}
	preview.Skills, preview.Commands = downloadVo{directory: directory, commit: commit}.Offered(inspection, ImportableSourceVo{})
	return preview, nil
}

// Import copies the chosen skills into the library, generates skills from the chosen slash commands, and gives
// them to the chosen assistants.
func (useCase *GitImportUseCase) Import(ctx context.Context, request ImportRequest) (hub.ChangeReportDto, error) {
	chosen := map[string]bool{}
	for _, name := range request.Names {
		chosen[name] = true
	}
	admissions := []hub.AdmissionVo{}
	for _, importable := range append(append([]ImportableDto{}, request.Preview.Skills...), request.Preview.Commands...) {
		if len(chosen) > 0 && !chosen[importable.Name] {
			continue
		}
		origin := hub.OriginVo{Repository: request.Preview.URL, Reference: request.Preview.Ref, Commit: request.Preview.Commit}
		if source := importable.Source; source.Repository != "" {
			origin = hub.OriginVo{Repository: source.Repository, Reference: source.Ref, Commit: source.Commit, Bundle: source.Bundle,
				BundlePath: source.BundlePath, Marketplace: request.Preview.URL, MarketplaceReference: request.Preview.Ref}
		}
		if importable.Command {
			admission, err := adoption.NewCandidateDomain(adoption.CandidateDto{
				Name: importable.Name, Form: adoption.FormCommand, Path: importable.Path, Bundle: importable.Bundle,
			}).ToAdmission(request.Assistants, request.As)
			if err != nil {
				return hub.ChangeReportDto{}, err
			}
			admission.Origin.Repository, admission.Origin.Reference, admission.Origin.Commit = origin.Repository, origin.Reference, origin.Commit
			admission.Origin.BundlePath, admission.Origin.Marketplace, admission.Origin.MarketplaceReference =
				origin.BundlePath, origin.Marketplace, origin.MarketplaceReference
			admissions = append(admissions, admission)
			continue
		}
		origin.Type, origin.Subpath = hub.OriginRepository, importable.RelativePath
		admissions = append(admissions, hub.AdmissionVo{
			Name: importable.Name, As: request.As, Source: importable.Path, Placement: hub.PlacementCopy, Assistants: request.Assistants, Origin: origin,
		})
	}
	return useCase.library.Admit(ctx, hub.AdmitRequest{Skills: admissions, DryRun: request.DryRun})
}

// Refresh brings imported skills up to date with their repositories. A skill the developer edited in the library
// is kept, overwritten or reported as a conflict, according to the request's policy.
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
		source, imported := NewUpdateSourceVo(librarySkill)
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
	for _, key := range marketplaceOrder {
		if err := useCase.refreshMarketplace(ctx, marketplaces[key], request, &report); err != nil {
			return report, err
		}
	}
	for _, key := range order {
		items, err := useCase.refreshRepository(ctx, groups[key], request)
		if err != nil {
			return report, err
		}
		report.Items = append(report.Items, items...)
	}
	return report, nil
}

func (useCase *GitImportUseCase) refreshRepository(ctx context.Context, skills []hub.LibrarySkillDto, request RefreshRequest) ([]RefreshItemDto, error) {
	origin := skills[0].Origin
	reference, err := NewReferenceVo(origin.Repository)
	if err != nil {
		reference = ReferenceVo{URL: origin.Repository, Owner: "repository", Repository: filepath.Base(origin.Repository)}
	}
	directory := filepath.Join(useCase.cacheRoot, reference.CacheKey())
	commit, cloneErr := useCase.clone(ctx, origin.Repository, origin.Reference, directory)
	items := []RefreshItemDto{}
	for _, librarySkill := range skills {
		item, err := useCase.refreshSkill(ctx, librarySkill, directory, commit, cloneErr, false, request)
		if err != nil {
			return items, err
		}
		items = append(items, item)
	}
	return items, nil
}

// refreshSkill brings one skill up to date with its download. A skill whose place did not move and whose upstream
// content is what the library last wrote is up to date even when the commit moved on.
func (useCase *GitImportUseCase) refreshSkill(ctx context.Context, librarySkill hub.LibrarySkillDto, directory, commit string,
	cloneErr error, moved bool, request RefreshRequest) (RefreshItemDto, error) {
	name := librarySkill.Name
	origin := librarySkill.Origin
	upToDate := RefreshItemDto{Skill: name, Status: StatusUpToDate, Message: name + " is up to date"}
	switch {
	case cloneErr != nil:
		return RefreshItemDto{Skill: name, Status: StatusUnreachable, Message: fmt.Sprintf("%s: %v", name, cloneErr)}, nil
	case commit == origin.Commit && !moved:
		return upToDate, nil
	}
	if librarySkill.Kind == hub.KindGenerated {
		if command, err := skill.NewCommandFileDomain(origin.Path); err == nil && !moved && command.Fingerprint() == origin.SourceHash {
			return upToDate, nil
		}
		return useCase.refreshGenerated(ctx, librarySkill, commit, request)
	}
	upstream := filepath.Join(directory, filepath.FromSlash(origin.Subpath))
	if _, err := os.Stat(filepath.Join(upstream, skill.DocumentFileName)); errors.Is(err, fs.ErrNotExist) {
		return RefreshItemDto{Skill: name, Status: StatusMissingUpstream, Message: name + " no longer exists in the repository; the library copy is kept"}, nil
	}
	if libraryName, err := skill.NewNameVo(name); err == nil && !moved {
		if upstreamHash, err := skill.NewFolderDomain(upstream).ContentHashAs(libraryName); err == nil && upstreamHash == origin.ContentHash {
			return upToDate, nil
		}
	}
	current, err := skill.NewFolderDomain(librarySkill.Path).ContentHash()
	if err != nil {
		return RefreshItemDto{}, err
	}
	if current != origin.ContentHash && request.Policy != PolicyOverwrite && !slices.Contains(request.Overwrite, name) {
		changed, err := skill.NewFolderDomain(librarySkill.Path).ChangedFiles(skill.NewFolderDomain(upstream))
		if err != nil {
			return RefreshItemDto{}, err
		}
		if request.Policy == PolicyAsk {
			return RefreshItemDto{Skill: name, Status: StatusConflict, ChangedFiles: changed,
				Message: name + " has local edits and a newer version in the repository"}, nil
		}
		return RefreshItemDto{Skill: name, Status: StatusKeptLocalEdits, ChangedFiles: changed,
			Message: name + " was skipped because it has local edits"}, nil
	}
	origin.Commit = commit
	if _, err := useCase.library.Replace(ctx, hub.ReplacementRequest{Skill: name, Source: upstream, Origin: origin, DryRun: request.DryRun}); err != nil {
		return RefreshItemDto{}, err
	}
	return RefreshItemDto{Skill: name, Status: StatusUpdated, Message: updatedMessage(name, commit, request.DryRun)}, nil
}

// refreshGenerated rebuilds a skill made from one of the repository's slash commands, which the new download
// has just replaced in place.
func (useCase *GitImportUseCase) refreshGenerated(ctx context.Context, librarySkill hub.LibrarySkillDto, commit string, request RefreshRequest) (RefreshItemDto, error) {
	name := librarySkill.Name
	if _, err := os.Stat(librarySkill.Origin.Path); errors.Is(err, fs.ErrNotExist) {
		return RefreshItemDto{Skill: name, Status: StatusMissingUpstream, Message: name + " no longer exists in the repository; the library copy is kept"}, nil
	}
	rebuild := hub.RebuildRequest{Skill: name, Commit: commit, DryRun: request.DryRun}
	if librarySkill.Origin.Marketplace != "" {
		rebuild.Origin = &librarySkill.Origin
	}
	if _, err := useCase.library.Rebuild(ctx, rebuild); err != nil {
		return RefreshItemDto{}, err
	}
	return RefreshItemDto{Skill: name, Status: StatusUpdated, Message: updatedMessage(name, commit, request.DryRun)}, nil
}

// clone downloads into a fresh folder and only then replaces the previous download, so a failed download never
// destroys the copy that skills made from slash commands are rebuilt from.
func (useCase *GitImportUseCase) clone(ctx context.Context, url, ref, directory string) (string, error) {
	download := directory + ".download"
	if err := os.RemoveAll(download); err != nil {
		return "", fmt.Errorf("clear %s: %w", download, err)
	}
	commit, err := useCase.git.Clone(ctx, url, ref, download)
	if err != nil {
		_ = os.RemoveAll(download)
		return "", err
	}
	if err := os.RemoveAll(directory); err != nil {
		_ = os.RemoveAll(download)
		return "", fmt.Errorf("clear %s: %w", directory, err)
	}
	if err := os.Rename(download, directory); err != nil {
		return "", fmt.Errorf("replace %s: %w", directory, err)
	}
	return commit, nil
}

func updatedMessage(name, commit string, dryRun bool) string {
	if dryRun {
		return fmt.Sprintf("%s would be updated to %s", name, ShortCommit(commit))
	}
	return fmt.Sprintf("%s updated to %s", name, ShortCommit(commit))
}

// ShortCommit is the abbreviated form of a commit people see.
func ShortCommit(commit string) string {
	if len(commit) > shortCommitLength {
		return commit[:shortCommitLength]
	}
	return commit
}
