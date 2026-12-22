#!/usr/bin/env bash
# shellcheck disable=SC2016  # the backticks in the patterns are those of the documents
# formats.test.sh — a format is a contract. What a role or a template tells an agent to
# write or to run is what the scripts and bin/factory read: each line and each command here
# is taken from the text of the factory, filled in, and given to what depends on it.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"
new_factory
fake_core
expect_eq "Core resolves inside the scratch directory" "$(command -v hc)" "$SCRATCH/fake-bin/hc"
cp "$F/board/STATUS.md" "$SCRATCH/STATUS.template"
if ! new_repo app feat-a; then fail "a worktree for the item"; finish; fi

sha() { git -C "$WT" rev-parse --short HEAD; }
# closing <words that start the line>: the closing line that the reviewer's role gives, as
# it is written there between backticks. The longest one wins: it has the optional part.
closing() {
  grep -o "\`$1[^\`]*\`" "$F/roles/reviewer.md" | tr -d '`' | awk '{ if (length($0) > length(best)) best = $0 } END { print best }'
}

# --- The reviewer's closing lines and Findings table: roles/reviewer.md, board/_ITEM.md --

REVIEW=$(closing "DONE <item> review @")
DELTA=$(closing "DONE <item> delta @")
ROUND0=$(closing "DONE <item> round 0 @")
expect_grep "the reviewer's role gives a closing line that names commits" '^DONE <item> review @ <repo>=<sha>.*<n> blocker, <n> major, <n> minor$' <(echo "$REVIEW")
expect_grep "the reviewer's role gives a closing line for a delta pass" '^DONE <item> delta @ <repo>=<sha>: clean$' <(echo "$DELTA")
expect_grep "the reviewer's role gives a closing line for a critical reading" '^DONE <item> round 0 @ <repo>=<sha>: <n> blocker, <n> major, <n> minor$' <(echo "$ROUND0")

# A subcommand-aware JSON stand-in for walden that approves whatever it is asked.
mkdir -p "$SCRATCH/standin"
cat > "$SCRATCH/standin/walden" <<'STUB'
#!/bin/sh
case "$1" in
  status)
    printf '{"ok":true,"result":{"documents":[{"name":"requirements.md","status":"in-review","fresh":true},{"name":"design.md","status":"in-review","fresh":true},{"name":"tasks.md","status":"in-review","fresh":true}]}}\n'
    exit 0
    ;;
  review)
    echo "Summary: review gate approved"
    exit 0
    ;;
  release)
    echo "RELEASABLE"
    exit 0
    ;;
  *)
    exit 0
    ;;
esac
STUB
chmod +x "$SCRATCH/standin/walden"

ROW=$(grep -E '^\| <round>\.<number> \|' "$F/board/_ITEM.md")
expect_grep "the item's board gives the row of a finding, with its owner and its state" \
  '^\| <round>\.<number> \| <[^|]*> \| <[^|]*> \| <the agent that acts> \| <open, closed @ sha, or left: why> \|$' <(echo "$ROW")
expect_grep "the reviewer's role sends every finding to that table" "the finding's row of the board's Findings table" "$F/roles/reviewer.md"
CLOSED=$(grep -o '`closed @ [^`]*`' "$F/roles/reviewer.md" | tr -d '`' | head -n 1)
expect_eq "and gives the state of a finding that was closed" "$CLOSED" "closed @ <sha>"

# --- The lines of STATUS.md: board/STATUS.md ---------------------------------------------

# given <words that start it>: a line that the template of STATUS.md gives between backticks.
given() { grep -o "\`$1[^\`]*\`" "$SCRATCH/STATUS.template" | tr -d '`' | head -n 1; }
DECISION=$(given '- YYYY-MM-DD HH:MM — question')
QUESTION=$(given '- \*\*<n>\*\* (YYYY-MM-DD HH:MM, <item>) — for <operator|assistant>: <the question>. Options')
DEFAULT=$(given '- \*\*<n>\*\* (YYYY-MM-DD HH:MM, <item>) — for <operator|assistant>: <the question>. Decided by default')
expect_grep "the template gives the line of a decision" 'question <n> \(asked YYYY-MM-DD HH:MM\): <the decision> \(as recommended\)$' <(echo "$DECISION")
expect_grep "the template gives the line of a question, with its risk and who waits" 'Risk: .* Waiting behind it: ' <(echo "$QUESTION")
expect_grep "the template gives the line of a choice taken by default" 'Decided by default: ' <(echo "$DEFAULT")
expect_grep "both put the audience field right after the bracket, never inside it" '^- \*\*<n>\*\* \(YYYY-MM-DD HH:MM, <item>\) — for <operator\|assistant>: <the question>' <(echo "$QUESTION"; echo "$DEFAULT")

