#!/usr/bin/env bash
# approve.sh — approve a phase of a Walden specification, after the reviewer has read it.
#
#   bin/approve.sh <feature> <phase> [<worktree>]
#
# <phase> is requirements, design or tasks. <worktree> is the worktree of the item,
# wt/<repo>/<name>: without it, the folder this is run from.
#
# An approval reads a text. When the reviewer's critical reading (round 0) comes after it,
# every blocker and every major changes the approved text, and the approval is given
# again: in each of two rounds that happened three times. So a design and a task plan are
# approved here, and only when:
#   - the board of the item has the closing line of a round 0:
#     "DONE <item> round 0 @ <repo>=<sha>: <n> blocker, <n> major, <n> minor";
#   - the last such line found no blocker and no major;
#   - the specification up to that phase is committed, and below the front matter each
#     document is the text at the commit that the line names: the requirements and the
#     design for a design, and the tasks too for a task plan. Walden rewrites the front
#     matter at every gate, so the commit of an approval or of a merge asks for no new
#     reading. A changed sentence does, also in the requirements: the reviewer read the
#     design against them.
# Then it runs `walden review approve <feature> --phase <phase>` in the worktree. It
# commits nothing: the spec agent commits the approval.
#
# The requirements are approved as they are: the reviewer reads them with the design.
#
# The item is the row of board/STATUS.md, "## Items", whose Feature cell starts with the
# name of the worktree's folder. Its board is board/<item>-*.md. A revision can have a
# Walden feature of another name than its worktree: the feature is the first argument.
# Exit status: 0 approved, 1 refused here or by Walden, 2 it could not check.
# It cannot tell who wrote a line of a board, and it does not stop a bare
# `walden review approve`.
set -uo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
usage() { awk 'NR > 1 && /^#/ { sub(/^# ?/, ""); print; next } NR > 1 { exit }' "$0"; }

case "${1:-}" in
  -h|--help) usage; exit 0 ;;
  '') usage >&2; exit 2 ;;
esac
FEATURE=$1; PHASE=${2:-}; WT=${3:-$PWD}
if [ $# -gt 3 ]; then echo "approve: one feature, one phase and one worktree" >&2; exit 2; fi
case "$FEATURE" in
  -*|*/*) echo "approve: the first argument is the Walden feature" >&2; exit 2 ;;
esac
case "$PHASE" in
  requirements) WHAT="the requirements" ;;
  design) WHAT="the design" ;;
  tasks) WHAT="the task plan" ;;
  *) echo "approve: the phase is requirements, design or tasks" >&2; exit 2 ;;
esac

# Telemetry, when the factory has it and it is enabled: one span for this call, written when it
# ends, with the status it ends with (bin/telemetry-hook.sh). A refusal sets its reason once.
_telemetry_on=0
TOP=""; _telemetry_reason=""; _telemetry_t0=""; _telemetry_id=""
approve_span() {
  local status=$1 st=error outcome=unchecked sha=""
  if [ "$_telemetry_on" != 1 ]; then return 0; fi
  case "$status" in 0) st=ok; outcome=approved ;; 1) outcome=refused ;; esac
  local -a fields=("start=$_telemetry_t0" "id=$_telemetry_id" "status=$st" "s:walden.feature=$FEATURE"
    "s:walden.phase=$PHASE" "i:exit_code=$status" "s:approve.outcome=$outcome")
  if [ -n "$_telemetry_reason" ]; then fields+=("s:approve.reason=$_telemetry_reason"); fi
  if [ -n "$TOP" ]; then
    sha=$(git -C "$TOP" rev-parse HEAD 2> /dev/null || true)
    fields+=("item-of=$TOP" "s:worktree=$TOP")
    if [ -n "$sha" ]; then fields+=("s:commit_sha=$sha"); fi
  fi
  telemetry_emit span walden.approve "${fields[@]}"
}
if [ -f "$ROOT/bin/telemetry-hook.sh" ]; then
  # shellcheck disable=SC1091
  . "$ROOT/bin/telemetry-hook.sh"
  telemetry_on
  telemetry_now _telemetry_t0 _telemetry_id
  trap 'approve_span $?' EXIT
fi

cd "$WT" 2> /dev/null || { echo "approve: no directory $WT" >&2; exit 2; }
TOP=$(git rev-parse --show-toplevel 2> /dev/null) || { echo "approve: $WT is not in a git worktree" >&2; exit 2; }
cd "$TOP" || exit 2
TOP=$(pwd -P)
# The worktree of an item is wt/<repo>/<name> of this factory. On macOS the folder of the
# factory can be reached through a link: compare the real paths.
WTS=$(cd "$ROOT/wt" 2> /dev/null && pwd -P) || { echo "approve: this factory has no wt/" >&2; exit 2; }
case "$TOP" in
  "$WTS"/*/*/*) echo "approve: $TOP is not the worktree of an item (wt/<repo>/<name>)" >&2; exit 2 ;;
  "$WTS"/*/*) ;;
  *) echo "approve: $TOP is not a worktree of this factory (wt/<repo>/<name>)" >&2; exit 2 ;;
