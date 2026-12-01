package hub

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

const relayProgram = "/opt/bin/skillmgr"

const reviewHooks = `{"hooks":{"PostToolUse":[{"matcher":"Write|Edit","hooks":[{"type":"command","command":"python3 \"${CLAUDE_PLUGIN_ROOT}/scripts/review.py\"","timeout":120}]}]}}`

func automaticActionForms(env environment) []iAutomaticActionForm {
	return []iAutomaticActionForm{
		provider.NewClaudeAutomaticActionForm(env.home, env.library),
		provider.NewCodexAutomaticActionForm(env.home, env.library, relayProgram),
		provider.NewAntigravityAutomaticActionForm(env.home, relayProgram),
	}
}

// withAutomaticActions is the environment's library keeping the three assistants' automatic actions.
func (env environment) withAutomaticActions() environment {
	env.useCase = NewLibraryUseCase(env.registry, env.catalog, env.library, automaticActionForms(env)...)
	return env
}

// sddPluginWithHooks writes the SDD plugin with the given hooks file.
func sddPluginWithHooks(t *testing.T, env environment, hooks string) string {
	t.Helper()
	root := sddPlugin(t, env)
	writeTree(t, root, map[string]string{"hooks/hooks.json": hooks})
	return root
}

type claudeHandlerVo struct {
	Matcher string
	Command string
	Timeout int
}

