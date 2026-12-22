---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-22T23:53:31Z
last_modified: 2026-12-22T23:53:31Z
approved_fingerprint: sha256:0403f0f651f3b16dc01faf8c5539611852cd6a831b5392126f7408e7995fc79d
source_requirements_approved_at: 2026-12-22T20:32:40Z
source_requirements_fingerprint: sha256:2bb8717449dbd22af2b93e0fa73e3ca3c5428d20eb921641b00179a853d30a24
---

# Feature Design

## Architecture

The rules of `R1` to `R4` are one text, a procedure that an agent reads when it plans or changes a proof. Three roles say when to read it, and hold the rules of `R5`, which only one of them needs each. The list of risks leads to the definition of a harness. No Go code of the product, command, event, field, gate or board section changes.

| Part | What changes |
| --- | --- |
| new `assets/factory/skills/verification-design/SKILL.md` | the whole text below: thin outcomes, clients and tools, what a harness is, what to state before building one, the coverage |
| roles of spec, reviewer and implementer | when each reads it; what the reviewer reports, when the implementer stops, what the spec writer says about the cost of the proofs |
| `assets/factory/PLAN.md`, "Risks" | one paragraph right below the list. The nine entries keep their words |
| `assets/factory/skills/README.md`, `SKILL.md`, `README.md` | the procedure is listed, and is not said to come from pstack |
| `references/lessons.md`, section 12 | the rules as not yet judged, with what will judge them |
| `assets/factory/skills/maintain-verification-skill/SKILL.md`, "In the factory" | one point: a gap whose fix is a new harness stops first |
| `tests/lint.sh` | one block that holds the way to the text |

The orchestrator role does not change: it already goes to PLAN.md, "Risks", and the paragraph there leads on. The tester and the monitor plan no proof. `create-verification-skill` stays as it is. It says "Existing harnesses first" and has its proposal read before anything is built, and both agree with the text. The implementer that creates a verify skill reaches the text through its role. `maintain-verification-skill` does not agree by itself: its step 5 says "harness gap, fix it", and `R5.AC3` wants a stop before a new harness. One point in the section that the factory added says so. The borrowed steps keep their words.

### The text

`init` copies it into the round with the other procedures, and `{{FACTORY}}/skills/verification-design/SKILL.md` is a path that any CLI can open. This is the whole text:

````markdown
---
name: verification-design
description: "Plan the tasks and the proofs of an item: thin outcomes that somebody can observe, standard clients and tools that exist, a new harness only for a failure that nothing cheaper shows, and no criterion less proven than before. Apply when you plan tasks, when a proof needs something that does not exist yet, and when you drop, join or shrink a proof."
---

# Plan how an item is proven

A proof costs three times: when it is written, each time it runs, and each time somebody repairs it. Spend that on what a user can lose, and not on the apparatus around it.

You are the **writer** here when you write the specification of an item, and when you implement an item that has none. For such an item a *criterion* is what the item asks for or an approved specification promises. What this text asks you to state then goes on the board: in the proposal when PLAN.md, "Risks", asks for one, and otherwise in the text that ends your step. "Thin outcomes" is for the task plan of a specification.

The examples are of one item: "Users can download a report as CSV, at `GET /reports/<id>.csv`. An unknown report gives 404."

## Thin outcomes

A **thin outcome** is small and complete: it goes from the entry that a user or a caller has, through the real parts of the product, to the effect that they can observe, with as little behaviour as that needs.

