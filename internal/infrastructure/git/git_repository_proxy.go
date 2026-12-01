// Package git downloads repositories with the git command-line tool.
package git

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"github.com/CodeMachine0121/go-skill-manager/internal/gitimport"
)

// commitPattern recognises a full commit hash given as the ref to check out.
var commitPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)

// GitRepositoryProxy runs the git executable.
type GitRepositoryProxy struct {
	executable string
}

// NewGitRepositoryProxy uses the given git executable ("git" to find it on PATH).
func NewGitRepositoryProxy(executable string) *GitRepositoryProxy {
	return &GitRepositoryProxy{executable: executable}
}

// Clone clones url at ref into destination and returns the checked-out commit. With history the clone is a
// whole one, history and remote included, ready to be kept as it is; without, only the commit is fetched, enough to
// read the files. Git never asks for credentials: HTTPS prompts are off and SSH runs in batch mode unless
// GIT_SSH_COMMAND is already set.
func (proxy *GitRepositoryProxy) Clone(ctx context.Context, url, ref, destination string, history bool) (string, error) {
	if commitPattern.MatchString(ref) {
		return proxy.cloneCommit(ctx, url, ref, destination, history)
	}
	arguments := []string{"clone", "--quiet"}
	if !history {
		arguments = append(arguments, "--depth", "1")
	}
	if ref != "" {
		arguments = append(arguments, "--branch", ref)
	}
	arguments = append(arguments, "--", url, destination)
	if _, reason, err := proxy.run(ctx, arguments...); err != nil {
		return "", fmt.Errorf("%w: %s (git: %s)", gitimport.ErrRepositoryUnreachable, url, reason)
	}
	commit, reason, err := proxy.run(ctx, "-C", destination, "rev-parse", "HEAD")
	if err != nil {
		return "", fmt.Errorf("%w: %s (git could not read the commit: %s)", gitimport.ErrRepositoryUnreachable, url, reason)
	}
	return commit, nil
}

// Head returns the commit the repository at directory has checked out.
func (proxy *GitRepositoryProxy) Head(ctx context.Context, directory string) (string, error) {
	commit, reason, err := proxy.run(ctx, "-C", directory, "rev-parse", "HEAD")
	if err != nil {
		return "", fmt.Errorf("%w: %s (git could not read the commit: %s)", gitimport.ErrRepositoryUnreadable, directory, reason)
	}
	return commit, nil
}

// cloneCommit checks out one commit. With history it clones the whole repository first; without, it fetches just
// that commit when the server allows it, otherwise the whole history.
func (proxy *GitRepositoryProxy) cloneCommit(ctx context.Context, url, commit, destination string, history bool) (string, error) {
	if history {
		if _, reason, err := proxy.run(ctx, "clone", "--quiet", "--no-checkout", "--", url, destination); err != nil {
			return "", fmt.Errorf("%w: %s (git: %s)", gitimport.ErrRepositoryUnreachable, url, reason)
		}
	} else {
		if _, reason, err := proxy.run(ctx, "init", "--quiet", destination); err != nil {
			return "", fmt.Errorf("%w: %s (git: %s)", gitimport.ErrRepositoryUnreachable, url, reason)
		}
		if _, _, err := proxy.run(ctx, "-C", destination, "fetch", "--quiet", "--depth", "1", "--", url, commit); err != nil {
			if _, reason, err := proxy.run(ctx, "-C", destination, "fetch", "--quiet", "--", url); err != nil {
				return "", fmt.Errorf("%w: %s (git: %s)", gitimport.ErrRepositoryUnreachable, url, reason)
			}
		}
	}
	if _, reason, err := proxy.run(ctx, "-C", destination, "checkout", "--quiet", commit); err != nil {
		return "", fmt.Errorf("%w: %s (git could not check out %s: %s)", gitimport.ErrRepositoryUnreachable, url, commit, reason)
	}
	return commit, nil
}

// run executes git and returns its output; on failure it also returns the most telling line git printed.
func (proxy *GitRepositoryProxy) run(ctx context.Context, arguments ...string) (string, string, error) {
	command := exec.CommandContext(ctx, proxy.executable, arguments...)
	command.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=true")
	if os.Getenv("GIT_SSH_COMMAND") == "" {
		command.Env = append(command.Env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
	}
	var output, errorOutput bytes.Buffer
	command.Stdout = &output
	command.Stderr = &errorOutput
	if err := command.Run(); err != nil {
		return "", firstLine(errorOutput.String(), err.Error()), err
	}
	return strings.TrimSpace(output.String()), "", nil
}

// firstLine is the first non-empty line of text, or fallback when there is none.
func firstLine(text, fallback string) string {
	for _, line := range strings.Split(text, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			return trimmed
		}
	}
	return fallback
}
