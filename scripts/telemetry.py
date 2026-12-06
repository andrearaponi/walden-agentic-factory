#!/usr/bin/env python3
"""telemetry.py — export the events of a factory as OpenTelemetry traces, logs and metrics.

  bin/telemetry.py --once
  bin/telemetry.py --final
  bin/telemetry.py --daemon [--interval SECONDS] [--sample-interval SECONDS]
  bin/telemetry.py --sample
  bin/telemetry.py --stop
  bin/telemetry.py --status

The scripts of a factory append one JSON line per event to the spool, state/telemetry/events.jsonl.
This script reads the spool from its cursor and sends what it read to an OTLP/HTTP collector, as
JSON, to <endpoint>/v1/traces, /v1/logs and /v1/metrics. The cursor, in state/telemetry/cursors.json,
moves only when the collector answered 2xx to every request of the pass, so a record that was
refused is sent again, with the same identifiers. From the lock.run spans and the factory.git.commit
logs of each batch the export also makes histograms of the waits and holds of the locks and counters of
the lines and files of the commits, as delta points.

--sample reads the state of the factory once, a sample, and appends its records to the spool: the
gauges of bin/status.py --json, a span for each phase an item left, and a log for each new question,
decision, finding, signal and Attention line of the boards. It sends nothing; the export does. The
daemon takes a sample when it starts and every --sample-interval seconds (default 60). The sampler
state is state/telemetry/lifecycle.json, and state/telemetry/sample.lock lets one sample run at a time.
The samples append each change of phase to state/telemetry/phases.jsonl; a span of a session of an
item gets factory.item.phase from it, the phase of the item when the span started.

Settings are the standard OpenTelemetry variables, read from the environment, or else from
factory.env: OTEL_EXPORTER_OTLP_ENDPOINT, OTEL_EXPORTER_OTLP_HEADERS,
OTEL_EXPORTER_OTLP_COMPRESSION (gzip, or none), OTEL_EXPORTER_OTLP_TIMEOUT (milliseconds),
OTEL_SERVICE_NAME, OTEL_RESOURCE_ATTRIBUTES, OTEL_SDK_DISABLED, and FACTORY_OTEL_CAPTURE
(metadata, the default, or full: the content of a record is exported only then). Without an
endpoint, or with OTEL_SDK_DISABLED=true, the script does nothing and writes nothing.

Every text that leaves the machine is cleaned: the path of the factory becomes <factory> (also as
the CLIs name the folder of a session) and the home becomes ~, secrets become [REDACTED], the folder
of any user under /home/ or /Users/ and the user name become <user>, and a text over 64 KB is cut
(truncated=true); the arguments and the result of a tool call are cut at 4 KB, the thinking at 2 KB.
A record with a cut attribute names it in factory.attr.truncated_fields and gives its size before
the cut in factory.attr.<name>.original_bytes.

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
  links    list of {trace_id, span_id} span links                 (span)
A span record with no parent_span_id field is sent as a child of the root of its trace, factory.item
or factory.round, and every span record is sent with the attribute factory.scope.

The session files of the factory's agents are a second kind of source of the same pass: the pi
and Claude Code files of the folders named after the factory folder. Each response of a model
becomes a gen_ai.chat span, with the gen_ai.* attributes, under an agent.turn span that also holds
the agent.tool_call spans of its tool calls; the turns, and each agent.compaction, are under an
agent.session span of their file. A response is in the trace of the item it worked on, and the turn
of an item has a link to the round. A span is sent once and never updated, so a parent is sent after
its children, with the identifier its children already named: a turn when the next prompt or
response comes, a session when its file has ended, and the roots of the traces, factory.item and
factory.round, only by --final, which also ends every open turn and session. With the spans of each
batch of a session file go the metrics of its responses, the gen_ai.chat records: their tokens and
durations as histograms, and the cost that the CLI recorded with each, factory.cost.usd, which also
gets the total cost that Claude Code recorded for a session whose file has ended. The records of a
session are built in memory and never go through the spool; the cursor of a session file, with the state of its reader, is
saved in cursors.json under the real path of the file, after the collector answered 2xx.
Standard library only, Python 3.9 or later.
"""
import os
import re
import shlex
import sys
import time
from decimal import Decimal

NAME = "walden-agentic-factory"
VERSION = "0.2.1"    # the version of SKILL.md: a factory has no SKILL.md; tests/telemetry.test.sh compares them
ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
REAL = os.path.realpath(ROOT)
STATE = os.path.join(ROOT, "state", "telemetry")
SOURCE = "events.jsonl"
REDACTED = "[REDACTED]"
PLACEHOLDERS = ("<user>", "<factory>", REDACTED)    # what the cleaner writes between brackets
MAX_TEXT = 65536    # bytes of UTF-8 of every text that is exported, unless CAPS names a smaller cap
CAPS = {"gen_ai.tool.call.arguments": 4096, "gen_ai.tool.call.result": 4096, "factory.thinking": 2048}
BATCH_RECORDS = 500
BATCH_BYTES = 4 * 1024 * 1024
SETTINGS = ("OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_HEADERS",
            "OTEL_EXPORTER_OTLP_COMPRESSION", "OTEL_EXPORTER_OTLP_TIMEOUT",
            "OTEL_SERVICE_NAME", "OTEL_RESOURCE_ATTRIBUTES", "OTEL_SDK_DISABLED",
            "FACTORY_OTEL_CAPTURE")
