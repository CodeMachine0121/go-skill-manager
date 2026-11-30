package gitimport

import (
	"context"
	"fmt"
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
	tddURL    = "https://github.com/bob/tdd-plugin.git"
	reviewURL = "https://gitlab.com/carol/review.git"
	docsURL   = "https://github.com/x/docs.git"
)

func marketplaceFile(plugins string) map[string]string {
	return map[string]string{".claude-plugin/marketplace.json": `{"name":"market","plugins":[` + plugins + `]}`}
}

const (
	tddEntry    = `{"name":"tdd","description":"Test first","source":{"source":"github","repo":"bob/tdd-plugin"}}`
	reviewEntry = `{"name":"review","description":"Review changes","source":{"source":"url","url":"https://gitlab.com/carol/review.git"}}`
	docsEntry   = `{"name":"docs","description":"Write docs","source":{"source":"git-subdir","url":"https://github.com/x/docs.git","path":"plugins/docs"}}`
)

func tddRepository(description string) map[string]string {
	return map[string]string{"skills/red-green/SKILL.md": skillFile("red-green", description), "hooks/hooks.json": "{}"}
}

func reviewRepository() map[string]string {
	return map[string]string{"skills/pr-review/SKILL.md": skillFile("pr-review", "Review")}
}

// servesAt makes the mocked clone of url at ref produce files at commit.
func (env environment) servesAt(t *testing.T, url, ref, commit string, files map[string]string) {
	t.Helper()
	env.git.On("Clone", mock.Anything, url, ref, mock.Anything).Run(func(args mock.Arguments) {
		writeTree(t, args.String(3), files)
	}).Return(commit, nil).Once()
}

// unreachable makes the mocked clone of url fail.
func (env environment) unreachable(url string) {
	env.git.On("Clone", mock.Anything, url, mock.Anything, mock.Anything).
		Return("", fmt.Errorf("%w: %s (git: not found)", ErrRepositoryUnreachable, url)).Once()
}

func fetchMarketplace(t *testing.T, env environment, files map[string]string) ImportPreviewDto {
	t.Helper()
	env.serves(t, "", commitOne, files)
	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})
	require.NoError(t, err)
	return preview
}

func names(items []ImportableDto) []string {
	found := []string{}
	for _, item := range items {
		found = append(found, item.Name)
	}
	return found
}

func TestGitImportUseCase_FetchOfAMarketplaceListsItsPlugins(t *testing.T) {
	env := newEnvironment(t)

	preview := fetchMarketplace(t, env, marketplaceFile(tddEntry+","+reviewEntry+","+docsEntry+`,{"name":"lint","source":{"source":"npm","package":"lint"}}`))

	assert.Equal(t, skill.SourceKindMarketplace, preview.Kind)
	assert.Equal(t, []BundleChoiceDto{
		{Name: "tdd", Description: "Test first", Place: "bob/tdd-plugin", Supported: true},
		{Name: "review", Description: "Review changes", Place: "carol/review", Supported: true},
		{Name: "docs", Description: "Write docs", Place: "x/docs (plugins/docs)", Supported: true},
		{Name: "lint", Reason: "not supported: not kept in a repository"},
	}, preview.Bundles)
	assert.Empty(t, preview.Skills)
	assert.Empty(t, preview.Commands)
	env.git.AssertNumberOfCalls(t, "Clone", 1)
}

