package hub

import (
	"path/filepath"
	"strings"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

// Kind is how a library skill holds its content.
type Kind string

// Skill kinds.
const (
	KindOwned     Kind = "owned"
	KindLinked    Kind = "linked"
	KindGenerated Kind = "generated"
)

// Placement is how a skill's content enters the library.
type Placement string

// Placements.
const (
	// PlacementMove moves the folder into the library (owned).
	PlacementMove Placement = "move"
	// PlacementCopy copies the folder into the library (owned).
	PlacementCopy Placement = "copy"
	// PlacementLink leaves the folder where it is and refers to it (linked).
	PlacementLink Placement = "link"
	// PlacementGenerate writes generated content (generated).
	PlacementGenerate Placement = "generate"
)

// OriginType is the kind of place a skill came from.
type OriginType string

// Origin types.
const (
	OriginAssistant  OriginType = "assistant"
	OriginFolder     OriginType = "folder"
	OriginRepository OriginType = "repository"
	OriginCommand    OriginType = "command"
	OriginBundle     OriginType = "bundle"
)

// OriginVo is where a skill came from, and what is needed to return or refresh it.
type OriginVo struct {
	Type      OriginType
	Assistant provider.Assistant
	// Path is the original folder, or the slash-command file for generated skills.
	Path       string
	Repository string
	Reference  string
	// Subpath is the skill folder's path inside the repository.
	Subpath string
	Commit  string
	// ContentHash fingerprints the content as the library last wrote it.
	ContentHash string
	// SourceHash fingerprints the slash command a generated skill was built from.
	SourceHash string
	Bundle     string
	// Marketplace and MarketplaceReference locate the marketplace a plugin skill came through; refreshing reads
	// it first to find where the plugin lives now.
	Marketplace          string
	MarketplaceReference string
	// BundlePath is the plugin's folder inside Repository; Subpath lies within it.
	BundlePath string
}

// ToRecord turns the origin into its stored form.
func (origin OriginVo) ToRecord() OriginRecord {
	return OriginRecord{
		Type:        string(origin.Type),
		Assistant:   string(origin.Assistant),
		Path:        origin.Path,
		Repository:  origin.Repository,
		Reference:   origin.Reference,
		Subpath:     origin.Subpath,
		Commit:      origin.Commit,
		ContentHash: origin.ContentHash,
		SourceHash:  origin.SourceHash,
		Bundle:      origin.Bundle,

		Marketplace:          origin.Marketplace,
		MarketplaceReference: origin.MarketplaceReference,
		BundlePath:           origin.BundlePath,
	}
}

// AdmissionVo describes one skill to take into the library.
type AdmissionVo struct {
	// Name is the skill's own name: the name its SKILL.md states, or its folder name.
	Name string
	// As takes the skill in under a different name (owned and generated skills only).
	As string
	// Source is the folder to move, copy or link. Unused for generated skills.
	Source    string
	Placement Placement
	// Content is the SKILL.md of a generated skill.
	Content []byte
	Origin  OriginVo
	// Assistants are given the skill once it is in the library.
	Assistants []provider.Assistant
	// OriginAssistant keeps the skill: OriginPath (its old place) becomes a connection to the library.
	OriginAssistant provider.Assistant
	OriginPath      string
	// Plugin, for a copied skill, keeps it inside its plugin folder with the plugin's shared files.
	Plugin *PluginPlacementVo
}

// PluginPlacementVo is what a caller knows about the plugin a skill comes from.
type PluginPlacementVo struct {
	// Folder is the plugin folder's name in the library.
	Folder string
	// Source identifies where the plugin came from: the same Source may share a folder, another may not.
	Source string
	// Root is what the plugin folder is made from: the plugin's folder in an installation, or a whole clone.
	Root string
	// Place is the skill's folder relative to Root, as a slash path.
	Place string
	// SkillFolders are every skill folder of the plugin relative to Root, chosen or not; they are never shared files.
	// A clone keeps them all, so it has none.
	SkillFolders []string
	// DisplayRoot is the top of the download, from which missing files are named.
	DisplayRoot string
	// Clone marks Root as a clone of the plugin's repository: the plugin folder is the clone, kept whole with its
	// history, at Commit. PluginRoot is where the plugin itself sits in it, and Offered every skill folder the
	// plugin offers there (slash paths relative to Root).
	Clone      bool
	Commit     string
	PluginRoot string
	Offered    []string
}

// PluginFolderSkillVo is one skill of a plugin folder whose clone is being replaced: where it sits in the new clone,
// where it now comes from, and whether the library keeps its own version of it.
type PluginFolderSkillVo struct {
	Name   string
	Place  string
	Origin OriginVo
	Keep   bool
}

// StaysInLibrary tells whether the plugin folder and the skill's place in it are plain names inside the library: a
// folder is one name that is not hidden, and a place never climbs out of the folder. Both come from repositories and
// installed plugins, so a name such as "../.config" must never become a path.
func (placement PluginPlacementVo) StaysInLibrary() bool {
	folder := placement.Folder
	if folder == "" || folder != filepath.Base(folder) || strings.HasPrefix(folder, ".") || !filepath.IsLocal(folder) {
		return false
	}
	return placement.KeepsAlone() || filepath.IsLocal(filepath.FromSlash(placement.Place))
}

// KeepsAlone tells whether the plugin is nothing but the skill itself, which then has nothing to share and is held
// alone; a clone that is nothing but the skill is then the skill's own folder.
func (placement PluginPlacementVo) KeepsAlone() bool {
	return placement.Place == "" || placement.Place == "."
}

// TargetName is the name the skill has in the library.
func (admission AdmissionVo) TargetName() string {
	if admission.As != "" {
		return admission.As
	}
	return admission.Name
}

// PluginSkillsVo is a plugin of the library and the skills it holds there.
type PluginSkillsVo struct {
	Name   string
	Skills []string
}
