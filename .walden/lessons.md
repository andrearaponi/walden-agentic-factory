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

