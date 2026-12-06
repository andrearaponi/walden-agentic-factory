#!/usr/bin/env bash
# status.test.sh — what bin/status.py says under Attention about the items: a worktree
# that moved after the last review, rounds that keep finding a blocker or a major, a
# finding that nobody owns, a commit that no line of the board follows, and a worktree
# that moved under the command that holds a lock there.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"
new_factory
cp "$F/board/STATUS.md" "$SCRATCH/STATUS.template"

status() { env -u HERDR_ENV "$F/bin/status.py" > "$SCRATCH/status.out" 2>&1; }

# items <item> <feature> <phase> [...]: the Items table of STATUS.md, in the template of the factory.
items() {
  local n=0
  : > "$SCRATCH/rows"
  while [ $# -ge 3 ]; do
    n=$((n + 1))
    # shellcheck disable=SC2016  # the backticks are the table's
    printf '| %d | %s | `%s` | %s | t-implementer | |\n' "$n" "$1" "$2" "$3" >> "$SCRATCH/rows"
    shift 3
  done
  awk -v rows="$SCRATCH/rows" '
    { print }
    /^\| --- / && !done { while ((getline row < rows) > 0) print row; done = 1 }' "$SCRATCH/STATUS.template" > "$F/board/STATUS.md"
}
# say <item> <feature> <line>: a line at the end of the item's board, as an agent writes it.
say() {
  local file="$F/board/$1-$2.md"
  if [ ! -f "$file" ]; then cp "$F/board/_ITEM.md" "$file"; fi
  printf '%s\n' "$3" >> "$file"
}
# forget <item> <feature>: the item's board, empty again.
forget() { rm -f "$F/board/$1-$2.md"; }
sha() { git -C "$1" rev-parse --short HEAD; }
commit() { echo "$2" >> "$1/README"; tgit -C "$1" commit -q -a -m "$2"; }

# A factory without a worktree of any item has prepared none yet, or its round is over: a
# row can name what is not there. In a round that had ended, nine rows still said "ready"
# after their worktrees were removed.
mkdir -p "$F/wt/gone/_main"
items A1 feat-a ready
status
expect_no_grep "a factory with no worktree of an item says nothing of the name in a row" 'no worktree wt/' "$SCRATCH/status.out"

if ! new_repo app feat-a; then fail "a worktree for the item"; finish; fi
APP=$WT

# --- A verdict covers the commits it names ----------------------------------------------

items A1 feat-a ready
reviewed=$(sha "$APP")
say A1 feat-a "DONE A1 review @ app=$reviewed: 0 blocker, 0 major, 2 minor"
status
expect_eq "status.py runs" "$?" "0"
expect_no_grep "a verdict at the commit of the worktree raises nothing" '^  ! A1' "$SCRATCH/status.out"

commit "$APP" "a fix of the minor findings"
status
expect_grep "a commit after the verdict is said" "^  ! A1: app is at $(sha "$APP"), the last review saw $reviewed" "$SCRATCH/status.out"

items A1 feat-a "integrated in wt/app/_integration"
status
expect_grep "an integrated item is checked too" "^  ! A1: app is at $(sha "$APP")" "$SCRATCH/status.out"

items A1 feat-a review
status
expect_no_grep "an item still in review is left alone: its fixes are in progress" '^  ! A1' "$SCRATCH/status.out"

items A1 feat-a ready
say A1 feat-a "DONE A1 delta @ app=$(sha "$APP"): clean"
status
expect_no_grep "a delta pass at the new commit clears it" '^  ! A1' "$SCRATCH/status.out"

# The boards of a round that started before this rule have no commits in their verdicts.
forget A1 feat-a
say A1 feat-a "DONE A1 review: 0 blocker, 0 major, 2 minor"
status
expect_no_grep "a verdict in the old form raises nothing" '^  ! A1' "$SCRATCH/status.out"

# An item with two repositories: the verdict must name both.
if ! new_repo api feat-a; then fail "a second worktree for the item"; finish; fi
API=$WT
forget A1 feat-a
say A1 feat-a "DONE A1 review @ app=$(sha "$APP"): 0 blocker, 0 major, 0 minor"
status
expect_grep "a repository that the verdict does not name is said" '^  ! A1: the last review names no commit of api' "$SCRATCH/status.out"
say A1 feat-a "DONE A1 review @ app=$(sha "$APP") api=$(sha "$API"): 0 blocker, 0 major, 0 minor"
status
expect_no_grep "a verdict that names both repositories raises nothing" '^  ! A1' "$SCRATCH/status.out"
say A1 feat-a "DONE A1 review @ app=$(sha "$APP"), api=$(sha "$API"), web=abcdef1: 0 blocker, 0 major, 0 minor"
status
expect_eq "a verdict that names a worktree which is gone does not stop status.py" "$?" "0"
expect_no_grep "and raises nothing" '^  ! A1' "$SCRATCH/status.out"

# --- Rounds that keep finding a blocker or a major ---------------------------------------

# A second item, with its own worktree: an item in review has one.
if ! new_repo svc feat-c; then fail "a worktree for a second item"; finish; fi
items A1 feat-a ready A3 feat-c review
say A3 feat-c "DONE A3 review @ app=1111111: 0 blocker, 2 major, 1 minor"
say A3 feat-c "DONE A3 fixes"
say A3 feat-c "DONE A3 review @ app=2222222: 1 blocker, 0 major, 0 minor"
status
expect_no_grep "two rounds with a major or a blocker raise nothing" '^  ! A3' "$SCRATCH/status.out"
say A3 feat-c "DONE A3 fixes"
say A3 feat-c "DONE A3 review @ app=3333333: 0 blocker, 1 major, 0 minor"
status
expect_grep "three such rounds in a row are said" '^  ! A3: the last 3 rounds each found a blocker or a major' "$SCRATCH/status.out"
say A3 feat-c "DONE A3 fixes"
say A3 feat-c "DONE A3 review @ app=4444444: 0 blocker, 0 major, 3 minor"
status
expect_no_grep "a round without them ends the count" '^  ! A3' "$SCRATCH/status.out"

# A critical reading of the specification is a round too: it closes with "round 0".
forget A3 feat-c
say A3 feat-c "DONE A3 round 0 @ app=1111111: 0 blocker, 2 major, 1 minor"
say A3 feat-c "DONE A3 round 0 @ app=2222222: 0 blocker, 1 major, 0 minor"
say A3 feat-c "DONE A3 review @ app=3333333: 1 blocker, 0 major, 0 minor"
status
expect_grep "the readings of a specification count among the rounds" '^  ! A3: the last 3 rounds each found a blocker or a major' "$SCRATCH/status.out"
items A1 feat-a ready
forget A1 feat-a
say A1 feat-a "DONE A1 review @ app=$(sha "$APP") api=$(sha "$API"): 0 blocker, 0 major, 0 minor"
say A1 feat-a "DONE A1 round 0 @ app=abcdef1 api=abcdef2: 0 blocker, 0 major, 0 minor"
status
expect_no_grep "a round 0 line is not the verdict that a ready item needs" '^  ! A1' "$SCRATCH/status.out"
items A1 feat-a ready A3 feat-c review

# --- A factory that is paused -------------------------------------------------------------
# Whether somebody works is asked to Herdr: here a stand-in answers that nobody does.

fake_herdr
in_herdr() { HERDR_ENV=1 PATH="$FAKE:$PATH" "$F/bin/status.py" > "$SCRATCH/status.out" 2>&1; }
log() { printf -- '- %s — %s\n' "$1" "$2" >> "$F/board/STATUS.md"; }

items A3 feat-c review
in_herdr
expect_grep "nobody at work and an item open: the orchestrator may have stopped" \
  '^  ! nobody is working, 1 item\(s\) are open and nothing waits on the operator' "$SCRATCH/status.out"
log "2026-11-20 18:00" "factory paused: the budget is reached"
in_herdr
expect_grep "a paused factory says since when" '^  ! the factory is paused since 2026-11-20 18:00' "$SCRATCH/status.out"
expect_no_grep "and the orchestrator is not blamed for it" 'the orchestrator may have stopped' "$SCRATCH/status.out"
log "2026-11-21 09:00" "factory resumed"
in_herdr
expect_no_grep "a factory that resumed is not paused any more" 'the factory is paused' "$SCRATCH/status.out"
expect_grep "and a stall is a stall again" 'the orchestrator may have stopped' "$SCRATCH/status.out"

# --- Times that do not come from the clock ---------------------------------------------------
# An agent that writes the time from memory drifts: in a live round an orchestrator was four
# minutes ahead after four minutes. bin/metrics.py times the round from these lines.

expect_no_grep "a log in the order of the clock is not blamed" 'the clock' "$SCRATCH/status.out"
log "2026-11-21 08:30" "an event written with a time before the line above"
in_herdr
expect_grep "a log that goes back in time is under Attention" \
  '^  ! the log goes back in time: 2026-11-21 09:00, then 2026-11-21 08:30' "$SCRATCH/status.out"
items A3 feat-c review
later=$(python3 -c 'import datetime; print((datetime.datetime.now() + datetime.timedelta(minutes=30)).strftime("%Y-%m-%d %H:%M"))')
log "$later" "an event dated half an hour from now"
in_herdr
expect_grep "a line dated after now is under Attention" "^  ! the log has a line dated $later, which is after now" "$SCRATCH/status.out"
expect_no_grep "and a log in order is not said to go back" 'goes back in time' "$SCRATCH/status.out"

# --- A finding that nobody owns -----------------------------------------------------------------
# In a live round eight findings, all minors and nits, were still open at the pull request:
# "if it wants", "to decide", or nobody at all.

# finding <item> <feature> <id> <severity> <owner> <state>: a row of the Findings table of the board.
finding() {
  local file="$F/board/$1-$2.md"
  if [ ! -f "$file" ]; then cp "$F/board/_ITEM.md" "$file"; fi
  awk -v row="| $3 | $4 | a finding | $5 | $6 |" '{ print } /^\| <round>\.<number> \|/ { print row }' "$file" > "$file.new"
  mv "$file.new" "$file"
}

forget A3 feat-c
items A3 feat-c review
cp "$F/board/_ITEM.md" "$F/board/A3-feat-c.md"
status
expect_no_grep "the row of the template is not a finding" 'have no owner' "$SCRATCH/status.out"
finding A3 feat-c 1.1 major t-implementer open
status
expect_no_grep "a finding with an owner raises nothing" 'have no owner' "$SCRATCH/status.out"
finding A3 feat-c 1.2 minor "" open
finding A3 feat-c 1.3 nit "—" open
finding A3 feat-c 1.4 nit "<the agent that acts>" open
finding A3 feat-c 1.5 minor "" "closed @ abc1234"
status
expect_grep "findings without an owner are said, with their numbers" \
  '^  ! A3: 3 finding\(s\) of its reviews have no owner \(1\.4, 1\.3, 1\.2\)' "$SCRATCH/status.out"
items A3 feat-c ready
status
expect_grep "they are still said when the item is ready: the pull request is next" '^  ! A3: 3 finding' "$SCRATCH/status.out"
items A3 feat-c delivered
status
expect_no_grep "and not once the item is delivered" 'have no owner' "$SCRATCH/status.out"

# --- A commit that no line of the board follows -----------------------------------------------------
# The orchestrator waits on the boards. A worker that commits and ends without its closing line
# leaves a commit that nothing shows: in a live round such waits lasted 27 to 42 minutes.

# ago <minutes> <format>: that time before now, as strftime writes it.
ago() { python3 -c 'import datetime, sys; print((datetime.datetime.now() - datetime.timedelta(minutes=int(sys.argv[1]))).strftime(sys.argv[2]))' "$1" "$2"; }
# commit_at <time> <message>: a commit of the worktree, made at that time.
commit_at() { echo "$2" >> "$APP/README"; GIT_AUTHOR_DATE="$1" GIT_COMMITTER_DATE="$1" tgit -C "$APP" commit -q -a -m "$2"; }

forget A1 feat-a
items A1 feat-a implementation
made=$(ago 20 '%Y-%m-%dT%H:%M:%S')
commit_at "$made" "a task, committed twenty minutes ago"
status
expect_no_grep "an item whose board has no dated line has not started: nothing is said" 'no line of the item' "$SCRATCH/status.out"
say A1 feat-a "- $(ago 40 '%Y-%m-%d %H:%M') t-implementer: task 1 started"
status
expect_grep "a commit that no line of the board follows for 15 minutes is said" \
  "^  ! A1: app is at $(sha "$APP"), committed at $(echo "$made" | cut -c12-16), and no line of the item's board follows it after (19|2[0-9]) minutes" "$SCRATCH/status.out"
expect_eq "once, for the worktree that has it" "$(grep -c 'no line of the item' "$SCRATCH/status.out")" "1"
say A1 feat-a "- $(ago 10 '%Y-%m-%d %H:%M') t-implementer: task 1 complete"
status
expect_no_grep "a line of the board after the commit clears it" 'no line of the item' "$SCRATCH/status.out"
commit_at "$(ago 5 '%Y-%m-%dT%H:%M:%S')" "a fix, committed five minutes ago"
status
expect_no_grep "a commit of the last 15 minutes is work in progress" 'no line of the item' "$SCRATCH/status.out"
forget A1 feat-a
say A1 feat-a "- $(ago 40 '%Y-%m-%d %H:%M') t-implementer: task 1 started"
commit_at "$(ago 20 '%Y-%m-%dT%H:%M:%S')" "a second task, twenty minutes ago"
items A1 feat-a ready
status
expect_no_grep "a ready item is not checked: its last commit is the one the review saw" 'no line of the item' "$SCRATCH/status.out"
items A1 feat-a implementation
log "$(ago 30 '%Y-%m-%d %H:%M')" "factory paused: the night"
in_herdr
expect_no_grep "nor is a paused factory: its commits wait on purpose" 'no line of the item' "$SCRATCH/status.out"

# --- A worktree that moves under the command that holds a lock -------------------------------------
# In a live round a merge moved the head of the integration worktree a minute after the
# end-to-end suite had started there. bin/with-lock.sh keeps the worktree and its commit in
# the journal of the lock, and bin/status.py compares.

rm -f "$SCRATCH/started"
( cd "$APP" && exec "$F/bin/with-lock.sh" e2e --poll 1 -- sh -c "touch '$SCRATCH/started'; exec sleep 60" ) 2> /dev/null &
holder=$!; BG_PIDS="$BG_PIDS $holder"
if ! wait_for "$SCRATCH/started"; then fail "a command holds the lock in the worktree"; finish; fi
before=$(sha "$APP")
status
expect_grep "the lock is shown as held by this factory" '^  e2e: held by this factory' "$SCRATCH/status.out"
expect_no_grep "a worktree that stays at its commit raises nothing" 'while a command holds' "$SCRATCH/status.out"
commit "$APP" "a merge, while the suite runs"
status
expect_grep "a head that moved while the lock is held is said, with both commits" \
  "^  ! wt/app/feat-a moved from $before to $(sha "$APP") while a command holds e2e there" "$SCRATCH/status.out"
pkill -P "$holder" 2> /dev/null; kill "$holder" 2> /dev/null; wait "$holder" 2> /dev/null
status
expect_no_grep "and no longer when the command has ended" 'while a command holds' "$SCRATCH/status.out"

# The journal of a lock, written by hand: the worktree was one commit back when it was taken.
# journal <pid> <factory>: a lock "other" that this process holds, for that factory.
journal() {
  rm -rf "$LOCKS/other.lock"; mkdir -p "$LOCKS/other.lock"
  echo "$1 2026-11-28T10:00:00Z $APP sleep 60" > "$LOCKS/other.lock/owner"
  echo "$2" > "$LOCKS/other.lock/root"
  printf '%s\n%s\n' "$APP" "$(git -C "$APP" rev-parse HEAD~1)" > "$LOCKS/other.lock/head"
}
journal "$$" "$F"
status
expect_grep "a journal of this factory, with a running holder, is read" 'while a command holds other there' "$SCRATCH/status.out"
journal "$$" "$SCRATCH/another-factory"
status
expect_no_grep "a worktree that moved under the lock of another factory is theirs to see" 'while a command holds' "$SCRATCH/status.out"
sh -c 'exit 0' & gone=$!; wait "$gone" 2> /dev/null
journal "$gone" "$F"
status
expect_no_grep "and a holder that is gone runs nothing" 'while a command holds' "$SCRATCH/status.out"
rm -rf "$LOCKS/other.lock"

# --- A Feature cell with a note after the name ------------------------------------------------------
# In a live round three rows of the Items table had "(Walden: <feature>, revision)" after the
# name of the worktree. bin/status.py took the whole cell for the name, found no such worktree,
# and its checks on the worktrees of those items never ran.

# row <item> <feature cell> <phase>: the Items table with that one row, its Feature cell as given.
row() {
  awk -v row="| 1 | $1 | $2 | $3 | t-implementer | |" '
    { print } /^\| --- / && !done { print row; done = 1 }' "$SCRATCH/STATUS.template" > "$F/board/STATUS.md"
}

forget A1 feat-a
row A1 'feat-a (Walden: feat-x, revision)' ready
reviewed=$(sha "$APP")
say A1 feat-a "DONE A1 review @ app=$reviewed api=$(sha "$API"): 0 blocker, 0 major, 0 minor"
commit "$APP" "a fix, after the verdict"
status
expect_grep "the worktree is the name that the cell starts with: a commit after the verdict is said" \
  "^  ! A1: app is at $(sha "$APP"), the last review saw $reviewed" "$SCRATCH/status.out"
# shellcheck disable=SC2016  # the backticks are the cell's
row A1 '`feat-a` (Walden: `feat-x`, revision)' ready
status
expect_grep "and with the names between backticks" "^  ! A1: app is at $(sha "$APP"), the last review saw $reviewed" "$SCRATCH/status.out"

forget A1 feat-a
row A1 'feat-a (Walden: feat-x, revision)' implementation
say A1 feat-a "- $(ago 40 '%Y-%m-%d %H:%M') t-implementer: task 1 started"
commit_at "$(ago 20 '%Y-%m-%dT%H:%M:%S')" "a task, committed twenty minutes ago"
status
expect_grep "so is a commit that no line of the board follows" \
  "^  ! A1: app is at $(sha "$APP"), committed at .* and no line of the item's board follows it" "$SCRATCH/status.out"

# The name of a worktree can have dots and underscores: it is read whole.
if ! new_repo lib feat_b.2; then fail "a worktree with a dot and an underscore in its name"; finish; fi
LIB=$WT
row A2 'feat_b.2 (Walden: feat-b, revision)' ready
reviewed=$(sha "$LIB")
say A2 feat_b.2 "DONE A2 review @ lib=$reviewed: 0 blocker, 0 major, 0 minor"
commit "$LIB" "a fix, after the verdict"
status
expect_grep "a name with a dot and an underscore is read whole" "^  ! A2: lib is at $(sha "$LIB"), the last review saw $reviewed" "$SCRATCH/status.out"

row A1 '—' implementation
status
expect_eq "a cell that names no worktree does not stop status.py" "$?" "0"
expect_no_grep "and nothing is said of a worktree" '^  ! A1' "$SCRATCH/status.out"

# --- A Feature cell that starts with a name no worktree has ------------------------------------------
# The template of STATUS.md once gave the path of the worktrees, wt/<repo>/<name>, where it
# meant their name. In a live round the orchestrator wrote the path: bin/approve.sh read "wt"
# as the name and refused three approvals, and bin/status.py found no worktree and said nothing.

row A1 'wt/app/feat-a (Walden: feat-x, revision)' spec
status
expect_grep "a cell that starts with the path of the worktree is said, with the name that was read" \
  '^  ! A1: its Feature cell starts with "wt", and no worktree wt/<repo>/wt is there' "$SCRATCH/status.out"
expect_grep "with the names that the worktrees of the factory do have" \
  'no worktree wt/<repo>/wt is there \(the factory has feat-a, feat-c, feat_b\.2\)' "$SCRATCH/status.out"
# shellcheck disable=SC2016  # the backticks are the cell's
row A1 '`wt/app/feat-a`' "round 0"
status
expect_grep "and between backticks" '^  ! A1: its Feature cell starts with "wt"' "$SCRATCH/status.out"
row A1 'feat-x (Walden: feat-a, revision)' review
status
expect_grep "so is a name that no worktree has, in any repository" '^  ! A1: its Feature cell starts with "feat-x"' "$SCRATCH/status.out"
expect_eq "once for the item" "$(grep -c 'no worktree wt/' "$SCRATCH/status.out")" "1"
# From its specification until it is integrated, an item has its worktrees.
for phase in spec "round 0" implementation review ready; do
  row A1 'feat-x' "$phase"
  status
  expect_grep "it is said of an item whose phase is $phase" '^  ! A1: its Feature cell starts with "feat-x"' "$SCRATCH/status.out"
done
row A1 'feat-a' review
status
expect_no_grep "the name of a worktree raises nothing" 'no worktree wt/' "$SCRATCH/status.out"
row A2 'feat_b.2' implementation
status
expect_no_grep "a worktree in one repository of several is enough" 'no worktree wt/' "$SCRATCH/status.out"
# Before its preparation an item has no worktree, and after its integration they can be gone.
for phase in queued preparation reproduction "integrated in wt/app/_integration" delivered; do
  row A1 'feat-x' "$phase"
  status
  expect_no_grep "nothing is said of an item whose phase is ${phase%% *}" 'no worktree wt/' "$SCRATCH/status.out"
done

# --- The factory's own checks -------------------------------------------------------------------
# A product has rules that no other product has. A check of the factory's own holds one of
# them without a change to bin/status.py, which comes from the skill.

# check <name> <line> ...: checks/<name>.status.sh with those lines.
check() { local name=$1; shift; mkdir -p "$F/checks"; printf '%s\n' "$@" > "$F/checks/$name.status.sh"; }

items A1 feat-a review
status
expect_no_grep "a factory with no check of its own says nothing of one: the README is not a check" 'check of the factory' "$SCRATCH/status.out"
check lockfile 'echo "wt/app/feat-a changed the lockfile: raise it as a question"' 'echo' 'echo "a second line"'
status
expect_grep "a line that a check prints is under Attention, after the name of the check" \
  '^  ! lockfile: wt/app/feat-a changed the lockfile: raise it as a question$' "$SCRATCH/status.out"
expect_eq "one line for each line it prints, and none for an empty one" "$(grep -c '^  ! lockfile: ' "$SCRATCH/status.out")" "2"
# shellcheck disable=SC2016  # the expressions are the check's own
check where 'echo "$ROOT in $(pwd -P)"'
status
expect_grep "a check runs in the factory folder, and has ROOT" "^  ! where: $F in $F\$" "$SCRATCH/status.out"
check quiet 'true'
status
expect_no_grep "a check that prints nothing says nothing" '^  ! quiet' "$SCRATCH/status.out"

# A check that broke looks like a check that found nothing, unless Attention says it broke.
check broken 'echo "what it saw before it broke"' 'echo "no such tool" >&2' 'exit 3'
status
expect_eq "a check that fails does not stop status.py" "$?" "0"
expect_grep "it is said, with its status and what it wrote to stderr" \
  '^  ! broken: this check of the factory ended with status 3 \(no such tool\)' "$SCRATCH/status.out"
expect_grep "and so is what it printed before" '^  ! broken: what it saw before it broke$' "$SCRATCH/status.out"
# shellcheck disable=SC2016  # the expressions are the check's own
check slow 'sleep 120 & echo $! > "$ROOT/tmp/slow.pid"' 'wait'
began=$(date +%s)
FACTORY_CHECK_SECONDS=1 status
code=$?; took=$(( $(date +%s) - began ))
expect_eq "a check that takes too long does not stop status.py" "$code" "0"
# The check would run for two minutes. A status that comes back within thirty seconds did
# not wait for it: the bound is wide, so that a busy machine does not fail it.
if [ "$took" -lt 30 ]; then pass "status.py goes on at the limit, and does not wait for the check to end"
else fail "status.py goes on at the limit, and does not wait for the check to end" "it took $took seconds"; fi
expect_grep "it is stopped, and said" '^  ! slow: this check of the factory took more than 1 seconds and was stopped' "$SCRATCH/status.out"
expect_grep "and the checks after it still run" '^  ! where: ' "$SCRATCH/status.out"
# On a busy machine the check can be stopped before it has started its command: then there
# is nothing to look for, and that is not a failure of status.py.
started=$(cat "$F/tmp/slow.pid" 2> /dev/null)
if [ -z "$started" ]; then
  printf 'skip  the slow check was stopped before it started its command\n'
else
  gone=no; n=0
  while [ "$n" -lt 60 ]; do
    if ! kill -0 "$started" 2> /dev/null; then gone=yes; break; fi
    n=$((n + 1)); sleep 0.05
  done
  expect_eq "what the check had started is stopped with it" "$gone" "yes"
fi
rm -f "$F/checks/"*.status.sh "$F/tmp/slow.pid"

# What a check prints is not trusted: it can be the name of a file in somebody's branch.
check bytes 'printf "caf\351 changed\n"'
check colour 'printf "\033[31mred\033[0m and a bell\a\n"'
# shellcheck disable=SC2016  # the expressions are the check's own
check many 'n=0; while [ $n -lt 25 ]; do n=$((n + 1)); echo "line $n"; done'
check long 'printf "%0400d\n" 7'
status
expect_eq "a byte that is not UTF-8 in what a check prints does not stop status.py" "$?" "0"
expect_grep "its line is shown, with a mark where the byte was" '^  ! bytes: caf.+ changed$' "$SCRATCH/status.out"
expect_grep "the characters that colour or ring are taken out" '^  ! colour: \[31mred\[0m and a bell$' "$SCRATCH/status.out"
expect_eq "Attention shows the first twenty lines of a check" "$(grep -c '^  ! many: line ' "$SCRATCH/status.out")" "20"
expect_grep "and says how many it does not show" '^  ! many: and 5 more line\(s\), which are not shown' "$SCRATCH/status.out"
long=$(grep '^  ! long: ' "$SCRATCH/status.out")
expect_eq "a line of a check is cut at 300 characters: 299 of its own, and the mark of the cut" \
  "$(printf '%s' "$long" | tr -cd '0' | wc -c | tr -d ' '):${long##*0}" "299:…"
rm -f "$F/checks/"*.status.sh

check flood 'while :; do echo "the same line, again and again and again"; done'
began=$(date +%s)
FACTORY_CHECK_SECONDS=20 status
took=$(( $(date +%s) - began ))
expect_grep "a check that prints without end is stopped at 64 KB, and said" \
  '^  ! flood: this check of the factory printed more than 64 KB and was stopped' "$SCRATCH/status.out"
if [ "$took" -lt 12 ]; then pass "it is stopped by what it printed, long before its time is over"
else fail "it is stopped by what it printed, long before its time is over" "it took $took seconds"; fi
rm -f "$F/checks/"*.status.sh

# A check that leaves a process behind: the process holds the pipes of the check open.
# shellcheck disable=SC2016  # the expressions are the check's own
check leaves 'sleep 60 & echo $! > "$ROOT/tmp/left.pid"' 'echo "said before it ended"'
began=$(date +%s)
FACTORY_CHECK_SECONDS=20 status
took=$(( $(date +%s) - began ))
expect_grep "what a check printed before it ended is shown" '^  ! leaves: said before it ended$' "$SCRATCH/status.out"
expect_no_grep "and the check is not taken as one that was stopped" '^  ! leaves: this check of the factory' "$SCRATCH/status.out"
if [ "$took" -lt 12 ]; then pass "a process that a check left behind is not waited for"
else fail "a process that a check left behind is not waited for" "it took $took seconds"; fi
kill "$(cat "$F/tmp/left.pid" 2> /dev/null)" 2> /dev/null
rm -f "$F/checks/"*.status.sh "$F/tmp/left.pid"

# A signal that ends status.py ends the check that is running, with what the check started.
# shellcheck disable=SC2016  # the expressions are the check's own
check slow 'sleep 120 & echo $! > "$ROOT/tmp/slow.pid"' 'wait'
env -u HERDR_ENV "$F/bin/status.py" > /dev/null 2>&1 &
running=$!
started=""; n=0
while [ -z "$started" ] && [ "$n" -lt 400 ]; do
  started=$(cat "$F/tmp/slow.pid" 2> /dev/null)
  n=$((n + 1)); sleep 0.05
done
kill -TERM "$running" 2> /dev/null; wait "$running" 2> /dev/null
if [ -z "$started" ]; then
  printf 'skip  status.py was not seen to start the slow check\n'
else
  gone=no; n=0
  while [ "$n" -lt 60 ]; do
    if ! kill -0 "$started" 2> /dev/null; then gone=yes; break; fi
    n=$((n + 1)); sleep 0.05
  done
  expect_eq "a signal that ends status.py ends the check too, with what it had started" "$gone" "yes"
  kill "$started" 2> /dev/null
fi
rm -f "$F/checks/"*.status.sh "$F/tmp/slow.pid"

# What is a check, and what it gets.
mkdir "$F/checks/folder.status.sh"
ln -s "$F/checks/nowhere" "$F/checks/link.status.sh"
printf '%s\n' 'echo "a hidden file ran"' > "$F/checks/.hidden.status.sh"
printf '%s\n' 'echo "a delivery check ran"' > "$F/checks/gate.delivery.sh"
check warns 'echo "a warning" >&2'
# shellcheck disable=SC2016  # the expressions are the check's own
check env 'echo "it has $FACTORY_TEST_MARK"'
FACTORY_TEST_MARK="the environment of the caller" status
expect_grep "a folder with the name of a check is said: it did not run" '^  ! folder: checks/folder\.status\.sh is not a file' "$SCRATCH/status.out"
expect_grep "so is a link that leads nowhere" '^  ! link: checks/link\.status\.sh is not a file' "$SCRATCH/status.out"
expect_no_grep "a name that starts with a dot is not run" 'a hidden file ran' "$SCRATCH/status.out"
expect_no_grep "a delivery check is not run by status.py" 'a delivery check ran' "$SCRATCH/status.out"
expect_no_grep "what a check that ends with 0 writes to its standard error is not shown" 'a warning' "$SCRATCH/status.out"
expect_grep "a check has the environment of whoever runs status.py" '^  ! env: it has the environment of the caller$' "$SCRATCH/status.out"
limits=$(cd "$F/bin" && env -u FACTORY_CHECK_SECONDS python3 -B -c '
import importlib.util
spec = importlib.util.spec_from_file_location("status", "status.py")
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)
print(module.CHECK_SECONDS, module.CHECK_BYTES, module.CHECK_LINES)' 2>&1)
expect_eq "a check has 10 seconds, 64 KB and 20 lines, as checks/README.md says" "$limits" "10 65536 20"
expect_grep "checks/README.md says the three" 'has 10 seconds, and 64 KB to print.*first 20 lines' "$F/checks/README.md"
rmdir "$F/checks/folder.status.sh"
rm -f "$F/checks/"*.status.sh "$F/checks/.hidden.status.sh" "$F/checks/gate.delivery.sh"

# The example of checks/README.md, run as it is written.
# example <file>: the code block that follows `checks/<file>`: in the README of the factory.
example() {
  awk -v title="\`checks/$1\`:" '
    $0 == title { wanted = 1; next }
    wanted && /^```bash$/ { inside = 1; next }
    inside && /^```$/ { exit }
    inside { print }' "$F/checks/README.md"
}
example dependencies.status.sh > "$F/checks/dependencies.status.sh"
expect_grep "the README has a status check to copy" 'package\.json' "$F/checks/dependencies.status.sh"
status
expect_no_grep "the example: worktrees that left the manifest alone raise nothing" '^  ! dependencies' "$SCRATCH/status.out"
echo '{"dependencies": {"left-pad": "1.0.0"}}' > "$APP/package.json"
tgit -C "$APP" add package.json; tgit -C "$APP" commit -q -m "a dependency"
status
expect_grep "the example: a worktree that changed the manifest is said, by its path in the factory" \
  '^  ! dependencies: wt/app/feat-a changed package\.json' "$SCRATCH/status.out"
expect_eq "the example: once, for that worktree alone" "$(grep -c '^  ! dependencies' "$SCRATCH/status.out")" "1"

# --- The same facts as data: bin/status.py --json ---------------------------------------------
# A page, or another program, shows the factory without reading the board a second time: the
# text and the data are made from one reading. In one round the whole team waited twelve
# hours, and then nineteen, on a request that only the board had.

# json <expression>: a value of what --json printed last, where `d` is the data.
json() { json_of "$SCRATCH/status.json" "$1"; }
as_data() { env -u HERDR_ENV "$F/bin/status.py" --json > "$SCRATCH/status.json" 2> "$SCRATCH/status.err"; }
in_herdr_as_data() { HERDR_ENV=1 PATH="$FAKE:$PATH" "$F/bin/status.py" --json > "$SCRATCH/status.json" 2> "$SCRATCH/status.err"; }

# Two items on worktrees that are there, without a board of their own: nothing that is said
# of them depends on the minute. The second row is written as an orchestrator writes one.
items J1 feat-a review
# shellcheck disable=SC2016  # the backticks are the table's
printf '%s\n' '| 2 | **J2** | `feat-c` (Walden: other, revision) | **integrated** — @abc1234 | `t-reviewer` | the merge of the operator, then `walden_release` |' > "$SCRATCH/row"
awk -v row="$SCRATCH/row" '{ print } /^\| 1 \| J1 / { while ((getline line < row) > 0) print line }' "$F/board/STATUS.md" > "$SCRATCH/STATUS.new" && cp "$SCRATCH/STATUS.new" "$F/board/STATUS.md"
awk '
  { print }
  /^### Blocking/ { print ""; print "- **7** (2026-11-20 17:00, J1) — for operator: Which contract? Options: A the `old_one`; B the new one. Recommended: A, because nothing else reads it. Risk: low. Waiting behind it: J2"; print "- **10** (2026-11-20 17:05, J2) — for assistant: Merge the ready items. Waiting behind it: J1"; print "- **11** for assistant: no bracket, no item"; print "- **12** (2026-11-20 17:06, J1) — For the assistant: a shape that the field does not name"; print "- **13** (2026-11-20 17:07, J1) — For Operator: the field is read in any case"; print "- **a question whose mark never closes"; print "- a line that is not a question" }
  /^### Non-blocking/ { print ""; print "- **8** (2026-11-20 17:10, J2) — for operator: Which name? Decided by default: A, because the plan has it. Risk: none"; print "- **9** Which colour? Decided by default: blue" }' "$F/board/STATUS.md" > "$SCRATCH/STATUS.new" && cp "$SCRATCH/STATUS.new" "$F/board/STATUS.md"
for n in 1 2 3 4 5 6; do log "2026-11-20 18:0$n" "event number $n"; done
printf '%s\n' "- a line of the log without a time" >> "$F/board/STATUS.md"
# A lock that this factory holds, one of another factory, and a resource that was left dirty.
mkdir -p "$LOCKS/e2e.lock" "$LOCKS/db.lock"
echo "$$ 2026-11-20T18:00:00 $F/wt/app/feat-a pnpm e2e" > "$LOCKS/e2e.lock/owner"
echo "999999 2026-11-20T18:00:00 /somewhere/else/wt/app/feat-z make test" > "$LOCKS/db.lock/owner"
echo "left by 4242 at 2026-11-20T17:00:00: the stack was not put back" > "$LOCKS/stack.dirty"

status
as_data
expect_eq "--json ends as the text does" "$?" "0"
expect_eq "it prints the data and nothing else: what it writes is one JSON object" "$(json 'type(d).__name__')" "dict"
expect_eq "nothing goes to its standard error" "$(cat "$SCRATCH/status.err")" ""
expect_eq "the data says which form it has" "$(json 'd["format"]')" "1"
expect_eq "the folder of the factory" "$(json 'd["factory"]')" "$F"
expect_eq "and the name of its round" "$(json 'd["round"]')" "test round"
# factory.env is a file that a shell reads: the last line that sets a name is the one that counts.
echo 'ROUND="a name that was set again"' >> "$F/factory.env"
as_data
expect_eq "a name that factory.env sets twice is the second one, as for the scripts that read it with a shell" "$(json 'd["round"]')" "a name that was set again"
grep -v '^ROUND="a name that was set again"$' "$F/factory.env" > "$SCRATCH/factory.env" && cp "$SCRATCH/factory.env" "$F/factory.env"
as_data
expect_eq "outside Herdr it says that the agents could not be asked" "$(json 'd["herdr"]')" "false"
expect_eq "and has the team, each agent with its role" "$(json '[[a["name"], a["role"], a["status"]] for a in d["agents"]][:2]')" \
  '[["t-orchestrator", "orchestrator", "?"], ["t-spec", "spec", "?"]]'
expect_eq "an item has its name, its worktrees, its phase, who holds it and what it waits for" "$(json 'd["items"][0]')" \
  '{"feature": "feat-a", "holder": "t-implementer", "item": "J1", "open": true, "over": false, "phase": "review", "step": "review", "waiting_for": "", "worktree": "feat-a"}'
expect_eq "the marks of bold and of code are not in the data, an underscore is, and a note stays in the feature and not in the name of the worktrees" "$(json 'd["items"][1]')" \
  '{"feature": "feat-c (Walden: other, revision)", "holder": "t-reviewer", "item": "J2", "open": false, "over": false, "phase": "integrated — @abc1234", "step": "integrated", "waiting_for": "the merge of the operator, then walden_release", "worktree": "feat-c"}'
expect_eq "the text and the data count the same items" "== Items ($(json '"%d, %d open" % (len(d["items"]), len([i for i in d["items"] if i["open"]]))'))" "$(grep '^== Items' "$SCRATCH/status.out")"
expect_eq "a question has its number, when it was asked, its item, who it is for and its text, whole, with the field in it" "$(json 'd["waiting"]["blocking"][0]')" \
  '{"asked": "2026-11-20 17:00", "audience": "operator", "item": "J1", "number": "7", "text": "for operator: Which contract? Options: A the old_one; B the new one. Recommended: A, because nothing else reads it. Risk: low. Waiting behind it: J2"}'
expect_eq "a question for the assistant says so" "$(json 'd["waiting"]["blocking"][1]')" \
  '{"asked": "2026-11-20 17:05", "audience": "assistant", "item": "J2", "number": "10", "text": "for assistant: Merge the ready items. Waiting behind it: J1"}'
expect_eq "the field is read without a bracket too, and its number and text are as before" "$(json 'd["waiting"]["blocking"][2]')" \
  '{"asked": null, "audience": "assistant", "item": null, "number": "11", "text": "for assistant: no bracket, no item"}'
expect_eq "a wording that is not the field, as the orchestrator wrote in a past round, is for nobody and its text is whole" "$(json 'd["waiting"]["blocking"][3]')" \
  '{"asked": "2026-11-20 17:06", "audience": null, "item": "J1", "number": "12", "text": "For the assistant: a shape that the field does not name"}'
expect_eq "the field is read in any case, the audience is in lower case and the text keeps what the board wrote" "$(json 'd["waiting"]["blocking"][4]')" \
  '{"asked": "2026-11-20 17:07", "audience": "operator", "item": "J1", "number": "13", "text": "For Operator: the field is read in any case"}'
expect_eq "a question that is not written as the template has it is still one: what it lacks is null, and its text is whole" "$(json 'd["waiting"]["blocking"][5]')" \
  '{"asked": null, "audience": null, "item": null, "number": null, "text": "a question whose mark never closes"}'
expect_eq "a line that is not a question is none, in the data as in the text" "$(json 'len(d["waiting"]["blocking"])')" "6"
expect_eq "the text counts the same questions" "$(grep -c '^== Waiting on the operator: 6 blocking, 2 non-blocking$' "$SCRATCH/status.out")" "1"
expect_eq "a choice that was taken by default is among those that do not block, and one without its time has its number" "$(json '[[q["number"], q["asked"], q["item"], q["audience"], q["text"][:25]] for q in d["waiting"]["non_blocking"]]')" \
  '[["8", "2026-11-20 17:10", "J2", "operator", "for operator: Which name?"], ["9", null, null, null, "Which colour? Decided by "]]'
# --for keeps the questions of one audience: in the data and in the text, with the counts of what it shows.
env -u HERDR_ENV "$F/bin/status.py" --json --for assistant > "$SCRATCH/for.json" 2> "$SCRATCH/for.err"
expect_eq "--for assistant ends as the data does" "$?" "0"
expect_eq "--for assistant keeps the questions marked for the assistant, and none that has no field" "$(json_of "$SCRATCH/for.json" '[q["number"] for q in d["waiting"]["blocking"]]')" '["10", "11"]'
expect_eq "and none of those that do not block, when none is for it" "$(json_of "$SCRATCH/for.json" 'd["waiting"]["non_blocking"]')" "[]"
expect_eq "--for does not change the rest of the data" "$(json_of "$SCRATCH/for.json" 'd["format"]')" "1"
env -u HERDR_ENV "$F/bin/status.py" --for operator --json > "$SCRATCH/for.json" 2> "$SCRATCH/for.err"
expect_eq "--for operator keeps the questions for the operator, in blocking and in non-blocking, in either order of the words" \
  "$(json_of "$SCRATCH/for.json" '[[q["number"] for q in d["waiting"]["blocking"]], [q["number"] for q in d["waiting"]["non_blocking"]]]')" '[["7", "13"], ["8"]]'
env -u HERDR_ENV "$F/bin/status.py" --for assistant > "$SCRATCH/for.out" 2>&1
expect_eq "the text under --for counts and lists what it shows" "$(grep -c '^== Waiting on the operator: 2 blocking, 0 non-blocking$' "$SCRATCH/for.out")" "1"
expect_grep "and shows a question of the assistant" '^  10 .*for assistant: Merge the ready items' "$SCRATCH/for.out"
expect_eq "and none of the operator's" "$(grep -c 'Which contract' "$SCRATCH/for.out")" "0"
expect_eq "--for operator keeps the other case of the field in the text list" "$(env -u HERDR_ENV "$F/bin/status.py" --for operator | grep -c 'For Operator: the field')" "1"
env -u HERDR_ENV "$F/bin/status.py" --for nobody > "$SCRATCH/for.out" 2>&1; code=$?
expect_eq "an audience that is neither the operator nor the assistant prints the usage and ends with 2" "$code" "2"
env -u HERDR_ENV "$F/bin/status.py" --for > "$SCRATCH/for.out" 2>&1; code=$?
expect_eq "--for without a value does the same" "$code" "2"
expect_eq "a lock says who holds it, this factory or another" "$(json '[[r["name"], r["state"], r.get("by")] for r in d["resources"]]')" \
  '[["db", "held", "another factory"], ["e2e", "held", "this factory"], ["stack", "dirty", null]]'
expect_eq "with the line of its holder" "$(json 'd["resources"][1]["owner"]')" "$$ 2026-11-20T18:00:00 $F/wt/app/feat-a pnpm e2e"
expect_eq "and a resource that was left dirty has its mark" "$(json 'd["resources"][2]["mark"]')" "left by 4242 at 2026-11-20T17:00:00: the stack was not put back"
expect_eq "the free space of the disk is a number" "$(json 'd["disk_free_gb"] > 0')" "true"
expect_eq "a disk with room is not said: the tests run with a limit of none, whatever the machine has" \
  "$(json 'len([line for line in d["attention"] if "free on disk" in line])')" "0"
# With a limit that no disk has free, the disk is said, in the text and in the data.
FACTORY_LOW_DISK_GB=1000000000 status
expect_grep "a disk that is nearly full is under Attention" '^  ! only [0-9]+ GB free on disk: builds fail when it fills up$' "$SCRATCH/status.out"
FACTORY_LOW_DISK_GB=1000000000 as_data
expect_eq "and in the data" "$(json 'len([line for line in d["attention"] if line.startswith("only ") and line.endswith(" GB free on disk: builds fail when it fills up")])')" "1"
status
as_data
expect_eq "the last events are the five that the text shows, each with its time" "$(json '[[e["at"], e["text"]] for e in d["events"]]')" \
  '[["2026-11-20 18:03", "event number 3"], ["2026-11-20 18:04", "event number 4"], ["2026-11-20 18:05", "event number 5"], ["2026-11-20 18:06", "event number 6"], [null, "a line of the log without a time"]]'
expect_eq "a factory that is not paused says so" "$(json 'd["paused_since"]')" "null"
expect_eq "what needs attention is the same in the text and in the data, in the same order" "$(json '"\n".join(d["attention"])')" "$(sed -n 's/^  ! //p' "$SCRATCH/status.out")"
expect_eq "and there is something to compare: the dirty resource and the check of the factory are there" \
  "$(json 'len([m for m in d["attention"] if m.startswith("stack was left dirty") or m.startswith("dependencies: ")])')" "2"

# Inside Herdr: an agent at work, one blocked, one free, and one whose name another pane has.
printf 't-orchestrator\tw1:p1\nt-spec\tw1:p2\nt-implementer\tw1:p3\nt-reviewer\tw1:p4\n' > "$F/state/panes.tsv"
# shellcheck disable=SC2016  # the dollars are those of the stand-in
printf '%s\n' '#!/bin/sh' 'if [ "$1 $2" = "agent list" ]; then' \
  '  echo '"'"'{"result": {"agents": [{"name": "t-orchestrator", "pane_id": "w1:p1", "agent_status": "working"}, {"name": "t-spec", "pane_id": "w1:p2", "agent_status": "blocked"}, {"name": "t-implementer", "pane_id": "w1:p3", "agent_status": "idle"}, {"name": "t-reviewer", "pane_id": "w9:p9", "agent_status": "working"}]}}'"'"'' \
  '  exit 0' 'fi' 'exit 1' > "$FAKE/herdr"
log "2026-11-20 18:07" "factory paused: the budget is reached"
in_herdr
in_herdr_as_data
expect_eq "inside Herdr the data says so" "$(json 'd["herdr"]')" "true"
expect_eq "each agent has its state, and one that does not run has none of Herdr" "$(json '{a["name"]: a["status"] for a in d["agents"]}')" \
  '{"t-implementer": "idle", "t-implementer2": "not running", "t-orchestrator": "working", "t-reviewer": "not running", "t-spec": "blocked"}'
expect_eq "a name that another agent of the session has says in which pane" "$(json '[[a["name"], a["taken_by_pane"]] for a in d["agents"] if "taken_by_pane" in a]')" '[["t-reviewer", "w9:p9"]]'
expect_eq "a factory that is paused says since when" "$(json 'd["paused_since"]')" "2026-11-20 18:07"
expect_eq "what needs attention is the same in both, inside Herdr too" "$(json '"\n".join(d["attention"])')" "$(sed -n 's/^  ! //p' "$SCRATCH/status.out")"
expect_eq "the agent that is blocked and the name that is taken are among it" \
  "$(json 'len([m for m in d["attention"] if m.startswith("t-spec is blocked") or m.startswith("t-reviewer: another agent")])')" "2"
expect_grep "the text is as it was: the agents with their notes" '^  t-implementer +implementer +idle  \(free\)$' "$SCRATCH/status.out"
expect_grep "and the name that is taken" '^  t-reviewer +reviewer +not running  <- the name is used by another agent, in pane w9:p9$' "$SCRATCH/status.out"

# An argument that it does not have is a mistake of the caller, with --json too.
env -u HERDR_ENV "$F/bin/status.py" --json --more > "$SCRATCH/status.json" 2>&1
expect_eq "--json takes nothing that it does not know" "$?" "2"
rm -rf "$LOCKS/e2e.lock" "$LOCKS/db.lock" "$LOCKS/stack.dirty"

# --- Another folder: --factory -------------------------------------------------------------------
# bin/view.py shows several factories on one page, and reads each of them with the script
# that it has: a folder that an older skill made has no --json of its own.

OTHER="$SCRATCH/other-factory"
"$SKILL/scripts/factory-init.sh" "$OTHER" --name "another round" --prefix o > /dev/null 2>&1
grep -v '^LOCK_DIR=' "$OTHER/factory.env" > "$SCRATCH/other.env" && printf 'LOCK_DIR="%s"\n' "$LOCKS" >> "$SCRATCH/other.env" && cp "$SCRATCH/other.env" "$OTHER/factory.env"
# shellcheck disable=SC2016  # the dollar is the check's
printf '%s\n' 'echo "ran in $ROOT, from $(pwd -P)"' > "$OTHER/checks/where.status.sh"
# shellcheck disable=SC2016  # the backticks are the table's
awk -v row='| 1 | Z1 | `feat-z` | spec | o-spec | |' '{ print } /^\| --- / && !done { print row; done = 1 }' "$OTHER/board/STATUS.md" > "$SCRATCH/other.STATUS" && cp "$SCRATCH/other.STATUS" "$OTHER/board/STATUS.md"
env -u HERDR_ENV "$F/bin/status.py" --json --factory "$OTHER" > "$SCRATCH/status.json" 2> "$SCRATCH/status.err"
expect_eq "--factory reads another factory folder with this script" "$?" "0"
expect_eq "the data is of that folder: its path, its round and its team" "$(json '[d["factory"], d["round"], d["agents"][0]["name"]]')" \
  "[\"$OTHER\", \"another round\", \"o-orchestrator\"]"
expect_eq "and its board, not the one of the folder that the script is in" "$(json '[[item["item"], item["holder"]] for item in d["items"]]')" '[["Z1", "o-spec"]]'
expect_eq "the checks of that factory run in it, as its own status.py runs them" "$(json 'd["attention"]')" "[\"where: ran in $OTHER, from $OTHER\"]"
env -u HERDR_ENV "$F/bin/status.py" --factory "$OTHER" > "$SCRATCH/status.out" 2>&1
expect_grep "the text reads that folder too" '^  o-orchestrator +orchestrator ' "$SCRATCH/status.out"
( cd "$SCRATCH" && env -u HERDR_ENV "$F/bin/status.py" --json --factory other-factory > "$SCRATCH/status.json" 2> "$SCRATCH/status.err" )
expect_eq "a folder that is named from where the caller is has its whole path in the data" "$(json 'd["factory"]')" "$OTHER"
env -u HERDR_ENV "$F/bin/status.py" --factory "$SCRATCH/nowhere" > "$SCRATCH/status.out" 2>&1
expect_eq "a folder that is not a factory folder is refused" "$?" "1"
expect_grep "and it says why" 'nowhere is not a factory folder: it has no team\.tsv' "$SCRATCH/status.out"
env -u HERDR_ENV "$F/bin/status.py" --json --factory > "$SCRATCH/status.out" 2>&1
expect_eq "--factory without a folder is a mistake of the caller" "$?" "2"

# --- Stale held locks: FACTORY_LOCK_STALE_MIN ---------------------------------------------------

mkdir -p "$LOCKS/slow.lock" "$LOCKS/fresh.lock" "$LOCKS/unsigned.lock"
echo "$$ 2026-11-20T18:00:00Z $F cargo test" > "$LOCKS/slow.lock/owner"
echo "$$ $(date -u +%FT%TZ) $F cargo build" > "$LOCKS/fresh.lock/owner"
FACTORY_LOCK_STALE_MIN=15 status
expect_grep "a lock held past FACTORY_LOCK_STALE_MIN is under Attention" \
  "^  ! slow has been held for [0-9]+ minutes \(pid $$\): check whether the command is hung$" "$SCRATCH/status.out"
expect_no_grep "a freshly taken lock is not flagged" '^  ! fresh has been held for' "$SCRATCH/status.out"
expect_no_grep "an unsigned lock is not flagged as hung" '^  ! unsigned has been held for' "$SCRATCH/status.out"
FACTORY_LOCK_STALE_MIN=15 as_data
expect_eq "the stale lock warning appears in --json too" \
  "$(json 'len([m for m in d["attention"] if m.startswith("slow has been held for ")])')" "1"
FACTORY_LOCK_STALE_MIN=0 status
expect_no_grep "FACTORY_LOCK_STALE_MIN=0 disables the stale lock warning" '^  ! slow has been held for' "$SCRATCH/status.out"
rm -rf "$LOCKS/slow.lock" "$LOCKS/fresh.lock" "$LOCKS/unsigned.lock"

finish
