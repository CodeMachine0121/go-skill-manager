package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type session struct {
	t    *testing.T
	home string
}

func newSession(t *testing.T) session {
	t.Helper()
	return session{t: t, home: t.TempDir()}
}

func (s session) path(parts ...string) string {
	return filepath.Join(append([]string{s.home}, parts...)...)
}

// run executes skillmgr with arguments; input non-empty makes the session interactive.
func (s session) run(input string, arguments ...string) (string, error) {
	s.t.Helper()
	output := new(bytes.Buffer)
	application, err := newApplication(applicationRequest{
		Context: context.Background(), Version: "test", HomeDirectory: s.home, Input: strings.NewReader(input), Output: output,
		Interactive: input != "", GitExecutable: "git",
	})
	if err != nil {
		return "", err
	}
	application.SetArgs(append([]string{}, arguments...))
	err = application.ExecuteContext(context.Background())
	return output.String(), err
}

func (s session) mustRun(input string, arguments ...string) string {
	s.t.Helper()
	output, err := s.run(input, arguments...)
	require.NoError(s.t, err, output)
	return output
}

func (s session) write(files map[string]string) {
	s.t.Helper()
	for path, content := range files {
		full := s.path(path)
		require.NoError(s.t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(s.t, os.WriteFile(full, []byte(content), 0o644))
	}
}

func (s session) linkTarget(path string) string {
	s.t.Helper()
	target, err := os.Readlink(s.path(path))
	require.NoError(s.t, err)
	return target
}

func (s session) exists(path string) bool {
	_, err := os.Lstat(s.path(path))
	return err == nil
}

// skillPath is where the library keeps skill name: inside its plugin folder, or on its own.
func (s session) skillPath(name string) string {
	s.t.Helper()
	var registry struct {
		Skills map[string]struct {
			Plugin string `json:"plugin"`
			Place  string `json:"place"`
		} `json:"skills"`
	}
	content, err := os.ReadFile(s.path(".skills", ".skillmgr", "registry.json"))
	require.NoError(s.t, err)
	require.NoError(s.t, json.Unmarshal(content, &registry))
	if record := registry.Skills[name]; record.Plugin != "" {
		return s.path(".skills", record.Plugin, filepath.FromSlash(record.Place))
	}
	return s.path(".skills", name)
}

// inLibrary tells whether the library holds skill name with its folder on disk.
func (s session) inLibrary(name string) bool {
	s.t.Helper()
	if !s.exists(".skills/.skillmgr/registry.json") {
		return false
	}
	_, err := os.Lstat(s.skillPath(name))
	return err == nil
}

func skillFile(name string) string {
	return "---\nname: " + name + "\ndescription: A skill\n---\nBody\n"
}

// repository creates a local git repository holding files and returns its file:// URL.
func repository(t *testing.T, files map[string]string) string {
	t.Helper()
	return repositoryNamed(t, "team/skills", files)
}

// repositoryNamed creates a local git repository called owner/name holding files and returns its file:// URL.
func repositoryNamed(t *testing.T, name string, files map[string]string) string {
	t.Helper()
	work := filepath.Join(t.TempDir(), filepath.FromSlash(name))
	for path, content := range files {
		full := filepath.Join(work, path)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
	}
	gitCommit(t, work, "init", "--quiet", "--initial-branch=main")
	gitCommit(t, work, "add", ".")
	gitCommit(t, work, "commit", "--quiet", "-m", "initial")
	return "file://" + work
}

func gitCommit(t *testing.T, directory string, arguments ...string) {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", directory}, arguments...)...)
	command.Env = append(os.Environ(), "GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com", "GIT_CONFIG_GLOBAL=/dev/null")
	output, err := command.CombinedOutput()
	require.NoError(t, err, string(output))
}

func TestApplication_EmptyLibrary(t *testing.T) {
	s := newSession(t)

	output := s.mustRun("", "ls")

	assert.Contains(t, output, "The library is empty.")
}

func TestApplication_TakeInAndShare(t *testing.T) {
	s := newSession(t)
	s.write(map[string]string{".claude/skills/my-notes/SKILL.md": skillFile("my-notes"), ".agents/skills/pdf/SKILL.md": skillFile("pdf")})

	added := s.mustRun("", "add", "my-notes", "--assistants", "codex,antigravity")
	listed := s.mustRun("", "ls")

	assert.Contains(t, added, "Done:")
	assert.Contains(t, added, "connect Codex")
	assert.Equal(t, s.path(".skills/my-notes"), s.linkTarget(".claude/skills/my-notes"))
	assert.Equal(t, s.path(".skills/my-notes"), s.linkTarget(".agents/skills/my-notes"))
	assert.Equal(t, s.path(".skills/my-notes"), s.linkTarget(".gemini/config/skills/my-notes"))
	assert.Regexp(t, `my-notes\s+■ library\s+✓\s+✓\s+✓`, listed)
	assert.Contains(t, listed, "Not in library")
	assert.Regexp(t, `pdf\s+● Codex\s+·\s+●\s+·`, listed)
	assert.Contains(t, listed, "1 in library · 1 not in library")
}

func TestApplication_AddFailures(t *testing.T) {
	s := newSession(t)
	s.write(map[string]string{
		".claude/skills/commit/SKILL.md": skillFile("commit"), ".agents/skills/commit/SKILL.md": skillFile("commit"),
		"empty/README.md": "x",
	})
	tests := []struct {
		name          string
		arguments     []string
		expectedError string
	}{
		{name: "the named skill does not exist", arguments: []string{"add", "missing"}, expectedError: "no assistant has a skill named missing"},
		{name: "several assistants have the name", arguments: []string{"add", "commit"}, expectedError: "choose one with --from"},
		{name: "nothing named and nobody to ask", arguments: []string{"add"}, expectedError: "name the skill to take in"},
		{name: "an unknown assistant to take from", arguments: []string{"add", "commit", "--from", "cursor"}, expectedError: "unknown assistant"},
		{name: "a folder without skills", arguments: []string{"add", "./empty"}, expectedError: "no skills found in"},
		{name: "an unreachable repository", arguments: []string{"add", "file:///nowhere/team/repo.git"}, expectedError: "could not be reached"},
		{name: "an unknown assistant to give to", arguments: []string{"add", "commit", "--from", "codex", "--assistants", "cursor"}, expectedError: "unknown assistant"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			previous, err := os.Getwd()
			require.NoError(t, err)
			require.NoError(t, os.Chdir(s.home))
			t.Cleanup(func() { _ = os.Chdir(previous) })

			_, err = s.run("", testCase.arguments...)

			assert.ErrorContains(t, err, testCase.expectedError)
		})
	}
}

