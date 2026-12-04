#!/usr/bin/env python3
"""telemetry.py — export the events of a factory as OpenTelemetry traces, logs and metrics.

  bin/telemetry.py --once
  bin/telemetry.py --daemon [--interval SECONDS] [--sample-interval SECONDS]
  bin/telemetry.py --sample
  bin/telemetry.py --stop
  bin/telemetry.py --status

The scripts of a factory append one JSON line per event to the spool, state/telemetry/events.jsonl.
This script reads the spool from its cursor and sends what it read to an OTLP/HTTP collector, as
JSON, to <endpoint>/v1/traces, /v1/logs and /v1/metrics. The cursor, in state/telemetry/cursors.json,
moves only when the collector answered 2xx to every request of the pass, so a record that was
refused is sent again, with the same identifiers.

--sample reads the state of the factory once, a sample, and appends its records to the spool: the
gauges of bin/status.py --json, a span for each phase an item left, and a log for each new question,
decision, finding, signal and Attention line of the boards. It sends nothing; the export does. The
daemon takes a sample when it starts and every --sample-interval seconds (default 60). The sampler
state is state/telemetry/lifecycle.json, and state/telemetry/sample.lock lets one sample run at a time.

Settings are the standard OpenTelemetry variables, read from the environment, or else from
factory.env: OTEL_EXPORTER_OTLP_ENDPOINT, OTEL_EXPORTER_OTLP_HEADERS,
OTEL_EXPORTER_OTLP_COMPRESSION (gzip, or none), OTEL_EXPORTER_OTLP_TIMEOUT (milliseconds),
OTEL_SERVICE_NAME, OTEL_RESOURCE_ATTRIBUTES, OTEL_SDK_DISABLED, and FACTORY_OTEL_CAPTURE
(metadata, the default, or full: the content of a record is exported only then). Without an
endpoint, or with OTEL_SDK_DISABLED=true, the script does nothing and writes nothing.

Every text that leaves the machine is cleaned: the path of the factory becomes <factory> and the
home becomes ~, secrets become [REDACTED], and a text over 64 KB is cut (truncated=true).

The record of the spool, version 1 (one JSON object per line, ended by a newline; times are
seconds since the Unix epoch, as JSON numbers):
  kind     span | log | metric                                   (required)
  v        1, or absent
  name     text                                                  (span, metric; required)
  start, end   times, end not before start                       (span; required)
  time     time                                                  (log, metric; required)
  item     the item of the round, such as A; absent: the round   (span, log)
  span_id, parent_span_id   16 lowercase hex, not all zero       (span; log: span_id)
  status   ok | error; status_message                            (span)
  severity TRACE DEBUG INFO WARN WARNING ERROR FATAL             (log)
  body     text                                                  (log; required)
  value    number, unit text                                     (metric; required, gauge)
  attrs    object of attributes                                  (all)
  content  object of attributes, exported only in full capture   (span, log)
Standard library only, Python 3.9 or later.
"""
import os
import re
import shlex
import sys
import time

NAME = "walden-agentic-factory"
ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
REAL = os.path.realpath(ROOT)
STATE = os.path.join(ROOT, "state", "telemetry")
SOURCE = "events.jsonl"
REDACTED = "[REDACTED]"
MAX_TEXT = 65536
BATCH_RECORDS = 500
BATCH_BYTES = 4 * 1024 * 1024
SETTINGS = ("OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_HEADERS",
            "OTEL_EXPORTER_OTLP_COMPRESSION", "OTEL_EXPORTER_OTLP_TIMEOUT",
            "OTEL_SERVICE_NAME", "OTEL_RESOURCE_ATTRIBUTES", "OTEL_SDK_DISABLED",
            "FACTORY_OTEL_CAPTURE")
USAGE = """usage: bin/telemetry.py --once
       bin/telemetry.py --daemon [--interval SECONDS] [--sample-interval SECONDS]
       bin/telemetry.py --sample
       bin/telemetry.py --stop
       bin/telemetry.py --status
Sends the events of state/telemetry/events.jsonl to the OTLP/HTTP collector of
OTEL_EXPORTER_OTLP_ENDPOINT. --once makes one pass, --daemon keeps passing every
SECONDS (default 5) in the background and takes a sample at its start and every
--sample-interval SECONDS (default 60), --sample appends one sample of the factory to the
spool without sending it, --stop ends the daemon, --status tells the state."""


class Fatal(Exception):
    """A failure to report in one line, with exit status 1."""


# ---------------------------------------------------------------- settings

def read_env_file():
    """The last value that each NAME=... line of factory.env gives, read as scripts/status.py does."""
    values = {}
    try:
        with open(os.path.join(ROOT, "factory.env"), encoding="utf-8") as handle:
            for line in handle:
                match = re.match(r"^\s*([A-Za-z_][A-Za-z0-9_]*)=(.*)$", line)
                if not match:
                    continue
                try:
                    parts = shlex.split(match.group(2), comments=True)
                except ValueError:
                    parts = []
                values[match.group(1)] = parts[0] if parts else ""
    except OSError:
        pass
    return values


def read_settings(environ):
    """The eight settings: the environment wins, even when empty; then factory.env; then ''."""
    file_values = read_env_file()
    result = {}
    for name in SETTINGS:
        if name in environ:
            result[name] = environ[name]
        else:
            result[name] = file_values.get(name, "")
    result["ROUND"] = file_values.get("ROUND", "")
    return result


def disabled_reason(settings):
    """None when telemetry is enabled, else a short reason."""
    if settings["OTEL_SDK_DISABLED"].strip().lower() == "true":
        return "OTEL_SDK_DISABLED is true"
    if settings["OTEL_EXPORTER_OTLP_ENDPOINT"].strip() == "":
        return "OTEL_EXPORTER_OTLP_ENDPOINT is not set"
    return None


def parse_pairs(text):
    from urllib.parse import unquote
    pairs = []
    for part in text.split(","):
        key, sep, value = part.partition("=")
        if not sep:
            continue
        key, value = unquote(key.strip()), unquote(value.strip())
        if key:
            pairs.append((key, value))
    return pairs


