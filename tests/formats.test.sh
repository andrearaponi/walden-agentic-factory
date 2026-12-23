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

# --- Items with and without a risk, through their steps (intent-and-reuse R3, R4) ---------
# Six more items of the walk. The commands and the line on risks are those of the roles and
# the plan, and the walk has none of its own to fall back on. A list of failures of its own:
# skill-discovery has criteria with the same numbers.
UNMET=""
# meets <criterion> <command ...>: a check of that criterion.
meets() {
  local criterion=$1 before=$FAILED; shift
  "$@"
  if [ "$FAILED" -gt "$before" ]; then UNMET="$UNMET $criterion"; fi
}
# orders <name> <bullet> <clause>: the bullet of the orchestrator's role has the clause.
orders() {
  case $2 in
    *"$3"*) pass "$1" ;;
    *) fail "$1" "the orchestrator's role does not say: $3" ;;
  esac
}
REQUIREMENTS_BULLET=$(grep '^- \*\*Requirements:\*\*' "$F/roles/orchestrator.md")
MAINTENANCE_BULLET=$(grep '^- \*\*Maintenance items:\*\*' "$F/roles/orchestrator.md")
ON_REQUIREMENTS=$(printf '%s\n' "$REQUIREMENTS_BULLET" | grep -o '`--on requirements`' | head -n 1 | tr -d '`')
RISKS=$(grep -o '`Risks: none;[^`]*`' "$F/PLAN.md" | head -n 1 | tr -d '`')
APPROVE=$(named spec 'approve <item>')
SPEC_CLOSE=$(named spec 'done')
READ=$(named reviewer 'review submit <item>' | sed "s|<round.json>|$SCRATCH/round.json|")
PROPOSE=$(named implementer 'done <item> --step preparation')
COMPARE=$(named implementer 'note <item> --section implementation --file')

