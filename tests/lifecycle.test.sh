#!/usr/bin/env bash
# lifecycle.test.sh — bin/telemetry.py --sample, the daemon that samples, bin/factory agents up, and
# the telemetry line of bin/factory status: the state of the round as records of the spool.
#
#   tests/lifecycle.test.sh                 every criterion of factory-metrics-and-lifecycle
#   tests/lifecycle.test.sh R3.AC5 R4.AC1   only those criteria
#
# Each criterion has one function that makes its own scratch factory, its own mock collectors
# (tests/mock-collector.py, on 127.0.0.1), its own boards and its own spool, so it runs alone.
# Every check of a criterion ends its name with "(factory-metrics-and-lifecycle <criterion>)", and
# a criterion that ran at least one check, none of which failed, ends with the line
# "criterion holds (factory-metrics-and-lifecycle <criterion>)". Nothing imports a script.
# shellcheck disable=SC1091,SC2016,SC2119,SC2120
. "$(dirname "$0")/lib.sh"

# What the person who runs the tests has in the environment must not reach the scripts.
for v in $(env | sed -n 's/^\(OTEL_[A-Za-z0-9_]*\)=.*/\1/p') FACTORY_OTEL_CAPTURE HERDR_ENV FACTORY_LOW_DISK_GB \
  http_proxy https_proxy HTTP_PROXY HTTPS_PROXY ALL_PROXY all_proxy; do
  unset "$v"
done
export no_proxy=127.0.0.1 NO_PROXY=127.0.0.1 PYTHONDONTWRITEBYTECODE=1

CRITERIA=" R1.AC1 R1.AC2 R1.AC3 R1.AC4 \
R2.AC1 R2.AC2 R2.AC3 R2.AC4 R2.AC5 R2.AC6 R2.AC7 R2.AC8 R2.AC9 \
R3.AC1 R3.AC2 R3.AC3 R3.AC4 R3.AC5 R3.AC6 R3.AC7 R3.AC8 R3.AC9 R3.AC10 R3.AC11 R3.AC12 \
R4.AC1 R4.AC2 R4.AC3 R4.AC4 R4.AC5 R4.AC6 R4.AC7 R4.AC8 R4.AC9 \
R5.AC1 R5.AC2 R5.AC3 R5.AC4 R5.AC5 R5.AC6 R5.AC7 R5.AC8 R5.AC9 R5.AC10 R5.AC11 R5.AC12 \
R5.AC13 R5.AC14 R5.AC15 \
R6.AC1 R6.AC2 R6.AC3 R6.AC4 R6.AC5 R6.AC6 R6.AC7 R6.AC8 R6.AC9 \
R7.AC1 R7.AC2 R7.AC3 R7.AC4 \
R8.AC1 R8.AC2 R8.AC3 \
R9.AC1 R9.AC2 R9.AC3 R9.AC4 R9.AC5 \
R10.AC1 R10.AC2 R10.AC3 R10.AC4 R10.AC5 \
R11.AC1 R11.AC2 R11.AC3 R11.AC4 \
R12.AC1 R12.AC2 R12.AC3 R12.AC4 R12.AC5 \
R13.AC1 R13.AC2 R13.AC3 \
R14.AC1 R14.AC2 R14.AC3 R14.AC4 \
R15.AC1 R15.AC2 R15.AC3 R15.AC4 \
R16.AC1 R16.AC2 R16.AC3 \
R17.AC1 R17.AC2 R17.AC3 R17.AC4 R17.AC5 R17.AC6 R17.AC7 R17.AC8 \
R18.AC1 R18.AC2 \
R19.AC1 R19.AC2 R19.AC3 R19.AC4 R19.AC5 R19.AC6 R19.AC7 R19.AC8 "
CUR=""; B_PASSED=0; B_FAILED=0; HELD=""; HELD_N=0
M_DIR=""; M_PORT=""; M_PID=""; MOCKN=0; RC=0; DPID=""

# ---------------------------------------------------------------- frame of a criterion

stop_bg() {
  local pid
  for pid in $BG_PIDS; do
    kill -KILL "$pid" 2> /dev/null
    wait "$pid" 2> /dev/null
  done
  BG_PIDS=""
}

# begin <criterion>: a clean scratch factory, no process of the criterion before.
begin() {
  CUR=$1
  # shellcheck disable=SC2153  # PASSED and FAILED are counted by tests/lib.sh
  B_PASSED=$PASSED
  # shellcheck disable=SC2153
  B_FAILED=$FAILED
  stop_bg
  if [ -n "$SCRATCH" ]; then rm -rf "$SCRATCH"; SCRATCH=""; fi
  new_factory
  MOCKN=0
  mkdir -p "$LOCKS"
}

# end_crit: the closing line of the criterion.
end_crit() {
  stop_bg
  if [ "$PASSED" -gt "$B_PASSED" ] && [ "$FAILED" -eq "$B_FAILED" ]; then
    pass "criterion holds (factory-metrics-and-lifecycle $CUR)"
    HELD="$HELD $CUR"; HELD_N=$((HELD_N + 1))
  else
    fail "criterion holds (factory-metrics-and-lifecycle $CUR)" "checks run: $((PASSED - B_PASSED)), failed: $((FAILED - B_FAILED))"
  fi
}

nm() { printf '%s (factory-metrics-and-lifecycle %s)' "$1" "$CUR"; }
eq() { expect_eq "$(nm "$1")" "$2" "$3"; }      # <what> <actual> <expected>
# has <what> <text> <needle>: the text holds the needle
has() { case "$2" in *"$3"*) pass "$(nm "$1")" ;; *) fail "$(nm "$1")" "no '$3' in: $2" ;; esac; }
# lacks <what> <text> <needle>
lacks() { case "$2" in *"$3"*) fail "$(nm "$1")" "found '$3' in: $2" ;; *) pass "$(nm "$1")" ;; esac; }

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
ep() { printf 'OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:%s' "$1"; }
nreq() { if [ -f "$1/requests.jsonl" ]; then wc -l < "$1/requests.jsonl" | tr -d ' '; else echo 0; fi; }
wait_reqs() {       # <mock folder> <count>: until that many requests arrived
  local n=0
  while [ "$(nreq "$1")" -lt "$2" ]; do
    n=$((n + 1))
    if [ "$n" -gt 200 ]; then return 1; fi
    sleep 0.05
  done
}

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
def metrics(): return _walk("/v1/metrics", "resourceMetrics", "scopeMetrics", "metrics")
def val(v):
    for t in ("stringValue", "boolValue", "doubleValue"):
        if t in v: return v[t]
    if "intValue" in v: return {"intValue": v["intValue"]}
    return v
def A(x): return {a["key"]: val(a["value"]) for a in x.get("attributes", [])}
def ev(name): return [l for l in logs() if A(l).get("event.name") == name]
def sp(name): return [s for s in spans() if s["name"] == name]
def pv(name):
    out = []
    for m in metrics():
        if m["name"] != name: continue
        for p in m["gauge"]["dataPoints"]:
            v = float(p["asInt"]) if "asInt" in p else p["asDouble"]
            out.append({"a": A(p), "v": v, "t": int(p["timeUnixNano"]), "u": m.get("unit")})
    return out
