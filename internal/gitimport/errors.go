package gitimport

import "errors"

var (
	// ErrInvalidReference means the input is not a repository reference this tool understands.
	ErrInvalidReference = errors.New("not a repository reference: use owner/repo, a GitHub web address, or a git URL")
	// ErrRepositoryUnreachable means the repository does not exist or cannot be reached.
	ErrRepositoryUnreachable = errors.New("the repository could not be reached")
	// ErrRepositoryUnreadable means a clone in the library cannot be read by git.
	ErrRepositoryUnreadable = errors.New("the clone could not be read")
	// ErrNoSkillsFound means the repository holds no skills or slash commands.
	ErrNoSkillsFound = errors.New("no skills were found in the repository")
	// ErrSubpathNotFound means the requested sub-folder does not exist in the repository.
	ErrSubpathNotFound = errors.New("the repository has no such folder")
	// ErrNotImported means the named skill was not imported from a repository.
	ErrNotImported = errors.New("the library holds no skill imported from a repository with this name")
	// ErrNotMarketplace means plugins were named for a repository that is not a marketplace.
	ErrNotMarketplace = errors.New("the repository is not a marketplace, so it has no plugins to choose")
	// ErrBundleNotListed means a named plugin is not in the marketplace.
	ErrBundleNotListed = errors.New("the marketplace does not list this plugin")
	// ErrBundleNotSupported means a named plugin is kept somewhere this tool cannot download from.
	ErrBundleNotSupported = errors.New("the plugin cannot be imported")
	// ErrBundlesUnreachable means none of the chosen plugins could be downloaded.
	ErrBundlesUnreachable = errors.New("none of the chosen plugins could be downloaded")
	// ErrImportCancelled means the import stopped before anything changed.
	ErrImportCancelled = errors.New("import cancelled")
)
