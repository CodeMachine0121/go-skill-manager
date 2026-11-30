package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/go-skill-manager/internal/inventory"
	"github.com/CodeMachine0121/go-skill-manager/internal/plugins"
)

// view draws the plugin card: one entry per plugin with where it came from, its skills, and per assistant how many
// of them it has and how the plugin's automatic actions stand there.
func (card pluginsModel) view(width int, assistants []inventory.AssistantDto, status statusVo, shortPath func(string) string) string {
	lines := []string{titleStyle.Render("Plugins"), ""}
	switch {
	case !card.loaded:
		lines = append(lines, mutedStyle.Render("Loading…"))
	case len(card.plugins) == 0:
		lines = append(lines, mutedStyle.Render("No plugins in the library — press g to import one"))
	}
	for index, plugin := range card.plugins {
		pointer := "  "
		if index == card.cursor {
			pointer = titleStyle.Render("▸ ")
		}
		lines = append(lines,
			ansi.Truncate(pointer+strongStyle.Render(fit(plugin.Name, 22))+mutedStyle.Render(shortPath(plugin.From)), width, "…"),
			ansi.Truncate("    "+card.skillsLine(plugin), width, "…"),
			ansi.Truncate("    "+card.assistantsLine(plugin, assistants, index == card.cursor), width, "…"))
	}
	if status.text != "" {
		lines = append(lines, "", toneStyles[status.tone].Render(lipgloss.NewStyle().Width(width).Render(status.text)))
	}
	keys := [][2]string{{"↑↓", "plugin"}, {"←→", "assistant"}, {"space", "give or take away"}, {"d", "remove"}, {"U", "update"}, {"esc", "close"}}
	hint := []string{}
	for _, key := range keys {
		hint = append(hint, keyStyle.Render(key[0])+" "+mutedStyle.Render(key[1]))
	}
	return strings.Join(append(lines, "", strings.Join(hint, "  ")), "\n")
}

// skillsLine lists a plugin's skills, marking those held alone.
func (card pluginsModel) skillsLine(plugin plugins.PluginDto) string {
	held := map[string]bool{}
	for _, name := range plugin.HeldAlone {
		held[name] = true
	}
	names := []string{}
	for _, name := range plugin.Skills {
		if held[name] {
			name += " (held alone)"
		}
		names = append(names, name)
	}
	return strings.Join(names, ", ")
}

// assistantsLine counts, per assistant, how many of the plugin's skills it has, with the automatic actions' state;
// the chosen assistant of the chosen plugin is highlighted.
func (card pluginsModel) assistantsLine(plugin plugins.PluginDto, assistants []inventory.AssistantDto, chosen bool) string {
	cells := []string{}
	for column, assistant := range assistants {
		cell := fmt.Sprintf("%s %d/%d", assistant.DisplayName, plugin.Given[assistant.Key], len(plugin.Skills))
		for _, status := range plugin.AutomaticActions {
			if status.Assistant == assistant.Key {
				cell += " · actions " + status.State
			}
		}
		if chosen && column == card.column {
			cells = append(cells, keyStyle.Render("["+cell+"]"))
			continue
		}
		cells = append(cells, mutedStyle.Render(cell))
	}
	return strings.Join(cells, "  ")
}
