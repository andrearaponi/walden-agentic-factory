#!/usr/bin/env bash
# shellcheck disable=SC2016  # the backticks and the dollars in the lines are those of the files
# adopt.test.sh — factory-init.sh --new-product --from makes the factory of a product out of
# the factory folder of a round, and --take brings one file of a round into a product.
#
# Three rounds of one product each started from the templates: a third of the plan of the
# third was carried over by hand from the second, and one line of a role was edited again
# in each. Whoever adopts a folder gets its plan, its team and what it has of its own with
# the placeholders back, and a list of what only a person can decide.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"
scratch
INIT="$SKILL/scripts/factory-init.sh"
if [ ! -f "$SKILL/scripts/factory-adopt.py" ]; then
  printf 'skip  this tree has no factory-adopt.py\n'
  finish
fi
T="$SKILL/assets/factory"
init() { "$INIT" "$@" > "$SCRATCH/init.out" 2>&1; }
# files <folder>: every file under it, on one line.
files() { (cd "$1" && find . -type f | LC_ALL=C sort | tr '\n' ' '); }
# sums <folder>: every file under it with its checksum, to see that nothing changed.
sums() { (cd "$1" && find . -type f -exec cksum {} + | LC_ALL=C sort -k 3); }
# part <heading> <file>: the section of a plan under that heading.
part() { awk -v h="## $1" '$0 == h { inside = 1; print; next } /^## / { inside = 0 } inside { print }' "$2"; }

# --- A round as its people left it ----------------------------------------------------------

R="$SCRATCH/factory-old"
init "$R" --name "old-r3" --prefix acme
python3 - "$R" "$HOME" <<'PY'
import pathlib, sys
root, home = pathlib.Path(sys.argv[1]), sys.argv[2]
plan = (root / "PLAN.md").read_text()
plan = plan.replace("# old-r3 — factory plan", "# old-r3, the third round — factory plan", 1)
plan = plan.replace("## Queue\n", "## Queue\n\nA1 the first item of old-r3, and A2 after it.\n", 1)
plan = plan.replace("## Goal\n", "## Goal\n\nThe goal of old-r3: ship the panel.\n", 1)
plan = plan.replace("## Team\n", """## Product decisions

- acme-reviewer reads the checklist of the product, `%s/board/checklist.md`, before every verdict.
- The real test is in board/real-test.md, and its machines in tmp/realtest/machines.json.
- The repository is checked out at `%s/dev/app`. The round old-r3 found that the hard way.

## Team
""" % (root, home), 1)
(root / "PLAN.md").write_text(plan)
team = (root / "team.tsv").read_text().replace("--model <provider/model>", "--model acme/large")
(root / "team.tsv").write_text(team)
env = (root / "factory.env").read_text().replace('BRANCH_PREFIX=""', 'BRANCH_PREFIX="acme"')
env = env.replace('TAB_LABEL="old-r3"', 'TAB_LABEL="the third"')
(root / "factory.env").write_text(env)
role = (root / "roles" / "monitor.md").read_text()
assert "/usage" in role
(root / "roles" / "monitor.md").write_text(role.replace("/usage", "/credits"))
PY
printf '%s\n' '#!/usr/bin/env bash' "# Before the end-to-end suite: acme-tester stops the stack of $R." 'echo "$ROOT"' > "$R/hooks/pre-e2e.sh"
chmod +x "$R/hooks/pre-e2e.sh"
mkdir -p "$R/checks" "$R/docs" "$R/skills/panel-guide" "$R/tmp/realtest"
printf '%s\n' 'echo "the lockfile changed"' > "$R/checks/lockfile.status.sh"
printf '%s\n' '#!/usr/bin/env bash' 'echo "usage"' > "$R/bin/usage-report.sh"; chmod +x "$R/bin/usage-report.sh"
printf '%s\n' "# The direction of the interface" "" "Its mock-ups are in $HOME/Pictures/mockups." > "$R/docs/direction.md"
printf 'logo\0\001\002' > "$R/docs/logo.bin"
printf '%s%s\n' '-----BEGIN OPENSSH PRIV' 'ATE KEY-----' > "$R/docs/access.md"
printf '%s\n' "# A guide to the panel" > "$R/skills/panel-guide/SKILL.md"
printf '%s\n' "# The checklist of the product" > "$R/board/checklist.md"
printf '%s\n' "# The real test" "Run it from $R, as acme-tester." > "$R/board/real-test.md"
printf '%s\n' "# A1" > "$R/board/A1-feat.md"
printf '%s\n' '{"host": "test-host.example"}' > "$R/tmp/realtest/machines.json"
printf 'acme-orchestrator\tw1:p1\n' > "$R/state/panes.tsv"
sums "$R" > "$SCRATCH/before.sums"

