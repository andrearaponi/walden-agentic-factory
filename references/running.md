# Running the round

Contents:
1. Your part
2. Status reports
3. The operator's questions
4. Scaling the team
5. Stalls
6. Changes of plan
7. Care of the machine
8. Signals
9. Several factories on one machine
10. Stopping and resuming
11. Telemetry
12. Local reports
13. Workers in a window, and the way back to work

## 1. Your part

After `bin/factory agents up`, check `bin/factory agents list` and run `bin/factory agents send orchestrator --text 'Read PLAN.md and start.'` once. You are not the orchestrator: you do not hand out items and you do not review them.

The state of the round is a log of events, `board/events.jsonl`. Only `bin/factory` writes it, and `board/STATUS.md`, the item boards and the signals of `RETRO.md` are views that each command writes again: never edit them. `bin/factory help assistant` lists your commands, and `bin/factory show <item>` prints a board. Use a plain shell or a verified ordinary Core terminal as the assistant. A registered worker must match the current launch and an enabled team row. An incomplete or foreign worker identity grants no assistant rights. A refused command changes nothing, and says what is wrong.

Use the round's binary for messages and inspection. It checks the selected Core and the current registration in `state/terminals.json`. A name or an address alone is not proof of ownership. Run `bin/factory agents list` before acting. For `?`, first read what `bin/factory agents list` says of the worker: a state such as `kept` or `replaced` comes with its cause (section 13). Only a `?` in that list is about Core: check Core availability, not the worker, and for a whole team also an old terminal that came back. To watch a verified worker, a person asks with `bin/factory agents commands <name>`: the factory prepares the full `hc attach --observe` command in a private file and prints its path. Pass on the path, not the content. Only the operator decides whether to type in a worker's terminal and dismiss a dialog. To type, the operator asks for the same watch file and runs its command without `--observe`; an agent never does. Never send keys to approve or dismiss anything.

The orchestrator uses `bin/factory assign` once per hand-off, with item-specific pointers in `--text` or `--file`. Do not repeat the role or PLAN.md. The command records the event and sends one prompt unless a wait will deliver it. Send no second work prompt, except the one prompt after a worker's return, for a prompt that was not sent or a closing command that was refused (section 13). Read the current item board once with `bin/factory show <item>`. The command renders from the log even if the board file is stale. Reuse it until the item changes or a handover needs a fresh read. Keep the pre-hand-off `agents list` check, but do not repeat it just to rediscover a name. The binary still verifies ownership on each action.

When a prompt is unconfirmed, check the board and have the recipient check its inbox. The text may already have arrived. Do not resend automatically. Use `bin/factory agents send <name> --text "<instruction>"` for a direct instruction, not to change the board.

You act when:

- the operator asks something: report the status;
- the operator answers something: record it with `bin/factory answer`;
- the status shows something under Attention: a stall, a blocked agent, a full disk;
- a step needs the operator's OK, and only you may take it: a push, a pull request, anything on the operator's own environment;
- the plan gives you the phase approvals, and the orchestrator asks for one;
- the orchestrator asks for a merge.

**Wait for it with `bin/factory wait`,** in the background when your CLI calls you again as a command ends. It returns for a question, a merge request, an agent that has been free for 45 minutes with its step open, a kept orchestrator, an orchestrator that is free with no wait running, and a blocking question that has been open for 30 minutes (`--stall`, `--question-age`). `bin/factory inbox` prints what is new without waiting. `bin/factory pending` says whether a wait of yours runs, and what is still open for you.

**Does your CLI call you back?** Find out once. Run `bin/factory wait --limit 5` in the background, end your turn and write nothing. If the chat goes on by itself, read what that wait printed. If it does not, tell the operator, wait inside your turn with a short limit, and run `bin/factory pending` at the start of each turn. Waking was seen on Claude Code 2.1.357 on 2026-12-23: an ordinary `bin/factory wait --limit 3600` of an orchestrator read three events, printed the one that was for it and ended with exit 0, and the chat went on without a message from anyone. For pi, and for any other CLI, waking was not verified. A chat that was called back has no new wait yet. Read what the ended wait printed, act, start the next wait, and only then end your turn.

Look at `bin/factory status` every time before you answer the operator. Most stalls of the first rounds were found this way: someone looked.

