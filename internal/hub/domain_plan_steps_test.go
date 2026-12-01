package hub

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func readOnly(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.Chmod(path, 0o555))
	t.Cleanup(func() { _ = os.Chmod(path, 0o755) })
}

type recordingStep struct {
	name     string
	applyErr error
	undoErr  error
	log      *[]string
}

func (step recordingStep) apply() error {
	*step.log = append(*step.log, "apply "+step.name)
	return step.applyErr
}

func (step recordingStep) undo() error {
	*step.log = append(*step.log, "undo "+step.name)
	return step.undoErr
}

func (step recordingStep) describe() string { return step.name }

func (step recordingStep) journal() JournalStepRecord {
	return JournalStepRecord{Kind: "copy", To: step.name, Existed: true}
}

func TestChangePlanDomain_ExecuteUndoesInReverseOrder(t *testing.T) {
	log := []string{}
	plan := &ChangePlanDomain{}
	plan.Add(recordingStep{name: "first", log: &log})
	plan.Add(recordingStep{name: "second", undoErr: errors.New("stuck"), log: &log})
	plan.Add(recordingStep{name: "third", applyErr: errors.New("boom"), log: &log})
	plan.Add(recordingStep{name: "never", log: &log})

	err := plan.Execute(nil)

	assert.ErrorIs(t, err, ErrChangeFailed)
	assert.ErrorContains(t, err, `"third": boom`)
	assert.ErrorContains(t, err, `undo "second": stuck`)
	assert.Equal(t, []string{"apply first", "apply second", "apply third", "undo second", "undo first"}, log)
	assert.Equal(t, []string{"first", "second", "third", "never"}, plan.Describe())
	assert.False(t, plan.Empty())
}

func TestMoveTreeStep(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"from/SKILL.md": "x", "taken/SKILL.md": "y", "file": "f"})
	from, to := filepath.Join(root, "from"), filepath.Join(root, "library", "to")

	assert.ErrorIs(t, moveTreeStep{from: from, to: filepath.Join(root, "taken")}.apply(), ErrPathExists)
	assert.Error(t, moveTreeStep{from: from, to: filepath.Join(root, "file", "x")}.apply())
	assert.Error(t, moveTreeStep{from: filepath.Join(root, "missing"), to: to}.apply())
	step := moveTreeStep{from: from, to: to}
	require.NoError(t, step.apply())
	assert.Equal(t, "x", readFile(t, filepath.Join(to, "SKILL.md")))
	require.NoError(t, step.undo())
	assert.Equal(t, "x", readFile(t, filepath.Join(from, "SKILL.md")))
	assert.False(t, exists(to))
}

