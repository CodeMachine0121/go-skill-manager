package terminal

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHomeAbbreviatingWriter(t *testing.T) {
	tests := []struct {
		name     string
		home     string
		input    string
		expected string
	}{
		{name: "paths under home", home: "/home/dev", input: "move /home/dev/.claude/skills/x into /home/dev/.skills/x\n",
			expected: "move ~/.claude/skills/x into ~/.skills/x\n"},
		{name: "a sibling folder is left alone", home: "/home/dev", input: "/home/dev-old/notes and /home/developer\n",
			expected: "/home/dev-old/notes and /home/developer\n"},
		{name: "a home given with a trailing slash", home: "/home/dev/", input: "/home/dev/.skills\n", expected: "~/.skills\n"},
		{name: "text without paths", home: "/home/dev", input: "Everything is in order\n", expected: "Everything is in order\n"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			output := new(bytes.Buffer)

			written, err := NewHomeAbbreviatingWriter(output, testCase.home).Write([]byte(testCase.input))

			require.NoError(t, err)
			assert.Equal(t, len(testCase.input), written)
			assert.Equal(t, testCase.expected, output.String())
		})
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

func TestHomeAbbreviatingWriter_Failure(t *testing.T) {
	written, err := NewHomeAbbreviatingWriter(brokenWriter{}, "/home/dev").Write([]byte("x"))

	assert.Equal(t, 0, written)
	assert.ErrorContains(t, err, "write output")
}
