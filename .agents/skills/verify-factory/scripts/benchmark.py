#!/usr/bin/env python3
"""Fixed offline CLI workload. No models, real Core, or remote collectors."""
import argparse
from collections import Counter
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import shutil
import statistics
import subprocess
import sys
import time

HERE = Path(__file__).resolve().parent
BASELINE = "9e373b7771f1163f09156516ecbd48e7e7b89551"


def write_json(path, value):
    path.write_text(json.dumps(value, indent=2, sort_keys=True) + "\n")


def workload_digest():
    digest = hashlib.sha256()
    for name in ("benchmark.py", "benchmark-drive.sh", "verify-factory.sh", "fake-hc.py",
                 "fixtures/benchmark-pi.jsonl", "fixtures/benchmark-claude.jsonl"):
        digest.update(name.encode() + b"\0" + (HERE / name).read_bytes() + b"\0")
    return digest.hexdigest()


def rpc_rows(scratch):
    path = scratch / "fake-core/calls.jsonl"
    return [json.loads(line) for line in path.read_text().splitlines()] if path.exists() else []


def rpc_summary(rows):
    return {"methods": dict(sorted(Counter(r["method"] for r in rows).items())),
            "connector_processes": len({r["pid"] for r in rows}),
            "hello_calls": sum(r["method"] == "hello" for r in rows)}


