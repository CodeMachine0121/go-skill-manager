package gitimport

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

const (
	repositoryURL = "https://github.com/vercel-labs/agent-skills.git"
	commitOne     = "1111111aaaaaaa"
	commitTwo     = "2222222bbbbbbb"
)

func collection() map[string]string {
	return map[string]string{
		"skills/react-best-practices/SKILL.md":  skillFile("react-best-practices", "React"),
		"skills/web-design-guidelines/SKILL.md": skillFile("web-design-guidelines", "Web"),
		"skills/composition-patterns/SKILL.md":  skillFile("composition-patterns", "Compose"),
		"skills/deploy-to-vercel/SKILL.md":      skillFile("deploy-to-vercel", "Deploy"),
		"skills/vercel-cli/SKILL.md":            skillFile("vercel-cli", "CLI"),
		"skills/unnamed-folder/SKILL.md":        "---\ndescription: Six\n---\n",
		"README.md":                             "x",
	}
}

func TestGitImportUseCase_ImportChosenSkillsFromACollection(t *testing.T) {
	env := newEnvironment(t)
	env.serves(t, "", commitOne, collection())

	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})
	require.NoError(t, err)
	report, err := env.useCase.Import(context.Background(), ImportRequest{
		Preview: preview, Names: []string{"react-best-practices", "web-design-guidelines"}, Assistants: []provider.Assistant{provider.Claude},
	})

	require.NoError(t, err)
	assert.Equal(t, "vercel-labs/agent-skills", preview.Repository)
	assert.Equal(t, skill.SourceKindCollection, preview.Kind)
	assert.Len(t, preview.Skills, 6)
	names := []string{}
	for _, importable := range preview.Skills {
		names = append(names, importable.Name)
	}
	assert.Contains(t, names, "unnamed-folder")
	assert.Len(t, report.Changes, 5, "the shared files, then two skills each copied and connected")
	record := env.saved(t)
	assert.Len(t, record.Skills, 2)
	origin := record.Skills["react-best-practices"].Origin
	assert.Equal(t, "owned", record.Skills["react-best-practices"].Kind)
	assert.Equal(t, hub.OriginRecord{Type: "repository", Repository: repositoryURL, Subpath: "skills/react-best-practices", Commit: commitOne, ContentHash: origin.ContentHash}, origin)
	assert.Equal(t, filepath.Join(env.library, "agent-skills", "skills/react-best-practices"), linkTargetOf(t, filepath.Join(env.home, ".claude/skills/react-best-practices")))
	assert.Equal(t, "x", readFile(t, filepath.Join(env.library, "agent-skills", "README.md")))
	assert.False(t, exists(filepath.Join(env.library, "agent-skills", "skills/composition-patterns")))
}

func TestGitImportUseCase_WebAddressNarrowsToBranchAndFolder(t *testing.T) {
	env := newEnvironment(t)
	files := collection()
	files["other/elsewhere/SKILL.md"] = skillFile("elsewhere", "Not offered")
	env.serves(t, "main", commitOne, files)

	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "https://github.com/vercel-labs/agent-skills/tree/main/skills"})

	require.NoError(t, err)
	assert.Equal(t, "main", preview.Ref)
	assert.Len(t, preview.Skills, 6)
	for _, importable := range preview.Skills {
		assert.NotEqual(t, "elsewhere", importable.Name)
	}
}

func TestGitImportUseCase_RefOverride(t *testing.T) {
	env := newEnvironment(t)
	env.serves(t, "v2", commitOne, map[string]string{"SKILL.md": skillFile("single", "One")})

	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills", Ref: "v2"})

	require.NoError(t, err)
	assert.Equal(t, skill.SourceKindSingle, preview.Kind)
	require.Len(t, preview.Skills, 1)
	assert.Equal(t, "single", preview.Skills[0].Name)
	assert.Equal(t, ".", preview.Skills[0].RelativePath)
}

