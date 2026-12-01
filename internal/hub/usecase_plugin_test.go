package hub

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

const sddSource = "marketplace sdd#main#sdd-skills"

func skillDocumentNamed(name string) string {
	return "---\nname: " + name + "\ndescription: " + name + " skill\n---\n"
}

// reloaded is the same home with a registry that now holds what the last change saved.
func (env environment) reloaded(t *testing.T) environment {
	t.Helper()
	registry := new(MockRegistryRepository)
	saved := new(RegistryRecord)
	registry.On("Load", mock.Anything).Return(*env.saved, nil)
	registry.On("Save", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		*saved = args.Get(1).(RegistryRecord)
	}).Return(nil).Maybe()
	*saved = *env.saved
	return environment{home: env.home, library: env.library, registry: registry, saved: saved, catalog: env.catalog,
		useCase: NewLibraryUseCase(registry, env.catalog, env.library)}
}

// sddPlugin writes a plugin with nine skills and a shared helper, as SDD-Skill lays it out.
func sddPlugin(t *testing.T, env environment) string {
	t.Helper()
	root := env.path("download", "sdd")
	files := map[string]string{"scripts/jev_client.py": "client v1", "README.md": "readme", ".git/HEAD": "ref"}
	for _, name := range []string{"clarify", "prd", "contract", "architecture", "implement", "commit", "improve", "ubiquitous", "visionize"} {
		files["skills/"+name+"/SKILL.md"] = skillDocumentNamed(name)
	}
	files["skills/clarify/scripts/size.py"] = "sys.path.insert(0, str(Path(__file__).resolve().parents[3] / \"scripts\"))\n"
	writeTree(t, root, files)
	return root
}

func sddFolders() []string {
	return []string{"skills/architecture", "skills/clarify", "skills/commit", "skills/contract", "skills/implement",
		"skills/improve", "skills/prd", "skills/ubiquitous", "skills/visionize"}
}

func sddAdmission(root, name string, assistants ...provider.Assistant) AdmissionVo {
	return AdmissionVo{
		Name: name, Source: filepath.Join(root, "skills", name), Placement: PlacementCopy, Assistants: assistants,
		Origin: OriginVo{Type: OriginRepository, Repository: "sdd", Subpath: "skills/" + name, Bundle: "sdd-skills"},
		Plugin: &PluginPlacementVo{Folder: "sdd-skills", Source: sddSource, Root: root, Place: "skills/" + name,
			SkillFolders: sddFolders(), DisplayRoot: root},
	}
}

func TestLibraryUseCase_AdmitKeepsPluginSkillsInTheirPluginFolder(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	root := sddPlugin(t, env)

	report, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{
		sddAdmission(root, "clarify", provider.Claude), sddAdmission(root, "prd", provider.Claude),
	}})

	require.NoError(t, err)
	folder := filepath.Join(env.library, "sdd-skills")
	assert.Equal(t, skillDocumentNamed("clarify"), readFile(t, filepath.Join(folder, "skills/clarify/SKILL.md")))
	assert.Equal(t, skillDocumentNamed("prd"), readFile(t, filepath.Join(folder, "skills/prd/SKILL.md")))
	assert.Equal(t, "client v1", readFile(t, filepath.Join(folder, "scripts/jev_client.py")))
	assert.Equal(t, "readme", readFile(t, filepath.Join(folder, "README.md")))
	for _, notChosen := range []string{"contract", "architecture", "implement", "commit", "improve", "ubiquitous", "visionize"} {
		assert.False(t, exists(filepath.Join(folder, "skills", notChosen)), notChosen)
	}
	assert.False(t, exists(filepath.Join(folder, ".git")))
	assert.False(t, exists(filepath.Join(env.library, "clarify")))
	assert.Equal(t, filepath.Join(folder, "skills/clarify"), linkTarget(t, env.path(".claude/skills/clarify")))
	assert.Empty(t, report.Notes, "the helper clarify reaches for is a shared file")
	assert.Equal(t, "sdd-skills", env.saved.Skills["clarify"].Plugin)
	assert.Equal(t, "skills/clarify", env.saved.Skills["clarify"].Place)
	assert.Equal(t, sddSource, env.saved.Plugins["sdd-skills"].Source)
	assert.NotEmpty(t, env.saved.Plugins["sdd-skills"].ContentHash)

	snapshot, err := env.reloaded(t).useCase.Snapshot(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []PluginFolderDto{{Name: "sdd-skills", Path: folder, Source: sddSource,
		ContentHash: env.saved.Plugins["sdd-skills"].ContentHash, Skills: []string{"clarify", "prd"}}}, snapshot.Plugins)
	assert.Equal(t, filepath.Join(folder, "skills/clarify"), snapshot.Skills[0].Path)
	assert.Equal(t, "sdd-skills", snapshot.Skills[0].Plugin)
}

