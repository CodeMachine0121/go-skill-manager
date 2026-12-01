package gitimport

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

var (
	shorthandPattern = regexp.MustCompile(`^([\w.-]+)/([\w.-]+)$`)
	webPattern       = regexp.MustCompile(`^(https?)://([^/]+)/([^/]+)/([^/]+?)(?:\.git)?(?:/tree/([^/]+)(?:/(.+?))?)?/?$`)
	sshPattern       = regexp.MustCompile(`^git@([^:]+):([^/]+)/([^/]+?)(?:\.git)?$`)
	commitPattern    = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// ReferenceVo is a parsed repository reference.
type ReferenceVo struct {
	URL        string
	Owner      string
	Repository string
	Ref        string
	Subpath    string
}

// NewReferenceVo parses "owner/repo", "https://github.com/owner/repo[/tree/<ref>/<folder>]",
// "git@host:owner/repo.git" or a file:// URL.
func NewReferenceVo(input string) (ReferenceVo, error) {
	trimmed := strings.TrimSpace(input)
	if match := shorthandPattern.FindStringSubmatch(trimmed); match != nil {
		return ReferenceVo{URL: "https://github.com/" + match[1] + "/" + match[2] + ".git", Owner: match[1], Repository: match[2]}, nil
	}
	if match := webPattern.FindStringSubmatch(trimmed); match != nil {
		return ReferenceVo{
			URL:   match[1] + "://" + match[2] + "/" + match[3] + "/" + match[4] + ".git",
			Owner: match[3], Repository: match[4], Ref: match[5], Subpath: match[6],
		}, nil
	}
	if match := sshPattern.FindStringSubmatch(trimmed); match != nil {
		return ReferenceVo{URL: trimmed, Owner: match[2], Repository: match[3]}, nil
	}
	if strings.HasPrefix(trimmed, "file://") {
		location := strings.TrimSuffix(strings.TrimPrefix(trimmed, "file://"), "/")
		return ReferenceVo{URL: trimmed, Owner: path.Base(path.Dir(location)), Repository: strings.TrimSuffix(path.Base(location), ".git")}, nil
	}
	return ReferenceVo{}, fmt.Errorf("%q: %w", input, ErrInvalidReference)
}

// DisplayName is "owner/repo".
func (reference ReferenceVo) DisplayName() string {
	return reference.Owner + "/" + reference.Repository
}

// CacheKey names the repository's download folder: "owner__repo" for GitHub, with the host in front for any other
// host and "@ref" after it for a pinned ref, so two hosts or two refs of one repository never share a download.
func (reference ReferenceVo) CacheKey() string {
	safe := strings.NewReplacer("/", "_", "\\", "_", ":", "_")
	key := reference.Owner + "__" + reference.Repository
	if host, _, _ := strings.Cut(reference.location(), "/"); host != "" && host != "github.com" {
		key = safe.Replace(host) + "__" + key
	}
	if reference.Ref != "" {
		key += "@" + safe.Replace(reference.Ref)
	}
	return key
}

// LegacyCacheKey is the download folder name used before hosts and refs were part of it.
func (reference ReferenceVo) LegacyCacheKey() string {
	return reference.Owner + "__" + reference.Repository
}

// SameRepository tells whether both references name one repository, however the address is written.
func (reference ReferenceVo) SameRepository(other ReferenceVo) bool {
	return reference.location() == other.location()
}

// location is the address without scheme, user, trailing ".git" or letter case: "github.com/owner/repo".
func (reference ReferenceVo) location() string {
	location := strings.ToLower(strings.TrimSuffix(strings.TrimSuffix(reference.URL, "/"), ".git"))
	if index := strings.Index(location, "://"); index >= 0 {
		location = location[index+3:]
	} else if strings.HasPrefix(location, "git@") {
		location = strings.Replace(strings.TrimPrefix(location, "git@"), ":", "/", 1)
	}
	if index := strings.Index(location, "@"); index >= 0 && index < strings.Index(location+"/", "/") {
		location = location[index+1:]
	}
	return location
}

// BundlePlaceVo is where a chosen marketplace plugin is read from: a folder of the marketplace's own download,
// or a repository (one folder of it, at a ref) downloaded on its own.
type BundlePlaceVo struct {
	// Folder is set for a plugin inside the marketplace's download; URL, Ref and Subpath then name that download.
	Folder  string
	URL     string
	Ref     string
	Subpath string
}

// NewBundlePlaceVo is the place of a repository plugin.
func NewBundlePlaceVo(url, ref, subpath string) BundlePlaceVo {
	return BundlePlaceVo{URL: url, Ref: ref, Subpath: subpath}
}

// Local tells whether the plugin is inside the marketplace's own download.
func (place BundlePlaceVo) Local() bool {
	return place.Folder != ""
}

// Reference is the place's repository as a parsed reference; an address this tool cannot parse is named after
// its last path element.
func (place BundlePlaceVo) Reference() ReferenceVo {
	reference, err := NewReferenceVo(place.URL)
	if err != nil {
		reference = ReferenceVo{URL: place.URL, Owner: "repository", Repository: strings.TrimSuffix(path.Base(place.URL), ".git")}
	}
	reference.Ref = place.Ref
	return reference
}

// CacheKey names the place's download folder; a ref gets its own folder so two pins never share one.
func (place BundlePlaceVo) CacheKey() string {
	return place.Reference().CacheKey()
}

// Describe says where the plugin lives, for people: "bob/tdd", "bob/tdd (plugins/docs)", "bob/tdd @ v1.2",
// "plugins/a in this repository".
func (place BundlePlaceVo) Describe() string {
	if place.Local() && place.Subpath == "" {
		return "this repository"
	}
	if place.Local() {
		return place.Subpath + " in this repository"
	}
	description := place.Reference().DisplayName()
	if place.Subpath != "" {
		description += " (" + place.Subpath + ")"
	}
	if place.Ref != "" {
		description += " @ " + place.Version()
	}
	return description
}

// Version is the ref people see: a commit abbreviated, a branch or tag as is, "the latest version" when empty.
func (place BundlePlaceVo) Version() string {
	switch {
	case place.Ref == "":
		return "the latest version"
	case commitPattern.MatchString(place.Ref):
		return ShortCommit(place.Ref)
	}
	return place.Ref
}

// UpdateSourceVo is the update source a library skill belongs to.
type UpdateSourceVo struct {
	Key  string
	Name string
	From string
	// Folder is the plugin folder its skills are kept in: the plugin's name, or the repository's.
	Folder string
	// PluginSource identifies the plugin folder's source: the plugin of a marketplace, or the repository folder the
	// skills were imported from.
	PluginSource string
}

// NewUpdateSourceVo groups a library skill: a skill that came through a marketplace belongs to its plugin, any
// other skill imported from a repository to that repository at its ref. Skills not imported from a repository
// have no update source.
func NewUpdateSourceVo(librarySkill hub.LibrarySkillDto) (UpdateSourceVo, bool) {
	origin := librarySkill.Origin
	fromRepository := librarySkill.Kind == hub.KindOwned && origin.Type == hub.OriginRepository
	generatedFromRepository := librarySkill.Kind == hub.KindGenerated && origin.Repository != ""
	switch {
	case !fromRepository && !generatedFromRepository:
		return UpdateSourceVo{}, false
	case origin.Marketplace != "":
		key := "marketplace " + origin.Marketplace + "#" + origin.MarketplaceReference + "#" + origin.Bundle
		return UpdateSourceVo{
			Key: key, Name: origin.Bundle, From: NewBundlePlaceVo(origin.Marketplace, "", "").Reference().DisplayName(),
			Folder: origin.Bundle, PluginSource: key,
		}, true
	}
	reference := NewBundlePlaceVo(origin.Repository, "", "").Reference()
	name := reference.DisplayName()
	if origin.Reference != "" {
		name += " @ " + origin.Reference
	}
	key := "repository " + origin.Repository + "#" + origin.Reference
	return UpdateSourceVo{Key: key, Name: name, Folder: reference.Repository, PluginSource: key + "#" + origin.BundlePath}, true
}

// PluginIdentityVo is the plugin a library skill belongs to.
type PluginIdentityVo struct {
	// Key identifies the plugin by where it came from; skills with the same key belong to one plugin.
	Key string
	// Name is the plugin folder's name, or for a skill held alone the plugin's own name.
	Name string
	// From says where the plugin came from, for people.
	From string
	// Repository is "owner/repo" for a plugin that is a plain repository, which people may call it by as well;
	// empty for any other plugin.
	Repository string
	// UpdateSource is the update source that updates the plugin; empty when it cannot be updated from a repository,
	// and NotUpdatableReason then says why.
	UpdateSource       string
	NotUpdatableReason string
}

// NewPluginIdentityVo is the one rule deciding which plugin a library skill belongs to. A skill imported from a
// repository belongs to its marketplace plugin, or to the repository; a skill taken in from a plugin an assistant
// installed belongs to that plugin; a linked skill, or a skill made from a slash command, belongs to the plugin
// whose folder holds it. A skill kept in a plugin folder takes the folder's name. Skills from an assistant or a
// folder that is no plugin belong to no plugin.
func NewPluginIdentityVo(librarySkill hub.LibrarySkillDto) (PluginIdentityVo, bool) {
	origin := librarySkill.Origin
	if source, imported := NewUpdateSourceVo(librarySkill); imported {
		identity := PluginIdentityVo{Key: source.PluginSource, Name: source.Folder, From: source.From, UpdateSource: source.Key}
		if source.From == "" {
			identity.From = source.Name
			identity.Repository = NewBundlePlaceVo(origin.Repository, "", "").Reference().DisplayName()
		}
		if librarySkill.Plugin != "" {
			identity.Name = librarySkill.Plugin
		}
		return identity, true
	}
	if origin.Type == hub.OriginBundle {
		// The plugin recorded when the skill was taken in; skills taken in before it was recorded fall back to the
		// plugin still installed where they came from.
		name := librarySkill.Plugin
		if name == "" {
			name = origin.Bundle
		}
		if bundle, found := skill.NewFolderDomain(origin.Path).EnclosingBundle(); name == "" && found {
			name = bundle.Name
		}
		if name == "" {
			return PluginIdentityVo{}, false
		}
		return PluginIdentityVo{Key: "installed " + string(origin.Assistant) + " " + name, Name: name,
			From:               "installed in " + origin.Assistant.DisplayName(),
			NotUpdatableReason: name + " came from a plugin an assistant installed; update it in that assistant"}, true
	}
	var folder string
	switch {
	case librarySkill.Kind == hub.KindLinked:
		folder = librarySkill.Target
	case librarySkill.Kind == hub.KindGenerated && origin.Type == hub.OriginCommand:
		folder = origin.Path
	default:
		return PluginIdentityVo{}, false
	}
	bundle, found := skill.NewFolderDomain(folder).EnclosingBundle()
	if !found {
		return PluginIdentityVo{}, false
	}
	return PluginIdentityVo{Key: "folder " + bundle.Root, Name: bundle.Name, From: bundle.Root,
		NotUpdatableReason: bundle.Name + " is kept in " + bundle.Root + "; update it there"}, true
}

// PlaceChangeKind is how a marketplace changed a plugin's place since a skill was imported from it.
type PlaceChangeKind string

// Place changes.
const (
	PlaceSame      PlaceChangeKind = "same"
	PlaceMoved     PlaceChangeKind = "moved"
	PlaceRepinned  PlaceChangeKind = "repinned"
	PlaceNotListed PlaceChangeKind = "not listed"
)

// PlaceChangeVo is a plugin's place when a skill was imported (Before) and in the marketplace now (After).
type PlaceChangeVo struct {
	Kind   PlaceChangeKind
	Before BundlePlaceVo
	After  BundlePlaceVo
}

// RefreshStatus is what a refresh did to one skill.
type RefreshStatus string

// Refresh statuses.
const (
	StatusUpdated         RefreshStatus = "updated"
	StatusUpToDate        RefreshStatus = "up-to-date"
	StatusKeptLocalEdits  RefreshStatus = "kept-local-edits"
	StatusConflict        RefreshStatus = "conflict"
	StatusMissingUpstream RefreshStatus = "missing-upstream"
	StatusUnreachable     RefreshStatus = "unreachable"
	// StatusNotListed means the skill's plugin is no longer in its marketplace; the library copy is kept.
	StatusNotListed RefreshStatus = "not-listed"
	// StatusAdded means the plugin offers a skill it did not offer before, which the library takes in.
	StatusAdded RefreshStatus = "added"
	// StatusSkipped means a skill new in the plugin cannot be taken in, for instance because its name is taken.
	StatusSkipped RefreshStatus = "skipped"
)

// EditPolicy decides what a refresh does with a skill the developer edited in the library.
type EditPolicy string

// Edit policies.
const (
	// PolicyKeep keeps the developer's version.
	PolicyKeep EditPolicy = "keep"
	// PolicyOverwrite replaces it with the repository's version.
	PolicyOverwrite EditPolicy = "overwrite"
	// PolicyAsk changes nothing and reports a conflict, so the caller can ask the developer.
	PolicyAsk EditPolicy = "ask"
)
