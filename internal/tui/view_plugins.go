package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/go-skill-manager/internal/gitimport"
	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/inventory"
	"github.com/CodeMachine0121/go-skill-manager/internal/plugins"
)

// The plugin card's table: a pointer, the plugin's name, where it came from (dropped when the card is narrow), and
// one cell per assistant.
const (
	pluginNameWidth   = 20
	pluginSourceWidth = 26
	pluginCellWidth   = 13
	pluginLabelWidth  = 9
)

// view draws the plugin card: a table of plugins × assistants, the chosen plugin's details under it, the outcome of
// the last action and the keys.
func (card pluginsModel) view(width int, assistants []inventory.AssistantDto, status statusVo,
	checks map[string]gitimport.SourceCheckDto, shortPath func(string) string) string {
	lines := []string{card.titleLine(width), ""}
	switch {
	case !card.loaded:
		lines = append(lines, mutedStyle.Render("Loading…"))
	case len(card.plugins) == 0:
		lines = append(lines, mutedStyle.Render("No plugins in the library — press g to import one"))
	default:
		lines = append(lines, card.tableLines(width, assistants)...)
		lines = append(lines, "")
		lines = append(lines, card.detailLines(width, assistants, checks, shortPath)...)
	}
	lines = append(lines, "", card.statusLine(width, status))
	return strings.Join(append(lines, card.keyLines(width, assistants)...), "\n")
}

// titleLine names the card and counts what it lists.
func (card pluginsModel) titleLine(width int) string {
	skills := 0
	for _, plugin := range card.plugins {
		skills += len(plugin.Skills)
	}
	title := titleStyle.Render("Plugins")
	if len(card.plugins) == 0 {
		return title
	}
	counted := fmt.Sprintf("%d plugins · %d skills", len(card.plugins), skills)
	if len(card.plugins) == 1 {
		counted = fmt.Sprintf("1 plugin · %d skills", skills)
	}
	count := faintStyle.Render(counted)
	return title + strings.Repeat(" ", max(width-lipgloss.Width(title)-lipgloss.Width(count), 1)) + count
}

// tableLines draws one row per plugin with, per assistant, how many of its skills that assistant has; the chosen
// plugin's row is raised and its chosen assistant's cell stands out.
func (card pluginsModel) tableLines(width int, assistants []inventory.AssistantDto) []string {
	nameWidth := min(pluginNameWidth, max(width-2-1-len(assistants)*pluginCellWidth, 8))
	withSource := width >= 2+nameWidth+1+pluginSourceWidth+1+len(assistants)*pluginCellWidth
	header := "  " + sectionStyle.Render(fit("PLUGIN", nameWidth)) + " "
	if withSource {
		header += sectionStyle.Render(fit("SOURCE", pluginSourceWidth)) + " "
	}
	for _, assistant := range assistants {
		header += sectionStyle.Foreground(assistantColors[assistant.Key]).Render(fit(strings.ToUpper(assistant.DisplayName), pluginCellWidth))
	}
	lines := []string{header}
	for index, plugin := range card.plugins {
		chosen := index == card.cursor
		row := lipgloss.NewStyle()
		if chosen {
			row = row.Background(colorRaised)
		}
		pointer, name := row.Render("  "), row.Inherit(lipgloss.NewStyle().Foreground(colorText)).Render(fit(plugin.Name, nameWidth))
		if chosen {
			pointer, name = row.Foreground(colorAccent).Render("▌ "), row.Inherit(strongStyle).Render(fit(plugin.Name, nameWidth))
		}
		line := pointer + name + row.Render(" ")
		if withSource {
			line += row.Inherit(mutedStyle).Render(fit(plugin.From, pluginSourceWidth)) + row.Render(" ")
		}
		for column, assistant := range assistants {
			line += card.cell(plugin, assistant, chosen && column == card.column, row)
		}
		if gap := width - lipgloss.Width(line); gap > 0 {
			line += row.Render(strings.Repeat(" ", gap))
		}
		lines = append(lines, ansi.Truncate(line, width, "…"))
	}
	return lines
}

// cell shows how many of the plugin's skills one assistant has: ● all of them, ◐ some, ○ none, followed by ! when
// the plugin's automatic actions will not run there.
func (card pluginsModel) cell(plugin plugins.PluginDto, assistant inventory.AssistantDto, chosen bool, row lipgloss.Style) string {
	given, total := plugin.Given[assistant.Key], len(plugin.Skills)
	mark, look := "◐", lipgloss.NewStyle().Foreground(colorOK).Background(colorSurface)
	switch given {
	case total:
		mark, look = "●", lipgloss.NewStyle().Foreground(cellLooks[inventory.StateAvailable].foreground).Background(cellLooks[inventory.StateAvailable].background)
	case 0:
		mark, look = "○", lipgloss.NewStyle().Foreground(colorFaint).Background(colorSurface)
	}
	if chosen {
		look = lipgloss.NewStyle().Foreground(colorOnColor).Background(colorAccent).Bold(true)
	}
	chip := look.Render(fmt.Sprintf(" %s %d/%d ", mark, given, total))
	warning := row.Render(" ")
	for _, status := range plugin.AutomaticActions {
		if status.Assistant == assistant.Key && status.State == hub.AutomaticActionsWillNotRun {
			warning = row.Inherit(warnStyle).Render("!")
		}
	}
	return chip + warning + row.Render(strings.Repeat(" ", max(pluginCellWidth-lipgloss.Width(chip)-1, 0)))
}