- **End each task in a thin outcome with its own proof.** "One report with one column downloads through the real route; all the columns; an unknown report gives 404" does. "Storage query, CSV writer, route, tests" does not: nothing can be downloaded before the third task, and nothing is proven before the fourth. The proof crosses the real path in the cheapest way that does so. A change that fits in one task stays one task.
- **A task that ends in none** names in the plan the reason, what it leaves checkable, and the task that first observes it from outside. Thin outcomes are preferred, and they are no obligation. "A thin outcome would need a route that exists only for that; the old reports still read back; task 3 observes it" is enough. "The layers are clearer" and "preparation" are not. A refactor that keeps the behaviour names the existing proofs that must still pass, and that is enough. In an item with two repositories a task ends at the interface of its own, and the plan names where the two are first observed together.
- **A task that only proves,** such as one that needs a browser or a container, passes when each outcome that it observes had a proof of its own in an earlier task, or when the task that built the outcome names it as the first that observes it. When several outcomes wait for one such task, the first of them is observed before the others are built: one layout, the browser test, the other three layouts, the browser test on them.
- **Cross before you widen.** When parts have not worked together before, the outcome that crosses them comes before the outcomes that widen it: the download of one column before the other columns and the 404. No item starts before one that it needs.

## Clients and tools

A **standard client** is one that the item does not write and that others use for the same interface: a browser, `curl`, the HTTP client or the CSV reader of a standard library, the official client of a database or, for a command line, a shell or a test that starts the built program.

- **Look before you build.** When a proof has to drive or observe the product, consider first the test tools and helpers of the repository, its verify skill when it has one, and the standard clients of the interface. A new part of a proof owes the look and the comparison of PLAN.md, "Reuse before building", whether it is a harness or not: a hand-written client, or a parser of the output, owes them too. That record names these three places, and there is no second record.
- **Observe a changed interface through a standard client,** in at least one proof, when the item adds or changes an interface that such a client can use. A wrong content type passes with the product's own client, which ignores it, and fails with a standard HTTP client. Reading a file back with the code that wrote it is not enough. For an option of a command, one proof starts the built program and reads its output and its exit status. A proof of this kind that exists counts when it covers the change. A change behind the interface owes nothing here, and neither does an interface with no standard client.
- **When no standard client can be had where the proofs run,** name what stays unseen and the independent example that the proof uses instead, such as the exchange in the documentation of the protocol. "It is not installed" is not enough: where the plan allows it, install it first, pinned and inside the folder that the plan names. A client that the repository would have to depend on follows "Reuse before building". When you recommend it, or a source proposes it and the operator has not decided, it is a question, and it is neither adopted nor excluded meanwhile. Otherwise the reason of your comparison is enough, and nobody is asked.

## What a harness is

A **harness** is what is built so that a proof can run, is neither the product nor the assertion, and decides by a rule of its own something that the proof relies on.

What only reads, picks out or compares what the product did in a run or what its files say, or works out what it should have done, belongs to the assertion. For the rest, one question tells: is the thing spelled out in the code of the test, or does what was built work it out while the proof runs?

- *Spelled out:* a reader can point at it before the proof runs. The answer to this request, a value, the moment when a call ends, the order of the steps, the point where the product is held and let go, the number of runs, the result that each run must have. That is no rule, whatever it concerns.
- *Worked out:* a rule finds it for cases that the test does not list, often from what the product has just done. How another system asks, answers or writes its data, which timers are due, whether a failed proof runs again, what the results of several proofs amount to together.

| A harness | None |
| --- | --- |
| a function of a test file that starts the product and imitates its clock and its services | a function that builds, copies, starts or calls the product with tools that exist and hands back what came out |
| a stand-in that keeps what it received and answers from it | a test server that gives the answers that the test lists, also when it records or counts the calls |
| a runner that repeats a failed proof, or adds up the results of several | a barrier that stops the product at a point that the test names, the script of a scenario, a table of cases |

These are examples, and the question decides: the name of its kind, its size and its file do not. Using a harness that exists is none. What is added to one is judged by the same question, as if it stood alone: a new rule of the imitated system is a new harness, and one more answer or one more stop that the test spells out is not.

Every new harness is a new system of verification, one of PLAN.md, "Risks", and so is a new verify skill. State it like any other risk. For an item with no specification it is read before anyone builds it. An item that builds no new harness, and whose sources require and propose none, owes no word about harnesses.

## Before you build a harness

