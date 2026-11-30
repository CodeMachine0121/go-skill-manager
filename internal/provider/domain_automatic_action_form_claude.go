package provider

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// ClaudeAutomaticActionForm sets plugins' automatic actions up in Claude Code's developer-wide settings, where they
// run exactly as the author wrote them.
type ClaudeAutomaticActionForm struct {
	home        string
	libraryRoot string
}

// NewClaudeAutomaticActionForm builds the form for home, recognising entries written for plugins under libraryRoot.
func NewClaudeAutomaticActionForm(home, libraryRoot string) ClaudeAutomaticActionForm {
	return ClaudeAutomaticActionForm{home: home, libraryRoot: libraryRoot}
}

// Assistant is Claude Code.
func (form ClaudeAutomaticActionForm) Assistant() Assistant {
	return Claude
}

// Settings is Claude Code's developer-wide settings file.
func (form ClaudeAutomaticActionForm) Settings() string {
	return filepath.Join(form.home, ".claude", "settings.json")
}

// RunsPlugin reports whether Claude Code has installed a plugin of that name through its own plugins.
func (form ClaudeAutomaticActionForm) RunsPlugin(name string) bool {
	content, err := os.ReadFile(filepath.Join(form.home, ".claude", "plugins", "installed_plugins.json"))
	if err != nil {
		return false
	}
	var installed struct {
		Plugins map[string][]struct {
			Scope string `json:"scope"`
		} `json:"plugins"`
	}
	if json.Unmarshal(content, &installed) != nil {
		return false
	}
	for key, installs := range installed.Plugins {
		pluginName, _, _ := strings.Cut(key, "@")
		if pluginName != name {
			continue
		}
		for _, install := range installs {
			if install.Scope == "" || install.Scope == "user" {
				return true
			}
		}
	}
	return false
}

// Apply replaces the plugin's entries in settings by actions; no actions removes them.
func (form ClaudeAutomaticActionForm) Apply(settings []byte, plugin PluginLocationVo, actions []AutomaticActionVo) (AppliedActionsVo, error) {
	table, err := newHookTableDomain(settings)
	if err != nil {
		return AppliedActionsVo{}, err
	}
	mark := pluginRootMark(plugin.Path)
	current := table.Take(mark)
	desired := writtenEntriesVo{}
	for _, action := range actions {
		desired = append(desired, writtenEntryVo{Moment: action.Moment, Matcher: action.Tools,
			Command: mark + expandedCommand(action.Command, plugin.Path), Timeout: action.Timeout})
	}
	table.Put(desired)
	return AppliedActionsVo{Settings: table.Bytes(), CurrentFingerprint: current.Fingerprint(), DesiredFingerprint: desired.Fingerprint()}, nil
}

// Plugins lists the library plugin folders that have entries in settings.
func (form ClaudeAutomaticActionForm) Plugins(settings []byte) ([]string, error) {
	table, err := newHookTableDomain(settings)
	if err != nil {
		return nil, err
	}
	return table.Marked(PluginRootVariable + "='" + form.libraryRoot + string(filepath.Separator)), nil
}
