#!/usr/bin/env bash
# install.sh — install the skill of this repository for your user.
#
#   ./install.sh [--claude | --no-claude]
#
# Copies the four parts of the skill (SKILL.md, assets/, references/, scripts/), as they are
# committed on the branch you are on, into ~/.agents/skills/walden-agentic-factory, where pi
# looks for skills. A copy that is already there is replaced.
#
# A commit that has cmd/factory has the source of the factory command. The script builds it
# from that commit with go, and puts it in the copy as scripts/factory.
#
# Claude Code looks in ~/.claude/skills/: the script puts a link there when ~/.claude
# exists. --claude makes the link in any case, and --no-claude never.
#
# It installs nothing else: not Herdr Core, not the walden CLI, not the skills that the agents
# of a factory need. README.md, "Check what you need", lists those.
#
# It refuses, and replaces nothing, what somebody arranged on purpose:
#   - a folder of the skill that is a link, or that holds anything but the four parts: it
#     may be a clone of this repository, with work in it;
#   - in the place of Claude Code's link, a folder, or a link that leads somewhere else.
# Exit status: 0 installed, 1 refused or failed, 2 a wrong argument.
set -euo pipefail

NAME=walden-agentic-factory
CORE_PARTS=(SKILL.md assets references)
usage() { awk 'NR > 1 && /^#/ { sub(/^# ?/, ""); print; next } NR > 1 { exit }' "$0"; }

claude=auto
while [ $# -gt 0 ]; do
  case "$1" in
    --claude) claude=yes ;;
    --no-claude) claude=no ;;
    -h|--help) usage; exit 0 ;;
    *) echo "install: $1 is not an argument of this script" >&2; usage >&2; exit 2 ;;
  esac
  shift
done

if [ -z "${HOME:-}" ] || [ ! -d "$HOME" ]; then echo "install: HOME is not a folder" >&2; exit 1; fi
if ! command -v git > /dev/null 2>&1; then echo "install: no git in PATH" >&2; exit 1; fi
# real <folder>: its path without links, or nothing when it is not a folder.
real() { (cd "$1" 2> /dev/null && pwd -P) || true; }
ROOT=$(real "$(dirname "$0")")
# What is installed is a commit, so this folder must be the repository itself: a copy of its
# files has no commit to read.
top=$(git -C "$ROOT" rev-parse --show-toplevel 2> /dev/null) \
  || { echo "install: $ROOT is not a git repository: clone the repository, do not copy its files" >&2; exit 1; }
if [ "$(real "$top")" != "$ROOT" ]; then
  echo "install: $ROOT is inside another repository, $top: clone this one on its own" >&2; exit 1
fi
for part in "${CORE_PARTS[@]}"; do
  if ! git -C "$ROOT" cat-file -e "HEAD:$part" 2> /dev/null; then
    echo "install: the commit you are on has no $part" >&2; exit 1
  fi
done
has_scripts=no
ARCHIVE_PARTS=("${CORE_PARTS[@]}")
if git -C "$ROOT" cat-file -e "HEAD:scripts" 2> /dev/null; then
  has_scripts=yes
  ARCHIVE_PARTS+=(scripts)
fi
# A commit from before the factory command is installed without it, and without go.
command_source=no
if git -C "$ROOT" cat-file -e "HEAD:cmd/factory" 2> /dev/null; then
  command_source=yes
fi
if [ "$has_scripts" = no ] && [ "$command_source" = no ]; then
  echo "install: the commit you are on has neither scripts nor cmd/factory" >&2; exit 1
fi
if [ "$command_source" = yes ]; then
  if ! command -v go > /dev/null 2>&1; then
    echo "install: no go in PATH: the commit you are on has the source of the factory command, and go builds it. README.md, \"Check what you need\", says which Go" >&2
    exit 1
  fi
fi

SKILLS="$HOME/.agents/skills"
DEST="$SKILLS/$NAME"
CLAUDE_SKILLS="$HOME/.claude/skills"
LINK="$CLAUDE_SKILLS/$NAME"
if [ "$claude" = auto ]; then
  if [ -d "$HOME/.claude" ]; then claude=yes; else claude=no; fi
