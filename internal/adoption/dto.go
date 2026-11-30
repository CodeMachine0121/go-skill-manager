package adoption

import (
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

// ResolveRequest finds skills to take in: by name across assistants, every skill in a folder, or — with
// neither — every assistant skill the library does not hold yet.
type ResolveRequest struct {
	Name string
	Path string
	// From limits a name search to one assistant.
	From provider.Assistant
}

// CandidateDto is one skill that can be taken in.
type CandidateDto struct {
	Name string
	Form CandidateForm
	// Assistant is the assistant that has the skill; empty for folders and slash commands.
	Assistant provider.Assistant
	Path      string
	// Target is the resolved folder of a reference.
	Target string
	// Bundle names the bundle a slash command belongs to.
	Bundle string
}

// ResolutionDto is what a search found.
type ResolutionDto struct {
	Kind       skill.SourceKind
	Candidates []CandidateDto
	// Excluded lists bundle parts that are never taken in.
	Excluded []string
}

// AdoptionRequest takes candidates into the library.
type AdoptionRequest struct {
	Candidates []CandidateDto
	Assistants []provider.Assistant
	As         string
	// PluginAs keeps skills from an installed plugin in a plugin folder of this name instead of the plugin's own.
	PluginAs string
	DryRun   bool
}
