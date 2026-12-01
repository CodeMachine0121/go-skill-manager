package tui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/gitimport"
)

// commitFiles writes files into the repository at url and commits them.
func commitFiles(t *testing.T, url string, files map[string]string) {
	t.Helper()
	work := strings.TrimPrefix(url, "file://")
	for path, content := range files {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(work, path)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(work, path), []byte(content), 0o644))
	}
	for _, arguments := range [][]string{{"add", "."}, {"commit", "--quiet", "-m", "change"}} {
		command := exec.Command("git", append([]string{"-C", work}, arguments...)...)
		command.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@e", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@e", "GIT_CONFIG_GLOBAL=/dev/null")
		output, err := command.CombinedOutput()
		require.NoError(t, err, string(output))
	}
}

// sources holds the repositories a test imports from.
type sources struct {
	market, tdd, review, tools string
}

// importSources makes a marketplace alice/market listing tdd (red-green, refactor) and review (pr-review), and a
// plain repository team/tools (alpha); imports everything; and reloads the screen.
func importSources(t *testing.T, s *screen) sources {
	t.Helper()
	repositories := sources{
		tdd:    gitRepository(t, "bob/tdd", map[string]string{"skills/red-green/SKILL.md": skillFile("red-green"), "skills/refactor/SKILL.md": skillFile("refactor")}),
		review: gitRepository(t, "carol/review", map[string]string{"skills/pr-review/SKILL.md": skillFile("pr-review")}),
		tools:  gitRepository(t, "team/tools", map[string]string{"skills/alpha/SKILL.md": skillFile("alpha")}),
	}
	repositories.market = gitRepository(t, "alice/market", map[string]string{".claude-plugin/marketplace.json": `{"plugins":[` +
		`{"name":"tdd","source":{"source":"url","url":"` + repositories.tdd + `"}},` +
		`{"name":"review","source":{"source":"url","url":"` + repositories.review + `"}}]}`})
	ctx := context.Background()
	preview, err := s.deps.GitImport.Fetch(ctx, gitimport.FetchRequest{Reference: repositories.market})
	require.NoError(t, err)
	chosen, err := s.deps.GitImport.ChooseBundles(ctx, gitimport.BundleChoiceRequest{Preview: preview})
	require.NoError(t, err)
	_, err = s.deps.GitImport.Import(ctx, gitimport.ImportRequest{Preview: chosen})
	require.NoError(t, err)
	preview, err = s.deps.GitImport.Fetch(ctx, gitimport.FetchRequest{Reference: repositories.tools})
	require.NoError(t, err)
	_, err = s.deps.GitImport.Import(ctx, gitimport.ImportRequest{Preview: preview})
	require.NoError(t, err)
	s.press("r")
	return repositories
}

// library reads skill name's SKILL.md wherever the library keeps it.
func (s *screen) library(name string) string {
	s.t.Helper()
	content, err := os.ReadFile(filepath.Join(s.skillPath(name), "SKILL.md"))
	require.NoError(s.t, err)
	return string(content)
}

// inLibrary tells whether the library holds skill name with its folder on disk.
func (s *screen) inLibrary(name string) bool {
	s.t.Helper()
	snapshot, err := s.deps.Library.Snapshot(context.Background())
	require.NoError(s.t, err)
	for _, librarySkill := range snapshot.Skills {
		if librarySkill.Name == name {
			_, err := os.Stat(librarySkill.Path)
			return err == nil
		}
	}
	return false
}

func (s *screen) skillPath(name string) string {
	s.t.Helper()
	snapshot, err := s.deps.Library.Snapshot(context.Background())
	require.NoError(s.t, err)
	for _, librarySkill := range snapshot.Skills {
		if librarySkill.Name == name {
			return librarySkill.Path
		}
	}
	s.t.Fatalf("the library holds no %s", name)
	return ""
}

