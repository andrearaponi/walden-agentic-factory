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
# Then it looks at the worktrees of wt/. A worktree is not needed any more when nothing in
# it is uncommitted, its item is over on the board, and the base branch of its repository
# has its work: all its commits or, after a squash, what they change, so that merging it
# into the base would change nothing. Every other worktree is listed with what keeps it.
# _main and _integration are needed while an item of the board is not over. The base is
# the default branch of the remote, fetched first when the remote answers.
#
# --remove-merged removes the worktrees that are not needed, each with its branch when git
# agrees that the branch is merged. What git ignores in a worktree goes with it, a file of
# local settings as much as a build: the list names it first. Nothing is removed while an
# agent of this factory is running. Removing is the operator's decision: show them the
# list, and remove after their OK.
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
# The factory of a product is shared: a round of somebody else may have this name.
if [ -n "$(find "$KEPT" -mindepth 1 -maxdepth 1 2> /dev/null | head -n 1)" ]; then
  mine=""
  if [ -f "$ROOT/state/closed" ]; then mine=$(sed -n 's/^kept: //p' "$ROOT/state/closed" | head -n 1); fi
  if [ "$mine" != "$KEPT" ]; then
    die "$KEPT is already there, and this folder did not make it: another round of the product has the name \"$ROUND\". Give this round a name of its own, ROUND in factory.env, and run this again. If an earlier run of this script left it there, remove it first"
  fi
fi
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

# --- What the board and Herdr say --------------------------------------------------------------

# board_facts: one fact per line, its cells separated by tabs.
#   item <name of its worktrees> <item, and its phase>   an item of the board that is not over
#   herdr yes|no                                         whether the agents could be seen
#   agents <names>                                       the agents of this factory that are running
# The phases in which an item is over are those of bin/status.py. An agent is of this
# factory when state/panes.tsv has its name with the pane that Herdr gives for it.
board_facts() {
  python3 - "$ROOT" <<'PY'
import json, os, re, subprocess, sys
root = sys.argv[1]
OVER = ("delivered", "merged", "done", "dropped")
section = ""
try:
    with open(os.path.join(root, "board", "STATUS.md"), encoding="utf-8", errors="replace") as handle:
        lines = handle.read().splitlines()
except OSError:
    lines = []
for line in lines:
    if line.startswith("## "):
        section = line[3:].strip().lower()
        continue
    if section != "items" or not line.startswith("|"):
        continue
    cells = [cell.strip() for cell in line.strip().strip("|").split("|")]
    if len(cells) < 4 or cells[1].lower() == "item" or set("".join(cells)) <= set("-: "):
        continue
    phase = re.sub(r"[*`_]", "", cells[3]).strip()
    if phase.lower().startswith(OVER):
        continue
    words = phase.split()
    where = "at " + " ".join(words[:2] if phase.lower().startswith("round 0") else words[:1]) if words else "without a phase"
    name = re.match(r"[A-Za-z0-9._-]+", re.sub(r"[*`]", "", cells[2]).strip())
    print("item\t%s\t%s %s" % (name.group(0) if name else "", re.sub(r"[*`\t]", "", cells[1]).strip(), where))

live = None
if os.environ.get("HERDR_ENV") == "1":
    try:
        answer = subprocess.run(["herdr", "agent", "list"], capture_output=True, text=True, timeout=20)
        live = {agent["name"]: agent.get("pane_id")
                for agent in (json.loads(answer.stdout).get("result", {}).get("agents") or []) if agent.get("name")}
    except (OSError, ValueError, AttributeError, TypeError, KeyError, subprocess.SubprocessError):
        live = None
if live is None:
    print("herdr\tno")
else:
    print("herdr\tyes")
    recorded = {}
    try:
        with open(os.path.join(root, "state", "panes.tsv"), encoding="utf-8", errors="replace") as handle:
            for line in handle:
                parts = line.rstrip("\n").split("\t")
                if len(parts) >= 2:
                    recorded[parts[0]] = parts[1]
    except OSError:
        pass
    running = sorted(name for name, pane in live.items() if recorded.get(name) == pane)
    if running:
        print("agents\t%s" % ", ".join(running))
PY
}
facts_read=yes
facts=$(board_facts) || facts_read=no
fact() { printf '%s\n' "$facts" | awk -F'\t' -v kind="$1" '$1 == kind { print $2; exit }'; }
# in_flight <name of a worktree>: its item and the phase of it, when the board has it and it is not over.
in_flight() { printf '%s\n' "$facts" | awk -F'\t' -v name="$1" '$1 == "item" && $2 == name { print $3; exit }'; }
open_items=$(printf '%s\n' "$facts" | awk -F'\t' '$1 == "item" { n++ } END { print n + 0 }')
running=$(fact agents)
seen=$(fact herdr)

# --- What the round leaves on the machine ----------------------------------------------------

