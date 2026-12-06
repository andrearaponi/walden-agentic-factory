#!/usr/bin/env python3
"""metrics.py — the numbers of a round, for the retrospective. Read-only.

  bin/metrics.py                 a Markdown report on stdout

From board/STATUS.md and the item boards it measures, for every item of the Items table:
  - hours from its first log line to the first log line that says it is ready, which is the
    line the template of STATUS.md asks for, "<item> ready": the item, then the word. A line
    that only names the item and the word elsewhere ("A10 starts once A1 is ready", "A1 not
    ready") is not one. An item logged ready again after a fix keeps its first time;
  - how many times a worker ended a turn with DONE or BLOCKED;
  - review rounds and findings by severity, from the reviewer's closing lines
    ("DONE <item> review: <n> blocker, <n> major, <n> minor", with or without the commits
    "@ <repo>=<sha>" before the colon). A critical reading of a specification,
    "DONE <item> round 0 @ <repo>=<sha>: <n> blocker, <n> major, <n> minor", is a round too;
  - delta passes, the reviewer's reading of the commits made after its last round
    ("DONE <item> delta @ <repo>=<sha>: clean"). They are not review rounds.
And for the round: the operator's decisions, how many were as recommended and how many
changed, how long the answers took, the questions still open and the choices taken by
default, and the span of the log.

It relies on the formats the roles use: log lines "- YYYY-MM-DD HH:MM …", closing lines
that start with DONE or BLOCKED followed by the item, and the lines of STATUS.md:
"- YYYY-MM-DD HH:MM — question <n> (asked YYYY-MM-DD HH:MM): <the decision> (as recommended)"
or "(changed)" under Decisions, and "Decided by default:" in a non-blocking question.
A decision without "asked" or without its mark, as the rounds of before wrote it, is
counted and not timed. Agent cost is not here: it
comes from the sessions of the agent CLI (bin/session-costs.py, for pi and Claude Code).
"""
import datetime
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
BOARD = os.path.join(ROOT, "board")
STAMP = re.compile(r"^- (\d{4}-\d{2}-\d{2}) (\d{2}:\d{2})\b")
REVIEW = re.compile(r"(\d+) blocker, (\d+) major, (\d+) minor")
ASKED = re.compile(r"\(asked (\d{4}-\d{2}-\d{2}) (\d{2}:\d{2})\)")


def read(path):
    try:
        with open(path, encoding="utf-8") as handle:
            return [line.rstrip("\n") for line in handle]
    except OSError:
        return []


def stamp(line):
    match = STAMP.match(line)
    if not match:
        return None
    return datetime.datetime.strptime(match.group(1) + " " + match.group(2), "%Y-%m-%d %H:%M")


def mentions(item, line):
    """True when the text of a log line names the item, and not a time or a date that looks like it."""
    text = STAMP.sub("", line)
    return re.search(r"(?<![\w.:-])" + re.escape(item) + r"(?![\w.-]|:\d)", text) is not None


def status_parts():
    out, current, sub = {}, "", ""
    for line in read(os.path.join(BOARD, "STATUS.md")):
        if line.startswith("## "):
            current, sub = line[3:].strip().lower(), ""
        elif line.startswith("### "):
            sub = line[4:].strip().lower()
        else:
            out.setdefault(current, []).append(line)
            if sub:
                out.setdefault(current + " / " + sub, []).append(line)
    return out


def item_ids(lines):
    ids = []
    for line in lines:
        if not line.startswith("|"):
            continue
        cells = [cell.strip() for cell in line.strip().strip("|").split("|")]
        if len(cells) < 4 or cells[1].lower() == "item" or set("".join(cells)) <= set("-: "):
            continue
        ids.append((cells[1], re.sub(r"[*`]", "", cells[2])))
    return ids


def hours(delta):
    return "%.1f" % (delta.total_seconds() / 3600)