- **State what it is for,** in the phase that first needs it, next to the comparison of "Reuse before building": the criteria that it serves, the failures of the product that it is meant to show, what it leaves unseen, what has to be built and kept up to date, and how long its proofs run. At least one of these failures is one that no cheaper proof sees. "For better coverage" names no failure. A cost that nobody measured is an estimate or unknown, and never zero.
- **Take the cheaper proof when it shows every one of these failures** and no source of the item requires or proposes the harness: the real storage in a temporary folder, and not a stand-in for the whole database. A harness that a source requires stays: name the cheaper proof and the failures, and only the operator leaves the harness out. When a source proposes it and the operator has not decided, leaving it out is a question to the operator, with the cheaper proof as the recommended option. Until the answer, the text neither rests on the harness nor drops it. When the operator allows it, you may leave it out with your reason.
- **Compare the smallest harness that still shows these failures,** as the solution of our own. Five signs say where a smaller one is likely: it is more code than the change that it proves; it imitates more of an outside system than the criteria need; it needs a test suite of its own, its seeded faults not counted; it serves one criterion; its proofs run longer than all the other proofs of the item. Name each sign that applies, with the observation that answers it. A sign decides nothing and is no limit: 400 lines for a change of 40 pass when they alone show a lost write. The absence of signs is no approval.
- **Plan a proof that it reports a broken product as broken:** one seeded fault for each kind of failure, and the same harness on the correct product. A stand-in that answers 404 by itself passes on a product that never does. A script that applies the faults and names the failure that each must cause is no second harness.

## Keep the coverage

- **When you drop, join or make smaller a proof or a harness** that exists, or that stood in a text brought to review, name for each criterion that it covered and that still holds the proof that still fails when that criterion is broken: "the 404 is held by the route test, which fails when the route answers 200". "Covered elsewhere" is not enough. Of what the item retires, name what was retired.
- **Cost alone leaves nothing unproven.** To leave a criterion, a constraint or a case of one without a proof only because of its cost, ask the operator, with the cost and what you recommend. A case is a failure path, an order of events, a platform, a supported agent CLI, a limit on access or on private data. It stays in the plan until the answer. Where the plan takes choices by default, the only default of this question is to keep the case, and the question says so. A criterion that no proof can reach is no saving: the testability review reports it.
- **An approved proof that runs stays as it is** when cost is the only reason to change it, unless a source of the item or an answer of the operator asks for a cheaper one. You can name the cheaper one in your hand-off. When a source asks, that change is the item, through the usual revision, and a limit that the plan sets on such changes still holds. A proof that cannot run or proves the wrong thing goes back to the spec writer, as always.
````

Three points where this text settles what the reading of the requirements left to the design:

- **A parser or a client that is no harness (finding 0.34).** By the definition a hand-written reader of the output belongs to the assertion, so "a new harness" in `R2.AC1` does not reach it. `intent-and-reuse#R3.AC1` does: it asks for the look before any new part, a client and a parser included. "Look before you build" says so, for the same record. The other two holds stay: a changed interface is observed through a client that the item did not write (`R2.AC2`), and the reviewer looks for a proof without need (`R5.AC1`). Example: a proof reads the CSV with 60 lines written for it. They are no harness and owe no statement of `R3`. The record still says why the CSV reader of the standard library does not do.
- **The way from the list (finding 0.35).** `TestIntentR4AC1` compares the nine entries word by word, and stays as it is. The way is a paragraph of its own between the last entry and "A maintenance item is read in the same case". It is no list item, because that test reads every list item of the part as an entry.
- **A source that names a harness.** Required, proposed and allowed keep the three answers of `R3.AC2`, which are those of the table in PLAN.md, "Compare with the source". The text writes them out for a harness, because a cheaper proof is the case in which a writer is most tempted to drop a proposal without a word.

### The paragraph of the plan

After the last entry of "Risks" and an empty line:

> **What counts as a new system of verification:** a new verify skill, and every new harness as `{{FACTORY}}/skills/verification-design/SKILL.md`, "What a harness is", defines it. A stand-in whose answers follow the rules of a service is one. A fixed answer or a barrier in a test is none.

### The roles

**Spec.** In "Design", after the sentence on a new part:

> Plan the proofs as `{{FACTORY}}/skills/verification-design/SKILL.md` says: standard clients and tools that exist first, and a new harness only with what that text asks for.

In "Tasks", before "Write proofs that measure the real effect":

> End each task in a thin outcome with its own proof, or name why not, as `{{FACTORY}}/skills/verification-design/SKILL.md` says.

At the end of the step that runs every proof once:

> In the closing text say how long the proofs of the plan take together, without the wait for a lock, and which of them start the same thing, such as the same service or build. Each time is measured, estimated or unknown, and never zero for want of a measure: a run that stops early on today's code measures nothing. One line is enough when all are short, and no time refuses a plan.

At the end of the paragraph on a phase that is sent back, which holds both a correction and a revision:

> When a correction or a revision drops, joins or makes smaller a proof, read "Keep the coverage" of `{{FACTORY}}/skills/verification-design/SKILL.md` first, and name in the closing text what it asks for.

The step `spec`, after the approval of the tasks, no longer asks "what the proofs cost": `R5.AC4` replaces that question.

**Reviewer.** The bullet "the proofs" of the critical reading goes on, on the same line:

> Read a design, a task plan and the proposal for a maintenance item against `{{FACTORY}}/skills/verification-design/SKILL.md`, in both directions: a harness or a proof that the text adds or changes without need and, in the whole text, a criterion that lost its proof. Report one as not needed only with the cheaper proof and the failures that it shows as well. A harness that a source requires, or proposes with no answer yet, is not reported as not needed: what you report there is a text that does not name the cheaper proof, or does not ask the question that it owes. The approved proofs that a revision keeps are not reported for their cost. An item with no new harness in its text or its sources owes no word about one, and that is no finding. On tasks, each task that the phase adds or changes ends in a thin outcome or gives what that text asks for instead: otherwise say which is the first that can be observed, and propose an earlier one;

The code review does not change. It already breaks each criterion in a clone and tries mutations for both kinds of item, and it reads the text that ends the step, where `R4.AC1` and `R5.AC3` put what it needs.

**Implementer.** In step 2, on tasks:

> Before you drop, join or make smaller a test, or look for a cheaper proof, read "Keep the coverage" of `{{FACTORY}}/skills/verification-design/SKILL.md`.

In step 4, after "a risk of PLAN.md, "Risks", that it does not name.":

> A harness that it does not name is such a risk, and so is an addition that `{{FACTORY}}/skills/verification-design/SKILL.md`, "What a harness is", counts as a new one: stop before you build that part. More lines, one more fixed answer or a barrier stop nobody.

In step 7, on the record:

> When a harness that you built shows one of the five signs of "Before you build a harness" that its comparison did not name, the record says which.

In "Maintenance items", at the end of the first paragraph:

> You are the writer that `{{FACTORY}}/skills/verification-design/SKILL.md` speaks of: read it when a proof has to drive or observe the product or needs something that does not exist yet, and before you drop, join or make smaller one that exists.

### The other documents

- **`skills/maintain-verification-skill/SKILL.md`.** One point at the end of "In the factory":

  > - **A harness gap can be a new harness.** Step 5 fixes a gap. When the fix is a new harness, as `{{FACTORY}}/skills/verification-design/SKILL.md`, "What a harness is", defines it, and no proposal that a reviewer read names it, the implementer ends the step as blocked before it builds that part, as its role says.

  Its row in `skills/README.md` gets the sentence "A harness gap that needs a new harness stops the step first."
