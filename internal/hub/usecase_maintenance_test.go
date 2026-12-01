package hub

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

func TestLibraryUseCase_Replace(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	hubPath := filepath.Join(env.library, "react-best-practices")
	claudePath := env.path(".claude/skills/react-best-practices")
	writeTree(t, hubPath, map[string]string{"SKILL.md": "---\nname: react-best-practices\ndescription: Old\n---\n", "old.md": "x"})
	link(t, hubPath, claudePath)
	upstream := env.path("cache/repo/skills/react-best-practices")
	writeTree(t, upstream, map[string]string{"SKILL.md": "---\ndescription: New\n---\n", "new.md": "y"})
	connections := []ConnectionRecord{{Skill: "react-best-practices", Assistant: "claude", Path: claudePath}}
	useRecord(env, RegistryRecord{Skills: map[string]SkillRecord{"react-best-practices": {Kind: "owned", Origin: OriginRecord{Type: "repository", Commit: "old"}}}, Connections: connections})

	_, err := env.useCase.Replace(context.Background(), ReplacementRequest{Skill: "react-best-practices", Source: upstream,
		Origin: OriginVo{Type: OriginRepository, Commit: "new"}})

	require.NoError(t, err)
	assert.Equal(t, "---\nname: react-best-practices\ndescription: New\n---\n", readFile(t, filepath.Join(hubPath, "SKILL.md")))
	assert.False(t, exists(filepath.Join(hubPath, "old.md")))
	assert.Equal(t, "y", readFile(t, filepath.Join(claudePath, "new.md")))
	assert.Equal(t, "new", env.saved.Skills["react-best-practices"].Origin.Commit)
	hash, err := skill.NewFolderDomain(hubPath).ContentHash()
	require.NoError(t, err)
	assert.Equal(t, hash, env.saved.Skills["react-best-practices"].Origin.ContentHash)
	assert.Equal(t, connections, env.saved.Connections)
}

func TestLibraryUseCase_ReplaceRefusals(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	upstream := env.path("cache/skill")
	writeTree(t, upstream, map[string]string{"SKILL.md": "---\nname: x\n---\n"})
	useRecord(env, RegistryRecord{Skills: map[string]SkillRecord{"prd": {Kind: "linked"}, "owned": {Kind: "owned"}}})

	_, missingErr := env.useCase.Replace(context.Background(), ReplacementRequest{Skill: "nope"})
	_, linkedErr := env.useCase.Replace(context.Background(), ReplacementRequest{Skill: "prd"})
	_, invalidErr := env.useCase.Replace(context.Background(), ReplacementRequest{Skill: "owned", Source: upstream})

	assert.ErrorIs(t, missingErr, ErrSkillNotInLibrary)
	assert.ErrorIs(t, linkedErr, ErrNotOwned)
	assert.ErrorIs(t, invalidErr, ErrMissingDescription)
}

func TestLibraryUseCase_RepairRebuildsAGeneratedSkill(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	commandPath := env.path("work/sdd/commands/review.md")
	writeTree(t, env.home, map[string]string{"work/sdd/commands/review.md": "---\ndescription: Review carefully\n---\nLook.\n"})
	writeTree(t, env.library, map[string]string{"sdd-skills--review/SKILL.md": "---\nname: sdd-skills--review\ndescription: Review\n---\nLook.\n"})
	useRecord(env, RegistryRecord{Skills: map[string]SkillRecord{"sdd-skills--review": {Kind: "generated",
		Origin: OriginRecord{Type: "command", Path: commandPath, Bundle: "sdd-skills", SourceHash: "sha256:old"}}}})

	report, err := env.useCase.Repair(context.Background(), RepairRequest{})

	require.NoError(t, err)
	assert.Equal(t, "---\nname: sdd-skills--review\ndescription: \"Review carefully\"\n---\nLook.\n",
		readFile(t, filepath.Join(env.library, "sdd-skills--review/SKILL.md")))
	assert.Equal(t, []string{"rebuild sdd-skills--review from " + commandPath}, report.Changes)
	assert.NotEqual(t, "sha256:old", env.saved.Skills["sdd-skills--review"].Origin.SourceHash)
}

