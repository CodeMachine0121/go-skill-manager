package gitimport

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

// importTwoClone imports react-best-practices and web-design-guidelines from the collection's clone at commitOne,
// for Claude Code, and returns the plugin folder.
func importTwoClone(t *testing.T, env environment) string {
	t.Helper()
	env.servesClone(t, commitOne, collection())
	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})
	require.NoError(t, err)
	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: preview,
		Names: []string{"react-best-practices", "web-design-guidelines"}, Assistants: []provider.Assistant{provider.Claude}})
	require.NoError(t, err)
	folder := filepath.Join(env.library, "agent-skills")
	env.git.On("Head", mock.Anything, folder).Return(commitOne, nil).Maybe()
	return folder
}

// withAdded is the collection with two skills the repository added since.
func withAdded() map[string]string {
	files := collection()
	files["skills/brand-new/SKILL.md"] = skillFile("brand-new", "Brand new")
	files["skills/second-new/SKILL.md"] = skillFile("second-new", "Second new")
	return files
}

func TestGitImportUseCase_RefreshTakesInTheSkillsTheRepositoryAdded(t *testing.T) {
	env := newEnvironment(t)
	folder := importTwoClone(t, env)
	env.servesClone(t, commitTwo, withAdded())

	preview, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep, DryRun: true})

	require.NoError(t, err)
	assert.Equal(t, StatusAdded, itemOf(preview, "brand-new").Status)
	assert.Equal(t, "brand-new is new in agent-skills and would be added", itemOf(preview, "brand-new").Message)
	assert.NotContains(t, env.saved(t).Skills, "brand-new", "a preview changes nothing")
	assert.False(t, exists(filepath.Join(folder, "skills/brand-new")))
	env.git.AssertCalled(t, "Clone", mock.Anything, repositoryURL, "", mock.Anything, false)

	env.servesClone(t, commitTwo, withAdded())
	report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

	require.NoError(t, err)
	assert.Equal(t, StatusAdded, itemOf(report, "brand-new").Status)
	assert.Equal(t, "second-new is new in agent-skills and was added", itemOf(report, "second-new").Message)
	record := env.saved(t)
	for _, name := range []string{"brand-new", "second-new"} {
		assert.Equal(t, "agent-skills", record.Skills[name].Plugin)
		assert.Equal(t, commitTwo, record.Skills[name].Origin.Commit)
		assert.Equal(t, filepath.Join(folder, "skills", name), linkTargetOf(t, filepath.Join(env.home, ".claude/skills", name)),
			"a new skill goes to the assistants the plugin is given to")
	}
	assert.NotContains(t, record.Skills, "composition-patterns", "a skill the developer did not choose stays unchosen")
	assert.Equal(t, "ref: "+commitTwo, readFile(t, filepath.Join(folder, ".git/HEAD")), "the folder is the newer clone")
	assert.Equal(t, commitTwo, record.Plugins["agent-skills"].Commit)
	assert.Contains(t, record.Plugins["agent-skills"].Offered, "skills/brand-new")
	env.git.AssertCalled(t, "Clone", mock.Anything, repositoryURL, "", mock.Anything, true)
	assert.Empty(t, env.downloadsLeft(t))

	t.Run("a skill the developer removed later is not taken in again", func(t *testing.T) {
		_, err := env.hub.Remove(context.Background(), hub.RemovalRequest{Skill: "brand-new", Confirmed: true})
		require.NoError(t, err)
		env.git.On("Head", mock.Anything, folder).Return(commitTwo, nil)
		files := withAdded()
		files["README.md"] = "changed"
		env.servesClone(t, "3333333ccccccc", files)

		report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

		require.NoError(t, err)
		for _, item := range report.Items {
			assert.NotEqual(t, StatusAdded, item.Status, item.Skill)
		}
		assert.NotContains(t, env.saved(t).Skills, "brand-new")
	})
}

func TestGitImportUseCase_RefreshOfOneSkillTakesInNothingNew(t *testing.T) {
	env := newEnvironment(t)
	importTwoClone(t, env)
	files := withAdded()
	files["skills/react-best-practices/SKILL.md"] = skillFile("react-best-practices", "React v2")
	env.servesClone(t, commitTwo, files)

	report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Skill: "react-best-practices", Policy: PolicyKeep})

	require.NoError(t, err)
	assert.Equal(t, StatusUpdated, itemOf(report, "react-best-practices").Status)
	assert.NotContains(t, env.saved(t).Skills, "brand-new")
	assert.Equal(t, commitOne, env.saved(t).Skills["web-design-guidelines"].Origin.Commit, "a skill left out keeps its version")
}

