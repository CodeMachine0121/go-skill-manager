package skill

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const skillDocument = "---\nname: clarify\ndescription: d\n---\n"

func TestFolderDomain_ReachedPaths(t *testing.T) {
	tests := []struct {
		name     string
		script   string
		file     string
		expected string
	}{
		{name: "Python climbs with parents[3] then joins a folder",
			file: "scripts/audit.py", script: "sys.path.insert(0, str(Path(__file__).resolve().parents[3] / \"scripts\"))\n",
			expected: "plugin/scripts"},
		{name: "Python climbs with .parent repeated",
			file: "scripts/audit.py", script: "ROOT = Path(__file__).parent.parent / 'lib' / 'x.py'\n",
			expected: "plugin/skills/clarify/lib/x.py"},
		{name: "shell climbs from its own folder",
			file: "scripts/run.sh", script: "\"$(dirname \"$0\")/../../shared/run.sh\"\n",
			expected: "plugin/skills/shared/run.sh"},
		{name: "JavaScript joins from __dirname",
			file: "scripts/index.js", script: "const lib = path.join(__dirname, '..', '..', 'lib')\n",
			expected: "plugin/skills/lib"},
		{name: "Python joins from nested dirname",
			file: "scripts/tool.py", script: "base = os.path.join(os.path.dirname(os.path.dirname(__file__)), \"..\", \"x\")\n",
			expected: "plugin/skills/x"},
		{name: "a path written as ../ from the script's folder",
			file: "scripts/run.sh", script: "source ../../common.sh\n",
			expected: "plugin/skills/common.sh"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			home := t.TempDir()
			skillFolder := filepath.Join(home, "plugin", "skills", "clarify")
			writeTree(t, skillFolder, map[string]string{"SKILL.md": skillDocument, testCase.file: testCase.script})

			reached, err := NewFolderDomain(skillFolder).ReachedPaths()

			require.NoError(t, err)
			assert.Contains(t, reached, filepath.Join(home, testCase.expected))
		})
	}
}

func TestFolderDomain_ReachedPaths_SkipsInstructionsAndBinaries(t *testing.T) {
	skillFolder := filepath.Join(t.TempDir(), "architecture")
	writeTree(t, skillFolder, map[string]string{
		"SKILL.md":         "See ../improve-codebase/references/deep-module.md\n",
		"references/x.md":  "Read ../improve-codebase/README.md\n",
		"scripts/blob.bin": "../escape\x00binary",
	})

	reached, err := NewFolderDomain(skillFolder).ReachedPaths()

	require.NoError(t, err)
	assert.Empty(t, reached)
}

func TestFolderDomain_MissingFiles(t *testing.T) {
	tests := []struct {
		name     string
		files    map[string]string
		expected []string
	}{
		{name: "a skill held alone climbing to a folder that is not there",
			files:    map[string]string{"scripts/audit.py": "Path(__file__).resolve().parents[3] / \"scripts\"\n"},
			expected: []string{"../../scripts"}},
		{name: "a script using only its own folder",
			files:    map[string]string{"scripts/run.sh": "cat ./data.json\n", "data.json": "{}"},
			expected: []string{}},
		{name: "a script climbing to a folder that is there",
			files:    map[string]string{"scripts/run.sh": "source ../../present.sh\n"},
			expected: []string{}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			library := filepath.Join(t.TempDir(), ".skills")
			skillFolder := filepath.Join(library, "contract")
			writeTree(t, skillFolder, testCase.files)
			writeTree(t, library, map[string]string{"present.sh": "echo"})

			missing, err := NewFolderDomain(skillFolder).MissingFiles()

			require.NoError(t, err)
			assert.Equal(t, testCase.expected, missing)
		})
	}
}

