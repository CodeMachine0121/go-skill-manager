package tui

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/adoption"
	"github.com/CodeMachine0121/go-skill-manager/internal/gitimport"
	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/infrastructure/git"
	"github.com/CodeMachine0121/go-skill-manager/internal/infrastructure/registrystore"
	"github.com/CodeMachine0121/go-skill-manager/internal/inventory"
	"github.com/CodeMachine0121/go-skill-manager/internal/plugins"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

type screen struct {
	t     *testing.T
	home  string
	model tea.Model
	deps  Dependencies
}

func newScreen(t *testing.T, files map[string]string) *screen {
	t.Helper()
	home := t.TempDir()
	for path, content := range files {
		full := filepath.Join(home, path)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
	}
	library := filepath.Join(home, ".skills")
	registry := registrystore.NewRegistryRepository(filepath.Join(library, hub.MetadataDirectory, "registry.json"))
	catalog := provider.NewCatalogDomain(home, nil)
	libraryUseCase := hub.NewLibraryUseCase(registry, catalog, library)
	deps := Dependencies{
		Inventory:        inventory.NewInventoryUseCase(catalog, libraryUseCase),
		Library:          libraryUseCase,
		Adoption:         adoption.NewAdoptionUseCase(catalog, libraryUseCase),
		GitImport:        gitimport.NewGitImportUseCase(git.NewGitRepositoryProxy("git"), libraryUseCase, filepath.Join(library, hub.MetadataDirectory, "cache")),
		Plugins:          plugins.NewPluginsUseCase(libraryUseCase, catalog),
		HomeDirectory:    home,
		LibraryDirectory: library,
	}
	s := &screen{t: t, home: home, deps: deps, model: NewModel(context.Background(), deps)}
	s.settle(s.model.Init())
	return s
}

// settle runs commands, batches included, and feeds their messages back until nothing is left to do.
func (s *screen) settle(command tea.Cmd) {
	if command == nil {
		return
	}
	message := command()
	if batch, ok := message.(tea.BatchMsg); ok {
		for _, inner := range batch {
			s.settle(inner)
		}
		return
	}
	if message == nil {
		return
	}
	var next tea.Cmd
	s.model, next = s.model.Update(message)
	s.settle(next)
}

func (s *screen) resize(width, height int) {
	s.settle(func() tea.Msg { return tea.WindowSizeMsg{Width: width, Height: height} })
}

func (s *screen) press(keys ...string) {
	named := map[string]tea.KeyMsg{
		"enter": {Type: tea.KeyEnter}, "esc": {Type: tea.KeyEsc}, "backspace": {Type: tea.KeyBackspace},
		"space": {Type: tea.KeySpace, Runes: []rune(" ")}, "up": {Type: tea.KeyUp}, "down": {Type: tea.KeyDown},
		"left": {Type: tea.KeyLeft}, "right": {Type: tea.KeyRight}, "tab": {Type: tea.KeyTab}, "shift+tab": {Type: tea.KeyShiftTab},
		"pgdown": {Type: tea.KeyPgDown}, "pgup": {Type: tea.KeyPgUp}, "home": {Type: tea.KeyHome}, "end": {Type: tea.KeyEnd},
		"ctrl+c": {Type: tea.KeyCtrlC},
	}
	for _, key := range keys {
		message, found := named[key]
		if !found {
			message = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
		}
		var command tea.Cmd
		s.model, command = s.model.Update(message)
		s.settle(command)
	}
}

func (s *screen) typeText(text string) {
	for _, character := range text {
		s.press(string(character))
	}
}

// view is what the terminal shows, without colours.
func (s *screen) view() string {
	return ansi.Strip(s.model.View())
}

func (s *screen) admit(name string, assistants ...provider.Assistant) {
	s.t.Helper()
	s.admitContent(name, skillFile(name), hub.PlacementCopy, assistants...)
}

func (s *screen) admitContent(name, content string, placement hub.Placement, assistants ...provider.Assistant) {
	s.t.Helper()
	source := filepath.Join(s.home, "sources", name)
	require.NoError(s.t, os.MkdirAll(source, 0o755))
	require.NoError(s.t, os.WriteFile(filepath.Join(source, "SKILL.md"), []byte(content), 0o644))
	_, err := s.deps.Library.Admit(context.Background(), hub.AdmitRequest{Skills: []hub.AdmissionVo{{
		Name: name, Source: source, Placement: placement, Assistants: assistants,
	}}})
	require.NoError(s.t, err)
	s.press("r")
}

