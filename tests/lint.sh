#!/usr/bin/env bash
# lint.sh — the checks that need no factory: syntax, the links and the names used in the
# documents, the borrowed skills, the size of the roles.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"
cd "$SKILL" || exit 1
scratch

# The shell files of the tree under test, as the arguments of this script. install.sh is
# not part of the installed skill: an installed copy has none.
set --
for f in install.sh scripts/*.sh tests/*.sh; do
  if [ -f "$f" ]; then set -- "$@" "$f"; fi
done

bad=""
for f in "$@"; do
  if ! bash -n "$f" 2> /dev/null; then bad="$bad $f"; fi
done
expect_eq "bash -n on $# shell files" "$bad" ""

if command -v shellcheck > /dev/null 2>&1; then
  if shellcheck "$@" > "$SCRATCH/shellcheck.out" 2>&1; then pass "shellcheck on $# shell files"
  else fail "shellcheck" "$(cat "$SCRATCH/shellcheck.out")"; fi
else
  printf 'skip  shellcheck is not installed\n'
fi

# Python syntax, without writing bytecode: a __pycache__ in scripts/ would be copied by
# nobody and would clutter the skill's scripts/ folder.
py_files=()
for f in scripts/*.py; do
  if [ -f "$f" ]; then py_files+=("$f"); fi
done
if [ "${#py_files[@]}" -gt 0 ]; then
  if python3 - "${py_files[@]}" > "$SCRATCH/python.out" 2>&1 <<'PY'
import sys
bad = 0
for path in sys.argv[1:]:
    try:
        compile(open(path, encoding="utf-8").read(), path, "exec")
    except SyntaxError as error:
        bad += 1
        print("%s: %s" % (path, error))
print("%d files" % (len(sys.argv) - 1))
sys.exit(1 if bad else 0)
PY
  then pass "python syntax on $(tail -n 1 "$SCRATCH/python.out")"
  else fail "python syntax" "$(cat "$SCRATCH/python.out")"; fi
else
  pass "python syntax on 0 files"
fi

if [ -d scripts ]; then
  expect_eq "scripts/ holds only files" "$(find scripts -mindepth 1 -maxdepth 1 ! -type f | tr '\n' ' ')" ""
  expect_eq "every file of scripts/ is executable" "$(find scripts -maxdepth 1 -type f ! -perm -100 | tr '\n' ' ')" ""
else
  pass "scripts/ holds only files"
  pass "every file of scripts/ is executable"
fi
if [ -f install.sh ]; then
  expect_eq "install.sh is executable" "$(find install.sh -type f ! -perm -100)" ""
fi

# README.md is the page for the operator, and the other pages of the repository stand next
# to it. They are not part of the installed skill, and an older tree has none: each is
# checked when it is there.
if python3 - > "$SCRATCH/links.out" 2>&1 <<'PY'
import glob, os, re, sys
files = ["SKILL.md"] + sorted(glob.glob("references/*.md")) + sorted(glob.glob("assets/factory/**/*.md", recursive=True))
files += sorted(glob.glob("assets/product/**/*.md", recursive=True))
files += [page for page in ("README.md", "CHANGELOG.md", "CONTRIBUTING.md", "SECURITY.md") if os.path.isfile(page)]
bad, count = [], 0
for path in files:
    base = os.path.dirname(path)
    for match in re.finditer(r"\]\(([^)#\s]+)(#[^)]*)?\)", open(path, encoding="utf-8").read()):
        target = match.group(1)
        if re.match(r"^[a-z][a-z0-9+.-]*:", target):
            continue
        count += 1
        if not os.path.exists(os.path.join(base, target)):
            bad.append("%s -> %s" % (path, target))
for line in bad:
    print(line)
print("%d relative links" % count)
sys.exit(1 if bad else 0)
PY
then pass "the $(tail -n 1 "$SCRATCH/links.out") of the documents resolve"
else fail "relative links of the documents" "$(cat "$SCRATCH/links.out")"; fi

documents=(SKILL.md references assets)
for page in README.md CONTRIBUTING.md SECURITY.md; do
  if [ -f "$page" ]; then documents+=("$page"); fi
done
missing=""; names=0
while IFS= read -r name; do
  names=$((names + 1))
  if [ ! -f "scripts/${name#bin/}" ]; then missing="$missing $name"; fi
done < <(grep -rhoE 'bin/[a-z-]+\.(py|sh)' "${documents[@]}" | sort -u)
expect_eq "the $names bin/ names used in the documents exist in scripts/" "$missing" ""

# Build or locate the Go factory binary once for both the telemetry usage checks and the
# agent CLI kinds check below.
LINT_FACTORY=""
if [ -d cmd/factory ]; then
  if (GOFLAGS=-mod=readonly GOWORK=off CGO_ENABLED=0 GOOS="$(go env GOHOSTOS)" GOARCH="$(go env GOHOSTARCH)" \
    go build -trimpath -buildvcs=false -o "$SCRATCH/factory" ./cmd/factory) > "$SCRATCH/factory-build.out" 2>&1; then
    LINT_FACTORY="$SCRATCH/factory"
  fi
elif [ -x scripts/factory ]; then
  LINT_FACTORY=./scripts/factory
fi

# What the documents say about telemetry, held to the code. Block 1 ties the names, options,
# endpoints and scripts that the documents give to internal/telemetry/config.go, bin/factory
# telemetry --help, and scripts/. The python below prints one line per check, `ok<TAB>name`
# or `FAIL<TAB>name<TAB>detail...`, and after each criterion a closing line,
# `criterion holds (...)`, that is `ok` only when its check ran and held.
if [ -f internal/telemetry/config.go ] || [ -f scripts/telemetry.py ]; then
  python3 -B - "$LINT_FACTORY" > "$SCRATCH/otel.out" 2>&1 <<'PY'
import ast, glob, os, re, subprocess, sys
from urllib.parse import urlsplit

FEATURE = "otel-docs-and-integration-tests"
FACTORY_BIN = sys.argv[1] if len(sys.argv) > 1 else ""
LEGACY_TELEMETRY = "bin/" + "telemetry.py"
OUT = []
ANY_FAIL = False

