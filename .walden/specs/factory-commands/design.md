---
walden_schema_version: v1alpha1
status: in-review
approved_at: 
last_modified: 2026-12-07T19:58:56Z
approved_fingerprint: 
source_requirements_approved_at: 
source_requirements_fingerprint: 
---

# Feature Design

## Architecture

This feature adds the commands of the Introduction to the binary of `event-log`. It follows the approved design of `event-log` (`C1`): the commands are rows of its table in `internal/cli`, each event goes through `eventlog.Log.Append`, and the state comes from `board.Fold`. It adds three packages, one per outside program (`C2`, `NFR1`):

| Path | What it holds | Imports |
| --- | --- | --- |
| `internal/herdr` | `Client`, the interface of the three Herdr calls; `CLI`, the implementation on the `herdr` command line | standard library |
| `internal/herdr/herdrtest` | `Fake`, a `Client` for the tests: it records each call, and can fail, never answer, or run a function of the test when called | `internal/herdr` |
| `internal/walden` | `Client`, the interface of `walden status` and `walden review approve`; `CLI`, on the `walden` command line | standard library |
| `internal/walden/waldentest` | `Fake`, a `Client` that behaves as Walden v0.16.1 (`NFR2`) | `internal/walden` |
| `internal/git` | the git calls of the commands, on the `git` command line: `Resolve`, `Head`, `TopLevel`, `Show`, `Tree`, `Parents`, `MergeTree` | standard library |
| `internal/cli` | the twenty commands, the actor, the table of who may run what, the text options, the commit options, the prompts, `show` and `help` | `internal/board`, `internal/eventlog`, the three packages above |

Git has no fake: the tests make real repositories in `t.TempDir()` (`NFR2`). The real `herdr` and `walden` are never run by a test of `internal/cli`.

### What this feature adds to `internal/cli` of `event-log`

`cli.Env` gets three fields. `Main` fills each one left nil with the real value, so `cmd/factory` does not change:

```go
type Env struct {
	// ... the fields of event-log: Args, Stdout, Stderr, Stdin, Exe, Now
	Herdr  herdr.Client                         // nil: herdr.CLI{}
	Walden walden.Client                        // nil: walden.CLI{}
	After  func(time.Duration) <-chan time.Time // nil: time.After
}
```

`After` is the clock of the time limits of `R1.AC7`, `R10.AC7` and `R8.AC14`: a call to Herdr or to Walden runs in a goroutine, and the command waits on its result and on `After(limit)`. When `After` fires first, the command cancels the call's `context.Context`, which kills the child process (`exec.CommandContext`), and goes on as the criterion says. A test passes an `After` that records the limit it is asked for and returns a channel that the test closes: no test waits for 10 or 30 seconds.

`cli` gets one more kind of error, `Wrong(format, args...)`, for a wrong call found by `Run` after the flags are parsed (`R1.AC5`, `R4.AC9`, `R4.AC13`, `R4.AC16`, `R5.AC4`, `R9.AC6`, `R11.AC8`, `R13.AC1`). `Main` prints it on standard error with the usage line, and returns 2, as it does for a parse error (`event-log` R10.AC2). A refusal is `Refuse` of `event-log`, with one more argument: the command to run instead (`R12.AC2`).

Every command that appends goes through one function of `internal/cli`:

```go
func (c *Context) append(ev board.Event) (board.Event, error)
```

It calls `c.log.Append(ev, nil)`. `c.log` is an unexported interface with the one method `Append` of `eventlog.Log`; `Main` sets it to the `eventlog.Log` of the factory folder, and an unexported test hook of the package wraps it, so that a test can make the second append of a call fail (`R12.AC5`). The follow-up is nil here: item C passes its views in this function.

### The actor

`actor.go` reads two files of the factory folder at each call, with no cache:

- `team.tsv`: a row is a line that does not start with `#`, split on TAB; the name is column 1 and the role column 2 (`C3`). A missing file has no rows.
- `state/panes.tsv`: name, pane, tab, split on TAB. A missing file has no rows.

`resolveActor` runs only for a command that appends; `show` and `help` do not need it (`R2.AC6`):

1. `HERDR_PANE_ID` empty or unset: the actor is `assistant` (`R1.AC2`).
2. A row of `state/panes.tsv` has the pane in column 2: the actor is its name (`R1.AC1`). Herdr is not asked.
3. Otherwise the command asks Herdr `agent list`, with a limit of 10 seconds on `Env.After` (`R1.AC7`). An agent whose `pane_id` is the pane and whose `name` is not empty makes it a foreign pane: the call is refused, and the message names that agent and `state/panes.tsv` (`R1.AC6`). No such agent, a Herdr that fails, is missing, or does not answer in time: the actor is `assistant` (`R1.AC2`, `NFR5`).

The environment is read with `os.Getenv`. The tests set `HERDR_PANE_ID` with `t.Setenv`.

`--by` is a flag of `answer`, `decide` and `approve`. A value other than `operator` is a wrong call (`R1.AC5`); a `--by` from an actor other than `assistant` is a refusal (`R1.AC4`). Without it, `by` is `assistant` (`R1.AC3`).

### Who may run what

One table in `perm.go` decides both the refusals of R2 and the lists of `factory help` (`R11.AC5`):

| Command | Admitted |
| --- | --- |
| `item add`, `assign`, `ask`, `drop`, `merge request` | an agent of role `orchestrator` |
| `done`, `blocked`, `paused` | the holder of the scope: an agent of any role of `team.tsv` |
| `review submit` | an agent of role `reviewer` |
| `finding leave` | an agent of role `reviewer` or `orchestrator` |
| `answer`, `decide`, `approve`, `merge done` | `assistant` |
| `hold`, `resume` | `assistant`, or an agent of role `orchestrator` |
| `note`, `signal`, `show`, `help` | anyone, an agent without a role included |

The role check runs before any other check of the state, git or Walden. For `done`, `blocked` and `paused` the check is the holder of the scope in the state (`R2.AC2`), then the step it holds: a review step refuses `done` and names `factory review submit` (`R2.AC7`); a `--step` other than the held step is refused and names the held step (`R2.AC8`).

