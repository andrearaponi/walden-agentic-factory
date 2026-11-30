#!/usr/bin/env bash
# shellcheck disable=SC2016  # the backticks in the rows are those of the table
# approve.test.sh — bin/approve.sh approves a design or a task plan only when the reviewer's
# last round 0 of the item found no blocker and no major, and the document is the text
# that round 0 read. Walden is a stand-in here: the test needs no walden, and approves
# nothing.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"
new_factory
cp "$F/board/STATUS.md" "$SCRATCH/STATUS.template"
if ! new_repo app feat-a; then fail "a worktree for the item"; finish; fi
APP=$WT

# The stand-in records its arguments and the folder it was run in, prints what the test
# gives it and exits with the status given.
BIN="$SCRATCH/standin"; mkdir -p "$BIN"
cat > "$BIN/walden" <<'EOF'
#!/bin/sh
printf '%s | %s\n' "$*" "$(pwd -P)" >> "$WALDEN_CALLS"
echo "Summary: review gate approved"
exit "$WALDEN_STATUS"
EOF
chmod +x "$BIN/walden"
export WALDEN_CALLS="$SCRATCH/walden.calls" WALDEN_STATUS=0
# approve <arguments>: bin/approve.sh run inside the worktree, as the spec agent runs it.
approve() { : > "$WALDEN_CALLS"; ( cd "$APP" && PATH="$BIN:$PATH" "$F/bin/approve.sh" "$@" ) > "$SCRATCH/approve.out" 2>&1; }
calls() { wc -l < "$WALDEN_CALLS" | tr -d ' '; }

# row <item> <feature cell>: the Items table of STATUS.md with that one row.
row() {
  awk -v row="| 1 | $1 | $2 | spec | t-spec | |" '
    { print } /^\| --- / && !done { print row; done = 1 }' "$SCRATCH/STATUS.template" > "$F/board/STATUS.md"
}
board() { cp "$F/board/_ITEM.md" "$F/board/$1"; }
say() { printf '%s\n' "$1" >> "$F/board/A1-feat-a.md"; }
sha() { git -C "$APP" rev-parse --short HEAD; }
# document <feature> <phase> <status> <sentence>: a document of the specification, with a
# front matter as Walden writes it, committed.
document() {
  mkdir -p "$APP/.walden/specs/$1"
  printf '%s\n' "---" "status: $3" "approved_at:" "---" "" "# The $2 of $1" "" "$4" > "$APP/.walden/specs/$1/$2.md"
  tgit -C "$APP" add ".walden/specs/$1/$2.md"; tgit -C "$APP" commit -q -m "$2 of $1: $3"
}
# gate <feature> <phase> <status>: what Walden changes at a gate: the front matter alone.
gate() {
  sed -e "s/^status: .*/status: $3/" -e "s/^approved_at:.*/approved_at: 2026-11-28T10:00:00Z/" \
    "$APP/.walden/specs/$1/$2.md" > "$SCRATCH/gate.new"
  mv "$SCRATCH/gate.new" "$APP/.walden/specs/$1/$2.md"
}

document feat-a requirements in-review "WHEN the tool starts, the system SHALL print hello."
document feat-a design in-review "One script prints the word."
read_at=$(sha)

# --- What it cannot check -------------------------------------------------------------------

approve
expect_eq "no argument prints the usage" "$?" "2"
expect_grep "of the script" 'bin/approve.sh <feature> <phase>' "$SCRATCH/approve.out"
approve feat-a release
expect_eq "a phase that Walden does not have is a mistake of the caller" "$?" "2"
approve feat-a design
expect_eq "an item that STATUS.md does not list cannot be checked" "$?" "2"
expect_grep "and it says which row is missing" 'no row of board/STATUS.md, "## Items", has a Feature cell that starts with feat-a' "$SCRATCH/approve.out"
# In a live round the orchestrator wrote the path of the worktree in the cell, and three
# approvals were refused: the name comes first, and the path is not the name.
row A1 '`wt/app/feat-a`'
approve feat-a design
expect_eq "a cell that starts with the path of the worktree does not name it" "$?" "2"
expect_grep "and the refusal says what the cell must start with" 'a Feature cell that starts with feat-a, the name of this worktree' "$SCRATCH/approve.out"
row A1 '`feat-a`'
approve feat-a design
expect_eq "nor can an item without a board" "$?" "2"
board A1-feat-a.md
approve feat-b design
expect_eq "nor a feature that has no such document" "$?" "2"
( cd "$SCRATCH" && PATH="$BIN:$PATH" "$F/bin/approve.sh" feat-a design ) > "$SCRATCH/approve.out" 2>&1
expect_eq "a folder outside the factory's worktrees cannot be checked" "$?" "2"
"$F/bin/worktree.sh" main app "$SCRATCH/checkout-app" > /dev/null 2>&1
( cd "$F/wt/app/_main" && PATH="$BIN:$PATH" "$F/bin/approve.sh" feat-a design ) > "$SCRATCH/approve.out" 2>&1
expect_eq "the clean checkout of the base is nobody's item" "$?" "2"
mkdir -p "$SCRATCH/gitonly"; ln -s "$(command -v git)" "$SCRATCH/gitonly/git"
( cd "$APP" && PATH="$SCRATCH/gitonly:/usr/bin:/bin" "$F/bin/approve.sh" feat-a design ) > "$SCRATCH/approve.out" 2>&1
expect_eq "without walden nothing can be approved, and it says so" "$?" "2"
expect_grep "in one line" 'no walden in PATH' "$SCRATCH/approve.out"