def check(criterion, name, failures):
    global ANY_FAIL
    label = "%s (%s %s)" % (name, FEATURE, criterion)
    closing = "criterion holds (%s %s)" % (FEATURE, criterion)
    if failures:
        ANY_FAIL = True
        shown = [line.replace("\t", " ") for line in failures]
        OUT.append("FAIL\t" + label + "\t" + "\t".join(shown))
        OUT.append("FAIL\t" + closing + "\ta check of this criterion failed")
    else:
        OUT.append("ok\t" + label)
        OUT.append("ok\t" + closing)

def read(path):
    with open(path, encoding="utf-8", errors="replace") as handle:
        return handle.read()

def documents():
    found = ["SKILL.md"]
    for folder in ("references", "assets"):
        for top, _, names in os.walk(folder):
            for name in names:
                found.append(os.path.join(top, name))
    found += [page for page in ("README.md", "CHANGELOG.md", "CONTRIBUTING.md", "SECURITY.md") if os.path.isfile(page)]
    return sorted(found)

def section(text, title_words, level=2):
    """The text of the first heading of that level that holds every word, up to the next heading of
    that level or a higher one. A line inside a fenced block is not a heading."""
    lines, start, fence = text.split("\n"), None, False
    heading = re.compile(r"^(#{1,6}) ")
    for number, line in enumerate(lines):
        if line.startswith("```"):
            fence = not fence
        match = None if fence else heading.match(line)
        if start is None:
            if match and len(match.group(1)) == level and all(word.lower() in line.lower() for word in title_words):
                start = number
                fence = False
        elif match and len(match.group(1)) <= level:
            return "\n".join(lines[start:number])
    return None if start is None else "\n".join(lines[start:])

DOCS = documents()
TEXT = {path: read(path) for path in DOCS}

def settings_of_source():
    if os.path.isfile("internal/telemetry/config.go"):
        src = read("internal/telemetry/config.go")
        match = re.search(r"func ReadSettings\(.*?(?=\nfunc |\Z)", src, re.S)
        if match:
            seen, ordered = set(), []
            for name in re.findall(r'values\["((?:FACTORY_)?OTEL_[A-Z0-9_]+)"\]', match.group(0)):
                if name not in seen:
                    seen.add(name)
                    ordered.append(name)
            if ordered:
                return ordered, True
    for path in (["scripts/telemetry.py"] if os.path.isfile("scripts/telemetry.py") else []) + sorted(glob.glob("scripts/telemetry_*.py")):
        tree = ast.parse(read(path))
        for node in tree.body:
            if isinstance(node, ast.Assign) and any(isinstance(t, ast.Name) and t.id == "SETTINGS" for t in node.targets):
                return list(ast.literal_eval(node.value)), False
    return None, False

def telemetry_usage(factory_bin):
    if not factory_bin:
        return None
    run = subprocess.run([factory_bin, "telemetry", "--help"], stdout=subprocess.PIPE,
                         stderr=subprocess.STDOUT, universal_newlines=True)
    if run.returncode != 0:
        return None
    subcmds = sorted(set(re.findall(r"^\s+telemetry\s+([a-z][a-z0-9-]*)\b", run.stdout, re.M)))
    if not subcmds:
        return None
    by_sub = {}
    for sub in subcmds:
        sub_run = subprocess.run([factory_bin, "telemetry", sub, "--help"], stdout=subprocess.PIPE,
                                 stderr=subprocess.STDOUT, universal_newlines=True)
        if sub_run.returncode != 0:
            return None
        by_sub[sub] = set(re.findall(r"--[a-z][a-z-]*", sub_run.stdout)) | {"--help", "-h"}
    return by_sub

# ---- Block 1: what the documents name ----
SETTINGS, FROM_GO = settings_of_source()
SUBCMD_OPTIONS = telemetry_usage(FACTORY_BIN)
TOP_OPTIONS = {"--help", "-h"}
if FROM_GO:
    OUT.append("ok\ttelemetry settings are read from internal/telemetry/config.go (%s R4.AC1)" % FEATURE)
if SETTINGS is None:
    check("R4.AC1", "the documents name only settings of telemetry", ["internal/telemetry/config.go and scripts/telemetry*.py have no telemetry settings"])
    check("R4.AC2", "factory.env names every setting of telemetry", ["internal/telemetry/config.go and scripts/telemetry*.py have no telemetry settings"])
    check("R1.AC2", "factory.env holds each setting on a comment line", ["internal/telemetry/config.go and scripts/telemetry*.py have no telemetry settings"])
else:
    NAME = re.compile(r"(?<![A-Za-z0-9_])(?:FACTORY_)?OTEL_[A-Z0-9_]*[A-Z0-9](?![A-Za-z0-9_])")
    bad = []
    for path in DOCS:
        for match in NAME.finditer(TEXT[path]):
            if match.group(0) not in SETTINGS:
                bad.append("%s: %s" % (path, match.group(0)))
    check("R4.AC1", "the documents name only settings of telemetry", sorted(set(bad)))

    template = read("assets/factory/factory.env")
    check("R4.AC2", "factory.env names every setting of telemetry", [name for name in SETTINGS if name not in template])

    bad = []
    for number, line in enumerate(template.split("\n"), 1):
        if any(name in line for name in SETTINGS) and not line.lstrip().startswith("#"):
            bad.append("%d: %s" % (number, line))
    for name in SETTINGS:
        count = len(re.findall(r"^#[ \t]*%s=" % re.escape(name), template, re.M))
        if count != 1:
            bad.append("%s: %d lines of the form # NAME=value" % (name, count))
    check("R1.AC2", "factory.env holds each setting on a comment line", bad)

if SUBCMD_OPTIONS is None:
    check("R4.AC3", "the subcommands and options the documents give bin/factory telemetry are in its usage", ["bin/factory telemetry --help fails"])
