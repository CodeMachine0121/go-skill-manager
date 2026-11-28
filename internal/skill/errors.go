package skill

import "errors"

var (
	// ErrInvalidName means a skill name breaks the naming rule.
	ErrInvalidName = errors.New("invalid skill name: use 1-64 lowercase letters, digits and hyphens, not starting or ending with a hyphen")
	// ErrMissingDocument means a folder has no SKILL.md.
	ErrMissingDocument = errors.New("folder has no SKILL.md")
	// ErrInvalidDocument means SKILL.md could not be read as a skill.
	ErrInvalidDocument = errors.New("SKILL.md frontmatter is not valid YAML")
)
