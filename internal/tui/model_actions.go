package tui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/CodeMachine0121/go-skill-manager/internal/adoption"
	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/inventory"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

func (model Model) toggle() (tea.Model, tea.Cmd) {
	selected, ok := model.selected()
	if !ok || len(model.overview.Assistants) == 0 {
		return model, nil
	}
	assistant := model.overview.Assistants[model.column]
	name := selected.row.Name
	switch state := selected.row.States[assistant.Key]; {
	case !selected.inLibrary:
		model.status = statusVo{text: name + " is not in the hub yet; press enter to adopt it first", tone: toneInfo}
		return model, nil
	case state == inventory.StateOwn:
		model.status = statusVo{text: fmt.Sprintf("%s has its own %s; it is left alone", assistant.DisplayName, name), tone: toneInfo}
		return model, nil
	case state == inventory.StateAvailable, state == inventory.StateBroken:
		return model.start("Unlinking…", model.run("", func() (hub.ChangeReportDto, error) {
			return model.dependencies.Library.Disconnect(model.ctx, hub.DisconnectionRequest{Skill: name, Assistants: []provider.Assistant{assistant.Key}})
		}))
	}
	return model.start("Linking…", model.run("", func() (hub.ChangeReportDto, error) {
		return model.dependencies.Library.Connect(model.ctx, hub.ConnectionRequest{Skill: name, Assistants: []provider.Assistant{assistant.Key}})
	}))
}

// connectEverywhere links the selected skill to every assistant that does not have it yet.
func (model Model) connectEverywhere() (tea.Model, tea.Cmd) {
	selected, ok := model.selected()
	if !ok || !selected.inLibrary {
		return model, nil
	}
	assistants := model.assistantsIn(selected, inventory.StateAbsent)
	if len(assistants) == 0 {
		model.status = statusVo{text: selected.row.Name + " is already linked wherever it can be", tone: toneInfo}
		return model, nil
	}
	return model.start("Linking…", model.run("", func() (hub.ChangeReportDto, error) {
		return model.dependencies.Library.Connect(model.ctx, hub.ConnectionRequest{Skill: selected.row.Name, Assistants: assistants})
	}))
}

// disconnectEverywhere previews unlinking the selected skill from every assistant, then asks.
func (model Model) disconnectEverywhere() (tea.Model, tea.Cmd) {
	selected, ok := model.selected()
	if !ok || !selected.inLibrary {
		return model, nil
	}
	assistants := model.assistantsIn(selected, inventory.StateAvailable, inventory.StateBroken)
	if len(assistants) == 0 {
		model.status = statusVo{text: selected.row.Name + " is not linked anywhere", tone: toneInfo}
		return model, nil
	}
	return model.start("Planning…", model.plan(fmt.Sprintf("Unlink %s from %d assistants?", selected.row.Name, len(assistants)), "",
		func(dryRun bool) (hub.ChangeReportDto, error) {
			return model.dependencies.Library.Disconnect(model.ctx, hub.DisconnectionRequest{Skill: selected.row.Name, Assistants: assistants, DryRun: dryRun})
		}))
}

// remove asks whether to delete the selected hub skill or return it to where it came from, then previews that.
func (model Model) remove() (tea.Model, tea.Cmd) {
	selected, ok := model.selected()
	if !ok {
		return model, nil
	}
	name := selected.row.Name
	if !selected.inLibrary {
		model.status = statusVo{text: name + " is not in the hub; there is nothing to remove", tone: toneInfo}
		return model, nil
	}
	deleting := "Delete it from the hub"
	if selected.row.Kind == string(hub.KindLinked) {
		deleting = "Take it out of the hub; its folder stays"
	}
	model.dialog = dialogModel{
		open: true, title: "Remove " + name + " from the hub?", choices: []string{deleting, "Return it to the assistant it came from"},
		lines: []string{"Every assistant loses its link to it."},
		confirm: func(current Model, choice int) (Model, tea.Cmd) {
			restore := choice == 1
			title := "Remove " + name + " from the hub?"
			if restore {
				title = "Return " + name + " to where it came from?"
			}
			return current.start("Planning…", current.plan(title, "", func(dryRun bool) (hub.ChangeReportDto, error) {
				return current.dependencies.Library.Remove(current.ctx, hub.RemovalRequest{Skill: name, Restore: restore, Confirmed: true, DryRun: dryRun})
			}))
		},
	}
	return model, nil
}