CELL=$(given '<name> (Walden: ')
expect_eq "the template gives a Feature cell: the name of the worktrees, then a note" "$CELL" "<name> (Walden: <feature>, revision)"

# --- The templates of STATUS.md: phases, columns, event line ------------------------------

live_status() { "$F/bin/factory" status > "$SCRATCH/status.out" 2>&1; }
data() { "$F/bin/factory" status --json > "$SCRATCH/status.json" 2> /dev/null; }
json() { json_of "$SCRATCH/status.json" "$1"; }

EVENT=$(given '- YYYY-MM-DD HH:MM — <event>')
expect_eq "the template of STATUS.md gives the line of an event" "$EVENT" "- YYYY-MM-DD HH:MM — <event>"
PHASES=$(grep '^Phases: ' "$SCRATCH/STATUS.template")
expect_grep "the template gives the phases of an item" '^Phases: queued, .*, delivered\.$' <(echo "$PHASES")
HEADER=$(grep -E '^\| # \| Item ' "$SCRATCH/STATUS.template")
expect_eq "the template gives the columns of the Items table" "$HEADER" "| # | Item | Feature | Phase | Holder | Waiting for |"

# --- The row of the Repositories table: PLAN.md, bin/factory close --------------------------
# bin/factory close takes the paths of the operator's checkouts out of what the product keeps of
# a round. When the worktrees of a repository are gone, the plan is what still names its
# checkout: the row is taken from the template as it is written there, and filled.

REPO=$(grep -E '^\| <short name> \|' "$F/PLAN.md")
expect_grep "the plan gives the row of a repository: its name, then the path of the operator's checkout between backticks" \
  '^\| <short name> \| `<absolute path>` \| ' <(echo "$REPO")
row=$(printf '%s\n' "$REPO" | sed -e 's/<short name>/docs/' -e "s|<absolute path>|$SCRATCH/elsewhere/docs|")
awk -v row="$row" '{ print } /^\| <short name> \|/ { print row }' "$F/PLAN.md" > "$SCRATCH/PLAN.new" && cp "$SCRATCH/PLAN.new" "$F/PLAN.md"
echo "- 2026-11-21 10:00 · t-orchestrator · the guide is at $SCRATCH/elsewhere/docs/guide.md · board/STATUS.md" >> "$F/RETRO.md"
ensure_factory_bin
"$FACTORY_BIN" init --new-product "$SCRATCH/product" --skill "$SKILL" > /dev/null 2>&1
"$F/bin/factory" close --product "$SCRATCH/product" > "$SCRATCH/close.out" 2>&1
expect_grep "bin/factory close reads the checkout of a row written that way, and takes its path out of what the product keeps" \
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
  is_group=0
  case ${words[0]} in
    item | review | finding | merge | log | worktree | agents | delivery | telemetry)
      case ${words[1]:-} in
        '' | *'|'* | '<'* | '['* | -*)
          command=${words[0]}
          is_group=1
          ;;
        *)
          command="${words[0]} ${words[1]}"
          ;;
      esac
      ;;
    '<'*) continue ;;
    *) command=${words[0]} ;;
  esac
  # For a command it does not have, the binary prints the list of its commands and exits 0:
  # the usage line is what tells.
  # shellcheck disable=SC2086  # the command is one word or two
  "$F/bin/factory" $command --help > "$SCRATCH/usage" 2>&1
  if [ "$is_group" -eq 1 ]; then
    if ! grep -q -E "^usage: factory $command <command>" <<< "$(head -n 1 "$SCRATCH/usage")"; then
      unknown="$unknown [$command]"; continue
    fi
  else
    if ! grep -q -E "^usage: factory $command( |\$)" <<< "$(head -n 1 "$SCRATCH/usage")" || grep -q '^commands:$' "$SCRATCH/usage"; then
      unknown="$unknown [$command]"; continue
    fi
  fi
  opts_line=${line%% -- *}
  opts_line=${opts_line% --}
  while IFS= read -r option; do
    if [ -n "$option" ] && ! grep -q -E -- "(^|[ (\\[])$option([] )]|$)" "$SCRATCH/usage"; then unknown="$unknown [$command $option]"; fi
  done < <(printf '%s\n' "$opts_line" | grep -o -E -- '(^| )\(?--[a-z-]+' | grep -o -E -- '--[a-z-]+')
