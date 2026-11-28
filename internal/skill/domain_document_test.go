package skill

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDocumentDomain_Fields(t *testing.T) {
	tests := []struct {
		name                string
		content             string
		expectedName        string
		expectedDescription string
		expectedError       error
	}{
		{
			name:                "reads name and description",
			content:             "---\nname: clarify\ndescription: Reach consensus\n---\nBody\n",
			expectedName:        "clarify",
			expectedDescription: "Reach consensus",
		},
		{
			name:                "no stated name",
			content:             "---\ndescription: Notes\n---\nBody\n",
			expectedDescription: "Notes",
		},
		{
			name:    "no frontmatter at all",
			content: "# Just text\n",
		},
		{
			name:    "empty frontmatter",
			content: "---\n---\nBody\n",
		},
		{
			name:          "unterminated frontmatter",
			content:       "---\nname: x\n",
			expectedError: ErrInvalidDocument,
		},
		{
			name:          "frontmatter that is not YAML",
			content:       "---\nname: [unclosed\n---\n",
			expectedError: ErrInvalidDocument,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			document, err := NewDocumentDomain([]byte(testCase.content))

			if testCase.expectedError != nil {
				assert.ErrorIs(t, err, testCase.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.expectedName, document.Name())
			assert.Equal(t, testCase.expectedName != "", document.HasStatedName())
			assert.Equal(t, testCase.expectedDescription, document.Description())
		})
	}
}

func TestDocumentDomain_WithName(t *testing.T) {
	tests := []struct {
		name            string
		content         string
		newName         string
		expectedContent string
	}{
		{
			name:            "a missing name is filled in and other keys are kept",
			content:         "---\ndescription: Notes\nlicense: MIT\n---\nBody\n",
			newName:         "my-notes",
			expectedContent: "---\nname: my-notes\ndescription: Notes\nlicense: MIT\n---\nBody\n",
		},
		{
			name:            "an existing name is replaced in place",
			content:         "---\ndescription: Commit\nname: commit\n---\nBody\n",
			newName:         "commit-alt",
			expectedContent: "---\ndescription: Commit\nname: commit-alt\n---\nBody\n",
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			document, err := NewDocumentDomain([]byte(testCase.content))
			require.NoError(t, err)
			name, err := NewNameVo(testCase.newName)
			require.NoError(t, err)

			renamed := document.WithName(name)

			assert.Equal(t, testCase.expectedContent, string(renamed.Bytes()))
			assert.Equal(t, testCase.newName, renamed.Name())
		})
	}
}

func TestDocumentDomain_Bytes(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{name: "a complete skill renders back unchanged", content: "---\nname: clarify\ndescription: Reach consensus\n---\nBody\n"},
		{name: "a document without frontmatter renders back unchanged", content: "Body only\n"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			document, err := NewDocumentDomain([]byte(testCase.content))
			require.NoError(t, err)

			assert.Equal(t, testCase.content, string(document.Bytes()))
		})
	}
}

func TestDocumentDomain_MentionedForeignTools(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		expected []string
	}{
		{name: "mentions Bash", body: "Use Bash to run tests.", expected: []string{"Bash (Claude Code)"}},
		{name: "mentions tools of two assistants", body: "Call run_command or apply_patch.", expected: []string{"apply_patch (Codex)", "run_command (Antigravity)"}},
		{name: "ordinary prose mentions nothing", body: "Read the file and write a summary.", expected: []string{}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			document, err := NewDocumentDomain([]byte("---\ndescription: x\n---\n" + testCase.body))
			require.NoError(t, err)

			assert.Equal(t, testCase.expected, document.MentionedForeignTools())
		})
	}
}
