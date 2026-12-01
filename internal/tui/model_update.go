package tui

import (
	"context"
	"fmt"
	"maps"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/go-skill-manager/internal/gitimport"
)

// updateModel is the update card: tick update sources, see what would change, keep or replace edited skills,
// confirm.
type updateModel struct {
	open    bool
	choices []sourceChoiceVo
	// changes is set once the developer continues from the list: what updating the ticked sources would do.
	changes *updateChangesVo
	cursor  int
	// waiting names what the card waits for; problem is the last thing that went wrong; differences lists the
	// files an edited skill differs in, when asked.
	waiting     string
	problem     string
	differences string
	// apply is set once the update is confirmed; the screen runs it.
	apply func() (gitimport.RefreshReportDto, error)
}

type sourceChoiceVo struct {
	source gitimport.UpdateSourceDto
	chosen bool
}

type updateChangesVo struct {
	sources []string
	notices []string
	items   []updateItemVo
}

type updateItemVo struct {
	item      gitimport.RefreshItemDto
	overwrite bool
	// skip leaves out a skill new in its plugin.
	skip bool
}

// newUpdateModel opens the update card with the sources that have an update ticked, or only the source only when
// it is given.
func newUpdateModel(sources []gitimport.UpdateSourceDto, checks map[string]gitimport.SourceCheckDto, only string) updateModel {
	choices := []sourceChoiceVo{}
	for _, source := range sources {
		chosen := checks[source.Key].Mark == gitimport.MarkUpdateAvailable
		if only != "" {
			chosen = source.Key == only
		}
		choices = append(choices, sourceChoiceVo{source: source, chosen: chosen})
	}
	return updateModel{open: true, choices: choices}
}

// press moves the card along; Esc steps back from the changes, and from the list closes the card.
func (card updateModel) press(ctx context.Context, key tea.KeyMsg, useCase *gitimport.GitImportUseCase,
	checks map[string]gitimport.SourceCheckDto) (updateModel, tea.Cmd) {
	if card.waiting != "" {
		if key.Type == tea.KeyEsc {
			card.open = false
		}
		return card, nil
	}
	card.problem, card.differences = "", ""
	if card.changes != nil {
		return card.decide(ctx, key, useCase), nil
	}
	switch key.String() {
	case "esc":
		card.open = false
	case "up", "k":
		card.cursor = max(card.cursor-1, 0)
	case "down", "j":
		card.cursor = min(card.cursor+1, max(len(card.choices)-1, 0))
	case " ":
		if card.cursor < len(card.choices) && checks[card.choices[card.cursor].source.Key].Mark != gitimport.MarkNoLongerListed {
			card.choices[card.cursor].chosen = !card.choices[card.cursor].chosen
		}
	case "a", "n":
		for index, choice := range card.choices {
			card.choices[index].chosen = key.String() == "a" && checks[choice.source.Key].Mark != gitimport.MarkNoLongerListed
		}
	case "enter":
		sources := card.chosen()
		if len(sources) == 0 {
			card.problem = "Choose at least one"
			return card, nil
		}
		card.waiting = "Checking what would change…"
		return card, func() tea.Msg {
			report, err := useCase.PreviewUpdate(ctx, sources)
			return updatePreviewMsg{sources: sources, report: report, err: err}
		}
	}
	return card, nil
}

// decide handles keys while the changes are shown: tick edited skills, list their differences, confirm or go back.
func (card updateModel) decide(ctx context.Context, key tea.KeyMsg, useCase *gitimport.GitImportUseCase) updateModel {
	items := card.changes.items
	switch key.String() {
	case "esc":
		card.changes = nil
		card.cursor = 0
	case "up", "k":
		card.cursor = max(card.cursor-1, 0)
	case "down", "j":
		card.cursor = min(card.cursor+1, max(len(items)-1, 0))
	case " ":
		if card.cursor < len(items) && items[card.cursor].item.Status == gitimport.StatusConflict {
			items[card.cursor].overwrite = !items[card.cursor].overwrite
		}
		if card.cursor < len(items) && items[card.cursor].item.Status == gitimport.StatusAdded {
			items[card.cursor].skip = !items[card.cursor].skip
		}
	case "d":
		if card.cursor < len(items) && items[card.cursor].item.Status == gitimport.StatusConflict {
			card.differences = "Files that differ: " + strings.Join(items[card.cursor].item.ChangedFiles, ", ")
		}
	case "enter", "y":
		request := gitimport.RefreshRequest{Sources: card.changes.sources, Policy: gitimport.PolicyKeep}
		for _, item := range items {
			if item.overwrite {
				request.Overwrite = append(request.Overwrite, item.item.Skill)
			}
			if item.skip {
				request.Skip = append(request.Skip, item.item.Skill)
			}
		}
		card.apply = func() (gitimport.RefreshReportDto, error) { return useCase.Refresh(ctx, request) }
	}
	return card
}

