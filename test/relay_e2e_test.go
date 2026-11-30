package test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEndToEnd_RelayEndsWithTheAuthorsExitCode(t *testing.T) {
	home := t.TempDir()
	command := exec.Command(binary, "relay", "codex", "--moment", "PreToolUse", "--tools", "Bash", "--plugin-root", home,
		"--", `printf '%s' "$CLAUDE_PLUGIN_ROOT" >&2; exit 2`)
	command.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "GOCOVERDIR=" + os.Getenv("GOCOVERDIR")}
	command.Stdin = strings.NewReader(`{"tool_name":"Bash","cwd":"` + home + `"}`)
	var errorOutput bytes.Buffer
	command.Stderr = &errorOutput

	err := command.Run()

	var exitError *exec.ExitError
	require.True(t, errors.As(err, &exitError))
	assert.Equal(t, 2, exitError.ExitCode())
	assert.Equal(t, home, errorOutput.String(), "only the author's report reaches the assistant")
}
