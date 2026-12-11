#!/usr/bin/env python3
"""telemetry_commands.py — why a tool call failed, and the command of a tool call: its words, its dispatches, its kind.

A module of bin/telemetry.py: it is imported, never run.
"""
import os
import re
import shlex
import time
from telemetry_clean import PEM
from telemetry_core import REDACTED, ROOT, round_span_id, sha, trace_id
from telemetry_phases import ns_of, phase_line_at, read_transitions
from telemetry_session import MAX_CALL_SKILLS, MAX_RUNS, SHELL_TOOLS, _read_table, _tokens, read_items
from telemetry_state import state_path


# ---------------------------------------------------------------- why a tool call failed

ERROR_TAGS = re.compile(r"</?tool_use_error>")
LOCK_BUSY = re.compile(r"with-lock: \S.* is still held after \d+s")
PI_STATUS = ("Command exited with code ", "Command timed out after ", "Command aborted", "Command terminated")
PI_EXIT = re.compile(r"Command exited with code (-?\d+)")
CLAUDE_EXIT = re.compile(r"Exit code (-?\d+)")
STATUS_MESSAGE_CHARS = 256
PERMISSION = re.compile(r"Permission (for this (action|command|tool use) was denied|denied for \S+:"
                        r"|to use .* has been denied)|The user doesn't want to proceed with this tool use"
                        r"|The server-side auto mode classifier|Blocked: ")
# (error type, tools it applies to or None for all, the first line of a failed result) per CLI
FIRST_LINES = {
    "pi": (("edit_mismatch", ("edit",), re.compile(r"Could not find (the exact text|edits\[\d+\])|Found \d+ occurrences of")),
           ("aborted", None, re.compile(r"Operation aborted")),
           ("invalid_input", None, re.compile(r"Tool \S+ not found|Validation failed for tool"))),
    "claude": (("edit_mismatch", ("Edit", "MultiEdit"),
                re.compile(r"String to replace not found|Found \d+ matches of the string to replace")),
               ("permission_denied", None, PERMISSION),
               ("aborted", None, re.compile(r"\[Request interrupted by user")),
               ("invalid_input", None, re.compile(r"No such tool available|InputValidationError|Error: Tool '.*' not found"
                                                  r"|File content \(\d+ tokens\) exceeds maximum allowed tokens")))}
FIXED_MESSAGES = {"command_exit_nonzero": "command exited with code %s", "lock_busy": "command exited with code %s",
                  "command_timeout": "command timed out", "edit_mismatch": "edit text not found",
                  "permission_denied": "permission denied", "aborted": "aborted", "invalid_input": "invalid input",
                  "unknown": "tool error", "model_error": "model error",
                  "empty_model_response": "empty model response"}


def _lines(text):
    """The lines of a result that are not empty, without the tags Claude Code puts around errors."""
    stripped = (line.rstrip() for line in ERROR_TAGS.sub("", text).split("\n"))
    return [line for line in stripped if line]


def message_line(text, cleaner):
    """A line a tool or a provider wrote, as a status message: cleaned first and then cut, so a
    cut never leaves a part of a secret that the patterns no longer see."""
    return cleaner.clean(text)[0][:STATUS_MESSAGE_CHARS]


def tool_failure(kind, name, text, cleaner):
    """{"type", "code", "message"} of a failed tool call from the text of its result; the text
    itself is not kept. cleaner is None while the capture is not full: the message is fixed."""
    shell = name == SHELL_TOOLS[kind]
    lines = _lines(text)
    first = lines[0] if lines else ""
    status = None       # the index of the status line
    if shell and lines:
        if kind == "pi" and lines[-1].startswith(PI_STATUS):
            status = len(lines) - 1
        elif kind == "claude" and CLAUDE_EXIT.fullmatch(first):
            status = 0
    said = "" if status is None else lines[status]
    match = (PI_EXIT if kind == "pi" else CLAUDE_EXIT).fullmatch(said)
    code = int(match.group(1)) if match and len(match.group(1)) <= 18 else None
    timed_out = "Command timed out after"
    if shell and (said.startswith(timed_out) if kind == "pi"
                  else first.startswith(timed_out) or (status == 0 and lines[-1].startswith(timed_out))):
        error = "command_timeout"
    elif shell and code == 75 and any(LOCK_BUSY.match(line) for line in lines):
        error = "lock_busy"
    elif shell and code not in (None, 0):
        error = "command_exit_nonzero"
    elif said == "Command aborted":
        error = "aborted"
    else:
        error = next((error for error, tools, pattern in FIRST_LINES[kind]
                      if (tools is None or name in tools) and pattern.match(first)), "unknown")
    fixed = FIXED_MESSAGES[error]
    message = fixed % code if "%s" in fixed else fixed
    if cleaner is not None and lines:
        body = "\n".join(line for index, line in enumerate(lines) if index != status)
        # a private key spans lines, so it is taken out before one line is chosen
        body = _lines(PEM.sub(REDACTED, body))
        message = message_line(body[-1] if body else said, cleaner)
    return {"type": error, "code": code, "message": message}


