#!/usr/bin/env bash
# shellcheck disable=SC2016  # the backticks in the lines are those of the plan
# product.test.sh — the factory of a product: a folder that lasts from round to round. It is
# laid over the templates of the skill when a round starts, and a three-way merge brings in
# what the skill changed since the product took a template.
#
# In three rounds of one product a third of the plan was copied by hand from the round
# before, and the same change to a role was made twice. In another product four rounds ran
# in one folder, where their boards, their numbers and their worktrees got mixed.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"
scratch
INIT="$SKILL/scripts/factory-init.sh"
if ! grep -q -- '--new-product' "$INIT" 2> /dev/null; then
  printf 'skip  this tree knows no factory of a product\n'
  finish
fi

P="$SCRATCH/product"; W="$SCRATCH/work"
# The rounds of this file are never closed: each start says --with-open-rounds, so that what
# is refused is what the test is about. close.test.sh has the refusal of an open round.
init() { "$INIT" "$@" > "$SCRATCH/init.out" 2>&1; }
# change <file> <old> <new>: the one place of the file that says <old> says <new>.
change() {
  python3 - "$1" "$2" "$3" <<'PY'
import sys
path, old, new = sys.argv[1:4]
text = open(path, encoding="utf-8").read()
if text.count(old) != 1:
    sys.exit("%s: %d places say %r" % (path, text.count(old), old))
open(path, "w", encoding="utf-8").write(text.replace(old, new))
PY
}
# files <folder>: every file under it that would be committed, on one line. .open-rounds is
# of one machine: the product notes there the rounds that are open.
files() { (cd "$1" && find . -type f ! -name .open-rounds | LC_ALL=C sort | tr '\n' ' '); }

# --- A new one ---------------------------------------------------------------------------------

init --new-product "$P"
expect_eq "--new-product makes the factory of a product" "$?" "0"
expect_eq "its plan is the template of the skill, placeholders and all" "$(cmp "$P/factory/PLAN.md" "$SKILL/assets/factory/PLAN.md" 2>&1)" ""
expect_eq "and it keeps the template that the plan was taken from" "$(cmp "$P/.skeleton/PLAN.md" "$SKILL/assets/factory/PLAN.md" 2>&1)" ""
expect_eq "so with the team" "$(cmp "$P/factory/team.tsv" "$P/.skeleton/team.tsv" 2>&1)" ""
expect_exists "a page says what goes where" "$P/README.md"
expect_exists "it has a place for its lessons" "$P/LESSONS.md"
expect_exists "and one for what stays of its rounds" "$P/rounds"
expect_grep "what is of one person and one machine stays out of its history" '^local\.env$' "$P/.gitignore"
echo "of the product" > "$P/factory/own"
before=$(files "$P")
init --new-product "$P"
expect_eq "a folder that is one already is refused" "$?" "1"
expect_eq "and left as it is" "$(files "$P")" "$before"
rm "$P/factory/own"

# --- A round from it -----------------------------------------------------------------------------

change "$P/factory/PLAN.md" 'edit generated or vendored files by hand: <paths>;' 'edit generated or vendored files by hand: `dist/` and the lockfile;'
mkdir -p "$P/factory/hooks" "$P/factory/checks" "$P/factory/bin" "$P/factory/docs"
echo '# the pre hook of the end-to-end stack' > "$P/factory/hooks/e2e.pre.sh"
echo 'echo "a line of the product"' > "$P/factory/checks/own.status.sh"
printf '%s\n' '#!/usr/bin/env bash' 'echo "a tool of the product"' > "$P/factory/bin/product-tool.sh"
chmod +x "$P/factory/bin/product-tool.sh"
echo 'The direction of the product. The folder of the round is {{FACTORY}}.' > "$P/factory/docs/direction.md"
printf '\000\001\002{{FACTORY}}\n' > "$P/factory/docs/picture.bin"
before=$(files "$P")