class Config:
    """What an export pass needs, built once from the settings of an enabled run."""

    def __init__(self, settings):
        from urllib.parse import unquote, urlsplit, urlunsplit
        self.settings = settings
        self.capture_full = settings["FACTORY_OTEL_CAPTURE"] == "full"
        self.gzip = settings["OTEL_EXPORTER_OTLP_COMPRESSION"].strip().lower() != "none"
        raw_timeout = settings["OTEL_EXPORTER_OTLP_TIMEOUT"].strip()
        self.timeout_ms = int(raw_timeout) if raw_timeout.isdigit() and int(raw_timeout) > 0 else 10000
        self.headers = parse_pairs(settings["OTEL_EXPORTER_OTLP_HEADERS"])
        self.round_name = settings["ROUND"]
        self.round_id = round_id(self.round_name)

        endpoint = settings["OTEL_EXPORTER_OTLP_ENDPOINT"].strip()
        self.endpoint_error = None
        self.shown_endpoint = ""
        self.base = None
        self.basic = None
        password = None
        try:
            parts = urlsplit(endpoint)
            host_part = parts.netloc.rpartition("@")[2]
            if parts.scheme.lower() not in ("http", "https"):
                self.endpoint_error = "endpoint: scheme must be http or https"
            userinfo = parts.netloc.rpartition("@")[0] if "@" in parts.netloc else None
            if userinfo is not None:
                user, _, password = userinfo.partition(":")
                user, password = unquote(user), unquote(password)
                self.basic = (user, password)
            self.shown_endpoint = "%s://%s%s" % (parts.scheme.lower(), host_part, parts.path)
            self.base = (parts.scheme.lower(), host_part, parts.path.rstrip("/"), parts.query)
            self._unsplit = urlunsplit
        except ValueError:
            self.endpoint_error = "endpoint: not a valid URL"

        values = [value for _, value in self.headers]
        if password:
            values.append(password)
        self.secret_values = sorted({v for v in values if len(v) >= 8}, key=lambda v: (-len(v), v))
        self.cleaner = Cleaner(self.secret_values)
        _CLEANER[:] = [self.cleaner]    # what the script prints and writes is cleaned with them too

        self.service_name = settings["OTEL_SERVICE_NAME"].strip()
        self.resource_pairs = parse_pairs(settings["OTEL_RESOURCE_ATTRIBUTES"])
        self.resource = self._build_resource()

    def url(self, signal):
        scheme, host_part, path, query = self.base
        return self._unsplit((scheme, host_part, path + "/v1/" + signal, query, ""))

    def _build_resource(self):
        merged = {"service.name": (NAME, False)}
        for key, value in self.resource_pairs:
            merged[key] = (value, True)
        if self.service_name:
            merged["service.name"] = (self.service_name, True)
        merged["factory.round.id"] = (self.round_id, False)
        if self.round_name:
            merged["factory.round.name"] = (self.round_name, True)
        attributes = []
        for key, (value, dirty) in merged.items():
            if dirty:
                if self.cleaner.is_secret_name(key):
                    value = REDACTED
                else:
                    value = self.cleaner.clean(value)[0]
            attributes.append({"key": key, "value": {"stringValue": value}})
        return attributes


# ---------------------------------------------------------------- identifiers

def sha(text, size):
    import hashlib
    value = hashlib.sha256(text.encode("utf-8", "surrogatepass")).hexdigest()[:size]
    if set(value) == {"0"}:
        value = value[:-1] + "1"
    return value


def round_id(round_name):
    return sha("walden-agentic-factory/round\0" + REAL + "\0" + round_name, 16)


def trace_id(rid, item):
    if item:
        return sha("trace\0" + rid + "\0" + item, 32)
    return sha("trace\0" + rid, 32)


def derived_span_id(source, generation, offset):
    return sha("span\0%s\0%d\0%d" % (source, generation, offset), 16)


# ---------------------------------------------------------------- cleaning a text

_KEY_WORD = r"(?:password|passwd|secret|authorization|api_key|apikey|api-key|token(?![A-Za-z]))"
_KEY = r"[A-Za-z0-9_.\-]*" + _KEY_WORD + r"[A-Za-z0-9_.\-]*"
SECRET_NAME = re.compile("^" + _KEY + "$", re.I)
KEY_VALUE = re.compile(r"(?<![A-Za-z0-9])" + _KEY + r"[\"']?[ \t]*[=:][ \t]*", re.I)
UNQUOTED = re.compile(r"(?:(?:Basic|Bearer|Token|Digest)[ \t]+)?(?:\[REDACTED\]|[^\s,;&\"'}\)\]])+", re.I)
LONE_SURROGATE = re.compile("[\ud800-\udfff]")
PEM = re.compile(r"-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY-----.*?(?:-----END (?:[A-Z0-9]+ )*PRIVATE KEY-----|\Z)", re.S)
BEARER = re.compile(r"\b(Bearer[ \t]+)[A-Za-z0-9._~+/=\-]+", re.I)
TOKENS = (re.compile(r"gh[pousr]_[A-Za-z0-9]{20,}"),
          re.compile(r"github_pat_[A-Za-z0-9_]{20,}"),
          re.compile(r"sk-[A-Za-z0-9_\-]{16,}"))


def redact_key_values(text):
    """The value after a secret key becomes [REDACTED]; quotes around it stay."""
    out, pos = [], 0
    while True:
        match = KEY_VALUE.search(text, pos)
        if not match:
            break
        start = match.end()
        if start < len(text) and text[start] in "\"'":
            quote = text[start]
            end = text.find(quote, start + 1)
            if end < 0:
                end = len(text)
            if end > start + 1:
                out.append(text[pos:start + 1] + REDACTED)
                pos = end
            else:
                out.append(text[pos:end])
                pos = end
            continue
        value = UNQUOTED.match(text, start)
        if not value or value.group(0) == REDACTED:
            out.append(text[pos:match.end()])
            pos = match.end()
            continue
        out.append(text[pos:start] + REDACTED)
        pos = value.end()
    out.append(text[pos:])
    return "".join(out)


