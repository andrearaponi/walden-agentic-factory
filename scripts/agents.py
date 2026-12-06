#!/usr/bin/env python3
"""agents.py — the factory's agents in Herdr: start the team, add one, remove one.

  bin/agents.py up [--dry-run]               start every enabled agent of team.tsv in a new tab,
                                             and the telemetry daemon when telemetry is enabled
  bin/agents.py add NAME [--like OTHER] [--dry-run]
                                             start one more agent: a row of team.tsv that is
                                             off, or a copy of OTHER's row under the new name
  bin/agents.py remove NAME [--force]        close the pane of an agent that is not working
                                             and switch its row off
  bin/agents.py list                         the team and what each agent is doing

team.tsv has one agent per line, TAB-separated: name, role, kind, skills, arguments.
A line that starts with "#off " is an agent kept for later; other "#" lines are comments.
In the arguments {role_file}, {name} and {factory} are filled in. When the arguments do
not use {role_file}, the agent gets its role as its first prompt instead.

Kinds. The kind is the agent CLI, as `herdr agent start --kind` names it, and each row has
its own: one team can run on several. For pi and for Claude Code (claude) this script
knows which option takes the role file, and refuses a row that gives {role_file} to
another one: the agent would start without its role, and nothing would say so. It also
refuses a Claude Code row whose --settings file does not exist. Any other kind gets its
arguments as they are.

Skills. The skills column says which skills the agent's CLI may list and load by itself:
"all" (what the CLI finds, as in a row written without the column), "none", or names
separated by commas. pi is started with --no-skills and one --skill for each name. Claude
Code is started with a settings file, written in state/settings/, that turns off every
other skill installed for the user; a row's own --settings file is merged into it. A name
that the CLI would not find is refused. Skills that come from a plugin, and files that a
role reads by their path, are not touched by this.

Names. Agent names are unique in a Herdr session, and other factories may be running in
it. This factory's names carry the prefix chosen at setup (AGENT_PREFIX in factory.env);
NAME and OTHER can be given with or without it. A name that another agent of the session
already uses is refused, and `up --dry-run` inside Herdr is the way to check before starting.

Panes are split so that none becomes too narrow or too short; when the tab is full a
second tab is opened. Panes are recorded in state/panes.tsv. An agent is this factory's
only when it runs in the pane recorded for its name, and only recorded panes are closed.
"""
import glob
import json
import os
import re
import shlex
import subprocess
import sys
import time

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
TEAM = os.path.join(ROOT, "team.tsv")
PANES = os.path.join(ROOT, "state", "panes.tsv")
NAME_RE = re.compile(r"^[a-z][a-z0-9_-]{0,31}$")
OFF = "#off "
MIN_WIDTH, MIN_HEIGHT = 80, 30  # a pane smaller than this in both directions is not split
# What this script knows about an agent CLI. "role": the option that reads the role from a
# file. pi reads a file after --append-system-prompt; Claude Code takes what follows that
# option as the text itself, and has another option for a file. "files": options whose
# value is a file that must exist when the agent starts.
KINDS = {
    "pi": {"label": "pi", "role": "--append-system-prompt", "files": ()},
    "claude": {"label": "Claude Code", "role": "--append-system-prompt-file", "files": ("--settings",)},
}


def die(message, code=1):
    print("agents: " + message, file=sys.stderr)
    sys.exit(code)


def settings():
    out = {}
    path = os.path.join(ROOT, "factory.env")
    if os.path.exists(path):
        with open(path, encoding="utf-8") as handle:
            for line in handle:
                match = re.match(r"^\s*([A-Z_]+)=(.*)$", line)
                if match:
                    try:
                        parts = shlex.split(match.group(2), comments=True)
                    except ValueError:
                        parts = []
                    out[match.group(1)] = parts[0] if parts else ""
    return out


def telemetry_enabled():
    """Whether telemetry is enabled, by the rule of bin/telemetry.py: the endpoint is not empty and
    OTEL_SDK_DISABLED is not true; the environment wins over factory.env, even when empty."""
    conf = []

    def setting(name):
        if name in os.environ:
            return os.environ[name]
        if not conf:
            conf.append(settings())
        return conf[0].get(name, "")
    if setting("OTEL_SDK_DISABLED").strip().lower() == "true":
        return False
    return setting("OTEL_EXPORTER_OTLP_ENDPOINT").strip() != ""


