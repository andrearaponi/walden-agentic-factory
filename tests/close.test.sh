#!/usr/bin/env bash
# shellcheck disable=SC2016  # the backticks in the lines are those of the plan and of the board
# close.test.sh — bin/close.sh keeps what stays of a round in the factory of its product,
# says which worktrees are not needed any more, and removes them only when it is told. A
# round that is not closed keeps the next one from starting.
#
# In one product four rounds ran one after the other without a retrospective: two of them
# started less than eighty minutes after the delivery before. Twelve worktrees of merged
# branches stayed behind, 7.9 GB of them, each with a file of local settings that git ignores.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"
scratch
INIT="$SKILL/scripts/factory-init.sh"
if [ ! -f "$SKILL/scripts/close.sh" ]; then
  printf 'skip  this tree has no close.sh\n'
  finish
fi

P="$SCRATCH/product"
"$INIT" --new-product "$P" > /dev/null 2>&1
F="$SCRATCH/round-one"
start() { "$INIT" "$@" > "$SCRATCH/init.out" 2>&1; }
# Outside Herdr, as the tests are: close.sh asks Herdr for the agents only inside it.
close() { env -u HERDR_ENV "$F/bin/close.sh" "$@" > "$SCRATCH/close.out" 2>&1; }
in_herdr() { HERDR_ENV=1 PATH="$FAKE:$PATH" "$F/bin/close.sh" "$@" > "$SCRATCH/close.out" 2>&1; }
K="$P/rounds/round-one"

start "$F" --product "$P" --name "Round One" --prefix t
expect_eq "a round starts from the product" "$?" "0"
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

# --- A round that is open ---------------------------------------------------------------------

start "$SCRATCH/round-two" --product "$P" --name "Round Two" --prefix u
expect_eq "a second round is refused while the first is open" "$?" "1"
expect_grep "it names the round and its folder, and the way out" "\"Round One\" in $F; run its bin/close\.sh" "$SCRATCH/init.out"
expect_gone "and nothing is made" "$SCRATCH/round-two"
start "$F" --product "$P" --name "Round One" --prefix t
expect_eq "the open round itself can be made again: nothing that is there is overwritten" "$?" "0"
expect_eq "and the product notes it once" "$(grep -c "^$F	" "$P/.open-rounds")" "1"
start "$SCRATCH/round-x" --product "$P" --name "Round X" --prefix x --with-open-rounds
expect_eq "--with-open-rounds starts a round next to an open one" "$?" "0"
rm -rf "$SCRATCH/round-x"
start "$SCRATCH/round-two" --product "$P" --name "Round Two" --prefix u
expect_grep "a round whose folder is gone does not hold the next one: only the first is named" '"Round One" in ' "$SCRATCH/init.out"
expect_no_grep "the round that is gone is not" 'Round X' "$SCRATCH/init.out"
start "$SCRATCH/no-name" --product "$P" --name "—" --with-open-rounds
expect_eq "a name with no letter or digit is refused: it cannot name what stays of the round" "$?" "1"
expect_gone "and nothing is made for it" "$SCRATCH/no-name"

# --- What the round leaves ----------------------------------------------------------------------
# An item with a commit of its own, one that changed nothing and has a file that git
# ignores, one with a file that is not committed, one that changed nothing and is not over
# on the board, the clean checkout of the base, and a folder that is no worktree.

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
if ! new_repo lib feat-d; then fail "a worktree for the fourth item"; finish; fi
LIB=$WT
"$F/bin/worktree.sh" main app "$SCRATCH/checkout-app" > /dev/null 2>&1
MAIN="$F/wt/app/_main"
expect_exists "the round has a clean checkout of the base" "$MAIN"
mkdir "$F/wt/app/notes"
items A1 feat-a "delivered" B1 "feat-b (Walden: feat-b)" "delivered" C1 feat-c "delivered" D1 feat-d "implementation — round 2"
echo "- 2026-11-30 10:00 · t-orchestrator · a signal of the round, seen in $F/board and in $HOME/notes · board/STATUS.md" >> "$F/RETRO.md"

close
expect_eq "close.sh closes the round" "$?" "0"
expect_grep "what stays of it is in the product: the signals" 'a signal of the round' "$K/RETRO.md"
expect_no_grep "without the path of the folder of the round" "$F" "$K/RETRO.md"
expect_no_grep "and without the home of whoever ran it" "$HOME" "$K/RETRO.md"
expect_grep "the plan of the round is there, with a word where the path was" 'Factory folder: `<the folder of the round>`' "$K/PLAN.md"
expect_no_grep "and no path of the folder" "$F" "$K/PLAN.md"
expect_exists "the numbers of the round are there" "$K/numbers.txt"
expect_eq "and nothing else" "$(cd "$K" && find . -type f | LC_ALL=C sort | tr '\n' ' ')" "./PLAN.md ./RETRO.md ./numbers.txt "
expect_grep "it says that the retrospective chose no action" 'RETRO\.md has no action' "$SCRATCH/close.out"
expect_grep "a worktree with a commit that the base does not have stays, and it says why" \
  '^  wt/app/feat-a: stays\. It has 1 commit\(s\) that origin/main does not have$' "$SCRATCH/close.out"
