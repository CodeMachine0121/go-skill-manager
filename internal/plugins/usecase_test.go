package plugins

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

func TestPluginsUseCase_List(t *testing.T) {
	t.Run("lists every plugin with where it came from, its skills, how many each assistant has and its automatic actions", func(t *testing.T) {
		env := newEnvironment(t)
		env.sdd(t, provider.Claude)
		env.tools(t)

		plugins, err := env.useCase.List(context.Background())

		require.NoError(t, err)
		require.Len(t, plugins, 2)
		sdd, tools := plugins[0], plugins[1]
		assert.Equal(t, "sdd-skills", sdd.Name)
		assert.Equal(t, "alice/market", sdd.From)
		assert.Equal(t, []string{"clarify", "prd"}, sdd.Skills)
		assert.Equal(t, map[provider.Assistant]int{provider.Claude: 2, provider.Codex: 0, provider.Antigravity: 0}, sdd.Given)
		assert.Equal(t, []hub.AutomaticActionStatusDto{{Assistant: provider.Claude, State: hub.AutomaticActionsOn}}, sdd.AutomaticActions)
		assert.Equal(t, sddKey, sdd.UpdateSource)
		assert.Equal(t, "tools", tools.Name)
		assert.Equal(t, "installed in Claude Code", tools.From)
		assert.Equal(t, []string{"setup"}, tools.Skills)
		assert.Equal(t, "tools came from a plugin an assistant installed; update it in that assistant", tools.NotUpdatableReason)
	})

	t.Run("a skill held alone is listed under the plugin it came from", func(t *testing.T) {
		env := newEnvironment(t)
		env.review(t)

		plugins, err := env.useCase.List(context.Background())

		require.NoError(t, err)
		require.Len(t, plugins, 1)
		assert.Equal(t, "team/kit", plugins[0].From)
		assert.Equal(t, []string{"review"}, plugins[0].Skills)
		assert.Equal(t, []string{"review"}, plugins[0].HeldAlone)
		assert.Empty(t, plugins[0].Folder)
	})

	t.Run("no plugins when no skill came from a plugin", func(t *testing.T) {
		env := newEnvironment(t)
		source := env.path(".claude/skills/notes")
		writeTree(t, source, map[string]string{"SKILL.md": skillDocument("notes")})
		env.admit(t, hub.AdmissionVo{Name: "notes", Source: source, Placement: hub.PlacementMove,
			Origin: hub.OriginVo{Type: hub.OriginAssistant, Assistant: provider.Claude, Path: source}})

		plugins, err := env.useCase.List(context.Background())

		require.NoError(t, err)
		assert.Empty(t, plugins)
	})

	t.Run("a registry that cannot be read is reported", func(t *testing.T) {
		env := newEnvironment(t)
		writeTree(t, filepath.Dir(env.registry), map[string]string{"registry.json": "{"})

		_, err := env.useCase.List(context.Background())

		assert.ErrorContains(t, err, "load registry")
	})
}

func TestPluginsUseCase_SkillsOf(t *testing.T) {
	env := newEnvironment(t)
	env.sdd(t)

	skills, err := env.useCase.SkillsOf(context.Background(), "sdd-skills")
	require.NoError(t, err)
	assert.Equal(t, hub.PluginSkillsVo{Name: "sdd-skills", Skills: []string{"clarify", "prd"}}, skills)

	_, err = env.useCase.SkillsOf(context.Background(), "ghost")
	assert.EqualError(t, err, "ghost is not a plugin in the library")
}

