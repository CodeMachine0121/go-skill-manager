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
	// Commit is set when the folder is a clone of the plugin's repository, kept whole with its history: the commit
	// the library checked out. A folder without one holds a copy of the plugin made by an earlier version.
	Commit string `json:"commit,omitempty"`
	// Root is the plugin's own folder inside the clone, as a slash path; empty when the plugin is the whole clone.
	Root string `json:"root,omitempty"`
	// Offered are every skill folder the plugin offered at Commit, as slash paths inside the clone, so a skill the
	// repository adds later can be told apart from one the developer did not choose.
	Offered []string `json:"offered,omitempty"`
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

// JournalRecord is a change in progress: each step is written down before it starts, so a change that was
// interrupted (the process killed, the machine powered off) can be rolled back the next time.
type JournalRecord struct {
	Steps []JournalStepRecord `json:"steps"`
}

// JournalStepRecord is one step of a change, with what it found before it began. The fields used depend on Kind:
//   - move: From, To; Existed tells whether To existed already.
//   - copy: To; Existed as for move.
//   - write: Path; Directory is the folder the step creates and Existed whether it existed already; Target is the
//     link Path was, HadPrevious and Previous the content it had.
//   - link: Path, Target; Existed tells whether Path existed already.
//   - unlink: Path, and the Target it pointed to.
//   - remove: Path, moved to the trash at To.
//   - registry: the Registry as it was.
//   - settings: Path; HadPrevious and Previous as for write, Content what the step writes, Directory the folder it
//     creates when Existed is false.
type JournalStepRecord struct {
	Kind        string          `json:"kind"`
	Path        string          `json:"path,omitempty"`
	From        string          `json:"from,omitempty"`
	To          string          `json:"to,omitempty"`
	Target      string          `json:"target,omitempty"`
	Directory   string          `json:"directory,omitempty"`
	Existed     bool            `json:"existed,omitempty"`
	HadPrevious bool            `json:"hadPrevious,omitempty"`
	Previous    []byte          `json:"previous,omitempty"`
	Content     []byte          `json:"content,omitempty"`
	Registry    *RegistryRecord `json:"registry,omitempty"`
}

// ToDomain is the step as something that can be rolled back.
func (record JournalStepRecord) ToDomain() InterruptedStepDomain {
	return InterruptedStepDomain{record: record}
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
