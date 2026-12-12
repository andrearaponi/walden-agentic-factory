#!/usr/bin/env bash
# lint.test.sh — tests/lint.sh can fail. A check that was never seen failing proves
# nothing: each case breaks a copy of the tree in one way, and the lint must say so.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"
scratch
ensure_factory_bin
TREE="$SCRATCH/tree"

copy() {
  rm -rf "$TREE"; mkdir -p "$TREE/scripts"
  cp -R "$SKILL/SKILL.md" "$SKILL/assets" "$SKILL/references" "$SKILL/tests" "$TREE/"
  if [ -d "$SKILL/scripts" ]; then cp -R "$SKILL/scripts" "$TREE/"; fi
  cp -p "$FACTORY_BIN" "$TREE/scripts/factory"
  if [ -f "$SKILL/internal/telemetry/config.go" ]; then
    mkdir -p "$TREE/internal/telemetry"
    cp -p "$SKILL/internal/telemetry/config.go" "$TREE/internal/telemetry/config.go"
  fi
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

copy; echo 'if then' >> "$TREE/install.sh"
caught "a shell syntax error is caught" "bash -n"

copy; echo 'def broken(:' > "$TREE/scripts/broken.py"; chmod +x "$TREE/scripts/broken.py"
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

# What the documents name about telemetry is held to the code: a setting, an option, an endpoint
# and a script that the code does not have. The names below are written here, not read from the
# code, so that the oracle is not the thing under test. Each criterion closes with a line that is
# printed only when every case of it held.
all=$FAILED
OTEL=otel-docs-and-integration-tests
# crit <criterion> <failed before>: the closing line of the cases of a criterion.
crit() {
  if [ "$FAILED" -eq "$2" ]; then pass "criterion holds ($OTEL $1)"; else fail "criterion holds ($OTEL $1)" "a case of it failed"; fi
}
mark=$FAILED
copy; printf '\nThe variable **OTEL_EXPORTER_OTLP_TRACES_ENDPOINT** is not read.\n' >> "$TREE/README.md"
caught "a variable of the OTEL family that telemetry does not read is caught ($OTEL R4.AC1)" "the documents name only settings of telemetry"
expect_grep "the lint names the variable ($OTEL R4.AC1)" "README.md: OTEL_EXPORTER_OTLP_TRACES_ENDPOINT" "$SCRATCH/lint.out"
copy; printf '\nThe variables OTEL_EXPORTER_OTLP_* and OTEL_* are the standard ones.\n' >> "$TREE/README.md"
lint || true
expect_no_grep "a family written with a star is not taken for a variable ($OTEL R4.AC1)" "^FAIL  the documents name only settings of telemetry" "$SCRATCH/lint.out"
copy; rm -f "$TREE"/scripts/telemetry*.py
printf '\nThe variable **OTEL_EXPORTER_OTLP_TRACES_ENDPOINT** is not read.\n' >> "$TREE/README.md"
caught "a foreign OTEL variable is still caught when scripts/telemetry*.py are absent ($OTEL C7)" "the documents name only settings of telemetry"
expect_grep "the lint names the variable without Python telemetry scripts ($OTEL C7)" "README.md: OTEL_EXPORTER_OTLP_TRACES_ENDPOINT" "$SCRATCH/lint.out"
crit R4.AC1 "$mark"

mark=$FAILED
copy; grep -v 'OTEL_EXPORTER_OTLP_TIMEOUT' "$TREE/assets/factory/factory.env" > "$TREE/env.new" && mv "$TREE/env.new" "$TREE/assets/factory/factory.env"
caught "a setting that factory.env does not name is caught ($OTEL R4.AC2)" "factory.env names every setting of telemetry"
expect_grep "the lint names the setting ($OTEL R4.AC2)" "OTEL_EXPORTER_OTLP_TIMEOUT" "$SCRATCH/lint.out"
crit R4.AC2 "$mark"

mark=$FAILED
copy
# shellcheck disable=SC2016  # the backticks are the text of the document
printf '\nRun `bin/factory telemetry export --flush` now.\n' >> "$TREE/references/running.md"
caught "an option that bin/factory telemetry export does not have is caught ($OTEL R4.AC3)" "the subcommands and options the documents give bin/factory telemetry are in its usage"
expect_grep "the lint names the option ($OTEL R4.AC3)" "running.md: --flush" "$SCRATCH/lint.out"
copy
# shellcheck disable=SC2016  # the backticks are the text of the document
printf '\nRun `bin/factory telemetry bogus` now.\n' >> "$TREE/references/running.md"
caught "a subcommand that bin/factory telemetry does not have is caught ($OTEL R4.AC3)" "the subcommands and options the documents give bin/factory telemetry are in its usage"
expect_grep "the lint names the subcommand ($OTEL R4.AC3)" "running.md: bogus" "$SCRATCH/lint.out"
copy; printf '\nRun bin/factory telemetry, then bin/factory status --json.\n' >> "$TREE/references/running.md"
lint || true
expect_no_grep "the option of another command on the same line is not checked ($OTEL R4.AC3)" "^FAIL  the subcommands and options the documents give bin/factory telemetry" "$SCRATCH/lint.out"
crit R4.AC3 "$mark"

mark=$FAILED
copy; printf '\nOTEL_EXPORTER_OTLP_ENDPOINT=http://192.0.2.20:4318\n' >> "$TREE/README.md"
caught "an endpoint that is not on this machine is caught ($OTEL R4.AC4)" "the endpoints the documents give are loopback or a placeholder"
expect_grep "the lint names the file ($OTEL R4.AC4)" "README.md: http://192.0.2.20:4318" "$SCRATCH/lint.out"
copy
{
  printf '\nOTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318\n'
  printf 'OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318\n'
  printf 'OTEL_EXPORTER_OTLP_ENDPOINT=http://[::1]:4318\n'
  printf 'OTEL_EXPORTER_OTLP_ENDPOINT=<collector>\n'
  printf 'Set it as OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318.\n'
} >> "$TREE/README.md"
lint || true
expect_no_grep "loopback addresses and a placeholder pass ($OTEL R4.AC4)" "^FAIL  the endpoints the documents give" "$SCRATCH/lint.out"
crit R4.AC4 "$mark"

mark=$FAILED
copy; printf '#!/usr/bin/env bash\ntrue\n' > "$TREE/scripts/extra.sh"; chmod +x "$TREE/scripts/extra.sh"
caught "a script that the Scripts table does not name is caught ($OTEL R4.AC5)" "every script that is not factory-\* is in the Scripts table"
expect_grep "the lint names the script ($OTEL R4.AC5)" "extra\.sh" "$SCRATCH/lint.out"

# The modules of telemetry are the files named telemetry_<words>.py, and no other name.
LEGACY_TEL="bin/""telemetry.py"
mods=$FAILED
copy
for name in telemetry_extra.sh telemetry_extra.py.sh; do
  printf '#!/usr/bin/env bash\ntrue\n' > "$TREE/scripts/$name"; chmod +x "$TREE/scripts/$name"
done
caught "a script named like a module of $LEGACY_TEL but not one is caught ($OTEL R4.AC5)" "every script that is not factory-\* is in the Scripts table"
expect_grep "the lint names telemetry_extra.sh ($OTEL R4.AC5)" "telemetry_extra\.sh" "$SCRATCH/lint.out"
expect_grep "the lint names telemetry_extra.py.sh: the pattern is anchored ($OTEL R4.AC5)" "telemetry_extra\.py\.sh" "$SCRATCH/lint.out"
copy
printf '#!/usr/bin/env python3\n"""A module that no row names."""\n' > "$TREE/scripts/telemetry_extra.py"; chmod +x "$TREE/scripts/telemetry_extra.py"
lint || true
expect_no_grep "a module of $LEGACY_TEL that no row names passes ($OTEL R4.AC5)" "^FAIL  every script that is not factory-" "$SCRATCH/lint.out"
if [ "$FAILED" -eq "$mods" ]; then pass "exactly the modules of $LEGACY_TEL are exempt ($OTEL R4.AC5)"
else fail "exactly the modules of $LEGACY_TEL are exempt ($OTEL R4.AC5)" "a case of it failed"; fi
crit R4.AC5 "$mark"

# What the documents say: a copy whose running.md has no telemetry section fails the checks of
# the words, which see a missing section and not only a missing word.
copy
python3 - "$TREE/references/running.md" <<'PY'
import sys
path = sys.argv[1]
text = open(path, encoding="utf-8").read()
open(path, "w", encoding="utf-8").write(text[:text.index("## 11. Telemetry")])
PY
caught "a running.md without its telemetry section is caught ($OTEL R3.AC4)" "the settings table of the telemetry section"
expect_grep "the lint says that no section names telemetry ($OTEL R3.AC4)" "no section names telemetry" "$SCRATCH/lint.out"

crit R4.AC6 "$all"

# A release moves the telemetry from Unreleased to a numbered entry, and later releases can
# stand above it. The checks read the entry that describes the telemetry, wherever it is.
rel=$FAILED
copy
awk '!/OTEL_EXPORTER_OTLP_ENDPOINT/' "$TREE/CHANGELOG.md" > "$TREE/changelog.new" && mv "$TREE/changelog.new" "$TREE/CHANGELOG.md"
caught "a CHANGELOG.md in which no entry describes the telemetry is caught ($OTEL R3.AC13)" "CHANGELOG.md describes the telemetry"
# Two releases above the entry of the telemetry, and the version of SKILL.md follows.
later() {
  copy
  awk '{ print } /^## \[Unreleased\]/ && !done {
    print ""; print "## [9.9.9] - 2026-12-07"; print ""; print "### Fixed"; print ""
    print "- A later fix."; print ""; print "## [9.9.8] - 2026-12-06"; done = 1 }' \
    "$TREE/CHANGELOG.md" > "$TREE/changelog.new" && mv "$TREE/changelog.new" "$TREE/CHANGELOG.md"
  sed 's/^  version: .*$/  version: "9.9.9"/' "$TREE/SKILL.md" > "$TREE/skill.new" && mv "$TREE/skill.new" "$TREE/SKILL.md"
}
later
if lint; then pass "two later releases above the entry of the telemetry pass the lint ($OTEL R3.AC13)"
else fail "two later releases above the entry of the telemetry pass the lint ($OTEL R3.AC13)" "$(grep '^FAIL' "$SCRATCH/lint.out")"; fi
expect_grep "the lint holds the telemetry entry ($OTEL R3.AC13)" "^ok    criterion holds \($OTEL R3.AC13\)" "$SCRATCH/lint.out"
expect_grep "the lint holds the words of the telemetry entry ($OTEL NFR5)" "^ok    criterion holds \($OTEL NFR5\)" "$SCRATCH/lint.out"
# The dash is written by the test, so that its source holds none.
later
dash=$(printf '\342\200\224')
awk -v dash="$dash" '/OTEL_EXPORTER_OTLP_ENDPOINT/ && !done { $0 = $0 dash; done = 1 } { print }' \
  "$TREE/CHANGELOG.md" > "$TREE/changelog.new" && mv "$TREE/changelog.new" "$TREE/CHANGELOG.md"
