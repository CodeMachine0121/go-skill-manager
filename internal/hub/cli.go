package hub

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
	"github.com/CodeMachine0121/go-skill-manager/internal/terminal"
)

// NewLinkCommand builds `skillmgr link <skill> --to <assistants>` and `skillmgr link --plugin <plugin> --to <assistants>`.
func NewLinkCommand(library *LibraryUseCase, plugins iPluginSkills, catalog provider.CatalogDomain, prompter *terminal.Prompter) *cobra.Command {
	var to []string
	var plugin string
	var dryRun bool
	command := &cobra.Command{
		Use:   "link [<skill>] [--plugin <plugin>]",
		Short: "Give a library skill, or every skill of a plugin, to assistants",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(command *cobra.Command, arguments []string) error {
			skills, wholePlugin, err := chosenPlugin(command.Context(), arguments, plugin, plugins)
			if err != nil {
				return err
			}
			subject := skills.Name
			if !wholePlugin {
				subject = arguments[0]
			}
			assistants, err := chosenAssistants(to, catalog, prompter, "Give "+subject+" to:")
			if err != nil {
				return err
			}
			var report ChangeReportDto
			if wholePlugin {
				report, err = library.ConnectSkills(command.Context(), SkillsConnectionRequest{Skills: skills.Skills, Assistants: assistants, DryRun: dryRun})
			} else {
				report, err = library.Connect(command.Context(), ConnectionRequest{Skill: subject, Assistants: assistants, DryRun: dryRun})
			}
			if err != nil {
				return err
			}
			if wholePlugin && len(report.Changes) == 0 && len(report.Skipped) == 0 {
				fmt.Fprintln(command.OutOrStdout(), assistantsSubject(assistants, "already has", "already have")+" every skill of "+subject)
			}
			NewReportPresenter(command.OutOrStdout()).Present(report)
			return nil
		},
	}
	command.Flags().StringSliceVar(&to, "to", nil, "assistants to give the skill to: claude, codex, antigravity or all")
	command.Flags().StringVar(&plugin, "plugin", "", "give every skill of this plugin instead of one skill")
	command.Flags().BoolVar(&dryRun, "dry-run", false, "show what would change without changing anything")
	return command
}

// NewUnlinkCommand builds `skillmgr unlink <skill> --from <assistants>` and `skillmgr unlink --plugin <plugin> --from <assistants>`.
func NewUnlinkCommand(library *LibraryUseCase, plugins iPluginSkills, catalog provider.CatalogDomain, prompter *terminal.Prompter) *cobra.Command {
	var from []string
	var plugin string
	var dryRun bool
	command := &cobra.Command{
		Use:   "unlink [<skill>] [--plugin <plugin>]",
		Short: "Take a library skill, or every skill of a plugin, away from assistants; they stay in the library",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(command *cobra.Command, arguments []string) error {
			skills, wholePlugin, err := chosenPlugin(command.Context(), arguments, plugin, plugins)
			if err != nil {
				return err
			}
			subject := skills.Name
			if !wholePlugin {
				subject = arguments[0]
			}
			assistants, err := chosenAssistants(from, catalog, prompter, "Take "+subject+" away from:")
			if err != nil {
				return err
			}
			var report ChangeReportDto
			if wholePlugin {
				report, err = library.DisconnectSkills(command.Context(), SkillsDisconnectionRequest{Skills: skills.Skills, Assistants: assistants, DryRun: dryRun})
			} else {
				report, err = library.Disconnect(command.Context(), DisconnectionRequest{Skill: subject, Assistants: assistants, DryRun: dryRun})
			}
			if err != nil {
				return err
			}
			if wholePlugin && len(report.Changes) == 0 && len(report.Notes) == 0 {
				fmt.Fprintln(command.OutOrStdout(), assistantsSubject(assistants, "has", "have")+" no skill of "+subject)
			}
			NewReportPresenter(command.OutOrStdout()).Present(report)
			return nil
		},
	}
	command.Flags().StringSliceVar(&from, "from", nil, "assistants to take the skill from: claude, codex, antigravity or all")
	command.Flags().StringVar(&plugin, "plugin", "", "take away every skill of this plugin instead of one skill")
	command.Flags().BoolVar(&dryRun, "dry-run", false, "show what would change without changing anything")
	return command
}

// NewRemoveCommand builds `skillmgr remove <skill>` and `skillmgr remove --plugin <plugin>`.
func NewRemoveCommand(library *LibraryUseCase, plugins iPluginSkills, prompter *terminal.Prompter) *cobra.Command {
	var restore, yes, dryRun bool
	var plugin string
	command := &cobra.Command{
		Use:   "remove [<skill>] [--plugin <plugin>]",
		Short: "Remove a skill, or every skill of a plugin, from the library and from every assistant",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(command *cobra.Command, arguments []string) error {
			skills, wholePlugin, err := chosenPlugin(command.Context(), arguments, plugin, plugins)
			if err != nil {
				return err
			}
			if wholePlugin && restore {
				return ErrRestorePlugin
			}
			question := ""
			if wholePlugin {
				question = fmt.Sprintf("Remove the %d skills of %s from the library and from every assistant?", len(skills.Skills), skills.Name)
			} else {
				question = fmt.Sprintf("Remove %s from the library and from every assistant?", arguments[0])
			}
			confirmed := yes || restore || dryRun
			if !confirmed && prompter.Interactive() {
				answer, err := prompter.Confirm(question, false)
				if err != nil {
					return err
				}
				if !answer {
					fmt.Fprintln(command.OutOrStdout(), "Nothing changed.")
					return nil
				}
				confirmed = true
			}
			var report ChangeReportDto
			if wholePlugin {
				report, err = library.RemoveSkills(command.Context(), SkillsRemovalRequest{Skills: skills.Skills, Confirmed: confirmed, DryRun: dryRun})
			} else {
				report, err = library.Remove(command.Context(), RemovalRequest{Skill: arguments[0], Restore: restore, Confirmed: confirmed, DryRun: dryRun})
			}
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
	command.Flags().StringVar(&plugin, "plugin", "", "remove every skill of this plugin instead of one skill")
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
