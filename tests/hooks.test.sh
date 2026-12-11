#!/usr/bin/env bash
# hooks.test.sh — the commands that write events to the spool: bin/factory lock,
# bin/factory approve, bin/factory preflight, bin/factory notify, bin/factory agents and bin/factory close.
#
#   tests/hooks.test.sh                 every criterion of script-event-hooks
#   tests/hooks.test.sh R3.AC5 R4.AC3   only those criteria
#
# Each criterion has one function that makes its own scratch factory, its own mock collectors
# (tests/mock-collector.py, on 127.0.0.1), its stand-ins and its spool, so it runs alone and in
# any order. Every check of a criterion ends its name with "(script-event-hooks <criterion>)",
# and a criterion that ran at least one check, none of which failed, ends with the line
# "criterion holds (script-event-hooks <criterion>)". R1.AC3 is proven by the other test files of
# the hooked scripts (tests/run.sh with-lock approve preflight agents close), with tests/lib.sh
# unsetting every OTEL_* variable. Nothing imports a script, and every Python run uses -B.
# shellcheck disable=SC1091,SC2016,SC2119,SC2120  # single quotes hold what a hook reads; start_mock takes an optional port
. "$(dirname "$0")/lib.sh"

# What the person who runs the tests has in the environment must not reach the scripts.
for v in $(env | sed -n 's/^\(OTEL_[A-Za-z0-9_]*\)=.*/\1/p') FACTORY_OTEL_CAPTURE \
  HERDR_PANE_ID http_proxy https_proxy HTTP_PROXY HTTPS_PROXY ALL_PROXY all_proxy; do
  unset "$v"
done
export no_proxy=127.0.0.1 NO_PROXY=127.0.0.1 PYTHONDONTWRITEBYTECODE=1

# Every criterion but R1.AC3, as requirements.md numbers them.
CRITERIA=" R1.AC1 R1.AC2 \
R2.AC1 R2.AC2 R2.AC3 R2.AC4 R2.AC5 R2.AC6 R2.AC7 R2.AC8 R2.AC9 R2.AC10 R2.AC11 \
R3.AC1 R3.AC2 R3.AC3 R3.AC4 R3.AC5 R3.AC6 R3.AC7 R3.AC8 R3.AC9 R3.AC10 R3.AC11 R3.AC12 R3.AC13 R3.AC14 R3.AC15 R3.AC16 R3.AC17 R3.AC18 R3.AC19 R3.AC20 R3.AC21 \
R4.AC1 R4.AC2 R4.AC3 R4.AC4 R4.AC5 \
R5.AC1 R5.AC2 R5.AC3 R5.AC4 R5.AC5 R5.AC6 R5.AC7 \
R6.AC1 R6.AC2 R6.AC3 R6.AC4 R6.AC5 R6.AC6 R6.AC7 \
R7.AC1 R7.AC2 R7.AC3 R7.AC4 R7.AC5 \
R8.AC1 R8.AC2 R8.AC3 R8.AC4 R8.AC5 \
R9.AC1 R9.AC2 R9.AC3 R9.AC4 R9.AC5 R9.AC6 R9.AC7 R9.AC8 \
R10.AC1 R10.AC2 R10.AC3 R10.AC4 R10.AC5 R10.AC6 \
R11.AC1 R11.AC2 R11.AC3 R11.AC4 R11.AC5 R11.AC6 R11.AC7 R11.AC8 R11.AC9 R11.AC10 R11.AC11 R11.AC12 R11.AC13 \
R12.AC1 R12.AC2 R12.AC3 R12.AC4 \
R14.AC1 R14.AC2 R14.AC3 "
CUR=""; B_PASSED=0; B_FAILED=0; HELD=""; HELD_N=0
M_DIR=""; M_PORT=""; M_PID=""; MOCKN=0; RC=0

# ---------------------------------------------------------------- frame of a criterion

stop_bg() {
  local pid
  for pid in $BG_PIDS; do
    kill -KILL "$pid" 2> /dev/null
    wait "$pid" 2> /dev/null
  done
  BG_PIDS=""
}

# begin <criterion>: a clean scratch factory, no process of the criterion before. A check sets
# or unsets HERDR_ENV itself: whoever runs the tests can be inside Herdr.
begin() {
  CUR=$1
  # shellcheck disable=SC2153  # PASSED and FAILED are counted by tests/lib.sh
  B_PASSED=$PASSED
  # shellcheck disable=SC2153
  B_FAILED=$FAILED
  stop_bg
  if [ -n "$SCRATCH" ]; then rm -rf "$SCRATCH"; SCRATCH=""; fi
  unset HERDR_ENV OTEL_EXPORTER_OTLP_ENDPOINT
  new_factory
  MOCKN=0
}

# end_crit: the closing line of the criterion.
end_crit() {
  stop_bg
  if [ "$PASSED" -gt "$B_PASSED" ] && [ "$FAILED" -eq "$B_FAILED" ]; then
    pass "criterion holds (script-event-hooks $CUR)"
    HELD="$HELD $CUR"; HELD_N=$((HELD_N + 1))
  else
    fail "criterion holds (script-event-hooks $CUR)" "checks run: $((PASSED - B_PASSED)), failed: $((FAILED - B_FAILED))"
  fi
}

nm() { printf '%s (script-event-hooks %s)' "$1" "$CUR"; }
eq() { expect_eq "$(nm "$1")" "$2" "$3"; }      # <what> <actual> <expected>
# has <what> <text> <needle>: the text holds the needle
has() { case "$2" in *"$3"*) pass "$(nm "$1")" ;; *) fail "$(nm "$1")" "no '$3' in: $2" ;; esac; }
# lacks <what> <text> <needle>
lacks() { case "$2" in *"$3"*) fail "$(nm "$1")" "found '$3' in: $2" ;; *) pass "$(nm "$1")" ;; esac; }
# ok <what> <status of a test>: a command that succeeded
ok() { if [ "$2" = 0 ]; then pass "$(nm "$1")"; else fail "$(nm "$1")" "status $2"; fi; }

# ---------------------------------------------------------------- the mock collector

# start_mock [port]: a mock collector in $M_DIR on $M_PORT, stopped with the criterion.
start_mock() {
  MOCKN=$((MOCKN + 1)); M_DIR="$SCRATCH/mock$MOCKN"; mkdir -p "$M_DIR"
  python3 -B "$TESTS/mock-collector.py" "$M_DIR" ${1:+"$1"} > "$M_DIR/mock.log" 2>&1 &
  M_PID=$!
  BG_PIDS="$BG_PIDS $M_PID"
  if ! wait_for "$M_DIR/port"; then fail "$(nm "the mock collector starts")" "$(cat "$M_DIR/mock.log")"; fi
  M_PORT=$(cat "$M_DIR/port" 2> /dev/null)
}
answer() { printf '%s\n' "$2" > "$1/answer"; }        # <mock folder> "<status> [<delay ms>]"
# closed_port: sets CLOSED to a port nobody listens on (the port of a mock that was stopped).
closed_port() {
  start_mock
  CLOSED=$M_PORT
  kill -KILL "$M_PID" 2> /dev/null
  wait "$M_PID" 2> /dev/null
}
nreq() { if [ -f "$1/requests.jsonl" ]; then wc -l < "$1/requests.jsonl" | tr -d ' '; else echo 0; fi; }

PRE='
import json, os, sys
D = sys.argv[1]
P = os.path.join(D, "requests.jsonl")
R = [json.loads(l) for l in open(P, encoding="utf-8")] if os.path.exists(P) else []
R = R[int(os.environ.get("FROM", "0")):]
def reqs(path): return [r for r in R if r["method"] == "POST" and r["path"].endswith(path)]
def _walk(path, top, scope, inner):
    out = []
    for r in reqs(path):
        for x in (r["body"] or {}).get(top, []):
            for s in x.get(scope, []):
                out.extend(s.get(inner, []))
    return out
def spans(): return _walk("/v1/traces", "resourceSpans", "scopeSpans", "spans")
def logs(): return _walk("/v1/logs", "resourceLogs", "scopeLogs", "logRecords")
def A(x): return {a["key"]: a["value"] for a in x.get("attributes", [])}
def V(x, k):
    v = A(x).get(k)
    if v is None: return None
    for t in ("stringValue", "boolValue"):
        if t in v: return v[t]
    if "intValue" in v: return int(v["intValue"])
    return v
# commits(): the factory.git.commit logs; commit(h): the ones of the commit h
def commits(): return lg("factory.git.commit")
def commit(h): return [l for l in commits() if V(l, "vcs.ref.head.revision") == h]
def sp(name=None): return [s for s in spans() if name is None or s["name"] == name]
# by(command): the lock.run spans of that command, in full capture
def by(c): return [s for s in sp("lock.run") if V(s, "command") == c]
def lg(event=None): return [l for l in logs() if event is None or V(l, "event.name") == event]
def inc(): return [l for l in logs() if "lock.incident" in A(l)]
def notes(): return [l for l in logs() if V(l, "event.name") == "operator.notify"]
def agent_logs(): return [l for l in logs() if V(l, "event.name") == "agent.lifecycle"]
def code(s): return s.get("status", {}).get("code")
# the points of the histograms and sums; ok=True: only those of requests answered 200
def received(ok=False):
    return [m for r in reqs("/v1/metrics") if not ok or r["status"] == 200
            for x in (r["body"] or {}).get("resourceMetrics", [])
            for s in x.get("scopeMetrics", []) for m in s.get("metrics", [])]