else:
    bad = []
    for path in DOCS:
        for line in TEXT[path].split("\n"):
            for found in re.finditer(r"bin/factory telemetry(?![A-Za-z0-9_-])", line):
                rest = line[found.end():]
                cut = re.search(r"`|bin/|;|,|\.(?:\s|$)|\)", rest)
                rest = rest[:cut.start()] if cut else rest
                tokens = [tok.strip("[]") for tok in rest.split() if tok.strip("[]")]
                if not tokens:
                    continue
                first = tokens[0]
                if first.startswith("-"):
                    for option in re.findall(r"(?<![A-Za-z0-9_-])--?[A-Za-z][A-Za-z0-9-]*", " ".join(tokens)):
                        if option not in TOP_OPTIONS:
                            bad.append("%s: %s" % (path, option))
                elif first.startswith("<") and first.endswith(">"):
                    continue
                else:
                    if first not in SUBCMD_OPTIONS:
                        bad.append("%s: %s" % (path, first))
                    else:
                        allowed = SUBCMD_OPTIONS[first]
                        for option in re.findall(r"(?<![A-Za-z0-9_-])--?[A-Za-z][A-Za-z0-9-]*", " ".join(tokens[1:])):
                            if option not in allowed:
                                bad.append("%s: %s" % (path, option))
    check("R4.AC3", "the subcommands and options the documents give bin/factory telemetry are in its usage", sorted(set(bad)))

bad = []
for path in DOCS:
    for found in re.finditer(r"OTEL_EXPORTER_OTLP_ENDPOINT=", TEXT[path]):
        rest = TEXT[path][found.end():]
        if rest[:1] in ('"', "'"):
            value = rest[1:].split(rest[0], 1)[0].split("\n", 1)[0]
        elif rest[:1] == "<":
            value = rest.split(">", 1)[0] + ">" if ">" in rest.split("\n", 1)[0] else rest.split("\n", 1)[0]
        else:
            value = re.split(r"[\s`]", rest, maxsplit=1)[0].rstrip(".,;:)")
        value = value.strip()
        if value == "" or (value.startswith("<") and value.endswith(">")):
            continue
        try:
            host = urlsplit(value).hostname
        except ValueError:
            host = None
        if host not in ("127.0.0.1", "localhost", "::1"):
            bad.append("%s: %s" % (path, value))
check("R4.AC4", "the endpoints the documents give are loopback or a placeholder", sorted(set(bad)))

table = section(TEXT["SKILL.md"], ["Scripts"], 2) or ""
named = set(re.findall(r"^\|\s*`bin/([^`]+)`\s*\|", table, re.M))
script_names = sorted(os.listdir("scripts")) if os.path.isdir("scripts") else []
check("R4.AC5", "every script that is not factory-* is in the Scripts table of SKILL.md",
      [name for name in script_names
       if not name.startswith("factory-") and name not in named])

# ---- Block 2: what the documents say ----
def has(text, *words):
    return [word for word in words if word.lower() not in text.lower()]

def table(text, header):
    """The rows of the first table whose header row has these cells, as lists of cells."""
    rows, found = [], False
    for line in (text or "").split("\n"):
        cells = [cell.strip() for cell in line.strip().strip("|").split("|")]
        if not found:
            found = line.startswith("|") and cells == header
            continue
        if not line.startswith("|"):
            break
        if set("".join(cells)) <= set("-: "):
            continue
        rows.append(cells)
    return rows if found else None

def name_of(cell):
    match = re.match(r"^`([^`]+)`$", cell)
    return match.group(1) if match else None

def missing_text(failures, words, text):
    failures.extend("missing: %s" % word for word in has(text, *words))

PLAN = TEXT.get("assets/factory/PLAN.md", "")
INTERVIEW = TEXT.get("references/interview.md", "")
SKILL = TEXT["SKILL.md"]
RUNNING = section(TEXT.get("references/running.md", ""), ["telemetry"], 2)
README = section(TEXT["README.md"], ["telemetry"], 2) if "README.md" in TEXT else None
CLIS = TEXT.get("references/agent-clis.md", "")

bad = []
lines = [line for line in PLAN.split("\n") if "OTEL_EXPORTER_OTLP_ENDPOINT" in line and "FACTORY_OTEL_CAPTURE" in line and re.search(r"<[^<>]+>", line)]
if not lines:
    bad.append("assets/factory/PLAN.md: no line names OTEL_EXPORTER_OTLP_ENDPOINT and FACTORY_OTEL_CAPTURE with a placeholder")
check("R1.AC4", "the plan template has a line for the telemetry of the round", bad)

bad = []
reserved = section(PLAN, ["Decisions reserved to the operator"], 2) or ""
items = [line for line in reserved.split("\n") if line.startswith("- ")]
if not any(not has(item, "telemetry", "full", "collector", "machine") for item in items):
    bad.append("assets/factory/PLAN.md: no item under the reserved decisions names telemetry, full, a collector and the machine")
check("R1.AC5", "the plan template reserves a collector off the machine and full capture", bad)

bad = []
missing_text(bad, ["telemetry", "collector", "FACTORY_OTEL_CAPTURE"], section(INTERVIEW, ["Round D"], 3) or "")
check("R1.AC6", "the setup interview asks about telemetry", bad)

bad = []
rows = [line for line in section(SKILL, ["Scripts"], 2).split("\n") if line.startswith("| `bin/factory` |")] if section(SKILL, ["Scripts"], 2) else []
if not rows:
    bad.append("SKILL.md: no row of the Scripts table starts with bin/factory")
else:
    missing_text(bad, ["telemetry export", "telemetry daemon", "telemetry stop", "telemetry status", "telemetry sample"], rows[0])
check("R3.AC1", "the Scripts table of SKILL.md names the telemetry subcommands of bin/factory", bad)

bad = []
paragraphs = [p for p in re.split(r"\n\s*\n", SKILL) if "OTEL_EXPORTER_OTLP_ENDPOINT" in p]
if not any(not has(p, "operator") and "](references/running.md" in p for p in paragraphs):
    bad.append("SKILL.md: no paragraph names OTEL_EXPORTER_OTLP_ENDPOINT and the operator, with a link to references/running.md")
check("R3.AC2", "SKILL.md says that telemetry is off and the operator decides", bad)

bad = []
if "README.md" in TEXT:
    if README is None:
        bad.append("README.md: no heading names telemetry")
    else:
        missing_text(bad, ["OTEL_EXPORTER_OTLP_ENDPOINT", "FACTORY_OTEL_CAPTURE", "metadata", "full", "](references/running.md"], README)
    check("R3.AC3", "README.md has a section on telemetry", bad)