func TestGitImportUseCase_ImportABundle(t *testing.T) {
	env := newEnvironment(t)
	env.serves(t, "", commitOne, map[string]string{
		".claude-plugin/plugin.json": `{"name":"sdd-skills"}`,
		"skills/prd/SKILL.md":        skillFile("prd", "PRD"),
		"commands/review.md":         "---\ndescription: Review the current change\n---\nReview $ARGUMENTS\n",
		"hooks/hooks.json":           "{}",
		".mcp.json":                  "{}",
		"agents/helper.md":           "x",
	})

	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})
	require.NoError(t, err)
	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: preview})

	require.NoError(t, err)
	assert.Equal(t, skill.SourceKindBundle, preview.Kind)
	assert.Equal(t, []string{skill.ExcludedToolServers, skill.ExcludedHelperAgents}, preview.Excluded)
	require.Len(t, preview.Commands, 1)
	assert.Equal(t, "sdd-skills--review", preview.Commands[0].Name)
	record := env.saved(t)
	assert.Equal(t, "owned", record.Skills["prd"].Kind)
	assert.Equal(t, "generated", record.Skills["sdd-skills--review"].Kind)
	assert.Contains(t, readFile(t, filepath.Join(env.skillPath(t, "sdd-skills--review"), "SKILL.md")), "the text the user wrote with the request")
}

func TestGitImportUseCase_ImportWithoutQuestions(t *testing.T) {
	env := newEnvironment(t)
	env.serves(t, "", commitOne, collection())
	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})
	require.NoError(t, err)

	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: preview, Names: []string{"react-best-practices"},
		Assistants: []provider.Assistant{provider.Claude, provider.Antigravity}})

	require.NoError(t, err)
	record := env.saved(t)
	assert.Len(t, record.Skills, 1)
	assistants := []string{}
	for _, connection := range record.Connections {
		assistants = append(assistants, connection.Assistant)
	}
	assert.ElementsMatch(t, []string{"claude", "antigravity"}, assistants)
}

func TestGitImportUseCase_FetchFailures(t *testing.T) {
	tests := []struct {
		name          string
		reference     string
		arrange       func(t *testing.T, env environment)
		expectedError error
	}{
		{name: "not a reference", reference: "no way", expectedError: ErrInvalidReference},
		{
			name:      "a repository with no skills",
			reference: "vercel-labs/agent-skills",
			arrange: func(t *testing.T, env environment) {
				env.serves(t, "", commitOne, map[string]string{"README.md": "x", "src/main.go": "x"})
			},
			expectedError: ErrNoSkillsFound,
		},
		{
			name:      "an unreachable repository",
			reference: "vercel-labs/agent-skills",
			arrange: func(t *testing.T, env environment) {
				env.git.On("Clone", mock.Anything, repositoryURL, "", mock.Anything).Run(func(args mock.Arguments) {
					writeTree(t, args.String(3), map[string]string{"partial": "x"})
				}).Return("", ErrRepositoryUnreachable)
			},
			expectedError: ErrRepositoryUnreachable,
		},
		{
			name:      "a sub-folder the repository does not have",
			reference: "https://github.com/vercel-labs/agent-skills/tree/main/missing",
			arrange: func(t *testing.T, env environment) {
				env.serves(t, "main", commitOne, collection())
			},
			expectedError: ErrSubpathNotFound,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := newEnvironment(t)
			if testCase.arrange != nil {
				testCase.arrange(t, env)
			}

			_, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: testCase.reference})

			assert.ErrorIs(t, err, testCase.expectedError)
			if errors.Is(testCase.expectedError, ErrNoSkillsFound) {
				assert.ErrorContains(t, err, "looked for: SKILL.md at the top level")
				assert.ErrorContains(t, err, "assistant bundle manifests")
			}
			assert.False(t, exists(filepath.Join(env.cache, "vercel-labs__agent-skills")))
			assert.False(t, exists(filepath.Join(env.library, "react-best-practices")))
		})
	}
}

