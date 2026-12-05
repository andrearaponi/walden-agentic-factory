#!/usr/bin/env bash
# shellcheck disable=SC2016  # the backticks in the lines are those a document would have
# preflight.test.sh — what bin/preflight-delivery.sh refuses: a head that names the machine
# or the factory in a tracked file, a worktree that is not its head, and Walden evidence
# that is stale. Walden is a stand-in here: the test needs no walden, and runs no proof.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"
new_factory
if ! new_repo app feat-a; then fail "a worktree for the item"; finish; fi
APP=$WT

preflight() { "$F/bin/preflight-delivery.sh" "$@" > "$SCRATCH/preflight.out" 2>&1; }
# write <file> <line>: a tracked file of the worktree with that line, committed.
write() {
  mkdir -p "$(dirname "$APP/$1")"
  printf '%s\n' "$2" > "$APP/$1"
  tgit -C "$APP" add "$1"; tgit -C "$APP" commit -q -m "write $1"
}
# drop <file>: the file leaves the head.
drop() { tgit -C "$APP" rm -q "$1"; tgit -C "$APP" commit -q -m "drop $1"; }
me=${USER:-$(id -un)}

# --- A head that names nothing ------------------------------------------------------------

preflight "$APP"
expect_eq "a clean head with no local path passes" "$?" "0"
expect_grep "and says how far it looked" "@ $(git -C "$APP" rev-parse --short HEAD): no local path in [0-9]+ tracked files; the evidence was not checked" "$SCRATCH/preflight.out"

# Paths of other people are examples, and a repository writes them freely.
write docs/running.md 'The socket is at `/home/herdr/.config/herdr/herdr.sock`, or `/Users/you/herdr.sock` on a Mac.'
preflight "$APP"
expect_eq "a home folder of somebody else is an example, not a leak" "$?" "0"

# --- Paths of this machine and of this factory ---------------------------------------------

write spec.md "The proofs run through \`$HOME/dev/tool.sh\` on this machine."
preflight "$APP"
expect_eq "the home folder of whoever runs it is refused" "$?" "1"
expect_grep "with the file and the line" '^  spec\.md:1:' "$SCRATCH/preflight.out"
expect_grep "and a closing line that says so" "REFUSED, 1 finding" "$SCRATCH/preflight.out"
drop spec.md

write spec.md "Set HF_DIR=$F/tmp/e2e before the run."
preflight "$APP"
expect_eq "the path of the factory folder is refused" "$?" "1"
drop spec.md

write spec.md "The logs are in ../$(basename "$F")/tmp/logs."
preflight "$APP"
expect_eq "the name of the factory folder in a path is refused" "$?" "1"
drop spec.md

write spec.md "On the other machine the checkout is in /home/$me/src."
preflight "$APP"
expect_eq "the user's name under /home is refused" "$?" "1"
drop spec.md

write spec.md 'Complete the task through `bin/with-lock.sh e2e` around `walden task complete`.'
preflight "$APP"
expect_eq "a script of the factory's bin/ is refused" "$?" "1"
expect_grep "and the line is shown" 'bin/with-lock\.sh e2e' "$SCRATCH/preflight.out"
write bin/with-lock.sh '#!/bin/sh'
preflight "$APP"
expect_eq "unless the repository tracks a file of that name: then it is its own" "$?" "0"
drop bin/with-lock.sh; drop spec.md

write spec.md 'The combined-with-lock.sh helper and sbin/with-lock.sh.old are other names.'
preflight "$APP"
expect_eq "a longer name that only contains a script's name passes" "$?" "0"
drop spec.md

