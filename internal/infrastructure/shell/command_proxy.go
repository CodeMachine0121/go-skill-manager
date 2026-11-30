// Package shell runs commands through the system shell.
package shell

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/CodeMachine0121/go-skill-manager/internal/relay"
)

// CommandProxy runs commands with sh -c.
type CommandProxy struct{}

// NewCommandProxy builds the proxy.
func NewCommandProxy() CommandProxy {
	return CommandProxy{}
}

// Run runs the command and reports its exit code and output; a command that cannot start is an error.
func (proxy CommandProxy) Run(ctx context.Context, command relay.CommandVo) (relay.CommandOutcomeVo, error) {
	process := exec.CommandContext(ctx, "sh", "-c", command.Command)
	process.Dir = command.Directory
	process.Env = append(os.Environ(), command.Environment...)
	process.Stdin = bytes.NewReader(command.Input)
	var output, errorOutput bytes.Buffer
	process.Stdout = &output
	process.Stderr = &errorOutput
	err := process.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return relay.CommandOutcomeVo{ExitCode: exit.ExitCode(), Output: output.Bytes(), Errors: errorOutput.Bytes()}, nil
	}
	if err != nil {
		return relay.CommandOutcomeVo{}, fmt.Errorf("run %q: %w", command.Command, err)
	}
	return relay.CommandOutcomeVo{Output: output.Bytes(), Errors: errorOutput.Bytes()}, nil
}