# item <id> <name> <kind>: its worktree, $WT, and the item, added as the orchestrator adds it.
item() {
  local line
  if ! "$F/bin/factory" worktree add lib "$SCRATCH/checkout-lib" "$2" > "$SCRATCH/cmd.out" 2>&1; then
    fail "the worktree of $1" "$(cat "$SCRATCH/cmd.out")"; return
  fi
  WT="$F/wt/lib/$2"
  line=$ADD
  if [ "$3" = maintenance ]; then line=${line% --feature <feature>}; fi
  run "the orchestrator's command adds $1" t-orchestrator "$(printf '%s\n' "$line" |
    sed -e "s/<id>/$1/" -e "s/<name>/$2/g" -e "s/<feature>/$2/g" -e 's/<repo>/lib/g' -e 's/<title>/Title/' \
      -e "s/<kind>/$3/" -e 's/<source>/PLAN.md/')"
}
# hand <id> <agent> <step> [more words]: the orchestrator assigns the step.
hand() {
  run "the orchestrator assigns $3 of $1" t-orchestrator \
    "$(printf '%s\n' "$ASSIGN" | sed -e "s/<item>/$1/" -e "s/<agent>/$2/" -e "s/<step>/$3/")${4:+ $4}"
}
# written <name> <document> <sentence>: a document in review of the specification, committed.
written() {
  mkdir -p "$WT/.walden/specs/$1"
  printf '%s\n' "---" "status: in-review" "---" "$3" > "$WT/.walden/specs/$1/$2.md"
  tgit -C "$WT" add .walden; tgit -C "$WT" commit -q -m "$2: $3"
}
# closes <id> <step> <text>: the spec agent closes its step with the command of its role.
closes() {
  run "the spec agent closes $2 of $1" t-spec "$(printf '%s\n' "$SPEC_CLOSE" |
    sed -e "s/<item>/$1/" -e "s/<step>/$2/" -e "s/<sha>/$(sha)/" -e "s|<what the next reader needs>|$3|")"
}
# reads <id> <on> <closes> <all|none>: the reviewer's round 0, with a major or clean.
reads() {
  round_file 0 "$2" "$3" "$4"
  run "the reviewer's round 0 of the $2 of $1, findings: $4" t-reviewer "$(printf '%s\n' "$READ" | sed "s/<item>/$1/")"
}
# approve <id> <actor>: the role's approve command, on the requirements, from the worktree.
approve() {
  local line code here=$PWD
  line=$(printf '%s\n' "$APPROVE" | sed -e "s/<item>/$1/" -e 's/<phase>/requirements/')
  if [ -z "$line" ]; then echo "the role gives no approve command" > "$SCRATCH/cmd.out"; return 9; fi
  cd "$WT" || return 9
  # shellcheck disable=SC2086  # the line is words
  PATH="$SCRATCH/standin:$PATH" as "$2" $line
  code=$?
  cd "$here" || return 9
  return "$code"
}
# approved <name> <id> <actor>, and refused <name> <id>: the exit status of the approval.
approved() {
  if approve "$2" "$3"; then pass "$1"; else fail "$1" "$(cat "$SCRATCH/cmd.out")"; fi
}
refused() {
  if approve "$2" assistant; then fail "$1" "the approval passed" "$(cat "$SCRATCH/cmd.out")"
  elif grep -q 'found 0 blocker and 1 major' "$SCRATCH/cmd.out"; then pass "$1"
  else fail "$1" "refused for another reason" "$(cat "$SCRATCH/cmd.out")"; fi
}
# log_of <id> <approvals|rounds>: the approvals of an item in the log, each as the round that
# it names or "none", or the numbers of its rounds in the log.
log_of() {
  python3 -I - "$F/board/events.jsonl" "$1" "$2" <<'PY'
import json, sys
path, item, what = sys.argv[1:]
kind = {"approvals": "approval", "rounds": "review.round"}[what]
found = [json.loads(line) for line in open(path)]
found = [event for event in found if event["item"] == item and event["type"] == kind]
print(" ".join(str(event["seq"] if what == "rounds" else event["ref"] or "none") for event in found))
PY
}
last_round() { log_of "$1" rounds | awk '{ print $NF }'; }

printf 'What is asked: a harness. Risk: a new system of verification. Comparison: the heron runner does it.\n' > "$SCRATCH/proposal"
printf 'Comparison: the parser of the platform, or forty lines of the otter parser.\n' > "$SCRATCH/comparison"

# No risk: the requirements are closed with the line of the plan and approved in the design.
item A2 feat-clear feature
hand A2 t-spec requirements
written feat-clear requirements "The message says where the file is."
meets R4.AC2 expect_grep "the plan gives the line of a specification with no risk" '^Risks: none; [^ ]' <(echo "$RISKS")
meets R4.AC2 closes A2 requirements "$RISKS"
meets R4.AC2 whole "the board of the item has the line on risks" "$RISKS" "$F/board/A2-feat-clear.md"
meets R4.AC3 expect_eq "nothing is approved when the step is closed" "$(log_of A2 approvals)" ""
hand A2 t-spec design '--text "Approve the requirements first."'
meets R4.AC6 approved "the spec agent approves them in its step design, with no reading" A2 t-spec
meets R4.AC6 expect_eq "and the approval names no round" "$(log_of A2 approvals)" "none"

# A risk: no approval while a reading has a major, also on the corrected text.
item A3 feat-risk feature
hand A3 t-spec requirements
written feat-risk requirements "The report goes through the Acme SDK."
closes A3 requirements "Risks: a new dependency, the Acme SDK."
meets R4.AC5 orders "the role sends a risk to a reviewer before the approval" "$REQUIREMENTS_BULLET" \
  "With a risk or a doubt, yours or the writer's, assign \`round0\` with \`--on requirements\` to a reviewer, name the risk in \`--text\`, and ask for no approval before a round that found no blocker and no major."
