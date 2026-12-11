#!/usr/bin/env bash
# sessions.test.sh — bin/telemetry.py: the session files of the agents, as spans.
#
#   tests/sessions.test.sh                 every criterion of agent-session-tracing
#   tests/sessions.test.sh R2.AC4 R7.AC1   only those criteria
#
# Each criterion has one function that makes its own scratch factory, its own mock collectors
# (tests/mock-collector.py, on 127.0.0.1) and its own session files, so it runs alone. Every
# run of the factory's bin/telemetry.py gets HOME=$SCRATCH/home: no session of the person who
# runs the tests is ever read. Every check of a criterion ends its name with
# "(agent-session-tracing <criterion>)", and a criterion that ran at least one check, none of
# which failed, ends with the line "criterion holds (agent-session-tracing <criterion>)".
# Nothing imports scripts/telemetry.py.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"

# What the person who runs the tests has in the environment must not reach the script.
for v in $(env | sed -n 's/^\(OTEL_[A-Za-z0-9_]*\)=.*/\1/p') FACTORY_OTEL_CAPTURE CLAUDE_CONFIG_DIR HERDR_ENV \
  http_proxy https_proxy HTTP_PROXY HTTPS_PROXY ALL_PROXY all_proxy; do
  unset "$v"
done
export no_proxy=127.0.0.1 NO_PROXY=127.0.0.1 PYTHONDONTWRITEBYTECODE=1

CRITERIA=" R1.AC1 R1.AC2 R1.AC3 R1.AC4 R1.AC5 R1.AC6 R1.AC7 R1.AC8 \
R2.AC1 R2.AC2 R2.AC3 R2.AC4 R2.AC5 R2.AC6 R2.AC7 R2.AC8 R2.AC9 R2.AC10 R2.AC11 R2.AC12 R2.AC13 R2.AC14 R2.AC15 R2.AC16 \
R3.AC1 R3.AC2 R3.AC3 R3.AC4 R3.AC5 R3.AC6 R3.AC7 \
R4.AC1 R4.AC2 R4.AC3 R4.AC4 R4.AC5 R4.AC6 R4.AC7 R4.AC8 R4.AC9 R4.AC10 \
R5.AC1 R5.AC2 R5.AC3 \
R6.AC1 R6.AC2 R6.AC3 R6.AC4 R6.AC5 R6.AC6 \
R7.AC1 R7.AC2 R7.AC3 R7.AC4 R7.AC5 R7.AC6 R7.AC7 \
R8.AC1 R8.AC2 R8.AC3 R8.AC4 R8.AC5 R8.AC6 R8.AC7 \
R9.AC1 R9.AC2 R9.AC3 R9.AC4 R9.AC5 R9.AC6 R9.AC7 R9.AC8 \
R10.AC1 R10.AC2 R10.AC3 R10.AC4 R10.AC5 R10.AC6 R10.AC7 R10.AC8 R10.AC9 R10.AC10 R10.AC11 \
R11.AC1 R11.AC2 R11.AC3 R11.AC4 R11.AC5 R11.AC6 \
R12.AC1 R12.AC2 R12.AC3 R12.AC4 R12.AC5 \
R13.AC1 R13.AC2 R13.AC3 R13.AC4 R13.AC5 \
R14.AC1 R14.AC2 R14.AC3 R14.AC4 R14.AC5 R14.AC6 R14.AC7 \
R15.AC1 R15.AC2 R15.AC3 R15.AC4 R15.AC5 R15.AC6 \
R16.AC1 R16.AC2 R16.AC3 R16.AC4 R16.AC5 R16.AC6 R16.AC7 \
R17.AC1 R17.AC2 R17.AC3 R17.AC4 \
R18.AC1 R18.AC2 R18.AC3 "
CUR=""; B_PASSED=0; B_FAILED=0; HELD=""; HELD_N=0
M_DIR=""; M_PORT=""; M_PID=""; MOCKN=0; TF=""; RC=0; F2=""; PI_DIR=""; CC_DIR=""; RNAME=""; QF=""

# ---------------------------------------------------------------- frame of a criterion

stop_bg() {
  local pid
  for pid in $BG_PIDS; do
    kill -KILL "$pid" 2> /dev/null
    wait "$pid" 2> /dev/null
  done
  BG_PIDS=""
}

# pidir <factory folder>, ccdir <factory folder>: the session folders the design names.
pidir() { printf '%s/home/.pi/agent/sessions/--%s--' "$SCRATCH" "$(printf '%s' "${1#/}" | tr / -)"; }
ccdir() { printf '%s/home/.claude/projects/%s' "$SCRATCH" "$(printf '%s' "$1" | sed 's/[^A-Za-z0-9-]/-/g')"; }

# begin <criterion>: a clean scratch factory, no process of the criterion before.
begin() {
  CUR=$1
  # shellcheck disable=SC2153  # PASSED and FAILED are counted by tests/lib.sh
  B_PASSED=$PASSED
  # shellcheck disable=SC2153
  B_FAILED=$FAILED
  stop_bg
  if [ -n "$SCRATCH" ]; then chmod -R u+rwx "$SCRATCH" 2> /dev/null; rm -rf "$SCRATCH"; SCRATCH=""; fi
  new_factory
  MOCKN=0; TF=""; F2=""
  mkdir -p "$SCRATCH/home"
  PI_DIR=$(pidir "$F"); CC_DIR=$(ccdir "$F")
  QF=$F; RNAME=$(sed -n 's/^ROUND="\(.*\)"$/\1/p' "$F/factory.env")
  : > "$SCRATCH/allout"
}

# end_crit: the closing line of the criterion.
end_crit() {
  stop_bg
  if [ "$PASSED" -gt "$B_PASSED" ] && [ "$FAILED" -eq "$B_FAILED" ]; then
    pass "criterion holds (agent-session-tracing $CUR)"
    HELD="$HELD $CUR"; HELD_N=$((HELD_N + 1))
  else
    fail "criterion holds (agent-session-tracing $CUR)" "checks run: $((PASSED - B_PASSED)), failed: $((FAILED - B_FAILED))"
  fi
}

nm() { printf '%s (agent-session-tracing %s)' "$1" "$CUR"; }
eq() { expect_eq "$(nm "$1")" "$2" "$3"; }      # <what> <actual> <expected>
# has <what> <text> <needle>: the text holds the needle
has() { case "$2" in *"$3"*) pass "$(nm "$1")" ;; *) fail "$(nm "$1")" "no '$3' in: $2" ;; esac; }
# lacks <what> <text> <needle>
lacks() { case "$2" in *"$3"*) fail "$(nm "$1")" "found '$3' in: $2" ;; *) pass "$(nm "$1")" ;; esac; }
# ok <what> <python code>: the code (see QPRE) prints one "ok" for each check that holds, and what
# differs for the others; at least one line is needed.
ok() {
  local out bad
  out=$(q "$M_DIR" "$2")
  bad=$(printf '%s\n' "$out" | grep -v '^ok$' | head -n 5)
  if [ -z "$out" ]; then eq "$1" "(nothing printed)" ok
  elif [ -n "$bad" ]; then eq "$1" "$bad" ok
  else eq "$1" ok ok; fi
}

# ---------------------------------------------------------------- the mock collector

# start_mock: a mock collector in $M_DIR on $M_PORT, stopped with the criterion.
start_mock() {
  MOCKN=$((MOCKN + 1)); M_DIR="$SCRATCH/mock$MOCKN"; mkdir -p "$M_DIR"
  python3 -B "$TESTS/mock-collector.py" "$M_DIR" > "$M_DIR/mock.log" 2>&1 &
  M_PID=$!
  BG_PIDS="$BG_PIDS $M_PID"
  if ! wait_for "$M_DIR/port"; then fail "$(nm "the mock collector starts")" "$(cat "$M_DIR/mock.log")"; fi
  M_PORT=$(cat "$M_DIR/port" 2> /dev/null)
}
answer() { printf '%s\n' "$2" > "$1/answer"; }        # <mock folder> "<status> [<delay ms>]"
ep() { printf 'OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:%s' "$1"; }
nreq() { if [ -f "$1/requests.jsonl" ]; then wc -l < "$1/requests.jsonl" | tr -d ' '; else echo 0; fi; }

# QPRE: what the checks know when they read the mock's requests. FROM=<n> looks only at the
# requests after the first n, UPTO=<n> only at the first n. The identifiers are computed here,
# from the formulas of the design, never by the script under test.
QPRE='
import hashlib, json, os, sys
D = sys.argv[1]
P = os.path.join(D, "requests.jsonl")
R = [json.loads(l) for l in open(P, encoding="utf-8")] if os.path.exists(P) else []
R = R[int(os.environ.get("FROM", "0")):int(os.environ.get("UPTO", "1000000"))]
def reqs(path): return [r for r in R if r["method"] == "POST" and r["path"].endswith(path)]
def spans():
    out = []
    for r in reqs("/v1/traces"):
        for x in (r["body"] or {}).get("resourceSpans", []):
            for s in x.get("scopeSpans", []):
                out.extend(s.get("spans", []))
    return out
def A(x): return {a["key"]: a["value"] for a in x.get("attributes", [])}
def V(x, key):
    value = A(x).get(key)
    return next(iter(value.values())) if value else None
def sha(text, size):
    value = hashlib.sha256(text.encode("utf-8")).hexdigest()[:size]
    return value[:-1] + "1" if set(value) == {"0"} else value
def sid(kind, session, i): return sha("%s\0%s\0%s" % (kind, session, i), 16)
def PS(c): return "pi/2026-01-01T00-00-00-000Z_" + c
def CS(c): return "claude/" + c
RID = sha("walden-agentic-factory/round\0" + os.environ["FREAL"] + "\0" + os.environ["RNAME"], 16)
def tid(item=None): return sha("trace\0" + RID + ("\0" + item if item else ""), 32)
RSPAN = sha("round.span\0" + RID, 16)
def ids(name): return sorted(s["spanId"] for s in spans() if s["name"] == name)
def exp(kind, session, *i): return sorted(sid(kind, session, x) for x in i)
def by(): return {s["spanId"]: s for s in spans()}
def turn(session, i): return by().get(sid("agent.turn", session, i))
def chat(session, i): return by().get(sid("gen_ai.chat", session, i))
def call(session, i): return by().get(sid("agent.tool_call", session, i))
def chk(got, want): print("ok" if got == want else "got %r, want %r" % (got, want))
def code(x): return x.get("status", {}).get("code")
def named(name): return [s for s in spans() if s["name"] == name]
def session(s, key, stretch=0): return sha("agent.session\0%s\0%s\0%d" % (s, key, stretch), 16)
def item_root(item): return sha("factory.item\0%s\0%s" % (RID, item), 16)
T = "\n".join(r["text"] for r in R)
'
# q <mock folder> <python code>: runs the code with the requests of the mock loaded.
q() { FREAL="$QF" RNAME="$RNAME" python3 -B -c "$QPRE
$2" "$1" 2>&1; }

# SPRE: what the checks use to write session files, from short made-up lines.
SPRE='
import json, os, sys, time
PI = os.environ["PI_DIR"]; CC = os.environ["CC_DIR"]
Z = "2026-01-01T00:00:00.000Z"
BASE_MS = 1767225600000
N = [0]
def put(path, *lines):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "a", encoding="utf-8") as h:
        for l in lines: h.write((l if isinstance(l, str) else json.dumps(l)) + "\n")
def putn(path, line):
    with open(path, "a", encoding="utf-8") as h: h.write(line if isinstance(line, str) else json.dumps(line))
def pip(c): return os.path.join(PI, "2026-01-01T00-00-00-000Z_%s.jsonl" % c)
def ccp(c): return os.path.join(CC, "%s.jsonl" % c)
def T(sec): return time.strftime("%Y-%m-%dT%H:%M:%S.000Z", time.gmtime(1767225600 + sec))
def MS(sec): return BASE_MS + int(sec * 1000)
def nid(prefix):
    N[0] += 1
    return "%s-%d" % (prefix, N[0])
def pi_head(c, name=None, model=None, provider=None):
    lines = [{"type": "session", "id": c, "timestamp": Z, "cwd": "/x"}]
    if name: lines.append({"type": "session_info", "id": nid("si"), "timestamp": Z, "name": name})
    if model: lines.append({"type": "model_change", "id": nid("mc"), "timestamp": Z, "provider": provider, "modelId": model})
    return lines
def pi_text(t): return {"type": "text", "text": t}
def pi_think(t): return {"type": "thinking", "thinking": t}
def pi_call(cid, name="bash", args=None): return {"type": "toolCall", "id": cid, "name": name, "arguments": {"command": "ls"} if args is None else args}
def pi_user(text, ms=None, ts=None):
    d = {"type": "message", "id": nid("pu"), "message": {"role": "user", "content": [{"type": "text", "text": text}], "timestamp": ms or BASE_MS}}
    if ts: d["timestamp"] = ts
    return d
def pi_asst(i, ms=None, dur=6758, parts=None, usage=None, model="m-one", provider="p-one", ts=None, **extra):
    m = {"role": "assistant", "content": parts if parts is not None else [pi_text("hi")], "timestamp": ms or BASE_MS}
    if model: m["model"] = model
    if provider: m["provider"] = provider
    if dur is not None: m["durationMs"] = dur
    if usage is None: usage = {"input": 1, "output": 2, "cacheRead": 0, "cacheWrite": 0}
    if usage is not False: m["usage"] = usage
    m.update(extra)
    d = {"type": "message", "id": i, "message": m}
    if ts: d["timestamp"] = ts
    return d
def pi_res(cid, ms=None, dur=None, text="ok", err=False, ts=None):
    m = {"role": "toolResult", "toolCallId": cid, "toolName": "bash", "content": [pi_text(text)], "isError": err, "timestamp": ms or BASE_MS}
    if dur is not None: m["durationMs"] = dur
    d = {"type": "message", "id": nid("pr"), "message": m}
    if ts: d["timestamp"] = ts
    return d
def pi_compaction(i, usage=None, ts=Z):
    d = {"type": "compaction", "id": i, "timestamp": ts, "summary": "s"}
    if usage: d["usage"] = usage
    return d
def cc(c, typ, ts=None, **kw):
    d = {"type": typ, "sessionId": c, "uuid": nid("u"), "isSidechain": False}
    if ts: d["timestamp"] = ts
    d.update(kw)
    return d
def cc_text(t): return {"type": "text", "text": t}
def cc_think(t): return {"type": "thinking", "thinking": t}
def cc_use(tid, name="bash", inp=None): return {"type": "tool_use", "id": tid, "name": name, "input": {"command": "ls"} if inp is None else inp}
def cc_user(c, text, ts=None): return cc(c, "user", ts, message={"role": "user", "content": text})
def cc_queued(c, text, ts=None, mode="prompt"): return cc(c, "attachment", ts, attachment={"type": "queued_command", "commandMode": mode, "prompt": text})
def cc_asst(c, mid, parts, ts=None, usage=None, model="c-model"):
    m = {"role": "assistant", "content": parts}
    if model: m["model"] = model
    if mid: m["id"] = mid
    m["usage"] = usage if usage is not None else {"input_tokens": 1, "output_tokens": 2, "cache_read_input_tokens": 0, "cache_creation_input_tokens": 0}
    return cc(c, "assistant", ts, message=m)
def cc_res(c, tid, text="ok", err=None, ts=None):
    part = {"type": "tool_result", "tool_use_id": tid, "content": text}
    if err is not None: part["is_error"] = err
    return cc(c, "user", ts, message={"role": "user", "content": [part]})
def marker_pi(c):
    put(pip(c), *pi_head(c), pi_user("prompt-marker-11"),
        pi_asst("pm-1", parts=[pi_think("thinking-marker-12"), pi_text("text-marker-13"), pi_call("tc-1", "bash", {"command": "echo args-marker-14"})]),
        pi_res("tc-1", text="result-marker-15"), pi_asst("pm-2", parts=[pi_text("second")]))
def marker_cc(c):
    put(ccp(c), cc_user(c, "prompt-marker-11", T(1)),
        cc_asst(c, "cm-1", [cc_think("thinking-marker-12"), cc_text("text-marker-13"), cc_use("cu-1", "bash", {"command": "echo args-marker-14"})], T(2)),
        cc_res(c, "cu-1", "result-marker-15", ts=T(3)), cc_asst(c, "cm-2", [cc_text("second")], T(4)), cc_user(c, "end", T(5)))
