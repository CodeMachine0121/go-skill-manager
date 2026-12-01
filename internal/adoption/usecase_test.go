package adoption

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

func adoptByName(t *testing.T, env environment, name string, assistants ...provider.Assistant) (hub.ChangeReportDto, error) {
	t.Helper()
	resolution, err := env.useCase.Resolve(context.Background(), ResolveRequest{Name: name})
	require.NoError(t, err)
	require.Len(t, resolution.Candidates, 1)
	return env.useCase.Adopt(context.Background(), AdoptionRequest{Candidates: resolution.Candidates, Assistants: assistants})
}

func TestAdoptionUseCase_StandaloneSkillIsMovedIntoTheLibrary(t *testing.T) {
	env := newEnvironment(t)
	original := env.path(".claude/skills/my-notes")
	writeTree(t, original, map[string]string{"SKILL.md": skillFile("")})

	_, err := adoptByName(t, env, "my-notes")

	require.NoError(t, err)
	hubPath := filepath.Join(env.library, "my-notes")
	assert.True(t, isRealDirectory(hubPath))
	assert.Equal(t, hubPath, linkTarget(t, original))
	assert.Equal(t, "---\nname: my-notes\ndescription: A skill\n---\nBody\n", readFile(t, filepath.Join(original, "SKILL.md")))
	record := env.saved(t)
	assert.Equal(t, "owned", record.Skills["my-notes"].Kind)
	assert.Equal(t, hub.OriginRecord{Type: "assistant", Assistant: "claude", Path: original, ContentHash: record.Skills["my-notes"].Origin.ContentHash}, record.Skills["my-notes"].Origin)
	assert.Equal(t, []hub.ConnectionRecord{{Skill: "my-notes", Assistant: "claude", Path: original}}, record.Connections)
}

func TestAdoptionUseCase_ReferenceIsLinkedNotMoved(t *testing.T) {
	env := newEnvironment(t)
	project := env.path("work/notes")
	writeTree(t, project, map[string]string{"SKILL.md": skillFile("my-notes")})
	reference := env.path(".claude/skills/my-notes")
	link(t, project, reference)

	_, err := adoptByName(t, env, "my-notes")

	require.NoError(t, err)
	hubPath := filepath.Join(env.library, "my-notes")
	assert.Equal(t, resolved(t, project), linkTarget(t, hubPath))
	assert.Equal(t, hubPath, linkTarget(t, reference))
	assert.True(t, isRealDirectory(project))
	assert.Equal(t, skillFile("my-notes"), readFile(t, filepath.Join(project, "SKILL.md")))
	assert.Equal(t, "linked", env.saved(t).Skills["my-notes"].Kind)
}

func TestAdoptionUseCase_ProjectSkillStaysInTheProject(t *testing.T) {
	env := newEnvironment(t)
	project := env.path("work/sdd")
	writeTree(t, project, map[string]string{".git/HEAD": "ref", "skills/prd/SKILL.md": skillFile("prd")})

	resolution, err := env.useCase.Resolve(context.Background(), ResolveRequest{Path: project})
	require.NoError(t, err)
	_, err = env.useCase.Adopt(context.Background(), AdoptionRequest{Candidates: resolution.Candidates})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(project, "skills/prd/SKILL.md"), []byte(skillFile("prd")+"Edited\n"), 0o644))

	assert.Equal(t, skillFile("prd")+"Edited\n", readFile(t, filepath.Join(env.library, "prd/SKILL.md")))
	assert.Equal(t, "linked", env.saved(t).Skills["prd"].Kind)
}