done < "$SCRATCH/named"
expect_eq "each of the $count commands that the documents name is one that bin/factory has, with its options" "$unknown" ""
# A board is written by the command alone: no skill of the factory sends an agent to write there.
grep -n -E '(End|end|stop) with `(DONE|BLOCKED|PAUSED) |([Ww]rite|[Rr]ecord|[Kk]eep|name it)[^.:]* in the (item.s )?board|(Write|go) in the item.s board' \
  "$F"/skills/*/SKILL.md > "$SCRATCH/by-hand"
expect_eq "no skill tells an agent to write on a board by hand" "$(cat "$SCRATCH/by-hand")" ""
# Whoever approves the requirements, their step is closed before the design is a step.
expect_grep "the spec agent closes the requirements whoever approves them" \
  '^4\. \*\*Requirements\.\*\*.* Whoever approves, commit, close `requirements` and end your turn' "$F/roles/spec.md"

# --- A round, run with what the roles give: roles, bin/factory ------------------------------
# The commands and the two JSON files are taken from the roles, filled in, and run in a
# factory of their own, each from its registered worker. What bin/factory reads
# is then what the binary wrote.

F="$SCRATCH/commands"
if ! "$FACTORY_BIN" init "$F" --skill "$SKILL" --name "a walk" --prefix t > "$SCRATCH/init2.out" 2>&1; then
  fail "a second factory for the walk" "$(cat "$SCRATCH/init2.out")"; finish
fi
if ! new_repo lib feat-b || ! "$F/bin/factory" worktree integration lib "$SCRATCH/checkout-lib" > /dev/null 2>&1; then
  fail "the worktrees of the walk"; finish
fi
# Only use the scratch executables. Exercise the real team and role options
# with no installed skills or model credentials.
awk -F '\t' -v OFS='\t' '
  /^#off t-tester/ { sub(/^#off /, "", $1) }
  /^t-(orchestrator|spec|implementer|reviewer|tester)\t/ {
    $4="none"; gsub(/<provider\/model>/,"stub/model",$5); print
  }
' "$F/team.tsv" > "$SCRATCH/team.new"
cp "$SCRATCH/team.new" "$F/team.tsv"
for worker in t-orchestrator t-spec t-implementer t-reviewer t-tester; do
  if ! "$F/bin/factory" agents add "$worker" > "$SCRATCH/start.out" 2>&1; then
    fail "bind $worker to Core" "$(cat "$SCRATCH/start.out")"; finish
  fi
done
as() {
  local actor=$1 binding; shift
  if [ "$actor" = assistant ]; then "$F/bin/factory" "$@"
  else
    binding=$(python3 - "$F/state/terminals.json" "$actor" <<'PY'
import json, sys
worker = json.load(open(sys.argv[1]))["members"][sys.argv[2]]
assert worker["phase"] == "ready"
print(worker["address"], worker["launch"])
PY
) || return 1
    HC_TERMINAL_ID="${binding%% *}" HC_TERMINAL_SOCKET="$HC_SOCKET" FACTORY_LAUNCH_ID="${binding#* }" "$F/bin/factory" "$@"
  fi > "$SCRATCH/cmd.out" 2>&1
}
# named <role file> <words that start the command>: the command that a role gives, without
# the path of the binary.
named() {
  grep -o -E "\`([^\` ]*/)?bin/factory $2[^\`]*\`" "$F/roles/$1.md" | head -n 1 | tr -d '`' | sed 's|^[^ ]*bin/factory ||'
}
# run <name> <actor> <command line>: the line a role gives, filled in, as the shell reads it.
run() {
  local name=$1 actor=$2 line=$3
  if [ -z "$line" ]; then fail "$name" "the role gives no such command"; return; fi
  eval "as $actor $line"
  local code=$?
  if [ "$code" -eq 0 ]; then pass "$name"; else fail "$name" "factory $line" "$(cat "$SCRATCH/cmd.out")"; fi
}
fills() { sed -e 's/<item>/A1/g' -e 's/<id>/A1/g' -e 's/<repo>/lib/g' -e 's/<name>/feat-b/g' -e 's/<feature>/feat-b/g' "$@"; }

