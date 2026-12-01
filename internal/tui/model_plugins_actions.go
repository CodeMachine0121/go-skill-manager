package tui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/CodeMachine0121/go-skill-manager/internal/gitimport"
	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/plugins"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

// chosenPlugin is the plugin under the card's cursor.
func (card pluginsModel) chosenPlugin() (plugins.PluginDto, bool) {
	if card.cursor >= len(card.plugins) {
		return plugins.PluginDto{}, false
	}
	return card.plugins[card.cursor], true
}

// giveOrTakeAway previews giving the chosen plugin to the chosen assistant, or taking it away when the assistant has
// all of it.
func (model Model) giveOrTakeAway() (tea.Model, tea.Cmd) {
	plugin, ok := model.plugins.chosenPlugin()
	if !ok || len(model.overview.Assistants) == 0 {
		return model, nil
	}
	assistant := model.overview.Assistants[model.plugins.column]
	request := plugins.PluginAssistantsRequest{Plugin: plugin.Key, Assistants: []provider.Assistant{assistant.Key}}
	if plugin.Given[assistant.Key] == len(plugin.Skills) {
		return model.start("Planning…", model.plan(fmt.Sprintf("Take %s away from %s?", plugin.Name, assistant.DisplayName),
			fmt.Sprintf("Took %s away from %s", plugin.Name, assistant.DisplayName),
			func(dryRun bool) (hub.ChangeReportDto, error) {
				request.DryRun = dryRun
				return model.dependencies.Plugins.TakeAway(model.ctx, request)
			}))
	}
	return model.start("Planning…", model.plan(fmt.Sprintf("Give %s to %s?", plugin.Name, assistant.DisplayName),
		fmt.Sprintf("Gave %s to %s", plugin.Name, assistant.DisplayName),
		func(dryRun bool) (hub.ChangeReportDto, error) {
			request.DryRun = dryRun
			return model.dependencies.Plugins.Give(model.ctx, request)
		}))
}

// removePlugin previews removing the chosen plugin with every one of its skills.
func (model Model) removePlugin() (tea.Model, tea.Cmd) {
	plugin, ok := model.plugins.chosenPlugin()
	if !ok {
		return model, nil
	}
	title := fmt.Sprintf("Remove %s and its %d skills from the library and from every assistant?", plugin.Name, len(plugin.Skills))
	return model.start("Planning…", model.plan(title, "Removed "+plugin.Name, func(dryRun bool) (hub.ChangeReportDto, error) {
		return model.dependencies.Plugins.Remove(model.ctx, plugins.PluginRequest{Plugin: plugin.Key, Confirmed: true, DryRun: dryRun})
	}))
}

// updatePlugin opens the update card with only the chosen plugin ticked, or says why it cannot be updated now.
func (model Model) updatePlugin() (tea.Model, tea.Cmd) {
	plugin, ok := model.plugins.chosenPlugin()
	if !ok {
		return model, nil
	}
	if plugin.UpdateSource == "" {
		model.status = statusVo{text: model.shortPath(plugin.NotUpdatableReason), tone: toneInfo}
		return model, nil
	}
	if _, checked := model.checks[plugin.UpdateSource]; !checked {
		model.plugins.awaiting = &plugin
		model.status = statusVo{text: "Checking " + plugin.Name + " for updates…", tone: toneInfo}
		if model.checking == plugin.UpdateSource {
			return model, nil
		}
		return model, model.checkSource(plugin.UpdateSource)
	}
	return model.decideUpdate(plugin)
}

// decideUpdate says a checked plugin is up to date or cannot be reached, or opens the update card with only it ticked.
func (model Model) decideUpdate(plugin plugins.PluginDto) (tea.Model, tea.Cmd) {
	switch model.checks[plugin.UpdateSource].Mark {
	case gitimport.MarkUpToDate:
		model.status = statusVo{text: plugin.Name + " is up to date", tone: toneSuccess}
		return model, nil
	case gitimport.MarkUnreachable:
		model.status = statusVo{text: plugin.Name + " cannot be reached", tone: toneError}
		return model, nil
	}
	model.plugins = pluginsModel{}
	model.updater = newUpdateModel(model.sources, model.checks, plugin.UpdateSource)
	return model, nil
}
