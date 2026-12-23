---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-23T04:53:53Z
last_modified: 2026-12-23T05:08:49Z
approved_fingerprint: sha256:be1bbb870ff31042a6d081b7df7f3241976c647becbf8df3bb1dbbc161d58157
source_design_approved_at: 2026-12-23T04:08:39Z
source_design_fingerprint: sha256:afea927d2eee06a5e437ab0d354cf832c3f881063a4759902a7105bd6313415e
---

# Implementation Plan

The approved design holds the wording: the part of the plan, the two points of the orchestrator, the paragraph and the sentences of the reviewer, the text of the two owners of corrections, the triggers, and the other texts. Copy it from there, word for word, with the points below. No step, command, event, field or board section is added, and `CHANGELOG.md` is not edited here.

**Settled after the design.** These change no criterion. Where the design says something else, the plan holds.

1. *Where the end-to-end cases stand* (finding 0.26). They go in the walk of `tests/formats.test.sh`, which is where `CONTRIBUTING.md` wants a check that binds what a role shows to what a command reads: the four forms are such a format. There is no `tests/repeats.test.sh`, no second build or round, and no copy of the helpers of the walk. What the design says of that script and of `tests/formats.test.sh` staying as it is falls.
   - The block goes at the end, before `finish`, with a list of failures of its own, as the two blocks above it have. No line above it changes: not a case, not a helper, not the team. The second reviewer that the hand-offs need joins inside the block, with a row made from the one of the first reviewer and `agents add`.
   - It takes the forms and the commands from the installed roles and has none to fall back on: a role that lost one makes the check fail.
   - It prints `criterion holds (review-convergence <id>)` once for each of its six criteria, only when every check of that criterion held.
   - For `R3.AC3` it also reads who may diagnose, in the plan and in the orchestrator role of the round. The commands accept those hand-offs without this feature, so the hand-offs alone prove nothing.
2. *An implementer that is busy.* The orchestrator waits for an agent that is only busy, as its point says. The implementer role says the same from its side, so that a diagnosis on another item never takes it away from its own step. In "Reproduction", after "and its record is the answer.", it gets: ``When you hold an open step, close it before you start the diagnosis.``
3. *One more shared file.* `herdr-observers` also changes `assets/factory/PLAN.md`, in the part on the team. This feature changes "Kinds", "Item cycle" and the part before "Dependent items", so Git merges the two without a conflict. With both, the orchestrator role has 79 of its 80 lines. This feature adds none after its two points.

**Tests.**

- The new Go tests go in `internal/setup/repeats_test.go`, `internal/round/repeats_test.go`, `internal/status/repeats_test.go` and `internal/cli/repeats_test.go`, with the helpers that their packages have. Expected values are literals of the test, never what the code or the text under test gives.
- The tests of `internal/setup` read a round made with the real `Run`. They look for a clause where its reader finds it, and compare a point that has a limit with its whole line. A missing file, part, point or line fails.
- A test that says "in memory" changes a copy of the text that it has read, and expects its own check to report that copy. Each edit asserts first that it changed something.
- They show that the texts are there, whole and in order, and that the commands accept what the texts ask. They do not show that a live model follows them (`NFR2`), and nothing is compared with an evaluation case.
- No new harness is built.

**The order.** Task 1 goes all the way once: the role shows a form, the command takes or refuses it, and `status` shows the loop. Task 2 adds who says why, and what holds the correction back. Task 3 takes the old rule out of the last texts and keeps the forms and the roles together.

**Before the item is ready,** run once `go test ./internal/setup ./internal/round ./internal/status ./internal/cli ./internal/board ./internal/view ./internal/web ./internal/wait ./internal/metrics ./internal/rework ./internal/telemetry`, `tests/lint.sh`, `tests/lint.test.sh`, `tests/principles.test.sh`, `tests/intent.test.sh`, `tests/verification.test.sh`, `tests/slim-review.test.sh` and the guard of the clock marks. The end-to-end command is `bash tests/formats.test.sh`: it has to print the lines `criterion holds` of `engineering-principles`, `skill-discovery` and `intent-and-reuse` as before. No existing test, case or proof command changes. The roles stay within their limits of lines. The whole suite runs at integration and is the proof of no task here.

**For the code review.** No proof reads whether a clause makes sense in its place. The review does these by hand, and its record says so:

- it takes the five findings of `R1.AC1` and the eight cases of the design's table through the installed texts, and says which sentence decides each;
- it follows a chain in a team with one reviewer and one implementer, on code and on a specification, up to the question to the assistant;
- it tries the mutations that each task names.

- [x] 1. Let a reviewer name a defect that comes back, and show it in `status`
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R3.AC1`, `NFR1`, `NFR2`, `NFR3`, `C1`, `C2`, `C3`, `C4`, `C5`
  - Design: The part of the plan, The roles (reviewer), The code, Failure Modes And Tradeoffs
  - Add "When a defect comes back" to `assets/factory/PLAN.md`, before "Dependent items", whole. In the reviewer role change "Handing in a round": the sentence on `closes`, and the paragraph that follows it. Win its two lines as the design says.
  - Add `internal/round/repeats.go` with `GoesBack` and `OpenRepeats`, the attention line in `internal/status/status.go`, and the refusal in `internal/cli/review.go`. The refusal comes after every check that exists, the one on the commits included, so that a round with two mistakes gets the message that it gets today.
  - `TestRepeatsR1AC1`, texts: the plan's point on a repeat, whole; the reviewer's paragraph, whole; the sentence on `closes`, with no `still open` in it. The four forms, as the installed role shows them between backticks, are read by `GoesBack` as the relation and the id that the test writes out.
  - `TestRepeatsR1AC1Reading`: a table of titles. The five findings of the criterion; the forms between backticks and asterisks, with a capital letter, with a space, a colon or a comma after the id; no id; words with no colon; a form further on in the title.
  - `TestRepeatsR1AC2Reviewer`: the sentence on "no repeat", and the one on the third failing round.
  - `TestRepeatsR3AC1`: the reviewer's sentences on the diagnosis, on a proposal of its own that failed and on whether the earlier diagnosis failed; the plan's point on the diagnosis, whole, and the one on the same explanation again, whole.
  - `TestRepeatsR1AC3`: `9.9`, an id of the same round, no id, an empty place and a text longer than 40 characters, each with each form. Exit status, what stands there, `next: factory show A`, and the bytes of the log before and after. Then what is accepted: the right id, a closed finding, a left one, `9.9` further on in a title, and any title in a round of the integration. With a wrong commit too, the message is the one on the commit.
  - `TestRepeatsR2AC1Open`: `OpenRepeats` on findings written by hand: each relation, a repeat carried on through two findings, a first finding carried on, an unknown id, a closed and a left repeat.
  - `TestRepeatsR2AC1`: the line in the text and in the JSON, written by hand, for each relation, a minor, a finding after a clean round and a repeat that was carried on. It stays after an assignment of `reproduction` and of `fixes`, reads the same in an open, a held and a closed round, and is as long with a title of 60,000 bytes as with a short one. It goes when the repeat is closed, and when it is left.
  - `TestRepeatsR2AC2`: no line for one failing round, for two with different defects and for a first finding that is carried on. In the log with a repeat the line is there before the round that closes it and gone after it. The line on three failing rounds keeps its words.
  - `TestRepeatsR2AC3`: the line on a `ready` and on an `integrated` item, and none on a delivered and on a dropped one.
  - `TestRepeatsR2AC4`: a log as it was before this feature, with `still open: 1.1 x`, `still open: 1.1: x` and an unknown id. The lines, exit status 0, and every file of the round with the same bytes afterwards.
  - The walk, one maintenance item: a round with a major, `fixes`, and a second round. With `9.9` in the form of the role it is refused, with the message and the log unchanged. With the right id it is accepted, and the line is in the text and in the JSON. `merge request` is accepted, the item is `ready` and the line is still there. A first finding gives no line.
  - Mutations for the review: leave the refusal out, and `R1.AC3` fails; put the line behind the condition for open items, and only `R2.AC3` fails in the walk; change one word of a form in the role, and `TestRepeatsR1AC1` fails.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestRepeats(R1AC1|R1AC1Reading|R1AC2Reviewer|R1AC3|R2AC1|R2AC1Open|R2AC2|R2AC3|R2AC4|R3AC1)$' ./internal/setup ./internal/round ./internal/status ./internal/cli | awk '{print} /^--- PASS: TestRepeats(R1AC1|R1AC1Reading|R1AC2Reviewer|R1AC3|R2AC1|R2AC1Open|R2AC2|R2AC3|R2AC4|R3AC1) /{if(!seen[$3]++)n++} END{exit n!=10}'"]
      expect_output: "--- PASS: TestRepeatsR2AC4 ("
      covers: ["R1.AC1", "R1.AC3", "R2.AC1", "R2.AC2", "R2.AC3", "R2.AC4", "R3.AC1"]
    - command: ["bash", "-o", "pipefail", "-c", "bash tests/formats.test.sh | awk '{print} /^ok    criterion holds [(]review-convergence (R1[.]AC3|R2[.]AC[13])[)]$/{if(!seen[$0]++)n++} END{exit n!=3}'"]
      expect_output: "criterion holds (review-convergence R2.AC3)"
      covers: ["R1.AC3", "R2.AC1", "R2.AC3"]

- [x] 2. Have somebody else say why before the next correction
  - Requirements: `R1.AC2`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R3.AC6`, `R4.AC1`, `R4.AC2`, `R4.AC3`, `NFR1`, `NFR2`, `C2`, `C3`, `C4`
  - Design: The part of the plan, The roles, The hand-offs, The other texts
  - Orchestrator role: the two points in place of "Third round", and the sentence in "Reproduction". Reviewer role: the sentence on leaving a finding, with its exception, and the one on a diagnosis in "Reproductions and measurements". Spec and implementer role: the text on a finding that is a repeat. Implementer role: the heading and the sentence of "Reproduction", with point 2.
  - The three triggers of `principle-attack-the-premise`, the list by role and the origin row of `skills/README.md`, and the section "In the factory" of the text that they open.
  - The two passages of the plan on `reproduction`, `board/_ITEM.md`, and the three rows of `references/running.md`.
  - `TestRepeatsR1AC2Orchestrator`: the orchestrator gets what a third or later failing round does not say, before the next correction.
  - `TestRepeatsR3AC2`: the orchestrator's first point, whole. The point "Third round" is gone.
  - `TestRepeatsR3AC3`: the plan's point on who may diagnose and the orchestrator's second point, both whole; the sentence of the reviewer and of the implementer role on such a step, with point 2; the three triggers and the file that each opens, which says that one failed correction is enough.
  - `TestRepeatsR3AC4`: in the orchestrator's second point the condition with "no reviewer and no implementer", what the question names, and who may offer an item of its own; the row of `running.md` on that question.
  - `TestRepeatsR3AC5`: the two numbered points of the plan, each whole, in this order and under the sentence that starts them. The eight cases of the design's table, each with the point and the clause that decide it, among them an objection that holds while the check still shows the defect, a failed check, an objection that does not hold and a defect elsewhere that the correction brought in. In memory: the points exchanged, and "also while its check still shows the defect" taken out; each is reported. The text of the owners, whole, is the same in both roles.
  - `TestRepeatsR3AC6`: the orchestrator's sentences on an approved text and on a premise of the operator; the two passages of the plan, which send the item back to the owner of the correction, code included.
  - `TestRepeatsR4AC1`: the plan's last point, whole; the reviewer's sentence on a lower severity. Every line with `finding leave` or `agree to leave`, in the Markdown files of a new round, the references, `SKILL.md` and `README.md`, is one of three that the test writes out whole. In memory: a fourth line, and the reviewer's sentence without its exception; each is reported.
  - `TestRepeatsR4AC2`: the orchestrator's sentence with its command and `--question <n>`, and the one on an answer that nobody gave.
  - `TestRepeatsR4AC3`: the orchestrator's sentence on the work that does not depend on the item, with no hold of the round.
  - The walk, with the item of task 1 and one more. Each hand-off is followed by the step and the holder in `status --json`, where `fixes` reads as `implementation` for an implementer and as `spec` for the spec agent:

    | Item | What the walk does and reads | Criteria |
    | --- | --- | --- |
    | the maintenance item, after its second round and before `merge request` | `reproduction` to the second reviewer, which closes it with its diagnosis; the board has it | `R3.AC3` |
    | the same | `fixes`; the implementer objects with the `blocked` command of its role; `reproduction` to the first reviewer; `fixes` again, which the implementer closes | `R3.AC5` |
    | a specification, with a repeat in its second round 0 | `reproduction` to the implementer, who wrote none of it and holds no open step then, and `fixes` to the spec agent | `R3.AC3` |
    | the maintenance item, after `merge request` | a question to the operator that names what stays broken, its answer, and the orchestrator's `finding leave` with that number. The log has the number, and the line of `status` goes | `R4.AC2` |

  - The walk also looks for the clause of the plan and of the orchestrator role that each of the three criteria rests on, as point 1 says.
  - Mutations for the review: take "or else to an implementer that may, also one of another item" out of the orchestrator role, and only `R3.AC3` fails in the walk; take the `blocked` command out of the implementer role, and only `R3.AC5` fails; take `--question <n>` out of the orchestrator role, and only `R4.AC2` fails.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestRepeats(R1AC2Reviewer|R1AC2Orchestrator|R3AC[2-6]|R4AC[1-3])$' ./internal/setup | awk '{print} /^--- PASS: TestRepeats(R1AC2Reviewer|R1AC2Orchestrator|R3AC[2-6]|R4AC[1-3]) /{if(!seen[$3]++)n++} END{exit n!=10}'"]
      expect_output: "--- PASS: TestRepeatsR4AC3 ("
      covers: ["R1.AC2", "R3.AC2", "R3.AC3", "R3.AC4", "R3.AC5", "R3.AC6", "R4.AC1", "R4.AC2", "R4.AC3"]
    - command: ["bash", "-o", "pipefail", "-c", "bash tests/formats.test.sh | awk '{print} /^ok    criterion holds [(]review-convergence (R3[.]AC[35]|R4[.]AC2)[)]$/{if(!seen[$0]++)n++} END{exit n!=3}'"]
      expect_output: "criterion holds (review-convergence R4.AC2)"
      covers: ["R3.AC3", "R3.AC5", "R4.AC2"]

