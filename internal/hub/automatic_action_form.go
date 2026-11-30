package hub

import "github.com/CodeMachine0121/go-skill-manager/internal/provider"

// iAutomaticActionForm is how one assistant keeps plugins' automatic actions in its developer-wide settings.
type iAutomaticActionForm interface {
	Assistant() provider.Assistant
	// Settings is the developer-wide settings file the assistant reads automatic actions from.
	Settings() string
	// RunsPlugin reports whether the assistant runs a plugin of that name through its own plugin installation.
	RunsPlugin(name string) bool
	// Apply replaces the plugin's entries in settings by actions; no actions removes them.
	Apply(settings []byte, plugin provider.PluginLocationVo, actions []provider.AutomaticActionVo) (provider.AppliedActionsVo, error)
	// Plugins lists the library plugin folders that have entries in settings.
	Plugins(settings []byte) ([]string, error)
}
