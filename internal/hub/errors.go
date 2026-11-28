package hub

import "errors"

var (
	// ErrSkillExists means the library already holds a skill with the requested name.
	ErrSkillExists = errors.New("the library already holds a skill with this name; take it in under another name")
	// ErrMissingDescription means the skill states no description.
	ErrMissingDescription = errors.New("the skill has no description; add a description to its SKILL.md first")
	// ErrLinkedNameMismatch means a linked skill was asked to use a name other than its own.
	ErrLinkedNameMismatch = errors.New("a linked skill keeps the name stated in its own SKILL.md")
	// ErrSkillNotInLibrary means the library holds no skill with that name.
	ErrSkillNotInLibrary = errors.New("the library holds no skill with this name")
	// ErrConfirmationRequired means removing the skill deletes it and nobody confirmed.
	ErrConfirmationRequired = errors.New("removing this skill deletes it; confirm to continue")
	// ErrOriginOccupied means something else now sits where the skill came from.
	ErrOriginOccupied = errors.New("the skill's original place is occupied")
	// ErrNothingToRestore means the skill did not come from an assistant.
	ErrNothingToRestore = errors.New("the skill did not come from an assistant, so there is nowhere to return it")
	// ErrNotOwned means the operation only applies to skills whose content lives in the library.
	ErrNotOwned = errors.New("only skills whose content lives in the library can be replaced")
	// ErrNotGenerated means the skill was not made from a slash command.
	ErrNotGenerated = errors.New("the skill was not made from a slash command")
	// ErrChangeFailed means a step failed and every completed step was undone.
	ErrChangeFailed = errors.New("the change failed and every completed step was undone")
	// ErrPathExists means a step would overwrite something.
	ErrPathExists = errors.New("something already exists at this path")
)