esac
REPO=$(basename "$(dirname "$TOP")")
NAME=$(basename "$TOP")
case "$NAME" in
  _*) echo "approve: wt/$REPO/$NAME is not the worktree of an item: no specification is approved there" >&2; exit 2 ;;
esac
HEAD_SHA=$(git rev-parse --short HEAD 2> /dev/null) || { echo "approve: $TOP has no commit" >&2; exit 2; }
SPEC=".walden/specs/$FEATURE"
# What round 0 must have read: the phase, and the phases it rests on.
case "$PHASE" in
  requirements) DOCS="requirements" ;;
  design) DOCS="requirements design" ;;
  tasks) DOCS="requirements design tasks" ;;
esac
for doc in $DOCS; do
  if [ ! -f "$SPEC/$doc.md" ]; then echo "approve: wt/$REPO/$NAME has no $SPEC/$doc.md" >&2; exit 2; fi
done
if ! command -v walden > /dev/null 2>&1; then echo "approve: no walden in PATH" >&2; exit 2; fi

# ere <text>: the text as an extended regular expression that matches only itself.
ere() { printf '%s' "$1" | sed 's/[][(){}.*+?^$|\\]/\\&/g'; }
# body: a document without its front matter. A front matter that never closes is no front
# matter: the file is taken whole.
body() {
  awk '
    { line[NR] = $0 }
    NR == 1 && /^---[[:space:]]*$/ { opened = 1 }
    opened && !closed && NR > 1 && /^---[[:space:]]*$/ { closed = NR }
    END { for (i = (closed ? closed + 1 : 1); i <= NR; i++) print line[i] }'
}
refuse() {
  if [ -z "$_telemetry_reason" ]; then _telemetry_reason=$1; fi
  printf 'REFUSED %s\n' "$1"; shift
  local more
  for more in "$@"; do printf '  %s\n' "$more" | cut -c1-240; done
  echo "approve: $FEATURE $PHASE was not approved"
  exit 1
}

