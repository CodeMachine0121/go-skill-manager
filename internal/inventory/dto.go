package inventory

import "github.com/CodeMachine0121/go-skill-manager/internal/provider"

// OverviewRequest narrows the overview.
type OverviewRequest struct {
	// Missing keeps only skills this assistant cannot use.
	Missing provider.Assistant
	// Assistant keeps only skills this assistant can use.
	Assistant provider.Assistant
	// UnmanagedOnly keeps only skills not in the library.
	UnmanagedOnly bool
}

// AssistantDto is one overview column.
type AssistantDto struct {
	Key         provider.Assistant `json:"key"`
	DisplayName string             `json:"name"`
}

// RowDto is one skill in the overview.
type RowDto struct {
	Name   string                       `json:"name"`
	Kind   string                       `json:"kind,omitempty"`
	States map[provider.Assistant]State `json:"assistants"`
	Notes  []string                     `json:"notes,omitempty"`
	// Path is where the skill's content lives: its library folder, the folder a linked skill points at, or the
	// assistant folder of a skill not in the library.
	Path string `json:"path,omitempty"`
	// Storage says whether that content is in the library, in an assistant's folder, or somewhere else; StoredBy
	// names the assistants whose folders hold it.
	Storage  Storage              `json:"storage"`
	StoredBy []provider.Assistant `json:"storedBy,omitempty"`
	// Description is the description its SKILL.md states.
	Description string `json:"description,omitempty"`
	// Repository is the address of the repository an imported skill came from.
	Repository string `json:"repository,omitempty"`
	// MissingFiles are files the skill's scripts reach for outside its folder that are not there.
	MissingFiles []string `json:"missingFiles,omitempty"`
}

// Storage is where a skill's content lives.
type Storage string

// Where a skill's content lives.
const (
	// StorageLibrary is the library itself: assistants see the skill through links into it.
	StorageLibrary Storage = "library"
	// StorageAssistant is an assistant's own skill folder: the skill was not taken in, or was linked where it is
	// because that folder is under version control.
	StorageAssistant Storage = "assistant"
	// StorageOutside is a folder of its own, such as a project or a plugin being developed.
	StorageOutside Storage = "outside"
)

// AutomaticActionLineDto tells how one plugin's automatic actions stand in one assistant.
type AutomaticActionLineDto struct {
	Plugin    string             `json:"plugin"`
	Assistant provider.Assistant `json:"assistant"`
	// State is on, not set up yet, will not run, or runs the plugin itself.
	State  string `json:"state"`
	Action string `json:"action,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// OverviewDto is the whole overview.
type OverviewDto struct {
	Assistants []AssistantDto `json:"columns"`
	Library    []RowDto       `json:"skills"`
	Unmanaged  []RowDto       `json:"notInLibrary"`
	// AutomaticActions tells how every plugin's automatic actions stand in the assistants it is given to.
	AutomaticActions []AutomaticActionLineDto `json:"automaticActions,omitempty"`
}
