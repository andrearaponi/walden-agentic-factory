#!/usr/bin/env bash
# run.sh — every check of this repository.
#
#   tests/run.sh [word ...]
#
# Runs tests/lint.sh and then each tests/*.test.sh, or only the files whose name contains
# one of the words. It prints one line per check, and its exit status is not zero when a
# check failed. It needs bash, python3 and git, and uses shellcheck when it is installed.
#
# The tests never touch the lock folder of the machine, and start no agent.
set -uo pipefail

cd "$(dirname "$0")/.." || exit 1
failed=""
for t in tests/lint.sh tests/*.test.sh; do
  if [ ! -f "$t" ]; then continue; fi
  if [ $# -gt 0 ]; then
    match=0
    for word in "$@"; do
      case "$t" in *"$word"*) match=1 ;; esac
    done
    if [ "$match" = 0 ]; then continue; fi
  fi
  if ! bash "$t"; then failed="$failed $t"; fi
done
if [ -n "$failed" ]; then
  echo "tests: FAILED:$failed"
  exit 1
fi
echo "tests: all green"