if [ "$PHASE" != requirements ]; then
  # --- The item and its board ----------------------------------------------------------------

  STATUS="$ROOT/board/STATUS.md"
  ITEM=$(awk -F'|' -v name="$NAME" '
    /^## / { inside = ($0 ~ /^## Items[[:space:]]*$/); next }
    inside && /^\|/ {
      item = $3; feature = $4
      gsub(/[`*]/, "", item); gsub(/[`*]/, "", feature)
      gsub(/^[[:space:]]+|[[:space:]]+$/, "", item); sub(/^[[:space:]]+/, "", feature)
      if (match(feature, /^[A-Za-z0-9._-]+/) && substr(feature, 1, RLENGTH) == name) { print item; exit }
    }' "$STATUS" 2> /dev/null)
  case "$ITEM" in
    '') echo "approve: no row of board/STATUS.md, \"## Items\", has a Feature cell that starts with $NAME, the name of this worktree: the orchestrator writes the row when it prepares the item, and bin/status.py says when a cell names no worktree" >&2; exit 2 ;;
    *[!A-Za-z0-9._-]*) echo "approve: the item of $NAME in board/STATUS.md is \"$ITEM\": an item is letters, digits, dots and hyphens" >&2; exit 2 ;;
  esac
  boards=()
  for file in "$ROOT/board/$ITEM"-*.md "$ROOT/board/$ITEM".*.md; do
    if [ -f "$file" ]; then boards+=("$file"); fi
  done
  if [ ${#boards[@]} -eq 0 ]; then echo "approve: item $ITEM has no board (board/$ITEM-*.md)" >&2; exit 2; fi

  # --- The text is committed -------------------------------------------------------------------

  for doc in $DOCS; do
    if ! git cat-file -e "HEAD:$SPEC/$doc.md" 2> /dev/null; then
      refuse "$SPEC/$doc.md is not committed: the reviewer reads a commit" "Commit it, and hand $ITEM to the reviewer."
    fi
    if ! cmp -s <(git show "HEAD:$SPEC/$doc.md" | body) <(body < "$SPEC/$doc.md"); then
      refuse "$SPEC/$doc.md has text that is not committed: the reviewer reads a commit" "Commit it, and hand $ITEM to the reviewer."
    fi
  done

  # --- The reviewer's last round 0 ------------------------------------------------------------

  LINE=$(cat "${boards[@]}" | grep -E "(^|[^[:alnum:]_])DONE[[:space:]]+$(ere "$ITEM")[[:space:]]+round 0[[:space:]]+@" | tail -n 1)
  if [ -z "$LINE" ]; then
    refuse "no round 0: the board of $ITEM has no line \"DONE $ITEM round 0 @ $REPO=<sha>: <n> blocker, <n> major, <n> minor\"" \
      "The reviewer reads $WHAT before it is approved: hand it $ITEM at $REPO=$HEAD_SHA."
  fi
  FOUND=$(printf '%s\n' "$LINE" | sed -n -E 's/.*round 0[[:space:]]+@[^:]*:[[:space:]]*([0-9]+) blocker, ([0-9]+) major, ([0-9]+) minor.*/\1 \2/p')
  if [ -z "$FOUND" ]; then
    refuse "the last round 0 line of $ITEM does not say what it found (<n> blocker, <n> major, <n> minor)" "$LINE"
  fi
  blockers=${FOUND% *}; majors=${FOUND#* }
  if [ "$blockers" -gt 0 ] || [ "$majors" -gt 0 ]; then
    refuse "the last round 0 of $ITEM found $blockers blocker and $majors major" "$LINE" \
      "They go back to the spec agent. The reviewer then reads the correction, and ends with a new round 0 line."
  fi
  SHA=$(printf '%s\n' "$LINE" | sed -E 's/.*round 0[[:space:]]+@//; s/:.*//' | tr ',' ' ' | tr ' ' '\n' |
    sed -n -E "s/^$(ere "$REPO")=([0-9a-fA-F]{7,40})\$/\\1/p" | tail -n 1)
  if [ -z "$SHA" ]; then
    refuse "the last round 0 of $ITEM names no commit of $REPO" "$LINE"
  fi
  if ! git cat-file -e "$SHA^{commit}" 2> /dev/null; then
    refuse "the last round 0 of $ITEM names $SHA, which is not a commit of $REPO" "$LINE"
  fi

  # --- The text is the one that round 0 read ------------------------------------------------

  for doc in $DOCS; do
    if ! git cat-file -e "$SHA:$SPEC/$doc.md" 2> /dev/null; then
      refuse "round 0 at $SHA did not read $SPEC/$doc.md: that commit does not have it" \
        "The reviewer reads $WHAT before it is approved: hand it $ITEM at $REPO=$HEAD_SHA."
    fi
    if ! cmp -s <(git show "$SHA:$SPEC/$doc.md" | body) <(body < "$SPEC/$doc.md"); then
      changed=$(diff <(git show "$SHA:$SPEC/$doc.md" | body) <(body < "$SPEC/$doc.md") | grep -E '^[<>]' | head -n 4)
      if [ -z "$_telemetry_reason" ]; then _telemetry_reason="$SPEC/$doc.md changed after round 0: below its front matter it is not the text at $SHA"; fi
      printf 'REFUSED %s\n' "$SPEC/$doc.md changed after round 0: below its front matter it is not the text at $SHA"
      printf '%s\n' "$changed" | sed -e 's/^/  /' | cut -c1-240
      echo "  The reviewer reads what changed, and ends with a round 0 line at $REPO=$HEAD_SHA."
      echo "approve: $FEATURE $PHASE was not approved"
      exit 1
    fi
  done
  echo "approve: $ITEM: round 0 at $REPO=$SHA found no blocker and no major, and read the text of: $DOCS"
fi

walden review approve "$FEATURE" --phase "$PHASE"
status=$?
if [ "$status" -ne 0 ]; then
  echo "approve: walden did not approve $WHAT of $FEATURE (status $status)" >&2
  exit 1
fi
echo "approve: $WHAT of $FEATURE approved in wt/$REPO/$NAME @ $HEAD_SHA. Nothing was committed: the spec agent commits the approval."