func TestGitImportUseCase_ChooseBundles(t *testing.T) {
	tests := []struct {
		name             string
		plugins          string
		extra            map[string]string
		chosen           []string
		arrange          func(t *testing.T, env environment)
		expectedSkills   []string
		expectedCommands []string
		expectedExcluded []string
		expectedClones   int
	}{
		{
			name: "only the chosen plugins are downloaded", plugins: tddEntry + "," + reviewEntry + "," + docsEntry, chosen: []string{"tdd", "review"},
			arrange: func(t *testing.T, env environment) {
				env.servesAt(t, tddURL, "", commitTwo, tddRepository("Red green"))
				env.servesAt(t, reviewURL, "", commitTwo, reviewRepository())
			},
			expectedSkills: []string{"red-green", "pr-review"}, expectedExcluded: []string{skill.ExcludedHooks}, expectedClones: 3,
		},
		{
			name: "no names takes every supported plugin", plugins: tddEntry + "," + reviewEntry + `,{"name":"lint","source":{"source":"npm"}}`,
			arrange: func(t *testing.T, env environment) {
				env.servesAt(t, tddURL, "", commitTwo, tddRepository("Red green"))
				env.servesAt(t, reviewURL, "", commitTwo, reviewRepository())
			},
			expectedSkills: []string{"red-green", "pr-review"}, expectedExcluded: []string{skill.ExcludedHooks}, expectedClones: 3,
		},
		{
			name: "a plugin that is one folder of a repository", plugins: docsEntry, chosen: []string{"docs"},
			arrange: func(t *testing.T, env environment) {
				env.servesAt(t, docsURL, "", commitOne, map[string]string{
					"plugins/docs/skills/write-docs/SKILL.md": skillFile("write-docs", "Docs"), "skills/other/SKILL.md": skillFile("other", "Other"),
				})
			},
			expectedSkills: []string{"write-docs"}, expectedClones: 2,
		},
		{
			name: "a plugin fixed to a version", plugins: `{"name":"tdd","source":{"source":"github","repo":"bob/tdd-plugin","ref":"v1.2"}}`, chosen: []string{"tdd"},
			arrange: func(t *testing.T, env environment) {
				env.servesAt(t, tddURL, "v1.2", commitTwo, tddRepository("Version 1.2"))
			},
			expectedSkills: []string{"red-green"}, expectedExcluded: []string{skill.ExcludedHooks}, expectedClones: 2,
		},
		{
			name: "plugins inside and outside the marketplace's repository together", plugins: `{"name":"local","source":"./plugins/local"},` + tddEntry,
			extra: map[string]string{"plugins/local/skills/kept/SKILL.md": skillFile("kept", "Kept")},
			arrange: func(t *testing.T, env environment) {
				env.servesAt(t, tddURL, "", commitTwo, tddRepository("Red green"))
			},
			expectedSkills: []string{"kept", "red-green"}, expectedExcluded: []string{skill.ExcludedHooks}, expectedClones: 2,
		},
		{
			name: "a plugin pointing back at the marketplace's own repository", plugins: `{"name":"sdd-skills","source":{"source":"url","url":"https://github.com/Vercel-Labs/agent-skills"}}`,
			extra:          map[string]string{"skills/prd/SKILL.md": skillFile("prd", "PRD"), "commands/go.md": "---\ndescription: Go\n---\nGo"},
			expectedSkills: []string{"prd"}, expectedCommands: []string{"sdd-skills--go"}, expectedClones: 1,
		},
		{
			name: "a plugin that is another marketplace offers nothing", plugins: tddEntry + `,{"name":"suite","source":{"source":"github","repo":"carol/suite"}}`,
			arrange: func(t *testing.T, env environment) {
				env.servesAt(t, tddURL, "", commitTwo, tddRepository("Red green"))
				env.servesAt(t, "https://github.com/carol/suite.git", "", commitTwo, marketplaceFile(tddEntry))
			},
			expectedSkills: []string{"red-green"}, expectedExcluded: []string{skill.ExcludedHooks}, expectedClones: 3,
		},
		{
			name: "two plugins in one repository download it once",
			plugins: `{"name":"a","source":{"source":"git-subdir","url":"https://github.com/x/docs.git","path":"a"}},` +
				`{"name":"b","source":{"source":"git-subdir","url":"https://github.com/x/docs.git","path":"b"}}`,
			arrange: func(t *testing.T, env environment) {
				env.servesAt(t, docsURL, "", commitTwo, map[string]string{"a/skills/one/SKILL.md": skillFile("one", "One"), "b/skills/two/SKILL.md": skillFile("two", "Two")})
			},
			expectedSkills: []string{"one", "two"}, expectedClones: 2,
		},
		{
			name: "two pins of one repository are downloaded apart",
			plugins: `{"name":"old","source":{"source":"github","repo":"bob/tdd-plugin","ref":"v1"}},` +
				`{"name":"new","source":{"source":"github","repo":"bob/tdd-plugin","ref":"v2"}}`,
			arrange: func(t *testing.T, env environment) {
				env.servesAt(t, tddURL, "v1", commitTwo, map[string]string{"skills/one/SKILL.md": skillFile("one", "One")})
				env.servesAt(t, tddURL, "v2", commitTwo, map[string]string{"skills/two/SKILL.md": skillFile("two", "Two")})
			},
			expectedSkills: []string{"one", "two"}, expectedClones: 3,
		},
		{
			name: "a part left out by two plugins is reported once", plugins: tddEntry + "," + reviewEntry,
			arrange: func(t *testing.T, env environment) {
				env.servesAt(t, tddURL, "", commitTwo, tddRepository("Red green"))
				env.servesAt(t, reviewURL, "", commitTwo, map[string]string{"skills/pr-review/SKILL.md": skillFile("pr-review", "Review"), "hooks.json": "{}"})
			},
			expectedSkills: []string{"red-green", "pr-review"}, expectedExcluded: []string{skill.ExcludedHooks}, expectedClones: 3,
		},
		{
			name: "slash commands are named after their plugin", plugins: tddEntry + "," + reviewEntry,
			arrange: func(t *testing.T, env environment) {
				env.servesAt(t, tddURL, "", commitTwo, map[string]string{"commands/go.md": "---\ndescription: Go\n---\nGo"})
				env.servesAt(t, reviewURL, "", commitTwo, map[string]string{"commands/go.md": "---\ndescription: Go\n---\nGo"})
			},
			expectedSkills: []string{}, expectedCommands: []string{"tdd--go", "review--go"}, expectedClones: 3,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := newEnvironment(t)
			files := marketplaceFile(testCase.plugins)
			for path, content := range testCase.extra {
				files[path] = content
			}
			preview := fetchMarketplace(t, env, files)
			if testCase.arrange != nil {
				testCase.arrange(t, env)
			}

			chosen, err := env.useCase.ChooseBundles(context.Background(), BundleChoiceRequest{Preview: preview, Bundles: testCase.chosen})

			require.NoError(t, err)
			assert.Equal(t, testCase.expectedSkills, names(chosen.Skills))
			if testCase.expectedCommands == nil {
				testCase.expectedCommands = []string{}
			}
			assert.Equal(t, testCase.expectedCommands, names(chosen.Commands))
			assert.Equal(t, testCase.expectedExcluded, chosen.Excluded)
			env.git.AssertNumberOfCalls(t, "Clone", testCase.expectedClones)
		})
	}
}

