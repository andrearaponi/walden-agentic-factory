---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-19T16:18:40Z
last_modified: 2026-12-19T16:18:40Z
approved_fingerprint: sha256:0864a0cd9efced774b26e70e29dfc7657ec1d210dff450b9669845ef3316c007
source_requirements_approved_at: 2026-12-19T15:23:59Z
source_requirements_fingerprint: sha256:8716aeef0d7e1b7b5764d5baa41800aa78e8c2c801f6f956f1532cb89b9625af
---

# Feature Design

## Architecture

A round owns launches, not windows. The round folder records which launch belongs to each worker. Core reports what is running now. Only `board/events.jsonl` says who holds a step and whether the step is complete.

Use the public, plain JSON-RPC 2.0 protocol over `hc connect`. One control connection can carry several requests in order. One separate subscription per watching command follows the team. No factory server proxies Core. `wait`, `status`, and the other commands still work independently of `serve`.

The [API observations](api-notes.md) include the release sources and experiments that distinguish a launch, a ready agent, a submitted message, and an observed turn. This design targets Go 1.22 on Linux and macOS.

### What the operator and agents run

Keep `agents up`, `add`, `remove`, `list`, and `kinds`, including the current prefix rules and `--like`. Add two commands in `internal/cli/agents.go`. Both use `Context.caller` and admit the assistant and orchestrator. Both take `--factory` like the other commands.

```text
factory agents send <name> (--text <message> | --control <command>)
factory agents read <name>
```

`--text` submits a work instruction. Use `--control` for one supported literal CLI command. Refuse a slash command passed as work text. Neither option accepts an arbitrary Core address as the recipient. `read` requests the visible screen only. Neither command appends a board event. Missing or conflicting options are usage errors, exit 2. A refused or unconfirmed direct operation exits 1. A command that already appended a board event keeps its original success status and warns instead.

For example, the assistant starts work only after the operator agrees to the plan:

```sh
bin/factory agents up --dry-run
bin/factory agents up
bin/factory agents list
bin/factory agents send orchestrator --text 'Read PLAN.md and start.'
bin/factory agents read reviewer
```

The orchestrator normally uses `assign`, not a second `send`. The assistant uses `send` for hold and resume instructions. The orchestrator uses it to pass on a hold or reset a conversation between items. A person can inspect a verified address with `hc attach --observe <address>` on the indicated Core. Interactive attachment is the person's choice. A person dismisses a dialog, including the usage panel. The factory never sends answer keys. The board remains the place to leave results.

Update `README.md`, `SKILL.md`, `references/interview.md`, `references/agent-clis.md`, `references/running.md`, the plan, roles, and team and environment templates in `assets/factory/`. Update install and issue-reporting guidance that asks for the TUI version. Preserve the existing `serve`, verification, and role instructions. The orchestrator's row names `herdr-core`, not `herdr`. The general Core skill does not grant permission to launch helpers, answer dialogs, or replace `factory wait` with `hc wait`.

Preflight checks `hc --version`, the installed skill and `hc --skill`, the selected CLI executables, their OSC 7501 support, Walden, and git. Do not run a model to check an installation. Use the normal product update and review for customized roles or team rows. `internal/setup/round.go` changes the next steps and checks for legacy registrations **before** copying anything on `--update-scripts`. Stop asking for a tab label. Keep the old `TAB_LABEL` reset on adoption, but do not use it to choose a terminal or layout.

### Package boundaries

| Owner | Responsibility after the change |
| --- | --- |
| `internal/round` | Read and validate the local launch register. Provide atomic writes, the lifecycle lock, and a read-only lookup for attribution. Never contact Core. |
| `internal/herdr` | Own `hc` lookup, process lifetime, protocol types, handshake, target validation, snapshots, and event reduction. Expose typed facts and actions, not a general RPC command. |
| `internal/agents` | Validate the team, prepare argv and settings, start and remove members, publish registrations, and start `serve`. Remove split geometry and tab allocation. |
| `internal/cli` | Resolve the actor, enforce existing role checks, route the two new commands, and retain ownership of log appends and recipient cursor locks. |
| `internal/wait` and `internal/serve` | Consume the same terminal observations. Each retains its own deadlines, reports, and persistence. Neither runs the other. |
| `internal/status`, `internal/web`, `internal/closing` | Read the same classification of live, absent, conflicting, and uncertain launches. Only closing decides whether worktrees can go. |
| `internal/notify` | Deliver operator alerts without a Core dependency. |
| `internal/lock`, `internal/spool`, `internal/telemetry` | Resolve historical and current attribution locally. Only live sampling uses the status reader. |

`round` stays below `herdr`. `herdr` can compare a `round` registration with a Core record without importing `agents`, `status`, `wait`, or `serve`. The fake in `internal/herdr/herdrtest` implements the same connection boundary. It never appears in the production dependency graph.

### The Core connection

Replace the TUI operations of `herdr.Client` rather than implement them on top of fictitious panes. Keep `Env.Herdr` and the existing option and dependency injection points. `Client.Open` returns a checked session. A session owns one `hc connect` child. It provides typed list, get, launch, send, screen, kill, remove, and subscribe operations. Subscription consumes the session. A caller cannot issue another control request on that stream.

