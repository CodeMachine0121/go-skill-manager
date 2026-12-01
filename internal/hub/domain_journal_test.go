package hub

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

// crashedEnvironment is a home where a change stopped half-way: the process died while saving the registry.
func crashedEnvironment(t *testing.T) (environment, string) {
	t.Helper()
	home := t.TempDir()
	library := filepath.Join(home, ".skills")
	registry := new(MockRegistryRepository)
	registry.On("Load", mock.Anything).Return(RegistryRecord{}, nil)
	registry.On("Save", mock.Anything, mock.Anything).Run(func(mock.Arguments) { panic("the process is killed") }).Return(nil)
	catalog := provider.NewCatalogDomain(home, nil)
	env := environment{home: home, library: library, registry: registry, saved: new(RegistryRecord), catalog: catalog,
		useCase: NewLibraryUseCase(registry, catalog, library)}
	original := env.path(".claude/skills/my-notes")
	writeTree(t, original, map[string]string{"SKILL.md": completeSkill, "scripts/run.sh": "echo"})
	func() {
		defer func() { _ = recover() }()
		_, _ = env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{{
			Name: "my-notes", Source: original, Placement: PlacementMove,
			Origin:          OriginVo{Type: OriginAssistant, Assistant: provider.Claude, Path: original},
			OriginAssistant: provider.Claude, OriginPath: original, Assistants: []provider.Assistant{provider.Claude},
		}}})
	}()
	require.True(t, isRealDirectory(t, filepath.Join(library, "my-notes")), "the skill was moved before the crash")
	require.Equal(t, filepath.Join(library, "my-notes"), linkTarget(t, original), "and linked back")
	return env, original
}

func TestLibraryUseCase_AnInterruptedChangeIsRolledBackBySync(t *testing.T) {
	env, original := crashedEnvironment(t)
	after := env.reloaded(t)

	_, refused := after.useCase.Connect(context.Background(), ConnectionRequest{Skill: "my-notes", Assistants: []provider.Assistant{provider.Codex}})
	preview, previewErr := after.useCase.Repair(context.Background(), RepairRequest{DryRun: true})
	report, err := after.useCase.Repair(context.Background(), RepairRequest{})

	assert.ErrorIs(t, refused, ErrInterruptedChange, "nothing is built on a half-made change")
	require.NoError(t, previewErr)
	assert.Equal(t, []string{"roll back the interrupted change (3 steps)"}, preview.Changes)
	require.NoError(t, err)
	assert.True(t, isRealDirectory(t, original), "the skill is back where it was, as a real folder")
	assert.Equal(t, completeSkill, readFile(t, filepath.Join(original, "SKILL.md")))
	assert.Equal(t, "echo", readFile(t, filepath.Join(original, "scripts/run.sh")))
	assert.False(t, exists(filepath.Join(env.library, "my-notes")))
	assert.Contains(t, report.Notes, "rolled back a change that was interrupted")
	assert.False(t, NewChangeJournalDomain(env.library).Interrupted())
	_, err = after.reloaded(t).useCase.Connect(context.Background(), ConnectionRequest{Skill: "my-notes", Assistants: []provider.Assistant{provider.Codex}})
	assert.ErrorIs(t, err, ErrSkillNotInLibrary, "the library works again, as it was before the change")
}

func TestChangePlanDomain_JournalIsGoneOnceTheChangeEnds(t *testing.T) {
	tests := []struct {
		name  string
		steps func(root string) []changeStep
		fails bool
	}{
		{name: "a change made in full", steps: func(root string) []changeStep {
			return []changeStep{createSymlinkStep{path: filepath.Join(root, "a"), target: "x"}}
		}},
		{name: "a change undone in full", fails: true, steps: func(root string) []changeStep {
			return []changeStep{createSymlinkStep{path: filepath.Join(root, "a"), target: "x"}, createSymlinkStep{path: filepath.Join(root, "a"), target: "y"}}
		}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			root := t.TempDir()
			plan := &ChangePlanDomain{}
			for _, step := range testCase.steps(root) {
				plan.Add(step)
			}
			journal := NewChangeJournalDomain(root)

			err := plan.Execute(journal)

			assert.Equal(t, testCase.fails, err != nil)
			assert.False(t, journal.Interrupted())
		})
	}
}

