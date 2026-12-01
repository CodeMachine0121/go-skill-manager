package gitimport

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
)

func TestNewReferenceVo(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		expected      ReferenceVo
		expectedError error
	}{
		{
			name:     "owner/repo shorthand",
			input:    "vercel-labs/agent-skills",
			expected: ReferenceVo{URL: "https://github.com/vercel-labs/agent-skills.git", Owner: "vercel-labs", Repository: "agent-skills"},
		},
		{
			name:     "web address",
			input:    "https://github.com/vercel-labs/agent-skills",
			expected: ReferenceVo{URL: "https://github.com/vercel-labs/agent-skills.git", Owner: "vercel-labs", Repository: "agent-skills"},
		},
		{
			name:     "web address of a branch and sub-folder",
			input:    "https://github.com/o/r/tree/main/skills",
			expected: ReferenceVo{URL: "https://github.com/o/r.git", Owner: "o", Repository: "r", Ref: "main", Subpath: "skills"},
		},
		{
			name:     "web address of a branch",
			input:    "https://github.com/o/r/tree/dev/",
			expected: ReferenceVo{URL: "https://github.com/o/r.git", Owner: "o", Repository: "r", Ref: "dev"},
		},
		{
			name:     "git clone URL",
			input:    "https://github.com/o/r.git",
			expected: ReferenceVo{URL: "https://github.com/o/r.git", Owner: "o", Repository: "r"},
		},
		{
			name:     "ssh address",
			input:    "git@github.com:o/r.git",
			expected: ReferenceVo{URL: "git@github.com:o/r.git", Owner: "o", Repository: "r"},
		},
		{
			name:     "local file URL",
			input:    "file:///srv/git/team/skills.git",
			expected: ReferenceVo{URL: "file:///srv/git/team/skills.git", Owner: "team", Repository: "skills"},
		},
		{name: "not a reference", input: "just words here", expectedError: ErrInvalidReference},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			reference, err := NewReferenceVo(testCase.input)

			if testCase.expectedError != nil {
				assert.ErrorIs(t, err, testCase.expectedError)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, testCase.expected, reference)
		})
	}
}

func TestReferenceVo_Names(t *testing.T) {
	reference := ReferenceVo{Owner: "vercel-labs", Repository: "agent-skills"}

	assert.Equal(t, "vercel-labs/agent-skills", reference.DisplayName())
	assert.Equal(t, "vercel-labs__agent-skills", reference.CacheKey())
}

func TestReferenceVo_CacheKey(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		ref      string
		expected string
	}{
		{name: "GitHub keeps the name it always had", input: "vercel-labs/agent-skills", expected: "vercel-labs__agent-skills"},
		{name: "a GitHub address", input: "https://github.com/vercel-labs/agent-skills", expected: "vercel-labs__agent-skills"},
		{name: "another host is part of the name", input: "https://gitlab.com/vercel-labs/agent-skills", expected: "gitlab.com__vercel-labs__agent-skills"},
		{name: "an ssh address of another host", input: "git@gitlab.com:vercel-labs/agent-skills.git", expected: "gitlab.com__vercel-labs__agent-skills"},
		{name: "a pinned ref is part of the name", input: "vercel-labs/agent-skills", ref: "release/v1", expected: "vercel-labs__agent-skills@release_v1"},
		{name: "a ref in a web address", input: "https://github.com/vercel-labs/agent-skills/tree/v2/skills", expected: "vercel-labs__agent-skills@v2"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			reference, err := NewReferenceVo(testCase.input)
			require.NoError(t, err)
			if testCase.ref != "" {
				reference.Ref = testCase.ref
			}

			assert.Equal(t, testCase.expected, reference.CacheKey())
			assert.Equal(t, "vercel-labs__agent-skills", reference.LegacyCacheKey())
		})
	}
}

