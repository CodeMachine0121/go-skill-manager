package tui

import (
	"context"
	"errors"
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

var stepNames = []string{"Repository", "Plugins", "Skills", "Assistants", "Review"}

// importModel is the import card: name a repository, choose its skills, choose assistants, review, import.
type importModel struct {
	open    bool
	step    importStep
	input   textinput.Model
	preview gitimport.ImportPreviewDto
	bundles []bundleChoiceVo
	items   []importItemVo
	// undownloaded holds chosen plugins that could not be downloaded until the developer skips them or cancels.
	undownloaded *gitimport.ImportPreviewDto
	// held names the skills the hub already holds, as of the download.
	held       map[string]bool
	assistants []assistantChoiceVo
	cursor     int
	plan       hub.ChangeReportDto
	// waiting names what the card waits for; problem is the last thing that went wrong.
	waiting string
	problem string
	// apply is set once the import is confirmed; the screen runs it.
	apply func() (hub.ChangeReportDto, error)
	// naming asks, in folder, for another plugin folder name when the plugin's own is taken; pluginAs is the answer.
	naming   bool
	folder   textinput.Model
	pluginAs string
}

func newImportModel(columns []inventory.AssistantDto, width int) importModel {
	input := textinput.New()
	input.Cursor.SetMode(cursor.CursorStatic)
	input.Placeholder = "owner/repo or https://github.com/owner/repo"
	input.Prompt = "› "
	input.Width = width - 8
	folder := textinput.New()
	folder.Cursor.SetMode(cursor.CursorStatic)
	folder.Placeholder = "another folder name"
	folder.Prompt = "› "
	folder.Width = width - 8
	assistants := []assistantChoiceVo{}
	for _, column := range columns {
		assistants = append(assistants, assistantChoiceVo{assistant: column})
	}
	return importModel{open: true, input: input, folder: folder, assistants: assistants}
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
	if wizard.naming {
		return wizard.nameFolder(ctx, key, useCase)
	}
	if key.Type == tea.KeyEsc {
		if wizard.step == stepRepository {
			wizard.open = false
			return wizard, nil
		}
		wizard.step--
		if wizard.step == stepPlugins && len(wizard.bundles) == 0 {
			wizard.step = stepRepository
		}
		wizard.undownloaded = nil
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
		previous := wizard.preview
		return wizard, func() tea.Msg {
			// A repository downloaded earlier on this card is not imported from once another one is.
			useCase.Discard(previous)
			preview, err := useCase.Fetch(ctx, gitimport.FetchRequest{Reference: reference})
			return fetchedMsg{preview: preview, err: err}
		}
	case stepPlugins:
		return wizard.chooseBundles(ctx, key, useCase)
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

func (wizard importModel) chooseBundles(ctx context.Context, key tea.KeyMsg, useCase *gitimport.GitImportUseCase) (importModel, tea.Cmd) {
	if wizard.undownloaded != nil {
		switch key.String() {
		case "s":
			return wizard.offer(*wizard.undownloaded, wizard.held), nil
		case "c":
			wizard.open = false
		}
		return wizard, nil
	}
	switch key.String() {
	case "up", "k":
		wizard.cursor = max(wizard.cursor-1, 0)
	case "down", "j":
		wizard.cursor = min(wizard.cursor+1, max(len(wizard.bundles)-1, 0))
	case " ":
		if wizard.cursor < len(wizard.bundles) && wizard.bundles[wizard.cursor].bundle.Supported {
			wizard.bundles[wizard.cursor].chosen = !wizard.bundles[wizard.cursor].chosen
		}
	case "a", "n":
		for index := range wizard.bundles {
			wizard.bundles[index].chosen = key.String() == "a" && wizard.bundles[index].bundle.Supported
		}
	case "enter":
		chosen := []string{}
		for _, choice := range wizard.bundles {
			if choice.chosen {
				chosen = append(chosen, choice.bundle.Name)
			}
		}
		if len(chosen) == 0 {
			wizard.problem = "Choose at least one plugin"
			return wizard, nil
		}
		wizard.waiting = "Downloading " + strings.Join(chosen, ", ") + "…"
		request := gitimport.BundleChoiceRequest{Preview: wizard.preview, Bundles: chosen}
		return wizard, func() tea.Msg {
			preview, err := useCase.ChooseBundles(ctx, request)
			return bundlesChosenMsg{preview: preview, err: err}
		}
	}
	return wizard, nil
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
		return wizard.planned(ctx, useCase)
	}
	return wizard, nil
}

// nameFolder reads another plugin folder name; Enter plans the import again with it, Esc goes back.
func (wizard importModel) nameFolder(ctx context.Context, key tea.KeyMsg, useCase *gitimport.GitImportUseCase) (importModel, tea.Cmd) {
	switch key.Type {
	case tea.KeyEsc:
		wizard.naming = false
		wizard.folder.Blur()
		return wizard, nil
	case tea.KeyEnter:
		folder := strings.TrimSpace(wizard.folder.Value())
		if folder == "" {
			wizard.problem = "Type a folder name first"
			return wizard, nil
		}
		wizard.pluginAs, wizard.naming = folder, false
		wizard.folder.Blur()
		return wizard.planned(ctx, useCase)
	}
	var command tea.Cmd
	wizard.folder, command = wizard.folder.Update(key)
	return wizard, command
}

// planned asks for a preview of the import as chosen so far.
func (wizard importModel) planned(ctx context.Context, useCase *gitimport.GitImportUseCase) (importModel, tea.Cmd) {
	request := wizard.request()
	request.DryRun = true
	wizard.step = stepReview
	wizard.waiting = "Planning…"
	return wizard, func() tea.Msg {
		report, err := useCase.Import(ctx, request)
		return importPlannedMsg{report: report, err: err}
	}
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
		wizard.held = map[string]bool{}
		for _, row := range library {
			wizard.held[row.Name] = true
		}
		wizard.bundles = nil
		for _, bundle := range message.preview.Bundles {
			wizard.bundles = append(wizard.bundles, bundleChoiceVo{bundle: bundle, chosen: bundle.Supported})
		}
		if len(wizard.bundles) > 0 {
			wizard.preview = message.preview
			wizard.step = stepPlugins
			wizard.cursor = 0
			return wizard
		}
		wizard = wizard.offer(message.preview, wizard.held)
		if len(wizard.items) == 0 {
			wizard.problem = "This repository has no skills or slash commands to import"
			return wizard.refocused()
		}
	case bundlesChosenMsg:
		if message.err != nil {
			wizard.problem = message.err.Error()
			return wizard
		}
		if len(message.preview.Unreachable) > 0 {
			wizard.undownloaded = &message.preview
			return wizard
		}
		return wizard.offer(message.preview, wizard.held)
	case importPlannedMsg:
		if message.err != nil {
			wizard.problem = message.err.Error()
			wizard.step = stepAssistants
			if errors.Is(message.err, hub.ErrPluginFolderTaken) {
				wizard.naming = true
				wizard.folder.Focus()
			}
			return wizard
		}
		wizard.plan = message.report
	}
	return wizard
}

// offer lists what preview offers for choosing; skills the hub already holds start unticked.
func (wizard importModel) offer(preview gitimport.ImportPreviewDto, held map[string]bool) importModel {
	wizard.preview = preview
	wizard.undownloaded = nil
	wizard.items = nil
	for _, item := range append(append([]gitimport.ImportableDto{}, preview.Skills...), preview.Commands...) {
		wizard.items = append(wizard.items, importItemVo{item: item, inLibrary: held[item.Name], chosen: !held[item.Name]})
	}
	wizard.step = stepSkills
	wizard.cursor = 0
	return wizard
}

func (wizard importModel) refocused() importModel {
	wizard.step = stepRepository
	wizard.input.Focus()
	return wizard
}

func (wizard importModel) request() gitimport.ImportRequest {
	request := gitimport.ImportRequest{Preview: wizard.preview, PluginAs: wizard.pluginAs}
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
		if importStep(index) == stepPlugins && len(wizard.bundles) == 0 {
			continue
		}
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
	switch {
	case wizard.step == stepRepository:
		lines = append(lines, wizard.input.View(), "", mutedStyle.Render("owner/repo, a GitHub address, or any git address such as file:///path"))
		keys = [][2]string{{"enter", "download"}, {"esc", "close"}}
	case wizard.step == stepPlugins:
		lines = append(lines, wizard.pluginLines(width)...)
		keys = [][2]string{{"space", "choose"}, {"a", "all"}, {"n", "none"}, {"enter", "download"}, {"esc", "back"}}
		if wizard.undownloaded != nil {
			keys = [][2]string{{"s", "skip them"}, {"c", "cancel import"}}
		}
	case wizard.step == stepSkills:
		lines = append(lines, wizard.skillLines(width)...)
		keys = [][2]string{{"space", "choose"}, {"a", "all"}, {"n", "none"}, {"enter", "next"}, {"esc", "back"}}
	case wizard.step == stepAssistants && wizard.naming:
		lines = append(lines, "The library already uses this plugin's folder name for something else.",
			"Keep this plugin's skills in folder:", "", wizard.folder.View())
		keys = [][2]string{{"enter", "review"}, {"esc", "back"}}
	case wizard.step == stepAssistants:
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

func (wizard importModel) pluginLines(width int) []string {
	lines := []string{strongStyle.Render(wizard.preview.Repository) + mutedStyle.Render(" lists these plugins:"), ""}
	for index, choice := range wizard.bundles {
		name := fit(choice.bundle.Name, 20)
		if !choice.bundle.Supported {
			lines = append(lines, wizard.pointer(index)+faintStyle.Render("[-] "+name+ansi.Truncate(choice.bundle.Reason, max(width-28, 8), "…")))
			continue
		}
		about := choice.bundle.Place
		if choice.bundle.Description != "" {
			about = choice.bundle.Description + " · " + about
		}
		lines = append(lines, wizard.pointer(index)+checkbox(choice.chosen)+" "+name+mutedStyle.Render(ansi.Truncate(about, max(width-28, 8), "…")))
	}
	if wizard.undownloaded != nil {
		lines = append(lines, "")
		for _, problem := range wizard.undownloaded.Unreachable {
			lines = append(lines, warnStyle.Render(lipgloss.NewStyle().Width(width).Render("! "+problem.Bundle+" could not be downloaded: "+problem.Reason)))
		}
		lines = append(lines, "", "Skip them and go on, or cancel the import?")
	}
	return lines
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
	for _, problem := range wizard.preview.Unreachable {
		lines = append(lines, mutedStyle.Render(problem.Bundle+" was skipped: it could not be downloaded"))
	}
	for _, notice := range wizard.preview.Notices {
		lines = append(lines, mutedStyle.Render(notice.Reason))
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
