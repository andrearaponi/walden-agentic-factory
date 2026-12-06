#!/usr/bin/env python3
"""close.py — close a round: keep what stays of it, and say what it leaves on the machine.

  bin/close.py [--product <product-dir>] [--remove-merged]

What stays of a round goes in the factory of its product, in rounds/<round>/: RETRO.md, the
plan of the round, and the numbers of bin/metrics.py. The factory of a product is shared,
so in those copies the path of this folder, of the checkouts of its repositories and of
the home are taken out. The checkouts are those behind the worktrees of wt/, those that
the Repositories table of PLAN.md names, and those that an earlier run wrote in
state/close.checkouts: a round can be closed, and closed again, after its worktrees are
gone. The product is the one that this folder was made from (state/origin), or the one
that --product names, for a folder that was made without one.

Then it lists the worktrees of wt/, each with what keeps it, or as not needed any more. A
worktree is not needed when all of this holds:
  - nothing in it is uncommitted, untracked files included, and git was not told to
    overlook a file of it (skip-worktree, assume-unchanged);
  - the base branch of its repository has its work: all its commits or, after a squash,
    what they change, so that merging it into the base would change nothing;
  - on the board its item is over. A worktree that no row names is nobody's only when
    every item that is not over has a worktree by its own name: otherwise it may be the
    worktree of that item, and it stays. _main and _integration stay while an item is
    not over;
  - no command that holds a lock was started in it and still runs.
The base is the default branch of the remote, fetched first when the remote answers: the
worktree of an item that was delivered to another branch stays. A link under wt/ is never
followed, and a repository of its own under wt/ is never removed.

--remove-merged removes the worktrees that the run before it listed as not needed, and no
other: the list is for the operator, and what they saw is what is removed. A worktree that
was not on that list, or that changed since, is listed again and stays. What git ignores in
a worktree goes with it, a file of local settings as much as a build: the list names it.
The branch that bin/worktree.sh made for an item is deleted with its worktree when the base
has all its commits; after a squash it stays, and so does any other branch. Nothing is
removed when the board cannot be read, while an agent of this factory is running, or when
that cannot be known: outside Herdr, with agents recorded in state/panes.tsv. A worktree
with a folder that this user cannot empty is not removed either: git would take it off its
list first, and then leave its files behind.

While telemetry is enabled, the first run of bin/close.py names on standard error each
Claude Code agent whose session is still open: the cost of the sessions still open is
written when their agents stop, and reaches the export of the second run, after
bin/agents.py remove.

It commits nothing in the product: the operator reads what changed there, and commits.
It can be run again: the copies are made anew.
Exit status: 0 closed, 1 it could not, 2 a wrong argument.
"""
import json
import os
import re
import secrets
import shlex
import subprocess
import sys
import time

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(HERE)
OVER = ("delivered", "merged", "done", "dropped")  # the phases in which an item is over, as bin/status.py has them
FETCH_SECONDS = 60


def die(message, status=1):
    print("close: " + message, file=sys.stderr)
    sys.exit(status)


def read(path):
    """The text of a file, or None when it is not there or cannot be read."""
    try:
        with open(path, encoding="utf-8", errors="replace") as handle:
            return handle.read()
    except OSError:
        return None


def write(path, text):
    """Write a file whole, or leave what was there: never half of it."""
    new = "%s.new.%d" % (path, os.getpid())
    with open(new, "w", encoding="utf-8") as handle:
        handle.write(text)
    os.replace(new, path)


def git(folder, *args, seconds=None):
    """A git command in a folder: (status, what it printed, the first line of its errors).
    It never asks for a password: a remote that wants one has not answered."""
    try:
        done = subprocess.run(["git", "-C", folder] + list(args), capture_output=True, text=True, errors="replace",
                              stdin=subprocess.DEVNULL, timeout=seconds, env=dict(os.environ, GIT_TERMINAL_PROMPT="0"))
    except subprocess.TimeoutExpired:
        return 124, "", "no answer in %d seconds" % seconds
    except OSError as error:
        return 127, "", str(error)
    return done.returncode, done.stdout.strip("\n"), (done.stderr.strip().splitlines() or [""])[0]


def settings():
    """KEY="value" of factory.env."""
    out = {}
    for line in (read(os.path.join(ROOT, "factory.env")) or "").splitlines():
        match = re.match(r"^\s*([A-Za-z_][A-Za-z0-9_]*)=(.*)$", line)
        if match:
            try:
                parts = shlex.split(match.group(2), comments=True)
            except ValueError:
                parts = []
            out[match.group(1)] = parts[0] if parts else ""
    return out