def telemetry_log(action, name, severity="INFO", row=None, pane=None, say_missing=True):
    """One log of the team for the spool, when telemetry is enabled. It never changes what the
    command does: a failure is one line on standard error. A missing bin/telemetry.py prints
    `agents: telemetry: no bin/telemetry.py`, except from `up` (say_missing=False), whose line
    about the daemon names it once for the whole team."""
    if not telemetry_enabled():
        return
    command = [os.path.join(ROOT, "bin", "telemetry.py"), "--emit", "log", "agent.lifecycle",
               "severity=" + severity, "s:agent.action=" + action, "s:agent.name=" + name]
    if row:
        command += ["s:agent.role=" + row["role"], "s:agent.kind=" + row["kind"]]
    if pane:
        command.append("s:agent.pane=" + pane)
    try:
        subprocess.run(command, stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL)
    except FileNotFoundError:
        if say_missing:
            print("agents: telemetry: no bin/telemetry.py", file=sys.stderr)
    except OSError as error:
        print("agents: telemetry: %s" % " ".join((error.strerror or "error").split()), file=sys.stderr)


def tab_label():
    conf = settings()
    return conf.get("TAB_LABEL") or conf.get("ROUND") or os.path.basename(ROOT)


def herdr(*args, check=True):
    try:
        proc = subprocess.run(["herdr"] + list(args), capture_output=True, text=True)
    except FileNotFoundError:
        die("herdr is not installed or not in PATH")
    if proc.returncode != 0:
        if check:
            die("herdr %s failed: %s" % (" ".join(args[:2]), (proc.stderr or proc.stdout).strip()[:400]))
        return None
    try:
        return json.loads(proc.stdout) if proc.stdout.strip() else {}
    except ValueError:
        return {}


def in_herdr():
    return os.environ.get("HERDR_ENV") == "1"


def require_herdr():
    if not in_herdr():
        die("run this from a pane inside Herdr (HERDR_ENV is not 1)")


def team_lines():
    if not os.path.exists(TEAM):
        die("no team.tsv in " + ROOT)
    with open(TEAM, encoding="utf-8") as handle:
        return handle.read().split("\n")


def load_team():
    rows = []
    for index, raw in enumerate(team_lines()):
        line, off = raw, raw.startswith(OFF)
        if off:
            line = line[len(OFF):]
        elif line.startswith("#") or not line.strip():
            continue
        parts = line.split("\t")
        if len(parts) < 3:
            if off:
                continue
            die("team.tsv line %d: expected name<TAB>role<TAB>kind<TAB>arguments" % (index + 1))
        # A row written before the skills column has its arguments in the fourth one:
        # arguments start with an option, the skills never do.
        rest, skills = parts[3:], None
        if rest and not rest[0].lstrip().startswith("-"):
            skills, rest = rest[0].strip() or "all", rest[1:]
        rows.append({"name": parts[0].strip(), "role": parts[1].strip(), "kind": parts[2].strip(),
                     "skills": skills, "args": "\t".join(rest).strip(), "off": off, "line": index})
    names = [row["name"] for row in rows]
    for row in rows:
        if not NAME_RE.match(row["name"]):
            die("team.tsv: bad agent name %r (use [a-z][a-z0-9_-]*, 32 characters at most)" % row["name"])
        if names.count(row["name"]) > 1:
            die("team.tsv: the agent name %r appears twice" % row["name"])
    return rows


def write_team(lines):
    with open(TEAM, "w", encoding="utf-8") as handle:
        handle.write("\n".join(lines))


def row_text(row):
    middle = [] if row["skills"] is None else [row["skills"]]
    return "\t".join([row["name"], row["role"], row["kind"]] + middle + [row["args"]])


def load_panes():
    out = {}
    if os.path.exists(PANES):
        with open(PANES, encoding="utf-8") as handle:
            for line in handle:
                parts = line.rstrip("\n").split("\t")
                if len(parts) >= 3:
                    out[parts[0]] = {"pane": parts[1], "tab": parts[2]}
    return out


def save_panes(panes):
    os.makedirs(os.path.dirname(PANES), exist_ok=True)
    with open(PANES, "w", encoding="utf-8") as handle:
        for name, value in panes.items():
            handle.write("%s\t%s\t%s\n" % (name, value["pane"], value["tab"]))