func TestGitImportUseCase_FetchOfAnUnreadableRepository(t *testing.T) {
	env := newEnvironment(t)
	env.git.On("Clone", mock.Anything, repositoryURL, "", mock.Anything).Run(func(args mock.Arguments) {
		writeTree(t, args.String(3), map[string]string{"plugin.json": `{"name":"b"}`, "commands/bad.md": "---\nname: [x\n---\n"})
	}).Return(commitOne, nil)

	_, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})

	assert.ErrorIs(t, err, skill.ErrInvalidDocument)
	assert.False(t, exists(filepath.Join(env.cache, "vercel-labs__agent-skills")))
}

func TestGitImportUseCase_ImportOfABrokenCommand(t *testing.T) {
	env := newEnvironment(t)

	_, err := env.useCase.Import(context.Background(), ImportRequest{Preview: ImportPreviewDto{
		Commands: []ImportableDto{{Name: "x--y", Path: filepath.Join(env.home, "gone.md"), Bundle: "x", Command: true}},
	}})

	assert.ErrorContains(t, err, "read slash command")
}

func importOne(t *testing.T, env environment, files map[string]string) {
	t.Helper()
	env.serves(t, "", commitOne, files)
	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})
	require.NoError(t, err)
	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: preview, Names: []string{"react-best-practices"}})
	require.NoError(t, err)
}

func TestGitImportUseCase_Refresh(t *testing.T) {
	newer := collection()
	newer["skills/react-best-practices/SKILL.md"] = skillFile("react-best-practices", "React v2")
	tests := []struct {
		name            string
		edit            bool
		upstream        map[string]string
		upstreamCommit  string
		policy          EditPolicy
		expectedStatus  RefreshStatus
		expectedMessage string
		expectedContent string
		expectedChanged []string
	}{
		{
			name: "an unedited skill is updated", upstream: newer, upstreamCommit: commitTwo, policy: PolicyKeep,
			expectedStatus: StatusUpdated, expectedMessage: "react-best-practices updated to 2222222",
			expectedContent: skillFile("react-best-practices", "React v2"),
		},
		{
			name: "nothing new", upstream: collection(), upstreamCommit: commitOne, policy: PolicyKeep,
			expectedStatus: StatusUpToDate, expectedMessage: "react-best-practices is up to date",
			expectedContent: skillFile("react-best-practices", "React"),
		},
		{
			name: "the developer edited the library copy", edit: true, upstream: newer, upstreamCommit: commitTwo, policy: PolicyKeep,
			expectedStatus: StatusKeptLocalEdits, expectedMessage: "react-best-practices was skipped because it has local edits",
			expectedContent: "edited by the developer\n", expectedChanged: []string{"SKILL.md"},
		},
		{
			name: "overwriting the developer's edits on request", edit: true, upstream: newer, upstreamCommit: commitTwo, policy: PolicyOverwrite,
			expectedStatus: StatusUpdated, expectedMessage: "react-best-practices updated to 2222222",
			expectedContent: skillFile("react-best-practices", "React v2"),
		},
		{
			name: "an edited copy when the developer should be asked", edit: true, upstream: newer, upstreamCommit: commitTwo, policy: PolicyAsk,
			expectedStatus: StatusConflict, expectedMessage: "react-best-practices has local edits and a newer version in the repository",
			expectedContent: "edited by the developer\n", expectedChanged: []string{"SKILL.md"},
		},
		{
			name: "the skill disappeared from the repository", upstream: map[string]string{"README.md": "x", "skills/other/SKILL.md": skillFile("other", "O")}, upstreamCommit: commitTwo, policy: PolicyKeep,
			expectedStatus: StatusMissingUpstream, expectedMessage: "react-best-practices no longer exists in the repository; the library copy is kept",
			expectedContent: skillFile("react-best-practices", "React"),
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := newEnvironment(t)
			importOne(t, env, collection())
			skillPath := filepath.Join(env.skillPath(t, "react-best-practices"), "SKILL.md")
			if testCase.edit {
				require.NoError(t, os.WriteFile(skillPath, []byte("edited by the developer\n"), 0o644))
			}
			env.serves(t, "", testCase.upstreamCommit, testCase.upstream)

			report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: testCase.policy})

			require.NoError(t, err)
			require.Len(t, report.Items, 1)
			assert.Equal(t, testCase.expectedStatus, report.Items[0].Status)
			assert.Equal(t, testCase.expectedMessage, report.Items[0].Message)
			assert.Equal(t, testCase.expectedChanged, report.Items[0].ChangedFiles)
			assert.Equal(t, testCase.expectedContent, readFile(t, skillPath))
		})
	}
}

