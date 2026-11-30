package hub

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

// sddGiven is a library holding clarify and prd of sdd-skills, with its automatic actions, given to assistants.
func sddGiven(t *testing.T, assistants ...provider.Assistant) environment {
	t.Helper()
	env := newEnvironment(t, RegistryRecord{}).withAutomaticActions()
	root := sddPluginWithHooks(t, env, reviewHooks)
	_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{
		sddAdmission(root, "clarify", assistants...), sddAdmission(root, "prd", assistants...),
	}})
	require.NoError(t, err)
	return env.reloaded(t).withAutomaticActions()
}

func sddSkills() []string {
	return []string{"clarify", "prd"}
}

func TestLibraryUseCase_RemoveSkills(t *testing.T) {
	t.Run("removes every skill, its connections, its automatic actions and the plugin folder", func(t *testing.T) {
		env := sddGiven(t, provider.Claude)
		settings := env.path(".claude/settings.json")

		preview, err := env.useCase.RemoveSkills(context.Background(), SkillsRemovalRequest{Skills: sddSkills(), DryRun: true})
		require.NoError(t, err)
		assert.Len(t, containing(preview.Changes, "delete clarify from the library"), 1)
		assert.Len(t, containing(preview.Changes, "delete prd from the library", "plugin folder sdd-skills"), 1)
		assert.Len(t, containing(preview.Changes, "disconnect Claude Code", ".claude/skills/clarify"), 1)
		assert.Len(t, containing(preview.Changes, "disconnect Claude Code", ".claude/skills/prd"), 1)
		assert.Len(t, containing(preview.Changes, "turn off", "sdd-skills", "Claude Code"), 1)
		assert.True(t, exists(env.path(".claude/skills/clarify")), "a preview changes nothing")
		assert.NotEmpty(t, claudeHandlers(t, settings))

		_, err = env.useCase.RemoveSkills(context.Background(), SkillsRemovalRequest{Skills: sddSkills(), Confirmed: true})
		require.NoError(t, err)

		assert.Empty(t, env.saved.Skills)
		assert.Empty(t, env.saved.Connections)
		assert.Empty(t, env.saved.Plugins)
		assert.False(t, exists(env.path(".claude/skills/clarify")))
		assert.False(t, exists(env.path(".claude/skills/prd")))
		assert.Empty(t, claudeHandlers(t, settings))
		assert.False(t, exists(filepath.Join(env.library, "sdd-skills")))
	})

	t.Run("a linked skill only leaves the library and its folder stays", func(t *testing.T) {
		env := newEnvironment(t, RegistryRecord{})
		project := env.path("work", "sdd-skills", "skills", "prd")
		writeTree(t, project, map[string]string{"SKILL.md": skillDocumentNamed("prd")})
		_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{
			{Name: "prd", Source: project, Placement: PlacementLink, Origin: OriginVo{Type: OriginFolder, Path: project}},
		}})
		require.NoError(t, err)
		env = env.reloaded(t)

		_, err = env.useCase.RemoveSkills(context.Background(), SkillsRemovalRequest{Skills: []string{"prd"}})

		require.NoError(t, err, "a linked skill needs no confirmation: nothing is deleted")
		assert.NotContains(t, env.saved.Skills, "prd")
		assert.Equal(t, skillDocumentNamed("prd"), readFile(t, filepath.Join(project, "SKILL.md")))
		assert.False(t, exists(filepath.Join(env.library, "prd")))
	})

	t.Run("a skill held alone is deleted", func(t *testing.T) {
		env := newEnvironment(t, RegistryRecord{})
		source := env.path("download", "kit", "skills", "review")
		writeTree(t, source, map[string]string{"SKILL.md": skillDocumentNamed("review")})
		_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{{Name: "review", Source: source,
			Placement: PlacementCopy, Origin: OriginVo{Type: OriginRepository, Repository: "https://github.com/team/kit.git"}}}})
		require.NoError(t, err)
		env = env.reloaded(t)

		_, err = env.useCase.RemoveSkills(context.Background(), SkillsRemovalRequest{Skills: []string{"review"}, Confirmed: true})

		require.NoError(t, err)
		assert.NotContains(t, env.saved.Skills, "review")
		assert.False(t, exists(filepath.Join(env.library, "review")))
	})

	t.Run("deleting owned skills needs confirmation", func(t *testing.T) {
		env := sddGiven(t, provider.Claude)

		_, err := env.useCase.RemoveSkills(context.Background(), SkillsRemovalRequest{Skills: sddSkills()})

		assert.ErrorIs(t, err, ErrConfirmationRequired)
		assert.True(t, exists(filepath.Join(env.library, "sdd-skills/skills/clarify")))
		assert.True(t, exists(env.path(".claude/skills/prd")))
	})

	t.Run("a skill the library does not hold is refused and nothing changes", func(t *testing.T) {
		env := sddGiven(t, provider.Claude)

		_, err := env.useCase.RemoveSkills(context.Background(), SkillsRemovalRequest{Skills: []string{"clarify", "ghost"}, Confirmed: true})

		assert.ErrorIs(t, err, ErrSkillNotInLibrary)
		assert.True(t, exists(filepath.Join(env.library, "sdd-skills/skills/clarify")))
		assert.True(t, exists(env.path(".claude/skills/clarify")))
	})

	t.Run("a step failing part-way undoes every change", func(t *testing.T) {
		env := sddGiven(t, provider.Claude, provider.Codex)
		lockDirectory(t, env.path(".agents/skills"))

		_, err := env.useCase.RemoveSkills(context.Background(), SkillsRemovalRequest{Skills: sddSkills(), Confirmed: true})

		assert.ErrorIs(t, err, ErrChangeFailed)
		folder := filepath.Join(env.library, "sdd-skills")
		assert.Equal(t, skillDocumentNamed("clarify"), readFile(t, filepath.Join(folder, "skills/clarify/SKILL.md")))
		assert.Equal(t, skillDocumentNamed("prd"), readFile(t, filepath.Join(folder, "skills/prd/SKILL.md")))
		assert.Equal(t, filepath.Join(folder, "skills/clarify"), linkTarget(t, env.path(".claude/skills/clarify")))
		assert.Equal(t, filepath.Join(folder, "skills/prd"), linkTarget(t, env.path(".claude/skills/prd")))
		assert.NotEmpty(t, claudeHandlers(t, env.path(".claude/settings.json")))
	})
}

