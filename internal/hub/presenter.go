package hub

import (
	"fmt"
	"io"
)

// ReportPresenter prints change reports for people.
type ReportPresenter struct {
	writer io.Writer
}

// NewReportPresenter prints to writer.
func NewReportPresenter(writer io.Writer) ReportPresenter {
	return ReportPresenter{writer: writer}
}

// Present prints what a change did, or would do in a preview, what it skipped and why, and any notes.
func (presenter ReportPresenter) Present(report ChangeReportDto) {
	switch {
	case report.DryRun && len(report.Changes) > 0:
		fmt.Fprintln(presenter.writer, "Plan (preview — nothing has changed):")
	case len(report.Changes) > 0:
		fmt.Fprintln(presenter.writer, "Done:")
	}
	for _, change := range report.Changes {
		fmt.Fprintln(presenter.writer, "  - "+change)
	}
	if len(report.Skipped) > 0 {
		fmt.Fprintln(presenter.writer, "Skipped:")
	}
	for _, skipped := range report.Skipped {
		fmt.Fprintln(presenter.writer, "  - "+skipped.Reason)
	}
	for _, note := range report.Notes {
		fmt.Fprintln(presenter.writer, note)
	}
}
