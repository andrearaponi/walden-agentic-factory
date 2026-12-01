#!/usr/bin/env bash
# shellcheck disable=SC2016  # the backticks in the lines are those of the plan and of the board
# close.test.sh — bin/close.py keeps what stays of a round in the factory of its product,
# says which worktrees are not needed any more, and removes only those that the run before
# listed. A round that is not closed keeps the next one from starting.
#
# In one product four rounds ran one after the other without a retrospective: two of them
# started less than eighty minutes after the delivery before. Twelve worktrees of merged
# branches stayed behind, 7.9 GB of them, each with a file of local settings that git ignores.
# A second reader then made the first version of this script remove what was still needed:
# through a link, with a board it could not read, with a name it did not expect.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"
scratch
INIT="$SKILL/scripts/factory-init.sh"
if [ ! -f "$SKILL/scripts/close.py" ]; then
  printf 'skip  this tree has no close.py\n'
  finish
fi

P="$SCRATCH/product"
"$INIT" --new-product "$P" > /dev/null 2>&1
F="$SCRATCH/round-one"
FAKE="$SCRATCH/fake"; mkdir -p "$FAKE"
start() { "$INIT" "$@" > "$SCRATCH/init.out" 2>&1; }
# Outside Herdr, as the tests are: close.py asks Herdr for the agents only inside it.
close() { env -u HERDR_ENV "$F/bin/close.py" "$@" > "$SCRATCH/close.out" 2>&1; }
in_herdr() { HERDR_ENV=1 PATH="$FAKE:$PATH" "$F/bin/close.py" "$@" > "$SCRATCH/close.out" 2>&1; }
# herdr_says <json>: a stand-in for herdr that answers `agent list` with it.
herdr_says() {
  printf '%s\n' "$1" > "$SCRATCH/herdr.json"
  printf '#!/bin/sh\nif [ "$1 $2" = "agent list" ]; then cat "%s"; exit 0; fi\nexit 1\n' "$SCRATCH/herdr.json" > "$FAKE/herdr"
  chmod +x "$FAKE/herdr"
}
NOBODY='{"result": {"agents": []}}'
# local_locks <factory>: its locks are in the scratch folder, never those of the machine.
local_locks() {
  grep -v '^LOCK_DIR=' "$1/factory.env" > "$1/factory.env.new"
  printf 'LOCK_DIR="%s"\n' "$SCRATCH/locks" >> "$1/factory.env.new"
  mv "$1/factory.env.new" "$1/factory.env"
}
K="$P/rounds/round-one"