def live():
    data = herdr("agent", "list", check=False) or {}
    return {a["name"]: a for a in (data.get("result", {}).get("agents") or []) if a.get("name")}


def ours(name, alive, panes):
    """The live agent with this name, when it runs in the pane this factory started it in."""
    agent = alive.get(name)
    if agent and name in panes and agent.get("pane_id") == panes[name]["pane"]:
        return agent
    return None


def foreign(name, alive, panes):
    """A live agent that has this name and is not this factory's: usually another factory's."""
    agent = alive.get(name)
    return agent if agent and not ours(name, alive, panes) else None


def full_name(name, known):
    """Accept an agent's name with or without the factory's prefix."""
    prefix = settings().get("AGENT_PREFIX", "")
    if name in known or not prefix or name.startswith(prefix):
        return name
    return prefix + name


def name_taken(names, alive):
    die("already used by other agents of this Herdr session: %s. Agent names are unique in a session, "
        "and this factory needs its own: choose another prefix (AGENT_PREFIX in factory.env, "
        "and the names in team.tsv)."
        % ", ".join("%s in pane %s" % (name, alive[name].get("pane_id", "?")) for name in names))


def check_kind(row, raw, fill):
    """Refuse what would start an agent of a known CLI without its role or its settings."""
    known = KINDS.get(row["kind"])
    if not known:
        return
    tokens = shlex.split(raw)
    for index, token in enumerate(tokens):
        option, value = (token.split("=", 1) + [None])[:2] if token.startswith("--") else (None, token)
        if value is None:  # `--option value`: the value is the next token, read on its own turn
            continue
        if option is None and index and tokens[index - 1].startswith("--") and "=" not in tokens[index - 1]:
            option = tokens[index - 1]
        if "{role_file}" in value and option != known["role"]:
            die("team.tsv: %s runs on %s, which reads a role file after `%s`: write `%s {role_file}`. "
                "As its arguments are, the agent would start without its role."
                % (row["name"], known["label"], known["role"], known["role"]))
        path = fill(value)
        if option in known["files"] and not path.lstrip().startswith("{") and not os.path.isfile(path):
            # A value that starts with a brace is JSON given in the row, not a file.
            die("team.tsv: the arguments of %s name %s, and that file does not exist. Each agent "
                "needs its own: write it before you start the agent." % (row["name"], path))


def wanted_skills(row):
    """The names in the skills column, or None when the agent sees what its CLI finds."""
    text = (row.get("skills") or "all").strip()
    if text.lower() == "all":
        return None
    if text.lower() == "none":
        return []
    return [name.strip() for name in text.split(",") if name.strip()]


def claude_skills():
    """What Claude Code lists as skills for the user: name -> where it is. The skills of
    ~/.claude/skills, the ones it synchronises from the account (skills/synced/), and the
    commands of ~/.claude/commands. The skills of plugins are not here: no setting hides them."""
    base = os.path.expanduser(os.environ.get("CLAUDE_CONFIG_DIR") or "~/.claude")
    out = {}
    folders = sorted(glob.glob(os.path.join(base, "skills", "*", "SKILL.md"))) \
        + sorted(glob.glob(os.path.join(base, "skills", "synced", "*", "*", "SKILL.md")))
    for path in folders:
        name = os.path.basename(os.path.dirname(path))
        with open(path, encoding="utf-8", errors="ignore") as handle:
            head = handle.read(2000)
        match = re.match(r"^---\n(.*?)\n---", head, re.S)
        if match:
            named = re.search(r"^name:\s*[\"']?([^\"'\n]+)", match.group(1), re.M)
            if named:
                name = named.group(1).strip()
        out.setdefault(name, os.path.dirname(path))
    for path in sorted(glob.glob(os.path.join(base, "commands", "*.md"))):
        out.setdefault(os.path.splitext(os.path.basename(path))[0], path)
    return out


def pi_skill(name):
    """Where pi would load this skill from: a path as it is, or the folder of a name."""
    if name.startswith(("/", "~")):
        path = os.path.expanduser(name)
        return path if os.path.exists(path) else None
    homes = ["~/.agents/skills", "~/.pi/agent/skills",
             os.path.join(os.environ.get("CLAUDE_CONFIG_DIR") or "~/.claude", "skills")]
    for home in homes:
        path = os.path.join(os.path.expanduser(home), name)
        if os.path.isfile(os.path.join(path, "SKILL.md")):
            return path
    return None


