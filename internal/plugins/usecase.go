package plugins

import (
	"context"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

// PluginsUseCase shows the library's plugins and acts on one as a whole, each action in one change of the library.
type PluginsUseCase struct {
	library *hub.LibraryUseCase
	catalog provider.CatalogDomain
}

// NewPluginsUseCase builds the use case over the library; the catalog names the assistants a plugin is counted for.
func NewPluginsUseCase(library *hub.LibraryUseCase, catalog provider.CatalogDomain) *PluginsUseCase {
	return &PluginsUseCase{library: library, catalog: catalog}
}

// List describes every plugin the library holds skills from, by name.
func (useCase *PluginsUseCase) List(ctx context.Context) ([]PluginDto, error) {
	domain, err := useCase.plugins(ctx)
	if err != nil {
		return nil, err
	}
	return domain.ToDtos(), nil
}

// SkillsOf names the skills of the plugin called name, or whose key is name.
func (useCase *PluginsUseCase) SkillsOf(ctx context.Context, name string) (hub.PluginSkillsVo, error) {
	plugin, err := useCase.named(ctx, name)
	if err != nil {
		return hub.PluginSkillsVo{}, err
	}
	return hub.PluginSkillsVo{Name: plugin.Name, Skills: plugin.Skills}, nil
}

// Remove takes every skill of a plugin out of the library and away from every assistant, with its plugin folder and
// automatic actions.
func (useCase *PluginsUseCase) Remove(ctx context.Context, request PluginRequest) (hub.ChangeReportDto, error) {
	plugin, err := useCase.named(ctx, request.Plugin)
	if err != nil {
		return hub.ChangeReportDto{}, err
	}
	return useCase.library.RemoveSkills(ctx, hub.SkillsRemovalRequest{Skills: plugin.Skills, Confirmed: request.Confirmed, DryRun: request.DryRun})
}

// Give gives assistants every skill of a plugin they do not have yet, with its automatic actions. An empty report
// means they had every skill already.
func (useCase *PluginsUseCase) Give(ctx context.Context, request PluginAssistantsRequest) (hub.ChangeReportDto, error) {
	plugin, err := useCase.named(ctx, request.Plugin)
	if err != nil {
		return hub.ChangeReportDto{}, err
	}
	return useCase.library.ConnectSkills(ctx, hub.SkillsConnectionRequest{Skills: plugin.Skills, Assistants: request.Assistants, DryRun: request.DryRun})
}

// TakeAway takes every skill of a plugin, and its automatic actions, away from assistants; the skills stay in the
// library. An empty report means they had none of them.
func (useCase *PluginsUseCase) TakeAway(ctx context.Context, request PluginAssistantsRequest) (hub.ChangeReportDto, error) {
	plugin, err := useCase.named(ctx, request.Plugin)
	if err != nil {
		return hub.ChangeReportDto{}, err
	}
	return useCase.library.DisconnectSkills(ctx, hub.SkillsDisconnectionRequest{Skills: plugin.Skills, Assistants: request.Assistants,
		DryRun: request.DryRun})
}

func (useCase *PluginsUseCase) named(ctx context.Context, name string) (PluginDto, error) {
	domain, err := useCase.plugins(ctx)
	if err != nil {
		return PluginDto{}, err
	}
	return domain.Named(name)
}

func (useCase *PluginsUseCase) plugins(ctx context.Context) (PluginsDomain, error) {
	snapshot, err := useCase.library.Snapshot(ctx)
	if err != nil {
		return PluginsDomain{}, err
	}
	return NewPluginsDomain(snapshot, useCase.catalog.Assistants()), nil
}
