# Why the factory keeps its board wait and role arguments

Neither `terminal.wait` with `children` nor a Core template replaces the corresponding factory behavior in Herdr Core 0.1.23. Keep the workers independent of the launcher. Keep the board cursor and the per-CLI system role options.

## Child news misses board work

[The wait test](../internal/cli/slim_native_test.go) replaces the orchestrator after it reads event 2. The same worker stays live. The new orchestrator starts `factory wait` under its new launch identity. The test compares that wait with separate local `any` and `all` decisions for one reported worker.

| Parent of the worker | What the replacement sees with `children` |
| --- | --- |
| None, as launched today | Both modes end with no children. |
| The old orchestrator, assuming the worker outlives it | Both modes still end with no children. The parent address did not change. |
| The replacement, as a control | Startup idle satisfies `all` but gives `any` no news. Before any turn end, both wait during work. A fresh turn end satisfies both. |

The last case still fails in both orders. A turn ends before `step.done` and the board wait stays open. In the reverse order, the board wait delivers `step.done` while the worker still reports `working`. The test advances the clock by one 200 ms board tick. In both cases the cursor reaches 4, the next inbox is empty, and `inbox --since 0` replays the event.

Naming an old parent, where it still resolves, changes which children Core checks. It does not recover an actor's board cursor. A child result cannot authorize a step or confirm a prompt. A second wait would still need the independent log check and the registered worker watch.

## A template body is a first message

[The launch test](../internal/agents/slim_native_test.go) takes the arguments from `agents up` for pi and Claude Code. An absolute program path bypasses a template with the same basename. Both launches reach `ready` without a role message.

In the comparison, a bare template name selects a command such as `pi`. Core starts `sh -c` with that command. It joins the remaining arguments as task text. The role option, the path with spaces, and `--no-skills` or `--settings` go into the message instead of the program arguments.

Dropping the task leaves the template body as input. Core can send it before `terminal.run` replies, even with `wait: false`. At that point the test reads a durable reservation with no bound address. An empty body and no task avoid input, but supply no role. Putting the options in a generated shell command would duplicate argument and settings preparation outside the checked launch path.

## Reproduce the comparison

Run these tests from the repository root:

```sh
go test -count=1 -v -run '^Test(SlimNativeChildren|SlimNativeTemplates|CoreWireGenerationOne|CoreOrderedLaunchAndBinding|CoreWaitBoardProgressAndCancellation)$' ./internal/cli ./internal/agents ./internal/herdr
```

The tests use disposable fakes. `TestCoreWireGenerationOne` checks the actual `no_parent` and `no_notify` request fields. The comparison models only the stated cases. It does not execute Core, a shell template, or an agent, and does not estimate live cost or speed.

For the native rules, check `terminal.wait` and `terminal.run` in Core 0.1.23 `schema/released.openrpc.json`. Under `crates/herdr-core/src`, see `api/waiting.rs` (`children_of`, `wait_children`), `api/run.rs` (`terminal_run`, `start`), and `templates.rs` (`load`, `first_message`). The factory constraints are `factory-herdr-core` R2, R5, and C3, `factory-wait` R1 and R7, and `factory-agents` R1.AC6.
