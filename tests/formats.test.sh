#!/usr/bin/env bash
# shellcheck disable=SC2016  # the backticks in the patterns are those of the documents
# formats.test.sh — a format is a contract. What a role or a template tells an agent to
# write or to run is what the scripts and bin/factory read: each line and each command here
# is taken from the text of the factory, filled in, and given to what depends on it.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"
new_factory
cp "$F/board/STATUS.md" "$SCRATCH/STATUS.template"
if ! new_repo app feat-a; then fail "a worktree for the item"; finish; fi

status() { env -u HERDR_ENV "$F/bin/status.py" > "$SCRATCH/status.out" 2>&1; }
sha() { git -C "$WT" rev-parse --short HEAD; }
# phase <phase> [<feature cell>]: STATUS.md with the item A1 in that phase. Without a second
# argument the Feature cell is the name of the worktree, between backticks.
phase() {
  local cell=${2:-}
  if [ -z "$cell" ]; then cell='`feat-a`'; fi
  awk -v row="| 1 | A1 | $cell | $1 | t-implementer | |" '
    { print } /^\| --- / && !done { print row; done = 1 }' "$SCRATCH/STATUS.template" > "$F/board/STATUS.md"
}
# closing <words that start the line>: the closing line that the reviewer's role gives, as
# it is written there between backticks. The longest one wins: it has the optional part.
closing() {
  grep -o "\`$1[^\`]*\`" "$F/roles/reviewer.md" | tr -d '`' | awk '{ if (length($0) > length(best)) best = $0 } END { print best }'
}
# fill <template> <sha> <majors>: the line an agent writes from it.
fill() {
  printf '%s\n' "$1" | sed -e 's/ \[<repo>=<sha>\]//' -e 's/<item>/A1/' -e 's/<repo>/app/g' -e "s/<sha>/$2/g" \
    -e 's/<n> blocker/0 blocker/' -e "s/<n> major/$3 major/" -e 's/<n> minor/2 minor/'
}
board() { cp "$F/board/_ITEM.md" "$F/board/A1-feat-a.md"; }
say() { printf '%s\n' "$1" >> "$F/board/A1-feat-a.md"; }

# --- The reviewer's closing lines: roles/reviewer.md, bin/status.py, bin/metrics.py ------

REVIEW=$(closing "DONE <item> review @")
DELTA=$(closing "DONE <item> delta @")
expect_grep "the reviewer's role gives a closing line that names commits" '^DONE <item> review @ <repo>=<sha>.*<n> blocker, <n> major, <n> minor$' <(echo "$REVIEW")
expect_grep "the reviewer's role gives a closing line for a delta pass" '^DONE <item> delta @ <repo>=<sha>: clean$' <(echo "$DELTA")

board; phase ready
reviewed=$(sha)
say "$(fill "$REVIEW" "$reviewed" 0)"
status
expect_no_grep "status.py reads the commit of that closing line" '^  ! A1' "$SCRATCH/status.out"
echo "a fix" >> "$WT/README"; tgit -C "$WT" commit -q -a -m "a fix"
status
expect_grep "and says when the worktree moved past it" "^  ! A1: app is at $(sha), the last review saw $reviewed" "$SCRATCH/status.out"
say "$(fill "$DELTA" "$(sha)" 0)"
status
expect_no_grep "status.py reads the commit of the delta line" '^  ! A1' "$SCRATCH/status.out"

board; phase review
say "$(fill "$REVIEW" 1111111 1)"; say "$(fill "$REVIEW" 2222222 1)"; say "$(fill "$REVIEW" 3333333 1)"
status
expect_grep "status.py reads the findings of that closing line" '^  ! A1: the last 3 rounds each found' "$SCRATCH/status.out"
say "$(fill "$DELTA" 4444444 0)"
"$F/bin/metrics.py" > "$SCRATCH/metrics.out" 2>&1
expect_grep "metrics.py counts three rounds, one delta pass, three majors and six minors" \
  '^\| A1 \| feat-a \| .* \| 4 \| 0 \| 3 \| 1 \| 0 \| 3 \| 6 \|$' "$SCRATCH/metrics.out"

# --- The closing line of a critical reading: roles/reviewer.md, bin/approve.sh, bin/status.py, bin/metrics.py

ROUND0=$(closing "DONE <item> round 0 @")
expect_grep "the reviewer's role gives a closing line for a critical reading" '^DONE <item> round 0 @ <repo>=<sha>: <n> blocker, <n> major, <n> minor$' <(echo "$ROUND0")
# A design in review on its requirements, and a stand-in for walden that approves whatever
# it is asked.
mkdir -p "$WT/.walden/specs/feat-a" "$SCRATCH/standin"
printf '%s\n' "---" "status: approved" "---" "The requirements." > "$WT/.walden/specs/feat-a/requirements.md"
printf '%s\n' "---" "status: in-review" "---" "The design." > "$WT/.walden/specs/feat-a/design.md"
tgit -C "$WT" add .walden; tgit -C "$WT" commit -q -m "design in review"
printf '%s\n' '#!/bin/sh' 'exit 0' > "$SCRATCH/standin/walden"; chmod +x "$SCRATCH/standin/walden"
approve() { ( cd "$WT" && PATH="$SCRATCH/standin:$PATH" "$F/bin/approve.sh" feat-a design ) > "$SCRATCH/approve.out" 2>&1; }

board; phase "round 0"
say "$(fill "$ROUND0" "$(sha)" 1)"
approve
expect_eq "approve.sh reads the findings of that closing line, and refuses a major" "$?" "1"
say "$(fill "$ROUND0" "$(sha)" 0)"
approve
expect_eq "approve.sh reads its commit, and approves the text of that commit" "$?" "0"
board
say "$(fill "$ROUND0" 1111111 1)"; say "$(fill "$ROUND0" 2222222 1)"; say "$(fill "$ROUND0" 3333333 1)"
status
expect_grep "status.py counts the readings among the rounds" '^  ! A1: the last 3 rounds each found' "$SCRATCH/status.out"
"$F/bin/metrics.py" > "$SCRATCH/metrics.out" 2>&1
expect_grep "metrics.py counts three readings as three rounds, with three majors and six minors" \
  '^\| A1 \| feat-a \| .* \| 3 \| 0 \| 3 \| 0 \| 0 \| 3 \| 6 \|$' "$SCRATCH/metrics.out"