func TestLibraryUseCase_RepairFixesConnections(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	clarifyPath := filepath.Join(env.library, "clarify")
	writeTree(t, env.library, map[string]string{"clarify/SKILL.md": clarifySkill})
	deadLink := env.path(".claude/skills/old-helper")
	link(t, filepath.Join(env.library, "old-helper"), deadLink)
	missingLink := env.path(".agents/skills/clarify")
	takenOver := env.path(".gemini/config/skills/clarify")
	writeTree(t, takenOver, map[string]string{"SKILL.md": "user"})
	orphan := env.path(".claude/skills/orphan")
	link(t, filepath.Join(env.library, "orphan"), orphan)
	useRecord(env, RegistryRecord{
		Skills: map[string]SkillRecord{"clarify": {Kind: "owned"}, "old-helper": {Kind: "owned"}},
		Connections: []ConnectionRecord{
			{Skill: "old-helper", Assistant: "claude", Path: deadLink},
			{Skill: "clarify", Assistant: "codex", Path: missingLink},
			{Skill: "clarify", Assistant: "antigravity", Path: takenOver},
			{Skill: "orphan", Assistant: "claude", Path: orphan},
		},
	})

	report, err := env.useCase.Repair(context.Background(), RepairRequest{})

	require.NoError(t, err)
	assert.False(t, exists(deadLink))
	assert.False(t, exists(orphan))
	assert.Equal(t, clarifyPath, linkTarget(t, missingLink))
	assert.True(t, isRealDirectory(t, takenOver))
	assert.Equal(t, []ConnectionRecord{{Skill: "clarify", Assistant: "codex", Path: missingLink}}, env.saved.Connections)
	assert.NotContains(t, env.saved.Skills, "old-helper")
	assert.ElementsMatch(t, []string{
		"remove connection " + deadLink,
		"remove connection " + orphan,
		"reconnect Codex: " + missingLink + " → " + clarifyPath,
	}, report.Changes)
	assert.Equal(t, []string{
		"forgot old-helper: its folder " + filepath.Join(env.library, "old-helper") + " is missing",
		takenOver + " is no longer managed: it does not point to the library",
	}, report.Notes)
}

func TestLibraryUseCase_RepairKeepsASkillItCannotRead(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	writeTree(t, env.library, map[string]string{"tools/skills/saw/SKILL.md": skillDocumentNamed("saw")})
	connection := env.path(".claude/skills/saw")
	link(t, filepath.Join(env.library, "tools/skills/saw"), connection)
	useRecord(env, RegistryRecord{
		Plugins:     map[string]PluginRecord{"tools": {Source: "repository alice/tools"}},
		Skills:      map[string]SkillRecord{"saw": {Kind: "owned", Plugin: "tools", Place: "skills/saw"}},
		Connections: []ConnectionRecord{{Skill: "saw", Assistant: "claude", Path: connection}},
	})
	locked := filepath.Join(env.library, "tools")
	require.NoError(t, os.Chmod(locked, 0o000))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	report, err := env.useCase.Repair(context.Background(), RepairRequest{})

	require.NoError(t, err)
	require.NoError(t, os.Chmod(locked, 0o755))
	for _, call := range env.registry.Calls {
		if call.Method == "Save" {
			assert.Contains(t, call.Arguments.Get(1).(RegistryRecord).Skills, "saw", "a folder that cannot be read is not a missing folder")
		}
	}
	assert.Empty(t, report.Changes)
	assert.Equal(t, filepath.Join(env.library, "tools/skills/saw"), linkTarget(t, connection))
	assert.True(t, exists(filepath.Join(env.library, "tools/skills/saw/SKILL.md")))
	assert.Contains(t, report.Notes[0], "left saw as it is")
}

