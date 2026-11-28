package provider

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// skillDirectoryDomain is one folder an assistant reads skills from.
type skillDirectoryDomain struct {
	assistant Assistant
	path      string
}

// Presences lists the skills in the folder: real folders, links that resolve, and links that no longer do.
func (directory skillDirectoryDomain) Presences() ([]PresenceVo, error) {
	entries, err := os.ReadDir(directory.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s skills in %s: %w", directory.assistant.DisplayName(), directory.path, err)
	}
	presences := []PresenceVo{}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		path := filepath.Join(directory.path, entry.Name())
		presence := PresenceVo{Assistant: directory.assistant, Name: entry.Name(), Path: path}
		switch {
		case entry.Type()&fs.ModeSymlink != 0:
			resolved, err := filepath.EvalSymlinks(path)
			if err != nil {
				presence.Form = FormBroken
				presence.Target, _ = os.Readlink(path)
				presences = append(presences, presence)
				continue
			}
			presence.Form = FormReference
			presence.Target = resolved
			presence.Link, _ = os.Readlink(path)
			if !filepath.IsAbs(presence.Link) {
				presence.Link = filepath.Join(directory.path, presence.Link)
			}
		case entry.IsDir():
			presence.Form = FormStandalone
		default:
			continue
		}
		if _, err := os.Stat(filepath.Join(path, skillDocument)); err != nil {
			continue
		}
		presences = append(presences, presence)
	}
	return presences, nil
}