start "$F" --product "$P" --name "Round One" --prefix t
expect_eq "a round starts from the product" "$?" "0"
local_locks "$F"
cp "$F/board/STATUS.md" "$SCRATCH/STATUS.template"
# items <item> <feature> <phase> [...]: the Items table of STATUS.md, in the template of the factory.
items() {
  : > "$SCRATCH/rows"
  while [ $# -ge 3 ]; do
    printf '| 1 | %s | `%s` | %s | t-implementer | |\n' "$1" "$2" "$3" >> "$SCRATCH/rows"
    shift 3
  done
  awk -v rows="$SCRATCH/rows" '
    { print }
    /^\| --- / && !done { while ((getline row < rows) > 0) print row; done = 1 }' "$SCRATCH/STATUS.template" > "$F/board/STATUS.md"
}
# says <name of a worktree> <regex>: the line of close.out about it matches.
says() { expect_grep "$3" "^  wt/$1: $2\$" "$SCRATCH/close.out"; }

# --- A round that is open ---------------------------------------------------------------------

start "$SCRATCH/round-two" --product "$P" --name "Round Two" --prefix u
expect_eq "a second round is refused while the first is open" "$?" "1"
expect_grep "it names the round and its folder, and the way out" "\"Round One\" in $F; run its bin/close\.py" "$SCRATCH/init.out"
expect_gone "and nothing is made" "$SCRATCH/round-two"
start "$F" --product "$P" --name "Round One" --prefix t
expect_eq "the open round itself can be made again: nothing that is there is overwritten" "$?" "0"
expect_eq "and the product notes it once" "$(grep -c "^$F	" "$P/.open-rounds")" "1"
start "$SCRATCH/round-two" --product "$P" --name "Round Two" --prefix u --as-it-is
expect_eq "--as-it-is is about the files of the product: it does not start a round next to an open one" "$?" "1"
start "$SCRATCH/round-x" --product "$P" --name "Round X" --prefix x --with-open-rounds
expect_eq "--with-open-rounds starts a round next to an open one" "$?" "0"
rm -rf "$SCRATCH/round-x"
start "$SCRATCH/round-two" --product "$P" --name "Round Two" --prefix u
expect_grep "a round whose folder is gone does not hold the next one: only the first is named as not closed" 'is not closed: "Round One" in [^"]*; run its' "$SCRATCH/init.out"
expect_grep "the round that is gone is said in a note: its folder may have been moved" 'their folders are not there: "Round X" in ' "$SCRATCH/init.out"
start "$SCRATCH/no-name" --product "$P" --name "—" --with-open-rounds
expect_eq "a name with no letter or digit is refused: it cannot name what stays of the round" "$?" "1"
expect_gone "and nothing is made for it" "$SCRATCH/no-name"
start "$SCRATCH/dot" --product "$P" --name "." --with-open-rounds
expect_eq "a name that is a dot is refused too: rounds/. is the folder of every round" "$?" "1"

# --- What the round leaves ----------------------------------------------------------------------
# An item with a commit of its own, one that changed nothing and has a file that git
# ignores, one with a file that is not committed, one that changed nothing and is not over
# on the board, one on a branch with a name of its own, the checkout of the base and the
# integration, and under wt/ what is no worktree of this factory: a folder, two links, a clone.

if ! new_repo app feat-a; then fail "a worktree for the first item"; finish; fi
APP=$WT
echo "the work of the item" >> "$APP/README"; tgit -C "$APP" commit -q -a -m "the work of the item"
if ! new_repo api feat-b; then fail "a worktree for the second item"; finish; fi
API=$WT
echo "local.vars" >> "$SCRATCH/checkout-api/.git/info/exclude"
echo "a setting of this machine" > "$API/local.vars"
if ! new_repo web feat-c; then fail "a worktree for the third item"; finish; fi
WEB=$WT
echo "left by a run" > "$WEB/left.log"
# With this setting git status does not list a file that was never added.
git -C "$SCRATCH/checkout-web" config status.showUntrackedFiles no
if ! new_repo lib feat-d; then fail "a worktree for the fourth item"; finish; fi
LIB=$WT
echo "local.vars" >> "$SCRATCH/checkout-lib/.git/info/exclude"
"$F/bin/worktree.sh" add lib "$SCRATCH/checkout-lib" feat-g --branch special-g > /dev/null 2>&1
"$F/bin/worktree.sh" add lib "$SCRATCH/checkout-lib" "feat+ui" > /dev/null 2>&1
UI="$F/wt/lib/feat+ui"
expect_exists "bin/worktree.sh makes a worktree with a plus in its name" "$UI"
if ! new_repo nohead feat-h; then fail "a worktree for an item of a remote without a default branch"; finish; fi
echo "not merged anywhere" >> "$WT/README"; tgit -C "$WT" commit -q -a -m "not merged anywhere"
git -C "$SCRATCH/checkout-nohead" config remote.origin.followRemoteHEAD never
git -C "$SCRATCH/checkout-nohead" remote set-head origin -d
"$F/bin/worktree.sh" main app "$SCRATCH/checkout-app" > /dev/null 2>&1
MAIN="$F/wt/app/_main"
"$F/bin/worktree.sh" integration app "$SCRATCH/checkout-app" > /dev/null 2>&1
INTEGRATION="$F/wt/app/_integration"
expect_exists "the round has a clean checkout of the base" "$MAIN"
expect_exists "and an integration worktree" "$INTEGRATION"
mkdir "$F/wt/app/notes"
ln -s "$API" "$F/wt/app/shared"
ln -s "$F/wt/api" "$F/wt/api-link"
git clone -q "$SCRATCH/origin-app.git" "$F/wt/app/a-clone"
items A1 feat-a "delivered" B1 "feat-b (Walden: feat-b)" "delivered" C1 feat-c "delivered" D1 feat-d "integrated — @30eb744" \
  G1 feat-g "delivered" U1 "feat+ui" "delivered"
echo "- 2026-11-30 10:00 · t-orchestrator · a signal of the round, seen in $F/board and in $HOME/notes and in $SCRATCH/checkout-app/README · board/STATUS.md" >> "$F/RETRO.md"

close
expect_eq "close.py closes the round" "$?" "0"
expect_grep "what stays of it is in the product: the signals" 'a signal of the round' "$K/RETRO.md"
expect_no_grep "without the path of the folder of the round" "$F" "$K/RETRO.md"
expect_no_grep "without the home of whoever ran it" "$HOME" "$K/RETRO.md"
expect_grep "and without the path of a checkout: a word says which it was" 'in <the checkout of app>/README' "$K/RETRO.md"
expect_grep "the plan of the round is there, with a word where the path was" 'Factory folder: `<the folder of the round>`' "$K/PLAN.md"
expect_no_grep "and no path of the folder" "$F" "$K/PLAN.md"
expect_exists "the numbers of the round are there" "$K/numbers.txt"
expect_eq "with the mark of the round that made the folder, and nothing else" "$(cd "$K" && find . -type f | LC_ALL=C sort | tr '\n' ' ')" "./.round ./PLAN.md ./RETRO.md ./numbers.txt "
expect_grep "it says that the retrospective chose no action" 'RETRO\.md has no action' "$SCRATCH/close.out"
says app/feat-a 'stays\. It has 1 commit\(s\) that origin/main does not have' "a worktree with a commit that the base does not have stays, and it says why"
says web/feat-c 'stays\. It has 1 path\(s\) that are not committed' "a worktree with a file that was never added stays, also when git status is set not to list such files"
says lib/feat-d 'stays\. On the board its item, D1 at integrated, is not over' "a worktree whose item is integrated and not delivered stays, though the base has all of it"
says app/_main 'stays\. The board has 1 item\(s\) that are not over' "the checkout of the base is needed while an item is not over"
says app/_integration 'stays\. The board has 1 item\(s\) that are not over' "and so is the integration worktree"
says app/notes 'stays\. It is not a git worktree' "a folder of wt/ that is no worktree stays"
says app/shared 'stays\. It is reached through a link, and this script follows none' "a link to a worktree is not followed"
says api-link/feat-b 'stays\. It is reached through a link, and this script follows none' "nor is a link to the folder of a repository"
says app/a-clone 'stays\. It is a repository of its own, not a worktree of a checkout: this script removes none' "a clone under wt/ is nobody's worktree"
says nohead/feat-h 'stays\. The default branch of origin is not known here' "without a base to compare with, a worktree stays"
says api/feat-b 'not needed any more\. Everything in it is in origin/main\. What git ignores in it goes with it: local\.vars' \
  "a worktree with nothing of its own, of an item that is over, is not needed any more: it names what git ignores there"
says lib/feat-g 'not needed any more\. Everything in it is in origin/main' "so is one on a branch with a name of its own"
says 'lib/feat\+ui' 'not needed any more\. Everything in it is in origin/main' "and one with a plus in its name"
expect_exists "without --remove-merged nothing is removed" "$API"
expect_grep "it counts them" 'worktrees of wt/: 10 still needed, 3 not needed and still there, 0 removed' "$SCRATCH/close.out"
expect_grep "and says that the list is for the operator" '3 worktree\(s\) can go: show this list to the operator, and after their OK run this again with --remove-merged' "$SCRATCH/close.out"
expect_exists "the folder of the round says that it is closed" "$F/state/closed"
expect_eq "the product no longer notes it as open" "$(grep -c "^$F	" "$P/.open-rounds")" "0"
expect_grep "it commits nothing in the product, and says so" 'has changes that are not committed' "$SCRATCH/close.out"

start "$SCRATCH/round-two" --product "$P" --name "Round Two" --prefix u
expect_eq "once the round is closed the next one starts" "$?" "0"
start "$SCRATCH/again" --product "$P" --name "round one" --prefix v --with-open-rounds
expect_eq "a round with the name of one that the product keeps is refused" "$?" "1"
expect_grep "it says where that round is kept" 'already keeps a round with the name "round one", in rounds/round-one' "$SCRATCH/init.out"
expect_gone "and nothing is made for it" "$SCRATCH/again"

# --- What the board says of an item ---------------------------------------------------------------

for phase in "review" "ready (waiting for the integration)" "round 0 — the reviewer reads"; do
  items D1 feat-d "$phase"
  close
  says lib/feat-d "stays\\. On the board its item, D1 at ${phase%% [(—]*}, is not over" "an item at \"${phase%% [(—]*}\" is not over: its worktree stays"
done
items D1 feat-d ""
close
says lib/feat-d 'stays\. On the board its item, D1 without a phase, is not over' "nor is an item whose phase is empty"
# A row can be indented, and its Feature cell can be a path, or a name with a character that
# the name of a worktree seldom has.
items D1 feat-d "review" U1 "wt/lib/feat+ui (the interface)" "ready"
sed 's/^| 1 | D1 /  | 1 | D1 /' "$F/board/STATUS.md" > "$SCRATCH/STATUS.indented" && cp "$SCRATCH/STATUS.indented" "$F/board/STATUS.md"
close
says lib/feat-d 'stays\. On the board its item, D1 at review, is not over' "a row that is indented is still read"
says 'lib/feat\+ui' 'stays\. On the board its item, U1 at ready, is not over' "a Feature cell that is the path of the worktree names it"
items U1 "feat+ui" "review"
close
says 'lib/feat\+ui' 'stays\. On the board its item, U1 at review, is not over' "and so does one that is its name, plus and all"
# An item that is not over and has no worktree by its name: a worktree that no row names may be its.
items Z9 "panel-rework" "implementation"
close
says api/feat-b 'stays\. No row of the board names it, and the item Z9 at implementation is not over and has no worktree by its name: this may be its worktree' \
  "a worktree that no row names stays while an item that is not over has no worktree by its name"
# A board that cannot be read says nothing of which item is over.
herdr_says "$NOBODY"
items A1 feat-a "delivered" B1 feat-b "delivered"
# The run before has the worktree on its list: only the board stands between it and the removal.
close
says api/feat-b 'not needed any more\. Everything in it is in origin/main\. What git ignores in it goes with it: local\.vars' "with a board that can be read, the worktree is on the list"
sed 's/^## Items$/## Things/' "$F/board/STATUS.md" > "$SCRATCH/STATUS.renamed" && cp "$SCRATCH/STATUS.renamed" "$F/board/STATUS.md"
in_herdr --remove-merged
expect_exists "with a board that has no Items table nothing is removed" "$API"
expect_grep "and it says why" 'nothing was removed: board/STATUS\.md could not be read, or has no Items table' "$SCRATCH/close.out"

# --- What else keeps a worktree ---------------------------------------------------------------------

items A1 feat-a "delivered" B1 feat-b "delivered" C1 feat-c "delivered" D1 feat-d "integrated" G1 feat-g "delivered" U1 "feat+ui" "integrated"
# A command that holds a lock was started in the worktree, and still runs: this shell is its holder.
mkdir -p "$SCRATCH/locks/e2e.lock"
echo "$$ 2026-11-30T10:00:00 $API pnpm e2e" > "$SCRATCH/locks/e2e.lock/owner"
printf '%s\n%s\n' "$API" "$(git -C "$API" rev-parse HEAD)" > "$SCRATCH/locks/e2e.lock/head"
echo "$F" > "$SCRATCH/locks/e2e.lock/root"
close
says api/feat-b 'stays\. A command that holds the lock e2e was started in it and still runs' "a worktree in which the holder of a lock was started stays while the holder runs"
rm -rf "$SCRATCH/locks/e2e.lock"
# git was told to overlook a file, which then changed.
git -C "$API" update-index --skip-worktree README
echo "changed, and hidden from git status" >> "$API/README"
close
says api/feat-b 'stays\. It has 1 file\(s\) that git was told to overlook' "a worktree with a file that git was told to overlook stays"
git -C "$API" update-index --no-skip-worktree README; git -C "$API" checkout -q -- README
close
says api/feat-b 'not needed any more\. Everything in it is in origin/main\. What git ignores in it goes with it: local\.vars' "without them it is on the list again"

# --- The worktrees that are not needed any more -------------------------------------------------
# The list of the run before has the second item and the one on its own branch. Then the
# first item is merged on the remote, and every item is over on the board.

git -C "$APP" push -q "$SCRATCH/origin-app.git" HEAD:main
items A1 feat-a "delivered" B1 feat-b "delivered" C1 feat-c "delivered" D1 feat-d "delivered" G1 feat-g "delivered" U1 "feat+ui" "delivered"
echo "- 2026-11-30 12:00 · t-assistant · the retrospective, run after the first closing · RETRO.md" >> "$F/RETRO.md"
awk '{ print } /^\| Action \|/ { getline; print; print "| A hook for the stack | hook | t-assistant | the next end-to-end run | open |" }' "$F/RETRO.md" > "$SCRATCH/RETRO.new" && cp "$SCRATCH/RETRO.new" "$F/RETRO.md"

printf 't-implementer\tw1:p2\nt-reviewer\tw1:p3\n' > "$F/state/panes.tsv"
herdr_says "$NOBODY"
in_herdr --remove-merged
expect_eq "inside Herdr, with nobody running, --remove-merged removes" "$?" "0"
expect_gone "a worktree that the run before listed is removed, with what git ignored in it" "$API"
says api/feat-b 'removed, with its branch feat-b\. What git ignored in it went with it: local\.vars' "it says that its branch went too, and what git ignored there"
says lib/feat-g 'removed\. Its branch special-g stays: this script deletes only the branch that bin/worktree\.sh made for an item' \
  "a branch with a name of its own stays"
expect_eq "that branch is still in the checkout" "$(git -C "$SCRATCH/checkout-lib" rev-parse -q --verify refs/heads/special-g > /dev/null; echo $?)" "0"
expect_exists "a worktree that was not on that list stays, though nothing keeps it" "$APP"
says app/feat-a 'not needed any more\. Everything in it is in origin/main\. It was not on the list of the run before, or it changed since: it stays, and is on the list now' \
  "it says that it is on the list now"
expect_grep "the copies are made anew" 'the retrospective, run after the first closing' "$K/RETRO.md"
expect_no_grep "the retrospective has an action now, and it does not say that it has none" 'RETRO\.md has no action' "$SCRATCH/close.out"

close --remove-merged
expect_exists "outside Herdr, with agents that the factory recorded, nothing is removed" "$APP"
expect_grep "it says that it could not ask, and where to run it" \
  'nothing was removed: state/panes\.tsv has agents of this factory \(t-implementer, t-reviewer\), and Herdr could not be asked' "$SCRATCH/close.out"
printf '#!/bin/sh\necho "{\\"result\\": {\\"agents\\": []}}"\nexit 1\n' > "$FAKE/herdr"; chmod +x "$FAKE/herdr"
in_herdr --remove-merged
expect_exists "nor when herdr fails" "$APP"
expect_grep "it says the same" 'Herdr could not be asked' "$SCRATCH/close.out"

# An agent of this factory is running: Herdr has its name in the pane that the factory
# recorded. The reviewer of another factory has the same name in another pane, and a third
# agent has no pane and a name that this factory never recorded.
herdr_says '{"result": {"agents": [{"name": "t-implementer", "pane_id": "w1:p2", "agent_status": "idle"}, {"name": "t-reviewer", "pane_id": "w9:p9", "agent_status": "working"}, {"name": "other-reviewer"}]}}'
in_herdr --remove-merged
expect_exists "nothing is removed while an agent of this factory is running" "$APP"
expect_grep "it says who is running, and what to do" 'nothing was removed: agents of this factory are running \(t-implementer\)\. Stop them, bin/agents\.py remove <name>' "$SCRATCH/close.out"

# The operator works on a branch of their own, and somebody switched the checkout of the
# base to the branch main. A file that git ignores appears in a worktree after it was listed.
git -C "$SCRATCH/checkout-app" checkout -q -b operator-work
git -C "$MAIN" checkout -q main
echo "written after the list" > "$LIB/local.vars"
herdr_says "$NOBODY"
in_herdr --remove-merged
expect_gone "a worktree whose commits are now in the base is removed" "$APP"
says app/feat-a 'removed, with its branch feat-a' "with the branch that bin/worktree.sh made for it"
expect_eq "that branch is gone from the checkout" "$(git -C "$SCRATCH/checkout-app" rev-parse -q --verify refs/heads/feat-a > /dev/null; echo $?)" "1"
expect_gone "the checkout of the base is removed" "$MAIN"
says app/_main 'removed\. Its branch main stays: this script deletes only the branch that bin/worktree\.sh made for an item' "and the branch main is not deleted with it"
expect_eq "the operator still has their branch main" "$(git -C "$SCRATCH/checkout-app" rev-parse -q --verify refs/heads/main > /dev/null; echo $?)" "0"
expect_gone "the integration worktree is removed" "$INTEGRATION"
says app/_integration 'removed\. Its branch integration-round-one stays: this script deletes only the branch that bin/worktree\.sh made for an item' "and its branch stays"
expect_gone "the worktree with a plus in its name is removed" "$UI"
expect_exists "a worktree that changed after it was listed stays" "$LIB/local.vars"
says lib/feat-d 'not needed any more\. Everything in it is in origin/main\. What git ignores in it goes with it: local\.vars\. It was not on the list of the run before, or it changed since: it stays, and is on the list now' \
  "it is listed again, with what it has now"
expect_exists "the worktree with a file that is not committed is still there" "$WEB/left.log"
expect_exists "and the folder that is no worktree" "$F/wt/app/notes"
expect_exists "and the clone" "$F/wt/app/a-clone/README"
expect_grep "the count is right" 'worktrees of wt/: 5 still needed, 1 not needed and still there, 4 removed' "$SCRATCH/close.out"
expect_eq "the operator's checkout is still on its branch" "$(git -C "$SCRATCH/checkout-app" branch --show-current)" "operator-work"
expect_eq "the round that was started after this one is still noted as open" "$(grep -c "^$SCRATCH/round-two	" "$P/.open-rounds")" "1"

# A factory that recorded no agent has none to ask about: outside Herdr it removes.
: > "$F/state/panes.tsv"
close --remove-merged
expect_gone "outside Herdr, with no agent recorded, the listed worktree is removed" "$LIB"
# The worktrees of the first repository are gone, and the copies were made anew: no worktree
# says where its checkout was any more. The script remembers it.
expect_grep "a round that is closed again after its worktrees are gone still takes the path of their checkout out of what it keeps" \
  'in <the checkout of app>/README' "$K/RETRO.md"
expect_eq "the path is nowhere in that copy" "$(grep -c -F "$SCRATCH/checkout-app" "$K/RETRO.md")" "0"

# The pull request of an item is merged with a squash: the base has the work of its two
# commits in one commit of its own. git merge-tree --write-tree, of git 2.38, sees it. The
# branch was pushed with its upstream set, which git branch -d would take as merged.
if ! new_repo sq feat-e; then fail "a worktree for the item that is squashed"; finish; fi
SQ=$WT
echo "the first half" >> "$SQ/README"; tgit -C "$SQ" commit -q -a -m "the first half"
echo "the second half" > "$SQ/second"; tgit -C "$SQ" add second; tgit -C "$SQ" commit -q -m "the second half"
git -C "$SQ" push -q -u origin HEAD:refs/heads/feat-e > /dev/null 2>&1
git clone -q "$SCRATCH/origin-sq.git" "$SCRATCH/merger"
tgit -C "$SCRATCH/merger" merge -q --squash origin/feat-e > /dev/null 2>&1
tgit -C "$SCRATCH/merger" commit -q -m "feat-e, squashed"
git -C "$SCRATCH/merger" push -q origin HEAD:main
items E1 feat-e "delivered"
if git -C "$SQ" merge-tree --write-tree HEAD HEAD > /dev/null 2>&1; then
  close
  says sq/feat-e 'not needed any more\. Its 2 commit\(s\) are not in origin/main, which has their work: merging them into it changes nothing' \
    "a worktree whose commits were squashed into the base is not needed any more"
  close --remove-merged
  expect_gone "--remove-merged removes it" "$SQ"
  says sq/feat-e 'removed\. Its branch feat-e stays: origin/main does not have its commits, only their work' "its branch stays: the base does not have its commits"
  expect_eq "and the commits of the branch are still in the checkout" "$(git -C "$SCRATCH/checkout-sq" rev-list --count main..feat-e)" "2"
else
  printf 'skip  this git has no merge-tree --write-tree: a squash is not seen, and the worktree stays\n'
fi

# A run left in a worktree a folder that git ignores and that this user cannot empty. git would
# take the worktree off its list, and then stop at that folder: the files would stay, in a
# folder that is no worktree any more. First a folder that cannot be read, then the worktree
# itself, which cannot be written. A folder that is empty is in nobody's way, and a link is
# only a link, wherever it leads. The one who runs the tests as root can write anywhere.
if [ "$(id -u)" != 0 ]; then
  if ! new_repo st feat-s; then fail "a worktree for the item with a folder that cannot be emptied"; finish; fi
  ST=$WT
  echo "cache" >> "$SCRATCH/checkout-st/.git/info/exclude"
  mkdir -p "$ST/cache/deep" "$ST/cache/empty"; echo "left by a run" > "$ST/cache/deep/file"; echo "left by a run too" > "$ST/cache/log"
  mkdir "$SCRATCH/of-the-machine"; echo "not of the worktree" > "$SCRATCH/of-the-machine/file"; ln -s "$SCRATCH/of-the-machine" "$ST/cache/link"
  chmod 000 "$ST/cache/deep"; chmod 555 "$ST/cache/empty" "$SCRATCH/of-the-machine"
  items S1 feat-s "delivered"
  close
  says st/feat-s 'not needed any more\. Everything in it is in origin/main\. What git ignores in it goes with it: cache' \
    "a worktree with a folder that cannot be emptied is on the list as any other"
  close --remove-merged
  known=$(git -C "$SCRATCH/checkout-st" worktree list --porcelain | grep -c "^worktree $ST\$")
  chmod 755 "$ST/cache/deep" 2> /dev/null
  expect_exists "--remove-merged does not remove it" "$ST/README"
  expect_eq "and git still has it as a worktree: nothing was done halfway" "$known" "1"
  says st/feat-s 'not needed any more, and the folder feat-s/cache/deep cannot be emptied by this user: nothing of it was removed\. Everything in it is in origin/main\. What git ignores in it goes with it: cache' \
    "it says which folder stands in the way"
  chmod 555 "$ST"
  close --remove-merged
  chmod 755 "$ST" 2> /dev/null
  expect_exists "nor is it removed when the worktree itself cannot be written" "$ST/README"
  says st/feat-s 'not needed any more, and the folder feat-s cannot be emptied by this user: nothing of it was removed\. Everything in it is in origin/main\. What git ignores in it goes with it: cache' "and it says so"
  close --remove-merged
  expect_gone "once they can be written the worktree is removed, with the empty folder that could not" "$ST"
  expect_exists "and what a link in it led to is still there" "$SCRATCH/of-the-machine/file"
  chmod 755 "$SCRATCH/of-the-machine"
fi

# git refuses a worktree that somebody locked, and keeps it on its list. Then git stops
# halfway: a stand-in takes the worktree off the list of its checkout, leaves its files, and
# fails, as git does when a file cannot be deleted.
if ! new_repo hw feat-w; then fail "a worktree for the item that git removes halfway"; finish; fi
HW=$WT
items W1 feat-w "delivered"
close
git -C "$HW" worktree lock "$HW"
close --remove-merged
says hw/feat-w 'not needed any more, and git did not remove it \(fatal: cannot remove a locked working tree[^)]*\): nothing of it was removed\. Everything in it is in origin/main' \
  "a worktree that git refuses to remove stays whole, and it says why"
expect_eq "git still has it as a worktree" "$(git -C "$SCRATCH/checkout-hw" worktree list --porcelain | grep -c "^worktree $HW\$")" "1"
git -C "$HW" worktree unlock "$HW"
mkdir -p "$SCRATCH/halfway"
printf '%s\n' '#!/bin/sh' 'case " $* " in *" worktree remove "*)' '  for last; do :; done' \
  "  rm -rf \"$SCRATCH/checkout-hw/.git/worktrees/feat-w\"" \
  '  echo "error: failed to delete '"'"'$last'"'"': Operation not permitted" >&2; exit 1 ;;' 'esac' \
  "exec \"$(command -v git)\" \"\$@\"" > "$SCRATCH/halfway/git"
chmod +x "$SCRATCH/halfway/git"
env -u HERDR_ENV PATH="$SCRATCH/halfway:$PATH" "$F/bin/close.py" --remove-merged > "$SCRATCH/close.out" 2>&1
expect_exists "when git stops halfway through a removal, the files are still there" "$HW/README"
says hw/feat-w "not needed any more, and git took it off its list of worktrees and then could not delete its files \\(error: failed to delete '[^']*': Operation not permitted\\): the folder is no worktree any more, and what is in it is still there\\. Remove it by hand\\. Everything in it is in origin/main" \
  "it says what git did, and what is left to do"
expect_no_grep "and it does not say that nothing was removed" 'wt/hw/feat-w: .*nothing of it was removed' "$SCRATCH/close.out"
close
says hw/feat-w 'stays\. It is not a git worktree' "the run after sees a folder that is no worktree"

# --- What is not a round to close, and what cannot be kept ----------------------------------------

"$SKILL/scripts/close.py" --product "$P" > "$SCRATCH/close.out" 2>&1
expect_eq "the close.py of the skill closes nothing: it is not in a factory folder" "$?" "1"
expect_grep "it says which one to run" 'is not the bin/ of a factory folder: run the bin/close\.py of the round to close' "$SCRATCH/close.out"

G="$SCRATCH/plain"
start "$G" --name "A plain round" --prefix g
local_locks "$G"
env -u HERDR_ENV "$G/bin/close.py" > "$SCRATCH/close.out" 2>&1
expect_eq "a folder that was made without a product is not closed" "$?" "1"
expect_grep "it says what it needs" 'was not made from the factory of a product: name one with --product' "$SCRATCH/close.out"
expect_gone "and is not marked closed" "$G/state/closed"
mkdir "$SCRATCH/empty"
env -u HERDR_ENV "$G/bin/close.py" --product "$SCRATCH/empty" > "$SCRATCH/close.out" 2>&1
expect_eq "a folder without factory/ is not the factory of a product" "$?" "1"
env -u HERDR_ENV "$G/bin/close.py" --product "$SCRATCH/nowhere" > "$SCRATCH/close.out" 2>&1
expect_eq "nor is a folder that is not there" "$?" "1"
env -u HERDR_ENV "$G/bin/close.py" --everything > "$SCRATCH/close.out" 2>&1
expect_eq "an argument that it does not have is a mistake of the caller" "$?" "2"
# The worktrees of this round were removed by hand before it was ever closed: its plan is what
# still names the checkouts. A row as the template gives it; one whose path has no backticks
# and ends with a slash, and whose name has them; one without the name of the repository;
# and one that gives no path. Then a table of repositories that has no column for a checkout.
GONE="$SCRATCH/gone"
printf '| docs | `%s` | `origin/main` | `make check` | none | everything | ours |\n' "$GONE/docs" > "$SCRATCH/repos"
{
  printf '| `site` | %s/ | `origin/main` | `make check` | none | everything | ours |\n' "$GONE/site"
  printf '|| `%s` | `origin/main` | `make check` | none | everything | ours |\n' "$GONE/unnamed"
  printf '| notes | the clone in the usual place | `origin/main` | `make check` | none | everything | ours |\n'
} >> "$SCRATCH/repos"
awk -v rows="$SCRATCH/repos" '{ print } /^\| <short name> \|/ { while ((getline row < rows) > 0) print row }' "$G/PLAN.md" > "$SCRATCH/PLAN.new" && cp "$SCRATCH/PLAN.new" "$G/PLAN.md"
printf '\n## Tools of the round\n\n| Repo | Viewer |\n| --- | --- |\n| app-docs | `%s` |\n' "$SCRATCH/tools/viewer" >> "$G/PLAN.md"
echo "- 2026-11-30 11:00 · g-orchestrator · seen in $GONE/docs/guide.md, in $GONE/site/index.html and in $GONE/unnamed/notes.txt · board/STATUS.md" >> "$G/RETRO.md"
env -u HERDR_ENV "$G/bin/close.py" --product "$P" > "$SCRATCH/close.out" 2>&1
expect_eq "--product names the product that keeps what stays of it" "$?" "0"
KG="$P/rounds/a-plain-round"
expect_exists "under the name of the round" "$KG/RETRO.md"
expect_grep "a round that is closed after its worktrees are gone reads the checkouts in the Repositories table of its plan" \
  'seen in <the checkout of docs>/guide\.md, in <the checkout of site>/index\.html and in <the checkout of a repository>/notes\.txt' "$KG/RETRO.md"
expect_grep "the row of the kept plan has a word where the path was" '^\| docs \| `<the checkout of docs>` \| ' "$KG/PLAN.md"
expect_eq "and no path of those checkouts is in the copies" "$(cat "$KG/RETRO.md" "$KG/PLAN.md" | grep -c -F "$GONE")" "0"
expect_grep "a cell that gives no path is left as it is" '^\| notes \| the clone in the usual place \| ' "$KG/PLAN.md"
expect_eq "and so is a table that has no column for the checkout" "$(grep -c -F "| app-docs | \`$SCRATCH/tools/viewer\` |" "$KG/PLAN.md")" "1"
# The second time the round has no RETRO.md, and its numbers cannot be made.
rm "$G/RETRO.md"
printf '#!/bin/sh\necho "the board has a byte that is not text" >&2\nexit 1\n' > "$G/bin/metrics.py"
env -u HERDR_ENV "$G/bin/close.py" --product "$P" > "$SCRATCH/close.out" 2>&1
expect_eq "a round without RETRO.md, whose numbers fail, is closed all the same" "$?" "0"
expect_eq "the copies of the first time are not left as if they were of now" \
  "$(cd "$P/rounds/a-plain-round" && find . -type f | LC_ALL=C sort | tr '\n' ' ')" "./.round ./PLAN.md "
expect_grep "it says that there was no RETRO.md" 'RETRO\.md is not in this folder: nothing of it is kept' "$SCRATCH/close.out"
expect_grep "and why there are no numbers" 'numbers\.txt was not kept: bin/metrics\.py failed \(the board has a byte that is not text\)' "$SCRATCH/close.out"

# Another folder has the name of a round that the product keeps: a colleague's, or a mistake.
H="$SCRATCH/elsewhere/round-one"
start "$H" --name "Round One" --prefix h
local_locks "$H"
echo "- the signals of another round" >> "$H/RETRO.md"
env -u HERDR_ENV "$H/bin/close.py" --product "$P" > "$SCRATCH/close.out" 2>&1
expect_eq "a round is not kept over another round of the same name" "$?" "1"
expect_grep "it says that the name is taken, and what to change" 'rounds/round-one is already there, and this folder did not make it' "$SCRATCH/close.out"
expect_no_grep "what the product kept of the first round is as it was" 'the signals of another round' "$K/RETRO.md"
expect_gone "and the folder is not marked closed" "$H/state/closed"
J="$SCRATCH/dash"
start "$J" --name "—" --prefix j
env -u HERDR_ENV "$J/bin/close.py" --product "$P" > "$SCRATCH/close.out" 2>&1
expect_eq "a round whose name has no letter or digit is not kept" "$?" "1"
expect_grep "it says what the name needs" 'has no letter from a to z or digit' "$SCRATCH/close.out"

# A folder whose state/ cannot be written: nothing is kept, and the round stays open.
if [ "$(id -u)" != 0 ]; then
  X="$SCRATCH/locked"
  start "$X" --product "$P" --name "Locked" --prefix l --with-open-rounds
  chmod 555 "$X/state"
  env -u HERDR_ENV "$X/bin/close.py" > "$SCRATCH/close.out" 2>&1
  code=$?
  chmod 755 "$X/state"
  expect_eq "a round whose state/ cannot be written is not closed" "$code" "1"
  expect_gone "nothing of it is kept in the product" "$P/rounds/locked"
  expect_eq "and the product still notes it as open" "$(grep -c "^$X	" "$P/.open-rounds")" "1"
fi

# What the script remembers of the checkouts cannot be written: a later run would not know
# them, so this one keeps nothing.
Y="$SCRATCH/no-memory"
start "$Y" --product "$P" --name "No memory" --prefix m --with-open-rounds
local_locks "$Y"
mkdir "$Y/state/close.checkouts"
env -u HERDR_ENV "$Y/bin/close.py" > "$SCRATCH/close.out" 2>&1
expect_eq "a round that cannot remember its checkouts is not closed" "$?" "1"
expect_grep "it says which file could not be written" 'state/close\.checkouts of this folder could not be written .*: the round is not closed' "$SCRATCH/close.out"
expect_gone "nothing of it is kept in the product" "$P/rounds/no-memory"
expect_gone "and it is not marked closed" "$Y/state/closed"

# --- A folder that was closed ---------------------------------------------------------------------

start "$F" --product "$P" --name "Round One" --prefix t --with-open-rounds
expect_eq "a new round is refused in the folder of a round that was closed" "$?" "1"
expect_grep "it says that a round takes a folder of its own, and how to go on with the old one" \
  'is the folder of a round that was closed .*a new round takes a folder of its own\. To go on with that round instead, remove' "$SCRATCH/init.out"
rm "$F/state/closed"
start "$F" --product "$P" --name "Round One" --prefix t --with-open-rounds
expect_eq "without state/closed the round goes on" "$?" "0"
expect_eq "and the product notes it as open again" "$(grep -c "^$F	" "$P/.open-rounds")" "1"
close
expect_eq "and it can be closed again: the folder of the product is known as its own" "$?" "0"
expect_exists "it is closed" "$F/state/closed"
expect_grep "after any number of closings the checkout of the worktrees that are gone is still known" 'in <the checkout of app>/README' "$K/RETRO.md"
expect_eq "and its path is still out of the copy" "$(grep -c -F "$SCRATCH/checkout-app" "$K/RETRO.md")" "0"

finish