To see what is open and only you can do, run `bin/factory status --for assistant` (`--for operator` lists the operator's), or read `audience` of each question in `bin/factory status --json` for questions alone. Run `bin/factory status --for assistant` after every `bin/factory wait` return or timeout. Its `== Pending for assistant` plain-text section lists open local merge requests (first request sequence and time, waiting age, and latest head and base commits to recheck) and unanswered blocking assistant questions. It shows time since resume after a hold and suppresses action lines while the round is held or closed. The default output and `--for operator` do not have that section, and `--json` format 1 has neither it nor Health. Do not match the wording of a question: in one round a pattern on the text missed two of the three shapes the orchestrator used, and a merge waited 1 h 47 min. Run `bin/factory pending` at the same moments, after every return and every timeout of your wait. It lists the moves that are still open for you, what was settled before you saw it, the hand-offs with no confirmed arrival, and whether your wait and that of the orchestrator run. A review of the integration and a result of `test` do not end your wait, so the limit of that wait is how long such a move can stay unseen.

**Health.** `bin/factory status` and the page of `bin/factory view` have a section Health, read from the event log alone: who has the next move and for how long, what each item last produced, how many fixes it had after round 0 and after a code review, what its last review and that of the integration left open, and the round step closed last. Whether an agent works changes nothing there. A wait is a fact and not a fault: the orchestrator can hold a step back for an item that depends on another one, and the log does not say why. A closed step is a result and not always a success: its closing line says which. The time next to an open step counts from its assignment, and that of a wait from the event that made it due. `before last fixes` means that no review has followed the last fixes, so the findings can be corrected already. `reclosed` means that the integration was closed again after that review and not reviewed again. When very large counts leave no room for their words, they stand in rows such as `3/0/12`, with all their digits, and a key above says what each place counts. Nobody is named for a finding, because the log does not say who has its correction now. Items merged after a delivery are counted as `integrated since`, and no second delivery is shown as due. When a line of the log is damaged, Health says that it is unknown until the log is repaired.

Health and `bin/factory pending` can differ on the same log: Health says what holds the round and who can release it, and `pending` says what its caller still has to do. So `pending` also lists a question that does not block, the result of a diagnostic and a review that ends after a merge, and it gives a blocking question to the operator to you, because you bring it and record the answer.

**Progress.** The page of `bin/factory view` begins each factory with a part Progress, taken from one reading of the round: how many items are integrated, delivered and left, where the steps of the round stand, who has a blocking question to answer, who works, which background commands hold a resource, what is known to hold up the end, and each open step with how long it has taken and, when enough earlier ones of its kind took longer, a range for the time it has left. None of it needs telemetry. An estimate is no promise. The range of a step says only what the earlier ones took, and the estimate for the whole project is yours: the page computes none. An item whose next step is not given may be held back for another one, and the page cannot tell.

Give the estimate as a note of the round, in one of these three forms, a time or a range with the time until which it holds, or none:

```sh
bin/factory note --text "project estimate: 2026-12-26T18:00+01:00, valid until 2026-12-25T12:00+01:00"
bin/factory note --text "project estimate: 2026-12-26T18:00+01:00 to 2026-12-27T12:00+01:00, valid until 2026-12-25T12:00+01:00"
bin/factory note --text "project estimate: none"
```

The note names no item: in a note on an item the line is no estimate. Only its first line counts, and the rest of the note stays off the page. Write one during an ordinary status update, and again when it no longer holds, for example after a pause. Without one the page says that the total cannot be estimated.

**An approval reads what round 0 left.** The order of a phase that the reviewer reads is: the phase in review, the reviewer's round 0, the correction of its findings, then the approval. Approve with `bin/factory approve <item> <phase>`, `--by operator` when the decision is theirs, and never with a bare `walden review approve`. The command approves requirements that have no round 0: it does not know whether a reading was due. Requirements with a risk of the plan's "Risks", or in doubt, are read first, and the others are not. The orchestrator asks you for the approval when neither it nor the writer found a risk or had a doubt, or after a round 0 that found no blocker and no major. The command approves a design or a task plan only after a round 0 that found no blocker and no major, and only the text that round 0 read, in every worktree of the item. It records the approval, answers the question that asked for it and tells the orchestrator. Commit nothing: the spec agent commits the approval.

- When the command refuses, tell the orchestrator what it printed. The phase goes to the reviewer first.
- Read the phase to check that the findings of round 0 are closed. Do not read it in place of round 0. In one round you approved three times before round 0, and round 0 then found 1 blocker and 9 majors in those texts. Your reading had found one problem, in part.
- Round 0 runs the proofs, builds what the design describes, and reads the code of a library. That is how it found those problems: a reading of the text had not shown them.

**A merge request is yours.** `bin/factory merge request` names the item, its commit and the integration head it was tried against. Merge as [integration-and-delivery.md](integration-and-delivery.md), section 2, says, then record it with `bin/factory merge done <item>`.

**The integration worktree only receives merges.** A specification or a fix that has to change after integration starts goes to an item: an existing one, or a new one branched from the integration head ([integration-and-delivery.md](integration-and-delivery.md), section 2). `bin/factory approve` refuses to approve a specification in the integration worktree. The documentation of the delivery, the fixes of its text and the final evidence go on the release branch, which has a worktree of its own (section 6 of the same file). In one round a revision was first written in the integration worktree: it moved to a new item, and one round of questions was lost.

## 2. Status reports

Lead with the count and with what you need from the operator. Then the items by state, in a table. Then the questions.

```
9 of 14 items ready. One blocking question (44), below.

| State | Items |
| --- | --- |
| Ready | A, B, C, D, E, F, G, H, I |
| In implementation | J with implementer, K with implementer2 |
| Specification ready, waiting for an implementer | L, M |
| Waiting on you | N: question 44 |

Estimate: about three hours, from the time the last items of that size took.
```

- Do not relay the log. Say what changed since the last report.
- Give an estimate with its basis: the items left, and how long items of that size took so far.
- Say what could stretch it: a question, the queue of an exclusive resource, the disk.
- When the factory waits only on the operator, say so plainly, with the time since when.
- Use plain words: "the tests pass". Leave out hashes, paths and commands, unless the operator needs one to act.
- Read a long report once against `skills/unslop/SKILL.md` before you send it: one name per thing, the number in place of the adverb, no sentence that could stand in another round's report.

## 3. The operator's questions

The operator answers fast when the question is cheap to answer.

- **Bring only what the operator alone can decide.** What you or the factory can still verify or do is not a question. A choice that can be undone inside the worktrees is taken by default when the plan says so, and listed at the end.
- **Ask in your message, not in a dialog, while items are still in flight.** A blocking input dialog holds you until the person answers, and nothing can wake you meanwhile, even when `bin/factory wait` returns. While any item is not integrated, ask in your message, let `bin/factory ask` alert the operator once for a blocking operator question, and keep `bin/factory wait` running. Keep dialogs for delivery approvals, when no merge request can arrive. In one round, a dialog for two non-blocking questions held the assistant for 3 h 52 min while three merge requests waited.
- **Read the whole question** in `board/STATUS.md` before you bring it to the operator. The line the status script prints is cut.
- **Verify what you can** before you ask. Does anything else read this endpoint? Search the consumers. Is this version what it claims? Look at how it was published. Which component raised this error? Read its log. Say what you found, and how far you proved it: said, pointed at the line, shown unreachable, ran it, reproduced it. `skills/blast-radius/SKILL.md` has that scale, and says how to look where a search stops. A recommendation with evidence gets a one-word answer.
- **Present each question the same way:** what is asked and why now, the options with their effects, the one you recommend and why, its risk even when it is small, and who waits behind it. Your message alone must be enough to decide: never point to STATUS.md in place of the question.
- **Offer a one-line reply** for several questions at once, such as "35 A, 36 a, 39 b".
- **Say how you read an ambiguous answer** before you record it. The state of a choice is the exception: ask it again, and never read it into a yes.
- **Record each answer** with `bin/factory answer <n> --text "<the answer, with any condition the operator added>" --by operator`, and `--changed` when it is not the recommended option. The command ends the orchestrator's wait or prompts it: you send no prompt of your own. A decision that no question asked for: `bin/factory decide --text "<…>" --by operator`.
- **A decision can come back.** When a critical reading shows that the chosen option has wider effects than the question described, ask again with the effects spelled out.
- **Before the operator leaves, ask for a default on each decision the night can raise.** Read what the items in flight can still find before morning, such as a parity check, a premise check, a comparison with released behaviour, or a design that is not yet approved. For each result that would need a reserved decision, ask the operator for a default, with your recommendation, in the message that closes the evening. Record each default with `bin/factory decide --text "<…>" --by operator`. When that question arrives overnight, answer it at once with `bin/factory answer <n> --text "<the default>" --by operator`, and list the defaults used in the morning report. In one round, the assistant named a parity check as the likeliest overnight question without asking for a default, and the question held three items for 7 h 10 min.
- **Before delivery,** summarise the non-blocking questions in three groups: decisions taken by default that the operator should confirm, follow-ups proposed, and information only.

## 4. Scaling the team

Add an implementer when three or more items have an approved specification and nobody to implement them, or when the orchestrator asks. The operator decides: it is a cost.

```bash
bin/factory agents add implementer3 --like implementer  # names with or without the factory's prefix
bin/factory agents list                                 # the full names
bin/factory agents send orchestrator --text "<prefix>-implementer3 is running, same role as <prefix>-implementer. <how to split the queue>"
```

Before `add` starts an agent, preview its row with `bin/factory agents add <name> --like <row> --dry-run`, settle each entry that it reports, and run `bin/factory agents skill <path>...` on every file that it gets ([agent-clis.md](agent-clis.md), section 5).

Tell the orchestrator how to split the queue:
- the item on the critical path goes to the new implementer at once;
- an item stays with its implementer until it is ready;
- different repositories for implementers that work at the same time, when the queue allows;
- on its first item, the new agent is told to read the rules of the plan.

When two items change the same files of one repository, base the second on the branch of the first, and record it on both boards with `bin/factory note`. Checks of the second item that compare with the base branch must compare with the first item's branch instead.

Remove an agent when its queue is empty: `bin/factory agents remove implementer3`. The command refuses while the agent is working.

The tester joins at integration: `bin/factory agents add tester`, then have the orchestrator assign it the step `test`. The tester's closing events go to the orchestrator, not to your wait: read `bin/factory show --step test` and `board/outcome.md` when it ends its turn.

Add a second spec writer when two implementers are free and features still wait for their specification: `bin/factory agents add spec2 --like spec`, then tell the orchestrator which features go to which. In a round of six features one spec writer was the queue for two hours. No round has run with two yet, and the reviewer has not needed a second instance.

What limits the size:
- the machine: every implementer runs suites and builds;
- the exclusive resources, which serve one command at a time;
- the orchestrator: more agents mean more dispatching, and a busier orchestrator misses more.

## 5. Stalls

| What you see | What it means | What you do |
| --- | --- | --- |
| `round closed:` | Unfinished work, blocking questions or a recorded hold remain in the history | No action needed. |
| Open round: nobody works, items are open, nothing waits on the operator | The orchestrator may have ended its turn with no wait running | Check `bin/factory agents read orchestrator`. If needed, use `bin/factory agents send orchestrator --text "Check the board and start your wait again."` |
| An agent is `blocked` or in `error` | A dialog or failure may need attention | `bin/factory agents read <name>`, then bring it to the operator |
| An agent on Claude Code is `blocked` on an approval, or on a dialog of Claude Code itself | A command that Claude Code could not check, usually a script given to `sh -c` with an `rm` in it, or a default that the row of `team.tsv` did not settle | Read the terminal, and never answer it. An approval declines by itself after two minutes, and the agent goes on with a script file: it is a signal, not a question for the operator. A dialog that stays is the operator's. [agent-clis.md](agent-clis.md), section 3 |
| Every agent on Claude Code stops at once, and the terminals show a usage limit | The account reached its limit of the session, or of the week | At the limit of a session the workers resume by themselves at the reset. The orchestrator may not: when its turn ended at the limit, prompt it after the reset to resume from the boards. The week is another matter: [agent-clis.md](agent-clis.md), "Usage limits" |
| A board says BLOCKED and nothing followed | The orchestrator did not act on it | Tell the orchestrator the item and the line |
| Your wait says that an agent is free and holds a step | It ended its turn without the command that closes the step | Read its terminal, then tell the orchestrator |
| A command of `bin/factory` is refused, and says that the log has a line that is not an event | Something other than the command wrote `board/events.jsonl` | `bin/factory log verify` names the line and what to do. Nobody edits the log by hand without the operator's OK |
| A command warns that an event is in the log and files could not be written | A view is behind the log | Do not run the command again: the event is there. Fix what the warning names; the next command writes the views |
| An agent works for very long and its board does not move | A long suite, or a loop | Read its terminal before you interrupt: long runs are normal |
| Everything waits on a question | The operator is the queue | Say it plainly, with the time since when, and check which questions are still open. Do not repeat the automatic alert |
| `bin/factory status` says that a worktree is at a commit that the last review did not see | Commits were made after the verdict: the pass of minor fixes, or a fix after integration | Tell the orchestrator to hand the reviewer the delta. The item is ready again when a `review` or `delta` line names the new commit |
| `bin/factory status` says that the last rounds of an item each found a blocker or a major | The corrections may rest on something that nobody tested, or the findings may have nothing in common | Tell the orchestrator to get from the reviewer, before the next correction, why the findings have nothing in common or what the corrections assumed |
| `bin/factory status` says that open findings of an item go back to an earlier one | A defect came back: its correction left it, it returned, or a correction made it | Check that no correction of its chain is handed out before its diagnosis is on the board, as PLAN.md, "When a defect comes back", says |
| A question says that nobody may diagnose a chain of findings, or that nobody has more to say than an explanation that failed | No reviewer and no implementer can say why the defect comes back | Answer how the item goes on: another approach within the approved text and the plan, or a question to the operator, the only one that can offer to move the disputed part to an item of its own. Your answer takes the place of the missing diagnosis |
| `bin/factory status` says that a worktree has a commit that no line of the item's board follows | A worker committed and ended without the command that closes its step, or ran it before the commit. No event tells the orchestrator | Read the terminal of the item's holder, then tell the orchestrator what was committed, and to hand the next step out |
| `bin/factory status` shows a resource as dirty, or an agent stopped on exit 76 | A holder of that resource stopped before its post hook finished: the shared state may not have been put back | Look at what the resource protects. With the operator's OK when it is theirs: `bin/factory lock <resource> --recover`, or put the state back by hand and then `--clear`. Then tell the orchestrator |
| `bin/factory lock` waits, or exits 75, with `is held by process group <g> of a holder that is gone` | A call was killed (`SIGKILL`) while its command ran under `--run-timeout`, and processes of that command still run: they keep the lock, and have no time limit | `pgrep -l -g <g>` shows them. With the operator's OK, when the command is theirs: `kill -- -<g>` ends them. The next call then frees the lock, or marks the resource dirty when a post hook was owed (the row above) |
| `bin/factory lock` waits, or exits 75, with `<resource> is free; … the first is <pid> <factory folder> (<file>)`, and the line stays for longer than the `--poll` of the first call (30 s by default) | The first call in the queue does not take its turn. A call that was killed leaves its turn behind, and the turn stays when the system has given its process id to another process | `ps -o args= -p <pid>` shows what runs under that id. If it is not `factory lock <resource>`, remove `<file>`, and `.<resource>.queue.<pid>` in the folder above the one of `<file>`. The calls that wait go on at their next try |
| `bin/factory approve` refuses an approval | The reviewer has not read that text: there is no round 0, the last one found a blocker or a major, or a sentence changed after it | Do not approve by hand. Tell the orchestrator to hand the phase to the reviewer, at the commit that the refusal names |
| `bin/factory status` says that a worktree moved while a command holds a lock there | Somebody merged or committed in a worktree while a suite ran in it. In one round a merge moved an integration worktree a minute after the end-to-end suite had started there | What that run reports is about a tree that changed under it: have it run again when it ends. Merge into an integration worktree only when the status shows no holder in it |
| `bin/factory status` says that a lock has been held for many minutes | A test or build holding the exclusive resource may have hung, blocking every other waiter | Read the holder's terminal and inspect the child PID; send `SIGTERM` only to the hung child so `bin/factory lock`'s post hook still runs without dirtying the lock (or pass `--run-timeout` on future calls) |
| The orchestrator's context was compacted | Nothing, usually: its state is in the board | Check on the next report that it resumed |

## 6. Changes of plan

A rule that gets in the way is changed by the operator, not worked around. The first rounds changed six things on the way: reproductions moved to the reviewer, a second and a third implementer, an integration phase before the pull requests, the manual test given to an agent, one pull request per repository. Each was a decision.

For every change: update `PLAN.md` with its date, record the decision with `bin/factory decide --by operator`, log it with `bin/factory signal`, and tell the orchestrator.

A new item during the round follows the same cycle. Before its first step is assigned, and when a row of the Queue changes, show the operator what the plan leaves out or changes of what was asked, as at the interview ([interview.md](interview.md), section 5). Decide with the operator whether it joins this delivery or the next. An item that fails its test with real services is held back: delivering it would add a change that does not do what it says.

**The choices of an item that joins.** Do the discovery of [interview.md](interview.md), section 2, for it too. List the technologies in use that it touches, each with the file that shows it; each candidate with the words of the source and their place, upgrades included; each need with its evidence; and as unknown what a source or a manifest that cannot be read would have shown, never as "no candidates". Look for their skills in the same places. Your message about the item has one line for each technology in use, candidate and need: the item, what shows it, and the result of its search: the skill found, none found, or not searched and why. A procedure or a principle of `skills/` that serves an entry stands there as a fact. The message asks about each unknown source: can the operator open it, or say what it proposes? Before the first step of the item is assigned, write its rows in "Queue" and in "Choices" of the plan, with its needs, their evidence and the sources still unknown, and tell the orchestrator to point at those rows, because an agent that kept its context does not read the plan again.

**A choice during the round.** A candidate that nobody has answered goes to the orchestrator, the only one that records a question. You record the operator's answer with `bin/factory answer`, and a decision that no question asked for with `bin/factory decide`: the state, the operator's words, the items, and for a skill the agents and how each gets it. Run `bin/factory agents skill <path>...` on the file of a skill before you record how an agent gets it ([agent-clis.md](agent-clis.md), section 5).

## 7. Care of the machine

The agents share one machine with each other and with the operator.

- **Disk.** Builds leave artifacts behind. A full disk fails the builds and can stop the operator's own services. `bin/factory status` warns when the disk of the factory folder is low. A container engine that keeps its own disk needs its own check: write the command in the plan.
- **Cleaning.** Only what the plan allows, and only while no build runs: hold the lock of the resource. Remove unnamed leftovers older than a few hours. Never remove what the operator's environment uses, nor what a rollback needs.
- **Leftovers of tests.** Suites that start containers or create volumes leave them behind when they are killed. Remove only those older than the oldest test still running.
- **Tools.** A proof that installs a tool at its latest version changes the machine for everyone. Pin the version, and install inside the factory's `tools/`. Mind the order of `PATH`: an old binary earlier in the path shadows the right one.
- **Dependencies of a worktree.** Install them, or copy them from a checkout whose lockfile is identical. A symbolic link to another checkout's dependencies breaks some build tools.
- **Git.** No `git stash`. No plain copy of a worktree. No branch name that already exists on the remote.
- **Load.** Several heavy suites at once make timing-sensitive tests fail. Run a failed test once more alone before you believe it.
- **The account.** Agents on a subscription spend a usage limit that the operator's own sessions spend too, and you with them. Read it at every integration, and keep `state/usage.log`: [agent-clis.md](agent-clis.md), "Usage limits".

## 8. Signals

A signal is a fact about the process, recorded when it happens: `bin/factory signal "<fact>" --source "<source>"` writes `- YYYY-MM-DD HH:MM · who · fact · source` under Signals in `RETRO.md`.

Worth a line:
- an agent that waited, for whom, and how long;
- a proof that could not run, or that could not fail;
- a question that waited, and what waited with it;
- a near miss, and what caught it;
- a change of plan, with its reason;
- an item that went back to its specification, and why;
- something that went better than expected.

The orchestrator logs what happens in the pipeline. You log what only you see: how long the operator's answers took, the stalls you found, your own mistakes.

Write facts. "The reviewer found two major problems before any code" is a signal. "The review works well" is a judgment, and belongs to the end of the round.

## 9. Several factories on one machine

An operator can run more than one factory at a time, on the same Core. Each factory is separate in what it owns, and shares what the machine has once.

Its own:
- its folder, with its plan, its board and its worktrees;
- the launch register and the team prefix. Only a match with this round and the registered launch lets the factory control a terminal.
- its assistant: you answer for one factory. Run the scripts of the factory you are asked about, from its folder.

Shared:
- **the exclusive resources.** Their locks are machine-wide. The calls that wait for a lock get it first come, first served, whichever factory they come from. A call that asks again after a release goes behind the calls already waiting, and a waiting call that has ended loses its turn. A factory from before the queue protocol does not join the queue and can take the lock before the calls that wait. `bin/factory status` shows who holds each one, this factory or another, and which one a dead holder left dirty: a dirty resource stops every factory that uses it;
- **the capacity.** Suites and builds of every factory run on the same cores and the same disk;
- **the repositories,** when two factories work on the same ones. `bin/factory worktree` refuses a branch name already in use; items that change the same files will meet at delivery;
- **The operator.** `bin/factory ask` logs a blocking operator question and sends one local alert with its number and the round name. Do not call `bin/factory notify` again for that question. A later age alert from `bin/factory serve` is a separate reminder. Alerts go to `state/notifications.log` first. Delivery tries `osascript`, then `notify-send`, then the bell. `FACTORY_NOTIFY_SILENT=1` suppresses delivery, not the log.

Before starting a second factory, tell the operator what the first one is using.

## 10. Stopping and resuming

A factory stops for the night, for a restart, when the budget of the plan is reached, or because a provider or a quota stopped every agent at once, you included. Nothing is lost when the boards are current: an agent that starts again remembers nothing, and the board is its memory.

**A planned stop.**
1. Run `bin/factory agents send orchestrator --text "Hold: finish the current step or pause it."` The orchestrator stops assignments and passes the hold to its workers. If the tester is working for you, use `bin/factory agents send tester --text "Hold: finish the current step or pause it."` A hold can reach a working agent, but never force it through a block.
2. Each worker finishes the step in hand or backs out of it, commits unfinished work as `wip: <item> <what is half done>`, and pauses with `bin/factory paused`, whose handover fills the Handover section of the item's board and writes `PAUSED <item> <phase>`.
3. The orchestrator runs `bin/factory hold --text "<why>"`, which logs `factory paused`, and ends its turn. From then on `bin/factory status` says that the factory is paused, in place of its warning about an orchestrator that stopped.
4. Only then use `bin/factory agents remove <name>` for each worker you want to stop. The row becomes disabled. Keep Core running. Never use `--force` to bypass an uncertain identity.

**An unplanned stop.** Nothing was written on the way down. What is true is on disk: the boards, `walden task status <feature>`, `git status` and `git log` in each worktree, and the locks. A usage limit of the session is the mildest case: the workers go on by themselves at the reset, and the orchestrator, whose turn ended, needs the Resume prompt below. Before you prompt anyone:
- run `bin/factory status`: a resource that was left dirty comes first (section 5);
- make sure that no command of an agent that is gone still writes in a worktree.

**Coming back to a round.** After a lost session or a restart, your own or everyone's, follow this order before you act on anything old. Start the agents that are not running as "Resuming", step 1, says.
1. Look at the agents and the watcher first: `bin/factory agents list` and `bin/factory status`.
2. Run `bin/factory pending`. It says whether a wait of yours runs, and whether one of the orchestrator runs, on a held round too.
3. Deal with the old wait. End one that this session did not start, or that you are not sure of, with the `kill` that this reading printed, and run `bin/factory pending` again before anything else. Left running, that wait prints the next event to nobody. Never use a process ID from an earlier output, from a file or of another actor. When the state of your wait is unknown, read again every 15 seconds for a minute. When it stays unknown, end no process, start no wait and tell the operator, with the line that `pending` printed. Then run `bin/factory pending` at the start of each turn.
4. When the round is not held, read the open moves of `bin/factory pending`, with `bin/factory status` and the Decisions of `board/STATUS.md` for what they leave out, and only then send the Resume prompt below.
5. When a held round is to go on, send the Resume prompt first. Then use a short wait, `bin/factory wait --limit 60`, and `bin/factory pending`, again until it no longer says that the round is held, and only then read the open moves with the same two, `bin/factory status` and the Decisions. A resume does not end a wait, so end a longer one of your own before the first short one, with the same `kill`. With a wait that stays unknown, use `bin/factory pending` alone.
6. Start one new wait at the end, unless your own still runs. You have one wait at a time.

An old event in your inbox is news and not an order. A move that waits for a person's answer stays with that person. A prompt without confirmation is not sent again. When the round stays held after the Resume prompt, look at the orchestrator with `bin/factory agents read orchestrator`, and do not send the prompt again. The orchestrator has an order of its own, "Coming back" in its role.

**Resuming.**
1. Run `bin/factory agents list` on the same Core. Keep the workers that are running. Use `bin/factory agents add <name>` for each confirmed loss or disabled row that you need again. When the entire enabled team has stopped, preview it with `bin/factory agents up --dry-run`, settle the skills as [agent-clis.md](agent-clis.md), section 5, says, and use `bin/factory agents up` after the operator's OK. This starts or reuses one watcher. If it stopped, use `bin/factory serve --detach`.
2. Run `bin/factory agents send orchestrator --text "Resume: read PLAN.md and board/STATUS.md, then hand every open item back as your role says."` Handing back means checking assignments, not assigning every open step again. Check `status --json`: only `paused_since` non-null with outstanding `round.hold` calls for `resume` and interrupted-work handover. On an open unheld round do not resume; never restart a closed round. A Resume prompt or worker PAUSED is not a round hold. Check boards, Handover, last assignment and closing line against roster for each item and active round step. Respect BLOCKED until resolved; resume authorized PAUSED work from handover. Preserve every registered working holder's active assignment, including implementers after usage limits; no reset or prompt. Investigate uncertain status or delivery through board and inbox. Recover only confirmed loss or a confirmed free interrupted holder with no closing line or pending delivery; check surviving writers and refresh board before assigning once. Record board, Walden and Git progress on loss.
3. On your next report, check working holders for outstanding product work, but verify the matching result instead for a completed standalone diagnostic: it needs no holder and no redispatch. Collect results before waiting and after wake; match item, assignment, holder and full revision, including earlier completions. Report each distinct outcome and hash once; missing or mismatched evidence stays outstanding. Only plan authorization AND matching `diagnostic-only` scope AND a verified result permit reporting once and ending dispatch, not readiness, integration or delivery. Ordinary reproduce-first product items go to specification. Idle warnings alone never reopen diagnostics. Check that no `wip:` commit is left under DONE. At report check existing disposition, otherwise ask once per result: keep or drop, nonblocking, default keep. Drop needs an authorizing decision or answered question; silence never permits it. While an open diagnostic remains, close retains its own worktree and underscore worktrees, including `_main` and `_integration`.

**A failed start.** A worker must report `idle` or `done` through OSC 7501 within 180 seconds. A block, an error or an exit can stop startup sooner. Check `bin/factory agents list` and use `bin/factory agents read <name>` for a bound worker. An incomplete launch has no permission to work. After the operator resolves any dialog, remove the verified launch with `bin/factory agents remove <name>`. Then use `bin/factory agents add <name>` if the row exists, or repeat the original `--like` command for an unpublished clone. Keep an unresolved reservation if no unique terminal matches. Do not delete the register, guess from a name, or start a duplicate.

**A failed watch.** Check `state/serve.log`. A failed stream does not reconnect for the same launch. Board events, question and merge alerts, and exports continue. Fix the cause, then use `bin/factory serve --stop` and `bin/factory serve --detach` with the same flags. A missing status never proves that a worker stopped. `bin/factory close --remove-merged` keeps worktrees if any launch is live or uncertain. Finish older TUI rounds with their original binary.

**An item that changes hands.** The agent that leaves it fills the Handover first. When that agent is gone, the orchestrator records there what the board, `walden task status` and `git log` show. The agent that takes the item starts from the Handover, and does not redo what it records as verified.

## 11. Telemetry

A factory can send what a round does to an OpenTelemetry collector: traces of each item, logs of what the operator and the boards say, and metrics of the factory. `bin/factory telemetry` speaks OTLP over HTTP with JSON using only the Go standard library, works with any collector that speaks OTLP, and needs no external package. It is off until the operator says yes. Sending to a collector that is not on this machine, and choosing `full` capture, are decisions of the operator (rule 8 of [SKILL.md](../SKILL.md)).

**The telemetry answer.** The choice is recorded in the plan's Telemetry line and in `factory.env`, and a start stores the choice it ran with in `state/telemetry-choice/`. The service, the commands of the workers, `telemetry export`, `telemetry daemon` and `close` take it. The plan's Telemetry line must have its yes, in the one form that the factory recognises: `- **Telemetry:** on, <collector>, <capture mode>`. Any other text means off. The line counts only under `## Goal`, whose heading is not translated. The collector and `full` capture need their lines in `factory.env`, whatever the destination. A collector on this machine needs the same yes. The untouched line of the plan template, and lines taken from another round, are not an answer. A yes is for one round: `init` writes none in a new round, whatever template or product it comes from. To change it during a round, stop the workers and the service, then edit the plan's line and the lines of `factory.env`, then start again. An export turned on late also sends the earlier history of the round.

**Commands typed by hand, and `close`.** `bin/factory telemetry export`, also with `--final`, and `bin/factory telemetry daemon` typed by hand need the same yes and lines. They never send more than the choice under which the round runs. `close` runs its final export exactly when that command would be allowed, and closing the round does not change what either may send. The choice of the last successful start is the most that is sent after `close`. Within that choice a yes and its lines still count after `close`: when only they are missing, writing them is enough, and the warning of `close` gives the command to run. They never let a command send more than that choice. `bin/factory telemetry sample` only writes in the round.

**Sending more after `close`.** This is done only when the operator asks to open the round again. These steps are not a recovery, and the rule never to restart a closed round stays. No export and no `close` opens a round, and a round closed by a `round.closed` event cannot be opened in this way.

1. Stop the workers and the service that are left, where the command can do that in a closed round: `bin/factory agents remove <name>` for each live worker, `bin/factory serve --stop` and `bin/factory telemetry stop`.
2. Remove `state/closed`.
3. Stop what could not be stopped before.
4. Write the yes in the plan and its lines in `factory.env`, start again with the wider choice, and wait until that start has succeeded: `bin/factory serve --detach` has ended with exit status 0. It starts the service and no worker.

Then run `bin/factory close` again.

**What an environment does.** In the environment of a worker's command, `OTEL_SDK_DISABLED=true`, an empty endpoint or `metadata` still narrows what that command does. Credentials left in a shell reach the service and the send commands started from it, and no worker's command.

**Turning it on.** These settings are read by `bin/factory telemetry` and by the factory commands that write records. Each one is a line of `factory.env`, commented in a new factory.

| Setting | Default | What it changes |
| --- | --- | --- |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | empty: telemetry is off | the address of the collector, such as `http://127.0.0.1:4318`; records go to its `/v1/traces`, `/v1/logs` and `/v1/metrics` |
| `OTEL_EXPORTER_OTLP_HEADERS` | empty | headers of every request, `key=value,key=value`, for a collector that wants a token; keep the token in the environment, not in `factory.env` |
| `OTEL_EXPORTER_OTLP_COMPRESSION` | `gzip` | `gzip` compresses each body; `none` sends it as it is |
| `OTEL_EXPORTER_OTLP_TIMEOUT` | `10000` | the milliseconds a request waits before it gives up and is tried again later |
| `OTEL_SERVICE_NAME` | `walden-agentic-factory` | the `service.name` of every record |
| `OTEL_RESOURCE_ATTRIBUTES` | empty | more attributes on every record, `key=value,key=value` |
| `OTEL_SDK_DISABLED` | `false` | `true` turns telemetry off, whatever the endpoint |
| `FACTORY_OTEL_CAPTURE` | `metadata` | `metadata` sends names, times, numbers and identifiers; `full` also sends prompts, completions, tool calls and the texts of the boards |

A setting in the environment wins over its line in `factory.env` when settings are read, even an empty one. This gives no permission to send: an endpoint exported in the operator's shell is not a yes, and `OTEL_EXPORTER_OTLP_ENDPOINT= <command>` turns telemetry off for one command. `bin/factory telemetry status` gives the settings of the shell where it runs. Before you tell the operator that telemetry is off, check the active choice with `bin/factory agents up --dry-run`: its `telemetry:` line is what a start from this shell would use, and a `stored choice:` line names the active choice when that differs. Before the OK, compare the plan's answer, the `plan:` line of that preview, with its choice.

**The daemon and commands.** `bin/factory agents up` starts `bin/factory serve` detached whether telemetry is enabled or disabled, and prints `serve: started` (or `serve: already running`) with its pid. `bin/factory serve` runs the stalled-holder, waiting-question, and waiting-merge-request watches in both cases, and runs the telemetry export and sample loop in-process when telemetry is enabled. `bin/factory status` shows whether `serve` is running (and, when telemetry is enabled, the `telemetry:` line with bytes not exported yet and the time of the last export); `bin/factory telemetry status` shows the telemetry export state. `bin/factory serve --detach` starts `serve` manually after a stop or restart, and `bin/factory serve --stop` stops it in both cases. `bin/factory close` stops `bin/factory serve` (and any standalone telemetry daemon) whether telemetry is enabled or disabled, and when telemetry is enabled and the choice is allowed flushes what is left with `bin/factory telemetry export --final`. `bin/factory telemetry daemon` remains available to start standalone telemetry export without watches, with `--interval` (seconds between exports, 5 by default), `--sample-interval` (seconds between live samples, 60 by default), and `--foreground` (run the loop in the foreground), and `bin/factory telemetry stop` stops that standalone daemon. `bin/factory telemetry export` exports once: the spool, the lifecycle records from `board/events.jsonl`, the worktree commits, and the agent sessions. `bin/factory telemetry export --final` is the last export of a round: it also closes every open session, and sends the root span of each trace, once. When it fails, the next export of `bin/factory telemetry export`, `bin/factory telemetry export --final`, `bin/factory serve`, or the daemon finishes what it left. `bin/factory telemetry sample` takes one live machine status sample and puts the result in the spool. Both `bin/factory serve` (when telemetry is enabled) and the standalone daemon take a live sample when they start and at each sample interval.

**What it sends.** In `metadata` and in `full`, the folder of the factory becomes `<factory>` and the home folder becomes `~`, and a secret becomes `[REDACTED]`. The folder of any user under `/home/` or `/Users/` becomes `<user>`. The user name also becomes `<user>` where it is a whole word, if it has 3 characters or more. The names of session folders, which write a path with `-`, get the same replacements for the factory and the users. The arguments of a tool call, `gen_ai.tool.call.arguments`, and its result, `gen_ai.tool.call.result`, are cut at 4 KB. The thinking, `factory.thinking`, is cut at 2 KB. Every other text is cut at 64 KB. A span or a log with a cut text gets `truncated` set to `true`. When a cut text is an attribute, `factory.attr.truncated_fields` lists its name, and `factory.attr.<name>.original_bytes` gives its size in bytes before the cut. Only `full` sends the content: prompts, completions, tool arguments and results, command lines, the first line of each commit message, and the texts of questions, decisions, findings and signals. A record that the collector refused is sent again, and a spool that is not exported yet waits on disk.

**Traces.** Each item of `## Items` has a trace of its own. A record that belongs to no item is in the trace of the round. The root of the trace of an item is `factory.item`, with a link to `factory.round`, the root of the trace of the round. Under a root are one `agent.session` for each session file that worked on it, under that its `agent.turn` spans, and under each turn the `gen_ai.chat` of the model and its `agent.tool_call` spans. The spans of the commands and the `item.phase` spans are children of the root too. A span is sent once and never changed, so the parents arrive after their children, the roots last. Each `agent.turn` of an item has a link to `factory.round`. When a work dispatch matches the receiving session and prompt time, `agent.session` links to the sending `agent.tool_call`. The factory checks the launch interval for Core dispatches. Historical TUI session links still work. The existing `agent.pane` attribute holds the Core address when known. Every span carries `factory.scope`: `item`, `round`, or `integration` for the work of the tester and of the `_integration` worktrees. Every record carries `factory.round.id`, which tells two rounds apart. A command finds the item of its record by the worktree it runs in, and a session by the prompt, by the path of a tool call or by the holder of the item. A record of an item carries `factory.item.id`, whatever wrote it: a command, a sample, an event-log record or a session.

**The phase of an item.** The exporter folds each item's phase transitions directly from `board/events.jsonl`, at the exact timestamps of the events. The phase is one of `queued`, `preparation`, `reproduction`, `spec`, `round_0`, `implementation`, `review`, `delta`, `ready`, `integrated`, `delivered`, `merged`, `done` and `dropped`, or `other`. A step inside one phase, such as moving from requirements to design inside `spec`, starts no new phase. The phase on a record comes from `board/events.jsonl` at the time of the record, never from the current phase when the record is exported. A span of a session of an item carries `factory.item.phase`, the phase of the item when the span started. The board logs from `board/events.jsonl` are `operator.question`, `operator.decision`, `review.finding.opened` and `review.finding.closed`. One that names an item carries `factory.item.id` and `factory.item.phase`, the phase at the event timestamp. Its `spanId` is that of the `item.phase` span of that phase, which is sent when the item leaves the phase. A span or a log whose timestamp is before the item was added in `board/events.jsonl` has no phase, and such a log has no `spanId`. An `item.phase` span carries `factory.item.phase`, `factory.item.next_phase` and `factory.item.phase.entry_seen`, which is `true` because the exporter reads every entry event from `board/events.jsonl`.

**What every record carries.** The resource of every request holds `factory.round.id` and the attributes below. `service.version` is the version of the skill. `telemetry.sdk.name` is `walden-agentic-factory`, `telemetry.sdk.language` is `go`, and `telemetry.sdk.version` is the version of the skill. `deployment.environment.name` is `local`, unless `OTEL_RESOURCE_ATTRIBUTES` gives it or `deployment.environment`. `os.type` and `host.arch` name the operating system and the architecture of the machine. `factory.base_commit` is the commit that the product was at when the factory was made, and it is absent when none was recorded. A pair of `OTEL_RESOURCE_ATTRIBUTES` replaces any of these attributes except `factory.round.id`.

On the spans of sessions, `gen_ai.usage.input_tokens` counts every input token: the uncached input, the cache read and the cache written. So `gen_ai.usage.cache_read.input_tokens` and `gen_ai.usage.cache_creation.input_tokens` are parts of `gen_ai.usage.input_tokens`. Do not add them to it. `gen_ai.agent.name` is an alias of `agent.name` and has the same value.

**What is exported.** A log's name is its attribute `event.name`. A live sample is taken by `bin/factory telemetry sample`.

| Name | Kind | Written by | Trace |
| --- | --- | --- | --- |
| `lock.run` | span | `bin/factory lock` | the item of its worktree, else the round |
| `walden.approve` | span | `bin/factory approve` | the item of its worktree, else the round |
| `delivery.preflight` | span | `bin/factory preflight` | the item of its worktree, else the round |
| `item.phase` | span | `bin/factory telemetry export`, from `board/events.jsonl` | the item |
| `agent.session` | span | `bin/factory telemetry export`, when a session file has ended, and in `--final` | the item of its turns, else the round |
| `agent.turn` | span | `bin/factory telemetry export`, from the sessions of pi and Claude Code | the item of the prompt, of a path or of the holder, else the round |
| `gen_ai.chat` | span | `bin/factory telemetry export`, from the sessions of pi and Claude Code | the trace of its `agent.turn` |
| `agent.tool_call` | span | `bin/factory telemetry export`, from the sessions of pi and Claude Code | the trace of its `agent.turn` |
| `agent.compaction` | span | `bin/factory telemetry export`, from the sessions of pi and Claude Code | the item of the prompt or of the holder, else the round |
| `factory.item` | span | `bin/factory telemetry export --final`; the root of the trace of an item | the item |
| `factory.round` | span | `bin/factory telemetry export --final`; the root of the trace of the round | the round |
| `lock.incident` | log | `bin/factory lock` | the trace of its `lock.run`; the round for `--recover` and `--clear` |
| `operator.notify` | log | `bin/factory notify` and automatic local alerts | the round |
| `agent.lifecycle` | log | `bin/factory agents` | the round |
| `round.closed` | log | `bin/factory close` | the round |
| `operator.question` | log | `bin/factory telemetry export`, from `board/events.jsonl` | its item when present, else the round |
| `operator.decision` | log | `bin/factory telemetry export`, from `board/events.jsonl` | the item of its question, else the round |
| `review.finding.opened` | log | `bin/factory telemetry export`, from `board/events.jsonl` | the item |
| `review.finding.closed` | log | `bin/factory telemetry export`, from `board/events.jsonl` | the item |
| `retro.signal` | log | `bin/factory telemetry export`, from `board/events.jsonl` | the round |
| `factory.attention` | log | `bin/factory telemetry sample`, from live status | the round |
| `factory.git.commit` | log | `bin/factory telemetry export`, from the worktrees of the factory | the item of its worktree, else the round |
| `factory.items` | metric | `bin/factory telemetry export`, from `board/events.jsonl` | none: a metric has no trace |
| `factory.agents` | metric | `bin/factory telemetry sample`, from live status | none: a metric has no trace |
| `factory.questions.blocking` | metric | `bin/factory telemetry export`, from `board/events.jsonl` | none: a metric has no trace |
| `factory.questions.non_blocking` | metric | `bin/factory telemetry export`, from `board/events.jsonl` | none: a metric has no trace |
| `factory.lock.held_seconds` | metric | `bin/factory telemetry sample`, from live status | none: a metric has no trace |
| `factory.disk.free_gb` | metric | `bin/factory telemetry sample`, from live status | none: a metric has no trace |
| `factory.disk.min_free_gb` | metric | `bin/factory telemetry sample`, from live status | none: a metric has no trace |
| `factory.attention.count` | metric | `bin/factory telemetry sample`, from live status | none: a metric has no trace |
| `factory.lock.wait.duration` | metric | `bin/factory telemetry export`, from `lock.run` spans | none: a metric has no trace |
| `factory.lock.held.duration` | metric | `bin/factory telemetry export`, from `lock.run` spans | none: a metric has no trace |
| `factory.code.lines_added` | metric | `bin/factory telemetry export`, from `factory.git.commit` logs | none: a metric has no trace |
| `factory.code.lines_deleted` | metric | `bin/factory telemetry export`, from `factory.git.commit` logs | none: a metric has no trace |
| `factory.code.files_changed` | metric | `bin/factory telemetry export`, from `factory.git.commit` logs | none: a metric has no trace |
| `gen_ai.client.token.usage` | metric | `bin/factory telemetry export`, from session files | none: a metric has no trace |
| `gen_ai.client.operation.duration` | metric | `bin/factory telemetry export`, from session files | none: a metric has no trace |
| `factory.cost.usd` | metric | `bin/factory telemetry export`, from session files | none: a metric has no trace |

The points of the two `factory.lock.*.duration` histograms and of the three `factory.code.*` counters are deltas. To get a total, sum the points of each series, which is a metric with its attributes.

**Session cost attribution.** pi writes an estimated cost on each response, so each pi response exports `factory.cost.usd` on the item of that response, or on the round when it belongs to no item. Claude Code writes one cumulative cost for the whole session when the session ends. It writes no per-turn price, and the exporter never invents one. A Claude Code session whose responses all belong to one item exports `factory.cost.usd` with that `factory.item.id` and omits `factory.cost.attribution`. A session whose responses all belong to the round omits both attributes. A mixed Claude Code session that spans more than one item, or both item work and round work, is never charged to the last response's item. Its `factory.cost.usd` point carries `factory.cost.attribution=mixed` and omits `factory.item.id`.

**Reopened Claude Code sessions.** `factory.cost.usd` is a monotonic delta sum, so an exported point is never retracted. When a Claude Code session reopens and stays on the same single item, the collector adds the new positive cost increase on that item. When a session was already exported on one item, or as pure round work, and later reopens and becomes mixed across items or with round work, the collector keeps the earlier exported point on its original item or round and adds only the new positive cost increase on the `factory.cost.attribution=mixed` series. The local reports (`bin/factory costs --by` and `bin/factory rework`) never read `state/telemetry/cursors.json`, so they classify the whole reopened mixed session file under `(mixed)` in `## By item`. In other tables, that session still keeps any single value it shares across responses, such as `first pass` in `## By category` of `bin/factory rework`, or its single phase, role, or model in `bin/factory costs --by`. Across the same closed sessions over a complete window (with no open sessions and nothing before `--since`), the round total matches between the collector and the local reports, and every item total and mixed total matches for sessions that did not change attribution class after an export.

**Files on the machine.** `bin/factory telemetry` keeps these in `state/telemetry/` of the factory. Nothing in that folder is sent but what the records hold. `events.jsonl` grows for the life of the factory, and no command trims it.

| File | What it is for |
| --- | --- |
| `events.jsonl` | the spool: one record per line, appended by factory commands and by live samples |
| `cursors.json` | how far each source was exported, moved only after the collector answered 2xx |
| `cursors.json.bad` | a `cursors.json` that could not be read, kept aside; the exporter starts from the beginning |
| `commits.txt` | the commits that the exporter has recorded, so that each is counted once |
| `lifecycle.json` | the event-log cursor, remembered attention lines, and deduplication state between runs |
| `lifecycle.json.bad` | a `lifecycle.json` that could not be read, kept aside |
| `lifecycle.lock` | keeps concurrent reads and updates of `lifecycle.json` serialized |
| `last.json` | the time and the result of the last export, shown by `bin/factory telemetry status` |
| `daemon.pid` | the pid of the daemon |
| `daemon.log` | what the daemon wrote to its standard output and error |
| `daemon.lock` | keeps a second daemon from starting |
| `export.lock` | keeps two exports from running at once |
| `sample.lock` | keeps two samples from running at once |

## 12. Local reports

`bin/factory costs`, `bin/factory tools`, and `bin/factory rework` print Markdown reports from the session files of pi and Claude Code. All three are read-only and work offline with telemetry disabled. They never read or advance `state/telemetry/cursors.json`, never write to disk, and contact neither Core nor the TUI. Any role may run them.

**Shared options.** All three commands take the same window and discovery options:

- `--since "YYYY-MM-DD HH:MM"` counts only responses from that local machine time on.
- `--cwd <dir>` inspects sessions for `<dir>` instead of the factory folder.
- `--pi-sessions <dir>` sets the base folder for pi sessions (default `~/.pi/agent/sessions`).
- `--claude-projects <dir>` sets the base folder for Claude Code projects (default `~/.claude/projects`, or `$CLAUDE_CONFIG_DIR/projects` when set).
- `--factory <folder>` names the factory folder to inspect.

### Cost summaries and breakdowns (`bin/factory costs`)

Without `--by`, `bin/factory costs` prints the default per-agent table with sessions, responses, tool calls, tokens, compactions, and estimated cost.

Pass `--by <item|phase|role|model|all>` to print opt-in breakdowns by one or more comma-separated dimensions. `all` expands to `item,phase,role,model`, and duplicate dimensions are removed in first-seen order. When `--by` is set, the command prints only the requested `## By <dimension>` tables, any rounding-difference note, the coverage line, any absent-context notes, the missing-cost note when needed, and the token footer. It does not repeat the default agent table.

Each requested dimension table reconciles independently to the same round totals.

- **Rounding differences.** `Total` is rounded from unrounded sums. When displayed known values in a table do not add to the displayed `Total`, a `Rounding difference in ## By <dimension>` line outside the table prints `displayed total minus sum of displayed known values`, omits zero differences, keeps `?` excluded rather than converting it to `0.00`, and never moves cents into a row or adds the difference to `Total`.
- **Attribution by CLI.** pi writes a cost on each response, so each pi response is attributed on its own. Claude Code writes only a session total and no per-turn price, so a Claude Code session keeps its responses, tool calls, tokens, and session cost together in one group for each dimension. When a Claude Code session spans more than one value in a dimension, or mixes item work with round work, the whole session goes to `(mixed)` for that dimension and is never charged to the last item or last phase. A session that spans two phases of one item belongs to that item in `## By item` and goes to `(mixed)` in `## By phase`.
- **Special labels and row order.** Named rows sort by descending known cost (unknown-only rows after `0.00`), then descending output tokens, then ascending label. Unattributed and mixed groups come after named rows and before `Total`: `(round)` for round work in `item`, `(none)` for responses without an item phase in `phase`, `(unassigned)` for agents missing from `team.tsv` in `role`, `(unknown)` for a missing model in `model`, and `(mixed)` for Claude Code sessions that span more than one value in that dimension, showing `?` or `<amount> +` when any included session has an unknown cost (open or started before `--since`).
- **Coverage and missing costs.** A missing price is never shown as `0.00`. A cell shows `?` when every included session in that row has an unknown cost, and `<amount> +` when known cost mixes with one or more unknown sessions. The `Coverage:` line reports `<costed>/<total> included sessions costed (<unknown> unknown: <open> open without cost-state, <before> started before --since).` Claude Code writes its cost when a session ends and for the whole session, so an open session has no cost-state yet, and a session that started before `--since` cannot have its partial window priced.
- **Absent context.** When `board/events.jsonl` or `team.tsv` is absent, empty, or unreadable, `bin/factory costs --by` does not guess. It places affected work under `(round)` and `(none)` when `board/events.jsonl` is unavailable, or under `(unassigned)` when `team.tsv` is unavailable, and prints a factual note naming the file and its status.
- **Reopened sessions.** A Claude Code session that reopens and stays on the same single item adds its new increase to that item in both the collector and local reports. Because `bin/factory costs` does not read telemetry cursors, a session exported earlier on one item or on the round and later reopened as mixed appears in full under `(mixed)` in `bin/factory costs --by item`. In the collector, the earlier exported point stays on its original item or round and only the new increase goes to `factory.cost.attribution=mixed` (section 11). Across the same closed sessions over a complete window (with no open sessions and nothing before `--since`), the round total is the same in both places.

### Tool calls, failures, and durations (`bin/factory tools`)

`bin/factory tools` summarizes tool usage from the same session metadata as `agent.tool_call`. It reads only top-level `*.jsonl` session files and excludes `subagents/` folders and Claude Code `isSidechain: true` records. A multiline Claude Code response with several tool uses counts as one response and one call per distinct tool use id.

Only completed tool calls with a matching result enter the counts, failures, and durations. Calls that still have no result are counted in a separate footer note.

The report prints up to four Markdown tables:

- `## By agent` groups calls by agent name and CLI.
- `## By command kind` groups shell tool calls by `factory.cmd.kind`: `wait`, `lock`, `poll`, `proofs`, `test`, `walden`, `herdr`, `git`, and `other`. The `herdr` group includes `hc`, `herdr-core`, historical TUI commands, and `factory agents send` and `read`.
- `## By tool` groups all calls by tool name.
- `## Failures` appears when at least one call failed and groups failed calls by metadata `error.type`.

Key definitions in the tables:

- **Repeated calls.** `Repeated` counts consecutive completed calls within one session, in result completion order, that share the same classification key (`factory.cmd.kind` for shell calls, or the tool name for other tools). The count is a neutral fact and does not infer waste.
- **Failures and timeouts.** `Timeouts` are included in `Failed`.
- **Durations.** Every duration table shows both `Summed duration` and `Merged duration`. `Summed duration` adds individual call durations across concurrent calls and agents, so it is not elapsed round time. `Merged duration` is the union of call time intervals.
- **No price and no raw content.** `bin/factory tools` estimates no price per tool and prints no raw command lines, tool arguments, or tool outputs.

### Review rework (`bin/factory rework`)

`bin/factory rework` separates review fixes and follow-up review from first-pass spend. It combines the attributed sessions of `bin/factory costs --by` with ordered step intervals folded from `board/events.jsonl` starting at sequence 1, even when `--since` limits the response window.

It derives categories from ordered `item.assigned`, `step.done`, `review.round`, and `item.dropped` boundaries instead of the item phase alone, because `fixes` has phase `spec` after round 0 and `implementation` after code review. `step.paused` and `step.blocked` keep an assigned step interval open.

Every pi response and every Claude Code session lands in one of seven disjoint categories, so no subset is ever added twice to the total:

- **`first pass`.** Forward steps (`preparation`, `reproduction`, `requirements`, `design`, `tasks`, `spec`, `implementation`), initial `round0` or `review`, and a clean `delta` or review that does not follow a post-review `fixes` step.
- **`fixes (round 0)`.** A `fixes` step assigned after `review.round` 0 for that item.
- **`fixes (code review)`.** A `fixes` step assigned after `review.round` 1 or later for that item.
- **`follow-up review`.** A `round0`, `review`, or `delta` step assigned after a post-review `fixes` step on the same item, until the next `review.round` or forward step clears it.
- **`(round)`.** Work attributed to no item. Round work is never matched to an item step by clock time alone.
- **`(unclassified)`.** Item-attributed work that does not match an active step interval with the same item, time window, and exact assigned agent name, or a `fixes` step with no prior `review.round`.
- **`(mixed)`.** A Claude Code session whose main-file responses span more than one rework category. A Claude Code session that spans more than one item, or mixes item work with round work, lands in the `(mixed)` item row of `## By item` under its rework category column, or under `Mixed` when its responses also span more than one category. Claude Code has no per-turn price, and none is invented.

The command prints two tables that reconcile horizontally and vertically with each other and with `bin/factory costs --by item` and `bin/factory costs`:

- `## By category` lists the four workflow categories, any non-empty special categories (`(round)`, `(unclassified)`, `(mixed)`), and `Total`.
- `## By item` shows each item row split across all seven category columns, sorted in the same order as `bin/factory costs --by item`.

When displayed known values do not add to their displayed total (the `Total` row vertically in `## By category` and `## By item`, or the `Known cost (est.)` column horizontally across the seven categories in `## By item`), a `Rounding difference in ...` line outside that table gives `displayed total minus sum of displayed known values`, omits zero differences, and keeps `?` excluded.

The tables are followed by the `Coverage:` line, a factual note when `board/events.jsonl` is absent, empty, or unreadable, the missing-cost note when unknown sessions exist (`?` and `+`), and the token footer.

## 13. Workers in a window, and the way back to work

None of this is required: a round runs the same without the Herdr window, an observer or the dashboard. A worker's terminal needs no pane, and a pane there costs the worker its round (below).

### The arrangement

- One observer pane for each worker that you want to watch. Run `bin/factory agents commands <name>`: the factory writes the full command for this Core into a private file under `state/commands/` and prints its path. Run the command of that file in a new pane of the window. A pane that starts a program without a shell takes the same words from the JSON array under the command. Watching with `hc attach --observe` neither types nor resizes, and the worker's own terminal gets no pane.
- The dashboard has a place of its own: the browser, with `bin/factory view --open`, or a terminal that is neither a worker's nor an observer's. The command serves the page from the terminal where it runs. `bin/factory status` prints the same state in any terminal.

Give a file of commands to the person who runs it, on the machine and with the account of the factory. Pass on the path, not the content.

### What changes a worker's terminal

| Action in the window | What it does to the worker | Undo |
| --- | --- | --- |
| Give the worker's terminal a pane | Sets keep: the round refuses the worker, which goes on running | The release for a pane, below |
| The keep button of a peek | Sets keep | The release that applies, below |
| Label its terminal for a space (`herdr.space`) | The label alone changes nothing. When the window adopts the terminal into the space, it gives it a pane and sets keep | The release for a pane |
| Type through an interactive view | What you type reaches the worker's program | None. Read the screen with `bin/factory agents read <name>` before the worker gets work |
| The change of size that an interactive view causes | Changes the size of the worker's terminal | Close the view. Whether the old size returns by itself is not documented; no ownership check reads it |
| Close the worker's pane, or the tab or space that contains it | Ends the worker | A release does not bring it back. The way back is `bin/factory agents remove <name>`, then `bin/factory agents add <name>` |

### The two releases

A person releases a kept worker. The factory never changes keep, and an agent does not release a worker.

- **Without a pane or without the app:** `hc keep <address> --off`. The factory prepares the full command for this Core: ask with `bin/factory agents commands <name>` and run the command of the file it names.
- **With a pane:** `herdr-app do terminal.park --terminal <address in that window>`, which also removes the pane. The address is the one that `herdr-app ls` lists in that window for the terminal with the worker's name, with the name of the machine in front when the Core is on another machine. Do not close the pane: that ends the worker.

What a pane that remains after `hc keep --off` does is not documented, and the app could set keep again. After either release, `bin/factory agents list` no longer shows the worker as `kept`. A launch that was never ready gets no prompt after its release: run `bin/factory agents remove <name>`, then `bin/factory agents add <name>`.

### Replaced, lost or unverified

A **replaced** worker has another program in its terminal than the one that was registered. A person looks first, because the terminal can hold the same agent with work in progress. `bin/factory agents commands <name>` prepares the full commands, in this order: `hc attach --observe` to look, then `hc kill`, then `hc rm`. Then run `bin/factory agents add <name>`. The factory sends that terminal no input, stop or removal.

For a **lost** or **unverified** worker, look at `bin/factory agents list` again. If the state lasts, a person looks at the terminal and decides, with the same prepared commands. No replacement is safe before that look.

An **old terminal that comes back** after `bin/factory agents remove`: before a new launch `agents list` shows `NAME TAKEN` with its address, and after one it can show `?` for the whole team. Core can bring back a kept terminal, so the removal of a kept record printed the command for it, `bin/factory agents commands <name> --old <address>`: it prepares the commands that look at that terminal, end it and remove its record.

### Back to work

The orchestrator has these rules in its role. Your part as the assistant:

- Bring the operator the reference in the orchestrator's question, `bin/factory agents commands <name>` with the path that it prints, not the content of the file.
- Answer the question as soon as the operator decides: after a release, once `bin/factory agents list` no longer shows the worker as `kept`, and at once for any other decision.
- A kept or unverified orchestrator can ask nothing: bring its reference to the operator yourself.
- When the orchestrator is verified again, look first: `agents list`, the board, and whether a prompt to it was left unconfirmed. If it is free and no delivery to it is uncertain, send one prompt: `bin/factory agents send orchestrator --text 'Read your inbox, act on it and start your wait.'` A prompt that was delivered after its return, such as the one of a new `answer`, counts as this prompt. While the round is held it waits for the resume.
- An unconfirmed prompt is in the warning of the command that sent it. Without that output, read the screen with `bin/factory agents read <name>`. If the screen does not settle it, send nothing: the stall limit reports the agent as before.
