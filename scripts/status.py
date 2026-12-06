#!/usr/bin/env python3
"""status.py — the factory at a glance. Read-only.

  bin/status.py [--json] [--for operator|assistant] [--factory <factory-dir>]

Prints the agents and what each is doing, the items with their phase, the questions that
wait on the operator, the exclusive resources in use, the last events, and what needs
attention: an agent blocked on a question in its pane, a factory where nobody works
although items are open, an item whose row names worktrees that are not there, a worktree
that moved after the last review of its item, rounds that keep finding a blocker or a
major, a finding of a review that nobody owns, a commit of an open item that no line of
its board follows, a worktree whose head moved under the command that holds a lock there, a lock held longer
than LOCK_STALE_MINUTES, a resource that a dead holder left dirty, a full disk.
A factory that was put on hold says so: its log has "factory paused" after the last
"factory resumed".

A factory can have checks of its own, for what only its product needs: every
checks/<name>.status.sh is run with bash in the factory folder, with ROOT in its
environment, and each line it prints is a line under Attention after its name. Such a check
reads and changes nothing. It has CHECK_SECONDS; one that takes longer, or that ends with a
status that is not zero, is said under Attention too. checks/README.md has the rules.

While telemetry is enabled (OTEL_EXPORTER_OTLP_ENDPOINT is set and OTEL_SDK_DISABLED is not true) the
text has one more line, "telemetry: ...": the bytes of the spool that were not exported yet, whether the
daemon of bin/telemetry.py runs, and the time and result of the last export. --json is not changed.

It reads team.tsv, board/STATUS.md and state/, asks Herdr for the agents' state, and looks
at the machine's lock folder, which every factory on the machine shares.
An agent counts as this factory's only when it runs in the pane recorded for its name in
state/panes.tsv: another factory in the same Herdr session may use similar names.
The section headings of STATUS.md are part of the format: "## Items",
"## Waiting on the operator" with "### Blocking" and "### Non-blocking", and "## Log".
So is the start of a Feature cell of the Items table: the name of the item's worktrees,
<name> for wt/<repo>/<name>, without the path. What follows the name is a note for people,
such as "(Walden: <feature>, revision)" for a revision whose Walden feature has another name.
So are the reviewer's closing lines in the item boards:
"DONE <item> review @ <repo>=<sha> [<repo>=<sha>]: <n> blocker, <n> major, <n> minor" and
"DONE <item> delta @ <repo>=<sha>: clean". A verdict covers the commits it names. A closing
line without commits, as the rounds of before wrote it, is not checked. The closing line of
a critical reading, "DONE <item> round 0 @ <repo>=<sha>: <n> blocker, <n> major, <n> minor",
counts among the rounds that found a blocker or a major. It is not the verdict that a ready
item needs: bin/approve.sh reads it.
So is the journal that bin/with-lock.sh keeps in the lock of a resource: "owner", "root",
and "head", with the worktree in which the command was started and the commit it was at.
It names one worktree: a command that builds from several is watched in that one alone.
So is the table under "### Findings" of an item's board, with its columns "Finding",
"Owner" and "State", and the lines of a board that start with "- YYYY-MM-DD HH:MM".

--json prints the same facts as one JSON object, for a page or another program: the board
is read once, and the text and the data are two ways to show that reading. Its keys:
  format        1. A key that is added does not change it; one that changes or goes does.
  factory, round, at   the folder, the name of the round, and the time of this reading.
  herdr         whether Herdr could be asked for the state of the agents.
  paused_since  the time of "factory paused" in the log, or null.
  agents        name, role and status of each row of team.tsv. The status is that of Herdr,
                "not running", or "?" when Herdr could not be asked. taken_by_pane is there
                when another agent of the session has the name: the pane it is in.
  items         item, feature, worktree (the name of its worktrees), phase, step (the phase
                of the template that the Phase cell starts with, or ""), open (not ready
                yet), over (delivered, merged, done or dropped), holder and waiting_for.
  waiting       blocking and non_blocking: each question with its number, asked (its time),
                item, audience ("operator" or "assistant", from the field "for <audience>:"
                that starts its text, in any case, or null) and text. What a line does not
                have is null, and its text is whole, with that field in it.
                A text of the board is given without the marks of Markdown for bold and
                for code, and with everything else that it has.
  resources     name and state of each lock: "held", with by ("this factory" or "another
                factory") and owner, or "dirty", with mark.
  disk_free_gb  the free space of the disk of the factory folder.
  events        the last lines of the log, each with at (its time, or null) and text.
  attention     the lines that the text shows under Attention, in the same order.

--for operator|assistant keeps, under Waiting on the operator and in "waiting", the questions
whose audience is the one given: a question without the field is for neither, so it is not
shown. The counts of the heading are those of what is shown. Attention reads the whole board
all the same. A watcher reads the questions of the assistant with --for assistant, and does
not depend on how a line is worded.

--factory reads another factory folder with this script, in place of the folder that the
script is in. bin/view.py shows several factories on one page that way: a folder that an
older skill made has no --json of its own. The checks of that factory run in it, as its
own status.py would run them.
"""
import datetime
import json
import os
import re
import selectors
import shlex
import shutil
import signal
import subprocess
import sys
import time

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
STATUS = os.path.join(ROOT, "board", "STATUS.md")
# What a check of the factory's own gets before status.py goes on without it. The variable is
# for the tests of the skill: a factory does not set it.
CHECK_SECONDS = int(os.environ.get("FACTORY_CHECK_SECONDS") or 10)
CHECK_BYTES = 64 * 1024  # what a check may print before it is stopped
CHECK_LINES = 20  # the lines of one check that Attention shows
CLOSED = ("ready", "integrated", "delivered", "merged", "done", "dropped")
REVIEWED = ("ready", "integrated")  # phases in which the last verdict must cover the worktrees
WITH_WORKTREES = ("spec", "round 0", "implementation", "review", "ready")  # phases of an item that has them
# The free space under which the disk is said under Attention. The variable is for the tests
# of the skill, which must not depend on the disk of the machine that runs them: a factory
# does not set it.
LOW_DISK_GB = int(os.environ.get("FACTORY_LOW_DISK_GB") or 20)
# Minutes a lock may be held before status.py flags it under Attention (0 disables).
# The variable is for the tests of the skill and for factories whose runs take longer.
LOCK_STALE_MINUTES = int(os.environ.get("FACTORY_LOCK_STALE_MIN") or 15)
ROUNDS_IN_A_ROW = 3  # this many rounds with a blocker or a major: the fixes may share a premise
QUIET_COMMIT_MINUTES = 15  # a commit of an open item that no line of its board follows for this long
NOT_AN_OWNER = ("", "-", "—", "–", "?", "tbd", "none", "nobody", "n/a")
OVER = ("delivered", "merged", "done", "dropped")  # phases in which a finding is nobody's any more
# The phases that the template of STATUS.md gives, and the three more that count as over.
PHASES = ("queued", "preparation", "reproduction", "spec", "round 0", "implementation", "review", "ready",
          "integrated") + OVER
