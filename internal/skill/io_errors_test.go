package skill

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func withoutPermissions(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.Chmod(path, 0o000))
	t.Cleanup(func() { _ = os.Chmod(path, 0o755) })
}

func TestFolderDomain_IOFailures(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"locked/SKILL.md": "x", "hidden/inner/file": "x", "ok/SKILL.md": "x"})
	withoutPermissions(t, filepath.Join(root, "locked", "SKILL.md"))
	withoutPermissions(t, filepath.Join(root, "hidden", "inner"))

	_, documentErr := NewFolderDomain(filepath.Join(root, "locked")).Document()
	_, readErr := NewFolderDomain(filepath.Join(root, "locked")).ContentHash()
	_, walkErr := NewFolderDomain(filepath.Join(root, "hidden")).ContentHash()
	_, leftErr := NewFolderDomain(filepath.Join(root, "gone")).ChangedFiles(NewFolderDomain(filepath.Join(root, "ok")))
	_, rightErr := NewFolderDomain(filepath.Join(root, "ok")).ChangedFiles(NewFolderDomain(filepath.Join(root, "gone")))

	assert.Error(t, documentErr)
	assert.NotErrorIs(t, documentErr, ErrMissingDocument)
	assert.Error(t, readErr)
	assert.Error(t, walkErr)
	assert.Error(t, leftErr)
	assert.Error(t, rightErr)
}

func TestFolderDomain_InsideVersionControlOfMissingFolder(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{".git/HEAD": "x"})

	assert.True(t, NewFolderDomain(filepath.Join(root, "not-yet-created")).InsideVersionControl())
}

func TestSourceTreeDomain_IOFailures(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string
		arrange func(t *testing.T, root string)
	}{
		{
			name:    "an unreadable folder in a collection",
			files:   map[string]string{"skills/a/SKILL.md": "x", "skills/locked/x": "x"},
			arrange: func(t *testing.T, root string) { withoutPermissions(t, filepath.Join(root, "skills", "locked")) },
		},
		{
			name:    "an unreadable folder in a bundle",
			files:   map[string]string{"plugin.json": `{"name":"b"}`, "skills/locked/x": "x"},
			arrange: func(t *testing.T, root string) { withoutPermissions(t, filepath.Join(root, "skills", "locked")) },
		},
		{
			name:  "commands is a file, not a folder",
			files: map[string]string{"plugin.json": `{"name":"b"}`, "commands": "x"},
		},
		{
			name:    "an unreadable command",
			files:   map[string]string{"plugin.json": `{"name":"b"}`, "commands/go.md": "x"},
			arrange: func(t *testing.T, root string) { withoutPermissions(t, filepath.Join(root, "commands", "go.md")) },
		},
		{
			name: "a marketplace bundle with a broken command",
			files: map[string]string{
				".claude-plugin/marketplace.json": `{"plugins":[{"source":"./one"}]}`,
				"one/commands/bad.md":             "---\nname: [x\n---\n",
			},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			root := t.TempDir()
			writeTree(t, root, testCase.files)
			if testCase.arrange != nil {
				testCase.arrange(t, root)
			}

			_, err := NewSourceTreeDomain(root).Inspect()

			assert.Error(t, err)
		})
	}
}
