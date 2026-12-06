#!/usr/bin/env python3
"""telemetry_session.py — the state that a session reader keeps and its checks, and the items of the round.

A module of bin/telemetry.py: it is imported, never run.
"""
import os
import re
from telemetry_core import REAL, ROOT
from telemetry_record import _hex16, _json_default, _links, _number, _reject


# ---------------------------------------------------------------- session files

SESSION_IDLE = 60
MAX_CALLS = 256
MAX_KEPT = 262144
ISO_TIME = re.compile(r"(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)(\.\d{1,9})?(Z|[+-]\d\d:\d\d)?")
DECIMAL_TEXT = re.compile(r"-?\d+(\.\d+)?")
WORKTREE_PATH = re.compile(r"(?<![A-Za-z0-9._-])wt/[A-Za-z0-9._-]+/([A-Za-z0-9._-]+)")
ID_CHARS = r"[A-Za-z0-9._-]"
FIRST_FIELDS = ("kind", "conversation", "agent", "model", "provider", "item", "prompt", "time", "calls", "last")
HIERARCHY_FIELDS = FIRST_FIELDS + ("first", "asked", "turn", "traces", "stretch", "cwd")
SESSION_FIELDS = HIERARCHY_FIELDS + ("cmodel", "skill", "queued")
FIRST_CALL_FIELDS = ("id", "parent", "item", "source", "name", "start", "line")
HIERARCHY_CALL_FIELDS = FIRST_CALL_FIELDS + ("scope", "dispatch")
CALL_FIELDS = HIERARCHY_CALL_FIELDS + ("kind", "skills")
HIERARCHY_TURN_FIELDS = ("id", "span", "item", "source", "scope", "start", "end")
TURN_FIELDS = HIERARCHY_TURN_FIELDS + ("skills",)
HIERARCHY_TRACE_FIELDS = ("start", "end", "asks")
TRACE_FIELDS = HIERARCHY_TRACE_FIELDS + ("skills",)
SCOPES = ("item", "round", "integration")
# Two fields of the session object of a Claude Code file, absent from the entries written before them:
# the total cost of its last cost-state line, and the cost that factory.cost.usd already has.
COST_FIELDS = ("cost", "cost_added")
MAX_ASKS = 64
MAX_RUNS = 16
MAX_DISPATCHES = 1024
MAX_QUEUED = 16
SHELL_TOOLS = {"pi": "bash", "claude": "Bash"}
MAX_CALL_SKILLS = 4
MAX_SKILLS = 32

def session_folders(environ):
    """[(kind, folder)] of the factory: pi and Claude Code, for ROOT and for REAL when they differ."""
    home = os.path.expanduser("~")
    config = environ.get("CLAUDE_CONFIG_DIR", "")
    config = os.path.expanduser(config) if config else os.path.join(home, ".claude")
    paths = [ROOT] if ROOT == REAL else [ROOT, REAL]
    folders = []
    for path in paths:
        folders.append(("pi", os.path.join(home, ".pi", "agent", "sessions",
                                           "--" + path.strip("/").replace("/", "-") + "--")))
    projects = os.path.join(config, "projects")
    for path in paths:
        encoded = re.sub(r"[^A-Za-z0-9-]", "-", path)
        if len(encoded) <= 200:
            folders.append(("claude", os.path.join(projects, encoded)))
            continue
        try:
            names = sorted(n for n in os.listdir(projects) if n.startswith(encoded[:200]))
        except OSError:
            names = []
        for name in names:
            folders.append(("claude", os.path.join(projects, name)))
    return folders


def session_files(environ):
    """[(kind, real path)] of every session file of the factory, in the order of their paths."""
    found = {}
    for kind, folder in session_folders(environ):
        try:
            names = os.listdir(folder)
        except OSError:
            continue
        for name in names:
            if name.endswith(".jsonl"):
                found.setdefault(os.path.realpath(os.path.join(folder, name)), kind)
    return [(found[path], path) for path in sorted(found)]


def _parse_json(raw):
    import json
    from decimal import Decimal
    try:
        obj = json.loads(raw.decode("utf-8"), parse_float=Decimal, parse_constant=_reject)
    except (ValueError, RecursionError):
        return None
    return obj if isinstance(obj, dict) else None


def _count(value):
    """An int that is not a bool, else None."""
    if isinstance(value, int) and not isinstance(value, bool):
        return value
    return None


def _tokens(value):
    number = _count(value)
    return number if number is not None and number >= 0 else 0


def _name(value):
    return value if isinstance(value, str) and value != "" else None


