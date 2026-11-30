package gitimport

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

// ChooseBundles downloads the chosen plugins of a fetched marketplace, each place once, and offers their skills
// and slash commands. A plugin that cannot be downloaded is reported in Unreachable and one that is another
// marketplace in Notices; deciding whether to go on without them is left to the caller.
func (useCase *GitImportUseCase) ChooseBundles(ctx context.Context, request BundleChoiceRequest) (ImportPreviewDto, error) {
	preview := request.Preview
	marketplace, found := skill.NewSourceTreeDomain(preview.Root).Marketplace()
	if !found {
		return ImportPreviewDto{}, fmt.Errorf("%s: %w", preview.Repository, ErrNotMarketplace)
	}
	self, _ := NewReferenceVo(preview.URL)
	self.URL, self.Ref = preview.URL, preview.Ref
	own := downloadVo{directory: filepath.Join(useCase.cacheRoot, self.CacheKey()), commit: preview.Commit}
	domain := NewMarketplaceDomain(marketplace, self, own.directory)
	chosen, err := useCase.chosenBundles(domain, request.Bundles)
	if err != nil {
		return ImportPreviewDto{}, err
	}
	preview.Skills, preview.Commands, preview.Excluded, preview.Unreachable, preview.Notices = nil, nil, nil, nil, nil
	downloads := map[string]downloadVo{}
	excluded := map[string]bool{}
	for _, name := range chosen {
		place, _ := domain.Place(name)
		download, problem := useCase.download(ctx, place, own, downloads)
		if problem != "" {
			preview.Unreachable = append(preview.Unreachable, BundleProblemDto{Bundle: name, Reason: problem})
			continue
		}
		folder := filepath.Join(download.directory, filepath.FromSlash(place.Subpath))
		if !place.Local() {
			if _, isMarketplace := skill.NewSourceTreeDomain(folder).Marketplace(); isMarketplace {
				preview.Notices = append(preview.Notices, BundleProblemDto{Bundle: name,
					Reason: fmt.Sprintf("%s is another catalogue; import %s on its own", name, place.Reference().DisplayName())})
				continue
			}
		}
		inspection, err := skill.NewSourceTreeDomain(folder).InspectBundle(name)
		if err != nil {
			return ImportPreviewDto{}, err
		}
		source := ImportableSourceVo{Bundle: name, Repository: place.URL, Ref: place.Ref, Commit: download.commit, BundlePath: place.Subpath}
		for _, found := range inspection.Skills {
			relative, _ := filepath.Rel(download.directory, found.Path)
			preview.Skills = append(preview.Skills, ImportableDto{Name: skill.NewFolderDomain(found.Path).Name(), Path: found.Path,
				RelativePath: filepath.ToSlash(relative), Source: source})
		}
		for _, command := range inspection.Commands {
			preview.Commands = append(preview.Commands, ImportableDto{Name: command.Command.GeneratedName(name), Path: command.Path,
				Bundle: name, Command: true, Source: source})
		}
		for _, label := range inspection.Excluded {
			if !excluded[label] {
				excluded[label] = true
				preview.Excluded = append(preview.Excluded, label)
			}
		}
	}
	if len(preview.Unreachable) == len(chosen) {
		reasons := []string{}
		for _, problem := range preview.Unreachable {
			reasons = append(reasons, problem.Bundle+": "+problem.Reason)
		}
		return ImportPreviewDto{}, fmt.Errorf("%s: %w", strings.Join(reasons, "; "), ErrBundlesUnreachable)
	}
	if len(preview.Skills) == 0 && len(preview.Commands) == 0 {
		return ImportPreviewDto{}, fmt.Errorf("the chosen plugins hold no skills or slash commands: %w", ErrNoSkillsFound)
	}
	return preview, nil
}

// chosenBundles checks the named plugins against the marketplace; no names means every supported plugin.
func (useCase *GitImportUseCase) chosenBundles(domain MarketplaceDomain, names []string) ([]string, error) {
	if len(names) == 0 {
		for _, name := range domain.Names() {
			if _, supported := domain.Place(name); supported {
				names = append(names, name)
			}
		}
		return names, nil
	}
	for _, name := range names {
		if !domain.Listed(name) {
			return nil, fmt.Errorf("%s is not listed in the catalogue; it lists: %s: %w", name, strings.Join(domain.Names(), ", "), ErrBundleNotListed)
		}
		if _, supported := domain.Place(name); !supported {
			return nil, fmt.Errorf("%s: %w", name, ErrBundleNotSupported)
		}
	}
	return names, nil
}

// downloadVo is a plugin place downloaded for this choice.
type downloadVo struct {
	directory string
	commit    string
	problem   string
}

// download makes a plugin's repository available, once per place; a plugin inside the marketplace is read from
// the marketplace's own download. It returns why the plugin cannot be read, or "" when it can.
func (useCase *GitImportUseCase) download(ctx context.Context, place BundlePlaceVo, own downloadVo, downloads map[string]downloadVo) (downloadVo, string) {
	key := place.CacheKey()
	if place.Local() {
		downloads[key] = own
	}
	download, done := downloads[key]
	if !done {
		download.directory = filepath.Join(useCase.cacheRoot, key)
		commit, err := useCase.clone(ctx, place.URL, place.Ref, download.directory)
		download.commit = commit
		if err != nil {
			download.problem = err.Error()
		}
		downloads[key] = download
	}
	if download.problem != "" {
		return downloadVo{}, download.problem
	}
	if _, err := os.Stat(filepath.Join(download.directory, filepath.FromSlash(place.Subpath))); err != nil {
		return downloadVo{}, fmt.Sprintf("%s: %v", place.Subpath, ErrSubpathNotFound)
	}
	return download, ""
}
