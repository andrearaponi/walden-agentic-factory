---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-23T01:03:03Z
last_modified: 2026-12-23T01:14:10Z
approved_fingerprint: sha256:45e3c9f40ecf68925f5576962ea2b2801df5e160d51b6be20dac43e598528d51
source_design_approved_at: 2026-12-22T23:53:31Z
source_design_fingerprint: sha256:0403f0f651f3b16dc01faf8c5539611852cd6a831b5392126f7408e7995fc79d
---

# Implementation Plan

The approved design holds the wording: the whole procedure, the sentences of the three roles, the paragraph of the plan, the lines of the other documents and those of the document check. Copy the wording from there, with the three sentences of point 1 below in place of theirs. No Go code of the product, command, event or board section changes, and `CHANGELOG.md` is not edited here.

**Settled after the design, from its last critical reading.** These change no criterion and no word of the procedure, the definition of a harness included. Where the design is less exact, the plan holds.

1. *A harness that goes away, and where the answer stands* (`R4.AC1`, finding 0.42). The criterion holds for a proof and for a harness, dropped, joined or made smaller. Each of the three ways to "Keep the coverage" names both, and says that the proof which still fails when the criterion is broken is named in the text that closes the step:
   - the spec role, in the paragraph on a phase that is sent back: ``When a correction or a revision drops, joins or makes smaller a proof or a harness, read "Keep the coverage" of `{{FACTORY}}/skills/verification-design/SKILL.md` first, and name in the closing text what it asks for.``
   - the implementer role, in step 2: ``Before you drop, join or make smaller a test or a harness, or look for a cheaper proof, read "Keep the coverage" of `{{FACTORY}}/skills/verification-design/SKILL.md`, and name what it asks for in the record that closes the step.``
   - the implementer role, in "Maintenance items", at the end of the first paragraph: ``You are the writer that `{{FACTORY}}/skills/verification-design/SKILL.md` speaks of: read it when a proof has to drive or observe the product or needs something that does not exist yet, and before you drop, join or make smaller a proof or a harness that exists. The record that closes the step then names what its "Keep the coverage" asks for.``

   The case behind it: a reviewer reports a stand-in as not needed, and the spec writer takes it out in `fixes`. That is no proof by the letter, and the 404 that it showed would go with it unnoticed.
2. *Two lines of the definition that no row of the matrix names* (`R6.AC1`, finding 0.43). The table in "What a harness is" is compared as one block of five lines: its headings `| A harness | None |`, the rule below them and the three rows. The line that starts "Every new harness is a new system of verification" is compared whole: it makes a new harness a risk, and has it read before anyone builds it when there is no specification.

3. *An identifier that is not ours* (`C4`). The requirements write `R4.AC11` there without its feature. It is `intent-and-reuse#R4.AC11`, the proposal of a maintenance item, and this feature has no criterion of that number. `walden validate` asks for it all the same, so task 2, which changes the part of the implementer role that it is about, names it. No proof here says that it covers it: `walden trace` shows it as a hole, and that is right. `TestIntentR4AC11` holds it, unchanged.

**Tests.**

- The new Go tests go in `internal/setup/verification_test.go`, with the helpers of `review_policy_test.go`, `choices_test.go` and `intent_test.go`. They read a round made with the real `Run`. Expected clauses are literals of the test, never read from the text under test. A missing file, part, step, bullet or line fails.
- A clause is looked for where its reader finds it: a part of the procedure, a step or a bullet of a role, the line below the list. A sentence with a limit is compared with its whole line where the design says so.
- One function for each criterion. Four criteria need the procedure and more than one role. Each has two functions: `Text` for the procedure and the spec role, which task 1 builds, and `Roles` for the rest, which task 2 builds. Task 2 runs both and is the proof of the criterion.
- They show that the texts are there, reachable and consistent. They do not show that a live model follows them.
- No harness is built. A test that reads a text, and a script whose broken copies and expected lines are spelled out, are none by the definition of the feature.

