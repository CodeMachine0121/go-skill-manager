package hub

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

var (
	repositoryShorthandPattern = regexp.MustCompile(`^([\w.-]+)/([\w.-]+)$`)
	repositoryWebPattern       = regexp.MustCompile(`^(https?)://([^/]+)/([^/]+)/([^/]+?)(?:\.git)?(?:/tree/([^/]+)(?:/(.+?))?)?/?$`)
	repositorySSHPattern       = regexp.MustCompile(`^git@([^:]+):([^/]+)/([^/]+?)(?:\.git)?$`)
)

// RepositoryReferenceVo is a parsed git repository address.
type RepositoryReferenceVo struct {
	URL        string
	Owner      string
	Repository string
	Ref        string
	Subpath    string
}

// NewRepositoryReferenceVo parses "owner/repo", "https://github.com/owner/repo[/tree/<ref>/<folder>]",
// "git@host:owner/repo.git" or a file:// URL.
func NewRepositoryReferenceVo(input string) (RepositoryReferenceVo, error) {
	trimmed := strings.TrimSpace(input)
	if match := repositoryShorthandPattern.FindStringSubmatch(trimmed); match != nil {
		return RepositoryReferenceVo{URL: "https://github.com/" + match[1] + "/" + match[2] + ".git", Owner: match[1], Repository: match[2]}, nil
	}
	if match := repositoryWebPattern.FindStringSubmatch(trimmed); match != nil {
		return RepositoryReferenceVo{
			URL:   match[1] + "://" + match[2] + "/" + match[3] + "/" + match[4] + ".git",
			Owner: match[3], Repository: match[4], Ref: match[5], Subpath: match[6],
		}, nil
	}
	if match := repositorySSHPattern.FindStringSubmatch(trimmed); match != nil {
		return RepositoryReferenceVo{URL: trimmed, Owner: match[2], Repository: match[3]}, nil
	}
	if strings.HasPrefix(trimmed, "file://") {
		location := strings.TrimSuffix(strings.TrimPrefix(trimmed, "file://"), "/")
		return RepositoryReferenceVo{URL: trimmed, Owner: path.Base(path.Dir(location)), Repository: strings.TrimSuffix(path.Base(location), ".git")}, nil
	}
	return RepositoryReferenceVo{}, fmt.Errorf("%q: %w", input, ErrInvalidRepositoryReference)
}

// DisplayName is "owner/repo".
func (reference RepositoryReferenceVo) DisplayName() string {
	return reference.Owner + "/" + reference.Repository
}

// Location is the address without scheme, user, trailing ".git" or letter case: "github.com/owner/repo".
func (reference RepositoryReferenceVo) Location() string {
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

// SameRepository tells whether both references name one repository, however the address is written.
func (reference RepositoryReferenceVo) SameRepository(other RepositoryReferenceVo) bool {
	return reference.Location() == other.Location()
}

// NewRepositoryReferenceOrFallbackVo parses url, naming an unparsed address after its last path element.
func NewRepositoryReferenceOrFallbackVo(url string) RepositoryReferenceVo {
	reference, err := NewRepositoryReferenceVo(url)
	if err != nil {
		return RepositoryReferenceVo{URL: url, Owner: "repository", Repository: strings.TrimSuffix(path.Base(url), ".git")}
	}
	return reference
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
func NewUpdateSourceVo(librarySkill LibrarySkillDto) (UpdateSourceVo, bool) {
	origin := librarySkill.Origin
	fromRepository := librarySkill.Kind == KindOwned && origin.Type == OriginRepository
	generatedFromRepository := librarySkill.Kind == KindGenerated && origin.Repository != ""
	switch {
	case !fromRepository && !generatedFromRepository:
		return UpdateSourceVo{}, false
	case origin.Marketplace != "":
		key := "marketplace " + origin.Marketplace + "#" + origin.MarketplaceReference + "#" + origin.Bundle
		return UpdateSourceVo{
			Key: key, Name: origin.Bundle, From: NewRepositoryReferenceOrFallbackVo(origin.Marketplace).DisplayName(),
			Folder: origin.Bundle, PluginSource: key,
		}, true
	}
	reference := NewRepositoryReferenceOrFallbackVo(origin.Repository)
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
func NewPluginIdentityVo(librarySkill LibrarySkillDto) (PluginIdentityVo, bool) {
	origin := librarySkill.Origin
	if source, imported := NewUpdateSourceVo(librarySkill); imported {
		identity := PluginIdentityVo{Key: source.PluginSource, Name: source.Folder, From: source.From, UpdateSource: source.Key}
		if source.From == "" {
			identity.From = source.Name
			identity.Repository = NewRepositoryReferenceOrFallbackVo(origin.Repository).DisplayName()
		}
		if librarySkill.Plugin != "" {
			identity.Name = librarySkill.Plugin
		}
		return identity, true
	}
	if origin.Type == OriginBundle {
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
	case librarySkill.Kind == KindLinked:
		folder = librarySkill.Target
	case librarySkill.Kind == KindGenerated && origin.Type == OriginCommand:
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