func TestMoveTreeStep_AcrossFilesystems(t *testing.T) {
	crossDevice := func(string, string) error { return &os.LinkError{Op: "rename", Err: syscall.EXDEV} }
	root := t.TempDir()
	writeTree(t, root, map[string]string{"from/SKILL.md": "x", "from/.git/HEAD": "ref", "locked/inner/SKILL.md": "y"})
	require.NoError(t, os.Symlink("SKILL.md", filepath.Join(root, "from", "alias")))
	from, to := filepath.Join(root, "from"), filepath.Join(root, "to")

	require.NoError(t, moveTreeStep{from: from, to: to, rename: crossDevice}.apply())
	assert.Equal(t, "x", readFile(t, filepath.Join(to, "SKILL.md")))
	assert.Equal(t, "SKILL.md", linkTarget(t, filepath.Join(to, "alias")))
	assert.Equal(t, "ref", readFile(t, filepath.Join(to, ".git/HEAD")), "a move keeps version-control data")
	assert.False(t, exists(from))

	lockedParent := filepath.Join(root, "locked")
	readOnly(t, lockedParent)
	err := moveTreeStep{from: filepath.Join(lockedParent, "inner"), to: filepath.Join(root, "moved"), rename: crossDevice}.apply()
	assert.Error(t, err, "an original that cannot be set aside is not moved")
	assert.False(t, exists(filepath.Join(root, "moved")), "the copy is taken back")
	assert.Equal(t, "y", readFile(t, filepath.Join(lockedParent, "inner", "SKILL.md")), "the original is whole")

	writeTree(t, root, map[string]string{"stuck/SKILL.md": "z", "stuck/scripts/run.sh": "echo"})
	readOnly(t, filepath.Join(root, "stuck", "scripts"))
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(root, ".stuck.skillmgr-moved", "scripts"), 0o755) })
	require.NoError(t, moveTreeStep{from: filepath.Join(root, "stuck"), to: filepath.Join(root, "unstuck"), rename: crossDevice}.apply(),
		"an original that cannot be fully deleted once set aside does not undo a verified move")
	assert.False(t, exists(filepath.Join(root, "stuck")))
	assert.Equal(t, "z", readFile(t, filepath.Join(root, "unstuck", "SKILL.md")))
	assert.Equal(t, "echo", readFile(t, filepath.Join(root, "unstuck", "scripts/run.sh")))

	assert.Error(t, moveTreeStep{from: filepath.Join(root, "missing"), to: filepath.Join(root, "x"), rename: crossDevice}.apply())
	assert.False(t, exists(filepath.Join(root, "x")))

	writeTree(t, root, map[string]string{"original/SKILL.md": "x"})
	corruptCopy := func(_, to string) error {
		writeTree(t, to, map[string]string{"SKILL.md": "corrupted"})
		return nil
	}
	err = moveTreeStep{from: filepath.Join(root, "original"), to: filepath.Join(root, "y"), rename: crossDevice, copy: corruptCopy}.apply()
	assert.ErrorIs(t, err, ErrChangeFailed)
	assert.False(t, exists(filepath.Join(root, "y")))
	assert.Equal(t, "x", readFile(t, filepath.Join(root, "original/SKILL.md")))
}

func TestVerifySameContent(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"a/SKILL.md": "x", "b/SKILL.md": "y"})

	assert.NoError(t, verifySameContent(filepath.Join(root, "a"), filepath.Join(root, "a")))
	assert.ErrorIs(t, verifySameContent(filepath.Join(root, "a"), filepath.Join(root, "b")), ErrChangeFailed)
	assert.Error(t, verifySameContent(filepath.Join(root, "missing"), filepath.Join(root, "a")))
	assert.Error(t, verifySameContent(filepath.Join(root, "a"), filepath.Join(root, "missing")))
}

func TestCopyTreeStep(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"from/SKILL.md": "x", "taken/x": "x", "bad/SKILL.md": "x", "lockedparent/to/SKILL.md": "x"})
	require.NoError(t, os.Chmod(filepath.Join(root, "bad", "SKILL.md"), 0o000))
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(root, "bad", "SKILL.md"), 0o644) })

	assert.ErrorIs(t, copyTreeStep{from: filepath.Join(root, "from"), to: filepath.Join(root, "taken")}.apply(), ErrPathExists)
	assert.Error(t, copyTreeStep{from: filepath.Join(root, "bad"), to: filepath.Join(root, "copy")}.apply())
	assert.False(t, exists(filepath.Join(root, "copy")))
	step := copyTreeStep{from: filepath.Join(root, "from"), to: filepath.Join(root, "copy")}
	require.NoError(t, step.apply())
	require.NoError(t, step.undo())
	assert.False(t, exists(filepath.Join(root, "copy")))

	readOnly(t, filepath.Join(root, "lockedparent"))
	assert.Error(t, copyTreeStep{to: filepath.Join(root, "lockedparent", "to")}.undo())
}

func TestCopyTree_UnreadableFolder(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"from/locked/SKILL.md": "x"})
	require.NoError(t, os.Chmod(filepath.Join(root, "from", "locked"), 0o000))
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(root, "from", "locked"), 0o755) })

	assert.Error(t, copyTree(filepath.Join(root, "from"), filepath.Join(root, "to"), false, nil))
}