meets R4.AC5 hand A3 t-reviewer round0 "$ON_REQUIREMENTS"
meets R4.AC5 reads A3 requirements "" all
meets R4.AC5 refused "a reading with a major refuses the approval" A3
hand A3 t-spec fixes
written feat-risk requirements "The report goes through the Acme SDK that the plan allows."
closes A3 fixes "The finding is corrected."
meets R4.AC5 refused "and on the corrected text too" A3
meets R4.AC5 hand A3 t-reviewer round0 "$ON_REQUIREMENTS"
meets R4.AC5 reads A3 requirements "0.1" none
meets R4.AC5 approved "a clean reading of it lets the approval pass" A3 assistant
meets R4.AC5 expect_eq "which names that reading" "$(log_of A3 approvals)" "$(last_round A3)"

# Approved too early: the late reading, fixes and a second approval.
item A4 feat-early feature
hand A4 t-spec requirements
written feat-early requirements "The export keeps the old text format."
closes A4 requirements "$RISKS"
approved "the requirements are approved without a reading" A4 assistant
meets R4.AC9 orders "the role gets the reading that was due before the next phase" "$REQUIREMENTS_BULLET" \
  "Requirements that were approved without a reading that was due get it before you assign the next phase."
meets R4.AC9 orders "and follows the last round, not the answer of the command" "$REQUIREMENTS_BULLET" \
  "The last round decides, also when \`bin/factory approve\` still answers \"approved\"."
meets R4.AC9 hand A4 t-reviewer round0 "$ON_REQUIREMENTS"
meets R4.AC9 reads A4 requirements "" all
meets R4.AC9 approved "after a late major, the command still answers at the commit of the approval" A4 assistant
meets R4.AC9 expect_grep "that it is approved" '^approved A4 ' "$SCRATCH/cmd.out"
meets R4.AC9 expect_eq "and appends no second approval" "$(log_of A4 approvals)" "none"
meets R4.AC9 hand A4 t-spec fixes
written feat-early requirements "The export may drop the old text format."
meets R4.AC9 closes A4 fixes "The finding is corrected."
meets R4.AC9 refused "the corrected text is refused" A4
meets R4.AC9 hand A4 t-reviewer round0 "$ON_REQUIREMENTS"
meets R4.AC9 reads A4 requirements "0.1" none
meets R4.AC9 approved "and approved a second time after a clean reading" A4 assistant
meets R4.AC9 expect_eq "the second approval names it" "$(log_of A4 approvals)" "none $(last_round A4)"

# A risk that appears at the design: the requirements are read, approved again, then design.
item A5 feat-late feature
hand A5 t-spec requirements
written feat-late requirements "The two ends exchange the state."
closes A5 requirements "$RISKS"
hand A5 t-spec design '--text "Approve the requirements first."'
approved "the requirements of an item with no risk are approved" A5 t-spec
written feat-late design "A protocol of our own carries the state."
meets R4.AC10 closes A5 design "A risk that the requirements did not state: a protocol built by hand."
meets R4.AC10 hand A5 t-reviewer round0 "--on design"
meets R4.AC10 reads A5 design "" all
meets R4.AC10 orders "the role takes a major that the round on the design found back to the requirements" "$REQUIREMENTS_BULLET" \
  "also one that a round on the design found"
meets R4.AC10 orders "and assigns design again after the new approval" "$REQUIREMENTS_BULLET" \
  "After a clean round on it get a new approval, then assign \`design\`, also when it was written already."
meets R4.AC10 hand A5 t-spec fixes
written feat-late requirements "The two ends exchange the state by a protocol of our own."
meets R4.AC10 closes A5 fixes "The requirements name the protocol."
meets R4.AC10 hand A5 t-reviewer round0 "$ON_REQUIREMENTS"
meets R4.AC10 reads A5 requirements "0.1" none
meets R4.AC10 approved "the requirements get a second approval" A5 assistant
meets R4.AC10 expect_eq "that names their reading" "$(log_of A5 approvals)" "none $(last_round A5)"
meets R4.AC10 hand A5 t-spec design
meets R4.AC10 closes A5 design "The design stands on the new requirements."
meets R4.AC10 hand A5 t-reviewer round0 "--on design"
meets R4.AC10 reads A5 design "" none