# The skill that makes factories documents its own scripts/<name> as bin/<name>: the name that
# the script has in a factory. It is the repository that tracks scripts/factory-init.sh.
write spec.md 'Complete the task through `bin/with-lock.sh e2e` around `walden task complete`.'
write scripts/with-lock.sh '#!/bin/sh'
preflight "$APP"
expect_eq "a scripts/ folder alone does not make a repository the skill" "$?" "1"
write scripts/factory-init.sh '#!/bin/sh'
preflight "$APP"
expect_eq "in the skill, bin/<name> names the script that it tracks as scripts/<name>" "$?" "0"
write other.md 'Then `bin/wait.py 60`.'
preflight "$APP"
expect_eq "a script of the factory that the skill does not track is still refused" "$?" "1"
expect_grep "and only its line is shown" 'REFUSED local paths: 1 line' "$SCRATCH/preflight.out"
drop other.md
write other.md "The lock was taken with $F/bin/with-lock.sh on this machine."
preflight "$APP"
expect_eq "in the skill too, a script named by the path of the factory is refused" "$?" "1"
drop other.md
drop spec.md; drop scripts/with-lock.sh; drop scripts/factory-init.sh

# --- This repository passes its own check --------------------------------------------------------
# A copy of the tracked files of the tree under test, as a head, checked by a factory made from
# it. The factory has a name that no document uses: the check also searches for that name.

if git -C "$SKILL" ls-files --error-unmatch scripts/preflight-delivery.sh > /dev/null 2>&1; then
  SELF="$SCRATCH/self"; OWN="$SCRATCH/factory-for-the-self-check"
  mkdir -p "$SELF"
  git -C "$SKILL" ls-files | while IFS= read -r file; do
    mkdir -p "$SELF/$(dirname "$file")"
    cp -p "$SKILL/$file" "$SELF/$file"
  done
  git init -q -b main "$SELF"
  tgit -C "$SELF" add -A -f
  tgit -C "$SELF" commit -q -m "the tracked files of the tree under test"
  "$SKILL/scripts/factory-init.sh" "$OWN" --name "self check" --prefix c > /dev/null 2>&1
  own_preflight() { "$OWN/bin/preflight-delivery.sh" "$SELF" > "$SCRATCH/preflight.out" 2>&1; }

  expect_grep "the documents of this repository name scripts of a factory's bin/" 'bin/with-lock\.sh' "$SELF/SKILL.md"
  own_preflight
  expect_eq "this repository passes the check of a factory" "$?" "0"
  printf 'The proof was run from %s/dev/tool.sh.\n' "$HOME" > "$SELF/leak.md"
  tgit -C "$SELF" add leak.md; tgit -C "$SELF" commit -q -m "a home path"
  own_preflight
  expect_eq "and with a real home path in it, it is refused" "$?" "1"
  expect_grep "for that line" '^  leak\.md:1:' "$SCRATCH/preflight.out"
  expect_grep "and for no other" 'REFUSED local paths: 1 line' "$SCRATCH/preflight.out"
else
  printf 'skip  the tree under test is not a git repository: it cannot be checked as a head\n'
fi

# --- The head is what is delivered ----------------------------------------------------------

echo "not committed" >> "$APP/README"
preflight "$APP"
expect_eq "a tracked file that differs from the head is refused" "$?" "1"
expect_grep "as uncommitted" '^REFUSED uncommitted: 1 path' "$SCRATCH/preflight.out"
git -C "$APP" checkout -q -- README
echo "left by a run" > "$APP/left-behind.log"
preflight "$APP"
expect_eq "an untracked file is refused too: Walden counts it as a change" "$?" "1"
rm -f "$APP/left-behind.log"

# --- Walden evidence, with a stand-in for walden ----------------------------------------------
# It records its arguments, prints the answer of the test and exits with the status given.

BIN="$SCRATCH/standin"; mkdir -p "$BIN"
cat > "$BIN/walden" <<'EOF'
#!/bin/sh
printf '%s\n' "$*" >> "$WALDEN_CALLS"
cat "$WALDEN_ANSWER"
exit "$WALDEN_STATUS"
EOF
chmod +x "$BIN/walden"
export WALDEN_CALLS="$SCRATCH/walden.calls" WALDEN_ANSWER="$SCRATCH/walden.answer" WALDEN_STATUS=0
with_walden() { : > "$WALDEN_CALLS"; PATH="$BIN:$PATH" preflight "$@"; }