def _iso_seconds(text):
    """Decimal seconds of an ISO 8601 text, or None."""
    from datetime import datetime
    from decimal import Decimal
    if not isinstance(text, str):
        return None
    match = ISO_TIME.fullmatch(text)
    if not match:
        return None
    zone = match.group(3)
    if zone is None or zone == "Z":
        zone = "+00:00"
    try:
        whole = int(datetime.fromisoformat(match.group(1) + zone).timestamp())
    except (ValueError, OverflowError, OSError):
        return None
    if whole < 0:
        return None
    return Decimal(whole) + (Decimal("0" + match.group(2)) if match.group(2) else 0)


def _ms_seconds(value):
    from decimal import Decimal
    number = _number(value)
    if number is None or number < 0:
        return None
    return Decimal(number) / 1000


def _dec(text):
    from decimal import Decimal
    return Decimal(text) if text is not None else None


def _fmt(value):
    return format(value, "f") if value is not None else None


def _dumps(value):
    import json
    return json.dumps(value, default=_json_default, ensure_ascii=False, separators=(",", ":"))


def _text_parts(content):
    """The text of a message content: a string, or its text parts joined with a newline;
    None when it is neither."""
    if isinstance(content, str):
        return content
    if isinstance(content, list):
        return "\n".join(p["text"] for p in content
                         if isinstance(p, dict) and p.get("type") == "text" and isinstance(p.get("text"), str))
    return None


def _new_session(kind):
    state = {"kind": kind, "conversation": None, "agent": None, "model": None, "provider": None,
             "item": None, "prompt": None, "time": None, "calls": [], "last": None, "first": None,
             "asked": None, "turn": None, "traces": {}, "stretch": {}, "cwd": None, "cmodel": None,
             "skill": None, "queued": []}
    if kind == "claude":
        state.update({"cost": None, "cost_added": "0"})
    return state


def _copy_session(state):
    copy = dict(state)
    copy["calls"] = [dict(call, dispatch=[list(run) for run in call["dispatch"]], skills=list(call["skills"]))
                     for call in state["calls"]]
    copy["last"] = dict(state["last"]) if state["last"] else None
    copy["asked"] = list(state["asked"]) if state["asked"] else None
    copy["turn"] = dict(state["turn"], skills=list(state["turn"]["skills"])) if state["turn"] else None
    copy["traces"] = dict((key, dict(entry, asks=[list(ask) for ask in entry["asks"]], skills=list(entry["skills"])))
                          for key, entry in state["traces"].items())
    copy["stretch"] = dict(state["stretch"])
    copy["queued"] = [list(queued) for queued in state["queued"]]
    return copy


def _is_offset(value, below):
    return isinstance(value, int) and not isinstance(value, bool) and 0 <= value < below


def _is_decimal_text(value):
    return isinstance(value, str) and DECIMAL_TEXT.fullmatch(value) is not None


def _is_cost_text(value):
    """The text of a finite Decimal, which str() may write with an exponent."""
    from decimal import Decimal, InvalidOperation
    if not isinstance(value, str):
        return False
    try:
        return Decimal(value).is_finite()
    except InvalidOperation:
        return False


def cost_to_add(state):
    """The recorded cost of a Claude Code session that factory.cost.usd does not have yet, as a
    Decimal above 0; else None. A total that did not grow, or that is lower, adds nothing."""
    cost = _dec(state.get("cost"))
    if cost is None:
        return None
    more = cost - _dec(state.get("cost_added", "0"))
    return more if more > 0 else None


def _is_nanos(value):
    return isinstance(value, int) and not isinstance(value, bool) and value >= 0


def _texts_or_none(obj, keys):
    return all(obj[key] is None or isinstance(obj[key], str) for key in keys)


def _is_ask(value):
    return isinstance(value, list) and len(value) == 2 and _hex16(value[0]) is not None and _is_nanos(value[1])


def _valid_run(run):
    return (isinstance(run, list) and len(run) == 2 and isinstance(run[0], str)
            and (run[1] is None or _hex16(run[1]) is not None))


def _valid_call(call, offset, fields):
    if not isinstance(call, dict) or set(call) != set(fields):
        return False
    if not isinstance(call["id"], str) or _hex16(call["parent"]) is None:
        return False
    if not _texts_or_none(call, ("item", "source", "name")):
        return False
    if call["start"] is not None and not _is_decimal_text(call["start"]):
        return False
    if "scope" in fields:
        runs = call["dispatch"]
        if call["scope"] not in SCOPES or not isinstance(runs, list) or len(runs) > MAX_RUNS:
            return False
        if not all(_valid_run(run) for run in runs):
            return False
    if "kind" in fields:
        if not _texts_or_none(call, ("kind",)) or not _valid_skills(call["skills"], MAX_CALL_SKILLS):
            return False
    return _is_offset(call["line"], offset)