fi

# --- What is refused, before anything is replaced -----------------------------------------

if [ -L "$DEST" ]; then
  echo "install: $DEST is a link to $(readlink "$DEST"): somebody set it up that way, and it is left as it is. Remove the link to install a copy" >&2
  exit 1
fi
if [ -e "$DEST" ] && [ ! -d "$DEST" ]; then echo "install: $DEST is not a folder" >&2; exit 1; fi
if [ -d "$DEST" ]; then
  # A copy that this script made holds the four parts and nothing else. Anything more, and
  # the folder may be a clone of the repository, or somebody's work: replacing it would
  # delete that.
  more=""
  while IFS= read -r entry; do
    case "$entry" in
      SKILL.md|assets|references|scripts) ;;
      .DS_Store) ;;  # what the Finder of macOS leaves in a folder that it has shown
      *) more="$more $entry" ;;
    esac
  done < <(find "$DEST" -mindepth 1 -maxdepth 1 -exec basename {} \; | LC_ALL=C sort)
  if [ -n "$more" ]; then
    echo "install: $DEST holds more than a copy of the skill:$more. It may be a clone or somebody's work, and it is left as it is. Move it away to install a copy" >&2
    exit 1
  fi
fi

# What to do for Claude Code: no link, a new link, keep the link that is there, or the
# same folder, when its folder of skills is the folder of the skills itself.
link=no; led=""
if [ "$claude" = yes ]; then
  mkdir -p "$SKILLS"
  if [ -n "$(real "$CLAUDE_SKILLS")" ] && [ "$(real "$CLAUDE_SKILLS")" = "$(real "$SKILLS")" ]; then
    link=same
  elif [ -L "$LINK" ] && [ ! -e "$LINK" ]; then
    link=new  # a link that leads nowhere is replaced, and the end says where it led
    led=$(readlink "$LINK")
  elif [ -L "$LINK" ]; then
    if [ -n "$(real "$DEST")" ] && [ "$(real "$LINK")" = "$(real "$DEST")" ]; then
      link=keep
    else
      echo "install: $LINK is a link to $(readlink "$LINK"), not to $DEST: somebody set it up that way, and it is left as it is. Remove it, or run this with --no-claude" >&2
      exit 1
    fi
  elif [ -e "$LINK" ]; then
    echo "install: $LINK is not a link: somebody put a copy of the skill there, and it is left as it is. Remove it, or run this with --no-claude" >&2
    exit 1
  else
    link=new
  fi
fi

# --- The copy ---------------------------------------------------------------------------------
# The new copy is made next to the folder of the skills, never inside it: a CLI that reads
# that folder while this runs finds the old copy or the new one, and no third folder. The
# old copy is deleted only once the new one is in its place. When the script stops between
# the two, the old one goes back; when it cannot go back, it is kept, and the script says
# where.

mkdir -p "$SKILLS"
if [ "$link" = new ]; then mkdir -p "$CLAUDE_SKILLS"; fi
work=""; swapped=no
restore() {
  if [ -z "$work" ]; then return 0; fi
  if [ -d "$work/old" ] && [ "$swapped" = no ]; then
    if [ ! -e "$DEST" ] && mv "$work/old" "$DEST" 2> /dev/null; then
      echo "install: the copy that was in $DEST is back" >&2
    else
      echo "install: the copy that was in $DEST is in $work/old: put it back by hand" >&2
      return 0
    fi
  fi
  rm -rf "$work"
}
trap restore EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
work=$(mktemp -d "$HOME/.agents/.$NAME.XXXXXX")
mkdir "$work/new"
# Write the tar to a file instead of piping to tar -x: BSD tar on macOS can exit on EOF
# before draining trailing zero padding, causing git archive to fail with SIGPIPE under pipefail.
git -C "$ROOT" archive --format=tar -o "$work/skill.tar" HEAD "${ARCHIVE_PARTS[@]}"
tar -xf "$work/skill.tar" -C "$work/new"
for part in "${ARCHIVE_PARTS[@]}"; do
  if [ ! -e "$work/new/$part" ]; then echo "install: $part could not be copied" >&2; exit 1; fi
