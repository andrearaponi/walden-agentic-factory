# Item workflow

Item workflow lets the orchestrator, implementer, and reviewer create git worktrees, register an item, assign steps, close, block, or pause held work, record a review round or left finding, record delivery merges, and inspect the generated board, round steps, metrics, and event log.

## Sub-features

- `workflow-worktrees` creates `_main`, `_integration`, and feature worktrees from a throwaway local git repository and lists them (`worktree list`).
- `workflow-item-add` registers a work item in `board/events.jsonl` and generates its board file.
- `workflow-assign` assigns an item or round step to an agent and records the prompt sent to fake Core.
- `workflow-done` closes the held implementation step with the worktree commit SHA (and supports `blocked` and `paused` handovers from the holder).
- `workflow-review` records a code review round with `review submit` and leaves out-of-band findings with `finding leave`.
- `workflow-delivery` records a merged delivery branch on the round with `delivery merged`.
- `workflow-views` shows the item board (`show <id>`) or round step (`show --step <integration|test|verify>`), prints round numbers (`metrics`), and verifies event log integrity (`log verify`).

## How to get to it (user POV)

- Run `bin/factory worktree main <repo> <checkout>`, `bin/factory worktree integration <repo> <checkout>`, `bin/factory worktree add <repo> <checkout> <feature>`, and `bin/factory worktree list`.
- Run `bin/factory item add <id> --title <title> --kind <kind> --source <source> --worktree <repo>=wt/<repo>/<name>` from the orchestrator terminal.
- Run `bin/factory assign <id> --to <agent> --step <step>` from the orchestrator terminal.
- Run `bin/factory done <id> --step <step> --commit <sha>`, `bin/factory blocked <id> --reason <reason>`, or `bin/factory paused <id> --text <handover>` from the holder's terminal.
- Run `bin/factory review submit <id> --file <round.json>` from the reviewer pane, or `bin/factory finding leave ...` from the reviewer or orchestrator terminal.
- Run `bin/factory delivery merged <head>` as assistant after integration (see [pending-handoffs.md](./pending-handoffs.md) for `merge request`, `merge done`, `ask`, `answer`, `wait`, `inbox`, `hold`, and `resume`).
- Run `bin/factory show <id>`, `bin/factory show --step <integration|test|verify>`, `bin/factory metrics`, and `bin/factory log verify`.

## Driving it with verify-factory.sh

Preconditions:

- Scratch round is launched with `verify-factory.sh launch --worktree <worktree> --scratch <scratch> --with-repo`.
- `verify-factory.sh doctor --scratch <scratch>` exits `0` with `doctor=OK`.
- `verify-factory.sh exec --scratch <scratch> -- bin/factory agents up` has populated `state/terminals.json`.

- **Create and list worktrees.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory worktree main demo <scratch>/checkout-demo`, `verify-factory.sh exec --scratch <scratch> -- bin/factory worktree integration demo <scratch>/checkout-demo`, `verify-factory.sh exec --scratch <scratch> -- bin/factory worktree add demo <scratch>/checkout-demo feat-a`, and `verify-factory.sh exec --scratch <scratch> -- bin/factory worktree list`. All exit `0`, creating `wt/demo/_main`, `wt/demo/_integration`, and `wt/demo/feat-a`, and `worktree list` prints all three.
- **Add item as orchestrator.** Run `verify-factory.sh exec --scratch <scratch> --as orchestrator -- bin/factory item add A --title "Verify item" --kind maintenance --source "verify" --worktree demo=wt/demo/feat-a`. Exit code is `0` and `board/A-feat-a.md` is created.
- **Assign, pause, block, and complete implementation.** Run `verify-factory.sh exec --scratch <scratch> --as orchestrator -- bin/factory assign A --to <prefix>-implementer --step implementation --text "Implement item A."`. Optionally verify holder handovers with `verify-factory.sh exec --scratch <scratch> --as implementer -- bin/factory paused A --text "Handover"` (reassigning `A` to resume) and `verify-factory.sh exec --scratch <scratch> --as implementer -- bin/factory blocked A --reason "Needs input"` (reassigning `A` again). Commit a file inside `wt/demo/feat-a`, then run `verify-factory.sh exec --scratch <scratch> --as implementer -- bin/factory done A --step implementation --commit <sha> --text "Implemented item A."`. All commands exit `0` and the fake logs one `terminal.send` for the initial assignment in `<scratch>/fake-core/calls.jsonl`. Check the recipient address against `state/terminals.json` before issuing any other command.
- **Assign and submit review (with optional left finding).** Run `verify-factory.sh exec --scratch <scratch> --as orchestrator -- bin/factory assign A --to <prefix>-reviewer --step review --on code --commit <sha>`, write a JSON review payload `{"round": 1, "on": "code", "commits": {"demo": "<sha>"}, "findings": [], "text": "No findings."}` to `<scratch>/review-round-1.json`, then run `verify-factory.sh exec --scratch <scratch> --as reviewer -- bin/factory review submit A --file <scratch>/review-round-1.json`. To prove `finding leave`, include a minor finding (for example `{"severity": "minor", "owner": "<prefix>-implementer", "place": "note.txt:1", "title": "Note style"}`) in the review round and run `verify-factory.sh exec --scratch <scratch> --as reviewer -- bin/factory finding leave A 1.1 --reason "Accepted for this check"`. All commands exit `0`.
- **Record delivery merge and inspect views and round steps.** After `merge request A`, `git merge --no-ff <sha>` into `wt/demo/_integration`, and `bin/factory merge done A --repo demo`, run `verify-factory.sh exec --scratch <scratch> -- bin/factory delivery merged <merge-head>` (prints `delivered: A`). Assign the round step `test` (`bin/factory assign --to <prefix>-reviewer --step test --text "Check"` as `orchestrator`) and run `verify-factory.sh exec --scratch <scratch> -- bin/factory show --step test`, `bin/factory show A`, `bin/factory metrics`, and `bin/factory log verify`. All exit `0`, `show A` includes the implementation commit and review verdict, `show --step test` prints the round-step board, and `log verify` prints `log: <N> events, last seq <M>` (for example `log: 6 events, last seq 6`).
- **Single-command proof.** Run `verify-factory.sh session --worktree <worktree> --evidence <evidence> --feature item-workflow`. Exit code is `0`, cleanup removes `<scratch>`, and `<evidence>` retains outputs, `STATUS.md`, and `fake-core-calls.jsonl`.

## Gotchas

- Role-gated commands check the caller's role from the current Core launch, `state/terminals.json`, and `team.tsv`: `item add`, `assign`, `ask`, `drop`, and `merge request` require the orchestrator; `done`, `blocked`, and `paused` require the step holder; `review submit` requires the holding reviewer; `finding leave` requires a reviewer or orchestrator; `hold` and `resume` require the assistant or orchestrator; `approve` requires the assistant or the holding spec writer; and `answer`, `decide`, `merge done`, `delivery merged`, and `serve` (including `serve --detach` and `serve --stop`) require the assistant. Use the assistant for `agents up`, `agents add` and `agents remove`. Only the assistant and orchestrator may use `agents send` and `agents read`. Without `--as <role-or-agent>`, `exec` runs as `assistant` and worker-gated commands refuse.
- Always use `verify-factory.sh exec` to isolate the Core endpoint and supply only a verified scratch identity.
- Do not point `worktree main`, `worktree integration`, or `worktree add` at a real repository checkout; always use `--with-repo` or a throwaway git repository inside `<scratch>`.