func TestPluginTreeDomain_MissingFiles(t *testing.T) {
	tests := []struct {
		name     string
		script   string
		kept     []string
		expected []string
	}{
		{name: "a shared file of the plugin is kept",
			script: "Path(__file__).resolve().parents[3] / \"scripts\" / \"jev_client.py\"\n", expected: []string{}},
		{name: "a file at the repository's top, outside the plugin, will not be found",
			script: "source ../../../../../scripts/helper.py\n", expected: []string{"scripts/helper.py"}},
		{name: "a file inside a skill that is not kept will not be found",
			script: "source ../../prd/template.md\n", expected: []string{"plugins/tdd/skills/prd/template.md"}},
		{name: "a file inside a skill that is kept is found",
			script: "source ../../prd/template.md\n", kept: []string{"skills/prd"}, expected: []string{}},
		{name: "a file that is nowhere will not be found",
			script: "source ../../../scripts/gone.py\n", expected: []string{"plugins/tdd/scripts/gone.py"}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			download := t.TempDir()
			plugin := filepath.Join(download, "plugins", "tdd")
			writeTree(t, download, map[string]string{"scripts/helper.py": "x"})
			writeTree(t, plugin, map[string]string{
				"scripts/jev_client.py":       "x",
				"skills/clarify/SKILL.md":     skillDocument,
				"skills/clarify/scripts/a.sh": testCase.script,
				"skills/prd/SKILL.md":         skillDocument,
				"skills/prd/template.md":      "x",
			})
			tree := NewPluginTreeDomain(plugin, []string{"skills/clarify", "skills/prd"})

			missing, err := tree.MissingFiles("skills/clarify", testCase.kept, download)

			require.NoError(t, err)
			assert.Equal(t, testCase.expected, missing)
		})
	}
}

func TestPluginTreeDomain_SharedFiles(t *testing.T) {
	newPlugin := func(t *testing.T, edit map[string]string) PluginTreeDomain {
		t.Helper()
		root := t.TempDir()
		writeTree(t, root, map[string]string{
			"scripts/jev_client.py":   "v1",
			"README.md":               "readme",
			"skills/clarify/SKILL.md": skillDocument,
			".git/HEAD":               "ref",
		})
		writeTree(t, root, edit)
		return NewPluginTreeDomain(root, []string{"skills/clarify"})
	}
	original := newPlugin(t, nil)
	originalHash, err := original.SharedContentHash()
	require.NoError(t, err)

	t.Run("editing a skill or version-control data leaves the shared files as they were", func(t *testing.T) {
		edited := newPlugin(t, map[string]string{"skills/clarify/SKILL.md": "changed", ".git/HEAD": "other"})
		hash, err := edited.SharedContentHash()
		require.NoError(t, err)
		assert.Equal(t, originalHash, hash)
	})
	t.Run("editing a shared file changes the shared files", func(t *testing.T) {
		edited := newPlugin(t, map[string]string{"scripts/jev_client.py": "v2"})
		hash, err := edited.SharedContentHash()
		require.NoError(t, err)
		assert.NotEqual(t, originalHash, hash)
	})
}