- **`skills/README.md`.** The introduction names the one procedure that was written here. The table gets its row, which the document check asks of every folder: ``| `verification-design` | written for this factory on 2026-12-22, not from pstack | Nothing: it is no copy. |``
- **`SKILL.md`, "Borrowed skills"**, the same words in its introduction, and one row in its table. **`README.md`**, "Credits" and "License": what comes from pstack stays under MIT, and this text does not come from there.
- **`references/lessons.md`, section 12.** One row:

  > | Tasks end in outcomes that can be observed, proofs use standard clients and tools that exist, a new harness is weighed before it is built, and a cheaper proof keeps the coverage (`skills/verification-design/SKILL.md`) | not from pstack: a decision of 2026-12-22 | none on the rules, and no recorded case of a harness that was too large. What proofs cost to run is in sections 5 and 9 | the harnesses proposed, left out and made smaller; the time of the proofs of each item, from the durations that Walden records with the evidence and `walden evidence status <feature>` prints, where a task without one and an item with no specification are unknown and not zero; the defects found later in a criterion whose proof had been dropped or made smaller |

  The sentence "One row does not come from pstack: its second column says so." is held by `TestIntentR5AC3`, and stays. After it: "The row on how an item is proven, added later, does not either."

### The check of the documents

A new block at the end of `tests/lint.sh`, in Python 3.9 inside Bash 3.2 like its neighbours. It fails as `the way to how an item is proven`, with one line for each problem:

| Problem | Line |
| --- | --- |
| the role of the spec writer, the reviewer or the implementer does not name the path of the text | `<file>: no way to how an item is proven` |
| the part "Risks" of the plan does not name the path with "What a harness is". The path elsewhere in the plan does not count | `<file>: no way from the list of risks to what a harness is` |
| the text is missing, or has no part of that title | `<file>: no part "What a harness is"` |

### Shared files and merge order

`engineering-principles` at e2e1fa2 and `intent-and-reuse` at 7135d0b, which holds `skill-discovery`, are merged into this branch. When one of them moves, it is merged again.

| Other item | Shared files | Order |
| --- | --- | --- |
| `review-convergence` | the spec, reviewer and implementer roles, `PLAN.md`, `skills/README.md`, `references/lessons.md`, `tests/lint.sh` | this one first, as its requirements say. It finds the reviewer role at 67 lines of 68 and the implementer at 52 of 53, as they are today. The sentence of section 12 above holds for its row too |
| `launch-safety` | `PLAN.md`, `SKILL.md`, `README.md` | either order: other sections. It has no code yet, so this comes from the design of `intent-and-reuse` |
| `herdr-observers` | `SKILL.md`, `README.md`, `tests/lint.sh`, as its design lists them | either order: other sections |
| `factory-health`, `active-supervision` | none known: they have no design yet | after `review-convergence` |

`CHANGELOG.md` is written once for the whole delivery.

## Options Considered

1. **Chosen: a procedure in `assets/factory/skills/`, read at the moment of use.** It has 10,950 bytes. The spec writer reads it for each item, the reviewer at round 0, the implementer only when a proof needs something new or goes away, and the orchestrator only to decide on a maintenance item. What each holds from its start grows by 864 bytes (spec), 947 (reviewer), 807 (implementer) and 289 (the plan, for everybody), and by no line in a role. A missing file is already caught by the check of the skills named by path. Its cost: a skill ranks below the role and the plan, and that folder was only for texts of somebody else, so four sentences have to say which text is ours.
2. **A part of the plan,** next to "Reuse before building", as `intent-and-reuse` did. No pointer to follow, and the rank of the plan. But every agent reads the plan before its first item. It would grow by about a quarter, also for the tester, the orchestrator and an implementer whose proofs need nothing new, against `NFR3`. For the rules of `intent-and-reuse` the balance was the other one: four roles need them for every item.
3. **The rules in each role.** Three copies of a definition that took five readings to settle, against `R6.AC1`.
4. **A change of `walden-testability`.** It asks the closest questions, one criterion at a time. It is not part of this repository (`C6`), and an implementer without a specification does not run it.
5. **A command that measures harnesses or adds up the time of the proofs.** Nobody has a limit to give it, and Walden already prints the recorded durations. The requirements leave it out.

What would decide between 1 and 2: a round in which an agent plans proofs without having opened the text, although its role sends it there.

## Simplicity And Elegance Review

