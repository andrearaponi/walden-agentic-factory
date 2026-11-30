#!/usr/bin/env python3
"""session-costs.py — what each agent of the round used, read from the sessions its CLI keeps.

  bin/session-costs.py [--since "YYYY-MM-DD HH:MM"] [--cwd DIR]
                       [--pi-sessions DIR] [--claude-projects DIR]

An agent CLI keeps one file per session, in a folder named after the directory the session
started in. The agents start in the factory folder, so each CLI has one folder with their
sessions. This reads the sessions of pi and of Claude Code and prints one row per agent:
its CLI, models and sessions, its first and last response, responses, tool calls, tokens
(output, cache written, cache read, uncached input), compactions, and the cost that the
CLI estimated. A team that runs on both gets one table. Read-only.

  pi           ~/.pi/agent/sessions/--<the folder, with "-" for each "/">--/
  Claude Code  ~/.claude/projects/<the folder, with "-" for every character that is not a
               letter or a digit>/, under $CLAUDE_CONFIG_DIR when it is set. The sessions
               of an agent's sub-agents are counted with it.

An agent is the --name its session was started with. A session that pi starts with /new
has no name until /name gives it one: it is listed under the name of its file. --since
keeps the responses from that local time on: what the agents used since the last
integration, for example.

The cost is an estimate at the provider's list prices: with a subscription it is an
equivalent, not a bill. pi writes it with every response. Claude Code writes it when a
session ends, and for the whole session: a session that is still open, or that started
before --since, is not in the sum. The row then ends with "+", or shows "?" when none of
the agent's sessions is in it. Claude Code deletes a session 30 days after its last use,
unless its settings say otherwise (cleanupPeriodDays): run this before then.

Other agent CLIs keep their own records: use their usage report instead.
"""
import collections
import datetime
import glob
import json
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
TOKENS = ("output", "cache_write", "cache_read", "input")


def when(value):
    """A time of a session file, as written by either CLI: ISO text, or milliseconds."""
    try:
        if isinstance(value, (int, float)) and not isinstance(value, bool):
            return datetime.datetime.fromtimestamp(value / 1000.0, datetime.timezone.utc)
        if isinstance(value, str) and value:
            parsed = datetime.datetime.fromisoformat(value.replace("Z", "+00:00"))
            return parsed if parsed.tzinfo else parsed.replace(tzinfo=datetime.timezone.utc)
    except (ValueError, OverflowError, OSError):
        pass
    return None


def events(path):
    with open(path, encoding="utf-8", errors="ignore") as handle:
        for line in handle:
            try:
                event = json.loads(line)
            except ValueError:
                continue
            if isinstance(event, dict):
                yield event


def new_session(cli, path):
    return {"name": None, "cli": cli, "file": os.path.basename(path), "models": collections.Counter(),
            "first": None, "last": None, "responses": 0, "tools": 0, "compactions": 0,
            "output": 0, "cache_write": 0, "cache_read": 0, "input": 0,
            "cost": None, "started": None}


def count(session, at, model, usage, names):
    """One response of a model, with its tokens."""
    session["responses"] += 1
    session["models"][model or "-"] += 1
    if at:
        session["first"] = min(session["first"], at) if session["first"] else at
        session["last"] = max(session["last"], at) if session["last"] else at
    for key, name in zip(TOKENS, names):
        session[key] += usage.get(name) or 0


def inside(at, since):
    return since is None or (at is not None and at >= since)


