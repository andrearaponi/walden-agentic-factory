#!/usr/bin/env bash
# telemetry.test.sh — bin/telemetry.py: the exporter of the spool to an OTLP/HTTP collector.
#
#   tests/telemetry.test.sh                 every criterion of otel-core-and-exporter
#   tests/telemetry.test.sh R2.AC8 R4.AC3   only those criteria
#
# Each criterion has one function that makes its own scratch factory, its own mock
# collectors (tests/mock-collector.py, on 127.0.0.1) and its own spool, so it runs alone.
# Every check of a criterion ends its name with "(otel-core-and-exporter <criterion>)", and
# a criterion that ran at least one check, none of which failed, ends with the line
# "criterion holds (otel-core-and-exporter <criterion>)". Nothing imports scripts/telemetry.py.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"

# What the person who runs the tests has in the environment must not reach the script.
for v in $(env | sed -n 's/^\(OTEL_[A-Za-z0-9_]*\)=.*/\1/p') FACTORY_OTEL_CAPTURE \
  HERDR_ENV http_proxy https_proxy HTTP_PROXY HTTPS_PROXY ALL_PROXY all_proxy; do
  unset "$v"
done
export no_proxy=127.0.0.1 NO_PROXY=127.0.0.1 PYTHONDONTWRITEBYTECODE=1

CRITERIA=" R1.AC1 R1.AC2 R1.AC3 R1.AC4 R1.AC5 R1.AC6 R1.AC7 \
R2.AC1 R2.AC2 R2.AC3 R2.AC4 R2.AC5 R2.AC6 R2.AC7 R2.AC8 R2.AC9 R2.AC10 R2.AC11 R2.AC12 R2.AC13 R2.AC14 R2.AC15 R2.AC16 R2.AC17 \
R3.AC1 R3.AC2 R3.AC3 R3.AC4 R3.AC5 R3.AC6 R3.AC7 R3.AC8 \
R4.AC1 R4.AC2 R4.AC3 R4.AC4 R4.AC5 R4.AC6 R4.AC7 R4.AC8 R4.AC9 R4.AC10 R4.AC11 R4.AC12 R4.AC13 R4.AC14 R4.AC15 R4.AC16 R4.AC17 R4.AC18 \
R5.AC1 R5.AC2 R5.AC3 R5.AC4 R5.AC5 R5.AC6 R5.AC7 R5.AC8 R5.AC9 R5.AC10 \
R6.AC1 R6.AC2 R6.AC3 R6.AC4 R6.AC5 \
R7.AC1 R7.AC2 R7.AC3 R7.AC4 R7.AC5 R7.AC6 R7.AC7 R7.AC8 R7.AC9 R7.AC10 R7.AC11 R7.AC12 \
R8.AC1 R8.AC2 R8.AC3 R8.AC4 R8.AC5 "
CUR=""; B_PASSED=0; B_FAILED=0; HELD=""; HELD_N=0
M_DIR=""; M_PORT=""; M_PID=""; MOCKN=0; TF=""; RC=0; F2=""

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
  MOCKN=0; TF=""; F2=""
  : > "$SCRATCH/allout"
}

# end_crit: the closing line of the criterion.
end_crit() {
  stop_bg
  if [ "$PASSED" -gt "$B_PASSED" ] && [ "$FAILED" -eq "$B_FAILED" ]; then
    pass "criterion holds (otel-core-and-exporter $CUR)"
    HELD="$HELD $CUR"; HELD_N=$((HELD_N + 1))
  else
    fail "criterion holds (otel-core-and-exporter $CUR)" "checks run: $((PASSED - B_PASSED)), failed: $((FAILED - B_FAILED))"
  fi
}

nm() { printf '%s (otel-core-and-exporter %s)' "$1" "$CUR"; }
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
# closed_port: sets CLOSED to a port nobody listens on (the port of a mock that was stopped).
closed_port() {
  start_mock
  CLOSED=$M_PORT
  kill -KILL "$M_PID" 2> /dev/null
  wait "$M_PID" 2> /dev/null
}
ep() { printf 'OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:%s' "$1"; }
nreq() { if [ -f "$1/requests.jsonl" ]; then wc -l < "$1/requests.jsonl" | tr -d ' '; else echo 0; fi; }
# wait_spans <mock folder> <names>: until the spans received are named so, as names() joins them. A daemon
# samples when it starts, so its first request can be a metrics one: a count of requests says nothing.
wait_spans() {
  local n=0
  while [ "$(q "$1" 'print(names())')" != "$2" ]; do
    n=$((n + 1))
    if [ "$n" -gt 200 ]; then return 1; fi
    sleep 0.05
  done
}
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
def A(x): return {a["key"]: a["value"] for a in x.get("attributes", [])}
def resources(path="/v1/traces"):
    top = {"/v1/traces": "resourceSpans", "/v1/logs": "resourceLogs", "/v1/metrics": "resourceMetrics"}[path]
    return [x["resource"]["attributes"] for r in reqs(path) for x in (r["body"] or {}).get(top, [])]
