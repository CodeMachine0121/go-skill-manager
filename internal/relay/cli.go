package relay

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

// NewRelayCommand is `skillmgr relay <assistant> …`, run by an assistant, never by the developer.
func NewRelayCommand(useCase *RelayUseCase) *cobra.Command {
	request := RelayRequest{}
	command := &cobra.Command{
		Use:           "relay <assistant> [-- <command>]",
		Short:         "Run a plugin's automatic action for an assistant (used by assistants)",
		Hidden:        true,
		SilenceErrors: true,
		SilenceUsage:  true,
		Args:          cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, arguments []string) error {
			assistant, err := provider.NewAssistant(arguments[0])
			if err != nil {
				return err
			}
			request.Assistant = assistant
			if len(arguments) > 1 {
				request.Command = arguments[1]
			}
			input, err := io.ReadAll(cmd.InOrStdin())
			if err != nil {
				return fmt.Errorf("read the assistant's call: %w", err)
			}
			request.Input = input
			result, err := useCase.Relay(cmd.Context(), request)
			if err != nil {
				return err
			}
			_, _ = cmd.OutOrStdout().Write(result.Output)
			_, _ = cmd.ErrOrStderr().Write(result.Errors)
			if result.ExitCode != 0 {
				return ExitError{Code: result.ExitCode}
			}
			return nil
		},
	}
	command.Flags().StringVar(&request.Moment, "moment", "", "the author's moment, in Claude Code's words")
	command.Flags().StringVar(&request.Tools, "tools", "*", "the author's tool filter")
	command.Flags().StringVar(&request.PluginRoot, "plugin-root", "", "the plugin's folder in the library")
	command.Flags().BoolVar(&request.Deliver, "deliver", false, "deliver problems waiting for the next reply")
	return command
}
