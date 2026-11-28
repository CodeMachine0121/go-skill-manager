package gitimport

import "errors"

var (
	// ErrInvalidReference means the input is not a repository reference this tool understands.
	ErrInvalidReference = errors.New("not a repository reference: use owner/repo, a GitHub web address, or a git URL")
	// ErrRepositoryUnreachable means the repository does not exist or cannot be reached.
	ErrRepositoryUnreachable = errors.New("the repository could not be reached")
	// ErrNoSkillsFound means the repository holds no skills or slash commands.
	ErrNoSkillsFound = errors.New("no skills were found in the repository")
	// ErrSubpathNotFound means the requested sub-folder does not exist in the repository.
	ErrSubpathNotFound = errors.New("the repository has no such folder")
	// ErrNotImported means the named skill was not imported from a repository.
	ErrNotImported = errors.New("the library holds no skill imported from a repository with this name")
)