func TestGitImportUseCase_RefreshUpdatesTheRecordedCommit(t *testing.T) {
	env := newEnvironment(t)
	importOne(t, env, collection())
	env.serves(t, "", commitTwo, map[string]string{"skills/react-best-practices/SKILL.md": skillFile("react-best-practices", "React v2")})

	_, err := env.useCase.Refresh(context.Background(), RefreshRequest{Skill: "react-best-practices", Policy: PolicyKeep})

	require.NoError(t, err)
	assert.Equal(t, commitTwo, env.saved(t).Skills["react-best-practices"].Origin.Commit)
}

func TestGitImportUseCase_RefreshFailures(t *testing.T) {
	env := newEnvironment(t)
	importOne(t, env, collection())
	env.git.On("Clone", mock.Anything, repositoryURL, "", mock.Anything).Return("", errors.New("network down")).Once()

	unreachable, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})
	_, notImportedErr := env.useCase.Refresh(context.Background(), RefreshRequest{Skill: "other"})

	require.NoError(t, err)
	assert.Equal(t, StatusUnreachable, unreachable.Items[0].Status)
	assert.Equal(t, "react-best-practices: network down", unreachable.Items[0].Message)
	assert.ErrorIs(t, notImportedErr, ErrNotImported)
}

func TestGitImportUseCase_RefreshSkipsSkillsNotFromRepositories(t *testing.T) {
	env := newEnvironment(t)
	source := filepath.Join(env.home, "in/local")
	writeTree(t, source, map[string]string{"SKILL.md": skillFile("local", "Local")})
	_, err := env.hub.Admit(context.Background(), hub.AdmitRequest{Skills: []hub.AdmissionVo{{Name: "local", Source: source, Placement: hub.PlacementCopy}}})
	require.NoError(t, err)

	report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

	require.NoError(t, err)
	assert.Empty(t, report.Items)
}

func TestGitImportUseCase_RefreshOfAnUnrecognisedRepositoryAddress(t *testing.T) {
	env := newEnvironment(t)
	source := filepath.Join(env.home, "in/odd")
	writeTree(t, source, map[string]string{"SKILL.md": skillFile("odd", "Odd")})
	_, err := env.hub.Admit(context.Background(), hub.AdmitRequest{Skills: []hub.AdmissionVo{{Name: "odd", Source: source, Placement: hub.PlacementCopy,
		Origin: hub.OriginVo{Type: hub.OriginRepository, Repository: "/srv/odd repo", Commit: commitOne}}}})
	require.NoError(t, err)
	env.git.On("Clone", mock.Anything, "/srv/odd repo", "", filepath.Join(env.cache, fmt.Sprintf("repository__odd repo.download-%d", os.Getpid()))).Run(func(args mock.Arguments) {
		writeTree(t, args.String(3), map[string]string{"README.md": "x"})
	}).Return(commitOne, nil).Once()

	report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

	require.NoError(t, err)
	assert.Equal(t, StatusUpToDate, report.Items[0].Status)
}

