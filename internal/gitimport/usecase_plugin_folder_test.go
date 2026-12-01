package gitimport

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

const sddEntry = `{"name":"sdd-skills","source":{"source":"github","repo":"bob/tdd-plugin"}}`

// sddRepository is a plugin laid out as SDD-Skill: skills whose scripts climb to a shared helper.
func sddRepository(client string) map[string]string {
	return map[string]string{
		"scripts/jev_client.py":          client,
		"skills/clarify/SKILL.md":        skillFile("clarify", "Clarify"),
		"skills/clarify/scripts/size.py": "sys.path.insert(0, str(Path(__file__).resolve().parents[3] / \"scripts\"))\n",
		"skills/prd/SKILL.md":            skillFile("prd", "PRD"),
		"skills/contract/SKILL.md":       skillFile("contract", "Contract"),
	}
}

func importSdd(t *testing.T, env environment, names ...string) hub.ChangeReportDto {
	t.Helper()
	env.serves(t, "", commitOne, marketplaceFile(sddEntry))
	env.servesAt(t, tddURL, "", commitOne, sddRepository("client v1"))
	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})
	require.NoError(t, err)
	chosen, err := env.useCase.ChooseBundles(context.Background(), BundleChoiceRequest{Preview: preview})
	require.NoError(t, err)
	report, err := env.useCase.Import(context.Background(), ImportRequest{Preview: chosen, Names: names, Assistants: []provider.Assistant{provider.Claude}})
	require.NoError(t, err)
	return report
}

func TestGitImportUseCase_ImportKeepsMarketplacePluginSkillsInThePluginFolder(t *testing.T) {
	env := newEnvironment(t)

	report := importSdd(t, env, "clarify", "prd")

	folder := filepath.Join(env.library, "sdd-skills")
	assert.Equal(t, skillFile("clarify", "Clarify"), readFile(t, filepath.Join(folder, "skills/clarify/SKILL.md")))
	assert.Equal(t, skillFile("prd", "PRD"), readFile(t, filepath.Join(folder, "skills/prd/SKILL.md")))
	assert.Equal(t, "client v1", readFile(t, filepath.Join(folder, "scripts/jev_client.py")))
	assert.True(t, exists(filepath.Join(folder, "skills/contract")), "the plugin's clone is kept whole")
	assert.Equal(t, filepath.Join(folder, "skills/clarify"), linkTargetOf(t, filepath.Join(env.home, ".claude/skills/clarify")))
	assert.Empty(t, report.Notes, "clarify finds its shared helper")
	snapshot, err := env.hub.Snapshot(context.Background())
	require.NoError(t, err)
	assert.Len(t, snapshot.Skills, 2)
}

func TestGitImportUseCase_ImportUnderAnotherPluginFolderName(t *testing.T) {
	env := newEnvironment(t)
	env.serves(t, "", commitOne, collection())
	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})
	require.NoError(t, err)

	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: preview, Names: []string{"vercel-cli"}, PluginAs: "tools-bob"})

	require.NoError(t, err)
	assert.Equal(t, skillFile("vercel-cli", "CLI"), readFile(t, filepath.Join(env.library, "tools-bob", "skills/vercel-cli/SKILL.md")))
}