1. Resolve `hc` once for the invocation. A command that needs no Core never opens a connection. There is no fallback to `herdr`, `herdr-app`, or a cached terminal list from a different invocation.
2. Start the executable with `connect` as a separate argument. Inherit the selected `HC_SESSION`, `HC_SOCKET`, and XDG settings. Let `hc` choose its endpoint. Do not parse Core's config, read its private state, or initiate server management operations. On Unix a live query can wake Core. Mention this in the guide.
3. Send `hello` with `generation: 1` and `framed: false`. Require a nonempty `core.id`, generation 1, a plain reply, and the methods the operation needs. Live team startup checks the full set before launching anyone: `terminal.list`, `terminal.get`, `terminal.run`, `terminal.send`, `terminal.read`, `terminal.kill`, `terminal.rm`, and `events.subscribe`. Use the server reply, not the version of the executable alone. The supported baseline is 0.1.23. Accept additive fields on compatible releases.
4. Give each request a distinct integer ID. Write one JSON object and newline. Read a complete line and check `jsonrpc`, the matching ID, and exactly one of `result` and `error`. Validate required fields before using a result. A missing or null `terminals` array is not `[]`. Reject duplicate local addresses, duplicate live local names, and malformed identity fields. Drop addresses containing a machine prefix before indexing local names. No call supplies `on` or a remote target.
5. Decode RPC failures by `error.data.kind`. Distinguish a checked `not_found` from EOF, timeout, invalid JSON, and a CLI failure before the handshake. A list failure never becomes a successful empty list. Limit input per line to 16 MiB as a client memory bound. Discard unrelated fields, including `foreground`, nested reports, status messages, and peer configuration. Do not copy raw replies or stderr into diagnostics.

Use `os/exec`, explicit pipes, and one reader per connection. Keep stdin open while subscribed. The owner cancels the child, closes both pipe ends, and joins the reader and `Wait` exactly once, including on decode failure. A reader blocked on handing a message to the consumer also selects on cancellation. Drain or discard stderr independently. Never kill a process group that might include a server or worker. A successful RPC reply remains authoritative if the connector later closes. A missing reply after submission does not prove the operation failed.

Use the existing injected `Now` and `After` functions to cancel contexts. The 10-second identity, status, and delivery budgets include opening the connection and checking the address. They do not restart per RPC. Closing has one 20-second budget for the live check. The readiness window is separate. Core's `send.timeout` only bounds its optional turn wait and cannot enforce the factory deadline.

### Launch identity and local state

Use `state/terminals.json` instead of writing `state/panes.tsv`. The new file has a version, a random round ID, the canonical round folder, the bound `core.id`, and a map keyed by full team name. The first live launch creates it after preflight. Generate round and launch IDs locally with `crypto/rand`, 16 bytes each in hex. They are public correlation values, not credentials. Do not change the archive mark `state/id` or the telemetry round ID.

| Field of a member | Meaning |
| --- | --- |
| `launch`, `role`, `kind` | Fresh launch ID and the row selected for this attempt. |
| `phase` | `reserved` before submission, `bound` after Core identifies the program, `ready` once startup succeeds. This last value records startup, not the current status. |
| `program` | Absolute executable path. Never store the full argument list, prompt, or environment in the register. |
| `address`, `created_ms`, `pid` | Present together after binding. The PID identifies the original program, not its foreground job. Never signal it directly. |
| `verified_ms` | Last confirmed ownership at a lifecycle write. This bounds historical attribution when a finished record has already expired. |

Keep only the name, role, kind, address, launch ID, and time interval of retired launches in a separate `past` list in the file. This list supports late session exports and distinguishes old uses of a name. It grants no authority, does not count as registrations for `close`, and never supplies a control target. It is local round metadata, not an export queue.

Strictly decode the local format. Reject unsupported versions, duplicate keys or addresses, invalid phase combinations, incomplete bindings, and trailing JSON. A copied register whose canonical folder differs cannot control the original team. Missing state before the first launch is empty. An unreadable or malformed existing file is not empty. Non-comment TUI rows or an unreadable legacy file prevent team changes and worktree removal. Never reinterpret a pane as an address. Historical session readers can still read the old mapping without asking the TUI.

Use a nonblocking exclusive `flock` on the open round directory for live `up`, `add`, and `remove`. It survives file replacement, needs no new file for a rejected call, and is independent of `state/events.lock`. Read the team and register under this lock. `close --remove-merged` takes the same lock from the live check through the last possible deletion. On contention a team edit refuses and closing preserves all worktrees. Release the lock before launching `serve`. Read-only commands never take this lock. Use local filesystems that support the existing flock and rename rules.

Write the register through a mode `0600` temporary file in `state/`. Sync, close, rename, and sync the containing directory. Do not submit a launch if its reservation did not persist. No registration change rewrites the board. No Core call runs under the board log lock.

### Preflight and startup

`internal/agents/team.go` and `kinds.go` keep their row parsing, argument boundaries, placeholder substitution, role options, and skill restrictions. Build a plan for every selected row before any Core call. Prepare Claude settings bytes in memory. Reject empty selections and address-shaped names in addition to the existing checks. Core 0.1.23 reserves `^t[1-9][0-9bcdfghjkmnpqrstvwxyz]*$`, not every word starting with `t`.

In a plain shell the dry run is offline. It shows the name, working folder, and shell-quoted argument vector for display, with names marked unchecked. Inside Core it checks local live names and refuses conflicts without launching anything. The live command always checks again. Resolve each actual program to an absolute executable before a live launch. A preview on a machine without the agent CLI shows the unresolved program rather than claiming it was found. No shell evaluates the preview.