func TestApplication_AddInteractively(t *testing.T) {
	s := newSession(t)
	s.write(map[string]string{
		".claude/skills/commit/SKILL.md": skillFile("commit"), ".agents/skills/commit/SKILL.md": skillFile("commit"),
		".claude/skills/my-notes/SKILL.md": skillFile("my-notes"),
	})

	chosen := s.mustRun("2\n\n\n", "add", "commit")
	declined := s.mustRun("1\n\nn\n", "add")
	picked := s.mustRun("1\n1,2\ny\n", "add")

	assert.Contains(t, chosen, "Several assistants have commit. Which one?")
	assert.Contains(t, chosen, "[ ] 1) Claude Code\n  [x] 2) Codex\n")
	assert.Contains(t, chosen, "Plan (preview — nothing has changed):")
	assert.Equal(t, s.path(".skills/commit"), s.linkTarget(".agents/skills/commit"))
	assert.Contains(t, declined, "Nothing changed.")
	assert.Contains(t, picked, "Done:")
	assert.Equal(t, s.path(".skills/my-notes"), s.linkTarget(".agents/skills/my-notes"))
}

func TestApplication_AddNothingSelected(t *testing.T) {
	s := newSession(t)
	s.write(map[string]string{".claude/skills/my-notes/SKILL.md": skillFile("my-notes")})
	url := repository(t, map[string]string{"skills/a/SKILL.md": skillFile("a")})

	fromAssistants := s.mustRun("n\n", "add")
	fromRepository := s.mustRun("n\n", "add", url)

	assert.Contains(t, fromAssistants, "Nothing selected.")
	assert.Contains(t, fromRepository, "Nothing selected.")
}