def points(name, kind, ok=False): return [p for m in received(ok) if m["name"] == name and kind in m for p in m[kind]["dataPoints"]]
def hist(name, ok=False): return points("factory.lock.%s.duration" % name, "histogram", ok)
def adds(name): return points("factory.code." + name, "sum")
def count(ps): return sum(int(p["count"]) for p in ps)
def total(ps): return sum(int(p["asInt"]) for p in ps)
def labels(p): return {a["key"]: a["value"].get("stringValue") for a in p["attributes"]}
def ms(ns): return int(ns) / 1e6
T = "\n".join(r["text"] for r in R)
'
# q <mock folder> <python code>: runs the code with the requests of the mock loaded.
# FROM=<n> q ... looks only at the requests after the n first.
q() { python3 -B -c "$PRE
$2" "$1" 2>&1; }

# ---------------------------------------------------------------- the factory, its settings and its spool

spool_file() { printf '%s/state/telemetry/events.jsonl' "$F"; }
# settings <line> ...: lines added to the factory.env of the scratch factory.
settings() { local line; for line in "$@"; do printf '%s\n' "$line" >> "$F/factory.env"; done; }
# enable: telemetry on, with the endpoint of the mock in $M_PORT.
enable() { settings "OTEL_EXPORTER_OTLP_ENDPOINT=\"http://127.0.0.1:$M_PORT\""; }
# once [VAR=value ...]: the export of the spool, as a user runs it; $RC is its status.
once() {
  RC=0
  env "$@" "$F/bin/telemetry.py" --once > "$SCRATCH/once.out" 2>&1 || RC=$?
}
# spool_count <name>: the lines of the spool that are a span of that name or a log of that event.
spool_count() {
  python3 -B -c '
import json, os, sys
n = 0
if os.path.exists(sys.argv[1]):
    for line in open(sys.argv[1], encoding="utf-8"):
        r = json.loads(line)
        if r.get("name") == sys.argv[2] or r.get("attrs", {}).get("event.name") == sys.argv[2]:
            n += 1
print(n)' "$(spool_file)" "$1"
}
spool_lines() { if [ -f "$(spool_file)" ]; then wc -l < "$(spool_file)" | tr -d ' '; else echo 0; fi; }
# lock <arguments>: bin/factory lock; $RC is its status, $SCRATCH/out and $SCRATCH/err what it printed.
lock() {
  RC=0
  "$F/bin/factory" lock "$@" > "$SCRATCH/out" 2> "$SCRATCH/err" || RC=$?
}
OUT() { cat "$SCRATCH/out"; }
ERR() { cat "$SCRATCH/err"; }
now() { python3 -B -c 'import time; print("%.6f" % time.time())'; }
# rid <factory real path> <round>, tid <round id> [<item>]: the identifiers of otel-core-and-exporter.
rid() { python3 -B -c 'import hashlib, sys
print(hashlib.sha256(("walden-agentic-factory/round\0" + sys.argv[1] + "\0" + sys.argv[2]).encode()).hexdigest()[:16])' "$1" "$2"; }
tid() { python3 -B -c 'import hashlib, sys
s = "trace\0" + sys.argv[1] + ("\0" + sys.argv[2] if len(sys.argv) > 2 else "")
print(hashlib.sha256(s.encode()).hexdigest()[:32])' "$@"; }
round_of() { sed -n 's/^ROUND="\(.*\)"$/\1/p' "$F/factory.env"; }
# round_trace / item_trace <item>: the trace identifiers of this factory's round and of an item.
round_trace() { tid "$(rid "$F" "$(round_of)")"; }
item_trace() { tid "$(rid "$F" "$(round_of)")" "$1"; }


# item_row <item> <feature cell> [<holder cell>]: populates canonical board/events.jsonl via
# bin/factory item add (idempotent, preserving panes.tsv) and writes the Items table of board/STATUS.md.
item_row() {
  if [ ! -f "$SCRATCH/STATUS.template" ]; then cp "$F/board/STATUS.md" "$SCRATCH/STATUS.template"; fi
  if [ -n "$WT" ] && ! grep -q "\"type\":\"item.added\",\"item\":\"$1\"" "$F/board/events.jsonl" 2> /dev/null; then
    local wt_rel repo orch saved_panes=""
    wt_rel=${WT#"$F"/}
    repo=${wt_rel#wt/}; repo=${repo%%/*}
    orch=$(awk -F '\t' '$1 !~ /^#/ && $2 == "orchestrator" { print $1; exit }' "$F/team.tsv")
    if [ -f "$F/state/panes.tsv" ]; then
      saved_panes="$SCRATCH/panes.saved.$$"
      cp "$F/state/panes.tsv" "$saved_panes"
    fi
    mkdir -p "$F/state"
    printf '%s\tw0:orch\n' "$orch" > "$F/state/panes.tsv"
    HERDR_PANE_ID=w0:orch "$F/bin/factory" item add "$1" --title "Item $1" --kind feature --source "test" --worktree "$repo=$wt_rel" --feature "$2" > "$SCRATCH/item-add.out" 2>&1 || fail "$(nm "item add $1")" "$(cat "$SCRATCH/item-add.out")"
    if [ -n "$saved_panes" ]; then
      mv "$saved_panes" "$F/state/panes.tsv"
    else
      rm -f "$F/state/panes.tsv"
    fi
  fi
  rm -f "$F/board/STATUS.md"
  awk -v row="| 1 | $1 | $2 | spec | ${3:-t-spec} | |" '
    { print } /^\| --- / && !done { print row; done = 1 }' "$SCRATCH/STATUS.template" > "$F/board/STATUS.md"
}
# hold <resource> <release file> [<command>]: a holder of the resource in the background that keeps it
# until the test creates the file, and then runs the command; HOLDER is its pid, and the lock is
# held when this returns.
hold() {
  rm -f "$LOCKS/$1.lock/owner"
  "$F/bin/factory" lock "$1" -- sh -c "while [ ! -e '$2' ]; do sleep 0.05; done; ${3:-true}" > /dev/null 2>&1 &
  HOLDER=$!; BG_PIDS="$BG_PIDS $HOLDER"
  if ! wait_for "$LOCKS/$1.lock/owner"; then fail "$(nm "a holder of $1 starts")"; fi
}
# wait_waiting <errfile> <resource>: until the waiting call prints "waiting " on stderr or enters
# its queue folder. It gives up after 10 seconds.
wait_waiting() {
  local errf=$1 res=$2 n=0
  while ! grep -q 'waiting ' "$errf" 2> /dev/null && [ -z "$(ls -A "$LOCKS/$res.queue" 2> /dev/null)" ]; do
    n=$((n + 1))
    if [ "$n" -gt 200 ]; then return 1; fi
    sleep 0.05
  done
}
# waiter <resource> <word>: a call in the background that echoes the word; WAITER is its pid, and it
# waits behind the holder when this returns.
waiter() {
  local errf="$SCRATCH/waiter-$1-$2.err"
  : > "$errf"
  "$F/bin/factory" lock "$1" --poll 1 -- echo "$2" > /dev/null 2> "$errf" &
  WAITER=$!; BG_PIDS="$BG_PIDS $WAITER"
  if ! wait_waiting "$errf" "$1"; then fail "$(nm "a call waits for $1")"; fi
}
# ended <pid>: waits for a process of the test; $RC is its status.
ended() { RC=0; wait "$1" 2> /dev/null || RC=$?; }
# panes: state/panes.tsv with the pane p-7 of wf-impl and p-8 of wf-rev.
panes() { mkdir -p "$F/state"; printf 'wf-impl\tp-7\tt-1\nwf-rev\tp-8\tt-1\n' > "$F/state/panes.tsv"; }
# hold_in <folder> <release file>: as hold, a holder of plain started in the folder; its journal is
# complete when this returns.
hold_in() {
  rm -f "$SCRATCH/held"
  ( cd "$1" && exec "$F/bin/factory" lock plain -- sh -c ": > '$SCRATCH/held'; while [ ! -e '$2' ]; do sleep 0.05; done" ) > /dev/null 2>&1 &
  HOLDER=$!; BG_PIDS="$BG_PIDS $HOLDER"
  if ! wait_for "$SCRATCH/held"; then fail "$(nm "a holder of plain starts")"; fi
}
# behind <folder> <word>: a holder of plain started in the folder, a waiter of wf-rev behind it, and
# both ended. HERDR_PANE_ID in front of the call is the pane of the holder.
behind() {
  rm -f "$SCRATCH/release"
  hold_in "$1" "$SCRATCH/release"
  HERDR_PANE_ID=p-8 waiter plain "$2"
  touch "$SCRATCH/release"
  ended "$WAITER"
  eq "the call $2, which waited, exits 0" "$RC" 0
  ended "$HOLDER"
}
# dead_pid: the number of a process that has ended.
dead_pid() { sh -c 'exit 0' & wait "$!" 2> /dev/null; echo "$!"; }
# spool_exits <command>: the exit_code of each lock.run line of the spool that has that command.
spool_exits() {
  python3 -B -c '
import json, sys
rs = [json.loads(line) for line in open(sys.argv[1], encoding="utf-8")]
print(",".join(str(r["attrs"]["exit_code"]) for r in rs
               if r.get("name") == "lock.run" and r.get("content", {}).get("command") == sys.argv[2]))' "$(spool_file)" "$1"
}

# ================================================================ R2

c_R2_AC2() {
  begin R2.AC2; start_mock; enable
  expect_gone "$(nm "there is no state/telemetry before the call")" "$F/state/telemetry"
  lock plain -- true
  eq "the call exits 0" "$RC" 0
  expect_exists "$(nm "state/telemetry exists after it")" "$F/state/telemetry"
  eq "the spool has one line" "$(spool_lines)" 1
  eq "which is the lock.run span" "$(python3 -B -c '
import json, sys
r = json.loads(open(sys.argv[1], encoding="utf-8").readline())
print(r["kind"], r["name"])' "$(spool_file)")" "span lock.run"
  end_crit
}

# ================================================================ R3

c_R3_AC1() {
  begin R3.AC1; start_mock; enable
  lock plain -- true
  eq "no request is sent by the call itself" "$(nreq "$M_DIR")" 0
  once
  eq "the export succeeds" "$RC" 0
  eq "exactly one span is received" "$(q "$M_DIR" 'print(len(spans()))')" 1
  eq "named lock.run" "$(q "$M_DIR" 'print(spans()[0]["name"])')" "lock.run"
  eq "in the one traces request of the export" "$(q "$M_DIR" 'print(len(reqs("/v1/traces")))')" 1
  end_crit
}

c_R3_AC2() {
  begin R3.AC2; start_mock; enable
  lock plain -- true
  once
  eq "the span has lock.resource = plain" "$(q "$M_DIR" 'print(V(sp("lock.run")[0], "lock.resource"))')" "plain"
  end_crit
}

# three_calls: a call that succeeds, one that exits 7, one stopped by --run-timeout, exported.
three_calls() {
  lock plain -- true
  eq "the first call exits 0" "$RC" 0
  lock plain -- sh -c 'exit 7'
  eq "the second call exits 7" "$RC" 7
  "$F/bin/factory" lock plain --run-timeout 1 -- sleep 30 > /dev/null 2> "$SCRATCH/err"
  eq "the third call exits 124" "$?" 124
  once
  eq "the export succeeds" "$RC" 0
  eq "three spans are received" "$(q "$M_DIR" 'print(len(sp("lock.run")))')" 3
}

c_R3_AC3() {
  begin R3.AC3; start_mock; enable
  three_calls
  eq "exit_code is 0, 7 and 124" "$(q "$M_DIR" 'print(",".join(str(V(s, "exit_code")) for s in sp("lock.run")))')" "0,7,124"
  eq "exit_code is an integer" "$(q "$M_DIR" 'print(A(sp("lock.run")[1])["exit_code"])')" "{'intValue': '7'}"
  end_crit
}

c_R3_AC4() {
  begin R3.AC4; start_mock; enable
  three_calls
  eq "status.code is 1, 2 and 2" "$(q "$M_DIR" 'print(",".join(str(code(s)) for s in sp("lock.run")))')" "1,2,2"
  end_crit
}

c_R3_AC7() {
  begin R3.AC7; start_mock; enable
  three_calls
  eq "timed_out is false, false and true" "$(q "$M_DIR" 'print(",".join(str(V(s, "timed_out")) for s in sp("lock.run")))')" "False,False,True"
  eq "timed_out is a boolean" "$(q "$M_DIR" 'print(A(sp("lock.run")[2])["timed_out"])')" "{'boolValue': True}"
  end_crit
}

c_R3_AC11() {
  begin R3.AC11; start_mock; enable
  local n
  lock plain -- echo cmd-marker-5c1e
  once FACTORY_OTEL_CAPTURE=full
  eq "in full capture the span is received" "$(q "$M_DIR" 'print(len(sp("lock.run")))')" 1
  has "and its command holds the marker" "$(q "$M_DIR" 'print(V(sp("lock.run")[0], "command"))')" "cmd-marker-5c1e"
  n=$(nreq "$M_DIR")
  lock plain -- echo cmd-marker-5c1e
  once
  eq "in metadata capture the span is received" "$(FROM=$n q "$M_DIR" 'print(len(sp("lock.run")))')" 1
  eq "and no request holds the marker" "$(FROM=$n q "$M_DIR" 'print("cmd-marker-5c1e" in T)')" "False"
  eq "it has no command attribute" "$(FROM=$n q "$M_DIR" 'print(V(sp("lock.run")[0], "command"))')" "None"
  end_crit
}

c_R3_AC14() {
  begin R3.AC14; start_mock; enable
  lock plain --recover
  eq "--recover on a resource that is not dirty exits 1" "$RC" 1
  lock plain --clear
  eq "--clear on a free resource exits 0" "$RC" 0
  lock plain --bogus -- true
  eq "an unknown option exits 2" "$RC" 2
  lock plain --
  eq "a call with no command exits 2" "$RC" 2
  eq "none of them wrote a lock.run line" "$(spool_count lock.run)" 0
  lock plain -- true
  eq "contrast: a call that runs a command writes one" "$(spool_count lock.run)" 1
  end_crit
}

c_R2_AC3() {
  begin R2.AC3; start_mock; enable; settings 'FACTORY_OTEL_CAPTURE=full'
  local arg n pid loops=""
  arg=$(head -c 3000 /dev/zero | tr '\0' 'x')
  for n in 1 2 3 4 5 6 7 8; do
    ( for _ in $(seq 25); do "$F/bin/factory" lock "r$n" -- true "$arg" > /dev/null 2>&1; done ) &
    loops="$loops $!"; BG_PIDS="$BG_PIDS $!"
  done
  for pid in $loops; do wait "$pid" 2> /dev/null; done
  eq "the spool has 200 lines" "$(spool_lines)" 200
  eq "each is a JSON object of a lock.run span" "$(python3 -B -c '
import json, sys
n = 0
for line in open(sys.argv[1], encoding="utf-8"):
    r = json.loads(line)
    assert isinstance(r, dict) and r["kind"] == "span" and r["name"] == "lock.run"
    n += 1
print(n)' "$(spool_file)" 2>&1)" 200
  once
  eq "the export succeeds" "$RC" 0
  eq "200 lock.run spans are exported" "$(q "$M_DIR" 'print(len(sp("lock.run")))')" 200
  end_crit
}

c_R2_AC10() {
  begin R2.AC10; start_mock; enable
  mkdir "$SCRATCH/outside"
  ( cd "$SCRATCH/outside" && "$F/bin/factory" lock plain -- true > /dev/null 2>&1 )
  if ! new_repo other nobody; then fail "$(nm "a worktree no row names")"; end_crit; return; fi
  ( cd "$WT" && "$F/bin/factory" lock plain -- true > /dev/null 2>&1 )
  # a worktree named like the header of the Items table is no item either
  if ! new_repo third Feature; then fail "$(nm "a worktree named Feature")"; end_crit; return; fi
  ( cd "$WT" && "$F/bin/factory" lock plain -- true > /dev/null 2>&1 )
  once
  eq "three spans are received" "$(q "$M_DIR" 'print(len(sp("lock.run")))')" 3
  eq "all have the trace of the round" "$(q "$M_DIR" 'print(",".join(s["traceId"] for s in sp("lock.run")))')" "$(round_trace),$(round_trace),$(round_trace)"
  end_crit
}

c_R3_AC5() {
  begin R3.AC5; start_mock; enable; settings 'FACTORY_OTEL_CAPTURE=full'
  local t0 t1
  hold plain "$SCRATCH/go" "sleep 2"
  t0=$(now); touch "$SCRATCH/go"
  lock plain --poll 1 -- echo waited
  t1=$(now)
  wait "$HOLDER" 2> /dev/null
  eq "the call that waited exits 0" "$RC" 0
  local waited_dur
  waited_dur=$(python3 -B -c 'import sys; print(int(round((float(sys.argv[2]) - float(sys.argv[1])) * 1000)))' "$t0" "$t1")
  t0=$(now)
  lock plain -- echo free
  t1=$(now)
  once
  eq "the export succeeds" "$RC" 0
  eq "wait_ms of the call behind the holder is at least 1500 and at most its duration" \
    "$(DUR=$waited_dur q "$M_DIR" 's = [s for s in sp("lock.run") if V(s, "command") == "echo waited"][0]; w = V(s, "wait_ms"); print(1500 <= w <= int(os.environ["DUR"]))')" "True"
  eq "wait_ms of the call on a free resource is lower than its duration" \
    "$(DUR=$(python3 -B -c 'import sys; print(int(round((float(sys.argv[2]) - float(sys.argv[1])) * 1000)))' "$t0" "$t1") q "$M_DIR" 's = [s for s in sp("lock.run") if V(s, "command") == "echo free"][0]; print(V(s, "wait_ms") < int(os.environ["DUR"]))')" "True"
  hold plain "$SCRATCH/release"
  t0=$(now)
  lock plain --timeout 1 --poll 1 -- echo gave-up
  t1=$(now)
  eq "the call that gives up after --timeout 1 exits 75" "$RC" 75
  touch "$SCRATCH/release"; ended "$HOLDER"
  once
  eq "wait_ms of the call that gave up after --timeout 1 is at least 1000 and at most its duration" \
    "$(DUR=$(python3 -B -c 'import sys; print(int(round((float(sys.argv[2]) - float(sys.argv[1])) * 1000)))' "$t0" "$t1") q "$M_DIR" 'w = V(by("echo gave-up")[0], "wait_ms"); print(w is not None and 1000 <= w <= int(os.environ["DUR"]))')" "True"
  end_crit
}

c_R3_AC6() {
  begin R3.AC6; start_mock; enable
  local t0 t1
  t0=$(now)
  lock plain -- sleep 0.5
  t1=$(now)
  once
  eq "hold_ms is at least 500 and at most the duration of the call" \
    "$(DUR=$(python3 -B -c 'import sys; print(int(round((float(sys.argv[2]) - float(sys.argv[1])) * 1000)))' "$t0" "$t1") q "$M_DIR" 'h = V(sp("lock.run")[0], "hold_ms"); print(500 <= h <= int(os.environ["DUR"]))')" "True"
  end_crit
}

c_R3_AC8() {
  begin R3.AC8; start_mock; enable
  echo "false" > "$F/hooks/pf.post.sh"
  echo "true" > "$F/hooks/okp.post.sh"
  lock pf -- true
  eq "the call on the resource whose post hook fails exits 0" "$RC" 0
  expect_exists "$(nm "its .dirty file exists")" "$LOCKS/pf.dirty"
  lock okp -- true
  expect_gone "$(nm "the resource whose post hook succeeds has no .dirty file")" "$LOCKS/okp.dirty"
  once
  eq "two spans are received" "$(q "$M_DIR" 'print(len(sp("lock.run")))')" 2
  eq "dirty is true for the first and false for the second" "$(q "$M_DIR" 'print(",".join(str(V(s, "dirty")) for s in sp("lock.run")))')" "True,False"
  eq "dirty is a boolean" "$(q "$M_DIR" 'print(A(sp("lock.run")[0])["dirty"])')" "{'boolValue': True}"
  end_crit
}

c_R3_AC9() {
  begin R3.AC9; start_mock; enable
  if ! new_repo repo feat; then fail "$(nm "a worktree for the item")"; end_crit; return; fi
  mkdir "$WT/sub" "$SCRATCH/outside"
  ( cd "$WT/sub" && "$F/bin/factory" lock plain -- true > /dev/null 2>&1 )
  ( cd "$SCRATCH/outside" && "$F/bin/factory" lock plain -- true > /dev/null 2>&1 )
  once
  eq "two spans are received" "$(q "$M_DIR" 'print(len(sp("lock.run")))')" 2
  eq "the call in a subfolder of the worktree has the top folder of the worktree" "$(q "$M_DIR" 'print(V(sp("lock.run")[0], "worktree"))')" "<factory>/wt/repo/feat"
  eq "the call outside git has no worktree attribute" "$(q "$M_DIR" 'print("worktree" in A(sp("lock.run")[1]))')" "False"
  end_crit
}

c_R3_AC10() {
  begin R3.AC10; start_mock; enable
  if ! new_repo repo feat; then fail "$(nm "a worktree for the item")"; end_crit; return; fi
  local head
  head=$(git -C "$WT" rev-parse HEAD)
  ( cd "$WT" && "$F/bin/factory" lock plain -- true > /dev/null 2>&1 )
  once
  eq "commit_sha is the head of the worktree" "$(q "$M_DIR" 'print(V(sp("lock.run")[0], "commit_sha"))')" "$head"
  eq "and is 40 characters" "${#head}" 40
  end_crit
}

c_R3_AC12() {
  begin R3.AC12; start_mock; enable; settings 'FACTORY_OTEL_CAPTURE=full'
  local waited
  hold plain "$SCRATCH/release"
  lock plain --timeout 1 --poll 1 -- echo gave-up
  eq "a call that gives up behind the holder exits 75" "$RC" 75
  waiter plain waiter
  kill -TERM "$WAITER"
  ended "$WAITER"; waited=$RC
  touch "$SCRATCH/release"; ended "$HOLDER"
  echo "false" > "$F/hooks/dd.post.sh"
  lock dd -- true
  lock dd -- echo refused
  eq "a call on a dirty resource exits 76" "$RC" 76
  once
  eq "the spans of the two calls have exit_code 75 and 76" "$(q "$M_DIR" 'print(",".join(str(V(s, "exit_code")) for s in by("echo gave-up") + by("echo refused")))')" "75,76"
  eq "their status.code is 2" "$(q "$M_DIR" 'print(",".join(str(code(s)) for s in by("echo gave-up") + by("echo refused")))')" "2,2"
  eq "they have no hold_ms" "$(q "$M_DIR" 'print(",".join(str("hold_ms" in A(s)) for s in by("echo gave-up") + by("echo refused")))')" "False,False"
  eq "contrast: the span of a call that held the lock has hold_ms" "$(q "$M_DIR" 'print("hold_ms" in A(by("true")[0]))')" "True"
  eq "a waiter sent SIGTERM exits 143, and its span has exit_code 143 and no hold_ms" \
    "$waited $(q "$M_DIR" 's = by("echo waiter"); print(len(s), ",".join("%s %s" % (V(x, "exit_code"), "hold_ms" in A(x)) for x in s))')" "143 1 143 False"
  end_crit
}

c_R3_AC13() {
  begin R3.AC13; start_mock; enable
  local wrapper
  "$F/bin/factory" lock plain -- sh -c "echo \$\$ > '$SCRATCH/cmd.pid'; exec sleep 30" > /dev/null 2>&1 &
  wrapper=$!; BG_PIDS="$BG_PIDS $wrapper"
  if ! wait_for "$SCRATCH/cmd.pid"; then fail "$(nm "the command starts")"; end_crit; return; fi
  kill -TERM "$(cat "$SCRATCH/cmd.pid")" "$wrapper"
  RC=0; wait "$wrapper" 2> /dev/null || RC=$?
  eq "the wrapper exits 143" "$RC" 143
  once
  eq "its span has exit_code 143" "$(q "$M_DIR" 'print(",".join(str(V(s, "exit_code")) for s in sp("lock.run")))')" "143"
  end_crit
}

c_R3_AC15() {
  begin R3.AC15; start_mock; enable; settings 'FACTORY_OTEL_CAPTURE=full'
  hold plain "$SCRATCH/release"
  lock plain --timeout 1 --poll 1 -- echo gave-up
  eq "the call that gives up behind the holder exits 75" "$RC" 75
  waiter plain behind
  touch "$SCRATCH/release"
  ended "$WAITER"
  eq "released, the waiting call exits 0" "$RC" 0
  ended "$HOLDER"
  lock plain -- echo free
  echo "false" > "$F/hooks/dd.post.sh"
  lock dd -- echo setup
  lock dd -- echo refused
  eq "a call on a dirty resource exits 76" "$RC" 76
  mkdir -p "$LOCKS/st.lock"
  echo "$(dead_pid) 2026-01-01T00:00:00Z /somewhere a command" > "$LOCKS/st.lock/owner"
  lock st -- echo stale
  eq "a call on a lock left by a dead process exits 0" "$RC" 0
  has "and says that it removed the stale lock" "$(ERR)" "removing the stale lock"
  once
  eq "lock.contended is true for the two calls behind the holder" \
    "$(q "$M_DIR" 'print([V(by(c)[0], "lock.contended") for c in ("echo behind", "echo gave-up")])')" "[True, True]"
  eq "and false on a free resource, on a dirty one and on a stale lock" \
    "$(q "$M_DIR" 'print([V(by(c)[0], "lock.contended") for c in ("echo free", "echo refused", "echo stale")])')" "[False, False, False]"
  eq "it is a boolean" "$(q "$M_DIR" 'print(A(by("echo behind")[0])["lock.contended"])')" "{'boolValue': True}"
  end_crit
}

c_R3_AC16() {
  begin R3.AC16; start_mock; enable; settings 'FACTORY_OTEL_CAPTURE=full'
  local run
  lock plain -- true ok-1
  lock plain -- sh -c 'exit 7'
  eq "a command that fails: its status" "$RC" 7
  hold plain "$SCRATCH/release"
  lock plain --timeout 1 --poll 1 -- echo gave-up
  eq "a call that gives up exits 75" "$RC" 75
  waiter plain waiter
  kill -TERM "$WAITER"
  ended "$WAITER"
  eq "a call sent SIGTERM while it waits exits 143" "$RC" 143
  touch "$SCRATCH/release"; ended "$HOLDER"
  echo "false" > "$F/hooks/dd.post.sh"
  lock dd -- echo setup
  lock dd -- echo refused
  eq "a call on a dirty resource exits 76" "$RC" 76
  lock plain --run-timeout 1 -- sleep 30
  eq "a call stopped by --run-timeout exits 124" "$RC" 124
  echo "false" > "$F/hooks/pf.pre.sh"
  lock pf -- echo pre
  eq "a call whose pre hook fails exits 70" "$RC" 70
  "$F/bin/factory" lock plain -- sh -c "echo \$\$ > '$SCRATCH/cmd.pid'; exec sleep 30" in-hold > /dev/null 2>&1 &
  run=$!; BG_PIDS="$BG_PIDS $run"
  if ! wait_for "$SCRATCH/cmd.pid"; then fail "$(nm "the command starts")"; end_crit; return; fi
  kill -TERM "$run" "$(cat "$SCRATCH/cmd.pid")"
  ended "$run"
  eq "a call sent SIGTERM while its command runs exits 143" "$RC" 143
  lock plain -- sh -c 'exit 75'
  eq "a command that itself exits 75 under the lock" "$RC" 75
  once
  eq "lock.outcome of the nine calls" "$(q "$M_DIR" '
s = [by(c) for c in ("true ok-1", "sh -c exit 7", "echo gave-up", "echo refused", "sleep 30", "echo pre")]
s.append([x for x in sp("lock.run") if (V(x, "command") or "").endswith(" in-hold")])
s += [by("echo waiter"), by("sh -c exit 75")]
print(",".join(str(V(x[0], "lock.outcome")) if len(x) == 1 else "spans:%d" % len(x) for x in s))')" \
    "completed,failed,wait_timeout,dirty,run_timeout,failed,interrupted,interrupted,failed"
  eq "it is a string" "$(q "$M_DIR" 'print(A(by("true ok-1")[0])["lock.outcome"])')" "{'stringValue': 'completed'}"
  end_crit
}

c_R3_AC17() {
  begin R3.AC17; start_mock; enable; settings 'FACTORY_OTEL_CAPTURE=full'
  panes
  HERDR_PANE_ID=p-7 lock plain -- echo seven
  HERDR_PANE_ID=p-9 lock plain -- echo nine
  lock plain -- echo none
  once
  eq "the three spans are received" "$(q "$M_DIR" 'print(len(sp("lock.run")))')" 3
  eq "agent.name of the call from the pane of wf-impl" "$(q "$M_DIR" 'print(V(by("echo seven")[0], "agent.name"))')" "wf-impl"
  eq "none for a pane no row names, and none without a pane" \
    "$(q "$M_DIR" 'print(["agent.name" in A(by(c)[0]) for c in ("echo nine", "echo none")])')" "[False, False]"
  end_crit
}

c_R3_AC18() {
  begin R3.AC18; start_mock; enable; settings 'FACTORY_OTEL_CAPTURE=full'
  panes
  if ! new_repo repo feat; then fail "$(nm "a worktree")"; end_crit; return; fi
  local head
  head=$(git -C "$WT" rev-parse HEAD)
  HERDR_PANE_ID=p-7 hold_in "$WT" "$SCRATCH/release"
  eq "while it holds, the journal has the pane of the holder" "$(cat "$LOCKS/plain.lock/pane" 2> /dev/null)" "p-7"
  eq "and owner as before" "$(cut -d' ' -f1 "$LOCKS/plain.lock/owner")" "$HOLDER"
  eq "root as before" "$(cat "$LOCKS/plain.lock/root")" "$F"
  eq "and head as before" "$(cat "$LOCKS/plain.lock/head")" "$WT
$head"
  HERDR_PANE_ID=p-8 waiter plain behind
  touch "$SCRATCH/release"
  ended "$WAITER"
  eq "the waiting call exits 0" "$RC" 0
  ended "$HOLDER"
  # contrast: a holder whose telemetry is disabled writes no pane
  rm -f "$SCRATCH/release"
  OTEL_EXPORTER_OTLP_ENDPOINT='' HERDR_PANE_ID=p-7 hold_in "$WT" "$SCRATCH/release"
  expect_exists "$(nm "a disabled holder has its journal")" "$LOCKS/plain.lock/owner"
  expect_gone "$(nm "and no pane file")" "$LOCKS/plain.lock/pane"
  HERDR_PANE_ID=p-8 waiter plain behind-disabled
  touch "$SCRATCH/release"
  ended "$WAITER"; ended "$HOLDER"
  once
  eq "lock.holder.agent of the waiter" "$(q "$M_DIR" 'print(V(by("echo behind")[0], "lock.holder.agent"))')" "wf-impl"
  eq "the span of the holder, which found the resource free, has none" \
    "$(q "$M_DIR" 'h = [s for s in sp("lock.run") if V(s, "lock.contended") is False]; print(len(h), "lock.holder.agent" in A(h[0]), V(h[0], "agent.name"))')" "1 False wf-impl"
  eq "no lock.holder.agent behind a holder with no pane" \
    "$(q "$M_DIR" 's = by("echo behind-disabled")[0]; print(V(s, "lock.contended"), "lock.holder.agent" in A(s))')" "True False"
  end_crit
}

c_R3_AC19() {
  begin R3.AC19; start_mock; enable; settings 'FACTORY_OTEL_CAPTURE=full'
  panes
  if ! new_repo repo feat; then fail "$(nm "a worktree for the item")"; end_crit; return; fi
  item_row B feat
  mkdir "$SCRATCH/outside"
  HERDR_PANE_ID=p-7 behind "$WT" in-item
  HERDR_PANE_ID=p-7 behind "$SCRATCH/outside" out-of-git
  once
  eq "lock.holder.item of a holder in the worktree of B" "$(q "$M_DIR" 'print(V(by("echo in-item")[0], "lock.holder.item"))')" "B"
  eq "none for a holder outside git, which still has its agent" \
    "$(q "$M_DIR" 's = by("echo out-of-git")[0]; print("lock.holder.item" in A(s), V(s, "lock.holder.agent"))')" "False wf-impl"
  end_crit
}

c_R3_AC20() {
  begin R3.AC20; start_mock; enable; settings 'FACTORY_OTEL_CAPTURE=full'
  panes
  mkdir "$SCRATCH/outside"
  ensure_factory_bin
  local first=$F second="$SCRATCH/factory2"
  if ! "$FACTORY_BIN" init "$second" --skill "$SKILL" --name "other round" --prefix u > "$SCRATCH/init2.out" 2>&1; then
    fail "$(nm "a second factory")" "$(cat "$SCRATCH/init2.out")"; end_crit; return
  fi
  F=$second
  grep -v '^LOCK_DIR=' "$F/factory.env" > "$F/factory.env.new"; mv "$F/factory.env.new" "$F/factory.env"
  settings "LOCK_DIR=\"$LOCKS\""; enable; panes
  if ! new_repo elsewhere feat; then fail "$(nm "a worktree of the second factory")"; F=$first; end_crit; return; fi
  item_row B feat
  HERDR_PANE_ID=p-7 hold_in "$WT" "$SCRATCH/release"
  F=$first
  eq "the holder is of the second factory" "$(cat "$LOCKS/plain.lock/root")" "$second"
  HERDR_PANE_ID=p-8 waiter plain behind-other
  touch "$SCRATCH/release"
  ended "$WAITER"
  eq "the waiting call exits 0" "$RC" 0
  ended "$HOLDER"
  HERDR_PANE_ID=p-7 behind "$SCRATCH/outside" behind-own
  once
  eq "lock.holder.other_factory, a boolean, and no agent or item of the holder" \
    "$(q "$M_DIR" 's = by("echo behind-other")[0]; print(A(s).get("lock.holder.other_factory"), "lock.holder.agent" in A(s), "lock.holder.item" in A(s))')" "{'boolValue': True} False False"
  eq "contrast: behind a holder of the same factory, its agent and no other_factory" \
    "$(q "$M_DIR" 's = by("echo behind-own")[0]; print(V(s, "lock.holder.agent"), "lock.holder.other_factory" in A(s))')" "wf-impl False"
  end_crit
}

c_R3_AC21() {
  begin R3.AC21; start_mock; enable; settings 'FACTORY_OTEL_CAPTURE=full'
  hold plain "$SCRATCH/release"
  waiter plain behind
  touch "$SCRATCH/release"
  ended "$WAITER"
  eq "the call that waited exits 0" "$RC" 0
  ended "$HOLDER"
  lock plain -- echo free
  once
  eq "wait_ms + hold_ms is the duration of the span, within 2 ms" "$(q "$M_DIR" '
out = []
for c in ("echo behind", "echo free"):
    s = by(c)[0]
    d = (int(s["endTimeUnixNano"]) - int(s["startTimeUnixNano"])) / 1e6
    out.append(abs(V(s, "wait_ms") + V(s, "hold_ms") - d) <= 2)
print(out)')" "[True, True]"
  end_crit
}

# ================================================================ R4

# incident_sequence: a run stopped by --run-timeout, a run whose post hook fails, a --recover that
# fails, one that succeeds, a post hook that fails again and a --clear; then the export. NLINES is
# the number of lines those calls added to incidents.log.
incident_sequence() {
  local before=0
  if [ -f "$LOCKS/incidents.log" ]; then before=$(wc -l < "$LOCKS/incidents.log" | tr -d ' '); fi
  echo 'echo saved > "$LOCK_STATE/saved"' > "$F/hooks/d1.pre.sh"
  printf '[ ! -e "%s/fail" ]\n' "$SCRATCH" > "$F/hooks/d1.post.sh"
  echo "false" > "$F/hooks/d2.post.sh"
  "$F/bin/factory" lock plain --run-timeout 1 -- sleep 30 > /dev/null 2>&1
  touch "$SCRATCH/fail"
  lock d1 -- true
  lock d1 --recover
  eq "a --recover that fails exits 1" "$RC" 1
  rm -f "$SCRATCH/fail"
  lock d1 --recover
  eq "a --recover that succeeds exits 0" "$RC" 0
  lock d2 -- true
  lock d2 --clear
  eq "--clear exits 0" "$RC" 0
  NLINES=$(( $(wc -l < "$LOCKS/incidents.log" | tr -d ' ') - before ))
  once
  eq "the export succeeds" "$RC" 0
}
c_R4_AC1() {
  begin R4.AC1; start_mock; enable
  incident_sequence
  eq "the calls added six lines to incidents.log" "$NLINES" 6
  eq "six incident logs are received" "$(q "$M_DIR" "print(len(inc()))")" 6
  end_crit
}

c_R4_AC2() {
  begin R4.AC2; start_mock; enable
  incident_sequence
  eq "the kinds, in order" "$(q "$M_DIR" "print(','.join(V(l, 'lock.incident') for l in inc()))")" "timed-out,dirty,recover-failed,recovered,dirty,cleared"
  eq "the resources, in order" "$(q "$M_DIR" "print(','.join(V(l, 'lock.resource') for l in inc()))")" "plain,d1,d1,d1,d2,d2"
  eq "each log has event.name lock.incident" "$(q "$M_DIR" "print(set(V(l, 'event.name') for l in inc()))")" "{'lock.incident'}"
  end_crit
}

c_R4_AC3() {
  begin R4.AC3; start_mock; enable
  incident_sequence
  eq "WARN for timed-out, dirty and recover-failed, INFO for recovered and cleared" \
    "$(q "$M_DIR" "print(','.join(l['severityText'] for l in inc()))")" "WARN,WARN,WARN,INFO,WARN,INFO"
  end_crit
}

c_R4_AC4() {
  begin R4.AC4; start_mock; enable
  local n
  "$F/bin/factory" lock plain --run-timeout 1 -- sh -c 'sleep 30' inc-marker-3b7d > /dev/null 2>&1
  once FACTORY_OTEL_CAPTURE=full
  eq "in full capture the incident log is received" "$(q "$M_DIR" "print(len(inc()))")" 1
  has "its lock.incident.detail holds the marker" "$(q "$M_DIR" "print(V(inc()[0], 'lock.incident.detail'))")" "inc-marker-3b7d"
  n=$(nreq "$M_DIR")
  "$F/bin/factory" lock plain --run-timeout 1 -- sh -c 'sleep 30' inc-marker-3b7d > /dev/null 2>&1
  once
  eq "in metadata capture the incident log is received" "$(FROM=$n q "$M_DIR" "print(len(inc()))")" 1
  eq "and no request holds the marker" "$(FROM=$n q "$M_DIR" 'print("inc-marker-3b7d" in T)')" "False"
  end_crit
}

c_R4_AC5() {
  begin R4.AC5; start_mock; enable
  if ! new_repo repo feat; then fail "$(nm "a worktree for the item")"; end_crit; return; fi
  item_row B feat
  ( cd "$WT" && "$F/bin/factory" lock plain --run-timeout 1 -- sh -c 'sleep 30' > /dev/null 2>&1 )
  once
  eq "the incident log has the spanId of the lock.run span" \
    "$(q "$M_DIR" "print(inc()[0]['spanId'] == sp('lock.run')[0]['spanId'])")" "True"
  eq "and the traceId of that span" "$(q "$M_DIR" "print(inc()[0]['traceId'] == sp('lock.run')[0]['traceId'])")" "True"
  eq "which is the trace of item B" "$(q "$M_DIR" "print(inc()[0]['traceId'])")" "$(item_trace B)"
  end_crit
}

# ================================================================ R5

# worktree_setup: the worktree of feat with item B in board/events.jsonl (and its generated boards),
# the specification committed, and the subcommand-aware stand-in walden. approve <arguments> runs
# bin/factory approve as the assistant (outside agent panes).
worktree_setup() {
  if ! new_repo repo feat; then fail "$(nm "a worktree for the item")"; return 1; fi
  local doc
  for doc in requirements design; do
    mkdir -p "$WT/.walden/specs/feat"
    printf '%s\n' "---" "status: in-review" "approved_at:" "---" "" "# The $doc" "" "One sentence." > "$WT/.walden/specs/feat/$doc.md"
    tgit -C "$WT" add ".walden/specs/feat/$doc.md"; tgit -C "$WT" commit -q -m "$doc of feat"
  done
  mkdir -p "$F/state"
  if ! grep -q '^t-orchestrator	' "$F/state/panes.tsv" 2> /dev/null; then
    printf 't-orchestrator\tw0:orch\n' >> "$F/state/panes.tsv"
  fi
  if ! grep -q '^t-reviewer	' "$F/state/panes.tsv" 2> /dev/null; then
    printf 't-reviewer\tw0:rev\n' >> "$F/state/panes.tsv"
  fi
  if ! HERDR_PANE_ID=w0:orch "$F/bin/factory" item add B --title "Item B" --kind feature --source "test" \
      --worktree "repo=wt/repo/feat" --feature feat > "$SCRATCH/item-add.out" 2>&1; then
    fail "$(nm "item add B")" "$(cat "$SCRATCH/item-add.out")"
    return 1
  fi
  BIN="$SCRATCH/standin"; mkdir -p "$BIN" "$SCRATCH/outside"
  cat > "$BIN/walden" <<STUB
#!/bin/sh
case "\$1" in
  status)
    if [ -f "$SCRATCH/walden-status-fail" ]; then
      echo "walden status boom" >&2
      exit 1
    fi
    printf '{"ok":true,"result":{"documents":[{"name":"requirements.md","status":"in-review","fresh":true},{"name":"design.md","status":"in-review","fresh":true}]}}\n'
    exit 0
    ;;
  review)
    echo "Summary: review gate approved"
    exit 0
    ;;
  release)
    echo "RELEASABLE"
    exit 0
    ;;
  *)
    echo "Summary: ok"
    exit 0
    ;;
esac
STUB
  chmod +x "$BIN/walden"
  rm -f "$SCRATCH/walden-status-fail"
}
approve() {
  RC=0
  ( cd "$WT" && env -u HERDR_PANE_ID PATH="$BIN:$PATH" "$F/bin/factory" approve "$@" ) > "$SCRATCH/out" 2> "$SCRATCH/err" || RC=$?
}
# three_approvals: an approved call, a refused one (the last round 0 found a major) and one that
# could not check (walden status failing after a new commit so idempotency does not short-circuit),
# then the export.
three_approvals() {
  worktree_setup || return 1
  HEAD_BEFORE=$(git -C "$WT" rev-parse HEAD)
  approve B requirements
  eq "the approved call exits 0" "$RC" 0
  if ! HERDR_PANE_ID=w0:orch "$F/bin/factory" assign B --to t-reviewer --step round0 --on design --commit "repo=$HEAD_BEFORE" > "$SCRATCH/assign.out" 2>&1; then
    fail "$(nm "assign B round0")" "$(cat "$SCRATCH/assign.out")"
    return 1
  fi
  if ! printf '{"round":0,"on":"design","commits":{"repo":"%s"},"findings":[{"severity":"major","owner":"t-spec","place":"design.md:1","title":"No lock"}]}\n' "$HEAD_BEFORE" \
      | HERDR_PANE_ID=w0:rev "$F/bin/factory" review submit B --file - > "$SCRATCH/review.out" 2>&1; then
    fail "$(nm "review submit B round0")" "$(cat "$SCRATCH/review.out")"
    return 1
  fi
  approve B design
  eq "the refused call exits 1" "$RC" 1
  REFUSED_ERR=$(cat "$SCRATCH/err")
  echo "More text." >> "$WT/.walden/specs/feat/requirements.md"
  tgit -C "$WT" add ".walden/specs/feat/requirements.md"; tgit -C "$WT" commit -q -m "revise requirements"
  HEAD_AFTER=$(git -C "$WT" rev-parse HEAD)
  : > "$SCRATCH/walden-status-fail"
  approve B requirements
  eq "the call that could not check exits 2" "$RC" 2
  rm -f "$SCRATCH/walden-status-fail"
  once
  eq "the export succeeds" "$RC" 0
}

c_R5_AC1() {
  begin R5.AC1; start_mock; enable
  three_approvals || { end_crit; return; }
  eq "three spans named walden.approve are received" "$(q "$M_DIR" 'print(len(sp()), set(s["name"] for s in sp()))')" "3 {'walden.approve'}"
  end_crit
}

c_R5_AC2() {
  begin R5.AC2; start_mock; enable
  three_approvals || { end_crit; return; }
  eq "the refused call has walden.feature feat and walden.phase design" "$(q "$M_DIR" 's = sp()[1]; print(V(s, "walden.feature"), V(s, "walden.phase"))')" "feat design"
  end_crit
}

c_R5_AC3() {
  begin R5.AC3; start_mock; enable
  three_approvals || { end_crit; return; }
  eq "exit_code is 0, 1 and 2" "$(q "$M_DIR" 'print(",".join(str(V(s, "exit_code")) for s in sp()))')" "0,1,2"
  eq "status.code is 1, 2 and 2" "$(q "$M_DIR" 'print(",".join(str(code(s)) for s in sp()))')" "1,2,2"
  end_crit
}

c_R5_AC4() {
  begin R5.AC4; start_mock; enable
  three_approvals || { end_crit; return; }
  eq "approve.outcome is approved, refused and unchecked" "$(q "$M_DIR" 'print(",".join(V(s, "approve.outcome") for s in sp()))')" "approved,refused,unchecked"
  end_crit
}

c_R5_AC5() {
  begin R5.AC5; start_mock; enable
  three_approvals || { end_crit; return; }
  local reason
  reason=$(printf '%s\n' "$REFUSED_ERR" | sed -n 's/^factory approve: //p' | head -n 1)
  eq "the reason is the first refusal line without leading prefix" "$reason" "the last round 0 of the design of B found 0 blocker and 1 major"
  eq "approve.reason of the refused span is that text" "$(q "$M_DIR" 'print(V(sp()[1], "approve.reason"))')" "$reason"
  eq "the approved span has no approve.reason" "$(q "$M_DIR" 'print("approve.reason" in A(sp()[0]))')" "False"
  end_crit
}

c_R5_AC6() {
  begin R5.AC6; start_mock; enable
  three_approvals || { end_crit; return; }
  approve NOPE requirements
  eq "the unresolved contrast call exits 1" "$RC" 1
  once
  eq "the contrast export succeeds" "$RC" 0
  eq "the approved span has the worktree" "$(q "$M_DIR" 'print(V(sp()[0], "worktree"))')" "<factory>/wt/repo/feat"
  eq "and the commit of its head" "$(q "$M_DIR" 'print(V(sp()[0], "commit_sha"))')" "$HEAD_BEFORE"
  eq "the unchecked span after step 10 has the worktree and new commit" "$(q "$M_DIR" 's = sp()[2]; print(V(s, "worktree"), V(s, "commit_sha"))')" "<factory>/wt/repo/feat $HEAD_AFTER"
  eq "the unresolved contrast span has neither" "$(q "$M_DIR" 'a = A(sp()[3]); print("worktree" in a, "commit_sha" in a)')" "False False"
  end_crit
}

c_R5_AC7() {
  begin R5.AC7; start_mock; enable
  worktree_setup || { end_crit; return; }
  approve
  eq "no argument exits 2" "$RC" 2
  approve B bogus
  eq "the phase bogus exits 2" "$RC" 2
  approve B design --bogus
  eq "unknown option exits 2" "$RC" 2
  eq "none of them wrote a walden.approve line" "$(spool_count walden.approve)" 0
  approve B requirements
  eq "contrast: an approved call writes one" "$(spool_count walden.approve)" 1
  end_crit
}

# ================================================================ R6

# pf <arguments>: bin/factory preflight with the stand-in walden first in PATH.
pf() {
  RC=0
  PATH="$BIN:$PATH" "$F/bin/factory" preflight "$@" > "$SCRATCH/out" 2> "$SCRATCH/err" || RC=$?
}
# refuse_head: what makes the head refused: an uncommitted file, and a committed file that names this factory.
refuse_head() {
  echo "Set HF_DIR=$F/tmp/e2e before the run." > "$WT/spec.md"
  tgit -C "$WT" add spec.md; tgit -C "$WT" commit -q -m "a path"
  echo "left by a run" > "$WT/left.log"
}
# two_preflights: a clean call and a refused one, then the export.
two_preflights() {
  worktree_setup || return 1
  HEAD_BEFORE=$(git -C "$WT" rev-parse HEAD)
  pf "$WT"
  eq "the clean call exits 0" "$RC" 0
  refuse_head
  pf "$WT"
  eq "the refused call exits 1" "$RC" 1
  REFUSED_LINES=$(grep -c '^REFUSED' "$SCRATCH/out")
  once
  eq "the export succeeds" "$RC" 0
}

c_R6_AC1() {
  begin R6.AC1; start_mock; enable
  two_preflights || { end_crit; return; }
  eq "two spans named delivery.preflight are received" "$(q "$M_DIR" 'print(len(sp()), set(s["name"] for s in sp()))')" "2 {'delivery.preflight'}"
  end_crit
}

c_R6_AC2() {
  begin R6.AC2; start_mock; enable
  two_preflights || { end_crit; return; }
  eq "exit_code is 0 and 1" "$(q "$M_DIR" 'print(",".join(str(V(s, "exit_code")) for s in sp()))')" "0,1"
  eq "status.code is 1 and 2" "$(q "$M_DIR" 'print(",".join(str(code(s)) for s in sp()))')" "1,2"
  end_crit
}

c_R6_AC3() {
  begin R6.AC3; start_mock; enable
  worktree_setup || { end_crit; return; }
  pf "$WT"
  eq "the clean call exits 0" "$RC" 0
  mkdir -p "$F/checks"
  printf 'exit 3\n' > "$F/checks/x.delivery.sh"
  pf "$WT"
  eq "a call whose factory check exits 3 exits 2" "$RC" 2
  rm -f "$F/checks/x.delivery.sh"
  pf "$SCRATCH/outside"
  eq "a folder outside git exits 2" "$RC" 2
  refuse_head
  pf "$WT"
  eq "the refused call exits 1" "$RC" 1
  once
  eq "delivery.outcome is passed, unchecked, unchecked and refused" "$(q "$M_DIR" 'print(",".join(V(s, "delivery.outcome") for s in sp()))')" "passed,unchecked,unchecked,refused"
  eq "the call outside git has no worktree attribute" "$(q "$M_DIR" 'print("worktree" in A(sp()[2]))')" "False"
  end_crit
}

c_R6_AC4() {
  begin R6.AC4; start_mock; enable
  two_preflights || { end_crit; return; }
  eq "the refused call printed two REFUSED lines" "$REFUSED_LINES" 2
  eq "delivery.findings is 0 and 2, as integers" "$(q "$M_DIR" 'print(",".join(str(V(s, "delivery.findings")) for s in sp()), A(sp()[1])["delivery.findings"])')" "0,2 {'intValue': '2'}"
  end_crit
}

c_R6_AC5() {
  begin R6.AC5; start_mock; enable
  worktree_setup || { end_crit; return; }
  pf "$WT"
  eq "a call with no feature exits 0" "$RC" 0
  pf "$WT" feat-a feat-b
  eq "a call with two features exits 0" "$RC" 0
  pf "$WT" --all
  eq "a call with --all exits 0" "$RC" 0
  once
  eq "delivery.features is absent, then the two features, then --all" "$(q "$M_DIR" 'print([V(s, "delivery.features") for s in sp()])')" "[None, 'feat-a feat-b', '--all']"
  end_crit
}

c_R6_AC6() {
  begin R6.AC6; start_mock; enable
  two_preflights || { end_crit; return; }
  eq "the clean span has the worktree" "$(q "$M_DIR" 'print(V(sp()[0], "worktree"))')" "<factory>/wt/repo/feat"
  eq "and the commit of its head" "$(q "$M_DIR" 'print(V(sp()[0], "commit_sha"))')" "$HEAD_BEFORE"
  end_crit
}

c_R6_AC7() {
  begin R6.AC7; start_mock; enable
  worktree_setup || { end_crit; return; }
  pf
  eq "no argument exits 2" "$RC" 2
  pf "$WT" --bogus
  eq "an unknown option exits 2" "$RC" 2
  eq "neither wrote a delivery.preflight line" "$(spool_count delivery.preflight)" 0
  pf "$WT"
  eq "contrast: a clean call writes one" "$(spool_count delivery.preflight)" 1
  end_crit
}

c_R2_AC9() {
  begin R2.AC9; start_mock; enable
  worktree_setup || { end_crit; return; }
  ( cd "$WT" && "$F/bin/factory" lock plain -- true > /dev/null 2>&1 )
  approve B requirements
  eq "the approved call exits 0" "$RC" 0
  pf "$WT"
  eq "the clean preflight exits 0" "$RC" 0
  once
  eq "three spans are received" "$(q "$M_DIR" 'print(",".join(s["name"] for s in sp()))')" "lock.run,walden.approve,delivery.preflight"
  eq "they have the trace of item B" "$(q "$M_DIR" 'print(",".join(s["traceId"] for s in sp()))')" "$(item_trace B),$(item_trace B),$(item_trace B)"
  eq "which is not the trace of the round" "$(item_trace B | grep -c "^$(round_trace)$" || true)" 0
  end_crit
}

# ================================================================ R7

# notify_setup: stand-ins for herdr, osascript and notify-send first in PATH, each answering
# the status in its file <name>.rc.
notify_setup() {
  NFAKE="$SCRATCH/notifiers"; mkdir -p "$NFAKE"
  local name
  for name in herdr osascript notify-send; do
    printf '#!/bin/sh\nexit "$(cat "%s/%s.rc" 2> /dev/null || echo 0)"\n' "$NFAKE" "$name" > "$NFAKE/$name"
    chmod +x "$NFAKE/$name"
  done
  stubs herdr=0 osascript=0 notify-send=0
}
# stubs name=status ...: what each stand-in answers.
stubs() { local a; for a in "$@"; do printf '%s\n' "${a#*=}" > "$NFAKE/${a%%=*}.rc"; done; }
# notify <arguments>: bin/factory notify with the stand-ins first in PATH; $RC is its status.
notify() {
  RC=0
  env -u FACTORY_NOTIFY_SILENT PATH="$NFAKE:$PATH" "$F/bin/factory" notify "$@" > "$SCRATCH/out" 2> "$SCRATCH/err" || RC=$?
}

c_R7_AC1() {
  begin R7.AC1; start_mock; enable; notify_setup
  HERDR_ENV=1 notify "title" "body"
  eq "the call exits 0" "$RC" 0
  once
  eq "exactly one log is received" "$(q "$M_DIR" 'print(len(logs()))')" 1
  eq "with event.name operator.notify" "$(q "$M_DIR" "print(len(notes()))")" 1
  end_crit
}

c_R7_AC2() {
  begin R7.AC2; start_mock; enable; notify_setup; settings 'ROUND="r1"'
  HERDR_ENV=1 notify "title" "body"
  once
  eq "the body of the log is [r1] title" "$(q "$M_DIR" "print(notes()[0]['body']['stringValue'])")" "[r1] title"
  end_crit
}

c_R7_AC3() {
  begin R7.AC3; start_mock; enable; notify_setup
  local n
  HERDR_ENV=1 notify "title" notify-marker-8d2f
  once FACTORY_OTEL_CAPTURE=full
  eq "in full capture the log is received" "$(q "$M_DIR" "print(len(notes()))")" 1
  has "and notify.body holds the marker" "$(q "$M_DIR" "print(V(notes()[0], 'notify.body'))")" "notify-marker-8d2f"
  n=$(nreq "$M_DIR")
  HERDR_ENV=1 notify "title" notify-marker-8d2f
  once
  eq "in metadata capture the log is received" "$(FROM=$n q "$M_DIR" "print(len(notes()))")" 1
  eq "and no request holds the marker" "$(FROM=$n q "$M_DIR" 'print("notify-marker-8d2f" in T)')" "False"
  end_crit
}

c_R7_AC4() {
  begin R7.AC4; start_mock; enable; notify_setup
  HERDR_ENV=1 notify "in herdr" "b"
  eq "the herdr call exits 0" "$RC" 0
  stubs herdr=1 osascript=0 notify-send=0
  notify "on the desktop" "b"
  eq "the desktop call exits 0" "$RC" 0
  stubs herdr=1 osascript=1 notify-send=1
  HERDR_ENV=1 notify "bell" "b"
  eq "the call whose notifiers all fail exits 0" "$RC" 0
  once
  eq "notify.channel is herdr, desktop and bell" "$(q "$M_DIR" "print(','.join(V(l, 'notify.channel') for l in notes()))")" "herdr,desktop,bell"
  end_crit
}

c_R7_AC5() {
  begin R7.AC5; start_mock; enable; notify_setup
  notify
  eq "no argument exits 2" "$RC" 2
  notify --help
  eq "--help exits 0" "$RC" 0
  expect_gone "$(nm "neither made a spool")" "$F/state/telemetry/events.jsonl"
  HERDR_ENV=1 notify t
  eq "contrast: a call with a title writes one line" "$(spool_lines)" 1
  end_crit
}

c_R2_AC8() {
  begin R2.AC8; start_mock; notify_setup
  printf 'OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:%s  # mock' "$M_PORT" >> "$F/factory.env"
  lock plain -- true
  eq "bin/factory lock exits 0" "$RC" 0
  eq "and wrote a lock.run line" "$(spool_count lock.run)" 1
  HERDR_ENV=1 notify t
  eq "bin/factory notify exits 0" "$RC" 0
  eq "and wrote an operator.notify line" "$(spool_count operator.notify)" 1
  end_crit
}

# ================================================================ R8

# agents_setup: a stand-in herdr that keeps tabs, panes and agents in a file, and a team of two
# agents on, and a third row that is off. agents <arguments> runs bin/factory agents as inside Herdr.
agents_setup() {
  FAKE="$SCRATCH/fake"; mkdir -p "$FAKE" "$SCRATCH/home"
  cat > "$FAKE/herdr" <<'STUB'
#!/usr/bin/env python3
"""A stand-in for herdr: tabs, panes and agents live in the file $FAKE_HERDR."""
import json, os, sys

path = os.environ["FAKE_HERDR"]
state = json.load(open(path)) if os.path.exists(path) else {"panes": {}, "agents": {}, "next": 1}
args = sys.argv[1:]

def option(name):
    return args[args.index(name) + 1] if name in args else None

def new_pane(tab, width, height):
    pane = "p%d" % state["next"]
    state["next"] += 1
    state["panes"][pane] = {"tab": tab, "width": width, "height": height}
    return pane

def answer(result=None, code=0, write=True):
    if write:                  # `agent list` only reads: a daemon that samples must not rewrite the file
        json.dump(state, open(path, "w"))
    if result is not None:
        print(json.dumps({"result": result}))
    sys.exit(code)

command = " ".join(args[:2])
if command == "agent list":
    answer({"agents": [{"name": name, "pane_id": agent["pane"], "agent_status": agent["status"]}
                       for name, agent in sorted(state["agents"].items())]}, write=False)
if command == "tab create":
    tab = "t%d" % state["next"]
    state["next"] += 1
    answer({"tab": {"tab_id": tab}, "root_pane": {"pane_id": new_pane(tab, 240, 60)}})
if command == "pane layout":
    pane = state["panes"].get(option("--pane"))
    if pane is None:
        answer(code=1)
    answer({"layout": {"panes": [{"pane_id": name, "rect": {"width": other["width"], "height": other["height"]}}
                                 for name, other in sorted(state["panes"].items()) if other["tab"] == pane["tab"]]}})
if command == "pane split":
    pane = state["panes"].get(option("--pane"))
    if pane is None:
        answer(code=1)
    side = "width" if option("--direction") == "right" else "height"
    pane[side] //= 2
    answer({"pane": {"pane_id": new_pane(pane["tab"], pane["width"], pane["height"])}})
if command == "agent start":
    name, pane = args[2], option("--pane")
    if os.path.exists(os.environ.get("FAKE_HERDR_FAIL", "/nonexistent")):
        answer(code=1)            # the switch of the test: Herdr refuses every start
    if name in state["agents"] or pane not in state["panes"]:
        answer(code=1)            # a name is unique in a session
    state["agents"][name] = {"pane": pane, "status": "idle"}
    answer({})
if command == "pane close":
    pane = args[2]
    state["panes"].pop(pane, None)
    state["agents"] = {name: agent for name, agent in state["agents"].items() if agent["pane"] != pane}
    answer({})
answer(code=1)
STUB
  chmod +x "$FAKE/herdr"
  local pi_args='--name {name} --model test/model --append-system-prompt {role_file}'
  local claude_args='--name {name} --model test-model --permission-mode auto --append-system-prompt-file {role_file}'
  printf '%s\t%s\t%s\t%s\n' t-spec spec pi "$pi_args" t-reviewer reviewer claude "$claude_args" > "$F/team.tsv"
  printf '#off %s\t%s\t%s\t%s\n' t-implementer implementer pi "$pi_args" >> "$F/team.tsv"
  export FAKE_HERDR="$SCRATCH/herdr.json" HERDR_WORKSPACE_ID=w1
  unset FAKE_HERDR_FAIL
}
agents() {
  RC=0
  HERDR_ENV=1 HOME="$SCRATCH/home" PATH="$FAKE:$PATH" "$F/bin/factory" agents "$@" > "$SCRATCH/out" 2> "$SCRATCH/err" || RC=$?
}
# up starts the telemetry daemon while telemetry is enabled (factory-metrics-and-lifecycle): its pid is
# tracked as soon as up returns (UPPID), and up_daemon_stopped ends it with --stop and checks it was
# running before and gone after.
UPPID=""
up_daemon_tracked() { track_daemon; UPPID=$DPID; }
up_daemon_stopped() {
  local before="" after="" n=0
  if [ -n "$UPPID" ]; then before=$(alive "$UPPID"); fi
  "$F/bin/telemetry.py" --stop > /dev/null 2>&1
  after=$(alive "$UPPID")
  while [ "$after" = running ] && [ "$n" -lt 100 ]; do n=$((n + 1)); sleep 0.05; after=$(alive "$UPPID"); done
  if [ -n "$UPPID" ] && [ "$before" = running ] && [ "$after" = gone ]; then
    pass "$(nm "the telemetry daemon that up started was stopped")"
  else
    fail "$(nm "the telemetry daemon that up started was stopped")" "pid '$UPPID': $before before --stop, $after after"
  fi
}
# up_and_add: up with the two agents that are on, then add the third.
up_and_add() {
  agents up
  eq "up exits 0" "$RC" 0
  up_daemon_tracked
  agents add t-implementer
  eq "add exits 0" "$RC" 0
  once
  eq "the export succeeds" "$RC" 0
}

c_R8_AC1() {
  begin R8.AC1; start_mock; enable; agents_setup
  up_and_add
  eq "three agent.lifecycle logs are received" "$(q "$M_DIR" "print(len(agent_logs()))")" 3
  eq "each has agent.action start" "$(q "$M_DIR" "print(set(V(l, 'agent.action') for l in agent_logs()))")" "{'start'}"
  up_daemon_stopped
  end_crit
}

c_R8_AC2() {
  begin R8.AC2; start_mock; enable; agents_setup
  up_and_add
  local expected
  expected=$(python3 -B -c '
import sys
panes = {}
for line in open(sys.argv[2], encoding="utf-8"):
    p = line.rstrip("\n").split("\t")
    panes[p[0]] = p[1]
rows = []
for line in open(sys.argv[1], encoding="utf-8"):
    line = line.rstrip("\n")
    if line.startswith("#off "): line = line[5:]
    p = line.split("\t")
    if len(p) >= 3: rows.append("%s %s %s %s" % (p[0], p[1], p[2], panes[p[0]]))
print(",".join(sorted(rows)))' "$F/team.tsv" "$F/state/panes.tsv")
  eq "name, role, kind and pane of each log are those of team.tsv and state/panes.tsv" \
    "$(q "$M_DIR" "print(','.join(sorted('%s %s %s %s' % tuple(V(l, k) for k in ('agent.name', 'agent.role', 'agent.kind', 'agent.pane')) for l in agent_logs())))")" "$expected"
  up_daemon_stopped
  end_crit
}

c_R8_AC3() {
  begin R8.AC3; start_mock; enable; agents_setup
  agents up
  up_daemon_tracked
  agents remove t-reviewer
  eq "remove exits 0" "$RC" 0
  once
  eq "one log has agent.action remove" "$(q "$M_DIR" "print([V(l, 'agent.name') for l in agent_logs() if V(l, 'agent.action') == 'remove'])")" "['t-reviewer']"
  up_daemon_stopped
  end_crit
}

c_R8_AC4() {
  begin R8.AC4; start_mock; enable; agents_setup
  : > "$SCRATCH/herdr.fail"
  FAKE_HERDR_FAIL="$SCRATCH/herdr.fail" agents add t-implementer
  eq "add exits 1" "$RC" 1
  once
  eq "one log is received" "$(q "$M_DIR" "print(len(agent_logs()))")" 1
  eq "it has agent.action start-failed, ERROR and the name of the agent" "$(q "$M_DIR" "l = agent_logs()[0]; print(V(l, 'agent.action'), l['severityText'], V(l, 'agent.name'))")" "start-failed ERROR t-implementer"
  end_crit
}

c_R8_AC5() {
  begin R8.AC5; start_mock; enable; agents_setup
  agents list
  eq "list exits 0" "$RC" 0
  agents kinds
  eq "kinds exits 0" "$RC" 0
  agents up --dry-run
  eq "up --dry-run exits 0" "$RC" 0
  agents add t-implementer --dry-run
  eq "add --dry-run exits 0" "$RC" 0
  expect_gone "$(nm "none of them made a spool")" "$F/state/telemetry/events.jsonl"
  agents add t-implementer
  eq "contrast: add writes one line" "$(spool_lines)" 1
  end_crit
}

# ================================================================ R9

# close_setup: a product, for bin/factory close of the scratch factory ($P); the round is the factory.
close_setup() {
  ensure_factory_bin
  P="$SCRATCH/product"
  "$FACTORY_BIN" init --new-product "$P" --skill "$SKILL" > "$SCRATCH/product.out" 2>&1 || fail "$(nm "a product")" "$(cat "$SCRATCH/product.out")"
}
# close_py <arguments>: bin/factory close outside Herdr; $RC is its status, $SCRATCH/out and
# $SCRATCH/err what it printed.
close_py() {
  RC=0
  env -u HERDR_ENV "$F/bin/factory" close --product "$P" "$@" > "$SCRATCH/out" 2> "$SCRATCH/err" || RC=$?
}
# track_daemon: the pid of the daemon of the scratch factory goes into BG_PIDS; DPID is it.
track_daemon() { DPID=$(cat "$F/state/telemetry/daemon.pid" 2> /dev/null); BG_PIDS="$BG_PIDS $DPID"; }
alive() { kill -0 "$1" 2> /dev/null && echo running || echo gone; }

c_R9_AC1() {
  begin R9.AC1; start_mock; enable; close_setup
  close_py
  eq "bin/factory close exits 0" "$RC" 0
  eq "one log has event.name round.closed" "$(q "$M_DIR" 'print(len([l for l in logs() if V(l, "event.name") == "round.closed"]))')" 1
  eq "it has the trace of the round" "$(q "$M_DIR" 'print([l for l in logs() if V(l, "event.name") == "round.closed"][0]["traceId"])')" "$(round_trace)"
  eq "and names no item: the spool line has no item" "$(grep -c '"item"' "$(spool_file)" || true)" 0
  end_crit
}

c_R9_AC2() {
  begin R9.AC2; start_mock; enable; close_setup
  if ! new_repo app feat-a || ! new_repo api feat-b || ! new_repo web feat-c; then fail "$(nm "worktrees")"; end_crit; return; fi
  echo "left by a run" > "$WT/left.log"
  close_py
  eq "bin/factory close exits 0" "$RC" 0
  has "it prints the line of the worktrees" "$(cat "$SCRATCH/out")" "  worktrees of wt/: 1 still needed, 2 not needed and still there, 0 removed"
  eq "the log has close.worktrees.needed, unneeded and removed as 1, 2 and 0" \
    "$(q "$M_DIR" 'l = [l for l in logs() if V(l, "event.name") == "round.closed"][0]; print(V(l, "close.worktrees.needed"), V(l, "close.worktrees.unneeded"), V(l, "close.worktrees.removed"), A(l)["close.worktrees.needed"])')" "1 2 0 {'intValue': '1'}"
  end_crit
}

c_R9_AC3() {
  begin R9.AC3; start_mock; enable
  RC=0
  env -u HERDR_ENV "$F/bin/factory" close > "$SCRATCH/out" 2> "$SCRATCH/err" || RC=$?
  eq "a folder without a product exits 1" "$RC" 1
  close_setup
  close_py --bogus
  eq "an unknown argument exits 2" "$RC" 2
  eq "neither wrote a round.closed line" "$(spool_count round.closed)" 0
  close_py
  eq "contrast: the closing run exits 0" "$RC" 0
  eq "and writes one" "$(spool_count round.closed)" 1
  end_crit
}

c_R9_AC4() {
  begin R9.AC4; start_mock; enable; close_setup
  "$F/bin/telemetry.py" --daemon --interval 0.2 > "$SCRATCH/daemon.out" 2>&1
  track_daemon
  eq "the daemon runs" "$(alive "$DPID")" running
  close_py
  eq "bin/factory close exits 0" "$RC" 0
  eq "the daemon is no longer a process when it returns" "$(alive "$DPID")" gone
  # The endpoint only on the command line of the daemon: bin/factory close runs with telemetry disabled.
  grep -v '^OTEL_EXPORTER_OTLP_ENDPOINT=' "$F/factory.env" > "$F/factory.env.new" && mv "$F/factory.env.new" "$F/factory.env"
  OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:$M_PORT" "$F/bin/telemetry.py" --daemon --interval 0.2 > "$SCRATCH/daemon.out" 2>&1
  track_daemon
  eq "the second daemon runs" "$(alive "$DPID")" running
  close_py
  eq "bin/factory close exits 0 with telemetry disabled" "$RC" 0
  eq "the second daemon is gone too" "$(alive "$DPID")" gone
  end_crit
}

c_R9_AC5() {
  begin R9.AC5; start_mock; enable; close_setup; notify_setup
  lock plain -- true
  HERDR_ENV=1 notify t
  close_py
  eq "bin/factory close exits 0" "$RC" 0
  eq "the mock received the lock.run span" "$(q "$M_DIR" 'print(len(sp("lock.run")))')" 1
  eq "the operator.notify log" "$(q "$M_DIR" 'print(len([l for l in logs() if V(l, "event.name") == "operator.notify"]))')" 1
  eq "and the round.closed log" "$(q "$M_DIR" 'print(len([l for l in logs() if V(l, "event.name") == "round.closed"]))')" 1
  "$F/bin/telemetry.py" --status > "$SCRATCH/status.out" 2>&1
  has "--status shows nothing pending" "$(cat "$SCRATCH/status.out")" "pending: events.jsonl 0 bytes"
  end_crit
}

# failure_run <label> <endpoint>: one spool record, then bin/factory close disabled and enabled from the
# same files. The files of the label: $SCRATCH/<label>.{disabled,out,err,rc}.
failure_run() {
  local label=$1 snap="$SCRATCH/snap-$1"
  OTEL_EXPORTER_OTLP_ENDPOINT=$2 lock plain -- true
  mkdir -p "$snap"
  cp -Rp "$F/state" "$snap/state"; cp -Rp "$P" "$snap/product"
  OTEL_EXPORTER_OTLP_ENDPOINT='' close_py
  cp "$SCRATCH/out" "$SCRATCH/$label.disabled"
  rm -rf "$F/state" "$P"; cp -Rp "$snap/state" "$F/state"; cp -Rp "$snap/product" "$P"
  OTEL_EXPORTER_OTLP_ENDPOINT=$2 close_py
  cp "$SCRATCH/out" "$SCRATCH/$label.out"; cp "$SCRATCH/err" "$SCRATCH/$label.err"
  printf '%s' "$RC" > "$SCRATCH/$label.rc"
}
failure_runs() {
  close_setup
  closed_port
  failure_run closed "http://127.0.0.1:$CLOSED"
  start_mock; answer "$M_DIR" 503
  failure_run refused "http://127.0.0.1:$M_PORT"
  start_mock
  OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:$M_PORT" lock plain -- true
  mv "$F/bin/telemetry.py" "$SCRATCH/telemetry.py.aside"
  local snap="$SCRATCH/snap-missing"
  mkdir -p "$snap"; cp -Rp "$F/state" "$snap/state"; cp -Rp "$P" "$snap/product"
  OTEL_EXPORTER_OTLP_ENDPOINT='' close_py
  cp "$SCRATCH/out" "$SCRATCH/missing.disabled"
  rm -rf "$F/state" "$P"; cp -Rp "$snap/state" "$F/state"; cp -Rp "$snap/product" "$P"
  OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:$M_PORT" close_py
  cp "$SCRATCH/out" "$SCRATCH/missing.out"; cp "$SCRATCH/err" "$SCRATCH/missing.err"
  printf '%s' "$RC" > "$SCRATCH/missing.rc"
}

c_R9_AC6() {
  begin R9.AC6
  failure_runs
  eq "with the endpoint at a closed port, bin/factory close exits 0" "$(cat "$SCRATCH/closed.rc")" 0
  eq "with a collector that answers 503, it exits 0" "$(cat "$SCRATCH/refused.rc")" 0
  eq "with bin/telemetry.py removed, it exits 0" "$(cat "$SCRATCH/missing.rc")" 0
  end_crit
}

c_R9_AC7() {
  begin R9.AC7
  failure_runs
  local label
  for label in closed refused missing; do
    eq "$label: one line says the telemetry was not all exported" "$(grep -c 'not all exported' "$SCRATCH/$label.err" || true)" 1
    eq "$label: no line Traceback" "$(grep -c 'Traceback' "$SCRATCH/$label.err" || true)" 0
    eq "$label: the standard output is that of the run with telemetry disabled" "$(cat "$SCRATCH/$label.out")" "$(cat "$SCRATCH/$label.disabled")"
  done
  end_crit
}

c_R9_AC8() {
  begin R9.AC8; start_mock; close_setup
  local t0 t1 took
  t0=$(now); OTEL_EXPORTER_OTLP_ENDPOINT='' close_py; t1=$(now)
  took=$(python3 -B -c 'import sys; print(float(sys.argv[2]) - float(sys.argv[1]))' "$t0" "$t1")
  eq "the run with telemetry disabled takes under 1 second" "$(python3 -B -c 'import sys; print(float(sys.argv[1]) < 1)' "$took")" True
  # a collector that holds every answer for 20 seconds, and a timeout of 500 ms
  answer "$M_DIR" "200 20000"
  OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:$M_PORT" lock plain -- true
  t0=$(now); OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:$M_PORT" OTEL_EXPORTER_OTLP_TIMEOUT=500 close_py; t1=$(now)
  took=$(python3 -B -c 'import sys; print(float(sys.argv[2]) - float(sys.argv[1]))' "$t0" "$t1")
  eq "bin/factory close exits 0" "$RC" 0
  eq "it returns before 6 seconds" "$(python3 -B -c 'import sys; print(float(sys.argv[1]) < 6)' "$took")" True
  # a bin/telemetry.py that takes no end from its own timeout: only bin/factory close's bound stops it
  cat > "$F/bin/telemetry.py" <<STUB
#!/bin/sh
case "\$1" in
  --once|--final) echo "\$1" > "$SCRATCH/option"; echo \$\$ > "$SCRATCH/once.pid"; exec sleep 30 ;;
  *) exit 0 ;;
esac
STUB
  chmod +x "$F/bin/telemetry.py"
  t0=$(now); OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:$M_PORT" OTEL_EXPORTER_OTLP_TIMEOUT=500 close_py; t1=$(now)
  took=$(python3 -B -c 'import sys; print(float(sys.argv[2]) - float(sys.argv[1]))' "$t0" "$t1")
  eq "with the stand-in, bin/factory close exits 0" "$RC" 0
  eq "bin/factory close runs bin/telemetry.py --final within its bound" "$(cat "$SCRATCH/option" 2> /dev/null) $(python3 -B -c 'import sys; print(float(sys.argv[1]) < 10)' "$took")" "--final True"
  eq "the stand-in no longer runs" "$(alive "$(cat "$SCRATCH/once.pid" 2> /dev/null)")" gone
  end_crit
}

