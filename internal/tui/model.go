package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/CodeMachine0121/go-skill-manager/internal/adoption"
	"github.com/CodeMachine0121/go-skill-manager/internal/gitimport"
	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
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

func (model Model) toggle() (tea.Model, tea.Cmd) {
	selected, ok := model.selected()
	if !ok || len(model.overview.Assistants) == 0 {
		return model, nil
	}
	assistant := model.overview.Assistants[model.column]
	name := selected.row.Name
	switch state := selected.row.States[assistant.Key]; {
	case !selected.inLibrary:
		model.status = statusVo{text: name + " is not in the hub yet; press enter to adopt it first", tone: toneInfo}
		return model, nil
	case state == inventory.StateOwn:
		model.status = statusVo{text: fmt.Sprintf("%s has its own %s; it is left alone", assistant.DisplayName, name), tone: toneInfo}
		return model, nil
	case state == inventory.StateAvailable, state == inventory.StateBroken:
		return model.start("Unlinking…", model.run("", func() (hub.ChangeReportDto, error) {
			return model.dependencies.Library.Disconnect(model.ctx, hub.DisconnectionRequest{Skill: name, Assistants: []provider.Assistant{assistant.Key}})
		}))
	}
	return model.start("Linking…", model.run("", func() (hub.ChangeReportDto, error) {
		return model.dependencies.Library.Connect(model.ctx, hub.ConnectionRequest{Skill: name, Assistants: []provider.Assistant{assistant.Key}})
	}))
}

// connectEverywhere links the selected skill to every assistant that does not have it yet.
func (model Model) connectEverywhere() (tea.Model, tea.Cmd) {
	selected, ok := model.selected()
	if !ok || !selected.inLibrary {
		return model, nil
	}
	assistants := model.assistantsIn(selected, inventory.StateAbsent)
	if len(assistants) == 0 {
		model.status = statusVo{text: selected.row.Name + " is already linked wherever it can be", tone: toneInfo}
		return model, nil
	}
	return model.start("Linking…", model.run("", func() (hub.ChangeReportDto, error) {
		return model.dependencies.Library.Connect(model.ctx, hub.ConnectionRequest{Skill: selected.row.Name, Assistants: assistants})
	}))
}

// disconnectEverywhere previews unlinking the selected skill from every assistant, then asks.
func (model Model) disconnectEverywhere() (tea.Model, tea.Cmd) {
	selected, ok := model.selected()
	if !ok || !selected.inLibrary {
		return model, nil
	}
	assistants := model.assistantsIn(selected, inventory.StateAvailable, inventory.StateBroken)
	if len(assistants) == 0 {
		model.status = statusVo{text: selected.row.Name + " is not linked anywhere", tone: toneInfo}
		return model, nil
	}
	return model.start("Planning…", model.plan(fmt.Sprintf("Unlink %s from %d assistants?", selected.row.Name, len(assistants)), "",
		func(dryRun bool) (hub.ChangeReportDto, error) {
			return model.dependencies.Library.Disconnect(model.ctx, hub.DisconnectionRequest{Skill: selected.row.Name, Assistants: assistants, DryRun: dryRun})
		}))
}

// remove asks whether to delete the selected hub skill or return it to where it came from, then previews that.
func (model Model) remove() (tea.Model, tea.Cmd) {
	selected, ok := model.selected()
	if !ok {
		return model, nil
	}
	name := selected.row.Name
	if !selected.inLibrary {
		model.status = statusVo{text: name + " is not in the hub; there is nothing to remove", tone: toneInfo}
		return model, nil
	}
	deleting := "Delete it from the hub"
	if selected.row.Kind == string(hub.KindLinked) {
		deleting = "Take it out of the hub; its folder stays"
	}
	model.dialog = dialogModel{
		open: true, title: "Remove " + name + " from the hub?", choices: []string{deleting, "Return it to the assistant it came from"},
		lines: []string{"Every assistant loses its link to it."},
		confirm: func(current Model, choice int) (Model, tea.Cmd) {
			restore := choice == 1
			title := "Remove " + name + " from the hub?"
			if restore {
				title = "Return " + name + " to where it came from?"
			}
			return current.start("Planning…", current.plan(title, "", func(dryRun bool) (hub.ChangeReportDto, error) {
				return current.dependencies.Library.Remove(current.ctx, hub.RemovalRequest{Skill: name, Restore: restore, Confirmed: true, DryRun: dryRun})
			}))
		},
	}
	return model, nil
}