def names(): return ",".join(s["name"] for s in spans())
T = "\n".join(r["text"] for r in R)
'
# q <mock folder> <python code>: runs the code with the requests of the mock loaded.
# FROM=<n> q ... looks only at the requests after the n first.
q() { local d=$1 code=$2; shift 2; python3 -B -c "$PRE
$code" "$d" "$@" 2>&1; }

# ---------------------------------------------------------------- the factory and its spool

spool_file() { printf '%s/state/telemetry/events.jsonl' "${TF:-$F}"; }
put() { mkdir -p "${TF:-$F}/state/telemetry"; printf '%s\n' "$1" >> "$(spool_file)"; }
span() { put "{\"kind\":\"span\",\"name\":\"$1\",\"start\":1764843000,\"end\":1764843001${2:-}}"; }   # <name> [extra fields]
spans() { local n; for n in "$@"; do span "$n"; done; }
# pyput <python code>: the code calls put(record) for each record it appends to the spool.
pyput() {
  mkdir -p "${TF:-$F}/state/telemetry"
  python3 -B -c "import json, sys
_spool = open(sys.argv[1], 'a', encoding='utf-8')
def put(r): _spool.write(json.dumps(r) + '\n')
$1
_spool.close()" "$(spool_file)"
}
# mkfactory <folder> <round name>: another factory in \$SCRATCH/<folder>/factory, in \$F2.
mkfactory() {
  ensure_factory_bin
  F2="$SCRATCH/$1/factory"
  if ! "$FACTORY_BIN" init "$F2" --skill "$SKILL" --name "$2" --prefix t > "$SCRATCH/init2.out" 2>&1; then
    fail "$(nm "factory init makes a second factory")" "$(cat "$SCRATCH/init2.out")"
  fi
}
round_of() { sed -n 's/^ROUND="\(.*\)"$/\1/p' "$1/factory.env"; }
# rid <factory real path> <round>, tid <round id> [<item>]: the identifiers, from the design.
rid() { python3 -B -c 'import hashlib, sys
print(hashlib.sha256(("walden-agentic-factory/round\0" + sys.argv[1] + "\0" + sys.argv[2]).encode()).hexdigest()[:16])' "$1" "$2"; }
tid() { python3 -B -c 'import hashlib, sys
s = "trace\0" + sys.argv[1] + ("\0" + sys.argv[2] if len(sys.argv) > 2 else "")
print(hashlib.sha256(s.encode()).hexdigest()[:32])' "$@"; }
now() { python3 -B -c 'import time; print("%.3f" % time.time())'; }

# tel [VAR=value ...] -- <arguments>: runs the factory's bin/telemetry.py with those variables
# in its environment. $RC is its status, $SCRATCH/out and $SCRATCH/err what it printed.
tel() {
  local -a e=()
  while [ $# -gt 0 ] && [ "$1" != "--" ]; do e+=("$1"); shift; done
  shift
  RC=0
  env ${e[@]+"${e[@]}"} "${TF:-$F}/bin/telemetry.py" "$@" > "$SCRATCH/out" 2> "$SCRATCH/err" || RC=$?
  cat "$SCRATCH/out" "$SCRATCH/err" >> "$SCRATCH/allout"
}
OUT() { cat "$SCRATCH/out"; }
ERR() { cat "$SCRATCH/err"; }
track_daemon() { local pid; pid=$(cat "${TF:-$F}/state/telemetry/daemon.pid" 2> /dev/null); BG_PIDS="$BG_PIDS $pid"; DPID=$pid; }
# procs <extra needle>: the lines of ps that hold the factory's bin/telemetry.py and the needle.
procs() {
  ps -Aww -o pid=,command= | NEEDLE="${TF:-$F}/bin/telemetry.py" EXTRA="${1:-}" python3 -B -c '
import os, sys
needle, extra = os.environ["NEEDLE"], os.environ["EXTRA"]
for line in sys.stdin:
    if needle in line and extra in line:
        print(line.rstrip())'
}
state_listing() {   # the files of state/telemetry with size and checksum, or "absent"
  local d="${TF:-$F}/state/telemetry" f
  if [ ! -d "$d" ]; then echo absent; return; fi
  (cd "$d" && find . -type f | sort | while read -r f; do printf '%s %s %s\n' "$f" "$(wc -c < "$f" | tr -d ' ')" "$(cksum < "$f")"; done)
}

# ================================================================ R1

c_R1_AC1() {
  begin R1.AC1; start_mock
  spans a b
  tel -- --once
  eq "disabled --once exits 0" "$RC" 0
  eq "disabled --once sends no request" "$(nreq "$M_DIR")" 0
  tel "$(ep "$M_PORT")" -- --once
  eq "contrast: the same spool is sent when enabled" "$(q "$M_DIR" 'print(names())')" "a,b"
  end_crit
}

c_R1_AC2() {
  begin R1.AC2; start_mock
  spans a b
  tel "$(ep "$M_PORT")" -- --once
  spans c
  local before after
  before=$(state_listing)
  has "the listing is not empty (enabled run left files)" "$before" "cursors.json"
  tel -- --once
  after=$(state_listing); eq "--once leaves state/telemetry as it was" "$after" "$before"
  tel -- --daemon
  after=$(state_listing); eq "--daemon leaves state/telemetry as it was" "$after" "$before"
  tel -- --status
  after=$(state_listing); eq "--status leaves state/telemetry as it was" "$after" "$before"
  mkfactory second two
  TF=$F2
  tel -- --once; tel -- --daemon; tel -- --status
  eq "no state/telemetry is created in a factory that had none" "$(state_listing)" absent
  TF=""
  end_crit
}

c_R1_AC3() {
  begin R1.AC3
  tel -- --daemon
  eq "--daemon exits 0" "$RC" 0
  eq "no process of the factory's bin/telemetry.py" "$(procs | wc -l | tr -d ' ')" 0
  eq "no daemon.pid" "$(ls "$F/state/telemetry/daemon.pid" 2> /dev/null)" ""
  end_crit
}

c_R1_AC4() {
  begin R1.AC4
  tel -- --status
  eq "--status exits 0" "$RC" 0
  has "a line says disabled" "$(OUT)" "disabled"
  tel "$(ep 1)" OTEL_SDK_DISABLED=true -- --status
  eq "--status with OTEL_SDK_DISABLED exits 0" "$RC" 0
  has "a line says disabled with OTEL_SDK_DISABLED" "$(OUT)" "disabled"
  end_crit
}

c_R1_AC5() {
  begin R1.AC5; start_mock
  spans a b
  tel "$(ep "$M_PORT")" OTEL_SDK_DISABLED=TRUE -- --once
  eq "TRUE sends nothing" "$(nreq "$M_DIR")" 0
  tel "$(ep "$M_PORT")" OTEL_SDK_DISABLED=true -- --once
  eq "true sends nothing" "$(nreq "$M_DIR")" 0
  tel "$(ep "$M_PORT")" OTEL_SDK_DISABLED=false -- --once
  eq "false sends the spans" "$(q "$M_DIR" 'print(names())')" "a,b"
  end_crit
}

c_R1_AC6() {
  begin R1.AC6
  start_mock; local a_dir=$M_DIR a_port=$M_PORT
  start_mock; local b_dir=$M_DIR b_port=$M_PORT
  printf 'OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:%s"\n' "$a_port" >> "$F/factory.env"
  spans s1 s2
  tel "$(ep "$b_port")" -- --once
  eq "the environment's collector receives the spans" "$(q "$b_dir" 'print(names())')" "s1,s2"
  eq "the collector of factory.env receives nothing" "$(nreq "$a_dir")" 0
  spans s3
  tel OTEL_EXPORTER_OTLP_ENDPOINT= -- --once
  eq "an empty endpoint in the environment exits 0" "$RC" 0
  eq "an empty endpoint in the environment does not fall back to factory.env" "$(nreq "$a_dir")" 0
  eq "an empty endpoint sends nothing to the other collector either" "$(nreq "$b_dir")" 1
  tel -- --once
  eq "contrast: without the variable, factory.env is used and the pending span is sent" "$(q "$a_dir" 'print(names())')" "s3"
  end_crit
}

c_R1_AC7() {
  begin R1.AC7; start_mock
  printf 'OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:%s"\n' "$M_PORT" >> "$F/factory.env"
  spans s1 s2
  tel -- --once
  eq "--once exits 0" "$RC" 0
  eq "factory.env gives the endpoint" "$(q "$M_DIR" 'print(names())')" "s1,s2"
  end_crit
}

# ================================================================ R2

c_R2_AC1() {
  begin R2.AC1; start_mock
  spans alpha beta
  tel "$(ep "$M_PORT")" -- --once
  eq "one request" "$(nreq "$M_DIR")" 1
  eq "POST /v1/traces with Content-Type application/json" "$(q "$M_DIR" 'r = R[0]; print(r["method"], r["path"], r["headers"]["content-type"])')" "POST /v1/traces application/json"
  eq "resourceSpans holds the spans written" "$(q "$M_DIR" 'print("resourceSpans" in R[0]["body"], names())')" "True alpha,beta"
  end_crit
}

c_R2_AC2() {
  begin R2.AC2; start_mock
  put '{"kind":"log","time":1764843002,"body":"first log"}'
  put '{"kind":"log","time":1764843003,"body":"second log"}'
  tel "$(ep "$M_PORT")" -- --once
  eq "POST /v1/logs" "$(q "$M_DIR" 'print(len(R), R[0]["method"], R[0]["path"])')" "1 POST /v1/logs"
  eq "resourceLogs holds both bodies" "$(q "$M_DIR" 'print("resourceLogs" in R[0]["body"], ",".join(l["body"]["stringValue"] for l in logs()))')" "True first log,second log"
  end_crit
}

c_R2_AC3() {
  begin R2.AC3; start_mock
  put '{"kind":"metric","name":"factory.items","time":1764843003,"value":3}'
  put '{"kind":"metric","name":"factory.agents","time":1764843003,"value":2}'
  tel "$(ep "$M_PORT")" -- --once
  eq "POST /v1/metrics" "$(q "$M_DIR" 'print(len(R), R[0]["method"], R[0]["path"])')" "1 POST /v1/metrics"
  eq "resourceMetrics holds both names" "$(q "$M_DIR" 'print("resourceMetrics" in R[0]["body"], ",".join(m["name"] for m in metrics()))')" "True factory.items,factory.agents"
  end_crit
}

c_R2_AC4() {
  begin R2.AC4; start_mock
  local n
  n=$(nreq "$M_DIR"); span p1
  tel OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:$M_PORT/" -- --once
  eq "an endpoint ending with / gives /v1/traces" "$(FROM=$n q "$M_DIR" 'print(R[0]["path"])')" "/v1/traces"
  n=$(nreq "$M_DIR"); span p2
  tel OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:$M_PORT/otlp" -- --once
  eq "an endpoint with a path gives /otlp/v1/traces" "$(FROM=$n q "$M_DIR" 'print(R[0]["path"])')" "/otlp/v1/traces"
  n=$(nreq "$M_DIR"); span p3
  tel OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:$M_PORT/otlp/" -- --once
  eq "a path ending with / gives /otlp/v1/traces" "$(FROM=$n q "$M_DIR" 'print(R[0]["path"])')" "/otlp/v1/traces"
  end_crit
}

c_R2_AC5() {
  begin R2.AC5; start_mock
  local n
  n=$(nreq "$M_DIR"); span g1
  tel "$(ep "$M_PORT")" -- --once
  eq "unset: Content-Encoding gzip, body compressed, mock decoded it" "$(FROM=$n q "$M_DIR" 'r = R[0]; print(r["headers"].get("content-encoding"), r["raw_is_json"], "resourceSpans" in r["body"])')" "gzip False True"
  n=$(nreq "$M_DIR"); span g2
  tel "$(ep "$M_PORT")" OTEL_EXPORTER_OTLP_COMPRESSION=gzip -- --once
  eq "gzip: Content-Encoding gzip, body compressed, mock decoded it" "$(FROM=$n q "$M_DIR" 'r = R[0]; print(r["headers"].get("content-encoding"), r["raw_is_json"], "resourceSpans" in r["body"])')" "gzip False True"
  end_crit
}

c_R2_AC6() {
  begin R2.AC6; start_mock
  span n1
  tel "$(ep "$M_PORT")" OTEL_EXPORTER_OTLP_COMPRESSION=none -- --once
  eq "no Content-Encoding, raw body is JSON" "$(q "$M_DIR" 'r = R[0]; print(r["headers"].get("content-encoding"), r["raw_is_json"], "resourceSpans" in r["body"])')" "None True True"
  end_crit
}

c_R2_AC7() {
  begin R2.AC7; start_mock
  spans h1
  tel "$(ep "$M_PORT")" OTEL_EXPORTER_OTLP_HEADERS=x-one=a%20b,x-two=c -- --once
  spans h2
  tel "$(ep "$M_PORT")" OTEL_EXPORTER_OTLP_HEADERS=x-one=a%20b,x-two=c -- --once
  eq "two requests" "$(nreq "$M_DIR")" 2
  eq "every request has x-one: a b and x-two: c" "$(q "$M_DIR" 'print(all(r["headers"].get("x-one") == "a b" and r["headers"].get("x-two") == "c" for r in R))')" "True"
  eq "service.name is untouched by a short header value" "$(q "$M_DIR" 'print(",".join(A({"attributes": a})["service.name"]["stringValue"] for a in resources()))')" "walden-agentic-factory,walden-agentic-factory"
  end_crit
}

c_R2_AC8() {
  begin R2.AC8; start_mock
  answer "$M_DIR" "200 5000"
  spans slow
  local t0 t1
  t0=$(now)
  tel "$(ep "$M_PORT")" OTEL_EXPORTER_OTLP_TIMEOUT=500 -- --once
  t1=$(now)
  eq "--once exits 1" "$RC" 1
  eq "the run ended in under 4 seconds" "$(awk -v a="$t0" -v b="$t1" 'BEGIN { print (b - a < 4) ? "yes" : "no" }')" yes
  eq "the request reached the collector" "$(q "$M_DIR" 'print(len(R), R[0]["path"])')" "1 /v1/traces"
  has "standard error names the signal" "$(ERR)" "traces"
  has "standard error says timed out" "$(ERR)" "timed out"
  end_crit
}

c_R2_AC9() {
  begin R2.AC9; start_mock
  local code='print(",".join(str([k["key"] for k in a].count("service.name")) + ":" + A({"attributes": a})["service.name"]["stringValue"] for a in resources()))'
  spans r1
  tel "$(ep "$M_PORT")" OTEL_SERVICE_NAME=chosen-name -- --once
  eq "OTEL_SERVICE_NAME gives service.name, once" "$(FROM=0 q "$M_DIR" "$code")" "1:chosen-name"
  local n; n=$(nreq "$M_DIR"); spans r2
  tel "$(ep "$M_PORT")" -- --once
  eq "unset gives walden-agentic-factory, once" "$(FROM=$n q "$M_DIR" "$code")" "1:walden-agentic-factory"
  n=$(nreq "$M_DIR"); spans r3
  tel "$(ep "$M_PORT")" OTEL_SERVICE_NAME= -- --once
  eq "empty gives walden-agentic-factory, once" "$(FROM=$n q "$M_DIR" "$code")" "1:walden-agentic-factory"
  end_crit
}

c_R2_AC10() {
  begin R2.AC10; start_mock
  local code='a = resources()[0]; d = A({"attributes": a}); print(d["deployment.environment"]["stringValue"], d["team"]["stringValue"], [k["key"] for k in a].count("service.name"), d["service.name"]["stringValue"])'
  local attrs="deployment.environment=test,team=a%2Cb,service.name=ignored"
  spans r1
  tel "$(ep "$M_PORT")" OTEL_RESOURCE_ATTRIBUTES="$attrs" OTEL_SERVICE_NAME=chosen -- --once
  eq "pairs added, OTEL_SERVICE_NAME wins" "$(q "$M_DIR" "$code")" "test a,b 1 chosen"
  local n; n=$(nreq "$M_DIR"); spans r2
  tel "$(ep "$M_PORT")" OTEL_RESOURCE_ATTRIBUTES="$attrs" -- --once
  eq "without OTEL_SERVICE_NAME the service.name pair counts" "$(FROM=$n q "$M_DIR" "$code")" "test a,b 1 ignored"
  end_crit
}

c_R2_AC11() {
  begin R2.AC11; start_mock
  local want; want=$(rid "$F" "$(round_of "$F")")
  local code='print(A({"attributes": resources()[0]})["factory.round.id"]["stringValue"])'
  spans r1
  tel "$(ep "$M_PORT")" -- --once
  eq "factory.round.id is the round identifier" "$(q "$M_DIR" "$code")" "$want"
  local n; n=$(nreq "$M_DIR"); spans r2
  tel "$(ep "$M_PORT")" OTEL_RESOURCE_ATTRIBUTES=factory.round.id=forged -- --once
  eq "a pair of OTEL_RESOURCE_ATTRIBUTES cannot replace it" "$(FROM=$n q "$M_DIR" "$code")" "$want"
  end_crit
}

# skill_version: the version that SKILL.md declares.
skill_version() { sed -n 's/^  version: *"\([0-9][0-9.]*\)" *$/\1/p' "$SKILL/SKILL.md" | head -n 1; }
# res <key> [...]: key=value of the resource of the first request of $M_DIR (FROM applies), "absent" for none.
res() {
  q "$M_DIR" "d = A({'attributes': resources()[0]})
print(' '.join(k + '=' + d.get(k, {}).get('stringValue', 'absent') for k in sys.argv[2:]))" "$@"
}
# origin <product-commit text>: a state/origin as factory init writes it.
origin() {
  mkdir -p "$F/state"
  printf '%s\n' "skill: $(skill_version)" "product: $SCRATCH/the-product" "product-commit: $1" "made: 2026-12-05 11:00" > "$F/state/origin"
}

c_R2_AC12() {
  begin R2.AC12; start_mock
  local v; v=$(skill_version)
  eq "SKILL.md declares a version" "$([ -n "$v" ] && echo yes || echo no)" yes
  spans r1
  tel "$(ep "$M_PORT")" -- --once
  eq "service.version is the version of SKILL.md" "$(res service.version)" "service.version=$v"
  end_crit
}

c_R2_AC13() {
  begin R2.AC13; start_mock
  local v; v=$(skill_version)
  spans r1
  tel "$(ep "$M_PORT")" -- --once
  eq "the three attributes of the SDK" "$(res telemetry.sdk.name telemetry.sdk.language telemetry.sdk.version)" \
    "telemetry.sdk.name=walden-agentic-factory telemetry.sdk.language=python telemetry.sdk.version=$v"
  end_crit
}

c_R2_AC14() {
  begin R2.AC14; start_mock
  local n
  spans r1
  tel "$(ep "$M_PORT")" -- --once
  eq "no pairs: local" "$(res deployment.environment.name)" "deployment.environment.name=local"
  n=$(nreq "$M_DIR"); spans r2
  tel "$(ep "$M_PORT")" OTEL_RESOURCE_ATTRIBUTES=deployment.environment.name=staging -- --once
  eq "a pair names the environment" "$(FROM=$n res deployment.environment.name)" "deployment.environment.name=staging"
  n=$(nreq "$M_DIR"); spans r3
  tel "$(ep "$M_PORT")" OTEL_RESOURCE_ATTRIBUTES=deployment.environment=test -- --once
  eq "the old key is kept, and no .name is added" "$(FROM=$n res deployment.environment deployment.environment.name)" \
    "deployment.environment=test deployment.environment.name=absent"
  end_crit
}

# expected_os, expected_arch: os.type and host.arch of this machine, by the design's table.
expected_os() { uname -s | tr '[:upper:]' '[:lower:]'; }
expected_arch() {
  local m; m=$(uname -m)
  case $m in
    x86_64 | amd64) echo amd64 ;;
    aarch64 | arm64) echo arm64 ;;
    i386 | i686 | x86) echo x86 ;;
    armv7l) echo arm32 ;;
    ppc64 | ppc64le) echo ppc64 ;;
    *) printf '%s\n' "$m" | tr '[:upper:]' '[:lower:]' ;;
  esac
}

