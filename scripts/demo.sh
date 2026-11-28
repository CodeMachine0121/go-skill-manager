#!/bin/sh
# Walks skillmgr through a realistic session against a fresh home folder and checks each outcome.
# Meant to run inside a throw-away container (see `make demo`); it never touches the real home folder.
set -u
export GOCACHE=/tmp/cache GOPATH=/tmp/go GOFLAGS=-buildvcs=false
failures=0
checks=0

step() { printf '\n\033[1;36m━━ %s\033[0m\n' "$*"; }
run() { printf '\033[2m$ %s\033[0m\n' "$*"; "$@"; status=$?; printf '\033[2m(exit %s)\033[0m\n' "$status"; return "$status"; }
check() {
	description=$1; shift
	checks=$((checks + 1))
	if "$@" >/dev/null 2>&1; then
		printf '\033[32m  ✓ %s\033[0m\n' "$description"
	else
		printf '\033[31m  ✗ %s\033[0m\n' "$description"
		failures=$((failures + 1))
	fi
}
points_to() { [ "$(readlink "$1")" = "$2" ]; }
is_folder() { [ -d "$1" ] && [ ! -L "$1" ]; }
contains() { grep -qF -- "$2" "$1"; }
tree_of() { find "$@" -mindepth 1 \( -type l -printf '%p -> %l\n' -o -type f -printf '%p\n' \) 2>/dev/null | sed "s#$HOME#~#g" | sort; }

step "Build the binary"
cd /src && go build -o /tmp/bin/skillmgr ./cmd/skillmgr || exit 1
export PATH=/tmp/bin:$PATH HOME=/tmp/home
mkdir -p "$HOME" && cd "$HOME" || exit 1
git config --global user.name demo && git config --global user.email demo@example.com && git config --global init.defaultBranch main
out=/tmp/out.txt

step "A fresh machine: three assistants, each with skills of their own"
mkdir -p ~/.claude/skills/my-notes ~/.agents/skills/pdf ~/.gemini/config/skills
printf -- '---\ndescription: Personal notes I keep while coding\n---\nWrite notes. Use Bash to grep.\n' > ~/.claude/skills/my-notes/SKILL.md
printf -- '---\nname: pdf\ndescription: Work with PDF files\n---\nBody\n' > ~/.agents/skills/pdf/SKILL.md
mkdir -p ~/work/sdd-skills/.claude-plugin ~/work/sdd-skills/skills/prd ~/work/sdd-skills/commands ~/work/sdd-skills/hooks
printf '{"name":"sdd-skills"}' > ~/work/sdd-skills/.claude-plugin/plugin.json
printf -- '---\nname: prd\ndescription: Write a product requirements document\n---\nBody\n' > ~/work/sdd-skills/skills/prd/SKILL.md
printf -- '---\ndescription: Review the current change\n---\nReview $ARGUMENTS carefully.\n' > ~/work/sdd-skills/commands/review.md
printf '{}' > ~/work/sdd-skills/hooks/hooks.json
(cd ~/work/sdd-skills && git init -q && git add . && git commit -qm init)
remote=/tmp/remote/team/agent-skills
mkdir -p $remote/skills/react-best-practices $remote/skills/web-design
printf -- '---\nname: react-best-practices\ndescription: React guidance\n---\nv1\n' > $remote/skills/react-best-practices/SKILL.md
printf -- '---\nname: web-design\ndescription: Web design guidance\n---\nv1\n' > $remote/skills/web-design/SKILL.md
(cd $remote && git init -q && git add . && git commit -qm v1)
run skillmgr ls | tee $out
check "both assistants' own skills are listed as not in the library" contains $out "2 not in library"

step "1. Take in Claude's my-notes and share it with Codex and Antigravity"
run skillmgr add my-notes --assistants codex,antigravity | tee $out
tree_of ~/.skills/my-notes ~/.claude/skills ~/.agents/skills ~/.gemini/config/skills
check "my-notes now lives in the library" is_folder ~/.skills/my-notes
check "Claude still has it, through the library" points_to ~/.claude/skills/my-notes "$HOME/.skills/my-notes"
check "Codex has it" points_to ~/.agents/skills/my-notes "$HOME/.skills/my-notes"
check "Antigravity has it" points_to ~/.gemini/config/skills/my-notes "$HOME/.skills/my-notes"
check "its name was filled in for Codex" contains ~/.skills/my-notes/SKILL.md "name: my-notes"
check "paths are shown with ~" contains $out "move ~/.claude/skills/my-notes into the library as ~/.skills/my-notes"

