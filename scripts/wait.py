#!/usr/bin/env python3
"""wait.py — wait until the factory needs the orchestrator again.

  bin/wait.py [MAX_SECONDS]        default 240

The orchestrator calls this in a loop instead of ending its turn: nothing wakes an agent
whose turn is over, so a turn that ends while work is in flight stops the whole factory.

It returns, and prints what changed, as soon as one of these happens:
  - another agent stops working: it becomes free, blocked or disappears;
  - a file in board/ gets a new line containing DONE, BLOCKED or PAUSED, wherever it is in
    the line;
  - MAX_SECONDS pass.
What it saw is kept in state/wait-state.json, so a change that happened between two calls
is reported by the next one. STATUS.md and the templates (_*.md) are not watched: the
orchestrator writes those itself. Only this factory's agents are watched: the ones that
run in the panes recorded in state/panes.tsv.
"""
import hashlib
import json
import os
import re
import subprocess
import sys
import time

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
BOARD = os.path.join(ROOT, "board")
STATE = os.path.join(ROOT, "state", "wait-state.json")
SIGNAL = re.compile(r"\b(DONE|BLOCKED|PAUSED)\b")  # the closing lines of PLAN.md
LOG_LINE = re.compile(r"^- \d{4}-\d{2}-\d{2} ")
FREE = {"idle": "free", "done": "free"}


def recorded_panes():
    out = {}
    path = os.path.join(ROOT, "state", "panes.tsv")
    if os.path.exists(path):
        with open(path, encoding="utf-8") as handle:
            for line in handle:
                parts = line.rstrip("\n").split("\t")
                if len(parts) >= 2:
                    out[parts[0]] = parts[1]
    return out


def agents():
    """name -> working | free | blocked | unknown, for this factory's agents except the caller."""
    try:
        proc = subprocess.run(["herdr", "agent", "list"], capture_output=True, text=True, timeout=20)
        data = json.loads(proc.stdout)
    except (OSError, ValueError, subprocess.SubprocessError):
        return {}
    me = os.environ.get("HERDR_PANE_ID")
    recorded = recorded_panes()
    out = {}
    for agent in data.get("result", {}).get("agents") or []:
        name, pane = agent.get("name"), agent.get("pane_id")
        if name and pane != me and recorded.get(name) == pane:
            status = agent.get("agent_status", "unknown")
            out[name] = FREE.get(status, status)
    return out


def board_lines():
    out = []
    if not os.path.isdir(BOARD):
        return out
    for name in sorted(os.listdir(BOARD)):
        if not name.endswith(".md") or name == "STATUS.md" or name.startswith("_"):
            continue
        try:
            with open(os.path.join(BOARD, name), encoding="utf-8") as handle:
                for line in handle:
                    line = line.rstrip("\n")
                    if line.strip():
                        out.append((name, line))
        except OSError:
            continue
    return out


def digest(name, line):
    return hashlib.md5((name + "\0" + line).encode("utf-8")).hexdigest()


def main(argv):
    if argv and argv[0] in ("-h", "--help"):
        print(__doc__.strip())
        return 0
    try:
        limit = int(argv[0]) if argv else 240
    except ValueError:
        print(__doc__.strip(), file=sys.stderr)
        return 2

    previous = None
    if os.path.exists(STATE):
        try:
            with open(STATE, encoding="utf-8") as handle:
                previous = json.load(handle)
        except (OSError, ValueError):
            previous = None
    current = agents()
    seen = set(previous["lines"]) if previous else {digest(n, l) for n, l in board_lines()}
    known = previous["agents"] if previous else dict(current)

    start = time.time()
    while True:
        stopped = sorted(name for name, status in current.items()
                         if status != "working" and known.get(name, status) != status)
        gone = sorted(name for name in known if name not in current)
        fresh = [(n, l) for n, l in board_lines() if digest(n, l) not in seen]
        signals = [(n, l) for n, l in fresh if SIGNAL.search(l)]
        elapsed = int(time.time() - start)
        if stopped or gone or signals or elapsed >= limit:
            break
        time.sleep(max(1, min(10, limit - elapsed)))
        current = agents()

    print("[%s] waited %ds | %s" % (time.strftime("%H:%M:%S"), elapsed,
                                    " ".join("%s=%s" % pair for pair in sorted(current.items())) or "no agents seen"))
    for name in stopped:
        print("  %s: %s -> %s" % (name, known.get(name, "?"), current[name]))
    for name in gone:
        print("  %s: is not running any more" % name)
    blocked = sorted(name for name, status in current.items() if status == "blocked")
    if blocked:
        print("  blocked on a question in its pane: %s (read it, bring it to the operator)" % ", ".join(blocked))
    if signals:
        print("  new in the boards:")
        for name, line in signals:
            print("    %s · %s" % (name, line.strip()[:300]))
    notes = [(n, l) for n, l in fresh if LOG_LINE.match(l) and not SIGNAL.search(l)]
    if notes:
        print("  new log lines:")
        for name, line in notes[-15:]:
            print("    %s · %s" % (name, line[:300]))
    if not (stopped or gone or signals):
        print("  nothing changed: %d agent(s) still working" % sum(1 for s in current.values() if s == "working"))

    os.makedirs(os.path.dirname(STATE), exist_ok=True)
    with open(STATE, "w", encoding="utf-8") as handle:
        json.dump({"agents": current, "lines": sorted(seen | {digest(n, l) for n, l in board_lines()})}, handle)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