# ================================================================ the six scripts together

SIX="lock approve preflight notify agents close"
# six_setup: one round that the six commands can run in: a product for bin/factory close,
# the worktree of feat with item B in board/events.jsonl, the stand-in walden, bin/factory notify
# with stand-in notifiers, and the team of agents_setup. LOCK_CMD is what bin/factory lock runs.
six_setup() {
  start_mock
  close_setup
  worktree_setup || return 1
  notify_setup
  agents_setup
  cp "$F/factory.env" "$F/factory.env.base"
  cp "$F/team.tsv" "$F/team.tsv.base"
  LOCK_CMD=(true)
}
# six <script>: one run of that script; $RC, $SCRATCH/out and $SCRATCH/err are what it did.
six() {
  case $1 in
    lock) RC=0; ( cd "$WT" && "$F/bin/factory" lock plain -- "${LOCK_CMD[@]}" ) > "$SCRATCH/out" 2> "$SCRATCH/err" || RC=$? ;;
    approve) approve B requirements ;;
    preflight) pf "$WT" ;;
    notify) HERDR_ENV=1 notify t b ;;
    agents) rm -f "$FAKE_HERDR" "$F/state/panes.tsv"; cp "$F/team.tsv.base" "$F/team.tsv"; agents add t-implementer ;;
    close) close_py ;;
  esac
}
# apply_setting <unset|env-empty|sdk-disabled|enabled>: how telemetry is set for the next runs.
apply_setting() {
  cp "$F/factory.env.base" "$F/factory.env"
  unset OTEL_EXPORTER_OTLP_ENDPOINT
  case $1 in
    unset) ;;
    env-empty) enable; export OTEL_EXPORTER_OTLP_ENDPOINT="" ;;
    sdk-disabled) enable; settings 'OTEL_SDK_DISABLED=TRUE  # off' ;;
    enabled) enable ;;
  esac
}
# state_listing: the files of state/telemetry with size and checksum, or "absent".
state_listing() {
  local d="$F/state/telemetry" f
  if [ ! -d "$d" ]; then echo absent; return; fi
  (cd "$d" && find . -type f | sort | while read -r f; do printf '%s %s %s\n' "$f" "$(wc -c < "$f" | tr -d ' ')" "$(cksum < "$f")"; done)
}
# post_fails_run: the call of bin/factory lock whose command is bin/factory notify and whose post
# hook fails, so that bin/factory lock notifies from mark_dirty too; then the resource is cleared.
post_fails_run() {
  echo "false" > "$F/hooks/pf.post.sh"
  ( cd "$WT" && env -u FACTORY_NOTIFY_SILENT PATH="$NFAKE:$PATH" HERDR_ENV=1 "$F/bin/factory" lock pf -- "$F/bin/factory" notify t ) > /dev/null 2>&1
  "$F/bin/factory" lock pf --clear > /dev/null 2>&1
}
# save_state / restore_state: what the six scripts change, put back before the next run.
save_state() {
  rm -rf "$SCRATCH/saved"; mkdir "$SCRATCH/saved"
  cp -Rp "$F/state" "$SCRATCH/saved/state"; cp -Rp "$F/board" "$SCRATCH/saved/board"; cp -Rp "$P" "$SCRATCH/saved/product"; cp -p "$F/team.tsv" "$SCRATCH/saved/team.tsv"
}
restore_state() {
  rm -rf "$F/state" "$F/board" "$P"; cp -Rp "$SCRATCH/saved/state" "$F/state"; cp -Rp "$SCRATCH/saved/board" "$F/board"; cp -Rp "$SCRATCH/saved/product" "$P"; cp -p "$SCRATCH/saved/team.tsv" "$F/team.tsv"
}

