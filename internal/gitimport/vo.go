package gitimport

import (
	"fmt"
	"path"
	"regexp"
	"strings"
)

var (
	shorthandPattern = regexp.MustCompile(`^([\w.-]+)/([\w.-]+)$`)
	webPattern       = regexp.MustCompile(`^(https?)://([^/]+)/([^/]+)/([^/]+?)(?:\.git)?(?:/tree/([^/]+)(?:/(.+?))?)?/?$`)
	sshPattern       = regexp.MustCompile(`^git@([^:]+):([^/]+)/([^/]+?)(?:\.git)?$`)
)

// ReferenceVo is a parsed repository reference.
type ReferenceVo struct {
	URL        string
	Owner      string
	Repository string
	Ref        string
	Subpath    string
}

// NewReferenceVo parses "owner/repo", "https://github.com/owner/repo[/tree/<ref>/<folder>]",
// "git@host:owner/repo.git" or a file:// URL.
func NewReferenceVo(input string) (ReferenceVo, error) {
	trimmed := strings.TrimSpace(input)
	if match := shorthandPattern.FindStringSubmatch(trimmed); match != nil {
		return ReferenceVo{URL: "https://github.com/" + match[1] + "/" + match[2] + ".git", Owner: match[1], Repository: match[2]}, nil
	}
	if match := webPattern.FindStringSubmatch(trimmed); match != nil {
		return ReferenceVo{
			URL:   match[1] + "://" + match[2] + "/" + match[3] + "/" + match[4] + ".git",
			Owner: match[3], Repository: match[4], Ref: match[5], Subpath: match[6],
		}, nil
	}
	if match := sshPattern.FindStringSubmatch(trimmed); match != nil {
		return ReferenceVo{URL: trimmed, Owner: match[2], Repository: match[3]}, nil
	}
	if strings.HasPrefix(trimmed, "file://") {
		location := strings.TrimSuffix(strings.TrimPrefix(trimmed, "file://"), "/")
		return ReferenceVo{URL: trimmed, Owner: path.Base(path.Dir(location)), Repository: strings.TrimSuffix(path.Base(location), ".git")}, nil
	}
	return ReferenceVo{}, fmt.Errorf("%q: %w", input, ErrInvalidReference)
}

// DisplayName is "owner/repo".
func (reference ReferenceVo) DisplayName() string {
	return reference.Owner + "/" + reference.Repository
}

// CacheKey names the repository's download folder.
func (reference ReferenceVo) CacheKey() string {
	return reference.Owner + "__" + reference.Repository
}

// RefreshStatus is what a refresh did to one skill.
type RefreshStatus string

// Refresh statuses.
const (
	StatusUpdated         RefreshStatus = "updated"
	StatusUpToDate        RefreshStatus = "up-to-date"
	StatusKeptLocalEdits  RefreshStatus = "kept-local-edits"
	StatusConflict        RefreshStatus = "conflict"
	StatusMissingUpstream RefreshStatus = "missing-upstream"
	StatusUnreachable     RefreshStatus = "unreachable"
)

// EditPolicy decides what a refresh does with a skill the developer edited in the library.
type EditPolicy string

// Edit policies.
const (
	// PolicyKeep keeps the developer's version.
	PolicyKeep EditPolicy = "keep"
	// PolicyOverwrite replaces it with the repository's version.
	PolicyOverwrite EditPolicy = "overwrite"
	// PolicyAsk changes nothing and reports a conflict, so the caller can ask the developer.
	PolicyAsk EditPolicy = "ask"
)
