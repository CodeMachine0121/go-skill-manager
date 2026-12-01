package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/go-skill-manager/internal/inventory"
)

// Column widths. A cell holds one assistant's chip under that assistant's tile; narrow terminals get narrow cells.
const (
	storedWidth     = 17
	wideCellWidth   = 14
	narrowCellWidth = 8
	narrowScreen    = 84
	minimumName     = 12
	maximumName     = 32
	tileHeight      = 4
	// chromeHeight is every line that is not a skill row: title, gap, tiles, gap, status and keys.
	chromeHeight = 2 + tileHeight + 1 + 2
)

// View draws the overview; an open card floats in the middle of it, with the overview drawn faint behind.
func (model Model) View() string {
	screen := model.screen()
	var content string
	width := model.cardWidth()
	switch {
	case model.help:
		content = model.helpView(model.cardWidth() - 4)
	case model.dialog.open:
		content = model.dialog.view(model.cardWidth() - 4)
	case model.wizard.open:
		content = model.wizard.view(model.cardWidth()-4, model.spinner.View(), model.shortPath)
	case model.updater.open:
		content = model.updater.view(model.cardWidth()-4, model.spinner.View(), model.checks)
	case model.plugins.open:
		width = model.wideCardWidth()
		content = model.plugins.view(width-4, model.overview.Assistants, model.status, model.checks, model.shortPath)
	default:
		return screen
	}
	card := strings.Split(cardStyle.Width(width).Render(content), "\n")
	cardWidth := lipgloss.Width(card[0])
	lines := strings.Split(screen, "\n")
	left := max((model.width-cardWidth)/2, 0)
	top := max((len(lines)-len(card))/2, 0)
	for index, line := range lines {
		plain := ansi.Strip(line)
		if index < top || index >= top+len(card) {
			lines[index] = faintStyle.Render(plain)
			continue
		}
		before := ansi.Truncate(plain, left, "")
		before += strings.Repeat(" ", left-ansi.StringWidth(before))
		lines[index] = faintStyle.Render(before) + card[index-top] + faintStyle.Render(ansi.TruncateLeft(plain, left+cardWidth, ""))
	}
	for index := len(lines) - top; index < len(card); index++ {
		lines = append(lines, strings.Repeat(" ", left)+card[index])
	}
	return strings.Join(lines, "\n")
}

func (model Model) screen() string {
	lines := []string{model.titleBar(), ""}
	lines = append(lines, model.tiles()...)
	for len(lines) < 2+tileHeight {
		lines = append(lines, "")
	}
	lines = append(lines, model.body()...)
	lines = append(lines, "", model.statusLine(), model.keyLine())
	return strings.Join(lines, "\n")
}

func (model Model) titleBar() string {
	library := model.dependencies.LibraryDirectory
	if library == "" {
		library = "~/.skills"
	}
	left := titleStyle.Render(" ◆ skillmgr ") + " " + mutedStyle.Render(model.shortPath(library))
	if !model.loaded {
		return left
	}
	issues := 0
	for _, row := range model.overview.Library {
		if (rowVo{inLibrary: true, row: row}).needsAttention() {
			issues++
		}
	}
	badge := func(text string, foreground, background lipgloss.AdaptiveColor) string {
		return lipgloss.NewStyle().Foreground(foreground).Background(background).Bold(true).Padding(0, 1).Render(text)
	}
	badges := []string{badge(fmt.Sprintf("%d in hub", len(model.overview.Library)), colorOK, colorOKSoft)}
	if len(model.overview.Unmanaged) > 0 {
		badges = append(badges, badge(fmt.Sprintf("%d not in hub", len(model.overview.Unmanaged)), colorInfo, colorInfoSoft))
	}
	if issues > 0 {
		badges = append(badges, badge(fmt.Sprintf("%d need attention", issues), colorWarn, colorWarnSoft))
	}
	right := strings.Join(badges, " ") + " "
	gap := model.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		return left
	}
	return left + strings.Repeat(" ", gap) + right
}