// receive takes in the changes worked out for the ticked sources.
func (card updateModel) receive(message updatePreviewMsg) updateModel {
	if !card.open {
		return card
	}
	card.waiting = ""
	if message.err != nil {
		card.problem = message.err.Error()
		return card
	}
	changes := &updateChangesVo{sources: message.sources, notices: message.report.Notices}
	for _, item := range message.report.Items {
		changes.items = append(changes.items, updateItemVo{item: item})
	}
	card.changes = changes
	card.cursor = 0
	return card
}

func (card updateModel) chosen() []string {
	sources := []string{}
	for _, choice := range card.choices {
		if choice.chosen {
			sources = append(sources, choice.source.Key)
		}
	}
	return sources
}

func (card updateModel) view(width int, spinner string, checks map[string]gitimport.SourceCheckDto) string {
	lines := []string{titleStyle.Render("Update plugins"), ""}
	keys := [][2]string{{"space", "choose"}, {"a", "all"}, {"n", "none"}, {"enter", "show changes"}, {"esc", "close"}}
	if card.changes != nil {
		lines = append(lines, card.changeLines(width)...)
		keys = [][2]string{{"space", "replace an edited skill or leave out a new one"}, {"d", "differences"}, {"enter", "update"}, {"esc", "back"}}
	} else {
		lines = append(lines, card.sourceLines(width, checks)...)
	}
	if card.waiting != "" {
		lines = append(lines, "", spinner+" "+toneStyles[toneInfo].Render(card.waiting))
		keys = [][2]string{{"esc", "close"}}
	}
	if card.differences != "" {
		lines = append(lines, "", mutedStyle.Render(card.differences))
	}
	if card.problem != "" {
		lines = append(lines, "", toneStyles[toneError].Render(lipgloss.NewStyle().Width(width).Render("✗ "+card.problem)))
	}
	hint := []string{}
	for _, key := range keys {
		hint = append(hint, keyStyle.Render(key[0])+" "+mutedStyle.Render(key[1]))
	}
	return strings.Join(append(lines, "", strings.Join(hint, "  ")), "\n")
}

func (card updateModel) sourceLines(width int, checks map[string]gitimport.SourceCheckDto) []string {
	lines := []string{}
	for index, choice := range card.choices {
		check, checked := checks[choice.source.Key]
		about := fmt.Sprintf("%d skills", len(choice.source.Skills))
		if choice.source.From != "" {
			about += " · " + choice.source.From
		}
		mark := mutedStyle.Render("checking…")
		box := checkbox(choice.chosen)
		reason := ""
		if checked {
			text := string(check.Mark)
			if check.Reason != "" && check.Mark == gitimport.MarkUpdateAvailable {
				text += " (" + strings.TrimPrefix(check.Reason, choice.source.Name+" ") + ")"
			}
			switch check.Mark {
			case gitimport.MarkUpdateAvailable:
				mark = toneStyles[toneInfo].Render(text)
			case gitimport.MarkUpToDate:
				mark = toneStyles[toneSuccess].Render(text)
			case gitimport.MarkNoLongerListed:
				mark, box = faintStyle.Render(text), faintStyle.Render("[-]")
			default:
				mark, reason = warnStyle.Render(text), check.Reason
			}
		}
		lines = append(lines,
			ansi.Truncate(card.pointer(index)+box+" "+fit(choice.source.Name, 24)+mark, width, "…"),
			ansi.Truncate("      "+mutedStyle.Render(about), width, "…"))
		if reason != "" {
			lines = append(lines, warnStyle.Render(lipgloss.NewStyle().Width(width).PaddingLeft(6).Render(reason)))
		}
	}
	return lines
}

func (card updateModel) changeLines(width int) []string {
	lines := []string{"Updating will:", ""}
	for _, notice := range card.changes.notices {
		lines = append(lines, toneStyles[toneInfo].Render(notice))
	}
	changing := false
	for index, change := range card.changes.items {
		box := "   "
		var text string
		label := change.item.Skill
		if change.item.Shared {
			label = "shared files of " + label
		}
		switch change.item.Status {
		case gitimport.StatusUpdated:
			text, changing = toneStyles[toneSuccess].Render("will be updated"), true
			if change.item.Shared {
				text = toneStyles[toneSuccess].Render("will be updated: " + strings.Join(change.item.ChangedFiles, ", "))
			}
		case gitimport.StatusAdded:
			box, changing = checkbox(!change.skip), true
			text = toneStyles[toneSuccess].Render("new · will be added")
			if change.skip {
				text = mutedStyle.Render("new · left out")
			}
		case gitimport.StatusConflict:
			box, changing = checkbox(change.overwrite), true
			text = warnStyle.Render("you edited it · kept")
			if change.overwrite {
				text = warnStyle.Render("you edited it · will be replaced")
			}
		case gitimport.StatusUpToDate:
			text = mutedStyle.Render("up to date")
		default:
			text = mutedStyle.Render(change.item.Message)
		}
		lines = append(lines, ansi.Truncate(card.pointer(index)+box+" "+fit(label, 28)+text, width, "…"))
	}
	if !changing {
		lines = append(lines, "", mutedStyle.Render("Nothing would change"))
	}
	return lines
}