# The record of a decision that a principle was applied to, one for each command that carries
# one: the five parts that the rule of the plan asks for, and a word of its own, so that a line
# of a board can only come from its own command.
REC_SPEC='principle-subtract-before-you-add; decision: a second cache or the one that exists; option: the one that exists; changed: yes, a second one had no reader; observation: heron, a search finds one reader.'
REC_IMPL='principle-fix-root-causes; decision: a retry or the order of two writes; option: the order; changed: yes, the retry hid the order; observation: otter, the second write came first.'
REC_REVIEW='principle-test-behavior-not-implementation; decision: keep the test or ask for another; option: keep it; changed: no, it reads what a user reads; observation: lynx, it fails with the output gone.'
REC_TEST='principle-prove-it-works; decision: pass the step on the exit status or on the page; option: the page; changed: yes, the status was 0 and the page empty; observation: finch, no row on the page.'
REC_ITEM='principle-sequence-verifiable-units; decision: which item to hand out first; option: the one that others build on; changed: no, the queue had it first; observation: bison, two items name it.'
REC_ROUND='principle-separate-before-serializing-shared-state; decision: one outcome file or two; option: two; changed: yes, two agents would write one; observation: walrus, both steps name the file.'
# The criteria of engineering-principles and of skill-discovery that a check of the walk broke.
BROKEN=""
# under <criterion> <command ...>: a check of that criterion.
under() {
  local criterion=$1 before=$FAILED; shift
  "$@"
  if [ "$FAILED" -gt "$before" ]; then BROKEN="$BROKEN $criterion"; fi
}
# whole <name> <record> <file>: the whole record is in the file.
whole() {
  if grep -q -F -- "$2" "$3" 2> /dev/null; then pass "$1"
  else fail "$1" "no line holds: $2" "in $3:" "$(tail -n 8 "$3" 2> /dev/null)"; fi
}
# without <name> <text> <file>: no line of the file holds the text.
without() {
  if [ -f "$3" ] && ! grep -q -F -- "$2" "$3"; then pass "$1"
  else fail "$1" "a line holds it, or no file: $3" "$2"; fi
}

ADD=$(named orchestrator 'item add')
add() { printf '%s\n' "$ADD" | sed -e "s/<id>/$1/" -e "s/<name>/$2/g" -e "s/<feature>/$2/g" -e 's/<repo>/lib/g' \
  -e 's/<title>/Title/' -e 's/<kind>/feature/' -e 's/<source>/PLAN.md/'; }
run "the orchestrator's command adds an item" t-orchestrator "$(add A1 feat-b)"
run "and one of the Queue whose worktrees are not made yet, as at Start" t-orchestrator "$(add B1 feat-later)"
# document <name> <status>: a document of the specification, committed.
document() {
  mkdir -p "$WT/.walden/specs/feat-b"
  printf '%s\n' "---" "status: $2" "---" "The $1." > "$WT/.walden/specs/feat-b/$1.md"
  tgit -C "$WT" add .walden; tgit -C "$WT" commit -q -m "$1 $2"
}
approve_b() { ( cd "$WT" && PATH="$SCRATCH/standin:$PATH" "$F/bin/factory" approve A1 "${1:-design}" ) > "$SCRATCH/approve.out" 2>&1; }
ASSIGN=$(named orchestrator 'assign <item>')
assign() { printf '%s\n' "$ASSIGN" | fills -e "s/<agent>/$1/" -e "s/<step>/$2/"; }
close_spec() { named spec 'done' | fills -e "s/<step>/$1/" -e "s/<sha>/$(sha)/"; }

# The approvals are delegated to the spec agent: it approves, and still closes the step.
run "and hands out a step" t-orchestrator "$(assign t-spec requirements)"
# Extract the commands from the rendered role. Force a real ownership
# mismatch on the same address, not just a misspelled recipient.
core_examples() {
  local reset read_screen code
  reset=$(named orchestrator 'agents send <name> --control "/new"' | sed 's/<name>/spec/')
  read_screen=$(named orchestrator 'agents read <name>' | sed 's/<name>/spec/')
  [ "$reset" = 'agents send spec --control "/new"' ] && [ "$read_screen" = 'agents read spec' ] || return 1
  eval "as t-orchestrator $reset" || return 1
  eval "as t-orchestrator $read_screen" || return 1
  grep -qx 'fixture screen' "$SCRATCH/cmd.out" || return 1
  cp "$SCRATCH/fake-core/state.json" "$SCRATCH/owned.json" || return 1
  python3 - "$F/state/terminals.json" "$SCRATCH/fake-core/state.json" <<'PY' || return 1
import json, sys
from pathlib import Path
register, path = map(Path, sys.argv[1:])
addr = json.loads(register.read_text())["members"]["t-spec"]["address"]
state = json.loads(path.read_text())
state["terminals"][addr]["labels"]["factory.round"] = "foreign"
path.write_text(json.dumps(state))
PY
  eval "as t-orchestrator $reset"
  code=$?
  mv "$SCRATCH/owned.json" "$SCRATCH/fake-core/state.json" || return 1
  [ "$code" -eq 1 ] && grep -q 'unverified terminal ownership' "$SCRATCH/cmd.out" || return 1
  # The assignment above was the first input. The only other input is the
  # literal /new, never the read or the refused control.
  python3 - "$F/state/terminals.json" "$SCRATCH/fake-core/calls.jsonl" <<'PY'
import hashlib, json, sys
address = json.load(open(sys.argv[1]))["members"]["t-spec"]["address"]
calls = [q for q in map(json.loads, open(sys.argv[2])) if q["method"] in ("terminal.send", "terminal.read")]
assert [(q["method"], q["address"]) for q in calls] == [
    ("terminal.send", address), ("terminal.send", address), ("terminal.read", address)], calls
assert calls[0]["literal"] and calls[1]["literal"]
assert calls[1]["digest"] == hashlib.sha256(b"/new").hexdigest() != calls[0]["digest"]
PY
}
if [ "$FAILED" -eq 0 ] && core_examples; then
  pass "Core role examples address only registered workers"
