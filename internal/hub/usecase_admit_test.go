package hub

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

func TestLibraryUseCase_AdmitMovesAStandaloneSkill(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	original := env.path(".claude/skills/my-notes")
	writeTree(t, original, map[string]string{"SKILL.md": completeSkill, "scripts/run.sh": "echo"})

	report, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{{
		Name: "my-notes", Source: original, Placement: PlacementMove,
		Origin:          OriginVo{Type: OriginAssistant, Assistant: provider.Claude, Path: original},
		OriginAssistant: provider.Claude, OriginPath: original, Assistants: []provider.Assistant{provider.Claude},
	}}})

	require.NoError(t, err)
	hubPath := filepath.Join(env.library, "my-notes")
	assert.True(t, isRealDirectory(t, hubPath))
	assert.Equal(t, completeSkill, readFile(t, filepath.Join(hubPath, "SKILL.md")))
	assert.Equal(t, "echo", readFile(t, filepath.Join(hubPath, "scripts/run.sh")))
	assert.Equal(t, hubPath, linkTarget(t, original))
	assert.Equal(t, completeSkill, readFile(t, filepath.Join(original, "SKILL.md")))
	assert.Equal(t, string(KindOwned), env.saved.Skills["my-notes"].Kind)
	assert.Equal(t, OriginRecord{Type: "assistant", Assistant: "claude", Path: original, ContentHash: env.saved.Skills["my-notes"].Origin.ContentHash}, env.saved.Skills["my-notes"].Origin)
	assert.NotEmpty(t, env.saved.Skills["my-notes"].Origin.ContentHash)
	assert.Equal(t, []ConnectionRecord{{Skill: "my-notes", Assistant: "claude", Path: original}}, env.saved.Connections)
	assert.Equal(t, []string{
		"move " + original + " into the library as " + hubPath,
		"connect Claude Code: " + original + " → " + hubPath,
	}, report.Changes)
}

func TestLibraryUseCase_AdmitLinksAReferenceAndKeepsTheProject(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	project := env.path("work/notes")
	writeTree(t, project, map[string]string{"SKILL.md": completeSkill})
	reference := env.path(".claude/skills/my-notes")
	link(t, project, reference)

	_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{{
		Name: "my-notes", Source: project, Placement: PlacementLink,
		Origin:          OriginVo{Type: OriginAssistant, Assistant: provider.Claude, Path: reference},
		OriginAssistant: provider.Claude, OriginPath: reference,
	}}})

	require.NoError(t, err)
	hubPath := filepath.Join(env.library, "my-notes")
	assert.Equal(t, project, linkTarget(t, hubPath))
	assert.Equal(t, hubPath, linkTarget(t, reference))
	assert.Equal(t, completeSkill, readFile(t, filepath.Join(project, "SKILL.md")))
	assert.Equal(t, SkillRecord{Kind: "linked", Target: project, Origin: OriginRecord{Type: "assistant", Assistant: "claude", Path: reference}}, env.saved.Skills["my-notes"])
}

func TestLibraryUseCase_AdmitLinksAProjectSkillSoEditsShowImmediately(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	project := env.path("work/sdd")
	writeTree(t, project, map[string]string{".git/HEAD": "x", "skills/prd/SKILL.md": "---\nname: prd\ndescription: Write a PRD\n---\n"})
	source := filepath.Join(project, "skills/prd")

	_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{{
		Name: "prd", Source: source, Placement: PlacementLink, Origin: OriginVo{Type: OriginFolder, Path: source},
	}}})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(source, "SKILL.md"), []byte("---\nname: prd\ndescription: Edited\n---\n"), 0o644))

	assert.Equal(t, "---\nname: prd\ndescription: Edited\n---\n", readFile(t, filepath.Join(env.library, "prd", "SKILL.md")))
	assert.Equal(t, "", env.saved.Skills["prd"].Origin.ContentHash)
}