- No harness is built (`C5`). The broken copies use `copy`, `lint` and `caught` of `tests/lib.sh`, and the tests of the texts use the helpers of `review_policy_test.go`, `choices_test.go` and `intent_test.go`. By the definition above the script with the broken copies is none: its faults and the line that each must cause are spelled out.
- The comparison, the record of what exists, the statement of a risk, the proposal of a maintenance item and the stop as blocked all exist. The text points at them and adds none.
- The definition, the signs and the examples stand once. A role says when to read, and what its own agent does.
- Removed: the question of the spec role on the cost after the approval.
- Considered and left out: a form for the statement on a harness, a principle for the list by role next to `principle-sequence-verifiable-units`, and a pointer in `create-verification-skill`.

A throwaway prototype in a clone supports the shape: all the texts above, the block of `tests/lint.sh` and the broken copies.

- `tests/lint.sh` passed with 67 checks, one more than before. The seven copies behaved as planned: the unbroken one passed, and the other six failed on the new check with the line of their file.
- With no change to a test, `internal/setup` passed whole, `TestIntentR4AC1` and `TestIntentR5AC3` included, and so did `tests/intent.test.sh`, `tests/principles.test.sh`, `tests/lint.test.sh` and the tests on skills, plans and roles of `internal/cli`, `internal/agents`, `internal/checks` and `internal/closing`.
- `walden evidence status` was run on a finished feature. It printed a recorded duration for its tasks.
- After the first reading of this design, its corrections went into the same clone: the sentences of the three roles, the point in `maintain-verification-skill` and its row. `tests/lint.sh`, the seven copies and the tests of `internal/setup` on roles, skills, plans and texts passed again. The other suites were not run again.
- The whole lines that the row `R6.AC1` names, and the two sentences on the writer in `R2.AC1`, were looked for in the clone. All are there. With one of five clauses taken out at a time, the same search failed each time.
- Not in the prototype: the Go tests of this feature, which belong to the implementation.

## Failure Modes And Tradeoffs

- **An agent does not open the text, or opens it and proves less.** Nothing fails. The evidence here shows that the text is there, reachable and consistent, and not that a live model follows it. The reviewer reads the same text at round 0 and looks for both errors.
- **The rules are used as a reason to prove less.** "Keep the coverage" gives cost no such power: the case stays until the operator answers, and that is the only default.
- **A large oracle or parser is no harness.** It owes no statement of `R3`. The look at what exists and the reviewer's question on proofs without need still reach a parser. An oracle has only the second. The requirements accept this.
- **The definition is read wrongly at its thinnest line,** between a lookup among listed pairs and a computed answer. A wrong "harness" costs a statement or a stop. A wrong "none" is seen by the reviewer. Neither is silent.
- **An implementer stops for a harness that turns out to be small.** It costs a round. More lines, a fixed answer and a barrier do not stop it, and the role says so next to the rule.
- **The time of the proofs is an estimate.** It is given before the code exists. It is no threshold, and the durations that Walden records later show how far off it was.
- **A pointer that is there and says nothing.** The document check sees the path and not the sentence around it. The tests of the texts hold the sentence at each step.
- **An existing round, or a product that took a role without the text.** A round keeps its files. A product that merges the new role needs no copy of the text: its next round has it, because `init` takes from the skill each file that the product lacks. It is the same for every procedure that a role names.
- **Nobody has shown that a reviewer reports the three synthetic texts (G2, `R5.AC1`).** A script that recognises them was rejected: it would judge the script and not the reviewer. The test holds the words of the role, and the code review reads the three texts against it.
- **A contradiction in `create-verification-skill` that nobody foresaw passes the tests (G3, `R6.AC1`).** A list of forbidden sentences was rejected: there is no known wrong sentence to look for. The test holds the two clauses that agree, and the code review reads the rest.
- **The words of the text go stale when `intent-and-reuse` changes.** It cites two parts of the plan by title. The test that reads the text looks both titles up in the plan of the same round.

## Verification Plan