// tiles draws one card per assistant, lined up over that assistant's column, with how many hub skills it has.
func (model Model) tiles() []string {
	if len(model.overview.Assistants) == 0 {
		return nil
	}
	cell := model.cellWidth()
	tile := cell - 1
	indent := strings.Repeat(" ", 1+model.nameWidth()+storedWidth)
	lines := []string{indent, indent, indent, indent}
	for index, column := range model.overview.Assistants {
		hue, known := assistantColors[column.Key]
		if !known {
			hue = colorAccent
		}
		background, foreground := colorSurface, hue
		if index == model.column {
			background, foreground = hue, colorOnColor
		}
		edge := lipgloss.NewStyle().Foreground(background)
		face := lipgloss.NewStyle().Background(background).Foreground(foreground).Bold(true).Width(tile)
		linked := 0
		for _, row := range model.overview.Library {
			if row.States[column.Key] == inventory.StateAvailable {
				linked++
			}
		}
		name, count := column.DisplayName, fmt.Sprintf("%d/%d", linked, len(model.overview.Library))
		if cell == narrowCellWidth {
			name = string(column.Key)
		}
		meter := ""
		if room := tile - len(count) - 3; room >= 3 {
			filled := 0
			if len(model.overview.Library) > 0 {
				filled = (linked*room + len(model.overview.Library)/2) / len(model.overview.Library)
			}
			meter = " " + strings.Repeat("█", filled) + strings.Repeat("░", room-filled)
		}
		lines[0] += edge.Render(strings.Repeat("▄", tile)) + " "
		lines[1] += face.Render(" "+ansi.Truncate(name, tile-1, "…")) + " "
		lines[2] += face.Render(" "+count+meter) + " "
		lines[3] += edge.Render(strings.Repeat("▀", tile)) + " "
	}
	return lines
}

// body draws the rows that fit, scrolled so the selected one shows, with its details opened beneath it.
func (model Model) body() []string {
	capacity := model.bodyHeight()
	lines := []string{}
	rows := model.rows()
	switch {
	case !model.loaded:
	case len(model.overview.Library)+len(model.overview.Unmanaged) == 0:
		lines = append(lines, strings.Split(lipgloss.NewStyle().Width(model.width-4).Render(inventory.EmptyLibraryMessage), "\n")...)
		for index := range lines {
			lines[index] = "  " + lines[index]
		}
	case len(rows) == 0:
		lines = append(lines, mutedStyle.Render("  No skill matches; press esc to show every skill."))
	default:
		if model.offset > 0 {
			lines = append(lines, mutedStyle.Render(fmt.Sprintf("  ↑ %d more", model.offset)))
		}
		last := model.offset
		for last+1 < len(rows) && model.linesThrough(rows, model.offset, last+1) <= capacity {
			last++
		}
		for index := model.offset; index <= last; index++ {
			lines = append(lines, model.sectionHeading(rows, index)...)
			lines = append(lines, model.rowView(rows[index], index == model.cursor)...)
		}
		if last < len(rows)-1 {
			lines = append(lines, mutedStyle.Render(fmt.Sprintf("  ↓ %d more", len(rows)-1-last)))
		}
	}
	for len(lines) < capacity {
		lines = append(lines, "")
	}
	return lines[:capacity]
}

// sectionHeading names the section a row starts: the first row drawn always carries one.
func (model Model) sectionHeading(rows []rowVo, index int) []string {
	if index != model.offset && rows[index].inLibrary == rows[index-1].inLibrary {
		return nil
	}
	count := 0
	for _, row := range rows {
		if row.inLibrary == rows[index].inLibrary {
			count++
		}
	}
	heading := []string{}
	if index != model.offset {
		heading = append(heading, "")
	}
	if rows[index].inLibrary {
		return append(heading, sectionStyle.Render(fmt.Sprintf(" IN HUB · %d", count)))
	}
	return append(heading, sectionStyle.Render(fmt.Sprintf(" NOT IN HUB · %d", count))+mutedStyle.Render("   enter adopts one into the hub"))
}

