#!/usr/bin/env bash
# Invoked only by verify-factory session. Never call the round CLI directly.
set -euo pipefail
: "${VERIFY_HELPER:?}" "${EVIDENCE:?}" "${ROUND:?}" "${SCRATCH:?}" "${SLIM_BOARD_MODE:?}"
cd "$EVIDENCE"
trap 'echo "drive failed at line $LINENO" >&2' ERR

capture() {
  local name=$1 rc=0
  shift
  printf '%s: ' "$name" >>commands
  printf '%q ' "$VERIFY_HELPER" "$@" >>commands
  "$VERIFY_HELPER" "$@" >"$name" 2>"$name.err" || rc=$?
  printf 'exit=%d\n' "$rc" >>commands
  if [ "$rc" -ne 0 ]; then
    tail -n 1 commands >&2
    tail -n 30 "$name" "$name.err" >&2
    exit "$rc"
  fi
}
cli() {
  local name=$1
  shift
  case $1 in
    item|ask) capture "$name" exec --scratch "$SCRATCH" --as orchestrator -- bin/factory "$@" ;;
    *) capture "$name" exec --scratch "$SCRATCH" -- bin/factory "$@" ;;
  esac
}

snapshot() {
  python3 -B - "$ROUND" >"$1" <<'PY'
from pathlib import Path
import hashlib, sys
root = Path(sys.argv[1])
cursors = root/'state/cursors'
for path in [root/'board/events.jsonl', cursors, *sorted(cursors.rglob('*'))]:
    if path.exists():
        digest = hashlib.sha256(path.read_bytes()).hexdigest() if path.is_file() else '-'
        print(path.relative_to(root), path.stat().st_mtime_ns, digest)
PY
}
status_pair() {
  snapshot "$1.start"
  cli "$1.txt" status --for assistant
  cli "$1.json" status --for assistant --json
  snapshot "$1.end"
  cmp "$1.start" "$1.end"
}

grep -Fxq doctor=OK doctor.txt
cp "$SCRATCH/build.meta" .
cli preview agents up --dry-run
[ ! -s "$FAKE_CORE_DIR/calls.jsonl" ] && [ ! -e "$ROUND/state/terminals.json" ] && [ ! -e "$ROUND/state/serve.pid" ] || exit 1
cli up agents up
pid=$(<"$ROUND/state/serve.pid")
[[ $pid =~ ^[1-9][0-9]*$ ]]
kill -0 "$pid"
printf '%s\n' "$pid" >serve-pid.txt
capture running doctor --scratch "$SCRATCH"
grep -Fxq "serve_pid=$pid" running
grep -Fxq serve_state=running running
cli worktree worktree add demo "$SCRATCH/checkout-demo" feat-a
cli item item add A --title Diagnostic --kind maintenance --source verify --worktree demo=wt/demo/feat-a
status_pair open
case $SLIM_BOARD_MODE in
  unheld)
    printf '%s\n' '{"audience":"assistant","blocking":true,"question":"Approve local merge?"}' >"$SCRATCH/question.json"
    cli ask ask --item A --file "$SCRATCH/question.json"
    cli wait wait --limit 10
    cli inbox inbox
    snapshot replay.start
    cli replay inbox --since 0
    snapshot replay.end
    cmp replay.start replay.end
    cli answer answer 1 --text Approved ;;
  held) cli hold hold --text Pause ;;
  *) exit 1 ;;
esac
cli stop serve --stop
capture stopped doctor --scratch "$SCRATCH"
grep -Fxq serve_state=not_running stopped
if kill -0 "$pid" 2>/dev/null; then echo 'serve still running' >&2; exit 1; fi
status_pair before
cp "$ROUND/board/events.jsonl" events.jsonl
cli close close
[ -f "$ROUND/state/closed" ]
cp "$ROUND/state/closed" closed
cmp events.jsonl "$ROUND/board/events.jsonl"
status_pair after
cli verify log verify
cp "$FAKE_CORE_DIR/calls.jsonl" .
python3 -I -B - "$SLIM_BOARD_MODE" <<'PY'
from datetime import datetime
from pathlib import Path
import json, re, sys

mode = sys.argv[1]
events = [json.loads(line) for line in Path('events.jsonl').read_text().splitlines()]
if mode == 'held':
    hold = next(e for e in reversed(events) if e['type'] == 'round.hold')
    stamp = datetime.fromisoformat(hold['at'].replace('Z', '+00:00')).astimezone().strftime('%Y-%m-%d %H:%M')
else:
    stamp = None
    question, = [e for e in events if e['type'] == 'question.asked']
    assert question['data']['number'] == 1
    for name in ['wait', 'replay']:
        text = Path(name).read_text()
        assert re.findall(r'^#(\d+) ', text, re.M) == [str(question['seq'])], text
        assert text.count('question 1 for assistant blocking') == text.count('Approve local merge?') == 1, text
    assert Path('inbox').read_text() == 'nothing new\n'

for stage in ['open', 'before', 'after']:
    data = json.loads(Path(stage+'.json').read_text())
    assert set(data) == set('format factory round at herdr paused_since agents items waiting resources disk_free_gb events attention'.split())
    assert data['format'] == 1 and data['herdr'] and len(data['agents']) == 4
    # The answer prompts the orchestrator. The fake marks a completed turn done.
    for agent in data['agents']:
        answered = mode == 'unheld' and stage != 'open' and agent['role'] == 'orchestrator'
        assert agent['status'] == ('done' if answered else 'idle'), agent
    item, = data['items']
    assert item['item'] == 'A' and item['phase'] == 'queued' and item['open']
    held = mode == 'held' and stage != 'open'
    assert data['paused_since'] == (stamp if held else None)
    facts = 'the factory is paused since '+stamp if held else 'nobody is working, 1 item(s) are open and nothing waits on the operator'
    if stage == 'after':
        pending = 'round closed: no action needed'
        line = 'round closed: '+facts
    elif held:
        pending = 'round paused: no action needed while held'
        line = facts+': to resume it, see "Stopping and resuming" in references/running.md'
    else:
        pending = 'none'
        line = facts+': the orchestrator may have stopped, prompt it'
    assert data['attention'] == [line], data['attention']
    text = Path(stage+'.txt').read_text()
    sections = {s.split('\n')[0]: s.rstrip().split('\n')[1:] for s in re.split(r'^== ', text, flags=re.M)[1:]}
    assert sections['Attention'] == ['  ! '+line], text
    assert sections['Pending for assistant'] == ['  '+pending], text
    if stage != 'open':
        assert 'serve: not running' in text
print('checked', mode)
PY
