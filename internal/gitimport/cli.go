package gitimport

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CodeMachine0121/go-skill-manager/internal/terminal"
)

// NewUpdateCommand builds `skillmgr update [skill]`.
func NewUpdateCommand(gitImport *GitImportUseCase, prompter *terminal.Prompter) *cobra.Command {
	var overwrite, keep, dryRun bool
	command := &cobra.Command{
		Use:   "update [skill]",
		Short: "Refresh skills imported from repositories",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(command *cobra.Command, arguments []string) error {
			request := RefreshRequest{Policy: PolicyKeep, DryRun: dryRun}
			if len(arguments) == 1 {
				request.Skill = arguments[0]
			}
			switch {
			case overwrite:
				request.Policy = PolicyOverwrite
			case !keep && prompter.Interactive():
				request.Policy = PolicyAsk
			}
			report, err := gitImport.Refresh(command.Context(), request)
			if err != nil {
				return err
			}
			for _, notice := range report.Notices {
				fmt.Fprintln(command.OutOrStdout(), notice)
			}
			for _, item := range report.Items {
				if item.Status != StatusConflict {
					fmt.Fprintln(command.OutOrStdout(), item.Message)
					continue
				}
				if err := resolveConflict(command, gitImport, prompter, item, dryRun); err != nil {
					return err
				}
			}
			if len(report.Items) == 0 {
				fmt.Fprintln(command.OutOrStdout(), "No skills were imported from repositories.")
			}
			return nil
		},
	}
	command.Flags().BoolVar(&overwrite, "overwrite", false, "replace skills you edited with the repository's version")
	command.Flags().BoolVar(&keep, "keep", false, "keep skills you edited without asking")
	command.Flags().BoolVar(&dryRun, "dry-run", false, "show what would change without changing anything")
	return command
}

func resolveConflict(command *cobra.Command, gitImport *GitImportUseCase, prompter *terminal.Prompter, item RefreshItemDto, dryRun bool) error {
	out := command.OutOrStdout()
	fmt.Fprintln(out, item.Message)
	for {
		answer, err := prompter.Ask("[o]verwrite with the repository's version, [k]eep yours, or show [d]ifferences?")
		if err != nil {
			return err
		}
		switch strings.ToLower(answer) {
		case "d":
			fmt.Fprintln(out, "Files that differ: "+strings.Join(item.ChangedFiles, ", "))
		case "o":
			report, err := gitImport.Refresh(command.Context(), RefreshRequest{Skill: item.Skill, Policy: PolicyOverwrite, DryRun: dryRun})
			if err != nil {
				return err
			}
			for _, updated := range report.Items {
				fmt.Fprintln(out, updated.Message)
			}
			return nil
		case "k", "":
			fmt.Fprintln(out, item.Skill+" kept as you edited it")
			return nil
		}
	}
}
