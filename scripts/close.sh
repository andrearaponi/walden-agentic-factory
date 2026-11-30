#!/usr/bin/env bash
# close.sh — close a round: keep what stays of it, and say what it leaves on the machine.
#
#   bin/close.sh [--product <product-dir>] [--remove-merged]
#
# What stays of a round goes in the factory of its product, in rounds/<round>/: RETRO.md,
# the plan of the round, and the numbers of bin/metrics.py. The factory of a product is
# shared, so in those copies the path of this folder and of the home are taken out.
# The product is the one that this folder was made from (state/origin), or the one that
# --product names, for a folder that was made without one.
#
# Then it looks at the worktrees of wt/. One whose commits are all in the base branch of
# its repository, and that has nothing uncommitted, is not needed any more: it is listed,
# and --remove-merged removes it, with its branch when git agrees that the branch is
# merged. Every other worktree is listed with what keeps it: commits that the base does
# not have, or paths that are not committed. The base is the default branch of the remote,
# fetched first when the remote answers.
#
# It commits nothing in the product: the operator reads what changed there, and commits.
# It can be run again: the copies are made anew.
# Exit status: 0 closed, 1 it could not, 2 a wrong argument.
set -uo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
usage() { awk 'NR > 1 && /^#/ { sub(/^# ?/, ""); print; next } NR > 1 { exit }' "$0"; }
die() { echo "close: $*" >&2; exit 1; }
# shellcheck disable=SC1091
if [ -f "$ROOT/factory.env" ]; then . "$ROOT/factory.env"; fi
REMOTE=${REMOTE:-origin}
ROUND=${ROUND:-$(basename "$ROOT")}

PRODUCT=""; REMOVE=0
while [ $# -gt 0 ]; do
  case "$1" in
    --product) PRODUCT=${2:-}; if [ -z "$PRODUCT" ]; then echo "close: --product needs the folder of the factory of a product" >&2; exit 2; fi; shift 2 ;;
    --remove-merged) REMOVE=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "close: $1 is not an argument of this script" >&2; usage >&2; exit 2 ;;
  esac
done

if [ -z "$PRODUCT" ] && [ -f "$ROOT/state/origin" ]; then
  PRODUCT=$(sed -n 's/^product: //p' "$ROOT/state/origin" | head -n 1)
fi
if [ -z "$PRODUCT" ]; then
  die "this folder was not made from the factory of a product: name one with --product, and what stays of the round goes there"
fi
if [ ! -d "$PRODUCT/factory" ]; then
  die "$PRODUCT is not the factory of a product: it has no factory/"
fi
PRODUCT=$(cd "$PRODUCT" && pwd)

# --- What stays of the round ---------------------------------------------------------------

# The C locale keeps [a-z] to plain letters: anything else becomes a hyphen.
slug=$(printf '%s' "$ROUND" | tr '[:upper:]' '[:lower:]' | LC_ALL=C sed -E 's/[^a-z0-9._-]+/-/g; s/^-+//; s/-+$//')
if [ -z "$slug" ]; then die "the name of the round, \"$ROUND\", has no letter or digit to name a folder with"; fi
KEPT="$PRODUCT/rounds/$slug"
mkdir -p "$KEPT" || die "$KEPT could not be made"

# shared <source> <destination>: the text without the path of this folder and of the home.
shared() {
  python3 - "$1" "$2" "$ROOT" "${HOME:-}" <<'PY'
import os, sys
source, destination, root, home = sys.argv[1:5]
text = open(source, encoding="utf-8", errors="replace").read()
for path, word in ((root, "<the folder of the round>"), (os.path.realpath(root), "<the folder of the round>"), (home, "~")):
    if path and path != "/":
        text = text.replace(path, word)
open(destination, "w", encoding="utf-8").write(text)
PY
}

kept=""
for file in RETRO.md PLAN.md; do
  if [ -f "$ROOT/$file" ]; then
    shared "$ROOT/$file" "$KEPT/$file" || die "$file could not be copied to $KEPT"
    kept="$kept $file"
  fi
done
if "$ROOT/bin/metrics.py" > "$KEPT/numbers.raw" 2>&1; then
  shared "$KEPT/numbers.raw" "$KEPT/numbers.txt" && kept="$kept numbers.txt"
fi
rm -f "$KEPT/numbers.raw"

