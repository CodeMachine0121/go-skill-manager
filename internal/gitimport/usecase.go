package gitimport

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/CodeMachine0121/go-skill-manager/internal/adoption"
	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

const shortCommitLength = 7

// versionControlDirectory is where a clone keeps its history.
const versionControlDirectory = ".git"

// GitImportUseCase imports skills from git repositories and keeps them up to date. A repository's skills are kept
// in a clone of it: the plugin folder is the clone, whole and with its history.
type GitImportUseCase struct {
	git     iGitRepositoryProxy
	library *hub.LibraryUseCase
	// downloads holds clones only while an import or an update uses them; none is kept there.
	downloads string
	// legacyCache is where earlier versions kept their downloads; records that still name a file there are followed.
	legacyCache string
	// downloading lets one import or update at a time download, so two never race for the same library change.
	downloading *sync.Mutex
}

// NewGitImportUseCase builds the use case; metadata is the library's own folder, where clones wait while an import
// or an update uses them.
func NewGitImportUseCase(git iGitRepositoryProxy, library *hub.LibraryUseCase, metadata string) *GitImportUseCase {
	return &GitImportUseCase{git: git, library: library, downloads: filepath.Join(metadata, "downloads"),
		legacyCache: filepath.Join(metadata, "cache"), downloading: new(sync.Mutex)}
}

// Fetch clones the repository and reports the skills and slash commands it offers. The clone waits for Import or
// Discard; a repository with nothing to offer is not kept.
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
	download, err := useCase.clone(ctx, reference.URL, reference.Ref, reference.CacheKey(), true)
	if err != nil {
		return ImportPreviewDto{}, err
	}
	root := filepath.Join(download.directory, filepath.FromSlash(reference.Subpath))
	preview := ImportPreviewDto{
		Repository: reference.DisplayName(), URL: reference.URL, Ref: reference.Ref, Commit: download.commit, Root: root,
		Download: download.directory, Downloads: []string{download.directory},
	}
	if _, err := os.Stat(root); err != nil {
		useCase.Discard(preview)
		return ImportPreviewDto{}, fmt.Errorf("%s/%s: %w", reference.DisplayName(), reference.Subpath, ErrSubpathNotFound)
	}
	if marketplace, found := skill.NewSourceTreeDomain(root).Marketplace(); found {
		preview.Kind, preview.Bundles = skill.SourceKindMarketplace, NewMarketplaceDomain(marketplace, reference, download.directory).Bundles()
		return preview, nil
	}
	inspection, err := skill.NewSourceTreeDomain(root).Inspect()
	if err != nil {
		useCase.Discard(preview)
		return ImportPreviewDto{}, err
	}
	if inspection.Kind == skill.SourceKindNone {
		useCase.Discard(preview)
		return ImportPreviewDto{}, fmt.Errorf("%s (looked for: %s): %w", reference.DisplayName(), strings.Join(skill.SearchedLocations, "; "), ErrNoSkillsFound)
	}
	preview.Kind, preview.Excluded = inspection.Kind, inspection.Excluded
	preview.Skills, preview.Commands = download.Offered(inspection, ImportableSourceVo{})
	return preview, nil
}

// Discard removes the clones a preview was read from, when the developer does not import from it.
func (useCase *GitImportUseCase) Discard(preview ImportPreviewDto) {
	for _, directory := range preview.Downloads {
		_ = os.RemoveAll(directory)
	}
}