def slug_of(name):
    """The name of a round as the name of a folder, or '' when it has no letter or digit to
    start with. scripts/factory-init.sh makes the same name out of it."""
    slug = re.sub(r"[^a-z0-9._-]+", "-", name.lower()).strip("-")
    return slug if re.match(r"[a-z0-9]", slug) else ""


# --- The telemetry of the round --------------------------------------------------------------


def telemetry_setting(name, conf):
    """A setting of bin/telemetry.py: the environment wins, even when empty; then factory.env."""
    return os.environ[name] if name in os.environ else conf.get(name, "")


def telemetry_enabled(conf):
    """By the rule of bin/telemetry.py: the endpoint is not empty and OTEL_SDK_DISABLED is not true."""
    if telemetry_setting("OTEL_SDK_DISABLED", conf).strip().lower() == "true":
        return False
    return telemetry_setting("OTEL_EXPORTER_OTLP_ENDPOINT", conf).strip() != ""


def daemon_holds_lock():
    """Whether a process holds state/telemetry/daemon.lock: the lock is opened for reading, never
    created, and taken and let go at once when nobody holds it."""
    import fcntl
    try:
        fd = os.open(os.path.join(ROOT, "state", "telemetry", "daemon.lock"), os.O_RDONLY)
    except OSError:
        return False
    try:
        fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except BlockingIOError:
        return True
    except OSError:
        return False
    finally:
        os.close(fd)
    return False


def last_line(text):
    lines = (text or "").strip().splitlines()
    return lines[-1] if lines else ""


def claude_agents():
    """The names of the Claude Code agents of team.tsv: a row that is not empty, does not start
    with #, has three TAB-separated columns at least, and `claude` in the third."""
    names = []
    for line in (read(os.path.join(ROOT, "team.tsv")) or "").splitlines():
        cells = line.split("\t")
        if line.strip() and not line.lstrip().startswith("#") and len(cells) >= 3 \
                and cells[2].strip() == "claude" and cells[0].strip():
            names.append(cells[0].strip())
    return names


def claude_folders():
    """The folders of the Claude Code session files of this factory, by the rule of
    scripts/telemetry_session.py#session_folders (copied, as scripts/session-costs.py copies it)."""
    config = os.environ.get("CLAUDE_CONFIG_DIR", "")
    config = os.path.expanduser(config) if config else os.path.join(os.path.expanduser("~"), ".claude")
    projects = os.path.join(config, "projects")
    real = os.path.realpath(ROOT)
    folders = []
    for path in ([ROOT] if ROOT == real else [ROOT, real]):
        encoded = re.sub(r"[^A-Za-z0-9-]", "-", path)
        if len(encoded) <= 200:
            folders.append(os.path.join(projects, encoded))
            continue
        try:
            found = sorted(n for n in os.listdir(projects) if n.startswith(encoded[:200]))
        except OSError:
            found = []
        folders.extend(os.path.join(projects, n) for n in found)
    return folders


def open_sessions(names):
    """The agents among `names` whose newest session file has no cost-state line. The agent of a
    file is the last agentName of its lines; a file with none is nobody's. The newest file is the
    latest modified, the larger path first on a tie. Only a line that holds `"agentName"` or
    `"cost-state"` is parsed."""
    newest = {}
    for folder in claude_folders():
        try:
            files = [n for n in os.listdir(folder) if n.endswith(".jsonl")]
        except OSError:
            continue
        for file_name in files:
            path = os.path.join(folder, file_name)
            agent, ended = "", False
            try:
                with open(path, encoding="utf-8", errors="replace") as handle:
                    for line in handle:
                        if '"agentName"' not in line and '"cost-state"' not in line:
                            continue
                        try:
                            entry = json.loads(line)
                        except ValueError:
                            continue
                        if not isinstance(entry, dict):
                            continue
                        if isinstance(entry.get("agentName"), str) and entry["agentName"]:
                            agent = entry["agentName"]
                        if entry.get("type") == "cost-state":
                            ended = True
                modified = os.stat(path).st_mtime
            except OSError:
                continue
            if agent in names:
                key = (modified, path)
                if agent not in newest or key > newest[agent][0]:
                    newest[agent] = (key, ended)
    return [name for name in names if name in newest and not newest[name][1]]


