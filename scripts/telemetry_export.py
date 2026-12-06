#!/usr/bin/env python3
"""telemetry_export.py — the export of the sessions, the closing pass, the roots, an export pass and the spool.

A module of bin/telemetry.py: it is imported, never run.
"""
import os
import time
from telemetry_commands import Context
from telemetry_core import BATCH_BYTES, BATCH_RECORDS, Fatal, MAX_TEXT, SOURCE, item_span_id, round_span_id, trace_id
from telemetry_otlp import cost_record, derived_metrics, payload, post, response_metrics, to_log, to_metric, to_span
from telemetry_reader import Reader
from telemetry_record import parse_line
from telemetry_session import (
    MAX_DISPATCHES, SESSION_IDLE, _copy_session, _dec, _new_session, _new_tree,
    _valid_tree, cost_to_add, load_state, session_files)
from telemetry_state import ensure_state, load_cursors, read_batch, save_cursors, state_path, write_last


def read_session_batch(ctx, path, kind, generation, offset, state):
    """(records, offset, state, done) of the next batch of a session file, read from offset with
    the reader state. The offset and the state are those to save once the records are delivered."""
    reader = Reader(ctx, path, kind, generation, state)
    with open(path, "rb") as handle:
        modified = os.fstat(handle.fileno()).st_mtime
        handle.seek(offset)
        position = offset
        while True:
            line = handle.readline()
            if not line or not line.endswith(b"\n"):
                break
            start = position
            position += len(line)
            reader.feed(start, line)
            if len(reader.records) >= BATCH_RECORDS or reader.content >= BATCH_BYTES:
                if reader.held is None:
                    return reader.records, position, reader.s, False
                if reader.checkpoint[2] > 0:
                    cut, cut_state, count = reader.checkpoint
                    return reader.records[:count], cut, cut_state, False
    if reader.held is not None:
        if time.time() - modified >= SESSION_IDLE:
            reader.finalize_held()
        else:
            cut, cut_state, count = reader.checkpoint
            return reader.records[:count], cut, cut_state, True
    return reader.records, position, reader.s, True


def widen_tree(tree, spans):
    """Takes in the times of delivered spans, [(item, start, end)]: the extent of the trace of
    each, and that of the round. The roots of a final export have these times."""
    def widened(extent, start, end):
        return [min(extent[0], start), max(extent[1], end)] if extent else [start, end]

    for item, start, end in spans:
        key = item or ""
        tree["extents"][key] = widened(tree["extents"].get(key), start, end)
        tree["round"] = widened(tree["round"], start, end)


def keep_dispatches(tree, dispatches):
    """Adds the dispatches of delivered records, each once; the oldest go first."""
    kept = tree["dispatches"]
    for dispatch in dispatches:
        if dispatch not in kept:
            kept.append(dispatch)
    del kept[:-MAX_DISPATCHES]


def post_records(cfg, records, generation):
    """None when every record of a session was delivered, else why not. A request holds at most
    BATCH_RECORDS spans, and one more span ends it when its texts would take it past BATCH_BYTES:
    one line of a session file can make several records."""
    chunks, size = [], 0
    for rec in records:
        weight = sum(min(len(text.encode("utf-8", "replace")), MAX_TEXT) for text in rec["content"].values())
        if not chunks or len(chunks[-1]) >= BATCH_RECORDS or size + weight > BATCH_BYTES:
            chunks.append([])
            size = 0
        chunks[-1].append(to_span(rec, 0, generation, cfg))
        size += weight
    for spans in chunks:
        failure = post("traces", payload("traces", spans, cfg), cfg)
        if failure:
            return failure
    return None


def post_responses(cfg, cursors, records, cost=None):
    """None when the metrics of the responses of a batch were delivered, or it has none, else why
    not. The times of their points are kept only when the collector took them."""
    series = dict(cursors.get("series", {}))
    metrics = response_metrics(records, cost, cfg, series)
    if not metrics:
        return None
    failure = post("metrics", payload("metrics", metrics, cfg), cfg)
    if not failure:
        cursors["series"] = series      # saved with the cursor of the file, by save_entry
    return failure


def save_entry(cursors, path, offset, generation, state, records=()):
    """The entry of a session file, with what its delivered records add to the tree, in one write."""
    widen_tree(cursors["tree"], [(rec["item"], rec["start"], rec["end"]) for rec in records])
    keep_dispatches(cursors["tree"], [d for rec in records for d in rec.get("dispatches", ())])
    entry = {"offset": offset, "generation": generation, "session": state}
    if records or cursors["sources"].get(path) != entry:
        cursors["sources"][path] = entry
        save_cursors(cursors)