func TestGitImportUseCase_RefreshBringsSharedFilesUpToDate(t *testing.T) {
	newer := func(t *testing.T, env environment) {
		t.Helper()
		env.serves(t, "", commitTwo, marketplaceFile(sddEntry))
		env.servesAt(t, tddURL, "", commitTwo, sddRepository("client v2"))
	}
	shared := func(t *testing.T, report RefreshReportDto) RefreshItemDto {
		t.Helper()
		for _, item := range report.Items {
			if item.Shared {
				return item
			}
		}
		t.Fatalf("no shared files item in %v", report.Items)
		return RefreshItemDto{}
	}

	t.Run("the preview lists the shared file and changes nothing; the update brings it", func(t *testing.T) {
		env := newEnvironment(t)
		importSdd(t, env, "clarify")
		client := filepath.Join(env.library, "sdd-skills", "scripts/jev_client.py")
		newer(t, env)
		key := sourceKey(t, env, "sdd-skills")

		preview, err := env.useCase.PreviewUpdate(context.Background(), []string{key})
		require.NoError(t, err)
		item := shared(t, preview)
		assert.Equal(t, StatusUpdated, item.Status)
		assert.Equal(t, "sdd-skills", item.Skill)
		assert.Equal(t, []string{"scripts/jev_client.py"}, item.ChangedFiles)
		assert.Equal(t, "the shared files of sdd-skills would be updated: scripts/jev_client.py", item.Message)
		assert.Equal(t, "client v1", readFile(t, client))
		newer(t, env)
		check, err := env.useCase.CheckSource(context.Background(), key)
		require.NoError(t, err)
		assert.Equal(t, MarkUpdateAvailable, check.Mark)

		newer(t, env)
		report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})
		require.NoError(t, err)
		assert.Equal(t, "the shared files of sdd-skills were updated: scripts/jev_client.py", shared(t, report).Message)
		assert.Equal(t, "client v2", readFile(t, client))
	})
	t.Run("edited shared files are kept, asked about, or replaced on request", func(t *testing.T) {
		env := newEnvironment(t)
		importSdd(t, env, "clarify")
		client := filepath.Join(env.library, "sdd-skills", "scripts/jev_client.py")
		require.NoError(t, os.WriteFile(client, []byte("mine"), 0o644))

		newer(t, env)
		kept, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})
		require.NoError(t, err)
		assert.Equal(t, StatusKeptLocalEdits, shared(t, kept).Status)
		assert.Equal(t, "mine", readFile(t, client))

		newer(t, env)
		asked, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyAsk})
		require.NoError(t, err)
		assert.Equal(t, StatusConflict, shared(t, asked).Status)
		assert.Equal(t, sourceKey(t, env, "sdd-skills"), shared(t, asked).Source)
		assert.Equal(t, "mine", readFile(t, client))

		newer(t, env)
		replaced, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep, Overwrite: []string{"sdd-skills"}})
		require.NoError(t, err)
		assert.Equal(t, StatusUpdated, shared(t, replaced).Status)
		assert.Equal(t, "client v2", readFile(t, client))
	})
}

// heldAlone puts skill name into the library on its own, as skills were kept before plugin folders.
func heldAlone(t *testing.T, env environment, name string, origin hub.OriginVo) {
	t.Helper()
	source := filepath.Join(env.home, "old", name)
	writeTree(t, source, map[string]string{"SKILL.md": skillFile(name, "Old")})
	_, err := env.hub.Admit(context.Background(), hub.AdmitRequest{Skills: []hub.AdmissionVo{{
		Name: name, Source: source, Placement: hub.PlacementCopy, Origin: origin, Assistants: []provider.Assistant{provider.Claude},
	}}})
	require.NoError(t, err)
}

