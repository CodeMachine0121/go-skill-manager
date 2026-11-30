package shell

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/relay"
)

func TestCommandProxy_Run(t *testing.T) {
	directory := t.TempDir()
	proxy := NewCommandProxy()

	outcome, err := proxy.Run(context.Background(), relay.CommandVo{
		Command: `cat; printf "%s|%s" "$PLUGIN" "$(pwd -P)"; echo oops >&2; exit 2`, Directory: directory,
		Environment: []string{"PLUGIN=sdd"}, Input: []byte("in:"),
	})

	require.NoError(t, err)
	assert.Equal(t, 2, outcome.ExitCode)
	assert.Contains(t, string(outcome.Output), "in:sdd|")
	assert.Equal(t, "oops\n", string(outcome.Errors))

	outcome, err = proxy.Run(context.Background(), relay.CommandVo{Command: "echo fine", Directory: directory})
	require.NoError(t, err)
	assert.Equal(t, relay.CommandOutcomeVo{Output: []byte("fine\n"), Errors: []byte{}}, outcome)

	_, err = proxy.Run(context.Background(), relay.CommandVo{Command: "true", Directory: "/no/such/folder"})
	assert.Error(t, err)
}
