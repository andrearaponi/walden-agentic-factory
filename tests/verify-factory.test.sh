#!/usr/bin/env bash
# verify-factory.test.sh — regression tests for .agents/skills/verify-factory/scripts/verify-factory.sh
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"
scratch

HELPER="$SKILL/.agents/skills/verify-factory/scripts/verify-factory.sh"
expect_exists "verify-factory.sh exists" "$HELPER"

# The driver runs a command when it is read, so only its version reader is taken out of it.
# version_of <version>: what the reader gives for a SKILL.md that declares it.
version_of() {
  mkdir -p "$SCRATCH/version"
  printf 'metadata:\n  version: "%s"\n' "$1" > "$SCRATCH/version/SKILL.md"
  (eval "$(sed -n '/^read_skill_version() {$/,/^}$/p' "$HELPER")"; read_skill_version "$SCRATCH/version")
}
expect_eq "the driver reads a stable version" "$(version_of 9.9.9)" "9.9.9"
expect_eq "and a release candidate with its suffix" "$(version_of 9.9.9-rc.12)" "9.9.9-rc.12"
for other in 9.9.9-beta 9.9.9-rc. 9.9.9-rc.1.2; do
  expect_eq "$other is no version for the driver" "$(version_of "$other")" ""
done

# ---- Teardown of the services that checks 1.4 and 2.1 start ----
# A detached service outlives this script. On every way out, the service of a
# scratch round registered here is ended before its folder goes: only a process
# of the program and the round of that folder, checked again before each signal,
# with numbers from pgrep and never from a file. SCRATCH is a physical path, so a
# path is passed and resolved in one spelling.
ROUNDS=()
# shellcheck disable=SC2016 # the dollar signs are characters of the expression
ere() { printf '%s' "$1" | sed 's/[][\\.*^$(){}+?|]/\\&/g'; }
pids_of() {           # <ERE>: the processes whose command line matches
  local out rc
  out=$(pgrep -f -- "$1"); rc=$?
  case $rc in 0) printf '%s\n' "$out" ;; 1) ;; *) return 2 ;; esac
}
wait_gone() {         # <ERE>: waits, with a limit, until no process matches
  local n left
  for ((n = 0; n < 200; n++)); do
    left=$(pids_of "$1") || return 2
    if [ -z "$left" ]; then return 0; fi
    sleep 0.1
  done
  return 1
}
end_matching() {      # <pattern> <ERE of program and operation> <ERE of the folder or "">
  local signal pids pid command
  for signal in INT KILL; do
    pids=$(pids_of "$1") || return 1
    for pid in $pids; do
      command=$(ps -ww -o command= -p "$pid")
      pids_of "$1" | grep -qx "$pid" || continue  # it has ended meanwhile
      [ -n "$command" ] || return 1
      printf '%s\n' "$command" | grep -qE -- "$2" || continue
      if [ -n "$3" ]; then printf '%s\n' "$command" | grep -qE -- "$3" || continue; fi
      kill -"$signal" "$pid" 2>/dev/null
    done
    if wait_gone "$1"; then return 0; fi
  done
  return 1
}
end_round() {         # <scratch>: ends the service of <scratch>/round
  local folder connector
  folder=$(ere "$1/round")
  connector=$(ere "$1/fake-bin/hc")
  end_matching "($folder)(\$| |/)" "(^| )$(ere "$1/round/bin/factory") serve(\$| )" " --factory[ =]$folder(\$| )" || return 1
  # The fake connector ends with its service. One that stays is ended too.
  if wait_gone "($connector) connect(\$| )"; then return 0; fi
  end_matching "($connector) connect(\$| )" "(^| )$connector connect(\$| )" ""
  return 1
}
end_rounds() {
  local sc status=0
  for sc in ${ROUNDS[@]+"${ROUNDS[@]}"}; do
    if ! end_round "$sc"; then
      fail "teardown of the round in $sc" "a process of it is still there, or pgrep or ps could not answer"
      status=1
    elif [ -d "$sc" ] && ! "$HELPER" cleanup --scratch "$sc" > "$SCRATCH/teardown-clean.out" 2>&1; then
      fail "cleanup of the round in $sc" "$(cat "$SCRATCH/teardown-clean.out")"
      status=1
    fi
  done
  if [ "$status" -ne 0 ]; then SCRATCH=""; fi   # what failed is kept as evidence
  cleanup
  if [ "$status" -ne 0 ]; then exit 1; fi
}
trap end_rounds EXIT
# ---- end of the teardown ----