def read_pi(path, since):
    session, model = new_session("pi", path), None
    cost = 0.0
    for event in events(path):
        kind, at = event.get("type"), when(event.get("timestamp"))
        if kind == "session_info" and event.get("name"):
            session["name"] = event["name"]
        elif kind == "model_change":
            model = event.get("modelId") or model
        elif kind == "compaction" and inside(at, since):
            session["compactions"] += 1
        elif kind == "message":
            message = event.get("message") or {}
            if message.get("role") != "assistant":
                continue
            at = at or when(message.get("timestamp"))
            if not inside(at, since):
                continue
            usage = message.get("usage") or {}
            count(session, at, message.get("model") or model, usage, ("output", "cacheWrite", "cacheRead", "input"))
            spent = usage.get("cost")
            cost += (spent.get("total") if isinstance(spent, dict) else spent) or 0
            session["tools"] += sum(1 for part in message.get("content") or []
                                    if isinstance(part, dict) and part.get("type") == "toolCall")
    session["cost"] = cost  # pi writes the cost with each response: what was counted is known
    return session


def read_claude(path, since):
    session = new_session("claude", path)
    recorded = None
    subagents = sorted(glob.glob(os.path.join(os.path.splitext(path)[0], "subagents", "*.jsonl")))
    for index, source in enumerate([path] + subagents):
        seen = set()
        for event in events(source):
            kind, at = event.get("type"), when(event.get("timestamp"))
            if index == 0 and event.get("agentName"):
                session["name"] = event["agentName"]
            if kind == "cost-state" and index == 0:
                recorded = event.get("totalCostUSD")
            elif kind == "system" and event.get("subtype") == "compact_boundary" and inside(at, since):
                session["compactions"] += 1
            elif kind == "assistant":
                message = event.get("message") or {}
                model = message.get("model") or "-"
                if model.startswith("<"):
                    continue  # a message that Claude Code wrote itself, not a response of a model
                if at and (session["started"] is None or at < session["started"]):
                    session["started"] = at
                if not inside(at, since):
                    continue
                session["tools"] += sum(1 for part in message.get("content") or []
                                        if isinstance(part, dict) and part.get("type") == "tool_use")
                # A response is written once per block of its content, each time with the
                # usage of the whole response: count it once.
                ident = message.get("id")
                if ident is not None and ident in seen:
                    continue
                seen.add(ident)
                count(session, at, model, message.get("usage") or {},
                      ("output_tokens", "cache_creation_input_tokens", "cache_read_input_tokens", "input_tokens"))
    # The cost is of the whole session: it counts only when the whole session is in the window.
    if isinstance(recorded, (int, float)) and inside(session["started"], since):
        session["cost"] = float(recorded)
    return session


def pi_folders(base, cwd):
    return [os.path.join(base, "--" + cwd.strip("/").replace("/", "-") + "--")]


def claude_folders(base, cwd):
    encoded = re.sub(r"[^A-Za-z0-9-]", "-", cwd)
    if len(encoded) <= 200:
        return [os.path.join(base, encoded)]
    # Claude Code cuts a long name and ends it with a hash.
    return sorted(glob.glob(os.path.join(base, encoded[:200] + "*"))) or [os.path.join(base, encoded[:200])]


def minutes(at):
    return at.astimezone().strftime("%Y-%m-%d %H:%M") if at else ""


def cost_cell(row):
    if not row["costed"]:
        return "?" if row["sessions"] else ""
    return "%.2f%s" % (row["cost"], " +" if row["costed"] < row["sessions"] else "")


def cells(first, row, models, tokens):
    return [first, row.get("cli", ""), models, str(row["sessions"]), minutes(row["first"]), minutes(row["last"]),
            str(row["responses"]), str(row["tools"])] \
        + [tokens(row[key]) for key in TOKENS] + [str(row["compactions"]), cost_cell(row)]


