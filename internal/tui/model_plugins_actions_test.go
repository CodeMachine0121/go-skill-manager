package tui

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

func TestScreen_PluginCardRemovesAPlugin(t *testing.T) {
	s := newScreen(t, nil)
	s.resize(120, 40)
	s.sdd(provider.Claude)

	s.press("p", "d")
	preview := s.view()
	s.press("y")

	assert.Contains(t, preview, "Remove sdd-skills and its 2 skills")
	assert.Contains(t, preview, "delete clarify from the library")
	assert.Contains(t, preview, "plugin folder sdd-skills")
	assert.Contains(t, preview, "disconnect Claude Code")
	assert.False(t, s.inLibrary("clarify"))
	assert.False(t, s.inLibrary("prd"))
	assert.False(t, s.exists(".claude/skills/clarify"))
	assert.False(t, s.exists(".skills/sdd-skills"))
	assert.Contains(t, s.view(), "No plugins in the library", "the card shows the library as it now stands")
}

func TestScreen_PluginCardCancelsARemoval(t *testing.T) {
	s := newScreen(t, nil)
	s.resize(120, 40)
	s.sdd(provider.Claude)

	s.press("p", "d", "esc")

	assert.True(t, s.inLibrary("clarify"))
	assert.True(t, s.inLibrary("prd"))
	assert.True(t, s.exists(".claude/skills/clarify"))
	assert.Contains(t, s.view(), "Cancelled; nothing changed")
}

func TestScreen_PluginCardGivesAndTakesAway(t *testing.T) {
	s := newScreen(t, nil)
	s.resize(120, 40)
	s.sdd(provider.Claude)

	s.press("p", "right", "space")
	giving := s.view()
	s.press("y")
	given := s.view()
	s.press("left", "space")
	takingAway := s.view()
	s.press("y")

	assert.Contains(t, giving, "Give sdd-skills to Codex?")
	assert.Regexp(t, `sdd-skills\s+alice/market\s+● 2/2\s+● 2/2`, given)
	assert.Contains(t, given, "✓ Gave sdd-skills to Codex · ")
	assert.Equal(t, filepath.Join(s.home, ".skills/sdd-skills/skills/prd"), s.linkTarget(".agents/skills/prd"))
	assert.Contains(t, takingAway, "Take sdd-skills away from Claude Code?")
	assert.False(t, s.exists(".claude/skills/clarify"))
	assert.False(t, s.exists(".claude/skills/prd"))
	assert.True(t, s.inLibrary("clarify"))
	assert.Regexp(t, `sdd-skills\s+alice/market\s+○ 0/2\s+● 2/2`, s.view())
	assert.Contains(t, s.view(), "✓ Took sdd-skills away from Claude Code · ")
}

func TestScreen_PluginCardKeysWithNoPlugin(t *testing.T) {
	s := newScreen(t, nil)
	s.admit("my-notes")

	s.press("p", "space", "d", "U", "up", "down")

	assert.Contains(t, s.view(), "No plugins in the library")
	assert.True(t, s.inLibrary("my-notes"))
}