def name_open_sessions(known, running, recorded):
    """Before the final export, one line on standard error for each Claude Code agent of the
    factory that runs and has a session still open: its cost is written when the agent stops, and
    reaches the export of the run after that. Nothing is sent to an agent, and Herdr is not asked
    again: `known`, `running` and `recorded` are what agents() answered."""
    claude = claude_agents()
    if not known:
        if any(name in recorded for name in claude):
            print("close: Herdr could not be asked which agents run: the cost of sessions still running "
                  "may be missing from the export", file=sys.stderr)
        return
    for name in open_sessions([name for name in claude if name in running]):
        print("close: %s has a Claude Code session still open: its cost reaches the export after the agent "
              "is stopped (bin/agents.py remove %s) and bin/close.py runs again with --remove-merged"
              % (name, name), file=sys.stderr)


def close_telemetry(conf, needed, unneeded, removed, agents_state=(True, [], [])):
    """What closing the round does for its telemetry: a log of the close, the daemon stopped, the
    sessions still open named, and one final export, bounded. It never changes the exit status and
    lets no exception out. `agents_state` is the (known, running, recorded) of agents()."""
    program = os.path.join(ROOT, "bin", "telemetry.py")
    enabled = telemetry_enabled(conf)
    raw = telemetry_setting("OTEL_EXPORTER_OTLP_TIMEOUT", conf).strip()
    timeout = (int(raw) if raw.isdigit() and int(raw) > 0 else 10000) / 1000.0
    if enabled:
        try:
            subprocess.run([program, "--emit", "log", "round.closed", "body=round closed",
                            "i:close.worktrees.needed=%d" % needed, "i:close.worktrees.unneeded=%d" % unneeded,
                            "i:close.worktrees.removed=%d" % removed],
                           stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL)
        except OSError:
            pass    # the export below meets the same cause and says it
    if daemon_holds_lock():
        why = ""
        try:
            done = subprocess.run([program, "--stop"], capture_output=True, text=True, errors="replace",
                                  stdin=subprocess.DEVNULL, timeout=timeout + 15)
            if done.returncode != 0:
                why = last_line(done.stderr) or "status %d" % done.returncode
        except subprocess.TimeoutExpired:
            why = "no answer in %d s" % (timeout + 15)
        except OSError:
            why = "no bin/telemetry.py"
        if why:
            print("close: the telemetry daemon did not stop (%s)" % why, file=sys.stderr)
    if not enabled:
        return
    try:
        name_open_sessions(*agents_state)
    except Exception as error:  # noqa: BLE001 - the export below still runs
        print("close: the open sessions of the agents could not be read (%s)" % error, file=sys.stderr)
    why = ""
    try:
        done = subprocess.run([program, "--final"], capture_output=True, text=True, errors="replace",
                              stdin=subprocess.DEVNULL, timeout=timeout + 5)
        if done.returncode != 0:
            why = last_line(done.stderr) or "status %d" % done.returncode
    except subprocess.TimeoutExpired:
        why = "no answer in %g s" % (timeout + 5)
    except OSError:
        why = "no bin/telemetry.py"
    if why:
        print("close: the telemetry of the round was not all exported (%s); bin/telemetry.py --once sends the rest"
              % why, file=sys.stderr)


# --- The board, the agents and the locks --------------------------------------------------


def board():
    """(readable, open): whether board/STATUS.md has its Items table, and the items that are
    not over as [(names, item, where)]. `names` are the ways its Feature cell may name the
    worktrees of the item: the name that bin/status.py reads, its first word, and the last
    part of a path."""
    text = read(os.path.join(ROOT, "board", "STATUS.md"))
    if text is None:
        return False, []
    section, table, items = "", False, []
    for line in text.splitlines():
        if line.startswith("## "):
            section = line[3:].strip().lower()
            continue
        line = line.strip()
        if section != "items" or not line.startswith("|"):
            continue
        cells = [cell.strip() for cell in line.strip("|").split("|")]
        if len(cells) < 4:
            continue
        if cells[1].lower() == "item":
            table = True
            continue
        if set("".join(cells)) <= set("-: "):
            continue
        phase = re.sub(r"[*`_]", "", cells[3]).strip()
        if phase.lower().startswith(OVER):
            continue
        words = phase.split()
        where = "at " + " ".join(words[:2] if phase.lower().startswith("round 0") else words[:1]) if words else "without a phase"
        feature = re.sub(r"[*`]", "", cells[2]).strip()
        first = feature.split()[0] if feature.split() else ""
        leading = re.match(r"[A-Za-z0-9._-]+", feature)
        names = {leading.group(0) if leading else "", first, os.path.basename(first.rstrip("/"))} - {""}
        items.append((names, re.sub(r"[*`\t]", "", cells[1]).strip(), where))
    return table, items


