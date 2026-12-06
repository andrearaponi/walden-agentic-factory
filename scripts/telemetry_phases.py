#!/usr/bin/env python3
"""telemetry_phases.py — the transition log of the phases of the items.

A module of bin/telemetry.py: it is imported, never run.
"""
import os
import sys
import time
from telemetry_board import read_item_rows, read_lines
from telemetry_clean import say
from telemetry_core import ROOT, SOURCE, sha
from telemetry_emit import write_line
from telemetry_state import state_path


# ---------------------------------------------------------------- the transition log

def ns_of(seconds):
    return int(round(seconds * 10 ** 6)) * 1000


def read_transitions():
    """{item: [(ns, from, to, time text)]} of state/telemetry/phases.jsonl, each list in time order.
    A line that is not a transition is skipped. A missing file is an empty log; any other OSError
    is raised."""
    import json
    try:
        with open(state_path("phases.jsonl"), "rb") as handle:
            data = handle.read()
    except FileNotFoundError:
        return {}
    log = {}
    for raw in data.split(b"\n"):
        try:
            line = json.loads(raw.decode("utf-8"))
            when, item, left, entered = line["time"], line["item"], line.get("from"), line["to"]
            if isinstance(when, bool) or not isinstance(when, (int, float)):
                continue
            entry = (ns_of(when), left, entered, "%.6f" % when)
        except (ValueError, KeyError, TypeError, AttributeError, OverflowError, RecursionError):
            continue
        if not (isinstance(item, str) and item and isinstance(entered, str) and entered
                and (left is None or isinstance(left, str))):
            continue
        log.setdefault(item, []).append(entry)
    for lines in log.values():
        lines.sort(key=lambda entry: entry[0])      # stable: equal times keep the order of the file
    return log


def phase_line_at(log, item, ns):
    """The last line of the item that is not after the time, or None."""
    import bisect
    lines = log.get(item, [])
    at = bisect.bisect_right([line[0] for line in lines], ns)
    return lines[at - 1] if at else None


def phase_span_id(rid, item, line):
    """The identifier of the item.phase span of the phase that the item entered by this line."""
    return sha("item.phase\0" + rid + "\0" + item + "\0" + line[3] + "\0" + line[2], 16)


def append_lines(name, records):
    """Appends the records to a file of state/telemetry, one line in one write each."""
    import json
    if not records:
        return
    fd = os.open(state_path(name), os.O_WRONLY | os.O_APPEND | os.O_CREAT, 0o644)
    try:
        for record in records:
            write_line(fd, (json.dumps(record, ensure_ascii=False, separators=(",", ":")) + "\n").encode("utf-8"))
    finally:
        os.close(fd)


def record_transitions(rid):
    """The time of a sample, taken under phases.lock; a line of the transition log for each item
    whose phase is not the last one the log holds, and the item.phase span of each phase left.
    (time, the log with the lines appended here, number of spans)."""
    import fcntl
    lock = os.open(state_path("phases.lock"), os.O_RDWR | os.O_CREAT, 0o644)
    try:
        fcntl.flock(lock, fcntl.LOCK_EX)
        moment = time.time()
        rows = read_item_rows(read_lines(os.path.join(ROOT, "board", "STATUS.md")) or [])
        try:
            log = read_transitions()
        except OSError:
            say("telemetry: cannot read state/telemetry/phases.jsonl", sys.stderr)
            return moment, {}, 0
        lines, spans, seen = [], [], set()
        for item, phase in rows:
            if item in seen:
                continue
            seen.add(item)
            last = log[item][-1] if item in log else None
            if last is not None and last[2] == phase:
                continue
            when = round(moment, 6)
            if last is not None:
                entered = float(last[3])
                when = max(when, entered)       # a clock set back never makes a time go back
                spans.append({"v": 1, "kind": "span", "name": "item.phase",
                              "span_id": phase_span_id(rid, item, last), "item": item,
                              "start": entered, "end": when,
                              "attrs": {"factory.item.phase": last[2], "factory.item.next_phase": phase,
                                        "factory.item.phase.entry_seen": last[1] is not None,
                                        "factory.item.id": item}})
            left = last[2] if last else None
            lines.append({"v": 1, "time": when, "item": item, "from": left, "to": phase})
            log.setdefault(item, []).append((ns_of(when), left, phase, "%.6f" % when))
        # the log first: a sample killed between the two loses the span and never sends it twice
        append_lines("phases.jsonl", lines)
        append_lines(SOURCE, spans)
    finally:
        os.close(lock)
    return moment, log, len(spans)
