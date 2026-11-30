#!/usr/bin/env bash
# factory-init.sh — create a factory folder from the skill's templates.
#
#   factory-init.sh <factory-dir> [--name "<round name>"] [--prefix <agent-prefix>] [--update-scripts]
#
# Creates <factory-dir> with PLAN.md, RETRO.md, team.tsv, factory.env, roles/, board/,
# hooks/ and skills/ from assets/factory, and bin/ with the runtime scripts. In the copied files
# {{FACTORY}} becomes the folder's absolute path, {{NAME}} the round's name, and
# {{PREFIX}} the prefix of the agent names followed by a hyphen.
#
# --prefix names this factory's agents <prefix>-orchestrator, <prefix>-spec and so on.
# Agent names are unique in a Herdr session, so every factory on a machine needs its own:
# choose it in the setup interview, after `herdr agent list`. Lowercase letters, digits and
# hyphens, starting with a letter, 12 characters at most. Without it the names are plain,
# which is fine for the only factory of a session.
#
# Nothing that exists is overwritten; --update-scripts refreshes bin/ only.
set -euo pipefail

SKILL=$(cd "$(dirname "$0")/.." && pwd)
DIR=""; NAME=""; PREFIX=""; UPDATE=0
while [ $# -gt 0 ]; do
  case "$1" in
    --name) NAME=${2:?--name needs a value}; shift 2 ;;
    --prefix) PREFIX=${2?--prefix needs a value}; shift 2 ;;
    --update-scripts) UPDATE=1; shift ;;
    -h|--help) sed -n '2,17p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    -*) echo "factory-init: unknown option $1" >&2; exit 2 ;;
    *)
      if [ -n "$DIR" ]; then echo "factory-init: give one directory" >&2; exit 2; fi
      DIR=$1; shift ;;
  esac
done
if [ -z "$DIR" ]; then
  echo "usage: factory-init.sh <factory-dir> [--name NAME] [--prefix PREFIX] [--update-scripts]" >&2
  exit 2
fi
# In most locales [a-z] also matches capitals and accented letters: check in the C locale.
valid_prefix() { ( LC_ALL=C; case "$1" in *[!a-z0-9-]*|[!a-z]*|*-) exit 1 ;; esac; exit 0 ); }
if [ -n "$PREFIX" ]; then
  if ! valid_prefix "$PREFIX"; then
    echo "factory-init: the prefix takes lowercase letters, digits and hyphens, starts with a letter and does not end with a hyphen" >&2
    exit 2
  fi
  if [ ${#PREFIX} -gt 12 ]; then
    echo "factory-init: the prefix is 12 characters at most (Herdr names are 32 at most)" >&2
    exit 2
  fi
  PREFIX="$PREFIX-"
fi

mkdir -p "$DIR"
DIR=$(cd "$DIR" && pwd)
if [ -z "$NAME" ]; then NAME=$(basename "$DIR"); fi
mkdir -p "$DIR/board" "$DIR/roles" "$DIR/hooks" "$DIR/bin" "$DIR/state" "$DIR/wt" "$DIR/tools" "$DIR/tmp"

# Escape what sed would read as syntax in the replacement.
esc() { printf '%s' "$1" | sed 's/[&|\\]/\\&/g'; }
dir_e=$(esc "$DIR"); name_e=$(esc "$NAME")

created=0; kept=0
while IFS= read -r -d '' src; do
  rel=${src#"$SKILL/assets/factory/"}
  dst="$DIR/$rel"
  if [ -e "$dst" ]; then kept=$((kept + 1)); continue; fi
  mkdir -p "$(dirname "$dst")"
  sed -e "s|{{FACTORY}}|$dir_e|g" -e "s|{{NAME}}|$name_e|g" -e "s|{{PREFIX}}|$PREFIX|g" "$src" > "$dst"
  created=$((created + 1))
done < <(find "$SKILL/assets/factory" -type f -print0)

scripts=0
for src in "$SKILL"/scripts/*; do
  base=$(basename "$src")
  if [ "$base" = factory-init.sh ]; then continue; fi
  dst="$DIR/bin/$base"
  if [ -e "$dst" ] && [ "$UPDATE" = 0 ]; then continue; fi
  cp "$src" "$dst"
  chmod +x "$dst"
  scripts=$((scripts + 1))
done

cat <<EOF
factory-init: $DIR
  templates: $created created, $kept already there
  scripts:   $scripts copied to bin/
  agents:    ${PREFIX}orchestrator, ${PREFIX}spec, ${PREFIX}implementer, … (see team.tsv)
Next:
  1. fill PLAN.md, team.tsv and factory.env from the interview;
  2. bin/worktree.sh main <repo> <checkout>   for every repository of the round;
  3. bin/agents.py up --dry-run, then bin/agents.py up: the team in a new Herdr tab.
EOF
