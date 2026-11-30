package relay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

type authorPayloadVo struct {
	SessionID string `json:"session_id"`
	Event     string `json:"hook_event_name"`
	ToolName  string `json:"tool_name"`
	Prompt    string `json:"prompt"`
	ToolInput struct {
		FilePath string `json:"file_path"`
		Command  string `json:"command"`
	} `json:"tool_input"`
}

func payloadOf(t *testing.T, command CommandVo) authorPayloadVo {
	t.Helper()
	var payload authorPayloadVo
	require.NoError(t, json.Unmarshal(command.Input, &payload))
	return payload
}

func antigravityCall(cwd, tool string, args map[string]string) []byte {
	content, _ := json.Marshal(map[string]any{"conversationId": "c/1", "cwd": cwd, "lastUserInput": "hello",
		"toolCall": map[string]any{"name": tool, "args": args}})
	return content
}

func TestRelayUseCase_AntigravityQueuesFeedbackAfterAToolUntilTheNextReply(t *testing.T) {
	cwd := t.TempDir()
	queue := filepath.Join(t.TempDir(), "relay")
	commands := new(MockCommandProxy)
	commands.On("Run", mock.Anything, mock.Anything).Return(CommandOutcomeVo{ExitCode: 2, Errors: []byte("fix A\n")}, nil).Once()
	useCase := NewRelayUseCase(commands, queue)
	call := antigravityCall(cwd, "write_to_file", map[string]string{"TargetFile": "docs/PRD.md"})

	result, err := useCase.Relay(context.Background(), RelayRequest{Assistant: provider.Antigravity, Moment: provider.MomentPostToolUse,
		Tools: "Write|Edit", PluginRoot: "/lib/sdd", Command: "review", Input: call})

	require.NoError(t, err)
	assert.Equal(t, "{}", string(result.Output))
	assert.Zero(t, result.ExitCode)
	run := commands.Calls[0].Arguments.Get(1).(CommandVo)
	payload := payloadOf(t, run)
	assert.Equal(t, "Write", payload.ToolName)
	assert.Equal(t, filepath.Join(cwd, "docs/PRD.md"), payload.ToolInput.FilePath)
	assert.Equal(t, "PostToolUse", payload.Event)
	assert.Equal(t, "c/1", payload.SessionID)
	assert.Equal(t, []string{"CLAUDE_PLUGIN_ROOT=/lib/sdd"}, run.Environment)
	assert.Equal(t, cwd, run.Directory)
	assert.Equal(t, "review", run.Command)

	delivered, err := useCase.Relay(context.Background(), RelayRequest{Assistant: provider.Antigravity, Deliver: true, Input: call})
	require.NoError(t, err)
	assert.Contains(t, string(delivered.Output), `"systemMessage":"Automatic actions reported after your last tool use:\nfix A"`)
	again, err := useCase.Relay(context.Background(), RelayRequest{Assistant: provider.Antigravity, Deliver: true, Input: call})
	require.NoError(t, err)
	assert.Equal(t, "{}", string(again.Output))
}