func TestLibraryUseCase_ConnectSkills(t *testing.T) {
	codex := []provider.Assistant{provider.Codex}

	t.Run("gives every skill and the plugin's automatic actions in one change", func(t *testing.T) {
		env := sddGiven(t)

		preview, err := env.useCase.ConnectSkills(context.Background(), SkillsConnectionRequest{Skills: sddSkills(), Assistants: codex, DryRun: true})
		require.NoError(t, err)
		assert.Len(t, containing(preview.Changes, "connect Codex", ".agents/skills/clarify"), 1)
		assert.Len(t, containing(preview.Changes, "connect Codex", ".agents/skills/prd"), 1)
		assert.Len(t, containing(preview.Changes, "turn on in Codex", "sdd-skills"), 1)
		assert.Len(t, containing(preview.Notes, "Codex runs the automatic actions of sdd-skills only after you trust them"), 1)
		assert.False(t, exists(env.path(".agents/skills/clarify")), "a preview changes nothing")

		_, err = env.useCase.ConnectSkills(context.Background(), SkillsConnectionRequest{Skills: sddSkills(), Assistants: codex})
		require.NoError(t, err)

		folder := filepath.Join(env.library, "sdd-skills")
		assert.Equal(t, filepath.Join(folder, "skills/clarify"), linkTarget(t, env.path(".agents/skills/clarify")))
		assert.Equal(t, filepath.Join(folder, "skills/prd"), linkTarget(t, env.path(".agents/skills/prd")))
	})

	t.Run("only the missing skills are given", func(t *testing.T) {
		env := sddGiven(t)
		_, err := env.useCase.Connect(context.Background(), ConnectionRequest{Skill: "clarify", Assistants: codex})
		require.NoError(t, err)
		env = env.reloaded(t).withAutomaticActions()
		clarifyLink := linkTarget(t, env.path(".agents/skills/clarify"))

		report, err := env.useCase.ConnectSkills(context.Background(), SkillsConnectionRequest{Skills: sddSkills(), Assistants: codex})

		require.NoError(t, err)
		assert.Len(t, containing(report.Changes, "connect Codex", ".agents/skills/prd"), 1)
		assert.Empty(t, containing(report.Changes, "clarify"))
		assert.Empty(t, report.Skipped)
		assert.Equal(t, clarifyLink, linkTarget(t, env.path(".agents/skills/clarify")))
		assert.Equal(t, filepath.Join(env.library, "sdd-skills/skills/prd"), linkTarget(t, env.path(".agents/skills/prd")))
	})

	t.Run("nothing to give comes back as an empty report", func(t *testing.T) {
		env := sddGiven(t, provider.Codex)
		before := *env.saved

		report, err := env.useCase.ConnectSkills(context.Background(), SkillsConnectionRequest{Skills: sddSkills(), Assistants: codex})

		require.NoError(t, err)
		assert.Empty(t, report.Changes)
		assert.Empty(t, report.Skipped)
		assert.Equal(t, before, *env.saved)
		env.registry.AssertNotCalled(t, "Save", mock.Anything, mock.Anything)
	})

	t.Run("a skill the assistant has its own copy of is skipped with the reason", func(t *testing.T) {
		env := sddGiven(t)
		writeTree(t, env.path(".agents/skills/prd"), map[string]string{"SKILL.md": "mine"})

		report, err := env.useCase.ConnectSkills(context.Background(), SkillsConnectionRequest{Skills: sddSkills(), Assistants: codex})

		require.NoError(t, err)
		assert.Equal(t, filepath.Join(env.library, "sdd-skills/skills/clarify"), linkTarget(t, env.path(".agents/skills/clarify")))
		assert.Equal(t, []SkippedDto{{Subject: "prd", Reason: "Codex already has its own prd; skipped"}}, report.Skipped)
		assert.Equal(t, "mine", readFile(t, env.path(".agents/skills/prd/SKILL.md")))
	})

	t.Run("a skill the library does not hold is refused", func(t *testing.T) {
		env := sddGiven(t)

		_, err := env.useCase.ConnectSkills(context.Background(), SkillsConnectionRequest{Skills: []string{"ghost"}, Assistants: codex})

		assert.ErrorIs(t, err, ErrSkillNotInLibrary)
	})
}

