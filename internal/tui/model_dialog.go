package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
)

// dialogModel is a card that asks before a change is made: it shows the plan, or offers choices.
type dialogModel struct {
	open    bool
	title   string
	lines   []string
	skipped []string
	choices []string
	choice  int
	// confirm runs on y or enter, with the screen as it is then and the chosen line.
	confirm func(current Model, choice int) (Model, tea.Cmd)
}

// newPlanDialog shows what a previewed change would do.
func newPlanDialog(title string, report hub.ChangeReportDto, shortPath func(string) string) dialogModel {
	dialog := dialogModel{open: true, title: title}
	for _, change := range report.Changes {
		dialog.lines = append(dialog.lines, shortPath(change))
	}
	for _, skipped := range report.Skipped {
		dialog.skipped = append(dialog.skipped, shortPath(skipped.Subject+": "+skipped.Reason))
	}
	if len(dialog.lines) == 0 {
		dialog.lines = []string{"Nothing would change."}
	}
	return dialog
}

func (dialog dialogModel) view(width int) string {
	wrap := lipgloss.NewStyle().Width(width - 4)
	lines := []string{titleStyle.Render(dialog.title), ""}
	bullet := "• "
	if len(dialog.choices) > 0 {
		bullet = ""
	}
	for _, line := range dialog.lines {
		lines = append(lines, mutedStyle.Render(bullet)+wrap.Render(line))
	}
	for _, skipped := range dialog.skipped {
		lines = append(lines, warnStyle.Render("! ")+warnStyle.Render(wrap.Render(skipped)))
	}
	if len(dialog.choices) > 0 {
		lines = append(lines, "")
		for index, choice := range dialog.choices {
			if index == dialog.choice {
				lines = append(lines, titleStyle.Render("▸ "+fit(choice, width-2)))
			} else {
				lines = append(lines, "  "+fit(choice, width-2))
			}
		}
	}
	keys := [][2]string{{"y", "go ahead"}, {"esc", "cancel"}}
	if len(dialog.choices) > 0 {
		keys = [][2]string{{"↑↓", "choose"}, {"enter", "select"}, {"esc", "cancel"}}
	}
	hint := []string{}
	for _, key := range keys {
		hint = append(hint, keyStyle.Render(key[0])+" "+mutedStyle.Render(key[1]))
	}
	return strings.Join(append(lines, "", strings.Join(hint, "  ")), "\n")
}
