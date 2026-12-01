package inventory

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

func states(claude, codex, antigravity State) map[provider.Assistant]State {
	return map[provider.Assistant]State{provider.Claude: claude, provider.Codex: codex, provider.Antigravity: antigravity}
}

func TestInventoryUseCase_Overview(t *testing.T) {
	env := newEnvironment(t)
	env.admit(t, "clarify", skillFile("clarify"), false, provider.Claude, provider.Codex, provider.Antigravity)
	env.admit(t, "prd", "---\ndescription: Write a PRD\n---\nUse Bash.\n", true, provider.Claude)
	env.admit(t, "old-helper", skillFile("old-helper"), false, provider.Claude)
	require.NoError(t, os.RemoveAll(filepath.Join(env.library, "old-helper")))
	env.admit(t, "commit", skillFile("commit"), false)
	writeTree(t, env.path(".agents/skills/commit"), map[string]string{"SKILL.md": skillFile("commit")})
	writeTree(t, env.path(".agents/skills/pdf"), map[string]string{"SKILL.md": skillFile("pdf")})
	require.NoError(t, os.MkdirAll(env.path(".codex/skills"), 0o755))
	require.NoError(t, os.Symlink(env.path("deleted-pdf"), env.path(".codex/skills/pdf")))
	require.NoError(t, os.Symlink(env.path("deleted"), env.path(".agents/skills/gone")))

	overview, err := env.useCase.Overview(context.Background(), OverviewRequest{})

	require.NoError(t, err)
	assert.Equal(t, []AssistantDto{
		{Key: provider.Claude, DisplayName: "Claude Code"}, {Key: provider.Codex, DisplayName: "Codex"}, {Key: provider.Antigravity, DisplayName: "Antigravity"},
	}, overview.Assistants)
	assert.Equal(t, []RowDto{
		{Name: "clarify", Kind: "owned", States: states(StateAvailable, StateAvailable, StateAvailable),
			Path: filepath.Join(env.library, "clarify"), Storage: StorageLibrary, Description: "A skill"},
		{Name: "commit", Kind: "owned", States: states(StateAbsent, StateOwn, StateAbsent),
			Path: filepath.Join(env.library, "commit"), Storage: StorageLibrary, Description: "A skill"},
		{Name: "old-helper", Kind: "owned", States: states(StateBroken, StateAbsent, StateAbsent), Notes: []string{"its SKILL.md cannot be read"},
			Path: filepath.Join(env.library, "old-helper"), Storage: StorageLibrary},
		{Name: "prd", Kind: "linked", States: states(StateAvailable, StateUnusable, StateAbsent),
			Notes: []string{"mentions tool names of one assistant: Bash (Claude Code)"}, Path: env.path("sources", "prd"), Storage: StorageOutside, Description: "Write a PRD"},
	}, overview.Library)
	assert.Equal(t, []RowDto{
		{Name: "gone", States: states(StateAbsent, StateBroken, StateAbsent), Path: env.path(".agents/skills/gone"), Storage: StorageAssistant},
		{Name: "pdf", States: states(StateAbsent, StateOwn, StateAbsent), Path: env.path(".agents/skills/pdf"), Storage: StorageAssistant,
			StoredBy: []provider.Assistant{provider.Codex}, Description: "A skill"},
	}, overview.Unmanaged)
}

func TestInventoryUseCase_OverviewNotesASkillAnAssistantLoadsTwice(t *testing.T) {
	env := newEnvironment(t)
	env.admit(t, "clarify", skillFile("clarify"), false, provider.Codex)
	writeTree(t, env.path(".codex/skills/clarify"), map[string]string{"SKILL.md": skillFile("clarify")})
	writeTree(t, env.path(".agents/skills/pdf"), map[string]string{"SKILL.md": skillFile("pdf")})
	writeTree(t, env.path(".codex/skills/pdf"), map[string]string{"SKILL.md": skillFile("pdf")})

	overview, err := env.useCase.Overview(context.Background(), OverviewRequest{})

	require.NoError(t, err)
	require.Len(t, overview.Library, 1)
	assert.Equal(t, []string{"Codex finds it in 2 places and loads it twice: " + env.path(".agents/skills/clarify") + ", " + env.path(".codex/skills/clarify")},
		overview.Library[0].Notes)
	require.Len(t, overview.Unmanaged, 1)
	assert.Equal(t, []string{"Codex finds it in 2 places and loads it twice: " + env.path(".agents/skills/pdf") + ", " + env.path(".codex/skills/pdf")},
		overview.Unmanaged[0].Notes)
}