if RUNNING is None:
    for criterion, name in (("R3.AC4", "the settings table of the telemetry section has a filled row for each setting"),
                            ("R3.AC5", "the telemetry section says that a setting of the environment wins over factory.env"),
                            ("R3.AC6", "the telemetry section says how the Go telemetry commands and daemon are run"),
                            ("R3.AC7", "the telemetry section says what full adds, the redaction and the cut"),
                            ("R3.AC8", "the telemetry section says how traces are made"),
                            ("R3.AC9", "the catalog table of the telemetry section has a kind and a source for each name"),
                            ("R3.AC10", "the files table of the telemetry section names the Go state files")):
        check(criterion, name, ["references/running.md: no section names telemetry"])
else:
    bad = []
    rows = table(RUNNING, ["Setting", "Default", "What it changes"])
    if rows is None:
        bad.append("the telemetry section has no table with the header | Setting | Default | What it changes |")
    else:
        by_name = {name_of(row[0]): row for row in rows if len(row) == 3}
        for name in SETTINGS or []:
            if name not in by_name:
                bad.append("%s: no row" % name)
            elif not all(by_name[name]):
                bad.append("%s: an empty cell" % name)
    check("R3.AC4", "the settings table of the telemetry section has a filled row for each setting", bad)

    bad = []
    prose = " ".join(line for line in RUNNING.split("\n") if not line.startswith("|"))
    sentences = re.split(r"(?<=[.!?])\s+", prose)
    if not any(not has(sentence, "factory.env", "environment") for sentence in sentences):
        bad.append("no sentence of the telemetry section holds factory.env and environment")
    check("R3.AC5", "the telemetry section says that a setting of the environment wins over factory.env", bad)

    bad = []
    missing_text(bad, [
        "bin/factory agents up",
        "bin/factory telemetry daemon",
        "bin/factory telemetry export",
        "--final",
        "bin/factory telemetry sample",
        "bin/factory telemetry status",
        "bin/factory status",
        "bin/factory telemetry stop",
        "bin/factory close",
        "board/events.jsonl",
    ], RUNNING)
    if not re.search(r"`telemetry\.sdk\.language`[^.\n]*`go`", RUNNING):
        bad.append("missing: telemetry.sdk.language tied to `go`")
    check("R3.AC6", "the telemetry section says how the Go telemetry commands and daemon are run", bad)

    bad = []
    missing_text(bad, ["full", "[REDACTED]", "64 KB", "truncated"], RUNNING)
    check("R3.AC7", "the telemetry section says what full adds, the redaction and the cut", bad)

    bad = []
    missing_text(bad, ["factory.round.id", "trace of the round", "link"], RUNNING)
    check("R3.AC8", "the telemetry section says how traces are made", bad)

    bad = []
    rows = table(RUNNING, ["Name", "Kind", "Written by", "Trace"])
    if not rows:
        bad.append("the telemetry section has no catalog table with the header | Name | Kind | Written by | Trace |")
    else:
        seen = set()
        for row in rows:
            name = name_of(row[0]) if len(row) == 4 else None
            if name is None:
                bad.append("a row without one name in backticks: %s" % " | ".join(row))
                continue
            if name in seen:
                bad.append("%s: in two rows" % name)
            seen.add(name)
            if row[1] not in ("span", "log", "metric"):
                bad.append("%s: kind %r is not span, log or metric" % (name, row[1]))
            if not row[2]:
                bad.append("%s: Written by is empty" % name)
            elif LEGACY_TELEMETRY in row[2]:
                bad.append("%s: Written by still names legacy Python exporter" % name)
    check("R3.AC9", "the catalog table of the telemetry section has a kind and a source for each name", bad)

    bad = []
    rows = table(RUNNING, ["File", "What it is for"])
    by_name = {name_of(row[0]): row for row in rows or [] if len(row) == 2}
    for name in (
        "events.jsonl",
        "cursors.json",
        "lifecycle.json",
        "lifecycle.lock",
        "commits.txt",
        "last.json",
        "daemon.pid",
        "daemon.log",
        "daemon.lock",
        "export.lock",
        "sample.lock",
    ):
        if name not in by_name or not by_name[name][1]:
            bad.append("%s: no row, or an empty second cell" % name)
    for retired in ("phases.jsonl", "phases.lock"):
        if retired in by_name:
            bad.append("%s: retired file still in files table" % retired)
    check("R3.AC10", "the files table of the telemetry section names the Go state files", bad)

bad = []
missing_text(bad, ["bin/factory telemetry", "~/.pi/agent/sessions/"], section(CLIS, ["2. pi"], 2) or "")
check("R3.AC11", "the section of pi in agent-clis.md says where the sessions are read", bad)

bad = []
missing_text(bad, ["bin/factory telemetry", "~/.claude/projects/", "CLAUDE_CONFIG_DIR"], section(CLIS, ["3. Claude Code"], 2) or "")
check("R3.AC12", "the section of Claude Code in agent-clis.md says where the sessions are read", bad)

CHANGES = None
if "CHANGELOG.md" in TEXT:
    # The telemetry is described in an entry: under Unreleased before a release, under a
    # numbered one after it, also with later releases above. The first entry, in the order of
    # the file, that names OTEL_EXPORTER_OTLP_ENDPOINT and the exporter command is the one
    # that the checks below read.
    entries = [e for e in re.split(r"(?m)^(?=## \[)", TEXT["CHANGELOG.md"]) if e.startswith("## [")]
    CHANGES = next((e for e in entries
                    if "OTEL_EXPORTER_OTLP_ENDPOINT" in e and ("bin/factory telemetry" in e or LEGACY_TELEMETRY in e)), "")
    bad = []
    if not CHANGES:
        bad.append("no entry of CHANGELOG.md names OTEL_EXPORTER_OTLP_ENDPOINT and the telemetry command")
    check("R3.AC13", "CHANGELOG.md describes the telemetry under Unreleased or a numbered entry", bad)

# NFR5, the part of it that words show: the telemetry texts have no dash, no curly quote and none
# of the words that unslop names. The rest is for the reader of the review.
texts = {}
if RUNNING:
    texts["references/running.md"] = RUNNING
if README:
    texts["README.md"] = README
if CHANGES:
    texts["CHANGELOG.md"] = CHANGES
