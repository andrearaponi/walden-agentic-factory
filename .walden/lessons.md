# Walden Lessons

Review this file before non-trivial work when the current request matches past mistakes, rejections, or validation failures.

## Lessons

<!-- Append entries with: walden lesson log --feature <name> --phase <phase> --trigger "..." --lesson "..." --guardrail "..." -->
### 2026-12-11T18:09:26Z | factory-lock | execute
- Trigger: tests/hooks.test.sh R3.AC16 passed every local run during the 0.6.0 round and failed on CI's macOS runner when a hold signal and child exit raced.
- Lesson: A proof of the order of two events that do not wait for each other only tests one machine's timing unless it provokes both orders.
- Guardrail: When code handles signals, process exit, timers, or multiple channels, write a proof that drives the real command and provokes both event orders, and exercise it repeatedly under load.

