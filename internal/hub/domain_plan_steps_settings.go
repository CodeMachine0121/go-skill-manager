package hub

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// rewriteSettingsStep writes an assistant's settings file, but only while it still holds what the change was planned
// from; undo puts the planned-from content back, or removes a file the step created.
type rewriteSettingsStep struct {
	path             string
	expected         []byte
	existed          bool
	content          []byte
	description      string
	createdDirectory *string
}

func newRewriteSettingsStep(path string, expected []byte, existed bool, content []byte, description string) rewriteSettingsStep {
	return rewriteSettingsStep{path: path, expected: expected, existed: existed, content: content, description: description,
		createdDirectory: new(string)}
}

func (step rewriteSettingsStep) apply() error {
	current, err := os.ReadFile(step.path)
	exists := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read %s: %w", step.path, err)
	}
	if exists != step.existed || !bytes.Equal(current, step.expected) {
		return fmt.Errorf("%s: %w", step.path, ErrSettingsChanged)
	}
	directory := filepath.Dir(step.path)
	if _, err := os.Stat(directory); errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(directory, directoryMode); err != nil {
			return fmt.Errorf("create %s: %w", directory, err)
		}
		*step.createdDirectory = directory
	}
	return step.write(step.content)
}

func (step rewriteSettingsStep) undo() error {
	if step.existed {
		return step.write(step.expected)
	}
	if err := removeAll(step.path); err != nil {
		return err
	}
	if *step.createdDirectory != "" {
		return removeAll(*step.createdDirectory)
	}
	return nil
}

func (step rewriteSettingsStep) describe() string {
	return step.description
}

func (step rewriteSettingsStep) journal() JournalStepRecord {
	directory := filepath.Dir(step.path)
	return JournalStepRecord{Kind: "settings", Path: step.path, HadPrevious: step.existed, Previous: step.expected,
		Content: step.content, Directory: directory, Existed: present(directory)}
}

// write replaces the settings file in one rename, so a crash never leaves the developer's settings cut short; the
// file keeps its permissions.
func (step rewriteSettingsStep) write(content []byte) error {
	mode := os.FileMode(fileMode)
	if info, err := os.Stat(step.path); err == nil {
		mode = info.Mode().Perm()
		// A file the developer made read-only stays theirs: a rename would replace it regardless.
		file, err := os.OpenFile(step.path, os.O_WRONLY, 0)
		if err != nil {
			return fmt.Errorf("write %s: %w", step.path, err)
		}
		_ = file.Close()
	}
	temporary, err := os.CreateTemp(filepath.Dir(step.path), "."+filepath.Base(step.path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("write %s: %w", step.path, err)
	}
	defer func() { _ = os.Remove(temporary.Name()) }()
	_, writeErr := temporary.Write(content)
	syncErr := temporary.Sync()
	closeErr := temporary.Close()
	if err := errors.Join(writeErr, syncErr, closeErr, os.Chmod(temporary.Name(), mode)); err != nil {
		return fmt.Errorf("write %s: %w", step.path, err)
	}
	if err := os.Rename(temporary.Name(), step.path); err != nil {
		return fmt.Errorf("write %s: %w", step.path, err)
	}
	return nil
}