# ---- Finding 1.1: cleanup and session refuse arbitrary non-scratch directories ----
PRECIOUS="$SCRATCH/t1-precious"
mkdir -p "$PRECIOUS"
printf 'important data\n' > "$PRECIOUS/important.txt"
if "$HELPER" cleanup --scratch "$PRECIOUS" > "$SCRATCH/t1.out" 2>&1; then
  fail "1.1 cleanup refuses non-scratch directory without sentinel" "$(cat "$SCRATCH/t1.out")"
else
  pass "1.1 cleanup refuses non-scratch directory without sentinel"
fi
expect_exists "1.1 precious file survives refused cleanup" "$PRECIOUS/important.txt"

EXISTING="$SCRATCH/t2-existing"
mkdir -p "$EXISTING"
printf 'keep me\n' > "$EXISTING/keep-me.txt"
if "$HELPER" session --worktree "$SCRATCH/does-not-exist" --scratch "$EXISTING" --evidence "$SCRATCH/t2-ev" > "$SCRATCH/t2.out" 2>&1; then
  fail "1.1 session fails on bad worktree" "$(cat "$SCRATCH/t2.out")"
else
  pass "1.1 session fails on bad worktree"
fi
expect_exists "1.1 existing non-scratch dir survives failed session" "$EXISTING/keep-me.txt"

if "$HELPER" launch --worktree "$SKILL" --scratch "$EXISTING" > "$SCRATCH/t2-launch.out" 2>&1; then
  fail "1.1 launch refuses existing non-empty dir without sentinel" "$(cat "$SCRATCH/t2-launch.out")"
else
  pass "1.1 launch refuses existing non-empty dir without sentinel"
fi
expect_exists "1.1 existing non-empty dir untouched after refused launch" "$EXISTING/keep-me.txt"

if "$HELPER" launch --worktree "$SKILL" --scratch "$SKILL" > "$SCRATCH/t2-wt.out" 2>&1; then
  fail "1.1 launch refuses scratch equal to worktree" "$(cat "$SCRATCH/t2-wt.out")"
else
  pass "1.1 launch refuses scratch equal to worktree"
fi

if "$HELPER" launch --worktree "$SKILL" --scratch "$SKILL/.verify-inside-wt-test" > "$SCRATCH/t2-inwt.out" 2>&1; then
  fail "1.1 launch refuses scratch inside worktree" "$(cat "$SCRATCH/t2-inwt.out")"
else
  pass "1.1 launch refuses scratch inside worktree"
fi