c_R2_AC15() {
  begin R2.AC15; start_mock
  spans r1
  tel "$(ep "$M_PORT")" -- --once
  eq "os.type and host.arch of this machine" "$(res os.type host.arch)" "os.type=$(expected_os) host.arch=$(expected_arch)"
  end_crit
}

c_R2_AC16() {
  begin R2.AC16; start_mock
  local n
  origin "e2e6cd9, with changes that are not committed"
  spans r1
  tel "$(ep "$M_PORT")" -- --once
  eq "a comma after the word: the word only" "$(res factory.base_commit)" "factory.base_commit=e2e6cd9"
  n=$(nreq "$M_DIR"); spans r2
  origin "e2e6cd9 of $SCRATCH/outer, the repository that it is in"
  tel "$(ep "$M_PORT")" -- --once
  eq "a repository that it is in: the word only" "$(FROM=$n res factory.base_commit)" "factory.base_commit=e2e6cd9"
  eq "its path is in no body" "$(FROM=$n q "$M_DIR" 'print(sys.argv[2] in T)' "$SCRATCH/outer")" "False"
  n=$(nreq "$M_DIR"); spans r3
  origin "not a repository"
  tel "$(ep "$M_PORT")" -- --once
  eq "not a repository: exit 0" "$RC" 0
  eq "not a repository: no factory.base_commit" "$(FROM=$n res factory.base_commit)" "factory.base_commit=absent"
  n=$(nreq "$M_DIR"); spans r4
  rm -f "$F/state/origin"
  tel "$(ep "$M_PORT")" -- --once
  eq "no state/origin: exit 0" "$RC" 0
  eq "no state/origin: no factory.base_commit" "$(FROM=$n res factory.base_commit)" "factory.base_commit=absent"
  end_crit
}

c_R2_AC17() {
  begin R2.AC17; start_mock
  local n without
  local code='d = A({"attributes": resources()[0]})
print(" ".join(k + "=" + d.get(k, {}).get("stringValue", "absent") for k in
  ("telemetry.sdk.name", "telemetry.sdk.language", "telemetry.sdk.version", "deployment.environment.name", "host.arch", "factory.base_commit")))'
  origin "e2e6cd9"
  spans r1
  tel "$(ep "$M_PORT")" -- --once
  without=$(q "$M_DIR" "$code")
  has "without pairs the others are there" "$without" "factory.base_commit=e2e6cd9"
  n=$(nreq "$M_DIR"); spans r2
  tel "$(ep "$M_PORT")" OTEL_RESOURCE_ATTRIBUTES=service.version=9.9.9,os.type=plan9 -- --once
  eq "the pairs replace the computed attributes" "$(FROM=$n res service.version os.type)" "service.version=9.9.9 os.type=plan9"
  eq "the others are as without them" "$(FROM=$n q "$M_DIR" "$code")" "$without"
  end_crit
}

# ================================================================ R3

c_R3_AC1() {
  begin R3.AC1; start_mock
  ln -s "$F" "$SCRATCH/link"
  local code='print(A({"attributes": resources()[0]})["factory.round.id"]["stringValue"])'
  spans r1
  tel "$(ep "$M_PORT")" -- --once
  local first; first=$(q "$M_DIR" "$code")
  local n; n=$(nreq "$M_DIR"); spans r2
  RC=0
  env "$(ep "$M_PORT")" "$SCRATCH/link/bin/telemetry.py" --once > "$SCRATCH/out" 2> "$SCRATCH/err" || RC=$?
  eq "the run through the link exits 0" "$RC" 0
  eq "the two factory.round.id are equal" "$(FROM=$n q "$M_DIR" "$code")" "$first"
  eq "and are the round identifier of the real path" "$first" "$(rid "$F" "$(round_of "$F")")"
  end_crit
}

c_R3_AC2() {
  begin R3.AC2; start_mock
  mkfactory other "$(round_of "$F")"
  local code='print(A({"attributes": resources()[0]})["factory.round.id"]["stringValue"])'
  spans r1
  tel "$(ep "$M_PORT")" -- --once
  local one; one=$(q "$M_DIR" "$code")
  local n; n=$(nreq "$M_DIR")
  TF=$F2; spans r2
  tel "$(ep "$M_PORT")" -- --once
  TF=""
  local two; two=$(FROM=$n q "$M_DIR" "$code")
  eq "the same ROUND gives two different identifiers" "$([ "$one" != "$two" ] && echo different || echo same)" different
  eq "the first is the test's own hash" "$one" "$(rid "$F" "$(round_of "$F")")"
  eq "the second is the test's own hash" "$two" "$(rid "$F2" "$(round_of "$F2")")"
  end_crit
}

c_R3_AC3() {
  begin R3.AC3; start_mock
  mkfactory quokka-zebra-meadow pelican-round
  TF=$F2; spans r1
  tel "$(ep "$M_PORT")" -- --once
  TF=""
  local id; id=$(q "$M_DIR" 'print(A({"attributes": resources()[0]})["factory.round.id"]["stringValue"])')
  eq "the identifier is 16 lowercase hex characters" "$(printf '%s' "$id" | grep -c -E '^[0-9a-f]{16}$')" 1
  lacks "no folder name of the path" "$id" "quokka-zebra-meadow"
  lacks "no part of the round name" "$id" "pelican-round"
  lacks "no word of the path" "$id" "factory"
  lacks "no slash" "$id" "/"
  end_crit
}

c_R3_AC4() {
  begin R3.AC4; start_mock
  local r; r=$(rid "$F" "$(round_of "$F")")
  local code='print(",".join(s["name"] + "=" + s["traceId"] for s in spans()))'
  span a1 ',"item":"A"'
  tel "$(ep "$M_PORT")" -- --once
  local n; n=$(nreq "$M_DIR")
  span a2 ',"item":"A"'; span b1 ',"item":"B"'
  tel "$(ep "$M_PORT")" -- --once
  local ta tb; ta=$(tid "$r" A); tb=$(tid "$r" B)
  eq "item A: the same traceId in two runs, the test's own" "$(q "$M_DIR" "$code")" "a1=$ta,a2=$ta,b1=$tb"
  eq "item B has another traceId" "$([ "$ta" != "$tb" ] && echo different || echo same)" different
  eq "the second run sent a2 and b1 only" "$(FROM=$n q "$M_DIR" 'print(names())')" "a2,b1"
  end_crit
}

c_R3_AC5() {
  begin R3.AC5; start_mock
  local r; r=$(rid "$F" "$(round_of "$F")")
  span n1
  tel "$(ep "$M_PORT")" -- --once
  span n2 ',"item":""'; span a1 ',"item":"A"'
  tel "$(ep "$M_PORT")" -- --once
  local tr ta; tr=$(tid "$r"); ta=$(tid "$r" A)
  eq "no item and an empty item: the round's traceId" "$(q "$M_DIR" 'print(",".join(s["name"] + "=" + s["traceId"] for s in spans()))')" "n1=$tr,n2=$tr,a1=$ta"
  eq "the round's differs from an item's" "$([ "$tr" != "$ta" ] && echo different || echo same)" different
  end_crit
}

c_R3_AC6() {
  begin R3.AC6; start_mock
  span w1
  span w2 ',"item":"A"'
  span w3 ',"item":"A","span_id":"00f067aa0ba902b7","parent_span_id":"53995c3f42cd8ad8"'
  span w4 ',"span_id":"0000000000000000"'
  span w5 ',"parent_span_id":"0000000000000000"'
  put '{"kind":"log","time":1764843002,"body":"x","item":"A","span_id":"00f067aa0ba902b7"}'
  put '{"kind":"log","time":1764843002,"body":"y"}'
  tel "$(ep "$M_PORT")" -- --once
  eq "five spans arrived" "$(q "$M_DIR" 'print(len(spans()))')" 5
  eq "every traceId and spanId is hex and not zero" "$(q "$M_DIR" '
import re
bad = []
for s in spans() + logs():
    if not re.fullmatch(r"[0-9a-f]{32}", s["traceId"]) or set(s["traceId"]) == {"0"}: bad.append("traceId " + s["traceId"])
    for k in ("spanId", "parentSpanId"):
        if k in s and (not re.fullmatch(r"[0-9a-f]{16}", s[k]) or set(s[k]) == {"0"}): bad.append(k + " " + s[k])
for s in spans():
    if "spanId" not in s: bad.append("a span without spanId")
print("OK" if not bad else bad)')" OK
  end_crit
}

c_R3_AC7() {
  begin R3.AC7; start_mock
  spans d1 d2 d3
  answer "$M_DIR" "503 0"
  tel "$(ep "$M_PORT")" -- --once
  eq "the first run exits 1" "$RC" 1
  answer "$M_DIR" "200 0"
  tel "$(ep "$M_PORT")" -- --once
  eq "the second run exits 0" "$RC" 0
  eq "both requests carry the same three distinct spanIds" "$(q "$M_DIR" '
first = [s["spanId"] for s in _walk("/v1/traces", "resourceSpans", "scopeSpans", "spans")][:3]
second = [s["spanId"] for s in _walk("/v1/traces", "resourceSpans", "scopeSpans", "spans")][3:]
print(len(R), first == second, len(set(first)))')" "2 True 3"
  end_crit
}

c_R3_AC8() {
  begin R3.AC8; start_mock
  span i1 ',"span_id":"00f067aa0ba902b7","parent_span_id":"53995c3f42cd8ad8"'
  span i2 ',"parent_span_id":"xyz"'
  tel "$(ep "$M_PORT")" -- --once
  eq "the given identifiers arrive" "$(q "$M_DIR" 's = spans(); print(s[0]["spanId"], s[0]["parentSpanId"])')" "00f067aa0ba902b7 53995c3f42cd8ad8"
  eq "an invalid parent is dropped" "$(q "$M_DIR" 's = spans(); print("parentSpanId" in s[1])')" "False"
  end_crit
}

# ================================================================ R4

# put_marked: a span and a log whose content and attributes hold markers.
put_marked() {
  pyput '
put({"kind": "span", "name": "m-span", "start": 1764843000, "end": 1764843001, "attrs": {"visible": "attr-marker-37"}, "content": {"prompt": "content-marker-91"}})
put({"kind": "log", "time": 1764843002, "body": "m-log", "attrs": {"visible": "attr-marker-37"}, "content": {"prompt": "content-marker-91"}})'
}

c_R4_AC1() {
  begin R4.AC1; start_mock
  local n mode
  for mode in unset metadata verbose; do
    n=$(nreq "$M_DIR"); put_marked
    case $mode in
      unset) tel "$(ep "$M_PORT")" -- --once ;;
      *) tel "$(ep "$M_PORT")" FACTORY_OTEL_CAPTURE=$mode -- --once ;;
    esac
    eq "$mode: the records were exported" "$(FROM=$n q "$M_DIR" 'print(len(spans()), len(logs()))')" "1 1"
    eq "$mode: the attribute marker is in the bodies" "$(FROM=$n q "$M_DIR" 'print("attr-marker-37" in T)')" "True"
    eq "$mode: the content marker is in no body" "$(FROM=$n q "$M_DIR" 'print("content-marker-91" in T)')" "False"
  done
  end_crit
}