c_R1_AC1() {
  begin R1.AC1; six_setup || { end_crit; return; }
  local setting x before
  for setting in unset env-empty sdk-disabled; do
    apply_setting "$setting"
    for x in $SIX; do six "$x"; done
    post_fails_run
    eq "$setting: no state/telemetry is made in a factory that had none" "$(state_listing)" absent
  done
  apply_setting enabled
  six lock
  before=$(state_listing)
  has "an enabled run wrote a spool" "$before" "./events.jsonl"
  for setting in unset env-empty sdk-disabled; do
    apply_setting "$setting"
    for x in $SIX; do six "$x"; done
    post_fails_run
    eq "$setting: state/telemetry is as it was" "$(state_listing)" "$before"
  done
  eq "the collector received nothing" "$(nreq "$M_DIR")" 0
  apply_setting enabled
  before=$(spool_lines)
  for x in $SIX; do six "$x"; done
  eq "contrast: the six runs enabled add six lines" "$(( $(spool_lines) - before ))" 6
  end_crit
}

c_R1_AC2() {
  begin R1.AC2; six_setup || { end_crit; return; }
  local setting x
  printf '#!/bin/sh\necho "$*" >> "%s/telemetry.calls"\ncase "$1" in --now) echo "1764843000.000000 00f067aa0ba902b7" ;; esac\nexit 0\n' "$SCRATCH" > "$F/bin/telemetry.py"
  chmod +x "$F/bin/telemetry.py"
  for setting in unset env-empty sdk-disabled; do
    apply_setting "$setting"
    for x in $SIX; do six "$x"; done
    post_fails_run
  done
  expect_gone "$(nm "no run of bin/telemetry.py while disabled")" "$SCRATCH/telemetry.calls"
  expect_gone "$(nm "and no state/telemetry")" "$F/state/telemetry"
  apply_setting enabled
  six lock
  eq "an enabled lock run writes directly in Go without spawning bin/telemetry.py" "$(spool_count lock.run)" 1
  expect_gone "$(nm "bin/factory lock spawns no bin/telemetry.py")" "$SCRATCH/telemetry.calls"
  six close
  eq "an enabled close writes round.closed directly in Go without spawning bin/telemetry.py --emit" "$(spool_count round.closed)" 1
  lacks "bin/factory close spawns no bin/telemetry.py --emit" "$(cat "$SCRATCH/telemetry.calls" 2> /dev/null)" "--emit"
  has "and calls bin/telemetry.py for the final export" "$(cat "$SCRATCH/telemetry.calls" 2> /dev/null)" "--final"
  end_crit
}

