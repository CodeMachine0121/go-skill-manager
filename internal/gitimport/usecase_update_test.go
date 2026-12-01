package gitimport

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
)

// sourceKey finds the key of the update source called name.
func sourceKey(t *testing.T, env environment, name string) string {
	t.Helper()
	sources, err := env.useCase.UpdateSources(context.Background())
	require.NoError(t, err)
	for _, source := range sources {
		if source.Name == name {
			return source.Key
		}
	}
	require.Failf(t, "no update source", "%s", name)
	return ""
}

func TestGitImportUseCase_UpdateSources(t *testing.T) {
	tests := []struct {
		name     string
		arrange  func(t *testing.T, env environment)
		expected []UpdateSourceDto
	}{
		{
			name: "a marketplace plugin with its skills and slash commands is one source",
			arrange: func(t *testing.T, env environment) {
				files := marketplaceFile(`{"name":"sdd-skills","source":"./"}`)
				files["skills/prd/SKILL.md"] = skillFile("prd", "PRD")
				files["skills/implement/SKILL.md"] = skillFile("implement", "Implement")
				files["commands/go.md"] = "---\ndescription: Go\n---\nGo."
				preview := fetchMarketplace(t, env, files)
				chosen, err := env.useCase.ChooseBundles(context.Background(), BundleChoiceRequest{Preview: preview})
				require.NoError(t, err)
				_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: chosen})
				require.NoError(t, err)
			},
			expected: []UpdateSourceDto{{Name: "sdd-skills", From: "vercel-labs/agent-skills", Skills: []string{"implement", "prd", "sdd-skills--go"}}},
		},
		{
			name: "another repository is one source",
			arrange: func(t *testing.T, env environment) {
				env.serves(t, "", commitOne, collection())
				preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})
				require.NoError(t, err)
				_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: preview, Names: []string{"react-best-practices", "vercel-cli"}})
				require.NoError(t, err)
			},
			expected: []UpdateSourceDto{{Name: "vercel-labs/agent-skills", Skills: []string{"react-best-practices", "vercel-cli"}}},
		},
		{
			name: "two plugins of one marketplace are two sources",
			arrange: func(t *testing.T, env environment) {
				importFromMarketplace(t, env, tddRepository("Red green"), reviewRepository())
			},
			expected: []UpdateSourceDto{
				{Name: "review", From: "vercel-labs/agent-skills", Skills: []string{"pr-review"}},
				{Name: "tdd", From: "vercel-labs/agent-skills", Skills: []string{"red-green"}},
			},
		},
		{
			name: "skills not imported from a repository have no source",
			arrange: func(t *testing.T, env environment) {
				importFromMarketplace(t, env, tddRepository("Red green"), reviewRepository())
				writeTree(t, filepath.Join(env.home, "work"), map[string]string{"my-notes/SKILL.md": skillFile("my-notes", "Notes")})
				_, err := env.hub.Admit(context.Background(), hub.AdmitRequest{Skills: []hub.AdmissionVo{{
					Name: "my-notes", Source: filepath.Join(env.home, "work/my-notes"), Placement: hub.PlacementLink,
					Origin: hub.OriginVo{Type: hub.OriginFolder, Path: filepath.Join(env.home, "work/my-notes")},
				}}})
				require.NoError(t, err)
			},
			expected: []UpdateSourceDto{
				{Name: "review", From: "vercel-labs/agent-skills", Skills: []string{"pr-review"}},
				{Name: "tdd", From: "vercel-labs/agent-skills", Skills: []string{"red-green"}},
			},
		},
		{
			name:     "nothing imported from a repository",
			arrange:  func(*testing.T, environment) {},
			expected: []UpdateSourceDto{},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := newEnvironment(t)
			testCase.arrange(t, env)

			sources, err := env.useCase.UpdateSources(context.Background())

			require.NoError(t, err)
			for index := range sources {
				assert.NotEmpty(t, sources[index].Key)
				sources[index].Key = ""
			}
			assert.Equal(t, testCase.expected, sources)
		})
	}
}

func TestGitImportUseCase_UpdateSourcesOfARepositoryAtABranch(t *testing.T) {
	env := newEnvironment(t)
	env.serves(t, "v2", commitOne, collection())
	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills", Ref: "v2"})
	require.NoError(t, err)
	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: preview, Names: []string{"vercel-cli"}})
	require.NoError(t, err)

	sources, err := env.useCase.UpdateSources(context.Background())

	require.NoError(t, err)
	require.Len(t, sources, 1)
	assert.Equal(t, "vercel-labs/agent-skills @ v2", sources[0].Name)
}

func TestGitImportUseCase_UpdateSourcesOfABrokenRegistry(t *testing.T) {
	env := newEnvironment(t)
	writeTree(t, filepath.Join(env.library, hub.MetadataDirectory), map[string]string{"registry.json": "{broken"})

	_, err := env.useCase.UpdateSources(context.Background())

	assert.Error(t, err)
}

