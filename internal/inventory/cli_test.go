package inventory

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

func TestListCommand_OutputFailures(t *testing.T) {
	tests := []struct {
		name      string
		arguments []string
	}{
		{name: "table output", arguments: []string{}},
		{name: "JSON output", arguments: []string{"--json"}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := newEnvironment(t)
			env.admit(t, "clarify", skillFile("clarify"), false)
			command := NewListCommand(env.useCase)
			command.SetOut(failingWriter{})
			command.SetErr(failingWriter{})
			command.SetArgs(testCase.arguments)

			err := command.Execute()

			assert.Error(t, err)
		})
	}
}
