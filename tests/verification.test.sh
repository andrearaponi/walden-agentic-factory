#!/usr/bin/env bash
# verification.test.sh — tests/lint.sh sees a role or the list of risks that lost its way to
# how an item is proven, and a text that is gone. Each case breaks one new copy of the tree
# in one way. The Go tests of internal/setup hold what the texts say.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"
scratch
ensure_factory_bin
TREE="$SCRATCH/tree"
CHECK="the way to how an item is proven"
PASSES="the roles and the list of risks lead to how an item is proven"
PLAN=assets/factory/PLAN.md
TEXT=assets/factory/skills/verification-design/SKILL.md

# broken <name> <file that the case edited> <line that the check prints>
broken() {
  if cmp -s "$TREE/$2" "$SKILL/$2"; then fail "$1" "the edit changed nothing in $2"
  elif lint; then fail "$1" "the lint passed"
  elif ! grep -q -x -F -- "FAIL  $CHECK" "$SCRATCH/lint.out"; then
    fail "$1" "the lint failed, but not on: $CHECK" "$(grep '^FAIL' "$SCRATCH/lint.out")"
  elif ! grep -q -x -F -- "        $3" "$SCRATCH/lint.out"; then
    fail "$1" "no line: $3" "$(grep -A 6 "^FAIL  $CHECK" "$SCRATCH/lint.out")"
  else pass "$1"; fi
}

# edit <file of the copy> <sed expression>
edit() { sed "$2" "$TREE/$1" > "$TREE/edited" && mv "$TREE/edited" "$TREE/$1"; }

copy
if lint; then pass "the lint passes on the unbroken copy"
else fail "the lint passes on the unbroken copy" "$(grep -A 6 '^FAIL' "$SCRATCH/lint.out")"; fi
expect_grep "the check is run" "^ok    $PASSES\$" "$SCRATCH/lint.out"

for role in spec reviewer implementer; do
  file=assets/factory/roles/$role.md
  copy; edit "$file" 's/verification-design/verification/g'
  broken "the role of the $role without its way is caught" "$file" "$file: no way to how an item is proven"
done

# The paragraph is at the end of the plan: the path is in the file, and its place is wrong.
copy
paragraph=$(grep '^\*\*What counts as a new system of verification:\*\*' "$TREE/$PLAN")
edit "$PLAN" '/^\*\*What counts as a new system of verification:\*\*/d'
printf '\n%s\n' "$paragraph" >> "$TREE/$PLAN"
expect_grep "the moved paragraph is still in the plan" "skills/verification-design/SKILL.md" "$TREE/$PLAN"
broken "a list of risks that no longer leads to the definition is caught" "$PLAN" \
  "$PLAN: no way from the list of risks to what a harness is"

copy; edit "$TEXT" 's/^## What a harness is$/## Harnesses/'
broken "a text without the definition is caught" "$TEXT" "$TEXT: no part \"What a harness is\""

copy; rm "${TREE:?}/${TEXT:?}"
broken "a tree without the text is caught" "$TEXT" "$TEXT: no part \"What a harness is\""

if [ "$FAILED" -eq 0 ]; then pass "criterion holds (verification-design R6.AC2)"; fi
finish
