package hub

import "github.com/CodeMachine0121/go-skill-manager/internal/provider"

// AdmitRequest takes one or more skills into the library.
type AdmitRequest struct {
	Skills []AdmissionVo
	DryRun bool
}

// ConnectionRequest gives a library skill to assistants.
type ConnectionRequest struct {
	Skill      string
	Assistants []provider.Assistant
	DryRun     bool
}

// DisconnectionRequest takes a library skill away from assistants.
type DisconnectionRequest struct {
	Skill      string
	Assistants []provider.Assistant
	DryRun     bool
}

// SkillsConnectionRequest gives a set of library skills to assistants in one change.
type SkillsConnectionRequest struct {
	Skills     []string
	Assistants []provider.Assistant
	DryRun     bool
}

// SkillsDisconnectionRequest takes a set of library skills away from assistants in one change.
type SkillsDisconnectionRequest struct {
	Skills     []string
	Assistants []provider.Assistant
	DryRun     bool
}

// SkillsRemovalRequest removes a set of skills from the library in one change.
type SkillsRemovalRequest struct {
	Skills []string
	// Confirmed allows deleting owned skills.
	Confirmed bool
	DryRun    bool
}

// RemovalRequest removes a skill from the library.
type RemovalRequest struct {
	Skill string
	// Restore returns the skill to the assistant it came from instead of deleting it.
	Restore bool
	// Confirmed allows deleting an owned skill.
	Confirmed bool
	DryRun    bool
}

// ReplacementRequest replaces an owned skill's content with a newer version.
type ReplacementRequest struct {
	Skill  string
	Source string
	Origin OriginVo
	// History keeps Source's version control: the skill is a clone of its repository.
	History bool
	DryRun  bool
}

// RebuildRequest regenerates one generated skill from its slash command.
type RebuildRequest struct {
	Skill string
	// Commit is the repository commit the slash command now comes from, if any.
	Commit string
	// Origin, when set, is where the slash command lives now (its plugin moved); the skill is rebuilt from there.
	Origin *OriginVo
	// CommandPath, when set, is where to read the slash command for this rebuild: a fresh clone that is gone once
	// the update is over, so it is not recorded.
	CommandPath string
	DryRun      bool
}

// PluginFolderReplacementRequest puts a newer clone of a plugin folder's repository in the folder's place, keeping
// what the developer keeps of their own and taking in the skills the plugin has added.
type PluginFolderReplacementRequest struct {
	Folder string
	// Clone is the newer clone, copied whole. PluginRoot is the plugin's folder in it, Commit its commit and Offered
	// every skill folder the plugin offers there (slash paths relative to Clone).
	Clone      string
	PluginRoot string
	Commit     string
	Offered    []string
	// Skills says, for the folder's skills, where each sits in the clone, where it comes from now and whether the
	// library keeps its own version. A skill of the folder left out keeps its own version where it is.
	Skills []PluginFolderSkillVo
	// KeepShared keeps the folder's own shared files, which the developer edited, over the clone's.
	KeepShared bool
	// New are skills the plugin offers that the library takes in; they go to every assistant the plugin is given to.
	New    []PluginFolderSkillVo
	DryRun bool
}

// RegroupRequest moves a skill held alone into its plugin folder.
type RegroupRequest struct {
	Skill  string
	Plugin PluginPlacementVo
	DryRun bool
}

// RepairRequest rebuilds generated skills and fixes connections.
type RepairRequest struct {
	DryRun bool
}

// SkippedDto is something a change deliberately did not do, and why.
type SkippedDto struct {
	Subject string
	Reason  string
}

// ChangeReportDto describes what a change did, or would do in a preview.
type ChangeReportDto struct {
	DryRun  bool
	Changes []string
	Skipped []SkippedDto
	Notes   []string
}

// ConnectionDto is one assistant's connection to a library skill.
type ConnectionDto struct {
	Assistant provider.Assistant
	Path      string
	// Intact means the connection still leads to the skill's folder in the library.
	Intact bool
}

// LibrarySkillDto is one library skill.
type LibrarySkillDto struct {
	Name        string
	Kind        Kind
	Path        string
	Target      string
	Origin      OriginVo
	Connections []ConnectionDto
	// Plugin is the plugin folder the skill is kept in; empty when held alone. Place is where inside it.
	Plugin string
	Place  string
}

// PluginFolderDto is one plugin folder of the library.
type PluginFolderDto struct {
	Name        string
	Path        string
	Source      string
	ContentHash string
	Skills      []string
	// Commit is set when the folder is a clone of the plugin's repository, at that commit; Root is the plugin's own
	// folder inside the clone and Offered every skill folder it offered there.
	Commit  string
	Root    string
	Offered []string
	// AutomaticActions tells, per assistant the plugin is given to, how its automatic actions stand.
	AutomaticActions []AutomaticActionStatusDto
}

// LibrarySnapshotDto is the whole library.
type LibrarySnapshotDto struct {
	Root    string
	Skills  []LibrarySkillDto
	Plugins []PluginFolderDto
}

// AutomaticActionStatusDto is how a plugin's automatic actions stand in one assistant.
type AutomaticActionStatusDto struct {
	Assistant provider.Assistant
	// State is on, not set up yet, will not run, or runs the plugin itself.
	State string
	// Action describes the automatic action a "will not run" state is about; empty when it is about them all.
	Action string
	Reason string
}