else
  fail "Core role example, delivery count or ownership check" "$(tail -n 4 "$SCRATCH/cmd.out")"
  finish
fi
document requirements in-review
approve_b requirements
expect_eq "the spec agent approves the requirements it holds" "$?" "0"
document requirements approved
as t-spec "done" A1 --step design --text "too early"
expect_eq "a design cannot be closed while the step is the requirements" "$?" "1"
CLOSE=$(close_spec requirements)
under R2.AC2 expect_no_grep "the closing text of the requirements says nothing of principles" '[Pp]rinciple' <(echo "$CLOSE")
under R2.AC2 run "the spec agent's command closes the requirements" t-spec "$CLOSE"
under R2.AC2 expect_grep "and the step is closed on the board" "^DONE A1 requirements @ lib=$(sha)$" "$F/board/A1-feat-b.md"
run "the orchestrator assigns the design" t-orchestrator "$(assign t-spec design)"
document design in-review
# The orchestrator holds no step: its two commands are those of the rule of the round.
RULE=$(grep '^- \*\*Principles\.\*\*' "$F/PLAN.md")
NOTE_ITEM=$(printf '%s\n' "$RULE" | grep -o '`bin/factory note <item> [^`]*`' | tr -d '`' | sed 's|^bin/factory ||' | fills -e "s|<the record>|$REC_ITEM|")
NOTE_ROUND=$(printf '%s\n' "$RULE" | grep -o '`bin/factory note --[^`]*`' | tr -d '`' | sed 's|^bin/factory ||' | fills -e "s|<the record>|$REC_ROUND|")
under R2.AC4 run "the orchestrator writes a record on the item that another agent holds" t-orchestrator "$NOTE_ITEM"
under R2.AC4 run "and one about no single item" t-orchestrator "$NOTE_ROUND"
under R2.AC4 whole "the board of the item has the first" "$REC_ITEM" "$F/board/A1-feat-b.md"
under R2.AC4 whole "the status board has the second" "$REC_ROUND" "$F/board/STATUS.md"
under R2.AC4 without "which the board of the item does not have" "$REC_ROUND" "$F/board/A1-feat-b.md"
SPEC_DONE=$(close_spec design | sed "s|<what the next reader needs>|$REC_SPEC|")
under R2.AC4 run "and the same command closes it" t-spec "$SPEC_DONE"
under R2.AC1 whole "the board of the item has the record of the spec agent" "$REC_SPEC" "$F/board/A1-feat-b.md"
expect_grep "the board that the command wrote has its closing line, with the commit" "^DONE A1 design @ lib=$(sha)$" "$F/board/A1-feat-b.md"

# The reviewer's round file, filled in.
ROUND_JSON=$(grep -o '`{"round": [^`]*}`' "$F/roles/reviewer.md" | head -n 1 | tr -d '`')
# round_file <round> <on> <closes> <findings: all or none> [text of the round]
round_file() {
  printf '%s\n' "$ROUND_JSON" | fills -e "s/<sha>/$(sha)/" -e 's/<agent>/t-spec/' |
    python3 -c 'import json, sys
d = json.load(sys.stdin)
d["round"], d["on"], d["closes"] = int(sys.argv[1]), sys.argv[2], sys.argv[3].split()
if sys.argv[4] == "none": d["findings"] = []
if len(sys.argv) > 5: d["text"] = sys.argv[5]
print(json.dumps(d))' "$@" > "$SCRATCH/round.json"
}
SUBMIT=$(named reviewer 'review submit <item>' | fills -e "s|<round.json>|$SCRATCH/round.json|")

run "the orchestrator hands the design to the reviewer" t-orchestrator "$(assign t-reviewer round0) --on design"
round_file 0 design "" all
run "the reviewer's command takes the round file of the role" t-reviewer "$SUBMIT"
expect_grep "it writes the closing line of a critical reading as the role gives it" \
  "^DONE A1 round 0 @ lib=$(sha): 0 blocker, 1 major, 0 minor$" "$F/board/A1-feat-b.md"
approve_b
expect_eq "bin/factory approve reads the round 0 and refuses the major" "$?" "1"
run "a second reading is handed out" t-orchestrator "$(assign t-reviewer round0) --on design"
round_file 0 design "0.1" none
run "it closes the finding" t-reviewer "$SUBMIT"
expect_grep "whose state becomes the one the role gives" "^\| 0\.1 \| major \| .* \| t-spec \| closed @ $(sha) \|$" "$F/board/A1-feat-b.md"
approve_b
expect_eq "and bin/factory approve approves the design" "$?" "0"

