package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CodeMachine0121/go-skill-manager/internal/adoption"
	"github.com/CodeMachine0121/go-skill-manager/internal/gitimport"
	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
	"github.com/CodeMachine0121/go-skill-manager/internal/terminal"
)

// AddDependencies is what `skillmgr add` needs.
type AddDependencies struct {
	Adoption      *adoption.AdoptionUseCase
	GitImport     *gitimport.GitImportUseCase
	Catalog       provider.CatalogDomain
	Prompter      *terminal.Prompter
	HomeDirectory string
}

type addOptions struct {
	assistants []string
	skills     []string
	plugins    []string
	as         string
	pluginAs   string
	from       string
	ref        string
	dryRun     bool
	yes        bool
}

// NewAddCommand builds `skillmgr add [name | path | owner/repo | url]`.
func NewAddCommand(dependencies AddDependencies) *cobra.Command {
	options := addOptions{}
	command := &cobra.Command{
		Use:   "add [name | path | owner/repo | url]",
		Short: "Take in a skill an assistant already has, a local folder, or skills from a repository",
		Long: "With a skill name, take in the skill an assistant already has.\n" +
			"With a folder (written as ./dir, /path or ~/path), take in the skills and slash commands it holds (they stay where they are).\n" +
			"With owner/repo or a repository address, download it and import the skills you choose; for a marketplace,\n" +
			"first choose its plugins, wherever each lives.\n" +
			"With nothing, pick from the skills assistants have that the library does not hold yet.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(command *cobra.Command, arguments []string) error {
			input := ""
			if len(arguments) == 1 {
				input = arguments[0]
			}
			flow := addFlow{dependencies: dependencies, options: options, out: command.OutOrStdout()}
			return flow.run(command.Context(), input)
		},
	}
	flags := command.Flags()
	flags.StringSliceVar(&options.assistants, "assistants", nil, "assistants to give the skills to: claude, codex, antigravity or all")
	flags.StringSliceVar(&options.skills, "skills", nil, "names of the skills to take in from a folder or repository")
	flags.StringSliceVar(&options.plugins, "plugins", nil, "names of the plugins to take from a marketplace")
	flags.StringVar(&options.as, "as", "", "take the skill in under a different name")
	flags.StringVar(&options.pluginAs, "plugin-as", "", "keep the plugin's skills in a library folder of this name instead of the plugin's own")
	flags.StringVar(&options.from, "from", "", "when several assistants have the named skill, take it from this one")
	flags.StringVar(&options.ref, "ref", "", "branch or tag of the repository")
	flags.BoolVar(&options.dryRun, "dry-run", false, "show what would change without changing anything")
	flags.BoolVarP(&options.yes, "yes", "y", false, "do not ask for confirmation")
	return command
}

type addFlow struct {
	dependencies AddDependencies
	options      addOptions
	out          io.Writer
}

func (flow addFlow) run(ctx context.Context, input string) error {
	classified := NewAddInputVo(input, flow.dependencies.HomeDirectory)
	switch classified.Kind {
	case AddInputUnmanaged:
		return flow.addExisting(ctx, adoption.ResolveRequest{})
	case AddInputPath:
		return flow.addExisting(ctx, adoption.ResolveRequest{Path: classified.Value})
	case AddInputRepository:
		return flow.addFromRepository(ctx, classified.Value)
	default:
		from := provider.Assistant("")
		if flow.options.from != "" {
			parsed, err := provider.NewAssistant(flow.options.from)
			if err != nil {
				return err
			}
			from = parsed
		}
		return flow.addExisting(ctx, adoption.ResolveRequest{Name: classified.Value, From: from})
	}
}

func (flow addFlow) addExisting(ctx context.Context, request adoption.ResolveRequest) error {
	resolution, err := flow.dependencies.Adoption.Resolve(ctx, request)
	if err != nil {
		return err
	}
	candidates, err := flow.chooseCandidates(request, resolution.Candidates)
	if err != nil || len(candidates) == 0 {
		if err == nil {
			fmt.Fprintln(flow.out, "Nothing selected.")
		}
		return err
	}
	flow.reportExcluded(resolution.Excluded)
	origins := []provider.Assistant{}
	for _, candidate := range candidates {
		if candidate.Assistant != "" {
			origins = append(origins, candidate.Assistant)
		}
	}
	assistants, err := flow.chooseAssistants(origins)
	if err != nil {
		return err
	}
	return flow.applyInPluginFolder(func(dryRun bool, pluginAs string) (hub.ChangeReportDto, error) {
		return flow.dependencies.Adoption.Adopt(ctx, adoption.AdoptionRequest{
			Candidates: candidates, Assistants: assistants, As: flow.options.as, PluginAs: pluginAs, DryRun: dryRun,
		})
	})
}