# ---- Finding 1.3: missing option values fail immediately without looping ----
for sub_flag in "launch:--scratch" "doctor:--scratch" "exec:--scratch" "cleanup:--scratch" "session:--evidence"; do
  sub=${sub_flag%%:*}
  opt=${sub_flag#*:}
  if "$HELPER" "$sub" "$opt" > "$SCRATCH/t3-${sub}.out" 2>&1; then
    fail "1.3 $sub $opt without value fails" "$(cat "$SCRATCH/t3-${sub}.out")"
  else
    expect_grep "1.3 $sub $opt reports missing value" "requires a value" "$SCRATCH/t3-${sub}.out"
  fi
done

# ---- Finding 1.2: cleanup never kills unrelated PID in state/serve.pid ----
SC_PID="$SCRATCH/t4-scratch"
if ! "$HELPER" launch --worktree "$SKILL" --scratch "$SC_PID" --prefix vft4 > "$SCRATCH/t4-launch.out" 2>&1; then
  fail "1.2 launch scratch" "$(cat "$SCRATCH/t4-launch.out")"
  finish
fi
python3 -c 'import time; time.sleep(60)' &
UNRELATED_PID=$!
BG_PIDS="$BG_PIDS $UNRELATED_PID"
printf '%s\n' "$UNRELATED_PID" > "$SC_PID/round/state/serve.pid"
if "$HELPER" cleanup --scratch "$SC_PID" > "$SCRATCH/t4-clean.out" 2>&1; then
  pass "1.2 cleanup succeeds with stale unrelated serve.pid"
else
  fail "1.2 cleanup succeeds with stale unrelated serve.pid" "$(cat "$SCRATCH/t4-clean.out")"
fi
if kill -0 "$UNRELATED_PID" 2>/dev/null; then
  pass "1.2 unrelated process survives cleanup"
else
  fail "1.2 unrelated process was killed by cleanup"
fi
kill -KILL "$UNRELATED_PID" 2>/dev/null || true
wait "$UNRELATED_PID" 2>/dev/null || true

# ---- Finding 1.4: SIGKILLed serve leaves no stranded fake hc children after cleanup ----
SC_KILL="$SCRATCH/t6-scratch"
if ! "$HELPER" launch --worktree "$SKILL" --scratch "$SC_KILL" --prefix vft6 > "$SCRATCH/t6-launch.out" 2>&1; then
  fail "1.4 launch scratch" "$(cat "$SCRATCH/t6-launch.out")"
  finish
fi
ROUNDS+=("$SC_KILL")
if ! "$HELPER" exec --scratch "$SC_KILL" -- bin/factory agents up > "$SCRATCH/t6-up.out" 2>&1; then
  fail "1.4 agents up" "$(cat "$SCRATCH/t6-up.out")"
else
  SERVE_PID=$(tr -d ' \t\r\n' < "$SC_KILL/round/state/serve.pid")
  kill -KILL "$SERVE_PID" 2>/dev/null || true
  if "$HELPER" cleanup --scratch "$SC_KILL" > "$SCRATCH/t6-clean.out" 2>&1; then
    pass "1.4 cleanup recovers cleanly after SIGKILLed serve"
  else
    fail "1.4 cleanup recovers cleanly after SIGKILLed serve" "$(cat "$SCRATCH/t6-clean.out")"
  fi
  expect_gone "1.4 scratch removed after SIGKILLed serve" "$SC_KILL"
fi

# ---- Finding 1.5 & 1.8: factory.env OTLP guard and last LOCK_DIR check ----
SC_ENV="$SCRATCH/t8-scratch"
if ! "$HELPER" launch --worktree "$SKILL" --scratch "$SC_ENV" --prefix vft8 > "$SCRATCH/t8-launch.out" 2>&1; then
  fail "1.5/1.8 launch scratch" "$(cat "$SCRATCH/t8-launch.out")"
  finish
fi

# Neither an ambient endpoint nor the next hc on PATH may win.
# shellcheck disable=SC2016 # Expand the variables in the isolated child.
if HC_SESSION=host HC_SOCKET=host HC_TERMINAL_ID=t7 FACTORY_LAUNCH_ID=host \
    "$HELPER" exec --scratch "$SC_ENV" -- sh -c '
      test "$HC_SOCKET" = "$SCRATCH/fake-core/endpoint" &&
      test "$HOME" = "$SCRATCH/home" && test -z "${HC_TERMINAL_ID:-}${FACTORY_LAUNCH_ID:-}" &&
      test "$(command -v hc)" = "$SCRATCH/fake-bin/hc"'; then
  pass "scratch Core selection replaces ambient runtime settings"
else
  fail "scratch Core selection replaces ambient runtime settings"
fi
mv "$SC_ENV/fake-bin/hc" "$SC_ENV/hc.saved"
if "$HELPER" exec --scratch "$SC_ENV" -- true > "$SCRATCH/missing-hc.out" 2>&1; then
  fail "exec refuses a missing fake hc"
else
  expect_grep "exec refuses a missing fake hc" "fake.*hc|fake runtime" "$SCRATCH/missing-hc.out"
fi
mv "$SC_ENV/hc.saved" "$SC_ENV/fake-bin/hc"

printf 'OTEL_EXPORTER_OTLP_ENDPOINT="http://remote.example:4318"\n' >> "$SC_ENV/round/factory.env"
if "$HELPER" exec --scratch "$SC_ENV" -- bin/factory telemetry status > "$SCRATCH/t8-status.out" 2>&1; then
  expect_grep "1.5 exec disables telemetry even when factory.env has remote endpoint" "telemetry: disabled" "$SCRATCH/t8-status.out"
else
  fail "1.5 exec telemetry status" "$(cat "$SCRATCH/t8-status.out")"
fi

if "$HELPER" exec --scratch "$SC_ENV" --allow-loopback-otel -- bin/factory telemetry status > "$SCRATCH/t8-allow.out" 2>&1; then
  fail "1.5 exec --allow-loopback-otel refuses remote factory.env endpoint" "$(cat "$SCRATCH/t8-allow.out")"
else
  expect_grep "1.5 exec --allow-loopback-otel explains loopback rule" "loopback" "$SCRATCH/t8-allow.out"
fi

if "$HELPER" doctor --scratch "$SC_ENV" > "$SCRATCH/t8-doc.out" 2>&1; then
  fail "1.5 doctor rejects non-loopback factory.env endpoint" "$(cat "$SCRATCH/t8-doc.out")"
else
  pass "1.5 doctor rejects non-loopback factory.env endpoint"
fi

# Reset factory.env OTLP line and test trailing LOCK_DIR="" override (Finding 1.8).
grep -v '^OTEL_EXPORTER_OTLP_ENDPOINT=' "$SC_ENV/round/factory.env" > "$SC_ENV/round/factory.env.tmp"
mv "$SC_ENV/round/factory.env.tmp" "$SC_ENV/round/factory.env"
printf 'LOCK_DIR=""\n' >> "$SC_ENV/round/factory.env"
if "$HELPER" doctor --scratch "$SC_ENV" > "$SCRATCH/t15-doc.out" 2>&1; then
  fail "1.8 doctor rejects trailing LOCK_DIR override" "$(cat "$SCRATCH/t15-doc.out")"
else
  expect_grep "1.8 doctor names effective LOCK_DIR mismatch" "effective LOCK_DIR" "$SCRATCH/t15-doc.out"
fi
"$HELPER" cleanup --scratch "$SC_ENV" > /dev/null 2>&1 || true

# ---- Finding 1.6: telemetry-export recipe sends real OTLP payload on telemetry export ----
SC_TEL="$SCRATCH/t12-scratch"
if ! "$HELPER" launch --worktree "$SKILL" --scratch "$SC_TEL" --prefix vft12 > "$SCRATCH/t12-launch.out" 2>&1; then
  fail "1.6 launch scratch" "$(cat "$SCRATCH/t12-launch.out")"
  finish
fi
MOCK_DIR="$SC_TEL/mock-otlp"
MOCK_PORT_FILE="$SC_TEL/mock-port.txt"
mkdir -p "$MOCK_DIR" "$SC_TEL/fake-home/.pi/agent/sessions" "$SC_TEL/fake-home/.claude/projects"
python3 -B - "$MOCK_DIR" "$MOCK_PORT_FILE" <<'PY' &
import http.server, os, sys

out_dir, port_file = sys.argv[1], sys.argv[2]
count = [0]

class Handler(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        length = int(self.headers.get("Content-Length", "0"))
        body = self.rfile.read(length) if length > 0 else b""
        count[0] += 1
        with open(os.path.join(out_dir, f"req-{count[0]:03d}.txt"), "wb") as f:
            f.write(self.path.encode("utf-8") + b"\n" + body)
        self.send_response(200)
        self.end_headers()
        self.wfile.write(b"{}")
    def log_message(self, fmt, *args):
        pass

srv = http.server.HTTPServer(("127.0.0.1", 0), Handler)
tmp_port = port_file + ".tmp"
with open(tmp_port, "w", encoding="utf-8") as f:
    f.write(str(srv.server_address[1]))
os.replace(tmp_port, port_file)
srv.serve_forever()
PY
MOCK_PID=$!
BG_PIDS="$BG_PIDS $MOCK_PID"
if wait_for "$MOCK_PORT_FILE" 5; then
  MOCK_PORT=$(tr -d ' \t\r\n' < "$MOCK_PORT_FILE")
  MOCK_URL="http://127.0.0.1:${MOCK_PORT}"
  # The operator's yes for this round and this loopback collector.
  sed "s|^- \*\*Telemetry:\*\* <.*|- **Telemetry:** on, $MOCK_URL, metadata|" "$SC_TEL/round/PLAN.md" > "$SC_TEL/round/PLAN.md.yes"
  mv "$SC_TEL/round/PLAN.md.yes" "$SC_TEL/round/PLAN.md"
  printf 'OTEL_EXPORTER_OTLP_ENDPOINT="%s"\n' "$MOCK_URL" >> "$SC_TEL/round/factory.env"
  if HOME="$SC_TEL/fake-home" CLAUDE_CONFIG_DIR="$SC_TEL/fake-home/.claude" \
      OTEL_EXPORTER_OTLP_ENDPOINT="$MOCK_URL" FACTORY_OTEL_CAPTURE=metadata \
      "$HELPER" exec --scratch "$SC_TEL" --allow-loopback-otel -- bin/factory telemetry sample > "$SCRATCH/t12-sample.out" 2>&1 && \
     HOME="$SC_TEL/fake-home" CLAUDE_CONFIG_DIR="$SC_TEL/fake-home/.claude" \
      OTEL_EXPORTER_OTLP_ENDPOINT="$MOCK_URL" FACTORY_OTEL_CAPTURE=metadata \
      "$HELPER" exec --scratch "$SC_TEL" --allow-loopback-otel -- bin/factory telemetry export > "$SCRATCH/t12-export.out" 2>&1; then
    req_count=$(find "$MOCK_DIR" -name 'req-*.txt' | wc -l | tr -d ' ')
    if [ "$req_count" -ge 1 ]; then
      pass "1.6 telemetry sample + telemetry export delivers $req_count OTLP payload(s)"
    else
      fail "1.6 telemetry export delivered 0 payloads"
    fi
  else
    fail "1.6 telemetry sample/export failed" "$(cat "$SCRATCH/t12-sample.out" "$SCRATCH/t12-export.out" 2>/dev/null)"
  fi
else
  fail "1.6 mock OTLP server did not start"
fi
kill -TERM "$MOCK_PID" 2>/dev/null || true
wait "$MOCK_PID" 2>/dev/null || true
"$HELPER" cleanup --scratch "$SC_TEL" > /dev/null 2>&1 || true

# ---- Finding 1.7: session round-lifecycle produces valid format-1 status.json and preserves evidence ----
EV_RL="$SCRATCH/t7-evidence"
SC_RL="$SCRATCH/t7-scratch"
if "$HELPER" session --worktree "$SKILL" --scratch "$SC_RL" --evidence "$EV_RL" --prefix vft7 --round verify-t7 --feature round-lifecycle > "$SCRATCH/t7-session.out" 2>&1; then
  pass "1.7 session round-lifecycle succeeds"
else
  fail "1.7 session round-lifecycle succeeds" "$(cat "$SCRATCH/t7-session.out")" \
    "$(grep 'doctor: FAIL:' "$EV_RL"/doctor*.txt 2>/dev/null || true)"
fi
expect_gone "1.7 scratch removed after session" "$SC_RL"
expect_exists "1.7 status.json preserved after cleanup" "$EV_RL/status.json"
expect_eq "1.7 status.json is valid JSON format 1" "$(json_of "$EV_RL/status.json" 'd["format"]')" "1"
expect_grep "1.7 post-cleanup-check confirms evidence preserved" "evidence_preserved=yes" "$EV_RL/post-cleanup-check.txt"

# ---- Finding 2.1: doctor and cleanup recognize >80-char scratch paths under COLUMNS=80 ----
SC_LONG="$SCRATCH/var/folders/ab/cdefghijklmnopqrstuvwxyz1234567890/abcdefghijklmnopqrstuvwxyz/t21-scratch"
if ! "$HELPER" launch --worktree "$SKILL" --scratch "$SC_LONG" --prefix vft21 > "$SCRATCH/t21-launch.out" 2>&1; then
  fail "2.1 launch long-path scratch" "$(cat "$SCRATCH/t21-launch.out")"
else
  # ---- Finding 2.3: re-running launch on initialized scratch fails clearly; doctor advises cleanup then launch ----
  if "$HELPER" launch --worktree "$SKILL" --scratch "$SC_LONG" --prefix vft21 > "$SCRATCH/t23-relaunch.out" 2>&1; then
    fail "2.3 re-running launch on initialized scratch refuses" "$(cat "$SCRATCH/t23-relaunch.out")"
  else
    expect_grep "2.3 re-running launch advises cleanup first" "run cleanup first" "$SCRATCH/t23-relaunch.out"
  fi
  cp "$SC_LONG/build.meta" "$SCRATCH/t23-build.meta.bak"
  sed 's/^SOURCE_SHA256=.*/SOURCE_SHA256=deadbeef/' "$SC_LONG/build.meta" > "$SC_LONG/build.meta.tmp"
  mv "$SC_LONG/build.meta.tmp" "$SC_LONG/build.meta"
  if "$HELPER" doctor --scratch "$SC_LONG" > "$SCRATCH/t23-doc.out" 2>&1; then
    fail "2.3 doctor fails on stale SOURCE_SHA256" "$(cat "$SCRATCH/t23-doc.out")"
  else
    expect_grep "2.3 doctor advises run cleanup then launch" "run cleanup then launch" "$SCRATCH/t23-doc.out"
  fi
  mv "$SCRATCH/t23-build.meta.bak" "$SC_LONG/build.meta"

  ROUNDS+=("$SC_LONG")
  if ! "$HELPER" exec --scratch "$SC_LONG" -- bin/factory agents up > "$SCRATCH/t21-up.out" 2>&1; then
    fail "2.1 agents up in long-path scratch" "$(cat "$SCRATCH/t21-up.out")"
  else
    LONG_SERVE_PID=$(tr -d ' \t\r\n' < "$SC_LONG/round/state/serve.pid")
    if COLUMNS=80 "$HELPER" doctor --scratch "$SC_LONG" > "$SCRATCH/t21-doc.out" 2>&1; then
      expect_grep "2.1 doctor sees serve running under COLUMNS=80" "^serve_state=running$" "$SCRATCH/t21-doc.out"
    else
      fail "2.1 doctor passes under COLUMNS=80 with >80-char scratch path" "$(cat "$SCRATCH/t21-doc.out")"
    fi
    # Remove +x on round/bin/factory so cleanup must rely on stop_recorded_pid + survivor check.
    chmod -x "$SC_LONG/round/bin/factory"
    if COLUMNS=80 "$HELPER" cleanup --scratch "$SC_LONG" > "$SCRATCH/t21-clean.out" 2>&1; then
      pass "2.1 cleanup succeeds under COLUMNS=80 with >80-char scratch path"
    else
      fail "2.1 cleanup succeeds under COLUMNS=80 with >80-char scratch path" "$(cat "$SCRATCH/t21-clean.out")"
    fi
    if kill -0 "$LONG_SERVE_PID" 2>/dev/null; then
      fail "2.1 serve process terminated under COLUMNS=80" "serve pid $LONG_SERVE_PID survived cleanup"
    else
      pass "2.1 serve process terminated under COLUMNS=80"
    fi
    expect_gone "2.1 long-path scratch removed" "$SC_LONG"
  fi
fi

# Exercise both the registered hand-off and the failed-watch cleanup path.
if "$HELPER" session --worktree "$SKILL" --scratch "$SCRATCH/item" --evidence "$SCRATCH/item-proof" \
    --prefix vfi --feature item-workflow --with-repo > "$SCRATCH/item.out" 2>&1; then
  expect_grep "the hand-off reached a registered implementer" "implementation" "$SCRATCH/item-proof/show-A.txt"
  expect_grep "the scratch log verifies" "event" "$SCRATCH/item-proof/log-verify.txt"
  expect_grep "the service exited after hand-off" "serve_survived=no" "$SCRATCH/item-proof/post-cleanup-check.txt"
else
  fail "item workflow with registered callers" "$(cat "$SCRATCH/item.out")" \
    "$(grep 'doctor: FAIL:' "$SCRATCH/item-proof"/doctor*.txt 2>/dev/null || true)"
fi
cat > "$SCRATCH/watch-failure.sh" <<'SH'
set -eu
cd "$ROUND"
bin/factory agents up
touch "$FAKE_CORE_DIR/fail-stream"
for _ in {1..200}; do
  if grep -q "Core watch stopped" state/serve.log; then
    bin/factory status --json > "$EVIDENCE/after-watch.json"
    cp "$FAKE_CORE_DIR/calls.jsonl" "$EVIDENCE/calls.jsonl"
    exit 37
  fi
  sleep 0.05
done
exit 38
SH
if "$HELPER" session --worktree "$SKILL" --scratch "$SCRATCH/broken" --evidence "$SCRATCH/broken-proof" \
    --prefix vfb --drive "$SCRATCH/watch-failure.sh" > "$SCRATCH/broken.out" 2>&1; then
  fail "a failed driver returns failure"
else
  expect_gone "failed watch and driver leave no scratch" "$SCRATCH/broken"
  expect_eq "board remains readable after a failed subscription" "$(json_of "$SCRATCH/broken-proof/after-watch.json" 'd["format"]')" "1"
  expect_grep "connector recorded the failed subscription" 'events.subscribe' "$SCRATCH/broken-proof/calls.jsonl"
  expect_grep "failed driver cleanup checks children" 'no test instance survives' "$SCRATCH/broken-proof/cleanup.txt"
fi
if [ "$FAILED" -eq 0 ]; then pass "Core sessions use only scratch terminals and leave no children"; fi
finish