**The order.** Each task ends in something that a reader of a new round, or of the repository, can observe. Task 1 goes all the way once: `init`, one role, its path, the text. Task 2 adds the other two roles, task 3 the way from the list of risks. Task 4 keeps all of them.

**Before the item is ready,** run once `go test ./internal/setup ./internal/cli ./internal/agents ./internal/checks`, `tests/lint.sh`, `tests/principles.test.sh`, `tests/intent.test.sh`, `tests/lint.test.sh` and the guard of the clock marks. The end-to-end command is `bash tests/formats.test.sh`, unchanged: its walk takes the commands for `preparation`, for the stop and for the closing text from the roles and the plan of a round, with the real binary and the fake Core. It has to print `criterion holds (intent-and-reuse R4.AC10)` and `criterion holds (intent-and-reuse R4.AC11)` as before, which are the steps that the rules of this feature use. No existing test changes, `TestIntentR4AC1`, `TestIntentR4AC11` and `TestIntentR5AC3` included. The roles stay within their limits, and none gains a line. The whole suite runs at integration and is the proof of no task here.

**For the code review.** No proof reads whether a clause makes sense in its place. The review does five things by hand, and its record says so:

- it reads the texts against the acceptance checks and against the points above;
- it reads the three synthetic texts of `R5.AC1` against the reviewer role, and says for each which sentence has it reported;
- it reads `create-verification-skill`, and the borrowed steps of `maintain-verification-skill`, for a sentence that goes against the rules;
- it follows the case of point 1 for a correction of a specification, for an implementation and for a maintenance item, once with a proof and once with a harness, and says where the answer stands each time;
- it tries the mutations that each task names.