func (s *screen) exists(path string) bool {
	_, err := os.Lstat(filepath.Join(s.home, path))
	return err == nil
}

func skillFile(name string) string {
	return "---\nname: " + name + "\ndescription: Helps with " + name + "\n---\nBody\n"
}

// newRepository makes a local git repository holding the given skills.
func newRepository(t *testing.T, names ...string) string {
	t.Helper()
	work := filepath.Join(t.TempDir(), "team", "skills")
	for _, name := range names {
		require.NoError(t, os.MkdirAll(filepath.Join(work, "skills", name), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(work, "skills", name, "SKILL.md"), []byte(skillFile(name)), 0o644))
	}
	for _, arguments := range [][]string{{"init", "--quiet"}, {"add", "."}, {"commit", "--quiet", "-m", "initial"}} {
		command := exec.Command("git", append([]string{"-C", work}, arguments...)...)
		command.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@e", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@e", "GIT_CONFIG_GLOBAL=/dev/null")
		output, err := command.CombinedOutput()
		require.NoError(t, err, string(output))
	}
	return work
}

func TestScreen_LoadingIsNotShownAsEmpty(t *testing.T) {
	model := NewModel(context.Background(), Dependencies{})

	view := ansi.Strip(model.View())

	assert.Contains(t, view, "Loading…")
	assert.NotContains(t, view, inventory.EmptyLibraryMessage)
}

func TestScreen_EmptyHub(t *testing.T) {
	s := newScreen(t, nil)

	s.press("space", "enter", "a", "u")

	assert.Contains(t, s.view(), "The library is empty.")
	assert.Contains(t, s.view(), "Claude Code")
}

func TestScreen_TitleAndTilesSummariseTheHub(t *testing.T) {
	s := newScreen(t, map[string]string{".claude/skills/my-notes/SKILL.md": skillFile("my-notes")})
	s.admit("clarify", provider.Claude, provider.Codex)
	s.admitContent("prd", "---\ndescription: d\n---\n", hub.PlacementLink)

	view := s.view()

	assert.Contains(t, view, "2 in hub")
	assert.Contains(t, view, "1 not in hub")
	assert.Contains(t, view, "1 need attention")
	assert.Contains(t, view, "~/.skills")
	assert.Regexp(t, `Claude Code\s+Codex\s+Antigravity`, view)
	assert.Regexp(t, `1/2 \S+\s+1/2 \S+\s+0/2`, view)
	assert.Contains(t, view, "IN HUB · 2")
	assert.Contains(t, view, "NOT IN HUB · 1")
}

func TestScreen_SpaceLinksAndUnlinksTheHighlightedCell(t *testing.T) {
	s := newScreen(t, nil)
	s.admit("clarify")

	s.press("right", "space")
	linked := s.exists(".agents/skills/clarify")
	afterLinking := s.view()
	s.press("space")

	assert.True(t, linked)
	assert.Contains(t, afterLinking, "✓ connect Codex")
	assert.False(t, s.exists(".agents/skills/clarify"))
	assert.Contains(t, s.view(), "✓ disconnect Codex")
}

func TestScreen_TheSelectedSkillOpensItsDetails(t *testing.T) {
	s := newScreen(t, nil)
	s.admit("alpha", provider.Claude)
	s.admit("beta")

	s.press("right")
	view := s.view()

	assert.Contains(t, view, "▌alpha")
	assert.Contains(t, view, "~/.skills/alpha")
	assert.Contains(t, view, "Helps with alpha")
	assert.Regexp(t, `linked\s+not linked\s+not linked`, view)
	assert.Contains(t, view, "space link")
	assert.NotContains(t, view, "Helps with beta")
}

func TestScreen_LinkEverywhereAndUnlinkEverywhereAfterAsking(t *testing.T) {
	s := newScreen(t, nil)
	s.admit("clarify", provider.Claude)

	s.press("a")
	everywhere := s.exists(".agents/skills/clarify")
	s.press("u")
	asked := s.view()
	stillLinked := s.exists(".claude/skills/clarify")
	s.press("esc")
	cancelled := s.view()
	s.press("u", "y")

	assert.True(t, everywhere)
	assert.Contains(t, asked, "Unlink clarify from 3 assistants?")
	assert.Contains(t, asked, "disconnect Claude Code")
	assert.True(t, stillLinked)
	assert.Contains(t, cancelled, "Cancelled; nothing changed")
	assert.False(t, s.exists(".claude/skills/clarify"))
	assert.False(t, s.exists(".agents/skills/clarify"))
	s.press("u")
	assert.Contains(t, s.view(), "clarify is not linked anywhere")
}

