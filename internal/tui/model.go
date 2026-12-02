package tui

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/CodeMachine0121/go-skill-manager/internal/gitimport"
	"github.com/CodeMachine0121/go-skill-manager/internal/inventory"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

// The size assumed until the terminal reports its own.
const (
	defaultWidth  = 100
	defaultHeight = 32
)

// Model is the overview screen's state.
type Model struct {
	ctx          context.Context
	dependencies Dependencies
	overview     inventory.OverviewDto
	loaded       bool
	width        int
	height       int
	cursor       int
	column       int
	// offset is the first row drawn; rows above it are scrolled out of view.
	offset    int
	showing   showing
	filter    textinput.Model
	filtering bool
	status    statusVo
	// busy names what is running in the background; empty when nothing is.
	busy    string
	spinner spinner.Model
	dialog  dialogModel
	wizard  importModel
	updater updateModel
	plugins pluginsModel
	help    bool
	// sources are the library's update sources; checks holds each one's background update check, and checking
	// names the source being checked now.
	sources  []gitimport.UpdateSourceDto
	checks   map[string]gitimport.SourceCheckDto
	checking string
	// checkRound counts refreshes: a check started before the last refresh is out of date when it ends.
	checkRound int
}

// NewModel builds the screen.
func NewModel(ctx context.Context, dependencies Dependencies) Model {
	filter := textinput.New()
	filter.Cursor.SetMode(cursor.CursorStatic)
	filter.Prompt = "/ "
	filter.Placeholder = "type to filter skills"
	return Model{
		ctx: ctx, dependencies: dependencies, width: defaultWidth, height: defaultHeight,
		filter: filter, spinner: spinner.New(spinner.WithSpinner(spinner.MiniDot), spinner.WithStyle(toneStyles[toneInfo])),
		busy: "Loading…",
	}
}

// Init loads the overview.
func (model Model) Init() tea.Cmd {
	return tea.Batch(model.load, model.spinner.Tick)
}

// Update reacts to key presses, to the terminal's size and to finished background work.
func (model Model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch message := message.(type) {
	case tea.WindowSizeMsg:
		model.width, model.height = message.Width, message.Height
		model.wizard.input.Width = model.cardWidth() - 8
		return model.follow(), nil
	case spinner.TickMsg:
		if model.busy == "" && model.wizard.waiting == "" && model.updater.waiting == "" {
			return model, nil
		}
		var command tea.Cmd
		model.spinner, command = model.spinner.Update(message)
		return model, command
	case overviewMsg:
		model.busy = ""
		if message.err != nil {
			model.status = statusVo{text: message.err.Error(), tone: toneError}
			return model, nil
		}
		model.overview = message.overview
		model.loaded = true
		model.column = min(model.column, max(len(model.overview.Assistants)-1, 0))
		model.cursor = min(model.cursor, max(len(model.rows())-1, 0))
		if model.dependencies.GitImport == nil {
			return model.follow(), nil
		}
		return model.follow(), model.listSources
	case actionMsg:
		model.busy = ""
		model.status = message.status
		if model.plugins.open {
			return model, tea.Batch(model.load, model.listPlugins)
		}
		return model, model.load
	case pluginsMsg:
		return model.receivePlugins(message)
	case resolvedMsg:
		return model.resolved(message)
	case plannedMsg:
		model.busy = ""
		if message.err != nil {
			model.status = statusVo{text: message.err.Error(), tone: toneError}
			return model, nil
		}
		model.dialog = newPlanDialog(message.title, message.report, model.shortPath)
		apply, outcome := message.apply, message.outcome
		model.dialog.confirm = func(current Model, _ int) (Model, tea.Cmd) {
			return current.start("Working…", current.run(outcome, apply))
		}
		return model, nil
	case sourcesMsg:
		return model.receiveSources(message)
	case sourceCheckedMsg:
		return model.receiveCheck(message)
	case updatePreviewMsg:
		model.updater = model.updater.receive(message)
		return model, nil
	case updatedMsg:
		return model.receiveUpdate(message)
	case fetchedMsg, bundlesChosenMsg, importPlannedMsg:
		if !model.wizard.open {
			// A download that finishes after the card closed is not imported from.
			if downloaded, found := message.(fetchedMsg); found {
				model.dependencies.GitImport.Discard(downloaded.preview)
			}
			if downloaded, found := message.(bundlesChosenMsg); found {
				model.dependencies.GitImport.Discard(downloaded.preview)
			}
		}
		model.wizard = model.wizard.receive(message, model.overview.Library)
		return model, nil
	case tea.KeyMsg:
		return model.press(message)
	}
	return model, nil
}

// press routes a key to whatever has the focus: an open card, the filter, or the overview.
func (model Model) press(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	if key.String() == "ctrl+c" {
		return model, tea.Quit
	}
	switch {
	case model.help:
		model.help = false
		return model, nil
	case model.dialog.open:
		return model.answerDialog(key)
	case model.wizard.open:
		return model.driveWizard(key)
	case model.updater.open:
		return model.driveUpdater(key)
	case model.plugins.open:
		return model.drivePlugins(key)
	case model.filtering:
		return model.typeFilter(key)
	}
	model.status = statusVo{}
	return model.browse(key)
}

