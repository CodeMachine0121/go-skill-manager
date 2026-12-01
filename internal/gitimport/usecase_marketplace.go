package gitimport

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

// ChooseBundles downloads the chosen plugins of a fetched marketplace, each place once, and offers their skills
// and slash commands. A plugin that cannot be downloaded is reported in Unreachable and one that is another
// marketplace in Notices; deciding whether to go on without them is left to the caller.
func (useCase *GitImportUseCase) ChooseBundles(ctx context.Context, request BundleChoiceRequest) (ImportPreviewDto, error) {
	useCase.downloading.Lock()
	defer useCase.downloading.Unlock()
	preview := request.Preview
	marketplace, found := skill.NewSourceTreeDomain(preview.Root).Marketplace()
	if !found {
		return ImportPreviewDto{}, fmt.Errorf("%s: %w", preview.Repository, ErrNotMarketplace)
	}
	self, _ := NewReferenceVo(preview.URL)
	self.URL, self.Ref = preview.URL, preview.Ref
	own := downloadVo{directory: preview.Download, commit: preview.Commit}
	domain := NewMarketplaceDomain(marketplace, self, own.directory)
	chosen, err := useCase.chosenBundles(domain, request.Bundles)
	if err != nil {
		return ImportPreviewDto{}, err
	}
	preview.Skills, preview.Commands, preview.Excluded, preview.Unreachable, preview.Notices = nil, nil, nil, nil, nil
	downloads := map[string]downloadVo{}
	// The plugins' clones wait with the preview for Import or Discard; when there is nothing to import they go.
	plugins := func() []string {
		directories := []string{}
		for _, download := range downloads {
			if download.directory != "" && download.directory != own.directory {
				directories = append(directories, download.directory)
			}
		}
		return directories
	}
	failed := func(err error) (ImportPreviewDto, error) {
		useCase.Discard(ImportPreviewDto{Downloads: plugins()})
		return ImportPreviewDto{}, err
	}
	excluded := map[string]bool{}
	for _, name := range chosen {
		place, _ := domain.Place(name)
		download, problem := useCase.download(ctx, place, own, downloads, true)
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
			return failed(err)
		}
		source := ImportableSourceVo{Bundle: name, Repository: place.URL, Ref: place.Ref, Commit: download.commit, BundlePath: place.Subpath}
		skills, commands := download.Offered(inspection, source)
		preview.Skills = append(preview.Skills, skills...)
		preview.Commands = append(preview.Commands, commands...)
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
		return failed(fmt.Errorf("%s: %w", strings.Join(reasons, "; "), ErrBundlesUnreachable))
	}
	if len(preview.Skills) == 0 && len(preview.Commands) == 0 {
		return failed(fmt.Errorf("the chosen plugins hold no skills or slash commands: %w", ErrNoSkillsFound))
	}
	preview.Downloads = append(slices.Clone(preview.Downloads), plugins()...)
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

// downloadVo is a clone made for an import or an update; problem says why a place could not be cloned.
type downloadVo struct {
	directory string
	commit    string
	problem   string
}

// Offered is what an inspection of this download offers for importing: its skills and slash commands, with their
// place inside the download. source is set when the download is a marketplace plugin.
func (download downloadVo) Offered(inspection skill.SourceInspectionVo, source ImportableSourceVo) ([]ImportableDto, []ImportableDto) {
	skills := []ImportableDto{}
	for _, found := range inspection.Skills {
		relative, _ := filepath.Rel(download.directory, found.Path)
		skills = append(skills, ImportableDto{Name: skill.NewFolderDomain(found.Path).Name(), Path: found.Path,
			RelativePath: filepath.ToSlash(relative), Source: source})
	}
	commands := []ImportableDto{}
	for _, command := range inspection.Commands {
		relative, _ := filepath.Rel(download.directory, command.Path)
		commands = append(commands, ImportableDto{Name: command.Command.GeneratedName(command.Bundle), Path: command.Path,
			RelativePath: filepath.ToSlash(relative), Bundle: command.Bundle, Command: true, Source: source})
	}
	return skills, commands
}

