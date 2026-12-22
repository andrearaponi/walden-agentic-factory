#!/usr/bin/env bash
# intent.test.sh — tests/lint.sh sees a role or the plan that lost its way to the list of
# risks, and a sentence of the old rule that came back. Each case breaks one new copy of
# the tree in one way. The Go tests of internal/setup hold what the texts say.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"
scratch
ensure_factory_bin
TREE="$SCRATCH/tree"
CHECK="the way to the list of risks"
PLAN=assets/factory/PLAN.md

# broken <name> <file that the case edited> <line that the check prints>
broken() {
  if cmp -s "$TREE/$2" "$SKILL/$2"; then fail "$1" "the edit changed nothing in $2"
  elif lint; then fail "$1" "the lint passed"
  elif ! grep -q -F -- "FAIL  $CHECK" "$SCRATCH/lint.out"; then
    fail "$1" "the lint failed, but not on: $CHECK" "$(grep '^FAIL' "$SCRATCH/lint.out")"
  elif ! grep -q -F -- "$3" "$SCRATCH/lint.out"; then
    fail "$1" "no line: $3" "$(grep -A 6 "^FAIL  $CHECK" "$SCRATCH/lint.out")"
  else pass "$1"; fi
}

# edit <file of the copy> <sed expression>
edit() { sed "$2" "$TREE/$1" > "$TREE/edited" && mv "$TREE/edited" "$TREE/$1"; }

copy
if lint; then pass "the lint passes on the unbroken copy"
else fail "the lint passes on the unbroken copy" "$(grep -A 6 '^FAIL' "$SCRATCH/lint.out")"; fi
expect_grep "the check counts nine risks" "^ok    the roles and the plan lead to one list of 9 risks$" "$SCRATCH/lint.out"

for role in spec orchestrator reviewer implementer; do
  file=assets/factory/roles/$role.md
  copy; edit "$file" 's/PLAN.md, "Risks"/PLAN.md/g'
  broken "the role of the $role without its way is caught" "$file" "$file: no way to the list of risks"
done
copy; edit "$PLAN" 's/"Risks"/"Dangers"/g'
broken "a plan without its way is caught" "$PLAN" "$PLAN: no way to the list of risks"

copy; edit "$PLAN" 's/^### Risks$/### Dangers/'
broken "a plan without the list is caught" "$PLAN" "$PLAN: no list of risks under \"Risks\""

# old <file> <sentence>: the sentence is back in the file that had it.
old() {
  copy; printf '\n%s.\n' "$2" >> "$TREE/$1"
  broken "back in ${1##*/}: $2" "$1" "$1: the old rule: $2"
}
old assets/factory/roles/spec.md "approved as soon as they are in review"
old assets/factory/roles/spec.md "Open the review, and approve when the approval is yours"
old assets/factory/roles/orchestrator.md "The requirements need no reading"
old assets/factory/roles/orchestrator.md "straight to an implementer, then to the reviewer"
old assets/factory/roles/implementer.md "Implement and test directly, with no specification and no Walden step"
old "$PLAN" "The requirements are approved when they are in review"
old "$PLAN" "No specification: an implementer, then the reviewer"
# Split over two lines, it is the same sentence.
copy; printf '\nIt goes to an implementer,\nand then to the reviewer.\n' >> "$TREE/README.md"
broken "back in README.md on two lines: the path of maintenance work" README.md \
  "README.md: the old rule: It goes to an implementer, and then to the reviewer"

if [ "$FAILED" -eq 0 ]; then pass "criterion holds (intent-and-reuse R5.AC2)"; fi
finish