c_R2_AC1() {
  begin R2.AC1; six_setup || { end_crit; return; }
  local x
  apply_setting enabled
  for x in $SIX; do six "$x"; done
  once
  eq "the last export succeeds" "$RC" 0
  eq "every line of the spool is a JSON object with v 1" "$(python3 -B -c '
import json, sys
n = 0
for line in open(sys.argv[1], encoding="utf-8"):
    r = json.loads(line)
    assert isinstance(r, dict) and r["v"] == 1
    n += 1
print(n)' "$(spool_file)" 2>&1)" "$(spool_lines)"
  # the final export of bin/factory close also sends the roots of the traces: they are no spool record
  eq "the spans of spool records and the logs are as many as the spool has lines, the roots of --final left out" "$(q "$M_DIR" 'print(len([s for s in spans() if s["name"] not in ("factory.item", "factory.round")]) + len(logs()))')" "$(spool_lines)"
  eq "among them are the spans of the three scripts" "$(q "$M_DIR" 'print(sorted(set(s["name"] for s in spans() if s["name"] not in ("factory.item", "factory.round"))))')" "['delivery.preflight', 'lock.run', 'walden.approve']"
  eq "and the logs of the three others" "$(q "$M_DIR" 'print(sorted(set(V(l, "event.name") for l in logs())))')" "['agent.lifecycle', 'operator.notify', 'round.closed']"
  end_crit
}

