package terminal

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrompter_Select(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		interactive   bool
		expected      int
		expectedError error
	}{
		{name: "picks the second option", input: "2\n", interactive: true, expected: 1},
		{name: "asks again after an invalid answer", input: "9\nx\n1\n", interactive: true, expected: 0},
		{name: "a last answer without a newline", input: "2", interactive: true, expected: 1},
		{name: "nobody answers", input: "", interactive: true, expectedError: ErrChoiceRequired},
		{name: "nobody at the keyboard, even with input waiting", input: "1\n", interactive: false, expectedError: ErrChoiceRequired},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			output := new(bytes.Buffer)
			prompter := NewPrompter(context.Background(), strings.NewReader(testCase.input), output, testCase.interactive)

			choice, err := prompter.Select("Which commit?", []string{"Claude Code", "Codex"})

			if testCase.expectedError != nil {
				assert.ErrorIs(t, err, testCase.expectedError)
				if !testCase.interactive {
					assert.Empty(t, output.String())
				}
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.expected, choice)
			assert.Contains(t, output.String(), "  1) Claude Code\n  2) Codex\n")
		})
	}
}

func TestPrompter_MultiSelect(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		interactive   bool
		expected      []bool
		expectedError error
	}{
		{name: "enter keeps the preselection", input: "\n", interactive: true, expected: []bool{true, false, false}},
		{name: "numbers choose exactly those", input: "2, 3\n", interactive: true, expected: []bool{false, true, true}},
		{name: "a chooses all", input: "a\n", interactive: true, expected: []bool{true, true, true}},
		{name: "n chooses none", input: "N\n", interactive: true, expected: []bool{false, false, false}},
		{name: "asks again after an invalid answer", input: "7\nzero\n3\n", interactive: true, expected: []bool{false, false, true}},
		{name: "nobody answers", input: "", interactive: true, expectedError: ErrChoiceRequired},
		{name: "nobody at the keyboard keeps the preselection", interactive: false, expected: []bool{true, false, false}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			output := new(bytes.Buffer)
			prompter := NewPrompter(context.Background(), strings.NewReader(testCase.input), output, testCase.interactive)

			chosen, err := prompter.MultiSelect("Link to:", []string{"Claude Code", "Codex", "Antigravity"}, []bool{true, false, false})

			if testCase.expectedError != nil {
				assert.ErrorIs(t, err, testCase.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.expected, chosen)
			if testCase.interactive {
				assert.Contains(t, output.String(), "  [x] 1) Claude Code\n  [ ] 2) Codex\n")
			}
		})
	}
}

func TestPrompter_Confirm(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		interactive   bool
		defaultAnswer bool
		expected      bool
		expectedHint  string
		expectedError error
	}{
		{name: "enter takes the default yes", input: "\n", interactive: true, defaultAnswer: true, expected: true, expectedHint: "[Y/n]"},
		{name: "enter takes the default no", input: "\n", interactive: true, expected: false, expectedHint: "[y/N]"},
		{name: "yes", input: "yes\n", interactive: true, expected: true, expectedHint: "[y/N]"},
		{name: "no after an unclear answer", input: "maybe\nn\n", interactive: true, defaultAnswer: true, expected: false, expectedHint: "[Y/n]"},
		{name: "nobody answers", input: "", interactive: true, expectedError: ErrChoiceRequired},
		{name: "nobody at the keyboard takes the default", interactive: false, defaultAnswer: true, expected: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			output := new(bytes.Buffer)
			prompter := NewPrompter(context.Background(), strings.NewReader(testCase.input), output, testCase.interactive)

			answer, err := prompter.Confirm("Apply?", testCase.defaultAnswer)

			if testCase.expectedError != nil {
				assert.ErrorIs(t, err, testCase.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.expected, answer)
			assert.Contains(t, output.String(), testCase.expectedHint)
		})
	}
}

func TestPrompter_Ask(t *testing.T) {
	answer, err := NewPrompter(context.Background(), strings.NewReader(" o \n"), new(bytes.Buffer), true).Ask("choose")
	_, nobodyErr := NewPrompter(context.Background(), strings.NewReader(""), new(bytes.Buffer), false).Ask("choose")

	require.NoError(t, err)
	assert.Equal(t, "o", answer)
	assert.ErrorIs(t, nobodyErr, ErrChoiceRequired)
	assert.True(t, NewPrompter(context.Background(), strings.NewReader(""), new(bytes.Buffer), true).Interactive())
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("broken terminal") }

func TestPrompter_BrokenInput(t *testing.T) {
	_, err := NewPrompter(context.Background(), failingReader{}, new(bytes.Buffer), true).Confirm("Apply?", true)

	assert.ErrorIs(t, err, ErrChoiceRequired)
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

func TestTableWriter(t *testing.T) {
	output := new(bytes.Buffer)
	table := NewTableWriter(output)
	table.Row("SKILL", "CLAUDE", "CODEX")
	table.Row("react-best-practices", "✓", "·")

	require.NoError(t, table.Flush())
	assert.Equal(t, "SKILL                 CLAUDE  CODEX\nreact-best-practices  ✓       ·\n", output.String())

	broken := NewTableWriter(failingWriter{})
	broken.Row("x")
	assert.Error(t, broken.Flush())
}

func TestPrompter_InterruptWhileWaiting(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	reader, writer := io.Pipe()
	defer writer.Close()
	prompter := NewPrompter(ctx, reader, new(bytes.Buffer), true)
	answered := make(chan error, 1)

	go func() {
		_, err := prompter.Confirm("Apply?", true)
		answered <- err
	}()
	cancel()

	select {
	case err := <-answered:
		assert.ErrorIs(t, err, ErrInterrupted)
	case <-time.After(2 * time.Second):
		t.Fatal("the question kept waiting after the interrupt")
	}
}

func TestPrompter_InterruptedWhileInputIsWaitingToBeRead(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	prompter := NewPrompter(ctx, strings.NewReader("1\n2\n"), new(bytes.Buffer), true)

	first, err := prompter.Ask("first")
	require.NoError(t, err)
	cancel()
	_, interrupted := prompter.Ask("second")

	assert.Equal(t, "1", first)
	assert.ErrorIs(t, interrupted, ErrInterrupted)
}

func TestPrompter_AnInterruptionWinsOverTheEndOfInput(t *testing.T) {
	interrupted, cancel := context.WithCancel(context.Background())
	prompter := NewPrompter(interrupted, strings.NewReader(""), new(bytes.Buffer), true)
	_, endOfInput := prompter.Confirm("Go on?", true)
	require.ErrorIs(t, endOfInput, ErrChoiceRequired, "the input has ended")
	cancel()

	for range 200 {
		_, err := prompter.Confirm("Go on?", true)

		require.ErrorIs(t, err, ErrInterrupted, "an interruption and the end of input are both there; the interruption wins")
	}
}