def drive():
    # This entry is not a standalone launch: session owns isolation and teardown.
    scratch, evidence, folder = (Path(os.environ[k]) for k in ("SCRATCH", "EVIDENCE", "ROUND"))
    helper, prefix = os.environ["VERIFY_HELPER"], os.environ["PREFIX"]
    assert (scratch / ".verify-factory-scratch").is_file()
    rows = []

    def command(*args, actor=None, expected=0, contains=None):
        argv = [helper, "exec", "--scratch", str(scratch)]
        if actor:
            argv += ["--as", actor]
        argv += ["--", "bin/factory", *args]
        before = len(rpc_rows(scratch))
        start = time.perf_counter()
        result = subprocess.run(argv, capture_output=True, timeout=90)
        elapsed = time.perf_counter() - start
        stem = f"{len(rows) + 1:03d}-{args[0]}"
        (evidence / (stem + ".stdout")).write_bytes(result.stdout)
        (evidence / (stem + ".stderr")).write_bytes(result.stderr)
        row = dict(command=list(args), actor=actor or "assistant", exit=result.returncode,
                   expected_exit=expected, elapsed_seconds=elapsed,
                   stdout_bytes=len(result.stdout), stderr_bytes=len(result.stderr),
                   rpc=rpc_summary(rpc_rows(scratch)[before:]))
        rows.append(row)
        write_json(evidence / "commands.json", rows)
        assert result.returncode == expected, (args, result.returncode, result.stderr.decode())
        text = result.stdout.decode()
        if contains:
            assert contains in text, (args, contains, text)
        return text

    def doctor(name):
        result = subprocess.run([helper, "doctor", "--scratch", str(scratch)],
                                capture_output=True, timeout=90)
        (evidence / name).write_bytes(result.stdout + result.stderr)
        assert result.returncode == 0 and b"doctor=OK" in result.stdout

    def git(*args):
        return subprocess.check_output(["git", "-c", "user.name=verify", "-c",
                                        "user.email=verify@example.invalid", "-c",
                                        "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null",
                                        "-C", str(wt), *args], text=True).strip()

    command("agents", "up", "--dry-run", contains="names: not checked")
    assert not rpc_rows(scratch)
    assert not (folder / "state/terminals.json").exists()
    assert not (folder / "state/serve.pid").exists()
    command("agents", "up", contains="serve: started")
    doctor("doctor-running.txt")
    # Stop background polling before per-command RPC measurements. Startup counts
    # include the watch and are explicitly not a deterministic RPC total.
    command("serve", "--stop", contains="serve: stopped")
    command("agents", "kinds", "--json", contains='"claude"')
    command("agents", "add", "tester")
    command("agents", "send", "spec", "--control", "/new")
    command("agents", "read", "spec", contains="fixture screen")
    for kind in ("main", "integration", "add"):
        tail = ["bench-item"] if kind == "add" else []
        command("worktree", kind, "demo", str(scratch / "checkout-demo"), *tail)
    command("item", "add", "A", "--title", "Offline benchmark item", "--kind", "maintenance",
            "--source", "fixed synthetic workload", "--worktree", "demo=wt/demo/bench-item",
            actor="orchestrator")
    command("assign", "A", "--to", prefix + "-implementer", "--step", "implementation",
            "--text", "Implement the synthetic note.", actor="orchestrator")
    # Both holder recovery outcomes; neither starts real work.
    command("paused", "A", "--text", "Synthetic resumable handover.", actor="implementer")
    command("assign", "A", "--to", prefix + "-implementer", "--step", "implementation",
            actor="orchestrator")
    command("blocked", "A", "--reason", "Synthetic missing input", actor="implementer")
    command("assign", "A", "--to", prefix + "-implementer", "--step", "implementation",
            actor="orchestrator")
    # Wrong role must not acquire authority or append a completion.
    before = (folder / "board/events.jsonl").read_bytes()
    command("done", "A", "--step", "implementation", actor="spec", expected=1)
    assert before == (folder / "board/events.jsonl").read_bytes()
    wt = folder / "wt/demo/bench-item"
    (wt / "note.txt").write_text("Fixed synthetic implementation.\n")
    git("add", "note.txt")
    git("commit", "-qm", "test: add synthetic note")
    sha = git("rev-parse", "HEAD")
    command("done", "A", "--step", "implementation", "--commit", sha,
            "--text", "Synthetic note implemented.", actor="implementer")
    command("assign", "A", "--to", prefix + "-reviewer", "--step", "review", "--on", "code",
            "--commit", sha, actor="orchestrator")
    payload = scratch / "review.json"
    write_json(payload, dict(round=1, on="code", commits={"demo": sha}, findings=[], text="Synthetic review."))
    command("review", "submit", "A", "--file", str(payload), actor="reviewer")
    command("merge", "request", "A", actor="orchestrator")
    question = scratch / "question.json"
    write_json(question, dict(audience="assistant", blocking=True, question="Synthetic local decision?"))
    command("ask", "--item", "A", "--file", str(question), actor="orchestrator")
    command("wait", "--limit", "1")
    command("inbox", contains="nothing new")
    board = folder / "board/events.jsonl"
    before = board.read_bytes(), board.stat().st_mtime_ns
    for _ in range(3):
        command("status", "--for", "assistant", contains="Pending for assistant")
        command("show", "A", contains=sha[:7])
        command("agents", "list", contains=prefix + "-implementer")
    assert before == (board.read_bytes(), board.stat().st_mtime_ns)
    command("hold", "--text", "Synthetic hold")
    command("status", "--for", "assistant", contains="round paused")
    command("resume")
    command("answer", "1", "--text", "Synthetic answer")
    command("metrics")
    command("log", "verify", contains="events, last seq")
    # Fixed, committed inputs, relocated only to each CLI's discovery directory.
    round_path = str(folder.resolve())
    for cli, base, encoded in (
        ("pi", scratch / "fixtures/pi", "--" + round_path.strip("/").replace("/", "-") + "--"),
        ("claude", scratch / "fixtures/claude", re.sub(r"[^A-Za-z0-9-]", "-", round_path)),
    ):
        target = base / encoded
        target.mkdir(parents=True)
        shutil.copyfile(HERE / f"fixtures/benchmark-{cli}.jsonl", target / "synthetic.jsonl")
    report_args = ["--cwd", str(folder), "--pi-sessions", str(scratch / "fixtures/pi"),
                   "--claude-projects", str(scratch / "fixtures/claude")]
    for name in ("costs", "rework", "tools"):
        start = len(rpc_rows(scratch))
        command(name, *report_args, contains="| Total |")
        assert len(rpc_rows(scratch)) == start, "offline report contacted Core"
    command("costs", "--by", "all", *report_args, contains="Coverage:")
    command("telemetry", "status", contains="disabled")
    command("agents", "remove", "tester")
    command("agents", "add", "tester")
    doctor("doctor-final.txt")
    command("close")
    command("status", "--for", "assistant", contains="round closed")
    for source, target in ((scratch / "build.meta", "build.meta"),
                           (board, "events.jsonl"),
                           (scratch / "fake-core/calls.jsonl", "fake-core-calls.jsonl")):
        shutil.copyfile(source, evidence / target)
    write_json(evidence / "workload.json", dict(
        schema=1, workload_sha256=workload_digest(), outcome="pass", commands=len(rows),
        measured_seconds=sum(r["elapsed_seconds"] for r in rows),
        stdout_bytes=sum(r["stdout_bytes"] for r in rows),
        rpc=rpc_summary(rpc_rows(scratch)), live_tokens=None, live_cost_usd=None))