# --- The factory of the product, out of that round ------------------------------------------------

P="$SCRATCH/product"
init --new-product "$P" --from "$R"
expect_eq "--new-product --from makes the factory of a product out of the folder of a round" "$?" "0"
expect_eq "the folder of the round is as it was: it is only read" "$(sums "$R")" "$(cat "$SCRATCH/before.sums")"
expect_eq "the product has the plan, the team, the settings, and what the round had of its own" "$(files "$P/factory")" \
  "./PLAN.md ./bin/usage-report.sh ./checks/lockfile.status.sh ./docs/direction.md ./docs/logo.bin ./factory.env ./hooks/pre-e2e.sh ./skills/panel-guide/SKILL.md ./team.tsv "
expect_eq "and the pages of a product" "$(cd "$P" && find . -maxdepth 1 | LC_ALL=C sort | tr '\n' ' ')" \
  ". ./.gitattributes ./.gitignore ./.skeleton ./LESSONS.md ./README.md ./factory ./rounds "
expect_eq "the template that each file was taken from is recorded, for the files that have one" "$(files "$P/.skeleton")" \
  "./.seen ./PLAN.md ./factory.env ./team.tsv "
expect_eq "with a line for each in the list of the templates that the product has seen" "$(wc -l < "$P/.skeleton/.seen" | tr -d ' ')" "3"
for rel in PLAN.md team.tsv factory.env; do
  expect_eq "$rel is recorded as taken from the template of now" "$(cmp -s "$P/.skeleton/$rel" "$T/$rel"; echo $?)" "0"
done

# The placeholders are back where the round had filled them.
expect_no_grep "the plan does not name the folder of the round" "$R" "$P/factory/PLAN.md"
expect_grep "its title is the template's, also when the round had changed it" '^# \{\{NAME\}\} — factory plan$' "$P/factory/PLAN.md"
expect_grep "a line that the round left alone is the template's line again" '^Factory folder: `\{\{FACTORY\}\}`' "$P/factory/PLAN.md"
expect_grep "in a line of the round the path of the folder is the placeholder, and so is an agent" \
  '^- \{\{PREFIX\}\}reviewer reads the checklist of the product, `\{\{FACTORY\}\}/board/checklist\.md`' "$P/factory/PLAN.md"
expect_grep "the home of whoever ran the round is ~ in the plan" 'checked out at `~/dev/app`' "$P/factory/PLAN.md"
expect_eq "the goal is the template's again" "$(part Goal "$P/factory/PLAN.md")" "$(part Goal "$T/PLAN.md")"
expect_eq "and so is the queue" "$(part Queue "$P/factory/PLAN.md")" "$(part Queue "$T/PLAN.md")"
expect_grep "a section of the product stays" '^## Product decisions$' "$P/factory/PLAN.md"
expect_eq "every other section is as the round had it" "$(part Repositories "$P/factory/PLAN.md")" "$(part Repositories "$T/PLAN.md")"
expect_grep "the team has the models of the round, and the placeholder of the prefix" \
  '^\{\{PREFIX\}\}orchestrator	orchestrator	pi	herdr	--name \{name\} --model acme/large ' "$P/factory/team.tsv"
expect_no_grep "and no name of the round's agents" '(^|[^a-z])acme-[a-z]' "$P/factory/team.tsv"
expect_grep "factory.env has what the round set" '^BRANCH_PREFIX="acme"$' "$P/factory/factory.env"
expect_grep "and not the name of the round" '^ROUND="\{\{NAME\}\}"$' "$P/factory/factory.env"
expect_grep "nor the label that the round gave to its tab" '^TAB_LABEL="\{\{NAME\}\}"$' "$P/factory/factory.env"
expect_grep "nor its prefix" '^AGENT_PREFIX="\{\{PREFIX\}\}"$' "$P/factory/factory.env"
expect_grep "a hook of the round has the placeholders too" '^# Before the end-to-end suite: \{\{PREFIX\}\}tester stops the stack of \{\{FACTORY\}\}\.$' "$P/factory/hooks/pre-e2e.sh"
if [ -x "$P/factory/hooks/pre-e2e.sh" ] && [ -x "$P/factory/bin/usage-report.sh" ]; then pass "what could be run can still be run"
else fail "what could be run can still be run" "$(ls -l "$P/factory/hooks" "$P/factory/bin")"; fi
expect_eq "a file that is not text is copied as it is" "$(cmp -s "$R/docs/logo.bin" "$P/factory/docs/logo.bin"; echo $?)" "0"