// adopt looks up a skill outside the hub; resolved then shows what adopting it would change.
func (model Model) adopt() (tea.Model, tea.Cmd) {
	selected, ok := model.selected()
	if !ok {
		return model, nil
	}
	name := selected.row.Name
	if selected.inLibrary {
		model.status = statusVo{text: name + " is already in the hub", tone: toneInfo}
		return model, nil
	}
	return model.start("Looking at "+name+"…", func() tea.Msg {
		resolution, err := model.dependencies.Adoption.Resolve(model.ctx, adoption.ResolveRequest{Name: name})
		return resolvedMsg{resolution: resolution, err: err}
	})
}

func (model Model) resolved(message resolvedMsg) (tea.Model, tea.Cmd) {
	model.busy = ""
	if message.err != nil {
		model.status = statusVo{text: message.err.Error(), tone: toneError}
		return model, nil
	}
	candidates := message.resolution.Candidates
	if len(candidates) == 1 {
		return model.planAdoption(candidates[0])
	}
	choices := []string{}
	for _, candidate := range candidates {
		choices = append(choices, fmt.Sprintf("%-12s %s", candidate.Assistant.DisplayName(), model.shortPath(candidate.Path)))
	}
	model.dialog = dialogModel{
		open: true, title: "Several assistants have " + candidates[0].Name, choices: choices,
		lines:   []string{"Choose the copy to move into the hub; the others stay where they are."},
		confirm: func(current Model, choice int) (Model, tea.Cmd) { return current.planAdoption(candidates[choice]) },
	}
	return model, nil
}

func (model Model) planAdoption(candidate adoption.CandidateDto) (Model, tea.Cmd) {
	return model.start("Planning…", model.plan("Adopt "+candidate.Name+" into the hub?", "", func(dryRun bool) (hub.ChangeReportDto, error) {
		return model.dependencies.Adoption.Adopt(model.ctx, adoption.AdoptionRequest{Candidates: []adoption.CandidateDto{candidate}, DryRun: dryRun})
	}))
}

// start marks the screen busy while command runs.
func (model Model) start(what string, command tea.Cmd) (Model, tea.Cmd) {
	model.busy = what
	return model, tea.Batch(command, model.spinner.Tick)
}

// plan previews a change; the preview comes back as a plannedMsg that opens a confirmation card. outcome, when not
// empty, is what the status line says once the change is made.
func (model Model) plan(title, outcome string, change func(dryRun bool) (hub.ChangeReportDto, error)) tea.Cmd {
	return func() tea.Msg {
		report, err := change(true)
		return plannedMsg{title: title, outcome: outcome, report: report, err: err,
			apply: func() (hub.ChangeReportDto, error) { return change(false) }}
	}
}

// run performs an action in the background and reports its outcome in the status line: the outcome given with the
// number of changes, or else the changes themselves.
func (model Model) run(outcome string, action func() (hub.ChangeReportDto, error)) tea.Cmd {
	return func() tea.Msg {
		report, err := action()
		switch {
		case err != nil:
			return actionMsg{status: statusVo{text: model.shortPath(err.Error()), tone: toneError}}
		case len(report.Skipped) > 0:
			return actionMsg{status: statusVo{text: model.shortPath(report.Skipped[0].Reason), tone: toneError}}
		case len(report.Changes) == 0:
			return actionMsg{status: statusVo{text: "Nothing changed", tone: toneInfo}}
		case outcome != "" && len(report.Changes) == 1:
			return actionMsg{status: statusVo{text: outcome + " · 1 change", tone: toneSuccess}}
		case outcome != "":
			return actionMsg{status: statusVo{text: fmt.Sprintf("%s · %d changes", outcome, len(report.Changes)), tone: toneSuccess}}
		case len(report.Changes) == 1:
			return actionMsg{status: statusVo{text: model.shortPath(report.Changes[0]), tone: toneSuccess}}
		default:
			return actionMsg{status: statusVo{
				text: fmt.Sprintf("%s (and %d more changes)", model.shortPath(report.Changes[0]), len(report.Changes)-1), tone: toneSuccess,
			}}
		}
	}
}