EVENTS = 5  # the last lines of the log that are shown
# A question as the template of STATUS.md writes it:
# "- **<n>** (YYYY-MM-DD HH:MM, <item>) — for <operator|assistant>: <text>".
QUESTION = re.compile(r"^- \*\*(.+?)\*\*\s*(?:\((\d{4}-\d{2}-\d{2} \d{2}:\d{2})(?:,\s*([^)]*))?\))?\s*[—–-]?\s*(.*)$")
# The audience field, at the start of the text that follows the bracket.
AUDIENCE = re.compile(r"^for (operator|assistant):\s*", re.I)
AUDIENCES = ("operator", "assistant")
DATED = re.compile(r"^- (\d{4}-\d{2}-\d{2} \d{2}:\d{2})")
VERDICT = re.compile(r"\bDONE\s+(\S+)\s+(?:review|delta)\s+@\s*((?:[\w.-]+=[0-9a-fA-F]{7,40}[\s,]*)+):")
ROUND = re.compile(r"\bDONE\s+(\S+)\s+(?:review|round 0)\b.*?(\d+) blocker, (\d+) major, (\d+) minor")


def team():
    rows = []
    path = os.path.join(ROOT, "team.tsv")
    if os.path.exists(path):
        with open(path, encoding="utf-8") as handle:
            for line in handle:
                if line.startswith("#") or not line.strip():
                    continue
                parts = line.rstrip("\n").split("\t")
                if len(parts) >= 3:
                    rows.append((parts[0].strip(), parts[1].strip()))
    return rows


def agents_state():
    """name -> (state, pane) of every named agent of the Herdr session, or None outside Herdr."""
    if os.environ.get("HERDR_ENV") != "1":
        return None
    try:
        proc = subprocess.run(["herdr", "agent", "list"], capture_output=True, text=True, timeout=20)
        data = json.loads(proc.stdout)
    except (OSError, ValueError, subprocess.SubprocessError):
        return None
    return {a["name"]: (a.get("agent_status", "unknown"), a.get("pane_id"))
            for a in (data.get("result", {}).get("agents") or []) if a.get("name")}


def recorded_panes():
    out = {}
    path = os.path.join(ROOT, "state", "panes.tsv")
    if os.path.exists(path):
        with open(path, encoding="utf-8") as handle:
            for line in handle:
                parts = line.rstrip("\n").split("\t")
                if len(parts) >= 2:
                    out[parts[0]] = parts[1]
    return out


