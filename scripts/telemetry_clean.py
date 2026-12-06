#!/usr/bin/env python3
"""telemetry_clean.py — cleaning a text before it leaves the machine, and say(), the one line the script prints.

A module of bin/telemetry.py: it is imported, never run.
"""
import os
import re
import sys
from telemetry_core import MAX_TEXT, PLACEHOLDERS, REAL, REDACTED, ROOT


# ---------------------------------------------------------------- cleaning a text

_KEY_WORD = r"(?:password|passwd|secret|authorization|api_key|apikey|api-key|token(?![A-Za-z]))"
_KEY = r"[A-Za-z0-9_.\-]*" + _KEY_WORD + r"[A-Za-z0-9_.\-]*"
SECRET_NAME = re.compile("^" + _KEY + "$", re.I)
KEY_VALUE = re.compile(r"(?<![A-Za-z0-9])" + _KEY + r"[\"']?[ \t]*[=:][ \t]*", re.I)
UNQUOTED = re.compile(r"(?:(?:Basic|Bearer|Token|Digest)[ \t]+)?(?:\[REDACTED\]|[^\s,;&\"'}\)\]])+", re.I)
LONE_SURROGATE = re.compile("[\ud800-\udfff]")
PEM = re.compile(r"-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY-----.*?(?:-----END (?:[A-Z0-9]+ )*PRIVATE KEY-----|\Z)", re.S)
BEARER = re.compile(r"\b(Bearer[ \t]+)[A-Za-z0-9._~+/=\-]+", re.I)
TOKENS = (re.compile(r"gh[pousr]_[A-Za-z0-9]{20,}"),
          re.compile(r"github_pat_[A-Za-z0-9_]{20,}"),
          re.compile(r"sk-[A-Za-z0-9_\-]{16,}"))
PATH_CHARS = frozenset("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789._-")
# the folder of any user, as it is written and as the CLIs name the folder of a session
USER_FOLDER = re.compile(r"/(home|Users)/([^/\s\"'`<>:;,|()\[\]{}]+)")
DASH_USER_FOLDER = re.compile(r"(?<![A-Za-z0-9._])(--?)(home|Users)-([A-Za-z0-9._]+)")


def redact_key_values(text):
    """The value after a secret key becomes [REDACTED]; quotes around it stay."""
    out, pos = [], 0
    while True:
        match = KEY_VALUE.search(text, pos)
        if not match:
            break
        start = match.end()
        if start < len(text) and text[start] in "\"'":
            quote = text[start]
            end = text.find(quote, start + 1)
            if end < 0:
                end = len(text)
            if end > start + 1:
                out.append(text[pos:start + 1] + REDACTED)
                pos = end
            else:
                out.append(text[pos:end])
                pos = end
            continue
        value = UNQUOTED.match(text, start)
        if not value or value.group(0) == REDACTED:
            out.append(text[pos:match.end()])
            pos = match.end()
            continue
        out.append(text[pos:start] + REDACTED)
        pos = value.end()
    out.append(text[pos:])
    return "".join(out)


def at_path_start(replacement):
    """The replacement of a path, refused when the match continues a longer path: a / and a name
    just before it, as in /srv/home/x."""
    def replace(match):
        text, start = match.string, match.start()
        i = start
        while i and text[i - 1] in PATH_CHARS:
            i -= 1
        if 0 < i < start and text[i - 1] == "/":
            return match.group(0)
        return match.expand(replacement)
    return replace


def user_names():
    """The names of the user that runs the script, 3 characters or more, the longest first."""
    names = [os.environ.get("USER", ""), os.environ.get("LOGNAME", "")]
    try:
        import pwd
        names.append(pwd.getpwuid(os.getuid()).pw_name)
    except (ImportError, KeyError):
        pass
    found = {}
    for name in (n.strip() for n in names):
        if len(name) >= 3:
            found.setdefault(name.lower(), name)
    return sorted(found.values(), key=lambda n: (-len(n), n))


def user_word(match):
    """<user>, unless the word with the character before and after it is, exactly, a placeholder of
    the earlier steps: a user called factory, user or redacted leaves those as they are."""
    text, start, end = match.string, match.start(), match.end()
    if start and text[start - 1:end + 1] in PLACEHOLDERS:
        return match.group(0)
    return "<user>"


class Cleaner:
    """The steps of the design on a text: paths, secrets, user names (basic), then size (clean)."""

    def __init__(self, secret_values):
        self.secret_values = secret_values
        factory_paths, home_paths = set(), set()
        for path in (ROOT, REAL):
            if path and path != "/":
                factory_paths.add(path.rstrip("/") or path)
        home = os.environ.get("HOME", "")
        for path in (home, os.path.realpath(home) if home else ""):
            path = path.rstrip("/")
            if path:
                home_paths.add(path)
        factory_paths = sorted(factory_paths, key=lambda p: (-len(p), p))
        self.paths = [(self._path_re(p), at_path_start("<factory>")) for p in factory_paths]
        # The folder of a session: pi writes the path between -- and --, without its first /, with
        # each / as -; Claude Code writes each character but letters, digits and - as -.
        self.paths += [(re.compile(r"(?<=--)" + re.escape(p[1:].replace("/", "-")) + r"(?![A-Za-z0-9])"),
                        "<factory>") for p in factory_paths]
        self.paths += [(re.compile(r"(?<![A-Za-z0-9\-])" + re.escape(re.sub(r"[^A-Za-z0-9-]", "-", p))
                                   + r"(?![A-Za-z0-9])"), "<factory>") for p in factory_paths]
        self.paths += [(self._path_re(p), at_path_start("~"))
                       for p in sorted(home_paths, key=lambda p: (-len(p), p))]
        self.paths += [(USER_FOLDER, at_path_start(r"/\1/<user>")), (DASH_USER_FOLDER, r"\1\2-<user>")]
        names = user_names()
        self.users = (re.compile(r"(?<!\w)(?:%s)(?!\w)" % "|".join(map(re.escape, names)), re.I)
                      if names else None)

    @staticmethod
    def _path_re(path):
        return re.compile(re.escape(path) + r"(?![A-Za-z0-9._\-])")

    @staticmethod
    def is_secret_name(name):
        return SECRET_NAME.match(name) is not None

    def basic(self, text):
        text = LONE_SURROGATE.sub("\ufffd", text)
        for pattern, replacement in self.paths:
            text = pattern.sub(replacement, text)
        text = PEM.sub(REDACTED, text)
        text = redact_key_values(text)
        text = BEARER.sub(lambda m: m.group(1) + REDACTED, text)
        for pattern in TOKENS:
            text = pattern.sub(REDACTED, text)
        for value in self.secret_values:
            text = text.replace(value, REDACTED)
        # after the secrets: a <user> written inside a token or a header value would hide it from them
        if self.users:
            text = self.users.sub(user_word, text)
        return text

    def clean(self, text, limit=MAX_TEXT):
        """(text, cut, size): redacted first, then cut to limit bytes at a character boundary;
        size is the bytes of UTF-8 of the redacted text before the cut."""
        text = self.basic(text)
        raw = text.encode("utf-8")
        if len(raw) > limit:
            return raw[:limit].decode("utf-8", errors="ignore"), True, len(raw)
        return text, False, len(raw)


def say(message, stream=None):
    """One line, cleaned of paths and secrets."""
    stream = stream or sys.stdout
    stream.write(_basic_cleaner().basic(message) + "\n")
    stream.flush()


_CLEANER = []


def _basic_cleaner():
    if not _CLEANER:
        _CLEANER.append(Cleaner([]))
    return _CLEANER[0]