def with_skills(row, tokens, write):
    """The arguments, with what makes the agent's CLI list only the skills of its row."""
    wanted = wanted_skills(row)
    if wanted is None:
        return tokens
    name, kind = row["name"], row["kind"]
    if kind == "pi":
        out = tokens + ([] if "--no-skills" in tokens or "-ns" in tokens else ["--no-skills"])
        for skill in wanted:
            path = pi_skill(skill)
            if path is None:
                die("team.tsv: the skill %s of %s is not where pi looks for skills (~/.agents/skills, "
                    "~/.pi/agent/skills, and the skills of Claude Code): install it, or give its path." % (skill, name))
            if path not in tokens:
                out += ["--skill", path]
        return out
    if kind == "claude":
        installed = claude_skills()
        missing = [skill for skill in wanted if skill not in installed]
        if missing:
            die("team.tsv: the skill %s of %s is not installed for Claude Code (~/.claude/skills): the agent "
                "would start without it." % (", ".join(missing), name))
        settings, out, index = {}, [], 0
        while index < len(tokens):   # the row's own settings are merged into the file for this agent
            token = tokens[index]
            value = None
            if token == "--settings" and index + 1 < len(tokens):
                value, index = tokens[index + 1], index + 1
            elif token.startswith("--settings="):
                value = token.split("=", 1)[1]
            else:
                out.append(token)
            if value is not None:
                try:
                    if value.lstrip().startswith("{"):
                        settings = json.loads(value)
                    else:
                        with open(value, encoding="utf-8") as handle:
                            settings = json.load(handle)
                except (OSError, ValueError) as error:
                    die("team.tsv: the settings of %s cannot be read as JSON (%s): %s" % (name, value, error))
            index += 1
        hidden = {skill: "off" for skill in sorted(installed) if skill not in wanted}
        hidden.update(settings.get("skillOverrides") or {})   # what the operator says of a skill wins
        settings["skillOverrides"] = hidden
        path = os.path.join(ROOT, "state", "settings", name + ".json")
        if write:
            os.makedirs(os.path.dirname(path), exist_ok=True)
            with open(path, "w", encoding="utf-8") as handle:
                json.dump(settings, handle, indent=2, sort_keys=True)
                handle.write("\n")
        return out + ["--settings", path]
    die("team.tsv: %s runs on %s, and this script does not know how to limit the skills of that CLI: "
        "write `all` in its skills column, and give the options of the CLI in its arguments." % (name, kind))


def agent_command(row, pane, write=False):
    role_file = os.path.join(ROOT, "roles", row["role"] + ".md")
    if not os.path.exists(role_file):
        die("no role file %s for the agent %s" % (role_file, row["name"]))
    raw = row["args"]
    if re.search(r"<[^<>\s][^<>]*>", raw):
        die("team.tsv: fill the placeholder in the arguments of %s: %s" % (row["name"], raw))

    def fill(text):
        return text.replace("{role_file}", role_file).replace("{name}", row["name"]).replace("{factory}", ROOT)

    check_kind(row, raw, fill)
    command = ["herdr", "agent", "start", row["name"], "--kind", row["kind"], "--pane", pane,
               "--timeout", "180000"]
    extra = with_skills(row, shlex.split(fill(raw)), write)
    if extra:
        command += ["--"] + extra
    return command, role_file, "{role_file}" in raw


def start_agent(row, pane, say_missing=True):
    command, role_file, has_role = agent_command(row, pane, write=True)
    proc = None
    for _ in range(4):  # a pane that was just created may not be at its prompt yet
        proc = subprocess.run(command, capture_output=True, text=True)
        if proc.returncode == 0 or row["name"] in live():
            break
        time.sleep(3)
    else:
        telemetry_log("start-failed", row["name"], "ERROR", row, pane, say_missing)
        die("could not start %s in %s: %s" % (row["name"], pane, (proc.stderr or proc.stdout).strip()[:400]))
    if proc.returncode != 0:
        print("agents: %s started but is not ready yet: read its pane (%s)" % (row["name"], pane), file=sys.stderr)
    if not has_role:
        herdr("agent", "prompt", row["name"],
              "Read %s now: it is your role in this factory. Then wait for work." % role_file, check=False)
    print("started  %-26s %-13s %s" % (row["name"], row["role"], pane))
    telemetry_log("start", row["name"], row=row, pane=pane, say_missing=say_missing)


