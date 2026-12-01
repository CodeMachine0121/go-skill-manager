package hub

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

const (
	directoryMode = 0o755
	fileMode      = 0o644
)

// moveTreeStep moves a folder; across filesystems it copies, verifies, then deletes the original.
type moveTreeStep struct {
	from        string
	to          string
	description string
	rename      func(from, to string) error
	copy        func(from, to string) error
}

func (step moveTreeStep) apply() error {
	return step.move(step.from, step.to)
}

func (step moveTreeStep) undo() error {
	return step.move(step.to, step.from)
}

func (step moveTreeStep) describe() string {
	return step.description
}

func (step moveTreeStep) journal() JournalStepRecord {
	return JournalStepRecord{Kind: "move", From: step.from, To: step.to, Existed: present(step.to)}
}

func (step moveTreeStep) move(from, to string) error {
	if _, err := os.Lstat(to); err == nil {
		return fmt.Errorf("%s: %w", to, ErrPathExists)
	}
	if err := os.MkdirAll(filepath.Dir(to), directoryMode); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(to), err)
	}
	rename := step.rename
	if rename == nil {
		rename = os.Rename
	}
	err := rename(from, to)
	if !errors.Is(err, syscall.EXDEV) {
		if err != nil {
			return fmt.Errorf("move %s: %w", from, err)
		}
		return nil
	}
	copyFolder := step.copy
	if copyFolder == nil {
		copyFolder = func(from, to string) error { return copyTree(from, to, true, nil) }
	}
	if err := copyFolder(from, to); err != nil {
		_ = os.RemoveAll(to)
		return err
	}
	if err := verifySameContent(from, to); err != nil {
		_ = os.RemoveAll(to)
		return err
	}
	// The original is set aside in one atomic rename before it is deleted, so it is never left half-deleted: either it
	// is still whole where it was, or the verified copy is the only content that matters.
	aside := movedAsidePath(from)
	if err := os.Rename(from, aside); err != nil {
		_ = os.RemoveAll(to)
		return fmt.Errorf("move %s: %w", from, err)
	}
	_ = os.RemoveAll(aside)
	return nil
}

// movedAsidePath is the hidden place next to a folder where a move across filesystems sets the original aside before
// deleting it.
func movedAsidePath(folder string) string {
	return filepath.Join(filepath.Dir(folder), "."+filepath.Base(folder)+".skillmgr-moved")
}

// copyTreeStep copies a folder into place, leaving out the folders in exclude (slash paths relative to from).
// Version-control folders are copied only with history, which keeps a clone whole.
type copyTreeStep struct {
	from        string
	to          string
	description string
	exclude     []string
	history     bool
}

func (step copyTreeStep) apply() error {
	if _, err := os.Lstat(step.to); err == nil {
		return fmt.Errorf("%s: %w", step.to, ErrPathExists)
	}
	excluded := map[string]bool{}
	for _, folder := range step.exclude {
		excluded[folder] = true
	}
	if err := copyTree(step.from, step.to, step.history, excluded); err != nil {
		_ = os.RemoveAll(step.to)
		return err
	}
	return nil
}

func (step copyTreeStep) undo() error {
	if err := os.RemoveAll(step.to); err != nil {
		return fmt.Errorf("remove %s: %w", step.to, err)
	}
	return nil
}

func (step copyTreeStep) describe() string {
	return step.description
}

func (step copyTreeStep) journal() JournalStepRecord {
	return JournalStepRecord{Kind: "copy", To: step.to, Existed: present(step.to)}
}

// overlayTreeStep lays a folder over one a change is putting together in staging, so the library's own version of a
// skill or of shared files wins over the newer one it is replacing: replace clears what is at to first, otherwise
// the files are laid over it. Folders in exclude (slash paths relative to from) and version-control folders are left
// out. It only ever writes inside staging, which undoing the change removes as a whole, so it has nothing to undo.
type overlayTreeStep struct {
	from        string
	to          string
	description string
	exclude     []string
	replace     bool
}