func TestLibraryUseCase_DisconnectSkills(t *testing.T) {
	claude := []provider.Assistant{provider.Claude}

	t.Run("takes every skill and the plugin's automatic actions away; the skills stay", func(t *testing.T) {
		env := sddGiven(t, provider.Claude)
		settings := env.path(".claude/settings.json")

		report, err := env.useCase.DisconnectSkills(context.Background(), SkillsDisconnectionRequest{Skills: sddSkills(), Assistants: claude})

		require.NoError(t, err)
		assert.Len(t, containing(report.Changes, "turn off", "sdd-skills", "Claude Code"), 1)
		assert.False(t, exists(env.path(".claude/skills/clarify")))
		assert.False(t, exists(env.path(".claude/skills/prd")))
		assert.Empty(t, claudeHandlers(t, settings))
		assert.Contains(t, env.saved.Skills, "clarify")
		assert.Contains(t, env.saved.Skills, "prd")
		assert.True(t, exists(filepath.Join(env.library, "sdd-skills/skills/prd/SKILL.md")))
	})

	t.Run("a skill the assistant does not have is left out quietly", func(t *testing.T) {
		env := sddGiven(t)
		_, err := env.useCase.Connect(context.Background(), ConnectionRequest{Skill: "clarify", Assistants: claude})
		require.NoError(t, err)
		env = env.reloaded(t).withAutomaticActions()

		report, err := env.useCase.DisconnectSkills(context.Background(), SkillsDisconnectionRequest{Skills: sddSkills(), Assistants: claude})

		require.NoError(t, err)
		assert.Empty(t, report.Skipped)
		assert.False(t, exists(env.path(".claude/skills/clarify")))
	})

	t.Run("nothing to take away comes back as an empty report", func(t *testing.T) {
		env := sddGiven(t)
		before := *env.saved

		report, err := env.useCase.DisconnectSkills(context.Background(), SkillsDisconnectionRequest{Skills: sddSkills(), Assistants: claude})

		require.NoError(t, err)
		assert.Empty(t, report.Changes)
		assert.Empty(t, report.Skipped)
		assert.Equal(t, before, *env.saved)
		env.registry.AssertNotCalled(t, "Save", mock.Anything, mock.Anything)
	})

	t.Run("a skill the library does not hold is refused", func(t *testing.T) {
		env := sddGiven(t)

		_, err := env.useCase.DisconnectSkills(context.Background(), SkillsDisconnectionRequest{Skills: []string{"ghost"}, Assistants: claude})

		assert.ErrorIs(t, err, ErrSkillNotInLibrary)
	})
}

// lockDirectory makes path read-only for the rest of the test, so nothing inside it can be removed.
func lockDirectory(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.Chmod(path, 0o555))
	t.Cleanup(func() { _ = os.Chmod(path, 0o755) })
}
