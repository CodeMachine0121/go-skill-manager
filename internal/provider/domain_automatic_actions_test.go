package provider

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const reviewHooks = `{"description":"x","hooks":{"PostToolUse":[{"matcher":"Write|Edit","hooks":[` +
	`{"type":"command","command":"python3 \"${CLAUDE_PLUGIN_ROOT}/review.py\"","timeout":120},{"type":"prompt","command":"skip"}]}],` +
	`"SessionStart":[{"hooks":[{"type":"command","command":"$CLAUDE_PLUGIN_ROOT/start.sh"}]}]}}`

func TestNewAutomaticActionsDomain(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected []AutomaticActionVo
		err      error
	}{
		{name: "no file means no automatic actions", content: "  ", expected: []AutomaticActionVo{}},
		{name: "command handlers in moment order", content: reviewHooks, expected: []AutomaticActionVo{
			{Moment: MomentPostToolUse, Tools: "Write|Edit", Command: `python3 "${CLAUDE_PLUGIN_ROOT}/review.py"`, Timeout: 120},
			{Moment: MomentSessionStart, Command: "$CLAUDE_PLUGIN_ROOT/start.sh"},
		}},
		{name: "an unreadable file", content: "{oops", err: ErrAutomaticActionsUnreadable},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			actions, err := NewAutomaticActionsDomain([]byte(test.content))
			if test.err != nil {
				assert.ErrorIs(t, err, test.err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.expected, actions.Actions())
		})
	}
}

func TestAutomaticActionVo_Describe(t *testing.T) {
	assert.Equal(t, "after a tool runs (Write|Edit), run x", AutomaticActionVo{Moment: MomentPostToolUse, Tools: "Write|Edit", Command: "x"}.Describe())
	assert.Equal(t, "when a session starts, run y", AutomaticActionVo{Moment: MomentSessionStart, Tools: "*", Command: "y"}.Describe())
	assert.Equal(t, "at Elsewhere, run z", AutomaticActionVo{Moment: "Elsewhere", Command: "z"}.Describe())
}

func reviewActions(t *testing.T) []AutomaticActionVo {
	t.Helper()
	actions, err := NewAutomaticActionsDomain([]byte(reviewHooks))
	require.NoError(t, err)
	return actions.Actions()
}

