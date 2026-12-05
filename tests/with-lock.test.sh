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

# --- What holds today -------------------------------------------------------------------

"$WITH_LOCK" plain -- sh -c 'echo out; exit 7' > "$SCRATCH/out" 2> "$SCRATCH/err"
expect_eq "the exit status is the command's" "$?" "7"
expect_eq "stdout is the command's alone" "$(cat "$SCRATCH/out")" "out"
expect_gone "the lock is released" "$LOCKS/plain.lock"

echo operator > "$SHARED"
"$WITH_LOCK" old -- sh -c "cat '$SHARED' > '$SCRATCH/seen'; echo branch > '$SHARED'" 2> /dev/null
expect_eq "the command runs between the hooks" "$(cat "$SCRATCH/seen")" "operator"
expect_eq "the post hook puts the shared state back" "$(cat "$SHARED")" "operator"

# The journal says where the command runs, and at which commit: bin/status.py reads it.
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
env -u HERDR_ENV "$F/bin/status.py" > "$SCRATCH/status.out" 2>&1
expect_grep "status.py shows it under Attention" '^  ! old was left dirty' "$SCRATCH/status.out"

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

finish
