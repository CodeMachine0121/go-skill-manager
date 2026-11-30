package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func toolsRepository(t *testing.T, owner, skill string) string {
	t.Helper()
	return repositoryNamed(t, owner+"/tools", map[string]string{
		"skills/" + skill + "/SKILL.md": skillFile(skill), "lib/common.sh": "echo " + owner,
	})
}

func TestApplication_APluginFolderNameThatIsTaken(t *testing.T) {
	t.Run("nobody to ask: nothing changes and the option is named", func(t *testing.T) {
		s := newSession(t)
		s.mustRun("", "add", toolsRepository(t, "alice", "saw"), "--yes")

		output, err := s.run("", "add", toolsRepository(t, "bob", "hammer"), "--yes")

		assert.ErrorContains(t, err, "--plugin-as")
		assert.False(t, s.inLibrary("hammer"), output)
		assert.Equal(t, "echo alice", readFile(t, s.path(".skills/tools/lib/common.sh")))
	})
	t.Run("at a terminal: asked for another folder name", func(t *testing.T) {
		s := newSession(t)
		s.mustRun("", "add", toolsRepository(t, "alice", "saw"), "--yes")

		output := s.mustRun("\n\ntools-bob\ny\n", "add", toolsRepository(t, "bob", "hammer"))

		assert.Contains(t, output, "Keep this plugin's skills in which library folder instead?")
		assert.Equal(t, s.path(".skills/tools-bob/skills/hammer"), s.skillPath("hammer"))
		assert.Equal(t, "echo bob", readFile(t, s.path(".skills/tools-bob/lib/common.sh")))
	})
	t.Run("at a terminal: no answer changes nothing", func(t *testing.T) {
		s := newSession(t)
		s.mustRun("", "add", toolsRepository(t, "alice", "saw"), "--yes")

		output := s.mustRun("\n\n\n", "add", toolsRepository(t, "bob", "hammer"))

		assert.Contains(t, output, "Nothing changed.")
		assert.False(t, s.inLibrary("hammer"))
	})
	t.Run("at a terminal: the answers run out", func(t *testing.T) {
		s := newSession(t)
		s.mustRun("", "add", toolsRepository(t, "alice", "saw"), "--yes")

		_, err := s.run("\n\n", "add", toolsRepository(t, "bob", "hammer"))

		assert.Error(t, err)
		assert.False(t, s.inLibrary("hammer"))
	})
	t.Run("given on the command line", func(t *testing.T) {
		s := newSession(t)
		s.mustRun("", "add", toolsRepository(t, "alice", "saw"), "--yes")

		s.mustRun("", "add", toolsRepository(t, "bob", "hammer"), "--yes", "--plugin-as", "tools-bob")

		assert.Equal(t, s.path(".skills/tools-bob/skills/hammer"), s.skillPath("hammer"))
	})
}

// heldAloneFrom writes a library that holds clarify on its own, imported from url before plugin folders existed.
func (s session) heldAloneFrom(url string) {
	s.t.Helper()
	s.write(map[string]string{".skills/clarify/SKILL.md": "edited by the developer\n"})
	registry := map[string]any{
		"version": 1,
		"skills": map[string]any{"clarify": map[string]any{
			"kind": "owned", "origin": map[string]any{"type": "repository", "repository": url, "subpath": "skills/clarify"},
		}},
		"connections": []any{map[string]any{"skill": "clarify", "assistant": "claude", "path": s.path(".claude/skills/clarify")}},
	}
	content, err := json.Marshal(registry)
	require.NoError(s.t, err)
	s.write(map[string]string{".skills/.skillmgr/registry.json": string(content)})
	require.NoError(s.t, os.MkdirAll(s.path(".claude/skills"), 0o755))
	require.NoError(s.t, os.Symlink(s.path(".skills/clarify"), s.path(".claude/skills/clarify")))
}

