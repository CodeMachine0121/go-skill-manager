// Package cli assembles the root cobra command and the flags shared by every
// subcommand. Feature packages contribute their own subcommands.
package cli

import "github.com/spf13/cobra"

// NewRootCommand builds the top-level `skillmgr` command.
func NewRootCommand(request RootRequest) *cobra.Command {
	return &cobra.Command{
		Use:           "skillmgr",
		Short:         "Share one set of AI-agent skills across Claude Code, Codex and Antigravity",
		Long:          "skillmgr keeps every skill in ~/.skills and links it into each AI CLI's skill directory.",
		Version:       request.Version,
		SilenceUsage:  true,
		SilenceErrors: false,
	}
}
