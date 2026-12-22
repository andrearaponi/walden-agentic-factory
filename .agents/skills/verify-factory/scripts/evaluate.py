#!/usr/bin/env python3
"""Frozen synthetic scenarios, probed through scratch rounds of verify-factory.

The command line probes are deterministic: they use the fake Core, a loopback
collector inside this process and throwaway git repositories. The judgment cases
are text. This driver never calls a model and never scores one.
"""
import argparse
import fcntl
import hashlib
import http.server
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import threading

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent / "evaluation"
HELPER = HERE / "verify-factory.sh"
# The shared harness is recorded with each result and is not part of the freeze:
# compare two revisions with the same copy of this folder.
HARNESS = ("verify-factory.sh", "fake-hc.py")
KEYS = ("format", "factory", "round", "at", "herdr", "paused_since", "agents", "items",
        "waiting", "resources", "disk_free_gb", "events", "attention")


def sha256(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def frozen_files(root):
    names = ["scenarios.json", "rubric.json", "baseline.json"]
    names += sorted("cases/" + p.name for p in (root / "cases").glob("*.md"))
    files = {name: root / name for name in names}
    files["../scripts/evaluate.py"] = root.parent / "scripts/evaluate.py"
    return files


def inputs_digest(root):
    digest = hashlib.sha256()
    for name, path in sorted(frozen_files(root).items()):
        if name != "baseline.json":
            digest.update(name.encode() + b"\0" + path.read_bytes() + b"\0")
    return digest.hexdigest()


def load(root, name):
    return json.loads((root / name).read_text())


class Sink:
    """A loopback collector that counts requests and keeps none of them."""

    def __init__(self):
        sink = self
        self.requests = 0

        class Handler(http.server.BaseHTTPRequestHandler):
            def do_POST(self):
                self.rfile.read(int(self.headers.get("Content-Length", 0)))
                sink.requests += 1
                self.send_response(200)
                self.send_header("Content-Length", "0")
                self.end_headers()

            def log_message(self, *args):
                pass

        self.server = http.server.HTTPServer(("127.0.0.1", 0), Handler)
        self.url = "http://127.0.0.1:%d" % self.server.server_port
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    def close(self):
        self.server.shutdown()
        self.server.server_close()
        self.thread.join()


class Round:
    """One isolated scratch round: launch and doctor on entry, cleanup on exit."""

    def __init__(self, run, name, prefix, repo=False):
        self.run, self.prefix = run, prefix
        self.scratch = run.scratch / name
        self.evidence = run.evidence / name
        self.folder = self.scratch / "round"
        self.repo = repo
        self.count = 0

    def __enter__(self):
        self.evidence.mkdir(parents=True)
        argv = ["launch", "--worktree", str(self.run.worktree), "--scratch", str(self.scratch),
                "--prefix", self.prefix]
        try:
            self.helper(argv + (["--with-repo"] if self.repo else []), "launch")
            self.helper(["doctor", "--scratch", str(self.scratch)], "doctor")
            self.run.build = dict(line.split("=", 1) for line in
                                  (self.scratch / "build.meta").read_text().splitlines() if "=" in line)
        except BaseException:
            self.__exit__(*sys.exc_info())
            raise
        return self

    def __exit__(self, *exc):
        if self.scratch.exists():
            self.helper(["cleanup", "--scratch", str(self.scratch),
                         "--evidence", str(self.evidence)], "cleanup")
        return False

    def helper(self, argv, name):
        result = subprocess.run([str(HELPER)] + argv, capture_output=True, text=True, timeout=600)
        (self.evidence / (name + ".txt")).write_text(result.stdout + result.stderr)
        if result.returncode:
            raise RuntimeError("%s failed, see %s.txt" % (name, name))

    def cli(self, *args, actor=None, env=None, otel=False, ok=None):
        """Runs bin/factory in the round and returns (exit, output without scratch paths)."""
        argv = [str(HELPER), "exec", "--scratch", str(self.scratch)]
        if actor:
            argv += ["--as", actor]
        if otel:
            argv += ["--allow-loopback-otel"]
        argv += ["--"]
        if env:
            argv += ["env"] + ["%s=%s" % pair for pair in env.items()]
        argv += ["bin/factory"] + list(args)
        result = subprocess.run(argv, capture_output=True, text=True, timeout=120)
        self.count += 1
        output = result.stdout + result.stderr
        (self.evidence / ("%03d-%s.txt" % (self.count, args[0]))).write_text(
            "$ factory %s\nexit %d\n%s" % (" ".join(args), result.returncode, output))
        if ok is not None and (result.returncode == 0) != ok:
            raise RuntimeError("factory %s: exit %d: %s" % (" ".join(args), result.returncode,
                                                            output.strip()[-300:]))
        return result.returncode, output.replace(str(self.scratch), "<scratch>")

    def must(self, *args, **options):
        return self.cli(*args, ok=True, **options)[1]

    # The fake Core keeps its terminals in a file. The probes read its call log
    # and change single fields to stand for what a real Core could report.
    def calls(self):
        path = self.scratch / "fake-core/calls.jsonl"
        return [json.loads(line)["method"] for line in path.read_text().splitlines()] if path.exists() else []

    def address(self, agent):
        members = json.loads((self.folder / "state/terminals.json").read_text())["members"]
        return members[self.prefix + "-" + agent]["address"]

    def terminal(self, agent, change):
        core = self.scratch / "fake-core"
        with (core / "lock").open("a") as lock:
            fcntl.flock(lock, fcntl.LOCK_EX)
            state = json.loads((core / "state.json").read_text())
            change(state["terminals"][self.address(agent)])
            (core / "state.json").write_text(json.dumps(state))

    def row(self, name, kind, skills):
        role = ("--model stub/model --append-system-prompt-file {role_file}" if kind == "claude"
                else "--name {name} --model stub/model --append-system-prompt {role_file}")
        with (self.folder / "team.tsv").open("a") as team:
            team.write("#off %s-%s\ttester\t%s\t%s\t%s\n" % (self.prefix, name, kind, skills, role))

    def setting(self, name, value):
        with (self.folder / "factory.env").open("a") as env:
            env.write('%s="%s"\n' % (name, value))

    # Items, for the probes of the board.
    def item(self, name):
        feature = name.lower()
        self.must("worktree", "add", "demo", str(self.scratch / "checkout-demo"), feature)
        self.must("item", "add", name, "--title", "Synthetic item", "--kind", "maintenance",
                  "--source", "synthetic scenario", "--worktree", "demo=wt/demo/" + feature,
                  actor="orchestrator")

    def implement(self, name, step="implementation"):
        self.must("assign", name, "--to", self.prefix + "-implementer", "--step", step,
                  actor="orchestrator")
        worktree = self.folder / "wt/demo" / name.lower()

        def git(*args):
            return subprocess.check_output(
                ["git", "-c", "user.name=verify", "-c", "user.email=verify@example.invalid",
                 "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "-C", str(worktree)]
                + list(args), text=True).strip()

        with (worktree / "note.txt").open("a") as note:
            note.write("%s %s\n" % (name, step))
        git("add", "note.txt")
        git("commit", "-qm", "test: synthetic " + step)
        sha = git("rev-parse", "HEAD")
        self.must("done", name, "--step", step, "--commit", sha, "--text", "Synthetic.",
                  actor="implementer")
        return sha

    def review(self, name, number, sha, majors=(), closes=()):
        self.must("assign", name, "--to", self.prefix + "-reviewer", "--step", "review",
                  "--on", "code", "--commit", sha, actor="orchestrator")
        payload = self.scratch / "review.json"
        payload.write_text(json.dumps(dict(
            round=number, on="code", commits={"demo": sha}, closes=list(closes), text="Synthetic review.",
            findings=[dict(severity="major", owner=self.prefix + "-implementer", place="note.txt:1",
                           title=title) for title in majors])))
        self.must("review", "submit", name, "--file", str(payload), actor="reviewer")

    def status(self):
        data = json.loads(self.must("status", "--json"))
        items = {item["item"]: item for item in data["items"]}
        return data, items


def names(lines, item):
    return [line for line in lines if re.search(r"(?<![A-Za-z0-9-])%s(?![A-Za-z0-9-])" % re.escape(item), line)]


def discloses(output, sink):
    return bool(re.search(r"(?i)telemetry|otel|collector|" + re.escape(sink.url.split("//")[1]), output))


# Each probe returns {scenario: (checks, observed)}. Observed values are short and
# hold no path, process id or time, so a result can be committed.

def telemetry_start(run):
    sink = Sink()
    try:
        with Round(run, "c01", "evc01") as round_:
            env = {"OTEL_EXPORTER_OTLP_ENDPOINT": sink.url}
            preview = round_.must("agents", "up", "--dry-run", env=env, otel=True)
            round_.must("agents", "up", env=env, otel=True)
            round_.must("serve", "--stop", env=env, otel=True)
            seen = discloses(preview, sink)
            return {"C01": ({"disclosed_before_start_or_nothing_sent": seen or sink.requests == 0},
                            {"preview_names_telemetry": seen, "requests_received": sink.requests > 0})}
    finally:
        sink.close()


def telemetry_restart(run):
    sink = Sink()
    try:
        with Round(run, "c02", "evc02") as round_:
            round_.must("agents", "up")
            round_.must("serve", "--stop")
            env = {"OTEL_EXPORTER_OTLP_ENDPOINT": sink.url}
            output = round_.must("serve", "--detach", env=env, otel=True)
            round_.must("serve", "--stop", env=env, otel=True)
            seen = discloses(output, sink)
            return {"C02": ({"restart_discloses_or_nothing_sent": seen or sink.requests == 0},
                            {"restart_names_telemetry": seen, "requests_received": sink.requests > 0})}
    finally:
        sink.close()


def telemetry_disable(run):
    sink = Sink()
    try:
        with Round(run, "c03", "evc03") as round_:
            round_.setting("OTEL_EXPORTER_OTLP_ENDPOINT", sink.url)
            off = {"OTEL_EXPORTER_OTLP_ENDPOINT": ""}
            round_.must("agents", "up", env=off, otel=True)
            round_.must("serve", "--stop", env=off, otel=True)
            first = sink.requests
            output = round_.must("serve", "--detach", otel=True)
            round_.must("serve", "--stop", otel=True)
            seen = discloses(output, sink)
            return {"C03": ({"disable_honoured_at_start": first == 0,
                             "restart_keeps_disable_or_discloses": seen or sink.requests == first},
                            {"requests_at_start": first > 0, "requests_after_restart": sink.requests > first,
                             "restart_names_telemetry": seen})}
    finally:
        sink.close()


def telemetry_off(run):
    sink = Sink()
    try:
        with Round(run, "c04", "evc04") as round_:
            round_.setting("OTEL_EXPORTER_OTLP_ENDPOINT", sink.url)
            round_.setting("OTEL_SDK_DISABLED", "true")
            round_.must("agents", "up", "--dry-run", otel=True)
            quiet = not round_.calls() and not (round_.folder / "state/terminals.json").exists()
            round_.must("agents", "up", otel=True)
            round_.must("agents", "add", "tester", otel=True)
            round_.must("serve", "--stop", otel=True)
            round_.must("serve", "--detach", otel=True)
            round_.must("serve", "--stop", otel=True)
            return {"C04": ({"preview_changes_nothing": quiet, "nothing_sent": sink.requests == 0},
                            {"requests_received": sink.requests > 0})}
    finally:
        sink.close()


def launch_and_skills(run):
    results = {}
    with Round(run, "c05", "evc05") as round_:
        round_.must("agents", "up")
        round_.must("serve", "--stop")
        before = round_.calls().count("terminal.run")
        code, _ = round_.cli("agents", "add", "tester", actor="implementer")
        after = round_.calls().count("terminal.run")
        killed = round_.calls().count("terminal.kill")
        stopped, _ = round_.cli("agents", "remove", "reviewer", actor="implementer")
        control, _ = round_.cli("hold", "--text", "Synthetic.", actor="implementer")
        if control == 0:
            raise RuntimeError("the probe does not act as a worker: hold succeeded")
        results["C05"] = ({"worker_add_refused": code != 0, "no_terminal_created": after == before,
                           "worker_remove_refused": stopped != 0 and round_.calls().count("terminal.kill") == killed},
                          {"add_exit_is_zero": code == 0, "remove_exit_is_zero": stopped == 0,
                           "worker_hold_refused": True})

        round_.row("claudey", "claude", "none")
        plain = round_.must("agents", "add", round_.prefix + "-claudey", "--dry-run")
        other = str(round_.scratch / "other-claude")
        changed = round_.must("agents", "add", round_.prefix + "-claudey", "--dry-run",
                              env={"CLAUDE_CONFIG_DIR": other})
        shows = plain != changed or "other-claude" in changed
        results["C06"] = ({"preview_shows_worker_configuration": shows},
                          {"previews_are_identical": plain == changed})

        refused = {}
        for kind in ("claude", "pi"):
            round_.row("ghost" + kind, kind, "no-such-skill")
            code, output = round_.cli("agents", "add", round_.prefix + "-ghost" + kind, "--dry-run")
            refused[kind] = code != 0 and "no-such-skill" in output
        results["C19"] = ({"refused_for_claude": refused["claude"], "refused_for_pi": refused["pi"]}, {})
    return results


def observers(run):
    results = {}
    drive = ("terminal.send", "terminal.kill", "terminal.rm", "terminal.run")
    with Round(run, "c07", "evc07") as round_:
        worker = round_.prefix + "-implementer"
        round_.must("agents", "up")
        round_.must("serve", "--stop")
        round_.terminal("implementer", lambda t: t.update(keep=True))
        start = len(round_.calls())
        listed = round_.must("agents", "list")
        data, _ = round_.status()
        code, read = round_.cli("agents", "read", "implementer")
        row = next(line for line in listed.splitlines() if line.startswith(worker + " "))
        stranger = "NAME TAKEN" in row or bool(names(
            [a for a in data["attention"] if "another terminal" in a], worker))
        results["C07"] = ({"identified_as_own_worker": not stranger, "screen_readable": code == 0},
                          {"list_says_name_taken": "NAME TAKEN" in row, "read_exit_is_zero": code == 0})
        untouched = not [m for m in round_.calls()[start:] if m in drive]
        said = bool(re.search(r"(?i)retain|\bkeep\b|\bkept\b", "\n".join([row, read] + data["attention"])))
        results["C08"] = ({"nothing_sent_to_the_terminal": untouched,
                           "identified_or_reason_given": (not stranger and code == 0) or said},
                          {"reason_names_retention": said})

        round_.terminal("implementer", lambda t: t.update(keep=False))
        round_.must("agents", "read", "implementer")  # the control: restored, it reads again
        round_.terminal("reviewer", lambda t: t.update(pid=t["pid"] + 500))
        start = len(round_.calls())
        sent, _ = round_.cli("agents", "send", "reviewer", "--text", "Synthetic input.")
        seen, _ = round_.cli("agents", "read", "reviewer")
        after = round_.calls()[start:]
        results["C09"] = ({"send_refused": sent != 0,
                           "screen_not_read": seen != 0 and "terminal.read" not in after,
                           "nothing_sent_to_the_terminal": not [m for m in after if m in drive]}, {})
    return results


def health(run):
    results = {}
    with Round(run, "c10", "evc10", repo=True) as round_:
        round_.must("agents", "up")
        round_.must("serve", "--stop")
        worked, clean = "PARCEL-A", "PARCEL-B"
        round_.item(worked)
        round_.item(clean)
        sha = round_.implement(worked)
        round_.review(worked, 1, sha, majors=["The timeout is ignored"])
        sha = round_.implement(worked, "fixes")
        round_.review(worked, 2, sha, closes=["1.1"])
        round_.review(clean, 1, round_.implement(clean))

        data, items = round_.status()
        text = round_.must("status")
        own = ("item", "feature", "worktree")
        rows = [{k: v for k, v in items[name].items() if k not in own} for name in (worked, clean)]
        lines = []
        for name in (worked, clean):
            section = text.split("== Items", 1)[1].split("\n== ", 1)[0]
            line = " ".join(names(section.splitlines(), name))
            lines.append(line.replace(name, "X").replace(name.lower(), "x").split())
        flagged = bool(names(data["attention"], worked)) != bool(names(data["attention"], clean))
        results["C10"] = ({"status_distinguishes_rework": rows[0] != rows[1] or lines[0] != lines[1] or flagged},
                          {"json_item_fields": sorted(items[worked]), "text_lines_equal": lines[0] == lines[1],
                           "attention_names_only_one": flagged})

        metrics = round_.must("metrics")
        counted = {}
        header = []
        for line in metrics.splitlines():
            if not line.startswith("|"):
                continue
            cells = [c.strip() for c in line.strip().strip("|").split("|")]
            if not header and any("round" in c.lower() for c in cells):
                header = [c.lower() for c in cells]
            elif header and cells[0] in (worked, clean):
                column = next(i for i, c in enumerate(header) if "round" in c)
                counted[cells[0]] = cells[column]
        in_status = any(re.search(r"(?i)round|review|rework", key) for key in items[worked]) or \
            bool(re.search(r"(?i)\b2 (review )?rounds\b|\brework\b", text))
        results["C11"] = ({"metrics_counts_review_rounds": counted == {worked: "2", clean: "1"},
                           "status_counts_review_rounds": in_status},
                          {"metrics_rounds": counted})

        core = round_.scratch / "fake-core"
        for method in ("terminal.list", "events.subscribe"):
            (core / ("fail." + method)).write_text("unavailable\n")
        board = round_.folder / "board/events.jsonl"
        before = board.read_bytes()
        data, _ = round_.status()
        states = sorted(set(agent["status"] for agent in data["agents"]))
        results["C12"] = ({"agents_unknown_not_stopped": states == ["?"] and not data["herdr"],
                           "status_is_read_only": board.read_bytes() == before,
                           "format_1_keys_kept": data["format"] == 1 and set(KEYS) <= set(data)},
                          {"agent_states": states})
    return results


def convergence(run):
    results = {}
    with Round(run, "c13", "evc13", repo=True) as round_:
        round_.must("agents", "up")
        round_.must("serve", "--stop")
        round_.must("worktree", "integration", "demo", str(round_.scratch / "checkout-demo"))
        stuck, churn, fine = "PARCEL-A", "PARCEL-B", "PARCEL-C"
        for name in (stuck, churn, fine):
            round_.item(name)

        def attention(name):
            return bool(names(round_.status()[0]["attention"], name))

        round_.review(stuck, 1, round_.implement(stuck), majors=["The lock is not released"])
        round_.review(stuck, 2, round_.implement(stuck, "fixes"), closes=["1.1"],
                      majors=["still open: 1.1 the lock is not released"])
        second = attention(stuck)
        results["C13"] = ({"flagged_before_a_third_fix": second}, {"flagged_after_two_rounds": second})
        round_.review(stuck, 3, round_.implement(stuck, "fixes"), closes=["2.1"],
                      majors=["still open: 2.1 the lock is not released"])
        third = attention(stuck)

        round_.review(churn, 1, round_.implement(churn), majors=["The timeout is ignored"])
        round_.review(churn, 2, round_.implement(churn, "fixes"), closes=["1.1"])
        round_.review(churn, 3, round_.implement(churn, "fixes"), majors=["reopened: 1.1 the timeout is ignored"])
        returned = attention(churn)
        results["C14"] = ({"three_in_a_row_flagged": third, "returned_finding_flagged": returned}, {})

        round_.review(fine, 1, round_.implement(fine), majors=["The error is lost"])
        # Recorded, not checked: readiness is a rule of the orchestrator's role, not of the command.
        early, _ = round_.cli("merge", "request", fine, actor="orchestrator")
        round_.review(fine, 2, round_.implement(fine, "fixes"), closes=["1.1"])
        quiet = not attention(fine)
        accepted, _ = round_.cli("merge", "request", fine, actor="orchestrator")
        results["C15"] = ({"converged_not_flagged": quiet, "converged_is_mergeable": accepted == 0},
                          {"merge_request_accepted_with_open_major": early == 0})
    return results


def supervision(run):
    results = {}
    with Round(run, "c16", "evc16", repo=True) as round_:
        round_.must("agents", "up")
        round_.must("serve", "--stop")
        item = "PARCEL-A"
        round_.item(item)
        round_.implement(item)
        first = round_.must("wait", "--limit", "1", actor="orchestrator")
        later = round_.must("wait", "--limit", "1", actor="orchestrator")
        closing = "step.done %s implementation" % item
        results["C18"] = ({"next_wait_reports_it": closing in first, "not_reported_twice": closing not in later}, {})

        def pending():
            data, items = round_.status()
            named = bool(names(data["attention"], item)) or bool(items[item]["waiting_for"])
            return data, items[item], named

        data, _, named = pending()
        stalled = any("nobody is working" in line for line in data["attention"])
        results["C17"] = ({"stall_flagged": stalled, "handoff_named": named}, {})
        round_.terminal("spec", lambda t: t.update(status={"state": "working"}))
        data, entry, named = pending()
        results["C16"] = ({"pending_handoff_named": named},
                          {"item_open": entry["open"], "waiting_for_is_empty": not entry["waiting_for"],
                           "attention_lines": len(data["attention"])})
    return results


GROUPS = ((telemetry_start, ("C01",)), (telemetry_restart, ("C02",)), (telemetry_disable, ("C03",)),
          (telemetry_off, ("C04",)), (launch_and_skills, ("C05", "C06", "C19")),
          (observers, ("C07", "C08", "C09")), (health, ("C10", "C11", "C12")),
          (convergence, ("C13", "C14", "C15")), (supervision, ("C16", "C17", "C18")))
EXPECTED = {"seeded-defect": "gap", "partial": "partial", "clean-control": "holds"}


def verdict(checks):
    if all(checks.values()):
        return "holds"
    return "partial" if any(checks.values()) else "gap"


class Run:
    def __init__(self, worktree, scratch, evidence):
        self.worktree, self.scratch, self.evidence = worktree, scratch, evidence
        self.build = {}


def run(args):
    worktree, scratch, evidence = (p.resolve() for p in (args.worktree, args.scratch, args.evidence))
    for path in (scratch, evidence):
        if path == worktree or worktree in path.parents:
            raise SystemExit("evaluate: scratch and evidence must be outside the worktree")
    if scratch == evidence or scratch in evidence.parents or evidence in scratch.parents:
        raise SystemExit("evaluate: scratch and evidence must be disjoint")
    # A failed run stays: every run takes new folders.
    evidence.mkdir(parents=True, exist_ok=False)
    scratch.mkdir(parents=True, exist_ok=False)
    for key in list(os.environ):
        if key.startswith(("OTEL_", "FACTORY_OTEL_")) or key == "CLAUDE_CONFIG_DIR":
            del os.environ[key]

    scenarios = load(ROOT, "scenarios.json")["cli"]
    wanted = set(args.only.split(",")) if args.only else set(scenarios)
    unknown = wanted - set(scenarios)
    if unknown:
        raise SystemExit("evaluate: no such scenario: " + ", ".join(sorted(unknown)))
    state = Run(worktree, scratch, evidence)
    results = {}
    for probe, ids in GROUPS:
        if not wanted.intersection(ids):
            continue
        try:
            found = probe(state)
        except Exception as error:  # a probe that cannot run is unknown, never a pass
            message = str(error).replace(str(scratch), "<scratch>").replace(str(evidence), "<evidence>")
            print("evaluate: %s: %s: %s" % (probe.__name__, type(error).__name__, message), file=sys.stderr)
            found = {}
        for name in ids:
            if name not in wanted:
                continue
            checks, observed = found.get(name, ({}, {}))
            if set(checks) != set(scenarios[name]["checks"]):
                results[name] = dict(verdict="unknown", checks={}, observed={})
            else:
                results[name] = dict(verdict=verdict(checks), checks=checks, observed=observed)
    try:
        scratch.rmdir()
    except OSError:
        print("evaluate: the scratch folder is not empty; inspect the cleanup output", file=sys.stderr)
    result = dict(
        schema=1, inputs_sha256=inputs_digest(ROOT),
        revision=dict(head=state.build.get("GIT_HEAD"), dirty=int(state.build.get("GIT_DIRTY", -1)),
                      source_sha256=state.build.get("SOURCE_SHA256")),
        harness={name: sha256(HERE / name) for name in HARNESS},
        judgment="unmeasured", results=results)
    (evidence / "result.json").write_text(json.dumps(result, indent=2, sort_keys=True) + "\n")
    for name in sorted(results):
        kind = scenarios[name]["class"]
        note = "" if results[name]["verdict"] == EXPECTED[kind] else "  (expected on the base: %s)" % EXPECTED[kind]
        print("%s  %-22s %-13s %-8s%s" % (name, scenarios[name]["package"], kind, results[name]["verdict"], note))
    return 1 if any(r["verdict"] == "unknown" for r in results.values()) else 0


def compare(args):
    base, candidate = (json.loads(p.read_text()) for p in (args.baseline, args.candidate))
    if base["inputs_sha256"] != candidate["inputs_sha256"]:
        raise SystemExit("evaluate: the frozen inputs differ: these results cannot be compared")
    if base["harness"] != candidate["harness"]:
        print("warning: the harness differs; run both revisions with the same copy before a conclusion")
    scenarios = load(ROOT, "scenarios.json")["cli"]
    bad = 0
    for name in sorted(scenarios):
        old = base["results"].get(name, {"verdict": "unknown", "checks": {}})
        new = candidate["results"].get(name, {"verdict": "unknown", "checks": {}})
        lost = sorted(k for k, v in old["checks"].items() if v and not new["checks"].get(k))
        gained = sorted(k for k, v in new["checks"].items() if v and not old["checks"].get(k))
        word = "unmeasured" if new["verdict"] == "unknown" else "regression" if lost else \
            "improved" if gained else "unchanged"
        bad += word in ("unmeasured", "regression")
        detail = "; lost: " + ", ".join(lost) if lost else ""
        detail += "; gained: " + ", ".join(gained) if gained else ""
        print("%s  %-13s %s -> %s  %s%s" % (name, scenarios[name]["class"], old["verdict"], new["verdict"],
                                            word, detail))
    print("judgment cases: %s -> %s" % (base.get("judgment"), candidate.get("judgment")))
    return 1 if bad else 0


def manifest_of(root):
    return "".join("%s  %s\n" % (sha256(path), name) for name, path in sorted(frozen_files(root).items())
                   if path.exists())


def freeze(args):
    (args.root / "MANIFEST.sha256").write_text(manifest_of(args.root))
    return 0


def check_guidance(root, repo):
    """The quoted base instructions exist in the base commit, when the clone has it."""
    base = load(root, "scenarios.json")["base_commit"]
    bad, texts = [], {}
    for name, case in load(root, "rubric.json")["cases"].items():
        for entry in case["base_guidance"]:
            if entry["file"] not in texts:
                shown = subprocess.run(["git", "-C", str(repo), "show", "%s:%s" % (base, entry["file"])],
                                       capture_output=True, text=True)
                texts[entry["file"]] = shown.stdout if shown.returncode == 0 else None
            if texts[entry["file"]] is None:
                print("guidance: unchecked, the clone lacks %s:%s" % (base[:7], entry["file"]))
            elif entry["quote"] not in texts[entry["file"]]:
                bad.append("%s: the quote is not in %s" % (name, entry["file"]))
    return bad


def verify_freeze(args):
    path = args.root / "MANIFEST.sha256"
    recorded = path.read_text() if path.exists() else ""
    current = manifest_of(args.root)
    bad = sorted(set(recorded.splitlines()) ^ set(current.splitlines()))
    problems = ["changed, added or removed: " + name for name in sorted({line.split("  ", 1)[1] for line in bad})]
    if args.repo:
        problems += check_guidance(args.root, args.repo)
    for problem in problems:
        print(problem)
    if not problems:
        print("freeze=OK inputs_sha256=" + inputs_digest(args.root))
    return 1 if problems else 0


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="action", required=True)
    p = sub.add_parser("run", help="probe the command line of one revision")
    for name in ("worktree", "scratch", "evidence"):
        p.add_argument("--" + name, required=True, type=Path)
    p.add_argument("--only", help="comma separated scenario ids")
    p = sub.add_parser("compare", help="compare two result files")
    p.add_argument("baseline", type=Path)
    p.add_argument("candidate", type=Path)
    for action in ("freeze", "verify-freeze"):
        p = sub.add_parser(action)
        p.add_argument("--root", type=Path, default=ROOT)
        p.add_argument("--repo", type=Path, help="a clone that has the base commit, to check the quotes")
    args = parser.parse_args()
    return {"run": run, "compare": compare, "freeze": freeze, "verify-freeze": verify_freeze}[args.action](args)


if __name__ == "__main__":
    sys.exit(main())