func TestLibraryUseCase_AdmitJoinsThePluginFolderOfTheSameSource(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	root := sddPlugin(t, env)
	_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{sddAdmission(root, "clarify")}})
	require.NoError(t, err)
	shared := filepath.Join(env.library, "sdd-skills", "scripts/jev_client.py")
	require.NoError(t, os.WriteFile(shared, []byte("edited by the developer"), 0o644))
	env = env.reloaded(t)

	_, err = env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{sddAdmission(root, "contract")}})

	require.NoError(t, err)
	assert.Equal(t, skillDocumentNamed("contract"), readFile(t, filepath.Join(env.library, "sdd-skills", "skills/contract/SKILL.md")))
	assert.Equal(t, "edited by the developer", readFile(t, shared), "shared files are kept once")
	assert.Equal(t, "sdd-skills", env.saved.Skills["contract"].Plugin)
}

func TestLibraryUseCase_AdmitARenamedPluginSkillKeepsItsPlace(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	root := sddPlugin(t, env)
	admission := sddAdmission(root, "prd", provider.Claude)
	admission.As = "sdd-prd"

	_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{admission}})

	require.NoError(t, err)
	place := filepath.Join(env.library, "sdd-skills", "skills/prd")
	assert.Equal(t, place, linkTarget(t, env.path(".claude/skills/sdd-prd")))
	assert.Equal(t, "---\nname: sdd-prd\ndescription: prd skill\n---\n", readFile(t, filepath.Join(place, "SKILL.md")))
}

func TestLibraryUseCase_AdmitWithoutAPluginKeepsTheSkillAlone(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	source := env.path("download", "single")
	writeTree(t, source, map[string]string{"SKILL.md": completeSkill})
	alone := AdmissionVo{Name: "my-notes", Source: source, Placement: PlacementCopy, Origin: OriginVo{Type: OriginRepository},
		Plugin: &PluginPlacementVo{Folder: "single", Source: "repository single", Root: source, Place: "."}}

	_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{alone}})

	require.NoError(t, err)
	assert.Equal(t, completeSkill, readFile(t, filepath.Join(env.library, "my-notes", "SKILL.md")))
	assert.Empty(t, env.saved.Skills["my-notes"].Plugin)
	assert.Empty(t, env.saved.Plugins)
}

func TestLibraryUseCase_AdmitRefusesAPluginFolderThatIsTaken(t *testing.T) {
	tests := []struct {
		name   string
		record RegistryRecord
		source string
		taken  bool
	}{
		{name: "another source's plugin folder", source: "repository bob/tools", taken: true,
			record: RegistryRecord{Plugins: map[string]PluginRecord{"tools": {Source: "repository alice/tools"}},
				Skills: map[string]SkillRecord{"hammer": {Kind: "owned", Plugin: "tools", Place: "skills/hammer"}}}},
		{name: "a skill held alone", source: "repository alice/tools", taken: true,
			record: RegistryRecord{Skills: map[string]SkillRecord{"tools": {Kind: "owned"}}}},
		{name: "the same source's plugin folder", source: "repository alice/tools", taken: false,
			record: RegistryRecord{Plugins: map[string]PluginRecord{"tools": {Source: "repository alice/tools"}},
				Skills: map[string]SkillRecord{"hammer": {Kind: "owned", Plugin: "tools", Place: "skills/hammer"}}}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := newEnvironment(t, testCase.record)
			root := env.path("download", "tools")
			writeTree(t, root, map[string]string{"skills/saw/SKILL.md": skillDocumentNamed("saw"), "lib/x": "x"})
			writeTree(t, filepath.Join(env.library, "tools"), map[string]string{"skills/hammer/SKILL.md": skillDocumentNamed("hammer")})

			_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{{
				Name: "saw", Source: filepath.Join(root, "skills/saw"), Placement: PlacementCopy, Origin: OriginVo{Type: OriginRepository},
				Plugin: &PluginPlacementVo{Folder: "tools", Source: testCase.source, Root: root, Place: "skills/saw", SkillFolders: []string{"skills/saw"}},
			}}})

			if testCase.taken {
				assert.ErrorIs(t, err, ErrPluginFolderTaken)
				assert.False(t, exists(filepath.Join(env.library, "tools", "skills/saw")))
				return
			}
			require.NoError(t, err)
			assert.True(t, exists(filepath.Join(env.library, "tools", "skills/saw/SKILL.md")))
		})
	}
}

