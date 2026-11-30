package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CodeMachine0121/go-skill-manager/internal/adoption"
	"github.com/CodeMachine0121/go-skill-manager/internal/cli"
	"github.com/CodeMachine0121/go-skill-manager/internal/gitimport"
	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/infrastructure/git"
	"github.com/CodeMachine0121/go-skill-manager/internal/infrastructure/registrystore"
	"github.com/CodeMachine0121/go-skill-manager/internal/infrastructure/shell"
	"github.com/CodeMachine0121/go-skill-manager/internal/inventory"
	"github.com/CodeMachine0121/go-skill-manager/internal/plugins"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
	"github.com/CodeMachine0121/go-skill-manager/internal/relay"
	"github.com/CodeMachine0121/go-skill-manager/internal/terminal"
	"github.com/CodeMachine0121/go-skill-manager/internal/tui"
)

const libraryFolder = ".skills"

// applicationRequest is everything the process provides to the application.
type applicationRequest struct {
	// Context is cancelled when the developer interrupts (Ctrl-C).
	Context context.Context
	// Version is the version stamped in at build time; empty when none was.
	Version string
	// ModuleVersion is the version Go recorded for this module: a tag such as v1.2.3 for `go install ...@v1.2.3`,
	// "(devel)" for a build from a checkout.
	ModuleVersion string
	HomeDirectory string
	Input         io.Reader
	Output        io.Writer
	// ErrorOutput receives what must reach the caller's standard error untouched, such as an automatic action's report.
	ErrorOutput   io.Writer
	Interactive   bool
	GitExecutable string
	// Executable is this program's path, which assistants run to relay automatic actions.
	Executable string
}

// configurationFile is ~/.skills/.skillmgr/config.json.
type configurationFile struct {
	// SkillDirectories overrides where connections are placed for an assistant, e.g. {"codex": "/path"}.
	SkillDirectories map[string]string `json:"skillDirectories"`
}

// newApplication wires every concrete type: registry and git proxy, the assistant catalog, the use cases, and
// the commands that drive them.
func newApplication(request applicationRequest) (*cobra.Command, error) {
	shownVersion := request.Version
	if shownVersion == "" {
		shownVersion = "dev"
		if request.ModuleVersion != "" && request.ModuleVersion != "(devel)" {
			shownVersion = request.ModuleVersion
		}
	}
	library := filepath.Join(request.HomeDirectory, libraryFolder)
	metadata := filepath.Join(library, hub.MetadataDirectory)
	overrides, err := loadConfiguration(filepath.Join(metadata, "config.json"), request.HomeDirectory)
	if err != nil {
		return nil, err
	}
	catalog := provider.NewCatalogDomain(request.HomeDirectory, overrides)
	registry := registrystore.NewRegistryRepository(filepath.Join(metadata, "registry.json"))
	libraryUseCase := hub.NewLibraryUseCase(registry, catalog, library,
		provider.NewClaudeAutomaticActionForm(request.HomeDirectory, library),
		provider.NewCodexAutomaticActionForm(request.HomeDirectory, library, request.Executable),
		provider.NewAntigravityAutomaticActionForm(request.HomeDirectory, request.Executable))
	relayCommand := relay.NewRelayCommand(relay.NewRelayUseCase(shell.NewCommandProxy(), filepath.Join(metadata, "relay")))
	// An assistant reads the relay's answers as written: no home abbreviation, and reports on standard error.
	relayCommand.SetOut(request.Output)
	relayCommand.SetErr(request.ErrorOutput)
	adoptionUseCase := adoption.NewAdoptionUseCase(catalog, libraryUseCase)
	gitImportUseCase := gitimport.NewGitImportUseCase(git.NewGitRepositoryProxy(request.GitExecutable), libraryUseCase, filepath.Join(metadata, "cache"))
	inventoryUseCase := inventory.NewInventoryUseCase(catalog, libraryUseCase)
	pluginsUseCase := plugins.NewPluginsUseCase(libraryUseCase, catalog)
	output := terminal.NewHomeAbbreviatingWriter(request.Output, request.HomeDirectory)
	prompter := terminal.NewPrompter(request.Context, request.Input, output, request.Interactive)
	screen := tui.Dependencies{
		Inventory: inventoryUseCase, Library: libraryUseCase, Adoption: adoptionUseCase, GitImport: gitImportUseCase, Plugins: pluginsUseCase,
		HomeDirectory: request.HomeDirectory, LibraryDirectory: library,
	}

	root := cli.NewRootCommand(cli.RootRequest{
		Version:     shownVersion,
		Interactive: request.Interactive,
		OpenScreen: func(ctx context.Context) error {
			// The screen measures every line it draws and abbreviates the home folder itself, so it gets the raw output.
			return tui.Run(ctx, screen, request.Input, request.Output)
		},
		Commands: []*cobra.Command{
			cli.NewAddCommand(cli.AddDependencies{
				Adoption: adoptionUseCase, GitImport: gitImportUseCase, Catalog: catalog, Prompter: prompter, HomeDirectory: request.HomeDirectory,
			}),
			inventory.NewListCommand(inventoryUseCase),
			hub.NewLinkCommand(libraryUseCase, pluginsUseCase, catalog, prompter),
			hub.NewUnlinkCommand(libraryUseCase, pluginsUseCase, catalog, prompter),
			hub.NewRemoveCommand(libraryUseCase, pluginsUseCase, prompter),
			hub.NewSyncCommand(libraryUseCase),
			gitimport.NewUpdateCommand(gitImportUseCase, prompter),
			gitimport.NewRegroupCommand(gitImportUseCase, prompter),
			tui.NewScreenCommand(screen, request.Interactive, request.Output),
			relayCommand,
		},
	})
	root.SetIn(request.Input)
	root.SetOut(output)
	root.SetErr(output)
	return root, nil
}

// loadConfiguration reads assistant folder overrides; "~/" expands to home, and every folder must be absolute.
func loadConfiguration(path, home string) (map[provider.Assistant]string, error) {
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var configuration configurationFile
	if err := json.Unmarshal(content, &configuration); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	overrides := map[provider.Assistant]string{}
	for key, directory := range configuration.SkillDirectories {
		assistant, err := provider.NewAssistant(key)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if directory == "~" || strings.HasPrefix(directory, "~/") {
			directory = filepath.Join(home, strings.TrimPrefix(directory, "~"))
		}
		if !filepath.IsAbs(directory) {
			return nil, fmt.Errorf("%s: the %s folder %q must be an absolute path or start with ~/", path, assistant.DisplayName(), directory)
		}
		overrides[assistant] = directory
	}
	return overrides, nil
}
