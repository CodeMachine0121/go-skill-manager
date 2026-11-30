package tui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// gitRepository makes a local git repository called name holding files and returns its file:// address.
func gitRepository(t *testing.T, name string, files map[string]string) string {
	t.Helper()
	work := filepath.Join(t.TempDir(), filepath.FromSlash(name))
	for path, content := range files {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(work, path)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(work, path), []byte(content), 0o644))
	}
	for _, arguments := range [][]string{{"init", "--quiet"}, {"add", "."}, {"commit", "--quiet", "-m", "initial"}} {
		command := exec.Command("git", append([]string{"-C", work}, arguments...)...)
		command.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@e", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@e", "GIT_CONFIG_GLOBAL=/dev/null")
		output, err := command.CombinedOutput()
		require.NoError(t, err, string(output))
	}
	return "file://" + work
}

// marketplace makes plugin repositories tdd and review (or review at reviewURL) and a marketplace listing them
// and lint, which is kept in a package store.
func marketplace(t *testing.T, reviewURL string) string {
	t.Helper()
	tdd := gitRepository(t, "bob/tdd", map[string]string{"skills/red-green/SKILL.md": skillFile("red-green")})
	if reviewURL == "" {
		reviewURL = gitRepository(t, "carol/review", map[string]string{"skills/pr-review/SKILL.md": skillFile("pr-review")})
	}
	return gitRepository(t, "alice/market", map[string]string{".claude-plugin/marketplace.json": `{"plugins":[` +
		`{"name":"tdd","description":"Test first","source":{"source":"url","url":"` + tdd + `"}},` +
		`{"name":"review","source":{"source":"url","url":"` + reviewURL + `"}},` +
		`{"name":"lint","source":{"source":"npm","package":"lint"}}]}`})
}

func TestScreen_ImportChoosesPluginsOfAMarketplace(t *testing.T) {
	s := newScreen(t, nil)

	s.press("g")
	s.typeText(marketplace(t, ""))
	s.press("enter")
	plugins := s.view()
	s.press("down", "down", "space", "up", "space", "enter")
	skills := s.view()
	s.press("esc")
	backAtPlugins := s.view()
	s.press("enter", "enter", "enter", "enter")

	assert.Contains(t, plugins, "● Plugins")
	assert.Regexp(t, `\[x\] tdd\s+Test first · bob/tdd`, plugins)
	assert.Regexp(t, `\[x\] review\s+carol/review`, plugins)
	assert.Regexp(t, `\[-\] lint\s+not supported: not kept in a repository`, plugins)
	assert.Contains(t, skills, "● Skills")
	assert.Contains(t, skills, "✓ Plugins")
	assert.Contains(t, skills, "red-green")
	assert.NotContains(t, skills, "pr-review")
	assert.Contains(t, backAtPlugins, "● Plugins")
	assert.True(t, s.exists(".skills/red-green"))
	assert.False(t, s.exists(".skills/pr-review"))
}

func TestScreen_ImportOfARepositoryHidesThePluginsStep(t *testing.T) {
	s := newScreen(t, nil)

	s.press("g")
	s.typeText("file://" + newRepository(t, "alpha"))
	s.press("enter")
	skills := s.view()
	s.press("esc")

	assert.NotContains(t, skills, "Plugins")
	assert.Contains(t, s.view(), "● Repository")
}

func TestScreen_ImportWithAPluginThatCannotBeDownloaded(t *testing.T) {
	tests := []struct {
		name          string
		key           string
		expectedView  string
		expectedSkill bool
	}{
		{name: "skip it", key: "s", expectedView: "review was skipped: it could not be downloaded", expectedSkill: true},
		{name: "cancel the import", key: "c", expectedView: "Import cancelled; nothing changed"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			s := newScreen(t, nil)
			s.press("g")
			s.typeText(marketplace(t, "file:///nowhere/review.git"))
			s.press("enter", "enter")
			asking := s.view()
			s.press("space", testCase.key)
			after := s.view()
			if testCase.expectedSkill {
				s.press("enter", "enter", "enter")
			}

			assert.Contains(t, asking, "! review could not be downloaded: the repository could not be reached")
			assert.Regexp(t, `s\s+skip them\s+c\s+cancel import`, asking)
			assert.Contains(t, after, testCase.expectedView)
			assert.Equal(t, testCase.expectedSkill, s.exists(".skills/red-green"))
		})
	}
}

func TestScreen_ImportPluginProblems(t *testing.T) {
	s := newScreen(t, nil)
	s.press("g")
	s.typeText(marketplace(t, "file:///nowhere/review.git"))
	s.press("enter", "n", "enter")
	noneChosen := s.view()
	s.press("down", "space", "enter")
	unreachable := s.view()
	s.press("a")
	all := s.view()
	s.press("enter")
	allDownloaded := s.view()

	assert.Contains(t, noneChosen, "Choose at least one plugin")
	assert.Contains(t, unreachable, "● Plugins")
	assert.Contains(t, unreachable, "none of the chosen plugins could be")
	assert.Regexp(t, `\[x\] tdd`, all)
	assert.Regexp(t, `\[-\] lint`, all)
	assert.Contains(t, allDownloaded, "! review could not be downloaded")
	assert.NotContains(t, allDownloaded, "cannot be imported")
}

func TestScreen_ImportTellsAboutAPluginThatIsAnotherMarketplace(t *testing.T) {
	tdd := gitRepository(t, "bob/tdd", map[string]string{"skills/red-green/SKILL.md": skillFile("red-green")})
	suite := gitRepository(t, "carol/suite", map[string]string{".claude-plugin/marketplace.json": `{"plugins":[{"name":"x","source":"./"}]}`})
	market := gitRepository(t, "alice/market", map[string]string{".claude-plugin/marketplace.json": `{"plugins":[` +
		`{"name":"tdd","source":{"source":"url","url":"` + tdd + `"}},{"name":"suite","source":{"source":"url","url":"` + suite + `"}}]}`})
	s := newScreen(t, nil)

	s.press("g")
	s.typeText(market)
	s.press("enter", "enter")

	assert.Contains(t, s.view(), "suite is another catalogue; import carol/suite on its own")
}

func TestScreen_ImportOfAMarketplaceWithOnePluginStillOffersIt(t *testing.T) {
	tdd := gitRepository(t, "bob/tdd", map[string]string{"skills/red-green/SKILL.md": skillFile("red-green")})
	market := gitRepository(t, "alice/market", map[string]string{".claude-plugin/marketplace.json": `{"plugins":[` +
		`{"name":"tdd","source":{"source":"url","url":"` + tdd + `"}}]}`})
	s := newScreen(t, nil)

	s.press("g")
	s.typeText(market)
	s.press("enter")

	assert.Contains(t, s.view(), "● Plugins")
	assert.Regexp(t, `\[x\] tdd\s+bob/tdd`, s.view())
}
