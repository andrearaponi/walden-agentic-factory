# Offline comparison protocol

This benchmark measures the real scratch CLI against the same fake Core and two committed synthetic session files. It does not replay a model or the Todo application. It is not evidence of live token savings, model quality, browser acceptance, or a faster live factory.

## Freeze before changing the candidate

The pinned reference is factory 0.9.0, commit `9e373b7771f1163f09156516ecbd48e7e7b89551`. Keep a detached, clean local clone at that commit. Do not move either source head during a run. Use the same copy of this harness for both revisions; do not select each revision's own harness.

Run `python3 -B .agents/skills/verify-factory/scripts/benchmark.py fingerprint` and save the result before the first baseline run. It hashes the driver, drive wrapper, session harness, fake Core, and both JSONL fixtures. Freeze these files after capturing the baseline. A changed hash requires a new baseline, not a comparison with the old inputs. Documentation and benchmark unit tests are not workload inputs.

## Run

Choose absolute paths outside all worktrees for scratch and evidence. Keep them disjoint. Each evidence directory must be new; even failed evidence is never overwritten. Use private scratch roots, unique prefixes, and comparable path lengths for both variants. The harness creates private HOME, XDG, runtime, session, and lock paths, checks stand-ins, disables notifications and telemetry, runs doctor, and guarantees cleanup through the session trap. No installs or paid agents are involved.

From the worktree containing this frozen harness:

```bash
python3 -B .agents/skills/verify-factory/scripts/benchmark.py run \
  --worktree "$BASELINE_WORKTREE" --label baseline --prefix vfb001 \
  --scratch "$SCRATCH_ROOT/baseline-01" --evidence "$EVIDENCE_ROOT/baseline-01"
python3 -B .agents/skills/verify-factory/scripts/benchmark.py run \
  --worktree "$CANDIDATE_WORKTREE" --label candidate --prefix vfc001 \
  --scratch "$SCRATCH_ROOT/candidate-01" --evidence "$EVIDENCE_ROOT/candidate-01"
```

A successful run has exit 0, `run.json` and `workload.json` with `outcome: pass`, `doctor=OK` in all doctor files, and `post-cleanup-check.txt` confirming evidence preservation and scratch removal. On failure inspect `session.stderr`, `drive.txt`, and the numbered command stdout/stderr. Do not continue driving that session: its trap cleans it. Launch a new session and doctor before retrying. Failed runs remain evidence but do not enter a timing summary.

## Fixed workload and measurements

The workload executes 48 CLI commands: dry-run and team startup, serve shutdown, CLI kinds, scaling and control input, three worktrees, one item, pause and block recovery, a wrong-role completion refusal, commit completion and independent synthetic review, merge request, blocking assistant question, wait/inbox, three status/show/list read cycles, hold/resume, answer, metrics, log verification, all three offline reports, cost breakdowns, default-off telemetry, worker replacement, close and closed-round status.

Only external boundaries are fake. Every factory command goes through `verify-factory.sh exec`. Assertions check dry-run isolation, wrong-role non-mutation, the reviewed short SHA on the board, board read-only behavior, offline reports making no Core calls, doctor freshness, and teardown. The synthetic review does not inspect a seeded application defect; it tests delivery plumbing, not review quality.

Artifacts:

- `run.json`: exact session command, environment platform/Python, UTC start, harness hash, exit, and total session duration (build/setup/doctor/workload/cleanup).
- `build.meta`: actual target commit, source/binary digests, dirty count, Go and factory versions. A dirty source is identified, not represented as a clean commit.
- `commands.json`: exact CLI arguments, caller, expected/actual exit, stdout/stderr bytes, elapsed wrapper time, and per-command fake RPC method/connector counts. Numbered stdout/stderr files preserve outcomes.
- `workload.json`: command count, sum of wrapper durations, stdout bytes, aggregate fake RPC counts, and explicit unknown live usage/cost fields.
- `events.jsonl` and `fake-core-calls.jsonl`: synthetic board and fake boundary evidence only. No raw personal session content is read or reported.

The primary comparables are per-command RPC method counts, connector counts, and stdout bytes. Check these command by command. Elapsed command time includes the shell and Python isolation checks and process creation. It is not pure CLI CPU time.