def model_failure(stop, output, response_id, said, cleaner):
    """(error type, status message) of a call of the model that failed or gave nothing, else None.
    said is the errorMessage of the response; cleaner is None while the capture is not full."""
    if stop == "error":
        error = "model_error"
    elif stop == "aborted":
        error = "aborted"
    elif _tokens(output) == 0 and response_id is None:
        error = "empty_model_response"
    else:
        return None
    message = FIXED_MESSAGES[error]
    if cleaner is not None and isinstance(said, str):
        lines = _lines(PEM.sub(REDACTED, said))
        if lines:
            message = message_line(lines[0], cleaner)
    return error, message


class Context:
    """What an export cycle reads once for every session file."""

    def __init__(self, cfg):
        self.full = cfg.capture_full
        self.cleaner = cfg.cleaner
        self.round_id = cfg.round_id
        self.round_trace = trace_id(cfg.round_id, None)
        self.round_span = round_span_id(cfg.round_id)
        self.items = read_items()
        self.roles = _read_table(os.path.join(ROOT, "team.tsv"), True)
        self.panes = _read_table(os.path.join(ROOT, "state", "panes.tsv"), False)
        self.dispatches = []        # those of the tool_call records this cycle made
        self.read_phases()

    def read_phases(self):
        """The transition log and the time of this read, both taken under the shared phases.lock.
        A log that cannot be read is an empty one."""
        import fcntl
        lock = os.open(state_path("phases.lock"), os.O_RDWR | os.O_CREAT, 0o644)
        try:
            fcntl.flock(lock, fcntl.LOCK_SH)
            self.read_ns = ns_of(time.time())
            try:
                self.phases = read_transitions()
            except OSError:
                self.phases = {}
        finally:
            os.close(lock)

    def phase_at(self, item, start):
        """The phase of the item at the time, in nanoseconds, or None. The log is read again for a
        time after the last read: a sample may have added a line since."""
        if start > self.read_ns:
            self.read_phases()
        line = phase_line_at(self.phases, item, start)
        return line[2] if line else None


# ---- the command of a tool call: its words, its `herdr agent prompt` runs, its kind

HEREDOC = re.compile(r"""(?<!<)<<(?!<)(-?)[ \t]*(?:'([^']*)'|"([^"]*)"|\\?([^\s;&|<>()'"\\]+))""")
VARIABLE = re.compile(r"\$(?:\{([A-Za-z_][A-Za-z0-9_]*)\}|([A-Za-z_][A-Za-z0-9_]*))")
ASSIGNMENT = re.compile(r"([A-Za-z_][A-Za-z0-9_]*)=(.*)\Z", re.S)
PUNCTUATION = "();<>|&\n"


def _without_heredocs(command):
    """The command without the bodies of its here-documents and their closing lines."""
    kept, closing = [], []
    for line in command.split("\n"):
        if closing:
            dash, word = closing[0]
            if (line.lstrip("\t") if dash else line) == word:
                closing.pop(0)
            continue
        kept.append(line)
        for match in HEREDOC.finditer(line):
            word = next(group for group in match.groups()[1:] if group is not None)
            closing.append((match.group(1), word))
    return "\n".join(kept)


