package cli

import (
	"context"

	"github.com/spf13/cobra"
)

// RootRequest carries what the composition root built for the root command.
type RootRequest struct {
	Version string
	// Commands are the subcommands to register.
	Commands []*cobra.Command
	// Interactive reports whether a person is at the keyboard.
	Interactive bool
	// OpenScreen starts the interactive screen; it runs when skillmgr is started with no command.
	OpenScreen func(ctx context.Context) error
}
