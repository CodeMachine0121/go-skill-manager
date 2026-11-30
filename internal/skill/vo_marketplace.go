package skill

import (
	"encoding/json"
	"fmt"
	"path"
	"path/filepath"
	"strings"
)

// PluginSourceKind is where a marketplace says a plugin lives. The set is closed: local, repository, unsupported.
type PluginSourceKind string

// Plugin source kinds.
const (
	// PluginSourceLocal is a folder inside the marketplace's own tree.
	PluginSourceLocal PluginSourceKind = "local"
	// PluginSourceRepository is a git repository, or one folder of it, optionally at a branch, tag or commit.
	PluginSourceRepository PluginSourceKind = "repository"
	// PluginSourceUnsupported is any place that is not a git repository, or a form this tool does not understand.
	PluginSourceUnsupported PluginSourceKind = "unsupported"
)

const notInRepository = "not kept in a repository"

// PluginSourceVo is a marketplace plugin's place, normalised from the forms marketplace files use.
type PluginSourceVo struct {
	Kind PluginSourceKind
	// Path is the plugin folder, for a local source.
	Path string
	// URL, Ref and Subpath locate a repository source; Ref is a branch, tag or commit, empty for the default branch.
	URL     string
	Ref     string
	Subpath string
	// Reason says why an unsupported source cannot be used.
	Reason string
}

// NewPluginSourceVo reads a marketplace "source" value: a path relative to root, or an object whose "source" is
// "github" (repo), "url" (url) or "git-subdir" (url or repo, plus path), each with an optional ref or sha.
func NewPluginSourceVo(raw json.RawMessage, root string) PluginSourceVo {
	var relative string
	if json.Unmarshal(raw, &relative) == nil {
		cleanRoot := filepath.Clean(root)
		folder := filepath.Clean(filepath.Join(cleanRoot, relative))
		inside, err := filepath.Rel(cleanRoot, folder)
		if err != nil || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
			return PluginSourceVo{Kind: PluginSourceUnsupported, Reason: "outside the repository"}
		}
		if !pathExists(folder) {
			return PluginSourceVo{Kind: PluginSourceUnsupported, Reason: fmt.Sprintf("the folder %s does not exist", filepath.ToSlash(inside))}
		}
		return PluginSourceVo{Kind: PluginSourceLocal, Path: folder}
	}
	var fields struct {
		Source string `json:"source"`
		Repo   string `json:"repo"`
		URL    string `json:"url"`
		Path   string `json:"path"`
		Ref    string `json:"ref"`
		SHA    string `json:"sha"`
	}
	if json.Unmarshal(raw, &fields) != nil {
		return PluginSourceVo{Kind: PluginSourceUnsupported, Reason: notInRepository}
	}
	url := fields.URL
	if url == "" && fields.Repo != "" {
		url = "https://github.com/" + strings.TrimSuffix(fields.Repo, ".git") + ".git"
	}
	switch {
	case fields.Source == "github" && fields.Repo != "",
		fields.Source == "url" && fields.URL != "",
		fields.Source == "git-subdir" && url != "":
	default:
		return PluginSourceVo{Kind: PluginSourceUnsupported, Reason: notInRepository}
	}
	ref := fields.Ref
	if fields.SHA != "" {
		ref = fields.SHA
	}
	return PluginSourceVo{Kind: PluginSourceRepository, URL: url, Ref: ref, Subpath: strings.Trim(path.Clean("/"+fields.Path), "/")}
}

// MarketplacePluginVo is one plugin a marketplace lists.
type MarketplacePluginVo struct {
	Name        string
	Description string
	Source      PluginSourceVo
}

// MarketplaceVo is a marketplace's plugin list, in file order, each name once.
type MarketplaceVo struct {
	Plugins []MarketplacePluginVo
}
