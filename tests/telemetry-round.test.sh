#!/usr/bin/env bash
# telemetry-round.test.sh — one round, every source, one backend: the commands and scripts that write records
# (bin/factory lock, bin/factory approve, bin/factory preflight, bin/factory notify, bin/factory agents,
# bin/factory close), the boards, the sessions of pi and of Claude Code and the daemon of bin/telemetry.py
# all write at once, and one mock collector (tests/mock-collector.py, on 127.0.0.1) receives it.
#
#   tests/telemetry-round.test.sh                  every criterion of otel-docs-and-integration-tests
#   tests/telemetry-round.test.sh R6.AC1 R7.AC5    only those criteria
#
# The round runs in three modes, each at most once per run of the file, the first time a criterion
# asks for it, in a folder of its own: full (the mock answers 200), metadata (it answers 503 until
# bin/factory close has returned, then 200, and one bin/telemetry.py --once ends the round) and off (no
# endpoint). Each criterion first checks the exit status of the steps of its round, so a round whose
# stand-in broke fails every criterion instead of passing one on nothing. Every check ends its name
# with "(otel-docs-and-integration-tests <criterion>)", and a criterion that ran at least one check,
# none of which failed, ends with "criterion holds (otel-docs-and-integration-tests <criterion>)".
# Nothing imports a script, and every Python run uses -B.
# shellcheck disable=SC1091,SC2016,SC2034  # single quotes hold python; the markers are read by python
. "$(dirname "$0")/lib.sh"

# What the person who runs the tests has in the environment must not reach the scripts.
for v in $(env | sed -n 's/^\(OTEL_[A-Za-z0-9_]*\)=.*/\1/p') FACTORY_OTEL_CAPTURE CLAUDE_CONFIG_DIR HERDR_ENV \
  http_proxy https_proxy HTTP_PROXY HTTPS_PROXY ALL_PROXY all_proxy; do
  unset "$v"
done
export no_proxy=127.0.0.1 NO_PROXY=127.0.0.1 PYTHONDONTWRITEBYTECODE=1

OT=otel-docs-and-integration-tests
CRITERIA=" R6.AC1 R6.AC2 R6.AC3 R6.AC4 R6.AC5 R6.AC6 R6.AC7 R6.AC8 R6.AC9 R6.AC10 R7.AC1 R7.AC2 R7.AC3 R7.AC4 R7.AC5 R7.AC6 "
CUR=""; B_PASSED=0; B_FAILED=0; HELD=""; HELD_N=0; ROUNDS_DONE=" "
FILE_SCRATCH=""

# ---------------------------------------------------------------- frame of a criterion

begin() {
  CUR=$1
  # shellcheck disable=SC2153  # PASSED and FAILED are counted by tests/lib.sh
  B_PASSED=$PASSED
  # shellcheck disable=SC2153
  B_FAILED=$FAILED
}
end_crit() {
  if [ "$PASSED" -gt "$B_PASSED" ] && [ "$FAILED" -eq "$B_FAILED" ]; then
    pass "criterion holds ($OT $CUR)"
    HELD="$HELD $CUR"; HELD_N=$((HELD_N + 1))
  else
    fail "criterion holds ($OT $CUR)" "checks run: $((PASSED - B_PASSED)), failed: $((FAILED - B_FAILED))"
  fi
}
nm() { printf '%s (%s %s)' "$1" "$OT" "$CUR"; }
eq() { expect_eq "$(nm "$1")" "$2" "$3"; }      # <what> <actual> <expected>
has() { case "$2" in *"$3"*) pass "$(nm "$1")" ;; *) fail "$(nm "$1")" "no '$3' in: $2" ;; esac; }
# ok_py <what> <python code>: the code prints "ok" or what is wrong.
ok_py() { eq "$1" "$(qm "$MODE" "$2")" ok; }

# ---------------------------------------------------------------- markers and secrets

# Nine markers, one for each content of the round. Letters and digits only, so that no rule of
# redaction of bin/telemetry.py meets them.
MK_COMMAND=zqcommand71; MK_NOTIFY=zqnotify72; MK_QUESTION=zqquestion73; MK_DECISION=zqdecision74
MK_FINDING=zqfinding75; MK_SIGNAL=zqsignal76; MK_PIPROMPT=zqpiprompt77; MK_ARGUMENTS=zqarguments78
MK_RESULT=zqresult79
MARKERS="$MK_COMMAND $MK_NOTIFY $MK_QUESTION $MK_DECISION $MK_FINDING $MK_SIGNAL $MK_PIPROMPT $MK_ARGUMENTS $MK_RESULT"
# Three secrets, built from parts here so that no secret-shaped text is in this file.
BODY=abcdefghijklmnopqrstuvwxyz0123456789
SEC_BEARER="Bearer qa""zwsx${BODY}"
SEC_GHP="gh""p_${BODY}"
SEC_SK="s""k-${BODY}"