# --- The requirements need no round 0 ---------------------------------------------------------

approve feat-a requirements
expect_eq "the requirements are approved as they are" "$?" "0"
expect_eq "by walden, in the worktree" "$(cat "$WALDEN_CALLS")" "review approve feat-a --phase requirements | $(cd "$APP" && pwd -P)"

# --- A design that no round 0 read -------------------------------------------------------------

approve feat-a design
expect_eq "a design without a round 0 is refused" "$?" "1"
expect_grep "with the line that the reviewer has to write" '^REFUSED no round 0: the board of A1 has no line "DONE A1 round 0 @ app=<sha>' "$SCRATCH/approve.out"
expect_grep "and the commit to hand over" "hand it A1 at app=$read_at" "$SCRATCH/approve.out"
expect_eq "and walden is not asked" "$(calls)" "0"

say "DONE A1 review @ app=$read_at: 0 blocker, 0 major, 0 minor"
say "DONE A1 delta @ app=$read_at: clean"
approve feat-a design
expect_eq "a code review and a delta pass are not a round 0" "$?" "1"
expect_grep "the board still has no round 0" '^REFUSED no round 0: ' "$SCRATCH/approve.out"
say "DONE A1 round 0 @ app=$read_at: 0 blocker, 1 major, 2 minor"
approve feat-a design
expect_eq "a round 0 that found a major is refused" "$?" "1"
expect_grep "with what it found" '^REFUSED the last round 0 of A1 found 0 blocker and 1 major' "$SCRATCH/approve.out"
say "DONE A1 round 0 @ app=$read_at: 1 blocker, 0 major, 0 minor"
approve feat-a design
expect_eq "and so is one that found a blocker" "$?" "1"
expect_eq "walden is still not asked" "$(calls)" "0"

# --- The text that round 0 read ------------------------------------------------------------------

say "DONE A1 round 0 @ app=$read_at: 0 blocker, 0 major, 3 minor"
approve feat-a design
expect_eq "a round 0 without blocker and major, at the commit of the worktree: approved" "$?" "0"
expect_eq "by walden, once, in the worktree" "$(cat "$WALDEN_CALLS")" "review approve feat-a --phase design | $(cd "$APP" && pwd -P)"
expect_grep "it says which reading it rests on" "^approve: A1: round 0 at app=$read_at found no blocker and no major, and read the text of: requirements design$" "$SCRATCH/approve.out"
expect_grep "and that it committed nothing" 'Nothing was committed: the spec agent commits the approval' "$SCRATCH/approve.out"
( cd "$F" && : > "$WALDEN_CALLS" && PATH="$BIN:$PATH" bin/approve.sh feat-a design wt/app/feat-a ) > "$SCRATCH/approve.out" 2>&1
expect_eq "the worktree can be the third argument, for whoever is not in it" "$?" "0"
expect_eq "walden still runs in the worktree" "$(cat "$WALDEN_CALLS")" "review approve feat-a --phase design | $(cd "$APP" && pwd -P)"

# The approval is a commit of front matter: it asks for no new reading.
gate feat-a design approved
approve feat-a design
expect_eq "front matter that is not committed is not text" "$?" "0"
tgit -C "$APP" commit -q -a -m "design approved"
approve feat-a design
expect_eq "a commit that changes only the front matter keeps the reading" "$?" "0"
echo "another item" >> "$APP/README"; tgit -C "$APP" commit -q -a -m "the merge of a dependency"
approve feat-a design
expect_eq "and so does a commit that leaves the document alone" "$?" "0"