# Maintenance with a new part and no risk: the comparison goes on the board, with no reading.
item A6 maint-new maintenance
hand A6 t-implementer implementation
meets R3.AC1 run "the implementer's command writes the comparison" t-implementer \
  "$(printf '%s\n' "$COMPARE" | sed -e 's/<item>/A6/' -e "s|<comparison>|$SCRATCH/comparison|")"
meets R3.AC1 whole "the board of the item has the comparison" "forty lines of the otter parser" "$F/board/A6-maint-new.md"
meets R3.AC1 expect_eq "and no reading stood before the work" "$(log_of A6 rounds)" ""

# Maintenance with a risk: the proposal is read before anything is built.
item A7 maint-risk maintenance
meets R4.AC11 orders "the role has the proposal of a risky maintenance item read before it is built" "$MAINTENANCE_BULLET" \
  "assign \`preparation\` to the implementer, to write what is asked, the risk and the comparison and to build nothing; then \`round0\` with \`--on requirements\` to a reviewer. A blocker or a major goes back to the implementer as \`fixes\`"
meets R4.AC11 hand A7 t-implementer preparation
PROPOSAL=$(printf '%s\n' "$PROPOSE" | sed -e 's/<item>/A7/' -e "s|<comparison>|$SCRATCH/proposal|")
meets R4.AC11 run "the implementer's command closes preparation with the proposal" t-implementer "$PROPOSAL"
meets R4.AC11 whole "the board of the item has the proposal" "the heron runner does it" "$F/board/A7-maint-risk.md"
meets R4.AC11 hand A7 t-reviewer round0 "$ON_REQUIREMENTS"
meets R4.AC11 reads A7 requirements "" all
meets R4.AC11 hand A7 t-implementer fixes
meets R4.AC11 run "the implementer closes the fixes of the proposal" t-implementer "${PROPOSAL/--step preparation/--step fixes}"
meets R4.AC11 hand A7 t-reviewer round0 "$ON_REQUIREMENTS"
meets R4.AC11 reads A7 requirements "0.1" none
meets R4.AC11 hand A7 t-implementer implementation

for criterion in R3.AC1 R4.AC2 R4.AC3 R4.AC5 R4.AC6 R4.AC9 R4.AC10 R4.AC11; do
  case " $UNMET " in
    *" $criterion "*) fail "criterion holds (intent-and-reuse $criterion)" "a check of it failed" ;;
    *) pass "criterion holds (intent-and-reuse $criterion)" ;;
  esac
done

