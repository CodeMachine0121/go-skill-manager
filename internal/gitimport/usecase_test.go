package gitimport

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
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
	assert.Len(t, report.Changes, 3, "the clone, then two skills each connected")
	record := env.saved(t)
	assert.Len(t, record.Skills, 2)
	origin := record.Skills["react-best-practices"].Origin
	assert.Equal(t, "owned", record.Skills["react-best-practices"].Kind)
	assert.Equal(t, hub.OriginRecord{Type: "repository", Repository: repositoryURL, Subpath: "skills/react-best-practices", Commit: commitOne, ContentHash: origin.ContentHash}, origin)
	assert.Equal(t, filepath.Join(env.library, "agent-skills", "skills/react-best-practices"), linkTargetOf(t, filepath.Join(env.home, ".claude/skills/react-best-practices")))
	assert.Equal(t, "x", readFile(t, filepath.Join(env.library, "agent-skills", "README.md")))
	assert.True(t, exists(filepath.Join(env.library, "agent-skills", "skills/composition-patterns")), "the clone is kept whole")
	assert.Equal(t, hub.PluginRecord{Source: "repository " + repositoryURL + "##", Commit: commitOne, ContentHash: record.Plugins["agent-skills"].ContentHash,
		Offered: []string{"skills/composition-patterns", "skills/deploy-to-vercel", "skills/react-best-practices", "skills/unnamed-folder",
			"skills/vercel-cli", "skills/web-design-guidelines"}}, record.Plugins["agent-skills"])
	assert.False(t, exists(preview.Download), "the clone the preview was read from is gone")
}

func TestGitImportUseCase_ImportKeepsTheRepositorysHistory(t *testing.T) {
	env := newEnvironment(t)
	env.servesClone(t, commitOne, collection())
	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})
	require.NoError(t, err)

	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: preview, Names: []string{"vercel-cli"}})

	require.NoError(t, err)
	assert.Equal(t, "ref: "+commitOne, readFile(t, filepath.Join(env.library, "agent-skills", ".git", "HEAD")))
	env.git.AssertCalled(t, "Clone", mock.Anything, repositoryURL, "", mock.Anything, true)
	entries, _ := os.ReadDir(filepath.Join(env.library, hub.MetadataDirectory, "downloads"))
	assert.Empty(t, entries, "no clone is kept outside the library's folders")
}

func TestGitImportUseCase_DiscardRemovesTheClones(t *testing.T) {
	env := newEnvironment(t)
	env.serves(t, "", commitOne, collection())
	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})
	require.NoError(t, err)
	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: preview, DryRun: true})
	require.NoError(t, err)
	require.True(t, exists(preview.Download), "a preview of the import keeps the clone for the import")

	env.useCase.Discard(preview)

	assert.False(t, exists(preview.Download))
	assert.Empty(t, env.saved(t).Skills)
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
				env.git.On("Clone", mock.Anything, repositoryURL, "", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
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
			assert.Empty(t, env.downloadsLeft(t))
			assert.False(t, exists(filepath.Join(env.library, "react-best-practices")))
		})
	}
}