func (step overlayTreeStep) apply() error {
	if step.replace {
		if err := removeAll(step.to); err != nil {
			return err
		}
	}
	excluded := map[string]bool{}
	for _, folder := range step.exclude {
		excluded[folder] = true
	}
	return copyTree(step.from, step.to, false, excluded)
}

func (step overlayTreeStep) undo() error {
	return nil
}

func (step overlayTreeStep) describe() string {
	return step.description
}

func (step overlayTreeStep) journal() JournalStepRecord {
	return JournalStepRecord{Kind: "copy", To: step.to, Existed: true}
}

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

// removeTreeStep moves a folder into the library's trash and deletes it only once the whole plan succeeded.
type removeTreeStep struct {
	path        string
	trash       string
	description string
}

func (step removeTreeStep) apply() error {
	if err := os.MkdirAll(filepath.Dir(step.trash), directoryMode); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(step.trash), err)
	}
	if err := os.Rename(step.path, step.trash); err != nil {
		return fmt.Errorf("remove %s: %w", step.path, err)
	}
	return nil
}

func (step removeTreeStep) undo() error {
	if err := os.Rename(step.trash, step.path); err != nil {
		return fmt.Errorf("restore %s: %w", step.path, err)
	}
	return nil
}

func (step removeTreeStep) finalize() {
	_ = os.RemoveAll(step.trash)
}

func (step removeTreeStep) describe() string {
	return step.description
}

func (step removeTreeStep) journal() JournalStepRecord {
	return JournalStepRecord{Kind: "remove", Path: step.path, To: step.trash}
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

func removeAll(path string) error {
	if err := os.RemoveAll(path); err != nil {
		return fmt.Errorf("remove %s: %w", path, err)
	}
	return nil
}

// copyTree copies a folder; version-control folders are copied only when includeVersionControl is set, as a move
// must never lose a nested repository. Folders in excluded (slash paths relative to from) are left out.
func copyTree(from, to string, includeVersionControl bool, excluded map[string]bool) error {
	root, err := filepath.EvalSymlinks(from)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", from, err)
	}
	err = filepath.Walk(root, func(path string, info fs.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		destination := filepath.Join(to, path[len(root):])
		switch {
		case info.IsDir() && info.Name() == ".git" && !includeVersionControl:
			return filepath.SkipDir
		case info.IsDir() && path != root && excluded[filepath.ToSlash(path[len(root)+1:])]:
			return filepath.SkipDir
		case info.IsDir():
			return os.MkdirAll(destination, info.Mode().Perm()|0o700)
		case info.Mode()&fs.ModeSymlink != 0:
			target, _ := os.Readlink(path)
			if err := clearFile(destination); err != nil {
				return err
			}
			return os.Symlink(target, destination)
		default:
			content, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("read %s: %w", path, err)
			}
			if err := clearFile(destination); err != nil {
				return err
			}
			return os.WriteFile(destination, content, info.Mode().Perm())
		}
	})
	if err != nil {
		return fmt.Errorf("copy %s to %s: %w", from, to, err)
	}
	return nil
}

// clearFile removes a file or link that a copy laid over an existing folder is about to replace, so the copy takes
// the original's kind and permissions; a folder in the way is an error, as nothing that is not a file is replaced.
func clearFile(path string) error {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("read %s: %w", path, err)
	case info.IsDir():
		return fmt.Errorf("%s: %w", path, ErrPathExists)
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}

func verifySameContent(original, copied string) error {
	originalHash, err := skill.NewFolderDomain(original).ContentHash()
	if err != nil {
		return err
	}
	copiedHash, err := skill.NewFolderDomain(copied).ContentHash()
	if err != nil {
		return err
	}
	if originalHash != copiedHash {
		return fmt.Errorf("copy of %s differs from the original: %w", original, ErrChangeFailed)
	}
	return nil
}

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