# ---------------------------------------------------------------- the mock collector and the queries

# qm <mode> <python code>: runs the code over the requests that the mock of that mode received.
PRE='
import hashlib, json, os, sys
D = sys.argv[1]
P = os.path.join(D, "requests.jsonl")
R = [json.loads(l) for l in open(P, encoding="utf-8")] if os.path.exists(P) else []
def reqs(path): return [r for r in R if r["method"] == "POST" and r["path"].endswith(path)]
def walk(path, top, scope, inner, only=None):
    return [i for r in reqs(path) if only is None or r["status"] == only
            for x in (r["body"] or {}).get(top, []) for s in x.get(scope, []) for i in s.get(inner, [])]
def spans(only=None): return walk("/v1/traces", "resourceSpans", "scopeSpans", "spans", only)
def logs(only=None): return walk("/v1/logs", "resourceLogs", "scopeLogs", "logRecords", only)
def metrics(only=None): return walk("/v1/metrics", "resourceMetrics", "scopeMetrics", "metrics", only)
def A(x): return {a["key"]: next(iter(a["value"].values())) for a in x.get("attributes", [])}
def resources():
    out = []
    for path, top in (("/v1/traces", "resourceSpans"), ("/v1/logs", "resourceLogs"), ("/v1/metrics", "resourceMetrics")):
        out.extend(A(x["resource"]) for r in reqs(path) for x in (r["body"] or {}).get(top, []))
    return out
def sha(text, n): return hashlib.sha256(text.encode()).hexdigest()[:n]
RID = sha("walden-agentic-factory/round\0" + os.environ["FREAL"] + "\0" + os.environ["RNAME"], 16)
def tid(item=None): return sha("trace\0" + RID + ("\0" + item if item else ""), 32)
def event(name, only=None): return [l for l in logs(only) if A(l).get("event.name") == name]
def named(name, only=None): return [s for s in spans(only) if s["name"] == name]
def points(name): return [p for m in metrics() if m["name"] == name for v in m.values() if isinstance(v, dict) for p in v.get("dataPoints", [])]
T = "\n".join(r["text"] for r in R)
SPANS7 = ("lock.run", "walden.approve", "delivery.preflight", "item.phase", "agent.turn", "agent.tool_call", "agent.compaction")
LOGS4 = ("lock.incident", "operator.question", "operator.decision", "review.finding.opened")
def number(l): return str(A(l).get("operator.question.number"))
'
qm() {
  local mode=$1; shift
  FREAL="$SCRATCH/$mode/factory" RNAME="e2e round" MARKERS="$MARKERS" SEC_BEARER="$SEC_BEARER" SEC_GHP="$SEC_GHP" SEC_SK="$SEC_SK" \
    ROUND_HOME="$SCRATCH/$mode/home" python3 -B -c "$PRE
$1" "$SCRATCH/$mode/mock" 2>&1
}

# ---------------------------------------------------------------- the stand-ins

write_standins() {       # <folder>: herdr, osascript, notify-send and walden
  mkdir -p "$1"
  cat > "$1/herdr" <<'STUB'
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
  printf '#!/bin/sh\nexit 0\n' > "$1/osascript"
  printf '#!/bin/sh\nexit 0\n' > "$1/notify-send"
  cat > "$1/walden" <<'WSTUB'
#!/bin/sh
case "$1" in
  status)
    printf '{"ok":true,"result":{"documents":[{"name":"requirements.md","status":"in-review","fresh":true},{"name":"design.md","status":"in-review","fresh":true},{"name":"tasks.md","status":"in-review","fresh":true}]}}\n'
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
WSTUB
  chmod +x "$1/herdr" "$1/osascript" "$1/notify-send" "$1/walden"
}

# ---------------------------------------------------------------- the round

# step <name> <command ...>: runs it, keeps its output, writes "<name> <status>" in $R/steps.
step() {
  local name=$1 rc=0; shift
  "$@" >> "$R/out.$name" 2>&1 || rc=$?
  printf '%s %s\n' "$name" "$rc" >> "$R/steps"
}
# rr <command ...>: the command with the environment of the round: its home, its Claude Code folder,
# the stand-ins first in PATH, and the file of the stand-in herdr.
rr() {
  env HOME="$R/home" CLAUDE_CONFIG_DIR="$R/home/claude" PATH="$R/standin:$PATH" FAKE_HERDR="$R/herdr.json" \
    HERDR_WORKSPACE_ID=w1 "$@"
}
# given <words that start it>: a line that the template of STATUS.md gives between backticks.
given() { grep -o "\`$1[^\`]*\`" "$R/STATUS.template" | tr -d '`' | head -n 1; }

