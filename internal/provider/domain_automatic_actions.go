package provider

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// AutomaticActionsFile is where a plugin describes its automatic actions, relative to the plugin's folder.
const AutomaticActionsFile = "hooks/hooks.json"

// AutomaticActionsDomain is a plugin's automatic actions, read from its Claude Code-form hooks file.
type AutomaticActionsDomain struct {
	actions []AutomaticActionVo
}

type authorHandlerVo struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout,omitempty"`
}

type authorGroupVo struct {
	Matcher string            `json:"matcher,omitempty"`
	Hooks   []authorHandlerVo `json:"hooks"`
}

// NewAutomaticActionsDomain reads a hooks file; empty content means no automatic actions. Handlers that are not
// commands are left out.
func NewAutomaticActionsDomain(content []byte) (AutomaticActionsDomain, error) {
	if len(strings.TrimSpace(string(content))) == 0 {
		return AutomaticActionsDomain{}, nil
	}
	var file struct {
		Hooks map[string][]authorGroupVo `json:"hooks"`
	}
	if err := json.Unmarshal(content, &file); err != nil {
		return AutomaticActionsDomain{}, fmt.Errorf("%s: %w: %w", AutomaticActionsFile, ErrAutomaticActionsUnreadable, err)
	}
	moments := make([]string, 0, len(file.Hooks))
	for moment := range file.Hooks {
		moments = append(moments, moment)
	}
	sort.Strings(moments)
	actions := []AutomaticActionVo{}
	for _, moment := range moments {
		for _, group := range file.Hooks[moment] {
			for _, handler := range group.Hooks {
				if handler.Type != "" && handler.Type != "command" || strings.TrimSpace(handler.Command) == "" {
					continue
				}
				actions = append(actions, AutomaticActionVo{Moment: moment, Tools: group.Matcher, Command: handler.Command, Timeout: handler.Timeout})
			}
		}
	}
	return AutomaticActionsDomain{actions: actions}, nil
}

// Actions lists the automatic actions in a stable order.
func (domain AutomaticActionsDomain) Actions() []AutomaticActionVo {
	return append([]AutomaticActionVo{}, domain.actions...)
}

// writtenEntryVo is one handler as written into an assistant's settings; its fingerprint tells changes apart.
type writtenEntryVo struct {
	Moment  string `json:"moment"`
	Matcher string `json:"matcher"`
	Command string `json:"command"`
	Timeout int    `json:"timeout"`
}

type writtenEntriesVo []writtenEntryVo

// Fingerprint identifies the entries regardless of order; empty when there are none.
func (entries writtenEntriesVo) Fingerprint() string {
	if len(entries) == 0 {
		return ""
	}
	lines := make([]string, 0, len(entries))
	for _, entry := range entries {
		line, _ := json.Marshal(entry)
		lines = append(lines, string(line))
	}
	sort.Strings(lines)
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// shellQuoted quotes a value for a POSIX shell.
func shellQuoted(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// pluginRootMark starts every command the library writes for a plugin: it sets the plugin's folder for the command
// and lets the library recognise the entry as its own.
func pluginRootMark(path string) string {
	return PluginRootVariable + "=" + shellQuoted(path) + " "
}

// expandedCommand replaces the author's plugin-root reference by the plugin's folder in the library.
func expandedCommand(command, pluginPath string) string {
	return strings.ReplaceAll(strings.ReplaceAll(command, "${"+PluginRootVariable+"}", pluginPath), "$"+PluginRootVariable, pluginPath)
}
