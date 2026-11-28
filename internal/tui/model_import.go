package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/go-skill-manager/internal/gitimport"
	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/inventory"
)

// visibleChoices is how many skills the import card lists at once, and visibleChanges how many planned changes.
const (
	visibleChoices = 8
	visibleChanges = 8
	// noteWidth fits the longest note beside a skill: "slash command → generated skill".
	noteWidth = 32
)

var stepNames = []string{"Repository", "Skills", "Assistants", "Review"}

// importModel is the import card: name a repository, choose its skills, choose assistants, review, import.
type importModel struct {
	open       bool
	step       importStep
	input      textinput.Model
	preview    gitimport.ImportPreviewDto
	items      []importItemVo
	assistants []assistantChoiceVo
	cursor     int
	plan       hub.ChangeReportDto
	// waiting names what the card waits for; problem is the last thing that went wrong.
	waiting string
	problem string
	// apply is set once the import is confirmed; the screen runs it.
	apply func() (hub.ChangeReportDto, error)
}

func newImportModel(columns []inventory.AssistantDto, width int) importModel {
	input := textinput.New()
	input.Cursor.SetMode(cursor.CursorStatic)
	input.Placeholder = "owner/repo or https://github.com/owner/repo"
	input.Prompt = "› "
	input.Width = width - 8
	assistants := []assistantChoiceVo{}
	for _, column := range columns {
		assistants = append(assistants, assistantChoiceVo{assistant: column})
	}
	return importModel{open: true, input: input, assistants: assistants}
}

// press moves the card along; Esc steps back, and on the first step closes the card.
func (wizard importModel) press(ctx context.Context, key tea.KeyMsg, useCase *gitimport.GitImportUseCase) (importModel, tea.Cmd) {
	if wizard.waiting != "" {
		if key.Type == tea.KeyEsc {
			wizard.open = false
		}
		return wizard, nil
	}
	wizard.problem = ""
	if key.Type == tea.KeyEsc {
		if wizard.step == stepRepository {
			wizard.open = false
			return wizard, nil
		}
		wizard.step--
		wizard.cursor = 0
		if wizard.step == stepRepository {
			return wizard, wizard.input.Focus()
		}
		return wizard, nil
	}
	switch wizard.step {
	case stepRepository:
		if key.Type != tea.KeyEnter {
			var command tea.Cmd
			wizard.input, command = wizard.input.Update(key)
			return wizard, command
		}
		reference := strings.TrimSpace(wizard.input.Value())
		if reference == "" {
			wizard.problem = "Type a repository first"
			return wizard, nil
		}
		wizard.waiting = "Downloading " + reference + "…"
		wizard.input.Blur()
		return wizard, func() tea.Msg {
			preview, err := useCase.Fetch(ctx, gitimport.FetchRequest{Reference: reference})
			return fetchedMsg{preview: preview, err: err}
		}
	case stepSkills:
		return wizard.chooseSkills(key), nil
	case stepAssistants:
		return wizard.chooseAssistants(ctx, key, useCase)
	default:
		if key.Type == tea.KeyEnter {
			request := wizard.request()
			wizard.apply = func() (hub.ChangeReportDto, error) { return useCase.Import(ctx, request) }
		}
		return wizard, nil
	}
}

func (wizard importModel) chooseSkills(key tea.KeyMsg) importModel {
	switch key.String() {
	case "up", "k":
		wizard.cursor = max(wizard.cursor-1, 0)
	case "down", "j":
		wizard.cursor = min(wizard.cursor+1, max(len(wizard.items)-1, 0))
	case " ":
		if wizard.cursor < len(wizard.items) && !wizard.items[wizard.cursor].inLibrary {
			wizard.items[wizard.cursor].chosen = !wizard.items[wizard.cursor].chosen
		}
	case "a", "n":
		for index := range wizard.items {
			wizard.items[index].chosen = key.String() == "a" && !wizard.items[index].inLibrary
		}
	case "enter":
		if len(wizard.request().Names) == 0 {
			wizard.problem = "Choose at least one skill"
			return wizard
		}
		wizard.step = stepAssistants
		wizard.cursor = 0
	}
	return wizard
}