func TestWriteFileStep(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"existing/SKILL.md": "old", "taken/x": "x", "file": "f", "adir/x": "x"})

	assert.ErrorIs(t, newWriteFileStep(filepath.Join(root, "taken/SKILL.md"), nil, filepath.Join(root, "taken"), "").apply(), ErrPathExists)
	assert.Error(t, newWriteFileStep(filepath.Join(root, "file/x/SKILL.md"), nil, filepath.Join(root, "file/x"), "").apply())
	assert.Error(t, newWriteFileStep(filepath.Join(root, "adir"), []byte("x"), "", "").apply())
	assert.Error(t, newWriteFileStep(filepath.Join(root, "nowhere/SKILL.md"), []byte("x"), "", "").apply())

	created := newWriteFileStep(filepath.Join(root, "new/SKILL.md"), []byte("new"), filepath.Join(root, "new"), "")
	require.NoError(t, created.apply())
	assert.Equal(t, "new", readFile(t, filepath.Join(root, "new/SKILL.md")))
	require.NoError(t, created.undo())
	assert.False(t, exists(filepath.Join(root, "new")))

	overwritten := newWriteFileStep(filepath.Join(root, "existing/SKILL.md"), []byte("new"), "", "")
	require.NoError(t, overwritten.apply())
	require.NoError(t, overwritten.undo())
	assert.Equal(t, "old", readFile(t, filepath.Join(root, "existing/SKILL.md")))

	fresh := newWriteFileStep(filepath.Join(root, "existing/NEW.md"), []byte("new"), "", "")
	require.NoError(t, fresh.apply())
	require.NoError(t, fresh.undo())
	assert.False(t, exists(filepath.Join(root, "existing/NEW.md")))

	require.NoError(t, overwritten.apply())
	readOnly(t, filepath.Join(root, "existing"))
	require.NoError(t, os.Chmod(filepath.Join(root, "existing/SKILL.md"), 0o444))
	assert.Error(t, overwritten.undo())
}

func TestSymlinkSteps(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"target/SKILL.md": "x", "plain/x": "x", "locked/x": "x"})
	path := filepath.Join(root, "links/clarify")

	create := createSymlinkStep{path: path, target: filepath.Join(root, "target")}
	require.NoError(t, create.apply())
	assert.Error(t, create.apply())
	assert.Error(t, createSymlinkStep{path: filepath.Join(root, "plain/x/y"), target: "t"}.apply())

	remove := newRemoveSymlinkStep(path, "")
	require.NoError(t, remove.apply())
	assert.Error(t, create.undo())
	require.NoError(t, remove.undo())
	assert.Equal(t, filepath.Join(root, "target"), linkTarget(t, path))
	assert.Error(t, remove.undo())
	assert.Error(t, newRemoveSymlinkStep(filepath.Join(root, "plain"), "").apply())

	lockedLink := filepath.Join(root, "locked/link")
	require.NoError(t, os.Symlink("t", lockedLink))
	readOnly(t, filepath.Join(root, "locked"))
	assert.Error(t, newRemoveSymlinkStep(lockedLink, "").apply())
}

func TestRemoveTreeStep(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"skill/SKILL.md": "x", "file": "f"})
	step := removeTreeStep{path: filepath.Join(root, "skill"), trash: filepath.Join(root, "trash/skill")}

	assert.Error(t, removeTreeStep{path: filepath.Join(root, "skill"), trash: filepath.Join(root, "file/x/y")}.apply())
	assert.Error(t, removeTreeStep{path: filepath.Join(root, "missing"), trash: filepath.Join(root, "trash/missing")}.apply())
	require.NoError(t, step.apply())
	assert.False(t, exists(filepath.Join(root, "skill")))
	require.NoError(t, step.undo())
	assert.Equal(t, "x", readFile(t, filepath.Join(root, "skill/SKILL.md")))
	assert.Error(t, step.undo())
	require.NoError(t, step.apply())
	step.finalize()
	assert.False(t, exists(filepath.Join(root, "trash/skill")))
}

