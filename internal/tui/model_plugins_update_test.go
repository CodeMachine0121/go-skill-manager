package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/gitimport"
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

// forgetChecks drops every update check result, as before the background checks finish.
func (s *screen) forgetChecks(checking string) {
	model := s.model.(Model)
	model.checks, model.checking = nil, checking
	s.model = model
}

func TestScreen_PluginCardUpdateWaitsForTheCheck(t *testing.T) {
	t.Run("checks the plugin first and says it is up to date", func(t *testing.T) {
		s := newScreen(t, nil)
		s.resize(120, 40)
		importSources(t, s)
		s.forgetChecks("")

		s.press("p", "down", "U")

		assert.Contains(t, s.view(), "tdd is up to date")
		assert.NotContains(t, s.view(), "Update plugins")
	})

	t.Run("checks the plugin first and says it cannot be reached", func(t *testing.T) {
		s := newScreen(t, nil)
		s.resize(120, 40)
		repositories := importSources(t, s)
		require.NoError(t, os.RemoveAll(strings.TrimPrefix(repositories.tdd, "file://")))
		s.forgetChecks("")

		s.press("p", "down", "U")

		assert.Contains(t, s.view(), "tdd cannot be reached")
		assert.NotContains(t, s.view(), "Update plugins")
	})

	t.Run("waits for the check already running, then opens the update card with only it chosen", func(t *testing.T) {
		s := newScreen(t, nil)
		s.resize(120, 40)
		importSources(t, s)
		tdd := ""
		for _, source := range s.model.(Model).sources {
			if source.Name == "tdd" {
				tdd = source.Key
			}
		}
		require.NotEmpty(t, tdd)
		s.forgetChecks(tdd)

		s.press("p", "down", "U")
		waiting := s.view()
		s.settle(func() tea.Msg {
			return sourceCheckedMsg{key: tdd, check: gitimport.SourceCheckDto{Mark: gitimport.MarkUpdateAvailable}, round: s.model.(Model).checkRound}
		})

		assert.Contains(t, waiting, "Checking tdd for updates…")
		assert.NotContains(t, waiting, "Update plugins")
		assert.Contains(t, s.view(), "Update plugins")
		assert.Regexp(t, `\[x\] tdd\s`, s.view())
		assert.Regexp(t, `\[ \] review\s`, s.view())
	})
}