func TestAdoptionUseCase_RealFolderInAVersionControlledAssistantFolderMovesIntoTheLibrary(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
	}{
		{name: "an assistant folder kept in a dotfiles repository",
			files: map[string]string{".git/HEAD": "ref", "skills/dotfile-skill/SKILL.md": skillFile("dotfile-skill")}},
		{name: "a skill folder that is a repository of its own",
			files: map[string]string{"skills/dotfile-skill/.git/HEAD": "ref", "skills/dotfile-skill/SKILL.md": skillFile("dotfile-skill")}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := newEnvironment(t)
			writeTree(t, env.path(".claude"), testCase.files)

			_, err := adoptByName(t, env, "dotfile-skill", provider.Claude, provider.Codex)

			require.NoError(t, err)
			inLibrary := filepath.Join(env.library, "dotfile-skill")
			assert.True(t, isRealDirectory(inLibrary), "the skill's content lives in the library")
			assert.Equal(t, skillFile("dotfile-skill"), readFile(t, filepath.Join(inLibrary, "SKILL.md")))
			assert.Equal(t, inLibrary, linkTarget(t, env.path(".claude/skills/dotfile-skill")), "Claude keeps it through a link")
			assert.Equal(t, "owned", env.saved(t).Skills["dotfile-skill"].Kind)
			assert.ElementsMatch(t, []hub.ConnectionRecord{
				{Skill: "dotfile-skill", Assistant: "claude", Path: env.path(".claude/skills/dotfile-skill")},
				{Skill: "dotfile-skill", Assistant: "codex", Path: env.path(".agents/skills/dotfile-skill")},
			}, env.saved(t).Connections)
			if _, ownRepository := testCase.files["skills/dotfile-skill/.git/HEAD"]; ownRepository {
				assert.Equal(t, "ref", readFile(t, filepath.Join(inLibrary, ".git/HEAD")), "a repository moves with its history")
			}
		})
	}
}

func TestAdoptionUseCase_BundleSkillIsCopied(t *testing.T) {
	env := newEnvironment(t)
	bundled := env.path(".claude/plugins/cache/market/tool/1.0/skills/review-pr")
	writeTree(t, bundled, map[string]string{"SKILL.md": skillFile("review-pr")})

	_, err := adoptByName(t, env, "review-pr", provider.Claude, provider.Codex)

	require.NoError(t, err)
	assert.True(t, isRealDirectory(filepath.Join(env.library, "review-pr")))
	assert.Equal(t, skillFile("review-pr"), readFile(t, filepath.Join(bundled, "SKILL.md")))
	assert.False(t, exists(env.path(".claude/skills/review-pr")))
	assert.Equal(t, []hub.ConnectionRecord{{Skill: "review-pr", Assistant: "codex", Path: env.path(".agents/skills/review-pr")}}, env.saved(t).Connections)
	assert.Equal(t, "bundle", env.saved(t).Skills["review-pr"].Origin.Type)
}

