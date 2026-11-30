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
	mark := pluginRootMark(plugin.Path)
	current := table.Take(mark)
	desired := writtenEntriesVo{}
	notRunnable := []NotRunnableVo{}
	for _, action := range actions {
		if !codexMoments[action.Moment] {
			notRunnable = append(notRunnable, NotRunnableVo{Action: action, Reason: "no such moment"})
			continue
		}
		command := expandedCommand(action.Command, plugin.Path)
		matcher := action.Tools
		if action.Moment == MomentPreToolUse || action.Moment == MomentPostToolUse {
			translated, unknown := translatedTools(action, codexToolNames)
			if len(unknown) > 0 {
				notRunnable = append(notRunnable, NotRunnableVo{Action: action, Reason: "no such tool: " + strings.Join(unknown, ", ")})
				continue
			}
			matcher = translated
			command = relayCommand(form.executable, Codex, action, plugin.Path, command)
		}
		desired = append(desired, writtenEntryVo{Moment: action.Moment, Matcher: matcher, Command: mark + command, Timeout: action.Timeout})
	}
	table.Put(desired)
	applied := AppliedActionsVo{Settings: table.Bytes(), CurrentFingerprint: current.Fingerprint(),
		DesiredFingerprint: desired.Fingerprint(), NotRunnable: notRunnable}
	applied.TrustReminder = applied.Changed() && len(desired) > 0
	return applied, nil
}

// Plugins lists the library plugin folders that have entries in the hooks file.
func (form CodexAutomaticActionForm) Plugins(settings []byte) ([]string, error) {
	table, err := newHookTableDomain(settings)
	if err != nil {
		return nil, err
	}
	return table.Marked(PluginRootVariable + "='" + form.libraryRoot + string(filepath.Separator)), nil
}

// translatedTools maps an action's tool names to an assistant's, without repeats; names it has no equivalent for
// are returned as unknown. Every tool stays every tool.
func translatedTools(action AutomaticActionVo, names map[string]string) (string, []string) {
	authorNames := action.ToolNames()
	if len(authorNames) == 0 {
		return action.Tools, nil
	}
	translated := []string{}
	seen := map[string]bool{}
	unknown := []string{}
	for _, name := range authorNames {
		assistantName, found := names[name]
		if !found {
			unknown = append(unknown, name)
			continue
		}
		if !seen[assistantName] {
			seen[assistantName] = true
			translated = append(translated, assistantName)
		}
	}
	return strings.Join(translated, "|"), unknown
}

// relayCommand runs the author's command through `skillmgr relay`, which translates the assistant's call.
func relayCommand(executable string, assistant Assistant, action AutomaticActionVo, pluginPath, command string) string {
	tools := action.Tools
	if tools == "" {
		tools = "*"
	}
	return strings.Join([]string{shellQuoted(executable), "relay", string(assistant),
		"--moment", action.Moment, "--tools", shellQuoted(tools), "--plugin-root", shellQuoted(pluginPath),
		"--", shellQuoted(command)}, " ")
}