# --- The Findings table: board/_ITEM.md, roles/reviewer.md, bin/status.py ----------------

ROW=$(grep -E '^\| <round>\.<number> \|' "$F/board/_ITEM.md")
expect_grep "the item's board gives the row of a finding, with its owner and its state" \
  '^\| <round>\.<number> \| <[^|]*> \| <[^|]*> \| <the agent that acts> \| <open, closed @ sha, or left: why> \|$' <(echo "$ROW")
expect_grep "the reviewer's role sends every finding to that table" "the finding's row of the board's Findings table" "$F/roles/reviewer.md"
CLOSED=$(grep -o '`closed @ [^`]*`' "$F/roles/reviewer.md" | tr -d '`' | head -n 1)
expect_eq "and gives the state of a finding that was closed" "$CLOSED" "closed @ <sha>"
# row <owner> <state>: the row an agent writes from the template's.
row() {
  printf '%s\n' "$ROW" | sed -e 's/<round>\.<number>/1.2/' -e 's/<blocker, major, minor or nit>/minor/' -e 's/<one line>/a name that misleads/' \
    -e "s/<the agent that acts>/$1/" -e "s/<open, closed @ sha, or left: why>/$2/"
}
# put <row>: the row in the Findings table of the board, under the row of the template.
put() {
  awk -v row="$1" '{ print } /^\| <round>\.<number> \|/ { print row }' "$F/board/A1-feat-a.md" > "$SCRATCH/board.new"
  mv "$SCRATCH/board.new" "$F/board/A1-feat-a.md"
}

board; phase review
status
expect_no_grep "status.py does not take the row of the template for a finding" 'have no owner' "$SCRATCH/status.out"
put "$(row t-implementer open)"
status
expect_no_grep "status.py reads the owner of a finding" 'have no owner' "$SCRATCH/status.out"
board; put "$(row "" open)"
status
expect_grep "and says when the cell is empty" '^  ! A1: 1 finding\(s\) of its reviews have no owner \(1\.2\)' "$SCRATCH/status.out"
board; put "$(row "" "$(printf '%s\n' "$CLOSED" | sed 's/<sha>/abc1234/')")"
status
expect_no_grep "a finding closed as the role writes it needs no owner" 'have no owner' "$SCRATCH/status.out"

# --- The lines of STATUS.md: board/STATUS.md, bin/status.py, bin/metrics.py --------------

# given <words that start it>: a line that the template of STATUS.md gives between backticks.
given() { grep -o "\`$1[^\`]*\`" "$SCRATCH/STATUS.template" | tr -d '`' | head -n 1; }
DECISION=$(given '- YYYY-MM-DD HH:MM — question')
QUESTION=$(given '- \*\*<n>\*\* (YYYY-MM-DD HH:MM, <item>) — for <operator|assistant>: <the question>. Options')
DEFAULT=$(given '- \*\*<n>\*\* (YYYY-MM-DD HH:MM, <item>) — for <operator|assistant>: <the question>. Decided by default')
expect_grep "the template gives the line of a decision" 'question <n> \(asked YYYY-MM-DD HH:MM\): <the decision> \(as recommended\)$' <(echo "$DECISION")
expect_grep "the template gives the line of a question, with its risk and who waits" 'Risk: .* Waiting behind it: ' <(echo "$QUESTION")
expect_grep "the template gives the line of a choice taken by default" 'Decided by default: ' <(echo "$DEFAULT")
expect_grep "both put the audience field right after the bracket, never inside it" '^- \*\*<n>\*\* \(YYYY-MM-DD HH:MM, <item>\) — for <operator\|assistant>: <the question>' <(echo "$QUESTION"; echo "$DEFAULT")

# The answer came at 16:00 to a question asked at 10:00.
decision=$(printf '%s\n' "$DECISION" | sed -e 's/YYYY-MM-DD HH:MM/2026-11-20 16:00/' -e 's/YYYY-MM-DD HH:MM/2026-11-20 10:00/' -e 's/<n>/7/' -e 's/<the decision>/A/')
question=$(printf '%s\n' "$QUESTION" | sed -e 's/YYYY-MM-DD HH:MM/2026-11-20 17:00/' -e 's/<n>/8/' -e 's/<item>/A1/' -e 's/<operator|assistant>/operator/' -e 's/<the question>/Which contract?/')
default=$(printf '%s\n' "$DEFAULT" | sed -e 's/YYYY-MM-DD HH:MM/2026-11-20 17:10/' -e 's/<n>/9/' -e 's/<item>/A1/' -e 's/<operator|assistant>/assistant/' -e 's/<the question>/Which name?/')
# The names of the awk variables avoid "default", which gawk reserves.
awk -v decision="$decision" -v question="$question" -v chosen="$default" '
  /^## Waiting on the operator/ { print decision; print "" }
  { print }
  /^### Blocking/ { print ""; print question }
  /^### Non-blocking/ { print ""; print chosen }' "$SCRATCH/STATUS.template" > "$F/board/STATUS.md"
"$F/bin/metrics.py" > "$SCRATCH/metrics.out" 2>&1
expect_grep "metrics.py reads the mark of the decision" '^- Operator: 1 decisions recorded: 1 as recommended, 0 changed\.' "$SCRATCH/metrics.out"
expect_grep "metrics.py reads the question and the choice taken by default" 'Still open: 1 blocking, 1 non-blocking questions, 1 of them decided by default\.$' "$SCRATCH/metrics.out"
expect_grep "metrics.py reads the two times of the decision" '1 timed; the median came after 6\.0 hours' "$SCRATCH/metrics.out"
status
expect_grep "status.py counts them" '^== Waiting on the operator: 1 blocking, 1 non-blocking$' "$SCRATCH/status.out"
expect_grep "status.py prints the blocking question" '^  8 \(2026-11-20 17:00, A1\) — for operator: Which contract\?' "$SCRATCH/status.out"