QUESTION_JSON=$(grep -o '`{"audience": [^`]*}`' "$F/roles/orchestrator.md" | head -n 1 | tr -d '`')
printf '%s\n' "$QUESTION_JSON" > "$SCRATCH/question.json"
run "the orchestrator's command takes the question file of the role" t-orchestrator \
  "$(named orchestrator 'ask --file' | fills -e "s|<question.json>|$SCRATCH/question.json|")"
data
expect_eq "bin/factory status reads the question that the binary wrote, and who it is for" \
  "$(json '[[q["number"], q["audience"], q["item"]] for q in d["waiting"]["blocking"]]')" '[["1", "operator", "A1"]]'
run "the assistant answers it" assistant 'answer 1 --text "A" --by operator'
"$F/bin/factory" metrics > "$SCRATCH/metrics.out" 2>&1
expect_grep "bin/factory metrics reads the decision" '^- Operator: 1 decisions recorded: 1 as recommended, 0 changed\.' "$SCRATCH/metrics.out"

run "the orchestrator's command holds the round" t-orchestrator "$(named orchestrator hold | sed 's/<why>/the budget is reached/')"
live_status
expect_grep "bin/factory status reads the line of the hold" '^  ! the factory is paused since ' "$SCRATCH/status.out"
run "and resumes it" t-orchestrator "$(named orchestrator resume)"
live_status
expect_no_grep "bin/factory status reads the line of the resume" 'the factory is paused' "$SCRATCH/status.out"
run "the orchestrator's command records a signal" t-orchestrator "$(named orchestrator signal | sed -e 's/<fact>/a proof could not run/' -e 's/<source>/board of A1/')"
expect_grep "RETRO.md has it, in the shape of the template" '^- [0-9-]+ [0-9:]+ · t-orchestrator · a proof could not run · board of A1$' "$F/RETRO.md"

printf 'The record.\n' > "$SCRATCH/record"
# stopped <role> <command> : the line of a role that stops a step, filled in.
stopped() {
  named "$1" "$2 <item>" | fills -e "s/<sha>/$(sha)/" -e 's/<one line>/a proof cannot run/' -e 's/<the question>/which contract/' \
    -e 's/<where you stopped, what is still to read>/the tests are left/' \
    -e "s|<what you found>|$SCRATCH/record|" -e "s|<the options and the one you recommend>|$SCRATCH/record|" \
    -e "s|<handover>|$SCRATCH/record|"
}
run "a step is handed to the spec agent" t-orchestrator "$(assign t-spec tasks)"
run "its command says that it is blocked" t-spec "$(stopped spec blocked)"
expect_grep "which the board shows" '^BLOCKED A1 which contract$' "$F/board/A1-feat-b.md"
run "its command pauses the step" t-spec "$(stopped spec paused)"
expect_grep "which the board shows too" "^PAUSED A1 tasks @ lib=$(sha)$" "$F/board/A1-feat-b.md"

# --- A choice taken through the boards (skill-discovery R4) -------------------------------
# On the item of the walk, with the commands that the roles give. Each text is a literal with
# a word of its own, so that a line can only come from the command that wrote it.

# R4.AC5: the assignment names the choice as the example of the orchestrator's role does.
CHOICES=$(grep -o '`Choices: [^`]*`' "$F/roles/orchestrator.md" | head -n 1 | tr -d '`')
under R4.AC5 expect_grep "the orchestrator's role gives an example of a choice in an assignment" '^Choices: [^ ]' <(echo "$CHOICES")
SEEN=$(tail -n 1 "$F/board/events.jsonl" | python3 -c 'import json, sys; print(json.loads(sys.stdin.read())["seq"])')
under R4.AC5 run "the orchestrator assigns with it" t-orchestrator "$(assign t-spec tasks) --text \"$CHOICES\""
under R4.AC5 whole "the board of the item has the example whole" "$CHOICES" "$F/board/A1-feat-b.md"
# The prompt of the assignment consumes it: the worker reads it again from before it.
under R4.AC5 run "the worker reads its assignment again" t-spec "inbox --since $SEEN"
under R4.AC5 whole "and what its inbox prints has the example whole" "$CHOICES" "$SCRATCH/cmd.out"