// claudeHandlers lists Claude Code's PostToolUse handlers as the settings file holds them.
func claudeHandlers(t *testing.T, path string) []claudeHandlerVo {
	t.Helper()
	content, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	require.NoError(t, err)
	var settings struct {
		Hooks map[string][]struct {
			Matcher string `json:"matcher"`
			Hooks   []struct {
				Command string `json:"command"`
				Timeout int    `json:"timeout"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	require.NoError(t, json.Unmarshal(content, &settings))
	handlers := []claudeHandlerVo{}
	for _, group := range settings.Hooks["PostToolUse"] {
		for _, handler := range group.Hooks {
			handlers = append(handlers, claudeHandlerVo{Matcher: group.Matcher, Command: handler.Command, Timeout: handler.Timeout})
		}
	}
	return handlers
}

func (env environment) reviewHandler(script string) claudeHandlerVo {
	folder := filepath.Join(env.library, "sdd-skills")
	return claudeHandlerVo{Matcher: "Write|Edit", Timeout: 120,
		Command: "CLAUDE_PLUGIN_ROOT='" + folder + "' python3 \"" + folder + "/scripts/" + script + "\""}
}

func antigravityHooks(t *testing.T, env environment) map[string]map[string]json.RawMessage {
	t.Helper()
	content, err := os.ReadFile(env.path(".gemini/config/hooks.json"))
	if os.IsNotExist(err) {
		return map[string]map[string]json.RawMessage{}
	}
	require.NoError(t, err)
	hooks := map[string]map[string]json.RawMessage{}
	require.NoError(t, json.Unmarshal(content, &hooks))
	return hooks
}

func containing(lines []string, parts ...string) []string {
	found := []string{}
	for _, line := range lines {
		matches := true
		for _, part := range parts {
			matches = matches && strings.Contains(line, part)
		}
		if matches {
			found = append(found, line)
		}
	}
	return found
}

// keepingClarify puts the clone at upstream in sdd-skills' place, keeping the library's clarify.
func keepingClarify(upstream string) PluginFolderReplacementRequest {
	return PluginFolderReplacementRequest{Folder: "sdd-skills", Clone: upstream, Commit: "c2",
		Skills: []PluginFolderSkillVo{{Name: "clarify", Place: "skills/clarify", Keep: true}}}
}

func admitSdd(t *testing.T, env environment, root string, name string, assistants ...provider.Assistant) ChangeReportDto {
	t.Helper()
	report, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{sddAdmission(root, name, assistants...)}})
	require.NoError(t, err)
	return report
}

func TestLibraryUseCase_AutomaticActionsTurnOnWithTheSkill(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{}).withAutomaticActions()
	root := sddPluginWithHooks(t, env, reviewHooks)
	settings := env.path(".claude/settings.json")

	preview, err := env.useCase.Admit(context.Background(), AdmitRequest{DryRun: true,
		Skills: []AdmissionVo{sddAdmission(root, "clarify", provider.Claude)}})
	require.NoError(t, err)
	assert.Len(t, containing(preview.Changes, "turn on in Claude Code", "sdd-skills"), 1)
	assert.False(t, exists(settings), "cancelling at the preview changes nothing")
	assert.False(t, exists(filepath.Join(env.library, "sdd-skills")))

	admitSdd(t, env, root, "clarify", provider.Claude)

	assert.Equal(t, []claudeHandlerVo{env.reviewHandler("review.py")}, claudeHandlers(t, settings))
	assert.Equal(t, filepath.Join(env.library, "sdd-skills/skills/clarify"), linkTarget(t, env.path(".claude/skills/clarify")))
}

func TestLibraryUseCase_PluginWithoutAutomaticActionsBehavesAsBefore(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{}).withAutomaticActions()
	root := sddPlugin(t, env)

	report := admitSdd(t, env, root, "clarify", provider.Claude)

	assert.Empty(t, containing(report.Changes, "automatic actions"))
	assert.Empty(t, containing(report.Changes, "turn on"))
	assert.False(t, exists(env.path(".claude/settings.json")))
}

func TestLibraryUseCase_AutomaticActionsFollowThePluginInEachAssistant(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{}).withAutomaticActions()
	root := sddPluginWithHooks(t, env, reviewHooks)
	settings := env.path(".claude/settings.json")
	admitSdd(t, env, root, "clarify", provider.Claude, provider.Antigravity)

	env = env.reloaded(t).withAutomaticActions()
	report := admitSdd(t, env, root, "prd", provider.Claude)
	assert.Equal(t, []claudeHandlerVo{env.reviewHandler("review.py")}, claudeHandlers(t, settings), "a second skill does not set it up twice")
	assert.Empty(t, containing(report.Changes, "automatic actions"))
	assert.Empty(t, containing(report.Changes, "turn on"))

	env = env.reloaded(t).withAutomaticActions()
	_, err := env.useCase.Disconnect(context.Background(), DisconnectionRequest{Skill: "prd", Assistants: []provider.Assistant{provider.Claude}})
	require.NoError(t, err)
	assert.Equal(t, []claudeHandlerVo{env.reviewHandler("review.py")}, claudeHandlers(t, settings), "clarify is still given")

	env = env.reloaded(t).withAutomaticActions()
	report, err = env.useCase.Disconnect(context.Background(), DisconnectionRequest{Skill: "clarify", Assistants: []provider.Assistant{provider.Claude}})
	require.NoError(t, err)
	assert.Len(t, containing(report.Changes, "turn off", "sdd-skills", "Claude Code"), 1)
	assert.Empty(t, claudeHandlers(t, settings))
	assert.Contains(t, antigravityHooks(t, env), "skillmgr:sdd-skills", "Antigravity keeps its automatic actions")

	env = env.reloaded(t).withAutomaticActions()
	_, err = env.useCase.Remove(context.Background(), RemovalRequest{Skill: "prd", Confirmed: true})
	require.NoError(t, err)
	env = env.reloaded(t).withAutomaticActions()
	_, err = env.useCase.Remove(context.Background(), RemovalRequest{Skill: "clarify", Confirmed: true})
	require.NoError(t, err)
	assert.Empty(t, claudeHandlers(t, settings))
	assert.NotContains(t, antigravityHooks(t, env), "skillmgr:sdd-skills")
	assert.False(t, exists(filepath.Join(env.library, "sdd-skills")))
}

func TestLibraryUseCase_AutomaticActionsOfAPluginInsideItsClone(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{}).withAutomaticActions()
	root := sddClone(t, env, "nested", "plugins/sdd", "c1", map[string]string{"plugins/sdd/hooks/hooks.json": reviewHooks})
	plugin := filepath.Join(env.library, "sdd-skills", "plugins", "sdd")

	_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{
		cloneAdmission(root, "plugins/sdd", "c1", "clarify", provider.Claude, provider.Antigravity)}})

	require.NoError(t, err)
	assert.Equal(t, []claudeHandlerVo{{Matcher: "Write|Edit", Timeout: 120,
		Command: "CLAUDE_PLUGIN_ROOT='" + plugin + "' python3 \"" + plugin + "/scripts/review.py\""}}, claudeHandlers(t, env.path(".claude/settings.json")))
	assert.Contains(t, antigravityHooks(t, env), "skillmgr:sdd-skills")

	env = env.reloaded(t).withAutomaticActions()
	_, err = env.useCase.Disconnect(context.Background(), DisconnectionRequest{Skill: "clarify", Assistants: []provider.Assistant{provider.Claude, provider.Antigravity}})

	require.NoError(t, err)
	assert.Empty(t, claudeHandlers(t, env.path(".claude/settings.json")), "what skillmgr wrote for the plugin is found inside the clone too")
	assert.NotContains(t, antigravityHooks(t, env), "skillmgr:sdd-skills")
}

func TestLibraryUseCase_UpdatingAPluginUpdatesItsAutomaticActions(t *testing.T) {
	newUpdated := func(t *testing.T, hooks string) (environment, string) {
		t.Helper()
		env := newEnvironment(t, RegistryRecord{}).withAutomaticActions()
		root := sddPluginWithHooks(t, env, reviewHooks)
		admitSdd(t, env, root, "clarify", provider.Claude, provider.Antigravity)
		upstream := env.path("download", "sdd-v2")
		files := map[string]string{"scripts/jev_client.py": "client v1", "skills/clarify/SKILL.md": skillDocumentNamed("clarify")}
		if hooks != "" {
			files["hooks/hooks.json"] = hooks
		}
		writeTree(t, upstream, files)
		return env.reloaded(t).withAutomaticActions(), upstream
	}
	update := func(t *testing.T, env environment, upstream string) ChangeReportDto {
		t.Helper()
		report, err := env.useCase.ReplacePluginFolder(context.Background(), keepingClarify(upstream))
		require.NoError(t, err)
		return report
	}
	settingsOf := func(env environment) string { return env.path(".claude/settings.json") }

	t.Run("a changed automatic action is replaced", func(t *testing.T) {
		env, upstream := newUpdated(t, strings.ReplaceAll(reviewHooks, "review.py", "review2.py"))
		report := update(t, env, upstream)
		assert.Len(t, containing(report.Changes, "change the automatic actions of sdd-skills in Claude Code"), 1)
		assert.Empty(t, containing(report.Changes, "your edit will be replaced"))
		assert.Equal(t, []claudeHandlerVo{env.reviewHandler("review2.py")}, claudeHandlers(t, settingsOf(env)))
	})
	t.Run("an unchanged automatic action is left alone", func(t *testing.T) {
		env, upstream := newUpdated(t, reviewHooks)
		before := readFile(t, settingsOf(env))
		report := update(t, env, upstream)
		assert.Empty(t, containing(report.Changes, "Claude Code"))
		assert.Equal(t, before, readFile(t, settingsOf(env)))
	})
	t.Run("a hand edit is replaced and the preview says so", func(t *testing.T) {
		env, upstream := newUpdated(t, reviewHooks)
		edited := strings.ReplaceAll(readFile(t, settingsOf(env)), "review.py", "mine.py")
		require.NoError(t, os.WriteFile(settingsOf(env), []byte(edited), 0o644))
		report := update(t, env, upstream)
		assert.Len(t, containing(report.Changes, "Claude Code", "your edit will be replaced"), 1)
		assert.Equal(t, []claudeHandlerVo{env.reviewHandler("review.py")}, claudeHandlers(t, settingsOf(env)))
	})
	t.Run("a dropped automatic action is turned off", func(t *testing.T) {
		env, upstream := newUpdated(t, "")
		report := update(t, env, upstream)
		assert.Len(t, containing(report.Changes, "turn off", "Claude Code"), 1)
		assert.Len(t, containing(report.Changes, "turn off", "Antigravity"), 1)
		assert.Empty(t, claudeHandlers(t, settingsOf(env)))
		assert.NotContains(t, antigravityHooks(t, env), "skillmgr:sdd-skills")
	})
}

func TestLibraryUseCase_AutomaticActionsAnAssistantCannotRun(t *testing.T) {
	notification := `{"hooks":{"Notification":[{"hooks":[{"type":"command","command":"notify"}]}]}}`
	both := `{"hooks":{"Notification":[{"hooks":[{"type":"command","command":"notify"}]}],` + reviewHooks[len(`{"hooks":{`):]

	t.Run("an assistant without the moment still gets the skill", func(t *testing.T) {
		env := newEnvironment(t, RegistryRecord{}).withAutomaticActions()
		root := sddPluginWithHooks(t, env, notification)
		report := admitSdd(t, env, root, "clarify", provider.Antigravity)
		assert.Equal(t, filepath.Join(env.library, "sdd-skills/skills/clarify"), linkTarget(t, env.path(".gemini/config/skills/clarify")))
		assert.Len(t, containing(report.Notes, "will not run in Antigravity", "no such moment"), 1)
		snapshot, err := env.reloaded(t).withAutomaticActions().useCase.Snapshot(context.Background())
		require.NoError(t, err)
		assert.Contains(t, snapshot.Plugins[0].AutomaticActions, AutomaticActionStatusDto{Assistant: provider.Antigravity,
			State: AutomaticActionsWillNotRun, Action: "on a notification, run notify", Reason: "no such moment"})
	})
	t.Run("only the actions an assistant can run are set up", func(t *testing.T) {
		env := newEnvironment(t, RegistryRecord{}).withAutomaticActions()
		root := sddPluginWithHooks(t, env, both)
		report := admitSdd(t, env, root, "clarify", provider.Antigravity)
		hook := antigravityHooks(t, env)["skillmgr:sdd-skills"]
		assert.Contains(t, hook, "PostToolUse")
		assert.NotContains(t, hook, "Notification")
		assert.Len(t, containing(report.Notes, "will not run in Antigravity", "notify"), 1)
	})
	t.Run("settings that cannot be read are left untouched", func(t *testing.T) {
		env := newEnvironment(t, RegistryRecord{}).withAutomaticActions()
		root := sddPluginWithHooks(t, env, reviewHooks)
		writeTree(t, env.home, map[string]string{".claude/settings.json": "{not json"})
		report := admitSdd(t, env, root, "clarify", provider.Claude)
		assert.Equal(t, "{not json", readFile(t, env.path(".claude/settings.json")))
		assert.Equal(t, filepath.Join(env.library, "sdd-skills/skills/clarify"), linkTarget(t, env.path(".claude/skills/clarify")))
		assert.Len(t, containing(report.Notes, "will not run in Claude Code", "cannot be read"), 1)
		snapshot, err := env.reloaded(t).withAutomaticActions().useCase.Snapshot(context.Background())
		require.NoError(t, err)
		assert.Equal(t, []AutomaticActionStatusDto{{Assistant: provider.Claude, State: AutomaticActionsWillNotRun,
			Reason: provider.ErrSettingsUnreadable.Error()}}, snapshot.Plugins[0].AutomaticActions, "the overview says so too")
	})
	t.Run("a settings file that cannot be written undoes the whole change", func(t *testing.T) {
		env := newEnvironment(t, RegistryRecord{}).withAutomaticActions()
		root := sddPluginWithHooks(t, env, reviewHooks)
		writeTree(t, env.home, map[string]string{".claude/settings.json": "{}"})
		require.NoError(t, os.Chmod(env.path(".claude/settings.json"), 0o444))
		t.Cleanup(func() { _ = os.Chmod(env.path(".claude/settings.json"), 0o644) })

		_, err := env.useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{sddAdmission(root, "clarify", provider.Claude)}})

		assert.ErrorIs(t, err, ErrChangeFailed)
		assert.False(t, exists(env.path(".claude/skills/clarify")), "the skill's connection is undone")
		assert.False(t, exists(filepath.Join(env.library, "sdd-skills")), "the plugin folder is undone")
		assert.Equal(t, "{}", readFile(t, env.path(".claude/settings.json")))
	})
}

func TestLibraryUseCase_CodexAutomaticActions(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{}).withAutomaticActions()
	root := sddPluginWithHooks(t, env, reviewHooks)

	report := admitSdd(t, env, root, "clarify", provider.Codex)

	content := readFile(t, env.path(".codex/hooks.json"))
	assert.Contains(t, content, `"matcher": "apply_patch"`)
	assert.Contains(t, content, "'"+relayProgram+"' relay codex")
	assert.Len(t, containing(report.Notes, "only after you trust them in Codex"), 1)

	upstream := env.path("download", "sdd-v2")
	writeTree(t, upstream, map[string]string{"hooks/hooks.json": strings.ReplaceAll(reviewHooks, "review.py", "review2.py"),
		"skills/clarify/SKILL.md": skillDocumentNamed("clarify")})
	report, err := env.reloaded(t).withAutomaticActions().useCase.ReplacePluginFolder(context.Background(), keepingClarify(upstream))
	require.NoError(t, err)
	assert.Len(t, containing(report.Notes, "only after you trust them in Codex"), 1)
	assert.Contains(t, readFile(t, env.path(".codex/hooks.json")), "review2.py")
}

func TestLibraryUseCase_AnAssistantRunningThePluginItselfIsNotSetUpAgain(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{}).withAutomaticActions()
	root := sddPluginWithHooks(t, env, reviewHooks)
	writeTree(t, root, map[string]string{".claude-plugin/plugin.json": `{"name":"sdd-skills"}`})
	installed := env.path(".claude/plugins/installed_plugins.json")
	writeTree(t, env.home, map[string]string{".claude/plugins/installed_plugins.json": `{"version":2,"plugins":{"sdd-skills@sdd":[{"scope":"user"}]}}`})

	report := admitSdd(t, env, root, "clarify", provider.Claude, provider.Antigravity)

	assert.False(t, exists(env.path(".claude/settings.json")))
	assert.Len(t, containing(report.Notes, "Claude Code already runs sdd-skills itself"), 1)
	assert.Contains(t, antigravityHooks(t, env), "skillmgr:sdd-skills")

	require.NoError(t, os.Remove(installed))
	report, err := env.reloaded(t).withAutomaticActions().useCase.Repair(context.Background(), RepairRequest{})
	require.NoError(t, err)
	assert.Len(t, containing(report.Changes, "turn on in Claude Code"), 1)
	assert.Equal(t, []claudeHandlerVo{env.reviewHandler("review.py")}, claudeHandlers(t, env.path(".claude/settings.json")))
}

func TestLibraryUseCase_PluginsTakenInBeforeAreSetUpOnRepair(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{})
	root := sddPluginWithHooks(t, env, reviewHooks)
	admitSdd(t, env, root, "clarify", provider.Claude)
	require.False(t, exists(env.path(".claude/settings.json")), "taken in before the library set automatic actions up")

	env = env.reloaded(t).withAutomaticActions()
	snapshot, err := env.useCase.Snapshot(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []AutomaticActionStatusDto{{Assistant: provider.Claude, State: AutomaticActionsNotSetUp}}, snapshot.Plugins[0].AutomaticActions)
	assert.False(t, exists(env.path(".claude/settings.json")), "looking changes nothing")

	report, err := env.useCase.Repair(context.Background(), RepairRequest{})
	require.NoError(t, err)
	assert.Len(t, containing(report.Changes, "turn on in Claude Code"), 1)
	assert.NotContains(t, report.Notes, "Everything is in order")
	assert.Equal(t, []claudeHandlerVo{env.reviewHandler("review.py")}, claudeHandlers(t, env.path(".claude/settings.json")))

	snapshot, err = env.reloaded(t).withAutomaticActions().useCase.Snapshot(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []AutomaticActionStatusDto{{Assistant: provider.Claude, State: AutomaticActionsOn}}, snapshot.Plugins[0].AutomaticActions)
	report, err = env.reloaded(t).withAutomaticActions().useCase.Repair(context.Background(), RepairRequest{})
	require.NoError(t, err)
	assert.Contains(t, report.Notes, "Everything is in order")
}

func TestLibraryUseCase_OnlyTheLibrarysOwnAutomaticActions(t *testing.T) {
	own := `{"model":"opus","hooks":{"PostToolUse":[{"matcher":"Write","hooks":[{"type":"command","command":"echo mine"}]}]}}`

	t.Run("the developer's own automatic action is untouched", func(t *testing.T) {
		env := newEnvironment(t, RegistryRecord{}).withAutomaticActions()
		root := sddPluginWithHooks(t, env, reviewHooks)
		writeTree(t, env.home, map[string]string{".claude/settings.json": own, "work/project/.claude/settings.json": "{}"})
		admitSdd(t, env, root, "clarify", provider.Claude)
		assert.Equal(t, []claudeHandlerVo{{Matcher: "Write", Command: "echo mine"}, env.reviewHandler("review.py")},
			claudeHandlers(t, env.path(".claude/settings.json")))
		assert.Equal(t, "{}", readFile(t, env.path("work/project/.claude/settings.json")), "project settings are never changed")

		_, err := env.reloaded(t).withAutomaticActions().useCase.Disconnect(context.Background(),
			DisconnectionRequest{Skill: "clarify", Assistants: []provider.Assistant{provider.Claude}})
		require.NoError(t, err)
		assert.JSONEq(t, own, readFile(t, env.path(".claude/settings.json")))
	})
	t.Run("repair restores a deleted automatic action", func(t *testing.T) {
		env := newEnvironment(t, RegistryRecord{}).withAutomaticActions()
		root := sddPluginWithHooks(t, env, reviewHooks)
		admitSdd(t, env, root, "clarify", provider.Claude)
		writeTree(t, env.home, map[string]string{".claude/settings.json": "{}"})

		report, err := env.reloaded(t).withAutomaticActions().useCase.Repair(context.Background(), RepairRequest{})

		require.NoError(t, err)
		assert.Len(t, containing(report.Changes, "restore the automatic actions of sdd-skills in Claude Code"), 1)
		assert.Equal(t, []claudeHandlerVo{env.reviewHandler("review.py")}, claudeHandlers(t, env.path(".claude/settings.json")))
	})
	t.Run("repair removes a leftover automatic action", func(t *testing.T) {
		env := newEnvironment(t, RegistryRecord{}).withAutomaticActions()
		leftover := `{"hooks":{"PostToolUse":[{"matcher":"Write","hooks":[{"type":"command","command":"echo mine"}]},` +
			`{"hooks":[{"type":"command","command":"CLAUDE_PLUGIN_ROOT='` + env.library + `/old-plugin' run"}]}]}}`
		writeTree(t, env.home, map[string]string{".claude/settings.json": leftover})

		report, err := env.useCase.Repair(context.Background(), RepairRequest{})

		require.NoError(t, err)
		assert.Len(t, containing(report.Changes, "remove leftover automatic actions of old-plugin from Claude Code"), 1)
		assert.Equal(t, []claudeHandlerVo{{Matcher: "Write", Command: "echo mine"}}, claudeHandlers(t, env.path(".claude/settings.json")))
	})
}

func TestLibraryUseCase_AntigravityAutomaticActionsRunThroughTheRelay(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{}).withAutomaticActions()
	root := sddPluginWithHooks(t, env, reviewHooks)

	admitSdd(t, env, root, "clarify", provider.Antigravity)

	hook := antigravityHooks(t, env)["skillmgr:sdd-skills"]
	var groups []struct {
		Matcher string `json:"matcher"`
		Hooks   []struct {
			Command string `json:"command"`
		} `json:"hooks"`
	}
	require.NoError(t, json.Unmarshal(hook["PostToolUse"], &groups))
	require.Len(t, groups, 1)
	assert.Equal(t, "write_to_file|edit_file", groups[0].Matcher)
	assert.True(t, strings.HasPrefix(groups[0].Hooks[0].Command, "'"+relayProgram+"' relay antigravity --moment PostToolUse"))
	var delivery []struct {
		Command string `json:"command"`
	}
	require.NoError(t, json.Unmarshal(hook["PreInvocation"], &delivery))
	assert.Equal(t, "'"+relayProgram+"' relay antigravity --deliver", delivery[0].Command)
}

func TestLibraryUseCase_AutomaticActionsWhereNothingCanBeRead(t *testing.T) {
	t.Run("settings that are a folder", func(t *testing.T) {
		env := newEnvironment(t, RegistryRecord{}).withAutomaticActions()
		root := sddPluginWithHooks(t, env, reviewHooks)
		require.NoError(t, os.MkdirAll(env.path(".claude/settings.json"), 0o755))
		report := admitSdd(t, env, root, "clarify", provider.Claude)
		assert.Len(t, containing(report.Notes, "will not run in Claude Code", "cannot be read"), 1)
		other := env.path("download", "other")
		writeTree(t, other, map[string]string{"skills/tool/SKILL.md": skillDocumentNamed("tool"), "hooks/hooks.json": reviewHooks})
		report, err := env.reloaded(t).withAutomaticActions().useCase.Admit(context.Background(), AdmitRequest{Skills: []AdmissionVo{{
			Name: "tool", Source: filepath.Join(other, "skills/tool"), Placement: PlacementCopy,
			Origin: OriginVo{Type: OriginRepository, Repository: "other"},
			Plugin: &PluginPlacementVo{Folder: "other", Source: "other", Root: other, Place: "skills/tool", SkillFolders: []string{"skills/tool"}},
		}}})
		require.NoError(t, err)
		assert.Len(t, containing(report.Notes, "cannot be read"), 1, "only the plugin given to Claude Code is reported")
	})
	t.Run("a plugin whose automatic actions cannot be read has none", func(t *testing.T) {
		env := newEnvironment(t, RegistryRecord{}).withAutomaticActions()
		root := sddPluginWithHooks(t, env, "{oops")
		writeTree(t, root, map[string]string{".claude-plugin/plugin.json": `{}`})
		report := admitSdd(t, env, root, "clarify", provider.Claude)
		assert.Empty(t, containing(report.Changes, "automatic actions"))
		assert.False(t, exists(env.path(".claude/settings.json")))
	})
	t.Run("a form that cannot apply the actions", func(t *testing.T) {
		env := newEnvironment(t, RegistryRecord{})
		root := sddPluginWithHooks(t, env, reviewHooks)
		form := new(MockAutomaticActionForm)
		form.On("Assistant").Return(provider.Claude)
		form.On("Settings").Return(env.path(".claude/settings.json"))
		form.On("Plugins", mock.Anything).Return([]string{}, nil)
		form.On("RunsPlugin", "sdd-skills").Return(false)
		form.On("Apply", mock.Anything, mock.Anything, mock.Anything).Return(provider.AppliedActionsVo{}, provider.ErrSettingsUnreadable)
		env.useCase = NewLibraryUseCase(env.registry, env.catalog, env.library, form)

		report := admitSdd(t, env, root, "clarify", provider.Claude)

		assert.Len(t, containing(report.Notes, "will not run in Claude Code"), 1)
		assert.False(t, exists(env.path(".claude/settings.json")))
	})
}

func TestLibraryDomain_RecordAutomaticActionsOfAnUnknownFolder(t *testing.T) {
	library := RegistryRecord{}.ToDomain(t.TempDir())

	library.RecordAutomaticActions("nothing", provider.Claude, "sha256:x")

	assert.Empty(t, library.PluginNames())
}

func TestLibraryUseCase_AutomaticActionsKeepTheDevelopersSettingsAsWritten(t *testing.T) {
	env := newEnvironment(t, RegistryRecord{}).withAutomaticActions()
	root := sddPluginWithHooks(t, env, reviewHooks)
	developer := "{\n    \"permissions\": {\"allow\": [\"Bash(make check && make test)\"]},\n    \"model\": \"opus\"\n}\n"
	writeTree(t, env.home, map[string]string{".claude/settings.json": developer})
	settings := env.path(".claude/settings.json")
	require.NoError(t, os.Chmod(settings, 0o600))

	admitSdd(t, env, root, "clarify", provider.Claude)
	given := readFile(t, settings)
	_, err := env.reloaded(t).withAutomaticActions().useCase.Disconnect(context.Background(),
		DisconnectionRequest{Skill: "clarify", Assistants: []provider.Assistant{provider.Claude}})
	require.NoError(t, err)

	assert.True(t, strings.HasPrefix(given, "{\n    \"permissions\": {\"allow\": [\"Bash(make check && make test)\"]},\n    \"model\": \"opus\",\n    \"hooks\": {"),
		"the developer's members keep their order, spacing and characters; the hooks follow them")
	assert.Contains(t, given, "scripts/review.py")
	assert.Equal(t, developer, readFile(t, settings), "taking the plugin away gives the file back as it was written")
	info, err := os.Stat(settings)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}