- [x] 3. Leave no text with the old rule, and keep the forms and the roles together
  - Requirements: `R5.AC1`, `R5.AC2`, `R5.AC3`, `NFR2`, `C1`, `C3`, `C5`
  - Design: The other texts, Options Considered (What holds the forms and the roles together)
  - Change `references/lessons.md`: the end of the history in section 3, the row of section 12, and the sentence of its introduction that names the rows not from pstack.
  - `TestRepeatsR5AC1`: no Markdown file of a new round, no reference, and neither `SKILL.md` nor `README.md` has one of the old sentences, also when a line break splits one. The list, from the texts before this feature:
    - "**Third round:**", "do not hand out a third fix" and "the sentence that both fixes assumed", of the orchestrator role;
    - "when you are asked what two fixes both assumed", of the reviewer and the spec role;
    - "a blocker or a major that is still open goes in `closes`", of the reviewer role;
    - "Only for reproduce-first items.", of `board/_ITEM.md`;
    - "Tell the orchestrator to hand out no further fix", of `references/running.md`;
    - "The rule now counts the second fix of the same proof", of `references/lessons.md`.

    In memory each sentence is put back in the file that had it, and the check names that file. What stays is there: the reviewer's sentence on a proof that was fixed twice, one signal for each loop, the upstream part of the text on attacking the premise, and the history in section 3.
  - `TestRepeatsR5AC2`: one check over the plan and the four roles, which takes the forms from the reviewer role and gives them to `GoesBack`, and looks for the part of each role in it. It reports nothing for the unbroken texts. In memory, eight broken copies: one form changed, once for each of the four, and the part of the rule taken out, once for each of the four roles. Each gives one problem, which names the file.
  - `TestRepeatsR5AC3`: the row of section 12, with what the criterion has a retrospective count, the diagnosis of another agent as first pass in `factory rework`, and the titles with an earlier id and no form; its source and the introduction agree; none of `improves`, `saves`, `faster` and `cheaper` in it.
  - Mutations for the review: put "Third round" back in the orchestrator role next to the new points; write `reopened: 1.1` for `returned: 1.1` in the reviewer role; take the text on a repeat out of the spec role.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestRepeatsR5AC[123]$' ./internal/setup | awk '{print} /^--- PASS: TestRepeatsR5AC[123] /{if(!seen[$3]++)n++} END{exit n!=3}'"]
      expect_output: "--- PASS: TestRepeatsR5AC3 ("
      covers: ["R5.AC1", "R5.AC2", "R5.AC3"]
