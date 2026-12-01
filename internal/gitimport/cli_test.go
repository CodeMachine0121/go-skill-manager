package gitimport

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/terminal"
)

func runRegroup(t *testing.T, env environment, prompter *terminal.Prompter, arguments ...string) error {
	t.Helper()
	command := NewRegroupCommand(env.useCase, prompter)
	command.SetOut(new(bytes.Buffer))
	command.SetArgs(arguments)
	return command.ExecuteContext(context.Background())
}

func TestRegroupCommand_Failures(t *testing.T) {
	fromCollection := hub.OriginVo{Type: hub.OriginRepository, Repository: repositoryURL, Subpath: "skills/react-best-practices"}

	t.Run("a broken registry", func(t *testing.T) {
		env := newEnvironment(t)
		writeTree(t, env.library+"/"+hub.MetadataDirectory, map[string]string{"registry.json": "{broken"})

		err := runRegroup(t, env, terminal.NewPrompter(context.Background(), strings.NewReader(""), new(bytes.Buffer), false))

		assert.Error(t, err)
	})
	t.Run("interrupted while asked to confirm", func(t *testing.T) {
		env := newEnvironment(t)
		heldAlone(t, env, "react-best-practices", fromCollection)
		env.serves(t, "", commitOne, collection())
		interrupted, cancel := context.WithCancel(context.Background())
		cancel()

		err := runRegroup(t, env, terminal.NewPrompter(interrupted, strings.NewReader(""), new(bytes.Buffer), true))

		assert.ErrorIs(t, err, terminal.ErrInterrupted)
	})
	t.Run("the move fails", func(t *testing.T) {
		env := newEnvironment(t)
		heldAlone(t, env, "react-best-practices", fromCollection)
		env.serves(t, "", commitOne, collection())
		env.git.On("Clone", mock.Anything, repositoryURL, "", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			writeTree(t, args.String(3), collection())
			require.NoError(t, os.Chmod(env.library, 0o555))
		}).Return(commitOne, nil).Once()
		t.Cleanup(func() { _ = os.Chmod(env.library, 0o755) })

		err := runRegroup(t, env, terminal.NewPrompter(context.Background(), strings.NewReader(""), new(bytes.Buffer), false), "--yes")

		assert.ErrorIs(t, err, hub.ErrChangeFailed)
	})
}

func TestUpdateCommand_LeavesOutTheNewSkillsNamed(t *testing.T) {
	env := newEnvironment(t)
	importTwoClone(t, env)
	env.servesClone(t, commitTwo, withAdded())
	command := NewUpdateCommand(env.useCase, terminal.NewPrompter(context.Background(), strings.NewReader(""), new(bytes.Buffer), false))
	output := new(bytes.Buffer)
	command.SetOut(output)
	command.SetArgs([]string{"--keep", "--skip", "brand-new"})

	require.NoError(t, command.ExecuteContext(context.Background()))

	assert.Contains(t, output.String(), "brand-new is new in agent-skills and was left out")
	assert.Contains(t, output.String(), "second-new is new in agent-skills and was added")
	assert.NotContains(t, env.saved(t).Skills, "brand-new")
	assert.Contains(t, env.saved(t).Plugins["agent-skills"].Offered, "skills/brand-new", "a skill left out is not offered again")
}
