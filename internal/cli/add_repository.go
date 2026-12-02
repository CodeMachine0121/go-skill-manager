package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/CodeMachine0121/go-skill-manager/internal/gitimport"
	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

func (flow addFlow) addFromRepository(ctx context.Context, reference string) error {
	preview, err := flow.dependencies.GitImport.Fetch(ctx, gitimport.FetchRequest{Reference: reference, Ref: flow.options.ref})
	if err != nil {
		return err
	}
	// The clones wait only for this import: whatever happens, they are gone once it is over.
	fetched := preview
	defer func() {
		flow.dependencies.GitImport.Discard(fetched)
		flow.dependencies.GitImport.Discard(preview)
	}()
	if preview.Kind != skill.SourceKindMarketplace && len(flow.options.plugins) > 0 {
		return fmt.Errorf("%s: %w", preview.Repository, gitimport.ErrNotMarketplace)
	}
	if preview.Kind == skill.SourceKindMarketplace {
		fmt.Fprintf(flow.out, "Downloaded %s @ %s: %s · %d plugins\n", preview.Repository, gitimport.ShortCommit(preview.Commit), preview.Kind, len(preview.Bundles))
		preview, err = flow.chooseBundles(ctx, preview)
		if err != nil || len(preview.Skills)+len(preview.Commands) == 0 {
			return err
		}
		fmt.Fprintf(flow.out, "Chosen plugins: %d skills · %d slash commands\n", len(preview.Skills), len(preview.Commands))
	} else {
		fmt.Fprintf(flow.out, "Downloaded %s @ %s: %s · %d skills · %d slash commands\n",
			preview.Repository, gitimport.ShortCommit(preview.Commit), preview.Kind, len(preview.Skills), len(preview.Commands))
	}
	names := []string{}
	for _, importable := range append(append([]gitimport.ImportableDto{}, preview.Skills...), preview.Commands...) {
		names = append(names, importable.Name)
	}
	chosen, err := flow.chooseNames("Skills to import:", names, flow.options.skills)
	if err != nil || len(chosen) == 0 {
		if err == nil {
			fmt.Fprintln(flow.out, "Nothing selected.")
		}
		return err
	}
	flow.reportExcluded(preview.Excluded)
	assistants, err := flow.chooseAssistants(nil)
	if err != nil {
		return err
	}
	return flow.applyInPluginFolder(func(dryRun bool, pluginAs string) (hub.ChangeReportDto, error) {
		return flow.dependencies.GitImport.Import(ctx, gitimport.ImportRequest{
			Preview: preview, Names: chosen, Assistants: assistants, As: flow.options.as, PluginAs: pluginAs, DryRun: dryRun,
		})
	})
}

// chooseBundles picks a marketplace's plugins (by --plugins, by asking, or all), downloads them, and settles the
// ones that could not be downloaded: skipped when the developer says so, otherwise the import is cancelled.
func (flow addFlow) chooseBundles(ctx context.Context, preview gitimport.ImportPreviewDto) (gitimport.ImportPreviewDto, error) {
	supported := []string{}
	for _, bundle := range preview.Bundles {
		if !bundle.Supported {
			fmt.Fprintf(flow.out, "  %s: %s\n", bundle.Name, bundle.Reason)
			continue
		}
		supported = append(supported, bundle.Name)
	}
	chosen, err := flow.chooseNames("Plugins to import:", supported, flow.options.plugins)
	if err != nil || len(chosen) == 0 {
		if err == nil {
			fmt.Fprintln(flow.out, "Nothing selected.")
		}
		return gitimport.ImportPreviewDto{}, err
	}
	preview, err = flow.dependencies.GitImport.ChooseBundles(ctx, gitimport.BundleChoiceRequest{Preview: preview, Bundles: chosen})
	if err != nil {
		return gitimport.ImportPreviewDto{}, err
	}
	for _, notice := range preview.Notices {
		fmt.Fprintln(flow.out, notice.Reason)
	}
	if len(preview.Unreachable) == 0 {
		return preview, nil
	}
	problems := []string{}
	skipped := []string{}
	for _, problem := range preview.Unreachable {
		problems = append(problems, fmt.Sprintf("%s could not be downloaded (%s)", problem.Bundle, problem.Reason))
		skipped = append(skipped, problem.Bundle)
	}
	if !flow.dependencies.Prompter.Interactive() || flow.options.yes {
		fmt.Fprintln(flow.out, "Import cancelled: "+strings.Join(problems, "; "))
		return gitimport.ImportPreviewDto{}, gitimport.ErrImportCancelled
	}
	fmt.Fprintln(flow.out, strings.Join(problems, "\n"))
	choice, err := flow.dependencies.Prompter.Select("Go on without them?", []string{"Skip " + strings.Join(skipped, ", "), "Cancel import"})
	if err != nil {
		return gitimport.ImportPreviewDto{}, err
	}
	if choice == 1 {
		fmt.Fprintln(flow.out, "Import cancelled.")
		return gitimport.ImportPreviewDto{}, gitimport.ErrImportCancelled
	}
	for _, bundle := range skipped {
		fmt.Fprintf(flow.out, "%s was skipped: it could not be downloaded\n", bundle)
	}
	return preview, nil
}
