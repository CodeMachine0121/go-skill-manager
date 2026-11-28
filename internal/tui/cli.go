package tui

import (
	"context"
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

// NewScreenCommand builds `skillmgr tui`.
func NewScreenCommand(dependencies Dependencies) *cobra.Command {
	return &cobra.Command{
		Use:   "tui",
		Short: "Open the interactive overview screen",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			return Run(command.Context(), dependencies, command.InOrStdin(), command.OutOrStdout())
		},
	}
}
