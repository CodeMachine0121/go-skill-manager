package skill

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// DocumentFileName is the file that makes a folder a skill.
const DocumentFileName = "SKILL.md"

const versionControlDirectory = ".git"

// FolderDomain is a skill folder on disk.
type FolderDomain struct {
	path string
}

// NewFolderDomain returns the skill folder at path.
func NewFolderDomain(path string) FolderDomain {
	return FolderDomain{path: path}
}

// Document reads and parses the folder's SKILL.md.
func (folder FolderDomain) Document() (DocumentDomain, error) {
	content, err := os.ReadFile(filepath.Join(folder.path, DocumentFileName))
	if errors.Is(err, fs.ErrNotExist) {
		return DocumentDomain{}, fmt.Errorf("%s: %w", folder.path, ErrMissingDocument)
	}
	if err != nil {
		return DocumentDomain{}, fmt.Errorf("read %s: %w", folder.path, err)
	}
	return NewDocumentDomain(content)
}

// Name is the name the folder's SKILL.md states, or the folder's own name when it states none or cannot be read.
func (folder FolderDomain) Name() string {
	if document, err := folder.Document(); err == nil && document.HasStatedName() {
		return document.Name()
	}
	return filepath.Base(folder.path)
}

// ContentHash fingerprints every file in the folder (paths and bytes), ignoring version-control data.
func (folder FolderDomain) ContentHash() (string, error) {
	files, err := folder.fileDigests()
	if err != nil {
		return "", err
	}
	return contentHashOf(files), nil
}

// ContentHashAs is the content hash this folder would have once taken into the library under name: SKILL.md is
// counted with its stated name rewritten to name, as the library does when the two differ.
func (folder FolderDomain) ContentHashAs(name NameVo) (string, error) {
	files, err := folder.fileDigests()
	if err != nil {
		return "", err
	}
	if document, err := folder.Document(); err == nil && document.Name() != name.String() {
		sum := sha256.Sum256(document.WithName(name).Bytes())
		files[DocumentFileName] = hex.EncodeToString(sum[:])
	}
	return contentHashOf(files), nil
}

// contentHashOf combines per-file digests, keyed by relative path, into one fingerprint.
func contentHashOf(files map[string]string) string {
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	hash := sha256.New()
	for _, path := range paths {
		hash.Write([]byte(path))
		hash.Write([]byte{0})
		hash.Write([]byte(files[path]))
		hash.Write([]byte{0})
	}
	return "sha256:" + hex.EncodeToString(hash.Sum(nil))
}

// ChangedFiles lists relative paths whose content differs between the two folders, or exists in only one.
func (folder FolderDomain) ChangedFiles(other FolderDomain) ([]string, error) {
	mine, err := folder.fileDigests()
	if err != nil {
		return nil, err
	}
	theirs, err := other.fileDigests()
	if err != nil {
		return nil, err
	}
	changed := []string{}
	for path, digest := range mine {
		if theirs[path] != digest {
			changed = append(changed, path)
		}
	}
	for path := range theirs {
		if _, found := mine[path]; !found {
			changed = append(changed, path)
		}
	}
	sort.Strings(changed)
	return changed, nil
}

// InsideVersionControl reports whether the folder, or any folder above it, is a version-controlled project.
func (folder FolderDomain) InsideVersionControl() bool {
	current, err := filepath.EvalSymlinks(folder.path)
	if err != nil {
		current = folder.path
	}
	for {
		if _, err := os.Lstat(filepath.Join(current, versionControlDirectory)); err == nil {
			return true
		}
		parent := filepath.Dir(current)
		if parent == current {
			return false
		}
		current = parent
	}
}

func (folder FolderDomain) fileDigests() (map[string]string, error) {
	root, err := filepath.EvalSymlinks(folder.path)
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", folder.path, err)
	}
	digests := map[string]string{}
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() && entry.Name() == versionControlDirectory {
			return filepath.SkipDir
		}
		if entry.IsDir() {
			return nil
		}
		relative := strings.TrimPrefix(path, root+string(filepath.Separator))
		if entry.Type()&fs.ModeSymlink != 0 {
			target, _ := os.Readlink(path)
			digests[relative] = "link:" + target
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		sum := sha256.Sum256(content)
		digests[relative] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("hash %s: %w", folder.path, err)
	}
	return digests, nil
}
