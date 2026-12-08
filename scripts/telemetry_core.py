#!/usr/bin/env python3
"""telemetry_core.py — the constants, the settings of an export, and the identifiers of traces, spans and rounds.

A module of bin/telemetry.py: it is imported, never run.
"""
import os
import re
import shlex
import sys


NAME = "walden-agentic-factory"
VERSION = "0.4.0"    # the version of SKILL.md: a factory has no SKILL.md; tests/telemetry.test.sh compares them
# The script that the person ran, not this module: ROOT is its factory, and --daemon starts it again.
ENTRY = os.path.abspath(getattr(sys.modules["__main__"], "__file__", None) or __file__)
ROOT = os.path.dirname(os.path.dirname(ENTRY))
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