func TestScreen_UpdateListsSourcesAndWhichHaveUpdates(t *testing.T) {
	s := newScreen(t, nil)
	repositories := importSources(t, s)
	commitFiles(t, repositories.tdd, map[string]string{"skills/red-green/SKILL.md": skillFile("red-green") + "v2\n"})

	s.press("r")
	overview := s.view()
	s.press("U")
	list := s.view()
	s.press("esc", "?")
	help := s.view()

	assert.Contains(t, overview, "1 update available · press U")
	assert.Regexp(t, `\[x\] tdd\s+update available\s+│\s+│\s+2 skills · alice/market`, list)
	assert.Regexp(t, `\[ \] review\s+up to date\s+│\s+│\s+1 skills · alice/market`, list)
	assert.Regexp(t, `\[ \] team/tools\s+up to date\s+│\s+│\s+1 skills\s`, list)
	assert.Regexp(t, `U\s+update plugins`, help)
}

func TestScreen_UpdateWithNothingImported(t *testing.T) {
	s := newScreen(t, nil)
	s.admit("my-notes")

	s.press("U")

	assert.Contains(t, s.view(), "Nothing imported from a repository to update")
	assert.NotContains(t, s.view(), "Update plugins")
}

func TestScreen_UpdateHintIsHiddenWhenEverythingIsUpToDate(t *testing.T) {
	s := newScreen(t, nil)
	importSources(t, s)

	assert.NotContains(t, s.view(), "update available")
	assert.NotContains(t, s.view(), "updates available")
}

func TestScreen_UpdateListBeforeTheCheckFinishes(t *testing.T) {
	model := tea.Model(NewModel(context.Background(), Dependencies{}))
	source := gitimport.UpdateSourceDto{Key: "k", Name: "sdd-skills", From: "CodeMachine0121/SDD-Skill", Skills: []string{"prd", "implement"}}

	model, _ = model.Update(sourcesMsg{sources: []gitimport.UpdateSourceDto{source}})
	model, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("U")})
	checking := ansi.Strip(model.View())
	model, _ = model.Update(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")})
	ticked := ansi.Strip(model.View())
	model, _ = model.Update(sourceCheckedMsg{key: "k", check: gitimport.SourceCheckDto{Mark: gitimport.MarkUpToDate}})
	checked := ansi.Strip(model.View())
	broken, _ := model.Update(sourcesMsg{err: os.ErrNotExist})

	assert.Regexp(t, `\[ \] sdd-skills\s+checking…\s+│\s+│\s+2 skills · CodeMachine0121/SDD-Skill`, checking)
	assert.Regexp(t, `\[x\] sdd-skills`, ticked)
	assert.Regexp(t, `\[x\] sdd-skills\s+up to date`, checked)
	assert.Equal(t, model.(Model).sources, broken.(Model).sources)
}

func TestScreen_UpdateMarksSourcesThatCannotBeUpdated(t *testing.T) {
	s := newScreen(t, nil)
	repositories := importSources(t, s)
	require.NoError(t, os.RemoveAll(strings.TrimPrefix(repositories.tools, "file://")))
	dave := gitRepository(t, "dave/tdd", map[string]string{"skills/red-green/SKILL.md": skillFile("red-green"), "skills/refactor/SKILL.md": skillFile("refactor")})
	commitFiles(t, repositories.market, map[string]string{".claude-plugin/marketplace.json": `{"plugins":[` +
		`{"name":"tdd","source":{"source":"url","url":"` + dave + `"}}]}`})

	s.press("r")
	overview := s.view()
	s.press("U", "down", "space")
	afterSpace := s.view()
	s.press("a")
	all := s.view()
	s.press("n", "space", "enter")
	notListedTicked := s.view()
	s.press("a", "enter")
	changes := s.view()

	assert.NotContains(t, overview, "✗")
	assert.Contains(t, notListedTicked, "Choose at least one")
	assert.Contains(t, changes, "tdd moved to dave/tdd")
	assert.Regexp(t, `alpha\s+alpha: the repository could not be`, changes)
	assert.Regexp(t, `\[x\] tdd\s+update available \(moved to dave/tdd\)`, afterSpace)
	assert.Regexp(t, `\[-\] review\s+no longer listed`, afterSpace)
	assert.Regexp(t, `team/tools\s+unreachable`, afterSpace)
	assert.Contains(t, afterSpace, "alpha: the repository could not be reached")
	assert.Regexp(t, `\[-\] review`, all)
	assert.Regexp(t, `\[x\] team/tools`, all)
}

