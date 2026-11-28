package inventory

import "github.com/CodeMachine0121/skill-manager/internal/provider"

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
}

// OverviewDto is the whole overview.
type OverviewDto struct {
	Assistants []AssistantDto `json:"columns"`
	Library    []RowDto       `json:"skills"`
	Unmanaged  []RowDto       `json:"notInLibrary"`
}
