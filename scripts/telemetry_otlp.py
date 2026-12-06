#!/usr/bin/env python3
"""telemetry_otlp.py — the OTLP JSON mapping, the metrics derived from the records, and the transport.

A module of bin/telemetry.py: it is imported, never run.
"""
from telemetry_core import CAPS, MAX_TEXT, NAME, REDACTED, SOURCE, derived_span_id, trace_id
from telemetry_record import SEVERITY, _json_default, _links, _time_ns
from telemetry_session import _dec, cost_to_add


# ---------------------------------------------------------------- the OTLP JSON mapping


def any_value(name, value, cleaner):
    """(OTLP value, size) of an attribute value, or None to drop the attribute. size is the bytes of
    the text before the cut when the text was cut, else None."""
    import json
    import math
    from decimal import Decimal
    if value is None:
        return None
    if isinstance(value, bool):
        return {"boolValue": value}, None
    if isinstance(value, int):
        if -2 ** 63 <= value < 2 ** 63:
            return {"intValue": str(value)}, None
        return {"stringValue": str(value)}, None
    if isinstance(value, Decimal):
        number = float(value)
        if math.isfinite(number):
            return {"doubleValue": number}, None
        return {"stringValue": str(value)}, None
    if isinstance(value, str):
        text = value
    else:
        text = json.dumps(value, default=_json_default, ensure_ascii=False)
    if cleaner.is_secret_name(name):
        return {"stringValue": REDACTED}, None
    text, cut, size = cleaner.clean(text, CAPS.get(name, MAX_TEXT))
    return {"stringValue": text}, size if cut else None


def attribute_list(mapping, cleaner):
    """([OTLP attribute], {name: size before the cut} of the cut ones) of a dict of attribute values."""
    attributes, sizes = [], {}
    for key, value in mapping.items():
        converted = any_value(key, value, cleaner)
        if converted is None:
            continue
        attributes.append({"key": key, "value": converted[0]})
        if converted[1] is not None:
            sizes[key] = converted[1]
    return attributes, sizes


def _record_attributes(rec, cfg):
    merged = dict(rec["attrs"])
    if cfg.capture_full and rec["kind"] != "metric":
        merged.update(rec["content"])
    return attribute_list(merged, cfg.cleaner)


def _truncated(attributes, cut, sizes):
    """The attributes with the report of a cut added last: truncated, and for the cut attributes
    their names and their sizes. cut tells of another cut text, such as a body."""
    if not (cut or sizes):
        return attributes
    report = [{"key": "truncated", "value": {"boolValue": True}}]
    if sizes:
        names = sorted(sizes)
        report.append({"key": "factory.attr.truncated_fields",
                       "value": {"arrayValue": {"values": [{"stringValue": name} for name in names]}}})
        report += [{"key": "factory.attr.%s.original_bytes" % name, "value": {"intValue": str(sizes[name])}}
                   for name in names]
    keys = {added["key"] for added in report}
    return [a for a in attributes if a["key"] not in keys] + report


def to_span(rec, offset, generation, cfg):
    attributes, sizes = _record_attributes(rec, cfg)
    name, cut, _ = cfg.cleaner.clean(rec["name"])
    span = {
        "traceId": trace_id(cfg.round_id, rec["item"]),
        "spanId": rec["span_id"] or derived_span_id(SOURCE, generation, offset),
        "name": name,
        "kind": 1,
        "startTimeUnixNano": str(rec["start"]),
        "endTimeUnixNano": str(rec["end"]),
    }
    if rec["parent_span_id"]:
        span["parentSpanId"] = rec["parent_span_id"]
    status = {}
    if rec["status"] == "ok":
        status = {"code": 1}
    elif rec["status"] == "error":
        status = {"code": 2}
        if rec["status_message"]:
            message, message_cut, _ = cfg.cleaner.clean(rec["status_message"])
            status["message"] = message
            cut = cut or message_cut
    span["status"] = status
    span["attributes"] = _truncated(attributes, cut, sizes)
    links = [{"traceId": link["trace_id"], "spanId": link["span_id"]} for link in _links(rec.get("links"))]
    if links:
        span["links"] = links
    return span


