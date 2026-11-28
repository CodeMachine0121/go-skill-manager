package gitimport

import "context"

// iGitRepositoryProxy downloads repositories.
type iGitRepositoryProxy interface {
	// Clone downloads url at ref (the default branch when empty) into destination and returns the commit.
	Clone(ctx context.Context, url, ref, destination string) (string, error)
}