# What it says, for a person to decide.
expect_grep "it says what it took" '^  taken into factory/: PLAN\.md, team\.tsv, factory\.env, ' "$SCRATCH/init.out"
expect_grep "a file of the round that the plan names is listed, and not taken: it may be the record of one round" \
  '^  the plan names these files of the round, and they were not taken: board/checklist\.md, board/real-test\.md, tmp/realtest/machines\.json$' "$SCRATCH/init.out"
expect_grep "a file with a private key is not taken, and it says so" 'not taken: docs/access\.md \(it holds a private key\)' "$SCRATCH/init.out"
expect_grep "it names the sections that the template does not have" '^  sections of the plan that the template does not have: Product decisions$' "$SCRATCH/init.out"
expect_grep "and the lines that still name the round" '^  1 line\(s\) of the plan still name the round, "old-r3"' "$SCRATCH/init.out"
expect_grep "it says where the home was named, and where it is ~ now" 'is named in: PLAN\.md \(1, now ~\), docs/direction\.md \(1, now ~\)' "$SCRATCH/init.out"
expect_grep "a role that the round has otherwise than the skill is listed, with the size of the difference, and not taken" \
  '^    roles/monitor\.md \(\+1 -1\)$' "$SCRATCH/init.out"
expect_grep "with the command that takes it" "To take one: factory-init.sh --take <path> --from $R --product $P" "$SCRATCH/init.out"
expect_grep "it ends with what to do next" 'start a round: .* --product ' "$SCRATCH/init.out"

# The documents of the round that last, taken by name as the list says.
init --take board/real-test.md --take board/checklist.md --from "$R" --product "$P"
expect_eq "--take brings the documents that the plan names into the product" "$?" "0"
expect_grep "at their path, with the placeholders" '^Run it from \{\{FACTORY\}\}, as \{\{PREFIX\}\}tester\.$' "$P/factory/board/real-test.md"
expect_eq "a file that has no template has none recorded" "$(files "$P/.skeleton")" "./.seen ./PLAN.md ./factory.env ./team.tsv "

# --- A round from that product --------------------------------------------------------------------

W="$SCRATCH/factory-new"
init "$W" --product "$P" --name "new-r4" --prefix nx
expect_eq "a round starts from the product" "$?" "0"
expect_grep "its plan has its own folder" "^- nx-reviewer reads the checklist of the product, \`$W/board/checklist\\.md\`" "$W/PLAN.md"
expect_grep "its team has its own prefix, and the models of the product" '^nx-orchestrator	orchestrator	pi	herdr	--name \{name\} --model acme/large ' "$W/team.tsv"
expect_grep "its settings have its own name" '^ROUND="new-r4"$' "$W/factory.env"
expect_grep "and what the product set" '^BRANCH_PREFIX="acme"$' "$W/factory.env"
expect_grep "the hook names its own tester and its own folder" "^# Before the end-to-end suite: nx-tester stops the stack of $W\\.\$" "$W/hooks/pre-e2e.sh"
expect_exists "the document that the plan names is where the plan says" "$W/board/real-test.md"
expect_exists "the script of the product is in bin/, next to those of the skill" "$W/bin/usage-report.sh"
expect_gone "the script that adopts is not a script of a round" "$W/bin/factory-adopt.py"
expect_grep "the role that was not taken is the skill's" '/usage' "$W/roles/monitor.md"

# --- One file of a round, into the product ----------------------------------------------------------

