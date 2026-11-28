// Command skillmgr keeps AI-agent skills in one hub directory and links them
// into Claude Code, Codex and Antigravity CLI.
package main

import (
	"fmt"
	"os"

	"github.com/CodeMachine0121/skill-manager/internal/cli"
)

// version is overridden at build time with -ldflags "-X main.version=...".
var version = "dev"

// main is the composition root: it is the only place that resolves the home
// directory and wires concrete implementations into use cases and commands.
func main() {
	homeDirectory, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "skillmgr: cannot resolve home directory:", err)
		os.Exit(1)
	}

	rootCommand := cli.NewRootCommand(cli.RootRequest{
		Version:       version,
		HomeDirectory: homeDirectory,
	})
	if err := rootCommand.Execute(); err != nil {
		os.Exit(1)
	}
}
