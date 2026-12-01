package gitimport

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/infrastructure/registrystore"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

type environment struct {
	home     string
	library  string
	git      *MockGitRepositoryProxy
	registry *registrystore.RegistryRepository
	hub      *hub.LibraryUseCase
	useCase  *GitImportUseCase
}

func newEnvironment(t *testing.T) environment {
	t.Helper()
	home := t.TempDir()
	library := filepath.Join(home, ".skills")
	registry := registrystore.NewRegistryRepository(filepath.Join(library, hub.MetadataDirectory, "registry.json"))
	libraryUseCase := hub.NewLibraryUseCase(registry, provider.NewCatalogDomain(home, nil), library)
	git := new(MockGitRepositoryProxy)
	return environment{home: home, library: library, git: git, registry: registry, hub: libraryUseCase,
		useCase: NewGitImportUseCase(git, libraryUseCase, filepath.Join(library, hub.MetadataDirectory))}
}

// serves makes the mocked clone of the test repository at ref produce files at commit.
func (env environment) serves(t *testing.T, ref, commit string, files map[string]string) {
	t.Helper()
	env.git.On("Clone", mock.Anything, repositoryURL, ref, mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		writeTree(t, args.String(3), files)
	}).Return(commit, nil).Once()
}

// servesClone is serves at the default branch, with the clone's history folder, whose HEAD names commit.
func (env environment) servesClone(t *testing.T, commit string, files map[string]string) {
	t.Helper()
	cloned := map[string]string{".git/HEAD": "ref: " + commit}
	for path, content := range files {
		cloned[path] = content
	}
	env.serves(t, "", commit, cloned)
}

// downloadsLeft lists the clones still waiting among the downloads.
func (env environment) downloadsLeft(t *testing.T) []string {
	t.Helper()
	entries, _ := os.ReadDir(filepath.Join(env.library, hub.MetadataDirectory, "downloads"))
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func (env environment) saved(t *testing.T) hub.RegistryRecord {
	t.Helper()
	record, err := env.registry.Load(context.Background())
	require.NoError(t, err)
	return record
}

// skillPath is where the library keeps skill name.
func (env environment) skillPath(t *testing.T, name string) string {
	t.Helper()
	snapshot, err := env.hub.Snapshot(context.Background())
	require.NoError(t, err)
	for _, librarySkill := range snapshot.Skills {
		if librarySkill.Name == name {
			return librarySkill.Path
		}
	}
	t.Fatalf("the library holds no %s", name)
	return ""
}

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for path, content := range files {
		full := filepath.Join(root, path)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(content)
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func skillFile(name, description string) string {
	return "---\nname: " + name + "\ndescription: " + description + "\n---\nBody\n"
}