func TestAdoptionUseCase_Resolve(t *testing.T) {
	tests := []struct {
		name               string
		arrange            func(t *testing.T, env environment)
		request            ResolveRequest
		expectedError      error
		expectedCandidates []string
	}{
		{
			name:          "the named skill does not exist",
			request:       ResolveRequest{Name: "missing"},
			expectedError: ErrSkillNotFound,
		},
		{
			name: "two assistants have different skills with the same name",
			arrange: func(t *testing.T, env environment) {
				writeTree(t, env.path(".claude/skills/commit"), map[string]string{"SKILL.md": skillFile("commit")})
				writeTree(t, env.path(".agents/skills/commit"), map[string]string{"SKILL.md": skillFile("commit")})
			},
			request:            ResolveRequest{Name: "commit"},
			expectedCandidates: []string{"commit@claude", "commit@codex"},
		},
		{
			name: "a name search limited to one assistant",
			arrange: func(t *testing.T, env environment) {
				writeTree(t, env.path(".claude/skills/commit"), map[string]string{"SKILL.md": skillFile("commit")})
				writeTree(t, env.path(".agents/skills/commit"), map[string]string{"SKILL.md": skillFile("commit")})
			},
			request:            ResolveRequest{Name: "commit", From: provider.Codex},
			expectedCandidates: []string{"commit@codex"},
		},
		{
			name: "the same folder seen by two assistants is one candidate",
			arrange: func(t *testing.T, env environment) {
				writeTree(t, env.path("work/shared"), map[string]string{"SKILL.md": skillFile("shared")})
				link(t, env.path("work/shared"), env.path(".claude/skills/shared"))
				link(t, env.path("work/shared"), env.path(".agents/skills/shared"))
			},
			request:            ResolveRequest{Name: "shared"},
			expectedCandidates: []string{"shared@claude"},
		},
		{
			name: "picking from every skill not yet in the library",
			arrange: func(t *testing.T, env environment) {
				writeTree(t, env.path(".claude/skills/my-notes"), map[string]string{"SKILL.md": skillFile("my-notes")})
				writeTree(t, env.path(".agents/skills/pdf"), map[string]string{"SKILL.md": skillFile("pdf")})
				writeTree(t, filepath.Join(env.library, "clarify"), map[string]string{"SKILL.md": skillFile("clarify")})
				link(t, filepath.Join(env.library, "clarify"), env.path(".claude/skills/clarify"))
				link(t, env.path("deleted"), env.path(".claude/skills/old-helper"))
			},
			request:            ResolveRequest{},
			expectedCandidates: []string{"my-notes@claude", "pdf@codex"},
		},
		{
			name: "a skill already in the library",
			arrange: func(t *testing.T, env environment) {
				source := env.path("in/clarify")
				writeTree(t, source, map[string]string{"SKILL.md": skillFile("clarify")})
				_, err := env.hub.Admit(context.Background(), hub.AdmitRequest{Skills: []hub.AdmissionVo{{Name: "clarify", Source: source, Placement: hub.PlacementCopy}}})
				require.NoError(t, err)
			},
			request:       ResolveRequest{Name: "clarify"},
			expectedError: ErrAlreadyInLibrary,
		},
		{
			name: "a folder on the computer",
			arrange: func(t *testing.T, env environment) {
				writeTree(t, env.path("work/pack"), map[string]string{
					"alpha/SKILL.md": skillFile("alpha"), "beta/SKILL.md": skillFile(""), "gamma-folder/SKILL.md": skillFile("gamma"),
				})
			},
			request:            ResolveRequest{Path: "work/pack"},
			expectedCandidates: []string{"alpha@", "beta@", "gamma@"},
		},
		{
			name: "a folder with no skills",
			arrange: func(t *testing.T, env environment) {
				writeTree(t, env.path("work/empty"), map[string]string{"README.md": "x"})
			},
			request:       ResolveRequest{Path: "work/empty"},
			expectedError: ErrNoSkillsFound,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := newEnvironment(t)
			if testCase.arrange != nil {
				testCase.arrange(t, env)
			}
			request := testCase.request
			if request.Path != "" {
				request.Path = env.path(request.Path)
			}

			resolution, err := env.useCase.Resolve(context.Background(), request)

			if testCase.expectedError != nil {
				assert.ErrorIs(t, err, testCase.expectedError)
				return
			}
			require.NoError(t, err)
			found := []string{}
			for _, candidate := range resolution.Candidates {
				found = append(found, candidate.Name+"@"+string(candidate.Assistant))
			}
			assert.ElementsMatch(t, testCase.expectedCandidates, found)
		})
	}
}

func TestAdoptionUseCase_ResolveFailures(t *testing.T) {
	env := newEnvironment(t)
	writeTree(t, filepath.Join(env.library, ".skillmgr"), map[string]string{"registry.json": "{broken"})
	_, loadErr := env.useCase.Resolve(context.Background(), ResolveRequest{Name: "x"})

	env = newEnvironment(t)
	writeTree(t, env.path(".claude/skills/a"), map[string]string{"SKILL.md": "x"})
	require.NoError(t, os.Chmod(env.path(".claude/skills"), 0o000))
	t.Cleanup(func() { _ = os.Chmod(env.path(".claude/skills"), 0o755) })
	_, scanErr := env.useCase.Resolve(context.Background(), ResolveRequest{Name: "x"})
	_, inspectErr := env.useCase.Resolve(context.Background(), ResolveRequest{Path: env.path("nowhere")})

	assert.Error(t, loadErr)
	assert.ErrorContains(t, scanErr, "scan assistants")
	assert.Error(t, inspectErr)
}