expect_grep "a worktree with a path that is not committed stays" \
  '^  wt/web/feat-c: stays\. It has 1 path\(s\) that are not committed$' "$SCRATCH/close.out"
expect_grep "a worktree whose item is not over on the board stays, though the base has all of it" \
  '^  wt/lib/feat-d: stays\. On the board its item, D1 at implementation, is not over$' "$SCRATCH/close.out"
expect_grep "the checkout of the base is needed while an item is not over" \
  '^  wt/app/_main: stays\. The board has 1 item\(s\) that are not over$' "$SCRATCH/close.out"
expect_grep "a folder of wt/ that is no worktree stays" '^  wt/app/notes: stays\. It is not a git worktree$' "$SCRATCH/close.out"
expect_grep "a worktree with nothing of its own, of an item that is over, is not needed any more: it names what git ignores there" \
  '^  wt/api/feat-b: not needed any more\. Everything in it is in origin/main\. What git ignores in it goes with it: local\.vars$' "$SCRATCH/close.out"
expect_exists "without --remove-merged nothing is removed" "$API"
expect_grep "it counts them" 'worktrees of wt/: 5 still needed, 1 not needed and still there, 0 removed' "$SCRATCH/close.out"
expect_grep "and says that the list is for the operator" '1 worktree\(s\) can go: show this list to the operator, and after their OK run this again with --remove-merged' "$SCRATCH/close.out"
expect_exists "the folder of the round says that it is closed" "$F/state/closed"
expect_eq "the product no longer notes it as open" "$(grep -c "^$F	" "$P/.open-rounds")" "0"
expect_grep "it commits nothing in the product, and says so" 'has changes that are not committed' "$SCRATCH/close.out"

start "$SCRATCH/round-two" --product "$P" --name "Round Two" --prefix u
expect_eq "once the round is closed the next one starts" "$?" "0"
start "$SCRATCH/again" --product "$P" --name "round one" --prefix v --with-open-rounds
expect_eq "a round with the name of one that the product keeps is refused" "$?" "1"
expect_grep "it says where that round is kept" 'already keeps a round with the name "round one", in rounds/round-one' "$SCRATCH/init.out"
expect_gone "and nothing is made for it" "$SCRATCH/again"

# --- The worktrees that are not needed any more -------------------------------------------------
# The first item is merged on the remote, and the fourth is over on the board.

git -C "$APP" push -q "$SCRATCH/origin-app.git" HEAD:main
items A1 feat-a "delivered" B1 feat-b "delivered" C1 feat-c "delivered" D1 feat-d "delivered"
echo "- 2026-11-30 12:00 · t-assistant · the retrospective, run after the first closing · RETRO.md" >> "$F/RETRO.md"

# An agent of this factory is running: Herdr has its name in the pane that the factory
# recorded. The reviewer of another factory has the same name in another pane.
fake_herdr
cat > "$FAKE/herdr" <<'EOF'
#!/bin/sh
if [ "$1 $2" = "agent list" ]; then
  echo '{"result": {"agents": [{"name": "t-implementer", "pane_id": "w1:p2", "agent_status": "idle"}, {"name": "t-reviewer", "pane_id": "w9:p9", "agent_status": "working"}]}}'
  exit 0
fi
exit 1
EOF
printf 't-implementer\tw1:p2\nt-reviewer\tw1:p3\n' > "$F/state/panes.tsv"
in_herdr --remove-merged
expect_eq "close.sh can be run again" "$?" "0"
expect_exists "nothing is removed while an agent of this factory is running" "$API"
expect_grep "it says who is running, and what to do" 'nothing was removed: agents of this factory are running \(t-implementer\)\. Bring the team down' "$SCRATCH/close.out"
expect_grep "the worktrees are listed all the same" '^  wt/app/feat-a: not needed any more' "$SCRATCH/close.out"
expect_grep "the copies are made anew" 'the retrospective, run after the first closing' "$K/RETRO.md"

fake_herdr
in_herdr --remove-merged
expect_eq "with the team down, --remove-merged removes" "$?" "0"
expect_gone "a worktree whose commits are now in the base is removed" "$APP"
expect_grep "and it says so" '^  wt/app/feat-a: removed' "$SCRATCH/close.out"
expect_gone "so is the one that had nothing of its own, with what git ignored in it" "$API"
expect_gone "the one whose item is over now" "$LIB"
expect_gone "and the clean checkout of the base" "$MAIN"
expect_exists "the worktree with a path that is not committed is still there" "$WEB/left.log"
expect_exists "and the folder that is no worktree" "$F/wt/app/notes"
expect_grep "the count is right" 'worktrees of wt/: 2 still needed, 0 not needed and still there, 4 removed' "$SCRATCH/close.out"
expect_no_grep "inside Herdr it does not say that the agents were not seen" 'Herdr is not reachable' "$SCRATCH/close.out"
expect_eq "the operator's checkout is still on its branch" "$(git -C "$SCRATCH/checkout-app" branch --show-current)" "main"

