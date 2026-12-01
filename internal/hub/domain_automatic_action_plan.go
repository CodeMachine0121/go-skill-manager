package hub

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

// Automatic-action states shown in the overview.
const (
	AutomaticActionsOn         = "on"
	AutomaticActionsNotSetUp   = "not set up yet"
	AutomaticActionsWillNotRun = "will not run"
	AutomaticActionsRunsItself = "runs the plugin itself"
)

// AutomaticActionPlanDomain keeps every assistant's automatic actions in line with the library: a plugin's actions
// are present in an assistant while one of its skills is given to it, unless the assistant runs the plugin itself.
type AutomaticActionPlanDomain struct {
	forms []iAutomaticActionForm
}

// NewAutomaticActionPlanDomain builds the plan over the assistants' forms.
func NewAutomaticActionPlanDomain(forms []iAutomaticActionForm) AutomaticActionPlanDomain {
	return AutomaticActionPlanDomain{forms: forms}
}

// AutomaticActionOutcomeVo is what reconciling found: steps to add, notes for the developer, and per-plugin states.
type AutomaticActionOutcomeVo struct {
	steps    []changeStep
	notes    []string
	statuses map[string][]AutomaticActionStatusDto
	// records are the fingerprints to remember once the steps are written, per plugin folder and assistant.
	records []automaticActionRecordVo
}

type automaticActionRecordVo struct {
	folder      string
	assistant   provider.Assistant
	fingerprint string
}

// Record remembers in library what the steps write.
func (outcome AutomaticActionOutcomeVo) Record(library *LibraryDomain) {
	for _, record := range outcome.records {
		library.RecordAutomaticActions(record.folder, record.assistant, record.fingerprint)
	}
}

// Reconcile compares, for the library as it will be after the change, what every assistant should have with what
// its settings hold. sources names where a plugin folder's files come from when this change writes them afresh;
// previous lists the plugin folders the library had before the change. The library itself is not changed.
func (domain AutomaticActionPlanDomain) Reconcile(library *LibraryDomain, sources map[string]string, previous map[string]PluginRecord) AutomaticActionOutcomeVo {
	outcome := AutomaticActionOutcomeVo{statuses: map[string][]AutomaticActionStatusDto{}}
	for _, form := range domain.forms {
		assistant := form.Assistant()
		path := form.Settings()
		original, readErr := os.ReadFile(path)
		existed := readErr == nil
		if readErr != nil && !errors.Is(readErr, fs.ErrNotExist) {
			domain.reportUnreadable(library, sources, &outcome, assistant)
			continue
		}
		folders, err := form.Plugins(original)
		if err != nil {
			domain.reportUnreadable(library, sources, &outcome, assistant)
			continue
		}
		folders = append(folders, library.PluginNames()...)
		sort.Strings(folders)
		working := original
		for index, folder := range folders {
			if index > 0 && folders[index-1] == folder {
				continue
			}
			_, inLibrary := library.Plugin(folder)
			root := domain.pluginRoot(library, sources, folder)
			actions := []provider.AutomaticActionVo{}
			if inLibrary {
				actions = domain.actionsOf(root)
			}
			name := domain.pluginName(root, folder)
			given := inLibrary && library.GivenTo(folder, assistant) && len(actions) > 0
			runsItself := given && form.RunsPlugin(name)
			desired := []provider.AutomaticActionVo{}
			if given && !runsItself {
				desired = actions
			}
			applied, err := form.Apply(working, provider.PluginLocationVo{Name: name, Path: library.PluginPath(folder), Root: library.PluginRoot(folder)}, desired)
			if err != nil {
				domain.reportUnreadable(library, sources, &outcome, assistant)
				break
			}
			recorded := library.RecordedAutomaticActions(folder, assistant)
			if inLibrary {
				outcome.records = append(outcome.records, automaticActionRecordVo{folder: folder, assistant: assistant, fingerprint: applied.DesiredFingerprint})
			}
			if runsItself {
				outcome.notes = append(outcome.notes, fmt.Sprintf("%s already runs %s itself, so its automatic actions are not set up again there",
					assistant.DisplayName(), name))
				outcome.statuses[folder] = append(outcome.statuses[folder], AutomaticActionStatusDto{Assistant: assistant, State: AutomaticActionsRunsItself})
			}
			for _, unable := range applied.NotRunnable {
				outcome.notes = append(outcome.notes, fmt.Sprintf("will not run in %s: %s (%s): %s",
					assistant.DisplayName(), unable.Action.Describe(), folder, unable.Reason))
				outcome.statuses[folder] = append(outcome.statuses[folder], AutomaticActionStatusDto{Assistant: assistant,
					State: AutomaticActionsWillNotRun, Action: unable.Action.Describe(), Reason: unable.Reason})
			}
			if len(desired) > 0 {
				state := AutomaticActionsOn
				if applied.Changed() {
					state = AutomaticActionsNotSetUp
				}
				outcome.statuses[folder] = append(outcome.statuses[folder], AutomaticActionStatusDto{Assistant: assistant, State: state})
			}
			if !applied.Changed() {
				continue
			}
			_, wasInLibrary := previous[folder]
			description := domain.describe(assistant, folder, desired, applied, recorded, inLibrary || wasInLibrary)
			outcome.steps = append(outcome.steps, newRewriteSettingsStep(path, working, existed, applied.Settings, description))
			if applied.TrustReminder {
				outcome.notes = append(outcome.notes, fmt.Sprintf("%s runs the automatic actions of %s only after you trust them in %s (/hooks)",
					assistant.DisplayName(), folder, assistant.DisplayName()))
			}
			working = applied.Settings
			existed = true
		}
	}
	return outcome
}

