package inventory

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/infrastructure/registrystore"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

type environment struct {
	home    string
	library string
	hub     *hub.LibraryUseCase
	useCase *InventoryUseCase
}

func newEnvironment(t *testing.T) environment {
	t.Helper()
	home := t.TempDir()
	library := filepath.Join(home, ".skills")
	registry := registrystore.NewRegistryRepository(filepath.Join(library, hub.MetadataDirectory, "registry.json"))
	catalog := provider.NewCatalogDomain(home, nil)
	libraryUseCase := hub.NewLibraryUseCase(registry, catalog, library)
	return environment{home: home, library: library, hub: libraryUseCase, useCase: NewInventoryUseCase(catalog, libraryUseCase)}
}

func (env environment) path(parts ...string) string {
	return filepath.Join(append([]string{env.home}, parts...)...)
}

// admit puts a skill into the library (copied, or linked when linked is true) and connects it.
func (env environment) admit(t *testing.T, name, content string, linked bool, assistants ...provider.Assistant) {
	t.Helper()
	source := env.path("sources", name)
	writeTree(t, source, map[string]string{"SKILL.md": content})
	placement := hub.PlacementCopy
	if linked {
		placement = hub.PlacementLink
	}
	_, err := env.hub.Admit(context.Background(), hub.AdmitRequest{Skills: []hub.AdmissionVo{{
		Name: name, Source: source, Placement: placement, Assistants: assistants,
	}}})
	require.NoError(t, err)
}

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for path, content := range files {
		full := filepath.Join(root, path)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
	}
}

func skillFile(name string) string {
	return "---\nname: " + name + "\ndescription: A skill\n---\nBody\n"
}
