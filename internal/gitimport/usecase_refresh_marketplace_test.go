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

const daveURL = "https://github.com/dave/tdd.git"

// importFromMarketplace imports every skill and slash command of tdd and review, listed by the test marketplace.
func importFromMarketplace(t *testing.T, env environment, tdd, review map[string]string) {
	t.Helper()
	preview := fetchMarketplace(t, env, marketplaceFile(tddEntry+","+reviewEntry))
	env.servesAt(t, tddURL, "", commitOne, tdd)
	env.servesAt(t, reviewURL, "", commitOne, review)
	chosen, err := env.useCase.ChooseBundles(context.Background(), BundleChoiceRequest{Preview: preview})
	require.NoError(t, err)
	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: chosen})
	require.NoError(t, err)
}

func itemOf(report RefreshReportDto, skill string) RefreshItemDto {
	for _, item := range report.Items {
		if item.Skill == skill {
			return item
		}
	}
	return RefreshItemDto{}
}

func TestGitImportUseCase_RefreshFollowsTheMarketplace(t *testing.T) {
	tests := []struct {
		name            string
		arrange         func(t *testing.T, env environment)
		expectedItem    RefreshItemDto
		expectedNotices []string
		expectedContent string
		expectedOrigin  string
	}{
		{
			name: "the plugin's repository has new changes",
			arrange: func(t *testing.T, env environment) {
				env.serves(t, "", commitOne, marketplaceFile(tddEntry+","+reviewEntry))
				env.servesAt(t, tddURL, "", commitTwo, tddRepository("Red green v2"))
				env.servesAt(t, reviewURL, "", commitOne, reviewRepository())
			},
			expectedItem:    RefreshItemDto{Skill: "red-green", Status: StatusUpdated, Message: "red-green updated to 2222222"},
			expectedContent: skillFile("red-green", "Red green v2"), expectedOrigin: tddURL,
		},
		{
			name: "nothing changed",
			arrange: func(t *testing.T, env environment) {
				env.serves(t, "", commitOne, marketplaceFile(tddEntry+","+reviewEntry))
				env.servesAt(t, tddURL, "", commitOne, tddRepository("Red green"))
				env.servesAt(t, reviewURL, "", commitOne, reviewRepository())
			},
			expectedItem:    RefreshItemDto{Skill: "red-green", Status: StatusUpToDate, Message: "red-green is up to date"},
			expectedContent: skillFile("red-green", "Red green"), expectedOrigin: tddURL,
		},
		{
			name: "the marketplace moved the plugin",
			arrange: func(t *testing.T, env environment) {
				env.serves(t, "", commitOne, marketplaceFile(`{"name":"tdd","source":{"source":"github","repo":"dave/tdd"}},`+reviewEntry))
				env.servesAt(t, daveURL, "", commitTwo, tddRepository("Red green at dave"))
				env.servesAt(t, reviewURL, "", commitOne, reviewRepository())
			},
			expectedItem:    RefreshItemDto{Skill: "red-green", Status: StatusUpdated, Message: "red-green updated to 2222222"},
			expectedNotices: []string{"tdd moved to dave/tdd"},
			expectedContent: skillFile("red-green", "Red green at dave"), expectedOrigin: daveURL,
		},
		{
			name: "the marketplace fixed the plugin to another version",
			arrange: func(t *testing.T, env environment) {
				env.serves(t, "", commitOne, marketplaceFile(`{"name":"tdd","source":{"source":"github","repo":"bob/tdd-plugin","ref":"v1.0"}},`+reviewEntry))
				env.servesAt(t, tddURL, "v1.0", commitTwo, tddRepository("Red green v1.0"))
				env.servesAt(t, reviewURL, "", commitOne, reviewRepository())
			},
			expectedItem:    RefreshItemDto{Skill: "red-green", Status: StatusUpdated, Message: "red-green updated to 2222222"},
			expectedNotices: []string{"tdd now follows v1.0 instead of the latest version"},
			expectedContent: skillFile("red-green", "Red green v1.0"), expectedOrigin: tddURL,
		},
		{
			name: "the plugin is no longer listed",
			arrange: func(t *testing.T, env environment) {
				env.serves(t, "", commitOne, marketplaceFile(reviewEntry))
				env.servesAt(t, reviewURL, "", commitOne, reviewRepository())
			},
			expectedItem:    RefreshItemDto{Skill: "red-green", Status: StatusNotListed, Message: "red-green kept: tdd is no longer listed in the catalogue"},
			expectedContent: skillFile("red-green", "Red green"), expectedOrigin: tddURL,
		},
		{
			name: "the plugin's repository cannot be reached",
			arrange: func(t *testing.T, env environment) {
				env.serves(t, "", commitOne, marketplaceFile(tddEntry+","+reviewEntry))
				env.unreachable(tddURL)
				env.servesAt(t, reviewURL, "", commitTwo, map[string]string{"skills/pr-review/SKILL.md": skillFile("pr-review", "Review v2")})
			},
			expectedItem: RefreshItemDto{Skill: "red-green", Status: StatusUnreachable,
				Message: "red-green: the repository could not be reached: " + tddURL + " (git: not found)"},
			expectedContent: skillFile("red-green", "Red green"), expectedOrigin: tddURL,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := newEnvironment(t)
			importFromMarketplace(t, env, tddRepository("Red green"), reviewRepository())
			testCase.arrange(t, env)

			report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

			require.NoError(t, err)
			assert.Equal(t, testCase.expectedItem, itemOf(report, "red-green"))
			assert.Equal(t, testCase.expectedNotices, report.Notices)
			assert.Equal(t, testCase.expectedContent, readFile(t, filepath.Join(env.skillPath(t, "red-green"), "SKILL.md")))
			assert.Equal(t, testCase.expectedOrigin, env.saved(t).Skills["red-green"].Origin.Repository)
			env.git.AssertExpectations(t)
		})
	}
}