# write_sessions: the sessions of pi and of Claude Code, each written whole under another name and
# renamed into its folder, so that a reader never meets half a file.
write_sessions() {
  local pi_dir cc_dir
  pi_dir="$R/home/.pi/agent/sessions/--$(printf '%s' "${F#/}" | tr / -)--"
  cc_dir="$R/home/claude/projects/$(printf '%s' "$F" | sed 's/[^A-Za-z0-9-]/-/g')"
  mkdir -p "$pi_dir" "$cc_dir" "$R/sessions"
  PI_FILE="$R/sessions/pi.jsonl" CC_FILE="$R/sessions/cc.jsonl" FPATH="$F" python3 -B - <<'PY'
import json, os, time
base = time.time() - 300
def iso(sec): return time.strftime("%Y-%m-%dT%H:%M:%S.000Z", time.gmtime(base + sec))
def ms(sec): return int((base + sec) * 1000)
usage_pi = {"input": 10, "output": 20, "cacheRead": 5, "cacheWrite": 1}
pi = [
    {"type": "session", "id": "rnd-pi", "timestamp": iso(0), "cwd": "/x"},
    {"type": "session_info", "id": "si-1", "timestamp": iso(0), "name": "t-spec"},
    {"type": "message", "id": "pu-1", "timestamp": iso(1), "message": {"role": "user", "timestamp": ms(1),
        "content": [{"type": "text", "text": "Item A: " + os.environ["MK_PIPROMPT"] + " read the board"}]}},
    {"type": "message", "id": "pa-1", "timestamp": iso(3), "message": {"role": "assistant", "timestamp": ms(3), "model": "m-one",
        "provider": "p-one", "durationMs": 2000, "usage": usage_pi,
        "content": [{"type": "text", "text": "reading"}, {"type": "toolCall", "id": "tc-1", "name": "bash", "arguments": {"command": "ls"}}]}},
    {"type": "message", "id": "pr-1", "timestamp": iso(4), "message": {"role": "toolResult", "toolCallId": "tc-1", "toolName": "bash",
        "timestamp": ms(4), "durationMs": 500, "isError": False, "content": [{"type": "text", "text": "ok"}]}},
    {"type": "compaction", "id": "cp-1", "timestamp": iso(5), "summary": "s", "usage": usage_pi},
    {"type": "message", "id": "pu-2", "timestamp": iso(6), "message": {"role": "user", "timestamp": ms(6),
        "content": [{"type": "text", "text": "thanks"}]}},
]
def cc(typ, sec, **kw):
    d = {"type": typ, "sessionId": "rnd-cc", "uuid": "u-%d" % int(sec * 10), "isSidechain": False, "timestamp": iso(sec)}
    d.update(kw)
    return d
path = os.environ["FPATH"] + "/wt/app/feat/README"
claude = [
    cc("user", 10, message={"role": "user", "content": "look at the readme"}),
    cc("assistant", 12, message={"role": "assistant", "model": "c-model", "id": "cm-1",
        "content": [{"type": "text", "text": "reading"},
                    {"type": "tool_use", "id": "cu-1", "name": "Read", "input": {"file_path": path, "note": os.environ["MK_ARGUMENTS"]}}],
        "usage": {"input_tokens": 11, "output_tokens": 22, "cache_read_input_tokens": 3, "cache_creation_input_tokens": 1}}),
    cc("user", 13, message={"role": "user", "content": [{"type": "tool_result", "tool_use_id": "cu-1",
        "content": os.environ["MK_RESULT"] + " " + os.environ["SEC_SK"]}]}),
    cc("user", 14, message={"role": "user", "content": "thanks"}),
]
for env, lines in (("PI_FILE", pi), ("CC_FILE", claude)):
    with open(os.environ[env], "w", encoding="utf-8") as handle:
        for line in lines:
            handle.write(json.dumps(line) + "\n")
PY
  mv "$R/sessions/pi.jsonl" "$pi_dir/rnd-pi.jsonl"
  mv "$R/sessions/cc.jsonl" "$cc_dir/rnd-cc.jsonl"
}
export MK_PIPROMPT MK_ARGUMENTS MK_RESULT SEC_SK

# run_round <mode>: the round of the end-to-end check in $SCRATCH/<mode>, once.
run_round() {
  local mode=$1
  MODE=$mode
  case "$ROUNDS_DONE" in *" $mode "*) return 0 ;; esac
  ROUNDS_DONE="$ROUNDS_DONE$mode "
  local R="$SCRATCH/$mode" saved=$SCRATCH
  mkdir -p "$R/home/claude" "$R/mock"
  python3 -B "$TESTS/mock-collector.py" "$R/mock" > "$R/mock.log" 2>&1 &
  BG_PIDS="$BG_PIDS $!"
  if ! wait_for "$R/mock/port"; then fail "the mock collector of the $mode round starts ($OT $CUR)" "$(cat "$R/mock.log")"; return 1; fi
  local port; port=$(cat "$R/mock/port")
  # Step 0: the factory, its team, the worktree of A, the boards.
  ensure_factory_bin
  F="$R/factory"; LOCKS="$R/locks"
  if ! "$FACTORY_BIN" init "$F" --skill "$SKILL" --name "e2e round" --prefix t > "$R/init.out" 2>&1; then
    fail "factory init makes the factory of the $mode round ($OT $CUR)" "$(cat "$R/init.out")"; return 1
  fi
  grep -v '^LOCK_DIR=' "$F/factory.env" > "$F/factory.env.new"
  printf 'LOCK_DIR="%s"\n' "$LOCKS" >> "$F/factory.env.new"
  mv "$F/factory.env.new" "$F/factory.env"
  case $mode in
    full) printf 'OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:%s"\nFACTORY_OTEL_CAPTURE="full"\n' "$port" >> "$F/factory.env" ;;
    metadata) printf 'OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:%s"\n' "$port" >> "$F/factory.env"; printf '503\n' > "$R/mock/answer" ;;
  esac
  write_standins "$R/standin"
  local pi_args='--name {name} --model test/model --append-system-prompt {role_file}'
  local claude_args='--name {name} --model test-model --permission-mode auto --append-system-prompt-file {role_file}'
  printf '%s\t%s\t%s\t%s\n' t-orch orchestrator pi "$pi_args" t-spec spec pi "$pi_args" t-reviewer reviewer claude "$claude_args" > "$F/team.tsv"
  SCRATCH=$R
  new_repo app feat || fail "a worktree for item A of the $mode round ($OT $CUR)"
  SCRATCH=$saved
  mkdir -p "$WT/.walden/specs/feat"
  printf '%s\n' "---" "status: in-review" "approved_at:" "---" "" "# The requirements" "" "One sentence." > "$WT/.walden/specs/feat/requirements.md"
  tgit -C "$WT" add .walden; tgit -C "$WT" commit -q -m "requirements of feat"
  echo "false" > "$F/hooks/r-dirty.post.sh"
  mkdir -p "$F/state"
  printf 't-orch\tw0:orch\n' > "$F/state/panes.tsv"
  rr env HERDR_PANE_ID=w0:orch "$F/bin/factory" item add A --title "Item A" --kind feature --source "test" --worktree "app=wt/app/feat" --feature feat > "$R/out.init-a" 2>&1 || fail "item add A ($OT $CUR)" "$(cat "$R/out.init-a")"
  rr env HERDR_PANE_ID=w0:orch "$F/bin/factory" assign A --to t-spec --step spec > "$R/out.assign-a" 2>&1 || fail "assign A spec ($OT $CUR)" "$(cat "$R/out.assign-a")"
  rr env HERDR_PANE_ID=w0:orch "$F/bin/factory" item add B --title "Item B" --kind feature --source "test" --worktree "app=wt/app/other" --feature other > "$R/out.init-b" 2>&1 || fail "item add B ($OT $CUR)" "$(cat "$R/out.init-b")"
  rm -f "$F/state/panes.tsv"
  "$FACTORY_BIN" init --new-product "$R/product" --skill "$SKILL" > "$R/product.out" 2>&1
  : > "$R/steps"
  # Step 1: the team and its daemon.
  step up rr env HERDR_ENV=1 "$F/bin/factory" agents up
  DPID=$(sed -n 's/^telemetry: daemon started (pid \([0-9]*\)).*$/\1/p' "$R/out.up" | head -n 1)
  printf '%s\n' "$DPID" > "$R/daemon.pid.printed"
  BG_PIDS="$BG_PIDS $DPID"
  local orch_pane spec_pane rev_pane
  orch_pane=$(awk -F '\t' '$1 == "t-orch" { print $2; exit }' "$F/state/panes.tsv")
  spec_pane=$(awk -F '\t' '$1 == "t-spec" { print $2; exit }' "$F/state/panes.tsv")
  rev_pane=$(awk -F '\t' '$1 == "t-reviewer" { print $2; exit }' "$F/state/panes.tsv")
  # Step 2: three runs of the lock in the worktree of A.
  ( cd "$WT" && step r-ok rr "$F/bin/factory" lock r-ok -- true "$MK_COMMAND" "$SEC_BEARER" )
  # Its standard output goes to /dev/null, so that no pipe of the caller stays open while the stopped
  # command ends.
  ( cd "$WT" && rr "$F/bin/factory" lock r-timeout --run-timeout 1 -- sleep 30 > /dev/null 2>&1; printf 'r-timeout %s\n' "$?" >> "$R/steps" )
  ( cd "$WT" && step r-dirty rr "$F/bin/factory" lock r-dirty -- true )
  # Step 3: an approval and a preflight.
  ( cd "$WT" && step approve rr env -u HERDR_PANE_ID PATH="$R/standin:$PATH" "$F/bin/factory" approve A requirements )
  step preflight rr env PATH="$R/standin:$PATH" "$F/bin/factory" preflight "$WT" feat
  # Step 4: a notification.
  step notify rr env -u FACTORY_NOTIFY_SILENT HERDR_ENV=1 "$F/bin/factory" notify "a decision waits" "$MK_NOTIFY"
  # Step 5: question 1 of A and question 2 of B via bin/factory ask, and a sample.
  python3 -B - "$R/q1.json" "$R/q2.json" "$MK_QUESTION" "$SEC_GHP" <<'PY'