USAGE = """usage: bin/telemetry.py --once
       bin/telemetry.py --final
       bin/telemetry.py --daemon [--interval SECONDS] [--sample-interval SECONDS]
       bin/telemetry.py --sample
       bin/telemetry.py --stop
       bin/telemetry.py --status
Sends the events of state/telemetry/events.jsonl to the OTLP/HTTP collector of
OTEL_EXPORTER_OTLP_ENDPOINT. --once makes one pass, --final makes one that also sends every span
held back until the end of a session file, --daemon keeps passing every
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
        for key, value in detected_resource({key for key, _ in self.resource_pairs}):
            merged[key] = (value, False)    # computed here, never cleaned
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


# ---------------------------------------------------------------- the resource

HOST_ARCH = {"x86_64": "amd64", "amd64": "amd64", "aarch64": "arm64", "arm64": "arm64", "i386": "x86",
             "i686": "x86", "x86": "x86", "armv7l": "arm32", "ppc64": "ppc64", "ppc64le": "ppc64",
             "s390x": "s390x"}


def base_commit():
    """The commit of the product that state/origin records, or None. Only the hexadecimal word:
    the rest of the line can name a path."""
    try:
        with open(os.path.join(ROOT, "state", "origin"), encoding="utf-8", errors="replace") as handle:
            for line in handle:
                if line.startswith("product-commit:"):
                    word = re.match(r"product-commit:[ \t]*([^\s,]*)", line).group(1)
                    return word if re.fullmatch(r"[0-9a-fA-F]{7,40}", word) else None
    except OSError:
        pass
    return None


def detected_resource(pair_keys):
    """[(key, value)] of the resource attributes the script computes; a pair of
    OTEL_RESOURCE_ATTRIBUTES, whose keys are pair_keys, replaces any of them."""
    import platform
    found = [("service.version", VERSION), ("telemetry.sdk.name", NAME),
             ("telemetry.sdk.language", "python"), ("telemetry.sdk.version", VERSION)]
    if not pair_keys & {"deployment.environment.name", "deployment.environment"}:
        found.append(("deployment.environment.name", "local"))
    system = platform.system().lower()
    machine = platform.machine().lower()
    if system:
        found.append(("os.type", system))
    if machine:
        found.append(("host.arch", HOST_ARCH.get(machine, machine)))
    commit = base_commit()
    if commit:
        found.append(("factory.base_commit", commit))
    return found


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


def round_span_id(rid):
    """The span identifier of factory.round, the target of every link to the round."""
    return sha("round.span\0" + rid, 16)


def item_span_id(rid, item):
    """The span identifier of factory.item, the root of the trace of an item."""
    return sha("factory.item\0" + rid + "\0" + item, 16)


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
PATH_CHARS = frozenset("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789._-")
# the folder of any user, as it is written and as the CLIs name the folder of a session
USER_FOLDER = re.compile(r"/(home|Users)/([^/\s\"'`<>:;,|()\[\]{}]+)")
DASH_USER_FOLDER = re.compile(r"(?<![A-Za-z0-9._])(--?)(home|Users)-([A-Za-z0-9._]+)")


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


def at_path_start(replacement):
    """The replacement of a path, refused when the match continues a longer path: a / and a name
    just before it, as in /srv/home/x."""
    def replace(match):
        text, start = match.string, match.start()
        i = start
        while i and text[i - 1] in PATH_CHARS:
            i -= 1
        if 0 < i < start and text[i - 1] == "/":
            return match.group(0)
        return match.expand(replacement)
    return replace


def user_names():
    """The names of the user that runs the script, 3 characters or more, the longest first."""
    names = [os.environ.get("USER", ""), os.environ.get("LOGNAME", "")]
    try:
        import pwd
        names.append(pwd.getpwuid(os.getuid()).pw_name)
    except (ImportError, KeyError):
        pass
    found = {}
    for name in (n.strip() for n in names):
        if len(name) >= 3:
            found.setdefault(name.lower(), name)
    return sorted(found.values(), key=lambda n: (-len(n), n))


def user_word(match):
    """<user>, unless the word with the character before and after it is, exactly, a placeholder of
    the earlier steps: a user called factory, user or redacted leaves those as they are."""
    text, start, end = match.string, match.start(), match.end()
    if start and text[start - 1:end + 1] in PLACEHOLDERS:
        return match.group(0)
    return "<user>"


class Cleaner:
    """The steps of the design on a text: paths, secrets, user names (basic), then size (clean)."""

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
        factory_paths = sorted(factory_paths, key=lambda p: (-len(p), p))
        self.paths = [(self._path_re(p), at_path_start("<factory>")) for p in factory_paths]
        # The folder of a session: pi writes the path between -- and --, without its first /, with
        # each / as -; Claude Code writes each character but letters, digits and - as -.
        self.paths += [(re.compile(r"(?<=--)" + re.escape(p[1:].replace("/", "-")) + r"(?![A-Za-z0-9])"),
                        "<factory>") for p in factory_paths]
        self.paths += [(re.compile(r"(?<![A-Za-z0-9\-])" + re.escape(re.sub(r"[^A-Za-z0-9-]", "-", p))
                                   + r"(?![A-Za-z0-9])"), "<factory>") for p in factory_paths]
        self.paths += [(self._path_re(p), at_path_start("~"))
                       for p in sorted(home_paths, key=lambda p: (-len(p), p))]
        self.paths += [(USER_FOLDER, at_path_start(r"/\1/<user>")), (DASH_USER_FOLDER, r"\1\2-<user>")]
        names = user_names()
        self.users = (re.compile(r"(?<!\w)(?:%s)(?!\w)" % "|".join(map(re.escape, names)), re.I)
                      if names else None)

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
        # after the secrets: a <user> written inside a token or a header value would hide it from them
        if self.users:
            text = self.users.sub(user_word, text)
        return text

    def clean(self, text, limit=MAX_TEXT):
        """(text, cut, size): redacted first, then cut to limit bytes at a character boundary;
        size is the bytes of UTF-8 of the redacted text before the cut."""
        text = self.basic(text)
        raw = text.encode("utf-8")
        if len(raw) > limit:
            return raw[:limit].decode("utf-8", errors="ignore"), True, len(raw)
        return text, False, len(raw)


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


# ---------------------------------------------------------------- session files

SESSION_IDLE = 60
MAX_CALLS = 256
MAX_KEPT = 262144
ISO_TIME = re.compile(r"(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)(\.\d{1,9})?(Z|[+-]\d\d:\d\d)?")
DECIMAL_TEXT = re.compile(r"-?\d+(\.\d+)?")
WORKTREE_PATH = re.compile(r"(?<![A-Za-z0-9._-])wt/[A-Za-z0-9._-]+/([A-Za-z0-9._-]+)")
ID_CHARS = r"[A-Za-z0-9._-]"
FIRST_FIELDS = ("kind", "conversation", "agent", "model", "provider", "item", "prompt", "time", "calls", "last")
HIERARCHY_FIELDS = FIRST_FIELDS + ("first", "asked", "turn", "traces", "stretch", "cwd")
SESSION_FIELDS = HIERARCHY_FIELDS + ("cmodel", "skill", "queued")
FIRST_CALL_FIELDS = ("id", "parent", "item", "source", "name", "start", "line")
HIERARCHY_CALL_FIELDS = FIRST_CALL_FIELDS + ("scope", "dispatch")
CALL_FIELDS = HIERARCHY_CALL_FIELDS + ("kind", "skills")
HIERARCHY_TURN_FIELDS = ("id", "span", "item", "source", "scope", "start", "end")
TURN_FIELDS = HIERARCHY_TURN_FIELDS + ("skills",)
HIERARCHY_TRACE_FIELDS = ("start", "end", "asks")
TRACE_FIELDS = HIERARCHY_TRACE_FIELDS + ("skills",)
SCOPES = ("item", "round", "integration")
# Two fields of the session object of a Claude Code file, absent from the entries written before them:
# the total cost of its last cost-state line, and the cost that factory.cost.usd already has.
COST_FIELDS = ("cost", "cost_added")
MAX_ASKS = 64
MAX_RUNS = 16
MAX_DISPATCHES = 1024
MAX_QUEUED = 16
SHELL_TOOLS = {"pi": "bash", "claude": "Bash"}
MAX_CALL_SKILLS = 4
MAX_SKILLS = 32

def session_folders(environ):
    """[(kind, folder)] of the factory: pi and Claude Code, for ROOT and for REAL when they differ."""
    home = os.path.expanduser("~")
    config = environ.get("CLAUDE_CONFIG_DIR", "")
    config = os.path.expanduser(config) if config else os.path.join(home, ".claude")
    paths = [ROOT] if ROOT == REAL else [ROOT, REAL]
    folders = []
    for path in paths:
        folders.append(("pi", os.path.join(home, ".pi", "agent", "sessions",
                                           "--" + path.strip("/").replace("/", "-") + "--")))
    projects = os.path.join(config, "projects")
    for path in paths:
        encoded = re.sub(r"[^A-Za-z0-9-]", "-", path)
        if len(encoded) <= 200:
            folders.append(("claude", os.path.join(projects, encoded)))
            continue
        try:
            names = sorted(n for n in os.listdir(projects) if n.startswith(encoded[:200]))
        except OSError:
            names = []
        for name in names:
            folders.append(("claude", os.path.join(projects, name)))
    return folders


def session_files(environ):
    """[(kind, real path)] of every session file of the factory, in the order of their paths."""
    found = {}
    for kind, folder in session_folders(environ):
        try:
            names = os.listdir(folder)
        except OSError:
            continue
        for name in names:
            if name.endswith(".jsonl"):
                found.setdefault(os.path.realpath(os.path.join(folder, name)), kind)
    return [(found[path], path) for path in sorted(found)]


def _parse_json(raw):
    import json
    from decimal import Decimal
    try:
        obj = json.loads(raw.decode("utf-8"), parse_float=Decimal, parse_constant=_reject)
    except (ValueError, RecursionError):
        return None
    return obj if isinstance(obj, dict) else None


def _count(value):
    """An int that is not a bool, else None."""
    if isinstance(value, int) and not isinstance(value, bool):
        return value
    return None


def _tokens(value):
    number = _count(value)
    return number if number is not None and number >= 0 else 0


def _name(value):
    return value if isinstance(value, str) and value != "" else None


def _iso_seconds(text):
    """Decimal seconds of an ISO 8601 text, or None."""
    from datetime import datetime
    from decimal import Decimal
    if not isinstance(text, str):
        return None
    match = ISO_TIME.fullmatch(text)
    if not match:
        return None
    zone = match.group(3)
    if zone is None or zone == "Z":
        zone = "+00:00"
    try:
        whole = int(datetime.fromisoformat(match.group(1) + zone).timestamp())
    except (ValueError, OverflowError, OSError):
        return None
    if whole < 0:
        return None
    return Decimal(whole) + (Decimal("0" + match.group(2)) if match.group(2) else 0)


def _ms_seconds(value):
    from decimal import Decimal
    number = _number(value)
    if number is None or number < 0:
        return None
    return Decimal(number) / 1000


def _dec(text):
    from decimal import Decimal
    return Decimal(text) if text is not None else None


def _fmt(value):
    return format(value, "f") if value is not None else None


def _dumps(value):
    import json
    return json.dumps(value, default=_json_default, ensure_ascii=False, separators=(",", ":"))


def _text_parts(content):
    """The text of a message content: a string, or its text parts joined with a newline;
    None when it is neither."""
    if isinstance(content, str):
        return content
    if isinstance(content, list):
        return "\n".join(p["text"] for p in content
                         if isinstance(p, dict) and p.get("type") == "text" and isinstance(p.get("text"), str))
    return None


def _new_session(kind):
    state = {"kind": kind, "conversation": None, "agent": None, "model": None, "provider": None,
             "item": None, "prompt": None, "time": None, "calls": [], "last": None, "first": None,
             "asked": None, "turn": None, "traces": {}, "stretch": {}, "cwd": None, "cmodel": None,
             "skill": None, "queued": []}
    if kind == "claude":
        state.update({"cost": None, "cost_added": "0"})
    return state


def _copy_session(state):
    copy = dict(state)
    copy["calls"] = [dict(call, dispatch=[list(run) for run in call["dispatch"]], skills=list(call["skills"]))
                     for call in state["calls"]]
    copy["last"] = dict(state["last"]) if state["last"] else None
    copy["asked"] = list(state["asked"]) if state["asked"] else None
    copy["turn"] = dict(state["turn"], skills=list(state["turn"]["skills"])) if state["turn"] else None
    copy["traces"] = dict((key, dict(entry, asks=[list(ask) for ask in entry["asks"]], skills=list(entry["skills"])))
                          for key, entry in state["traces"].items())
    copy["stretch"] = dict(state["stretch"])
    copy["queued"] = [list(queued) for queued in state["queued"]]
    return copy


def _is_offset(value, below):
    return isinstance(value, int) and not isinstance(value, bool) and 0 <= value < below


def _is_decimal_text(value):
    return isinstance(value, str) and DECIMAL_TEXT.fullmatch(value) is not None


def _is_cost_text(value):
    """The text of a finite Decimal, which str() may write with an exponent."""
    from decimal import Decimal, InvalidOperation
    if not isinstance(value, str):
        return False
    try:
        return Decimal(value).is_finite()
    except InvalidOperation:
        return False


def cost_to_add(state):
    """The recorded cost of a Claude Code session that factory.cost.usd does not have yet, as a
    Decimal above 0; else None. A total that did not grow, or that is lower, adds nothing."""
    cost = _dec(state.get("cost"))
    if cost is None:
        return None
    more = cost - _dec(state.get("cost_added", "0"))
    return more if more > 0 else None


def _is_nanos(value):
    return isinstance(value, int) and not isinstance(value, bool) and value >= 0


def _texts_or_none(obj, keys):
    return all(obj[key] is None or isinstance(obj[key], str) for key in keys)


def _is_ask(value):
    return isinstance(value, list) and len(value) == 2 and _hex16(value[0]) is not None and _is_nanos(value[1])


def _valid_run(run):
    return (isinstance(run, list) and len(run) == 2 and isinstance(run[0], str)
            and (run[1] is None or _hex16(run[1]) is not None))


def _valid_call(call, offset, fields):
    if not isinstance(call, dict) or set(call) != set(fields):
        return False
    if not isinstance(call["id"], str) or _hex16(call["parent"]) is None:
        return False
    if not _texts_or_none(call, ("item", "source", "name")):
        return False
    if call["start"] is not None and not _is_decimal_text(call["start"]):
        return False
    if "scope" in fields:
        runs = call["dispatch"]
        if call["scope"] not in SCOPES or not isinstance(runs, list) or len(runs) > MAX_RUNS:
            return False
        if not all(_valid_run(run) for run in runs):
            return False
    if "kind" in fields:
        if not _texts_or_none(call, ("kind",)) or not _valid_skills(call["skills"], MAX_CALL_SKILLS):
            return False
    return _is_offset(call["line"], offset)


def _valid_skills(skills, most):
    return isinstance(skills, list) and len(skills) <= most and all(isinstance(name, str) for name in skills)


def _valid_queued(queued, offset):
    """[offset of its line, time or None, hash of the text, item or None] of a queued prompt."""
    return (isinstance(queued, list) and len(queued) == 4 and _is_offset(queued[0], offset)
            and (queued[1] is None or _is_nanos(queued[1])) and _hex16(queued[2]) is not None
            and (queued[3] is None or isinstance(queued[3], str)))


def _valid_turn(turn, fields):
    if turn is None:
        return True
    if not isinstance(turn, dict) or set(turn) != set(fields):
        return False
    if not isinstance(turn["id"], str) or _hex16(turn["span"]) is None or turn["scope"] not in SCOPES:
        return False
    if not _texts_or_none(turn, ("item", "source")):
        return False
    if "skills" in fields and not _valid_skills(turn["skills"], MAX_SKILLS):
        return False
    return all(turn[key] is None or _is_nanos(turn[key]) for key in ("start", "end"))


def _valid_open_sessions(traces, stretch, fields):
    if not isinstance(traces, dict) or not isinstance(stretch, dict):
        return False
    for entry in traces.values():
        if not isinstance(entry, dict) or set(entry) != set(fields):
            return False
        if "skills" in fields and not _valid_skills(entry["skills"], MAX_SKILLS):
            return False
        if not all(entry[key] is None or _is_nanos(entry[key]) for key in ("start", "end")):
            return False
        asks = entry["asks"]
        if not isinstance(asks, list) or len(asks) > MAX_ASKS or not all(_is_ask(ask) for ask in asks):
            return False
    return all(_is_nanos(count) for count in stretch.values())


# The shapes of a session object: its fields, those of a pending call, of the turn and of a trace.
SHAPES = {"current": (SESSION_FIELDS, CALL_FIELDS, TURN_FIELDS, TRACE_FIELDS),
          "hierarchy": (HIERARCHY_FIELDS, HIERARCHY_CALL_FIELDS, HIERARCHY_TURN_FIELDS, HIERARCHY_TRACE_FIELDS),
          "first": (FIRST_FIELDS, FIRST_CALL_FIELDS, (), ())}


def _valid_session(state, kind, offset, shape):
    """True when a session object read from cursors.json is in this shape: the one the reader
    writes, that of the revision session-trace-hierarchy, or the ten fields of the first version.
    A Claude Code object of the first two may have the cost fields."""
    fields, call_fields, turn_fields, trace_fields = SHAPES[shape]
    optional = set(COST_FIELDS) if kind == "claude" and shape != "first" else set()
    if not isinstance(state, dict) or set(state) - optional != set(fields) or state["kind"] != kind:
        return False
    if state.get("cost") is not None and not _is_cost_text(state["cost"]):
        return False
    if "cost_added" in state and not _is_cost_text(state["cost_added"]):
        return False
    if not _texts_or_none(state, ("conversation", "agent", "model", "provider", "item")):
        return False
    if state["prompt"] is not None and not _is_offset(state["prompt"], offset):
        return False
    if state["time"] is not None and not _is_decimal_text(state["time"]):
        return False
    calls = state["calls"]
    if not isinstance(calls, list) or len(calls) > MAX_CALLS:
        return False
    if not all(_valid_call(call, offset, call_fields) for call in calls):
        return False
    last = state["last"]
    if last is not None:
        if not isinstance(last, dict) or set(last) != {"id", "span", "item", "source"}:
            return False
        if not isinstance(last["id"], str) or _hex16(last["span"]) is None:
            return False
        if not _texts_or_none(last, ("item", "source")):
            return False
    if shape == "first":
        return True
    if shape == "current":
        if not _texts_or_none(state, ("cmodel", "skill")):
            return False
        queued = state["queued"]
        if not isinstance(queued, list) or len(queued) > MAX_QUEUED:
            return False
        if not all(_valid_queued(entry, offset) for entry in queued):
            return False
    if state["first"] is not None and not _is_decimal_text(state["first"]):
        return False
    if state["asked"] is not None and not _is_ask(state["asked"]):
        return False
    if state["cwd"] is not None and not isinstance(state["cwd"], str):
        return False
    return (_valid_turn(state["turn"], turn_fields)
            and _valid_open_sessions(state["traces"], state["stretch"], trace_fields))


def _first_time(path, kind, offset):
    """The time of the first line before offset that has a valid timestamp, as decimal text."""
    position = 0
    with open(path, "rb") as handle:
        while position < offset:
            line = handle.readline()
            if not line.endswith(b"\n"):
                break
            position += len(line)
            obj = _parse_json(line)
            if obj is None or (kind == "claude" and obj.get("isSidechain") is True):
                continue
            moment = _iso_seconds(obj.get("timestamp"))
            if moment is not None:
                return _fmt(moment)
    return None


def load_state(ctx, state, path, kind, offset):
    """(state, upgraded) of the session object of a cursor entry. An entry of an earlier shape is
    completed, so that its file goes on from its offset; (None, False) when the object is in no
    shape the reader knows. OSError when the session file cannot be read."""
    if _valid_session(state, kind, offset, "current"):
        return _copy_session(state), False
    if _valid_session(state, kind, offset, "first"):
        role = ctx.roles.get(state["agent"])
        calls = [dict(call, scope="item" if call["item"] else "integration" if role == "tester" else "round",
                      dispatch=[]) for call in state["calls"]]
        state = dict(state, calls=calls, first=_first_time(path, kind, offset), asked=None, turn=None,
                     traces={}, stretch={}, cwd=None)
    elif not _valid_session(state, kind, offset, "hierarchy"):
        return None, False
    turn = state["turn"]
    return _copy_session(dict(
        state, cmodel=state["model"] if kind == "pi" else None, skill=None, queued=[],
        calls=[dict(call, kind=None, skills=[]) for call in state["calls"]],
        turn=dict(turn, skills=[]) if turn else None,
        traces=dict((key, dict(entry, skills=[])) for key, entry in state["traces"].items()))), True


# ---------------------------------------------------------------- what an export keeps of the whole tree

def _new_tree():
    return {"final": False, "roots_sent": False, "extents": {}, "round": None, "dispatches": []}


def _is_extent(value):
    return isinstance(value, list) and len(value) == 2 and all(_is_nanos(v) for v in value)


def _valid_dispatch(value):
    if not isinstance(value, list) or len(value) != 6:
        return False
    agent, digest, start, end, trace, span = value
    return (_valid_run([agent, digest]) and _is_nanos(start) and _is_nanos(end)
            and bool(_links([{"trace_id": trace, "span_id": span}])))


def _valid_tree(tree):
    if not isinstance(tree, dict) or set(tree) != set(_new_tree()):
        return False
    if not isinstance(tree["final"], bool) or not isinstance(tree["roots_sent"], bool):
        return False
    if not isinstance(tree["extents"], dict) or not all(_is_extent(v) for v in tree["extents"].values()):
        return False
    if tree["round"] is not None and not _is_extent(tree["round"]):
        return False
    dispatches = tree["dispatches"]
    return (isinstance(dispatches, list) and len(dispatches) <= MAX_DISPATCHES
            and all(_valid_dispatch(d) for d in dispatches))


# What one export cycle reads once and every session file uses.

def _cells(line):
    return [re.sub(r"[`*]", "", cell).strip() for cell in line.split("|")]


def read_items():
    """{id: {"worktree", "holders"}} from board/STATUS.md, "## Items", as scripts/approve.sh reads it."""
    items = {}
    try:
        with open(os.path.join(ROOT, "board", "STATUS.md"), encoding="utf-8") as handle:
            lines = handle.read().split("\n")
    except (OSError, ValueError):
        return items
    inside, rows = False, []
    for line in lines:
        if line.startswith("## "):
            inside = re.match(r"^## Items[ \t\r\f\v]*$", line) is not None
            continue
        if not inside or not line.startswith("|"):
            continue
        cells = _cells(line)
        if all(re.fullmatch(r"[-: ]*", cell) for cell in cells):
            if rows:
                rows.pop()      # the row before the separator is the header
            continue
        rows.append(cells)
    for cells in rows:
        cells = cells + [""] * 6
        item = cells[2]
        if not re.fullmatch(ID_CHARS + "+", item) or item in items:
            continue
        match = re.match(ID_CHARS + "+", cells[3])
        items[item] = {"worktree": match.group(0) if match else "",
                       "holders": set(re.findall(ID_CHARS + "+", cells[5]))}
    return items


def _read_table(path, role):
    """{name: column 2} of team.tsv (role=True) or state/panes.tsv, read as scripts/agents.py reads them."""
    table = {}
    try:
        with open(path, encoding="utf-8") as handle:
            lines = handle.read().split("\n")
    except (OSError, ValueError):
        return table
    for raw in lines:
        line = raw
        if role:
            if raw.startswith("#off "):
                line = raw[len("#off "):]
            elif raw.startswith("#") or not raw.strip():
                continue
        parts = line.split("\t")
        if len(parts) < 3:
            continue
        table.setdefault(parts[0].strip(), parts[1].strip())
    return table


# ---------------------------------------------------------------- why a tool call failed

ERROR_TAGS = re.compile(r"</?tool_use_error>")
LOCK_BUSY = re.compile(r"with-lock: \S.* is still held after \d+s")
PI_STATUS = ("Command exited with code ", "Command timed out after ", "Command aborted", "Command terminated")
PI_EXIT = re.compile(r"Command exited with code (-?\d+)")
CLAUDE_EXIT = re.compile(r"Exit code (-?\d+)")
STATUS_MESSAGE_CHARS = 256
PERMISSION = re.compile(r"Permission (for this (action|command|tool use) was denied|denied for \S+:"
                        r"|to use .* has been denied)|The user doesn't want to proceed with this tool use"
                        r"|The server-side auto mode classifier|Blocked: ")
# (error type, tools it applies to or None for all, the first line of a failed result) per CLI
FIRST_LINES = {
    "pi": (("edit_mismatch", ("edit",), re.compile(r"Could not find (the exact text|edits\[\d+\])|Found \d+ occurrences of")),
           ("aborted", None, re.compile(r"Operation aborted")),
           ("invalid_input", None, re.compile(r"Tool \S+ not found|Validation failed for tool"))),
    "claude": (("edit_mismatch", ("Edit", "MultiEdit"),
                re.compile(r"String to replace not found|Found \d+ matches of the string to replace")),
               ("permission_denied", None, PERMISSION),
               ("aborted", None, re.compile(r"\[Request interrupted by user")),
               ("invalid_input", None, re.compile(r"No such tool available|InputValidationError|Error: Tool '.*' not found"
                                                  r"|File content \(\d+ tokens\) exceeds maximum allowed tokens")))}
FIXED_MESSAGES = {"command_exit_nonzero": "command exited with code %s", "lock_busy": "command exited with code %s",
                  "command_timeout": "command timed out", "edit_mismatch": "edit text not found",
                  "permission_denied": "permission denied", "aborted": "aborted", "invalid_input": "invalid input",
                  "unknown": "tool error", "model_error": "model error",
                  "empty_model_response": "empty model response"}


def _lines(text):
    """The lines of a result that are not empty, without the tags Claude Code puts around errors."""
    stripped = (line.rstrip() for line in ERROR_TAGS.sub("", text).split("\n"))
    return [line for line in stripped if line]


def message_line(text, cleaner):
    """A line a tool or a provider wrote, as a status message: cleaned first and then cut, so a
    cut never leaves a part of a secret that the patterns no longer see."""
    return cleaner.clean(text)[0][:STATUS_MESSAGE_CHARS]


def tool_failure(kind, name, text, cleaner):
    """{"type", "code", "message"} of a failed tool call from the text of its result; the text
    itself is not kept. cleaner is None while the capture is not full: the message is fixed."""
    shell = name == SHELL_TOOLS[kind]
    lines = _lines(text)
    first = lines[0] if lines else ""
    status = None       # the index of the status line
    if shell and lines:
        if kind == "pi" and lines[-1].startswith(PI_STATUS):
            status = len(lines) - 1
        elif kind == "claude" and CLAUDE_EXIT.fullmatch(first):
            status = 0
    said = "" if status is None else lines[status]
    match = (PI_EXIT if kind == "pi" else CLAUDE_EXIT).fullmatch(said)
    code = int(match.group(1)) if match and len(match.group(1)) <= 18 else None
    timed_out = "Command timed out after"
    if shell and (said.startswith(timed_out) if kind == "pi"
                  else first.startswith(timed_out) or (status == 0 and lines[-1].startswith(timed_out))):
        error = "command_timeout"
    elif shell and code == 75 and any(LOCK_BUSY.match(line) for line in lines):
        error = "lock_busy"
    elif shell and code not in (None, 0):
        error = "command_exit_nonzero"
    elif said == "Command aborted":
        error = "aborted"
    else:
        error = next((error for error, tools, pattern in FIRST_LINES[kind]
                      if (tools is None or name in tools) and pattern.match(first)), "unknown")
    fixed = FIXED_MESSAGES[error]
    message = fixed % code if "%s" in fixed else fixed
    if cleaner is not None and lines:
        body = "\n".join(line for index, line in enumerate(lines) if index != status)
        # a private key spans lines, so it is taken out before one line is chosen
        body = _lines(PEM.sub(REDACTED, body))
        message = message_line(body[-1] if body else said, cleaner)
    return {"type": error, "code": code, "message": message}


def model_failure(stop, output, response_id, said, cleaner):
    """(error type, status message) of a call of the model that failed or gave nothing, else None.
    said is the errorMessage of the response; cleaner is None while the capture is not full."""
    if stop == "error":
        error = "model_error"
    elif stop == "aborted":
        error = "aborted"
    elif _tokens(output) == 0 and response_id is None:
        error = "empty_model_response"
    else:
        return None
    message = FIXED_MESSAGES[error]
    if cleaner is not None and isinstance(said, str):
        lines = _lines(PEM.sub(REDACTED, said))
        if lines:
            message = message_line(lines[0], cleaner)
    return error, message


class Context:
    """What an export cycle reads once for every session file."""

    def __init__(self, cfg):
        self.full = cfg.capture_full
        self.cleaner = cfg.cleaner
        self.round_id = cfg.round_id
        self.round_trace = trace_id(cfg.round_id, None)
        self.round_span = round_span_id(cfg.round_id)
        self.items = read_items()
        self.roles = _read_table(os.path.join(ROOT, "team.tsv"), True)
        self.panes = _read_table(os.path.join(ROOT, "state", "panes.tsv"), False)
        self.dispatches = []        # those of the tool_call records this cycle made
        self.read_phases()

    def read_phases(self):
        """The transition log and the time of this read, both taken under the shared phases.lock.
        A log that cannot be read is an empty one."""
        import fcntl
        lock = os.open(state_path("phases.lock"), os.O_RDWR | os.O_CREAT, 0o644)
        try:
            fcntl.flock(lock, fcntl.LOCK_SH)
            self.read_ns = ns_of(time.time())
            try:
                self.phases = read_transitions()
            except OSError:
                self.phases = {}
        finally:
            os.close(lock)

    def phase_at(self, item, start):
        """The phase of the item at the time, in nanoseconds, or None. The log is read again for a
        time after the last read: a sample may have added a line since."""
        if start > self.read_ns:
            self.read_phases()
        line = phase_line_at(self.phases, item, start)
        return line[2] if line else None


# ---- the command of a tool call: its words, its `herdr agent prompt` runs, its kind

HEREDOC = re.compile(r"""(?<!<)<<(?!<)(-?)[ \t]*(?:'([^']*)'|"([^"]*)"|\\?([^\s;&|<>()'"\\]+))""")
VARIABLE = re.compile(r"\$(?:\{([A-Za-z_][A-Za-z0-9_]*)\}|([A-Za-z_][A-Za-z0-9_]*))")
ASSIGNMENT = re.compile(r"([A-Za-z_][A-Za-z0-9_]*)=(.*)\Z", re.S)
PUNCTUATION = "();<>|&\n"


