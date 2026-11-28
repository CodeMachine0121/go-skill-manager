package provider

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCatalogDomain_Paths(t *testing.T) {
	home := "/home/dev"
	catalog := NewCatalogDomain(home, map[Assistant]string{Codex: "/custom/codex", Antigravity: ""})

	assert.Equal(t, []Assistant{Claude, Codex, Antigravity}, catalog.Assistants())
	assert.Equal(t, "/home/dev/.claude/skills/clarify", catalog.ConnectionPath(Claude, "clarify"))
	assert.Equal(t, "/custom/codex/clarify", catalog.ConnectionPath(Codex, "clarify"))
	assert.Equal(t, "/home/dev/.gemini/config/skills/clarify", catalog.ConnectionPath(Antigravity, "clarify"))
	assert.Equal(t, "clarify", catalog.ConnectionPath(Assistant("unknown"), "clarify"))
	assert.Len(t, catalog.Profiles(), 3)
	assert.Equal(t, []string{"/custom/codex", "/home/dev/.codex/skills"}, catalog.Profiles()[1].SkillDirectories())
}

func TestCatalogDomain_IsBundleInstalled(t *testing.T) {
	catalog := NewCatalogDomain("/home/dev", nil)

	assert.True(t, catalog.IsBundleInstalled("/home/dev/.claude/plugins/cache/market/tool/1.0/skills/review-pr"))
	assert.True(t, catalog.IsBundleInstalled("/home/dev/.gemini/config/plugins/tool/skills/x"))
	assert.False(t, catalog.IsBundleInstalled("/home/dev/.claude/skills/review-pr"))
	assert.False(t, catalog.IsBundleInstalled("/home/dev/.claude/plugins/cache"))
}

func TestCatalogDomain_Scan(t *testing.T) {
	home := t.TempDir()
	project := t.TempDir()
	writeTree(t, home, map[string]string{
		".claude/skills/my-notes/SKILL.md":                           "x",
		".claude/skills/not-a-skill/readme":                          "x",
		".claude/skills/.hidden/SKILL.md":                            "x",
		".claude/skills/stray-file":                                  "x",
		".codex/skills/legacy/SKILL.md":                              "x",
		".agents/skills/pdf/SKILL.md":                                "x",
		".gemini/skills/gem/SKILL.md":                                "x",
		".claude/plugins/cache/m/tool/1.0/skills/review-pr/SKILL.md": "x",
		".claude/plugins/cache/m/tool/2.0/skills/review-pr/SKILL.md": "x",
		".claude/plugins/cache/m/tool/2.0/skills/empty/readme":       "x",
		".claude/plugins/cache/m/tool/2.0/templates/draft/SKILL.md":  "x",
	})
	writeTree(t, project, map[string]string{"prd/SKILL.md": "x", "no-doc/readme": "x"})
	link(t, filepath.Join(project, "prd"), filepath.Join(home, ".claude/skills/prd"))
	link(t, filepath.Join(project, "no-doc"), filepath.Join(home, ".claude/skills/no-doc"))
	link(t, filepath.Join(project, "deleted"), filepath.Join(home, ".claude/skills/old-helper"))
	link(t, "prd", filepath.Join(home, ".claude/skills/relative"))
	resolvedProject, err := filepath.EvalSymlinks(project)
	require.NoError(t, err)

	presences, err := NewCatalogDomain(home, nil).Scan()

	require.NoError(t, err)
	assert.ElementsMatch(t, []PresenceVo{
		{Assistant: Claude, Name: "my-notes", Path: filepath.Join(home, ".claude/skills/my-notes"), Form: FormStandalone},
		{Assistant: Claude, Name: "prd", Path: filepath.Join(home, ".claude/skills/prd"), Form: FormReference, Target: filepath.Join(resolvedProject, "prd"), Link: filepath.Join(project, "prd")},
		{Assistant: Claude, Name: "relative", Path: filepath.Join(home, ".claude/skills/relative"), Form: FormReference, Target: filepath.Join(resolvedProject, "prd"), Link: filepath.Join(home, ".claude/skills/prd")},
		{Assistant: Claude, Name: "old-helper", Path: filepath.Join(home, ".claude/skills/old-helper"), Form: FormBroken, Target: filepath.Join(project, "deleted")},
		{Assistant: Claude, Name: "review-pr", Path: filepath.Join(home, ".claude/plugins/cache/m/tool/2.0/skills/review-pr"), Form: FormBundleInstalled},
		{Assistant: Codex, Name: "pdf", Path: filepath.Join(home, ".agents/skills/pdf"), Form: FormStandalone},
		{Assistant: Codex, Name: "legacy", Path: filepath.Join(home, ".codex/skills/legacy"), Form: FormStandalone},
		{Assistant: Antigravity, Name: "gem", Path: filepath.Join(home, ".gemini/skills/gem"), Form: FormStandalone},
	}, presences)
}

func TestCatalogDomain_ScanSkipsBundlesDeeperThanTheLimit(t *testing.T) {
	home := t.TempDir()
	writeTree(t, home, map[string]string{".claude/plugins/cache/a/b/c/d/e/f/g/h/skills/deep/SKILL.md": "x"})

	presences, err := NewCatalogDomain(home, nil).Scan()

	require.NoError(t, err)
	assert.Empty(t, presences)
}

func TestCatalogDomain_ScanOfAnEmptyHome(t *testing.T) {
	presences, err := NewCatalogDomain(t.TempDir(), nil).Scan()

	require.NoError(t, err)
	assert.Empty(t, presences)
}

func TestCatalogDomain_ScanFailures(t *testing.T) {
	tests := []struct {
		name   string
		locked string
	}{
		{name: "an unreadable skill directory", locked: ".claude/skills"},
		{name: "an unreadable bundle folder", locked: ".claude/plugins/cache/m"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			home := t.TempDir()
			writeTree(t, home, map[string]string{".claude/skills/a/SKILL.md": "x", ".claude/plugins/cache/m/x": "x"})
			locked := filepath.Join(home, testCase.locked)
			require.NoError(t, os.Chmod(locked, 0o000))
			t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

			_, err := NewCatalogDomain(home, nil).Scan()

			assert.Error(t, err)
		})
	}
}

func TestCatalogDomain_PointsInto(t *testing.T) {
	home := t.TempDir()
	library := filepath.Join(home, ".skills")
	writeTree(t, library, map[string]string{"clarify/SKILL.md": "x"})
	resolvedLibrary, err := filepath.EvalSymlinks(library)
	require.NoError(t, err)
	catalog := NewCatalogDomain(home, nil)

	assert.True(t, catalog.PointsInto(PresenceVo{Form: FormReference, Target: filepath.Join(resolvedLibrary, "clarify")}, library))
	assert.True(t, catalog.PointsInto(PresenceVo{Form: FormReference, Target: filepath.Join(library, "clarify")}, library))
	assert.False(t, catalog.PointsInto(PresenceVo{Form: FormReference, Target: filepath.Join(home, "work", "clarify")}, library))
	assert.False(t, catalog.PointsInto(PresenceVo{Form: FormReference, Target: library + "-other/x"}, library))
	assert.False(t, catalog.PointsInto(PresenceVo{Form: FormStandalone, Path: filepath.Join(library, "clarify")}, library))
	assert.False(t, catalog.PointsInto(PresenceVo{Form: FormReference, Target: "/elsewhere/x"}, filepath.Join(home, "missing-library")))
	assert.True(t, catalog.PointsInto(PresenceVo{Form: FormReference, Link: filepath.Join(library, "prd"), Target: "/work/sdd/skills/prd"}, library))
}
