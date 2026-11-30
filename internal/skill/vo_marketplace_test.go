package skill

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewPluginSourceVo(t *testing.T) {
	tests := []struct {
		name     string
		raw      string
		expected func(root string) PluginSourceVo
	}{
		{
			name: "a folder inside the repository",
			raw:  `"./plugins/one"`,
			expected: func(root string) PluginSourceVo {
				return PluginSourceVo{Kind: PluginSourceLocal, Path: filepath.Join(root, "plugins/one")}
			},
		},
		{
			name: "a folder that does not exist",
			raw:  `"./plugins/missing"`,
			expected: func(string) PluginSourceVo {
				return PluginSourceVo{Kind: PluginSourceUnsupported, Reason: "the folder plugins/missing does not exist"}
			},
		},
		{
			name: "a folder outside the repository",
			raw:  `"../elsewhere"`,
			expected: func(string) PluginSourceVo {
				return PluginSourceVo{Kind: PluginSourceUnsupported, Reason: "outside the repository"}
			},
		},
		{
			name: "a GitHub repository",
			raw:  `{"source":"github","repo":"bob/tdd-plugin"}`,
			expected: func(string) PluginSourceVo {
				return PluginSourceVo{Kind: PluginSourceRepository, URL: "https://github.com/bob/tdd-plugin.git"}
			},
		},
		{
			name: "a repository on another site",
			raw:  `{"source":"url","url":"https://gitlab.com/carol/review.git"}`,
			expected: func(string) PluginSourceVo {
				return PluginSourceVo{Kind: PluginSourceRepository, URL: "https://gitlab.com/carol/review.git"}
			},
		},
		{
			name: "one folder of a repository",
			raw:  `{"source":"git-subdir","url":"https://github.com/x/y.git","path":"plugins/docs"}`,
			expected: func(string) PluginSourceVo {
				return PluginSourceVo{Kind: PluginSourceRepository, URL: "https://github.com/x/y.git", Subpath: "plugins/docs"}
			},
		},
		{
			name: "a repository fixed to a tag",
			raw:  `{"source":"github","repo":"bob/tdd-plugin","ref":"v1.2"}`,
			expected: func(string) PluginSourceVo {
				return PluginSourceVo{Kind: PluginSourceRepository, URL: "https://github.com/bob/tdd-plugin.git", Ref: "v1.2"}
			},
		},
		{
			name: "a commit wins over a branch",
			raw:  `{"source":"url","url":"https://gitlab.com/carol/review.git","ref":"main","sha":"0123456789abcdef0123456789abcdef01234567"}`,
			expected: func(string) PluginSourceVo {
				return PluginSourceVo{Kind: PluginSourceRepository, URL: "https://gitlab.com/carol/review.git", Ref: "0123456789abcdef0123456789abcdef01234567"}
			},
		},
		{
			name: "a package store",
			raw:  `{"source":"npm","package":"lint"}`,
			expected: func(string) PluginSourceVo {
				return PluginSourceVo{Kind: PluginSourceUnsupported, Reason: "not kept in a repository"}
			},
		},
		{
			name: "a form this tool does not understand",
			raw:  `42`,
			expected: func(string) PluginSourceVo {
				return PluginSourceVo{Kind: PluginSourceUnsupported, Reason: "not kept in a repository"}
			},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			root := t.TempDir()
			writeTree(t, root, map[string]string{"plugins/one/skills/a/SKILL.md": "x"})

			source := NewPluginSourceVo(json.RawMessage(testCase.raw), root)

			assert.Equal(t, testCase.expected(root), source)
		})
	}
}

func TestSourceTreeDomain_Marketplace(t *testing.T) {
	tests := []struct {
		name          string
		files         map[string]string
		expectedFound bool
		expectedNames []string
	}{
		{
			name: "plugins in file order with their descriptions",
			files: map[string]string{".claude-plugin/marketplace.json": `{"plugins":[
				{"name":"tdd","description":"Test first","source":{"source":"github","repo":"bob/tdd"}},
				{"name":"review","description":"Review","source":{"source":"url","url":"https://gitlab.com/carol/review.git"}},
				{"name":"docs","description":"Docs","source":{"source":"npm","package":"docs"}}]}`},
			expectedFound: true,
			expectedNames: []string{"tdd", "review", "docs"},
		},
		{
			name: "a name listed twice keeps its first entry",
			files: map[string]string{".agents/plugins/marketplace.json": `{"plugins":[
				{"name":"tdd","source":{"source":"github","repo":"bob/tdd"}},
				{"name":"tdd","source":{"source":"github","repo":"eve/tdd"}}]}`},
			expectedFound: true,
			expectedNames: []string{"tdd"},
		},
		{
			name: "a plugin with no name is named after its folder or repository",
			files: map[string]string{
				".claude-plugin/marketplace.json": `{"plugins":[{"source":"./plugins/one"},{"source":{"source":"github","repo":"bob/tdd-plugin"}},{"source":{"source":"npm"}}]}`,
				"plugins/one/skills/a/SKILL.md":   "x",
			},
			expectedFound: true,
			expectedNames: []string{"one", "tdd-plugin"},
		},
		{
			name:  "an empty plugin list is no marketplace",
			files: map[string]string{".claude-plugin/marketplace.json": `{"plugins":[]}`},
		},
		{
			name:  "an unreadable file is no marketplace",
			files: map[string]string{".claude-plugin/marketplace.json": `not json`},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			root := t.TempDir()
			writeTree(t, root, testCase.files)

			marketplace, found := NewSourceTreeDomain(root).Marketplace()

			require.Equal(t, testCase.expectedFound, found)
			names := []string{}
			for _, plugin := range marketplace.Plugins {
				names = append(names, plugin.Name)
			}
			if testCase.expectedNames == nil {
				testCase.expectedNames = []string{}
			}
			assert.Equal(t, testCase.expectedNames, names)
		})
	}
}

func TestSourceTreeDomain_MarketplaceKeepsDescriptionsAndSources(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{".claude-plugin/marketplace.json": `{"plugins":[{"name":"tdd","description":"Test first","source":{"source":"github","repo":"bob/tdd"}}]}`})

	marketplace, found := NewSourceTreeDomain(root).Marketplace()

	require.True(t, found)
	assert.Equal(t, []MarketplacePluginVo{{Name: "tdd", Description: "Test first",
		Source: PluginSourceVo{Kind: PluginSourceRepository, URL: "https://github.com/bob/tdd.git"}}}, marketplace.Plugins)
}

func TestSourceTreeDomain_InspectBundleNamesCommandsAfterTheBundle(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"commands/go.md": "---\ndescription: Go\n---\nGo", "skills/red-green/SKILL.md": "x"})

	inspection, err := NewSourceTreeDomain(root).InspectBundle("tdd")

	require.NoError(t, err)
	require.Len(t, inspection.Commands, 1)
	assert.Equal(t, "tdd--go", inspection.Commands[0].Command.GeneratedName(inspection.Commands[0].Bundle))
	require.Len(t, inspection.Skills, 1)
	assert.Equal(t, "red-green", inspection.Skills[0].Name)
}
