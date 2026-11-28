package skill

import (
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCommandDomain_ToDocument(t *testing.T) {
	tests := []struct {
		name                string
		commandName         string
		content             string
		expectedName        string
		expectedDescription string
		expectedBody        string
	}{
		{
			name:                "a slash command becomes a skill with its description",
			commandName:         "review",
			content:             "---\ndescription: Review the current change\nallowed-tools: Bash\n---\nLook at the diff.\n",
			expectedName:        "sdd-skills--review",
			expectedDescription: "Review the current change",
			expectedBody:        "Look at the diff.\n",
		},
		{
			name:                "typed input placeholders become prose",
			commandName:         "review",
			content:             "---\ndescription: Review\n---\nReview $ARGUMENTS then $1 and $ARGUMENTS[0] for $TICKET.\n",
			expectedName:        "sdd-skills--review",
			expectedDescription: "Review",
			expectedBody: "Act on the text the user wrote with the request.\n\nReview the text the user wrote with the request then the text the user wrote with the request " +
				"and the text the user wrote with the request for the text the user wrote with the request.\n",
		},
		{
			name:                "without a description the first line of text describes it",
			commandName:         "Deploy_Now",
			content:             "# Deploy the service\n\nSteps.\n",
			expectedName:        "sdd-skills--deploy-now",
			expectedDescription: "Deploy the service",
			expectedBody:        "# Deploy the service\n\nSteps.\n",
		},
		{
			name:                "an empty command still gets a description",
			commandName:         "noop",
			content:             "",
			expectedName:        "sdd-skills--noop",
			expectedDescription: "Run the noop command",
			expectedBody:        "",
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			command, err := NewCommandDomain(testCase.commandName, []byte(testCase.content))
			require.NoError(t, err)

			document, err := command.ToDocument("SDD Skills")

			require.NoError(t, err)
			assert.Equal(t, testCase.expectedName, document.Name())
			assert.Equal(t, testCase.expectedDescription, document.Description())
			parsed, err := NewDocumentDomain(document.Bytes())
			require.NoError(t, err)
			assert.Equal(t, testCase.expectedBody, parsed.body)
		})
	}
}

func TestCommandDomain_ToDocumentRefusesAnUnnameableBundle(t *testing.T) {
	command, err := NewCommandDomain("!!!", []byte("x"))
	require.NoError(t, err)

	_, err = command.ToDocument("???")

	assert.ErrorIs(t, err, ErrInvalidName)
}

func TestNewCommandDomain_RejectsBrokenFrontmatter(t *testing.T) {
	_, err := NewCommandDomain("bad", []byte("---\nname: [x\n---\n"))

	assert.ErrorIs(t, err, ErrInvalidDocument)
}

func TestCommandDomain_Fingerprint(t *testing.T) {
	original, err := NewCommandDomain("review", []byte("Review it"))
	require.NoError(t, err)
	same, err := NewCommandDomain("review", []byte("Review it"))
	require.NoError(t, err)
	edited, err := NewCommandDomain("review", []byte("Review it carefully"))
	require.NoError(t, err)

	assert.Equal(t, original.Fingerprint(), same.Fingerprint())
	assert.NotEqual(t, original.Fingerprint(), edited.Fingerprint())
}

func TestNewCommandFileDomain(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"commands/review.md": "---\ndescription: Review\n---\nLook.\n"})

	command, err := NewCommandFileDomain(filepath.Join(root, "commands/review.md"))
	_, missingErr := NewCommandFileDomain(filepath.Join(root, "commands/missing.md"))

	require.NoError(t, err)
	assert.Equal(t, "bundle--review", command.GeneratedName("bundle"))
	assert.Equal(t, "Review", command.Description())
	assert.ErrorIs(t, missingErr, fs.ErrNotExist)
}
