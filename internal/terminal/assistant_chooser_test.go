package terminal

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

func TestPrompter_ChooseAssistants(t *testing.T) {
	all := []provider.Assistant{provider.Claude, provider.Codex, provider.Antigravity}
	tests := []struct {
		name          string
		input         string
		interactive   bool
		expected      []provider.Assistant
		expectedError error
	}{
		{name: "keeps the preselected origin", input: "\n", interactive: true, expected: []provider.Assistant{provider.Claude}},
		{name: "adds the other two", input: "1,2,3\n", interactive: true, expected: all},
		{name: "nobody at the keyboard keeps the preselection", interactive: false, expected: []provider.Assistant{provider.Claude}},
		{name: "nobody answers", input: "", interactive: true, expectedError: ErrChoiceRequired},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			output := new(bytes.Buffer)
			prompter := NewPrompter(context.Background(), strings.NewReader(testCase.input), output, testCase.interactive)

			chosen, err := prompter.ChooseAssistants("Link to:", all, []provider.Assistant{provider.Claude})

			if testCase.expectedError != nil {
				assert.ErrorIs(t, err, testCase.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.expected, chosen)
			if testCase.interactive {
				assert.Contains(t, output.String(), "[x] 1) Claude Code\n  [ ] 2) Codex\n  [ ] 3) Antigravity\n")
			}
		})
	}
}