def _without_heredocs(command):
    """The command without the bodies of its here-documents and their closing lines."""
    kept, closing = [], []
    for line in command.split("\n"):
        if closing:
            dash, word = closing[0]
            if (line.lstrip("\t") if dash else line) == word:
                closing.pop(0)
            continue
        kept.append(line)
        for match in HEREDOC.finditer(line):
            word = next(group for group in match.groups()[1:] if group is not None)
            closing.append((match.group(1), word))
    return "\n".join(kept)


def _expand(word, table):
    """word with each $NAME and ${NAME} replaced from table; None when it cannot be."""
    unknown = []

    def value(match):
        name = match.group(1) or match.group(2)
        if name not in table:
            unknown.append(name)
            return ""
        return table[name]

    out = VARIABLE.sub(value, word)
    return None if unknown or "$" in out or "`" in out else out


def _shell_step(words, table):
    """Takes into table what a simple command changes: cd, or assignments."""
    if words[0] == "cd":
        target = _expand(words[1], table) if len(words) == 2 and words[1] != "-" else None
        if target and (os.path.isabs(target) or "PWD" in table):
            table["PWD"] = os.path.normpath(os.path.join(table.get("PWD", "/"), target))
        else:
            table.pop("PWD", None)
        return
    if words[0] == "export":
        words = words[1:]
    matches = [ASSIGNMENT.match(word) for word in words]
    if not all(matches):
        return
    for match in matches:
        text = _expand(match.group(2), table)
        if text is None:
            table.pop(match.group(1), None)
        else:
            table[match.group(1)] = text


