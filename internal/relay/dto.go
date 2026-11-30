package relay

import "github.com/CodeMachine0121/go-skill-manager/internal/provider"

// RelayRequest is one call an assistant makes to an automatic action.
type RelayRequest struct {
	Assistant provider.Assistant
	// Moment is the author's moment, in Claude Code's words.
	Moment string
	// Tools is the author's tool filter; "*" or empty is every tool.
	Tools      string
	PluginRoot string
	// Command is the author's command, its plugin-root references already expanded.
	Command string
	// Deliver asks for the problems queued for the assistant's conversation instead of running an action.
	Deliver bool
	// Input is what the assistant wrote to the call's standard input.
	Input []byte
}

// RelayResultDto is what to answer the assistant.
type RelayResultDto struct {
	Output   []byte
	Errors   []byte
	ExitCode int
}