def setting(key):
    """The value that factory.env gives to a key, or "". The last line that sets the key
    counts, as it does for the shell of bin/with-lock.sh, which reads the same file."""
    value = ""
    path = os.path.join(ROOT, "factory.env")
    if os.path.exists(path):
        with open(path, encoding="utf-8") as handle:
            for line in handle:
                match = re.match(r"^\s*%s=(.*)$" % re.escape(key), line)
                if match:
                    try:
                        parts = shlex.split(match.group(1), comments=True)
                    except ValueError:
                        parts = []
                    value = parts[0] if parts else ""
    return value


def lock_dir():
    """The same folder bin/with-lock.sh uses: LOCK_DIR of factory.env, or the machine-wide default."""
    folder = setting("LOCK_DIR")
    if folder:
        return os.path.expanduser(folder)
    base = os.environ.get("XDG_STATE_HOME") or os.path.expanduser("~/.local/state")
    return os.path.join(base, "agentic-factory", "locks")


def sections():
    """Lines of STATUS.md grouped by '## heading' and '## heading / ### heading'."""
    out, current, sub = {}, "", ""
    if not os.path.exists(STATUS):
        return out
    with open(STATUS, encoding="utf-8") as handle:
        for raw in handle:
            line = raw.rstrip("\n")
            if line.startswith("## "):
                current, sub = line[3:].strip().lower(), ""
            elif line.startswith("### "):
                sub = line[4:].strip().lower()
            else:
                out.setdefault(current, []).append(line)
                if sub:
                    out.setdefault(current + " / " + sub, []).append(line)
    return out


def items(lines):
    rows = []
    for line in lines:
        if not line.startswith("|"):
            continue
        cells = [cell.strip() for cell in line.strip().strip("|").split("|")]
        if len(cells) < 4 or cells[1].lower() == "item" or set("".join(cells)) <= set("-: "):
            continue
        rows.append(cells)
    return rows


def plain(text):
    return re.sub(r"[*`_]", "", text).strip()


def bare(text):
    """A name from a cell of the Items table, without its Markdown marks. It keeps its underscores."""
    return re.sub(r"[*`]", "", text).strip()


def worktree_name(cell):
    """The name of the item's worktrees, the <name> of wt/<repo>/<name>, from the Feature cell
    of its row: the letters, digits, dots, underscores and hyphens that the cell starts with.
    The rest of the cell is a note for people. bin/approve.sh finds the row of a worktree by
    the same name."""
    match = re.match(r"[A-Za-z0-9._-]+", bare(cell))
    return match.group(0) if match else ""


def no_such_worktree(item, name):
    """What to say when the Feature cell of an item starts with a name that no worktree has:
    there is no wt/<repo>/<name>. bin/approve.sh finds the item by that name, and the checks
    below find its worktrees by it: with another name the first refuses and the others say
    nothing. A cell that starts with no name at all says nothing here. Nor does a factory
    without a worktree of any item: it has prepared none yet, or its round is over."""
    base = os.path.join(ROOT, "wt")
    if not name or not os.path.isdir(base):
        return []
    names = set()
    for repo in os.listdir(base):
        folder = os.path.join(base, repo)
        if os.path.isdir(folder):
            names.update(entry for entry in os.listdir(folder)
                         if not entry.startswith("_") and os.path.isdir(os.path.join(folder, entry)))
    if not names or name in names:
        return []
    return ['%s: its Feature cell starts with "%s", and no worktree wt/<repo>/%s is there (the factory has %s). '
            "Start the cell with the name of the item's worktrees, without their path: bin/approve.sh and "
            "the checks on its worktrees find them by it. If they were removed, the phase of the row is out "
            "of date" % (item, name, name, cut(", ".join(sorted(names)), 120))]


def board_of(item):
    """The lines of the item's boards, board/<item>-<feature>.md, in the order they were written."""
    out = []
    folder = os.path.join(ROOT, "board")
    if not item or not os.path.isdir(folder):
        return out
    for name in sorted(os.listdir(folder)):
        if name.endswith(".md") and (name.startswith(item + "-") or name.startswith(item + ".")):
            try:
                with open(os.path.join(folder, name), encoding="utf-8") as handle:
                    out.extend(line.rstrip("\n") for line in handle)
            except OSError:
                continue
    return out


def head_of(worktree):
    try:
        proc = subprocess.run(["git", "-C", worktree, "rev-parse", "HEAD"],
                              capture_output=True, text=True, timeout=20)
    except (OSError, subprocess.SubprocessError):
        return None
    return proc.stdout.strip() if proc.returncode == 0 else None