def _expand(word, table):
    """word with each $NAME and ${NAME} replaced from table; None when it cannot be."""
    unknown = []

    def value(match):
        name = match.group(1) or match.group(2)
        if name not in table:
            unknown.append(name)
            return ""
        return table[name]

    out = VARIABLE.sub(value, word)
    return None if unknown or "$" in out or "`" in out else out


def _shell_step(words, table):
    """Takes into table what a simple command changes: cd, or assignments."""
    if words[0] == "cd":
        target = _expand(words[1], table) if len(words) == 2 and words[1] != "-" else None
        if target and (os.path.isabs(target) or "PWD" in table):
            table["PWD"] = os.path.normpath(os.path.join(table.get("PWD", "/"), target))
        else:
            table.pop("PWD", None)
        return
    if words[0] == "export":
        words = words[1:]
    matches = [ASSIGNMENT.match(word) for word in words]
    if not all(matches):
        return
    for match in matches:
        text = _expand(match.group(2), table)
        if text is None:
            table.pop(match.group(1), None)
        else:
            table[match.group(1)] = text


# What a scan for comments steps over: an escaped character, a continued line, a quoted text;
# the group is a comment: a # that starts a word, to the end of its line.
SHELL_COMMENT = re.compile(r"""\\[^\n]\#*|\\\n|'[^']*'|"[^"\\]*(?:\\.[^"\\]*)*"|(?<![^\s;&|()<>])(\#[^\n]*)""", re.S)


def _without_comments(command):
    """The command without its comments, their line ends kept. shlex would take a # inside a
    word for a comment too, and would drop the line end with it."""
    return SHELL_COMMENT.sub(lambda match: "" if match.group(1) else match.group(0), command)


def command_tokens(command):
    """The words and punctuation of a shell command, without its here-documents; None when it is
    not a text or cannot be read as words."""
    if not isinstance(command, str):
        return None
    lexer = shlex.shlex(_without_comments(_without_heredocs(command)), posix=True, punctuation_chars=PUNCTUATION)
    lexer.commenters = ""
    lexer.whitespace = " \t\r"
    lexer.whitespace_split = True
    try:
        return list(lexer)
    except ValueError:
        return None


def _is_punctuation(token):
    return token != "" and all(c in PUNCTUATION for c in token)


def simple_commands(tokens):
    """The words of each simple command, without its redirections."""
    commands, words, target = [], [], False
    for token in tokens:
        if _is_punctuation(token):
            target = token[0] in "<>"
            if not target:
                commands.append(words)
                words = []
        elif target:
            target = False
        else:
            words.append(token)
    commands.append(words)
    return [words for words in commands if words]


KEYWORDS = ("!", "if", "then", "elif", "else", "while", "until", "do", "{")
INTERPRETERS = ("bash", "sh", "python", "python3")


def _program_name(word):
    return word.rsplit("/", 1)[-1]


def program(words):
    """The index of the program word of a simple command, or None when it has no program."""
    index, count = 0, len(words)

    def skip(test):
        nonlocal index
        while index < count and test(words[index]):
            index += 1

    while index < count:
        word = words[index]
        if word == "for":
            return None
        if word in KEYWORDS or word in ("command", "exec", "nohup") or ASSIGNMENT.match(word):
            index += 1
        elif word == "env":
            index += 1
            skip(lambda w: w.startswith("-") or ASSIGNMENT.match(w))
        elif word == "time":
            index += 1
            skip(lambda w: w == "-p")
        elif word == "timeout":
            index += 1
            skip(lambda w: w.startswith("-"))
            index += 1      # the duration
        else:
            break
    if index >= count:
        return None
    name = _program_name(words[index])
    if name not in INTERPRETERS:
        return index
    python = name.startswith("python")
    for at in range(index + 1, count):
        option = words[at]
        if not option.startswith("-"):
            return at       # the script
        if python and option == "-m":
            return at + 1 if at + 1 < count else index
        if option == "-c" if python else not option.startswith("--") and "c" in option:
            return index    # its code is a text, not a script
    return index


# The kinds of a command, the first one winning.
KINDS = ("wait", "lock", "poll", "proofs", "test", "walden", "herdr", "git")


