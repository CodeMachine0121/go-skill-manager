package tui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/CodeMachine0121/skill-manager/internal/adoption"
	"github.com/CodeMachine0121/skill-manager/internal/gitimport"
	"github.com/CodeMachine0121/skill-manager/internal/hub"
	"github.com/CodeMachine0121/skill-manager/internal/inventory"
	"github.com/CodeMachine0121/skill-manager/internal/provider"
)

const (
	nameWidth = 28
	kindWidth = 11
	cellWidth = 13
)

var (
	headerStyle   = lipgloss.NewStyle().Bold(true)
	cursorStyle   = lipgloss.NewStyle().Reverse(true)
	sectionStyle  = lipgloss.NewStyle().Faint(true)
	helpLine      = "space give/take away  enter take in  / filter  g import  q quit"
	rule          = strings.Repeat("─", nameWidth+kindWidth+3*cellWidth)
	toggleActions = map[inventory.State]bool{inventory.StateAvailable: true, inventory.StateBroken: true}
)

// Model is the overview screen's state.
type Model struct {
	ctx          context.Context
	dependencies Dependencies
	overview     inventory.OverviewDto
	cursor       int
	column       int
	mode         mode
	filter       string
	input        string
	status       string
	loaded       bool
	pending      gitimport.ImportPreviewDto
}

// NewModel builds the screen.
func NewModel(ctx context.Context, dependencies Dependencies) Model {
	return Model{ctx: ctx, dependencies: dependencies, status: "Loading…"}
}

// Init loads the overview.
func (model Model) Init() tea.Cmd {
	return model.load
}

// Update reacts to key presses and to finished actions.
func (model Model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch message := message.(type) {
	case overviewMsg:
		if message.err != nil {
			model.status = "Error: " + message.err.Error()
			return model, nil
		}
		model.overview = message.overview
		if !model.loaded {
			model.status = ""
		}
		model.loaded = true
		model.cursor = min(model.cursor, max(len(model.rows())-1, 0))
		return model, nil
	case actionMsg:
		model.status = message.status
		return model, model.load
	case fetchedMsg:
		if message.err != nil {
			model.status = "Error: " + message.err.Error()
			return model, nil
		}
		model.pending = message.preview
		model.mode = modeConfirmImport
		model.status = fmt.Sprintf("Import %d skills and %d slash commands from %s? Nothing is given to any assistant yet. [y/N]",
			len(message.preview.Skills), len(message.preview.Commands), message.preview.Repository)
		if len(message.preview.Excluded) > 0 {
			model.status += "  (not included: " + strings.Join(message.preview.Excluded, ", ") + ")"
		}
		return model, nil
	case tea.KeyMsg:
		switch model.mode {
		case modeFilter:
			return model.typeFilter(message), nil
		case modeImport:
			return model.typeImport(message)
		case modeConfirmImport:
			return model.confirmImport(message)
		default:
			return model.browse(message)
		}
	}
	return model, nil
}

// View draws the screen.
func (model Model) View() string {
	var view strings.Builder
	view.WriteString(headerStyle.Render(fmt.Sprintf(" skillmgr  %d skills", len(model.overview.Library))) + "  │  " + helpLine + "\n")
	view.WriteString(rule + "\n")
	header := pad(" SKILL", nameWidth) + pad("KIND", kindWidth)
	for _, column := range model.overview.Assistants {
		header += pad(strings.ToUpper(string(column.Key)), cellWidth)
	}
	view.WriteString(headerStyle.Render(header) + "\n")
	rows := model.rows()
	if model.loaded && len(model.overview.Library)+len(model.overview.Unmanaged) == 0 {
		view.WriteString(" " + inventory.EmptyLibraryMessage + "\n")
	}
	shownSection := false
	for index, row := range rows {
		if !row.inLibrary && !shownSection {
			view.WriteString(sectionStyle.Render(" ── not in library ──") + "\n")
			shownSection = true
		}
		marker := " "
		if index == model.cursor {
			marker = ">"
		}
		line := pad(marker+row.row.Name, nameWidth) + pad(row.row.Kind, kindWidth)
		for columnIndex, column := range model.overview.Assistants {
			cell := row.row.States[column.Key].Mark()
			if index == model.cursor && columnIndex == model.column {
				cell = cursorStyle.Render("[" + cell + "]")
			} else {
				cell = " " + cell + " "
			}
			line += cell + strings.Repeat(" ", cellWidth-3)
		}
		view.WriteString(line + "\n")
	}
	view.WriteString(rule + "\n")
	if selected, ok := model.selected(); ok {
		for _, note := range selected.row.Notes {
			view.WriteString(" note: " + note + "\n")
		}
	}
	switch model.mode {
	case modeFilter:
		view.WriteString(" filter: " + model.filter + "▏\n")
	case modeImport:
		view.WriteString(" import from (owner/repo or address): " + model.input + "▏\n")
	default:
		if model.filter != "" {
			view.WriteString(" filter: " + model.filter + "  (esc clears)\n")
		}
	}
	if model.status != "" {
		view.WriteString(" " + model.status + "\n")
	}
	return view.String()
}

func (model Model) browse(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	rows := model.rows()
	switch key.String() {
	case "q", "ctrl+c":
		return model, tea.Quit
	case "up", "k":
		model.cursor = max(model.cursor-1, 0)
	case "down", "j":
		model.cursor = min(model.cursor+1, max(len(rows)-1, 0))
	case "left", "h":
		model.column = max(model.column-1, 0)
	case "right", "l":
		model.column = min(model.column+1, max(len(model.overview.Assistants)-1, 0))
	case "/":
		model.mode = modeFilter
	case "g":
		model.mode = modeImport
		model.input = ""
	case "esc":
		model.filter = ""
	case " ":
		return model.toggle()
	case "enter":
		return model.takeIn()
	}
	return model, nil
}