func TestApplication_AddAFolderWithABundle(t *testing.T) {
	s := newSession(t)
	s.write(map[string]string{
		"work/sdd-skills/.git/HEAD":                  "ref",
		"work/sdd-skills/.claude-plugin/plugin.json": `{"name":"sdd-skills"}`,
		"work/sdd-skills/skills/prd/SKILL.md":        skillFile("prd"),
		"work/sdd-skills/commands/review.md":         "---\ndescription: Review the current change\n---\nReview $ARGUMENTS\n",
		"work/sdd-skills/hooks/hooks.json":           "{}",
		"work/sdd-skills/.mcp.json":                  "{}",
		"work/sdd-skills/agents/helper.md":           "x",
	})

	output := s.mustRun("", "add", "~/work/sdd-skills", "--assistants", "claude", "--yes")

	assert.Contains(t, output, "not included: tool-server settings, helper agents")
	assert.True(t, s.exists(".skills/sdd-skills--review/SKILL.md"))
	assert.True(t, s.exists(".claude/skills/prd"))
}

func TestApplication_AddChosenSkillsFromAFolder(t *testing.T) {
	s := newSession(t)
	s.write(map[string]string{"work/pack/alpha/SKILL.md": skillFile("alpha"), "work/pack/beta/SKILL.md": skillFile("beta")})

	output := s.mustRun("", "add", s.path("work/pack"), "--skills", "beta")

	assert.Contains(t, output, "link beta into the library")
	assert.False(t, s.exists(".skills/alpha"))
}

func TestApplication_ImportFromARepositoryWithoutQuestions(t *testing.T) {
	s := newSession(t)
	url := repository(t, map[string]string{
		"skills/react-best-practices/SKILL.md":  skillFile("react-best-practices"),
		"skills/web-design-guidelines/SKILL.md": skillFile("web-design-guidelines"),
	})

	output := s.mustRun("", "add", url, "--skills", "react-best-practices", "--assistants", "claude,antigravity", "--yes")

	assert.Contains(t, output, "Downloaded team/skills @ ")
	assert.Contains(t, output, "skill collection · 2 skills · 0 slash commands")
	assert.True(t, s.exists(".claude/skills/react-best-practices"))
	assert.True(t, s.exists(".gemini/config/skills/react-best-practices"))
	assert.False(t, s.exists(".agents/skills/react-best-practices"))
	assert.False(t, s.exists(".skills/web-design-guidelines"))
}

func TestApplication_PreviewChangesNothing(t *testing.T) {
	s := newSession(t)
	s.write(map[string]string{".claude/skills/my-notes/SKILL.md": skillFile("my-notes")})

	output := s.mustRun("", "add", "my-notes", "--dry-run")

	assert.Contains(t, output, "Plan (preview — nothing has changed):")
	assert.Contains(t, output, "into the library")
	assert.False(t, s.exists(".skills/my-notes"))
}