// detailLines tell the chosen plugin's source and update state, where its skills are kept, every skill, and how its
// automatic actions stand in each assistant that has them.
func (card pluginsModel) detailLines(width int, assistants []inventory.AssistantDto,
	checks map[string]gitimport.SourceCheckDto, shortPath func(string) string) []string {
	plugin := card.plugins[card.cursor]
	rule := faintStyle.Render("── ") + strongStyle.Render(plugin.Name) + " "
	lines := []string{rule + faintStyle.Render(strings.Repeat("─", max(width-lipgloss.Width(rule), 0)))}
	label := func(text string) string { return "  " + mutedStyle.Render(fit(text, pluginLabelWidth)) }
	indent := 2 + pluginLabelWidth

	from := label("from") + shortPath(plugin.From)
	check, checked := checks[plugin.UpdateSource]
	switch {
	case plugin.UpdateSource == "" || !checked:
	case check.Mark == gitimport.MarkUpdateAvailable:
		from += "   " + lipgloss.NewStyle().Foreground(colorInfo).Render("↑ update available")
	case check.Mark == gitimport.MarkUpToDate:
		from += "   " + toneStyles[toneSuccess].Render("✓ up to date")
	case check.Mark == gitimport.MarkUnreachable:
		from += "   " + toneStyles[toneError].Render("✗ cannot be reached")
	default:
		from += "   " + warnStyle.Render(string(check.Mark))
	}
	lines = append(lines, ansi.Truncate(from, width, "…"))

	kept := mutedStyle.Render("held alone")
	switch {
	case plugin.Folder != "":
		kept = "plugin folder " + plugin.Folder
	case len(plugin.Skills) > 1:
		kept = mutedStyle.Render("each skill held alone")
	}
	lines = append(lines, label("kept")+kept)

	heldAlone := map[string]bool{}
	for _, name := range plugin.HeldAlone {
		heldAlone[name] = true
	}
	skills := []string{}
	for _, name := range plugin.Skills {
		if heldAlone[name] && plugin.Folder != "" {
			name += faintStyle.Render(" (held alone)")
		}
		skills = append(skills, name)
	}
	lines = append(lines, wrapItems(label("skills"), skills, faintStyle.Render(" · "), width, indent)...)

	actions := []string{}
	for _, assistant := range assistants {
		for _, status := range plugin.AutomaticActions {
			if status.Assistant != assistant.Key {
				continue
			}
			name := lipgloss.NewStyle().Foreground(assistantColors[assistant.Key]).Render(assistant.DisplayName)
			switch status.State {
			case hub.AutomaticActionsOn:
				actions = append(actions, name+" "+toneStyles[toneSuccess].Render(status.State))
			case hub.AutomaticActionsWillNotRun:
				because := status.Reason
				if status.Action != "" {
					because = status.Action + ": " + because
				}
				actions = append(actions, name+" "+warnStyle.Render("! "+status.State+": "+because))
			default:
				actions = append(actions, name+" "+mutedStyle.Render(status.State))
			}
		}
	}
	if len(actions) > 0 {
		lines = append(lines, wrapItems(label("actions"), actions, faintStyle.Render(" · "), width, indent)...)
	}
	return lines
}

// statusLine tells the outcome of the last action; it keeps its line when empty so the card does not jump.
func (card pluginsModel) statusLine(width int, status statusVo) string {
	if status.text == "" {
		return ""
	}
	return toneStyles[status.tone].Render(lipgloss.NewStyle().Width(width).Render(toneMarks[status.tone] + " " + status.text))
}

// keyLines names the keys, saying what space would do to the chosen cell, wrapping whole keys onto a second line.
func (card pluginsModel) keyLines(width int, assistants []inventory.AssistantDto) []string {
	keys := [][2]string{{"esc", "close"}}
	if plugin, ok := card.chosenPlugin(); ok && card.column < len(assistants) {
		assistant := assistants[card.column]
		space := "take away from " + assistant.DisplayName
		if missing := len(plugin.Skills) - plugin.Given[assistant.Key]; missing > 0 {
			space = fmt.Sprintf("give to %s (%d skills)", assistant.DisplayName, missing)
			if missing == 1 {
				space = "give to " + assistant.DisplayName + " (1 skill)"
			}
		}
		keys = [][2]string{{"↑↓", "plugin"}, {"←→", "assistant"}, {"space", space}, {"d", "remove"}, {"U", "update"}, {"esc", "close"}}
	}
	hints := []string{}
	for _, key := range keys {
		hints = append(hints, keyStyle.Render(key[0])+" "+mutedStyle.Render(key[1]))
	}
	return wrapItems("", hints, "  ", width, 0)
}

// wrapItems lays items after a lead, joined by separator, starting a new line indented by indent whenever the next
// item would pass width.
func wrapItems(lead string, items []string, separator string, width, indent int) []string {
	lines, line, empty := []string{}, lead, true
	for _, item := range items {
		if !empty && lipgloss.Width(line)+lipgloss.Width(separator)+lipgloss.Width(item) > width {
			lines, line, empty = append(lines, line), strings.Repeat(" ", indent), true
		}
		if !empty {
			line += separator
		}
		line, empty = line+item, false
	}
	return append(lines, ansi.Truncate(line, width, "…"))
}
