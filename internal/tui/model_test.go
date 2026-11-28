package tui

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/skill-manager/internal/adoption"
	"github.com/CodeMachine0121/skill-manager/internal/gitimport"
	"github.com/CodeMachine0121/skill-manager/internal/hub"
	"github.com/CodeMachine0121/skill-manager/internal/infrastructure/git"
	"github.com/CodeMachine0121/skill-manager/internal/infrastructure/registrystore"
	"github.com/CodeMachine0121/skill-manager/internal/inventory"
	"github.com/CodeMachine0121/skill-manager/internal/provider"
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
		Inventory: inventory.NewInventoryUseCase(catalog, libraryUseCase),
		Library:   libraryUseCase,
		Adoption:  adoption.NewAdoptionUseCase(catalog, libraryUseCase),
		GitImport: gitimport.NewGitImportUseCase(git.NewGitRepositoryProxy("git"), libraryUseCase, filepath.Join(library, hub.MetadataDirectory, "cache")),
	}
	s := &screen{t: t, home: home, deps: deps, model: NewModel(context.Background(), deps)}
	s.settle(s.model.Init())
	return s
}

// settle runs commands and feeds their messages back until nothing is left to do.
func (s *screen) settle(command tea.Cmd) {
	for command != nil {
		message := command()
		if message == nil {
			return
		}
		s.model, command = s.model.Update(message)
	}
}

func (s *screen) press(keys ...string) {
	for _, key := range keys {
		var message tea.KeyMsg
		switch key {
		case "enter":
			message = tea.KeyMsg{Type: tea.KeyEnter}
		case "esc":
			message = tea.KeyMsg{Type: tea.KeyEsc}
		case "backspace":
			message = tea.KeyMsg{Type: tea.KeyBackspace}
		case "space":
			message = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}
		case "up", "down", "left", "right":
			message = map[string]tea.KeyMsg{
				"up": {Type: tea.KeyUp}, "down": {Type: tea.KeyDown}, "left": {Type: tea.KeyLeft}, "right": {Type: tea.KeyRight},
			}[key]
		case "tab":
			message = tea.KeyMsg{Type: tea.KeyTab}
		default:
			message = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
		}
		var command tea.Cmd
		s.model, command = s.model.Update(message)
		s.settle(command)
	}
}

func (s *screen) view() string {
	return s.model.View()
}

func (s *screen) admit(name string) {
	s.t.Helper()
	source := filepath.Join(s.home, "sources", name)
	require.NoError(s.t, os.MkdirAll(source, 0o755))
	require.NoError(s.t, os.WriteFile(filepath.Join(source, "SKILL.md"), []byte(skillFile(name)), 0o644))
	_, err := s.deps.Library.Admit(context.Background(), hub.AdmitRequest{Skills: []hub.AdmissionVo{{
		Name: name, Source: source, Placement: hub.PlacementCopy,
	}}})
	require.NoError(s.t, err)
	s.settle(s.model.Init())
}

func (s *screen) exists(path string) bool {
	_, err := os.Lstat(filepath.Join(s.home, path))
	return err == nil
}

func skillFile(name string) string {
	return "---\nname: " + name + "\ndescription: A skill\n---\nBody\n"
}

func TestScreen_LoadingIsNotShownAsEmpty(t *testing.T) {
	model := NewModel(context.Background(), Dependencies{})

	assert.Contains(t, model.View(), "Loading…")
	assert.NotContains(t, model.View(), inventory.EmptyLibraryMessage)
}

func TestScreen_EmptyLibrary(t *testing.T) {
	s := newScreen(t, nil)

	s.press("space", "enter")

	assert.Contains(t, s.view(), inventory.EmptyLibraryMessage)
	assert.Contains(t, s.view(), "CLAUDE")
}

func TestScreen_ToggleGivesAndTakesAway(t *testing.T) {
	s := newScreen(t, nil)
	s.admit("clarify")

	s.press("right", "space")
	given := s.exists(".agents/skills/clarify")
	viewAfterGiving := s.view()
	s.press("space")

	assert.True(t, given)
	assert.Contains(t, viewAfterGiving, "connect Codex")
	assert.Contains(t, viewAfterGiving, "[✓]")
	assert.False(t, s.exists(".agents/skills/clarify"))
	assert.Contains(t, s.view(), "disconnect Codex")
}

