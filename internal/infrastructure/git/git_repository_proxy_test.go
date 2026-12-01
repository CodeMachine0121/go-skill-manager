package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/gitimport"
)

func runGit(t *testing.T, directory string, arguments ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", directory}, arguments...)...)
	command.Env = append(os.Environ(), "GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com", "GIT_CONFIG_GLOBAL=/dev/null")
	output, err := command.CombinedOutput()
	require.NoError(t, err, string(output))
	return string(output)
}

func newRepository(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	work := filepath.Join(root, "work")
	require.NoError(t, os.MkdirAll(filepath.Join(work, "skills", "react"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(work, "skills", "react", "SKILL.md"), []byte("---\nname: react\ndescription: React\n---\n"), 0o644))
	runGit(t, work, "init", "--quiet", "--initial-branch=main")
	runGit(t, work, "add", ".")
	runGit(t, work, "commit", "--quiet", "-m", "initial")
	runGit(t, work, "branch", "v2")
	commit := runGit(t, work, "rev-parse", "HEAD")
	return "file://" + work, commit[:len(commit)-1]
}

func TestGitRepositoryProxy_Clone(t *testing.T) {
	url, commit := newRepository(t)
	tests := []struct {
		name    string
		ref     string
		history bool
	}{
		{name: "default branch", ref: ""},
		{name: "a named branch", ref: "v2"},
		{name: "the default branch with its history", ref: "", history: true},
		{name: "a named branch with its history", ref: "v2", history: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			destination := filepath.Join(t.TempDir(), "clone")

			cloned, err := NewGitRepositoryProxy("git").Clone(context.Background(), url, testCase.ref, destination, testCase.history)

			require.NoError(t, err)
			assert.Equal(t, commit, cloned)
			assert.FileExists(t, filepath.Join(destination, "skills", "react", "SKILL.md"))
		})
	}
}

func TestGitRepositoryProxy_CloneFailures(t *testing.T) {
	url, _ := newRepository(t)
	tests := []struct {
		name       string
		executable string
		url        string
		ref        string
	}{
		{name: "a repository that does not exist", executable: "git", url: "file:///nowhere/at/all.git"},
		{name: "a branch that does not exist", executable: "git", url: url, ref: "missing"},
		{name: "git is not installed", executable: "/nonexistent/git", url: url},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := NewGitRepositoryProxy(testCase.executable).Clone(context.Background(), testCase.url, testCase.ref, filepath.Join(t.TempDir(), "clone"), false)

			assert.ErrorIs(t, err, gitimport.ErrRepositoryUnreachable)
		})
	}
}

func TestGitRepositoryProxy_CommitCannotBeRead(t *testing.T) {
	url, _ := newRepository(t)
	script := filepath.Join(t.TempDir(), "fake-git")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\ncase \"$1\" in clone) exec git \"$@\";; *) exit 3;; esac\n"), 0o755))

	_, err := NewGitRepositoryProxy(script).Clone(context.Background(), url, "", filepath.Join(t.TempDir(), "clone"), false)

	assert.ErrorIs(t, err, gitimport.ErrRepositoryUnreachable)
	assert.ErrorContains(t, err, "git could not read the commit")
}

func TestGitRepositoryProxy_NeverPromptsOverSSH(t *testing.T) {
	url, _ := newRepository(t)
	tests := []struct {
		name     string
		ownValue string
		expected string
	}{
		{name: "batch mode by default", ownValue: "", expected: "ssh -o BatchMode=yes"},
		{name: "the developer's own setting is kept", ownValue: "ssh -i ~/.ssh/work", expected: "ssh -i ~/.ssh/work"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Setenv("GIT_SSH_COMMAND", testCase.ownValue)
			record := filepath.Join(t.TempDir(), "ssh-command")
			script := filepath.Join(t.TempDir(), "recording-git")
			require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s' \"$GIT_SSH_COMMAND\" > "+record+"\nexec git \"$@\"\n"), 0o755))

			_, err := NewGitRepositoryProxy(script).Clone(context.Background(), url, "", filepath.Join(t.TempDir(), "clone"), false)

			require.NoError(t, err)
			content, err := os.ReadFile(record)
			require.NoError(t, err)
			assert.Equal(t, testCase.expected, string(content))
		})
	}
}