func TestGitImportUseCase_FetchOfAnUnreadableRepository(t *testing.T) {
	env := newEnvironment(t)
	env.git.On("Clone", mock.Anything, repositoryURL, "", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		writeTree(t, args.String(3), map[string]string{"plugin.json": `{"name":"b"}`, "commands/bad.md": "---\nname: [x\n---\n"})
	}).Return(commitOne, nil)

	_, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})

	assert.ErrorIs(t, err, skill.ErrInvalidDocument)
	assert.Empty(t, env.downloadsLeft(t))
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
			require.NotEmpty(t, report.Items)
			assert.Equal(t, "react-best-practices", report.Items[0].Skill)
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
	env.git.On("Clone", mock.Anything, repositoryURL, "", mock.Anything, mock.Anything).Return("", errors.New("network down")).Once()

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
	env.git.On("Clone", mock.Anything, "/srv/odd repo", "",
		mock.MatchedBy(func(destination string) bool {
			return strings.HasPrefix(filepath.Base(destination), "repository__odd repo-")
		}), mock.Anything).Run(func(args mock.Arguments) {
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

func TestGitImportUseCase_ADownloadFolderThatCannotBeMadeFails(t *testing.T) {
	env := newEnvironment(t)
	writeTree(t, filepath.Join(env.library, hub.MetadataDirectory), map[string]string{"downloads": "not a folder"})

	_, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})

	assert.ErrorContains(t, err, "create")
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
	env.git.On("Clone", mock.Anything, repositoryURL, "", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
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

func TestGitImportUseCase_RefreshFollowsASkillMadeFromACommandAnEarlierVersionKeptInItsCache(t *testing.T) {
	for _, testCase := range []struct {
		name  string
		ref   string
		cache string
	}{
		{name: "in the cache folder named after the repository and ref", ref: "v1", cache: "vercel-labs__agent-skills@v1"},
		{name: "in the cache folder named after the repository alone", ref: "v1", cache: "vercel-labs__agent-skills"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			env := newEnvironment(t)
			env.serves(t, testCase.ref, commitOne, bundleRepository("---\ndescription: Review\n---\nLook.\n"))
			preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills", Ref: testCase.ref})
			require.NoError(t, err)
			_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: preview, Names: []string{"sdd-skills--review"}})
			require.NoError(t, err)
			record := env.saved(t)
			generated := record.Skills["sdd-skills--review"]
			generated.Origin.Path = filepath.Join(env.library, hub.MetadataDirectory, "cache", testCase.cache, "commands/review.md")
			generated.Origin.Subpath = ""
			record.Skills["sdd-skills--review"] = generated
			require.NoError(t, env.registry.Save(context.Background(), record))
			env.serves(t, testCase.ref, commitTwo, bundleRepository("---\ndescription: Review carefully\n---\nLook.\n"))

			report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

			require.NoError(t, err)
			assert.Equal(t, StatusUpdated, itemOf(report, "sdd-skills--review").Status)
			origin := env.saved(t).Skills["sdd-skills--review"].Origin
			assert.Empty(t, origin.Path)
			assert.Equal(t, "commands/review.md", origin.Subpath)
			assert.Contains(t, readFile(t, filepath.Join(env.skillPath(t, "sdd-skills--review"), "SKILL.md")), "Review carefully")
		})
	}
	t.Run("an unchanged command only records where it sits in the repository", func(t *testing.T) {
		env := newEnvironment(t)
		env.serves(t, "", commitOne, bundleRepository("---\ndescription: Review\n---\nLook.\n"))
		preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})
		require.NoError(t, err)
		_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: preview, Names: []string{"sdd-skills--review"}})
		require.NoError(t, err)
		record := env.saved(t)
		generated := record.Skills["sdd-skills--review"]
		generated.Origin.Path = filepath.Join(env.library, hub.MetadataDirectory, "cache", "vercel-labs__agent-skills", "commands/review.md")
		generated.Origin.Subpath = ""
		record.Skills["sdd-skills--review"] = generated
		require.NoError(t, env.registry.Save(context.Background(), record))
		env.serves(t, "", commitTwo, bundleRepository("---\ndescription: Review\n---\nLook.\n"))

		report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

		require.NoError(t, err)
		assert.Equal(t, StatusUpToDate, itemOf(report, "sdd-skills--review").Status)
		origin := env.saved(t).Skills["sdd-skills--review"].Origin
		assert.Empty(t, origin.Path)
		assert.Equal(t, "commands/review.md", origin.Subpath)
		assert.Equal(t, commitOne, origin.Commit)
	})
}

func TestGitImportUseCase_ASkillMadeFromARepositorysCommandRecordsWhereTheCommandSits(t *testing.T) {
	env := newEnvironment(t)
	env.serves(t, "", commitOne, bundleRepository("---\ndescription: Review\n---\nLook.\n"))
	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})
	require.NoError(t, err)

	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: preview, Names: []string{"sdd-skills--review"}})

	require.NoError(t, err)
	origin := env.saved(t).Skills["sdd-skills--review"].Origin
	assert.Empty(t, origin.Path, "the clone it was read from is gone")
	assert.Equal(t, "commands/review.md", origin.Subpath)
	repaired, err := env.hub.Repair(context.Background(), hub.RepairRequest{})
	require.NoError(t, err)
	assert.Equal(t, []string{"Everything is in order"}, repaired.Notes)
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

func TestGitImportUseCase_AFailedCloneLeavesNothingBehind(t *testing.T) {
	env := newEnvironment(t)
	env.git.On("Clone", mock.Anything, repositoryURL, "", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		writeTree(t, args.String(3), map[string]string{"partial": "x"})
	}).Return("", ErrRepositoryUnreachable).Once()

	_, fetchErr := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})

	assert.ErrorIs(t, fetchErr, ErrRepositoryUnreachable)
	assert.Empty(t, env.downloadsLeft(t))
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