func (wizard importModel) chooseAssistants(ctx context.Context, key tea.KeyMsg, useCase *gitimport.GitImportUseCase) (importModel, tea.Cmd) {
	switch key.String() {
	case "up", "k":
		wizard.cursor = max(wizard.cursor-1, 0)
	case "down", "j":
		wizard.cursor = min(wizard.cursor+1, max(len(wizard.assistants)-1, 0))
	case " ":
		if wizard.cursor < len(wizard.assistants) {
			wizard.assistants[wizard.cursor].chosen = !wizard.assistants[wizard.cursor].chosen
		}
	case "enter":
		request := wizard.request()
		request.DryRun = true
		wizard.step = stepReview
		wizard.waiting = "Planning…"
		return wizard, func() tea.Msg {
			report, err := useCase.Import(ctx, request)
			return importPlannedMsg{report: report, err: err}
		}
	}
	return wizard, nil
}

// receive takes in a downloaded repository or a previewed import; library tells which skills the hub has.
func (wizard importModel) receive(message tea.Msg, library []inventory.RowDto) importModel {
	if !wizard.open {
		return wizard
	}
	wizard.waiting = ""
	switch message := message.(type) {
	case fetchedMsg:
		if message.err != nil {
			wizard.problem = message.err.Error()
			return wizard.refocused()
		}
		held := map[string]bool{}
		for _, row := range library {
			held[row.Name] = true
		}
		wizard.preview = message.preview
		wizard.items = nil
		for _, item := range append(append([]gitimport.ImportableDto{}, message.preview.Skills...), message.preview.Commands...) {
			wizard.items = append(wizard.items, importItemVo{item: item, inLibrary: held[item.Name], chosen: !held[item.Name]})
		}
		wizard.step = stepSkills
		wizard.cursor = 0
		if len(wizard.items) == 0 {
			wizard.problem = "This repository has no skills or slash commands to import"
			return wizard.refocused()
		}
	case importPlannedMsg:
		if message.err != nil {
			wizard.problem = message.err.Error()
			wizard.step = stepAssistants
			return wizard
		}
		wizard.plan = message.report
	}
	return wizard
}

func (wizard importModel) refocused() importModel {
	wizard.step = stepRepository
	wizard.input.Focus()
	return wizard
}

func (wizard importModel) request() gitimport.ImportRequest {
	request := gitimport.ImportRequest{Preview: wizard.preview}
	for _, item := range wizard.items {
		if item.chosen {
			request.Names = append(request.Names, item.item.Name)
		}
	}
	for _, choice := range wizard.assistants {
		if choice.chosen {
			request.Assistants = append(request.Assistants, choice.assistant.Key)
		}
	}
	return request
}

func (wizard importModel) view(width int, spinner string, shortPath func(string) string) string {
	steps := []string{}
	for index, name := range stepNames {
		switch {
		case importStep(index) < wizard.step:
			steps = append(steps, toneStyles[toneSuccess].Render("✓ "+name))
		case importStep(index) == wizard.step:
			steps = append(steps, titleStyle.Render("● "+name))
		default:
			steps = append(steps, faintStyle.Render("○ "+name))
		}
	}
	lines := []string{titleStyle.Render("Import from a repository"), "", strings.Join(steps, faintStyle.Render(" ── ")), ""}
	var keys [][2]string
	switch wizard.step {
	case stepRepository:
		lines = append(lines, wizard.input.View(), "", mutedStyle.Render("owner/repo, a GitHub address, or any git address such as file:///path"))
		keys = [][2]string{{"enter", "download"}, {"esc", "close"}}
	case stepSkills:
		lines = append(lines, wizard.skillLines(width)...)
		keys = [][2]string{{"space", "choose"}, {"a", "all"}, {"n", "none"}, {"enter", "next"}, {"esc", "back"}}
	case stepAssistants:
		lines = append(lines, "Link the imported skills to:", "")
		for index, choice := range wizard.assistants {
			lines = append(lines, wizard.pointer(index)+checkbox(choice.chosen)+" "+choice.assistant.DisplayName)
		}
		lines = append(lines, "", mutedStyle.Render("Choose none to keep them in the hub only; link them later with space."))
		keys = [][2]string{{"space", "choose"}, {"enter", "review"}, {"esc", "back"}}
	default:
		lines = append(lines, wizard.planLines(width, shortPath)...)
		keys = [][2]string{{"enter", "import"}, {"esc", "back"}}
	}
	if wizard.waiting != "" {
		lines = append(lines, "", spinner+" "+toneStyles[toneInfo].Render(wizard.waiting))
		keys = [][2]string{{"esc", "close"}}
	}
	if wizard.problem != "" {
		lines = append(lines, "", toneStyles[toneError].Render(lipgloss.NewStyle().Width(width).Render("✗ "+wizard.problem)))
	}
	hint := []string{}
	for _, key := range keys {
		hint = append(hint, keyStyle.Render(key[0])+" "+mutedStyle.Render(key[1]))
	}
	return strings.Join(append(lines, "", strings.Join(hint, "  ")), "\n")
}

