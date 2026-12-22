#!/usr/bin/env bash
# principles.test.sh — tests/lint.sh holds the principles of the roles to the texts that are
# shipped, to the list by role and to their origin. Each case breaks a new copy of the tree in
# one way, and the lint must say which role or text, and which name.
# shellcheck disable=SC1091,SC2016  # the backticks are the text of the documents
. "$(dirname "$0")/lib.sh"
scratch
ensure_factory_bin
TREE="$SCRATCH/tree"

ROLES=assets/factory/roles
TEXTS=assets/factory/skills
PAGE=$TEXTS/README.md
CHECK="the principles of the roles"

# change <file of the tree> <old> <new>: the first <old> of the copy becomes <new>.
change() {
  python3 - "$TREE/$1" "$2" "$3" <<'PY'
import sys
path, old, new = sys.argv[1:]
with open(path, encoding="utf-8") as handle:
    text = handle.read()
with open(path, "w", encoding="utf-8") as handle:
    handle.write(text.replace(old, new, 1))
PY
}

# drop <file of the tree> <start of a line>: the copy loses the lines that start so.
drop() {
  awk -v start="$2" 'index($0, start) != 1' "$TREE/$1" > "$SCRATCH/dropped" && cp "$SCRATCH/dropped" "$TREE/$1"
}

# add <file of the tree> <line>: one more line at the end of the copy.
add() { printf '\n%s\n' "$2" >> "$TREE/$1"; }

# problem <case> <file that was edited> <check> <line of the problem>: the edit broke
# something, the lint fails on that check, and it prints the line. A case whose edit changed
# nothing fails: the lint could fail for another reason and pass it.
problem() {
  if cmp -s "$SKILL/$2" "$TREE/$2"; then fail "$1: the edit changes $2"; return; fi
  caught "$1 is caught" "$3"
  if grep -q -x -F -- "        $4" "$SCRATCH/lint.out"; then pass "$1: the line names it"
  else fail "$1: the line names it" "no line: $4" "$(grep -A 8 '^FAIL' "$SCRATCH/lint.out")"; fi
}

unbroken=no
copy
if lint && grep -q -E "^ok    $CHECK .*: [1-9][0-9]* entries of principles\$" "$SCRATCH/lint.out"; then
  unbroken=yes; pass "the unbroken copy passes, and the lint counts its entries"
else
  fail "the unbroken copy passes, and the lint counts its entries" "$(grep -A 6 -E "^FAIL|$CHECK" "$SCRATCH/lint.out")"
fi

# crit <criterion> <failed before>: the closing line of the cases of a criterion.
crit() {
  if [ "$unbroken" = yes ] && [ "$FAILED" -eq "$2" ]; then pass "criterion holds (engineering-principles $1)"
  else fail "criterion holds (engineering-principles $1)" "a case of it failed"; fi
}

# R1.AC4: an entry that leads nowhere, or says nothing about when to read.
before=$FAILED
copy; change $ROLES/implementer.md '`principle-fix-root-causes`' '`principle-nowhere`'
problem "an entry with an unknown name" $ROLES/implementer.md "$CHECK" \
  "implementer: principle-nowhere is not shipped in $TEXTS/"
copy; change $ROLES/spec.md '`architect` when a design moves a state, an interface or a responsibility between parts;' '`architect`;'
problem "an entry without its trigger" $ROLES/spec.md "$CHECK" "spec: architect has no trigger"
copy; change $ROLES/tester.md 'when a step reports a time, a size or a rate.' 'when.'
problem "an entry with \"when\" alone" $ROLES/tester.md "$CHECK" "tester: principle-explain-the-number has no trigger"
copy; drop $ROLES/orchestrator.md '**Principles.**'
problem "a role without its line" $ROLES/orchestrator.md "$CHECK" "orchestrator: 0 lines of principles"
copy; add $ROLES/monitor.md "$(grep '^\*\*Principles\.\*\*' "$TREE/$ROLES/tester.md")"
problem "a line in the monitor" $ROLES/monitor.md "$CHECK" "monitor: 1 lines of principles"
crit R1.AC4 "$before"

# R3.AC3: each form in which a text sends its reader elsewhere, with a name of its own.
before=$FAILED
ARCHITECT=$TEXTS/architect/SKILL.md
copy; add $ARCHITECT 'See [the missing text](../nowhere-link/SKILL.md).'
problem "a link to a missing text" $ARCHITECT "relative links of the documents" \
  "$ARCHITECT -> ../nowhere-link/SKILL.md"
copy; add $ARCHITECT 'Read `skills/nowhere-path/SKILL.md`.'
problem "a path to a missing text" $ARCHITECT "the borrowed skills named by path" \
  "$ARCHITECT names skills/nowhere-path/SKILL.md"
copy; add $ARCHITECT 'Run the **nowhere-bold** skill.'
problem "a missing skill named in bold" $ARCHITECT "$CHECK" \
  "architect: names the skill nowhere-bold, which is not shipped"
copy; add $ARCHITECT 'Run the `nowhere-code` skill.'
problem "a missing skill named in code" $ARCHITECT "$CHECK" \
  "architect: names the skill nowhere-code, which is not shipped"
copy; add $ARCHITECT 'See [unslop](../unslop/SKILL.md), `skills/unslop/SKILL.md`, the **unslop** skill and the `unslop` skill.'
if cmp -s "$SKILL/$ARCHITECT" "$TREE/$ARCHITECT"; then fail "the four forms with a shipped skill: the edit changes $ARCHITECT"
elif lint; then pass "the four forms with a shipped skill pass"
else fail "the four forms with a shipped skill pass" "$(grep -A 6 '^FAIL' "$SCRATCH/lint.out")"; fi
crit R3.AC3 "$before"

# R4.AC3: a text without a complete row of origin.
before=$FAILED
copy; drop $PAGE '| `architect` |'
problem "a text without its row" $PAGE "$CHECK" \
  "architect: no row of $PAGE says where it comes from and what was changed"
copy
ROW=$(grep -F '| `principle-laziness-protocol` |' "$TREE/$PAGE")
change $PAGE "$ROW" '| `principle-laziness-protocol` | `pstack/skills/principle-laziness-protocol/SKILL.md` |  |'
problem "a row that does not say what was changed" $PAGE "$CHECK" \
  "principle-laziness-protocol: no row of $PAGE says where it comes from and what was changed"
crit R4.AC3 "$before"

# R5.AC3: the role and the list differ, in either direction.
before=$FAILED
copy; change $ROLES/tester.md 'a size or a rate.' 'a size or a rate; `principle-fix-root-causes` when a step names its cause.'
problem "an entry only in the role" $ROLES/tester.md "$CHECK" \
  "tester: principle-fix-root-causes is in the role, and not in the list of $PAGE"
copy; change $PAGE '| tester | ' '| tester | `architect`, '
problem "an entry only in the list" $PAGE "$CHECK" \
  "tester: architect is in the list of $PAGE, and not in the role"
crit R5.AC3 "$before"

finish
