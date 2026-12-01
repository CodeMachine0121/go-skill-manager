package inventory

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
	"github.com/CodeMachine0121/go-skill-manager/internal/terminal"
)

// EmptyLibraryMessage is shown when there is nothing to list.
const EmptyLibraryMessage = "The library is empty. Take in a skill with `skillmgr add <name>` or import one with `skillmgr add <owner/repo>`."

// NewListCommand builds `skillmgr ls`.
func NewListCommand(inventory *InventoryUseCase) *cobra.Command {
	var missing, assistant string
	var unmanaged, asJSON bool
	command := &cobra.Command{
		Use:     "ls",
		Aliases: []string{"list"},
		Short:   "Show every skill and which assistants can use it",
		Args:    cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			request := OverviewRequest{UnmanagedOnly: unmanaged}
			for _, flag := range []struct {
				value  string
				target *provider.Assistant
			}{{missing, &request.Missing}, {assistant, &request.Assistant}} {
				if flag.value == "" {
					continue
				}
				parsed, err := provider.NewAssistant(flag.value)
				if err != nil {
					return err
				}
				*flag.target = parsed
			}
			overview, err := inventory.Overview(command.Context(), request)
			if err != nil {
				return err
			}
			if asJSON {
				encoder := json.NewEncoder(command.OutOrStdout())
				encoder.SetIndent("", "  ")
				if err := encoder.Encode(overview); err != nil {
					return fmt.Errorf("write overview: %w", err)
				}
				return nil
			}
			return NewOverviewPresenter(command.OutOrStdout()).Present(overview)
		},
	}
	command.Flags().StringVar(&missing, "missing", "", "only skills this assistant cannot use")
	command.Flags().StringVar(&assistant, "assistant", "", "only skills this assistant can use")
	command.Flags().BoolVar(&unmanaged, "unmanaged", false, "only skills assistants have outside the library")
	command.Flags().BoolVar(&asJSON, "json", false, "print the overview as JSON")
	return command
}

// OverviewPresenter prints the overview as tables.
type OverviewPresenter struct {
	table  *terminal.TableWriter
	writer io.Writer
}

// NewOverviewPresenter prints to writer.
func NewOverviewPresenter(writer io.Writer) OverviewPresenter {
	return OverviewPresenter{table: terminal.NewTableWriter(writer), writer: writer}
}

// Present prints library skills, then skills outside the library, then notes and a summary line.
func (presenter OverviewPresenter) Present(overview OverviewDto) error {
	if len(overview.Library) == 0 && len(overview.Unmanaged) == 0 {
		fmt.Fprintln(presenter.writer, EmptyLibraryMessage)
		return nil
	}
	header := []string{"SKILL", "STORED IN"}
	for _, column := range overview.Assistants {
		header = append(header, strings.ToUpper(string(column.Key)))
	}
	presenter.table.Row(header...)
	notes := []string{}
	for _, row := range overview.Library {
		presenter.table.Row(presenter.cells(row, overview.Assistants)...)
		for _, note := range row.Notes {
			notes = append(notes, "note: "+row.Name+": "+note)
		}
		for _, file := range row.MissingFiles {
			notes = append(notes, row.Name+" will not find "+file)
		}
	}
	if len(overview.Unmanaged) > 0 {
		presenter.table.Row("")
		presenter.table.Row("Not in library (take one in with `skillmgr add <name>`):")
	}
	for _, row := range overview.Unmanaged {
		presenter.table.Row(presenter.cells(row, overview.Assistants)...)
		for _, note := range row.Notes {
			notes = append(notes, "note: "+row.Name+": "+note)
		}
	}
	if err := presenter.table.Flush(); err != nil {
		return err
	}
	for _, line := range overview.AutomaticActions {
		notes = append(notes, presenter.automaticActionNote(line))
	}
	for _, note := range notes {
		fmt.Fprintln(presenter.writer, note)
	}
	fmt.Fprintf(presenter.writer, "\n%d in library · %d not in library   ✓ available  ● assistant's own  · absent  ⚠ unusable  ✗ broken\n",
		len(overview.Library), len(overview.Unmanaged))
	return nil
}

func (presenter OverviewPresenter) cells(row RowDto, columns []AssistantDto) []string {
	stored := "■ library"
	switch row.Storage {
	case StorageOutside:
		stored = "□ outside"
	case StorageAssistant:
		names := []string{}
		for _, assistant := range row.StoredBy {
			names = append(names, assistant.DisplayName())
		}
		stored = "● " + strings.Join(names, ", ")
		if len(names) == 0 {
			stored = "● assistant"
		}
	}
	cells := []string{row.Name, stored}
	for _, column := range columns {
		cells = append(cells, row.States[column.Key].Mark())
	}
	return cells
}

// automaticActionNote words how one plugin's automatic actions stand in one assistant.
func (presenter OverviewPresenter) automaticActionNote(line AutomaticActionLineDto) string {
	where := line.Assistant.DisplayName()
	switch line.State {
	case hub.AutomaticActionsNotSetUp:
		return fmt.Sprintf("automatic actions of %s: not set up yet in %s — update or repair to set them up", line.Plugin, where)
	case hub.AutomaticActionsWillNotRun:
		if line.Action == "" {
			return fmt.Sprintf("automatic actions of %s: will not run in %s: %s", line.Plugin, where, line.Reason)
		}
		return fmt.Sprintf("automatic actions of %s: will not run in %s: %s: %s", line.Plugin, where, line.Action, line.Reason)
	case hub.AutomaticActionsRunsItself:
		return fmt.Sprintf("automatic actions of %s: %s runs %s itself", line.Plugin, where, line.Plugin)
	default:
		return fmt.Sprintf("automatic actions of %s: on in %s", line.Plugin, where)
	}
}