func TestGitImportUseCase_ChooseBundlesReportsAnotherMarketplace(t *testing.T) {
	env := newEnvironment(t)
	preview := fetchMarketplace(t, env, marketplaceFile(tddEntry+`,{"name":"suite","source":{"source":"github","repo":"carol/suite"}}`))
	env.servesAt(t, tddURL, "", commitTwo, tddRepository("Red green"))
	env.servesAt(t, "https://github.com/carol/suite.git", "", commitTwo, marketplaceFile(tddEntry))

	chosen, err := env.useCase.ChooseBundles(context.Background(), BundleChoiceRequest{Preview: preview})

	require.NoError(t, err)
	assert.Equal(t, []BundleProblemDto{{Bundle: "suite", Reason: "suite is another catalogue; import carol/suite on its own"}}, chosen.Notices)
}

func TestGitImportUseCase_ChooseBundlesWithAnUnreachablePlugin(t *testing.T) {
	env := newEnvironment(t)
	preview := fetchMarketplace(t, env, marketplaceFile(tddEntry+","+reviewEntry))
	env.servesAt(t, tddURL, "", commitTwo, tddRepository("Red green"))
	env.unreachable(reviewURL)

	chosen, err := env.useCase.ChooseBundles(context.Background(), BundleChoiceRequest{Preview: preview, Bundles: []string{"tdd", "review"}})
	require.NoError(t, err)
	_, importErr := env.useCase.Import(context.Background(), ImportRequest{Preview: chosen})

	require.NoError(t, importErr)
	assert.Equal(t, []string{"red-green"}, names(chosen.Skills))
	require.Len(t, chosen.Unreachable, 1)
	assert.Equal(t, "review", chosen.Unreachable[0].Bundle)
	assert.Contains(t, chosen.Unreachable[0].Reason, "the repository could not be reached: "+reviewURL)
	record := env.saved(t)
	assert.Contains(t, record.Skills, "red-green")
	assert.NotContains(t, record.Skills, "pr-review")
}