def agents():
    """(known, running, recorded): whether it is known which agents of this factory run, the
    names of those that do, and the names that state/panes.tsv has. An agent is of this
    factory when Herdr has its name in the pane that the factory recorded for it."""
    recorded = {}
    for line in (read(os.path.join(ROOT, "state", "panes.tsv")) or "").splitlines():
        parts = line.split("\t")
        if len(parts) >= 2 and parts[0]:
            recorded[parts[0]] = parts[1]
    if not recorded:
        return True, [], []
    names = sorted(recorded)
    if os.environ.get("HERDR_ENV") != "1":
        return False, [], names
    try:
        answer = subprocess.run(["herdr", "agent", "list"], capture_output=True, text=True, timeout=20)
        if answer.returncode != 0:
            return False, [], names
        live = {agent["name"]: agent.get("pane_id") for agent in json.loads(answer.stdout)["result"]["agents"]
                if agent.get("name")}
    except (OSError, ValueError, AttributeError, TypeError, KeyError, subprocess.SubprocessError):
        return False, [], names
    return True, sorted(name for name, pane in live.items() if name in recorded and recorded[name] == pane), names


def lock_holders(env):
    """The real path of a worktree -> the resource whose lock a command holds there: the
    worktree that bin/with-lock.sh wrote in the journal of a holder that still runs."""
    folder = os.path.expanduser(env.get("LOCK_DIR") or "") or os.path.join(
        os.environ.get("XDG_STATE_HOME") or os.path.expanduser("~/.local/state"), "agentic-factory", "locks")
    out = {}
    try:
        entries = sorted(os.listdir(folder))
    except OSError:
        return out
    for entry in entries:
        if not entry.endswith(".lock"):
            continue
        head, owner = read(os.path.join(folder, entry, "head")), read(os.path.join(folder, entry, "owner"))
        try:
            pid = int((owner or "").split()[0])
            os.kill(pid, 0)
        except (ValueError, IndexError, ProcessLookupError):
            continue
        except OSError:
            pass  # it runs, as another user
        started_in = (head or "").split("\n")[0]
        if started_in:
            out[os.path.realpath(started_in)] = entry[:-len(".lock")]
    return out


# --- What stays of the round ---------------------------------------------------------------


def checkouts():
    """(repo, path) of the operator's checkout of each repository of the round: paths of this
    machine. A worktree of wt/ says where its checkout is, and says it no more once it is
    removed: so each run writes the checkouts that it knows in state/close.checkouts, and
    reads those of the run before. The Repositories table of PLAN.md names them too, also
    for a round whose worktrees were gone before it was ever closed."""
    out, base = [], os.path.join(ROOT, "wt")

    def add(repo, path):
        pair = (repo.strip() or "a repository", path.strip().rstrip("/"))
        if os.path.isabs(pair[1]) and pair not in out:
            out.append(pair)

    try:
        repos = sorted(os.listdir(base))
    except OSError:
        repos = []
    for repo in repos:
        try:
            names = sorted(os.listdir(os.path.join(base, repo)))
        except OSError:
            continue
        for name in names:
            status, listed, _ = git(os.path.join(base, repo, name), "worktree", "list", "--porcelain")
            first = listed.split("\n")[0] if status == 0 else ""
            if first.startswith("worktree "):
                add(repo, first[len("worktree "):])
    for line in (read(os.path.join(ROOT, "state", "close.checkouts")) or "").splitlines():
        repo, _, path = line.partition("\t")
        add(repo, path)
    # The table of the plan whose second column is the checkout: the first is the name of
    # the repository. The path is what the cell has between backticks, or the cell itself.
    inside = False
    for line in (read(os.path.join(ROOT, "PLAN.md")) or "").splitlines():
        line = line.strip()
        cells = [cell.strip() for cell in line[1:].split("|")] if line.startswith("|") else []
        if len(cells) < 2:
            inside = False  # a table ends with its rows
        elif not inside:
            inside = "checkout" in cells[1].lower()
        else:
            quoted = re.search(r"`([^`]+)`", cells[1])
            add(re.sub(r"[*`]", "", cells[0]), quoted.group(1) if quoted else cells[1])
    return out