func TestApplication_LinkAndUnlink(t *testing.T) {
	s := newSession(t)
	s.write(map[string]string{".claude/skills/clarify/SKILL.md": skillFile("clarify"), ".gemini/config/skills/clarify/SKILL.md": "own"})
	s.mustRun("", "add", "clarify", "--from", "claude")

	linked := s.mustRun("", "link", "clarify", "--to", "codex,antigravity")
	again := s.mustRun("", "link", "clarify", "--to", "codex")
	unlinked := s.mustRun("", "unlink", "clarify", "--from", "codex")
	_, noTarget := s.run("", "link", "clarify")
	_, unknown := s.run("", "link", "clarify", "--to", "cursor")
	_, unknownFrom := s.run("", "unlink", "clarify", "--from", "cursor")
	_, notInLibrary := s.run("", "link", "nope", "--to", "codex")
	_, notInLibraryUnlink := s.run("", "unlink", "nope", "--from", "codex")
	interactive := s.mustRun("2\n", "link", "clarify")
	interactiveUnlink := s.mustRun("2\n", "unlink", "clarify")
	_, cancelled := s.run("\x00", "unlink", "clarify")

	assert.Contains(t, linked, "connect Codex")
	assert.Contains(t, linked, "Antigravity already has its own clarify; skipped")
	assert.Contains(t, again, "clarify is already available to Codex")
	assert.Contains(t, unlinked, "disconnect Codex")
	assert.False(t, s.exists(".agents/skills/clarify"))
	assert.ErrorContains(t, noTarget, "pass it as a flag")
	assert.ErrorContains(t, unknown, "unknown assistant")
	assert.ErrorContains(t, unknownFrom, "unknown assistant")
	assert.ErrorContains(t, notInLibrary, "the library holds no skill")
	assert.ErrorContains(t, notInLibraryUnlink, "the library holds no skill")
	assert.Contains(t, interactive, "connect Codex")
	assert.Contains(t, interactiveUnlink, "disconnect Codex")
	assert.Error(t, cancelled)
}

func TestApplication_Remove(t *testing.T) {
	s := newSession(t)
	s.write(map[string]string{
		".claude/skills/my-notes/SKILL.md": skillFile("my-notes"),
		".claude/skills/other/SKILL.md":    skillFile("other"),
		".claude/skills/third/SKILL.md":    skillFile("third"),
	})
	s.mustRun("", "add", "my-notes")
	s.mustRun("", "add", "other")
	s.mustRun("", "add", "third")

	restored := s.mustRun("", "remove", "my-notes", "--restore")
	_, unconfirmed := s.run("", "remove", "other")
	declined := s.mustRun("n\n", "remove", "other")
	keptAfterDeclining := s.exists(".skills/other")
	deleted := s.mustRun("", "remove", "other", "--yes")
	confirmed := s.mustRun("y\n", "remove", "third")
	_, missing := s.run("", "remove", "nope", "--yes")
	_, broken := s.run("\x00", "remove", "nope")

	assert.Contains(t, restored, "return my-notes to")
	info, err := os.Lstat(s.path(".claude/skills/my-notes"))
	require.NoError(t, err)
	assert.True(t, info.IsDir())
	assert.ErrorContains(t, unconfirmed, "run again with --yes")
	assert.Contains(t, declined, "Nothing changed.")
	assert.True(t, keptAfterDeclining)
	assert.Contains(t, deleted, "delete other from the library")
	assert.Contains(t, confirmed, "delete third from the library")
	assert.ErrorContains(t, missing, "the library holds no skill")
	assert.Error(t, broken)
}

func TestApplication_Sync(t *testing.T) {
	s := newSession(t)

	output := s.mustRun("", "sync", "--dry-run")
	_, err := s.run("", "sync", "extra")

	assert.Contains(t, output, "Everything is in order")
	assert.Error(t, err)
}