def _export_session(cfg, ctx, cursors, kind, path):
    """(True, "ok") or (False, detail): every batch of the file, the entry saved after each 2xx."""
    try:
        size = os.stat(path).st_size
    except OSError:
        return True, "ok"
    old = cursors["sources"].get(path)
    offset, generation = (old["offset"], old["generation"]) if old else (0, 0)
    state, upgraded = None, False
    if size < offset:
        offset, generation = 0, generation + 1
    elif old:
        try:
            state, upgraded = load_state(ctx, old.get("session"), path, kind, offset)
        except OSError:
            return True, "ok"
        if state is None:
            offset = 0
    if size == offset:
        if upgraded:
            save_entry(cursors, path, offset, generation, state)
        return True, "ok"
    state = state or _new_session(kind)
    while True:
        try:
            records, end, new_state, done = read_session_batch(ctx, path, kind, generation, offset, state)
        except OSError:
            return True, "ok"
        failure = post_records(cfg, records, generation) or post_responses(cfg, cursors, records)
        if failure:
            return False, failure
        save_entry(cursors, path, end, generation, new_state, records)
        if done:
            return True, "ok"
        offset, state = end, _copy_session(new_state)


# ---------------------------------------------------------------- the closing pass

def read_to_close(ctx, path, kind, generation, offset, state):
    """(reader, offset): every complete line from offset, read forced, so that a held response
    completes whatever the age of the file, and then the open turn."""
    reader = Reader(ctx, path, kind, generation, state)
    with open(path, "rb") as handle:
        handle.seek(offset)
        position = offset
        while True:
            line = handle.readline()
            if not line or not line.endswith(b"\n"):
                break
            start = position
            position += len(line)
            reader.feed(start, line)
    reader.take_queued()
    reader.finalize_held()
    reader.complete_turn()
    return reader, position


def has_ended(state, path, index):
    """True when another file of the same agent started after the last line of this one."""
    if state["agent"] is None or state["time"] is None:
        return False
    return any(other != path and s["agent"] == state["agent"] and s["first"] is not None
               and _dec(s["first"]) > _dec(state["time"])
               for other, (_, _, s) in index.items())


def _closing_pass(cfg, ctx, cursors, files, final):
    """The open turn and the open sessions of every session file that has ended, or of every one
    when the export is final. (True, "ok") or (False, detail)."""
    index = {}
    for kind, path in files:
        entry = cursors["sources"].get(path)
        if entry is None:
            continue
        try:
            state, _ = load_state(ctx, entry.get("session"), path, kind, entry["offset"])
        except OSError:
            continue
        if state is not None:
            index[path] = (kind, entry, state)
    reads = []
    for path, (kind, entry, state) in index.items():
        if not (final or has_ended(state, path, index)):
            continue
        try:
            size = os.stat(path).st_size
            if size < entry["offset"] or not (state["turn"] or state["traces"] or entry["offset"] < size
                                              or cost_to_add(state) is not None):
                continue
            reader, end = read_to_close(ctx, path, kind, entry["generation"], entry["offset"],
                                        _copy_session(state))
        except OSError:
            continue
        reads.append((reader, end))
    for reader, end in reads:      # every file is read first: a session may link to a call of another
        reader.close_sessions(ctx.dispatches + cursors["tree"]["dispatches"])
        cost = cost_record(reader.s)       # the file has ended, or the export is final
        failure = (post_records(cfg, reader.records, reader.generation)
                   or post_responses(cfg, cursors, reader.records, cost))
        if failure:
            return False, failure
        if cost:
            reader.s["cost_added"] = reader.s["cost"]
        save_entry(cursors, reader.path, end, reader.generation, reader.s, reader.records)
    return True, "ok"


# ---------------------------------------------------------------- the roots

def root_record(name, span_id, item, times, attrs, links):
    return {"kind": "span", "name": name, "item": item, "start": times[0], "end": times[1], "span_id": span_id,
            "parent_span_id": None, "status": None, "status_message": None, "attrs": attrs, "content": {},
            "links": links}


