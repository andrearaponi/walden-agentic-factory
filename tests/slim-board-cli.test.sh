#!/usr/bin/env bash
# Each drive owns its round. The session helper tears it down on failure too.
set -euo pipefail
umask 077
for key in "${!OTEL_@}" "${!FACTORY_OTEL_@}"; do unset "$key"; done
helper=.agents/skills/verify-factory/scripts/verify-factory.sh
tmp=$(cd "${TMPDIR:-/tmp}" && pwd -P)
root=$(mktemp -d "$tmp/board-cli.XXXXXXXX")
evidence_root=$(mktemp -d "${SLIM_BOARD_EVIDENCE:-$tmp}/board-proof.XXXXXXXX")
printf 'slim-board CLI evidence: %s\n' "$evidence_root"
for mode in unheld held; do
  scratch="$root/private scratch for $mode"
  evidence="$evidence_root/$mode"
  prefix=$(printf 'sb%s%s' "${mode:0:1}" "${root##*.}" | tr '[:upper:]' '[:lower:]')
  if ! SLIM_BOARD_MODE=$mode "$helper" session --worktree . --scratch "$scratch" \
      --prefix "$prefix" --evidence "$evidence" --with-repo --drive "$PWD/tests/slim-board-drive.sh"; then
    for log in launch doctor drive cleanup; do
      if [ -f "$evidence/$log.txt" ]; then tail -n 30 "$evidence/$log.txt" >&2; fi
    done
    exit 1
  fi
  [ ! -e "$scratch" ]
  for file in build.meta commands doctor.txt events.jsonl closed calls.jsonl before.json after.json serve-pid.txt; do
    [ -s "$evidence/$file" ]
  done
  grep -Fxq "checked $mode" "$evidence/drive.txt"
  pid=$(<"$evidence/serve-pid.txt")
  [[ $pid =~ ^[1-9][0-9]*$ ]]
  for check in scratch_removed=yes "serve_pid_checked=$pid" serve_survived=no evidence_preserved=yes; do
    grep -Fxq "$check" "$evidence/post-cleanup-check.txt"
  done
done
rmdir "$root"
echo 'PASS: slim-board CLI unheld and held close'