func (model Model) typeFilter(key tea.KeyMsg) Model {
	switch key.Type {
	case tea.KeyEnter:
		model.mode = modeBrowse
	case tea.KeyEsc:
		model.mode = modeBrowse
		model.filter = ""
	case tea.KeyBackspace:
		model.filter = trimLast(model.filter)
	case tea.KeyRunes, tea.KeySpace:
		model.filter += string(key.Runes)
	}
	model.cursor = 0
	return model
}

func (model Model) typeImport(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch key.Type {
	case tea.KeyEsc:
		model.mode = modeBrowse
	case tea.KeyBackspace:
		model.input = trimLast(model.input)
	case tea.KeyRunes:
		model.input += string(key.Runes)
	case tea.KeyEnter:
		model.mode = modeBrowse
		reference := strings.TrimSpace(model.input)
		model.status = "Downloading " + reference + "…"
		return model, model.fetch(reference)
	}
	return model, nil
}

func (model Model) confirmImport(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	model.mode = modeBrowse
	if key.String() != "y" {
		model.status = "Import cancelled; nothing changed"
		return model, nil
	}
	preview := model.pending
	return model, model.run(func() (hub.ChangeReportDto, error) {
		return model.dependencies.GitImport.Import(model.ctx, gitimport.ImportRequest{Preview: preview})
	})
}

func (model Model) toggle() (tea.Model, tea.Cmd) {
	selected, ok := model.selected()
	if !ok || len(model.overview.Assistants) == 0 {
		return model, nil
	}
	assistant := model.overview.Assistants[model.column].Key
	name := selected.row.Name
	if !selected.inLibrary {
		model.status = fmt.Sprintf("%s is not in the library; press enter to take it in first", name)
		return model, nil
	}
	if selected.row.States[assistant] == inventory.StateOwn {
		model.status = fmt.Sprintf("%s has its own %s; it is left alone", assistant.DisplayName(), name)
		return model, nil
	}
	if toggleActions[selected.row.States[assistant]] {
		return model, model.run(func() (hub.ChangeReportDto, error) {
			return model.dependencies.Library.Disconnect(model.ctx, hub.DisconnectionRequest{Skill: name, Assistants: []provider.Assistant{assistant}})
		})
	}
	return model, model.run(func() (hub.ChangeReportDto, error) {
		return model.dependencies.Library.Connect(model.ctx, hub.ConnectionRequest{Skill: name, Assistants: []provider.Assistant{assistant}})
	})
}

func (model Model) takeIn() (tea.Model, tea.Cmd) {
	selected, ok := model.selected()
	if !ok {
		return model, nil
	}
	name := selected.row.Name
	if selected.inLibrary {
		model.status = name + " is already in the library"
		return model, nil
	}
	return model, model.run(func() (hub.ChangeReportDto, error) {
		resolution, err := model.dependencies.Adoption.Resolve(model.ctx, adoption.ResolveRequest{Name: name})
		if err != nil {
			return hub.ChangeReportDto{}, err
		}
		if len(resolution.Candidates) > 1 {
			return hub.ChangeReportDto{}, fmt.Errorf("several assistants have %s; run `skillmgr add %s` to choose one", name, name)
		}
		return model.dependencies.Adoption.Adopt(model.ctx, adoption.AdoptionRequest{Candidates: resolution.Candidates})
	})
}

// fetch downloads the repository so its contents can be shown before anything is imported.
func (model Model) fetch(reference string) tea.Cmd {
	return func() tea.Msg {
		preview, err := model.dependencies.GitImport.Fetch(model.ctx, gitimport.FetchRequest{Reference: reference})
		return fetchedMsg{preview: preview, err: err}
	}
}

// run performs an action in the background and reports its outcome in the status line.
func (model Model) run(action func() (hub.ChangeReportDto, error)) tea.Cmd {
	return func() tea.Msg {
		report, err := action()
		switch {
		case err != nil:
			return actionMsg{status: "Error: " + err.Error()}
		case len(report.Skipped) > 0:
			return actionMsg{status: report.Skipped[0].Reason}
		case len(report.Changes) == 0:
			return actionMsg{status: "Nothing changed"}
		case len(report.Changes) == 1:
			return actionMsg{status: report.Changes[0]}
		default:
			return actionMsg{status: fmt.Sprintf("%s (and %d more changes)", report.Changes[0], len(report.Changes)-1)}
		}
	}
}

func (model Model) load() tea.Msg {
	overview, err := model.dependencies.Inventory.Overview(model.ctx, inventory.OverviewRequest{})
	return overviewMsg{overview: overview, err: err}
}

func (model Model) rows() []rowVo {
	rows := []rowVo{}
	needle := strings.ToLower(model.filter)
	for _, section := range []struct {
		inLibrary bool
		rows      []inventory.RowDto
	}{{true, model.overview.Library}, {false, model.overview.Unmanaged}} {
		for _, row := range section.rows {
			if strings.Contains(strings.ToLower(row.Name), needle) {
				rows = append(rows, rowVo{inLibrary: section.inLibrary, row: row})
			}
		}
	}
	return rows
}

func (model Model) selected() (rowVo, bool) {
	rows := model.rows()
	if model.cursor >= len(rows) {
		return rowVo{}, false
	}
	return rows[model.cursor], true
}

func pad(text string, width int) string {
	length := lipgloss.Width(text)
	if length >= width {
		return text + " "
	}
	return text + strings.Repeat(" ", width-length)
}

func trimLast(text string) string {
	runes := []rune(text)
	if len(runes) == 0 {
		return text
	}
	return string(runes[:len(runes)-1])
}
