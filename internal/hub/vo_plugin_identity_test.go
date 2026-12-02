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

func TestNewRepositoryReferenceVo(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		expected      RepositoryReferenceVo
		expectedError error
	}{
		{
			name:     "owner/repo shorthand",
			input:    "vercel-labs/agent-skills",
			expected: RepositoryReferenceVo{URL: "https://github.com/vercel-labs/agent-skills.git", Owner: "vercel-labs", Repository: "agent-skills"},
		},
		{
			name:     "web address with whitespace",
			input:    "  https://github.com/vercel-labs/agent-skills  ",
			expected: RepositoryReferenceVo{URL: "https://github.com/vercel-labs/agent-skills.git", Owner: "vercel-labs", Repository: "agent-skills"},
		},
		{
			name:     "web address with branch and subpath",
			input:    "https://github.com/o/r/tree/main/skills",
			expected: RepositoryReferenceVo{URL: "https://github.com/o/r.git", Owner: "o", Repository: "r", Ref: "main", Subpath: "skills"},
		},
		{
			name:     "ssh address",
			input:    "git@github.com:o/r.git",
			expected: RepositoryReferenceVo{URL: "git@github.com:o/r.git", Owner: "o", Repository: "r"},
		},
		{
			name:     "file URL",
			input:    "file:///srv/git/team/skills.git/",
			expected: RepositoryReferenceVo{URL: "file:///srv/git/team/skills.git/", Owner: "team", Repository: "skills"},
		},
		{
			name:          "invalid reference",
			input:         "just words",
			expectedError: ErrInvalidRepositoryReference,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			reference, err := NewRepositoryReferenceVo(testCase.input)

			if testCase.expectedError != nil {
				assert.ErrorIs(t, err, testCase.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.expected, reference)
		})
	}
}

func TestNewRepositoryReferenceOrFallbackVo(t *testing.T) {
	tests := []struct {
		name     string
		url      string
		expected RepositoryReferenceVo
	}{
		{
			name:     "parses a standard repository address",
			url:      "https://github.com/team/kit.git",
			expected: RepositoryReferenceVo{URL: "https://github.com/team/kit.git", Owner: "team", Repository: "kit"},
		},
		{
			name:     "falls back to the last path element for an unparsed address",
			url:      "ftp://host/x/tool.git",
			expected: RepositoryReferenceVo{URL: "ftp://host/x/tool.git", Owner: "repository", Repository: "tool"},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.expected, NewRepositoryReferenceOrFallbackVo(testCase.url))
		})
	}
}

func TestRepositoryReferenceVo_LocationAndSameRepository(t *testing.T) {
	tests := []struct {
		name             string
		left             string
		right            string
		expectedLocation string
		expectedSame     bool
	}{
		{
			name:             "web and ssh addresses match",
			left:             "https://github.com/Owner/Repo.git",
			right:            "git@github.com:owner/repo.git",
			expectedLocation: "github.com/owner/repo",
			expectedSame:     true,
		},
		{
			name:             "userinfo and trailing slash are stripped",
			left:             "https://token@github.com/owner/repo/",
			right:            "http://github.com/owner/repo.git",
			expectedLocation: "github.com/owner/repo",
			expectedSame:     true,
		},
		{
			name:             "different hosts do not match",
			left:             "https://gitlab.com/owner/repo.git",
			right:            "https://github.com/owner/repo.git",
			expectedLocation: "gitlab.com/owner/repo",
			expectedSame:     false,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			left := RepositoryReferenceVo{URL: testCase.left}
			right := RepositoryReferenceVo{URL: testCase.right}

			assert.Equal(t, testCase.expectedLocation, left.Location())
			assert.Equal(t, testCase.expectedSame, left.SameRepository(right))
		})
	}
}

func TestNewUpdateSourceVo(t *testing.T) {
	tests := []struct {
		name     string
		skill    LibrarySkillDto
		expected UpdateSourceVo
		found    bool
	}{
		{
			name: "marketplace skill groups by marketplace, reference, and bundle",
			skill: LibrarySkillDto{
				Kind: KindOwned,
				Origin: OriginVo{
					Type: OriginRepository, Repository: "https://github.com/bob/sdd.git",
					Marketplace: "https://github.com/alice/market.git", MarketplaceReference: "v2", Bundle: "sdd-skills",
				},
			},
			expected: UpdateSourceVo{
				Key:          "marketplace https://github.com/alice/market.git#v2#sdd-skills",
				Name:         "sdd-skills",
				From:         "alice/market",
				Folder:       "sdd-skills",
				PluginSource: "marketplace https://github.com/alice/market.git#v2#sdd-skills",
			},
			found: true,
		},
		{
			name: "repository skill includes ref and bundle path in plugin source",
			skill: LibrarySkillDto{
				Kind: KindOwned,
				Origin: OriginVo{
					Type: OriginRepository, Repository: "https://github.com/team/kit.git", Reference: "v1", BundlePath: "plugins/core",
				},
			},
			expected: UpdateSourceVo{
				Key:          "repository https://github.com/team/kit.git#v1",
				Name:         "team/kit @ v1",
				Folder:       "kit",
				PluginSource: "repository https://github.com/team/kit.git#v1#plugins/core",
			},
			found: true,
		},
		{
			name: "generated skill from a repository command is updatable",
			skill: LibrarySkillDto{
				Kind:   KindGenerated,
				Origin: OriginVo{Type: OriginCommand, Repository: "ftp://host/x/tool.git"},
			},
			expected: UpdateSourceVo{
				Key:          "repository ftp://host/x/tool.git#",
				Name:         "repository/tool",
				Folder:       "tool",
				PluginSource: "repository ftp://host/x/tool.git##",
			},
			found: true,
		},
		{
			name:  "linked local skill has no update source",
			skill: LibrarySkillDto{Kind: KindLinked, Origin: OriginVo{Type: OriginFolder, Path: "/tmp/local"}},
		},
		{
			name:  "assistant skill has no update source",
			skill: LibrarySkillDto{Kind: KindOwned, Origin: OriginVo{Type: OriginAssistant, Assistant: "claude"}},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			actual, found := NewUpdateSourceVo(testCase.skill)

			assert.Equal(t, testCase.found, found)
			assert.Equal(t, testCase.expected, actual)
		})
	}
}