func TestReferenceVo_SameRepository(t *testing.T) {
	tests := []struct {
		name     string
		left     string
		right    string
		expected bool
	}{
		{name: "web address and ssh address", left: "https://github.com/owner/repo.git", right: "git@github.com:owner/repo.git", expected: true},
		{name: "letter case and trailing .git", left: "https://github.com/Owner/Repo", right: "https://github.com/owner/repo.git", expected: true},
		{name: "a user in the address", left: "https://user@github.com/owner/repo.git", right: "https://github.com/owner/repo", expected: true},
		{name: "another scheme", left: "http://github.com/owner/repo", right: "https://github.com/owner/repo", expected: true},
		{name: "another repository", left: "https://github.com/owner/repo", right: "https://github.com/owner/other", expected: false},
		{name: "another host", left: "https://github.com/owner/repo", right: "https://gitlab.com/owner/repo", expected: false},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.expected, ReferenceVo{URL: testCase.left}.SameRepository(ReferenceVo{URL: testCase.right}))
		})
	}
}

func TestBundlePlaceVo(t *testing.T) {
	tests := []struct {
		name             string
		place            BundlePlaceVo
		expectedKey      string
		expectedDescribe string
		expectedVersion  string
	}{
		{name: "a repository", place: NewBundlePlaceVo("https://github.com/bob/tdd.git", "", ""),
			expectedKey: "bob__tdd", expectedDescribe: "bob/tdd", expectedVersion: "the latest version"},
		{name: "a folder at a tag", place: NewBundlePlaceVo("https://github.com/bob/tdd.git", "release/v1", "plugins/tdd"),
			expectedKey: "bob__tdd@release_v1", expectedDescribe: "bob/tdd (plugins/tdd) @ release/v1", expectedVersion: "release/v1"},
		{name: "a commit", place: NewBundlePlaceVo("https://github.com/bob/tdd.git", "0123456789abcdef0123456789abcdef01234567", ""),
			expectedKey: "bob__tdd@0123456789abcdef0123456789abcdef01234567", expectedDescribe: "bob/tdd @ 0123456", expectedVersion: "0123456"},
		{name: "an address this tool cannot parse", place: NewBundlePlaceVo("ftp://host/x/tool.git", "", ""),
			expectedKey: "host__repository__tool", expectedDescribe: "repository/tool", expectedVersion: "the latest version"},
		{name: "the marketplace itself", place: BundlePlaceVo{Folder: "/cache/m", URL: "https://github.com/a/m.git"},
			expectedKey: "a__m", expectedDescribe: "this repository", expectedVersion: "the latest version"},
		{name: "a folder of the marketplace", place: BundlePlaceVo{Folder: "/cache/m/plugins/a", URL: "https://github.com/a/m.git", Subpath: "plugins/a"},
			expectedKey: "a__m", expectedDescribe: "plugins/a in this repository", expectedVersion: "the latest version"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.expectedKey, testCase.place.CacheKey())
			assert.Equal(t, testCase.expectedDescribe, testCase.place.Describe())
			assert.Equal(t, testCase.expectedVersion, testCase.place.Version())
		})
	}
}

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
	marketplaceOrigin := hub.OriginVo{Type: hub.OriginRepository, Repository: "https://github.com/bob/sdd.git", Marketplace: "https://github.com/alice/market.git",
		Bundle: "sdd-skills"}
	marketplaceKey := "marketplace https://github.com/alice/market.git##sdd-skills"
	installedTools := PluginIdentityVo{Key: "installed claude tools", Name: "tools", From: "installed in Claude Code",
		NotUpdatableReason: "tools came from a plugin an assistant installed; update it in that assistant"}
	projectPlugin := PluginIdentityVo{Key: "folder " + project, Name: "sdd-skills", From: project,
		NotUpdatableReason: "sdd-skills is kept in " + project + "; update it there"}
	tests := []struct {
		name     string
		skill    hub.LibrarySkillDto
		expected PluginIdentityVo
		found    bool
	}{
		{
			name:     "a skill kept in a marketplace plugin's folder belongs to that plugin",
			skill:    hub.LibrarySkillDto{Kind: hub.KindOwned, Origin: marketplaceOrigin, Plugin: "sdd-skills", Place: "skills/clarify"},
			expected: PluginIdentityVo{Key: marketplaceKey, Name: "sdd-skills", From: "alice/market", UpdateSource: marketplaceKey},
			found:    true,
		},
		{
			name:     "a plugin folder kept under another name is named after the folder",
			skill:    hub.LibrarySkillDto{Kind: hub.KindOwned, Origin: marketplaceOrigin, Plugin: "my-sdd", Place: "skills/clarify"},
			expected: PluginIdentityVo{Key: marketplaceKey, Name: "my-sdd", From: "alice/market", UpdateSource: marketplaceKey},
			found:    true,
		},
		{
			name: "a skill held alone belongs to the repository it came from",
			skill: hub.LibrarySkillDto{Kind: hub.KindOwned,
				Origin: hub.OriginVo{Type: hub.OriginRepository, Repository: "https://github.com/team/kit.git", Subpath: "skills/review"}},
			expected: PluginIdentityVo{Key: "repository https://github.com/team/kit.git##", Name: "kit", From: "team/kit", Repository: "team/kit",
				UpdateSource: "repository https://github.com/team/kit.git#"},
			found: true,
		},
		{
			name: "a skill made from a repository's slash command belongs to that repository",
			skill: hub.LibrarySkillDto{Kind: hub.KindGenerated,
				Origin: hub.OriginVo{Type: hub.OriginCommand, Repository: "https://github.com/team/kit.git", Reference: "v1"}},
			expected: PluginIdentityVo{Key: "repository https://github.com/team/kit.git#v1#", Name: "kit", From: "team/kit @ v1", Repository: "team/kit",
				UpdateSource: "repository https://github.com/team/kit.git#v1"},
			found: true,
		},
		{
			name:     "a skill taken in from a plugin an assistant installed belongs to that plugin",
			skill:    hub.LibrarySkillDto{Kind: hub.KindOwned, Origin: hub.OriginVo{Type: hub.OriginBundle, Assistant: "claude", Path: filepath.Join(installed, "skills/setup")}},
			expected: installedTools,
			found:    true,
		},
		{
			name: "a skill kept in the folder of a plugin no longer installed still belongs to it",
			skill: hub.LibrarySkillDto{Kind: hub.KindOwned, Plugin: "tools", Place: "skills/setup",
				Origin: hub.OriginVo{Type: hub.OriginBundle, Assistant: "claude", Path: filepath.Join(disk, "gone/skills/setup")}},
			expected: installedTools,
			found:    true,
		},
		{
			name: "a skill held alone from a plugin no longer installed stays in the plugin its origin records",
			skill: hub.LibrarySkillDto{Kind: hub.KindOwned,
				Origin: hub.OriginVo{Type: hub.OriginBundle, Assistant: "claude", Path: filepath.Join(disk, "gone/skills/setup"), Bundle: "tools"}},
			expected: installedTools,
			found:    true,
		},
		{
			name: "the plugin an origin records wins over the plugin installed there now",
			skill: hub.LibrarySkillDto{Kind: hub.KindOwned,
				Origin: hub.OriginVo{Type: hub.OriginBundle, Assistant: "claude", Path: filepath.Join(installed, "skills/setup"), Bundle: "toolkit"}},
			expected: PluginIdentityVo{Key: "installed claude toolkit", Name: "toolkit", From: "installed in Claude Code",
				NotUpdatableReason: "toolkit came from a plugin an assistant installed; update it in that assistant"},
			found: true,
		},
		{
			name: "a skill linked in from a project folder that is a plugin belongs to that plugin",
			skill: hub.LibrarySkillDto{Kind: hub.KindLinked, Target: filepath.Join(project, "skills/prd"),
				Origin: hub.OriginVo{Type: hub.OriginFolder, Path: filepath.Join(project, "skills/prd")}},
			expected: projectPlugin,
			found:    true,
		},
		{
			name:     "a skill made from a slash command of a plugin folder belongs to that plugin",
			skill:    hub.LibrarySkillDto{Kind: hub.KindGenerated, Origin: hub.OriginVo{Type: hub.OriginCommand, Path: filepath.Join(project, "commands/plan.md"), Bundle: "sdd-skills"}},
			expected: projectPlugin,
			found:    true,
		},
		{
			name:  "a skill linked in from a folder that is no plugin belongs to no plugin",
			skill: hub.LibrarySkillDto{Kind: hub.KindLinked, Target: plain, Origin: hub.OriginVo{Type: hub.OriginFolder, Path: plain}},
		},
		{
			name:  "a skill moved in from an assistant belongs to no plugin",
			skill: hub.LibrarySkillDto{Kind: hub.KindOwned, Origin: hub.OriginVo{Type: hub.OriginAssistant, Assistant: "claude", Path: filepath.Join(project, "skills/prd")}},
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
