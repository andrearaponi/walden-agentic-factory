#!/usr/bin/env bash
# init.test.sh — a factory made by scripts/factory-init.sh has what the roles count on,
# and bin/worktree.sh keeps the promises of rule 4: a branch of its own, no upstream,
# never a name already in use.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"

# names <folder>: the files of a folder, sorted, on one line.
names() {
  ( cd "$1" && for f in *; do if [ -f "$f" ]; then echo "$f"; fi; done ) | sort | tr '\n' ' '
}

new_factory

# A tree that has the source of the factory command, and no built one, gives bin/ one more file.
mkdir "$SCRATCH/expected"
for script in "$SKILL"/scripts/*; do
  if [ -f "$script" ]; then : > "$SCRATCH/expected/$(basename "$script")"; fi
done
rm "$SCRATCH/expected/factory-init.sh" "$SCRATCH/expected/factory-adopt.py"
if [ -d "$SKILL/cmd/factory" ]; then : > "$SCRATCH/expected/factory"; fi
expect_eq "bin/ has every script but the two that make factories, factory-init.sh and factory-adopt.py, and the factory command" \
  "$(names "$F/bin")" "$(names "$SCRATCH/expected")"
expect_eq "every file of bin/ is executable" "$(find "$F/bin" -type f ! -perm -100 | tr '\n' ' ')" ""

missing=""
for d in roles board hooks skills state wt tools tmp; do
  if [ ! -d "$F/$d" ]; then missing="$missing $d"; fi
done
expect_eq "the factory has its folders" "$missing" ""

missing=""; count=0
while IFS= read -r template; do
  count=$((count + 1))
  if [ ! -f "$F/$template" ]; then missing="$missing $template"; fi
done < <(cd "$SKILL/assets/factory" && find . -type f | sed 's|^\./||' | sort)
expect_eq "the factory has the $count files of assets/factory" "$missing" ""

# bin/factory is built from the source and embeds SKILL.md, which names the placeholders.
expect_eq "no placeholder of the templates is left" \
  "$(grep -rlE '\{\{(FACTORY|NAME|PREFIX)\}\}' "$F" | grep -vxF "$F/bin/factory" | tr '\n' ' ')" ""
expect_grep "PLAN.md names the folder of the factory" "^Factory folder: \`$F\`" "$F/PLAN.md"

# A role sends an agent to a borrowed skill by its full path: the file must be there.
missing=""; count=0
while IFS= read -r path; do
  count=$((count + 1))
  if [ ! -f "$path" ]; then missing="$missing $path"; fi
done < <(grep -rhoE "$F/skills/[a-z-]+/SKILL\.md" "$F/PLAN.md" "$F/roles" "$F/board" "$F/skills" 2> /dev/null | sort -u)
if [ "$count" -gt 0 ]; then pass "the roles name borrowed skills by their full path"
else fail "the roles name borrowed skills by their full path" "no $F/skills/<name>/SKILL.md in PLAN.md, roles/, board/ or skills/"; fi
expect_eq "each of the $count borrowed skills they name is in the factory" "$missing" ""
expect_grep "the agents carry the prefix" '^t-orchestrator	orchestrator	' "$F/team.tsv"

env -u HERDR_ENV "$F/bin/factory" status > "$SCRATCH/status.out" 2>&1
expect_eq "bin/factory status runs on a new factory" "$?" "0"
expect_grep "bin/factory status lists the team" '^  t-orchestrator ' "$SCRATCH/status.out"
"$F/bin/factory" metrics > "$SCRATCH/metrics.out" 2>&1
expect_eq "bin/factory metrics runs on a new factory" "$?" "0"

# Telemetry in a factory just made (otel-docs-and-integration-tests). The eight settings are unset by
# tests/lib.sh: the factory is disabled by its own factory.env. Each criterion ends with a closing
# line, printed only when a check of it ran and none failed.
OT=otel-docs-and-integration-tests
t_open() { T_P=$PASSED; T_F=$FAILED; }
t_close() {
  if [ "$PASSED" -gt "$T_P" ] && [ "$FAILED" -eq "$T_F" ]; then pass "criterion holds ($OT $1)"
  else fail "criterion holds ($OT $1)" "checks run: $((PASSED - T_P)), failed: $((FAILED - T_F))"; fi
}
export no_proxy=127.0.0.1 NO_PROXY=127.0.0.1

t_open
"$F/bin/telemetry.py" --status > "$SCRATCH/tel.out" 2>&1
expect_eq "bin/telemetry.py --status runs on a new factory ($OT R1.AC1)" "$?" "0"
expect_grep "a new factory says that telemetry is disabled and names the endpoint ($OT R1.AC1)" "^telemetry: disabled .*OTEL_EXPORTER_OTLP_ENDPOINT" "$SCRATCH/tel.out"
expect_gone "--status creates no state/telemetry ($OT R1.AC1)" "$F/state/telemetry"
# The contrast: with an endpoint on the command line the same script says enabled, so the line above
# is not what it prints whatever the settings.
OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:9 "$F/bin/telemetry.py" --status > "$SCRATCH/tel.on" 2>&1
expect_grep "with an endpoint on the command line the same factory says enabled ($OT R1.AC1)" "^telemetry: enabled" "$SCRATCH/tel.on"
t_close R1.AC1

t_open
mkdir "$SCRATCH/mock"
python3 -B "$TESTS/mock-collector.py" "$SCRATCH/mock" > "$SCRATCH/mock.log" 2>&1 &
BG_PIDS="$BG_PIDS $!"
if wait_for "$SCRATCH/mock/port"; then
  port=$(cat "$SCRATCH/mock/port")
  cp "$F/factory.env" "$SCRATCH/factory.env.saved"
  # The line of the template, without its "#" and with the address of the mock.
  name=$(sed -n 's/^#[[:space:]]*\(OTEL_EXPORTER_OTLP_ENDPOINT\)=.*$/\1/p' "$SKILL/assets/factory/factory.env" | head -n 1)
  printf '%s="http://127.0.0.1:%s"\n' "$name" "$port" > "$SCRATCH/line"
  cat "$SCRATCH/line" >> "$F/factory.env"
  "$F/bin/telemetry.py" --status > "$SCRATCH/tel.out" 2>&1
  expect_grep "the template line, uncommented, turns telemetry on ($OT R1.AC3)" "^telemetry: enabled" "$SCRATCH/tel.out"
  expect_grep "and gives the address of the collector ($OT R1.AC3)" "^endpoint: http://127.0.0.1:$port\$" "$SCRATCH/tel.out"
  expect_eq "--status sent nothing to the collector ($OT R1.AC3)" "$(cat "$SCRATCH/mock/requests.jsonl" 2> /dev/null | wc -l | tr -d ' ')" "0"
  cp "$SCRATCH/factory.env.saved" "$F/factory.env"
else fail "the mock collector starts ($OT R1.AC3)" "$(cat "$SCRATCH/mock.log")"; fi
t_close R1.AC3

t_open
missing=""
for script in telemetry.py telemetry-hook.sh $(cd "$SKILL/scripts" && ls telemetry_*.py); do
  if [ ! -x "$F/bin/$script" ] || ! cmp -s "$F/bin/$script" "$SKILL/scripts/$script"; then missing="$missing $script"; fi
done
expect_eq "a new factory has bin/telemetry.py, its modules and bin/telemetry-hook.sh, executable and equal to the skill's ($OT R2.AC1)" "$missing" ""
t_close R2.AC1

t_open
rm -f "$F/bin/telemetry.py" "$F/bin/telemetry-hook.sh" "$F"/bin/telemetry_*.py
"$SKILL/scripts/factory-init.sh" "$F" --name "test round" --prefix t --update-scripts > /dev/null 2>&1
missing=""
for script in telemetry.py telemetry-hook.sh $(cd "$SKILL/scripts" && ls telemetry_*.py); do
  if [ ! -x "$F/bin/$script" ] || ! cmp -s "$F/bin/$script" "$SKILL/scripts/$script"; then missing="$missing $script"; fi
done
expect_eq "--update-scripts puts the telemetry scripts and the modules back, executable and equal ($OT R2.AC2)" "$missing" ""
t_close R2.AC2

# A factory that has bin/telemetry.py and not all its modules: one line, no traceback, status 1.
rm -f "$F/bin/telemetry_emit.py"
"$F/bin/telemetry.py" --status > "$SCRATCH/half.out" 2>&1
half_rc=$?
cp "$SKILL/scripts/telemetry_emit.py" "$F/bin/telemetry_emit.py"
expect_eq "bin/telemetry.py without a module exits 1" "$half_rc" "1"
expect_eq "and says in one line which module is missing, with no traceback" "$(cat "$SCRATCH/half.out")" \
  "telemetry: bin/telemetry_emit.py is missing: run scripts/factory-init.sh <factory-dir> --update-scripts"

# Nothing that exists is overwritten; --update-scripts refreshes bin/ only.
echo "a line of the operator" >> "$F/PLAN.md"
echo "# an old script" > "$F/bin/wait.py"
"$SKILL/scripts/factory-init.sh" "$F" --name "test round" --prefix t > /dev/null 2>&1
expect_grep "a second run keeps what is there" '^a line of the operator$' "$F/PLAN.md"
expect_grep "a second run keeps the scripts too" '^# an old script$' "$F/bin/wait.py"
"$SKILL/scripts/factory-init.sh" "$F" --name "test round" --prefix t --update-scripts > /dev/null 2>&1
if cmp -s "$F/bin/wait.py" "$SKILL/scripts/wait.py"; then pass "--update-scripts refreshes bin/"
else fail "--update-scripts refreshes bin/" "bin/wait.py is not scripts/wait.py"; fi
expect_grep "--update-scripts keeps the plan" '^a line of the operator$' "$F/PLAN.md"

# A folder among the scripts of the skill is not a script. Python leaves one there,
# __pycache__, when somebody imports a script to read what it does: a factory made from
# that skill has every script, and its line in the report.
mkdir -p "$SCRATCH/skill"
cp -R "$SKILL/SKILL.md" "$SKILL/assets" "$SKILL/scripts" "$SCRATCH/skill/"
for part in "$SKILL/go.mod" "$SKILL/cmd" "$SKILL/internal" "$SKILL"/*.go; do
  if [ -e "$part" ]; then cp -R "$part" "$SCRATCH/skill/"; fi
done
mkdir -p "$SCRATCH/skill/scripts/__pycache__"; echo "bytecode" > "$SCRATCH/skill/scripts/__pycache__/status.cpython-39.pyc"
"$SCRATCH/skill/scripts/factory-init.sh" "$SCRATCH/second" --name "second round" --prefix s > "$SCRATCH/second.out" 2>&1
expect_eq "a folder among the scripts of the skill does not stop factory-init.sh" "$?" "0"
expect_eq "the factory has every script" "$(names "$SCRATCH/second/bin")" "$(names "$F/bin")"
expect_gone "and not the folder" "$SCRATCH/second/bin/__pycache__"

# Worktrees.
if new_repo app feat-a; then pass "bin/worktree.sh add makes a worktree"
else fail "bin/worktree.sh add makes a worktree"; finish; fi
expect_eq "the worktree is on a branch of its own" "$(git -C "$WT" branch --show-current)" "feat-a"
if git -C "$WT" rev-parse --abbrev-ref '@{upstream}' > /dev/null 2>&1; then
  fail "the branch has no upstream" "a bare git push would aim at $(git -C "$WT" rev-parse --abbrev-ref '@{upstream}')"
else pass "the branch has no upstream"; fi
expect_eq "the operator's checkout stays on its branch" "$(git -C "$SCRATCH/checkout-app" branch --show-current)" "main"
if "$F/bin/worktree.sh" add app2 "$SCRATCH/checkout-app" feat-a > "$SCRATCH/again.out" 2>&1; then
  fail "a branch name in use is refused" "$(cat "$SCRATCH/again.out")"
else pass "a branch name in use is refused"; fi
"$F/bin/worktree.sh" list > "$SCRATCH/list.out" 2>&1
expect_grep "bin/worktree.sh list shows the worktree" '^wt/app/feat-a +feat-a ' "$SCRATCH/list.out"

# --- The factory command -----------------------------------------------------------------------

if ! command -v go > /dev/null 2>&1; then
  printf 'skip  go is not installed: bin/factory is not checked\n'
  finish
fi
without_go
# A skill that has the source of the command, as a clone has.
SOURCE="$SCRATCH/source-skill"; R="$SCRATCH/built-round"
mkdir -p "$SOURCE"
cp -R "$SKILL/SKILL.md" "$SKILL/assets" "$SKILL/scripts" "$SOURCE/"
rm -f "$SOURCE/scripts/factory"
stand_in_command "$SOURCE" "first build"
git init -q -b main "$SOURCE"; tgit -C "$SOURCE" add -A; tgit -C "$SOURCE" commit -q -m "a clone"
# init <folder> [option ...]: factory-init.sh of the skill that has the source.
init() { "$SOURCE/scripts/factory-init.sh" "$@" --name "built round" --prefix b > "$SCRATCH/built.out" 2>&1; }

other_go_settings init "$R"
expect_eq "factory-init.sh builds the command from the source of the skill" "$? $("$R/bin/factory" 2>&1)" "0 first build"
expect_eq "built as install.sh builds it" "$(built_how "$R/bin/factory")" "-trimpath=true CGO_ENABLED=0 "
expect_eq "and writes nothing of it into the skill" "$(find "$SOURCE" -name factory -type f | tr '\n' ' ')" ""
stand_in_command "$SOURCE" "second build"
PATH="$NOGO" init "$R"
expect_eq "a second run keeps bin/factory, and needs no go for it" "$? $("$R/bin/factory" 2>&1)" "0 first build"
init "$R" --update-scripts
expect_eq "--update-scripts puts the command of now in bin/" "$? $("$R/bin/factory" 2>&1)" "0 second build"

# A command that runs, such as a wait, does not stop an update, and ends as it would have.
stand_in_command "$SOURCE" "third build"
mkfifo "$SCRATCH/hold"
"$R/bin/factory" hold "$SCRATCH/holding" < "$SCRATCH/hold" &
holder=$!; BG_PIDS="$BG_PIDS $holder"
exec 9> "$SCRATCH/hold"
if wait_for "$SCRATCH/holding"; then
  init "$R" --update-scripts
  expect_eq "--update-scripts replaces a bin/factory that is running" "$? $("$R/bin/factory" 2>&1)" "0 third build"
else fail "the stand-in command runs"; fi
exec 9>&-
wait "$holder"
expect_eq "and the command that was running ends well" "$?" "0"

PATH="$NOGO" init "$SCRATCH/no-go-round"
expect_eq "without go, a skill that has only the source makes no factory" "$?" "1"
expect_grep "it says what is missing" 'no go in PATH' "$SCRATCH/built.out"
expect_gone "and leaves no folder" "$SCRATCH/no-go-round"
echo "this is not Go" >> "$SOURCE/cmd/factory/main.go"
mkdir "$SCRATCH/build-tmp"
TMPDIR="$SCRATCH/build-tmp" init "$SCRATCH/broken-round"
expect_eq "a command that does not build makes no factory" "$?" "1"
expect_gone "nor its folder" "$SCRATCH/broken-round"
expect_eq "and no temporary folder is left" "$(find "$SCRATCH/build-tmp" -mindepth 1 -maxdepth 1 -name 'factory-build.*' | tr '\n' ' ')" ""
stand_in_command "$SOURCE" "third build"

# A command that somebody built into scripts/ earlier is not the command of the source.
printf '#!/bin/sh\necho "an earlier build"\n' > "$SOURCE/scripts/factory"; chmod +x "$SOURCE/scripts/factory"
init "$SCRATCH/stale-round"
expect_eq "a new factory gets the command of the source, not an earlier build next to it" \
  "$? $("$SCRATCH/stale-round/bin/factory" 2>&1)" "0 third build"
init "$R" --update-scripts
expect_eq "and so does --update-scripts" "$? $("$R/bin/factory" 2>&1)" "0 third build"
rm "$SOURCE/scripts/factory"

# The command is the skill's: a product neither takes it from a round nor replaces it.
"$SOURCE/scripts/factory-init.sh" --new-product "$SCRATCH/adopted" --from "$R" > "$SCRATCH/adopt.out" 2>&1
expect_eq "a product is made out of a round that has bin/factory" "$?" "0"
expect_gone "without taking the command" "$SCRATCH/adopted/factory/bin/factory"
expect_no_grep "and without naming it among what is left" 'bin/factory([^-a-z]|$)' "$SCRATCH/adopt.out"
mkdir -p "$SCRATCH/adopted/factory/bin"; echo "#!/bin/sh" > "$SCRATCH/adopted/factory/bin/factory"
init "$SCRATCH/shadow-round" --product "$SCRATCH/adopted"
expect_eq "a product that has a bin/factory of its own is refused" "$?" "1"
expect_grep "as for any script of the skill" 'factory/bin/factory: a script of the skill is not replaced' "$SCRATCH/built.out"

# A skill that install.sh made has the command among its scripts, and no source.
SHIPPED="$SCRATCH/installed-skill"; S="$SCRATCH/installed-round"
mkdir -p "$SHIPPED"
cp -R "$SOURCE/SKILL.md" "$SOURCE/assets" "$SOURCE/scripts" "$SHIPPED/"
cp "$R/bin/factory" "$SHIPPED/scripts/factory"
installed() { PATH="$NOGO" "$SHIPPED/scripts/factory-init.sh" "$S" --name "installed round" --prefix i "$@" > "$SCRATCH/installed.out" 2>&1; }
installed
expect_eq "an installed skill gives a factory its command, without go" "$? $("$S/bin/factory" 2>&1)" "0 third build"
echo "an old command" > "$S/bin/factory"
installed --update-scripts
expect_eq "and --update-scripts brings it up to date" "$? $("$S/bin/factory" 2>&1)" "0 third build"

# The skill's documents name bin/factory, as they name its scripts: the check before a delivery
# of the skill itself does not take that for a path of the factory that runs it.
if [ ! -e "$F/bin/factory" ]; then cp "$R/bin/factory" "$F/bin/factory"; fi
if new_repo skill feat-s; then
  mkdir -p "$WT/scripts"
  : > "$WT/scripts/factory-init.sh"
  echo 'Run bin/factory wait.' > "$WT/GUIDE.md"
  tgit -C "$WT" add -A; tgit -C "$WT" commit -q -m "a document that names the command"
  "$F/bin/factory" preflight "$WT" > "$SCRATCH/preflight.out" 2>&1
  expect_eq "a repository without cmd/factory that names bin/factory is refused" "$?" "1"
  stand_in_command "$WT" "the command"
  tgit -C "$WT" add -A; tgit -C "$WT" commit -q -m "the source of the command"
  "$F/bin/factory" preflight "$WT" > "$SCRATCH/preflight.out" 2>&1
  expect_eq "the skill, which has cmd/factory, may name bin/factory" "$?" "0"
else fail "a worktree for the check before a delivery"; fi

finish