caught "a dash in the entry of the telemetry under a numbered entry is caught ($OTEL NFR5)" "the telemetry texts have no dash"
expect_grep "the lint names the dash in CHANGELOG.md ($OTEL NFR5)" "CHANGELOG.md: an em dash" "$SCRATCH/lint.out"
if [ "$FAILED" -eq "$rel" ]; then pass "the telemetry stays described in CHANGELOG.md after a release ($OTEL R3.AC13)"
else fail "the telemetry stays described in CHANGELOG.md after a release ($OTEL R3.AC13)" "a case of it failed"; fi

# The question of the interview about telemetry is found by its title: the questions before it
# come and go, and its number moves with them.
copy
awk -v dash="$dash" '/^[0-9]+\. \*\*Telemetry\.\*\*/ { sub(/^[0-9]+/, "37"); $0 = $0 dash } { print }' \
  "$TREE/references/interview.md" > "$TREE/interview.new" && mv "$TREE/interview.new" "$TREE/references/interview.md"
caught "a dash in the question about telemetry is caught under any number ($OTEL NFR5)" "the telemetry texts have no dash"
expect_grep "the lint names the dash in interview.md ($OTEL NFR5)" "references/interview.md: an em dash" "$SCRATCH/lint.out"
copy
awk -v dash="$dash" '/^[0-9]+\. \*\*Delivery\.\*\*/ { sub(/^[0-9]+/, "20"); $0 = $0 dash } { print }' \
  "$TREE/references/interview.md" > "$TREE/interview.new" && mv "$TREE/interview.new" "$TREE/references/interview.md"
expect_grep "the copy has a dash in another question ($OTEL NFR5)" "^20\. \*\*Delivery\.\*\*.*$dash" "$TREE/references/interview.md"
lint || true
expect_grep "another question is not read as the one about telemetry ($OTEL NFR5)" "^ok    criterion holds \($OTEL NFR5\)" "$SCRATCH/lint.out"
copy
sed 's/\*\*Telemetry\.\*\*/**Signals.**/' "$TREE/references/interview.md" > "$TREE/interview.new" && mv "$TREE/interview.new" "$TREE/references/interview.md"
caught "an interview without the question about telemetry is caught ($OTEL NFR5)" "the telemetry texts have no dash"
expect_grep "the lint says that it found no text in interview.md ($OTEL NFR5)" "references/interview.md: no telemetry text found" "$SCRATCH/lint.out"

if [ "$FAILED" -eq "$all" ]; then
  pass "all Go telemetry lint failure cases hold ($OTEL R4.AC6)"
else
  fail "all Go telemetry lint failure cases hold ($OTEL R4.AC6)" "a telemetry lint failure case failed"
fi

finish