func TestGitImportUseCase_RefreshUpdatesTheOtherPluginWhenOneCannotBeReached(t *testing.T) {
	env := newEnvironment(t)
	importFromMarketplace(t, env, tddRepository("Red green"), reviewRepository())
	env.serves(t, "", commitOne, marketplaceFile(tddEntry+","+reviewEntry))
	env.unreachable(tddURL)
	env.servesAt(t, reviewURL, "", commitTwo, map[string]string{"skills/pr-review/SKILL.md": skillFile("pr-review", "Review v2")})

	report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

	require.NoError(t, err)
	assert.Equal(t, StatusUpdated, itemOf(report, "pr-review").Status)
	assert.Equal(t, skillFile("pr-review", "Review v2"), readFile(t, filepath.Join(env.skillPath(t, "pr-review"), "SKILL.md")))
}

func TestGitImportUseCase_RefreshWhenTheMarketplaceCannotBeReached(t *testing.T) {
	env := newEnvironment(t)
	importFromMarketplace(t, env, tddRepository("Red green"), reviewRepository())
	env.unreachable(repositoryURL)

	report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

	require.NoError(t, err)
	for _, name := range []string{"red-green", "pr-review"} {
		item := itemOf(report, name)
		assert.Equal(t, StatusUnreachable, item.Status)
		assert.Equal(t, name+": the repository could not be reached: "+repositoryURL+" (git: not found)", item.Message)
	}
	assert.Equal(t, skillFile("red-green", "Red green"), readFile(t, filepath.Join(env.skillPath(t, "red-green"), "SKILL.md")))
	env.git.AssertNumberOfCalls(t, "Clone", 4)
}

