package hub

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewPluginIdentityVo(t *testing.T) {
	disk := t.TempDir()
	installed := filepath.Join(disk, ".claude/plugins/cache/market/tools/1.0.0")
	project := filepath.Join(disk, "work/sdd-skills")
	plain := filepath.Join(disk, "notes/review")
	for path, content := range map[string]string{
		filepath.Join(installed, ".claude-plugin/plugin.json"): `{"name":"tools"}`,
		filepath.Join(installed, "skills/setup/SKILL.md"):      "---\nname: setup\ndescription: d\n---\n",
		filepath.Join(project, ".claude-plugin/plugin.json"):   `{"name":"sdd-skills"}`,
		filepath.Join(project, "skills/prd/SKILL.md"):          "---\nname: prd\ndescription: d\n---\n",
		filepath.Join(project, "commands/plan.md"):             "plan",
		filepath.Join(plain, "SKILL.md"):                       "---\nname: review\ndescription: d\n---\n",
	} {
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	}
	marketplaceOrigin := OriginVo{Type: OriginRepository, Repository: "https://github.com/bob/sdd.git", Marketplace: "https://github.com/alice/market.git",
		Bundle: "sdd-skills"}
	marketplaceKey := "marketplace https://github.com/alice/market.git##sdd-skills"
	installedTools := PluginIdentityVo{Key: "installed claude tools", Name: "tools", From: "installed in Claude Code",
		NotUpdatableReason: "tools came from a plugin an assistant installed; update it in that assistant"}
	projectPlugin := PluginIdentityVo{Key: "folder " + project, Name: "sdd-skills", From: project,
		NotUpdatableReason: "sdd-skills is kept in " + project + "; update it there"}
	tests := []struct {
		name     string
		skill    LibrarySkillDto
		expected PluginIdentityVo
		found    bool
	}{
		{
			name:     "a skill kept in a marketplace plugin's folder belongs to that plugin",
			skill:    LibrarySkillDto{Kind: KindOwned, Origin: marketplaceOrigin, Plugin: "sdd-skills", Place: "skills/clarify"},
			expected: PluginIdentityVo{Key: marketplaceKey, Name: "sdd-skills", From: "alice/market", UpdateSource: marketplaceKey},
			found:    true,
		},
		{
			name:     "a plugin folder kept under another name is named after the folder",
			skill:    LibrarySkillDto{Kind: KindOwned, Origin: marketplaceOrigin, Plugin: "my-sdd", Place: "skills/clarify"},
			expected: PluginIdentityVo{Key: marketplaceKey, Name: "my-sdd", From: "alice/market", UpdateSource: marketplaceKey},
			found:    true,
		},
		{
			name: "a skill held alone belongs to the repository it came from",
			skill: LibrarySkillDto{Kind: KindOwned,
				Origin: OriginVo{Type: OriginRepository, Repository: "https://github.com/team/kit.git", Subpath: "skills/review"}},
			expected: PluginIdentityVo{Key: "repository https://github.com/team/kit.git##", Name: "kit", From: "team/kit", Repository: "team/kit",
				UpdateSource: "repository https://github.com/team/kit.git#"},
			found: true,
		},
		{
			name: "a skill made from a repository's slash command belongs to that repository",
			skill: LibrarySkillDto{Kind: KindGenerated,
				Origin: OriginVo{Type: OriginCommand, Repository: "https://github.com/team/kit.git", Reference: "v1"}},
			expected: PluginIdentityVo{Key: "repository https://github.com/team/kit.git#v1#", Name: "kit", From: "team/kit @ v1", Repository: "team/kit",
				UpdateSource: "repository https://github.com/team/kit.git#v1"},
			found: true,
		},
		{
			name:     "a skill taken in from a plugin an assistant installed belongs to that plugin",
			skill:    LibrarySkillDto{Kind: KindOwned, Origin: OriginVo{Type: OriginBundle, Assistant: "claude", Path: filepath.Join(installed, "skills/setup")}},
			expected: installedTools,
			found:    true,
		},
		{
			name: "a skill kept in the folder of a plugin no longer installed still belongs to it",
			skill: LibrarySkillDto{Kind: KindOwned, Plugin: "tools", Place: "skills/setup",
				Origin: OriginVo{Type: OriginBundle, Assistant: "claude", Path: filepath.Join(disk, "gone/skills/setup")}},
			expected: installedTools,
			found:    true,
		},
		{
			name: "a skill held alone from a plugin no longer installed stays in the plugin its origin records",
			skill: LibrarySkillDto{Kind: KindOwned,
				Origin: OriginVo{Type: OriginBundle, Assistant: "claude", Path: filepath.Join(disk, "gone/skills/setup"), Bundle: "tools"}},
			expected: installedTools,
			found:    true,
		},
		{
			name: "the plugin an origin records wins over the plugin installed there now",
			skill: LibrarySkillDto{Kind: KindOwned,
				Origin: OriginVo{Type: OriginBundle, Assistant: "claude", Path: filepath.Join(installed, "skills/setup"), Bundle: "toolkit"}},
			expected: PluginIdentityVo{Key: "installed claude toolkit", Name: "toolkit", From: "installed in Claude Code",
				NotUpdatableReason: "toolkit came from a plugin an assistant installed; update it in that assistant"},
			found: true,
		},
		{
			name: "a skill linked in from a project folder that is a plugin belongs to that plugin",
			skill: LibrarySkillDto{Kind: KindLinked, Target: filepath.Join(project, "skills/prd"),
				Origin: OriginVo{Type: OriginFolder, Path: filepath.Join(project, "skills/prd")}},
			expected: projectPlugin,
			found:    true,
		},
		{
			name:     "a skill made from a slash command of a plugin folder belongs to that plugin",
			skill:    LibrarySkillDto{Kind: KindGenerated, Origin: OriginVo{Type: OriginCommand, Path: filepath.Join(project, "commands/plan.md"), Bundle: "sdd-skills"}},
			expected: projectPlugin,
			found:    true,
		},
		{
			name:  "a skill linked in from a folder that is no plugin belongs to no plugin",
			skill: LibrarySkillDto{Kind: KindLinked, Target: plain, Origin: OriginVo{Type: OriginFolder, Path: plain}},
		},
		{
			name:  "a skill moved in from an assistant belongs to no plugin",
			skill: LibrarySkillDto{Kind: KindOwned, Origin: OriginVo{Type: OriginAssistant, Assistant: "claude", Path: filepath.Join(project, "skills/prd")}},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			identity, found := NewPluginIdentityVo(testCase.skill)

			assert.Equal(t, testCase.found, found)
			assert.Equal(t, testCase.expected, identity)
		})
	}
}