func TestLibraryUseCase_AdmitCopiesABundleSkillWithoutConnectingIt(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	bundled := env.path(".claude/plugins/cache/m/tool/1.0/skills/review-pr")
	writeTree(t, bundled, map[string]string{"SKILL.md": "---\nname: review-pr\ndescription: Review\n---\n"})

	_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{{
		Name: "review-pr", Source: bundled, Placement: PlacementCopy,
		Origin: OriginVo{Type: OriginBundle, Assistant: provider.Claude, Path: bundled},
	}}})

	require.NoError(t, err)
	assert.True(t, isRealDirectory(t, filepath.Join(env.library, "review-pr")))
	assert.True(t, isRealDirectory(t, bundled))
	assert.False(t, exists(env.path(".claude/skills/review-pr")))
	assert.Empty(t, env.saved.Connections)
}

func TestLibraryUseCase_AdmitConnectsRequestedAssistants(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	source := env.path("downloads/clarify")
	writeTree(t, source, map[string]string{"SKILL.md": "---\nname: clarify\ndescription: Clarify\n---\n"})

	_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{{
		Name: "clarify", Source: source, Placement: PlacementCopy, Origin: OriginVo{Type: OriginFolder, Path: source},
		Assistants: []provider.Assistant{provider.Codex, provider.Antigravity},
	}}})

	require.NoError(t, err)
	hubPath := filepath.Join(env.library, "clarify")
	assert.Equal(t, hubPath, linkTarget(t, env.path(".agents/skills/clarify")))
	assert.Equal(t, hubPath, linkTarget(t, env.path(".gemini/config/skills/clarify")))
	assert.Len(t, env.saved.Connections, 2)
}

func TestLibraryUseCase_AdmitDocumentRules(t *testing.T) {
	tests := []struct {
		name            string
		content         string
		admissionName   string
		as              string
		existing        RegistryRecord
		expectedError   error
		expectedContent string
	}{
		{name: "a complete skill is taken in unchanged", content: completeSkill, admissionName: "my-notes", expectedContent: completeSkill},
		{name: "a missing name is filled in", content: unnamedSkill, admissionName: "my-notes", expectedContent: "---\nname: my-notes\ndescription: Personal notes\n---\nBody\n"},
		{name: "a missing description stops the skill", content: "---\nname: my-notes\n---\n", admissionName: "my-notes", expectedError: ErrMissingDescription},
		{name: "an invalid name is refused", content: completeSkill, admissionName: "My Notes", expectedError: skill.ErrInvalidName},
		{name: "an unreadable document is refused", content: "---\nname: [x\n---\n", admissionName: "my-notes", expectedError: skill.ErrInvalidDocument},
		{
			name: "a clashing skill is refused", content: completeSkill, admissionName: "my-notes",
			existing:      RegistryRecord{Skills: map[string]SkillRecord{"my-notes": {Kind: "owned"}}},
			expectedError: ErrSkillExists,
		},
		{
			name: "taking in under a different name", content: "---\nname: commit\ndescription: Commit\n---\n", admissionName: "commit", as: "commit-alt",
			existing:        RegistryRecord{Skills: map[string]SkillRecord{"commit": {Kind: "owned"}}},
			expectedContent: "---\nname: commit-alt\ndescription: Commit\n---\n",
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := newEnvironment(t, testCase.existing)
			source := env.path("downloads/skill")
			writeTree(t, source, map[string]string{"SKILL.md": testCase.content})

			_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{{
				Name: testCase.admissionName, As: testCase.as, Source: source, Placement: PlacementCopy,
				Origin: OriginVo{Type: OriginRepository},
			}}})

			if testCase.expectedError != nil {
				assert.ErrorIs(t, err, testCase.expectedError)
				entries, _ := os.ReadDir(env.library)
				for _, entry := range entries {
					assert.Equal(t, MetadataDirectory, entry.Name(), "nothing but skillmgr's own folder is in the library")
				}
				env.registry.AssertNotCalled(t, "Save", mock.Anything, mock.Anything)
				return
			}
			require.NoError(t, err)
			target := testCase.as
			if target == "" {
				target = testCase.admissionName
			}
			assert.Equal(t, testCase.expectedContent, readFile(t, filepath.Join(env.library, target, "SKILL.md")))
		})
	}
}