import json, sys
q1, q2, mk, sec = sys.argv[1:5]
json.dump({"audience": "operator", "blocking": True, "question": "Which contract? %s %s" % (mk, sec),
           "options": ["A", "B"], "recommended": "A"}, open(q1, "w", encoding="utf-8"))
json.dump({"audience": "operator", "blocking": False, "question": "Which name?", "default": "A"},
          open(q2, "w", encoding="utf-8"))
PY
  rr env HERDR_PANE_ID="$orch_pane" "$F/bin/factory" ask --item A --file "$R/q1.json" > "$R/out.ask1" 2>&1 || fail "ask q1 ($OT $CUR)" "$(cat "$R/out.ask1")"
  rr env HERDR_PANE_ID="$orch_pane" "$F/bin/factory" ask --item B --file "$R/q2.json" > "$R/out.ask2" 2>&1 || fail "ask q2 ($OT $CUR)" "$(cat "$R/out.ask2")"
  step sample1 rr env HERDR_ENV=1 "$F/bin/telemetry.py" --sample
  # Step 6: A moves to round 0, the decision, a finding, a signal via bin/factory.
  local head_a
  head_a=$(git -C "$WT" rev-parse HEAD)
  rr env HERDR_PANE_ID="$orch_pane" "$F/bin/factory" assign A --to t-reviewer --step round0 --on design --commit "app=$head_a" > "$R/out.round0" 2>&1 || fail "assign A round0 ($OT $CUR)" "$(cat "$R/out.round0")"
  rr env -u HERDR_PANE_ID "$F/bin/factory" answer 1 --by operator --text "A $MK_DECISION" > "$R/out.answer1" 2>&1 || fail "answer 1 ($OT $CUR)" "$(cat "$R/out.answer1")"
  python3 -B - "$R/round.json" "$head_a" "$MK_FINDING" <<'PY'
