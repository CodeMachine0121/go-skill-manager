package tui

import (
	"github.com/CodeMachine0121/skill-manager/internal/adoption"
	"github.com/CodeMachine0121/skill-manager/internal/gitimport"
	"github.com/CodeMachine0121/skill-manager/internal/hub"
	"github.com/CodeMachine0121/skill-manager/internal/inventory"
)

// Dependencies are the use cases the screen drives.
type Dependencies struct {
	Inventory *inventory.InventoryUseCase
	Library   *hub.LibraryUseCase
	Adoption  *adoption.AdoptionUseCase
	GitImport *gitimport.GitImportUseCase
}

type mode int

const (
	modeBrowse mode = iota
	modeFilter
	modeImport
	modeConfirmImport
)

type rowVo struct {
	inLibrary bool
	row       inventory.RowDto
}

type overviewMsg struct {
	overview inventory.OverviewDto
	err      error
}

type actionMsg struct {
	status string
}

type fetchedMsg struct {
	preview gitimport.ImportPreviewDto
	err     error
}
