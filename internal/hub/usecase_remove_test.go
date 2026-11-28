package hub

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func useRecord(env environment, record RegistryRecord) {
	env.registry.ExpectedCalls[0].ReturnArguments = mock.Arguments{record, nil}
}

func TestLibraryUseCase_RemoveReturnsAMovedSkill(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	hubPath := filepath.Join(env.library, "my-notes")
	origin := env.path(".claude/skills/my-notes")
	codexPath := env.path(".agents/skills/my-notes")
	writeTree(t, hubPath, map[string]string{"SKILL.md": completeSkill})
	link(t, hubPath, origin)
	link(t, hubPath, codexPath)
	useRecord(env, RegistryRecord{
		Skills: map[string]SkillRecord{"my-notes": {Kind: "owned", Origin: OriginRecord{Type: "assistant", Assistant: "claude", Path: origin}}},
		Connections: []ConnectionRecord{
			{Skill: "my-notes", Assistant: "claude", Path: origin},
			{Skill: "my-notes", Assistant: "codex", Path: codexPath},
		},
	})

	_, err := env.useCase.Remove(context.Background(), RemovalRequest{Skill: "my-notes", Restore: true})

	require.NoError(t, err)
	assert.True(t, isRealDirectory(t, origin))
	assert.Equal(t, completeSkill, readFile(t, filepath.Join(origin, "SKILL.md")))
	assert.False(t, exists(codexPath))
	assert.False(t, exists(hubPath))
	assert.Empty(t, env.saved.Skills)
	assert.Empty(t, env.saved.Connections)
}

func TestLibraryUseCase_RemoveReturnsALinkedReference(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	writeTree(t, env.path("work/notes"), map[string]string{"SKILL.md": completeSkill})
	project, err := filepath.EvalSymlinks(env.path("work/notes"))
	require.NoError(t, err)
	hubPath := filepath.Join(env.library, "my-notes")
	origin := env.path(".claude/skills/my-notes")
	link(t, project, hubPath)
	link(t, hubPath, origin)
	useRecord(env, RegistryRecord{
		Skills:      map[string]SkillRecord{"my-notes": {Kind: "linked", Target: project, Origin: OriginRecord{Type: "assistant", Assistant: "claude", Path: origin}}},
		Connections: []ConnectionRecord{{Skill: "my-notes", Assistant: "claude", Path: origin}},
	})

	_, err = env.useCase.Remove(context.Background(), RemovalRequest{Skill: "my-notes", Restore: true})

	require.NoError(t, err)
	assert.Equal(t, project, linkTarget(t, origin))
	assert.False(t, exists(hubPath))
	assert.Equal(t, completeSkill, readFile(t, filepath.Join(project, "SKILL.md")))
}

func TestLibraryUseCase_RemoveDiscardsAnImportedSkill(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	hubPath := filepath.Join(env.library, "react-best-practices")
	claudePath := env.path(".claude/skills/react-best-practices")
	writeTree(t, hubPath, map[string]string{"SKILL.md": "x"})
	link(t, hubPath, claudePath)
	useRecord(env, RegistryRecord{
		Skills:      map[string]SkillRecord{"react-best-practices": {Kind: "owned", Origin: OriginRecord{Type: "repository"}}},
		Connections: []ConnectionRecord{{Skill: "react-best-practices", Assistant: "claude", Path: claudePath}},
	})

	report, err := env.useCase.Remove(context.Background(), RemovalRequest{Skill: "react-best-practices", Confirmed: true})

	require.NoError(t, err)
	assert.False(t, exists(hubPath))
	assert.False(t, exists(claudePath))
	trash, _ := os.ReadDir(filepath.Join(env.library, MetadataDirectory, "trash"))
	assert.Empty(t, trash)
	assert.Empty(t, env.saved.Skills)
	assert.Equal(t, []string{
		"disconnect Claude Code: remove " + claudePath,
		"delete react-best-practices from the library",
	}, report.Changes)
}

func TestLibraryUseCase_RemoveALinkedSkillKeepsTheProject(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	project := env.path("work/sdd/skills/prd")
	hubPath := filepath.Join(env.library, "prd")
	writeTree(t, project, map[string]string{"SKILL.md": "project"})
	link(t, project, hubPath)
	useRecord(env, RegistryRecord{Skills: map[string]SkillRecord{"prd": {Kind: "linked", Target: project}}})

	report, err := env.useCase.Remove(context.Background(), RemovalRequest{Skill: "prd"})

	require.NoError(t, err)
	assert.Equal(t, []string{"remove prd from the library (its folder " + project + " is kept)"}, report.Changes)
	assert.False(t, exists(hubPath))
	assert.Equal(t, "project", readFile(t, filepath.Join(project, "SKILL.md")))
}

