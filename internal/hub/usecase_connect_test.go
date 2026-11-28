package hub

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

const clarifySkill = "---\nname: clarify\ndescription: Clarify\n---\n"

func libraryWithClarify(connections ...ConnectionRecord) RegistryRecord {
	return RegistryRecord{Skills: map[string]SkillRecord{"clarify": {Kind: "owned"}}, Connections: connections}
}

func TestLibraryUseCase_Connect(t *testing.T) {
	tests := []struct {
		name                string
		arrange             func(t *testing.T, env environment) RegistryRecord
		assistants          []provider.Assistant
		expectedSkipped     []SkippedDto
		expectedConnections []string
		expectSave          bool
	}{
		{
			name:                "giving a skill to two assistants",
			arrange:             func(t *testing.T, env environment) RegistryRecord { return libraryWithClarify() },
			assistants:          []provider.Assistant{provider.Codex, provider.Antigravity},
			expectedConnections: []string{"codex", "antigravity"},
			expectSave:          true,
		},
		{
			name: "giving a skill an assistant already has from the library",
			arrange: func(t *testing.T, env environment) RegistryRecord {
				return libraryWithClarify(ConnectionRecord{Skill: "clarify", Assistant: "codex", Path: env.path(".agents/skills/clarify")})
			},
			assistants:      []provider.Assistant{provider.Codex},
			expectedSkipped: []SkippedDto{{Subject: "clarify", Reason: "clarify is already available to Codex"}},
		},
		{
			name: "the assistant has its own unrelated skill with that name",
			arrange: func(t *testing.T, env environment) RegistryRecord {
				writeTree(t, env.path(".agents/skills/clarify"), map[string]string{"SKILL.md": "own"})
				return libraryWithClarify()
			},
			assistants:      []provider.Assistant{provider.Codex},
			expectedSkipped: []SkippedDto{{Subject: "clarify", Reason: "Codex already has its own clarify; skipped"}},
		},
		{
			name: "an unrecorded link that already points to the library is recorded",
			arrange: func(t *testing.T, env environment) RegistryRecord {
				link(t, filepath.Join(env.library, "clarify"), env.path(".agents/skills/clarify"))
				return libraryWithClarify()
			},
			assistants:          []provider.Assistant{provider.Codex},
			expectedConnections: []string{"codex"},
			expectSave:          true,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			probe := newEnvironment(t, RegistryRecord{})
			record := testCase.arrange(t, probe)
			env := probe
			env.registry = new(MockRegistryRepository)
			env.registry.On("Load", mock.Anything).Return(record, nil)
			env.registry.On("Save", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
				*env.saved = args.Get(1).(RegistryRecord)
			}).Return(nil).Maybe()
			env.useCase = NewLibraryUseCase(env.registry, env.catalog, env.library)
			writeTree(t, env.library, map[string]string{"clarify/SKILL.md": clarifySkill})
			before := readFile(t, filepath.Join(env.library, "clarify/SKILL.md"))

			report, err := env.useCase.Connect(context.Background(), ConnectionRequest{Skill: "clarify", Assistants: testCase.assistants})

			require.NoError(t, err)
			assert.Equal(t, testCase.expectedSkipped, report.Skipped)
			assert.Equal(t, before, readFile(t, filepath.Join(env.library, "clarify/SKILL.md")))
			if !testCase.expectSave {
				env.registry.AssertNotCalled(t, "Save", mock.Anything, mock.Anything)
				return
			}
			saved := []string{}
			for _, connection := range env.saved.Connections {
				saved = append(saved, connection.Assistant)
				assert.Equal(t, filepath.Join(env.library, "clarify"), linkTarget(t, connection.Path))
			}
			assert.ElementsMatch(t, testCase.expectedConnections, saved)
		})
	}
}

func TestLibraryUseCase_ConnectFailures(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{Skills: map[string]SkillRecord{"empty": {Kind: "owned"}}})

	_, missingErr := env.useCase.Connect(context.Background(), ConnectionRequest{Skill: "nope", Assistants: []provider.Assistant{provider.Codex}})
	_, documentErr := env.useCase.Connect(context.Background(), ConnectionRequest{Skill: "empty", Assistants: []provider.Assistant{provider.Codex}})

	assert.ErrorIs(t, missingErr, ErrSkillNotInLibrary)
	assert.Error(t, documentErr)
}

func TestLibraryUseCase_ConnectPreview(t *testing.T) {
	env := newEnvironment(t, libraryWithClarify())
	writeTree(t, env.library, map[string]string{"clarify/SKILL.md": clarifySkill})

	report, err := env.useCase.Connect(context.Background(), ConnectionRequest{Skill: "clarify", Assistants: []provider.Assistant{provider.Codex}, DryRun: true})

	require.NoError(t, err)
	assert.Equal(t, []string{"connect Codex: " + env.path(".agents/skills/clarify") + " → " + filepath.Join(env.library, "clarify")}, report.Changes)
	assert.False(t, exists(env.path(".agents/skills/clarify")))
}

func TestLibraryUseCase_Disconnect(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	hubPath := filepath.Join(env.library, "clarify")
	codexPath := env.path(".agents/skills/clarify")
	claudePath := env.path(".claude/skills/clarify")
	antigravityPath := env.path(".gemini/config/skills/clarify")
	writeTree(t, env.library, map[string]string{"clarify/SKILL.md": clarifySkill})
	link(t, hubPath, codexPath)
	link(t, hubPath, claudePath)
	writeTree(t, antigravityPath, map[string]string{"SKILL.md": "replaced by the user"})
	env.registry.ExpectedCalls[0].ReturnArguments = mock.Arguments{libraryWithClarify(
		ConnectionRecord{Skill: "clarify", Assistant: "codex", Path: codexPath},
		ConnectionRecord{Skill: "clarify", Assistant: "claude", Path: claudePath},
		ConnectionRecord{Skill: "clarify", Assistant: "antigravity", Path: antigravityPath},
	), nil}

	report, err := env.useCase.Disconnect(context.Background(), DisconnectionRequest{Skill: "clarify",
		Assistants: []provider.Assistant{provider.Codex, provider.Antigravity}})

	require.NoError(t, err)
	assert.False(t, exists(codexPath))
	assert.Equal(t, hubPath, linkTarget(t, claudePath))
	assert.True(t, isRealDirectory(t, hubPath))
	assert.True(t, isRealDirectory(t, antigravityPath))
	assert.Equal(t, []ConnectionRecord{{Skill: "clarify", Assistant: "claude", Path: claudePath}}, env.saved.Connections)
	assert.Equal(t, []string{"left " + antigravityPath + " alone: it no longer points to the library"}, report.Notes)
}

func TestLibraryUseCase_DisconnectSkipsAssistantsWithoutTheSkill(t *testing.T) {
	env := newEnvironment(t, libraryWithClarify())

	report, err := env.useCase.Disconnect(context.Background(), DisconnectionRequest{Skill: "clarify", Assistants: []provider.Assistant{provider.Codex}})
	_, missingErr := env.useCase.Disconnect(context.Background(), DisconnectionRequest{Skill: "nope"})

	require.NoError(t, err)
	assert.Equal(t, []SkippedDto{{Subject: "clarify", Reason: "Codex does not use clarify from the library"}}, report.Skipped)
	assert.ErrorIs(t, missingErr, ErrSkillNotInLibrary)
	env.registry.AssertNotCalled(t, "Save", mock.Anything, mock.Anything)
}