import json, sys
out, sha, mk = sys.argv[1:4]
json.dump({"round": 0, "on": "design", "commits": {"app": sha},
           "findings": [{"severity": "major", "owner": "t-spec", "place": "design.md:1", "title": mk}]},
          open(out, "w", encoding="utf-8"))
PY
  rr env HERDR_PANE_ID="$rev_pane" "$F/bin/factory" review submit A --file "$R/round.json" > "$R/out.review" 2>&1 || fail "review submit A ($OT $CUR)" "$(cat "$R/out.review")"
  rr env HERDR_PANE_ID="$spec_pane" "$F/bin/factory" signal "the round was told $MK_SIGNAL" --source "board/A" > "$R/out.signal" 2>&1 || fail "signal ($OT $CUR)" "$(cat "$R/out.signal")"
  # Step 7: the sessions.
  write_sessions
  # Step 8: a sample while the lock of another resource is held, from the folder of the factory.
  ( cd "$F" && rr "$F/bin/factory" lock r-held -- sh -c 'touch "$1"; n=0; while [ ! -e "$2" ] && [ "$n" -lt 1200 ]; do n=$((n + 1)); sleep 0.05; done' sh "$R/held" "$R/release" > /dev/null 2>&1; printf 'r-held %s\n' "$?" >> "$R/steps" ) &
  local holder=$!
  BG_PIDS="$BG_PIDS $holder"
  if wait_for "$R/held"; then step sample2 rr env HERDR_ENV=1 "$F/bin/telemetry.py" --sample
  else printf 'sample2 held-never-started\n' >> "$R/steps"; fi
  : > "$R/release"
  wait "$holder" 2> /dev/null
  # Steps 9 and 10: remove an agent, close the round.
  step remove rr env HERDR_ENV=1 "$F/bin/factory" agents remove t-reviewer
  step close rr env -u HERDR_ENV "$F/bin/factory" close --product "$R/product"
  # Step 11 (metadata): the collector answers 200 now, and one export sends everything.
  if [ "$mode" = metadata ]; then
    printf '200\n' > "$R/mock/answer"
    step once rr "$F/bin/telemetry.py" --once
  fi
  if [ "$mode" = off ]; then off_contrast "$R" "$port"; fi
  return 0
}

