package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewAddInputVo(t *testing.T) {
	home := t.TempDir()
	canonicalHome, err := filepath.EvalSymlinks(home)
	require.NoError(t, err)
	workingDirectory := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(workingDirectory, "clarify"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(workingDirectory, "My_Folder"), 0o755))
	t.Chdir(workingDirectory)
	canonicalWorking, err := filepath.EvalSymlinks(workingDirectory)
	require.NoError(t, err)

	tests := []struct {
		name     string
		input    string
		expected AddInputVo
	}{
		{name: "empty picks from unmanaged skills", input: "", expected: AddInputVo{Kind: AddInputUnmanaged}},
		{name: "bare valid skill name stays a name even when a local folder shares it", input: "clarify", expected: AddInputVo{Kind: AddInputName, Value: "clarify"}},
		{name: "explicit relative path is a path", input: "./clarify", expected: AddInputVo{Kind: AddInputPath, Value: filepath.Join(canonicalWorking, "clarify")}},
		{name: "nonexistent explicit relative path stays a path", input: "./missing", expected: AddInputVo{Kind: AddInputPath, Value: filepath.Join(canonicalWorking, "missing")}},
		{name: "dot is the current folder", input: ".", expected: AddInputVo{Kind: AddInputPath, Value: canonicalWorking}},
		{name: "double dot is the parent folder", input: "..", expected: AddInputVo{Kind: AddInputPath, Value: filepath.Dir(canonicalWorking)}},
		{name: "parent relative path resolves against parent", input: "../kit", expected: AddInputVo{Kind: AddInputPath, Value: filepath.Join(filepath.Dir(canonicalWorking), "kit")}},
		{name: "bare tilde expands to home", input: "~", expected: AddInputVo{Kind: AddInputPath, Value: canonicalHome}},
		{name: "home-relative path expands against home", input: "~/skills/kit", expected: AddInputVo{Kind: AddInputPath, Value: filepath.Join(canonicalHome, "skills/kit")}},
		{name: "absolute path stays absolute", input: filepath.Join(canonicalHome, "some-kit"), expected: AddInputVo{Kind: AddInputPath, Value: filepath.Join(canonicalHome, "some-kit")}},
		{name: "existing non-skill-name folder is a path", input: "My_Folder", expected: AddInputVo{Kind: AddInputPath, Value: filepath.Join(canonicalWorking, "My_Folder")}},
		{name: "owner/repo shorthand is a repository", input: "vercel-labs/agent-skills", expected: AddInputVo{Kind: AddInputRepository, Value: "vercel-labs/agent-skills"}},
		{name: "web URL is a repository", input: "https://github.com/owner/repo/tree/main/skills", expected: AddInputVo{Kind: AddInputRepository, Value: "https://github.com/owner/repo/tree/main/skills"}},
		{name: "ssh URL is a repository", input: "git@github.com:owner/repo.git", expected: AddInputVo{Kind: AddInputRepository, Value: "git@github.com:owner/repo.git"}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			actual := NewAddInputVo(testCase.input, canonicalHome)
			if actual.Kind == AddInputPath && filepath.IsAbs(actual.Value) {
				if resolved, evalErr := filepath.EvalSymlinks(actual.Value); evalErr == nil {
					actual.Value = resolved
				} else if resolvedParent, parentErr := filepath.EvalSymlinks(filepath.Dir(actual.Value)); parentErr == nil {
					actual.Value = filepath.Join(resolvedParent, filepath.Base(actual.Value))
				}
			}
			assert.Equal(t, testCase.expected, actual)
		})
	}
}