func TestGitImportUseCase_RefreshErrors(t *testing.T) {
	env := newEnvironment(t)
	writeTree(t, filepath.Join(env.library, hub.MetadataDirectory), map[string]string{"registry.json": "{broken"})
	_, loadErr := env.useCase.Refresh(context.Background(), RefreshRequest{})

	env = newEnvironment(t)
	importOne(t, env, collection())
	require.NoError(t, os.RemoveAll(env.skillPath(t, "react-best-practices")))
	env.serves(t, "", commitTwo, map[string]string{"skills/react-best-practices/SKILL.md": skillFile("react-best-practices", "React v2")})
	_, hashErr := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

	assert.Error(t, loadErr)
	assert.Error(t, hashErr)
}

func TestGitImportUseCase_ClearingALeftoverDownloadFails(t *testing.T) {
	env := newEnvironment(t)
	leftover := fmt.Sprintf("vercel-labs__agent-skills.download-%d", os.Getpid())
	writeTree(t, env.cache, map[string]string{leftover + "/locked/file": "x"})
	locked := filepath.Join(env.cache, leftover, "locked")
	require.NoError(t, os.Chmod(locked, 0o555))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	_, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})

	assert.ErrorContains(t, err, "clear")
}

func linkTargetOf(t *testing.T, path string) string {
	t.Helper()
	target, err := os.Readlink(path)
	require.NoError(t, err)
	return target
}

func TestShortCommit(t *testing.T) {
	assert.Equal(t, "abc", ShortCommit("abc"))
	assert.Equal(t, "1234567", ShortCommit("123456789"))
}

func TestGitImportUseCase_RefreshStopsOnUnusableUpstream(t *testing.T) {
	env := newEnvironment(t)
	importOne(t, env, collection())
	env.serves(t, "", commitTwo, map[string]string{"skills/react-best-practices/SKILL.md": "---\nname: react-best-practices\n---\n"})

	_, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

	assert.ErrorIs(t, err, hub.ErrMissingDescription)
	assert.Equal(t, skillFile("react-best-practices", "React"), readFile(t, filepath.Join(env.skillPath(t, "react-best-practices"), "SKILL.md")))
}

func TestGitImportUseCase_RefreshStopsWhenUpstreamCannotBeCompared(t *testing.T) {
	env := newEnvironment(t)
	importOne(t, env, collection())
	require.NoError(t, os.WriteFile(filepath.Join(env.skillPath(t, "react-best-practices"), "SKILL.md"), []byte("edited\n"), 0o644))
	env.git.On("Clone", mock.Anything, repositoryURL, "", mock.Anything).Run(func(args mock.Arguments) {
		destination := args.String(3)
		writeTree(t, destination, map[string]string{"skills/react-best-practices/SKILL.md": "new", "skills/react-best-practices/locked.md": "x"})
		locked := filepath.Join(destination, "skills/react-best-practices/locked.md")
		require.NoError(t, os.Chmod(locked, 0o000))
		t.Cleanup(func() { _ = os.Chmod(locked, 0o644) })
	}).Return(commitTwo, nil).Once()

	_, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

	assert.Error(t, err)
}

func bundleRepository(command string) map[string]string {
	return map[string]string{
		".claude-plugin/plugin.json": `{"name":"sdd-skills"}`,
		"skills/prd/SKILL.md":        skillFile("prd", "PRD"),
		"commands/review.md":         command,
	}
}

func TestGitImportUseCase_RefreshRebuildsSkillsMadeFromSlashCommands(t *testing.T) {
	env := newEnvironment(t)
	env.serves(t, "", commitOne, bundleRepository("---\ndescription: Review\n---\nLook.\n"))
	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})
	require.NoError(t, err)
	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: preview, Names: []string{"sdd-skills--review"}})
	require.NoError(t, err)
	origin := env.saved(t).Skills["sdd-skills--review"].Origin
	env.serves(t, "", commitTwo, bundleRepository("---\ndescription: Review carefully\n---\nLook.\n"))

	preview2, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep, DryRun: true})
	require.NoError(t, err)
	env.serves(t, "", commitTwo, bundleRepository("---\ndescription: Review carefully\n---\nLook.\n"))
	report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

	require.NoError(t, err)
	assert.Equal(t, repositoryURL, origin.Repository)
	assert.Equal(t, commitOne, origin.Commit)
	assert.Equal(t, "sdd-skills--review would be updated to 2222222", preview2.Items[0].Message)
	assert.Equal(t, []RefreshItemDto{{Skill: "sdd-skills--review", Status: StatusUpdated, Message: "sdd-skills--review updated to 2222222"}}, report.Items)
	assert.Contains(t, readFile(t, filepath.Join(env.skillPath(t, "sdd-skills--review"), "SKILL.md")), "Review carefully")
	assert.Equal(t, commitTwo, env.saved(t).Skills["sdd-skills--review"].Origin.Commit)
}