These checks run on the state that the command reads before it appends; `eventlog.Append` then runs the checks of `event-log` again under its lock. Failure Modes says what the gap between the two costs.

### Text, files and commits

- `--text <text>` and `--file <path>` give the `text` of the event; `--file -` reads `Env.Stdin`. The bytes are stored as they are read (`R5.AC1`, `R5.AC2`), and the event holds them, not the path (`R5.AC3`). Both options, or a path that cannot be read, are a wrong call that names the path (`R5.AC4`).
- `review submit` and `ask` take a JSON file. The file holds the `data` fields of the type and, optionally, `text`, the text of the event.
  <!-- assumed: the JSON file of a round or a question may carry `text`, the field of every event, since a review round is mostly prose (design §5 of the round, its example) and `--text` with `--file` is a wrong call (R5.AC4); any other field outside the type is refused (R5.AC5). --> `decodeStrict` reads it with `json.Decoder.UseNumber` and `DisallowUnknownFields` on a struct of the type's fields, then decodes each element of `findings` on its own, so that every message names a path such as `findings[1].severity` (`R5.AC5`). A `json.SyntaxError` gives its offset as a line and a column. A field that the binary sets (`findings[i].id`, `counts`, `number`) is refused by name before the other checks (`R6.AC2`, `R7.AC7`).
- `--commit` is repeatable, `<sha>` or `<repo>=<sha>`. The value must match `^([A-Za-z0-9][A-Za-z0-9._-]*=)?[0-9a-fA-F]{7,40}$` before any git call, or the call is wrong (`R3.AC4`). `<sha>` alone needs a scope with one worktree; a repository that the scope does not have is refused, naming the repositories of the scope (`R3.AC8`). Each commit is resolved with `git -C <worktree> rev-parse --verify --quiet <sha>^{commit}`; no answer is a refusal (`R3.AC1`, `R3.AC2`), and the answer, 40 digits, is what the event holds (`R3.AC5`).
- The worktrees of a scope are the `worktrees` of the item's `item.added`, as paths under the factory folder, or, for a round step, every `wt/<repo>/_integration` of the factory folder (`R3.AC7`, `R3.AC1`).

`item add` checks each `--worktree <repo>=<path>`: a last folder that starts with `_` is refused (`R3.AC6`); a path that exists and is not the top of a git worktree (`git -C <path> rev-parse --show-toplevel`, compared after `filepath.EvalSymlinks`) is refused (`R3.AC3`); a path that does not exist is accepted. `--branch` is the branch of every worktree, by default the last folder of the first path; `--base` is their base, by default `origin/main`. `--feature` must match `^[a-z0-9][a-z0-9-]*$`, or the call is wrong, so that a feature never reaches Walden or git as an option (`NFR3`).
<!-- assumed: Walden names features in kebab-case, so the pattern refuses no feature that Walden can hold; it is a shape check of NFR3, like the pattern of R3.AC4 for commits. -->

### The commands

Each row says what the command appends; the checks are those of R2, R3 and the text above, then the checks of `event-log` at the append (`R12.AC1`).

| Command | Arguments | Appends |
| --- | --- | --- |
| `item add <id>` | `--title`, `--kind`, `--feature`, `--worktree` (repeatable), `--branch`, `--base`, `--source`, `--scope` | `item.added` (`R4.AC1`) |
| `assign [<item>]` | `--to`, `--step`, `--on`, `--commit`, `--text`/`--file` | `item.assigned` (`R4.AC2`); `--to` is a name of `team.tsv`, or a role that one agent has (`R4.AC3`, `R4.AC4`); a step other than `preparation` needs every worktree of the scope (`R3.AC7`) |
| `done [<item>]` | `--step`, `--commit`, `--text`/`--file` | `step.done` (`R4.AC5`) |
| `blocked [<item>]` | `--step`, `--reason`, `--text`/`--file` | `step.blocked` with the held step (`R4.AC6`) |
| `paused [<item>]` | `--step`, `--commit`, `--text`/`--file` (required) | `step.paused` with the held step and, without `--commit`, the `HEAD` of each worktree of the scope (`R4.AC7`) |
| `note [<item>]` | `--section` (default `log`), `--text`/`--file` (required) | `note` (`R4.AC8`, `R4.AC9`) |
| `signal <fact>` | `--source` (required) | `signal` (`R4.AC10`) |
| `review submit [<item>]` | `--file` (JSON, required) | `review.round`; prints the ids and the closing line (`R6.AC1`, `R6.AC5`) |
| `finding leave [<item>] <finding>` | `--reason` (required), `--question` | `finding.left` (`R6.AC6`) |
| `ask` | `--file` (JSON) and `--item`; or `--approval <item> <phase>` | `question.asked`; prints `question <n>` (`R7.AC1`, `R7.AC2`) |
| `answer <n>` | `--text`/`--file` (required), `--by`, `--changed` | `question.answered` (`R7.AC4`) |
| `decide` | `--item`, `--text`/`--file` (required), `--by` | `decision` (`R7.AC6`) |
| `drop <item>` | `--decision <seq>` or `--question <n>` | `item.dropped` with that `ref` (`R4.AC11` to `R4.AC14`) |
| `hold` | `--text`/`--file` (required) | `round.hold` (`R13.AC1`) |
| `resume` | `--text`/`--file` | `round.resume` (`R13.AC2`) |
| `approve <item> <phase>` | `--by` | `approval`, then `question.answered` (R8) |
| `merge request <item>` | none | one `merge.requested` per repository (R9) |
| `merge done <item>` | `--repo` | `merge.done` (R9) |
| `show [<item>]` | `--step` | nothing (R11) |
| `help <role>` | none | nothing (R11) |

`assign`, `done`, `blocked` and `paused` without an item need a round step in `--step`, or the call is wrong and names `integration` and `test` (`R4.AC16`). With an item, `blocked` and `paused` may leave out `--step`: the event takes the step that the actor holds, and a `--step` that differs is refused (`R2.AC8`).

`review submit` and `finding leave` without an item act on the scope `integration`. `finding leave` takes one or two positional arguments: one is the finding, two are the item and the finding.

