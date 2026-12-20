# Herdr Core API observations

These notes describe Core, not a change to `factory`. The [requirements](requirements.md) describe the proposed behavior.

## Sources and scope

The installed `hc --skill` matched the [embedded manual](https://github.com/herdrdev/herdr-core/blob/v0.1.23/crates/herdr-core/src/SKILL.md) byte for byte. The JSON from `hc schema` matched the [OpenRPC document](https://github.com/herdrdev/herdr-core/blob/v0.1.23/schema/hc.openrpc.json) after key sorting. The test server reported version `0.1.23`, protocol generation `1`, and 36 methods. The development branch has additional methods.

- The [Core skill](https://github.com/herdrdev/herdr-core/blob/v0.1.23/skills/herdr-core/SKILL.md) points to `hc --skill`. The [TUI skill](https://github.com/herdrdev/herdr/blob/v0.9.3/skills/herdr/SKILL.md) describes a different program.
- The [App manual](https://github.com/herdrdev/herdr-app/blob/11ca88ff7f968cf7bb6503b9707893ebb7b53bef/src/SKILL.md) covers spaces, tabs, and panes. A terminal address is not a pane ID. Core runs without the app. `hc attach --observe t7` watches a terminal without typing or resizing it. A terminal without a pane or a `herdr.space` label need not appear in the window.
- The [protocol guide](https://github.com/herdrdev/herdr-core/blob/v0.1.23/schema/README.md) covers streams and events that the method schema alone does not describe. The [session guide](https://github.com/herdrdev/herdr-core/blob/v0.1.23/docs/security.md) describes endpoint selection and trust. A session separates state, not access rights.

## What changes at the API boundary

| Factory operation today | Core 0.1.23 | Important difference |
| --- | --- | --- |
| `tab create`, `pane layout`, `pane split`, `agent start` | `terminal.run` | One call creates the terminal and starts its program. The address arrives **after** launch. There is no preallocated pane or tab. |
| `agent list`, `agent get` | `terminal.list`, `terminal.get` | The list includes ordinary programs and terminals on connected machines. A lookup can return a finished terminal. Check `state` separately from `status.state`. |
| `agent prompt` | `terminal.send` | Submits text. It can wait for a human draft. `started` is evidence of activity, not an acknowledgement of the work. |
| `agent read`, `agent send-keys` | `terminal.read`, `terminal.keys` | `lines: 0` reads the screen. History can be incomplete. Keys can answer a dialog. |
| `agent wait --until ...` | `events.subscribe` for changes | `terminal.wait` answers when the program stops working. It does not wait for an arbitrary next state. |
| `pane close` | `terminal.kill`, then `terminal.rm` | Killing ends a program. Removing discards a finished record. Neither operation means stopping Core. |
| `integration status`, `notification show` | No corresponding Core methods | Programs report their own status. Parent notes are input to a terminal, not operator notifications. |

### Connection and identity

`hc connect` carries newline-delimited JSON-RPC 2.0 on standard input and output. A plain connection can carry successive requests. An event subscription takes over its connection. Framing is unnecessary for these calls. In RPC errors the stable field is `error.data.kind`. The CLI instead prints `error.kind` on standard error.

These are separate requests on a control connection. The address in the last one is an example, not a target to reuse.

```json
{"jsonrpc":"2.0","id":1,"method":"hello","params":{"generation":1}}
{"jsonrpc":"2.0","id":2,"method":"terminal.list","params":{}}
{"jsonrpc":"2.0","id":3,"method":"terminal.get","params":{"terminal":"t7"}}
```

`hello` returns `core.id`, `version`, `generation`, and `methods`. `core.id` persists across restarts until Core loses its state. An `address` belongs to one core. Names are unique only among live terminals on that machine. Names shaped like terminal IDs are invalid. The [registry](https://github.com/herdrdev/herdr-core/blob/v0.1.23/crates/herdr-core/src/terminals.rs) resolves a name to the live record first, then to the most recent finished record.

Core supplies `HC_TERMINAL_ID` and `HC_TERMINAL_SOCKET` to the program. `HC_SESSION` selects state and `HC_SOCKET` can override the endpoint. The [client](https://github.com/herdrdev/herdr-core/blob/v0.1.23/crates/herdr-core/src/client.rs) disregards the calling terminal ID if its socket differs. Neither a bare `t1` nor a name identifies a round. On Unix, even `hc server status` can start Core. `hc --skill` and `hc schema` are local lookups.

### Launch and delivery

The [launch code](https://github.com/herdrdev/herdr-core/blob/v0.1.23/crates/herdr-core/src/api/run.rs) accepts `argv`, `cwd`, `env`, `name`, and `labels`. The running server supplies the base environment. The caller's exports do not automatically follow it. A child normally ends with its parent. `no_parent` avoids that relationship. `no_notify` suppresses parent notes. `keep` can replace a lost agent with a shell at the **same address**. A shell is not a replacement worker.

A [template](https://github.com/herdrdev/herdr-core/blob/v0.1.23/docs/templates.md) named like `argv[0]` takes precedence over a bare executable name. It treats the remaining arguments as a task. A path skips template lookup. `first_message` applies to template launches, not to an ordinary `argv` launch. A lost `run` reply can leave a live program. The manual warns against a blind retry.

[Input delivery](https://github.com/herdrdev/herdr-core/blob/v0.1.23/crates/herdr-core/src/input.rs) rejects `blocked` unless forced. The optional `if` accepts `idle` or `working`, not `done`. A draft can hold delivery for 60 seconds by default. `timeout` on `send` governs the optional wait, not the whole delivery. The factory currently bounds prompts at 10 seconds. A timeout can leave the result uncertain.

With the default notes setting, [Core tags messages](https://github.com/herdrdev/herdr-core/blob/v0.1.23/crates/herdr-core/src/notes.rs) between reporting terminals when given the sending terminal as `caller`. `no_notify` does not disable those tags. This matters for `/new`, `/name`, `/clear`, and `/usage`. Changing the user's global settings is unnecessary.

### Status and events

The [pi 1.10.0 status reporter](https://github.com/earendil-works/pi/blob/v1.10.0/packages/coding-agent/src/modes/interactive/program-status-reporter.ts) reports interactive runs, compaction, and dialogs. The [Claude Code changelog](https://github.com/anthropics/claude-code/blob/a24ca3c792688417179a09293b08acc3720a322f/CHANGELOG.md) lists OSC 7501 support in 2.1.295 and a fix for the folder trust prompt in 2.1.326. These are source checks, not live tests of the two CLIs.

Core stores OSC 7501 reports, not a guess from the screen. `status` is the root report. `records` can include child reports. `reported` means the program has reported before, not that it is ready now. In [0.1.23](https://github.com/herdrdev/herdr-core/blob/v0.1.23/crates/herdr-core/src/status.rs), `turn` advances when the root leaves `working`, even for a block. `status_ms` is a timestamp, not a unique change number.

```json
{"jsonrpc":"2.0","id":2,"method":"events.subscribe","params":{"labels":{"factory.round":"example"}}}
```

`factory.round` here is an example label, not built into Core. The reply contains `seq` and `terminals`. Subsequent messages have `method` equal to `event`, `heartbeat`, or `missed`. A `status` event can precede its `turn` event. A `missed` snapshot replaces the old view. Ignore changes at or below that snapshot's `seq`. A filter can skip sequence numbers. The sequence starts over with the Core process. It cannot replace `state_change_seq` across restarts or the factory's own event cursor.

## Results of the isolated probe

Two runs used the installed binary, a private `HOME`, fresh `HC_SESSION`, `HC_SOCKET`, and XDG directories, and shell programs instead of coding agents. The shell printed OSC 7501 reports and echoed its input. The second run also checked raw commands, a new subscription, and a template collision.

| Stimulus | Observation |
| --- | --- |
| Launch a named program with a space in the working directory and a literal `$` in an argument | The path and argument arrived intact. The initial record was `live` with `status: null`. The stream then reported `idle`. |
| Reuse the live name, then try the name `t7` | `name_taken`, then `invalid_params`. A missing address gave RPC `not_found` and CLI exit 3. |
| Wait on an idle terminal, then on a silent live program | The first returned `ended: true, reason: status` immediately. The second returned `ended: false, reason: timeout`. |
| Submit a task to an idle program | `started: true`, then `working`, `done`, and `turn: 1` on the stream. `if: idle` rejected the same program in `done`. |
| Accept the text without reporting a new turn | The screen showed the text despite `started: false` and `wait.reason: not_started`. |
| Send `/new` with an agent as `caller` | The receiver saw `<hc from="t1 sandbox-agent">/new</hc>`. A separate `/name sandbox-peer` without `caller` arrived literally. |
| Subscribe again with the same label | The new snapshot contained both current addresses. |
| Send while blocked on permission | `blocked`. No input reached the program. |
| Remove a live terminal, kill it, and reuse its name | Removal returned `live`. After the kill, lookup by name returned the finished record until the new terminal took the name. The old address still returned `finished` on send. |
| Create an `echo` template and launch `echo` and `/bin/echo` | The bare name ran the template. The absolute path ran the specified program with its argument. |

Both runs ended with an empty `terminal.list` including finished terminals. Only the scratch servers were stopped. No real agent, factory round, desktop window, remote machine, or collector participated. These first two runs did not exercise a real trust dialog, a stream overflow, or crash recovery.

## Additional checks during design

A second probe ran two private Core instances at once. Each had its own endpoint, state, home, and configuration. The following observations affect the design:

- Both instances assigned `t1` to the same name. Their `hello.core.id` values differed. Killing the test launcher on one did not affect the other.
- A worker started with `caller: "t1"`, `no_parent: true`, and `no_notify: true` survived that launcher's exit. Its PID, arguments, and root status still matched. The program received its launch marker through `env`.
- The sequence `idle`, `blocked`, `idle`, `blocked` produced two observed blocks at `turn: 0` with the same `status_ms`. Neither field alone nor the pair identifies every transition.
- Removing the filter label produced a `labels` event. Restoring it produced another with `data.record`. After `terminal.kill`, a fresh subscription still included the finished record with its original PID. The default `terminal.list` did not.
- Pausing the reader during 1,600 label changes produced a `missed` snapshot. The reader could recover the last label value. This exercised the real plain connection, not a simulated overflow.

Both lists, including finished records, were empty before the two private servers stopped. The probe did not run an agent CLI or simulate an operating system crash.

## Factory code affected

- `internal/herdr`, `internal/agents`, and `internal/setup` construct the old commands, allocate panes, and write `state/panes.tsv` before start.
- `actor.go`, `perm.go`, `wait.go`, and `prompt.go` in `internal/cli` use pane identity, select recipients, and decide when to suppress a prompted event. `internal/cli/questions.go` also sends a notification directly.
- `internal/wait` and `internal/serve` wait for any different status and remember change numbers. `internal/serve/lifecycle.go` clears the caller's pane before detaching.
- `internal/round`, `internal/status`, `internal/web`, `internal/closing`, `internal/notify`, `internal/lock`, `internal/spool`, and `internal/telemetry` consume runtime state. Session tracing recognizes the literal command `herdr agent prompt`.
- `SKILL.md`, `README.md`, `references/`, and `assets/factory/` teach direct TUI operations. `tests/`, `internal/herdr/herdrtest`, and `.agents/skills/verify-factory/` currently fake the old CLI. A fake `herdr` alone does not isolate `hc`.
