#!/usr/bin/env python3
"""telemetry_emit.py — the writer of the hooks: --now and --emit.

A module of bin/telemetry.py: it is imported, never run.
"""
import os
import re
import sys
import time
from telemetry_clean import say
from telemetry_core import REAL, ROOT, SOURCE, STATE
from telemetry_record import SEVERITY, _hex16
from telemetry_session import _read_table
from telemetry_state import state_path


# ---------------------------------------------------------------- the writer of the hooks

def fresh_span_id():
    """16 lowercase hex characters, never all zero."""
    value = os.urandom(8).hex()
    return value[:-1] + "1" if set(value) == {"0"} else value


def item_of(path):
    """The item of the worktree wt/<repo>/<name> of this factory that path is, as bin/approve.sh finds
    it in board/STATUS.md; None for any other path, a missing board, or no row."""
    real = os.path.realpath(path)
    base = os.path.join(REAL, "wt") + os.sep
    if not real.startswith(base):
        return None
    parts = real[len(base):].split(os.sep)
    if len(parts) != 2 or not parts[0] or not parts[1]:
        return None
    try:
        with open(os.path.join(ROOT, "board", "STATUS.md"), encoding="utf-8", errors="replace") as handle:
            lines = handle.read().splitlines()
    except OSError:
        return None
    inside = False
    for line in lines:
        if line.startswith("## "):
            inside = re.match(r"^## Items[ \t\r\f\v]*$", line) is not None
            continue
        if not (inside and line.startswith("|")):
            continue
        cells = line.split("|")      # the text before the first | is cells[0], the number is cells[1]
        if len(cells) < 4 or cells[2].strip().lower() == "item" or set("".join(cells)) <= set("-: "):
            continue    # the header and the separator of the table are no row
        feature = re.sub(r"[`*]", "", cells[3]).lstrip()
        match = re.match(r"[A-Za-z0-9._-]+", feature)
        if match and match.group(0) == parts[1]:
            item = re.sub(r"[`*]", "", cells[2]).strip()
            return item if re.fullmatch(r"[A-Za-z0-9._-]+", item) else None
    return None


class BadField(Exception):
    pass


def _emit_time(text):
    import math
    try:
        value = float(text)
    except ValueError:
        raise BadField(text)
    if not math.isfinite(value) or value < 0:
        raise BadField(text)
    return value


def _pane_agent(panes, pane):
    """The agent that state/panes.tsv gives that pane, or None."""
    return next((name for name, at in panes.items() if pane and at == pane), None)


def _lock_parties(plain, attrs):
    """The agent of a call of bin/with-lock.sh and of the holder it found, from pane= and holder-*=.
    Of a holder of another factory only that fact is said."""
    pane, holder_root = plain.get("pane"), plain.get("holder-root")
    if not pane and not holder_root:
        return
    panes = _read_table(os.path.join(ROOT, "state", "panes.tsv"), False)
    agent = _pane_agent(panes, pane)
    if agent:
        attrs["agent.name"] = agent
    if not holder_root:
        return
    if os.path.realpath(holder_root) != REAL:
        attrs["lock.holder.other_factory"] = True
        return
    holder = _pane_agent(panes, plain.get("holder-pane"))
    if holder:
        attrs["lock.holder.agent"] = holder
    worktree = plain.get("holder-worktree")
    item = item_of(worktree) if worktree else None
    if item:
        attrs["lock.holder.item"] = item


def build_record(argv):
    """The spool record of `--emit span|log <name> field...`."""
    kind, name, fields = argv[0], argv[1], argv[2:]
    if kind not in ("span", "log") or not name:
        raise BadField(" ".join(argv[:2]))
    allowed = (("start", "end", "id", "status", "item-of", "pane", "holder-root", "holder-pane", "holder-worktree")
               if kind == "span" else ("id", "severity", "body", "item-of"))
    plain, attrs, content, times = {}, {}, {}, []
    if kind == "log":
        attrs["event.name"] = name
    for field in fields:
        key, sep, value = field.partition("=")
        if not sep:
            raise BadField(field)
        if key in allowed:
            if key in plain:
                raise BadField(field)
            plain[key] = value
            continue
        prefix, colon, attr = key.partition(":")
        if not colon or not attr or prefix not in ("s", "i", "b", "ms", "c"):
            raise BadField(field)
        if attr == "factory.item.id":       # only item-of gives it, so that no field contradicts it
            raise BadField(field)
        if prefix == "c":
            if value != "":
                content[attr] = value
        elif prefix == "s":
            if value != "":
                attrs[attr] = value
        elif prefix == "i":
            if not re.fullmatch(r"-?[0-9]{1,18}", value):
                raise BadField(field)
            attrs[attr] = int(value)
        elif prefix == "b":
            if value not in ("true", "false"):
                raise BadField(field)
            attrs[attr] = value == "true"
        else:
            first, comma, second = value.partition(",")
            if not comma:
                raise BadField(field)
            times.append((attr, first, second))
    now = round(time.time(), 6)
    record = {"v": 1, "kind": kind}
    if kind == "span":
        if "start" not in plain:
            raise BadField("start=")
        start = round(_emit_time(plain["start"]), 6)
        end = round(_emit_time(plain["end"]), 6) if "end" in plain else now
        end = max(end, start)
        record["name"] = name
        record["start"], record["end"] = start, end
    else:
        end = now
        record["time"] = now
        record["body"] = plain.get("body", "")
        severity = plain.get("severity", "INFO")
        if severity not in SEVERITY:
            raise BadField("severity=" + severity)
        record["severity"] = severity
    for attr, first, second in times:
        t2 = end if second == "end" and kind == "span" else _emit_time(second)
        attrs[attr] = int(round((t2 - _emit_time(first)) * 1000))
    if "status" in plain:
        if plain["status"] not in ("ok", "error"):
            raise BadField("status=" + plain["status"])
        record["status"] = plain["status"]
    if "id" in plain:
        if _hex16(plain["id"]) is None:
            raise BadField("id=" + plain["id"])
        record["span_id"] = plain["id"]
    if plain.get("item-of"):
        item = item_of(plain["item-of"])
        if item:
            record["item"] = item
            attrs["factory.item.id"] = item
    _lock_parties(plain, attrs)
    record["attrs"] = attrs
    if content:
        record["content"] = content
    return record


def write_line(fd, data):
    """One line to the spool in one write, so that lines of writers that run together never mix."""
    written = os.write(fd, data)
    if written != len(data):
        raise OSError(0, "short write")


def emit_main(argv):
    """The two internal modes of the hooks: --now, and --emit span|log <name> field..."""
    import json
    if argv[0] == "--now":
        if len(argv) != 1:
            return 2
        print("%.6f %s" % (time.time(), fresh_span_id()))
        return 0
    args = [os.fsencode(arg).decode("utf-8", "replace") for arg in argv[1:]]
    if len(args) < 2:
        say("telemetry: --emit: needs span or log, and a name", sys.stderr)
        return 2
    try:
        record = build_record(args)
    except BadField as error:
        say("telemetry: --emit: %s" % error, sys.stderr)
        return 2
    data = (json.dumps(record, ensure_ascii=False, separators=(",", ":")) + "\n").encode("utf-8")
    try:
        os.makedirs(STATE, exist_ok=True)
        fd = os.open(state_path(SOURCE), os.O_WRONLY | os.O_APPEND | os.O_CREAT, 0o644)
        try:
            write_line(fd, data)
        finally:
            os.close(fd)
    except OSError as error:
        say("telemetry: cannot write state/telemetry: %s" % (error.strerror or "error"), sys.stderr)
        return 1
    return 0
