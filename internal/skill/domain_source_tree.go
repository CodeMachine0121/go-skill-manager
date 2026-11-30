package skill

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

const maximumSkillDepth = 3

var (
	bundleManifests = []string{
		filepath.Join(".antigravity-plugin", "plugin.json"),
		filepath.Join(".claude-plugin", "plugin.json"),
		filepath.Join(".codex-plugin", "plugin.json"),
		"plugin.json",
		"gemini-extension.json",
	}
	marketplaceManifests = []string{
		filepath.Join(".claude-plugin", "marketplace.json"),
		filepath.Join(".agents", "plugins", "marketplace.json"),
	}
	skippedDirectories = map[string]bool{".git": true, "node_modules": true, "vendor": true}
	excludedParts      = []struct {
		label string
		paths []string
	}{
		{ExcludedHooks, []string{filepath.Join("hooks", "hooks.json"), "hooks.json"}},
		{ExcludedToolServers, []string{".mcp.json", "mcp.json", "mcp_config.json"}},
		{ExcludedHelperAgents, []string{"agents"}},
		{ExcludedLanguageServers, []string{".lsp.json"}},
		{ExcludedOutputStyles, []string{"output-styles"}},
	}
)

// SourceTreeDomain is any directory that may hold skills: a local folder or a downloaded repository.
type SourceTreeDomain struct {
	root string
}

// NewSourceTreeDomain returns the source tree rooted at root.
func NewSourceTreeDomain(root string) SourceTreeDomain {
	return SourceTreeDomain{root: root}
}

// Inspect finds the skills and slash commands the tree holds and the bundle parts that are not taken.
func (tree SourceTreeDomain) Inspect() (SourceInspectionVo, error) {
	info, err := os.Stat(tree.root)
	if err != nil {
		return SourceInspectionVo{}, fmt.Errorf("inspect %s: %w", tree.root, err)
	}
	if !info.IsDir() {
		return SourceInspectionVo{}, fmt.Errorf("inspect %s: %w", tree.root, fs.ErrInvalid)
	}
	if plugins, found := tree.marketplacePlugins(); found {
		return tree.inspectMarketplace(plugins)
	}
	if bundle, found := tree.bundleName(); found {
		return tree.InspectBundle(bundle)
	}
	if fileExists(filepath.Join(tree.root, DocumentFileName)) {
		return SourceInspectionVo{
			Kind:   SourceKindSingle,
			Skills: []DiscoveredSkillVo{{Name: filepath.Base(tree.root), Path: tree.root}},
		}, nil
	}
	skills, err := tree.discoverSkills()
	if err != nil {
		return SourceInspectionVo{}, err
	}
	if len(skills) == 0 {
		return SourceInspectionVo{Kind: SourceKindNone}, nil
	}
	return SourceInspectionVo{Kind: SourceKindCollection, Skills: skills}, nil
}

// InspectBundle finds the skills, slash commands (named after bundle) and parts not taken of one bundle folder.
func (tree SourceTreeDomain) InspectBundle(bundle string) (SourceInspectionVo, error) {
	skills, err := tree.discoverSkills()
	if err != nil {
		return SourceInspectionVo{}, err
	}
	commands, err := tree.discoverCommands(bundle)
	if err != nil {
		return SourceInspectionVo{}, err
	}
	excluded := []string{}
	for _, part := range excludedParts {
		for _, path := range part.paths {
			if pathExists(filepath.Join(tree.root, path)) {
				excluded = append(excluded, part.label)
				break
			}
		}
	}
	kind := SourceKindBundle
	if len(skills) == 0 && len(commands) == 0 {
		kind = SourceKindNone
	}
	return SourceInspectionVo{Kind: kind, Bundle: bundle, Skills: skills, Commands: commands, Excluded: excluded}, nil
}

// PlaceOf says where skillFolder sits in this tree, taken as a plugin, and which folders of the tree are skills.
func (tree SourceTreeDomain) PlaceOf(skillFolder string) (PluginPlaceVo, error) {
	skillFolders, err := tree.SkillFolders()
	if err != nil {
		return PluginPlaceVo{}, err
	}
	place, _ := filepath.Rel(tree.root, skillFolder)
	return PluginPlaceVo{Place: filepath.ToSlash(place), SkillFolders: skillFolders}, nil
}

// SkillFolders lists the tree's skill folders as slash paths relative to the tree, as an inspection finds them.
func (tree SourceTreeDomain) SkillFolders() ([]string, error) {
	skills, err := tree.discoverSkills()
	if err != nil {
		return nil, err
	}
	folders := []string{}
	for _, found := range skills {
		relative, _ := filepath.Rel(tree.root, found.Path)
		folders = append(folders, filepath.ToSlash(relative))
	}
	return folders, nil
}