func TestGitImportUseCase_Regroup(t *testing.T) {
	fromCollection := hub.OriginVo{Type: hub.OriginRepository, Repository: repositoryURL, Subpath: "skills/react-best-practices"}

	t.Run("a skill held alone is moved into its plugin folder with the shared files, keeping edits", func(t *testing.T) {
		env := newEnvironment(t)
		heldAlone(t, env, "react-best-practices", fromCollection)
		require.NoError(t, os.WriteFile(filepath.Join(env.library, "react-best-practices", "SKILL.md"), []byte("mine"), 0o644))
		env.serves(t, "", commitOne, collection())
		env.serves(t, "", commitOne, collection())

		preview, err := env.useCase.Regroup(context.Background(), RegroupRequest{DryRun: true})
		require.NoError(t, err)
		assert.Equal(t, []string{"react-best-practices"}, preview.Moved)
		assert.True(t, exists(filepath.Join(env.library, "react-best-practices", "SKILL.md")), "a preview changes nothing")
		report, err := env.useCase.Regroup(context.Background(), RegroupRequest{})

		require.NoError(t, err)
		place := filepath.Join(env.library, "agent-skills", "skills/react-best-practices")
		assert.Equal(t, []string{"react-best-practices"}, report.Moved)
		assert.Equal(t, "mine", readFile(t, filepath.Join(place, "SKILL.md")))
		assert.Equal(t, "x", readFile(t, filepath.Join(env.library, "agent-skills", "README.md")))
		assert.Equal(t, place, linkTargetOf(t, filepath.Join(env.home, ".claude/skills/react-best-practices")))
	})
	t.Run("skills not from a plugin are left alone and nothing is moved", func(t *testing.T) {
		env := newEnvironment(t)
		heldAlone(t, env, "search", hub.OriginVo{Type: hub.OriginAssistant, Assistant: provider.Claude})

		report, err := env.useCase.Regroup(context.Background(), RegroupRequest{})

		require.NoError(t, err)
		assert.Empty(t, report.Moved)
		assert.Empty(t, report.Skipped)
		assert.True(t, exists(filepath.Join(env.library, "search", "SKILL.md")))
	})
	t.Run("a skill whose source cannot be reached stays; the others are moved", func(t *testing.T) {
		env := newEnvironment(t)
		heldAlone(t, env, "react-best-practices", fromCollection)
		heldAlone(t, env, "red-green", hub.OriginVo{Type: hub.OriginRepository, Repository: tddURL, Subpath: "skills/red-green"})
		env.serves(t, "", commitOne, collection())
		env.unreachable(tddURL)

		report, err := env.useCase.Regroup(context.Background(), RegroupRequest{})

		require.NoError(t, err)
		assert.Equal(t, []string{"react-best-practices"}, report.Moved)
		require.Len(t, report.Skipped, 1)
		assert.Equal(t, "red-green", report.Skipped[0].Subject)
		assert.Contains(t, report.Skipped[0].Reason, "could not be reached")
		assert.True(t, exists(filepath.Join(env.library, "red-green", "SKILL.md")))
	})
	t.Run("a skill whose plugin folder name is taken stays", func(t *testing.T) {
		env := newEnvironment(t)
		heldAlone(t, env, "agent-skills", hub.OriginVo{Type: hub.OriginAssistant, Assistant: provider.Claude})
		heldAlone(t, env, "react-best-practices", fromCollection)
		env.serves(t, "", commitOne, collection())

		report, err := env.useCase.Regroup(context.Background(), RegroupRequest{})

		require.NoError(t, err)
		require.Len(t, report.Skipped, 1)
		assert.Contains(t, report.Skipped[0].Reason, "folder name")
		assert.Empty(t, report.Moved)
	})
	t.Run("a single-skill repository has nothing to share", func(t *testing.T) {
		env := newEnvironment(t)
		heldAlone(t, env, "solo", hub.OriginVo{Type: hub.OriginRepository, Repository: repositoryURL})
		env.serves(t, "", commitOne, map[string]string{"SKILL.md": skillFile("solo", "Solo")})

		report, err := env.useCase.Regroup(context.Background(), RegroupRequest{})

		require.NoError(t, err)
		assert.Empty(t, report.Moved)
	})
	t.Run("skills taken in from an installed plugin", func(t *testing.T) {
		env := newEnvironment(t)
		installed := filepath.Join(env.home, ".claude/plugins/cache/market/tdd/1.0.0")
		writeTree(t, installed, map[string]string{".claude-plugin/plugin.json": `{"name":"tdd"}`,
			"skills/red-green/SKILL.md": skillFile("red-green", "Old"), "scripts/helper.sh": "echo"})
		heldAlone(t, env, "red-green", hub.OriginVo{Type: hub.OriginBundle, Assistant: provider.Claude, Path: filepath.Join(installed, "skills/red-green")})
		heldAlone(t, env, "gone", hub.OriginVo{Type: hub.OriginBundle, Assistant: provider.Claude, Path: filepath.Join(env.home, "uninstalled", "gone")})

		report, err := env.useCase.Regroup(context.Background(), RegroupRequest{})

		require.NoError(t, err)
		assert.Equal(t, []string{"red-green"}, report.Moved)
		assert.Equal(t, "echo", readFile(t, filepath.Join(env.library, "tdd", "scripts/helper.sh")))
		require.Len(t, report.Skipped, 1)
		assert.Contains(t, report.Skipped[0].Reason, "no longer installed")
	})
}