func TestLibraryUseCase_RepairWhenEverythingIsInOrder(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	clarifyPath := filepath.Join(env.library, "clarify")
	writeTree(t, env.library, map[string]string{"clarify/SKILL.md": clarifySkill})
	link(t, clarifyPath, env.path(".claude/skills/clarify"))
	useRecord(env, libraryWithClarify(ConnectionRecord{Skill: "clarify", Assistant: "claude", Path: env.path(".claude/skills/clarify")}))

	report, err := env.useCase.Repair(context.Background(), RepairRequest{})

	require.NoError(t, err)
	assert.Empty(t, report.Changes)
	assert.Equal(t, []string{"Everything is in order"}, report.Notes)
}

func TestLibraryUseCase_RepairClearsWhatChangesLeftBehind(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	metadata := filepath.Join(env.library, MetadataDirectory)
	leftovers := []string{"trash", "staging", "downloads", "cache"}
	for _, leftover := range leftovers {
		writeTree(t, filepath.Join(metadata, leftover), map[string]string{"left/file": "x"})
	}

	_, err := env.useCase.Repair(context.Background(), RepairRequest{})

	require.NoError(t, err)
	for _, leftover := range leftovers {
		assert.False(t, exists(filepath.Join(metadata, leftover)), leftover)
	}
}

func TestLibraryUseCase_RepairNotes(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	project := env.path("work/prd")
	link(t, project, filepath.Join(env.library, "prd"))
	writeTree(t, env.library, map[string]string{
		"lost--cmd/SKILL.md": "x", "broken--cmd/SKILL.md": "x", "same--cmd/SKILL.md": "x", "bad-bundle--cmd/SKILL.md": "x",
	})
	writeTree(t, env.home, map[string]string{"cmds/broken.md": "---\nname: [x\n---\n", "cmds/same.md": "Same", "cmds/cmd.md": "Cmd"})
	same, err := skill.NewCommandDomain("same", []byte("Same"))
	require.NoError(t, err)
	useRecord(env, RegistryRecord{Skills: map[string]SkillRecord{
		"prd":             {Kind: "linked", Target: project},
		"lost--cmd":       {Kind: "generated", Origin: OriginRecord{Path: env.path("cmds/lost.md")}},
		"broken--cmd":     {Kind: "generated", Origin: OriginRecord{Path: env.path("cmds/broken.md")}},
		"same--cmd":       {Kind: "generated", Origin: OriginRecord{Path: env.path("cmds/same.md"), SourceHash: same.Fingerprint()}},
		"bad-bundle--cmd": {Kind: "generated", Origin: OriginRecord{Path: env.path("cmds/cmd.md"), Bundle: "???"}},
	}})

	report, err := env.useCase.Repair(context.Background(), RepairRequest{DryRun: true})

	require.NoError(t, err)
	assert.Empty(t, report.Changes)
	assert.Len(t, report.Notes, 5)
	assert.Contains(t, report.Notes[0], "bad-bundle--cmd: ")
	assert.Contains(t, report.Notes[1], "broken--cmd: ")
	assert.Equal(t, "lost--cmd: its slash command "+env.path("cmds/lost.md")+" can no longer be read", report.Notes[2])
	assert.Equal(t, "prd is broken: "+project+" no longer exists", report.Notes[3])
	assert.Equal(t, "Everything is in order", report.Notes[4])
}