func (wizard importModel) skillLines(width int) []string {
	chosen := len(wizard.request().Names)
	heading := strongStyle.Render(wizard.preview.Repository)
	if wizard.preview.Ref != "" {
		heading += mutedStyle.Render(" @ " + wizard.preview.Ref)
	}
	count := mutedStyle.Render(fmt.Sprintf("%d of %d chosen", chosen, len(wizard.items)))
	lines := []string{heading + strings.Repeat(" ", max(width-lipgloss.Width(heading)-lipgloss.Width(count), 1)) + count, ""}
	first := min(max(wizard.cursor-visibleChoices/2, 0), max(len(wizard.items)-visibleChoices, 0))
	if first > 0 {
		lines = append(lines, mutedStyle.Render(fmt.Sprintf("  ↑ %d more", first)))
	}
	for index := first; index < min(first+visibleChoices, len(wizard.items)); index++ {
		item := wizard.items[index]
		note := ""
		switch {
		case item.inLibrary:
			note = warnStyle.Render("already in the hub")
		case item.item.Command:
			note = mutedStyle.Render("slash command → generated skill")
		}
		nameWidth := max(width-6-noteWidth, 12)
		lines = append(lines, wizard.pointer(index)+checkbox(item.chosen)+" "+fit(item.item.Name, nameWidth)+ansi.Truncate(note, width-6-nameWidth, "…"))
	}
	if last := first + visibleChoices; last < len(wizard.items) {
		lines = append(lines, mutedStyle.Render(fmt.Sprintf("  ↓ %d more", len(wizard.items)-last)))
	}
	if len(wizard.preview.Excluded) > 0 {
		lines = append(lines, "", mutedStyle.Render("Not included: "+strings.Join(wizard.preview.Excluded, ", ")))
	}
	return lines
}

func (wizard importModel) planLines(width int, shortPath func(string) string) []string {
	if wizard.waiting != "" {
		return []string{mutedStyle.Render("Working out what would change…")}
	}
	lines := []string{"Importing will:", ""}
	for index, change := range wizard.plan.Changes {
		if index == visibleChanges {
			lines = append(lines, mutedStyle.Render(fmt.Sprintf("  … and %d more changes", len(wizard.plan.Changes)-visibleChanges)))
			break
		}
		lines = append(lines, mutedStyle.Render("• ")+ansi.Truncate(shortPath(change), width-2, "…"))
	}
	for _, skipped := range wizard.plan.Skipped {
		lines = append(lines, warnStyle.Render(ansi.Truncate("! "+skipped.Subject+": "+shortPath(skipped.Reason), width, "…")))
	}
	if len(wizard.plan.Changes) == 0 {
		lines = append(lines, mutedStyle.Render("Nothing would change."))
	}
	if len(wizard.request().Assistants) == 0 {
		lines = append(lines, "", mutedStyle.Render("No assistant gets them yet; they stay in the hub."))
	}
	return lines
}

func (wizard importModel) pointer(index int) string {
	if index == wizard.cursor {
		return titleStyle.Render("▸ ")
	}
	return "  "
}

func checkbox(chosen bool) string {
	if chosen {
		return toneStyles[toneSuccess].Render("[x]")
	}
	return faintStyle.Render("[ ]")
}