func TestApplication_Update(t *testing.T) {
	s := newSession(t)
	none := s.mustRun("", "update")
	url := repository(t, map[string]string{"skills/react/SKILL.md": skillFile("react")})
	work := strings.TrimPrefix(url, "file://")
	s.mustRun("", "add", url, "--yes")
	require.NoError(t, os.WriteFile(filepath.Join(work, "skills/react/SKILL.md"), []byte(skillFile("react")+"v2\n"), 0o644))
	gitCommit(t, work, "commit", "--quiet", "-am", "v2")
	require.NoError(t, os.WriteFile(filepath.Join(s.skillPath("react"), "SKILL.md"), []byte("mine\n"), 0o644))

	kept := s.mustRun("", "update")
	conflict := s.mustRun("d\nx\nk\n", "update", "react")
	overwritten := s.mustRun("o\n", "update")
	upToDate := s.mustRun("", "update", "--overwrite")
	_, notImported := s.run("", "update", "nope")
	_, brokenAnswer := s.run("\x00", "update", "--keep", "nope")

	assert.Contains(t, none, "No skills were imported from repositories.")
	assert.Contains(t, kept, "react was skipped because it has local edits")
	assert.Contains(t, conflict, "Files that differ: SKILL.md")
	assert.Contains(t, conflict, "react kept as you edited it")
	assert.Contains(t, overwritten, "react updated to ")
	assert.Equal(t, skillFile("react")+"v2\n", readFile(t, filepath.Join(s.skillPath("react"), "SKILL.md")))
	assert.Contains(t, upToDate, "react is up to date")
	assert.ErrorContains(t, notImported, "no skill imported from a repository")
	assert.Error(t, brokenAnswer)
}

func TestApplication_UpdateConflictWithoutAnAnswer(t *testing.T) {
	s := newSession(t)
	url := repository(t, map[string]string{"skills/react/SKILL.md": skillFile("react")})
	work := strings.TrimPrefix(url, "file://")
	s.mustRun("", "add", url, "--yes")
	require.NoError(t, os.WriteFile(filepath.Join(work, "skills/react/SKILL.md"), []byte(skillFile("react")+"v2\n"), 0o644))
	gitCommit(t, work, "commit", "--quiet", "-am", "v2")
	require.NoError(t, os.WriteFile(filepath.Join(s.skillPath("react"), "SKILL.md"), []byte("mine\n"), 0o644))
	require.NoError(t, os.RemoveAll(work))

	unreachable := s.mustRun("x", "update")

	assert.Contains(t, unreachable, "could not be reached")
}

func TestApplication_List(t *testing.T) {
	s := newSession(t)
	s.write(map[string]string{
		".claude/skills/clarify/SKILL.md": skillFile("clarify"),
		"work/prd/SKILL.md":               "---\ndescription: Write a PRD\n---\nUse Bash.\n",
	})
	s.mustRun("", "add", "clarify", "--assistants", "codex")
	s.mustRun("", "add", s.path("work/prd"))

	plain := s.mustRun("", "ls")
	missing := s.mustRun("", "ls", "--missing", "codex")
	has := s.mustRun("", "ls", "--assistant", "codex")
	unmanaged := s.mustRun("", "ls", "--unmanaged")
	asJSON := s.mustRun("", "ls", "--json")
	_, invalid := s.run("", "ls", "--missing", "cursor")

	assert.Contains(t, plain, "note: prd: mentions tool names of one assistant: Bash (Claude Code)")
	assert.Regexp(t, `prd\s+□ outside\s+·\s+⚠\s+·`, plain)
	assert.Contains(t, missing, "prd")
	assert.NotContains(t, missing, "clarify")
	assert.Contains(t, has, "clarify")
	assert.NotContains(t, has, "prd")
	assert.Contains(t, unmanaged, "The library is empty.")
	var decoded struct {
		Skills []struct {
			Name       string            `json:"name"`
			Kind       string            `json:"kind"`
			Assistants map[string]string `json:"assistants"`
		} `json:"skills"`
	}
	require.NoError(t, json.Unmarshal([]byte(asJSON), &decoded))
	assert.Equal(t, "clarify", decoded.Skills[0].Name)
	assert.Equal(t, "available", decoded.Skills[0].Assistants["codex"])
	assert.ErrorContains(t, invalid, "unknown assistant")
}

func TestApplication_Configuration(t *testing.T) {
	s := newSession(t)
	s.write(map[string]string{
		".skills/.skillmgr/config.json":   `{"skillDirectories":{"codex":"` + s.path("custom/codex") + `"}}`,
		".claude/skills/clarify/SKILL.md": skillFile("clarify"),
	})

	s.mustRun("", "add", "clarify", "--assistants", "codex")

	assert.Equal(t, s.path(".skills/clarify"), s.linkTarget("custom/codex/clarify"))
}