# The pull request of an item is merged with a squash: the base has the work of its two
# commits in one commit of its own. git merge-tree --write-tree, of git 2.38, sees it.
if ! new_repo sq feat-e; then fail "a worktree for the item that is squashed"; finish; fi
SQ=$WT
echo "the first half" >> "$SQ/README"; tgit -C "$SQ" commit -q -a -m "the first half"
echo "the second half" > "$SQ/second"; tgit -C "$SQ" add second; tgit -C "$SQ" commit -q -m "the second half"
git -C "$SQ" push -q "$SCRATCH/origin-sq.git" HEAD:refs/heads/feat-e
git clone -q "$SCRATCH/origin-sq.git" "$SCRATCH/merger"
tgit -C "$SCRATCH/merger" merge -q --squash origin/feat-e > /dev/null 2>&1
tgit -C "$SCRATCH/merger" commit -q -m "feat-e, squashed"
git -C "$SCRATCH/merger" push -q origin HEAD:main
if git -C "$SQ" merge-tree --write-tree HEAD HEAD > /dev/null 2>&1; then
  close
  expect_grep "a worktree whose commits were squashed into the base is not needed any more" \
    '^  wt/sq/feat-e: not needed any more\. Its 2 commit\(s\) are not in origin/main, which has their work: merging them into it changes nothing$' "$SCRATCH/close.out"
  close --remove-merged
  expect_gone "--remove-merged removes it" "$SQ"
  expect_grep "its branch stays: git cannot see a squash as a merge" '^  wt/sq/feat-e: removed\. Its branch feat-e stays' "$SCRATCH/close.out"
  expect_eq "and the commits of the branch are still in the checkout" "$(git -C "$SCRATCH/checkout-sq" rev-list --count main..feat-e)" "2"
  expect_grep "outside Herdr it says that the agents were not seen" 'Herdr is not reachable from here: whether an agent of this factory is running was not checked' "$SCRATCH/close.out"
else
  printf 'skip  this git has no merge-tree --write-tree: a squash is not seen, and the worktree stays\n'
fi

# --- A folder that was made without a product -----------------------------------------------------

G="$SCRATCH/plain"
start "$G" --name "A plain round" --prefix g
env -u HERDR_ENV "$G/bin/close.sh" > "$SCRATCH/close.out" 2>&1
expect_eq "a folder that was made without a product is not closed" "$?" "1"
expect_grep "it says what it needs" 'was not made from the factory of a product: name one with --product' "$SCRATCH/close.out"
expect_gone "and is not marked closed" "$G/state/closed"
env -u HERDR_ENV "$G/bin/close.sh" --product "$P" > "$SCRATCH/close.out" 2>&1
expect_eq "--product names the product that keeps what stays of it" "$?" "0"
expect_exists "under the name of the round" "$P/rounds/a-plain-round/RETRO.md"
env -u HERDR_ENV "$G/bin/close.sh" --product "$SCRATCH/nowhere" > "$SCRATCH/close.out" 2>&1
expect_eq "a folder that is not the factory of a product is refused" "$?" "1"
env -u HERDR_ENV "$G/bin/close.sh" --everything > "$SCRATCH/close.out" 2>&1
expect_eq "an argument that it does not have is a mistake of the caller" "$?" "2"

# Another folder has the name of a round that the product keeps: a colleague's, or a mistake.
H="$SCRATCH/elsewhere/round-one"
start "$H" --name "Round One" --prefix h
echo "- the signals of another round" >> "$H/RETRO.md"
env -u HERDR_ENV "$H/bin/close.sh" --product "$P" > "$SCRATCH/close.out" 2>&1
expect_eq "a round is not kept over another round of the same name" "$?" "1"
expect_grep "it says that the name is taken, and what to change" 'rounds/round-one is already there, and this folder did not make it' "$SCRATCH/close.out"
expect_no_grep "what the product kept of the first round is as it was" 'the signals of another round' "$K/RETRO.md"
expect_gone "and the folder is not marked closed" "$H/state/closed"

# --- A folder that was closed ---------------------------------------------------------------------

start "$F" --product "$P" --name "Round One" --prefix t --with-open-rounds
expect_eq "a new round is refused in the folder of a round that was closed" "$?" "1"
expect_grep "it says that a round takes a folder of its own, and how to go on with the old one" \
  'is the folder of a round that was closed .*a new round takes a folder of its own\. To go on with that round instead, remove' "$SCRATCH/init.out"
rm "$F/state/closed"
start "$F" --product "$P" --name "Round One" --prefix t --with-open-rounds
expect_eq "without state/closed the round goes on" "$?" "0"
expect_eq "and the product notes it as open again" "$(grep -c "^$F	" "$P/.open-rounds")" "1"

finish
