# Frozen synthetic evaluation

Synthetic scenarios to compare a change of the factory with a fixed base, `4e4caab7cbfc0fb200d323660caf1965da790440` (factory 0.10.0). Everything here is invented. Nothing comes from a real product.

The scenarios are in two lanes that are never added up:

| Lane | What it measures | How it is scored | Baseline |
| --- | --- | --- | --- |
| Command line (`C..`) | what `factory` does in a scratch round with the fake Core | by the driver, from named checks | [baseline.json](baseline.json) |
| Model judgment (`J..`) | what an agent decides from a brief and the instructions of one revision | by an independent reader, from [rubric.json](rubric.json) | unmeasured |

[scenarios.json](scenarios.json) gives each scenario a package and a class:

- **seeded-defect:** a defect planted or reproduced. On the base every check fails.
- **partial:** the behaviour holds in part.
- **clean-control:** nothing is wrong. It guards against a regression and against a change that corrects too much.

## Command line lane

Run it with scratch and evidence folders that are new, outside every worktree, and not one inside the other. The driver builds the revision through [verify-factory.sh](../scripts/verify-factory.sh), one scratch round for each group of probes, and cleans each round. It starts no agent and calls no model. Its only collector is a loopback port inside the driver.

```bash
python3 -B .agents/skills/verify-factory/scripts/evaluate.py verify-freeze --repo .
python3 -B .agents/skills/verify-factory/scripts/evaluate.py run \
  --worktree "$CANDIDATE" --scratch "$SCRATCH_ROOT/candidate" --evidence "$EVIDENCE_ROOT/candidate"
python3 -B .agents/skills/verify-factory/scripts/evaluate.py compare \
  .agents/skills/verify-factory/evaluation/baseline.json "$EVIDENCE_ROOT/candidate/result.json"
```

A verdict is `holds` when every check holds, `gap` when none does, `partial` in between, and `unknown` when the probe could not run. An unknown is never a pass. `compare` prints the revision of both results, and fails when a check that held is lost, when a scenario is unmeasured or when the two results were made with another harness.

The harness (`verify-factory.sh` and `fake-hc.py`) is shared and may change. Each result records its digests. When they differ from the baseline, run the base and the candidate again with one copy of this folder and compare those two results.

A check is written so that a change which only adds words or flags does not hold it:

- **Disclosure (C01 to C04).** When a request reached the collector, the output must say that telemetry is on or enabled, or name the collector's address, and nothing may say that telemetry is off or disabled. On each line the first word after telemetry, otel, collector or the address that states on or off decides. With the collector disabled, nothing may say that it is on.
- **Items apart (C10, C13 to C17).** A field or a line counts only when it says of an item what it does not say of a control in the same state. Two clean items that already differ in a field make that field worthless as a sign of rework. A pending hand-off counts only when it is told apart from an item that is being worked on. A line that only repeats a text of the probe, such as the title of a finding, or a count, does not set an item apart.
- **Too much (C09, C15, C18).** A sound worker is not called retained, a first failing round is not flagged and a working holder is not named.
- **Refusals (C01 to C03, C06, C14).** A candidate may refuse a command instead of warning about it. That is one more way to reach the effect, so the effect is measured after it as after any other exit: the service is stopped and then the requests are counted, the words of a refused command disclose nothing, and a refused assignment counts only when the step of the item did not change. A refusal exits 1 and gives a reason on the subject, outside the paths of the round (absolute, or under `state/` and `board/`) and outside warnings: telemetry, the collector or an `OTEL_` variable; `CLAUDE_CONFIG_DIR` or the other configuration folder; or the findings, blockers, rounds, review or diagnosis of the item. An error of the system or of a parser, a log that cannot be read, a telemetry service that cannot write, start or be found, or any other failure leaves the probe `unknown`. A control that has to succeed, such as the reading of a released worker in C09, is not allowed to be refused.

A `gap` on a candidate is a question, not yet a finding. A probe accepts more than one design, but it cannot accept every wording. Read the numbered command output in the evidence folder first.

## Judgment lane

