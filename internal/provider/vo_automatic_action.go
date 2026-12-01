package provider

import (
	"fmt"
	"strings"
)

// Moments an author can name, in Claude Code's words.
const (
	MomentPreToolUse       = "PreToolUse"
	MomentPostToolUse      = "PostToolUse"
	MomentUserPromptSubmit = "UserPromptSubmit"
	MomentSessionStart     = "SessionStart"
	MomentSessionEnd       = "SessionEnd"
	MomentStop             = "Stop"
	MomentSubagentStop     = "SubagentStop"
	MomentPreCompact       = "PreCompact"
	MomentNotification     = "Notification"
)

// PluginRootVariable is the variable plugin authors use for their plugin's folder.
const PluginRootVariable = "CLAUDE_PLUGIN_ROOT"

// AutomaticActionVo is one automatic action as a plugin author describes it, in Claude Code's form.
type AutomaticActionVo struct {
	// Moment is when it runs, a Claude Code event name such as "PostToolUse".
	Moment string
	// Tools limits a tool moment to the tools it names ("Write|Edit"); empty means every tool.
	Tools string
	// Command is the shell command, which may refer to ${CLAUDE_PLUGIN_ROOT}.
	Command string
	// Timeout is in seconds; zero leaves the assistant's default.
	Timeout int
}

// Describe says in plain words when the action runs and what it runs.
func (action AutomaticActionVo) Describe() string {
	moment := map[string]string{
		MomentPreToolUse:       "before a tool runs",
		MomentPostToolUse:      "after a tool runs",
		MomentUserPromptSubmit: "when a prompt is sent",
		MomentSessionStart:     "when a session starts",
		MomentSessionEnd:       "when a session ends",
		MomentStop:             "when the assistant stops",
		MomentSubagentStop:     "when a helper agent stops",
		MomentPreCompact:       "before the conversation is compacted",
		MomentNotification:     "on a notification",
	}[action.Moment]
	if moment == "" {
		moment = "at " + action.Moment
	}
	if action.Tools != "" && action.Tools != "*" {
		moment += " (" + action.Tools + ")"
	}
	return fmt.Sprintf("%s, run %s", moment, action.Command)
}

// ToolNames splits Tools into tool names; empty or "*" yields none, meaning every tool.
func (action AutomaticActionVo) ToolNames() []string {
	if action.Tools == "" || action.Tools == "*" {
		return nil
	}
	names := []string{}
	for _, name := range strings.Split(action.Tools, "|") {
		if trimmed := strings.TrimSpace(name); trimmed != "" {
			names = append(names, trimmed)
		}
	}
	return names
}

// PluginLocationVo is a plugin folder of the library: the plugin's name and the folder's absolute path, which
// identifies what skillmgr wrote for it. Root is where the plugin itself sits when the folder is a clone of a
// repository that holds the plugin in a folder of its own; empty means the folder is the plugin.
type PluginLocationVo struct {
	Name string
	Path string
	Root string
}

// PluginRoot is the plugin's own folder: what CLAUDE_PLUGIN_ROOT stands for in its automatic actions.
func (plugin PluginLocationVo) PluginRoot() string {
	if plugin.Root != "" {
		return plugin.Root
	}
	return plugin.Path
}

// NotRunnableVo is an automatic action an assistant cannot run, and why.
type NotRunnableVo struct {
	Action AutomaticActionVo
	Reason string
}

// AppliedActionsVo is the result of setting one plugin's automatic actions in one assistant's settings.
type AppliedActionsVo struct {
	// Settings is the settings file content after the change.
	Settings []byte
	// CurrentFingerprint identifies the plugin's entries found in the settings before the change; empty when none.
	CurrentFingerprint string
	// DesiredFingerprint identifies the entries written; empty when none.
	DesiredFingerprint string
	// NotRunnable lists the actions this assistant cannot run.
	NotRunnable []NotRunnableVo
	// TrustReminder means the assistant waits for the developer to trust new or changed actions.
	TrustReminder bool
}

// Changed reports whether the settings must be rewritten.
func (applied AppliedActionsVo) Changed() bool {
	return applied.CurrentFingerprint != applied.DesiredFingerprint
}