// Import takes the chosen skills into the library in their plugin's folder, which is the repository's clone kept
// whole; generates skills from the chosen slash commands; and gives them to the chosen assistants. Once it has
// imported, the preview's clones are gone.
func (useCase *GitImportUseCase) Import(ctx context.Context, request ImportRequest) (hub.ChangeReportDto, error) {
	chosen := map[string]bool{}
	for _, name := range request.Names {
		chosen[name] = true
	}
	// Every skill a plugin offers, chosen or not, so an update can tell the skills it adds later.
	offeredIn := func(download, pluginRoot string) []string {
		offered := []string{}
		for _, importable := range request.Preview.Skills {
			inPlugin, err := filepath.Rel(pluginRoot, importable.Path)
			if err != nil || !filepath.IsLocal(inPlugin) {
				continue
			}
			if place, err := filepath.Rel(download, importable.Path); err == nil && filepath.IsLocal(place) {
				offered = append(offered, filepath.ToSlash(place))
			}
		}
		return offered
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
		download := filepath.Clean(strings.TrimSuffix(importable.Path, filepath.FromSlash(importable.RelativePath)))
		if importable.Command {
			admission, err := adoption.NewCandidateDomain(adoption.CandidateDto{
				Name: importable.Name, Form: adoption.FormCommand, Path: importable.Path, Bundle: importable.Bundle,
			}).ToAdmission(request.Assistants, request.As)
			if err != nil {
				return hub.ChangeReportDto{}, err
			}
			// The slash command is read again from a fresh clone on update; the clone it came from is not kept.
			admission.Origin.Path, admission.Origin.Subpath = "", importable.RelativePath
			admission.Origin.Repository, admission.Origin.Reference, admission.Origin.Commit = origin.Repository, origin.Reference, origin.Commit
			admission.Origin.BundlePath, admission.Origin.Marketplace, admission.Origin.MarketplaceReference =
				origin.BundlePath, origin.Marketplace, origin.MarketplaceReference
			admissions = append(admissions, admission)
			continue
		}
		origin.Type, origin.Subpath = hub.OriginRepository, importable.RelativePath
		pluginRoot := request.Preview.Root
		if origin.Marketplace != "" {
			pluginRoot = filepath.Join(download, filepath.FromSlash(origin.BundlePath))
		} else if bundlePath, _ := filepath.Rel(download, pluginRoot); bundlePath != "." {
			origin.BundlePath = filepath.ToSlash(bundlePath)
		}
		placement := clonePlacement(origin, download, importable.Path, request.PluginAs, offeredIn(download, pluginRoot))
		admissions = append(admissions, hub.AdmissionVo{
			Name: importable.Name, As: request.As, Source: importable.Path, Placement: hub.PlacementCopy, Assistants: request.Assistants,
			Origin: origin, Plugin: &placement,
		})
	}
	report, err := useCase.library.Admit(ctx, hub.AdmitRequest{Skills: admissions, DryRun: request.DryRun})
	if !request.DryRun {
		useCase.Discard(request.Preview)
	}
	return report, err
}

// clone clones url at ref into a folder of its own among the downloads, named after key.
func (useCase *GitImportUseCase) clone(ctx context.Context, url, ref, key string, history bool) (downloadVo, error) {
	if err := os.MkdirAll(useCase.downloads, 0o755); err != nil {
		return downloadVo{}, fmt.Errorf("create %s: %w", useCase.downloads, err)
	}
	directory, err := os.MkdirTemp(useCase.downloads, key+"-")
	if err != nil {
		return downloadVo{}, fmt.Errorf("create a folder in %s: %w", useCase.downloads, err)
	}
	commit, err := useCase.git.Clone(ctx, url, ref, directory, history)
	if err != nil {
		_ = os.RemoveAll(directory)
		return downloadVo{}, err
	}
	return downloadVo{directory: directory, commit: commit}, nil
}

// discardDownloads removes the clones an update used.
func (useCase *GitImportUseCase) discardDownloads(downloads map[string]downloadVo) {
	for _, download := range downloads {
		if download.directory != "" {
			_ = os.RemoveAll(download.directory)
		}
	}
}

// clonePlacement says where a skill imported from origin is kept: in its plugin folder (named folderAs when given),
// which is the clone at download kept whole, at the skill's place in it. offered are the plugin's skill folders.
func clonePlacement(origin hub.OriginVo, download, skillFolder, folderAs string, offered []string) hub.PluginPlacementVo {
	source, _ := hub.NewUpdateSourceVo(hub.LibrarySkillDto{Kind: hub.KindOwned, Origin: origin})
	place, _ := filepath.Rel(download, skillFolder)
	folder := source.Folder
	if folderAs != "" {
		folder = folderAs
	}
	return hub.PluginPlacementVo{Folder: folder, Source: source.PluginSource, Root: download, Place: filepath.ToSlash(place),
		DisplayRoot: download, Clone: true, Commit: origin.Commit, PluginRoot: origin.BundlePath, Offered: offered}
}

// ShortCommit is the abbreviated form of a commit people see.
func ShortCommit(commit string) string {
	if len(commit) > shortCommitLength {
		return commit[:shortCommitLength]
	}
	return commit
}
