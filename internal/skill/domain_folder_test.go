package skill

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFolderDomain_Document(t *testing.T) {
	tests := []struct {
		name          string
		files         map[string]string
		expectedName  string
		expectedError error
	}{
		{name: "reads SKILL.md", files: map[string]string{"SKILL.md": "---\nname: prd\ndescription: d\n---\n"}, expectedName: "prd"},
		{name: "a folder without SKILL.md", files: map[string]string{"README.md": "x"}, expectedError: ErrMissingDocument},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			root := t.TempDir()
			writeTree(t, root, testCase.files)

			document, err := NewFolderDomain(root).Document()

			if testCase.expectedError != nil {
				assert.ErrorIs(t, err, testCase.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.expectedName, document.Name())
		})
	}
}

func TestFolderDomain_ContentHash(t *testing.T) {
	tests := []struct {
		name          string
		left          map[string]string
		right         map[string]string
		expectedEqual bool
	}{
		{name: "identical content hashes equally", left: map[string]string{"SKILL.md": "a", "scripts/run.sh": "x"}, right: map[string]string{"SKILL.md": "a", "scripts/run.sh": "x"}, expectedEqual: true},
		{name: "an edited file changes the hash", left: map[string]string{"SKILL.md": "a"}, right: map[string]string{"SKILL.md": "b"}, expectedEqual: false},
		{name: "a renamed file changes the hash", left: map[string]string{"SKILL.md": "a", "x.md": "1"}, right: map[string]string{"SKILL.md": "a", "y.md": "1"}, expectedEqual: false},
		{name: "version-control data is ignored", left: map[string]string{"SKILL.md": "a"}, right: map[string]string{"SKILL.md": "a", ".git/HEAD": "ref"}, expectedEqual: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			left, right := t.TempDir(), t.TempDir()
			writeTree(t, left, testCase.left)
			writeTree(t, right, testCase.right)

			leftHash, err := NewFolderDomain(left).ContentHash()
			require.NoError(t, err)
			rightHash, err := NewFolderDomain(right).ContentHash()
			require.NoError(t, err)

			assert.Equal(t, testCase.expectedEqual, leftHash == rightHash)
		})
	}
}

func TestFolderDomain_ContentHashFollowsInnerLinksByTarget(t *testing.T) {
	left, right := t.TempDir(), t.TempDir()
	writeTree(t, left, map[string]string{"SKILL.md": "a"})
	writeTree(t, right, map[string]string{"SKILL.md": "a"})
	require.NoError(t, os.Symlink("one", filepath.Join(left, "link")))
	require.NoError(t, os.Symlink("two", filepath.Join(right, "link")))

	leftHash, err := NewFolderDomain(left).ContentHash()
	require.NoError(t, err)
	rightHash, err := NewFolderDomain(right).ContentHash()
	require.NoError(t, err)

	assert.NotEqual(t, leftHash, rightHash)
}

func TestFolderDomain_ContentHashOfMissingFolder(t *testing.T) {
	_, err := NewFolderDomain(filepath.Join(t.TempDir(), "gone")).ContentHash()

	assert.Error(t, err)
}

func TestFolderDomain_ChangedFiles(t *testing.T) {
	left, right := t.TempDir(), t.TempDir()
	writeTree(t, left, map[string]string{"SKILL.md": "a", "same.md": "s", "only-left.md": "l"})
	writeTree(t, right, map[string]string{"SKILL.md": "b", "same.md": "s", "only-right.md": "r"})

	changed, err := NewFolderDomain(left).ChangedFiles(NewFolderDomain(right))

	require.NoError(t, err)
	assert.Equal(t, []string{"SKILL.md", "only-left.md", "only-right.md"}, changed)
}

func TestFolderDomain_InsideVersionControl(t *testing.T) {
	tests := []struct {
		name     string
		files    map[string]string
		folder   string
		expected bool
	}{
		{name: "a skill inside a project with .git", files: map[string]string{".git/HEAD": "x", "skills/prd/SKILL.md": "x"}, folder: "skills/prd", expected: true},
		{name: "a standalone skill folder", files: map[string]string{"skills/prd/SKILL.md": "x"}, folder: "skills/prd", expected: false},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			root := t.TempDir()
			writeTree(t, root, testCase.files)

			assert.Equal(t, testCase.expected, NewFolderDomain(filepath.Join(root, testCase.folder)).InsideVersionControl())
		})
	}
}

func TestFolderDomain_Name(t *testing.T) {
	tests := []struct {
		name     string
		files    map[string]string
		expected string
	}{
		{name: "the stated name wins", files: map[string]string{"gamma-folder/SKILL.md": "---\nname: gamma\ndescription: d\n---\n"}, expected: "gamma"},
		{name: "the folder name without a stated name", files: map[string]string{"gamma-folder/SKILL.md": "---\ndescription: d\n---\n"}, expected: "gamma-folder"},
		{name: "the folder name when SKILL.md is missing", files: map[string]string{"gamma-folder/README.md": "x"}, expected: "gamma-folder"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			root := t.TempDir()
			writeTree(t, root, testCase.files)

			assert.Equal(t, testCase.expected, NewFolderDomain(filepath.Join(root, "gamma-folder")).Name())
		})
	}
}