func TestScreen_TakeInFromTheScreen(t *testing.T) {
	s := newScreen(t, map[string]string{".claude/skills/my-notes/SKILL.md": skillFile("my-notes")})
	before := s.view()

	s.press("space")
	refused := s.view()
	s.press("enter")
	after := s.view()
	s.press("enter")

	assert.Contains(t, before, "── not in library ──")
	assert.Contains(t, refused, "my-notes is not in the library; press enter to take it in first")
	assert.Contains(t, after, "move ")
	assert.NotContains(t, after, "── not in library ──")
	assert.True(t, s.exists(".skills/my-notes"))
	assert.Contains(t, s.view(), "my-notes is already in the library")
}

func TestScreen_TakeInWhenSeveralAssistantsHaveTheName(t *testing.T) {
	s := newScreen(t, map[string]string{
		".claude/skills/commit/SKILL.md": skillFile("commit"), ".agents/skills/commit/SKILL.md": skillFile("commit"),
	})

	s.press("enter")

	assert.Contains(t, s.view(), "Error: several assistants have commit; run `skillmgr add commit` to choose one")
}

func TestScreen_AnAssistantsOwnSkillIsLeftAlone(t *testing.T) {
	s := newScreen(t, map[string]string{".agents/skills/clarify/SKILL.md": skillFile("clarify")})
	s.admit("clarify")

	s.press("right", "space")

	assert.Contains(t, s.view(), "Codex has its own clarify; it is left alone")
	info, err := os.Lstat(filepath.Join(s.home, ".agents/skills/clarify"))
	require.NoError(t, err)
	assert.True(t, info.IsDir())
}

func TestScreen_Filter(t *testing.T) {
	s := newScreen(t, nil)
	s.admit("clarify")
	s.admit("commit")
	s.admit("prd")

	s.press("/", "c", "x", "backspace", "enter")
	filtered := s.view()
	s.press("esc")
	cleared := s.view()
	s.press("/", "p", "esc")

	assert.Contains(t, filtered, "clarify")
	assert.Contains(t, filtered, "commit")
	assert.NotContains(t, filtered, ">prd")
	assert.NotContains(t, filtered, " prd ")
	assert.Contains(t, filtered, "filter: c  (esc clears)")
	assert.Contains(t, cleared, "prd")
	assert.Contains(t, s.view(), "prd")
}

func TestScreen_Navigation(t *testing.T) {
	s := newScreen(t, nil)
	s.admit("alpha")
	s.admit("beta")

	s.press("down", "down", "j")
	atBottom := s.view()
	s.press("up", "k", "k")
	atTop := s.view()
	s.press("right", "l", "l", "l")
	atRight := s.model.(Model).column
	s.press("left", "h", "h", "h")
	atLeft := s.model.(Model).column
	s.press("tab")

	assert.Contains(t, atBottom, ">beta")
	assert.Contains(t, atTop, ">alpha")
	assert.Equal(t, 2, atRight)
	assert.Equal(t, 0, atLeft)
}

func TestScreen_ImportFromARepository(t *testing.T) {
	work := filepath.Join(t.TempDir(), "team", "skills")
	require.NoError(t, os.MkdirAll(filepath.Join(work, "skills", "react"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(work, "skills", "react", "SKILL.md"), []byte(skillFile("react")), 0o644))
	for _, arguments := range [][]string{{"init", "--quiet"}, {"add", "."}, {"commit", "--quiet", "-m", "initial"}} {
		command := exec.Command("git", append([]string{"-C", work}, arguments...)...)
		command.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@e", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@e", "GIT_CONFIG_GLOBAL=/dev/null")
		output, err := command.CombinedOutput()
		require.NoError(t, err, string(output))
	}
	s := newScreen(t, nil)

	s.press("g", "x", "backspace")
	typing := s.view()
	s.press("esc", "g")
	for _, character := range "file://" + work {
		s.press(string(character))
	}
	s.press("enter")
	asked := s.view()
	importedBeforeAnswer := s.exists(".skills/react")
	s.press("y")
	imported := s.exists(".skills/react")
	s.press("g")
	for _, character := range "file://" + work {
		s.press(string(character))
	}
	s.press("enter", "n")
	cancelled := s.view()
	s.press("g", "n", "o", "/", "w", "h", "e", "r", "e", "enter")

	assert.Contains(t, typing, "import from (owner/repo or address): ▏")
	assert.Contains(t, asked, "Import 1 skills and 0 slash commands from team/skills? Nothing is given to any assistant yet. [y/N]")
	assert.False(t, importedBeforeAnswer)
	assert.True(t, imported)
	assert.Contains(t, cancelled, "Import cancelled; nothing changed")
	assert.Contains(t, s.view(), "Error: ")
}

