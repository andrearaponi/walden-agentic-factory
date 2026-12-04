#!/usr/bin/env bash
# install.test.sh — install.sh puts the committed skill where pi and Claude Code look for
# it, replaces an older copy, and refuses what somebody arranged on purpose. It runs with a
# home of its own: the home of the person who runs the tests is never touched.
#
# The commands that the README gave before this script ran in one shell, and kept a path
# in a variable. An agent that ran them one call at a time would have reached a delete with
# that variable empty. A script has one shell, and stops at the first variable that is not set.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"
scratch
if [ ! -f "$SKILL/install.sh" ]; then
  printf 'skip  this tree has no install.sh: an installed copy has none\n'
  finish
fi

# A clone of the tree under test, with one commit, and an empty home.
REPO="$SCRATCH/clone"; ROOM="$SCRATCH/home"
mkdir -p "$REPO" "$ROOM"
cp -R "$SKILL/SKILL.md" "$SKILL/assets" "$SKILL/references" "$SKILL/scripts" "$SKILL/install.sh" "$REPO/"
git init -q -b main "$REPO"
tgit -C "$REPO" add -A; tgit -C "$REPO" commit -q -m "the skill"
DEST="$ROOM/.agents/skills/walden-agentic-factory"
LINK="$ROOM/.claude/skills/walden-agentic-factory"
FOUR="SKILL.md assets references scripts "
install() { HOME="$ROOM" "$REPO/install.sh" "$@" > "$SCRATCH/install.out" 2>&1; }
# entries <folder>: the names in a folder, the hidden ones too, on one line.
entries() { find "$1" -mindepth 1 -maxdepth 1 -exec basename {} \; | LC_ALL=C sort | tr '\n' ' '; }
# committed: the four parts of the commit the clone is on, in $SCRATCH/committed.
committed() {
  rm -rf "$SCRATCH/committed" "$SCRATCH/committed.tar"; mkdir "$SCRATCH/committed"
  git -C "$REPO" archive --format=tar -o "$SCRATCH/committed.tar" HEAD SKILL.md assets references scripts
  tar -xf "$SCRATCH/committed.tar" -C "$SCRATCH/committed"
}
# mark: a file inside the installed copy, which the next install that succeeds removes.
MARK="$DEST/references/mark"
mark() { echo "left as it was" > "$MARK"; }

# --- A first install ---------------------------------------------------------------------

install
expect_eq "install.sh installs in a home that has nothing" "$?" "0"
committed
expect_eq "the installed copy is the commit, file by file" "$(diff -r "$SCRATCH/committed" "$DEST" 2>&1)" ""
expect_eq "and holds the four parts, and nothing else" "$(entries "$DEST")" "$FOUR"
expect_eq "the installed scripts are executable" "$(find "$DEST/scripts" -type f ! -perm -100 | tr '\n' ' ')" ""
expect_eq "nothing is left next to the folder of the skills" "$(entries "$ROOM/.agents")" "skills "
expect_eq "nor inside it" "$(entries "$ROOM/.agents/skills")" "walden-agentic-factory "
expect_gone "a home without .claude gets no link for Claude Code" "$ROOM/.claude"
expect_grep "it says what it installed, with the version" '^installed: walden-agentic-factory [0-9]+\.[0-9]+\.[0-9]+, from ' "$SCRATCH/install.out"
expect_grep "and that it installed nothing else" '^Nothing else was installed' "$SCRATCH/install.out"

# --- What is installed is the commit ------------------------------------------------------

echo "A line that is not committed." >> "$REPO/SKILL.md"
install
expect_no_grep "a change that is not committed is not installed" 'A line that is not committed' "$DEST/SKILL.md"
expect_grep "and the script says so" 'was not installed: the copy is the commit' "$SCRATCH/install.out"
tgit -C "$REPO" checkout -q -- SKILL.md

# --- An older copy is replaced --------------------------------------------------------------

echo "A file of an older version." > "$DEST/references/gone.md"
echo "A sentence of the new version." >> "$REPO/references/running.md"
tgit -C "$REPO" commit -q -a -m "a new version"
install
expect_eq "install.sh installs over a copy that is there" "$?" "0"
expect_gone "a file that the new version does not have is removed" "$DEST/references/gone.md"
expect_grep "and what the new version has is there" 'A sentence of the new version' "$DEST/references/running.md"
committed
expect_eq "the copy is the new commit, file by file" "$(diff -r "$SCRATCH/committed" "$DEST" 2>&1)" ""
expect_eq "and nothing is left next to the folder of the skills" "$(entries "$ROOM/.agents")" "skills "
: > "$DEST/.DS_Store"
install
expect_eq "what the Finder of macOS leaves in the copy does not stop an install" "$?" "0"
expect_eq "and goes with the old copy" "$(entries "$DEST")" "$FOUR"