def to_log(rec, cfg):
    attributes, sizes = _record_attributes(rec, cfg)
    body, body_cut, _ = cfg.cleaner.clean(rec["body"])
    severity = "WARN" if rec["severity"] == "WARNING" else rec["severity"]
    log = {
        "timeUnixNano": str(rec["time"]),
        "observedTimeUnixNano": str(rec["time"]),
        "severityText": severity,
        "severityNumber": SEVERITY[severity],
        "body": {"stringValue": body},
        "attributes": _truncated(attributes, body_cut, sizes),
        "traceId": trace_id(cfg.round_id, rec["item"]),
    }
    if rec["span_id"]:
        log["spanId"] = rec["span_id"]
    return log


def to_metric(rec, cfg):
    attributes, _ = _record_attributes(rec, cfg)
    value = rec["value"]
    point = {"timeUnixNano": str(rec["time"]), "attributes": attributes}
    if isinstance(value, int) and -2 ** 63 <= value < 2 ** 63:
        point["asInt"] = str(value)
    else:
        point["asDouble"] = float(value)
    metric = {"name": cfg.cleaner.clean(rec["name"])[0]}
    if rec["unit"]:
        metric["unit"] = cfg.cleaner.clean(rec["unit"])[0]
    metric["gauge"] = {"dataPoints": [point]}
    return metric


# ---------------------------------------------------------------- histograms and counters

# The export makes them from the lock.run spans and the factory.git.commit logs of each batch of the
# spool, so a batch sent again carries the same points. They are deltas. The times of the points of one
# series follow each other: series holds, for each, the time of its last point.

LOCK_BOUNDS = [0.1, 1, 5, 15, 30, 60, 120, 300, 600, 900, 1800, 3600]
LOCK_HISTOGRAMS = (("factory.lock.wait.duration", "wait_ms"), ("factory.lock.held.duration", "hold_ms"))
CODE_COUNTERS = (("factory.code.lines_added", "factory.git.lines_added", "{line}"),
                 ("factory.code.lines_deleted", "factory.git.lines_deleted", "{line}"),
                 ("factory.code.files_changed", "factory.git.files_changed", "{file}"))


def _by_attributes(observations):
    """[(attributes, [(start, end, value)])] of the observations (attributes, start, end, value)."""
    import json
    groups = {}
    for attributes, start, end, value in observations:
        key = json.dumps(attributes, sort_keys=True)
        groups.setdefault(key, (attributes, []))[1].append((start, end, value))
    return [groups[key] for key in sorted(groups)]


def _point_times(series, name, attributes, group):
    """The times of the next point of a series, which it records in series. The point starts where the
    last one ended, or, for the first, at the earliest start of its observations; its time is their
    latest end, and never its start."""
    import json
    key = name + " " + json.dumps(dict((a["key"], a["value"]) for a in attributes), sort_keys=True)
    start = series[key] if key in series else min(observation[0] for observation in group)
    series[key] = max(max(observation[1] for observation in group), start + 1000000)
    return {"startTimeUnixNano": str(start), "timeUnixNano": str(series[key])}


def histogram_metric(name, unit, bounds, observations, series):
    """A delta histogram of the observations, one point per set of attributes; None with none. A value
    is in the first bucket whose bound is not below it."""
    import bisect
    points = []
    for attributes, group in _by_attributes(observations):
        values = [observation[2] for observation in group]
        counts = [0] * (len(bounds) + 1)
        for value in values:
            counts[bisect.bisect_left(bounds, value)] += 1
        point = _point_times(series, name, attributes, group)
        point.update({"count": str(len(values)), "sum": sum(values), "min": min(values), "max": max(values),
                      "bucketCounts": [str(c) for c in counts], "explicitBounds": bounds, "attributes": attributes})
        points.append(point)
    if not points:
        return None
    return {"name": name, "unit": unit, "histogram": {"aggregationTemporality": 1, "dataPoints": points}}


