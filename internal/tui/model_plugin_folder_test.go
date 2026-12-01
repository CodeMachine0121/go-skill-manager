package tui

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/gitimport"
)

func TestScreen_MarksASkillMissingAFile(t *testing.T) {
	s := newScreen(t, nil)
	s.admit("red-green")
	require.NoError(t, os.MkdirAll(filepath.Join(s.skillPath("red-green"), "scripts"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(s.skillPath("red-green"), "scripts/a.sh"), []byte("source ../../helper.sh\n"), 0o644))
	s.press("r")

	view := s.view()

	assert.Contains(t, view, "! will not find ../helper.sh")
	assert.Contains(t, view, "1 need attention")
}

func TestScreen_UpdateShowsSharedFiles(t *testing.T) {
	s := newScreen(t, nil)
	tools := gitRepository(t, "team/tools", map[string]string{"skills/alpha/SKILL.md": skillFile("alpha"), "lib/common.sh": "v1"})
	ctx := context.Background()
	preview, err := s.deps.GitImport.Fetch(ctx, gitimport.FetchRequest{Reference: tools})
	require.NoError(t, err)
	_, err = s.deps.GitImport.Import(ctx, gitimport.ImportRequest{Preview: preview})
	require.NoError(t, err)
	commitFiles(t, tools, map[string]string{"lib/common.sh": "v2"})
	s.press("r")

	s.press("U", "enter")
	changes := s.view()
	s.press("enter")

	assert.Regexp(t, `shared files of tools\s+will be updated: lib/common.sh`, changes)
	assert.Equal(t, "v2", readFileAt(t, filepath.Join(s.home, ".skills", "tools", "lib/common.sh")))
}

func TestScreen_ImportAsksForAnotherPluginFolderName(t *testing.T) {
	s := newScreen(t, nil)
	alice := gitRepository(t, "alice/tools", map[string]string{"skills/saw/SKILL.md": skillFile("saw")})
	bob := gitRepository(t, "bob/tools", map[string]string{"skills/hammer/SKILL.md": skillFile("hammer")})
	preview, err := s.deps.GitImport.Fetch(context.Background(), gitimport.FetchRequest{Reference: alice})
	require.NoError(t, err)
	_, err = s.deps.GitImport.Import(context.Background(), gitimport.ImportRequest{Preview: preview})
	require.NoError(t, err)
	s.press("r", "g")
	s.typeText(bob)
	s.press("enter", "enter", "enter")
	asking := s.view()
	s.press("enter")
	empty := s.view()
	s.press("esc")
	back := s.view()
	s.press("enter")
	s.typeText("tools-bob")
	s.press("enter")
	review := s.view()
	s.press("enter")

	assert.Contains(t, asking, "Keep this plugin's skills in folder:")
	assert.Contains(t, asking, "the library already uses this folder name")
	assert.Contains(t, empty, "Type a folder name first")
	assert.Contains(t, back, "Link the imported skills to:")
	assert.Contains(t, review, "clone tools-bob into")
	assert.Equal(t, filepath.Join(s.home, ".skills", "tools-bob", "skills/hammer"), s.skillPath("hammer"))
	assert.DirExists(t, filepath.Join(s.home, ".skills", "tools-bob", ".git"), "the plugin folder is a git clone")
}

func readFileAt(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(content)
}
