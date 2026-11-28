package provider

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// bundleRootDomain is a folder where an assistant installs bundles.
type bundleRootDomain struct {
	assistant Assistant
	path      string
}

// Presences lists the skills shipped inside installed bundles (".../skills/<name>/SKILL.md"), one per name.
func (root bundleRootDomain) Presences() ([]PresenceVo, error) {
	byName := map[string]PresenceVo{}
	err := filepath.WalkDir(root.path, func(path string, entry fs.DirEntry, walkErr error) error {
		if errors.Is(walkErr, fs.ErrNotExist) && path == root.path {
			return filepath.SkipAll
		}
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() {
			return nil
		}
		if strings.Count(strings.TrimPrefix(path, root.path), string(filepath.Separator)) > maximumBundleDepth {
			return filepath.SkipDir
		}
		if filepath.Base(filepath.Dir(path)) != bundleSkillsSegment {
			return nil
		}
		if _, err := os.Stat(filepath.Join(path, skillDocument)); err != nil {
			return nil
		}
		byName[entry.Name()] = PresenceVo{Assistant: root.assistant, Name: entry.Name(), Path: path, Form: FormBundleInstalled}
		return filepath.SkipDir
	})
	if err != nil {
		return nil, fmt.Errorf("scan %s bundles in %s: %w", root.assistant.DisplayName(), root.path, err)
	}
	names := make([]string, 0, len(byName))
	for name := range byName {
		names = append(names, name)
	}
	sort.Strings(names)
	presences := make([]PresenceVo, 0, len(names))
	for _, name := range names {
		presences = append(presences, byName[name])
	}
	return presences, nil
}
