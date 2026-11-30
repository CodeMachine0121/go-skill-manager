package relay

import "context"

// CommandVo is a shell command to run for an automatic action.
type CommandVo struct {
	Command     string
	Directory   string
	Environment []string
	Input       []byte
}

// CommandOutcomeVo is how a command ended.
type CommandOutcomeVo struct {
	ExitCode int
	Output   []byte
	Errors   []byte
}

// iCommandProxy runs shell commands.
type iCommandProxy interface {
	Run(ctx context.Context, command CommandVo) (CommandOutcomeVo, error)
}
