#!/usr/bin/env bash
# wait.test.sh — bin/wait.py wakes the orchestrator when a board gets a closing line.
# Who is working is asked to Herdr: here a stand-in answers that the session has no agents.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"
new_factory
fake_herdr
wait_py() { HERDR_ENV=1 PATH="$FAKE:$PATH" "$F/bin/wait.py" "$@" > "$SCRATCH/wait.out" 2>&1; }

cp "$F/board/_ITEM.md" "$F/board/A1-feat-a.md"
wait_py 0
expect_eq "wait.py runs, and takes note of the boards as they are" "$?" "0"
expect_grep "with nothing new it says so" 'nothing changed' "$SCRATCH/wait.out"

# A closing line ends the wait at once. Without one, wait.py waits for its limit: 2 seconds here.
for word in DONE BLOCKED PAUSED; do
  echo "$word A1 implementation" >> "$F/board/A1-feat-a.md"
  wait_py 2
  expect_grep "a new $word line ends the wait at once" 'waited 0s' "$SCRATCH/wait.out"
  expect_grep "and the $word line is reported" "A1-feat-a.md · $word A1 implementation" "$SCRATCH/wait.out"
done

echo "- 2026-11-20 10:00 t-implementer: task 2 started" >> "$F/board/A1-feat-a.md"
wait_py 1
expect_grep "a log line alone does not end the wait" 'waited 1s' "$SCRATCH/wait.out"
expect_grep "and is reported when the wait ends" 'task 2 started' "$SCRATCH/wait.out"

finish