func TestPluginsUseCase_Remove(t *testing.T) {
	t.Run("removes every skill of the plugin, its folder and its automatic actions", func(t *testing.T) {
		env := newEnvironment(t)
		env.sdd(t, provider.Claude)

		preview, err := env.useCase.Remove(context.Background(), PluginRequest{Plugin: "sdd-skills", DryRun: true})
		require.NoError(t, err)
		assert.NotEmpty(t, preview.Changes)
		assert.True(t, env.inLibrary(t, "clarify"), "a preview changes nothing")

		_, err = env.useCase.Remove(context.Background(), PluginRequest{Plugin: "sdd-skills", Confirmed: true})

		require.NoError(t, err)
		assert.False(t, env.inLibrary(t, "clarify"))
		assert.False(t, env.inLibrary(t, "prd"))
		assert.False(t, exists(env.path(".claude/skills/clarify")))
		assert.False(t, exists(env.path(".claude/skills/prd")))
		assert.False(t, exists(filepath.Join(env.library, "sdd-skills")))
		settings, err := os.ReadFile(env.path(".claude/settings.json"))
		require.NoError(t, err)
		assert.NotContains(t, string(settings), "review.py")
	})

	t.Run("skills held alone go with their plugin", func(t *testing.T) {
		env := newEnvironment(t)
		env.review(t)

		_, err := env.useCase.Remove(context.Background(), PluginRequest{Plugin: "kit", Confirmed: true})

		require.NoError(t, err)
		assert.False(t, env.inLibrary(t, "review"))
		assert.False(t, exists(filepath.Join(env.library, "review")))
	})

	t.Run("a linked skill only leaves the library; its project folder stays", func(t *testing.T) {
		env := newEnvironment(t)
		project := env.path("work", "sdd-skills")
		writeTree(t, project, map[string]string{".claude-plugin/plugin.json": `{"name":"sdd-skills"}`, "skills/prd/SKILL.md": skillDocument("prd")})
		prd := filepath.Join(project, "skills/prd")
		env.admit(t, hub.AdmissionVo{Name: "prd", Source: prd, Placement: hub.PlacementLink, Origin: hub.OriginVo{Type: hub.OriginFolder, Path: prd}})

		_, err := env.useCase.Remove(context.Background(), PluginRequest{Plugin: "sdd-skills"})

		require.NoError(t, err)
		assert.False(t, env.inLibrary(t, "prd"))
		content, err := os.ReadFile(filepath.Join(prd, "SKILL.md"))
		require.NoError(t, err)
		assert.Equal(t, skillDocument("prd"), string(content))
	})

	t.Run("a registry that cannot be read is reported", func(t *testing.T) {
		env := newEnvironment(t)
		writeTree(t, filepath.Dir(env.registry), map[string]string{"registry.json": "{"})

		_, err := env.useCase.Remove(context.Background(), PluginRequest{Plugin: "sdd-skills"})

		assert.ErrorContains(t, err, "load registry")
	})

	t.Run("an unknown plugin is refused and nothing changes", func(t *testing.T) {
		env := newEnvironment(t)
		env.sdd(t)

		_, err := env.useCase.Remove(context.Background(), PluginRequest{Plugin: "ghost", Confirmed: true})

		assert.EqualError(t, err, "ghost is not a plugin in the library")
		assert.True(t, env.inLibrary(t, "clarify"))
	})
}

func TestPluginsUseCase_Give(t *testing.T) {
	codex := []provider.Assistant{provider.Codex}

	t.Run("gives every skill of the plugin to the assistant", func(t *testing.T) {
		env := newEnvironment(t)
		env.sdd(t)

		report, err := env.useCase.Give(context.Background(), PluginAssistantsRequest{Plugin: "sdd-skills", Assistants: codex})

		require.NoError(t, err)
		assert.Contains(t, report.Notes, "Codex runs the automatic actions of sdd-skills only after you trust them in Codex (/hooks)")
		assert.Equal(t, filepath.Join(env.library, "sdd-skills/skills/clarify"), linkTarget(t, env.path(".agents/skills/clarify")))
		assert.Equal(t, filepath.Join(env.library, "sdd-skills/skills/prd"), linkTarget(t, env.path(".agents/skills/prd")))
	})

	t.Run("nothing to give comes back empty", func(t *testing.T) {
		env := newEnvironment(t)
		env.sdd(t, provider.Codex)

		report, err := env.useCase.Give(context.Background(), PluginAssistantsRequest{Plugin: "sdd-skills", Assistants: codex})

		require.NoError(t, err)
		assert.Empty(t, report.Changes)
		assert.Empty(t, report.Skipped)
	})

	t.Run("an unknown plugin is refused", func(t *testing.T) {
		env := newEnvironment(t)

		_, err := env.useCase.Give(context.Background(), PluginAssistantsRequest{Plugin: "ghost", Assistants: codex})

		assert.ErrorIs(t, err, hub.ErrUnknownPlugin)
	})
}

func TestPluginsUseCase_TakeAway(t *testing.T) {
	claude := []provider.Assistant{provider.Claude}

	t.Run("takes every skill of the plugin away from the assistant; the skills stay", func(t *testing.T) {
		env := newEnvironment(t)
		env.sdd(t, provider.Claude)

		_, err := env.useCase.TakeAway(context.Background(), PluginAssistantsRequest{Plugin: "sdd-skills", Assistants: claude})

		require.NoError(t, err)
		assert.False(t, exists(env.path(".claude/skills/clarify")))
		assert.False(t, exists(env.path(".claude/skills/prd")))
		assert.True(t, env.inLibrary(t, "clarify"))
		assert.True(t, env.inLibrary(t, "prd"))
		settings, err := os.ReadFile(env.path(".claude/settings.json"))
		require.NoError(t, err)
		assert.NotContains(t, string(settings), "review.py")
	})

	t.Run("an unknown plugin is refused", func(t *testing.T) {
		env := newEnvironment(t)

		_, err := env.useCase.TakeAway(context.Background(), PluginAssistantsRequest{Plugin: "ghost", Assistants: claude})

		assert.ErrorIs(t, err, hub.ErrUnknownPlugin)
	})
}