func TestScreen_UpdateAppliesTheChosenSources(t *testing.T) {
	s := newScreen(t, nil)
	repositories := importSources(t, s)
	commitFiles(t, repositories.tdd, map[string]string{"skills/red-green/SKILL.md": skillFile("red-green") + "v2\n"})
	commitFiles(t, repositories.review, map[string]string{"skills/pr-review/SKILL.md": skillFile("pr-review") + "v2\n"})
	s.press("r")

	s.press("U", "down", "up", "down", "space", "enter")
	changes := s.view()
	unchangedWhileShown := s.library("red-green")
	s.press("enter")
	updated := s.view()
	s.press("down")
	afterwards := s.view()

	assert.Contains(t, changes, "Updating will:")
	assert.Regexp(t, `red-green\s+will be updated`, changes)
	assert.Regexp(t, `refactor\s+up to date`, changes)
	assert.NotRegexp(t, `pr-review\s+(will be updated|up to date)`, changes)
	assert.Equal(t, skillFile("red-green"), unchangedWhileShown)
	assert.Equal(t, skillFile("red-green")+"v2\n", s.library("red-green"))
	assert.Equal(t, skillFile("pr-review"), s.library("pr-review"))
	assert.Contains(t, updated, "Updated: red-green")
	assert.Contains(t, afterwards, "1 update available · press U")
}

func TestScreen_UpdateTakesInTheSkillsARepositoryAdded(t *testing.T) {
	s := newScreen(t, nil)
	repositories := importSources(t, s)
	commitFiles(t, repositories.tools, map[string]string{"skills/beta/SKILL.md": skillFile("beta"), "skills/gamma/SKILL.md": skillFile("gamma")})
	s.press("r")

	overview := s.view()
	s.press("U")
	list := s.view()
	s.press("enter")
	changes := s.view()
	s.press("enter")
	updated := s.view()

	assert.Contains(t, overview, "1 update available · press U")
	assert.Regexp(t, `\[x\] team/tools\s+update available`, list)
	assert.Regexp(t, `beta\s+new · will be added`, changes)
	assert.Regexp(t, `gamma\s+new · will be added`, changes)
	assert.Contains(t, updated, "Added: beta, gamma")
	assert.Equal(t, skillFile("gamma"), s.library("gamma"))
	assert.Equal(t, filepath.Join(s.home, ".skills", "tools", "skills", "gamma"), s.skillPath("gamma"))
	assert.DirExists(t, filepath.Join(s.home, ".skills", "tools", ".git"), "the plugin folder stays a git clone")
}

func TestScreen_UpdateLeavesOutANewSkill(t *testing.T) {
	s := newScreen(t, nil)
	repositories := importSources(t, s)
	commitFiles(t, repositories.tools, map[string]string{"skills/beta/SKILL.md": skillFile("beta"), "skills/gamma/SKILL.md": skillFile("gamma")})
	s.press("r")

	s.press("U", "enter")
	s.press("down", "down", "space")
	changes := s.view()
	s.press("enter")

	assert.Regexp(t, `\[x\] beta\s+new · will be added`, changes)
	assert.Regexp(t, `\[ \] gamma\s+new · left out`, changes)
	assert.Contains(t, s.view(), "Added: beta")
	assert.Equal(t, skillFile("beta"), s.library("beta"))
	snapshot, err := s.deps.Library.Snapshot(context.Background())
	require.NoError(t, err)
	for _, librarySkill := range snapshot.Skills {
		assert.NotEqual(t, "gamma", librarySkill.Name)
	}
}

