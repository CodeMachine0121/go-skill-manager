// Command skillmgr keeps AI-agent skills in one library folder (~/.skills) and
// links them into Claude Code, Codex and Antigravity.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"runtime/debug"

	"golang.org/x/term"

	"github.com/CodeMachine0121/go-skill-manager/internal/relay"
)

// version is stamped at build time with -ldflags "-X main.version=..."; left empty, the module version Go
// recorded (as `go install ...@v1.2.3` does) is shown instead.
var version string

// main is the composition root: the only place that reads the process environment.
func main() {
	homeDirectory, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "skillmgr: cannot resolve home directory:", err)
		os.Exit(1)
	}
	moduleVersion := ""
	if build, ok := debug.ReadBuildInfo(); ok {
		moduleVersion = build.Main.Version
	}
	executable, err := os.Executable()
	if err != nil {
		executable = "skillmgr"
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	application, err := newApplication(applicationRequest{
		Context:       ctx,
		Version:       version,
		ModuleVersion: moduleVersion,
		HomeDirectory: homeDirectory,
		Input:         os.Stdin,
		Output:        os.Stdout,
		ErrorOutput:   os.Stderr,
		Interactive:   term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd())),
		GitExecutable: "git",
		Executable:    executable,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "skillmgr:", err)
		stop()
		os.Exit(1)
	}
	err = application.ExecuteContext(ctx)
	stop()
	var exit relay.ExitError
	if errors.As(err, &exit) {
		os.Exit(exit.Code)
	}
	if err != nil {
		os.Exit(1)
	}
}