def moved_after_review(item, name, lines):
    """What to say when a worktree of the item, wt/<repo>/<name>, is not at the commit that
    its last verdict names."""
    seen = None
    for line in lines:
        match = VERDICT.search(line)
        if match and match.group(1) == item:
            seen = dict(pair.split("=") for pair in re.findall(r"[\w.-]+=[0-9a-fA-F]{7,40}", match.group(2)))
    base = os.path.join(ROOT, "wt")
    if seen is None or not name or not os.path.isdir(base):
        return []
    out = []
    for repo in sorted(os.listdir(base)):
        head = head_of(os.path.join(base, repo, name)) if os.path.isdir(os.path.join(base, repo, name)) else None
        if head is None:
            continue
        if repo not in seen:
            out.append("%s: the last review names no commit of %s" % (item, repo))
        elif not head.lower().startswith(seen[repo].lower()):
            out.append("%s: %s is at %s, the last review saw %s: the reviewer has to read the delta"
                       % (item, repo, head[:len(seen[repo])], seen[repo]))
    return out


def paused_since(log):
    """The time of the log line "factory paused", when no "factory resumed" follows it."""
    since = None
    for line in log:
        text = line.lower()
        if "factory paused" in text:
            match = re.match(r"^- (\d{4}-\d{2}-\d{2} \d{2}:\d{2})", line)
            since = match.group(1) if match else "a time the log does not give"
        elif "factory resumed" in text:
            since = None
    return since


def clock_trouble(log, now):
    """What the times of the log lines say about how they were written. They must come from
    the clock: an agent that writes them from memory drifts, and bin/metrics.py times the
    round from these lines. `now` is "YYYY-MM-DD HH:MM": such texts sort as times do."""
    times = [match.group(1) for match in (re.match(r"^- (\d{4}-\d{2}-\d{2} \d{2}:\d{2})", line) for line in log) if match]
    why = "Whoever wrote it did not read the clock: a time comes from `date`, and bin/metrics.py times the round from these lines"
    out = []
    for before, after in zip(times, times[1:]):
        if after < before:
            out.append("the log goes back in time: %s, then %s. %s" % (before, after, why))
            break
    if times and max(times) > now:
        out.append("the log has a line dated %s, which is after now. %s" % (max(times), why))
    return out


def rounds_in_a_row(item, lines):
    """How many review rounds of the item, counted back from the last, found a blocker or a major."""
    streak = 0
    for line in lines:
        match = ROUND.search(line)
        if match and match.group(1) == item:
            streak = streak + 1 if int(match.group(2)) + int(match.group(3)) > 0 else 0
    return streak


def findings_without_owner(lines):
    """The findings of the item that nobody owns, from the table under "### Findings" of its
    board: `| <finding> | <severity> | <what> | <owner> | <state> |`. A row of the template,
    with `<…>` in its first cell, is not a finding, and a closed finding needs no owner."""
    out, inside, owner_at, state_at = [], False, None, None
    for line in lines:
        if line.startswith("#"):
            inside, owner_at, state_at = line.lstrip("#").strip().lower() == "findings", None, None
            continue
        if not inside or not line.startswith("|"):
            continue
        cells = [cell.strip() for cell in line.strip().strip("|").split("|")]
        if set("".join(cells)) <= set("-: "):
            continue
        if owner_at is None:
            names = [plain(cell).lower() for cell in cells]
            if "owner" in names:
                owner_at = names.index("owner")
                state_at = names.index("state") if "state" in names else None
            continue
        if not cells[0] or cells[0].startswith("<"):
            continue
        if state_at is not None and state_at < len(cells) and plain(cells[state_at]).lower().startswith("closed"):
            continue
        owner = cells[owner_at] if owner_at < len(cells) else ""
        if owner.startswith("<") or plain(owner).lower() in NOT_AN_OWNER:
            out.append(plain(cells[0]))
    return out


def commit_of(worktree):
    """(short hash, time) of the commit the worktree is at, or None."""
    try:
        proc = subprocess.run(["git", "-C", worktree, "log", "-1", "--format=%h %ct"],
                              capture_output=True, text=True, timeout=20)
    except (OSError, subprocess.SubprocessError):
        return None
    parts = proc.stdout.split()
    if proc.returncode != 0 or len(parts) != 2 or not parts[1].isdigit():
        return None
    return parts[0], datetime.datetime.fromtimestamp(int(parts[1]))


