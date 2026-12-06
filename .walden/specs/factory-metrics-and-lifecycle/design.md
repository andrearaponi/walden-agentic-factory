---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-06T06:59:01Z
last_modified: 2026-12-06T06:59:01Z
approved_fingerprint: sha256:ee955037efe61a08efd3cf8234209fc72841daf13fea26ffb6562bf525bc8905
source_requirements_approved_at: 2026-12-06T06:11:59Z
source_requirements_fingerprint: sha256:4d1b21587ce26f7d7d257692295728ea43e3a5f6cab0d3f557a75b9b08451643
---

# Feature Design

## Architecture

Three scripts change, and one test file is added:

| File | Change |
| --- | --- |
| `scripts/telemetry.py` | a public mode `--sample`, which takes one sample; an option `--sample-interval` of `--daemon`; the daemon takes a sample when it starts and at each sample interval |
| `scripts/agents.py` | `up` runs `bin/telemetry.py --daemon` after it has started the team, when telemetry is enabled |
| `scripts/status.py` | the text has one more line, `telemetry: …`, when telemetry is enabled; `--json` is unchanged |
| `tests/lifecycle.test.sh` | new: the checks of this feature |
| `scripts/telemetry.py`, `tests/lifecycle.test.sh` | revision `item-id-records` (round `wf-r3`): `record_transitions` gives each `item.phase` span record the attribute `factory.item.id`; one check, `c_R4_AC9` |
| `references/running.md` | revision `wf-otel-r2`: in the catalog table of the telemetry section, the row of `review.finding` becomes two rows, `review.finding.opened` and `review.finding.closed`, with the same kind, writer and trace (see "What the revision changes for the checks of other features") |
| `tests/formats.test.sh`, `tests/telemetry-round.test.sh` | revision `wf-otel-r2`: the name `review.finding` becomes `review.finding.opened` in the checks of `otel-docs-and-integration-tests` `R5.AC5` and `R6.AC1` (see "What the revision changes for the checks of other features") |
| `tests/telemetry.test.sh` | two lines: it unsets `HERDR_ENV`, and its check `c_R7_AC4` waits for a span instead of any request (see "What the sampling changes for the tests of `otel-core-and-exporter`") |
| `scripts/telemetry.py`, `tests/lifecycle.test.sh`, `references/running.md` | revision of item F (worktree `continuous-agent-metrics`): `gauges` gives one `factory.agents` point per agent and the point `factory.disk.min_free_gb`; the export of the session files adds the metrics of the responses and the recorded cost of a Claude Code session; four rows of the catalog table (see "Revision of item F") |

```
bin/agents.py up ──(enabled)──► bin/telemetry.py --daemon ──► daemon loop
                                                                 │ at start, then every --sample-interval (60 s)
bin/telemetry.py --sample ─────────────────────────────────────► sample()
                                                                 │
   take state/telemetry/sample.lock ─► T = time of the sample ─► read lifecycle.json
   run bin/status.py --json (60 s, own process group) ──► gauges (R3), Attention logs (R8)
   read board/STATUS.md, board/<item>-*.md, RETRO.md ──► item.phase spans (R4), question and
                                                         decision logs (R5), findings (R6), signals (R7)
   append the records to state/telemetry/events.jsonl (O_APPEND, one write per line)
   write lifecycle.json (write_whole) ─► release the lock
                                                                 │
                         export cycle of otel-core-and-exporter ─► /v1/traces, /v1/logs, /v1/metrics
bin/status.py (text) ──► reads events.jsonl, cursors.json, last.json, daemon.lock: one "telemetry:" line
```

A sample only appends records to the spool. It never talks to the collector: the export cycle of `otel-core-and-exporter` sends its records as it sends any record (`R2.AC2`, `NFR6`). `--once` is not changed, and takes no sample (`R2.AC3`).

**Revision `wf-otel-r2` (item B, worktree `phase-history-and-board-events`).** One more file of `state/telemetry`, the transition log `phases.jsonl`, with its lock `phases.lock`; no new script and no new test file. The sampler appends a line to the log each time it finds an item in another phase, before it runs `bin/status.py`, and derives the `item.phase` spans from the log instead of from `items` of the sampler state. The export cycle reads the log once, under the same lock, and gives each span of a session the phase of its item at the span's start. The logs of the boards name their item, its phase and the span identifier of the `item.phase` span they happened in; a finding has an opening and a closing log; a decision whose question no sample saw writes that question. The functions touched are `sample`, `_board_records`, `load_lifecycle` (which rebuilds the state with fixed keys, and now keeps `asked` and `opened`), `valid_lifecycle` and `Context.__init__`, the place where `agent-session-tracing` gives a span of a session its `factory.item.id` (today `Reader.item_attrs`), and the new `read_transitions`, `phase_line_at` and `phase_span_id`. `agent-session-tracing` is merged here at its approved requirements (8cc87b2, merged as b25827a): its design is not written yet, so the names of its functions in this design are those of today's code and are read again when its design is merged.

**Revision of item F (worktree `continuous-agent-metrics`).** Two changes to the sample and one to the export cycle, in `scripts/telemetry.py` only (`C11`). The sample's `gauges` writes one `factory.agents` point per agent, value 1, and the point `factory.disk.min_free_gb` ("The gauges"). The export of the session files, which `agent-session-tracing` adds as phases 2 and 3 of the export cycle, posts after the spans of each batch the points of the metrics of the responses made from the `gen_ai.chat` records of that batch, and, in the closing pass, the recorded cost of a Claude Code session that has ended ("Revision of item F: the metrics of the responses"). The histograms and sums are built by `histogram_metric` and `sum_metric` of `script-event-hooks` (item E), with its `series` in `cursors.json` for the times of a point. B's branch is merged here at bc71f26 (e517faa), E's at dfc1814 (75f47d0); `agent-session-tracing` is still at its approved requirements (8cc87b2): the names of its phases, its cursor entry and its records are those of its design at the head of its branch (`session-trace-hierarchy`, 7e61355), read without merging, and are read again when its branch is merged here before F's code.

### The command line (`R2.AC1`, `R2.AC5`)

```
bin/telemetry.py --sample
bin/telemetry.py --daemon [--interval SECONDS] [--sample-interval SECONDS]
```

`--sample` is a mode, next to `--once`, `--daemon`, `--stop` and `--status`, and is in the usage. `--sample-interval` is accepted only with `--daemon` (and the internal `--daemon-loop`, which `--daemon` starts with the same value), as a decimal number of seconds that is finite and greater than 0, read as `--interval` is read; its default is 60. Anything else prints the usage on standard error and exits 2, as `otel-core-and-exporter` does for a bad argument: `--once --sample-interval 1`, `--daemon --sample-interval 0` and `--daemon --sample-interval nan` among them. `parse_args` returns the sample interval with the mode and the export interval. The internal modes of `script-event-hooks` (`--now`, `--emit`) keep their own reading of the arguments.

A daemon that already runs keeps its intervals: `--daemon --sample-interval 5` against a running daemon prints `telemetry: a daemon runs (pid N)` and changes nothing, as `--interval` does.

### Taking a sample (`R2`, `R9.AC3`, `R9.AC4`)

`sample(cfg)` returns `(ok, detail, count)`. `--sample` runs it once; the daemon runs it in its loop.

1. **Enabled.** `--sample` reads the settings and returns 0 when telemetry is disabled, before it opens any file under `state/telemetry` and before it runs `bin/status.py` (`R1.AC1`, `R1.AC4`, `NFR2`).
2. **One sample at a time.** `ensure_state()`, then an exclusive, blocking `fcntl.flock` on `state/telemetry/sample.lock` (created when missing), held to the end of the sample. A second sample waits there, and reads the sampler state only after the first has written it (`R9.AC4`).
3. **The time of the sample and the transitions** (`R12`, `R4`). With `sample.lock` held, the sample takes an exclusive `fcntl.flock` on `state/telemetry/phases.lock` (created when missing), then reads `T = time.time()`, reads the Items table of `board/STATUS.md`, reads the transition log, appends one line for each item whose phase is not the last one the log holds for it (or that the log does not hold), appends the `item.phase` span of each phase left to the spool, and releases `phases.lock`; all of this before `bin/status.py` runs. Samples therefore get their times in the order in which they write the log, so the start of an `item.phase` span is never after its end; and an export cycle, which reads the log under the same lock, either reads before `T` was taken, when every span it can see started before `T`, or reads the lines of this sample (see "The phase of a span of a session"). A `board/STATUS.md` that is missing or cannot be read gives no line (`R9.AC5`).
4. **The sampler state** is read from `state/telemetry/lifecycle.json` (format below). A file that is not JSON, or not of that format, is renamed to `lifecycle.json.bad` (`os.replace`) and the sample starts from an empty state (`R9.AC3`); the transition log is not touched, so no phase is lost (`R4.AC8`). *Of that format* is checked field by field, not only as JSON: an object with `version` 1; `items` an object whose values are objects with `phase` a text, `since` a finite number (an `int` or a `float`, not a `bool`) and `entry_seen` a `bool` (a key that the revision no longer writes, still accepted in a file written before it); `questions` an object of texts; `asked` an object of finite numbers; `decisions`, `signals` and `attention` lists of texts; `findings` an object of objects of texts; `opened` an object of objects of finite numbers; `points` a list of pairs `[<text>, <object of texts>]`. A missing key counts as empty; any other type renames the file. A missing file is an empty state.
5. **The answer of `bin/status.py --json`** ("Running `bin/status.py`" below). When it succeeds, the sample builds the gauges of R3 and the Attention logs of R8 from it. When it fails, it builds neither, and keeps the gauge points and the Attention lines of the sampler state as they were (`R2.AC6`).
6. **The boards**, read whatever the answer was (`R2.AC7`): `board/STATUS.md` gives the questions and the decisions (`R5`), its items having given the transitions in step 3; the board of each item gives its findings (`R6`); `RETRO.md` gives the signals (`R7`). A file that is missing, or whose `open` or read raises `OSError`, gives no records, and the part of the sampler state that it feeds is kept as it was (`R9.AC5`). Files are read as UTF-8 with `errors="replace"`, so a byte that is not UTF-8 does not make a board unreadable.
7. **The records are appended** to `state/telemetry/events.jsonl`, each as one line of spool record version 1, `json.dumps(record, ensure_ascii=False, separators=(",", ":"))` and `\n`, with `"v": 1` and times as JSON numbers with 6 decimals. The writer is the one of `script-event-hooks`: one `os.write` per line on a descriptor opened with `O_WRONLY | O_APPEND | O_CREAT` and mode `0o644`. When that feature's code has the append as a function, the sample calls it; it does not write a second writer.
8. **The sampler state is written** with `write_whole("lifecycle.json", …)` of `otel-core-and-exporter`, after the records. A sample that dies between the two writes its records again next time: at least once, as the export is.
9. **The result.** When the answer of `bin/status.py` failed: one line on standard error, `telemetry: bin/status.py --json failed (<why>)`, where `<why>` is `exit <n>`, `no JSON object`, `no answer in 60 s` or `cannot be run: <strerror>`, and exit 1 (`R2.AC8`). An `OSError` on a file of `state/telemetry` is the line `telemetry: cannot write state/telemetry: <strerror>` and exit 1, as everywhere in the script. Otherwise one line on standard output, `telemetry: sample taken (<n> records)`, and exit 0. No exception leaves `main` (it already turns any exception into one line).

### Running `bin/status.py` (`R2.AC6`, `NFR7`)

`subprocess.Popen([ROOT/bin/status.py, "--json"], stdin=DEVNULL, stdout=PIPE, stderr=PIPE, start_new_session=True)`, with the environment of the sample. The file is run as a program, through its own first line, so a stand-in of the tests can be a shell script; it is never imported, so no `__pycache__` is written. `communicate(timeout=60)`:

- `OSError` on start (no file, not executable): failure `cannot be run: <strerror>`.
- `TimeoutExpired`: `os.killpg(pid, SIGTERM)`, `communicate(timeout=2)`, then `os.killpg(pid, SIGKILL)` and `communicate()` when it has not ended: failure `no answer in 60 s`. The group is the one `start_new_session` made, so a stand-in that `exec`s `sleep`, and a child it started, end with it (`R2.AC6`: "no longer running when `--sample` returns"). `bin/status.py` turns `SIGTERM` into an exit and stops its own checks on the way out; `SIGKILL` covers one that does not.
- Any exception while it runs (the daemon's `SIGTERM` handler raises `SystemExit`): the same `killpg` in a `finally`, then the exception goes on.
- Exit status other than 0: failure `exit <n>`.
- Standard output that `json.loads` refuses, or that is not a JSON object: failure `no JSON object`.

The 60 seconds are a constant of the script, `STATUS_SECONDS = 60`, with no option and no variable (`C2`).

### The phase of an item (`R3.AC1`, `R4`)

`phase_of(cell)`: the cell without `*`, `` ` `` and `_`, runs of blanks made one space, stripped and in lowercase; the first of `queued`, `preparation`, `reproduction`, `spec`, `round 0`, `implementation`, `review`, `delta`, `ready`, `integrated`, `delivered`, `merged`, `done`, `dropped` that it starts with, else `other`; then a space becomes `_`. `Spec`, `spec (requirements)` and `**spec**` are `spec`; `round 0 (design)` is `round_0`; `waiting` is `other`. The same function reads the Phase cells of `board/STATUS.md` for R4 and the `phase` of each item of the answer of `bin/status.py --json` for R3, so the two never disagree. `phase` in that answer is the cell without `*` and `` ` ``, which `phase_of` reads as it reads the cell.

### The transition log (`R12`, `R4`)

`state/telemetry/phases.jsonl`: one JSON object per line, UTF-8, ended by `\n`, appended with `write_line` on a descriptor opened `O_WRONLY | O_APPEND | O_CREAT`, mode `0o644`, one `os.write` per line:

```
{"v":1,"time":1764920000.123456,"item":"A","from":null,"to":"spec"}
{"v":1,"time":1764921800.654321,"item":"A","from":"spec","to":"round_0"}
```

`time` is `max(T6, last.time)`, where `T6 = round(T, 6)` of the sample that found the change and `last` the item's last line (`T6` alone for its first line), so the times of one item never go back, even when the wall clock is set back between two samples; `item` the item of `## Items`, `from` the phase it left (`null` for the first line of an item), `to` the phase it entered, both written by `phase_of`. The file is only ever appended to: no code of the script opens it for writing otherwise, renames it or truncates it (`R12.AC3`).

`read_transitions()` returns `{item: [(ns, from, to, time_text)]}`, each list sorted by `ns` with a stable sort (so a line written by hand out of order cannot unsort it, and lines of equal times keep the order of the file), where `ns = ns_of(time)`, `ns_of(seconds) = int(round(seconds * 10**6)) * 1000`, and `time_text = "%.6f" % time`. A line that is not a JSON object, whose `item` or `to` is not a non-empty text, whose `from` is neither `null` nor a text, or whose `time` is not a finite number (not a `bool`), is skipped and stays in the file (`R12.AC4`). A missing file is an empty log; an `OSError` other than a missing file counts as an empty log for the reader and is the error line `telemetry: cannot read state/telemetry/phases.jsonl` for a sample, which then writes no line and no `item.phase` span. The last phase the log holds for an item is the `to` of the last line of its sorted list.

`phase_line_at(log, item, ns)` returns the last line of `item` whose `ns` is not after the given time (`bisect` on the sorted times), or `None`: *the phase of an item at a time* of the requirements.

`phase_span_id(round_id, item, line) = sha("item.phase\0" + round_id + "\0" + item + "\0" + time_text + "\0" + to, 16)`, with `sha` of `otel-core-and-exporter` (all zeros replaced as there). It depends only on the round and on the line by which the item entered the phase, so the sampler can name the span of a phase while the item is still in it, and every run names it alike.

In the sample (step 3 of "Taking a sample"), for each item `i` of `## Items` with phase `p`, and `last` the last line of `i` (or `None`):

- `last` is `None`: append `{time: T6, item: i, from: null, to: p}`; no span.
- `last.to == p`: nothing (`R12.AC2`: a sample that changes no phase does not open the file for writing).
- otherwise: with `t = max(T6, last.time)`, append `{time: t, item: i, from: last.to, to: p}`, then the span record `{"v":1, "kind":"span", "name":"item.phase", "span_id": phase_span_id(round_id, i, last), "item": i, "start": last.time, "end": t, "attrs": {"factory.item.phase": last.to, "factory.item.next_phase": p, "factory.item.phase.entry_seen": last.from is not None, "factory.item.id": i}}` (`R4.AC1` to `R4.AC6`; `factory.item.id` by the revision `item-id-records`, `R4.AC9`). It has no `parent_span_id`: `agent-session-tracing` (`agent-session-tracing#R10.AC4`) exports a spool span without a parent as a child of the `factory.item` span of its item (`R4.AC7`).

The `item.phase` records are appended to the spool right after the lines of the log, still under `phases.lock`. The log line comes first: a sample killed between the two loses that one span (the next sample finds the phase already in the log); the other order would send the span twice with two different ends under one identifier.

**Revision `item-id-records` (round `wf-r3`).** The attribute `factory.item.id` is written into the record, in its `attrs`, by `record_transitions`, the function that builds the record (`scripts/telemetry.py` on `origin/main`; item 0 of the round, which moves the functions of that file into modules beside it, puts it in `scripts/telemetry_phases.py` in its work in progress). Its value is `i`, the same item as the field `item` of the record that gives the span its trace, so the two cannot disagree. The board logs already carry it the same way (`_item_log`, `R14.AC1`). A spool record is version 1 whatever its attributes, so the spool does not change. An `item.phase` record appended before the revision and exported after it has no `factory.item.id`. The documentation step of the round (PLAN, "Integration and delivery") extends the sentence of `references/running.md` section 11, "The phase of an item", that lists what an `item.phase` span carries and names `factory.item.id` only for the board logs: after this revision `factory.item.id` is also on `item.phase`, `lock.run`, the incident logs of `bin/with-lock.sh`, `walden.approve`, `delivery.preflight` and `factory.git.commit` (round 0, finding 0.2). No test reads that text.

`items` of the sampler state is no longer read or written: the log is the one record of phases. A factory whose `lifecycle.json` holds `items` from before the revision starts the log at its first sample after it, as a factory with no state does.

### The phase of a span of a session (`R13`)

`Context.__init__` of the export cycle reads the log: it takes a shared `fcntl.flock` on `state/telemetry/phases.lock` (created when missing; the export cycle has already made `state/telemetry`), reads `read_ns = ns_of(time.time())`, calls `read_transitions()`, and releases the lock. `Context` is built before the session files are read, and an export cycle posts a batch between two files, so a sample of another process (the daemon's while `--once` runs, or `--sample` by hand while the daemon exports) can append a line after that read. So `Context.phase_at(item, start)` first compares: when `start > read_ns`, it reads the log again in the same way and sets `read_ns` anew; then it returns `phase_line_at(self.phases, item, start)`. The log itself is opened read-only and never created (`R12.AC5`). A re-read sets `read_ns` to the present, after every start already written in a file, so an export cycle re-reads only for spans written while it runs: once or a few times, not once per span.

Where `agent-session-tracing` gives a span of a session `factory.item.id` (today `Reader.item_attrs(item, source)`; in its revision the `agent.session`, `agent.turn`, `gen_ai.chat`, `agent.tool_call` and `agent.compaction` spans), it now passes the span's start in nanoseconds, and the attributes get `factory.item.phase` = `ctx.phase_at(item, start).to` when that line exists, and no `factory.item.phase` otherwise (`R13.AC1`, `R13.AC2`). The Phase cell of `board/STATUS.md` is no longer read for a span: `read_items()` keeps the worktree and the holders of each item and drops `phase`.

Why a span gets the same phase in every export (`R13.AC3`): a line is appended under the exclusive lock with a time not before the `T` its sample read under that lock, and the export reads the log under the shared lock, taking `read_ns` while it holds it. Take a span with start `s` and the last read before its lookup, at `read_ns ≥ s` (by the rule of `phase_at`). A line the export did not see was appended after that read, so its sample took `T` after the read: its time is after `read_ns`, hence after `s`, and it does not change the line that holds at `s`. A line appended before the read is in what the export read. Lines are never changed. So a later export, with the cursors removed, finds the same line for the same start. The argument needs the wall clock not to be set back between the read and the sample (Failure Modes And Tradeoffs).

### The board logs in the trace of their item (`R14`, `R5`, `R6`)

The sample keeps the log it read in step 3, with the lines it appended. Every log of `operator.question`, `operator.decision`, `review.finding.opened` and `review.finding.closed` that names an item gets, with `t = ns_of(time)` of the log's own time (`T6` for a finding log, so a log written by the sample that found a change has the same `ns` as that change's line and takes the new phase) and `line = phase_line_at(log, item, t)`:

- `factory.item.id` = the item (`R14.AC1`);
- when `line` is not `None`: `factory.item.phase` = `line.to` (`R14.AC2`), and the field `span_id` of the spool record = `phase_span_id(round_id, item, line)`, which `otel-core-and-exporter` sends as the `spanId` of the log (`R14.AC3`);
- when `line` is `None`: neither (`R14.AC4`).

A log of the round (a question of `all`, a decision whose question no sample recorded with an item) has none of the three.

**Questions found in decisions** (`R5.AC13` to `R5.AC15`). Questions are read before decisions, as today. For a decision line that names a question `n` not in `questions` of the sampler state, the sample first writes an `operator.question` log: time = the decision's asked time, else its decided time, else `T`; attributes `event.name` and `operator.question.number` only, no item, no content; body `question <n>`. Then `questions[n] = ""`, so a question line `- **n** …` found later is not recorded again (`R5.AC1`).

**The asked time of a decision** (`R5.AC8`). When a question line is recorded with an asked time that parses, `asked[n]` = that time. A decision line without `(asked …)` uses `asked[n]` when it has one; `wait_seconds` = `int(decided − asked)`.

**Findings** (`R6`). With `prev = findings[item].get(id)` and `state` the row's state:

| Case | Logs, in this order | Then |
| --- | --- | --- |
| `prev` is `None` | `review.finding.opened`; and when `state != "open"`, `review.finding.closed` with no `review.finding.resolution_seconds` | `opened[item][id] = T6` |
| `prev == state` | none | — |
| `state == "open"` (`prev` another) | `review.finding.opened` | `opened[item][id] = T6` |
| `prev == "open"` (`state` another) | `review.finding.closed`, with `review.finding.resolution_seconds` = `int(T6 − opened[item][id])` when `opened[item][id]` exists | — |
| both other than `open` | none (`R6.AC9`) | — |

Then `findings[item][id] = state`, and `opened[item][id]` holds `T6`. Both logs have time `T6` (`R6.AC6`), the attributes of `R6.AC2`, `review.round` = `int(m.group(1))` when the id matches `^(\d+)\.` (`R6.AC8`), the What cell as `review.finding.text` in `content`, and the body `finding <id> opened` or `finding <id> closed`. Severity: `WARN` for an opening log whose state is `open` and whose severity is `blocker` or `major`, else `INFO` (`R6.AC4`). An `opened` entry written before the revision is missing, so a finding opened then and closed after it has no `resolution_seconds`.

### Reading `board/STATUS.md` (`R4`, `R5`)

The file is cut into sections as `scripts/status.py#sections` cuts it: `## ` headings, and `### ` headings below them, compared in lowercase.

- **Items.** The rows of the table under `## Items`, as `scripts/status.py#items` takes them: lines that start with `|`, at least four cells, not the header (second cell `Item`) and not the separator. The item is the second cell without `` ` ``, `*` and blanks; a row whose item is empty is skipped. The phase is `phase_of` of the fourth cell. This is the rule by which `script-event-hooks` names the item of a worktree (`item-of`), except that `item-of` also keeps only a name made of `[A-Za-z0-9._-]`: an item named with another character is still an item here, as `R4.AC5` asks, and the records that `script-event-hooks` writes from its worktrees go to the trace of the round. That feature's reader of the Items table is used when its code has it as a function; `agent-session-tracing` reads the same table by the same rule, and the merge keeps one reader.
- **Questions.** The lines under `waiting on the operator / blocking` and `waiting on the operator / non-blocking` that start with `- **`, matched with the regular expression `QUESTION` of `scripts/status.py`: number (without `*` and `` ` ``), asked time, item, text. A line that does not match has no number and gives no record. `by_default` is true when the line holds `decided by default:`, ignoring case.
- **Decisions.** The lines under `decisions` that match `^- (\d{4}-\d{2}-\d{2} \d{2}:\d{2})\s*[—–-]?\s*(.*)$`. In the rest of the line: the question is `^question\s+\**([A-Za-z0-9._-]+)`, ignoring case, anchored at the start of the rest as the template writes it (`— question <n> (asked …)`), so `decided without question number` names no question; the asked time is `\(asked (\d{4}-\d{2}-\d{2} \d{2}:\d{2})\)`, as `scripts/metrics.py#ASKED` reads it; the mark is `\((as recommended|changed)\)[\s.]*$`, ignoring case, written in lowercase. The text is the rest of the line after the time and the dash.

### Reading the board of an item (`R6`)

The board of an item is every file of `board/` whose name ends with `.md` and starts with `<item>-` or `<item>.`, in sorted order, as `scripts/status.py#board_of` reads it. The findings are read as `scripts/status.py#findings_without_owner` reads them: a heading whose text, without `#` and blanks, is `findings` in lowercase starts the table, any other heading ends it; the first row that is not a separator is the header, and the columns `Finding`, `Severity`, `What`, `Owner` and `State` are found by their names (without Markdown marks, in lowercase). A row whose Finding cell is empty or starts with `<` is the template's and is skipped. The state is the leading run of letters of the State cell without Markdown marks, in lowercase: `closed @ abc1234` is `closed`, `left: why` is `left`, `**open**` is `open`. The id, the severity (in lowercase) and the owner are their cells without `*` and `` ` ``.