func TestGitImportUseCase_RefreshMovesASkillMadeFromACommandOutOfALegacyDownload(t *testing.T) {
	env := newEnvironment(t)
	env.serves(t, "v1", commitOne, bundleRepository("---\ndescription: Review\n---\nLook.\n"))
	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills", Ref: "v1"})
	require.NoError(t, err)
	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: preview, Names: []string{"sdd-skills--review"}})
	require.NoError(t, err)
	current := filepath.Join(env.cache, "vercel-labs__agent-skills@v1")
	legacy := filepath.Join(env.cache, "vercel-labs__agent-skills")
	require.NoError(t, os.Rename(current, legacy))
	record := env.saved(t)
	generated := record.Skills["sdd-skills--review"]
	generated.Origin.Path = filepath.Join(legacy, "commands/review.md")
	record.Skills["sdd-skills--review"] = generated
	require.NoError(t, env.registry.Save(context.Background(), record))
	env.serves(t, "v1", commitTwo, bundleRepository("---\ndescription: Review carefully\n---\nLook.\n"))

	report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

	require.NoError(t, err)
	assert.Equal(t, StatusUpdated, itemOf(report, "sdd-skills--review").Status)
	assert.Equal(t, filepath.Join(current, "commands/review.md"), env.saved(t).Skills["sdd-skills--review"].Origin.Path)
	assert.Contains(t, readFile(t, filepath.Join(env.skillPath(t, "sdd-skills--review"), "SKILL.md")), "Review carefully")
}

func TestGitImportUseCase_SyncLeavesSkillsMadeFromARepositorysCommandsToUpdate(t *testing.T) {
	env := newEnvironment(t)
	env.serves(t, "", commitOne, bundleRepository("---\ndescription: Review\n---\nLook.\n"))
	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})
	require.NoError(t, err)
	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: preview, Names: []string{"sdd-skills--review"}})
	require.NoError(t, err)
	writeTree(t, filepath.Join(env.cache, "vercel-labs__agent-skills"), map[string]string{
		"commands/review.md": "---\ndescription: Review from a newer download an update check made\n---\nLook.\n"})

	_, err = env.hub.Repair(context.Background(), hub.RepairRequest{})

	require.NoError(t, err)
	assert.NotContains(t, readFile(t, filepath.Join(env.skillPath(t, "sdd-skills--review"), "SKILL.md")), "newer download")
	assert.Equal(t, commitOne, env.saved(t).Skills["sdd-skills--review"].Origin.Commit)
}

func TestGitImportUseCase_RefreshOfAGeneratedSkillWhoseCommandIsGone(t *testing.T) {
	env := newEnvironment(t)
	env.serves(t, "", commitOne, bundleRepository("Look.\n"))
	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})
	require.NoError(t, err)
	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: preview, Names: []string{"sdd-skills--review"}})
	require.NoError(t, err)
	env.serves(t, "", commitTwo, map[string]string{".claude-plugin/plugin.json": `{"name":"sdd-skills"}`, "skills/prd/SKILL.md": skillFile("prd", "PRD")})

	report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

	require.NoError(t, err)
	assert.Equal(t, StatusMissingUpstream, report.Items[0].Status)
	assert.True(t, exists(filepath.Join(env.skillPath(t, "sdd-skills--review"), "SKILL.md")))
}

