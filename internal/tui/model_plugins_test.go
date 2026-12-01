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
	assert.Contains(t, card, "2 plugins · 3 skills")
	assert.Regexp(t, `PLUGIN\s+SOURCE\s+CLAUDE CODE\s+CODEX\s+ANTIGRAVITY`, card)
	assert.Regexp(t, `sdd-skills\s+alice/market\s+● 2/2\s+○ 0/2\s+○ 0/2`, card)
	assert.Regexp(t, `tools\s+installed in Claude Code\s+○ 0/1\s+○ 0/1\s+○ 0/1`, card)
	assert.Contains(t, card, "── sdd-skills")
	assert.Contains(t, card, "plugin folder sdd-skills")
	assert.Regexp(t, `skills\s+clarify · prd`, card)
}

func TestScreen_PluginCardShowsTheChosenPluginsDetails(t *testing.T) {
	s := newScreen(t, nil)
	s.resize(120, 40)
	s.sdd(provider.Claude)
	s.tools()

	s.press("p", "down")
	card := s.view()

	assert.Contains(t, card, "── tools")
	assert.Regexp(t, `from\s+installed in Claude Code`, card)
	assert.Regexp(t, `skills\s+setup`, card)
	assert.NotContains(t, card, "── sdd-skills")
}

func TestScreen_PluginCardSaysWhatSpaceWouldDo(t *testing.T) {
	s := newScreen(t, nil)
	s.resize(120, 40)
	s.sdd(provider.Claude)

	s.press("p")
	onClaude := s.view()
	s.press("right")
	onCodex := s.view()

	assert.Contains(t, onClaude, "take away from Claude Code")
	assert.Contains(t, onCodex, "give to Codex (2 skills)")
}

func TestScreen_PluginCardDropsTheSourceWhenNarrow(t *testing.T) {
	s := newScreen(t, nil)
	s.resize(80, 40)
	s.sdd(provider.Claude)

	s.press("p")
	card := s.view()

	assert.NotContains(t, card, "SOURCE")
	assert.Regexp(t, `sdd-skills\s+● 2/2`, card)
	assert.Regexp(t, `from\s+alice/market`, card, "the source moves to the details")
}

func TestScreen_PluginCardMarksSkillsHeldAlone(t *testing.T) {
	s := newScreen(t, nil)
	s.resize(120, 40)
	s.review()

	s.press("p")

	assert.Regexp(t, `kit\s+team/kit`, s.view())
	assert.Regexp(t, `kept\s+held alone`, s.view())
	assert.Regexp(t, `skills\s+review`, s.view())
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

		assert.Regexp(t, `actions\s+Claude Code on`, s.view())
		assert.NotContains(t, s.view(), "Codex on")
	})

	t.Run("marks an assistant where the plugin's automatic actions will not run", func(t *testing.T) {
		s := newScreen(t, nil)
		s.resize(120, 40)
		s.press("p")

		s.settle(func() tea.Msg {
			return pluginsMsg{plugins: []plugins.PluginDto{{Key: "k", Name: "sdd-skills", Skills: []string{"clarify"},
				Given: map[provider.Assistant]int{provider.Codex: 1},
				AutomaticActions: []hub.AutomaticActionStatusDto{{Assistant: provider.Codex, State: hub.AutomaticActionsWillNotRun,
					Action: "format on save", Reason: "Codex has no matching event"}}}}}
		})

		assert.Regexp(t, `● 1/1 !`, s.view())
		assert.Contains(t, s.view(), "Codex ! will not run: format on save: Codex has no matching event")
	})
}