| What | Where it is observed |
| --- | --- |
| The text, the roles and the paragraph of the plan | new `internal/setup/verification_test.go`: a round made with the real `Run`. Each clause is a literal of the test, looked for where its reader finds it: a part of the text, a step or a bullet of a role, the line below the list. A missing file, part, step or line fails. A rule with a limit is compared as a whole line, so that a sentence next to it cannot say the opposite. So is each clause of the definition of a harness, so that a rewrite cannot lose one |
| The way there | the same test takes the path from each role and from the plan of the round, and opens the file that it names |
| Failures of the document check | new `tests/verification.test.sh`: seven copies of the tree, one unbroken, with the line that names the file |
| What stays | the tests of `intent-and-reuse`, `engineering-principles` and `skill-discovery`, and the rest of `internal/setup`, unchanged |
| Sense of the texts | the reading of the code review, against the acceptance checks |

The Go tests take seconds. The seven copies took 16 seconds in the prototype, next to other tests. Nothing needs a network, a model or a personal folder. No walk on a board is added: the steps that the rules use, `preparation`, the stop as blocked and the text that ends a step, are commands that exist and that the walk of `intent-and-reuse` already drives. The whole suite is no proof of a task: it runs at integration.

### Testability Matrix

Review of the drafted design. Go 1.22, Bash 3.2, Python 3.9. Footprint: the files of the table in Architecture, `tests/lib.sh`, and the helpers of `internal/setup/review_policy_test.go`, `choices_test.go` and `intent_test.go`. "Round" is a folder that the test made with the real `Run`; "the text" is the procedure in it.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | the text and the spec role of a round | "End each task in a thin outcome", with the plan that passes and the one that fails; the clause of the step "Tasks" | stated by the criterion | example | inner loop | G1 |
| `R1.AC2` | the text of a round | the three things to name, the two reasons that do not pass, the refactor, two repositories; the task that only proves, with the first outcome before the others | stated by the criterion | example | inner loop | none |
| `R1.AC3` | the text of a round | "Cross before you widen", and that no item starts before one that it needs | stated by the criterion | example | inner loop | none |
| `R2.AC1` | the text, the spec role and the implementer role | the three places; the look also for a parser or a client that is no harness; one record; the clause of the step "Design"; the paragraph of the text that says who the writer is, whole, with "when you implement an item that has none"; the sentence of "Maintenance items" in the implementer role, whole | the criterion, and finding 0.34 | example | inner loop | none |
| `R2.AC2` | the text of a round | at least one proof, the two examples, the command, what owes nothing | stated by the criterion | example | inner loop | none |
| `R2.AC3` | the text of a round | what stays unseen, the independent example, "It is not installed", the client that would be a dependency | stated by the criterion | example | inner loop | none |
| `R3.AC1` | the text of a round | the parts of the statement, one failure that nothing cheaper sees, the cost that is never zero | stated by the criterion | example | inner loop | none |
| `R3.AC2` | the text of a round | the cheaper proof, and the three answers for required, proposed and allowed | stated by the criterion | example | inner loop | none |
| `R3.AC3` | the text of a round | the smallest harness, the five signs, "decides nothing", "no approval" | the list of the criterion | example | inner loop | none |
| `R3.AC4` | the text of a round | one fault for each kind of failure, the correct product, the script that is no harness | stated by the criterion | example | inner loop | none |
| `R3.AC5` | the text and the reviewer role | "owes no word" in both, "no finding" in the role | stated by the criterion | example | inner loop | none |
| `R4.AC1` | the text, the implementer role and the spec role | the proof named for each criterion that still holds, "Covered elsewhere", what the item retires; the way to "Keep the coverage" at each place where a proof is dropped: step 2 and "before you drop, join or make smaller one that exists" in "Maintenance items" for the implementer, the paragraph on a phase that is sent back for the spec writer | stated by the criterion | example | inner loop | none |
| `R4.AC2` | the text of a round | the six cases, the question, its only default | the list of the check | example | inner loop | none |
| `R4.AC3` | the text of a round | the proof that stays, the exception for a source or an answer, the proof that cannot run | stated by the criterion | example | inner loop | none |
| `R5.AC1` | the reviewer role | the three texts that it reads, both directions, the approved proofs that a revision keeps | stated by the criterion | example | inner loop | G2 |
| `R5.AC2` | the reviewer role | the cheaper proof with its failures; for a harness that a source names, that a missing comparison or question is what is reported, and nothing else | stated by the criterion | example | inner loop | none |
| `R5.AC3` | the implementer role; `maintain-verification-skill` of the round | the stop in step 4 with what stops nobody; the sign in the record of step 7; the point on a harness gap, in "In the factory" | stated by the criterion | example | inner loop | none |
| `R5.AC4` | the spec role | the clause after the run of every proof; the old question is gone from the last step | stated by the criterion | example | inner loop | none |
| `R5.AC5` | the reviewer role | the clause on the tasks that the phase adds or changes, with the first that can be observed and the proposal of an earlier one | stated by the criterion | example | inner loop | none |
| `R6.AC1` | the three roles of a round; every document of the round | the path of each role opens the same file; the definition and the five signs stand in one file. In "What a harness is", each as a whole line: the opening sentence; what belongs to the assertion, with the question that decides; "Spelled out" and "Worked out"; the three rows of examples, on both sides; the line on additions. Two clauses of `create-verification-skill` | the file that the test names, and a count of one | example | inner loop | G3 |
| `R6.AC2` | six broken copies of the tree and an unbroken one | the output and the exit status of the document check | file and line chosen by the test | example | checkpoint | none |
| `R6.AC3` | section 12 of the lessons | the row: the three counts, unknown and not zero, no evidence of ours, no claim of a gain | stated by the criterion | example | inner loop | none |
| `R6.AC4` | the plan and the orchestrator role of a round | the first line below the nine entries, the path and the part that it names, both answers; the orchestrator role leads to "Risks" and does not name the text | the criterion, and finding 0.35 | example | inner loop | none |