def export_roots(cfg, cursors):
    """The root of each trace, once in a round: factory.item for every item that has a span, and
    factory.round. (True, "ok") or (False, detail)."""
    tree = cursors["tree"]
    if tree["roots_sent"]:
        return True, "ok"
    rid = cfg.round_id
    link = {"trace_id": trace_id(rid, None), "span_id": round_span_id(rid)}
    records = [root_record("factory.item", item_span_id(rid, key), key, tree["extents"][key],
                           {"factory.item.id": key, "factory.scope": "item"}, [link])
               for key in sorted(tree["extents"]) if key]
    now = time.time_ns()
    records.append(root_record("factory.round", round_span_id(rid), None, tree["round"] or [now, now],
                               {"factory.scope": "round"}, []))
    failure = post_records(cfg, records, 0)
    if failure:
        return False, failure
    tree["roots_sent"] = True
    save_cursors(cursors)
    return True, "ok"


# ---------------------------------------------------------------- an export pass

def export_pass(cfg, final=False):
    """One pass over the spool and the session files. (True, "ok") or (False, detail). A cursor
    moves only when every request of a batch got a 2xx answer."""
    import fcntl
    ensure_state()
    try:
        lock = os.open(state_path("export.lock"), os.O_RDWR | os.O_CREAT, 0o644)
    except OSError as error:
        raise Fatal("cannot write state/telemetry: %s" % (error.strerror or "error"))
    try:
        fcntl.flock(lock, fcntl.LOCK_EX)
        result = _export_locked(cfg, final)
        write_last(*result)
        return result
    finally:
        os.close(lock)


def _export_locked(cfg, final):
    if cfg.endpoint_error:
        return False, cfg.endpoint_error
    cursors = load_cursors(True)
    if not _valid_tree(cursors.get("tree")):
        cursors["tree"] = _new_tree()
    tree = cursors["tree"]
    if final and not tree["final"]:
        tree["final"] = True
        save_cursors(cursors)
    final = tree["final"]      # a final export that failed leaves the next cycle final too
    ok, detail = _export_spool(cfg, cursors)
    if not ok:
        return ok, detail
    files = session_files(os.environ)
    if files:
        ctx = Context(cfg)
        for kind, path in files:
            ok, detail = _export_session(cfg, ctx, cursors, kind, path)
            if not ok:
                return ok, detail
        ok, detail = _closing_pass(cfg, ctx, cursors, files, final)
        if not ok:
            return ok, detail
    if final:
        ok, detail = export_roots(cfg, cursors)
        if not ok:
            return ok, detail
        tree["final"] = False
        save_cursors(cursors)
    return True, "ok"


def place_spool_span(rec, rid):
    """Gives a span record of the spool its scope, and the root of its trace as parent when the
    record has no parent_span_id field. One whose field holds no span identifier keeps none."""
    item = rec["item"]
    rec["attrs"] = dict(rec["attrs"], **{"factory.scope": "item" if item else "round"})
    if not rec["names_parent"]:
        rec["parent_span_id"] = item_span_id(rid, item) if item else round_span_id(rid)


def _export_spool(cfg, cursors):
    spool = state_path(SOURCE)
    entry = cursors["sources"].setdefault(SOURCE, {"offset": 0, "generation": 0})
    try:
        size = os.stat(spool).st_size
    except FileNotFoundError:
        return True, "ok"
    reset = size < entry["offset"]
    if reset:
        # The spool was replaced by a shorter one. The reset reaches the disk only with the
        # first batch the collector accepts, so a failed cycle leaves cursors.json as it was.
        entry["offset"] = 0
        entry["generation"] += 1
    while True:
        lines, end = read_batch(spool, entry["offset"])
        if not lines:
            if reset:
                save_cursors(cursors)
            return True, "ok"
        grouped = {"traces": [], "logs": [], "metrics": []}
        records, times = [], []
        for offset, line in lines:
            rec = parse_line(line)
            if rec is None:
                continue
            records.append(rec)
            if rec["kind"] == "span":
                place_spool_span(rec, cfg.round_id)
                grouped["traces"].append(to_span(rec, offset, entry["generation"], cfg))
                times.append((rec["item"], rec["start"], rec["end"]))
            elif rec["kind"] == "log":
                grouped["logs"].append(to_log(rec, cfg))
            else:
                grouped["metrics"].append(to_metric(rec, cfg))
        series = dict(cursors.get("series", {}))      # kept only when the collector took the batch
        derived = derived_metrics(records, cfg, series)
        grouped["metrics"].extend(derived)
        for signal in ("traces", "logs", "metrics"):
            if grouped[signal]:
                failure = post(signal, payload(signal, grouped[signal], cfg), cfg)
                if failure:
                    return False, failure
        widen_tree(cursors["tree"], times)
        if derived:
            cursors["series"] = series
        entry["offset"] = end
        save_cursors(cursors)
