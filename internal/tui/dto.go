package tui

import (
	"github.com/CodeMachine0121/go-skill-manager/internal/adoption"
	"github.com/CodeMachine0121/go-skill-manager/internal/gitimport"
	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/inventory"
	"github.com/CodeMachine0121/go-skill-manager/internal/plugins"
)

// Dependencies are the use cases the screen drives, and the folders it shows.
type Dependencies struct {
	Inventory *inventory.InventoryUseCase
	Library   *hub.LibraryUseCase
	Adoption  *adoption.AdoptionUseCase
	GitImport *gitimport.GitImportUseCase
	Plugins   *plugins.PluginsUseCase
	// HomeDirectory is shown as ~ in paths.
	HomeDirectory string
	// LibraryDirectory is the hub folder named in the title bar.
	LibraryDirectory string
}

// showing narrows the rows beyond the typed filter; f cycles through the values in order.
type showing int

const (
	showingAll showing = iota
	showingAttention
	showingMissing
	showingCount
)

// tone colours a status message.
type tone int

const (
	toneInfo tone = iota
	toneSuccess
	toneError
)

type statusVo struct {
	text string
	tone tone
}

type rowVo struct {
	inLibrary bool
	row       inventory.RowDto
}

// needsAttention reports whether an assistant cannot use the skill as intended, or the skill has notes.
func (row rowVo) needsAttention() bool {
	for _, state := range row.row.States {
		if state == inventory.StateUnusable || state == inventory.StateBroken {
			return true
		}
	}
	return len(row.row.Notes) > 0 || len(row.row.MissingFiles) > 0
}

type importStep int

const (
	stepRepository importStep = iota
	stepPlugins
	stepSkills
	stepAssistants
	stepReview
)

type importItemVo struct {
	item      gitimport.ImportableDto
	chosen    bool
	inLibrary bool
}

type bundleChoiceVo struct {
	bundle gitimport.BundleChoiceDto
	chosen bool
}

type assistantChoiceVo struct {
	assistant inventory.AssistantDto
	chosen    bool
}

type overviewMsg struct {
	overview inventory.OverviewDto
	err      error
}

type actionMsg struct {
	status statusVo
}

type resolvedMsg struct {
	resolution adoption.ResolutionDto
	err        error
}

// plannedMsg carries the preview of a change; apply makes it for real.
type plannedMsg struct {
	title string
	// outcome is what the status line says once the change is made; empty to list the changes instead.
	outcome string
	report  hub.ChangeReportDto
	err     error
	apply   func() (hub.ChangeReportDto, error)
}

type fetchedMsg struct {
	preview gitimport.ImportPreviewDto
	err     error
}

type bundlesChosenMsg struct {
	preview gitimport.ImportPreviewDto
	err     error
}

// sourcesMsg carries the library's update sources.
type sourcesMsg struct {
	sources []gitimport.UpdateSourceDto
	err     error
}

// sourceCheckedMsg carries one update source's background check.
type sourceCheckedMsg struct {
	key   string
	check gitimport.SourceCheckDto
	// round is the round of checks it belongs to; a refresh starts a new round.
	round int
}

// updatePreviewMsg carries what updating the ticked sources would do.
type updatePreviewMsg struct {
	sources []string
	report  gitimport.RefreshReportDto
	err     error
}

// updatedMsg carries the outcome of an applied update.
type updatedMsg struct {
	sources []string
	report  gitimport.RefreshReportDto
	err     error
}

type importPlannedMsg struct {
	report hub.ChangeReportDto
	err    error
}

// pluginsMsg carries the library's plugins for the plugin card.
type pluginsMsg struct {
	plugins []plugins.PluginDto
	err     error
}