// rowView draws one skill: its name, where its content is stored and a chip per assistant; the selected skill also
// opens its details.
func (model Model) rowView(row rowVo, selected bool) []string {
	base := lipgloss.NewStyle()
	marker := " "
	if selected {
		base = base.Background(colorRaised)
		marker = "▌"
	}
	edge := lipgloss.NewStyle().Foreground(colorAccent).Inherit(base)
	nameStyle := lipgloss.NewStyle().Foreground(colorText).Inherit(base)
	if selected {
		nameStyle = nameStyle.Bold(true)
	}
	stored, storedStyle := "■ library", lipgloss.NewStyle().Foreground(colorOK).Inherit(base)
	switch row.row.Storage {
	case inventory.StorageOutside:
		stored, storedStyle = "□ "+model.shortPath(row.row.Path), lipgloss.NewStyle().Foreground(colorInfo).Inherit(base)
	case inventory.StorageAssistant:
		stored, storedStyle = "● assistant", lipgloss.NewStyle().Foreground(colorWarn).Inherit(base)
		if len(row.row.StoredBy) > 0 {
			stored = "● " + row.row.StoredBy[0].DisplayName()
			storedStyle = lipgloss.NewStyle().Foreground(assistantColors[row.row.StoredBy[0]]).Inherit(base)
		}
		if len(row.row.StoredBy) > 1 {
			stored += fmt.Sprintf(" +%d", len(row.row.StoredBy)-1)
		}
	}
	line := edge.Render(marker) + nameStyle.Render(fit(row.row.Name, model.nameWidth())) + storedStyle.Render(fit(stored, storedWidth))
	for index, column := range model.overview.Assistants {
		line += model.chip(row.row.States[column.Key], selected && index == model.column, base)
	}
	lines := []string{model.fill(line, base)}
	if !selected {
		return lines
	}
	about := "  " + model.shortPath(row.row.Path)
	if row.row.Kind != "" {
		about = "  " + row.row.Kind + " · " + model.shortPath(row.row.Path)
	}
	about = fit(about, model.nameWidth()+storedWidth)
	hints := fit("  "+row.row.Description, model.nameWidth()+storedWidth)
	if row.row.Repository != "" {
		repository := strings.TrimSuffix(strings.TrimPrefix(row.row.Repository, "https://"), ".git")
		hints = fit("  from "+repository+" · "+row.row.Description, model.nameWidth()+storedWidth)
	}
	labels, actions := mutedStyle.Inherit(base).Render(about), mutedStyle.Inherit(base).Render(hints)
	for index, column := range model.overview.Assistants {
		state := row.row.States[column.Key]
		look := cellLooks[state]
		label := look.label
		if !row.inLibrary {
			label = look.outside
		}
		action := ""
		if index == model.column {
			action = row.action(state)
		}
		if model.cellWidth() == narrowCellWidth {
			label = look.short
			_, action, _ = strings.Cut(action, " ")
		}
		labels += lipgloss.NewStyle().Foreground(look.foreground).Inherit(base).Render(fit(" "+label, model.cellWidth()))
		actions += mutedStyle.Inherit(base).Italic(true).Render(fit(" "+action, model.cellWidth()))
	}
	lines = append(lines, model.fill(edge.Render(marker)+labels, base), model.fill(edge.Render(marker)+actions, base))
	for _, note := range row.row.Notes {
		lines = append(lines, model.fill(edge.Render(marker)+warnStyle.Inherit(base).Render(fit("  ! "+note, model.width-1)), base))
	}
	for _, file := range row.row.MissingFiles {
		lines = append(lines, model.fill(edge.Render(marker)+warnStyle.Inherit(base).Render(fit("  ! will not find "+file, model.width-1)), base))
	}
	return lines
}