func TestGitImportUseCase_ChooseBundlesFailures(t *testing.T) {
	tests := []struct {
		name            string
		files           map[string]string
		chosen          []string
		arrange         func(t *testing.T, env environment)
		expectedError   error
		expectedMessage string
		expectedClones  int
	}{
		{
			name: "a plugin the marketplace does not list", files: marketplaceFile(tddEntry + "," + reviewEntry), chosen: []string{"lint"},
			expectedError: ErrBundleNotListed, expectedMessage: "lint is not listed in the catalogue; it lists: tdd, review", expectedClones: 1,
		},
		{
			name: "a plugin kept outside any repository", files: marketplaceFile(`{"name":"lint","source":{"source":"npm"}}`), chosen: []string{"lint"},
			expectedError: ErrBundleNotSupported, expectedMessage: "lint", expectedClones: 1,
		},
		{
			name: "chosen plugins that hold no skills", files: marketplaceFile(tddEntry), chosen: []string{"tdd"},
			arrange: func(t *testing.T, env environment) {
				env.servesAt(t, tddURL, "", commitTwo, map[string]string{"README.md": "x"})
			},
			expectedError: ErrNoSkillsFound, expectedMessage: "the chosen plugins hold no skills or slash commands", expectedClones: 2,
		},
		{
			name: "no chosen plugin can be downloaded", files: marketplaceFile(tddEntry + "," + reviewEntry), chosen: []string{"tdd", "review"},
			arrange: func(t *testing.T, env environment) {
				env.unreachable(tddURL)
				env.unreachable(reviewURL)
			},
			expectedError: ErrBundlesUnreachable, expectedMessage: "tdd: the repository could not be reached: " + tddURL, expectedClones: 3,
		},
		{
			name: "a plugin folder missing from its repository", files: marketplaceFile(docsEntry), chosen: []string{"docs"},
			arrange: func(t *testing.T, env environment) {
				env.servesAt(t, docsURL, "", commitTwo, map[string]string{"README.md": "x"})
			},
			expectedError: ErrBundlesUnreachable, expectedMessage: "docs: plugins/docs: the repository has no such folder", expectedClones: 2,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := newEnvironment(t)
			preview := fetchMarketplace(t, env, testCase.files)
			if testCase.arrange != nil {
				testCase.arrange(t, env)
			}

			_, err := env.useCase.ChooseBundles(context.Background(), BundleChoiceRequest{Preview: preview, Bundles: testCase.chosen})

			require.ErrorIs(t, err, testCase.expectedError)
			assert.Contains(t, err.Error(), testCase.expectedMessage)
			assert.Empty(t, env.saved(t).Skills)
			env.git.AssertNumberOfCalls(t, "Clone", testCase.expectedClones)
		})
	}
}

func TestGitImportUseCase_ChooseBundlesOfARepositoryThatIsNoMarketplace(t *testing.T) {
	env := newEnvironment(t)
	env.serves(t, "", commitOne, collection())
	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})
	require.NoError(t, err)

	_, err = env.useCase.ChooseBundles(context.Background(), BundleChoiceRequest{Preview: preview, Bundles: []string{"tdd"}})

	assert.ErrorIs(t, err, ErrNotMarketplace)
}

func TestGitImportUseCase_ImportFromAMarketplacePlugin(t *testing.T) {
	env := newEnvironment(t)
	preview := fetchMarketplace(t, env, marketplaceFile(`{"name":"tdd","source":{"source":"github","repo":"bob/tdd-plugin","ref":"v1.2"}}`))
	env.servesAt(t, tddURL, "v1.2", commitTwo, map[string]string{
		"skills/red-green/SKILL.md": skillFile("red-green", "Version 1.2"), "commands/go.md": "---\ndescription: Go\n---\nGo",
	})
	chosen, err := env.useCase.ChooseBundles(context.Background(), BundleChoiceRequest{Preview: preview})
	require.NoError(t, err)

	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: chosen, Assistants: []provider.Assistant{provider.Claude}})

	require.NoError(t, err)
	record := env.saved(t)
	origin := record.Skills["red-green"].Origin
	assert.Equal(t, hub.OriginRecord{Type: "repository", Repository: tddURL, Reference: "v1.2", Subpath: "skills/red-green", Commit: commitTwo,
		ContentHash: origin.ContentHash, Bundle: "tdd", Marketplace: repositoryURL}, origin)
	assert.Equal(t, skillFile("red-green", "Version 1.2"), readFile(t, filepath.Join(env.skillPath(t, "red-green"), "SKILL.md")))
	generated := record.Skills["tdd--go"].Origin
	assert.Equal(t, tddURL, generated.Repository)
	assert.Equal(t, "v1.2", generated.Reference)
	assert.Equal(t, commitTwo, generated.Commit)
	assert.Equal(t, repositoryURL, generated.Marketplace)
	assert.Equal(t, "tdd", generated.Bundle)
}

