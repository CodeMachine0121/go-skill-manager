package skill

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// PluginTreeDomain is a plugin's folder — in a download, an installation or the library — seen as its skill
// folders and its shared files: every file of the plugin outside every skill folder.
type PluginTreeDomain struct {
	root         string
	skillFolders []string
}

// NewPluginTreeDomain is the plugin at root whose skills sit in skillFolders (slash paths relative to root).
func NewPluginTreeDomain(root string, skillFolders []string) PluginTreeDomain {
	return PluginTreeDomain{root: root, skillFolders: skillFolders}
}

// SharedContentHash fingerprints the plugin's shared files.
func (tree PluginTreeDomain) SharedContentHash() (string, error) {
	files, err := tree.sharedDigests()
	if err != nil {
		return "", err
	}
	return contentHashOf(files), nil
}

// SharedChangesFrom compares this plugin folder's shared files with those of the plugin at upstreamRoot, against
// recorded, the fingerprint of the shared files as last written here.
func (tree PluginTreeDomain) SharedChangesFrom(upstreamRoot, recorded string) (SharedChangesVo, error) {
	skillFolders, err := NewSourceTreeDomain(upstreamRoot).SkillFolders()
	if err != nil {
		return SharedChangesVo{}, err
	}
	theirs, err := NewPluginTreeDomain(upstreamRoot, skillFolders).sharedDigests()
	if err != nil {
		return SharedChangesVo{}, err
	}
	mine, err := tree.sharedDigests()
	if err != nil {
		return SharedChangesVo{}, err
	}
	return SharedChangesVo{
		UpstreamSkillFolders: skillFolders,
		UpToDate:             contentHashOf(theirs) == recorded,
		Edited:               contentHashOf(mine) != recorded,
		Changed:              changedPaths(mine, theirs),
	}, nil
}

// MissingFiles is what the scripts of the skill at place reach for that will not be there once the plugin is
// kept with only its shared files and the skills at kept: anything outside the plugin, inside a skill not kept,
// or not there at all. Each is named from displayRoot when inside it, otherwise from the skill's folder.
func (tree PluginTreeDomain) MissingFiles(place string, kept []string, displayRoot string) ([]string, error) {
	skillFolder := filepath.Join(tree.root, filepath.FromSlash(place))
	reached, err := NewFolderDomain(skillFolder).ReachedPaths()
	if err != nil {
		return nil, err
	}
	missing := []string{}
	for _, path := range reached {
		if fromSkill, _ := filepath.Rel(skillFolder, path); !escapes(fromSkill) {
			continue
		}
		if !tree.keeps(path, place, kept) {
			missing = append(missing, tree.named(path, skillFolder, displayRoot))
		}
	}
	return missing, nil
}

// keeps tells whether path will be there: inside the plugin, not in a skill left out, and existing.
func (tree PluginTreeDomain) keeps(path, place string, kept []string) bool {
	fromRoot, _ := filepath.Rel(tree.root, path)
	if escapes(fromRoot) {
		return false
	}
	fromRoot = filepath.ToSlash(fromRoot)
	for _, folder := range tree.skillFolders {
		inside := fromRoot == folder || strings.HasPrefix(fromRoot, folder+"/")
		if inside && folder != place && !slices.Contains(kept, folder) {
			return false
		}
	}
	_, err := os.Stat(path)
	return err == nil
}

func (tree PluginTreeDomain) named(path, skillFolder, displayRoot string) string {
	if fromDisplay, err := filepath.Rel(displayRoot, path); err == nil && displayRoot != "" && !escapes(fromDisplay) {
		return filepath.ToSlash(fromDisplay)
	}
	fromSkill, _ := filepath.Rel(skillFolder, path)
	return filepath.ToSlash(fromSkill)
}

func (tree PluginTreeDomain) sharedDigests() (map[string]string, error) {
	skipped := map[string]bool{}
	for _, folder := range tree.skillFolders {
		skipped[folder] = true
	}
	return treeDigests(tree.root, skipped)
}