func TestScreen_AdoptShowsThePlanBeforeMovingAnything(t *testing.T) {
	s := newScreen(t, map[string]string{".claude/skills/my-notes/SKILL.md": skillFile("my-notes")})

	s.press("space")
	refused := s.view()
	s.press("enter")
	asked := s.view()
	movedBeforeAnswer := s.inLibrary("my-notes")
	s.press("y")

	assert.Contains(t, refused, "my-notes is not in the hub yet; press enter to adopt it first")
	assert.Contains(t, asked, "Adopt my-notes into the hub?")
	assert.Contains(t, asked, "move ~/.claude/skills/my-notes")
	assert.False(t, movedBeforeAnswer)
	assert.True(t, s.inLibrary("my-notes"))
	assert.Contains(t, s.view(), "IN HUB · 1")
	assert.NotContains(t, s.view(), "NOT IN HUB")
	s.press("enter")
	assert.Contains(t, s.view(), "my-notes is already in the hub")
}

func TestScreen_AdoptWhenSeveralAssistantsHaveTheSkill(t *testing.T) {
	s := newScreen(t, map[string]string{
		".claude/skills/commit/SKILL.md": skillFile("commit"), ".agents/skills/commit/SKILL.md": skillFile("commit"),
	})

	s.press("enter")
	choosing := s.view()
	s.press("y")
	ignoredY := s.view()
	s.press("down", "enter")
	planned := s.view()
	s.press("y")

	assert.Contains(t, choosing, "Several assistants have commit")
	assert.Contains(t, choosing, "▸ Claude Code")
	assert.Contains(t, ignoredY, "Several assistants have commit")
	assert.Contains(t, planned, "move ~/.agents/skills/commit")
	assert.True(t, s.inLibrary("commit"))
	info, err := os.Lstat(filepath.Join(s.home, ".claude/skills/commit"))
	require.NoError(t, err)
	assert.True(t, info.IsDir())
}

func TestScreen_RemoveDeletesAHubSkillAfterAsking(t *testing.T) {
	s := newScreen(t, nil)
	s.admit("clarify", provider.Claude)

	s.press("d")
	choosing := s.view()
	s.press("enter")
	planned := s.view()
	deletedBeforeAnswer := !s.inLibrary("clarify")
	s.press("y")

	assert.Contains(t, choosing, "Remove clarify from the hub?")
	assert.Contains(t, choosing, "▸ Delete it from the hub")
	assert.Contains(t, choosing, "Return it to the assistant it came from")
	assert.Contains(t, planned, "delete clarify from the library")
	assert.Contains(t, planned, "disconnect Claude Code")
	assert.False(t, deletedBeforeAnswer)
	assert.False(t, s.inLibrary("clarify"))
	assert.False(t, s.exists(".claude/skills/clarify"))
	assert.NotContains(t, s.view(), "IN HUB · 1")
}

func TestScreen_RemoveReturnsAnAdoptedSkillToItsAssistant(t *testing.T) {
	s := newScreen(t, map[string]string{".claude/skills/my-notes/SKILL.md": skillFile("my-notes")})
	s.press("enter", "y")

	s.press("d", "down", "enter")
	planned := s.view()
	s.press("y")

	assert.Contains(t, planned, "Return my-notes to where it came from?")
	assert.Contains(t, planned, "return my-notes to ~/.claude/skills/my-notes")
	assert.False(t, s.inLibrary("my-notes"))
	info, err := os.Lstat(filepath.Join(s.home, ".claude/skills/my-notes"))
	require.NoError(t, err)
	assert.True(t, info.IsDir())
	assert.Contains(t, s.view(), "NOT IN HUB · 1")
}