`ask --approval <item> <phase>` builds the question: audience `assistant`, blocking, and `question` equal to `Approve the <phase> of <item>: factory approve <item> <phase>`. An item without a feature is refused (`R7.AC3`). `approve` finds the question that asks for its approval by that exact `question` string, built by the binary, among the open questions of the item: it reads a field that the binary wrote, not prose.

### `factory approve`

In this order; the first check that fails ends the call (R8, `C4`):

1. The actor is `assistant` (`R2.AC4`). The phase is `requirements`, `design` or `tasks`, or the call is wrong. The item exists and has a feature.
2. A worktree of the item whose last folder starts with `_`: refused (`R8.AC1`).
3. The log has an `approval` of the item and the phase whose `commits` are the `HEAD` of each worktree: append only the `question.answered` of the open question, if there is one, and end (`R8.AC13`).
4. The round 0 of the phase: the last `review.round` of the item with `round` 0 and `on` equal to the phase. None for a design or a task plan: refused, the message says that the reviewer has not read that phase (`R8.AC3`). None for the requirements: steps 5 to 7 are skipped (`R8.AC2`).
5. Its `counts` have a blocker or a major: refused (`R8.AC4`). For each worktree, its `commits` name no commit of the worktree's repository, or one that `git` does not find: refused, naming the repository (`R8.AC12`).
6. For each worktree and each document of the phase (`requirements.md`; and `design.md`; and `tasks.md`): the document is not at `HEAD` (`git cat-file -e`), or its body in the worktree differs from its body at `HEAD`: refused, naming the document (`R8.AC5`).
7. The body in the worktree differs from the body at the commit that the round 0 names for that repository: refused, naming the document (`R8.AC6`). The body is the text after the front matter, by the rule of `scripts/approve.sh`: when line 1 is `---`, everything after the next `---` line; when that line never comes, the whole file.
8. For each worktree, in the order of `worktrees`: `walden status <feature> --json` with a limit of 30 seconds on `Env.After`. Missing, failing, late, or without the document of the phase: exit 2, "could not check", naming the worktree, before any approval (`R8.AC14`). The status of every worktree is read before the first approval, so a failing status approves nothing.
9. For each worktree, in the same order: when the status reports the document of the phase `approved` and `fresh`, Walden is not called and the worktree's text is `walden status: approved_at <t>, approved_fingerprint <f>`; otherwise `walden review approve <feature> --phase <phase>` runs in the worktree, and its trimmed output, at most 1,024 bytes, is the worktree's text (`R8.AC7`). A refusal stops the loop: the call is refused, names the worktrees approved so far, and says to run `factory approve <item> <phase>` again once the refusal is fixed (`R8.AC9`). Walden approves without a time limit: it validates the specification, and no criterion bounds it.
10. Append `approval`: `feature`, `phase`, `commits` the full `HEAD` of each worktree, `walden` the texts of step 9, one line per worktree as `<repo>: <text>`, and `ref` the `seq` of the round 0 when there is one (`R8.AC8`).
11. Append `question.answered` for the open question of step 3, when there is one, with `by` from `--by` (`R8.AC10`, `R1.AC3`).
12. Prompt the orchestrator (`R10.AC3`).

Nothing in these steps commits, checks out or resets: `HEAD` stays where it was (`R8.AC11`). Walden's approval leaves the front matter changed and not committed; the next run compares bodies only, so it is not refused (`R8.AC5`).

### Merges

`merge request <item>`, for each worktree in the order of the repository names:

1. `wt/<repo>/_integration` must exist, or the call is refused and names it (`R9.AC3`).
2. `git -C wt/<repo>/_integration merge-tree --write-tree --name-only --no-messages <integration head> <item head>`, both as full names. Exit 0 gives the tree on line 1; exit 1 gives the tree and the files in conflict. The two worktrees are of one repository, so the item's commit is known there.

When any repository conflicts, the call is refused before any append, and names the files and says to merge the integration head into the item's branch (`R9.AC2`). Otherwise, for each repository whose log has no `merge.requested` of the item with the same `commit` and `against` (`R9.AC7`), append `merge.requested` with `repo`, `branch`, `commit`, `against` and `tree` (`R9.AC1`). `git merge-tree --write-tree` needs git 2.38 or later; an older git fails the call with git's message.

`merge done <item> [--repo <repo>]`: with more than one repository and no `--repo`, the call is wrong and names them (`R9.AC6`). The request is the item's last `merge.requested` of that repository; none is refused (`R9.AC5`). The merge commit is the `HEAD` of `wt/<repo>/_integration`; `git rev-list --parents -n 1` must give it two parents or more, one of them the requested `commit`, or the call is refused (`R9.AC5`). `as_predicted` is whether `git rev-parse <merge>^{tree}` equals the request's `tree` (`R9.AC4`).

### Prompts and notifications

`prompt.go` sends them after `append` has returned, so after `eventlog.Append` closed `state/events.lock` (`R10.AC5`, `event-log` Append step 7). Only four commands send one (`R10.AC6`):