'
# sess <python code>: writes session files, in $PI_DIR and $CC_DIR.
sess() { PI_DIR="$PI_DIR" CC_DIR="$CC_DIR" python3 -B -c "$SPRE
$1"; }

# tel [VAR=value ...] -- <arguments>: runs the factory's bin/telemetry.py with those variables
# in its environment. $RC is its status, $SCRATCH/out and $SCRATCH/err what it printed.
tel() {
  local -a e=()
  while [ $# -gt 0 ] && [ "$1" != "--" ]; do e+=("$1"); shift; done
  shift
  RC=0
  env HOME="$SCRATCH/home" ${e[@]+"${e[@]}"} "${TF:-$F}/bin/telemetry.py" "$@" > "$SCRATCH/out" 2> "$SCRATCH/err" || RC=$?
  cat "$SCRATCH/out" "$SCRATCH/err" >> "$SCRATCH/allout"
}
once() { tel "$(ep "$M_PORT")" "$@" -- --once; }      # [VAR=value ...]
final() { tel "$(ep "$M_PORT")" "$@" -- --final; }    # [VAR=value ...]
track_daemon() { local pid; pid=$(cat "${TF:-$F}/state/telemetry/daemon.pid" 2> /dev/null); BG_PIDS="$BG_PIDS $pid"; }
# wait_spans <mock folder> <python expression>: until the expression is true of the requests that
# arrived (FROM applies), at most 10 seconds.
wait_spans() {
  local n=0
  while [ "$(q "$1" "print($2)")" != True ]; do
    n=$((n + 1))
    if [ "$n" -gt 200 ]; then return 1; fi
    sleep 0.05
  done
}
# write_status [row ...]: board/STATUS.md of the factory in $TF or $F, with these rows of "## Items".
write_status() {
  local file="${TF:-$F}/board/STATUS.md" row
  mkdir -p "$(dirname "$file")"
  rm -f "$file"
  {
    printf '# Status\n\n## Items\n\n| # | Item | Feature | Phase | Holder | Waiting for |\n| --- | --- | --- | --- | --- | --- |\n'
    if [ $# -eq 0 ]; then
      printf '%s\n' '| 1 | A | core | implementation (task 3) | wf-impl | |' '| 2 | C | session-tracing | spec | wf-spec | |'
    else
      for row in "$@"; do printf '%s\n' "$row"; done
    fi
    printf '\n## Decisions\n\n| x | y |\n'
  } > "$file"
}
# second_factory <folder> <round name>: another factory in \$SCRATCH/<folder>/factory, in \$F2 and \$TF.
second_factory() {
  ensure_factory_bin
  F2="$SCRATCH/$1/factory"
  if ! "$FACTORY_BIN" init "$F2" --name "$2" --prefix t --skill "$SKILL" > "$SCRATCH/init2.out" 2>&1; then
    fail "$(nm "factory init makes a second factory")" "$(cat "$SCRATCH/init2.out")"
  fi
  TF=$F2; QF=$F2; RNAME=$(sed -n 's/^ROUND="\(.*\)"$/\1/p' "$F2/factory.env")
  PI_DIR=$(pidir "$F2"); CC_DIR=$(ccdir "$F2")
}
# fsig <file ...>: the checksum and modification time of each file.
fsig() { local f; for f in "$@"; do printf '%s %s\n' "$(cksum < "$f")" "$(python3 -B -c 'import os, sys; print(os.stat(sys.argv[1]).st_mtime_ns)' "$f")"; done; }

# ================================================================ R1

c_R1_AC1() {
  begin R1.AC1; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1"), pi_asst("p-2"), pi_user("next"))'
  once
  eq "--once exits 0" "$RC" 0
  ok "two agent.turn spans, with the computed span identifiers" 'chk(ids("agent.turn"), exp("agent.turn", PS("s-one"), "p-1", "p-2"))'
  ok "the pi response arrives as a gen_ai.chat span" 'chk(ids("gen_ai.chat"), exp("gen_ai.chat", PS("s-one"), "p-1", "p-2"))'
  end_crit
}

c_R1_AC2() {
  begin R1.AC2; start_mock
  sess 'put(ccp("c-sess"), cc_asst("c-sess", "msg-1", [cc_text("a")], T(1)), cc_asst("c-sess", "msg-2", [cc_text("b")], T(2)), cc_user("c-sess", "next", T(3)))'
  once
  eq "--once exits 0" "$RC" 0
  ok "under ~/.claude: two turns" 'chk(ids("agent.turn"), exp("agent.turn", CS("c-sess"), "msg-1", "msg-2"))'
  ok "the Claude Code responses arrive as gen_ai.chat spans" 'chk(ids("gen_ai.chat"), exp("gen_ai.chat", CS("c-sess"), "msg-1", "msg-2"))'
  second_factory two "second round"
  start_mock
  sess 'put(ccp("c-home"), cc_asst("c-home", "home-1", [cc_text("a")], T(1)), cc_user("c-home", "next", T(2)))'
  CC_DIR="$SCRATCH/cc/projects/$(basename "$CC_DIR")" sess 'put(ccp("c-conf"), cc_asst("c-conf", "conf-1", [cc_text("a")], T(1)), cc_asst("c-conf", "conf-2", [cc_text("b")], T(2)), cc_user("c-conf", "next", T(3)))'
  once CLAUDE_CONFIG_DIR="$SCRATCH/cc"
  eq "--once with CLAUDE_CONFIG_DIR exits 0" "$RC" 0
  ok "under \$CLAUDE_CONFIG_DIR: its two responses, not the one under ~/.claude" 'chk(ids("gen_ai.chat"), exp("gen_ai.chat", CS("c-conf"), "conf-1", "conf-2"))'
  end_crit
}

c_R1_AC3() {
  begin R1.AC3; start_mock
  ln -s "$F" "$SCRATCH/l[1]"
  PI_DIR=$(pidir "$SCRATCH/l[1]") sess 'put(pip("link"), *pi_head("link"), pi_asst("link-1"))'
  sess 'put(pip("real"), *pi_head("real"), pi_asst("real-1"))'
  TF="$SCRATCH/l[1]"
  once
  eq "--once through the link exits 0" "$RC" 0
  ok "the responses of both folders, and no others" 'chk(ids("gen_ai.chat"), sorted(exp("gen_ai.chat", PS("link"), "link-1") + exp("gen_ai.chat", PS("real"), "real-1")))'
  end_crit
}

c_R1_AC4() {
  begin R1.AC4; start_mock
  PI_DIR=$(pidir "$SCRATCH/other") sess 'put(pip("o"), *pi_head("o"), pi_asst("other-p"))'
  CC_DIR=$(ccdir "$SCRATCH/other") sess 'put(ccp("o"), cc_asst("o", "other-c", [cc_text("a")], T(1)), cc_user("o", "n", T(2)))'
  CC_DIR="$CC_DIR/subagents" sess 'put(ccp("sub"), cc_asst("sub", "sub-c", [cc_text("a")], T(1)), cc_user("sub", "n", T(2)))'
  sess 'put(pip("mine"), *pi_head("mine"), pi_asst("p-1"))
side = cc_asst("mixed", "side-c", [cc_text("a")], T(1)); side["isSidechain"] = True
put(ccp("mixed"), cc_asst("mixed", "main-c", [cc_text("a")], T(2)), side, cc_user("mixed", "next", T(3)))'
  once
  eq "--once exits 0" "$RC" 0
  ok "only the session file of the factory is exported, and no sidechain line of it" 'chk(ids("gen_ai.chat"), sorted(exp("gen_ai.chat", PS("mine"), "p-1") + exp("gen_ai.chat", CS("mixed"), "main-c")))'
  end_crit
}

c_R1_AC5() {
  begin R1.AC5; start_mock
  mkdir -p "$F/state/telemetry"
  printf '%s\n' '{"kind":"span","name":"spool-1","start":1764843000,"end":1764843001}' >> "$F/state/telemetry/events.jsonl"
  once
  eq "--once exits 0" "$RC" 0
  ok "the span of the spool is sent" 'chk([s["name"] for s in spans()], ["spool-1"])'
  eq "last.json says ok" "$(json_of "$F/state/telemetry/last.json" 'd["ok"]')" true
  end_crit
}

c_R1_AC6() {
  begin R1.AC6; start_mock
  sess 'put(pip("good"), *pi_head("good"), pi_asst("p-1"), pi_asst("p-2"))'
  mkdir -p "$PI_DIR/bad.jsonl"
  if [ "$(id -u)" != 0 ]; then
    sess 'put(pip("secret"), *pi_head("secret"), pi_asst("s-1"))'
    sess 'put(ccp("locked"), cc_asst("locked", "l-1", [cc_text("a")], T(1)))'
    chmod 000 "$(PI_DIR="$PI_DIR" sess 'print(pip("secret"))')"
    chmod 000 "$CC_DIR"
  fi
  once
  chmod -R u+rwx "$SCRATCH/home" 2> /dev/null
  eq "--once exits 0" "$RC" 0
  ok "the gen_ai.chat spans of the readable session files arrive" 'chk(ids("gen_ai.chat"), exp("gen_ai.chat", PS("good"), "p-1", "p-2"))'
  eq "last.json says ok" "$(json_of "$F/state/telemetry/last.json" 'd["ok"]')" true
  end_crit
}

c_R1_AC7() {
  begin R1.AC7; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1"), pi_asst("p-2")); put(ccp("c-sess"), cc_asst("c-sess", "msg-1", [cc_text("a")], T(1)), cc_user("c-sess", "n", T(2)))'
  tel -- --once
  eq "disabled --once exits 0" "$RC" 0
  eq "disabled --once sends no request" "$(nreq "$M_DIR")" 0
  eq "state/telemetry is not created" "$(ls -d "$F/state/telemetry" 2> /dev/null)" ""
  once
  ok "contrast: the same files are sent when enabled" 'chk(len(ids("gen_ai.chat")), 3)'
  end_crit
}

c_R1_AC8() {
  begin R1.AC8; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1"), pi_asst("p-2")); put(ccp("c-held"), cc_asst("c-held", "msg-h", [cc_text("a")], T(1)))'
  local pi_file cc_file before after n
  pi_file=$(ls "$PI_DIR"/*.jsonl); cc_file="$CC_DIR/c-held.jsonl"
  before=$(fsig "$pi_file" "$cc_file")
  once
  eq "--once exits 0" "$RC" 0
  after=$(fsig "$pi_file" "$cc_file"); eq "after --once: bytes and modification time as before" "$after" "$before"
  final
  eq "--final exits 0" "$RC" 0
  after=$(fsig "$pi_file" "$cc_file"); eq "every session file is unchanged after --final" "$after" "$before"
  rm -f "$F/state/telemetry/cursors.json"
  n=$(nreq "$M_DIR")
  tel "$(ep "$M_PORT")" -- --daemon --interval 0.2
  track_daemon
  FROM=$n wait_spans "$M_DIR" 'len(ids("gen_ai.chat")) == 2'
  eq "the daemon sent the two responses again" "$(FROM=$n q "$M_DIR" 'print(ids("gen_ai.chat") == exp("gen_ai.chat", PS("s-one"), "p-1", "p-2"))')" True
  tel -- --stop
  after=$(fsig "$pi_file" "$cc_file"); eq "after the daemon's cycle: bytes and modification time as before" "$after" "$before"
  end_crit
}

# ================================================================ R2

c_R2_AC1() {
  begin R2.AC1; start_mock
  sess 'put(pip("s3"), *pi_head("s3"), pi_asst("p-1"), pi_asst("p-2"), pi_asst("p-3"), pi_user("next"))
put(ccp("cc-a"), cc_asst("cc-a", "msg-a", [cc_think("t")], T(1)), cc_asst("cc-a", "msg-a", [cc_text("x")], T(2)), cc_asst("cc-a", "msg-a", [cc_text("y")], T(3)), cc_user("cc-a", "next", T(4)))
put(ccp("cc-b"), cc_asst("cc-b", "msg-b", [cc_use("tu-1")], T(1)), cc_res("cc-b", "tu-1", "r1", ts=T(2)), cc_asst("cc-b", "msg-b", [cc_use("tu-2")], T(3)), cc_res("cc-b", "tu-2", "r2", ts=T(4)), cc_user("cc-b", "next", T(5)))
put(ccp("cc-n"), cc_asst("cc-n", None, [cc_text("x")], T(1)), cc_asst("cc-n", None, [cc_text("y")], T(2)), cc_user("cc-n", "next", T(3)))'
  once
  eq "--once exits 0" "$RC" 0
  ok "pi: three responses, three spans" 'want = exp("gen_ai.chat", PS("s3"), "p-1", "p-2", "p-3"); chk(sorted(s for s in ids("gen_ai.chat") if s in want), want)'
  ok "Claude Code: three part lines, one span" 'chk(len([s for s in ids("gen_ai.chat") if s == sid("gen_ai.chat", CS("cc-a"), "msg-a")]), 1)'
  ok "Claude Code: parts around two tool results: one turn, two tool calls as its children" 'p = sid("agent.turn", CS("cc-b"), "msg-b"); chk(sorted((s["parentSpanId"], s["spanId"]) for s in spans() if s["name"] == "agent.tool_call"), sorted((p, sid("agent.tool_call", CS("cc-b"), t)) for t in ("tu-1", "tu-2"))); chk(len([s for s in ids("agent.turn") if s == p]), 1)'
  ok "two lines without message.id stay two responses" 'chk(len([s for s in spans() if s["name"] == "gen_ai.chat" and V(s, "gen_ai.conversation.id") == "cc-n"]), 2)'
  ok "one gen_ai.chat span per complete response" 'chk(len(ids("gen_ai.chat")), 7); chk(len(set(ids("gen_ai.chat"))), 7)'
  end_crit
}

c_R2_AC2() {
  begin R2.AC2; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1", model="m-one", provider="p-one"), {"type": "model_change", "id": "mc-9", "timestamp": Z, "provider": "p-two", "modelId": "m-three"}, pi_asst("p-2", model=None, provider=None))
put(ccp("c-sess"), cc_asst("c-sess", "msg-1", [cc_text("a")], T(1), model="c-model"), cc_user("c-sess", "next", T(2)))'
  once
  keys='["gen_ai.operation.name", "gen_ai.provider.name", "gen_ai.request.model", "gen_ai.conversation.id"]'
  ok "pi: operation, provider, model, conversation" "chk([V(chat(PS(\"s-one\"), \"p-1\"), k) for k in $keys], [\"chat\", \"p-one\", \"m-one\", \"s-one\"])"
  ok "pi: provider and model of the last model_change when the response has none" 'x = chat(PS("s-one"), "p-2"); chk([V(x, "gen_ai.provider.name"), V(x, "gen_ai.request.model")], ["p-two", "m-three"])'
  ok "the gen_ai.chat span carries the four gen_ai attributes" "chk([V(chat(CS(\"c-sess\"), \"msg-1\"), k) for k in $keys], [\"chat\", \"anthropic\", \"c-model\", \"c-sess\"])"
  end_crit
}

c_R2_AC3() {
  begin R2.AC3; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1", responseModel="m-two"), pi_asst("p-2"))
put(ccp("c-sess"), cc_asst("c-sess", "msg-1", [cc_text("a")], T(1), model="c-model"), cc_asst("c-sess", "msg-1", [cc_text("b")], T(2), model=None), cc_user("c-sess", "next", T(3)))'
  once
  ok "the gen_ai.chat span carries gen_ai.response.model" 'chk(V(chat(PS("s-one"), "p-1"), "gen_ai.response.model"), "m-two")'
  ok "a pi response with responseModel carries no factory.model.inferred" 'x = chat(PS("s-one"), "p-1"); chk([V(x, "gen_ai.response.model"), "factory.model.inferred" in A(x)], ["m-two", False])'
  ok "Claude Code: the message model, kept when a later part omits it" 'x = chat(CS("c-sess"), "msg-1"); chk([V(x, "gen_ai.response.model"), V(x, "gen_ai.request.model"), "factory.model.inferred" in A(x)], ["c-model", "c-model", False])'
  end_crit
}

c_R2_AC4() {
  begin R2.AC4; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1", usage={"input": 4, "output": 196, "cacheRead": 1305, "cacheWrite": 5824}), pi_asst("p-2", usage=False))
put(ccp("c-sess"), cc_asst("c-sess", "msg-1", [cc_text("a")], T(1), usage={"input_tokens": 4, "output_tokens": 196, "cache_read_input_tokens": 1305, "cache_creation_input_tokens": 5824}), cc_user("c-sess", "next", T(2)))'
  once
  keys='["gen_ai.usage.output_tokens", "gen_ai.usage.cache_read.input_tokens", "gen_ai.usage.cache_creation.input_tokens", "gen_ai.usage.input_tokens"]'
  ok "pi: 196, 1305, 5824 and 7133, as intValue" "x = chat(PS(\"s-one\"), \"p-1\"); chk([A(x).get(k) for k in $keys], [{\"intValue\": v} for v in (\"196\", \"1305\", \"5824\", \"7133\")])"
  ok "the four token attributes of the gen_ai.chat span are integers" "x = chat(CS(\"c-sess\"), \"msg-1\"); chk([A(x).get(k) for k in $keys], [{\"intValue\": v} for v in (\"196\", \"1305\", \"5824\", \"7133\")])"
  ok "pi without usage: the four at 0" "x = chat(PS(\"s-one\"), \"p-2\"); chk([A(x).get(k) for k in $keys], [{\"intValue\": \"0\"}] * 4)"
  end_crit
}

c_R2_AC5() {
  begin R2.AC5; start_mock
  sess 'u = {"input_tokens": 1, "output_tokens": 50, "cache_read_input_tokens": 0, "cache_creation_input_tokens": 0}
put(ccp("c-t"), cc_asst("c-t", "msg-t", [cc_think("a")], T(1), usage=u), cc_asst("c-t", "msg-t", [cc_text("b")], T(2), usage=u), cc_asst("c-t", "msg-t", [cc_text("c")], T(3), usage=u), cc_user("c-t", "next", T(4)))
put(ccp("c-late"), cc_asst("c-late", "msg-late", [cc_text("a")], T(10), usage={"input_tokens": 1, "output_tokens": 7, "cache_read_input_tokens": 0, "cache_creation_input_tokens": 0}))
old = time.time() - 61
os.utime(ccp("c-late"), (old, old))'
  once
  eq "--once exits 0" "$RC" 0
  ok "three parts of 50: output tokens once" 'chk(A(chat(CS("c-t"), "msg-t")).get("gen_ai.usage.output_tokens"), {"intValue": "50"})'
  ok "the response idle for 61 seconds is sent, with 7" 'chk(A(chat(CS("c-late"), "msg-late")).get("gen_ai.usage.output_tokens"), {"intValue": "7"})'
  local n; n=$(nreq "$M_DIR")
  sess 'put(ccp("c-late"), cc_asst("c-late", "msg-late", [cc_use("tu-late")], T(11), usage={"input_tokens": 1, "output_tokens": 9, "cache_read_input_tokens": 0, "cache_creation_input_tokens": 0}), cc_res("c-late", "tu-late", "r", ts=T(12)), cc_user("c-late", "next", T(13)))'
  once
  eq "the second --once exits 0" "$RC" 0
  ok "a late part: no new response, one tool call whose parent is the turn of the delivered one" "x = [s for s in spans() if s[\"name\"] == \"agent.tool_call\"]; chk([s[\"parentSpanId\"] for s in x], [sid(\"agent.turn\", CS(\"c-late\"), \"msg-late\")]); chk(ids(\"gen_ai.chat\").count(sid(\"gen_ai.chat\", CS(\"c-late\"), \"msg-late\")), 1); chk(ids(\"agent.turn\").count(sid(\"agent.turn\", CS(\"c-late\"), \"msg-late\")), 1)"
  eq "no request was lost: the second run sent a request" "$([ "$(nreq "$M_DIR")" -gt "$n" ] && echo yes)" yes
  n=$(nreq "$M_DIR")
  sess 'put(ccp("c-late"), cc_asst("c-late", "msg-late", [cc_use("tu-gone")], T(14)), cc_res("c-late", "tu-gone", "r", ts=T(15)), cc_asst("c-late", "msg-after", [cc_text("z")], T(16)), cc_user("c-late", "last", T(17)))'
  once
  eq "the third --once exits 0" "$RC" 0
  FROM=$n ok "a tool call written after its turn was completed gets no span, and the response after it arrives" 'chk([ids("gen_ai.chat"), named("agent.tool_call")], [exp("gen_ai.chat", CS("c-late"), "msg-after"), []])'
  end_crit
}

c_R2_AC6() {
  begin R2.AC6; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1", usage={"input": 1, "output": 2, "cacheRead": 0, "cacheWrite": 0, "cost": {"total": 0.033317}}), pi_asst("p-2", usage={"input": 1, "output": 2, "cacheRead": 0, "cacheWrite": 0, "cost": {"total": 2}}))
put(ccp("c-sess"), cc_asst("c-sess", "msg-1", [cc_text("a")], T(1)), cc_user("c-sess", "next", T(2)))'
  once
  ok "the gen_ai.chat span carries the cost as a double" 'chk(A(chat(PS("s-one"), "p-1")).get("factory.cost.estimated_usd"), {"doubleValue": 0.033317})'
  ok "the integer 2 as doubleValue, not intValue" 'x = A(chat(PS("s-one"), "p-2")).get("factory.cost.estimated_usd"); chk(list(x or {}), ["doubleValue"]); chk(x["doubleValue"], 2)'
  ok "Claude Code: no cost" 'chk("factory.cost.estimated_usd" in A(chat(CS("c-sess"), "msg-1")), False)'
  end_crit
}

c_R2_AC7() {
  begin R2.AC7; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1", parts=[pi_call("tc-1")]), pi_res("tc-1"))
put(ccp("c-sess"), cc_asst("c-sess", "msg-1", [cc_use("tu-1")], T(1)), cc_res("c-sess", "tu-1", ts=T(2)), cc_user("c-sess", "next", T(3)))'
  final
  ok "agent.kind is on the agent.session, agent.turn, gen_ai.chat and agent.tool_call spans" 'x = {(s["name"], V(s, "agent.kind")) for s in spans() if V(s, "gen_ai.conversation.id") == "s-one" or s["spanId"] == sid("agent.tool_call", PS("s-one"), "tc-1")}; chk(sorted(x), sorted((n, "pi") for n in ("agent.session", "agent.turn", "gen_ai.chat", "agent.tool_call")))'
  ok "Claude Code: claude on the same four" 'x = {(s["name"], V(s, "agent.kind")) for s in spans() if V(s, "gen_ai.conversation.id") == "c-sess" or s["spanId"] == sid("agent.tool_call", CS("c-sess"), "tu-1")}; chk(sorted(x), sorted((n, "claude") for n in ("agent.session", "agent.turn", "gen_ai.chat", "agent.tool_call")))'
  end_crit
}

c_R2_AC8() {
  begin R2.AC8; start_mock
  sess 'put(pip("named"), *pi_head("named", name="wf-spec"), pi_asst("p-1", parts=[pi_call("tc-1")]), pi_res("tc-1"))
put(pip("plain"), *pi_head("plain"), pi_asst("p-2"))
put(ccp("c-sess"), cc("c-sess", "agent-name", agentName="wf-impl"), cc_asst("c-sess", "msg-1", [cc_text("a")], T(1)), cc_user("c-sess", "next", T(2)))'
  final
  ok "agent.name and gen_ai.agent.name are on the agent.session, agent.turn, gen_ai.chat and agent.tool_call spans" 'x = [by()[session(PS("named"), "")], turn(PS("named"), "p-1"), chat(PS("named"), "p-1"), call(PS("named"), "tc-1")]; chk([(V(s, "agent.name"), V(s, "gen_ai.agent.name")) for s in x], [("wf-spec", "wf-spec")] * 4)'
  ok "Claude Code: both names from agentName" 'x = [by()[session(CS("c-sess"), "")], turn(CS("c-sess"), "msg-1"), chat(CS("c-sess"), "msg-1")]; chk([(V(s, "agent.name"), V(s, "gen_ai.agent.name")) for s in x], [("wf-impl", "wf-impl")] * 3)'
  ok "an unnamed pi session carries neither" 'x = [A(s) for s in (by()[session(PS("plain"), "")], turn(PS("plain"), "p-2"), chat(PS("plain"), "p-2"))]; chk([("agent.name" in a, "gen_ai.agent.name" in a) for a in x], [(False, False)] * 3)'
  end_crit
}

c_R2_AC9() {
  begin R2.AC9; start_mock
  printf 'wf-spec\tspec\tpi\tall\t--x\n' > "$F/team.tsv"
  sess 'put(pip("a"), *pi_head("a", name="wf-spec"), pi_asst("p-1"))
put(pip("b"), *pi_head("b", name="wf-none"), pi_asst("p-2"))'
  final
  ok "agent.role is on the agent.session, agent.turn and gen_ai.chat spans" 'x = [by()[session(PS("a"), "")], turn(PS("a"), "p-1"), chat(PS("a"), "p-1")]; chk([V(s, "agent.role") for s in x], ["spec"] * 3)'
  ok "an agent without a row has no agent.role" 'x = [by()[session(PS("b"), "")], turn(PS("b"), "p-2"), chat(PS("b"), "p-2")]; chk(["agent.role" in A(s) for s in x], [False] * 3)'
  end_crit
}

c_R2_AC10() {
  begin R2.AC10; start_mock
  mkdir -p "$F/state"
  printf 'wf-spec\tp-7\tt-1\n' > "$F/state/panes.tsv"
  sess 'put(pip("a"), *pi_head("a", name="wf-spec"), pi_asst("p-1"))
put(pip("b"), *pi_head("b", name="wf-none"), pi_asst("p-2"))'
  final
  ok "agent.pane is on the agent.session, agent.turn and gen_ai.chat spans" 'x = [by()[session(PS("a"), "")], turn(PS("a"), "p-1"), chat(PS("a"), "p-1")]; chk([V(s, "agent.pane") for s in x], ["p-7"] * 3)'
  ok "an agent without a row has no agent.pane" 'x = [by()[session(PS("b"), "")], turn(PS("b"), "p-2"), chat(PS("b"), "p-2")]; chk(["agent.pane" in A(s) for s in x], [False] * 3)'
  end_crit
}

c_R2_AC11() {
  begin R2.AC11; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1", ms=1767225600000, dur=6758), pi_asst("p-2", ms=1767225620000, dur=None), pi_asst("p-3", ms=1767225630000, dur=-5))'
  once
  eq "--once exits 0" "$RC" 0
  ok "the pi gen_ai.chat span ends durationMs after its start" 'x = chat(PS("s-one"), "p-1"); chk([x["startTimeUnixNano"], x["endTimeUnixNano"]], ["1767225600000000000", "1767225606758000000"])'
  ok "no durationMs: end = start" 'x = chat(PS("s-one"), "p-2"); chk([x["startTimeUnixNano"], x["endTimeUnixNano"]], ["1767225620000000000"] * 2)'
  ok "negative durationMs: end = start" 'x = chat(PS("s-one"), "p-3"); chk([x["startTimeUnixNano"], x["endTimeUnixNano"]], ["1767225630000000000"] * 2)'
  end_crit
}

c_R2_AC12() {
  begin R2.AC12; start_mock
  sess 'put(ccp("c-one"), cc_user("c-one", "go", "2026-01-01T00:00:01.25+00:00"), cc_asst("c-one", "msg-1", [cc_think("a")], "2026-01-01T00:00:02.000Z"), cc_asst("c-one", "msg-1", [cc_text("b")], "2026-01-01T00:00:03.123456789Z"), cc_user("c-one", "next", "2026-01-01T00:00:04.000Z"))
put(ccp("c-two"), cc_asst("c-two", "msg-2", [cc_text("a")], "2026-01-01T00:00:05.250Z"), cc_user("c-two", "next", "2026-01-01T00:00:06.000Z"))'
  once
  eq "--once exits 0" "$RC" 0
  ok "the Claude Code gen_ai.chat span starts at the line before its first line and ends at its last line" 'x = chat(CS("c-one"), "msg-1"); chk([x["startTimeUnixNano"], x["endTimeUnixNano"]], ["1767225601250000000", "1767225603123456789"])'
  ok "a response on the first line starts at its own time" 'x = chat(CS("c-two"), "msg-2"); chk([x["startTimeUnixNano"], x["endTimeUnixNano"]], ["1767225605250000000"] * 2)'
  end_crit
}

c_R2_AC13() {
  begin R2.AC13; start_mock
  sess 'put(ccp("c-held"), cc_asst("c-held", "msg-h", [cc_think("a")], "2026-01-01T00:00:01.000Z"))'
  once
  ok "the first part alone: no gen_ai.chat" 'chk(ids("gen_ai.chat"), [])'
  sess 'put(ccp("c-held"), cc_asst("c-held", "msg-h", [cc_text("b")], "2026-01-01T00:00:02.500Z"), cc("c-held", "system", "2026-01-01T00:00:03.000Z", subtype="turn_duration"))'
  once
  ok "a second part and a system line: still none" 'chk(ids("gen_ai.chat"), [])'
  sess 'put(ccp("c-held"), cc_user("c-held", "next", "2026-01-01T00:00:04.000Z"))'
  once
  ok "the held Claude Code response sends no gen_ai.chat span until it is released" 'x = by()[sid("gen_ai.chat", CS("c-held"), "msg-h")]; chk([len(ids("gen_ai.chat")), x["endTimeUnixNano"]], [1, "1767225602500000000"])'
  second_factory two "second round"
  start_mock
  sess 'put(ccp("c-idle"), cc_asst("c-idle", "msg-i", [cc_think("a")], "2026-01-01T00:00:01.000Z"), cc_asst("c-idle", "msg-i", [cc_text("b")], "2026-01-01T00:00:02.000Z"))'
  once
  ok "a second file ending the same way: none" 'chk(ids("gen_ai.chat"), [])'
  sess 'old = time.time() - 61
os.utime(ccp("c-idle"), (old, old))'
  once
  ok "the file idle for 61 seconds: its response" 'chk(ids("gen_ai.chat"), exp("gen_ai.chat", CS("c-idle"), "msg-i"))'
  end_crit
}

c_R2_AC16() {
  begin R2.AC16; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1"), pi_user("next"))
put(pip("s-two"), *pi_head("s-two"), pi_asst("p-1", model=None), pi_user("next"))
put(pip("s-three"), *pi_head("s-three", model="m-state", provider="p-one"), pi_asst("p-1", model=None), pi_user("next"))'
  once
  ok "without responseModel: the requested model, marked as inferred" 'x = chat(PS("s-one"), "p-1"); chk([V(x, "gen_ai.response.model"), A(x).get("factory.model.inferred")], ["m-one", {"boolValue": True}])'
  ok "the requested model of the last model_change serves too" 'x = chat(PS("s-three"), "p-1"); chk([V(x, "gen_ai.response.model"), V(x, "factory.model.inferred")], ["m-state", True])'
  ok "with no model at all, neither attribute" 'x = chat(PS("s-two"), "p-1"); chk([k for k in ("gen_ai.request.model", "gen_ai.response.model", "factory.model.inferred") if k in A(x)], [])'
  end_crit
}

c_R2_AC14() {
  begin R2.AC14; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_compaction("cp-1", usage={"input": 1, "output": 2, "cacheRead": 3, "cacheWrite": 4}))
put(ccp("c-sess"), cc("c-sess", "system", T(1), subtype="compact_boundary"), cc_user("c-sess", "next", T(2)))'
  once
  eq "--once exits 0" "$RC" 0
  ok "pi: one agent.compaction with its tokens" 'x = [s for s in spans() if s["name"] == "agent.compaction" and s["spanId"] == sid("agent.compaction", PS("s-one"), "cp-1")]; chk(len(x), 1); chk([A(x[0]).get(k) for k in ("gen_ai.usage.output_tokens", "gen_ai.usage.cache_read.input_tokens", "gen_ai.usage.cache_creation.input_tokens", "gen_ai.usage.input_tokens")], [{"intValue": v} for v in ("2", "3", "4", "8")])'
  ok "Claude Code: one agent.compaction, no token attribute" 'x = [s for s in spans() if s["name"] == "agent.compaction" and s["spanId"] != sid("agent.compaction", PS("s-one"), "cp-1")]; chk(len(x), 1); chk([k for k in A(x[0]) if k.startswith("gen_ai.usage.")], [])'
  end_crit
}

c_R2_AC15() {
  begin R2.AC15; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1", responseId="r-one"), pi_asst("p-2"))
put(ccp("c-sess"), cc_asst("c-sess", "msg-one", [cc_text("a")], T(1)), cc_user("c-sess", "next", T(2)))'
  once
  ok "the gen_ai.chat span carries gen_ai.response.id" 'chk(V(chat(PS("s-one"), "p-1"), "gen_ai.response.id"), "r-one")'
  ok "a pi response without it has none" 'chk("gen_ai.response.id" in A(chat(PS("s-one"), "p-2")), False)'
  ok "Claude Code message.id" 'chk(V(chat(CS("c-sess"), "msg-one"), "gen_ai.response.id"), "msg-one")'
  end_crit
}

# ================================================================ R3

c_R3_AC1() {
  begin R3.AC1; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1", parts=[pi_call("tc-1"), pi_call("tc-2")]), pi_res("tc-1"), pi_res("tc-2"))
put(ccp("c-sess"), cc_asst("c-sess", "msg-1", [cc_use("tu-1"), cc_use("tu-2")], T(1)), cc_res("c-sess", "tu-1", ts=T(2)), cc_res("c-sess", "tu-2", ts=T(3)), cc_user("c-sess", "next", T(4)))'
  once
  eq "--once exits 0" "$RC" 0
  ok "pi: two agent.tool_call spans" 'chk(ids("agent.tool_call"), sorted(exp("agent.tool_call", PS("s-one"), "tc-1", "tc-2") + exp("agent.tool_call", CS("c-sess"), "tu-1", "tu-2")))'
  end_crit
}

c_R3_AC2() {
  begin R3.AC2; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1", parts=[pi_call("tc-1"), pi_call("tc-2")]), pi_res("tc-1"), pi_res("tc-2"), pi_user("next"))
put(ccp("c-sess"), cc_asst("c-sess", "msg-1", [cc_use("tu-1"), cc_use("tu-2")], T(1)), cc_res("c-sess", "tu-1", ts=T(2)), cc_res("c-sess", "tu-2", ts=T(3)), cc_user("c-sess", "next", T(4)))'
  once
  ok "pi: parent and trace of each call are the turn's" 'p = turn(PS("s-one"), "p-1"); chk([(call(PS("s-one"), c)["parentSpanId"], call(PS("s-one"), c)["traceId"]) for c in ("tc-1", "tc-2")], [(p["spanId"], p["traceId"])] * 2)'
  ok "Claude Code: the same" 'p = turn(CS("c-sess"), "msg-1"); chk([(call(CS("c-sess"), c)["parentSpanId"], call(CS("c-sess"), c)["traceId"]) for c in ("tu-1", "tu-2")], [(p["spanId"], p["traceId"])] * 2)'
  ok "the agent.tool_call span and the gen_ai.chat span of a response have its agent.turn span as parent" 'p = sid("agent.turn", PS("s-one"), "p-1"); chk([call(PS("s-one"), "tc-1")["parentSpanId"], chat(PS("s-one"), "p-1")["parentSpanId"], turn(PS("s-one"), "p-1")["spanId"]], [p, p, p])'
  end_crit
}

c_R3_AC3() {
  begin R3.AC3; start_mock
  printf 'wf-spec\tspec\tpi\tall\t--x\n' > "$F/team.tsv"
  mkdir -p "$F/state"
  printf 'wf-spec\tp-7\tt-1\n' > "$F/state/panes.tsv"
  sess 'put(pip("s-one"), *pi_head("s-one", name="wf-spec"), pi_asst("p-1", parts=[pi_call("toolu_x", "bash")]), pi_res("toolu_x"))'
  once
  ok "operation, tool name, call id" 'x = call(PS("s-one"), "toolu_x"); chk([V(x, "gen_ai.operation.name"), V(x, "gen_ai.tool.name"), V(x, "gen_ai.tool.call.id")], ["execute_tool", "bash", "toolu_x"])'
  ok "the agent attributes of the session" 'x = call(PS("s-one"), "toolu_x"); chk([V(x, k) for k in ("agent.name", "agent.kind", "agent.role", "agent.pane")], ["wf-spec", "pi", "spec", "p-7"])'
  ok "the agent.tool_call span carries execute_tool, the tool name and the call id, beside a gen_ai.chat span" 'x = call(PS("s-one"), "toolu_x"); chk([V(x, "gen_ai.operation.name"), V(x, "gen_ai.tool.name"), V(x, "gen_ai.tool.call.id"), chat(PS("s-one"), "p-1")["parentSpanId"]], ["execute_tool", "bash", "toolu_x", x["parentSpanId"]])'
  end_crit
}

c_R3_AC4() {
  begin R3.AC4; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1", parts=[pi_call("call-1"), pi_call("call-2")]), pi_res("call-1", ms=1767225610000, dur=615), pi_res("call-2", ms=1767225611000))'
  once
  eq "--once exits 0" "$RC" 0
  ok "T - 615 ms to T" 'x = call(PS("s-one"), "call-1"); chk([x["startTimeUnixNano"], x["endTimeUnixNano"]], ["1767225609385000000", "1767225610000000000"])'
  ok "no durationMs: start = end" 'x = call(PS("s-one"), "call-2"); chk([x["startTimeUnixNano"], x["endTimeUnixNano"]], ["1767225611000000000"] * 2)'
  end_crit
}

c_R3_AC5() {
  begin R3.AC5; start_mock
  sess 'put(ccp("c-sess"), cc_asst("c-sess", "msg-1", [cc_use("tu-1")], "2026-01-01T00:00:10.000Z"), cc_res("c-sess", "tu-1", ts="2026-01-01T00:00:12.500Z"), cc_user("c-sess", "next", "2026-01-01T00:00:13.000Z"))'
  once
  ok "the time of the tool_use line to the time of the result line" 'x = call(CS("c-sess"), "tu-1"); chk([x["startTimeUnixNano"], x["endTimeUnixNano"]], ["1767225610000000000", "1767225612500000000"])'
  end_crit
}

c_R3_AC6() {
  begin R3.AC6; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1", parts=[pi_call("tc-e"), pi_call("tc-f")]), pi_res("tc-e", err=True), pi_res("tc-f", err=False))
put(ccp("c-sess"), cc_asst("c-sess", "msg-1", [cc_use("tu-e"), cc_use("tu-f")], T(1)), cc_res("c-sess", "tu-e", err=True, ts=T(2)), cc_res("c-sess", "tu-f", ts=T(3)), cc_user("c-sess", "next", T(4)))'
  once
  ok "an error result: status.code 2, in pi and Claude Code" 'chk([code(call(PS("s-one"), "tc-e")), code(call(CS("c-sess"), "tu-e"))], [2, 2])'
  ok "no error: not 2" 'chk([code(call(PS("s-one"), "tc-f")) == 2, code(call(CS("c-sess"), "tu-f")) == 2], [False, False])'
  end_crit
}

c_R3_AC7() {
  begin R3.AC7; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1", parts=[pi_call("call-9")]))'
  once
  ok "the gen_ai.chat span arrives and no agent.tool_call span while the result is missing" 'chk([ids("gen_ai.chat"), ids("agent.tool_call")], [exp("gen_ai.chat", PS("s-one"), "p-1"), []])'
  local n; n=$(nreq "$M_DIR")
  sess 'put(pip("s-one"), pi_res("call-9"))'
  once
  FROM=$n ok "the result appended: exactly one tool call span" "chk(ids(\"agent.tool_call\"), exp(\"agent.tool_call\", PS(\"s-one\"), \"call-9\"))"
  n=$(nreq "$M_DIR")
  once
  eq "a third --once sends nothing" "$(nreq "$M_DIR")" "$n"
  end_crit
}

# ================================================================ R4

c_R4_AC1() {
  begin R4.AC1; start_mock; write_status
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_user("Item C: read the board"), pi_asst("p-1"), pi_asst("p-2"))
put(ccp("c-sess"), cc_user("c-sess", "Item C: read the board", T(1)), cc_asst("c-sess", "msg-1", [cc_text("a")], T(2)), cc_user("c-sess", "next", T(3)))'
  final
  ok "the agent.turn and gen_ai.chat spans after the prompt are in the trace of item C" 'chk([f(PS("s-one"), r)["traceId"] for r in ("p-1", "p-2") for f in (turn, chat)], [tid("C")] * 4)'
  ok "Claude Code: the same" 'chk([f(CS("c-sess"), "msg-1")["traceId"] for f in (turn, chat)], [tid("C")] * 2)'
  end_crit
}

c_R4_AC2() {
  begin R4.AC2; start_mock; write_status
  sess 'put(pip("a"), *pi_head("a"), pi_user("go on with board/A-core.md"), pi_asst("p-a"))
put(pip("b"), *pi_head("b"), pi_user("read board/A-otel-core-and-exporter.md"), pi_asst("p-b"))
put(pip("c"), *pi_head("c"), pi_user("compare board/A-x.md and board/C-y.md"), pi_asst("p-c"))
put(pip("d"), *pi_head("d"), pi_user("go on with board/C-session-tracing.md"), pi_asst("p-d"))'
  final
  ok "one board file: item A" 'chk(chat(PS("a"), "p-a")["traceId"], tid("A"))'
  ok "a board file whose name holds dashes: item A, not a longer id" 'chk(chat(PS("b"), "p-b")["traceId"], tid("A"))'
  ok "two board files: the trace of the round" 'chk(chat(PS("c"), "p-c")["traceId"], tid())'
  ok "the agent.turn and gen_ai.chat spans after the prompt that names board/C- are in the trace of item C" 'chk([f(PS("d"), "p-d")["traceId"] for f in (turn, chat)], [tid("C")] * 2)'
  end_crit
}

c_R4_AC3() {
  begin R4.AC3; start_mock; write_status
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_user("Item C: start"), pi_asst("p-1"), pi_user("continue"), pi_asst("p-2"), pi_user("Item A: start"), pi_asst("p-3"))'
  final
  ok "the agent.turn and gen_ai.chat spans keep the item of the last prompt that named one" 'chk([f(PS("s-one"), r)["traceId"] for r in ("p-1", "p-2", "p-3") for f in (turn, chat)], [tid("C")] * 4 + [tid("A")] * 2)'
  end_crit
}

c_R4_AC4() {
  begin R4.AC4; start_mock; write_status
  sess 'put(pip("s-one"), *pi_head("s-one"),
  pi_asst("p-1", parts=[pi_call("tc-1", "read", {"path": "wt/repo/core/x.py"})]), pi_res("tc-1"),
  pi_asst("p-2", parts=[pi_call("tc-2", "read", {"path": "wt/repo/core/y.py"}), pi_call("tc-3", "read", {"path": "wt/repo/session-tracing/z.py"})]), pi_res("tc-2"), pi_res("tc-3"))'
  final
  ok "the agent.turn and gen_ai.chat spans of the response are in the trace of the item of its worktree" 'chk([f(PS("s-one"), "p-1")["traceId"] for f in (turn, chat)], [tid("A")] * 2)'
  ok "paths of the worktrees of two items: the round" 'chk([f(PS("s-one"), "p-2")["traceId"] for f in (turn, chat)], [tid()] * 2)'
  end_crit
}

c_R4_AC5() {
  begin R4.AC5; start_mock; write_status
  sess 'put(pip("s-one"), *pi_head("s-one", name="wf-impl"), pi_asst("p-1"))'
  final
  ok "the agent.turn and gen_ai.chat spans of the response are in the trace of the item its agent holds" 'chk([f(PS("s-one"), "p-1")["traceId"] for f in (turn, chat)], [tid("A")] * 2)'
  write_status '| 1 | A | core | implementation | wf-impl | |' '| 2 | C | session-tracing | spec | wf-impl, wf-spec | |'
  sess 'put(pip("s-two"), *pi_head("s-two", name="wf-impl"), pi_asst("p-2"))'
  final
  ok "the holder of A and C: the round" 'chk(chat(PS("s-two"), "p-2")["traceId"], tid())'
  end_crit
}

c_R4_AC6() {
  begin R4.AC6; start_mock; write_status
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_user("hello"), pi_asst("p-1", parts=[pi_call("tc-1", "bash", {"command": "ls"})]), pi_res("tc-1"))'
  final
  ok "the agent.turn and gen_ai.chat spans of the response are in the trace of the round" 'chk([f(PS("s-one"), "p-1")["traceId"] for f in (turn, chat)], [tid()] * 2)'
  end_crit
}

c_R4_AC7() {
  begin R4.AC7; start_mock; write_status
  sess 'put(pip("s1"), *pi_head("s1"), pi_user("Item C: read the board"), pi_asst("p-1"))
put(pip("s2"), *pi_head("s2"), pi_asst("p-2", parts=[pi_call("tc-2", "read", {"path": "wt/repo/core/x.py"})]), pi_res("tc-2"))
put(pip("s3"), *pi_head("s3", name="wf-impl"), pi_asst("p-3"))
put(pip("s4"), *pi_head("s4"), pi_user("hello"), pi_asst("p-4"))'
  final
  keys='["factory.item.id", "factory.item.source", "factory.item.phase"]'
  ok "prompt: C, prompt" "chk([V(chat(PS(\"s1\"), \"p-1\"), k) for k in $keys], [\"C\", \"prompt\", None])"
  ok "path: A, path" "chk([V(chat(PS(\"s2\"), \"p-2\"), k) for k in $keys], [\"A\", \"path\", None])"
  ok "holder: A, holder" "chk([V(chat(PS(\"s3\"), \"p-3\"), k) for k in $keys], [\"A\", \"holder\", None])"
  ok "the round: none of them" "chk([k in A(f(PS(\"s4\"), \"p-4\")) for k in $keys for f in (turn, chat)], [False] * 6)"
  ok "the agent.turn, gen_ai.chat and agent.tool_call spans carry factory.item.id and factory.item.source and no factory.item.phase" "x = [turn(PS(\"s2\"), \"p-2\"), chat(PS(\"s2\"), \"p-2\"), call(PS(\"s2\"), \"tc-2\")]; chk([[V(s, k) for k in $keys] for s in x], [[\"A\", \"path\", None]] * 3)"
  end_crit
}

c_R4_AC8() {
  begin R4.AC8; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_user("Item C: go"), pi_asst("p-1"))'
  final
  eq "no STATUS.md: --final exits 0" "$RC" 0
  ok "without the Items table the agent.turn and gen_ai.chat spans are in the trace of the round" 'chk([f(PS("s-one"), "p-1")["traceId"] for f in (turn, chat)], [tid()] * 2)'
  second_factory two "second round"; write_status
  start_mock
  sess 'put(pip("s-two"), *pi_head("s-two"), pi_user("Item C: go"), pi_asst("p-1"))'
  once
  ok "with the table: item C" 'chk(chat(PS("s-two"), "p-1")["traceId"], tid("C"))'
  rm -f "$F2/board/STATUS.md"
  sess 'put(pip("s-two"), pi_asst("p-2"))'
  once
  eq "STATUS.md removed between cycles: --once exits 0" "$RC" 0
  ok "the new response is in the trace of the round" 'chk(chat(PS("s-two"), "p-2")["traceId"], tid())'
  end_crit
}

c_R4_AC9() {
  begin R4.AC9; start_mock; write_status
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_user("Item C: start"), pi_asst("p-1"), pi_compaction("cp-1"))
put(pip("s-two"), *pi_head("s-two"), pi_compaction("cp-2"))'
  once
  ok "a compaction after Item C: start is in the trace of C" 'x = by()[sid("agent.compaction", PS("s-one"), "cp-1")]; chk(x["traceId"], tid("C"))'
  ok "a compaction of an unnamed session: the round" 'x = by()[sid("agent.compaction", PS("s-two"), "cp-2")]; chk(x["traceId"], tid())'
  end_crit
}

c_R4_AC10() {
  begin R4.AC10; start_mock; write_status
  sess 'c = "c-q"
put(ccp(c), cc_user(c, "Item A: start", T(0)), cc_asst(c, "m-1", [cc_use("tu-1"), cc_use("tu-2")], T(10)),
    cc_res(c, "tu-1", ts=T(20)), cc_queued(c, "Item C: also this", T(15)), cc_res(c, "tu-2", ts=T(25)), cc_asst(c, "m-2", [cc_text("a")], T(30)))
c = "c-last"
put(ccp(c), cc_user(c, "Item A: start", T(0)), cc_asst(c, "m-1", [cc_use("tu-9")], T(10)),
    cc_res(c, "tu-9", ts=T(20)), cc_queued(c, "Item C: also this", T(15)), cc_asst(c, "m-2", [cc_text("a")], T(30)))
c = "c-mode"
put(ccp(c), cc_user(c, "Item A: start", T(0)), cc_asst(c, "m-1", [cc_use("tu-8")], T(10)),
    cc_res(c, "tu-8", ts=T(20)), cc_queued(c, "Item C: not a prompt", T(15), mode="bash"), cc_asst(c, "m-2", [cc_text("a")], T(30)))'
  final
  eq "--final exits 0" "$RC" 0
  ok "the turn the prompt arrived in and both its tool calls stay in the trace of A" 'x = [turn(CS("c-q"), "m-1"), call(CS("c-q"), "tu-1"), call(CS("c-q"), "tu-2")]; chk([s and s["traceId"] for s in x], [tid("A")] * 3)'
  ok "the next turn and its gen_ai.chat are in the trace of C" 'chk([turn(CS("c-q"), "m-2")["traceId"], chat(CS("c-q"), "m-2")["traceId"]], [tid("C")] * 2)'
  ok "that gen_ai.chat starts at the second tool_result, not at the time of the queued prompt" 'chk(chat(CS("c-q"), "m-2")["startTimeUnixNano"], "1767225625000000000")'
  ok "a queued prompt that is the last line before a response: the response starts at the tool_result before it" 'chk([chat(CS("c-last"), "m-2")["traceId"], chat(CS("c-last"), "m-2")["startTimeUnixNano"]], [tid("C"), "1767225620000000000"])'
  ok "a queued command that is not a prompt names no item" 'chk(chat(CS("c-mode"), "m-2")["traceId"], tid("A"))'
  second_factory two "second round"; write_status; start_mock
  sess 'c = "c-full"
put(ccp(c), cc_user(c, "Item A: start", T(0)), cc_asst(c, "m-1", [cc_use("tu-1")], T(10)),
    cc_res(c, "tu-1", ts=T(20)), cc_queued(c, "Item C: queued-marker-31", T(15)))
old = time.time() - 61
os.utime(ccp(c), (old, old))'
  once FACTORY_OTEL_CAPTURE=full
  sess 'put(ccp("c-full"), cc_asst("c-full", "m-2", [cc_text("a")], T(30)))'
  final FACTORY_OTEL_CAPTURE=full
  ok "in full capture, a queued prompt of an earlier cycle is read again as factory.prompt" 'chk([V(chat(CS("c-full"), "m-2"), "factory.prompt"), chat(CS("c-full"), "m-2")["traceId"]], ["Item C: queued-marker-31", tid("C")])'
  end_crit
}

# ================================================================ R5

c_R5_AC1() {
  begin R5.AC1; start_mock; write_status
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_user("Item C: read the board"), pi_asst("p-1"), pi_asst("p-2"))'
  final
  ok "the agent.turn span in the trace of the item has one link to the round, and its gen_ai.chat span none" 'x = [turn(PS("s-one"), r) for r in ("p-1", "p-2")]; chk([[s["links"] for s in x], [chat(PS("s-one"), r).get("links", []) for r in ("p-1", "p-2")]], [[[{"traceId": tid(), "spanId": RSPAN}]] * 2, [[]] * 2]); import re; chk(bool(re.fullmatch("[0-9a-f]{16}", RSPAN)) and set(RSPAN) != {"0"}, True)'
  end_crit
}

c_R5_AC2() {
  begin R5.AC2; start_mock; write_status
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_user("Item C: one"), pi_asst("p-1"), pi_user("next"))'
  once
  local n; n=$(nreq "$M_DIR")
  sess 'put(ccp("c-sess"), cc_user("c-sess", "Item A: two", T(1)), cc_asst("c-sess", "msg-1", [cc_text("a")], T(2)), cc_user("c-sess", "next", T(3)))'
  once
  ok "the links of both sessions, of two runs, have the same span identifier" 'x = turn(CS("c-sess"), "msg-1")["links"][0]["spanId"]; y = turn(PS("s-one"), "p-1")["links"][0]["spanId"]; chk([x, y], [RSPAN, RSPAN])'
  end_crit
}

c_R5_AC3() {
  begin R5.AC3; start_mock; write_status
  mkdir -p "$F/state/telemetry"
  printf '%s\n' '{"kind":"span","name":"spool-1","start":1764843000,"end":1764843001}' >> "$F/state/telemetry/events.jsonl"
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_user("hello"), pi_asst("p-1"))'
  final
  ok "the agent.turn span in the trace of the round has no link, and its gen_ai.chat span none" 'chk([turn(PS("s-one"), "p-1").get("links", []), chat(PS("s-one"), "p-1").get("links", [])], [[], []])'
  ok "contrast: a span of the spool without links has none" 'chk([s.get("links", []) for s in spans() if s["name"] == "spool-1"], [[]])'
  end_crit
}

# ================================================================ R6

c_R6_AC1() {
  begin R6.AC1; start_mock; write_status
  sess 'marker_pi("m-pi"); marker_cc("m-cc")'
  once
  ok "capture unset: the spans arrive" 'chk(len(ids("gen_ai.chat")), 4)'
  ok "capture unset: no body holds a marker" 'chk([m for m in ("prompt-marker-11", "thinking-marker-12", "text-marker-13", "args-marker-14", "result-marker-15") if m in T], [])'
  second_factory two "second round"
  start_mock
  sess 'marker_pi("m-pi"); marker_cc("m-cc")'
  once FACTORY_OTEL_CAPTURE=metadata
  ok "metadata: the spans arrive" 'chk(len(ids("gen_ai.chat")), 4); chk(len(ids("agent.tool_call")), 2)'
  final FACTORY_OTEL_CAPTURE=metadata
  eq "--final exits 0" "$RC" 0
  ok "after --final no received span holds a text of the session in metadata capture" 'chk([bool(named("agent.session")), [m for m in ("prompt-marker-11", "thinking-marker-12", "text-marker-13", "args-marker-14", "result-marker-15") if m in T]], [True, []])'
  end_crit
}

c_R6_AC2() {
  begin R6.AC2; start_mock
  sess 'marker_pi("m-pi"); marker_cc("m-cc")
put(pip("late"), *pi_head("late"), pi_user("prompt-marker-21"))
put(ccp("split"), cc_user("split", "go", T(1)), cc_asst("split", "msg-s", [cc_think("thinking-marker-31")], T(2)), cc_asst("split", "msg-s", [cc_text("text-marker-32")], T(3)), cc_user("split", "next", T(4)))'
  tel "$(ep "$M_PORT")" FACTORY_OTEL_CAPTURE=full -- --once
  ok "the first response of each file: prompt, thinking and text, each in an attribute" 'chk([[V(chat(s, i), k) for k in ("factory.prompt", "factory.thinking", "factory.completion")] for s, i in ((PS("m-pi"), "pm-1"), (CS("m-cc"), "cm-1"))], [["prompt-marker-11", "thinking-marker-12", "text-marker-13"]] * 2)'
  ok "the second response, after a tool result: no prompt" 'chk([[k for k, v in A(chat(s, i)).items() if "prompt-marker-11" in str(v)] + ["factory.prompt"] * ("factory.prompt" in A(chat(s, i))) for s, i in ((PS("m-pi"), "pm-2"), (CS("m-cc"), "cm-2"))], [[], []])'
  ok "Claude Code: thinking and text from two part lines" 'x = chat(CS("split"), "msg-s"); chk([V(x, "factory.thinking"), V(x, "factory.completion")], ["thinking-marker-31", "text-marker-32"])'
  sess 'put(pip("late"), pi_asst("late-1", parts=[pi_text("answer")]))'
  tel "$(ep "$M_PORT")" FACTORY_OTEL_CAPTURE=full -- --once
  ok "a prompt exported by an earlier cycle is read again for its response" 'chk(V(chat(PS("late"), "late-1"), "factory.prompt"), "prompt-marker-21")'
  tel "$(ep "$M_PORT")" FACTORY_OTEL_CAPTURE=full -- --final
  ok "the prompt, the thinking and the completion are on the gen_ai.chat span and on no agent.turn or agent.session span" 'x = [s for s in spans() if s["name"] in ("agent.turn", "agent.session")]; chk([bool(named("agent.turn")), bool(named("agent.session")), [s["name"] for s in x if any(k in A(s) for k in ("factory.prompt", "factory.thinking", "factory.completion")) or "marker" in json.dumps(s)]], [True, True, []])'
  end_crit
}

c_R6_AC3() {
  begin R6.AC3; start_mock
  sess 'marker_pi("m-pi"); marker_cc("m-cc")
put(pip("late"), *pi_head("late"), pi_asst("late-1", parts=[pi_call("tc-41", "bash", {"command": "echo args-marker-41"})]))'
  tel "$(ep "$M_PORT")" FACTORY_OTEL_CAPTURE=full -- --once
  ok "each tool call span: the arguments and the result" 'chk([[V(call(s, c), "gen_ai.tool.call.arguments") is not None and "args-marker-14" in V(call(s, c), "gen_ai.tool.call.arguments"), V(call(s, c), "gen_ai.tool.call.result")] for s, c in ((PS("m-pi"), "tc-1"), (CS("m-cc"), "cu-1"))], [[True, "result-marker-15"]] * 2)'
  sess 'put(pip("late"), pi_res("tc-41", text="result-marker-42"))'
  tel "$(ep "$M_PORT")" FACTORY_OTEL_CAPTURE=full -- --once
  ok "arguments exported by an earlier cycle are read again" 'x = call(PS("late"), "tc-41"); chk(["args-marker-41" in V(x, "gen_ai.tool.call.arguments"), V(x, "gen_ai.tool.call.result")], [True, "result-marker-42"])'
  end_crit
}

c_R6_AC4() {
  begin R6.AC4; start_mock
  sess 'bearer = "Bear" + "er " + "A" * 30
ghp = "gh" + "p_" + "B1" * 18
put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1", parts=[pi_call("tc-1", "bash", {"command": "curl -H \"Authorization: %s\" x" % bearer})]), pi_res("tc-1", text="token is " + ghp))'
  tel "$(ep "$M_PORT")" FACTORY_OTEL_CAPTURE=full -- --once
  ok "no received body holds either token" 'chk([("A" * 30) in T, ("B1" * 18) in T], [False, False])'
  ok "both attributes hold [REDACTED]" 'x = call(PS("s-one"), "tc-1"); chk(["[REDACTED]" in V(x, "gen_ai.tool.call.arguments"), "[REDACTED]" in V(x, "gen_ai.tool.call.result")], [True, True])'
  end_crit
}

c_R6_AC5() {
  begin R6.AC5; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1", parts=[pi_text("t" * 70000), pi_call("tc-1")]), pi_res("tc-1", text="r" * 70000))'
  tel "$(ep "$M_PORT")" FACTORY_OTEL_CAPTURE=full -- --final
  ok "the result arrives with at most 65536 bytes" 'chk(len(V(call(PS("s-one"), "tc-1"), "gen_ai.tool.call.result").encode()) <= 65536, True)'
  ok "its span has truncated = true" 'chk(A(call(PS("s-one"), "tc-1")).get("truncated"), {"boolValue": True})'
  ok "the cut text and truncated are on the gen_ai.chat span" 'x = chat(PS("s-one"), "p-1"); chk([len(V(x, "factory.completion").encode()) <= 65536, A(x).get("truncated")], [True, {"boolValue": True}])'
  ok "the agent.turn span has no truncated attribute" 'chk("truncated" in A(turn(PS("s-one"), "p-1")), False)'
  end_crit
}

c_R6_AC6() {
  begin R6.AC6; start_mock; write_status
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1", parts=[pi_call("tc-1", "read", {"path": "wt/repo/core/marker-file.py"})]), pi_res("tc-1"))'
  tel "$(ep "$M_PORT")" FACTORY_OTEL_CAPTURE=metadata -- --once
  ok "no body holds the file name" 'chk("marker-file" in T, False)'
  ok "the response is in the trace of the item of worktree core" 'chk(chat(PS("s-one"), "p-1")["traceId"], tid("A"))'
  tel "$(ep "$M_PORT")" FACTORY_OTEL_CAPTURE=metadata -- --final
  ok "after --final no attribute of the spans of the turn holds the path" 'chk([bool(turn(PS("s-one"), "p-1")), bool(named("agent.session")), [s["name"] for s in spans() if "marker-file" in json.dumps(s)]], [True, True, []])'
  end_crit
}

# ================================================================ R7

# first_version_entry <factory> <agent> <calls as JSON>: cursors.json of the factory as the first
# version wrote it for the pi session "old", with its ten fields and the offset at the end of the file.
first_version_entry() {
  local file
  file=$(PI_DIR="$PI_DIR" sess 'print(os.path.realpath(pip("old")))')
  mkdir -p "$1/state/telemetry"
  python3 -B -c '
import json, os, sys
path, source, agent, calls = sys.argv[1:]
entry = {"offset": os.path.getsize(source), "generation": 0, "session": {"kind": "pi", "conversation": "old",
         "agent": agent, "model": None, "provider": None, "item": None, "prompt": None, "time": "1767225600",
         "calls": json.loads(calls), "last": None}}
open(path, "w").write(json.dumps({"version": 1, "sources": {source: entry}}))' \
    "$1/state/telemetry/cursors.json" "$file" "$2" "$3"
}

c_R7_AC1() {
  begin R7.AC1; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1"), pi_asst("p-2"))'
  once
  local n; n=$(nreq "$M_DIR")
  sess 'put(pip("s-one"), pi_asst("p-3"))'
  once
  FROM=$n ok "the second --once sends only the new response" "chk(ids(\"gen_ai.chat\"), exp(\"gen_ai.chat\", PS(\"s-one\"), \"p-3\"))"
  final
  ok "over both runs and --final spans arrive and each spanId arrives once" 'x = [s["spanId"] for s in spans()]; chk([len(x) > 0, len(x) == len(set(x))], [True, True])'
  ok "--final completed the turn of the last response" 'chk(ids("agent.turn"), exp("agent.turn", PS("s-one"), "p-1", "p-2", "p-3"))'
  second_factory two "second round"
  start_mock
  sess 'lines = []
for i in range(300):
    m = "msg-%03d" % i
    lines += [cc_asst("c-big", m, [cc_use("tu-%03d" % i)], T(i * 2)), cc_res("c-big", "tu-%03d" % i, ts=T(i * 2 + 1))]
put(ccp("c-big"), *lines, cc_user("c-big", "next", T(700)))'
  once
  eq "--once on 300 responses exits 0" "$RC" 0
  ok "300 turns, 300 responses and 300 tool calls, each span identifier once" 'ms = ["msg-%03d" % i for i in range(300)]; want_t = exp("agent.turn", CS("c-big"), *ms); want_r = exp("gen_ai.chat", CS("c-big"), *ms); want_c = exp("agent.tool_call", CS("c-big"), *["tu-%03d" % i for i in range(300)]); chk([ids("agent.turn"), ids("gen_ai.chat"), ids("agent.tool_call")], [want_t, want_r, want_c])'
  ok "in two or more requests, none with more than 500 spans" 'sizes = [len(s["scopeSpans"][0]["spans"]) for r in reqs("/v1/traces") for s in r["body"]["resourceSpans"]]; chk([len(sizes) >= 2, max(sizes) <= 500], [True, True])'
  n=$(nreq "$M_DIR")
  once
  eq "a second --once sends nothing" "$(nreq "$M_DIR")" "$n"
  # a factory updated while a round runs: the entry the first version wrote, ten fields
  second_factory three "third round"
  start_mock
  sess 'put(pip("old"), *pi_head("old"), pi_asst("p-1"), pi_asst("p-2", parts=[pi_call("tc-old")]))'
  local file size
  file=$(PI_DIR="$PI_DIR" sess 'print(os.path.realpath(pip("old")))')
  size=$(wc -c < "$file" | tr -d ' ')
  mkdir -p "$F2/state/telemetry"
  python3 -B -c '
import json, sys
entry = {"offset": int(sys.argv[3]), "generation": 0, "session": {"kind": "pi", "conversation": "old",
         "agent": None, "model": None, "provider": None, "item": None, "prompt": None, "time": "1767225600",
         "calls": [{"id": "tc-old", "parent": "0123456789abcdef", "item": None, "source": None, "name": "bash",
                    "start": None, "line": 0}], "last": None}}
open(sys.argv[1], "w").write(json.dumps({"version": 1, "sources": {sys.argv[2]: entry}}))' \
    "$F2/state/telemetry/cursors.json" "$file" "$size"
  sess 'put(pip("old"), pi_asst("p-3"), pi_res("tc-old"))'
  once
  eq "--once on a first-version cursor entry exits 0" "$RC" 0
  ok "a cursor entry of the first version goes on from its offset and sends only the appended response" 'old = exp("agent.turn", PS("old"), "p-1", "p-2"); chk([ids("gen_ai.chat"), [s for s in ids("agent.turn") if s in old], [s["parentSpanId"] for s in named("agent.tool_call")]], [exp("gen_ai.chat", PS("old"), "p-3"), [], ["0123456789abcdef"]])'
  # the first time of an upgraded entry is that of its file's first line, not of the first one read
  second_factory four "fourth round"
  start_mock
  sess 'put(pip("old"), *pi_head("old", name="wf-spec"), pi_asst("p-1", ms=MS(0)))'
  first_version_entry "$F2" wf-spec '[]'
  sess 'put(pip("other"), *pi_head("other", name="wf-spec"), pi_asst("o-1", ms=MS(100), ts=T(100)))
put(pip("old"), pi_asst("p-2", ms=MS(200), ts=T(200)))'
  once
  ok "an upgraded entry started when its file did: the other session of its agent has not ended" 'chk([ids("gen_ai.chat"), named("agent.session")], [sorted(exp("gen_ai.chat", PS("old"), "p-2") + exp("gen_ai.chat", PS("other"), "o-1")), []])'
  # a factory updated while a round runs: the entry of session-trace-hierarchy, sixteen fields
  second_factory five "fifth round"
  start_mock
  sess 'put(pip("mid"), *pi_head("mid"), pi_asst("p-1"), pi_asst("p-2", parts=[pi_call("tc-mid")]))'
  file=$(PI_DIR="$PI_DIR" sess 'print(os.path.realpath(pip("mid")))')
  size=$(wc -c < "$file" | tr -d ' ')
  mkdir -p "$F2/state/telemetry"
  python3 -B -c '
import hashlib, json, sys
span = hashlib.sha256("agent.turn\0pi/2026-01-01T00-00-00-000Z_mid\0p-2".encode()).hexdigest()[:16]
times = {"start": 1767225600000000000, "end": 1767225606758000000}
entry = {"offset": int(sys.argv[3]), "generation": 0, "session": {"kind": "pi", "conversation": "mid",
         "agent": None, "model": "m-one", "provider": "p-one", "item": None, "prompt": None, "time": "1767225600",
         "calls": [{"id": "tc-mid", "parent": span, "item": None, "source": None, "name": "bash",
                    "start": None, "line": 0, "scope": "round", "dispatch": []}], "last": None,
         "first": "1767225600", "asked": None,
         "turn": dict(times, id="p-2", span=span, item=None, source=None, scope="round"),
         "traces": {"": dict(times, asks=[])}, "stretch": {}, "cwd": "/x"}}
open(sys.argv[1], "w").write(json.dumps({"version": 1, "sources": {sys.argv[2]: entry}}))' \
    "$F2/state/telemetry/cursors.json" "$file" "$size"
  sess 'put(pip("mid"), pi_res("tc-mid"), pi_asst("p-3"))'
  once
  eq "--once on a cursor entry of session-trace-hierarchy exits 0" "$RC" 0
  ok "a cursor entry of session-trace-hierarchy goes on from its offset and sends only the appended response" 'chk([ids("gen_ai.chat"), ids("agent.turn"), [s["parentSpanId"] for s in named("agent.tool_call")]], [exp("gen_ai.chat", PS("mid"), "p-3"), exp("agent.turn", PS("mid"), "p-2"), exp("agent.turn", PS("mid"), "p-2")])'
  end_crit
}

c_R7_AC2() {
  begin R7.AC2; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1"), pi_asst("p-2"))'
  tel "$(ep "$M_PORT")" -- --daemon --interval 0.2
  track_daemon
  wait_spans "$M_DIR" 'len(set(ids("gen_ai.chat"))) == 2'
  eq "the first daemon sent both responses" "$(q "$M_DIR" 'print(len(set(ids("gen_ai.chat"))))')" 2
  tel -- --stop
  sess 'put(pip("s-one"), pi_asst("p-3"))'
  tel "$(ep "$M_PORT")" -- --daemon --interval 0.2
  track_daemon
  wait_spans "$M_DIR" 'len(set(ids("gen_ai.chat"))) == 3'
  tel -- --stop
  ok "over all requests: three responses, each once" 'chk(ids("gen_ai.chat"), exp("gen_ai.chat", PS("s-one"), "p-1", "p-2", "p-3"))'
  final
  ok "after the restart and --final each spanId arrives once, with three gen_ai.chat and three agent.turn spans" 'x = [s["spanId"] for s in spans()]; chk([len(x) == len(set(x)), ids("gen_ai.chat"), ids("agent.turn")], [True, exp("gen_ai.chat", PS("s-one"), "p-1", "p-2", "p-3"), exp("agent.turn", PS("s-one"), "p-1", "p-2", "p-3")])'
  end_crit
}

c_R7_AC3() {
  begin R7.AC3; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1", parts=[pi_call("call-9")]))'
  once
  local n; n=$(nreq "$M_DIR")
  sess 'put(pip("s-one"), pi_res("call-9"))'
  once
  FROM=$n ok "the later cycle sends the agent.tool_call span and not the gen_ai.chat span again" "chk([ids(\"gen_ai.chat\"), ids(\"agent.tool_call\")], [[], exp(\"agent.tool_call\", PS(\"s-one\"), \"call-9\")])"
  ok "over the runs the response arrived once" 'chk(ids("gen_ai.chat"), exp("gen_ai.chat", PS("s-one"), "p-1"))'
  end_crit
}

c_R7_AC4() {
  begin R7.AC4; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1", parts=[pi_call("tc-1")]), pi_res("tc-1"), pi_asst("p-2", parts=[pi_call("tc-2")]), pi_res("tc-2"), pi_user("next"))
put(ccp("c-sess"), cc_asst("c-sess", "msg-1", [cc_use("tu-1")], T(1)), cc_res("c-sess", "tu-1", ts=T(2)), cc_user("c-sess", "next", T(3)))'
  answer "$M_DIR" 503
  once
  eq "against a collector that answers 503: --once exits 1" "$RC" 1
  local n; n=$(nreq "$M_DIR")
  answer "$M_DIR" 200
  once
  eq "against one that answers 200: --once exits 0" "$RC" 0
  local want='sorted(exp("gen_ai.chat", PS("s-one"), "p-1", "p-2") + exp("gen_ai.chat", CS("c-sess"), "msg-1") + exp("agent.tool_call", PS("s-one"), "tc-1", "tc-2") + exp("agent.tool_call", CS("c-sess"), "tu-1"))'
  FROM=$n ok "the gen_ai.chat and agent.tool_call spans sent again after the failure keep their spanId" "chk(sorted(ids(\"gen_ai.chat\") + ids(\"agent.tool_call\")), $want)"
  UPTO=$n ok "what the first attempt delivered is in that set: the same identifiers" "x = set(ids(\"gen_ai.chat\") + ids(\"agent.tool_call\")); chk([len(x) > 0, x <= set($want)], [True, True])"
  end_crit
}

c_R7_AC5() {
  begin R7.AC5; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1"), pi_asst("p-2"))'
  final
  local n; n=$(nreq "$M_DIR")
  ok "the first run: the computed identifiers" 'chk(ids("gen_ai.chat"), exp("gen_ai.chat", PS("s-one"), "p-1", "p-2"))'
  rm -f "$F/state/telemetry/cursors.json"
  final
  FROM=$n ok "the agent.turn and gen_ai.chat spanIds equal the test's formula in both runs through --final" "chk([ids(\"gen_ai.chat\"), ids(\"agent.turn\")], [exp(\"gen_ai.chat\", PS(\"s-one\"), \"p-1\", \"p-2\"), exp(\"agent.turn\", PS(\"s-one\"), \"p-1\", \"p-2\")])"
  UPTO=$n ok "and in the first run" 'chk(ids("agent.turn"), exp("agent.turn", PS("s-one"), "p-1", "p-2"))'
  n=$(nreq "$M_DIR")
  python3 -B -c '
import json, sys
p = sys.argv[1]
d = json.load(open(p))
for k, v in d["sources"].items():
    if k.endswith(".jsonl"): v["session"] = 5
open(p, "w").write(json.dumps(d))' "$F/state/telemetry/cursors.json"
  sess 'put(pip("s-one"), pi_asst("p-3"))'
  once
  eq "a damaged session object: --once exits 0" "$RC" 0
  FROM=$n ok "the file is read again: p-1, p-2 and p-3 with their identifiers" "chk(ids(\"gen_ai.chat\"), exp(\"gen_ai.chat\", PS(\"s-one\"), \"p-1\", \"p-2\", \"p-3\"))"
  end_crit
}

c_R7_AC6() {
  begin R7.AC6; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1"), "not json", "{\"type\": \"message\", \"x\": NaN}")
putn(pip("s-one"), pi_asst("p-2"))'
  once
  eq "--once exits 0" "$RC" 0
  ok "the response before the bad lines: one span" 'chk(ids("gen_ai.chat"), exp("gen_ai.chat", PS("s-one"), "p-1"))'
  local n; n=$(nreq "$M_DIR")
  sess 'putn(pip("s-one"), "\n")'
  once
  FROM=$n ok "the gen_ai.chat spans around the invalid and the incomplete lines arrive" "chk(ids(\"gen_ai.chat\"), exp(\"gen_ai.chat\", PS(\"s-one\"), \"p-2\"))"
  n=$(nreq "$M_DIR")
  once
  eq "a third --once sends nothing" "$(nreq "$M_DIR")" "$n"
  end_crit
}

c_R7_AC7() {
  begin R7.AC7; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1"), pi_asst("p-2"), pi_asst("p-3"))'
  once
  local n; n=$(nreq "$M_DIR")
  sess 'path = pip("s-one"); new = path + ".new"; put(new, *pi_head("s-one"), pi_asst("p-new")); os.replace(new, path)'
  once
  eq "--once exits 0" "$RC" 0
  FROM=$n ok "the gen_ai.chat span of the shortened file is sent again" "chk(ids(\"gen_ai.chat\"), exp(\"gen_ai.chat\", PS(\"s-one\"), \"p-new\"))"
  end_crit
}

c_R8_AC1() {
  begin R8.AC1; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_user("go"), pi_asst("p-1", parts=[pi_call("tc-1")]), pi_res("tc-1"), pi_asst("p-2"), pi_user("next"))
put(ccp("c-sess"), cc_user("c-sess", "go", T(1)), cc_asst("c-sess", "msg-1", [cc_use("tu-1")], T(2)), cc_res("c-sess", "tu-1", ts=T(3)), cc_asst("c-sess", "msg-2", [cc_text("a")], T(4)), cc_user("c-sess", "next", T(5)))'
  once
  eq "--once exits 0" "$RC" 0
  ok "pi: two agent.turn spans with the computed identifiers" 'want = exp("agent.turn", PS("s-one"), "p-1", "p-2"); chk(sorted(s for s in ids("agent.turn") if s in want), want)'
  ok "Claude Code: two" 'want = exp("agent.turn", CS("c-sess"), "msg-1", "msg-2"); chk(sorted(s for s in ids("agent.turn") if s in want), want)'
  ok "and no other" 'chk(len(ids("agent.turn")), 4)'
  end_crit
}

c_R8_AC2() {
  begin R8.AC2; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1", parts=[pi_call("tc-1")]), pi_res("tc-1"))'
  once
  ok "the response and its tool call are sent, and no agent.turn" 'chk([ids("gen_ai.chat"), ids("agent.tool_call"), ids("agent.turn")], [exp("gen_ai.chat", PS("s-one"), "p-1"), exp("agent.tool_call", PS("s-one"), "tc-1"), []])'
  local n; n=$(nreq "$M_DIR")
  sess 'put(pip("s-one"), pi_user("next"))'
  once
  FROM=$n ok "after a prompt, the next --once sends that agent.turn span" "chk(ids(\"agent.turn\"), exp(\"agent.turn\", PS(\"s-one\"), \"p-1\"))"
  once
  ok "once only" 'chk(ids("agent.turn"), exp("agent.turn", PS("s-one"), "p-1"))'
  end_crit
}

c_R8_AC3() {
  begin R8.AC3; start_mock; write_status
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_user("Item C: go"), pi_asst("p-1", parts=[pi_call("tc-1")]), pi_res("tc-1"), pi_asst("p-2"), pi_user("next"))
put(ccp("c-sess"), cc_asst("c-sess", "msg-1", [cc_text("a")], T(1)), cc_user("c-sess", "next", T(2)))'
  once
  ok "each gen_ai.chat span: the child of the agent.turn span of its response, in the same trace" 'pairs = [(PS("s-one"), "p-1"), (PS("s-one"), "p-2"), (CS("c-sess"), "msg-1")]; chk([(chat(s, i)["parentSpanId"], chat(s, i)["traceId"]) for s, i in pairs], [(sid("agent.turn", s, i), turn(s, i)["traceId"]) for s, i in pairs])'
  end_crit
}

c_R8_AC4() {
  begin R8.AC4; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1", ms=1767225600000, dur=1000, parts=[pi_call("tc-1")]), pi_res("tc-1", ms=1767225605000, dur=3000), pi_user("next"))
put(ccp("c-sess"), cc_asst("c-sess", "msg-1", [cc_use("tu-1")], "2026-01-01T00:00:00.000Z"), cc_res("c-sess", "tu-1", ts="2026-01-01T00:00:40.000Z"), cc_user("c-sess", "next", "2026-01-01T00:00:50.000Z"))'
  once
  ok "pi: from the start of the response to the end of its tool call" 'x = turn(PS("s-one"), "p-1"); chk([x["startTimeUnixNano"], x["endTimeUnixNano"]], ["1767225600000000000", "1767225605000000000"])'
  ok "Claude Code: the turn ends at the time of the last tool_result line" 'x = turn(CS("c-sess"), "msg-1"); chk([x["startTimeUnixNano"], x["endTimeUnixNano"]], ["1767225600000000000", "1767225640000000000"])'
  end_crit
}

c_R8_AC5() {
  begin R8.AC5; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1", ms=1767225600000, dur=1000, parts=[pi_call("tc-1")]), pi_user("next"))'
  once
  ok "the turn has the times of its gen_ai.chat span, and no tool call is sent" 'x = turn(PS("s-one"), "p-1"); c = chat(PS("s-one"), "p-1"); chk([x["startTimeUnixNano"], x["endTimeUnixNano"], ids("agent.tool_call")], [c["startTimeUnixNano"], c["endTimeUnixNano"], []])'
  local n; n=$(nreq "$M_DIR")
  sess 'put(pip("s-one"), pi_res("tc-1", ms=1767225609000))'
  once
  ok "a result read later sends no tool call either" 'chk(ids("agent.tool_call"), [])'
  eq "--once exits 0" "$RC" 0
  end_crit
}

c_R8_AC6() {
  begin R8.AC6; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1"), pi_user("next"))'
  once
  ok "the agent.turn span carries the conversation" 'chk(V(turn(PS("s-one"), "p-1"), "gen_ai.conversation.id"), "s-one")'
  end_crit
}

c_R8_AC7() {
  begin R8.AC7; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1", usage={"input": 4, "output": 5, "cacheRead": 0, "cacheWrite": 0, "cost": {"total": 0.25}}), pi_user("next"))'
  once
  ok "the agent.turn span has no token and no cost attribute" 'chk([k for k in A(turn(PS("s-one"), "p-1")) if k.startswith("gen_ai.usage.") or k == "factory.cost.estimated_usd"], [])'
  ok "its gen_ai.chat span has them" 'x = A(chat(PS("s-one"), "p-1")); chk([x.get("gen_ai.usage.output_tokens"), x.get("factory.cost.estimated_usd")], [{"intValue": "5"}, {"doubleValue": 0.25}])'
  end_crit
}

c_R9_AC1() {
  begin R9.AC1; start_mock; write_status
  sess 'put(pip("s-c"), *pi_head("s-c"), pi_user("Item C: go"), pi_asst("p-1"), pi_asst("p-2"))
put(ccp("c-two"), cc_user("c-two", "Item C: go", T(1)), cc_asst("c-two", "m-1", [cc_text("a")], T(2)), cc_user("c-two", "Item A: now", T(3)), cc_asst("c-two", "m-2", [cc_text("b")], T(4)))'
  final
  eq "--final exits 0" "$RC" 0
  ok "pi: one agent.session, in the trace of item C" 'chk([(s["spanId"], s["traceId"]) for s in named("agent.session") if s["spanId"] == session(PS("s-c"), "C")], [(session(PS("s-c"), "C"), tid("C"))])'
  ok "Claude Code: two, one in each trace" 'got = sorted((s["spanId"], s["traceId"]) for s in named("agent.session") if s["spanId"] != session(PS("s-c"), "C")); chk(got, sorted([(session(CS("c-two"), "C"), tid("C")), (session(CS("c-two"), "A"), tid("A"))]))'
  ok "three agent.session spans in all" 'chk(len(named("agent.session")), 3)'
  end_crit
}

c_R9_AC2() {
  begin R9.AC2; start_mock
  sess 'put(ccp("one"), cc("one", "agent-name", agentName="wf-spec"), cc_user("one", "go", T(1)), cc_asst("one", "m-1", [cc_text("a")], T(2)), cc_user("one", "next", T(3)))'
  once
  eq "--once exits 0" "$RC" 0
  ok "the only file of its agent: no agent.session span" 'chk([ids("gen_ai.chat") != [], named("agent.session")], [True, []])'
  sess 'put(ccp("two"), cc("two", "agent-name", agentName="wf-spec"), cc_user("two", "go", T(10)), cc_asst("two", "m-2", [cc_text("a")], T(11)), cc_user("two", "next", T(12)))'
  once
  ok "a later file of the same agent: the agent.session of the first file, and none of the second" 'chk([s["spanId"] for s in named("agent.session")], [session(CS("one"), "")])'
  once
  ok "sent once" 'chk(len(named("agent.session")), 1)'
  end_crit
}

c_R9_AC3() {
  begin R9.AC3; start_mock; write_status
  sess 'put(pip("s-c"), *pi_head("s-c"), pi_user("Item C: go"), pi_asst("p-1"), pi_compaction("cp-1"), pi_asst("p-2"))
put(ccp("c-two"), cc_user("c-two", "Item C: go", T(1)), cc_asst("c-two", "m-1", [cc_text("a")], T(2)), cc_user("c-two", "Item A: now", T(3)), cc("c-two", "system", T(4), subtype="compact_boundary"), cc_asst("c-two", "m-2", [cc_text("b")], T(5)))'
  final
  ok "every agent.turn and agent.compaction: the child of the agent.session of its file and trace" 'x = [s for s in spans() if s["name"] in ("agent.turn", "agent.compaction")]; want = {tid("C"): {session(PS("s-c"), "C"), session(CS("c-two"), "C")}, tid("A"): {session(CS("c-two"), "A")}}; chk([len(x), all(s["parentSpanId"] in want[s["traceId"]] for s in x)], [6, True])'
  ok "pi: both turns and the compaction have its session as parent" 'p = session(PS("s-c"), "C"); comp = by()[sid("agent.compaction", PS("s-c"), "cp-1")]; chk([comp["parentSpanId"], turn(PS("s-c"), "p-1")["parentSpanId"], turn(PS("s-c"), "p-2")["parentSpanId"]], [p] * 3)'
  end_crit
}

c_R9_AC4() {
  begin R9.AC4; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1", ms=1767225600000, dur=1000), pi_asst("p-2", ms=1767225700000, dur=5000))'
  final
  ok "from the start of the first turn to the end of the last" 'x = named("agent.session")[0]; chk([x["startTimeUnixNano"], x["endTimeUnixNano"]], ["1767225600000000000", "1767225705000000000"])'
  end_crit
}

c_R9_AC5() {
  begin R9.AC5; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1"))
put(ccp("c-sess"), cc_asst("c-sess", "m-1", [cc_text("a")], T(1)))'
  final
  ok "pi and Claude Code: the conversation of each session" 'chk(sorted((s["spanId"], V(s, "gen_ai.conversation.id")) for s in named("agent.session")), sorted([(session(PS("s-one"), ""), "s-one"), (session(CS("c-sess"), ""), "c-sess")]))'
  end_crit
}

c_R9_AC6() {
  begin R9.AC6; start_mock; write_status
  sess 'put(pip("s-c"), *pi_head("s-c"), pi_user("Item C: go"), pi_asst("p-1"))
put(pip("s-r"), *pi_head("s-r"), pi_user("hello"), pi_asst("p-2"))'
  final
  ok "the session of item C carries factory.item.id, the one of the round carries none" 'chk([V(by()[session(PS("s-c"), "C")], "factory.item.id"), "factory.item.id" in A(by()[session(PS("s-r"), "")])], ["C", False])'
  end_crit
}

c_R9_AC7() {
  begin R9.AC7; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1"))'
  final
  local n; n=$(nreq "$M_DIR")
  sess 'put(pip("s-one"), pi_user("more"), pi_asst("p-2"))'
  final
  eq "the second --final exits 0" "$RC" 0
  FROM=$n ok "one new agent.session, of stretch 1, parent of the new turn" "chk([[s['spanId'] for s in named('agent.session')], turn(PS('s-one'), 'p-2')['parentSpanId']], [[session(PS('s-one'), '', 1)], session(PS('s-one'), '', 1)])"
  ok "the first agent.session was sent once" 'chk([s["spanId"] for s in named("agent.session")].count(session(PS("s-one"), "")), 1)'
  end_crit
}

c_R9_AC8() {
  begin R9.AC8; start_mock; write_status
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_user("Item C: go"), pi_asst("p-1"), pi_asst("p-2"))'
  final
  local n; n=$(nreq "$M_DIR")
  rm -f "$F/state/telemetry/cursors.json"
  final
  UPTO=$n ok "the first run: the identifier of the formula" 'chk([s["spanId"] for s in named("agent.session")], [session(PS("s-one"), "C")])'
  FROM=$n ok "the second run, without cursors.json: the same identifier" "chk([s['spanId'] for s in named('agent.session')], [session(PS('s-one'), 'C')])"
  end_crit
}

c_R11_AC1() {
  begin R11.AC1; start_mock
  sess 'put(ccp("c-held"), cc_asst("c-held", "msg-h", [cc_text("a")], T(1)))'
  once
  ok "--once: the response is held, no turn and no session" 'chk([ids("agent.turn"), named("agent.session")], [[], []])'
  final
  eq "--final exits 0" "$RC" 0
  ok "it sends that agent.turn and that agent.session" 'chk([ids("agent.turn"), [s["spanId"] for s in named("agent.session")]], [exp("agent.turn", CS("c-held"), "msg-h"), [session(CS("c-held"), "")]])'
  local n; n=$(nreq "$M_DIR")
  sess 'put(pip("s-after"), *pi_head("s-after"), pi_asst("p-9"))'
  once
  FROM=$n ok "after a --final that succeeded, --once is not final: the response arrives, with no agent.turn and no agent.session" 'chk([ids("gen_ai.chat"), ids("agent.turn"), named("agent.session")], [exp("gen_ai.chat", PS("s-after"), "p-9"), [], []])'
  end_crit
}

c_R11_AC2() {
  begin R11.AC2; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1"))'
  local before after
  mkdir -p "$F/state/telemetry"
  printf 'keep\n' > "$F/state/telemetry/other"
  before=$(find "$F/state/telemetry" -type f | sort | while IFS= read -r f; do printf '%s %s %s\n' "$f" "$(wc -c < "$f" | tr -d ' ')" "$(cksum < "$f")"; done)
  tel -- --final
  eq "disabled --final exits 0" "$RC" 0
  eq "no request" "$(nreq "$M_DIR")" 0
  after=$(find "$F/state/telemetry" -type f | sort | while IFS= read -r f; do printf '%s %s %s\n' "$f" "$(wc -c < "$f" | tr -d ' ')" "$(cksum < "$f")"; done)
  eq "state/telemetry as before" "$after" "$before"
  rm -rf "$F/state/telemetry"
  tel -- --final
  eq "state/telemetry is not created" "$(ls -d "$F/state/telemetry" 2> /dev/null)" ""
  final
  ok "contrast: with the endpoint, --final sends spans" 'chk(len(ids("gen_ai.chat")), 1)'
  end_crit
}

c_R11_AC3() {
  begin R11.AC3; start_mock; write_status
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_user("Item C: go"), pi_asst("p-1"))'
  answer "$M_DIR" 503
  final
  eq "--final against 503 exits 1" "$RC" 1
  local n; n=$(nreq "$M_DIR")
  answer "$M_DIR" 200
  once
  eq "the following --once exits 0" "$RC" 0
  FROM=$n ok "it sends the agent.turn and the agent.session, with the computed identifiers" "chk([ids('agent.turn'), [s['spanId'] for s in named('agent.session')]], [exp('agent.turn', PS('s-one'), 'p-1'), [session(PS('s-one'), 'C')]])"
  FROM=$n ok "the factory.item and factory.round spans of the failed final export arrive with the next --once, each once" "chk([[s['spanId'] for s in named('factory.item')], [s['spanId'] for s in named('factory.round')]], [[item_root('C')], [RSPAN]])"
  n=$(nreq "$M_DIR")
  once
  eq "and the next --once sends nothing" "$(nreq "$M_DIR")" "$n"
  end_crit
}

c_R11_AC4() {
  begin R11.AC4; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1"))'
  local other
  for other in --daemon --once --stop --status --sample; do
    tel "$(ep "$M_PORT")" -- --final "$other"
    eq "--final $other exits 2" "$RC" 2
    has "--final $other prints the usage on standard error" "$(cat "$SCRATCH/err")" "usage: bin/telemetry.py"
  done
  eq "none of them sends a request" "$(nreq "$M_DIR")" 0
  end_crit
}

c_R11_AC6() {
  begin R11.AC6; start_mock
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1"))'
  answer "$M_DIR" 503
  final
  eq "--final against 503 exits with a status other than 0" "$([ "$RC" -ne 0 ] && echo yes)" yes
  end_crit
}

c_R10_AC1() {
  begin R10.AC1; start_mock; write_status '| 1 | A | core | implementation | wf-impl | |' '| 2 | B | other | spec | wf-b | |' '| 3 | C | session-tracing | spec | wf-spec | |'
  mkdir -p "$F/state/telemetry"
  printf '%s\n' '{"kind":"span","name":"spool-a","item":"A","start":1764843000,"end":1764843001}' >> "$F/state/telemetry/events.jsonl"
  sess 'put(pip("s-c"), *pi_head("s-c"), pi_user("Item C: go"), pi_asst("p-1"))'
  once
  ok "--once sends no factory.item" 'chk(named("factory.item"), [])'
  final
  eq "--final exits 0" "$RC" 0
  ok "one factory.item in the trace of A and one in the trace of C, none in B's" 'chk(sorted((s["spanId"], s["traceId"]) for s in named("factory.item")), sorted((item_root(i), tid(i)) for i in ("A", "C")))'
  end_crit
}

c_R10_AC2() {
  begin R10.AC2; start_mock; write_status
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_user("Item C: read the board"), pi_asst("p-1"), pi_user("next"))'
  once
  ok "--once sends no factory.round" 'chk(named("factory.round"), [])'
  final
  ok "one factory.round, with the trace and span of the link of the agent.turn span" 'link = turn(PS("s-one"), "p-1")["links"][0]; chk([(s["traceId"], s["spanId"]) for s in named("factory.round")], [(link["traceId"], link["spanId"])])'
  end_crit
}

c_R10_AC3() {
  begin R10.AC3; start_mock; write_status
  sess 'put(pip("s-c"), *pi_head("s-c"), pi_user("Item C: go"), pi_asst("p-1"))
put(pip("s-r"), *pi_head("s-r"), pi_user("hello"), pi_asst("p-2"))'
  final
  ok "the session of C: the child of the factory.item of C" 'chk(by()[session(PS("s-c"), "C")]["parentSpanId"], by()[item_root("C")]["spanId"])'
  ok "the session of the round: the child of factory.round" 'chk(by()[session(PS("s-r"), "")]["parentSpanId"], by()[RSPAN]["spanId"])'
  end_crit
}

# roots_setup: a pi session of item A (a turn that ends at T1), and spool spans of A and of the round.
roots_setup() {
  start_mock; write_status
  mkdir -p "$F/state/telemetry"
  printf '%s\n' '{"kind":"span","name":"spool-a","item":"A","start":1767225500,"end":1767225501}' \
    '{"kind":"span","name":"spool-r","start":1767225400,"end":1767225402}' >> "$F/state/telemetry/events.jsonl"
  sess 'put(pip("s-a"), *pi_head("s-a"), pi_user("Item A: go"), pi_asst("p-1", ms=1767225600000, dur=7000))'
}

c_R10_AC5() {
  begin R10.AC5; roots_setup
  final
  ok "from the start of the spool span to the end of the turn" 'x = by()[item_root("A")]; chk([x["startTimeUnixNano"], x["endTimeUnixNano"]], ["1767225500000000000", "1767225607000000000"])'
  end_crit
}

c_R10_AC6() {
  begin R10.AC6; roots_setup
  final
  ok "factory.round covers every span: the earliest start and the latest end" 'x = by()[RSPAN]; rest = [s for s in spans() if s["spanId"] != x["spanId"]]; chk([x["startTimeUnixNano"], x["endTimeUnixNano"]], [str(min(int(s["startTimeUnixNano"]) for s in rest)), str(max(int(s["endTimeUnixNano"]) for s in rest))])'
  ok "the earliest is that of the spool span of the round" 'chk(by()[RSPAN]["startTimeUnixNano"], "1767225400000000000")'
  end_crit
}

c_R10_AC7() {
  begin R10.AC7; roots_setup
  final
  ok "the factory.item span carries factory.item.id" 'chk(V(by()[item_root("A")], "factory.item.id"), "A")'
  end_crit
}

c_R10_AC8() {
  begin R10.AC8; roots_setup
  final
  eq "the first --final exits 0" "$RC" 0
  ok "it sends both roots" 'chk([len(named("factory.item")), len(named("factory.round"))], [1, 1])'
  local n; n=$(nreq "$M_DIR")
  sess 'put(pip("s-a"), pi_user("more"), pi_asst("p-2"))'
  final
  eq "the second --final exits 0" "$RC" 0
  FROM=$n ok "it sends neither again" "chk([named('factory.item'), named('factory.round'), len(named('agent.turn'))], [[], [], 1])"
  end_crit
}

c_R10_AC11() {
  begin R10.AC11; roots_setup
  final
  ok "one link, to the received factory.round" 'x = by()[item_root("A")]; r = named("factory.round")[0]; chk(x["links"], [{"traceId": r["traceId"], "spanId": r["spanId"]}])'
  end_crit
}

c_R11_AC5() {
  begin R11.AC5; start_mock
  P="$SCRATCH/product"
  "$F/bin/factory" init --new-product "$P" --skill "$SKILL" > "$SCRATCH/product.out" 2>&1 || fail "$(nm "a product")" "$(cat "$SCRATCH/product.out")"
  sess 'put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1"))'
  RC=0
  env -u HERDR_ENV HOME="$SCRATCH/home" "$(ep "$M_PORT")" "$F/bin/factory" close --product "$P" > "$SCRATCH/out" 2> "$SCRATCH/err" || RC=$?
  eq "bin/factory close returns" "$RC" 0
  ok "the collector received factory.round and the agent.session of the session" 'chk([[s["spanId"] for s in named("factory.round")], [s["spanId"] for s in named("agent.session")]], [[RSPAN], [session(PS("s-one"), "")]])'
  end_crit
}

c_R10_AC4() {
  begin R10.AC4; start_mock; write_status
  mkdir -p "$F/state/telemetry"
  printf '%s\n' '{"kind":"span","name":"sp-a","item":"A","start":1767225600,"end":1767225601}' \
    '{"kind":"span","name":"sp-r","start":1767225600,"end":1767225601}' \
    '{"kind":"span","name":"sp-p","item":"A","start":1767225600,"end":1767225601,"parent_span_id":"53995c3f42cd8ad8"}' >> "$F/state/telemetry/events.jsonl"
  final
  eq "--final exits 0" "$RC" 0
  ok "a span of item A without a parent: the child of the factory.item of A" 'p = {s["name"]: s for s in spans()}; chk(p["sp-a"]["parentSpanId"], by()[item_root("A")]["spanId"])'
  ok "one without an item: the child of factory.round" 'p = {s["name"]: s for s in spans()}; chk(p["sp-r"]["parentSpanId"], by()[RSPAN]["spanId"])'
  ok "one with a parent keeps it" 'p = {s["name"]: s for s in spans()}; chk(p["sp-p"]["parentSpanId"], "53995c3f42cd8ad8")'
  end_crit
}

# tree_round: a pi and a Claude Code session with prompts for items A and C, tool calls and a
# compaction, and spool spans of A and of the round written by bin/factory lock, then --final.
tree_round() {
  start_mock
  mkdir -p "$F/wt/repo/core"
  # the lock takes its item from board/events.jsonl and the git worktree it runs in
  { git init -q -b main "$F/wt/repo/core" && tgit -C "$F/wt/repo/core" commit -q --allow-empty -m first; } || fail "$(nm "the worktree of item A")"
  local had_panes=0
  if [ -f "$F/state/panes.tsv" ]; then had_panes=1; cp "$F/state/panes.tsv" "$SCRATCH/panes.saved"; fi
  mkdir -p "$F/state"
  printf 't-orchestrator\tw0:orch\n' > "$F/state/panes.tsv"
  HERDR_PANE_ID=w0:orch "$F/bin/factory" item add A --title "Item A" --kind feature --source "test" --worktree "repo=wt/repo/core" --feature core > "$SCRATCH/item-add.out" 2>&1 || fail "$(nm "item add A")" "$(cat "$SCRATCH/item-add.out")"
  if [ "$had_panes" -eq 1 ]; then mv "$SCRATCH/panes.saved" "$F/state/panes.tsv"; else rm -f "$F/state/panes.tsv"; fi
  write_status
  ( cd "$F/wt/repo/core" && env "$(ep "$M_PORT")" "$F/bin/factory" lock plain -- true ) > "$SCRATCH/lock.out" 2>&1 || fail "$(nm "the lock of item A")" "$(cat "$SCRATCH/lock.out")"
  ( cd "$F" && env "$(ep "$M_PORT")" "$F/bin/factory" lock plain -- true ) > "$SCRATCH/lock.out" 2>&1 || fail "$(nm "the lock of the round")" "$(cat "$SCRATCH/lock.out")"
  sess 'put(pip("s-t"), *pi_head("s-t"), pi_user("Item A: go", ms=MS(1)),
    pi_asst("p-1", ms=MS(2), dur=1000, parts=[pi_call("tc-1")]), pi_res("tc-1", ms=MS(5), dur=2000),
    pi_compaction("cp-1", ts=T(6)), pi_user("Item C: now", ms=MS(7)), pi_asst("p-2", ms=MS(8), dur=3000))
put(ccp("c-t"), cc_user("c-t", "Item C: go", T(20)), cc_asst("c-t", "m-1", [cc_use("tu-1")], T(22)), cc_res("c-t", "tu-1", ts=T(30)),
    cc("c-t", "system", T(31), subtype="compact_boundary"), cc_user("c-t", "Item A: now", T(40)), cc_asst("c-t", "m-2", [cc_text("a")], T(41)),
    cc_user("c-t", "hello board/", T(50)))'
  final
}

# outside_py <spans expression>: how many spans of the list have times outside their parent.
OUTSIDE_PY='
def outside(x):
    p = {s["spanId"]: s for s in x}
    n = 0
    for s in x:
        up = p.get(s.get("parentSpanId"))
        if up and (int(s["startTimeUnixNano"]) < int(up["startTimeUnixNano"]) or int(s["endTimeUnixNano"]) > int(up["endTimeUnixNano"])):
            n += 1
    return n
'

c_R10_AC9() {
  begin R10.AC9; tree_round
  eq "--final exits 0" "$RC" 0
  ok "the round has every kind of span" 'chk(sorted({s["name"] for s in spans()}), sorted({"factory.item", "factory.round", "agent.session", "agent.turn", "gen_ai.chat", "agent.tool_call", "agent.compaction", "lock.run"}))'
  ok "every received parent is there for its children, and none of them is outside it" "$OUTSIDE_PY
children = [s for s in spans() if s.get('parentSpanId')]
chk([len(children) > 8, outside(spans())], [True, 0])"
  ok "contrast: a child moved 1 second past its parent is counted" "$OUTSIDE_PY
x = json.loads(json.dumps(spans())); p = {s['spanId']: s for s in x}
child = [s for s in x if s['name'] == 'gen_ai.chat'][0]
child['endTimeUnixNano'] = str(int(p[child['parentSpanId']]['endTimeUnixNano']) + 10 ** 9)
chk(outside(x), 1)"
  end_crit
}

c_R10_AC10() {
  begin R10.AC10; tree_round
  ok "the spool spans of the round: one in the trace of A, one in that of the round" 'chk(sorted(s["traceId"] for s in spans() if s["name"] == "lock.run"), sorted([tid("A"), tid()]))'
  ok "each item trace has one span without a parent, factory.item, which every span of the trace reaches" '
def reaches(s, p, root):
    seen = set()
    while s.get("parentSpanId") in p and s["spanId"] not in seen:
        seen.add(s["spanId"]); s = p[s["parentSpanId"]]
    return s["spanId"] == root
out = []
for item in ("A", "C"):
    x = [s for s in spans() if s["traceId"] == tid(item)]
    p = {s["spanId"]: s for s in x}
    roots = [s for s in x if not s.get("parentSpanId")]
    out.append([[s["name"] for s in roots], len(x) > 4, all(reaches(s, p, roots[0]["spanId"]) for s in x)])
chk(out, [[["factory.item"], True, True]] * 2)'
  end_crit
}

c_R12_AC1() {
  begin R12.AC1; tree_round
  ok "every span, of a session or of the spool, has a factory.scope of the three values" 'x = [V(s, "factory.scope") for s in spans()]; chk([len(x) > 10, [v for v in x if v not in ("item", "round", "integration")]], [True, []])'
  end_crit
}

c_R12_AC2() {
  begin R12.AC2; start_mock; write_status
  mkdir -p "$F/state/telemetry"
  printf '%s\n' '{"kind":"span","name":"sp-a","item":"A","start":1767225600,"end":1767225601}' >> "$F/state/telemetry/events.jsonl"
  sess 'put(pip("s-c"), *pi_head("s-c"), pi_user("Item C: go"), pi_asst("p-1", parts=[pi_call("tc-1")]), pi_res("tc-1"), pi_compaction("cp-1"))'
  final
  ok "the factory.item, agent.session, agent.turn, gen_ai.chat and agent.tool_call spans of C, and a spool span of A, carry item" 'x = [by()[item_root("C")], by()[session(PS("s-c"), "C")], turn(PS("s-c"), "p-1"), chat(PS("s-c"), "p-1"), call(PS("s-c"), "tc-1"), by()[sid("agent.compaction", PS("s-c"), "cp-1")]] + [s for s in spans() if s["name"] == "sp-a"]; chk([V(s, "factory.scope") for s in x], ["item"] * 7)'
  end_crit
}

c_R12_AC3() {
  begin R12.AC3; start_mock
  printf 'wf-tester\ttester\tpi\tall\t--x\n' > "$F/team.tsv"
  sess 'put(pip("s-t"), *pi_head("s-t", name="wf-tester"), pi_asst("p-1", parts=[pi_call("tc-1")]), pi_res("tc-1"), pi_compaction("cp-1"))'
  final
  ok "the spans of a tester session in the trace of the round carry integration" 'x = [by()[session(PS("s-t"), "")], turn(PS("s-t"), "p-1"), chat(PS("s-t"), "p-1"), call(PS("s-t"), "tc-1"), by()[sid("agent.compaction", PS("s-t"), "cp-1")]]; chk([V(s, "factory.scope") for s in x], ["integration"] * 5)'
  second_factory two "second round"
  start_mock
  printf 'wf-tester\ttester\tpi\tall\t--x\n' > "$F2/team.tsv"
  sess 'put(pip("old"), *pi_head("old", name="wf-tester"), pi_asst("p-1", parts=[pi_call("tc-old")]))'
  first_version_entry "$F2" wf-tester '[{"id": "tc-old", "parent": "0123456789abcdef", "item": null, "source": null, "name": "bash", "start": null, "line": 0}]'
  sess 'put(pip("old"), pi_res("tc-old"))'
  once
  ok "a tester call that was pending in an entry of the first version carries integration" 'chk([V(s, "factory.scope") for s in named("agent.tool_call")], ["integration"])'
  end_crit
}

c_R12_AC4() {
  begin R12.AC4; start_mock; write_status
  sess 'put(pip("s-o"), *pi_head("s-o", name="wf-orchestrator"), pi_asst("p-1", parts=[pi_call("tc-1", "bash", {"command": "cd wt/repo/_integration && ls"})]), pi_res("tc-1"), pi_asst("p-2", parts=[pi_call("tc-2", "bash", {"command": "ls"})]), pi_res("tc-2"))'
  final
  ok "the turn that names wt/repo/_integration: integration" 'x = [turn(PS("s-o"), "p-1"), chat(PS("s-o"), "p-1"), call(PS("s-o"), "tc-1")]; chk([V(s, "factory.scope") for s in x], ["integration"] * 3)'
  ok "the next turn: round" 'x = [turn(PS("s-o"), "p-2"), chat(PS("s-o"), "p-2"), call(PS("s-o"), "tc-2")]; chk([V(s, "factory.scope") for s in x], ["round"] * 3)'
  end_crit
}

c_R12_AC5() {
  begin R12.AC5; start_mock; write_status
  mkdir -p "$F/state/telemetry"
  printf '%s\n' '{"kind":"span","name":"sp-r","start":1767225600,"end":1767225601}' >> "$F/state/telemetry/events.jsonl"
  sess 'put(pip("s-o"), *pi_head("s-o", name="wf-orchestrator"), pi_asst("p-1"))'
  final
  ok "factory.round, a spool span without an item and the agent.session of the round carry round" 'x = [by()[RSPAN]] + [s for s in spans() if s["name"] == "sp-r"] + [by()[session(PS("s-o"), "")]]; chk([V(s, "factory.scope") for s in x], ["round"] * 3)'
  end_crit
}

# LPRE: session lines of an orchestrator that dispatches, and of the workers it prompts.
LPRE='
def W(line, cwd): return dict(line, cwd=cwd)
def orch(c, cmd, t0, t1, cwd="/f", res_cwd=None, tu="tu-1"):
    put(ccp(c), cc(c, "agent-name", agentName="wf-orchestrator"), W(cc_user(c, "go", T(0)), cwd),
        W(cc_asst(c, "m-" + tu, [cc_use(tu, "bash", {"command": cmd})], T(t0)), cwd),
        W(cc_res(c, tu, ts=T(t1)), res_cwd or cwd))
def worker(c, name, text, t, rid="p-1"):
    put(pip(c), *(pi_head(c, name=name) + [pi_user(text, ms=MS(t)), pi_asst(rid, ms=MS(t), dur=100)]))
'
# LQ: what the checks of the links read.
LQ='
def links(s, key="C"): return by()[session(PS(s), key)].get("links", [])
def to(c, tu="tu-1", trace=None): return {"traceId": trace or tid(), "spanId": sid("agent.tool_call", CS(c), tu)}
'

# link_case <name>: another factory and another mock, for a case of its own.
link_case() { second_factory "$1" "case $1"; write_status; start_mock; }

c_R13_AC1() {
  begin R13.AC1; start_mock; write_status
  # shellcheck disable=SC2016  # the $ are those of the command the session ran, never of this shell
  sess "$LPRE"'
orch("c-orch", "B=$PWD\nherdr agent prompt wf-spec \"Item C: read $B/board\"", 0, 2)
worker("w", "wf-spec", "Item C: read /f/board", 1)'
  final
  eq "--final exits 0" "$RC" 0
  ok "the agent.session span of wf-spec in the trace of item C has one link, to that call" "$LQ"'chk([bool(call(CS("c-orch"), "tu-1")), links("w")], [True, [to("c-orch")]])'
  link_case pi
  sess 'put(pip("o"), *(pi_head("o", name="wf-orchestrator") + [pi_asst("p-o", ms=MS(0), dur=100, parts=[pi_call("tc-d", "bash", {"command": "/usr/local/bin/herdr agent prompt --wait wf-spec \"Item C: go\""})]), pi_res("tc-d", ms=MS(4), dur=4000)]))
put(pip("w"), *(pi_head("w", name="wf-spec") + [pi_user("Item C: go", ms=MS(2)), pi_asst("p-1", ms=MS(3), dur=100)]))'
  final
  ok "a pi orchestrator, an option before the agent and the path of herdr: the same" 'chk(by()[session(PS("w"), "C")].get("links", []), [{"traceId": tid(), "spanId": sid("agent.tool_call", PS("o"), "tc-d")}])'
  link_case cycles
  sess "$LPRE"'
orch("c-orch", "herdr agent prompt wf-spec \"Item C: go\"", 0, 2)
put(ccp("c-orch"), cc_user("c-orch", "next", T(3)))
worker("w", "wf-spec", "Item C: go", 1)'
  once
  ok "a first cycle delivers the call, and no agent.session" 'chk([bool(call(CS("c-orch"), "tu-1")), named("agent.session")], [True, []])'
  local n; n=$(nreq "$M_DIR")
  final
  FROM=$n ok "a later cycle that reads no call links the session to the call of the first" "$LQ"'chk([named("agent.tool_call"), links("w")], [[], [to("c-orch")]])'
  # the call is still held when the final export comes, and its file is saved after the worker session
  link_case held
  sess "$LPRE"'
orch("c-z-orch", "herdr agent prompt wf-spec \"Item C: go\"", 0, 2)
put(ccp("c-a-work"), cc("c-a-work", "agent-name", agentName="wf-spec"), cc_user("c-a-work", "Item C: go", T(1)), cc_asst("c-a-work", "m-w", [cc_text("a")], T(3)))'
  final
  ok "a call read only by the closing pass links a session that is sent before its file is saved" "$LQ"'chk(by()[session(CS("c-a-work"), "C")].get("links", []), [to("c-z-orch")])'
  end_crit
}

c_R13_AC2() {
  begin R13.AC2; start_mock; write_status
  sess "$LPRE"'
orch("c-orch", "herdr agent prompt wf-impl \"Item C: go\"", 0, 2)
worker("w", "wf-spec", "Item C: go", 1)'
  final
  ok "a call to wf-impl around the prompt: no link" "$LQ"'chk([bool(call(CS("c-orch"), "tu-1")), links("w")], [True, []])'
  link_case before
  sess "$LPRE"'
orch("c-orch", "herdr agent prompt wf-spec \"Item C: go\"", 0, 1)
worker("w", "wf-spec", "Item C: go", 5)'
  final
  ok "a call whose result is before the prompt: no link" "$LQ"'chk([bool(call(CS("c-orch"), "tu-1")), links("w")], [True, []])'
  link_case after
  sess "$LPRE"'
orch("c-orch", "herdr agent prompt wf-spec \"Item C: go\"", 3, 4)
worker("w", "wf-spec", "Item C: go", 1)'
  final
  ok "a call that starts after the prompt: no link" "$LQ"'chk([bool(call(CS("c-orch"), "tu-1")), links("w")], [True, []])'
  link_case summary
  sess "$LPRE"'
orch("c-orch", "herdr agent prompt wf-spec \"Item C: go\"", 0, 4)
put(ccp("w"), cc("w", "agent-name", agentName="wf-spec"), cc("w", "user", T(2), isCompactSummary=True, message={"role": "user", "content": "Item C: go"}),
    cc_asst("w", "m-w", [cc_text("a")], T(3)))'
  final
  ok "a compaction summary inside the window, followed by a response: no link" "$LQ"'s = by()[session(CS("w"), "C")]; chk([bool(call(CS("c-orch"), "tu-1")), s.get("links", [])], [True, []])'
  link_case text
  # shellcheck disable=SC2016  # the $ are those of the command the session ran, never of this shell
  sess "$LPRE"'
orch("c-one", "B=$PWD\nherdr agent prompt wf-spec \"Item C: read $B/board\"", 0, 6, res_cwd="/other")
orch("c-two", "herdr agent prompt wf-spec \"Item C: something else\"", 1, 5)
worker("w", "wf-spec", "Item C: read /f/board", 2)'
  final
  ok "two calls around the prompt, the earlier with its text: the link names the earlier" "$LQ"'chk(links("w"), [to("c-one")])'
  link_case latest
  sess "$LPRE"'
orch("c-one", "herdr agent prompt wf-spec \"Item C: one\"", 0, 6)
orch("c-two", "herdr agent prompt wf-spec \"Item C: two\"", 1, 5)
worker("w", "wf-spec", "Item C: three", 2)'
  final
  ok "two calls around it whose texts both differ: the later" "$LQ"'chk(links("w"), [to("c-two")])'
  link_case cd
  # shellcheck disable=SC2016  # the $ are those of the command the session ran, never of this shell
  sess "$LPRE"'
orch("c-one", "cd sub && B=$PWD\nherdr agent prompt wf-spec \"Item C: read $B/board\"", 0, 6)
orch("c-two", "herdr agent prompt wf-spec \"Item C: something else\"", 1, 5)
worker("w", "wf-spec", "Item C: read /f/sub/board", 2)'
  final
  ok "a cd before the dispatch sets PWD: the link names the earlier call, by its text" "$LQ"'chk(links("w"), [to("c-one")])'
  link_case heredoc
  sess "$LPRE"'
orch("c-orch", "cat > note <<\x27EOF\x27\nit\x27s a note: herdr agent prompt wf-spec \"no\nEOF\nherdr agent prompt wf-spec \"Item C: go\"", 0, 2)
worker("w", "wf-spec", "Item C: go", 1)'
  final
  ok "a here-document written before the herdr line: one link, to that call" "$LQ"'chk(links("w"), [to("c-orch")])'
  end_crit
}

c_R13_AC3() {
  begin R13.AC3; start_mock; write_status
  sess "$LPRE"'
put(ccp("c-orch"), cc("c-orch", "agent-name", agentName="wf-orchestrator"), cc_user("c-orch", "go", T(0)),
    cc_asst("c-orch", "m-1", [cc_use("tu-1", "bash", {"command": "herdr agent prompt wf-spec \"Item C: write the design\""})], T(0)), cc_res("c-orch", "tu-1", ts=T(2)),
    cc_asst("c-orch", "m-2", [cc_use("tu-2", "bash", {"command": "herdr agent prompt wf-spec \"Item C: correct it\""})], T(10)), cc_res("c-orch", "tu-2", ts=T(12)))
put(pip("w"), *(pi_head("w", name="wf-spec") + [pi_user("Item C: write the design", ms=MS(1)), pi_asst("p-1", ms=MS(3), dur=100),
    pi_user("Item C: correct it", ms=MS(11)), pi_asst("p-2", ms=MS(13), dur=100)]))'
  final
  ok "its agent.session span of C has two links, to the two calls" "$LQ"'chk(links("w"), [to("c-orch", "tu-1"), to("c-orch", "tu-2")])'
  link_case both
  sess "$LPRE"'
orch("c-orch", "herdr agent prompt wf-spec \"Item C: a\"; herdr agent prompt wf-impl \"Item C: b\"", 0, 4)
worker("ws", "wf-spec", "Item C: a", 1)
worker("wi", "wf-impl", "Item C: b", 2)'
  final
  ok "one call that prompts two agents: each session has one link, both to that call" "$LQ"'chk([links("ws"), links("wi")], [[to("c-orch")]] * 2)'
  end_crit
}

c_R13_AC4() {
  begin R13.AC4; start_mock; write_status
  sess 'worker = pi_head("w", name="wf-spec") + [pi_user("Item C: typed", ms=MS(1)), pi_asst("p-1", ms=MS(2), dur=100)]; put(pip("w"), *worker)'
  final
  ok "a prompt that was typed, with no call in any file around it: no links" 'chk([bool(chat(PS("w"), "p-1")), by()[session(PS("w"), "C")].get("links", [])], [True, []])'
  end_crit
}

c_R13_AC5() {
  begin R13.AC5; start_mock; write_status
  sess "$LPRE"'
orch("c-orch", "herdr agent prompt wf-spec \"Item C: also this\"", 10, 12)
put(ccp("w"), cc("w", "agent-name", agentName="wf-spec"), cc_user("w", "work", T(0)), cc_asst("w", "m-1", [cc_use("wu-1")], T(1)),
    cc_res("w", "wu-1", ts=T(15)), cc_queued("w", "Item C: also this", T(11)), cc_asst("w", "m-2", [cc_text("a")], T(16)))
put(ccp("c-orch2"), cc("c-orch2", "agent-name", agentName="wf-orchestrator"), cc_user("c-orch2", "later", T(100)))
put(ccp("w2"), cc("w2", "agent-name", agentName="wf-spec"), cc_user("w2", "later", T(100)))'
  once
  eq "--once exits 0" "$RC" 0
  ok "a queued prompt inside the window of a call, written after it: one link, to that call" "$LQ"'chk(by()[session(CS("w"), "C")].get("links", []), [to("c-orch")])'
  end_crit
}

# ================================================================ R14

# FPRE: failed tool calls. failed(c, (tool, result text), ...) writes a pi session with a call of
# each tool, its result an error; ccfailed does it for Claude Code. nine() writes the nine failed
# calls of the acceptance check of R14.AC1, each with a marker text in its result.
FPRE='
def failed(c, *cases, **kw):
    calls = [pi_call("f-%d" % i, name, {"command": "x"} if name == "bash" else {"path": "f.txt"}) for i, (name, _) in enumerate(cases)]
    put(pip(c), *(pi_head(c) + [pi_asst("p-1", parts=calls)] + [pi_res("f-%d" % i, text=text, err=kw.get("err", True)) for i, (_, text) in enumerate(cases)] + [pi_user("next")]))
def ccfailed(c, *cases):
    uses = [cc_use("f-%d" % i, name, {"command": "x"}) for i, (name, _) in enumerate(cases)]
    results = [cc_res(c, "f-%d" % i, text, err=True, ts=T(2)) for i, (_, text) in enumerate(cases)]
    put(ccp(c), cc_asst(c, "m-1", uses, T(1)), *(results + [cc_user(c, "next", T(3))]))
def nine():
    failed("nine", ("bash", "marker-1\n\nCommand exited with code 2"), ("bash", "marker-2\n\nCommand timed out after 30 seconds"),
           ("bash", "with-lock: res is still held after 60s (marker-3)\n\nCommand exited with code 75"), ("bash", "marker-4\n\nCommand aborted"),
           ("edit", "Could not find the exact text in f.txt. The old text must match exactly marker-5"), ("nope", "Tool nope not found\nmarker-6"),
           ("read", "ENOENT: no such file or directory, open marker-9"))
    ccfailed("c-nine", ("Bash", "Exit code 1\nmarker-7"), ("Write", "Permission for this action was denied by marker-8"))
'
# FQ: the failed calls of nine(), in the order of the acceptance check.
FQ='
def nine():
    pi = [call(PS("nine"), "f-%d" % i) for i in range(7)]
    return pi[:6] + [call(CS("c-nine"), "f-0"), call(CS("c-nine"), "f-1"), pi[6]]
def calls(c, n, kind=PS): return [call(kind(c), "f-%d" % i) for i in range(n)]
def types(c, n, kind=PS): return [V(s, "error.type") for s in calls(c, n, kind)]
def message(s): return s["status"].get("message")
'

c_R14_AC1() {
  begin R14.AC1; start_mock
  sess "$FPRE"'
nine()
ccfailed("c-more", ("Bash", "Permission for this command was denied by a built-in Claude Code safety check, not by the user"),
         ("Bash", "<tool_use_error>Blocked: sleep 30 followed by: echo</tool_use_error>"),
         ("Read", "File content (31550 tokens) exceeds maximum allowed tokens (25000). Use offset and limit."),
         ("Bash", "Exit code 1\nrunning\nCommand timed out after 2m"), ("Bash", "Exit code 1\nrunning\ndone"),
         ("Edit", "<tool_use_error>String to replace not found in file.</tool_use_error>"),
         ("MultiEdit", "Found 2 matches of the string to replace, but replace_all is false."),
         ("x", "<tool_use_error>No such tool available: x</tool_use_error>"), ("Bash", "[Request interrupted by user for tool use]"),
         ("Bash", "Permission to use Bash has been denied."), ("Grep", "Permission denied for Grep: no"),
         ("Bash", "Error: x\nrunning\nCommand timed out after 2m"))
failed("more", ("edit", "Could not find edits[1] in f.txt. The oldText must match exactly"),
       ("edit", "Found 3 occurrences of the text in f.txt."), ("bash", "Command timed out after 9s of work\n\nCommand exited with code 1"),
       ("read", "Command exited with code 2"), ("bash", "Operation aborted"), ("read", "Validation failed for tool \"read\""),
       ("write", "with-lock: res is still held after 60s\n\nCommand exited with code 75"),
       ("bash", "with-lock: res is still held after 60s\n\nCommand exited with code 1"))'
  once
  eq "--once exits 0" "$RC" 0
  ok "the nine failed results give their nine types" "$FQ"'chk([V(s, "error.type") for s in nine()], ["command_exit_nonzero", "command_timeout", "lock_busy", "aborted", "edit_mismatch", "invalid_input", "command_exit_nonzero", "permission_denied", "unknown"])'
  ok "and each of the nine is an error" "$FQ"'chk([code(s) for s in nine()], [2] * 9)'
  ok "the denials, blocks, edit texts and timeouts of the CLIs" "$FQ"'chk(types("c-more", 12, CS), ["permission_denied", "permission_denied", "invalid_input", "command_timeout", "command_exit_nonzero", "edit_mismatch", "edit_mismatch", "invalid_input", "aborted", "permission_denied", "permission_denied", "unknown"])'
  ok "pi: several edits, a line a command printed, and texts that are those of another tool" "$FQ"'chk(types("more", 8), ["edit_mismatch", "edit_mismatch", "command_exit_nonzero", "unknown", "aborted", "invalid_input", "unknown", "command_exit_nonzero"])'
  end_crit
}

c_R14_AC2() {
  begin R14.AC2; start_mock
  sess "$FPRE"'nine()'
  once
  ok "process.exit_code of an exit 2 and of a Claude Code Exit code 1; none for a pi timeout" "$FQ"'n = nine(); chk([A(n[0]).get("process.exit_code"), A(n[6]).get("process.exit_code"), "process.exit_code" in A(n[1]), A(n[2]).get("process.exit_code")], [{"intValue": "2"}, {"intValue": "1"}, False, {"intValue": "75"}])'
  end_crit
}

c_R14_AC3() {
  begin R14.AC3; start_mock
  sess "$FPRE"'nine()'
  once
  ok "factory.tool.timed_out: true on the timed-out call, false on every other failed call" "$FQ"'chk([A(s).get("factory.tool.timed_out") for s in nine()], [{"boolValue": i == 1} for i in range(9)])'
  end_crit
}

c_R14_AC4() {
  begin R14.AC4; start_mock
  sess "$FPRE"'nine()'
  once
  ok "metadata: the fixed message of each type" "$FQ"'chk([message(s) for s in nine()], ["command exited with code 2", "command timed out", "command exited with code 75", "aborted", "edit text not found", "invalid input", "command exited with code 1", "permission denied", "tool error"])'
  ok "no body holds a marker of a result" 'chk([i for i in range(1, 10) if "marker-%d" % i in T], [])'
  end_crit
}

c_R14_AC5() {
  begin R14.AC5; start_mock
  sess "$FPRE"'
failed("s", ("bash", "building\nFAIL: marker-x\n\nCommand exited with code 1"), ("bash", "Command timed out after 30 seconds"),
       ("bash", "first\n" + "m" * 300), ("read", ""))
ccfailed("c", ("Bash", "Exit code 1\nfoo\nbar\n"), ("Bash", "Exit code 3"))'
  once FACTORY_OTEL_CAPTURE=full
  ok "full: the last line that is not the status line, the status line when there is no other, the fixed message without a line" "$FQ"'chk([message(s) for s in calls("s", 4)], ["FAIL: marker-x", "Command timed out after 30 seconds", ("m" * 300)[:256], "tool error"])'
  ok "Claude Code: the status line is the first line" "$FQ"'chk([message(s) for s in calls("c", 2, CS)], ["bar", "Exit code 3"])'
  end_crit
}

c_R14_AC6() {
  begin R14.AC6; start_mock
  sess "$FPRE"'
token = "gh" + "p_" + "Ab3" * 10 + "Cd"
failed("s", ("bash", "x\n" + token + " refused\n\nCommand exited with code 1"),
       ("bash", "x\n" + "a" * 240 + token + "\n\nCommand exited with code 1"),
       ("bash", "x\n-----BEGIN PRIVATE" + " KEY-----\nkeybody-marker-7\n-----END PRIVATE" + " KEY-----\n\nCommand exited with code 1"))'
  once FACTORY_OTEL_CAPTURE=full
  ok "a token at the start of the line is redacted, and a token across the cut" "$FQ"'chk([message(s) for s in calls("s", 2)], ["[REDACTED] refused", "a" * 240 + "[REDACTED]"])'
  ok "no body holds the token, or its first part" 'token = "gh" + "p_" + "Ab3" * 10 + "Cd"; chk([token in T, token[:16] in T], [False, False])'
  ok "a line inside a private key is not the message" "$FQ"'chk([message(calls("s", 3)[2]), "keybody-marker-7" in T], ["[REDACTED]", False])'
  end_crit
}

c_R14_AC7() {
  begin R14.AC7; start_mock
  sess "$FPRE"'failed("s", ("bash", "done\n\nCommand exited with code 0"), err=False)
failed("bad", ("bash", "done\n\nCommand exited with code 2"))'
  once
  ok "in the same run, a result that is an error carries them" "$FQ"'s = calls("bad", 1)[0]; chk([V(s, "error.type"), V(s, "process.exit_code"), code(s)], ["command_exit_nonzero", "2", 2])'
  ok "a result that is not an error: no error.type, exit code, timeout or status message" 's = call(PS("s"), "f-0"); chk([s is not None, [k for k in ("error.type", "process.exit_code", "factory.tool.timed_out") if k in A(s)], s["status"].get("message"), code(s) == 2], [True, [], None, False])'
  end_crit
}

# ================================================================ R15

# MPRE: failed calls of the model. fail(c, **fields) writes a pi response with those fields and
# no output tokens; three() the ones of R15.AC1 to R15.AC3, each with a marker in errorMessage.
MPRE='
NONE = {"input": 1, "output": 0, "cacheRead": 0, "cacheWrite": 0}
def fail(c, usage=NONE, **fields):
    put(pip(c), *(pi_head(c) + [pi_asst("p-1", usage=usage, **fields), pi_user("next")]))
def three():
    fail("err", stopReason="error", errorMessage="marker-e1: overloaded")
    fail("abt", stopReason="aborted", errorMessage="marker-e2: stopped")
    fail("empty", stopReason="stop", errorMessage="marker-e3: nothing")
'
MQ='
def one(c): return chat(PS(c), "p-1")
def failure(c): return [code(one(c)), V(one(c), "error.type")]
def message(c): return one(c)["status"].get("message")
'

c_R15_AC1() {
  begin R15.AC1; start_mock
  sess "$MPRE"'fail("err", usage={"input": 1, "output": 5, "cacheRead": 0, "cacheWrite": 0}, stopReason="error", responseId="r-1")'
  once
  ok "stopReason error: status error and model_error, whatever the tokens" "$MQ"'chk(failure("err"), [2, "model_error"])'
  end_crit
}

c_R15_AC2() {
  begin R15.AC2; start_mock
  sess "$MPRE"'fail("abt", stopReason="aborted")'
  once
  ok "stopReason aborted: status error and aborted" "$MQ"'chk(failure("abt"), [2, "aborted"])'
  end_crit
}

c_R15_AC3() {
  begin R15.AC3; start_mock
  sess "$MPRE"'fail("empty", stopReason="stop")
fail("answered", stopReason="stop", responseId="r-2")
fail("nousage", usage=False)
fail("tokens", usage={"input": 1, "output": 3, "cacheRead": 0, "cacheWrite": 0})
put(ccp("c-e"), cc_asst("c-e", None, [cc_text("a")], T(1), usage={"input_tokens": 1}), cc_user("c-e", "next", T(2)))
put(ccp("c-id"), cc_asst("c-id", "msg-1", [cc_text("a")], T(1), usage={"input_tokens": 1}), cc_user("c-id", "next", T(2)))'
  once
  ok "no output tokens and no response identifier: empty_model_response" "$MQ"'chk([failure("empty"), failure("nousage")], [[2, "empty_model_response"]] * 2)'
  ok "a response identifier, or output tokens: no error" "$MQ"'chk([[code(one(c)) == 2, "error.type" in A(one(c))] for c in ("answered", "tokens")], [[False, False]] * 2)'
  ok "Claude Code: the message id is the response identifier" 'x = [s for s in named("gen_ai.chat") if V(s, "gen_ai.conversation.id") == "c-e"][0]; y = chat(CS("c-id"), "msg-1"); chk([code(x), V(x, "error.type"), code(y) == 2, "error.type" in A(y)], [2, "empty_model_response", False, False])'
  end_crit
}

c_R15_AC4() {
  begin R15.AC4; start_mock
  sess "$MPRE"'three()'
  once
  ok "metadata: the fixed messages" "$MQ"'chk([message(c) for c in ("err", "abt", "empty")], ["model error", "aborted", "empty model response"])'
  ok "no body holds the marker of an errorMessage" 'chk([i for i in (1, 2, 3) if "marker-e%d" % i in T], [])'
  end_crit
}

c_R15_AC5() {
  begin R15.AC5; start_mock
  sess "$MPRE"'
token = "gh" + "p_" + "Ab3" * 10 + "Cd"
fail("err", stopReason="error", errorMessage="marker-e: overloaded\nmore")
fail("blank", stopReason="error", errorMessage="\n\n  second line\nthird")
fail("cut", stopReason="error", errorMessage="a" * 240 + token)
fail("none", stopReason="error")
fail("quiet", stopReason="stop")'
  once FACTORY_OTEL_CAPTURE=full
  ok "full: the first line of errorMessage that is not empty" "$MQ"'chk([message("err"), message("blank")], ["marker-e: overloaded", "  second line"])'
  ok "cleaned and then cut" "$MQ"'chk(message("cut"), "a" * 240 + "[REDACTED]")'
  ok "no body holds the first part of the token" 'token = "gh" + "p_" + "Ab3" * 10 + "Cd"; chk(token[:16] in T, False)'
  ok "without an errorMessage, or for a response that is only empty, the fixed message" "$MQ"'chk([message("none"), message("quiet")], ["model error", "empty model response"])'
  end_crit
}

c_R15_AC6() {
  begin R15.AC6; start_mock
  sess 'put(pip("s3"), *pi_head("s3"), pi_asst("p-1"), pi_asst("p-2", stopReason="toolUse"), pi_asst("p-3", stopReason="length"), pi_user("next"))
put(ccp("cc-a"), cc_asst("cc-a", "msg-a", [cc_think("t")], T(1)), cc_asst("cc-a", "msg-a", [cc_text("x")], T(2)), cc_user("cc-a", "next", T(4)))
put(ccp("cc-n"), cc_asst("cc-n", None, [cc_text("x")], T(1)), cc_user("cc-n", "next", T(3)))
put(pip("bad"), *pi_head("bad"), pi_asst("p-1", stopReason="error"), pi_user("next"))'
  once
  ok "the response that failed in the same run is marked" 'chk(code(chat(PS("bad"), "p-1")), 2)'
  ok "responses with output tokens carry no status error and no error.type" 'x = [s for s in named("gen_ai.chat") if s["spanId"] != chat(PS("bad"), "p-1")["spanId"]]; chk([len(x), [s["spanId"] for s in x if code(s) == 2 or "error.type" in A(s)]], [5, []])'
  end_crit
}

# ================================================================ R16

# ZPRE: a pi compaction with the size of the context before it, and a Claude Code
# compact_boundary with its metadata.
ZPRE='
def pic(i, ts=Z, **fields): return dict(pi_compaction(i, ts=ts), **fields)
def ccc(c, ts, **meta): return cc(c, "system", ts, subtype="compact_boundary", **({"compactMetadata": meta} if meta else {}))
'
ZQ='
def comp(kind, conversation):
    x = [s for s in named("agent.compaction") if V(s, "gen_ai.conversation.id") == conversation]
    return x[0] if len(x) == 1 else {"found": len(x)}
def pcomp(c, i="cp-1"): return by()[sid("agent.compaction", PS(c), i)]
def span_times(s): return [s["startTimeUnixNano"], s["endTimeUnixNano"]]
'
# two_compactions: one of pi, in session s-one, and one of Claude Code, in c-sess.
two_compactions() {
  sess "$ZPRE"'
put(pip("s-one"), *pi_head("s-one"), pic("cp-1", tokensBefore=180000))
put(ccp("c-sess"), ccc("c-sess", T(1), preTokens=170000, postTokens=9000), cc_user("c-sess", "next", T(2)))'
}

c_R16_AC1() {
  begin R16.AC1; start_mock
  two_compactions
  once
  ok "both compactions carry gen_ai.operation.name compaction" 'chk([V(s, "gen_ai.operation.name") for s in named("agent.compaction")], ["compaction"] * 2)'
  end_crit
}

c_R16_AC2() {
  begin R16.AC2; start_mock
  two_compactions
  once
  ok "each compaction carries the conversation of its session" 'chk(sorted(V(s, "gen_ai.conversation.id") or "" for s in named("agent.compaction")), ["c-sess", "s-one"])'
  end_crit
}

c_R16_AC3() {
  begin R16.AC3; start_mock
  sess "$ZPRE"'
put(pip("s-one"), *pi_head("s-one"), pi_asst("p-1"), pic("cp-1"))
put(pip("s-change"), *pi_head("s-change"), pi_asst("p-1"), *(pi_head("s-change", model="m-two", provider="p-one")[1:]), pic("cp-1"))
put(ccp("c-held"), cc_asst("c-held", "m-1", [cc_use("tu-1")], T(1)), ccc("c-held", T(2)), cc_asst("c-held", "m-1", [cc_text("b")], T(3)), cc_res("c-held", "tu-1", ts=T(4)), cc_user("c-held", "next", T(5)))
put(pip("s-first"), pic("cp-1"), *pi_head("s-first"))'
  once
  ok "pi: the model of the last response, or of a later model_change" "$ZQ"'chk([V(pcomp("s-one"), "gen_ai.request.model"), V(pcomp("s-change"), "gen_ai.request.model")], ["m-one", "m-two"])'
  ok "Claude Code: the model of the response held at the boundary" "$ZQ"'chk(V(comp("claude", "c-held"), "gen_ai.request.model"), "c-model")'
  ok "a compaction on the first line of its file carries none" "$ZQ"'chk("gen_ai.request.model" in A(pcomp("s-first")), False)'
  end_crit
}

c_R16_AC4() {
  begin R16.AC4; start_mock
  two_compactions
  once
  ok "factory.compaction.tokens_before from tokensBefore and preTokens" "$ZQ"'chk([A(pcomp("s-one")).get("factory.compaction.tokens_before"), A(comp("claude", "c-sess")).get("factory.compaction.tokens_before")], [{"intValue": "180000"}, {"intValue": "170000"}])'
  end_crit
}

c_R16_AC5() {
  begin R16.AC5; start_mock
  two_compactions
  once
  ok "factory.compaction.tokens_after from postTokens, none for pi" "$ZQ"'chk([A(comp("claude", "c-sess")).get("factory.compaction.tokens_after"), "factory.compaction.tokens_after" in A(pcomp("s-one"))], [{"intValue": "9000"}, False])'
  end_crit
}

c_R16_AC6() {
  begin R16.AC6; start_mock
  sess "$ZPRE"'put(ccp("c-d"), cc_user("c-d", "go", T(1)), ccc("c-d", T(60), durationMs=41000), cc_asst("c-d", "m-1", [cc_text("a")], T(70)), cc_user("c-d", "next", T(71)))'
  final
  ok "the boundary at 00:01:00 with durationMs 41000 starts 41 seconds before" "$ZQ"'chk(span_times(comp("claude", "c-d")), ["1767225619000000000", "1767225660000000000"])'
  ok "its agent.session holds it" 's = by()[session(CS("c-d"), "")]; chk(s["startTimeUnixNano"], "1767225619000000000")'
  end_crit
}

c_R16_AC7() {
  begin R16.AC7; start_mock
  sess "$ZPRE"'
put(pip("s-one"), *pi_head("s-one"), pi_user("go", ts=T(10)), pic("cp-1", ts=T(30)))
put(pip("s-first"), pic("cp-1", ts=T(30)), *pi_head("s-first"))'
  once
  ok "without a duration: from the line before it to its own line" "$ZQ"'chk(span_times(pcomp("s-one")), ["1767225610000000000", "1767225630000000000"])'
  ok "on the first line of its file: its own time, twice" "$ZQ"'chk(span_times(pcomp("s-first")), ["1767225630000000000"] * 2)'
  end_crit
}

# ================================================================ R17

# KPRE: pi bash calls with these commands, and factory.cmd.kind of each of their spans.
KPRE='
def run(c, *commands):
    parts = [pi_call("k-%d" % i, "bash", {"command": cmd}) for i, cmd in enumerate(commands)]
    put(pip(c), *(pi_head(c) + [pi_asst("p-1", parts=parts)] + [pi_res("k-%d" % i) for i in range(len(commands))] + [pi_user("next")]))
'
KQ='
def kinds(c, n): return [V(call(PS(c), "k-%d" % i), "factory.cmd.kind") for i in range(n)]
'

c_R17_AC1() {
  begin R17.AC1; start_mock
  # shellcheck disable=SC2016  # the $ are those of the commands the session ran
  sess "$KPRE"'
run("k", "bin/factory wait --limit 300", "cd wt/r/x && ../../../bin/factory lock suite -- tests/run.sh",
    "for i in $(seq 1 5); do test -e f && break; sleep 10; done", "python3 run-proofs.py feat",
    "bash tests/sessions.test.sh R1.AC1", "walden status feat", "herdr agent prompt wf-spec \"go\"",
    "git -C wt/r/x log -1", "ls -la")'
  once
  ok "the nine commands give the nine kinds" "$KQ"'chk(kinds("k", 9), ["wait", "lock", "poll", "proofs", "test", "walden", "herdr", "git", "other"])'
  second_factory factory_kinds "factory kinds round"; start_mock
  # shellcheck disable=SC2016
  sess "$KPRE"'
run("fk", "bin/factory wait --limit 300", "wait.py --timeout 300",
    "cd wt/r/x && ../../../bin/factory lock suite -- tests/run.sh", "with-lock.sh suite -- tests/run.sh",
    "bin/factory status")'
  once
  ok "bin/factory wait and bin/factory lock give wait and lock while bin/factory status gives other" "$KQ"'chk(kinds("fk", 5), ["wait", "wait", "lock", "lock", "other"])'
  second_factory two "second round"; start_mock
  # shellcheck disable=SC2016
  sess "$KPRE"'
run("w", "env -i A=1 timeout --kill-after=5 30 git log", "X=1 command exec nohup time -p walden status", "env bash -e tests/run.sh",
    "python3 -B -m pytest -q", "python3 -c \"import x\" tests/run.sh", "bash -lc \"git status\"", "make -j4 test", "go build ./...",
    "if git diff; then echo; fi", "echo a > git", "ls tests/run.sh", "npm run build", "{ lint.sh; }", "(cd x; tests/lint.sh)",
    "cat <<EOF\ngit status\nEOF", "for git in a b; do echo; done", "! pnpm --silent test")'
  once
  ok "wrappers, assignments, scripts of an interpreter, redirections, loop lists and here-documents" "$KQ"'chk(kinds("w", 17), ["git", "walden", "test", "test", "other", "other", "test", "other", "git", "other", "other", "other", "other", "test", "other", "other", "test"])'
  second_factory comments "comments round"; start_mock
  # shellcheck disable=SC2016
  sess "$KPRE"'
run("h", "f=${w##*:}; git log", "ls # x\nsleep 1", "git log --format=%h#x; sleep 3", "grep \x27#\x27 f; git log",
    "echo \"a #b\"; walden status", "# don\x27t stop\nwalden status", "echo a\\ #b; git log", "ls;# git log", "echo $#; git log")'
  once
  ok "a # inside a word or a quote is not a comment, and a comment ends with its line" "$KQ"'chk(kinds("h", 9), ["git", "poll", "poll", "git", "walden", "walden", "git", "other", "git"])'
  second_factory three "third round"; start_mock
  sess 'put(ccp("c-k"), cc_asst("c-k", "m-1", [cc_use("tu-1", "Bash", {"command": "git status"})], T(1)), cc_res("c-k", "tu-1", ts=T(2)))'
  sess 'put(pip("later"), *(pi_head("later") + [pi_asst("p-1", parts=[pi_call("tc-w", "bash", {"command": "sleep 5"})])]))'
  once
  sess 'put(pip("later"), pi_res("tc-w"))'
  final
  ok "a Claude Code Bash call" 'chk(V(call(CS("c-k"), "tu-1"), "factory.cmd.kind"), "git")'
  ok "a result read in a later cycle keeps the kind of its call" 'chk(V(call(PS("later"), "tc-w"), "factory.cmd.kind"), "poll")'
  end_crit
}

c_R17_AC2() {
  begin R17.AC2; start_mock
  sess "$KPRE"'
run("k", "git status; sleep 5; bin/factory wait", "while ! git fetch; do sleep 30; done")'
  once
  ok "the first kind in the order of the kinds" "$KQ"'chk(kinds("k", 2), ["wait", "poll"])'
  second_factory prec "precedence round"; start_mock
  sess "$KPRE"'
run("p", "git status; sleep 5; bin/factory wait", "git status; sleep 5; wait.py", "while ! git fetch; do sleep 30; done")'
  once
  ok "bin/factory wait wins over git and sleep in a compound command" "$KQ"'chk(kinds("p", 3), ["wait", "wait", "poll"])'
  end_crit
}

c_R17_AC3() {
  begin R17.AC3; start_mock
  sess "$KPRE"'
run("k", "echo \"unclosed", 7)'
  once
  ok "an unclosed quote, and a command that is a number" "$KQ"'chk(kinds("k", 2), ["other", "other"])'
  end_crit
}

c_R17_AC4() {
  begin R17.AC4; start_mock
  sess 'put(pip("s"), *(pi_head("s") + [pi_asst("p-1", parts=[pi_call("tc-r", "read", {"path": "/x/git", "command": "git log"})]), pi_res("tc-r"), pi_user("next")]))
put(ccp("c"), cc_asst("c", "m-1", [cc_use("tu-e", "Edit", {"file_path": "/x/f"})], T(1)), cc_res("c", "tu-e", ts=T(2)), cc_user("c", "next", T(3)))'
  once
  ok "a read and an Edit call carry no factory.cmd.kind" 'x = [call(PS("s"), "tc-r"), call(CS("c"), "tu-e")]; chk([[s is not None, "factory.cmd.kind" in A(s)] for s in x], [[True, False]] * 2)'
  end_crit
}

# ================================================================ R18

# SKPRE: reads of skills. load(name) are the arguments of a read of that skill's SKILL.md;
# turn_of(i, *skills) a pi response with one such read per skill, followed by its results.
SKPRE='
def load(name): return {"path": "/x/skills/%s/SKILL.md" % name}
def turn_of(i, *skills):
    ids = ["%s-%d" % (i, n) for n in range(len(skills))]
    return [pi_asst(i, parts=[pi_call(c, "read", load(s)) for c, s in zip(ids, skills)])] + [pi_res(c) for c in ids]
'
SKQ='
def loaded(x): return V(x, "factory.skills.loaded")
'

c_R18_AC1() {
  begin R18.AC1; start_mock
  sess 'def pi(c, name, args): put(pip(c), *(pi_head(c) + [pi_asst("p-1", parts=[pi_call("k", name, args)]), pi_res("k"), pi_user("next")]))
def claude(c, name, args): put(ccp(c), cc_asst(c, "m-1", [cc_use("k", name, args)], T(1)), cc_res(c, "k", ts=T(2)), cc_user(c, "next", T(3)))
claude("c-skill", "Skill", {"skill": "walden"})
pi("p-read", "read", {"path": "/x/skills/walden-testability/SKILL.md"})
claude("c-read", "Read", {"file_path": "/x/.claude/skills/other/SKILL.md"})
pi("p-cat", "bash", {"command": "cat /x/skills/walden/SKILL.md"})
pi("p-readme", "read", {"path": "/x/README.md"})
claude("c-root", "Read", {"file_path": "/x/wt/repo/feat/SKILL.md"})
pi("p-catroot", "bash", {"command": "cat /x/wt/repo/feat/SKILL.md"})
claude("c-bad", "Skill", {"skill": "x/y z"})
claude("c-sed", "Bash", {"command": "cd /x && sed -n 1,40p skills/unslop/SKILL.md skills/walden/SKILL.md | head"})
pi("p-ls", "bash", {"command": "ls /x/skills/walden/SKILL.md; echo cat /x/skills/walden/SKILL.md"})'
  once
  ok "the Skill tool, the read tools and cat of a skill give its name" 'x = [call(CS("c-skill"), "k"), call(PS("p-read"), "k"), call(CS("c-read"), "k"), call(PS("p-cat"), "k")]; chk([V(s, "factory.skill.name") for s in x], ["walden", "walden-testability", "other", "walden"])'
  ok "another file, a SKILL.md outside a skills folder, and a name that is not one give none" 'x = [call(PS("p-readme"), "k"), call(CS("c-root"), "k"), call(PS("p-catroot"), "k"), call(CS("c-bad"), "k")]; chk([[s is not None, "factory.skill.name" in A(s)] for s in x], [[True, False]] * 4)'
  ok "sed of two skills names the first; a command that does not read the file names none" 'chk([V(call(CS("c-sed"), "k"), "factory.skill.name"), "factory.skill.name" in A(call(PS("p-ls"), "k"))], ["unslop", False])'
  end_crit
}

c_R18_AC2() {
  begin R18.AC2; start_mock
  sess "$SKPRE"'
prompt = "<skill name=\"walden\" location=\"/x/skills/walden/SKILL.md\">\nbody\n</skill>"
put(pip("s"), *(pi_head("s") + [pi_user(prompt)] + turn_of("p-1", "walden-testability", "walden") + [pi_user("next")] + turn_of("p-2") + [pi_user("and"), pi_asst("p-3", parts=[pi_call("t", "bash", {"command": "ls"})]), pi_res("t")]))'
  final
  ok "the prompt and the reads of the turn, each skill once, in the order they were loaded" "$SKQ"'chk(loaded(turn(PS("s"), "p-1")), "walden,walden-testability")'
  ok "a turn that loads none has no factory.skills.loaded" 'x = [turn(PS("s"), "p-2"), turn(PS("s"), "p-3")]; chk([[s is not None, "factory.skills.loaded" in A(s)] for s in x], [[True, False]] * 2)'
  end_crit
}

c_R18_AC3() {
  begin R18.AC3; start_mock
  sess "$SKPRE"'
put(pip("s"), *(pi_head("s") + turn_of("p-1", "walden") + [pi_user("next")]))
put(pip("none"), *(pi_head("none") + [pi_asst("p-1"), pi_user("next")]))'
  once
  sess "$SKPRE"'put(pip("s"), *turn_of("p-2", "walden-testability", "walden"))'
  final
  ok "the skills of the turns of a session, read in two cycles, each once, in order" "$SKQ"'chk(loaded(by()[session(PS("s"), "")]), "walden,walden-testability")'
  ok "a session that loads none has no factory.skills.loaded" 'x = by()[session(PS("none"), "")]; chk("factory.skills.loaded" in A(x), False)'
  end_crit
}

# ================================================================ the whole file

run_criterion() {
  case $1 in
    R1.AC1) c_R1_AC1 ;; R1.AC2) c_R1_AC2 ;; R1.AC3) c_R1_AC3 ;; R1.AC4) c_R1_AC4 ;;
    R1.AC5) c_R1_AC5 ;; R1.AC6) c_R1_AC6 ;; R1.AC7) c_R1_AC7 ;; R1.AC8) c_R1_AC8 ;;
    R2.AC1) c_R2_AC1 ;; R2.AC2) c_R2_AC2 ;; R2.AC3) c_R2_AC3 ;; R2.AC4) c_R2_AC4 ;;
    R2.AC5) c_R2_AC5 ;; R2.AC6) c_R2_AC6 ;; R2.AC7) c_R2_AC7 ;; R2.AC8) c_R2_AC8 ;;
    R2.AC9) c_R2_AC9 ;; R2.AC10) c_R2_AC10 ;; R2.AC11) c_R2_AC11 ;; R2.AC12) c_R2_AC12 ;;
    R2.AC13) c_R2_AC13 ;; R2.AC14) c_R2_AC14 ;; R2.AC15) c_R2_AC15 ;; R2.AC16) c_R2_AC16 ;;
    R3.AC1) c_R3_AC1 ;; R3.AC2) c_R3_AC2 ;; R3.AC3) c_R3_AC3 ;; R3.AC4) c_R3_AC4 ;;
    R3.AC5) c_R3_AC5 ;; R3.AC6) c_R3_AC6 ;; R3.AC7) c_R3_AC7 ;;
    R4.AC1) c_R4_AC1 ;; R4.AC2) c_R4_AC2 ;; R4.AC3) c_R4_AC3 ;; R4.AC4) c_R4_AC4 ;;
    R4.AC5) c_R4_AC5 ;; R4.AC6) c_R4_AC6 ;; R4.AC7) c_R4_AC7 ;; R4.AC8) c_R4_AC8 ;;
    R4.AC9) c_R4_AC9 ;; R4.AC10) c_R4_AC10 ;;
    R5.AC1) c_R5_AC1 ;; R5.AC2) c_R5_AC2 ;; R5.AC3) c_R5_AC3 ;;
    R6.AC1) c_R6_AC1 ;; R6.AC2) c_R6_AC2 ;; R6.AC3) c_R6_AC3 ;; R6.AC4) c_R6_AC4 ;;
    R6.AC5) c_R6_AC5 ;; R6.AC6) c_R6_AC6 ;;
    R7.AC1) c_R7_AC1 ;; R7.AC2) c_R7_AC2 ;; R7.AC3) c_R7_AC3 ;; R7.AC4) c_R7_AC4 ;;
    R7.AC5) c_R7_AC5 ;; R7.AC6) c_R7_AC6 ;; R7.AC7) c_R7_AC7 ;;
    R8.AC1) c_R8_AC1 ;; R8.AC2) c_R8_AC2 ;; R8.AC3) c_R8_AC3 ;; R8.AC4) c_R8_AC4 ;;
    R8.AC5) c_R8_AC5 ;; R8.AC6) c_R8_AC6 ;; R8.AC7) c_R8_AC7 ;;
    R9.AC1) c_R9_AC1 ;; R9.AC2) c_R9_AC2 ;; R9.AC3) c_R9_AC3 ;; R9.AC4) c_R9_AC4 ;;
    R9.AC5) c_R9_AC5 ;; R9.AC6) c_R9_AC6 ;; R9.AC7) c_R9_AC7 ;; R9.AC8) c_R9_AC8 ;;
    R11.AC1) c_R11_AC1 ;; R11.AC2) c_R11_AC2 ;; R11.AC3) c_R11_AC3 ;; R11.AC4) c_R11_AC4 ;;
    R11.AC5) c_R11_AC5 ;; R11.AC6) c_R11_AC6 ;;
    R10.AC1) c_R10_AC1 ;; R10.AC2) c_R10_AC2 ;; R10.AC3) c_R10_AC3 ;; R10.AC5) c_R10_AC5 ;;
    R10.AC6) c_R10_AC6 ;; R10.AC7) c_R10_AC7 ;; R10.AC8) c_R10_AC8 ;; R10.AC11) c_R10_AC11 ;;
    R10.AC4) c_R10_AC4 ;; R10.AC9) c_R10_AC9 ;; R10.AC10) c_R10_AC10 ;;
    R12.AC1) c_R12_AC1 ;; R12.AC2) c_R12_AC2 ;; R12.AC3) c_R12_AC3 ;; R12.AC4) c_R12_AC4 ;;
    R12.AC5) c_R12_AC5 ;;
    R13.AC1) c_R13_AC1 ;; R13.AC2) c_R13_AC2 ;; R13.AC3) c_R13_AC3 ;; R13.AC4) c_R13_AC4 ;;
    R13.AC5) c_R13_AC5 ;;
    R14.AC1) c_R14_AC1 ;; R14.AC2) c_R14_AC2 ;; R14.AC3) c_R14_AC3 ;; R14.AC4) c_R14_AC4 ;;
    R14.AC5) c_R14_AC5 ;; R14.AC6) c_R14_AC6 ;; R14.AC7) c_R14_AC7 ;;
    R15.AC1) c_R15_AC1 ;; R15.AC2) c_R15_AC2 ;; R15.AC3) c_R15_AC3 ;; R15.AC4) c_R15_AC4 ;;
    R15.AC5) c_R15_AC5 ;; R15.AC6) c_R15_AC6 ;;
    R16.AC1) c_R16_AC1 ;; R16.AC2) c_R16_AC2 ;; R16.AC3) c_R16_AC3 ;; R16.AC4) c_R16_AC4 ;;
    R16.AC5) c_R16_AC5 ;; R16.AC6) c_R16_AC6 ;; R16.AC7) c_R16_AC7 ;;
    R17.AC1) c_R17_AC1 ;; R17.AC2) c_R17_AC2 ;; R17.AC3) c_R17_AC3 ;; R17.AC4) c_R17_AC4 ;;
    R18.AC1) c_R18_AC1 ;; R18.AC2) c_R18_AC2 ;; R18.AC3) c_R18_AC3 ;;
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
  if [ "$HELD_N" -eq 126 ] && [ -z "$missing" ]; then
    pass "every criterion of agent-session-tracing holds (126)"
  else
    fail "every criterion of agent-session-tracing holds (126)" "held: $HELD_N" "missing:$missing"
  fi
fi
finish