def split_direction(width, height):
    """Terminal cells are about twice as tall as wide: compare the width with twice the height."""
    if width >= 2.2 * height and width >= MIN_WIDTH:
        return "right"
    if height >= MIN_HEIGHT:
        return "down"
    if width >= MIN_WIDTH:
        return "right"
    return None


def new_pane(panes):
    """Split the largest pane of the factory's tabs, or open another tab when none can be split."""
    by_tab = {}
    for value in panes.values():
        by_tab.setdefault(value["tab"], []).append(value["pane"])
    best = None
    for tab, tab_panes in by_tab.items():
        layout = None
        for pane in tab_panes:
            layout = herdr("pane", "layout", "--pane", pane, check=False)
            if layout:
                break
        if not layout:
            continue
        for pane in layout.get("result", {}).get("layout", {}).get("panes", []):
            width, height = pane["rect"]["width"], pane["rect"]["height"]
            direction = split_direction(width, height)
            if direction and (best is None or width * height > best[0]):
                best = (width * height, pane["pane_id"], direction, tab)
    if best:
        data = herdr("pane", "split", "--pane", best[1], "--direction", best[2], "--cwd", ROOT, "--no-focus")
        return data["result"]["pane"]["pane_id"], best[3]
    data = herdr("tab", "create", "--workspace", os.environ.get("HERDR_WORKSPACE_ID", ""),
                 "--cwd", ROOT, "--label", tab_label() + " +", "--no-focus")
    return data["result"]["root_pane"]["pane_id"], data["result"]["tab"]["tab_id"]


def show(command):
    print("  " + " ".join(shlex.quote(part) for part in command))


def start_telemetry_daemon():
    """Start bin/telemetry.py --daemon when telemetry is enabled, and print what it printed. It never
    changes what `up` does: a failure is one line on standard error."""
    if not telemetry_enabled():
        return
    command = [os.path.join(ROOT, "bin", "telemetry.py"), "--daemon"]
    try:
        proc = subprocess.run(command, stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=30)
    except FileNotFoundError:
        why = "no bin/telemetry.py"
    except OSError as error:
        why = error.strerror or "error"
    except subprocess.TimeoutExpired:
        why = "no answer in 30 s"
    else:
        if proc.returncode == 0:
            for line in proc.stdout.splitlines():
                print(line)
            return
        lines = [line.strip() for line in proc.stderr.splitlines() if line.strip()]
        why = lines[-1] if lines else "exit %d" % proc.returncode
    print("agents: the telemetry daemon did not start (%s): bin/telemetry.py --daemon starts it"
          % " ".join(why.split()), file=sys.stderr)


def cmd_up(dry):
    rows = [row for row in load_team() if not row["off"]]
    if not rows:
        die("team.tsv has no enabled agent")
    for row in rows:
        agent_command(row, "<pane>")  # every check before anything is created
    alive, panes = (live(), load_panes()) if in_herdr() else ({}, {})
    taken = [row["name"] for row in rows if foreign(row["name"], alive, panes)]
    if taken:
        name_taken(taken, alive)
    if dry:
        print("would create a Herdr tab %r with cwd %s, then:" % (tab_label(), ROOT))
        for index, row in enumerate(rows):
            if index:
                print("  (split the largest pane)")
            show(agent_command(row, "<pane>")[0])
        print("names: free in this Herdr session" if in_herdr()
              else "names: not checked, this is not a pane inside Herdr")
        return
    require_herdr()
    running = [row["name"] for row in rows if ours(row["name"], alive, panes)]
    if running:
        die("already running: %s. Use `agents.py add NAME` for the others." % ", ".join(running))
    # --no-focus: the operator may be typing in another tab while the team starts.
    data = herdr("tab", "create", "--workspace", os.environ.get("HERDR_WORKSPACE_ID", ""),
                 "--cwd", ROOT, "--label", tab_label(), "--no-focus")
    tab, pane = data["result"]["tab"]["tab_id"], data["result"]["root_pane"]["pane_id"]
    for index, row in enumerate(rows):
        if index:
            pane, tab = new_pane(panes)
        panes[row["name"]] = {"pane": pane, "tab": tab}
        save_panes(panes)
        start_agent(row, pane, say_missing=False)
    cmd_list()
    start_telemetry_daemon()