Use one unfiltered `terminal.list` for the batch preflight so a missing round label cannot hide a name conflict. Include finished records when reconciling earlier attempts. Only local `live` names conflict. An already running member gets the existing advice to use `agents add` for missing workers. A foreign conflict identifies the name and address and suggests changing the prefix. A confirmed dead binding may be replaced. An uncertain binding may not.

For each enabled row in file order, or the single target of `add`:

1. Prepare the settings file if needed. Open an event connection to the same Core and subscribe by the fresh launch label **before** `terminal.run`. The initial match set must be empty. This catches a program that reports a block and then changes status before `run` returns.
2. Build one `terminal.run` request with the full name, absolute `cwd`, and `argv` beginning with the absolute executable. A path avoids the template lookup that a bare `pi` or `claude` can trigger. Omit `line`, `caller`, and `parent`. Set `wait: false`, `no_parent: true`, `no_notify: true`, `keep: false`, and `rm: false`.
3. Include `factory.round` and `factory.launch` in that request's `labels` and `FACTORY_LAUNCH_ID` in its `env`. These must be present at creation, not added later. Core supplies `HC_TERMINAL_ID` and `HC_TERMINAL_SOCKET`. Forward an explicitly selected `CLAUDE_CONFIG_DIR` for Claude when needed for the validated settings. Do not copy the caller's environment wholesale. Persist `reserved`, start the 180-second clock, then submit the request once.
4. Validate the response against the reservation. Require the expected name, labels, folder, program, and local address. Record the address, creation time, and positive root PID as `bound` before any input. `state: live` alone does not prove readiness. Do not take `first_message` from an ordinary program launch as a role acknowledgement.
5. Consume the ordered observations for this launch. A root `blocked` or `error` before readiness, a confirmed exit, a broken stream, or expiry ends the attempt with exit 1. An absent status, child report, or `working` is not readiness. On `idle` or `done`, recheck the bound record before acting. If a role argument was absent, submit the existing fallback once and require `started: true`. Never resend an uncertain fallback. Close the startup subscription on every path.
6. Persist `ready`. For a revived or cloned row, atomically publish the prepared `team.tsv` **last**. A worker gains its role only when a ready registration and an enabled row agree on name, role, and kind. A failed team write leaves the original row and a visible, removable launch, not an authorized worker. A successful `up` does not edit the team.
7. Print a success line and emit the existing optional lifecycle record. On a failed attempt, report the name, known address, and safe cause. Keep earlier members and stop the batch. Do not start a new watcher on failure.

A positive rejection before creation, such as `name_taken`, releases the reservation without adopting the winner. On a lost reply, ambiguous spawn error, or failed bind write, retain the reservation. A later list can identify a candidate only by the same Core, both labels, full name, folder, and program.

`agents list` reports unresolved launches, including failed clones that have no team row. Listing never edits the register. `agents remove` may finish binding a unique confirmed candidate under the lock for cleanup, not for dispatch. Once removal has retired the launch, the assistant can retry `add` with the original arguments. No match after a lost reply is not proof that a late spawn is impossible. Leave the reservation in place and report the launch ID for investigation. Neither `up` nor `--force` bypasses uncertainty.

After complete `up`, print the list and call the existing `bin/factory serve --detach --factory <folder>` once, even without telemetry. Keep the 30-second launch bound and warning on failure. `serve` still checks the caller before detaching. In `internal/serve/lifecycle.go` strip `HC_TERMINAL_ID`, `HC_TERMINAL_SOCKET`, and `FACTORY_LAUNCH_ID` from the detached child, not the Core selection or the operator's telemetry settings. Every subscription checks the registered `core.id`, including an existing watcher that started before the team. A wrong Core produces a warning and no terminal observations, never a second watcher.

### Callers and control targets

Use two separate questions. Who issued the factory command? Which terminal, if any, may receive that action?

`internal/cli/actor.go` resolves the caller once per role-checked command, before an append, Walden approval, cursor read, or `serve` action. Ignore the old TUI variables. A caller with no worker marker and no terminal identity is the assistant. `HC_SESSION` alone is not a worker identity.

Inside Core, check the caller's local address with `terminal.get` on its originating Core. For the identity check only, pass `HC_TERMINAL_SOCKET` as `HC_SOCKET` to the connector child. Never modify the parent's selection. Compare the origin's `hello.core.id` with the selected Core before any targeted operation. Refuse conflicting endpoint selections, partial identities, timeouts, and mismatched Core IDs. A worker must present the launch marker and match the registered address, live program, labels, and enabled row. Check any worker identity on a live team change after static validation. Do not turn the role listings for the existing lifecycle commands into new role restrictions. A missing marker on a labeled or registered worker is a refusal. Only a confirmed live terminal with no worker marker, no factory labels, and no corresponding registration is an ordinary assistant terminal. An incomplete launch never falls back to assistant. `perm.go` can suggest role help from local facts without granting authority. Keep offline commands and their help free of identity RPCs.

For a target, expand the team prefix once. Read the registration, check `hello.core.id`, then get the **address**, not the name. Verify name, labels, launch folder, executable, creation time, and root PID on the same connection as the action. A kept or recovering terminal, different program, or inconsistent record is not controllable. Do not compare the foreground PID with the root PID. Inspect and remove can use a bound launch that failed startup. Work and control messages require successful startup and an enabled matching row. Check the registration again before submission. Do not resolve a disappeared address by name.