func TestLibraryUseCase_AdmitRefusesAPluginFolderOutsideTheLibrary(t *testing.T) {
	tests := []struct {
		name   string
		folder string
		place  string
	}{
		{name: "a folder that climbs out of the library", folder: "../.config", place: "skills/saw"},
		{name: "a folder that is a path", folder: "tools/../../outside", place: "skills/saw"},
		{name: "a hidden folder", folder: ".skillmgr", place: "skills/saw"},
		{name: "a place that climbs out of the folder", folder: "tools", place: "../../outside/saw"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := newEnvironment(t, RegistryRecord{})
			root := env.path("download", "tools")
			writeTree(t, root, map[string]string{"skills/saw/SKILL.md": skillDocumentNamed("saw"), "lib/x": "x"})

			_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{{
				Name: "saw", Source: filepath.Join(root, "skills/saw"), Placement: PlacementCopy, Origin: OriginVo{Type: OriginRepository},
				Plugin: &PluginPlacementVo{Folder: testCase.folder, Source: "repository evil/tools", Root: root, Place: testCase.place,
					SkillFolders: []string{"skills/saw"}},
			}}})

			assert.ErrorIs(t, err, ErrInvalidPluginFolder)
			assert.False(t, exists(env.path(".config")))
			assert.False(t, exists(env.path("outside")))
			entries, _ := os.ReadDir(env.library)
			for _, entry := range entries {
				assert.Equal(t, MetadataDirectory, entry.Name(), "nothing but skillmgr's own folder is in the library")
			}
		})
	}
}

func TestLibraryUseCase_AdmitRefusesASkillNamedLikeAPluginFolder(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{Plugins: map[string]PluginRecord{"tools": {Source: "repository alice/tools"}}})
	source := env.path("download", "tools-skill")
	writeTree(t, source, map[string]string{"SKILL.md": skillDocumentNamed("tools")})

	_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{{
		Name: "tools", Source: source, Placement: PlacementCopy, Origin: OriginVo{Type: OriginRepository},
	}}})

	assert.ErrorIs(t, err, ErrSkillExists)
}

func TestLibraryUseCase_AdmitReportsFilesAScriptWillNotFind(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	download := env.path("download", "market")
	root := filepath.Join(download, "plugins", "tdd")
	writeTree(t, download, map[string]string{"scripts/helper.py": "x"})
	writeTree(t, root, map[string]string{
		"skills/red-green/SKILL.md":     skillDocumentNamed("red-green"),
		"skills/red-green/scripts/a.sh": "source ../../../../../scripts/helper.py\n",
	})

	report, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{{
		Name: "red-green", Source: filepath.Join(root, "skills/red-green"), Placement: PlacementCopy, Origin: OriginVo{Type: OriginRepository},
		Plugin: &PluginPlacementVo{Folder: "tdd", Source: "marketplace m##tdd", Root: root, Place: "skills/red-green",
			SkillFolders: []string{"skills/red-green"}, DisplayRoot: download},
	}}, DryRun: true})

	require.NoError(t, err)
	assert.Equal(t, []string{"red-green will not find scripts/helper.py"}, report.Notes)
	assert.Contains(t, report.Changes, "copy the shared files of tdd into "+filepath.Join(env.library, "tdd"))
}

func TestLibraryUseCase_RemovePluginSkills(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	root := sddPlugin(t, env)
	_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{
		sddAdmission(root, "clarify", provider.Claude), sddAdmission(root, "prd", provider.Claude),
	}})
	require.NoError(t, err)
	folder := filepath.Join(env.library, "sdd-skills")

	env = env.reloaded(t)
	_, err = env.useCase.Remove(context.Background(), RemovalRequest{Skill: "clarify", Confirmed: true})
	require.NoError(t, err)
	assert.False(t, exists(filepath.Join(folder, "skills/clarify")))
	assert.False(t, exists(env.path(".claude/skills/clarify")))
	assert.True(t, exists(filepath.Join(folder, "skills/prd/SKILL.md")))
	assert.True(t, exists(filepath.Join(folder, "scripts/jev_client.py")))
	assert.Contains(t, env.saved.Plugins, "sdd-skills")

	env = env.reloaded(t)
	_, err = env.useCase.Remove(context.Background(), RemovalRequest{Skill: "prd", Confirmed: true})
	require.NoError(t, err)
	assert.False(t, exists(folder))
	assert.Empty(t, env.saved.Plugins)
	snapshot, err := env.reloaded(t).useCase.Snapshot(context.Background())
	require.NoError(t, err)
	assert.Empty(t, snapshot.Plugins)
}