func (model Model) browse(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	rows := model.rows()
	columns := max(len(model.overview.Assistants), 1)
	switch key.String() {
	case "q":
		return model, tea.Quit
	case "up", "k":
		model.cursor = max(model.cursor-1, 0)
	case "down", "j":
		model.cursor = min(model.cursor+1, max(len(rows)-1, 0))
	case "pgup":
		model.cursor = max(model.cursor-model.bodyHeight()/2, 0)
	case "pgdown":
		model.cursor = min(model.cursor+model.bodyHeight()/2, max(len(rows)-1, 0))
	case "home":
		model.cursor = 0
	case "end":
		model.cursor = max(len(rows)-1, 0)
	case "left", "h", "shift+tab":
		model.column = (model.column + columns - 1) % columns
	case "right", "l", "tab":
		model.column = (model.column + 1) % columns
	case "/":
		model.filtering = true
		return model, model.filter.Focus()
	case "f":
		model.showing = (model.showing + 1) % showingCount
		model.cursor = 0
	case "esc":
		model.filter.SetValue("")
		model.showing = showingAll
	case "?":
		model.help = true
	case "r":
		model.checks, model.checking = nil, ""
		model.checkRound++
		return model.start("Refreshing…", model.load)
	case "U":
		return model.openUpdates()
	case "p":
		return model.openPlugins()
	case "g":
		model.wizard = newImportModel(model.overview.Assistants, model.cardWidth())
		return model, model.wizard.input.Focus()
	case " ":
		return model.toggle()
	case "a":
		return model.connectEverywhere()
	case "u":
		return model.disconnectEverywhere()
	case "d":
		return model.remove()
	case "enter":
		return model.adopt()
	}
	return model.follow(), nil
}

func (model Model) typeFilter(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch key.Type {
	case tea.KeyEnter:
		model.filtering = false
		model.filter.Blur()
		return model, nil
	case tea.KeyEsc:
		model.filtering = false
		model.filter.Blur()
		model.filter.SetValue("")
		return model.follow(), nil
	}
	var command tea.Cmd
	model.filter, command = model.filter.Update(key)
	model.cursor = 0
	return model.follow(), command
}

func (model Model) answerDialog(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	choosing := len(model.dialog.choices) > 0
	switch key.String() {
	case "esc", "n", "q":
		model.dialog = dialogModel{}
		model.status = statusVo{text: "Cancelled; nothing changed", tone: toneInfo}
	case "up", "k":
		model.dialog.choice = max(model.dialog.choice-1, 0)
	case "down", "j":
		model.dialog.choice = min(model.dialog.choice+1, max(len(model.dialog.choices)-1, 0))
	case "enter", "y":
		if key.String() == "y" && choosing {
			return model, nil
		}
		confirm, choice := model.dialog.confirm, model.dialog.choice
		model.dialog = dialogModel{}
		return confirm(model, choice)
	}
	return model, nil
}

func (model Model) driveWizard(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	wizard, command := model.wizard.press(model.ctx, key, model.dependencies.GitImport)
	switch {
	case wizard.apply != nil:
		model.wizard = importModel{}
		return model.start("Importing…", model.run("", wizard.apply))
	case !wizard.open:
		model.dependencies.GitImport.Discard(wizard.preview)
		if wizard.undownloaded != nil {
			model.dependencies.GitImport.Discard(*wizard.undownloaded)
		}
		model.wizard = importModel{}
		model.status = statusVo{text: "Import cancelled; nothing changed", tone: toneInfo}
		return model, nil
	}
	model.wizard = wizard
	if wizard.waiting != "" {
		return model, tea.Batch(command, model.spinner.Tick)
	}
	return model, command
}

func (model Model) load() tea.Msg {
	overview, err := model.dependencies.Inventory.Overview(model.ctx, inventory.OverviewRequest{})
	return overviewMsg{overview: overview, err: err}
}

// rows lists the skills shown: hub skills first, then skills outside the hub, narrowed by the filter.
func (model Model) rows() []rowVo {
	rows := []rowVo{}
	needle := strings.ToLower(strings.TrimSpace(model.filter.Value()))
	for _, section := range []struct {
		inLibrary bool
		rows      []inventory.RowDto
	}{{true, model.overview.Library}, {false, model.overview.Unmanaged}} {
		for _, row := range section.rows {
			candidate := rowVo{inLibrary: section.inLibrary, row: row}
			if strings.Contains(strings.ToLower(row.Name), needle) && model.shows(candidate) {
				rows = append(rows, candidate)
			}
		}
	}
	return rows
}

func (model Model) shows(row rowVo) bool {
	switch model.showing {
	case showingAttention:
		return row.needsAttention()
	case showingMissing:
		return row.inLibrary && len(model.overview.Assistants) > 0 && !row.row.States[model.overview.Assistants[model.column].Key].Has()
	default:
		return true
	}
}

func (model Model) selected() (rowVo, bool) {
	rows := model.rows()
	if model.cursor >= len(rows) {
		return rowVo{}, false
	}
	return rows[model.cursor], true
}

// assistantsIn lists the assistants whose cell for row is in one of states.
func (model Model) assistantsIn(row rowVo, states ...inventory.State) []provider.Assistant {
	assistants := []provider.Assistant{}
	for _, column := range model.overview.Assistants {
		for _, state := range states {
			if row.row.States[column.Key] == state {
				assistants = append(assistants, column.Key)
			}
		}
	}
	return assistants
}

// shortPath shows the home folder as ~ wherever it appears in text.
func (model Model) shortPath(text string) string {
	if model.dependencies.HomeDirectory == "" {
		return text
	}
	return strings.ReplaceAll(text, filepath.Clean(model.dependencies.HomeDirectory)+string(filepath.Separator), "~"+string(filepath.Separator))
}