func TestGitImportUseCase_ImportSameNameSkillsFromTwoPlugins(t *testing.T) {
	env := newEnvironment(t)
	preview := fetchMarketplace(t, env, marketplaceFile(tddEntry+","+reviewEntry))
	env.servesAt(t, tddURL, "", commitTwo, map[string]string{"skills/checklist/SKILL.md": skillFile("checklist", "From tdd")})
	env.servesAt(t, reviewURL, "", commitTwo, map[string]string{"skills/checklist/SKILL.md": skillFile("checklist", "From review")})
	chosen, err := env.useCase.ChooseBundles(context.Background(), BundleChoiceRequest{Preview: preview})
	require.NoError(t, err)

	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: chosen})

	require.ErrorIs(t, err, hub.ErrSkillExists)
	assert.Contains(t, err.Error(), "checklist: the library already holds a skill with this name; take it in under another name")
	assert.Len(t, env.saved(t).Skills, 1)
	assert.Equal(t, skillFile("checklist", "From tdd"), readFile(t, filepath.Join(env.skillPath(t, "checklist"), "SKILL.md")))
}

func TestGitImportUseCase_ImportFromAPluginInsideTheMarketplace(t *testing.T) {
	env := newEnvironment(t)
	files := marketplaceFile(`{"name":"local","source":"./plugins/local"}`)
	files["plugins/local/skills/kept/SKILL.md"] = skillFile("kept", "Kept")
	preview := fetchMarketplace(t, env, files)
	chosen, err := env.useCase.ChooseBundles(context.Background(), BundleChoiceRequest{Preview: preview})
	require.NoError(t, err)

	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: chosen})

	require.NoError(t, err)
	origin := env.saved(t).Skills["kept"].Origin
	assert.Equal(t, hub.OriginRecord{Type: "repository", Repository: repositoryURL, Subpath: "plugins/local/skills/kept", Commit: commitOne,
		ContentHash: origin.ContentHash, Bundle: "local", BundlePath: "plugins/local", Marketplace: repositoryURL}, origin)
}

func TestGitImportUseCase_ImportFromAMarketplaceThatIsItsOwnPlugin(t *testing.T) {
	env := newEnvironment(t)
	files := marketplaceFile(`{"name":"sdd-skills","source":"./"}`)
	files["skills/prd/SKILL.md"] = skillFile("prd", "PRD")
	preview := fetchMarketplace(t, env, files)
	chosen, err := env.useCase.ChooseBundles(context.Background(), BundleChoiceRequest{Preview: preview})
	require.NoError(t, err)

	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: chosen})

	require.NoError(t, err)
	assert.Equal(t, skill.SourceKindMarketplace, preview.Kind)
	assert.Equal(t, []BundleChoiceDto{{Name: "sdd-skills", Place: "this repository", Supported: true}}, preview.Bundles)
	assert.Empty(t, preview.Skills)
	origin := env.saved(t).Skills["prd"].Origin
	assert.Equal(t, "", origin.BundlePath)
	assert.Equal(t, "skills/prd", origin.Subpath)
}

func TestGitImportUseCase_ChooseBundlesWithABrokenSlashCommand(t *testing.T) {
	env := newEnvironment(t)
	preview := fetchMarketplace(t, env, marketplaceFile(tddEntry))
	env.servesAt(t, tddURL, "", commitTwo, map[string]string{"commands/bad.md": "---\nname: [x\n---\n"})

	_, err := env.useCase.ChooseBundles(context.Background(), BundleChoiceRequest{Preview: preview})

	assert.ErrorIs(t, err, skill.ErrInvalidDocument)
}
