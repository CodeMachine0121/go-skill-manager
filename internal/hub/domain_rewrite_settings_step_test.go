package hub

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRewriteSettingsStep(t *testing.T) {
	t.Run("settings changed after planning are left as they are", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "settings.json")
		require.NoError(t, os.WriteFile(path, []byte("newer"), 0o644))
		plan := &ChangePlanDomain{}
		plan.Add(newRewriteSettingsStep(path, []byte("planned from"), true, []byte("ours"), "turn on"))

		err := plan.Execute(nil)

		assert.ErrorIs(t, err, ErrSettingsChanged)
		assert.Equal(t, "newer", readFile(t, path))
	})
	t.Run("a settings file and folder it created are removed on undo", func(t *testing.T) {
		folder := filepath.Join(t.TempDir(), ".codex")
		path := filepath.Join(folder, "hooks.json")
		step := newRewriteSettingsStep(path, nil, false, []byte("ours"), "turn on")
		require.NoError(t, step.apply())
		assert.Equal(t, "ours", readFile(t, path))
		require.NoError(t, step.undo())
		assert.False(t, exists(folder))
	})
	t.Run("an existing settings file is put back on undo", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "settings.json")
		require.NoError(t, os.WriteFile(path, []byte("before"), 0o644))
		step := newRewriteSettingsStep(path, []byte("before"), true, []byte("ours"), "turn on")
		require.NoError(t, step.apply())
		require.NoError(t, step.undo())
		assert.Equal(t, "before", readFile(t, path))
		assert.Equal(t, "turn on", step.describe())
	})
	t.Run("a file planned as missing that appeared is left alone", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "settings.json")
		require.NoError(t, os.WriteFile(path, nil, 0o644))
		assert.ErrorIs(t, newRewriteSettingsStep(path, nil, false, []byte("ours"), "").apply(), ErrSettingsChanged)
	})
}
