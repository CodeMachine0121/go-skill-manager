package hub

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

const (
	directoryMode = 0o755
	fileMode      = 0o644
)

// writeFileStep writes a file, optionally creating the folder that holds it. A file that is a link is replaced by
// a regular file rather than written through, so the file it pointed to is never changed.
type writeFileStep struct {
	path            string
	content         []byte
	createDirectory string
	description     string
	previous        *[]byte
	previousLink    *string
}

func newWriteFileStep(path string, content []byte, createDirectory, description string) writeFileStep {
	return writeFileStep{path: path, content: content, createDirectory: createDirectory, description: description,
		previous: new([]byte), previousLink: new(string)}
}

func (step writeFileStep) apply() error {
	if step.createDirectory != "" {
		if _, err := os.Lstat(step.createDirectory); err == nil {
			return fmt.Errorf("%s: %w", step.createDirectory, ErrPathExists)
		}
		if err := os.MkdirAll(step.createDirectory, directoryMode); err != nil {
			return fmt.Errorf("create %s: %w", step.createDirectory, err)
		}
	}
	if target, err := os.Readlink(step.path); err == nil {
		*step.previousLink = target
		if err := os.Remove(step.path); err != nil {
			return fmt.Errorf("replace link %s: %w", step.path, err)
		}
	}
	previous, err := os.ReadFile(step.path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read %s: %w", step.path, err)
	}
	*step.previous = previous
	if err := os.WriteFile(step.path, step.content, fileMode); err != nil {
		return fmt.Errorf("write %s: %w", step.path, err)
	}
	return nil
}

func (step writeFileStep) undo() error {
	if step.createDirectory != "" {
		return removeAll(step.createDirectory)
	}
	if *step.previousLink != "" {
		if err := removeAll(step.path); err != nil {
			return err
		}
		return createSymlinkStep{path: step.path, target: *step.previousLink}.apply()
	}
	if *step.previous == nil {
		return removeAll(step.path)
	}
	if err := os.WriteFile(step.path, *step.previous, fileMode); err != nil {
		return fmt.Errorf("restore %s: %w", step.path, err)
	}
	return nil
}

func (step writeFileStep) describe() string {
	return step.description
}

func (step writeFileStep) journal() JournalStepRecord {
	record := JournalStepRecord{Kind: "write", Path: step.path}
	if step.createDirectory != "" {
		record.Directory, record.Existed = step.createDirectory, present(step.createDirectory)
		return record
	}
	if target, err := os.Readlink(step.path); err == nil {
		record.Target = target
		return record
	}
	if content, err := os.ReadFile(step.path); err == nil {
		record.HadPrevious, record.Previous = true, content
	}
	return record
}

// createSymlinkStep creates a link at path pointing to target.
type createSymlinkStep struct {
	path        string
	target      string
	description string
}

func (step createSymlinkStep) apply() error {
	if err := os.MkdirAll(filepath.Dir(step.path), directoryMode); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(step.path), err)
	}
	if err := os.Symlink(step.target, step.path); err != nil {
		return fmt.Errorf("link %s: %w", step.path, err)
	}
	return nil
}

func (step createSymlinkStep) undo() error {
	if err := os.Remove(step.path); err != nil {
		return fmt.Errorf("remove link %s: %w", step.path, err)
	}
	return nil
}

func (step createSymlinkStep) describe() string {
	return step.description
}

func (step createSymlinkStep) journal() JournalStepRecord {
	return JournalStepRecord{Kind: "link", Path: step.path, Target: step.target, Existed: present(step.path)}
}

// removeSymlinkStep removes the link at path.
type removeSymlinkStep struct {
	path        string
	description string
	target      *string
}

func newRemoveSymlinkStep(path, description string) removeSymlinkStep {
	return removeSymlinkStep{path: path, description: description, target: new(string)}
}

func (step removeSymlinkStep) apply() error {
	target, err := os.Readlink(step.path)
	if err != nil {
		return fmt.Errorf("read link %s: %w", step.path, err)
	}
	*step.target = target
	if err := os.Remove(step.path); err != nil {
		return fmt.Errorf("remove link %s: %w", step.path, err)
	}
	return nil
}

func (step removeSymlinkStep) undo() error {
	if err := os.Symlink(*step.target, step.path); err != nil {
		return fmt.Errorf("restore link %s: %w", step.path, err)
	}
	return nil
}

func (step removeSymlinkStep) describe() string {
	return step.description
}

func (step removeSymlinkStep) journal() JournalStepRecord {
	target, _ := os.Readlink(step.path)
	return JournalStepRecord{Kind: "unlink", Path: step.path, Target: target}
}

// saveRegistryStep persists the library's remembered state, fingerprinting freshly written skills first.
type saveRegistryStep struct {
	ctx         context.Context
	repository  iRegistryRepository
	library     *LibraryDomain
	previous    RegistryRecord
	hashSkills  []string
	hashPlugins []string
}

func (step saveRegistryStep) apply() error {
	for _, folder := range step.hashPlugins {
		places := []string{}
		for _, name := range step.library.SkillsIn(folder) {
			record, _ := step.library.Skill(name)
			places = append(places, record.Place)
		}
		hash, err := skill.NewPluginTreeDomain(step.library.PluginPath(folder), places).SharedContentHash()
		if err != nil {
			return err
		}
		step.library.SetPluginHash(folder, hash)
	}
	for _, name := range step.hashSkills {
		hash, err := skill.NewFolderDomain(step.library.SkillPath(name)).ContentHash()
		if err != nil {
			return err
		}
		record, _ := step.library.Skill(name)
		origin := record.Origin
		origin.ContentHash = hash
		step.library.SetOrigin(name, origin)
	}
	if err := step.repository.Save(step.ctx, step.library.ToEntity()); err != nil {
		return fmt.Errorf("save registry: %w", err)
	}
	return nil
}

func (step saveRegistryStep) undo() error {
	if err := step.repository.Save(step.ctx, step.previous); err != nil {
		return fmt.Errorf("restore registry: %w", err)
	}
	return nil
}

func (step saveRegistryStep) describe() string {
	return ""
}

func (step saveRegistryStep) journal() JournalStepRecord {
	previous := step.previous
	return JournalStepRecord{Kind: "registry", Registry: &previous}
}
