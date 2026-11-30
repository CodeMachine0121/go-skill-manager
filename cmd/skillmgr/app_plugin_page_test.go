package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sddSession imports clarify and prd from the repository team/sdd-skills, kept in the plugin folder sdd-skills.
func sddSession(t *testing.T) session {
	t.Helper()
	s := newSession(t)
	s.mustRun("", "add", repositoryNamed(t, "team/sdd-skills", map[string]string{
		"skills/clarify/SKILL.md": skillFile("clarify"), "skills/prd/SKILL.md": skillFile("prd"),
	}), "--yes")
	require.True(t, s.inLibrary("clarify"))
	require.True(t, s.inLibrary("prd"))
	return s
}

func TestApplication_PluginOnTheCommandLine(t *testing.T) {
	t.Run("gives a plugin to an assistant and takes it away again", func(t *testing.T) {
		s := sddSession(t)

		s.mustRun("", "link", "--plugin", "sdd-skills", "--to", "codex")
		assert.Equal(t, s.skillPath("clarify"), s.linkTarget(".agents/skills/clarify"))
		assert.Equal(t, s.skillPath("prd"), s.linkTarget(".agents/skills/prd"))

		s.mustRun("", "unlink", "--plugin", "sdd-skills", "--from", "codex")
		assert.False(t, s.exists(".agents/skills/clarify"))
		assert.False(t, s.exists(".agents/skills/prd"))
		assert.True(t, s.inLibrary("clarify"))
		assert.True(t, s.inLibrary("prd"))
	})

	t.Run("removes a plugin after one question", func(t *testing.T) {
		s := sddSession(t)

		output := s.mustRun("y\n", "remove", "--plugin", "sdd-skills")

		assert.Contains(t, output, "Remove the 2 skills of sdd-skills from the library and from every assistant?")
		assert.False(t, s.inLibrary("clarify"))
		assert.False(t, s.inLibrary("prd"))
		assert.False(t, s.exists(".skills/sdd-skills"))
	})

	t.Run("refuses an unknown plugin, and a skill and a plugin at once", func(t *testing.T) {
		s := sddSession(t)

		_, unknown := s.run("", "remove", "--plugin", "ghost", "--yes")
		_, both := s.run("", "remove", "clarify", "--plugin", "sdd-skills", "--yes")

		assert.ErrorContains(t, unknown, "ghost is not a plugin in the library")
		assert.ErrorContains(t, both, "name a skill or a plugin, not both")
		assert.True(t, s.inLibrary("clarify"))
		assert.True(t, s.inLibrary("prd"))
	})
}

func TestApplication_RepositoryPluginByOwnerAndRepository(t *testing.T) {
	s := sddSession(t)

	s.mustRun("", "link", "--plugin", "team/sdd-skills", "--to", "codex")
	assert.True(t, s.exists(".agents/skills/clarify"))
	s.mustRun("", "unlink", "--plugin", "team/sdd-skills", "--from", "codex")
	assert.False(t, s.exists(".agents/skills/clarify"))
	s.mustRun("", "remove", "--plugin", "team/sdd-skills", "--yes")

	assert.False(t, s.inLibrary("clarify"))
	assert.False(t, s.inLibrary("prd"))
}
