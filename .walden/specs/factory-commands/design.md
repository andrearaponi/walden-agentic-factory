---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-12T11:37:52Z
last_modified: 2026-12-12T11:37:52Z
approved_fingerprint: sha256:770970925d823ea39e31937cf289b4a77a408e18ecc0da9b86474eb01df1fa79
source_requirements_approved_at: 2026-12-12T10:50:48Z
source_requirements_fingerprint: sha256:322eca65a31edf9c4f064a3d6c5208f460a0d96716bb8aadda8ba349b509ecab
---

# Feature Design

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-10, for revision delivery-merged -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-10, for revision done-integration -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-12, for revision final-verify-step -->

## Architecture

This feature adds the commands of the Introduction to the binary of `event-log`. It follows the approved design of `event-log` (`C1`): the commands are rows of its table in `internal/cli`, each event goes through `eventlog.Log.Append`, and the state comes from `board.Fold`. It adds three packages, one per outside program (`C2`, `NFR1`):

| Path | What it holds | Imports |
| --- | --- | --- |
| `internal/herdr` | `Client`, the interface of the three Herdr calls; `CLI`, the implementation on the `herdr` command line | standard library |
| `internal/herdr/herdrtest` | `Fake`, a `Client` for the tests: it records each call, and can fail, never answer, or run a function of the test when called | `internal/herdr` |
| `internal/walden` | `Client`, the interface of `walden status` and `walden review approve`; `CLI`, on the `walden` command line | standard library |
| `internal/walden/waldentest` | `Fake`, a `Client` that behaves as Walden v0.16.1 (`NFR2`) | `internal/walden` |
| `internal/git` | the git calls of the commands, on the `git` command line: `Resolve`, `IsAncestor`, `Head`, `TopLevel`, `Show`, `Tree`, `Parents`, `MergeTree` | standard library |
| `internal/cli` | the twenty-one commands (including `delivery merged`), the actor, the table of who may run what, the text options, the commit options, the prompts, `show` and `help` | `internal/board`, `internal/eventlog`, the three packages above, and the package of `board-views` that gives its views and the text of a board (`C6`) |

Git has no fake: the tests make real repositories in `t.TempDir()` (`NFR2`). The real `herdr` and `walden` are never run by a test of `internal/cli`: the harness gives every call both fakes, and sets `PATH` to a folder of the test that holds only a link to `git` (Verification Plan), so a fake left out fails with "not found" instead of reaching the machine's Herdr.

### What this feature needs from `board-views`

Item C (`board-views`) writes the views and the text of a board; this feature calls them and writes neither (`C6`). Its design names the package; this design needs four things of it, with these meanings:

- the views as the follow-up of an append, the `func(board.Event, *board.State) error` that `eventlog.Log.Append` takes (`event-log` R2.AC5), built by `Main` with the factory folder and `Env.Stderr`, where the views say which file they kept (C's R8.AC3); C's design takes them as arguments of the function that builds the views, and reads no `os.Stderr` of its own, so the in-process tests of both items see the notice. Their error, after the event is written, is the view error of C's R1.AC6;
- the text of a board, from the events of the log and the scope (an item, or a round step), with no generated line, or the error of `event-log` for a log that does not read (C's R9);
- the closing line of a `review.round` as written (C's R5.AC4). `review submit` prints the line that this function gives for the event as written (its `seq`, ids and counts), which `append` returns also on a view error, so the terminal and the board print one line by construction (`R6.AC5`, `C6`);
- the board path of an item and the rule by which two board paths are one, for which its views write neither board (`internal/view/render.go`: `itemPath`, and the count of `strings.ToLower` of each path in `Render`). C's package keeps them unexported; this feature exports them as `BoardPath(*board.Item) string` (the former `itemPath`) and `SamePath(a, b string) bool` (the lower-case comparison), and `Render` counts its shared paths through `SamePath`'s key, so `item add` and the views cannot disagree on which paths collide (`R3.AC10`). It is the one change of this feature to a file of `board-views`, and it changes no behaviour of C (Shared files).

If C's design gives them other names or arguments, `append.go` and `show.go` call those: the meanings above are what this design rests on.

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

`cli` gets one more kind of error, `Wrong(format, args...)`, for a wrong call found by `Run` after the flags are parsed (`R1.AC5`, `R4.AC9`, `R4.AC13`, `R4.AC16`, `R5.AC4`, `R9.AC6`, `R11.AC8`, `R13.AC1`). `Main` prints it on standard error with the usage line, and returns 2, as it does for a parse error (`event-log` R10.AC2). A refusal of this feature is made by a new function, `RefuseNext(next, format string, args ...any) error`: an error that `Main` treats as `Refuse` of `event-log` (exit 1), with a last line `next: <next>`, the command to run instead (`R12.AC2`). `Refuse` of `event-log` keeps its approved signature and its callers.

Every command that appends goes through one function of `internal/cli`:

```go
func (c *Context) append(ev board.Event) (board.Event, error)
```

It calls `c.log.Append(ev, f)`, where `f` wraps the follow-up `c.views`, the views of `board-views`: `f` calls it, keeps in variables of this call of `append` the event it receives, which is the event as written with its `seq`, ids and counts (`event-log` R2.AC5), and the error it returns, and returns that error, so `eventlog` returns it too (`event-log` R2.AC6). `append` then tells the two errors apart by that variable, not by the text: an error that is the follow-up's is a view error, and the event is written; any other error appended nothing. It does not rely on the event that `eventlog.Append` returns with an error, which `event-log` does not promise.

- **A view error** (`R12.AC6`, C's R1.AC6): `append` returns the event that `f` kept, with no error, and adds a warning to the call: `factory: event <seq>: <the view error>`, where C's error says which file was not written and that the event is in the log and must not be written again (C's R1.AC6). `Main` prints the warnings on standard error at the end of the call, and they do not change its exit status. The call goes on: a prompt is sent, and `approve` appends its `question.answered`.
- **Any other error** is returned, and the call ends as before (`R12.AC1`, `R12.AC5`).

`c.log` is an unexported interface with the one method `Append` of `eventlog.Log`; `Main` sets it to the `eventlog.Log` of the factory folder, and `c.views` to the views of `board-views`, built with the factory folder and `Env.Stderr`. An unexported test hook of the package can wrap `c.log`, so that a test makes the second append of a call fail (`R12.AC5`), and can replace `c.views` by a function that returns an error naming a file (`R12.AC6`).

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
| `review submit` | an agent of role `reviewer` that is the holder of the scope |
| `finding leave` | an agent of role `reviewer` or `orchestrator` |
| `answer`, `decide`, `approve`, `merge done`, `delivery merged` | `assistant` (`factory-checks` also admits the holding `spec` agent for `approve`) |
| `hold`, `resume` | `assistant`, or an agent of role `orchestrator` |
| `note`, `signal`, `show`, `help` | anyone, an agent without a role included |

The role check runs before any other check of the state, git or Walden. For `done`, `blocked` and `paused` the check is the holder of the scope in the state (`R2.AC2`), then the step it holds: a review step (`round0`, `review`, `delta`) refuses `done` and names `factory review submit` (`R2.AC7`); a `--step` other than the held step is refused and names the held step (`R2.AC8`). For `review submit` the check is the role (`R2.AC3`), whose refusal names no holder and whose `next:` line is `factory help <role>`, then, for a reviewer only, the holder of the scope: when the scope has an open step and the actor does not hold it, the call is refused and the message names the holder (`R2.AC10`), so a second reviewer, or a wrong item id, cannot close another reviewer's step. A scope with no open step has no holder to name: the command does not refuse it itself, and `event-log` refuses the round at the append, since its scope holds no open review step or `integration` step (its R5.AC14).

**Revision `done-integration` (2026-12-10).** No runtime Go code in `internal/cli` changes for this revision. `internal/cli/items.go#Context.held` already delegates the review-step refusal (`R2.AC7`) to `board.ReviewStep(step)` (`internal/board/lists.go`), which reads `stepNamed(name).review` from `internal/board/types.go#steps`. Once `event-log`'s revision sets `review: false` on `integration` (keeping `review: true` on `round0`, `review`, `delta`), `factory done --step integration`:

- enforces the holder check in `Context.held` (`R2.AC2`), refusing non-holders with `next: factory show --step integration` (set by `internal/cli/scope.go#Context.scope`);
- passes `board.ReviewStep("integration") == false` (`R2.AC7`) for any holder (implementer, reviewer, or other role in `team.tsv`), while `round0`, `review` and `delta` remain refused naming `factory review submit`;
- validates `--commit` arguments through `Context.commits` -> `Context.commitOf` (`internal/cli/scope.go`), which already enforces `git.Resolve` and `git.IsAncestor` against `wt/<repo>/_integration` `HEAD` for every round step (`s.item == nil`, `R3.AC1`, `R3.AC5`);
- appends `step.done` with no item through `Context.write` -> `eventlog.Log.Append` (`R4.AC15`) with zero Herdr prompts (`R10.AC6`), while `factory review submit --file <round.json>` (`internal/cli/review.go`) continues to close an integration review held by a reviewer with `review.round` (no item) via `event-log`'s `acceptsReviewRound`.

**Revision `final-verify-step` (2026-12-12).** Extends the round-step commands and role text for `verify` alongside `integration` and `test`:

- `internal/cli/scope.go#commitOf`: for round steps (`s.item == nil`), branches on `s.step == "verify"` (constant `verifyStep = "verify"`):
  - for `verify`, calls `git.IsAncestor(w.dir, "HEAD", full)` against `wt/<repo>/_integration`. Exit 0 (equal to `_integration` `HEAD` or a descendant commit on a release branch created from `_integration`) is accepted and recorded as the 40-digit SHA; exit 1 (an unmerged item commit or an ancestor strictly before `_integration` `HEAD`) is refused with `"factory: commit %s does not descend from %s"` (with `next: factory show --step verify` set by `Context.scope`); any other git error is returned (`R3.AC1`, `R3.AC5`);
  - for `integration` and `test` (and for `factory review submit` with no item, whose scope is `reviewScope = "integration"` in `internal/cli/review.go`), keeps `git.IsAncestor(w.dir, full, "HEAD")` and `"factory: commit %s is not in the history of %s"` (`R3.AC1`, `R3.AC2`).
- `internal/cli/show.go` and `internal/cli/items.go`:
  - `show`'s `Usage` builds `"show (<item> | --step <" + strings.Join(board.RoundStepNames(), "|") + ">) [--factory <folder>]"` so `factory show --help` and `factory help <role>` print `<integration|test|verify>` directly from `board.RoundStepNames()` (`R11.AC8`);
  - a small helper `joinOr(names []string) string` formats `board.RoundStepNames()` as `"integration, test or verify"` for `show` (`R11.AC8`) and `Context.stepScope` (`R4.AC16`).
  - `Context.held`, `assign`, `done`, `blocked`, and `paused` need no other runtime code change: `board.RoundStep("verify") == true` and `board.ReviewStep("verify") == false` flow directly from `event-log`'s `internal/board/types.go`, so `assign`/`blocked`/`paused`/`done` with `--step verify` and no item enforce holder checks (`R2.AC2`), skip the review-step refusal (`R2.AC7`), prompt with `verify` and `factory show --step verify` on `assign` (`R10.AC1`), and append events with no item and step `verify` (`R4.AC15`).
- `internal/cli/testdata/0.6.0/`: updates the single `show` usage line from `<integration|test>` to `<integration|test|verify>` in `command-help.txt` and `help-{assistant,implementer,orchestrator,reviewer,spec,tester}.txt` so `TestCommandRegistration_060Contract` (run by `otel-core-and-exporter`, `agent-session-tracing`, `factory-metrics-and-lifecycle`, `factory-costs`, and `factory-serve`) stays green.
- `assets/factory/roles/orchestrator.md`: updates line 16 (`` `integration`, `test` and `verify` take no item. ``) and line 40 (`**Integration, manual test and final verify:** ... or --step verify (an implementer).`), preserving 69/80 lines within `tests/lint.sh`'s 80-line limit for `orchestrator`.

These checks run on the state that the command reads before it appends; `eventlog.Append` then runs the checks of `event-log` again under its lock. Failure Modes says what the gap between the two costs.

### Text, files and commits

- `--text <text>` and `--file <path>` give the `text` of the event; `--file -` reads `Env.Stdin`. The bytes are stored as they are read (`R5.AC1`, `R5.AC2`), and the event holds them, not the path (`R5.AC3`). Both options, or a path that cannot be read, are a wrong call that names the path (`R5.AC4`).
- `review submit` and `ask` take a JSON file. The file holds the `data` fields of the type and, optionally, `text`, the text of the event.
  <!-- assumed: the JSON file of a round or a question may carry `text`, the field of every event, since a review round is mostly prose (design §5 of the round, its example) and `--text` with `--file` is a wrong call (R5.AC4); any other field outside the type is refused (R5.AC5). --> `decodeFile` reads it with `json.Decoder.UseNumber` into a `map[string]any`, never into a struct: a struct gives a missing `blocking` the value `false` and a missing `round` the value `0`, which the types accept, while a map has no key for them (`event-log` design, Options Considered, rejects structs for the same reason). A file that is not one JSON object is refused, and a `json.SyntaxError` gives its offset as a line and a column. `decodeFile` takes `text` out of the map, and refuses by name a field that the binary sets (`findings[i].id`, `counts`, `number`) before any other check (`R6.AC2`, `R7.AC7`). The rest of the map is the `data` of the event, and the checks of its fields are those of `event-log`: `board.Prepare` and `board.Check` on the state read by the command refuse an unknown field, a missing field and a field of the wrong kind, and their `*board.Error` names it with its path, such as `data.findings[1].severity` (`R5.AC5`). The command runs them before its own checks of git, so a file is judged whole before any git call, and prints the field of the error. The same checks run again in the append.
- `--commit` is repeatable, `<sha>` or `<repo>=<sha>`. The value must match `^([A-Za-z0-9][A-Za-z0-9._-]*=)?[0-9a-fA-F]{7,40}$` before any git call, or the call is wrong (`R3.AC4`). `<sha>` alone needs a scope with one worktree; a repository that the scope does not have is refused, naming the repositories of the scope (`R3.AC8`). Each commit is resolved with `git -C <worktree> rev-parse --verify --quiet <sha>^{commit}`; no answer is a refusal (`R3.AC1`, `R3.AC2`), and the answer, 40 digits, is what the event holds (`R3.AC5`). For the round steps `integration` and `test` the commit must also be in the history of the integration head: `git -C wt/<repo>/_integration merge-base --is-ancestor <40 digits> HEAD` exits 0 for the head and its ancestors, 1 for a commit that is not integrated, which is a refusal (`R3.AC1`), and any other status is an error that names git's message. For the round step `verify` the commit must be at or descending from the integration head: `git -C wt/<repo>/_integration merge-base --is-ancestor HEAD <40 digits>` exits 0 for the integration head and commits on a release branch descending from it, and 1 for an unmerged item commit or an ancestor strictly before the integration head, which is a refusal (`R3.AC1`). `rev-parse` alone cannot tell them apart, since an item worktree, a release worktree and `_integration` share the objects of one repository. `internal/git` gets one more call, `IsAncestor`.
- The values of `commits` of a round file go through the same steps: each key must be a repository of the scope and each value must match `^[0-9a-fA-F]{7,40}$` before any git call, or the round is refused naming `commits.<repo>`; each value is resolved with `rev-parse` in that repository's worktree of the scope, and for a round with no item checked with `IsAncestor` against the integration head; a value that does not resolve or is not integrated is refused naming it (`R3.AC2`), and the event holds the 40-digit names (`R3.AC5`, `NFR3`).
- The worktrees of a scope are the `worktrees` of the item's `item.added`, as paths under the factory folder, or, for a round step, every `wt/<repo>/_integration` of the factory folder (`R3.AC7`, `R3.AC1`).

`item add` checks each `--worktree <repo>=<path>`: the path, cleaned with `filepath.Clean`, must be relative and have exactly three parts `wt`, `<repo>` and a name, or the call is refused and names `wt/<repo>/<name>` (`R3.AC9`); so `..`, an absolute path, another repository's folder and a deeper folder never reach the log. A last folder that starts with `_` is refused (`R3.AC6`); a path that exists and is not the top of a git worktree (`git -C <path> rev-parse --show-toplevel`, compared after `filepath.EvalSymlinks`) is refused (`R3.AC3`); a path that does not exist is accepted. `--branch` is the branch of every worktree, by default the last folder of the first path; `--base` is their base, by default `origin/main`. `--feature` must match `^[a-z0-9][a-z0-9-]*$`, or the call is wrong, so that a feature never reaches Walden or git as an option (`NFR3`). After it reads the state, `item add` makes the board path of the new item with `BoardPath` from a `board.Item` holding only the id, the `--feature` and the worktrees of the call, and walks the items of the state, dropped ones included, since the views write a board for each of them: an item with another id whose `BoardPath` is the same by `SamePath` refuses the call, with a message that names that item and its board path, and `next: factory show <that item>` (`R3.AC10`). An item with the same id is left to the check of `event-log` (`R4.AC1`), which says that the id exists. The check runs before the append, as every check of this feature, so two `item add` at the same instant could both pass it (Failure Modes).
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
| `delivery merged <head>` | `--outcome`, `--link`, `--text`/`--file` | `delivery.merged`; prints `delivered: <ids>` (R14) |
| `show [<item>]` | `--step` | nothing (R11) |
| `help <role>` | none | nothing (R11) |

`assign`, `done`, `blocked` and `paused` without an item need a round step in `--step`, or the call is wrong and names `integration`, `test` and `verify` (`R4.AC16`). With an item, `blocked` and `paused` may leave out `--step`: the event takes the step that the actor holds, and a `--step` that differs is refused (`R2.AC8`).

`review submit` and `finding leave` without an item act on the scope `integration`. `finding leave` takes one or two positional arguments: one is the finding, two are the item and the finding.

`ask --approval <item> <phase>` builds the question: audience `assistant`, blocking, and `question` equal to `Approve the <phase> of <item>: factory approve <item> <phase>`. An item without a feature is refused (`R7.AC3`). `approve` finds the question that asks for its approval by that exact `question` string, built by the binary, among the open questions of the item: it reads a field that the binary wrote, not prose.

### `factory approve`

In this order; the first check that fails ends the call (R8, `C4`):

1. The actor is `assistant` (`R2.AC4`). The phase is `requirements`, `design` or `tasks`, or the call is wrong. The item exists and has a feature.
2. For each worktree of the item, as `scripts/approve.sh` does: its real path (`filepath.EvalSymlinks` of `git -C <path> rev-parse --show-toplevel`) must be `<real factory folder>/wt/<repo>/<name>`, with `<repo>` the worktree's repository and one folder `<name>`, or the call is refused and names the worktree and `wt/<repo>/<name>` (`R8.AC15`). The real paths make a factory folder reached through a symbolic link pass, as on macOS. Then a worktree whose last folder starts with `_`: refused (`R8.AC1`). `item add` already refuses both (`R3.AC9`, `R3.AC6`); `approve` checks again because the log may hold an `item.added` written before, or by hand.
3. The log has an `approval` of the item and the phase whose `commits` are the `HEAD` of each worktree: append only the `question.answered` of the open question, if there is one, and end (`R8.AC13`).
4. The round 0 of the phase: the last `review.round` of the item with `round` 0 and `on` equal to the phase. None for a design or a task plan: refused, the message says that the reviewer has not read that phase (`R8.AC3`). None for the requirements: steps 5 to 7 are skipped (`R8.AC2`).
5. Its `counts` have a blocker or a major: refused (`R8.AC4`). For each worktree, its `commits` name no commit of the worktree's repository, or one that `git` does not find: refused, naming the repository (`R8.AC12`).
6. For each worktree and each document of the phase (`requirements.md`; and `design.md`; and `tasks.md`): the document is not at `HEAD` (`git cat-file -e`), or its body in the worktree differs from its body at `HEAD`: refused, naming the document (`R8.AC5`).
7. The body in the worktree differs from the body at the commit that the round 0 names for that repository: refused, naming the document (`R8.AC6`). The body is the text after the front matter, by the rule of `scripts/approve.sh` (`^---[[:space:]]*$`): when line 1 is `---` followed only by spaces or tabs, everything after the next such line; when that line never comes, the whole file.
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

When any repository conflicts, the call is refused before any append, and names the files and says to merge the integration head into the item's branch (`R9.AC2`). Otherwise, for each repository whose last `merge.requested` of the item does not have the same `commit` and `against`, or is followed by an `item.assigned` of the item, and is not followed by a `merge.done` of that repository with no `item.assigned` after it (a request after a recorded merge would send the item back to `ready` with no merge left to record) (`R9.AC7`; only the last request counts, since `merge done` reads the last one; `event-log` refuses a `merge.done` of an item assigned again after its last request, so a request older than the assignment does not count), append `merge.requested` with `repo`, `branch`, `commit`, `against` and `tree` (`R9.AC1`). `git merge-tree --write-tree` needs git 2.38 or later; an older git fails the call with git's message.

`merge done <item> [--repo <repo>]`: with more than one repository and no `--repo`, the call is wrong and names them (`R9.AC6`). The request is the item's last `merge.requested` of that repository; none is refused, and so is a request that a `merge.done` of that repository already follows, since `event-log` records a `merge.done` as an entry of its own and never marks the request as done (`R9.AC5`). The merge commit is the merge of the request: `git -C wt/<repo>/_integration rev-list --first-parent --parents <against>..<integration head>`, read from the oldest line to the newest, gives each commit of the first-parent chain after `against` with its parents; the first whose parents after the first include the requested `commit` is the merge. None is refused (`R9.AC5`). Walking the first-parent chain finds the item's merge also when another item was merged after it, since the assistant merges an independent item as soon as it is ready (PLAN, Integration), and `_integration` only moves forward. `as_predicted` is whether `git rev-parse <merge>^{tree}` equals the request's `tree` (`R9.AC4`).

### Recording the delivery (`delivery.go`, revision `delivery-merged`)

`internal/cli/delivery.go` implements `deliveryMergedCommand` (`Path: []string{"delivery", "merged"}`, `Args: [2]int{1, 1}`, registered in `internal/cli/commands.go#init`). Because `Path` has two words, `cli.Main`'s `lookup`/`mainGroup` handles `factory delivery --help` (`usage: factory delivery <command> [options]`, listing `delivery merged`), `factory delivery` alone (exit 2), and `factory delivery merged --help` (`R14.AC6`). `internal/cli/perm.go` adds `"delivery merged": {assistant}` (`R2.AC11`), and `internal/cli/help.go` adds the example `factory delivery merged 0123abc --link https://example.test/pr/1` right after `merge done` (`R14.AC7`, `R11.AC5`).

`deliveryMerged(c *Context)` runs in this order:

1. **Shape check before any git or Herdr call (`R14.AC3`, `NFR3`):** validate `head := c.arg(0)` against `shaForm` (`^[0-9a-fA-F]{7,40}$` in `internal/cli/scope.go`). Any other string (including `HEAD`, 6 hex digits, or `--output=...` passed after `--`) returns `Wrong(...)` (exit 2 with `usage: factory delivery merged`).
2. **Optional text (`R5.AC1` to `R5.AC4`, `R14.AC1`):** call `c.text()` to read optional `--text` or `--file` (including `--file -` from `Env.Stdin`). Giving both or an unreadable path returns `Wrong(...)` (exit 2); invalid UTF-8 refuses (exit 1).
3. **Actor and role (`R2.AC11`, `R1.AC1`, `R1.AC2`, `R1.AC6`):** call `c.caller("delivery merged")`. Any factory agent pane is refused with `next: factory help <role>`; a foreign pane is refused with `next: factory --help`; only `assistant` passes.
4. **State and `integrated` items (`R14.AC4`):** call `c.state()` and collect `integrated := integratedItems(state)` (every item in `state.Items` with `Phase == "integrated"`, preserving `item.added` order). If `len(integrated) == 0`, refuse naming `integrated` (`command(...)` appends `next: factory help assistant`) before calling git. `event-log` R5.AC18 enforces the same check atomically inside `eventlog.Append` under `state/events.lock`.
5. **Resolve `<head>` in git (`R14.AC1`, `R14.AC5`, `R3.AC5`):** collect the unique repository names from `Worktrees` of all `integrated` items in sorted lexicographic order (`repos`). For each `repo`, find the first existing git worktree (`isWorktree(dir)` from `internal/cli/scope.go`) among `wt/<repo>/_main`, `wt/<repo>/_integration`, and each integrated item's declared `w.Path` for that `repo` (all worktrees of one repository share `.git/objects`). If zero repositories have an existing git worktree on disk, refuse naming `repos`. Otherwise call `git.Resolve(dir, head)` on each found worktree:
   - ignore `git.ErrNotFound` while trying remaining repositories; return any other git error as a refusal;
   - if two repositories resolve `head` to two different 40-digit hashes, refuse naming `head` and both repositories;
   - if no repository resolves `head`, refuse naming `head` and `repos` (noting to fetch the base branch first).
   The resolved value is the canonical 40-digit lowercase hexadecimal commit hash (`R3.AC5`).
6. **Append and print (`R14.AC1`, `R14.AC2`, `R10.AC6`, `R12.AC6`):** build `data := map[string]any{"head": resolved}`, adding `"outcome"` when `c.option("outcome") != ""` and `"link"` when `c.option("link") != ""`. Call `c.write("delivery.merged", "", data, text)`, which writes through `eventlog.Append` and updates the views (`board-views` formats `merged @ <sha7>[: <outcome>][ <link>]` and marks every `integrated` item `delivered`). On a view error, `c.append` records the warning and continues (`R12.AC6`). Send no Herdr prompt or notification (`R10.AC6`). Finally, write `delivered: <id1>, <id2>\n` (in `integrated` order) to `c.Env.Stdout` (`R14.AC2`).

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

`show` reads the log with `eventlog.Read` and folds it with `board.Fold`: it takes no lock and writes no file (`R11.AC2`). It checks its arguments first: an item with `--step`, or a `--step` that is not a round step, is wrong and names `integration`, `test` and `verify` (`R11.AC8`); an item that the state does not have is refused with the list of items (`R11.AC3`). It then prints, as it is, the text of the board of the scope that `board-views` gives for the events read: the board of the item (`R11.AC1`), or of the round step (`R11.AC7`). It computes nothing of the board itself, so the terminal and the file `board/<item>-<feature>.md` cannot disagree (C's R9.AC3), and a removed or stale board file changes nothing. An error of `board-views` for a log that does not read is a refusal that prints it and names `factory log verify`.

`help <role>` prints, for each command that the table of "Who may run what" admits for the role, its usage and one example (`R11.AC4`, `R11.AC5`). The examples are a table of `help.go`, with three overrides: for `reviewer`, `factory paused A --text "…"` without `--commit`; for `tester`, `done`, `blocked` and `paused` with `--step test` and no item, the example of `done` being `factory done --step test --text "3/0/1"` (passed/failed/not tested), where the tester's counts go (STATUS q.27). Another role is wrong and names the six (`R11.AC6`).

### The command to run instead

Every refusal ends with a line `next: <command>`, chosen in this order (`R12.AC2`):

1. the command that does what the caller tried: `factory review submit` for `R2.AC7`;
2. `factory show <scope>`, when the call names a scope that the log has: the holder and step refusals, the git and disk refusals of R3 except at `item add`, the refusals of R8 and R9, `factory show <the other item>` for the shared board path of `R3.AC10`, and the checks of `event-log` that `R12.AC1` reports;
3. `factory <command> --help` for a file that does not fit (`R5.AC5`, `R6.AC2` to `R6.AC4`, `R7.AC7`) and for `item add` (`R3.AC3`, `R3.AC6`, `R3.AC9`);
4. otherwise `factory help <role of the actor>`, `factory help assistant` for the assistant, and `factory --help` for a caller without a role or in a foreign pane (`event-log` R10.AC1: `factory help` alone is a wrong call, `R11.AC6`).

The test table of `R12.AC2` holds the case and the command expected, written by hand.

### Writes that need two appends

`approve` and `merge request` append one event at a time, in the order of `NFR4`. When an append fails after another succeeded, the call returns 1 with a message that names the `seq` of each event written and says to run the same command again (`R12.AC5`). The second run skips what is there: `R8.AC13` for an approval, `R9.AC7` for a request. A view error is not such a failure: the event is written, the call goes on to its second append, and exits 0 with the warning of `R12.AC6`.

## Options Considered

- **The checks of role and holder on the state read before the append (chosen), or inside the lock of the append (rejected).** Inside the lock needs a guard function passed to `eventlog.Append`, a change of the approved interface of `event-log`. The checks of `event-log` already run under the lock; the checks of this feature guard against mistakes (`NFR5`), and the gap between the two is milliseconds.
- **Time limits on a clock passed in (chosen), or `context.WithTimeout` on the machine's clock (rejected).** A real timeout makes the tests of `R1.AC7`, `R10.AC7` and `R8.AC14` wait 10 or 30 seconds, which `NFR2` forbids.
- **`factory help` built from the table of who may run what (chosen), or a text per role (rejected).** A text per role can list a command that R2 refuses to that role; one table cannot (`R11.AC5`).
- **The question of an approval found by its `question` string (chosen), or by a new field of `question.asked` (rejected).** The type of `event-log` has no such field; adding one is a revision of `event-log`. The string is written by the binary in one place, and matched whole.
- **Git through its command line (chosen), or a Go git library (rejected).** A library is an external dependency (`NFR1`), and the factory runs git today.
- **Walden stops at its first refusal (chosen), or runs in every worktree and reports all (rejected).** The rerun of `R8.AC9` only needs the worktrees approved so far, and stopping approves less when the problem is shared.
- **`factory show` prints the text of the board that `board-views` gives (chosen, STATUS q.19), or its own list of the texts in `seq` order (the approved R11.AC1 before this revision).** Design §7 of the round says that `show` gives the board's text; two renderings of one item would disagree on order and on marks, and the reader would not know which one the generated board holds. The cost: this feature now needs C's package, so C's views and text are merged into this worktree before the tasks of `show`, of the views in `append`, of `R12.AC6` and of the closing line of `R6.AC5` (Shared files).
- **The merge of a request found on the first-parent chain after `against` (chosen), or the integration head (rejected).** The head is the item's merge only until the next merge; the assistant merges independent items as soon as they are ready, so `merge done` of the first would be refused for ever. The chain stops at `against`, so a merge of the same commit before the request is not taken.
- **Round and question files decoded into a map and judged by the checks of `event-log` (chosen), or into structs (rejected).** A struct cannot tell a missing boolean or integer from its zero value. The checks of `event-log` already name every field with its path; checking the fields a second time here would be a second table to keep equal.
- **A shared board path refused by `item add` through C's exported path rule (chosen), a copy of the rule in `internal/cli` (rejected), or C's views run on the log with the new event, looking for a path error (rejected).** A copy is a second rule that can drift from the one the views apply (`C1`, `C6`): the case that the views refuse and `item add` accepts is the defect of review finding 3.1. Running the views renders every board for one check, and their error names the path, not the other item that `R3.AC10` asks for.
- **A view error as a warning with exit 0 (chosen), or as a refusal (rejected).** A refusal means nothing was written (`R12.AC1`); an agent that retries after it writes the event twice, or a question with a new number.
- **Resolving `<head>` of `factory delivery merged` against existing git worktrees of the integrated items' repositories (chosen), requiring `--repo` (rejected), or accepting any 7-to-40 hex string without git (rejected).** Accepting an unverified hex string would let typos enter the append-only log and would break `R3.AC5` (40-digit hashes in events) on short hashes. Requiring `--repo` adds friction when `delivery.merged` carries no `repo` field (`event-log` R4, `C6`); checking the sorted repositories of the integrated items (trying `_main`, `_integration`, then item worktrees) works seamlessly for both single-repository and multi-repository rounds.
- **Taking `<head>` as a required positional argument (chosen) vs `--head <sha>` (rejected).** Every other `factory` command with one primary required value (`answer <n>`, `signal <fact>`, `merge done <item>`) takes it positionally, so `factory delivery merged <head>` matches the CLI's style and fails fast on missing arguments (`Args: [2]int{1, 1}`).
- **Letting `internal/cli/items.go#Context.held` rely on `board.ReviewStep` directly (chosen) vs special-casing `integration` or checking caller role inside `internal/cli/items.go` (rejected).** Keeping the single definition of *a review step* (`round0`, `review`, `delta`) in `internal/board/types.go` (`board.ReviewStep`) avoids duplicating step lists across packages (`internal/board/lists.go`). Role-gating `factory done --step integration` to exclude reviewers was also rejected because `integration` carries non-review tasks (integration checks) that any assigned holder may close, while `factory review submit` stays reviewer-only (`R2.AC3`).
- **Validating `verify` commits with `git.IsAncestor(w.dir, "HEAD", full)` against `wt/<repo>/_integration` (chosen) vs accepting any `git.Resolve` object in the repository (rejected) or discovering a release worktree on disk (rejected).** Accepting any object in `.git/objects` would let unmerged item commits and obsolete pre-integration commits pass `verify` (`R3.AC1`). Discovering a release worktree by branch-name convention would couple `internal/cli` to arbitrary release branch names (and fails if the worktree was named differently or removed). Because `_integration` and any release branch share one git object store, `IsAncestor(HEAD, full)` in `wt/<repo>/_integration` accepts `_integration` `HEAD` and every release-branch commit descending from it with zero new git commands and zero worktree-naming assumptions.
- **Updating the single `show` usage line in `internal/cli/testdata/0.6.0/` (chosen) vs exempting `show` in `internal/cli/register_test.go` (rejected).** The `0.6.0` golden files exist to catch accidental drift in command help outputs; when `factory-commands` `R11.AC8` intentionally updates `show`'s usage to `<integration|test|verify>`, updating those seven lines in `testdata/0.6.0/` keeps the contract strict for every other command and keeps `TestCommandRegistration_060Contract` green across all features.

## Simplicity And Elegance Review

- One table says who may run what, and it gives both the refusals and the help. One function appends, so the views of item C are passed in one place, and a view error is told apart in one place.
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
- **`board-views` is late or changes its functions.** The tasks of `show`, of the views in `append` and of `R12.AC6` wait for C's implementation; the other tasks do not. A name or an argument that C's design changes moves only `append.go` and `show.go` (Architecture, "What this feature needs from `board-views`").
- **A view error** leaves the views behind the log until the next append writes them (C's NFR3). The call exits 0 and says which `seq` is written, so the agent does not write it again (`R12.AC6`).
- **A shared board path already in the log.** An `item.added` written before `R3.AC10`, by hand, or by two `item add` that read the state at the same instant leaves two items on one board path: the views write neither board, and every append warns (C's R1.AC5, `R12.AC6`). The log removes no item, so the round lives with it; `R3.AC10` stops only new calls. Accepted: the ids of a round are few and chosen by the orchestrator.
- **A merge made by fast-forward** has no merge commit with the requested commit as a parent, so `merge done` refuses it (`R9.AC5`). The plan merges with `--no-ff`.
- **An unfetched remote merge commit passed to `factory delivery merged`.** If the operator merged on a remote host and the assistant has not run `git fetch`, `git.Resolve` returns `git.ErrNotFound` and `delivery merged` refuses, telling the assistant to fetch the base branch first. Accepted: checking `origin/<base>^{tree}` after the merge already requires fetching first, and verifying the commit prevents typos from entering the append-only log.
- **Concurrent integration between `c.state()` and `eventlog.Append` in `delivery merged`.** Only `assistant` runs `merge done` and `delivery merged`, so concurrent integration does not occur in normal use; `event-log` R5.AC18 still runs atomically under `state/events.lock`.
- **A reviewer assigned an integration review running `factory done --step integration`.** Because `factory done --step integration` accepts any holder (`R2.AC7`), a reviewer who runs `done` instead of `review submit` closes the step without appending a `review.round`, and a later `factory review submit` is refused until `integration` is assigned again. Accepted: the reviewer's role prompt and `factory help reviewer` name `factory review submit`, and `board/step@integration.md` shows the closing line in the log.
- **`verify` commit after `_integration` advances past the release branch's base.** If another item merges into `_integration` after a release branch was cut, commits on the stale release branch no longer descend from the new `_integration` `HEAD` and are refused by `commitOf` (`R3.AC1`). Accepted: the final verify must run on a tree that includes every integrated commit, so refusing a stale release branch catches a real mistake.
- **`factory paused --step verify` without `--commit`.** When `--commit` is omitted, `paused` records the `HEAD` of each `wt/<repo>/_integration` (`Context.heads`), which satisfies `IsAncestor(HEAD, HEAD)`. An implementer pausing on a release branch passes `--commit <release head>`, which `commitOf` accepts. Accepted: `verify` has no fixed release worktree path of its own in the log.

## Verification Plan

Every criterion is proven by a Go test that calls `cli.Main` in the test's process, with buffers for the streams, a fixed `Now`, a controlled `After`, `herdrtest.Fake` and `waldentest.Fake`. Each test is named `TestCommands_R<n>_AC<m>_<What>`, so the line `--- PASS: TestCommands_R<n>_AC<m>_…` is the proof's marker and cannot come from a test of `event-log`, whose tests in the same package are named `TestR<n>_AC<m>_…`. The proofs run `go test -count=1 -run '^TestCommands_R<n>_AC<m>_' -v ./internal/cli`.

- **The fixture.** `harness_test.go` makes a factory folder in `t.TempDir()`: `board/`, `state/`, a `team.tsv` and a `state/panes.tsv` written by the test, and git repositories made with `git init`, commits and `git worktree add`, with `GIT_CONFIG_GLOBAL` and `GIT_CONFIG_NOSYSTEM` set so that the machine's git configuration plays no part. Earlier events are written by the test through `eventlog.Append`, as the acceptance checks say. `run(t, pane, args...)` sets `HERDR_PANE_ID` with `t.Setenv` on every call, to the pane given or to the empty string, never leaving the value of the pane that runs `go test`; it sets `PATH` to a folder of the test that holds only a link to `git` (found once with `exec.LookPath`); it always gives `Env.Herdr` and `Env.Walden` a fake, the test's or a fresh one; and it returns the exit status, standard output and standard error. So no test of `internal/cli` can reach the real `herdr` or `walden`, in a Herdr pane or on CI.
- **The oracles are written by hand:** the events expected, the messages, the closing lines, the commands of the test table of `R12.AC2`, the lists of `factory help` per role. A full commit name and a predicted tree come from the test's own `git rev-parse` and `git merge-tree`, never from `internal/git`.
- **"The log does not grow"** is a comparison of the bytes of `board/events.jsonl` before and after the call.
- **The fakes.** `herdrtest.Fake` records each call with its arguments; it can return an error, block until its context ends, or run a function of the test when called (`R10.AC5`: the function takes a non-blocking `flock` on `state/events.lock` and reads the log). `waldentest.Fake` approves by rewriting `status`, `approved_at`, `last_modified` and `approved_fingerprint` of the front matter and committing nothing, reports in `Status` what the front matter says, and refuses an approval of an approved document; a test can make its status fail, block, or omit a document in a given worktree, and make its approval refuse in a given worktree.
- **The real command lines** are proven by contract tests of `internal/herdr` and `internal/walden`: each puts a small `herdr` or `walden` shell script in a temporary folder, sets `PATH` to that folder and the folder of `sh` alone, and clears `HERDR_PANE_ID`; the script records its arguments and prints the JSON recorded from Herdr 0.9.3 and Walden v0.16.1 on 2026-12-07; the test checks the arguments of each call and the values read (`C3`, `NFR1`). `internal/git` has tests on repositories of the test.
- **The end-to-end proof** builds the binary with `go build -o <tmp>/bin/factory ./cmd/factory` and runs a handover in a factory folder of the test. Each child gets an environment built whole, not inherited: `PATH` is the test's `bin/` (the script `herdr` and `walden`) and the folders of `git` and `sh`, `HERDR_PANE_ID` is set to the pane of the step's agent or to the empty string, `HOME` is a folder of the test, and `GIT_CONFIG_GLOBAL` and `GIT_CONFIG_NOSYSTEM` are set as in the fixture. The test checks at its start that the scripts are in `bin/`. The handover: `item add`, `assign`, `done`, `assign` of `round0`, `review submit`, `ask --approval`, `approve`, `merge request`, `merge done`, then `factory log verify` exits 0 and the log has the expected types in order. It is a Go test, `TestCommands_EndToEnd_Handover`, run with `go test -count=1 -run '^TestCommands_EndToEnd_Handover$' -v ./internal/cli`. Revision `delivery-merged` adds `TestCommands_EndToEnd_DeliveryMerged`, which builds the binary into `t.TempDir()` and runs `merge request` -> `merge done` -> `factory close` (worktrees stay because the item is at `integrated`) -> `factory delivery merged <head> --link ...` -> `factory log verify` -> `factory close` (worktrees are now listed as not needed).

### Testability Matrix

Review of the drafted design. Go 1.22 (the `go` line of `event-log` `C2`; the machine has 1.26), standard `testing` only, so the clock of the limits is the `After` passed in. Footprint for revision `final-verify-step`: `internal/cli/scope.go` (`Context.commitOf`, `Context.scope`, `Context.commits`), `internal/cli/items.go` (`Context.stepScope`, `Context.held`, `assign`, `doneCommand`, `blockedCommand`, `pausedCommand`), `internal/cli/show.go` (`init`, `show`, `joinOr`), `internal/board/lists.go` (`ReviewStep`, `RoundStep`, `RoundStepNames`), `internal/git/git.go` (`Resolve`, `IsAncestor`, read-only), `internal/cli/testdata/0.6.0/` (`command-help.txt`, `help-*.txt`), `assets/factory/roles/orchestrator.md`, and `internal/cli/{items,prompt,views,help,register}_test.go`; every modified symbol is already exercised by existing `internal/cli` tests, so no separate characterization proof is needed. Git 2.38 or later on the machine that runs the tests.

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
| `R2.AC2` | `done A` from `wf-implementer` and `wf-spec`; `done --step test` from `wf-spec` and `wf-tester`; `done --step integration` from `wf-spec` and `wf-implementer`; `done --step verify` from `wf-spec` and `wf-implementer` while `wf-implementer` holds `verify` (`internal/cli/items.go#Context.held`, `internal/cli/scope.go#Context.scope`) | exit, stderr (`next:`), log bytes, last event | stated: non-holder exits 1 with `next: factory show --step verify` (and `integration`/`test`) and log unchanged; holder appends `step.done` with no item and `{"step":"verify"}`; second `done` refused | example | inner loop | none |
| `R2.AC3` | a valid round file from the orchestrator and from the reviewer that holds round 0 of A | exit, log bytes, last type | stated | example | inner loop | none |
| `R2.AC4` | the four commands from the orchestrator, a spec agent, no pane | exit, log bytes, last type | stated | example | inner loop | Walden: seam `Env.Walden` |
| `R2.AC5` | `hold` from a reviewer, the orchestrator, no pane | exit, log bytes, last type | stated | example | inner loop | none |
| `R2.AC6` | `note`, `signal` from each role, a pane without a role, no pane; `show`, `help` from the same | actor of each event; exit | stated | example | inner loop | none |
| `R2.AC7` | `done A --step <step>` for `round0`, `review`, `delta` by the reviewer holding each; `done --step integration` and `done --step verify` by `wf-implementer` and by `wf-reviewer` holding each (`internal/cli/items.go#Context.held`, `internal/board/lists.go#ReviewStep`) | exit, stderr, log bytes, last event | stated: `round0`/`review`/`delta` exit 1 naming `factory review submit` with `next: factory review submit` and log unchanged; `integration` and `verify` exit 0 and append `step.done` with no item for both implementer and reviewer | example | inner loop | none |
| `R2.AC8` | `done A --step tasks` while `design` is held | exit, stderr, log bytes | stated: 1, names `design` | example | inner loop | none |
| `R2.AC9` | `finding leave A 0.2` from a spec agent, no pane, a reviewer, the orchestrator | exit, log bytes, last type | stated | example | inner loop | none |
| `R2.AC10` | a valid round file from a second reviewer while `wf-reviewer` holds round 0 of A; a submit with nothing assigned on A | exit, stderr, log bytes | stated: 1, names `wf-reviewer`; the refusal of `event-log` | example | inner loop | none |
| `R2.AC11` | `delivery merged <head>` from panes of orchestrator, spec, implementer, reviewer, tester, a foreign pane, and without pane (`internal/cli/perm.go`, `internal/cli/delivery.go`) | exit, stderr (`next:`), log bytes, last event type | stated: 1 + `factory help <role>` for agent panes, 1 + `factory --help` for foreign pane, log unchanged; 0 + `delivery.merged` without pane | example | inner loop | none |
| `R3.AC1` | `done` on A with absent sha and `HEAD`; `integration` in `assign`, `paused` and `done` with unmerged sha, `_integration` `HEAD`, and older ancestor; `test` in `done`; `verify` in `assign`, `paused` and `done` with absent sha, unmerged item sha, ancestor strictly before `_integration` `HEAD`, `_integration` `HEAD`, and a release-branch commit descending from `_integration` `HEAD` (`internal/cli/scope.go#Context.commitOf`) | exit, stderr, log bytes, last event | stated: for `verify`, absent/unmerged/older-ancestor refused naming sha with `next: factory show --step verify`; `_integration` `HEAD` and release-branch descendant accepted with 40-digit SHA from test's `git rev-parse` | example | inner loop | none: git repositories of the test |
| `R3.AC2` | round file with an absent sha; an integration round naming an item commit not merged, and the `_integration` `HEAD` | exit, stderr, log bytes | stated: 1, names the sha | example | inner loop | none |
| `R3.AC3` | `item add` with a plain folder, a missing path, a worktree | exit, log bytes, last type | stated | example | inner loop | none |
| `R3.AC4` | `--commit --output=<tmp>/x`, `--commit HEAD` | exit, log bytes, the file `x` | stated: 2, unchanged, no file | example | inner loop | none |
| `R3.AC5` | `done --commit <7 digits>` | the event's commit | reference: the test's `git rev-parse` | example | inner loop | none |
| `R3.AC6` | `item add` with `wt/walden-factory/_integration` | exit, log bytes | stated | example | inner loop | none |
| `R3.AC7` | `assign C` of `requirements` and `preparation` before and after the worktree; `assign` of `integration` without `_integration` | exit, stderr, log | stated: names the path | example | inner loop | none |
| `R3.AC8` | two-repository item, `--commit 66fed9d`, `--commit other=66fed9d` | exit, stderr, log bytes | stated: names both repositories | example | inner loop | none |
| `R3.AC9` | `item add` with `../walden-factory`, an absolute path, `wt/walden/x`, `wt/walden-factory/a/b`; with `wt/walden-factory/x` | exit, stderr, log bytes, last type | stated: 1 naming `wt/walden-factory/<name>`; `item.added` | example | inner loop | none |
| `R3.AC10` | `item.added` of A with feature `event-log` by `eventlog.Append`; `item add A-event --feature log`, `item add a --feature event-log`, `item add a-event` with worktree `wt/walden-factory/log` and no feature; the second again after an `item.dropped` of A; `item add A-event --feature other`; `item add A --feature event-log` | exit, stderr, log bytes, last type | stated: 1 naming `A` and `board/A-event-log.md` for the three and after the drop; `item.added` for `other`; 1 with the message of `event-log`'s id check for the same id | example | inner loop | needs `BoardPath` and `SamePath` exported from C's package (Architecture) |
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
| `R4.AC15` | `assign`/`blocked`/`done` with `--step test`; `assign`/`done` and `assign`/`review submit` with `--step integration`; `assign`/`blocked`/`paused`/`done` with `--step verify` (including while `integration` is open, with a release-branch `--commit` and `--text`); `assign A` with `--step test`, `integration`, `verify` (`internal/cli/items.go`, `internal/cli/scope.go`) | appended events (`item`, `step`, 40-digit `commits`, `text`); exit on item-scoped calls; zero prompts on `done` | stated: `item.assigned`, `step.blocked`, `step.paused`, `step.done` with no item and `verify` (and 40-digit release SHA); `integration` remains open throughout; item-scoped calls exit 1 | example | inner loop | none |
| `R4.AC16` | `done --step design`; `blocked --reason x`; `paused --text x`; `assign --to wf-spec --step design` (`internal/cli/items.go#Context.stepScope`) | exit, stderr, log bytes | stated: 2, names `integration`, `test` and `verify`, usage line, log unchanged | example | inner loop | none |
| `R5.AC1` | `note --file` with backquotes, `$VAR`, a pipe, quotes, Unicode, paragraphs | `text` of the event | reference: the file's bytes | example | inner loop | none |
| `R5.AC2` | the same content on `Env.Stdin` with `--file -` | `text` | reference: the same bytes | example | inner loop | none |
| `R5.AC3` | append from a file, then remove it | log read back; `show` output | reference: the original bytes | example | inner loop | none |
| `R5.AC4` | `--text` and `--file`; an unreadable path | exit, stderr, log bytes | stated: 2, names the path | example | inner loop | none |
| `R5.AC5` | JSON files: wrong kind (`findings[1].severity`), unknown field, a question without `blocking`, a round without `round`, broken JSON | exit, stderr, log bytes | stated: `findings[1].severity`, the unknown field, `blocking`, `round`, the line and column | example | inner loop | none: the two missing fields are those whose zero value the types accept |
| `R6.AC1` | round 0 of A with three findings after one with two | stdout | stated: `0.3`, `0.4`, `0.5` with severities and titles | example | inner loop | none |
| `R6.AC2` | round file with `findings[0].id`; with `counts` | exit, stderr, log bytes | stated | example | inner loop | none |
| `R6.AC3` | second finding with an empty owner | exit, stderr, log bytes | stated: `findings[1].owner` | example | inner loop | none |
| `R6.AC4` | `closes` `0.9` on A; `0.1` twice; `1.9` with no item | exit, stderr, log bytes | stated | example | inner loop | none |
| `R6.AC5` | six rounds: round 0, round 0 with `delta`, round 1 over two repositories, a clean delta, a delta with one minor, a round with no item | stdout | stated: the six lines of the check, the delta with a minor as `DONE A review @ …: 0 blocker, 0 major, 1 minor` | example | inner loop | none |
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
| `R8.AC15` | `item.added` naming `../outside/repo` (through `eventlog.Append`), a clean round 0; a factory folder reached through a symbolic link | exit, stderr, fake calls, log bytes | stated: 1, names the path, no call; the link case approves | example | inner loop | none |
| `R9.AC1` | `merge request` on a clean merge; on a two-repository item | the events | reference: the test's `git merge-tree --write-tree` | example | inner loop | none |
| `R9.AC2` | both branches change one line of `CHANGELOG.md` | exit, stderr, log bytes | stated: names `CHANGELOG.md` | example | inner loop | none |
| `R9.AC3` | no `wt/<repo>/_integration` | exit, stderr, log bytes | stated | example | inner loop | none |
| `R9.AC4` | merge the requested commit; merge after another branch went in; merge, then another branch merged, then `merge done` | `as_predicted`; the merge commit of the event | stated: `true`, `false`, `true`; reference: the item's merge commit from the test's `git rev-parse` at the time of its merge, not the head | example | inner loop | none |
| `R9.AC5` | `merge done B` with no request; with only a plain commit added after the request; a second `merge done B` after the first | exit, log bytes | stated | example | inner loop | none |
| `R9.AC6` | `merge done A` on two repositories; with `--repo walden` | exit, stderr; last event | stated | example | inner loop | none |
| `R9.AC7` | a log with the request of `walden` only; run twice; then an `item.assigned` of a delta and its round, no new commit, run again, then `merge done`; requests at X then Y on one head, the branch moved back to X, run again; `merge request` after `merge done` | events appended; exit | stated | example | inner loop | none |
| `R10.AC1` | `assign` to an agent; to `wf-tester` for `test`; to `wf-implementer` for `verify` (`internal/cli/items.go#assign`) | fake Herdr prompts | stated texts, including `verify` and `factory show --step verify` | example | inner loop | Herdr: seam `Env.Herdr` |
| `R10.AC2` | `answer` of a question asked by the orchestrator | fake prompts | stated | example | inner loop | none |
| `R10.AC3` | a successful `approve` | fake prompts | stated: to the orchestrator, item and phase | example | inner loop | none |
| `R10.AC4` | `ask` blocking for the operator; non-blocking; for the assistant | fake notifications | stated | example | inner loop | none |
| `R10.AC5` | `assign` with a fake that runs a function of the test when called | that function's `flock(LOCK_NB)` result and log read | stated: lock free, event present | example | inner loop | the moment of release is invisible: closed by the fake's function |
| `R10.AC6` | one call of each other appending command, including `delivery merged` | fake records | stated: none | example | inner loop | none |
| `R10.AC7` | fake failing; fake blocking, the test fires `After` | exit, stderr, log; `After`'s limit | stated: 0, names the agent, 10 s | example | inner loop | clock: seam `Env.After` |
| `R10.AC8` | `assign C --step preparation` to the caller | fake records | stated: none | example | inner loop | none |
| `R11.AC1` | four events of A with a text and one of B, appended through the commands with the views of `board-views`; `show A`; the board file removed, `show A` again | stdout | differential: `board/A-<feature>.md` after its first line, written by the views; stated: A's four texts present, B's absent; the same output after the removal | example | inner loop | needs C's views and text: merged before this task (Shared files) |
| `R11.AC2` | `show` and `help` | bytes of `board/events.jsonl` and `state/cursors/` | invariant: unchanged | example | inner loop | none |
| `R11.AC3` | `show Z` | exit, stderr | stated: each item id | example | inner loop | none |
| `R11.AC4` | `help reviewer`, `help tester` | stdout | stated | example | inner loop | none |
| `R11.AC5` | `help <role>` for the six roles | stdout | stated: the six lists written in the test, checked against R2 by hand | example | inner loop | oracle: the lists are written by hand, not read from the table of the code |
| `R11.AC6` | `help operator` | exit, stderr | stated | example | inner loop | none |
| `R11.AC7` | `show --step test` and `show --step verify` on assign, a note on A, `step.paused` / `step.done`, appended with the views (`internal/cli/show.go`, `internal/view`) | stdout | differential: `board/step@test.md` and `board/step@verify.md` (`board-views` R4.AC3) after their first line; stated: holder, instructions and handover/summary present, note on A absent | example | inner loop | needs C's views and text, as `R11.AC1` |
| `R11.AC8` | `show A --step test`; `show --step design`; `show --help`; `TestCommandRegistration_060Contract` (`internal/cli/show.go`, `internal/cli/testdata/0.6.0/`) | exit, stdout, stderr | stated: exit 2 naming `integration`, `test` and `verify`; `show --help` prints `<integration|test|verify>`; 0.6.0 contract passes | example | inner loop | none |
| `R12.AC1` | `note Z --text x` | exit, stderr, log bytes | stated: names `Z` | example | inner loop | none |
| `R12.AC2` | each refusal case of R1 to R14 | stderr `next:` line | stated: the test table | example | inner loop | oracle: the table is written by hand |
| `R12.AC3` | the twenty-one commands with `--help` | exit, stdout, log bytes | stated: 0, `usage: factory` | example | inner loop | none |
| `R12.AC4` | `done A --stepp design`, `done`, `signal a b --source c` | exit, stderr, log bytes | stated: 2, usage | example | inner loop | none |
| `R12.AC5` | `merge request` on two repositories with the second append made to fail; then again | exit, stderr, events | stated | example | inner loop | disk failure on the second append: seam, the test hook of `Context.log` |
| `R12.AC6` | views replaced by a function that returns an error naming `board/A-event-log.md`; `note A`, `assign A … round0`, `approve A design` after `ask --approval` | exit, stderr, events, fake Herdr records | stated: 0, the `seq`, the file, "not be written again"; the prompt sent; `approval` then `question.answered` | example | inner loop | a view that fails after the write: seam, the test hook of `Context.views` |
| `R13.AC1` | `hold --text …`; `hold` | last event; state; exit | stated | example | inner loop | none |
| `R13.AC2` | `resume` after a hold; a second `resume` | last event; state; exit, log bytes | stated | example | inner loop | none |
| `R14.AC1` | `delivery merged <7-digit sha>` with `--outcome`, `--link`, `--text`; bare call; `--file <path>` (then removed) and `--file -` (`internal/cli/delivery.go`) | appended event in log; folded state via `board.Fold` | stated fields and omitted optional fields + reference 40-digit SHA from test's `git rev-parse`; `A` `delivered`, `B` `review` | example | inner loop | none |
| `R14.AC2` | `delivery merged <head>` with `A`, `C` in `integrated` and `B` in `review` (`internal/cli/delivery.go`) | stdout of `cli.Main` | stated: `delivered: A, C\n` (`B` absent) | example | inner loop | none |
| `R14.AC3` | `delivery merged` with `HEAD`, `012345`, `-- --output=<tmp>/x`, no arg, and extra arg (`internal/cli/delivery.go`, `internal/cli/cli.go`) | exit, stderr, log bytes, absence of `<tmp>/x` | stated: 2, `usage: factory delivery merged`, log unchanged, no file created | example | inner loop | none |
| `R14.AC4` | `delivery merged <head>` on empty log, items only in `review`/`ready`, and a second time after `delivered` (`internal/cli/delivery.go`, `internal/board/check.go`) | exit, stderr, log bytes | stated: 1, names `integrated` and `next: factory help assistant`, log unchanged | example | inner loop | none |
| `R14.AC5` | `delivery merged 0123abc`; two-repo round (`walden`, `walden-factory`) with commit in one repo and absent commit; integrated item with no worktree on disk (`internal/cli/delivery.go`, `internal/git/git.go#Resolve`) | exit, stderr, log bytes, appended `data.head` | stated: 1 naming `<head>` and repositories + `next: factory help assistant` on absent/missing; 0 with 40-digit SHA from test's `git rev-parse` when present in one repo | example | inner loop | none |
| `R14.AC6` | `delivery --help` and `delivery merged --help` (`internal/cli/cli.go`, `internal/cli/delivery.go`) | exit, stdout, stderr, log bytes | stated: 0, empty stderr, log unchanged, `usage: factory delivery <command> [options]` listing `delivery merged`, `usage: factory delivery merged` | example | inner loop | none |
| `R14.AC7` | `help <role>` for all six roles; `<example> --help` for `delivery merged` (`internal/cli/help.go`, `internal/cli/perm.go`) | stdout of `help <role>`, exit of `<example> --help` | stated: listed with working example under `assistant`; omitted under the other five roles | example | inner loop | none |

- `R1.AC1` and every criterion that names a pane: the pane comes from the environment. Platform control: `t.Setenv("HERDR_PANE_ID", …)` in the test; no design change. Accepted.
- `R1.AC2`, `R1.AC6`, `R2.AC4`, R10: Herdr is an outside program the proof cannot drive. Change: `Env.Herdr herdr.Client`, with `herdrtest.Fake` (Architecture, "What this feature adds to `internal/cli`"; `C2`). Accepted.
- `R2.AC4`, R8: Walden is an outside program. Change: `Env.Walden walden.Client`, with `waldentest.Fake` that behaves as v0.16.1 (`NFR2`). Accepted.
- `R1.AC7`, `R8.AC14`, `R10.AC7`: a time limit on the machine's clock makes the proof wait. Change: `Env.After func(time.Duration) <-chan time.Time`; the proof records the limit asked for and fires the channel itself. Accepted.
- `R10.AC5`: when the lock is released leaves no trace. Change: none in the product; `herdrtest.Fake` runs a function of the test at the call, which takes `flock(LOCK_NB)` on `state/events.lock` and reads the log. Accepted.
- `R11.AC5`, `R12.AC2`: an oracle read from the code's own tables would pass any table. Change: none; the tests hold their own lists, written by hand from R2. Accepted.
- `R12.AC5`: a failing second append needs a disk failure at one precise write. Change: the unexported interface `Context.log` and a test hook that wraps it (Architecture, "What this feature adds to `internal/cli`"). Accepted. A read-only log was rejected: it fails the first append as well.
- `R12.AC6`: a view that fails after the event is written needs a failure inside the follow-up. Change: the views are the field `Context.views`, which the same test hook replaces. Accepted. A read-only `board/` was rejected: whether the views or the log fail first would depend on C's code.
- `R11.AC1`, `R11.AC7`: an oracle written by hand for a whole board would restate C's views. Change: none in the product; the oracle is the board file that the views wrote in the same test, a second path through C's code, plus texts stated by hand that must be present or absent, and the same output after the file is removed. Accepted.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `actor.go`: `resolveActor` from `HERDR_PANE_ID`, `state/panes.tsv` and Herdr's `agent list` under `Env.After`; `--by`; tests `TestCommands_R1_*` |
| `R2` | `perm.go`, the table of who may run what, and the holder and `board.ReviewStep` checks of `done`, `blocked`, `paused` (`internal/cli/items.go#Context.held`); tests `TestCommands_R2_*` |
| `R3` | `--commit` parsing, `internal/git.Resolve` and, for round steps, `internal/git.IsAncestor` (`IsAncestor(full, "HEAD")` for `integration`/`test`/`review submit`, `IsAncestor("HEAD", full)` for `verify` in `internal/cli/scope.go#commitOf`); the worktree checks of `item add` and `assign`; the board-path check of `item add` with `BoardPath` and `SamePath` of `board-views`; tests on git repositories of the test |
| `R4` | the rows `item add`, `assign`, `done`, `blocked`, `paused`, `note`, `signal`, `drop` (including round steps `test`, `integration` and `verify` in `R4.AC15`, `R4.AC16`, and `assets/factory/roles/orchestrator.md`); tests `TestCommands_R4_*` |
| `R5` | `--text`, `--file`, `--file -` and `decodeStrict`; tests `TestCommands_R5_*` |
| `R6` | `review submit`, its printed ids and closing line, `finding leave`; tests `TestCommands_R6_*` |
| `R7` | `ask`, `ask --approval`, `answer`, `decide`; tests `TestCommands_R7_*` |
| `R8` | `approve.go`, the twelve steps of "`factory approve`", `waldentest.Fake`; tests `TestCommands_R8_*` |
| `R9` | `merge.go` and `internal/git.MergeTree`, `Parents`, `Tree`; tests on repositories with an `_integration` worktree |
| `R10` | `prompt.go` after `append` returns, `herdrtest.Fake`; tests `TestCommands_R10_*` |
| `R11` | `show.go` on `eventlog.Read`, `board.Fold` and the text of a board of `board-views`; `help.go` from `perm.go`; tests `TestCommands_R11_*` |
| `R12` | `Wrong` and `RefuseNext` with a `next:` line in `internal/cli`; the hooks of `Context.log` and `Context.views`; the warning of a view error in `append`; tests `TestCommands_R12_*` |
| `R13` | the rows `hold` and `resume`; tests `TestCommands_R13_*` |
| `R14` | `delivery.go` (`deliveryMergedCommand`, `integratedItems`, `resolveDeliveryHead`), `commands.go`, `perm.go`, `help.go`; tests `TestCommands_R14_*` and `TestCommands_EndToEnd_DeliveryMerged` |
| `NFR1` | only the standard library; `herdr`, `walden` and `git` through `os/exec`; the contract tests of `internal/herdr` and `internal/walden` |
| `NFR2` | `Env.Herdr`, `Env.Walden`, `Env.After`, the two fakes, git repositories in `t.TempDir()`; no test sleeps |
| `NFR3` | argument vectors without a shell; `--commit`, `<head>` of `delivery merged`, and `--feature` checked by pattern before git or Walden; every Herdr text starts with a fixed word; `R3.AC4`, `R5.AC1`, and `R14.AC3` |
| `NFR4` | one `append` per event in the order of NFR4; `R8.AC13` and `R9.AC7` finish a call; `R12.AC5` |
| `NFR5` | the actor rule of `actor.go`; `R1.AC1`, `R1.AC2`, `R1.AC6` |
| `C1` | the commands are rows of `internal/cli` of `event-log` and append through `eventlog.Log.Append` |
| `C2` | `internal/herdr` and `internal/walden`, each with a fake in a `…test` package |
| `C3` | `herdr.CLI` and `walden.CLI` call the commands as they are; contract tests on recorded output |
| `C4` | `factory approve` keeps the checks of `scripts/approve.sh` (steps 2 and 4 to 7, the `wt/<repo>/<name>` check on real paths included); no script changes |
| `C5` | `gofmt -l .`, `go vet ./...`, `go test ./...` before each commit; no binary in the tree |
| `C6` | `append.go` passes the views of `board-views` and reports its view error; `show.go` prints its text of a board; `review submit` prints its closing line (Architecture, "What this feature needs from `board-views`") |

### Shared files

- `internal/cli/` of `event-log` (item A): this feature adds the fields `Herdr`, `Walden` and `After` to `Env`, the error `Wrong` with its exit 2 in `Main`, the new function `RefuseNext` (A's `Refuse` unchanged), and twenty rows to `commands.go`. A is merged first; this worktree already has A's approved design (merge 993b2a1), and the implementation starts on A's implementation.
- The package of `board-views` (item C): this feature calls its views, its text of a board, its closing line of a round and its board path; C changes no file of `internal/cli`. This feature changes one file of C, `internal/view/render.go`, for `R3.AC10` (review finding 3.1): `itemPath` becomes the exported `BoardPath`, `SamePath` is added, and `Render` counts shared paths through it; C's tests are unchanged and pass. C is already integrated, so the change travels in this branch, merged after C; C's evidence goes stale with it and is verified again in the final verify, as after 0f8fb65. Item D (`factory-wait`) changes no file of `internal/view`. **C is merged first** for these: C's implementation of its views, R9 and R5.AC4 is merged into this worktree (`git merge --no-ff`, recorded in both boards) before the tasks of `show` (`R11.AC1`, `R11.AC7`), of the views in `append` (`R12.AC6`), of the closing line (`R6.AC5`) and of the end-to-end proof. B's other tasks do not wait for C. This reverses the order that both designs assumed before STATUS q.19 (B first, C passing its views in `append.go`): B now depends on C.
- `internal/cli/prompt.go` and `internal/herdr`: item D (`factory-wait`) changes the prompts of `R10.AC1` to `R10.AC3` three ways: no prompt to an agent whose wait runs (D's R7.AC3); a record of a delivered prompt under `state/cursors/`, written by the prompting command (D's R7.AC5); the check, the prompt and the record under the addressee's lock `state/cursors/<agent>.lock`, with the folder made when missing and a prompt sent anyway when the lock is not taken (D's R7.AC6 to R7.AC9). It adds `herdr agent wait` and `herdr agent get` to `herdr.Client` and its fake. **B is merged first**, as D's `C2` says. `R11.AC2` of this feature (`show` and `help` leave `state/cursors/` as it was) does not forbid the record: it is written by the commands that prompt, not by `show` or `help`.
- **Revision `delivery-merged` (K1) shared files and merge order:** `internal/cli/commands.go`, `internal/cli/perm.go`, `internal/cli/help.go`, and `internal/cli/help_test.go` (including the `assistant` list of `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun`) are shared with stage-3 items F (`factory-lock`), G (`factory-worktree`), H (`factory-agents`), and I (`factory-setup`), each of which registers new `bin/factory` commands and help entries. **K1 merges first** (Queue order). `.walden/specs/event-log/*` and `internal/board/check.go` are shared with K2 (`done-integration`); **K1 merges first**, and K2 merges `delivery-merged` into its own worktree before revising `event-log`.
- **Revision `done-integration` (K2) shared files and merge order:** `.walden/specs/factory-commands/{requirements,design,tasks}.md` (shared with K1 `delivery-merged`) and `internal/cli/items_test.go` (plus `.walden/specs/event-log/{requirements,design,tasks}.md`, `internal/board/types.go`, `internal/board/lists.go` comment only, `internal/board/check.go`, `internal/board/check_test.go`, and `internal/board/state_test.go` in `event-log`). **K1 merges first** (Queue order); K2 merged `delivery-merged` @ `b832a4f` into its `done-integration` branch at `2469cc9`. K2 edits no files in `internal/cli/{commands,perm,help,help_test}.go`, so it does not overlap with F (`factory-lock`), G (`factory-worktree`), H (`factory-agents`), or I (`factory-setup`).
- **Revision `final-verify-step` (round `wf-r9`, item F) shared files and merge order:** edits `.walden/specs/factory-commands/{requirements,design,tasks}.md`, `internal/cli/scope.go`, `internal/cli/items.go`, `internal/cli/show.go`, `internal/cli/testdata/0.6.0/{command-help,help-assistant,help-implementer,help-orchestrator,help-reviewer,help-spec,help-tester}.txt`, `internal/cli/{items,prompt,views,help}_test.go`, and `assets/factory/roles/orchestrator.md`. None of the other Queue items (`W`, `O`, `S`, `T`, `R`) edits any of these files (`S` leaves `testdata/0.6.0/` and `orchestrator.md` untouched; `O` edits `tests/lint.sh` and `tests/lint.test.sh`; `T` edits `references/` and `assets/factory/PLAN.md`; `R` bumps `SKILL.md` and `CHANGELOG.md` last). Updating the `show` line in `internal/cli/testdata/0.6.0/` keeps `TestCommandRegistration_060Contract` green for `otel-core-and-exporter`, `agent-session-tracing`, `factory-metrics-and-lifecycle`, `factory-costs`, and `factory-serve`. Across item F as a whole, `internal/cli/wait_test.go` is shared with **W** (`factory-wait`): **W merges first**, and F's implementation starts after W is integrated (`PLAN.md`, Queue row 3).
