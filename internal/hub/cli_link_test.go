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

func TestLinkCommand_Plugin(t *testing.T) {
	linking := func(env environment) func(*terminal.Prompter) *cobra.Command {
		return func(prompter *terminal.Prompter) *cobra.Command {
			return NewLinkCommand(env.useCase, sddPlugins(), env.catalog, prompter)
		}
	}

	t.Run("gives every skill of the plugin to the chosen assistants", func(t *testing.T) {
		env := sddGiven(t)

		output, err := execute(t, linking(env), "", "--plugin", "sdd-skills", "--to", "codex")

		require.NoError(t, err)
		assert.NotContains(t, output, "already has every skill")
		assert.Equal(t, filepath.Join(env.library, "sdd-skills/skills/clarify"), linkTarget(t, env.path(".agents/skills/clarify")))
		assert.Equal(t, filepath.Join(env.library, "sdd-skills/skills/prd"), linkTarget(t, env.path(".agents/skills/prd")))
	})

	t.Run("says so when there is nothing to give", func(t *testing.T) {
		env := sddGiven(t, provider.Codex, provider.Antigravity)

		one, err := execute(t, linking(env), "", "--plugin", "sdd-skills", "--to", "codex")
		require.NoError(t, err)
		two, err := execute(t, linking(env), "", "--plugin", "sdd-skills", "--to", "codex,antigravity")
		require.NoError(t, err)

		assert.Contains(t, one, "Codex already has every skill of sdd-skills")
		assert.Contains(t, two, "Codex and Antigravity already have every skill of sdd-skills")
	})

	t.Run("an unknown plugin is refused", func(t *testing.T) {
		env := sddGiven(t)

		_, err := execute(t, linking(env), "", "--plugin", "ghost", "--to", "codex")

		assert.EqualError(t, err, "ghost is not a plugin in the library")
	})

	t.Run("with no assistants named and nobody to ask, nothing is given", func(t *testing.T) {
		env := sddGiven(t)

		_, err := execute(t, linking(env), "", "--plugin", "sdd-skills")

		assert.ErrorIs(t, err, terminal.ErrChoiceRequired)
		assert.False(t, exists(env.path(".agents/skills/clarify")))
	})

	t.Run("one skill is still given by name", func(t *testing.T) {
		env := sddGiven(t)

		_, err := execute(t, linking(env), "", "clarify", "--to", "codex")

		require.NoError(t, err)
		assert.True(t, exists(env.path(".agents/skills/clarify")))
		assert.False(t, exists(env.path(".agents/skills/prd")))
	})
}

func TestUnlinkCommand_Plugin(t *testing.T) {
	unlinking := func(env environment) func(*terminal.Prompter) *cobra.Command {
		return func(prompter *terminal.Prompter) *cobra.Command {
			return NewUnlinkCommand(env.useCase, sddPlugins(), env.catalog, prompter)
		}
	}

	t.Run("takes every skill of the plugin away; they stay in the library", func(t *testing.T) {
		env := sddGiven(t, provider.Claude)

		_, err := execute(t, unlinking(env), "", "--plugin", "sdd-skills", "--from", "claude")

		require.NoError(t, err)
		assert.False(t, exists(env.path(".claude/skills/clarify")))
		assert.False(t, exists(env.path(".claude/skills/prd")))
		assert.Contains(t, env.saved.Skills, "clarify")
		assert.Contains(t, env.saved.Skills, "prd")
	})

	t.Run("says so when the assistant has none of it", func(t *testing.T) {
		env := sddGiven(t)

		output, err := execute(t, unlinking(env), "", "--plugin", "sdd-skills", "--from", "codex")

		require.NoError(t, err)
		assert.Contains(t, output, "Codex has no skill of sdd-skills")
	})

	t.Run("naming a skill and a plugin at once is refused", func(t *testing.T) {
		env := sddGiven(t, provider.Claude)

		_, err := execute(t, unlinking(env), "", "clarify", "--plugin", "sdd-skills", "--from", "claude")

		assert.ErrorIs(t, err, ErrSkillAndPlugin)
		assert.True(t, exists(env.path(".claude/skills/clarify")))
	})

	t.Run("one skill is still taken away by name", func(t *testing.T) {
		env := sddGiven(t, provider.Claude)

		_, err := execute(t, unlinking(env), "", "clarify", "--from", "claude")

		require.NoError(t, err)
		assert.False(t, exists(env.path(".claude/skills/clarify")))
		assert.True(t, exists(env.path(".claude/skills/prd")))
	})
}
