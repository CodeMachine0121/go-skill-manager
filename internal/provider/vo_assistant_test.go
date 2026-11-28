package provider

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewAssistant(t *testing.T) {
	tests := []struct {
		name              string
		value             string
		expected          Assistant
		expectedDisplay   string
		expectedNeedsName bool
		expectedError     error
	}{
		{name: "claude", value: "claude", expected: Claude, expectedDisplay: "Claude Code"},
		{name: "codex needs a stated name", value: "Codex", expected: Codex, expectedDisplay: "Codex", expectedNeedsName: true},
		{name: "antigravity with spaces", value: " antigravity ", expected: Antigravity, expectedDisplay: "Antigravity"},
		{name: "unknown assistant", value: "cursor", expectedError: ErrUnknownAssistant},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			assistant, err := NewAssistant(testCase.value)

			if testCase.expectedError != nil {
				assert.ErrorIs(t, err, testCase.expectedError)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, testCase.expected, assistant)
			assert.Equal(t, testCase.expectedDisplay, assistant.DisplayName())
			assert.Equal(t, testCase.expectedNeedsName, assistant.RequiresStatedName())
		})
	}
}
