package hub

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// journalFileName is the file that holds the change in progress.
const journalFileName = "journal.json"

// ChangeJournalDomain writes a change down step by step before making it, so a change the process did not live to
// finish can be rolled back later instead of leaving the library half-changed.
type ChangeJournalDomain struct {
	path  string
	steps []JournalStepRecord
}

// NewChangeJournalDomain keeps the journal of the library rooted at root.
func NewChangeJournalDomain(root string) *ChangeJournalDomain {
	return &ChangeJournalDomain{path: filepath.Join(root, MetadataDirectory, journalFileName)}
}

// Interrupted tells whether a change was left unfinished.
func (journal *ChangeJournalDomain) Interrupted() bool {
	_, err := os.Lstat(journal.path)
	return err == nil
}

// Begin writes step down, synced to disk, before it is made.
func (journal *ChangeJournalDomain) Begin(step JournalStepRecord) error {
	journal.steps = append(journal.steps, step)
	content, err := json.Marshal(JournalRecord{Steps: journal.steps})
	if err != nil {
		return fmt.Errorf("write the journal: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(journal.path), directoryMode); err != nil {
		return fmt.Errorf("write the journal: %w", err)
	}
	temporary := journal.path + ".tmp"
	file, err := os.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, fileMode)
	if err != nil {
		return fmt.Errorf("write the journal: %w", err)
	}
	_, writeErr := file.Write(content)
	syncErr := file.Sync()
	if err := errors.Join(writeErr, syncErr, file.Close()); err != nil {
		return fmt.Errorf("write the journal: %w", err)
	}
	if err := os.Rename(temporary, journal.path); err != nil {
		return fmt.Errorf("write the journal: %w", err)
	}
	return nil
}

// Finish forgets the change: it was made in full, or undone in full.
func (journal *ChangeJournalDomain) Finish() error {
	journal.steps = nil
	if err := os.Remove(journal.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("finish the journal: %w", err)
	}
	return nil
}

// Steps reads the unfinished change's steps, in the order they were begun.
func (journal *ChangeJournalDomain) Steps() ([]JournalStepRecord, error) {
	content, err := os.ReadFile(journal.path)
	if err != nil {
		return nil, fmt.Errorf("read the journal: %w", err)
	}
	var record JournalRecord
	if err := json.Unmarshal(content, &record); err != nil {
		return nil, fmt.Errorf("read the journal %s: %w", journal.path, ErrCorruptJournal)
	}
	return record.Steps, nil
}

// RollBack undoes the unfinished change, last step first, and forgets it once every step is undone. It returns what
// it put back.
func (journal *ChangeJournalDomain) RollBack(ctx context.Context, repository iRegistryRepository) ([]string, error) {
	steps, err := journal.Steps()
	if err != nil {
		return nil, err
	}
	undone := []string{}
	failures := []error{}
	for index := len(steps) - 1; index >= 0; index-- {
		description, err := steps[index].ToDomain().RollBack(ctx, repository)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if description != "" {
			undone = append(undone, description)
		}
	}
	if len(failures) > 0 {
		return undone, fmt.Errorf("roll back the interrupted change: %w", errors.Join(failures...))
	}
	return undone, journal.Finish()
}

// InterruptedStepDomain is a step of a change that may or may not have been made when the change stopped. Rolling it
// back looks at what is there now and puts back only what the step changed, so a step that never started is left
// alone.
type InterruptedStepDomain struct {
	record JournalStepRecord
}

