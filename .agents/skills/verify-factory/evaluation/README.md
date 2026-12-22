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

A verdict is `holds` when every check holds, `gap` when none does, `partial` in between, and `unknown` when the probe could not run. An unknown is never a pass. `compare` fails when a check that held is lost, or when a scenario is unmeasured.

The harness (`verify-factory.sh` and `fake-hc.py`) is shared and may change. Each result records its digests. When they differ from the baseline, run the base and the candidate again with one copy of this folder before you conclude anything.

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

`MANIFEST.sha256` holds the digests of the scenarios, the rubric, the cases, the baseline and the driver. `tests/slim-evaluation.test.sh` fails when one of them changes. To change a frozen input, say why in the commit, run the base again with the new input, replace `baseline.json`, and run `evaluate.py freeze`. Never change a scenario so that a candidate passes it.

## Limits

- The fake Core does not show the environment of a worker, only what the factory asks of Core. C06 checks what the preview says, not what a worker receives.
- C07 and C08 set the `keep` flag in the state of the fake Core. A real Core was not observed.
- The baseline ran on macOS. The verdicts were not measured on Linux.
- The scenarios, the checks and the rubric have one author. A reviewer who did not write them should read them before a result decides anything.
- No scenario measures time, tokens or cost. [benchmark.md](../benchmark.md) covers the command counts and bytes of a fixed workload.