def cmd_add(name, like, dry):
    rows = load_team()
    by_name = {row["name"]: row for row in rows}
    name = full_name(name, by_name)
    lines = team_lines()
    if name in by_name:
        row = by_name[name]
        if row["off"]:
            lines[row["line"]] = row_text(row)
    else:
        if not like:
            die("no agent %s in team.tsv: add a row for it, or copy one with --like OTHER" % name)
        like = full_name(like, by_name)
        if like not in by_name:
            die("no agent %s in team.tsv to copy" % like)
        if not NAME_RE.match(name):
            die("bad agent name %r (use [a-z][a-z0-9_-]*, 32 characters at most)" % name)
        row = dict(by_name[like], name=name, off=False)
        while lines and not lines[-1].strip():
            lines.pop()
        lines += [row_text(row), ""]
    command = agent_command(row, "<pane>")[0]
    alive, panes = (live(), load_panes()) if in_herdr() else ({}, {})
    if foreign(name, alive, panes):
        name_taken([name], alive)
    if ours(name, alive, panes):
        die("the agent %s is already running" % name)
    if dry:
        print("would split the largest pane of the factory and run:")
        show(command)
        return
    require_herdr()
    pane, tab = new_pane(panes)
    panes[name] = {"pane": pane, "tab": tab}
    save_panes(panes)
    start_agent(row, pane)
    write_team(lines)


def cmd_remove(name, force):
    require_herdr()
    panes = load_panes()
    name = full_name(name, panes)
    if name not in panes:
        die("%s is not in state/panes.tsv: this script closes only the panes it created" % name)
    alive = live()
    agent = ours(name, alive, panes)
    if agent and agent.get("agent_status") == "working" and not force:
        die("%s is working: wait until it is free, or use --force" % name)
    if agent is None and name in alive:
        print("agents: the name %s now belongs to another agent (pane %s): nothing is closed"
              % (name, alive[name].get("pane_id", "?")), file=sys.stderr)
    else:
        herdr("pane", "close", panes[name]["pane"], check=False)
    pane = panes[name]["pane"]
    del panes[name]
    save_panes(panes)
    lines = team_lines()
    for row in load_team():
        if row["name"] == name and not row["off"]:
            lines[row["line"]] = OFF + row_text(row)
    write_team(lines)
    print("removed  %s (its row in team.tsv is off; `agents.py add %s` brings it back)" % (name, name))
    telemetry_log("remove", name, pane=pane)


def cmd_list():
    panes = load_panes()
    alive = live() if in_herdr() else {}
    print("%-26s %-13s %-9s %-8s %s" % ("NAME", "ROLE", "KIND", "PANE", "STATE"))
    for row in load_team():
        name = row["name"]
        mine, other = ours(name, alive, panes), foreign(name, alive, panes)
        pane = panes.get(name, {}).get("pane", "-")
        if mine:
            state = mine.get("agent_status", "unknown")
        elif other:
            state = "NAME TAKEN by another agent, in pane %s" % other.get("pane_id", "?")
        else:
            state = "off" if row["off"] else "not running"
        print("%-26s %-13s %-9s %-8s %s" % (name, row["role"], row["kind"], pane, state))
    if not in_herdr():
        print("(not inside Herdr: states and name clashes are not checked)")


def main(argv):
    if not argv or argv[0] in ("-h", "--help"):
        print(__doc__.strip())
        return 0 if argv else 2
    command, rest = argv[0], argv[1:]
    dry = "--dry-run" in rest
    force = "--force" in rest
    like = None
    if "--like" in rest:
        position = rest.index("--like")
        if position + 1 >= len(rest):
            die("--like needs the name of an agent of team.tsv")
        like = rest[position + 1]
        del rest[position:position + 2]
    names = [arg for arg in rest if not arg.startswith("--")]
    if command == "up":
        cmd_up(dry)
    elif command == "add" and len(names) == 1:
        cmd_add(names[0], like, dry)
    elif command == "remove" and len(names) == 1:
        cmd_remove(names[0], force)
    elif command == "list":
        cmd_list()
    else:
        print(__doc__.strip(), file=sys.stderr)
        return 2
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
