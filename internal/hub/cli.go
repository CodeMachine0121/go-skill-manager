package hub

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
	"github.com/CodeMachine0121/go-skill-manager/internal/terminal"
)

// NewLinkCommand builds `skillmgr link <skill> --to <assistants>`.
func NewLinkCommand(library *LibraryUseCase, catalog provider.CatalogDomain, prompter *terminal.Prompter) *cobra.Command {
	var to []string
	var dryRun bool
	command := &cobra.Command{
		Use:   "link <skill>",
		Short: "Give a library skill to assistants",
		Args:  cobra.ExactArgs(1),
		RunE: func(command *cobra.Command, arguments []string) error {
			assistants, err := chosenAssistants(to, catalog, prompter, "Give "+arguments[0]+" to:")
			if err != nil {
				return err
			}
			report, err := library.Connect(command.Context(), ConnectionRequest{Skill: arguments[0], Assistants: assistants, DryRun: dryRun})
			if err != nil {
				return err
			}
			NewReportPresenter(command.OutOrStdout()).Present(report)
			return nil
		},
	}
	command.Flags().StringSliceVar(&to, "to", nil, "assistants to give the skill to: claude, codex, antigravity or all")
	command.Flags().BoolVar(&dryRun, "dry-run", false, "show what would change without changing anything")
	return command
}

// NewUnlinkCommand builds `skillmgr unlink <skill> --from <assistants>`.
func NewUnlinkCommand(library *LibraryUseCase, catalog provider.CatalogDomain, prompter *terminal.Prompter) *cobra.Command {
	var from []string
	var dryRun bool
	command := &cobra.Command{
		Use:   "unlink <skill>",
		Short: "Take a library skill away from assistants; it stays in the library",
		Args:  cobra.ExactArgs(1),
		RunE: func(command *cobra.Command, arguments []string) error {
			assistants, err := chosenAssistants(from, catalog, prompter, "Take "+arguments[0]+" away from:")
			if err != nil {
				return err
			}
			report, err := library.Disconnect(command.Context(), DisconnectionRequest{Skill: arguments[0], Assistants: assistants, DryRun: dryRun})
			if err != nil {
				return err
			}
			NewReportPresenter(command.OutOrStdout()).Present(report)
			return nil
		},
	}
	command.Flags().StringSliceVar(&from, "from", nil, "assistants to take the skill from: claude, codex, antigravity or all")
	command.Flags().BoolVar(&dryRun, "dry-run", false, "show what would change without changing anything")
	return command
}

// NewRemoveCommand builds `skillmgr remove <skill>`.
func NewRemoveCommand(library *LibraryUseCase, prompter *terminal.Prompter) *cobra.Command {
	var restore, yes, dryRun bool
	command := &cobra.Command{
		Use:   "remove <skill>",
		Short: "Remove a skill from the library and from every assistant",
		Args:  cobra.ExactArgs(1),
		RunE: func(command *cobra.Command, arguments []string) error {
			name := arguments[0]
			confirmed := yes || restore || dryRun
			if !confirmed && prompter.Interactive() {
				answer, err := prompter.Confirm(fmt.Sprintf("Remove %s from the library and from every assistant?", name), false)
				if err != nil {
					return err
				}
				if !answer {
					fmt.Fprintln(command.OutOrStdout(), "Nothing changed.")
					return nil
				}
				confirmed = true
			}
			report, err := library.Remove(command.Context(), RemovalRequest{Skill: name, Restore: restore, Confirmed: confirmed, DryRun: dryRun})
			if errors.Is(err, ErrConfirmationRequired) {
				return fmt.Errorf("%w (run again with --yes)", err)
			}
			if err != nil {
				return err
			}
			NewReportPresenter(command.OutOrStdout()).Present(report)
			return nil
		},
	}
	command.Flags().BoolVar(&restore, "restore", false, "return the skill to the assistant it came from instead of deleting it")
	command.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	command.Flags().BoolVar(&dryRun, "dry-run", false, "show what would change without changing anything")
	return command
}

// NewSyncCommand builds `skillmgr sync`.
func NewSyncCommand(library *LibraryUseCase) *cobra.Command {
	var dryRun bool
	command := &cobra.Command{
		Use:   "sync",
		Short: "Rebuild skills made from slash commands and repair connections",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			report, err := library.Repair(command.Context(), RepairRequest{DryRun: dryRun})
			if err != nil {
				return err
			}
			NewReportPresenter(command.OutOrStdout()).Present(report)
			return nil
		},
	}
	command.Flags().BoolVar(&dryRun, "dry-run", false, "show what would change without changing anything")
	return command
}

func chosenAssistants(values []string, catalog provider.CatalogDomain, prompter *terminal.Prompter, question string) ([]provider.Assistant, error) {
	if len(values) > 0 {
		return provider.NewAssistants(values)
	}
	if !prompter.Interactive() {
		return nil, terminal.ErrChoiceRequired
	}
	return prompter.ChooseAssistants(question, catalog.Assistants(), nil)
}
