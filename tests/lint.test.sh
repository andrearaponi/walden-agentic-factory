#!/usr/bin/env bash
# lint.test.sh — tests/lint.sh can fail. A check that was never seen failing proves
# nothing: each case breaks a copy of the tree in one way, and the lint must say so.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"
scratch
TREE="$SCRATCH/tree"

copy() {
  rm -rf "$TREE"; mkdir "$TREE"
  cp -R "$SKILL/SKILL.md" "$SKILL/assets" "$SKILL/references" "$SKILL/scripts" "$SKILL/tests" "$TREE/"
  # The page for the operator, the files that it links to, and the script that installs the
  # skill: a tree older than them has none. cp -p keeps the script executable.
  local f
  for f in README.md LICENSE CHANGELOG.md CONTRIBUTING.md SECURITY.md install.sh; do
    if [ -f "$SKILL/$f" ]; then cp -p "$SKILL/$f" "$TREE/"; fi
  done
}
lint() { SKILL="$TREE" bash "$TESTS/lint.sh" > "$SCRATCH/lint.out" 2>&1; }

# caught <name> <start of the line of the lint that must fail>
caught() {
  if lint; then fail "$1" "the lint passed"
  elif grep -q -E "^FAIL  $2" "$SCRATCH/lint.out"; then pass "$1"
  else fail "$1" "the lint failed, but not on: $2" "$(grep '^FAIL' "$SCRATCH/lint.out")"; fi
}

copy
if lint; then pass "the lint passes on a copy of the tree"
else fail "the lint passes on a copy of the tree" "$(grep -A 6 '^FAIL' "$SCRATCH/lint.out")"; fi

copy; mkdir "$TREE/scripts/__pycache__"
caught "a folder in scripts/ is caught" "scripts/ holds only files"

copy; echo 'if then' >> "$TREE/scripts/notify.sh"
caught "a shell syntax error is caught" "bash -n"

copy; echo 'def broken(:' >> "$TREE/scripts/wait.py"
caught "a python syntax error is caught" "python syntax"

copy; echo 'See [the missing page](references/nowhere.md).' >> "$TREE/SKILL.md"
caught "a link to nowhere is caught" "relative links"

copy
# shellcheck disable=SC2016  # the backticks are the text of the document
echo 'Then run `bin/nope.py`.' >> "$TREE/references/running.md"
caught "a script that does not exist is caught" "the [0-9]+ bin/ names"

# README.md, the page for the operator, is read like the documents of the skill.
copy; echo 'See [the missing page](references/nowhere.md).' >> "$TREE/README.md"
caught "a link to nowhere in README.md is caught" "relative links"
copy
# shellcheck disable=SC2016  # the backticks are the text of the document
echo 'Then run `bin/nope.sh`.' >> "$TREE/README.md"
caught "a script that does not exist, named in README.md, is caught" "the [0-9]+ bin/ names"

copy
# shellcheck disable=SC2016  # the backticks are the text of the document
echo 'Follow `{{FACTORY}}/skills/nowhere/SKILL.md`.' >> "$TREE/assets/factory/roles/spec.md"
caught "a borrowed skill that does not exist is caught" "the borrowed skills named by path"

copy
sed 's/Workflow,EnterWorktree --append-system-prompt-file {role_file}$/Workflow,EnterWorktree --append-system-prompt {role_file}/' \
  "$TREE/references/agent-clis.md" > "$TREE/clis.new" && mv "$TREE/clis.new" "$TREE/references/agent-clis.md"
caught "a row of a CLI that differs between the documents is caught" "the rows of the agent CLIs"
expect_grep "the lint names the CLI and the document" "agent-clis.md does not show the row of claude" "$SCRATCH/lint.out"
copy
sed 's/^\(#   pi .*\) --append-system-prompt {role_file}$/\1 --append-system-prompt-file {role_file}/' \
  "$TREE/assets/factory/team.tsv" > "$TREE/team.new" && mv "$TREE/team.new" "$TREE/assets/factory/team.tsv"
