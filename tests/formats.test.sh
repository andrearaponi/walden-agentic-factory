#!/usr/bin/env bash
# shellcheck disable=SC2016  # the backticks in the patterns are those of the documents
# formats.test.sh — a format is a contract. What a role or a template tells an agent to
# write is what the scripts read: each line here is taken from the text of the factory,
# filled in, and given to the script that depends on it.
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
QUESTION=$(given '- \*\*<n>\*\* (YYYY-MM-DD HH:MM, <item>) — <the question>. Options')
DEFAULT=$(given '- \*\*<n>\*\* (YYYY-MM-DD HH:MM, <item>) — <the question>. Decided by default')
expect_grep "the template gives the line of a decision" 'question <n> \(asked YYYY-MM-DD HH:MM\): <the decision> \(as recommended\)$' <(echo "$DECISION")
expect_grep "the template gives the line of a question, with its risk and who waits" 'Risk: .* Waiting behind it: ' <(echo "$QUESTION")
expect_grep "the template gives the line of a choice taken by default" 'Decided by default: ' <(echo "$DEFAULT")

# The answer came at 16:00 to a question asked at 10:00.
decision=$(printf '%s\n' "$DECISION" | sed -e 's/YYYY-MM-DD HH:MM/2026-11-20 16:00/' -e 's/YYYY-MM-DD HH:MM/2026-11-20 10:00/' -e 's/<n>/7/' -e 's/<the decision>/A/')
question=$(printf '%s\n' "$QUESTION" | sed -e 's/YYYY-MM-DD HH:MM/2026-11-20 17:00/' -e 's/<n>/8/' -e 's/<item>/A1/' -e 's/<the question>/Which contract?/')
default=$(printf '%s\n' "$DEFAULT" | sed -e 's/YYYY-MM-DD HH:MM/2026-11-20 17:10/' -e 's/<n>/9/' -e 's/<item>/A1/' -e 's/<the question>/Which name?/')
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
expect_grep "status.py prints the blocking question" '^  8 \(2026-11-20 17:00, A1\) — Which contract\?' "$SCRATCH/status.out"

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

# --- The log lines of a hold: roles/orchestrator.md, board/STATUS.md, bin/status.py -------

in_herdr() { HERDR_ENV=1 PATH="$FAKE:$PATH" "$F/bin/status.py" > "$SCRATCH/status.out" 2>&1; }
EVENT=$(given '- YYYY-MM-DD HH:MM — <event>')
PAUSE=$(grep -o '`factory paused[^`]*`' "$F/roles/orchestrator.md" | tr -d '`' | head -n 1)
RESUME=$(grep -o '`factory resumed[^`]*`' "$F/roles/orchestrator.md" | tr -d '`' | head -n 1)
expect_eq "the template of STATUS.md gives the line of an event" "$EVENT" "- YYYY-MM-DD HH:MM — <event>"
expect_eq "the orchestrator's role gives the two log lines of a hold" "$PAUSE / $RESUME" "factory paused: <why> / factory resumed"
# event <time> <what happened>: a log line in the form of the template, at the end of STATUS.md.
event() { printf '%s\n' "$EVENT" | sed -e "s/YYYY-MM-DD HH:MM/$1/" -e "s/<event>/$2/" >> "$F/board/STATUS.md"; }

phase review
event "2026-11-20 18:00" "$(printf '%s\n' "$PAUSE" | sed 's/<why>/the budget is reached/')"
in_herdr
expect_grep "status.py reads the log line of a hold" '^  ! the factory is paused since 2026-11-20 18:00' "$SCRATCH/status.out"
event "2026-11-21 09:00" "$RESUME"
in_herdr
expect_no_grep "status.py reads the log line of a resume" 'the factory is paused' "$SCRATCH/status.out"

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
expect_eq "and its text starts where the question does" "$(json 'd["waiting"]["blocking"][0]["text"][:15]')" "Which contract?"
expect_eq "it reads those of a choice taken by default too" \
  "$(json '[d["waiting"]["non_blocking"][0][key] for key in ("number", "asked", "item")]')" '["9", "2026-11-20 17:10", "A1"]'
event "2026-11-21 10:00" "A1 ready"
data
expect_eq "status.py --json reads the time and the text of an event written as the template says" \
  "$(json 'd["events"][-1]')" '{"at": "2026-11-21 10:00", "text": "A1 ready"}'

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

finish
