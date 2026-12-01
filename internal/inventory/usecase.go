package inventory

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

// InventoryUseCase builds the overview.
type InventoryUseCase struct {
	catalog provider.CatalogDomain
	library *hub.LibraryUseCase
}

// NewInventoryUseCase builds the use case.
func NewInventoryUseCase(catalog provider.CatalogDomain, library *hub.LibraryUseCase) *InventoryUseCase {
	return &InventoryUseCase{catalog: catalog, library: library}
}

// Overview lists every library skill and every assistant skill outside the library, with each assistant's state.
func (useCase *InventoryUseCase) Overview(ctx context.Context, request OverviewRequest) (OverviewDto, error) {
	snapshot, err := useCase.library.Snapshot(ctx)
	if err != nil {
		return OverviewDto{}, err
	}
	presences, err := useCase.catalog.Scan()
	if err != nil {
		return OverviewDto{}, fmt.Errorf("scan assistants: %w", err)
	}
	overview := OverviewDto{}
	for _, assistant := range useCase.catalog.Assistants() {
		overview.Assistants = append(overview.Assistants, AssistantDto{Key: assistant, DisplayName: assistant.DisplayName()})
	}
	own := map[provider.Assistant]map[string]provider.PresenceVo{}
	held := map[string]bool{}
	for _, librarySkill := range snapshot.Skills {
		held[librarySkill.Name] = true
	}
	unmanaged := map[string]RowDto{}
	// places lists, per assistant and skill name, every folder the assistant loads that skill from.
	places := map[provider.Assistant]map[string][]string{}
	for _, presence := range presences {
		if places[presence.Assistant] == nil {
			places[presence.Assistant] = map[string][]string{}
		}
		if presence.Form != provider.FormBroken {
			places[presence.Assistant][presence.Name] = append(places[presence.Assistant][presence.Name], presence.Path)
		}
		if useCase.catalog.PointsInto(presence, snapshot.Root) {
			continue
		}
		if own[presence.Assistant] == nil {
			own[presence.Assistant] = map[string]provider.PresenceVo{}
		}
		own[presence.Assistant][presence.Name] = presence
		if held[presence.Name] {
			continue
		}
		row, found := unmanaged[presence.Name]
		if !found {
			row = RowDto{Name: presence.Name, States: map[provider.Assistant]State{}, Path: presence.Path}
			if document, err := skill.NewFolderDomain(presence.Path).Document(); err == nil {
				row.Description = document.Description()
			}
			for _, assistant := range useCase.catalog.Assistants() {
				row.States[assistant] = StateAbsent
			}
		}
		state := StateOwn
		if presence.Form == provider.FormBroken {
			state = StateBroken
		}
		if row.States[presence.Assistant] != StateOwn {
			row.States[presence.Assistant] = state
		}
		unmanaged[presence.Name] = row
	}
	for _, librarySkill := range snapshot.Skills {
		overview.Library = append(overview.Library, useCase.libraryRow(librarySkill, own))
	}
	// An assistant that finds one name in two of its folders loads the skill twice.
	for index := range overview.Library {
		row := &overview.Library[index]
		row.Notes = append(row.Notes, useCase.duplicateNotes(row.Name, places)...)
	}
	for name, row := range unmanaged {
		row.Notes = append(row.Notes, useCase.duplicateNotes(name, places)...)
		row.Storage = StorageAssistant
		for _, assistant := range useCase.catalog.Assistants() {
			if row.States[assistant] == StateOwn {
				row.StoredBy = append(row.StoredBy, assistant)
			}
		}
		unmanaged[name] = row
	}
	for _, plugin := range snapshot.Plugins {
		for _, status := range plugin.AutomaticActions {
			overview.AutomaticActions = append(overview.AutomaticActions, AutomaticActionLineDto{Plugin: plugin.Name,
				Assistant: status.Assistant, State: status.State, Action: status.Action, Reason: status.Reason})
		}
	}
	for _, row := range unmanaged {
		overview.Unmanaged = append(overview.Unmanaged, row)
	}
	sort.Slice(overview.Unmanaged, func(left, right int) bool { return overview.Unmanaged[left].Name < overview.Unmanaged[right].Name })
	if request.UnmanagedOnly {
		overview.Library = nil
	}
	overview.Library = filtered(overview.Library, request)
	overview.Unmanaged = filtered(overview.Unmanaged, request)
	return overview, nil
}

func (useCase *InventoryUseCase) libraryRow(librarySkill hub.LibrarySkillDto, own map[provider.Assistant]map[string]provider.PresenceVo) RowDto {
	row := RowDto{
		Name: librarySkill.Name, Kind: string(librarySkill.Kind), States: map[provider.Assistant]State{},
		Path: librarySkill.Path, Repository: librarySkill.Origin.Repository,
	}
	row.Storage = StorageLibrary
	if librarySkill.Kind == hub.KindLinked && librarySkill.Target != "" {
		row.Path = librarySkill.Target
		row.Storage = StorageOutside
		if assistant, held := useCase.catalog.HoldingAssistant(row.Path); held {
			row.Storage, row.StoredBy = StorageAssistant, []provider.Assistant{assistant}
		}
	}
	document, err := skill.NewFolderDomain(librarySkill.Path).Document()
	if err != nil {
		row.Notes = append(row.Notes, "its SKILL.md cannot be read")
	} else {
		row.Description = document.Description()
		if mentions := document.MentionedForeignTools(); len(mentions) > 0 {
			row.Notes = append(row.Notes, "mentions tool names of one assistant: "+strings.Join(mentions, ", "))
		}
		if missing, err := skill.NewFolderDomain(librarySkill.Path).MissingFiles(); err != nil {
			row.Notes = append(row.Notes, "its scripts cannot be read")
		} else if len(missing) > 0 {
			row.MissingFiles = missing
		}
	}
	for _, assistant := range useCase.catalog.Assistants() {
		_, ownedByItself := own[assistant][librarySkill.Name]
		row.States[assistant] = NewCellDomain(assistant, librarySkill, document.HasStatedName(), ownedByItself).State()
	}
	return row
}

// duplicateNotes says which assistants read skill name from more than one of their folders.
func (useCase *InventoryUseCase) duplicateNotes(name string, places map[provider.Assistant]map[string][]string) []string {
	notes := []string{}
	for _, assistant := range useCase.catalog.Assistants() {
		if paths := places[assistant][name]; len(paths) > 1 {
			notes = append(notes, fmt.Sprintf("%s finds it in %d places and loads it twice: %s", assistant.DisplayName(), len(paths), strings.Join(paths, ", ")))
		}
	}
	return notes
}

func filtered(rows []RowDto, request OverviewRequest) []RowDto {
	kept := []RowDto{}
	for _, row := range rows {
		if request.Missing != "" && row.States[request.Missing].Has() {
			continue
		}
		if request.Assistant != "" && !row.States[request.Assistant].Has() {
			continue
		}
		kept = append(kept, row)
	}
	return kept
}
