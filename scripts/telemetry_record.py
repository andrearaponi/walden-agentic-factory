#!/usr/bin/env python3
"""telemetry_record.py — the record of the spool: its checks and its numbers.

A module of bin/telemetry.py: it is imported, never run.
"""
import re


# ---------------------------------------------------------------- the record of the spool

def _reject(name):
    raise ValueError("constant " + name)


def parse_line(raw):
    """A record as a dict of its checked fields, or None when the line is not a valid record."""
    import json
    from decimal import Decimal
    try:
        obj = json.loads(raw.decode("utf-8"), parse_float=Decimal, parse_constant=_reject)
    except (ValueError, RecursionError):
        return None
    if not isinstance(obj, dict):
        return None
    return _check_record(obj)


def _number(value):
    from decimal import Decimal
    import math
    if isinstance(value, bool):
        return None
    if isinstance(value, int):
        try:
            float(value)
        except OverflowError:
            return None
        return value
    if isinstance(value, Decimal):
        try:
            return value if math.isfinite(float(value)) else None
        except (OverflowError, ValueError):
            return None
    return None


def _time_ns(value):
    from decimal import Decimal, localcontext
    number = _number(value)
    if number is None or number < 0:
        return None
    with localcontext() as ctx:
        ctx.prec = 100
        nanos = int(Decimal(number) * 1000000000)
    return nanos if nanos < 2 ** 64 else None


def _opt_text(obj, key):
    """(ok, value): an absent, null or empty text is absent (value None); a non-text is not ok."""
    value = obj.get(key)
    if value is None or value == "":
        return True, None
    if not isinstance(value, str):
        return False, None
    return True, value


def _hex16(value):
    if isinstance(value, str) and re.fullmatch(r"[0-9a-f]{16}", value) and set(value) != {"0"}:
        return value
    return None


def _links(value):
    """The valid span links of a list: objects with trace_id (32 hex) and span_id (16 hex), not all zero."""
    out = []
    if not isinstance(value, list):
        return out
    for item in value:
        if not isinstance(item, dict):
            continue
        trace, span = item.get("trace_id"), item.get("span_id")
        if (isinstance(trace, str) and re.fullmatch(r"[0-9a-f]{32}", trace) and set(trace) != {"0"}
                and _hex16(span)):
            out.append({"trace_id": trace, "span_id": span})
    return out


def _check_record(obj):
    version = obj.get("v")
    if version is not None and (isinstance(version, bool) or not isinstance(version, int) or version != 1):
        return None
    kind = obj.get("kind")
    if kind not in ("span", "log", "metric"):
        return None
    rec = {"kind": kind}
    for key in ("attrs", "content"):
        value = obj.get(key)
        if value is not None and not isinstance(value, dict):
            return None
        rec[key] = value or {}
    if kind in ("span", "log"):
        ok, item = _opt_text(obj, "item")
        if not ok:
            return None
        rec["item"] = item
    if kind in ("span", "metric"):
        name = obj.get("name")
        if not isinstance(name, str) or name == "":
            return None
        rec["name"] = name
    if kind == "span":
        start, end = _time_ns(obj.get("start")), _time_ns(obj.get("end"))
        if start is None or end is None or end < start:
            return None
        rec["start"], rec["end"] = start, end
        rec["span_id"] = _hex16(obj.get("span_id"))
        rec["parent_span_id"] = _hex16(obj.get("parent_span_id"))
        rec["names_parent"] = obj.get("parent_span_id") is not None
        status = obj.get("status")
        rec["status"] = status if status in ("ok", "error") else None
        ok, message = _opt_text(obj, "status_message")
        rec["status_message"] = message if ok else None
        rec["links"] = _links(obj.get("links"))
    elif kind == "log":
        moment = _time_ns(obj.get("time"))
        body = obj.get("body")
        if moment is None or not isinstance(body, str):
            return None
        rec["time"], rec["body"] = moment, body
        rec["span_id"] = _hex16(obj.get("span_id"))
        severity = obj.get("severity")
        rec["severity"] = severity if severity in ("TRACE", "DEBUG", "INFO", "WARN", "WARNING", "ERROR", "FATAL") else "INFO"
    else:
        moment = _time_ns(obj.get("time"))
        value = _number(obj.get("value"))
        if moment is None or value is None:
            return None
        ok, unit = _opt_text(obj, "unit")
        if not ok:
            return None
        rec["time"], rec["value"], rec["unit"] = moment, value, unit
    return rec


SEVERITY = {"TRACE": 1, "DEBUG": 5, "INFO": 9, "WARN": 13, "WARNING": 13, "ERROR": 17, "FATAL": 21}


def _json_default(value):
    import math
    from decimal import Decimal
    if isinstance(value, Decimal):
        number = float(value)
        return number if math.isfinite(number) else str(value)
    raise TypeError("not JSON")
