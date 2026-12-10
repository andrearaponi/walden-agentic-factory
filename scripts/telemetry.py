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
gauges of bin/factory status --json, a span for each phase an item left, and a log for each new question,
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
import sys

# Importing the modules next to this script must not leave a __pycache__ in bin/.
sys.dont_write_bytecode = True

try:
    from telemetry_clean import say
    from telemetry_config import Config
    from telemetry_core import Fatal, STATE, USAGE, disabled_reason, read_settings
    from telemetry_daemon import daemon_loop, run_once, show_status, start_daemon, stop_daemon
    from telemetry_emit import emit_main
    from telemetry_sampler import sample
except ImportError as error:
    # A factory that has bin/telemetry.py and only some of its modules: one line, no traceback.
    missing = getattr(error, "name", None) or ""
    if not missing.startswith("telemetry_"):
        raise
    sys.stderr.write("telemetry: bin/%s.py is missing: run scripts/factory-init.sh <factory-dir> --update-scripts\n" % missing)
    sys.exit(1)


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
        say("telemetry: bin/factory status --json failed (%s)" % why, sys.stderr)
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
