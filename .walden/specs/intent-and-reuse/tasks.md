---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-22T19:01:18Z
last_modified: 2026-12-22T19:46:32Z
approved_fingerprint: sha256:0b36c93ea9d946665fc2fb7735c66a9342a6fd0c50ddc43eadac8cbee70d33f4
source_design_approved_at: 2026-12-22T18:00:05Z
source_design_fingerprint: sha256:356ab30dbf73d253a903724d6196770bcb1e353d805dba3305a80c02b9ee8ab2
---

# Implementation Plan

The approved design holds the wording: the whole section of the plan, the texts of the four roles, the steps of a reading, the guides and the lines of the document check. Copy the wording from there. No Go code of the product, command, event or board section changes, and `CHANGELOG.md` is not edited here.

**Before task 1.** `skill-discovery` is implemented and has passed its code review, and that commit is merged into this branch. The section of this feature points at its part "Choices", and the walk of task 5 uses its helpers. In the orchestrator role each side changes one of two neighbouring lines: keep both. `launch-safety` also changes `README.md`, `SKILL.md`, `PLAN.md`, the interview and `running.md`, on telemetry and on launches. The order of the two is free. Whoever merges second keeps both sets of guidance.

**Settled after the design, from its last critical reading.** These change no criterion. Where the design is less exact, the plan holds.

1. *An item with more than one repository has more than one text* (`R4.AC4`). The orchestrator role says: `open them in each worktree of the item, and check the risks and the differences that it stated against those texts, the sources of the item and the list of PLAN.md, "Risks": a dependency, a format or a limit that only one of the texts names counts too, also the text of a second repository.` The plan says, in "Stated, then checked": `The orchestrator checks that against the text of the requirements in each worktree of the item, the sources and this list: a dependency that only the text of a second repository names counts too.` The case behind it: the hand-off says "none", the first text names no package, and only the second one names the Acme SDK. `factory approve` accepts both texts, so these words are what sends the orchestrator to the second.
2. *A risk that only the reviewer sees* (`R4.AC10`). The reviewer role keeps `or you find one` in the sentence on a risk that the requirements had no reading for.
3. *A revision that starts at its design* (`R4.AC10`). The row "every revision" in "The steps of a reading" is for a revision that changes the requirements. Any other one still starts at its earliest affected phase. In "A risk that appears later", after the sentence on the reviewer of the design, the plan says: `The same holds for a revision that starts at its design: requirements that it does not change need no step and no new approval.`

**Tests.**

- The new Go tests go in `internal/setup/intent_test.go`, one function for each criterion. They read a round made with the real `Run`, and the guides of the repository, with the helpers of `review_policy_test.go` and `choices_test.go`. Expected clauses are literals of the test, never read from the text under test. A missing file, part, bullet or row fails.
- A clause is looked for where its reader finds it: a part of the section, one bullet, one row or one step, not the whole file.
- They show that the texts are there, reachable and consistent, and that the commands accept the steps. They do not show that a live model follows them.

**Before the item is ready,** run once `go test ./internal/setup ./internal/cli ./internal/agents ./internal/checks`, `tests/lint.sh`, `tests/principles.test.sh`, `tests/lint.test.sh` and the guard of the clock marks. The existing tests pass with no change. The roles stay within their limits of lines. The whole suite runs at integration and is the proof of no task here.

**For the code review.** No proof reads whether a clause makes sense in its place. The review reads the texts against the acceptance checks and points 1 to 3 above, reads the section alone against the seven cases of the design, repeats the search for the old rule in other words, and tries the mutations that each task names.