def scrubber(known):
    """A function that takes the paths of this machine out of a text: this folder, also by
    the path that it was made with, the checkouts of its repositories, and the home."""
    pairs = {}
    made_as = re.search(r"(?m)^Factory folder: `([^`\n]+)`", read(os.path.join(ROOT, "PLAN.md")) or "")
    for folder in (ROOT, os.path.realpath(ROOT), made_as.group(1).rstrip("/") if made_as else ""):
        if os.path.isabs(folder):
            pairs[folder] = "<the folder of the round>"
    for repo, path in known:
        for spelling in (path, os.path.realpath(path)):
            pairs.setdefault(spelling, "<the checkout of %s>" % repo)
    home = (os.environ.get("HOME") or "").rstrip("/")
    if home:
        pairs.setdefault(home, "~")
    ordered = sorted((path for path in pairs if path and path != "/"), key=len, reverse=True)

    def scrub(text):
        for path in ordered:
            text = text.replace(path, pairs[path])
        return text
    return scrub


def has_action(retro):
    """Whether the Actions table of a RETRO.md has a row that is filled: the template has one, empty."""
    inside = False
    for line in retro.splitlines():
        if line.startswith("## "):
            inside = line.startswith("## Actions")
            continue
        cells = [cell.strip() for cell in line.strip().strip("|").split("|")]
        if not inside or not line.strip().startswith("|") or (cells and cells[0].lower() == "action"):
            continue
        if any(set(cell) - set("-: ") for cell in cells):
            return True
    return False


def keep(kept, scrub):
    """Make the copies anew in the folder of the product, and say what was kept and what was not."""
    names, notes = [], []
    for file in ("RETRO.md", "PLAN.md"):
        text = read(os.path.join(ROOT, file))
        if text is None:
            if os.path.lexists(os.path.join(kept, file)):
                os.remove(os.path.join(kept, file))
            notes.append("%s is not in this folder: nothing of it is kept" % file)
            continue
        write(os.path.join(kept, file), scrub(text))
        names.append(file)
        if file == "RETRO.md" and not has_action(text):
            notes.append("RETRO.md has no action: when the retrospective is run later, run this again and the copy is made anew")
    try:
        numbers = subprocess.run([os.path.join(ROOT, "bin", "metrics.py")], capture_output=True, text=True,
                                 errors="replace", stdin=subprocess.DEVNULL, timeout=300)
        failed = "" if numbers.returncode == 0 else (numbers.stderr.strip().splitlines() or ["status %d" % numbers.returncode])[-1]
    except (OSError, subprocess.SubprocessError) as error:
        numbers, failed = None, str(error)
    if failed:
        if os.path.lexists(os.path.join(kept, "numbers.txt")):
            os.remove(os.path.join(kept, "numbers.txt"))
        notes.append("numbers.txt was not kept: bin/metrics.py failed (%s)" % failed[:160])
    else:
        write(os.path.join(kept, "numbers.txt"), scrub(numbers.stdout))
        names.append("numbers.txt")
    return names, notes


# --- What the round leaves on the machine ----------------------------------------------------


def worktrees():
    """(shown, repo, name, path) of every folder of wt/<repo>/, links included."""
    out, base = [], os.path.join(ROOT, "wt")
    try:
        repos = sorted(os.listdir(base))
    except OSError:
        return out
    for repo in repos:
        folder = os.path.join(base, repo)
        if not os.path.isdir(folder):
            continue
        for name in sorted(os.listdir(folder)):
            path = os.path.join(folder, name)
            if os.path.isdir(path) or os.path.islink(path):
                out.append(("wt/%s/%s" % (repo, name), repo, name, path))
    return out


