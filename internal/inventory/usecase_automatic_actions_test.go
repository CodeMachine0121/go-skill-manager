package inventory

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/infrastructure/registrystore"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

func TestInventoryUseCase_OverviewTellsHowAutomaticActionsStand(t *testing.T) {
	home := t.TempDir()
	library := filepath.Join(home, ".skills")
	registry := registrystore.NewRegistryRepository(filepath.Join(library, hub.MetadataDirectory, "registry.json"))
	catalog := provider.NewCatalogDomain(home, nil)
	before := hub.NewLibraryUseCase(registry, catalog, library)
	root := filepath.Join(home, "download", "sdd")
	writeTree(t, root, map[string]string{
		"skills/clarify/SKILL.md": skillFile("clarify"),
		"hooks/hooks.json":        `{"hooks":{"Notification":[{"hooks":[{"type":"command","command":"notify"}]}],"Stop":[{"hooks":[{"type":"command","command":"done"}]}]}}`,
	})
	_, err := before.Admit(context.Background(), hub.AdmitRequest{Skills: []hub.AdmissionVo{{
		Name: "clarify", Source: filepath.Join(root, "skills/clarify"), Placement: hub.PlacementCopy,
		Assistants: []provider.Assistant{provider.Claude, provider.Antigravity},
		Origin:     hub.OriginVo{Type: hub.OriginRepository, Repository: "sdd"},
		Plugin: &hub.PluginPlacementVo{Folder: "sdd", Source: "sdd", Root: root, Place: "skills/clarify",
			SkillFolders: []string{"skills/clarify"}, DisplayRoot: root},
	}}})
	require.NoError(t, err)
	libraryUseCase := hub.NewLibraryUseCase(registry, catalog, library,
		provider.NewClaudeAutomaticActionForm(home, library), provider.NewAntigravityAutomaticActionForm(home, "/bin/skillmgr"))

	overview, err := NewInventoryUseCase(catalog, libraryUseCase).Overview(context.Background(), OverviewRequest{})

	require.NoError(t, err)
	assert.ElementsMatch(t, []AutomaticActionLineDto{
		{Plugin: "sdd", Assistant: provider.Claude, State: hub.AutomaticActionsNotSetUp},
		{Plugin: "sdd", Assistant: provider.Antigravity, State: hub.AutomaticActionsWillNotRun, Action: "on a notification, run notify", Reason: "no such moment"},
		{Plugin: "sdd", Assistant: provider.Antigravity, State: hub.AutomaticActionsNotSetUp},
	}, overview.AutomaticActions)
}

func TestOverviewPresenter_AutomaticActions(t *testing.T) {
	var output bytes.Buffer
	overview := OverviewDto{
		Assistants: []AssistantDto{{Key: provider.Claude, DisplayName: "Claude Code"}},
		Library:    []RowDto{{Name: "clarify", Kind: "owned", States: map[provider.Assistant]State{provider.Claude: StateAvailable}}},
		AutomaticActions: []AutomaticActionLineDto{
			{Plugin: "sdd", Assistant: provider.Claude, State: hub.AutomaticActionsNotSetUp},
			{Plugin: "sdd", Assistant: provider.Antigravity, State: hub.AutomaticActionsWillNotRun, Action: "on a notification, run notify", Reason: "no such moment"},
			{Plugin: "sdd", Assistant: provider.Codex, State: hub.AutomaticActionsWillNotRun, Reason: "its settings cannot be read"},
			{Plugin: "sdd", Assistant: provider.Codex, State: hub.AutomaticActionsRunsItself},
			{Plugin: "sdd", Assistant: provider.Claude, State: hub.AutomaticActionsOn},
		},
	}

	require.NoError(t, NewOverviewPresenter(&output).Present(overview))

	for _, line := range []string{
		"automatic actions of sdd: not set up yet in Claude Code — update or repair to set them up",
		"automatic actions of sdd: will not run in Antigravity: on a notification, run notify: no such moment",
		"automatic actions of sdd: will not run in Codex: its settings cannot be read",
		"automatic actions of sdd: Codex runs sdd itself",
		"automatic actions of sdd: on in Claude Code",
	} {
		assert.Contains(t, output.String(), line)
	}
}