c_R2_AC4() {
  begin R2.AC4; six_setup || { end_crit; return; }
  local x
  apply_setting enabled
  for x in lock approve preflight notify agents; do six "$x"; done
  eq "the spool has the line of each of the five scripts" "$(for x in lock.run walden.approve delivery.preflight operator.notify agent.lifecycle; do spool_count "$x"; done | tr '\n' ' ')" "1 1 1 1 1 "
  eq "the mock collector received no request" "$(nreq "$M_DIR")" 0
  end_crit
}

# faulty_runs: each of the six scripts run with telemetry disabled and then enabled, from the same
# files, while state/telemetry is a regular file: $SCRATCH/<script>.{d,}{rc,out,err}.
faulty_runs() {
  six_setup || return 1
  local x
  LOCK_CMD=(sh -c 'echo cmd-out; exit 7')
  apply_setting enabled
  mkdir -p "$F/state"; : > "$F/state/telemetry"
  for x in $SIX; do
    save_state
    OTEL_EXPORTER_OTLP_ENDPOINT='' six "$x"
    printf '%s' "$RC" > "$SCRATCH/$x.drc"; cp "$SCRATCH/out" "$SCRATCH/$x.dout"
    restore_state
    six "$x"
    printf '%s' "$RC" > "$SCRATCH/$x.rc"; cp "$SCRATCH/out" "$SCRATCH/$x.out"; cp "$SCRATCH/err" "$SCRATCH/$x.err"
  done
}

c_R2_AC5() {
  begin R2.AC5
  faulty_runs || { end_crit; return; }
  local x
  eq "bin/factory lock with a command that exits 7 exits 7" "$(cat "$SCRATCH/lock.rc")" 7
  for x in approve preflight notify agents close; do
    eq "$x exits as in the same run with telemetry disabled" "$(cat "$SCRATCH/$x.rc")" "$(cat "$SCRATCH/$x.drc")"
  done
  end_crit
}

c_R2_AC6() {
  begin R2.AC6
  faulty_runs || { end_crit; return; }
  local x
  eq "the standard output of bin/factory lock is the command's alone" "$(cat "$SCRATCH/lock.out")" "cmd-out"
  for x in approve preflight notify agents close; do
    eq "$x prints on standard output what it prints with telemetry disabled" "$(cat "$SCRATCH/$x.out")" "$(cat "$SCRATCH/$x.dout")"
    eq "$x: and that is not empty" "$([ -s "$SCRATCH/$x.dout" ] && echo yes || echo no)" yes
  done
  end_crit
}

c_R2_AC7() {
  begin R2.AC7
  faulty_runs || { end_crit; return; }
  local x
  for x in $SIX; do
    eq "$x: a line of standard error names state/telemetry" "$([ "$(grep -c 'state/telemetry' "$SCRATCH/$x.err" || true)" -ge 1 ] && echo yes || echo no)" yes
    eq "$x: no line Traceback" "$(grep -c 'Traceback' "$SCRATCH/$x.err" || true)" 0
  done
  end_crit
}

c_R2_AC11() {
  begin R2.AC11; six_setup || { end_crit; return; }
  local pairs="" before after
  apply_setting enabled
  LOCK_CMD=(sleep 0.2)
  for x in lock approve preflight; do
    before=$(now); six "$x"; after=$(now)
    eq "$x exits 0" "$RC" 0
    pairs="$pairs$before,$after;"
  done
  once
  eq "each span starts and ends inside the readings of the test, 10 ms allowed" "$(PAIRS=$pairs q "$M_DIR" '
out = []
for span, pair in zip([sp("lock.run")[0], sp("walden.approve")[0], sp("delivery.preflight")[0]], os.environ["PAIRS"].strip(";").split(";")):
    b, a = [float(x) for x in pair.split(",")]
    start, end = int(span["startTimeUnixNano"]), int(span["endTimeUnixNano"])
    out.append(start >= b * 1e9 - 1e7 and end <= a * 1e9 + 1e7 and start <= end)
print(out)')" "[True, True, True]"
  end_crit
}

# ================================================================ R10

# silent_hold <release file> [<command>]: a holder of plain whose telemetry is disabled, so that
# it writes no span of its own.
silent_hold() { OTEL_EXPORTER_OTLP_ENDPOINT='' hold plain "$@"; }
# waited_and_gave_up: a call that gives up behind a silent holder, and one that waits and then
# takes the lock.
waited_and_gave_up() {
  rm -f "$SCRATCH/release"
  silent_hold "$SCRATCH/release"
  lock plain --timeout 1 --poll 1 -- echo gave-up
  eq "the call that gives up exits 75" "$RC" 75
  waiter plain behind
  touch "$SCRATCH/release"
  ended "$WAITER"
  eq "the call that waited exits 0" "$RC" 0
  ended "$HOLDER"
}

