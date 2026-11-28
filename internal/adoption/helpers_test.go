package adoption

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
	home     string
	library  string
	registry *registrystore.RegistryRepository
	hub      *hub.LibraryUseCase
	useCase  *AdoptionUseCase
}

func newEnvironment(t *testing.T) environment {
	t.Helper()
	home := t.TempDir()
	library := filepath.Join(home, ".skills")
	registry := registrystore.NewRegistryRepository(filepath.Join(library, hub.MetadataDirectory, "registry.json"))
	catalog := provider.NewCatalogDomain(home, nil)
	libraryUseCase := hub.NewLibraryUseCase(registry, catalog, library)
	return environment{home: home, library: library, registry: registry, hub: libraryUseCase,
		useCase: NewAdoptionUseCase(catalog, libraryUseCase)}
}

func (env environment) path(parts ...string) string {
	return filepath.Join(append([]string{env.home}, parts...)...)
}

func (env environment) saved(t *testing.T) hub.RegistryRecord {
	t.Helper()
	record, err := env.registry.Load(context.Background())
	require.NoError(t, err)
	return record
}

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for path, content := range files {
		full := filepath.Join(root, path)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
	}
}

func link(t *testing.T, target, path string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.Symlink(target, path))
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(content)
}

func linkTarget(t *testing.T, path string) string {
	t.Helper()
	target, err := os.Readlink(path)
	require.NoError(t, err)
	return target
}

func isRealDirectory(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir()
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func resolved(t *testing.T, path string) string {
	t.Helper()
	canonical, err := filepath.EvalSymlinks(path)
	require.NoError(t, err)
	return canonical
}

func skillFile(name string) string {
	if name == "" {
		return "---\ndescription: A skill\n---\nBody\n"
	}
	return "---\nname: " + name + "\ndescription: A skill\n---\nBody\n"
}