func TestLibraryUseCase_AdmitALinkedSkillWithoutNameSkipsCodex(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	project := env.path("work/sdd/skills/prd")
	writeTree(t, project, map[string]string{"SKILL.md": "---\ndescription: Write a PRD\n---\n"})

	report, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{{
		Name: "prd", Source: project, Placement: PlacementLink, Origin: OriginVo{Type: OriginFolder, Path: project},
		Assistants: []provider.Assistant{provider.Codex, provider.Claude},
	}}})

	require.NoError(t, err)
	assert.True(t, exists(env.path(".claude/skills/prd")))
	assert.False(t, exists(env.path(".agents/skills/prd")))
	assert.Equal(t, []SkippedDto{{Subject: "prd", Reason: "Codex needs a name stated in the skill's own SKILL.md (" +
		filepath.Join(env.library, "prd", "SKILL.md") + ")"}}, report.Skipped)
	assert.Equal(t, "---\ndescription: Write a PRD\n---\n", readFile(t, filepath.Join(project, "SKILL.md")))
}

func TestLibraryUseCase_AdmitRefusesRenamingALinkedSkill(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	project := env.path("work/prd")
	writeTree(t, project, map[string]string{"SKILL.md": "---\nname: prd\ndescription: d\n---\n"})

	_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{{
		Name: "prd", As: "prd-alt", Source: project, Placement: PlacementLink,
	}}})

	assert.ErrorIs(t, err, ErrLinkedNameMismatch)
}

func TestLibraryUseCase_AdmitGeneratesASkill(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	content := []byte("---\nname: sdd-skills--review\ndescription: Review the current change\n---\nReview.\n")

	_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{{
		Name: "sdd-skills--review", Placement: PlacementGenerate, Content: content,
		Origin: OriginVo{Type: OriginCommand, Path: "/bundle/commands/review.md", SourceHash: "sha256:abc", Bundle: "sdd-skills"},
	}}})

	require.NoError(t, err)
	assert.Equal(t, string(content), readFile(t, filepath.Join(env.library, "sdd-skills--review", "SKILL.md")))
	assert.Equal(t, string(KindGenerated), env.saved.Skills["sdd-skills--review"].Kind)
	assert.Equal(t, "sha256:abc", env.saved.Skills["sdd-skills--review"].Origin.SourceHash)
}

func TestLibraryUseCase_AdmitKeepsValidSkillsWhenOthersAreRejected(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	writeTree(t, env.path("in"), map[string]string{"good/SKILL.md": "---\nname: good\ndescription: d\n---\n", "bad/SKILL.md": "---\nname: bad\n---\n"})

	_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{
		{Name: "good", Source: env.path("in/good"), Placement: PlacementCopy},
		{Name: "bad", Source: env.path("in/bad"), Placement: PlacementCopy},
		{Name: "good", Source: env.path("in/good"), Placement: PlacementCopy},
	}})

	assert.ErrorIs(t, err, ErrMissingDescription)
	assert.ErrorIs(t, err, ErrSkillExists)
	assert.True(t, exists(filepath.Join(env.library, "good")))
	assert.False(t, exists(filepath.Join(env.library, "bad")))
}

func TestLibraryUseCase_AdmitPreviewChangesNothing(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	original := env.path(".claude/skills/my-notes")
	writeTree(t, original, map[string]string{"SKILL.md": completeSkill})

	report, err := env.useCase.Admit(context.Background(), AdmitRequest{DryRun: true, Skills: []AdmissionVo{{
		Name: "my-notes", Source: original, Placement: PlacementMove, OriginAssistant: provider.Claude, OriginPath: original,
	}}})

	require.NoError(t, err)
	hubPath := filepath.Join(env.library, "my-notes")
	assert.Equal(t, []string{"move " + original + " into the library as " + hubPath, "connect Claude Code: " + original + " → " + hubPath}, report.Changes)
	assert.True(t, report.DryRun)
	assert.True(t, isRealDirectory(t, original))
	assert.False(t, exists(hubPath))
	env.registry.AssertNotCalled(t, "Save", mock.Anything, mock.Anything)
}

