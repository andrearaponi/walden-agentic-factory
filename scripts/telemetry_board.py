#!/usr/bin/env python3
"""telemetry_board.py — reading the boards and bin/status.py for the sampler.

A module of bin/telemetry.py: it is imported, never run.
"""
import os
import re
import time
from telemetry_core import ROOT


# ---------------------------------------------------------------- the sampler

STATUS_SECONDS = 60
PHASES = ("queued", "preparation", "reproduction", "spec", "round 0", "implementation", "review", "delta",
          "ready", "integrated", "delivered", "merged", "done", "dropped")
UNITS = {"factory.items": "{item}", "factory.agents": "{agent}", "factory.questions.blocking": "{question}",
         "factory.questions.non_blocking": "{question}", "factory.lock.held_seconds": "s",
         "factory.disk.free_gb": "GBy", "factory.disk.min_free_gb": "GBy", "factory.attention.count": "{line}"}
QUESTION = re.compile(r"^- \*\*(.+?)\*\*\s*(?:\((\d{4}-\d{2}-\d{2} \d{2}:\d{2})(?:,\s*([^)]*))?\))?\s*[—–-]?\s*(.*)$")
DECISION = re.compile(r"^- (\d{4}-\d{2}-\d{2} \d{2}:\d{2})\s*[—–-]?\s*(.*)$")
DECISION_QUESTION = re.compile(r"^question\s+\**([A-Za-z0-9._-]+)", re.I)
DECISION_ASKED = re.compile(r"\(asked (\d{4}-\d{2}-\d{2} \d{2}:\d{2})\)")
DECISION_MARK = re.compile(r"\((as recommended|changed)\)[\s.]*$", re.I)
SIGNAL = re.compile(r"^- (\d{4}-\d{2}-\d{2} \d{2}:\d{2}) · ")


def phase_of(cell):
    """The phase that a Phase cell starts with, written with _ in place of a space; else other."""
    text = re.sub(r"\s+", " ", re.sub(r"[*`_]", "", str(cell))).strip().lower()
    for phase in PHASES:
        if text.startswith(phase):
            return phase.replace(" ", "_")
    return "other"


def board_time(text):
    """A time of a board, YYYY-MM-DD HH:MM, as local time in seconds since the epoch; None when it
    does not parse."""
    try:
        return time.mktime(time.strptime(text, "%Y-%m-%d %H:%M"))
    except (ValueError, OverflowError, TypeError):
        return None


def line_key(text):
    import hashlib
    return hashlib.sha256(text.encode("utf-8", "surrogatepass")).hexdigest()[:32]


def board_sections(lines):
    """Lines grouped by '## heading' and '## heading / ### heading', in lowercase, as status.py does."""
    out, current, sub = {}, "", ""
    for line in lines:
        if line.startswith("## "):
            current, sub = line[3:].strip().lower(), ""
        elif line.startswith("### "):
            sub = line[4:].strip().lower()
        else:
            out.setdefault(current, []).append(line)
            if sub:
                out.setdefault(current + " / " + sub, []).append(line)
    return out


def read_lines(path):
    """The lines of a file, or None when it is missing or cannot be read."""
    try:
        with open(path, encoding="utf-8", errors="replace") as handle:
            return handle.read().splitlines()
    except OSError:
        return None


def table_cells(line):
    return [cell.strip() for cell in line.strip().strip("|").split("|")]


def bare_text(text):
    return re.sub(r"[*`]", "", text).strip()


def read_item_rows(lines):
    """[(item, phase)] of the rows of the table under ## Items."""
    rows = []
    for line in board_sections(lines).get("items", []):
        if not line.startswith("|"):
            continue
        cells = table_cells(line)
        if len(cells) < 4 or cells[1].lower() == "item" or set("".join(cells)) <= set("-: "):
            continue
        item = bare_text(cells[1])
        if item:
            rows.append((item, phase_of(cells[3])))
    return rows


def read_questions(parts):
    """[(number, blocking, asked, item, text, line)] of the question lines."""
    out = []
    for blocking, key in ((True, "waiting on the operator / blocking"), (False, "waiting on the operator / non-blocking")):
        for line in parts.get(key, []):
            if not line.startswith("- **"):
                continue
            match = QUESTION.match(line)
            if not match:
                continue
            number = bare_text(match.group(1))
            if not number:
                continue
            out.append((number, blocking, match.group(2), bare_text(match.group(3) or ""), match.group(4).strip(), line))
    return out


def read_decisions(parts):
    """[(key, decided, number, asked, mark, text)] of the decision lines."""
    out = []
    for line in parts.get("decisions", []):
        match = DECISION.match(line)
        if not match:
            continue
        rest = match.group(2)
        named = DECISION_QUESTION.match(rest)
        asked = DECISION_ASKED.search(rest)
        mark = DECISION_MARK.search(rest)
        out.append((line_key(line), match.group(1), named.group(1) if named else None,
                    asked.group(1) if asked else None, mark.group(1).lower() if mark else None, rest.strip()))
    return out


def read_findings(lines):
    """[(id, severity, owner, state, what)] of the Findings table in the lines of a board."""
    out, inside, columns = [], False, None
    for line in lines:
        if line.startswith("#"):
            inside, columns = line.lstrip("#").strip().lower() == "findings", None
            continue
        if not inside or not line.startswith("|"):
            continue
        cells = table_cells(line)
        if set("".join(cells)) <= set("-: "):
            continue
        if columns is None:
            names = [re.sub(r"[*`_]", "", cell).strip().lower() for cell in cells]
            columns = dict((name, names.index(name) if name in names else None)
                           for name in ("finding", "severity", "what", "owner", "state"))
            if columns["finding"] is None:
                columns["finding"] = 0
            continue

        def cell(name):
            at = columns[name]
            return cells[at] if at is not None and at < len(cells) else ""
        raw_id = cell("finding")
        if not raw_id or raw_id.startswith("<"):
            continue
        state = re.match(r"[a-z]*", re.sub(r"[*`_]", "", cell("state")).strip().lower()).group(0)
        out.append((bare_text(raw_id), bare_text(cell("severity")).lower(), bare_text(cell("owner")), state, cell("what")))
    return out


def read_signals(lines):
    """[(key, time, who, fact, source)] of the signal lines under ## Signals."""
    out = []
    for line in board_sections(lines).get("signals", []):
        match = SIGNAL.match(line)
        if not match:
            continue
        fields = line[2:].split(" · ")
        if len(fields) < 4:
            continue
        out.append((line_key(line), match.group(1), fields[1].strip(), " · ".join(fields[2:-1]).strip(), fields[-1].strip()))
    return out


def board_files(item):
    """The paths of the board of an item, as status.py reads them, in sorted order."""
    folder = os.path.join(ROOT, "board")
    try:
        names = sorted(os.listdir(folder))
    except OSError:
        return []
    return [os.path.join(folder, name) for name in names
            if name.endswith(".md") and (name.startswith(item + "-") or name.startswith(item + "."))]
