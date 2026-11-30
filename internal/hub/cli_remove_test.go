package hub

import (
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
	"github.com/CodeMachine0121/go-skill-manager/internal/terminal"
)

func TestRemoveCommand_Plugin(t *testing.T) {
	removing := func(env environment) func(*terminal.Prompter) *cobra.Command {
		return func(prompter *terminal.Prompter) *cobra.Command {
			return NewRemoveCommand(env.useCase, sddPlugins(), prompter)
		}
	}
	stillThere := func(t *testing.T, env environment) {
		t.Helper()
		assert.True(t, exists(filepath.Join(env.library, "sdd-skills/skills/clarify")))
		assert.True(t, exists(filepath.Join(env.library, "sdd-skills/skills/prd")))
		assert.True(t, exists(env.path(".claude/skills/clarify")))
	}
	gone := func(t *testing.T, env environment) {
		t.Helper()
		assert.Empty(t, env.saved.Skills)
		assert.False(t, exists(filepath.Join(env.library, "sdd-skills")))
		assert.False(t, exists(env.path(".claude/skills/clarify")))
	}

	t.Run("asks once and removes every skill of the plugin", func(t *testing.T) {
		env := sddGiven(t, provider.Claude)

		output, err := execute(t, removing(env), "y\n", "--plugin", "sdd-skills")

		require.NoError(t, err)
		assert.Contains(t, output, "Remove the 2 skills of sdd-skills from the library and from every assistant?")
		gone(t, env)
	})

	t.Run("answering no changes nothing", func(t *testing.T) {
		env := sddGiven(t, provider.Claude)

		output, err := execute(t, removing(env), "n\n", "--plugin", "sdd-skills")

		require.NoError(t, err)
		assert.Contains(t, output, "Nothing changed.")
		stillThere(t, env)
	})

	t.Run("the no-questions option asks nothing", func(t *testing.T) {
		env := sddGiven(t, provider.Claude)

		output, err := execute(t, removing(env), "", "--plugin", "sdd-skills", "--yes")

		require.NoError(t, err)
		assert.NotContains(t, output, "Remove the 2 skills")
		gone(t, env)
	})

	t.Run("the preview option lists the changes and changes nothing", func(t *testing.T) {
		env := sddGiven(t, provider.Claude)

		output, err := execute(t, removing(env), "", "--plugin", "sdd-skills", "--dry-run")

		require.NoError(t, err)
		assert.Contains(t, output, "delete clarify from the library")
		assert.Contains(t, output, "delete prd from the library")
		stillThere(t, env)
	})

	t.Run("with nobody to answer, nothing is removed and the message says how to proceed", func(t *testing.T) {
		env := sddGiven(t, provider.Claude)

		_, err := execute(t, removing(env), "", "--plugin", "sdd-skills")

		assert.ErrorIs(t, err, ErrConfirmationRequired)
		assert.ErrorContains(t, err, "(run again with --yes)")
		stillThere(t, env)
	})

	t.Run("an unknown plugin is refused", func(t *testing.T) {
		env := sddGiven(t, provider.Claude)

		_, err := execute(t, removing(env), "", "--plugin", "ghost", "--yes")

		assert.EqualError(t, err, "ghost is not a plugin in the library")
		stillThere(t, env)
	})

	t.Run("naming a skill and a plugin at once is refused", func(t *testing.T) {
		env := sddGiven(t, provider.Claude)

		_, err := execute(t, removing(env), "", "clarify", "--plugin", "sdd-skills", "--yes")

		assert.EqualError(t, err, "name a skill or a plugin, not both")
		stillThere(t, env)
	})

	t.Run("naming neither is refused", func(t *testing.T) {
		env := sddGiven(t, provider.Claude)

		_, err := execute(t, removing(env), "", "--yes")

		assert.ErrorIs(t, err, ErrNothingNamed)
	})

	t.Run("a whole plugin cannot be returned", func(t *testing.T) {
		env := sddGiven(t, provider.Claude)

		_, err := execute(t, removing(env), "", "--plugin", "sdd-skills", "--restore")

		assert.ErrorIs(t, err, ErrRestorePlugin)
		stillThere(t, env)
	})

	t.Run("one skill is still removed by name", func(t *testing.T) {
		env := sddGiven(t, provider.Claude)

		output, err := execute(t, removing(env), "y\n", "clarify")

		require.NoError(t, err)
		assert.Contains(t, output, "Remove clarify from the library and from every assistant?")
		assert.NotContains(t, env.saved.Skills, "clarify")
		assert.Contains(t, env.saved.Skills, "prd")
	})
}