func TestAdoptionUseCase_BundleFolderWithSlashCommands(t *testing.T) {
	env := newEnvironment(t)
	bundle := env.path("work/sdd-skills")
	writeTree(t, bundle, map[string]string{
		".git/HEAD":                  "ref",
		".claude-plugin/plugin.json": `{"name":"sdd-skills"}`,
		"skills/prd/SKILL.md":        skillFile("prd"),
		"commands/review.md":         "---\ndescription: Review the current change\n---\nReview $ARGUMENTS.\n",
		"hooks/hooks.json":           "{}",
		".mcp.json":                  "{}",
		"agents/helper.md":           "x",
	})

	resolution, err := env.useCase.Resolve(context.Background(), ResolveRequest{Path: bundle})
	require.NoError(t, err)
	_, err = env.useCase.Adopt(context.Background(), AdoptionRequest{Candidates: resolution.Candidates})

	require.NoError(t, err)
	assert.Equal(t, skill.SourceKindBundle, resolution.Kind)
	assert.Equal(t, []string{skill.ExcludedToolServers, skill.ExcludedHelperAgents}, resolution.Excluded)
	assert.Equal(t, resolved(t, filepath.Join(bundle, "skills/prd")), linkTarget(t, filepath.Join(env.library, "prd")))
	generated := readFile(t, filepath.Join(env.library, "sdd-skills--review/SKILL.md"))
	assert.Contains(t, generated, "name: sdd-skills--review\n")
	assert.Contains(t, generated, "description: \"Review the current change\"\n")
	assert.Contains(t, generated, "the text the user wrote with the request")
	assert.NotContains(t, generated, "$ARGUMENTS")
	record := env.saved(t).Skills["sdd-skills--review"]
	assert.Equal(t, "generated", record.Kind)
	assert.Equal(t, "sdd-skills", record.Origin.Bundle)
	assert.Equal(t, filepath.Join(bundle, "commands/review.md"), record.Origin.Path)
}

func TestAdoptionUseCase_AdoptFailures(t *testing.T) {
	env := newEnvironment(t)
	writeTree(t, env.path("cmds"), map[string]string{"bad.md": "---\nname: [x\n---\n", "fine.md": "Fine"})

	_, renameErr := env.useCase.Adopt(context.Background(), AdoptionRequest{As: "x", Candidates: []CandidateDto{{}, {}}})
	_, missingErr := env.useCase.Adopt(context.Background(), AdoptionRequest{Candidates: []CandidateDto{{Form: FormCommand, Path: env.path("cmds/missing.md")}}})
	_, brokenErr := env.useCase.Adopt(context.Background(), AdoptionRequest{Candidates: []CandidateDto{{Form: FormCommand, Path: env.path("cmds/bad.md")}}})
	_, bundleErr := env.useCase.Adopt(context.Background(), AdoptionRequest{Candidates: []CandidateDto{{Form: FormCommand, Path: env.path("cmds/fine.md"), Bundle: "???"}}})

	assert.ErrorIs(t, renameErr, ErrRenameNeedsOneSkill)
	assert.ErrorContains(t, missingErr, "read slash command")
	assert.ErrorIs(t, brokenErr, skill.ErrInvalidDocument)
	assert.ErrorIs(t, bundleErr, skill.ErrInvalidName)
}

func TestAdoptionUseCase_ReferenceWithADifferentStatedNameKeepsItsOwnName(t *testing.T) {
	env := newEnvironment(t)
	project := env.path("work/writer")
	writeTree(t, project, map[string]string{"SKILL.md": skillFile("prd-writer")})
	link(t, project, env.path(".claude/skills/prd"))

	_, err := adoptByName(t, env, "prd")

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(env.library, "prd-writer"), linkTarget(t, env.path(".claude/skills/prd")))
}