texts["SKILL.md"] = "\n".join(p for p in re.split(r"\n\s*\n", SKILL) if "OTEL_EXPORTER_OTLP_ENDPOINT" in p)
question = re.search(r"^\d+\. \*\*Telemetry\.\*\*.*$", INTERVIEW, re.M)
texts["references/interview.md"] = question.group(0) if question else ""
env = TEXT.get("assets/factory/factory.env", "")
texts["assets/factory/factory.env"] = env[env.index("# Telemetry:"):] if "# Telemetry:" in env else ""
bad = []
for path, text in sorted(texts.items()):
    if not text:
        bad.append("%s: no telemetry text found" % path)
    for char, label in (("\u2014", "an em dash"), ("\u2013", "an en dash"), ("\u2018", "a curly quote"),
                        ("\u2019", "a curly quote"), ("\u201c", "a curly quote"), ("\u201d", "a curly quote")):
        if char in text:
            bad.append("%s: %s" % (path, label))
    for word in ("additionally", "crucial", "delve", "enhance", "foster", "landscape", "pivotal", "showcase", "testament", "underscore", "vibrant"):
        if re.search(r"\b%s\b" % word, text, re.I):
            bad.append("%s: the word %s" % (path, word))
check("NFR5", "the telemetry texts have no dash, curly quote or word that unslop names", bad)

if not ANY_FAIL:
    OUT.append("ok\tall telemetry document and lint checks hold (%s R3.AC13)" % FEATURE)

print("\n".join(OUT))
PY
  while IFS= read -r line; do
    IFS=$'\t' read -r -a parts <<< "$line"
    case "${parts[0]:-}" in
      ok) pass "${parts[1]}" ;;
      FAIL) fail "${parts[1]}" "${parts[@]:2}" ;;
      *) fail "the documents and telemetry checks of lint.sh" "$line" ;;
    esac
  done < "$SCRATCH/otel.out"
fi

# A borrowed skill is used by its path, skills/<name>/SKILL.md: the documents must not send
# an agent to a file that is not there. A path under .agents/, .pi/ or .claude/ is the
# skill of a repository, not one of these.
if python3 - > "$SCRATCH/paths.out" 2>&1 <<'PY'
import glob, os, re, sys
files = ["SKILL.md"] + sorted(glob.glob("references/*.md")) + sorted(glob.glob("assets/factory/**/*.md", recursive=True))
names, bad = set(), set()
for path in files:
    for match in re.finditer(r"(\.[a-z]+/)?skills/([a-z][a-z0-9-]*)/SKILL\.md", open(path, encoding="utf-8").read()):
        if match.group(1):
            continue
        names.add(match.group(2))
        if not os.path.isfile("assets/factory/skills/%s/SKILL.md" % match.group(2)):
            bad.add("%s names skills/%s/SKILL.md" % (path, match.group(2)))
for line in sorted(bad):
    print(line)
print("%d borrowed skills named by path" % len(names))
sys.exit(1 if bad else 0)
PY
then pass "the $(tail -n 1 "$SCRATCH/paths.out") in the documents exist in assets/factory/skills/"
else fail "the borrowed skills named by path in the documents" "$(cat "$SCRATCH/paths.out")"; fi

# The row of each agent CLI is written in three places: the template of team.tsv shows
# it, references/agent-clis.md explains it, and bin/factory agents knows which option takes
# the role file. An agent started with the wrong one has no role, and nothing says so.
if [ -z "$LINT_FACTORY" ]; then
  if [ -f "$SCRATCH/factory-build.out" ]; then
    cp "$SCRATCH/factory-build.out" "$SCRATCH/kinds.out"
  else
    echo "no cmd/factory or scripts/factory to query agent CLI kinds" > "$SCRATCH/kinds.out"
  fi
fi
if [ -n "$LINT_FACTORY" ] && "$LINT_FACTORY" agents kinds --json > "$SCRATCH/kinds.json" 2> "$SCRATCH/kinds.out" &&
  python3 -B - "$SCRATCH/kinds.json" > "$SCRATCH/kinds.out" 2>&1 <<'PY'
import json, re, sys
kinds = json.load(open(sys.argv[1], encoding="utf-8"))
shown = dict(re.findall(r"^#   ([a-z]+) +(--.+)$", open("assets/factory/team.tsv", encoding="utf-8").read(), re.M))
blocks = set(re.findall(r"^```\n(--.+)\n```$", open("references/agent-clis.md", encoding="utf-8").read(), re.M))
bad = []
for kind in sorted(set(shown) | set(kinds)):
    if kind not in shown:
        bad.append("bin/factory agents knows %s, and assets/factory/team.tsv shows no row for it" % kind)
    elif kind not in kinds:
        bad.append("assets/factory/team.tsv shows a row for %s, and bin/factory agents does not know it" % kind)
    else:
        option = kinds[kind]["role_option"]
        if not shown[kind].endswith(" %s {role_file}" % option):
            bad.append("the row of %s in assets/factory/team.tsv does not give {role_file} to %s" % (kind, option))
        if shown[kind] not in blocks:
            bad.append("references/agent-clis.md does not show the row of %s as assets/factory/team.tsv has it" % kind)
for line in bad:
    print(line)
print("%d agent CLIs" % len(shown))
sys.exit(1 if bad else 0)
PY
then pass "the rows of the $(tail -n 1 "$SCRATCH/kinds.out") are the same in team.tsv, agent-clis.md and bin/factory agents"
else fail "the rows of the agent CLIs" "$(cat "$SCRATCH/kinds.out")"; fi

# The frontmatter of SKILL.md and of the borrowed skills. pi and the Agent Skills
# specification allow 1024 characters for a description. A borrowed skill is called by
# its path from a role, and must not rely on what only Cursor has.
if python3 - > "$SCRATCH/skills.out" 2>&1 <<'PY'
import glob, os, re, sys
LIMIT = 1024
ONLY_CURSOR = ["subagent_type", "AskQuestion", "/loop", ".cursor/", "disable-model-invocation: true", "poteto"]