def pmap(name, key): return sorted((p["a"].get(key), p["v"]) for p in pv(name))
def mnames(): return sorted(set(m["name"] for m in metrics()))
T = "\n".join(r["text"] for r in R)
'
# q <mock folder> <python code>: runs the code with the requests of the mock loaded.
# FROM=<n> q ... looks only at the requests after the n first.
q() { python3 -B -c "$PRE
$2" "$1" 2>&1; }

# ---------------------------------------------------------------- the factory, its spool and its boards

spool_file() { printf '%s/state/telemetry/events.jsonl' "$F"; }
nlines() { if [ -f "$(spool_file)" ]; then wc -l < "$(spool_file)" | tr -d ' '; else echo 0; fi; }
SPL='
import json, os, sys
P = sys.argv[1]
S = [json.loads(l) for l in open(P, encoding="utf-8")] if os.path.exists(P) else []
S = S[int(os.environ.get("SKIP", "0")):]
def ev(name): return [r for r in S if r.get("attrs", {}).get("event.name") == name]
def kind(k): return [r for r in S if r["kind"] == k]
def met(name): return [r for r in S if r["kind"] == "metric" and r["name"] == name]
'
# spl <python code>: runs the code with the records of the spool of the scratch factory loaded.
# SKIP=<n> spl ... looks only at the records after the n first.
spl() { python3 -B -c "$SPL
$1" "$(spool_file)" 2>&1; }
state_listing() {   # the files of state/telemetry with size and checksum, or "absent"
  local d="$F/state/telemetry" f
  if [ ! -d "$d" ]; then echo absent; return; fi
  (cd "$d" && find . -type f | sort | while read -r f; do printf '%s %s %s\n' "$f" "$(wc -c < "$f" | tr -d ' ')" "$(cksum < "$f")"; done)
}
round_of() { sed -n 's/^ROUND="\(.*\)"$/\1/p' "$F/factory.env"; }
# rid <factory real path> <round>, tid <round id> [<item>]: the identifiers, from the design of
# otel-core-and-exporter.
rid() { python3 -B -c 'import hashlib, sys
print(hashlib.sha256(("walden-agentic-factory/round\0" + sys.argv[1] + "\0" + sys.argv[2]).encode()).hexdigest()[:16])' "$1" "$2"; }
tid() { python3 -B -c 'import hashlib, sys
s = "trace\0" + sys.argv[1] + ("\0" + sys.argv[2] if len(sys.argv) > 2 else "")
print(hashlib.sha256(s.encode()).hexdigest()[:32])' "$@"; }
round_trace() { tid "$(rid "$F" "$(round_of)")"; }
item_trace() { tid "$(rid "$F" "$(round_of)")" "$1"; }
now() { python3 -B -c 'import time; print("%.6f" % time.time())'; }

# tel [VAR=value ...] -- <arguments>: runs the factory's bin/telemetry.py with those variables
# in its environment. $RC is its status, $SCRATCH/out and $SCRATCH/err what it printed.
tel() {
  local -a e=()
  while [ $# -gt 0 ] && [ "$1" != "--" ]; do e+=("$1"); shift; done
  shift
  RC=0
  env ${e[@]+"${e[@]}"} "$F/bin/telemetry.py" "$@" > "$SCRATCH/out" 2> "$SCRATCH/err" || RC=$?
}
OUT() { cat "$SCRATCH/out"; }
ERR() { cat "$SCRATCH/err"; }
# sm [VAR=value ...]: --sample with the endpoint of the current mock. xp [VAR=value ...]: --once.
sm() { tel "$(ep "$M_PORT")" ${@+"$@"} -- --sample; }
xp() { tel "$(ep "$M_PORT")" ${@+"$@"} -- --once; }
procs() {           # the lines of ps that hold the factory's bin/telemetry.py and the needle
  ps -Aww -o pid=,command= | NEEDLE="$F/bin/telemetry.py" EXTRA="${1:-}" python3 -B -c '
import os, sys
needle, extra = os.environ["NEEDLE"], os.environ["EXTRA"]
for line in sys.stdin:
    if needle in line and extra in line:
        print(line.rstrip())'
}
track_daemon() { DPID=$(cat "$F/state/telemetry/daemon.pid" 2> /dev/null); BG_PIDS="$BG_PIDS $DPID"; }

# The boards, in the formats of the templates of assets/factory/.
# bput <file> <heading> <line>: the line right after the heading (for "## Items", after the separator).
bput() { python3 -B -c '
import sys
path, head, text = sys.argv[1:4]
lines = open(path, encoding="utf-8").read().split("\n")
for i, line in enumerate(lines):
    if line == head:
        j = i + 1
        if head == "## Items":
            while not lines[j].startswith("| ---"):
                j += 1
            j += 1
        lines.insert(j, text)
        break
else:
    sys.exit("no heading " + head)
open(path, "w", encoding="utf-8").write("\n".join(lines))' "$@"; }
# brm <file> <exact line>: removes the line. brep <file> <old> <new>: replaces a text.
brm() { python3 -B -c '
import sys
path, text = sys.argv[1:3]
lines = open(path, encoding="utf-8").read().split("\n")
lines.remove(text)
open(path, "w", encoding="utf-8").write("\n".join(lines))' "$@"; }
brep() { python3 -B -c '
import sys
path, old, new = sys.argv[1:4]
text = open(path, encoding="utf-8").read()
if old not in text:
    sys.exit("no text " + old)
open(path, "w", encoding="utf-8").write(text.replace(old, new, 1))' "$@"; }
STATUS_MD() { printf '%s/board/STATUS.md' "$F"; }
# item_row <item> <phase cell> [<feature>]
item_row() { bput "$(STATUS_MD)" "## Items" "| 1 | $1 | ${3:-feat-$1} | $2 | agent | |"; }
blocking() { bput "$(STATUS_MD)" "### Blocking" "$1"; }
nonblocking() { bput "$(STATUS_MD)" "### Non-blocking" "$1"; }
decision() { bput "$(STATUS_MD)" "## Decisions" "$1"; }
signal() { bput "$F/RETRO.md" "## Signals" "$1"; }
# item_board <item>: the board of an item with the template's row in its Findings table.
item_board() {
  printf '# %s — feat-%s\n\n## Review\n\n### Findings\n\n| Finding | Severity | What | Owner | State |\n| --- | --- | --- | --- | --- |\n| <round>.<number> | <blocker, major, minor or nit> | <one line> | <the agent that acts> | <open, closed @ sha, or left: why> |\n' \
    "$1" "$1" > "$F/board/$1-feat-$1.md"
}
# finding <item> <id> <severity> <what> <owner> <state>
finding() { printf '| %s | %s | %s | %s | %s |\n' "$2" "$3" "$4" "$5" "$6" >> "$F/board/$1-feat-$1.md"; }
# full_boards: items, a question of each kind, a decision, findings and signals.
full_boards() {
  item_row A "spec (requirements)"; item_row B "round 0 (design)"
  blocking "- **1** (2026-12-04 09:30, A) — Which option? Options: A; B. Recommended: A"
  nonblocking "- **2** (2026-12-04 09:40, B) — Naming. Decided by default: A, because it is short. Risk: none"
  decision "- 2026-12-04 10:15 — question 3 (asked 2026-12-04 09:30): A (as recommended)"
  item_board A
  finding A 0.1 major "the wrong thing" wf-spec open
  finding A 0.2 minor "a small thing" wf-spec open
  signal "- 2026-12-04 11:00 · wf-spec · proof ran twice · board/D"
  signal "- 2026-12-04 11:05 · wf-reviewer · a note · board/A"
}
# The transition log. phl <python code>: runs the code with L, the lines of phases.jsonl that are
# JSON objects, and of(item), those of an item.
phases() { printf '%s/state/telemetry/phases.jsonl' "$F"; }
PHL='
import json, os, sys
P = sys.argv[1]
def _load(l):
    try: return json.loads(l)
    except ValueError: return None
L = [x for x in map(_load, open(P, encoding="utf-8")) if isinstance(x, dict)] if os.path.exists(P) else []
def of(item): return [x for x in L if x.get("item") == item]
'
phl() { python3 -B -c "$PHL
$1" "$(phases)" 2>&1; }
# log_line <time as JSON> <item> <from, or null> <to>: one line of phases.jsonl written by a check.
log_line() {
  mkdir -p "$F/state/telemetry"
  python3 -B -c 'import json, sys
when, item, left, entered = sys.argv[1:5]
print(json.dumps({"v": 1, "time": json.loads(when), "item": item, "from": None if left == "null" else left,
                  "to": entered}, separators=(",", ":")))' "$@" >> "$(phases)"
}
# phase_spans <first line to count after>: the item.phase records of the spool.
phase_spans() { SKIP=$1 spl "print(len([r for r in kind('span') if r['name'] == 'item.phase']))"; }
mtime_ns() { python3 -B -c 'import os, sys; print(os.stat(sys.argv[1]).st_mtime_ns)' "$1"; }
# stub_status <exit1|notjson|hang|slow|waiting>: bin/factory of the scratch factory replaced by a
# stand-in; the real one stays beside it as bin/factory.real.
stub_status() {
  if [ ! -e "$F/bin/factory.real" ]; then cp "$F/bin/factory" "$F/bin/factory.real"; fi
  case $1 in
    exit1) printf '#!/bin/sh\nexit 1\n' > "$F/bin/factory.tmp" ;;
    notjson) printf '#!/bin/sh\necho "not json"\n' > "$F/bin/factory.tmp" ;;
    hang) printf '#!/bin/sh\necho $$ > "%s/status.pid"\nexec sleep 300\n' "$SCRATCH" > "$F/bin/factory.tmp" ;;
    slow) printf '#!/bin/sh\nsleep 1\nexec "$(dirname "$0")/factory.real" "$@"\n' > "$F/bin/factory.tmp" ;;
    waiting) printf '#!/bin/sh\nprintf '\''{"format":1,"items":[{"item":"D","phase":"waiting"}],"agents":[],"waiting":{"blocking":[],"non_blocking":[]},"resources":[],"disk_free_gb":100.0,"attention":[]}\\n'\''\n' > "$F/bin/factory.tmp" ;;
  esac
  chmod +x "$F/bin/factory.tmp"
  mv -f "$F/bin/factory.tmp" "$F/bin/factory"
}
unstub_status() { cp "$F/bin/factory.real" "$F/bin/factory.tmp"; chmod +x "$F/bin/factory.tmp"; mv -f "$F/bin/factory.tmp" "$F/bin/factory"; }
# Log-backed fixtures for bin/factory status --json: orchestrator pane, git worktrees, items,
# assignments, questions and answers through bin/factory.
log_orch() {
  mkdir -p "$F/state"
  if ! grep -q '^t-orchestrator	' "$F/state/panes.tsv" 2> /dev/null; then
    printf 't-orchestrator\tw0:orch\n' >> "$F/state/panes.tsv"
  fi
}
log_wt() {
  local dir="$F/wt/app/$1"
  if [ ! -d "$dir/.git" ]; then
    mkdir -p "$dir"
    git init -q -b main "$dir"
    printf '%s\n' "$1" > "$dir/README"
    tgit -C "$dir" add README
    tgit -C "$dir" commit -q -m "seed $1"
    tgit -C "$dir" update-ref refs/remotes/origin/main HEAD
  fi
}
log_move() {
  local id=$1 phase=$2
  log_orch
  case $phase in
    spec) HERDR_PANE_ID=w0:orch "$F/bin/factory" assign "$id" --to t-spec --step spec > /dev/null 2>&1 || fail "$(nm "assign $id spec")" ;;
    "round 0") HERDR_PANE_ID=w0:orch "$F/bin/factory" assign "$id" --to t-reviewer --step round0 --on design > /dev/null 2>&1 || fail "$(nm "assign $id round0")" ;;
    review) HERDR_PANE_ID=w0:orch "$F/bin/factory" assign "$id" --to t-reviewer --step review --on code > /dev/null 2>&1 || fail "$(nm "assign $id review")" ;;
  esac
}
log_item() {
  local id=$1 phase=$2 feat
  feat=${3:-feat-$(printf '%s' "$id" | tr '[:upper:]' '[:lower:]')}
  log_orch; log_wt "$feat"
  HERDR_PANE_ID=w0:orch "$F/bin/factory" item add "$id" --title "Item $id" --kind feature --source test --worktree "app=wt/app/$feat" --feature "$feat" > /dev/null 2>&1 || fail "$(nm "item add $id")"
  log_move "$id" "$phase"
}
log_ask() {
  local blk=$1 item=$2 qtext=$3 def=${4:-}
  log_orch
  python3 -B -c 'import json, sys
d = {"audience": "operator", "blocking": sys.argv[1] == "true", "question": sys.argv[2]}
if sys.argv[3]: d["default"] = sys.argv[3]
print(json.dumps(d))' "$blk" "$qtext" "$def" | HERDR_PANE_ID=w0:orch "$F/bin/factory" ask ${item:+--item "$item"} --file - > /dev/null 2>&1 || fail "$(nm "ask $qtext")"
}
log_answer() {
  env -u HERDR_PANE_ID "$F/bin/factory" answer "$1" --by operator --text "$2" > /dev/null 2>&1 || fail "$(nm "answer $1")"
}
# fake_herdr_agents <name:status:pane> ...: a Herdr that lists those agents; state/panes.tsv written to match.
fake_agents() {
  FAKE="$SCRATCH/fake"; mkdir -p "$FAKE"
  local spec json="" sep=""
  : > "$F/state/panes.tsv"
  for spec in "$@"; do
    json="$json$sep{\"name\": \"${spec%%:*}\", \"pane_id\": \"${spec##*:}\", \"agent_status\": \"$(echo "$spec" | cut -d: -f2)\"}"
    sep=", "
    printf '%s\t%s\n' "${spec%%:*}" "${spec##*:}" >> "$F/state/panes.tsv"
  done
  cat > "$FAKE/herdr" <<STUB
#!/bin/sh
if [ "\$1 \$2" = "agent list" ]; then echo '{"result": {"agents": [$json]}}'; exit 0; fi
exit 1
STUB
  chmod +x "$FAKE/herdr"
}

# ================================================================ R1

c_R1_AC1() {
  begin R1.AC1; start_mock
  full_boards
  tel -- --sample
  eq "disabled --sample exits 0" "$RC" 0
  expect_gone "$(nm "no state/telemetry was made")" "$F/state/telemetry"
  eq "the mock received no request" "$(nreq "$M_DIR")" 0
  # an enabled sample and an export leave a spool, cursors and a sampler state
  sm; eq "contrast: enabled --sample exits 0" "$RC" 0
  xp; eq "contrast: enabled --once exits 0" "$RC" 0
  eq "contrast: the enabled sample appended lines" "$([ "$(nlines)" -gt 0 ] && echo yes)" yes
  local before after n
  before=$(state_listing); n=$(nreq "$M_DIR")
  tel -- --sample; eq "disabled (no endpoint): exit 0" "$RC" 0
  tel "$(ep "$M_PORT")" OTEL_SDK_DISABLED=true -- --sample; eq "disabled (OTEL_SDK_DISABLED): exit 0" "$RC" 0
  after=$(state_listing)
  eq "the listing of state/telemetry is the same" "$after" "$before"
  eq "the mock received nothing more" "$(nreq "$M_DIR")" "$n"
  end_crit
}


c_R1_AC4() {
  begin R1.AC4; start_mock
  full_boards
  tel -- --sample; eq "endpoint unset: exit 0" "$RC" 0
  tel "$(ep "$M_PORT")" OTEL_SDK_DISABLED=true -- --sample; eq "OTEL_SDK_DISABLED=true: exit 0" "$RC" 0
  expect_gone "$(nm "and nothing was written")" "$F/state/telemetry"
  end_crit
}

# ================================================================ R2

c_R2_AC1() {
  begin R2.AC1; start_mock
  log_item A spec; log_item B "round 0"
  log_ask true A "Which option?"
  mkdir -p "$LOCKS" && : > "$LOCKS/x.dirty"
  local t0 t1
  t0=$(now); sm; t1=$(now)
  eq "--sample exits 0" "$RC" 0
  has "it says how many records it wrote" "$(OUT)" "telemetry: sample taken ("
  eq "the spool holds the seven metrics of R3 that need no held lock" \
    "$(spl "print(sorted(set(r['name'] for r in kind('metric'))))")" \
    "['factory.agents', 'factory.attention.count', 'factory.disk.free_gb', 'factory.disk.min_free_gb', 'factory.items', 'factory.questions.blocking', 'factory.questions.non_blocking']"
  eq "all the metrics have one time, that of the sample" \
    "$(spl "t = set(r['time'] for r in kind('metric')); print(len(t), $t0 <= min(t) and max(t) <= $t1)")" "1 True"
  xp; eq "--once exits 0" "$RC" 0
  eq "the mock received the same seven metrics" "$(q "$M_DIR" "print(mnames())")" \
    "['factory.agents', 'factory.attention.count', 'factory.disk.free_gb', 'factory.disk.min_free_gb', 'factory.items', 'factory.questions.blocking', 'factory.questions.non_blocking']"
  end_crit
}

c_R2_AC2() {
  begin R2.AC2; start_mock
  full_boards
  sm; eq "--sample exits 0" "$RC" 0
  eq "it appended records" "$([ "$(nlines)" -gt 0 ] && echo yes)" yes
  eq "the mock received no request" "$(nreq "$M_DIR")" 0
  end_crit
}

c_R2_AC3() {
  begin R2.AC3; start_mock
  item_row A spec; blocking "- **1** (2026-12-04 09:30, A) — Which option?"
  xp
  eq "--once exits 0" "$RC" 0
  eq "--once sent no request" "$(nreq "$M_DIR")" 0
  expect_gone "$(nm "--once left no events.jsonl")" "$(spool_file)"
  expect_gone "$(nm "--once left no lifecycle.json")" "$F/state/telemetry/lifecycle.json"
  expect_gone "$(nm "--once writes no phases.jsonl")" "$(phases)"
  sm
  expect_exists "$(nm "contrast: --sample writes phases.jsonl")" "$(phases)"
  expect_exists "$(nm "contrast: --sample writes the spool")" "$(spool_file)"
  expect_exists "$(nm "contrast: --sample writes lifecycle.json")" "$F/state/telemetry/lifecycle.json"
  end_crit
}

c_R2_AC5() {
  begin R2.AC5; start_mock
  local args
  for args in "--once --sample-interval 1" "--daemon --sample-interval 0" "--daemon --sample-interval nan"; do
    # shellcheck disable=SC2086
    tel "$(ep "$M_PORT")" -- $args
    eq "$args: exit 2" "$RC" 2
    has "$args: the usage is on standard error" "$(ERR)" "--sample-interval"
  done
  eq "no daemon was started" "$(procs --daemon-loop | wc -l | tr -d ' ')" 0
  end_crit
}

# ================================================================ R3

# points <python expression of pv/pmap>: after one sample and one export of the current factory.
c_R3_AC1() {
  begin R3.AC1; start_mock
  log_item A spec; log_item B spec; log_item C "round 0"
  sm; xp
  eq "real bin/factory status --json: factory.items points are spec 2 and round_0 1" "$(q "$M_DIR" "print(pmap('factory.items', 'factory.item.phase'))")" \
    "[('round_0', 1.0), ('spec', 2.0)]"
  local n
  n=$(nreq "$M_DIR")
  stub_status waiting
  sm; xp
  unstub_status
  eq "stand-in unrecognized phase (waiting): factory.items point is other 1" \
    "$(FROM=$n q "$M_DIR" "print([(p['a']['factory.item.phase'], p['v']) for p in pv('factory.items') if p['a']['factory.item.phase'] == 'other'])")" \
    "[('other', 1.0)]"
  end_crit
}

c_R3_AC2() {
  begin R3.AC2; start_mock
  printf 't-spec\tspec\tpi\tall\t\nt-impl\timplementer\tpi\tall\t\nt-rev\treviewer\tpi\tall\t\n' > "$F/team.tsv"
  fake_agents t-spec:working:p1 t-impl:idle:p2
  sm HERDR_ENV=1 "PATH=$FAKE:$PATH"; eq "--sample exits 0" "$RC" 0
  xp
  local points n
  points="print(sorted((p['a'].get('agent.name'), p['a'].get('agent.role'), p['a'].get('agent.status'), p['v']) for p in pv('factory.agents')))"
  eq "one factory.agents point per agent with its name, role and status" "$(q "$M_DIR" "$points")" \
    "[('t-impl', 'implementer', 'idle', 1.0), ('t-rev', 'reviewer', 'not running', 1.0), ('t-spec', 'spec', 'working', 1.0)]"
  fake_agents t-spec:idle:p1 t-impl:idle:p2
  n=$(nreq "$M_DIR")
  sm HERDR_ENV=1 "PATH=$FAKE:$PATH"; eq "the second --sample exits 0" "$RC" 0
  xp
  eq "an agent that changed its status gets 0 for the one it left and 1 for the new one" "$(FROM=$n q "$M_DIR" "$points")" \
    "[('t-impl', 'implementer', 'idle', 1.0), ('t-rev', 'reviewer', 'not running', 1.0), ('t-spec', 'spec', 'idle', 1.0), ('t-spec', 'spec', 'working', 0.0)]"
  end_crit
}

c_R3_AC3() {
  begin R3.AC3; start_mock
  log_item A spec
  log_ask true A "one"; log_ask true A "two"
  log_ask false A "three" "A"
  sm; xp
  eq "two open blocking questions: the point is 2" "$(q "$M_DIR" "print([p['v'] for p in pv('factory.questions.blocking')])")" "[2.0]"
  log_answer 1 "ok"; log_answer 2 "ok"
  sm; xp
  eq "none: the next point is 0" "$(q "$M_DIR" "print([p['v'] for p in pv('factory.questions.blocking')])")" "[2.0, 0.0]"
  end_crit
}

c_R3_AC4() {
  begin R3.AC4; start_mock
  log_item A spec
  log_ask true A "one"; log_ask true A "two"
  log_ask false A "three" "A"
  sm; xp
  eq "one open non-blocking question: the point is 1" "$(q "$M_DIR" "print([p['v'] for p in pv('factory.questions.non_blocking')])")" "[1.0]"
  log_answer 3 "ok"
  sm; xp
  eq "none: the next point is 0" "$(q "$M_DIR" "print([p['v'] for p in pv('factory.questions.non_blocking')])")" "[1.0, 0.0]"
  end_crit
}

c_R3_AC7() {
  begin R3.AC7; start_mock
  local b a
  b=$(df -Pk "$F" | awk 'NR == 2 { print $4 }')
  sm; xp
  a=$(df -Pk "$F" | awk 'NR == 2 { print $4 }')
  eq "the point is within 1 GB of the free space read before and after" \
    "$(q "$M_DIR" "v = pv('factory.disk.free_gb')[0]['v']; print(len(pv('factory.disk.free_gb')), abs(v - $b * 1024 / 1e9) <= 1 and abs(v - $a * 1024 / 1e9) <= 1)")" "1 True"
  end_crit
}

c_R3_AC8() {
  begin R3.AC8; start_mock
  : > "$LOCKS/x.dirty"
  sm FACTORY_LOW_DISK_GB=100000; xp FACTORY_LOW_DISK_GB=100000
  eq "a dirty resource and a disk below its limit: 2" "$(q "$M_DIR" "print([p['v'] for p in pv('factory.attention.count')])")" "[2.0]"
  rm -f "$LOCKS/x.dirty"
  sm; xp
  eq "neither: the next point is 0" "$(q "$M_DIR" "print([p['v'] for p in pv('factory.attention.count')])")" "[2.0, 0.0]"
  end_crit
}

c_R3_AC10() {
  begin R3.AC10; start_mock
  log_item A spec; log_ask true A "one"; : > "$LOCKS/x.dirty"
  local t0 t1
  t0=$(now); sm; t1=$(now)
  eq "every point of the sample has one time, between the two readings of the clock" \
    "$(spl "t = set(r['time'] for r in kind('metric')); print(len(kind('metric')) > 3, len(t), $t0 <= min(t) and max(t) <= $t1)")" "True 1 True"
  end_crit
}

# hold <resource> <seconds before now>: a held lock in the scratch lock folder, taken that long ago.
# SINCE is the time of its owner line, as the test wrote it.
hold() {
  mkdir -p "$LOCKS/$1.lock"
  SINCE=$(python3 -B -c 'import calendar, sys, time
t = time.time() - float(sys.argv[1])
print(calendar.timegm(time.gmtime(t)))' "$2")
  printf '%s %s %s/wt/r/f cmd\n' "$$" "$(python3 -B -c 'import sys, time; print(time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(int(sys.argv[1]))))' "$SINCE")" "$F" > "$LOCKS/$1.lock/owner"
}

c_R3_AC5() {
  begin R3.AC5; start_mock
  hold x 120
  local t0 t1
  t0=$(now); sm; t1=$(now)
  eq "--sample exits 0" "$RC" 0
  xp
  eq "one factory.lock.held_seconds point, for x, held by this factory" \
    "$(q "$M_DIR" "print([(p['a']['lock.resource'], p['a']['lock.held_by']) for p in pv('factory.lock.held_seconds')])")" "[('x', 'this factory')]"
  eq "its value is the seconds since the owner line, as the clock read" \
    "$(q "$M_DIR" "v = pv('factory.lock.held_seconds')[0]['v']; print($t0 - $SINCE <= v <= $t1 - $SINCE)")" True
  end_crit
}

c_R3_AC6() {
  begin R3.AC6; start_mock
  mkdir -p "$LOCKS/x.lock"; printf 'unsigned\n' > "$LOCKS/x.lock/owner"
  log_item A spec
  sm; eq "--sample exits 0" "$RC" 0
  xp
  eq "no factory.lock.held_seconds point" "$(q "$M_DIR" "print(len(pv('factory.lock.held_seconds')))")" 0
  eq "the seven other metrics are written" "$(q "$M_DIR" "print(mnames())")" \
    "['factory.agents', 'factory.attention.count', 'factory.disk.free_gb', 'factory.disk.min_free_gb', 'factory.items', 'factory.questions.blocking', 'factory.questions.non_blocking']"
  end_crit
}

c_R3_AC9() {
  begin R3.AC9; start_mock
  log_item A spec
  log_ask true A "one"; log_ask false A "two" "A"
  hold x 30
  sm; xp
  eq "eight metrics are received" "$(q "$M_DIR" "print(len(mnames()))")" 8
  eq "each has the unit of the table of R3" "$(q "$M_DIR" "print(sorted(set((m['name'], m['unit']) for m in metrics())))")" \
    "[('factory.agents', '{agent}'), ('factory.attention.count', '{line}'), ('factory.disk.free_gb', 'GBy'), ('factory.disk.min_free_gb', 'GBy'), ('factory.items', '{item}'), ('factory.lock.held_seconds', 's'), ('factory.questions.blocking', '{question}'), ('factory.questions.non_blocking', '{question}')]"
  end_crit
}

c_R3_AC11() {
  begin R3.AC11; start_mock
  log_item A spec; hold x 30
  sm; eq "the first sample exits 0" "$RC" 0
  local n
  n=$(nlines)
  log_move A review; rm -rf "$LOCKS/x.lock"
  sm; eq "the second sample exits 0" "$RC" 0
  eq "the second sample writes factory.items spec 0, with its unit" \
    "$(SKIP=$n spl "print([(r['value'], r['unit']) for r in met('factory.items') if r['attrs'] == {'factory.item.phase': 'spec'}])")" "[(0, '{item}')]"
  eq "and factory.lock.held_seconds 0 for x, with its unit" \
    "$(SKIP=$n spl "print([(r['value'], r['unit']) for r in met('factory.lock.held_seconds') if r['attrs'].get('lock.resource') == 'x'])")" "[(0.0, 's')]"
  n=$(nlines)
  sm; eq "the third sample exits 0" "$RC" 0
  eq "the third sample writes neither" \
    "$(SKIP=$n spl "print([r['attrs'] for r in S if r['kind'] == 'metric' and r['name'] in ('factory.lock.held_seconds', 'factory.items') and r['value'] == 0])")" "[]"
  eq "contrast: it writes the point of the phase the item is in" "$(SKIP=$n spl "print(len(met('factory.items')))")" 1
  end_crit
}

c_R3_AC12() {
  begin R3.AC12; start_mock
  local n limits
  limits="print([(p['v'], p['u']) for p in pv('factory.disk.min_free_gb')])"
  sm FACTORY_LOW_DISK_GB=35; eq "--sample exits 0" "$RC" 0
  xp
  eq "FACTORY_LOW_DISK_GB=35: one point 35, in GBy" "$(q "$M_DIR" "$limits")" "[(35.0, 'GBy')]"
  n=$(nreq "$M_DIR"); sm; xp
  eq "unset: 20" "$(FROM=$n q "$M_DIR" "$limits")" "[(20.0, 'GBy')]"
  n=$(nreq "$M_DIR"); sm FACTORY_LOW_DISK_GB=; xp
  eq "empty: 20" "$(FROM=$n q "$M_DIR" "$limits")" "[(20.0, 'GBy')]"
  end_crit
}

# ================================================================ R4

c_R4_AC1() {
  begin R4.AC1; start_mock
  item_row A "spec (requirements)"
  local n
  n=$(nlines); sm; eq "the first sample exits 0" "$RC" 0
  eq "item A in spec: no item.phase line" "$(phase_spans "$n")" 0
  local first second
  first=$(phl "print(len(of('A')))")
  brep "$(STATUS_MD)" "| spec (requirements) |" "| round 0 (design) |"
  n=$(nlines); sm
  eq "the Phase cell changed: exactly one item.phase line" "$(phase_spans "$n")" 1
  second=$(phl "print(len(of('A')), of('A')[-1]['to'])")
  eq "the sample that found the change appended one line of A to phases.jsonl" "$second" "$((first + 1)) round_0"
  n=$(nlines); sm
  eq "nothing changed: none" "$(phase_spans "$n")" 0
  eq "and no further line of A" "$(phl "print(len(of('A')))")" "$((first + 1))"
  end_crit
}

c_R4_AC2() {
  begin R4.AC2; start_mock
  item_row A "spec (requirements)"
  sm
  brep "$(STATUS_MD)" "| spec (requirements) |" "| round 0 (design) |"; sm
  brep "$(STATUS_MD)" "| round 0 (design) |" "| implementation |"; sm
  xp
  eq "the first span has factory.item.phase spec, the next round_0" "$(q "$M_DIR" "print([A(s)['factory.item.phase'] for s in sp('item.phase')])")" "['spec', 'round_0']"
  end_crit
}

c_R4_AC9() {
  begin R4.AC9; start_mock
  item_row A "spec (requirements)"
  sm
  brep "$(STATUS_MD)" "| spec (requirements) |" "| round 0 (design) |"; sm
  xp
  eq "one item.phase span is received" "$(q "$M_DIR" "print(len(sp('item.phase')))")" 1
  eq "it has the attribute factory.item.id, the item of the board" "$(q "$M_DIR" "print([A(s).get('factory.item.id') for s in sp('item.phase')])")" "['A']"
  eq "its trace is the trace of item A" "$(q "$M_DIR" "print([s['traceId'] for s in sp('item.phase')])")" "['$(item_trace A)']"
  end_crit
}

c_R4_AC3() {
  begin R4.AC3; start_mock
  item_row A "spec (requirements)"
  sm
  brep "$(STATUS_MD)" "| spec (requirements) |" "| round 0 (design) |"; sm
  xp
  eq "the first span has factory.item.next_phase round_0" "$(q "$M_DIR" "print([A(s)['factory.item.next_phase'] for s in sp('item.phase')])")" "['round_0']"
  end_crit
}

c_R4_AC4() {
  begin R4.AC4; start_mock
  item_row A spec
  local a0 a1 b0 b1
  a0=$(now); sm; a1=$(now)
  brep "$(STATUS_MD)" "| spec |" "| review |"
  b0=$(now); sm; b1=$(now)
  xp
  eq "the span starts at the first sample and ends at the sample that found the change" \
    "$(q "$M_DIR" "s = sp('item.phase')[0]; print(len(sp('item.phase')), $a0 <= int(s['startTimeUnixNano']) / 1e9 <= $a1, $b0 <= int(s['endTimeUnixNano']) / 1e9 <= $b1)")" "1 True True"
  local lines
  lines=$(phl "print([round(x['time'] * 1e6) for x in of('A')])")
  eq "start and end are the times of the two lines of A in phases.jsonl" \
    "$(q "$M_DIR" "s = sp('item.phase')[0]; print([(int(s[k]) + 500) // 1000 for k in ('startTimeUnixNano', 'endTimeUnixNano')])")" "$lines"
  # a line in the future stands for a wall clock that was set back
  local future
  future=$(python3 -B -c 'import time; print(round(time.time() + 60, 6))')
  item_row B review
  log_line "$future" B null spec
  local n
  n=$(nlines); sm
  eq "a last line in the future: the new line and the end of the span take its time" \
    "$(phl "print([x['time'] for x in of('B')])") $(SKIP=$n spl "print([(r['item'], r['start'], r['end']) for r in kind('span') if r['name'] == 'item.phase'])")" \
    "[$future, $future] [('B', $future, $future)]"
  end_crit
}

c_R4_AC5() {
  begin R4.AC5; start_mock
  item_row A spec
  sm
  brep "$(STATUS_MD)" "| spec |" "| review |"; sm
  xp
  eq "the span has the traceId of item A" "$(q "$M_DIR" "print([s['traceId'] for s in sp('item.phase')])")" "['$(item_trace A)']"
  end_crit
}

c_R4_AC6() {
  begin R4.AC6; start_mock
  item_row A "spec (requirements)"
  sm
  brep "$(STATUS_MD)" "| spec (requirements) |" "| round 0 (design) |"; sm
  brep "$(STATUS_MD)" "| round 0 (design) |" "| implementation |"; sm
  xp
  eq "the spec span has entry_seen false, the round_0 span true" \
    "$(q "$M_DIR" "print([(A(s)['factory.item.phase'], A(s)['factory.item.phase.entry_seen']) for s in sp('item.phase')])")" "[('spec', False), ('round_0', True)]"
  end_crit
}

c_R4_AC7() {
  begin R4.AC7; start_mock
  item_row A "spec (requirements)"
  sm
  brep "$(STATUS_MD)" "| spec (requirements) |" "| round 0 (design) |"; sm
  brep "$(STATUS_MD)" "| round 0 (design) |" "| implementation |"; sm
  tel "$(ep "$M_PORT")" -- --final; eq "--final exits 0" "$RC" 0
  eq "two item.phase spans and one factory.item span of A, the parent of both" \
    "$(q "$M_DIR" "
roots = [s for s in sp('factory.item') if A(s).get('factory.item.id') == 'A']
print(len(sp('item.phase')), len(roots), [s.get('parentSpanId') for s in sp('item.phase')] == [s['spanId'] for s in roots] * 2)")" \
    "2 1 True"
  end_crit
}

c_R4_AC8() {
  begin R4.AC8; start_mock
  item_row A spec
  sm; eq "the first sample exits 0" "$RC" 0
  printf 'not json' > "$F/state/telemetry/lifecycle.json"
  local n
  n=$(nlines); sm
  eq "a reset sampler state: --sample exits 0" "$RC" 0
  eq "it was set aside" "$(cat "$F/state/telemetry/lifecycle.json.bad")" "not json"
  eq "no item.phase record" "$(phase_spans "$n")" 0
  eq "and still one line of A" "$(phl "print(len(of('A')))")" 1
  brep "$(STATUS_MD)" "| spec |" "| implementation |"
  n=$(nlines); sm
  eq "the cell changed: one item.phase record, for spec, with its entry not seen" \
    "$(SKIP=$n spl "print([(r['attrs']['factory.item.phase'], r['attrs']['factory.item.phase.entry_seen']) for r in kind('span') if r['name'] == 'item.phase'])")" \
    "[('spec', False)]"
  eq "its start is the time of the first line" \
    "$(SKIP=$n spl "print([r['start'] for r in kind('span') if r['name'] == 'item.phase'])")" "$(phl "print([of('A')[0]['time']])")"
  end_crit
}

# ================================================================ R5

# added <n> <event>: how many records with that event.name the spool got after its line n.
added() { SKIP=$1 spl "print(len(ev('$2')))"; }
# capture_check <event> <attribute> <marker>: the records of the current spool are exported twice, in
# metadata capture and in full capture. In metadata no received text holds the marker and the log
# was received (so the check is not vacuous); in full the attribute holds it.
capture_check() {
  local first=$M_DIR
  xp; eq "the export in metadata capture exits 0" "$RC" 0
  eq "in metadata capture the log was received" "$(q "$first" "print(len(ev('$1')) >= 1)")" True
  eq "in metadata capture no received text holds the marker" "$(q "$first" "print('$3' in T)")" False
  rm -f "$F/state/telemetry/cursors.json"
  start_mock
  xp FACTORY_OTEL_CAPTURE=full; eq "the export in full capture exits 0" "$RC" 0
  eq "in full capture $2 holds the marker" "$(q "$M_DIR" "print(any('$3' in str(A(l).get('$2')) for l in ev('$1')))")" True
}
EAST() { printf 'TZ=XYZ-2'; }   # a zone two hours east of UTC
# stamp <YYYY-MM-DD HH:MM>: those local-zone-free seconds since the epoch, as calendar.timegm reads them.
stamp() { python3 -B -c 'import calendar, sys, time
print(calendar.timegm(time.strptime(sys.argv[1], "%Y-%m-%d %H:%M")))' "$1"; }

c_R5_AC1() {
  begin R5.AC1; start_mock
  blocking "- **1** (2026-12-04 09:30, A) — one?"; nonblocking "- **2** (2026-12-04 09:40, A) — two. Decided by default: A"
  local n
  n=$(nlines); sm; eq "two operator.question lines after one sample" "$(added "$n" operator.question)" 2
  n=$(nlines); sm; eq "none after a second sample" "$(added "$n" operator.question)" 0
  end_crit
}

c_R5_AC2() {
  begin R5.AC2; start_mock
  blocking "- **1** (2026-12-04 09:30, A) — one?"; nonblocking "- **2** (2026-12-04 09:40, A) — two. Decided by default: A"
  sm; xp
  eq "the logs carry their numbers, and true and false" \
    "$(q "$M_DIR" "print(sorted((A(l)['operator.question.number'], A(l)['operator.question.blocking']) for l in ev('operator.question')))")" "[('1', True), ('2', False)]"
  end_crit
}

c_R5_AC3() {
  begin R5.AC3; start_mock
  blocking "- **1** (2026-12-04 09:30, A) — one?"; nonblocking "- **2** (2026-12-04 09:40, A) — two. Decided by default: A"
  sm; xp
  eq "by_default is false for the blocking line and true for the default one" \
    "$(q "$M_DIR" "print(sorted((A(l)['operator.question.number'], A(l)['operator.question.by_default']) for l in ev('operator.question')))")" "[('1', False), ('2', True)]"
  end_crit
}

c_R5_AC4() {
  begin R5.AC4; start_mock
  blocking "- **1** (2026-12-04 09:30, A) — one?"; blocking "- **7** — text"
  local t0 t1
  t0=$(now); sm "$(EAST)"; t1=$(now)
  xp
  eq "the question asked 2026-12-04 09:30 has the time of that local time" \
    "$(q "$M_DIR" "l = [l for l in ev('operator.question') if A(l)['operator.question.number'] == '1'][0]; print(int(l['timeUnixNano']) == ($(stamp "2026-12-04 09:30") - 7200) * 10**9)")" True
  eq "the line with no asked time has the time of the sample" \
    "$(q "$M_DIR" "l = [l for l in ev('operator.question') if A(l)['operator.question.number'] == '7'][0]; print($t0 <= int(l['timeUnixNano']) / 1e9 <= $t1)")" True
  end_crit
}

c_R5_AC5() {
  begin R5.AC5; start_mock
  item_row A spec
  blocking "- **1** (2026-12-04 09:30, A) — of A"; blocking "- **2** (2026-12-04 09:31, all) — of all"
  sm; xp
  eq "the question of item A has the traceId of item A" "$(q "$M_DIR" "print([l['traceId'] for l in ev('operator.question') if A(l)['operator.question.number'] == '1'])")" "['$(item_trace A)']"
  eq "the question of all has the traceId of the round" "$(q "$M_DIR" "print([l['traceId'] for l in ev('operator.question') if A(l)['operator.question.number'] == '2'])")" "['$(round_trace)']"
  end_crit
}

c_R5_AC6() {
  begin R5.AC6; start_mock
  blocking "- **1** (2026-12-04 09:30, A) — should we do QMARK-$$-5f3a?"
  sm
  capture_check operator.question operator.question.text "QMARK-$$-5f3a"
  end_crit
}

c_R5_AC7() {
  begin R5.AC7; start_mock
  decision "- 2026-12-04 10:15 — question 3 (asked 2026-12-04 09:30): A (as recommended)"
  decision "- 2026-12-04 10:20 — decided without question number"
  local n
  n=$(nlines); sm; eq "two operator.decision lines after one sample" "$(added "$n" operator.decision)" 2
  n=$(nlines); sm; eq "none after a second sample" "$(added "$n" operator.decision)" 0
  xp
  eq "the first has operator.question.number 3, the second none" \
    "$(q "$M_DIR" "print(sorted((l['body']['stringValue'], A(l).get('operator.question.number')) for l in ev('operator.decision')))")" "[('decision', None), ('decision of question 3', '3')]"
  end_crit
}

c_R5_AC8() {
  begin R5.AC8; start_mock
  decision "- 2026-12-04 10:15 — question 3 (asked 2026-12-04 09:30): A (as recommended)"
  decision "- 2026-12-04 10:20 — question 5: B"
  decision "- 2026-13-40 10:00 — question 4 (asked 2026-12-04 09:30): B"
  sm; xp
  eq "the first line has wait_seconds 2700, the others have none" \
    "$(q "$M_DIR" "print(sorted((l['body']['stringValue'], str(A(l).get('wait_seconds'))) for l in ev('operator.decision')))")" \
    "[('decision of question 3', \"{'intValue': '2700'}\"), ('decision of question 4', 'None'), ('decision of question 5', 'None')]"
  # a question that a sample recorded gives its asked time to a decision line without one
  blocking "- **8** (2026-12-04 09:00, A) — eight?"
  sm
  decision "- 2026-12-04 09:20 — question 8: B"
  decision "- 2026-12-04 09:25 — question 9: C"
  start_mock
  sm; xp
  eq "a decision without (asked …) of a recorded question waited 1200 seconds" \
    "$(q "$M_DIR" "print([A(l).get('wait_seconds') for l in ev('operator.decision') if A(l).get('operator.question.number') == '8'])")" \
    "[{'intValue': '1200'}]"
  eq "one of a question that no sample recorded has no wait_seconds" \
    "$(q "$M_DIR" "print([A(l).get('wait_seconds') for l in ev('operator.decision') if A(l).get('operator.question.number') == '9'])")" "[None]"
  end_crit
}

c_R5_AC9() {
  begin R5.AC9; start_mock
  decision "- 2026-12-04 10:15 — question 3 (asked 2026-12-04 09:30): A (as recommended)"
  decision "- 2026-12-04 10:16 — question 5 (asked 2026-12-04 09:30): B (changed)"
  decision "- 2026-12-04 10:17 — question 6 (asked 2026-12-04 09:30): C"
  sm; xp
  eq "outcomes: as recommended, changed, none" \
    "$(q "$M_DIR" "print(sorted((l['body']['stringValue'], A(l).get('operator.decision.outcome')) for l in ev('operator.decision')))")" \
    "[('decision of question 3', 'as recommended'), ('decision of question 5', 'changed'), ('decision of question 6', None)]"
  end_crit
}

c_R5_AC10() {
  begin R5.AC10; start_mock
  decision "- 2026-12-04 10:15 — question 3 (asked 2026-12-04 09:30): A (as recommended)"
  sm "$(EAST)"; xp
  eq "the log has the time of the decided time, local" "$(q "$M_DIR" "print(int(ev('operator.decision')[0]['timeUnixNano']) == ($(stamp "2026-12-04 10:15") - 7200) * 10**9)")" True
  end_crit
}

c_R5_AC11() {
  begin R5.AC11; start_mock
  item_row A spec
  blocking "- **3** (2026-12-04 09:30, A) — a question"
  sm
  brm "$(STATUS_MD)" "- **3** (2026-12-04 09:30, A) — a question"
  decision "- 2026-12-04 10:15 — question 3 (asked 2026-12-04 09:30): A (as recommended)"
  decision "- 2026-12-04 10:16 — question 9 (asked 2026-12-04 09:30): B"
  sm; xp
  eq "the decision of question 3 has the traceId of item A" "$(q "$M_DIR" "print([l['traceId'] for l in ev('operator.decision') if A(l)['operator.question.number'] == '3'])")" "['$(item_trace A)']"
  eq "the decision of question 9, never asked, has the traceId of the round" "$(q "$M_DIR" "print([l['traceId'] for l in ev('operator.decision') if A(l)['operator.question.number'] == '9'])")" "['$(round_trace)']"
  end_crit
}

c_R5_AC12() {
  begin R5.AC12; start_mock
  decision "- 2026-12-04 10:15 — question 3 (asked 2026-12-04 09:30): DMARK-$$-7c1e (as recommended)"
  sm
  capture_check operator.decision operator.decision.text "DMARK-$$-7c1e"
  end_crit
}

# the decision line of R5.AC7, of a question that has no question line on the board
ANSWERED="- 2026-12-04 10:15 — question 3 (asked 2026-12-04 09:30): A (as recommended)"

c_R5_AC13() {
  begin R5.AC13; start_mock
  decision "$ANSWERED"
  local n
  n=$(nlines); sm
  eq "a first sample: one operator.question and one operator.decision" "$(added "$n" operator.question) $(added "$n" operator.decision)" "1 1"
  eq "the question log has the number 3" "$(SKIP=$n spl "print([r['attrs']['operator.question.number'] for r in ev('operator.question')])")" "['3']"
  blocking "- **3** (2026-12-04 09:30, A) — which one?"
  n=$(nlines); sm
  eq "the question line that appears afterwards gives no other operator.question" "$(added "$n" operator.question)" 0
  end_crit
}

c_R5_AC14() {
  begin R5.AC14; start_mock
  decision "$ANSWERED"
  decision "- 2026-12-04 10:40 — question 6: B"
  sm "$(EAST)"; xp
  eq "the question log has the asked time of the decision line, local" \
    "$(q "$M_DIR" "print([int(l['timeUnixNano']) == ($(stamp "2026-12-04 09:30") - 7200) * 10**9 for l in ev('operator.question') if A(l)['operator.question.number'] == '3'])")" "[True]"
  eq "without an asked time it has the decided time" \
    "$(q "$M_DIR" "print([int(l['timeUnixNano']) == ($(stamp "2026-12-04 10:40") - 7200) * 10**9 for l in ev('operator.question') if A(l)['operator.question.number'] == '6'])")" "[True]"
  end_crit
}

c_R5_AC15() {
  begin R5.AC15; start_mock
  decision "$ANSWERED"
  blocking "- **1** (2026-12-04 09:30, A) — one?"
  sm; xp
  eq "the question found in a decision has neither blocking nor by_default" \
    "$(q "$M_DIR" "print([sorted(k for k in A(l) if k.startswith('operator.question.')) for l in ev('operator.question') if A(l)['operator.question.number'] == '3'])")" \
    "[['operator.question.number']]"
  eq "contrast: the log of a Blocking line has both" \
    "$(q "$M_DIR" "print([(A(l).get('operator.question.blocking'), A(l).get('operator.question.by_default')) for l in ev('operator.question') if A(l)['operator.question.number'] == '1'])")" \
    "[(True, False)]"
  end_crit
}

# ================================================================ R6

# state_to <item> <id> <old state> <new state>: the State cell of the finding row of that id.
state_to() {
  python3 -B -c '
import sys
path, ident, old, new = sys.argv[1:5]
lines = open(path, encoding="utf-8").read().split("\n")
hits = [i for i, l in enumerate(lines) if l.startswith("| %s |" % ident) and l.endswith("| %s |" % old)]
if len(hits) != 1:
    sys.exit("no row %s in state %s" % (ident, old))
lines[hits[0]] = lines[hits[0]][:-len("| %s |" % old)] + "| %s |" % new
open(path, "w", encoding="utf-8").write("\n".join(lines))' "$F/board/$1-feat-$1.md" "$2" "$3" "$4"
}
# finding_logs <first line to count after>: (name without "review.finding.", id) of the finding records.
finding_logs() {
  SKIP=$1 spl "print([(r['attrs']['event.name'][len('review.finding.'):], r['attrs']['review.finding.id']) for r in S if r.get('attrs', {}).get('event.name', '').startswith('review.finding')])"
}

c_R6_AC1() {
  begin R6.AC1; start_mock
  item_row A spec; item_board A
  finding A 0.1 major "first" wf-spec open; finding A 0.2 minor "second" wf-spec open
  local n
  n=$(nlines); sm
  eq "two open findings give two review.finding.opened logs" "$(finding_logs "$n")" "[('opened', '0.1'), ('opened', '0.2')]"
  xp
  eq "they have the traceId of item A" "$(q "$M_DIR" "print(len(ev('review.finding.opened')), sorted(set(l['traceId'] for l in ev('review.finding.opened'))))")" "2 ['$(item_trace A)']"
  n=$(nlines); sm; eq "none after a second sample" "$(finding_logs "$n")" "[]"
  end_crit
}

FOUR="[A(l).get('review.finding.' + k) for k in ('id', 'severity', 'owner', 'state')]"

c_R6_AC2() {
  begin R6.AC2; start_mock
  item_row A spec; item_board A
  finding A 1.2 major "the what" wf-impl open
  sm
  state_to A 1.2 open "closed @ abc1234"
  sm; xp
  eq "the opening log has 1.2, major, wf-impl and open" \
    "$(q "$M_DIR" "print([$FOUR for l in ev('review.finding.opened')])")" "[['1.2', 'major', 'wf-impl', 'open']]"
  eq "the closing log has the four attributes, with state closed" \
    "$(q "$M_DIR" "print([$FOUR for l in ev('review.finding.closed')])")" "[['1.2', 'major', 'wf-impl', 'closed']]"
  end_crit
}

c_R6_AC3() {
  begin R6.AC3; start_mock
  item_row A spec; item_board A
  finding A 0.1 major "first" wf-spec open; finding A 0.2 minor "second" wf-spec open
  sm
  state_to A 0.1 open "closed @ abc1234"
  local n
  n=$(nlines); sm
  eq "one review.finding.closed log for 0.1 and none for 0.2" "$(finding_logs "$n")" "[('closed', '0.1')]"
  finding A 0.3 minor "third" wf-spec "left: out of scope"
  n=$(nlines); sm
  eq "a row first seen as left gives one review.finding.opened and one review.finding.closed log" \
    "$(finding_logs "$n")" "[('opened', '0.3'), ('closed', '0.3')]"
  end_crit
}

c_R6_AC4() {
  begin R6.AC4; start_mock
  item_row A spec; item_board A
  finding A 1.1 major "a major" wf-spec open
  sm
  state_to A 1.1 open "closed @ abc1234"
  sm
  finding A 1.2 minor "a minor" wf-spec open
  sm; xp
  eq "the opening log of the open major is WARN, its closing log INFO" \
    "$(q "$M_DIR" "print([(A(l)['review.finding.id'], l['severityText']) for l in ev('review.finding.opened') + ev('review.finding.closed') if A(l)['review.finding.id'] == '1.1'])")" \
    "[('1.1', 'WARN'), ('1.1', 'INFO')]"
  eq "the opening log of an open minor is INFO" \
    "$(q "$M_DIR" "print([l['severityText'] for l in ev('review.finding.opened') if A(l)['review.finding.id'] == '1.2'])")" "['INFO']"
  end_crit
}

c_R6_AC5() {
  begin R6.AC5; start_mock
  item_row A spec; item_board A
  finding A 0.1 major "the what FMARK-$$-2b9d" wf-spec open
  sm
  state_to A 0.1 open "closed @ abc1234"
  sm
  capture_check review.finding.opened review.finding.text "FMARK-$$-2b9d"
  eq "in full capture the closing log has review.finding.text too" \
    "$(q "$M_DIR" "print([('FMARK-$$-2b9d' in A(l).get('review.finding.text', '')) for l in ev('review.finding.closed')])")" "[True]"
  end_crit
}

# timed_finding: finding 0.1 of item A opened by one sample and closed by the next, with the clock
# read around each (T0..T1 and T2..T3); then a row first seen as left. bin/factory status takes a
# second in the first sample, so the two samples are at least a second apart.
timed_finding() {
  item_row A spec; item_board A
  finding A 0.1 major "first" wf-spec open
  stub_status slow
  T0=$(now); sm; T1=$(now)
  unstub_status
  state_to A 0.1 open "closed @ abc1234"
  T2=$(now); sm; T3=$(now)
  finding A 0.2 minor "second" wf-spec "left: out of scope"
  sm
}
BY_ID='def one(name, ident): return [l for l in ev("review.finding." + name) if A(l)["review.finding.id"] == ident][0]'

c_R6_AC6() {
  begin R6.AC6; start_mock
  timed_finding
  xp
  eq "each log of 0.1 has the time of the sample that wrote it" \
    "$(q "$M_DIR" "$BY_ID
print($T0 <= int(one('opened', '0.1')['timeUnixNano']) / 1e9 <= $T1, $T2 <= int(one('closed', '0.1')['timeUnixNano']) / 1e9 <= $T3)")" "True True"
  end_crit
}

c_R6_AC7() {
  begin R6.AC7; start_mock
  timed_finding
  xp
  eq "the closing log of 0.1 has the whole seconds from its opening log" \
    "$(q "$M_DIR" "$BY_ID
opened, closed = (int(one(n, '0.1')['timeUnixNano']) for n in ('opened', 'closed'))
seconds = int(A(one('closed', '0.1'))['review.finding.resolution_seconds']['intValue'])
print(seconds == (closed - opened) // 10**9, seconds >= 1)")" "True True"
  eq "the row first seen as left has a closing log without it" \
    "$(q "$M_DIR" "$BY_ID
print('review.finding.resolution_seconds' in A(one('closed', '0.2')))")" False
  end_crit
}

c_R6_AC8() {
  begin R6.AC8; start_mock
  item_row A spec; item_board A
  finding A 0.1 major "first" wf-spec open; finding A 1.2 minor "second" wf-spec open; finding A x1 nit "third" wf-spec open
  sm
  state_to A 0.1 open "closed @ abc1234"; state_to A 1.2 open "closed @ abc1234"; state_to A x1 open "closed @ abc1234"
  sm; xp
  eq "review.round is 0 for 0.1, 1 for 1.2 and absent for x1, on each log" \
    "$(q "$M_DIR" "print(sorted((A(l)['review.finding.id'], l['body']['stringValue'].split()[-1], str(A(l).get('review.round'))) for l in logs() if A(l).get('event.name', '').startswith('review.finding')))")" \
    "[('0.1', 'closed', \"{'intValue': '0'}\"), ('0.1', 'opened', \"{'intValue': '0'}\"), ('1.2', 'closed', \"{'intValue': '1'}\"), ('1.2', 'opened', \"{'intValue': '1'}\"), ('x1', 'closed', 'None'), ('x1', 'opened', 'None')]"
  end_crit
}

c_R6_AC9() {
  begin R6.AC9; start_mock
  item_row A spec; item_board A
  finding A 0.1 major "first" wf-spec open
  sm
  state_to A 0.1 open "closed @ abc1234"
  sm
  state_to A 0.1 "closed @ abc1234" "left: duplicate"
  local n
  n=$(nlines); sm; eq "from closed to left: no finding log" "$(finding_logs "$n")" "[]"
  state_to A 0.1 "left: duplicate" open
  n=$(nlines); sm; eq "back to open: one review.finding.opened" "$(finding_logs "$n")" "[('opened', '0.1')]"
  end_crit
}

# ================================================================ R7

c_R7_AC1() {
  begin R7.AC1; start_mock
  signal "- 2026-12-04 11:00 · wf-spec · one · board/D"; signal "- 2026-12-04 11:05 · wf-reviewer · two · board/A"
  local n
  n=$(nlines); sm; eq "two retro.signal lines after one sample" "$(added "$n" retro.signal)" 2
  xp
  eq "they have the traceId of the round" "$(q "$M_DIR" "print(sorted(set(l['traceId'] for l in ev('retro.signal'))))")" "['$(round_trace)']"
  n=$(nlines); sm; eq "none after a second sample" "$(added "$n" retro.signal)" 0
  end_crit
}

c_R7_AC2() {
  begin R7.AC2; start_mock
  signal "- 2026-12-04 11:00 · wf-spec · proof ran twice · board/D"
  sm; xp
  eq "retro.who is wf-spec and retro.source board/D" "$(q "$M_DIR" "l = ev('retro.signal')[0]; print(A(l)['retro.who'], A(l)['retro.source'])")" "wf-spec board/D"
  end_crit
}

c_R7_AC3() {
  begin R7.AC3; start_mock
  signal "- 2026-12-04 11:00 · wf-spec · proof ran twice · board/D"
  sm "$(EAST)"; xp
  eq "the log has the time of its line, local" "$(q "$M_DIR" "print(int(ev('retro.signal')[0]['timeUnixNano']) == ($(stamp "2026-12-04 11:00") - 7200) * 10**9)")" True
  end_crit
}

c_R7_AC4() {
  begin R7.AC4; start_mock
  signal "- 2026-12-04 11:00 · wf-spec · SMARK-$$-8e41 here · board/D"
  sm
  capture_check retro.signal retro.fact "SMARK-$$-8e41"
  end_crit
}

# ================================================================ R8

c_R8_AC1() {
  begin R8.AC1; start_mock
  : > "$LOCKS/x.dirty"
  local n
  n=$(nlines); sm; eq "one factory.attention line after a sample with a dirty resource" "$(added "$n" factory.attention)" 1
  xp
  eq "it has severityText WARN and the traceId of the round" "$(q "$M_DIR" "print([(l['severityText'], l['traceId']) for l in ev('factory.attention')])")" "[('WARN', '$(round_trace)')]"
  end_crit
}

c_R8_AC2() {
  begin R8.AC2; start_mock
  : > "$LOCKS/x.dirty"
  local n
  sm
  n=$(nlines); sm; eq "the resource still dirty: no new log" "$(added "$n" factory.attention)" 0
  rm -f "$LOCKS/x.dirty"
  n=$(nlines); sm; eq "the resource cleared: no log" "$(added "$n" factory.attention)" 0
  : > "$LOCKS/x.dirty"
  n=$(nlines); sm; eq "the resource dirty again: one log" "$(added "$n" factory.attention)" 1
  end_crit
}

c_R8_AC3() {
  begin R8.AC3; start_mock
  : > "$LOCKS/rmark$$.dirty"
  sm
  capture_check factory.attention factory.attention.text "rmark$$"
  end_crit
}

# ================================================================ R2 (failing answers), R9

# The three failing answers of bin/factory status are run once per run of this file, in the scratch
# factory of the first criterion that needs them, and read by R2.AC6 and R2.AC8: the third one
# takes the 60 seconds of NFR7. What each left is kept in these variables.
FR_DONE=""; FR_RC1=""; FR_RC2=""; FR_RC3=""; FR_ERR1=""; FR_ERR2=""; FR_ERR3=""
FR_SPOOL=""; FR_ELAPSED=""; FR_ALIVE=""
run_failing() {
  if [ -n "$FR_DONE" ]; then return; fi
  FR_DONE=1
  start_mock
  item_row A spec
  stub_status exit1; sm; FR_RC1=$RC; FR_ERR1=$(ERR)
  stub_status notjson; sm; FR_RC2=$RC; FR_ERR2=$(ERR)
  stub_status hang
  local t0 t1 pid
  t0=$(now); sm; t1=$(now)
  FR_RC3=$RC; FR_ERR3=$(ERR)
  FR_ELAPSED=$(python3 -B -c 'import sys; print(float(sys.argv[2]) - float(sys.argv[1]))' "$t0" "$t1")
  pid=$(cat "$SCRATCH/status.pid" 2> /dev/null)
  if [ -n "$pid" ] && kill -0 "$pid" 2> /dev/null; then FR_ALIVE=running; kill -KILL "$pid" 2> /dev/null; else FR_ALIVE=gone; fi
  FR_SPOOL=$(spl "print(len(kind('metric')), len(ev('factory.attention')))")
}

c_R2_AC6() {
  begin R2.AC6
  run_failing
  eq "after the three failing answers the spool has no metric and no factory.attention line" "$FR_SPOOL" "0 0"
  eq "the stand-in that sleeps took at least 60 seconds to be given up" "$(python3 -B -c "print($FR_ELAPSED >= 60)")" True
  eq "and at most 75 seconds" "$(python3 -B -c "print($FR_ELAPSED <= 75)")" True
  eq "the stand-in that sleeps is no longer running when --sample returned" "$FR_ALIVE" gone
  unstub_status; : > "$LOCKS/x.dirty"
  sm
  eq "contrast: the real bin/factory status writes metric lines" "$([ "$(spl "print(len(kind('metric')))")" -gt 0 ] && echo yes)" yes
  eq "contrast: and a factory.attention line" "$(spl "print(len(ev('factory.attention')))")" 1
  end_crit
}

c_R2_AC7() {
  begin R2.AC7; start_mock
  item_row A spec; item_board A
  finding A 0.1 major "first" wf-spec open
  blocking "- **1** (2026-12-04 09:30, A) — one?"
  decision "- 2026-12-04 10:15 — question 1 (asked 2026-12-04 09:30): A (as recommended)"
  signal "- 2026-12-04 11:00 · wf-spec · proof ran twice · board/D"
  stub_status exit1
  sm
  eq "--sample exits 1" "$RC" 1
  eq "it appended one operator.question, one operator.decision, one review.finding.opened and one retro.signal" \
    "$(spl "print([len(ev(n)) for n in ('operator.question', 'operator.decision', 'review.finding.opened', 'retro.signal')])")" "[1, 1, 1, 1]"
  eq "the failing answer still gives one review.finding.opened log" "$(spl "print(len(ev('review.finding.opened')))")" 1
  eq "and no metric" "$(spl "print(len(kind('metric')))")" 0
  end_crit
}

c_R2_AC8() {
  begin R2.AC8
  run_failing
  eq "the first run exits 1" "$FR_RC1" 1
  eq "the second run exits 1" "$FR_RC2" 1
  eq "the third run exits 1" "$FR_RC3" 1
  local n e
  for n in 1 2 3; do
    case $n in 1) e=$FR_ERR1 ;; 2) e=$FR_ERR2 ;; *) e=$FR_ERR3 ;; esac
    eq "run $n: one line on standard error" "$(printf '%s\n' "$e" | wc -l | tr -d ' ')" 1
    has "run $n: the line names bin/factory status" "$e" "bin/factory status"
    lacks "run $n: no traceback" "$e" "Traceback"
  done
  end_crit
}

boards_for_r9() {
  item_row A spec; item_board A
  blocking "- **1** (2026-12-04 09:30, A) — one?"; nonblocking "- **2** (2026-12-04 09:40, A) — two. Decided by default: A"
  decision "- 2026-12-04 10:15 — question 1 (asked 2026-12-04 09:30): A (as recommended)"
  decision "- 2026-12-04 10:16 — question 2 (asked 2026-12-04 09:30): B (changed)"
  finding A 0.1 major "first" wf-spec open; finding A 0.2 minor "second" wf-spec open; finding A 0.3 nit "third" wf-spec open
  signal "- 2026-12-04 11:00 · wf-spec · one · board/D"; signal "- 2026-12-04 11:05 · wf-reviewer · two · board/A"
}
kinds_counts() {    # <first line to count after>: questions, decisions, findings, signals
  SKIP=$1 spl "print([len(ev(n)) for n in ('operator.question', 'operator.decision', 'review.finding.opened', 'retro.signal')])"
}

c_R9_AC1() {
  begin R9.AC1; start_mock
  full_boards
  sm
  local n
  n=$(nlines); sm
  eq "the second sample exits 0" "$RC" 0
  eq "the lines the second sample appended are all metrics" "$(SKIP=$n spl "print(sorted(set(r['kind'] for r in S)), len(S) > 0)")" "['metric'] True"
  end_crit
}

c_R9_AC2() {
  begin R9.AC2; start_mock
  boards_for_r9
  sm
  eq "two questions, two decisions, three findings and two signals" "$(kinds_counts 0)" "[2, 2, 3, 2]"
  end_crit
}

c_R9_AC3() {
  begin R9.AC3; start_mock
  boards_for_r9
  mkdir -p "$F/state/telemetry"; printf 'not json' > "$F/state/telemetry/lifecycle.json"
  sm
  eq "--sample exits 0" "$RC" 0
  eq "lifecycle.json.bad holds the file that was there" "$(cat "$F/state/telemetry/lifecycle.json.bad")" "not json"
  eq "the records of R9.AC2 are written" "$(kinds_counts 0)" "[2, 2, 3, 2]"
  eq "a valid lifecycle.json is left" "$(json_of "$F/state/telemetry/lifecycle.json" "d['version']")" 1
  local n
  n=$(nlines)
  printf '{"version": 1, "items": []}' > "$F/state/telemetry/lifecycle.json"
  sm
  eq "a JSON file of the wrong shape: --sample exits 0" "$RC" 0
  eq "it was renamed to lifecycle.json.bad" "$(cat "$F/state/telemetry/lifecycle.json.bad")" '{"version": 1, "items": []}'
  eq "the same records are written again" "$(kinds_counts "$n")" "[2, 2, 3, 2]"
  eq "and a valid lifecycle.json is left" "$(json_of "$F/state/telemetry/lifecycle.json" "d['version']")" 1
  end_crit
}

c_R9_AC4() {
  begin R9.AC4; start_mock
  boards_for_r9
  stub_status slow
  local p1 p2 e=()
  e=("$(ep "$M_PORT")")
  env "${e[@]}" "$F/bin/telemetry.py" --sample > "$SCRATCH/o1" 2>&1 & p1=$!
  env "${e[@]}" "$F/bin/telemetry.py" --sample > "$SCRATCH/o2" 2>&1 & p2=$!
  BG_PIDS="$BG_PIDS $p1 $p2"
  wait "$p1"; eq "the first sample exits 0" "$?" 0
  wait "$p2"; eq "the second sample exits 0" "$?" 0
  eq "each question, decision, finding and signal is recorded exactly once" "$(kinds_counts 0)" "[2, 2, 3, 2]"
  end_crit
}

c_R9_AC5() {
  begin R9.AC5; start_mock
  boards_for_r9
  local n keep
  keep="$SCRATCH/RETRO.md.kept"; cp "$F/RETRO.md" "$keep"
  rm -f "$F/RETRO.md"
  n=$(nlines); sm
  eq "no RETRO.md: --sample exits 0" "$RC" 0
  eq "no RETRO.md: the records of the other files are written, no signal" "$(kinds_counts "$n")" "[2, 2, 3, 0]"
  cp "$keep" "$F/RETRO.md"
  rm -f "$F/state/telemetry/lifecycle.json" "$F/board/A-feat-A.md"; mkdir "$F/board/A-feat-A.md"
  n=$(nlines); sm
  eq "a board of an item that cannot be read: --sample exits 0" "$RC" 0
  eq "its records are missing and those of the other files are written" "$(kinds_counts "$n")" "[2, 2, 0, 2]"
  end_crit
}

# ================================================================ R2 (the daemon)

# until_true <mock folder> <python expression of the helpers of q> [seconds]: polls, up to the limit (10 s).
until_true() {
  local n=0 limit=$(( ${3:-10} * 20 ))
  while [ "$(q "$1" "print($2)")" != True ]; do
    n=$((n + 1))
    if [ "$n" -gt "$limit" ]; then return 1; fi
    sleep 0.05
  done
}

c_R2_AC4() {
  begin R2.AC4; start_mock
  log_item A spec
  local t0 t1
  t0=$(now)
  tel "$(ep "$M_PORT")" -- --daemon --interval 0.2 --sample-interval 1
  eq "--daemon exits 0" "$RC" 0
  track_daemon
  if until_true "$M_DIR" "len(set(p['t'] for p in pv('factory.items'))) >= 3"; then pass "$(nm "three distinct sample times arrived within 10 seconds")"
  else fail "$(nm "three distinct sample times arrived within 10 seconds")"; fi
  t1=$(now)
  tel -- --stop
  eq "consecutive sample times are at least 0.9 seconds apart, and no more times than whole seconds elapsed plus one" \
    "$(q "$M_DIR" "t = sorted(set(p['t'] for p in pv('factory.items'))); print(all(b - a >= 0.9e9 for a, b in zip(t, t[1:])), len(t) <= int($t1 - $t0) + 1)")" "True True"
  start_mock
  tel "$(ep "$M_PORT")" -- --daemon --interval 0.2
  eq "--daemon with the default sample interval exits 0" "$RC" 0
  track_daemon
  if until_true "$M_DIR" "len(pv('factory.items')) >= 1"; then pass "$(nm "the first factory.items point arrived")"
  else fail "$(nm "the first factory.items point arrived")"; fi
  sleep 3
  eq "three seconds later the points have exactly one time" "$(q "$M_DIR" "print(len(set(p['t'] for p in pv('factory.items'))))")" 1
  tel -- --stop
  end_crit
}

c_R2_AC9() {
  begin R2.AC9; start_mock
  log_item A spec
  stub_status exit1
  tel "$(ep "$M_PORT")" -- --daemon --interval 0.2 --sample-interval 1
  eq "--daemon exits 0" "$RC" 0
  track_daemon
  sleep 2.5
  eq "the daemon is still running after 2.5 seconds" "$(kill -0 "$DPID" 2> /dev/null && echo running || echo gone)" running
  has "daemon.log says that a sample failed" "$(cat "$F/state/telemetry/daemon.log")" "sample failed"
  unstub_status
  if until_true "$M_DIR" "len(pv('factory.items')) >= 1"; then pass "$(nm "factory.items points reach the mock with no other command")"
  else fail "$(nm "factory.items points reach the mock with no other command")"; fi
  tel -- --stop
  end_crit
}

# ================================================================ R1.AC2, R10

# agents_setup: a stand-in herdr that keeps tabs, panes and agents in a file (the one of
# tests/agents.test.sh, with `test restart`), and a team of two agents on and a third row that is
# off. ag [VAR=value ...] -- <arguments> runs bin/factory agents as inside Herdr; $RC is its status,
# $SCRATCH/out and $SCRATCH/err what it printed. The agents the stand-in holds: nagents.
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
    if name in state["agents"] or pane not in state["panes"]:
        answer(code=1)            # a name is unique in a session
    state["agents"][name] = {"pane": pane, "status": "idle"}
    answer({})
if command == "pane close":
    pane = args[2]
    state["panes"].pop(pane, None)
    state["agents"] = {name: agent for name, agent in state["agents"].items() if agent["pane"] != pane}
    answer({})
if command == "test restart":     # Herdr restarted: every pane and every agent is gone
    state["panes"], state["agents"] = {}, {}
    answer({})
answer(code=1)
STUB
  chmod +x "$FAKE/herdr"
  local pi_args='--name {name} --model test/model --append-system-prompt {role_file}'
  local claude_args='--name {name} --model test-model --permission-mode auto --append-system-prompt-file {role_file}'
  printf '%s\t%s\t%s\t%s\n' t-spec spec pi "$pi_args" t-reviewer reviewer claude "$claude_args" > "$F/team.tsv"
  printf '#off %s\t%s\t%s\t%s\n' t-implementer implementer pi "$pi_args" >> "$F/team.tsv"
  export FAKE_HERDR="$SCRATCH/herdr.json" HERDR_WORKSPACE_ID=w1
}
ag() {
  local -a e=()
  while [ $# -gt 0 ] && [ "$1" != "--" ]; do e+=("$1"); shift; done
  shift
  RC=0
  env ${e[@]+"${e[@]}"} HERDR_ENV=1 HOME="$SCRATCH/home" PATH="$FAKE:$PATH" "$F/bin/factory" agents "$@" > "$SCRATCH/out" 2> "$SCRATCH/err" || RC=$?
}
restart_herdr() { HERDR_ENV=1 "$FAKE/herdr" test restart > /dev/null; }
nagents() { json_of "$FAKE_HERDR" "len(d['agents'])"; }
# recorder: bin/telemetry.py of the scratch factory replaced by a stand-in that appends its
# arguments to $SCRATCH/telemetry.calls. failing_telemetry: one that exits 1.
recorder() { printf '#!/bin/sh\necho "$@" >> "%s/telemetry.calls"\nexit 0\n' "$SCRATCH" > "$F/bin/telemetry.py"; chmod +x "$F/bin/telemetry.py"; }
failing_telemetry() { printf '#!/bin/sh\nexit 1\n' > "$F/bin/telemetry.py"; chmod +x "$F/bin/telemetry.py"; }
calls_with_daemon() { if [ -f "$SCRATCH/telemetry.calls" ]; then grep -c -- '--daemon' "$SCRATCH/telemetry.calls"; else echo 0; fi; }
# status_pid: the pid in the --status of the real bin/telemetry.py, with the endpoint of the current mock.
status_pid() { tel "$(ep "$M_PORT")" -- --status; OUT | sed -n 's/^daemon: running (pid \([0-9]*\))$/\1/p'; }

c_R1_AC2() {
  begin R1.AC2; agents_setup; recorder
  ag -- up
  eq "up with the endpoint unset exits 0" "$RC" 0
  eq "and started the two agents of the team" "$(nagents)" 2
  expect_gone "$(nm "the stand-in was not run")" "$SCRATCH/telemetry.calls"
  restart_herdr
  ag "OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:9" OTEL_SDK_DISABLED=true -- up
  eq "up with OTEL_SDK_DISABLED=true exits 0" "$RC" 0
  eq "and started the two agents again" "$(nagents)" 2
  expect_gone "$(nm "the stand-in was not run")" "$SCRATCH/telemetry.calls"
  restart_herdr
  ag "OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:9" -- up
  eq "contrast: up with the endpoint set exits 0" "$RC" 0
  eq "contrast: the stand-in was run with --daemon" "$(calls_with_daemon)" 1
  end_crit
}

c_R10_AC1() {
  begin R10.AC1; start_mock; agents_setup
  ag "$(ep "$M_PORT")" -- up
  eq "up exits 0" "$RC" 0
  track_daemon
  tel "$(ep "$M_PORT")" -- --status
  has "--status says that a daemon runs" "$(OUT)" "daemon: running"
  mkdir -p "$F/state/telemetry"
  printf '%s\n' '{"kind":"span","name":"later","start":1764843000,"end":1764843001}' >> "$(spool_file)"
  if until_true "$M_DIR" "'later' in [s['name'] for s in spans()]"; then pass "$(nm "a span appended later reached the mock with no other command")"
  else fail "$(nm "a span appended later reached the mock with no other command")"; fi
  tel -- --stop
  end_crit
}

c_R10_AC2() {
  begin R10.AC2; start_mock; agents_setup
  ag "$(ep "$M_PORT")" -- up
  track_daemon
  local pid first
  first=$(OUT)
  pid=$(status_pid)
  has "the output of up has the line of the daemon, with the pid that --status shows" "$first" "telemetry: daemon started (pid $pid)"
  eq "the pid is that of daemon.pid" "$pid" "$DPID"
  restart_herdr
  ag "$(ep "$M_PORT")" -- up
  eq "up again exits 0" "$RC" 0
  has "up again says that a daemon runs, with the same pid" "$(OUT)" "telemetry: a daemon runs (pid $pid)"
  tel -- --stop
  end_crit
}

# two_failures: up with a telemetry.py that exits 1, then, after Herdr restarted, with none.
two_failures() {
  failing_telemetry
  ag "OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:9" -- up
  RC1=$RC; ERR1=$(ERR); N1=$(nagents)
  restart_herdr
  rm -f "$F/bin/telemetry.py"
  ag "OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:9" -- up
  RC2=$RC; ERR2=$(ERR); N2=$(nagents)
}

c_R10_AC3() {
  begin R10.AC3; agents_setup
  two_failures
  eq "up exits 0 with a telemetry.py that exits 1" "$RC1" 0
  eq "and started the two agents" "$N1" 2
  eq "up exits 0 with no telemetry.py" "$RC2" 0
  eq "and started the two agents" "$N2" 2
  end_crit
}

c_R10_AC4() {
  begin R10.AC4; agents_setup
  two_failures
  eq "a telemetry.py that exits 1: one line says that the daemon did not start" "$(printf '%s\n' "$ERR1" | grep -c 'the telemetry daemon did not start')" 1
  eq "no telemetry.py: one line says that the daemon did not start" "$(printf '%s\n' "$ERR2" | grep -c 'the telemetry daemon did not start')" 1
  lacks "no traceback after the first" "$ERR1" Traceback
  lacks "no traceback after the second" "$ERR2" Traceback
  has "the line names the cause" "$ERR2" "no bin/telemetry.py"
  end_crit
}

c_R10_AC5() {
  begin R10.AC5; agents_setup; recorder
  local endpoint="OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:9"
  ag "$endpoint" -- up --dry-run; eq "up --dry-run exits 0" "$RC" 0
  ag "$endpoint" -- list; eq "list exits 0" "$RC" 0
  ag "$endpoint" -- kinds; eq "kinds exits 0" "$RC" 0
  ag "$endpoint" -- add t-implementer; eq "add exits 0" "$RC" 0
  eq "add started one agent" "$(nagents)" 1
  ag "$endpoint" -- up
  if [ "$RC" -ne 0 ]; then pass "$(nm "an up refused because that agent already runs exits other than 0")"; else fail "$(nm "an up refused because that agent already runs exits other than 0")" "status 0"; fi
  eq "that up started nobody" "$(nagents)" 1
  ag "$endpoint" -- remove t-implementer; eq "remove exits 0" "$RC" 0
  eq "no call of the stand-in has --daemon" "$(calls_with_daemon)" 0
  restart_herdr
  ag "$endpoint" -- up; eq "contrast: an up that starts the team exits 0" "$RC" 0
  eq "contrast: it called the stand-in with --daemon" "$(calls_with_daemon)" 1
  end_crit
}

# ================================================================ R1.AC3, R11

# st [VAR=value ...] -- [arguments]: the factory's bin/factory status. $RC is its status, $SCRATCH/sout and
# $SCRATCH/serr what it printed.
st() {
  local -a e=()
  while [ $# -gt 0 ] && [ "$1" != "--" ]; do e+=("$1"); shift; done
  shift
  RC=0
  env ${e[@]+"${e[@]}"} "$F/bin/factory" status "$@" > "$SCRATCH/sout" 2> "$SCRATCH/serr" || RC=$?
}
SOUT() { cat "$SCRATCH/sout"; }
tline() { SOUT | grep '^telemetry' || true; }

c_R1_AC3() {
  begin R1.AC3; start_mock
  full_boards
  st -- ; eq "bin/factory status exits 0" "$RC" 0
  eq "the endpoint unset: no line starts with telemetry" "$(tline)" ""
  st "$(ep "$M_PORT")" OTEL_SDK_DISABLED=true --; eq "OTEL_SDK_DISABLED=true: bin/factory status exits 0" "$RC" 0
  eq "OTEL_SDK_DISABLED=true: no line starts with telemetry" "$(tline)" ""
  st "$(ep "$M_PORT")" --; eq "contrast: with an endpoint it exits 0" "$RC" 0
  eq "contrast: with an endpoint it has one telemetry line" "$(SOUT | grep -c '^telemetry:')" 1
  end_crit
}

# a_spool_of <bytes>: a spool of one span line of exactly that many bytes (the newline included).
a_spool_of() {
  mkdir -p "$F/state/telemetry"
  python3 -B - "$1" > "$F/state/telemetry/events.jsonl" <<'PY'
import sys
head = '{"kind":"span","name":"s","start":1764843000,"end":1764843001,"attrs":{"p":"'
tail = '"}}\n'
pad = int(sys.argv[1]) - len(head) - len(tail)
sys.stdout.write(head + "x" * pad + tail)
PY
}

c_R11_AC1() {
  begin R11.AC1; start_mock
  st "$(ep "$M_PORT")" --
  has "no export has run: the line says so" "$(tline)" "no export has run yet"
  has "and that no daemon runs" "$(tline)" "daemon not running"
  a_spool_of 300
  answer "$M_DIR" "503 0"
  local t0 t1 line
  t0=$(now); xp; t1=$(now)
  eq "--once against a 503 exits 1" "$RC" 1
  st "$(ep "$M_PORT")" --
  line=$(tline)
  has "the line names 300 bytes" "$line" "300 bytes"
  has "the line says that no daemon runs" "$line" "daemon not running"
  has "the line says that the export failed" "$line" "failed"
  eq "the time of the failure is between the readings of the clock" \
    "$(python3 -B -c 'import re, sys, time
m = re.search(r"last export (\d{4}-\d\d-\d\d \d\d:\d\d:\d\d) failed", sys.argv[1])
t = time.mktime(time.strptime(m.group(1), "%Y-%m-%d %H:%M:%S")) if m else 0
print(int(float(sys.argv[2])) <= t <= float(sys.argv[3]) + 1)' "$line" "$t0" "$t1")" True
  answer "$M_DIR" "200 0"
  xp; eq "--once against a 200 exits 0" "$RC" 0
  local before
  before=$(json_of "$F/state/telemetry/last.json" "d['time']")
  tel "$(ep "$M_PORT")" -- --daemon --interval 3600 --sample-interval 3600
  eq "--daemon exits 0" "$RC" 0
  track_daemon
  local n=0
  while [ "$(json_of "$F/state/telemetry/last.json" "d['time'] > $before")" != True ] && [ "$n" -lt 200 ]; do n=$((n + 1)); sleep 0.05; done
  st "$(ep "$M_PORT")" --
  line=$(tline)
  has "after the first cycle of the daemon: 0 bytes" "$line" "0 bytes"
  has "the line says that a daemon runs, with the pid of daemon.pid" "$line" "daemon running (pid $DPID)"
  has "and that the export was ok" "$line" " ok"
  tel -- --stop
  end_crit
}

# key_shape <file>: the keys of the JSON object, and of each entry of its lists and objects.
key_shape() {
  python3 -B -c '
import json, sys
d = json.load(open(sys.argv[1], encoding="utf-8"))
def shape(v):
    if isinstance(v, dict):
        return {k: shape(x) for k, x in sorted(v.items())}
    if isinstance(v, list):
        out = {}
        for x in v:
            s = shape(x)
            if isinstance(s, dict):
                out.update(s)
        return [out]
    return 0
print(json.dumps(shape(d), sort_keys=True), d["format"])' "$1"
}

c_R11_AC2() {
  begin R11.AC2; start_mock
  log_item A spec
  : > "$LOCKS/x.dirty"
  st --  --json; local off; off=$(key_shape "$SCRATCH/sout")
  st "$(ep "$M_PORT")" -- --json
  eq "--json exits 0" "$RC" 0
  eq "the keys of the object and of its entries are the same with the endpoint set as unset, and format is 1" "$(key_shape "$SCRATCH/sout" | sed 's/.* //')" 1
  eq "the key sets are the same" "$(key_shape "$SCRATCH/sout")" "$off"
  eq "the telemetry line is not in the JSON" "$(SOUT | grep -c 'telemetry:')" 0
  end_crit
}

c_R11_AC3() {
  begin R11.AC3; start_mock
  log_item A spec
  local before after
  before=$(state_listing)
  st "$(ep "$M_PORT")" --; st "$(ep "$M_PORT")" -- --json
  eq "state/telemetry is still absent after bin/factory status and --json" "$(state_listing)" absent
  tel "$(ep "$M_PORT")" -- --daemon --interval 3600 --sample-interval 3600
  track_daemon
  local n=0
  while [ ! -e "$F/state/telemetry/last.json" ] && [ "$n" -lt 200 ]; do n=$((n + 1)); sleep 0.05; done
  before=$(state_listing)
  st "$(ep "$M_PORT")" --; st "$(ep "$M_PORT")" -- --json
  after=$(state_listing)
  eq "with a daemon at rest the listing is the same" "$after" "$before"
  eq "and the listing is not empty" "$([ -n "$before" ] && echo yes)" yes
  tel -- --stop
  before=$(state_listing)
  st "$(ep "$M_PORT")" --; st "$(ep "$M_PORT")" -- --json
  eq "without a daemon the listing is the same" "$(state_listing)" "$before"
  end_crit
}

c_R11_AC4() {
  begin R11.AC4; start_mock
  st "$(ep "$M_PORT")" --
  eq "no state/telemetry: bin/factory status exits 0" "$RC" 0
  has "no state/telemetry: it prints a telemetry line" "$(tline)" "telemetry:"
  lacks "no state/telemetry: no traceback" "$(cat "$SCRATCH/sout" "$SCRATCH/serr")" Traceback
  mkdir -p "$F/state/telemetry"
  printf 'not json' > "$F/state/telemetry/cursors.json"; printf 'not json' > "$F/state/telemetry/last.json"
  a_spool_of 300
  st "$(ep "$M_PORT")" --
  eq "unreadable files: bin/factory status exits 0" "$RC" 0
  has "unreadable files: it prints a telemetry line with what it could read" "$(tline)" "telemetry: 300 bytes not exported"
  has "and says that the last export cannot be read" "$(tline)" "cannot be read"
  lacks "unreadable files: no traceback" "$(cat "$SCRATCH/sout" "$SCRATCH/serr")" Traceback
  end_crit
}

# ================================================================ R12

c_R12_AC1() {
  begin R12.AC1; start_mock
  item_row A "spec (requirements)"
  local a0 a1 c0 c1
  a0=$(now); sm; a1=$(now)
  brep "$(STATUS_MD)" "| spec (requirements) |" "| spec (design) |"; sm
  brep "$(STATUS_MD)" "| spec (design) |" "| round 0 (design) |"
  c0=$(now); sm; c1=$(now)
  eq "two lines of A: none to spec, spec to round_0" \
    "$(phl "print([(x['from'], x['to']) for x in of('A')])")" "[(None, 'spec'), ('spec', 'round_0')]"
  eq "the first has the time of the first sample, the second that of the third" \
    "$(phl "a, b = of('A'); print($a0 <= a['time'] <= $a1, $c0 <= b['time'] <= $c1)")" "True True"
  eq "each line holds v 1, time, item, from and to, and nothing else" \
    "$(phl "print(len(L), all(sorted(x) == ['from', 'item', 'time', 'to', 'v'] and x['v'] == 1 for x in L))")" "2 True"
  end_crit
}

c_R12_AC2() {
  begin R12.AC2; start_mock
  item_row A spec
  sm
  local bytes stamp_before
  bytes=$(cksum < "$(phases)"); stamp_before=$(mtime_ns "$(phases)")
  sm; eq "a second sample of an unchanged board exits 0" "$RC" 0
  eq "it leaves the bytes of phases.jsonl" "$(cksum < "$(phases)")" "$bytes"
  eq "and its modification time" "$(mtime_ns "$(phases)")" "$stamp_before"
  brep "$(STATUS_MD)" "| spec |" "| review |"; sm
  eq "contrast: a sample after a change changes both" \
    "$([ "$(cksum < "$(phases)")" != "$bytes" ] && [ "$(mtime_ns "$(phases)")" != "$stamp_before" ] && echo yes)" yes
  end_crit
}

# keeps_prefix <what>: takes a sample; phases.jsonl starts with its whole content before.
keeps_prefix() {
  cp "$(phases)" "$SCRATCH/phases.before"
  sm
  eq "$1: the content before the sample is a prefix of the content after it" \
    "$(python3 -B -c 'import sys
a, b = (open(p, "rb").read() for p in sys.argv[1:3])
print(len(a) > 0, b.startswith(a))' "$SCRATCH/phases.before" "$(phases)")" "True True"
}

c_R12_AC3() {
  begin R12.AC3; start_mock
  item_row A "spec (requirements)"
  sm
  brep "$(STATUS_MD)" "| spec (requirements) |" "| round 0 (design) |"; keeps_prefix "a first change"
  brep "$(STATUS_MD)" "| round 0 (design) |" "| implementation |"; keeps_prefix "a second change"
  printf 'not json' > "$F/state/telemetry/lifecycle.json"; keeps_prefix "a reset sampler state"
  keeps_prefix "an unchanged board"
  eq "and the log holds the three phases" "$(phl "print([x['to'] for x in of('A')])")" "['spec', 'round_0', 'implementation']"
  end_crit
}

c_R12_AC4() {
  begin R12.AC4; start_mock
  item_row A review; item_row B spec
  log_line 1764920000.5 A null spec
  printf 'not json\n' >> "$(phases)"
  log_line 1764920100.5 A spec review
  log_line true B null spec
  local n
  n=$(nlines); sm
  eq "a sample of an unchanged board exits 0" "$RC" 0
  eq "it appends no line of A" "$(phl "print(len(of('A')))")" 2
  eq "and the line that is not json is still there" "$(grep -c '^not json$' "$(phases)")" 1
  eq "and writes no item.phase record" "$(phase_spans "$n")" 0
  eq "the line of B whose time is true is skipped: B gets a first line" \
    "$(phl "print([(x['from'], x['to'], x['time'] is True) for x in of('B')])")" "[(None, 'spec', True), (None, 'spec', False)]"
  brep "$(STATUS_MD)" "| review |" "| implementation |"
  n=$(nlines); sm
  eq "after a change one line is appended, from the last valid line" \
    "$(phl "print(len(of('A')), of('A')[-1]['from'], of('A')[-1]['to'])")" "3 review implementation"
  # an export: item C, whose log holds a line that is not json between its two lines
  item_row C integrated
  log_line "$SESS_T0" C null spec
  printf 'not json\n' >> "$(phases)"
  log_line "$SESS_T1" C spec implementation
  sess 'two_turns("s-one", "C")'
  start_mock
  so; eq "--once exits 0" "$RC" 0
  eq "an export reads the phases from the valid lines around a line that is not json" \
    "$(q "$M_DIR" "$SP
print(seen())")" \
    "[([$TURN], ['spec']), (['agent.compaction', $TURN], ['implementation'])]"
  eq "and both lines that are not json are still in the file" "$(grep -c '^not json$' "$(phases)")" 2
  end_crit
}

c_R12_AC5() {
  begin R12.AC5; start_mock
  item_row A spec
  sm
  brep "$(STATUS_MD)" "| spec |" "| review |"
  local bytes stamp_before
  bytes=$(cksum < "$(phases)"); stamp_before=$(mtime_ns "$(phases)")
  xp; eq "--once exits 0" "$RC" 0
  eq "--once leaves the bytes and the time of phases.jsonl" "$(cksum < "$(phases)") $(mtime_ns "$(phases)")" "$bytes $stamp_before"
  rm -f "$(phases)"
  xp; eq "--once without phases.jsonl exits 0" "$RC" 0
  expect_gone "$(nm "it creates none")" "$(phases)"
  sm
  expect_exists "$(nm "contrast: a --sample creates it")" "$(phases)"
  end_crit
}

# ---------------------------------------------------------------- sessions

# pi session files under the scratch HOME $SCRATCH/home, in the session folder and the line shapes
# of agent-session-tracing. T0 and T1 are the times the checks give the phases spec and
# implementation of an item.
SESS_T0=1764920000
SESS_T1=1764923600
SESS='
import json, os, sys, time
PI, T0, T1 = sys.argv[1], int(sys.argv[2]), int(sys.argv[3])
N = [0]
def iso(t): return time.strftime("%Y-%m-%dT%H:%M:%S.000Z", time.gmtime(t))
def put(c, *lines):
    os.makedirs(PI, exist_ok=True)
    with open(os.path.join(PI, "2026-01-01T00-00-00-000Z_%s.jsonl" % c), "a", encoding="utf-8") as h:
        for line in lines: h.write(json.dumps(line) + "\n")
def head(c, t): return {"type": "session", "id": c, "timestamp": iso(t), "cwd": "/x"}
def message(t, i, body):
    body["timestamp"] = int(t * 1000)
    return {"type": "message", "id": i, "timestamp": iso(t), "message": body}
def user(text, t):
    N[0] += 1
    return message(t, "user-%d" % N[0], {"role": "user", "content": [{"type": "text", "text": text}]})
def asst(i, t, call=None):
    parts = [{"type": "text", "text": "hi"}]
    if call: parts.append({"type": "toolCall", "id": call, "name": "bash", "arguments": {"command": "ls"}})
    return message(t, i, {"role": "assistant", "content": parts, "model": "m-one", "provider": "p-one",
                          "durationMs": 2000, "usage": {"input": 1, "output": 2, "cacheRead": 0, "cacheWrite": 0}})
def result(call, t):
    return message(t, "result-" + call, {"role": "toolResult", "toolCallId": call, "toolName": "bash",
                                         "content": [{"type": "text", "text": "ok"}], "isError": False, "durationMs": 1000})
def compaction(i, t): return {"type": "compaction", "id": i, "timestamp": iso(t), "summary": "s"}
# two_turns: a session of an item, a turn with a tool call 10 s after T0, one 10 s after T1, then a
# compaction.
def two_turns(c, item):
    put(c, head(c, T0), user("Item %s: go" % item, T0 + 9), asst("p-1", T0 + 10, "tc-1"), result("tc-1", T0 + 12),
        user("next", T1 + 9), asst("p-2", T1 + 10, "tc-2"), result("tc-2", T1 + 12), compaction("cp-1", T1 + 20),
        user("done", T1 + 30))
'
pidir() { printf '%s/home/.pi/agent/sessions/--%s--' "$SCRATCH" "$(printf '%s' "${F#/}" | tr / -)"; }
# sess <python code>: writes session files.
sess() { python3 -B -c "$SESS
$1" "$(pidir)" "$SESS_T0" "$SESS_T1"; }
# so, sf: --once and --final that read the sessions under the scratch HOME, and no other.
so() { xp HOME="$SCRATCH/home" CLAUDE_CONFIG_DIR=; }
sf() { tel "$(ep "$M_PORT")" HOME="$SCRATCH/home" CLAUDE_CONFIG_DIR= -- --final; }
# SP: the spans of sessions received. halves(cut): those that start before it, and the others.
# seen(cut): the names and the phases of each half.
SP="
T1 = $SESS_T1
NAMES = ('agent.session', 'agent.turn', 'gen_ai.chat', 'agent.tool_call', 'agent.compaction')
def ssp(): return [s for s in spans() if s['name'] in NAMES]
def ph(s): return A(s).get('factory.item.phase')
def halves(cut=T1):
    x = ssp()
    return [[s for s in x if int(s['startTimeUnixNano']) < cut * 10**9], [s for s in x if int(s['startTimeUnixNano']) >= cut * 10**9]]
def seen(cut=T1): return [(sorted(s['name'] for s in g), sorted(set(str(ph(s)) for s in g))) for g in halves(cut)]
"
TURN="'agent.tool_call', 'agent.turn', 'gen_ai.chat'"
# two_phases <item>: the log of the item, spec from T0 and implementation from T1.
two_phases() { log_line "$SESS_T0" "$1" null spec; log_line "$SESS_T1" "$1" spec implementation; }

# ================================================================ R13

c_R13_AC1() {
  begin R13.AC1; start_mock
  item_row A integrated
  two_phases A
  sess 'two_turns("s-one", "A")'
  sf; eq "--final exits 0" "$RC" 0
  eq "every span of the first turn has spec, every span of the second implementation, none the phase of the board" \
    "$(q "$M_DIR" "$SP
print(seen())")" \
    "[(['agent.session', $TURN], ['spec']), (['agent.compaction', $TURN], ['implementation'])]"
  end_crit
}

c_R13_AC2() {
  begin R13.AC2; start_mock
  item_row A integrated
  sess 'two_turns("s-one", "A")'
  sf; eq "--final without phases.jsonl exits 0" "$RC" 0
  eq "without phases.jsonl the spans of the session arrive, none with a phase" \
    "$(q "$M_DIR" "$SP
print(seen())")" \
    "[(['agent.session', $TURN], ['None']), (['agent.compaction', $TURN], ['None'])]"
  # a second session: the first one has been read to its end and is not sent again
  start_mock
  two_phases A
  sess 'put("s-two", head("s-two", T0 - 200), user("Item A: go", T0 - 101), asst("p-1", T0 - 100, "tc-1"), result("tc-1", T0 - 98),
    user("next", T0 + 9), asst("p-2", T0 + 10, "tc-2"), result("tc-2", T0 + 12), user("done", T0 + 30))'
  so; eq "--once exits 0" "$RC" 0
  eq "a turn before the first line of the log has no phase; contrast: the turn after it has spec" \
    "$(q "$M_DIR" "$SP
print(seen($SESS_T0))")" \
    "[([$TURN], ['None']), ([$TURN], ['spec'])]"
  end_crit
}

c_R13_AC3() {
  begin R13.AC3; start_mock
  item_row A implementation
  two_phases A
  sess 'two_turns("s-one", "A")'
  local first by
  first=$M_DIR
  so; eq "the first --once exits 0" "$RC" 0
  rm -f "$F/state/telemetry/cursors.json"
  brep "$(STATUS_MD)" "| implementation |" "| integrated |"
  start_mock
  so; eq "the --once with the cursors removed exits 0" "$RC" 0
  by="$SP
print(sorted((s['spanId'], ph(s)) for s in ssp() if ph(s)))"
  eq "the first export has spans with spec and with implementation" \
    "$(q "$first" "$SP
x = [ph(s) for s in ssp() if ph(s)]
print(len(x) > 0, sorted(set(x)))")" "True ['implementation', 'spec']"
  eq "each spanId has the same phase in both exports" "$(q "$M_DIR" "$by")" "$(q "$first" "$by")"

  # a sample while an export runs: a turn that starts after it, in a file the export reads later.
  # Item B, whose sessions are new: the first request of the export is that of s1.
  item_row B spec
  log_line "$SESS_T0" B null spec
  local later pid rc held s2 want
  later=$(python3 -B -c 'import time; print(int(time.time()) + 10)')
  sess 'put("s1", head("s1", T0), user("Item B: go", T0 + 9), asst("p-1", T0 + 10), user("done", T0 + 30))'
  sess "put('s2', head('s2', T0), user('Item B: go', $later - 1), asst('p-2', $later), user('done', $later + 1))"
  start_mock; first=$M_DIR
  answer "$M_DIR" "200 3000"
  env "$(ep "$M_PORT")" HOME="$SCRATCH/home" CLAUDE_CONFIG_DIR= "$F/bin/telemetry.py" --once > "$SCRATCH/bg.out" 2>&1 &
  pid=$!
  BG_PIDS="$BG_PIDS $pid"
  wait_reqs "$M_DIR" 1 || fail "$(nm "the export sends its first request")" "$(cat "$SCRATCH/bg.out")"
  brep "$(STATUS_MD)" "| spec |" "| implementation |"
  sm; held=$(nreq "$M_DIR")
  eq "--sample while the export waits exits 0" "$RC" 0
  eq "the export is still at its first request when --sample returns (else this run is not the case)" "$held" 1
  answer "$M_DIR" "200"
  rc=0; wait "$pid" || rc=$?
  eq "the export ends with 0" "$rc" 0
  s2="$SP
print(sorted((s['name'], ph(s)) for s in halves($later - 5)[1]))"
  want="[('agent.turn', 'implementation'), ('gen_ai.chat', 'implementation')]"
  eq "the turn that started after the sample has the new phase" "$(q "$first" "$s2")" "$want"
  rm -f "$F/state/telemetry/cursors.json"
  start_mock
  so; eq "the replay exits 0" "$RC" 0
  eq "and the same phase in the replay" "$(q "$M_DIR" "$s2")" "$want"
  end_crit
}

# ================================================================ R14

c_R14_AC1() {
  begin R14.AC1; start_mock
  item_row A spec; item_board A
  finding A 0.1 major "first" wf-spec open
  blocking "- **1** (2026-12-04 09:30, A) — of A"; blocking "- **2** (2026-12-04 09:31, all) — of all"
  decision "- 2026-12-04 10:15 — question 1 (asked 2026-12-04 09:30): A (as recommended)"
  sm; xp
  eq "the finding, the question of A and its decision have factory.item.id A" \
    "$(q "$M_DIR" "
found = ev('review.finding.opened')
asked = [l for l in ev('operator.question') if A(l)['operator.question.number'] == '1']
answered = ev('operator.decision')
print([A(l).get('factory.item.id') for l in found + asked + answered])")" "['A', 'A', 'A']"
  eq "the question of all has none" \
    "$(q "$M_DIR" "print([A(l).get('factory.item.id') for l in ev('operator.question') if A(l)['operator.question.number'] == '2'])")" "[None]"
  end_crit
}

# phased_finding: item A goes from spec through round_0, where finding 0.1 opens, to
# implementation, where it closes; one sample after each step.
phased_finding() {
  item_row A "spec (requirements)"; item_board A
  sm
  brep "$(STATUS_MD)" "| spec (requirements) |" "| round 0 (design) |"
  finding A 0.1 major "first" wf-spec open
  sm
  brep "$(STATUS_MD)" "| round 0 (design) |" "| implementation |"; sm
  brep "$F/board/A-feat-A.md" "| 0.1 | major | first | wf-spec | open |" "| 0.1 | major | first | wf-spec | closed @ abc1234 |"
  sm
}
# FOUND: the finding logs received, by the state of their row.
FOUND='found = {"open": ev("review.finding.opened")[0], "closed": ev("review.finding.closed")[0]}'

c_R14_AC2() {
  begin R14.AC2; start_mock
  phased_finding
  xp
  eq "the opening log has the phase round_0, the closing log implementation" \
    "$(q "$M_DIR" "$FOUND
print(A(found['open']).get('factory.item.phase'), A(found['closed']).get('factory.item.phase'))")" "round_0 implementation"
  end_crit
}

c_R14_AC3() {
  begin R14.AC3; start_mock
  phased_finding
  xp
  local expected
  expected=$(python3 -B -c 'import hashlib, json, sys
line = [x for x in map(json.loads, open(sys.argv[2], encoding="utf-8")) if x["item"] == "A" and x["to"] == "round_0"]
text = "item.phase\0%s\0A\0%.6f\0%s" % (sys.argv[1], line[0]["time"], line[0]["to"])
print(hashlib.sha256(text.encode()).hexdigest()[:16])' "$(rid "$F" "$(round_of)")" "$(phases)")
  eq "the spanId of the opening log is that of the round_0 item.phase span, as the formula gives it, not that of the spec span" \
    "$(q "$M_DIR" "$FOUND
spans_of = dict((A(s)['factory.item.phase'], s['spanId']) for s in sp('item.phase'))
log = found['open'].get('spanId')
print(log == spans_of['round_0'], log == '$expected', log != spans_of['spec'])")" "True True True"
  end_crit
}

c_R14_AC4() {
  begin R14.AC4; start_mock
  item_row A spec
  log_line "$(($(stamp "2026-12-04 12:00") - 7200))" A null spec
  blocking "- **1** (2026-12-04 09:30, A) — before the log"; blocking "- **2** (2026-12-04 12:30, A) — after it"
  sm "$(EAST)"; xp
  eq "the question asked before the first line of A has neither the phase nor a spanId" \
    "$(q "$M_DIR" "l = [l for l in ev('operator.question') if A(l)['operator.question.number'] == '1'][0]; print(A(l).get('factory.item.phase'), l.get('spanId'), A(l).get('factory.item.id'))")" "None None A"
  eq "contrast: the question asked after it has both" \
    "$(q "$M_DIR" "l = [l for l in ev('operator.question') if A(l)['operator.question.number'] == '2'][0]; print(A(l).get('factory.item.phase'), len(l.get('spanId', '')))")" "spec 16"
  end_crit
}

# ---------------------------------------------------------------- the metrics of the responses

# Session files of pi and Claude Code under the scratch HOME $SCRATCH/home and the scratch
# CLAUDE_CONFIG_DIR, in the line shapes of agent-session-tracing. A response of pi has the tokens,
# the cost and the duration the checks give it; a cost-state line of Claude Code has the total cost.
RESP='
import json, os, sys, time
PI, CC, T0 = sys.argv[1], sys.argv[2], 1764920000
N = [0]
def iso(t): return time.strftime("%Y-%m-%dT%H:%M:%S.000Z", time.gmtime(t))
def write(folder, name, lines):
    os.makedirs(folder, exist_ok=True)
    with open(os.path.join(folder, name), "a", encoding="utf-8") as h:
        for line in lines: h.write(json.dumps(line) + "\n")
def pput(c, *lines): write(PI, "2026-01-01T00-00-00-000Z_%s.jsonl" % c, lines)
def cput(c, *lines): write(CC, "%s.jsonl" % c, lines)
def msg(t, body):
    N[0] += 1
    body["timestamp"] = int((T0 + t) * 1000)
    return {"type": "message", "id": "m-%d-%d" % (N[0], int(t)), "timestamp": iso(T0 + t), "message": body}
def pstart(c, agent, t=0):
    return [{"type": "session", "id": c, "timestamp": iso(T0 + t), "cwd": "/x"},
            {"type": "session_info", "id": c + "-info", "timestamp": iso(T0 + t), "name": agent}]
def puser(text, t): return msg(t, {"role": "user", "content": [{"type": "text", "text": text}]})
def passt(t, inp=4, out=196, read=1305, write_=5824, cost=None, ms=2500, model="m-one"):
    usage = {"input": inp, "output": out, "cacheRead": read, "cacheWrite": write_}
    if cost is not None: usage["cost"] = {"total": cost}
    return msg(t, {"role": "assistant", "content": [{"type": "text", "text": "hi"}], "model": model,
                   "provider": "pi", "durationMs": ms, "usage": usage})
def cline(c, kind, t=None, **kw):
    N[0] += 1
    d = {"type": kind, "sessionId": c, "uuid": "u-%s-%d" % (c, N[0]), "isSidechain": False}
    if t is not None: d["timestamp"] = iso(T0 + t)
    d.update(kw)
    return d
def cname(c, agent): return cline(c, "agent-name", agentName=agent)
def cuser(c, text, t): return cline(c, "user", t, message={"role": "user", "content": text})
def casst(c, mid, t, out=2):
    return cline(c, "assistant", t, message={"id": mid, "role": "assistant", "model": "c-model",
                 "content": [{"type": "text", "text": "a"}],
                 "usage": {"input_tokens": 1, "output_tokens": out, "cache_read_input_tokens": 0,
                           "cache_creation_input_tokens": 0}})
def ccost(c, total): return cline(c, "cost-state", totalCostUSD=total)
'
ccdir() { printf '%s/cc/projects/%s' "$SCRATCH" "$(printf '%s' "$F" | sed 's/[^A-Za-z0-9-]/-/g')"; }
# rs <python code>: writes session files of the factory.
rs() { python3 -B -c "$RESP
$1" "$(pidir)" "$(ccdir)"; }
# mo, mf: --once and --final that read the sessions of the scratch, and no other.
mo() { xp HOME="$SCRATCH/home" CLAUDE_CONFIG_DIR="$SCRATCH/cc" "$@"; }
mf() { tel "$(ep "$M_PORT")" HOME="$SCRATCH/home" CLAUDE_CONFIG_DIR="$SCRATCH/cc" -- --final; }
# MET: pts(name) is the (metric, data, point) of every point of the metric, in the requests the
# collector answered 200; at(p) its attributes; tok(type) the count and the sum of the token points
# of that type.
MET='
def good(): return [r for r in reqs("/v1/metrics") if r["status"] == 200]
def pts(name):
    out = []
    for r in good():
        for x in (r["body"] or {}).get("resourceMetrics", []):
            for s in x.get("scopeMetrics", []):
                for m in s.get("metrics", []):
                    if m["name"] != name: continue
                    data = m.get("histogram") or m.get("sum") or m.get("gauge")
                    out.extend((m, data, p) for p in data["dataPoints"])
    return out
def at(p): return A(p)
TOK, DUR, COST = "gen_ai.client.token.usage", "gen_ai.client.operation.duration", "factory.cost.usd"
def tok(kind): return [(int(p["count"]), p["sum"]) for m, d, p in pts(TOK) if at(p)["gen_ai.token.type"] == kind]
def total(kind): return (sum(c for c, s in tok(kind)), sum(s for c, s in tok(kind)))
def durs(): return [(int(p["count"]), p["sum"]) for m, d, p in pts(DUR)]
def costs(): return [round(p["asDouble"], 6) for m, d, p in pts(COST)]
'
mq() { q "$M_DIR" "$MET
$1"; }
# again: another scratch factory and mock within one criterion, whose checks still count together.
again() {
  local passed=$B_PASSED failed=$B_FAILED
  begin "$CUR"
  B_PASSED=$passed
  B_FAILED=$failed
  start_mock
}
# one_response <agent> <session> <item prompt>: a pi session of one response of 2500 ms.
one_response() { rs "pput('$2', *pstart('$2', '$1'), puser('$3', 1), passt(2), puser('next', 9))"; }

# ================================================================ R15

c_R15_AC1() {
  begin R15.AC1; start_mock
  one_response t-spec s-one go
  mo; eq "--once exits 0" "$RC" 0
  eq "input: one observation of 7133, output: one of 196" "$(mq "print(tok('input'), tok('output'))")" "[(1, 7133)] [(1, 196)]"
  end_crit
}

c_R15_AC2() {
  begin R15.AC2; start_mock
  one_response t-spec s-one go
  mo; eq "--once exits 0" "$RC" 0
  eq "cache_read: one observation of 1305, cache_creation: one of 5824" "$(mq "print(tok('cache_read'), tok('cache_creation'))")" "[(1, 1305)] [(1, 5824)]"
  end_crit
}

c_R15_AC3() {
  begin R15.AC3; start_mock
  item_row A implementation
  one_response t-spec s-one "Item A: start"
  one_response t-other s-two "go"
  mo; eq "--once exits 0" "$RC" 0
  eq "the points of the response of t-spec on A have these attributes, per type" \
    "$(mq "x = [at(p) for m, d, p in pts(TOK) if at(p).get('agent.name') == 't-spec']
print(sorted(a.pop('gen_ai.token.type') for a in x), sorted(set(tuple(sorted(a.items())) for a in x)))")" \
    "['cache_creation', 'cache_read', 'input', 'output'] [(('agent.name', 't-spec'), ('factory.item.id', 'A'), ('gen_ai.operation.name', 'chat'), ('gen_ai.provider.name', 'pi'), ('gen_ai.request.model', 'm-one'))]"
  eq "the points of the response that names no item have no factory.item.id" \
    "$(mq "x = [at(p) for m, d, p in pts(TOK) if at(p).get('agent.name') == 't-other']; print(len(x), any('factory.item.id' in a for a in x))")" "4 False"
  eq "no point of the responses names a conversation or a response" \
    "$(mq "x = [at(p) for n in (TOK, DUR) for m, d, p in pts(n)]; print(len(x) > 0, any(k in a for a in x for k in ('gen_ai.conversation.id', 'gen_ai.response.id')))")" "True False"
  end_crit
}

BOUNDS_TOK="[1, 4, 16, 64, 256, 1024, 4096, 16384, 65536, 262144, 1048576, 4194304, 16777216, 67108864]"
BOUNDS_DUR="[0.01, 0.02, 0.04, 0.08, 0.16, 0.32, 0.64, 1.28, 2.56, 5.12, 10.24, 20.48, 40.96, 81.92]"

c_R15_AC4() {
  begin R15.AC4; start_mock
  one_response t-spec s-one go
  mo; eq "--once exits 0" "$RC" 0
  eq "unit, temporality and bounds of every point" \
    "$(mq "x = pts(TOK); print(len(x), sorted(set((m['unit'], d['aggregationTemporality']) for m, d, p in x)), all(p['explicitBounds'] == $BOUNDS_TOK for m, d, p in x))")" \
    "4 [('{token}', 1)] True"
  eq "196 is counted in the first bucket whose bound is not below it, above 64 and up to 256" \
    "$(mq "i = next(i for i, b in enumerate($BOUNDS_TOK) if b >= 196)
p = [p for m, d, p in pts(TOK) if at(p)['gen_ai.token.type'] == 'output'][0]
print(i, [j for j, c in enumerate(p['bucketCounts']) if c != '0'])")" "4 [4]"
  end_crit
}

# ================================================================ R16

c_R16_AC1() {
  begin R16.AC1; start_mock
  one_response t-spec s-one go
  mo; eq "--once exits 0" "$RC" 0
  eq "a response of 2500 ms: count 1, sum 2.5" "$(mq "print(durs())")" "[(1, 2.5)]"
  start_mock
  rs "pput('s-two', *pstart('s-two', 't-spec'), puser('go', 101), passt(102, ms=2500), passt(110, ms=500), puser('next', 119))"
  mo; eq "the second --once exits 0" "$RC" 0
  eq "two responses of 2500 and 500 ms of one agent, model and item: one point, count 2, sum 3.0" "$(mq "print(durs())")" "[(2, 3.0)]"
  end_crit
}

c_R16_AC2() {
  begin R16.AC2; start_mock
  item_row A implementation
  one_response t-spec s-one "Item A: start"
  mo; eq "--once exits 0" "$RC" 0
  eq "the point has these attributes" "$(mq "print([sorted(at(p).items()) for m, d, p in pts(DUR)])")" \
    "[[('agent.name', 't-spec'), ('factory.item.id', 'A'), ('gen_ai.operation.name', 'chat'), ('gen_ai.provider.name', 'pi'), ('gen_ai.request.model', 'm-one')]]"
  end_crit
}

c_R16_AC3() {
  begin R16.AC3; start_mock
  one_response t-spec s-one go
  mo; eq "--once exits 0" "$RC" 0
  eq "unit, temporality and bounds" \
    "$(mq "print([(m['unit'], d['aggregationTemporality'], p['explicitBounds'] == $BOUNDS_DUR) for m, d, p in pts(DUR)])")" "[('s', 1, True)]"
  eq "2.5 is counted above 1.28 and up to 2.56" \
    "$(mq "i = next(i for i, b in enumerate($BOUNDS_DUR) if b >= 2.5)
p = pts(DUR)[0][2]
print(${BOUNDS_DUR}[i - 1], ${BOUNDS_DUR}[i], [j for j, c in enumerate(p['bucketCounts']) if c != '0'] == [i])")" "1.28 2.56 True"
  end_crit
}

# ================================================================ R17

# two_costs <item prompt>: a pi session of t-spec of two responses that cost 0.033317 and 0.010000.
two_costs() { rs "pput('s-cost', *pstart('s-cost', 't-spec'), puser('$1', 1), passt(2, cost=0.033317), passt(10, cost=0.010000), puser('next', 19))"; }

c_R17_AC1() {
  begin R17.AC1; start_mock
  two_costs go
  mo; eq "--once exits 0" "$RC" 0
  eq "one point of 0.043317" "$(mq "print(costs())")" "[0.043317]"
  end_crit
}

c_R17_AC2() {
  begin R17.AC2; start_mock
  item_row A implementation
  two_costs "Item A: start"
  mo; eq "--once exits 0" "$RC" 0
  eq "the point has these attributes" "$(mq "print([sorted(at(p).items()) for m, d, p in pts(COST)])")" \
    "[[('agent.name', 't-spec'), ('factory.item.id', 'A'), ('gen_ai.provider.name', 'pi'), ('gen_ai.request.model', 'm-one')]]"
  end_crit
}

c_R17_AC3() {
  begin R17.AC3; start_mock
  two_costs go
  mo; eq "--once exits 0" "$RC" 0
  eq "a monotonic delta sum in {USD}" \
    "$(mq "print([('sum' in m, d.get('isMonotonic'), d['aggregationTemporality'], m['unit'], 'asDouble' in p) for m, d, p in pts(COST)])")" \
    "[(True, True, 1, '{USD}', True)]"
  end_crit
}

c_R17_AC4() {
  begin R17.AC4; start_mock
  rs "cput('c-open', cname('c-open', 't-impl'), cuser('c-open', 'go', 1), casst('c-open', 'm-1', 2), casst('c-open', 'm-2', 3), cuser('c-open', 'next', 9))"
  mo; eq "--once exits 0" "$RC" 0
  eq "token points for the two responses" "$(mq "print(total('output'))")" "(2, 4)"
  eq "and no point of factory.cost.usd" "$(mq "print(costs())")" "[]"
  rs "pput('p-cost', *pstart('p-cost', 't-spec'), puser('go', 1), passt(2, cost=0.25), puser('next', 3))"
  mo; eq "contrast: --once with a response that carries a cost exits 0" "$RC" 0
  eq "contrast: that one has a point" "$(mq "print(costs())")" "[0.25]"
  end_crit
}

# A Claude Code session file of t-impl, <session>, of two responses after the prompt <prompt>, with
# the cost-state lines of the running totals <totals...>, delivered but not ended.
ended_later() {      # <session> <agent> <second>: another file of the agent that starts then
  rs "cput('$1', cname('$1', '$2'), cuser('$1', 'go', $3))"
}
costed() {           # <session> <prompt> <total...>
  local session=$1 prompt=$2 lines="" total
  shift 2
  for total in "$@"; do lines="$lines, ccost('$session', $total)"; done
  rs "cput('$session', cname('$session', 't-impl'), cuser('$session', '$prompt', 1), casst('$session', '$session-1', 2), casst('$session', '$session-2', 3), cuser('$session', 'next', 9)$lines)"
}
spans_of_conversation() {    # <first request> <conversation>: how many spans of sessions name it
  FROM=$1 mq "print(len([s for s in spans() if A(s).get('gen_ai.conversation.id') == '$2']))"
}

c_R17_AC5() {
  begin R17.AC5; start_mock
  costed c-one go 0.5 1.25
  # an ended pi file: its response costs 0.25, and nothing else of it is added
  rs "pput('p-old', *pstart('p-old', 't-spec'), puser('go', 1), passt(2, cost=0.25), puser('next', 3))"
  rs "pput('p-new', *pstart('p-new', 't-spec', 100), puser('go', 101))"
  mo; eq "--once exits 0" "$RC" 0
  eq "while the Claude Code file has not ended, only the pi response has a cost" "$(mq "print(costs())")" "[0.25]"
  local n
  n=$(nreq "$M_DIR")
  ended_later c-two t-impl 100
  mo; eq "--once after another file of the agent exits 0" "$RC" 0
  eq "one point of the recorded cost, 1.25" "$(FROM=$n mq "print(costs())")" "[1.25]"

  # a cost-state line read after the sessions were delivered
  again
  rs "cput('c-late', cname('c-late', 't-impl'), cuser('c-late', 'go', 1), casst('c-late', 'm-1', 2), cuser('c-late', 'next', 3))"
  ended_later c-next t-impl 100
  mo; eq "--once exits 0" "$RC" 0
  eq "the ended file had no cost-state line: no cost point" "$(mq "print(costs())")" "[]"
  eq "its sessions were delivered" "$(mq "print(len([s for s in spans() if s['name'] == 'agent.session' and A(s).get('gen_ai.conversation.id') == 'c-late']))")" 1
  n=$(nreq "$M_DIR")
  rs "cput('c-late', ccost('c-late', 0.8))"
  ended_later c-last t-impl 200
  mo; eq "the next --once exits 0" "$RC" 0
  eq "one point of 0.8" "$(FROM=$n mq "print(costs())")" "[0.8]"
  eq "posted with no span of that file" "$(spans_of_conversation "$n" c-late)" 0
  end_crit
}

c_R17_AC6() {
  begin R17.AC6; start_mock
  item_row C implementation
  costed c-item "Item C: start" 1.25
  ended_later c-after t-impl 100
  mo; eq "--once exits 0" "$RC" 0
  eq "the point of the recorded cost: anthropic, the agent and the item, no model" \
    "$(mq "print([sorted(at(p).items()) for m, d, p in pts(COST)])")" \
    "[[('agent.name', 't-impl'), ('factory.item.id', 'C'), ('gen_ai.provider.name', 'anthropic')]]"
  again
  item_row C implementation
  costed c-round go 1.25
  ended_later c-after t-impl 100
  mo; eq "--once exits 0 again" "$RC" 0
  eq "a session in the trace of the round: no factory.item.id" \
    "$(mq "print([sorted(at(p).items()) for m, d, p in pts(COST)])")" \
    "[[('agent.name', 't-impl'), ('gen_ai.provider.name', 'anthropic')]]"
  # a session of two items, whose last prompt names an item that no response worked on
  again
  item_row C implementation
  item_row D implementation
  costed c-both "Item C: start"
  rs "cput('c-both', cuser('c-both', 'Item D: start', 10), ccost('c-both', 1.25))"
  ended_later c-after t-impl 100
  mo; eq "--once with a session whose last prompt names another item exits 0" "$RC" 0
  eq "the whole cost goes to the item of its last response" \
    "$(mq "print([at(p).get('factory.item.id') for m, d, p in pts(COST)])")" "['C']"
  end_crit
}

# grow <session>: the session goes on and ends again with a total of 2.0.
grow() {
  rs "cput('$1', cuser('$1', 'more', 110), casst('$1', '$1-3', 111), cuser('$1', 'next', 112), ccost('$1', 2.0))"
}
# wait_cost <value>: until the collector has a point of that cost, 10 seconds at most.
wait_cost() {
  local deadline=$((SECONDS + 10))
  while [ "$(mq "print($1 in costs())")" != True ]; do
    if [ "$SECONDS" -ge "$deadline" ]; then return 1; fi
    sleep 0.05
  done
}
daemon_start() {
  tel "$(ep "$M_PORT")" HOME="$SCRATCH/home" CLAUDE_CONFIG_DIR="$SCRATCH/cc" -- --daemon --interval 0.2
  eq "--daemon exits 0" "$RC" 0
  track_daemon
}

# hierarchy_entry <session>: its cursor entry as session-trace-hierarchy shaped it, without the fields
# of tool-call-diagnostics, and with 0.5 of its cost already added.
hierarchy_entry() {
  python3 -B -c '
import json, sys
path = sys.argv[1]
data = json.load(open(path))
[s] = [v["session"] for k, v in data["sources"].items() if k.endswith("/" + sys.argv[2] + ".jsonl")]
for key in ("cmodel", "skill", "queued"): del s[key]
for call in s["calls"]: del call["kind"], call["skills"]
if s["turn"]: del s["turn"]["skills"]
for trace in s["traces"].values(): del trace["skills"]
s["cost_added"] = "0.5"
json.dump(data, open(path, "w"))' "$F/state/telemetry/cursors.json" "$1"
}

c_R17_AC7() {
  begin R17.AC7; start_mock
  costed c-one go 1.25
  ended_later c-two t-impl 100
  mo; eq "--once exits 0" "$RC" 0
  eq "the recorded cost 1.25 is added" "$(mq "print(costs())")" "[1.25]"
  local n
  n=$(nreq "$M_DIR")
  grow c-one
  ended_later c-three t-impl 200
  mo; eq "--once after the session grew and ended again exits 0" "$RC" 0
  eq "only the 0.75 by which the total grew" "$(FROM=$n mq "print(costs())")" "[0.75]"
  eq "the point of 0.75 starts where the point of 1.25 ended, and ends after it" "$(mq '
a, b = [p for m, d, p in pts(COST)]
print(b["startTimeUnixNano"] == a["timeUnixNano"], int(b["timeUnixNano"]) > int(b["startTimeUnixNano"]))')" "True True"
  n=$(nreq "$M_DIR")
  mo; eq "a further --once exits 0" "$RC" 0
  mf; eq "--final exits 0" "$RC" 0
  eq "neither adds a cost" "$(FROM=$n mq "print(costs())")" "[]"

  # the same over a daemon stopped and started between the two exports
  again
  costed c-one go 1.25
  ended_later c-two t-impl 100
  daemon_start
  wait_cost 1.25 || fail "$(nm "the daemon adds 1.25")" "no point in 10 s: $(mq "print(costs())")"
  tel "$(ep "$M_PORT")" -- --stop; eq "--stop exits 0" "$RC" 0
  grow c-one
  ended_later c-three t-impl 200
  daemon_start
  wait_cost 0.75 || fail "$(nm "the second daemon adds 0.75")" "no point in 10 s: $(mq "print(costs())")"
  tel "$(ep "$M_PORT")" -- --stop; eq "the second --stop exits 0" "$RC" 0
  eq "exactly two cost points were received" "$(mq "print(costs())")" "[1.25, 0.75]"

  # an entry of an earlier shape that has the cost fields is completed, not read again from 0
  again
  costed c-old go 1.25
  mo; eq "--once before the entry is of the earlier shape exits 0" "$RC" 0
  eq "it sent the two responses" "$(mq "print(len(sp('gen_ai.chat')))")" 2
  hierarchy_entry c-old
  n=$(nreq "$M_DIR")
  ended_later c-two t-impl 100
  mo; eq "--once on a hierarchy entry with the cost fields, whose file ended, exits 0" "$RC" 0
  eq "only the 0.75 that it did not have is added" "$(FROM=$n mq "print(costs())")" "[0.75]"
  eq "and no response before its offset is sent again" "$(FROM=$n mq "print(len(sp('gen_ai.chat')))")" 0
  end_crit
}

c_R17_AC8() {
  begin R17.AC8; start_mock
  rs "cput('c-none', cname('c-none', 't-impl'), cuser('c-none', 'go', 1), casst('c-none', 'm-1', 2, out=11), cuser('c-none', 'next', 3))"
  rs "cput('c-text', cname('c-text', 't-spec'), cuser('c-text', 'go', 1), casst('c-text', 'm-2', 2, out=13), cuser('c-text', 'next', 3), ccost('c-text', 0.5), ccost('c-text', 'n/a'))"
  ended_later c-after t-impl 100
  ended_later c-later t-spec 100
  mo; eq "--once exits 0" "$RC" 0
  eq "the spans of their responses and their token points are sent" \
    "$(mq "print(len(sp('gen_ai.chat')), total('output'))")" "2 (2, 24)"
  eq "and no point of factory.cost.usd" "$(mq "print(costs())")" "[]"
  eq "contrast: both files ended, their sessions were sent" "$(mq "print(len(sp('agent.session')))")" 2
  costed c-num go 0.5
  ended_later c-num-after t-impl 200
  mo; eq "contrast: --once with an ended file whose total is a number exits 0" "$RC" 0
  eq "contrast: that one is added" "$(mq "print(costs())")" "[0.5]"
  end_crit
}

# ================================================================ R18

# two_responses <session>: a pi session of two responses of 196 and 7 output tokens.
two_responses() { rs "pput('$1', *pstart('$1', 't-spec'), puser('go', 1), passt(2, out=196), passt(10, out=7), puser('next', 19))"; }

c_R18_AC1() {
  begin R18.AC1; start_mock
  two_responses s-one
  mo; eq "--once exits 0" "$RC" 0
  eq "the first export counts the two responses" "$(mq "print(total('output'))")" "(2, 203)"
  local n
  n=$(nreq "$M_DIR")
  mo; eq "the second --once exits 0" "$RC" 0
  eq "the second export has no point" "$(FROM=$n mq "print(len(pts(TOK)) + len(pts(DUR)))")" 0

  again
  two_responses s-one
  answer "$M_DIR" 503; mo; eq "--once with the collector answering 503 exits 1" "$RC" 1
  answer "$M_DIR" 200; mo; eq "the next --once exits 0" "$RC" 0
  eq "the accepted export counts the two responses" "$(mq "print(total('output'))")" "(2, 203)"

  # only the metrics request fails: the spans were accepted before it
  again
  two_responses s-one
  answer "$M_DIR" "200 1500"
  env "$(ep "$M_PORT")" HOME="$SCRATCH/home" CLAUDE_CONFIG_DIR="$SCRATCH/cc" "$F/bin/telemetry.py" --once > "$SCRATCH/bg.out" 2>&1 &
  local pid rc
  pid=$!
  BG_PIDS="$BG_PIDS $pid"
  wait_reqs "$M_DIR" 1 || fail "$(nm "the export sends its first request")" "$(cat "$SCRATCH/bg.out")"
  answer "$M_DIR" 503
  rc=0; wait "$pid" || rc=$?
  eq "the run whose metrics request alone fails exits 1" "$rc" 1
  eq "its spans were accepted and its metrics were not" \
    "$(q "$M_DIR" "print([(r['path'], r['status']) for r in R])")" "[('/v1/traces', 200), ('/v1/metrics', 503)]"
  answer "$M_DIR" 200; mo; eq "the next --once exits 0" "$RC" 0
  eq "over the accepted requests the two responses are counted once" "$(mq "print(total('output'))")" "(2, 203)"

  # a Claude Code response that is held at the first export
  again
  rs "cput('c-held', cname('c-held', 't-impl'), cuser('c-held', 'go', 1), casst('c-held', 'm-1', 2, out=196), casst('c-held', 'm-2', 3, out=7))"
  mo; eq "--once with a held response exits 0" "$RC" 0
  rs "cput('c-held', cuser('c-held', 'next', 9))"
  mo; eq "--once after the prompt exits 0" "$RC" 0
  eq "over both runs the two responses are counted once" "$(mq "print(total('output'))")" "(2, 203)"
  end_crit
}

c_R18_AC2() {
  begin R18.AC2; start_mock
  tel "$(ep "$M_PORT")" -- --emit log factory.test.note body=note
  mo; eq "--once with spool records only exits 0" "$RC" 0
  eq "it sent the log" "$(q "$M_DIR" "print(len(logs()))")" 1
  eq "and no point of the metrics of the responses" "$(mq "print(len(pts(TOK)) + len(pts(DUR)) + len(pts(COST)))")" 0
  one_response t-spec s-one go
  mo; eq "contrast: --once with a session file exits 0" "$RC" 0
  eq "contrast: its response has points" "$(mq "print(len(pts(TOK)) > 0, len(pts(DUR)) > 0)")" "True True"
  end_crit
}

# ================================================================ R19

# r19_herdr: a stand-in for herdr in $FAKE. It answers `agent list` with $SCRATCH/herdr-agents.json,
# or exits 1 while $SCRATCH/herdr-fail exists, and appends each call it gets to $SCRATCH/herdr-calls.
r19_herdr() {
  FAKE="$SCRATCH/fake"; mkdir -p "$FAKE"
  cat > "$FAKE/herdr" <<STUB
#!/bin/sh
echo "\$*" >> "$SCRATCH/herdr-calls"
if [ "\$1 \$2" = "agent list" ]; then
  if [ -f "$SCRATCH/herdr-fail" ]; then exit 1; fi
  cat "$SCRATCH/herdr-agents.json"
  exit 0
fi
exit 1
STUB
  chmod +x "$FAKE/herdr"
}
# r19_list <name:status ...>: the agents that the stand-in lists, each in the pane that panes.tsv records.
r19_list() {
  python3 -B -c '
import json, sys
agents = [dict(zip(("name", "agent_status"), a.split(":"))) for a in sys.argv[2:]]
for a in agents: a["pane_id"] = "w1:" + a["name"]
json.dump({"result": {"agents": agents}}, open(sys.argv[1], "w"))' "$SCRATCH/herdr-agents.json" "$@"
}
# r19_team <name:kind ...>: the rows of team.tsv, and the pane that state/panes.tsv records for each.
r19_team() {
  local row
  : > "$F/team.tsv"; mkdir -p "$F/state"; : > "$F/state/panes.tsv"
  for row in "$@"; do
    printf '%s\timplementer\t%s\t\t\n' "${row%%:*}" "${row#*:}" >> "$F/team.tsv"
    printf '%s\tw1:%s\n' "${row%%:*}" "${row%%:*}" >> "$F/state/panes.tsv"
  done
}
# r19_close [arguments]: bin/factory close inside Herdr, with the stand-in, over the sessions of the scratch,
# and the endpoint of the current mock unless R19_EP is empty; outside Herdr when R19_HERDR is empty. $RC is its status, $SCRATCH/out and
# $SCRATCH/err what it printed.
R19_EP=""; R19_HERDR=1       # R19_HERDR empty: outside Herdr
r19_close() {
  RC=0
  env ${R19_HERDR:+HERDR_ENV=1} PATH="$FAKE:$PATH" HOME="$SCRATCH/home" CLAUDE_CONFIG_DIR="$SCRATCH/cc" \
    ${R19_EP:+"$R19_EP"} "$F/bin/factory" close --product "$P" "$@" > "$SCRATCH/out" 2> "$SCRATCH/err" || RC=$?
}
# r19_said <name>: how many lines of standard error say that the agent has a session still open.
r19_said() { grep -c "^close: $1 has a Claude Code session still open: " "$SCRATCH/err" || true; }
# r19_product: a product for bin/factory close of the scratch factory ($P), as tests/hooks.test.sh#close_setup makes it.
r19_product() {
  P="$SCRATCH/product"
  "$F/bin/factory" init --new-product "$P" --skill "$SKILL" > "$SCRATCH/product.out" 2>&1 || fail "$(nm "a product")" "$(cat "$SCRATCH/product.out")"
}
# r19_sessions: the setting of R19.AC1: team.tsv, panes.tsv, the stand-in and the session files.
r19_sessions() {
  r19_product
  r19_team t-impl:claude t-spec:claude t-rev:claude t-pi:pi
  r19_herdr
  r19_list t-impl:idle t-spec:working t-rev:idle t-pi:idle
  rs "
def back(c):
    t = time.time() - 3600
    os.utime(os.path.join(CC, c + '.jsonl'), (t, t))
cput('c-impl-old', cname('c-impl-old', 't-impl'), cuser('c-impl-old', 'go', 1), ccost('c-impl-old', 0)); back('c-impl-old')
cput('c-impl', cname('c-impl', 't-impl'), cuser('c-impl', 'go', 100), casst('c-impl', 'm-i', 101))
cput('c-spec', cname('c-spec', 't-spec'), cuser('c-spec', 'go', 100), casst('c-spec', 'm-s', 101))
cput('c-rev-old', cname('c-rev-old', 't-rev'), cuser('c-rev-old', 'go', 1)); back('c-rev-old')
cput('c-rev', cname('c-rev', 't-rev'), cuser('c-rev', 'go', 100), casst('c-rev', 'm-r', 101), ccost('c-rev', 0))"
}

c_R19_AC1() {
  begin R19.AC1; start_mock
  R19_EP=$(ep "$M_PORT"); r19_sessions
  r19_close
  eq "bin/factory close exits 0" "$RC" 0
  eq "one line names t-impl, idle with an open session" "$(r19_said t-impl)" 1
  eq "one line names t-spec, working with an open session" "$(r19_said t-spec)" 1
  eq "none names t-rev: its newest file has ended, an older open file is nobody's" "$(grep -c 't-rev' "$SCRATCH/err" || true)" 0
  eq "none names t-pi, which is not a Claude Code agent" "$(grep -c 't-pi' "$SCRATCH/err" || true)" 0
  lacks "Herdr answered: no line says it could not be asked" "$(cat "$SCRATCH/err")" "Herdr could not be asked which agents run"
  has "the line says how the cost reaches the export" "$(cat "$SCRATCH/err")" \
    "close: t-impl has a Claude Code session still open: its cost reaches the export after the agent is stopped (bin/factory agents remove t-impl) and factory close runs again with --remove-merged"
  end_crit
}

c_R19_AC2() {
  begin R19.AC2; start_mock
  R19_EP=$(ep "$M_PORT"); r19_sessions
  r19_close
  eq "the first run names t-impl" "$(r19_said t-impl)" 1
  # an agent that Herdr no longer lists and whose session is still open (killed hard: no cost-state line)
  r19_list t-spec:working t-rev:idle t-pi:idle
  r19_close
  eq "t-impl no longer listed, its session still open: no line names it" "$(grep -c 't-impl' "$SCRATCH/err" || true)" 0
  rs "cput('c-impl', ccost('c-impl', 0.75))"
  r19_close --remove-merged
  eq "the run after t-impl was stopped exits 0" "$RC" 0
  eq "it names t-spec, which still runs" "$(r19_said t-spec)" 1
  eq "and no longer names t-impl, which Herdr does not list" "$(grep -c 't-impl' "$SCRATCH/err" || true)" 0
  end_crit
}

c_R19_AC3() {
  begin R19.AC3; start_mock
  R19_EP=$(ep "$M_PORT"); r19_sessions
  r19_close
  eq "the first run exits 0" "$RC" 0
  eq "no cost point of t-impl in the export of the first run" \
    "$(mq "print([at(p).get('agent.name') for m, d, p in pts(COST) if at(p).get('agent.name') == 't-impl'])")" "[]"
  local n
  n=$(nreq "$M_DIR")
  rs "cput('c-impl', ccost('c-impl', 0.75))"
  r19_list t-spec:working t-rev:idle t-pi:idle
  r19_close --remove-merged
  eq "the second run exits 0" "$RC" 0
  eq "one cost point of 0.75, of t-impl, in its export" \
    "$(FROM=$n mq "print([(round(p['asDouble'], 6), at(p)['agent.name']) for m, d, p in pts(COST) if at(p).get('agent.name') == 't-impl'])")" "[(0.75, 't-impl')]"
  end_crit
}

c_R19_AC4() {
  begin R19.AC4; start_mock
  R19_EP=""; r19_sessions
  r19_close
  eq "no endpoint: bin/factory close exits 0" "$RC" 0
  eq "no line names t-impl" "$(r19_said t-impl)" 0
  eq "no line names t-spec" "$(r19_said t-spec)" 0
  R19_EP=$(ep "$M_PORT")
  r19_close
  eq "contrast, the endpoint set: the line names t-impl" "$(r19_said t-impl)" 1
  eq "contrast, the endpoint set: the line names t-spec" "$(r19_said t-spec)" 1
  end_crit
}

R19_COULD_NOT="close: Herdr could not be asked which agents run: the cost of sessions still running may be missing from the export"
# r19_unknown: the checks of R19.AC5, whose runs R19.AC7 reads for their status. It needs a product.
r19_unknown() {
  r19_team t-impl:claude
  r19_herdr
  r19_list t-impl:idle
  R19_HERDR=""; r19_close
  r19_unknown_rc="$RC"
  eq "outside Herdr, with t-impl recorded: the line says Herdr could not be asked, once" \
    "$(grep -cxF "$R19_COULD_NOT" "$SCRATCH/err" || true)" 1
  eq "and no line says that a session is still open" "$(r19_said t-impl)" 0
  R19_HERDR=1; : > "$SCRATCH/herdr-fail"; r19_close
  r19_unknown_rc="$r19_unknown_rc $RC"
  eq "in Herdr, whose agent list fails: the same line, once" "$(grep -cxF "$R19_COULD_NOT" "$SCRATCH/err" || true)" 1
  eq "and no line says that a session is still open" "$(r19_said t-impl)" 0
  rm -f "$SCRATCH/herdr-fail"
  r19_team t-impl:pi
  R19_HERDR=""; r19_close
  eq "contrast: t-impl is a pi agent, outside Herdr: no such line" "$(grep -cF "Herdr could not be asked" "$SCRATCH/err" || true)" 0
  R19_HERDR=1
}

c_R19_AC5() {
  begin R19.AC5; start_mock
  R19_EP=$(ep "$M_PORT"); r19_product; r19_unknown
  end_crit
}

c_R19_AC7() {
  begin R19.AC7; start_mock
  R19_EP=$(ep "$M_PORT"); r19_sessions
  r19_close
  eq "the run of R19.AC1 exits 0" "$RC" 0
  rs "cput('c-impl', ccost('c-impl', 0.75))"
  r19_list t-spec:working t-rev:idle t-pi:idle
  r19_close --remove-merged
  eq "the run of R19.AC2 exits 0" "$RC" 0
  r19_unknown
  eq "the two runs of R19.AC5 exit 0" "$r19_unknown_rc" "0 0"
  end_crit
}

c_R19_AC8() {
  begin R19.AC8
  eq "one sentence of step 6 of SKILL.md names bin/factory close, a session still open, the export of the second run and bin/factory agents remove" \
    "$(python3 -B -c '
import sys
items = [l for l in open(sys.argv[1], encoding="utf-8").read().splitlines() if l.startswith("6. Close the round.")]
needles = ("bin/factory close", "still open", "the export of the second run", "bin/factory agents remove")
print(len(items), any(all(n in s for n in needles) for i in items for s in i.split(". ")))' "$SKILL/SKILL.md")" "1 True"
  RC=0; "$F/bin/factory" close --help > "$SCRATCH/out" 2> "$SCRATCH/err" || RC=$?
  eq "bin/factory close --help exits 0" "$RC" 0
  has "its help says that open Claude Code sessions are named" "$(tr -s ' \n' '  ' < "$SCRATCH/out")" "open Claude Code sessions"
  has "its help says that the cost reaches the export of the second run" "$(tr -s ' \n' '  ' < "$SCRATCH/out")" "reaches the export of the second run"
  end_crit
}

c_R19_AC6() {
  begin R19.AC6; start_mock
  R19_EP=$(ep "$M_PORT"); r19_sessions
  r19_close
  rs "cput('c-impl', ccost('c-impl', 0.75))"
  r19_list t-spec:working t-rev:idle t-pi:idle
  r19_close --remove-merged
  eq "Herdr was asked, by calls that the stand-in recorded" "$([ -s "$SCRATCH/herdr-calls" ] && echo yes || echo no)" yes
  eq "no call is an agent prompt" "$(grep -c '^agent prompt' "$SCRATCH/herdr-calls" || true)" 0
  eq "every call is agent list" "$(grep -vc '^agent list$' "$SCRATCH/herdr-calls" || true)" 0
  end_crit
}

# ================================================================ the whole file

run_criterion() {
  local fn
  fn="c_$(printf '%s' "$1" | tr '.' '_')"
  if type "$fn" > /dev/null 2>&1; then "$fn"; else begin "$1"; fail "$(nm "the checks of this criterion are not written")"; end_crit; fi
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
  if [ "$HELD_N" -eq 116 ] && [ -z "$missing" ]; then
    pass "every criterion of factory-metrics-and-lifecycle holds (116)"
  else
    fail "every criterion of factory-metrics-and-lifecycle holds (116)" "held: $HELD_N" "missing:$missing"
  fi
fi
finish