def run(args):
    evidence = args.evidence.resolve()
    # Never overwrite proof artifacts, including those from failed iterations.
    evidence.mkdir(parents=True, exist_ok=False)
    scratch = args.scratch.resolve()
    if evidence == scratch or scratch in evidence.parents or evidence in scratch.parents:
        raise ValueError("scratch and evidence must be disjoint")
    argv = [str(HERE / "verify-factory.sh"), "session", "--worktree", str(args.worktree.resolve()),
            "--scratch", str(scratch), "--evidence", str(evidence), "--prefix", args.prefix,
            "--with-repo", "--drive", str(HERE / "benchmark-drive.sh")]
    meta = dict(schema=1, workload_sha256=workload_digest(), baseline_commit=BASELINE,
                label=args.label, at=datetime.now(timezone.utc).isoformat(), command=argv,
                platform=platform.platform(), python=sys.version, outcome="failed")
    write_json(evidence / "run.json", meta)
    start = time.perf_counter()
    with (evidence / "session.stdout").open("wb") as out, (evidence / "session.stderr").open("wb") as err:
        result = subprocess.run(argv, stdout=out, stderr=err)
    meta.update(exit=result.returncode, session_seconds=time.perf_counter() - start)
    if result.returncode == 0:
        assert not scratch.exists()
        assert "evidence_preserved=yes" in (evidence / "post-cleanup-check.txt").read_text()
        meta["outcome"] = "pass"
    write_json(evidence / "run.json", meta)
    print(json.dumps(meta, indent=2))
    return result.returncode


def summarize(paths):
    groups, digests = {}, set()
    for path in paths:
        run_meta = json.loads((path / "run.json").read_text())
        if run_meta["outcome"] != "pass":
            raise ValueError(f"failed run: {path}")
        workload = json.loads((path / "workload.json").read_text())
        digests.add(run_meta["workload_sha256"])
        assert workload["workload_sha256"] == run_meta["workload_sha256"]
        groups.setdefault(run_meta["label"], []).append(workload)
    if len(digests) != 1:
        raise ValueError("workload hashes differ; results are not comparable")
    result = {"workload_sha256": digests.pop(), "groups": {}}
    for label, rows in groups.items():
        result["groups"][label] = {"runs": len(rows)}
        for field in ("measured_seconds", "stdout_bytes", "commands"):
            values = [r[field] for r in rows]
            result["groups"][label][field] = dict(min=min(values), median=statistics.median(values), max=max(values))
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="action", required=True)
    p = sub.add_parser("run")
    for name in ("worktree", "scratch", "evidence"):
        p.add_argument("--" + name, required=True, type=Path)
    p.add_argument("--label", required=True)
    p.add_argument("--prefix", required=True)
    sub.add_parser("drive")
    p = sub.add_parser("summarize")
    p.add_argument("evidence", nargs="+", type=Path)
    sub.add_parser("fingerprint")
    args = parser.parse_args()
    if args.action == "drive":
        drive()
    elif args.action == "run":
        return run(args)
    elif args.action == "summarize":
        print(json.dumps(summarize(args.evidence), indent=2, sort_keys=True))
    else:
        print(workload_digest())
    return 0


if __name__ == "__main__":
    sys.exit(main())