func TestClaudeAutomaticActionForm(t *testing.T) {
	home := t.TempDir()
	form := NewClaudeAutomaticActionForm(home, "/lib")
	plugin := PluginLocationVo{Name: "sdd", Path: "/lib/sdd"}
	own := `{"model":"opus","hooks":{"PostToolUse":[{"matcher":"Write","hooks":[{"type":"command","command":"echo mine"}]}]}}`

	assert.Equal(t, Claude, form.Assistant())
	assert.Equal(t, filepath.Join(home, ".claude", "settings.json"), form.Settings())

	turnedOn, err := form.Apply([]byte(own), plugin, reviewActions(t))
	require.NoError(t, err)
	assert.True(t, turnedOn.Changed())
	assert.Empty(t, turnedOn.CurrentFingerprint)
	assert.False(t, turnedOn.TrustReminder)
	var settings struct {
		Model string `json:"model"`
		Hooks map[string][]struct {
			Matcher string `json:"matcher"`
			Hooks   []struct {
				Command string `json:"command"`
				Timeout int    `json:"timeout"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	require.NoError(t, json.Unmarshal(turnedOn.Settings, &settings))
	assert.Equal(t, "opus", settings.Model)
	require.Len(t, settings.Hooks["PostToolUse"], 2)
	assert.Equal(t, "echo mine", settings.Hooks["PostToolUse"][0].Hooks[0].Command)
	assert.Equal(t, `CLAUDE_PLUGIN_ROOT='/lib/sdd' python3 "/lib/sdd/review.py"`, settings.Hooks["PostToolUse"][1].Hooks[0].Command)
	assert.Equal(t, 120, settings.Hooks["PostToolUse"][1].Hooks[0].Timeout)
	assert.Equal(t, `CLAUDE_PLUGIN_ROOT='/lib/sdd' /lib/sdd/start.sh`, settings.Hooks["SessionStart"][0].Hooks[0].Command)

	again, err := form.Apply(turnedOn.Settings, plugin, reviewActions(t))
	require.NoError(t, err)
	assert.False(t, again.Changed(), "applying the same actions again changes nothing")

	folders, err := form.Plugins(turnedOn.Settings)
	require.NoError(t, err)
	assert.Equal(t, []string{"sdd"}, folders)

	turnedOff, err := form.Apply(turnedOn.Settings, plugin, nil)
	require.NoError(t, err)
	assert.True(t, turnedOff.Changed())
	assert.Empty(t, turnedOff.DesiredFingerprint)
	assert.JSONEq(t, own, string(turnedOff.Settings))

	_, err = form.Apply([]byte("{not json"), plugin, nil)
	assert.ErrorIs(t, err, ErrSettingsUnreadable)
	_, err = form.Plugins([]byte(`{"hooks": 3}`))
	assert.ErrorIs(t, err, ErrSettingsUnreadable)
}

func TestClaudeAutomaticActionForm_RunsPlugin(t *testing.T) {
	home := t.TempDir()
	form := NewClaudeAutomaticActionForm(home, "/lib")
	assert.False(t, form.RunsPlugin("sdd"), "no install records")
	writeTree(t, home, map[string]string{".claude/plugins/installed_plugins.json": `{"plugins":{"sdd@market":[{"scope":"project"}],"other@m":[{"scope":"user"}]}}`})
	assert.False(t, form.RunsPlugin("sdd"), "installed for a project only")
	writeTree(t, home, map[string]string{".claude/plugins/installed_plugins.json": `{"plugins":{"sdd@market":[{"scope":"user"}]}}`})
	assert.True(t, form.RunsPlugin("sdd"))
	writeTree(t, home, map[string]string{".claude/plugins/installed_plugins.json": `nope`})
	assert.False(t, form.RunsPlugin("sdd"))
}

func TestCodexAutomaticActionForm(t *testing.T) {
	home := t.TempDir()
	form := NewCodexAutomaticActionForm(home, "/lib", "/bin/skillmgr")
	plugin := PluginLocationVo{Name: "sdd", Path: "/lib/sdd"}
	actions := append(reviewActions(t),
		AutomaticActionVo{Moment: MomentNotification, Command: "notify"},
		AutomaticActionVo{Moment: MomentPreToolUse, Tools: "WebFetch", Command: "fetch"})

	applied, err := form.Apply(nil, plugin, actions)

	require.NoError(t, err)
	assert.Equal(t, Codex, form.Assistant())
	assert.Equal(t, filepath.Join(home, ".codex", "hooks.json"), form.Settings())
	assert.True(t, applied.TrustReminder)
	assert.Equal(t, []NotRunnableVo{
		{Action: actions[2], Reason: "no such moment"},
		{Action: actions[3], Reason: "no such tool: WebFetch"},
	}, applied.NotRunnable)
	content := string(applied.Settings)
	assert.Contains(t, content, `"matcher": "apply_patch"`)
	assert.Contains(t, content, `CLAUDE_PLUGIN_ROOT='/lib/sdd' '/bin/skillmgr' relay codex --moment PostToolUse --tools 'Write|Edit' --plugin-root '/lib/sdd' -- 'python3 \"/lib/sdd/review.py\"'`)
	assert.Contains(t, content, `CLAUDE_PLUGIN_ROOT='/lib/sdd' /lib/sdd/start.sh`, "non-tool moments run directly")

	again, err := form.Apply(applied.Settings, plugin, actions)
	require.NoError(t, err)
	assert.False(t, again.TrustReminder, "nothing new to trust")
	folders, err := form.Plugins(applied.Settings)
	require.NoError(t, err)
	assert.Equal(t, []string{"sdd"}, folders)

	assert.False(t, form.RunsPlugin("sdd"))
	writeTree(t, home, map[string]string{".codex/plugins/cache/market/sdd/1.0/plugin.json": "{}"})
	assert.True(t, form.RunsPlugin("sdd"))
	_, err = form.Apply([]byte("[]"), plugin, nil)
	assert.ErrorIs(t, err, ErrSettingsUnreadable)
	_, err = form.Plugins([]byte("[]"))
	assert.ErrorIs(t, err, ErrSettingsUnreadable)
}

func TestAntigravityAutomaticActionForm(t *testing.T) {
	home := t.TempDir()
	form := NewAntigravityAutomaticActionForm(home, "/bin/skillmgr")
	plugin := PluginLocationVo{Name: "sdd", Path: "/lib/sdd"}
	everyTool := AutomaticActionVo{Moment: MomentPreToolUse, Command: "gate"}
	unknownTool := AutomaticActionVo{Moment: MomentPostToolUse, Tools: "WebFetch", Command: "fetch"}
	prompt := AutomaticActionVo{Moment: MomentUserPromptSubmit, Command: "remind"}
	actions := append(reviewActions(t), AutomaticActionVo{Moment: MomentNotification, Command: "notify"}, everyTool, unknownTool, prompt)
	other := `{"lint":{"PostToolUse":[{"matcher":"run_command","hooks":[{"command":"lint"}]}]}}`

	applied, err := form.Apply([]byte(other), plugin, actions)

	require.NoError(t, err)
	assert.Equal(t, Antigravity, form.Assistant())
	assert.Equal(t, filepath.Join(home, ".gemini", "config", "hooks.json"), form.Settings())
	assert.False(t, applied.TrustReminder)
	assert.Equal(t, []NotRunnableVo{{Action: actions[2], Reason: "no such moment"}, {Action: unknownTool, Reason: "no such tool: WebFetch"}}, applied.NotRunnable)
	var file map[string]map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(applied.Settings, &file))
	assert.Contains(t, file, "lint", "the developer's named hooks stay")
	hook := file["skillmgr:sdd"]
	assert.Contains(t, string(hook["PostToolUse"]), `"matcher": "write_to_file|edit_file"`)
	assert.Contains(t, string(hook["PreToolUse"]), `"matcher": "*"`)
	assert.Contains(t, string(hook["SessionStart"]), "relay antigravity --moment SessionStart")
	assert.Contains(t, string(hook["PreInvocation"]), "relay antigravity --deliver")
	assert.Contains(t, string(hook["PreInvocation"]), "relay antigravity --moment UserPromptSubmit", "a prompt moment runs before the model is called")

	again, err := form.Apply(applied.Settings, plugin, actions)
	require.NoError(t, err)
	assert.False(t, again.Changed())
	folders, err := form.Plugins(applied.Settings)
	require.NoError(t, err)
	assert.Equal(t, []string{"sdd"}, folders)
	off, err := form.Apply(applied.Settings, plugin, nil)
	require.NoError(t, err)
	assert.JSONEq(t, other, string(off.Settings))

	assert.False(t, form.RunsPlugin("sdd"))
	writeTree(t, home, map[string]string{".gemini/config/plugins/sdd/plugin.json": "{}"})
	assert.True(t, form.RunsPlugin("sdd"))
	_, err = form.Apply([]byte("[1]"), plugin, nil)
	assert.ErrorIs(t, err, ErrSettingsUnreadable)
	_, err = form.Plugins([]byte("[1]"))
	assert.ErrorIs(t, err, ErrSettingsUnreadable)
	assert.Equal(t, "Write", AntigravityAuthorToolNames()["write_to_file"])
}

func TestClaudeAutomaticActionForm_EntryInsideADevelopersGroup(t *testing.T) {
	form := NewClaudeAutomaticActionForm(t.TempDir(), "/lib")
	mixed := `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"echo mine"},{"type":"command","command":"CLAUDE_PLUGIN_ROOT='/lib/sdd' x"}]}]}}`

	applied, err := form.Apply([]byte(mixed), PluginLocationVo{Name: "sdd", Path: "/lib/sdd"}, nil)

	require.NoError(t, err)
	assert.NotEmpty(t, applied.CurrentFingerprint)
	assert.JSONEq(t, `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"echo mine"}]}]}}`, string(applied.Settings))
}