c_R4_AC2() {
  begin R4.AC2; start_mock
  put_marked
  tel "$(ep "$M_PORT")" FACTORY_OTEL_CAPTURE=full -- --once
  eq "the span has the content as an attribute" "$(q "$M_DIR" 'print(A(spans()[0]).get("prompt"))')" "{'stringValue': 'content-marker-91'}"
  eq "the log has the content as an attribute" "$(q "$M_DIR" 'print(A(logs()[0]).get("prompt"))')" "{'stringValue': 'content-marker-91'}"
  end_crit
}

SAMPLES='
def tok(n): return "Ab3dE6gH9jK2mN5pQ8sT1vW4yZ7bC0eF3hJ6kL9nP2rS5uV8xY1"[:n]
CORES = []
def sample(text, *cores):
    CORES.extend(cores)
    return text
S = [
 sample("Bearer zX9y8w7v6u5t4s3r2q1p", "zX9y8w7v6u5t4s3r2q1p"),
 sample("token gh" + "p_" + tok(36), tok(36)),
 sample("tok github" + "_pat_" + tok(30), tok(30)),
 sample("key sk" + "-" + tok(24), tok(24)),
 sample("-----BEGIN " + "PRIVATE KEY-----\nMIIEvQIBADANBg\nkqhkiG9w0BAQEF\n-----END PRIVATE KEY-----", "MIIEvQIBADANBg", "kqhkiG9w0BAQEF"),
 sample("-----BEGIN RSA " + "PRIVATE KEY-----\nMIIEowIBAAKCAQEA\nzzyyxxwwvvuu\n-----END RSA PRIVATE KEY-----", "MIIEowIBAAKCAQEA", "zzyyxxwwvvuu"),
 sample("password=\"s3 cr3t\"", "s3 cr3t"),
 sample("{\"api_key\": \"kv-4f9a8b7c6d\"}", "kv-4f9a8b7c6d"),
 sample("GITHUB_TOKEN=gt-5e4d3c2b1a", "gt-5e4d3c2b1a"),
 sample("Authorization: Basic dXNlcjpwYXNz", "dXNlcjpwYXNz"),
]
'

c_R4_AC3() {
  begin R4.AC3; start_mock
  pyput "$SAMPLES"'
attrs = {"note%d" % i: s for i, s in enumerate(S)}
attrs["access_token"] = "at-77aa88bb99"
attrs["usage"] = "gen_ai.usage.input_tokens=1500"
attrs["gen_ai.usage.input_tokens"] = 1500
content = {"c%d" % i: s for i, s in enumerate(S)}
content["x-auth-token"] = "at-44cc55dd66"
put({"kind": "span", "name": "secrets", "start": 1764843000, "end": 1764843001, "attrs": attrs, "content": content})
put({"kind": "log", "time": 1764843002, "body": "logbody " + S[0], "attrs": attrs, "content": content})'
  tel "$(ep "$M_PORT")" FACTORY_OTEL_CAPTURE=full -- --once
  eq "the span and the log arrived" "$(q "$M_DIR" 'print(len(spans()), len(logs()))')" "1 1"
  eq "no secret part is in any received body" "$(q "$M_DIR" "$SAMPLES"'
bad = [c for c in CORES + ["at-77aa88bb99", "at-44cc55dd66"] if c in T]
print("OK" if not bad else bad)')" OK
  eq "each sample arrives with [REDACTED], in attributes and in content" "$(q "$M_DIR" "$SAMPLES"'
a = A(spans()[0])
bad = []
for i in range(len(S)):
    for key in ("note%d" % i, "c%d" % i):
        if "[REDACTED]" not in a[key]["stringValue"]: bad.append(key)
print("OK" if not bad else bad)')" OK
  eq "password=\"[REDACTED]\" keeps its quotes" "$(q "$M_DIR" 'print(A(spans()[0])["note6"]["stringValue"])')" 'password="[REDACTED]"'
  eq "the JSON api_key keeps its shape" "$(q "$M_DIR" 'print(A(spans()[0])["note7"]["stringValue"])')" '{"api_key": "[REDACTED]"}'
  eq "an attribute named access_token is redacted whole" "$(q "$M_DIR" 'print(A(spans()[0])["access_token"]["stringValue"])')" '[REDACTED]'
  eq "an attribute named x-auth-token (content) is redacted whole" "$(q "$M_DIR" 'print(A(spans()[0])["x-auth-token"]["stringValue"])')" '[REDACTED]'
  eq "the text input_tokens=1500 is kept" "$(q "$M_DIR" 'print(A(spans()[0])["usage"]["stringValue"])')" 'gen_ai.usage.input_tokens=1500'
  eq "the integer token count is kept" "$(q "$M_DIR" 'print(A(spans()[0])["gen_ai.usage.input_tokens"])')" "{'intValue': '1500'}"
  eq "the log body is redacted too" "$(q "$M_DIR" 'print(logs()[0]["body"]["stringValue"])')" "logbody Bearer [REDACTED]"
  local n; n=$(nreq "$M_DIR")
  pyput '
sk, bearer = "sk" + "-zqxuser-0123456789abcdefABCDEF", "Bear" + "er zqxuser.abcdefghijklmnop"
put({"kind": "span", "name": "named", "start": 1, "end": 2, "attrs": {"a": "key " + sk + " here", "b": "header " + bearer}, "content": {"c": sk, "d": bearer}})'
  tel "$(ep "$M_PORT")" USER=zqxuser LOGNAME=zqxuser FACTORY_OTEL_CAPTURE=full -- --once
  eq "a token that holds the user name is redacted whole" "$(FROM=$n q "$M_DIR" '
found = [w for w in ("sk" + "-zqxuser-0123456789abcdefABCDEF", "zqxuser.abcdefghijklmnop", "sk-<user>", "Bearer <user>", "0123456789abcdefABCDEF", "abcdefghijklmnop") if w in T]
print(len(spans()), found, "[REDACTED]" in T)')" "1 [] True"
  n=$(nreq "$M_DIR")
  pyput 'put({"kind": "span", "name": "own-word", "start": 1, "end": 2, "attrs": {"a": "Bear" + "er zX9y8w7v6u5t4s3r2q1p", "b": "redacted wrote"}})'
  tel "$(ep "$M_PORT")" USER=redacted LOGNAME=redacted -- --once
  eq "a user called redacted leaves [REDACTED] as it is" "$(FROM=$n q "$M_DIR" 'a = A(spans()[0]); print(a["a"]["stringValue"], "|", a["b"]["stringValue"])')" "Bearer [REDACTED] | <user> wrote"
  end_crit
}

c_R4_AC4() {
  begin R4.AC4; start_mock
  pyput 'put({"kind": "span", "name": "big", "start": 1, "end": 2, "attrs": {"ascii": "a" * 70000, "euro": "\u20ac" * 30000}})'
  tel "$(ep "$M_PORT")" -- --once
  eq "the ASCII value has exactly 65536 bytes" "$(q "$M_DIR" 'v = A(spans()[0])["ascii"]["stringValue"]; print(len(v.encode("utf-8")), set(v))')" "65536 {'a'}"
  # a lone surrogate escape is valid JSON: it must not stop the exporter
  put '{"kind":"span","name":"sur\ud800rogate","item":"it\udc00em","start":1,"end":2,"attrs":{"x":"a\ud800b"},"content":{"y":"c\udfffd"}}'
  span after-surrogate
  local n; n=$(nreq "$M_DIR")
  tel "$(ep "$M_PORT")" FACTORY_OTEL_CAPTURE=full -- --once
  eq "a lone surrogate: exit 0" "$RC" 0
  eq "a lone surrogate becomes U+FFFD, and the next record is sent" "$(FROM=$n q "$M_DIR" 's = spans(); print(s[0]["name"] == "sur\ufffdrogate", A(s[0])["x"]["stringValue"] == "a\ufffdb", A(s[0])["y"]["stringValue"] == "c\ufffdd", names().endswith("after-surrogate"))')" "True True True True"
  eq "the multi-byte value is cut at a character" "$(q "$M_DIR" 'v = A(spans()[0])["euro"]["stringValue"]; print(len(v.encode("utf-8")), len(v), set(v) == {"\u20ac"})')" "65535 21845 True"
  end_crit
}

c_R4_AC5() {
  begin R4.AC5; start_mock
  pyput '
put({"kind": "span", "name": "big", "start": 1, "end": 2, "attrs": {"ascii": "a" * 70000}})
put({"kind": "span", "name": "small", "start": 1, "end": 2, "attrs": {"ascii": "a" * 100}})
put({"kind": "log", "time": 3, "body": "b" * 70000})
put({"kind": "log", "time": 3, "body": "short"})'
  tel "$(ep "$M_PORT")" -- --once
  eq "the span with the cut text has truncated = true" "$(q "$M_DIR" 'print(A(spans()[0]).get("truncated"))')" "{'boolValue': True}"
  eq "a span with no cut text has no truncated" "$(q "$M_DIR" 'print("truncated" in A(spans()[1]))')" "False"
  eq "the log with the cut body has truncated = true" "$(q "$M_DIR" 'print(A(logs()[0]).get("truncated"), len(logs()[0]["body"]["stringValue"]))')" "{'boolValue': True} 65536"
  # a record that already has an attribute named truncated: one, and true
  put '{"kind":"span","name":"dup","start":1,"end":2,"attrs":{"truncated":false,"big":"'"$(python3 -B -c 'print("a" * 70000)')"'"}}'
  tel "$(ep "$M_PORT")" -- --once
  eq "an attribute named truncated is replaced, not repeated" "$(FROM=1 q "$M_DIR" 'print([a["value"] for a in spans()[-1]["attributes"] if a["key"] == "truncated"])')" "[{'boolValue': True}]"
  eq "a short log has no truncated" "$(q "$M_DIR" 'print("truncated" in A(logs()[1]))')" "False"
  end_crit
}

c_R4_AC6() {
  begin R4.AC6; start_mock
  pyput '
t = "gh" + "p_" + "Ab3dE6gH9jK2mN5pQ8sT1vW4yZ7bC0eF3hJ6"
put({"kind": "span", "name": "edge", "start": 1, "end": 2, "attrs": {"v": "a" * 65519 + " " + t + " " + "z" * 100}})'
  tel "$(ep "$M_PORT")" FACTORY_OTEL_CAPTURE=full -- --once
  eq "the text is the a-run, the marker and five z" "$(q "$M_DIR" 'v = A(spans()[0])["v"]["stringValue"]; print(v == "a" * 65519 + " [REDACTED] " + "z" * 5, len(v.encode()))')" "True 65536"
  eq "no part of the token is in the body" "$(q "$M_DIR" 'print("ghp_" in T, "Ab3dE6gH9jK2mN5pQ8sT1vW4yZ7bC0eF3hJ6"[4:] in T)')" "False False"
  eq "the span has truncated = true" "$(q "$M_DIR" 'print(A(spans()[0]).get("truncated"))')" "{'boolValue': True}"
  end_crit
}