def front(path):
    match = re.match(r"^---\n(.*?)\n---\n", open(path, encoding="utf-8").read(), re.S)
    if not match:
        return None
    fields, key = {}, None
    for line in match.group(1).split("\n"):
        pair = re.match(r"^([A-Za-z][\w-]*):\s*(.*)$", line)
        if pair:
            key, value = pair.group(1), pair.group(2).strip()
            if value in (">", ">-", "|", "|-"):
                value = ""
            elif len(value) >= 2 and value[0] == value[-1] and value[0] in "\"'":
                value = value[1:-1]
            fields[key] = value
        elif key and line[:1] in (" ", "\t"):
            fields[key] = (fields[key] + " " + line.strip()).strip()
    return fields

bad = []
root = front("SKILL.md") or {}
length = len(root.get("description", ""))
if not root.get("name") or not 0 < length <= LIMIT:
    bad.append("SKILL.md: needs a name, and a description of at most %d characters (it has %d)" % (LIMIT, length))

skills = sorted(glob.glob("assets/factory/skills/*/SKILL.md"))
for path in skills:
    folder = os.path.dirname(path)
    fields = front(path)
    if fields is None:
        bad.append("%s: no frontmatter" % path)
        continue
    if fields.get("name") != os.path.basename(folder):
        bad.append("%s: its name is %r, its folder %r" % (path, fields.get("name"), os.path.basename(folder)))
    if not 0 < len(fields.get("description", "")) <= LIMIT:
        bad.append("%s: needs a description of at most %d characters" % (path, LIMIT))
    for top, _, names in os.walk(folder):
        for name in names:
            file = os.path.join(top, name)
            with open(file, encoding="utf-8", errors="replace") as handle:
                for number, line in enumerate(handle, 1):
                    for word in ONLY_CURSOR:
                        if word in line:
                            bad.append("%s:%d: %r works only in Cursor" % (file, number, word))
for line in bad:
    print(line)
print("SKILL.md has a description of %d of %d characters; %d borrowed skills" % (length, LIMIT, len(skills)))
sys.exit(1 if bad else 0)
PY
then pass "$(tail -n 1 "$SCRATCH/skills.out"), all well formed"
else fail "the frontmatter of SKILL.md and the borrowed skills" "$(cat "$SCRATCH/skills.out")"; fi

# The version of the skill is written twice. The front matter of SKILL.md has it, and an
# installed copy keeps that. CHANGELOG.md has it as its first numbered entry: it is not part
# of the installed skill, and an older tree has none, so it is checked when it is there.
if [ -f CHANGELOG.md ]; then
  in_skill=$(sed -n 's/^  version: *"\([0-9][0-9.]*\(-rc\.[0-9][0-9]*\)\{0,1\}\)" *$/\1/p' SKILL.md | head -n 1)
  in_log=$(sed -n 's/^## \[\([0-9][0-9.]*\(-rc\.[0-9][0-9]*\)\{0,1\}\)\].*$/\1/p' CHANGELOG.md | head -n 1)
  if [ -n "$in_skill" ] && [ "$in_skill" = "$in_log" ]; then pass "SKILL.md and CHANGELOG.md give the same version, $in_skill"
  else fail "the version of SKILL.md and the first of CHANGELOG.md" "SKILL.md: ${in_skill:-none}" "CHANGELOG.md: ${in_log:-none}"; fi
fi

# README.md gives a prompt that a reader hands to their coding agent. The prompt sends the
# agent to sections of the page by their names, and to the address of the repository. A
# heading that is renamed, or an address that is not the one the install commands clone,
# fails here. A tree without that section has nothing to check.
if [ -f README.md ] && grep -q '^## For your coding agent$' README.md; then
  if python3 - > "$SCRATCH/prompt.out" 2>&1 <<'PY'
import re, sys
text = open("README.md", encoding="utf-8").read()
section = re.search(r"^## For your coding agent\n(.*?)(?=^## )", text, re.M | re.S)
block = re.search(r"^```text\n(.*?)^```$", section.group(1) if section else "", re.M | re.S)
bad, names, urls = [], [], []
if not block:
    bad.append("no ```text block under \"For your coding agent\"")
else:
    prompt = block.group(1)
    headings = set(re.findall(r"^#{2,3} (?:\d+\. )?(.+?)\s*$", text, re.M))
    names = sorted(set(re.findall(r'"([^"\n]+)"', prompt)))
    urls = sorted(set(url.rstrip(".") for url in re.findall(r"https://github\.com/[\w.-]+/[\w.-]+", prompt)))
    cloned = sorted(set(re.sub(r"\.git$", "", url) for url in re.findall(r"^git clone (https://github\.com/\S+)$", text, re.M)))
    for name in names:
        if name not in headings:
            bad.append("the prompt names the section %r, and README.md has no heading of that name" % name)
    for url in urls:
        if url not in cloned:
            bad.append("the prompt clones %s, and the commands of README.md clone %s" % (url, ", ".join(cloned) or "nothing"))
    if not names:
        bad.append("the prompt names no section of README.md")
    if not urls:
        bad.append("the prompt names no repository")
for line in bad:
    print(line)
print("%d sections and %d repository" % (len(names), len(urls)))
sys.exit(1 if bad else 0)
PY
  then pass "the prompt for a coding agent names $(tail -n 1 "$SCRATCH/prompt.out") that README.md has"
  else fail "the prompt for a coding agent in README.md" "$(cat "$SCRATCH/prompt.out")"; fi
fi

# The documents send an agent to sections of the factory's RETRO.md by their names. A heading
# of the template that is renamed has to be renamed where it is cited: an agent that looks
# for a section that is not there writes its lessons nowhere.
if python3 - > "$SCRATCH/retro.out" 2>&1 <<'PY'
import glob, os, re, sys
headings = set(re.findall(r"^## (.+?)\s*$", open("assets/factory/RETRO.md", encoding="utf-8").read(), re.M))
files = ["SKILL.md"] + sorted(glob.glob("references/*.md")) + sorted(glob.glob("assets/factory/**/*.md", recursive=True))
files += [page for page in ("README.md", "CONTRIBUTING.md") if os.path.isfile(page)]
cited, bad = set(), set()
for path in files:
    text = open(path, encoding="utf-8").read()
    names = re.findall(r'`RETRO\.md`(?: of the round)?, "([^"\n]+)"', text)
    names += re.findall(r'"([^"\n]+)" (?:of|in)(?: each| its| the)? `RETRO\.md`', text)
    for name in names:
        cited.add(name)
        if name not in headings:
            bad.add("%s cites the section %r of RETRO.md, and its template has no such heading" % (path, name))