class Cleaner:
    """Steps 1 and 2 of the design on a text (paths, secrets), and step 3 (size) with clean()."""

    def __init__(self, secret_values):
        self.secret_values = secret_values
        factory_paths, home_paths = set(), set()
        for path in (ROOT, REAL):
            if path and path != "/":
                factory_paths.add(path.rstrip("/") or path)
        home = os.environ.get("HOME", "")
        for path in (home, os.path.realpath(home) if home else ""):
            path = path.rstrip("/")
            if path:
                home_paths.add(path)
        self.paths = [(self._path_re(p), "<factory>") for p in sorted(factory_paths, key=lambda p: (-len(p), p))]
        self.paths += [(self._path_re(p), "~") for p in sorted(home_paths, key=lambda p: (-len(p), p))]

    @staticmethod
    def _path_re(path):
        return re.compile(re.escape(path) + r"(?![A-Za-z0-9._\-])")

    @staticmethod
    def is_secret_name(name):
        return SECRET_NAME.match(name) is not None

    def basic(self, text):
        text = LONE_SURROGATE.sub("\ufffd", text)
        for pattern, replacement in self.paths:
            text = pattern.sub(replacement, text)
        text = PEM.sub(REDACTED, text)
        text = redact_key_values(text)
        text = BEARER.sub(lambda m: m.group(1) + REDACTED, text)
        for pattern in TOKENS:
            text = pattern.sub(REDACTED, text)
        for value in self.secret_values:
            text = text.replace(value, REDACTED)
        return text

    def clean(self, text):
        """(text, cut): redacted first, then cut to 65536 bytes at a character boundary."""
        text = self.basic(text)
        raw = text.encode("utf-8")
        if len(raw) > MAX_TEXT:
            return raw[:MAX_TEXT].decode("utf-8", errors="ignore"), True
        return text, False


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
        status = obj.get("status")
        rec["status"] = status if status in ("ok", "error") else None
        ok, message = _opt_text(obj, "status_message")
        rec["status_message"] = message if ok else None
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


# ---------------------------------------------------------------- the OTLP JSON mapping

SEVERITY = {"TRACE": 1, "DEBUG": 5, "INFO": 9, "WARN": 13, "WARNING": 13, "ERROR": 17, "FATAL": 21}


def _json_default(value):
    import math
    from decimal import Decimal
    if isinstance(value, Decimal):
        number = float(value)
        return number if math.isfinite(number) else str(value)
    raise TypeError("not JSON")


def any_value(name, value, cleaner):
    """(OTLP value, cut) of an attribute value, or None to drop the attribute."""
    import json
    import math
    from decimal import Decimal
    if value is None:
        return None
    if isinstance(value, bool):
        return {"boolValue": value}, False
    if isinstance(value, int):
        if -2 ** 63 <= value < 2 ** 63:
            return {"intValue": str(value)}, False
        return {"stringValue": str(value)}, False
    if isinstance(value, Decimal):
        number = float(value)
        if math.isfinite(number):
            return {"doubleValue": number}, False
        return {"stringValue": str(value)}, False
    if isinstance(value, str):
        text = value
    else:
        text = json.dumps(value, default=_json_default, ensure_ascii=False)
    if cleaner.is_secret_name(name):
        return {"stringValue": REDACTED}, False
    text, cut = cleaner.clean(text)
    return {"stringValue": text}, cut


def attribute_list(mapping, cleaner):
    """([OTLP attribute], cut) of a dict of attribute values."""
    attributes, cut = [], False
    for key, value in mapping.items():
        converted = any_value(key, value, cleaner)
        if converted is None:
            continue
        attributes.append({"key": key, "value": converted[0]})
        cut = cut or converted[1]
    return attributes, cut


def _record_attributes(rec, cfg):
    merged = dict(rec["attrs"])
    if cfg.capture_full and rec["kind"] != "metric":
        merged.update(rec["content"])
    return attribute_list(merged, cfg.cleaner)


def _truncated(attributes, cut):
    if cut:
        attributes = [a for a in attributes if a["key"] != "truncated"]
        attributes.append({"key": "truncated", "value": {"boolValue": True}})
    return attributes


def to_span(rec, offset, generation, cfg):
    attributes, cut = _record_attributes(rec, cfg)
    name, name_cut = cfg.cleaner.clean(rec["name"])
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
            message, message_cut = cfg.cleaner.clean(rec["status_message"])
            status["message"] = message
            cut = cut or message_cut
    span["status"] = status
    span["attributes"] = _truncated(attributes, cut or name_cut)
    return span