func TestApplication_ConfigurationErrors(t *testing.T) {
	tests := []struct {
		name          string
		files         map[string]string
		expectedError string
	}{
		{name: "invalid JSON", files: map[string]string{".skills/.skillmgr/config.json": "{"}, expectedError: "is not valid JSON"},
		{name: "unknown assistant", files: map[string]string{".skills/.skillmgr/config.json": `{"skillDirectories":{"cursor":"/x"}}`}, expectedError: "unknown assistant"},
		{name: "unreadable", files: map[string]string{".skills/.skillmgr/config.json/x": "x"}, expectedError: "read"},
		{name: "a relative folder", files: map[string]string{".skills/.skillmgr/config.json": `{"skillDirectories":{"codex":"codex/skills"}}`},
			expectedError: `the Codex folder "codex/skills" must be an absolute path or start with ~/`},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			s := newSession(t)
			s.write(testCase.files)

			_, err := s.run("", "ls")

			assert.ErrorContains(t, err, testCase.expectedError)
		})
	}
}

func TestApplication_HelpWithoutAKeyboard(t *testing.T) {
	output := newSession(t).mustRun("")

	assert.Contains(t, output, "Usage:")
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(content)
}

func TestApplication_InterruptedAnswers(t *testing.T) {
	s := newSession(t)
	s.write(map[string]string{".claude/skills/my-notes/SKILL.md": skillFile("my-notes"), "work/pack/alpha/SKILL.md": skillFile("alpha")})
	url := repository(t, map[string]string{"skills/a/SKILL.md": skillFile("a")})

	_, applyErr := s.run("\n", "add", "my-notes")
	_, folderErr := s.run("\x00", "add", s.path("work/pack"))
	_, repositoryAssistantsErr := s.run("", "add", url, "--assistants", "cursor")

	assert.ErrorContains(t, applyErr, "nobody to ask")
	assert.ErrorContains(t, folderErr, "nobody to ask")
	assert.ErrorContains(t, repositoryAssistantsErr, "unknown assistant")
	assert.False(t, s.exists(".skills/my-notes"))
}

func TestApplication_CorruptRegistry(t *testing.T) {
	s := newSession(t)
	s.write(map[string]string{".skills/.skillmgr/registry.json": "{broken"})

	_, listErr := s.run("", "ls")
	_, syncErr := s.run("", "sync")

	assert.ErrorContains(t, listErr, "not valid JSON")
	assert.ErrorContains(t, syncErr, "not valid JSON")
}

func TestApplication_UpdateConflictAnswersInterrupted(t *testing.T) {
	s := newSession(t)
	url := repository(t, map[string]string{"skills/react/SKILL.md": skillFile("react")})
	work := strings.TrimPrefix(url, "file://")
	s.mustRun("", "add", url, "--yes")
	require.NoError(t, os.WriteFile(filepath.Join(work, "skills/react/SKILL.md"), []byte(skillFile("react")+"v2\n"), 0o644))
	gitCommit(t, work, "commit", "--quiet", "-am", "v2")
	require.NoError(t, os.WriteFile(filepath.Join(s.skillPath("react"), "SKILL.md"), []byte("mine\n"), 0o644))

	_, interrupted := s.run("x", "update")

	assert.ErrorContains(t, interrupted, "nobody to ask")
}

func TestApplication_UpdateOverwriteFails(t *testing.T) {
	s := newSession(t)
	url := repository(t, map[string]string{"skills/react/SKILL.md": skillFile("react")})
	work := strings.TrimPrefix(url, "file://")
	s.mustRun("", "add", url, "--yes")
	require.NoError(t, os.WriteFile(filepath.Join(work, "skills/react/SKILL.md"), []byte("---\nname: react\n---\nno description\n"), 0o644))
	gitCommit(t, work, "commit", "--quiet", "-am", "v2")
	require.NoError(t, os.WriteFile(filepath.Join(s.skillPath("react"), "SKILL.md"), []byte("mine\n"), 0o644))

	_, overwriteErr := s.run("o\n", "update")

	assert.ErrorContains(t, overwriteErr, "no description")
	assert.Equal(t, "mine\n", readFile(t, filepath.Join(s.skillPath("react"), "SKILL.md")))
}