func TestGitImportUseCase_ImportFromAFolderOfARepository(t *testing.T) {
	env := newEnvironment(t)
	files := collection()
	files["skills/helpers/common.sh"] = "echo"
	env.serves(t, "main", commitOne, files)
	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "https://github.com/vercel-labs/agent-skills/tree/main/skills"})
	require.NoError(t, err)

	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: preview, Names: []string{"vercel-cli"}})

	require.NoError(t, err)
	folder := filepath.Join(env.library, "agent-skills")
	assert.True(t, exists(filepath.Join(folder, "skills/vercel-cli/SKILL.md")), "the folder is the repository's clone")
	assert.Equal(t, "echo", readFile(t, filepath.Join(folder, "skills/helpers/common.sh")))
	assert.Equal(t, "x", readFile(t, filepath.Join(folder, "README.md")))
	record := env.saved(t)
	assert.Equal(t, "skills", record.Skills["vercel-cli"].Origin.BundlePath)
	assert.Equal(t, "skills/vercel-cli", record.Skills["vercel-cli"].Place)
	assert.Equal(t, "skills", record.Plugins["agent-skills"].Root)

	t.Run("an update after the folder disappeared upstream keeps the shared files", func(t *testing.T) {
		env.serves(t, "main", commitTwo, map[string]string{"README.md": "x"})

		report, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

		require.NoError(t, err)
		require.Len(t, report.Items, 1)
		assert.Equal(t, StatusMissingUpstream, report.Items[0].Status)
		assert.Equal(t, "echo", readFile(t, filepath.Join(folder, "skills/helpers/common.sh")))
	})
}

func TestGitImportUseCase_ImportOfAPreviewWhoseFolderIsGone(t *testing.T) {
	env := newEnvironment(t)
	download := filepath.Join(env.home, "download")

	_, err := env.useCase.Import(context.Background(), ImportRequest{Preview: ImportPreviewDto{
		URL: repositoryURL, Root: filepath.Join(download, "gone"),
		Skills: []ImportableDto{{Name: "x", Path: filepath.Join(download, "gone", "x"), RelativePath: "gone/x"}},
	}})

	assert.Error(t, err)
}

func TestGitImportUseCase_RefreshOfSharedFilesThatCannotBeReadOrReplaced(t *testing.T) {
	t.Run("an unreadable shared file", func(t *testing.T) {
		env := newEnvironment(t)
		importSdd(t, env, "clarify")
		client := filepath.Join(env.library, "sdd-skills", "scripts/jev_client.py")
		require.NoError(t, os.Chmod(client, 0o000))
		t.Cleanup(func() { _ = os.Chmod(client, 0o644) })
		env.serves(t, "", commitTwo, marketplaceFile(sddEntry))
		env.servesAt(t, tddURL, "", commitTwo, sddRepository("client v2"))

		_, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

		assert.Error(t, err)
	})
	t.Run("a plugin folder that cannot be replaced", func(t *testing.T) {
		env := newEnvironment(t)
		importSdd(t, env, "clarify")
		require.NoError(t, os.Chmod(env.library, 0o555))
		t.Cleanup(func() { _ = os.Chmod(env.library, 0o755) })
		env.serves(t, "", commitTwo, marketplaceFile(sddEntry))
		env.servesAt(t, tddURL, "", commitTwo, sddRepository("client v2"))

		_, err := env.useCase.Refresh(context.Background(), RefreshRequest{Policy: PolicyKeep})

		assert.ErrorIs(t, err, hub.ErrChangeFailed)
		assert.Equal(t, "client v1", readFile(t, filepath.Join(env.library, "sdd-skills", "scripts/jev_client.py")))
	})
}

