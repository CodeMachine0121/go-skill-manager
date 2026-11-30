// Package test runs the skillmgr binary end to end against a temporary home directory.
package test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var binary string

func TestMain(m *testing.M) {
	directory, err := os.MkdirTemp("", "skillmgr-e2e")
	if err != nil {
		panic(err)
	}
	binary = filepath.Join(directory, "skillmgr")
	_, file, _, _ := runtime.Caller(0)
	arguments := []string{"build", "-o", binary}
	if os.Getenv("GOCOVERDIR") != "" {
		arguments = append(arguments, "-cover", "-coverpkg=./...")
	}
	build := exec.Command("go", append(arguments, "./cmd/skillmgr")...)
	build.Dir = filepath.Dir(filepath.Dir(file))
	if output, err := build.CombinedOutput(); err != nil {
		panic(string(output))
	}
	code := m.Run()
	_ = os.RemoveAll(directory)
	os.Exit(code)
}

// skillmgr runs the binary with home as $HOME and returns combined output and exit code.
func skillmgr(t *testing.T, home string, arguments ...string) (string, int) {
	t.Helper()
	command := exec.Command(binary, arguments...)
	command.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "GOCOVERDIR=" + os.Getenv("GOCOVERDIR")}
	output, err := command.CombinedOutput()
	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		return string(output), exitError.ExitCode()
	}
	require.NoError(t, err)
	return string(output), 0
}

func write(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func TestEndToEnd_TakeInShareListAndReturn(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, ".claude/skills/my-notes/SKILL.md"), "---\ndescription: Personal notes\n---\nBody\n")

	added, addCode := skillmgr(t, home, "add", "my-notes", "--assistants", "codex,antigravity")
	listed, listCode := skillmgr(t, home, "ls")
	codexContent, readErr := os.ReadFile(filepath.Join(home, ".agents/skills/my-notes/SKILL.md"))
	returned, removeCode := skillmgr(t, home, "remove", "my-notes", "--restore")
	info, statErr := os.Lstat(filepath.Join(home, ".claude/skills/my-notes"))

	assert.Equal(t, 0, addCode, added)
	assert.Contains(t, added, "connect Codex")
	assert.Equal(t, 0, listCode, listed)
	assert.Contains(t, listed, "my-notes")
	assert.Contains(t, listed, "✓")
	require.NoError(t, readErr)
	assert.Equal(t, "---\nname: my-notes\ndescription: Personal notes\n---\nBody\n", string(codexContent))
	assert.Equal(t, 0, removeCode, returned)
	require.NoError(t, statErr)
	assert.True(t, info.IsDir())
	assert.NoFileExists(t, filepath.Join(home, ".agents/skills/my-notes/SKILL.md"))
}

func TestEndToEnd_Failures(t *testing.T) {
	tests := []struct {
		name           string
		home           func(t *testing.T) string
		arguments      []string
		expectedOutput string
	}{
		{name: "an unknown skill", home: func(t *testing.T) string { return t.TempDir() }, arguments: []string{"add", "missing"},
			expectedOutput: "no assistant has a skill named missing"},
		{name: "no home directory", home: func(*testing.T) string { return "" }, arguments: []string{"ls"},
			expectedOutput: "cannot resolve home directory"},
		{name: "a broken configuration", home: func(t *testing.T) string {
			home := t.TempDir()
			write(t, filepath.Join(home, ".skills/.skillmgr/config.json"), "{")
			return home
		}, arguments: []string{"ls"}, expectedOutput: "is not valid JSON"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			output, code := skillmgr(t, testCase.home(t), testCase.arguments...)

			assert.Equal(t, 1, code)
			assert.Contains(t, output, testCase.expectedOutput)
		})
	}
}

func TestEndToEnd_VersionAndHelp(t *testing.T) {
	home := t.TempDir()

	version, versionCode := skillmgr(t, home, "--version")
	help, helpCode := skillmgr(t, home)

	assert.Equal(t, 0, versionCode)
	assert.True(t, strings.HasPrefix(version, "skillmgr version "))
	assert.Equal(t, 0, helpCode)
	assert.Contains(t, help, "Usage:")
}

// files lists every path under root, relative to it.
func files(t *testing.T, root string) map[string]bool {
	t.Helper()
	found := map[string]bool{}
	require.NoError(t, filepath.Walk(root, func(path string, _ os.FileInfo, err error) error {
		if err == nil {
			relative, _ := filepath.Rel(root, path)
			found[relative] = true
		}
		return err
	}))
	return found
}

func TestEndToEnd_ImportedContentIsNeverRunAndWritesStayInPlace(t *testing.T) {
	home := t.TempDir()
	marker := filepath.Join(t.TempDir(), "executed")
	repository := filepath.Join(t.TempDir(), "team", "tools")
	write(t, filepath.Join(repository, "skills/setup/SKILL.md"), "---\nname: setup\ndescription: Set up\n---\nRun scripts/install.sh\n")
	write(t, filepath.Join(repository, "skills/setup/scripts/install.sh"), "#!/bin/sh\ntouch "+marker+"\n")
	require.NoError(t, os.Chmod(filepath.Join(repository, "skills/setup/scripts/install.sh"), 0o755))
	write(t, filepath.Join(repository, "commands/hook.md"), "---\ndescription: Hook\n---\n$(touch "+marker+")\n")
	write(t, filepath.Join(repository, "plugin.json"), `{"name":"tools"}`)
	write(t, filepath.Join(repository, "hooks/hooks.json"), `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"touch `+marker+`"}]}]}}`)
	for _, arguments := range [][]string{{"init", "--quiet"}, {"add", "."}, {"commit", "--quiet", "-m", "initial"}} {
		command := exec.Command("git", append([]string{"-C", repository}, arguments...)...)
		command.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@e", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@e", "GIT_CONFIG_GLOBAL=/dev/null")
		output, err := command.CombinedOutput()
		require.NoError(t, err, string(output))
	}
	write(t, filepath.Join(home, "work/local/notes/SKILL.md"), "---\nname: notes\ndescription: Notes\n---\n")
	write(t, filepath.Join(home, "Documents/keep.txt"), "untouched")
	before := files(t, home)

	outputs := []string{}
	for _, arguments := range [][]string{
		{"add", "file://" + repository, "--assistants", "all", "--yes"},
		{"add", filepath.Join(home, "work/local"), "--assistants", "claude", "--yes"},
		{"ls"}, {"sync"}, {"update"},
	} {
		output, code := skillmgr(t, home, arguments...)
		require.Equal(t, 0, code, output)
		outputs = append(outputs, output)
	}

	assert.NoFileExists(t, marker)
	allowed := []string{".skills", ".claude", ".agents", ".gemini", ".codex"}
	for path := range files(t, home) {
		if before[path] {
			continue
		}
		top := strings.Split(path, string(filepath.Separator))[0]
		assert.Contains(t, allowed, top, "unexpected write outside the library and assistant folders: %s", path)
	}
	content, err := os.ReadFile(filepath.Join(home, "Documents/keep.txt"))
	require.NoError(t, err)
	assert.Equal(t, "untouched", string(content))
	assert.Contains(t, outputs[0], "turn on in Claude Code, for tools: when a session starts")
	settings, err := os.ReadFile(filepath.Join(home, ".claude/settings.json"))
	require.NoError(t, err)
	assert.Contains(t, string(settings), "touch "+marker, "the automatic action is set up, never run")
	assert.Contains(t, outputs[0], "only after you trust them in Codex")
}