func TestLibraryUseCase_TheLastSkillLeavingDoesNotLeaveItsPluginFolderBehind(t *testing.T) {
	tests := []struct {
		name  string
		leave func(t *testing.T, env environment, folder string)
	}{
		{name: "removing a skill whose folder is already gone", leave: func(t *testing.T, env environment, folder string) {
			require.NoError(t, os.RemoveAll(filepath.Join(folder, "skills/clarify")))
			_, err := env.useCase.Remove(context.Background(), RemovalRequest{Skill: "clarify", Confirmed: true})
			require.NoError(t, err)
		}},
		{name: "sync forgetting a skill whose folder is gone", leave: func(t *testing.T, env environment, folder string) {
			require.NoError(t, os.RemoveAll(filepath.Join(folder, "skills/clarify")))
			_, err := env.useCase.Repair(context.Background(), RepairRequest{})
			require.NoError(t, err)
		}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := newEnvironment(t, RegistryRecord{})
			root := sddPlugin(t, env)
			_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{sddAdmission(root, "clarify")}})
			require.NoError(t, err)
			folder := filepath.Join(env.library, "sdd-skills")
			require.True(t, exists(filepath.Join(folder, "scripts/jev_client.py")))

			testCase.leave(t, env.reloaded(t), folder)

			assert.False(t, exists(folder), "the plugin folder and its shared files go with its last skill")
		})
	}
}

// sddClone writes a clone of the SDD repository: the plugin at pluginRoot inside it, its history folder, and the
// given files on top.
func sddClone(t *testing.T, env environment, name, pluginRoot, version string, files map[string]string) string {
	t.Helper()
	root := env.path("download", name)
	plugin := filepath.Join(root, filepath.FromSlash(pluginRoot))
	base := map[string]string{"scripts/jev_client.py": "client " + version}
	for _, skill := range []string{"clarify", "prd", "contract"} {
		base["skills/"+skill+"/SKILL.md"] = skillDocumentNamed(skill) + version + "\n"
	}
	writeTree(t, plugin, base)
	writeTree(t, root, map[string]string{".git/HEAD": "ref: " + version, ".git/config": "[remote \"origin\"]"})
	writeTree(t, root, files)
	return root
}

// cloneAdmission takes skill name in from the SDD clone at root, at commit, with the plugin at pluginRoot in it.
func cloneAdmission(root, pluginRoot, commit, name string, assistants ...provider.Assistant) AdmissionVo {
	place := path.Join(pluginRoot, "skills", name)
	offered := []string{}
	for _, skill := range []string{"clarify", "prd", "contract"} {
		offered = append(offered, path.Join(pluginRoot, "skills", skill))
	}
	return AdmissionVo{
		Name: name, Source: filepath.Join(root, filepath.FromSlash(place)), Placement: PlacementCopy, Assistants: assistants,
		Origin: OriginVo{Type: OriginRepository, Repository: "sdd", Subpath: place, Commit: commit, BundlePath: pluginRoot},
		Plugin: &PluginPlacementVo{Folder: "sdd-skills", Source: sddSource, Root: root, Place: place, DisplayRoot: root,
			Clone: true, Commit: commit, PluginRoot: pluginRoot, Offered: offered},
	}
}

func TestLibraryUseCase_AdmitKeepsAPluginsCloneWhole(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	root := sddClone(t, env, "sdd-c1", "", "c1", nil)
	folder := filepath.Join(env.library, "sdd-skills")

	_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{
		cloneAdmission(root, "", "c1", "clarify", provider.Claude), cloneAdmission(root, "", "c1", "prd", provider.Claude),
	}})

	require.NoError(t, err)
	assert.Equal(t, "ref: c1", readFile(t, filepath.Join(folder, ".git/HEAD")), "the clone keeps its history")
	assert.True(t, exists(filepath.Join(folder, "skills/contract/SKILL.md")), "a skill not chosen stays in the clone")
	assert.Equal(t, filepath.Join(folder, "skills/clarify"), linkTarget(t, env.path(".claude/skills/clarify")))
	assert.Equal(t, PluginRecord{Source: sddSource, Commit: "c1", Offered: []string{"skills/clarify", "skills/prd", "skills/contract"},
		ContentHash: env.saved.Plugins["sdd-skills"].ContentHash}, env.saved.Plugins["sdd-skills"])
	assert.Equal(t, "skills/prd", env.saved.Skills["prd"].Place)

	env = env.reloaded(t)
	_, err = env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{cloneAdmission(root, "", "c1", "contract")}})

	require.NoError(t, err, "a skill the clone already holds is taken in where it is")
	assert.Equal(t, "sdd-skills", env.saved.Skills["contract"].Plugin)
	assert.NotEmpty(t, env.saved.Skills["contract"].Origin.ContentHash)
}

func TestLibraryUseCase_AdmitFromACloneIntoAFolderAnEarlierVersionCopied(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{sddAdmission(sddPlugin(t, env), "clarify")}})
	require.NoError(t, err)
	root := sddClone(t, env.reloaded(t), "nested", "plugins/sdd", "c2", nil)
	env = env.reloaded(t)

	_, err = env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{cloneAdmission(root, "plugins/sdd", "c2", "prd")}})

	require.NoError(t, err)
	folder := filepath.Join(env.library, "sdd-skills")
	assert.Equal(t, skillDocumentNamed("prd")+"c2\n", readFile(t, filepath.Join(folder, "skills/prd/SKILL.md")),
		"the folder holds the plugin itself, so the skill goes where the plugin has it")
	assert.Equal(t, "skills/prd", env.saved.Skills["prd"].Place)
	assert.False(t, exists(filepath.Join(folder, ".git")))
}

