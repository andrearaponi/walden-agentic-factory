#!/usr/bin/env bash
# Count actual traversals in one idle command, not elapsed time or cache hits.
set -euo pipefail
scratch=$(mktemp -d "${TMPDIR:-/tmp}/board-counts.XXXXXXXX")
trap 'rm -rf "$scratch"' EXIT

profile() {
  local loop=$1 name=$2 packages=$3 total=$4 routed=$5 file="$scratch/$2.cover"
  go test -count=1 -v -covermode=atomic -coverpkg="$packages" -coverprofile="$file" \
    -run "^${name}$" "./internal/$loop" | tee "$scratch/$name.log"
  grep -q "^--- PASS: $name (" "$scratch/$name.log"
  python3 -B - "$file" "$loop" "$total" "$routed" <<'PY'
from pathlib import Path
import re
import sys

file, loop, total, routed = sys.argv[1:]
mode, *rows = Path(file).read_text().splitlines()
if mode != 'mode: atomic':
    sys.exit('not an atomic profile')
blocks = []
for row in rows:
    path, coords = row.rsplit(':', 1)
    a, b, c, d, statements, count = map(int, re.split('[., ]', coords))
    blocks.append((path, (a, b), (c, d), count))


def one(matches):
    result, = matches
    return result


def verify(profile, package, filename, function, visits):
    source = str(Path('internal') / package / filename)
    lines = [''] + Path(source).read_text().splitlines()
    start = one(i for i, line in enumerate(lines) if line.startswith('func '+function+'('))
    stop = lines.index('}', start)
    body = one(i for i in range(start, stop) if 'range events {' in lines[i]) + 1
    for i, expected in [(start+1, 1), (body, visits)]:
        pos = (i, len(lines[i])-len(lines[i].lstrip())+1)
        count = one(n for path, begin, end, n in profile
                    if path.endswith('/'+source) and begin <= pos < end)
        if count != expected or count <= 0:
            raise ValueError(f'{source}:{i} {function}: expected {expected}, got {count}')


scans = [('watch', 'rules.go', 'LastResumeSeq', int(total))]
if loop == 'wait':
    scans += [(loop, 'events.go', 'For', int(total)),
              (loop, 'print.go', 'Fresh', int(routed))]
else:
    scans.append(('round', 'merges.go', 'OpenMerges', int(total)))
for scan in scans:
    verify(blocks, *scan)
    print(f'{scan[2]}: one entry, {scan[3]} visits')
    # Both missing instrumentation and an extra pass must be rejected.
    for broken in ([], [(p, a, b, 2*n) for p, a, b, n in blocks]):
        try:
            verify(broken, *scan)
        except ValueError:
            continue
        sys.exit('accepted a broken profile')
PY
}

loop=${SLIM_BOARD_LOOP:-both}
case $loop in wait|serve|both) ;; *) exit 1 ;; esac
if [ "$loop" != serve ]; then
    packages=./internal/wait,./internal/watch
    profile wait TestSlimBoardWaitIdle "$packages" 131 128
    profile wait TestSlimBoardWaitIdleResume "$packages" 133 130
    echo 'PASS: slim-board wait scans'
fi
if [ "$loop" != wait ]; then
    packages=./internal/serve,./internal/watch,./internal/round
    profile serve TestSlimBoardServeIdle "$packages" 3 0
    profile serve TestSlimBoardServeIdleResume "$packages" 7 0
    echo 'PASS: slim-board serve scans'
fi
