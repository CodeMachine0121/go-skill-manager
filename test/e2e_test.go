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