func TestPluginTreeDomain_SharedChangesFrom(t *testing.T) {
	plugin := func(t *testing.T, files map[string]string) string {
		t.Helper()
		root := t.TempDir()
		writeTree(t, root, map[string]string{"scripts/jev_client.py": "v1", "skills/clarify/SKILL.md": skillDocument})
		writeTree(t, root, files)
		return root
	}
	library := plugin(t, nil)
	recorded, err := NewPluginTreeDomain(library, []string{"skills/clarify"}).SharedContentHash()
	require.NoError(t, err)

	tests := []struct {
		name     string
		library  map[string]string
		upstream map[string]string
		// upstreamSkills are the upstream's skill folders kept apart from its shared files.
		upstreamSkills []string
		expected       SharedChangesVo
	}{
		{name: "nothing new upstream but a skill kept apart", upstream: map[string]string{"skills/prd/SKILL.md": skillDocument},
			upstreamSkills: []string{"skills/clarify", "skills/prd"}, expected: SharedChangesVo{UpToDate: true, Changed: []string{}}},
		{name: "a skill not kept apart is a shared file", upstream: map[string]string{"skills/prd/SKILL.md": skillDocument},
			expected: SharedChangesVo{Changed: []string{"skills/prd/SKILL.md"}}},
		{name: "upstream changed a shared file", upstream: map[string]string{"scripts/jev_client.py": "v2"},
			expected: SharedChangesVo{Changed: []string{"scripts/jev_client.py"}}},
		{name: "upstream added a shared file", upstream: map[string]string{"scripts/new.py": "x"},
			expected: SharedChangesVo{Changed: []string{"scripts/new.py"}}},
		{name: "the developer edited a shared file", library: map[string]string{"scripts/jev_client.py": "mine"}, upstream: map[string]string{"scripts/jev_client.py": "v2"},
			expected: SharedChangesVo{Edited: true, Changed: []string{"scripts/jev_client.py"}}},
		{name: "version control is no shared file", upstream: map[string]string{".git/HEAD": "ref: refs/heads/main"},
			expected: SharedChangesVo{UpToDate: true, Changed: []string{}}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			mine := plugin(t, testCase.library)
			upstreamSkills := testCase.upstreamSkills
			if upstreamSkills == nil {
				upstreamSkills = []string{"skills/clarify"}
			}

			changes, err := NewPluginTreeDomain(mine, []string{"skills/clarify"}).
				SharedChangesFrom(NewPluginTreeDomain(plugin(t, testCase.upstream), upstreamSkills), recorded)

			require.NoError(t, err)
			assert.Equal(t, testCase.expected, changes)
		})
	}
	t.Run("errors", func(t *testing.T) {
		unreadable := func(t *testing.T) string {
			t.Helper()
			root := plugin(t, nil)
			file := filepath.Join(root, "scripts/jev_client.py")
			require.NoError(t, os.Chmod(file, 0o000))
			t.Cleanup(func() { _ = os.Chmod(file, 0o644) })
			return root
		}
		tree := NewPluginTreeDomain(library, []string{"skills/clarify"})

		upstream := func(root string) PluginTreeDomain { return NewPluginTreeDomain(root, []string{"skills/clarify"}) }
		_, goneErr := tree.SharedChangesFrom(upstream(filepath.Join(t.TempDir(), "gone")), recorded)
		_, upstreamErr := tree.SharedChangesFrom(upstream(unreadable(t)), recorded)
		_, libraryErr := NewPluginTreeDomain(unreadable(t), []string{"skills/clarify"}).SharedChangesFrom(upstream(library), recorded)

		assert.Error(t, goneErr)
		assert.Error(t, upstreamErr)
		assert.Error(t, libraryErr)
	})
}

func TestFolderDomain_Matches(t *testing.T) {
	newFolder := func(t *testing.T, mode os.FileMode) FolderDomain {
		t.Helper()
		root := t.TempDir()
		writeTree(t, root, map[string]string{"SKILL.md": skillDocument, "run.sh": "echo"})
		require.NoError(t, os.Chmod(filepath.Join(root, "run.sh"), mode))
		return NewFolderDomain(root)
	}
	plain, runnable := newFolder(t, 0o644), newFolder(t, 0o755)
	plainHash, err := plain.ContentHash()
	require.NoError(t, err)
	runnableHash, err := runnable.ContentHash()
	require.NoError(t, err)

	assert.NotEqual(t, plainHash, runnableHash, "a file that may now be run is a change")
	matches, err := runnable.Matches(plainHash)
	require.NoError(t, err)
	assert.True(t, matches, "a hash written before modes were counted still matches")
	matches, err = runnable.Matches(runnableHash)
	require.NoError(t, err)
	assert.True(t, matches)
	matches, err = plain.Matches("sha256:other")
	require.NoError(t, err)
	assert.False(t, matches)

	name, _ := NewNameVo("renamed")
	asHash, err := runnable.ContentHashAs(name)
	require.NoError(t, err)
	matches, err = runnable.MatchesAs(name, asHash)
	require.NoError(t, err)
	assert.True(t, matches)
	matches, err = runnable.MatchesAs(name, runnableHash)
	require.NoError(t, err)
	assert.False(t, matches, "the folder as held under another name differs")
}

func TestFolderDomain_EnclosingBundle(t *testing.T) {
	cache := t.TempDir()
	version := filepath.Join(cache, "market", "tdd", "1.0.0")
	writeTree(t, version, map[string]string{
		".claude-plugin/plugin.json": `{"name":"tdd"}`,
		"skills/red-green/SKILL.md":  skillDocument,
	})
	loose := filepath.Join(t.TempDir(), "notes")
	writeTree(t, loose, map[string]string{"SKILL.md": skillDocument})

	bundle, found := NewFolderDomain(filepath.Join(version, "skills", "red-green")).EnclosingBundle()
	_, looseFound := NewFolderDomain(loose).EnclosingBundle()

	assert.True(t, found)
	assert.Equal(t, BundleVo{Root: version, Name: "tdd"}, bundle)
	assert.False(t, looseFound)
}