func TestLibraryUseCase_Snapshot(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	useRecord(env, RegistryRecord{
		Skills: map[string]SkillRecord{
			"prd": {Kind: "linked", Target: "/work/prd", Origin: OriginRecord{Type: "folder", Path: "/work/prd"}},
			"clarify": {Kind: "owned", Origin: OriginRecord{Type: "repository", Repository: "https://x/y.git", Commit: "abc", ContentHash: "h",
				Bundle: "tdd", Marketplace: "https://x/market.git", MarketplaceReference: "main", BundlePath: "plugins/tdd"}},
		},
		Connections: []ConnectionRecord{{Skill: "clarify", Assistant: "codex", Path: "/home/.agents/skills/clarify"}},
	})

	snapshot, err := env.useCase.Snapshot(context.Background())

	require.NoError(t, err)
	assert.Equal(t, LibrarySnapshotDto{Root: env.library, Skills: []LibrarySkillDto{
		{Name: "clarify", Kind: KindOwned, Path: filepath.Join(env.library, "clarify"),
			Origin: OriginVo{Type: OriginRepository, Repository: "https://x/y.git", Commit: "abc", ContentHash: "h",
				Bundle: "tdd", Marketplace: "https://x/market.git", MarketplaceReference: "main", BundlePath: "plugins/tdd"},
			Connections: []ConnectionDto{{Assistant: provider.Codex, Path: "/home/.agents/skills/clarify", Intact: false}}},
		{Name: "prd", Kind: KindLinked, Path: filepath.Join(env.library, "prd"), Target: "/work/prd",
			Origin: OriginVo{Type: OriginFolder, Path: "/work/prd"}, Connections: []ConnectionDto{}},
	}}, snapshot)
}

func TestLibraryUseCase_RepairForgetsAMissingSkillAndItsLinks(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	claudePath := env.path(".claude/skills/gone")
	link(t, filepath.Join(env.library, "gone"), claudePath)
	useRecord(env, RegistryRecord{Skills: map[string]SkillRecord{"gone": {Kind: "owned"}},
		Connections: []ConnectionRecord{{Skill: "gone", Assistant: "claude", Path: claudePath}}})

	_, err := env.useCase.Repair(context.Background(), RepairRequest{})

	require.NoError(t, err)
	_, statErr := os.Lstat(claudePath)
	assert.Error(t, statErr)
	assert.Empty(t, env.saved.Skills)
}

func TestLibraryUseCase_SnapshotTellsWhetherConnectionsAreIntact(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	writeTree(t, env.library, map[string]string{"clarify/SKILL.md": clarifySkill})
	link(t, filepath.Join(env.library, "clarify"), env.path(".claude/skills/clarify"))
	writeTree(t, env.path(".agents/skills/clarify"), map[string]string{"SKILL.md": "replaced"})
	link(t, filepath.Join(env.library, "gone"), env.path(".claude/skills/gone"))
	useRecord(env, RegistryRecord{
		Skills: map[string]SkillRecord{"clarify": {Kind: "owned"}, "gone": {Kind: "owned"}},
		Connections: []ConnectionRecord{
			{Skill: "clarify", Assistant: "claude", Path: env.path(".claude/skills/clarify")},
			{Skill: "clarify", Assistant: "codex", Path: env.path(".agents/skills/clarify")},
			{Skill: "gone", Assistant: "claude", Path: env.path(".claude/skills/gone")},
		},
	})

	snapshot, err := env.useCase.Snapshot(context.Background())

	require.NoError(t, err)
	assert.True(t, snapshot.Skills[0].Connections[0].Intact)
	assert.False(t, snapshot.Skills[0].Connections[1].Intact)
	assert.False(t, snapshot.Skills[1].Connections[0].Intact)
}

func TestLibraryUseCase_Rebuild(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	commandPath := env.path("cache/repo/commands/review.md")
	writeTree(t, env.home, map[string]string{"cache/repo/commands/review.md": "---\ndescription: New\n---\nLook.\n"})
	writeTree(t, env.library, map[string]string{"repo--review/SKILL.md": "---\nname: repo--review\ndescription: Old\n---\nLook.\n"})
	useRecord(env, RegistryRecord{Skills: map[string]SkillRecord{
		"repo--review": {Kind: "generated", Origin: OriginRecord{Type: "command", Path: commandPath, Bundle: "repo", Commit: "old"}},
		"owned":        {Kind: "owned"},
	}})

	report, err := env.useCase.Rebuild(context.Background(), RebuildRequest{Skill: "repo--review", Commit: "new"})
	_, ownedErr := env.useCase.Rebuild(context.Background(), RebuildRequest{Skill: "owned"})
	_, missingErr := env.useCase.Rebuild(context.Background(), RebuildRequest{Skill: "nope"})

	require.NoError(t, err)
	assert.Equal(t, []string{"rebuild repo--review from " + commandPath}, report.Changes)
	assert.Contains(t, readFile(t, filepath.Join(env.library, "repo--review/SKILL.md")), "New")
	assert.Equal(t, "new", env.saved.Skills["repo--review"].Origin.Commit)
	assert.ErrorIs(t, ownedErr, ErrNotGenerated)
	assert.ErrorIs(t, missingErr, ErrNotGenerated)
}

