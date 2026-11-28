package cli

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewRootCommand(t *testing.T) {
	tests := []struct {
		name           string
		arguments      []string
		expectedOutput string
	}{
		{
			name:           "prints the injected version",
			arguments:      []string{"--version"},
			expectedOutput: "skillmgr version 1.2.3\n",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			output := new(bytes.Buffer)
			rootCommand := NewRootCommand(RootRequest{Version: "1.2.3", HomeDirectory: t.TempDir()})
			rootCommand.SetOut(output)
			rootCommand.SetArgs(testCase.arguments)

			err := rootCommand.Execute()

			require.NoError(t, err)
			assert.Equal(t, testCase.expectedOutput, output.String())
		})
	}
}