func TestGitImportUseCase_CheckSource(t *testing.T) {
	tests := []struct {
		name           string
		arrange        func(t *testing.T, env environment)
		expectedMark   SourceMark
		expectedReason string
	}{
		{
			name: "new changes to one skill",
			arrange: func(t *testing.T, env environment) {
				env.serves(t, "", commitOne, marketplaceFile(tddEntry+","+reviewEntry))
				env.servesAt(t, tddURL, "", commitTwo, tddRepository("Red green v2"))
			},
			expectedMark: MarkUpdateAvailable,
		},
		{
			name: "nothing new",
			arrange: func(t *testing.T, env environment) {
				env.serves(t, "", commitOne, marketplaceFile(tddEntry+","+reviewEntry))
				env.servesAt(t, tddURL, "", commitOne, tddRepository("Red green"))
			},
			expectedMark: MarkUpToDate,
		},
		{
			name: "a new commit that changes no file",
			arrange: func(t *testing.T, env environment) {
				env.serves(t, "", commitOne, marketplaceFile(tddEntry+","+reviewEntry))
				env.servesAt(t, tddURL, "", commitTwo, tddRepository("Red green"))
			},
			expectedMark: MarkUpToDate,
		},
		{
			name: "the plugin added a skill",
			arrange: func(t *testing.T, env environment) {
				env.serves(t, "", commitOne, marketplaceFile(tddEntry+","+reviewEntry))
				files := tddRepository("Red green")
				files["skills/new-one/SKILL.md"] = skillFile("new-one", "New")
				env.servesAt(t, tddURL, "", commitTwo, files)
			},
			expectedMark: MarkUpdateAvailable,
		},
		{
			name: "the repository cannot be reached",
			arrange: func(t *testing.T, env environment) {
				env.serves(t, "", commitOne, marketplaceFile(tddEntry+","+reviewEntry))
				env.unreachable(tddURL)
			},
			expectedMark: MarkUnreachable, expectedReason: "red-green: the repository could not be reached: " + tddURL + " (git: not found)",
		},
		{
			name: "the plugin is no longer listed",
			arrange: func(t *testing.T, env environment) {
				env.serves(t, "", commitOne, marketplaceFile(reviewEntry))
			},
			expectedMark: MarkNoLongerListed,
		},
		{
			name: "the plugin moved",
			arrange: func(t *testing.T, env environment) {
				env.serves(t, "", commitOne, marketplaceFile(`{"name":"tdd","source":{"source":"github","repo":"dave/tdd"}},`+reviewEntry))
				env.servesAt(t, daveURL, "", commitTwo, tddRepository("Red green"))
			},
			expectedMark: MarkUpdateAvailable, expectedReason: "tdd moved to dave/tdd",
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := newEnvironment(t)
			importFromMarketplace(t, env, tddRepository("Red green"), reviewRepository())
			key := sourceKey(t, env, "tdd")
			testCase.arrange(t, env)

			check, err := env.useCase.CheckSource(context.Background(), key)

			require.NoError(t, err)
			assert.Equal(t, testCase.expectedMark, check.Mark)
			assert.Equal(t, testCase.expectedReason, check.Reason)
			assert.Equal(t, skillFile("red-green", "Red green"), readFile(t, filepath.Join(env.skillPath(t, "red-green"), "SKILL.md")))
			env.git.AssertExpectations(t)
		})
	}
}

func TestGitImportUseCase_CheckSourceThatIsNotImported(t *testing.T) {
	env := newEnvironment(t)

	_, err := env.useCase.CheckSource(context.Background(), "repository nowhere#")

	assert.ErrorIs(t, err, ErrNotImported)
}

func TestGitImportUseCase_RefreshOfChosenSources(t *testing.T) {
	tests := []struct {
		name            string
		sources         []string
		arrange         func(t *testing.T, env environment)
		expectedUpdated []string
		expectedClones  int
	}{
		{
			name: "one source", sources: []string{"tdd"},
			arrange: func(t *testing.T, env environment) {
				env.serves(t, "", commitOne, marketplaceFile(tddEntry+","+reviewEntry))
				env.servesAt(t, tddURL, "", commitTwo, tddRepository("Red green v2"))
			},
			expectedUpdated: []string{"red-green"}, expectedClones: 3 + 2,
		},
		{
			name: "two sources in one call", sources: []string{"tdd", "review"},
			arrange: func(t *testing.T, env environment) {
				env.serves(t, "", commitOne, marketplaceFile(tddEntry+","+reviewEntry))
				env.servesAt(t, tddURL, "", commitTwo, tddRepository("Red green v2"))
				env.servesAt(t, reviewURL, "", commitTwo, map[string]string{"skills/pr-review/SKILL.md": skillFile("pr-review", "Review v2")})
			},
			expectedUpdated: []string{"pr-review", "red-green"}, expectedClones: 3 + 3,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := newEnvironment(t)
			importFromMarketplace(t, env, tddRepository("Red green"), reviewRepository())
			keys := []string{}
			for _, name := range testCase.sources {
				keys = append(keys, sourceKey(t, env, name))
			}
			testCase.arrange(t, env)

			report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Sources: keys, Policy: PolicyKeep})

			require.NoError(t, err)
			updated := []string{}
			for _, item := range report.Items {
				if item.Status == StatusUpdated {
					updated = append(updated, item.Skill)
				}
			}
			assert.ElementsMatch(t, testCase.expectedUpdated, updated)
			assert.Len(t, report.Items, len(testCase.expectedUpdated))
			env.git.AssertNumberOfCalls(t, "Clone", testCase.expectedClones)
		})
	}
}

