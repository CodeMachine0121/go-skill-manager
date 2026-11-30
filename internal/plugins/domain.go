package plugins

import (
	"fmt"
	"sort"
	"strings"

	"github.com/CodeMachine0121/go-skill-manager/internal/gitimport"
	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

// PluginsDomain is the library's skills grouped by the plugin they came from.
type PluginsDomain struct {
	plugins []PluginDto
}

// NewPluginsDomain groups the library's skills into plugins; skills from no plugin are left out. Each plugin counts
// how many of its skills every one of assistants has.
func NewPluginsDomain(snapshot hub.LibrarySnapshotDto, assistants []provider.Assistant) PluginsDomain {
	positions := map[string]int{}
	plugins := []PluginDto{}
	for _, librarySkill := range snapshot.Skills {
		identity, found := gitimport.NewPluginIdentityVo(librarySkill)
		if !found {
			continue
		}
		position, known := positions[identity.Key]
		if !known {
			position = len(plugins)
			positions[identity.Key] = position
			given := map[provider.Assistant]int{}
			for _, assistant := range assistants {
				given[assistant] = 0
			}
			plugins = append(plugins, PluginDto{Key: identity.Key, Name: identity.Name, From: identity.From, Repository: identity.Repository, Given: given,
				UpdateSource: identity.UpdateSource, NotUpdatableReason: identity.NotUpdatableReason})
		}
		plugin := &plugins[position]
		plugin.Skills = append(plugin.Skills, librarySkill.Name)
		if librarySkill.Plugin == "" {
			plugin.HeldAlone = append(plugin.HeldAlone, librarySkill.Name)
		} else {
			plugin.Folder, plugin.Name = librarySkill.Plugin, librarySkill.Plugin
		}
		for _, connection := range librarySkill.Connections {
			if _, counted := plugin.Given[connection.Assistant]; counted {
				plugin.Given[connection.Assistant]++
			}
		}
	}
	for index, plugin := range plugins {
		for _, folder := range snapshot.Plugins {
			if folder.Name == plugin.Folder {
				plugins[index].AutomaticActions = folder.AutomaticActions
			}
		}
	}
	sort.SliceStable(plugins, func(left, right int) bool { return plugins[left].Name < plugins[right].Name })
	return PluginsDomain{plugins: plugins}
}

// ToDtos lists the plugins by name.
func (domain PluginsDomain) ToDtos() []PluginDto {
	return domain.plugins
}

// Named finds the plugin called name — by its name, or for a plain repository by "owner/repo" — or whose key is name. A name no plugin has, or several have, is refused.
func (domain PluginsDomain) Named(name string) (PluginDto, error) {
	found := []PluginDto{}
	for _, plugin := range domain.plugins {
		if plugin.Key == name {
			return plugin, nil
		}
		if plugin.Name == name || (plugin.Repository != "" && plugin.Repository == name) {
			found = append(found, plugin)
		}
	}
	switch len(found) {
	case 0:
		return PluginDto{}, fmt.Errorf("%s %w", name, hub.ErrUnknownPlugin)
	case 1:
		return found[0], nil
	}
	candidates := []string{}
	for _, plugin := range found {
		candidates = append(candidates, fmt.Sprintf("%q (from %s)", plugin.Key, plugin.From))
	}
	return PluginDto{}, fmt.Errorf("%s: %w: %s", name, hub.ErrAmbiguousPlugin, strings.Join(candidates, ", "))
}