func TestScreen_RemoveRefusalsAndCancelling(t *testing.T) {
	tests := []struct {
		name     string
		files    map[string]string
		arrange  func(s *screen)
		keys     []string
		expected string
		kept     string
	}{
		{
			name:     "a skill outside the hub has nothing to remove",
			files:    map[string]string{".claude/skills/my-notes/SKILL.md": skillFile("my-notes")},
			keys:     []string{"d"},
			expected: "my-notes is not in the hub; there is nothing to remove",
			kept:     ".claude/skills/my-notes",
		},
		{
			name:     "cancelling the choice changes nothing",
			arrange:  func(s *screen) { s.admit("clarify") },
			keys:     []string{"d", "esc"},
			expected: "Cancelled; nothing changed",
			kept:     ".skills/clarify",
		},
		{
			name:     "cancelling the plan changes nothing",
			arrange:  func(s *screen) { s.admit("clarify") },
			keys:     []string{"d", "enter", "n"},
			expected: "Cancelled; nothing changed",
			kept:     ".skills/clarify",
		},
		{
			name:     "a skill that did not come from an assistant cannot be returned",
			arrange:  func(s *screen) { s.admit("clarify") },
			keys:     []string{"d", "down", "enter"},
			expected: "nowhere to return it",
			kept:     ".skills/clarify",
		},
		{
			name:     "a linked skill keeps its folder",
			arrange:  func(s *screen) { s.admitContent("prd", skillFile("prd"), hub.PlacementLink) },
			keys:     []string{"d"},
			expected: "Take it out of the hub; its folder stays",
			kept:     ".skills/prd",
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			s := newScreen(t, testCase.files)
			if testCase.arrange != nil {
				testCase.arrange(s)
			}

			s.press(testCase.keys...)

			assert.Contains(t, s.view(), testCase.expected)
			assert.True(t, s.exists(testCase.kept))
		})
	}
}

func TestScreen_AnAssistantsOwnSkillIsLeftAlone(t *testing.T) {
	s := newScreen(t, map[string]string{".agents/skills/clarify/SKILL.md": skillFile("clarify")})
	s.admit("clarify")

	s.press("right")
	details := s.view()
	s.press("space")

	assert.Contains(t, details, "own copy")
	assert.Contains(t, details, "left alone")
	assert.Contains(t, s.view(), "Codex has its own clarify; it is left alone")
	info, err := os.Lstat(filepath.Join(s.home, ".agents/skills/clarify"))
	require.NoError(t, err)
	assert.True(t, info.IsDir())
}

func TestScreen_ALinkedSkillWithoutANameCannotReachCodex(t *testing.T) {
	s := newScreen(t, nil)
	s.admitContent("prd", "---\ndescription: d\n---\nUse Bash.\n", hub.PlacementLink)

	s.press("right")
	details := s.view()
	s.press("space")

	assert.Contains(t, details, "can't read")
	assert.Contains(t, details, "can't link")
	assert.Contains(t, details, "! mentions tool names of one assistant: Bash (Claude Code)")
	assert.Contains(t, s.view(), "✗ Codex needs a name stated in the skill's own SKILL.md")
	assert.False(t, s.exists(".agents/skills/prd"))
}

func TestScreen_FilterByName(t *testing.T) {
	s := newScreen(t, nil)
	s.admit("clarify")
	s.admit("commit")
	s.admit("prd")

	s.press("/", "c", "x")
	nothing := s.view()
	s.press("backspace")
	typing := s.view()
	s.press("enter")
	filtered := s.view()
	s.press("esc")
	cleared := s.view()
	s.press("/", "p", "esc")

	assert.Contains(t, nothing, "No skill matches")
	assert.Contains(t, typing, "/ c")
	assert.Contains(t, filtered, "clarify")
	assert.Contains(t, filtered, "commit")
	assert.NotContains(t, filtered, "prd")
	assert.Contains(t, filtered, "Showing filter “c”")
	assert.Contains(t, cleared, "prd")
	assert.Contains(t, s.view(), "prd")
}

func TestScreen_ShowCyclesThroughWhatNeedsAttention(t *testing.T) {
	s := newScreen(t, nil)
	s.admit("clarify", provider.Claude, provider.Codex, provider.Antigravity)
	s.admit("commit")
	s.admitContent("prd", "---\ndescription: d\n---\n", hub.PlacementLink, provider.Claude)

	s.press("f")
	attention := s.view()
	s.press("f")
	missing := s.view()
	s.press("f")
	all := s.view()

	assert.Contains(t, attention, "Showing only skills that need attention")
	assert.Contains(t, attention, "prd")
	assert.NotContains(t, attention, "commit")
	assert.Contains(t, missing, "Showing only skills Claude Code is missing")
	assert.Contains(t, missing, "commit")
	assert.NotContains(t, missing, "clarify")
	assert.Contains(t, all, "clarify")
	assert.Contains(t, all, "commit")
}