c_R4_AC7() {
  begin R4.AC7; start_mock
  local mark=hdrmark-7f3a9c hdr=OTEL_EXPORTER_OTLP_HEADERS=x-marker=hdrmark-7f3a9c n until_k3
  spans k1 k2
  answer "$M_DIR" "503 0"
  tel "$(ep "$M_PORT")" "$hdr" -- --once
  answer "$M_DIR" "200 0"
  tel "$(ep "$M_PORT")" "$hdr" -- --once
  tel "$(ep "$M_PORT")" "$hdr" -- --status
  tel "$(ep "$M_PORT")" "$hdr" -- --daemon --interval 0.2
  track_daemon
  spans k3
  until_k3=0
  while [ "$(q "$M_DIR" 'print("k3" in names().split(","))')" != "True" ]; do
    until_k3=$((until_k3 + 1))
    if [ "$until_k3" -gt 200 ]; then fail "$(nm "the daemon sent the span")"; break; fi
    sleep 0.05
  done
  tel -- --stop
  eq "every request carries the header" "$(q "$M_DIR" 'print(len(R) >= 3 and all(r["headers"].get("x-marker") == "hdrmark-7f3a9c" for r in R))')" "True"
  eq "no body holds the marker" "$(q "$M_DIR" 'print("hdrmark-7f3a9c" in T)')" "False"
  lacks "no output of the runs holds the marker" "$(cat "$SCRATCH/allout")" "$mark"
  local found
  found=$(grep -rlF "$mark" "$F/state/telemetry" 2> /dev/null | grep -v '/events.jsonl$' || true)
  eq "no file of state/telemetry but the spool holds the marker" "$found" ""
  tel OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:$M_PORT/$mark" "$hdr" -- --status
  lacks "--status does not print a header value that sits in the endpoint" "$(OUT)" "$mark"
  has "--status shows the endpoint with the value redacted" "$(OUT)" "endpoint: http://127.0.0.1:$M_PORT/[REDACTED]"
  span viaurl
  tel OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:$M_PORT/$mark" "$hdr" -- --once
  found=$(grep -rlF "$mark" "$F/state/telemetry" 2> /dev/null | grep -v '/events.jsonl$' || true)
  eq "no file of state/telemetry holds the marker after the endpoint carried it" "$found" ""
  lacks "no output holds the marker after the endpoint carried it" "$(cat "$SCRATCH/allout")" "$mark"
  n=$(nreq "$M_DIR")
  span noted ',"attrs":{"note":"x hdrmark-7f3a9c y"}'
  tel "$(ep "$M_PORT")" "$hdr" -- --once
  eq "a record text that holds the marker is exported without it" "$(FROM=$n q "$M_DIR" 'print("hdrmark-7f3a9c" in T, A(spans()[0])["note"]["stringValue"])')" "False x [REDACTED] y"
  local named=hdr-zqxuser-secretvalue
  n=$(nreq "$M_DIR")
  span noted-user ",\"attrs\":{\"note\":\"x $named y\"}"
  : > "$SCRATCH/allout"
  tel "$(ep "$M_PORT")" USER=zqxuser LOGNAME=zqxuser OTEL_EXPORTER_OTLP_HEADERS=x-k=$named -- --once
  tel "$(ep "$M_PORT")" USER=zqxuser LOGNAME=zqxuser OTEL_EXPORTER_OTLP_HEADERS=x-k=$named -- --status
  found=$( { grep -rlF secretvalue "$F/state/telemetry"; grep -rlF 'hdr-<user>' "$F/state/telemetry"; } 2> /dev/null | grep -v '/events.jsonl$' || true)
  eq "a header value that holds the user name stays out of every body" "$(FROM=$n q "$M_DIR" '
print(len(spans()), all(r["headers"].get("x-k") == "hdr-zqxuser-secretvalue" for r in R), "secretvalue" in T, "hdr-<user>" in T)')|$(grep -c -e secretvalue -e 'hdr-<user>' "$SCRATCH/allout")|$found" "1 True False False|0|"
  end_crit
}

c_R4_AC8() {
  begin R4.AC8; start_mock
  local home="$SCRATCH/home-of-test"
  mkdir -p "$home"
  pyput "
put({'kind': 'span', 'name': 'paths', 'start': 1, 'end': 2, 'attrs': {'a': '$F/wt/repo/x', 'b': '$home/.config/x'}})"
  tel "$(ep "$M_PORT")" HOME="$home" -- --once
  eq "the paths are replaced" "$(q "$M_DIR" 'a = A(spans()[0]); print(a["a"]["stringValue"], a["b"]["stringValue"])')" "<factory>/wt/repo/x ~/.config/x"
  local text; text=$(q "$M_DIR" 'print(T)')
  lacks "no body holds the factory path" "$text" "$F"
  lacks "no body holds the home" "$text" "$home"
  end_crit
}

# put_pairs <python that sets P = [(text written, text expected), ...]>: a span whose attributes t0, t1, ... hold the texts written.
put_pairs() {
  pyput "import os
$1"'
put({"kind": "span", "name": "pairs", "start": 1, "end": 2, "attrs": {"t%d" % i: a for i, (a, b) in enumerate(P)}})'
}
# got_pairs <the same python>: OK when each attribute arrived as expected, else what arrived instead.
got_pairs() {
  q "$M_DIR" "$1"'
a = A(spans()[0])
bad = [(w, a["t%d" % i]["stringValue"]) for i, (w, e) in enumerate(P) if a["t%d" % i]["stringValue"] != e]
print("OK" if not bad else bad)'
}
USERS="USER=zqxuser LOGNAME=zqxuser"

c_R4_AC9() {
  begin R4.AC9; start_mock
  local me; me=$(id -un)
  local pairs='P = [("drwx 2 zqxuser staff", "drwx 2 <user> staff"), ("ZqxUser wrote", "<user> wrote"), ("zqxusers", "zqxusers"),
     ("a_zqxuser", "a_zqxuser"), ("(zqxuser)", "(<user>)")]'
  if [ "${#me}" -ge 3 ]; then
    pairs="$pairs
P.append((\"owner $me here\", \"owner <user> here\"))"
  else
    printf 'skip  the name of id -un has fewer than 3 characters (otel-core-and-exporter R4.AC9)\n'
  fi
  put_pairs "$pairs"
  # shellcheck disable=SC2086  # USERS is two words
  tel "$(ep "$M_PORT")" $USERS -- --once
  eq "whole words in any case become <user>" "$(got_pairs "$pairs")" OK
  if [ "${#me}" -ge 3 ]; then
    eq "no body holds the name of id -un as a word" "$(q "$M_DIR" 'import re
print(re.search(r"(?<!\w)" + re.escape(sys.argv[2]) + r"(?!\w)", T, re.I) is None)' "$me")" "True"
  fi
  local named='P = [("[zqxuser] said", "[<user>] said"), ("<zqxuser>", "<<user>>")]'
  local own='P = [("a <user> b", "a <user> b"), ("<User>", "<<user>>")]'
  local n first second
  n=$(nreq "$M_DIR")
  put_pairs "$named"
  # shellcheck disable=SC2086
  tel "$(ep "$M_PORT")" $USERS -- --once
  first=$(FROM=$n got_pairs "$named")
  n=$(nreq "$M_DIR")
  put_pairs "$own"
  tel "$(ep "$M_PORT")" USER=user LOGNAME=user -- --once
  second=$(FROM=$n got_pairs "$own")
  eq "a user name between brackets is replaced unless it is a placeholder" "$first $second" "OK OK"
  end_crit
}

c_R4_AC10() {
  begin R4.AC10; start_mock
  local pairs='P = [("qz said", "qz said"), ("/home/qz/x", "/home/<user>/x")]'
  put_pairs "$pairs"
  tel "$(ep "$M_PORT")" USER=qz LOGNAME=qz -- --once
  eq "a short name is replaced inside a path only" "$(got_pairs "$pairs")" OK
  end_crit
}

c_R4_AC11() {
  begin R4.AC11; start_mock
  local home="$SCRATCH/home-of-test"
  local pairs='H = os.environ["TEST_HOME"]
P = [("/home/someone/x", "/home/<user>/x"), ("/Users/Some.One/y", "/Users/<user>/y"), ("\"/Users/bob\"", "\"/Users/<user>\""),
     ("/srv/home/x", "/srv/home/x"), ("/home/", "/home/"), (H + "/z", "~/z"), ("-I/home/someone/include", "-I/home/<user>/include"),
     ("PATH=/usr/bin:/home/bob/bin", "PATH=/usr/bin:/home/<user>/bin"), ("file:///home/bob/x", "file:///home/<user>/x"),
     ("/home/<user>/x", "/home/<user>/x"), ("/srv" + H + "/z", "/srv" + H + "/z"),
     ("/srv" + os.environ["TEST_F"] + "/x", "/srv" + os.environ["TEST_F"] + "/x")]'
  export TEST_HOME="$home" TEST_F="$F"
  put_pairs "$pairs"
  # shellcheck disable=SC2086
  tel "$(ep "$M_PORT")" $USERS HOME="$home" -- --once
  eq "the folder of a user under /home/ or /Users/ becomes <user>" "$(got_pairs "import os
$pairs")" OK
  unset TEST_HOME TEST_F
  end_crit
}

c_R4_AC12() {
  begin R4.AC12; start_mock
  # the two forms of the factory's real path, from the definition of the requirements
  local forms='import re
F = os.environ["TEST_F"]
pi = "--" + F[1:].replace("/", "-") + "--"
cc = re.sub(r"[^A-Za-z0-9-]", "-", F)
P = [(pi, "--<factory>--"), (cc + "-wt-repo-x", "<factory>-wt-repo-x"), ("/s/" + pi + "/f.jsonl", "/s/--<factory>--/f.jsonl"),
     ("projects/" + cc + "-wt-repo-x/a", "projects/<factory>-wt-repo-x/a")]'
  export TEST_F="$F"
  put_pairs "$forms"
  tel "$(ep "$M_PORT")" -- --once
  eq "both dash-encoded forms become <factory>" "$(got_pairs "import os
$forms")" OK
  eq "neither form is in any body" "$(q "$M_DIR" "import os
$forms"'
print(pi[2:-2] in T, cc in T)')" "False False"
  unset TEST_F
  end_crit
}

c_R4_AC13() {
  begin R4.AC13; start_mock
  local pairs='P = [("/s/--Users-alice-dev-x--/f.jsonl", "/s/--Users-<user>-dev-x--/f.jsonl"),
     ("projects/-home-bob-dev-x", "projects/-home-<user>-dev-x"), ("make-home-page", "make-home-page")]'
  put_pairs "$pairs"
  # shellcheck disable=SC2086
  tel "$(ep "$M_PORT")" $USERS -- --once
  eq "the folder after home- or Users- becomes <user>" "$(got_pairs "$pairs")" OK
  end_crit
}

c_R4_AC14() {
  begin R4.AC14; start_mock
  local home="$SCRATCH/zqhome"
  local pairs='P = [(os.environ["TEST_HOME"] + "/x", "~/x"), (os.environ["TEST_F"], "<factory>")]'
  export TEST_HOME="$home" TEST_F="$F"
  put_pairs "$pairs"
  tel "$(ep "$M_PORT")" HOME="$home" USER=zqhome LOGNAME=factory -- --once
  eq "the paths are replaced before the user name" "$(got_pairs "import os
$pairs")" OK
  unset TEST_HOME TEST_F
  end_crit
}

# CUT: the records of R4.AC17 and R4.AC18, a tool call whose result is cut, a span with no long text and a
# log whose attribute is cut; CAPPED_RESULT is a result of 5000 bytes whose every part differs.
CUT='
CAPPED_RESULT = "".join("%05d " % i for i in range(1000))[:5000]
TOOL = {"gen_ai.tool.call.result": CAPPED_RESULT, "gen_ai.tool.call.arguments": "a" * 100}
'
put_cut() {
  pyput "$CUT"'
put({"kind": "span", "name": "tool", "start": 1, "end": 2, "content": TOOL})
put({"kind": "span", "name": "short", "start": 1, "end": 2, "attrs": {"v": "a" * 100}})
put({"kind": "span", "name": "big", "start": 1, "end": 2, "attrs": {"big": "a" * 70000}})
put({"kind": "log", "time": 3, "body": "the log", "attrs": {"big": "a" * 70000}})'
}

