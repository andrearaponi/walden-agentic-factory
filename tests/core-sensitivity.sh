#!/usr/bin/env bash
# Three independent negative controls for the Core watch. Never mutate the checkout.
set -euo pipefail
cd "$(dirname "$0")/.."
export GOWORK=off GOPROXY=off
python3 -B - <<'PY'
import json
from pathlib import Path
import shutil
import signal
import subprocess
import tempfile


def stop(signum, frame):
    # Unwind TemporaryDirectory on termination by the proof runner.
    raise SystemExit(128 + signum)


for sig in (signal.SIGHUP, signal.SIGTERM):
    signal.signal(sig, stop)

checks = [
    ("TestCoreServeRegistrationOrders", "/creation", "lost creation before registration:",
     "herdr/observe.go", "\n\t\tr.put(*e.Record)\n",
     "\n\t\tif found || (known != nil && known.Members[e.Record.Name].Address == e.Address) { r.put(*e.Record) }\n"),
    ("TestCoreServeSnapshotReplacement", "", "stale event undid replacement snapshot:",
     "herdr/observe.go", 'e.Kind == "heartbeat" || e.Seq <= r.seq', 'e.Kind == "heartbeat"'),
    ("TestCoreServeReplacementSpells", "", "replacement inherited the retired launch's stall measure:",
     "watch/rules.go", "!next.SameOccurrence(previous)", "next.Occurrence != previous.Occurrence"),
]


def run(folder, test, sub, cause, broken):
    cmd = ["go", "test", "-json", "-race", "-count=1", "-run", "^" + test + "$", "./internal/serve"]
    result = subprocess.run(cmd, cwd=folder, capture_output=True, text=True)
    events = [json.loads(line) for line in result.stdout.splitlines()]
    failures = [e.get("Test") for e in events if e["Action"] == "fail"]
    skipped = any(e["Action"] in ("skip", "build-fail") for e in events)
    passed = [e.get("Test") for e in events if e["Action"] == "pass"]
    leaf = test + sub
    # Expect exactly the leaf, its parent (if any) and its package to fail.
    if broken:
        expected = ([leaf] if sub else []) + [test, None]
        reason = [e for e in events if e.get("Test") == leaf and cause in e.get("Output", "")]
        ok = result.returncode == 1 and failures == expected and len(reason) == 1
    else:
        ok = result.returncode == 0 and not failures and test in passed and leaf in passed and None in passed
    if not ok or skipped or "WARNING: DATA RACE" in result.stdout:
        print(result.stderr, "".join(e.get("Output", "") for e in events))
        raise SystemExit(f"{test}: unexpected outcome (mutated={broken})")


for test, sub, cause, path, original, mutation in checks:
    with tempfile.TemporaryDirectory(prefix="factory-core-check-") as temp:
        dest = Path(temp).resolve()
        if Path.cwd() in dest.parents:
            raise SystemExit("set TMPDIR outside the repository")
        for name in ("go.mod", "skill.go", "SKILL.md"):
            shutil.copyfile(name, dest / name)
        for name in ("cmd", "internal"):
            shutil.copytree(name, dest / name)
        run(dest, test, sub, cause, False)
        source = dest / "internal" / path
        code = source.read_text(encoding="utf-8")
        if code.count(original) != 1:
            raise SystemExit(f"{path}: expected one mutation site")
        source.write_text(code.replace(original, mutation), encoding="utf-8")
        run(dest, test, sub, cause, True)
    print(f"{test}: detected {cause.rstrip(':')}")

print("Core sensitivity: 3/3 mutations detected")
PY