func TestScreen_LongListsScroll(t *testing.T) {
	s := newScreen(t, nil)
	for index := range 20 {
		s.admit(fmt.Sprintf("skill-%02d", index))
	}
	s.resize(100, 18)

	top := s.view()
	s.press("end")
	bottom := s.view()
	s.press("home")
	backAtTop := s.view()
	s.press("pgdown")
	paged := s.view()
	s.press("pgup")

	assert.Contains(t, top, "▌skill-00")
	assert.Regexp(t, `↓ \d+ more`, top)
	assert.NotContains(t, top, "skill-19")
	assert.Contains(t, bottom, "▌skill-19")
	assert.Regexp(t, `↑ \d+ more`, bottom)
	assert.NotContains(t, bottom, "skill-00")
	assert.Contains(t, backAtTop, "▌skill-00")
	assert.NotContains(t, paged, "▌skill-00")
	assert.Contains(t, s.view(), "▌skill-00")
	assert.Len(t, strings.Split(bottom, "\n"), 18)
}

func TestScreen_ColumnsWrapAround(t *testing.T) {
	s := newScreen(t, nil)
	s.admit("alpha")

	s.press("left")
	wrapped := s.model.(Model).column
	s.press("tab")
	forward := s.model.(Model).column
	s.press("shift+tab", "shift+tab")

	assert.Equal(t, 2, wrapped)
	assert.Equal(t, 0, forward)
	assert.Equal(t, 1, s.model.(Model).column)
}

func TestScreen_NarrowTerminal(t *testing.T) {
	s := newScreen(t, nil)
	s.admit("clarify", provider.Claude)

	s.resize(70, 24)
	view := s.view()

	assert.Regexp(t, `claude\s+codex\s+antig…`, view)
	assert.NotContains(t, view, "Claude Code")
	assert.Regexp(t, `linked\s+—\s+—`, view)
	for _, line := range strings.Split(view, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 70, line)
	}
}

func TestScreen_Help(t *testing.T) {
	s := newScreen(t, nil)
	s.admit("clarify")

	s.press("?")
	help := s.view()
	s.press("x")

	assert.Contains(t, help, "Keys")
	assert.Contains(t, help, "unlink everywhere (asks)")
	assert.Contains(t, help, "broken link")
	assert.NotContains(t, s.view(), "Keys")
}

func TestScreen_ImportFromARepository(t *testing.T) {
	repository := newRepository(t, "alpha", "beta", "clarify")
	s := newScreen(t, nil)
	s.admit("clarify")

	s.press("g", "enter")
	empty := s.view()
	s.typeText("file://" + repository)
	s.press("enter")
	choosing := s.view()
	s.press("n", "enter")
	noneChosen := s.view()
	s.press("down", "down", "space", "up", "up", "space", "enter")
	assistants := s.view()
	s.press("space", "enter")
	review := s.view()
	importedBeforeConfirming := s.inLibrary("alpha")
	s.press("enter")

	assert.Contains(t, empty, "● Repository")
	assert.Contains(t, empty, "Type a repository first")
	assert.Contains(t, choosing, "✓ Repository")
	assert.Contains(t, choosing, "team/skills")
	assert.Contains(t, choosing, "2 of 3 chosen")
	assert.Regexp(t, `\[ \] clarify\s+already in the hub`, choosing)
	assert.Contains(t, noneChosen, "Choose at least one skill")
	assert.Contains(t, assistants, "Link the imported skills to:")
	assert.Contains(t, review, "● Review")
	assert.Contains(t, review, "connect Claude Code: ~/.claude/skills/alpha")
	assert.NotContains(t, review, "beta")
	assert.False(t, importedBeforeConfirming)
	assert.True(t, s.inLibrary("alpha"))
	assert.True(t, s.exists(".claude/skills/alpha"))
	assert.False(t, s.inLibrary("beta"))
	assert.NotContains(t, s.view(), "Import from a repository")
	assert.Contains(t, s.view(), "from file://")
}

func TestScreen_ImportStepsBackAndCloses(t *testing.T) {
	repository := newRepository(t, "alpha")
	s := newScreen(t, nil)

	s.press("g")
	s.typeText("file://" + repository)
	s.press("enter", "enter", "esc")
	backAtSkills := s.view()
	s.press("esc")
	backAtRepository := s.view()
	s.press("esc")

	assert.Contains(t, backAtSkills, "● Skills")
	assert.Contains(t, backAtRepository, "● Repository")
	assert.NotContains(t, s.view(), "Import from a repository")
	assert.Contains(t, s.view(), "Import cancelled; nothing changed")
	assert.False(t, s.inLibrary("alpha"))
}