c_R4_AC15() {
  begin R4.AC15; start_mock
  pyput "$CUT"'
put({"kind": "span", "name": "over", "start": 1, "end": 2, "content": {"gen_ai.tool.call.result": CAPPED_RESULT, "gen_ai.tool.call.arguments": "€" * 2000}})
put({"kind": "span", "name": "under", "start": 1, "end": 2, "content": {"gen_ai.tool.call.result": CAPPED_RESULT[:4000]}})'
  tel "$(ep "$M_PORT")" FACTORY_OTEL_CAPTURE=full -- --once
  eq "a result of 5000 bytes is its first 4096" "$(q "$M_DIR" "$CUT"'
v = A(spans()[0])["gen_ai.tool.call.result"]["stringValue"]
print(len(v.encode("utf-8")), v == CAPPED_RESULT[:4096])')" "4096 True"
  eq "arguments are cut at a character" "$(q "$M_DIR" 'v = A(spans()[0])["gen_ai.tool.call.arguments"]["stringValue"]; print(len(v.encode("utf-8")), v == "€" * 1365)')" "4095 True"
  eq "a result of 4000 bytes arrives whole" "$(q "$M_DIR" "$CUT"'
print(A(spans()[1])["gen_ai.tool.call.result"]["stringValue"] == CAPPED_RESULT[:4000])')" "True"
  end_crit
}

c_R4_AC16() {
  begin R4.AC16; start_mock
  pyput '
put({"kind": "span", "name": "long", "start": 1, "end": 2, "content": {"factory.thinking": "t" * 3000, "factory.prompt": "p" * 5000}})
put({"kind": "span", "name": "short", "start": 1, "end": 2, "content": {"factory.thinking": "t" * 2000}})'
  tel "$(ep "$M_PORT")" FACTORY_OTEL_CAPTURE=full -- --once
  eq "a thinking of 3000 bytes is its first 2048" "$(q "$M_DIR" 'print(A(spans()[0])["factory.thinking"]["stringValue"] == "t" * 2048)')" "True"
  eq "a thinking of 2000 bytes arrives whole" "$(q "$M_DIR" 'print(A(spans()[1])["factory.thinking"]["stringValue"] == "t" * 2000)')" "True"
  eq "a prompt of 5000 bytes arrives whole" "$(q "$M_DIR" 'print(A(spans()[0])["factory.prompt"]["stringValue"] == "p" * 5000)')" "True"
  end_crit
}

c_R4_AC17() {
  begin R4.AC17; start_mock
  put_cut
  tel "$(ep "$M_PORT")" FACTORY_OTEL_CAPTURE=full -- --once
  local code='def fields(x): return [v["stringValue"] for v in A(x)["factory.attr.truncated_fields"]["arrayValue"]["values"]] if "factory.attr.truncated_fields" in A(x) else None'
  eq "the result only is named, and truncated is true" "$(q "$M_DIR" "$code
print(fields(spans()[0]), A(spans()[0])['truncated'])")" "['gen_ai.tool.call.result'] {'boolValue': True}"
  eq "a span with no long text has neither" "$(q "$M_DIR" 'a = A(spans()[1]); print("factory.attr.truncated_fields" in a, "truncated" in a)')" "False False"
  eq "the log names its cut attribute" "$(q "$M_DIR" "$code
print(fields(logs()[0]), A(logs()[0])['truncated'])")" "['big'] {'boolValue': True}"
  local n; n=$(nreq "$M_DIR")
  pyput '
put({"kind": "span", "name": "two", "start": 1, "end": 2, "attrs": {"zz": "a" * 70000, "factory.thinking": "t" * 3000, "factory.attr.truncated_fields": "mine"}})
put({"kind": "span", "name": "n" * 70000, "start": 1, "end": 2})
put({"kind": "log", "time": 3, "body": "b" * 70000})'
  tel "$(ep "$M_PORT")" -- --once
  eq "the names are sorted, and an attribute of the record with that name is replaced" "$(FROM=$n q "$M_DIR" "$code
s = spans()[0]
print(fields(s), [a['key'] for a in s['attributes']].count('factory.attr.truncated_fields'))")" "['factory.thinking', 'zz'] 1"
  # factory.scope is left out: agent-session-tracing adds it to a spool span, whether a text is cut or not
  eq "a cut span name or body sets truncated only" "$(FROM=$n q "$M_DIR" 'print(sorted(set(A(spans()[1])) - {"factory.scope"}), sorted(set(A(logs()[0])) - {"factory.scope"}))')" "['truncated'] ['truncated']"
  end_crit
}

c_R4_AC18() {
  begin R4.AC18; start_mock
  put_cut
  tel "$(ep "$M_PORT")" FACTORY_OTEL_CAPTURE=full -- --once
  eq "the size of the result before the cut, none for the arguments" "$(q "$M_DIR" 'a = A(spans()[0]); print(a["factory.attr.gen_ai.tool.call.result.original_bytes"], "factory.attr.gen_ai.tool.call.arguments.original_bytes" in a)')" "{'intValue': '5000'} False"
  eq "an attribute of 70000 bytes has its own" "$(q "$M_DIR" 'print(A(spans()[2])["factory.attr.big.original_bytes"])')" "{'intValue': '70000'}"
  eq "the log has the size too" "$(q "$M_DIR" 'print(A(logs()[0])["factory.attr.big.original_bytes"])')" "{'intValue': '70000'}"
  local n; n=$(nreq "$M_DIR")
  pyput 'put({"kind": "span", "name": "bytes", "start": 1, "end": 2, "attrs": {"factory.thinking": "€" * 2000}})'
  tel "$(ep "$M_PORT")" -- --once
  eq "the size is in bytes, not in characters" "$(FROM=$n q "$M_DIR" 'print(A(spans()[0])["factory.attr.factory.thinking.original_bytes"])')" "{'intValue': '6000'}"
  end_crit
}

# ================================================================ R5

c_R5_AC1() {
  begin R5.AC1; start_mock
  spans s1 s2 s3
  tel "$(ep "$M_PORT")" -- --once
  local n; n=$(nreq "$M_DIR")
  spans s4 s5 s6
  tel "$(ep "$M_PORT")" -- --once
  eq "the first run sent three" "$(q "$M_DIR" 'print(len(R), len(R[0]["body"]["resourceSpans"][0]["scopeSpans"][0]["spans"]))')" "2 3"
  eq "the second run sent only the new three" "$(FROM=$n q "$M_DIR" 'print(names())')" "s4,s5,s6"
  end_crit
}

c_R5_AC2() {
  begin R5.AC2; start_mock
  put '{"kind":"span","name":"deploy","start":1764843000.5,"end":1764843001.25,"attrs":{"s":"text","i":42,"d":1.5,"b":true},"status":"error","status_message":"boom"}'
  put '{"kind":"span","name":"precise","start":1764843000.123456789,"end":1764843001}'
  put '{"kind":"span","name":"fine","start":1,"end":2,"status":"ok"}'
  tel "$(ep "$M_PORT")" -- --once
  eq "name, times, status" "$(q "$M_DIR" 's = spans()[0]; print(s["name"], s["startTimeUnixNano"], s["endTimeUnixNano"], s["status"])')" "deploy 1764843000500000000 1764843001250000000 {'code': 2, 'message': 'boom'}"
  # agent-session-tracing gives every span a factory.scope: the record's attributes, and that one
  eq "a spool span carries the record's attributes and factory.scope round" "$(q "$M_DIR" 'a = A(spans()[0]); print(sorted(i for i in a.items() if i[0] != "factory.scope"), a.get("factory.scope"))')" "[('b', {'boolValue': True}), ('d', {'doubleValue': 1.5}), ('i', {'intValue': '42'}), ('s', {'stringValue': 'text'})] {'stringValue': 'round'}"
  eq "a time with nine decimals is exact" "$(q "$M_DIR" 'print(spans()[1]["startTimeUnixNano"])')" "1764843000123456789"
  eq "status ok is code 1" "$(q "$M_DIR" 'print(spans()[2]["status"])')" "{'code': 1}"
  end_crit
}

c_R5_AC3() {
  begin R5.AC3; start_mock
  put '{"kind":"log","time":1764843002,"item":"A","severity":"WARN","body":"lock waited","attrs":{"k":"v"}}'
  put '{"kind":"log","time":1764843003,"severity":"WARNING","body":"w2"}'
  put '{"kind":"log","time":1764843004,"body":"i1"}'
  tel "$(ep "$M_PORT")" -- --once
  local ta; ta=$(tid "$(rid "$F" "$(round_of "$F")")" A)
  eq "time, severity, body, attributes, traceId" "$(EXP=$ta q "$M_DIR" 'l = logs()[0]; print(l["timeUnixNano"], l["severityText"], l["severityNumber"], l["body"], A(l)["k"]["stringValue"], l["traceId"] == os.environ["EXP"])')" "1764843002000000000 WARN 13 {'stringValue': 'lock waited'} v True"
  eq "WARNING is written WARN, 13" "$(q "$M_DIR" 'l = logs()[1]; print(l["severityText"], l["severityNumber"])')" "WARN 13"
  eq "no severity is INFO, 9" "$(q "$M_DIR" 'l = logs()[2]; print(l["severityText"], l["severityNumber"])')" "INFO 9"
  end_crit
}

c_R5_AC4() {
  begin R5.AC4; start_mock
  put '{"kind":"metric","name":"factory.items","time":1764843003,"value":3,"unit":"{item}","attrs":{"state":"ready"}}'
  put '{"kind":"metric","name":"m.double","time":1764843003,"value":2.5}'
  put '{"kind":"metric","name":"m.negative","time":1764843003,"value":-1}'
  tel "$(ep "$M_PORT")" -- --once
  eq "a gauge with its point" "$(q "$M_DIR" 'm = metrics()[0]; p = m["gauge"]["dataPoints"][0]; print(m["name"], m["unit"], p["asInt"], p["timeUnixNano"], A(p)["state"]["stringValue"])')" "factory.items {item} 3 1764843003000000000 ready"
  eq "a number with a fraction is asDouble" "$(q "$M_DIR" 'print(metrics()[1]["gauge"]["dataPoints"][0]["asDouble"])')" "2.5"
  eq "a negative integer is asInt" "$(q "$M_DIR" 'print(metrics()[2]["gauge"]["dataPoints"][0]["asInt"])')" "-1"
  end_crit
}

c_R5_AC5() {
  begin R5.AC5; start_mock
  put '{"kind":"span","name":"typed","start":1,"end":2,"attrs":{"t":"text","n":42,"f":1.5,"b":true}}'
  put '{"kind":"log","time":3,"body":"typed","attrs":{"t":"text","n":42,"f":1.5,"b":true}}'
  tel "$(ep "$M_PORT")" -- --once
  local want="[('b', {'boolValue': True}), ('f', {'doubleValue': 1.5}), ('n', {'intValue': '42'}), ('t', {'stringValue': 'text'})]"
  eq "span attribute types beside factory.scope" "$(q "$M_DIR" 'a = A(spans()[0]); print(sorted(i for i in a.items() if i[0] != "factory.scope"), a.get("factory.scope"))')" "$want {'stringValue': 'round'}"
  eq "log attribute types" "$(q "$M_DIR" 'print(sorted(A(logs()[0]).items()))')" "$want"
  end_crit
}

c_R5_AC6() {
  begin R5.AC6; start_mock
  span p1
  printf '%s' '{"kind":"span","name":"p2","start":1764843000,"end":1764843001}' >> "$(spool_file)"
  tel "$(ep "$M_PORT")" -- --once
  eq "only the complete line was sent" "$(q "$M_DIR" 'print(names())')" "p1"
  printf '\n' >> "$(spool_file)"
  local n; n=$(nreq "$M_DIR")
  tel "$(ep "$M_PORT")" -- --once
  eq "the line is sent once it is complete" "$(FROM=$n q "$M_DIR" 'print(names())')" "p2"
  n=$(nreq "$M_DIR")
  tel "$(ep "$M_PORT")" -- --once
  eq "a third run sends nothing" "$(nreq "$M_DIR")" "$n"
  end_crit
}