func TestApplication_InteractiveScreen(t *testing.T) {
	s := newSession(t)
	s.write(map[string]string{".claude/skills/my-notes/SKILL.md": skillFile("my-notes")})

	opened := s.mustRun("q")
	command := s.mustRun("q", "tui")

	assert.Contains(t, opened, " skillmgr ")
	assert.Contains(t, command, " skillmgr ")
}

func TestApplication_AddByNameFromInsideAFolderWithThatName(t *testing.T) {
	s := newSession(t)
	s.write(map[string]string{".claude/skills/my-notes/SKILL.md": skillFile("my-notes"), "work/pack/beta/SKILL.md": skillFile("beta")})
	previous, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(s.path(".claude/skills")))
	t.Cleanup(func() { _ = os.Chdir(previous) })

	s.mustRun("", "add", "my-notes")
	require.NoError(t, os.Chdir(s.home))
	relative := s.mustRun("", "add", "work/pack")

	assert.Equal(t, s.path(".skills/my-notes"), s.linkTarget(".claude/skills/my-notes"))
	info, err := os.Lstat(s.path(".skills/my-notes"))
	require.NoError(t, err)
	assert.True(t, info.IsDir(), "my-notes should be moved in as an owned skill, not linked")
	assert.Contains(t, relative, "link beta into the library")
}

func TestApplication_ConfigurationExpandsHome(t *testing.T) {
	s := newSession(t)
	s.write(map[string]string{
		".skills/.skillmgr/config.json":   `{"skillDirectories":{"codex":"~/.codex/skills"}}`,
		".claude/skills/clarify/SKILL.md": skillFile("clarify"),
	})

	s.mustRun("", "add", "clarify", "--assistants", "codex")

	assert.Equal(t, s.path(".skills/clarify"), s.linkTarget(".codex/skills/clarify"))
}

func TestApplication_PathsUnderHomeAreShownWithATilde(t *testing.T) {
	s := newSession(t)
	s.write(map[string]string{".claude/skills/my-notes/SKILL.md": skillFile("my-notes")})

	output := s.mustRun("", "add", "my-notes", "--dry-run")
	_, err := s.run("", "add", "missing", "--from", "codex")

	assert.Contains(t, output, "move ~/.claude/skills/my-notes into the library as ~/.skills/my-notes")
	assert.NotContains(t, output, s.home)
	assert.ErrorContains(t, err, "no assistant has a skill named missing")
}

func TestApplication_ShowsItsVersion(t *testing.T) {
	tests := []struct {
		name          string
		version       string
		moduleVersion string
		expected      string
	}{
		{name: "a version stamped at build time wins", version: "v0.2.0-3-gabc", moduleVersion: "v0.1.0", expected: "skillmgr version v0.2.0-3-gabc\n"},
		{name: "go install reports the module version it fetched", moduleVersion: "v0.1.1", expected: "skillmgr version v0.1.1\n"},
		{name: "a build from a checkout without a stamp is dev", moduleVersion: "(devel)", expected: "skillmgr version dev\n"},
		{name: "without any build information it is dev", expected: "skillmgr version dev\n"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			output := new(bytes.Buffer)
			application, err := newApplication(applicationRequest{
				Context: context.Background(), Version: testCase.version, ModuleVersion: testCase.moduleVersion,
				HomeDirectory: t.TempDir(), Input: strings.NewReader(""), Output: output, GitExecutable: "git",
			})
			require.NoError(t, err)
			application.SetArgs([]string{"--version"})

			require.NoError(t, application.ExecuteContext(context.Background()))

			assert.Equal(t, testCase.expected, output.String())
		})
	}
}