def _valid_skills(skills, most):
    return isinstance(skills, list) and len(skills) <= most and all(isinstance(name, str) for name in skills)


def _valid_queued(queued, offset):
    """[offset of its line, time or None, hash of the text, item or None] of a queued prompt."""
    return (isinstance(queued, list) and len(queued) == 4 and _is_offset(queued[0], offset)
            and (queued[1] is None or _is_nanos(queued[1])) and _hex16(queued[2]) is not None
            and (queued[3] is None or isinstance(queued[3], str)))


def _valid_turn(turn, fields):
    if turn is None:
        return True
    if not isinstance(turn, dict) or set(turn) != set(fields):
        return False
    if not isinstance(turn["id"], str) or _hex16(turn["span"]) is None or turn["scope"] not in SCOPES:
        return False
    if not _texts_or_none(turn, ("item", "source")):
        return False
    if "skills" in fields and not _valid_skills(turn["skills"], MAX_SKILLS):
        return False
    return all(turn[key] is None or _is_nanos(turn[key]) for key in ("start", "end"))


def _valid_open_sessions(traces, stretch, fields):
    if not isinstance(traces, dict) or not isinstance(stretch, dict):
        return False
    for entry in traces.values():
        if not isinstance(entry, dict) or set(entry) != set(fields):
            return False
        if "skills" in fields and not _valid_skills(entry["skills"], MAX_SKILLS):
            return False
        if not all(entry[key] is None or _is_nanos(entry[key]) for key in ("start", "end")):
            return False
        asks = entry["asks"]
        if not isinstance(asks, list) or len(asks) > MAX_ASKS or not all(_is_ask(ask) for ask in asks):
            return False
    return all(_is_nanos(count) for count in stretch.values())


# The shapes of a session object: its fields, those of a pending call, of the turn and of a trace.
SHAPES = {"current": (SESSION_FIELDS, CALL_FIELDS, TURN_FIELDS, TRACE_FIELDS),
          "hierarchy": (HIERARCHY_FIELDS, HIERARCHY_CALL_FIELDS, HIERARCHY_TURN_FIELDS, HIERARCHY_TRACE_FIELDS),
          "first": (FIRST_FIELDS, FIRST_CALL_FIELDS, (), ())}


def _valid_session(state, kind, offset, shape):
    """True when a session object read from cursors.json is in this shape: the one the reader
    writes, that of the revision session-trace-hierarchy, or the ten fields of the first version.
    A Claude Code object of the first two may have the cost fields."""
    fields, call_fields, turn_fields, trace_fields = SHAPES[shape]
    optional = set(COST_FIELDS) if kind == "claude" and shape != "first" else set()
    if not isinstance(state, dict) or set(state) - optional != set(fields) or state["kind"] != kind:
        return False
    if state.get("cost") is not None and not _is_cost_text(state["cost"]):
        return False
    if "cost_added" in state and not _is_cost_text(state["cost_added"]):
        return False
    if not _texts_or_none(state, ("conversation", "agent", "model", "provider", "item")):
        return False
    if state["prompt"] is not None and not _is_offset(state["prompt"], offset):
        return False
    if state["time"] is not None and not _is_decimal_text(state["time"]):
        return False
    calls = state["calls"]
    if not isinstance(calls, list) or len(calls) > MAX_CALLS:
        return False
    if not all(_valid_call(call, offset, call_fields) for call in calls):
        return False
    last = state["last"]
    if last is not None:
        if not isinstance(last, dict) or set(last) != {"id", "span", "item", "source"}:
            return False
        if not isinstance(last["id"], str) or _hex16(last["span"]) is None:
            return False
        if not _texts_or_none(last, ("item", "source")):
            return False
    if shape == "first":
        return True
    if shape == "current":
        if not _texts_or_none(state, ("cmodel", "skill")):
            return False
        queued = state["queued"]
        if not isinstance(queued, list) or len(queued) > MAX_QUEUED:
            return False
        if not all(_valid_queued(entry, offset) for entry in queued):
            return False
    if state["first"] is not None and not _is_decimal_text(state["first"]):
        return False
    if state["asked"] is not None and not _is_ask(state["asked"]):
        return False
    if state["cwd"] is not None and not isinstance(state["cwd"], str):
        return False
    return (_valid_turn(state["turn"], turn_fields)
            and _valid_open_sessions(state["traces"], state["stretch"], trace_fields))