for line in sorted(bad):
    print(line)
print("%d sections" % len(cited))
sys.exit(1 if bad else 0)
PY
then pass "the $(tail -n 1 "$SCRATCH/retro.out") of RETRO.md that the documents cite are headings of its template"
else fail "the sections of RETRO.md that the documents cite" "$(cat "$SCRATCH/retro.out")"; fi

# A rule that nothing holds is a rule that is skipped. references/lessons.md pairs every
# rule of SKILL.md, "What holds a factory together", with the script or the check that
# holds it, and what is left to text has a line of backlog or the reason why no check can
# hold it. A rule that is added or reworded fails here until its row says what holds it.
if python3 - > "$SCRATCH/rules.out" 2>&1 <<'PY'
import re, sys

def section(path, title):
    text = open(path, encoding="utf-8").read()
    match = re.search(r"^## [^\n]*" + re.escape(title) + r"[^\n]*\n(.*?)(?=^## |\Z)", text, re.M | re.S)
    return match.group(1) if match else None

bad = []
rules = re.findall(r"^(\d+)\. \*\*(.+?)\*\*", section("SKILL.md", "What holds a factory together") or "", re.M)
table = section("references/lessons.md", "The rules and what holds them")
if not rules:
    bad.append("SKILL.md: no numbered rules under \"What holds a factory together\"")
if table is None:
    bad.append("references/lessons.md: no section \"The rules and what holds them\"")
rows = {}
for line in (table or "").split("\n"):
    cells = [cell.strip() for cell in line.strip().strip("|").split("|")]
    match = re.match(r"^(\d+)\. (.+)$", cells[0])
    if line.startswith("|") and match:
        rows[match.group(1)] = [match.group(2)] + cells[1:]
for number, title in rules:
    title, row = title.rstrip(".,"), rows.pop(number, None)
    if row is None:
        bad.append("rule %s of SKILL.md has no row: %s" % (number, title))
    elif row[0] != title:
        bad.append("rule %s is %r in SKILL.md and %r in the table" % (number, title, row[0]))
    elif len(row) != 4 or not row[1] or not row[2]:
        bad.append("rule %s: the row needs four cells, and says what holds the rule and what is text only" % number)
    elif row[2].lower() != "nothing" and not row[3]:
        bad.append("rule %s: what is text only has no line of backlog, and no reason why no check can hold it" % number)
for number in sorted(rows):
    bad.append("the table has a row %s, and SKILL.md has no such rule" % number)
for line in bad:
    print(line)
print("%d rules of SKILL.md" % len(rules))
sys.exit(1 if bad else 0)
PY
then pass "each of the $(tail -n 1 "$SCRATCH/rules.out") has a row that says what holds it"
else fail "the rules of SKILL.md and what holds them" "$(cat "$SCRATCH/rules.out")"; fi