`agents remove` validates the team and the requested registration before acting. It refuses `working` without `--force`. For a verified live target, call `terminal.kill` once. Require a matching finished record or confirmed absence, not merely a successful write to the connector. Call `terminal.rm` only for an owned finished record and check the returned `removed` address. If a name now belongs to another terminal, warn and leave that terminal alone. An unconfirmed stop leaves both files intact. Once absence is confirmed, disable the matching row first and retire the registration last. If the last write fails, repeating removal can finish the local change without killing a namesake.

### Delivery and screen reads

`internal/cli/prompt.go` keeps its existing order: finish the append, take the recipient cursor lock, check for a running wait, submit if needed, record the prompted sequence numbers, and release. Preserve the current bounded lock failure behavior. A running wait receives the event from the board, not through the terminal. The new `send` command uses the same checked target path but never records a prompted event. Only a valid work reply with `started: true` lets `deliver` call `Store.AddPrompted`. If recording fails, keep the existing warning that the event may appear again.

| Request | When to send | What counts as success |
| --- | --- | --- |
| Initial role fallback | Bound launch after its first ready report | A valid submission reply with `started: true`. |
| Work or instructions | Ready launch with current `idle`, `done`, or `working` status. A hold can reach a working agent. | A valid submission reply with `started: true`. This can reflect work already in progress. |
| `--control` | Current `idle` or `done`. Accept `/new` and `/name <full name>` for pi, `/clear` and `/usage` for Claude Code. | Successful literal submission. A control need not start a model turn. |
| `read` | Verified live program, including a blocked or starting one | `terminal.read` with `lines: 0`. Print the screen and mark `complete: false` explicitly. No scroll or key input. |

Use `terminal.send` with `wait: false`, no `force`, and no `caller`. Core otherwise wraps some messages in `<hc>` tags. For `idle` or `working`, pass that exact `if` condition. Core does not accept `if: done`. For `done`, use a fresh check and omit `if`. Never force or retry a refusal. A work reply with missing, null, or false `started`, a lost reply, or a timeout leaves the event available in `wait` and `inbox`. Warn with the recipient and a way to inspect the board. Never claim that the work is complete. Keep existing self-prompt and approval exceptions.

### A shared observation model for wait and serve

Replace `AgentGet` followed by repeated `AgentWait` calls with one `events.subscribe` stream per watching invocation, filtered by `factory.round`. Startup uses a separate, short-lived launch filter. `terminal.wait` would return immediately for an idle worker and cannot select the next arbitrary state. The factory still checks its **local** board, registrations, and timers. It does not poll Core for worker status.

The connector reads newline-delimited notifications. One consumer owns a map by local address and applies observations in order. Keep only the facts needed for identity and status. Never hand a mutable map to the telemetry goroutine.

| Input | Effect |
| --- | --- |
| Subscription reply | Replace the map with the verified local records at `seq`. The snapshot can include finished records. |
| `created` | Add or replace the record. A matching label alone never enables a worker. |
| `status` | Replace the root state and its available timestamp. A null or unrecognized root is `unknown`. Ignore nested reports for readiness and work. |
| `turn` | Update the turn counter. Do not report the same transition again. |
| `finished`, `removed`, `lost`, `restarted` | End observation of the original program. Report a single loss. A replacement at the old address cannot inherit its role or timers. |
| `labels`, `keep` | Recheck eligibility. Remove a record that leaves the filter. Use `data.record` when it joins. A conflicting identity suspends control. |
| `heartbeat` | Refresh liveness only. Never advance the applied event sequence or change a timer for free work. |
| `missed` | Replace the entire map at the supplied sequence. Reconcile current launches. Drop queued events at or below that sequence. |

Apply only newer events within one connection. Filtered sequences can have gaps. A fresh subscription starts with its own snapshot, never the previous process's sequence. Ignore unrelated display facts. Reject malformed envelopes and incomplete snapshots rather than manufacturing exits. A bad, identifiable member record can be isolated to that launch. EOF, protocol failure, or 45 seconds without a complete notification after subscription invalidates the stream. Core normally sends a heartbeat every 15 seconds when quiet.

`internal/wait/run.go` keeps the existing role selection, one running mark per actor, and the current set of other registered workers at entry. Start the stream asynchronously. Do not wait for the handshake before checking the log. Preserve the 200 ms log bound, signal exit codes, deadline, final locked re-read, cursor advancement after successful output, and status line. A worker wait that watches no peers and `inbox` open no subscription. A status change alone is not a board event.

`internal/serve/run.go` reconciles the local register on the existing log tick and before issuing a stall alert. Start the stream when there is a team to follow. Keep a matching `created` record that arrives before the registration is complete. If an active registration appears before its `created` event, keep it pending, not gone. The initial snapshot settles registrations already published before the subscription request. For a later registration absent from the cache, wait for the corresponding fact or a replacement snapshot. Never start a polling retry. A removed or changed launch clears its free spell and cannot receive a late alert. A stale or unreadable register suspends agent alerts, not the log watch.

Feed both consumers the same ordered observations. Share the transition rules, not the existing `wait` and `serve` cursor files. Replace the TUI change number with the launch ID, last observed root word, turn, optional `status_ms`, and a local occurrence counter. The design probe saw `blocked`, `idle`, `blocked` within one millisecond at turn zero. Count each **observed** entry into a block, error, or loss. Do not deduplicate by timestamp or turn alone.