# --- A defect that comes back, through its round (review-convergence R1-R4) ----------------
# Two more items of the walk whose second round goes back to their first: one with no
# specification and one with. The form and the commands are those that the roles show, and
# the walk has none of its own to fall back on. A list of failures of its own: other features
# have criteria with the same numbers.
UNHELD=""
# holds <criterion> <command ...>: a check of that criterion.
holds() {
  local criterion=$1 before=$FAILED; shift
  "$@"
  if [ "$FAILED" -gt "$before" ]; then UNHELD="$UNHELD $criterion"; fi
}
GOES_BACK=$(grep '^\*\*A finding that goes back to an earlier one\*\*' "$F/roles/reviewer.md")
STILL_OPEN=$(printf '%s\n' "$GOES_BACK" | grep -o '`still open: [^`]*`' | head -n 1 | tr -d '`')
# titled <item> <round> <on> <closes> <title>: the round file of the role, with one major so
# titled, given to the reviewer's command. Its output is in cmd.out.
titled() {
  local line
  round_file "$2" "$3" "$4" all
  python3 -I - "$SCRATCH/round.json" "$5" <<'PY'
import json, sys
path, title = sys.argv[1:]
with open(path) as f:
    d = json.load(f)
d["findings"][0]["title"] = title
with open(path, "w") as f:
    json.dump(d, f)
PY
  line=$(printf '%s\n' "$READ" | sed "s/<item>/$1/")
  if [ -z "$line" ]; then echo "the role gives no review submit command" > "$SCRATCH/cmd.out"; return 9; fi
  eval "as t-reviewer $line"
}
# submitted <name> <item> <round> <closes> <title>: the round is taken.
submitted() {
  local name=$1; shift
  if titled "$@"; then pass "$name"; else fail "$name" "$(cat "$SCRATCH/cmd.out")"; fi
}
# fix <item> <step>: the implementer commits its work and closes the step.
fix() {
  echo "$2 of $1" >> "$WT/README"; tgit -C "$WT" commit -q -a -m "$2 of $1"
  run "the implementer closes $2 of $1" t-implementer "$(named implementer 'done <item> --step implementation' |
    sed -e "s/<item>/$1/" -e "s/--step implementation/--step $2/" -e 's/<repo>/lib/' -e "s/<sha>/$(sha)/" -e "s|<record>|$SCRATCH/record|")"
}
# loops <name> <line> <count>: how often status shows the line, in its text and in its JSON.
loops() {
  live_status
  data
  expect_eq "$1, in the text" "$(grep -c -F -x "  ! $2" "$SCRATCH/status.out")" "$3"
  expect_eq "$1, in the JSON" "$(json "d['attention'].count('$2')")" "$3"
}

# says <name> <line> <clause>: a line of a text of the round has the clause.
says() {
  case $2 in
    *"$3"*) pass "$1" ;;
    *) fail "$1" "the text does not say: $3" ;;
  esac
}
# stands <name> <item> <step> <holder>: what status says of the item after a hand-off.
stands() {
  data
  expect_eq "$1" "$(json "[[i['step'], i['holder']] for i in d['items'] if i['item'] == '$2']")" "[[\"$3\", \"$4\"]]"
}
# diagnosed <item> <agent> <role> <text>: the step reproduction is closed with the command of
# the agent's role, and the board has its record.
diagnosed() {
  local line
  printf '%s\n' "$4" > "$SCRATCH/diagnosis"
  line=$(named "$3" 'done <item> --step reproduction' |
    sed -e "s/<item>/$1/" -e 's/<repo>/lib/' -e "s/<sha>/$(sha)/" -e "s|<record>|$SCRATCH/diagnosis|")
  run "$2 closes the diagnosis of $1" "$2" "$line"
  whole "the board of $1 has the diagnosis of $2" "$4" "$F/board/$1-$(basename "$WT").md"
}
WHO_MAY=$(grep '^- \*\*Who may diagnose:\*\*' "$F/PLAN.md")
OBJECTION=$(grep '^  1\. \*\*An objection comes first\.\*\*' "$F/PLAN.md")
OVER=$(grep '^- \*\*A repeat is over\*\*' "$F/PLAN.md")
COMES_BACK=$(grep '^- \*\*A defect that comes back\*\*' "$F/roles/orchestrator.md")
WHO_GIVES=$(grep '^- \*\*Who gives the diagnosis:\*\*' "$F/roles/orchestrator.md")
# The second reviewer that the hand-offs need: a row made from the one of the first.
awk -F '\t' -v OFS='\t' '{ print } $1 == "t-reviewer" { $1 = "t-reviewer2"; second = $0 } END { print second }' \
  "$F/team.tsv" > "$SCRATCH/team.loop" && cp "$SCRATCH/team.loop" "$F/team.tsv"
if ! "$F/bin/factory" agents add t-reviewer2 > "$SCRATCH/start.out" 2>&1; then
  fail "bind the second reviewer to Core" "$(cat "$SCRATCH/start.out")"; finish
fi