One macOS calibration used 15 alternating no-op and status controls. `exec -- /usr/bin/true` had a 67 ms median, with a 62 to 75 ms range. Wrapped `status` had a 101 ms median, with a 93 to 134 ms range. Thus roughly 3.2 s of a 48-command, 6.5 s run can be wrapper overhead. Do not subtract these controls as a universal correction. Collect an exec no-op control in each timing campaign under the same host and cache conditions. Report its range and median. Small CLI changes can disappear inside wrapper noise even with repetitions.

Startup RPC counts include the independent watcher; background scheduling can affect those totals. `serve` is stopped before subsequent per-command measurements. Use per-command RPC counts to explain connection reuse; do not infer savings by counting the whole startup window alone. These fakes have no real Core connection latency.

The frozen fake records a digest of delivered `terminal.send` text, not its byte length. Automatic hand-off prompt sizes are therefore outside this benchmark's measurements. For instruction changes, use a separate supplemental offline measurement with identical file sets/inputs at pinned and candidate commits; record the exact commits, paths, UTF-8 bytes and method. Keep that evidence separate from this frozen workload and do not infer delivered prompt length or token savings from file size. Role-instruction edits need not change automatic hand-off prompts.

Stdout is bytes, not tokens. Paths, timestamps and generated identifiers can change byte counts; use equal-length scratch/prefix names and inspect raw outputs before attributing a byte delta to code. Model usage, cache reads, test cost and live USD remain unknown. Synthetic fixture usage is test input, not spend by this benchmark. Human/setup time and worker waiting time are not measured; report them separately if available.

## Repetition and comparison

For any timing comparison use at least five successful runs per variant, sequentially and interleaved: B1 C1, C2 B2, B3 C3, C4 B4, B5 C5. Three runs per side suffice only for functional harness calibration, not a timing conclusion. Reserve the same exclusive measurement resource around each campaign, when the execution environment provides one. Keep hardware, OS, Go, cache policy, power conditions, and all workload inputs fixed. Record run order and other active load. Build/setup time stays separate from measured command time; warm caches for both variants consistently. A single pair is only a smoke test.

```bash
python3 -B .agents/skills/verify-factory/scripts/benchmark.py summarize \
  "$EVIDENCE_ROOT/baseline-01" "$EVIDENCE_ROOT/candidate-01" \
  "$EVIDENCE_ROOT/candidate-02" "$EVIDENCE_ROOT/baseline-02" \
  "$EVIDENCE_ROOT/baseline-03" "$EVIDENCE_ROOT/candidate-03" \
  "$EVIDENCE_ROOT/candidate-04" "$EVIDENCE_ROOT/baseline-04" \
  "$EVIDENCE_ROOT/baseline-05" "$EVIDENCE_ROOT/candidate-05"
```

The summary rejects failed runs and mismatched workload hashes and prints count, range and median for measured seconds, bytes and command count. It makes no significance claim or pass/fail performance threshold. Labels are untrusted grouping text: the frozen summarizer does not enforce commit identity or clean sources. Before using a summary, independently read each `build.meta`: require `GIT_DIRTY=0`, baseline `GIT_HEAD` equal to the pinned reference, and candidate `GIT_HEAD` equal to the declared candidate commit in every run. Report those actual heads and dirty counts with each group. The `baseline_commit` field in `run.json` names the reference, not the revision built. Inspect environment metadata and exact command outcomes too: equal hashes are necessary but not sufficient for a fair comparison.

## Acceptance remains separate

Keep the original ten browser cases, both application recovery outcomes, the same seeded defects, and the same independent review depth when comparing the live application workflow. This benchmark neither replaces nor relaxes them. Do not compare the historical Todo pilot totals against these 48 fixed synthetic commands as a reduction. Any live replay requires separate authorization for model cost and real-service access.

For the broader verification-skill audit, exercise each feature in [features/README.md](features/README.md), not only this workload. Existing focused proofs include `tests/verify-factory.test.sh`, the three `*E2E_VerifyFactory` report tests, `TestStatus_R4_AC12_PendingAssistant_EndToEnd`, and Core lifecycle/watch tests. They cover separate contracts, including report rounding, stream failures, and loopback telemetry. A Go test that drives a compiled CLI is distinct from a fake in-process assertion; report the entry point actually used. Do not call unrun feature paths verified.

Driver unit checks (no app launched):

```bash
python3 -B -m unittest discover -s .agents/skills/verify-factory/scripts -p 'benchmark_test.py' -v
```