- After `working` ends, account for the turn increment on the status transition. Reconcile the following `turn` event with that value rather than incrementing twice. This also works when a wait returns before the `turn` event.
- Keep a free spell on repeated observations and on `done` followed by `idle` without intervening work. Start another on `idle` followed by `done`, a new launch, or evidence of intervening activity. Non-free status clears the spell. Keep the current per-assignment, no-wait, hold, and resume rules.
- On a new snapshot, compare launch, state, turn, and available status time to the last observation. Retain reports for an unchanged occurrence. A fresh observation after another state can start a new occurrence even when all numeric fields repeat. Do not reconstruct transitions that Core did not deliver.
- Persist the observation fields in each actor's `.watch` and `state/serve-watch.json`. Version the changed watch payloads. When loading older state, retain valid question, merge, and resume data. Discard pane-based observations. Keep the existing corrupt-state warning and atomic replacement behavior. Do not change board sequence numbers or prompted cursors.

A watch failure warns once and clears the affected live observations, including the snapshot used for live sampling. Do not reconnect for the same launch in the same invocation. A new invocation may subscribe again. `serve` may subscribe for newly added launches after a failure, excluding previously suspended IDs. Keep export, question and merge checks, wait deadlines, and other healthy observations independent. Process a bounded batch of fact changes before checking cancellation and the log so a busy stream cannot starve either. On exit, cancel and join the reader and connector before releasing the running mark or service lock.

### Views, alerts, and closing

Use one projection for `agents list`, `internal/status`, `internal/web`, and live samples. An ordinary status read uses one local view of `terminal.list` and the current register. `serve` passes an immutable snapshot of its latest observations through `lifecycle.LiveSampleOptions` to the same status reader. This avoids a second periodic Core status query. Standalone live samples retain their own bounded read. Export-only and offline commands never query Core.

- `agents list` prints `NAME ROLE KIND TERMINAL STATE` in team order, including disabled rows. Distinguish `off`, `not running`, `unknown`, unavailable `?`, and a name held by another terminal. Show incomplete launches as recovery cases rather than normal team members.
- Keep all 13 top-level keys of format 1. `herdr` indicates usable Core data. `taken_by_pane` remains a compatibility key for the conflicting address, never a control target. A namesake is `not running` for this round. An invalid register, wrong Core, failed list, or timeout gives `herdr: false` and `?`, not a false idle-team warning. Report `blocked` and `error` under Attention without copying screen text. Keep the browser read-only.
- Replace the special notification in `internal/cli/questions.go` with the same local path as `notify`, `serve`, and lock alerts. The round prefix and question number appear once. Remove the extra manual alert for that question from the roles. Preserve the later age alert. `internal/notify` logs before delivery, tries `osascript` and then `notify-send` with separate arguments, and falls back to the bell. Honor `FACTORY_NOTIFY_SILENT=1`. Keep the summary on explicit `notify` only. No notification is a prompt or a Core parent note.
- In `internal/closing/worktrees.go`, replace the current early success on a failed pane-file read. With a valid empty register, skip Core. Otherwise make one bounded identity and list check. Preserve worktrees on any live, reserved, mismatched, legacy, unreadable, or uncertain launch. A checked finished or absent address can clear the guard, even if the name was reused. Reuse this result for `internal/closing/telemetry.go` and its Claude cost warning. All existing git, lock, previous-list, and operator confirmation checks still apply. `close` stops the round's watcher, never Core or a team member.

### Attribution and privacy

Keep `agent.pane` and `notify.channel` for existing readers. For Core launches the former holds the terminal address if known. A failed start before binding has none. New notification records use `desktop` or `bell` under the existing silent-mode convention. Historical `herdr` channel values remain readable.

`internal/lock` matches `HC_TERMINAL_ID` and `FACTORY_LAUNCH_ID` locally before writing the existing `pane` journal file. Only a registered same-round worker gets attribution. Preserve the write before `owner`. Resolve the first holder when contention is observed, after checking the real round root, not against a replacement worker after release. A foreign root yields `lock.holder.other_factory` only. Keep the lock protocol independent of Core availability. Skip the telemetry lookup when disabled.

`internal/telemetry/sessions` reads the current and retired intervals once per export pass. Use Core's `created_ms` as the lower bound. End an interval at the verified finish time, or at the last confirmed ownership if the precise end is lost. Omit uncertain attribution rather than extending it into a namesake's session. Use the receiving session's first timestamp and the agent name to distinguish launches. Legacy-only rounds retain the old pane lookup.

In `commands.go` classify the effective executable `hc`, `herdr-core`, or `herdr` and the new `factory agents send` and `read` operations under `herdr`. Preserve `CommandKind` precedence. Parse actual simple commands at `Program`, not occurrences of words in arguments. Recognize work dispatches by `agents send --text`, local `hc send` and its executable alias, and historical `herdr agent prompt`. Resolve options, short names, and literal addresses only when unambiguous. Controls, reads, remote targets, failed calls, and compaction summaries do not create links. Do not infer a send from an assignment alone.