c_R10_AC1() {
  begin R10.AC1; start_mock; enable
  waited_and_gave_up
  lock plain -- echo free
  once
  eq "the export succeeds, with three lock.run spans" "$RC $(q "$M_DIR" 'print(len(sp("lock.run")))')" "0 3"
  eq "the counts of factory.lock.wait.duration add up to 3" "$(q "$M_DIR" 'print(count(hist("wait")))')" 3
  eq "its sums are the three wait_ms in seconds" "$(q "$M_DIR" '
waits = [V(s, "wait_ms") for s in sp("lock.run")]
print(len(waits), abs(sum(p["sum"] for p in hist("wait")) - sum(waits) / 1000) <= 0.003, sum(waits) >= 1000)')" "3 True True"
  eq "in the unit s" "$(q "$M_DIR" 'print(sorted(set(m["unit"] for m in received() if m["name"] == "factory.lock.wait.duration")))')" "['s']"
  end_crit
}

c_R10_AC2() {
  begin R10.AC2; start_mock; enable
  waited_and_gave_up
  lock plain -- sleep 0.3
  once
  eq "the export succeeds, with three lock.run spans" "$RC $(q "$M_DIR" 'print(len(sp("lock.run")))')" "0 3"
  eq "the counts of factory.lock.held.duration add up to the two calls that took the lock" "$(q "$M_DIR" 'print(count(hist("held")))')" 2
  eq "its sums are the two hold_ms in seconds" "$(q "$M_DIR" '
holds = [V(s, "hold_ms") for s in sp("lock.run") if "hold_ms" in A(s)]
print(len(holds), abs(sum(p["sum"] for p in hist("held")) - sum(holds) / 1000) <= 0.002, sum(holds) >= 300)')" "2 True True"
  eq "in the unit s" "$(q "$M_DIR" 'print(sorted(set(m["unit"] for m in received() if m["name"] == "factory.lock.held.duration")))')" "['s']"
  end_crit
}

c_R10_AC3() {
  begin R10.AC3; start_mock; enable
  panes
  if ! new_repo repo feat; then fail "$(nm "a worktree for the item")"; end_crit; return; fi
  item_row B feat
  mkdir "$SCRATCH/outside"
  ( cd "$WT" && HERDR_PANE_ID=p-7 "$F/bin/factory" lock res-a -- true ) > /dev/null 2>&1
  ( cd "$SCRATCH/outside" && "$F/bin/factory" lock res-b -- true ) > /dev/null 2>&1
  once
  local want="[[('agent.name', 'wf-impl'), ('factory.item.id', 'B'), ('lock.outcome', 'completed'), ('lock.resource', 'res-a')], [('lock.outcome', 'completed'), ('lock.resource', 'res-b')]]"
  local name
  for name in wait held; do
    eq "the points of factory.lock.$name.duration have the attributes of their spans and no other" \
      "$(q "$M_DIR" "print(sorted((sorted(labels(p).items()) for p in hist('$name')), key=lambda a: dict(a)['lock.resource']))")" "$want"
  done
  eq "no value of an attribute of a point holds a path" \
    "$(q "$M_DIR" 'v = [x for n in ("wait", "held") for p in hist(n) for x in labels(p).values()]; print(len(v), any("/" in x for x in v))')" "12 False"
  end_crit
}

c_R10_AC4() {
  begin R10.AC4; start_mock; enable
  silent_hold "$SCRATCH/release" "sleep 2"
  waiter plain behind
  touch "$SCRATCH/release"
  ended "$WAITER"
  eq "the call that waited about 2 seconds exits 0" "$RC" 0
  ended "$HOLDER"
  once
  eq "every point of both histograms has delta temporality and the bounds" "$(q "$M_DIR" '
ms = [m for m in received() if "histogram" in m]
print(sorted(m["name"] for m in ms), set(m["histogram"]["aggregationTemporality"] for m in ms),
      all(p["explicitBounds"] == [0.1, 1, 5, 15, 30, 60, 120, 300, 600, 900, 1800, 3600] for m in ms for p in m["histogram"]["dataPoints"]))')" \
    "['factory.lock.held.duration', 'factory.lock.wait.duration'] {1} True"
  eq "the wait of about 2 seconds is in the bucket between 1 and 5" "$(q "$M_DIR" '
bounds = [0.1, 1, 5, 15, 30, 60, 120, 300, 600, 900, 1800, 3600]
wait = V(sp("lock.run")[0], "wait_ms") / 1000
i = min([n for n, b in enumerate(bounds) if wait <= b] + [len(bounds)])
p = hist("wait")[0]
print(i, [int(c) for c in p["bucketCounts"]] == [1 if n == i else 0 for n in range(13)], p["min"] == p["max"] == p["sum"])')" "2 True True"
  eq "each point starts before its time" \
    "$(q "$M_DIR" 'ps = hist("wait") + hist("held"); print(len(ps), all(int(p["startTimeUnixNano"]) < int(p["timeUnixNano"]) for p in ps))')" "2 True"
  lock plain -- true
  once
  eq "the next point of the series starts at the time of the first, and has its own time after it" "$(q "$M_DIR" '
a, b = hist("wait")
print(labels(a) == labels(b), b["startTimeUnixNano"] == a["timeUnixNano"], int(b["startTimeUnixNano"]) < int(b["timeUnixNano"]))')" "True True True"
  # a value that equals a bound is in the bucket of that bound
  printf '%s\n' '{"v":1,"kind":"span","name":"lock.run","start":1767225600,"end":1767225601,"attrs":{"lock.resource":"on-bound","wait_ms":1000,"hold_ms":5000}}' >> "$(spool_file)"
  once
  eq "a wait of 1 second is in the bucket up to 1, a hold of 5 seconds in the bucket up to 5" "$(q "$M_DIR" '
p = [[x for x in hist(n) if labels(x)["lock.resource"] == "on-bound"] for n in ("wait", "held")]
print([len(x) for x in p], [[int(c) for c in x[0]["bucketCounts"]].index(1) for x in p])')" "[1, 1] [1, 2]"
  end_crit
}

c_R10_AC5() {
  begin R10.AC5; start_mock; enable
  lock plain -- true
  lock plain -- true
  once
  lock plain -- true
  once
  eq "over two cycles the counts add up to the three calls" "$(q "$M_DIR" 'print(count(hist("wait")), count(hist("held")))')" "3 3"
  local before seen
  seen=$(nreq "$M_DIR")
  before=$(cat "$F/state/telemetry/cursors.json")
  lock plain -- true
  answer "$M_DIR" 503
  once
  eq "a cycle answered 503 fails" "$RC" 1
  eq "and leaves cursors.json as it was" "$(cat "$F/state/telemetry/cursors.json")" "$before"
  answer "$M_DIR" 200
  once
  eq "the next cycle succeeds" "$RC" 0
  eq "the counts received with 200 add up to the one call" "$(FROM=$seen q "$M_DIR" 'print(count(hist("wait", True)))')" 1
  # a series that is not an object of non-negative integers is replaced; the cursors are kept
  seen=$(nreq "$M_DIR")
  python3 -B -c '
import json, sys
c = json.load(open(sys.argv[1]))
c["series"] = {"factory.lock.wait.duration {}": -1}
json.dump(c, open(sys.argv[1], "w"))' "$F/state/telemetry/cursors.json"
  lock plain -- true
  once
  eq "with a damaged series the export succeeds and sends only the new call" "$RC $(FROM=$seen q "$M_DIR" 'print(count(hist("wait")), len(sp("lock.run")))')" "0 1 1"
  end_crit
}

c_R10_AC6() {
  begin R10.AC6; start_mock; enable
  worktree_setup || { end_crit; return; }
  approve B requirements
  eq "the factory approve call exits 0" "$RC" 0
  once
  eq "its span is exported" "$RC $(q "$M_DIR" 'print([s["name"] for s in sp()])')" "0 ['walden.approve']"
  eq "and no histogram" "$(q "$M_DIR" 'print([m["name"] for m in received() if "histogram" in m or "sum" in m])')" "[]"
  lock plain -- true
  once
  eq "contrast: after a call of bin/factory lock the wait histogram is sent" "$(q "$M_DIR" 'print(count(hist("wait")))')" 1
  end_crit
}

# ================================================================ R11

# commits_setup: the stand-in Herdr, and a worktree of the factory for the repository repo.
commits_setup() {
  fake_herdr
  if ! new_repo repo feat; then fail "$(nm "a worktree of the factory")"; return 1; fi
}
# sample: one sample of the factory, with the stand-in Herdr; $RC is its status.
sample() {
  RC=0
  HERDR_ENV=1 PATH="$FAKE:$PATH" "$F/bin/telemetry.py" --sample > "$SCRATCH/sample.out" 2> "$SCRATCH/sample.err" || RC=$?
}
# add_commit <worktree> <file> [subject]: a line added to the file, committed; HEAD_NOW is the commit.
add_commit() {
  echo "line" >> "$1/$2"
  tgit -C "$1" add -- "$2" && tgit -C "$1" commit -q -m "${3:-add to $2}"
  HEAD_NOW=$(git -C "$1" rev-parse HEAD)
}
# merge_setup: a commit on the branch side of $WT, merged with --no-ff into its branch; SIDE and
# MERGE are the two commits.
merge_setup() {
  local branch
  branch=$(git -C "$WT" symbolic-ref --short HEAD)
  tgit -C "$WT" checkout -q -b side
  add_commit "$WT" side.txt; SIDE=$HEAD_NOW
  tgit -C "$WT" checkout -q "$branch"
  tgit -C "$WT" merge -q --no-ff -m "merge side" side
  MERGE=$(git -C "$WT" rev-parse HEAD)
}

c_R11_AC1() {
  begin R11.AC1; start_mock; enable
  commits_setup || { end_crit; return; }
  sample
  eq "the sample before the commits exits 0" "$RC" 0
  eq "and appends no factory.git.commit record" "$(spool_count factory.git.commit)" 0
  add_commit "$WT" one.txt
  add_commit "$WT" two.txt
  sample
  eq "the sample after two commits exits 0" "$RC" 0
  eq "and the spool gains two records" "$(spool_count factory.git.commit)" 2
  once
  eq "two logs with event.name factory.git.commit are received" "$(q "$M_DIR" 'print(len(commits()))')" 2
  # a subject with the byte that starts each commit in the sampler's log of git
  local odd
  add_commit "$WT" three.txt $'odd\036subject'; odd=$HEAD_NOW
  add_commit "$WT" four.txt
  sample
  eq "a commit with the byte 0x1e in its subject, and the commit after it, each give a record" "$(spool_count factory.git.commit)" 4
  once
  eq "and the log of that commit counts its one file" "$(q "$M_DIR" "print([V(l, 'factory.git.files_changed') for l in commit('$odd')])")" "[1]"
  end_crit
}

c_R11_AC2() {
  begin R11.AC2; start_mock; enable
  commits_setup || { end_crit; return; }
  local epoch
  epoch=$(python3 -B -c 'import time; print(int(time.time()) - 3600)')
  GIT_COMMITTER_DATE="@$epoch +0000" add_commit "$WT" one.txt
  sample
  once
  eq "the time of the log is the committer's time" "$(q "$M_DIR" 'print([l["timeUnixNano"] for l in commits()])')" "['${epoch}000000000']"
  end_crit
}

c_R11_AC3() {
  begin R11.AC3; start_mock; enable
  commits_setup || { end_crit; return; }
  add_commit "$WT" one.txt
  sample
  once
  eq "vcs.ref.head.revision is the identifier of the commit" "$(q "$M_DIR" 'print([V(l, "vcs.ref.head.revision") for l in commits()])')" "['$HEAD_NOW']"
  eq "of 40 characters" "${#HEAD_NOW}" 40
  end_crit
}

c_R11_AC4() {
  begin R11.AC4; start_mock; enable
  commits_setup || { end_crit; return; }
  local on_branch detached renamed
  tgit -C "$WT" checkout -q -B feat
  add_commit "$WT" one.txt; on_branch=$HEAD_NOW
  # a branch whose name is not the one of the folder
  if ! new_repo third wt3; then fail "$(nm "a third worktree")"; end_crit; return; fi
  tgit -C "$WT" checkout -q -b topic/renamed
  add_commit "$WT" three.txt; renamed=$HEAD_NOW
  if ! new_repo other det; then fail "$(nm "a second worktree")"; end_crit; return; fi
  git -C "$WT" checkout -q --detach
  add_commit "$WT" two.txt; detached=$HEAD_NOW
  sample
  once
  eq "vcs.ref.head.name of a commit on the branch feat" "$(q "$M_DIR" "print(V(commit('$on_branch')[0], 'vcs.ref.head.name'))")" "feat"
  eq "and the name of the branch, not of the folder" "$(q "$M_DIR" "print(V(commit('$renamed')[0], 'vcs.ref.head.name'))")" "topic/renamed"
  eq "none for a commit of a detached HEAD" "$(q "$M_DIR" "l = commit('$detached'); print(len(l), 'vcs.ref.head.name' in A(l[0]))")" "1 False"
  end_crit
}

c_R11_AC5() {
  begin R11.AC5; start_mock; enable
  commits_setup || { end_crit; return; }
  add_commit "$WT" one.txt
  sample
  eq "the record of the spool has the top folder of the worktree" "$(python3 -B -c '
import json, sys
for line in open(sys.argv[1], encoding="utf-8"):
    r = json.loads(line)
    if r.get("attrs", {}).get("event.name") == "factory.git.commit":
        print(r["attrs"].get("worktree"))' "$(spool_file)")" "$(cd "$WT" && pwd -P)"
  once
  eq "the received log has it, with <factory> for the factory folder" "$(q "$M_DIR" 'print([V(l, "worktree") for l in commits()])')" "['<factory>/wt/repo/feat']"
  end_crit
}

c_R11_AC6() {
  begin R11.AC6; start_mock; enable
  commits_setup || { end_crit; return; }
  merge_setup
  sample
  once
  eq "factory.git.merge is true for the merge commit, a boolean" "$(q "$M_DIR" "print(A(commit('$MERGE')[0])['factory.git.merge'])")" "{'boolValue': True}"
  eq "and false for the commit of side" "$(q "$M_DIR" "print(A(commit('$SIDE')[0])['factory.git.merge'])")" "{'boolValue': False}"
  end_crit
}

c_R11_AC7() {
  begin R11.AC7; start_mock; enable
  commits_setup || { end_crit; return; }
  printf 'one\ntwo\nthree\nfour\n' > "$WT/README"
  tgit -C "$WT" commit -q -a -m "a README of four lines"
  tgit -C "$WT" push -q origin HEAD:main
  printf 'one\ntwo\n' > "$WT/README"
  printf 'a\nb\nc\n' > "$WT/three.txt"
  printf 'bin\0ary\n' > "$WT/blob.bin"
  tgit -C "$WT" add README three.txt blob.bin
  tgit -C "$WT" commit -q -m "change three files"
  sample
  once
  eq "only the commit that is not on origin is new" "$(q "$M_DIR" 'print(len(commits()))')" 1
  eq "3 files, 3 lines added and 2 deleted, as integers" \
    "$(q "$M_DIR" 'a = A(commits()[0]); print([a.get("factory.git." + k) for k in ("files_changed", "lines_added", "lines_deleted")])')" \
    "[{'intValue': '3'}, {'intValue': '3'}, {'intValue': '2'}]"
  end_crit
}

c_R11_AC8() {
  begin R11.AC8; start_mock; enable
  commits_setup || { end_crit; return; }
  merge_setup
  sample
  once
  eq "the log of the merge commit has none of the three counts" \
    "$(q "$M_DIR" "a = A(commit('$MERGE')[0]); print(sorted(k for k in a if k.startswith('factory.git.')))")" "['factory.git.merge']"
  eq "contrast: the log of the commit of side has them" \
    "$(q "$M_DIR" "print(V(commit('$SIDE')[0], 'factory.git.lines_added'))")" "1"
  end_crit
}

# integration_setup: commits_setup with item B on the row of feat, and the worktree
# wt/repo/_integration of the same repository in $INT.
integration_setup() {
  commits_setup || return 1
  item_row B feat "${1:-t-spec}"
  if ! "$F/bin/factory" worktree integration repo "$SCRATCH/checkout-repo" > "$SCRATCH/integration.out" 2>&1; then
    fail "$(nm "the integration worktree")" "$(cat "$SCRATCH/integration.out")"; return 1
  fi
  INT="$F/wt/repo/_integration"
}

