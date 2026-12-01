// Package cli assembles the root cobra command and the commands that span
// several features. Feature packages contribute their own subcommands.
package cli

import "github.com/spf13/cobra"

// NewRootCommand builds the top-level `skillmgr` command. Started with no command, it opens the interactive
// screen when a person is at the keyboard and prints help otherwise.
func NewRootCommand(request RootRequest) *cobra.Command {
	root := &cobra.Command{
		Use:   "skillmgr",
		Short: "Share one set of AI-agent skills across Claude Code, Codex and Antigravity",
		Long: "skillmgr keeps every skill once in ~/.skills and links it into each AI assistant's skill folder.\n" +
			"Run it without a command in a terminal to open the interactive screen.",
		Version:       request.Version,
		SilenceUsage:  true,
		SilenceErrors: false,
		Args:          cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			if request.Interactive && request.OpenScreen != nil {
				return request.OpenScreen(command.Context())
			}
			return command.Help()
		},
	}
	root.AddCommand(request.Commands...)
	return root
}