// adopt looks up a skill outside the hub; resolved then shows what adopting it would change.
func (model Model) adopt() (tea.Model, tea.Cmd) {
	selected, ok := model.selected()
	if !ok {
		return model, nil
	}
	name := selected.row.Name
	if selected.inLibrary {
		model.status = statusVo{text: name + " is already in the hub", tone: toneInfo}
		return model, nil
	}
	return model.start("Looking at "+name+"…", func() tea.Msg {
		resolution, err := model.dependencies.Adoption.Resolve(model.ctx, adoption.ResolveRequest{Name: name})
		return resolvedMsg{resolution: resolution, err: err}
	})
}

func (model Model) resolved(message resolvedMsg) (tea.Model, tea.Cmd) {
	model.busy = ""
	if message.err != nil {
		model.status = statusVo{text: message.err.Error(), tone: toneError}
		return model, nil
	}
	candidates := message.resolution.Candidates
	if len(candidates) == 1 {
		return model.planAdoption(candidates[0])
	}
	choices := []string{}
	for _, candidate := range candidates {
		choices = append(choices, fmt.Sprintf("%-12s %s", candidate.Assistant.DisplayName(), model.shortPath(candidate.Path)))
	}
	model.dialog = dialogModel{
		open: true, title: "Several assistants have " + candidates[0].Name, choices: choices,
		lines:   []string{"Choose the copy to move into the hub; the others stay where they are."},
		confirm: func(current Model, choice int) (Model, tea.Cmd) { return current.planAdoption(candidates[choice]) },
	}
	return model, nil
}

func (model Model) planAdoption(candidate adoption.CandidateDto) (Model, tea.Cmd) {
	return model.start("Planning…", model.plan("Adopt "+candidate.Name+" into the hub?", "", func(dryRun bool) (hub.ChangeReportDto, error) {
		return model.dependencies.Adoption.Adopt(model.ctx, adoption.AdoptionRequest{Candidates: []adoption.CandidateDto{candidate}, DryRun: dryRun})
	}))
}

// start marks the screen busy while command runs.
func (model Model) start(what string, command tea.Cmd) (Model, tea.Cmd) {
	model.busy = what
	return model, tea.Batch(command, model.spinner.Tick)
}

// plan previews a change; the preview comes back as a plannedMsg that opens a confirmation card. outcome, when not
// empty, is what the status line says once the change is made.
func (model Model) plan(title, outcome string, change func(dryRun bool) (hub.ChangeReportDto, error)) tea.Cmd {
	return func() tea.Msg {
		report, err := change(true)
		return plannedMsg{title: title, outcome: outcome, report: report, err: err,
			apply: func() (hub.ChangeReportDto, error) { return change(false) }}
	}
}

// run performs an action in the background and reports its outcome in the status line: the outcome given with the
// number of changes, or else the changes themselves.
func (model Model) run(outcome string, action func() (hub.ChangeReportDto, error)) tea.Cmd {
	return func() tea.Msg {
		report, err := action()
		switch {
		case err != nil:
			return actionMsg{status: statusVo{text: model.shortPath(err.Error()), tone: toneError}}
		case len(report.Skipped) > 0:
			return actionMsg{status: statusVo{text: model.shortPath(report.Skipped[0].Reason), tone: toneError}}
		case len(report.Changes) == 0:
			return actionMsg{status: statusVo{text: "Nothing changed", tone: toneInfo}}
		case outcome != "" && len(report.Changes) == 1:
			return actionMsg{status: statusVo{text: outcome + " · 1 change", tone: toneSuccess}}
		case outcome != "":
			return actionMsg{status: statusVo{text: fmt.Sprintf("%s · %d changes", outcome, len(report.Changes)), tone: toneSuccess}}
		case len(report.Changes) == 1:
			return actionMsg{status: statusVo{text: model.shortPath(report.Changes[0]), tone: toneSuccess}}
		default:
			return actionMsg{status: statusVo{
				text: fmt.Sprintf("%s (and %d more changes)", model.shortPath(report.Changes[0]), len(report.Changes)-1), tone: toneSuccess,
			}}
		}
	}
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
