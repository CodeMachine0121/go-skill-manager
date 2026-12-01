package provider

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// hookTableDomain is a settings file holding hooks the way Claude Code and Codex keep them:
// {"hooks": {"<Moment>": [{"matcher": "...", "hooks": [{"type": "command", "command": "...", "timeout": 1}]}]}}.
// Every other key, and every entry the library did not write, is kept as it is.
type hookTableDomain struct {
	content []byte
	top     map[string]json.RawMessage
	hooks   map[string][]map[string]json.RawMessage
}

// newHookTableDomain reads settings content; empty content is an empty file.
func newHookTableDomain(content []byte) (*hookTableDomain, error) {
	table := &hookTableDomain{content: content, top: map[string]json.RawMessage{}, hooks: map[string][]map[string]json.RawMessage{}}
	if len(bytes.TrimSpace(content)) == 0 {
		return table, nil
	}
	if err := json.Unmarshal(content, &table.top); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSettingsUnreadable, err)
	}
	if raw, found := table.top["hooks"]; found {
		if err := json.Unmarshal(raw, &table.hooks); err != nil {
			return nil, fmt.Errorf("%w: hooks: %w", ErrSettingsUnreadable, err)
		}
	}
	return table, nil
}

type tableHandlerVo struct {
	Type    string `json:"type,omitempty"`
	Command string `json:"command"`
	Timeout int    `json:"timeout,omitempty"`
}

// handlersOf decodes a group's handlers; a group whose handlers are not a list counts as having none.
func (table *hookTableDomain) handlersOf(group map[string]json.RawMessage) []map[string]json.RawMessage {
	handlers := []map[string]json.RawMessage{}
	if raw, found := group["hooks"]; found {
		_ = json.Unmarshal(raw, &handlers)
	}
	return handlers
}

// Take removes every handler whose command starts with mark and returns them as written entries.
func (table *hookTableDomain) Take(marks ...string) writtenEntriesVo {
	taken := writtenEntriesVo{}
	for moment, groups := range table.hooks {
		keptGroups := []map[string]json.RawMessage{}
		for _, group := range groups {
			matcher := ""
			if raw, found := group["matcher"]; found {
				_ = json.Unmarshal(raw, &matcher)
			}
			handlers := table.handlersOf(group)
			keptHandlers := []map[string]json.RawMessage{}
			for _, handler := range handlers {
				var decoded tableHandlerVo
				_ = json.Unmarshal(mustMarshal(handler), &decoded)
				if slices.ContainsFunc(marks, func(mark string) bool { return strings.HasPrefix(decoded.Command, mark) }) {
					taken = append(taken, writtenEntryVo{Moment: moment, Matcher: matcher, Command: decoded.Command, Timeout: decoded.Timeout})
					continue
				}
				keptHandlers = append(keptHandlers, handler)
			}
			if len(keptHandlers) == len(handlers) {
				keptGroups = append(keptGroups, group)
				continue
			}
			if len(keptHandlers) > 0 {
				group["hooks"] = mustMarshal(keptHandlers)
				keptGroups = append(keptGroups, group)
			}
		}
		if len(keptGroups) == 0 {
			delete(table.hooks, moment)
			continue
		}
		table.hooks[moment] = keptGroups
	}
	return taken
}

// Marked lists, for every handler whose command starts with prefix, the first folder between prefix and the next
// quote.
func (table *hookTableDomain) Marked(prefix string) []string {
	seen := map[string]bool{}
	for _, groups := range table.hooks {
		for _, group := range groups {
			for _, handler := range table.handlersOf(group) {
				var decoded tableHandlerVo
				_ = json.Unmarshal(mustMarshal(handler), &decoded)
				if rest, found := strings.CutPrefix(decoded.Command, prefix); found {
					// A plugin inside a clone is marked by its own folder there; the entry still belongs to the clone's.
					if marked, _, found := strings.Cut(rest, "'"); found {
						if name, _, _ := strings.Cut(marked, "/"); name != "" {
							seen[name] = true
						}
					}
				}
			}
		}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Put adds entries, each in a group of its own after the developer's groups.
func (table *hookTableDomain) Put(entries writtenEntriesVo) {
	for _, entry := range entries {
		group := map[string]json.RawMessage{
			"hooks": mustMarshal([]tableHandlerVo{{Type: "command", Command: entry.Command, Timeout: entry.Timeout}}),
		}
		if entry.Matcher != "" {
			group["matcher"] = mustMarshal(entry.Matcher)
		}
		table.hooks[entry.Moment] = append(table.hooks[entry.Moment], group)
	}
}

// Replace swaps the entries of the plugin folder at pluginPath for desired, and reports the settings as they become.
// Entries marked with a folder inside it belong to it too: those of a plugin that sits inside the folder's clone.
func (table *hookTableDomain) Replace(pluginPath string, desired writtenEntriesVo) AppliedActionsVo {
	current := table.Take(pluginRootMark(pluginPath), PluginRootVariable+"='"+pluginPath+string(filepath.Separator))
	table.Put(desired)
	return AppliedActionsVo{Settings: table.Bytes(), CurrentFingerprint: current.Fingerprint(), DesiredFingerprint: desired.Fingerprint()}
}

// PluginsUnder lists the plugin folders under libraryRoot that have entries.
func (table *hookTableDomain) PluginsUnder(libraryRoot string) []string {
	return table.Marked(PluginRootVariable + "='" + libraryRoot + string(filepath.Separator))
}

// Bytes writes the settings back: only the hooks member changes, every other byte stays as the developer wrote it.
func (table *hookTableDomain) Bytes() []byte {
	var hooks json.RawMessage
	if len(table.hooks) > 0 {
		hooks = mustMarshal(table.hooks)
	}
	content, err := settingsFileVo{content: table.content}.With("hooks", hooks)
	if err != nil {
		// The content was read as a JSON object already, so it can always be edited; write it whole if not.
		if len(hooks) > 0 {
			table.top["hooks"] = hooks
		} else {
			delete(table.top, "hooks")
		}
		content, _ = json.MarshalIndent(table.top, "", "  ")
		return append(content, '\n')
	}
	return content
}

// mustMarshal encodes values that are always encodable: strings, numbers, typed handlers and decoded JSON.
func mustMarshal(value any) json.RawMessage {
	content, _ := json.Marshal(value)
	return content
}