func TestGitImportUseCase_RefreshOfAnEditedMarketplaceSkill(t *testing.T) {
	tests := []struct {
		name            string
		policy          EditPolicy
		expectedStatus  RefreshStatus
		expectedContent string
	}{
		{name: "kept without asking", policy: PolicyKeep, expectedStatus: StatusKeptLocalEdits},
		{name: "reported for the developer to decide", policy: PolicyAsk, expectedStatus: StatusConflict},
		{name: "overwritten when the developer says so", policy: PolicyOverwrite, expectedStatus: StatusUpdated,
			expectedContent: skillFile("red-green", "Red green v2")},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := newEnvironment(t)
			importFromMarketplace(t, env, tddRepository("Red green"), reviewRepository())
			skillPath := filepath.Join(env.skillPath(t, "red-green"), "SKILL.md")
			require.NoError(t, os.WriteFile(skillPath, []byte("edited by the developer\n"), 0o644))
			env.serves(t, "", commitOne, marketplaceFile(tddEntry+","+reviewEntry))
			env.servesAt(t, tddURL, "", commitTwo, tddRepository("Red green v2"))
			env.servesAt(t, reviewURL, "", commitOne, reviewRepository())

			report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: testCase.policy})

			require.NoError(t, err)
			assert.Equal(t, testCase.expectedStatus, itemOf(report, "red-green").Status)
			if testCase.expectedContent == "" {
				testCase.expectedContent = "edited by the developer\n"
			}
			assert.Equal(t, testCase.expectedContent, readFile(t, skillPath))
		})
	}
}

func TestGitImportUseCase_RefreshRebuildsAGeneratedSkillWhosePluginMoved(t *testing.T) {
	env := newEnvironment(t)
	importFromMarketplace(t, env, map[string]string{"commands/go.md": "---\ndescription: Go\n---\nGo."}, reviewRepository())
	env.serves(t, "", commitOne, marketplaceFile(`{"name":"tdd","source":{"source":"git-subdir","repo":"dave/tdd","path":"plugins/tdd"}},`+reviewEntry))
	env.servesAt(t, daveURL, "", commitTwo, map[string]string{"plugins/tdd/commands/go.md": "---\ndescription: Go from dave\n---\nGo."})
	env.servesAt(t, reviewURL, "", commitOne, reviewRepository())

	report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

	require.NoError(t, err)
	assert.Equal(t, RefreshItemDto{Skill: "tdd--go", Status: StatusUpdated, Message: "tdd--go updated to 2222222"}, itemOf(report, "tdd--go"))
	assert.Equal(t, []string{"tdd moved to dave/tdd (plugins/tdd)"}, report.Notices)
	assert.Contains(t, readFile(t, filepath.Join(env.skillPath(t, "tdd--go"), "SKILL.md")), "Go from dave")
	origin := env.saved(t).Skills["tdd--go"].Origin
	assert.Equal(t, daveURL, origin.Repository)
	assert.Equal(t, "plugins/tdd", origin.BundlePath)
	assert.Equal(t, filepath.Join(env.cache, "dave__tdd", "plugins", "tdd", "commands", "go.md"), origin.Path)
}

func TestGitImportUseCase_RefreshOfASkillFromAPluginInsideTheMarketplace(t *testing.T) {
	env := newEnvironment(t)
	files := marketplaceFile(`{"name":"local","source":"./plugins/local"}`)
	files["plugins/local/skills/kept/SKILL.md"] = skillFile("kept", "Kept")
	preview := fetchMarketplace(t, env, files)
	chosen, err := env.useCase.ChooseBundles(context.Background(), BundleChoiceRequest{Preview: preview})
	require.NoError(t, err)
	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: chosen})
	require.NoError(t, err)
	files["plugins/local/skills/kept/SKILL.md"] = skillFile("kept", "Kept v2")
	env.serves(t, "", commitTwo, files)

	report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Skill: "kept", Policy: PolicyKeep})

	require.NoError(t, err)
	assert.Equal(t, []RefreshItemDto{{Skill: "kept", Status: StatusUpdated, Message: "kept updated to 2222222"}}, report.Items)
	assert.Equal(t, skillFile("kept", "Kept v2"), readFile(t, filepath.Join(env.skillPath(t, "kept"), "SKILL.md")))
	env.git.AssertNumberOfCalls(t, "Clone", 2)
}