item A8 maint-loop maintenance
hand A8 t-implementer implementation
fix A8 implementation
hand A8 t-reviewer review
submitted "a first round with a major" A8 1 code "" "the total is wrong"
LOOP='A8: open findings go back to an earlier one: 2.1 (still open: 1.1)'
holds R2.AC1 loops "a first finding gives no line" "$LOOP" 0
hand A8 t-implementer fixes
fix A8 fixes
hand A8 t-reviewer review
holds R1.AC3 expect_eq "the reviewer's role shows the form of a defect that is still open" "$STILL_OPEN" "still open: 1.1"
cp "$F/board/events.jsonl" "$SCRATCH/events.before"
titled A8 2 code "1.1" "${STILL_OPEN/1.1/9.9} the total is still wrong"
holds R1.AC3 expect_eq "an id that the item does not have is refused" "$?" "1"
holds R1.AC3 expect_grep "with what stands in its place" \
  'findings\[0\]\.title: after "still open:" stands "9\.9", which is not the id of an earlier finding of A8$' "$SCRATCH/cmd.out"
holds R1.AC3 expect_grep "and the command that shows the item" '^next: factory show A8$' "$SCRATCH/cmd.out"
holds R1.AC3 expect_eq "and the log is as it was" "$(cmp -s "$F/board/events.jsonl" "$SCRATCH/events.before" && echo same)" "same"
holds R1.AC3 submitted "with the right id it is accepted" A8 2 code "1.1" "${STILL_OPEN/1.1/1.1} the total is still wrong"
holds R2.AC1 loops "status names the finding that is still open" "$LOOP" 1

# Somebody who corrected nothing says why before the next correction.
holds R3.AC3 says "the plan says who may diagnose" "$WHO_MAY" \
  "an agent that corrected nothing in the chain, unless the latest diagnosis there is a failed one of its own."
holds R3.AC3 says "and the orchestrator's role whom to ask, one of another item too" "$WHO_GIVES" \
  "assign that step to another reviewer that may, or else to an implementer that may, also one of another item."
holds R3.AC3 hand A8 t-reviewer2 reproduction '--text "The chain of 2.1."'
holds R3.AC3 stands "a second reviewer holds the diagnosis" A8 reproduction t-reviewer2
holds R3.AC3 diagnosed A8 t-reviewer2 reviewer "The fix assumed one currency; with two the total differs; it does, heron."

# The owner that finds it wrong says so, and somebody else judges the observation.
holds R3.AC5 says "the plan has the objection first" "$OBJECTION" \
  "says so with an observation, and corrects nothing on that chain. Another agent that may diagnose says whether the observation holds"
holds R3.AC5 says "and the orchestrator's role whom it asks then" "$WHO_GIVES" \
  "When the owner ends as blocked because it finds the diagnosis wrong, assign \`reproduction\` to another reviewer or implementer that may diagnose"
holds R3.AC5 hand A8 t-implementer fixes
holds R3.AC5 stands "the implementer holds the fixes" A8 implementation t-implementer
printf 'With one currency the total differs too.\n' > "$SCRATCH/observation"
holds R3.AC5 run "the implementer's command says that it finds the diagnosis wrong" t-implementer \
  "$(named implementer 'blocked <item> --reason "the diagnosis' | sed -e 's/<item>/A8/' -e 's/<id>/2.1/' \
    -e "s|<your observation>|$SCRATCH/observation|")"
holds R3.AC5 whole "the board of the item has that" "BLOCKED A8 the diagnosis of 2.1 is wrong" "$F/board/A8-maint-loop.md"
holds R3.AC5 hand A8 t-reviewer reproduction '--text "Does the observation on 2.1 hold?"'
holds R3.AC5 stands "another agent says whether it holds" A8 reproduction t-reviewer
holds R3.AC5 diagnosed A8 t-reviewer reviewer "It does not hold: the one currency case passes, otter."
holds R3.AC5 hand A8 t-implementer fixes
holds R3.AC5 stands "the correction is handed out again" A8 implementation t-implementer
holds R3.AC5 fix A8 fixes