def look(path, repo, name, remote, fetched, open_items, names, locks):
    """What keeps a worktree, as a sentence, or what is known of one that nothing keeps:
    (why it stays, facts)."""
    if os.path.realpath(path) != os.path.join(os.path.realpath(ROOT), "wt", repo, name):
        return "It is reached through a link, and this script follows none", None
    status, top, _ = git(path, "rev-parse", "--show-toplevel")
    if status != 0 or os.path.realpath(top) != os.path.realpath(path):
        return "It is not a git worktree", None
    if os.path.isdir(os.path.join(path, ".git")):
        return "It is a repository of its own, not a worktree of a checkout: this script removes none", None
    if repo not in fetched:
        status, _, error = git(path, "fetch", "-q", remote, seconds=FETCH_SECONDS)
        fetched[repo] = "" if status == 0 else "%s: %s did not answer (%s): its base is as the last fetch left it" % (repo, remote, error or "status %d" % status)
        if fetched[repo]:
            print("  " + fetched[repo])
    status, base, _ = git(path, "symbolic-ref", "-q", "--short", "refs/remotes/%s/HEAD" % remote)
    if status != 0 or not base or git(path, "rev-parse", "-q", "--verify", base + "^{commit}")[0] != 0:
        return "The default branch of %s is not known here" % remote, None
    status, changed, _ = git(path, "status", "--porcelain", "--untracked-files=normal")
    if status != 0:
        return "git status failed in it", None
    status, tip, _ = git(path, "rev-parse", "HEAD")
    count_status, ahead, _ = git(path, "rev-list", "--count", base + "..HEAD")
    if status != 0 or count_status != 0 or not ahead.isdigit():
        return "Its commits could not be counted", None
    ahead = int(ahead)
    status, tracked, _ = git(path, "ls-files", "-v")
    if status != 0:
        return "git could not list its files", None
    overlooked = sum(1 for line in tracked.split("\n") if line[:1] == "S" or line[:1].islower())
    # After a squash the base has the work and not the commits: merging them changes nothing.
    squashed = False
    if ahead:
        status, merged, _ = git(path, "merge-tree", "--write-tree", base, "HEAD")
        tree_status, tree, _ = git(path, "rev-parse", "-q", "--verify", base + "^{tree}")
        squashed = status == 0 and tree_status == 0 and bool(tree) and merged.split("\n")[0] == tree
    has = []
    if ahead and not squashed:
        has.append("%d commit(s) that %s does not have" % (ahead, base))
    if changed:
        has.append("%d path(s) that are not committed" % len(changed.split("\n")))
    if overlooked:
        has.append("%d file(s) that git was told to overlook" % overlooked)
    why = []
    if has:
        why.append("It has " + ", and ".join(has))
    if name.startswith("_"):
        if open_items:
            why.append("The board has %d item(s) that are not over" % len(open_items))
    else:
        mine = [(item, where) for candidates, item, where in open_items if name in candidates]
        lost = [(item, where) for candidates, item, where in open_items if not candidates & names]
        if mine:
            why.append("On the board its item, %s %s, is not over" % mine[0])
        elif lost:
            why.append("No row of the board names it, and the item %s %s is not over and has no worktree by its name: "
                       "this may be its worktree" % lost[0])
    if os.path.realpath(path) in locks:
        why.append("A command that holds the lock %s was started in it and still runs" % locks[os.path.realpath(path)])
    if why:
        return ". ".join(why), None
    status, listed, _ = git(path, "status", "--porcelain", "--untracked-files=normal", "--ignored")
    ignored = [line[3:].rstrip("/") for line in listed.split("\n") if line.startswith("!! ")] if status == 0 else ["?"]
    ignored = ", ".join(ignored[:6]) + (", and %d more" % (len(ignored) - 6) if len(ignored) > 6 else "")
    what = ("Everything in it is in %s" % base if not ahead else
            "Its %d commit(s) are not in %s, which has their work: merging them into it changes nothing" % (ahead, base))
    return "", {"tip": tip, "ahead": ahead, "base": base, "ignored": ignored, "what": what}


def stuck(path):
    """A folder of a worktree that this user cannot empty, as wt/<repo>/ has it, or "": one
    that cannot be read, or one that has something in it and cannot be written. git takes a
    worktree off its list before it deletes the files, and stops at such a folder."""
    def closed(folder):
        return not os.access(folder, os.R_OK | os.X_OK) or (not os.access(folder, os.W_OK) and bool(os.listdir(folder)))

    if closed(path):
        return os.path.basename(path)
    for where, folders, _ in os.walk(path):
        for name in sorted(folders):
            folder = os.path.join(where, name)
            if not os.path.islink(folder) and closed(folder):
                return os.path.relpath(folder, os.path.dirname(path))
    return ""


