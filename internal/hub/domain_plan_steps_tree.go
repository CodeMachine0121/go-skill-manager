package hub

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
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