func TestSourceTreeDomain_SkillFolders(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"skills/a/SKILL.md": skillDocument, "skills/b/SKILL.md": skillDocument, "scripts/x.py": "x"})

	folders, err := NewSourceTreeDomain(root).SkillFolders()

	require.NoError(t, err)
	assert.Equal(t, []string{"skills/a", "skills/b"}, folders)
}

func TestPluginTreeDomain_MissingFiles_NamedFromTheSkillOutsideTheDownload(t *testing.T) {
	plugin := t.TempDir()
	writeTree(t, plugin, map[string]string{"skills/clarify/scripts/a.sh": "source ../../../../elsewhere.sh\n"})

	missing, err := NewPluginTreeDomain(plugin, []string{"skills/clarify"}).MissingFiles("skills/clarify", nil, "")

	require.NoError(t, err)
	assert.Equal(t, []string{"../../../elsewhere.sh"}, missing)
}

func TestFolderDomain_ReachedPaths_SkipsLargeFiles(t *testing.T) {
	folder := t.TempDir()
	large := make([]byte, largestScript+1)
	copy(large, "source ../../far.sh\n")
	for index := len("source ../../far.sh\n"); index < len(large); index++ {
		large[index] = 'x'
	}
	require.NoError(t, os.WriteFile(filepath.Join(folder, "big.sh"), large, 0o644))

	reached, err := NewFolderDomain(folder).ReachedPaths()

	require.NoError(t, err)
	assert.Empty(t, reached)
}

func TestPluginTree_ErrorsOnAMissingFolder(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone")
	absent := NewPluginTreeDomain(gone, nil)
	name, _ := NewNameVo("gone")

	_, matchesErr := NewFolderDomain(gone).Matches("x")
	_, matchesAsErr := NewFolderDomain(gone).MatchesAs(name, "x")
	_, reachedErr := NewFolderDomain(gone).ReachedPaths()
	_, missingErr := NewFolderDomain(gone).MissingFiles()
	_, sharedErr := absent.SharedContentHash()
	_, pluginMissingErr := absent.MissingFiles("skills/x", nil, "")
	_, foldersErr := NewSourceTreeDomain(gone).SkillFolders()

	for _, err := range []error{matchesErr, matchesAsErr, reachedErr, missingErr, sharedErr, pluginMissingErr, foldersErr} {
		assert.Error(t, err)
	}
}

func TestMissingFiles_IgnoresPathsInsideTheSkillAndVersionControl(t *testing.T) {
	plugin := t.TempDir()
	writeTree(t, plugin, map[string]string{
		"skills/clarify/scripts/a.py": "DATA = Path(__file__).parent / \"data.json\"\n",
		"skills/clarify/.git/hook.sh": "source ../../../../../outside.sh\n",
	})
	skillFolder := filepath.Join(plugin, "skills", "clarify")

	alone, aloneErr := NewFolderDomain(skillFolder).MissingFiles()
	grouped, groupedErr := NewPluginTreeDomain(plugin, []string{"skills/clarify"}).MissingFiles("skills/clarify", nil, plugin)

	require.NoError(t, aloneErr)
	require.NoError(t, groupedErr)
	assert.Empty(t, alone)
	assert.Empty(t, grouped)
}

func TestFolderDomain_ReachedPaths_UnreadableScript(t *testing.T) {
	folder := t.TempDir()
	writeTree(t, folder, map[string]string{"run.sh": "source ../x.sh\n"})
	require.NoError(t, os.Chmod(filepath.Join(folder, "run.sh"), 0o000))
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(folder, "run.sh"), 0o644) })

	_, err := NewFolderDomain(folder).ReachedPaths()

	assert.Error(t, err)
}

func TestSourceTreeDomain_PlaceOf(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"skills/a/SKILL.md": skillDocument, "skills/b/SKILL.md": skillDocument, "scripts/x.py": "x"})

	place, err := NewSourceTreeDomain(root).PlaceOf(filepath.Join(root, "skills", "b"))
	_, goneErr := NewSourceTreeDomain(filepath.Join(root, "gone")).PlaceOf(filepath.Join(root, "gone", "x"))

	require.NoError(t, err)
	assert.Equal(t, PluginPlaceVo{Place: "skills/b", SkillFolders: []string{"skills/a", "skills/b"}}, place)
	assert.Error(t, goneErr)
}