- [x] 1. Lead the spec writer of a new round to one text on how an item is proven
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R4.AC1`, `R4.AC2`, `R4.AC3`, `R5.AC4`, `R6.AC1`, `NFR1`, `NFR3`, `C2`, `C3`, `C4`, `C6`, `C7`, `C8`
  - Design: The text, The roles (Spec), The other documents
  - Add `assets/factory/skills/verification-design/SKILL.md`, word for word. Change the spec role in "Design", in "Tasks", at the end of the step that runs every proof once, and in the paragraph on a phase that is sent back, with point 1. Take the question "what the proofs cost" out of its last step.
  - List the procedure in `assets/factory/skills/README.md`, `SKILL.md` and `README.md`, as written for this factory and not taken from pstack. It goes with the text: `tests/lint.sh` refuses a procedure without its row.
  - `TestVerificationR1AC1`, `TestVerificationR1AC2`, `TestVerificationR1AC3`: in "Thin outcomes", the plan that passes and the one that fails; what a task without an outcome names, the two reasons that do not pass, the refactor, the two repositories and the task that only proves, with the first outcome before the others; the order, which starts no item before one that it needs. The clause in the step "Tasks" of the spec role, and the file that its path opens.
  - `TestVerificationR2AC2`, `TestVerificationR2AC3`: in "Clients and tools", at least one proof through such a client, the wrong content type, the file read back by its own writer, the command, and what owes nothing; what stays unseen, the independent example, "It is not installed", and the client that would be a dependency.
  - `TestVerificationR3AC1`, `TestVerificationR3AC2`, `TestVerificationR3AC3`, `TestVerificationR3AC4`: in "Before you build a harness", the parts of the statement, the failure that no cheaper proof sees and the cost that is never zero; the three answers for a harness that a source requires, proposes or allows; the five signs, with "decides nothing" and "no approval"; one fault for each kind of failure, the correct product, and the script that is no harness.
  - `TestVerificationR4AC2`, `TestVerificationR4AC3`: in "Keep the coverage", the six cases, the question and its only default; the approved proof that stays, the exception for a source or an answer, the limit of the plan, and the proof that cannot run. Both as whole lines.
  - `TestVerificationR5AC4`: in the spec role, the clause right after the run of every proof, and no question on the cost in the step after the approval.
  - `TestVerificationR2AC1Text`: the paragraph on who the writer is, whole; the three places, the parser and the client that are no harness, the one record; the clause in the step "Design". Both parts of the plan that the procedure cites by title are in the plan of the same round.
  - `TestVerificationR3AC5Text`: "owes no word about harnesses", with the sources that require and propose none.
  - `TestVerificationR4AC1Text`: the bullet on what is dropped, joined or made smaller, whole, with a proof and a harness, "Covered elsewhere" and what the item retires; the sentence of the spec role from point 1, whole, in its paragraph.
  - `TestVerificationR6AC1Text`: in "What a harness is", each as a whole line or block: the opening sentence; what belongs to the assertion, with the question that decides; "Spelled out" and "Worked out"; the table, as point 2 says; the line on additions; the line that makes a new harness a risk. The same comparison then runs on two broken texts, made in memory from the text of the round. With the two headings swapped it reports the table and nothing else. Without the line on the risk it reports that line and nothing else. A comparison that passes one of the two fails the test, and so does a broken text that is equal to the unbroken one.
  - Mutations for the review: turn "Thin outcomes are preferred, and they are no obligation" into an obligation; let the default of `R4.AC2` drop the case; take "or a harness" out of the spec role; swap the headings of the table in the file.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestVerification(R1AC[123]|R2AC[23]|R3AC[1234]|R4AC[23]|R5AC4|(R2AC1|R3AC5|R4AC1|R6AC1)Text)$' ./internal/setup | awk '{print} /^--- PASS: TestVerification(R1AC[123]|R2AC[23]|R3AC[1234]|R4AC[23]|R5AC4|(R2AC1|R3AC5|R4AC1|R6AC1)Text) /{if(!seen[$3]++)n++} END{exit n!=16}'"]
      expect_output: "--- PASS: TestVerificationR6AC1Text ("
      covers: ["R1.AC1", "R1.AC2", "R1.AC3", "R2.AC2", "R2.AC3", "R3.AC1", "R3.AC2", "R3.AC3", "R3.AC4", "R4.AC2", "R4.AC3", "R5.AC4"]

- [x] 2. Have the reviewer challenge the verification, and the implementer stop before a new harness
  - Requirements: `R2.AC1`, `R3.AC5`, `R4.AC1`, `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC5`, `R6.AC1`, `R4.AC11` (of `intent-and-reuse`, point 3), `NFR1`, `NFR3`, `C2`, `C3`, `C4`, `C7`
  - Design: The roles (Reviewer, Implementer), The other documents
  - Continue the bullet "the proofs" of the reviewer role on the same line. Change the implementer role in steps 2, 4 and 7 and in "Maintenance items", with point 1. Add the point on a harness gap at the end of "In the factory" in `assets/factory/skills/maintain-verification-skill/SKILL.md`, and its sentence in the row of `assets/factory/skills/README.md`. The borrowed steps keep their words.
  - `TestVerificationR5AC1`, `TestVerificationR5AC2`, `TestVerificationR5AC5`: in the bullet "the proofs", the three texts that are read, both directions, and the approved proofs that a revision keeps; the cheaper proof with its failures, and what is reported for a harness that a source requires or proposes; the tasks that the phase adds or changes, the first outcome that can be observed, and an earlier one.
  - `TestVerificationR5AC3`: the stop in step 4, whole, with the three things that stop nobody; the sign in the record of step 7; the point of `maintain-verification-skill`, in "In the factory" and nowhere among the borrowed steps.
  - `TestVerificationR2AC1Roles`: the sentence of "Maintenance items" on the writer, whole.
  - `TestVerificationR3AC5Roles`: "owes no word about one, and that is no finding" in the reviewer role.
  - `TestVerificationR4AC1Roles`: both sentences of the implementer role from point 1, whole, each in its place: a proof or a harness, and the record that closes the step.
  - `TestVerificationR6AC1Roles`: the path taken from each of the three roles opens one and the same file. The definition and the five signs stand once in all the Markdown files of the round. The two clauses of `create-verification-skill` that agree are there.
  - Mutations for the review: take "or a harness" out of step 2, then out of "Maintenance items"; take the record out of step 2; drop "or proposes with no answer yet" from the reviewer bullet; copy the five signs into the reviewer role.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestVerification(R5AC[1235]|(R2AC1|R3AC5|R4AC1|R6AC1)(Text|Roles))$' ./internal/setup | awk '{print} /^--- PASS: TestVerification(R5AC[1235]|(R2AC1|R3AC5|R4AC1|R6AC1)(Text|Roles)) /{if(!seen[$3]++)n++} END{exit n!=12}'"]
      expect_output: "--- PASS: TestVerificationR6AC1Roles ("
      covers: ["R2.AC1", "R3.AC5", "R4.AC1", "R5.AC1", "R5.AC2", "R5.AC3", "R5.AC5", "R6.AC1"]

- [x] 3. Lead from the list of risks to what a harness is, and say how a round will judge the rules
  - Requirements: `R6.AC3`, `R6.AC4`, `NFR3`, `C4`, `C8`
  - Design: The paragraph of the plan, The other documents
  - Add the paragraph to "Risks" in `assets/factory/PLAN.md`, right below the ninth entry and an empty line. The nine entries keep their words, and the orchestrator role does not change. Add the row and the sentence to section 12 of `references/lessons.md`.
  - `TestVerificationR6AC4`: the first line of text below the nine entries is the paragraph, whole, and it is no entry of the list. The path in it opens the procedure of the round, which has the part that it names. The stand-in and the fixed answer or barrier are both there. The orchestrator role leads to "Risks", and does not name the procedure.
  - `TestVerificationR6AC3`: the row in section 12, with "none on the rules" as evidence of ours, the three counts, the durations that Walden records, "unknown and not zero", and none of `improves`, `saves` and `faster`. The sentence that `TestIntentR5AC3` holds is still there, and the new one follows it.
  - Mutations for the review: make the paragraph a tenth entry, and `TestIntentR4AC1` fails too; move it above the list; put "zero" for a task without a recorded time.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestVerificationR6AC[34]$' ./internal/setup | awk '{print} /^--- PASS: TestVerificationR6AC[34] /{if(!seen[$3]++)n++} END{exit n!=2}'"]
      expect_output: "--- PASS: TestVerificationR6AC4 ("
      covers: ["R6.AC3", "R6.AC4"]

- [x] 4. Fail the document check when a role or the list of risks loses the way
  - Requirements: `R6.AC2`, `NFR2`, `C1`, `C3`, `C5`
  - Design: The check of the documents
  - Add the block at the end of `tests/lint.sh`, with the three problems and the lines of the design's table. Its check is named "the way to how an item is proven" when it fails, and "the roles and the list of risks lead to how an item is proven" when it passes.
  - Add `tests/verification.test.sh`, which `tests/run.sh` finds by its name, with `copy`, `lint` and `caught` of `tests/lib.sh`. One copy of the tree exists at a time, and the binary is built once. Each case breaks its copy in one way, asserts first that the edit changed the file, and expects the named check to fail with the whole line of that file.
    - The path is gone from the role of the spec writer, of the reviewer and of the implementer: three copies.
    - The paragraph has moved from "Risks" to the end of the plan: one copy. The path is still in the file, and only its place is wrong.
    - The procedure has lost the title "What a harness is": one copy. The procedure is not there: one copy.
    - The unbroken copy passes, and prints the check.
  - Print `criterion holds (verification-design R6.AC2)` once, only when every case held.
  - Mutations for the review: have the check accept the path anywhere in the plan; take one role out of the list of the check. Each fails one case of the test.
  - Verification:
    - command: ["bash", "tests/verification.test.sh"]
      expect_output: "criterion holds (verification-design R6.AC2)"
      covers: ["R6.AC2"]
