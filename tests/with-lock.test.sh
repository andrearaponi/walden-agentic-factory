#!/usr/bin/env bash
# with-lock.test.sh — bin/with-lock.sh: one holder at a time, the hooks around the command,
# and what happens when a holder stops before its post hook finished.
#
# $SHARED stands for something that exists once on the machine and belongs to the operator:
# it says "operator" when it is as they left it, "branch" when a command overwrote it.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"
new_factory
WITH_LOCK="$F/bin/with-lock.sh"
SHARED="$SCRATCH/shared"
W=""; C=""

# Resource "old": hooks as hooks/README.md showed them at a9a8b3b. What the pre hook saves
# lives in a variable and in a temporary file, so only the shell that ran it can put it back.
cat > "$F/hooks/old.pre.sh" <<EOF
SAVED=\$(mktemp)
cp "$SHARED" "\$SAVED"
EOF
cat > "$F/hooks/old.post.sh" <<EOF
cp "\$SAVED" "$SHARED"
rm -f "\$SAVED"
EOF
# Resource "e2e": hooks that keep what they save in \$LOCK_STATE, so another shell can put it back.
cat > "$F/hooks/e2e.pre.sh" <<EOF
cp "$SHARED" "\$LOCK_STATE/saved"
EOF
cat > "$F/hooks/e2e.post.sh" <<EOF
if [ -f "\$LOCK_STATE/saved" ]; then cp "\$LOCK_STATE/saved" "$SHARED"; fi
EOF
# Resource "pf": a post hook that fails. Resource "plain": no hooks.
echo "false" > "$F/hooks/pf.post.sh"

# hold <resource> [what the command does before it waits]: a holder whose command
# overwrites the shared state and then waits. W is the wrapper, C its command.
hold() {
  local work=${2:-"echo branch > '$SHARED'"}
  echo operator > "$SHARED"; rm -f "$SCRATCH/started"
  "$WITH_LOCK" "$1" --poll 1 -- sh -c "$work; touch '$SCRATCH/started'; exec sleep 60" 2>> "$SCRATCH/holder.err" &
  W=$!; BG_PIDS="$BG_PIDS $W"
  if ! wait_for "$SCRATCH/started"; then fail "a holder of $1 starts" "$(cat "$SCRATCH/holder.err")"; finish; fi
  C=$(pgrep -P "$W" | head -n 1); BG_PIDS="$BG_PIDS $C"
}
# stop <signal>: the signal to the wrapper and to its command, as when a pane is closed
# or a process group is killed.
stop() { kill "-$1" "$C" "$W" 2> /dev/null; wait "$W" 2> /dev/null; }
# dead_pid: the number of a process that has ended.
dead_pid() { sh -c 'exit 0' & wait "$!" 2> /dev/null; echo "$!"; }
lines() { if [ -f "$1" ]; then wc -l < "$1" | tr -d ' '; else echo 0; fi; }

# --- The frame of the checks of R13 and R15 (script-event-hooks) -------------------------
# `bash tests/with-lock.test.sh R13.AC1 R15.AC2` runs only those criteria, and skips the checks
# of before. A criterion is one function, r13_ac<n> or r15_ac<n>. While it runs, CRIT names it,
# and the name of each check ends with the marker `(script-event-hooks <criterion>)`; the
# function ends with `ok    criterion holds (...)` only when a check ran and none failed.
CRITERIA="R13.AC1 R13.AC2 R13.AC3 R13.AC4 R13.AC5 R13.AC6 R13.AC7 R13.AC8 R13.AC9 R13.AC10 R13.AC11 R13.AC12 R13.AC13 R13.AC14 R13.AC15 R13.AC16"
CRITERIA="$CRITERIA R15.AC1 R15.AC2 R15.AC3 R15.AC4 R15.AC5 R15.AC6 R15.AC7"
CRIT=""; CRIT_P0=0; CRIT_F0=0
pass() { PASSED=$((PASSED + 1)); printf 'ok    %s%s\n' "$1" "${CRIT:+ (script-event-hooks $CRIT)}"; }
fail() {
  FAILED=$((FAILED + 1)); printf 'FAIL  %s%s\n' "$1" "${CRIT:+ (script-event-hooks $CRIT)}"; shift
  local detail
  for detail in "$@"; do
    if [ -n "$detail" ]; then printf '%s\n' "$detail" | sed 's/^/        /'; fi
  done
}
# The folder of a criterion is $SCRATCH/r<n> for R13 and $SCRATCH/q<n> for R15.
begin_crit() {
  CRIT=$1; CRIT_P0=$PASSED; CRIT_F0=$FAILED
  case "$1" in
    R15.*) mkdir -p "$SCRATCH/q${1#R15.AC}" ;;
    *) mkdir -p "$SCRATCH/r${1#R13.AC}" ;;
  esac
}
end_crit() {
  local id=$CRIT
  CRIT=""
  if [ "$PASSED" -gt "$CRIT_P0" ] && [ "$FAILED" -eq "$CRIT_F0" ]; then pass "criterion holds (script-event-hooks $id)"
  else fail "criterion holds (script-event-hooks $id)"; fi
}
# clock: the time in seconds, with decimals. Bash 3.2 has no clock finer than a second.
clock() { python3 -B -c 'import time; print(time.time())'; }
# between <t0> <t1> <low> <high>: true when low <= t1 - t0 < high.
between() { python3 -B -c 'import sys; a, b, lo, hi = map(float, sys.argv[1:]); sys.exit(0 if lo <= b - a < hi else 1)' "$@"; }
# start_bg <out file> <err file> <command...>: starts the command in the background, in a
# process group of its own (job control on for that one line), with its output in the two files
# and its input from /dev/null. Its pid, which is also its group, is BGPID.
start_bg() {
  local out=$1 err=$2
  shift 2
  set -m
  "$@" < /dev/null > "$out" 2> "$err" &
  BGPID=$!
  set +m
  BG_PIDS="$BG_PIDS $BGPID"
}
# await_end <pid> <seconds>: waits for a process started by start_bg and returns its status.
# After the seconds it sends SIGKILL to its whole group, waits for it, and returns 124: a call
# that does not end in time fails its check in seconds, and what it started goes with it.
await_end() {
  local pid=$1 max=$(($2 * 10)) n=0
  while kill -0 "$pid" 2> /dev/null; do
    n=$((n + 1))
    if [ "$n" -gt "$max" ]; then
      kill -KILL -- "-$pid" 2> /dev/null
      { wait "$pid"; } 2> /dev/null
      return 124
    fi
    sleep 0.1
  done
  { wait "$pid"; } 2> /dev/null
}
# within <seconds> <out file> <err file> <command...>: start_bg, then await_end.
within() {
  local limit=$1
  shift
  start_bg "$@"
  await_end "$BGPID" "$limit"
}

