package tui

import (
	"context"
	"os"
	"path/filepath"

	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

func (s *screen) writeTree(root string, files map[string]string) {
	s.t.Helper()
	for path, content := range files {
		full := filepath.Join(root, path)
		require.NoError(s.t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(s.t, os.WriteFile(full, []byte(content), 0o644))
	}
}

func (s *screen) admitAll(admissions ...hub.AdmissionVo) {
	s.t.Helper()
	_, err := s.deps.Library.Admit(context.Background(), hub.AdmitRequest{Skills: admissions})
	require.NoError(s.t, err)
	s.press("r")
}

// sdd takes clarify and prd of the plugin sdd-skills, listed in alice/market, into its plugin folder and gives them
// to assistants.
func (s *screen) sdd(assistants ...provider.Assistant) {
	s.t.Helper()
	root := filepath.Join(s.home, "download", "sdd")
	s.writeTree(root, map[string]string{"skills/clarify/SKILL.md": skillFile("clarify"), "skills/prd/SKILL.md": skillFile("prd")})
	admission := func(name string) hub.AdmissionVo {
		return hub.AdmissionVo{Name: name, Source: filepath.Join(root, "skills", name), Placement: hub.PlacementCopy, Assistants: assistants,
			Origin: hub.OriginVo{Type: hub.OriginRepository, Repository: "https://github.com/bob/sdd.git", Marketplace: "https://github.com/alice/market.git",
				Bundle: "sdd-skills"},
			Plugin: &hub.PluginPlacementVo{Folder: "sdd-skills", Source: "marketplace https://github.com/alice/market.git##sdd-skills", Root: root,
				Place: "skills/" + name, SkillFolders: []string{"skills/clarify", "skills/prd"}, DisplayRoot: root}}
	}
	s.admitAll(admission("clarify"), admission("prd"))
}

// tools takes setup from the plugin tools that Claude Code installed.
func (s *screen) tools() {
	s.t.Helper()
	root := filepath.Join(s.home, ".claude/plugins/cache/market/tools/1.0.0")
	s.writeTree(root, map[string]string{".claude-plugin/plugin.json": `{"name":"tools"}`, "skills/setup/SKILL.md": skillFile("setup"),
		"skills/other/SKILL.md": skillFile("other")})
	s.admitAll(hub.AdmissionVo{Name: "setup", Source: filepath.Join(root, "skills/setup"), Placement: hub.PlacementCopy,
		Origin: hub.OriginVo{Type: hub.OriginBundle, Assistant: provider.Claude, Path: filepath.Join(root, "skills/setup")},
		Plugin: &hub.PluginPlacementVo{Folder: "tools", Source: "installed claude tools", Root: root, Place: "skills/setup",
			SkillFolders: []string{"skills/other", "skills/setup"}, DisplayRoot: root}})
}

// review takes review from the repository team/kit and holds it alone, as before plugin folders existed.
func (s *screen) review() {
	s.t.Helper()
	source := filepath.Join(s.home, "download", "kit", "skills", "review")
	s.writeTree(source, map[string]string{"SKILL.md": skillFile("review")})
	s.admitAll(hub.AdmissionVo{Name: "review", Source: source, Placement: hub.PlacementCopy,
		Origin: hub.OriginVo{Type: hub.OriginRepository, Repository: "https://github.com/team/kit.git", Subpath: "skills/review"}})
}

// folderEntries lists what an assistant's skill folder holds, relative to home.
func (s *screen) folderEntries(path string) []string {
	s.t.Helper()
	entries, err := os.ReadDir(filepath.Join(s.home, path))
	if os.IsNotExist(err) {
		return nil
	}
	require.NoError(s.t, err)
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func (s *screen) readRegistry() string {
	s.t.Helper()
	content, err := os.ReadFile(filepath.Join(s.home, ".skills", hub.MetadataDirectory, "registry.json"))
	require.NoError(s.t, err)
	return string(content)
}

func (s *screen) linkTarget(path string) string {
	s.t.Helper()
	target, err := os.Readlink(filepath.Join(s.home, path))
	require.NoError(s.t, err)
	return target
}
