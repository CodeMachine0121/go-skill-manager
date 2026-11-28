# Filesystem safety

`skillmgr` moves directories and rewrites symlinks inside the user's home directory. A bug here destroys someone's skills. These rules are not negotiable.

## Ownership

1. **Only delete or replace what the registry says we created.** Every symlink `skillmgr` creates is recorded in `managedLinks` (see `DESIGN.md` §2.2). `unlink`, `remove` and `sync` act only on entries in that list.
2. **An unmanaged item at a target path is an error, not something to overwrite.** Report it and skip.
3. **Never move files out of a git repository or a provider-installed plugin.** Those become `linked` skills. Detect a git repository by walking up for `.git`.
4. **Never edit a `linked` skill's files.** They belong to another repository. Report incompatibilities instead.

## Moves

- Same filesystem: `os.Rename` (atomic).
- Different filesystems: copy → verify content hash → delete the source. Never delete before the copy is verified.
- Every multi-step operation (move, then link back, then save registry) writes a **journal** first and rolls back on failure. The user must never be left with "source deleted, link not created".
- Every write operation supports a plan/preview step (`--dry-run` or a confirmation prompt) and the plan is computed before any change is made.

## Paths

- All paths derive from one injected home directory value. **Never call `os.UserHomeDir()` outside `cmd/skillmgr/main.go`.**
- Resolve and clean paths before comparing (`filepath.Clean`, `filepath.EvalSymlinks` where the real target matters).
- Refuse to operate on paths outside the home directory unless the user passed them explicitly (for example `skillmgr add ~/work/repo`).

## Tests and local runs

- Tests always run against `t.TempDir()`. A test that could touch the real `$HOME` is a bug.
- When running the binary manually during development, use a scratch home:

```bash
HOME="$(mktemp -d)" go run ./cmd/skillmgr ls
```

- Static analysis only: never execute scripts or code from a skill or an imported repository.