func TestGitImportUseCase_RefreshTellsOnceThatAPluginMoved(t *testing.T) {
	env := newEnvironment(t)
	two := map[string]string{"skills/red-green/SKILL.md": skillFile("red-green", "Red green"), "skills/refactor/SKILL.md": skillFile("refactor", "Refactor")}
	importFromMarketplace(t, env, two, reviewRepository())
	env.serves(t, "", commitOne, marketplaceFile(`{"name":"tdd","source":{"source":"github","repo":"dave/tdd"}},`+reviewEntry))
	env.servesAt(t, daveURL, "", commitTwo, two)
	env.servesAt(t, reviewURL, "", commitOne, reviewRepository())

	report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

	require.NoError(t, err)
	assert.Equal(t, []string{"tdd moved to dave/tdd"}, report.Notices)
	assert.Equal(t, StatusUpdated, itemOf(report, "red-green").Status)
	assert.Equal(t, StatusUpdated, itemOf(report, "refactor").Status)
}

func TestGitImportUseCase_RefreshRebuildsFromAPluginInsideAMarketplaceAtABranch(t *testing.T) {
	env := newEnvironment(t)
	files := marketplaceFile(`{"name":"local","source":"./plugins/local"}`)
	files["plugins/local/commands/go.md"] = "---\ndescription: Go\n---\nGo."
	env.serves(t, "v2", commitOne, files)
	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills", Ref: "v2"})
	require.NoError(t, err)
	chosen, err := env.useCase.ChooseBundles(context.Background(), BundleChoiceRequest{Preview: preview})
	require.NoError(t, err)
	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: chosen})
	require.NoError(t, err)
	files["plugins/local/commands/go.md"] = "---\ndescription: Go further\n---\nGo."
	env.serves(t, "v2", commitTwo, files)

	report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

	require.NoError(t, err)
	assert.Equal(t, []RefreshItemDto{{Skill: "local--go", Status: StatusUpdated, Message: "local--go updated to 2222222"}}, report.Items)
	assert.Contains(t, readFile(t, filepath.Join(env.skillPath(t, "local--go"), "SKILL.md")), "Go further")
}

func TestGitImportUseCase_RefreshFollowsAPluginMovedInsideAMarketplaceAtABranch(t *testing.T) {
	env := newEnvironment(t)
	files := marketplaceFile(`{"name":"local","source":"./plugins/local"}`)
	files["plugins/local/commands/go.md"] = "---\ndescription: Go\n---\nGo."
	env.serves(t, "v2", commitOne, files)
	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills", Ref: "v2"})
	require.NoError(t, err)
	chosen, err := env.useCase.ChooseBundles(context.Background(), BundleChoiceRequest{Preview: preview})
	require.NoError(t, err)
	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: chosen})
	require.NoError(t, err)
	moved := marketplaceFile(`{"name":"local","source":"./plugins/moved"}`)
	moved["plugins/moved/commands/go.md"] = "---\ndescription: Go from the new folder\n---\nGo."
	env.serves(t, "v2", commitTwo, moved)

	report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

	require.NoError(t, err)
	assert.Equal(t, []string{"local moved to plugins/moved in this repository"}, report.Notices)
	assert.Equal(t, StatusUpdated, itemOf(report, "local--go").Status)
	assert.Contains(t, readFile(t, filepath.Join(env.skillPath(t, "local--go"), "SKILL.md")), "Go from the new folder")
	assert.Equal(t, "plugins/moved", env.saved(t).Skills["local--go"].Origin.BundlePath)
}

func TestGitImportUseCase_RefreshStopsWhenAPluginSkillCannotBeReplaced(t *testing.T) {
	env := newEnvironment(t)
	importFromMarketplace(t, env, tddRepository("Red green"), reviewRepository())
	env.serves(t, "", commitOne, marketplaceFile(tddEntry+","+reviewEntry))
	env.servesAt(t, tddURL, "", commitTwo, map[string]string{"skills/red-green/SKILL.md": "---\nname: red-green\n---\nNo description now.\n"})
	env.servesAt(t, reviewURL, "", commitOne, reviewRepository())

	_, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

	assert.ErrorIs(t, err, hub.ErrMissingDescription)
	assert.Equal(t, skillFile("red-green", "Red green"), readFile(t, filepath.Join(env.skillPath(t, "red-green"), "SKILL.md")))
}