func TestLibraryUseCase_AdmitUndoesEverythingWhenAStepFails(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	original := env.path(".claude/skills/my-notes")
	writeTree(t, original, map[string]string{"SKILL.md": completeSkill})
	writeTree(t, env.home, map[string]string{".agents": "a file where a folder should be"})

	report, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{{
		Name: "my-notes", Source: original, Placement: PlacementMove, OriginAssistant: provider.Claude, OriginPath: original,
		Assistants: []provider.Assistant{provider.Codex},
	}}})

	assert.Empty(t, report.Changes, "changes that were undone must not be reported as done")
	assert.ErrorIs(t, err, ErrChangeFailed)
	assert.Contains(t, err.Error(), "connect Codex")
	assert.True(t, isRealDirectory(t, original))
	assert.Equal(t, completeSkill, readFile(t, filepath.Join(original, "SKILL.md")))
	assert.False(t, exists(filepath.Join(env.library, "my-notes")))
	env.registry.AssertNotCalled(t, "Save", mock.Anything, mock.Anything)
}

func TestLibraryUseCase_AdmitUndoesTheRegistryWhenSavingFails(t *testing.T) {
	registry := new(MockRegistryRepository)
	registry.On("Load", mock.Anything).Return(RegistryRecord{}, nil)
	registry.On("Save", mock.Anything, mock.Anything).Return(errors.New("disk full"))
	home := t.TempDir()
	source := filepath.Join(home, "in/clarify")
	writeTree(t, source, map[string]string{"SKILL.md": "---\nname: clarify\ndescription: d\n---\n"})
	useCase := NewLibraryUseCase(registry, provider.NewCatalogDomain(home, nil), filepath.Join(home, ".skills"))

	_, err := useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{{Name: "clarify", Source: source, Placement: PlacementCopy}}})

	assert.ErrorIs(t, err, ErrChangeFailed)
	assert.False(t, exists(filepath.Join(home, ".skills/clarify")))
}

func TestLibraryUseCase_LoadFailure(t *testing.T) {
	registry := new(MockRegistryRepository)
	registry.On("Load", mock.Anything).Return(RegistryRecord{}, errors.New("corrupt"))
	useCase := NewLibraryUseCase(registry, provider.NewCatalogDomain(t.TempDir(), nil), t.TempDir())
	ctx := context.Background()

	_, admitErr := useCase.Admit(ctx, AdmitRequest{})
	_, connectErr := useCase.Connect(ctx, ConnectionRequest{})
	_, disconnectErr := useCase.Disconnect(ctx, DisconnectionRequest{})
	_, removeErr := useCase.Remove(ctx, RemovalRequest{})
	_, replaceErr := useCase.Replace(ctx, ReplacementRequest{})
	_, repairErr := useCase.Repair(ctx, RepairRequest{})
	_, rebuildErr := useCase.Rebuild(ctx, RebuildRequest{})
	_, snapshotErr := useCase.Snapshot(ctx)
	_, sharedErr := useCase.ReplacePluginFolder(ctx, PluginFolderReplacementRequest{})
	_, regroupErr := useCase.Regroup(ctx, RegroupRequest{})
	_, connectSkillsErr := useCase.ConnectSkills(ctx, SkillsConnectionRequest{})
	_, disconnectSkillsErr := useCase.DisconnectSkills(ctx, SkillsDisconnectionRequest{})
	_, removeSkillsErr := useCase.RemoveSkills(ctx, SkillsRemovalRequest{})

	for _, err := range []error{admitErr, connectErr, disconnectErr, removeErr, replaceErr, repairErr, rebuildErr, snapshotErr, sharedErr, regroupErr,
		connectSkillsErr, disconnectSkillsErr, removeSkillsErr} {
		assert.ErrorContains(t, err, "load registry")
	}
}