func TestInventoryUseCase_OverviewSaysWhereASkillIsStored(t *testing.T) {
	env := newEnvironment(t)
	dotfiles := env.path("dotfiles/claude-skills")
	writeTree(t, filepath.Join(dotfiles, "my-notes"), map[string]string{"SKILL.md": skillFile("my-notes")})
	require.NoError(t, os.MkdirAll(env.path(".claude"), 0o755))
	require.NoError(t, os.Symlink(dotfiles, env.path(".claude/skills")))
	_, err := env.hub.Admit(context.Background(), hub.AdmitRequest{Skills: []hub.AdmissionVo{{
		Name: "my-notes", Source: filepath.Join(dotfiles, "my-notes"), Placement: hub.PlacementLink,
	}}})
	require.NoError(t, err)
	env.admit(t, "clarify", skillFile("clarify"), false)
	env.admit(t, "prd", skillFile("prd"), true)

	overview, err := env.useCase.Overview(context.Background(), OverviewRequest{})

	require.NoError(t, err)
	stored := map[string]Storage{}
	for _, row := range overview.Library {
		stored[row.Name] = row.Storage
		if row.Name == "my-notes" {
			assert.Equal(t, []provider.Assistant{provider.Claude}, row.StoredBy, "a skill folder linked from a dotfiles repository is still Claude's")
		}
	}
	assert.Equal(t, map[string]Storage{"clarify": StorageLibrary, "prd": StorageOutside, "my-notes": StorageAssistant}, stored)
}

func TestInventoryUseCase_Filters(t *testing.T) {
	env := newEnvironment(t)
	env.admit(t, "clarify", skillFile("clarify"), false, provider.Codex)
	env.admit(t, "commit", skillFile("commit"), false)
	env.admit(t, "my-notes", skillFile("my-notes"), false, provider.Claude)
	writeTree(t, env.path(".agents/skills/pdf"), map[string]string{"SKILL.md": skillFile("pdf")})
	writeTree(t, env.path(".claude/skills/draft"), map[string]string{"SKILL.md": skillFile("draft")})
	tests := []struct {
		name              string
		request           OverviewRequest
		expectedLibrary   []string
		expectedUnmanaged []string
	}{
		{name: "only what Codex is missing", request: OverviewRequest{Missing: provider.Codex},
			expectedLibrary: []string{"commit", "my-notes"}, expectedUnmanaged: []string{"draft"}},
		{name: "only what Codex has", request: OverviewRequest{Assistant: provider.Codex},
			expectedLibrary: []string{"clarify"}, expectedUnmanaged: []string{"pdf"}},
		{name: "only skills not in the library", request: OverviewRequest{UnmanagedOnly: true},
			expectedLibrary: []string{}, expectedUnmanaged: []string{"draft", "pdf"}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			overview, err := env.useCase.Overview(context.Background(), testCase.request)

			require.NoError(t, err)
			assert.Equal(t, testCase.expectedLibrary, names(overview.Library))
			assert.Equal(t, testCase.expectedUnmanaged, names(overview.Unmanaged))
		})
	}
}

func TestInventoryUseCase_ConnectionReplacedByTheDeveloperIsBroken(t *testing.T) {
	env := newEnvironment(t)
	env.admit(t, "clarify", skillFile("clarify"), false, provider.Codex)
	require.NoError(t, os.Remove(env.path(".agents/skills/clarify")))
	writeTree(t, env.path(".agents/skills/clarify"), map[string]string{"SKILL.md": skillFile("clarify")})

	overview, err := env.useCase.Overview(context.Background(), OverviewRequest{})

	require.NoError(t, err)
	assert.Equal(t, StateBroken, overview.Library[0].States[provider.Codex])
}