func TestScreen_ShowsNotesAndLoadErrors(t *testing.T) {
	s := newScreen(t, nil)
	source := filepath.Join(s.home, "sources", "prd")
	require.NoError(t, os.MkdirAll(source, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(source, "SKILL.md"), []byte("---\nname: prd\ndescription: d\n---\nUse Bash.\n"), 0o644))
	_, err := s.deps.Library.Admit(context.Background(), hub.AdmitRequest{Skills: []hub.AdmissionVo{{Name: "prd", Source: source, Placement: hub.PlacementLink}}})
	require.NoError(t, err)
	s.settle(s.model.Init())
	withNote := s.view()
	require.NoError(t, os.WriteFile(filepath.Join(s.home, ".skills/.skillmgr/registry.json"), []byte("{broken"), 0o644))
	s.settle(s.model.Init())

	assert.Contains(t, withNote, "note: mentions tool names of one assistant: Bash (Claude Code)")
	assert.Contains(t, s.view(), "Error: ")
}

func TestScreen_StatusSummaries(t *testing.T) {
	s := newScreen(t, nil)
	model := s.model.(Model)

	nothing := model.run(func() (hub.ChangeReportDto, error) { return hub.ChangeReportDto{}, nil })().(actionMsg)
	several := model.run(func() (hub.ChangeReportDto, error) {
		return hub.ChangeReportDto{Changes: []string{"first", "second", "third"}}, nil
	})().(actionMsg)

	assert.Equal(t, "Nothing changed", nothing.status)
	assert.Equal(t, "first (and 2 more changes)", several.status)
}

func TestScreen_Quit(t *testing.T) {
	s := newScreen(t, nil)

	_, command := s.model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})

	assert.Equal(t, tea.Quit(), command())
}

func TestScreen_IgnoresOtherMessages(t *testing.T) {
	s := newScreen(t, nil)

	model, command := s.model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	assert.Nil(t, command)
	assert.Equal(t, s.model, model)
}

func TestPad(t *testing.T) {
	assert.Equal(t, "ab  ", pad("ab", 4))
	assert.Equal(t, "abcdef ", pad("abcdef", 4))
	assert.Equal(t, "", trimLast(""))
	assert.Equal(t, "ab", trimLast("abc"))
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
	assert.Contains(t, drawn.String(), " skillmgr ")
	assert.ErrorIs(t, noTerminalErr, ErrNoTerminal)
	assert.Error(t, cancelledErr)
}

func TestScreen_MoreStatuses(t *testing.T) {
	s := newScreen(t, map[string]string{".claude/skills/vanishing/SKILL.md": skillFile("vanishing")})
	source := filepath.Join(s.home, "sources", "prd")
	require.NoError(t, os.MkdirAll(source, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(source, "SKILL.md"), []byte("---\ndescription: d\n---\n"), 0o644))
	_, err := s.deps.Library.Admit(context.Background(), hub.AdmitRequest{Skills: []hub.AdmissionVo{{Name: "prd", Source: source, Placement: hub.PlacementLink}}})
	require.NoError(t, err)
	s.settle(s.model.Init())

	s.press("right", "space")
	skipped := s.view()
	s.press("/", "v")
	typing := s.view()
	s.press("enter")
	require.NoError(t, os.RemoveAll(filepath.Join(s.home, ".claude/skills/vanishing")))
	s.press("enter")

	assert.Contains(t, skipped, "Codex needs a name stated in the skill's own SKILL.md")
	assert.Contains(t, typing, " filter: v▏")
	assert.Contains(t, s.view(), "Error: no assistant has a skill named vanishing")
}

func TestScreen_ImportPreviewListsPartsNotTaken(t *testing.T) {
	s := newScreen(t, nil)
	model := s.model.(Model)

	updated, _ := model.Update(fetchedMsg{preview: gitimport.ImportPreviewDto{Repository: "team/tools", Excluded: []string{"hooks"}}})

	assert.Contains(t, updated.View(), "(not included: hooks)")
}
