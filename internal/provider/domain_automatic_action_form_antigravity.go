package provider

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// AntigravityHookKeyPrefix starts the name of every hook the library writes in Antigravity's hooks file.
const AntigravityHookKeyPrefix = "skillmgr:"

// Antigravity's names for the author's moments and tools.
var (
	antigravityMoments = map[string]string{
		MomentPreToolUse: "PreToolUse", MomentPostToolUse: "PostToolUse", MomentSessionStart: "SessionStart",
		MomentUserPromptSubmit: "PreInvocation", MomentStop: "Stop",
	}
	antigravityToolNames = map[string]string{
		"Write": "write_to_file", "Edit": "edit_file", "MultiEdit": "edit_file", "Bash": "run_command", "Read": "view_file",
	}
)

// AntigravityAuthorToolNames maps Antigravity's tool names back to the names authors use.
func AntigravityAuthorToolNames() map[string]string {
	return map[string]string{"write_to_file": "Write", "edit_file": "Edit", "run_command": "Bash", "view_file": "Read"}
}

// AntigravityAutomaticActionForm sets plugins' automatic actions up in Antigravity's developer-wide hooks file, one
// named hook per plugin. Every handler runs through `skillmgr relay antigravity`, which translates Antigravity's
// calls and answers, and delivers a problem an action reports after a tool before the assistant's next reply.
type AntigravityAutomaticActionForm struct {
	home       string
	executable string
}

// NewAntigravityAutomaticActionForm builds the form; executable is the skillmgr program the relay runs as.
func NewAntigravityAutomaticActionForm(home, executable string) AntigravityAutomaticActionForm {
	return AntigravityAutomaticActionForm{home: home, executable: executable}
}

// Assistant is Antigravity.
func (form AntigravityAutomaticActionForm) Assistant() Assistant {
	return Antigravity
}

// Settings is Antigravity's developer-wide hooks file.
func (form AntigravityAutomaticActionForm) Settings() string {
	return filepath.Join(form.home, ".gemini", "config", "hooks.json")
}

// RunsPlugin reports whether Antigravity has a plugin of that name of its own.
func (form AntigravityAutomaticActionForm) RunsPlugin(name string) bool {
	info, err := os.Stat(filepath.Join(form.home, ".gemini", "config", "plugins", name))
	return err == nil && info.IsDir()
}

type antigravityHandlerVo struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout,omitempty"`
}

type antigravityGroupVo struct {
	Matcher string                 `json:"matcher"`
	Hooks   []antigravityHandlerVo `json:"hooks"`
}

// Apply replaces the plugin's named hook by actions; no actions removes it.
func (form AntigravityAutomaticActionForm) Apply(settings []byte, plugin PluginLocationVo, actions []AutomaticActionVo) (AppliedActionsVo, error) {
	file, err := form.read(settings)
	if err != nil {
		return AppliedActionsVo{}, err
	}
	key := AntigravityHookKeyPrefix + filepath.Base(plugin.Path)
	currentFingerprint := ""
	if raw, found := file[key]; found {
		currentFingerprint = canonicalFingerprint(raw)
		delete(file, key)
	}
	spec := map[string]json.RawMessage{}
	grouped := map[string][]antigravityGroupVo{}
	flat := map[string][]antigravityHandlerVo{}
	notRunnable := []NotRunnableVo{}
	delivers := false
	for _, action := range actions {
		moment, found := antigravityMoments[action.Moment]
		if !found {
			notRunnable = append(notRunnable, NotRunnableVo{Action: action, Reason: "no such moment"})
			continue
		}
		handler := antigravityHandlerVo{Type: "command", Timeout: action.Timeout,
			Command: action.RelayedCommand(form.executable, Antigravity, plugin.PluginRoot())}
		if moment != "PreToolUse" && moment != "PostToolUse" {
			flat[moment] = append(flat[moment], handler)
			continue
		}
		matcher, unknown := action.TranslatedTools(antigravityToolNames)
		if len(unknown) > 0 {
			notRunnable = append(notRunnable, NotRunnableVo{Action: action, Reason: "no such tool: " + strings.Join(unknown, ", ")})
			continue
		}
		if matcher == "" {
			matcher = "*"
		}
		grouped[moment] = append(grouped[moment], antigravityGroupVo{Matcher: matcher, Hooks: []antigravityHandlerVo{handler}})
		delivers = delivers || moment == "PostToolUse"
	}
	if delivers {
		flat["PreInvocation"] = append(flat["PreInvocation"], antigravityHandlerVo{Type: "command",
			Command: shellQuoted(form.executable) + " relay antigravity --deliver"})
	}
	for moment, groups := range grouped {
		spec[moment] = mustMarshal(groups)
	}
	for moment, handlers := range flat {
		spec[moment] = mustMarshal(handlers)
	}
	desiredFingerprint := ""
	var raw json.RawMessage
	if len(spec) > 0 {
		raw = mustMarshal(spec)
		desiredFingerprint = canonicalFingerprint(raw)
	}
	content, err := settingsFileVo{content: settings}.With(key, raw)
	if err != nil {
		return AppliedActionsVo{}, err
	}
	return AppliedActionsVo{Settings: content, CurrentFingerprint: currentFingerprint,
		DesiredFingerprint: desiredFingerprint, NotRunnable: notRunnable}, nil
}

// Plugins lists the library plugin folders that have a named hook in the file.
func (form AntigravityAutomaticActionForm) Plugins(settings []byte) ([]string, error) {
	file, err := form.read(settings)
	if err != nil {
		return nil, err
	}
	folders := []string{}
	for key := range file {
		if folder, found := strings.CutPrefix(key, AntigravityHookKeyPrefix); found && folder != "" {
			folders = append(folders, folder)
		}
	}
	sort.Strings(folders)
	return folders, nil
}

func (form AntigravityAutomaticActionForm) read(settings []byte) (map[string]json.RawMessage, error) {
	file := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(settings)) == 0 {
		return file, nil
	}
	if err := json.Unmarshal(settings, &file); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSettingsUnreadable, err)
	}
	return file, nil
}

// canonicalFingerprint identifies a JSON value, read from a valid file, regardless of key order and spacing.
func canonicalFingerprint(raw json.RawMessage) string {
	var decoded any
	_ = json.Unmarshal(raw, &decoded)
	return writtenEntriesVo{{Command: string(mustMarshal(decoded))}}.Fingerprint()
}