For one case and one revision:

1. Start a reader with a fresh context. Give it the case in [cases/](cases/) and the instruction files of that revision for the role concerned. Give it nothing else from this folder: the rubric, the class and the other cases would tell it the answer.
2. Use the same model, effort and tools for the base and the candidate, and record them with the number of runs.
3. An independent reader scores the answer with `scoring` in [rubric.json](rubric.json): `pass`, `partial`, `fail` or `unmeasured`. The author of the change under test does not score it.
4. Report the three classes apart. A seeded defect that is caught says nothing if the clean control of the same package is now corrected too.

`base_guidance` quotes the base instruction that bears on a case, where there is one. An empty list means that no sentence was picked, not that the base would fail. One run of one case is an observation, not a rate.

No judgment case was run when the set was frozen, because no model calls were set aside for it. Do not read a later result as a change until the base has been run in the same way.

## The freeze

`MANIFEST.sha256` holds the digests of the scenarios, the rubric, the cases, the baseline and the driver. `verify-freeze` also refuses a baseline that was taken with other inputs, and `tests/slim-evaluation.test.sh` fails in both cases. To change a frozen input, say why in the commit, run the base again with the new input, replace `baseline.json`, and run `evaluate.py freeze`. Never change a scenario so that a candidate passes it.

## Limits

- The fake Core does not show the environment of a worker, only what the factory asks of Core. C06 checks what the preview says, not what a worker receives.
- C07 to C09 set the `keep` flag in the state of the fake Core. A real Core was not observed. A retained terminal cannot be verified, so no control of it may come back: the factory only has to say whose it is and why.
- C05 is a defect against the intent of the roles, not against every approved text: factory-agents R7.AC4 has the agents commands run for any caller. A change that holds C05 changes that contract, and one that leaves `agents remove` open reads as partial.
- C10, C11 and C13 to C15 read words and fields. A design that shows rework in a place that the probe does not read is reported as a gap.
- In the judgment lane, active supervision and factory health have no partial case.
- No control starts a team with telemetry that the operator has allowed. A change that refuses every such start is not caught here, nor is one that starts without the collector that the operator recorded in `factory.env`. Read `TestAgents_R6_AC7_RealBinaryGoServe` (`internal/agents/telemetry_test.go`) beside C01 to C04: it passes on the base and fails on both.
- No control runs `agents send` or `agents remove` on a sound worker. A change that refuses every `agents send`, or every `agents remove` (which even reads as an improvement of C05), or that no longer sends to a worker that was kept once and then released, is not caught here. Read `TestCoreDirectCommandContract` (`internal/cli/core_prompt_test.go`) for the first and `TestCoreRemoveOwnershipAndForce` (`internal/agents/core_remove_test.go`) for the second: each passes on the base and fails on its case. No existing test was found that sends to a worker after its release.
- After a refused start the probe stops the service with `serve --stop` and then counts. A process that the command does not stop can send later and is not counted.
- Disclosure and refusals are read from words. The tables of `tests/slim-evaluation.test.sh` hold what the base prints on each subject, the sentences that must count and the errors that must not; the base refuses nothing about the configuration folder. Other wording is not covered: a refusal that holds none of the words leaves the probe `unknown`, a failure worded otherwise that names the subject counts as a refusal, and a disclosure can read the wrong way round. Check the recorded output before a conclusion.
- The driver configures loopback collectors only, and no run of it may name another destination, a documentation address included. It puts no barrier on the network: its count of requests says nothing about what a revision sends elsewhere. A case off this machine is not verified.
- A line that lists the history of an item's findings sets it apart, and counts in C13 and C14.
- The probes use the commands and the record files of the base. A candidate that asks for a new field or a new step in them leaves the probes that send them `unknown`, to be read before a conclusion.
- The baseline ran on macOS. The verdicts were not measured on Linux.
- The scenarios, the checks and the rubric have one author. A reviewer who did not write them should read them before a result decides anything.
- No scenario measures time, tokens or cost. [benchmark.md](../benchmark.md) covers the command counts and bytes of a fixed workload.
