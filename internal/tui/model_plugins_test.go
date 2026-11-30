package tui

import (
	"os"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/plugins"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

func TestScreen_PluginCardListsThePlugins(t *testing.T) {
	s := newScreen(t, nil)
	s.resize(120, 40)
	s.sdd(provider.Claude)
	s.tools()

	s.press("p")
	card := s.view()

	assert.Contains(t, card, "Plugins")
	assert.Regexp(t, `sdd-skills\s+alice/market`, card)
	assert.Contains(t, card, "clarify, prd")
	assert.Contains(t, card, "Claude Code 2/2")
	assert.Contains(t, card, "Codex 0/2")
	assert.Regexp(t, `tools\s+installed in Claude Code`, card)
	assert.Contains(t, card, "setup")
	assert.Contains(t, card, "Claude Code 0/1")
}

func TestScreen_PluginCardMarksSkillsHeldAlone(t *testing.T) {
	s := newScreen(t, nil)
	s.resize(120, 40)
	s.review()

	s.press("p")

	assert.Regexp(t, `kit\s+team/kit`, s.view())
	assert.Contains(t, s.view(), "review (held alone)")
}

func TestScreen_PluginCardWithNoPlugins(t *testing.T) {
	s := newScreen(t, nil)
	s.admit("my-notes")

	s.press("p")

	assert.Contains(t, s.view(), "No plugins in the library — press g to import one")
}

func TestScreen_ClosingThePluginCardChangesNothing(t *testing.T) {
	s := newScreen(t, nil)
	s.resize(120, 40)
	s.sdd(provider.Claude)
	registry, claude := s.readRegistry(), s.folderEntries(".claude/skills")

	s.press("p", "down", "right", "esc")

	assert.NotContains(t, s.view(), "No plugins")
	assert.NotContains(t, s.view(), "give or take away")
	assert.Contains(t, s.view(), "clarify")
	assert.Equal(t, registry, s.readRegistry())
	assert.Equal(t, claude, s.folderEntries(".claude/skills"))
	assert.Empty(t, s.folderEntries(".agents/skills"))
}

func TestScreen_HelpListsThePluginCard(t *testing.T) {
	s := newScreen(t, nil)

	s.press("?")

	assert.Regexp(t, `p\s+plugins`, s.view())
}

func TestScreen_PluginCardStates(t *testing.T) {
	t.Run("shows loading until the plugins are read", func(t *testing.T) {
		s := newScreen(t, nil)

		s.model, _ = s.model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("p")})

		assert.Contains(t, s.view(), "Loading…")
	})

	t.Run("says when the plugins cannot be read", func(t *testing.T) {
		s := newScreen(t, nil)
		s.press("p")

		s.settle(func() tea.Msg { return pluginsMsg{err: os.ErrPermission} })

		assert.Contains(t, s.view(), "permission denied")
	})

	t.Run("shows how a plugin's automatic actions stand in each assistant", func(t *testing.T) {
		s := newScreen(t, nil)
		s.resize(120, 40)
		s.press("p")

		s.settle(func() tea.Msg {
			return pluginsMsg{plugins: []plugins.PluginDto{{Key: "k", Name: "sdd-skills", Skills: []string{"clarify"},
				Given:            map[provider.Assistant]int{provider.Claude: 1},
				AutomaticActions: []hub.AutomaticActionStatusDto{{Assistant: provider.Claude, State: hub.AutomaticActionsOn}}}}}
		})

		assert.Contains(t, s.view(), "Claude Code 1/1 · actions on")
		assert.Contains(t, s.view(), "Codex 0/1")
		assert.NotContains(t, s.view(), "Codex 0/1 · actions")
	})
}