# --- The Feature cell of the Items table: board/STATUS.md, bin/status.py, bin/approve.sh ---

# The cell is taken from the template as it is written there: the name, then a note. The
# template once gave the path of the worktrees where it meant their name, and an orchestrator
# wrote the path: bin/approve.sh refused three approvals.
CELL=$(given '<name> (Walden: ')
expect_eq "the template gives a Feature cell: the name of the worktrees, then a note" "$CELL" "<name> (Walden: <feature>, revision)"
cell=$(printf '%s\n' "$CELL" | sed -e 's/<name>/feat-a/' -e 's/<feature>/another-name/')
board; phase ready "$cell"
reviewed=$(sha)
say "$(fill "$REVIEW" "$reviewed" 0)"
echo "a second fix" >> "$WT/README"; tgit -C "$WT" commit -q -a -m "a second fix"
status
expect_grep "status.py finds the worktree of a row written that way" "^  ! A1: app is at $(sha), the last review saw $reviewed" "$SCRATCH/status.out"
expect_no_grep "and does not say that the cell names no worktree" 'no worktree wt/' "$SCRATCH/status.out"
phase "round 0" "$cell"
say "$(fill "$ROUND0" "$(sha)" 0)"
approve
expect_eq "and approve.sh finds its item" "$?" "0"

# --- The closing lines of PLAN.md and of the roles: bin/wait.py ---------------------------
# Who is working is asked to Herdr: a stand-in answers that the session has no agents.

fake_herdr
wait_py() { HERDR_ENV=1 PATH="$FAKE:$PATH" "$F/bin/wait.py" "$@" > "$SCRATCH/wait.out" 2>&1; }

rm -f "$F/board/A1-feat-a.md" "$F/state/wait-state.json"
wait_py 0
board
wait_py 1
expect_grep "a new board made from the template does not wake the orchestrator" 'waited 1s' "$SCRATCH/wait.out"

grep -h -o -E '`(DONE|BLOCKED|PAUSED) [^`]*`' "$F/PLAN.md" "$F"/roles/*.md | tr -d '`' | sort -u > "$SCRATCH/closings"
expect_grep "PLAN.md and the roles give a closing line for a hold" '^PAUSED <item> <phase>$' "$SCRATCH/closings"
unseen=""; count=0
while IFS= read -r line; do
  count=$((count + 1))
  say "$(printf '%s\n' "$line" | sed 's/<item>/A1/g')"
  wait_py 2
  if ! grep -q 'waited 0s' "$SCRATCH/wait.out"; then unseen="$unseen [$line]"; fi
done < "$SCRATCH/closings"
expect_eq "each of the $count closing lines of PLAN.md and the roles ends the wait of the orchestrator" "$unseen" ""

# --- The line of an event: board/STATUS.md -------------------------------------------------

in_herdr() { HERDR_ENV=1 PATH="$FAKE:$PATH" "$F/bin/status.py" > "$SCRATCH/status.out" 2>&1; }
EVENT=$(given '- YYYY-MM-DD HH:MM — <event>')
expect_eq "the template of STATUS.md gives the line of an event" "$EVENT" "- YYYY-MM-DD HH:MM — <event>"
# event <time> <what happened>: a log line in the form of the template, at the end of STATUS.md.
event() { printf '%s\n' "$EVENT" | sed -e "s/YYYY-MM-DD HH:MM/$1/" -e "s/<event>/$2/" >> "$F/board/STATUS.md"; }
phase review

# --- The data of bin/status.py --json: board/STATUS.md, bin/status.py ---------------------------
# A page shows the factory from this data, without reading the board a second time. What the
# data has is what the template of STATUS.md tells the orchestrator to write: the phases, the
# columns of the Items table, the line of a question and the line of an event.

data() { env -u HERDR_ENV "$F/bin/status.py" --json > "$SCRATCH/status.json" 2> /dev/null; }
json() { json_of "$SCRATCH/status.json" "$1"; }

PHASES=$(grep '^Phases: ' "$SCRATCH/STATUS.template")
expect_grep "the template gives the phases of an item" '^Phases: queued, .*, delivered\.$' <(echo "$PHASES")
unknown=""; count=0
while IFS= read -r word; do
  count=$((count + 1))
  phase "$word — a detail after it"
  data
  if [ "$(json 'd["items"][0]["step"]')" != "$word" ]; then unknown="$unknown [$word]"; fi
done < <(printf '%s\n' "$PHASES" | sed -e 's/^Phases: //' -e 's/\.$//' | tr ',' '\n' | sed 's/^ *//')
expect_eq "each of the $count phases of the template is the step of an item that is in it" "$unknown" ""
phase "waiting for something that is no phase"
data
expect_eq "a Phase cell that starts with none of them has no step" "$(json 'd["items"][0]["step"]')" ""

HEADER=$(grep -E '^\| # \| Item ' "$SCRATCH/STATUS.template")
expect_eq "the template gives the columns of the Items table" "$HEADER" "| # | Item | Feature | Phase | Holder | Waiting for |"
# shellcheck disable=SC2016  # the backticks are the table's
awk -v row='| 1 | A1 | `feat-a` | review | t-reviewer | the answer to question 8 |' '
  { print } /^\| --- / && !done { print row; done = 1 }' "$SCRATCH/STATUS.template" > "$F/board/STATUS.md"
data
expect_eq "status.py --json reads who holds an item, and what it waits for, from the last two" \
  "$(json '[d["items"][0]["holder"], d["items"][0]["waiting_for"]]')" '["t-reviewer", "the answer to question 8"]'

awk -v question="$question" -v chosen="$default" '
  { print }
  /^### Blocking/ { print ""; print question }
  /^### Non-blocking/ { print ""; print chosen }' "$SCRATCH/STATUS.template" > "$F/board/STATUS.md"
data
expect_eq "status.py --json reads the number, the time and the item of a question written as the template says" \
  "$(json '[d["waiting"]["blocking"][0][key] for key in ("number", "asked", "item")]')" '["8", "2026-11-20 17:00", "A1"]'