func TestGitRepositoryProxy_UnreachableMessageLeadsWithTheReason(t *testing.T) {
	_, err := NewGitRepositoryProxy("git").Clone(context.Background(), "file:///nowhere/team/repo.git", "", filepath.Join(t.TempDir(), "clone"), false)

	require.Error(t, err)
	assert.Regexp(t, `^the repository could not be reached: file:///nowhere/team/repo.git \(git: fatal: .+\)$`, err.Error())
	assert.NotContains(t, err.Error(), "\n")
}

func TestFirstLine(t *testing.T) {
	assert.Equal(t, "fatal: no", firstLine("\n  \nfatal: no\nmore", "fallback"))
	assert.Equal(t, "fallback", firstLine(" \n", "fallback"))
}

func TestGitRepositoryProxy_CloneAtACommit(t *testing.T) {
	url, first := newRepository(t)
	work := url[len("file://"):]
	require.NoError(t, os.WriteFile(filepath.Join(work, "skills", "react", "SKILL.md"), []byte("second\n"), 0o644))
	runGit(t, work, "commit", "--quiet", "-am", "second")
	for _, history := range []bool{false, true} {
		destination := filepath.Join(t.TempDir(), "clone")

		cloned, err := NewGitRepositoryProxy("git").Clone(context.Background(), url, first, destination, history)

		require.NoError(t, err)
		assert.Equal(t, first, cloned)
		content, err := os.ReadFile(filepath.Join(destination, "skills", "react", "SKILL.md"))
		require.NoError(t, err)
		assert.Equal(t, "---\nname: react\ndescription: React\n---\n", string(content))
	}
}

func TestGitRepositoryProxy_CloneWithHistoryKeepsTheWholeRepository(t *testing.T) {
	url, first := newRepository(t)
	work := url[len("file://"):]
	require.NoError(t, os.WriteFile(filepath.Join(work, "skills", "react", "SKILL.md"), []byte("second\n"), 0o644))
	runGit(t, work, "commit", "--quiet", "-am", "second")
	destination := filepath.Join(t.TempDir(), "clone")

	_, err := NewGitRepositoryProxy("git").Clone(context.Background(), url, "", destination, true)

	require.NoError(t, err)
	assert.Equal(t, "2\n", runGit(t, destination, "rev-list", "--count", "HEAD"))
	assert.Equal(t, url+"\n", runGit(t, destination, "remote", "get-url", "origin"))
	assert.Contains(t, runGit(t, destination, "log", "--format=%H"), first)
}

func TestGitRepositoryProxy_Head(t *testing.T) {
	url, commit := newRepository(t)
	destination := filepath.Join(t.TempDir(), "clone")
	_, err := NewGitRepositoryProxy("git").Clone(context.Background(), url, "", destination, true)
	require.NoError(t, err)

	head, err := NewGitRepositoryProxy("git").Head(context.Background(), destination)

	require.NoError(t, err)
	assert.Equal(t, commit, head)

	_, err = NewGitRepositoryProxy("git").Head(context.Background(), t.TempDir())

	assert.ErrorIs(t, err, gitimport.ErrRepositoryUnreadable)
}

func TestGitRepositoryProxy_CloneAtACommitFailures(t *testing.T) {
	url, _ := newRepository(t)
	tests := []struct {
		name        string
		url         string
		destination func(t *testing.T) string
	}{
		{name: "a repository that does not exist", url: "file:///nowhere/at/all.git", destination: func(t *testing.T) string { return filepath.Join(t.TempDir(), "clone") }},
		{name: "a commit the repository does not have", url: url, destination: func(t *testing.T) string { return filepath.Join(t.TempDir(), "clone") }},
		{name: "a destination that cannot be created", url: url, destination: func(t *testing.T) string {
			file := filepath.Join(t.TempDir(), "file")
			require.NoError(t, os.WriteFile(file, []byte("x"), 0o644))
			return filepath.Join(file, "clone")
		}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := NewGitRepositoryProxy("git").Clone(context.Background(), testCase.url, "0123456789abcdef0123456789abcdef01234567", testCase.destination(t), false)

			assert.ErrorIs(t, err, gitimport.ErrRepositoryUnreachable)
		})
	}
}