# --- The link for Claude Code ---------------------------------------------------------------

mkdir "$ROOM/.claude"
install
expect_eq "install.sh succeeds in a home with .claude" "$?" "0"
expect_eq "a home with .claude gets the link, a relative one" "$(readlink "$LINK" 2> /dev/null)" "../../.agents/skills/walden-agentic-factory"
expect_exists "and Claude Code finds the skill through it" "$LINK/SKILL.md"
mark
install
expect_eq "a second install keeps the link" "$(readlink "$LINK" 2> /dev/null)" "../../.agents/skills/walden-agentic-factory"
expect_gone "and installs: the copy is new" "$MARK"
# A second `ln -s` onto a link to a folder would put a link inside that folder: one that
# points nowhere, which a test for a file that exists does not see.
expect_eq "and puts no link inside the installed skill" "$(entries "$DEST")" "$FOUR"
rm "$LINK"
install --no-claude
expect_eq "--no-claude installs" "$?" "0"
expect_gone "and makes no link, in a home with .claude" "$LINK"
rm -rf "$ROOM/.claude"
install --claude
expect_exists "--claude makes the link, in a home without .claude" "$LINK/SKILL.md"
ln -s nowhere "$SCRATCH/dangling"; rm "$LINK"; mv "$SCRATCH/dangling" "$LINK"
install
expect_exists "a link that leads nowhere is replaced" "$LINK/SKILL.md"
expect_grep "and the script says where it led" 'the link that was there led to nowhere, which is not there' "$SCRATCH/install.out"

# The folder of Claude Code can itself be reached through a link, as in a home whose
# settings are kept in another folder: a relative link would lead elsewhere from there.
rm "$LINK"; mv "$ROOM/.claude" "$SCRATCH/settings-of-claude"; ln -s "$SCRATCH/settings-of-claude" "$ROOM/.claude"
install
expect_eq "install.sh installs when .claude is a link" "$?" "0"
expect_exists "and the link it makes leads to the skill" "$LINK/SKILL.md"
rm "$ROOM/.claude"; mv "$SCRATCH/settings-of-claude" "$ROOM/.claude"; rm "$LINK"

# The folder of Claude Code's skills can be a link to the folder of the skills: Claude Code
# finds the skill there already, and a link would land inside the installed copy.
rmdir "$ROOM/.claude/skills"; ln -s ../.agents/skills "$ROOM/.claude/skills"
install
expect_eq "install.sh installs when the two folders of skills are one" "$?" "0"
expect_grep "and says that no link is needed" 'is the same folder: it needs no link' "$SCRATCH/install.out"
expect_eq "nothing is put inside the installed skill" "$(entries "$DEST")" "$FOUR"
install
expect_eq "and a second install does the same" "$? $(entries "$DEST")" "0 $FOUR"
rm "$ROOM/.claude/skills"; mkdir "$ROOM/.claude/skills"

# --- What it refuses, before it replaces anything --------------------------------------------

mark; mkdir "$LINK"; echo "somebody's copy" > "$LINK/SKILL.md"
install
expect_eq "a folder where the link of Claude Code goes is refused" "$?" "1"
expect_grep "with the reason" 'is not a link: somebody put a copy of the skill there' "$SCRATCH/install.out"
expect_grep "the folder is left as it is" "somebody's copy" "$LINK/SKILL.md"
expect_exists "and the installed copy was not replaced" "$MARK"
install --no-claude
expect_eq "--no-claude installs next to that folder" "$?" "0"
expect_grep "and leaves it alone" "somebody's copy" "$LINK/SKILL.md"
rm -rf "$LINK"

mark; mkdir "$SCRATCH/elsewhere"; ln -s "$SCRATCH/elsewhere" "$LINK"
install
expect_eq "a link for Claude Code that leads somewhere else is refused" "$?" "1"
expect_grep "with where it leads" "is a link to $SCRATCH/elsewhere, not to " "$SCRATCH/install.out"
expect_eq "the link is left as it is" "$(readlink "$LINK")" "$SCRATCH/elsewhere"
expect_exists "and the copy was not replaced either" "$MARK"
rm "$LINK"