# What a scan for comments steps over: an escaped character, a continued line, a quoted text;
# the group is a comment: a # that starts a word, to the end of its line.
SHELL_COMMENT = re.compile(r"""\\[^\n]\#*|\\\n|'[^']*'|"[^"\\]*(?:\\.[^"\\]*)*"|(?<![^\s;&|()<>])(\#[^\n]*)""", re.S)


def _without_comments(command):
    """The command without its comments, their line ends kept. shlex would take a # inside a
    word for a comment too, and would drop the line end with it."""
    return SHELL_COMMENT.sub(lambda match: "" if match.group(1) else match.group(0), command)


def command_tokens(command):
    """The words and punctuation of a shell command, without its here-documents; None when it is
    not a text or cannot be read as words."""
    if not isinstance(command, str):
        return None
    lexer = shlex.shlex(_without_comments(_without_heredocs(command)), posix=True, punctuation_chars=PUNCTUATION)
    lexer.commenters = ""
    lexer.whitespace = " \t\r"
    lexer.whitespace_split = True
    try:
        return list(lexer)
    except ValueError:
        return None


def _is_punctuation(token):
    return token != "" and all(c in PUNCTUATION for c in token)


def simple_commands(tokens):
    """The words of each simple command, without its redirections."""
    commands, words, target = [], [], False
    for token in tokens:
        if _is_punctuation(token):
            target = token[0] in "<>"
            if not target:
                commands.append(words)
                words = []
        elif target:
            target = False
        else:
            words.append(token)
    commands.append(words)
    return [words for words in commands if words]


KEYWORDS = ("!", "if", "then", "elif", "else", "while", "until", "do", "{")
INTERPRETERS = ("bash", "sh", "python", "python3")


def _program_name(word):
    return word.rsplit("/", 1)[-1]


def program(words):
    """The index of the program word of a simple command, or None when it has no program."""
    index, count = 0, len(words)

    def skip(test):
        nonlocal index
        while index < count and test(words[index]):
            index += 1

    while index < count:
        word = words[index]
        if word == "for":
            return None
        if word in KEYWORDS or word in ("command", "exec", "nohup") or ASSIGNMENT.match(word):
            index += 1
        elif word == "env":
            index += 1
            skip(lambda w: w.startswith("-") or ASSIGNMENT.match(w))
        elif word == "time":
            index += 1
            skip(lambda w: w == "-p")
        elif word == "timeout":
            index += 1
            skip(lambda w: w.startswith("-"))
            index += 1      # the duration
        else:
            break
    if index >= count:
        return None
    name = _program_name(words[index])
    if name not in INTERPRETERS:
        return index
    python = name.startswith("python")
    for at in range(index + 1, count):
        option = words[at]
        if not option.startswith("-"):
            return at       # the script
        if python and option == "-m":
            return at + 1 if at + 1 < count else index
        if option == "-c" if python else not option.startswith("--") and "c" in option:
            return index    # its code is a text, not a script
    return index


# The kinds of a command, the first one winning.
KINDS = ("wait", "lock", "poll", "proofs", "test", "walden", "herdr", "git")


def _simple_kind(words):
    at = program(words)
    if at is None:
        return None
    parts = words[at].split("/")
    name = parts[-1]
    follows = next((w for w in words[at + 1:] if not w.startswith("-")), None)
    if name in ("walden", "herdr", "git"):
        return name
    if name == "wait.py":
        return "wait"
    if name == "with-lock.sh":
        return "lock"
    if name == "sleep":
        return "poll"
    if name == "run-proofs.py":
        return "proofs"
    if (name.endswith(".test.sh") or name in ("pytest", "bats")
            or (name in ("run.sh", "lint.sh") and parts[-2:-1] == ["tests"])
            or (name in ("go", "cargo", "npm", "pnpm", "yarn", "make") and follows == "test")):
        return "test"
    return None


def command_kind(tokens):
    """The kind of a command from its tokens; "other" when it matches none, or has none."""
    found = set(_simple_kind(words) for words in simple_commands(tokens or []))
    return next((kind for kind in KINDS if kind in found), "other")


# A skill name is exported in metadata capture, so a text that is not a name is not one.
SKILL_NAME = re.compile(r"[A-Za-z0-9._:-]{1,128}")
SKILL_PROMPT = re.compile(r'<skill name="([^"]+)"')
SKILL_READERS = ("cat", "head", "sed", "less", "more", "nl")
READ_TOOLS = {"pi": ("read", "path"), "claude": ("Read", "file_path")}


def _skill_name(value):
    return value if isinstance(value, str) and SKILL_NAME.fullmatch(value) else None


def _skill_of_path(path):
    """The skill of a path that ends with skills/<name>/SKILL.md, else None."""
    parts = path.split("/") if isinstance(path, str) else []
    if len(parts) < 3 or parts[-1] != "SKILL.md" or parts[-3] != "skills":
        return None
    return _skill_name(parts[-2])


def call_skills(kind, name, arguments, tokens):
    """The skills a tool call loads, in order, each once: by the Skill tool, the read tool, or a
    shell command that reads a SKILL.md. tokens are those of the command of a shell tool call."""
    arguments = arguments if isinstance(arguments, dict) else {}
    read, key = READ_TOOLS[kind]
    found = []
    if kind == "claude" and name == "Skill":
        found = [_skill_name(arguments.get("skill"))]
    elif name == read:
        found = [_skill_of_path(arguments.get(key))]
    elif name == SHELL_TOOLS[kind]:
        for words in simple_commands(tokens or []):
            at = program(words)
            if at is not None and _program_name(words[at]) in SKILL_READERS:
                found.extend(_skill_of_path(word) for word in words[at + 1:])
    return _merged([], found, MAX_CALL_SKILLS)


def _merged(skills, more, most):
    """skills with those of more that it lacks, at most `most`."""
    for name in more:
        if name and name not in skills and len(skills) < most:
            skills.append(name)
    return skills


def dispatch_runs(tokens, pwd):
    """[[agent, hash of the text or None]] of the `herdr agent prompt` runs among the tokens of a
    command that ran in pwd, in their order, at most MAX_RUNS. Only the tokens and pwd are read."""
    commands, words = [], []
    for token in tokens or []:
        if _is_punctuation(token):
            commands.append(words)
            words = []
        else:
            words.append(token)
    commands.append(words)
    table = {"PWD": pwd} if pwd else {}
    runs = []
    for words in commands:
        if not words:
            continue
        for index in range(len(words) - 2):
            if ((words[index] == "herdr" or words[index].endswith("/herdr"))
                    and words[index + 1:index + 3] == ["agent", "prompt"]):
                given = [word for word in words[index + 3:] if not word.startswith("-")]
                agent = _expand(given[0], table) if given else None
                if agent:
                    text = _expand(given[1], table) if len(given) > 1 else None
                    runs.append([agent, None if text is None else sha(text.strip(), 16)])
        _shell_step(words, table)
    return runs[:MAX_RUNS]


def _queued_text(line):
    """The text of a Claude Code line that queues a prompt taken while the agent was working,
    or None when the line is not one."""
    attachment = line.get("attachment")
    if line.get("type") != "attachment" or not isinstance(attachment, dict):
        return None
    if attachment.get("type") != "queued_command" or attachment.get("commandMode") != "prompt":
        return None
    return attachment["prompt"] if isinstance(attachment.get("prompt"), str) else None