def remove(path, name, facts, prefix):
    """Remove a worktree that is not needed, with git and without force: (removed, what to say)."""
    status, listed, _ = git(path, "worktree", "list", "--porcelain")
    checkout = listed.split("\n")[0][len("worktree "):] if status == 0 and listed.startswith("worktree ") else ""
    _, branch, _ = git(path, "symbolic-ref", "-q", "--short", "HEAD")
    if not checkout:
        return False, "git did not say which checkout it belongs to: nothing of it was removed"
    in_the_way = stuck(path)
    if in_the_way:
        return False, "the folder %s cannot be emptied by this user: nothing of it was removed" % in_the_way
    status, _, error = git(checkout, "worktree", "remove", path)
    if status != 0:
        error = error or "status %d" % status
        status, listed, _ = git(checkout, "worktree", "list", "--porcelain")
        there = [os.path.realpath(line[len("worktree "):]) for line in listed.split("\n") if line.startswith("worktree ")]
        if status == 0 and os.path.realpath(path) not in there:
            return False, ("git took it off its list of worktrees and then could not delete its files (%s): "
                           "the folder is no worktree any more, and what is in it is still there. Remove it by hand" % error)
        return False, "git did not remove it (%s): nothing of it was removed" % error
    went = ". What git ignored in it went with it: %s" % facts["ignored"] if facts["ignored"] else ""
    if not branch:
        return True, "removed" + went
    # Only the branch that bin/worktree.sh made for this item, and only when the base has every commit of it.
    made = (prefix + "/" if prefix else "") + name
    if name.startswith("_") or branch != made:
        return True, "removed. Its branch %s stays: this script deletes only the branch that bin/worktree.sh made for an item%s" % (branch, went)
    if facts["ahead"]:
        return True, "removed. Its branch %s stays: %s does not have its commits, only their work%s" % (branch, facts["base"], went)
    still = git(checkout, "rev-parse", "-q", "--verify", "refs/heads/" + branch)[1] == facts["tip"]
    if still and git(checkout, "merge-base", "--is-ancestor", facts["tip"], facts["base"])[0] == 0 \
            and git(checkout, "branch", "-q", "-D", branch)[0] == 0:
        return True, "removed, with its branch %s%s" % (branch, went)
    return True, "removed. Its branch %s stays: git did not delete it%s" % (branch, went)