done
# The command is built from the commit too, never from the working folder, and before the
# old copy is touched: a build that fails replaces nothing. GOWORK=off and -buildvcs=false
# keep a go.work or a repository above the work folder out of it. The other variables keep
# out the Go settings of whoever runs this, those of `go env -w` too: an empty value would
# not, because go then reads its settings file.
if [ "$command_source" = yes ]; then
  mkdir -p "$work/new/scripts"
  mkdir "$work/src"
  git -C "$ROOT" archive --format=tar -o "$work/src.tar" HEAD
  tar -xf "$work/src.tar" -C "$work/src"
  if ! (cd "$work/src" && GOFLAGS=-mod=readonly GOWORK=off CGO_ENABLED=0 \
    GOOS="$(go env GOHOSTOS)" GOARCH="$(go env GOHOSTARCH)" \
    go build -trimpath -buildvcs=false -o "$work/new/scripts/factory" ./cmd/factory); then
    echo "install: go could not build the factory command: nothing was replaced" >&2
    exit 1
  fi
fi
if [ -d "$DEST" ]; then mv "$DEST" "$work/old"; fi
if ! mv "$work/new" "$DEST"; then
  echo "install: the skill could not be put in $DEST" >&2
  exit 1
fi
swapped=yes

# --- The link for Claude Code ------------------------------------------------------------------
# A relative link, as the Skills CLI makes them. When the folder of Claude Code is itself
# reached through a link, a relative one leads elsewhere: the link then gets the whole path.

shown=""
# no_link: the copy is in its place by now, so the failure of the link says so.
no_link() {
  echo "install: the skill is in $DEST, and pi finds it. The link for Claude Code, $LINK, $1" >&2
  exit 1
}
if [ "$link" = new ]; then
  if [ -L "$LINK" ]; then rm "$LINK" || no_link "could not be replaced"; fi
  shown="../../.agents/skills/$NAME"
  ln -s "$shown" "$LINK" || no_link "could not be made"
  if [ "$(real "$LINK")" != "$(real "$DEST")" ]; then
    rm "$LINK" || no_link "could not be replaced"
    shown="$DEST"
    ln -s "$shown" "$LINK" || no_link "could not be made"
  fi
fi
if [ "$link" = new ] || [ "$link" = keep ]; then
  if [ ! -f "$LINK/SKILL.md" ]; then no_link "does not lead to it"; fi
fi

version=$(sed -n 's/^  version: *"\([0-9][0-9.]*\(-rc\.[0-9][0-9]*\)\{0,1\}\)" *$/\1/p' "$DEST/SKILL.md" | head -n 1)
commit=$(git -C "$ROOT" describe --tags --always 2> /dev/null || echo "an unknown commit")
echo "installed: $NAME ${version:-without a version}, from $commit"
echo "  for pi:          $DEST"
if [ "$command_source" = yes ]; then echo "  factory command: $DEST/scripts/factory, built from that commit"; fi
case "$link" in
  new) echo "  for Claude Code: $LINK -> $shown" ;;
  keep) echo "  for Claude Code: $LINK, the link that was there" ;;
  same) echo "  for Claude Code: $CLAUDE_SKILLS is the same folder: it needs no link" ;;
  *) echo "  for Claude Code: no link. ./install.sh --claude makes it" ;;
esac
if [ -n "$led" ]; then
  echo "  the link that was there led to $led, which is not there: it was replaced"
fi
if [ "$link" != no ] && [ -n "${CLAUDE_CONFIG_DIR:-}" ]; then
  echo "  CLAUDE_CONFIG_DIR is set to $CLAUDE_CONFIG_DIR: a Claude Code that keeps its skills there does not look in $CLAUDE_SKILLS"
fi
if [ -n "$(git -C "$ROOT" status --porcelain -- "${CORE_PARTS[@]}" scripts go.mod skill.go cmd internal 2> /dev/null)" ]; then
  echo "  what is not committed in $ROOT was not installed: the copy is the commit"
fi
echo "Nothing else was installed. README.md, \"Check what you need\", lists what a factory needs."