def commit_nobody_took(item, name, lines, now):
    """What to say when a worktree of an open item, wt/<repo>/<name>, has a commit that no line
    of the item's board follows, QUIET_COMMIT_MINUTES later: whoever made it ended without its
    closing line, or wrote it before the commit. The orchestrator waits on the boards, so nothing
    else shows such a commit. A board has minutes and no seconds: a line of the same minute
    follows it."""
    times = [match.group(1) for match in (DATED.match(line) for line in lines) if match]
    base = os.path.join(ROOT, "wt")
    if not times or not name or not os.path.isdir(base):
        return []
    out = []
    for repo in sorted(os.listdir(base)):
        path = os.path.join(base, repo, name)
        found = commit_of(path) if os.path.isdir(path) else None
        if found is None:
            continue
        minutes = int((now - found[1]).total_seconds() // 60)
        if minutes >= QUIET_COMMIT_MINUTES and found[1].strftime("%Y-%m-%d %H:%M") > max(times):
            out.append("%s: %s is at %s, committed at %s, and no line of the item's board follows it after %d "
                       "minutes: read the pane of its holder, and hand the next step out"
                       % (item, repo, found[0], found[1].strftime("%H:%M"), minutes))
    return out


def moved_under_lock(locks, name):
    """What to say when the worktree in which the holder of a lock was started is not at the
    commit it was at then: bin/with-lock.sh wrote both in its journal. Somebody merged or
    committed there while the command ran, so what the command reports is about a tree that
    changed under it. Only for a holder of this factory that is still running."""
    folder = os.path.join(locks, name + ".lock")
    try:
        with open(os.path.join(folder, "head"), encoding="utf-8") as handle:
            journal = handle.read().split("\n")
        with open(os.path.join(folder, "root"), encoding="utf-8") as handle:
            root = handle.read().strip()
        with open(os.path.join(folder, "owner"), encoding="utf-8") as handle:
            pid = int(handle.read().split()[0])
    except (OSError, ValueError, IndexError):
        return None
    if len(journal) < 2 or not journal[0] or not journal[1]:
        return None
    if os.path.realpath(root) != os.path.realpath(ROOT):
        return None
    try:
        os.kill(pid, 0)
    except ProcessLookupError:
        return None
    except OSError:
        pass  # it runs, as another user
    worktree, was = journal[0], journal[1]
    now = head_of(worktree)
    if now is None or now == was:
        return None
    shown = os.path.relpath(os.path.realpath(worktree), os.path.realpath(ROOT))
    if shown.startswith(".."):
        shown = worktree
    return ("%s moved from %s to %s while a command holds %s there: what the command reports is about a "
            "tree that changed under it. Run it again when it ends" % (shown, was[:7], now[:7], name))


def held_too_long(name, owner):
    """What to say when a lock has been held for LOCK_STALE_MINUTES or more: a test or build
    may have hung while blocking every other waiter on the machine."""
    if LOCK_STALE_MINUTES <= 0:
        return None
    parts = owner.split()
    if len(parts) < 2:
        return None
    since = None
    for fmt in ("%Y-%m-%dT%H:%M:%SZ", "%Y-%m-%dT%H:%M:%S"):
        try:
            since = datetime.datetime.strptime(parts[1], fmt).replace(tzinfo=datetime.timezone.utc)
            break
        except ValueError:
            pass
    if since is None:
        return None
    minutes = int((datetime.datetime.now(datetime.timezone.utc) - since).total_seconds() // 60)
    if minutes >= LOCK_STALE_MINUTES:
        return "%s has been held for %d minutes (pid %s): check whether the command is hung" % (name, minutes, parts[0])
    return None


def telemetry_setting(name):
    """A setting of telemetry, as bin/telemetry.py reads it: the environment when the name is in it,
    even empty, else factory.env."""
    return os.environ[name] if name in os.environ else setting(name)


def telemetry_line():
    """The line "telemetry: ..." for the text, or None while telemetry is disabled. It only reads
    state/telemetry: nothing is created, changed or removed there, and a file that is missing or
    cannot be parsed is said, not raised."""
    import fcntl
    if telemetry_setting("OTEL_SDK_DISABLED").strip().lower() == "true":
        return None
    if telemetry_setting("OTEL_EXPORTER_OTLP_ENDPOINT").strip() == "":
        return None
    folder = os.path.join(ROOT, "state", "telemetry")
    try:
        size = os.stat(os.path.join(folder, "events.jsonl")).st_size
    except OSError:
        size = 0
    offset = 0
    try:
        with open(os.path.join(folder, "cursors.json"), encoding="utf-8") as handle:
            offset = json.load(handle)["sources"]["events.jsonl"]["offset"]
        if isinstance(offset, bool) or not isinstance(offset, int) or offset < 0 or offset > size:
            offset = 0
    except (OSError, ValueError, KeyError, TypeError):
        offset = 0
    pending = size - offset
    try:
        fd = os.open(os.path.join(folder, "daemon.lock"), os.O_RDONLY)
    except FileNotFoundError:
        daemon = "daemon not running"
    except OSError:
        daemon = "daemon state cannot be read"
    else:
        try:
            fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
            fcntl.flock(fd, fcntl.LOCK_UN)
            daemon = "daemon not running"
        except OSError:
            pid = ""
            try:
                with open(os.path.join(folder, "daemon.pid"), encoding="utf-8") as handle:
                    pid = handle.read().strip()
            except OSError:
                pass
            daemon = "daemon running (pid %s)" % (pid if pid.isdigit() else "unknown")
        finally:
            os.close(fd)
    try:
        with open(os.path.join(folder, "last.json"), encoding="utf-8") as handle:
            last = json.load(handle)
        when = time.strftime("%Y-%m-%d %H:%M:%S", time.localtime(float(last["time"])))
        if last.get("ok"):
            export = "last export %s ok" % when
        else:
            export = "last export %s failed (%s)" % (when, cut(str(last.get("detail", "")), 120))
    except FileNotFoundError:
        export = "no export has run yet"
    except (OSError, ValueError, KeyError, TypeError, OverflowError):
        export = "last export cannot be read"
    return "telemetry: %d bytes not exported, %s, %s" % (pending, daemon, export)


def cut(text, width):
    return text if len(text) <= width else text[:width - 1] + "…"


def question(line):
    """A line of "Waiting on the operator" as data: its number, when it was asked, its item, who
    it is for, and its text. The text is whole, with the field "for <audience>:" in it: the
    audience is one more key, and the others keep their values. A line that is not written as
    the template has it keeps its text whole too, and a line without the field is for nobody:
    its audience is None."""
    match = QUESTION.match(line)
    if match:
        number, asked, item, text = match.groups()
        number, item, text = bare(number), bare(item or "") or None, bare(text)
    else:
        number, asked, item, text = None, None, None, bare(line[2:])
    field = AUDIENCE.match(text)
    audience = field.group(1).lower() if field else None
    return {"number": number, "asked": asked, "item": item, "audience": audience, "text": text}


def event(line):
    """A line of the log as data: its time, when it starts with one, and what follows it."""
    match = DATED.match(line)
    if not match:
        return {"at": None, "text": line[2:].strip()}
    return {"at": match.group(1), "text": re.sub(r"^\s*[—–:-]?\s*", "", line[match.end():]).rstrip()}


def shown(text):
    """A line that a check printed, as Attention shows it: without the characters that move the
    cursor, ring or colour. What a check prints can come from a repository: the name of a
    file or of a branch, the subject of a commit."""
    return re.sub(r"[\x00-\x08\x0b-\x1f\x7f-\x9f]", "", text.replace("\t", " ")).strip()


def run_check(script):
    """(status, printed, errors, stopped) of one check of the factory. The check gets
    CHECK_SECONDS and CHECK_BYTES of output: past either it is stopped, and `stopped` says
    which. It runs in a process group of its own, which is killed whole when the check is
    stopped and when status.py itself is. Once the check has ended, what it printed by then
    is all that is read: a process that it left behind does not hold status.py."""
    proc = subprocess.Popen(["bash", script], cwd=ROOT, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                            stderr=subprocess.PIPE, env=dict(os.environ, ROOT=ROOT), start_new_session=True)
    read = {proc.stdout: [], proc.stderr: []}
    stopped, total, deadline = "", 0, time.monotonic() + CHECK_SECONDS
    try:
        with selectors.DefaultSelector() as selector:
            for pipe in read:
                selector.register(pipe, selectors.EVENT_READ)
            while selector.get_map():
                left = deadline - time.monotonic()
                if left <= 0:
                    stopped = "took more than %d seconds" % CHECK_SECONDS
                    break
                ended = proc.poll() is not None
                events = selector.select(0 if ended else min(left, 0.1))
                for key, _ in events:
                    data = os.read(key.fd, 65536)
                    if data:
                        read[key.fileobj].append(data)
                        total += len(data)
                    else:
                        selector.unregister(key.fileobj)
                if total > CHECK_BYTES:
                    stopped = "printed more than %d KB" % (CHECK_BYTES // 1024)
                    break
                if ended and not events:
                    break
        if not stopped:
            try:
                proc.wait(timeout=max(0.0, deadline - time.monotonic()))
            except subprocess.TimeoutExpired:
                stopped = "took more than %d seconds" % CHECK_SECONDS
    finally:
        # A check that has not ended is not reaped, so its pid still names its group and nothing else.
        if proc.poll() is None:
            try:
                os.killpg(proc.pid, signal.SIGKILL)
            except OSError:
                pass
        for pipe in read:
            pipe.close()
        try:
            proc.wait(timeout=2)
        except subprocess.TimeoutExpired:
            pass
    printed, errors = (b"".join(read[pipe]).decode("utf-8", "replace") for pipe in (proc.stdout, proc.stderr))
    return proc.returncode, printed, errors, stopped


def own_checks():
    """What the factory's own checks say: every checks/<name>.status.sh, run with bash in the
    factory folder. A line that a check prints is a line under Attention, after its name. A
    check that broke is said too: silent because it broke looks like silent because it found
    nothing. So is a check that is not a file, which did not run."""
    out = []
    folder = os.path.join(ROOT, "checks")
    if not os.path.isdir(folder):
        return out
    for file in sorted(os.listdir(folder)):
        if file.startswith(".") or not file.endswith(".status.sh"):
            continue
        name = file[:-len(".status.sh")]
        if not os.path.isfile(os.path.join(folder, file)):
            out.append("%s: checks/%s is not a file, so this check of the factory did not run: it is a "
                       "folder, or a link that leads nowhere" % (name, file))
            continue
        try:
            status, printed, errors, stopped = run_check(os.path.join(folder, file))
        except OSError as error:
            out.append("%s: this check of the factory did not start (%s): checks/%s" % (name, error, file))
            continue
        lines = [line for line in (shown(line) for line in printed.splitlines()) if line]
        for line in lines[:CHECK_LINES]:
            out.append("%s: %s" % (name, cut(line, 300)))
        if len(lines) > CHECK_LINES:
            out.append("%s: and %d more line(s), which are not shown: a check says in a few lines what "
                       "somebody must look at" % (name, len(lines) - CHECK_LINES))
        if stopped:
            out.append("%s: this check of the factory %s and was stopped: what it printed may not be all. "
                       "Make checks/%s %s" % (name, stopped, file,
                                              "quicker" if stopped.startswith("took") else "say less"))
        elif status != 0:
            first = ([line for line in (shown(line) for line in errors.splitlines()) if line] or [""])[0]
            out.append("%s: this check of the factory ended with status %d%s: what it printed may not be all. "
                       "Fix checks/%s" % (name, status, " (%s)" % cut(first, 120) if first else "", file))
    return out


def main(as_data=False, audience=None):
    """Read the factory once. Each fact is said as a line of the text, as soon as it is known,
    or kept for the data, which is printed at the end."""
    # A signal that ends status.py ends what it started too: a check is stopped on the way out.
    for number in (signal.SIGTERM, signal.SIGHUP):
        signal.signal(number, lambda number, _frame: sys.exit(128 + number))
    say = (lambda line: None) if as_data else print
    state = agents_state()
    parts = sections()
    attention = []
    data = {"format": 1, "factory": ROOT, "round": setting("ROUND") or os.path.basename(ROOT),
            "at": time.strftime("%Y-%m-%d %H:%M"), "herdr": state is not None, "paused_since": None,
            "agents": [], "items": [], "waiting": {"blocking": [], "non_blocking": []}, "resources": [],
            "disk_free_gb": None, "events": [], "attention": attention}

    say("== Agents (%s)" % data["at"])
    working = 0
    recorded = recorded_panes()
    for name, role in team():
        agent = {"name": name, "role": role}
        if state is None:
            status, note = "?", ""
        elif name in state and recorded.get(name) == state[name][1]:
            status = state[name][0]
            note = {"blocked": "  <- a question or an approval waits in its pane",
                    "idle": "  (free)", "done": "  (free)"}.get(status, "")
            if status == "working":
                working += 1
            if status == "blocked":
                attention.append("%s is blocked on a question in its pane: read it and bring it to the operator" % name)
        elif name in state:
            status, note = "not running", "  <- the name is used by another agent, in pane %s" % state[name][1]
            agent["taken_by_pane"] = state[name][1]
            attention.append("%s: another agent of this Herdr session has this name; it is not this factory's" % name)
        else:
            status, note = "not running", ""
        agent["status"] = status
        data["agents"].append(agent)
        say("  %-26s %-13s %s%s" % (name, role, status, note))
    if state is None:
        say("  (Herdr is not reachable from here: run this from a pane inside Herdr)")

    rows = items(parts.get("items", []))
    open_items = [row for row in rows if not plain(row[3]).lower().startswith(CLOSED)]
    paused = paused_since(parts.get("log", []))
    data["paused_since"] = paused
    now = datetime.datetime.now()
    say("== Items (%d, %d open)" % (len(rows), len(open_items)))
    for row in rows:
        say("  %-8s %-30s %s" % (cut(row[1], 8), cut(row[2], 30), cut(plain(row[3]), 96)))
        item, phase = bare(row[1]), plain(row[3]).lower()
        worktree = worktree_name(row[2])
        data["items"].append({
            "item": item, "feature": bare(row[2]), "worktree": worktree, "phase": bare(row[3]),
            "step": next((step for step in PHASES if phase.startswith(step)), ""),
            "open": not phase.startswith(CLOSED), "over": phase.startswith(OVER),
            "holder": bare(row[4]) if len(row) > 4 else "", "waiting_for": bare(row[5]) if len(row) > 5 else ""})
        lines = board_of(item)
        if phase.startswith(WITH_WORKTREES):
            attention.extend(no_such_worktree(item, worktree))
        if phase.startswith(REVIEWED):
            attention.extend(moved_after_review(item, worktree, lines))
        if not phase.startswith(CLOSED):
            streak = rounds_in_a_row(item, lines)
            if streak >= ROUNDS_IN_A_ROW:
                attention.append("%s: the last %d rounds each found a blocker or a major: "
                                 "check what the fixes assume before another fix" % (item, streak))
            if not paused:
                attention.extend(commit_nobody_took(item, worktree, lines, now))
        if not phase.startswith(OVER):
            orphans = findings_without_owner(lines)
            if orphans:
                attention.append("%s: %d finding(s) of its reviews have no owner (%s): write who acts in the "
                                 "Findings table of its board, or nobody will" % (item, len(orphans), ", ".join(orphans[:8])))

    blocking = [line for line in parts.get("waiting on the operator / blocking", []) if line.startswith("- **")]
    others = [line for line in parts.get("waiting on the operator / non-blocking", []) if line.startswith("- **")]
    asked_blocking, asked_others = [question(line) for line in blocking], [question(line) for line in others]
    shown_blocking = [(line, q) for line, q in zip(blocking, asked_blocking) if audience in (None, q["audience"])]
    shown_others = [q for q in asked_others if audience in (None, q["audience"])]
    data["waiting"] = {"blocking": [q for _, q in shown_blocking], "non_blocking": shown_others}
    say("== Waiting on the operator: %d blocking, %d non-blocking" % (len(shown_blocking), len(shown_others)))
    for line, _ in shown_blocking:
        say("  " + cut(plain(line[2:]), 150))

    say("== Exclusive resources (shared by every factory on this machine)")
    locks = lock_dir()
    entries = sorted(os.listdir(locks)) if os.path.isdir(locks) else []
    # A dirty resource keeps the lock of its dead holder: it is shown as dirty, not as held.
    dirty = [name[:-6] for name in entries if name.endswith(".dirty")]
    held = [name[:-5] for name in entries if name.endswith(".lock") and name[:-5] not in dirty]
    for name in held:
        try:
            with open(os.path.join(locks, name + ".lock", "owner"), encoding="utf-8") as handle:
                owner = handle.read().strip()
        except OSError:
            owner = "(unsigned)"
        whose = "this factory" if ROOT in owner else "another factory"
        data["resources"].append({"name": name, "state": "held", "by": whose, "owner": owner})
        say("  %s: held by %s: %s" % (name, whose, cut(owner, 110)))
        moved = moved_under_lock(locks, name)
        if moved:
            attention.append(moved)
        stale = held_too_long(name, owner)
        if stale:
            attention.append(stale)
    for name in dirty:
        try:
            with open(os.path.join(locks, name + ".dirty"), encoding="utf-8") as handle:
                mark = handle.readline().strip()
        except OSError:
            mark = ""
        data["resources"].append({"name": name, "state": "dirty", "mark": mark})
        say("  %s: DIRTY: %s" % (name, cut(mark, 130) or "(its mark cannot be read)"))
        attention.append("%s was left dirty: nobody can use it until `bin/with-lock.sh %s --recover`, "
                         "or `--clear` after its shared state was put back by hand" % (name, name))
    if not held and not dirty:
        say("  none in use")
    free_gb = shutil.disk_usage(ROOT).free / 1e9
    data["disk_free_gb"] = round(free_gb, 1)
    say("  disk of the factory folder: %.0f GB free" % free_gb)
    if free_gb < LOW_DISK_GB:
        attention.append("only %.0f GB free on disk: builds fail when it fills up" % free_gb)

    say("== Last events")
    for line in [line for line in parts.get("log", []) if line.startswith("- ")][-EVENTS:]:
        data["events"].append(event(line))
        say("  " + cut(line[2:], 170))

    line = None if as_data else telemetry_line()
    if line:
        say(line)

    attention.extend(clock_trouble(parts.get("log", []), now.strftime("%Y-%m-%d %H:%M")))
    if paused:
        attention.append("the factory is paused since %s: to resume it, see \"Stopping and resuming\" "
                         "in references/running.md" % paused)
    elif state is not None and working == 0 and open_items:
        if blocking:
            attention.append("nobody is working and %d blocking question(s) wait on the operator" % len(blocking))
        else:
            attention.append("nobody is working, %d item(s) are open and nothing waits on the operator: "
                             "the orchestrator may have stopped, prompt it" % len(open_items))
    attention.extend(own_checks())
    if attention:
        say("== Attention")
        for message in attention:
            say("  ! " + message)
    if as_data:
        print(json.dumps(data, indent=2))
    return 0


if __name__ == "__main__":
    words, json_wanted, audience_wanted = sys.argv[1:], False, None
    while words:
        word = words.pop(0)
        if word == "--json":
            json_wanted = True
        elif word == "--for" and words and words[0] in AUDIENCES:
            audience_wanted = words.pop(0)
        elif word == "--factory" and words:
            ROOT = os.path.abspath(words.pop(0))
            STATUS = os.path.join(ROOT, "board", "STATUS.md")
            if not os.path.isfile(os.path.join(ROOT, "team.tsv")):
                print("status: %s is not a factory folder: it has no team.tsv" % ROOT, file=sys.stderr)
                sys.exit(1)
        else:
            print(__doc__.strip())
            sys.exit(0 if word in ("-h", "--help") else 2)
    sys.exit(main(as_data=json_wanted, audience=audience_wanted))