with_walden "$APP" --all
expect_eq "--all in a repository without Walden features passes" "$?" "0"
expect_grep "and says that there is none" 'no Walden feature in this repository' "$SCRATCH/preflight.out"
expect_eq "without asking walden" "$(wc -l < "$WALDEN_CALLS" | tr -d ' ')" "0"

write .walden/specs/feat-a/tasks.md "tasks"
write .walden/evidence/feat-a.json '{"evidence": 1}'
evidence=$(git -C "$APP" rev-parse --short HEAD)

printf '%s\n' "Summary: RELEASABLE — 1 feature(s) certified [feature: feat-a]" "- feat-a: chain=pass validation=pass decisions=pass evidence=pass" "- worktree: clean" > "$WALDEN_ANSWER"
with_walden "$APP" feat-a
expect_eq "a feature that walden certifies passes" "$?" "0"
expect_eq "walden was asked for that feature" "$(cat "$WALDEN_CALLS")" "release check feat-a"
expect_grep "and the closing line names it" 'walden release check: RELEASABLE for feat-a$' "$SCRATCH/preflight.out"
with_walden "$APP" --all
expect_eq "--all asks walden for the whole repository" "$(cat "$WALDEN_CALLS")" "release check"

# A commit after the evidence, of a document only: every proof is stale.
write docs/running.md "A sentence corrected after the evidence was committed."
printf '%s\n' "Summary: NOT RELEASABLE — 7 blocker(s) [feature: feat-a]" "- feat-a: chain=pass validation=pass decisions=pass evidence=FAIL" \
  "  - 1.1: stale-code [binding=current code=stale execution=supported]" "- worktree: clean" > "$WALDEN_ANSWER"
WALDEN_STATUS=1 with_walden "$APP" feat-a
expect_eq "evidence that walden calls stale is refused" "$?" "1"
expect_grep "with walden's summary" '^REFUSED evidence: walden release check feat-a: NOT RELEASABLE — 7 blocker' "$SCRATCH/preflight.out"
expect_grep "and with what was committed after the evidence" "^  feat-a: its evidence is of $evidence; 1 commit\(s\) after it changed 1 file\(s\): docs/running\.md" "$SCRATCH/preflight.out"
expect_grep "and with the order that avoids it" 'Evidence is the last commit of a head' "$SCRATCH/preflight.out"

printf '%s\n' "Error: feature not found: feat-z" > "$WALDEN_ANSWER"
WALDEN_STATUS=1 with_walden "$APP" feat-z
expect_eq "a feature that walden does not know is refused" "$?" "1"
expect_grep "with what walden said" 'feature not found: feat-z' "$SCRATCH/preflight.out"

# --- The factory's own checks ----------------------------------------------------------------
# A product has rules of its own about what may be delivered. A check of the factory holds
# one of them without a change to this script, which comes from the skill.

# check <name> <line> ...: checks/<name>.delivery.sh with those lines.
check() { local name=$1; shift; mkdir -p "$F/checks"; printf '%s\n' "$@" > "$F/checks/$name.delivery.sh"; }
printf '%s\n' "Summary: RELEASABLE — 1 feature(s) certified [feature: feat-a]" "- feat-a: chain=pass validation=pass decisions=pass evidence=pass" > "$WALDEN_ANSWER"