# R4.AC9: a candidate that appears in the round, asked with the question file of the role.
printf '%s\n' "$QUESTION_JSON" | python3 -c 'import json, sys
d = json.load(sys.stdin)
d["question"] = "Is the Zephyr SDK required, allowed or declined? docs/plan.md:12: we could use the Zephyr SDK"
d["options"], d["recommended"] = ["A required", "B allowed", "C declined"], "B"
d["reason"], d["risk"], d["waiting"] = "the plan leaves it open", "a second client in the item", "t-spec"
print(json.dumps(d))' > "$SCRATCH/question.json"
under R4.AC9 run "the orchestrator asks a candidate, with its source and the three states" t-orchestrator \
  "$(named orchestrator 'ask --file' | fills -e "s|<question.json>|$SCRATCH/question.json|")"
NUMBER=$(sed -n 's/^question //p' "$SCRATCH/cmd.out")
under R4.AC9 run "the assistant answers with the state and the words of the operator" assistant \
  "answer $NUMBER --text \"allowed: use the ferret client where it helps\" --by operator"
under R4.AC9 run "the next assignment names it as allowed" t-orchestrator "$(assign t-spec tasks) --text \"Choices: Zephyr SDK allowed\""
under R4.AC9 whole "the board has the question" "docs/plan.md:12: we could use the Zephyr SDK" "$F/board/A1-feat-b.md"
under R4.AC9 whole "and the answer" "allowed: use the ferret client where it helps" "$F/board/A1-feat-b.md"
under R4.AC9 whole "and the assignment" "Choices: Zephyr SDK allowed" "$F/board/A1-feat-b.md"
under R4.AC9 expect_eq "one question is about the candidate" \
  "$(grep '"question.asked"' "$F/board/events.jsonl" | grep -c 'Zephyr SDK')" "1"

# R4.AC10: the worker that cannot load a required skill says so as it ends its step.
STOP_REASON="the required skill marmot-check is not in the list"
CANDIDATE="A new candidate: the Quokka SDK, docs/plan.md:30."
as t-orchestrator inbox
under R4.AC10 run "a worker ends its step as blocked, with the skill in the reason" t-spec \
  "$(named spec 'blocked <item>' | fills -e "s/<the question>/$STOP_REASON/" -e "s|<the options and the one you recommend>|$SCRATCH/record|")"
under R4.AC10 run "the orchestrator waits" t-orchestrator 'wait --limit 5'
under R4.AC10 whole "and its wait prints the reason" "$STOP_REASON" "$SCRATCH/cmd.out"

# R4.AC11: a candidate on the second line of the text that ends a step. wait prints the first
# line of a text, so the sentence is looked for on the board.
run "the step is handed out again" t-orchestrator "$(assign t-spec tasks)"
as t-orchestrator inbox
CLOSE=$(close_spec tasks)
CLOSE=${CLOSE/<what the next reader needs>/$'The tasks are written.\n'"$CANDIDATE"}
under R4.AC11 run "a worker closes its step with a candidate" t-spec "$CLOSE"
under R4.AC11 run "the orchestrator waits again" t-orchestrator 'wait --limit 5'
under R4.AC11 expect_grep "and its wait prints the step that was closed" 't-spec step\.done A1 tasks' "$SCRATCH/cmd.out"
under R4.AC11 whole "the board of the item has the sentence" "$CANDIDATE" "$F/board/A1-feat-b.md"
ROUND_CANDIDATE="A new candidate: the Ibex SDK, docs/plan.md:31."
run "the tasks are handed to the reviewer" t-orchestrator "$(assign t-reviewer round0) --on tasks"
as t-orchestrator inbox
round_file 0 tasks "" none $'The tasks are read.\n'"$ROUND_CANDIDATE"
under R4.AC11 run "a reviewer submits a round with a candidate" t-reviewer "$SUBMIT"
under R4.AC11 run "the orchestrator waits for it" t-orchestrator 'wait --limit 5'
under R4.AC11 expect_grep "and its wait prints the round" 't-reviewer review\.round A1' "$SCRATCH/cmd.out"
under R4.AC11 whole "the board of the item has the sentence of the reviewer" "$ROUND_CANDIDATE" "$F/board/A1-feat-b.md"

# The control of the last two: the same words in a note end no step, and wake nobody.
as t-orchestrator inbox
run "a worker writes the same words with note" t-spec "note A1 --text \"$STOP_REASON"$'\n'"$CANDIDATE\""
as t-orchestrator wait --limit 2
under R4.AC10 expect_grep "a wait after a note alone has nothing new" '^nothing new after 2 s$' "$SCRATCH/cmd.out"
under R4.AC10 without "and nothing of the reason" "$STOP_REASON" "$SCRATCH/cmd.out"
under R4.AC11 expect_grep "nor has it for a candidate" '^nothing new after 2 s$' "$SCRATCH/cmd.out"
under R4.AC11 without "and nothing of the sentence" "Quokka" "$SCRATCH/cmd.out"