func TestSaveRegistryStep(t *testing.T) {
	root := t.TempDir()
	library := RegistryRecord{Skills: map[string]SkillRecord{"gone": {Kind: "owned"}}}.ToDomain(root)
	registry := new(MockRegistryRepository)
	registry.On("Save", mock.Anything, RegistryRecord{}).Return(errors.New("disk full")).Once()
	registry.On("Save", mock.Anything, RegistryRecord{Version: 1}).Return(nil).Once()
	step := saveRegistryStep{ctx: context.Background(), repository: registry, library: library, hashSkills: []string{"gone"}}

	assert.Error(t, step.apply())
	assert.ErrorContains(t, step.undo(), "restore registry")
	assert.NoError(t, saveRegistryStep{ctx: context.Background(), repository: registry, previous: RegistryRecord{Version: 1}}.undo())
	assert.Equal(t, "", step.describe())
}

func TestRemoveAll(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"locked/inner/x": "x"})
	readOnly(t, filepath.Join(root, "locked"))

	assert.Error(t, removeAll(filepath.Join(root, "locked", "inner")))
}

func TestWriteFileStep_ReplacesALinkInsteadOfWritingThroughIt(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"dotfiles/notes.md": "---\ndescription: Notes\n---\n", "library/my-notes/x": "x"})
	path := filepath.Join(root, "library/my-notes/SKILL.md")
	require.NoError(t, os.Symlink(filepath.Join(root, "dotfiles/notes.md"), path))
	step := newWriteFileStep(path, []byte("---\nname: my-notes\ndescription: Notes\n---\n"), "", "")

	require.NoError(t, step.apply())
	writtenIsLink := linkTargetOrEmpty(path)
	written := readFile(t, path)
	require.NoError(t, step.undo())

	assert.Empty(t, writtenIsLink)
	assert.Equal(t, "---\nname: my-notes\ndescription: Notes\n---\n", written)
	assert.Equal(t, "---\ndescription: Notes\n---\n", readFile(t, filepath.Join(root, "dotfiles/notes.md")))
	assert.Equal(t, filepath.Join(root, "dotfiles/notes.md"), linkTarget(t, path))

	lockedLink := filepath.Join(root, "locked/SKILL.md")
	require.NoError(t, os.MkdirAll(filepath.Dir(lockedLink), 0o755))
	require.NoError(t, os.Symlink("elsewhere", lockedLink))
	readOnly(t, filepath.Dir(lockedLink))
	assert.ErrorContains(t, newWriteFileStep(lockedLink, []byte("x"), "", "").apply(), "replace link")
}

func TestWriteFileStep_UndoOfAReplacedLinkFails(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"target.md": "t", "dir/x": "x"})
	path := filepath.Join(root, "dir/SKILL.md")
	require.NoError(t, os.Symlink(filepath.Join(root, "target.md"), path))
	step := newWriteFileStep(path, []byte("new"), "", "")
	require.NoError(t, step.apply())
	readOnly(t, filepath.Join(root, "dir"))

	assert.Error(t, step.undo())
}

func linkTargetOrEmpty(path string) string {
	target, _ := os.Readlink(path)
	return target
}

func TestCopyTreeStep_LeavesVersionControlDataBehind(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"from/SKILL.md": "x", "from/.git/HEAD": "ref"})

	require.NoError(t, copyTreeStep{from: filepath.Join(root, "from"), to: filepath.Join(root, "to")}.apply())

	assert.False(t, exists(filepath.Join(root, "to/.git")))
}

func TestSaveRegistryStep_APluginFolderThatIsGone(t *testing.T) {
	library := RegistryRecord{Plugins: map[string]PluginRecord{"gone": {Source: "s"}}}.ToDomain(t.TempDir())

	err := saveRegistryStep{ctx: context.Background(), repository: new(MockRegistryRepository), library: library, hashPlugins: []string{"gone"}}.apply()

	assert.Error(t, err)
}
