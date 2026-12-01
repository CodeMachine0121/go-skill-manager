package gitimport

import "context"

// iGitRepositoryProxy clones repositories and reads the clones the library keeps.
type iGitRepositoryProxy interface {
	// Clone clones url at ref (the default branch when empty) into destination and returns the commit. With
	// history the clone is whole, to be kept in the library; without, it only needs to show the files.
	Clone(ctx context.Context, url, ref, destination string, history bool) (string, error)
	// Head returns the commit the clone at directory has checked out.
	Head(ctx context.Context, directory string) (string, error)
}