// chooseCandidates narrows what a search found: by --skills, by asking, or — for a name several assistants
// share — by asking which one.
func (flow addFlow) chooseCandidates(request adoption.ResolveRequest, candidates []adoption.CandidateDto) ([]adoption.CandidateDto, error) {
	if request.Name != "" {
		if len(candidates) == 1 {
			return candidates, nil
		}
		options := []string{}
		for _, candidate := range candidates {
			options = append(options, fmt.Sprintf("%s from %s (%s)", candidate.Name, candidate.Assistant.DisplayName(), candidate.Path))
		}
		choice, err := flow.dependencies.Prompter.Select(fmt.Sprintf("Several assistants have %s. Which one?", request.Name), options)
		if err != nil {
			return nil, fmt.Errorf("several assistants have %s; choose one with --from: %w", request.Name, err)
		}
		return candidates[choice : choice+1], nil
	}
	names := []string{}
	for _, candidate := range candidates {
		label := candidate.Name
		if candidate.Assistant != "" {
			label += " (" + candidate.Assistant.DisplayName() + ")"
		}
		names = append(names, label)
	}
	if request.Path == "" && len(flow.options.skills) == 0 && !flow.dependencies.Prompter.Interactive() {
		return nil, fmt.Errorf("name the skill to take in, or pass --skills: %w", terminal.ErrChoiceRequired)
	}
	chosen, err := flow.chooseNames("Skills to take in:", names, flow.options.skills)
	if err != nil {
		return nil, err
	}
	picked := []adoption.CandidateDto{}
	for index, candidate := range candidates {
		for _, name := range chosen {
			if name == names[index] || name == candidate.Name {
				picked = append(picked, candidate)
				break
			}
		}
	}
	return picked, nil
}

// chooseNames picks from options: exactly the names given on the command line, otherwise by asking with
// everything ticked.
func (flow addFlow) chooseNames(question string, options, given []string) ([]string, error) {
	if len(given) > 0 {
		return given, nil
	}
	ticked := make([]bool, len(options))
	for index := range ticked {
		ticked[index] = true
	}
	answer, err := flow.dependencies.Prompter.MultiSelect(question, options, ticked)
	if err != nil {
		return nil, err
	}
	chosen := []string{}
	for index, option := range options {
		if answer[index] {
			chosen = append(chosen, option)
		}
	}
	return chosen, nil
}

func (flow addFlow) chooseAssistants(preselected []provider.Assistant) ([]provider.Assistant, error) {
	if len(flow.options.assistants) > 0 {
		return provider.NewAssistants(flow.options.assistants)
	}
	return flow.dependencies.Prompter.ChooseAssistants("Give the skills to:", flow.dependencies.Catalog.Assistants(), preselected)
}

// applyInPluginFolder applies a change that may keep skills in a plugin folder. When the folder's name is taken, it
// asks for another one when someone can answer, and otherwise says which option gives it.
func (flow addFlow) applyInPluginFolder(change func(dryRun bool, pluginAs string) (hub.ChangeReportDto, error)) error {
	pluginAs := flow.options.pluginAs
	for {
		err := flow.apply(func(dryRun bool) (hub.ChangeReportDto, error) { return change(dryRun, pluginAs) })
		if !errors.Is(err, hub.ErrPluginFolderTaken) {
			return err
		}
		if !flow.dependencies.Prompter.Interactive() {
			return fmt.Errorf("%w; pass --plugin-as <folder> to keep the plugin under another folder name", err)
		}
		answer, askErr := flow.dependencies.Prompter.Ask("Keep this plugin's skills in which library folder instead?")
		if askErr != nil {
			return askErr
		}
		if answer == "" {
			fmt.Fprintln(flow.out, "Nothing changed.")
			return nil
		}
		pluginAs = answer
	}
}

// apply previews the change, asks for confirmation when someone can answer, then makes it.
func (flow addFlow) apply(change func(dryRun bool) (hub.ChangeReportDto, error)) error {
	presenter := hub.NewReportPresenter(flow.out)
	if flow.options.dryRun || (!flow.options.yes && flow.dependencies.Prompter.Interactive()) {
		report, err := change(true)
		presenter.Present(report)
		if err != nil || flow.options.dryRun {
			return err
		}
		proceed, err := flow.dependencies.Prompter.Confirm("Apply?", true)
		if err != nil {
			return err
		}
		if !proceed {
			fmt.Fprintln(flow.out, "Nothing changed.")
			return nil
		}
	}
	report, err := change(false)
	presenter.Present(report)
	return err
}

func (flow addFlow) reportExcluded(excluded []string) {
	if len(excluded) > 0 {
		fmt.Fprintln(flow.out, "not included: "+strings.Join(excluded, ", "))
	}
}