caught "a row that gives the role file to the wrong option is caught" "the rows of the agent CLIs"

copy; mkdir -p "$TREE/assets/factory/skills/sample"
printf -- '---\nname: another-name\ndescription: A sample.\n---\nWrite the rule in .cursor/rules.\n' > "$TREE/assets/factory/skills/sample/SKILL.md"
caught "a borrowed skill that is not well formed is caught" "the frontmatter"
expect_grep "the lint names the folder that differs" "its name is 'another-name', its folder 'sample'" "$SCRATCH/lint.out"
expect_grep "the lint names what works only in Cursor" "SKILL.md:5: '.cursor/' works only in Cursor" "$SCRATCH/lint.out"

copy
grep -v '^| 9\. ' "$TREE/references/lessons.md" > "$TREE/lessons.new" && mv "$TREE/lessons.new" "$TREE/references/lessons.md"
caught "a rule that no row of the table holds is caught" "the rules of SKILL.md"
expect_grep "the lint names the rule without a row" "rule 9 of SKILL.md has no row" "$SCRATCH/lint.out"

copy; n=0
while [ "$n" -lt 40 ]; do echo "One more line." >> "$TREE/assets/factory/roles/spec.md"; n=$((n + 1)); done
caught "a role over its limit is caught" "the roles are within"

# The version is in SKILL.md, which an installed copy keeps, and in CHANGELOG.md. A tree
# older than the changelog has neither, and nothing is checked there.
if [ -f "$SKILL/CHANGELOG.md" ]; then
  copy
  sed 's/^  version: .*$/  version: "9.9.9"/' "$TREE/SKILL.md" > "$TREE/skill.new" && mv "$TREE/skill.new" "$TREE/SKILL.md"
  caught "a version of SKILL.md that is not the first of CHANGELOG.md is caught" "the version of SKILL.md"
  expect_grep "the lint gives both versions" "SKILL.md: 9\.9\.9" "$SCRATCH/lint.out"
  copy
  grep -v '^  version: ' "$TREE/SKILL.md" > "$TREE/skill.new" && mv "$TREE/skill.new" "$TREE/SKILL.md"
  caught "a SKILL.md without a version is caught" "the version of SKILL.md"
fi

# The prompt that README.md gives for a reader's coding agent names sections of the page,
# and the address of the repository. A tree without that section has nothing to check.
if grep -q '^## For your coding agent$' "$SKILL/README.md" 2> /dev/null; then
  copy
  sed 's/^## Before you start$/## Before the first round/' "$TREE/README.md" > "$TREE/readme.new" && mv "$TREE/readme.new" "$TREE/README.md"
  caught "a section that the prompt for a coding agent names, and the page lost, is caught" "the prompt for a coding agent"
  expect_grep "the lint names the section" "names the section 'Before you start'" "$SCRATCH/lint.out"
  copy
  sed 's#^git clone https://github.com/.*$#git clone https://github.com/someone/else.git#' "$TREE/README.md" > "$TREE/readme.new" && mv "$TREE/readme.new" "$TREE/README.md"
  caught "a prompt that clones another repository than the commands is caught" "the prompt for a coding agent"
fi

# The documents cite sections of the factory's RETRO.md by their names. A tree whose template
# names that section otherwise has nothing to break here.
if grep -q '^## To propose to the skill$' "$SKILL/assets/factory/RETRO.md"; then
  copy
  sed 's/^## To propose to the skill$/## For the skill/' "$TREE/assets/factory/RETRO.md" > "$TREE/retro.new" && mv "$TREE/retro.new" "$TREE/assets/factory/RETRO.md"
  caught "a section of RETRO.md that a document cites, and the template lost, is caught" "the sections of RETRO.md"
  expect_grep "the lint names the document and the section" "SKILL.md cites the section 'To propose to the skill' of RETRO.md" "$SCRATCH/lint.out"
fi

finish
