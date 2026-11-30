package plugins

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/infrastructure/registrystore"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

const (
	marketplace   = "https://github.com/alice/market.git"
	sddKey        = "marketplace " + marketplace + "##sdd-skills"
	kitRepository = "https://github.com/team/kit.git"
	reviewHooks   = `{"hooks":{"PostToolUse":[{"matcher":"Write|Edit","hooks":[{"type":"command","command":"python3 \"${CLAUDE_PLUGIN_ROOT}/scripts/review.py\""}]}]}}`
)

type environment struct {
	home     string
	library  string
	registry string
	hub      *hub.LibraryUseCase
	useCase  *PluginsUseCase
}

func newEnvironment(t *testing.T) environment {
	t.Helper()
	home := t.TempDir()
	library := filepath.Join(home, ".skills")
	registry := filepath.Join(library, hub.MetadataDirectory, "registry.json")
	catalog := provider.NewCatalogDomain(home, nil)
	libraryUseCase := hub.NewLibraryUseCase(registrystore.NewRegistryRepository(registry), catalog, library,
		provider.NewClaudeAutomaticActionForm(home, library),
		provider.NewCodexAutomaticActionForm(home, library, "/opt/bin/skillmgr"),
		provider.NewAntigravityAutomaticActionForm(home, "/opt/bin/skillmgr"))
	return environment{home: home, library: library, registry: registry, hub: libraryUseCase, useCase: NewPluginsUseCase(libraryUseCase, catalog)}
}

func (env environment) path(parts ...string) string {
	return filepath.Join(append([]string{env.home}, parts...)...)
}

func skillDocument(name string) string {
	return "---\nname: " + name + "\ndescription: " + name + " skill\n---\n"
}

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for path, content := range files {
		full := filepath.Join(root, path)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
	}
}

func (env environment) admit(t *testing.T, admissions ...hub.AdmissionVo) {
	t.Helper()
	_, err := env.hub.Admit(context.Background(), hub.AdmitRequest{Skills: admissions})
	require.NoError(t, err)
}

// sddAdmission takes skill name of the sdd-skills plugin, listed in alice/market, into its plugin folder.
func (env environment) sddAdmission(t *testing.T, name string, assistants ...provider.Assistant) hub.AdmissionVo {
	t.Helper()
	root := env.path("download", "sdd")
	writeTree(t, root, map[string]string{"hooks/hooks.json": reviewHooks, "scripts/review.py": "print()",
		"skills/clarify/SKILL.md": skillDocument("clarify"), "skills/prd/SKILL.md": skillDocument("prd")})
	return hub.AdmissionVo{Name: name, Source: filepath.Join(root, "skills", name), Placement: hub.PlacementCopy, Assistants: assistants,
		Origin: hub.OriginVo{Type: hub.OriginRepository, Repository: "https://github.com/bob/sdd.git", Subpath: "skills/" + name,
			Marketplace: marketplace, Bundle: "sdd-skills"},
		Plugin: &hub.PluginPlacementVo{Folder: "sdd-skills", Source: sddKey, Root: root, Place: "skills/" + name,
			SkillFolders: []string{"skills/clarify", "skills/prd"}, DisplayRoot: root}}
}

// sdd is a library holding clarify and prd of sdd-skills, with its automatic actions, given to assistants.
func (env environment) sdd(t *testing.T, assistants ...provider.Assistant) {
	t.Helper()
	env.admit(t, env.sddAdmission(t, "clarify", assistants...), env.sddAdmission(t, "prd", assistants...))
}

// tools takes setup from the plugin tools Claude Code installed into its plugin folder.
func (env environment) tools(t *testing.T) {
	t.Helper()
	root := env.path(".claude/plugins/cache/market/tools/1.0.0")
	writeTree(t, root, map[string]string{".claude-plugin/plugin.json": `{"name":"tools"}`, "skills/setup/SKILL.md": skillDocument("setup"),
		"skills/other/SKILL.md": skillDocument("other")})
	env.admit(t, hub.AdmissionVo{Name: "setup", Source: filepath.Join(root, "skills/setup"), Placement: hub.PlacementCopy,
		Origin: hub.OriginVo{Type: hub.OriginBundle, Assistant: provider.Claude, Path: filepath.Join(root, "skills/setup")},
		Plugin: &hub.PluginPlacementVo{Folder: "tools", Source: "installed claude tools", Root: root, Place: "skills/setup",
			SkillFolders: []string{"skills/other", "skills/setup"}, DisplayRoot: root}})
}

// review takes review from the repository team/kit and holds it alone, as before plugin folders existed.
func (env environment) review(t *testing.T) {
	t.Helper()
	source := env.path("download", "kit", "skills", "review")
	writeTree(t, source, map[string]string{"SKILL.md": skillDocument("review")})
	env.admit(t, hub.AdmissionVo{Name: "review", Source: source, Placement: hub.PlacementCopy,
		Origin: hub.OriginVo{Type: hub.OriginRepository, Repository: kitRepository, Subpath: "skills/review"}})
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func linkTarget(t *testing.T, path string) string {
	t.Helper()
	target, err := os.Readlink(path)
	require.NoError(t, err)
	return target
}

func (env environment) inLibrary(t *testing.T, name string) bool {
	t.Helper()
	snapshot, err := env.hub.Snapshot(context.Background())
	require.NoError(t, err)
	for _, librarySkill := range snapshot.Skills {
		if librarySkill.Name == name {
			return true
		}
	}
	return false
}