holds R2.AC3 run "the orchestrator's command asks for the merge of it" t-orchestrator \
  "$(named orchestrator 'merge request' | sed 's/<item>/A8/')"
data
holds R2.AC3 expect_eq "the item is ready" "$(json '[i["step"] for i in d["items"] if i["item"] == "A8"]')" '["ready"]'
holds R2.AC3 loops "and the line stays" "$LOOP" 1

# A repeated major is left only on an answer of the operator.
holds R4.AC2 says "the plan asks for that answer" "$OVER" \
  "A blocker or a major is left only on an answer of the operator that names what stays broken"
holds R4.AC2 says "and the orchestrator's role for the command with it" "$COMES_BACK" "Leave a repeated blocker or major only with"
printf '%s\n' "$QUESTION_JSON" | sed -e 's/<the question>/leave 2.1, and the total stays wrong for two currencies?/' \
  -e 's/<…>/so/g' -e 's/<why>/no other fix is left/' -e 's/<even when small>/a wrong total/' -e 's/<who waits>/nobody/' \
  > "$SCRATCH/loop-question.json"
holds R4.AC2 run "the orchestrator's command asks what stays broken" t-orchestrator \
  "$(named orchestrator 'ask --file' | sed -e "s|<question.json>|$SCRATCH/loop-question.json|" -e 's/<id>/A8/')"
data
NUMBER=$(json '[q["number"] for q in d["waiting"]["blocking"] if q["item"] == "A8"][0]')
holds R4.AC2 run "the assistant records the operator's answer" assistant \
  "answer $NUMBER --text \"leave it, the total stays wrong\" --by operator"
holds R4.AC2 run "the orchestrator's command leaves the finding with its number" t-orchestrator \
  "$(named orchestrator 'finding leave' | sed -e 's/<item>/A8/' -e 's/<id>/2.1/' -e 's/<why>/the operator accepts it/' -e "s/<n>/$NUMBER/")"
holds R4.AC2 expect_eq "the log has the number of the question" "$(python3 -I - "$F/board/events.jsonl" <<'PY'
import json, sys
left = [json.loads(line) for line in open(sys.argv[1])]
print(" ".join(str(e["data"].get("question", "none")) for e in left if e["type"] == "finding.left" and e["item"] == "A8"))
PY
)" "$NUMBER"
holds R4.AC2 loops "and the line of status goes" "$LOOP" 0

# A specification: the implementer, who wrote none of it, says why.
item A9 feat-loop feature
hand A9 t-spec requirements
written feat-loop requirements "The total is in one currency."
closes A9 requirements "$RISKS"
hand A9 t-reviewer round0 "$ON_REQUIREMENTS"
submitted "a round 0 with a major" A9 0 requirements "" "the total has no currency"
hand A9 t-spec fixes
written feat-loop requirements "The total is in the currency of the report."
closes A9 fixes "The finding is corrected."
hand A9 t-reviewer round0 "$ON_REQUIREMENTS"
submitted "a second round 0 that goes back to it" A9 0 requirements "0.1" "${STILL_OPEN/1.1/0.1} the total has no currency"
holds R3.AC3 hand A9 t-implementer reproduction '--text "The chain of 0.2."'
holds R3.AC3 stands "an implementer that wrote none of it holds the diagnosis" A9 reproduction t-implementer
holds R3.AC3 diagnosed A9 t-implementer implementer "The fix assumed one report; with two reports the total differs; it does, lynx."
holds R3.AC3 hand A9 t-spec fixes
holds R3.AC3 stands "and the correction goes back to the spec agent" A9 spec t-spec

for criterion in R1.AC3 R2.AC1 R2.AC3 R3.AC3 R3.AC5 R4.AC2; do
  case " $UNHELD " in
    *" $criterion "*) fail "criterion holds (review-convergence $criterion)" "a check of it failed" ;;
    *) pass "criterion holds (review-convergence $criterion)" ;;
  esac
done

finish
