package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/gitimport"
)

// marketplaceRepositories creates the plugin repositories tdd and review and a marketplace listing them, plus
// lint kept in a package store, and returns the marketplace's address.
func marketplaceRepositories(t *testing.T, reviewURL string) string {
	t.Helper()
	tddURL := repositoryNamed(t, "bob/tdd", map[string]string{"skills/red-green/SKILL.md": skillFile("red-green")})
	if reviewURL == "" {
		reviewURL = repositoryNamed(t, "carol/review", map[string]string{"skills/pr-review/SKILL.md": skillFile("pr-review")})
	}
	marketplace := repositoryNamed(t, "alice/market", map[string]string{".claude-plugin/marketplace.json": `{"plugins":[` +
		`{"name":"tdd","source":{"source":"url","url":"` + tddURL + `"}},` +
		`{"name":"review","source":{"source":"url","url":"` + reviewURL + `"}},` +
		`{"name":"lint","source":{"source":"npm","package":"lint"}}]}`})
	return marketplace
}

func TestApplication_ImportChosenPluginsOfAMarketplace(t *testing.T) {
	s := newSession(t)
	marketplace := marketplaceRepositories(t, "")

	output := s.mustRun("", "add", marketplace, "--plugins", "review", "--assistants", "claude", "--yes")

	assert.Contains(t, output, "Downloaded alice/market @ ")
	assert.Contains(t, output, "bundle marketplace · 3 plugins")
	assert.Contains(t, output, "  lint: not supported: not kept in a repository\n")
	assert.Contains(t, output, "Chosen plugins: 1 skills · 0 slash commands")
	assert.True(t, s.inLibrary("pr-review"))
	assert.False(t, s.inLibrary("red-green"))
	assert.NotContains(t, output, "Plugins to import:")
}

func TestApplication_ImportEveryPluginWithNobodyToAsk(t *testing.T) {
	s := newSession(t)
	marketplace := marketplaceRepositories(t, "")

	s.mustRun("", "add", marketplace, "--assistants", "claude")

	assert.True(t, s.inLibrary("pr-review"))
	assert.True(t, s.inLibrary("red-green"))
}

func TestApplication_ChoosePluginsInteractively(t *testing.T) {
	s := newSession(t)
	marketplace := marketplaceRepositories(t, "")

	output := s.mustRun("1\n\n\ny\n", "add", marketplace)

	assert.Contains(t, output, "Plugins to import:\n  [x] 1) tdd\n  [x] 2) review\n")
	assert.True(t, s.inLibrary("red-green"))
	assert.False(t, s.inLibrary("pr-review"))
}

func TestApplication_APluginThatCannotBeDownloaded(t *testing.T) {
	unreachable := "file:///nowhere/review.git"
	tests := []struct {
		name             string
		input            string
		arguments        []string
		expectedError    error
		expectedOutput   string
		expectedTddSkill bool
	}{
		{name: "the developer skips it", input: "\n1\n\n\ny\n", expectedOutput: "review was skipped: it could not be downloaded\n", expectedTddSkill: true},
		{name: "the developer cancels", input: "\n2\n", expectedError: gitimport.ErrImportCancelled, expectedOutput: "Import cancelled.\n"},
		{name: "nobody can be asked", expectedError: gitimport.ErrImportCancelled,
			expectedOutput: "Import cancelled: review could not be downloaded (the repository could not be reached: " + unreachable},
		{name: "the developer said not to ask", input: "\n", arguments: []string{"--yes"}, expectedError: gitimport.ErrImportCancelled,
			expectedOutput: "Import cancelled: review could not be downloaded ("},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			s := newSession(t)
			marketplace := marketplaceRepositories(t, unreachable)

			output, err := s.run(testCase.input, append([]string{"add", marketplace, "--assistants", "claude"}, testCase.arguments...)...)

			if testCase.expectedError != nil {
				assert.ErrorIs(t, err, testCase.expectedError)
			} else {
				require.NoError(t, err, output)
			}
			assert.Contains(t, output, testCase.expectedOutput)
			assert.Equal(t, testCase.expectedTddSkill, s.inLibrary("red-green"))
			downloads, _ := os.ReadDir(filepath.Join(s.home, ".skills/.skillmgr/downloads"))
			assert.Empty(t, downloads)
		})
	}
}

func TestApplication_PluginsNamedForARepositoryThatIsNoMarketplace(t *testing.T) {
	s := newSession(t)
	url := repository(t, map[string]string{"skills/react/SKILL.md": skillFile("react")})

	_, err := s.run("", "add", url, "--plugins", "tdd")

	assert.ErrorIs(t, err, gitimport.ErrNotMarketplace)
	assert.False(t, s.inLibrary("react"))
}

func TestApplication_ChoosingNoPlugin(t *testing.T) {
	s := newSession(t)
	marketplace := marketplaceRepositories(t, "")

	output := s.mustRun("n\n", "add", marketplace)

	assert.Contains(t, output, "Nothing selected.")
	assert.False(t, s.inLibrary("red-green"))
	assert.False(t, s.inLibrary("pr-review"))
}

