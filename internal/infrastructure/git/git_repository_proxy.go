// Package git downloads repositories with the git command-line tool.
package git

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/CodeMachine0121/skill-manager/internal/gitimport"
)

// GitRepositoryProxy runs the git executable.
type GitRepositoryProxy struct {
	executable string
}

// NewGitRepositoryProxy uses the given git executable ("git" to find it on PATH).
func NewGitRepositoryProxy(executable string) *GitRepositoryProxy {
	return &GitRepositoryProxy{executable: executable}
}

// Clone makes a shallow clone of url at ref into destination and returns the checked-out commit. Git never asks
// for credentials: HTTPS prompts are off and SSH runs in batch mode unless GIT_SSH_COMMAND is already set.
func (proxy *GitRepositoryProxy) Clone(ctx context.Context, url, ref, destination string) (string, error) {
	arguments := []string{"clone", "--quiet", "--depth", "1"}
	if ref != "" {
		arguments = append(arguments, "--branch", ref)
	}
	arguments = append(arguments, "--", url, destination)
	if _, err := proxy.run(ctx, arguments...); err != nil {
		return "", fmt.Errorf("%s: %s: %w", url, err.Error(), gitimport.ErrRepositoryUnreachable)
	}
	commit, err := proxy.run(ctx, "-C", destination, "rev-parse", "HEAD")
	if err != nil {
		return "", fmt.Errorf("read commit of %s: %s: %w", url, err.Error(), gitimport.ErrRepositoryUnreachable)
	}
	return commit, nil
}

func (proxy *GitRepositoryProxy) run(ctx context.Context, arguments ...string) (string, error) {
	command := exec.CommandContext(ctx, proxy.executable, arguments...)
	command.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=true")
	if os.Getenv("GIT_SSH_COMMAND") == "" {
		command.Env = append(command.Env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
	}
	var output, errorOutput bytes.Buffer
	command.Stdout = &output
	command.Stderr = &errorOutput
	if err := command.Run(); err != nil {
		message := strings.TrimSpace(errorOutput.String())
		if message == "" {
			message = err.Error()
		}
		return "", fmt.Errorf("git %s: %s", arguments[0], message)
	}
	return strings.TrimSpace(output.String()), nil
}