# --- R13.AC1 to R13.AC3: the wait gives up within one second of --timeout ----------------
r13_ac1() {
  begin_crit R13.AC1
  local d="$SCRATCH/r1" t0 rc port
  hold r1
  port=$(python3 -B -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])')
  # Telemetry disabled, then enabled with an endpoint where nothing listens: the wait sleeps on
  # another path when telemetry is enabled.
  t0=$(clock)
  within 10 "$d/off.out" "$d/off.err" "$WITH_LOCK" r1 --timeout 1 -- true
  rc=$?
  expect_eq "telemetry disabled: exits 75" "$rc" "75"
  if between "$t0" "$(clock)" 1 2; then pass "telemetry disabled: gives up after at least 1 and under 2 seconds"
  else fail "telemetry disabled: gives up after at least 1 and under 2 seconds" "started at $t0, ended at $(clock)"; fi
  t0=$(clock)
  within 10 "$d/on.out" "$d/on.err" env OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:$port" "$WITH_LOCK" r1 --timeout 1 -- true
  rc=$?
  expect_eq "telemetry enabled: exits 75" "$rc" "75"
  if between "$t0" "$(clock)" 1 2; then pass "telemetry enabled: gives up after at least 1 and under 2 seconds"
  else fail "telemetry enabled: gives up after at least 1 and under 2 seconds" "started at $t0, ended at $(clock)"; fi
  # A --poll of more than 9 digits is read as 999999999 seconds, not as a wrapped number: the
  # limit is still kept (round 1, finding 1.4).
  t0=$(clock)
  within 10 "$d/big.out" "$d/big.err" "$WITH_LOCK" r1 --timeout 1 --poll 9223372036854775808 -- true
  expect_eq "--poll 9223372036854775808: exits 75" "$?" "75"
  if between "$t0" "$(clock)" 1 2; then pass "--poll 9223372036854775808: gives up after at least 1 and under 2 seconds"
  else fail "--poll 9223372036854775808: gives up after at least 1 and under 2 seconds" "started at $t0, ended at $(clock)"; fi
  stop TERM
  end_crit
}
r13_ac2() {
  begin_crit R13.AC2
  local d="$SCRATCH/r2" holder
  # A holder that keeps r2 for 3 seconds, then releases it.
  "$WITH_LOCK" r2 -- sh -c "touch '$d/started'; sleep 3" > "$d/holder.out" 2> "$d/holder.err" &
  holder=$!; BG_PIDS="$BG_PIDS $holder"
  if ! wait_for "$d/started"; then fail "a holder of r2 starts" "$(cat "$d/holder.err")"; end_crit; return; fi
  within 10 "$d/call.out" "$d/call.err" "$WITH_LOCK" r2 --timeout 1 --poll 30 -- touch "$d/marker"
  expect_eq "--timeout 1 behind --poll 30: exits 75" "$?" "75"
  wait "$holder" 2> /dev/null
  expect_gone "and the command did not run" "$d/marker"
  end_crit
}
r13_ac3() {
  begin_crit R13.AC3
  local d="$SCRATCH/r3" holder n=0
  # A holder that ends when the test creates `go`. The call waits for it, with room to spare.
  "$WITH_LOCK" r3 -- sh -c "touch '$d/started'; while [ ! -e '$d/go' ]; do sleep 0.1; done" > "$d/holder.out" 2> "$d/holder.err" &
  holder=$!; BG_PIDS="$BG_PIDS $holder"
  if ! wait_for "$d/started"; then fail "a holder of r3 starts" "$(cat "$d/holder.err")"; end_crit; return; fi
  start_bg "$d/call.out" "$d/call.err" "$WITH_LOCK" r3 --timeout 3 --poll 1 -- touch "$d/marker"
  while ! grep -q 'waiting' "$d/call.err" 2> /dev/null && [ "$n" -lt 100 ]; do n=$((n + 1)); sleep 0.1; done
  : > "$d/go"
  await_end "$BGPID" 15
  expect_eq "--timeout 3 --poll 1 behind a holder that ends: exits 0" "$?" "0"
  expect_exists "and the command ran" "$d/marker"
  wait "$holder" 2> /dev/null
  end_crit
}