| Command | Call | Text |
| --- | --- | --- |
| `assign`, when `to` is not the actor (`R10.AC1`, `R10.AC8`) | `agent prompt <to> <text>` | `factory: <scope> <step> is assigned to you by <actor>. Read it with: factory show <item>` (or `factory show --step <round step>`) |
| `answer` (`R10.AC2`) | `agent prompt <asker> <text>` | `factory: question <n> is answered by <by>. Read it with: factory show <item>` (or the answer's first line when the question has no item) |
| `approve` (`R10.AC3`) | `agent prompt <orchestrator> <text>` | `factory: the <phase> of <item> is approved. Read it with: factory show <item>` |
| `ask` of a blocking question for the operator (`R10.AC4`) | `notification show <title> --body <text>` | title `factory: question <n> blocks the round`, body `Question <n> for the operator: <question>` |

The orchestrator is the first row of `team.tsv` with the role `orchestrator`. Every text that reaches Herdr starts with `factory:` or `Question`, and every target is an agent name that `event-log` has checked, so Herdr cannot read one as an option (`NFR3`). Each call has a limit of 10 seconds on `Env.After`. A Herdr that is missing, fails or is late gives a warning on standard error that names the agent and the text, and the exit stays 0 (`R10.AC7`).

`herdr.CLI` runs `herdr agent list`, `herdr agent prompt <target> <text>` and `herdr notification show <title> --body <text>` (`C3`), and reads from `agent list` the JSON `result.agents[]` with `name` and `pane_id`, the shape of Herdr 0.9.3.

### `factory show` and `factory help`

`show` reads the log with `eventlog.Read` and folds it with `board.Fold`: it takes no lock and writes no file (`R11.AC2`). It prints:

```
A — <title>
phase: spec · holder: wf-spec (design, working)
--- seq 12 · 2026-12-07T19:51:02.114Z · wf-orchestrator · item.assigned
<text>
```

The head, then each event of the scope in `seq` order, with its `text` when it has one (`R11.AC1`). The events of a round step are those with no item whose `step` is that round step, and, for `integration`, the `review.round`, `finding.closed` and `finding.left` with no item (`R11.AC7`). An unknown item is refused with the list of items (`R11.AC3`); an item with `--step`, or a `--step` that is not a round step, is wrong and names `integration` and `test` (`R11.AC8`). `at` is printed as stored, in UTC, so the output does not depend on the zone of the machine.

`help <role>` prints, for each command that the table of "Who may run what" admits for the role, its usage and one example (`R11.AC4`, `R11.AC5`). The examples are a table of `help.go`, with three overrides: for `reviewer`, `factory paused A --text "…"` without `--commit`; for `tester`, `done`, `blocked` and `paused` with `--step test` and no item. Another role is wrong and names the six (`R11.AC6`).

### The command to run instead

Every refusal ends with a line `next: <command>`, chosen in this order (`R12.AC2`):

1. the command that does what the caller tried: `factory review submit` for `R2.AC7`;
2. `factory show <scope>`, when the call names a scope that the log has: the holder and step refusals, the git and disk refusals of R3 except at `item add`, the refusals of R8 and R9, and the checks of `event-log` that `R12.AC1` reports;
3. `factory <command> --help` for a file that does not fit (`R5.AC5`, `R6.AC2` to `R6.AC4`, `R7.AC7`) and for `item add` (`R3.AC3`, `R3.AC6`);
4. otherwise `factory help <role of the actor>`, `factory help assistant` for the assistant, and `factory help` for a caller without a role or in a foreign pane.

The test table of `R12.AC2` holds the case and the command expected, written by hand.

### Writes that need two appends

`approve` and `merge request` append one event at a time, in the order of `NFR4`. When an append fails after another succeeded, the call returns 1 with a message that names the `seq` of each event written and says to run the same command again (`R12.AC5`). The second run skips what is there: `R8.AC13` for an approval, `R9.AC7` for a request.

## Options Considered

- **The checks of role and holder on the state read before the append (chosen), or inside the lock of the append (rejected).** Inside the lock needs a guard function passed to `eventlog.Append`, a change of the approved interface of `event-log`. The checks of `event-log` already run under the lock; the checks of this feature guard against mistakes (`NFR5`), and the gap between the two is milliseconds.
- **Time limits on a clock passed in (chosen), or `context.WithTimeout` on the machine's clock (rejected).** A real timeout makes the tests of `R1.AC7`, `R10.AC7` and `R8.AC14` wait 10 or 30 seconds, which `NFR2` forbids.
- **`factory help` built from the table of who may run what (chosen), or a text per role (rejected).** A text per role can list a command that R2 refuses to that role; one table cannot (`R11.AC5`).
- **The question of an approval found by its `question` string (chosen), or by a new field of `question.asked` (rejected).** The type of `event-log` has no such field; adding one is a revision of `event-log`. The string is written by the binary in one place, and matched whole.
- **Git through its command line (chosen), or a Go git library (rejected).** A library is an external dependency (`NFR1`), and the factory runs git today.
- **Walden stops at its first refusal (chosen), or runs in every worktree and reports all (rejected).** The rerun of `R8.AC9` only needs the worktrees approved so far, and stopping approves less when the problem is shared.
- **`factory show` prints the events in `seq` order, as `R11.AC1` says (chosen), or prints the item's board of `board-views` (not taken here).** `board-views` (item C) proposes the second in its own `R9`. This feature is merged first and keeps its approved criterion; Shared files says how the two meet.

## Simplicity And Elegance Review

- One table says who may run what, and it gives both the refusals and the help. One function appends, so item C adds its views in one place.
- Three packages talk to the three outside programs; nothing else starts a process. Herdr and Walden each have one fake, written once, that the tests share.
- The checks of the log stay in `event-log`. This feature adds only what the log cannot know: the pane, the roles, git, the disk, Walden and Herdr.
- No goroutine outlives a call: the only goroutines wait on Herdr or Walden under a limit.
- The commands keep no state of their own: each reads `team.tsv`, `state/panes.tsv` and the log again.

## Failure Modes And Tradeoffs

- **A write between the checks and the append.** Another agent can assign the item between this command's read of the state and its append. The checks of `event-log` run again under the lock and catch a closed step or a wrong step; a change of holder in those milliseconds can let the old holder close a step of the same name. Accepted: the guard is against mistakes (`NFR5`), and the event names its actor.
- **Herdr is down.** The event stays and the prompt is lost, with a warning (`R10.AC7`). `factory wait` of item D reads the event from the log, so the agent learns of it at its next wait.
- **Herdr hangs when asked for the actor.** After 10 seconds the actor is `assistant` (`R1.AC7`). An agent whose pane has no row then writes as the assistant; the row of `state/panes.tsv` is what prevents it, and `bin/agents.py` writes it.
- **Walden approves in some worktrees and not in others, or the process dies between `approval` and `question.answered`.** The call says what was done; the same call run again does what is missing (`R8.AC9`, `R8.AC13`).
- **A Walden approval that hangs** holds the command with it: no criterion bounds it, and a limit could stop Walden in the middle of writing a front matter.
- **`git` older than 2.38** has no `merge-tree --write-tree`; `merge request` then fails with git's message. The Ubuntu and macOS runners of CI have newer ones.
- **`team.tsv` missing** gives no agent a role: every command of the orchestrator and the reviewer is refused, and the message names `factory help`.
- **A pane forged by an agent** writes in that pane's name (`NFR5`), as with `bin/approve.sh` today.
- **`factory show` and `board-views`.** If item C makes `show` print the board, the order across sections is not `seq` order, and `R11.AC1` changes by a revision of this feature.

## Verification Plan

Every criterion is proven by a Go test that calls `cli.Main` in the test's process, with buffers for the streams, a fixed `Now`, a controlled `After`, `herdrtest.Fake` and `waldentest.Fake`. Each test is named `TestCommands_R<n>_AC<m>_<What>`, so the line `--- PASS: TestCommands_R<n>_AC<m>_…` is the proof's marker and cannot come from a test of `event-log`, whose tests in the same package are named `TestR<n>_AC<m>_…`. The proofs run `go test -count=1 -run '^TestCommands_R<n>_AC<m>_' -v ./internal/cli`.

- **The fixture.** `harness_test.go` makes a factory folder in `t.TempDir()`: `board/`, `state/`, a `team.tsv` and a `state/panes.tsv` written by the test, and git repositories made with `git init`, commits and `git worktree add`, with `GIT_CONFIG_GLOBAL` and `GIT_CONFIG_NOSYSTEM` set so that the machine's git configuration plays no part. Earlier events are written by the test through `eventlog.Append`, as the acceptance checks say. `run(t, pane, args...)` sets `HERDR_PANE_ID` with `t.Setenv` and returns the exit status, standard output and standard error.
- **The oracles are written by hand:** the events expected, the messages, the closing lines, the commands of the test table of `R12.AC2`, the lists of `factory help` per role. A full commit name and a predicted tree come from the test's own `git rev-parse` and `git merge-tree`, never from `internal/git`.
- **"The log does not grow"** is a comparison of the bytes of `board/events.jsonl` before and after the call.
- **The fakes.** `herdrtest.Fake` records each call with its arguments; it can return an error, block until its context ends, or run a function of the test when called (`R10.AC5`: the function takes a non-blocking `flock` on `state/events.lock` and reads the log). `waldentest.Fake` approves by rewriting `status`, `approved_at`, `last_modified` and `approved_fingerprint` of the front matter and committing nothing, reports in `Status` what the front matter says, and refuses an approval of an approved document; a test can make its status fail, block, or omit a document in a given worktree, and make its approval refuse in a given worktree.
- **The real command lines** are proven by contract tests of `internal/herdr` and `internal/walden`: each puts a small `herdr` or `walden` shell script in a temporary folder first on `PATH`, which records its arguments and prints the JSON recorded from Herdr 0.9.3 and Walden v0.16.1 on 2026-12-07; the test checks the arguments of each call and the values read (`C3`, `NFR1`). `internal/git` has tests on repositories of the test.
- **The end-to-end proof** builds the binary with `go build -o <tmp>/bin/factory ./cmd/factory` and runs a handover in a factory folder of the test with the script `herdr` and `walden` on `PATH`: `item add`, `assign`, `done`, `assign` of `round0`, `review submit`, `ask --approval`, `approve`, `merge request`, `merge done`, then `factory log verify` exits 0 and the log has the expected types in order. It is a Go test, `TestCommands_EndToEnd_Handover`, run with `go test -count=1 -run '^TestCommands_EndToEnd_Handover$' -v ./internal/cli`.

### Testability Matrix

Review of the drafted design. Go 1.22 (the `go` line of `event-log` `C2`), standard `testing` only, so the clock of the limits is the `After` passed in. Footprint: the packages and files named in Architecture, and `eventlog.Log.Append`, `eventlog.Read`, `board.Fold` and `cli.Main` of the approved design of `event-log`; no code of either feature exists yet, so no characterization proof is needed. Git 2.38 or later on the machine that runs the tests.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | `note` from the pane of `wf-spec`'s row, with another name in its text | `actor` of the last line of the log | stated: `wf-spec` | example | inner loop | pane from the environment: platform control, `t.Setenv` |
| `R1.AC2` | `note` without pane; pane with no row and fake Herdr with no name; no `panes.tsv`; fake Herdr failing | `actor` of the last line | stated: `assistant` | example | inner loop | Herdr: seam `Env.Herdr` |
| `R1.AC3` | `answer`, `decide`, `approve` with and without `--by operator` | `actor` and `by` of the events | stated | example | inner loop | none |
| `R1.AC4` | `answer 3 --by operator` from an agent's pane | exit, log bytes | stated: 1, unchanged | example | inner loop | none |
| `R1.AC5` | `answer 3 --by orchestrator` without pane | exit, log bytes | stated: 2, unchanged | example | inner loop | none |
| `R1.AC6` | `note` from a pane where the fake Herdr names `wf4-reviewer` | exit, stderr, log bytes | stated: 1, names `wf4-reviewer` and `state/panes.tsv` | example | inner loop | Herdr: seam `Env.Herdr` |
| `R1.AC7` | fake Herdr that blocks on `agent list`; the test fires `After` | `After`'s recorded limit; the call has not returned before the fire; `actor` | stated: 10 s, `assistant` | example | inner loop | clock: seam `Env.After` |
| `R2.AC1` | the five commands from a reviewer's pane, without pane, and from the orchestrator's | exit, log bytes, last type | stated | example | inner loop | none |
| `R2.AC2` | `done A` from `wf-implementer` and `wf-spec`; `done --step test` from `wf-spec` and `wf-tester` | exit, log bytes, last event | stated | example | inner loop | none |
| `R2.AC3` | a valid round file from the orchestrator and from a reviewer | exit, log bytes, last type | stated | example | inner loop | none |
| `R2.AC4` | the four commands from the orchestrator, a spec agent, no pane | exit, log bytes, last type | stated | example | inner loop | Walden: seam `Env.Walden` |
| `R2.AC5` | `hold` from a reviewer, the orchestrator, no pane | exit, log bytes, last type | stated | example | inner loop | none |
| `R2.AC6` | `note`, `signal` from each role, a pane without a role, no pane; `show`, `help` from the same | actor of each event; exit | stated | example | inner loop | none |
| `R2.AC7` | `done A --step round0` by the reviewer holding round 0 | exit, stderr, log bytes | stated: 1, `factory review submit` | example | inner loop | none |
| `R2.AC8` | `done A --step tasks` while `design` is held | exit, stderr, log bytes | stated: 1, names `design` | example | inner loop | none |
| `R2.AC9` | `finding leave A 0.2` from a spec agent, no pane, a reviewer, the orchestrator | exit, log bytes, last type | stated | example | inner loop | none |
| `R3.AC1` | `done` with an absent sha and with `HEAD`; `integration` with an item-branch sha and the `_integration` `HEAD` | exit, log bytes, last event | stated | example | inner loop | none: git repositories of the test |
| `R3.AC2` | round file with an absent sha | exit, stderr, log bytes | stated: 1, names the sha | example | inner loop | none |
| `R3.AC3` | `item add` with a plain folder, a missing path, a worktree | exit, log bytes, last type | stated | example | inner loop | none |
| `R3.AC4` | `--commit --output=<tmp>/x`, `--commit HEAD` | exit, log bytes, the file `x` | stated: 2, unchanged, no file | example | inner loop | none |
| `R3.AC5` | `done --commit <7 digits>` | the event's commit | reference: the test's `git rev-parse` | example | inner loop | none |
| `R3.AC6` | `item add` with `wt/walden-factory/_integration` | exit, log bytes | stated | example | inner loop | none |
| `R3.AC7` | `assign C` of `requirements` and `preparation` before and after the worktree; `assign` of `integration` without `_integration` | exit, stderr, log | stated: names the path | example | inner loop | none |
| `R3.AC8` | two-repository item, `--commit 66fed9d`, `--commit other=66fed9d` | exit, stderr, log bytes | stated: names both repositories | example | inner loop | none |
| `R4.AC1` | `item add A` twice | last event, then exit and log bytes | stated | example | inner loop | none |
| `R4.AC2` | `assign A --to wf-reviewer --step round0 --on design --commit … --text …` | last event; state through `board.Fold` of the log read back | stated | example | inner loop | none |
| `R4.AC3` | `--to reviewer` with one reviewer | `to` of the event | stated: that name | example | inner loop | none |
| `R4.AC4` | `--to reviewer` with two; `--to nobody` | exit, stderr, log bytes | stated: names both reviewers | example | inner loop | none |
| `R4.AC5` | `done A --step design --commit … --text …` | last event | stated, the commit from the test's `git rev-parse` | example | inner loop | none |
| `R4.AC6` | `blocked A --reason … --file …`; without `--reason` | last event; exit | stated | example | inner loop | none |
| `R4.AC7` | `paused` with `--commit`; without it, for A and for `test` | `commits` of the event | reference: the test's `git rev-parse HEAD` | example | inner loop | none |
| `R4.AC8` | `note A --section spec --file`; without item | last event | stated | example | inner loop | none |
| `R4.AC9` | `--section results`; no `--section` | exit, stderr; `section` | stated: six sections; `log` | example | inner loop | none |
| `R4.AC10` | `signal` with and without `--source` | last event; exit | stated | example | inner loop | none |
| `R4.AC11` | `drop C --decision 12` after a `decision` at 12 | last event; phase from `board.Fold` | stated: `ref` 12, `dropped` | example | inner loop | none |
| `R4.AC12` | `drop C --question 7` after its answer at 30 | `ref` | stated: 30 | example | inner loop | none |
| `R4.AC13` | `drop C`; both options | exit, log bytes | stated: 2 | example | inner loop | none |
| `R4.AC14` | `drop C --question 8` with 8 open | exit, log bytes | stated: 1 | example | inner loop | none |
| `R4.AC15` | `assign --step test`, `done --step test`, `assign A --step test` | events; exit | stated | example | inner loop | none |
| `R4.AC16` | `done --step design`; `blocked --reason x` | exit, stderr, log bytes | stated: 2, names `integration` and `test` | example | inner loop | none |
| `R5.AC1` | `note --file` with backquotes, `$VAR`, a pipe, quotes, Unicode, paragraphs | `text` of the event | reference: the file's bytes | example | inner loop | none |
| `R5.AC2` | the same content on `Env.Stdin` with `--file -` | `text` | reference: the same bytes | example | inner loop | none |
| `R5.AC3` | append from a file, then remove it | log read back; `show` output | reference: the original bytes | example | inner loop | none |
| `R5.AC4` | `--text` and `--file`; an unreadable path | exit, stderr, log bytes | stated: 2, names the path | example | inner loop | none |
| `R5.AC5` | four JSON files: wrong kind, unknown field, missing field, broken JSON | exit, stderr, log bytes | stated: `findings[1].severity`, the field, the line and column | example | inner loop | none |
| `R6.AC1` | round 0 of A with three findings after one with two | stdout | stated: `0.3`, `0.4`, `0.5` with severities and titles | example | inner loop | none |
| `R6.AC2` | round file with `findings[0].id`; with `counts` | exit, stderr, log bytes | stated | example | inner loop | none |
| `R6.AC3` | second finding with an empty owner | exit, stderr, log bytes | stated: `findings[1].owner` | example | inner loop | none |
| `R6.AC4` | `closes` `0.9` on A; `0.1` twice; `1.9` with no item | exit, stderr, log bytes | stated | example | inner loop | none |
| `R6.AC5` | five rounds: round 0, round 0 with `delta`, round 1 over two repositories, a clean delta, a round with no item | stdout | stated: the five lines of the check | example | inner loop | none |
| `R6.AC6` | `finding leave A 0.2 --reason … --question 6`; `finding leave 1.1` | last event; finding state from `board.Fold` | stated | example | inner loop | none |
| `R7.AC1` | `ask` after questions 1 to 4 | stdout | stated: `question 5` | example | inner loop | none |
| `R7.AC2` | `ask --approval A design` | the event | stated: audience, text with `factory approve A design` | example | inner loop | none |
| `R7.AC3` | `ask --approval E design` for a maintenance item | exit, log bytes | stated | example | inner loop | none |
| `R7.AC4` | `answer 3 --text …` | last event; state | stated | example | inner loop | none |
| `R7.AC5` | `answer 99`; a second answer | exit, log bytes | stated | example | inner loop | none |
| `R7.AC6` | `decide --item C --text …`; without `--item` | last event | stated | example | inner loop | none |
| `R7.AC7` | question file with `number` | exit, stderr, log bytes | stated | example | inner loop | none |
| `R8.AC1` | `approve` on an item whose worktree is `_integration`, three phases | exit, fake Walden calls, log bytes | stated: 1, no call | example | inner loop | Walden: seam `Env.Walden` |
| `R8.AC2` | `approve A requirements` with no `review.round` | fake calls; last event | stated: one approval, no `ref` | example | inner loop | none |
| `R8.AC3` | `approve A design` with no round 0 | exit, stderr, fake calls, log bytes | stated | example | inner loop | none |
| `R8.AC4` | after a round 0 with a major, then a clean one; the same for requirements | exit, fake calls | stated | example | inner loop | none |
| `R8.AC5` | `design.md` with a sentence not committed; with only its front matter changed | exit, stderr, fake calls | stated | example | inner loop | none |
| `R8.AC6` | `requirements.md` sentence committed after round 0; front matter only | exit, stderr | stated | example | inner loop | none |
| `R8.AC7` | two worktrees, one reported approved and fresh by the fake | fake calls per folder; `walden` of the event | stated | example | inner loop | none |
| `R8.AC8` | a full approval after a clean round 0 | last event | stated: `ref` the round's `seq`; none without round 0 | example | inner loop | none |
| `R8.AC9` | fake refusing in the second of two worktrees; fixed; run again | exit, stdout/stderr, fake calls, events | stated | example | inner loop | none |
| `R8.AC10` | `ask --approval A design`, then `approve A design` | state of the question; last event | stated | example | inner loop | none |
| `R8.AC11` | a successful `approve` | `HEAD` of each worktree | reference: the test's `git rev-parse` before and after | example | inner loop | none |
| `R8.AC12` | round 0 naming only `walden-factory` for a two-repository item | exit, stderr, fake calls | stated: names `walden` | example | inner loop | none |
| `R8.AC13` | an `approval` at the current heads and an open question | events appended; fake calls | stated: only `question.answered`, no call | example | inner loop | none |
| `R8.AC14` | fake status failing, blocking (the test fires `After`), and without `design.md` | exit, stderr, fake calls, log bytes; `After`'s limit | stated: 2, 30 s | example | inner loop | clock: seam `Env.After` |
| `R9.AC1` | `merge request` on a clean merge; on a two-repository item | the events | reference: the test's `git merge-tree --write-tree` | example | inner loop | none |
| `R9.AC2` | both branches change one line of `CHANGELOG.md` | exit, stderr, log bytes | stated: names `CHANGELOG.md` | example | inner loop | none |
| `R9.AC3` | no `wt/<repo>/_integration` | exit, stderr, log bytes | stated | example | inner loop | none |
| `R9.AC4` | merge the requested commit; merge after another branch went in | `as_predicted` | stated: `true`, `false` | example | inner loop | none |
| `R9.AC5` | `merge done B` with no request; with a plain commit at the integration head | exit, log bytes | stated | example | inner loop | none |
| `R9.AC6` | `merge done A` on two repositories; with `--repo walden` | exit, stderr; last event | stated | example | inner loop | none |
| `R9.AC7` | a log with the request of `walden` only; run twice | events appended; exit | stated | example | inner loop | none |
| `R10.AC1` | `assign` to an agent; to `wf-tester` for `test` | fake Herdr prompts | stated texts | example | inner loop | Herdr: seam `Env.Herdr` |
| `R10.AC2` | `answer` of a question asked by the orchestrator | fake prompts | stated | example | inner loop | none |
| `R10.AC3` | a successful `approve` | fake prompts | stated: to the orchestrator, item and phase | example | inner loop | none |
| `R10.AC4` | `ask` blocking for the operator; non-blocking; for the assistant | fake notifications | stated | example | inner loop | none |
| `R10.AC5` | `assign` with a fake that runs a function of the test when called | that function's `flock(LOCK_NB)` result and log read | stated: lock free, event present | example | inner loop | the moment of release is invisible: closed by the fake's function |
| `R10.AC6` | one call of each other appending command | fake records | stated: none | example | inner loop | none |
| `R10.AC7` | fake failing; fake blocking, the test fires `After` | exit, stderr, log; `After`'s limit | stated: 0, names the agent, 10 s | example | inner loop | clock: seam `Env.After` |
| `R10.AC8` | `assign C --step preparation` to the caller | fake records | stated: none | example | inner loop | none |
| `R11.AC1` | `show A` on four events of A and one of B | stdout | stated: A's head and texts in order, not B's | example | inner loop | none |
| `R11.AC2` | `show` and `help` | bytes of `board/events.jsonl` and `state/cursors/` | invariant: unchanged | example | inner loop | none |
| `R11.AC3` | `show Z` | exit, stderr | stated: each item id | example | inner loop | none |
| `R11.AC4` | `help reviewer`, `help tester` | stdout | stated | example | inner loop | none |
| `R11.AC5` | `help <role>` for the six roles | stdout | stated: the six lists written in the test, checked against R2 by hand | example | inner loop | oracle: the lists are written by hand, not read from the table of the code |
| `R11.AC6` | `help operator` | exit, stderr | stated | example | inner loop | none |
| `R11.AC7` | `show --step test` on assign, a note on A, `step.paused` | stdout | stated order | example | inner loop | none |
| `R11.AC8` | `show A --step test`; `show --step design` | exit, stderr | stated | example | inner loop | none |
| `R12.AC1` | `note Z --text x` | exit, stderr, log bytes | stated: names `Z` | example | inner loop | none |
| `R12.AC2` | each refusal case of R1 to R13 | stderr `next:` line | stated: the test table | example | inner loop | oracle: the table is written by hand |
| `R12.AC3` | the twenty commands with `--help` | exit, stdout, log bytes | stated: 0, `usage: factory` | example | inner loop | none |
| `R12.AC4` | `done A --stepp design`, `done`, `signal a b --source c` | exit, stderr, log bytes | stated: 2, usage | example | inner loop | none |
| `R12.AC5` | `merge request` on two repositories with the second append made to fail; then again | exit, stderr, events | stated | example | inner loop | disk failure on the second append: seam, the test hook of `Context.log` |
| `R13.AC1` | `hold --text …`; `hold` | last event; state; exit | stated | example | inner loop | none |
| `R13.AC2` | `resume` after a hold; a second `resume` | last event; state; exit, log bytes | stated | example | inner loop | none |

- `R1.AC1` and every criterion that names a pane: the pane comes from the environment. Platform control: `t.Setenv("HERDR_PANE_ID", …)` in the test; no design change. Accepted.
- `R1.AC2`, `R1.AC6`, `R2.AC4`, R10: Herdr is an outside program the proof cannot drive. Change: `Env.Herdr herdr.Client`, with `herdrtest.Fake` (Architecture, "What this feature adds to `internal/cli`"; `C2`). Accepted.
- `R2.AC4`, R8: Walden is an outside program. Change: `Env.Walden walden.Client`, with `waldentest.Fake` that behaves as v0.16.1 (`NFR2`). Accepted.
- `R1.AC7`, `R8.AC14`, `R10.AC7`: a time limit on the machine's clock makes the proof wait. Change: `Env.After func(time.Duration) <-chan time.Time`; the proof records the limit asked for and fires the channel itself. Accepted.
- `R10.AC5`: when the lock is released leaves no trace. Change: none in the product; `herdrtest.Fake` runs a function of the test at the call, which takes `flock(LOCK_NB)` on `state/events.lock` and reads the log. Accepted.
- `R11.AC5`, `R12.AC2`: an oracle read from the code's own tables would pass any table. Change: none; the tests hold their own lists, written by hand from R2. Accepted.
- `R12.AC5`: a failing second append needs a disk failure at one precise write. Change: the unexported interface `Context.log` and a test hook that wraps it (Architecture, "What this feature adds to `internal/cli`"). Accepted. A read-only log was rejected: it fails the first append as well.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `actor.go`: `resolveActor` from `HERDR_PANE_ID`, `state/panes.tsv` and Herdr's `agent list` under `Env.After`; `--by`; tests `TestCommands_R1_*` |
| `R2` | `perm.go`, the table of who may run what, and the holder checks of `done`, `blocked`, `paused`; tests `TestCommands_R2_*` |
| `R3` | `--commit` parsing and `internal/git.Resolve`; the worktree checks of `item add` and `assign`; tests on git repositories of the test |
| `R4` | the rows `item add`, `assign`, `done`, `blocked`, `paused`, `note`, `signal`, `drop`; tests `TestCommands_R4_*` |
| `R5` | `--text`, `--file`, `--file -` and `decodeStrict`; tests `TestCommands_R5_*` |
| `R6` | `review submit`, its printed ids and closing line, `finding leave`; tests `TestCommands_R6_*` |
| `R7` | `ask`, `ask --approval`, `answer`, `decide`; tests `TestCommands_R7_*` |
| `R8` | `approve.go`, the twelve steps of "`factory approve`", `waldentest.Fake`; tests `TestCommands_R8_*` |
| `R9` | `merge.go` and `internal/git.MergeTree`, `Parents`, `Tree`; tests on repositories with an `_integration` worktree |
| `R10` | `prompt.go` after `append` returns, `herdrtest.Fake`; tests `TestCommands_R10_*` |
| `R11` | `show.go` on `eventlog.Read` and `board.Fold`; `help.go` from `perm.go`; tests `TestCommands_R11_*` |
| `R12` | `Wrong` and `Refuse` with a `next:` line in `internal/cli`; the hook of `Context.log`; tests `TestCommands_R12_*` |
| `R13` | the rows `hold` and `resume`; tests `TestCommands_R13_*` |
| `NFR1` | only the standard library; `herdr`, `walden` and `git` through `os/exec`; the contract tests of `internal/herdr` and `internal/walden` |
| `NFR2` | `Env.Herdr`, `Env.Walden`, `Env.After`, the two fakes, git repositories in `t.TempDir()`; no test sleeps |
| `NFR3` | argument vectors without a shell; `--commit` and `--feature` checked by pattern before git or Walden; every Herdr text starts with a fixed word; `R3.AC4` and `R5.AC1` |
| `NFR4` | one `append` per event in the order of NFR4; `R8.AC13` and `R9.AC7` finish a call; `R12.AC5` |
| `NFR5` | the actor rule of `actor.go`; `R1.AC1`, `R1.AC2`, `R1.AC6` |
| `C1` | the commands are rows of `internal/cli` of `event-log` and append through `eventlog.Log.Append` |
| `C2` | `internal/herdr` and `internal/walden`, each with a fake in a `…test` package |
| `C3` | `herdr.CLI` and `walden.CLI` call the commands as they are; contract tests on recorded output |
| `C4` | `factory approve` keeps the checks of `scripts/approve.sh` (steps 2 and 4 to 7); no script changes |
| `C5` | `gofmt -l .`, `go vet ./...`, `go test ./...` before each commit; no binary in the tree |

### Shared files

- `internal/cli/` of `event-log` (item A): this feature adds the fields `Herdr`, `Walden` and `After` to `Env`, the error `Wrong` with its exit 2 in `Main`, the `next:` line of `Refuse`, and twenty rows to `commands.go`. A is merged first; this worktree already has A's approved design (merge 993b2a1), and the implementation starts on A's implementation.
- `internal/cli/append.go` (the function `append`): item C (`board-views`) passes its views there as the follow-up. B is merged first.
- `internal/cli/show.go`: item C's `R9` proposes that `factory show` print the item's board, which differs from `R11.AC1` of this feature. B is merged first and keeps `R11.AC1`; if C keeps its `R9`, it goes through a revision of `R11.AC1` of this feature. The orchestrator settles it before C's design.
- `internal/cli/prompt.go` and `internal/herdr`: item D (`factory-wait`) adds a condition to the prompts (no prompt to an agent whose wait runs) and the call `herdr agent wait` to `herdr.Client`. B is merged first, as D's `C2` says.
