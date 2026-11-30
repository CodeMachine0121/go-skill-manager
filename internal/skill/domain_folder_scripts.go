package skill

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// largestScript is the size above which a file is not read as a script.
const largestScript = 256 * 1024

// maximumBundleClimb is how many folders EnclosingBundle walks up looking for a plugin manifest.
const maximumBundleClimb = 8

var (
	quotedSegment = regexp.MustCompile(`["']([^"'\n]+)["']`)
	levelPattern  = regexp.MustCompile(`\.\s*parents\s*\[\s*(\d+)\s*\]|\.\s*parent\b`)
	// scriptReaches are the ways a script names a path from its own place. Each yields the folders it climbs
	// from the script's file and the segments it then joins. Adding a language is adding a row.
	scriptReaches = []struct {
		pattern *regexp.Regexp
		reach   func(match []string) (int, []string)
	}{
		{ // Python: Path(__file__).resolve().parents[3] / "scripts"
			regexp.MustCompile(`Path\(\s*__file__\s*\)(?:\s*\.\s*(?:resolve|absolute)\(\s*\))*((?:\s*\.\s*parents?(?:\s*\[\s*\d+\s*\])?)+)((?:\s*/\s*["'][^"'\n]+["'])*)`),
			func(match []string) (int, []string) {
				levels := 0
				for _, level := range levelPattern.FindAllStringSubmatch(match[1], -1) {
					if level[1] == "" {
						levels++
						continue
					}
					index, _ := strconv.Atoi(level[1])
					levels += index + 1
				}
				return levels, quotedSegments(match[2])
			},
		},
		{ // Python: os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "x")
			regexp.MustCompile(`os\.path\.join\(\s*((?:os\.path\.dirname\(\s*)+)(?:os\.path\.(?:abspath|realpath)\(\s*)?__file__\s*\)*\s*((?:,\s*["'][^"'\n]+["']\s*)*)`),
			func(match []string) (int, []string) {
				return strings.Count(match[1], "dirname"), quotedSegments(match[2])
			},
		},
		{ // JavaScript: path.join(__dirname, "..", "lib")
			regexp.MustCompile(`path\.(?:join|resolve)\(\s*__dirname\s*((?:,\s*["'][^"'\n]+["']\s*)+)`),
			func(match []string) (int, []string) { return 1, quotedSegments(match[1]) },
		},
		{ // Shell: "$(dirname "$0")/../x", "${BASH_SOURCE%/*}/../x", "$SCRIPT_DIR/../x"
			regexp.MustCompile(`(?:\$\(dirname\s+["']?\$\{?(?:0|BASH_SOURCE(?:\[0\])?)\}?["']?\)|\$\{BASH_SOURCE(?:\[0\])?%/\*\}|\$\{?SCRIPT_DIR\}?)/([^\s"'()<>|;&$` + "`" + `]+)`),
			func(match []string) (int, []string) { return 1, []string{match[1]} },
		},
		{ // Any language: a path written as "../x"
			regexp.MustCompile(`(?:^|[\s"'=(:,\[])((?:\.\./)+[^\s"'()<>|;&$,\]` + "`" + `]*)`),
			func(match []string) (int, []string) { return 1, []string{match[1]} },
		},
	}
)

func quotedSegments(text string) []string {
	segments := []string{}
	for _, match := range quotedSegment.FindAllStringSubmatch(text, -1) {
		segments = append(segments, match[1])
	}
	return segments
}

// ReachedPaths reads, never runs, every script in the folder (any file but Markdown, as long as it is small and
// text) and returns the paths they name from their own place, cleaned and in order.
func (folder FolderDomain) ReachedPaths() ([]string, error) {
	reached := map[string]bool{}
	err := filepath.WalkDir(folder.path, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() && entry.Name() == versionControlDirectory {
			return filepath.SkipDir
		}
		if !entry.Type().IsRegular() || strings.EqualFold(filepath.Ext(path), ".md") {
			return nil
		}
		if info, err := entry.Info(); err != nil || info.Size() > largestScript {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		if bytes.IndexByte(content, 0) >= 0 {
			return nil
		}
		for _, reach := range scriptReaches {
			for _, match := range reach.pattern.FindAllStringSubmatch(string(content), -1) {
				levels, segments := reach.reach(match)
				base := path
				for range levels {
					base = filepath.Dir(base)
				}
				reached[filepath.Join(append([]string{base}, segments...)...)] = true
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read scripts of %s: %w", folder.path, err)
	}
	paths := make([]string, 0, len(reached))
	for path := range reached {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths, nil
}

// MissingFiles is what the folder's scripts reach for outside the folder that does not exist, each named from the
// folder (for example "../../scripts").
func (folder FolderDomain) MissingFiles() ([]string, error) {
	reached, err := folder.ReachedPaths()
	if err != nil {
		return nil, err
	}
	missing := []string{}
	for _, path := range reached {
		relative, _ := filepath.Rel(folder.path, path)
		if !escapes(relative) {
			continue
		}
		if _, err := os.Stat(path); err != nil {
			missing = append(missing, filepath.ToSlash(relative))
		}
	}
	return missing, nil
}

// EnclosingBundle is the nearest folder above this one that is a plugin (it has a plugin manifest), and its name.
func (folder FolderDomain) EnclosingBundle() (BundleVo, bool) {
	current := filepath.Dir(folder.path)
	for range maximumBundleClimb {
		if name, found := NewSourceTreeDomain(current).bundleName(); found {
			return BundleVo{Root: current, Name: name}, true
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		current = parent
	}
	return BundleVo{}, false
}

// escapes tells whether a relative path leaves the folder it is relative to.
func escapes(relative string) bool {
	return relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