# A changed sentence is a text that round 0 did not read.
printf '%s\n' "It reads nothing." >> "$APP/.walden/specs/feat-a/design.md"
approve feat-a design
expect_eq "a sentence that is not committed is refused" "$?" "1"
expect_grep "as text that is not committed" '^REFUSED \.walden/specs/feat-a/design\.md has text that is not committed' "$SCRATCH/approve.out"
tgit -C "$APP" commit -q -a -m "design corrected"
approve feat-a design
expect_eq "a sentence committed after round 0 is refused" "$?" "1"
expect_grep "as a change after round 0" "^REFUSED \.walden/specs/feat-a/design\.md changed after round 0: below its front matter it is not the text at $read_at" "$SCRATCH/approve.out"
expect_grep "with the sentence" '^  > It reads nothing\.$' "$SCRATCH/approve.out"
expect_grep "and with the commit to hand over" "ends with a round 0 line at app=$(sha)" "$SCRATCH/approve.out"
expect_eq "and walden is not asked" "$(calls)" "0"
say "DONE A1 round 0 @ app=$(sha): 0 blocker, 0 major, 0 minor"
approve feat-a design
expect_eq "a new round 0 at the corrected commit clears it" "$?" "0"

# The task plan is written after the design is approved: the same reading did not see it.
document feat-a tasks in-review "- [ ] 1.1 Write the script."
approve feat-a tasks
expect_eq "a task plan written after the last round 0 is refused" "$?" "1"
expect_grep "because that commit does not have it" 'did not read \.walden/specs/feat-a/tasks\.md: that commit does not have it' "$SCRATCH/approve.out"
say "DONE A1 round 0 @ app=$(sha): 0 blocker, 0 major, 1 minor"
approve feat-a tasks
expect_eq "and approved after a round 0 of its own" "$?" "0"
approve feat-a design
expect_eq "the design, unchanged since, needs no other reading" "$?" "0"

# The reviewer read the design against the requirements. Requirements that change after
# round 0 are approved without a reading of their own: the design then waits for one.
printf '%s\n' "WHEN the tool starts twice, the system SHALL print hello once." >> "$APP/.walden/specs/feat-a/requirements.md"
tgit -C "$APP" commit -q -a -m "requirements revised"
approve feat-a requirements
expect_eq "revised requirements are approved as they are" "$?" "0"
approve feat-a design
expect_eq "the design under them is refused, though its own text did not change" "$?" "1"
expect_grep "by the name of the document that changed" '^REFUSED \.walden/specs/feat-a/requirements\.md changed after round 0' "$SCRATCH/approve.out"
approve feat-a tasks
expect_eq "and so is the task plan" "$?" "1"
say "DONE A1 round 0 @ app=$(sha): 0 blocker, 0 major, 0 minor"
approve feat-a design
expect_eq "a round 0 that read the revised requirements clears the design" "$?" "0"
approve feat-a tasks
expect_eq "and the task plan" "$?" "0"
expect_grep "which rests on the three documents" 'read the text of: requirements design tasks$' "$SCRATCH/approve.out"

# --- A line that does not cover the worktree ---------------------------------------------------------

say "DONE A1 round 0 @ api=$(sha): 0 blocker, 0 major, 0 minor"
approve feat-a tasks
expect_eq "a round 0 that names another repository is refused" "$?" "1"
expect_grep "by the name of this one" '^REFUSED the last round 0 of A1 names no commit of app' "$SCRATCH/approve.out"
say "DONE A1 round 0 @ app=abcdef1 api=$(sha): 0 blocker, 0 major, 0 minor"
approve feat-a tasks
expect_eq "a commit that the repository does not have is refused" "$?" "1"
expect_grep "by its name" 'names abcdef1, which is not a commit of app' "$SCRATCH/approve.out"
say "DONE A1 round 0 @ api=1234567, app=$(sha): 0 blocker, 0 major, 0 minor"
approve feat-a tasks
expect_eq "a line that names two repositories is read for this one" "$?" "0"
say "DONE A1 round 0 @ app=$(sha): clean"
approve feat-a tasks
expect_eq "a line that does not say what it found is refused" "$?" "1"
say "- 2026-11-28 10:00 t-reviewer: DONE A1 round 0 @ app=$(sha): 0 blocker, 0 major, 0 minor"
approve feat-a tasks
expect_eq "a closing line inside a log line is read, as bin/wait.py reads it" "$?" "0"

# --- A revision: the Walden feature has another name than the worktree ------------------------------

row A1 'feat-a (Walden: other, revision)'
document other requirements approved "WHEN the old feature runs, the system SHALL say so."
document other design in-review "The old feature, revised."
say "DONE A1 round 0 @ app=$(sha): 0 blocker, 0 major, 0 minor"
approve other design
expect_eq "the item is found by the first word of its Feature cell" "$?" "0"
expect_eq "and walden is asked for the feature that was named" "$(cat "$WALDEN_CALLS")" "review approve other --phase design | $(cd "$APP" && pwd -P)"
row A10 '`feat-a-more`'
approve other design
expect_eq "a longer name that starts like this one is another item" "$?" "2"
row A1 '`feat-a`'

# --- Walden has the last word -------------------------------------------------------------------------

WALDEN_STATUS=1 approve other design
expect_eq "when walden refuses, nothing is approved" "$?" "1"
expect_grep "and it says so" 'walden did not approve the design of other' "$SCRATCH/approve.out"

finish