def main():
    product, removing, args = "", False, sys.argv[1:]
    while args:
        word = args.pop(0)
        if word == "--product" and args:
            product = args.pop(0)
        elif word == "--remove-merged":
            removing = True
        elif word in ("-h", "--help"):
            print(__doc__.strip())
            return 0
        else:
            print("close: %s is not an argument of this script, or it needs a value" % word, file=sys.stderr)
            print(__doc__.strip(), file=sys.stderr)
            return 2
    if os.path.basename(HERE) != "bin" or not os.path.isfile(os.path.join(ROOT, "team.tsv")) \
            or not os.path.isdir(os.path.join(ROOT, "board")):
        die("%s is not the bin/ of a factory folder: run the bin/close.py of the round to close" % HERE)
    env = settings()
    remote, name = env.get("REMOTE") or "origin", env.get("ROUND") or os.path.basename(ROOT)
    if not product:
        made_from = re.search(r"(?m)^product: (.+)$", read(os.path.join(ROOT, "state", "origin")) or "")
        product = made_from.group(1).strip() if made_from else ""
    if not product:
        die("this folder was not made from the factory of a product: name one with --product, and what stays of the round goes there")
    if not os.path.isdir(os.path.join(product, "factory")):
        die("%s is not the factory of a product: it has no factory/" % product)
    product = os.path.abspath(product)
    slug = slug_of(name)
    if not slug:
        die('the name of the round, "%s", has no letter from a to z or digit to start the name of a folder with: '
            "give it one, ROUND in factory.env" % name)

    # A round keeps what stays of it under its name, and the factory of a product is shared:
    # the folder may be of another round. This one is known by a mark of its own.
    mark = (read(os.path.join(ROOT, "state", "id")) or "").strip()
    try:
        os.makedirs(os.path.join(ROOT, "state"), exist_ok=True)
        if not mark:
            mark = secrets.token_hex(8)
            write(os.path.join(ROOT, "state", "id"), mark + "\n")
    except OSError as error:
        die("state/ of this folder cannot be written (%s): nothing was kept, and the round is not closed" % error)
    kept = os.path.join(product, "rounds", slug)
    if os.path.isdir(kept) and os.listdir(kept) and (read(os.path.join(kept, ".round")) or "").strip() != mark:
        die('%s is already there, and this folder did not make it: another round of the product has the name "%s". '
            "Give this round a name of its own, ROUND in factory.env, and run this again" % (kept, name))
    # What this run knows of the checkouts is written before anything is kept: a later run,
    # with the worktrees gone, takes their paths out of its copies by it.
    known = checkouts()
    try:
        write(os.path.join(ROOT, "state", "close.checkouts"), "".join("%s\t%s\n" % pair for pair in known))
    except OSError as error:
        die("state/close.checkouts of this folder could not be written (%s): the round is not closed" % error)
    try:
        os.makedirs(kept, exist_ok=True)
        write(os.path.join(kept, ".round"), mark + "\n")
        names, notes = keep(kept, scrubber(known))
    except OSError as error:
        die("what stays of the round could not be written in %s (%s): the round is not closed" % (kept, error))
    print("close: %s" % name)
    print("  kept in %s: %s" % (kept, " ".join(names)))
    for note in notes:
        print("  " + note)

    readable, open_items = board()
    known, running, recorded = agents()
    locks = lock_holders(env)
    listed = {}
    for line in (read(os.path.join(ROOT, "state", "close.list")) or "").splitlines():
        cells = line.split("\t")
        if len(cells) == 3:
            listed[cells[0]] = (cells[1], cells[2])
    all_worktrees = worktrees()
    names_there = {entry[2] for entry in all_worktrees}
    may_remove = removing and readable and known and not running
    left = removed = unneeded = 0
    fetched, next_list = {}, []
    for shown, repo, wt_name, path in all_worktrees:
        why, facts = look(path, repo, wt_name, remote, fetched, open_items, names_there, locks)
        if why:
            print("  %s: stays. %s" % (shown, why))
            left += 1
            continue
        unneeded += 1
        with_it = ". What git ignores in it goes with it: %s" % facts["ignored"] if facts["ignored"] else ""
        if may_remove and listed.get(shown) == (facts["tip"], facts["ignored"]):
            done, said = remove(path, wt_name, facts, env.get("BRANCH_PREFIX") or "")
            if done:
                removed += 1
                print("  %s: %s" % (shown, said))
                continue
            print("  %s: not needed any more, and %s. %s%s" % (shown, said, facts["what"], with_it))
        elif may_remove:
            print("  %s: not needed any more. %s%s. It was not on the list of the run before, or it changed since: "
                  "it stays, and is on the list now" % (shown, facts["what"], with_it))
        else:
            print("  %s: not needed any more. %s%s" % (shown, facts["what"], with_it))
        next_list.append("%s\t%s\t%s" % (shown, facts["tip"], facts["ignored"]))
    print("  worktrees of wt/: %d still needed, %d not needed and still there, %d removed" % (left, unneeded - removed, removed))
    if not removing and unneeded:
        print("  %d worktree(s) can go: show this list to the operator, and after their OK run this again with --remove-merged" % unneeded)
    elif removing and not readable:
        print("  nothing was removed: board/STATUS.md could not be read, or has no Items table, so no item is known to be over")
    elif removing and not known:
        print("  nothing was removed: state/panes.tsv has agents of this factory (%s), and Herdr could not be asked "
              "whether they run. Run this in a pane inside Herdr" % ", ".join(recorded))
    elif removing and running:
        print("  nothing was removed: agents of this factory are running (%s). Stop them, bin/agents.py remove <name>, "
              "and run this again" % ", ".join(running))

    # The round is closed. A mark that cannot be written is said, and the product still has the round as open.
    try:
        write(os.path.join(ROOT, "state", "close.list"), "".join(line + "\n" for line in next_list))
        write(os.path.join(ROOT, "state", "closed"), "closed: %s\nproduct: %s\nkept: %s\n"
              % (time.strftime("%Y-%m-%d %H:%M"), product, kept))
    except OSError as error:
        die("state/closed of this folder could not be written (%s): the round is not closed" % error)
    rounds = os.path.join(product, ".open-rounds")
    still_open = read(rounds)
    if still_open is not None:
        here = {ROOT, os.path.realpath(ROOT)}
        lines = [line for line in still_open.splitlines()
                 if line.split("\t")[0] not in here and os.path.realpath(line.split("\t")[0]) not in here]
        try:
            write(rounds, "".join(line + "\n" for line in lines))
        except OSError as error:
            die("%s could not be written (%s): the product still has this round as open" % (rounds, error))
    print("The factory of the product has changes that are not committed: read them in %s, and commit with the operator's OK." % product)
    try:
        close_telemetry(env, left, unneeded - removed, removed, (known, running, recorded))
    except Exception as error:  # noqa: BLE001 - the round is closed; telemetry never changes that
        print("close: the telemetry of the round was not all exported (%s)" % error, file=sys.stderr)
    return 0


if __name__ == "__main__":
    sys.exit(main())
