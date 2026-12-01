package provider

import (
	"os"
	"path/filepath"
	"strings"
)

// Codex's tool names for the author's file tools, and the moments Codex offers.
var (
	codexToolNames = map[string]string{"Write": "apply_patch", "Edit": "apply_patch", "MultiEdit": "apply_patch", "Bash": "Bash"}
	codexMoments   = map[string]bool{
		MomentPreToolUse: true, MomentPostToolUse: true, MomentUserPromptSubmit: true, MomentSessionStart: true,
		MomentSessionEnd: true, MomentStop: true, MomentSubagentStop: true, MomentPreCompact: true,
	}
)

// CodexAutomaticActionForm sets plugins' automatic actions up in Codex's developer-wide hooks file. Tool moments
// run through `skillmgr relay codex`, which hands the author one call per edited file, as Claude Code would.
type CodexAutomaticActionForm struct {
	home        string
	libraryRoot string
	executable  string
}

// NewCodexAutomaticActionForm builds the form; executable is the skillmgr program the relay runs as.
func NewCodexAutomaticActionForm(home, libraryRoot, executable string) CodexAutomaticActionForm {
	return CodexAutomaticActionForm{home: home, libraryRoot: libraryRoot, executable: executable}
}

// Assistant is Codex.
func (form CodexAutomaticActionForm) Assistant() Assistant {
	return Codex
}

// Settings is Codex's developer-wide hooks file.
func (form CodexAutomaticActionForm) Settings() string {
	return filepath.Join(form.home, ".codex", "hooks.json")
}

// RunsPlugin reports whether Codex has installed a plugin of that name through its own plugins.
func (form CodexAutomaticActionForm) RunsPlugin(name string) bool {
	matches, _ := filepath.Glob(filepath.Join(form.home, ".codex", "plugins", "cache", "*", name))
	for _, match := range matches {
		if info, err := os.Stat(match); err == nil && info.IsDir() {
			return true
		}
	}
	return false
}

// Apply replaces the plugin's entries by actions; Codex waits for the developer to trust what changed.
func (form CodexAutomaticActionForm) Apply(settings []byte, plugin PluginLocationVo, actions []AutomaticActionVo) (AppliedActionsVo, error) {
	table, err := newHookTableDomain(settings)
	if err != nil {
		return AppliedActionsVo{}, err
	}
	desired := writtenEntriesVo{}
	notRunnable := []NotRunnableVo{}
	for _, action := range actions {
		if !codexMoments[action.Moment] {
			notRunnable = append(notRunnable, NotRunnableVo{Action: action, Reason: "no such moment"})
			continue
		}
		command := action.ExpandedCommand(plugin.PluginRoot())
		matcher := action.Tools
		if action.Moment == MomentPreToolUse || action.Moment == MomentPostToolUse {
			translated, unknown := action.TranslatedTools(codexToolNames)
			if len(unknown) > 0 {
				notRunnable = append(notRunnable, NotRunnableVo{Action: action, Reason: "no such tool: " + strings.Join(unknown, ", ")})
				continue
			}
			matcher = translated
			command = action.RelayedCommand(form.executable, Codex, plugin.PluginRoot())
		}
		desired = append(desired, writtenEntryVo{Moment: action.Moment, Matcher: matcher, Command: pluginRootMark(plugin.PluginRoot()) + command,
			Timeout: action.Timeout})
	}
	applied := table.Replace(plugin.Path, desired)
	applied.NotRunnable = notRunnable
	applied.TrustReminder = applied.Changed() && len(desired) > 0
	return applied, nil
}

// Plugins lists the library plugin folders that have entries in the hooks file.
func (form CodexAutomaticActionForm) Plugins(settings []byte) ([]string, error) {
	table, err := newHookTableDomain(settings)
	if err != nil {
		return nil, err
	}
	return table.PluginsUnder(form.libraryRoot), nil
}