c_R5_AC7() {
  begin R5.AC7; start_mock
  span v1
  put 'not json'
  put '{"kind":"bogus","name":"x"}'
  put '{"kind":"span","name":"bad-version","v":2,"start":1,"end":2}'
  put '{"kind":"span","name":"bad-bool","start":true,"end":2}'
  put '{"kind":"span","name":"bad-nan","start":NaN,"end":2}'
  put '{"kind":"span","name":"bad-attrs","start":1,"end":2,"attrs":[1]}'
  span v2
  tel "$(ep "$M_PORT")" -- --once
  eq "--once exits 0" "$RC" 0
  eq "exactly the two valid records were sent" "$(q "$M_DIR" 'print(names())')" "v1,v2"
  local n; n=$(nreq "$M_DIR")
  tel "$(ep "$M_PORT")" -- --once
  eq "the next run sends nothing" "$(nreq "$M_DIR")" "$n"
  end_crit
}

c_R5_AC8() {
  begin R5.AC8; start_mock
  tel "$(ep "$M_PORT")" -- --once
  eq "--once exits 0" "$RC" 0
  eq "no request" "$(nreq "$M_DIR")" 0
  end_crit
}

c_R5_AC9() {
  begin R5.AC9; start_mock
  spans o1 o2 o3 o4 o5
  tel "$(ep "$M_PORT")" -- --once
  local n; n=$(nreq "$M_DIR")
  rm -f "$(spool_file)"
  span n1; span n2
  mv "$(spool_file)" "$SCRATCH/new.jsonl"; mv "$SCRATCH/new.jsonl" "$(spool_file)"
  tel "$(ep "$M_PORT")" -- --once
  eq "the new records were sent" "$(FROM=$n q "$M_DIR" 'print(names())')" "n1,n2"
  end_crit
}

c_R5_AC10() {
  begin R5.AC10; start_mock
  pyput 'for i in range(2000): put({"kind": "span", "name": "s%04d" % i, "start": 1, "end": 2})'
  tel "$(ep "$M_PORT")" -- --once
  eq "--once exits 0" "$RC" 0
  eq "the 2000 names, each once" "$(q "$M_DIR" 'n = [s["name"] for s in spans()]; print(len(n), len(set(n)))')" "2000 2000"
  eq "more than one request, none over 500 spans" "$(q "$M_DIR" 'c = [len(x["scopeSpans"][0]["spans"]) for r in reqs("/v1/traces") for x in r["body"]["resourceSpans"]]; print(len(c) > 1, max(c) <= 500)')" "True True"
  local n; n=$(nreq "$M_DIR")
  tel "$(ep "$M_PORT")" -- --once
  eq "a second run sends nothing" "$(nreq "$M_DIR")" "$n"
  end_crit
}

# ================================================================ R6

cursor_offset() { json_of "${TF:-$F}/state/telemetry/cursors.json" 'd["sources"]["events.jsonl"]["offset"]'; }
spool_size() { wc -c < "$(spool_file)" | tr -d ' '; }

c_R6_AC1() {
  begin R6.AC1; start_mock
  spans s1 s2 s3
  tel "$(ep "$M_PORT")" -- --once
  eq "--once exits 0" "$RC" 0
  eq "the offset is the size of the spool" "$(cursor_offset)" "$(spool_size)"
  end_crit
}

c_R6_AC2() {
  begin R6.AC2; start_mock; local ok_dir=$M_DIR ok_port=$M_PORT
  spans a1 a2
  tel "$(ep "$ok_port")" -- --once
  local x; x=$(cursor_offset)
  spans b1 b2
  start_mock; local bad_dir=$M_DIR bad_port=$M_PORT
  answer "$bad_dir" "503 0"
  tel "$(ep "$bad_port")" -- --once
  eq "503: exit 1" "$RC" 1
  eq "503: the offset is unchanged" "$(cursor_offset)" "$x"
  closed_port
  tel "$(ep "$CLOSED")" -- --once
  eq "closed port: exit 1" "$RC" 1
  eq "closed port: the offset is unchanged" "$(cursor_offset)" "$x"
  local n; n=$(nreq "$ok_dir")
  tel "$(ep "$ok_port")" -- --once
  eq "a collector that answers 200 gets the same records" "$(FROM=$n q "$ok_dir" 'print(names())')" "b1,b2"
  eq "the offset is the size of the spool" "$(cursor_offset)" "$(spool_size)"
  # a spool replaced by a shorter one, and a failed request: cursors.json stays as it was
  rm -f "$(spool_file)"
  span c1
  local before; before=$(cksum < "$F/state/telemetry/cursors.json")
  tel "$(ep "$bad_port")" -- --once
  eq "shorter spool, 503: exit 1" "$RC" 1
  eq "shorter spool, 503: cursors.json is unchanged" "$(cksum < "$F/state/telemetry/cursors.json")" "$before"
  n=$(nreq "$ok_dir")
  tel "$(ep "$ok_port")" -- --once
  eq "shorter spool, then 200: the new record is sent" "$(FROM=$n q "$ok_dir" 'print(names())')" "c1"
  eq "and the offset is the size of the new spool" "$(cursor_offset)" "$(spool_size)"
  end_crit
}

c_R6_AC3() {
  begin R6.AC3; start_mock
  spans s1 s2
  tel "$(ep "$M_PORT")" -- --once
  local n; n=$(nreq "$M_DIR")
  tel "$(ep "$M_PORT")" -- --once
  eq "the second run exits 0" "$RC" 0
  eq "the second run sends nothing" "$(nreq "$M_DIR")" "$n"
  eq "the first run sent something" "$n" 1
  end_crit
}

c_R6_AC4() {
  begin R6.AC4; start_mock
  spans s1 s2 s3
  mkdir -p "$F/state/telemetry"
  printf 'not json' > "$F/state/telemetry/cursors.json"
  tel "$(ep "$M_PORT")" -- --once
  eq "--once exits 0" "$RC" 0
  eq "the three spans were sent" "$(q "$M_DIR" 'print(names())')" "s1,s2,s3"
  eq "cursors.json.bad holds the old text" "$(cat "$F/state/telemetry/cursors.json.bad" 2> /dev/null)" "not json"
  eq "cursors.json is valid and at the end of the spool" "$(cursor_offset)" "$(spool_size)"
  end_crit
}

c_R6_AC5() {
  begin R6.AC5; start_mock
  pyput 'for i in range(10): put({"kind": "span", "name": "r%d" % i, "start": 1, "end": 2})'
  answer "$M_DIR" "200 1000"
  tel "$(ep "$M_PORT")" -- --daemon --interval 0.2
  track_daemon
  if ! wait_for "$M_DIR/requests.jsonl"; then fail "$(nm "the daemon's request arrived")"; fi
  tel "$(ep "$M_PORT")" -- --once
  eq "--once exits 0" "$RC" 0
  tel -- --stop
  eq "each of the ten spans was received exactly once" "$(q "$M_DIR" 'ids = [s["spanId"] for s in spans()]; print(len(ids), len(set(ids)))')" "10 10"
  end_crit
}

# ================================================================ R7

c_R7_AC1() {
  begin R7.AC1; start_mock
  spans s1
  tel "$(ep "$M_PORT")" -- --once
  eq "answer 200: exit 0" "$RC" 0
  mkfactory empty spool
  TF=$F2; mkdir -p "$F2/state/telemetry"; : > "$F2/state/telemetry/events.jsonl"
  local n; n=$(nreq "$M_DIR")
  tel "$(ep "$M_PORT")" -- --once
  TF=""
  eq "an empty spool: exit 0" "$RC" 0
  eq "an empty spool: no request" "$(nreq "$M_DIR")" "$n"
  end_crit
}

c_R7_AC2() {
  begin R7.AC2; start_mock
  answer "$M_DIR" "503 0"
  spans s1
  tel "$(ep "$M_PORT")" -- --once
  eq "answer 503: exit 1" "$RC" 1
  closed_port
  tel "$(ep "$CLOSED")" -- --once
  eq "closed port: exit 1" "$RC" 1
  tel OTEL_EXPORTER_OTLP_ENDPOINT="file://$SCRATCH/dump" -- --once
  eq "a file:// endpoint: exit 1" "$RC" 1
  has "a file:// endpoint: the scheme is named" "$(ERR)" "scheme must be http or https"
  eq "a file:// endpoint: nothing was written there" "$(ls "$SCRATCH/dump" 2> /dev/null)" ""
  start_mock
  answer "$M_DIR" "302 0"
  tel "$(ep "$M_PORT")" -- --once
  eq "a redirect is a failure: exit 1" "$RC" 1
  has "a redirect: the status is named" "$(ERR)" "302"
  eq "a redirect is not followed" "$(q "$M_DIR" 'print(len([r for r in R if r["method"] == "GET"]))')" "0"
  end_crit
}

c_R7_AC3() {
  begin R7.AC3; start_mock
  answer "$M_DIR" "503 0"
  spans s1
  tel "$(ep "$M_PORT")" -- --once
  eq "one line on standard error" "$(ERR | wc -l | tr -d ' ')" 1
  has "it names traces" "$(ERR)" "traces"
  has "it names 503" "$(ERR)" "503"
  lacks "no traceback" "$(ERR)" "Traceback"
  end_crit
}

c_R7_AC4() {
  begin R7.AC4; start_mock
  tel "$(ep "$M_PORT")" -- --daemon --interval 0.2
  eq "--daemon exits 0" "$RC" 0
  track_daemon
  has "it prints the pid of the daemon" "$(OUT)" "daemon started (pid $DPID)"
  span late
  wait_spans "$M_DIR" late || fail "$(nm "the record arrived")"
  eq "the record appended later reached the collector" "$(q "$M_DIR" 'print(names())')" "late"
  tel -- --stop
  end_crit
}

c_R7_AC5() {
  begin R7.AC5; start_mock
  tel "$(ep "$M_PORT")" -- --daemon --interval 0.2
  track_daemon; local first=$DPID
  eq "the first run exits 0" "$RC" 0
  tel "$(ep "$M_PORT")" -- --daemon --interval 0.2
  eq "the second run exits 0" "$RC" 0
  has "the second run names the pid of the first" "$(OUT)" "a daemon runs (pid $first)"
  eq "one daemon process" "$(procs --daemon-loop | wc -l | tr -d ' ')" 1
  tel -- --stop
  end_crit
}

c_R7_AC6() {
  begin R7.AC6; start_mock
  mkdir -p "$F/state/telemetry"
  sleep 0 & local old=$!
  wait "$old"
  printf '%s\n' "$old" > "$F/state/telemetry/daemon.pid"
  tel "$(ep "$M_PORT")" -- --daemon --interval 0.2
  eq "--daemon exits 0" "$RC" 0
  track_daemon
  tel "$(ep "$M_PORT")" -- --status
  has "--status shows the new pid" "$(OUT)" "daemon: running (pid $DPID)"
  eq "the new pid is not the old one" "$([ "$DPID" != "$old" ] && echo different || echo same)" different
  eq "the new daemon is alive" "$(kill -0 "$DPID" 2> /dev/null && echo alive || echo dead)" alive
  tel -- --stop
  end_crit
}

c_R7_AC7() {
  begin R7.AC7
  closed_port
  spans g1 g2
  tel "$(ep "$CLOSED")" -- --daemon --interval 0.2
  track_daemon
  if ! wait_for "$F/state/telemetry/last.json"; then fail "$(nm "last.json appeared")"; fi
  local ok=""
  local n=0
  while [ "$ok" != "false" ] && [ "$n" -lt 100 ]; do
    ok=$(json_of "$F/state/telemetry/last.json" 'd["ok"]')
    n=$((n + 1)); sleep 0.05
  done
  eq "a failed cycle first" "$ok" "false"
  start_mock "$CLOSED"
  wait_reqs "$M_DIR" 1 || fail "$(nm "the records arrived")"
  eq "the records arrived once the collector listens" "$(q "$M_DIR" 'print(names())')" "g1,g2"
  eq "the daemon kept running" "$(kill -0 "$DPID" 2> /dev/null && echo alive || echo dead)" alive
  tel -- --stop
  end_crit
}

