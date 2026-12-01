package gitimport

import (
	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

// FetchRequest downloads a repository and looks for skills in it.
type FetchRequest struct {
	Reference string
	// Ref overrides the branch or tag named in the reference.
	Ref string
}

// ImportableDto is one skill or slash command a repository offers.
type ImportableDto struct {
	Name string
	Path string
	// RelativePath is the folder's path inside the repository.
	RelativePath string
	// Bundle is set for slash commands.
	Bundle  string
	Command bool
	// Source is set when the item comes from a marketplace plugin: where that plugin was downloaded from.
	Source ImportableSourceVo
}

// ImportableSourceVo is the repository a marketplace plugin's item was read from. RelativePath is inside it.
type ImportableSourceVo struct {
	Bundle     string
	Repository string
	Ref        string
	Commit     string
	// BundlePath is the plugin's folder inside the repository.
	BundlePath string
}

// BundleChoiceDto is one plugin a marketplace lists.
type BundleChoiceDto struct {
	Name        string
	Description string
	// Place says where the plugin lives, for people.
	Place     string
	Supported bool
	// Reason says why an unsupported plugin cannot be chosen.
	Reason string
}

// BundleProblemDto is a chosen plugin that offers nothing, and why.
type BundleProblemDto struct {
	Bundle string
	Reason string
}

// BundleChoiceRequest downloads the chosen plugins of a fetched marketplace.
type BundleChoiceRequest struct {
	Preview ImportPreviewDto
	// Bundles names the plugins; empty takes every plugin that can be imported.
	Bundles []string
}

// ImportPreviewDto is what a downloaded repository offers.
type ImportPreviewDto struct {
	Repository string
	URL        string
	Ref        string
	Commit     string
	Kind       skill.SourceKind
	Skills     []ImportableDto
	Commands   []ImportableDto
	Excluded   []string
	// Root is the folder of the clone the preview describes.
	Root string
	// Download is the repository's clone; Downloads every clone the preview reads from, its plugins' included.
	// Import or Discard removes them.
	Download  string
	Downloads []string
	// Bundles is a marketplace's plugin list; Skills and Commands stay empty until plugins are chosen.
	Bundles []BundleChoiceDto
	// Unreachable lists chosen plugins that could not be downloaded; Notices chosen plugins that offer nothing.
	Unreachable []BundleProblemDto
	Notices     []BundleProblemDto
}

// ImportRequest imports chosen skills and slash commands from a fetched repository.
type ImportRequest struct {
	Preview ImportPreviewDto
	// Names chooses skills and slash commands by name; empty imports everything offered.
	Names      []string
	Assistants []provider.Assistant
	As         string
	// PluginAs keeps the skills in a plugin folder of this name instead of the plugin's own.
	PluginAs string
	DryRun   bool
}

// RefreshRequest refreshes skills imported from repositories.
type RefreshRequest struct {
	// Skill limits the refresh to one skill; empty refreshes every imported skill.
	Skill string
	// Sources limits the refresh to the skills of these update sources (by key); empty means every source.
	Sources []string
	Policy  EditPolicy
	// Overwrite names edited skills to replace with the repository's version whatever the policy.
	Overwrite []string
	// Skip names skills new in their plugin to leave out; they are not offered again.
	Skip   []string
	DryRun bool
}

// UpdateSourceDto is a group of imported skills the developer updates together: a marketplace plugin, or any
// other repository.
type UpdateSourceDto struct {
	Key  string
	Name string
	// From names the marketplace a plugin was listed in; empty for a repository.
	From   string
	Skills []string
}

// SourceMark is what an update check found for one update source.
type SourceMark string

// Source marks.
const (
	MarkUpdateAvailable SourceMark = "update available"
	MarkUpToDate        SourceMark = "up to date"
	MarkUnreachable     SourceMark = "unreachable"
	MarkNoLongerListed  SourceMark = "no longer listed"
)

// SourceCheckDto is the outcome of checking one update source without changing anything.
type SourceCheckDto struct {
	Mark SourceMark
	// Reason explains an unreachable source, or says where a moved plugin went.
	Reason  string
	Items   []RefreshItemDto
	Notices []string
}

// RefreshItemDto is the outcome for one skill, or for the shared files of one plugin folder.
type RefreshItemDto struct {
	// Skill names the skill, or the plugin folder when Shared.
	Skill        string
	Status       RefreshStatus
	Message      string
	ChangedFiles []string
	// Shared marks the item of a plugin folder's shared files; Source is then the update source they follow.
	Shared bool
	Source string
}

// RegroupRequest moves skills held alone into their plugin folders.
type RegroupRequest struct {
	DryRun bool
}

// RegroupReportDto is what regrouping did, or would do in a preview.
type RegroupReportDto struct {
	DryRun bool
	// Moved names the skills moved into their plugin folders.
	Moved []string
	// Skipped are skills from a plugin that stay where they are, and why.
	Skipped []hub.SkippedDto
	Changes []string
}

// RefreshReportDto is the outcome of a refresh.
type RefreshReportDto struct {
	Items []RefreshItemDto
	// Notices tell how marketplaces changed their plugins: moved to another place, or fixed to another version.
	Notices []string
}