func TestInventoryUseCase_LinkedSkillThatLostItsNameIsUnusableForCodex(t *testing.T) {
	env := newEnvironment(t)
	env.admit(t, "prd", skillFile("prd"), true, provider.Codex)
	require.NoError(t, os.WriteFile(env.path("sources/prd/SKILL.md"), []byte("---\ndescription: Write a PRD\n---\n"), 0o644))

	overview, err := env.useCase.Overview(context.Background(), OverviewRequest{})

	require.NoError(t, err)
	assert.Equal(t, StateUnusable, overview.Library[0].States[provider.Codex])
	assert.Empty(t, overview.Unmanaged)
}

func TestInventoryUseCase_UnrecordedLinkToALinkedSkillIsNotTheAssistantsOwn(t *testing.T) {
	env := newEnvironment(t)
	env.admit(t, "prd", "---\ndescription: Write a PRD\n---\n", true)
	require.NoError(t, os.MkdirAll(env.path(".agents/skills"), 0o755))
	require.NoError(t, os.Symlink(filepath.Join(env.library, "prd"), env.path(".agents/skills/prd")))

	overview, err := env.useCase.Overview(context.Background(), OverviewRequest{})

	require.NoError(t, err)
	assert.Equal(t, StateUnusable, overview.Library[0].States[provider.Codex])
}

func TestInventoryUseCase_Failures(t *testing.T) {
	env := newEnvironment(t)
	writeTree(t, filepath.Join(env.library, hub.MetadataDirectory), map[string]string{"registry.json": "{broken"})
	_, loadErr := env.useCase.Overview(context.Background(), OverviewRequest{})

	env = newEnvironment(t)
	writeTree(t, env.path(".claude/skills/a"), map[string]string{"SKILL.md": "x"})
	require.NoError(t, os.Chmod(env.path(".claude/skills"), 0o000))
	t.Cleanup(func() { _ = os.Chmod(env.path(".claude/skills"), 0o755) })
	_, scanErr := env.useCase.Overview(context.Background(), OverviewRequest{})

	assert.Error(t, loadErr)
	assert.ErrorContains(t, scanErr, "scan assistants")
}

func TestState_Marks(t *testing.T) {
	assert.Equal(t, "✓", StateAvailable.Mark())
	assert.Equal(t, "●", StateOwn.Mark())
	assert.Equal(t, "·", StateAbsent.Mark())
	assert.Equal(t, "⚠", StateUnusable.Mark())
	assert.Equal(t, "✗", StateBroken.Mark())
	assert.True(t, StateOwn.Has())
	assert.False(t, StateBroken.Has())
}

func names(rows []RowDto) []string {
	found := []string{}
	for _, row := range rows {
		found = append(found, row.Name)
	}
	return found
}

func TestInventoryUseCase_OnlyWhatCodexIsMissing(t *testing.T) {
	env := newEnvironment(t)
	env.admit(t, "clarify", skillFile("clarify"), false, provider.Codex)
	env.admit(t, "commit", skillFile("commit"), false)
	env.admit(t, "my-notes", skillFile("my-notes"), false, provider.Claude)

	overview, err := env.useCase.Overview(context.Background(), OverviewRequest{Missing: provider.Codex})

	require.NoError(t, err)
	assert.Equal(t, []string{"commit", "my-notes"}, names(overview.Library))
	assert.Empty(t, overview.Unmanaged)
}

func TestInventoryUseCase_OverviewOfTwoHundredSkillsIsFast(t *testing.T) {
	env := newEnvironment(t)
	admissions := []hub.AdmissionVo{}
	for index := 0; index < 200; index++ {
		name := fmt.Sprintf("skill-%03d", index)
		source := env.path("sources", name)
		writeTree(t, source, map[string]string{"SKILL.md": skillFile(name)})
		admissions = append(admissions, hub.AdmissionVo{Name: name, Source: source, Placement: hub.PlacementCopy,
			Assistants: []provider.Assistant{provider.Claude, provider.Codex, provider.Antigravity}})
	}
	_, err := env.hub.Admit(context.Background(), hub.AdmitRequest{Skills: admissions})
	require.NoError(t, err)

	started := time.Now()
	overview, err := env.useCase.Overview(context.Background(), OverviewRequest{})
	elapsed := time.Since(started)

	require.NoError(t, err)
	assert.Len(t, overview.Library, 200)
	assert.Less(t, elapsed, time.Second)
}