func TestScreen_UpdateTwoSourcesInOneConfirmation(t *testing.T) {
	s := newScreen(t, nil)
	repositories := importSources(t, s)
	commitFiles(t, repositories.tdd, map[string]string{"skills/red-green/SKILL.md": skillFile("red-green") + "v2\n"})
	commitFiles(t, repositories.review, map[string]string{"skills/pr-review/SKILL.md": skillFile("pr-review") + "v2\n"})
	s.press("r")

	s.press("U", "enter")
	changes := s.view()
	s.press("y")

	assert.Regexp(t, `pr-review\s+will be updated`, changes)
	assert.Regexp(t, `red-green\s+will be updated`, changes)
	assert.Equal(t, skillFile("red-green")+"v2\n", s.library("red-green"))
	assert.Equal(t, skillFile("pr-review")+"v2\n", s.library("pr-review"))
	assert.Contains(t, s.view(), "Updated: pr-review, red-green")
}

func TestScreen_UpdateChoices(t *testing.T) {
	s := newScreen(t, nil)
	importSources(t, s)

	s.press("U", "n", "enter")
	noneChosen := s.view()
	s.press("down", "down", "space", "enter")
	nothingWouldChange := s.view()
	s.press("esc")
	backAtList := s.view()
	s.press("enter", "enter")
	confirmed := s.view()
	s.press("U", "esc")
	closed := s.view()

	assert.Contains(t, noneChosen, "Choose at least one")
	assert.Contains(t, nothingWouldChange, "Nothing would change")
	assert.Regexp(t, `\[x\] tdd`, backAtList)
	assert.Contains(t, backAtList, "show changes")
	assert.Contains(t, confirmed, "Nothing changed")
	assert.Contains(t, closed, "Update cancelled; nothing changed")
	assert.Equal(t, skillFile("alpha"), s.library("alpha"))
}

func TestScreen_UpdateKeepsOrReplacesEditedSkills(t *testing.T) {
	tests := []struct {
		name            string
		keys            []string
		expectedMark    string
		expectedContent string
	}{
		{name: "kept by default", expectedMark: "you edited it · kept", expectedContent: "mine\n"},
		{name: "replaced when ticked", keys: []string{"down", "up", "space"}, expectedMark: "you edited it · will be replaced",
			expectedContent: skillFile("red-green") + "v2\n"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			s := newScreen(t, nil)
			repositories := importSources(t, s)
			require.NoError(t, os.WriteFile(filepath.Join(s.skillPath("red-green"), "SKILL.md"), []byte("mine\n"), 0o644))
			commitFiles(t, repositories.tdd, map[string]string{
				"skills/red-green/SKILL.md": skillFile("red-green") + "v2\n", "skills/refactor/SKILL.md": skillFile("refactor") + "v2\n",
			})
			s.press("r")

			s.press("U", "enter")
			changes := s.view()
			s.press("d")
			differences := s.view()
			s.press(testCase.keys...)
			decided := s.view()
			s.press("enter")

			assert.Regexp(t, `\[ \] red-green\s+you edited it · kept`, changes)
			assert.Regexp(t, `red-green\s+`+testCase.expectedMark, decided)
			assert.Regexp(t, `refactor\s+will be updated`, changes)
			assert.Contains(t, differences, "Files that differ: SKILL.md")
			assert.Equal(t, testCase.expectedContent, s.library("red-green"))
			assert.Equal(t, skillFile("refactor")+"v2\n", s.library("refactor"))
		})
	}
}

