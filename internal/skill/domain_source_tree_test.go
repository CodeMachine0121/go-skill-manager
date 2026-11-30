package skill

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSourceTreeDomain_Inspect(t *testing.T) {
	tests := []struct {
		name             string
		files            map[string]string
		expectedKind     SourceKind
		expectedBundle   string
		expectedSkills   []string
		expectedCommands []string
		expectedExcluded []string
	}{
		{
			name:           "a repository that is itself one skill",
			files:          map[string]string{"SKILL.md": "x", "scripts/a.sh": "x"},
			expectedKind:   SourceKindSingle,
			expectedSkills: []string{"."},
		},
		{
			name: "a skill collection under skills/",
			files: map[string]string{
				"skills/alpha/SKILL.md": "x", "skills/beta/SKILL.md": "x", "README.md": "x",
				"node_modules/dep/SKILL.md": "x", ".git/x/SKILL.md": "x",
			},
			expectedKind:   SourceKindCollection,
			expectedSkills: []string{"skills/alpha", "skills/beta"},
		},
		{
			name:           "skills three levels deep are found, four are not",
			files:          map[string]string{".claude/skills/deep/SKILL.md": "x", "a/b/c/too-deep/SKILL.md": "x"},
			expectedKind:   SourceKindCollection,
			expectedSkills: []string{".claude/skills/deep"},
		},
		{
			name: "an assistant bundle with skills, commands and parts that are not taken",
			files: map[string]string{
				".claude-plugin/plugin.json": `{"name":"sdd-skills"}`,
				"skills/prd/SKILL.md":        "x",
				"commands/review.md":         "---\ndescription: Review\n---\nx",
				"commands/notes.txt":         "x",
				"hooks/hooks.json":           "{}",
				".mcp.json":                  "{}",
				"agents/helper.md":           "x",
			},
			expectedKind:     SourceKindBundle,
			expectedBundle:   "sdd-skills",
			expectedSkills:   []string{"skills/prd"},
			expectedCommands: []string{"review"},
			expectedExcluded: []string{ExcludedHooks, ExcludedToolServers, ExcludedHelperAgents},
		},
		{
			name:           "a bundle manifest without a name is named after its folder",
			files:          map[string]string{"plugin.json": `{}`, "skills/a/SKILL.md": "x"},
			expectedKind:   SourceKindBundle,
			expectedBundle: "<root>",
			expectedSkills: []string{"skills/a"},
		},
		{
			name:             "a bundle with nothing to take",
			files:            map[string]string{"gemini-extension.json": `{"name":"ext"}`, ".lsp.json": "{}", "output-styles/x.md": "x"},
			expectedKind:     SourceKindNone,
			expectedBundle:   "ext",
			expectedExcluded: []string{ExcludedLanguageServers, ExcludedOutputStyles},
		},
		{
			name: "a marketplace of bundles",
			files: map[string]string{
				".claude-plugin/marketplace.json": `{"plugins":[{"source":"./plugins/one"},{"source":"./plugins/missing"},{"source":{"repo":"x/y"}}]}`,
				"plugins/one/skills/a/SKILL.md":   "x",
				"plugins/one/commands/go.md":      "Go",
				"plugins/one/hooks.json":          "{}",
			},
			expectedKind:     SourceKindMarketplace,
			expectedSkills:   []string{"plugins/one/skills/a"},
			expectedCommands: []string{"go"},
			expectedExcluded: []string{ExcludedHooks},
		},
		{
			name:         "a marketplace with nothing usable",
			files:        map[string]string{".agents/plugins/marketplace.json": `{"plugins":[]}`},
			expectedKind: SourceKindNone,
		},
		{
			name: "a marketplace that only lists remote plugins falls back to the bundle beside it",
			files: map[string]string{
				".claude-plugin/marketplace.json": `{"plugins":[{"name":"sdd-skills","source":{"source":"url","url":"https://github.com/x/y.git"}}]}`,
				".claude-plugin/plugin.json":      `{"name":"sdd-skills"}`,
				"skills/prd/SKILL.md":             "x",
				"skills/commit/SKILL.md":          "x",
				"hooks/hooks.json":                "{}",
			},
			expectedKind:     SourceKindBundle,
			expectedBundle:   "sdd-skills",
			expectedSkills:   []string{"skills/commit", "skills/prd"},
			expectedExcluded: []string{ExcludedHooks},
		},
		{
			name: "a marketplace that only lists remote plugins falls back to the skills in the repository",
			files: map[string]string{
				".agents/plugins/marketplace.json": `{"plugins":[{"source":{"source":"github","repo":"x/y"}}]}`,
				"skills/a/SKILL.md":                "x",
			},
			expectedKind:   SourceKindCollection,
			expectedSkills: []string{"skills/a"},
		},
		{
			name:           "an unreadable marketplace file is ignored",
			files:          map[string]string{".claude-plugin/marketplace.json": `not json`, "skills/a/SKILL.md": "x"},
			expectedKind:   SourceKindCollection,
			expectedSkills: []string{"skills/a"},
		},
		{
			name:         "a repository with no skills",
			files:        map[string]string{"README.md": "x", "src/main.go": "x"},
			expectedKind: SourceKindNone,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			root := t.TempDir()
			writeTree(t, root, testCase.files)

			inspection, err := NewSourceTreeDomain(root).Inspect()

			require.NoError(t, err)
			assert.Equal(t, testCase.expectedKind, inspection.Kind)
			expectedBundle := testCase.expectedBundle
			if expectedBundle == "<root>" {
				expectedBundle = filepath.Base(root)
			}
			assert.Equal(t, expectedBundle, inspection.Bundle)
			skills := []string{}
			for _, found := range inspection.Skills {
				relative, err := filepath.Rel(root, found.Path)
				require.NoError(t, err)
				skills = append(skills, filepath.ToSlash(relative))
			}
			assert.ElementsMatch(t, testCase.expectedSkills, skills)
			commands := []string{}
			for _, found := range inspection.Commands {
				commands = append(commands, found.Name)
			}
			assert.ElementsMatch(t, testCase.expectedCommands, commands)
			assert.Equal(t, len(testCase.expectedExcluded), len(inspection.Excluded))
			assert.ElementsMatch(t, testCase.expectedExcluded, inspection.Excluded)
		})
	}
}

func TestSourceTreeDomain_InspectRejectsMissingOrFile(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "file")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o644))

	_, missingErr := NewSourceTreeDomain(filepath.Join(root, "missing")).Inspect()
	_, fileErr := NewSourceTreeDomain(file).Inspect()

	assert.Error(t, missingErr)
	assert.Error(t, fileErr)
}

func TestSourceTreeDomain_InspectRejectsBrokenCommand(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"plugin.json": `{"name":"b"}`, "commands/bad.md": "---\nname: [x\n---\n"})

	_, err := NewSourceTreeDomain(root).Inspect()

	assert.ErrorIs(t, err, ErrInvalidDocument)
}