def sum_metric(name, unit, observations, series, value_key="asInt"):
    """A monotonic delta sum of the observations, one point per set of attributes; None with none.
    value_key is "asDouble" for observations that are not integers."""
    points = []
    for attributes, group in _by_attributes(observations):
        point = _point_times(series, name, attributes, group)
        total = sum(observation[2] for observation in group)
        point.update({value_key: str(total) if value_key == "asInt" else float(total), "attributes": attributes})
        points.append(point)
    if not points:
        return None
    return {"name": name, "unit": unit,
            "sum": {"aggregationTemporality": 1, "isMonotonic": True, "dataPoints": points}}


def _amount(value):
    """An attribute that can be observed: an integer below 2^63, never below 0; else None."""
    if isinstance(value, bool) or not isinstance(value, int) or value >= 2 ** 63:
        return None
    return max(value, 0)


def _point_attributes(rec, cfg, names):
    """The attributes of the points of a record: the named ones, its item and its agent, when it has them."""
    values = dict((name, rec["attrs"].get(name)) for name in names)
    values["factory.item.id"] = rec["item"]
    values["agent.name"] = rec["attrs"].get("agent.name")
    return attribute_list(dict((k, v) for k, v in values.items() if v != ""), cfg.cleaner)[0]


def derived_metrics(records, cfg, series):
    """The metrics made from the records of a batch; series gets the times of their points."""
    observed = dict((name, []) for name, _ in LOCK_HISTOGRAMS)
    observed.update((name, []) for name, _, _ in CODE_COUNTERS)
    for rec in records:
        if rec["kind"] == "span" and rec["name"] == "lock.run":
            attributes = _point_attributes(rec, cfg, ("lock.resource", "lock.outcome"))
            for name, field in LOCK_HISTOGRAMS:
                milliseconds = _amount(rec["attrs"].get(field))
                if milliseconds is not None:
                    observed[name].append((attributes, rec["start"], rec["end"], milliseconds / 1000))
        elif rec["kind"] == "log" and rec["attrs"].get("event.name") == "factory.git.commit":
            attributes = _point_attributes(rec, cfg, ())
            for name, field, _ in CODE_COUNTERS:
                amount = _amount(rec["attrs"].get(field))
                if amount is not None:
                    observed[name].append((attributes, rec["time"], rec["time"], amount))
    metrics = [histogram_metric(name, "s", LOCK_BOUNDS, observed[name], series) for name, _ in LOCK_HISTOGRAMS]
    metrics += [sum_metric(name, unit, observed[name], series) for name, _, unit in CODE_COUNTERS]
    return [metric for metric in metrics if metric is not None]


# ---------------------------------------------------------------- the metrics of the responses

# The export makes them from the gen_ai.chat records of each batch of a session file, as it makes
# the ones above from the spool. The bounds are those of the OpenTelemetry semantic conventions for
# the client metrics of generative AI.

TOKEN_BOUNDS = [1, 4, 16, 64, 256, 1024, 4096, 16384, 65536, 262144, 1048576, 4194304, 16777216, 67108864]
DURATION_BOUNDS = [0.01, 0.02, 0.04, 0.08, 0.16, 0.32, 0.64, 1.28, 2.56, 5.12, 10.24, 20.48, 40.96, 81.92]
TOKEN_TYPES = (("input", "gen_ai.usage.input_tokens"), ("output", "gen_ai.usage.output_tokens"),
               ("cache_read", "gen_ai.usage.cache_read.input_tokens"),
               ("cache_creation", "gen_ai.usage.cache_creation.input_tokens"))


def cost_record(state):
    """The observation of factory.cost.usd for the recorded cost of an ended Claude Code session
    that it does not have yet, in the shape of a record; None when there is none."""
    amount = cost_to_add(state)
    when = None if amount is None else _time_ns(_dec(state["time"]))
    if when is None:
        return None
    return {"name": "cost-state", "item": (state["last"] or {}).get("item"), "start": when, "end": when,
            "attrs": {"gen_ai.provider.name": "anthropic", "agent.name": state["agent"],
                      "factory.cost.estimated_usd": amount}}


