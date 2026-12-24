# Pending hand-offs

Pending hand-offs let the operator's assistant inspect every outstanding local merge request and blocking assistant question in a read-only `status --for assistant` view, even after a wait returns or a note is logged, without modifying the event log, cursors, or the JSON format 1 contract.

## Sub-features

- `handoffs-merge-requests` tracks each open local merge request by item and repository (`merge request`), preserves the first open request sequence and time across refreshes while updating `recheck <commit> against <base>`, clears one repository on `merge done`, and cancels open requests on reassignment or `drop`.
- `handoffs-questions` lists unanswered blocking assistant questions (`ask --file <question.json>` with `"audience": "assistant"` and `"blocking": true`), excludes non-blocking and operator-only questions, stays visible after `note`, and clears on `answer <n>`.
- `handoffs-wait-inbox` advances the caller cursor with `wait` and `inbox` (`inbox --since <seq>` replays earlier events concerning the caller without moving the cursor) while leaving every unresolved hand-off visible in `status --for assistant`.
- `handoffs-read-only-view` prints `== Pending for assistant` wrapped to 80 columns for `status --for assistant`, omits the section on default `status` and `status --for operator`, keeps `status --for assistant --json` at the exact 13-key format 1 contract, and leaves `board/events.jsonl` and `state/cursors/` byte-identical with unchanged mtimes.
- `handoffs-hold-close` replaces actionable items with `round paused: no action needed while held` on `hold`, shows `(<N> min since resume)` for pre-resume items after `resume`, and prints `round closed: no action needed` after `close`.

- `handoffs-pending` prints with `pending` what is still open for its caller: the open moves under `== Open for <name>`, what was settled before the caller saw it, the hand-offs with no confirmed arrival, whether a wait runs and, for the assistant, the new events for the orchestrator. It moves no cursor and changes no file of the round.

## How to get to it (user POV)

- Run `bin/factory worktree integration <repo> <checkout>` and `bin/factory worktree list`.
- Run `bin/factory merge request <id>` and `bin/factory ask --file <question.json> [--item <id>]` from the orchestrator terminal.
- Run `bin/factory wait --limit <seconds>`, `bin/factory inbox`, and `bin/factory inbox --since <seq>`.
- Run `bin/factory pending` as the assistant, as the orchestrator or as a worker.
- Run `bin/factory status --for assistant`, `bin/factory status --for operator`, `bin/factory status`, and `bin/factory status --for assistant --json`.
- Run `bin/factory note <id> --text <text>`, `bin/factory hold --text <reason>`, `bin/factory resume`, `bin/factory answer <n> --text <text>`, and `bin/factory merge done <id> [--repo <repo>]`.

## Driving it with verify-factory.sh

Preconditions:

- Scratch round is launched with `verify-factory.sh launch --worktree <worktree> --scratch <scratch> --with-repo`.
- `verify-factory.sh doctor --scratch <scratch>` exits `0` with `doctor=OK`.
- `verify-factory.sh exec --scratch <scratch> -- bin/factory agents up` has populated `state/terminals.json`.
- Optional second throwaway local git repository inside `<scratch>` (for example with a long repository name) and a long item ID to verify multi-repo tracking and 80-column wrapping.

