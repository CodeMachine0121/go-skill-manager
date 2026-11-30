package tui

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/CodeMachine0121/go-skill-manager/internal/plugins"
)

// pluginsModel is the plugin card: the library's plugins, one chosen, and an assistant chosen for give / take away.
type pluginsModel struct {
	open    bool
	loaded  bool
	plugins []plugins.PluginDto
	cursor  int
	column  int
	// awaiting is the plugin whose update check U waits for before saying what to do.
	awaiting *plugins.PluginDto
}

// listPlugins reads the library's plugins for the card.
func (model Model) listPlugins() tea.Msg {
	list, err := model.dependencies.Plugins.List(model.ctx)
	return pluginsMsg{plugins: list, err: err}
}

// openPlugins opens the plugin card on the assistant chosen in the matrix and reads the plugins.
func (model Model) openPlugins() (tea.Model, tea.Cmd) {
	model.plugins = pluginsModel{open: true, column: model.column}
	return model, model.listPlugins
}

// receivePlugins shows the plugins as they now stand, keeping the cursor on the card.
func (model Model) receivePlugins(message pluginsMsg) (tea.Model, tea.Cmd) {
	if message.err != nil {
		model.status = statusVo{text: message.err.Error(), tone: toneError}
	}
	model.plugins.plugins, model.plugins.loaded = message.plugins, true
	model.plugins.cursor = min(model.plugins.cursor, max(len(message.plugins)-1, 0))
	return model, nil
}

// drivePlugins handles a key while the plugin card is open.
func (model Model) drivePlugins(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	card := &model.plugins
	columns := max(len(model.overview.Assistants), 1)
	model.status = statusVo{}
	switch key.String() {
	case "esc", "q", "p":
		model.plugins = pluginsModel{}
	case "up", "k":
		card.cursor = max(card.cursor-1, 0)
	case "down", "j":
		card.cursor = min(card.cursor+1, max(len(card.plugins)-1, 0))
	case "left", "h", "shift+tab":
		card.column = (card.column + columns - 1) % columns
	case "right", "l", "tab":
		card.column = (card.column + 1) % columns
	case " ":
		return model.giveOrTakeAway()
	case "d":
		return model.removePlugin()
	case "U":
		return model.updatePlugin()
	}
	return model, nil
}
