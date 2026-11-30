package gitimport

import (
	"path"
	"path/filepath"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

// MarketplaceDomain is a downloaded marketplace: its plugins, and where each lives relative to the marketplace's
// own repository.
type MarketplaceDomain struct {
	marketplace skill.MarketplaceVo
	self        ReferenceVo
	directory   string
}

// NewMarketplaceDomain describes marketplace, which was downloaded from self into directory.
func NewMarketplaceDomain(marketplace skill.MarketplaceVo, self ReferenceVo, directory string) MarketplaceDomain {
	return MarketplaceDomain{marketplace: marketplace, self: self, directory: directory}
}

// Bundles is the plugin list people choose from.
func (domain MarketplaceDomain) Bundles() []BundleChoiceDto {
	choices := []BundleChoiceDto{}
	for _, plugin := range domain.marketplace.Plugins {
		choice := BundleChoiceDto{Name: plugin.Name, Description: plugin.Description}
		place, supported := domain.Place(plugin.Name)
		if supported {
			choice.Supported = true
			choice.Place = place.Describe()
		} else {
			choice.Reason = "not supported: " + plugin.Source.Reason
		}
		choices = append(choices, choice)
	}
	return choices
}

// Names lists every plugin, supported or not, in the marketplace's order.
func (domain MarketplaceDomain) Names() []string {
	names := []string{}
	for _, plugin := range domain.marketplace.Plugins {
		names = append(names, plugin.Name)
	}
	return names
}

// Place is where the named plugin is read from. A repository plugin that names the marketplace's own repository
// (at its ref, or at no ref) is read from the marketplace's download. It reports false for a plugin that is not
// listed or cannot be imported.
func (domain MarketplaceDomain) Place(name string) (BundlePlaceVo, bool) {
	for _, plugin := range domain.marketplace.Plugins {
		if plugin.Name != name {
			continue
		}
		source := plugin.Source
		switch source.Kind {
		case skill.PluginSourceLocal:
			subpath, _ := filepath.Rel(domain.directory, source.Path)
			return domain.inside(filepath.ToSlash(subpath)), true
		case skill.PluginSourceRepository:
			return domain.resolve(NewBundlePlaceVo(source.URL, source.Ref, source.Subpath)), true
		}
		return BundlePlaceVo{}, false
	}
	return BundlePlaceVo{}, false
}

// resolve reads a repository place that names the marketplace's own repository (at its ref, or at no ref) from
// the marketplace's download.
func (domain MarketplaceDomain) resolve(place BundlePlaceVo) BundlePlaceVo {
	if place.Reference().SameRepository(domain.self) && (place.Ref == "" || place.Ref == domain.self.Ref) {
		return domain.inside(place.Subpath)
	}
	return place
}

// inside is the place of a folder of the marketplace's own download.
func (domain MarketplaceDomain) inside(subpath string) BundlePlaceVo {
	if subpath == "." {
		subpath = ""
	}
	place := NewBundlePlaceVo(domain.self.URL, domain.self.Ref, subpath)
	place.Folder = filepath.Join(domain.directory, filepath.FromSlash(subpath))
	return place
}

// Listed tells whether the marketplace lists the named plugin, supported or not.
func (domain MarketplaceDomain) Listed(name string) bool {
	for _, plugin := range domain.marketplace.Plugins {
		if plugin.Name == name {
			return true
		}
	}
	return false
}

// Compare says how the plugin a skill came from has changed in the marketplace since the skill was imported.
func (domain MarketplaceDomain) Compare(origin hub.OriginVo) PlaceChangeVo {
	place, found := domain.Place(origin.Bundle)
	if !found {
		return PlaceChangeVo{Kind: PlaceNotListed}
	}
	before := domain.resolve(NewBundlePlaceVo(origin.Repository, origin.Reference, origin.BundlePath))
	change := PlaceChangeVo{Kind: PlaceSame, Before: before, After: place}
	switch {
	case !place.Reference().SameRepository(before.Reference()) || place.Subpath != before.Subpath:
		change.Kind = PlaceMoved
	case place.Ref != before.Ref:
		change.Kind = PlaceRepinned
	}
	return change
}

// Follow rewrites a skill's origin to where its plugin lives now: the plugin's repository, ref and folder, the
// skill's folder inside it, and for a generated skill the slash-command file in the new download.
func (domain MarketplaceDomain) Follow(origin hub.OriginVo, change PlaceChangeVo) hub.OriginVo {
	within, _ := filepath.Rel(filepath.FromSlash("/"+change.Before.Subpath), filepath.FromSlash("/"+origin.Subpath))
	followed := origin
	followed.Repository, followed.Reference, followed.BundlePath = change.After.URL, change.After.Ref, change.After.Subpath
	followed.Subpath = path.Join(change.After.Subpath, filepath.ToSlash(within))
	if origin.Path != "" {
		command, _ := filepath.Rel(domain.folder(change.Before), origin.Path)
		followed.Path = filepath.Join(domain.folder(change.After), command)
	}
	return followed
}

// folder is where a plugin place sits on disk: inside the marketplace's download, or in its own download.
func (domain MarketplaceDomain) folder(place BundlePlaceVo) string {
	if place.Local() {
		return place.Folder
	}
	return filepath.Join(filepath.Dir(domain.directory), place.CacheKey(), filepath.FromSlash(place.Subpath))
}