expect_eq "and its text is whole, with the field of the audience in it" "$(json 'd["waiting"]["blocking"][0]["text"][:29]')" "for operator: Which contract?"
expect_eq "with the audience that the template's field names, for a question and for a choice taken by default" \
  "$(json '[d["waiting"]["blocking"][0]["audience"], d["waiting"]["non_blocking"][0]["audience"]]')" '["operator", "assistant"]'
expect_eq "it reads those of a choice taken by default too" \
  "$(json '[d["waiting"]["non_blocking"][0][key] for key in ("number", "asked", "item")]')" '["9", "2026-11-20 17:10", "A1"]'
event "2026-11-21 10:00" "A1 ready"
data
expect_eq "status.py --json reads the time and the text of an event written as the template says" \
  "$(json 'd["events"][-1]')" '{"at": "2026-11-21 10:00", "text": "A1 ready"}'

# --- The lines that the telemetry reads: board/STATUS.md, board/_ITEM.md, RETRO.md, roles/orchestrator.md ---
# Each line is taken from the template or the role, filled in, and written where an agent writes it. A
# sample and one export give them to a mock collector (tests/mock-collector.py, on 127.0.0.1), and the
# checks read what it received. Telemetry is on only on the command lines below, and the identifiers
# of the traces are computed here from the formulas of otel-core-and-exporter.
OT=otel-docs-and-integration-tests
r5_open() { R5_P=$PASSED; R5_F=$FAILED; }
r5_close() {
  if [ "$PASSED" -gt "$R5_P" ] && [ "$FAILED" -eq "$R5_F" ]; then pass "criterion holds ($OT $1)"
  else fail "criterion holds ($OT $1)" "checks run: $((PASSED - R5_P)), failed: $((FAILED - R5_F))"; fi
}
mkdir -p "$SCRATCH/r5mock" "$SCRATCH/r5home"
python3 -B "$TESTS/mock-collector.py" "$SCRATCH/r5mock" > "$SCRATCH/r5mock.log" 2>&1 &
BG_PIDS="$BG_PIDS $!"
if ! wait_for "$SCRATCH/r5mock/port"; then fail "the mock collector of the telemetry section starts" "$(cat "$SCRATCH/r5mock.log")"; finish; fi
R5_PORT=$(cat "$SCRATCH/r5mock/port")
# tele <command...>: a command of the factory with telemetry on, for this section only.
tele() {
  env -u HERDR_ENV -u CLAUDE_CONFIG_DIR -u http_proxy -u https_proxy -u HTTP_PROXY -u HTTPS_PROXY -u ALL_PROXY -u all_proxy \
    no_proxy=127.0.0.1 NO_PROXY=127.0.0.1 HOME="$SCRATCH/r5home" TZ=UTC PYTHONDONTWRITEBYTECODE=1 \
    OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:$R5_PORT" "$@"
}

# STATUS.md: one item per phase of the template's list. A1 is in spec, with the Feature cell of the template.
PHASE_LIST=$(sed -n 's/^Phases: \(.*\)\.$/\1/p' "$SCRATCH/STATUS.template" | tr ',' '\n' | sed 's/^ *//')
CELL5=$(printf '%s\n' "$CELL" | sed -e 's/<name>/feat-a/' -e 's/<feature>/feat-a/')
n=0; : > "$SCRATCH/r5rows"
while IFS= read -r word; do
  if [ "$word" = spec ]; then printf '| 1 | A1 | %s | spec | t-spec | |\n' "$CELL5" >> "$SCRATCH/r5rows"
  else n=$((n + 1)); printf '| %s | P%s | `feat-p%s` | %s | t-implementer | |\n' "$((n + 1))" "$n" "$n" "$word" >> "$SCRATCH/r5rows"; fi
done <<< "$PHASE_LIST"
decision5=$(printf '%s\n' "$DECISION" | sed -e 's/YYYY-MM-DD HH:MM/2026-11-20 16:00/' -e 's/YYYY-MM-DD HH:MM/2026-11-20 10:00/' -e 's/<n>/7/' -e 's/<the decision>/A/')
question5=$(printf '%s\n' "$QUESTION" | sed -e 's/YYYY-MM-DD HH:MM/2026-11-20 17:00/' -e 's/<n>/8/' -e 's/<item>/A1/' -e 's/<operator|assistant>/operator/' -e 's/<the question>/Which contract?/')
default5=$(printf '%s\n' "$DEFAULT" | sed -e 's/YYYY-MM-DD HH:MM/2026-11-20 17:10/' -e 's/<n>/9/' -e 's/<item>/A1/' -e 's/<operator|assistant>/assistant/' -e 's/<the question>/Which name?/')
awk -v rowsfile="$SCRATCH/r5rows" -v decision="$decision5" -v question="$question5" -v chosen="$default5" '
  /^## Waiting on the operator/ { print decision; print "" }
  { print }
  /^\| --- / && !done { while ((getline line < rowsfile) > 0) print line; done = 1 }
  /^### Blocking/ { print ""; print question }
  /^### Non-blocking/ { print ""; print chosen }' "$SCRATCH/STATUS.template" > "$F/board/STATUS.md"