# off_contrast <round folder> <port>: what R7.AC5 and R7.AC6 read, written down first, and then the
# contrast: a notification and an export with the endpoint on their command lines must reach the mock.
off_contrast() {
  local R=$1 port=$2
  if [ -f "$R/mock/requests.jsonl" ]; then wc -l < "$R/mock/requests.jsonl" | tr -d ' ' > "$R/off.requests"; else echo 0 > "$R/off.requests"; fi
  if [ -e "$F/state/telemetry" ]; then echo yes > "$R/off.state"; else echo no > "$R/off.state"; fi
  ps -Aww -o pid=,command= | NEEDLE="$F/bin/telemetry.py" python3 -B -c '
import os, sys
for line in sys.stdin:
    if os.environ["NEEDLE"] in line:
        print(line.rstrip())' > "$R/off.procs"
  rr env HERDR_ENV=1 OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:$port" "$F/bin/factory" notify "contrast" "a notification" > /dev/null 2>&1
  rr env OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:$port" "$F/bin/telemetry.py" --once > /dev/null 2>&1
  if [ -f "$R/mock/requests.jsonl" ]; then wc -l < "$R/mock/requests.jsonl" | tr -d ' ' > "$R/off.after"; else echo 0 > "$R/off.after"; fi
}

# steps_ok <mode>: the steps of the round exited as the test expects (non-vacuity of every criterion).
steps_ok() {
  local mode=$1 R="$SCRATCH/$1" expected actual
  expected="up 0
r-ok 0
r-timeout 124
r-dirty 0
approve 0
preflight 0|1
notify 0
sample1 0
sample2 0
r-held 0
remove 0
close 0"
  if [ "$mode" = metadata ]; then expected="$expected
once 0"; fi
  actual=$(python3 -B - "$R/steps" <<PY
import sys
want = """$expected""".split("\n")
got = sorted(open(sys.argv[1], encoding="utf-8").read().split("\n")[:-1])
names = {w.split()[0]: w.split()[1].split("|") for w in want}
seen = {}
for line in got:
    name, status = line.split(" ", 1)
    seen[name] = status
bad = ["%s: %s, expected %s" % (n, seen.get(n, "not run"), "|".join(c)) for n, c in names.items() if seen.get(n) not in c]
print("ok" if not bad else "; ".join(bad))
PY
)
  eq "the steps of the $mode round exited as expected" "$actual" ok
}
# round <mode>: the round, once, and the check of its steps.
round() {
  MODE=$1
  run_round "$1" || return 1
  steps_ok "$1"
}

# ---------------------------------------------------------------- the criteria

c_R6_AC1() {
  begin R6.AC1; round full
  ok_py "each received record of item A is in the trace of A, and each of the eleven names was received" '
bad = []
for name in SPANS7:
    got = named(name)
    if not got: bad.append("no span " + name)
    bad += ["span %s in another trace" % name for s in got if s["traceId"] != tid("A") and not (name == "lock.run" and A(s).get("lock.resource") == "r-held")]
for name in LOGS4:
    got = event(name)
    if not got: bad.append("no log " + name)
    bad += ["log %s in another trace" % name for l in got if l["traceId"] != tid("A") and not (name == "operator.question" and number(l) == "2")]
print("ok" if not bad else "; ".join(bad))'
  end_crit
}

c_R6_AC2() {
  begin R6.AC2; round full
  ok_py "the agent.turn span of the Claude Code session is in the trace of A, found by a path" '
got = [s for s in named("agent.turn") if A(s).get("agent.kind") == "claude"]
print("ok" if len(got) >= 1 and all(s["traceId"] == tid("A") and A(s).get("factory.item.source") == "path" for s in got) else "got %r" % [(s["traceId"], A(s).get("factory.item.source")) for s in got])'
  end_crit
}

c_R6_AC3() {
  begin R6.AC3; round full
  ok_py "the question of item B is in the trace of B, which is not that of A" '
got = [l for l in event("operator.question") if number(l) == "2"]
print("ok" if len(got) == 1 and got[0]["traceId"] == tid("B") and tid("B") != tid("A") else "got %r" % [l["traceId"] for l in got])'
  end_crit
}

c_R6_AC4() {
  begin R6.AC4; round full
  ok_py "each of the five logs of the round was received, in the trace of the round" '
bad = []
for name in ("operator.notify", "agent.lifecycle", "retro.signal", "factory.attention", "round.closed"):
    got = event(name)
    if not got: bad.append("no log " + name)
    bad += ["log %s in another trace" % name for l in got if l["traceId"] != tid()]
print("ok" if not bad else "; ".join(bad))'
  end_crit
}

