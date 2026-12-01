// Package registrystore keeps the library's registry as a JSON file.
package registrystore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
)

// ErrCorruptRegistry means the registry file exists but cannot be read as a registry.
var ErrCorruptRegistry = errors.New("the registry file is not valid JSON; fix or remove it")

// RegistryRepository stores the registry in one JSON file.
type RegistryRepository struct {
	path string
}

// NewRegistryRepository stores the registry at path.
func NewRegistryRepository(path string) *RegistryRepository {
	return &RegistryRepository{path: path}
}

// Load reads the registry; a missing file is an empty library.
func (repository *RegistryRepository) Load(_ context.Context) (hub.RegistryRecord, error) {
	content, err := os.ReadFile(repository.path)
	if errors.Is(err, fs.ErrNotExist) {
		return hub.RegistryRecord{Version: hub.RegistryVersion, Skills: map[string]hub.SkillRecord{}}, nil
	}
	if err != nil {
		return hub.RegistryRecord{}, fmt.Errorf("read %s: %w", repository.path, err)
	}
	var record hub.RegistryRecord
	if err := json.Unmarshal(content, &record); err != nil {
		return hub.RegistryRecord{}, fmt.Errorf("%s: %w", repository.path, ErrCorruptRegistry)
	}
	if record.Skills == nil {
		record.Skills = map[string]hub.SkillRecord{}
	}
	return record, nil
}

// Save writes the registry atomically: to a temporary file first, then renamed into place.
func (repository *RegistryRepository) Save(_ context.Context, record hub.RegistryRecord) error {
	content, _ := json.MarshalIndent(record, "", "  ")
	directory := filepath.Dir(repository.path)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", directory, err)
	}
	temporary := fmt.Sprintf("%s.%d-%d.tmp", repository.path, os.Getpid(), time.Now().UnixNano())
	file, err := os.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("create temporary registry %s: %w", temporary, err)
	}
	// The content reaches the disk before the rename, so a power cut leaves the old registry or the new one, never an
	// empty file.
	_, writeErr := file.Write(append(content, '\n'))
	syncErr := file.Sync()
	if err := errors.Join(writeErr, syncErr, file.Close()); err != nil {
		_ = os.Remove(temporary)
		return fmt.Errorf("write temporary registry %s: %w", temporary, err)
	}
	if err := os.Rename(temporary, repository.path); err != nil {
		_ = os.Remove(temporary)
		return fmt.Errorf("replace %s: %w", repository.path, err)
	}
	// Syncing the folder records the rename itself; where a filesystem cannot, the rename still stands.
	if folder, err := os.Open(directory); err == nil {
		_ = folder.Sync()
		_ = folder.Close()
	}
	return nil
}