// RollBack puts back what the step changed, and says what it put back; nothing to put back says nothing.
func (step InterruptedStepDomain) RollBack(ctx context.Context, repository iRegistryRepository) (string, error) {
	record := step.record
	switch record.Kind {
	case "move":
		return step.rollBackMove()
	case "copy":
		if record.Existed || !present(record.To) {
			return "", nil
		}
		return "removed " + record.To, removeAll(record.To)
	case "write":
		return step.rollBackWrite()
	case "link":
		if record.Existed || !pointsTo(record.Path, record.Target) {
			return "", nil
		}
		return "removed the link " + record.Path, removeAll(record.Path)
	case "unlink":
		if record.Target == "" || present(record.Path) {
			return "", nil
		}
		if err := os.Symlink(record.Target, record.Path); err != nil {
			return "", fmt.Errorf("restore link %s: %w", record.Path, err)
		}
		return "restored the link " + record.Path, nil
	case "remove":
		if !present(record.To) || present(record.Path) {
			return "", nil
		}
		if err := os.Rename(record.To, record.Path); err != nil {
			return "", fmt.Errorf("restore %s: %w", record.Path, err)
		}
		return "restored " + record.Path, nil
	case "registry":
		if record.Registry == nil {
			return "", nil
		}
		if err := repository.Save(ctx, *record.Registry); err != nil {
			return "", fmt.Errorf("restore the registry: %w", err)
		}
		return "", nil
	case "settings":
		return step.rollBackSettings()
	}
	return "", fmt.Errorf("%q: %w", record.Kind, ErrCorruptJournal)
}

// rollBackMove puts a folder back where it was moved from. A move across filesystems may have stopped anywhere: the
// copy partly made (the original is whole), or the original set aside after the copy was verified.
func (step InterruptedStepDomain) rollBackMove() (string, error) {
	record := step.record
	if record.Existed {
		return "", nil
	}
	if aside := movedAsidePath(record.From); present(aside) {
		if present(record.From) {
			return "", fmt.Errorf("%s and %s both exist: %w", record.From, aside, ErrPathExists)
		}
		if err := removeAll(aside); err != nil {
			return "", err
		}
	}
	switch {
	case present(record.From) && present(record.To):
		return "removed the unfinished copy " + record.To, removeAll(record.To)
	case present(record.To):
		if err := (moveTreeStep{from: record.To, to: record.From}).apply(); err != nil {
			return "", err
		}
		return "moved " + record.To + " back to " + record.From, nil
	}
	return "", nil
}

// rollBackWrite puts a written file back as it was: removed, its previous content, or the link it was.
func (step InterruptedStepDomain) rollBackWrite() (string, error) {
	record := step.record
	if record.Directory != "" {
		if record.Existed || !present(record.Directory) {
			return "", nil
		}
		return "removed " + record.Directory, removeAll(record.Directory)
	}
	switch {
	case record.Target != "":
		if pointsTo(record.Path, record.Target) {
			return "", nil
		}
		if err := removeAll(record.Path); err != nil {
			return "", err
		}
		if err := os.Symlink(record.Target, record.Path); err != nil {
			return "", fmt.Errorf("restore link %s: %w", record.Path, err)
		}
	case !record.HadPrevious:
		if !present(record.Path) {
			return "", nil
		}
		if err := removeAll(record.Path); err != nil {
			return "", err
		}
	default:
		if current, err := os.ReadFile(record.Path); err == nil && bytes.Equal(current, record.Previous) {
			return "", nil
		}
		if err := os.WriteFile(record.Path, record.Previous, fileMode); err != nil {
			return "", fmt.Errorf("restore %s: %w", record.Path, err)
		}
	}
	return "restored " + record.Path, nil
}

// rollBackSettings puts an assistant's settings back, but only while they still hold what the step wrote: anything
// else is someone's later edit and is left alone.
func (step InterruptedStepDomain) rollBackSettings() (string, error) {
	record := step.record
	current, err := os.ReadFile(record.Path)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !bytes.Equal(current, record.Content)) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read %s: %w", record.Path, err)
	}
	settings := rewriteSettingsStep{path: record.Path, expected: record.Previous, existed: record.HadPrevious, createdDirectory: new(string)}
	if !record.Existed {
		*settings.createdDirectory = record.Directory
	}
	if err := settings.undo(); err != nil {
		return "", err
	}
	return "restored " + record.Path, nil
}

// present tells whether anything, a link included, is at path.
func present(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}
