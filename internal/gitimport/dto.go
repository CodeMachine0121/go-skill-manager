package gitimport

import (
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
	// Root is the downloaded folder the preview describes.
	Root string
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
	DryRun     bool
}

// RefreshRequest refreshes skills imported from repositories.
type RefreshRequest struct {
	// Skill limits the refresh to one skill; empty refreshes every imported skill.
	Skill  string
	Policy EditPolicy
	DryRun bool
}

// RefreshItemDto is the outcome for one skill.
type RefreshItemDto struct {
	Skill        string
	Status       RefreshStatus
	Message      string
	ChangedFiles []string
}

// RefreshReportDto is the outcome of a refresh.
type RefreshReportDto struct {
	Items []RefreshItemDto
	// Notices tell how marketplaces changed their plugins: moved to another place, or fixed to another version.
	Notices []string
}