func TestAdoptionUseCase_PreviewChangesNothing(t *testing.T) {
	env := newEnvironment(t)
	original := env.path(".claude/skills/my-notes")
	writeTree(t, original, map[string]string{"SKILL.md": skillFile("my-notes")})
	resolution, err := env.useCase.Resolve(context.Background(), ResolveRequest{Name: "my-notes"})
	require.NoError(t, err)

	report, err := env.useCase.Adopt(context.Background(), AdoptionRequest{Candidates: resolution.Candidates, DryRun: true})

	require.NoError(t, err)
	assert.Len(t, report.Changes, 2)
	assert.True(t, isRealDirectory(original))
	assert.False(t, exists(filepath.Join(env.library, "my-notes")))
}

func TestAdoptionUseCase_InstalledPluginSkillIsKeptInItsPluginFolder(t *testing.T) {
	env := newEnvironment(t)
	installed := env.path(".claude/plugins/cache/market/tdd/1.0.0")
	writeTree(t, installed, map[string]string{
		".claude-plugin/plugin.json":    `{"name":"tdd"}`,
		"skills/red-green/SKILL.md":     skillFile("red-green"),
		"skills/refactor/SKILL.md":      skillFile("refactor"),
		"scripts/helper.sh":             "echo helper",
		"skills/red-green/scripts/a.sh": "source ../../../scripts/helper.sh\n",
	})

	report, err := adoptByName(t, env, "red-green", provider.Codex)

	require.NoError(t, err)
	folder := filepath.Join(env.library, "tdd")
	assert.Equal(t, skillFile("red-green"), readFile(t, filepath.Join(folder, "skills/red-green/SKILL.md")))
	assert.Equal(t, "echo helper", readFile(t, filepath.Join(folder, "scripts/helper.sh")))
	assert.False(t, exists(filepath.Join(folder, "skills/refactor")))
	assert.False(t, exists(filepath.Join(env.library, "red-green")))
	assert.Equal(t, filepath.Join(folder, "skills/red-green"), linkTarget(t, env.path(".agents/skills/red-green")))
	assert.Equal(t, skillFile("red-green"), readFile(t, filepath.Join(installed, "skills/red-green/SKILL.md")))
	assert.True(t, exists(filepath.Join(installed, "scripts/helper.sh")), "the installed plugin is unchanged")
	assert.Empty(t, report.Notes)
	assert.Equal(t, "installed claude tdd", env.saved(t).Plugins["tdd"].Source)
	assert.Equal(t, "tdd", env.saved(t).Skills["red-green"].Origin.Bundle, "the plugin it came from is recorded with it")
}

func TestAdoptionUseCase_InstalledPluginSkillUnderAnotherFolderName(t *testing.T) {
	env := newEnvironment(t)
	writeTree(t, env.path(".claude/plugins/cache/market/tdd/1.0.0"), map[string]string{
		".claude-plugin/plugin.json": `{"name":"tdd"}`, "skills/red-green/SKILL.md": skillFile("red-green"),
	})
	resolution, err := env.useCase.Resolve(context.Background(), ResolveRequest{Name: "red-green"})
	require.NoError(t, err)

	_, err = env.useCase.Adopt(context.Background(), AdoptionRequest{Candidates: resolution.Candidates, PluginAs: "tdd-claude"})

	require.NoError(t, err)
	assert.True(t, exists(filepath.Join(env.library, "tdd-claude", "skills/red-green/SKILL.md")))
}

func TestAdoptionUseCase_InstalledPluginThatCannotBeRead(t *testing.T) {
	env := newEnvironment(t)
	installed := env.path(".claude/plugins/cache/market/tdd/1.0.0")
	writeTree(t, installed, map[string]string{
		".claude-plugin/plugin.json": `{"name":"tdd"}`, "skills/red-green/SKILL.md": skillFile("red-green"), "locked/file": "x",
	})
	resolution, err := env.useCase.Resolve(context.Background(), ResolveRequest{Name: "red-green"})
	require.NoError(t, err)
	locked := filepath.Join(installed, "locked")
	require.NoError(t, os.Chmod(locked, 0o000))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	_, err = env.useCase.Adopt(context.Background(), AdoptionRequest{Candidates: resolution.Candidates})

	assert.Error(t, err)
	assert.False(t, exists(filepath.Join(env.library, "tdd")))
}
