#!/usr/bin/env python3
"""telemetry_state.py — the files of state/telemetry: the cursors, the batches, the last export.

A module of bin/telemetry.py: it is imported, never run.
"""
import os
import time
from telemetry_clean import _basic_cleaner
from telemetry_core import BATCH_BYTES, BATCH_RECORDS, Fatal, STATE
from telemetry_session import _is_nanos


# ---------------------------------------------------------------- state files


def state_path(name):
    return os.path.join(STATE, name)


def ensure_state():
    try:
        os.makedirs(STATE, exist_ok=True)
    except OSError as error:
        raise Fatal("cannot write state/telemetry: %s" % (error.strerror or "error"))


def write_whole(name, text):
    """A file of STATE replaced as a whole: a reader never sees half of it."""
    path = state_path(name)
    tmp = "%s.tmp.%d" % (path, os.getpid())
    try:
        with open(tmp, "w", encoding="utf-8") as handle:
            handle.write(text)
            handle.flush()
            os.fsync(handle.fileno())
        os.replace(tmp, path)
    except OSError:
        try:
            os.unlink(tmp)
        except OSError:
            pass
        raise


def valid_cursors(data):
    if not isinstance(data, dict) or not isinstance(data.get("sources"), dict):
        return False
    for entry in data["sources"].values():
        if not isinstance(entry, dict):
            return False
        for key in ("offset", "generation"):
            value = entry.get(key)
            if isinstance(value, bool) or not isinstance(value, int) or value < 0:
                return False
    return True


def load_cursors(set_aside):
    """The cursors of cursors.json. An unparsable file is renamed to cursors.json.bad when
    set_aside is true, and read as if there were none."""
    import json
    path = state_path("cursors.json")
    fresh = {"version": 1, "sources": {}}
    try:
        with open(path, encoding="utf-8") as handle:
            data = json.load(handle)
    except FileNotFoundError:
        return fresh
    except (ValueError, UnicodeDecodeError):
        data = None
    if not valid_cursors(data):
        if set_aside:
            os.replace(path, path + ".bad")
        return fresh
    series = data.get("series", {})
    if not (isinstance(series, dict) and all(_is_nanos(v) for v in series.values())):
        data["series"] = {}      # the series start again; the cursors of the sources are kept
    return data


def save_cursors(cursors):
    import json
    write_whole("cursors.json", json.dumps(cursors, sort_keys=True) + "\n")


def read_batch(path, offset):
    """The complete lines from offset: at most 500 and 4 MiB, but always the first complete one."""
    lines, total, pos = [], 0, offset
    with open(path, "rb") as handle:
        handle.seek(offset)
        while len(lines) < BATCH_RECORDS:
            line = handle.readline()
            if not line or not line.endswith(b"\n"):
                break
            if lines and total + len(line) > BATCH_BYTES:
                break
            lines.append((pos, line))
            pos += len(line)
            total += len(line)
    return lines, pos


def write_last(ok, detail):
    import json
    detail = _basic_cleaner().basic(detail)
    write_whole("last.json", json.dumps({"time": time.time(), "ok": ok, "detail": detail}) + "\n")