func TestGitImportUseCase_RefreshKeepsEditsInsideTheNewerClone(t *testing.T) {
	env := newEnvironment(t)
	folder := importTwoClone(t, env)
	edited := filepath.Join(folder, "skills/web-design-guidelines/SKILL.md")
	require.NoError(t, os.WriteFile(edited, []byte("edited by the developer\n"), 0o644))
	files := collection()
	files["skills/react-best-practices/SKILL.md"] = skillFile("react-best-practices", "React v2")
	files["skills/web-design-guidelines/SKILL.md"] = skillFile("web-design-guidelines", "Web v2")
	env.servesClone(t, commitTwo, files)

	report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

	require.NoError(t, err)
	assert.Equal(t, StatusUpdated, itemOf(report, "react-best-practices").Status)
	assert.Equal(t, StatusKeptLocalEdits, itemOf(report, "web-design-guidelines").Status)
	assert.Equal(t, skillFile("react-best-practices", "React v2"), readFile(t, filepath.Join(folder, "skills/react-best-practices/SKILL.md")))
	assert.Equal(t, "edited by the developer\n", readFile(t, edited), "the edit stays, as a change to the newer clone")
	assert.Equal(t, "ref: "+commitTwo, readFile(t, filepath.Join(folder, ".git/HEAD")))
	assert.Equal(t, commitOne, env.saved(t).Skills["web-design-guidelines"].Origin.Commit)
}

func TestGitImportUseCase_RefreshLeavesAloneACloneWithCommitsOfTheDevelopers(t *testing.T) {
	for _, testCase := range []struct {
		name string
		head func(env environment, folder string)
	}{
		{name: "the clone is at another commit", head: func(env environment, folder string) {
			env.git.On("Head", mock.Anything, folder).Return("9999999fffffff", nil).Once()
		}},
		{name: "the clone cannot be read", head: func(env environment, folder string) {
			env.git.On("Head", mock.Anything, folder).Return("", ErrRepositoryUnreadable).Once()
		}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			env := newEnvironment(t)
			env.servesClone(t, commitOne, collection())
			preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})
			require.NoError(t, err)
			_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: preview, Names: []string{"react-best-practices"}})
			require.NoError(t, err)
			folder := filepath.Join(env.library, "agent-skills")
			testCase.head(env, folder)
			files := withAdded()
			files["skills/react-best-practices/SKILL.md"] = skillFile("react-best-practices", "React v2")
			env.servesClone(t, commitTwo, files)

			report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyOverwrite})

			require.NoError(t, err)
			require.Len(t, report.Items, 1)
			assert.Equal(t, RefreshItemDto{Skill: "react-best-practices", Status: StatusKeptLocalEdits,
				Message: "react-best-practices was not updated: agent-skills has commits of your own; update it with git"}, report.Items[0])
			assert.Equal(t, "ref: "+commitOne, readFile(t, filepath.Join(folder, ".git/HEAD")))
			assert.NotContains(t, env.saved(t).Skills, "brand-new")
		})
	}
}