def _simple_kind(words):
    at = program(words)
    if at is None:
        return None
    parts = words[at].split("/")
    name = parts[-1]
    follows = next((w for w in words[at + 1:] if not w.startswith("-")), None)
    if name in ("walden", "herdr", "git"):
        return name
    if name == "wait.py" or (name == "factory" and follows == "wait"):
        return "wait"
    if name == "with-lock.sh" or (name == "factory" and follows == "lock"):
        return "lock"
    if name == "sleep":
        return "poll"
    if name == "run-proofs.py":
        return "proofs"
    if (name.endswith(".test.sh") or name in ("pytest", "bats")
            or (name in ("run.sh", "lint.sh") and parts[-2:-1] == ["tests"])
            or (name in ("go", "cargo", "npm", "pnpm", "yarn", "make") and follows == "test")):
        return "test"
    return None


def command_kind(tokens):
    """The kind of a command from its tokens; "other" when it matches none, or has none."""
    found = set(_simple_kind(words) for words in simple_commands(tokens or []))
    return next((kind for kind in KINDS if kind in found), "other")


# A skill name is exported in metadata capture, so a text that is not a name is not one.
SKILL_NAME = re.compile(r"[A-Za-z0-9._:-]{1,128}")
SKILL_PROMPT = re.compile(r'<skill name="([^"]+)"')
SKILL_READERS = ("cat", "head", "sed", "less", "more", "nl")
READ_TOOLS = {"pi": ("read", "path"), "claude": ("Read", "file_path")}


def _skill_name(value):
    return value if isinstance(value, str) and SKILL_NAME.fullmatch(value) else None


def _skill_of_path(path):
    """The skill of a path that ends with skills/<name>/SKILL.md, else None."""
    parts = path.split("/") if isinstance(path, str) else []
    if len(parts) < 3 or parts[-1] != "SKILL.md" or parts[-3] != "skills":
        return None
    return _skill_name(parts[-2])


def call_skills(kind, name, arguments, tokens):
    """The skills a tool call loads, in order, each once: by the Skill tool, the read tool, or a
    shell command that reads a SKILL.md. tokens are those of the command of a shell tool call."""
    arguments = arguments if isinstance(arguments, dict) else {}
    read, key = READ_TOOLS[kind]
    found = []
    if kind == "claude" and name == "Skill":
        found = [_skill_name(arguments.get("skill"))]
    elif name == read:
        found = [_skill_of_path(arguments.get(key))]
    elif name == SHELL_TOOLS[kind]:
        for words in simple_commands(tokens or []):
            at = program(words)
            if at is not None and _program_name(words[at]) in SKILL_READERS:
                found.extend(_skill_of_path(word) for word in words[at + 1:])
    return _merged([], found, MAX_CALL_SKILLS)


def _merged(skills, more, most):
    """skills with those of more that it lacks, at most `most`."""
    for name in more:
        if name and name not in skills and len(skills) < most:
            skills.append(name)
    return skills


def dispatch_runs(tokens, pwd):
    """[[agent, hash of the text or None]] of the `herdr agent prompt` runs among the tokens of a
    command that ran in pwd, in their order, at most MAX_RUNS. Only the tokens and pwd are read."""
    commands, words = [], []
    for token in tokens or []:
        if _is_punctuation(token):
            commands.append(words)
            words = []
        else:
            words.append(token)
    commands.append(words)
    table = {"PWD": pwd} if pwd else {}
    runs = []
    for words in commands:
        if not words:
            continue
        for index in range(len(words) - 2):
            if ((words[index] == "herdr" or words[index].endswith("/herdr"))
                    and words[index + 1:index + 3] == ["agent", "prompt"]):
                given = [word for word in words[index + 3:] if not word.startswith("-")]
                agent = _expand(given[0], table) if given else None
                if agent:
                    text = _expand(given[1], table) if len(given) > 1 else None
                    runs.append([agent, None if text is None else sha(text.strip(), 16)])
        _shell_step(words, table)
    return runs[:MAX_RUNS]


def _queued_text(line):
    """The text of a Claude Code line that queues a prompt taken while the agent was working,
    or None when the line is not one."""
    attachment = line.get("attachment")
    if line.get("type") != "attachment" or not isinstance(attachment, dict):
        return None
    if attachment.get("type") != "queued_command" or attachment.get("commandMode") != "prompt":
        return None
    return attachment["prompt"] if isinstance(attachment.get("prompt"), str) else None
