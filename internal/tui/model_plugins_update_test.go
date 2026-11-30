package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Plugins on the card, by name: review, tdd, tools.

func TestScreen_PluginCardUpdatesOnlyThatPlugin(t *testing.T) {
	s := newScreen(t, nil)
	s.resize(120, 40)
	repositories := importSources(t, s)
	require.NoError(t, os.WriteFile(filepath.Join(s.skillPath("red-green"), "SKILL.md"), []byte(skillFile("red-green")+"mine\n"), 0o644))
	commitFiles(t, repositories.tdd, map[string]string{"skills/red-green/SKILL.md": skillFile("red-green") + "v2\n"})
	commitFiles(t, repositories.review, map[string]string{"skills/pr-review/SKILL.md": skillFile("pr-review") + "v2\n"})
	s.press("r")

	s.press("p", "down", "U")
	card := s.view()
	s.press("enter")

	assert.Contains(t, card, "Update plugins")
	assert.Regexp(t, `\[x\] tdd\s`, card)
	assert.Regexp(t, `\[ \] review\s`, card)
	assert.Regexp(t, `\[ \] team/tools\s`, card)
	assert.Contains(t, s.view(), "you edited it · kept")
}

func TestScreen_PluginCardSaysAPluginIsUpToDate(t *testing.T) {
	s := newScreen(t, nil)
	s.resize(120, 40)
	importSources(t, s)

	s.press("p", "down", "U")

	assert.Contains(t, s.view(), "tdd is up to date")
	assert.NotContains(t, s.view(), "Update plugins")
}

func TestScreen_PluginCardSaysAPluginCannotBeReached(t *testing.T) {
	s := newScreen(t, nil)
	s.resize(120, 40)
	repositories := importSources(t, s)
	require.NoError(t, os.RemoveAll(strings.TrimPrefix(repositories.tdd, "file://")))
	registry := s.readRegistry()
	s.press("r")

	s.press("p", "down", "U")

	assert.Contains(t, s.view(), "tdd cannot be reached")
	assert.NotContains(t, s.view(), "Update plugins")
	assert.Equal(t, registry, s.readRegistry())
}

func TestScreen_PluginCardCannotUpdateAnInstalledPlugin(t *testing.T) {
	s := newScreen(t, nil)
	s.resize(120, 40)
	s.tools()

	s.press("p", "U")

	assert.Contains(t, s.view(), "tools came from a plugin an assistant installed; update it in that assistant")
	assert.NotContains(t, s.view(), "Update plugins")
}
