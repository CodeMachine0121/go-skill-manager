package terminal

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// ErrChoiceRequired means a choice is needed but nobody can be asked.
var ErrChoiceRequired = errors.New("a choice is needed but there is nobody to ask; pass it as a flag")

// Prompter asks the developer questions on a terminal. When nobody is at the keyboard it never blocks: questions
// with a safe default return that default, and questions without one fail with ErrChoiceRequired.
type Prompter struct {
	reader      *bufio.Reader
	writer      io.Writer
	interactive bool
}

// NewPrompter reads answers from in and writes questions to out.
func NewPrompter(in io.Reader, out io.Writer, interactive bool) *Prompter {
	return &Prompter{reader: bufio.NewReader(in), writer: out, interactive: interactive}
}

// Interactive reports whether a person can answer.
func (prompter *Prompter) Interactive() bool {
	return prompter.interactive
}

// Select asks for exactly one option and returns its index.
func (prompter *Prompter) Select(question string, options []string) (int, error) {
	if !prompter.interactive {
		return 0, ErrChoiceRequired
	}
	for {
		fmt.Fprintln(prompter.writer, question)
		for index, option := range options {
			fmt.Fprintf(prompter.writer, "  %d) %s\n", index+1, option)
		}
		fmt.Fprint(prompter.writer, "choose › ")
		answer, err := prompter.readLine()
		if err != nil {
			return 0, err
		}
		if choice, err := strconv.Atoi(answer); err == nil && choice >= 1 && choice <= len(options) {
			return choice - 1, nil
		}
	}
}

// MultiSelect asks for any number of options. Enter keeps the preselection; numbers (for example "1,3") choose
// exactly those; "a" chooses all and "n" none. Without a person the preselection is returned.
func (prompter *Prompter) MultiSelect(question string, options []string, preselected []bool) ([]bool, error) {
	chosen := append([]bool{}, preselected...)
	if !prompter.interactive {
		return chosen, nil
	}
	for {
		fmt.Fprintln(prompter.writer, question)
		for index, option := range options {
			mark := " "
			if chosen[index] {
				mark = "x"
			}
			fmt.Fprintf(prompter.writer, "  [%s] %d) %s\n", mark, index+1, option)
		}
		fmt.Fprint(prompter.writer, "numbers, a = all, n = none, enter = keep › ")
		answer, err := prompter.readLine()
		if err != nil {
			return nil, err
		}
		if selection, ok := parseSelection(answer, chosen); ok {
			return selection, nil
		}
	}
}

// Confirm asks a yes/no question. Enter, or nobody to ask, gives defaultAnswer.
func (prompter *Prompter) Confirm(question string, defaultAnswer bool) (bool, error) {
	if !prompter.interactive {
		return defaultAnswer, nil
	}
	hint := "[y/N]"
	if defaultAnswer {
		hint = "[Y/n]"
	}
	for {
		fmt.Fprintf(prompter.writer, "%s %s ", question, hint)
		answer, err := prompter.readLine()
		if err != nil {
			return false, err
		}
		switch strings.ToLower(answer) {
		case "":
			return defaultAnswer, nil
		case "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		}
	}
}

// Ask asks for one line of text.
func (prompter *Prompter) Ask(question string) (string, error) {
	if !prompter.interactive {
		return "", ErrChoiceRequired
	}
	fmt.Fprint(prompter.writer, question+" ")
	return prompter.readLine()
}

func (prompter *Prompter) readLine() (string, error) {
	line, err := prompter.reader.ReadString('\n')
	if err != nil && (line == "" || !errors.Is(err, io.EOF)) {
		return "", ErrChoiceRequired
	}
	return strings.TrimSpace(line), nil
}

func parseSelection(answer string, current []bool) ([]bool, bool) {
	selection := make([]bool, len(current))
	switch strings.ToLower(answer) {
	case "":
		return current, true
	case "a":
		for index := range selection {
			selection[index] = true
		}
		return selection, true
	case "n":
		return selection, true
	}
	for _, part := range strings.FieldsFunc(answer, func(r rune) bool { return r == ',' || r == ' ' }) {
		choice, err := strconv.Atoi(part)
		if err != nil || choice < 1 || choice > len(current) {
			return nil, false
		}
		selection[choice-1] = true
	}
	return selection, true
}
