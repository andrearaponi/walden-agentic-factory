#!/usr/bin/env bash
# metrics.test.sh — bin/metrics.py reads the closing lines and the log lines that the
# roles write. The forms of before stay valid: a round in progress keeps its boards.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"
new_factory

# cell <item> <column>: a cell of the table that metrics.py printed.
cell() {
  awk -F'|' -v item="$1" -v column="$2" '
    function trim(text) { gsub(/^ +| +$/, "", text); return text }
    trim($2) == "Item" { for (i = 1; i <= NF; i++) if (trim($i) == column) wanted = i }
    wanted && trim($2) == item { print trim($wanted) }' "$SCRATCH/metrics.out"
}

# STATUS.md with the headings that the scripts read, and lines in the forms of the template.
cat > "$F/board/STATUS.md" <<'EOF'
# Status — test round

## Items

| # | Item | Feature | Phase | Holder | Waiting for |
| --- | --- | --- | --- | --- | --- |
| 1 | A1 | `feat-a` | ready | t-implementer | |
| 2 | A10 | `feat-b` | review | t-implementer2 | |

## Decisions

- 2026-11-20 16:00 — question 3 (asked 2026-11-20 10:00): B, with a limit of ten calls (changed)
- 2026-11-20 11:30 — question 2 (asked 2026-11-20 11:00): A (as recommended)
- 2026-11-20 09:00 — question 1 (asked 2026-11-20 08:00): A (as recommended)
- 2026-11-19 18:00 — question 0: go on with the queue as it is

## Waiting on the operator

### Blocking

- **4** (2026-11-20 15:00, A1) — Which contract for the export? Options: A the old one; B a new one. Recommended: A, because nothing else reads it. Risk: low. Waiting behind it: t-implementer.

### Non-blocking

- **5** (2026-11-20 15:10, A10) — The name of the flag. Decided by default: A, because the repository uses that form.
- **6** (2026-11-20 15:20, A10) — A follow-up for the next round?

## Log

- 2026-11-20 10:00 — A1 preparation: worktrees and board
- 2026-11-20 12:00 — A10 preparation
- 2026-11-20 13:00 — A10 starts its code once A1 is ready
- 2026-11-20 13:15 — BA1 ready
- 2026-11-20 13:30 — A1 not ready: preflight-delivery names a home folder
- 2026-11-20 14:30 — A1 ready
- 2026-11-20 16:45 — A1 ready again after a fix
EOF

cp "$F/board/_ITEM.md" "$F/board/A1-feat-a.md"
cat >> "$F/board/A1-feat-a.md" <<'EOF'
- 2026-11-20 10:05 t-spec: specification written
DONE A1 spec
DONE A1 review: 0 blocker, 2 major, 1 minor
BLOCKED A1 the proof of task 2 cannot run
DONE A1 spec
DONE A1 review @ app=1a2b3c4: 0 blocker, 0 major, 0 minor
DONE A1 implementation
DONE A1 review @ app=2b3c4d5 api=3c4d5e6: 0 blocker, 1 major, 4 minor
DONE A1 fixes
DONE A1 review @ app=4d5e6f7 api=3c4d5e6: 0 blocker, 0 major, 2 minor
DONE A1 fixes
DONE A1 delta @ app=5e6f7a8 api=3c4d5e6: clean
EOF
cp "$F/board/_ITEM.md" "$F/board/A10-feat-b.md"
cat >> "$F/board/A10-feat-b.md" <<'EOF'
DONE A10 spec
DONE A10 review @ app=9f8e7d6: 1 blocker, 0 major, 0 minor
EOF

"$F/bin/metrics.py" > "$SCRATCH/metrics.out" 2>&1
expect_eq "metrics.py runs" "$?" "0"
expect_eq "hours from the first log line to ready" "$(cell A1 Hours)" "4.5"
expect_eq "a line that names the item inside a longer id, names it elsewhere than before ready, or says it is not ready, is not its ready line" "$(cell A1 Ready)" "11-20 14:30"
expect_eq "and an item that is only waited for is not ready" "$(cell A10 Ready)" "—"
expect_eq "an item logged ready twice keeps the first time" "$(cell A1 Ready)" "11-20 14:30"
expect_eq "turns that ended with DONE" "$(cell A1 DONE)" "10"
expect_eq "turns that ended with BLOCKED" "$(cell A1 BLOCKED)" "1"
expect_eq "review rounds: the old closing line and the one with commits both count" "$(cell A1 "Review rounds")" "4"
expect_eq "findings by severity" "$(cell A1 Blocker)/$(cell A1 Major)/$(cell A1 Minor)" "0/3/7"
expect_eq "another item whose name starts the same is counted apart" "$(cell A10 "Review rounds")/$(cell A10 Blocker)" "1/1"
expect_eq "a delta pass is counted, and not as a review round" "$(cell A1 "Delta passes")" "1"

# The operator's decisions: the #1 wait of a round, so it is counted.
expect_grep "decisions: as recommended, changed, and those without the mark" \
  '^- Operator: 4 decisions recorded: 2 as recommended, 1 changed\.' "$SCRATCH/metrics.out"
expect_grep "open questions, and the choices taken by default" \
  'Still open: 1 blocking, 2 non-blocking questions, 1 of them decided by default\.$' "$SCRATCH/metrics.out"
expect_grep "how long the answers took, when a decision says when it was asked" \
  '^- Answers of the operator: 3 timed; the median came after 1\.0 hours, the longest after 6\.0 hours\.$' "$SCRATCH/metrics.out"

finish