- **G1, observability, `R1.AC1`:** a clause that stands somewhere in the text does not show that the writer meets it while planning tasks. Change, in Verification Plan: a clause is looked for in the step where its reader needs it, and the path of that step is opened. Accepted. It holds for each row that names a role.
- **G2, oracle, `R5.AC1`:** the check wants a reviewer to report three synthetic texts. Whether it does is the act of a model, and `NFR2` leaves that out. Change considered, in Verification Plan: a script that recognises the three texts. Rejected: it would judge the script. The code review reads the three texts against the role by hand.
- **G3, oracle, `R6.AC1`:** "says nothing that goes against it" is a judgment on `create-verification-skill`. Change considered, in "The check of the documents": a list of forbidden sentences. Rejected: there is no known wrong sentence to look for. The test holds the two clauses that agree, and the code review reads the rest.

Whether a clause makes sense next to the text around it is a judgment too. No proof covers it: the code review reads it.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | The text ("Thin outcomes"), the step "Tasks" of the spec role; `verification_test.go` |
| `R2` | The text ("Clients and tools"), the step "Design" of the spec role; `verification_test.go` |
| `R3` | The text ("What a harness is", "Before you build a harness"), the reviewer role; `verification_test.go` |
| `R4` | The text ("Keep the coverage"), step 2 and "Maintenance items" of the implementer role, the corrections of the spec role; `verification_test.go` |
| `R5` | The roles, the point in `maintain-verification-skill`; `verification_test.go` |
| `R6` | The text, The paragraph of the plan, The other documents, The check of the documents; `verification_test.go`, `verification.test.sh` |
| `NFR1` | "owes no word about harnesses" in the text and the reviewer role; no new step; one line on the cost when the proofs are short |
| `NFR2` | Verification Plan: synthetic texts and copies of the tree, no model and no network |
| `NFR3` | The growth of each role under Options Considered; the limits of `tests/lint.sh` |
| `C1`, `C2`, `C3` | Standard tools of the tests only; a path that any CLI opens; no role gains a line |
| `C4` | Shared files and merge order; the text points at "Reuse before building" and "Risks", and copies neither |
| `C5` | Simplicity And Elegance Review: existing helpers, no new harness |
| `C6`, `C7` | Option 4; "a limit that the plan sets on such changes still holds" in the text |
| `C8` | The examples of the text and of the tests are synthetic |