// download clones a plugin's repository, once per place; a plugin inside the marketplace is read from the
// marketplace's own clone. It returns why the plugin cannot be read, or "" when it can.
func (useCase *GitImportUseCase) download(ctx context.Context, place BundlePlaceVo, own downloadVo, downloads map[string]downloadVo,
	history bool) (downloadVo, string) {
	key := place.CacheKey()
	if place.Local() {
		downloads[key] = own
	}
	download, done := downloads[key]
	if !done {
		cloned, err := useCase.clone(ctx, place.URL, place.Ref, key, history)
		download = cloned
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

// refreshMarketplace refreshes the skills that came through one marketplace. The marketplace is read first: a
// plugin no longer listed keeps its skills, a plugin that moved or was fixed to another version is followed (and
// a notice says so), and then each skill is refreshed like any repository skill from where its plugin lives now.
func (useCase *GitImportUseCase) refreshMarketplace(ctx context.Context, skills []hub.LibrarySkillDto, request RefreshRequest, report *RefreshReportDto,
	downloads map[string]downloadVo, folders folderRefreshVo) error {
	origin := skills[0].Origin
	// The marketplace address was recorded from a parsed reference, so it always parses again.
	self, _ := NewReferenceVo(origin.Marketplace)
	self.URL, self.Ref = origin.Marketplace, origin.MarketplaceReference
	own, problem := useCase.download(ctx, NewBundlePlaceVo(self.URL, self.Ref, ""), downloadVo{}, downloads, !request.DryRun)
	if problem != "" {
		for _, librarySkill := range skills {
			report.Items = append(report.Items, RefreshItemDto{Skill: librarySkill.Name, Status: StatusUnreachable,
				Message: fmt.Sprintf("%s: %s", librarySkill.Name, problem)})
		}
		return nil
	}
	marketplace, _ := skill.NewSourceTreeDomain(own.directory).Marketplace()
	domain := NewMarketplaceDomain(marketplace, self, own.directory)
	noticed := map[string]bool{}
	for _, librarySkill := range skills {
		if librarySkill.Kind == hub.KindGenerated {
			librarySkill.Origin.Subpath, librarySkill.Origin.Path = useCase.commandSubpath(librarySkill.Origin), ""
		}
		change := domain.Compare(librarySkill.Origin)
		bundle := librarySkill.Origin.Bundle
		if change.Kind == PlaceNotListed {
			report.Items = append(report.Items, RefreshItemDto{Skill: librarySkill.Name, Status: StatusNotListed,
				Message: fmt.Sprintf("%s kept: %s is no longer listed in the catalogue", librarySkill.Name, bundle)})
			continue
		}
		if !noticed[bundle] {
			noticed[bundle] = true
			switch change.Kind {
			case PlaceMoved:
				report.Notices = append(report.Notices, fmt.Sprintf("%s moved to %s", bundle, change.After.Describe()))
			case PlaceRepinned:
				report.Notices = append(report.Notices, fmt.Sprintf("%s now follows %s instead of %s", bundle, change.After.Version(), change.Before.Version()))
			}
		}
		followed := domain.Follow(librarySkill.Origin, change)
		moved := change.Kind != PlaceSame
		download, problem := useCase.download(ctx, change.After, own, downloads, !request.DryRun)
		var item RefreshItemDto
		var err error
		switch {
		case problem != "":
			item = RefreshItemDto{Skill: librarySkill.Name, Status: StatusUnreachable, Message: fmt.Sprintf("%s: %s", librarySkill.Name, problem)}
		case librarySkill.Kind == hub.KindGenerated:
			item, err = useCase.refreshGenerated(ctx, librarySkill, followed, download, moved, request)
		case folders.note(librarySkill, followed, moved, download):
			continue
		default:
			item, err = useCase.refreshSkill(ctx, librarySkill, followed, download, moved, request)
		}
		if err != nil {
			return err
		}
		report.Items = append(report.Items, item)
	}
	return nil
}
