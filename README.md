# skillmgr

Keep every AI-assistant skill **once**, in `~/.skills`, and share it with **Claude Code**, **Codex** and **Antigravity CLI** through symlinks. Edit a skill once; every assistant that uses it sees the change.

```text
                 ┌─────────────────────┐
  Claude Code ──▶│                     │
  Codex       ──▶│  ~/.skills/<name>/  │◀── skillmgr add <name | folder | repo>
  Antigravity ──▶│                     │
                 └─────────────────────┘
   (symlinks)        one real copy
```

- **Take in skills you already have** from any assistant, a local folder, or a plugin you are developing.
- **Import skills from GitHub** (or any git repository) and pick which assistants get them.
- **See which assistant has what** in one table, or in an interactive screen.
- **Manage a plugin as a whole**: give it to an assistant, take it away, update or remove it in one step, with its automatic actions (hooks).
- **Safe by design**: every change can be previewed, a failed change is rolled back, and skillmgr only ever removes links it created itself.

## Install

Requires `git`. Installing with `go install` or building from source needs Go 1.27+.

```bash
go install github.com/CodeMachine0121/go-skill-manager/cmd/skillmgr@latest
```

Or download a prebuilt binary (macOS and Linux, amd64 and arm64) from the [releases page](https://github.com/CodeMachine0121/go-skill-manager/releases), unpack it and put `skillmgr` on your `PATH`.

Or from a checkout:

```bash
make build   # produces bin/skillmgr
```

## Quick start

```bash
skillmgr ls                                   # what does each assistant have?
skillmgr add my-notes --assistants codex,antigravity
skillmgr ls
```

![skillmgr ls: every skill and which assistants can use it](docs/images/ls.png)

Run `skillmgr` with no arguments in a terminal to open the interactive screen.

## Interactive screen

![The interactive screen: assistant tiles over the skills matrix](docs/images/tui-overview.png)

Each row is a skill, each column an assistant; the selected skill opens in place to show where it lives and where it came from. The column after the name says where a skill's content is stored: **■ library** (in `~/.skills`; assistants see links to it), **□** a folder of its own outside the library (a project or a plugin you are developing), or **●** an assistant's own folder (a skill not taken in yet). Adopting, removing and unlinking everywhere show the plan and ask first.

| Key | Does |
|---|---|
| `↑↓` `←→` | choose a skill and an assistant |
| `space` / `a` / `u` | link or unlink the cell / link everywhere / unlink everywhere |
| `enter` / `d` | adopt a skill into the library / remove it from the library |
| `g` | import from a repository |
| `U` | update plugins and repositories (checked in the background) |
| `p` | the plugin card |
| `/` `f` `?` `q` | filter, cycle what is shown, list every key, quit |

The **plugin card** (`p`) lists every plugin the library holds skills from: plugins imported with skillmgr, and plugins an assistant installed once you take one of their skills in. Each cell counts how many of the plugin's skills that assistant has; `space` gives the plugin to the chosen assistant or takes it away, `d` removes it, `U` updates only it.

![The plugin card: plugins × assistants, with the chosen plugin's details](docs/images/tui-plugins.png)

The **import wizard** (`g`) takes a repository address, then lets you choose the plugins and skills to take in and the assistants that get them, and shows the plan before applying it.

![The import wizard choosing skills from a repository](docs/images/tui-import.png)

## Commands

| Command | What it does |
|---|---|
| `skillmgr` / `skillmgr tui` | The interactive screen (see above). |
| `skillmgr ls` | Skills × assistants table. `--missing codex`, `--assistant codex`, `--unmanaged`, `--json`. |
| `skillmgr add <name>` | Take in a skill an assistant already has. `--from <assistant>` when several have that name, `--as <name>` to keep it under another name. |
| `skillmgr add ./folder` | Take in the skills and slash commands in a folder (written as `./dir`, `/path` or `~/path`). They stay where they are. `--skills a,b` takes only those. |
| `skillmgr add <owner/repo \| url>` | Download a repository and import the skills you choose. Accepts `owner/repo`, `https://github.com/o/r[/tree/<branch>/<folder>]`, `git@host:o/r.git` and `file://` URLs. `--ref` picks a branch or tag. For a marketplace, you first choose its plugins (`--plugins tdd,review`), wherever each lives: in the same repository, another git repository or one folder of it. `--skills a,b` picks skills without asking. Skills are kept in a folder named after their plugin (`--plugin-as` picks another name). |
| `skillmgr add` | Pick from every assistant skill the library does not hold yet. |
| `skillmgr link <skill> --to <assistants>` | Give a library skill to assistants (`claude`, `codex`, `antigravity` or `all`). `--plugin <plugin>` instead of a skill gives every skill of the plugin, with its automatic actions, in one change (a plain repository can also be named `owner/repo`). |
| `skillmgr unlink <skill> --from <assistants>` | Take it away; it stays in the library. `--plugin <plugin>` takes away every skill of the plugin. |
| `skillmgr remove <skill>` | Remove from the library and every assistant. `--restore` returns it to the assistant it came from instead of deleting it. `--plugin <plugin>` removes every skill of the plugin, its plugin folder and its automatic actions after one question (`--yes` skips it, `--dry-run` previews). |
| `skillmgr update [skill]` | Refresh skills imported from repositories. Your own edits are kept unless you pass `--overwrite` (or answer "overwrite" when asked); `--keep` keeps them without asking. Skills from a marketplace follow it: a plugin that moved or was fixed to another version is followed, one no longer listed is kept. |
| `skillmgr sync` | Roll back a change that was interrupted, rebuild skills made from local slash commands whose command changed, and repair connections. |
| `skillmgr regroup` | Move skills imported before plugin folders existed into their plugin's folder, with the plugin's shared files. Shows the plan first; your edits are kept. |

Every command that changes something accepts `--dry-run`, and `--assistants claude,codex` (or `all`) on `add` chooses who gets the new skills. `add` previews and asks before applying when you are at a terminal; `--yes` skips the question. In scripts (no terminal) skillmgr never waits for input: choices it cannot make safely fail with a message naming the flag to pass, and nothing is ever deleted without `--yes`.

## How skills enter the library

| Where the skill is | What skillmgr does | Kind |
|---|---|---|
| A real folder in an assistant's skill folder | Moves it into `~/.skills` and leaves a link behind, so that assistant keeps it. A folder that is a git repository moves whole, `.git` included, and goes on as a project in the library; an assistant folder kept in a repository (dotfiles) sees the folder replaced by the link | owned |
| A link in an assistant's skill folder | Links the library to where it really lives; nothing is moved | linked |
| A folder you name (`skillmgr add ./plugin-in-progress`) | Links to it; the folder is never changed | linked |
| Installed with an assistant's plugin | Copies it into `~/.skills/<plugin>/` with the plugin's shared files; the plugin is not touched | owned |
| A git repository | Copies the chosen skills into `~/.skills/<plugin>/`, laid out as in the plugin, with the plugin's shared files | owned |
| A plugin's slash command (`commands/*.md`) | Generates a skill named `<plugin>--<command>` | generated |

Skills often run scripts that reach for files their plugin shares between its skills (a `scripts/` folder at the plugin's top, for example). So a skill from a plugin is kept inside a library folder named after the plugin, at the same place as in the plugin, next to the plugin's shared files; assistants still see it by its own name. When a skill's script reaches for a file that is not there even so, `add`, `ls` and the interactive screen say which one ("will not find …"). Scripts are only read, never run.

From a plugin, skillmgr takes **skills, slash commands and automatic actions (hooks)**. A plugin's hooks are set up, at the user level, in every assistant its skills are given to — Claude Code, Codex and Antigravity each in their own form — and follow the skills through link, unlink, update, remove and sync; the preview lists every change, and the overview says where an action will not run and why. MCP / tool-server settings and helper agents are reported as "not included".

Every library skill states a `name` and a `description` so all three assistants can read it (Codex requires the name). skillmgr fills in a missing name for skills it owns; it never edits files of a linked skill and instead tells you which assistant cannot use it.

## Where things live

| Assistant | Folder skillmgr links into |
|---|---|
| Claude Code | `~/.claude/skills` |
| Codex | `~/.agents/skills` (also reads `~/.codex/skills`) |
| Antigravity CLI | `~/.gemini/config/skills` (also reads `~/.gemini/antigravity-cli/skills`, `~/.gemini/skills`) |

The library is `~/.skills`. skillmgr's own data — the registry of skills and the links it created, plus downloaded repositories — lives in `~/.skills/.skillmgr/`.

To change where an assistant's links go, create `~/.skills/.skillmgr/config.json`:

```json
{
  "skillDirectories": {
    "codex": "~/.codex/skills"
  }
}
```

Folders must be absolute or start with `~/`.

## Safety

- skillmgr only removes or replaces links recorded as its own. Anything else at a place it wants to use is left alone and reported.
- A folder you name with `add ./folder`, and an installed plugin, are never moved or edited; only real folders in an assistant's skill folder are moved into the library.
- Each change is planned as a list of reversible steps; if one fails, the completed ones are undone in reverse order.
- Each step is written down on disk before it is made. If skillmgr is stopped half-way (a closed terminal, a crash, a power cut), later changes refuse to run until `skillmgr sync` rolls the interrupted change back.
- Only one skillmgr changes the library at a time; another waits for it to finish.
- In an assistant's settings file, only the hooks skillmgr added are rewritten; everything else stays exactly as you wrote it.
- Content from skills and repositories is only read, never executed.
- Ctrl-C while skillmgr is asking a question cancels without changing anything.

## Development

```bash
make check        # golangci-lint + go test -race ./...
make cover        # unit and end-to-end coverage, merged
make test-linux   # the suite on Linux, in Docker
make demo         # a checked walk-through of a realistic session, in Docker
```

Never run skillmgr against your real home folder while developing:

```bash
HOME="$(mktemp -d)" go run ./cmd/skillmgr ls
```

Design and requirements: [`DESIGN.md`](DESIGN.md) and [`.sdd/`](.sdd/). Coding rules: [`CLAUDE.md`](CLAUDE.md) and [`.claude/rules/`](.claude/rules/).

## Known limitations

- Antigravity's handling of symlinked skill folders is not documented and has not been verified against a running Antigravity CLI. If Antigravity does not pick up linked skills, point it at the library through its `skills.json` manifest instead.
- Skills, slash commands and hooks are shared between assistants; MCP settings and helper agents are not translated. A hook whose moment or tool an assistant lacks is reported as "will not run" there.
- Only personal (home-folder) skills are managed; per-project skill folders are not.
