#!/usr/bin/env python3
"""telemetry_daemon.py — the locks, the daemon and --status.

A module of bin/telemetry.py: it is imported, never run.
"""
import os
import sys
import time
from telemetry_clean import say
from telemetry_core import Fatal, SOURCE
from telemetry_export import export_pass
from telemetry_sampler import sample
from telemetry_state import ensure_state, load_cursors, state_path, write_whole
from telemetry_core import ENTRY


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
                    detail = "bin/factory status --json failed (%s)" % detail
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
            [sys.executable, "-B", ENTRY, "--daemon-loop", "--interval", repr(interval),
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