Preserve the existing pending-call and dispatch tuple shapes. A Core target can be distinguished from a legacy name with an internal `hc:` prefix. At tool completion resolve the target to the unique launch for the call interval. Keep the launch identity in the local dispatch key. At session close require the same launch and the existing inclusive prompt-time window, including queued prompt timestamps. Use the current digest tie-break and link deduplication. No match is safer than guessing across a name reuse. `tools` uses the same classifier. `costs`, `tools`, and `rework` remain offline.

Allowlist diagnostic fields: method, stable error kind, local agent name, verified address, and short factory-authored cause. Do not add screens, input drafts, `env`, raw JSON, or connector stderr to spools, alert bodies, or telemetry attributes, even under full capture. Only an explicit screen read prints the screen. This does not change the existing opt-in policy for user-requested full session content. Never put a Core selector, launch marker, or raw program arguments into new metric dimensions.

## Options Considered

| Alternative | Decision |
| --- | --- |
| Replace each `herdr` subprocess with an `hc` verb | Reject. There is no pane allocation or wait for an arbitrary next status. Separate command invocations cannot bind a check and action to the same connection. CLI sends can tag control text. |
| Connect directly to the Unix socket | Reject. The factory would have to duplicate endpoint discovery, wakeup, and platform behavior. The public `hc connect` bridge already carries the same protocol. |
| Make `herdr-app` manage a tab per round | Reject. A graphical session would again be a launch prerequisite. A person can attach to a terminal without the app. |
| Let `serve` own all Core access | Reject. Dispatch, identity, and `wait` must still work when `serve` is absent. A local service API would add a second protocol and a startup dependency. |
| Keep `panes.tsv` and put a terminal ID in its second column | Reject. It cannot represent an unconfirmed launch, bind a Core, or prevent old tools from mistaking a terminal for a pane. |
| Subscribe once per agent | Reject for steady-state watches. One round stream gives an atomic initial view, independent of team size. A broken stream affects the whole subscribed set. |

## Simplicity And Elegance Review

The simplest candidate was a list of names and addresses plus calls to `hc send`. Two isolated cores both assigned `t1` to the same name. One reused a finished name. That candidate cannot protect another round or account for a lost launch reply.

The chosen design adds one versioned register, one Core client, and one event reducer. A reservation is also the recovery record. No launch queue, automatic retry service, second team file, or terminal emulator is needed. The two new CLI commands keep the identity check out of prompts and shell snippets. The round already owns its board, cursor locks, context resets, and notification policy. Core does not need copies of them.

Keep the transition rules shared but the consequences separate. Only `wait` advances its actor's cursor. Only `serve` persists age alerts. Only `agents` changes team membership. Historical compatibility is read-only except for the existing lock and telemetry field names.

## Failure Modes And Tradeoffs

| Failure or race | Containment and tradeoff |
| --- | --- |
| A caller dies before or after `terminal.run` | A reservation may survive even if no program started. No automatic second attempt. The API has no idempotency key or way to prove a request never arrived. An unresolved launch can require operator investigation. |
| A reply is lost after Core typed the text | No automatic resend or prompted mark. The recipient can see the board event later. The factory favors a recoverable event over silent loss. It cannot promise exactly-once delivery across a crash. |
| The program changes state between a check and an action | Use the same verified connection and address. Use `if` where supported. Core refuses a blocked send at input time. It provides neither `if: done` nor conditional kill. Preflight is the last observable status for those operations, not an atomic guarantee against a concurrent external change. |
| A person changes labels or enables recovery | Stop trusting inconsistent facts. Never use the former agent's role to send work to a recovery shell. An operator may have to resolve the changed terminal outside the factory. |
| The board or team changes while a worker starts | Only a matching enabled row plus a completed launch grants the role. A failure can leave a bound worker to inspect and remove. No compensating shutdown of the rest of the team. |
| A stream misses transitions or a watcher restarts | A snapshot restores present facts, not all history. Two unobserved transitions that end with identical facts cannot be distinguished. Observed transitions remain distinct even when timestamps collide. |
| The operator selects another Core, or Core state is wiped | Refuse control and retain worktrees. Do not move an active round to another Core based on names. A new round can use the new instance. |
| A local notifier or collector fails | Preserve the board, the existing local log and notification deduplication, and the original command result. No terminal receives synthetic operator input. |
| A historical proof requires removed code | Review a replacement proof for its surviving obligations before removing the code. Do not preserve dead branches, insert matching comments, or weaken an assertion to satisfy a source search. |

## Verification Plan

### Evidence available before implementation