step "2. Take in a plugin under development: skills are linked, the slash command becomes a skill"
run skillmgr add ~/work/sdd-skills --assistants claude,codex | tee $out
cat ~/.skills/sdd-skills--review/SKILL.md
check "the hooks it cannot take are reported" contains $out "not included: hooks"
check "prd is linked to the project" points_to ~/.skills/prd "$HOME/work/sdd-skills/skills/prd"
check "the slash command became a skill" contains ~/.skills/sdd-skills--review/SKILL.md "the text the user wrote with the request"
check "the project repository is untouched" test -z "$(cd ~/work/sdd-skills && git status --short)"

step "3. Import one skill from a git repository"
run skillmgr add file://$remote --skills react-best-practices --assistants claude --yes | tee $out
check "react-best-practices was copied into the library" is_folder ~/.skills/react-best-practices
check "the other skill was not imported" test ! -e ~/.skills/web-design

step "4. Overview"
run skillmgr ls | tee $out
run skillmgr ls --missing codex
check "my-notes is available to all three" grep -Eq 'my-notes +owned +✓ +✓ +✓' $out
check "Codex's own pdf is listed outside the library" grep -Eq 'pdf +· +● +·' $out

step "5. An edit in the library is seen by every assistant at once"
echo "Extra line added later." >> ~/.skills/my-notes/SKILL.md
check "Codex sees the edit" contains ~/.agents/skills/my-notes/SKILL.md "Extra line added later."
check "Antigravity sees the edit" contains ~/.gemini/config/skills/my-notes/SKILL.md "Extra line added later."

step "6. Antigravity already has its own react-best-practices: it is never touched"
mkdir -p ~/.gemini/config/skills/react-best-practices
printf 'my own\n' > ~/.gemini/config/skills/react-best-practices/SKILL.md
run skillmgr link react-best-practices --to antigravity | tee $out
check "the link is skipped with a reason" contains $out "Antigravity already has its own react-best-practices; skipped"
check "Antigravity's own file is unchanged" contains ~/.gemini/config/skills/react-best-practices/SKILL.md "my own"

step "7. Upstream changed and I edited my copy: update keeps my edits unless told otherwise"
printf -- '---\nname: react-best-practices\ndescription: React guidance\n---\nv2\n' > $remote/skills/react-best-practices/SKILL.md
(cd $remote && git commit -qam v2)
echo "my tweak" >> ~/.skills/react-best-practices/SKILL.md
run skillmgr update | tee $out
check "my edits are kept by default" contains ~/.skills/react-best-practices/SKILL.md "my tweak"
run skillmgr update --overwrite
check "--overwrite takes the repository's version" contains ~/.skills/react-best-practices/SKILL.md "v2"

step "8. The slash command changed in my plugin: sync rebuilds the skill made from it"
printf -- '---\ndescription: Review the change thoroughly\n---\nReview it.\n' > ~/work/sdd-skills/commands/review.md
run skillmgr sync --dry-run
check "the preview changes nothing" contains ~/.skills/sdd-skills--review/SKILL.md "Review the current change"
run skillmgr sync
check "sync rebuilt it" contains ~/.skills/sdd-skills--review/SKILL.md "Review the change thoroughly"
run skillmgr sync | tee $out
check "a second sync finds everything in order" contains $out "Everything is in order"

step "9. Unlink, refuse an unconfirmed delete, return my-notes to Claude"
run skillmgr unlink my-notes --from antigravity
check "Antigravity no longer has my-notes" test ! -e ~/.gemini/config/skills/my-notes
run skillmgr remove react-best-practices 2>&1 | tee $out
check "deleting without --yes is refused in a script" contains $out "run again with --yes"
check "react-best-practices is still there" is_folder ~/.skills/react-best-practices
run skillmgr remove my-notes --restore
tree_of ~/.claude/skills/my-notes ~/.agents/skills ~/.gemini/config/skills
check "my-notes is a real folder in Claude again" is_folder ~/.claude/skills/my-notes
check "Codex's link to it is gone" test ! -e ~/.agents/skills/my-notes

step "10. Errors a user might hit"
run skillmgr add nothing-like-this 2>&1 | tee $out
check "an unknown name is explained" contains $out "no assistant has a skill named nothing-like-this"
run skillmgr add file:///tmp/remote/none/missing 2>&1 | tee $out
check "an unreachable repository leads with the reason, on one line" grep -q '^Error: the repository could not be reached: file:///tmp/remote/none/missing (git: ' $out
run skillmgr tui 2>&1 | tee $out
check "the screen refuses to open without a terminal" contains $out "needs a terminal"

step "Final overview"
run skillmgr ls

printf '\n\033[1m%s of %s checks passed\033[0m\n' "$((checks - failures))" "$checks"
[ "$failures" -eq 0 ]