func (tree SourceTreeDomain) inspectMarketplace(plugins []string) (SourceInspectionVo, error) {
	inspection := SourceInspectionVo{Kind: SourceKindMarketplace}
	excluded := map[string]bool{}
	for _, plugin := range plugins {
		part, err := NewSourceTreeDomain(plugin).InspectBundle(filepath.Base(plugin))
		if err != nil {
			return SourceInspectionVo{}, err
		}
		inspection.Skills = append(inspection.Skills, part.Skills...)
		inspection.Commands = append(inspection.Commands, part.Commands...)
		for _, label := range part.Excluded {
			excluded[label] = true
		}
	}
	for _, part := range excludedParts {
		if excluded[part.label] {
			inspection.Excluded = append(inspection.Excluded, part.label)
		}
	}
	if len(inspection.Skills) == 0 && len(inspection.Commands) == 0 {
		inspection.Kind = SourceKindNone
	}
	return inspection, nil
}

func (tree SourceTreeDomain) bundleName() (string, bool) {
	for _, manifest := range bundleManifests {
		content, err := os.ReadFile(filepath.Join(tree.root, manifest))
		if err != nil {
			continue
		}
		var fields struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(content, &fields) == nil && fields.Name != "" {
			return fields.Name, true
		}
		return filepath.Base(tree.root), true
	}
	return "", false
}

// Marketplace reads the tree's marketplace file. It is found only when it lists at least one plugin; a plugin
// with no name is named after its folder or repository, and a name listed twice keeps its first entry.
func (tree SourceTreeDomain) Marketplace() (MarketplaceVo, bool) {
	for _, manifest := range marketplaceManifests {
		content, err := os.ReadFile(filepath.Join(tree.root, manifest))
		if err != nil {
			continue
		}
		var fields struct {
			Plugins []struct {
				Name        string          `json:"name"`
				Description string          `json:"description"`
				Source      json.RawMessage `json:"source"`
			} `json:"plugins"`
		}
		if json.Unmarshal(content, &fields) != nil {
			continue
		}
		marketplace := MarketplaceVo{}
		seen := map[string]bool{}
		for _, plugin := range fields.Plugins {
			source := NewPluginSourceVo(plugin.Source, tree.root)
			name := plugin.Name
			switch {
			case name != "":
			case source.Kind == PluginSourceLocal:
				name = filepath.Base(source.Path)
			case source.Kind == PluginSourceRepository:
				name = strings.TrimSuffix(path.Base(source.URL), ".git")
			}
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			marketplace.Plugins = append(marketplace.Plugins, MarketplacePluginVo{Name: name, Description: plugin.Description, Source: source})
		}
		if len(marketplace.Plugins) > 0 {
			return marketplace, true
		}
	}
	return MarketplaceVo{}, false
}

// marketplacePlugins is the folders of the plugins the marketplace keeps inside this tree. A marketplace whose
// plugins all live elsewhere (a URL or another repository, often this very one) says nothing about this tree,
// so the tree is then inspected as if it had no marketplace.
func (tree SourceTreeDomain) marketplacePlugins() ([]string, bool) {
	marketplace, found := tree.Marketplace()
	if !found {
		return nil, false
	}
	plugins := []string{}
	for _, plugin := range marketplace.Plugins {
		if plugin.Source.Kind == PluginSourceLocal {
			plugins = append(plugins, plugin.Source.Path)
		}
	}
	return plugins, len(plugins) > 0
}

func (tree SourceTreeDomain) discoverSkills() ([]DiscoveredSkillVo, error) {
	skills := []DiscoveredSkillVo{}
	err := filepath.WalkDir(tree.root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() || path == tree.root {
			return nil
		}
		if skippedDirectories[entry.Name()] {
			return filepath.SkipDir
		}
		relative := strings.TrimPrefix(path, tree.root+string(filepath.Separator))
		if fileExists(filepath.Join(path, DocumentFileName)) {
			skills = append(skills, DiscoveredSkillVo{Name: entry.Name(), Path: path})
			return filepath.SkipDir
		}
		if strings.Count(relative, string(filepath.Separator))+1 >= maximumSkillDepth {
			return filepath.SkipDir
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan %s: %w", tree.root, err)
	}
	sort.Slice(skills, func(left, right int) bool { return skills[left].Path < skills[right].Path })
	return skills, nil
}

func (tree SourceTreeDomain) discoverCommands(bundle string) ([]DiscoveredCommandVo, error) {
	entries, err := os.ReadDir(filepath.Join(tree.root, "commands"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read commands of %s: %w", bundle, err)
	}
	commands := []DiscoveredCommandVo{}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".md" {
			continue
		}
		path := filepath.Join(tree.root, "commands", entry.Name())
		command, err := NewCommandFileDomain(path)
		if err != nil {
			return nil, err
		}
		commands = append(commands, DiscoveredCommandVo{Bundle: bundle, Name: strings.TrimSuffix(entry.Name(), ".md"), Path: path, Command: command})
	}
	return commands, nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