func TestLibraryUseCase_AdmitASkillThatIsAWholeClone(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	root := env.path("download", "solo")
	writeTree(t, root, map[string]string{"SKILL.md": skillDocumentNamed("solo"), ".git/HEAD": "ref: c1"})

	_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{{
		Name: "solo", Source: root, Placement: PlacementCopy, Origin: OriginVo{Type: OriginRepository, Repository: "solo", Commit: "c1"},
		Plugin: &PluginPlacementVo{Folder: "solo", Source: "solo", Root: root, Place: ".", Clone: true, Commit: "c1"},
	}}})

	require.NoError(t, err)
	assert.Equal(t, "ref: c1", readFile(t, filepath.Join(env.library, "solo/.git/HEAD")))
	assert.Empty(t, env.saved.Plugins)
}

func TestLibraryUseCase_ReplacePluginFolder(t *testing.T) {
	// newCloned keeps clarify (given to Claude Code and Codex) and prd (edited by the developer) from the clone at c1.
	newCloned := func(t *testing.T) (environment, string) {
		t.Helper()
		env := newEnvironment(t, RegistryRecord{})
		root := sddClone(t, env, "sdd-c1", "", "c1", nil)
		_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{
			cloneAdmission(root, "", "c1", "clarify", provider.Claude, provider.Codex), cloneAdmission(root, "", "c1", "prd", provider.Claude),
		}})
		require.NoError(t, err)
		folder := filepath.Join(env.library, "sdd-skills")
		require.NoError(t, os.WriteFile(filepath.Join(folder, "skills/prd/SKILL.md"), []byte(skillDocumentNamed("prd")+"mine\n"), 0o644))
		return env.reloaded(t), folder
	}
	taking := func(upstream string, added ...PluginFolderSkillVo) PluginFolderReplacementRequest {
		return PluginFolderReplacementRequest{Folder: "sdd-skills", Clone: upstream, Commit: "c2",
			Offered: []string{"skills/clarify", "skills/prd", "skills/contract", "skills/visionize"},
			Skills: []PluginFolderSkillVo{
				{Name: "clarify", Place: "skills/clarify", Origin: OriginVo{Type: OriginRepository, Repository: "sdd", Subpath: "skills/clarify", Commit: "c2"}},
				{Name: "prd", Place: "skills/prd", Keep: true},
			},
			New: added}
	}
	visionize := PluginFolderSkillVo{Name: "visionize", Place: "skills/visionize",
		Origin: OriginVo{Type: OriginRepository, Repository: "sdd", Subpath: "skills/visionize", Commit: "c2"}}

	t.Run("puts the newer clone in place and keeps what the library keeps", func(t *testing.T) {
		env, folder := newCloned(t)
		upstream := sddClone(t, env, "sdd-c2", "", "c2", map[string]string{"scripts/new.py": "new"})
		before := env.saved.Plugins["sdd-skills"].ContentHash

		preview, err := env.useCase.ReplacePluginFolder(context.Background(), PluginFolderReplacementRequest{
			Folder: "sdd-skills", Clone: upstream, Commit: "c2", Skills: taking(upstream).Skills, DryRun: true})
		require.NoError(t, err)
		assert.Contains(t, preview.Changes, "put a newer clone of sdd-skills in "+folder)
		assert.Equal(t, "client c1", readFile(t, filepath.Join(folder, "scripts/jev_client.py")), "a preview changes nothing")

		_, err = env.useCase.ReplacePluginFolder(context.Background(), taking(upstream))

		require.NoError(t, err)
		assert.Equal(t, "ref: c2", readFile(t, filepath.Join(folder, ".git/HEAD")))
		assert.Equal(t, "client c2", readFile(t, filepath.Join(folder, "scripts/jev_client.py")))
		assert.Equal(t, "new", readFile(t, filepath.Join(folder, "scripts/new.py")))
		assert.Equal(t, skillDocumentNamed("clarify")+"c2\n", readFile(t, filepath.Join(folder, "skills/clarify/SKILL.md")))
		assert.Equal(t, skillDocumentNamed("prd")+"mine\n", readFile(t, filepath.Join(folder, "skills/prd/SKILL.md")), "the developer's version stays")
		assert.Equal(t, filepath.Join(folder, "skills/clarify"), linkTarget(t, env.path(".claude/skills/clarify")))
		record := env.saved.Plugins["sdd-skills"]
		assert.Equal(t, "c2", record.Commit)
		assert.Equal(t, []string{"skills/clarify", "skills/prd", "skills/contract", "skills/visionize"}, record.Offered)
		assert.NotEqual(t, before, record.ContentHash)
		assert.Equal(t, "c2", env.saved.Skills["clarify"].Origin.Commit)
		assert.Equal(t, "c1", env.saved.Skills["prd"].Origin.Commit)
		assert.False(t, exists(filepath.Join(env.library, MetadataDirectory, "staging", "sdd-skills")))
		entries, _ := os.ReadDir(filepath.Join(env.library, MetadataDirectory, "trash"))
		assert.Empty(t, entries, "the old folder goes once the change is done")
	})
	t.Run("takes in the skills the plugin added and gives them where the plugin is", func(t *testing.T) {
		env, folder := newCloned(t)
		upstream := sddClone(t, env, "sdd-c2", "", "c2", map[string]string{"skills/visionize/SKILL.md": "---\ndescription: Visualize\n---\n"})

		report, err := env.useCase.ReplacePluginFolder(context.Background(), taking(upstream, visionize))

		require.NoError(t, err)
		assert.Equal(t, "sdd-skills", env.saved.Skills["visionize"].Plugin)
		assert.Equal(t, "c2", env.saved.Skills["visionize"].Origin.Commit)
		assert.NotEmpty(t, env.saved.Skills["visionize"].Origin.ContentHash)
		assert.Equal(t, filepath.Join(folder, "skills/visionize"), linkTarget(t, env.path(".claude/skills/visionize")))
		assert.Equal(t, filepath.Join(folder, "skills/visionize"), linkTarget(t, env.path(".agents/skills/visionize")))
		assert.Contains(t, readFile(t, filepath.Join(folder, "skills/visionize/SKILL.md")), "name: visionize")
		assert.Contains(t, report.Notes, "took in visionize, new in sdd-skills")
	})
	t.Run("a new skill the library cannot take in is skipped", func(t *testing.T) {
		env, _ := newCloned(t)
		upstream := sddClone(t, env, "sdd-c2", "", "c2", map[string]string{"skills/visionize/SKILL.md": "---\nname: visionize\n---\n"})
		taken := visionize
		taken.Name = "clarify"

		report, err := env.useCase.ReplacePluginFolder(context.Background(), taking(upstream, taken, visionize))

		require.NoError(t, err)
		require.Len(t, report.Skipped, 2)
		assert.Equal(t, "clarify", report.Skipped[0].Subject)
		assert.ErrorContains(t, errors.New(report.Skipped[1].Reason), ErrMissingDescription.Error())
		assert.NotContains(t, env.saved.Skills, "visionize")
	})
	t.Run("keeps the shared files the developer edited", func(t *testing.T) {
		env, folder := newCloned(t)
		require.NoError(t, os.WriteFile(filepath.Join(folder, "scripts/jev_client.py"), []byte("edited"), 0o644))
		upstream := sddClone(t, env, "sdd-c2", "", "c2", map[string]string{"scripts/new.py": "new"})
		before := env.saved.Plugins["sdd-skills"].ContentHash
		request := taking(upstream)
		request.KeepShared = true

		_, err := env.useCase.ReplacePluginFolder(context.Background(), request)

		require.NoError(t, err)
		assert.Equal(t, "edited", readFile(t, filepath.Join(folder, "scripts/jev_client.py")))
		assert.Equal(t, "new", readFile(t, filepath.Join(folder, "scripts/new.py")))
		assert.Equal(t, "ref: c2", readFile(t, filepath.Join(folder, ".git/HEAD")))
		assert.Equal(t, before, env.saved.Plugins["sdd-skills"].ContentHash)
	})
	t.Run("a folder an earlier version copied becomes a clone, and connections follow the skills", func(t *testing.T) {
		env := newEnvironment(t, RegistryRecord{})
		_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{sddAdmission(sddPlugin(t, env), "clarify", provider.Claude)}})
		require.NoError(t, err)
		folder := filepath.Join(env.library, "sdd-skills")
		require.NoError(t, os.WriteFile(filepath.Join(folder, "scripts/jev_client.py"), []byte("edited"), 0o644))
		upstream := sddClone(t, env, "nested", "plugins/sdd", "c2", nil)
		env = env.reloaded(t)

		_, err = env.useCase.ReplacePluginFolder(context.Background(), PluginFolderReplacementRequest{
			Folder: "sdd-skills", Clone: upstream, PluginRoot: "plugins/sdd", Commit: "c2", KeepShared: true,
			Skills: []PluginFolderSkillVo{{Name: "clarify", Place: "plugins/sdd/skills/clarify", Keep: true}}})

		require.NoError(t, err)
		moved := filepath.Join(folder, "plugins/sdd/skills/clarify")
		assert.Equal(t, moved, linkTarget(t, env.path(".claude/skills/clarify")))
		assert.Equal(t, skillDocumentNamed("clarify"), readFile(t, filepath.Join(moved, "SKILL.md")))
		assert.Equal(t, "edited", readFile(t, filepath.Join(folder, "plugins/sdd/scripts/jev_client.py")))
		assert.Equal(t, "ref: c2", readFile(t, filepath.Join(folder, ".git/HEAD")))
		assert.Equal(t, "plugins/sdd/skills/clarify", env.saved.Skills["clarify"].Place)
		assert.Equal(t, "plugins/sdd", env.saved.Plugins["sdd-skills"].Root)
	})
	t.Run("a skill left out keeps its own version where it is", func(t *testing.T) {
		env, folder := newCloned(t)
		upstream := sddClone(t, env, "sdd-c2", "", "c2", nil)

		_, err := env.useCase.ReplacePluginFolder(context.Background(), PluginFolderReplacementRequest{Folder: "sdd-skills", Clone: upstream, Commit: "c2"})

		require.NoError(t, err)
		assert.Equal(t, skillDocumentNamed("clarify")+"c1\n", readFile(t, filepath.Join(folder, "skills/clarify/SKILL.md")))
		assert.Equal(t, skillDocumentNamed("prd")+"mine\n", readFile(t, filepath.Join(folder, "skills/prd/SKILL.md")))
	})
	t.Run("refuses", func(t *testing.T) {
		env, _ := newCloned(t)
		upstream := sddClone(t, env, "sdd-c2", "", "c2", nil)

		_, unknownErr := env.useCase.ReplacePluginFolder(context.Background(), PluginFolderReplacementRequest{Folder: "nothing"})
		_, outsideErr := env.useCase.ReplacePluginFolder(context.Background(), PluginFolderReplacementRequest{Folder: "sdd-skills", Clone: upstream,
			Skills: []PluginFolderSkillVo{{Name: "clarify", Place: "../elsewhere", Keep: true}}})
		_, newOutsideErr := env.useCase.ReplacePluginFolder(context.Background(), PluginFolderReplacementRequest{Folder: "sdd-skills", Clone: upstream,
			New: []PluginFolderSkillVo{{Name: "visionize", Place: "../elsewhere"}}})

		assert.ErrorIs(t, unknownErr, ErrNotPluginFolder)
		assert.ErrorIs(t, outsideErr, ErrInvalidPluginFolder)
		assert.ErrorIs(t, newOutsideErr, ErrInvalidPluginFolder)
	})
}

