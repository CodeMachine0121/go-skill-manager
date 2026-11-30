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
	DryRun bool
}

// RebuildRequest regenerates one generated skill from its slash command.
type RebuildRequest struct {
	Skill string
	// Commit is the repository commit the slash command now comes from, if any.
	Commit string
	// Origin, when set, is where the slash command lives now (its plugin moved); the skill is rebuilt from there.
	Origin *OriginVo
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
}

// LibrarySnapshotDto is the whole library.
type LibrarySnapshotDto struct {
	Root   string
	Skills []LibrarySkillDto
}
