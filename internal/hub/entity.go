package hub

import (
	"sort"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

// RegistryVersion is the format version of registry.json.
const RegistryVersion = 1

// RegistryRecord is what the library remembers: every skill and every connection skillmgr created.
type RegistryRecord struct {
	Version     int                    `json:"version"`
	Skills      map[string]SkillRecord `json:"skills"`
	Connections []ConnectionRecord     `json:"connections"`
	// Plugins are the library's plugin folders, by folder name.
	Plugins map[string]PluginRecord `json:"plugins,omitempty"`
}

// PluginRecord is one plugin folder of the library.
type PluginRecord struct {
	// Source identifies where the folder's skills came from; another source may not use the folder.
	Source string `json:"source"`
	// ContentHash fingerprints the folder's shared files as the library last wrote them.
	ContentHash string `json:"contentHash,omitempty"`
	// AutomaticActions fingerprints, per assistant, the plugin's automatic actions as the library last wrote them.
	AutomaticActions map[string]string `json:"automaticActions,omitempty"`
}

// SkillRecord is one library skill.
type SkillRecord struct {
	Kind   string       `json:"kind"`
	Target string       `json:"target,omitempty"`
	Origin OriginRecord `json:"origin"`
	// Plugin is the plugin folder the skill is kept in; empty when it is held alone.
	Plugin string `json:"plugin,omitempty"`
	// Place is the skill's folder inside its plugin folder, as a slash path.
	Place string `json:"place,omitempty"`
}

// OriginRecord is where a skill came from.
type OriginRecord struct {
	Type        string `json:"type"`
	Assistant   string `json:"assistant,omitempty"`
	Path        string `json:"path,omitempty"`
	Repository  string `json:"repository,omitempty"`
	Reference   string `json:"reference,omitempty"`
	Subpath     string `json:"subpath,omitempty"`
	Commit      string `json:"commit,omitempty"`
	ContentHash string `json:"contentHash,omitempty"`
	SourceHash  string `json:"sourceHash,omitempty"`
	Bundle      string `json:"bundle,omitempty"`

	Marketplace          string `json:"marketplace,omitempty"`
	MarketplaceReference string `json:"marketplaceReference,omitempty"`
	BundlePath           string `json:"bundlePath,omitempty"`
}

// ConnectionRecord is a link skillmgr created so an assistant can use a library skill.
type ConnectionRecord struct {
	Skill     string `json:"skill"`
	Assistant string `json:"assistant"`
	Path      string `json:"path"`
}

// ToDomain loads the record into the library rooted at root.
func (record RegistryRecord) ToDomain(root string) *LibraryDomain {
	skills := make(map[string]SkillRecord, len(record.Skills))
	for name, skill := range record.Skills {
		skills[name] = skill
	}
	connections := append([]ConnectionRecord{}, record.Connections...)
	sort.Slice(connections, func(left, right int) bool {
		if connections[left].Skill != connections[right].Skill {
			return connections[left].Skill < connections[right].Skill
		}
		return connections[left].Assistant < connections[right].Assistant
	})
	plugins := make(map[string]PluginRecord, len(record.Plugins))
	for folder, plugin := range record.Plugins {
		plugins[folder] = plugin
	}
	return &LibraryDomain{root: root, skills: skills, connections: connections, plugins: plugins}
}

// ToVo turns the stored origin into its value form.
func (record OriginRecord) ToVo() OriginVo {
	return OriginVo{
		Type:        OriginType(record.Type),
		Assistant:   provider.Assistant(record.Assistant),
		Path:        record.Path,
		Repository:  record.Repository,
		Reference:   record.Reference,
		Subpath:     record.Subpath,
		Commit:      record.Commit,
		ContentHash: record.ContentHash,
		SourceHash:  record.SourceHash,
		Bundle:      record.Bundle,

		Marketplace:          record.Marketplace,
		MarketplaceReference: record.MarketplaceReference,
		BundlePath:           record.BundlePath,
	}
}
