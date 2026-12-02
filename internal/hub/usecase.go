package hub

import (
	"context"
	"fmt"
	"os"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

// LibraryUseCase is the only writer of the skill library and of assistant skill folders.
type LibraryUseCase struct {
	repository iRegistryRepository
	catalog    provider.CatalogDomain
	root       string
	// automaticActions keeps every assistant's automatic actions in line with the library.
	automaticActions AutomaticActionPlanDomain
	// lock lets one change at a time, in this skillmgr or another, load the registry, change it and save it, so no
	// change overwrites another's save.
	lock LibraryLockDomain
}

// NewLibraryUseCase builds the library rooted at root; forms are the assistants whose automatic actions it keeps.
func NewLibraryUseCase(repository iRegistryRepository, catalog provider.CatalogDomain, root string, forms ...iAutomaticActionForm) *LibraryUseCase {
	return &LibraryUseCase{repository: repository, catalog: catalog, root: root, automaticActions: NewAutomaticActionPlanDomain(forms),
		lock: NewLibraryLockDomain(root)}
}

// Snapshot describes the whole library.
func (useCase *LibraryUseCase) Snapshot(ctx context.Context) (LibrarySnapshotDto, error) {
	library, _, err := useCase.load(ctx)
	if err != nil {
		return LibrarySnapshotDto{}, err
	}
	snapshot := LibrarySnapshotDto{Root: library.Root()}
	for _, name := range library.Names() {
		record, _ := library.Skill(name)
		connections := []ConnectionDto{}
		for _, connection := range library.ConnectionsOf(name) {
			_, statErr := os.Stat(library.SkillPath(name))
			connections = append(connections, ConnectionDto{
				Assistant: provider.Assistant(connection.Assistant), Path: connection.Path,
				Intact: statErr == nil && pointsTo(connection.Path, library.SkillPath(name)),
			})
		}
		snapshot.Skills = append(snapshot.Skills, LibrarySkillDto{
			Name:        name,
			Kind:        Kind(record.Kind),
			Path:        library.SkillPath(name),
			Target:      record.Target,
			Origin:      record.Origin.ToVo(),
			Connections: connections,
			Plugin:      record.Plugin,
			Place:       record.Place,
		})
	}
	statuses := useCase.automaticActions.Reconcile(library, nil, nil).statuses
	for _, folder := range library.PluginNames() {
		plugin, _ := library.Plugin(folder)
		snapshot.Plugins = append(snapshot.Plugins, PluginFolderDto{
			Name: folder, Path: library.PluginPath(folder), Source: plugin.Source, ContentHash: plugin.ContentHash, Skills: library.SkillsIn(folder),
			AutomaticActions: statuses[folder], Commit: plugin.Commit, Root: plugin.Root, Offered: plugin.Offered,
		})
	}
	return snapshot, nil
}

func (useCase *LibraryUseCase) validatedDocument(read func() (skill.DocumentDomain, error), requestedName string) (skill.NameVo, skill.DocumentDomain, error) {
	name, err := skill.NewNameVo(requestedName)
	if err != nil {
		return skill.NameVo{}, skill.DocumentDomain{}, err
	}
	document, err := read()
	if err != nil {
		return skill.NameVo{}, skill.DocumentDomain{}, fmt.Errorf("%s: %w", name, err)
	}
	if document.Description() == "" {
		return skill.NameVo{}, skill.DocumentDomain{}, fmt.Errorf("%s: %w", name, ErrMissingDescription)
	}
	return name, document, nil
}

func (useCase *LibraryUseCase) load(ctx context.Context) (*LibraryDomain, RegistryRecord, error) {
	if NewChangeJournalDomain(useCase.root).Interrupted() {
		return nil, RegistryRecord{}, ErrInterruptedChange
	}
	record, err := useCase.repository.Load(ctx)
	if err != nil {
		return nil, RegistryRecord{}, fmt.Errorf("load registry: %w", err)
	}
	return record.ToDomain(useCase.root), record, nil
}

// hashedVo names what a change writes afresh, to fingerprint once it is written: skills, and plugin folders'
// shared files.
type hashedVo struct {
	skills  []string
	plugins []string
	// sources names where a plugin folder's files come from when the change writes them afresh.
	sources map[string]string
}

func (useCase *LibraryUseCase) run(ctx context.Context, plan *ChangePlanDomain, report ChangeReportDto,
	library *LibraryDomain, previous RegistryRecord, hashed hashedVo) (ChangeReportDto, error) {
	automaticActions := useCase.automaticActions.Reconcile(library, hashed.sources, previous.Plugins)
	for _, step := range automaticActions.steps {
		plan.Add(step)
	}
	automaticActions.Record(library)
	report.Notes = append(report.Notes, automaticActions.notes...)
	report.Changes = plan.Describe()
	if report.DryRun {
		return report, nil
	}
	plan.Add(saveRegistryStep{ctx: ctx, repository: useCase.repository, library: library, previous: previous,
		hashSkills: hashed.skills, hashPlugins: hashed.plugins})
	if err := plan.Execute(NewChangeJournalDomain(useCase.root)); err != nil {
		report.Changes = nil
		return report, err
	}
	return report, nil
}

func pointsTo(path, target string) bool {
	linkTarget, err := os.Readlink(path)
	return err == nil && linkTarget == target
}