# The roles are system prompts: text that grows is text that is followed less. The limit
# of each role is its size before the borrowed skills were adopted, plus 20 lines.
limit_of() {
  case "$1" in
    orchestrator) echo 80 ;; reviewer) echo 68 ;; tester) echo 61 ;;
    implementer) echo 53 ;; spec) echo 53 ;; *) echo 0 ;;
  esac
}
sizes=""; over=""
for f in assets/factory/roles/*.md; do
  role=$(basename "$f" .md); lines=$(wc -l < "$f" | tr -d ' '); limit=$(limit_of "$role")
  sizes="$sizes $role $lines/$limit"
  if [ "$limit" -gt 0 ] && [ "$lines" -gt "$limit" ]; then over="$over $role"; fi
done
if [ -z "$over" ]; then pass "the roles are within their limit of lines:$sizes"
else fail "the roles are within their limit of lines" "over the limit:$over" "sizes:$sizes"; fi

# A role names its principles on one line, and the list by role in the page of the borrowed
# skills repeats the names. The line is all an agent has: an entry without a text or without
# a trigger sends it nowhere, and a text that names a skill the factory does not ship sends it
# to a skill that it cannot read. Every text keeps a row that says where it comes from.
if python3 - > "$SCRATCH/principles.out" 2>&1 <<'PY'
import glob, os, re, sys

WORKING = ["orchestrator", "spec", "implementer", "reviewer", "tester"]
SKILLS = "assets/factory/skills"
PAGE = SKILLS + "/README.md"
LIST = "## Principles by role"
NAME = re.compile(r"`([a-z][a-z0-9]*(?:-[a-z0-9]+)*)`")
NAMED_SKILL = re.compile(r"(?:\*\*([a-z][a-z0-9-]*)\*\*|`([a-z][a-z0-9-]*)`)\s+skill\b")

def read(path):
    with open(path, encoding="utf-8") as handle:
        return handle.read()

folders = sorted(name for name in os.listdir(SKILLS) if os.path.isdir(os.path.join(SKILLS, name)))
shipped = set(name for name in folders if os.path.isfile(os.path.join(SKILLS, name, "SKILL.md")))
bad, entries, count = [], {}, 0

roles = sorted(os.path.basename(path)[:-3] for path in glob.glob("assets/factory/roles/*.md"))
for role in sorted(set(roles) | set(WORKING)):
    path = "assets/factory/roles/%s.md" % role
    lines = [line for line in (read(path).split("\n") if os.path.isfile(path) else []) if line.startswith("**Principles.**")]
    if len(lines) != (1 if role in WORKING else 0):
        bad.append("%s: %d lines of principles" % (role, len(lines)))
    if role not in WORKING or len(lines) != 1:
        continue
    found = list(NAME.finditer(lines[0]))
    if not found:
        bad.append("%s: no principle" % role)
    entries[role] = []
    for index, match in enumerate(found):
        name = match.group(1)
        end = found[index + 1].start() if index + 1 < len(found) else len(lines[0])
        words = lines[0][match.end():end].strip(" ;.").split()
        entries[role].append(name)
        count += 1
        if name not in shipped:
            bad.append("%s: %s is not shipped in %s/" % (role, name, SKILLS))
        if len(words) < 4 or words[0] != "when":
            bad.append("%s: %s has no trigger" % (role, name))

page = read(PAGE)
origins, _, by_role = page.partition("\n" + LIST + "\n")
listed = {}
for line in by_role.split("\n## ")[0].split("\n"):
    cells = [cell.strip() for cell in line.strip().strip("|").split("|")]
    if line.startswith("|") and len(cells) == 2 and NAME.search(cells[1]):
        listed.setdefault(cells[0], []).extend(NAME.findall(cells[1]))
for role in sorted(set(entries) | set(listed)):
    for name in sorted(set(entries.get(role, [])) - set(listed.get(role, []))):
        bad.append("%s: %s is in the role, and not in the list of %s" % (role, name, PAGE))
    for name in sorted(set(listed.get(role, [])) - set(entries.get(role, []))):
        bad.append("%s: %s is in the list of %s, and not in the role" % (role, name, PAGE))

for name in folders:
    rows = [[cell.strip() for cell in line.strip().strip("|").split("|")]
            for line in origins.split("\n") if line.startswith("| `%s` |" % name)]
    if len(rows) != 1 or len(rows[0]) != 3 or not rows[0][1] or not rows[0][2]:
        bad.append("%s: no row of %s says where it comes from and what was changed" % (name, PAGE))
    for path in sorted(glob.glob(os.path.join(SKILLS, name, "**", "*.md"), recursive=True)):
        for match in NAMED_SKILL.finditer(read(path)):
            target = match.group(1) or match.group(2)
            if target not in shipped:
                bad.append("%s: names the skill %s, which is not shipped" % (name, target))

for line in bad:
    print(line)
print("%d entries of principles" % count)
sys.exit(1 if bad else 0)
PY
then pass "the principles of the roles are shipped, listed and attributed: $(tail -n 1 "$SCRATCH/principles.out")"
else fail "the principles of the roles" "$(cat "$SCRATCH/principles.out")"; fi

# Requirements with a risk are read before their approval, and a maintenance item with one
# before it is built. The list of the risks is in the plan alone, and the roles lead to it: a
# role that lost its way there, or a sentence of the rule before this one, sends an agent past
# the reviewer, and no command would notice.
if python3 - > "$SCRATCH/risks.out" 2>&1 <<'PY'
import glob, os, sys

PLAN = "assets/factory/PLAN.md"
ROLES = ["assets/factory/roles/%s.md" % role for role in ("spec", "orchestrator", "reviewer", "implementer")]
OLD = [
    "approved as soon as they are in review",
    "Open the review, and approve when the approval is yours",
    "The requirements need no reading",
    "straight to an implementer, then to the reviewer",
    "Implement and test directly, with no specification and no Walden step",
    "The requirements are approved when they are in review",
    "No specification: an implementer, then the reviewer",
    "It goes to an implementer, and then to the reviewer",
]

def read(path):
    with open(path, encoding="utf-8") as handle:
        return handle.read()

bad = []
before, heading, after = read(PLAN).partition("\n### Risks\n")
section, _, rest = after.partition("\n#")
entries = [line for line in section.split("\n") if line.startswith("- ")]
if not heading or not entries:
    bad.append("%s: no list of risks under \"Risks\"" % PLAN)
if '"Risks"' not in before + rest:
    bad.append("%s: no way to the list of risks" % PLAN)
for path in ROLES:
    if 'PLAN.md, "Risks"' not in read(path):
        bad.append("%s: no way to the list of risks" % path)
files = ["SKILL.md"] + sorted(glob.glob("references/*.md")) + sorted(glob.glob("assets/factory/**/*.md", recursive=True))
files += [page for page in ("README.md",) if os.path.isfile(page)]
for path in files:
    # A sentence that a line break splits is the same sentence.
    text = " ".join(read(path).split())
    bad.extend("%s: the old rule: %s" % (path, words) for words in OLD if words in text)
for line in bad:
    print(line)
print("%d risks" % len(entries))
sys.exit(1 if bad else 0)
PY
then pass "the roles and the plan lead to one list of $(tail -n 1 "$SCRATCH/risks.out")"
else fail "the way to the list of risks" "$(cat "$SCRATCH/risks.out")"; fi

# A kept worker refuses the round until a person releases it. The statements about that,
# and about a window, are each in the file whose reader needs them.
if python3 -I tests/kept-instructions.py . > "$SCRATCH/kept.out" 2>&1
then pass "the instructions for a kept worker and a window (herdr-observers R1.AC9 R1.AC17 R3.AC1 R3.AC2)"
else fail "the instructions for a kept worker and a window" "$(cat "$SCRATCH/kept.out")"; fi

# The rules on how an item is proven are one text, a procedure that the roles of the spec
# writer, the reviewer and the implementer name by its path, and the list of risks leads to
# its definition of a harness. A way that is lost leaves an agent to plan proofs without the
# rules, and no command would notice.
if python3 - > "$SCRATCH/proven.out" 2>&1 <<'PY'
import os, sys

PATH = "{{FACTORY}}/skills/verification-design/SKILL.md"
TEXT = "assets/factory/skills/verification-design/SKILL.md"
PLAN = "assets/factory/PLAN.md"
ROLES = ["assets/factory/roles/%s.md" % role for role in ("spec", "reviewer", "implementer")]

def read(path):
    with open(path, encoding="utf-8") as handle:
        return handle.read()

bad = []
for path in ROLES:
    if PATH not in read(path):
        bad.append("%s: no way to how an item is proven" % path)
# Only the part "Risks" counts: the path elsewhere in the plan leads nobody from the list.
section = read(PLAN).partition("\n### Risks\n")[2].partition("\n#")[0]
if '`%s`, "What a harness is"' % PATH not in section:
    bad.append("%s: no way from the list of risks to what a harness is" % PLAN)
if not os.path.isfile(TEXT) or "\n## What a harness is\n" not in read(TEXT):
    bad.append('%s: no part "What a harness is"' % TEXT)
for line in bad:
    print(line)
sys.exit(1 if bad else 0)
PY
then pass "the roles and the list of risks lead to how an item is proven"
else fail "the way to how an item is proven" "$(cat "$SCRATCH/proven.out")"; fi

finish
