# Walden Lessons

Review this file before non-trivial work when the current request matches past mistakes, rejections, or validation failures.

## Lessons

<!-- Append entries with: walden lesson log --feature <name> --phase <phase> --trigger "..." --lesson "..." --guardrail "..." -->
### 2026-12-11T18:09:26Z | factory-lock | execute
- Trigger: tests/hooks.test.sh R3.AC16 passed every local run during the 0.6.0 round and failed on CI's macOS runner when a hold signal and child exit raced.
- Lesson: A proof of the order of two events that do not wait for each other only tests one machine's timing unless it provokes both orders.
- Guardrail: When code handles signals, process exit, timers, or multiple channels, write a proof that drives the real command and provokes both event orders, and exercise it repeatedly under load.

### 2026-12-12T10:36:24Z | event-log | release
- Trigger: During the 0.7.0 round, 250 test lines across five items lacked the // clock-bound marker required by repository-wide proofs in event-log and factory-commands, passing five item verifies and four code reviews until a dry verify of all 19 features caught them.
- Lesson: A guard over the whole repository that lives only in the proofs of two features does not run during the verify of items that touch neither feature.
- Guardrail: Run any repository-wide guard in the checks of every item, not only in the proofs of individual features.

### 2026-12-19T18:30:09Z | factory-herdr-core | execute
- Trigger: Repeated race runs of TestCoreServeRegistrationOrders sometimes missed the replacement stall after the test advanced its clock on snapshot publication.
- Lesson: Seeing a published status does not prove the board loop has started the corresponding timer.
- Guardrail: Before advancing a controlled clock, observe the expected launch and state at the end of the loop that evaluated its deadlines, then wait for the timer to be armed.

### 2026-12-19T20:16:28Z | factory-herdr-core | execute
- Trigger: During concurrent verification, verify-factory doctor refused a costs run because the Git dirty count changed between launch and doctor. The Walden code identity had not changed. The same proof passed on a separate run.
- Lesson: A stable source digest does not guarantee a stable Git status. Doctor checks both. A generic driver error can hide which check failed.
- Guardrail: Keep the worktree stable across launch and doctor. Print the failed doctor check in the test log, inspect it, and rerun the affected proof separately without disabling freshness checks.

### 2026-12-20T09:52:13Z | factory-agents | execute
- Trigger: On Ubuntu CI, the serve timeout test advanced the fake clock after the child reported its PID. Five Core timers were already registered, but the 30-second serve timer was not. The child exited after 300 real seconds with no timeout warning.
- Lesson: BlockUntil(1) on a shared clock can return for an unrelated timer. A child PID proves that the process started, not that the parent armed its deadline.
- Guardrail: Wait for both the child PID and a signal sent after registering the specific timeout. Exercise both orders and give the process a separate cancellation deadline.

### 2026-12-21T09:34:00Z | factory-wait | execute
- Trigger: On Ubuntu a wait printed an answer before the sender checked the running mark. The same order on the base and the candidate also delivered the prompt.
- Lesson: A missing wait mark does not distinguish a wait that never ran from one that already consumed the event. The recipient cursor records the difference.
- Guardrail: Pause the sender after append. Let the wait process the first snapshot or a clock tick on each side of the prompt decision. Assert both the output and the number of terminal submissions, including a failed write and a partially read approval.

### 2026-12-22T13:22:11Z | herdr-observers | requirements
- Trigger: Three independent readings in a row found a major in the text that tells a person how to release or replace a worker. Two corrections gave the registered address without the Core or the window it belongs to.
- Lesson: A Core address names a terminal only together with its Core. A command that is right in the factory's own shell can act on another terminal when a person runs it elsewhere.
- Guardrail: For every command that a text gives to a person, check it as printed from a shell that selects another Core with a terminal at the same address. State one rule for all such commands instead of correcting them one by one.

### 2026-12-22T15:02:02Z | herdr-observers | requirements
- Trigger: A review found that the new unverified state removed the attention line about nobody working. The first review had found the same loss for the kept state, and that correction named only the kept state.
- Lesson: A rule corrected for one state of a worker was not carried to the state added later. The hand-off text, the next step and the way back to work were missing for the same reason.
- Guardrail: When a specification adds a state, list every rule that names a sibling state (views, attention lines, waits, hand-off, the worker's own commands, next step, return to work) and write what the new state does for each, the orchestrator included.

### 2026-12-22T18:22:07Z | herdr-observers | requirements
- Trigger: In the sixth review a trial of the criteria on a clone failed the approved proof of factory-wait R6.AC3. Its setup builds a replaced worker and expects 'not asked', while R1.AC11 asks for 'gone'. Five earlier readings compared the criteria only with the texts of the contracts.
- Lesson: An approved proof can fix a behavior in its setup that the text of its criterion does not state. Reading the contracts does not find that conflict.
- Guardrail: When a criterion changes what an existing state reports, apply the change to a scratch clone and run the approved tests before the first review of the requirements. Take a conflict with an approved proof to the operator at once.

### 2026-12-22T19:40:36Z | herdr-observers | requirements
- Trigger: In the eighth review the impact table named factory-status R6.AC6 for the attention line about nobody working, but not slim-board R3, which had changed the same line for closed rounds. The check then asked for a release in a round where Pending says that no action is needed.
- Lesson: The impact table was built from the feature that first defined each output. A later feature can own part of the same output, and a criterion can own what a command may write.
- Guardrail: For each output that a feature changes (a line of status, a report of a wait, a warning, a written file, a JSON key), search the criteria of every specification for that output, open, held and closed rounds included. Do it before the first review of the requirements.

