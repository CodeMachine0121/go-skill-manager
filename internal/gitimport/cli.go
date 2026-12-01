package gitimport

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CodeMachine0121/go-skill-manager/internal/terminal"
)

// NewUpdateCommand builds `skillmgr update [skill]`.
func NewUpdateCommand(gitImport *GitImportUseCase, prompter *terminal.Prompter) *cobra.Command {
	var overwrite, keep, dryRun bool
	var skip []string
	command := &cobra.Command{
		Use:   "update [skill]",
		Short: "Refresh skills imported from repositories",
		Long: "Clone the repositories skills were imported from again and refresh those skills, or only the named one.\n" +
			"A plugin's folder is a clone of its repository: it gets the newer clone, and the skills the plugin added\n" +
			"since are taken in and given to the assistants that have the plugin (--skip leaves some out).\n" +
			"Skills you edited are kept, or you are asked at a terminal; --overwrite replaces them. A clone with\n" +
			"commits of your own is left alone.\n" +
			"Skills from a marketplace follow it: a plugin that moved or now points to another version is followed,\n" +
			"one no longer listed is kept as it is.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(command *cobra.Command, arguments []string) error {
			request := RefreshRequest{Policy: PolicyKeep, Skip: skip, DryRun: dryRun}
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
	command.Flags().StringSliceVar(&skip, "skip", nil, "skills new in their plugin to leave out")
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
			request := RefreshRequest{Skill: item.Skill, Policy: PolicyOverwrite, DryRun: dryRun}
			if item.Shared {
				request = RefreshRequest{Sources: []string{item.Source}, Policy: PolicyKeep, Overwrite: []string{item.Skill}, DryRun: dryRun}
			}
			report, err := gitImport.Refresh(command.Context(), request)
			if err != nil {
				return err
			}
			for _, updated := range report.Items {
				if updated.Shared == item.Shared {
					fmt.Fprintln(out, updated.Message)
				}
			}
			return nil
		case "k", "":
			if item.Shared {
				fmt.Fprintln(out, "the shared files of "+item.Skill+" kept as you edited them")
				return nil
			}
			fmt.Fprintln(out, item.Skill+" kept as you edited it")
			return nil
		}
	}
}

// NewRegroupCommand builds `skillmgr regroup`: move skills held alone into their plugin folders.
func NewRegroupCommand(gitImport *GitImportUseCase, prompter *terminal.Prompter) *cobra.Command {
	var dryRun, yes bool
	command := &cobra.Command{
		Use:   "regroup",
		Short: "Move skills imported from a plugin into their plugin's folder, with the plugin's shared files",
		Long: "Skills imported before skillmgr kept plugin folders are held on their own, without the files their plugin\n" +
			"shares between its skills. regroup moves each into the library folder named after its plugin, downloads the\n" +
			"plugin's shared files next to it, and keeps your edits. A skill whose source cannot be reached stays where it is.",
		Args: cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			out := command.OutOrStdout()
			preview, err := gitImport.Regroup(command.Context(), RegroupRequest{DryRun: true})
			if err != nil {
				return err
			}
			presentRegroup(out, preview)
			if len(preview.Moved) == 0 || dryRun {
				return nil
			}
			if !yes {
				if !prompter.Interactive() {
					fmt.Fprintln(out, "Nothing changed: pass --yes to move them without a terminal.")
					return nil
				}
				proceed, err := prompter.Confirm("Move them?", true)
				if err != nil {
					return err
				}
				if !proceed {
					fmt.Fprintln(out, "Nothing changed.")
					return nil
				}
			}
			report, err := gitImport.Regroup(command.Context(), RegroupRequest{})
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "Moved: %s\n", strings.Join(report.Moved, ", "))
			return nil
		},
	}
	command.Flags().BoolVar(&dryRun, "dry-run", false, "show what would change without changing anything")
	command.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return command
}

func presentRegroup(out io.Writer, report RegroupReportDto) {
	for _, change := range report.Changes {
		fmt.Fprintln(out, "  "+change)
	}
	for _, skipped := range report.Skipped {
		fmt.Fprintf(out, "%s stays where it is: %s\n", skipped.Subject, skipped.Reason)
	}
	if len(report.Moved) == 0 {
		fmt.Fprintln(out, "Nothing to move: no skill held alone came from a plugin.")
	}
}