func TestScreen_UpdateLeavesAnEditedSkillWithNoNewerVersion(t *testing.T) {
	s := newScreen(t, nil)
	repositories := importSources(t, s)
	require.NoError(t, os.WriteFile(filepath.Join(s.skillPath("red-green"), "SKILL.md"), []byte("mine\n"), 0o644))
	commitFiles(t, repositories.tdd, map[string]string{"skills/refactor/SKILL.md": skillFile("refactor") + "v2\n"})
	s.press("r")

	s.press("U", "enter", "space")
	changes := s.view()
	s.press("enter")

	assert.Regexp(t, `red-green\s+up to date`, changes)
	assert.NotContains(t, changes, "you edited it")
	assert.NotContains(t, changes, "[x] red-green")
	assert.Equal(t, "mine\n", s.library("red-green"))
	assert.Equal(t, skillFile("refactor")+"v2\n", s.library("refactor"))
}

func TestScreen_UpdateProblems(t *testing.T) {
	s := newScreen(t, nil)
	importSources(t, s)
	gone := gitimport.UpdateSourceDto{Key: "repository nowhere#", Name: "nowhere"}

	s.settle(func() tea.Msg { return sourcesMsg{sources: []gitimport.UpdateSourceDto{gone}} })
	s.press("U")
	unchecked := s.view()
	s.press("space", "enter")
	previewFailed := s.view()
	failed, _ := s.model.Update(updatedMsg{err: os.ErrPermission})

	assert.Regexp(t, `nowhere\s+unreachable`, unchecked)
	assert.Contains(t, unchecked, "the library holds no skill imported")
	assert.Contains(t, previewFailed, "✗ ")
	assert.Contains(t, previewFailed, "Update plugins")
	assert.Contains(t, ansi.Strip(failed.View()), "permission denied")
}

func TestScreen_UpdateCardWaitsAndCanBeClosed(t *testing.T) {
	model := tea.Model(NewModel(context.Background(), Dependencies{}))
	model, _ = model.Update(sourcesMsg{sources: []gitimport.UpdateSourceDto{{Key: "k", Name: "tools"}}})
	model, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("U")})
	model, _ = model.Update(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")})

	waiting, command := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	ignored, _ := waiting.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	closed, _ := waiting.Update(tea.KeyMsg{Type: tea.KeyEsc})
	late, _ := closed.Update(updatePreviewMsg{report: gitimport.RefreshReportDto{}})

	assert.NotNil(t, command)
	assert.Contains(t, ansi.Strip(waiting.View()), "Checking what would change…")
	assert.Contains(t, ansi.Strip(ignored.View()), "Checking what would change…")
	assert.NotContains(t, ansi.Strip(closed.View()), "Update plugins")
	assert.False(t, late.(Model).updater.open)
}

func TestScreen_UpdateChecksOneSourceAtATime(t *testing.T) {
	model := tea.Model(NewModel(context.Background(), Dependencies{}))
	listed := sourcesMsg{sources: []gitimport.UpdateSourceDto{{Key: "a", Name: "a"}, {Key: "b", Name: "b"}}}

	model, first := model.Update(listed)
	_, second := model.Update(listed)

	assert.NotNil(t, first)
	assert.Nil(t, second)
}

func TestScreen_UpdateSourcesNeedTheImportFeature(t *testing.T) {
	model := NewModel(context.Background(), Dependencies{})

	_, command := model.Update(overviewMsg{})

	assert.Nil(t, command)
}

func TestScreen_RefreshDropsACheckThatStartedBeforeIt(t *testing.T) {
	model := tea.Model(NewModel(context.Background(), Dependencies{}))
	source := gitimport.UpdateSourceDto{Key: "k", Name: "sdd-skills", From: "CodeMachine0121/SDD-Skill", Skills: []string{"prd"}}
	model, _ = model.Update(sourcesMsg{sources: []gitimport.UpdateSourceDto{source}})
	started := model.(Model)
	started.checking = "k"
	model = started

	model, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	model, _ = model.Update(sourceCheckedMsg{key: "k", check: gitimport.SourceCheckDto{Mark: gitimport.MarkUpToDate}, round: started.checkRound})
	_, checkAgain := model.(Model).checkNext()

	assert.NotContains(t, model.(Model).checks, "k", "a check that started before the refresh does not count")
	assert.NotNil(t, checkAgain, "the source is checked again")
}