- [x] 1. Put the comparison, the look for what exists and the risks in the plan
  - Requirements: `R1.AC2`, `R1.AC4`, `R1.AC5`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R4.AC7`, `NFR1`, `NFR3`, `C5`, `C7`, `C8`
  - Design: The section of the plan, Shared files and merge order
  - Add the section "Intent, reuse and risks" to `assets/factory/PLAN.md` after "Item cycle", with points 1 and 3 above. Change the four old sentences of the plan to the new rule: the kind "maintenance" in "Queue", steps 4 and 5 of "Item cycle", and the last sentence of "Delegated approval".
  - `TestIntentR1AC2`: the bullet on state and scope, with a permission written neither as "shall" nor as "shall not", and "Not in this release". Only "Choices" and the board give the state of a technology or a skill, and the plan has that part.
  - `TestIntentR1AC4`: each of the six rows of the table, with who may change the statement: the decision that an approved specification records; the open proposal that waits, the one that goes on with a default, and that both stay open; the permission; the stale name that is no rule; the proof that cannot run, with no question; and the mark that comes from a source. The clause before the approval. No part of the section names the proofs of earlier features, and "Decisions reserved to the operator" of the same plan names no proof.
  - `TestIntentR1AC5`: the bullet on a source that was not read and on two that disagree, with the exception of a change that a source asks for.
  - `TestIntentR3AC2`, `TestIntentR3AC3`, `TestIntentR3AC4`: in "Reuse before building", the four things for each option and the one line when nothing was found; the reasons that pass, the two that do not, and "no obligation"; the two cases that ask, and the wait.
  - `TestIntentR4AC7`: only a round 0 with no blocker and no major ends a reading that is due, and an answer of the operator does not.
  - Mutations for the review: write a permission as a ban when it is left out; put an example of a limit on proofs back into the table; drop the row on an open proposal.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestIntent(R1AC[245]|R3AC[234]|R4AC7)$' ./internal/setup | awk '{print} /^--- PASS: TestIntent(R1AC[245]|R3AC[234]|R4AC7) /{if(!seen[$3]++)n++} END{exit n!=7}'"]
      expect_output: "--- PASS: TestIntentR4AC7 ("
      covers: ["R1.AC2", "R1.AC4", "R1.AC5", "R3.AC2", "R3.AC3", "R3.AC4", "R4.AC7"]

- [x] 2. Tell each role when it compares, states, checks and reads
  - Requirements: `R1.AC1`, `R1.AC3`, `R1.AC6`, `R1.AC8`, `R2.AC1`, `R2.AC2`, `R3.AC1`, `R3.AC5`, `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `R4.AC6`, `R4.AC8`, `R4.AC9`, `R4.AC10`, `R4.AC11`, `NFR1`, `NFR3`, `C2`, `C3`, `C4`
  - Design: The roles, The steps of a reading
  - Change the roles of spec, orchestrator, reviewer and implementer as the design says, with points 1 and 2 above. Add to `assets/factory/skills/create-verification-skill/SKILL.md` that its proposal is read before it is built, and say so in its row of `assets/factory/skills/README.md`. The tester and the monitor get no pointer.
  - `TestIntentR1AC1`, `TestIntentR1AC3`: the two directions and the return to the sources in the plan; in the spec role the paragraph before step 1, for all phases, and the list in the text that closes the step; the line for no difference.
  - `TestIntentR1AC6`, `TestIntentR1AC8`: step 1 of the critical reading, from the sources and not from the writer's list; the last paragraph on maintenance items, and the first pass of the code review that checks it.
  - `TestIntentR2AC1`, `TestIntentR2AC2`: in the step "Requirements", the source or the mark, and the result without its means; the last row of the table of the plan.
  - `TestIntentR3AC1`, `TestIntentR3AC5`: the five places, the three results and the private name; the pointer in the design step, and the one for a maintenance item with a new part and no risk; what a new part is, "owes nothing" in the plan and "no finding" in the reviewer role.
  - `TestIntentR4AC1`: the nine entries, whole and in one place of all the Markdown files of a round, and the way to them in each of the four roles.
  - `TestIntentR4AC2`, `TestIntentR4AC3`: the risks in the closing text, with the line of the plan and "Low risk"; the requirements that stay unapproved also with no risk, and the approval at the start of `design`.
  - `TestIntentR4AC4`: in the orchestrator role and in the plan, both clauses of point 1, on each worktree and on the second repository; adds, never removes, does not judge.
  - `TestIntentR4AC5`, `TestIntentR4AC6`, `TestIntentR4AC8`, `TestIntentR4AC9`: in the orchestrator's bullet on requirements, the reading before the approval, the approval without one, the wait for a reviewer, the late reading, and that the last round decides. The spec role reconciles a corrected approved phase and opens its review again.
  - `TestIntentR4AC10`: a later risk in the plan and in each of the four roles, with points 2 and 3, and the sentence of the plan on the earliest affected phase, unchanged.
  - `TestIntentR4AC11`: the orchestrator's bullet on maintenance items, the proposal of the implementer and the stop on a later risk, what the reviewer reads, and the verify skill.
  - Mutations for the review: put "in the worktree" back in the role, then in the plan; take the second repository out of the plan; take "or you find one" out of the reviewer role; copy one entry of the list into a role.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestIntent(R1AC[1368]|R2AC[12]|R3AC[15]|R4AC([1-6]|8|9|10|11))$' ./internal/setup | awk '{print} /^--- PASS: TestIntent(R1AC[1368]|R2AC[12]|R3AC[15]|R4AC([1-6]|8|9|10|11)) /{if(!seen[$3]++)n++} END{exit n!=18}'"]
      expect_output: "--- PASS: TestIntentR4AC11 ("
      covers: ["R1.AC1", "R1.AC3", "R1.AC6", "R1.AC8", "R2.AC1", "R2.AC2", "R3.AC1", "R3.AC5", "R4.AC1", "R4.AC2", "R4.AC3", "R4.AC4", "R4.AC5", "R4.AC6", "R4.AC8", "R4.AC9", "R4.AC10", "R4.AC11"]