func TestLibraryUseCase_RemoveRefusals(t *testing.T) {
	tests := []struct {
		name          string
		record        func(env environment) RegistryRecord
		arrange       func(t *testing.T, env environment)
		request       RemovalRequest
		expectedError error
	}{
		{
			name: "the original place is now taken",
			record: func(env environment) RegistryRecord {
				return RegistryRecord{Skills: map[string]SkillRecord{"my-notes": {Kind: "owned",
					Origin: OriginRecord{Type: "assistant", Assistant: "claude", Path: env.path(".claude/skills/my-notes")}}}}
			},
			arrange: func(t *testing.T, env environment) {
				writeTree(t, env.path(".claude/skills/my-notes"), map[string]string{"SKILL.md": "someone else"})
			},
			request:       RemovalRequest{Skill: "my-notes", Restore: true},
			expectedError: ErrOriginOccupied,
		},
		{
			name: "removing an owned skill without confirmation",
			record: func(env environment) RegistryRecord {
				return RegistryRecord{Skills: map[string]SkillRecord{"my-notes": {Kind: "owned"}}}
			},
			request:       RemovalRequest{Skill: "my-notes"},
			expectedError: ErrConfirmationRequired,
		},
		{
			name: "returning a skill that did not come from an assistant",
			record: func(env environment) RegistryRecord {
				return RegistryRecord{Skills: map[string]SkillRecord{"my-notes": {Kind: "owned", Origin: OriginRecord{Type: "repository"}}}}
			},
			request:       RemovalRequest{Skill: "my-notes", Restore: true},
			expectedError: ErrNothingToRestore,
		},
		{
			name:          "removing a skill the library does not hold",
			record:        func(env environment) RegistryRecord { return RegistryRecord{} },
			request:       RemovalRequest{Skill: "my-notes"},
			expectedError: ErrSkillNotInLibrary,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := newEnvironment(t, RegistryRecord{})
			useRecord(env, testCase.record(env))
			writeTree(t, env.library, map[string]string{"my-notes/SKILL.md": completeSkill})
			if testCase.arrange != nil {
				testCase.arrange(t, env)
			}

			_, err := env.useCase.Remove(context.Background(), testCase.request)

			assert.ErrorIs(t, err, testCase.expectedError)
			assert.Equal(t, completeSkill, readFile(t, filepath.Join(env.library, "my-notes/SKILL.md")))
			env.registry.AssertNotCalled(t, "Save", mock.Anything, mock.Anything)
		})
	}
}

func TestLibraryUseCase_RemovePreviewAndMissingFolder(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	writeTree(t, env.library, map[string]string{"kept/SKILL.md": "x"})
	useRecord(env, RegistryRecord{Skills: map[string]SkillRecord{"kept": {Kind: "owned"}, "gone": {Kind: "owned"}}})

	preview, previewErr := env.useCase.Remove(context.Background(), RemovalRequest{Skill: "kept", DryRun: true})
	_, goneErr := env.useCase.Remove(context.Background(), RemovalRequest{Skill: "gone", Confirmed: true})

	require.NoError(t, previewErr)
	require.NoError(t, goneErr)
	assert.Equal(t, []string{"delete kept from the library"}, preview.Changes)
	assert.True(t, exists(filepath.Join(env.library, "kept")))
	assert.NotContains(t, env.saved.Skills, "gone")
}

func TestLibraryUseCase_RemoveLeavesItemsItDidNotCreate(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	hubPath := filepath.Join(env.library, "clarify")
	antigravityPath := env.path(".gemini/config/skills/clarify")
	writeTree(t, hubPath, map[string]string{"SKILL.md": clarifySkill})
	writeTree(t, antigravityPath, map[string]string{"SKILL.md": "Antigravity's own"})
	useRecord(env, RegistryRecord{
		Skills:      map[string]SkillRecord{"clarify": {Kind: "owned"}},
		Connections: []ConnectionRecord{{Skill: "clarify", Assistant: "antigravity", Path: antigravityPath}},
	})

	_, err := env.useCase.Remove(context.Background(), RemovalRequest{Skill: "clarify", Confirmed: true})

	require.NoError(t, err)
	assert.Equal(t, "Antigravity's own", readFile(t, filepath.Join(antigravityPath, "SKILL.md")))
	assert.False(t, exists(hubPath))
}

func TestLibraryUseCase_RestoreASkillLinkedInPlace(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	original := env.path(".claude/skills/dotfile-skill")
	writeTree(t, original, map[string]string{"SKILL.md": completeSkill})
	resolved, err := filepath.EvalSymlinks(original)
	require.NoError(t, err)
	hubPath := filepath.Join(env.library, "dotfile-skill")
	codexPath := env.path(".agents/skills/dotfile-skill")
	link(t, resolved, hubPath)
	link(t, hubPath, codexPath)
	useRecord(env, RegistryRecord{
		Skills: map[string]SkillRecord{"dotfile-skill": {Kind: "linked", Target: resolved,
			Origin: OriginRecord{Type: "assistant", Assistant: "claude", Path: original}}},
		Connections: []ConnectionRecord{{Skill: "dotfile-skill", Assistant: "codex", Path: codexPath}},
	})

	report, err := env.useCase.Remove(context.Background(), RemovalRequest{Skill: "dotfile-skill", Restore: true})

	require.NoError(t, err)
	assert.Contains(t, report.Changes, "remove dotfile-skill from the library (it stays at "+original+")")
	assert.True(t, isRealDirectory(t, original))
	assert.False(t, exists(hubPath))
	assert.False(t, exists(codexPath))
}

func TestLibraryUseCase_RemoveIsNotBlockedByLeftoverTrash(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	writeTree(t, env.library, map[string]string{
		"clarify/SKILL.md": clarifySkill, ".skillmgr/trash/clarify/leftover": "x", ".skillmgr/trash/clarify-1/leftover": "x",
	})
	useRecord(env, libraryWithClarify())

	_, err := env.useCase.Remove(context.Background(), RemovalRequest{Skill: "clarify", Confirmed: true})

	require.NoError(t, err)
	assert.False(t, exists(filepath.Join(env.library, "clarify")))
}
