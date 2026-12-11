#!/usr/bin/env bash
# with-lock.sh — run a command while holding one of the machine's exclusive resources.
#
#   bin/with-lock.sh <resource> [--timeout SECONDS] [--run-timeout SECONDS] [--poll SECONDS] -- <command...>
#   bin/with-lock.sh <resource> --recover
#   bin/with-lock.sh <resource> --clear
#
# Some things exist once per machine: an end-to-end stack with its ports and image tags,
# a device, a licence seat. Two agents using one at the same time produce failures that
# look like bugs. This wrapper lets one command at a time hold <resource>:
#   1. it waits for the lock of <resource>;
#   2. it sources hooks/<resource>.pre.sh, if present: export what the command needs and
#      save the shared state the command is going to overwrite, in the folder $LOCK_STATE;
#   3. it runs the command;
#   4. whatever the outcome, it sources hooks/<resource>.post.sh, if present, to put the
#      shared state back, and releases the lock.
# It exits with the command's own exit status; its messages go to stderr, so the output of
# the command stays clean for proofs that match on it.
#
# The limits. --timeout, --poll and --run-timeout take whole seconds (--poll at least 1): any
# other value exits 2 before the lock is taken. --timeout 0 (the default) waits without limit
# for the lock; when the limit passes it exits 75 without running the command. A call gives up
# within one try of its limit, whatever --poll is: each sleep is at most the time left.
# --run-timeout 0 (the default) lets the command run without limit. With a limit, the command
# runs in a process group of its own; when the limit passes the wrapper ends the whole group,
# so a child of the command cannot outlive it: SIGTERM, then SIGKILL after 5s. It then runs the
# post hook, logs a timed-out incident, releases the lock cleanly, and exits 124. A SIGTERM,
# SIGINT or SIGHUP sent to the wrapper ends the group the same way. If the wrapper is killed with SIGKILL
# while its command runs, the lock stays held while a process of the command's group runs: a
# later call waits for it (and says so), --clear and --recover refuse, and once none is left
# the holder counts as gone. The processes of a holder that is gone have no time limit.
#
# The queue. The calls that wait for a resource take turns in the order in which they began to
# wait. A call takes a free lock only when no live call waits before it, so a call that asks
# while others wait goes behind them, and a call that is gone loses its turn. In the lock folder,
# <resource>.queue holds one file per waiting call, named by its turn and holding
# "<pid> <factory folder>", linked from the call's own file .<resource>.queue.<pid>. A file of
# either kind whose process is not a waiting with-lock.sh can be removed by hand: while the lock
# is free, the waiting line names the first file that the calls wait for. A call of an older
# with-lock.sh does not see the queue.
#
# A dirty resource. When a holder stops before its post hook finished (it was killed, the
# machine restarted, the hook failed), the shared state can still be what the command
# left. The next call does not take the lock: it marks <resource> dirty, tells the
# operator, and exits 76 without running its command. Every call exits 76 until one of:
#   --recover   runs the post hook of the holder that stopped, from the factory it belonged
#               to, with what it saved in $LOCK_STATE, and frees the resource. It refuses
#               when the hooks saved nothing there: then only a person can put it back.
#   --clear     frees the resource and runs nothing, after the shared state was put back
#               by hand.
# Both are for the operator's assistant. A worker that gets 76 stops and says so.
#
# The locks are shared by every factory on the machine, because the resource is: they live
# in ~/.local/state/agentic-factory/locks (or under $XDG_STATE_HOME), unless LOCK_DIR in
# factory.env names another folder. Give a resource a name that says what it is: the same
# name means the same resource to every factory. In that folder, <resource>.lock is the
# lock and the journal of its holder, <resource>.dirty the mark, <resource>.queue and
# .<resource>.queue.<pid> the calls that wait for it, and incidents.log one
# line for every mark, recovery and clearing.
#
# The journal also says in which git worktree the command was started, and at which commit
# that worktree was. bin/factory status reads it: a merge or a commit there while the lock is
# held moves the tree under the run, and what the run reports is about neither tree.
set -uo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
usage() { awk 'NR > 1 && /^#/ { sub(/^# ?/, ""); print; next } NR > 1 { exit }' "$0"; }
LOCK_DIR=""
# Telemetry, when the factory has it and it is enabled: events go to state/telemetry/events.jsonl,
# and the script does not change for it (bin/telemetry-hook.sh). Decided before factory.env is
# read, with builtins: a factory that does not use it starts no process.
_telemetry_on=0
if [ -f "$ROOT/bin/telemetry-hook.sh" ]; then
  # shellcheck disable=SC1091
  . "$ROOT/bin/telemetry-hook.sh"
  telemetry_on
