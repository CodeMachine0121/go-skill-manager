package hub

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/mock"

	"github.com/CodeMachine0121/go-skill-manager/internal/terminal"
)

var (
	mockContext    = mock.Anything
	errGhostPlugin = fmt.Errorf("ghost %w", ErrUnknownPlugin)
)

// sddPlugins names clarify and prd as the skills of sdd-skills, and no other plugin.
func sddPlugins() *MockPluginSkills {
	plugins := new(MockPluginSkills)
	plugins.On("SkillsOf", mockContext, "sdd-skills").Return(PluginSkillsVo{Name: "sdd-skills", Skills: sddSkills()}, nil).Maybe()
	plugins.On("SkillsOf", mockContext, "ghost").Return(PluginSkillsVo{}, errGhostPlugin).Maybe()
	return plugins
}

// execute runs command with arguments; input non-empty answers its questions as a developer at the keyboard.
func execute(t *testing.T, build func(*terminal.Prompter) *cobra.Command, input string, arguments ...string) (string, error) {
	t.Helper()
	output := new(bytes.Buffer)
	prompter := terminal.NewPrompter(context.Background(), strings.NewReader(input), output, input != "")
	command := build(prompter)
	command.SetArgs(arguments)
	command.SetOut(output)
	command.SetErr(output)
	command.SilenceUsage = true
	err := command.ExecuteContext(context.Background())
	return output.String(), err
}