func TestRelayUseCase_AntigravityAnswers(t *testing.T) {
	tests := []struct {
		name     string
		moment   string
		tool     string
		outcome  CommandOutcomeVo
		expected string
	}{
		{name: "a refused tool is denied", moment: provider.MomentPreToolUse, tool: "run_command",
			outcome: CommandOutcomeVo{ExitCode: 2, Errors: []byte("no")}, expected: `{"decision":"deny","reason":"no"}`},
		{name: "an accepted tool is left to the usual permission", moment: provider.MomentPreToolUse, tool: "run_command",
			expected: `{"decision":"ask"}`},
		{name: "a refused prompt stops the turn", moment: provider.MomentUserPromptSubmit,
			outcome:  CommandOutcomeVo{ExitCode: 2, Errors: []byte("stop")},
			expected: `{"injectSteps":[{"errorMessage":{"userMessage":"stop"}}],"terminationBehavior":"terminate"}`},
		{name: "context for a prompt", moment: provider.MomentUserPromptSubmit, outcome: CommandOutcomeVo{Output: []byte("ctx")},
			expected: `{"injectSteps":[{"systemMessage":{"systemMessage":"ctx"}}]}`},
		{name: "context at session start", moment: provider.MomentSessionStart, outcome: CommandOutcomeVo{Output: []byte("hi")},
			expected: `{"injectSteps":[{"systemMessage":{"systemMessage":"hi"}}]}`},
		{name: "nothing said at session start", moment: provider.MomentSessionStart, expected: `{}`},
		{name: "a refused stop keeps going", moment: provider.MomentStop, outcome: CommandOutcomeVo{ExitCode: 2, Errors: []byte("more")},
			expected: `{"decision":"continue","reason":"more"}`},
		{name: "an accepted stop stops", moment: provider.MomentStop, expected: `{}`},
		{name: "after a tool without problems", moment: provider.MomentPostToolUse, tool: "edit_file", expected: `{}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			commands := new(MockCommandProxy)
			commands.On("Run", mock.Anything, mock.Anything).Return(test.outcome, nil)
			useCase := NewRelayUseCase(commands, t.TempDir())

			result, err := useCase.Relay(context.Background(), RelayRequest{Assistant: provider.Antigravity, Moment: test.moment,
				Tools: "*", PluginRoot: "/lib/sdd", Command: "x", Input: antigravityCall("", test.tool, map[string]string{"CommandLine": "ls"})})

			require.NoError(t, err)
			assert.JSONEq(t, test.expected, string(result.Output))
			run := commands.Calls[0].Arguments.Get(1).(CommandVo)
			assert.Equal(t, "/lib/sdd", run.Directory, "no working folder: run in the plugin's folder")
			if test.moment == provider.MomentUserPromptSubmit {
				assert.Equal(t, "hello", payloadOf(t, run).Prompt)
			}
			if test.tool == "run_command" {
				assert.Equal(t, "Bash", payloadOf(t, run).ToolName)
				assert.Equal(t, "ls", payloadOf(t, run).ToolInput.Command)
			}
		})
	}
}

func TestRelayUseCase_AntigravityToolTheFilterLeavesOut(t *testing.T) {
	commands := new(MockCommandProxy)
	useCase := NewRelayUseCase(commands, t.TempDir())

	result, err := useCase.Relay(context.Background(), RelayRequest{Assistant: provider.Antigravity, Moment: provider.MomentPreToolUse,
		Tools: "Write|Edit", Command: "x", Input: antigravityCall("", "browser_open", nil)})

	require.NoError(t, err)
	assert.JSONEq(t, `{"decision":"ask"}`, string(result.Output))
	commands.AssertNotCalled(t, "Run", mock.Anything, mock.Anything)
}

func TestRelayUseCase_CodexHandsTheAuthorOneCallPerPatchedFile(t *testing.T) {
	cwd := t.TempDir()
	patch := "*** Begin Patch\n*** Add File: a.md\n+x\n*** Update File: b.md\n@@\n*** Delete File: c.md\n*** End Patch"
	input, _ := json.Marshal(map[string]any{"session_id": "s", "cwd": cwd, "hook_event_name": "PostToolUse",
		"tool_name": "apply_patch", "tool_input": map[string]string{"command": patch}})
	commands := new(MockCommandProxy)
	commands.On("Run", mock.Anything, mock.MatchedBy(func(command CommandVo) bool { return bytes.Contains(command.Input, []byte("a.md")) })).
		Return(CommandOutcomeVo{ExitCode: 2, Errors: []byte("fix a\n")}, nil)
	commands.On("Run", mock.Anything, mock.Anything).Return(CommandOutcomeVo{Output: []byte("ok")}, nil)
	useCase := NewRelayUseCase(commands, t.TempDir())

	result, err := useCase.Relay(context.Background(), RelayRequest{Assistant: provider.Codex, Moment: provider.MomentPostToolUse,
		Tools: "Write|Edit", PluginRoot: "/lib/sdd", Command: "review", Input: input})

	require.NoError(t, err)
	require.Len(t, commands.Calls, 2)
	first, second := payloadOf(t, commands.Calls[0].Arguments.Get(1).(CommandVo)), payloadOf(t, commands.Calls[1].Arguments.Get(1).(CommandVo))
	assert.Equal(t, []string{"Write", filepath.Join(cwd, "a.md")}, []string{first.ToolName, first.ToolInput.FilePath})
	assert.Equal(t, []string{"Edit", filepath.Join(cwd, "b.md")}, []string{second.ToolName, second.ToolInput.FilePath})
	assert.Equal(t, 2, result.ExitCode)
	assert.Equal(t, "fix a\n", string(result.Errors))
}

func TestRelayUseCase_CodexOtherTools(t *testing.T) {
	input, _ := json.Marshal(map[string]any{"tool_name": "Bash", "tool_input": map[string]string{"command": "ls"}})

	t.Run("a tool the filter lets through runs unchanged", func(t *testing.T) {
		commands := new(MockCommandProxy)
		commands.On("Run", mock.Anything, mock.Anything).Return(CommandOutcomeVo{ExitCode: 1, Output: []byte("o")}, nil)
		result, err := NewRelayUseCase(commands, t.TempDir()).Relay(context.Background(),
			RelayRequest{Assistant: provider.Codex, Moment: provider.MomentPreToolUse, Tools: "Bash", Command: "x", Input: input})
		require.NoError(t, err)
		assert.JSONEq(t, string(input), string(commands.Calls[0].Arguments.Get(1).(CommandVo).Input))
		assert.Equal(t, RelayResultDto{Output: []byte("o"), ExitCode: 1}, result)
	})
	t.Run("a tool the filter leaves out does not run", func(t *testing.T) {
		commands := new(MockCommandProxy)
		result, err := NewRelayUseCase(commands, t.TempDir()).Relay(context.Background(),
			RelayRequest{Assistant: provider.Codex, Moment: provider.MomentPreToolUse, Tools: "Write", Command: "x", Input: input})
		require.NoError(t, err)
		assert.Equal(t, RelayResultDto{}, result)
		commands.AssertNotCalled(t, "Run", mock.Anything, mock.Anything)
	})
}

func TestRelayUseCase_Failures(t *testing.T) {
	boom := errors.New("cannot start")
	tests := []struct {
		name    string
		request RelayRequest
		err     error
	}{
		{name: "Claude Code needs no relay", request: RelayRequest{Assistant: provider.Claude}, err: ErrUnsupportedAssistant},
		{name: "an unreadable Antigravity call", request: RelayRequest{Assistant: provider.Antigravity, Input: []byte("{")}, err: ErrUnreadableCall},
		{name: "an unreadable Codex call", request: RelayRequest{Assistant: provider.Codex, Input: []byte("{")}, err: ErrUnreadableCall},
		{name: "an Antigravity command that cannot start", request: RelayRequest{Assistant: provider.Antigravity, Moment: provider.MomentStop,
			Input: []byte("{}")}, err: boom},
		{name: "a Codex command that cannot start", request: RelayRequest{Assistant: provider.Codex, Tools: "*",
			Input: []byte(`{"tool_name":"Bash"}`)}, err: boom},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			commands := new(MockCommandProxy)
			commands.On("Run", mock.Anything, mock.Anything).Return(CommandOutcomeVo{}, boom)
			_, err := NewRelayUseCase(commands, t.TempDir()).Relay(context.Background(), test.request)
			assert.ErrorIs(t, err, test.err)
		})
	}
}

func TestToolFilterDomain(t *testing.T) {
	assert.True(t, NewToolFilterDomain("").Matches("Anything"))
	assert.True(t, NewToolFilterDomain("Write|Edit").Matches("Edit"))
	assert.False(t, NewToolFilterDomain("Write|Edit").Matches("WriteMore"))
	assert.True(t, NewToolFilterDomain("mcp__.*").Matches("mcp__fs__read"))
	assert.True(t, NewToolFilterDomain("(").Matches("("), "a filter that is no pattern matches itself")
}

func TestNewRelayCommand(t *testing.T) {
	commands := new(MockCommandProxy)
	commands.On("Run", mock.Anything, mock.Anything).Return(CommandOutcomeVo{ExitCode: 2, Errors: []byte("bad")}, nil)
	command := NewRelayCommand(NewRelayUseCase(commands, t.TempDir()))
	var output, errorOutput bytes.Buffer
	command.SetOut(&output)
	command.SetErr(&errorOutput)
	command.SetIn(strings.NewReader(`{"tool_name":"Bash"}`))
	command.SetArgs([]string{"codex", "--moment", "PreToolUse", "--tools", "Bash", "--plugin-root", "/lib/sdd", "--", "check"})

	err := command.Execute()

	var exit ExitError
	require.ErrorAs(t, err, &exit)
	assert.Equal(t, 2, exit.Code)
	assert.Equal(t, "exit status 2", exit.Error())
	assert.Equal(t, "bad", errorOutput.String())
	assert.Equal(t, "check", commands.Calls[0].Arguments.Get(1).(CommandVo).Command)

	command.SetArgs([]string{"nobody"})
	assert.ErrorIs(t, command.Execute(), provider.ErrUnknownAssistant)
}

func TestRelayUseCase_QueueFailures(t *testing.T) {
	call := antigravityCall("", "write_to_file", nil)
	failing := func(t *testing.T) *MockCommandProxy {
		t.Helper()
		commands := new(MockCommandProxy)
		commands.On("Run", mock.Anything, mock.Anything).Return(CommandOutcomeVo{ExitCode: 2, Errors: []byte("fix")}, nil)
		return commands
	}
	post := RelayRequest{Assistant: provider.Antigravity, Moment: provider.MomentPostToolUse, Tools: "*", Command: "x", Input: call}

	t.Run("the queue folder cannot be created", func(t *testing.T) {
		queue := filepath.Join(t.TempDir(), "file")
		require.NoError(t, os.WriteFile(queue, nil, 0o644))
		_, err := NewRelayUseCase(failing(t), queue).Relay(context.Background(), post)
		assert.Error(t, err)
	})
	t.Run("the queue cannot be written", func(t *testing.T) {
		queue := t.TempDir()
		require.NoError(t, os.Chmod(queue, 0o555))
		t.Cleanup(func() { _ = os.Chmod(queue, 0o755) })
		_, err := NewRelayUseCase(failing(t), queue).Relay(context.Background(), post)
		assert.Error(t, err)
	})
	t.Run("the delivered problems cannot be cleared", func(t *testing.T) {
		queue := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(queue, "c_1.txt"), []byte("fix"), 0o644))
		require.NoError(t, os.Chmod(queue, 0o555))
		t.Cleanup(func() { _ = os.Chmod(queue, 0o755) })
		_, err := NewRelayUseCase(new(MockCommandProxy), queue).Relay(context.Background(),
			RelayRequest{Assistant: provider.Antigravity, Deliver: true, Input: call})
		assert.Error(t, err)
	})
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("closed") }

func TestNewRelayCommand_Failures(t *testing.T) {
	command := NewRelayCommand(NewRelayUseCase(new(MockCommandProxy), t.TempDir()))
	command.SetIn(failingReader{})
	command.SetArgs([]string{"codex"})
	assert.Error(t, command.Execute(), "stdin cannot be read")

	command = NewRelayCommand(NewRelayUseCase(new(MockCommandProxy), t.TempDir()))
	command.SetIn(strings.NewReader("{"))
	command.SetArgs([]string{"codex"})
	assert.ErrorIs(t, command.Execute(), ErrUnreadableCall)

	commands := new(MockCommandProxy)
	commands.On("Run", mock.Anything, mock.Anything).Return(CommandOutcomeVo{Output: []byte("{}")}, nil)
	command = NewRelayCommand(NewRelayUseCase(commands, t.TempDir()))
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetIn(strings.NewReader(`{}`))
	command.SetArgs([]string{"antigravity", "--moment", "Stop"})
	require.NoError(t, command.Execute())
	assert.Equal(t, "{}", output.String())
}