func TestGitImportUseCase_RegroupFailures(t *testing.T) {
	fromCollection := hub.OriginVo{Type: hub.OriginRepository, Repository: repositoryURL, Subpath: "skills/react-best-practices"}

	t.Run("a broken registry", func(t *testing.T) {
		env := newEnvironment(t)
		writeTree(t, filepath.Join(env.library, hub.MetadataDirectory), map[string]string{"registry.json": "{broken"})

		_, err := env.useCase.Regroup(context.Background(), RegroupRequest{})

		assert.Error(t, err)
	})
	t.Run("skills already in a plugin folder or made from slash commands are left alone", func(t *testing.T) {
		env := newEnvironment(t)
		importSdd(t, env, "clarify")
		writeTree(t, filepath.Join(env.home, "commands"), map[string]string{"go.md": "---\ndescription: Go\n---\nGo"})
		_, err := env.hub.Admit(context.Background(), hub.AdmitRequest{Skills: []hub.AdmissionVo{{
			Name: "tdd--go", Placement: hub.PlacementGenerate, Content: []byte(skillFile("tdd--go", "Go")),
			Origin: hub.OriginVo{Type: hub.OriginCommand, Repository: repositoryURL, Path: filepath.Join(env.home, "commands/go.md")},
		}}})
		require.NoError(t, err)

		report, err := env.useCase.Regroup(context.Background(), RegroupRequest{})

		require.NoError(t, err)
		assert.Empty(t, report.Moved)
	})
	t.Run("a plugin folder gone from the repository", func(t *testing.T) {
		env := newEnvironment(t)
		moved := fromCollection
		moved.BundlePath = "plugins/gone"
		heldAlone(t, env, "react-best-practices", moved)
		env.serves(t, "", commitOne, collection())

		report, err := env.useCase.Regroup(context.Background(), RegroupRequest{})

		require.NoError(t, err)
		require.Len(t, report.Skipped, 1)
		assert.True(t, exists(filepath.Join(env.library, "react-best-practices", "SKILL.md")))
	})
	t.Run("a move that fails is undone and reported", func(t *testing.T) {
		env := newEnvironment(t)
		heldAlone(t, env, "react-best-practices", fromCollection)
		env.serves(t, "", commitOne, collection())
		writeTree(t, filepath.Join(env.library, hub.MetadataDirectory, "downloads"), map[string]string{"keep": "x"})
		require.NoError(t, os.Chmod(env.library, 0o555))
		t.Cleanup(func() { _ = os.Chmod(env.library, 0o755) })

		_, err := env.useCase.Regroup(context.Background(), RegroupRequest{})

		assert.ErrorIs(t, err, hub.ErrChangeFailed)
		assert.True(t, exists(filepath.Join(env.library, "react-best-practices", "SKILL.md")))
	})
	t.Run("an installed plugin that cannot be read", func(t *testing.T) {
		env := newEnvironment(t)
		installed := filepath.Join(env.home, ".claude/plugins/cache/market/tdd/1.0.0")
		writeTree(t, installed, map[string]string{".claude-plugin/plugin.json": `{"name":"tdd"}`,
			"skills/red-green/SKILL.md": skillFile("red-green", "Old"), "locked/file": "x"})
		heldAlone(t, env, "red-green", hub.OriginVo{Type: hub.OriginBundle, Assistant: provider.Claude, Path: filepath.Join(installed, "skills/red-green")})
		locked := filepath.Join(installed, "locked")
		require.NoError(t, os.Chmod(locked, 0o000))
		t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

		report, err := env.useCase.Regroup(context.Background(), RegroupRequest{})

		require.NoError(t, err)
		require.Len(t, report.Skipped, 1)
		assert.Equal(t, "red-green", report.Skipped[0].Subject)
	})
}

func TestGitImportUseCase_ImportAPluginKeptInOneFolderOfItsRepository(t *testing.T) {
	env := newEnvironment(t)
	env.serves(t, "", commitOne, marketplaceFile(docsEntry))
	env.servesAt(t, docsURL, "", commitOne, map[string]string{
		"plugins/docs/skills/write/SKILL.md": skillFile("write", "Write"),
		"plugins/docs/templates/page.md":     "page",
		"README.md":                          "top of the repository",
	})
	preview, err := env.useCase.Fetch(context.Background(), FetchRequest{Reference: "vercel-labs/agent-skills"})
	require.NoError(t, err)
	chosen, err := env.useCase.ChooseBundles(context.Background(), BundleChoiceRequest{Preview: preview})
	require.NoError(t, err)

	_, err = env.useCase.Import(context.Background(), ImportRequest{Preview: chosen})

	require.NoError(t, err)
	folder := filepath.Join(env.library, "docs")
	assert.Equal(t, skillFile("write", "Write"), readFile(t, filepath.Join(folder, "plugins/docs/skills/write/SKILL.md")))
	assert.Equal(t, "page", readFile(t, filepath.Join(folder, "plugins/docs/templates/page.md")))
	assert.Equal(t, "top of the repository", readFile(t, filepath.Join(folder, "README.md")), "the folder is the plugin's whole clone")
	assert.Equal(t, "plugins/docs", env.saved(t).Plugins["docs"].Root)
}
