package plugins

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

var everyAssistant = []provider.Assistant{provider.Claude, provider.Codex, provider.Antigravity}

func sddSkill(name, folder string, connected ...provider.Assistant) hub.LibrarySkillDto {
	connections := []hub.ConnectionDto{}
	for _, assistant := range connected {
		connections = append(connections, hub.ConnectionDto{Assistant: assistant})
	}
	librarySkill := hub.LibrarySkillDto{Name: name, Kind: hub.KindOwned, Connections: connections,
		Origin: hub.OriginVo{Type: hub.OriginRepository, Repository: "https://github.com/bob/sdd.git", Marketplace: marketplace, Bundle: "sdd-skills"}}
	if folder != "" {
		librarySkill.Plugin, librarySkill.Place = folder, "skills/"+name
	}
	return librarySkill
}

func TestNewPluginsDomain(t *testing.T) {
	automaticActions := []hub.AutomaticActionStatusDto{{Assistant: provider.Claude, State: "on"}}
	snapshot := hub.LibrarySnapshotDto{
		Skills: []hub.LibrarySkillDto{
			sddSkill("brief", "", provider.Claude, provider.Codex),
			sddSkill("clarify", "my-sdd", provider.Claude),
			{Name: "notes", Kind: hub.KindOwned, Origin: hub.OriginVo{Type: hub.OriginAssistant, Assistant: provider.Claude}},
			{Name: "zeta", Kind: hub.KindOwned, Origin: hub.OriginVo{Type: hub.OriginRepository, Repository: kitRepository}},
		},
		Plugins: []hub.PluginFolderDto{{Name: "my-sdd", AutomaticActions: automaticActions}},
	}

	plugins := NewPluginsDomain(snapshot, everyAssistant).ToDtos()

	require.Len(t, plugins, 2, "notes came from an assistant and belongs to no plugin; plugins are listed by name")
	assert.Equal(t, PluginDto{Key: "repository " + kitRepository + "##", Name: "kit", From: "team/kit", Repository: "team/kit", Skills: []string{"zeta"},
		HeldAlone: []string{"zeta"}, Given: map[provider.Assistant]int{provider.Claude: 0, provider.Codex: 0, provider.Antigravity: 0},
		UpdateSource: "repository " + kitRepository + "#"}, plugins[0])
	assert.Equal(t, PluginDto{Key: sddKey, Name: "my-sdd", From: "alice/market", Folder: "my-sdd", Skills: []string{"brief", "clarify"},
		HeldAlone: []string{"brief"}, Given: map[provider.Assistant]int{provider.Claude: 2, provider.Codex: 1, provider.Antigravity: 0},
		AutomaticActions: automaticActions, UpdateSource: sddKey}, plugins[1])
}

func TestPluginsDomain_Named(t *testing.T) {
	inProject := hub.LibrarySkillDto{Name: "plan", Kind: hub.KindGenerated, Origin: hub.OriginVo{Type: hub.OriginCommand,
		Repository: "https://github.com/carol/drafts.git"}}
	domain := NewPluginsDomain(hub.LibrarySnapshotDto{Skills: []hub.LibrarySkillDto{sddSkill("clarify", "sdd-skills"), inProject}}, everyAssistant)
	tests := []struct {
		name          string
		plugin        string
		expected      []string
		expectedError error
		message       string
	}{
		{name: "by name", plugin: "sdd-skills", expected: []string{"clarify"}},
		{name: "by key", plugin: "repository https://github.com/carol/drafts.git##", expected: []string{"plan"}},
		{name: "a repository plugin by owner/repo, as the card shows it", plugin: "carol/drafts", expected: []string{"plan"}},
		{name: "a repository plugin by its short name", plugin: "drafts", expected: []string{"plan"}},
		{name: "a name no plugin has", plugin: "ghost", expectedError: hub.ErrUnknownPlugin, message: "ghost is not a plugin in the library"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			plugin, err := domain.Named(testCase.plugin)

			if testCase.expectedError != nil {
				assert.ErrorIs(t, err, testCase.expectedError)
				assert.EqualError(t, err, testCase.message)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.expected, plugin.Skills)
		})
	}

	t.Run("a name two plugins share is refused, naming each with where it came from", func(t *testing.T) {
		shared := hub.LibrarySkillDto{Name: "draft", Kind: hub.KindOwned, Origin: hub.OriginVo{Type: hub.OriginRepository,
			Repository: "https://github.com/dave/tools.git", Marketplace: "https://github.com/dave/market.git", Bundle: "sdd-skills"}}
		twice := NewPluginsDomain(hub.LibrarySnapshotDto{Skills: []hub.LibrarySkillDto{sddSkill("clarify", ""), shared}}, everyAssistant)

		_, err := twice.Named("sdd-skills")

		assert.ErrorIs(t, err, hub.ErrAmbiguousPlugin)
		assert.ErrorContains(t, err, `"`+sddKey+`" (from alice/market)`)
		assert.ErrorContains(t, err, `"marketplace https://github.com/dave/market.git##sdd-skills" (from dave/market)`)
	})
}

func TestPluginsDomain_NamedByOwnerAndRepository(t *testing.T) {
	kit := func(owner string) hub.LibrarySkillDto {
		return hub.LibrarySkillDto{Name: owner + "-review", Kind: hub.KindOwned,
			Origin: hub.OriginVo{Type: hub.OriginRepository, Repository: "https://github.com/" + owner + "/kit.git"}}
	}
	domain := NewPluginsDomain(hub.LibrarySnapshotDto{Skills: []hub.LibrarySkillDto{kit("team"), kit("other")}}, everyAssistant)

	team, err := domain.Named("team/kit")
	require.NoError(t, err)
	_, shortErr := domain.Named("kit")

	assert.Equal(t, []string{"team-review"}, team.Skills)
	assert.ErrorIs(t, shortErr, hub.ErrAmbiguousPlugin, "the short name two repositories share names neither")
}