def main(argv):
    cwd = ROOT
    pi_base = os.path.expanduser("~/.pi/agent/sessions")
    claude_base = os.path.join(os.path.expanduser(os.environ.get("CLAUDE_CONFIG_DIR") or "~/.claude"), "projects")
    since = None
    args = list(argv)
    while args:
        arg = args.pop(0)
        if arg == "--cwd" and args:
            cwd = args.pop(0)
        elif arg == "--pi-sessions" and args:
            pi_base = os.path.expanduser(args.pop(0))
        elif arg == "--claude-projects" and args:
            claude_base = os.path.expanduser(args.pop(0))
        elif arg == "--since" and args:
            text = args.pop(0)
            try:
                since = datetime.datetime.strptime(text, "%Y-%m-%d %H:%M").astimezone()
            except ValueError:
                print('session-costs: --since takes a local time as "YYYY-MM-DD HH:MM", not %r' % text, file=sys.stderr)
                return 2
        else:
            print(__doc__.strip())
            return 0 if arg in ("-h", "--help") else 2

    # The folder as it was typed and as the system resolves it: a CLI may record either.
    places = []
    for folder in (os.path.abspath(cwd), os.path.realpath(cwd)):
        if folder not in places:
            places.append(folder)
    sources = []
    for folder in places:
        sources += [(read_pi, d) for d in pi_folders(pi_base, folder)]
        sources += [(read_claude, d) for d in claude_folders(claude_base, folder)]
    done, sessions = set(), []
    for reader, folder in sources:
        if (reader, folder) in done:
            continue
        done.add((reader, folder))
        for path in sorted(glob.glob(os.path.join(folder, "*.jsonl"))):
            session = reader(path, since)
            if session["responses"]:
                sessions.append(session)
    if not sessions:
        print("session-costs: no session with a response%s in:" % (" since then" if since else ""), file=sys.stderr)
        for _, folder in sources:
            print("  " + folder, file=sys.stderr)
        return 1

    def empty():
        row = {"sessions": 0, "costed": 0, "cost": 0.0, "models": collections.Counter(), "first": None, "last": None,
               "responses": 0, "tools": 0, "compactions": 0}
        row.update((key, 0) for key in TOKENS)
        return row

    agents, total = collections.OrderedDict(), empty()
    for session in sessions:
        # Without a name, a session is called by its file: pi starts it with a time, Claude Code with an id.
        key = (session["name"] or session["file"][:19 if session["cli"] == "pi" else 8], session["cli"])
        for row in (agents.setdefault(key, dict(empty(), cli=session["cli"])), total):
            row["sessions"] += 1
            row["models"].update(session["models"])
            for field in ("responses", "tools", "compactions") + TOKENS:
                row[field] += session[field]
            for field, pick in (("first", min), ("last", max)):
                if session[field]:
                    row[field] = pick(row[field], session[field]) if row[field] else session[field]
            if session["cost"] is not None:
                row["costed"] += 1
                row["cost"] += session["cost"]

    head = ["Agent", "CLI", "Models", "Sessions", "From", "To", "Responses", "Tool calls", "Output",
            "Cache written", "Cache read", "Input", "Compactions", "Cost (est.)"]
    # A round writes millions of tokens. A small one, or a short time, is counted in thousands,
    # so that the table is not a column of zeros.
    if total["output"] >= 1e6:
        unit, tokens = "millions", lambda n: "%.2fM" % (n / 1e6)
    else:
        unit, tokens = "thousands", lambda n: "%.1fK" % (n / 1e3)
    lines = [head, ["---"] * len(head)]
    for (name, _), row in sorted(agents.items(), key=lambda item: (-item[1]["output"], item[0])):
        lines.append(cells(name, row, ", ".join(model for model, _ in row["models"].most_common()), tokens))
    lines.append(cells("Total", total, "", tokens))
    for line in lines:
        print(re.sub(r" +", " ", "| " + " | ".join(line) + " |"))
    missing = total["sessions"] - total["costed"]
    if missing:
        print("\n+ %d session(s) are not in the cost: Claude Code writes the cost of a session when the session "
              "ends, and for the whole session. A session still open, or one that started before --since, has "
              "none here. ? means that none of the agent's sessions has one." % missing)
    print("\nTokens in %s. The cost is what each CLI estimated at list prices: with a subscription it is "
          "an equivalent, not a bill." % unit)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