func TestApplication_UpdateTellsThatAPluginMoved(t *testing.T) {
	s := newSession(t)
	marketplace := marketplaceRepositories(t, "")
	s.mustRun("", "add", marketplace, "--plugins", "tdd", "--yes")
	moved := repositoryNamed(t, "dave/tdd", map[string]string{"skills/red-green/SKILL.md": skillFile("red-green") + "moved\n"})
	work := strings.TrimPrefix(marketplace, "file://")
	require.NoError(t, os.WriteFile(filepath.Join(work, ".claude-plugin/marketplace.json"),
		[]byte(`{"plugins":[{"name":"tdd","source":{"source":"url","url":"`+moved+`"}}]}`), 0o644))
	gitCommit(t, work, "commit", "--quiet", "-am", "move tdd")

	output := s.mustRun("", "update")

	assert.Contains(t, output, "tdd moved to dave/tdd\nred-green updated to ")
	assert.Equal(t, skillFile("red-green")+"moved\n", readFile(t, filepath.Join(s.skillPath("red-green"), "SKILL.md")))
}

func TestApplication_APluginThatIsAnotherMarketplace(t *testing.T) {
	s := newSession(t)
	tddURL := repositoryNamed(t, "bob/tdd", map[string]string{"skills/red-green/SKILL.md": skillFile("red-green")})
	suite := repositoryNamed(t, "carol/suite", map[string]string{".claude-plugin/marketplace.json": `{"plugins":[{"name":"x","source":"./"}]}`})
	marketplace := repositoryNamed(t, "alice/market", map[string]string{".claude-plugin/marketplace.json": `{"plugins":[` +
		`{"name":"tdd","source":{"source":"url","url":"` + tddURL + `"}},{"name":"suite","source":{"source":"url","url":"` + suite + `"}}]}`})

	output := s.mustRun("", "add", marketplace, "--yes")

	assert.Contains(t, output, "suite is another catalogue; import carol/suite on its own\n")
	assert.True(t, s.inLibrary("red-green"))
}

func TestApplication_MarketplaceImportFailures(t *testing.T) {
	tests := []struct {
		name          string
		reviewURL     string
		input         string
		arguments     []string
		expectedError error
	}{
		{name: "a plugin the marketplace does not list", arguments: []string{"--plugins", "nope", "--yes"}, expectedError: gitimport.ErrBundleNotListed},
		{name: "the answer about an unreachable plugin never comes", reviewURL: "file:///nowhere/review.git", input: "\n"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			s := newSession(t)
			marketplace := marketplaceRepositories(t, testCase.reviewURL)

			_, err := s.run(testCase.input, append([]string{"add", marketplace}, testCase.arguments...)...)

			require.Error(t, err)
			if testCase.expectedError != nil {
				assert.ErrorIs(t, err, testCase.expectedError)
			}
			assert.False(t, s.inLibrary("red-green"))
		})
	}
}

func TestApplication_UpdateOverwritesAnEditedMarketplaceSkillWhenAsked(t *testing.T) {
	s := newSession(t)
	tddURL := repositoryNamed(t, "bob/tdd", map[string]string{"skills/red-green/SKILL.md": skillFile("red-green")})
	marketplace := repositoryNamed(t, "alice/market", map[string]string{".claude-plugin/marketplace.json": `{"plugins":[` +
		`{"name":"tdd","source":{"source":"url","url":"` + tddURL + `"}}]}`})
	s.mustRun("", "add", marketplace, "--yes")
	require.NoError(t, os.WriteFile(filepath.Join(s.skillPath("red-green"), "SKILL.md"), []byte("mine\n"), 0o644))
	work := strings.TrimPrefix(tddURL, "file://")
	require.NoError(t, os.WriteFile(filepath.Join(work, "skills/red-green/SKILL.md"), []byte(skillFile("red-green")+"v2\n"), 0o644))
	gitCommit(t, work, "commit", "--quiet", "-am", "v2")

	kept := s.mustRun("", "update")
	asked := s.mustRun("d\nk\n", "update")
	keptContent := readFile(t, filepath.Join(s.skillPath("red-green"), "SKILL.md"))
	overwritten := s.mustRun("o\n", "update")

	assert.Contains(t, kept, "red-green was skipped because it has local edits")
	assert.Contains(t, asked, "red-green has local edits and a newer version in the repository")
	assert.Contains(t, asked, "Files that differ: SKILL.md")
	assert.Contains(t, asked, "red-green kept as you edited it")
	assert.Equal(t, "mine\n", keptContent)
	assert.Contains(t, overwritten, "red-green updated to ")
	assert.Equal(t, skillFile("red-green")+"v2\n", readFile(t, filepath.Join(s.skillPath("red-green"), "SKILL.md")))
}

func TestApplication_SkippingAPluginKeepsTheOtherChoices(t *testing.T) {
	s := newSession(t)
	tddURL := repositoryNamed(t, "bob/tdd", map[string]string{
		"skills/alpha/SKILL.md": skillFile("alpha"), "skills/beta/SKILL.md": skillFile("beta"),
	})
	marketplace := repositoryNamed(t, "alice/market", map[string]string{".claude-plugin/marketplace.json": `{"plugins":[` +
		`{"name":"tdd","source":{"source":"url","url":"` + tddURL + `"}},` +
		`{"name":"review","source":{"source":"url","url":"file:///nowhere/review.git"}}]}`})

	output := s.mustRun("\n1\n1\n\ny\n", "add", marketplace)

	assert.Contains(t, output, "review was skipped: it could not be downloaded\n")
	assert.Contains(t, output, "Skills to import:\n  [x] 1) alpha\n  [x] 2) beta\n")
	assert.True(t, s.inLibrary("alpha"))
	assert.False(t, s.inLibrary("beta"))
}
