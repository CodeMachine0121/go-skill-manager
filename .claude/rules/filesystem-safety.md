# Filesystem safety

`skillmgr` moves directories and rewrites symlinks inside the user's home directory. A bug here destroys someone's skills. These rules are not negotiable.

## Ownership

1. **Only delete or replace what the registry says we created.** Every symlink `skillmgr` creates is recorded in `managedLinks` (see `DESIGN.md` §2.2). `unlink`, `remove` and `sync` act only on entries in that list.
2. **An unmanaged item at a target path is an error, not something to overwrite.** Report it and skip.
3. **Never move a folder the developer named (`add ./folder`), a folder an assistant link points to, or a provider-installed plugin.** Those become `linked` (or copied) skills. A real folder in an assistant's skill folder is the exception: it always moves into the hub whole, `.git` and all, and a link takes its place — also when the assistant folder is in a repository such as dotfiles, which then sees the folder become a link.
4. **Never edit a `linked` skill's files.** They belong to another repository. Report incompatibilities instead.
5. **A plugin folder imported from a repository is that repository's clone, kept whole** (`.git`, history and remote included); a repository that is one skill is that skill's clone. `update` replaces the whole folder with a newer clone through one change plan, laying what the developer keeps (edited skills, edited shared files) over the new clone, so git shows it as their own change. It never replaces a clone whose `HEAD` is not the commit the registry recorded: the developer's own commits are left alone.

## Moves

- Same filesystem: `os.Rename` (atomic).
- Clones wait in `~/.skills/.skillmgr/downloads/` only while an import or update runs, and are removed when it ends; nothing is kept there. A clone becomes a plugin folder by a copy that keeps `.git` (`copyTreeStep{history: true}`); every other copy leaves version control out.
- Different filesystems: copy → verify content hash → set the source aside with one `os.Rename` → delete it. Never delete before the copy is verified, and never delete the source in place: it is either whole where it was, or the verified copy is all that matters.
- Every multi-step operation (move, then link back, then save registry) runs as a `ChangePlanDomain`: each step writes what it finds to the **journal** (`~/.skills/.skillmgr/journal.json`, synced) before it starts, and a failure undoes the applied steps. If the process dies, the journal stays; every later change refuses to run (`ErrInterruptedChange`) until `skillmgr sync` rolls it back. The user must never be left with "source deleted, link not created".
- A new step type implements `journal()` with everything needed to put things back *without* knowing whether the step ran (rollback reads the disk and undoes only what the step changed).
- Only one change runs at a time across processes: every `LibraryUseCase` change holds `LibraryLockDomain` (`~/.skills/.skillmgr/lock`) while it loads, changes and saves.
- Files other tools own (assistant settings) are replaced through a synced temporary file and one rename, keep their permissions, and only the member skillmgr owns is rewritten.
- Every write operation supports a plan/preview step (`--dry-run` or a confirmation prompt) and the plan is computed before any change is made.

## Paths

- All paths derive from one injected home directory value. **Never call `os.UserHomeDir()` outside `cmd/skillmgr/main.go`.**
- Resolve and clean paths before comparing (`filepath.Clean`, `filepath.EvalSymlinks` where the real target matters).
- Refuse to operate on paths outside the home directory unless the user passed them explicitly (for example `skillmgr add ~/work/repo`).
- A name that comes from a repository or a plugin (plugin folder, a skill's place in it) is checked to be a plain name inside the library before it becomes a path (`PluginPlacementVo.StaysInLibrary`).

## Tests and local runs

- Tests always run against `t.TempDir()`. A test that could touch the real `$HOME` is a bug.
- When running the binary manually during development, use a scratch home:

```bash
HOME="$(mktemp -d)" go run ./cmd/skillmgr ls
```

- Static analysis only: never execute scripts or code from a skill or an imported repository.