preflight "$APP"
expect_eq "a factory with no check of its own: the head passes as before" "$?" "0"
expect_no_grep "and the closing line names none" 'checks of this factory' "$SCRATCH/preflight.out"
check passes 'exit 0'
preflight "$APP"
expect_eq "a check that finds nothing lets the head pass" "$?" "0"
expect_grep "and the closing line names it" 'checks of this factory: passes$' "$SCRATCH/preflight.out"
# shellcheck disable=SC2016  # the expressions are the check's own
check where 'echo "$ROOT|$(pwd -P)|$*"' 'exit 1'
with_walden "$APP" feat-a
expect_eq "a check that ends with 1 refuses the head" "$?" "1"
expect_grep "it runs in the worktree, with ROOT and the arguments of the call" "^REFUSED where: $F\|$APP\|feat-a\$" "$SCRATCH/preflight.out"
rm "$F/checks/where.delivery.sh"
check by-hand 'echo "dist/app.js was edited by hand"' 'echo "Change its source and build again."' 'exit 1'
preflight "$APP"
expect_grep "the first line that a check printed is the reason" '^REFUSED by-hand: dist/app\.js was edited by hand$' "$SCRATCH/preflight.out"
expect_grep "the rest follows it" '^  Change its source and build again\.$' "$SCRATCH/preflight.out"
expect_grep "and the closing line counts the refusal" 'REFUSED, 1 finding' "$SCRATCH/preflight.out"
check by-hand 'exit 1'
preflight "$APP"
expect_grep "a refusal without a reason says that it has none" '^REFUSED by-hand: this check of the factory refused the head, and printed no reason$' "$SCRATCH/preflight.out"
rm "$F/checks/by-hand.delivery.sh"

# A check that could not check is not a check that passed.
check broken 'echo "no such tool" >&2' 'exit 7'
preflight "$APP"
expect_eq "a check that ends with another status could not check, and neither could this" "$?" "2"
expect_grep "it says which check, and its status" 'the check broken of this factory could not check: it ended with status 7' "$SCRATCH/preflight.out"
expect_grep "with what the check printed" '^  no such tool$' "$SCRATCH/preflight.out"
expect_grep "and the closing line is not a pass" 'not checked\. Fix in checks/ of the factory: broken$' "$SCRATCH/preflight.out"
check refuses 'echo "no"' 'exit 1'
preflight "$APP"
expect_eq "a refusal stays a refusal next to a check that could not check" "$?" "1"
rm -f "$F/checks/"*.delivery.sh
for status in 2 126; do
  check odd "exit $status"
  preflight "$APP"
  expect_eq "status $status is not a refusal: the check could not check" "$?" "2"
done
check odd 'no-such-command-of-this-test'
preflight "$APP"
expect_eq "nor is the status of a command that is not there" "$?" "2"
rm -f "$F/checks/"*.delivery.sh
# A check that is not there to run did not pass.
ln -s "$F/checks/nowhere" "$F/checks/gone.delivery.sh"
preflight "$APP"
expect_eq "a check that is a link to nowhere did not check, and neither could this" "$?" "2"
expect_grep "it is said" 'checks/gone\.delivery\.sh of this factory is not a file' "$SCRATCH/preflight.out"
expect_grep "and the closing line names it" 'not checked\. Fix in checks/ of the factory: gone$' "$SCRATCH/preflight.out"
rm -f "$F/checks/gone.delivery.sh"

# What a check is given, and what is shown of what it prints.
# shellcheck disable=SC2016  # the expressions are the check's own
check given 'echo "given: $*"' 'exit 1'
with_walden "$APP" --all
expect_grep "a check gets --all when the call has it" '^REFUSED given: given: --all$' "$SCRATCH/preflight.out"
check given 'echo "the reason, on standard error" >&2' 'exit 1'
preflight "$APP"
expect_grep "what a check writes to its standard error can be the reason" '^REFUSED given: the reason, on standard error$' "$SCRATCH/preflight.out"
# shellcheck disable=SC2016  # the expressions are the check's own
check given 'n=0; while [ $n -lt 15 ]; do n=$((n + 1)); echo "line $n"; done' 'exit 1'
preflight "$APP"
expect_grep "eleven lines follow the reason" '^  line 12$' "$SCRATCH/preflight.out"
expect_no_grep "and no more" '^  line 13$' "$SCRATCH/preflight.out"
expect_grep "the lines that are not shown are counted" '^  and 3 more line\(s\), which are not shown$' "$SCRATCH/preflight.out"
check given 'printf "%0400d\n" 7' 'exit 1'
preflight "$APP"
expect_eq "a reason is cut at 300 characters" "$(grep '^REFUSED given: ' "$SCRATCH/preflight.out" | tr -cd '0' | wc -c | tr -d ' ')" "300"
check given 'printf "the reason\ncaf\351\n\033[31mred\033[0m\n"' 'exit 1'
preflight "$APP"
expect_grep "a byte that is not UTF-8 in a line does not stop the lines after it" '^  \[31mred\[0m$' "$SCRATCH/preflight.out"
expect_grep "and the closing line is a line of its own" '^preflight-delivery: .* REFUSED, 1 finding' "$SCRATCH/preflight.out"
rm -f "$F/checks/"*.delivery.sh