fi
_telemetry_id=""; _telemetry_t0=""; _telemetry_t1=""; _telemetry_worktree=""
_telemetry_commit=""; _telemetry_command=""; _telemetry_timed_out=""
_telemetry_contended=""; _telemetry_signal=""; _telemetry_sleep=""; _telemetry_status=""
_telemetry_holder_root=""; _telemetry_holder_head=""; _telemetry_holder_pane=""
if [ -f "$ROOT/factory.env" ]; then
  # shellcheck disable=SC1091
  if declare -F telemetry_source_env > /dev/null; then telemetry_source_env "$ROOT/factory.env"; else . "$ROOT/factory.env"; fi
fi
LOCKS=${LOCK_DIR:-${XDG_STATE_HOME:-$HOME/.local/state}/agentic-factory/locks}

if [ $# -eq 0 ]; then usage >&2; exit 2; fi
RES=$1; shift
case "$RES" in
  -h|--help) usage; exit 0 ;;
  ''|-*|*/*) echo "with-lock: the first argument is the resource name" >&2; exit 2 ;;
esac
# seconds <option> <value>: the value of a limit, in whole seconds, in $SEC. Digits only: leading
# zeros are dropped (08 is 8, not an octal error), and more than 9 digits is 999999999 seconds,
# because bash arithmetic wraps and a negative limit would read as none. --poll is at least 1.
# Anything else prints one line and ends the call with 2, before it takes a lock.
SEC=0
seconds() {
  local v=$2
  case "$v" in
    ''|*[!0-9]*) echo "with-lock: $1 needs whole seconds$([ "$1" = --poll ] && echo ', at least 1')" >&2; exit 2 ;;
  esac
  v=${v#"${v%%[!0]*}"}
  if [ "${#v}" -gt 9 ]; then v=999999999; fi
  if [ "$1" = --poll ] && [ "${v:-0}" -lt 1 ]; then echo "with-lock: --poll needs whole seconds, at least 1" >&2; exit 2; fi
  SEC=${v:-0}
}
POLL=30; TIMEOUT=0; RUN_TIMEOUT=0; MODE=run
while [ $# -gt 0 ]; do
  case "$1" in
    --poll) seconds --poll "${2-}"; POLL=$SEC; shift 2 ;;
    --timeout) seconds --timeout "${2-}"; TIMEOUT=$SEC; shift 2 ;;
    --run-timeout) seconds --run-timeout "${2-}"; RUN_TIMEOUT=$SEC; shift 2 ;;
    --recover) MODE=recover; shift ;;
    --clear) MODE=clear; shift ;;
    --) shift; break ;;
    *) echo "with-lock: unknown option $1 (put -- before the command)" >&2; exit 2 ;;
  esac
done
if [ "$MODE" = run ] && [ $# -eq 0 ]; then echo "with-lock: no command given" >&2; exit 2; fi
if [ "$MODE" != run ] && [ $# -gt 0 ]; then echo "with-lock: --$MODE takes no command" >&2; exit 2; fi

mkdir -p "$LOCKS"
LOCK="$LOCKS/$RES.lock"
DIRTY="$LOCKS/$RES.dirty"
PRE="$ROOT/hooks/$RES.pre.sh"
POST="$ROOT/hooks/$RES.post.sh"
# The queue of the resource, one file per waiting call named by its turn, and the own file of
# this call, from which its turn is linked. TURN is empty until the call joins.
QUEUE="$LOCKS/$RES.queue"
MINE="$LOCKS/.$RES.queue.$$"
TURN=""; AHEAD=0; FIRST_FILE=""; FIRST_LINE=""; LARGEST=0

now() { date -u +%FT%TZ; }
# with_lock_span <status>: the span of this run, with the status the call ends with.
with_lock_span() {
  local st=error
  if [ "$_telemetry_on" != 1 ] || [ -z "$_telemetry_t0" ]; then return 0; fi
  if [ "$1" = 0 ]; then st=ok; fi
  local -a fields=("start=$_telemetry_t0" "id=$_telemetry_id" "status=$st" "s:lock.resource=$RES" "i:exit_code=$1")
  if [ -n "$_telemetry_worktree" ]; then
    fields+=("item-of=$_telemetry_worktree" "s:worktree=$_telemetry_worktree")
    if [ -n "$_telemetry_commit" ]; then fields+=("s:commit_sha=$_telemetry_commit"); fi
  fi
  # A call that did not take the lock waited until it ended.
  if [ -n "$_telemetry_t1" ]; then fields+=("ms:wait_ms=$_telemetry_t0,$_telemetry_t1" "ms:hold_ms=$_telemetry_t1,end")
  else fields+=("ms:wait_ms=$_telemetry_t0,end"); fi
  if [ -n "$_telemetry_contended" ]; then fields+=("b:lock.contended=true"); else fields+=("b:lock.contended=false"); fi
  # How the call ended. wait_timeout and dirty are the two ends without the lock: a command that
  # exits 75 or 76 itself has failed.
  local outcome=failed
  if [ -n "$_telemetry_timed_out" ]; then outcome=run_timeout
  elif [ -n "$_telemetry_signal" ]; then outcome=interrupted
  elif [ -z "$_telemetry_t1" ] && [ "$1" = 75 ]; then outcome=wait_timeout
  elif [ -z "$_telemetry_t1" ] && [ "$1" = 76 ]; then outcome=dirty
  elif [ "$1" = 0 ]; then outcome=completed
  fi
  fields+=("s:lock.outcome=$outcome")
  # The panes and the folders go to bin/telemetry.py, which names the agents and the item: no
  # path of a holder is written in the record.
  if [ -n "${HERDR_PANE_ID:-}" ]; then fields+=("pane=$HERDR_PANE_ID"); fi
  if [ -n "$_telemetry_holder_root" ]; then
    fields+=("holder-root=$_telemetry_holder_root")
    if [ -n "$_telemetry_holder_pane" ]; then fields+=("holder-pane=$_telemetry_holder_pane"); fi
    if [ -n "$_telemetry_holder_head" ]; then fields+=("holder-worktree=$_telemetry_holder_head"); fi
  fi
  if [ -n "$_telemetry_timed_out" ]; then fields+=("b:timed_out=true"); else fields+=("b:timed_out=false"); fi
  if [ -e "$DIRTY" ]; then fields+=("b:dirty=true"); else fields+=("b:dirty=false"); fi
  fields+=("c:command=$_telemetry_command")
  telemetry_emit span lock.run "${fields[@]}"
}
# _telemetry_die <number> <name>: a signal before the lock is taken. The span of the call is
# written, and the call then dies of that signal, as it does without telemetry.
_telemetry_die() {
  _telemetry_signal=1
  trap - EXIT HUP INT TERM
  if [ -n "$_telemetry_sleep" ]; then kill "$_telemetry_sleep" 2> /dev/null || true; fi
  queue_leave
  with_lock_span $((128 + $1))
  kill -s "$2" $$
}
# incident <kind> <detail>: a line of incidents.log, and a log for it in the trace of this run.
incident() {
  local severity=INFO
  printf '%s\t%s\t%s\t%s\n' "$(now)" "$RES" "$1" "$2" >> "$LOCKS/incidents.log"
  if [ "$_telemetry_on" != 1 ]; then return 0; fi
  case "$1" in dirty|timed-out|recover-failed) severity=WARN ;; esac
  local -a fields=("severity=$severity" "s:lock.resource=$RES" "s:lock.incident=$1" "c:lock.incident.detail=$2")
  if [ -n "$_telemetry_id" ]; then fields+=("id=$_telemetry_id"); fi
  if [ -n "$_telemetry_worktree" ]; then fields+=("item-of=$_telemetry_worktree"); fi
  telemetry_emit log lock.incident "${fields[@]}"
}
# free: removes the lock, and the mark when there is one. In this order, a call that
# stops halfway leaves either a resource that is still dirty or a lock that the next
# holder takes over; never a lock that looks as if a post hook were still owed.
free() { rm -f "$LOCK/post-owed" "$DIRTY"; rm -rf "$LOCK"; }
# True when the process that signed the lock is running.
holder_pid_runs() {
  local owner pid
  owner=$(cat "$LOCK/owner" 2> /dev/null || true)
  pid=${owner%% *}
  [ -n "$pid" ] && kill -0 "$pid" 2> /dev/null
}
# True when the process group of the holder's command, which the call wrote in $LOCK/group while
# it answered for it, still has a process. A call killed with SIGKILL leaves it behind.
group_runs() {
  local g
  g=$(cat "$LOCK/group" 2> /dev/null || true)
  case "$g" in ''|*[!0-9]*) return 1 ;; esac
  kill -0 -- "-$g" 2> /dev/null
}
# True when the holder runs: its process, or the process group of its command.
holder_runs() { holder_pid_runs || group_runs; }

# mark_dirty <why>: writes the mark of the resource. Several calls can find the same dead
# holder: the mark is made complete and then linked into place, so that only the first
# one writes it, logs the incident and tells the operator.
mark_dirty() {
  local owner root tmp="$LOCKS/.$RES.dirty.$$"
  owner=$(cat "$LOCK/owner" 2> /dev/null || true)
  root=$(cat "$LOCK/root" 2> /dev/null || true)
  {
    echo "$(now) $RES was left dirty: $1"
    echo "  holder:  ${owner:-unknown}"
    echo "  factory: ${root:-unknown}"
    echo "  Its shared state may not have been put back. Nobody can use $RES until one of:"
    echo "    ${root:-<factory>}/bin/with-lock.sh $RES --recover   the post hook of that holder runs again"
    echo "    ${root:-<factory>}/bin/with-lock.sh $RES --clear     after the state was put back by hand"
  } > "$tmp"
  if ln "$tmp" "$DIRTY" 2> /dev/null; then
    incident dirty "$1 (${owner:-unknown})"
    if [ -x "$ROOT/bin/notify.sh" ]; then
      "$ROOT/bin/notify.sh" "$RES is dirty" "$1. Nobody can use it until it is recovered or cleared." > /dev/null 2>&1 || true
    fi
  fi
  rm -f "$tmp"
}
refuse() {
  cat "$DIRTY" >&2 2> /dev/null
  echo "with-lock: $RES is dirty: the command was not run" >&2
  exit 76
}

# queue_line <file>: the line of a file of the queue, `<pid> <factory folder>`, in $LINE; empty
# when the file is not there.
LINE=""
queue_line() {
  LINE=""
  { IFS= read -r LINE < "$1"; } 2> /dev/null || true
}
# queue_largest: the largest turn of the queue, in $LARGEST; 0 when it has none.
queue_largest() {
  local e name
  LARGEST=0
  for e in "$QUEUE"/*; do
    name=${e##*/}
    case "$name" in ''|*[!0-9]*) continue ;; esac
    if [ $((10#$name)) -gt "$LARGEST" ]; then LARGEST=$((10#$name)); fi
  done
}
# queue_link <number>: links the own file of the call at the first free number from <number> on,
# which becomes its turn. ln does not replace a name, so two calls never get one number, and a
# file has its whole line from the moment it has its name. Fails when the name cannot be made.
queue_link() {
  local n=$1
  while ! ln "$MINE" "$QUEUE/$n" 2> /dev/null; do
    if [ ! -e "$QUEUE/$n" ]; then return 1; fi
    n=$((n + 1))
  done
  TURN=$n
}
# queue_join: gives the call the turn after the last one.
queue_join() {
  [ -d "$QUEUE" ] || mkdir -p "$QUEUE" 2> /dev/null
  queue_largest
  { printf '%s %s\n' "$$" "$ROOT" > "$MINE"; } 2> /dev/null
  if ! queue_link $((LARGEST + 1)); then
    rm -f "$MINE"
    echo "with-lock: cannot join the queue of $RES: waiting without a turn" >&2
  fi
}
# queue_ahead: the live calls that wait before this one: their number in $AHEAD, and the file and
# the line of the first one in $FIRST_FILE and $FIRST_LINE. It removes the files of calls that
# are gone. A call whose own turn was removed, by hand or by another call, links it again, before
# the count: a turn that moves back has the calls it passed before it.
queue_ahead() {
  local e name n pid first=0
  if [ -n "$TURN" ]; then
    queue_line "$QUEUE/$TURN"
    if [ "${LINE%% *}" != "$$" ]; then
      [ -e "$MINE" ] || { printf '%s %s\n' "$$" "$ROOT" > "$MINE"; } 2> /dev/null
      if ! ln "$MINE" "$QUEUE/$TURN" 2> /dev/null; then
        queue_largest
        queue_link $((LARGEST + 1)) || true
      fi
    fi
  fi
  AHEAD=0; FIRST_FILE=""; FIRST_LINE=""
  for e in "$QUEUE"/*; do
    name=${e##*/}
    case "$name" in ''|*[!0-9]*) continue ;; esac
    n=$((10#$name))
    if [ -n "$TURN" ] && [ "$n" -ge "$TURN" ]; then continue; fi
    queue_line "$e"
    pid=${LINE%% *}
    case "$pid" in ''|0*|*[!0-9]*) continue ;; esac
    # Its own pid before its turn is that of a call that is gone, which the system gave again.
    if [ "$pid" != "$$" ] && kill -0 "$pid" 2> /dev/null; then
      AHEAD=$((AHEAD + 1))
      if [ "$first" -eq 0 ] || [ "$n" -lt "$first" ]; then first=$n; FIRST_FILE=$e; FIRST_LINE=$LINE; fi
      continue
    fi
    # Read again: a call that joins now may just have been given this number.
    queue_line "$e"
    if [ "${LINE%% *}" != "$pid" ]; then continue; fi
    if [ "$pid" = "$$" ]; then rm -f "$e"; else rm -f "$e" "$LOCKS/.$RES.queue.$pid"; fi
  done
}
# queue_leave: removes the turn of the call, if the file is still its own, and its own file.
queue_leave() {
  if [ -z "$TURN" ]; then return 0; fi
  queue_line "$QUEUE/$TURN"
  if [ "${LINE%% *}" = "$$" ]; then rm -f "$QUEUE/$TURN" "$MINE"; else rm -f "$MINE"; fi
  TURN=""
}

# The call is accepted. In run mode its span starts now: the time, the span id, and the
# worktree and the commit it was started in. The span is written when the call ends.
if [ "$MODE" = run ] && [ "$_telemetry_on" = 1 ]; then
  _telemetry_command="$*"
  telemetry_now _telemetry_t0 _telemetry_id
  if [ "$_telemetry_on" = 1 ]; then
    _telemetry_out=$(git rev-parse --show-toplevel HEAD 2> /dev/null) || _telemetry_out=""
    case "$_telemetry_out" in
      *$'\n'*) _telemetry_worktree=${_telemetry_out%%$'\n'*}; _telemetry_commit=${_telemetry_out#*$'\n'} ;;
    esac
    # While the span of a call that ends without the lock is written, signals are ignored, so
    # that one cannot write a second span. A signal before that ends the call with its span.
    trap '_telemetry_status=$?; trap "" HUP INT TERM; queue_leave; with_lock_span "$_telemetry_status"' EXIT
    trap '_telemetry_die 1 HUP' HUP
    trap '_telemetry_die 2 INT' INT
    trap '_telemetry_die 15 TERM' TERM
  fi
fi

if [ "$MODE" = clear ]; then
  if [ -d "$LOCK" ] && holder_runs; then
    if holder_pid_runs; then
      echo "with-lock: $RES is held by a running process ($(cat "$LOCK/owner")): nothing to clear" >&2
    else
      echo "with-lock: $RES is held by process group $(cat "$LOCK/group") of a holder that is gone: nothing to clear" >&2
    fi
    exit 1
  fi
  if [ ! -e "$DIRTY" ] && [ ! -d "$LOCK" ]; then echo "with-lock: $RES is free: nothing to clear" >&2; exit 0; fi
  free
  incident cleared "from $ROOT"
  echo "with-lock: $RES cleared: the lock is free. Nothing was run: its shared state is as it was left" >&2
  exit 0
fi

if [ "$MODE" = recover ]; then
  if [ ! -e "$DIRTY" ]; then echo "with-lock: $RES is not dirty: nothing to recover" >&2; exit 1; fi
  if [ -d "$LOCK" ] && holder_runs; then
    if holder_pid_runs; then
      echo "with-lock: the holder of $RES is still running ($(cat "$LOCK/owner")): wait for it" >&2
    else
      echo "with-lock: the processes of the command of $RES still run (process group $(cat "$LOCK/group")): wait for them" >&2
    fi
    exit 1
  fi
  root=$(cat "$LOCK/root" 2> /dev/null || true)
  if [ -z "$root" ] || [ ! -f "$root/hooks/$RES.post.sh" ]; then
    echo "with-lock: there is no post hook to run for $RES (factory: ${root:-unknown}). Put its shared state back by hand, then use --clear" >&2
    exit 1
  fi
  if [ -z "$(find "$LOCK/state" -mindepth 1 -maxdepth 1 2> /dev/null | head -n 1)" ]; then
    echo "with-lock: the hooks of $RES saved nothing in LOCK_STATE, so the post hook cannot run again. Put its shared state back by hand, then use --clear" >&2
    exit 1
  fi
  # A new shell, as the factory of the holder. The hook has what is in LOCK_STATE, and
  # nothing that its pre hook left in the shell that died.
  if ROOT="$root" RES="$RES" LOCK_STATE="$LOCK/state" bash -uo pipefail -c '
      if [ -f "$ROOT/factory.env" ]; then
        if [ -f "$ROOT/bin/telemetry-hook.sh" ]; then
          . "$ROOT/bin/telemetry-hook.sh"
          telemetry_source_env "$ROOT/factory.env"
        else
          . "$ROOT/factory.env"
        fi
      fi
      . "$ROOT/hooks/$RES.post.sh"'; then
    free
    incident recovered "the post hook of $root ran again"
    echo "with-lock: $RES recovered: the post hook of $root ran again, and the lock is free" >&2
    exit 0
  fi
  incident recover-failed "the post hook of $root failed again"
  echo "with-lock: the post hook of $RES failed again: it stays dirty" >&2
  exit 1
fi

if [ -e "$DIRTY" ]; then refuse; fi
# A call that ends while it waits removes its files. With telemetry its EXIT trap does it.
if [ "$_telemetry_on" != 1 ]; then trap queue_leave EXIT; fi
waited=0
while :; do
  if [ -e "$DIRTY" ]; then refuse; fi
  # The lock is tried only when no live call waits before this one.
  queue_ahead
  if [ "$AHEAD" -eq 0 ] && mkdir "$LOCK" 2> /dev/null; then break; fi
  # The wait of the call begins at its first try that fails.
  if [ -z "$TURN" ]; then queue_join; fi
  owner=""; pid=""
  # The lock can be free here: it is the turn of a call that has not tried yet.
  if [ -d "$LOCK" ]; then
    owner=$(cat "$LOCK/owner" 2> /dev/null || true)
    pid=${owner%% *}
    if [ -n "$pid" ] && ! holder_runs; then
      # The holder is dead, and so is its command's group. When it had reached its hooks, the post hook is owed: the
      # shared state may be what its command left, and taking the lock would save that.
      if [ -e "$LOCK/post-owed" ]; then
        mark_dirty "its holder stopped before the post hook finished"
        refuse
      fi
      if [ -e "$LOCK/root" ]; then
        echo "with-lock: removing the stale lock of a dead process ($owner)" >&2
      else
        echo "with-lock: removing the stale lock of a dead process, left by an older with-lock.sh that kept no journal: it cannot tell whether a post hook was owed ($owner)" >&2
      fi
      rm -rf "$LOCK"
      continue
    fi
    # A holder that died between creating the lock and signing it.
    if [ -z "$pid" ] && [ -n "$(find "$LOCK" -maxdepth 0 -mmin +1 2> /dev/null)" ]; then
      echo "with-lock: removing an unsigned lock older than a minute" >&2
      rm -rf "$LOCK"
      continue
    fi
    # The call waits behind a holder that is running or has not signed yet.
    # The journal of the first holder found, read once. A file it does not have is left empty.
    if [ "$_telemetry_on" = 1 ] && [ -z "$_telemetry_contended" ]; then
      _telemetry_contended=1
      { IFS= read -r _telemetry_holder_root < "$LOCK/root"; } 2> /dev/null || true
      { IFS= read -r _telemetry_holder_head < "$LOCK/head"; } 2> /dev/null || true
      { IFS= read -r _telemetry_holder_pane < "$LOCK/pane"; } 2> /dev/null || true
    fi
  fi
  behind=""
  if [ "$AHEAD" -eq 1 ]; then behind="1 call waits before this one"
  elif [ "$AHEAD" -gt 1 ]; then behind="$AHEAD calls wait before this one"; fi
  # With the lock free, what the call waits for is the first one: the line names its process and
  # its file, which is what to look at when it never takes its turn.
  free_for=""
  if [ -n "$behind" ] && [ ! -d "$LOCK" ]; then free_for="$behind; the first is $FIRST_LINE ($FIRST_FILE)"; fi
  if [ "$TIMEOUT" -gt 0 ] && [ "$waited" -ge "$TIMEOUT" ]; then
    # bin/telemetry.py reads "is still held after <s>s" (scripts/telemetry_commands.py).
    echo "with-lock: $RES is still held after ${waited}s (${free_for:-$owner})" >&2
    exit 75
  fi
  # Each sleep is --poll seconds, and no more than the time left, so that a limit shorter than
  # the poll is kept to the second. The call gives up one try after it has slept its limit.
  nap=$POLL
  if [ "$TIMEOUT" -gt 0 ] && [ $((TIMEOUT - waited)) -lt "$nap" ]; then nap=$((TIMEOUT - waited)); fi
  if [ -n "$free_for" ]; then
    echo "with-lock: $RES is free; $free_for; waiting ${nap}s" >&2
  elif [ -n "$pid" ] && ! holder_pid_runs; then
    echo "with-lock: $RES is held by process group $(cat "$LOCK/group" 2> /dev/null || true) of a holder that is gone ($owner)${behind:+; $behind}; waiting ${nap}s" >&2
  else
    echo "with-lock: $RES is held ($owner)${behind:+; $behind}; waiting ${nap}s" >&2
  fi
  if [ "$_telemetry_on" = 1 ]; then
    # Bash runs a trap after its command in the foreground ends, and at once during wait.
    sleep "$nap" &
    _telemetry_sleep=$!
    wait "$_telemetry_sleep"
    _telemetry_sleep=""
  else
    sleep "$nap"
  fi
  waited=$((waited + nap))
done
queue_leave
# The journal of this holder: who it is, which factory it belongs to, and a folder for
# what its hooks save. A later call reads it when this process is gone.
if [ -n "$_telemetry_id" ]; then telemetry_now _telemetry_t1; fi
# While telemetry is enabled the journal also says the pane of the holder, for a call that
# waits behind it. It is written before the owner, so a signed journal has it.
if [ "$_telemetry_on" = 1 ] && [ -n "${HERDR_PANE_ID:-}" ]; then printf '%s\n' "$HERDR_PANE_ID" > "$LOCK/pane"; fi
echo "$$ $(now) $PWD $*" > "$LOCK/owner"
echo "$ROOT" > "$LOCK/root"
mkdir "$LOCK/state"
# journal_head: the worktree this was started in, and the commit it is at. Nothing is
# written outside a git worktree.
journal_head() {
  local top head
  top=$(git rev-parse --show-toplevel 2> /dev/null) || return 0
  head=$(git rev-parse HEAD 2> /dev/null) || return 0
  printf '%s\n%s\n' "$top" "$head" > "$LOCK/head"
  # The commit of the span is the one the call found when it took the lock.
  if [ -n "$_telemetry_id" ]; then _telemetry_commit=$head; fi
}
journal_head
export LOCK_STATE="$LOCK/state"
# The hooks are sourced in this shell. One that assigns a name used here must not move
# what release() removes: the assignment fails, with a message, and the hook goes on.
readonly ROOT LOCKS RES LOCK DIRTY PRE POST LOCK_STATE
readonly _telemetry_on _telemetry_id _telemetry_t0 _telemetry_t1 _telemetry_worktree _telemetry_commit _telemetry_command _telemetry_contended
readonly _telemetry_holder_root _telemetry_holder_head _telemetry_holder_pane

_with_lock_cmd_pid=""
_with_lock_cmd_group=""
_with_lock_timer_pid=""

# end_group <pgid>: ends every process of a process group. SIGTERM, then SIGCONT so that a
# process stopped by a read from the terminal gets it at once; after 5 seconds, SIGKILL; after 5
# more, a line says that something still runs.
end_group() {
  local g=$1 n=0
  if [ -z "$g" ]; then return 0; fi
  kill -TERM -- "-$g" 2> /dev/null || true
  kill -CONT -- "-$g" 2> /dev/null || true
  while [ "$n" -lt 5 ] && kill -0 -- "-$g" 2> /dev/null; do sleep 1; n=$((n + 1)); done
  if kill -0 -- "-$g" 2> /dev/null; then
    kill -KILL -- "-$g" 2> /dev/null || true
    n=0
    while [ "$n" -lt 5 ] && kill -0 -- "-$g" 2> /dev/null; do sleep 1; n=$((n + 1)); done
    if kill -0 -- "-$g" 2> /dev/null; then
      echo "with-lock: processes of the command still run after SIGKILL (group $g)" >&2
    fi
  fi
}

release() {
  local _with_lock_status=$? _with_lock_post=0
  # Ignore HUP/INT/TERM while releasing: on Bash 3.2, a signal arriving mid-EXIT
  # re-invokes the signal trap and aborts release() before the post hook and lock
  # removal finish.
  trap '' HUP INT TERM
  if [ -n "$_with_lock_timer_pid" ]; then
    kill "$_with_lock_timer_pid" 2> /dev/null || true
    wait "$_with_lock_timer_pid" 2> /dev/null || true
    _with_lock_timer_pid=""
  fi
  # What is left of the command's group ends before the post hook runs: a signal to the call
  # during the run, or after the limit while the timer was ending the group.
  if [ -n "$_with_lock_cmd_group" ] && kill -0 -- "-$_with_lock_cmd_group" 2> /dev/null; then
    end_group "$_with_lock_cmd_group"
  fi
  _with_lock_cmd_group=""
  rm -f "$LOCK/group"
  if [ -n "$_with_lock_cmd_pid" ]; then
    wait "$_with_lock_cmd_pid" 2> /dev/null || true
    _with_lock_cmd_pid=""
  fi
  if [ -f "$POST" ]; then
    # shellcheck disable=SC1090
    . "$POST" || _with_lock_post=$?
  fi
  if [ "$_with_lock_post" -ne 0 ]; then
    echo "with-lock: the post hook of $RES failed" >&2
    mark_dirty "its post hook failed with status $_with_lock_post"
    cat "$DIRTY" >&2 2> /dev/null
    with_lock_span "$_with_lock_status"
    return
  fi
  rm -f "$LOCK/post-owed"; rm -rf "$LOCK"
  echo "with-lock: $RES released" >&2
  with_lock_span "$_with_lock_status"
}
trap release EXIT
trap '_telemetry_signal=1; exit 129' HUP
trap '_telemetry_signal=1; exit 143' INT TERM

if [ -f "$PRE" ] || [ -f "$POST" ]; then : > "$LOCK/post-owed"; fi
if [ -f "$PRE" ]; then
  # shellcheck disable=SC1090
  . "$PRE" || { echo "with-lock: the pre hook of $RES failed" >&2; exit 70; }
fi
if [ "$RUN_TIMEOUT" -gt 0 ]; then
  # Job control for this one command: bash gives a background job a process group of its own,
  # and its number is the pid of the job. The timer and the hooks stay in the group of the call,
  # and the input of the command stays empty, as for any background command without job control.
  set -m
  # The job is the leader of its group, so its $$ is the group: it writes it where the next call
  # can read it, then becomes the command, which keeps the pid. A job that cannot write it does
  # not run the command.
  sh -c 'echo "$$" > "$1" && shift && exec "$@"' with-lock "$LOCK/group" "$@" < /dev/null &
  _with_lock_cmd_pid=$!
  _with_lock_cmd_group=$_with_lock_cmd_pid
  set +m
  (
    sleep "$RUN_TIMEOUT" &
    spid=$!
    trap 'kill "$spid" 2> /dev/null; exit 0' TERM INT
    wait "$spid" 2> /dev/null || exit 0
    # From here on, whoever stops the timer waits for it: it is ending the group.
    trap '' TERM INT
    if kill -0 "$_with_lock_cmd_pid" 2> /dev/null; then
      printf '1\n' > "$LOCK/timed-out"
      echo "with-lock: $RES command exceeded --run-timeout ${RUN_TIMEOUT}s; stopping its processes (group $_with_lock_cmd_group)" >&2
      end_group "$_with_lock_cmd_group"
    fi
  ) &
  _with_lock_timer_pid=$!
  _with_lock_rc=0
  wait "$_with_lock_cmd_pid" || _with_lock_rc=$?
  _with_lock_cmd_pid=""
  kill "$_with_lock_timer_pid" 2> /dev/null || true
  wait "$_with_lock_timer_pid" 2> /dev/null || true
  _with_lock_timer_pid=""
  # The group is let go when the command ended before the limit (what it left stays, as it
  # always did) or when nothing is left of it; otherwise release ends what is left.
  if [ ! -e "$LOCK/timed-out" ] || ! kill -0 -- "-$_with_lock_cmd_group" 2> /dev/null; then
    _with_lock_cmd_group=""
    rm -f "$LOCK/group"
  fi
  if [ -e "$LOCK/timed-out" ]; then
    readonly _telemetry_timed_out=1
    incident timed-out "command exceeded --run-timeout ${RUN_TIMEOUT}s ($*)"
    exit 124
  fi
  exit "$_with_lock_rc"
else
  "$@"
fi