- [x] 3. Give the guides the same rule, and say how a round will judge it
  - Requirements: `R1.AC7`, `R5.AC1`, `R5.AC3`, `NFR1`, `C2`, `C8`
  - Design: The guides
  - Change `references/interview.md`, `references/running.md`, `references/lessons.md`, `SKILL.md` and `README.md` as the design says. The title of rule 3 in `SKILL.md` stays, and so do the numbers of the questions.
  - `TestIntentR1AC7`: in "Writing the plan", what gets a line, what an issue asks that gets none, what "Choices" carries, and the line when nothing was left out; the lines on the screen of the OK; in "Changes of plan", an item that joins, before its first step, and a row that changes.
  - `TestIntentR5AC1`: the eight old sentences are in no Markdown file of a new round, in no guide, and neither in `SKILL.md` nor in `README.md`, also when a line break splits one. The plan, its "Delegated approval" included, the reviewer role and the guides have the new rule in the bullet, row or question that speaks of the approval of requirements or of the start of a maintenance item. The tests of task 2 hold the other three roles.
  - `TestIntentR5AC3`: the row in section 12 of the lessons, with "none" as evidence of ours, what is counted, and none of `improves`, `saves`, `faster` and `cheaper`.
  - Mutations for the review: take the sentence on an item that joins out of `running.md`; put "It goes to an implementer, and then to the reviewer" back into `README.md`, on two lines.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestIntent(R1AC7|R5AC[13])$' ./internal/setup | awk '{print} /^--- PASS: TestIntent(R1AC7|R5AC[13]) /{if(!seen[$3]++)n++} END{exit n!=3}'"]
      expect_output: "--- PASS: TestIntentR5AC3 ("
      covers: ["R1.AC7", "R5.AC1", "R5.AC3"]

- [x] 4. Keep the way to the risks, and the old rule out, in the document check
  - Requirements: `R5.AC2`, `NFR2`, `C1`, `C3`
  - Design: The check of the documents
  - Add the block at the end of `tests/lint.sh`, with the three problems and the lines of the design's table. Its check is named "the way to the list of risks" when it fails, and prints the number of risks when it passes.
  - Add `tests/intent.test.sh`, which `tests/run.sh` finds by its name, with `copy`, `lint` and `caught` of `tests/lib.sh`. Each case breaks one new copy of the tree in one way, asserts first that the edit changed the file, and expects the named check to fail with the line of that file.
    - The way is gone from each of the four roles, and from the plan: five copies.
    - The plan has no part "Risks": one copy.
    - One old sentence is back in the file that had it: eight copies.
    - The unbroken copy passes, and its check counts nine risks.
  - Print `criterion holds (intent-and-reuse R5.AC2)` once, only when every case held.
  - Verification:
    - command: ["bash", "tests/intent.test.sh"]
      expect_output: "criterion holds (intent-and-reuse R5.AC2)"
      covers: ["R5.AC2"]

- [x] 5. Take items with and without a risk through their steps, end to end
  - Requirements: `R3.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC5`, `R4.AC6`, `R4.AC9`, `R4.AC10`, `R4.AC11`, `NFR1`, `NFR2`, `C2`
  - Design: The steps of a reading, Verification Plan, Testability Matrix (G1, G2, G3)
  - Extend the walk of `tests/formats.test.sh`: six more items, registered workers on the fake Core, the real binary. The commands and the line on risks are taken from the roles and the plan, and the walk has none of its own to fall back on.

    | Item | What the walk does and reads | Criteria |
    | --- | --- | --- |
    | no risk | closes `requirements` with the line of the plan. The board has it and the log has no approval. The spec agent approves in its step `design`, and the approval names no round | `R4.AC2`, `R4.AC3`, `R4.AC6` |
    | a risk | a reading with a major: `approve` is refused, also on the corrected text. After a clean reading it passes, and names that round | `R4.AC5` |
    | approved too early | a late reading with a major: `approve` still answers "approved" and the log has no second approval. The corrected text is refused, and approved a second time after a clean reading | `R4.AC9` |
    | a risk that appears at the design | a major at the round of the design, `fixes`, a clean reading of the requirements, a second approval that names it, and `design` again | `R4.AC10` |
    | maintenance, a new part and no risk | the implementer's command writes the comparison on the board, with no reading before the work | `R3.AC1` |
    | maintenance, a risk | the implementer's command closes `preparation` with the proposal, which the board has. A reading with a major, `fixes`, a clean reading, `implementation` | `R4.AC11` |

  - For `R4.AC5`, `R4.AC9`, `R4.AC10` and `R4.AC11` the walk also looks for the clause of the orchestrator role that orders the steps. The commands accept them without this feature, so the clause is what fails on the texts of before.
  - Print `criterion holds (intent-and-reuse <id>)` once for each of the eight criteria, only when every check of that criterion held. `skill-discovery` has criteria with the same numbers: keep the two lists of failures apart, so that a broken check of one feature changes no line of the other. The lines and the counts of the two earlier features stay as they are.
  - Mutations for the review: take `--file <comparison>` out of the command for `preparation`, and only `R4.AC11` fails; take "also one that a round on the design found" out of the orchestrator's bullet, and only `R4.AC10` fails.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "bash tests/formats.test.sh | awk '{print} /^ok    criterion holds [(]intent-and-reuse (R3[.]AC1|R4[.]AC(2|3|5|6|9|10|11))[)]$/{if(!seen[$0]++)n++} END{exit n!=8}'"]
      expect_output: "criterion holds (intent-and-reuse R4.AC11)"
      covers: ["R3.AC1", "R4.AC2", "R4.AC3", "R4.AC5", "R4.AC6", "R4.AC9", "R4.AC10", "R4.AC11"]