class Reader:
    """The state of one session file at a cursor, and the records of what it reads from there."""

    def __init__(self, ctx, path, kind, generation, state):
        self.ctx, self.path, self.kind, self.generation, self.s = ctx, path, kind, generation, state
        base = os.path.basename(path)
        self.session = "%s/%s" % (kind, base[:-len(".jsonl")] if base.endswith(".jsonl") else base)
        self.records = []
        self.content = 0
        self.held = None            # Claude Code: the response that is not complete
        self.checkpoint = None      # (offset, state, number of records) at its first line
        self.args = {}              # call id -> arguments text, from this run (full capture only)
        self.prompts = {}           # offset -> prompt text, from this run (full capture only)

    # ------------------------------------------------------------ lines

    def feed(self, start, raw):
        obj = _parse_json(raw)
        if obj is None:
            return
        if self.kind == "claude" and obj.get("isSidechain") is True:
            return
        moment = _iso_seconds(obj.get("timestamp"))
        # the timestamp of a queued prompt is when it was sent, not when the line was written
        queued = self.kind == "claude" and _queued_text(obj) is not None
        try:
            if self.kind == "pi":
                self.pi_line(start, obj, moment)
            else:
                self.claude_line(start, obj, moment)
        except (TypeError, ValueError, KeyError, AttributeError, IndexError, OverflowError, RecursionError):
            pass    # a line of a shape nobody foresaw is skipped: it never stops the file
        if moment is not None and not queued:
            self.s["time"] = _fmt(moment)
            if self.s["first"] is None:
                self.s["first"] = self.s["time"]

    def pi_line(self, start, obj, moment):
        s, kind = self.s, obj.get("type")
        if kind == "session":
            s["conversation"] = _name(obj.get("id")) or s["conversation"]
            s["cwd"] = _name(obj.get("cwd")) or s["cwd"]
        elif kind == "session_info":
            s["agent"] = _name(obj.get("name")) or s["agent"]
        elif kind == "model_change":
            s["model"] = _name(obj.get("modelId")) or s["model"]
            s["cmodel"] = _name(obj.get("modelId")) or s["cmodel"]
            s["provider"] = _name(obj.get("provider")) or s["provider"]
        elif kind == "compaction":
            self.compaction(start, _name(obj.get("id")), obj.get("usage"), moment, obj.get("tokensBefore"))
        elif kind == "message" and isinstance(obj.get("message"), dict):
            message = obj["message"]
            role = message.get("role")
            if role == "user":
                self.complete_turn()
                when = _ms_seconds(message.get("timestamp"))
                text = _text_parts(message.get("content")) or ""
                self.prompt(start, text, when if when is not None else moment)
                match = SKILL_PROMPT.match(text)
                s["skill"] = _skill_name(match.group(1)) if match else None
            elif role == "assistant":
                self.complete_turn()
                self.pi_response(start, obj, message, moment)
            elif role == "toolResult":
                self.pi_result(message, moment)

    def claude_line(self, start, obj, moment):
        s, kind = self.s, obj.get("type")
        s["conversation"] = _name(obj.get("sessionId")) or s["conversation"]
        s["agent"] = _name(obj.get("agentName")) or s["agent"]
        s["cwd"] = _name(obj.get("cwd")) or s["cwd"]
        message = obj.get("message") if isinstance(obj.get("message"), dict) else None
        if kind == "assistant" and message is not None:
            self.claude_part(start, message, moment)
        elif kind == "user" and message is not None:
            content = message.get("content")
            results = [p for p in content if isinstance(p, dict) and p.get("type") == "tool_result"] \
                if isinstance(content, list) else []
            if results:
                s["prompt"] = None
                s["skill"] = None
                for part in results:
                    self.claude_result(part, moment)
                return
            if isinstance(content, str) or (isinstance(content, list) and any(
                    isinstance(p, dict) and p.get("type") == "text" for p in content)):
                self.take_queued()
                self.finalize_held()
                self.complete_turn()
                self.prompt(start, _text_parts(content) or "", moment,
                            summary=obj.get("isCompactSummary") is True)
        elif kind == "system" and obj.get("subtype") == "compact_boundary":
            meta = obj.get("compactMetadata") if isinstance(obj.get("compactMetadata"), dict) else {}
            self.compaction(start, _name(obj.get("uuid")), None, moment, meta.get("preTokens"),
                            meta.get("postTokens"), meta.get("durationMs"))
        elif kind == "cost-state":      # the running total of the session; the last line counts
            total = _number(obj.get("totalCostUSD"))
            s["cost"] = None if total is None else str(total)
        elif _queued_text(obj) is not None:
            self.queue(start, _queued_text(obj), moment)

    # ------------------------------------------------------------ prompts and items

    def prompt(self, start, text, when, summary=False):
        """A prompt line. when is its time in seconds; a compaction summary was not sent to the agent."""
        s = self.s
        if not summary:
            moment = when if when is not None else _dec(s["time"])
            nanos = None if moment is None else _time_ns(moment)
            s["asked"] = None if nanos is None else [sha(text.strip(), 16), nanos]
        item = self.prompt_item(text)
        if item:
            s["item"] = item
        s["prompt"] = start
        s["skill"] = None
        if self.ctx.full:
            self.prompts = {start: text[:MAX_KEPT]}

    def queue(self, start, text, when):
        """A prompt taken while the agent was working: noted, and handled by take_queued."""
        moment = when if when is not None else _dec(self.s["time"])
        nanos = None if moment is None else _time_ns(moment)
        self.s["queued"].append([start, nanos, sha(text.strip(), 16), self.prompt_item(text)])
        del self.s["queued"][:-MAX_QUEUED]

    def take_queued(self):
        """The queued prompts take effect, in their order: before the response they reach."""
        s = self.s
        queued, s["queued"] = s["queued"], []
        for offset, when, digest, item in queued:
            self.finalize_held()
            self.complete_turn()
            if item:
                s["item"] = item
            s["prompt"] = offset
            s["skill"] = None
            s["asked"] = None if when is None else [digest, when]

    def prompt_item(self, text):
        items = self.ctx.items
        match = re.match(r"^\s*Item (" + ID_CHARS + r"+):", text)
        if match and match.group(1) in items:
            return match.group(1)
        found = [i for i in items if re.search(r"(?<!" + ID_CHARS + r")board/" + re.escape(i) + "-", text)]
        return found[0] if len(found) == 1 else None

    def choose(self, names):
        """(item, source) of a response or a compaction: prompt, path, holder, or (None, None)."""
        s, items = self.s, self.ctx.items
        if s["item"] in items:
            return s["item"], "prompt"
        if names:
            wanted = [i for i, row in items.items() if row["worktree"] in names]
            if len(wanted) == 1:
                return wanted[0], "path"
        if s["agent"]:
            held = [i for i, row in items.items() if s["agent"] in row["holders"]]
            if len(held) == 1:
                return held[0], "holder"
        return None, None

    # ------------------------------------------------------------ records

    def agent_attrs(self):
        attrs = {"agent.kind": self.kind}
        name = self.s["agent"]
        if name:
            attrs["agent.name"] = name
            attrs["gen_ai.agent.name"] = name
            if name in self.ctx.roles:
                attrs["agent.role"] = self.ctx.roles[name]
            if name in self.ctx.panes:
                attrs["agent.pane"] = self.ctx.panes[name]
        return attrs

    def item_attrs(self, item, source):
        if not item:
            return {}
        return {"factory.item.id": item, "factory.item.source": source}

    def scope(self, item, names=None):
        """The factory.scope of what a response, or a compaction, makes."""
        if item:
            return "item"
        if self.ctx.roles.get(self.s["agent"]) == "tester":
            return "integration"
        return "integration" if names and "_integration" in names else "round"

    def session_span(self, key):
        """The span identifier of the open agent.session of a trace of this file."""
        return self.span_id("agent.session", "%s\0%d" % (key, self.s["stretch"].get(key, 0)))

    def open_session(self, item):
        """The open session of the trace of item."""
        return self.s["traces"].setdefault(item or "", {"start": None, "end": None, "asks": [], "skills": []})

    def in_session(self, item, times):
        """Takes a child into the open session of its trace; the span identifier of that session."""
        key = item or ""
        entry = self.open_session(item)
        if entry["start"] is None or times[0] < entry["start"]:
            entry["start"] = times[0]
        if entry["end"] is None or times[1] > entry["end"]:
            entry["end"] = times[1]
        return self.session_span(key)

    def session_links(self, asks, dispatches):
        """The links of a session to the tool calls that sent its prompts: the dispatch to its agent
        that ran at the time of a prompt; of several, the one with its text, else the latest."""
        links, seen = [], set()
        for digest, when in asks:
            ran = [d for d in dispatches if d[0] == self.s["agent"] and d[2] <= when <= d[3]]
            if not ran:
                continue
            same = {d[5]: d for d in ran if d[1] == digest}
            chosen = next(iter(same.values())) if len(same) == 1 else max(ran, key=lambda d: d[2])
            if chosen[5] not in seen:
                seen.add(chosen[5])
                links.append({"trace_id": chosen[4], "span_id": chosen[5]})
        return links

    def close_sessions(self, dispatches):
        """One agent.session record per open trace; what the next turn opens has another stretch."""
        s = self.s
        for key in sorted(s["traces"]):
            entry = s["traces"][key]
            if entry["start"] is None:
                continue
            attrs = {}
            if s["conversation"]:
                attrs["gen_ai.conversation.id"] = s["conversation"]
            if key:
                attrs["factory.item.id"] = key
            attrs.update(self.agent_attrs())
            attrs["factory.scope"] = self.scope(key or None)
            if entry["skills"]:
                attrs["factory.skills.loaded"] = ",".join(entry["skills"])
            parent = item_span_id(self.ctx.round_id, key) if key else self.ctx.round_span
            self.add_nanos("agent.session", self.session_span(key), parent, key or None,
                           (entry["start"], entry["end"]), None, attrs, {},
                           self.session_links(entry["asks"], dispatches))
            s["stretch"][key] = s["stretch"].get(key, 0) + 1
        s["traces"] = {}

    def times(self, start, end):
        """(start, end) in integer nanoseconds, with the fallbacks of the design, or None."""
        if start is None:
            start = end
        if end is None:
            end = start
        if start is None:
            start = end = _dec(self.s["time"])
        if start is None:
            return None
        if start > end:
            start = end
        first, last = _time_ns(start), _time_ns(end)
        if first is None or last is None:
            return None
        return first, last

    def add(self, name, span_id, parent, item, start, end, status, attrs, content, links):
        """The span record with these Decimal times; (start, end) in nanoseconds, or None
        when no time is known and no record is made."""
        times = self.times(start, end)
        if times is not None:
            self.add_nanos(name, span_id, parent, item, times, status, attrs, content, links)
        return times

    def add_nanos(self, name, span_id, parent, item, times, status, attrs, content, links):
        """Every span of a session goes through here. One of an item gets the phase the item was
        in when the span started."""
        phase = self.ctx.phase_at(item, times[0]) if item else None
        if phase:
            attrs["factory.item.phase"] = phase
        content = {k: v for k, v in content.items() if v}
        for text in content.values():
            self.content += min(len(text.encode("utf-8", "replace")), MAX_TEXT)
        self.records.append({
            "kind": "span", "name": name, "item": item, "start": times[0], "end": times[1],
            "span_id": span_id, "parent_span_id": parent, "status": status, "status_message": None,
            "attrs": attrs, "content": content if self.ctx.full else {}, "links": links})

    def tokens(self, attrs, inp, out, read, write):
        attrs["gen_ai.usage.input_tokens"] = _tokens(inp) + _tokens(read) + _tokens(write)
        attrs["gen_ai.usage.output_tokens"] = _tokens(out)
        attrs["gen_ai.usage.cache_read.input_tokens"] = _tokens(read)
        attrs["gen_ai.usage.cache_creation.input_tokens"] = _tokens(write)

    def pi_cost(self, attrs, usage):
        cost = usage.get("cost")
        if isinstance(cost, dict):
            cost = cost.get("total")
        cost = _number(cost)
        if cost is not None:
            attrs["factory.cost.estimated_usd"] = Decimal(cost)

    def span_id(self, name, key):
        return sha("%s\0%s\0%s" % (name, self.session, key), 16)

    def emit_response(self, rid, attrs, start, end, item, source, scope, content, failure, skill=None):
        """A complete response: its gen_ai.chat record, and its turn, which opens. The span
        identifier of the agent.turn span that the turn will become. failure is that of
        model_failure; skill, the one its prompt loaded."""
        turn = self.span_id("agent.turn", rid)
        asked, self.s["asked"] = self.s["asked"], None
        if asked:       # the prompt this response answers goes into the open session of its trace
            asks = self.open_session(item)["asks"]
            asks.append(asked)
            del asks[:-MAX_ASKS]
        attrs.update(self.agent_attrs())
        attrs.update(self.item_attrs(item, source))
        attrs["factory.scope"] = scope
        if failure:
            attrs["error.type"] = failure[0]
        times = self.add("gen_ai.chat", self.span_id("gen_ai.chat", rid), turn, item, start, end,
                         "error" if failure else None, attrs, content, [])
        if times is not None and failure:
            self.records[-1]["status_message"] = failure[1]
        self.s["turn"] = {"id": rid, "span": turn, "item": item, "source": source, "scope": scope,
                          "start": times[0] if times else None, "end": times[1] if times else None,
                          "skills": [skill] if skill else []}
        return turn

    def widen_turn(self, span_id, times):
        """The open turn takes in the times of a child of its span."""
        turn = self.s["turn"]
        if turn is None or turn["span"] != span_id or times is None:
            return
        if turn["start"] is None or times[0] < turn["start"]:
            turn["start"] = times[0]
        if turn["end"] is None or times[1] > turn["end"]:
            turn["end"] = times[1]

    def complete_turn(self):
        """The agent.turn record of the open turn. A call of it without a result is dropped."""
        turn = self.s["turn"]
        if turn is None:
            return
        self.s["turn"] = None
        self.s["calls"] = [c for c in self.s["calls"] if c["parent"] != turn["span"]]
        if turn["start"] is None:
            return
        attrs = {}
        if self.s["conversation"]:
            attrs["gen_ai.conversation.id"] = self.s["conversation"]
        attrs.update(self.agent_attrs())
        attrs.update(self.item_attrs(turn["item"], turn["source"]))
        attrs["factory.scope"] = turn["scope"]
        if turn["skills"]:
            attrs["factory.skills.loaded"] = ",".join(turn["skills"])
        links = [{"trace_id": self.ctx.round_trace, "span_id": self.ctx.round_span}] if turn["item"] else []
        times = (turn["start"], turn["end"])
        self.add_nanos("agent.turn", turn["span"], self.in_session(turn["item"], times), turn["item"], times,
                       None, attrs, {}, links)
        _merged(self.open_session(turn["item"])["skills"], turn["skills"], MAX_SKILLS)

    def compaction(self, start, entry_id, usage, moment, before, after=None, duration=None):
        """The agent.compaction record of a compaction line: before and after are the sizes of
        the context in tokens, duration in milliseconds, each when the session records it."""
        item, source = self.choose(None)
        entry_id = entry_id or "@%d:%d" % (self.generation, start)
        attrs = {"gen_ai.operation.name": "compaction"}
        if self.s["conversation"]:
            attrs["gen_ai.conversation.id"] = self.s["conversation"]
        if self.s["cmodel"]:
            attrs["gen_ai.request.model"] = self.s["cmodel"]
        for key, value in (("before", before), ("after", after)):
            if _count(value) is not None:
                attrs["factory.compaction.tokens_" + key] = value
        if isinstance(usage, dict):
            self.tokens(attrs, usage.get("input"), usage.get("output"), usage.get("cacheRead"), usage.get("cacheWrite"))
            self.pi_cost(attrs, usage)
        attrs.update(self.agent_attrs())
        attrs.update(self.item_attrs(item, source))
        attrs["factory.scope"] = self.scope(item)
        end = moment if moment is not None else _dec(self.s["time"])
        begin = _dec(self.s["time"])        # the line before it
        if _count(duration) is not None and end is not None:
            begin = max(end - Decimal(duration) / 1000, Decimal(0))
        times = self.times(begin, end)
        if times is not None:
            self.add_nanos("agent.compaction", self.span_id("agent.compaction", entry_id),
                           self.in_session(item, times), item, times, None, attrs, {}, [])

    # ------------------------------------------------------------ tool calls

    def read_call(self, name, arguments):
        """What the cursor keeps of the arguments of a tool call: the dispatches of its command,
        from the folder the line that holds it ran in, and the kind of a shell tool call."""
        command = arguments.get("command") if isinstance(arguments, dict) else None
        shell = name == SHELL_TOOLS[self.kind]
        # one reading of the command serves everything; a command that nothing asks about is not read
        tokens = command_tokens(command) if shell or (isinstance(command, str) and "herdr" in command) else None
        return {"dispatch": dispatch_runs(tokens, self.s["cwd"]),
                "kind": command_kind(tokens) if shell else None,
                "skills": call_skills(self.kind, name, arguments, tokens)}

    def pending(self, call_id, name, parent, item, source, scope, when, line, reading):
        """A tool call whose result is not read yet, as the cursor keeps it."""
        return dict(reading, id=call_id, parent=parent, item=item, source=source, scope=scope,
                    name=name, start=_fmt(when), line=line)

    def pend(self, call):
        calls = self.s["calls"]
        calls[:] = [c for c in calls if c["id"] != call["id"]]
        calls.append(call)
        del calls[:-MAX_CALLS]

    def pop_call(self, call_id):
        calls = self.s["calls"]
        for index in range(len(calls) - 1, -1, -1):
            if calls[index]["id"] == call_id:
                return calls.pop(index)
        return None

    def reread(self, offset):
        """The JSON object of the complete line at offset, or None."""
        try:
            with open(self.path, "rb") as handle:
                handle.seek(offset)
                line = handle.readline()
        except OSError:
            return None
        if not line.endswith(b"\n"):
            return None
        return _parse_json(line)

    def call_arguments(self, call):
        if call["id"] in self.args:
            return self.args[call["id"]]
        obj = self.reread(call["line"])
        if obj is None:
            return None
        message = obj.get("message") if isinstance(obj.get("message"), dict) else {}
        if self.kind == "pi":
            if obj.get("type") != "message" or message.get("role") != "assistant":
                return None
            kinds, key = "toolCall", "arguments"
        else:
            if obj.get("type") != "assistant":
                return None
            kinds, key = "tool_use", "input"
        content = message.get("content")
        for part in content if isinstance(content, list) else []:
            if isinstance(part, dict) and part.get("type") == kinds and part.get("id") == call["id"]:
                return _dumps(part[key]) if key in part else None
        return None

    def prompt_text(self, offset):
        if offset in self.prompts:
            return self.prompts[offset]
        obj = self.reread(offset)
        if obj is None:
            return None
        if self.kind == "claude" and _queued_text(obj) is not None:
            return None if obj.get("isSidechain") is True else _queued_text(obj)
        message = obj.get("message") if isinstance(obj.get("message"), dict) else {}
        if self.kind == "pi":
            if obj.get("type") != "message" or message.get("role") != "user":
                return None
            return _text_parts(message.get("content"))
        content = message.get("content")
        if obj.get("type") != "user" or obj.get("isSidechain") is True:
            return None
        if isinstance(content, list) and any(isinstance(p, dict) and p.get("type") == "tool_result" for p in content):
            return None
        return _text_parts(content)

    def failure(self, name, content):
        """Why the call of this tool failed, from the content of its result."""
        return tool_failure(self.kind, name, _text_parts(content) or "", self.ctx.cleaner if self.ctx.full else None)

    def emit_call(self, call, end, failure, text, duration):
        """The agent.tool_call record of a call whose result is read; failure is None when it
        did not fail."""
        if self.kind == "pi":
            start = None
            if end is not None:
                start = max(end - Decimal(duration) / 1000, Decimal(0))
        else:
            start = _dec(call["start"])
        attrs = {"gen_ai.operation.name": "execute_tool", "gen_ai.tool.call.id": call["id"]}
        if call["name"]:
            attrs["gen_ai.tool.name"] = call["name"]
        attrs.update(self.agent_attrs())
        attrs.update(self.item_attrs(call["item"], call["source"]))
        attrs["factory.scope"] = call["scope"]
        if call["name"] == SHELL_TOOLS[self.kind]:
            attrs["factory.cmd.kind"] = call["kind"] or "other"     # None: saved by an earlier version
        if call["skills"]:
            attrs["factory.skill.name"] = call["skills"][0]
        if failure:
            attrs["error.type"] = failure["type"]
            attrs["factory.tool.timed_out"] = failure["type"] == "command_timeout"
            if failure["code"] is not None:
                attrs["process.exit_code"] = failure["code"]
        content = {}
        if self.ctx.full:
            content["gen_ai.tool.call.arguments"] = self.call_arguments(call)
            content["gen_ai.tool.call.result"] = text
        times = self.add("agent.tool_call", self.span_id("agent.tool_call", call["id"]), call["parent"],
                         call["item"], start, end, "error" if failure else None, attrs, content, [])
        if times is not None and failure:
            self.records[-1]["status_message"] = failure["message"]
        self.widen_turn(call["parent"], times)
        turn = self.s["turn"]
        if times is not None and turn is not None and turn["span"] == call["parent"]:
            _merged(turn["skills"], call["skills"], MAX_SKILLS)
        if times is not None and call["dispatch"]:
            record = self.records[-1]
            trace = trace_id(self.ctx.round_id, call["item"])
            record["dispatches"] = [[agent, digest, times[0], times[1], trace, record["span_id"]]
                                    for agent, digest in call["dispatch"]]
            self.ctx.dispatches.extend(record["dispatches"])

    # ------------------------------------------------------------ pi

    def pi_response(self, start, obj, message, moment):
        s = self.s
        rid = _name(obj.get("id")) or "@%d:%d" % (self.generation, start)
        content = message.get("content") if isinstance(message.get("content"), list) else []
        calls, names, thinking, texts = [], set(), [], []
        for part in content:
            if not isinstance(part, dict):
                continue
            kind = part.get("type")
            if kind == "toolCall" and _name(part.get("id")):
                text = _dumps(part["arguments"]) if "arguments" in part else None
                if text:
                    names.update(WORKTREE_PATH.findall(text))
                    if self.ctx.full:
                        self.args[part["id"]] = text[:MAX_KEPT]
                calls.append((part["id"], _name(part.get("name")), moment,
                              self.read_call(part.get("name"), part.get("arguments"))))
            elif self.ctx.full and kind == "thinking" and isinstance(part.get("thinking"), str):
                thinking.append(part["thinking"])
            elif self.ctx.full and kind == "text" and isinstance(part.get("text"), str):
                texts.append(part["text"])
        item, source = self.choose(names)
        usage = message.get("usage") if isinstance(message.get("usage"), dict) else {}
        attrs = {"gen_ai.operation.name": "chat"}
        provider = _name(message.get("provider")) or s["provider"]
        model = _name(message.get("model")) or s["model"]
        s["cmodel"] = model or s["cmodel"]
        if provider:
            attrs["gen_ai.provider.name"] = provider
        if model:
            attrs["gen_ai.request.model"] = model
        if _name(message.get("responseModel")):
            attrs["gen_ai.response.model"] = message["responseModel"]
        elif model:
            attrs["gen_ai.response.model"] = model
            attrs["factory.model.inferred"] = True
        if _name(message.get("responseId")):
            attrs["gen_ai.response.id"] = message["responseId"]
        if s["conversation"]:
            attrs["gen_ai.conversation.id"] = s["conversation"]
        self.tokens(attrs, usage.get("input"), usage.get("output"), usage.get("cacheRead"), usage.get("cacheWrite"))
        self.pi_cost(attrs, usage)
        begin = _ms_seconds(message.get("timestamp"))
        if begin is None:
            begin = moment if moment is not None else _dec(s["time"])
        duration = _count(message.get("durationMs"))
        duration = duration if duration is not None and duration >= 0 else 0
        end = begin + Decimal(duration) / 1000 if begin is not None else None
        content_texts = self.turn_content(s["prompt"], thinking, texts)
        skill = s["skill"]
        s["prompt"] = None
        s["skill"] = None
        scope = self.scope(item, names)
        failure = model_failure(message.get("stopReason"), usage.get("output"), _name(message.get("responseId")),
                                message.get("errorMessage"), self.ctx.cleaner if self.ctx.full else None)
        span_id = self.emit_response(rid, attrs, begin, end, item, source, scope, content_texts, failure, skill)
        for call_id, name, when, reading in calls:
            self.pend(self.pending(call_id, name, span_id, item, source, scope,
                                   when if when is not None else _dec(s["time"]), start, reading))

    def turn_content(self, prompt, thinking, texts):
        if not self.ctx.full:
            return {}
        return {"factory.prompt": self.prompt_text(prompt) if prompt is not None else None,
                "factory.thinking": "\n".join(thinking), "factory.completion": "\n".join(texts)}

    def pi_result(self, message, moment):
        self.s["prompt"] = None
        self.s["skill"] = None
        call = self.pop_call(message.get("toolCallId"))
        if call is None:
            return
        end = _ms_seconds(message.get("timestamp"))
        if end is None:
            end = moment if moment is not None else _dec(self.s["time"])
        duration = _count(message.get("durationMs"))
        duration = duration if duration is not None and duration >= 0 else 0
        text = _text_parts(message.get("content")) if self.ctx.full else None
        failure = self.failure(call["name"], message.get("content")) if message.get("isError") is True else None
        self.emit_call(call, end, failure, (text or "")[:MAX_KEPT], duration)

    # ------------------------------------------------------------ Claude Code

    def claude_part(self, start, message, moment):
        model = message.get("model")
        if isinstance(model, str) and model.startswith("<"):
            return
        s, held, last = self.s, self.held, self.s["last"]
        mid = _name(message.get("id"))
        if mid and last and last["id"] == mid and not (held and held["id"] == mid):
            self.late_part(start, message, moment)
            return
        if not (held and mid and held["id"] == mid):
            self.take_queued()
            self.finalize_held()
            self.complete_turn()
            self.checkpoint = (start, _copy_session(s), len(self.records))
            prompt, s["prompt"] = s["prompt"], None
            begin = _dec(s["time"])
            self.held = {"id": mid, "first": start, "begin": begin if begin is not None else moment,
                         "end": None, "usage": None, "model": None, "calls": [], "results": {}, "names": set(),
                         "thinking": [], "texts": [], "prompt": prompt}
            # known from its first line: a compact_boundary may come while the response is held
            s["cmodel"] = _name(model) or s["cmodel"]
        held = self.held
        content = message.get("content")
        if isinstance(content, str):
            content = [{"type": "text", "text": content}]
        for part in content if isinstance(content, list) else []:
            if not isinstance(part, dict):
                continue
            kind = part.get("type")
            if kind == "tool_use" and _name(part.get("id")):
                if all(c[0] != part["id"] for c in held["calls"]):
                    held["calls"].append((part["id"], _name(part.get("name")),
                                          moment if moment is not None else _dec(s["time"]), start,
                                          self.read_call(part.get("name"), part.get("input"))))
                text = _dumps(part["input"]) if "input" in part else None
                if text:
                    held["names"].update(WORKTREE_PATH.findall(text))
                    if self.ctx.full:
                        self.args[part["id"]] = text[:MAX_KEPT]
            elif self.ctx.full and kind == "thinking" and isinstance(part.get("thinking"), str):
                held["thinking"].append(part["thinking"])
            elif self.ctx.full and kind == "text" and isinstance(part.get("text"), str):
                held["texts"].append(part["text"])
        held["usage"] = message.get("usage") if isinstance(message.get("usage"), dict) else {}
        held["model"] = _name(message.get("model")) or held["model"]
        if moment is not None:
            held["end"] = moment

    def late_part(self, start, message, moment):
        s, last = self.s, self.s["last"]
        if s["turn"] is None or s["turn"]["span"] != last["span"]:
            return
        content = message.get("content")
        for part in content if isinstance(content, list) else []:
            if isinstance(part, dict) and part.get("type") == "tool_use" and _name(part.get("id")):
                text = _dumps(part["input"]) if "input" in part else None
                if text and self.ctx.full:
                    self.args[part["id"]] = text[:MAX_KEPT]
                self.pend(self.pending(part["id"], _name(part.get("name")), last["span"], last["item"],
                                       last["source"], s["turn"]["scope"],
                                       moment if moment is not None else _dec(s["time"]), start,
                                       self.read_call(part.get("name"), part.get("input"))))

    def claude_result(self, part, moment):
        call_id = part.get("tool_use_id")
        text = None
        if self.ctx.full:
            text = (_text_parts(part.get("content")) or "")[:MAX_KEPT]
        end = moment if moment is not None else _dec(self.s["time"])

        def failure(name):
            return self.failure(name, part.get("content")) if part.get("is_error") is True else None

        held = self.held
        waiting = next((c for c in held["calls"] if c[0] == call_id), None) if held is not None else None
        if waiting is not None:
            held["results"].setdefault(call_id, (end, failure(waiting[1]), text))
            return
        call = self.pop_call(call_id)
        if call is not None:
            self.emit_call(call, end, failure(call["name"]), text, 0)

    def finalize_held(self):
        """The response that was held is complete: its records, its pending calls, `last`."""
        held, s = self.held, self.s
        if held is None:
            return
        self.held = None
        rid = held["id"] or "@%d:%d" % (self.generation, held["first"])
        item, source = self.choose(held["names"])
        usage = held["usage"] or {}
        attrs = {"gen_ai.operation.name": "chat", "gen_ai.provider.name": "anthropic"}
        if held["model"]:
            attrs["gen_ai.request.model"] = held["model"]
            attrs["gen_ai.response.model"] = held["model"]
        if held["id"]:
            attrs["gen_ai.response.id"] = held["id"]
        if s["conversation"]:
            attrs["gen_ai.conversation.id"] = s["conversation"]
        self.tokens(attrs, usage.get("input_tokens"), usage.get("output_tokens"),
                    usage.get("cache_read_input_tokens"), usage.get("cache_creation_input_tokens"))
        texts = self.turn_content(held["prompt"], held["thinking"], held["texts"])
        end = held["end"] if held["end"] is not None else held["begin"]
        scope = self.scope(item, held["names"])
        failure = model_failure(None, usage.get("output_tokens"), held["id"], None, None)
        span_id = self.emit_response(rid, attrs, held["begin"], end, item, source, scope, texts, failure)
        for call_id, name, when, line, reading in held["calls"]:
            call = self.pending(call_id, name, span_id, item, source, scope, when, line, reading)
            if call_id in held["results"]:
                result = held["results"][call_id]
                self.emit_call(call, result[0], result[1], result[2], 0)
            else:
                self.pend(call)
        s["last"] = {"id": held["id"], "span": span_id, "item": item, "source": source} if held["id"] else None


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


