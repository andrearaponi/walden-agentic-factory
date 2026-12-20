#!/usr/bin/env bash
# Optional SLIM_REVIEW_TARGET and SLIM_REVIEW_EVIDENCE compare clean targets
# with this same committed harness; probes.py compare <a.json> <b.json> checks records.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd -P)
repo=$(cd "$here/.." && pwd -P)
python3 -B - "$here" <<'PY'
import sys
sys.path.insert(0,sys.argv[1]+'/slim-review-input')
from probes import check_pin
check_pin()
PY
root=$(mktemp -d "${TMPDIR:-/tmp}/slim-review.XXXXXX")
evidence=${SLIM_REVIEW_EVIDENCE:-$root/evidence}
cleanup_test_root() {
 status=$?
 # The managed session owns services; never delete a scratch it failed to clean.
 if [ ! -e "$root/scratch" ]; then
  if [ -z "${SLIM_REVIEW_EVIDENCE:-}" ]; then
   if [ "$status" -ne 0 ] && [ -f "$evidence/drive.txt" ]; then
    printf '%s\n' 'Failed scratch driver output:' >&2
    head -n 80 "$evidence/drive.txt" >&2
   fi
   find "$root" -type f -print
   rm -rf "$root"
  else
   rmdir "$root"
  fi
 fi
 return "$status"
}
trap cleanup_test_root EXIT
"$repo/.agents/skills/verify-factory/scripts/verify-factory.sh" session \
 --worktree "${SLIM_REVIEW_TARGET:-$repo}" --scratch "$root/scratch" \
 --evidence "$evidence" --prefix "sr$$" --with-repo \
 --drive "$here/slim-review-input/drive.sh"
test ! -e "$root/scratch"
test -s "$evidence/comparison.json"
test -s "$evidence/commands.jsonl"
test -s "$evidence/events.jsonl"
test -s "$evidence/build.meta"
test -s "$evidence/fake-core-calls.jsonl"
test -s "$evidence/terminals.json"
grep -qx 'scratch_removed=yes' "$evidence/post-cleanup-check.txt"
grep -qx 'serve_survived=no' "$evidence/post-cleanup-check.txt"
if ! grep -q 'doctor=OK' "$evidence/doctor.txt"; then exit 1; fi
printf '%s\n' 'PASS (slim-review R3.AC3 R3.AC4 R4.AC1 R4.AC2) scratch verdicts'