fetched=""
left=0; removed=0; unneeded=0
for wt in "$ROOT"/wt/*/*; do
  if [ ! -d "$wt" ]; then continue; fi
  shown=${wt#"$ROOT"/}
  name=$(basename "$wt")
  # A folder inside a repository answers git too: a worktree is the top of its own tree.
  top=$(git -C "$wt" rev-parse --show-toplevel 2> /dev/null || true)
  if [ -z "$top" ] || [ "$(cd "$top" 2> /dev/null && pwd -P)" != "$(cd "$wt" && pwd -P)" ]; then
    echo "  $shown: stays. It is not a git worktree"
    left=$((left + 1)); continue
  fi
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
  if ! state=$(git -C "$wt" status --porcelain 2> /dev/null); then
    echo "  $shown: stays. git status failed in it"
    left=$((left + 1)); continue
  fi
  dirty=$(printf '%s' "$state" | grep -c . || true)
  ahead=$(git -C "$wt" rev-list --count "$base..HEAD" 2> /dev/null || echo "?")
  # After a squash the base has the work and not the commits: merging them changes nothing.
  squashed=no
  if [ "$ahead" != 0 ] && [ "$ahead" != "?" ]; then
    if merged=$(git -C "$wt" merge-tree --write-tree "$base" HEAD 2> /dev/null) && [ -n "$merged" ] \
       && [ "$(printf '%s\n' "$merged" | sed -n '1p')" = "$(git -C "$wt" rev-parse -q --verify "$base^{tree}" 2> /dev/null)" ]; then
      squashed=yes
    fi
  fi
  has=""
  if [ "$ahead" != 0 ] && [ "$squashed" = no ]; then has="$ahead commit(s) that $base does not have"; fi
  if [ "$dirty" != 0 ]; then has="${has:+$has, and }$dirty path(s) that are not committed"; fi
  board=""
  case "$name" in
    _*) if [ "$open_items" != 0 ]; then board="The board has $open_items item(s) that are not over"; fi ;;
    *) flight=$(in_flight "$name"); if [ -n "$flight" ]; then board="On the board its item, $flight, is not over"; fi ;;
  esac
  if [ -n "$has" ] || [ -n "$board" ]; then
    echo "  $shown: stays. ${has:+It has $has${board:+. }}$board"
    left=$((left + 1)); continue
  fi
  unneeded=$((unneeded + 1))
  if [ "$ahead" = 0 ]; then
    what="Everything in it is in $base"
  else
    what="Its $ahead commit(s) are not in $base, which has their work: merging them into it changes nothing"
  fi
  ignored=$(git -C "$wt" status --porcelain --ignored 2> /dev/null | awk '/^!! / { n++; if (n <= 6) { sub(/^!! /, ""); sub(/\/$/, ""); list = list (list ? ", " : "") $0 } }
    END { if (n > 6) list = list ", and " (n - 6) " more"; print list }')
  if [ -n "$ignored" ]; then what="$what. What git ignores in it goes with it: $ignored"; fi
  if [ "$REMOVE" = 0 ] || [ -n "$running" ] || [ "$facts_read" = no ]; then
    echo "  $shown: not needed any more. $what"
    continue
  fi
  branch=$(git -C "$wt" symbolic-ref -q --short HEAD 2> /dev/null || true)
  main=$(git -C "$wt" worktree list --porcelain 2> /dev/null | sed -n '1s/^worktree //p')
  if [ -z "$main" ] || ! git -C "$main" worktree remove "$wt" > /dev/null 2>&1; then
    echo "  $shown: not needed any more, and git did not remove it: remove it by hand. $what"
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
if [ "$unneeded" -gt 0 ] && [ "$REMOVE" = 0 ]; then
  echo "  $unneeded worktree(s) can go: show this list to the operator, and after their OK run this again with --remove-merged"
elif [ "$unneeded" -gt 0 ] && [ "$facts_read" = no ]; then
  echo "  nothing was removed: the board and the agents of this factory could not be read"
elif [ "$unneeded" -gt 0 ] && [ -n "$running" ]; then
  echo "  nothing was removed: agents of this factory are running ($running). Bring the team down, bin/agents.py down, and run this again"
elif [ "$REMOVE" = 1 ] && [ "$seen" != yes ]; then
  echo "  Herdr is not reachable from here: whether an agent of this factory is running was not checked"
fi

# --- The round is closed ------------------------------------------------------------------------

mkdir -p "$ROOT/state"
printf '%s\n' "closed: $(date '+%Y-%m-%d %H:%M')" "product: $PRODUCT" "kept: $KEPT" > "$ROOT/state/closed"
if [ -f "$PRODUCT/.open-rounds" ]; then
  awk -F'\t' -v dir="$ROOT" '$1 != dir' "$PRODUCT/.open-rounds" > "$PRODUCT/.open-rounds.new" \
    && mv "$PRODUCT/.open-rounds.new" "$PRODUCT/.open-rounds"
fi
echo "The factory of the product has changes that are not committed: read them in $PRODUCT, and commit with the operator's OK."