c_R7_AC8() {
  begin R7.AC8; start_mock
  tel "$(ep "$M_PORT")" -- --daemon --interval 0.2
  track_daemon
  chmod 444 "$F/state/telemetry/daemon.lock"
  tel "$(ep "$M_PORT")" -- --status
  has "--status sees the daemon through a read-only daemon.lock" "$(OUT)" "daemon: running (pid $DPID)"
  tel "$(ep "$M_PORT")" -- --stop
  eq "--stop exits 0" "$RC" 0
  has "--stop names the pid" "$(OUT)" "daemon stopped (pid $DPID)"
  eq "the pid is gone" "$(kill -0 "$DPID" 2> /dev/null && echo alive || echo dead)" dead
  tel "$(ep "$M_PORT")" -- --status
  has "--status says no daemon runs" "$(OUT)" "daemon: not running"
  end_crit
}

c_R7_AC9() {
  begin R7.AC9; start_mock
  tel "$(ep "$M_PORT")" -- --stop
  eq "enabled: exit 0" "$RC" 0
  has "enabled: says none runs" "$(OUT)" "no daemon runs"
  tel -- --stop
  eq "disabled: exit 0" "$RC" 0
  has "disabled: says none runs" "$(OUT)" "no daemon runs"
  end_crit
}

c_R7_AC10() {
  begin R7.AC10; start_mock
  local url="http://user:pw@127.0.0.1:$M_PORT/?k=v"
  spans s1 s2
  answer "$M_DIR" "503 0"
  tel OTEL_EXPORTER_OTLP_ENDPOINT="$url" -- --once
  tel OTEL_EXPORTER_OTLP_ENDPOINT="$url" -- --status
  has "after the 503: pending bytes" "$(OUT)" "pending: events.jsonl $(spool_size) bytes"
  has "after the 503: the failure is reported" "$(OUT)" "failed (traces: HTTP 503)"
  answer "$M_DIR" "200 0"
  tel OTEL_EXPORTER_OTLP_ENDPOINT="$url" -- --once
  tel OTEL_EXPORTER_OTLP_ENDPOINT="$url" -- --status
  eq "--status exits 0" "$RC" 0
  local out; out=$(OUT)
  has "telemetry: enabled" "$out" "telemetry: enabled"
  has "the endpoint without user or query" "$out" "endpoint: http://127.0.0.1:$M_PORT/"
  has "capture: metadata" "$out" "capture: metadata"
  has "no daemon" "$out" "daemon: not running"
  has "nothing pending" "$out" "pending: events.jsonl 0 bytes"
  eq "last export: a time and ok" "$(printf '%s\n' "$out" | grep -c -E '^last export: [0-9]{4}-[0-9]{2}-[0-9]{2} [0-9]{2}:[0-9]{2}:[0-9]{2} ok$')" 1
  lacks "no password in the output" "$out" "pw"
  lacks "no query in the output" "$out" "k=v"
  eq "the mock got the basic authorization of user:pw" "$(q "$M_DIR" 'import base64; print(R[-1]["headers"]["authorization"] == "Basic " + base64.b64encode(b"user:pw").decode())')" "True"
  end_crit
}

c_R7_AC11() {
  begin R7.AC11; start_mock
  mkdir -p "$F/state"
  rm -rf "$F/state/telemetry"
  : > "$F/state/telemetry"
  tel "$(ep "$M_PORT")" -- --once
  eq "--once exits 1" "$RC" 1
  has "a line names state/telemetry" "$(ERR)" "telemetry: cannot write state/telemetry"
  lacks "no traceback" "$(ERR)" "Traceback"
  lacks "no path of the scratch folder" "$(ERR)" "$SCRATCH"
  if [ -n "$HOME" ] && [ "$HOME" != "/" ]; then lacks "no home folder" "$(ERR)" "$HOME"; fi
  end_crit
}

c_R7_AC12() {
  begin R7.AC12; start_mock
  spans s1
  local usage_ok
  tel "$(ep "$M_PORT")" -- ; eq "no argument: exit 2" "$RC" 2
  usage_ok=$(ERR); has "no argument: usage names --once" "$usage_ok" "--once"; has "no argument: usage names --daemon" "$usage_ok" "--daemon"
  has "no argument: usage names --stop" "$usage_ok" "--stop"; has "no argument: usage names --status" "$usage_ok" "--status"
  tel "$(ep "$M_PORT")" -- --once --daemon; eq "--once --daemon: exit 2" "$RC" 2; has "--once --daemon: usage" "$(ERR)" "--status"
  tel "$(ep "$M_PORT")" -- --bogus; eq "--bogus: exit 2" "$RC" 2; has "--bogus: usage" "$(ERR)" "--status"
  tel "$(ep "$M_PORT")" -- --interval 1; eq "--interval without --daemon: exit 2" "$RC" 2
  tel "$(ep "$M_PORT")" -- --daemon --interval 0; eq "--interval 0: exit 2" "$RC" 2
  tel "$(ep "$M_PORT")" -- --daemon --interval nan; eq "--interval nan: exit 2" "$RC" 2
  eq "nothing was sent" "$(nreq "$M_DIR")" 0
  eq "no daemon was started" "$(procs --daemon-loop | wc -l | tr -d ' ')" 0
  end_crit
}

# ================================================================ R8

# doc <python code>: the code runs with S, section 11 of references/running.md, and its sentences.
# shellcheck disable=SC2016  # the backticks are of the document, in python
doc() {
  python3 -B -c 'import re, sys
text = open(sys.argv[1], encoding="utf-8").read()
S = re.search(r"^## 11\. .*?(?=^## |\Z)", text, re.M | re.S).group(0)
sentences = re.split(r"(?<=[.!?])\s+|\n[ \t]*\n", S)
def named(*words): return [s for s in sentences if all("`%s`" % w in s for w in words)]
def missing(*words): return [w for w in words if "`%s`" % w not in S]
'"$1" "$SKILL/references/running.md" 2>&1
}
TOKEN_NAMES='"gen_ai.usage.input_tokens", "gen_ai.usage.cache_read.input_tokens", "gen_ai.usage.cache_creation.input_tokens"'

c_R8_AC1() {
  begin R8.AC1
  eq "the three token attributes are named" "$(doc "print(missing($TOKEN_NAMES))")" "[]"
  eq "a sentence says the cache counts are included" "$(doc "print(any(re.search(r'included|parts? of', s) for s in named($TOKEN_NAMES)))")" "True"
  end_crit
}

c_R8_AC2() {
  begin R8.AC2
  eq "a sentence calls one name the alias of the other" "$(doc 'print(any("alias" in s for s in named("agent.name", "gen_ai.agent.name")))')" "True"
  end_crit
}

c_R8_AC3() {
  begin R8.AC3
  eq "the eight resource attributes are named" "$(doc 'print(missing("service.version", "telemetry.sdk.name", "telemetry.sdk.language",
    "telemetry.sdk.version", "deployment.environment.name", "os.type", "host.arch", "factory.base_commit"))')" "[]"
  end_crit
}

c_R8_AC4() {
  begin R8.AC4
  eq "<user>, /home/ and /Users/ are named" "$(doc 'print(missing("<user>", "/home/", "/Users/"))')" "[]"
  end_crit
}

c_R8_AC5() {
  begin R8.AC5
  eq "4 KB with the arguments and the result of a tool call" "$(doc 'print(any(re.search(r"(?<![0-9])4 KB", s) for s in named("gen_ai.tool.call.arguments", "gen_ai.tool.call.result")))')" "True"
  eq "2 KB with the thinking" "$(doc 'print(any(re.search(r"(?<![0-9])2 KB", s) for s in named("factory.thinking")))')" "True"
  eq "64 KB, truncated and the report of a cut" "$(doc 'print("64 KB" in S, missing("truncated", "factory.attr.truncated_fields", "factory.attr.<name>.original_bytes"))')" "True []"
  end_crit
}

# ================================================================ the whole file

run_criterion() {
  case $1 in
    R1.AC1) c_R1_AC1 ;; R1.AC2) c_R1_AC2 ;; R1.AC3) c_R1_AC3 ;; R1.AC4) c_R1_AC4 ;;
    R1.AC5) c_R1_AC5 ;; R1.AC6) c_R1_AC6 ;; R1.AC7) c_R1_AC7 ;;
    R2.AC1) c_R2_AC1 ;; R2.AC2) c_R2_AC2 ;; R2.AC3) c_R2_AC3 ;; R2.AC4) c_R2_AC4 ;;
    R2.AC5) c_R2_AC5 ;; R2.AC6) c_R2_AC6 ;; R2.AC7) c_R2_AC7 ;; R2.AC8) c_R2_AC8 ;;
    R2.AC9) c_R2_AC9 ;; R2.AC10) c_R2_AC10 ;; R2.AC11) c_R2_AC11 ;;
    R2.AC12) c_R2_AC12 ;; R2.AC13) c_R2_AC13 ;; R2.AC14) c_R2_AC14 ;;
    R2.AC15) c_R2_AC15 ;; R2.AC16) c_R2_AC16 ;; R2.AC17) c_R2_AC17 ;;
    R3.AC1) c_R3_AC1 ;; R3.AC2) c_R3_AC2 ;; R3.AC3) c_R3_AC3 ;; R3.AC4) c_R3_AC4 ;;
    R3.AC5) c_R3_AC5 ;; R3.AC6) c_R3_AC6 ;; R3.AC7) c_R3_AC7 ;; R3.AC8) c_R3_AC8 ;;
    R4.AC1) c_R4_AC1 ;; R4.AC2) c_R4_AC2 ;; R4.AC3) c_R4_AC3 ;; R4.AC4) c_R4_AC4 ;;
    R4.AC5) c_R4_AC5 ;; R4.AC6) c_R4_AC6 ;; R4.AC7) c_R4_AC7 ;; R4.AC8) c_R4_AC8 ;;
    R4.AC9) c_R4_AC9 ;; R4.AC10) c_R4_AC10 ;; R4.AC11) c_R4_AC11 ;;
    R4.AC12) c_R4_AC12 ;; R4.AC13) c_R4_AC13 ;; R4.AC14) c_R4_AC14 ;;
    R4.AC15) c_R4_AC15 ;; R4.AC16) c_R4_AC16 ;; R4.AC17) c_R4_AC17 ;; R4.AC18) c_R4_AC18 ;;
    R5.AC1) c_R5_AC1 ;; R5.AC2) c_R5_AC2 ;; R5.AC3) c_R5_AC3 ;; R5.AC4) c_R5_AC4 ;;
    R5.AC5) c_R5_AC5 ;; R5.AC6) c_R5_AC6 ;; R5.AC7) c_R5_AC7 ;; R5.AC8) c_R5_AC8 ;;
    R5.AC9) c_R5_AC9 ;; R5.AC10) c_R5_AC10 ;;
    R6.AC1) c_R6_AC1 ;; R6.AC2) c_R6_AC2 ;; R6.AC3) c_R6_AC3 ;; R6.AC4) c_R6_AC4 ;;
    R6.AC5) c_R6_AC5 ;;
    R7.AC1) c_R7_AC1 ;; R7.AC2) c_R7_AC2 ;; R7.AC3) c_R7_AC3 ;; R7.AC4) c_R7_AC4 ;;
    R7.AC5) c_R7_AC5 ;; R7.AC6) c_R7_AC6 ;; R7.AC7) c_R7_AC7 ;; R7.AC8) c_R7_AC8 ;;
    R7.AC9) c_R7_AC9 ;; R7.AC10) c_R7_AC10 ;; R7.AC11) c_R7_AC11 ;; R7.AC12) c_R7_AC12 ;;
    R8.AC1) c_R8_AC1 ;; R8.AC2) c_R8_AC2 ;; R8.AC3) c_R8_AC3 ;; R8.AC4) c_R8_AC4 ;; R8.AC5) c_R8_AC5 ;;
  esac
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
  if [ "$HELD_N" -eq 82 ] && [ -z "$missing" ]; then
    pass "every criterion of otel-core-and-exporter holds (82)"
  else
    fail "every criterion of otel-core-and-exporter holds (82)" "held: $HELD_N" "missing:$missing"
  fi
fi
finish