init --take roles/monitor.md --from "$R" --product "$P"
expect_eq "--take brings one file of a round into the product" "$?" "0"
expect_grep "the role has the change of the round" '/credits' "$P/factory/roles/monitor.md"
expect_grep "and the placeholder where the round had its name" '^# Role: MONITOR — \{\{NAME\}\}$' "$P/factory/roles/monitor.md"
expect_eq "it differs from the template by that change alone" "$(diff "$T/roles/monitor.md" "$P/factory/roles/monitor.md" | grep -c '^[<>]')" "2"
expect_eq "the template is recorded as what it was taken from" "$(cmp -s "$P/.skeleton/roles/monitor.md" "$T/roles/monitor.md"; echo $?)" "0"
expect_eq "the template of the role is one that the product has seen" "$(grep -c '  roles/monitor.md$' "$P/.skeleton/.seen")" "1"
git init -q "$P"; tgit -C "$P" add -A; tgit -C "$P" commit -q -m "the factory of the product"
init --update-product "$P"
expect_eq "the product is up to date with the skill" "$?" "0"
before=$(files "$P")
# The name of a file is the one that the folder has for it: a disk that does not tell a
# capital from a small letter would let retro.md pass for RETRO.md, the record of the round.
for wrong in retro.md Roles/monitor.md Bin/agents.py State/panes.tsv; do
  init --take "$wrong" --from "$R" --product "$P"
  expect_eq "$wrong is not a name that the folder of the round has: it is not taken" "$?" "1"
done
init --take bin/agents.py --from "$R" --product "$P"
expect_eq "a script of the skill is not taken" "$?" "1"
expect_grep "it says why" 'bin/agents\.py is not taken: it is a script of the skill' "$SCRATCH/init.out"
init --take RETRO.md --from "$R" --product "$P"
expect_eq "nor is the record of a round" "$?" "1"
init --take PLAN.md --from "$R" --product "$P"
expect_eq "nor a file that the product already has" "$?" "1"
expect_grep "it says to bring the change by hand" 'the product already has factory/PLAN\.md: bring the change there by hand' "$SCRATCH/init.out"
init --take ../factory-new/PLAN.md --from "$R" --product "$P"
expect_eq "nor a path outside the folder of the round" "$?" "1"
init --take state/panes.tsv --from "$R" --product "$P"
expect_eq "nor what the scripts of the round remember" "$?" "1"
init --take docs/access.md --from "$R" --product "$P"
expect_eq "nor a file with a private key, even when it is asked by name" "$?" "1"
init --take roles/reviewer.md --take bin/agents.py --from "$R" --product "$P"
expect_eq "when one of the files is refused" "$?" "1"
expect_eq "nothing was written by any of these" "$(files "$P")" "$before"
init --take roles/spec.md --from "$R" --product "$P"
expect_eq "a file that is as the template has it is not a mistake" "$?" "0"
expect_grep "there is nothing to take, and it says so" 'roles/spec\.md is as the template of the skill has it: there is nothing to take' "$SCRATCH/init.out"
expect_gone "and nothing is written" "$P/factory/roles/spec.md"
init --take tmp/realtest/machines.json --from "$R" --product "$P"
expect_eq "a file of tmp/ is taken when it is asked by name" "$?" "0"
expect_exists "at its path" "$P/factory/tmp/realtest/machines.json"

# --- What is refused -----------------------------------------------------------------------------------

init --new-product "$P" --from "$R"
expect_eq "a folder that is already the factory of a product is not made again" "$?" "1"
mkdir "$SCRATCH/not-a-round"
init --new-product "$SCRATCH/other" --from "$SCRATCH/not-a-round"
expect_eq "a folder that is not the factory folder of a round is not adopted" "$?" "1"
expect_grep "it says what is missing" 'is not the factory folder of a round: it has no PLAN\.md' "$SCRATCH/init.out"
expect_gone "and no product is made" "$SCRATCH/other"
init --new-product "$R/product" --from "$R"
expect_eq "the factory of a product is not made inside the folder of a round" "$?" "1"
expect_gone "nothing is made there" "$R/product"
init "$SCRATCH/w3" --from "$R"
expect_eq "--from goes with --new-product or with --take" "$?" "2"
init --take roles/monitor.md --product "$P"
expect_eq "--take needs the folder of the round" "$?" "2"
init --take roles/monitor.md --from "$R"
expect_eq "and the product" "$?" "2"
expect_eq "the folder of the round is still as it was" "$(sums "$R")" "$(cat "$SCRATCH/before.sums")"

# --- What a round has that is not a plain text of its own ---------------------------------------------