# The board of A1, with the finding row of the template filled in.
board; put "$(row t-implementer open)"
# RETRO.md: the signal line that the template gives under Signals.
SIGNAL=$(grep -o '`- YYYY-MM-DD HH:MM · who[^`]*`' "$F/RETRO.md" | tr -d '`' | head -n 1)
signal=$(printf '%s\n' "$SIGNAL" | sed -e 's/YYYY-MM-DD HH:MM/2026-11-20 18:00/' -e 's/who/t-spec/' -e 's/fact/the spec agent was told/' -e 's|source|board/A1|')
awk -v line="$signal" '{ print } /^## Signals/ { print ""; print line }' "$F/RETRO.md" > "$SCRATCH/RETRO.new" && mv "$SCRATCH/RETRO.new" "$F/RETRO.md"
# The pi session: the spec prompt of the orchestrator's role, filled in, and a response to it.
SPEC_PROMPT=$(sed -n 's/^.*herdr agent prompt t-spec "\([^"]*\)".*$/\1/p' "$F/roles/orchestrator.md" | head -n 1)
PI_DIR5="$SCRATCH/r5home/.pi/agent/sessions/--$(printf '%s' "${F#/}" | tr / -)--"
mkdir -p "$PI_DIR5"
SPEC_PROMPT=$(printf '%s\n' "$SPEC_PROMPT" | sed -e 's/<id>/A1/g' -e 's/<feature>/feat-a/g') python3 -B - "$PI_DIR5/fmt.jsonl" <<'PY'
import json, os, sys, time
ms = int(time.time() * 1000) - 120000
iso = lambda offset: time.strftime("%Y-%m-%dT%H:%M:%S.000Z", time.gmtime(ms / 1000 + offset))
lines = [
    {"type": "session", "id": "fmt-1", "timestamp": iso(0), "cwd": "/x"},
    {"type": "message", "id": "pu-1", "timestamp": iso(1), "message": {"role": "user", "content": [{"type": "text", "text": os.environ["SPEC_PROMPT"]}], "timestamp": ms + 1000}},
    {"type": "message", "id": "pa-1", "timestamp": iso(3), "message": {"role": "assistant", "content": [{"type": "text", "text": "reading the board"}], "timestamp": ms + 3000,
        "model": "m-one", "provider": "p-one", "durationMs": 2000, "usage": {"input": 1, "output": 2, "cacheRead": 0, "cacheWrite": 0}}},
    {"type": "message", "id": "pu-2", "timestamp": iso(5), "message": {"role": "user", "content": [{"type": "text", "text": "thanks"}], "timestamp": ms + 5000}},
]
with open(sys.argv[1], "w", encoding="utf-8") as handle:
    for line in lines:
        handle.write(json.dumps(line) + "\n")
PY
# A call of the lock in the worktree of A1, then one sample and one export.
( cd "$WT" && tele "$F/bin/with-lock.sh" fmt -- true ) > "$SCRATCH/r5-lock.out" 2>&1
expect_eq "bin/with-lock.sh runs in the worktree ($OT R5.AC8)" "$?" "0"
tele "$F/bin/telemetry.py" --sample > "$SCRATCH/r5-sample.out" 2>&1
expect_eq "bin/telemetry.py --sample runs on the boards of the templates ($OT R5.AC2)" "$?" "0"
tele "$F/bin/telemetry.py" --once > "$SCRATCH/r5-once.out" 2>&1
expect_eq "bin/telemetry.py --once sends them ($OT R5.AC2)" "$?" "0"

# q5 <python code>: runs the code over the requests of the mock, with the expected trace of an item.
R5PRE='
import hashlib, json, os, sys
D = sys.argv[1]
R = [json.loads(l) for l in open(os.path.join(D, "requests.jsonl"), encoding="utf-8")]
def reqs(path): return [r for r in R if r["method"] == "POST" and r["path"].endswith(path)]
def walk(path, top, scope, inner):
    return [i for r in reqs(path) for x in (r["body"] or {}).get(top, []) for s in x.get(scope, []) for i in s.get(inner, [])]
spans = walk("/v1/traces", "resourceSpans", "scopeSpans", "spans")
logs = walk("/v1/logs", "resourceLogs", "scopeLogs", "logRecords")
metrics = walk("/v1/metrics", "resourceMetrics", "scopeMetrics", "metrics")
def A(x): return {a["key"]: next(iter(a["value"].values())) for a in x.get("attributes", [])}
def sha(text, n): return hashlib.sha256(text.encode()).hexdigest()[:n]
RID = sha("walden-agentic-factory/round\0" + os.environ["FREAL"] + "\0" + os.environ["RNAME"], 16)
def tid(item=None): return sha("trace\0" + RID + ("\0" + item if item else ""), 32)
def event(name): return [l for l in logs if A(l).get("event.name") == name]
def points(name): return [p for m in metrics if m["name"] == name for v in m.values() if isinstance(v, dict) for p in v.get("dataPoints", [])]
'
RNAME5=$(sed -n 's/^ROUND="\(.*\)"$/\1/p' "$F/factory.env")
q5() { FREAL="$F" RNAME="$RNAME5" python3 -B -c "$R5PRE
$1" "$SCRATCH/r5mock" 2>&1; }

r5_open
expect_eq "the response to the spec prompt of the role is in the trace of A1, found by its prompt ($OT R5.AC1)" \
  "$(q5 'print(sorted((s["traceId"] == tid("A1"), A(s).get("factory.item.source")) for s in spans if s["name"] == "agent.turn"))')" "[(True, 'prompt')]"
r5_close R5.AC1

r5_open
expect_eq "the question line of the template gives one operator.question log, number 8, in the trace of A1 ($OT R5.AC2)" \
  "$(q5 'print([(A(l).get("operator.question.number"), l["traceId"] == tid("A1")) for l in event("operator.question") if str(A(l).get("operator.question.number")) == "8"])')" "[('8', True)]"
r5_close R5.AC2

r5_open
expect_eq "the line of a choice taken by default gives by_default true ($OT R5.AC3)" \
  "$(q5 'print([A(l).get("operator.question.by_default") for l in event("operator.question") if str(A(l).get("operator.question.number")) == "9"])')" "[True]"
r5_close R5.AC3

r5_open
expect_eq "the decision line of the template gives 21600 seconds and as recommended ($OT R5.AC4)" \
  "$(q5 'print([(int(A(l).get("wait_seconds", -1)), A(l).get("operator.decision.outcome")) for l in event("operator.decision")])')" "[(21600, 'as recommended')]"
r5_close R5.AC4

r5_open
expect_eq "the finding row of the board gives one review.finding.opened log with its four values ($OT R5.AC5)" \
  "$(q5 'print([tuple(A(l).get("review.finding." + k) for k in ("id", "severity", "owner", "state")) for l in event("review.finding.opened")])')" "[('1.2', 'minor', 't-implementer', 'open')]"
r5_close R5.AC5

r5_open
expect_eq "the signal line of the template gives one retro.signal log with its who and its source ($OT R5.AC6)" \
  "$(q5 'print([(A(l).get("retro.who"), A(l).get("retro.source")) for l in event("retro.signal")])')" "[('t-spec', 'board/A1')]"
r5_close R5.AC6

r5_open
expect_eq "each phase of the template's list is the phase of a factory.items point ($OT R5.AC7)" \
  "$(q5 'print(sorted(set(A(p).get("factory.item.phase") for p in points("factory.items"))))')" \
  "$(printf '%s\n' "$PHASE_LIST" | tr ' ' '_' | sort | python3 -B -c 'import sys; print(sorted(l.strip() for l in sys.stdin))')"
r5_close R5.AC7

r5_open
expect_eq "the lock.run span of a call in wt/app/feat-a is in the trace of A1 ($OT R5.AC8)" \
  "$(q5 'print([s["traceId"] == tid("A1") for s in spans if s["name"] == "lock.run"])')" "[True]"
r5_close R5.AC8

# --- The row of the Repositories table: PLAN.md, bin/close.py -------------------------------
# bin/close.py takes the paths of the operator's checkouts out of what the product keeps of
# a round. When the worktrees of a repository are gone, the plan is what still names its
# checkout: the row is taken from the template as it is written there, and filled.

REPO=$(grep -E '^\| <short name> \|' "$F/PLAN.md")
expect_grep "the plan gives the row of a repository: its name, then the path of the operator's checkout between backticks" \
  '^\| <short name> \| `<absolute path>` \| ' <(echo "$REPO")
row=$(printf '%s\n' "$REPO" | sed -e 's/<short name>/docs/' -e "s|<absolute path>|$SCRATCH/elsewhere/docs|")
awk -v row="$row" '{ print } /^\| <short name> \|/ { print row }' "$F/PLAN.md" > "$SCRATCH/PLAN.new" && cp "$SCRATCH/PLAN.new" "$F/PLAN.md"
echo "- 2026-11-21 10:00 · t-orchestrator · the guide is at $SCRATCH/elsewhere/docs/guide.md · board/STATUS.md" >> "$F/RETRO.md"
"$SKILL/scripts/factory-init.sh" --new-product "$SCRATCH/product" > /dev/null 2>&1
env -u HERDR_ENV "$F/bin/close.py" --product "$SCRATCH/product" > "$SCRATCH/close.out" 2>&1
expect_grep "close.py reads the checkout of a row written that way, and takes its path out of what the product keeps" \
  'the guide is at <the checkout of docs>/guide\.md' "$SCRATCH/product/rounds/test-round/RETRO.md"


# --- The commands that the documents name: PLAN.md, the roles, the references, bin/factory --
# Since the boards are written by bin/factory, what a document tells an agent to write is a
# command. Each one that a document names between backticks is a command of the binary, and
# each option it is given there is an option of that command.

grep -h -o -E '`([^` ]*/)?bin/factory [^`]*`' "$F/PLAN.md" "$F/RETRO.md" "$F"/roles/*.md "$F"/board/*.md "$F"/skills/*/SKILL.md \
  "$SKILL/SKILL.md" "$SKILL/README.md" "$SKILL"/references/*.md | tr -d '`' | sed 's|^[^ ]*bin/factory ||' | sort -u > "$SCRATCH/named"
unknown=""; count=0
while IFS= read -r line; do
  count=$((count + 1))
  read -r -a words <<< "$line"
  case ${words[0]} in
    item | review | finding | merge | log) command="${words[0]} ${words[1]:-}" ;;
    '<'*) continue ;;
    *) command=${words[0]} ;;
  esac
  # For a command it does not have, the binary prints the list of its commands and exits 0:
  # the usage line is what tells.
  # shellcheck disable=SC2086  # the command is one word or two
  "$F/bin/factory" $command --help > "$SCRATCH/usage" 2>&1
  if ! head -n 1 "$SCRATCH/usage" | grep -q -E "^usage: factory $command( |\$)" || grep -q '^commands:$' "$SCRATCH/usage"; then
    unknown="$unknown [$command]"; continue
  fi
  while IFS= read -r option; do
    if [ -n "$option" ] && ! grep -q -E -- "(^|[ (\[])$option([] )]|$)" "$SCRATCH/usage"; then unknown="$unknown [$command $option]"; fi
  done < <(printf '%s\n' "$line" | grep -o -E -- '(^| )\(?--[a-z-]+' | grep -o -E -- '--[a-z-]+')
done < "$SCRATCH/named"
expect_eq "each of the $count commands that the documents name is one that bin/factory has, with its options" "$unknown" ""
# A board is written by the command alone: no skill of the factory sends an agent to write there.
grep -n -E '(End|end|stop) with `(DONE|BLOCKED|PAUSED) |([Ww]rite|[Rr]ecord|[Kk]eep|name it)[^.:]* in the (item.s )?board|(Write|go) in the item.s board' \
  "$F"/skills/*/SKILL.md > "$SCRATCH/by-hand"
expect_eq "no skill tells an agent to write on a board by hand" "$(cat "$SCRATCH/by-hand")" ""
# Whoever approves the requirements, their step is closed before the design is a step.
expect_grep "the spec agent closes the requirements whoever approves them" \
  '^4\. \*\*Requirements\.\*\*.* Whoever approves, commit, close `requirements` and end your turn' "$F/roles/spec.md"

# --- A round, run with what the roles give: roles, bin/factory, bin/status.py, bin/approve.sh ---
# The commands and the two JSON files are taken from the roles, filled in, and run in a
# factory of their own, each from the pane of its agent. What the scripts of the factory read
# is then what the binary wrote.

F="$SCRATCH/commands"
if ! "$SKILL/scripts/factory-init.sh" "$F" --name "a walk" --prefix t > "$SCRATCH/init2.out" 2>&1; then
  fail "a second factory for the walk" "$(cat "$SCRATCH/init2.out")"; finish
fi
if ! new_repo lib feat-b || ! "$F/bin/worktree.sh" integration lib "$SCRATCH/checkout-lib" > /dev/null 2>&1; then
  fail "the worktrees of the walk"; finish
fi
awk -F '\t' -v OFS='\t' '{ print } $1 == "t-implementer" { $1 = "t-tester"; $2 = "tester"; print }' "$F/team.tsv" > "$SCRATCH/team.new"
cp "$SCRATCH/team.new" "$F/team.tsv"
mkdir -p "$F/state"
printf '%s\t%s\n' t-orchestrator p1 t-spec p2 t-implementer p3 t-reviewer p4 t-tester p5 > "$F/state/panes.tsv"
cat > "$FAKE/herdr" <<'SH'
#!/bin/sh
if [ "$1 $2" = "agent list" ]; then echo '{"result": {"agents": []}}'; fi
exit 0
SH
chmod +x "$FAKE/herdr"
# as <pane> <command...>: bin/factory in the pane of an agent. The assistant has none.
as() {
  local pane=$1; shift
  if [ "$pane" = assistant ]; then env -u HERDR_PANE_ID HERDR_ENV=1 PATH="$FAKE:$PATH" "$F/bin/factory" "$@"
  else HERDR_ENV=1 HERDR_PANE_ID="$pane" PATH="$FAKE:$PATH" "$F/bin/factory" "$@"; fi > "$SCRATCH/cmd.out" 2>&1
}
# named <role file> <words that start the command>: the command that a role gives, without
# the path of the binary.
named() {
  grep -o -E "\`([^\` ]*/)?bin/factory $2[^\`]*\`" "$F/roles/$1.md" | head -n 1 | tr -d '`' | sed 's|^[^ ]*bin/factory ||'
}
# run <name> <pane> <command line>: the line a role gives, filled in, as the shell reads it.
run() {
  local name=$1 pane=$2 line=$3
  if [ -z "$line" ]; then fail "$name" "the role gives no such command"; return; fi
  eval "as $pane $line"
  local code=$?
  if [ "$code" -eq 0 ]; then pass "$name"; else fail "$name" "factory $line" "$(cat "$SCRATCH/cmd.out")"; fi
}
fills() { sed -e 's/<item>/A1/g' -e 's/<id>/A1/g' -e 's/<repo>/lib/g' -e 's/<name>/feat-b/g' -e 's/<feature>/feat-b/g' "$@"; }

ADD=$(named orchestrator 'item add')
add() { printf '%s\n' "$ADD" | sed -e "s/<id>/$1/" -e "s/<name>/$2/g" -e "s/<feature>/$2/g" -e 's/<repo>/lib/g' \
  -e 's/<title>/Title/' -e 's/<kind>/feature/' -e 's/<source>/PLAN.md/'; }
run "the orchestrator's command adds an item" p1 "$(add A1 feat-b)"
run "and one of the Queue whose worktrees are not made yet, as at Start" p1 "$(add B1 feat-later)"
# document <name> <status>: a document of the specification, committed.
document() {
  mkdir -p "$WT/.walden/specs/feat-b"
  printf '%s\n' "---" "status: $2" "---" "The $1." > "$WT/.walden/specs/feat-b/$1.md"
  tgit -C "$WT" add .walden; tgit -C "$WT" commit -q -m "$1 $2"
}
approve_b() { ( cd "$WT" && PATH="$SCRATCH/standin:$PATH" "$F/bin/approve.sh" feat-b "${1:-design}" ) > "$SCRATCH/approve.out" 2>&1; }
ASSIGN=$(named orchestrator 'assign <item>')
assign() { printf '%s\n' "$ASSIGN" | fills -e "s/<agent>/$1/" -e "s/<step>/$2/"; }
close_spec() { named spec 'done' | fills -e "s/<step>/$1/" -e "s/<sha>/$(sha)/"; }

# The approvals are delegated to the spec agent: it approves, and still closes the step.
run "and hands out a step" p1 "$(assign t-spec requirements)"
document requirements in-review
approve_b requirements
expect_eq "the spec agent approves the requirements it holds" "$?" "0"
document requirements approved
as p2 "done" A1 --step design --text "too early"
expect_eq "a design cannot be closed while the step is the requirements" "$?" "1"
run "the spec agent's command closes the requirements" p2 "$(close_spec requirements)"
run "the orchestrator assigns the design" p1 "$(assign t-spec design)"
document design in-review
run "and the same command closes it" p2 "$(close_spec design)"
expect_grep "the board that the command wrote has its closing line, with the commit" "^DONE A1 design @ lib=$(sha)$" "$F/board/A1-feat-b.md"

# The reviewer's round file, filled in.
ROUND_JSON=$(grep -o '`{"round": [^`]*}`' "$F/roles/reviewer.md" | head -n 1 | tr -d '`')
# round_file <round> <on> <closes> <findings: all or none>
round_file() {
  printf '%s\n' "$ROUND_JSON" | fills -e "s/<sha>/$(sha)/" -e 's/<agent>/t-spec/' |
    python3 -c 'import json, sys
d = json.load(sys.stdin)
d["round"], d["on"], d["closes"] = int(sys.argv[1]), sys.argv[2], sys.argv[3].split()
if sys.argv[4] == "none": d["findings"] = []
print(json.dumps(d))' "$@" > "$SCRATCH/round.json"
}
SUBMIT=$(named reviewer 'review submit <item>' | fills -e "s|<round.json>|$SCRATCH/round.json|")

run "the orchestrator hands the design to the reviewer" p1 "$(assign t-reviewer round0) --on design"
round_file 0 design "" all
run "the reviewer's command takes the round file of the role" p4 "$SUBMIT"
expect_grep "it writes the closing line of a critical reading as the role gives it" \
  "^DONE A1 round 0 @ lib=$(sha): 0 blocker, 1 major, 0 minor$" "$F/board/A1-feat-b.md"
approve_b
expect_eq "approve.sh reads that board and refuses the major" "$?" "1"
run "a second reading is handed out" p1 "$(assign t-reviewer round0) --on design"
round_file 0 design "0.1" none
run "it closes the finding" p4 "$SUBMIT"
expect_grep "whose state becomes the one the role gives" "^\| 0\.1 \| major \| .* \| t-spec \| closed @ $(sha) \|$" "$F/board/A1-feat-b.md"
approve_b
expect_eq "and approve.sh approves the design" "$?" "0"

QUESTION_JSON=$(grep -o '`{"audience": [^`]*}`' "$F/roles/orchestrator.md" | head -n 1 | tr -d '`')
printf '%s\n' "$QUESTION_JSON" > "$SCRATCH/question.json"
run "the orchestrator's command takes the question file of the role" p1 \
  "$(named orchestrator 'ask --file' | fills -e "s|<question.json>|$SCRATCH/question.json|")"
data
expect_eq "status.py reads the question that the binary wrote, and who it is for" \
  "$(json '[[q["number"], q["audience"], q["item"]] for q in d["waiting"]["blocking"]]')" '[["1", "operator", "A1"]]'
run "the assistant answers it" assistant 'answer 1 --text "A" --by operator'
"$F/bin/metrics.py" > "$SCRATCH/metrics.out" 2>&1
expect_grep "metrics.py reads the decision" '^- Operator: 1 decisions recorded: 1 as recommended, 0 changed\.' "$SCRATCH/metrics.out"

run "the orchestrator's command holds the round" p1 "$(named orchestrator hold | sed 's/<why>/the budget is reached/')"
in_herdr
expect_grep "status.py reads the line of the hold" '^  ! the factory is paused since ' "$SCRATCH/status.out"
run "and resumes it" p1 "$(named orchestrator resume)"
in_herdr
expect_no_grep "status.py reads the line of the resume" 'the factory is paused' "$SCRATCH/status.out"
run "the orchestrator's command records a signal" p1 "$(named orchestrator signal | sed -e 's/<fact>/a proof could not run/' -e 's/<source>/board of A1/')"
expect_grep "RETRO.md has it, in the shape of the template" '^- [0-9-]+ [0-9:]+ · t-orchestrator · a proof could not run · board of A1$' "$F/RETRO.md"

printf 'The record.\n' > "$SCRATCH/record"
# stopped <role> <command> : the line of a role that stops a step, filled in.
stopped() {
  named "$1" "$2 <item>" | fills -e "s/<sha>/$(sha)/" -e 's/<one line>/a proof cannot run/' -e 's/<the question>/which contract/' \
    -e 's/<where you stopped, what is still to read>/the tests are left/' \
    -e "s|<what you found>|$SCRATCH/record|" -e "s|<the options and the one you recommend>|$SCRATCH/record|" \
    -e "s|<handover>|$SCRATCH/record|"
}
run "a step is handed to the spec agent" p1 "$(assign t-spec tasks)"
run "its command says that it is blocked" p2 "$(stopped spec blocked)"
expect_grep "which the board shows" '^BLOCKED A1 which contract$' "$F/board/A1-feat-b.md"
run "its command pauses the step" p2 "$(stopped spec paused)"
expect_grep "which the board shows too" "^PAUSED A1 tasks @ lib=$(sha)$" "$F/board/A1-feat-b.md"

run "an implementation is handed out" p1 "$(assign t-implementer implementation)"
run "the implementer's command says that it is blocked" p3 "$(stopped implementer blocked)"
expect_grep "with its reason on the board" '^BLOCKED A1 a proof cannot run$' "$F/board/A1-feat-b.md"
run "it is handed out again" p1 "$(assign t-implementer implementation)"
run "the implementer's command pauses it" p3 "$(stopped implementer paused)"
expect_grep "with the commit to go on from" "^PAUSED A1 implementation @ lib=$(sha)$" "$F/board/A1-feat-b.md"
run "and handed out once more" p1 "$(assign t-implementer implementation)"
echo "the change" >> "$WT/README"; tgit -C "$WT" commit -q -a -m "the change"
run "the implementer's command closes it" p3 "$(named implementer 'done <item> --step implementation' |
  fills -e "s/<sha>/$(sha)/" -e "s|<record>|$SCRATCH/record|")"
run "its review is handed out" p1 "$(assign t-reviewer review)"
run "the reviewer's command pauses it" p4 "$(stopped reviewer paused)"
expect_grep "as a pause of the review" "^PAUSED A1 review @ lib=$(sha)$" "$F/board/A1-feat-b.md"
run "the review is handed out again" p1 "$(assign t-reviewer review)"
round_file 1 code "" all
run "the reviewer submits a round with a major" p4 "$SUBMIT"
run "the fixes are handed out" p1 "$(assign t-implementer fixes)"
echo "the fix" >> "$WT/README"; tgit -C "$WT" commit -q -a -m "the fix"
run "and closed" p3 "$(named implementer 'done <item> --step implementation' |
  fills -e 's/--step implementation/--step fixes/' -e "s/<sha>/$(sha)/" -e "s|<record>|$SCRATCH/record|")"