def run_once(cfg, final=False):
    ok, detail = export_pass(cfg, final)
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
                    ok, detail, _count = sample(cfg)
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


# ---------------------------------------------------------------- the sampler

STATUS_SECONDS = 60
PHASES = ("queued", "preparation", "reproduction", "spec", "round 0", "implementation", "review", "delta",
          "ready", "integrated", "delivered", "merged", "done", "dropped")
UNITS = {"factory.items": "{item}", "factory.agents": "{agent}", "factory.questions.blocking": "{question}",
         "factory.questions.non_blocking": "{question}", "factory.lock.held_seconds": "s",
         "factory.disk.free_gb": "GBy", "factory.disk.min_free_gb": "GBy", "factory.attention.count": "{line}"}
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
                                        "factory.item.phase.entry_seen": last[1] is not None}})
            left = last[2] if last else None
            lines.append({"v": 1, "time": when, "item": item, "from": left, "to": phase})
            log.setdefault(item, []).append((ns_of(when), left, phase, "%.6f" % when))
        # the log first: a sample killed between the two loses the span and never sends it twice
        append_lines("phases.jsonl", lines)
        append_lines(SOURCE, spans)
    finally:
        os.close(lock)
    return moment, log, len(spans)


# ---------------------------------------------------------------- the sampler state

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

    def number_map(value):
        return isinstance(value, dict) and all(number(v) for v in value.values())
    if not number_map(data.get("asked", {})):
        return False
    opened = data.get("opened", {})
    if not isinstance(opened, dict) or not all(number_map(v) for v in opened.values()):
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
    return {"version": 1, "questions": dict(data.get("questions", {})),
            "asked": dict(data.get("asked", {})), "opened": dict(data.get("opened", {})),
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


def disk_limit():
    """The free gigabytes under which bin/status.py lists the disk under Attention, read from the
    environment as it reads it; None for a value that int refuses."""
    try:
        return int(os.environ.get("FACTORY_LOW_DISK_GB") or 20)
    except ValueError:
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
        for entry in agents:
            if isinstance(entry, dict) and isinstance(entry.get("name"), str) and isinstance(entry.get("status"), str):
                attrs = {"agent.name": entry["name"], "agent.status": entry["status"]}
                if isinstance(entry.get("role"), str) and entry["role"]:
                    attrs["agent.role"] = entry["role"]
                out.append(("factory.agents", attrs, 1))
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
    limit = disk_limit()
    if limit is not None:
        out.append(("factory.disk.min_free_gb", {}, limit))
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


COMMIT_LIMIT = 1000
GIT_SECONDS = 30


def _worktree_folders():
    """The folders wt/<repo>/<name> of this factory in the order of their paths, but _main and the
    names that start with a dot."""
    def inside(folder):
        try:
            names = sorted(os.listdir(folder))
        except OSError:
            return []
        paths = [os.path.join(folder, n) for n in names if n != "_main" and not n.startswith(".")]
        return [p for p in paths if os.path.isdir(p)]
    return [worktree for repo in inside(os.path.join(ROOT, "wt")) for worktree in inside(repo)]


def _git(folder, options, args):
    """The output of git in the folder, as bytes; None when it cannot be run or fails."""
    import subprocess
    env = dict(os.environ, GIT_OPTIONAL_LOCKS="0")
    for name in ("GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY"):
        env.pop(name, None)
    try:
        done = subprocess.run(["git"] + options + ["-C", folder] + args, stdin=subprocess.DEVNULL,
                              stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, env=env, timeout=GIT_SECONDS)
    except (OSError, subprocess.TimeoutExpired):
        return None
    return done.stdout if done.returncode == 0 else None


def _parse_commits(out):
    """[commit] from the log of _read_worktree, newest first; None when a header does not parse."""
    commits = []
    # A commit starts where the byte comes before an identifier and a unit separator: a subject may hold it too.
    for chunk in re.split(rb"\x1e(?=[0-9a-f]{40}(?:[0-9a-f]{24})?\x1f)", out)[1:]:
        lines = chunk.split(b"\n")
        header = lines[0].split(b"\x1f", 3)
        if len(header) != 4 or not re.fullmatch(rb"[0-9a-f]{40}|[0-9a-f]{64}", header[0]) or not header[2].isdigit():
            return None
        files = added = deleted = 0
        for line in lines[1:]:
            parts = line.split(b"\t", 2)
            if len(parts) != 3:
                continue
            files += 1
            added += int(parts[0]) if parts[0].isdigit() else 0         # "-": a binary file
            deleted += int(parts[1]) if parts[1].isdigit() else 0
        commits.append({"id": header[0].decode("ascii"), "merge": len(header[1].split()) > 1,
                        "time": int(header[2]), "subject": header[3].decode("utf-8", "replace"),
                        "files": files, "added": added, "deleted": deleted})
    return commits


def _read_worktree(folder):
    """The worktree of the factory in that folder: its top folder, its branch ("" for a detached
    HEAD) and the commits of HEAD that no remote-tracking branch reaches; None when git fails."""
    out = _git(folder, [], ["rev-parse", "--show-toplevel", "--symbolic-full-name", "HEAD"])
    lines = os.fsdecode(out).split("\n") if out is not None else []
    if len(lines) < 2 or os.path.realpath(lines[0]) != os.path.realpath(folder):
        return None
    own = _git(folder, [], ["rev-list", "--first-parent", "--max-count=%d" % COMMIT_LIMIT,
                            "HEAD", "--not", "--remotes"])
    if own is None:
        return None
    log = _git(folder, ["-c", "log.showSignature=false"],
               ["log", "--no-color", "--no-renames", "--max-count=%d" % COMMIT_LIMIT,
                "--format=%x1e%H%x1f%P%x1f%ct%x1f%s", "--numstat", "HEAD", "--not", "--remotes"])
    commits = _parse_commits(log) if log is not None else None
    if commits is None:
        return None
    ref = lines[1]
    return {"folder": folder, "top": lines[0], "commits": commits, "own": set(own.decode("ascii", "replace").split()),
            "branch": ref[len("refs/heads/"):] if ref.startswith("refs/heads/") else ""}


def _commit_record(commit, worktree, item, agent):
    attrs = {"vcs.ref.head.revision": commit["id"], "vcs.ref.head.name": worktree["branch"],
             "worktree": worktree["top"], "factory.git.merge": commit["merge"], "agent.name": agent}
    if not commit["merge"]:
        attrs.update({"factory.git.files_changed": commit["files"], "factory.git.lines_added": commit["added"],
                      "factory.git.lines_deleted": commit["deleted"]})
    return _log(commit["time"], "factory.git.commit", "commit " + commit["id"][:12], item, attrs,
                {"factory.git.subject": commit["subject"]})


def _recorded_commits():
    """The commits of commits.txt, which are never recorded again; None when it cannot be read. It
    is a file of its own, so that a lifecycle.json set aside does not count a commit twice."""
    try:
        with open(state_path("commits.txt"), "rb") as handle:
            lines = handle.read().split(b"\n")
    except FileNotFoundError:
        return set()
    except OSError:
        return None
    return set(line.decode("ascii") for line in lines if re.fullmatch(rb"[0-9a-f]{40}|[0-9a-f]{64}", line))


def _record_commits(ids):
    fd = os.open(state_path("commits.txt"), os.O_WRONLY | os.O_APPEND | os.O_CREAT, 0o644)
    try:
        write_line(fd, "".join(i + "\n" for i in ids).encode("ascii"))
    finally:
        os.close(fd)


def _commit_records():
    """(records, ids): one factory.git.commit record per new commit of the worktrees that
    commits.txt does not have, oldest first within each worktree. A commit belongs to the first
    worktree whose first parents reach it, else to the first whose HEAD reaches it, so that the
    commits of an item merged elsewhere stay with the item."""
    recorded = _recorded_commits()
    if recorded is None:
        return [], []
    worktrees = [w for w in map(_read_worktree, _worktree_folders()) if w is not None]
    owner = {}
    for own_only in (True, False):
        for worktree in worktrees:
            for commit in worktree["commits"]:
                if not own_only or commit["id"] in worktree["own"]:
                    owner.setdefault(commit["id"], worktree)
    items = read_items()
    records, ids = [], []
    for worktree in worktrees:
        new = [c for c in reversed(worktree["commits"]) if owner[c["id"]] is worktree and c["id"] not in recorded]
        if not new:
            continue
        item = item_of(worktree["folder"])
        holders = items.get(item, {}).get("holders", set())
        agent = next(iter(holders)) if len(holders) == 1 else ""
        records.extend(_commit_record(c, worktree, item, agent) for c in new)
        ids.extend(c["id"] for c in new)
    return records, ids


def _item_log(rid, phases, moment, event, body, item, attrs, content, severity="INFO"):
    """A log of a board. One that names an item carries the item, its phase at the time of the log
    and the identifier of the item.phase span of that phase."""
    record = _log(moment, event, body, item, attrs, content, severity)
    if item:
        record["attrs"]["factory.item.id"] = item
        line = phase_line_at(phases, item, ns_of(record["time"]))
        if line is not None:
            record["attrs"]["factory.item.phase"] = line[2]
            record["span_id"] = phase_span_id(rid, item, line)
    return record


def sample(cfg):
    """One sample: the records appended to the spool and the sampler state written. (ok, detail,
    count): not ok when bin/status.py --json failed, with the reason."""
    import fcntl
    import functools
    import json
    ensure_state()
    try:
        lock = os.open(state_path("sample.lock"), os.O_RDWR | os.O_CREAT, 0o644)
    except OSError as error:
        raise Fatal("cannot write state/telemetry: %s" % (error.strerror or "error"))
    try:
        fcntl.flock(lock, fcntl.LOCK_EX)
        moment, phases, spans = record_transitions(cfg.round_id)    # before bin/status.py, which can take long
        state = load_lifecycle()
        answer, why = run_status()
        records = []
        if answer is not None:
            records.extend(_gauge_records(answer, state, moment))
        records.extend(_board_records(state, moment, functools.partial(_item_log, cfg.round_id, phases)))
        commit_records, commit_ids = _commit_records()
        records.extend(commit_records)
        append_lines(SOURCE, records)
        # After the spool: a commit whose record was not written is found again.
        if commit_ids:
            _record_commits(commit_ids)
        write_whole("lifecycle.json", json.dumps(state, sort_keys=True) + "\n")
    finally:
        os.close(lock)
    return answer is not None, why, spans + len(records)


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


def _finding_records(moment, item, finding, seen, opened, item_log):
    """The logs of a finding row: one when the finding opens, one when it closes. seen and opened
    are the last state and the time of the last opening log of each finding of the item."""
    ident, severity, owner, state, what = finding
    previous = seen.get(ident)
    if previous == state:
        return []
    seen[ident] = state
    if previous is None:
        events = ["opened"] if state == "open" else ["opened", "closed"]
    elif state == "open":
        events = ["opened"]
    elif previous == "open":
        events = ["closed"]
    else:
        events = []         # from one state that is not open to another
    attrs = {"review.finding.id": ident, "review.finding.severity": severity,
             "review.finding.owner": owner, "review.finding.state": state}
    number = re.match(r"^(\d+)\.", ident)
    if number:
        attrs["review.round"] = int(number.group(1))
    records = []
    now = round(moment, 6)
    for event in events:
        extra = {}
        if event == "opened":
            opened[ident] = now
        elif previous == "open" and ident in opened:
            extra["review.finding.resolution_seconds"] = (ns_of(now) - ns_of(opened[ident])) // 10 ** 9
        warn = event == "opened" and state == "open" and severity in ("blocker", "major")
        records.append(item_log(moment, "review.finding." + event, "finding %s %s" % (ident, event), item,
                                dict(attrs, **extra), {"review.finding.text": what}, "WARN" if warn else "INFO"))
    return records


def _board_records(state, moment, item_log):
    records = []
    status = read_lines(os.path.join(ROOT, "board", "STATUS.md"))
    rows = []
    if status is not None:
        parts = board_sections(status)
        rows = read_item_rows(status)
        known = set(item for item, _ in rows)
        for number, blocking, asked, item, text, _line in read_questions(parts):
            if number in state["questions"]:
                continue
            owner = item if item in known else ""
            state["questions"][number] = owner
            when = board_time(asked) if asked else None
            if when is not None:
                state["asked"][number] = when
            records.append(item_log(moment if when is None else when, "operator.question", "question " + number, owner,
                                {"operator.question.number": number, "operator.question.blocking": blocking,
                                 "operator.question.by_default": "decided by default:" in text.lower()},
                                {"operator.question.text": text}))
        for key, decided, number, asked, mark, text in read_decisions(parts):
            when, then = board_time(decided), board_time(asked) if asked else None
            if number and number not in state["questions"]:
                # answered before any sample saw the question: the decision is what is left of it
                state["questions"][number] = ""
                found = then if then is not None else when
                records.append(item_log(moment if found is None else found, "operator.question",
                                        "question " + number, "", {"operator.question.number": number}, {}))
            if key in state["decisions"]:
                continue
            state["decisions"].append(key)
            if then is None and number:
                then = state["asked"].get(number)
            attrs = {"operator.question.number": number or ""}
            if when is not None and then is not None:
                attrs["wait_seconds"] = int(when - then)
            if mark:
                attrs["operator.decision.outcome"] = mark
            records.append(item_log(moment if when is None else when, "operator.decision",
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
            opened = state["opened"].setdefault(item, {})
            for finding in read_findings(lines):
                records.extend(_finding_records(moment, item, finding, seen, opened, item_log))
            for table, kept in ((state["findings"], seen), (state["opened"], opened)):
                if not kept:
                    del table[item]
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
    modes = ("--once", "--final", "--daemon", "--stop", "--status", "--sample", "--daemon-loop")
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


def run_sample(cfg):
    ok, why, count = sample(cfg)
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
    if mode == "--final":
        return run_once(cfg, final=True)
    if mode == "--sample":
        return run_sample(cfg)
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