def _first_time(path, kind, offset):
    """The time of the first line before offset that has a valid timestamp, as decimal text."""
    position = 0
    with open(path, "rb") as handle:
        while position < offset:
            line = handle.readline()
            if not line.endswith(b"\n"):
                break
            position += len(line)
            obj = _parse_json(line)
            if obj is None or (kind == "claude" and obj.get("isSidechain") is True):
                continue
            moment = _iso_seconds(obj.get("timestamp"))
            if moment is not None:
                return _fmt(moment)
    return None


def load_state(ctx, state, path, kind, offset):
    """(state, upgraded) of the session object of a cursor entry. An entry of an earlier shape is
    completed, so that its file goes on from its offset; (None, False) when the object is in no
    shape the reader knows. OSError when the session file cannot be read."""
    if _valid_session(state, kind, offset, "current"):
        return _copy_session(state), False
    if _valid_session(state, kind, offset, "first"):
        role = ctx.roles.get(state["agent"])
        calls = [dict(call, scope="item" if call["item"] else "integration" if role == "tester" else "round",
                      dispatch=[]) for call in state["calls"]]
        state = dict(state, calls=calls, first=_first_time(path, kind, offset), asked=None, turn=None,
                     traces={}, stretch={}, cwd=None)
    elif not _valid_session(state, kind, offset, "hierarchy"):
        return None, False
    turn = state["turn"]
    return _copy_session(dict(
        state, cmodel=state["model"] if kind == "pi" else None, skill=None, queued=[],
        calls=[dict(call, kind=None, skills=[]) for call in state["calls"]],
        turn=dict(turn, skills=[]) if turn else None,
        traces=dict((key, dict(entry, skills=[])) for key, entry in state["traces"].items()))), True


# ---------------------------------------------------------------- what an export keeps of the whole tree

def _new_tree():
    return {"final": False, "roots_sent": False, "extents": {}, "round": None, "dispatches": []}


def _is_extent(value):
    return isinstance(value, list) and len(value) == 2 and all(_is_nanos(v) for v in value)


def _valid_dispatch(value):
    if not isinstance(value, list) or len(value) != 6:
        return False
    agent, digest, start, end, trace, span = value
    return (_valid_run([agent, digest]) and _is_nanos(start) and _is_nanos(end)
            and bool(_links([{"trace_id": trace, "span_id": span}])))


def _valid_tree(tree):
    if not isinstance(tree, dict) or set(tree) != set(_new_tree()):
        return False
    if not isinstance(tree["final"], bool) or not isinstance(tree["roots_sent"], bool):
        return False
    if not isinstance(tree["extents"], dict) or not all(_is_extent(v) for v in tree["extents"].values()):
        return False
    if tree["round"] is not None and not _is_extent(tree["round"]):
        return False
    dispatches = tree["dispatches"]
    return (isinstance(dispatches, list) and len(dispatches) <= MAX_DISPATCHES
            and all(_valid_dispatch(d) for d in dispatches))


# What one export cycle reads once and every session file uses.

def _cells(line):
    return [re.sub(r"[`*]", "", cell).strip() for cell in line.split("|")]


def read_items():
    """{id: {"worktree", "holders"}} from board/STATUS.md, "## Items", as scripts/approve.sh reads it."""
    items = {}
    try:
        with open(os.path.join(ROOT, "board", "STATUS.md"), encoding="utf-8") as handle:
            lines = handle.read().split("\n")
    except (OSError, ValueError):
        return items
    inside, rows = False, []
    for line in lines:
        if line.startswith("## "):
            inside = re.match(r"^## Items[ \t\r\f\v]*$", line) is not None
            continue
        if not inside or not line.startswith("|"):
            continue
        cells = _cells(line)
        if all(re.fullmatch(r"[-: ]*", cell) for cell in cells):
            if rows:
                rows.pop()      # the row before the separator is the header
            continue
        rows.append(cells)
    for cells in rows:
        cells = cells + [""] * 6
        item = cells[2]
        if not re.fullmatch(ID_CHARS + "+", item) or item in items:
            continue
        match = re.match(ID_CHARS + "+", cells[3])
        items[item] = {"worktree": match.group(0) if match else "",
                       "holders": set(re.findall(ID_CHARS + "+", cells[5]))}
    return items


def _read_table(path, role):
    """{name: column 2} of team.tsv (role=True) or state/panes.tsv, read as scripts/agents.py reads them."""
    table = {}
    try:
        with open(path, encoding="utf-8") as handle:
            lines = handle.read().split("\n")
    except (OSError, ValueError):
        return table
    for raw in lines:
        line = raw
        if role:
            if raw.startswith("#off "):
                line = raw[len("#off "):]
            elif raw.startswith("#") or not raw.strip():
                continue
        parts = line.split("\t")
        if len(parts) < 3:
            continue
        table.setdefault(parts[0].strip(), parts[1].strip())
    return table