echo "close: $ROUND"
echo "  kept in $KEPT:$kept"
# A retrospective that was not run leaves the table of the template: one empty row.
if [ -f "$ROOT/RETRO.md" ] && ! awk '/^## Actions/ { inside = 1; next } /^## / { inside = 0 }
     inside && /^\|/ && !/^\| *Action *\|/ && !/^\| *-/ { gsub(/[| \t]/, ""); if ($0 != "") found = 1 }
     END { exit found ? 0 : 1 }' "$ROOT/RETRO.md"; then
  echo "  RETRO.md has no action: when the retrospective is run later, run this again and the copy is made anew"
fi

# --- What the round leaves on the machine ----------------------------------------------------

fetched=""
left=0; removed=0; unneeded=0
for wt in "$ROOT"/wt/*/*; do
  if [ ! -d "$wt" ]; then continue; fi
  shown=${wt#"$ROOT"/}
  if ! git -C "$wt" rev-parse --git-dir > /dev/null 2>&1; then continue; fi
  repo=$(basename "$(dirname "$wt")")
  case " $fetched " in
    *" $repo "*) ;;
    *) git -C "$wt" fetch -q "$REMOTE" > /dev/null 2>&1 || echo "  $repo: $REMOTE did not answer: its base is as the last fetch left it"
       fetched="$fetched $repo" ;;
  esac
  base=$(git -C "$wt" symbolic-ref -q --short "refs/remotes/$REMOTE/HEAD" 2> /dev/null || true)
  if [ -z "$base" ] || ! git -C "$wt" rev-parse -q --verify "$base" > /dev/null 2>&1; then
    echo "  $shown: stays. The default branch of $REMOTE is not known here"
    left=$((left + 1)); continue
  fi
  ahead=$(git -C "$wt" rev-list --count "$base..HEAD" 2> /dev/null || echo "?")
  dirty=$(git -C "$wt" status --porcelain 2> /dev/null | wc -l | tr -d ' ')
  if [ "$ahead" != 0 ] || [ "$dirty" != 0 ]; then
    why=""
    if [ "$ahead" != 0 ]; then why="$ahead commit(s) that $base does not have"; fi
    if [ "$dirty" != 0 ]; then why="${why:+$why, and }$dirty path(s) that are not committed"; fi
    echo "  $shown: stays. It has $why"
    left=$((left + 1)); continue
  fi
  unneeded=$((unneeded + 1))
  if [ "$REMOVE" = 0 ]; then
    echo "  $shown: not needed any more. Everything in it is in $base"
    continue
  fi
  branch=$(git -C "$wt" symbolic-ref -q --short HEAD 2> /dev/null || true)
  main=$(git -C "$wt" worktree list --porcelain 2> /dev/null | sed -n '1s/^worktree //p')
  if [ -z "$main" ] || ! git -C "$main" worktree remove "$wt" > /dev/null 2>&1; then
    echo "  $shown: not needed any more, and git did not remove it: remove it by hand"
    continue
  fi
  removed=$((removed + 1))
  if [ -n "$branch" ] && git -C "$main" branch -q -d "$branch" > /dev/null 2>&1; then
    echo "  $shown: removed, with its branch $branch"
  elif [ -n "$branch" ]; then
    echo "  $shown: removed. Its branch $branch stays: git does not see it merged in the checkout"
  else
    echo "  $shown: removed"
  fi
done
echo "  worktrees of wt/: $left still needed, $((unneeded - removed)) not needed and still there, $removed removed"
if [ "$REMOVE" = 0 ] && [ "$unneeded" -gt 0 ]; then
  echo "  $unneeded worktree(s) can go: run this again with --remove-merged"
fi

# --- The round is closed ------------------------------------------------------------------------

mkdir -p "$ROOT/state"
printf '%s\n' "closed: $(date '+%Y-%m-%d %H:%M')" "product: $PRODUCT" "kept: $KEPT" > "$ROOT/state/closed"
if [ -f "$PRODUCT/.open-rounds" ]; then
  awk -F'\t' -v dir="$ROOT" '$1 != dir' "$PRODUCT/.open-rounds" > "$PRODUCT/.open-rounds.new" \
    && mv "$PRODUCT/.open-rounds.new" "$PRODUCT/.open-rounds"
fi
echo "The factory of the product has changes that are not committed: read them in $PRODUCT, and commit with the operator's OK."