<!-- assumed: "the first word of its State cell" is its leading run of letters, so `left: why` gives `left` and not `left:` (source: the template's State cell, `<open, closed @ sha, or left: why>`). -->

### Reading `RETRO.md` (`R7`)

The lines under `## Signals` that start with `- ` followed by `YYYY-MM-DD HH:MM · `. The line after `- ` is split on ` · `; a line with fewer than four fields is not a signal. The time is the first field, `retro.who` the second, `retro.source` the last, and the fact the fields between them joined with ` · `. The explanation line of the template, which does not start with `- `, is not a signal.

### Times of the boards (`R4`, `R5`, `R7`)

A time `YYYY-MM-DD HH:MM` of a board is local time: `time.mktime(time.strptime(text, "%Y-%m-%d %H:%M"))`, which follows `TZ` and the summer time of that date. A time that `strptime` refuses (`2026-13-40 10:00`) counts as absent: a question takes the time of the sample, a decision and a signal too. `wait_seconds` is `int(decided − asked)`, written only when both the decided time and the asked time parsed, and written as it is, also when it is negative because the board was written so. A decision whose time does not parse takes the time of the sample for its record and has no `wait_seconds`.

### The records of a sample

Every log has `event.name` among its attributes and a body made of metadata only, so that in `metadata` capture no text of a board leaves the machine (`NFR4`). The texts of the boards and of Attention go in `content`, which `otel-core-and-exporter` exports only in `full` capture and cleans like every text.

| Record | Kind, name, time | `item` | Attributes | Content | Body, severity |
| --- | --- | --- | --- | --- | --- |
| phase left | span `item.phase`, start = the time of the log line by which the item entered the phase, end = the time of the line by which it left the phase, `max(T6, start)`, so a wall clock set back never gives an end before the start; `span_id` = `phase_span_id` of that line | the item | `factory.item.phase` (left), `factory.item.next_phase` (entered), `factory.item.phase.entry_seen` (bool: the line had a `from`) | — | — |
| question | log, time = asked time, else `T` | the bracket item when it is an item of `## Items`, else none | `event.name` = `operator.question`, `operator.question.number` (text), `operator.question.blocking`, `operator.question.by_default` (bools); with an item, those of "The board logs in the trace of their item" | `operator.question.text` | `question <number>`, `INFO` |
| question found in a decision | log, time = the decision's asked time, else its decided time, else `T` | none | `event.name` = `operator.question`, `operator.question.number` | — | `question <number>`, `INFO` |
| decision | log, time = decided time | the item recorded with its question, else none | `event.name` = `operator.decision`; `operator.question.number` when named; `wait_seconds` (int) when its decided time and an asked time (its own, else the recorded one) parsed; `operator.decision.outcome` when marked; with an item, those of "The board logs in the trace of their item" | `operator.decision.text` | `decision of question <number>` or `decision`, `INFO` |
| finding opened | log, time = `T6` | the item of the board | `event.name` = `review.finding.opened`, `review.finding.id`, `.severity`, `.owner`, `.state`, `review.round` when the id has one; those of "The board logs in the trace of their item" | `review.finding.text` (the What cell) | `finding <id> opened`; `WARN` when the state is `open` and the severity `blocker` or `major`, else `INFO` |
| finding closed | log, time = `T6` | the item of the board | as an opening log, with `event.name` = `review.finding.closed` and `review.finding.resolution_seconds` (int) when an earlier sample opened it | `review.finding.text` | `finding <id> closed`, `INFO` |
| signal | log, time = the line's time | none | `event.name` = `retro.signal`, `retro.who`, `retro.source` | `retro.fact` | `signal from <who>`, `INFO` |
| Attention | log, time = `T` | none | `event.name` = `factory.attention` | `factory.attention.text` | `attention`, `WARN` |
| gauge | metric, time = `T`, `unit` of the table of R3 | — | as the table of R3 | — | — |

An empty attribute text (an owner cell that is empty) drops the attribute. An `item.phase` span carries the `span_id` of `phase_span_id`, and a board log of an item the `span_id` of the `item.phase` span it happened in ("The board logs in the trace of their item"); the other records carry none, and the exporter derives the identifier of a span from its place in the spool.

### The gauges (`R3`)

From the answer `d` of `bin/status.py --json`, all with time `T`:

| Metric | Points |
| --- | --- |
| `factory.items` (`{item}`) | one per value of `phase_of(i["phase"])` over `d["items"]`, with its count |
| `factory.agents` (`{agent}`) | revision of item F: one per entry `a` of `d["agents"]` whose `name` and `status` are texts: `agent.name` = `a["name"]`, `agent.role` = `a["role"]` when it is a non-empty text (the requirements' table: when its row has a role), `agent.status` = `a["status"]`, value 1 (`R3.AC2`). Before the revision, one per status with its count |
| `factory.questions.blocking`, `factory.questions.non_blocking` (`{question}`) | `len(d["waiting"]["blocking"])`, `len(d["waiting"]["non_blocking"])` |
| `factory.lock.held_seconds` (`s`) | one per entry of `d["resources"]` with `state` `held` whose `owner` has, as its second word, a time that `%Y-%m-%dT%H:%M:%SZ` or `%Y-%m-%dT%H:%M:%S` reads (as UTC, as `scripts/status.py#held_too_long` reads it): `lock.resource` = `name`, `lock.held_by` = `by`, value `max(0.0, round(T − since, 3))`, so an owner time ahead of the clock gives 0, never a negative value. No time: no point (`R3.AC6`) |
| `factory.disk.free_gb` (`GBy`) | `d["disk_free_gb"]`, when it is a number |
| `factory.disk.min_free_gb` (`GBy`) | revision of item F: `disk_limit()`, which reads `FACTORY_LOW_DISK_GB` from the sample's own environment as `scripts/status.py` reads it, `int(os.environ.get("FACTORY_LOW_DISK_GB") or 20)`, when the answer is a dict; a value that `int` refuses gives no point (`bin/status.py` has failed on it already, `R2.AC6`) (`R3.AC12`) |
| `factory.attention.count` (`{line}`) | `len(d["attention"])` |

A value that is not a list or a dict where one is expected (an answer of another shape) gives no point for that metric, and the others are written. Each point is remembered in the sampler state as its metric name and its attributes. A point that the last successful sample remembered and this one does not have is written once with the value 0, with the `unit` of its metric in the table above (`R3.AC9`), and is not remembered (`R3.AC11`); the metrics without attributes always have their point, so only `factory.items`, `factory.agents` and `factory.lock.held_seconds` ever get one. `UNITS` gains `factory.disk.min_free_gb` = `GBy`. The first sample after the revision of item F finds, in the `points` of `lifecycle.json`, the `factory.agents` points with `agent.status` only, and writes each once with the value 0, so the series per status close and the series per agent start.

### Revision of item F: the metrics of the responses (`R15` to `R18`)

**Where.** `agent-session-tracing` sends the records of a session file in batches (its "Batches"): in phase 2, from the file's cursor; in phase 3, the closing pass, for a file that has ended or in a final cycle. After the request of a batch to `/v1/traces`, and before the file's entry is saved, the export posts to `/v1/metrics` the metrics that `response_metrics(records, cost)` builds; with no point, no request. The entry, the tree and the `series` of `script-event-hooks` are saved in the one `write_whole` of `cursors.json` that follows, after every request of the batch got a 2xx. A failed request stops the cycle as for the spans and saves nothing, so the next cycle makes the same records, from the same lines, and the same points, whose times come from the records and the saved `series` (`R18.AC1`). A batch is the unit of "the same cycle" (`R15.AC1`, `R16.AC1`, `R17.AC1`): its points leave just after its spans.

**The observations,** from each record of the batch named `gen_ai.chat`:

| Metric | Observation | Attributes |
| --- | --- | --- |
| `gen_ai.client.token.usage` (`{token}`) | four: the integer attribute `gen_ai.usage.input_tokens` with `gen_ai.token.type` = `input`, `gen_ai.usage.output_tokens` with `output`, `gen_ai.usage.cache_read.input_tokens` with `cache_read`, `gen_ai.usage.cache_creation.input_tokens` with `cache_creation`; an attribute that is absent or not an `int` gives no observation | `gen_ai.operation.name`, `gen_ai.provider.name`, `gen_ai.token.type`, and `gen_ai.request.model`, `agent.name`, `factory.item.id` when the record has them |
| `gen_ai.client.operation.duration` (`s`) | one: `max(end − start, 0) / 10⁹` | `gen_ai.operation.name`, `gen_ai.provider.name`, and `gen_ai.request.model`, `agent.name`, `factory.item.id` when present |
| `factory.cost.usd` (`{USD}`) | one, when `factory.cost.estimated_usd` is a number: that number, or 0 when it is below 0, so the monotonic sum never goes down (as `script-event-hooks` counts a negative amount; `R17.AC3` wins over `R17.AC1` there, the note of `R17`) | `gen_ai.provider.name`, and `gen_ai.request.model`, `agent.name`, `factory.item.id` when present |

`factory.item.id` is the record's `item` (`None` in the trace of the round), the other attributes are read from the record's `attrs`, and an empty text drops its attribute. Observations with the same attributes in one batch make one point (`R16.AC1`: two responses, one point of `count` 2). The token histogram has the bounds `[1, 4, 16, 64, 256, 1024, 4096, 16384, 65536, 262144, 1048576, 4194304, 16777216, 67108864]` (`R15.AC4`), the duration histogram `[0.01, 0.02, 0.04, 0.08, 0.16, 0.32, 0.64, 1.28, 2.56, 5.12, 10.24, 20.48, 40.96, 81.92]` (`R16.AC3`): the bounds of the OpenTelemetry semantic conventions for generative AI client metrics. `histogram_metric` puts a value in the first bucket whose bound is not below it. The start and end of an observation are those of its record, and "Times of a point" of `script-event-hooks` applies as it is: a point starts at the time of the last point of its series. That rule assumes the observations of a series arrive in time order, which session files do not always give (Failure Modes).

`sum_metric` of `script-event-hooks` writes `asInt`. The cost is a decimal, so it takes one more parameter, `value_key="asInt"`; `factory.cost.usd` passes `"asDouble"`, with the sum of the observations as a `float` of their `Decimal` sum, so 0.033317 + 0.010000 is 0.043317 (`R17.AC1`). The callers of `script-event-hooks` are unchanged.

**The recorded cost of a Claude Code session** (`R17.AC5` to `R17.AC8`). The `session` object of a Claude Code file's cursor entry (`agent-session-tracing`, "The cursor of a session file") gains two fields:

- `cost`: `str()` of the number in `totalCostUSD` of the last line of type `cost-state` read so far, read with `_number` of `otel-core-and-exporter` as `agent-session-tracing` reads every number (its reader parses lines with `parse_float=Decimal`, so a number is an `int` or a finite `Decimal`, never a `bool`), or `null` when that line has none (a text, `null`, a `bool`) or no such line was read. The reader sets it at each such line, in phase 2 and in the closing pass; a pi file never has it;
- `cost_added`: the decimal text of the cost already added to `factory.cost.usd`, `"0"` when absent.

`agent-session-tracing`'s closing pass takes a file that has ended "and has something open"; a Claude Code file whose `cost` is above `cost_added` counts as having something open, so a session file whose last line is a `cost-state` line read after its sessions were delivered still gets its cost. In the closing pass, after its step 3, for a Claude Code file whose `cost` is a number above `cost_added`, `response_metrics` gets one more observation of `factory.cost.usd`: `Decimal(cost) − Decimal(cost_added)`, with `gen_ai.provider.name` = `anthropic`, `agent.name` = the file's `agent` when known, and `factory.item.id` = the `item` of `last`, the last response of the file, when it is an item; start and end = the file's `time` (its last line). Its step 5 saves `cost_added` = `cost` with the entry. When the closing pass of a file has no record to send (its `turn` is `null` and its `traces` empty, as for a `cost-state` line read after its sessions were delivered) but has a cost to add, the cost point is posted alone to `/v1/metrics`, and the entry, with `cost_added`, is saved after its 2xx. So:

- a file that has not ended adds nothing (`R17.AC4`, `R17.AC5`);
- the cost is added in the cycle that finds the file ended, or in the final export (`R17.AC5`);
- the point has no `gen_ai.request.model`, and the item of the last response (`R17.AC6`);
- a file that grows and ends again adds `cost − cost_added`; a cost that did not grow adds nothing; `cost_added` lives in `cursors.json`, so a daemon stopped and started, a second `--once` or a `--final` add nothing more (`R17.AC7`);
- no `cost-state` line, or a last one without a number, gives `cost` = `null` and no observation; the spans and the token points of the file are sent as without it (`R17.AC8`).

A number read by `_number` is the `Decimal` of the text the CLI wrote, so `1.1299910000000002` is kept as written and the sums add no binary rounding; the subtraction `Decimal(cost) − Decimal(cost_added)` is exact.

A cycle that sends no `gen_ai.chat` record and finds no Claude Code file ended with a cost to add makes no observation, so no `/v1/metrics` request of these metrics (`R18.AC2`). The attributes of the points are names of agents, providers, models, token types and items only: no conversation, response identifier, path or text (`NFR9`); they pass through `attribute_list` and the cleaner of `otel-core-and-exporter`, as every attribute does, except `gen_ai.token.type`. Its value is one of four literals of the code (`input`, `output`, `cache_read`, `cache_creation`), never data, and the cleaner's rule of secret names (a name that holds `token` not followed by a letter, `otel-core-and-exporter`, "Cleaning a text") would replace it with `[REDACTED]`, so the four series of a response would get the same attributes and merge into one point that adds every kind of token. So `response_metrics` builds the attributes of each observation as the callers of `script-event-hooks` do (`_point_attributes`: the cleaned list of `attribute_list(…, cfg.cleaner)` for the other names), and appends to the list of a token observation the item `{"key": "gen_ai.token.type", "value": {"stringValue": <the literal>}}`, which does not pass through the cleaner. `histogram_metric` is E's, unchanged: it groups observations on their cleaned lists, so two values that clean to the same text still make one point. This does not depart from `R4.AC3` of `otel-core-and-exporter` ("the value of a key named like a token" is replaced in an exported text): its whole-value rule covers an attribute of a record's `attrs` or `content`, or of the resource (its design, "Cleaning a text"), and the token type is none of those: the export writes it from a literal of the code, not from a record. The rule of `otel-core-and-exporter` is not changed, so a spool attribute of that name, from `--emit` or any writer, is still redacted (dispatch of the operator's question 101, option A).

### The sampler state (`R4` to `R9`)

`state/telemetry/lifecycle.json`, written whole:

```
{"version": 1,
 "questions": {"<number>": "<item>" | ""},
 "asked":     {"<number>": <asked time of its question line>},
 "decisions": ["<key>", ...],
 "findings":  {"<item>": {"<finding id>": "<state>"}},
 "opened":    {"<item>": {"<finding id>": <T of its last opening log>}},
 "signals":   ["<key>", ...],
 "points":    [["<metric>", {<attributes>}], ...],
 "attention": ["<key>", ...]}
```

A file written before the revision may also hold `items`, which is accepted and no longer read or written.

A key is `sha256` of the line (or Attention text), without its line end, cut to 32 hex characters: the state keeps no text of a board. How a sample uses it:

- **Items (`R4`, `R12`).** Not in the sampler state: in the transition log ("The transition log").
- **Questions (`R5.AC1` to `R5.AC6`, `R5.AC13`).** A number not in `questions` → one record, and `questions[number]` = its item when it is an item of `## Items`, else `""`; `asked[number]` = its asked time when it parsed. A number that moves from Blocking to Non-blocking is the same question. A number first found in a decision line is recorded with `""` ("The board logs in the trace of their item").
- **Decisions (`R5.AC7` to `R5.AC12`).** A key not in `decisions` → one record, and the key is added. Questions are handled before decisions, so a question and its decision found by the same sample share the item.
- **Findings (`R6`).** The table of "The board logs in the trace of their item"; `findings[item][id]` holds the last state, `opened[item][id]` the time of the last opening log.
- **Signals (`R7`).** As decisions.
- **Attention (`R8`).** A key not in the `attention` of the last successful sample → one record. Then `attention` becomes the keys of this answer: a line that went away and comes back is new again (`R8.AC2`).
- **Points (`R3.AC11`).** Replaced by the points of this answer.

Lists and maps grow with the round: rotating them is out of scope.

### The daemon (`R2.AC4`, `R2.AC9`)

`daemon_loop(cfg, interval, sample_interval)`:

```
next_sample = now()                      # a sample when the daemon starts
loop:
    if now() >= next_sample:
        began = now(); ok = sample(cfg)  # except Exception (Fatal included): the daemon goes on
        next_sample = began + sample_interval
        a line in daemon.log when ok differs from the last sample's
    export_pass(cfg)                     # as before
    sleep(min(interval, max(0, next_sample - now())))
```

`now()` is `time.monotonic()`, so a step of the wall clock does not move the schedule. A sample that took longer than the interval is followed by the next at once. The export follows each sample in the same turn, so its points leave within one cycle. A sample that fails, or raises an `Exception` (`Fatal` of `otel-core-and-exporter` included), writes `sample failed: <detail>` in `daemon.log` once, and the daemon keeps its schedule (`R2.AC9`). The loop catches `Exception`, never `BaseException`: the `SystemExit` that the daemon's `SIGTERM` handler raises still leaves `sample()`, runs its `finally` (the `killpg` of `bin/status.py`) and stops the daemon. `start_daemon` passes `--sample-interval` to `--daemon-loop` with `repr()`, as it passes `--interval`.

### `bin/agents.py up` (`R10`, `R1.AC2`)

At the end of `cmd_up`, after the loop that starts the agents and after `cmd_list()`: `start_telemetry_daemon()`.

- It uses the enabled check that `script-event-hooks` adds to `scripts/agents.py` (the environment, else its `settings()`, the rule of `otel-core-and-exporter`). Disabled: it returns and runs nothing (`R1.AC2`).
- Enabled: `subprocess.run([ROOT/bin/telemetry.py, "--daemon"], stdin=DEVNULL, capture_output=True, text=True, timeout=30)`. `--daemon` returns once its child wrote `daemon.pid`, within 10 seconds, and the child's output goes to `daemon.log`, not to this pipe.
- Exit 0: each line of its standard output is printed on standard output: `telemetry: daemon started (pid N)` or `telemetry: a daemon runs (pid N)` (`R10.AC2`).
- Exit other than 0, `OSError` (no `bin/telemetry.py`, not executable) or `TimeoutExpired`: one line on standard error, `agents: the telemetry daemon did not start (<the last line of its standard error, or "exit <n>", or "no bin/telemetry.py", or "no answer in 30 s">): bin/telemetry.py --daemon starts it` (`R10.AC4`). `cmd_up` returns as before and `main` returns 0 (`R10.AC3`, `NFR3`).

`up --dry-run` returns before it; a refused `up` (`already running`, a bad row, a name taken) dies before it; an agent that fails to start makes `start_agent` die before it; `add`, `remove` and `list` never reach it (`R10.AC5`). The daemon runs with the environment of `bin/agents.py`, so a daemon that `up` started inside Herdr samples with `HERDR_ENV` set, as `bin/status.py` needs.

### `bin/status.py` (`R11`, `R1.AC3`)

`telemetry_line()` returns the line, or `None`; `main` says it with `say` after the last events, before the Attention block when there is one, so it is printed in the text only and never in `--json` (`R11.AC2`). The keys of the JSON object and `format` 1 are not touched.

- **Enabled** is the rule of `otel-core-and-exporter`, read with the script's own `setting()`: for `OTEL_EXPORTER_OTLP_ENDPOINT` and `OTEL_SDK_DISABLED`, the environment when the name is in it, even empty, else `setting(name)`. Disabled: `None`, and nothing under `state/telemetry` is opened (`R1.AC3`).
- **Pending bytes**: the size of `state/telemetry/events.jsonl` (0 when missing) minus the offset of `sources["events.jsonl"]` in `cursors.json`, or the whole size when the file is missing, cannot be parsed, has no entry, or its offset is above the size: the rule of `bin/telemetry.py --status`.
- **Daemon**: `daemon.lock` opened `O_RDONLY` without creating it, `fcntl.flock(LOCK_EX | LOCK_NB)`: refused means a daemon runs, and its pid is read from `daemon.pid`; taken means none runs, and it is released at once. A missing file means none runs.
- **Last export**: `last.json`'s `time` (local, `%Y-%m-%d %H:%M:%S`), `ok`, and `detail`, cut to 120 characters; a missing file is `no export has run yet`; a file that cannot be parsed is `last export cannot be read`.

```
telemetry: 300 bytes not exported, daemon not running, last export 2026-12-04 11:29:55 failed (traces: HTTP 503)
telemetry: 0 bytes not exported, daemon running (pid 4242), last export 2026-12-04 11:30:12 ok
telemetry: 0 bytes not exported, daemon not running, no export has run yet
```

Every read catches `OSError` and `ValueError` and says what it could not read, so the line is printed and `bin/status.py` exits 0 (`R11.AC4`). It reads only: no file is opened for writing, and a lock taken to test it is released, so `state/telemetry` is left as it was (`R11.AC3`).

### What the sampling changes for the tests of `otel-core-and-exporter`

The daemon now takes a sample when it starts, so a daemon of `tests/telemetry.test.sh` appends metric records and sends a `/v1/metrics` request in its first cycle. Read against that file:

- `c_R7_AC4` waits for one request (`wait_reqs "$M_DIR" 1`) and then expects the spans received to be `late`. When the span is appended after the first sample has been written, the first request is the metrics one and the check fails. Change: it polls, with the same limit, until the spans received are `late`.
- `c_R4_AC7` reads the count of requests, appends the span `k3` and waits for one more request (`wait_reqs "$M_DIR" $((n + 1))`). The daemon's first `/v1/metrics` request can meet that count before `k3` is sent, so the check would stop the daemon without proving that its export of `k3` kept the header value out. Change: it polls, with the same limit, until a span named `k3` was received.
- `c_R6_AC5` and `c_R7_AC7` look only at spans, or wait for a count after which the spans are already in (an export sends the traces of a batch before its logs and metrics): unchanged. `c_R7_AC5` counts `--daemon-loop` processes; `bin/status.py` is not one: unchanged.
- The file unsets `HERDR_ENV` with the other variables it unsets, so the `bin/status.py` that a daemon runs never asks a real Herdr when the tests run inside one.

`tests/hooks.test.sh` of `script-event-hooks` (B's approved tasks, task 7: the functions `c_R8_AC1` to `c_R8_AC3`) runs `bin/agents.py up` while telemetry is enabled, against a listening mock collector. With this feature `up` starts `bin/telemetry.py --daemon` there, in a new session: a daemon that no check tracks or stops would outlive the test file, export beside the check's own `--once`, and add `factory.attention` logs and metrics to what the mock receives. Change to that file, made in this feature after B's code is merged here (B is merged before D's code is written): each check that runs `up` while enabled adds the pid of `state/telemetry/daemon.pid` to `BG_PIDS` as soon as `up` returns, and ends with `$F/bin/telemetry.py --stop`; and `c_R8_AC1` to `c_R8_AC4` count only the logs whose `event.name` is `agent.lifecycle`. `c_R8_AC5` runs `up --dry-run`, which returns before the start: unchanged. `c_R9_AC4` starts its own daemon, tracked, and checks pids: unchanged. `tests/sessions.test.sh` of `agent-session-tracing` waits for spans by their identifiers and unsets `HERDR_ENV`; its `c_R4_AC7` asserts `factory.item.phase` = the board phase on turns, which the revision of `agent-session-tracing` removes from its `R4.AC7` (see the revision section below). Each file is read again when it is merged.

### What the revision changes for the checks of other features

Revision `wf-otel-r2`. `C9` lets the revision change the test files that check `scripts/telemetry.py`; three of them read names or values that it changes:

- **`otel-docs-and-integration-tests`.** Its approved `R5.AC5` asks a sample for one `review.finding` log of a finding row, and its `R6.AC1` lists `review.finding` among the logs of item `A`; `tests/formats.test.sh` (the check of `R5.AC5`, which selects records by `event.name`) and `tests/telemetry-round.test.sh` (the tuple `LOGS4` of the logs that `c_R6_AC1` expects) match that name exactly. With this revision a new open finding row gives one `review.finding.opened` log with the same four attributes, so the revision also revises that specification in this worktree: `R5.AC5` and `R6.AC1` name `review.finding.opened`, and the rows of its design that state the expected name (Verification Plan and Testability Matrix) follow, by its own path (`walden reconcile`, then each changed phase brought to review again). The code of this feature changes the name in those two test files: `review.finding` → `review.finding.opened` in the selector of the `R5.AC5` check and in its check text, and in `LOGS4`. Its approved `R6.AC9` checks that every name the round receives is a first cell of the catalog table of the telemetry section of `references/running.md` (`tests/telemetry-round.test.sh`), and with `R6.AC1` the round now receives `review.finding.opened`. So this revision also changes that table: the row of `review.finding` (log; a sample of `bin/telemetry.py`, from the board of an item; the item) becomes two rows with the same cells, one for `review.finding.opened` and one for `review.finding.closed` (a round can receive both), and the catalog in the design of `otel-docs-and-integration-tests` follows. That is the one exception to documentation being out of scope (requirements, Out Of Scope); the rest of `references/running.md` is left to the documentation of the round (Failure Modes And Tradeoffs).
- **`agent-session-tracing`.** Its revision (item A) removes `factory.item.phase` from its `R4.AC7`, so its tasks change or drop the assertions of the board phase in `c_R4_AC7` of `tests/sessions.test.sh` (`tests/sessions.test.sh:740-743` at 8cc87b2). This feature depends on that: A is merged before B's code is written, and when A's branch is merged again at its approved design and tasks, B checks that its tasks do so. If they do not, B's tasks change that check: the phase of a turn then comes from the transition log, which `c_R4_AC7` does not write, so its assertions of `factory.item.phase` are removed and `R13` of this feature proves the phase.

- **Revision of item F.** `tests/telemetry-round.test.sh#c_R6_AC7` asks for a point of each of the seven metrics of before, as a subset: an eighth is allowed. Its `R6.AC9` checks the names a round receives against the first cells of the catalog table, and a round now receives `factory.disk.min_free_gb`, and the metrics of the responses when it has session files: the revision adds the four rows (log kind `metric`; writer: a sample of `bin/telemetry.py`, from `bin/status.py --json`, for the disk limit; the export cycle of `bin/telemetry.py`, from the session files, for the three others; trace: none, a metric has no trace), and keeps every row that A, B and E add. `tests/sessions.test.sh` counts requests only to say that a run sent nothing, or something more (`nreq`): a batch that sends spans now also sends metrics, and a run that sends nothing still sends nothing; its checks select requests by path (`reqs("/v1/traces")`). Read again when A's code is merged.

### Tests

`tests/lifecycle.test.sh` follows the frame of `tests/telemetry.test.sh`: `bash tests/lifecycle.test.sh <criterion> …` runs only the named criteria and fails on an unknown name; one function per criterion, each with its own scratch factory (`tests/lib.sh#new_factory`); each check ends its name with `(factory-metrics-and-lifecycle <criterion>)`; the function ends with `ok    criterion holds (factory-metrics-and-lifecycle <criterion>)` only when at least one check ran and none failed; run whole, the file ends with `every criterion of factory-metrics-and-lifecycle holds (68)`.

- It unsets every `OTEL_*`, `FACTORY_OTEL_CAPTURE`, `HERDR_ENV` and proxy variable and sets `no_proxy=127.0.0.1`, as `tests/telemetry.test.sh` does. A check enables telemetry with the endpoint of a mock collector (`tests/mock-collector.py`) on the command line.
- It writes the boards itself: rows of `## Items`, question lines, decision lines, findings rows, signal lines, in the formats of the templates of `assets/factory/`.
- Stand-ins: `bin/status.py` replaced by a shell script (exits 1; prints `not json`; writes its pid and `exec sleep 300`; sleeps 1 second and `exec`s the real one, kept beside it); `bin/telemetry.py` replaced by a script that appends its arguments to a file, or that exits 1, or removed; the Herdr of `tests/agents.test.sh`, copied, whose state file the test can also write (agent statuses, panes), with `state/panes.tsv` written to match; a held lock written in the scratch lock folder (`owner` line with a UTC time chosen by the test); a dirty resource (`<name>.dirty`).
- Observation: the lines of `state/telemetry/events.jsonl` (spool record version 1 is a public format), and what a backend receives: `$F/bin/telemetry.py --once`, then the requests that the mock recorded. Output, exit status and files of `state/telemetry` for the command line, `bin/agents.py` and `bin/status.py`.
- Expected values come from the test: the texts and times it wrote, numbers of the requirements, its own clock readings, `df -Pk "$F"` for the free disk (its `Available` column counts 1024-byte blocks, converted to decimal gigabytes as `bin/status.py` computes `disk_free_gb`: `available × 1024 / 10⁹`), and the identifiers of the round and of an item computed by the test with `hashlib` from the formulas of `otel-core-and-exporter`, "Identifiers". Local times are checked with `TZ` set to a fixed zone two hours east of UTC (`TZ=XYZ-2`, a POSIX `TZ` form that stock macOS and Linux read), and the expected value computed with `calendar.timegm` minus two hours: a sample that read board times as UTC fails.
- The three failing answers of `bin/status.py` (`R2.AC6`, `R2.AC8`) are run once per run of the file and kept in a folder that the file removes when it ends, so the 60-second run is paid once when both criteria run.
- Revision of item F. The checks of `R15` to `R18` write session files under a scratch `HOME` (pi: `$HOME/.pi/agent/sessions/--<folder>--/`; Claude Code: `$CLAUDE_CONFIG_DIR/projects/<folder>/`, with `CLAUDE_CONFIG_DIR` in the scratch), in the line shapes of `agent-session-tracing`, as the checks of `R13` do: a pi response with `usage` `input`, `output`, `cacheRead`, `cacheWrite`, `cost.total` and `durationMs`; a Claude Code `assistant` line with `message.id`, `message.model` and `usage`, its `agentName`, and `cost-state` lines with `totalCostUSD`. A file *has ended* when the test writes a second file of the same agent whose first line is later than the first file's last line (`agent-session-tracing`'s rule). The item of a response comes from a prompt `Item A: start`. They run `--once` (or `--final`) and read the `/v1/metrics` requests of the mock: `name`, `unit`, `aggregationTemporality`, `isMonotonic`, `explicitBounds`, `count`, `sum`, `bucketCounts`, `asDouble` and the attributes of each point. The expected values are the literals of the requirements; the bucket of an observation is computed by the test from the literal bounds. `R18.AC1` writes `503` to the mock's answer file for the first run and `200` for the second. The `R3.AC2`, `R3.AC12` checks use the stand-in Herdr and `FACTORY_LOW_DISK_GB` on the command line of `--sample`. The checks of `R2.AC1`, `R3.AC6` and `R3.AC9`, which list the metrics of a sample, gain `factory.disk.min_free_gb`; `R3.AC2` is rewritten for one point per agent. The count of the closing line becomes 107.

