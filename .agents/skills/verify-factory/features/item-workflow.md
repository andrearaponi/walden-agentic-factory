# Item workflow

Item workflow lets the orchestrator, implementer, and reviewer create git worktrees, register an item, assign steps, close implementation with a commit, record a review round, and inspect the generated board and metrics.

## Sub-features

- `workflow-worktrees` creates `_main` and feature worktrees from a throwaway local git repository.
- `workflow-item-add` registers a work item in `board/events.jsonl` and generates its board file.
- `workflow-assign` assigns a step to an agent and records the prompt sent to fake Herdr.
- `workflow-done` closes the held implementation step with the worktree commit SHA.
- `workflow-review` records a code review round with `review submit`.
- `workflow-views` shows the item board (`show`), prints round numbers (`metrics`), and checks event log integrity (`log verify`).

## How to get to it (user POV)

- Run `bin/factory worktree main <repo> <checkout>` and `bin/factory worktree add <repo> <checkout> <feature>`.
- Run `bin/factory item add <id> --title <title> --kind <kind> --source <source> --worktree <repo>=wt/<repo>/<name>` from the orchestrator pane.
- Run `bin/factory assign <id> --to <agent> --step <step>` from the orchestrator pane.
- Run `bin/factory done <id> --step <step> --commit <sha>` from the holder's pane.
- Run `bin/factory review submit <id> --file <round.json>` from the reviewer pane.
- Run `bin/factory show <id>`, `bin/factory metrics`, and `bin/factory log verify`.

## Driving it with verify-factory.sh

Preconditions:

- Scratch round is launched with `verify-factory.sh launch --worktree <worktree> --scratch <scratch> --with-repo`.
- `verify-factory.sh doctor --scratch <scratch>` exits `0` with `doctor=OK`.
- `verify-factory.sh exec --scratch <scratch> -- bin/factory agents up` has populated `state/panes.tsv`.

- **Create worktrees.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory worktree main demo <scratch>/checkout-demo` and `verify-factory.sh exec --scratch <scratch> -- bin/factory worktree add demo <scratch>/checkout-demo feat-a`. Both exit `0` and create `wt/demo/_main` and `wt/demo/feat-a`.
- **Add item as orchestrator.** Run `verify-factory.sh exec --scratch <scratch> --as orchestrator -- bin/factory item add A --title "Verify item" --kind maintenance --source "verify" --worktree demo=wt/demo/feat-a`. Exit code is `0` and `board/A-feat-a.md` is created.
- **Assign and complete implementation.** Run `verify-factory.sh exec --scratch <scratch> --as orchestrator -- bin/factory assign A --to <prefix>-implementer --step implementation --text "Implement item A."`, commit a file inside `wt/demo/feat-a`, then run `verify-factory.sh exec --scratch <scratch> --as implementer -- bin/factory done A --step implementation --commit <sha> --text "Implemented item A."`. Both commands exit `0` and fake Herdr logs the assignment prompt in `<scratch>/fake-herdr/prompts.log`.
- **Assign and submit review.** Run `verify-factory.sh exec --scratch <scratch> --as orchestrator -- bin/factory assign A --to <prefix>-reviewer --step review --on code --commit <sha>`, write a JSON review payload `{"round": 1, "on": "code", "commits": {"demo": "<sha>"}, "findings": [], "text": "No findings."}` to `<scratch>/review-round-1.json`, then run `verify-factory.sh exec --scratch <scratch> --as reviewer -- bin/factory review submit A --file <scratch>/review-round-1.json`. Both commands exit `0`.
- **Verify views and log.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory show A`, `verify-factory.sh exec --scratch <scratch> -- bin/factory metrics`, and `verify-factory.sh exec --scratch <scratch> -- bin/factory log verify`. All exit `0`, `show A` includes the implementation commit and review verdict, and `log verify` reports zero problems.
- **Single-command proof.** Run `verify-factory.sh session --worktree <worktree> --evidence <evidence> --feature item-workflow`. Exit code is `0`, cleanup removes `<scratch>`, and `<evidence>` retains outputs, `STATUS.md`, and `fake-herdr-prompts.log`.

## Gotchas

- `item add`, `assign`, `done`, and `review submit` check the caller's role from `HERDR_PANE_ID` and `state/panes.tsv`. Without `--as <role-or-agent>`, `exec` runs as `assistant` and role-gated commands refuse.
- Running inside a real Herdr session sets an ambient `HERDR_PANE_ID`. Always run through `verify-factory.sh exec` so the caller's real pane ID never leaks into the scratch round.
- Do not point `worktree main` or `worktree add` at a real repository checkout; always use `--with-repo` or a throwaway git repository inside `<scratch>`.