c_R6_AC5() {
  begin R6.AC5; round full
  ok_py "each agent.turn span of A has one link, to the trace of the round" '
got = [s for s in named("agent.turn") if s["traceId"] == tid("A")]
bad = [s["spanId"] for s in got if [k["traceId"] for k in s.get("links", [])] != [tid()]]
print("ok" if got and not bad else "turns %d, bad %r" % (len(got), bad))'
  end_crit
}

c_R6_AC6() {
  begin R6.AC6; round full
  ok_py "every resource of every request has the factory.round.id of the round" '
got = resources()
print("ok" if got and all(a.get("factory.round.id") == RID for a in got) else "got %r, want %s" % (sorted(set(str(a.get("factory.round.id")) for a in got)), RID))'
  end_crit
}

c_R6_AC7() {
  begin R6.AC7; round full
  ok_py "a point of each of the seven metrics was received" '
want = ("factory.items", "factory.agents", "factory.questions.blocking", "factory.questions.non_blocking", "factory.lock.held_seconds", "factory.disk.free_gb", "factory.attention.count")
missing = [n for n in want if not points(n)]
print("ok" if not missing else "no point of " + ",".join(missing))'
  end_crit
}

c_R6_AC8() {
  begin R6.AC8; round full
  local R="$SCRATCH/full" pid left
  pid=$(cat "$R/daemon.pid.printed")
  if [ -n "$pid" ]; then pass "$(nm "bin/factory agents up printed the pid of the daemon")"; else fail "$(nm "bin/factory agents up printed the pid of the daemon")" "$(cat "$R/out.up")"; fi
  eq "the daemon that up started is not running after bin/factory close" "$(if [ -n "$pid" ] && kill -0 "$pid" 2> /dev/null; then echo running; else echo gone; fi)" gone
  left=$(ps -Aww -o pid=,command= | NEEDLE="$R/factory/bin/telemetry.py" python3 -B -c '
import os, sys
for line in sys.stdin:
    if os.environ["NEEDLE"] in line:
        print(line.rstrip())')
  eq "no process holds the telemetry script of the factory" "$left" ""
  eq "bin/telemetry.py --status shows 0 bytes pending" \
    "$(rr_status full | grep '^pending:')" "pending: events.jsonl 0 bytes"
  end_crit
}
rr_status() { local R="$SCRATCH/$1"; env HOME="$R/home" CLAUDE_CONFIG_DIR="$R/home/claude" "$R/factory/bin/telemetry.py" --status 2>&1; }

c_R6_AC9() {
  begin R6.AC9; round full
  MODE=full
  local table='
import re
def catalog(text):
    names, found = set(), False
    for line in text.split("\n"):
        cells = [c.strip() for c in line.strip().strip("|").split("|")]
        if not found:
            found = line.startswith("|") and cells == ["Name", "Kind", "Written by", "Trace"]
            continue
        if not line.startswith("|"): break
        m = re.match(r"^`([^`]+)`$", cells[0])
        if m: names.add(m.group(1))
    return names
RECEIVED = set(s["name"] for s in spans()) | set(A(l).get("event.name") for l in logs()) | set(m["name"] for m in metrics())
RECEIVED.discard(None)
text = open(os.environ["RUNNING_MD"], encoding="utf-8").read()'
  ok_py "every name received is in the catalog of the telemetry section" "$table
missing = sorted(RECEIVED - catalog(text))
print('ok' if RECEIVED and not missing else 'not in the catalog: %r' % missing)"
  ok_py "the same comparison on a catalog without the row of agent.compaction fails and names it" "$table
cut = '\n'.join(l for l in text.split('\n') if not l.startswith('| \`agent.compaction\` |'))
missing = sorted(RECEIVED - catalog(cut))
print('ok' if missing == ['agent.compaction'] else 'got %r' % missing)"
  end_crit
}

c_R6_AC10() {
  begin R6.AC10; round metadata
  ok_py "some request was answered 503, each spanId is in exactly one request answered 200, and the spans of the 200 requests have the seven names" '
st = [r["status"] for r in R if r["method"] == "POST"]
ids = [s["spanId"] for s in spans()]
once = {}
for r in reqs("/v1/traces"):
    if r["status"] == 200:
        for x in (r["body"] or {}).get("resourceSpans", []):
            for sc in x.get("scopeSpans", []):
                for s in sc.get("spans", []):
                    once[s["spanId"]] = once.get(s["spanId"], 0) + 1
bad = []
if 503 not in st: bad.append("no request was answered 503")
if not ids: bad.append("no span received")
bad += ["span %s delivered %d times" % (i, once.get(i, 0)) for i in set(ids) if once.get(i, 0) != 1]
names200 = set(s["name"] for s in spans(200))
bad += ["no %s span in a request answered 200" % n for n in SPANS7 if n not in names200]
print("ok" if not bad else "; ".join(bad))'
  end_crit
}

c_R7_AC1() {
  begin R7.AC1; round metadata
  ok_py "the round sent requests with its spans, and no body holds any of the nine markers" '
found = [m for m in os.environ["MARKERS"].split() if m in T]
names = set(s["name"] for s in spans())
print("ok" if R and set(SPANS7) <= names and not found else "requests %d, markers found %r, spans %r" % (len(R), found, sorted(names)))'
  end_crit
}

c_R7_AC2() {
  begin R7.AC2; round full
  ok_py "each of the nine markers is in a body" '
missing = [m for m in os.environ["MARKERS"].split() if m not in T]
print("ok" if not missing else "missing %r" % missing)'
  end_crit
}

c_R7_AC3() {
  begin R7.AC3; round full
  ok_py "no body holds a secret, and the command, the question and the tool result hold [REDACTED]" '
secrets = [os.environ["SEC_BEARER"], os.environ["SEC_BEARER"].split()[1], os.environ["SEC_GHP"], os.environ["SEC_SK"]]
bad = ["a body holds a secret" for s in secrets if s in T]
cmd = [A(s).get("command", "") for s in named("lock.run") if A(s).get("lock.resource") == "r-ok"]
if not (cmd and "zqcommand71" in cmd[0] and "[REDACTED]" in cmd[0]): bad.append("command: %r" % cmd)
ques = [A(l).get("operator.question.text", "") for l in event("operator.question") if number(l) == "1"]
if not (ques and "zqquestion73" in ques[0] and "[REDACTED]" in ques[0]): bad.append("question: %r" % ques)
res = [A(s).get("gen_ai.tool.call.result", "") for s in named("agent.tool_call") if "zqresult79" in str(A(s).get("gen_ai.tool.call.result", ""))]
if not (res and "[REDACTED]" in res[0]): bad.append("tool result: %r" % res)
print("ok" if not bad else "; ".join(bad))'
  end_crit
}

c_R7_AC4() {
  begin R7.AC4; round full
  ok_py "no body holds the path of the factory or the home, and the paths it replaced are in it as <factory>" '
bad = [p for p in (os.environ["FREAL"], os.environ["ROUND_HOME"]) if p in T]
print("ok" if not bad and "<factory>" in T else "found %r, <factory> in bodies: %s" % (bad, "<factory>" in T))'
  end_crit
}

c_R7_AC5() {
  begin R7.AC5; round off
  local R="$SCRATCH/off"
  eq "the mock collector received no request" "$(cat "$R/off.requests")" 0
  eq "contrast: a notification and an export with the endpoint on their command lines reach it" \
    "$(if [ "$(cat "$R/off.after")" -gt 0 ]; then echo reached; else echo "none: $(cat "$R/off.after")"; fi)" reached
  end_crit
}

c_R7_AC6() {
  begin R7.AC6; round off
  local R="$SCRATCH/off"
  eq "the factory has no state/telemetry" "$(cat "$R/off.state")" no
  eq "no process holds the telemetry script of the factory" "$(cat "$R/off.procs")" ""
  eq "contrast: the notification with an endpoint made a spool" "$(if [ -e "$R/factory/state/telemetry/events.jsonl" ]; then echo made; else echo none; fi)" made
  end_crit
}

# ---------------------------------------------------------------- the whole file

run_criterion() {
  case $1 in
    R6.AC1) c_R6_AC1 ;; R6.AC2) c_R6_AC2 ;; R6.AC3) c_R6_AC3 ;; R6.AC4) c_R6_AC4 ;; R6.AC5) c_R6_AC5 ;;
    R6.AC6) c_R6_AC6 ;; R6.AC7) c_R6_AC7 ;; R6.AC8) c_R6_AC8 ;; R6.AC9) c_R6_AC9 ;; R6.AC10) c_R6_AC10 ;;
    R7.AC1) c_R7_AC1 ;; R7.AC2) c_R7_AC2 ;; R7.AC3) c_R7_AC3 ;; R7.AC4) c_R7_AC4 ;; R7.AC5) c_R7_AC5 ;;
    R7.AC6) c_R7_AC6 ;;
  esac
}

scratch
export RUNNING_MD="$SKILL/references/running.md"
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
  if [ "$HELD_N" -eq 16 ] && [ -z "$missing" ]; then
    pass "every criterion of $OT holds (16)"
  else
    fail "every criterion of $OT holds (16)" "held: $HELD_N" "missing:$missing"
  fi
fi
# Every process the file listed (the mocks, the daemons that up printed, a held call) ends with it.
for pid in $BG_PIDS; do
  kill -KILL "$pid" 2> /dev/null
  wait "$pid" 2> /dev/null
done
BG_PIDS=""
finish