run "an implementation is handed out" t-orchestrator "$(assign t-implementer implementation)"
run "the implementer's command says that it is blocked" t-implementer "$(stopped implementer blocked)"
expect_grep "with its reason on the board" '^BLOCKED A1 a proof cannot run$' "$F/board/A1-feat-b.md"
run "it is handed out again" t-orchestrator "$(assign t-implementer implementation)"
run "the implementer's command pauses it" t-implementer "$(stopped implementer paused)"
expect_grep "with the commit to go on from" "^PAUSED A1 implementation @ lib=$(sha)$" "$F/board/A1-feat-b.md"
run "and handed out once more" t-orchestrator "$(assign t-implementer implementation)"
echo "the change" >> "$WT/README"; tgit -C "$WT" commit -q -a -m "the change"
printf '%s\n' "$REC_IMPL" > "$SCRATCH/record.done"
under R2.AC1 run "the implementer's command closes it" t-implementer "$(named implementer 'done <item> --step implementation' |
  fills -e "s/<sha>/$(sha)/" -e "s|<record>|$SCRATCH/record.done|")"
under R2.AC1 whole "the board of the item has the record of the implementer" "$REC_IMPL" "$F/board/A1-feat-b.md"
run "its review is handed out" t-orchestrator "$(assign t-reviewer review)"
run "the reviewer's command pauses it" t-reviewer "$(stopped reviewer paused)"
expect_grep "as a pause of the review" "^PAUSED A1 review @ lib=$(sha)$" "$F/board/A1-feat-b.md"
run "the review is handed out again" t-orchestrator "$(assign t-reviewer review)"
round_file 1 code "" all "$REC_REVIEW"
under R2.AC1 run "the reviewer submits a round with a major" t-reviewer "$SUBMIT"
under R2.AC1 whole "the board of the item has the record of the reviewer" "$REC_REVIEW" "$F/board/A1-feat-b.md"
run "the fixes are handed out" t-orchestrator "$(assign t-implementer fixes)"
echo "the fix" >> "$WT/README"; tgit -C "$WT" commit -q -a -m "the fix"
run "and closed" t-implementer "$(named implementer 'done <item> --step implementation' |
  fills -e 's/--step implementation/--step fixes/' -e "s/<sha>/$(sha)/" -e "s|<record>|$SCRATCH/record|")"
run "a delta pass is handed out" t-orchestrator "$(assign t-reviewer delta)"
# The key of a delta pass is the one the role gives, in its words.
DELTA_KEY=$(grep -o '`"delta[^`]*`' "$F/roles/reviewer.md" | head -n 1 | tr -d '`')
round_file 2 code "1.1" none
sed "s/^{/{$DELTA_KEY, /" "$SCRATCH/round.json" > "$SCRATCH/round.new" && mv "$SCRATCH/round.new" "$SCRATCH/round.json"
run "the reviewer submits it with the key of the role" t-reviewer "$SUBMIT"
expect_grep "which writes the closing line of a delta pass as the role gives it" "^DONE A1 delta @ lib=$(sha): clean$" "$F/board/A1-feat-b.md"
run "the orchestrator's command asks for the merge" t-orchestrator "$(named orchestrator 'merge request' | fills)"
data
expect_eq "bin/factory status reads the item as ready" "$(json 'd["items"][0]["step"]')" "ready"
expect_no_grep "and finds the reviewed commit at the head of the worktree" '^  ! A1' <("$F/bin/factory" status 2>&1)

run "the orchestrator hands out the manual test" t-orchestrator 'assign --to t-tester --step test'
run "the tester's command pauses it" t-tester "$(named tester 'paused --step test' | sed 's/<the next step>/step 3/')"
run "the test is handed out again" t-orchestrator 'assign --to t-tester --step test'
under R2.AC1 run "the tester's command closes it" t-tester "$(named tester 'done --step test' | sed "s|<passed>/<failed>/<not tested>|3/0/1. $REC_TEST|")"
as t-orchestrator show --step test
under R2.AC1 whole "the board of the step has the record of the tester" "$REC_TEST" "$SCRATCH/cmd.out"
expect_grep "its board has the lines of every other step" '^DONE test test$' "$SCRATCH/cmd.out"
expect_grep "the pause too" '^PAUSED test test' "$SCRATCH/cmd.out"

for criterion in R2.AC1 R2.AC2 R2.AC4; do
  case " $BROKEN " in
    *" $criterion "*) fail "criterion holds (engineering-principles $criterion)" "a check of it failed" ;;
    *) pass "criterion holds (engineering-principles $criterion)" ;;
  esac
done
for criterion in R4.AC5 R4.AC9 R4.AC10 R4.AC11; do
  case " $BROKEN " in
    *" $criterion "*) fail "criterion holds (skill-discovery $criterion)" "a check of it failed" ;;
    *) pass "criterion holds (skill-discovery $criterion)" ;;
  esac
done

finish
