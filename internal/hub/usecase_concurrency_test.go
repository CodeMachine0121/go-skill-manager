package hub_test

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/infrastructure/registrystore"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

func TestLibraryUseCase_ConcurrentChangesKeepEveryRecord(t *testing.T) {
	home := t.TempDir()
	library := filepath.Join(home, ".skills")
	registry := registrystore.NewRegistryRepository(filepath.Join(library, hub.MetadataDirectory, "registry.json"))
	useCase := hub.NewLibraryUseCase(registry, provider.NewCatalogDomain(home, nil), library)
	names := []string{"alpha", "beta", "gamma", "delta", "epsilon", "zeta", "eta", "theta"}
	for _, name := range names {
		source := filepath.Join(home, "sources", name)
		require.NoError(t, os.MkdirAll(source, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(source, "SKILL.md"), []byte("---\nname: "+name+"\ndescription: d\n---\n"), 0o644))
		_, err := useCase.Admit(context.Background(), hub.AdmitRequest{Skills: []hub.AdmissionVo{{Name: name, Source: source, Placement: hub.PlacementCopy}}})
		require.NoError(t, err)
	}

	var group sync.WaitGroup
	for _, name := range names {
		group.Add(1)
		go func() {
			defer group.Done()
			_, err := useCase.Connect(context.Background(), hub.ConnectionRequest{Skill: name, Assistants: []provider.Assistant{provider.Codex}})
			assert.NoError(t, err)
		}()
	}
	group.Wait()

	record, err := registry.Load(context.Background())
	require.NoError(t, err)
	assert.Len(t, record.Connections, len(names))
	entries, err := os.ReadDir(filepath.Join(library, hub.MetadataDirectory))
	require.NoError(t, err)
	files := []string{}
	for _, entry := range entries {
		files = append(files, entry.Name())
	}
	assert.ElementsMatch(t, []string{"registry.json", "lock"}, files, "no temporary registry is left behind")
}