func TestInterruptedStepDomain_RollBack(t *testing.T) {
	tests := []struct {
		name         string
		arrange      func(t *testing.T, root string) JournalStepRecord
		assertOnDisk func(t *testing.T, root string)
	}{
		{name: "a move across filesystems stopped after the original was set aside", arrange: func(t *testing.T, root string) JournalStepRecord {
			writeTree(t, root, map[string]string{"to/SKILL.md": "whole", ".from.skillmgr-moved/SKILL.md": "part"})
			return JournalStepRecord{Kind: "move", From: filepath.Join(root, "from"), To: filepath.Join(root, "to")}
		}, assertOnDisk: func(t *testing.T, root string) {
			assert.Equal(t, "whole", readFile(t, filepath.Join(root, "from/SKILL.md")))
			assert.False(t, exists(filepath.Join(root, "to")))
			assert.False(t, exists(filepath.Join(root, ".from.skillmgr-moved")))
		}},
		{name: "a move across filesystems stopped while copying", arrange: func(t *testing.T, root string) JournalStepRecord {
			writeTree(t, root, map[string]string{"from/SKILL.md": "whole", "from/b": "b", "to/SKILL.md": "whole"})
			return JournalStepRecord{Kind: "move", From: filepath.Join(root, "from"), To: filepath.Join(root, "to")}
		}, assertOnDisk: func(t *testing.T, root string) {
			assert.Equal(t, "b", readFile(t, filepath.Join(root, "from/b")))
			assert.False(t, exists(filepath.Join(root, "to")))
		}},
		{name: "a move that never started leaves a folder that was there before", arrange: func(t *testing.T, root string) JournalStepRecord {
			writeTree(t, root, map[string]string{"from/SKILL.md": "mine", "to/SKILL.md": "someone else's"})
			return JournalStepRecord{Kind: "move", From: filepath.Join(root, "from"), To: filepath.Join(root, "to"), Existed: true}
		}, assertOnDisk: func(t *testing.T, root string) {
			assert.Equal(t, "someone else's", readFile(t, filepath.Join(root, "to/SKILL.md")))
		}},
		{name: "a written file gets its content back", arrange: func(t *testing.T, root string) JournalStepRecord {
			writeTree(t, root, map[string]string{"SKILL.md": "rewritten"})
			return JournalStepRecord{Kind: "write", Path: filepath.Join(root, "SKILL.md"), HadPrevious: true, Previous: []byte("original")}
		}, assertOnDisk: func(t *testing.T, root string) {
			assert.Equal(t, "original", readFile(t, filepath.Join(root, "SKILL.md")))
		}},
		{name: "a file that was a link is a link again", arrange: func(t *testing.T, root string) JournalStepRecord {
			writeTree(t, root, map[string]string{"SKILL.md": "rewritten"})
			return JournalStepRecord{Kind: "write", Path: filepath.Join(root, "SKILL.md"), Target: "../shared/SKILL.md"}
		}, assertOnDisk: func(t *testing.T, root string) {
			assert.Equal(t, "../shared/SKILL.md", linkTarget(t, filepath.Join(root, "SKILL.md")))
		}},
		{name: "a removed link comes back", arrange: func(t *testing.T, root string) JournalStepRecord {
			return JournalStepRecord{Kind: "unlink", Path: filepath.Join(root, "clarify"), Target: "/library/clarify"}
		}, assertOnDisk: func(t *testing.T, root string) {
			assert.Equal(t, "/library/clarify", linkTarget(t, filepath.Join(root, "clarify")))
		}},
		{name: "a folder comes back from the trash", arrange: func(t *testing.T, root string) JournalStepRecord {
			writeTree(t, root, map[string]string{"trash/clarify-1/SKILL.md": "kept"})
			return JournalStepRecord{Kind: "remove", Path: filepath.Join(root, "clarify"), To: filepath.Join(root, "trash/clarify-1")}
		}, assertOnDisk: func(t *testing.T, root string) {
			assert.Equal(t, "kept", readFile(t, filepath.Join(root, "clarify/SKILL.md")))
		}},
		{name: "settings still holding what skillmgr wrote are put back", arrange: func(t *testing.T, root string) JournalStepRecord {
			writeTree(t, root, map[string]string{"settings.json": `{"hooks":{}}`})
			return JournalStepRecord{Kind: "settings", Path: filepath.Join(root, "settings.json"), HadPrevious: true,
				Previous: []byte(`{}`), Content: []byte(`{"hooks":{}}`), Existed: true}
		}, assertOnDisk: func(t *testing.T, root string) {
			assert.Equal(t, `{}`, readFile(t, filepath.Join(root, "settings.json")))
		}},
		{name: "settings someone edited since are left alone", arrange: func(t *testing.T, root string) JournalStepRecord {
			writeTree(t, root, map[string]string{"settings.json": `{"model":"opus"}`})
			return JournalStepRecord{Kind: "settings", Path: filepath.Join(root, "settings.json"), HadPrevious: true,
				Previous: []byte(`{}`), Content: []byte(`{"hooks":{}}`), Existed: true}
		}, assertOnDisk: func(t *testing.T, root string) {
			assert.Equal(t, `{"model":"opus"}`, readFile(t, filepath.Join(root, "settings.json")))
		}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			root := t.TempDir()
			record := testCase.arrange(t, root)

			_, err := record.ToDomain().RollBack(context.Background(), new(MockRegistryRepository))

			require.NoError(t, err)
			testCase.assertOnDisk(t, root)
		})
	}
}

func TestChangeJournalDomain_RollBackOfAnUnreadableJournal(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{MetadataDirectory + "/journal.json": "{not json"})

	_, err := NewChangeJournalDomain(root).RollBack(context.Background(), new(MockRegistryRepository))

	assert.ErrorIs(t, err, ErrCorruptJournal)
	assert.True(t, exists(filepath.Join(root, MetadataDirectory, "journal.json")), "a journal that cannot be read is kept")
	_ = os.Remove(filepath.Join(root, MetadataDirectory, "journal.json"))
}