func TestApplication_Regroup(t *testing.T) {
	sdd := func(t *testing.T) string {
		t.Helper()
		return repositoryNamed(t, "team/sdd", map[string]string{
			"skills/clarify/SKILL.md": skillFile("clarify"), "skills/prd/SKILL.md": skillFile("prd"), "scripts/jev_client.py": "client",
		})
	}

	t.Run("declined at a terminal", func(t *testing.T) {
		s := newSession(t)
		s.heldAloneFrom(sdd(t))

		output := s.mustRun("n\n", "regroup")

		assert.Contains(t, output, "move clarify from ~/.skills/clarify to ~/.skills/sdd/skills/clarify")
		assert.Contains(t, output, "Nothing changed.")
		assert.True(t, s.exists(".skills/clarify/SKILL.md"))
	})
	t.Run("without a terminal and without --yes", func(t *testing.T) {
		s := newSession(t)
		s.heldAloneFrom(sdd(t))

		output := s.mustRun("", "regroup")

		assert.Contains(t, output, "Nothing changed: pass --yes")
		assert.True(t, s.exists(".skills/clarify/SKILL.md"))
	})
	t.Run("a preview", func(t *testing.T) {
		s := newSession(t)
		s.heldAloneFrom(sdd(t))

		s.mustRun("", "regroup", "--dry-run")

		assert.True(t, s.exists(".skills/clarify/SKILL.md"))
	})
	t.Run("confirmed", func(t *testing.T) {
		s := newSession(t)
		s.heldAloneFrom(sdd(t))

		output := s.mustRun("y\n", "regroup")

		assert.Contains(t, output, "Moved: clarify")
		assert.Equal(t, "edited by the developer\n", readFile(t, s.path(".skills/sdd/skills/clarify/SKILL.md")))
		assert.Equal(t, "client", readFile(t, s.path(".skills/sdd/scripts/jev_client.py")))
		assert.Equal(t, s.path(".skills/sdd/skills/clarify"), s.linkTarget(".claude/skills/clarify"))
	})
	t.Run("with --yes and a source that cannot be reached", func(t *testing.T) {
		s := newSession(t)
		s.heldAloneFrom("file://" + filepath.Join(t.TempDir(), "gone"))

		output := s.mustRun("", "regroup", "--yes")

		assert.Contains(t, output, "clarify stays where it is: its repository could not be reached")
		assert.Contains(t, output, "Nothing to move")
	})
}

func TestApplication_UpdateAsksAboutEditedSharedFiles(t *testing.T) {
	s := newSession(t)
	url := repositoryNamed(t, "team/sdd", map[string]string{"skills/clarify/SKILL.md": skillFile("clarify"), "scripts/jev_client.py": "v1"})
	s.mustRun("", "add", url, "--yes")
	client := s.path(".skills/sdd/scripts/jev_client.py")
	require.NoError(t, os.WriteFile(client, []byte("mine"), 0o644))
	work := strings.TrimPrefix(url, "file://")
	require.NoError(t, os.WriteFile(filepath.Join(work, "scripts/jev_client.py"), []byte("v2"), 0o644))
	gitCommit(t, work, "commit", "--quiet", "-am", "v2")

	kept := s.mustRun("k\n", "update")
	keptContent := readFile(t, client)
	overwritten := s.mustRun("o\n", "update")

	assert.Contains(t, kept, "the shared files of sdd have local edits and a newer version in the repository")
	assert.Contains(t, kept, "the shared files of sdd kept as you edited them")
	assert.Equal(t, "mine", keptContent)
	assert.Contains(t, overwritten, "the shared files of sdd were updated: scripts/jev_client.py")
	assert.Equal(t, 1, strings.Count(overwritten, "clarify is up to date"), "answering about the shared files reports only them")
	assert.Equal(t, "v2", readFile(t, client))
}

func TestApplication_ListTellsWhichFilesASkillWillNotFind(t *testing.T) {
	s := newSession(t)
	s.write(map[string]string{
		".claude/skills/contract/SKILL.md":             skillFile("contract"),
		".claude/skills/contract/scripts/jev_audit.py": "sys.path.insert(0, str(Path(__file__).resolve().parents[3] / \"scripts\"))\n",
	})
	s.mustRun("", "add", "contract", "--yes")

	output := s.mustRun("", "ls")

	assert.Contains(t, output, "contract will not find ../../scripts")
}

func TestApplication_ListNotesScriptsThatCannotBeRead(t *testing.T) {
	s := newSession(t)
	s.write(map[string]string{".claude/skills/contract/SKILL.md": skillFile("contract"), ".claude/skills/contract/run.sh": "echo"})
	s.mustRun("", "add", "contract", "--yes")
	script := s.path(".skills/contract/run.sh")
	require.NoError(t, os.Chmod(script, 0o000))
	t.Cleanup(func() { _ = os.Chmod(script, 0o644) })

	output := s.mustRun("", "ls")

	assert.Contains(t, output, "note: contract: its scripts cannot be read")
}