func TestGitImportUseCase_AFailedDownloadKeepsThePreviousOne(t *testing.T) {
	env := newEnvironment(t)
	env.serves(t, "", commitOne, bundleRepository("Look.\n"))
	_, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})
	require.NoError(t, err)
	env.git.On("Clone", mock.Anything, repositoryURL, "", mock.Anything).Run(func(args mock.Arguments) {
		writeTree(t, args.String(3), map[string]string{"partial": "x"})
	}).Return("", ErrRepositoryUnreachable).Once()

	_, fetchErr := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})

	assert.ErrorIs(t, fetchErr, ErrRepositoryUnreachable)
	assert.True(t, exists(filepath.Join(env.cache, "vercel-labs__agent-skills/commands/review.md")))
	downloads, _ := filepath.Glob(filepath.Join(env.cache, "vercel-labs__agent-skills.download*"))
	assert.Empty(t, downloads)
}

func TestGitImportUseCase_RefreshOfAGeneratedSkillThatCannotBeRebuilt(t *testing.T) {
	env := newEnvironment(t)
	env.serves(t, "", commitOne, bundleRepository("Look.\n"))
	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})
	require.NoError(t, err)
	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: preview, Names: []string{"sdd-skills--review"}})
	require.NoError(t, err)
	env.serves(t, "", commitTwo, bundleRepository("v2"))
	readOnlySkill := filepath.Join(env.skillPath(t, "sdd-skills--review"), "SKILL.md")
	require.NoError(t, os.Chmod(readOnlySkill, 0o444))
	t.Cleanup(func() { _ = os.Chmod(readOnlySkill, 0o644) })

	_, refreshErr := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

	assert.Error(t, refreshErr)
}

func TestGitImportUseCase_APreviousDownloadThatCannotBeDeletedDoesNotBlockTheNewOne(t *testing.T) {
	env := newEnvironment(t)
	writeTree(t, env.cache, map[string]string{"vercel-labs__agent-skills/locked/file": "x"})
	locked := filepath.Join(env.cache, "vercel-labs__agent-skills", "locked")
	require.NoError(t, os.Chmod(locked, 0o555))
	t.Cleanup(func() {
		previous, _ := filepath.Glob(filepath.Join(env.cache, "vercel-labs__agent-skills.previous-*", "locked"))
		for _, folder := range previous {
			_ = os.Chmod(folder, 0o755)
		}
	})
	env.serves(t, "", commitOne, collection())

	_, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})

	require.NoError(t, err)
	assert.False(t, exists(filepath.Join(env.cache, "vercel-labs__agent-skills", "locked")), "the new download replaced the previous one")
	downloads, _ := filepath.Glob(filepath.Join(env.cache, "vercel-labs__agent-skills.download*"))
	assert.Empty(t, downloads)
}

func TestGitImportUseCase_APreviousDownloadThatCannotBeSetAsideIsKept(t *testing.T) {
	env := newEnvironment(t)
	writeTree(t, env.cache, map[string]string{"vercel-labs__agent-skills/commands/review.md": "Look.\n"})
	require.NoError(t, os.Chmod(env.cache, 0o555))
	t.Cleanup(func() { _ = os.Chmod(env.cache, 0o755) })
	env.git.On("Clone", mock.Anything, repositoryURL, "", mock.Anything).Return(commitOne, nil).Once()

	_, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})

	assert.Error(t, err)
	assert.Equal(t, "Look.\n", readFile(t, filepath.Join(env.cache, "vercel-labs__agent-skills/commands/review.md")))
}

func TestGitImportUseCase_ADownloadThatProducedNothingCannotReplaceThePreviousOne(t *testing.T) {
	env := newEnvironment(t)
	env.git.On("Clone", mock.Anything, repositoryURL, "", mock.Anything).Return(commitOne, nil).Once()

	_, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})

	assert.ErrorContains(t, err, "replace")
}
