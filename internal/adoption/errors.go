package adoption

import "errors"

var (
	// ErrSkillNotFound means no assistant has a skill with that name.
	ErrSkillNotFound = errors.New("no assistant has a skill named")
	// ErrAlreadyInLibrary means the skill is already in the library.
	ErrAlreadyInLibrary = errors.New("the library already holds")
	// ErrNoSkillsFound means a folder holds no skills or slash commands.
	ErrNoSkillsFound = errors.New("no skills found in")
	// ErrRenameNeedsOneSkill means a new name was given while taking in several skills.
	ErrRenameNeedsOneSkill = errors.New("a new name can only be given when taking in one skill")
)
