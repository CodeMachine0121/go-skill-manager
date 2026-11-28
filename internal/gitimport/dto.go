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
}