func TestGitImportUseCase_RefreshOfAnUnknownSource(t *testing.T) {
	env := newEnvironment(t)
	importFromMarketplace(t, env, tddRepository("Red green"), reviewRepository())

	_, err := env.useCase.Refresh(context.Background(), RefreshRequest{Sources: []string{"repository nowhere#"}})

	assert.ErrorIs(t, err, ErrNotImported)
}

func TestGitImportUseCase_RefreshOfASourceWhereOnlyOneSkillChanged(t *testing.T) {
	env := newEnvironment(t)
	two := map[string]string{"skills/red-green/SKILL.md": skillFile("red-green", "Red green"), "skills/refactor/SKILL.md": skillFile("refactor", "Refactor"),
		"commands/go.md": "---\ndescription: Go\n---\nGo."}
	importFromMarketplace(t, env, two, reviewRepository())
	key := sourceKey(t, env, "tdd")
	env.serves(t, "", commitOne, marketplaceFile(tddEntry+","+reviewEntry))
	changed := map[string]string{"skills/red-green/SKILL.md": skillFile("red-green", "Red green v2"), "skills/refactor/SKILL.md": skillFile("refactor", "Refactor"),
		"commands/go.md": "---\ndescription: Go\n---\nGo."}
	env.servesAt(t, tddURL, "", commitTwo, changed)

	report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Sources: []string{key}, Policy: PolicyAsk, DryRun: true})

	require.NoError(t, err)
	assert.Equal(t, RefreshItemDto{Skill: "red-green", Status: StatusUpdated, Message: "red-green would be updated to 2222222"}, itemOf(report, "red-green"))
	assert.Equal(t, RefreshItemDto{Skill: "refactor", Status: StatusUpToDate, Message: "refactor is up to date"}, itemOf(report, "refactor"))
	assert.Equal(t, RefreshItemDto{Skill: "tdd--go", Status: StatusUpToDate, Message: "tdd--go is up to date"}, itemOf(report, "tdd--go"))
	assert.Equal(t, skillFile("red-green", "Red green"), readFile(t, filepath.Join(env.skillPath(t, "red-green"), "SKILL.md")))
}

func TestGitImportUseCase_RefreshOfEditedSkillsInASource(t *testing.T) {
	tests := []struct {
		name            string
		policy          EditPolicy
		overwrite       []string
		upstreamChanges bool
		expectedStatus  RefreshStatus
		expectedChanged []string
		expectedContent string
	}{
		{name: "kept by default", policy: PolicyKeep, upstreamChanges: true,
			expectedStatus: StatusKeptLocalEdits, expectedChanged: []string{"SKILL.md"}, expectedContent: "mine\n"},
		{name: "replaced when named for overwriting", policy: PolicyKeep, overwrite: []string{"red-green"}, upstreamChanges: true,
			expectedStatus: StatusUpdated, expectedContent: skillFile("red-green", "Red green v2")},
		{name: "reported when the developer decides", policy: PolicyAsk, upstreamChanges: true,
			expectedStatus: StatusConflict, expectedChanged: []string{"SKILL.md"}, expectedContent: "mine\n"},
		{name: "up to date when the upstream did not change it", policy: PolicyAsk,
			expectedStatus: StatusUpToDate, expectedContent: "mine\n"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := newEnvironment(t)
			two := map[string]string{"skills/red-green/SKILL.md": skillFile("red-green", "Red green"), "skills/refactor/SKILL.md": skillFile("refactor", "Refactor")}
			importFromMarketplace(t, env, two, reviewRepository())
			key := sourceKey(t, env, "tdd")
			skillPath := filepath.Join(env.skillPath(t, "red-green"), "SKILL.md")
			require.NoError(t, os.WriteFile(skillPath, []byte("mine\n"), 0o644))
			upstream := map[string]string{"skills/red-green/SKILL.md": skillFile("red-green", "Red green"), "skills/refactor/SKILL.md": skillFile("refactor", "Refactor v2")}
			if testCase.upstreamChanges {
				upstream["skills/red-green/SKILL.md"] = skillFile("red-green", "Red green v2")
			}
			env.serves(t, "", commitOne, marketplaceFile(tddEntry+","+reviewEntry))
			env.servesAt(t, tddURL, "", commitTwo, upstream)

			report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Sources: []string{key}, Policy: testCase.policy, Overwrite: testCase.overwrite})

			require.NoError(t, err)
			item := itemOf(report, "red-green")
			assert.Equal(t, testCase.expectedStatus, item.Status)
			assert.Equal(t, testCase.expectedChanged, item.ChangedFiles)
			assert.Equal(t, testCase.expectedContent, readFile(t, skillPath))
		})
	}
}