### Shared files

- `scripts/telemetry.py`: created by `otel-core-and-exporter` (A); `script-event-hooks` (B) adds `--now`, `--emit` and a reader of the Items table; `agent-session-tracing` (C) adds the session sources to the export cycle and its own reader of the same table. This feature adds `--sample`, `--sample-interval`, the sampler and the sample step of `daemon_loop`, and changes `parse_args`, `run`, `start_daemon` and `USAGE`. A and B are merged here (A @4e41999, B @f3fff81). Order at integration: A, B, C, D. C and D both touch the reader of the Items table: the merge keeps one reader, B's.
- `scripts/agents.py`: B adds `telemetry_log` and the enabled check; this feature adds `start_telemetry_daemon` at the end of `cmd_up`. B first (merged here).
- `scripts/status.py`: this feature only.
- `tests/telemetry.test.sh`: A's; this feature changes the waits of `c_R7_AC4` and `c_R4_AC7` and adds `HERDR_ENV` to the unset list. A first (merged here).
- `tests/hooks.test.sh`: B's; this feature changes its checks that run `bin/agents.py up` while enabled (`c_R8_AC1` to `c_R8_AC4`: the daemon tracked and stopped, logs filtered by `event.name`). B first: its code is merged here before this feature's code.
- `tests/mock-collector.py`: A's, reused unchanged. `tests/lib.sh`: not changed (B changes it). `tests/lifecycle.test.sh`: new, this feature only.
- Revision `wf-otel-r2` (item B), `references/running.md`: B changes two rows of the catalog table of section 11; C (`otel-core-and-exporter`) changes paragraphs of the same section ("What it sends", a new paragraph after **Traces**), not the table. B is merged first; the rows and paragraphs do not overlap.
- Revision `wf-otel-r2` (item B): `scripts/telemetry.py` is also changed by A (`agent-session-tracing`: the session parser, `Context`, `Reader.item_attrs`, the `factory.item` span), C (`otel-core-and-exporter`: `Cleaner`, `any_value`, `_truncated`, the resource), D (`agent-session-tracing`: tool calls), E (`script-event-hooks`) and F (`factory-metrics-and-lifecycle`: the gauges and the daemon's metrics). B changes `sample`, `_board_records`, `valid_lifecycle`, `read_items`, `Context.__init__` and the attributes of a span of a session, and adds `read_transitions`, `phase_line_at` and `phase_span_id`. A's branch is merged here (8cc87b2, its approved requirements); A is merged at integration before B, and B merges A's branch again when A's design is approved, revising the anchors in `Context` and `Reader.item_attrs` to A's names. C, D, E and F come after B. `tests/lifecycle.test.sh` is also changed by F, after B. `tests/formats.test.sh` and `tests/telemetry-round.test.sh` (checks of `otel-docs-and-integration-tests`): one name each, changed by B; no other item of the Queue is known to change them. `tests/sessions.test.sh#c_R4_AC7`: A's tasks (A first).
- Revision of item F: `scripts/telemetry.py` is also changed by A (`agent-session-tracing`: the reader of session files, its cursor entry, the closing pass and the batches, where F adds `cost`, `cost_added`, the condition of a cost to add and the `/v1/metrics` request of a batch), B (the sampler and `Context`: F changes only `gauges` and `UNITS` in the sampler), C (`exporter-redaction-payload-resource`: `to_metric`, the payload, the resource: F does not touch them), D and E (`script-event-hooks`: `histogram_metric`, `sum_metric`, `series`; F adds the parameter `value_key` to `sum_metric`, with a default that keeps E's behaviour, and leaves `histogram_metric` unchanged). Order: A, B, C, D, E, then F; F merges each of them again when its code lands, and builds on their functions. `tests/lifecycle.test.sh`: B first (its revision of the closing count, 89), F after (107, and the lists of metric names of `R2.AC1`, `R3.AC6`, `R3.AC9`). `references/running.md`, the catalog table: A, B and E add or change rows, F adds four; the merge keeps every row. `cursors.json`: A adds `tree` and the `session` fields, E `series`, F two fields of A's `session` object.
- For `otel-docs-and-integration-tests` (E): `--sample`, `--sample-interval`, the `telemetry:` line of `bin/status.py`, `state/telemetry/lifecycle.json` and `sample.lock`, and the daemon that `bin/agents.py up` starts are to be documented.

- Revision `item-id-records` (round `wf-r3`): `scripts/telemetry.py` is split into modules by item 0, merged first; the tasks of this revision start once 0 is merged into this worktree, and name the module where `record_transitions` then is. `tests/lifecycle.test.sh` (its `CRITERIA` and the count 107 of its closing line) and the three documents of this feature are also changed by item C (revision `close-session-costs`); this revision is merged first, and C merges its branch before C's design.

## Options Considered

1. **Chosen: the sampler in `bin/telemetry.py`, reading `bin/status.py --json` as a program and the boards itself.** One process owns the spool format, the settings and the daemon. `bin/status.py --json` is the factory's own reading of its state, so the gauges count what the operator sees. The boards are read directly because R4 to R7 must hold when `bin/status.py` fails (`R2.AC7`), and because `--json` gives neither the decisions, the findings nor the signals.
2. **Import `scripts/status.py` into the sampler.** No process per sample, and one parser of `board/STATUS.md`. Rejected: an import writes `__pycache__` next to `bin/status.py` unless every caller remembers `-B` or `sys.dont_write_bytecode`; `bin/status.py` changes the process's signal handlers and reads its own module globals (`ROOT`, `STATUS`), so the sampler would depend on its internals; and the 60-second bound needs a process to kill.
3. **Add a key to `bin/status.py --json` for the decisions, the findings and the signals, and read everything from it.** One reader of the boards. Rejected: `--json` is a format reserved to the operator (`C5`), and R4 to R7 would fail with it.
4. **Hooks in the scripts that edit the boards.** Rejected: agents and the operator edit the boards with their editors, not through a script, so there is nothing to hook.
5. **Daemon sampling only with `--sample-interval`.** It would leave the tests of `otel-core-and-exporter` untouched. Rejected: `R2.AC4` asks for a sample when the daemon starts without that option, and `bin/agents.py up` starts it with none.
6. **A separate sampling daemon.** Rejected: a second pid, lock and log for the same factory, and `bin/close.py` stops only one.
7. **Revision: the samples write the transition log, against a script that changes a phase** (`bin/phase.sh <item> <phase>`, writing the cell and the log at once). The orchestrator edits the Phase cell by hand: a script would change the factory's process and still miss the edits made by hand. The price is a time up to one sample interval late, the same for the `item.phase` spans and for the phase of every span.
8. **Revision: the log as the one record of phases, against keeping `items` in `lifecycle.json` beside it.** Two records can disagree after a crash or a reset; the log survives a reset of the sampler state (`R4.AC8`).
9. **Revision: the transitions written before `bin/status.py` runs, under a lock that the export reads with, against at the end of the sample.** At the end, an export during the up to 60 seconds of `bin/status.py` could send a span that starts after `T` with the old phase, and a later export the new one (`R13.AC3`).
10. **Revision: a span identifier derived from the log line, against the one the exporter derives from the place of the record in the spool.** A board log is written while the item is still in the phase, before the `item.phase` span exists; only an identifier known from the line by which the phase was entered can be named then.
11. **Revision: sessions not children of `item.phase`.** A conversation crosses phases, and a child would end after its parent (requirements, Introduction); the phase is an attribute of each span.
12. **Revision of item F: the metrics of the responses made in the export, from the `gen_ai.chat` records of each batch, against records in the spool.** A sample does not read the sessions, and spool record version 1 has gauges only (`NFR6`); the export already holds every record of a batch, so the points leave with their spans, once, as `script-event-hooks` does for `lock.run`.
13. **Revision of item F: the recorded cost of a Claude Code session added in the closing pass, with its amount kept in the file's cursor entry, against reading the last `cost-state` line again when a file ends.** The cursor entry already moves only on a 2xx, so the amount added moves with it; reading the whole file again at each end would cost a read of every byte of a long session.
14. **Revision of item F: one `factory.agents` point per agent, against a second gauge beside the counts per status.** The requirements chose it (their note on `R3.AC2`).
15. **Revision of item F: the token type written without the cleaner, against an exception for its name in the rule of `otel-core-and-exporter`.** An exception in the exporter would reopen `otel-core-and-exporter` and let a spool attribute of that name through from any writer; a literal of the code needs no cleaning (operator's question 101, option A).

## Simplicity And Elegance Review

- Revision `item-id-records`: one key in the `attrs` of a record that the sample already builds; no new record, file or option.

- One mode, one option, one state file, one lock. The sample is a function of the time `T`, the answer of `bin/status.py` and the files of the board; it appends records and writes one state file.
- The readers follow the rules that `bin/status.py` and `bin/metrics.py` already apply to the same files, so the backend counts what `bin/status.py` shows. The rules are restated in this script, as `bin/metrics.py` restates those of `bin/status.py`, because no script of the factory imports another.
- The sampler state keeps hashes, not texts: what the boards say stays in the boards and, in `full` capture only, in the backend.
- `bin/status.py` gains one function and one line, and `bin/agents.py` one function and one call.
- Not added: an environment variable (`C2`), a key of `--json` (`C5`), a span for the phase an item is in, a record for a line that went away, spool or state rotation.
- Revision of item F: one function, `response_metrics`, two fields of a cursor entry, one parameter of `sum_metric`, and two rows of the gauges; the histograms, the sums and their times are those of `script-event-hooks`.
- Revision: one file and its lock, three small functions, and a table of five cases for findings. The phase of an item at a time is one function, used by the sampler for the board logs and by the export for the spans of sessions.

## Failure Modes And Tradeoffs

- **`bin/status.py` hangs or fails.** The sample waits at most 60 seconds, kills its process group, writes the board records and keeps the gauges' state; `--sample` exits 1, the daemon logs it once and goes on. The daemon does not export during those 60 seconds: one export cycle late. Accepted: the sample interval is 60 seconds, and a hung `bin/status.py` is itself a sign under Attention the next time it works.
- **The 60-second bound costs its proof 60 seconds** (`R2.AC6`, `R2.AC8`). A seam to shorten it, an option or a variable for the tests, was rejected: `C2` forbids a variable, an option for tests only would be a public knob nobody needs, and the proof would then prove a number other than the one of `NFR7`. The run is paid once per run of the test file.
- **Attention lines with numbers in them** (`… has been held for 16 minutes`, `only 12 GB free`) change at each sample, so each change is a new line and a new `factory.attention` log, up to one per sample per line. Accepted: `R8.AC1` names a line as its text, and `NFR5` bounds it to one record per changed line per sample.
- **A first sample in a round already under way** records every question, decision, finding and signal of the boards, with their own times when they have one. Accepted: `R9.AC2` asks for it; the backend gets the history once.
- **A line edited after it was recorded** (a typo fixed in a decision) is a new line and is recorded again. Out of scope by the requirements.
- **A board time read in the wrong zone**: the times are local, as the factory writes them. A factory whose agents write times from another zone gets shifted times; the board itself is wrong then.
- **A crash between appending the records and writing `lifecycle.json`** records them again at the next sample: at least once, as the export is. The other way round would lose them.
- **Two samples at once** (a `--sample` while the daemon samples) wait on `sample.lock`; the second finds the first's state. A sample killed while it holds the lock releases it with its process.
- **`bin/status.py` testing `daemon.lock`** holds it for a moment. If `bin/telemetry.py --daemon` starts in that moment, its child finds the lock held and ends, and the launcher reports `daemon did not start`. The window is a few microseconds; `--status` of `otel-core-and-exporter` has the same one. Accepted.
- **A daemon started by `bin/agents.py up` in a shell without the endpoint**: `up` reads the same settings as the daemon, so it starts none; the operator starts it later with `bin/telemetry.py --daemon`.
- **The cost of a sample** is one run of `bin/status.py --json`, measured at 0.07 to 0.10 seconds (3 runs) on a factory of five items with Herdr reachable, plus the reading of the boards; a factory with checks of its own pays them too, at most 10 seconds each. Once a minute by default.
- **Revision: the time of a change of phase** is the time of the sample that found it, up to one sample interval after the edit of the cell (60 seconds with the daemon; never, for a phase that lasted less than one interval). The phase of every span agrees with the `item.phase` spans, since both read the same lines. Accepted by the requirements.
- **Revision: no daemon running for a while** (telemetry turned on late, the daemon stopped): the log has no line for that time, and the spans of those minutes get the phase of the line before, or none. Accepted: `R13.AC2` gives no phase rather than a guessed one.
- **Revision: a sample killed between a log line and its `item.phase` record** loses that span, once (see "The transition log").
- **Revision: an export cycle that runs while a sample appends a line.** `Context` reads the log again before it gives a phase to a span that started after its last read ("The phase of a span of a session"). The cost is one more read of a small file, under a shared lock that waits at most for the append of a sample. Without it, a turn that starts after the sample's `T` and is in a file read later in the same export would get the old phase, and a replay the new one.
- **Revision: a wall clock set back.** A line of an item never gets a time before the line before it (`max(T6, last.time)`), so the `item.phase` spans keep `start ≤ end` and the lists stay sorted. A clock set back between an export's read of the log and a sample can still give that sample a time before a span already read; that span may then get another phase in a replay. Accepted: the clock of a factory machine is not set back during a round, and the times of the sessions would then be wrong too.
- **Revision: `otel-docs-and-integration-tests` is revised by this item.** Its approved `R5.AC5` and `R6.AC1` name `review.finding`, which this revision renames; leaving them would leave an approved specification contradicting the code and `tests/run.sh` red at integration. Its requirements, and the phases of it that change, are approved again.
- **Revision: a board log in the phase an item is still in at the end of the round** names the `spanId` of an `item.phase` span that is never exported. Out of scope by the requirements.
- **Revision: `phases.lock` is created by the export cycle too**, so `--once` in an enabled factory leaves `state/telemetry/phases.lock` beside `export.lock`. No criterion asks for less: `R2.AC3` names the spool, `lifecycle.json` and `phases.jsonl`.
- **Revision: a factory that upgrades in the middle of a round** loses the `since` of each item kept in `lifecycle.json`: the log starts at the first sample after the upgrade, with `entry_seen` false for the phase each item is in. Accepted: the round of this revision starts with an empty log.
- **Revision: `references/running.md`** gets the two catalog rows of the finding logs, which `otel-docs-and-integration-tests#R6.AC9` checks, and nothing else: it does not list `phases.jsonl` in its files table nor describe the phase of a span or the new attributes of the board logs. That documentation is out of scope for this feature (requirements, Out Of Scope); the round writes it at integration with the rest of its documentation (PLAN.md, "Integration and delivery"). No test reads those texts.

- **Revision of item F: the cost of a Claude Code session is late.** It is added when its file has ended: when another session of the same agent starts, or at the final export. A dashboard sees the cost of a long session at its end. Accepted by the requirements (decision 70 of the operator).
- **Revision of item F: the sessions alive at the close add no cost.** The CLI writes the `cost-state` line only when a session ends (shown for `/clear`; whether an exit writes it is not shown); `bin/close.py` runs the final export at the end of a close even while agents still run, and stops them with `herdr pane close`, which is not shown to write that line. A session still running at the final export has no `cost-state` line and adds nothing (`R17.AC8`). In this round's files, the sessions still open held 67% of the output tokens (round 0 of the design, finding 0.1), so `factory.cost.usd` can miss most of a round's Claude Code cost until the close ends the sessions first. Accepted, provisionally, as option A of the operator's question 81; the follow-up for the close records option B (`/clear` before `--final`).
- **Revision of item F: a lower recorded total adds nothing.** The design adds `cost − cost_added` only when it is positive, so a `cost-state` line of `0` written mid-session, which one file of this machine holds, never subtracts, and a resumed session whose total restarts lower is under-counted, with no line that says so. No file of this round shows a session that grows and ends again (`R17.AC7` is proven on a file the test writes).
- **Revision of item F: the times of a point when a cycle reads two files of one series.** Session files are read in the `sorted()` order of their paths, and Claude Code names its files with UUIDs, so an older file of an agent can be read after a newer one; the closing pass also sends an old file's last held response after the new file's records. Then the older observations get a point that starts at the series' later time, with a time 1 ms after it. The sums and counts stay right; only the times of such a point on a chart are late. It happens when one cycle reads two files of one agent, model and item: a daemon catching up, or a `/clear` inside one item. Accepted: changing the rule of `script-event-hooks` for these metrics alone would give the round two rules for the times of a delta point.
- **Revision of item F: a session that worked on two items** gives all its cost to the item of its last response. Accepted by the requirements (their note).
- **Revision of item F: a batch whose spans were accepted and whose metrics request failed** is sent again whole in the next cycle: the spans twice, with the same identifiers, and the points once. At least once, as `agent-session-tracing` sends spans.
- **Revision of item F: the catalog rows** are added to `references/running.md` and not to the design of `otel-docs-and-integration-tests`: its `R6.AC9` reads the table of `references/running.md`, and its requirements name no metric of this revision. The documentation of the round, at integration, describes the new metrics beyond their rows (requirements, Out Of Scope).
- **Revision of item F: a cursor entry of a Claude Code file written before the revision** has no `cost` and no `cost_added`: the reader takes `null` and `"0"`, and the next `cost-state` line it reads sets `cost`. A file read whole before the revision is read no further, so its cost is not added. Accepted: the round of the revision starts with empty cursors.

## Verification Plan

Every criterion is proven by `tests/lifecycle.test.sh`, through the commands a user runs in a scratch factory: `$F/bin/telemetry.py --sample`, `--daemon`, `--once`, `--status`; `$F/bin/agents.py up` with a stand-in Herdr; `$F/bin/status.py`. The checks look where a user or a backend would: exit status and output, the files of `state/telemetry` in their stated formats, the lines of the spool, and the requests that the mock collector received after `$F/bin/telemetry.py --once`. Nothing imports a script, and every Python run of the tests uses `-B`. `R1.AC3` is also proven by `tests/status.test.sh`, run as it is.

The file runs under the default `PATH` and under `PATH=/usr/bin:/bin:/usr/sbin:/sbin` (`NFR1`), and `tests/lint.sh` runs `bash -n` and `shellcheck` on it. The end-to-end proof is `tests/run.sh` under both `PATH`s, which also runs `tests/telemetry.test.sh` with its changed `c_R7_AC4` and `c_R4_AC7`, and `tests/hooks.test.sh` with its changed checks of `bin/agents.py up`.

Times. `R2.AC4`, `R2.AC6`, `R3.AC5`, `R3.AC10` and `R4.AC4` state bounds, each decided by one run. `R3.AC5`, `R3.AC10` and `R4.AC4` compare with readings of the test's own clock taken around the command, so a loaded machine widens both sides and cannot fail a correct run. `R2.AC6` measures a 60-second bound: the check expects `--sample` to return after at least 60 and at most 75 seconds, a margin of 15 seconds for the kill and a loaded machine. `R2.AC4` polls until three distinct sample times arrived (limit 10 seconds), then checks that consecutive times are at least 0.9 seconds apart and that there are no more distinct times than whole seconds elapsed since the daemon started, plus one. The factory serialises full suites; the proofs carry no lock.

Cost: about 68 scratch factories at 0.5 to 1 second, the 60-second run of `R2.AC6`, the daemon checks (`R2.AC4` up to 10 s, `R2.AC9` about 5 s, `R10.AC1`, `R11.AC1`, `R11.AC3` a few seconds each), and `R9.AC4` about 2 seconds. The file is expected to take about three minutes.

Revision `wf-otel-r2`. The new and changed criteria are proven in `tests/lifecycle.test.sh`, one function per criterion as before: the checks of `R4`, `R5.AC1`, `R5.AC8`, `R6` and `R2.AC3`, `R2.AC7` are rewritten for the new names and sources, `R5.AC13` to `R5.AC15`, `R12`, `R13` and `R14` are new, and the count of the closing line becomes the number of criteria of the requirements. The transition log is a file of this design with a stated format, so a check may write it directly, with times it chose, as it writes the boards; `R12` reads it back with `cat` and `stat`. `R13` writes a pi session file of item `A` in the session folder of the scratch factory under a scratch `HOME`, in the line shapes of `agent-session-tracing`, a transition log with times `t0` and `t1` around its turns, and a Phase cell `integrated`, then reads the spans that `--once` (or `--final`, for spans that wait for it) delivers. `R14.AC3` computes the expected span identifier with `hashlib` from the formula of "The transition log" and the line it reads back from `phases.jsonl`. `R4.AC7` runs `--final`, which exports the `factory.item` span of `agent-session-tracing`: its proof needs that feature's code, merged before B's code is written. Cost: about 25 more scratch factories at 0.5 to 1 second each; no new wait.

Revision of item F. The criteria of `R15` to `R18`, `R3.AC2` and `R3.AC12` are proven in `tests/lifecycle.test.sh`, one function per criterion, through `--sample`, `--once`, `--final` and the daemon, and the requests that the mock received ("Tests"). Their proofs need the code of `agent-session-tracing` (the `gen_ai.chat` records, the cursor entry, the closing pass) and of `script-event-hooks` (`histogram_metric`, `sum_metric`, `series`): the tasks of this revision that need them come after both are merged here (`C10`). Cost: about 20 more scratch factories at 0.5 to 1 second; `R17.AC7` runs a daemon for a few seconds.

Revision `item-id-records` (round `wf-r3`). `R4.AC9` is proven in `tests/lifecycle.test.sh` by a new function `c_R4_AC9`, built like `c_R4_AC2`: two samples around a change of the Phase cell of `A`, then `--once` against the mock collector. Its check ends its name with `(factory-metrics-and-lifecycle R4.AC9)`, and the function ends with `ok    criterion holds (factory-metrics-and-lifecycle R4.AC9)`. `R4.AC9` joins the list `CRITERIA` of the file, and the count of the closing line of a whole run goes from 107 to 108. Cost: one scratch factory and two samples, about a second.

### Testability Matrix

Mode: review of the drafted design (the revision of item F replaces the rows of `R2.AC1`, `R3.AC2`, `R3.AC6` and `R3.AC9`, and adds those of `R3.AC12` and `R15` to `R18`; the revision of round `wf-otel-r2` replaces the rows of `R2.AC3`, `R2.AC7`, `R4.AC1`, `R4.AC4`, `R5.AC8` and `R6`, and adds those of `R4.AC7`, `R4.AC8`, `R5.AC13` to `R5.AC15`, `R12`, `R13` and `R14`). Language: Python 3.9 standard library and bash 3.2. Footprint: `scripts/telemetry.py` (`parse_args`, `run`, `start_daemon`, `daemon_loop`, `write_whole`, `ensure_state`, `read_settings`, `disabled_reason`; new `sample`; in the revision `_board_records`, `valid_lifecycle`, `read_items`, `Context`, `Reader.item_attrs`, `sha`, `round_id`, `write_line`), the requirements of `agent-session-tracing` at 8cc87b2 (`agent-session-tracing#R7.AC5`, its R9 and R10), `scripts/status.py` (`sections`, `items`, `QUESTION`, `board_of`, `findings_without_owner`, `held_too_long`, `setting`, `main`), `scripts/metrics.py#ASKED`, `scripts/agents.py` (`cmd_up`, `start_agent`, `main`), `scripts/with-lock.sh` (owner line), `tests/lib.sh` (`new_factory`, `wait_for`, `json_of`), `tests/mock-collector.py`, `tests/telemetry.test.sh` (frame, `c_R7_AC4`, `c_R4_AC7`), `tests/hooks.test.sh` of `script-event-hooks` (its checks that run `bin/agents.py up`, as its approved tasks describe them), the stand-in Herdr of `tests/agents.test.sh`, the templates `assets/factory/board/STATUS.md`, `assets/factory/board/_ITEM.md`, `assets/factory/RETRO.md`.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | endpoint unset; boards with every kind of line; mock listening; `--sample`, with no `state/telemetry` and with one holding files | listing of `state/telemetry` (names, sizes, `cksum`); mock log | identical; absent stays absent; no request | example | inner loop | none |
| `R1.AC2` | stand-in `bin/telemetry.py` recording calls; stand-in Herdr; `up`, endpoint unset, then `OTEL_SDK_DISABLED=true` | the stand-in's record | empty | example | inner loop | none |
| `R1.AC3` | endpoint unset, then `OTEL_SDK_DISABLED=true` with an endpoint; `bin/status.py`; `tests/status.test.sh` | output lines; that file's result | no line starting `telemetry`; its own `0 failed` | example | inner loop | none |
| `R1.AC4` | the runs of `R1.AC1`, both ways disabled | exit status | 0 | example | inner loop | none |
| `R2.AC1` | two items, one question, a dirty resource; enabled `--sample`; `--once` | spool lines; metrics received | the metrics of R3 but `factory.lock.held_seconds` (seven, `factory.disk.min_free_gb` among them) with one time; the same at the mock | example | inner loop | none |
| `R2.AC2` | mock listening; enabled `--sample` | spool; mock log | records appended; no request | example | inner loop | none |
| `R2.AC3` | items and questions, no spool; enabled `--once` | exit; mock log; files | 0; no request; no `events.jsonl`, no `lifecycle.json`, no `phases.jsonl` | example | inner loop | none: a guard |
| `R2.AC4` | item in `## Items`; `--daemon --interval 0.2 --sample-interval 1`; poll; `--stop`; then `--daemon --interval 0.2`, first point, 3 s, `--stop` | distinct `timeUnixNano` of `factory.items` at the mock | ≥ 3, gaps ≥ 0.9 s, count ≤ whole seconds elapsed + 1; then exactly 1 | example | checkpoint | none |
| `R2.AC5` | `--once --sample-interval 1`; `--daemon --sample-interval 0`; `--daemon --sample-interval nan` | exit; stderr; `ps -Aww` | 2; the usage; no `--daemon-loop` process | example | inner loop | none |
| `R2.AC6` | stand-in `bin/status.py`: exits 1; prints `not json`; writes its pid and `exec sleep 300` | spool (metric records, `factory.attention` logs); elapsed; `kill -0` of the stand-in's pid | none of either; 60 ≤ elapsed ≤ 75 s; not running | example | checkpoint | none: the bound is the constant of `NFR7` (seam rejected, see gap lines) |
| `R2.AC7` | stand-in exits 1; a new question, decision, finding, signal | spool | one `operator.question`, `operator.decision`, `review.finding.opened`, `retro.signal` | example | inner loop | none |
| `R2.AC8` | the three runs of `R2.AC6` (shared) | exit; stderr lines | 1; one line naming `bin/status.py`; no `Traceback` | example | checkpoint | none |
| `R2.AC9` | stand-in exits 1; `--daemon --interval 0.2 --sample-interval 1`; 2.5 s; real `bin/status.py` put back | `kill -0` of the daemon; `factory.items` at the mock | alive; points arrive within 10 s | example | checkpoint | none |
| `R3.AC1` | Phase cells `spec (requirements)`, `Spec`, `round 0 (design)`, `waiting` | `factory.items` points at the mock | `spec` 2, `round_0` 1, `other` 1, nothing else | example | inner loop | none |
| `R3.AC2` | `team.tsv` `t-spec`/`spec`, `t-impl`/`implementer`, `t-rev`/`reviewer`; stand-in Herdr with `t-spec` `working`, `t-impl` `idle`; `state/panes.tsv` matching; `HERDR_ENV=1`; sample; `t-spec` to `idle`; sample | `factory.agents` points of each sample, with attributes | (`t-spec`, `spec`, `working`, 1), (`t-impl`, `implementer`, `idle`, 1), (`t-rev`, `reviewer`, `not running`, 1) and no other; then (`t-spec`, `spec`, `working`, 0) and (`t-spec`, `spec`, `idle`, 1) | example | inner loop | none: platform control (stand-in Herdr) |
| `R3.AC3` | two Blocking lines, one Non-blocking; then none | `factory.questions.blocking` | 2; 0 | example | inner loop | none |
| `R3.AC4` | the same boards | `factory.questions.non_blocking` | 1; 0 | example | inner loop | none |
| `R3.AC5` | lock `x.lock/owner` = `<pid> <UTC time t0−120 s> $F/wt/r/f cmd`; test clock t0, t1 around `--sample` | `factory.lock.held_seconds` point | `lock.resource` `x`, `lock.held_by` `this factory`, t0 − since ≤ value ≤ t1 − since | example | inner loop | none |
| `R3.AC6` | owner file `unsigned` | points | no `factory.lock.held_seconds`; the seven other metrics present | example | inner loop | none |
| `R3.AC7` | `--sample`; `df -Pk "$F"` before and after | `factory.disk.free_gb` | within 1 of both readings, each `Available` × 1024 / 10⁹ (decimal GB, as `bin/status.py`) | example | inner loop | none |
| `R3.AC8` | dirty resource and `FACTORY_LOW_DISK_GB=100000`; then neither | `factory.attention.count` | 2; 0 | example | inner loop | none |
| `R3.AC9` | a sample with every metric present (items, agents, a held lock) | `unit` of each metric | the table of R3, eight metrics | example | inner loop | none |
| `R3.AC10` | test clock t0, t1 around one `--sample` | every point's `timeUnixNano` | one value, t0 ≤ it ≤ t1 | example | inner loop | none |
| `R3.AC11` | sample with an item in `spec` and a held lock; item to `review`, lock removed; sample; sample | `factory.items`, `factory.lock.held_seconds` of samples 2 and 3, with their `unit` | `spec` 0 and lock 0 in 2, with `{item}` and `s`; neither in 3 | example | inner loop | none |
| `R3.AC12` | `--sample` with `FACTORY_LOW_DISK_GB=35`; unset; empty | `factory.disk.min_free_gb` point and `unit` | 35, 20, 20; `GBy` | example | inner loop | none: platform control (environment of one run) |
| `R4.AC1` | item `A` in `spec`; sample; cell to `round 0 (design)`; sample; sample | `item.phase` lines added per sample | 0, 1, 0 | example | inner loop | none |
| `R4.AC2` | then cell to `implementation`; sample | `factory.item.phase` of the two spans | `spec`; `round_0` | example | inner loop | none |
| `R4.AC3` | the span of `R4.AC1` | `factory.item.next_phase` | `round_0` | example | inner loop | none |
| `R4.AC4` | clock read around each sample; then a log written by the test whose last line of `A` is 60 s in the future, and a sample with the cell changed | span start and end at the mock; `time` of the two lines of `A` in `phases.jsonl`; the new line's time and the span's end | start within the readings of sample 1, end within those of sample 2; equal to the two line times; both equal to the future time, `start ≤ end` | example | inner loop | none: a log line in the future stands for a clock set back |
| `R4.AC5` | the span of `R4.AC1`, exported | `traceId` | the test's `trace_id` of item `A` | example | inner loop | none |
| `R4.AC6` | the spans of `R4.AC2` | `factory.item.phase.entry_seen` | `false`; `true` | example | inner loop | none |
| `R4.AC7` | the samples of `R4.AC2`; `--final` | `parentSpanId` of each `item.phase`; `spanId` of the `factory.item` span of `A` | equal | example | inner loop | none: needs the code of `agent-session-tracing` (`agent-session-tracing#R10.AC4`) |
| `R4.AC8` | sample with `A` in `spec`; `lifecycle.json` = `not json`; sample; cell to `implementation`; sample | `item.phase` lines per sample; lines of `A` in `phases.jsonl`; span attributes | 0 then 1; one line, then two; `spec`, `entry_seen` `false`, start = first sample's line time | example | inner loop | none |
| `R4.AC9` | sample with `A` in `spec`; the Phase cell of `A` changed to `round 0 (design)`; sample; `--once` | the received `item.phase` span: its attribute `factory.item.id`, its `traceId` | `A`, the item the test wrote in the board; the `traceId` of item `A` that the test computes with `hashlib` | example | inner loop | none |
| `R5.AC1` | one Blocking, one Non-blocking question; two samples | `operator.question` lines per sample | 2; 0 | example | inner loop | none |
| `R5.AC2` | the same | `operator.question.number`, `.blocking` at the mock | their numbers; `true`, `false` | example | inner loop | none |
| `R5.AC3` | a Non-blocking line with `Decided by default: A` | `operator.question.by_default` | `true` for it; `false` for the Blocking one | example | inner loop | none |
| `R5.AC4` | `TZ=XYZ-2`; a question asked `2026-12-04 09:30`; a line `- **7** — text`; clock around the sample | `timeUnixNano` | `timegm(2026-12-04 09:30) − 7200`; within the clock readings | example | inner loop | none: platform control (`TZ`) |
| `R5.AC5` | a question of item `A`, one of `all` | `traceId` | item `A`'s; the round's | example | inner loop | none |
| `R5.AC6` | a question text with a marker; `full`, then `metadata` | log attributes; all bodies | `operator.question.text` holds it; marker absent | example | inner loop | none |
| `R5.AC7` | `- 2026-12-04 10:15 — question 3 (asked 2026-12-04 09:30): A (as recommended)`; `- 2026-12-04 10:20 — decided without question number`; two samples | `operator.decision` lines; `operator.question.number` | 2 then 0; `3`; absent on the second | example | inner loop | none |
| `R5.AC8` | the line of `R5.AC7`; question 5 asked `2026-12-04 09:00` recorded by a sample, then its decision `2026-12-04 09:20` without `(asked …)`; a decision without `(asked …)` of a question never recorded; `- 2026-13-40 10:00 — question 4 (asked 2026-12-04 09:30): B` | `wait_seconds` | `"2700"`; `"1200"`; absent; absent | example | inner loop | none |
| `R5.AC9` | that line; one ending `(changed)`; one without a mark | `operator.decision.outcome` | `as recommended`; `changed`; absent | example | inner loop | none |
| `R5.AC10` | `TZ=XYZ-2`; that line | `timeUnixNano` | `timegm(2026-12-04 10:15) − 7200` | example | inner loop | none: platform control (`TZ`) |
| `R5.AC11` | sample with question 3 of item `A`; question removed, its decision added; sample; a decision of question 9 never asked | `traceId` | item `A`'s; the round's | example | inner loop | none |
| `R5.AC12` | a decision text with a marker; `full`, then `metadata` | attributes; bodies | `operator.decision.text` holds it; absent | example | inner loop | none |
| `R5.AC13` | first sample of a board with the decision line of `R5.AC7` and no question line; then a line `- **3** …`; sample | `operator.question` and `operator.decision` lines per sample | 1 and 1; then 0 | example | inner loop | none |
| `R5.AC14` | `TZ=XYZ-2`; the board of `R5.AC13`; a decision of question 6 without `(asked …)` | `timeUnixNano` of the question logs | `timegm(2026-12-04 09:30) − 7200`; the decision's time | example | inner loop | none: platform control (`TZ`) |
| `R5.AC15` | the question log of `R5.AC13`; those of `R5.AC2` and `R5.AC3` | attributes | neither `blocking` nor `by_default`; both present on the others | example | inner loop | none |
| `R6.AC1` | board of `A` with the template row and open `0.1`, `0.2`; two samples | `review.finding.opened` lines; `traceId` | 2 then 0; item `A`'s | example | inner loop | none |
| `R6.AC2` | row `\| 1.2 \| major \| … \| wf-impl \| open \|`; then its State to `closed @ abc1234` | the four attributes of each log | `1.2`, `major`, `wf-impl`, `open`; `closed` on the closing log | example | inner loop | none |
| `R6.AC3` | State of `0.1` to `closed @ abc1234`; sample; a new row first seen as `left: out of scope` | `review.finding.closed` lines per id | one for `0.1`, none for `0.2`; one opened and one closed for the new row | example | inner loop | none |
| `R6.AC4` | open major; the same closed; open minor | `severityText` | `WARN`, `INFO`, `INFO` | example | inner loop | none |
| `R6.AC5` | a What with a marker; `full`, then `metadata` | attributes; bodies | `review.finding.text` holds it on both logs; absent | example | inner loop | none |
| `R6.AC6` | clock read around each sample | `timeUnixNano` of the opening and closing logs of `0.1` | within the readings of the sample that wrote each | example | inner loop | none |
| `R6.AC7` | the logs of `0.1`; the row first seen as `left` | `review.finding.resolution_seconds` | `floor((closed − opened) / 10⁹)` of the two exported times; absent | example | inner loop | none: an invariant between two exported times, as the criterion states it |
| `R6.AC8` | findings `0.1`, `1.2`, `x1` | `review.round` | `intValue` `"0"`, `"1"`; absent | example | inner loop | none |
| `R6.AC9` | `0.1` closed; State to `left: duplicate`; sample; State to `open`; sample | finding logs per sample | 0; one `review.finding.opened` | example | inner loop | none |
| `R7.AC1` | `RETRO.md` with the template line and two signals; two samples | `retro.signal` lines; `traceId` | 2 then 0; the round's | example | inner loop | none |
| `R7.AC2` | `- 2026-12-04 11:00 · wf-spec · proof ran twice · board/D` | `retro.who`, `retro.source` | `wf-spec`, `board/D` | example | inner loop | none |
| `R7.AC3` | `TZ=XYZ-2`; that line | `timeUnixNano` | `timegm(2026-12-04 11:00) − 7200` | example | inner loop | none: platform control (`TZ`) |
| `R7.AC4` | a fact with a marker; `full`, then `metadata` | attributes; bodies | `retro.fact` holds it; absent | example | inner loop | none |
| `R8.AC1` | a dirty resource; sample | `factory.attention` logs at the mock | one, `WARN`, the round's `traceId` | example | inner loop | none |
| `R8.AC2` | sample still dirty; cleared; dirty again | `factory.attention` lines per sample | 0, 0, 1 | example | inner loop | none |
| `R8.AC3` | the dirty resource named with a marker; `full`, then `metadata` | attributes; bodies | `factory.attention.text` names it; absent | example | inner loop | none |
| `R9.AC1` | boards of every kind; two samples, separate processes | kinds of the lines the second adds | metrics only | example | inner loop | none |
| `R9.AC2` | 2 questions, 2 decisions, 3 findings, 2 signals before the first sample | records of each kind | 2, 2, 3, 2 | example | inner loop | none |
| `R9.AC3` | `lifecycle.json` = `not json`; sample; then `lifecycle.json` = `{"version": 1, "items": []}` (JSON, wrong shape); sample | exit; `lifecycle.json.bad`; records; new file | 0; holds `not json`; those of `R9.AC2`; parses | example | inner loop | none |
| `R9.AC4` | stand-in `bin/status.py`: sleeps 1 s, then the real one; two `--sample` started together | records per question, decision, finding, signal | exactly one each | example | checkpoint | none: the stand-in makes the overlap certain |
| `R9.AC5` | no `RETRO.md`; then the board of `A` made a folder (unreadable even as root) | exit; records | 0; those of the other files | example | inner loop | none |
| `R10.AC1` | stand-in Herdr; endpoint of a mock; `up`; then a span appended | `--status`; mock | `daemon: running`; the span arrives | example | checkpoint | none |
| `R10.AC2` | the run of `R10.AC1`; the stand-in's `test restart` (Herdr restarted, agents gone); `up` again | `up`'s output; `--status` pid | `telemetry: daemon started (pid N)`, then `a daemon runs (pid N)`, N the same | example | checkpoint | none |
| `R10.AC3` | stand-in `bin/telemetry.py` that exits 1; then none | `up`'s exit; stand-in Herdr state | 0; agents started | example | inner loop | none |
| `R10.AC4` | the two runs of `R10.AC3` | `up`'s stderr | one line `the telemetry daemon did not start`; no `Traceback` | example | inner loop | none |
| `R10.AC5` | enabled; recording stand-in; `up --dry-run`, `add`, `remove`, `list`, and `up` refused (an agent of the team already runs) | the stand-in's record | no call with `--daemon` | example | inner loop | none |
| `R11.AC1` | spool of 300 bytes, mock 503, `--once`; mock 200, `--once`, `--daemon --interval 3600 --sample-interval 3600`, wait for its first cycle; and a factory with no export | the `telemetry:` line | `300 bytes`, `not running`, `failed` and a time within the clock readings; `0 bytes`, `running`, `ok`; `no export has run yet` | example | checkpoint | none |
| `R11.AC2` | `bin/status.py --json` with the endpoint set and unset | key sets of the object and its entries; `format` | equal; 1 | example | inner loop | none |
| `R11.AC3` | `state/telemetry` absent; then a daemon at rest (`--interval 3600 --sample-interval 3600`, after its first cycle); `bin/status.py` and `--json` | listing of `state/telemetry` before and after | identical; absent stays absent | example | checkpoint | none: a daemon at rest writes nothing between the two listings |
| `R11.AC4` | no `state/telemetry`; `cursors.json` and `last.json` = `not json` | exit; output | 0; a `telemetry:` line; no `Traceback` | example | inner loop | none |
| `R12.AC1` | Phase cells of `A`: `spec (requirements)`, `spec (design)`, `round 0 (design)`; a sample after each; clock around each | lines of `A` in `phases.jsonl` | two: `null`→`spec` at a time within sample 1's readings, `spec`→`round_0` within sample 3's | example | inner loop | none |
| `R12.AC2` | unchanged board; second sample | bytes and `st_mtime_ns` of `phases.jsonl` (`python3 -c os.stat`) | unchanged | example | inner loop | none |
| `R12.AC3` | the samples of `R12.AC1`, `R4.AC8`, `R9.AC3` | content of `phases.jsonl` before and after each | the old content is a prefix of the new | property | inner loop | none |
| `R12.AC4` | a line `not json` written between the two lines of `A`; sample of an unchanged board; the session of `R13.AC1`; `--once` | exit; `phases.jsonl`; phases of the spans | 0, no line added, `not json` still there; `spec`, `implementation` | example | inner loop | none |
| `R12.AC5` | board phases that differ from the last lines; `--once`; then no `phases.jsonl`, `--once` | bytes of `phases.jsonl`; its existence | unchanged; still absent | example | inner loop | none |
| `R13.AC1` | `HOME` scratch; pi session of item `A` with turns at `t0`+10 s and `t1`+10 s; log `→spec` at `t0`, `spec→implementation` at `t1`; cell `integrated`; `--once`/`--final` | `factory.item.phase` of every span of the session at the mock | `spec` for the first turn's spans, `implementation` for the second's; no `integrated` | example | inner loop | none: platform control (`HOME`); the test writes the log |
| `R13.AC2` | the session of `R13.AC1` with no `phases.jsonl`; then the log of `R13.AC1` and a turn before `t0` | `factory.item.phase` | absent on every span; absent on the early turn | example | inner loop | none |
| `R13.AC3` | (a) `--once` with the cell at `implementation`; `cursors.json` removed; cell `integrated`; `--once`. (b) mock answer `200 3000`; session `s1` of `A` with a past turn, `s2` with a turn starting 10 s ahead; `--once` in the background; when the mock has logged its first request, cell changed and `--sample`; the export waits; `cursors.json` removed; `--once` | `factory.item.phase` per `spanId` in both exports; in (b), of the turn of `s2` | equal; in (b), the new phase in both | example | checkpoint | (b) relies on `agent-session-tracing` posting between two session files and reading `s1` first, read again at the re-merge |
| `R14.AC1` | finding `0.1` on the board of `A`; a question of `A` and its decision; a question of `all` | `factory.item.id` | `A` on the three; absent on the last | example | inner loop | none |
| `R14.AC2` | log with `A` in `round_0`; finding opened; cell to `implementation`; sample; finding closed; sample | `factory.item.phase` of the two logs | `round_0`; `implementation` | example | inner loop | none |
| `R14.AC3` | the logs of `R14.AC2`; `--once` | `spanId` of the opening log; `spanId` of the `round_0` and `spec` `item.phase` spans | equal to the `round_0` span's and to the test's `sha256` of the formula over the line read from `phases.jsonl`; not the `spec` span's | example | inner loop | none |
| `R14.AC4` | a question of `A` asked `2026-12-04 09:30`, before the first line of `A` | `factory.item.phase`; `spanId` | both absent | example | inner loop | none |
| `R15.AC1` | pi session of one response: `input` 4, `output` 196, `cacheRead` 1305, `cacheWrite` 5824; `--once` | points of `gen_ai.client.token.usage` by `gen_ai.token.type` | `input` count 1 sum 7133; `output` count 1 sum 196 | example | inner loop | none |
| `R15.AC2` | the session of `R15.AC1` | points of types `cache_read`, `cache_creation` | sums 1305 and 5824, count 1 each | example | inner loop | none |
| `R15.AC3` | the session of `R15.AC1`, agent `t-spec`, prompt `Item A: start`; a second session whose prompt names no item | attributes of the points | `chat`, `pi`, its model, `t-spec`, `A`; the second's without `factory.item.id` | example | inner loop | none |
| `R15.AC4` | the session of `R15.AC1` | `unit`, `aggregationTemporality`, `explicitBounds`, `bucketCounts` | `{token}`, 1, the literal list; the 196 in the bucket the test computes from that list (above 64, up to 256) | example | inner loop | none |
| `R16.AC1` | a pi response with `durationMs` 2500; a session of two responses of 2500 and 500 ms, same agent, model, item | points of `gen_ai.client.operation.duration` | count 1 sum 2.5; one point count 2 sum 3.0 | example | inner loop | none |
| `R16.AC2` | the response of `R16.AC1`, `t-spec`, item `A` | attributes | `chat`, `pi`, its model, `t-spec`, `A` | example | inner loop | none |
| `R16.AC3` | the response of `R16.AC1` | `unit`, temporality, bounds, buckets | `s`, 1, the literal list; 2.5 in the bucket above 1.28 up to 2.56 | example | inner loop | none |
| `R17.AC1` | two pi responses, same agent, model, item, `cost.total` 0.033317 and 0.010000 | points of `factory.cost.usd` | one, `asDouble` 0.043317 to 6 places | example | inner loop | none |
| `R17.AC2` | the responses of `R17.AC1`, `t-spec`, item `A` | attributes | `pi`, the model, `t-spec`, `A` | example | inner loop | none |
| `R17.AC3` | the responses of `R17.AC1` | the metric's kind, `isMonotonic`, temporality, `unit` | `sum`, true, 1, `{USD}` | example | inner loop | none |
| `R17.AC4` | a Claude Code file of two responses, no `cost-state` line, not ended; `--once` | metric names received | `gen_ai.client.token.usage` present, `factory.cost.usd` absent | example | inner loop | none |
| `R17.AC5` | Claude Code file of `t-impl`, two responses, `cost-state` 0.5 then 1.25; `--once`; a second file of `t-impl` whose first line is later; `--once`; an ended pi file; a file whose sessions were delivered, then a `cost-state` line 0.8 appended and a later file of the agent; `--once` | points of `factory.cost.usd` per run | none; one of 1.25; none from the pi file beyond its responses'; one point of 0.8 posted alone, no span | example | inner loop | none: the end of a file is driven by the test's second file (`agent-session-tracing`'s rule) |
| `R17.AC6` | the file of `R17.AC5` after `Item C: start`; an ended file whose responses are in the trace of the round | attributes of the cost points | `anthropic`, `t-impl`, `C`, no `gen_ai.request.model`; the second without `factory.item.id` | example | inner loop | none |
| `R17.AC7` | after `R17.AC5`: a prompt, a response and `cost-state` 2.0 appended, a third file of `t-impl`; `--once`; `--once`; `--final`; then the same with a daemon stopped and started between the exports | cost points of each run | 0.75; none; none; the same with the daemon | example | checkpoint (daemon, a few seconds) | none: `cost_added` in `cursors.json` is read back by every run |
| `R17.AC8` | two ended files: one with no `cost-state` line, one whose last has `"totalCostUSD": "n/a"`; `--once` | exit; spans; metric names | 0; their `gen_ai.chat` spans; token points, no `factory.cost.usd` | example | inner loop | none |
| `R18.AC1` | a pi session of two responses; `--once`; `--once`; then a new scratch factory with the mock answering 503, `--once`, 200, `--once`; a third where the metrics request alone fails: `--once` in the background with the answer `200 1500`, `503` written once the `/v1/traces` request is logged, then `200` and `--once`; a Claude Code file of two responses whose last is held at the first `--once` and released by an appended prompt before the second | `count` and `sum` of type `output` per run, over the accepted `/v1/metrics` requests | 2, then no point; second run count 2 and the sum of the two; over the accepted requests count 2 and the sum of the two (a save after the spans alone loses them); over both runs count 2 (a held response counted once) | example | inner loop | none: platform control (the mock's answer file, rewritten while a request is held) |
| `R18.AC2` | spool records only, no session file; `--once` | metric names of the requests | none of the three | example | inner loop | none |

Gap lines:

- `R2.AC6`, `R2.AC8`: the stimulus "has not ended after 60 seconds" is the clock, and the bound is a constant. A seam (an option or variable that shortens the bound) was proposed and **rejected**: `C2` forbids a variable, an option for the tests only would be a public knob, and a shortened bound would not prove the 60 seconds of `NFR7`. Accepted instead: the proof measures the real bound (60 to 75 s), and the three failing runs are run once per run of the file and shared by both criteria (Architecture, "Tests").
- `R2.AC6`: "the stand-in that sleeps is no longer running" is not met by killing the direct child when the stand-in is a script that starts `sleep`. Accepted change: `bin/status.py` runs in its own process group, killed whole on expiry (Architecture, "Running `bin/status.py`").
- `R2.AC6`, `R2.AC7`, `R9.AC4`: the answer of `bin/status.py` must be controlled. Accepted change: the sampler runs `bin/status.py` as a program, so a shell stand-in replaces it (Architecture, "Running `bin/status.py`").
- `R5.AC4`, `R5.AC10`, `R7.AC3`: in a zone at UTC, a sampler that reads board times as UTC passes too. Accepted: the checks set `TZ=XYZ-2` and compute the expected value with `calendar.timegm`, independently of `time.mktime` (Architecture, "Tests").
- `R9.AC4`: two samples started together may not overlap, and a sampler without a lock would pass. Accepted: a stand-in `bin/status.py` that sleeps 1 second keeps the first sample inside its lock while the second starts.
- `R9.AC5`: a board made unreadable with `chmod 000` is readable by root, which would make the check vacuous in a root container. Accepted: the board is replaced by a folder of the same name, which `open` refuses for every user.
- `R11.AC1`, `R11.AC3`: a daemon writes `last.json` and the spool at every cycle, so the listings and the pending bytes would move under the check. Accepted: those checks run the daemon with `--interval 3600 --sample-interval 3600` and wait for its first cycle (a new `last.json`) before they read; no design change.
- `R4.AC4`, `R3.AC10`: the time of a sample must be observable from outside and lie between readings of the test's clock. Accepted: the time is read once the lock is held, and every record of the sample carries it (Architecture, "Taking a sample").
- `tests/telemetry.test.sh#c_R7_AC4` (a check of `otel-core-and-exporter`, not of this feature): the daemon's first sample can make the first request a metrics one, which fails that check under load. Accepted change: it polls until the spans received are `late`; and that file unsets `HERDR_ENV` (Architecture, "What the sampling changes for the tests of `otel-core-and-exporter`").

Changes after round 0 (findings 0.1 to 0.4), all accepted:

- `R10.AC1` (0.1): the daemon that `up` starts reaches the checks of `script-event-hooks` that run `up` while enabled, and `c_R4_AC7` of `otel-core-and-exporter`. Accepted change: those checks track and stop the daemon and filter logs by `event.name`, and `c_R4_AC7` polls for its span (Architecture, "What the sampling changes for the tests of `otel-core-and-exporter`").
- `R3.AC7` (0.2): `bin/status.py` gives decimal gigabytes (`free / 10⁹`), and `df -Pk` gives 1024-byte blocks; read as binary gigabytes the oracle is off by about 7%, more than its margin of 1 on a disk of 15 GB or more. The oracle converts `Available × 1024 / 10⁹`.
- `R5.AC7`, `R5.AC8` (0.3): the question number is read only at the start of a decision's text, and `wait_seconds` only when both times parsed.
- `R2.AC9`, `R4.AC4`, `R3.AC5`, `R3.AC11`, `R9.AC3` (0.4): the daemon catches `Exception` and not `BaseException`; `item.phase` ends at the time of the line by which the item left, never before its start, and `held_seconds` is at least 0; zero points carry their unit; `lifecycle.json` is checked field by field.

- Revision, `R12`, `R13`, `R14`: a phase interval made only by samples has the times of the samples, which a check controls only through when it runs them. Accepted change: the transition log is a file with a stated format ("The transition log"), so `R12.AC4`, `R13` and `R14.AC4` write its lines with chosen times, and the other checks read the lines back.
- Revision, `R13.AC3`: an export that reads the log during a sample could give a span the old phase, and a later export the new one. Accepted change: the transitions are appended at the start of the sample under `phases.lock`, which the export reads with ("Taking a sample", step 3; "The phase of a span of a session"). The check replays with the cursors removed, as `agent-session-tracing#R7.AC5` does.
- Revision, `R13.AC3` (round 0, finding 0.1): `Context` is built before the session files are read, so a sample of another process during the export escaped the first argument, and two sequential `--once` could not see it. Accepted change: `Context.phase_at` reads the log again for a span that started after the last read. Proof (b) provokes the case: the mock holds its first answer for 3 seconds, a sample changes the phase meanwhile, and a session file read after that holds a turn that starts after the sample; without the re-read the turn gets the old phase in the first export. A checkpoint, about 10 seconds.
- Revision, `R4.AC4` (round 0, finding 0.4): the order of a log and the end of an `item.phase` span rested on the wall clock. Accepted change: a line's time is `max(T6, last.time)` and the span ends at that time; `read_transitions` sorts each item's lines. The check writes a last line in the future, which stands for a clock set back.
- Revision, `R14.AC3`: the equality of two exported identifiers could be met by two wrong values. Accepted: the check also computes the identifier from the formula of the design and the line of `phases.jsonl`, and checks it differs from the `spec` span's.
- Revision, `R4.AC7`: the parent of an `item.phase` span is the `factory.item` span of `agent-session-tracing`, exported only by `--final`. No change: the proof runs `--final`, and needs that feature's code merged first (Shared files).
- Revision, `R6.AC7`: the times of a sample are not chosen by the test. The oracle is the relation the criterion states, computed from the two exported times; no change.

- Revision of item F, `R17.AC1`: `sum_metric` of `script-event-hooks` writes `asInt`, so a cost of 0.043317 cannot be stated. Accepted change: its parameter `value_key` ("Revision of item F: the metrics of the responses"), `asDouble` for `factory.cost.usd`; the oracle is the literal of the requirements.
- Revision of item F, `R17.AC5` to `R17.AC7`: whether the cost of a session was already added is state of the exporter. No observability gap: the points received over several runs show it, and the amount added lives in `cursors.json`, a file the runs share, so a re-run, `--final` and a daemon restart provoke the case from outside.
- Revision of item F, `R15` to `R18`: the `gen_ai.chat` records and the closing pass are code of `agent-session-tracing`, and the histograms of `script-event-hooks`. No seam: a sequencing condition, the tasks come after both are merged here (`C10`).

- Revision of item F, after task 18 was blocked (operator's question 101): the cleaner of `otel-core-and-exporter` redacts the value of `gen_ai.token.type`, a name that holds `token`, so `R15.AC1` to `R15.AC4` could not hold: the four token series merged into one point. Accepted change: `response_metrics` appends the token type to the cleaned attributes of a token observation as a literal list item that does not pass through the cleaner; `histogram_metric` stays E's ("Revision of item F: the metrics of the responses"). No criterion and no proof changes, and the oracles of `R15` stay the literals of the requirements. A negative cost counts as 0, so that `R17.AC3` (a monotonic sum) holds where it meets `R17.AC1`; no check provokes a negative cost (requirements, the note of `R17`).
- Revision of item F, after round 0 (findings 0.2 to 0.6): the cost is read with `_number`, as every number of `agent-session-tracing` (0.2); the premise of a running total is withdrawn and a lower total adds nothing (0.3, Failure Modes); a cost to add with no record is posted alone, with a check in the row of `R17.AC5` (0.4); the times of a point when a cycle reads two files of one series are stated in Failure Modes (0.5); `agent.role` only when the row has a role, in the requirements' table and `R3.AC2` (0.6). Finding 0.1 (sessions alive at the close add no cost) is written as option A of the operator's question 81, provisionally, in the requirements' note, their Out Of Scope and Failure Modes; no proof changes.
- `R4.AC9` (revision `item-id-records`): no gap. The oracle is the item that the test writes in `## Items`, and the `traceId` that the test computes from the formulas of `otel-core-and-exporter` ("Identifiers"), never one read from the script.
No criterion is unverifiable.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `--sample` returns before any file or process when disabled; `start_telemetry_daemon` returns when disabled; `telemetry_line` returns `None` when disabled; checks R1.AC1–AC4 and `tests/status.test.sh` |
| `R2` | Command line (`--sample`, `--sample-interval`); Taking a sample; Running `bin/status.py`; The daemon; checks R2.AC1–AC9 |
| `R3` | The gauges (revision of item F: one `factory.agents` point per agent, `factory.disk.min_free_gb` from `disk_limit`); `phase_of`; points in the sampler state; checks R3.AC1–AC12 |
| `R4` | The transition log (lines, `item.phase` records with `factory.item.id`, `phase_span_id`); `phase_of`; checks R4.AC1–AC9 |
| `R5` | Reading `board/STATUS.md` (questions, decisions); Times of the boards; questions found in decisions and the asked time of a decision (The board logs in the trace of their item); `questions`, `asked` and `decisions` of the state; checks R5.AC1–AC15 |
| `R6` | Reading the board of an item; the table of findings (The board logs in the trace of their item); `findings` and `opened` of the state; checks R6.AC1–AC9 |
| `R7` | Reading `RETRO.md`; Times of the boards; `signals` of the state; checks R7.AC1–AC4 |
| `R8` | Attention lines of the answer; `attention` of the state; checks R8.AC1–AC3 |
| `R9` | The sampler state (keys, `.bad`), `sample.lock`, per-file reading in step 6; checks R9.AC1–AC5 |
| `R10` | `start_telemetry_daemon` at the end of `cmd_up`; checks R10.AC1–AC5 |
| `R11` | `telemetry_line` in `scripts/status.py`, said in the text only; checks R11.AC1–AC4 |
| `R12` | The transition log (`phases.jsonl`, `phases.lock`, `read_transitions`), step 3 of Taking a sample; checks R12.AC1–AC5 |
| `R13` | The phase of a span of a session (`Context`, `phase_line_at`, the attributes of a span of a session); checks R13.AC1–AC3 |
| `R14` | The board logs in the trace of their item (`factory.item.id`, `factory.item.phase`, `span_id`); checks R14.AC1–AC4 |
| `R15` | Revision of item F: `response_metrics`, four observations per `gen_ai.chat` record, `histogram_metric` with the token bounds, `gen_ai.token.type` appended to the cleaned attributes as a literal that does not pass through the cleaner, the `/v1/metrics` request of a batch; checks R15.AC1–AC4 |
| `R16` | Revision of item F: `response_metrics`, one observation per record, `histogram_metric` with the duration bounds; checks R16.AC1–AC3 |
| `R17` | Revision of item F: `response_metrics` with `factory.cost.estimated_usd`, `sum_metric` with `asDouble`; the recorded cost of a Claude Code session (`cost`, `cost_added`, the closing pass); checks R17.AC1–AC8 |
| `R18` | Revision of item F: points per batch, saved with the cursor entry and `series` after every 2xx; no observation, no request; checks R18.AC1–AC2 |
| `NFR1` | Standard library only; `bin/status.py` run as a program, never imported; the test file under both `PATH`s; `tests/lint.sh` |
| `NFR2` | The enabled check first in `--sample`, `start_telemetry_daemon` and `telemetry_line`; R1 checks |
| `NFR3` | `start_telemetry_daemon` catches every failure and prints one line; `telemetry_line` catches every read; `--json` untouched; R10.AC3, R10.AC4, R11.AC2, R11.AC4 checks |
| `NFR4` | Board and Attention texts only in `content`; bodies of metadata; hashes in the sampler state; the transition log holds items, phases and times; R5.AC6, R5.AC12, R6.AC5, R7.AC4, R8.AC3, R12.AC1 checks |
| `NFR5` | One point per metric and attribute set; a record per new line or state; zero points once; one sample per interval; one log line per change of phase; R2.AC4, R3.AC11, R9.AC1, R12.AC1, R12.AC2 checks |
| `NFR6` | Records of spool record version 1 through the writer of `script-event-hooks`; the export unchanged; R2.AC1 check |
| `NFR7` | `STATUS_SECONDS = 60` and the process-group kill; R2.AC6 check |
| `NFR9` | Revision of item F: the attributes of the points are the names of the table of "Revision of item F: the metrics of the responses" and of `factory.agents`; R3.AC2, R15.AC3, R16.AC2, R17.AC2, R17.AC6 checks |
| `NFR8` | The phase of every record read from the log at the record's time, never from the board; R4.AC4, R6.AC6, R12.AC3, R13.AC1, R13.AC3, R14.AC2 checks |
| `C1` | A and B merged into this worktree before this design; their spool, settings, identifiers, writer, enabled check, daemon and mock used as they are |
| `C2` | No variable; `--sample-interval` is an option of `--daemon` |
| `C3` | Changes in `scripts/telemetry.py`, `scripts/agents.py`, `scripts/status.py`; readers follow `bin/status.py` and `bin/metrics.py` |
| `C4` | `tests/lifecycle.test.sh` on `new_factory`, stand-ins for Herdr, `bin/status.py` and `bin/telemetry.py`, the scratch lock folder, the mock on `127.0.0.1`; `HERDR_ENV` unset unless a check sets it with the stand-in first in `PATH` |
| `C5` | `--json` unchanged; R11.AC2 check |
| `C6` | `tests/lint.sh`, `tests/run.sh` under both `PATH`s |
| `C7` | No vendor, host, path or private name in the changed files; texts cleaned by the exporter |
| `C8` | `agent-session-tracing` merged at 8cc87b2; its `factory.item` span parents `item.phase`; `factory.item.phase` of a span of a session set here, `agent-session-tracing#R4.AC7` no longer setting it; merged again when its design is approved |
| `C10` | Revision of item F: B and E merged here (bc71f26, dfc1814); A's design read at the head of its branch, its code merged before the tasks that need it; E's `histogram_metric`, `sum_metric` and `series` reused |
| `C11` | Revision of item F: `scripts/telemetry.py` (`gauges`, `UNITS`, `disk_limit`, `response_metrics`, `sum_metric`'s parameter `value_key`, the session fields and the closing pass), `tests/lifecycle.test.sh`, four rows of the catalog table of `references/running.md`; not `scripts/status.py` nor `scripts/agents.py`; `--json` unchanged |
| `C9` | The revision changes `scripts/telemetry.py`, two rows of the catalog table of `references/running.md` (requirements, Out Of Scope), and the test files that check it: `tests/lifecycle.test.sh`, and one name in each of `tests/formats.test.sh` and `tests/telemetry-round.test.sh` (What the revision changes for the checks of other features); not `scripts/agents.py` nor `scripts/status.py` |
