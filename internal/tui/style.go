package tui

import (
	"github.com/charmbracelet/lipgloss"

	"github.com/CodeMachine0121/go-skill-manager/internal/inventory"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

// The palette: every colour adapts to light and dark terminals.
var (
	colorAccent     = lipgloss.AdaptiveColor{Light: "#5B4BD6", Dark: "#A99CFF"}
	colorText       = lipgloss.AdaptiveColor{Light: "#1F2330", Dark: "#E6E8EF"}
	colorMuted      = lipgloss.AdaptiveColor{Light: "#6E7486", Dark: "#858B9D"}
	colorFaint      = lipgloss.AdaptiveColor{Light: "#B9BECB", Dark: "#4A5060"}
	colorSurface    = lipgloss.AdaptiveColor{Light: "#F0F1F6", Dark: "#1D212A"}
	colorRaised     = lipgloss.AdaptiveColor{Light: "#E3E5F3", Dark: "#2A2F3D"}
	colorOnColor    = lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#14161C"}
	colorOK         = lipgloss.AdaptiveColor{Light: "#1A7F37", Dark: "#56D364"}
	colorOKSoft     = lipgloss.AdaptiveColor{Light: "#D8F3DF", Dark: "#173322"}
	colorWarn       = lipgloss.AdaptiveColor{Light: "#9A6700", Dark: "#E3B341"}
	colorWarnSoft   = lipgloss.AdaptiveColor{Light: "#FCEFC7", Dark: "#3A2F12"}
	colorDanger     = lipgloss.AdaptiveColor{Light: "#CF222E", Dark: "#FF7B72"}
	colorDangerSoft = lipgloss.AdaptiveColor{Light: "#FFE1DE", Dark: "#3D1B1C"}
	colorInfo       = lipgloss.AdaptiveColor{Light: "#0969DA", Dark: "#79C0FF"}
	colorInfoSoft   = lipgloss.AdaptiveColor{Light: "#DCEAFE", Dark: "#132B47"}
)

// assistantColors gives each assistant its own hue, used for its tile.
var assistantColors = map[provider.Assistant]lipgloss.AdaptiveColor{
	provider.Claude:      {Light: "#B95A37", Dark: "#E39A7B"},
	provider.Codex:       {Light: "#0E7C62", Dark: "#4FD1A8"},
	provider.Antigravity: {Light: "#3563D8", Dark: "#8AAEFF"},
}

// cellLook is how one state is drawn: its chip colours and the words shown when a row is opened.
type cellLook struct {
	foreground lipgloss.AdaptiveColor
	background lipgloss.AdaptiveColor
	// label describes the state of a skill in the hub, outside a skill not in the hub, and short either one in a
	// narrow cell.
	label   string
	outside string
	short   string
}

var cellLooks = map[inventory.State]cellLook{
	inventory.StateAvailable: {foreground: colorOK, background: colorOKSoft, label: "linked", outside: "linked", short: "linked"},
	inventory.StateOwn:       {foreground: colorInfo, background: colorInfoSoft, label: "own copy", outside: "has it", short: "own"},
	inventory.StateAbsent:    {foreground: colorFaint, background: colorSurface, label: "not linked", outside: "—", short: "—"},
	inventory.StateUnusable:  {foreground: colorWarn, background: colorWarnSoft, label: "can't read", outside: "can't read", short: "unread"},
	inventory.StateBroken:    {foreground: colorDanger, background: colorDangerSoft, label: "broken link", outside: "broken link", short: "broken"},
}

var (
	titleStyle   = lipgloss.NewStyle().Foreground(colorAccent).Bold(true)
	mutedStyle   = lipgloss.NewStyle().Foreground(colorMuted)
	faintStyle   = lipgloss.NewStyle().Foreground(colorFaint)
	strongStyle  = lipgloss.NewStyle().Foreground(colorText).Bold(true)
	sectionStyle = lipgloss.NewStyle().Foreground(colorMuted).Bold(true)
	warnStyle    = lipgloss.NewStyle().Foreground(colorWarn)
	keyStyle     = lipgloss.NewStyle().Foreground(colorText).Background(colorRaised).Padding(0, 1)
	cardStyle    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colorAccent).Padding(1, 2)
	toneStyles   = map[tone]lipgloss.Style{
		toneInfo:    lipgloss.NewStyle().Foreground(colorAccent),
		toneSuccess: lipgloss.NewStyle().Foreground(colorOK),
		toneError:   lipgloss.NewStyle().Foreground(colorDanger),
	}
	toneMarks = map[tone]string{toneInfo: "•", toneSuccess: "✓", toneError: "✗"}
)
