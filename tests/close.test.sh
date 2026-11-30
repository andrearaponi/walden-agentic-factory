#!/usr/bin/env bash
# shellcheck disable=SC2016  # the backticks in the lines are those of the plan
# close.test.sh — bin/close.sh keeps what stays of a round in the factory of its product,
# says which worktrees are not needed any more, and removes them only when it is told. A
# round that is not closed keeps the next one from starting.
#
# In one product four rounds ran one after the other without a retrospective: two of them
# started less than eighty minutes after the delivery before. Twelve worktrees of merged
# branches stayed behind, 7.9 GB of them.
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
close() { "$F/bin/close.sh" "$@" > "$SCRATCH/close.out" 2>&1; }
K="$P/rounds/round-one"

start "$F" --product "$P" --name "Round One" --prefix t
expect_eq "a round starts from the product" "$?" "0"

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

# --- What the round leaves ----------------------------------------------------------------------
# Four worktrees: an item with a commit of its own, an item that changed nothing, an item
# with a file that is not committed, and the clean checkout of the base.

if ! new_repo app feat-a; then fail "a worktree for the first item"; finish; fi
APP=$WT
echo "the work of the item" >> "$APP/README"; tgit -C "$APP" commit -q -a -m "the work of the item"
if ! new_repo api feat-b; then fail "a worktree for the second item"; finish; fi
API=$WT
if ! new_repo web feat-c; then fail "a worktree for the third item"; finish; fi
WEB=$WT
echo "left by a run" > "$WEB/left.log"
"$F/bin/worktree.sh" main app "$SCRATCH/checkout-app" > /dev/null 2>&1
MAIN="$F/wt/app/_main"
expect_exists "the round has a clean checkout of the base" "$MAIN"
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
expect_grep "a worktree with nothing of its own is not needed any more" '^  wt/api/feat-b: not needed any more' "$SCRATCH/close.out"
expect_grep "nor is the clean checkout of the base" '^  wt/app/_main: not needed any more' "$SCRATCH/close.out"
expect_exists "without --remove-merged nothing is removed" "$API"
expect_grep "it counts them" 'worktrees of wt/: 2 still needed, 2 not needed and still there, 0 removed' "$SCRATCH/close.out"
expect_grep "and says how the ones that are not needed go" '2 worktree\(s\) can go: run this again with --remove-merged' "$SCRATCH/close.out"
expect_exists "the folder of the round says that it is closed" "$F/state/closed"
expect_eq "the product no longer notes it as open" "$(grep -c "^$F	" "$P/.open-rounds")" "0"
expect_grep "it commits nothing in the product, and says so" 'has changes that are not committed' "$SCRATCH/close.out"

start "$SCRATCH/round-two" --product "$P" --name "Round Two" --prefix u
expect_eq "once the round is closed the next one starts" "$?" "0"

# --- The worktrees that are not needed any more -------------------------------------------------
# The item is merged on the remote: its commit is now in the base.

git -C "$APP" push -q "$SCRATCH/origin-app.git" HEAD:main
echo "- 2026-11-30 12:00 · t-assistant · the retrospective, run after the first closing · RETRO.md" >> "$F/RETRO.md"
close --remove-merged
expect_eq "close.sh can be run again" "$?" "0"
expect_grep "the copies are made anew" 'the retrospective, run after the first closing' "$K/RETRO.md"
expect_gone "a worktree whose commits are now in the base is removed" "$APP"
expect_grep "and it says so" '^  wt/app/feat-a: removed' "$SCRATCH/close.out"
expect_gone "so is the one that had nothing of its own" "$API"
expect_gone "and the clean checkout of the base" "$MAIN"
expect_exists "the worktree with a path that is not committed is still there" "$WEB/left.log"
expect_grep "the count is right" 'worktrees of wt/: 1 still needed, 0 not needed and still there, 3 removed' "$SCRATCH/close.out"
expect_eq "the operator's checkout is still on its branch" "$(git -C "$SCRATCH/checkout-app" branch --show-current)" "main"

# --- A folder that was made without a product -----------------------------------------------------

G="$SCRATCH/plain"
start "$G" --name "A plain round" --prefix g
"$G/bin/close.sh" > "$SCRATCH/close.out" 2>&1
expect_eq "a folder that was made without a product is not closed" "$?" "1"
expect_grep "it says what it needs" 'was not made from the factory of a product: name one with --product' "$SCRATCH/close.out"
expect_gone "and is not marked closed" "$G/state/closed"
"$G/bin/close.sh" --product "$P" > "$SCRATCH/close.out" 2>&1
expect_eq "--product names the product that keeps what stays of it" "$?" "0"
expect_exists "under the name of the round" "$P/rounds/a-plain-round/RETRO.md"
"$G/bin/close.sh" --product "$SCRATCH/nowhere" > "$SCRATCH/close.out" 2>&1
expect_eq "a folder that is not the factory of a product is refused" "$?" "1"
"$G/bin/close.sh" --everything > "$SCRATCH/close.out" 2>&1
expect_eq "an argument that it does not have is a mistake of the caller" "$?" "2"

finish