func TestGitImportUseCase_CheckSourceOfAnEditedSkillWithANewerVersion(t *testing.T) {
	env := newEnvironment(t)
	importFromMarketplace(t, env, tddRepository("Red green"), reviewRepository())
	key := sourceKey(t, env, "tdd")
	require.NoError(t, os.WriteFile(filepath.Join(env.skillPath(t, "red-green"), "SKILL.md"), []byte("mine\n"), 0o644))
	env.serves(t, "", commitOne, marketplaceFile(tddEntry+","+reviewEntry))
	env.servesAt(t, tddURL, "", commitTwo, tddRepository("Red green v2"))

	check, err := env.useCase.CheckSource(context.Background(), key)

	require.NoError(t, err)
	assert.Equal(t, MarkUpdateAvailable, check.Mark)
	assert.Equal(t, StatusConflict, check.Items[0].Status)
}

func TestGitImportUseCase_CheckSourceGivesTheFirstReasonItCouldNotReach(t *testing.T) {
	env := newEnvironment(t)
	importFromMarketplace(t, env, map[string]string{
		"skills/red-green/SKILL.md": skillFile("red-green", "Red green"), "skills/refactor/SKILL.md": skillFile("refactor", "Refactor"),
	}, reviewRepository())
	key := sourceKey(t, env, "tdd")
	env.unreachable(repositoryURL)

	check, err := env.useCase.CheckSource(context.Background(), key)

	require.NoError(t, err)
	assert.Equal(t, MarkUnreachable, check.Mark)
	assert.Equal(t, "red-green: the repository could not be reached: "+repositoryURL+" (git: not found)", check.Reason)
}

func TestGitImportUseCase_RefreshFollowsAPluginMovedToAnotherFolderOfAnUnchangedRepository(t *testing.T) {
	env := newEnvironment(t)
	entry := func(path string) string {
		return `{"name":"docs","source":{"source":"git-subdir","url":"https://github.com/x/docs.git","path":"` + path + `"}}`
	}
	preview := fetchMarketplace(t, env, marketplaceFile(entry("a")))
	repository := map[string]string{"a/skills/write/SKILL.md": skillFile("write", "Old"), "b/skills/write/SKILL.md": skillFile("write", "New")}
	env.servesAt(t, docsURL, "", commitTwo, repository)
	chosen, err := env.useCase.ChooseBundles(context.Background(), BundleChoiceRequest{Preview: preview})
	require.NoError(t, err)
	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: chosen})
	require.NoError(t, err)
	env.serves(t, "", commitTwo, marketplaceFile(entry("b")))
	env.servesAt(t, docsURL, "", commitTwo, repository)

	report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

	require.NoError(t, err)
	assert.Equal(t, StatusUpdated, itemOf(report, "write").Status)
	assert.Equal(t, skillFile("write", "New"), readFile(t, filepath.Join(env.skillPath(t, "write"), "SKILL.md")))
}

func TestGitImportUseCase_PreviewUpdateChangesNothing(t *testing.T) {
	env := newEnvironment(t)
	importFromMarketplace(t, env, tddRepository("Red green"), reviewRepository())
	key := sourceKey(t, env, "tdd")
	require.NoError(t, os.WriteFile(filepath.Join(env.skillPath(t, "red-green"), "SKILL.md"), []byte("mine\n"), 0o644))
	env.serves(t, "", commitOne, marketplaceFile(tddEntry+","+reviewEntry))
	env.servesAt(t, tddURL, "", commitTwo, tddRepository("Red green v2"))

	report, err := env.useCase.PreviewUpdate(context.Background(), []string{key})

	require.NoError(t, err)
	assert.Equal(t, StatusConflict, itemOf(report, "red-green").Status)
	assert.Equal(t, []string{"SKILL.md"}, itemOf(report, "red-green").ChangedFiles)
	assert.Equal(t, "mine\n", readFile(t, filepath.Join(env.skillPath(t, "red-green"), "SKILL.md")))
}