- **Prepare integration and feature worktrees.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory worktree main <repo> <checkout>`, `verify-factory.sh exec --scratch <scratch> -- bin/factory worktree integration <repo> <checkout>`, `verify-factory.sh exec --scratch <scratch> -- bin/factory worktree add <repo> <checkout> <feature>`, and `verify-factory.sh exec --scratch <scratch> -- bin/factory worktree list`. All exit `0` and list `_main`, `_integration`, and `<feature>`.
- **Open and refresh a merge request.** Register an item with one or two throwaway repos, complete implementation and a clean code review, then run `verify-factory.sh exec --scratch <scratch> --as orchestrator -- bin/factory merge request <id>`. Advance `wt/<repo>/_integration` with a new commit and run `merge request <id>` a second time. Exit code is `0` for both; the first request sequence `#<seq>` and timestamp stay fixed while `recheck <head> against <new-base>` updates to the new integration commit.
- **Open mixed questions and log a note.** Write three JSON question files (`{"audience": "assistant", "blocking": true, "question": "Approve local merge?"}`, `{"audience": "assistant", "blocking": false, "question": "FYI"}`, and `{"audience": "operator", "blocking": true, "question": "Operator decision?"}`) inside `<scratch>` and run `bin/factory ask --item <id> --file <path>` as `orchestrator` for each. As `assistant`, run `bin/factory note <id> --section log --text "Checking merge"`. Exit code is `0` for all four.
- **Read what is open.** Before the first `wait`, record the SHA-256 digests of `board/events.jsonl` and `state/cursors/`, then run `verify-factory.sh exec --scratch <scratch> -- bin/factory pending` and `verify-factory.sh exec --scratch <scratch> --as orchestrator -- bin/factory pending`. Both exit `0`. The assistant reads `wait of assistant: none runs`, and under `== Open for assistant` the merge request of the item and the blocking assistant question. Both digests are unchanged. While the round is held, `pending` prints `the round is held: no move is listed until it resumes`, and on a closed round `the round is closed: no move is listed`.
- **Consume wait and check inbox.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory wait --limit 10`, `verify-factory.sh exec --scratch <scratch> -- bin/factory inbox`, and `verify-factory.sh exec --scratch <scratch> -- bin/factory inbox --since 0`. `wait` returns immediately with the unread events, `inbox` prints `nothing new`, and `inbox --since 0` replays all events concerning the assistant without moving the cursor.
- **Prove read-only assistant view and 80-column contract.** Record sizes, mtimes, and SHA-256 digests of `board/events.jsonl` and `state/cursors/`. Run `verify-factory.sh exec --scratch <scratch> -- bin/factory status --for assistant` twice, plus `bin/factory status`, `bin/factory status --for operator`, and `bin/factory status --for assistant --json`. Under `== Pending for assistant`, every line is at most 80 characters wide, both open merges and only the blocking assistant question appear, default and `--for operator` omit `== Pending for assistant`, `--json` keeps the exact 13-key format 1 schema, and `board/events.jsonl` and `state/cursors/` remain unchanged in bytes and mtimes.
- **Verify hold, resume, completion, cancellation, and close.** Run `bin/factory hold --text "Pause"`, then `bin/factory status --for assistant` (`round paused: no action needed while held`). Run `bin/factory resume`, then `bin/factory status --for assistant` (pre-resume entries show `(<N> min since resume)`). Run `bin/factory answer 1 --text "Approved"`, merge with `git merge --no-ff <head>` into `wt/<repo>/_integration`, and run `bin/factory merge done <id> --repo <repo>` per repository (or reassign the item to prove cancellation), then check `== Pending for assistant` prints `none`. Run `bin/factory close` and `bin/factory status --for assistant` (`round closed: no action needed`).
- **Proof.** Run the sequence in a drive script via `verify-factory.sh session --worktree <worktree> --evidence <evidence> --with-repo --drive <script>`, saving status outputs, byte and mtime diffs, and `log verify` output to `<evidence>`.

## Gotchas

- When asserting that an answered question or completed merge disappeared from `status --for assistant`, inspect only the `== Pending for assistant` section. The `== Last events` section at the bottom still prints `question <n> answered` and `merge done`.
- `merge request` and `merge done` require `wt/<repo>/_integration` created by `bin/factory worktree integration`.
- `merge done` requires a merge commit created with `git merge --no-ff <head>` in `wt/<repo>/_integration`; a fast-forward merge causes `merge done` to exit `1`.
- `wait`, `inbox`, `answer`, and `merge done` act as the assistant when run without `--as`; `merge request` and `ask` require `--as orchestrator`. `status --for assistant` is read-only and works from any role.
- `wait` advances `state/cursors/` when it consumes events; snapshot cursor bytes and mtimes after `wait` and before the two `status --for assistant` reads when proving status read-only invariance.