func TestLibraryUseCase_RebuildFromWhereThePluginMoved(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	oldPath := env.path("cache/old/commands/go.md")
	newPath := env.path("cache/new/commands/go.md")
	writeTree(t, env.home, map[string]string{"cache/old/commands/go.md": "---\ndescription: Old\n---\nGo.\n", "cache/new/commands/go.md": "---\ndescription: Moved\n---\nGo.\n"})
	writeTree(t, env.library, map[string]string{"tdd--go/SKILL.md": "---\nname: tdd--go\ndescription: Old\n---\nGo.\n"})
	useRecord(env, RegistryRecord{Skills: map[string]SkillRecord{
		"tdd--go": {Kind: "generated", Origin: OriginRecord{Type: "command", Path: oldPath, Bundle: "tdd", Repository: "https://github.com/bob/tdd.git", Commit: "old",
			Marketplace: "https://github.com/alice/market.git"}},
	}})

	_, err := env.useCase.Rebuild(context.Background(), RebuildRequest{Skill: "tdd--go", Commit: "new", Origin: &OriginVo{
		Type: OriginCommand, Path: newPath, Bundle: "tdd", Repository: "https://github.com/dave/tdd.git",
		Marketplace: "https://github.com/alice/market.git", MarketplaceReference: "main", BundlePath: "plugins/tdd",
	}})

	require.NoError(t, err)
	assert.Contains(t, readFile(t, filepath.Join(env.library, "tdd--go/SKILL.md")), "Moved")
	origin := env.saved.Skills["tdd--go"].Origin
	assert.Equal(t, newPath, origin.Path)
	assert.Equal(t, "https://github.com/dave/tdd.git", origin.Repository)
	assert.Equal(t, "new", origin.Commit)
	assert.Equal(t, "https://github.com/alice/market.git", origin.Marketplace)
	assert.Equal(t, "main", origin.MarketplaceReference)
	assert.Equal(t, "plugins/tdd", origin.BundlePath)
	assert.NotEmpty(t, origin.SourceHash)
}

func TestLibraryUseCase_RebuildAfterAMoveLeavesAnUnchangedCommandAlone(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	command := "---\ndescription: Same\n---\nGo.\n"
	oldPath := env.path("cache/old/commands/go.md")
	newPath := env.path("cache/new/commands/go.md")
	writeTree(t, env.home, map[string]string{"cache/old/commands/go.md": command, "cache/new/commands/go.md": command})
	writeTree(t, env.library, map[string]string{"tdd--go/SKILL.md": "built from the old place\n"})
	built, err := skill.NewCommandFileDomain(oldPath)
	require.NoError(t, err)
	useRecord(env, RegistryRecord{Skills: map[string]SkillRecord{"tdd--go": {Kind: "generated",
		Origin: OriginRecord{Type: "command", Path: oldPath, Bundle: "tdd", SourceHash: built.Fingerprint()}}}})

	report, err := env.useCase.Rebuild(context.Background(), RebuildRequest{Skill: "tdd--go", Origin: &OriginVo{Type: OriginCommand, Path: newPath, Bundle: "tdd"}})

	require.NoError(t, err)
	assert.Empty(t, report.Changes)
	assert.Equal(t, "built from the old place\n", readFile(t, filepath.Join(env.library, "tdd--go/SKILL.md")))
	assert.Equal(t, newPath, env.saved.Skills["tdd--go"].Origin.Path)
}