L="$SCRATCH/factory-odd"
init "$L" --name "odd-r1" --prefix acme
mkdir -p "$L/docs" "$SCRATCH/elsewhere"
printf '%s\n' "# A note of somebody else" > "$SCRATCH/elsewhere/note.md"
ln -s "$SCRATCH/elsewhere" "$L/docs/shared"
ln -s "$SCRATCH/elsewhere/note.md" "$L/hooks/linked.md"
rm -rf "$L/checks"; ln -s "$SCRATCH/elsewhere" "$L/checks"
# A hook in ISO-8859-1, with the path of the round and the name of an agent.
printf '# caf\351: run from %s as acme-tester\n' "$L" > "$L/hooks/latin.sh"
printf '# caf\351: run from {{FACTORY}} as {{PREFIX}}tester\n' > "$SCRATCH/latin.expected"
# A plan with one byte that is not UTF-8, and two folders whose path begins as the round's does.
printf 'Its designs are in %s-designs/panel.fig, and its caf\351 is closed.\n' "$L" >> "$L/PLAN.md"
printf 'The notes of the round before are in %s.bak/RETRO.md, and this round worked in %s.\n' "$L" "$L" >> "$L/PLAN.md"
# A key in a text that is large, a file too large to read, and one that cannot be read.
{ printf '%s%s\n' '-----BEGIN OPENSSH PRIV' 'ATE KEY-----'; head -c 300000 /dev/zero | tr '\0' 'a'; } > "$L/docs/big.md"
head -c 2200000 /dev/zero > "$L/docs/huge.bin"
echo "a secret of the machine" > "$L/docs/unreadable.md"; chmod 000 "$L/docs/unreadable.md"
echo "# changed by the round" >> "$L/bin/agents.py"
init --new-product "$SCRATCH/product-odd" --from "$L"
code=$?
chmod 644 "$L/docs/unreadable.md"
O="$SCRATCH/product-odd/factory"
expect_eq "a round with links, other encodings and files that cannot be taken is adopted" "$code" "0"
expect_eq "the product has its plan, its team and its hook, and nothing that a link leads to" "$(files "$O")" "./PLAN.md ./hooks/latin.sh ./team.tsv "
expect_grep "it says which links it did not follow" 'not read, because a link leads there: hooks/linked\.md, checks/, docs/shared/$' "$SCRATCH/init.out"
expect_eq "a text that is not UTF-8 gets the placeholders, and keeps its bytes" "$(cmp -s "$O/hooks/latin.sh" "$SCRATCH/latin.expected"; echo $?)" "0"
expect_grep "a plan with a byte that is not UTF-8 is still read as the plan: it has the placeholders" '^Factory folder: `\{\{FACTORY\}\}`' "$O/PLAN.md"
expect_eq "its goal is the template's" "$(part Goal "$O/PLAN.md")" "$(part Goal "$T/PLAN.md")"
expect_grep "a path that only begins as the folder's is another folder: it has no placeholder" "designs are in $L-designs/panel\.fig" "$O/PLAN.md"
expect_grep "nor has one whose name goes on after a dot, while the dot that ends a sentence ends the path of the folder" \
  "are in $L\.bak/RETRO\.md, and this round worked in \{\{FACTORY\}\}\.\$" "$O/PLAN.md"
expect_grep "a key is seen in a large text too" 'docs/big\.md \(it holds a private key\)' "$SCRATCH/init.out"
expect_grep "a file that is too large is not taken, and it says so" 'docs/huge\.bin \(it is larger than 2 MB\)' "$SCRATCH/init.out"
if [ "$(id -u)" != 0 ]; then
  expect_grep "nor is a file that cannot be read" 'docs/unreadable\.md \(it cannot be read\)' "$SCRATCH/init.out"
fi
expect_grep "a script of the skill that the round changed is listed: it is a proposal to the skill" \
  '^  the round has these scripts otherwise than the skill has them now: bin/agents\.py$' "$SCRATCH/init.out"
init --take docs/shared/note.md --from "$L" --product "$SCRATCH/product-odd"
expect_eq "a file behind a link is not taken, also when it is asked by name" "$?" "1"
ln -s "$SCRATCH/outside.md" "$O/roles-note.md"
init --take hooks/README.md --from "$L" --product "$SCRATCH/product-odd"
expect_eq "nothing is taken into a product whose factory/ has a link" "$?" "1"
expect_gone "and nothing is written where the link leads" "$SCRATCH/outside.md"
rm "$O/roles-note.md"

