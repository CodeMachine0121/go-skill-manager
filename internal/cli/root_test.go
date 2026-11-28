package cli

import (
	"bytes"
	"context"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewRootCommand(t *testing.T) {
	tests := []struct {
		name           string
		arguments      []string
		interactive    bool
		expectedOutput string
		expectedScreen bool
	}{
		{name: "prints the injected version", arguments: []string{"--version"}, expectedOutput: "skillmgr version 1.2.3\n"},
		{name: "opens the screen when started with no command at a keyboard", interactive: true, expectedScreen: true},
		{name: "prints help when started with no command and nobody at the keyboard", expectedOutput: "Usage:"},
		{name: "runs a registered command", arguments: []string{"hello"}, expectedOutput: "hi\n"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			output := new(bytes.Buffer)
			opened := false
			hello := &cobra.Command{Use: "hello", Run: func(command *cobra.Command, _ []string) { command.Println("hi") }}
			rootCommand := NewRootCommand(RootRequest{
				Version: "1.2.3", Interactive: testCase.interactive, Commands: []*cobra.Command{hello},
				OpenScreen: func(context.Context) error { opened = true; return nil },
			})
			rootCommand.SetOut(output)
			rootCommand.SetArgs(testCase.arguments)

			err := rootCommand.Execute()

			require.NoError(t, err)
			assert.Equal(t, testCase.expectedScreen, opened)
			assert.Contains(t, output.String(), testCase.expectedOutput)
		})
	}
}