func TestGitImportUseCase_RefreshTurnsAFolderAnEarlierVersionCopiedIntoAClone(t *testing.T) {
	env := newEnvironment(t)
	source := filepath.Join(env.home, "old-download")
	writeTree(t, source, collection())
	folder := filepath.Join(env.library, "agent-skills")
	pluginSource := "repository " + repositoryURL + "##"
	_, err := env.hub.Admit(context.Background(), hub.AdmitRequest{Skills: []hub.AdmissionVo{{
		Name: "react-best-practices", Source: filepath.Join(source, "skills/react-best-practices"), Placement: hub.PlacementCopy,
		Assistants: []provider.Assistant{provider.Claude},
		Origin:     hub.OriginVo{Type: hub.OriginRepository, Repository: repositoryURL, Subpath: "skills/react-best-practices", Commit: commitOne},
		Plugin: &hub.PluginPlacementVo{Folder: "agent-skills", Source: pluginSource, Root: source, Place: "skills/react-best-practices",
			SkillFolders: []string{"skills/react-best-practices", "skills/web-design-guidelines", "skills/composition-patterns",
				"skills/deploy-to-vercel", "skills/vercel-cli", "skills/unnamed-folder"}},
	}}})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(folder, "README.md"), []byte("my notes"), 0o644))
	files := collection()
	files["skills/brand-new/SKILL.md"] = skillFile("brand-new", "Brand new")
	env.servesClone(t, commitOne, files)

	report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

	require.NoError(t, err)
	assert.Equal(t, StatusUpToDate, itemOf(report, "react-best-practices").Status)
	shared := itemOf(report, "agent-skills")
	assert.Equal(t, StatusUpdated, shared.Status)
	assert.Equal(t, "agent-skills becomes a clone of its repository, with its history; your edits to its shared files are kept", shared.Message)
	assert.Equal(t, "ref: "+commitOne, readFile(t, filepath.Join(folder, ".git/HEAD")))
	assert.Equal(t, "my notes", readFile(t, filepath.Join(folder, "README.md")))
	assert.Equal(t, StatusAdded, itemOf(report, "brand-new").Status,
		"an earlier version did not record what the plugin offered, so every skill not in the library is new")
	assert.Equal(t, filepath.Join(folder, "skills/brand-new"), linkTargetOf(t, filepath.Join(env.home, ".claude/skills/brand-new")))
	assert.Equal(t, commitOne, env.saved(t).Plugins["agent-skills"].Commit)
}

func TestGitImportUseCase_RefreshSkipsANewSkillWhoseNameIsTaken(t *testing.T) {
	env := newEnvironment(t)
	importTwoClone(t, env)
	mine := filepath.Join(env.home, "mine")
	writeTree(t, mine, map[string]string{"SKILL.md": skillFile("brand-new", "Mine")})
	_, err := env.hub.Admit(context.Background(), hub.AdmitRequest{Skills: []hub.AdmissionVo{{Name: "brand-new", Source: mine,
		Placement: hub.PlacementLink, Origin: hub.OriginVo{Type: hub.OriginFolder, Path: mine}}}})
	require.NoError(t, err)
	env.servesClone(t, commitTwo, withAdded())

	report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

	require.NoError(t, err)
	assert.Equal(t, StatusSkipped, itemOf(report, "brand-new").Status)
	assert.Equal(t, StatusAdded, itemOf(report, "second-new").Status)
	assert.Equal(t, mine, env.saved(t).Skills["brand-new"].Target)
}

func TestGitImportUseCase_RefreshOfAWholeCloneSkill(t *testing.T) {
	env := newEnvironment(t)
	env.servesClone(t, commitOne, map[string]string{"SKILL.md": skillFile("solo", "Solo")})
	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})
	require.NoError(t, err)
	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: preview})
	require.NoError(t, err)
	solo := filepath.Join(env.library, "solo")
	require.Equal(t, "ref: "+commitOne, readFile(t, filepath.Join(solo, ".git/HEAD")), "a repository that is one skill is that skill's folder")

	env.git.On("Head", mock.Anything, solo).Return(commitOne, nil).Once()
	env.servesClone(t, commitTwo, map[string]string{"SKILL.md": skillFile("solo", "Solo v2")})
	report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

	require.NoError(t, err)
	assert.Equal(t, StatusUpdated, itemOf(report, "solo").Status)
	assert.Equal(t, "ref: "+commitTwo, readFile(t, filepath.Join(solo, ".git/HEAD")))
	assert.Equal(t, skillFile("solo", "Solo v2"), readFile(t, filepath.Join(solo, "SKILL.md")))

	t.Run("with commits of the developer's it is left alone", func(t *testing.T) {
		env.git.On("Head", mock.Anything, solo).Return("9999999fffffff", nil).Once()
		env.servesClone(t, "3333333ccccccc", map[string]string{"SKILL.md": skillFile("solo", "Solo v3")})

		report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

		require.NoError(t, err)
		assert.Equal(t, StatusKeptLocalEdits, itemOf(report, "solo").Status)
		assert.Equal(t, skillFile("solo", "Solo v2"), readFile(t, filepath.Join(solo, "SKILL.md")))
	})
}