# A round without factory.env: the team says the prefix of its agents.
N="$SCRATCH/factory-no-env"
init "$N" --name "no-env" --prefix acme
rm "$N/factory.env"
init --new-product "$SCRATCH/product-no-env" --from "$N"
expect_grep "the team of the product has the placeholder, and not the prefix twice" '^\{\{PREFIX\}\}orchestrator	orchestrator	' "$SCRATCH/product-no-env/factory/team.tsv"
expect_grep "it says where it read the prefix" 'does not say the prefix of its agents: the team says that it is "acme-"' "$SCRATCH/init.out"

# --- A round whose agents had no prefix ----------------------------------------------------------------

init "$SCRATCH/factory-plain" --name "plain"
init --new-product "$SCRATCH/product-plain" --from "$SCRATCH/factory-plain"
expect_eq "its team is the template's: the round changed nothing" "$(cmp -s "$SCRATCH/product-plain/factory/team.tsv" "$T/team.tsv"; echo $?)" "0"
sed 's|^orchestrator	\(.*\)<provider/model>|orchestrator	\1acme/small|' "$SCRATCH/factory-plain/team.tsv" > "$SCRATCH/team.new" && mv "$SCRATCH/team.new" "$SCRATCH/factory-plain/team.tsv"
init --new-product "$SCRATCH/product-plain-2" --from "$SCRATCH/factory-plain"
expect_grep "a row that the round changed gets the placeholder of the prefix before its name" \
  '^\{\{PREFIX\}\}orchestrator	orchestrator	pi	herdr	--name \{name\} --model acme/small ' "$SCRATCH/product-plain-2/factory/team.tsv"
expect_eq "and so is its plan" "$(cmp -s "$SCRATCH/product-plain/factory/PLAN.md" "$T/PLAN.md"; echo $?)" "0"
expect_gone "settings that are the template's are not taken" "$SCRATCH/product-plain/factory/factory.env"

# --- Updating an existing product file with --take --update -----------------------------------

printf '#!/usr/bin/env bash\n# Updated hook from %s for nx-tester\necho ok\n' "$R" > "$R/hooks/pre-e2e.sh"
chmod +x "$R/hooks/pre-e2e.sh"
before_hook=$(cat "$P/factory/hooks/pre-e2e.sh")
init --take hooks/pre-e2e.sh --from "$R" --product "$P"
expect_eq "--take without --update still refuses an existing product file" "$?" "1"
expect_grep "and hints at --update" 'or pass --update' "$SCRATCH/init.out"
expect_eq "leaving the existing file untouched" "$(cat "$P/factory/hooks/pre-e2e.sh")" "$before_hook"

init --take hooks/pre-e2e.sh --update --from "$R" --product "$P"
expect_eq "--take --update replaces an existing product file" "$?" "0"
expect_grep "reporting it as updated" '^  updated in factory/, as asked: hooks/pre-e2e\.sh$' "$SCRATCH/init.out"
expect_grep "with placeholders restored in the updated file" '^# Updated hook from \{\{FACTORY\}\}' "$P/factory/hooks/pre-e2e.sh"
expect_eq "and keeping its executable bit" "$(if [ -x "$P/factory/hooks/pre-e2e.sh" ]; then echo yes; else echo no; fi)" "yes"

# Updating a file that has a template also keeps .skeleton/ in sync.
printf '\n# Second edit of monitor\n' >> "$R/roles/monitor.md"
init --take roles/monitor.md --update --from "$R" --product "$P"
expect_eq "--take --update also updates a template-backed file" "$?" "0"
expect_grep "carrying the new edit" '^# Second edit of monitor$' "$P/factory/roles/monitor.md"
expect_eq "and keeping its .skeleton/ copy equal to the template" "$(cmp -s "$P/.skeleton/roles/monitor.md" "$T/roles/monitor.md"; echo $?)" "0"

# --update never weakens safety guards: symlinks, skill scripts, RETRO.md, private keys, bad flags.
init --take bin/agents.py --update --from "$R" --product "$P"
expect_eq "--take --update still refuses a script of the skill" "$?" "1"
init --take RETRO.md --update --from "$R" --product "$P"
expect_eq "--take --update still refuses RETRO.md" "$?" "1"
init --take docs/access.md --update --from "$R" --product "$P"
expect_eq "--take --update still refuses a file with a private key" "$?" "1"
init --update "$SCRATCH/w-bad-update"
expect_eq "--update without --take is rejected" "$?" "2"

finish