func TestScreen_ImportProblemsStayInTheCard(t *testing.T) {
	s := newScreen(t, nil)

	s.press("g")
	s.typeText("file:///no/where")
	s.press("enter")

	assert.Contains(t, s.view(), "● Repository")
	assert.Contains(t, s.view(), "✗ ")
}

func TestScreen_ImportListsPartsNotTakenAndIgnoresLateAnswers(t *testing.T) {
	s := newScreen(t, nil)
	s.press("g")

	updated, _ := s.model.Update(fetchedMsg{preview: gitimport.ImportPreviewDto{
		Repository: "team/tools", Ref: "main", Excluded: []string{"hooks"},
		Skills: []gitimport.ImportableDto{{Name: "alpha"}}, Commands: []gitimport.ImportableDto{{Name: "tools--review", Command: true}},
	}})
	view := ansi.Strip(updated.View())
	closed, _ := NewModel(context.Background(), Dependencies{}).Update(fetchedMsg{})

	assert.Contains(t, view, "team/tools @ main")
	assert.Contains(t, view, "Not included: hooks")
	assert.Contains(t, view, "slash command → generated skill")
	assert.False(t, closed.(Model).wizard.open)
}

func TestScreen_LoadErrorsAreShown(t *testing.T) {
	s := newScreen(t, nil)
	require.NoError(t, os.MkdirAll(filepath.Join(s.home, ".skills/.skillmgr"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(s.home, ".skills/.skillmgr/registry.json"), []byte("{broken"), 0o644))

	s.press("r")

	assert.Contains(t, s.view(), "✗ ")
}

func TestScreen_StatusSummaries(t *testing.T) {
	s := newScreen(t, nil)
	model := s.model.(Model)

	three := func() (hub.ChangeReportDto, error) {
		return hub.ChangeReportDto{Changes: []string{"first", "second", "third"}}, nil
	}

	nothing := model.run("", func() (hub.ChangeReportDto, error) { return hub.ChangeReportDto{}, nil })().(actionMsg)
	several := model.run("", three)().(actionMsg)
	summarised := model.run("Gave kit to Codex", three)().(actionMsg)
	one := model.run("Gave kit to Codex", func() (hub.ChangeReportDto, error) {
		return hub.ChangeReportDto{Changes: []string{"first"}}, nil
	})().(actionMsg)

	assert.Equal(t, statusVo{text: "Nothing changed", tone: toneInfo}, nothing.status)
	assert.Equal(t, statusVo{text: "first (and 2 more changes)", tone: toneSuccess}, several.status)
	assert.Equal(t, statusVo{text: "Gave kit to Codex · 3 changes", tone: toneSuccess}, summarised.status)
	assert.Equal(t, statusVo{text: "Gave kit to Codex · 1 change", tone: toneSuccess}, one.status)
}

func TestScreen_Quit(t *testing.T) {
	for _, key := range []tea.KeyMsg{{Type: tea.KeyRunes, Runes: []rune("q")}, {Type: tea.KeyCtrlC}} {
		s := newScreen(t, nil)

		_, command := s.model.Update(key)

		assert.Equal(t, tea.Quit(), command())
	}
}

func TestRunAndScreenCommand(t *testing.T) {
	s := newScreen(t, nil)
	output := new(bytes.Buffer)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := Run(ctx, s.deps, strings.NewReader("q"), output)
	drawn := new(bytes.Buffer)
	command := NewScreenCommand(s.deps, true, drawn)
	command.SetIn(strings.NewReader("q"))
	command.SetOut(new(bytes.Buffer))
	commandErr := command.ExecuteContext(ctx)
	cancelled, stop := context.WithCancel(context.Background())
	stop()
	cancelledErr := Run(cancelled, s.deps, strings.NewReader(""), new(bytes.Buffer))
	noTerminal := NewScreenCommand(s.deps, false, new(bytes.Buffer))
	noTerminal.SetOut(new(bytes.Buffer))
	noTerminal.SetErr(new(bytes.Buffer))
	noTerminalErr := noTerminal.ExecuteContext(ctx)

	assert.NoError(t, err)
	assert.NoError(t, commandErr)
	assert.Contains(t, ansi.Strip(drawn.String()), "skillmgr")
	assert.ErrorIs(t, noTerminalErr, ErrNoTerminal)
	assert.Error(t, cancelledErr)
}