run "a delta pass is handed out" p1 "$(assign t-reviewer delta)"
# The key of a delta pass is the one the role gives, in its words.
DELTA_KEY=$(grep -o '`"delta[^`]*`' "$F/roles/reviewer.md" | head -n 1 | tr -d '`')
round_file 2 code "1.1" none
sed "s/^{/{$DELTA_KEY, /" "$SCRATCH/round.json" > "$SCRATCH/round.new" && mv "$SCRATCH/round.new" "$SCRATCH/round.json"
run "the reviewer submits it with the key of the role" p4 "$SUBMIT"
expect_grep "which writes the closing line of a delta pass as the role gives it" "^DONE A1 delta @ lib=$(sha): clean$" "$F/board/A1-feat-b.md"
run "the orchestrator's command asks for the merge" p1 "$(named orchestrator 'merge request' | fills)"
data
expect_eq "status.py reads the item as ready" "$(json 'd["items"][0]["step"]')" "ready"
expect_no_grep "and finds the reviewed commit at the head of the worktree" '^  ! A1' <(env -u HERDR_ENV "$F/bin/status.py" 2>&1)

run "the orchestrator hands out the manual test" p1 'assign --to t-tester --step test'
run "the tester's command pauses it" p5 "$(named tester 'paused --step test' | sed 's/<the next step>/step 3/')"
run "the test is handed out again" p1 'assign --to t-tester --step test'
run "the tester's command closes it" p5 "$(named tester 'done --step test' | sed 's|<passed>/<failed>/<not tested>|3/0/1|')"
as p1 show --step test
expect_grep "its board has the lines of every other step" '^DONE test test$' "$SCRATCH/cmd.out"
expect_grep "the pause too" '^PAUSED test test' "$SCRATCH/cmd.out"

finish