# --- R13.AC4, R13.AC5: the limits are whole seconds ---------------------------------------
# refused_calls <resource>: a holder keeps the resource; six calls whose value is not whole
# seconds (or is a --poll under 1), each through `within 5`. Call <n> leaves its files in
# $SCRATCH/<resource>: <n>.rc, <n>.err, <n>.time (the clock before and after), <n>.marker.
REFUSED="--timeout|nope --timeout|1.5 --timeout| --poll|0.5 --poll|0 --poll|-1"
refused_calls() {
  local res=$1 d="$SCRATCH/$1" n=0 call opt val t0 rc
  mkdir -p "$d"
  hold "$res"
  cat "$LOCKS/$res.lock/owner" > "$d/owner.before"
  for call in $REFUSED; do
    n=$((n + 1)); opt=${call%%|*}; val=${call#*|}
    t0=$(clock)
    within 5 "$d/$n.out" "$d/$n.err" "$WITH_LOCK" "$res" "$opt" "$val" -- touch "$d/$n.marker"
    rc=$?
    echo "$rc" > "$d/$n.rc"
    echo "$t0 $(clock)" > "$d/$n.time"
  done
}
r13_ac4() {
  begin_crit R13.AC4
  local d="$SCRATCH/r4" n=0 call opt val
  refused_calls r4
  for call in $REFUSED; do
    n=$((n + 1)); opt=${call%%|*}; val=${call#*|}
    expect_eq "$opt '$val' exits 2" "$(cat "$d/$n.rc")" "2"
    # shellcheck disable=SC2046
    if between $(cat "$d/$n.time") 0 1; then pass "$opt '$val' ends in under a second"
    else fail "$opt '$val' ends in under a second" "clock before and after: $(cat "$d/$n.time")"; fi
    expect_gone "$opt '$val' does not run its command" "$d/$n.marker"
    expect_eq "$opt '$val' leaves the lock of the holder alone" "$(cat "$LOCKS/r4.lock/owner" 2> /dev/null)" "$(cat "$d/owner.before")"
  done
  # The same call with a whole number, behind a holder that ends 2 seconds after it starts:
  # leading zeros are not octal in the arithmetic of the wait, and the call must wait for the
  # holder, not run beside it (round 1, finding 1.3).
  stop TERM
  "$WITH_LOCK" r4 -- sh -c "touch '$d/held' '$d/started'; sleep 2; rm -f '$d/held'" > "$d/holder.out" 2> "$d/holder.err" &
  local holder=$!
  BG_PIDS="$BG_PIDS $holder"
  if ! wait_for "$d/started"; then fail "a holder of r4 starts" "$(cat "$d/holder.err")"; end_crit; return; fi
  within 15 "$d/c.out" "$d/c.err" "$WITH_LOCK" r4 --timeout 08 --poll 1 -- sh -c "[ -e '$d/held' ] && touch '$d/overlap'; touch '$d/c.marker'"
  expect_eq "--timeout 08 --poll 1 behind a holder: exits 0" "$?" "0"
  expect_exists "and runs its command" "$d/c.marker"
  expect_gone "and only once the holder has ended" "$d/overlap"
  wait "$holder" 2> /dev/null
  end_crit
}
r13_ac5() {
  begin_crit R13.AC5
  local d="$SCRATCH/r5" n=0 call opt val
  refused_calls r5
  stop TERM
  for call in $REFUSED; do
    n=$((n + 1)); opt=${call%%|*}; val=${call#*|}
    expect_eq "$opt '$val' prints one line" "$(grep -c '' "$d/$n.err")" "1"
    expect_grep "$opt '$val': the line starts with with-lock: and names the option" "^with-lock: .*$opt" "$d/$n.err"
  done
  end_crit
}

# --- R13.AC6 to R13.AC11: the command has a process group of its own ---------------------
# The processes of a command are seen through the pid that its child writes to a file.
# child_of <pid file>: CHILD is that pid, and the run's cleanup ends it if a check fails.
child_of() { CHILD=$(cat "$1" 2> /dev/null); BG_PIDS="$BG_PIDS $CHILD"; }
# child_gone <name>: CHILD has ended.
child_gone() {
  if [ -n "$CHILD" ] && ! kill -0 "$CHILD" 2> /dev/null; then pass "$1"; else fail "$1" "pid: ${CHILD:-none}"; fi
}
# post_hook <resource> <pid file> <out file>: a post hook that writes `running` or `gone`, for
# the process of the pid file, at the moment it runs.
post_hook() {
  cat > "$F/hooks/$1.post.sh" <<EOF
if kill -0 "\$(cat '$2')" 2> /dev/null; then echo running > '$3'; else echo gone > '$3'; fi
EOF
}
r13_ac6() {
  begin_crit R13.AC6
  local d="$SCRATCH/r6" t0 rc
  t0=$(clock)
  within 10 "$d/out" "$d/err" "$WITH_LOCK" r6 --run-timeout 1 -- sh -c "sleep 300 & echo \$! > '$d/pid'; wait"
  rc=$?
  expect_eq "--run-timeout 1: exits 124" "$rc" "124"
  if between "$t0" "$(clock)" 0 6; then pass "the call ends in under 6 seconds"
  else fail "the call ends in under 6 seconds" "started at $t0, ended at $(clock)"; fi
  child_of "$d/pid"
  child_gone "the child of the command has ended"
  # A command that stops itself gets SIGCONT with SIGTERM, so it ends at once and not after the
  # grace of 5 seconds and a SIGKILL (round 1, finding 1.5).
  rm -f "$d/pid"
  t0=$(clock)
  within 10 "$d/out2" "$d/err2" "$WITH_LOCK" r6 --run-timeout 1 -- sh -c "echo \$\$ > '$d/pid'; kill -STOP \$\$"
  rc=$?
  expect_eq "a command that stops itself: exits 124" "$rc" "124"
  if between "$t0" "$(clock)" 0 4; then pass "a command that stops itself: the call ends in under 4 seconds"
  else fail "a command that stops itself: the call ends in under 4 seconds" "started at $t0, ended at $(clock)"; fi
  child_of "$d/pid"
  child_gone "a command that stops itself: it has ended"
  end_crit
}
r13_ac7() {
  begin_crit R13.AC7
  local d="$SCRATCH/r7"
  post_hook r7 "$d/pid" "$d/post"
  within 10 "$d/out" "$d/err" "$WITH_LOCK" r7 --run-timeout 1 -- sh -c "sleep 300 & echo \$! > '$d/pid'; wait"
  expect_eq "--run-timeout 1: exits 124" "$?" "124"
  expect_eq "the post hook ran after the child ended" "$(cat "$d/post" 2> /dev/null)" "gone"
  child_of "$d/pid"
  child_gone "the child of the command has ended"
  # A leader that dies of SIGTERM and a child that ignores it, with no signal to the call: the
  # call waits for the timer, which ends the group, before the post hook runs (round 1, 1.2).
  rm -f "$d/pid" "$d/post"
  within 15 "$d/out2" "$d/err2" "$WITH_LOCK" r7 --run-timeout 1 -- sh -c "sh -c 'trap \"\" TERM; exec sleep 300' & echo \$! > '$d/pid'; wait"
  expect_eq "a child that ignores SIGTERM: exits 124" "$?" "124"
  expect_eq "a child that ignores SIGTERM: the post hook ran after the child ended" "$(cat "$d/post" 2> /dev/null)" "gone"
  child_of "$d/pid"
  child_gone "a child that ignores SIGTERM: the child of the command has ended"
  end_crit
}
r13_ac8() {
  begin_crit R13.AC8
  local d="$SCRATCH/r8" t0 rc
  # A command and a child that ignore SIGTERM: the group gets SIGKILL after the grace of 5 seconds.
  t0=$(clock)
  within 15 "$d/out" "$d/err" "$WITH_LOCK" r8 --run-timeout 1 -- sh -c "trap '' TERM; sleep 30 & echo \$! > '$d/pid'; wait"
  rc=$?
  expect_eq "a command that ignores SIGTERM: exits 124" "$rc" "124"
  if between "$t0" "$(clock)" 0 10; then pass "the call ends in under 10 seconds"
  else fail "the call ends in under 10 seconds" "started at $t0, ended at $(clock)"; fi
  child_of "$d/pid"
  child_gone "the child of the command has ended"
  end_crit
}
# Each call of r9 runs in the background and must end within 15 seconds of its signal.
r13_ac9() {
  begin_crit R13.AC9
  local d="$SCRATCH/r9" rc sig
  post_hook r9 "$d/pid" "$d/post"
  # The signals of a pane being closed, while the command runs.
  for sig in TERM:143 HUP:129; do
    rm -f "$d/pid" "$d/post"
    start_bg "$d/out" "$d/err" "$WITH_LOCK" r9 --run-timeout 60 -- sh -c "sleep 300 & echo \$! > '$d/pid'; wait"
    if ! wait_for "$d/pid"; then fail "SIG${sig%%:*}: the command starts" "$(cat "$d/err")"; fi
    kill "-${sig%%:*}" "$BGPID" 2> /dev/null
    await_end "$BGPID" 15
    rc=$?
    expect_eq "SIG${sig%%:*}: exits ${sig##*:}" "$rc" "${sig##*:}"
    expect_eq "SIG${sig%%:*}: the post hook ran after the child ended" "$(cat "$d/post" 2> /dev/null)" "gone"
    child_of "$d/pid"
    child_gone "SIG${sig%%:*}: the child of the command has ended"
  done
  # The window between the limit and the end of the group: the leader dies of SIGTERM, its child
  # ignores it, and the signal reaches the call once the timer has written timed-out.
  rm -f "$d/pid" "$d/post"
  start_bg "$d/out" "$d/err" "$WITH_LOCK" r9 --run-timeout 1 -- sh -c "sh -c 'trap \"\" TERM; exec sleep 300' & echo \$! > '$d/pid'; wait"
  if ! wait_for "$LOCKS/r9.lock/timed-out" 15; then fail "the limit is reached" "$(cat "$d/err")"; fi
  kill -TERM "$BGPID" 2> /dev/null
  await_end "$BGPID" 15
  rc=$?
  expect_eq "SIGTERM after the limit: exits 143" "$rc" "143"
  expect_eq "SIGTERM after the limit: the post hook ran after the child ended" "$(cat "$d/post" 2> /dev/null)" "gone"
  child_of "$d/pid"
  child_gone "SIGTERM after the limit: the child of the command has ended"
  end_crit
}
r13_ac10() {
  begin_crit R13.AC10
  local d="$SCRATCH/r10"
  within 15 "$d/out" "$d/err" "$WITH_LOCK" r10 --run-timeout 10 -- sh -c 'exit 7'
  expect_eq "a command that ends before the limit keeps its status 7" "$?" "7"
  within 15 "$d/out" "$d/err" "$WITH_LOCK" r10 --run-timeout 10 -- true
  expect_eq "and 0" "$?" "0"
  end_crit
}
r13_ac11() {
  begin_crit R13.AC11
  local d="$SCRATCH/r11"
  cat > "$d/call.sh" <<'EOF'
#!/bin/sh
printf 'line\n' | "$1" r11 --run-timeout 10 -- sh -c 'read -r x; echo "[$x]"'
EOF
  within 15 "$d/out" "$d/err" sh "$d/call.sh" "$WITH_LOCK"
  expect_eq "the command's input is empty, as without --run-timeout" "$(cat "$d/out")" "[]"
  end_crit
}

# --- R13.AC12 to R13.AC16: the lock keeps the group of a holder that is gone --------------
# orphan <resource>: a call with --run-timeout whose command starts a child (it writes its pid
# and sleeps 300 seconds) and ends itself 2 seconds later, ended by SIGKILL to its own process
# group once the pid file holds the pid. The call and its timer are gone, the child runs. The
# pid of the child is ORPHAN, and the run's cleanup ends it if a check fails.
ORPHAN=""
orphan() {
  local res=$1 d="$SCRATCH/$1" call n=0
  mkdir -p "$d"; rm -f "$d/pid"
  start_bg "$d/orphan.out" "$d/orphan.err" "$WITH_LOCK" "$res" --run-timeout 60 -- sh -c "sleep 300 & echo \$! > '$d/pid'; sleep 2"
  call=$BGPID
  if ! wait_for "$d/pid"; then fail "the command of $res starts" "$(cat "$d/orphan.err")"; fi
  while [ ! -s "$d/pid" ] && [ "$n" -lt 100 ]; do n=$((n + 1)); sleep 0.05; done
  kill -KILL -- "-$call" 2> /dev/null
  { wait "$call"; } 2> /dev/null
  child_of "$d/pid"
  ORPHAN=$CHILD
}
# child_runs <name>: ORPHAN still runs.
child_runs() {
  if [ -n "$ORPHAN" ] && kill -0 "$ORPHAN" 2> /dev/null; then pass "$1"; else fail "$1" "pid: ${ORPHAN:-none}"; fi
}
# end_child <pid>: ends a child of an orphan and waits until it is gone.
end_child() {
  local n=0
  kill -KILL "$1" 2> /dev/null
  while kill -0 "$1" 2> /dev/null && [ "$n" -lt 100 ]; do n=$((n + 1)); sleep 0.05; done
}
r13_ac12() {
  begin_crit R13.AC12
  local d="$SCRATCH/r12"
  orphan r12
  # The command's first process ends after 2 seconds, inside the 4 seconds of the call.
  within 10 "$d/out" "$d/err" "$WITH_LOCK" r12 --timeout 4 --poll 1 -- touch "$d/marker"
  expect_eq "a call behind the group of a holder that is gone: exits 75" "$?" "75"
  expect_gone "and its command did not run" "$d/marker"
  child_runs "and the child of the first command still runs"
  end_child "$ORPHAN"
  end_crit
}
r13_ac13() {
  begin_crit R13.AC13
  local d="$SCRATCH/r13" first second
  echo 'true' > "$F/hooks/r13.post.sh"
  orphan r13; first=$ORPHAN
  orphan r17; second=$ORPHAN
  within 10 "$d/out" "$d/err" "$WITH_LOCK" r13 --timeout 4 --poll 1 -- touch "$d/marker"
  expect_eq "a resource with a post hook, while the child runs: exits 75" "$?" "75"
  expect_gone "and it is not marked dirty" "$LOCKS/r13.dirty"
  end_child "$first"; end_child "$second"
  within 10 "$d/out17" "$d/err17" "$WITH_LOCK" r17 --timeout 4 --poll 1 -- touch "$d/marker17"
  expect_eq "no hooks, once the child has ended: exits 0" "$?" "0"
  expect_exists "and its command ran" "$d/marker17"
  within 10 "$d/out13" "$d/err13" "$WITH_LOCK" r13 --timeout 4 --poll 1 -- touch "$d/marker13"
  expect_eq "a post hook owed, once the child has ended: exits 76" "$?" "76"
  expect_exists "and the resource is marked dirty" "$LOCKS/r13.dirty"
  end_crit
}
r13_ac14() {
  begin_crit R13.AC14
  local d="$SCRATCH/r14" g
  orphan r14
  g=$(ps -o pgid= -p "$ORPHAN" | tr -d ' ')
  within 10 "$d/out" "$d/err" "$WITH_LOCK" r14 --timeout 4 --poll 1 -- touch "$d/marker"
  expect_grep "the waiting call names the process group of the child" "^with-lock: .*process group $g( |:|;|,|\$)" "$d/err"
  end_child "$ORPHAN"
  end_crit
}
r13_ac15() {
  begin_crit R13.AC15
  local d="$SCRATCH/r15" owner
  orphan r15
  owner=$(cat "$LOCKS/r15.lock/owner" 2> /dev/null)
  within 10 "$d/out" "$d/err" "$WITH_LOCK" r15 --clear
  expect_eq "--clear while the child runs: exits 1" "$?" "1"
  expect_eq "and the lock keeps its owner" "$(cat "$LOCKS/r15.lock/owner" 2> /dev/null)" "$owner"
  expect_exists "which is not empty" "$LOCKS/r15.lock/owner"
  end_child "$ORPHAN"
  end_crit
}
r13_ac16() {
  begin_crit R13.AC16
  local d="$SCRATCH/r16"
  # --recover refuses a hook that saved nothing in LOCK_STATE, so the pre hook saves a file.
  echo "echo saved > \"\$LOCK_STATE/saved\"" > "$F/hooks/r16.pre.sh"
  echo "[ -e '$d/allow' ]" > "$F/hooks/r16.post.sh"
  within 15 "$d/out" "$d/err" "$WITH_LOCK" r16 --run-timeout 60 -- sh -c "sleep 300 & echo \$! > '$d/pid'"
  child_of "$d/pid"
  ORPHAN=$CHILD
  expect_exists "a post hook that fails: the resource is dirty" "$LOCKS/r16.dirty"
  child_runs "and the child that the command left runs"
  : > "$d/allow"
  within 15 "$d/rout" "$d/rerr" "$WITH_LOCK" r16 --recover
  expect_eq "--recover while the child runs: exits 0" "$?" "0"
  expect_gone "and the resource is no longer dirty" "$LOCKS/r16.dirty"
  child_runs "and the child still runs"
  end_child "$ORPHAN"
  end_crit
}

# --- R15: a busy lock goes to the call that has waited longest ----------------------------
# Each criterion has its folder $SCRATCH/q<n> and resources of its own. Every file a check
# names is in that folder, and a command gets it by its absolute path. The test starts a call
# once the one before says that it waits, so the order in which the waits begin is the test's.
#
# gate <resource>: a holder, GATE, whose command creates `started` and ends once the test creates
# `go` (or the folder is gone). Returns once `started` exists.
GATE=""
gate() {
  local d="$SCRATCH/q${CRIT#R15.AC}"
  rm -f "$d/started" "$d/go"
  # shellcheck disable=SC2016  # expanded by the shell of the command
  start_bg "$d/gate.out" "$d/gate.err" "$WITH_LOCK" "$1" -- \
    sh -c 'touch "$1"; while [ ! -e "$2" ] && [ -d "$3" ]; do sleep 0.1; done' sh "$d/started" "$d/go" "$d"
  GATE=$BGPID
  if ! wait_for "$d/started"; then fail "a holder of $1 starts" "$(cat "$d/gate.err")"; return 1; fi
}
# waits <err file> [text]: returns once the file has a line with the text, `waiting` by default.
waits() {
  local n=0
  while ! grep -q -e "${2:-waiting}" "$1" 2> /dev/null; do
    n=$((n + 1))
    if [ "$n" -gt 100 ]; then fail "a line with '${2:-waiting}' within 10 seconds" "$(cat "$1" 2> /dev/null)"; return 1; fi
    sleep 0.1
  done
}
# tries_again <err file>: returns once the call has printed two more waiting lines, so that one
# of its tries began after this moment.
tries_again() {
  local n=0 want
  want=$(($(grep -c 'waiting' "$1") + 2))
  while [ "$(grep -c 'waiting' "$1")" -lt "$want" ]; do
    n=$((n + 1))
    if [ "$n" -gt 100 ]; then fail "two more tries within 10 seconds" "$(cat "$1")"; return 1; fi
    sleep 0.1
  done
}
# "${APPEND[@]}" <file> <word>: a command that appends the word to the file, as one line.
# shellcheck disable=SC2016  # expanded by the shell of the command
APPEND=(sh -c 'echo "$2" >> "$1"' sh)
# ends <name> <pid> <status>: the call ends within 20 seconds, with that status.
ends() {
  await_end "$2" 20
  expect_eq "$1 exits $3" "$?" "$3"
}
# queue_empty <resource>: no call waits, so its queue folder holds no file, and the lock folder
# no own file of a call.
queue_empty() {
  expect_eq "the queue of $1 is empty" \
    "$(find "$LOCKS/$1.queue" -mindepth 1 2> /dev/null; find "$LOCKS" -maxdepth 1 -name ".$1.queue.*")" ""
}

r15_ac1() {
  begin_crit R15.AC1
  local d="$SCRATCH/q1" call name pids=""
  gate q1 || { end_crit; return; }
  # The earlier the call, the longer its poll: without a queue, the first call tries last.
  for call in W1:5 W2:2 W3:1; do
    name=${call%:*}
    if [ -n "$pids" ]; then sleep 1; fi
    start_bg "$d/$name.out" "$d/$name.err" "$WITH_LOCK" q1 --poll "${call#*:}" -- \
      sh -c "echo $name >> \"\$1\"; sleep 1" sh "$d/order"
    pids="$pids $name:$BGPID"
    waits "$d/$name.err"
  done
  : > "$d/go"
  for call in $pids; do ends "${call%:*}" "${call#*:}" 0; done
  ends "the holder" "$GATE" 0
  expect_eq "the calls get the lock in the order in which they began to wait" "$(cat "$d/order")" "W1
W2
W3"
  queue_empty q1
  end_crit
}
r15_ac2() {
  begin_crit R15.AC2
  local d="$SCRATCH/q2" chain waiter
  # A call that releases the lock and asks for it again at once.
  cat > "$d/chain.sh" <<'EOF'
#!/bin/sh
"$1" q2 --poll 1 -- sh -c 'touch "$1"; sleep 3; echo chain >> "$2"' sh "$2" "$3" || exit
"$1" q2 --poll 1 -- sh -c 'echo chain >> "$1"' sh "$3"
EOF
  start_bg "$d/chain.out" "$d/chain.err" sh "$d/chain.sh" "$WITH_LOCK" "$d/started" "$d/order"
  chain=$BGPID
  if ! wait_for "$d/started"; then fail "the first call of the chain starts" "$(cat "$d/chain.err")"; end_crit; return; fi
  sleep 1
  start_bg "$d/waiter.out" "$d/waiter.err" "$WITH_LOCK" q2 --poll 2 -- "${APPEND[@]}" "$d/order" waiter
  waiter=$BGPID
  ends "the chain" "$chain" 0
  ends "the waiting call" "$waiter" 0
  expect_eq "the call that asks again goes behind the one that waits" "$(cat "$d/order")" "chain
waiter
chain"
  queue_empty q2
  # A turn that has left is not given again while later calls wait: W4, which asks while the
  # command of W1 runs, goes behind W2 and W3, not into the place that W1 left.
  local call name pids=""
  gate q2b || { end_crit; return; }
  # shellcheck disable=SC2016  # expanded by the shell of the command
  start_bg "$d/W1.out" "$d/W1.err" "$WITH_LOCK" q2b --poll 1 -- \
    sh -c 'echo W1 >> "$1"; while [ ! -e "$2" ] && [ -d "$3" ]; do sleep 0.1; done' sh "$d/order.b" "$d/go.b" "$d"
  pids="W1:$BGPID"
  waits "$d/W1.err"
  for name in W2 W3; do
    start_bg "$d/$name.out" "$d/$name.err" "$WITH_LOCK" q2b --poll 1 -- "${APPEND[@]}" "$d/order.b" "$name"
    pids="$pids $name:$BGPID"
    waits "$d/$name.err"
  done
  : > "$d/go"
  if ! wait_for "$d/order.b"; then fail "the command of W1 starts" "$(cat "$d/W1.err")"; fi
  start_bg "$d/W4.out" "$d/W4.err" "$WITH_LOCK" q2b --poll 1 -- "${APPEND[@]}" "$d/order.b" W4
  pids="$pids W4:$BGPID"
  waits "$d/W4.err"
  : > "$d/go.b"
  for call in $pids; do ends "${call%:*}" "${call#*:}" 0; done
  ends "the holder of q2b" "$GATE" 0
  expect_eq "a call that asks after a turn has left goes behind the calls that wait" "$(cat "$d/order.b")" "W1
W2
W3
W4"
  queue_empty q2b
  end_crit
}
# "${STAMP[@]}" <file>: a command that writes the test's clock to the file.
STAMP=(python3 -B -c 'import sys, time; open(sys.argv[1], "w").write("%r\n" % time.time())')
# gone_ahead <resource>: behind a holder, call A, then B with --timeout 2, then C, each once the
# one before waits. A is killed and B gives up; then the holder ends. B_RC and C_RC are the
# statuses, T_GO the clock before the holder is told to end, and C writes the time its command
# started to <resource>.stamp. A's command appends to <resource>.order.
B_RC=""; C_RC=""; T_GO=""
gone_ahead() {
  local res=$1 d="$SCRATCH/q${CRIT#R15.AC}" a b c
  gate "$res" || return 1
  start_bg "$d/$res.A.out" "$d/$res.A.err" "$WITH_LOCK" "$res" --poll 1 -- "${APPEND[@]}" "$d/$res.order" A
  a=$BGPID; waits "$d/$res.A.err"
  start_bg "$d/$res.B.out" "$d/$res.B.err" "$WITH_LOCK" "$res" --timeout 2 --poll 1 -- true
  b=$BGPID; waits "$d/$res.B.err"
  start_bg "$d/$res.C.out" "$d/$res.C.err" "$WITH_LOCK" "$res" --poll 1 -- "${STAMP[@]}" "$d/$res.stamp"
  c=$BGPID; waits "$d/$res.C.err"
  kill -KILL -- "-$a" 2> /dev/null
  await_end "$a" 20
  await_end "$b" 20; B_RC=$?
  T_GO=$(clock)
  : > "$d/go"
  await_end "$c" 20; C_RC=$?
  ends "the holder of $res" "$GATE" 0
  queue_empty "$res"
}
r15_ac3() {
  begin_crit R15.AC3
  local d="$SCRATCH/q3" port
  if gone_ahead q3; then
    expect_eq "B gives up: exits 75" "$B_RC" "75"
    # The pattern that scripts/telemetry_commands.py reads for lock_busy.
    expect_grep "and its line says that the lock is still held" '^with-lock: q3 is still held after [0-9]+s' "$d/q3.B.err"
    expect_eq "C, behind a killed call and one that gave up, exits 0" "$C_RC" "0"
    expect_exists "and its command ran" "$d/q3.stamp"
    expect_eq "the command of the killed call did not run" "$(cat "$d/q3.order" 2> /dev/null)" ""
  fi
  # A call that ends by itself removes its files. Each waits alone, so no call behind it can
  # remove them: it gives up without telemetry and with it, and it is signalled with it.
  port=$(python3 -B -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])')
  gate q3b || { end_crit; return; }
  within 10 "$d/off.out" "$d/off.err" "$WITH_LOCK" q3b --timeout 1 --poll 1 -- true
  expect_eq "telemetry disabled, gives up: exits 75" "$?" "75"
  queue_empty q3b
  within 10 "$d/on.out" "$d/on.err" env OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:$port" "$WITH_LOCK" q3b --timeout 1 --poll 1 -- true
  expect_eq "telemetry enabled, gives up: exits 75" "$?" "75"
  queue_empty q3b
  start_bg "$d/term.out" "$d/term.err" env OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:$port" "$WITH_LOCK" q3b --poll 1 -- true
  waits "$d/term.err"
  kill -TERM "$BGPID" 2> /dev/null
  ends "telemetry enabled, SIGTERM while it waits: the call" "$BGPID" 143
  queue_empty q3b
  : > "$d/go"
  ends "the holder of q3b" "$GATE" 0
  end_crit
}
r15_ac4() {
  begin_crit R15.AC4
  local d="$SCRATCH/q4" t0
  gate q4 || { end_crit; return; }
  start_bg "$d/call.out" "$d/call.err" "$WITH_LOCK" q4 --poll 1 -- "${STAMP[@]}" "$d/stamp"
  waits "$d/call.err"
  t0=$(clock)
  : > "$d/go"
  ends "a call that waits alone" "$BGPID" 0
  if between "$t0" "$(cat "$d/stamp" 2> /dev/null)" 0 2; then pass "its command starts under 2 seconds after the holder ended"
  else fail "its command starts under 2 seconds after the holder ended" "told to end at $t0, started at $(cat "$d/stamp" 2> /dev/null)"; fi
  ends "the holder of q4" "$GATE" 0
  queue_empty q4
  if gone_ahead q4b; then
    expect_eq "C, behind two calls that are gone, exits 0" "$C_RC" "0"
    if between "$T_GO" "$(cat "$d/q4b.stamp" 2> /dev/null)" 0 2; then pass "and its command starts under 2 seconds after the holder ended"
    else fail "and its command starts under 2 seconds after the holder ended" "told to end at $T_GO, started at $(cat "$d/q4b.stamp" 2> /dev/null)"; fi
  fi
  end_crit
}
r15_ac5() {
  begin_crit R15.AC5
  local d="$SCRATCH/q5" a b t0 t1 rc
  gate q5 || { end_crit; return; }
  start_bg "$d/A.out" "$d/A.err" "$WITH_LOCK" q5 --poll 1 -- true
  a=$BGPID; waits "$d/A.err"
  start_bg "$d/B.out" "$d/B.err" "$WITH_LOCK" q5 --poll 1 -- true
  b=$BGPID; waits "$d/B.err"
  kill -KILL -- "-$a" "-$b" 2> /dev/null
  await_end "$a" 20
  await_end "$b" 20
  : > "$d/go"
  ends "the holder of q5" "$GATE" 0
  t0=$(clock)
  within 5 "$d/out" "$d/err" "$WITH_LOCK" q5 --poll 30 -- touch "$d/marker"
  rc=$?; t1=$(clock)
  expect_eq "a free resource with only killed calls in its queue: exits 0" "$rc" "0"
  expect_exists "and the command ran" "$d/marker"
  if between "$t0" "$t1" 0 2; then pass "without waiting"; else fail "without waiting" "started at $t0, ended at $t1"; fi
  queue_empty q5
  # The system gives the pid of a call that is gone to the next call: a file of the queue, in the
  # form the usage comment documents, holds the pid that exec keeps. The call must not wait for itself.
  t0=$(clock)
  # shellcheck disable=SC2016  # expanded by the shell that becomes the call
  within 5 "$d/b.out" "$d/b.err" sh -c 'mkdir -p "$1" && echo "$$ /gone" > "$1/1" && exec "$2" q5b --poll 30 -- touch "$3"' \
    sh "$LOCKS/q5b.queue" "$WITH_LOCK" "$d/marker.b"
  rc=$?; t1=$(clock)
  expect_eq "its own pid left in the queue: exits 0" "$rc" "0"
  expect_exists "its own pid left in the queue: the command ran" "$d/marker.b"
  if between "$t0" "$t1" 0 2; then pass "its own pid left in the queue: without waiting"
  else fail "its own pid left in the queue: without waiting" "started at $t0, ended at $t1"; fi
  queue_empty q5b
  end_crit
}
r15_ac6() {
  begin_crit R15.AC6
  local d="$SCRATCH/q6" other="$SCRATCH/factory2" second first
  # A second factory that shares the lock folder.
  if ! "$SKILL/scripts/factory-init.sh" "$other" --name "other round" --prefix u > "$d/init.out" 2>&1; then
    fail "a second factory" "$(cat "$d/init.out")"; end_crit; return
  fi
  cp "$F/bin/notify.sh" "$other/bin/notify.sh"
  grep -v '^LOCK_DIR=' "$other/factory.env" > "$other/factory.env.new"
  printf 'LOCK_DIR="%s"\n' "$LOCKS" >> "$other/factory.env.new"
  mv "$other/factory.env.new" "$other/factory.env"
  gate q6 || { end_crit; return; }
  start_bg "$d/second.out" "$d/second.err" "$other/bin/with-lock.sh" q6 --poll 3 -- "${APPEND[@]}" "$d/order" second
  second=$BGPID
  waits "$d/second.err"
  sleep 1
  start_bg "$d/first.out" "$d/first.err" "$WITH_LOCK" q6 --poll 1 -- "${APPEND[@]}" "$d/order" first
  first=$BGPID
  waits "$d/first.err"
  : > "$d/go"
  ends "the call of the second factory" "$second" 0
  ends "the call of the first factory" "$first" 0
  ends "the holder" "$GATE" 0
  expect_eq "the call of the other factory, which has waited longer, goes first" "$(cat "$d/order")" "second
first"
  queue_empty q6
  end_crit
}
r15_ac7() {
  begin_crit R15.AC7
  local d="$SCRATCH/q7" n pids="" call x y
  gate q7 || { end_crit; return; }
  for n in 1 2 3; do
    start_bg "$d/$n.out" "$d/$n.err" "$WITH_LOCK" q7 --poll 1 -- true
    pids="$pids $n:$BGPID"
    waits "$d/$n.err"
  done
  : > "$d/go"
  for call in $pids; do ends "call ${call%:*}" "${call#*:}" 0; done
  ends "the holder of q7" "$GATE" 0
  expect_grep "the third call says that 2 calls wait before it" '^with-lock: .*; 2 calls wait before this one;' "$d/3.err"
  expect_grep "the second call says that 1 call waits before it" '^with-lock: .*; 1 call waits before this one;' "$d/2.err"
  queue_empty q7
  # A free lock whose turn is that of a stopped call, which is live: the calls behind it name it.
  gate q7b || { end_crit; return; }
  start_bg "$d/x.out" "$d/x.err" "$WITH_LOCK" q7b --poll 1 -- true
  x=$BGPID; waits "$d/x.err"
  kill -STOP "$x" 2> /dev/null
  : > "$d/go"
  ends "the holder of q7b" "$GATE" 0
  within 10 "$d/z.out" "$d/z.err" "$WITH_LOCK" q7b --timeout 1 --poll 1 -- true
  expect_eq "a call that gives up on a free lock exits 75" "$?" "75"
  expect_grep "and its line names the first call" \
    "^with-lock: q7b is still held after [0-9]+s \(1 call waits before this one; the first is $x " "$d/z.err"
  start_bg "$d/y.out" "$d/y.err" "$WITH_LOCK" q7b --poll 1 -- true
  y=$BGPID; waits "$d/y.err" 'is free'
  kill -CONT "$x" 2> /dev/null
  expect_grep "the waiting line of a free lock names the first call" \
    "^with-lock: q7b is free; 1 call waits before this one; the first is $x " "$d/y.err"
  ends "the stopped call" "$x" 0
  ends "the call behind it" "$y" 0
  queue_empty q7b
  # The file of a waiting call is removed by hand, as the usage comment allows: its next try
  # links its turn again, so the call that asks later counts it.
  gate q7c || { end_crit; return; }
  start_bg "$d/c1.out" "$d/c1.err" "$WITH_LOCK" q7c --poll 1 -- "${APPEND[@]}" "$d/order.c" first
  x=$BGPID; waits "$d/c1.err"
  rm -f "$LOCKS/q7c.queue/"*
  tries_again "$d/c1.err"
  start_bg "$d/c2.out" "$d/c2.err" "$WITH_LOCK" q7c --poll 1 -- "${APPEND[@]}" "$d/order.c" second
  y=$BGPID; waits "$d/c2.err"
  expect_grep "a call whose file was removed is still counted" '^with-lock: .*; 1 call waits before this one;' "$d/c2.err"
  : > "$d/go"
  ends "the call whose file was removed" "$x" 0
  ends "the call that asked later" "$y" 0
  ends "the holder of q7c" "$GATE" 0
  expect_eq "and it gets the lock first" "$(cat "$d/order.c")" "first
second"
  queue_empty q7c
  # The same, but another call asks before the next try and gets the place left free: the first
  # call takes a turn after it, and says so.
  gate q7d || { end_crit; return; }
  start_bg "$d/d1.out" "$d/d1.err" "$WITH_LOCK" q7d --poll 1 -- "${APPEND[@]}" "$d/order.d" first
  x=$BGPID; waits "$d/d1.err"
  kill -STOP "$x" 2> /dev/null
  rm -f "$LOCKS/q7d.queue/"*
  start_bg "$d/d2.out" "$d/d2.err" "$WITH_LOCK" q7d --poll 1 -- "${APPEND[@]}" "$d/order.d" second
  y=$BGPID; waits "$d/d2.err"
  kill -CONT "$x" 2> /dev/null
  waits "$d/d1.err" '1 call waits before this one'
  expect_grep "a call whose place was taken waits behind the one that took it" \
    '^with-lock: .*; 1 call waits before this one;' "$d/d1.err"
  : > "$d/go"
  ends "the call whose place was taken" "$x" 0
  ends "the call that took it" "$y" 0
  ends "the holder of q7d" "$GATE" 0
  expect_eq "and gets the lock after it" "$(cat "$d/order.d")" "second
first"
  queue_empty q7d
  end_crit
}

# --- What holds today -------------------------------------------------------------------
before_checks() {

"$WITH_LOCK" plain -- sh -c 'echo out; exit 7' > "$SCRATCH/out" 2> "$SCRATCH/err"
expect_eq "the exit status is the command's" "$?" "7"
expect_eq "stdout is the command's alone" "$(cat "$SCRATCH/out")" "out"
expect_gone "the lock is released" "$LOCKS/plain.lock"

echo operator > "$SHARED"
"$WITH_LOCK" old -- sh -c "cat '$SHARED' > '$SCRATCH/seen'; echo branch > '$SHARED'" 2> /dev/null
expect_eq "the command runs between the hooks" "$(cat "$SCRATCH/seen")" "operator"
expect_eq "the post hook puts the shared state back" "$(cat "$SHARED")" "operator"

# The journal says where the command runs, and at which commit: bin/factory status reads it.
if new_repo app feat-a; then
  # shellcheck disable=SC2016  # LOCK_STATE is expanded by the shell of the command
  ( cd "$WT" && "$WITH_LOCK" plain -- sh -c 'cat "$LOCK_STATE/../head"' ) > "$SCRATCH/out" 2> /dev/null
  expect_eq "in a git worktree, the journal has the worktree and its commit" \
    "$(tr '\n' ' ' < "$SCRATCH/out")" "$(cd "$WT" && pwd -P) $(git -C "$WT" rev-parse HEAD) "
else fail "a worktree for the journal"; fi
# shellcheck disable=SC2016  # LOCK_STATE is expanded by the shell of the command
( cd "$SCRATCH" && "$WITH_LOCK" plain -- sh -c 'test ! -e "$LOCK_STATE/../head" && echo ran' ) > "$SCRATCH/out" 2> /dev/null
expect_eq "outside git the journal has no commit, and the command runs" "$(cat "$SCRATCH/out")" "ran"

hold plain
"$WITH_LOCK" plain --poll 1 --timeout 1 -- true 2> "$SCRATCH/err"
expect_eq "a second holder waits, and gives up with 75 at its limit" "$?" "75"
stop TERM

hold old; stop TERM
expect_eq "SIGTERM: the shared state is put back" "$(cat "$SHARED")" "operator"
expect_gone "SIGTERM: the lock is released" "$LOCKS/old.lock"
hold old; stop HUP
expect_eq "SIGHUP: the shared state is put back" "$(cat "$SHARED")" "operator"
expect_gone "SIGHUP: the lock is released" "$LOCKS/old.lock"

hold plain; stop KILL
"$WITH_LOCK" plain -- true 2> "$SCRATCH/err"
expect_eq "without hooks, the lock of a dead holder is taken over" "$?" "0"
expect_grep "and the takeover is said" "removing the stale lock of a dead process" "$SCRATCH/err"

"$WITH_LOCK" --help > "$SCRATCH/help" 2>&1
expect_grep "--help prints the first line of the header" '^with-lock\.sh — run a command' "$SCRATCH/help"
expect_grep "--help prints the last line of the header" 'line for every mark, recovery and clearing\.$' "$SCRATCH/help"
expect_no_grep "--help prints nothing of the code" 'pipefail' "$SCRATCH/help"

# The hooks are sourced in the wrapper's shell. A hook that uses one of the wrapper's
# names must not change what the wrapper removes when it releases the lock.
mkdir "$SCRATCH/precious"
printf 'LOCK="%s"\ntrue\n' "$SCRATCH/precious" > "$F/hooks/names.pre.sh"
"$WITH_LOCK" names -- true 2> "$SCRATCH/err"
expect_exists "a hook that assigns LOCK does not make the wrapper remove that path" "$SCRATCH/precious"
expect_gone "and the lock of the resource is released" "$LOCKS/names.lock"
# Bash localizes "readonly variable" (e.g. Italian, French, German): match what this bash prints.
ro_msg=$(bash -c 'readonly _ro=1; _ro=2' 2>&1 || true)
ro_msg=${ro_msg##*_ro: }
if [ -n "$ro_msg" ] && grep -q -F "LOCK: $ro_msg" "$SCRATCH/err"; then pass "and the assignment is refused with a message"
else fail "and the assignment is refused with a message" "expected: LOCK: $ro_msg" "$(cat "$SCRATCH/err")"; fi

# --- A holder that is killed: hooks in the old style ------------------------------------

hold old; stop KILL
expect_eq "SIGKILL: the shared state is what the command left" "$(cat "$SHARED")" "branch"
rm -f "$SCRATCH/ran"
"$WITH_LOCK" old -- touch "$SCRATCH/ran" 2> "$SCRATCH/err"
expect_eq "the next call exits 76" "$?" "76"
expect_gone "the next call does not run its command" "$SCRATCH/ran"
expect_exists "the resource is marked dirty" "$LOCKS/old.dirty"
expect_grep "the mark says what to do" "with-lock.sh old --recover" "$LOCKS/old.dirty"
expect_grep "the call prints the mark" "old was left dirty" "$SCRATCH/err"
expect_exists "the lock of the dead holder is kept" "$LOCKS/old.lock/owner"
"$WITH_LOCK" old -- true 2> /dev/null
expect_eq "every later call exits 76" "$?" "76"
expect_eq "the operator is told once" "$(lines "$F/state/notifications.log")" "1"
expect_grep "the incident is logged" "	old	dirty	" "$LOCKS/incidents.log"
env -u HERDR_ENV "$F/bin/factory" status > "$SCRATCH/status.out" 2>&1
expect_grep "bin/factory status shows it under Attention" '^  ! old was left dirty' "$SCRATCH/status.out"

"$WITH_LOCK" old --recover 2> "$SCRATCH/err"
expect_eq "--recover refuses hooks that saved nothing in LOCK_STATE" "$?" "1"
expect_grep "and says why" "saved nothing in LOCK_STATE" "$SCRATCH/err"
expect_exists "the resource stays dirty" "$LOCKS/old.dirty"
"$WITH_LOCK" old --clear 2> /dev/null
expect_eq "--clear frees it" "$?" "0"
expect_gone "the mark is gone" "$LOCKS/old.dirty"
expect_gone "the lock is gone" "$LOCKS/old.lock"
echo operator > "$SHARED"
"$WITH_LOCK" old -- true 2> /dev/null
expect_eq "the resource works again" "$?" "0"

# --- A holder that is killed: hooks that use LOCK_STATE ---------------------------------

hold e2e; stop KILL
"$WITH_LOCK" e2e -- true 2> /dev/null
expect_eq "LOCK_STATE hooks: the next call exits 76" "$?" "76"
expect_eq "the state that the pre hook saved is still there" "$(cat "$LOCKS/e2e.lock/state/saved" 2> /dev/null)" "operator"
"$WITH_LOCK" e2e --recover 2> "$SCRATCH/err"
expect_eq "--recover runs the post hook again" "$?" "0"
expect_eq "the shared state is put back" "$(cat "$SHARED")" "operator"
expect_gone "the mark is gone" "$LOCKS/e2e.dirty"
expect_gone "the lock is gone" "$LOCKS/e2e.lock"
expect_grep "the recovery is logged" "	e2e	recovered	" "$LOCKS/incidents.log"
"$WITH_LOCK" e2e -- sh -c "echo branch > '$SHARED'" 2> /dev/null
expect_eq "the resource works again, hooks included" "$?:$(cat "$SHARED")" "0:operator"

# A waiter must not wait for ever behind a holder that was killed.
hold e2e
"$WITH_LOCK" e2e --poll 1 -- true 2> /dev/null &
waiter=$!; BG_PIDS="$BG_PIDS $waiter"
stop KILL
wait "$waiter"
expect_eq "a call that was waiting exits 76 too" "$?" "76"
"$WITH_LOCK" e2e --recover 2> /dev/null

# --- The other ways to stop -------------------------------------------------------------

"$WITH_LOCK" pf -- true 2> "$SCRATCH/err"
expect_eq "a post hook that fails: the exit status is still the command's" "$?" "0"
expect_exists "a post hook that fails: the resource is dirty" "$LOCKS/pf.dirty"
expect_grep "a post hook that fails: the call says so" "the post hook of pf failed" "$SCRATCH/err"
"$WITH_LOCK" pf -- true 2> /dev/null
expect_eq "a post hook that fails: the next call exits 76" "$?" "76"

# A holder that died before its hooks: the lock is signed, and nothing is owed.
mkdir -p "$LOCKS/e2e.lock/state"
echo "$(dead_pid) 2026-01-01T00:00:00Z /somewhere a command" > "$LOCKS/e2e.lock/owner"
echo "$F" > "$LOCKS/e2e.lock/root"
echo operator > "$SHARED"
"$WITH_LOCK" e2e -- true 2> "$SCRATCH/err"
expect_eq "a holder that died before its hooks: taken over" "$?" "0"
expect_gone "and nothing is marked dirty" "$LOCKS/e2e.dirty"

# A lock written by a with-lock.sh of before the journal: only the owner.
mkdir -p "$LOCKS/e2e.lock"
echo "$(dead_pid) 2026-01-01T00:00:00Z /somewhere a command" > "$LOCKS/e2e.lock/owner"
"$WITH_LOCK" e2e -- true 2> "$SCRATCH/err"
expect_eq "a lock of an older with-lock.sh: taken over" "$?" "0"
expect_grep "and the call says that it kept no journal" "older with-lock" "$SCRATCH/err"

"$WITH_LOCK" plain --recover 2> "$SCRATCH/err"
expect_eq "--recover on a resource that is not dirty does nothing" "$?" "1"
hold plain
"$WITH_LOCK" plain --clear 2> "$SCRATCH/err"
expect_eq "--clear refuses a lock whose holder is running" "$?" "1"
expect_exists "and leaves it" "$LOCKS/plain.lock/owner"
stop TERM

# --- The example of hooks/README.md, run as it is written -------------------------------
# A stand-in for the container engine: its tags are the lines "<name> <id>" of a file.

mkdir "$SCRATCH/engine"
cat > "$SCRATCH/engine/docker" <<'EOF'
#!/bin/sh
case "$1 $2" in
  "image inspect") awk -v name="$3" '$1 == name { print $2; found = 1 } END { exit found ? 0 : 1 }' "$FAKE_TAGS" ;;
  "tag "*)
    if [ -e "$FAKE_TAGS.broken" ]; then exit 1; fi
    grep -v "^$3 " "$FAKE_TAGS" > "$FAKE_TAGS.new"
    echo "$3 $2" >> "$FAKE_TAGS.new"
    mv "$FAKE_TAGS.new" "$FAKE_TAGS" ;;
esac
EOF
chmod +x "$SCRATCH/engine/docker"
export FAKE_TAGS="$SCRATCH/tags"
PATH="$SCRATCH/engine:$PATH"

# example <file>: the code block that follows `hooks/<file>`: in the README of the factory.
example() {
  awk -v title="\`hooks/$1\`:" '
    $0 == title { wanted = 1; next }
    wanted && /^```bash$/ { inside = 1; next }
    inside && /^```$/ { exit }
    inside { print }' "$F/hooks/README.md"
}
example e2e.pre.sh > "$F/hooks/images.pre.sh"
example e2e.post.sh > "$F/hooks/images.post.sh"
expect_grep "the README has a pre hook to copy" 'LOCK_STATE/tags' "$F/hooks/images.pre.sh"
expect_grep "the README has a post hook to copy" 'LOCK_STATE/tags' "$F/hooks/images.post.sh"

# Only one of the two images of the example exists: the pre hook must not fail on the other.
echo "localhost/app:latest operator" > "$FAKE_TAGS"
"$WITH_LOCK" images -- docker tag branch localhost/app:latest 2> "$SCRATCH/err"
expect_eq "the example: a run puts the tag back" "$?:$(cat "$FAKE_TAGS")" "0:localhost/app:latest operator"

hold images "docker tag branch localhost/app:latest"; stop KILL
expect_eq "the example: a killed holder leaves the tag on the branch" "$(cat "$FAKE_TAGS")" "localhost/app:latest branch"
"$WITH_LOCK" images -- true 2> /dev/null
expect_eq "the example: the next call exits 76" "$?" "76"
"$WITH_LOCK" images --recover 2> "$SCRATCH/err"
expect_eq "the example: --recover puts the tag back" "$?:$(cat "$FAKE_TAGS")" "0:localhost/app:latest operator"

: > "$FAKE_TAGS.broken"
"$WITH_LOCK" images -- true 2> "$SCRATCH/err"
expect_exists "the example: a tag that cannot be put back marks the resource dirty" "$LOCKS/images.dirty"
expect_grep "the example: and the hook names the tag" "could not restore localhost/app:latest" "$SCRATCH/err"
rm -f "$FAKE_TAGS.broken"
"$WITH_LOCK" images --recover 2> /dev/null
expect_eq "the example: --recover works once the engine does" "$?" "0"
expect_gone "the example: and the resource is free" "$LOCKS/images.dirty"

# --- --run-timeout: a hung command stops cleanly and still runs its post hook ---------------

"$WITH_LOCK" images --run-timeout 1 -- sh -c 'docker tag branch localhost/app:latest; exec sleep 10' > /dev/null 2> "$SCRATCH/err"
expect_eq "--run-timeout stops a hung command with status 124" "$?" "124"
expect_eq "the post hook still ran and restored the shared state" "$(cat "$FAKE_TAGS")" "localhost/app:latest operator"
expect_gone "the resource is not left dirty after --run-timeout" "$LOCKS/images.dirty"
expect_gone "and the lock is free" "$LOCKS/images.lock"
expect_grep "incidents.log records the timeout" '	images	timed-out	' "$LOCKS/incidents.log"

"$WITH_LOCK" plain --run-timeout 10 -- sh -c 'exit 7' 2> "$SCRATCH/err"
expect_eq "a command that finishes before --run-timeout keeps its exit status" "$?" "7"
expect_gone "and frees the lock" "$LOCKS/plain.lock"

"$WITH_LOCK" plain --run-timeout nope -- true 2> "$SCRATCH/err"
expect_eq "--run-timeout refuses a non-numeric limit" "$?" "2"

# --- Signal arriving while release() is already running its post hook (Bash 3.2) ------------
# On Bash 3.2, active HUP/INT/TERM traps can interrupt release() after the post hook puts the
# shared state back and before the lock is removed. Ignore those signals inside release().
cat > "$F/hooks/slowpost.pre.sh" <<EOF
cp "$SHARED" "\$LOCK_STATE/saved"
EOF
cat > "$F/hooks/slowpost.post.sh" <<EOF
touch "$SCRATCH/in-post"
sleep 1
if [ -f "\$LOCK_STATE/saved" ]; then cp "\$LOCK_STATE/saved" "$SHARED"; fi
EOF
rm -f "$SCRATCH/in-post"
hold slowpost
kill -TERM "$C" 2> /dev/null
if wait_for "$SCRATCH/in-post" 5; then
  kill -TERM "$W" 2> /dev/null
  kill -HUP "$W" 2> /dev/null
fi
wait "$W" 2> /dev/null
expect_eq "signal during release(): the shared state is put back" "$(cat "$SHARED")" "operator"
expect_gone "signal during release(): the lock is still removed" "$LOCKS/slowpost.lock"
expect_gone "signal during release(): the resource is not left dirty" "$LOCKS/slowpost.dirty"
}

# With no argument: the checks of before, then the criteria of R13 and of R15.
if [ $# -eq 0 ]; then
  before_checks
  # shellcheck disable=SC2086
  set -- $CRITERIA
fi
for id in "$@"; do
  case " $CRITERIA " in
    *" $id "*)
      case "$id" in
        R13.*) "r13_ac${id#R13.AC}" ;;
        *) "r15_ac${id#R15.AC}" ;;
      esac ;;
    *) fail "unknown criterion: $id" ;;
  esac
done

finish