def main():
    parts = status_parts()
    log = [line for line in parts.get("log", []) if stamp(line)]
    boards = {}
    if os.path.isdir(BOARD):
        for name in sorted(os.listdir(BOARD)):
            if name.endswith(".md") and name != "STATUS.md" and not name.startswith("_"):
                boards[name] = read(os.path.join(BOARD, name))
    every_line = [line for lines in boards.values() for line in lines]

    print("## Numbers of the round\n")
    stamps = [stamp(line) for line in log]
    if stamps:
        print("- Log from %s to %s: %s hours." % (min(stamps).strftime("%Y-%m-%d %H:%M"),
                                                  max(stamps).strftime("%Y-%m-%d %H:%M"),
                                                  hours(max(stamps) - min(stamps))))
    blocking = [l for l in parts.get("waiting on the operator / blocking", []) if l.startswith("- **")]
    others = [l for l in parts.get("waiting on the operator / non-blocking", []) if l.startswith("- **")]
    decisions = [l for l in parts.get("decisions", []) if l.startswith("- ")]
    recommended = sum(1 for l in decisions if re.search(r"\(as recommended\)", l, re.I))
    changed = sum(1 for l in decisions if re.search(r"\(changed\)", l, re.I))
    defaults = sum(1 for l in others if re.search(r"decided by default", l, re.I))
    print("- Operator: %d decisions recorded: %d as recommended, %d changed. "
          "Still open: %d blocking, %d non-blocking questions, %d of them decided by default."
          % (len(decisions), recommended, changed, len(blocking), len(others), defaults))
    # The operator's answering time is the longest wait of a round: measure it where a
    # decision says when its question was asked.
    waits = []
    for line in decisions:
        asked, answered = ASKED.search(line), stamp(line)
        if asked and answered:
            wait = answered - datetime.datetime.strptime(asked.group(1) + " " + asked.group(2), "%Y-%m-%d %H:%M")
            if wait.total_seconds() >= 0:
                waits.append(wait)
    if waits:
        waits.sort()
        middle = len(waits) // 2
        median = waits[middle] if len(waits) % 2 else (waits[middle - 1] + waits[middle]) / 2
        print("- Answers of the operator: %d timed; the median came after %s hours, the longest after %s hours."
              % (len(waits), hours(median), hours(waits[-1])))

    print("\n| Item | Feature | First log | Ready | Hours | DONE | BLOCKED | Review rounds | Delta passes | Blocker | Major | Minor |")
    print("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |")
    totals = [0, 0, 0]
    deltas = 0
    for item, feature in item_ids(parts.get("items", [])):
        own = [line for name, lines in boards.items() if name.startswith(item + "-") or name.startswith(item + ".")
               for line in lines]
        times = [stamp(l) for l in log if mentions(item, l)] + [stamp(l) for l in own if stamp(l)]
        first = min(times) if times else None
        ready_line = re.compile(r"(?<![\w.:-])" + re.escape(item) + r"\s+ready\b", re.I)
        ready = [stamp(l) for l in log if ready_line.search(STAMP.sub("", l))]
        # An item that fails a check goes back to review and is logged ready again:
        # the time to ready is the time to the first one.
        first_ready = min(ready) if ready else None
        tail = re.escape(item) + r"(?![\w.-])"
        done = sum(1 for l in every_line if re.search(r"\bDONE\s+" + tail, l))
        blocked = sum(1 for l in every_line if re.search(r"\bBLOCKED\s+" + tail, l))
        reviews = [REVIEW.search(l) for l in every_line
                   if re.search(r"\bDONE\s+" + tail, l) and REVIEW.search(l)]
        delta = sum(1 for l in every_line if re.search(r"\bDONE\s+" + tail + r"\s+delta\b", l))
        deltas += delta
        sums = [sum(int(m.group(i)) for m in reviews) for i in (1, 2, 3)]
        totals = [a + b for a, b in zip(totals, sums)]
        print("| %s | %s | %s | %s | %s | %d | %d | %d | %d | %d | %d | %d |" % (
            item, feature,
            first.strftime("%m-%d %H:%M") if first else "—",
            first_ready.strftime("%m-%d %H:%M") if first_ready else "—",
            hours(first_ready - first) if first and first_ready else "—",
            done, blocked, len(reviews), delta, sums[0], sums[1], sums[2]))
    print("\nFindings in all reviews: %d blocker, %d major, %d minor." % tuple(totals))
    print("Delta passes that found nothing: %d. One that finds something ends as a review round." % deltas)
    print("\nHours include every wait: for the operator, for a free implementer, for a night. "
          "Read them next to the log before drawing conclusions.")
    return 0


if __name__ == "__main__":
    if len(sys.argv) > 1:
        print(__doc__.strip())
        sys.exit(0 if sys.argv[1] in ("-h", "--help") else 2)
    sys.exit(main())
