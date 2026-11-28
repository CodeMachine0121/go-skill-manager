package tui

import (
	"context"
	"errors"
	"fmt"
	"io"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
)

// Run shows the screen until the developer quits.
func Run(ctx context.Context, dependencies Dependencies, input io.Reader, output io.Writer) error {
	program := tea.NewProgram(NewModel(ctx, dependencies), tea.WithContext(ctx), tea.WithInput(input), tea.WithOutput(output), tea.WithAltScreen())
	if _, err := program.Run(); err != nil {
		return fmt.Errorf("interactive screen: %w", err)
	}
	return nil
}

// ErrNoTerminal means the screen was asked for without a terminal to draw it on.
var ErrNoTerminal = errors.New("the interactive screen needs a terminal; use skillmgr ls instead")

// NewScreenCommand builds `skillmgr tui`; interactive reports whether a terminal is attached, and screen is the
// terminal output the screen draws on (unaltered, because the screen measures what it draws and abbreviates paths
// itself).
func NewScreenCommand(dependencies Dependencies, interactive bool, screen io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "tui",
		Short: "Open the interactive overview screen",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			if !interactive {
				return ErrNoTerminal
			}
			return Run(command.Context(), dependencies, command.InOrStdin(), screen)
		},
	}
}