def response_metrics(records, cost, cfg, series):
    """The metrics of the responses of a batch of session records, and of cost, a cost_record or
    None; series gets the times of their points."""
    from decimal import Decimal
    tokens, durations, costs = [], [], []
    for rec in records:
        if rec["name"] != "gen_ai.chat":
            continue
        attributes = _point_attributes(rec, cfg, ("gen_ai.operation.name", "gen_ai.provider.name",
                                                  "gen_ai.request.model"))
        for kind, field in TOKEN_TYPES:
            amount = _amount(rec["attrs"].get(field))
            if amount is not None:
                # Not cleaned: the value is a literal of this code, and the rule of secret names would redact
                # it by its name, which would merge the series of the four types into one.
                typed = attributes + [{"key": "gen_ai.token.type", "value": {"stringValue": kind}}]
                tokens.append((typed, rec["start"], rec["end"], amount))
        durations.append((attributes, rec["start"], rec["end"], max(rec["end"] - rec["start"], 0) / 1e9))
    for rec in [r for r in records if r["name"] == "gen_ai.chat"] + ([cost] if cost else []):
        amount = rec["attrs"].get("factory.cost.estimated_usd")
        if isinstance(amount, (int, Decimal)):
            attributes = _point_attributes(rec, cfg, ("gen_ai.provider.name", "gen_ai.request.model"))
            costs.append((attributes, rec["start"], rec["end"], max(amount, 0)))     # the sum is monotonic
    metrics = [histogram_metric("gen_ai.client.token.usage", "{token}", TOKEN_BOUNDS, tokens, series),
               histogram_metric("gen_ai.client.operation.duration", "s", DURATION_BOUNDS, durations, series),
               sum_metric("factory.cost.usd", "{USD}", costs, series, "asDouble")]
    return [metric for metric in metrics if metric is not None]


def payload(signal, items, cfg):
    resource = {"attributes": cfg.resource}
    scope = {"name": NAME}
    if signal == "traces":
        return {"resourceSpans": [{"resource": resource, "scopeSpans": [{"scope": scope, "spans": items}]}]}
    if signal == "logs":
        return {"resourceLogs": [{"resource": resource, "scopeLogs": [{"scope": scope, "logRecords": items}]}]}
    return {"resourceMetrics": [{"resource": resource, "scopeMetrics": [{"scope": scope, "metrics": items}]}]}


# ---------------------------------------------------------------- transport

def describe_error(error):
    import socket
    import urllib.error
    reason = error.reason if isinstance(error, urllib.error.URLError) else error
    if isinstance(reason, (socket.timeout, TimeoutError)):
        return None
    if isinstance(reason, OSError) and reason.strerror:
        return reason.strerror.lower()
    return str(reason) or type(reason).__name__


def post(signal, body, cfg):
    """None when the collector answered 2xx, else a one-line detail. Nothing of the headers or
    the body goes in the detail."""
    import gzip
    import json
    import urllib.error
    import urllib.request

    class NoRedirect(urllib.request.HTTPRedirectHandler):
        def redirect_request(self, *args, **kwargs):
            return None

    headers = {"Content-Type": "application/json"}
    try:
        data = json.dumps(body, separators=(",", ":"), allow_nan=False).encode("utf-8")
        if cfg.gzip:
            data = gzip.compress(data, mtime=0)
            headers["Content-Encoding"] = "gzip"
        for key, value in cfg.headers:
            headers[key] = value
        if cfg.basic is not None and not any(k.lower() == "authorization" for k in headers):
            import base64
            token = base64.b64encode(("%s:%s" % cfg.basic).encode("utf-8")).decode("ascii")
            headers["Authorization"] = "Basic " + token
        request = urllib.request.Request(cfg.url(signal), data=data, method="POST")
        for key, value in headers.items():
            request.add_header(key, value)
        opener = urllib.request.build_opener(NoRedirect)
        with opener.open(request, timeout=cfg.timeout_ms / 1000.0) as response:
            response.read(65536)
            status = response.status
    except urllib.error.HTTPError as error:
        error.close()
        return "%s: HTTP %d" % (signal, error.code)
    except Exception as error:  # noqa: BLE001 - every failure of a request is one detail
        text = describe_error(error)
        if text is None:
            return "%s: timed out after %d ms" % (signal, cfg.timeout_ms)
        return "%s: %s" % (signal, text)
    if 200 <= status < 300:
        return None
    return "%s: HTTP %d" % (signal, status)