func (card updateModel) pointer(index int) string {
	if index == card.cursor {
		return titleStyle.Render("▸ ")
	}
	return "  "
}

// listSources reads the library's update sources; it downloads nothing.
func (model Model) listSources() tea.Msg {
	sources, err := model.dependencies.GitImport.UpdateSources(model.ctx)
	return sourcesMsg{sources: sources, err: err}
}

// receiveSources keeps the update sources and checks the ones not checked yet, one at a time.
func (model Model) receiveSources(message sourcesMsg) (Model, tea.Cmd) {
	if message.err != nil {
		return model, nil
	}
	model.sources = message.sources
	return model.checkNext()
}

// checkNext starts the update check of the next unchecked source, unless one is already running.
func (model Model) checkNext() (Model, tea.Cmd) {
	if model.checking != "" {
		return model, nil
	}
	for _, source := range model.sources {
		if _, done := model.checks[source.Key]; done {
			continue
		}
		model.checking = source.Key
		return model, model.checkSource(source.Key)
	}
	return model, nil
}

// checkSource checks one update source in the background; a check that fails marks it unreachable.
func (model Model) checkSource(key string) tea.Cmd {
	round := model.checkRound
	return func() tea.Msg {
		check, err := model.dependencies.GitImport.CheckSource(model.ctx, key)
		if err != nil {
			check = gitimport.SourceCheckDto{Mark: gitimport.MarkUnreachable, Reason: err.Error()}
		}
		return sourceCheckedMsg{key: key, check: check, round: round}
	}
}

// receiveCheck records one source's update check and moves on to the next.
func (model Model) receiveCheck(message sourceCheckedMsg) (tea.Model, tea.Cmd) {
	if message.round != model.checkRound {
		return model, nil
	}
	if model.checking == message.key {
		model.checking = ""
	}
	checks := maps.Clone(model.checks)
	if checks == nil {
		checks = map[string]gitimport.SourceCheckDto{}
	}
	checks[message.key] = message.check
	model.checks = checks
	if awaiting := model.plugins.awaiting; awaiting != nil && awaiting.UpdateSource == message.key {
		model.plugins.awaiting = nil
		decided, command := model.decideUpdate(*awaiting)
		next, more := decided.(Model).checkNext()
		return next, tea.Batch(command, more)
	}
	return model.checkNext()
}

// updatesAvailable counts the sources whose update check found something to update.
func (model Model) updatesAvailable() int {
	count := 0
	for _, source := range model.sources {
		if model.checks[source.Key].Mark == gitimport.MarkUpdateAvailable {
			count++
		}
	}
	return count
}

// openUpdates opens the update card, or says there is nothing to update.
func (model Model) openUpdates() (tea.Model, tea.Cmd) {
	if len(model.sources) == 0 {
		model.status = statusVo{text: "Nothing imported from a repository to update", tone: toneInfo}
		return model, nil
	}
	model.updater = newUpdateModel(model.sources, model.checks, "")
	return model, nil
}

func (model Model) driveUpdater(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	card, command := model.updater.press(model.ctx, key, model.dependencies.GitImport, model.checks)
	switch {
	case card.apply != nil:
		model.updater = updateModel{}
		apply, sources := card.apply, card.changes.sources
		return model.start("Updating…", func() tea.Msg {
			report, err := apply()
			return updatedMsg{sources: sources, report: report, err: err}
		})
	case !card.open:
		model.updater = updateModel{}
		model.status = statusVo{text: "Update cancelled; nothing changed", tone: toneInfo}
		return model, nil
	}
	model.updater = card
	if card.waiting != "" {
		return model, tea.Batch(command, model.spinner.Tick)
	}
	return model, command
}

// receiveUpdate reports an applied update, reloads the overview and checks the updated sources again.
func (model Model) receiveUpdate(message updatedMsg) (tea.Model, tea.Cmd) {
	model.busy = ""
	if message.err != nil {
		model.status = statusVo{text: model.shortPath(message.err.Error()), tone: toneError}
		return model, nil
	}
	updated, added := []string{}, []string{}
	for _, item := range message.report.Items {
		switch item.Status {
		case gitimport.StatusUpdated:
			updated = append(updated, item.Skill)
		case gitimport.StatusAdded:
			added = append(added, item.Skill)
		}
	}
	model.status = statusVo{text: "Nothing changed", tone: toneInfo}
	summary := []string{}
	if len(updated) > 0 {
		summary = append(summary, "Updated: "+strings.Join(updated, ", "))
	}
	if len(added) > 0 {
		summary = append(summary, "Added: "+strings.Join(added, ", "))
	}
	if len(summary) > 0 {
		model.status = statusVo{text: strings.Join(summary, " · "), tone: toneSuccess}
	}
	checks := maps.Clone(model.checks)
	for _, key := range message.sources {
		delete(checks, key)
	}
	model.checks = checks
	return model, model.load
}