c_R11_AC9() {
  begin R11.AC9; start_mock; enable
  integration_setup || { end_crit; return; }
  local own merged_in merged merge branch
  branch=$(git -C "$WT" symbolic-ref --short HEAD)
  add_commit "$WT" one.txt; own=$HEAD_NOW
  sample
  add_commit "$INT" int.txt; merged_in=$HEAD_NOW
  sample
  # merged into _integration, whose path comes first, before any sample
  add_commit "$WT" two.txt; merged=$HEAD_NOW
  tgit -C "$INT" merge -q --no-ff -m "merge the item" "$branch"
  merge=$(git -C "$INT" rev-parse HEAD)
  sample
  once
  eq "four commits, one log each" "$(q "$M_DIR" 'print(len(commits()), len(set(V(l, "vcs.ref.head.revision") for l in commits())))')" "4 4"
  eq "the commit of feat is in the trace of item B" "$(q "$M_DIR" "print(commit('$own')[0]['traceId'])")" "$(item_trace B)"
  eq "the commit of _integration is in the trace of the round" "$(q "$M_DIR" "print(commit('$merged_in')[0]['traceId'])")" "$(round_trace)"
  eq "a commit of feat merged before any sample stays with item B" "$(q "$M_DIR" "print(commit('$merged')[0]['traceId'])")" "$(item_trace B)"
  eq "and with the worktree feat" "$(q "$M_DIR" "print(V(commit('$merged')[0], 'worktree'))")" "<factory>/wt/repo/feat"
  eq "the merge commit is in the trace of the round" "$(q "$M_DIR" "print(commit('$merge')[0]['traceId'])")" "$(round_trace)"
  end_crit
}

c_R11_AC10() {
  begin R11.AC10; start_mock; enable
  integration_setup wf-impl || { end_crit; return; }
  local one two int
  add_commit "$WT" one.txt; one=$HEAD_NOW
  sample
  item_row B feat "wf-impl, wf-spec"
  add_commit "$WT" two.txt; two=$HEAD_NOW
  sample
  item_row B feat wf-impl
  add_commit "$INT" int.txt; int=$HEAD_NOW
  sample
  once
  eq "agent.name is the one holder of the item" "$(q "$M_DIR" "print(V(commit('$one')[0], 'agent.name'))")" "wf-impl"
  eq "none with two holders" "$(q "$M_DIR" "l = commit('$two'); print(len(l), 'agent.name' in A(l[0]))")" "1 False"
  eq "none for the commit of _integration" "$(q "$M_DIR" "l = commit('$int'); print(len(l), 'agent.name' in A(l[0]))")" "1 False"
  end_crit
}

# recorded: the commits of commits.txt, sorted, one line each.
recorded() { sort "$F/state/telemetry/commits.txt" 2> /dev/null; }
# spool_revisions <n>: the revisions of the factory.git.commit records of the spool after the n first.
spool_revisions() {
  python3 -B -c '
import json, sys
rs = [json.loads(line) for line in open(sys.argv[1], encoding="utf-8")]
rs = [r["attrs"]["vcs.ref.head.revision"] for r in rs if r.get("attrs", {}).get("event.name") == "factory.git.commit"]
print(",".join(rs[int(sys.argv[2]):]))' "$(spool_file)" "$1"
}

c_R11_AC12() {
  begin R11.AC12; start_mock; enable
  commits_setup || { end_crit; return; }
  local one two merge branch late
  branch=$(git -C "$WT" symbolic-ref --short HEAD)
  if ! "$F/bin/factory" worktree add repo "$SCRATCH/checkout-repo" other > "$SCRATCH/other.out" 2>&1; then
    fail "$(nm "a second worktree of the repository")" "$(cat "$SCRATCH/other.out")"; end_crit; return
  fi
  add_commit "$WT" one.txt; one=$HEAD_NOW
  add_commit "$WT" two.txt; two=$HEAD_NOW
  sample
  eq "two commits, two records" "$(spool_count factory.git.commit)" 2
  eq "commits.txt holds the two identifiers" "$(recorded)" "$(printf '%s\n%s\n' "$one" "$two" | sort)"
  sample
  eq "a second sample appends no record" "$RC $(spool_count factory.git.commit)" "0 2"
  tgit -C "$F/wt/repo/other" merge -q --no-ff -m "merge feat" "$branch"
  merge=$(git -C "$F/wt/repo/other" rev-parse HEAD)
  sample
  eq "feat merged into another worktree: one record, the merge commit" "$(spool_revisions 2)" "$merge"
  echo "not json" > "$F/state/telemetry/lifecycle.json"
  sample
  eq "after lifecycle.json is damaged, no commit is recorded again" "$RC $(spool_count factory.git.commit)" "0 3"
  expect_exists "$(nm "and the damaged file was set aside")" "$F/state/telemetry/lifecycle.json.bad"
  echo "not json" > "$F/state/telemetry/lifecycle.json"
  add_commit "$WT" late.txt; late=$HEAD_NOW
  sample
  eq "nor with a new commit, which is the one record" "$(spool_revisions 3)" "$late"
  # a sample that cannot write the spool: a folder is where the file was
  local unsent before
  add_commit "$WT" unsent.txt; unsent=$HEAD_NOW
  before=$(recorded)
  mv "$(spool_file)" "$SCRATCH/spool.saved"; mkdir "$(spool_file)"
  sample
  eq "a sample that cannot write the spool fails" "$((RC != 0))" 1
  eq "and adds no line to commits.txt" "$(recorded)" "$before"
  rmdir "$(spool_file)"; mv "$SCRATCH/spool.saved" "$(spool_file)"
  sample
  eq "the next sample writes the one record of that commit" "$RC $(spool_revisions 4)" "0 $unsent"
  eq "and then commits.txt holds it" "$(recorded | grep -c "$unsent")" 1
  end_crit
}

c_R11_AC11() {
  begin R11.AC11; start_mock; enable
  commits_setup || { end_crit; return; }
  add_commit "$WT" one.txt subject-marker-8d2e
  sample
  once FACTORY_OTEL_CAPTURE=full
  has "in full capture factory.git.subject holds the first line of the message" \
    "$(q "$M_DIR" 'print([V(l, "factory.git.subject") for l in commits()])')" "['subject-marker-8d2e']"
  has "and the running guide names that line among what only full sends" \
    "$(grep -F '**What it sends.**' "$SKILL/references/running.md" | sed 's/.*Only `full` sends the content: //; s/\..*//')" \
    "the first line of each commit message"
  # again, in a new factory with the capture unset
  stop_bg; rm -rf "$SCRATCH"; SCRATCH=""; new_factory; MOCKN=0; start_mock; enable
  commits_setup || { end_crit; return; }
  add_commit "$WT" one.txt subject-marker-8d2e
  sample
  once
  eq "in metadata capture the log is received" "$(q "$M_DIR" 'print(len(commits()))')" 1
  eq "and no request holds the marker" "$(q "$M_DIR" 'print("subject-marker-8d2e" in T)')" "False"
  end_crit
}

c_R11_AC13() {
  begin R11.AC13; start_mock; enable
  commits_setup || { end_crit; return; }
  local broken_status broken_records
  add_commit "$WT" one.txt
  mkdir -p "$F/wt/repo/broken" "$F/state"
  echo "gitdir: $SCRATCH/no-such-folder" > "$F/wt/repo/broken/.git"
  cp -Rp "$F/state" "$SCRATCH/state.saved"
  sample
  broken_status=$RC; broken_records=$(spool_count factory.git.commit)
  eq "with a worktree where git fails, the record of the other commit is written" "$broken_records" 1
  eq "and no line Traceback" "$(grep -c Traceback "$SCRATCH/sample.err" || true)" 0
  rm -rf "$F/state" "$F/wt/repo/broken"
  cp -Rp "$SCRATCH/state.saved" "$F/state"
  sample
  eq "the exit status is the one of the sample without that worktree" "$broken_status" "$RC"
  eq "which writes the same record" "$(spool_count factory.git.commit)" 1
  end_crit
}

# ================================================================ R12

# two_commits: a file of two lines that origin has, then two new commits: one file with 3 lines
# added and 2 deleted, and two files with 5 lines added.
two_commits() {
  commits_setup || return 1
  printf 'one\ntwo\n' > "$WT/base.txt"
  tgit -C "$WT" add base.txt && tgit -C "$WT" commit -q -m "a file of two lines" || return 1
  tgit -C "$WT" push -q origin HEAD:main || return 1
  printf 'a\nb\nc\n' > "$WT/base.txt"
  tgit -C "$WT" commit -q -a -m "rewrite it" || return 1
  printf 'a\nb\nc\n' > "$WT/three.txt"
  printf 'a\nb\n' > "$WT/two.txt"
  tgit -C "$WT" add three.txt two.txt && tgit -C "$WT" commit -q -m "two new files"
}

c_R12_AC1() {
  begin R12.AC1; start_mock; enable
  two_commits || { fail "$(nm "two commits")"; end_crit; return; }
  sample
  once
  eq "the export succeeds, with the two commits" "$RC $(q "$M_DIR" 'print(len(commits()))')" "0 2"
  eq "the counters add up to 8 lines added, 2 deleted and 3 files" \
    "$(q "$M_DIR" 'print([total(adds(n)) for n in ("lines_added", "lines_deleted", "files_changed")])')" "[8, 2, 3]"
  end_crit
}

c_R12_AC2() {
  begin R12.AC2; start_mock; enable
  integration_setup wf-impl || { end_crit; return; }
  add_commit "$WT" one.txt
  add_commit "$INT" int.txt
  sample
  once
  local name
  for name in lines_added lines_deleted files_changed; do
    eq "the points of factory.code.$name are those of item B by wf-impl, and one with no attribute" \
      "$(q "$M_DIR" "print(sorted(sorted(labels(p).items()) for p in adds('$name')))")" \
      "[[], [('agent.name', 'wf-impl'), ('factory.item.id', 'B')]]"
  done
  end_crit
}

c_R12_AC3() {
  begin R12.AC3; start_mock; enable
  two_commits || { fail "$(nm "two commits")"; end_crit; return; }
  sample
  once
  eq "the three counters are monotonic sums with delta temporality, in their units" "$(q "$M_DIR" '
print(sorted((m["name"], m["unit"], m["sum"]["isMonotonic"], m["sum"]["aggregationTemporality"]) for m in received() if "sum" in m))')" \
    "[('factory.code.files_changed', '{file}', True, 1), ('factory.code.lines_added', '{line}', True, 1), ('factory.code.lines_deleted', '{line}', True, 1)]"
  eq "each point starts before its time" "$(q "$M_DIR" '
ps = [p for n in ("lines_added", "lines_deleted", "files_changed") for p in adds(n)]
print(len(ps), all(int(p["startTimeUnixNano"]) < int(p["timeUnixNano"]) for p in ps))')" "3 True"
  end_crit
}

c_R12_AC4() {
  begin R12.AC4; start_mock; enable
  commits_setup || { end_crit; return; }
  printf 'a\nb\n' > "$WT/first.txt"
  tgit -C "$WT" add first.txt && tgit -C "$WT" commit -q -m "two lines"
  sample
  once
  printf 'a\nb\nc\n' > "$WT/second.txt"
  tgit -C "$WT" add second.txt && tgit -C "$WT" commit -q -m "three lines"
  sample
  once
  eq "over both cycles the points of factory.code.lines_added add up to the lines of both commits" \
    "$(q "$M_DIR" 'print(len(adds("lines_added")), total(adds("lines_added")))')" "2 5"
  eq "and the second point of the series does not overlap the first" "$(q "$M_DIR" '
a, b = adds("lines_added")
print(int(a["timeUnixNano"]) <= int(b["startTimeUnixNano"]) < int(b["timeUnixNano"]))')" "True"
  end_crit
}

# ================================================================ R14

c_R14_AC1() {
  begin R14.AC1; start_mock; enable
  worktree_setup || { end_crit; return; }
  ( cd "$WT" && "$F/bin/factory" lock plain -- true > /dev/null 2>&1 )
  ( cd "$WT" && "$F/bin/factory" lock plain --run-timeout 1 -- sh -c 'sleep 30' > /dev/null 2>&1 )
  approve B requirements
  eq "the approved call exits 0" "$RC" 0
  pf "$WT"
  eq "the preflight exits 0" "$RC" 0
  once
  eq "the export succeeds" "$RC" 0
  local both
  both="[('B', '$(item_trace B)')]"
  eq "two lock.run spans carry factory.item.id B, in the trace of item B" \
    "$(q "$M_DIR" 'print([(V(s, "factory.item.id"), s["traceId"]) for s in sp("lock.run")])')" "[('B', '$(item_trace B)'), ('B', '$(item_trace B)')]"
  eq "the incident log carries it" "$(q "$M_DIR" 'print([(V(l, "factory.item.id"), l["traceId"]) for l in inc()])')" "$both"
  eq "the walden.approve span carries it" "$(q "$M_DIR" 'print([(V(s, "factory.item.id"), s["traceId"]) for s in sp("walden.approve")])')" "$both"
  eq "the delivery.preflight span carries it" "$(q "$M_DIR" 'print([(V(s, "factory.item.id"), s["traceId"]) for s in sp("delivery.preflight")])')" "$both"
  end_crit
}

c_R14_AC2() {
  begin R14.AC2; start_mock; enable
  integration_setup || { end_crit; return; }
  local own merged branch
  branch=$(git -C "$WT" symbolic-ref --short HEAD)
  add_commit "$WT" one.txt; own=$HEAD_NOW
  sample
  add_commit "$WT" two.txt; merged=$HEAD_NOW
  tgit -C "$INT" merge -q --no-ff -m "merge the item" "$branch"
  sample
  once
  eq "the commit of feat carries factory.item.id B" "$(q "$M_DIR" "print([V(l, 'factory.item.id') for l in commit('$own')])")" "['B']"
  eq "so does a commit of feat merged into _integration before any sample" "$(q "$M_DIR" "print([V(l, 'factory.item.id') for l in commit('$merged')])")" "['B']"
  end_crit
}

c_R14_AC3() {
  begin R14.AC3; start_mock; enable
  integration_setup || { end_crit; return; }
  notify_setup; close_setup; agents_setup
  mkdir -p "$SCRATCH/outside"
  ( cd "$SCRATCH/outside" && "$F/bin/factory" lock plain -- true > /dev/null 2>&1 )
  rm -f "$F/board/STATUS.md" "$F/board/events.jsonl"
  cp "$SCRATCH/STATUS.template" "$F/board/STATUS.md"        # no row names feat any more
  ( cd "$WT" && "$F/bin/factory" lock plain -- true > /dev/null 2>&1 )
  HERDR_ENV=1 notify t b
  eq "bin/factory notify exits 0" "$RC" 0
  agents add t-implementer
  eq "bin/factory agents add exits 0" "$RC" 0
  close_py
  eq "bin/factory close exits 0" "$RC" 0
  add_commit "$INT" int.txt
  sample
  eq "the sample exits 0" "$RC" 0
  once
  eq "the export succeeds" "$RC" 0
  eq "each record is received: two lock.run spans, a note, an agent log, round.closed, and commits" \
    "$(q "$M_DIR" 'print(len(sp("lock.run")), len(notes()), len(agent_logs()), len(lg("round.closed")), len(commits()) > 0)')" "2 1 1 1 True"
  eq "and none carries factory.item.id" "$(q "$M_DIR" 'print([x["name"] if "name" in x else V(x, "event.name") for x in spans() + logs() if "factory.item.id" in A(x)])')" "[]"
  # --emit refuses a field of any kind named factory.item.id, and writes nothing
  local field before
  for field in s:factory.item.id=Y i:factory.item.id=1 b:factory.item.id=true ms:factory.item.id=1,2 c:factory.item.id=Y; do
    before=$(spool_lines)
    ( cd "$SCRATCH/outside" && "$F/bin/telemetry.py" --emit span probe start=1 "$field" > /dev/null 2>&1 ); RC=$?
    eq "--emit with $field exits 2" "$RC" 2
    eq "and appends nothing" "$(spool_lines)" "$before"
  done
  end_crit
}

# ================================================================ the whole file

run_criterion() {
  local fn="c_${1//./_}"
  if [ "$(type -t "$fn")" = function ]; then
    "$fn"
  else
    begin "$1"
    fail "$(nm "criterion $1 has no function in this file")"
    end_crit
  fi
}

if [ $# -gt 0 ]; then
  for id in "$@"; do
    case "$CRITERIA" in
      *" $id "*) run_criterion "$id" ;;
      *) fail "unknown criterion: $id" ;;
    esac
  done
else
  for id in $CRITERIA; do run_criterion "$id"; done
  missing=""
  for id in $CRITERIA; do
    case "$HELD " in *" $id "*) ;; *) missing="$missing $id" ;; esac
  done
  if [ "$HELD_N" -eq 97 ] && [ -z "$missing" ]; then
    pass "every criterion of script-event-hooks holds (97)"
  else
    fail "every criterion of script-event-hooks holds (97)" "held: $HELD_N" "missing:$missing"
  fi
fi
finish
