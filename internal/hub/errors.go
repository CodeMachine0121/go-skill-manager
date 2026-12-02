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
	// ErrInterruptedChange means an earlier change stopped half-way and has not been rolled back yet.
	ErrInterruptedChange = errors.New("an earlier change was interrupted; run `skillmgr sync` to roll it back first")
	// ErrCorruptJournal means the record of an interrupted change cannot be read.
	ErrCorruptJournal = errors.New("the record of the interrupted change cannot be read")
	// ErrLibraryBusy means another skillmgr kept changing the library for longer than a change waits.
	ErrLibraryBusy = errors.New("another skillmgr is changing the library; try again once it has finished")
	// ErrInvalidPluginFolder means a plugin folder name, or a skill's place in it, would lead outside the library.
	ErrInvalidPluginFolder = errors.New("the plugin's folder name would lead outside the library; keep the plugin under another folder name")
	// ErrPluginFolderTaken means the folder name is used by another source, a skill held alone or something else.
	ErrPluginFolderTaken = errors.New("the library already uses this folder name for something else; keep the plugin under another folder name")
	// ErrNotPluginFolder means the library has no plugin folder with that name.
	ErrNotPluginFolder = errors.New("the library has no plugin folder with this name")
	// ErrNotHeldAlone means the skill is not an owned skill held on its own, so it cannot be moved into a plugin folder.
	ErrNotHeldAlone = errors.New("only an owned skill held on its own can be moved into its plugin folder")
	// ErrUnknownPlugin means no plugin in the library has the given name.
	ErrUnknownPlugin = errors.New("is not a plugin in the library")
	// ErrAmbiguousPlugin means several plugins in the library have the given name.
	ErrAmbiguousPlugin = errors.New("several plugins in the library have this name; name one of them by its key")
	// ErrSkillAndPlugin means a command was given both a skill and a plugin to act on.
	ErrSkillAndPlugin = errors.New("name a skill or a plugin, not both")
	// ErrNothingNamed means a command was given neither a skill nor a plugin to act on.
	ErrNothingNamed = errors.New("name a skill, or a plugin with --plugin")
	// ErrRestorePlugin means returning was asked for a whole plugin, which only works skill by skill.
	ErrRestorePlugin = errors.New("--restore returns one skill; it cannot be used with --plugin")
	// ErrPathExists means a step would overwrite something.
	ErrPathExists = errors.New("something already exists at this path")
	// ErrInvalidRepositoryReference means an input is not a repository address this tool understands.
	ErrInvalidRepositoryReference = errors.New("not a repository reference")
)

// ErrSettingsChanged means an assistant's settings changed between planning a change and making it.
var ErrSettingsChanged = errors.New("the settings changed since the change was planned")
