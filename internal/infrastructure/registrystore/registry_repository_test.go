package registrystore

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
)

func TestRegistryRepository_RoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".skills", ".skillmgr", "registry.json")
	repository := NewRegistryRepository(path)
	record := hub.RegistryRecord{
		Version: hub.RegistryVersion,
		Skills: map[string]hub.SkillRecord{
			"prd": {Kind: "linked", Target: "/work/prd", Origin: hub.OriginRecord{Type: "folder", Path: "/work/prd"}},
		},
		Connections: []hub.ConnectionRecord{{Skill: "prd", Assistant: "claude", Path: "/home/.claude/skills/prd"}},
	}

	require.NoError(t, repository.Save(context.Background(), record))
	loaded, err := repository.Load(context.Background())

	require.NoError(t, err)
	assert.Equal(t, record, loaded)
	entries, err := os.ReadDir(filepath.Dir(path))
	require.NoError(t, err)
	assert.Len(t, entries, 1)
}

func TestRegistryRepository_Load(t *testing.T) {
	tests := []struct {
		name          string
		content       *string
		expected      hub.RegistryRecord
		expectedError error
	}{
		{name: "a missing file is an empty library", expected: hub.RegistryRecord{Version: 1, Skills: map[string]hub.SkillRecord{}}},
		{name: "a file without skills", content: pointer(`{"version":1}`), expected: hub.RegistryRecord{Version: 1, Skills: map[string]hub.SkillRecord{}}},
		{name: "a corrupt file", content: pointer(`{not json`), expectedError: ErrCorruptRegistry},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "registry.json")
			if testCase.content != nil {
				require.NoError(t, os.WriteFile(path, []byte(*testCase.content), 0o644))
			}

			record, err := NewRegistryRepository(path).Load(context.Background())

			if testCase.expectedError != nil {
				assert.ErrorIs(t, err, testCase.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.expected, record)
		})
	}
}

func TestRegistryRepository_Failures(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "file"), []byte("x"), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "registry-is-a-folder.json", "x"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "locked"), 0o555))
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(root, "locked"), 0o755) })

	_, readErr := NewRegistryRepository(filepath.Join(root, "registry-is-a-folder.json")).Load(context.Background())
	mkdirErr := NewRegistryRepository(filepath.Join(root, "file", "registry.json")).Save(context.Background(), hub.RegistryRecord{})
	tempErr := NewRegistryRepository(filepath.Join(root, "locked", "registry.json")).Save(context.Background(), hub.RegistryRecord{})
	renameErr := NewRegistryRepository(filepath.Join(root, "registry-is-a-folder.json")).Save(context.Background(), hub.RegistryRecord{})

	assert.ErrorContains(t, readErr, "read")
	assert.ErrorContains(t, mkdirErr, "create")
	assert.ErrorContains(t, tempErr, "create temporary registry")
	assert.ErrorContains(t, renameErr, "replace")
}

func pointer(value string) *string {
	return &value
}
