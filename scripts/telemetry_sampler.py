#!/usr/bin/env python3
"""telemetry_sampler.py — the sampler: the gauges, the item.phase spans and the logs of the boards.

A module of bin/telemetry.py: it is imported, never run.
"""
import os
import re
import time
from telemetry_board import (
    STATUS_SECONDS, UNITS, board_files, board_sections, board_time, line_key, phase_of,
    read_decisions, read_findings, read_item_rows, read_lines, read_questions, read_signals)
from telemetry_core import Fatal, ROOT, SOURCE
from telemetry_emit import item_of, write_line
from telemetry_phases import append_lines, ns_of, phase_line_at, phase_span_id, record_transitions
from telemetry_session import read_items
from telemetry_state import ensure_state, state_path, write_whole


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
    """(answer, why): the object that bin/factory status --json printed, or None and why it failed."""
    import json
    import signal
    import subprocess
    command = [os.path.join(ROOT, "bin", "factory"), "status", "--json"]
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
    """The free gigabytes under which bin/factory status lists the disk under Attention, read from the
    environment as it reads it; None for a value that int refuses."""
    try:
        return int(os.environ.get("FACTORY_LOW_DISK_GB") or 20)
    except ValueError:
        return None


def gauges(data, moment):
    """[(metric, attributes, value)] from the answer of bin/factory status --json."""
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
    if item:
        attrs["factory.item.id"] = item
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
    count): not ok when bin/factory status --json failed, with the reason."""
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
        moment, phases, spans = record_transitions(cfg.round_id)    # before bin/factory status, which can take long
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