// chip draws one state as a small coloured block centred under the assistant's tile; the highlighted cell is solid.
func (model Model) chip(state inventory.State, highlighted bool, base lipgloss.Style) string {
	look := cellLooks[state]
	style := lipgloss.NewStyle().Foreground(look.foreground).Background(look.background)
	switch {
	case highlighted:
		style = lipgloss.NewStyle().Foreground(colorOnColor).Background(look.foreground).Bold(true)
	case state == inventory.StateAbsent:
		style = lipgloss.NewStyle().Foreground(look.foreground).Inherit(base)
	}
	cell := model.cellWidth()
	left := (cell - 1 - 3) / 2
	return base.Render(strings.Repeat(" ", left)) + style.Render(" "+state.Mark()+" ") + base.Render(strings.Repeat(" ", cell-3-left))
}

// action is the hint shown under the highlighted cell: what space or enter does there.
func (row rowVo) action(state inventory.State) string {
	if !row.inLibrary {
		return "enter adopt"
	}
	switch state {
	case inventory.StateAvailable, inventory.StateBroken:
		return "space unlink"
	case inventory.StateOwn:
		return "left alone"
	case inventory.StateUnusable:
		return "can't link"
	default:
		return "space link"
	}
}

func (model Model) statusLine() string {
	var line string
	switch {
	case model.busy != "":
		line = " " + model.spinner.View() + " " + toneStyles[toneInfo].Render(model.busy)
	case model.filtering:
		line = " " + model.filter.View()
	case model.status.text != "":
		line = " " + toneStyles[model.status.tone].Render(toneMarks[model.status.tone]+" "+model.status.text)
	default:
		narrowed := []string{}
		if value := model.filter.Value(); value != "" {
			narrowed = append(narrowed, "filter “"+value+"”")
		}
		switch model.showing {
		case showingAttention:
			narrowed = append(narrowed, "only skills that need attention")
		case showingMissing:
			if len(model.overview.Assistants) > 0 {
				narrowed = append(narrowed, "only skills "+model.overview.Assistants[model.column].DisplayName+" is missing")
			}
		}
		switch updates := model.updatesAvailable(); {
		case len(narrowed) > 0:
			line = " " + toneStyles[toneInfo].Render("Showing "+strings.Join(narrowed, ", ")) + mutedStyle.Render(" · esc shows all")
		case updates == 1:
			line = " " + toneStyles[toneInfo].Render("1 update available") + mutedStyle.Render(" · press U")
		case updates > 1:
			line = " " + toneStyles[toneInfo].Render(fmt.Sprintf("%d updates available", updates)) + mutedStyle.Render(" · press U")
		}
	}
	return ansi.Truncate(line, model.width, "…")
}

// keyLine lists the keys that do something for the selected row, dropping the least useful when space runs out.
func (model Model) keyLine() string {
	keys := [][2]string{}
	if selected, ok := model.selected(); ok && len(model.overview.Assistants) > 0 {
		if selected.inLibrary {
			if action := selected.action(selected.row.States[model.overview.Assistants[model.column].Key]); strings.HasPrefix(action, "space ") {
				keys = append(keys, [2]string{"space", strings.TrimPrefix(action, "space ")})
			}
			keys = append(keys, [2]string{"a", "link all"}, [2]string{"u", "unlink all"}, [2]string{"d", "remove"})
		} else {
			keys = append(keys, [2]string{"enter", "adopt"})
		}
	}
	keys = append(keys, [2]string{"←→", "assistant"}, [2]string{"/", "filter"}, [2]string{"g", "import"},
		[2]string{"p", "plugins"}, [2]string{"?", "help"}, [2]string{"f", "show"}, [2]string{"q", "quit"})
	line := ""
	for _, key := range keys {
		next := " " + keyStyle.Render(key[0]) + " " + mutedStyle.Render(key[1])
		if lipgloss.Width(line+next) > model.width {
			break
		}
		line += next
	}
	return line
}