def to_log(rec, cfg):
    attributes, cut = _record_attributes(rec, cfg)
    body, body_cut = cfg.cleaner.clean(rec["body"])
    severity = "WARN" if rec["severity"] == "WARNING" else rec["severity"]
    log = {
        "timeUnixNano": str(rec["time"]),
        "observedTimeUnixNano": str(rec["time"]),
        "severityText": severity,
        "severityNumber": SEVERITY[severity],
        "body": {"stringValue": body},
        "attributes": _truncated(attributes, cut or body_cut),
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


# ---------------------------------------------------------------- state files

def say(message, stream=None):
    """One line, cleaned of paths and secrets."""
    stream = stream or sys.stdout
    stream.write(_basic_cleaner().basic(message) + "\n")
    stream.flush()


_CLEANER = []


def _basic_cleaner():
    if not _CLEANER:
        _CLEANER.append(Cleaner([]))
    return _CLEANER[0]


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


# ---------------------------------------------------------------- an export pass

def export_pass(cfg):
    """One pass over the spool. (True, "ok") or (False, detail). The cursor moves only when
    every request of a batch got a 2xx answer."""
    import fcntl
    ensure_state()
    try:
        lock = os.open(state_path("export.lock"), os.O_RDWR | os.O_CREAT, 0o644)
    except OSError as error:
        raise Fatal("cannot write state/telemetry: %s" % (error.strerror or "error"))
    try:
        fcntl.flock(lock, fcntl.LOCK_EX)
        result = _export_locked(cfg)
        write_last(*result)
        return result
    finally:
        os.close(lock)


def _export_locked(cfg):
    if cfg.endpoint_error:
        return False, cfg.endpoint_error
    cursors = load_cursors(True)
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
        for offset, line in lines:
            rec = parse_line(line)
            if rec is None:
                continue
            if rec["kind"] == "span":
                grouped["traces"].append(to_span(rec, offset, entry["generation"], cfg))
            elif rec["kind"] == "log":
                grouped["logs"].append(to_log(rec, cfg))
            else:
                grouped["metrics"].append(to_metric(rec, cfg))
        for signal in ("traces", "logs", "metrics"):
            if grouped[signal]:
                failure = post(signal, payload(signal, grouped[signal], cfg), cfg)
                if failure:
                    return False, failure
        entry["offset"] = end
        save_cursors(cursors)


# ---------------------------------------------------------------- locks and the daemon

def try_lock(name, create):
    """The descriptor of the lock when it was taken; None when someone holds it; FileNotFoundError
    when it does not exist and create is false."""
    import fcntl
    flags = (os.O_RDWR | os.O_CREAT) if create else os.O_RDONLY
    fd = os.open(state_path(name), flags, 0o644)
    try:
        fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except OSError:
        os.close(fd)
        return None
    return fd


def read_pid():
    try:
        with open(state_path("daemon.pid"), encoding="utf-8") as handle:
            text = handle.read().strip()
    except OSError:
        return None
    return int(text) if text.isdigit() and int(text) > 0 else None


def remove_pid_file(only_pid=None):
    if only_pid is not None and read_pid() != only_pid:
        return
    try:
        os.unlink(state_path("daemon.pid"))
    except OSError:
        pass


def daemon_running():
    """True when a daemon of this factory holds daemon.lock. Creates nothing."""
    try:
        fd = try_lock("daemon.lock", False)
    except FileNotFoundError:
        return False
    except OSError:
        return False
    if fd is None:
        return True
    os.close(fd)
    return False


def run_once(cfg):
    ok, detail = export_pass(cfg)
    if ok:
        return 0
    say("telemetry: " + detail, sys.stderr)
    return 1


def daemon_loop(cfg, interval, sample_interval):
    import signal
    ensure_state()
    try:
        fd = try_lock("daemon.lock", True)
    except OSError as error:
        raise Fatal("cannot write state/telemetry: %s" % (error.strerror or "error"))
    if fd is None:
        return 0

    def stop(signum, frame):
        raise SystemExit(0)

    signal.signal(signal.SIGTERM, stop)
    me = os.getpid()
    try:
        write_whole("daemon.pid", "%d\n" % me)
        last, last_sample = None, None
        next_sample = time.monotonic()
        while True:
            if time.monotonic() >= next_sample:
                began = time.monotonic()
                try:
                    ok, detail, _count = sample()
                    detail = "bin/status.py --json failed (%s)" % detail
                except Exception as error:  # noqa: BLE001 - never BaseException: SIGTERM must end the daemon
                    ok, detail = False, str(error)
                next_sample = began + sample_interval
                if ok != last_sample:
                    say("%s %s" % (time.strftime("%Y-%m-%d %H:%M:%S"), "sample ok" if ok else "sample failed: " + detail))
                    last_sample = ok
            try:
                ok, detail = export_pass(cfg)
            except (Fatal, OSError) as error:
                ok, detail = False, str(error)
            if ok != last:
                say("%s %s" % (time.strftime("%Y-%m-%d %H:%M:%S"), "export ok" if ok else "export failed: " + detail))
                last = ok
            time.sleep(min(interval, max(0.0, next_sample - time.monotonic())))
    finally:
        remove_pid_file(me)
        os.close(fd)


def start_daemon(interval, sample_interval):
    import subprocess
    ensure_state()
    try:
        fd = try_lock("daemon.lock", True)
    except OSError as error:
        raise Fatal("cannot write state/telemetry: %s" % (error.strerror or "error"))
    if fd is None:
        pid = read_pid()
        say("telemetry: a daemon runs (pid %s)" % (pid if pid else "unknown"))
        return 0
    import fcntl
    fcntl.flock(fd, fcntl.LOCK_UN)
    os.close(fd)
    try:
        log = open(state_path("daemon.log"), "ab")
    except OSError as error:
        raise Fatal("cannot write state/telemetry: %s" % (error.strerror or "error"))
    try:
        child = subprocess.Popen(
            [sys.executable, "-B", os.path.abspath(__file__), "--daemon-loop", "--interval", repr(interval),
             "--sample-interval", repr(sample_interval)],
            stdin=subprocess.DEVNULL, stdout=log, stderr=subprocess.STDOUT, start_new_session=True)
    except OSError:
        log.close()
        raise Fatal("daemon did not start (see state/telemetry/daemon.log)")
    log.close()
    deadline = time.time() + 10
    while time.time() < deadline:
        if read_pid() == child.pid:
            say("telemetry: daemon started (pid %d)" % child.pid)
            return 0
        code = child.poll()
        if code is not None:
            if code == 0 and daemon_running():
                pid = read_pid()
                say("telemetry: a daemon runs (pid %s)" % (pid if pid else "unknown"))
                return 0
            break
        time.sleep(0.05)
    if child.poll() is None:
        child.terminate()
        try:
            child.wait(timeout=5)
        except Exception:  # noqa: BLE001
            child.kill()
    raise Fatal("daemon did not start (see state/telemetry/daemon.log)")


def _signal_pid(pid, number):
    try:
        os.kill(pid, number)
    except ProcessLookupError:
        pass


def _wait_for_lock(seconds):
    """The descriptor of daemon.lock once it can be taken, within the seconds; else None."""
    deadline = time.time() + seconds
    while True:
        fd = try_lock("daemon.lock", False)
        if fd is not None:
            return fd
        if time.time() >= deadline:
            return None
        time.sleep(0.05)


def stop_daemon(timeout_ms):
    import signal
    try:
        fd = try_lock("daemon.lock", False)
    except FileNotFoundError:
        say("telemetry: no daemon runs")
        return 0
    if fd is not None:
        remove_pid_file()
        os.close(fd)
        say("telemetry: no daemon runs")
        return 0
    pid = read_pid()
    if pid is None:
        raise Fatal("a daemon holds state/telemetry/daemon.lock but its pid is unknown")
    _signal_pid(pid, signal.SIGTERM)
    fd = _wait_for_lock(timeout_ms / 1000.0 + 5)
    if fd is None:
        _signal_pid(pid, signal.SIGKILL)
        fd = _wait_for_lock(5)
    if fd is None:
        raise Fatal("daemon (pid %d) did not stop" % pid)
    remove_pid_file()
    os.close(fd)
    say("telemetry: daemon stopped (pid %d)" % pid)
    return 0


def show_status(cfg):
    import json
    say("telemetry: enabled")
    say("endpoint: " + cfg.shown_endpoint)
    say("capture: " + ("full" if cfg.capture_full else "metadata"))
    if daemon_running():
        pid = read_pid()
        say("daemon: running (pid %s)" % (pid if pid else "unknown"))
    else:
        say("daemon: not running")
    try:
        size = os.stat(state_path(SOURCE)).st_size
    except OSError:
        size = 0
    try:
        offset = load_cursors(False)["sources"].get(SOURCE, {}).get("offset", 0)
    except OSError:
        offset = 0
    pending = size - offset if offset <= size else size
    say("pending: %s %d bytes" % (SOURCE, pending))
    last = "never"
    try:
        with open(state_path("last.json"), encoding="utf-8") as handle:
            data = json.load(handle)
        moment = time.strftime("%Y-%m-%d %H:%M:%S", time.localtime(float(data["time"])))
        last = moment + (" ok" if data.get("ok") else " failed (%s)" % data.get("detail", ""))
    except (OSError, ValueError, KeyError, TypeError):
        pass
    say("last export: " + last)
    return 0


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


def build_record(argv):
    """The spool record of `--emit span|log <name> field...`."""
    kind, name, fields = argv[0], argv[1], argv[2:]
    if kind not in ("span", "log") or not name:
        raise BadField(" ".join(argv[:2]))
    allowed = ("start", "end", "id", "status", "item-of") if kind == "span" else ("id", "severity", "body", "item-of")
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


# ---------------------------------------------------------------- the sampler

STATUS_SECONDS = 60
PHASES = ("queued", "preparation", "reproduction", "spec", "round 0", "implementation", "review", "delta",
          "ready", "integrated", "delivered", "merged", "done", "dropped")
UNITS = {"factory.items": "{item}", "factory.agents": "{agent}", "factory.questions.blocking": "{question}",
         "factory.questions.non_blocking": "{question}", "factory.lock.held_seconds": "s",
         "factory.disk.free_gb": "GBy", "factory.attention.count": "{line}"}
QUESTION = re.compile(r"^- \*\*(.+?)\*\*\s*(?:\((\d{4}-\d{2}-\d{2} \d{2}:\d{2})(?:,\s*([^)]*))?\))?\s*[—–-]?\s*(.*)$")
DECISION = re.compile(r"^- (\d{4}-\d{2}-\d{2} \d{2}:\d{2})\s*[—–-]?\s*(.*)$")
DECISION_QUESTION = re.compile(r"^question\s+\**([A-Za-z0-9._-]+)", re.I)
DECISION_ASKED = re.compile(r"\(asked (\d{4}-\d{2}-\d{2} \d{2}:\d{2})\)")
DECISION_MARK = re.compile(r"\((as recommended|changed)\)[\s.]*$", re.I)
SIGNAL = re.compile(r"^- (\d{4}-\d{2}-\d{2} \d{2}:\d{2}) · ")


def phase_of(cell):
    """The phase that a Phase cell starts with, written with _ in place of a space; else other."""
    text = re.sub(r"\s+", " ", re.sub(r"[*`_]", "", str(cell))).strip().lower()
    for phase in PHASES:
        if text.startswith(phase):
            return phase.replace(" ", "_")
    return "other"


def board_time(text):
    """A time of a board, YYYY-MM-DD HH:MM, as local time in seconds since the epoch; None when it
    does not parse."""
    try:
        return time.mktime(time.strptime(text, "%Y-%m-%d %H:%M"))
    except (ValueError, OverflowError, TypeError):
        return None


def line_key(text):
    import hashlib
    return hashlib.sha256(text.encode("utf-8", "surrogatepass")).hexdigest()[:32]


def board_sections(lines):
    """Lines grouped by '## heading' and '## heading / ### heading', in lowercase, as status.py does."""
    out, current, sub = {}, "", ""
    for line in lines:
        if line.startswith("## "):
            current, sub = line[3:].strip().lower(), ""
        elif line.startswith("### "):
            sub = line[4:].strip().lower()
        else:
            out.setdefault(current, []).append(line)
            if sub:
                out.setdefault(current + " / " + sub, []).append(line)
    return out


def read_lines(path):
    """The lines of a file, or None when it is missing or cannot be read."""
    try:
        with open(path, encoding="utf-8", errors="replace") as handle:
            return handle.read().splitlines()
    except OSError:
        return None


def table_cells(line):
    return [cell.strip() for cell in line.strip().strip("|").split("|")]


def bare_text(text):
    return re.sub(r"[*`]", "", text).strip()


def read_item_rows(lines):
    """[(item, phase)] of the rows of the table under ## Items."""
    rows = []
    for line in board_sections(lines).get("items", []):
        if not line.startswith("|"):
            continue
        cells = table_cells(line)
        if len(cells) < 4 or cells[1].lower() == "item" or set("".join(cells)) <= set("-: "):
            continue
        item = bare_text(cells[1])
        if item:
            rows.append((item, phase_of(cells[3])))
    return rows


def read_questions(parts):
    """[(number, blocking, asked, item, text, line)] of the question lines."""
    out = []
    for blocking, key in ((True, "waiting on the operator / blocking"), (False, "waiting on the operator / non-blocking")):
        for line in parts.get(key, []):
            if not line.startswith("- **"):
                continue
            match = QUESTION.match(line)
            if not match:
                continue
            number = bare_text(match.group(1))
            if not number:
                continue
            out.append((number, blocking, match.group(2), bare_text(match.group(3) or ""), match.group(4).strip(), line))
    return out


def read_decisions(parts):
    """[(key, decided, number, asked, mark, text)] of the decision lines."""
    out = []
    for line in parts.get("decisions", []):
        match = DECISION.match(line)
        if not match:
            continue
        rest = match.group(2)
        named = DECISION_QUESTION.match(rest)
        asked = DECISION_ASKED.search(rest)
        mark = DECISION_MARK.search(rest)
        out.append((line_key(line), match.group(1), named.group(1) if named else None,
                    asked.group(1) if asked else None, mark.group(1).lower() if mark else None, rest.strip()))
    return out


def read_findings(lines):
    """[(id, severity, owner, state, what)] of the Findings table in the lines of a board."""
    out, inside, columns = [], False, None
    for line in lines:
        if line.startswith("#"):
            inside, columns = line.lstrip("#").strip().lower() == "findings", None
            continue
        if not inside or not line.startswith("|"):
            continue
        cells = table_cells(line)
        if set("".join(cells)) <= set("-: "):
            continue
        if columns is None:
            names = [re.sub(r"[*`_]", "", cell).strip().lower() for cell in cells]
            columns = dict((name, names.index(name) if name in names else None)
                           for name in ("finding", "severity", "what", "owner", "state"))
            if columns["finding"] is None:
                columns["finding"] = 0
            continue

        def cell(name):
            at = columns[name]
            return cells[at] if at is not None and at < len(cells) else ""
        raw_id = cell("finding")
        if not raw_id or raw_id.startswith("<"):
            continue
        state = re.match(r"[a-z]*", re.sub(r"[*`_]", "", cell("state")).strip().lower()).group(0)
        out.append((bare_text(raw_id), bare_text(cell("severity")).lower(), bare_text(cell("owner")), state, cell("what")))
    return out


def read_signals(lines):
    """[(key, time, who, fact, source)] of the signal lines under ## Signals."""
    out = []
    for line in board_sections(lines).get("signals", []):
        match = SIGNAL.match(line)
        if not match:
            continue
        fields = line[2:].split(" · ")
        if len(fields) < 4:
            continue
        out.append((line_key(line), match.group(1), fields[1].strip(), " · ".join(fields[2:-1]).strip(), fields[-1].strip()))
    return out


def board_files(item):
    """The paths of the board of an item, as status.py reads them, in sorted order."""
    folder = os.path.join(ROOT, "board")
    try:
        names = sorted(os.listdir(folder))
    except OSError:
        return []
    return [os.path.join(folder, name) for name in names
            if name.endswith(".md") and (name.startswith(item + "-") or name.startswith(item + "."))]


def valid_lifecycle(data):
    """Whether the sampler state has the shape of the design, field by field."""
    def number(value):
        import math
        return isinstance(value, (int, float)) and not isinstance(value, bool) and math.isfinite(value)

    def texts(value):
        return isinstance(value, list) and all(isinstance(v, str) for v in value)

    def text_map(value):
        return isinstance(value, dict) and all(isinstance(v, str) for v in value.values())
    if not isinstance(data, dict) or data.get("version") != 1 or isinstance(data.get("version"), bool):
        return False
    items = data.get("items", {})
    if not isinstance(items, dict):
        return False
    for entry in items.values():
        if not (isinstance(entry, dict) and isinstance(entry.get("phase"), str) and number(entry.get("since"))
                and isinstance(entry.get("entry_seen"), bool)):
            return False
    if not text_map(data.get("questions", {})):
        return False
    for key in ("decisions", "signals", "attention"):
        if not texts(data.get(key, [])):
            return False
    findings = data.get("findings", {})
    if not isinstance(findings, dict) or not all(text_map(v) for v in findings.values()):
        return False
    points = data.get("points", [])
    if not isinstance(points, list):
        return False
    for pair in points:
        if not (isinstance(pair, list) and len(pair) == 2 and isinstance(pair[0], str) and text_map(pair[1])):
            return False
    return True


def load_lifecycle():
    """The sampler state. A file that is not JSON, or not of the format, is renamed to
    lifecycle.json.bad and read as an empty state."""
    import json
    path = state_path("lifecycle.json")
    try:
        with open(path, encoding="utf-8") as handle:
            data = json.load(handle)
    except FileNotFoundError:
        data = None
        missing = True
    except (ValueError, UnicodeDecodeError, RecursionError):
        data, missing = None, False
    else:
        missing = False
    if not missing and not valid_lifecycle(data):
        os.replace(path, path + ".bad")
        data = None
    data = data if isinstance(data, dict) else {}
    return {"version": 1, "items": dict(data.get("items", {})), "questions": dict(data.get("questions", {})),
            "decisions": list(data.get("decisions", [])), "findings": dict(data.get("findings", {})),
            "signals": list(data.get("signals", [])), "points": list(data.get("points", [])),
            "attention": list(data.get("attention", []))}


def run_status():
    """(answer, why): the object that bin/status.py --json printed, or None and why it failed."""
    import json
    import signal
    import subprocess
    command = [os.path.join(ROOT, "bin", "status.py"), "--json"]
    try:
        proc = subprocess.Popen(command, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                                stderr=subprocess.PIPE, start_new_session=True)
    except OSError as error:
        return None, "cannot be run: %s" % (error.strerror or "error")

    def kill_group(number):
        try:
            os.killpg(proc.pid, number)
        except OSError:
            pass
    try:
        try:
            out, _ = proc.communicate(timeout=STATUS_SECONDS)
        except subprocess.TimeoutExpired:
            kill_group(signal.SIGTERM)
            try:
                proc.communicate(timeout=2)
            except subprocess.TimeoutExpired:
                kill_group(signal.SIGKILL)
                proc.communicate()
            return None, "no answer in %d s" % STATUS_SECONDS
    finally:
        if proc.returncode is None:
            kill_group(signal.SIGKILL)
            try:
                proc.wait(timeout=5)
            except Exception:  # noqa: BLE001
                pass
    if proc.returncode != 0:
        return None, "exit %d" % proc.returncode
    try:
        data = json.loads(out.decode("utf-8", "replace"))
    except (ValueError, RecursionError):
        return None, "no JSON object"
    if not isinstance(data, dict):
        return None, "no JSON object"
    return data, None


def held_since(owner):
    """The UTC time, in seconds since the epoch, that the owner line of a lock gives; else None."""
    import calendar
    parts = str(owner).split()
    if len(parts) < 2:
        return None
    for fmt in ("%Y-%m-%dT%H:%M:%SZ", "%Y-%m-%dT%H:%M:%S"):
        try:
            return float(calendar.timegm(time.strptime(parts[1], fmt)))
        except (ValueError, OverflowError):
            pass
    return None


def gauges(data, moment):
    """[(metric, attributes, value)] from the answer of bin/status.py --json."""
    out = []
    items, agents, waiting = data.get("items"), data.get("agents"), data.get("waiting")
    if isinstance(items, list):
        counts = {}
        for entry in items:
            if isinstance(entry, dict):
                phase = phase_of(entry.get("phase", ""))
                counts[phase] = counts.get(phase, 0) + 1
        out.extend(("factory.items", {"factory.item.phase": p}, n) for p, n in counts.items())
    if isinstance(agents, list):
        counts = {}
        for entry in agents:
            if isinstance(entry, dict) and isinstance(entry.get("status"), str):
                counts[entry["status"]] = counts.get(entry["status"], 0) + 1
        out.extend(("factory.agents", {"agent.status": s}, n) for s, n in counts.items())
    if isinstance(waiting, dict):
        for key, metric in (("blocking", "factory.questions.blocking"), ("non_blocking", "factory.questions.non_blocking")):
            if isinstance(waiting.get(key), list):
                out.append((metric, {}, len(waiting[key])))
    resources = data.get("resources")
    if isinstance(resources, list):
        for entry in resources:
            if not (isinstance(entry, dict) and entry.get("state") == "held"):
                continue
            since = held_since(entry.get("owner", ""))
            if since is None or not isinstance(entry.get("name"), str):
                continue
            out.append(("factory.lock.held_seconds",
                        {"lock.resource": entry["name"], "lock.held_by": str(entry.get("by", ""))},
                        max(0.0, round(moment - since, 3))))
    free = data.get("disk_free_gb")
    if isinstance(free, (int, float)) and not isinstance(free, bool):
        out.append(("factory.disk.free_gb", {}, free))
    if isinstance(data.get("attention"), list):
        out.append(("factory.attention.count", {}, len(data["attention"])))
    return out


def _log(moment, event, body, item, attrs, content, severity="INFO"):
    attrs = dict({"event.name": event}, **attrs)
    record = {"v": 1, "kind": "log", "time": round(moment, 6), "body": body, "severity": severity,
              "attrs": dict((k, v) for k, v in attrs.items() if v != "")}
    if item:
        record["item"] = item
    content = dict((k, v) for k, v in content.items() if v != "")
    if content:
        record["content"] = content
    return record


def sample():
    """One sample: the records appended to the spool and the sampler state written. (ok, detail,
    count): not ok when bin/status.py --json failed, with the reason."""
    import fcntl
    import json
    ensure_state()
    try:
        lock = os.open(state_path("sample.lock"), os.O_RDWR | os.O_CREAT, 0o644)
    except OSError as error:
        raise Fatal("cannot write state/telemetry: %s" % (error.strerror or "error"))
    try:
        fcntl.flock(lock, fcntl.LOCK_EX)
        moment = time.time()
        state = load_lifecycle()
        answer, why = run_status()
        records = []
        if answer is not None:
            records.extend(_gauge_records(answer, state, moment))
        records.extend(_board_records(state, moment))
        fd = os.open(state_path(SOURCE), os.O_WRONLY | os.O_APPEND | os.O_CREAT, 0o644)
        try:
            for record in records:
                write_line(fd, (json.dumps(record, ensure_ascii=False, separators=(",", ":")) + "\n").encode("utf-8"))
        finally:
            os.close(fd)
        write_whole("lifecycle.json", json.dumps(state, sort_keys=True) + "\n")
    finally:
        os.close(lock)
    return answer is not None, why, len(records)


def _gauge_records(answer, state, moment):
    records, current = [], []
    for metric, attrs, value in gauges(answer, moment):
        current.append([metric, attrs])
        records.append({"v": 1, "kind": "metric", "name": metric, "time": round(moment, 6), "value": value,
                        "unit": UNITS[metric], "attrs": attrs})
    for metric, attrs in state["points"]:
        if [metric, attrs] not in current and metric in UNITS:
            zero = 0.0 if metric in ("factory.lock.held_seconds", "factory.disk.free_gb") else 0
            records.append({"v": 1, "kind": "metric", "name": metric, "time": round(moment, 6), "value": zero,
                            "unit": UNITS[metric], "attrs": attrs})
    state["points"] = current
    attention = []
    for line in answer.get("attention", []) if isinstance(answer.get("attention"), list) else []:
        if not isinstance(line, str):
            continue
        key = line_key(line)
        if key not in attention:
            attention.append(key)
            if key not in state["attention"]:
                records.append(_log(moment, "factory.attention", "attention", None, {}, {"factory.attention.text": line}, "WARN"))
    state["attention"] = attention
    return records


def _board_records(state, moment):
    records = []
    status = read_lines(os.path.join(ROOT, "board", "STATUS.md"))
    rows = []
    if status is not None:
        parts = board_sections(status)
        rows = read_item_rows(status)
        known = set(item for item, _ in rows)
        for item, phase in rows:
            entry = state["items"].get(item)
            if entry is None:
                state["items"][item] = {"phase": phase, "since": moment, "entry_seen": False}
            elif entry["phase"] != phase:
                records.append({"v": 1, "kind": "span", "name": "item.phase", "start": round(entry["since"], 6),
                                "end": round(max(moment, entry["since"]), 6), "item": item,
                                "attrs": {"factory.item.phase": entry["phase"], "factory.item.next_phase": phase,
                                          "factory.item.phase.entry_seen": entry["entry_seen"]}})
                state["items"][item] = {"phase": phase, "since": moment, "entry_seen": True}
        for number, blocking, asked, item, text, _line in read_questions(parts):
            if number in state["questions"]:
                continue
            owner = item if item in known else ""
            state["questions"][number] = owner
            when = board_time(asked) if asked else None
            records.append(_log(moment if when is None else when, "operator.question", "question " + number, owner,
                                {"operator.question.number": number, "operator.question.blocking": blocking,
                                 "operator.question.by_default": "decided by default:" in text.lower()},
                                {"operator.question.text": text}))
        for key, decided, number, asked, mark, text in read_decisions(parts):
            if key in state["decisions"]:
                continue
            state["decisions"].append(key)
            when, then = board_time(decided), board_time(asked) if asked else None
            attrs = {"operator.question.number": number or ""}
            if when is not None and then is not None:
                attrs["wait_seconds"] = int(when - then)
            if mark:
                attrs["operator.decision.outcome"] = mark
            records.append(_log(moment if when is None else when, "operator.decision",
                                "decision of question " + number if number else "decision",
                                state["questions"].get(number, "") if number else "", attrs,
                                {"operator.decision.text": text}))
        for item, _phase in rows:
            lines = []
            for path in board_files(item):
                found = read_lines(path)
                if found is not None:
                    lines.extend(found)
            seen = state["findings"].setdefault(item, {})
            for ident, severity, owner, finding_state, what in read_findings(lines):
                if ident in seen and seen[ident] == finding_state:
                    continue
                seen[ident] = finding_state
                warn = finding_state == "open" and severity in ("blocker", "major")
                records.append(_log(moment, "review.finding", "finding %s %s" % (ident, finding_state), item,
                                    {"review.finding.id": ident, "review.finding.severity": severity,
                                     "review.finding.owner": owner, "review.finding.state": finding_state},
                                    {"review.finding.text": what}, "WARN" if warn else "INFO"))
            if not seen:
                del state["findings"][item]
    retro = read_lines(os.path.join(ROOT, "RETRO.md"))
    if retro is not None:
        for key, stamp, who, fact, source in read_signals(retro):
            if key in state["signals"]:
                continue
            state["signals"].append(key)
            when = board_time(stamp)
            records.append(_log(moment if when is None else when, "retro.signal", "signal from " + who, None,
                                {"retro.who": who, "retro.source": source}, {"retro.fact": fact}))
    return records


# ---------------------------------------------------------------- the command line

def parse_args(argv):
    """(mode, interval, sample interval) or None for a usage error."""
    import math
    mode, interval, sample_interval = None, None, None
    modes = ("--once", "--daemon", "--stop", "--status", "--sample", "--daemon-loop")
    i = 0
    while i < len(argv):
        arg = argv[i]
        if arg in modes:
            if mode is not None:
                return None
            mode = arg
        elif arg in ("--interval", "--sample-interval"):
            i += 1
            if i >= len(argv) or (interval if arg == "--interval" else sample_interval) is not None:
                return None
            try:
                number = float(argv[i])
            except ValueError:
                return None
            if not math.isfinite(number) or number <= 0:
                return None
            if arg == "--interval":
                interval = number
            else:
                sample_interval = number
        else:
            return None
        i += 1
    if mode is None:
        return None
    if (interval is not None or sample_interval is not None) and mode not in ("--daemon", "--daemon-loop"):
        return None
    return mode, (interval if interval is not None else 5.0), (sample_interval if sample_interval is not None else 60.0)


def run_sample():
    ok, why, count = sample()
    if not ok:
        say("telemetry: bin/status.py --json failed (%s)" % why, sys.stderr)
        return 1
    say("telemetry: sample taken (%d records)" % count)
    return 0


def run(mode, interval, sample_interval):
    settings = read_settings(os.environ)
    reason = disabled_reason(settings)
    if mode == "--stop":
        raw = settings["OTEL_EXPORTER_OTLP_TIMEOUT"].strip()
        return stop_daemon(int(raw) if raw.isdigit() and int(raw) > 0 else 10000)
    if reason is not None:
        if mode == "--status":
            say("telemetry: disabled (%s)" % reason)
        return 0
    cfg = Config(settings)
    if mode == "--once":
        return run_once(cfg)
    if mode == "--sample":
        return run_sample()
    if mode == "--daemon":
        return start_daemon(interval, sample_interval)
    if mode == "--daemon-loop":
        return daemon_loop(cfg, interval, sample_interval)
    return show_status(cfg)


def main(argv):
    if argv and argv[0] in ("--now", "--emit"):
        return emit_main(argv)
    if argv and argv[0] in ("-h", "--help") and len(argv) == 1:
        print(USAGE)
        return 0
    parsed = parse_args(argv)
    if parsed is None:
        sys.stderr.write(USAGE + "\n")
        return 2
    try:
        return run(*parsed)
    except Fatal as error:
        say("telemetry: %s" % error, sys.stderr)
        return 1
    except OSError as error:
        name = getattr(error, "filename", None)
        if name is None or str(name).startswith(STATE):
            say("telemetry: cannot write state/telemetry: %s" % (error.strerror or "error"), sys.stderr)
        else:
            say("telemetry: %s" % (error.strerror or error), sys.stderr)
        return 1
    except Exception as error:  # noqa: BLE001 - no traceback for the operator
        say("telemetry: %s" % error, sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