// describe words one assistant's change for one plugin folder.
func (domain AutomaticActionPlanDomain) describe(assistant provider.Assistant, folder string, desired []provider.AutomaticActionVo,
	applied provider.AppliedActionsVo, recorded string, known bool) string {
	where := assistant.DisplayName()
	switch {
	case len(desired) == 0 && !known:
		return fmt.Sprintf("remove leftover automatic actions of %s from %s", folder, where)
	case len(desired) == 0:
		return fmt.Sprintf("turn off the automatic actions of %s in %s", folder, where)
	case applied.CurrentFingerprint == "" && recorded != "":
		return fmt.Sprintf("restore the automatic actions of %s in %s", folder, where)
	case applied.CurrentFingerprint == "":
		return fmt.Sprintf("turn on in %s, for %s: %s", where, folder, domain.listed(desired))
	case recorded != "" && applied.CurrentFingerprint != recorded:
		return fmt.Sprintf("change the automatic actions of %s in %s — your edit will be replaced: %s", folder, where, domain.listed(desired))
	default:
		return fmt.Sprintf("change the automatic actions of %s in %s: %s", folder, where, domain.listed(desired))
	}
}

func (domain AutomaticActionPlanDomain) listed(actions []provider.AutomaticActionVo) string {
	described := make([]string, 0, len(actions))
	for _, action := range actions {
		described = append(described, action.Describe())
	}
	return strings.Join(described, "; ")
}

// reportUnreadable marks every plugin that should have automatic actions in assistant as not running there.
func (domain AutomaticActionPlanDomain) reportUnreadable(library *LibraryDomain, sources map[string]string,
	outcome *AutomaticActionOutcomeVo, assistant provider.Assistant) {
	for _, folder := range library.PluginNames() {
		if !library.GivenTo(folder, assistant) || len(domain.actionsOf(domain.pluginRoot(library, sources, folder))) == 0 {
			continue
		}
		outcome.notes = append(outcome.notes, fmt.Sprintf("will not run in %s: the automatic actions of %s: %s",
			assistant.DisplayName(), folder, provider.ErrSettingsUnreadable))
		outcome.statuses[folder] = append(outcome.statuses[folder], AutomaticActionStatusDto{Assistant: assistant,
			State: AutomaticActionsWillNotRun, Reason: provider.ErrSettingsUnreadable.Error()})
	}
}

// pluginRoot is where a plugin folder's plugin is read from: the source this change copies it from, or the plugin's
// own folder in the library.
func (domain AutomaticActionPlanDomain) pluginRoot(library *LibraryDomain, sources map[string]string, folder string) string {
	if source, found := sources[folder]; found {
		return source
	}
	return library.PluginRoot(folder)
}

// actionsOf reads a plugin's automatic actions; a plugin whose hooks file cannot be read has none.
func (domain AutomaticActionPlanDomain) actionsOf(root string) []provider.AutomaticActionVo {
	content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(provider.AutomaticActionsFile)))
	if err != nil {
		return nil
	}
	actions, err := provider.NewAutomaticActionsDomain(content)
	if err != nil {
		return nil
	}
	return actions.Actions()
}

// pluginName is the name in the plugin's manifest, or the folder name.
func (domain AutomaticActionPlanDomain) pluginName(root, folder string) string {
	content, err := os.ReadFile(filepath.Join(root, ".claude-plugin", "plugin.json"))
	if err != nil {
		return folder
	}
	var manifest struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(content, &manifest) != nil || manifest.Name == "" {
		return folder
	}
	return manifest.Name
}