func (model Model) helpView(width int) string {
	type group struct {
		title string
		keys  [][2]string
	}
	groups := []group{
		{"MOVE", [][2]string{{"↑↓ j k", "choose a skill"}, {"←→ h l tab", "choose an assistant"}, {"pgup pgdn", "page up or down"}, {"home end", "first or last skill"}}},
		{"LINK", [][2]string{{"space", "link or unlink a cell"}, {"a", "link everywhere"}, {"u", "unlink everywhere (asks)"}}},
		{"HUB", [][2]string{{"enter", "adopt into hub (asks)"}, {"d", "remove from hub (asks)"}, {"g", "import from a repository"}, {"U", "update plugins and repos"}, {"p", "plugins, as a whole"}}},
		{"VIEW", [][2]string{{"/", "filter by name"}, {"f", "cycle what is shown"}, {"esc", "show every skill"}, {"r", "refresh"}, {"?", "these keys"}, {"q", "quit"}}},
	}
	column := width / 2
	render := func(entry group) []string {
		lines := []string{sectionStyle.Render(entry.title)}
		for _, key := range entry.keys {
			lines = append(lines, strongStyle.Render(fit(key[0], 11))+mutedStyle.Render(fit(key[1], column-11)))
		}
		return lines
	}
	lines := []string{titleStyle.Render("Keys"), ""}
	for pair := 0; pair < len(groups); pair += 2 {
		left, right := render(groups[pair]), render(groups[pair+1])
		for index := range max(len(left), len(right)) {
			line := strings.Repeat(" ", column)
			if index < len(left) {
				line = left[index] + strings.Repeat(" ", max(column-lipgloss.Width(left[index]), 0))
			}
			if index < len(right) {
				line += right[index]
			}
			lines = append(lines, line)
		}
		lines = append(lines, "")
	}
	legend := []string{}
	for _, state := range []inventory.State{inventory.StateAvailable, inventory.StateOwn, inventory.StateUnusable, inventory.StateBroken, inventory.StateAbsent} {
		look := cellLooks[state]
		legend = append(legend, lipgloss.NewStyle().Foreground(look.foreground).Background(look.background).Render(" "+state.Mark()+" ")+" "+mutedStyle.Render(look.label))
	}
	lines = append(lines, strings.Join(legend[:3], "   "), strings.Join(legend[3:], "   "), "", faintStyle.Render("Press any key to close"))
	return strings.Join(lines, "\n")
}

// follow scrolls just enough for the selected row and its details to be on screen.
func (model Model) follow() Model {
	rows := model.rows()
	model.cursor = max(min(model.cursor, len(rows)-1), 0)
	model.offset = min(model.offset, model.cursor)
	for model.offset < model.cursor && model.linesThrough(rows, model.offset, model.cursor) > model.bodyHeight() {
		model.offset++
	}
	return model
}

// linesThrough counts the lines needed to draw rows from first to last, with headings and scroll markers.
func (model Model) linesThrough(rows []rowVo, first, last int) int {
	count := 0
	if first > 0 {
		count++
	}
	if last < len(rows)-1 {
		count++
	}
	for index := first; index <= last; index++ {
		count += len(model.sectionHeading(rows, index)) + 1
		if index == model.cursor {
			count += 2 + len(rows[index].row.Notes) + len(rows[index].row.MissingFiles)
		}
	}
	return count
}

func (model Model) bodyHeight() int {
	return max(model.height-chromeHeight, 3)
}

func (model Model) cellWidth() int {
	if model.width < narrowScreen {
		return narrowCellWidth
	}
	return wideCellWidth
}

func (model Model) nameWidth() int {
	return min(max(model.width-1-storedWidth-len(model.overview.Assistants)*model.cellWidth(), minimumName), maximumName)
}

func (model Model) cardWidth() int {
	return max(min(model.width-6, 76), 30)
}

// wideCardWidth is the width of a card that holds a table, such as the plugin card.
func (model Model) wideCardWidth() int {
	return max(min(model.width-6, 96), 30)
}

// fill pads a line to the screen's width in the row's background.
func (model Model) fill(line string, base lipgloss.Style) string {
	if gap := model.width - lipgloss.Width(line); gap > 0 {
		return line + base.Render(strings.Repeat(" ", gap))
	}
	return line
}

// fit cuts text to width, ending in … when cut, and pads it to exactly width.
func fit(text string, width int) string {
	text = ansi.Truncate(text, width-1, "…")
	return text + strings.Repeat(" ", max(width-ansi.StringWidth(text), 0))
}