init "$W" --product "$P" --with-open-rounds --name "round one" --prefix t
expect_eq "a round starts from the product" "$?" "0"
expect_grep "its plan is the product's" 'by hand: `dist/` and the lockfile;' "$W/PLAN.md"
expect_grep "with the folder of the round in it" "^Factory folder: \`$W\`" "$W/PLAN.md"
expect_grep "the team carries the prefix of the round" '^t-orchestrator	orchestrator	' "$W/team.tsv"
expect_eq "no placeholder is left in what is text" "$(grep -rIlE '\{\{(FACTORY|NAME|PREFIX)\}\}' "$W" | tr '\n' ' ')" ""
expect_exists "the hook of the product is there" "$W/hooks/e2e.pre.sh"
expect_grep "a document of the product names the folder of the round" "is $W\.\$" "$W/docs/direction.md"
expect_eq "what is not text is copied as it is" "$(cmp "$P/factory/docs/picture.bin" "$W/docs/picture.bin" 2>&1)" ""
expect_eq "a script of the product can still be run" "$("$W/bin/product-tool.sh" 2>&1)" "a tool of the product"
missing=""
for script in "$SKILL"/scripts/*; do
  name=$(basename "$script")
  # factory-init.sh and factory-adopt.py make factories: they are not the scripts of a round.
  case "$name" in factory-*) continue ;; esac
  if [ ! -x "$W/bin/$name" ]; then missing="$missing $name"; fi
done
expect_eq "next to every script of a round that the skill has" "$missing" ""
expect_grep "the folder says which product it was made from" "^product: $P\$" "$W/state/origin"
expect_grep "and which version of the skill" '^skill: [0-9]+\.[0-9]+\.[0-9]+$' "$W/state/origin"
env -u HERDR_ENV "$W/bin/factory" status > "$SCRATCH/status.out" 2>&1
expect_eq "bin/factory status runs in the folder of the round" "$?" "0"
expect_grep "and runs the check of the product" '^  ! own: a line of the product$' "$SCRATCH/status.out"
expect_eq "the round wrote nothing in the product that would be committed" "$(files "$P")" "$before"
expect_grep "the product notes, on this machine, that the round is open" "^$W	round one	" "$P/.open-rounds"

echo "a line of the round" >> "$W/PLAN.md"
init "$W" --product "$P" --with-open-rounds --name "round one" --prefix t
expect_grep "a second run keeps what is there" '^a line of the round$' "$W/PLAN.md"

# --- What a round refuses, before it makes anything ----------------------------------------------

init "$P/work" --product "$P" --with-open-rounds
expect_eq "a round inside the folder of the product is refused" "$?" "1"
expect_gone "and no folder is left there" "$P/work"
cp "$SKILL/scripts/agents.py" "$P/factory/bin/agents.py"
init "$SCRATCH/w2" --product "$P" --with-open-rounds
expect_eq "a product with a script that has the name of one of the skill's is refused" "$?" "1"
expect_grep "with the reason" 'factory/bin/agents\.py: a script of the skill is not replaced by a product' "$SCRATCH/init.out"
expect_gone "before anything is made" "$SCRATCH/w2"
init "$SCRATCH/w2" --product "$P" --with-open-rounds --as-it-is
expect_eq "also when it is told --as-it-is, which is about the templates" "$?" "1"
rm "$P/factory/bin/agents.py"
init "$SCRATCH/w2" --product "$SCRATCH/nowhere"
expect_eq "a folder that is not the factory of a product is refused" "$?" "1"
expect_grep "with what makes one" 'has no factory/\. --new-product makes one' "$SCRATCH/init.out"

# --- A newer skill ----------------------------------------------------------------------------------
# A copy of this skill, with a sentence more in a template that the product took.

mkdir "$SCRATCH/skill2"
cp -R "$SKILL/SKILL.md" "$SKILL/assets" "$SKILL/scripts" "$SCRATCH/skill2/"
change "$SCRATCH/skill2/assets/factory/PLAN.md" 'so that the scripts can read them.' 'so that the scripts can read them. A sentence of a newer skill.'
init2() { "$SCRATCH/skill2/scripts/factory-init.sh" "$@" > "$SCRATCH/init.out" 2>&1; }

init2 "$SCRATCH/w3" --product "$P" --with-open-rounds
expect_eq "a round is refused when the skill changed a template that the product took" "$?" "1"
expect_grep "it names the file, and the way out" 'factory/PLAN\.md\. Run .* --update-product ' "$SCRATCH/init.out"
expect_gone "and nothing is made" "$SCRATCH/w3"
init2 "$SCRATCH/w3" --product "$P" --with-open-rounds --as-it-is
expect_eq "--as-it-is starts the round on the product's plan as it is" "$?" "0"
expect_no_grep "without the sentence of the newer skill" 'A sentence of a newer skill' "$SCRATCH/w3/PLAN.md"

# The update changes files in place: it wants a repository, and nothing that is not committed.
init2 --update-product "$P"
expect_eq "a product that is in no repository is not updated" "$?" "1"
expect_grep "it says what git is for here" 'is not in a git repository\. The update changes its files in place' "$SCRATCH/init.out"
expect_no_grep "and nothing was merged" 'A sentence of a newer skill' "$P/factory/PLAN.md"
commit_product() { if [ ! -d "$P/.git" ]; then git init -q "$P"; fi; tgit -C "$P" add -A; tgit -C "$P" commit -q -m "$1"; }
commit_product "the factory of the product"
echo "a line that nobody committed" >> "$P/factory/team.tsv"
init2 --update-product "$P"
expect_eq "nor is one with a change in factory/ that is not committed" "$?" "1"
expect_grep "it says to commit first, so that the update is one change to read" 'has changes that are not committed: commit them or take them back first' "$SCRATCH/init.out"
git -C "$P" checkout -q -- factory/team.tsv
init2 --update-product "$P"
expect_eq "--update-product brings the change in" "$?" "0"
expect_grep "the product's plan has the sentence of the newer skill" 'A sentence of a newer skill' "$P/factory/PLAN.md"
expect_grep "and still what the product wrote" 'by hand: `dist/` and the lockfile;' "$P/factory/PLAN.md"
expect_eq "the template that it keeps is the newer one" "$(cmp "$P/.skeleton/PLAN.md" "$SCRATCH/skill2/assets/factory/PLAN.md" 2>&1)" ""
expect_grep "it says which file changed, for the operator to read" "the skill's changes are in: factory/PLAN\.md\." "$SCRATCH/init.out"
init2 "$SCRATCH/w4" --product "$P" --with-open-rounds
expect_eq "a round then starts" "$?" "0"
expect_grep "with both in its plan" 'A sentence of a newer skill' "$SCRATCH/w4/PLAN.md"
commit_product "what the newer skill changed"
init2 --update-product "$P"
expect_eq "a second update has nothing to bring" "$?" "0"
expect_grep "and says so" 'up to date with the skill: 2 file' "$SCRATCH/init.out"

# Somebody else still has the older skill. Its template is one that the product has had
# already: to merge it would take the newer skill's sentence out again.
init "$SCRATCH/w-older" --product "$P" --with-open-rounds
expect_eq "a round from a skill that is older than the product is refused" "$?" "1"
expect_grep "it says that the skill is the older one, and not to update" 'the skill that runs is older than this product.*factory/PLAN\.md\. Install the newer skill' "$SCRATCH/init.out"
expect_gone "and nothing is made" "$SCRATCH/w-older"
init --update-product "$P"
expect_eq "an update from the older skill merges nothing" "$?" "1"
expect_grep "it says why" 'OLDER SKILL for: factory/PLAN\.md\.' "$SCRATCH/init.out"
expect_grep "the sentence of the newer skill is still in the plan" 'A sentence of a newer skill' "$P/factory/PLAN.md"
expect_eq "and the product has no change to commit" "$(git -C "$P" status --porcelain -- factory .skeleton)" ""
init "$SCRATCH/w-older" --product "$P" --with-open-rounds --as-it-is
expect_eq "--as-it-is starts the round from the older skill on the product as it is" "$?" "0"

# --- The skill and the product changed the same line ---------------------------------------------

cp -R "$SCRATCH/skill2" "$SCRATCH/skill3"
change "$SCRATCH/skill3/assets/factory/PLAN.md" 'edit generated or vendored files by hand: <paths>;' 'edit generated or vendored files by hand, ever: <paths>;'
init3() { "$SCRATCH/skill3/scripts/factory-init.sh" "$@" > "$SCRATCH/init.out" 2>&1; }

init3 --update-product "$P"
expect_eq "an update that meets a conflict ends with status 1" "$?" "1"
expect_grep "it names the file" 'CONFLICT in: factory/PLAN\.md\.' "$SCRATCH/init.out"
expect_grep "the file has the product's line between markers" '^<<<<<<< this product$' "$P/factory/PLAN.md"
expect_grep "and the skill's" '^>>>>>>> the skill, now$' "$P/factory/PLAN.md"
init3 "$SCRATCH/w5" --product "$P" --with-open-rounds
expect_eq "a round is refused on a file that has the markers" "$?" "1"
expect_grep "with the file" 'still have the markers of a conflict: factory/PLAN\.md\.' "$SCRATCH/init.out"
expect_gone "and nothing is made" "$SCRATCH/w5"
init3 "$SCRATCH/w5" --product "$P" --with-open-rounds --as-it-is
expect_eq "also when it is told --as-it-is" "$?" "1"
# Somebody commits the file with its markers, and runs the update again.
commit_product "a conflict that nobody decided"
init3 --update-product "$P"
expect_eq "a second update does not call the conflict settled" "$?" "1"
expect_grep "it says that the markers are still there" 'STILL IN CONFLICT: factory/PLAN\.md\.' "$SCRATCH/init.out"

# The operator decides for the product's line, and removes the markers.
python3 - "$P/factory/PLAN.md" <<'PY'
import sys
out, keep = [], True
for line in open(sys.argv[1], encoding="utf-8"):
    if line.startswith("<<<<<<< "):
        keep = True
    elif line.startswith("=======") or line.startswith("||||||| "):
        keep = False
    elif line.startswith(">>>>>>> "):
        keep = True
    elif keep:
        out.append(line)
open(sys.argv[1], "w", encoding="utf-8").write("".join(out))
PY
# A line of equals signs that was left behind is still the middle of a conflict.
echo "=======" >> "$P/factory/PLAN.md"
init3 "$SCRATCH/w5" --product "$P" --with-open-rounds
expect_eq "a round is refused on a file where only the middle marker was left" "$?" "1"
sed '$d' "$P/factory/PLAN.md" > "$SCRATCH/PLAN.fixed" && cp "$SCRATCH/PLAN.fixed" "$P/factory/PLAN.md"
commit_product "the operator decided"
init3 --update-product "$P"
expect_eq "once the markers are gone the update is content" "$?" "0"
init3 "$SCRATCH/w5" --product "$P" --with-open-rounds
expect_eq "and a round starts" "$?" "0"
expect_grep "on the line that the operator chose" 'by hand: `dist/` and the lockfile;' "$SCRATCH/w5/PLAN.md"

# --- A template that the product takes later --------------------------------------------------------

mkdir -p "$P/factory/roles"
cp "$SCRATCH/skill3/assets/factory/roles/reviewer.md" "$P/factory/roles/reviewer.md"
echo "On this product, read the direction before the first review." >> "$P/factory/roles/reviewer.md"
init3 "$SCRATCH/w6" --product "$P" --with-open-rounds
expect_eq "a round starts with a role that the product took" "$?" "0"
expect_grep "the role of the round is the product's" '^On this product, read the direction before the first review\.$' "$SCRATCH/w6/roles/reviewer.md"
expect_no_grep "with its placeholders filled" '\{\{FACTORY\}\}' "$SCRATCH/w6/roles/reviewer.md"
commit_product "a role of the product"
init3 --update-product "$P"
expect_eq "the update sees the role for the first time" "$?" "0"
expect_grep "and says that it took it as made from the template of now" 'seen for the first time.*: factory/roles/reviewer\.md' "$SCRATCH/init.out"
expect_eq "it keeps the template from now on" "$(cmp "$P/.skeleton/roles/reviewer.md" "$SCRATCH/skill3/assets/factory/roles/reviewer.md" 2>&1)" ""
expect_grep "and leaves the role as the product wrote it" '^On this product, read the direction' "$P/factory/roles/reviewer.md"

# --- What the files of a product may be -------------------------------------------------------------
commit_product "the role, with its template"

# A document of the product that shows a conflict is not a file with a conflict: only a file
# that has a template is ever merged.
mkdir -p "$P/factory/docs"
printf '%s\n' "When a merge stops, the file has lines like these:" "<<<<<<< HEAD" "=======" ">>>>>>> theirs" > "$P/factory/docs/merging.md"
# One byte that is not UTF-8, in a file of the product's own.
printf 'caf\351 for {{PREFIX}}tester in {{FACTORY}}\n' > "$P/factory/docs/latin.txt"
init3 "$SCRATCH/w7" --product "$P" --with-open-rounds --prefix q
expect_eq "a round starts with a document that shows the markers of a conflict, and with a text that is not UTF-8" "$?" "0"
printf 'caf\351 for q-tester in %s\n' "$SCRATCH/w7" > "$SCRATCH/latin.expected"
expect_eq "the text has its placeholders filled, and its bytes as they were" "$(cmp -s "$SCRATCH/w7/docs/latin.txt" "$SCRATCH/latin.expected"; echo $?)" "0"
expect_exists "the folder is whole: it has its scripts" "$SCRATCH/w7/bin/agents.py"
expect_exists "and says where it came from" "$SCRATCH/w7/state/origin"

# A link in factory/: what the checks read would not be what the round gets.
ln -s "$SCRATCH/elsewhere.md" "$P/factory/docs/linked.md"
init3 "$SCRATCH/w8" --product "$P" --with-open-rounds
expect_eq "a product with a link in factory/ is refused" "$?" "1"
expect_grep "it says that the files of a product are files" 'is a link, or has a link in it: the files of a product are files' "$SCRATCH/init.out"
expect_gone "and nothing is made" "$SCRATCH/w8"
rm "$P/factory/docs/linked.md"
# A folder with the name of a script of the skill, and the same name with a capital.
mkdir -p "$P/factory/bin/agents.py"; echo "x" > "$P/factory/bin/agents.py/inside"
init3 "$SCRATCH/w8" --product "$P" --with-open-rounds
expect_eq "a folder of the product with the name of a script of the skill is refused" "$?" "1"
rm -rf "$P/factory/bin/agents.py"
mkdir -p "$P/factory/Bin"; echo "x" > "$P/factory/Bin/Agents.py"
init3 "$SCRATCH/w8" --product "$P" --with-open-rounds
expect_eq "so is the name of a script with other capitals: some disks do not tell them apart" "$?" "1"
rm -rf "$P/factory/Bin"

# --- What the command line refuses -------------------------------------------------------------------

init --new-product "$SCRATCH/one" --product "$SCRATCH/two"
expect_eq "two folders for a product are a mistake of the caller" "$?" "2"
expect_gone "nothing is made of the first" "$SCRATCH/one"
expect_gone "nor of the second" "$SCRATCH/two"
init "$SCRATCH/w9" --name "a name
of two lines"
expect_eq "the name of a round is one line" "$?" "2"
expect_gone "and nothing is made" "$SCRATCH/w9"
(cd "$SCRATCH" && "$SKILL/scripts/factory-init.sh" --new-product -dashed > "$SCRATCH/init.out" 2>&1)
expect_eq "a folder whose name starts with a dash is a folder" "$?" "0"
expect_exists "it is made with that name" "$SCRATCH/-dashed/factory/PLAN.md"
# A folder that has a .gitignore of its own keeps it, and gets the two lines that it needs.
mkdir "$SCRATCH/with-ignore"; printf 'node_modules' > "$SCRATCH/with-ignore/.gitignore"
echo "# The notes of the team" > "$SCRATCH/with-ignore/README.md"
init --new-product "$SCRATCH/with-ignore"
expect_eq "the .gitignore that was there is kept, with what is never committed after it" \
  "$(tr '\n' ' ' < "$SCRATCH/with-ignore/.gitignore")" "node_modules local.env .open-rounds "
expect_grep "the README that was there is not written over" '^# The notes of the team$' "$SCRATCH/with-ignore/README.md"
expect_grep "two people who update the product do not meet a conflict in the list of templates" '^\.skeleton/\.seen merge=union$' "$SCRATCH/with-ignore/.gitattributes"
init --new-product "$SCRATCH/with-ignore"
expect_eq "a folder that is the factory of a product already is not made again" "$?" "1"
echo "the plan of the product, as its people wrote it" > "$SCRATCH/with-ignore/factory/PLAN.md"
init --new-product "$SCRATCH/with-ignore"
expect_grep "and its plan is not written over on the way to the refusal" '^the plan of the product, as its people wrote it$' "$SCRATCH/with-ignore/factory/PLAN.md"

finish
