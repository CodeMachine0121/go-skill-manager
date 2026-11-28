package hub

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

const (
	completeSkill = "---\nname: my-notes\ndescription: Personal notes\n---\nBody\n"
	unnamedSkill  = "---\ndescription: Personal notes\n---\nBody\n"
)

type environment struct {
	home     string
	library  string
	registry *MockRegistryRepository
	saved    *RegistryRecord
	useCase  *LibraryUseCase
	catalog  provider.CatalogDomain
}

func newEnvironment(t *testing.T, record RegistryRecord) environment {
	t.Helper()
	home := t.TempDir()
	library := filepath.Join(home, ".skills")
	registry := new(MockRegistryRepository)
	saved := new(RegistryRecord)
	registry.On("Load", mock.Anything).Return(record, nil)
	registry.On("Save", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		*saved = args.Get(1).(RegistryRecord)
	}).Return(nil).Maybe()
	catalog := provider.NewCatalogDomain(home, nil)
	return environment{home: home, library: library, registry: registry, saved: saved, catalog: catalog,
		useCase: NewLibraryUseCase(registry, catalog, library)}
}

func (env environment) path(parts ...string) string {
	return filepath.Join(append([]string{env.home}, parts...)...)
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

func isRealDirectory(t *testing.T, path string) bool {
	t.Helper()
	info, err := os.Lstat(path)
	return err == nil && info.IsDir()
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}