mv "$DEST" "$SCRATCH/mine"; ln -s "$SCRATCH/mine" "$DEST"; echo "left as it was" > "$SCRATCH/mine/references/mark"
install
expect_eq "a link where the skill goes is refused" "$?" "1"
expect_grep "with where it points" "is a link to $SCRATCH/mine" "$SCRATCH/install.out"
expect_exists "and what it points to is left as it is" "$SCRATCH/mine/references/mark"
rm "$DEST"; mv "$SCRATCH/mine" "$DEST"

# A folder that holds more than the four parts is not a copy that this script made. It can
# be a clone of the repository, which works as an installed skill and has somebody's work
# in it: replacing it would delete that.
mark; echo "notes of mine" > "$DEST/notes.md"
install
expect_eq "a folder of the skill that holds something more is refused" "$?" "1"
expect_grep "with what it holds" 'holds more than a copy of the skill: notes\.md\.' "$SCRATCH/install.out"
expect_grep "what it holds is left as it is" 'notes of mine' "$DEST/notes.md"
expect_exists "and the copy in it was not replaced" "$MARK"
rm "$DEST/notes.md"

mv "$DEST" "$SCRATCH/copy-of-before"
git clone -q "$REPO" "$DEST"
HOME="$ROOM" "$DEST/install.sh" > "$SCRATCH/install.out" 2>&1
expect_eq "a clone in the place of the skill does not delete itself" "$?" "1"
expect_grep "it says that the folder holds more" 'holds more than a copy of the skill: \.git' "$SCRATCH/install.out"
expect_exists "and the clone is still a repository" "$DEST/.git"
install
expect_eq "nor does the script of another clone replace it" "$?" "1"
expect_exists "the clone is still there" "$DEST/.git"
rm -rf "$DEST"; mv "$SCRATCH/copy-of-before" "$DEST"

mark
install --everything
expect_eq "an argument that it does not have is a mistake of the caller" "$?" "2"
expect_grep "and it prints its usage" 'install.sh \[--claude \| --no-claude\]' "$SCRATCH/install.out"
expect_exists "and installs nothing" "$MARK"

HOME="" "$REPO/install.sh" > "$SCRATCH/install.out" 2>&1
expect_eq "an empty HOME is refused" "$?" "1"
HOME="$SCRATCH/no-such-home" "$REPO/install.sh" > "$SCRATCH/install.out" 2>&1
expect_eq "so is a HOME that is not a folder" "$?" "1"
expect_gone "and no such folder is made" "$SCRATCH/no-such-home"

# The old copy is moved away before the new one takes its place. When the new one cannot be
# put there, the old one goes back: here a stand-in for mv fails on the new copy alone.
mkdir "$SCRATCH/bin"
# shellcheck disable=SC2016  # the "$1" is the stand-in's own
printf '%s\n' '#!/bin/sh' 'case "$1" in */new) exit 1 ;; esac' "exec \"$(command -v mv)\" \"\$@\"" > "$SCRATCH/bin/mv"
chmod +x "$SCRATCH/bin/mv"
mark
HOME="$ROOM" PATH="$SCRATCH/bin:$PATH" "$REPO/install.sh" > "$SCRATCH/install.out" 2>&1
expect_eq "an install that cannot put the new copy in its place fails" "$?" "1"
expect_exists "and the copy that was there is back" "$MARK"
expect_grep "the script says that it is" 'the copy that was in .*walden-agentic-factory is back' "$SCRATCH/install.out"
expect_eq "with nothing left next to the folder of the skills" "$(entries "$ROOM/.agents")" "skills "

# A copy of the files is not the repository: there is no commit to install.
mkdir "$SCRATCH/copy"
cp -R "$REPO/SKILL.md" "$REPO/assets" "$REPO/references" "$REPO/scripts" "$REPO/install.sh" "$SCRATCH/copy/"
HOME="$ROOM" "$SCRATCH/copy/install.sh" > "$SCRATCH/install.out" 2>&1
expect_eq "a copy of the files without their repository is refused" "$?" "1"
expect_grep "with what to do" 'is not a git repository: clone the repository|is inside another repository' "$SCRATCH/install.out"
expect_exists "and the installed copy is left as it is" "$MARK"

# A commit that lost a part of the skill is not installed over a copy that works.
tgit -C "$REPO" rm -q -r references; tgit -C "$REPO" commit -q -m "a commit without the references"
install
expect_eq "a commit without one of the four parts is refused" "$?" "1"
expect_grep "with the part that is missing" 'the commit you are on has no references' "$SCRATCH/install.out"
expect_exists "and the copy that works is left as it is" "$MARK"

finish