The [design probe](api-notes.md#additional-checks-during-design) tested two private Core instances, loss of the launcher, two blocks at the same turn and millisecond, label changes, finished snapshots, and a real `missed` notification. An independent local check verified that a directory flock excludes another process and releases on close on macOS. These observations test the external assumptions. They are not evidence that the new factory works.

### Controls and independent checks

Use `internal/clocktest.Clock` and the existing `Now`, `After`, signal, notifier, and `StartServe` injection points. Go 1.22 does not require a new clock library. Use a temporary round with real file reads and renames. Inject a failing register commit at the publish boundary for the otherwise hard-to-provoke error after a successful spawn. The fake Core exposes barriers before a reply and before delivery of a notification. Drive both orders of every competing pair. Do not sleep to choose an order.

Use two independent checks of the protocol. Feed sanitized literal 0.1.23 JSON lines into the production connector through a local test executable. Assert the outgoing wire objects against the public schema examples, not a second serialization of the client's Go structs. Use a stateful `herdrtest` fake for behavior tests. Its effects are observable as calls, accepted input, and terminal records. It must not reuse production ownership or transition decisions.

The following scenarios specify the minimum observations. In-process checks run with each affected package. Process checks run at integration because only the compiled CLI can expose inherited environments, cancellation, and surviving children.

| Criteria | Stimulus | Independent observation and pass condition |
| --- | --- | --- |
| `R1.AC1`, `R1.AC2` | Initialize a scratch product and round. Drive the documented commands from a shell and an ordinary Core terminal with misleading TUI variables. | Generated instructions and team rows use Core. Only the fake `hc connect` receives requests. The same team starts without a window. |
| `R1.AC3`, `R1.AC4` | Put a bad last row, reserved names, a missing skill, and quoted arguments into separate teams. Preview offline and inside Core. | Compare paths, bytes, and modification times. An invalid plan never contacts Core. A valid preview shows argument boundaries and the actual name-check result, with zero launch or serve calls. |
| `R1.AC5`, `R1.AC6` | Remove the connector, reject the handshake, corrupt or delay a list, then try live changes and a binary refresh with TUI rows. | The original binary and team are unchanged. The error names the cause. No terminal mutation occurs. |
| `R2.AC1`, `R2.AC2` | Present a local conflict in the last row, a finished and a remote namesake, and a mixed team with a colliding template. | Zero partial launches on preflight conflict. Otherwise the transcript shows exactly the selected rows in order, absolute programs, literal argument values, and correct per-CLI options. |
| `R2.AC3`, `R2.AC4` | End a launcher. Pause the first prompt and inspect the round from a second process. | The child has no parent dependency or notes. The persisted identity matches the response before the first input. |
| `R2.AC5`, `R2.AC6` | Emit early status before the run reply and after it. Supply silent, blocked, failed, and ready programs, with and without role options. | Zero early input, exactly one required fallback, exit 1 on a failed start, and no new watcher. Advance the clock just before and at 180 seconds. |
| `R2.AC7`, `R2.AC8` | Race two starts. Lose a reply after creation, fail the binding write, and repeat `add --like` with a reused name. | Count at most one owned program. A foreign winner stays untouched. The original `team.tsv` survives failures. A successful clone changes only the intended row. |
| `R2.AC9` | Run a compiled `up` with and without an existing watcher and telemetry. Make detached startup fail separately. | Check output order, selection, worker identity removal, one service PID and lock, and a nonfatal warning with a live team. |
| `R3.AC1`, `R3.AC2`, `R3.AC3` | Use a registered worker, a shell, an ordinary terminal, a pending worker, another core's `t1`, and an unreachable identity check. | Read event actors, role help, approval calls, and cursor files. No refusal appends, approves, controls `serve`, or consumes a cursor. Check the 10-second bound. |
| `R3.AC4`, `R3.AC5` | Change exactly one identity fact, substitute a recovery shell, and try a working target without force. | The targeted read, send, kill, and remove transcripts are empty for unverified targets. A working target is not stopped without force. |
| `R3.AC6`, `R3.AC7` | Remove idle, forced, already finished, absent, and reassigned names. Lose the kill reply. | Only the verified address is stopped. `rm` follows confirmed finish. Failed confirmation retains both files. Repeating a partial retirement leaves the namesake alive. |
| `R4.AC1`, `R4.AC2`, `R4.AC3` | Interleave a running wait with an append. Inject blocked, error, silent, `started: false`, missing `started`, lost, and late replies. | Check the log is unlocked at submission. Inspect the exact receiver input and the next inbox. Suppress only confirmed sends. No timeout rolls back the event or causes another send. |
| `R4.AC4`, `R4.AC5`, `R4.AC6` | Use a reporting sender, all four controls, an incomplete screen, a working holder, and a replaced orchestrator. | The receiver gets literal slash commands. Screens use zero history and no keys. Instructions target only the current launch. No board append occurs. |
| `R5.AC1`, `R5.AC2` | Hold an idle stream open. Emit repeated snapshots and two blocks separated by idle with equal turn and timestamp. Emit error and finish. | One subscription per watching invocation, none for inbox. No steady-state status calls. Count one report per observed occurrence and none for a normal idle turn. |
| `R5.AC3`, `R5.AC4` | Drive both registration and event orders, replacement, a late event, a heartbeat, `done` then `idle`, the reverse, and resume. | Compare report and alert times to the injected clock and assignment numbers. Worker replacement resets the spell. An old launch produces no new alert. |
| `R5.AC5`, `R5.AC6` | Deliver `missed`, an older event, and a new stream with lower sequence numbers. Cut the stream or fail one member. | Snapshot state wins. No duplicate notification or stale stall. A pending board event still wakes a wait within its 200 ms clock bound. Questions, merges, and enabled export still run. |
| `R5.AC7` | End compiled waits and the service during handshake, blocked read, active delivery, and idle periods. Race signals against child exit in both orders. | Check exit codes, recorded connector PIDs, released locks, and surviving team records. Repeat under the race detector and load. |
| `R6.AC1`, `R6.AC2`, `R6.AC3` | Inject mixed live states, a name conflict, disconnect, bad JSON, and a 10-second timeout. | Compare the table, format 1 keys and values, HTML, and `factory.agents` points to the fixture. Pending board entries remain visible. |
| `R6.AC4` | Ask one blocking question, then advance to the age limit with successful, failed, and silent fake notifiers. | Check the immediate alert and later age alert separately. Inspect local log, bell, channel, and empty terminal-input transcript. |
| `R6.AC5`, `R6.AC6` | Close a prepared local git worktree with live, pending, malformed, wrong-core, legacy, absent, and empty registrations. | Only proven absence allows the existing removal checks. Check the 20-second deadline, at most one list, Claude warning, stopped watcher, and zero Core shutdown or kill calls. |
| `R7.AC1`, `R7.AC2`, `R7.AC3` | Replay pi and Claude sessions across name reuse. Include mixed shell commands, quoted mentions, matching and nonmatching prompts, and contended locks. | Check exact `agent.pane`, holder, kind, span IDs, and link counts in the spool and loopback collector. Compare against hand-built time intervals and historical fixtures. |
| `R7.AC4` | Remove both runtimes from the report environment. | The same historical and current fixtures give the expected cost, tool, and rework totals offline. |
| `R7.AC5` | Run `verify-factory` with misleading ambient endpoints and fake programs. Exercise lifecycle, hand-off, watch failure, and cleanup. | The scratch call log proves the selected endpoint. No external sentinel runs. Only scratch locks and loopback destinations are used. No child survives cleanup. |
| `R7.AC6`, `R7.AC7` | Run a disabled round. Seed distinct markers only in Core screens, drafts, environment, and error payloads in both capture modes. | Disabled operation creates no telemetry files or requests. No diagnostic record or exported diagnostic contains a marker. |

### Test isolation and previous proof contracts

Update `tests/lib.sh`, `tests/formats.test.sh`, the process fixtures in Go, and `.agents/skills/verify-factory/` **before** switching the production default. Use a stateful fake `hc connect` first on `PATH` and non-executing `pi` and `claude` stand-ins for executable discovery. Clear inherited `HC_*`, worker markers, TUI variables, and telemetry settings. Set a private home, XDG paths, Core endpoint, session, and lock directory. Never let a missing fake fall through to the installed client. `doctor` checks the selected executable. `exec --as` supplies the registered launch identity. Cleanup checks exact child identities. The default suite starts no real Core, agent, notifier, or external collector.

Migrate the help expectations for changed TUI language explicitly. Keep the original `internal/cli/testdata/0.6.0` reference. Check a narrow list of reviewed wording differences and compare all unaffected command and role entries as before. Test the new commands independently through the registration and role tables.

Walden 0.21 recognizes all 102 incoming links across 13 earlier specifications: 43 supersessions and 59 qualifications. No complete leaf in that set is marked superseded. A mixed leaf still runs. In particular:

- `factory-serve` tasks 9 and 10 search for `pendingStartup` and the old `agentAnswer` channel. Task 11 mutates three exact branches of the former implementation. It also names the still-current `NFR2`. Replace the obsolete checks in a separately reviewed task revision. Retain the shutdown and race checks. In a disposable copy, show that losing the early creation, accepting a stale snapshot, or inheriting a former launch's spell each fails its intended assertion.
- `factory-agents` tasks 1, 2, and 6 require pane-specific files or geometry tests as well as live validation and portability checks. Review replacement selectors and file checks against the Core boundary. Inventory other mixed selectors, including notification, status, and wait proofs, before removing the corresponding tests. Keep checks of behavior that survives the migration.

This design does not edit or approve those earlier plans. Their proof changes need review before the affected code can replace them. Do not use empty compatibility files, vacuous test selections, stale evidence, or automatic retirement.

At integration, run the repository-wide clock guards, formatting, vet, Go tests with the race detector, lint, and both shell-suite environments from the constitution. Report a missing tool in a restricted environment rather than silently widening its path. Verify the affected Walden features and inspect the resulting evidence on the integrated tree. Keep executable proof commands and their expected markers in the task plan.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | Workflow, setup guard, static plan, and handshake. Verify generated files, offline previews, and refusals before mutation. |
| `R2` | Launch register, startup subscription, role delivery, and `launchServe`. Check both startup orders, failed persistence, and the detached watcher. |
| `R3` | Caller and target validation plus confirmed removal. Cross two Core instances, reused names, and partial launches. |
| `R4` | `Context.deliver`, checked `send` and `read`, and existing cursors. Compare receiver input and the next inbox. |
| `R5` | Event reducer, per-launch occurrences, and independent wait and service loops. Drive lost events, restarts, deadlines, and cancellation. |
| `R6` | Shared projection, local notifications, and guarded closing. Compare all views and inspect real temporary worktree survival. |
| `R7` | Local attribution, command parsing, session links, and isolated verification. Compare legacy fixtures and new records without live agents. |
| `NFR1` | A matched launch on one Core, not a name or PID. Negative target tests assert zero control calls. |
| `NFR2` | End-to-end time budgets and asynchronous watches. Measure the board wakeup and cancellation paths with controlled time. |
| `NFR3` | Injected clocks, barriers, private directories, and independent wire fixtures. Force competing orders under `-race`. |
| `NFR4` | Diagnostic allowlist, disabled path, and marker checks in the spool and collector. |
| `C1` | Protocol generation 1, release fixtures, and typed status facts. No screen-based readiness or private server state. |
| `C2` | `internal/herdr` is the only runtime connection boundary. Check dependencies, builds, and portability on both supported systems. |
| `C3` | Existing event log, role policy, and team columns. Verify no direct terminal action appends or completes a step. |