func TestLibraryUseCase_Regroup(t *testing.T) {
	newHeldAlone := func(t *testing.T) (environment, string) {
		t.Helper()
		env := newEnvironment(t, RegistryRecord{})
		root := sddPlugin(t, env)
		alone := sddAdmission(root, "clarify", provider.Claude, provider.Codex)
		alone.Plugin = nil
		_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{alone}})
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(env.library, "clarify", "SKILL.md"), []byte("edited by the developer"), 0o644))
		return env.reloaded(t), root
	}
	placement := func(root string) PluginPlacementVo {
		return *sddAdmission(root, "clarify").Plugin
	}

	t.Run("moves the skill held alone into its plugin folder, keeping edits and connections", func(t *testing.T) {
		env, root := newHeldAlone(t)
		recorded := env.saved.Skills["clarify"].Origin.ContentHash

		_, err := env.useCase.Regroup(context.Background(), RegroupRequest{Skill: "clarify", Plugin: placement(root)})

		require.NoError(t, err)
		place := filepath.Join(env.library, "sdd-skills", "skills/clarify")
		assert.Equal(t, "edited by the developer", readFile(t, filepath.Join(place, "SKILL.md")))
		assert.Equal(t, "client v1", readFile(t, filepath.Join(env.library, "sdd-skills", "scripts/jev_client.py")))
		assert.False(t, exists(filepath.Join(env.library, "clarify")))
		assert.Equal(t, place, linkTarget(t, env.path(".claude/skills/clarify")))
		assert.Equal(t, place, linkTarget(t, env.path(".agents/skills/clarify")))
		assert.Equal(t, recorded, env.saved.Skills["clarify"].Origin.ContentHash, "the edit stays an edit")
		assert.Equal(t, "skills/clarify", env.saved.Skills["clarify"].Place)
	})
	t.Run("into a clone of its repository, where the library's version takes the clone's place", func(t *testing.T) {
		env, _ := newHeldAlone(t)
		clone := sddClone(t, env, "sdd-c2", "", "c2", nil)

		_, err := env.useCase.Regroup(context.Background(), RegroupRequest{Skill: "clarify", Plugin: *cloneAdmission(clone, "", "c2", "clarify").Plugin})

		require.NoError(t, err)
		folder := filepath.Join(env.library, "sdd-skills")
		assert.Equal(t, "edited by the developer", readFile(t, filepath.Join(folder, "skills/clarify/SKILL.md")))
		assert.Equal(t, "ref: c2", readFile(t, filepath.Join(folder, ".git/HEAD")))
		assert.True(t, exists(filepath.Join(folder, "skills/contract/SKILL.md")))
		assert.Equal(t, filepath.Join(folder, "skills/clarify"), linkTarget(t, env.path(".claude/skills/clarify")))
		assert.Equal(t, "c2", env.saved.Plugins["sdd-skills"].Commit)
	})
	t.Run("a preview changes nothing", func(t *testing.T) {
		env, root := newHeldAlone(t)

		report, err := env.useCase.Regroup(context.Background(), RegroupRequest{Skill: "clarify", Plugin: placement(root), DryRun: true})

		require.NoError(t, err)
		assert.True(t, exists(filepath.Join(env.library, "clarify", "SKILL.md")))
		assert.False(t, exists(filepath.Join(env.library, "sdd-skills")))
		assert.Contains(t, report.Changes, "move clarify from "+filepath.Join(env.library, "clarify")+" to "+filepath.Join(env.library, "sdd-skills", "skills/clarify"))
	})
	t.Run("a skill named like its plugin folder", func(t *testing.T) {
		env, root := newHeldAlone(t)
		named := placement(root)
		named.Folder = "clarify"

		_, err := env.useCase.Regroup(context.Background(), RegroupRequest{Skill: "clarify", Plugin: named})

		require.NoError(t, err)
		assert.Equal(t, "edited by the developer", readFile(t, filepath.Join(env.library, "clarify", "skills/clarify", "SKILL.md")))
	})
	t.Run("refusals", func(t *testing.T) {
		env, root := newHeldAlone(t)
		writeTree(t, filepath.Join(env.library, "tools"), map[string]string{"notes.txt": "not a plugin folder"})
		taken := placement(root)
		taken.Folder = "tools"
		outside := placement(root)
		outside.Folder = "../outside"
		alone := placement(root)
		alone.Place = "."

		_, missing := env.useCase.Regroup(context.Background(), RegroupRequest{Skill: "nothing", Plugin: placement(root)})
		_, folderTaken := env.useCase.Regroup(context.Background(), RegroupRequest{Skill: "clarify", Plugin: taken})
		_, folderOutside := env.useCase.Regroup(context.Background(), RegroupRequest{Skill: "clarify", Plugin: outside})
		_, nothingToShare := env.useCase.Regroup(context.Background(), RegroupRequest{Skill: "clarify", Plugin: alone})

		assert.ErrorIs(t, missing, ErrSkillNotInLibrary)
		assert.ErrorIs(t, folderTaken, ErrPluginFolderTaken)
		assert.ErrorIs(t, folderOutside, ErrInvalidPluginFolder)
		assert.False(t, exists(env.path("outside")))
		assert.ErrorIs(t, nothingToShare, ErrNotHeldAlone)
	})
}