# A check has nothing to read: one that reads takes nothing from the checks after it.
check a-reads 'cat > /dev/null'
check b-refuses 'echo "no"' 'exit 1'
preflight "$APP"
expect_eq "the check after one that reads its standard input still runs" "$?" "1"
rm -f "$F/checks/"*.delivery.sh
# shellcheck disable=SC2016  # the expressions are the check's own
check leaves 'sleep 60 & echo $! > "$ROOT/tmp/left.pid"'
began=$(date +%s)
preflight "$APP"
code=$?; took=$(( $(date +%s) - began ))
expect_eq "a check that left a process behind has passed" "$code" "0"
if [ "$took" -lt 30 ]; then pass "and the process is not waited for"
else fail "and the process is not waited for" "it took $took seconds"; fi
kill "$(cat "$F/tmp/left.pid" 2> /dev/null)" 2> /dev/null
rm -f "$F/checks/"*.delivery.sh "$F/tmp/left.pid"
# Only a file that ends with .delivery.sh is a delivery check, and they run in one order.
printf '%s\n' 'echo "a status check ran"' 'exit 1' > "$F/checks/lockfile.status.sh"
check gamma 'exit 0'
check Beta 'exit 0'
check alpha 'exit 0'
preflight "$APP"
expect_eq "a status check is not run as a delivery check" "$?" "0"
expect_grep "the checks run in the order of the C locale" 'checks of this factory: Beta alpha gamma$' "$SCRATCH/preflight.out"
rm -f "$F/checks/"*.delivery.sh "$F/checks/lockfile.status.sh"

# The example of checks/README.md, run as it is written.
# example <file>: the code block that follows `checks/<file>`: in the README of the factory.
example() {
  awk -v title="\`checks/$1\`:" '
    $0 == title { wanted = 1; next }
    wanted && /^```bash$/ { inside = 1; next }
    inside && /^```$/ { exit }
    inside { print }' "$F/checks/README.md"
}
example generated.delivery.sh > "$F/checks/generated.delivery.sh"
expect_grep "the README has a delivery check to copy" 'dist/' "$F/checks/generated.delivery.sh"
preflight "$APP"
expect_eq "the example: a head that leaves dist/ alone passes" "$?" "0"
write dist/app.js "built by hand"
preflight "$APP"
expect_eq "the example: a head that changes dist/ is refused" "$?" "1"
expect_grep "the example: with the files that changed" '^REFUSED generated: generated files changed: dist/app\.js' "$SCRATCH/preflight.out"
drop dist/app.js
rm -f "$F/checks/generated.delivery.sh"

# --- What it cannot check -------------------------------------------------------------------

with_walden "$APP" feat-a --all
expect_eq "features and --all together are a mistake of the caller" "$?" "2"
preflight "$SCRATCH"
expect_eq "a folder outside git cannot be checked" "$?" "2"
preflight
expect_eq "no argument prints the usage" "$?" "2"
expect_grep "of the script" 'preflight-delivery.sh <worktree>' "$SCRATCH/preflight.out"
# Only git and the system's tools in PATH: no walden.
mkdir -p "$SCRATCH/gitonly"; ln -s "$(command -v git)" "$SCRATCH/gitonly/git"
PATH="$SCRATCH/gitonly:/usr/bin:/bin" preflight "$APP" feat-a
expect_eq "without walden the evidence cannot be checked, and it says so" "$?" "2"
expect_grep "in one line" 'no walden in PATH' "$SCRATCH/preflight.out"

finish
