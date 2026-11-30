package plugins

import (
	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

// PluginDto is one plugin the library holds skills from.
type PluginDto struct {
	// Key identifies the plugin by where it came from; Name is what people call it.
	Key  string
	Name string
	From string
	// Repository is "owner/repo" for a plugin that is a plain repository, another name people may use for it.
	Repository string
	// Folder is the plugin folder its skills are kept in; empty when every skill is held alone.
	Folder string
	Skills []string
	// HeldAlone lists the skills held on their own instead of in the plugin folder.
	HeldAlone []string
	// Given counts, per assistant, how many of the plugin's skills it has from the library.
	Given map[provider.Assistant]int
	// AutomaticActions tells how the plugin's automatic actions stand in each assistant it is given to.
	AutomaticActions []hub.AutomaticActionStatusDto
	// UpdateSource is the update source that updates the plugin; empty when it cannot be updated from a
	// repository, and NotUpdatableReason then says why.
	UpdateSource       string
	NotUpdatableReason string
}

// PluginRequest acts on a whole plugin, named by its name or its key.
type PluginRequest struct {
	Plugin string
	// Confirmed allows deleting the plugin's owned skills.
	Confirmed bool
	DryRun    bool
}

// PluginAssistantsRequest gives a whole plugin to assistants or takes it away from them.
type PluginAssistantsRequest struct {
	Plugin     string
	Assistants []provider.Assistant
	DryRun     bool
}