func TestLibraryUseCase_AdmitReportsUnreadableScripts(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	root := env.path("download", "tdd")
	writeTree(t, root, map[string]string{"skills/red-green/SKILL.md": skillDocumentNamed("red-green"), "skills/red-green/run.sh": "echo"})
	script := filepath.Join(root, "skills/red-green/run.sh")
	require.NoError(t, os.Chmod(script, 0o000))
	t.Cleanup(func() { _ = os.Chmod(script, 0o644) })

	report, err := env.useCase.Admit(context.Background(), AdmitRequest{DryRun: true, Skills: []AdmissionVo{{
		Name: "red-green", Source: filepath.Join(root, "skills/red-green"), Placement: PlacementCopy, Origin: OriginVo{Type: OriginRepository},
		Plugin: &PluginPlacementVo{Folder: "tdd", Source: "s", Root: root, Place: "skills/red-green", SkillFolders: []string{"skills/red-green"}},
	}}})

	require.NoError(t, err)
	require.Len(t, report.Notes, 1)
	assert.Contains(t, report.Notes[0], "red-green: could not read its scripts")
}

func TestLibraryUseCase_RegroupLeavesAConnectionThatNoLongerPointsToTheLibrary(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	root := sddPlugin(t, env)
	alone := sddAdmission(root, "clarify", provider.Claude, provider.Codex)
	alone.Plugin = nil
	_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{alone}})
	require.NoError(t, err)
	codex := env.path(".agents/skills/clarify")
	require.NoError(t, os.Remove(codex))
	link(t, env.path("elsewhere"), codex)
	env = env.reloaded(t)

	_, err = env.useCase.Regroup(context.Background(), RegroupRequest{Skill: "clarify", Plugin: *sddAdmission(root, "clarify").Plugin})

	require.NoError(t, err)
	assert.Equal(t, env.path("elsewhere"), linkTarget(t, codex))
	assert.Equal(t, filepath.Join(env.library, "sdd-skills", "skills/clarify"), linkTarget(t, env.path(".claude/skills/clarify")))
}
