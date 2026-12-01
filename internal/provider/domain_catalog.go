package provider

import (
	"path/filepath"
	"strings"
)

const (
	skillDocument       = "SKILL.md"
	maximumBundleDepth  = 8
	bundleSkillsSegment = "skills"
)

// CatalogDomain knows the three assistants' skill places under one home directory.
type CatalogDomain struct {
	profiles []AssistantProfileVo
}

// NewCatalogDomain builds the catalog for home, replacing an assistant's write directory where overrides say so.
func NewCatalogDomain(home string, writeDirectoryOverrides map[Assistant]string) CatalogDomain {
	profiles := []AssistantProfileVo{
		{
			Assistant:      Claude,
			WriteDirectory: filepath.Join(home, ".claude", "skills"),
			BundleRoots:    []string{filepath.Join(home, ".claude", "plugins", "cache")},
		},
		{
			Assistant:       Codex,
			WriteDirectory:  filepath.Join(home, ".agents", "skills"),
			ReadDirectories: []string{filepath.Join(home, ".codex", "skills")},
			BundleRoots:     []string{filepath.Join(home, ".codex", "plugins", "cache")},
		},
		{
			Assistant:      Antigravity,
			WriteDirectory: filepath.Join(home, ".gemini", "config", "skills"),
			ReadDirectories: []string{
				filepath.Join(home, ".gemini", "antigravity-cli", "skills"),
				filepath.Join(home, ".gemini", "skills"),
			},
			BundleRoots: []string{filepath.Join(home, ".gemini", "config", "plugins")},
		},
	}
	for index, profile := range profiles {
		if override, found := writeDirectoryOverrides[profile.Assistant]; found && override != "" {
			profiles[index].WriteDirectory = override
		}
	}
	return CatalogDomain{profiles: profiles}
}

// Profiles returns every assistant's profile in display order.
func (catalog CatalogDomain) Profiles() []AssistantProfileVo {
	return catalog.profiles
}

// Assistants returns every supported assistant in display order.
func (catalog CatalogDomain) Assistants() []Assistant {
	assistants := make([]Assistant, 0, len(catalog.profiles))
	for _, profile := range catalog.profiles {
		assistants = append(assistants, profile.Assistant)
	}
	return assistants
}

// ConnectionPath is where a connection for skill name is placed for assistant.
func (catalog CatalogDomain) ConnectionPath(assistant Assistant, name string) string {
	return filepath.Join(catalog.profile(assistant).WriteDirectory, name)
}

// IsBundleInstalled reports whether path lies inside any assistant's bundle installation.
func (catalog CatalogDomain) IsBundleInstalled(path string) bool {
	for _, profile := range catalog.profiles {
		for _, root := range profile.BundleRoots {
			if strings.HasPrefix(filepath.Clean(path), filepath.Clean(root)+string(filepath.Separator)) {
				return true
			}
		}
	}
	return false
}

// PointsInto reports whether presence is a link into root (for example a connection to the skill library). It
// looks at where the link points directly, so a connection to a linked library skill — which leads on to a
// project folder — still counts. Both the literal and the resolved form of root are compared.
func (catalog CatalogDomain) PointsInto(presence PresenceVo, root string) bool {
	roots := []string{filepath.Clean(root)}
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		roots = append(roots, resolved)
	}
	for _, candidate := range roots {
		for _, destination := range []string{presence.Link, presence.Target} {
			if strings.HasPrefix(destination, candidate+string(filepath.Separator)) {
				return true
			}
		}
	}
	return false
}

// HoldingAssistant names the assistant whose skill folder holds path, if any. The folders are compared both as
// written and resolved, so a skill folder that is itself a link (into a dotfiles repository, say) still counts.
func (catalog CatalogDomain) HoldingAssistant(path string) (Assistant, bool) {
	paths := []string{filepath.Clean(path)}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		paths = append(paths, resolved)
	}
	for _, profile := range catalog.profiles {
		for _, directory := range profile.SkillDirectories() {
			folders := []string{filepath.Clean(directory)}
			if resolved, err := filepath.EvalSymlinks(directory); err == nil {
				folders = append(folders, resolved)
			}
			for _, folder := range folders {
				for _, candidate := range paths {
					if strings.HasPrefix(candidate, folder+string(filepath.Separator)) {
						return profile.Assistant, true
					}
				}
			}
		}
	}
	return "", false
}

// Scan lists every skill each assistant can currently see, from its skill directories and its installed bundles.
func (catalog CatalogDomain) Scan() ([]PresenceVo, error) {
	presences := []PresenceVo{}
	for _, profile := range catalog.profiles {
		for _, directory := range profile.SkillDirectories() {
			found, err := (skillDirectoryDomain{assistant: profile.Assistant, path: directory}).Presences()
			if err != nil {
				return nil, err
			}
			presences = append(presences, found...)
		}
		for _, root := range profile.BundleRoots {
			found, err := (bundleRootDomain{assistant: profile.Assistant, path: root}).Presences()
			if err != nil {
				return nil, err
			}
			presences = append(presences, found...)
		}
	}
	return presences, nil
}

func (catalog CatalogDomain) profile(assistant Assistant) AssistantProfileVo {
	for _, profile := range catalog.profiles {
		if profile.Assistant == assistant {
			return profile
		}
	}
	return AssistantProfileVo{Assistant: assistant}
}
