---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-22T20:32:40Z
last_modified: 2026-12-22T20:32:40Z
approved_fingerprint: sha256:2bb8717449dbd22af2b93e0fa73e3ca3c5428d20eb921641b00179a853d30a24
---

# Requirements Document

## Introduction

<!-- assumed: phase approvals are given by the operator's assistant after an independent round 0 of each phase, requirements included (decision of the operator, 2026-12-22) -->

A proof costs three times: when it is written, each time it runs, and each time somebody has to repair it. A specification can ask for a large apparatus to prove a small change, and nobody is asked whether a smaller one would see the same failure. It can also plan its tasks part by part, so that nothing works from end to end until the last one. This feature makes the agents plan thin results that somebody can observe, use standard clients and existing tools to observe them, and weigh each new harness and what the proofs of an item cost together. It does so without leaving a criterion less proven than before.

What the base has today:

- The spec role asks that a proof cannot pass vacuously, that its expected values come from outside the code under test, and that it names where an effect is observed. It asks what the proofs cost only when the tasks are approved, which is too late to change them, and never whether a harness is worth building.
- The `walden-testability` review takes the cheapest sufficient kind of proof for each criterion, one at a time. It does not look at what the proofs need in common, or at the order of the tasks.
- `create-verification-skill` says "Existing harnesses first". That holds only for whoever creates a verify skill.
- No role and no part of the plan says that a task should end in a result that can be observed through the real path.
- `references/lessons.md` has numbers on what proofs cost to run. For one item, verifying other features again took 31 minutes against 16 of implementation. Five features each ran the whole suite twice in their own proofs, and the final verify took about two hours. It also has problems with harnesses, such as these: three items wrote the same option of one harness in parallel, and an isolation test of a harness could not fail.

The lessons have no recorded case of a harness that was too large for its item. That concern comes from the plan of the round, and is an open question below.

This is a new feature and not a revision. No approved specification of the base owns the shape of a task plan, the choice of a client for a proof, or the weight of a harness. The feature `intent-and-reuse` already counts a harness as a new part: its `R3` asks for the look at what exists and for the comparison with a solution of our own, and its `C6` leaves the weighing of a harness to this feature. That comparison is used here and is not asked for a second time. Its list of risks has the entry "a new system of verification", and this text says which harnesses that entry means.

In this document:

- a *harness* is what is built so that a proof can run, is neither the product nor the assertion, and decides by a rule of its own something that the proof relies on. A function that only reads, picks out or compares what the product did in a run or what its files say, or works out what it should have done, belongs to the assertion. For the rest, one question tells: is that thing spelled out in the code of the test, or does what was built work it out while the proof runs? *Spelled out* means that a reader can point at it before the proof runs: the answer to this request, a value, the moment when a call ends, the order of the steps, the point where the product is held and let go, the number of runs, the result that each run must have. That is no rule, whatever it concerns. *Worked out* means that a rule finds it for cases that the test does not list, often from what the product has just done: how another system asks, answers or writes its data, which timers are due, whether a failed proof runs again, what the results of several proofs amount to together. The name of its kind, its size and the file that it stands in do not tell. So a function of a test file that starts the product and imitates its clock and its services is a harness, and so is a stand-in that keeps what it received and answers from it. None of these is one: a function that builds, copies, starts or calls the product with tools that exist and hands back what came out; a test server that gives the answers that the test lists, also when it records or counts the calls; a barrier that stops the product at a point that the test names; the script of a scenario; a table of cases. They are examples, and the question decides. The use of a harness that exists is none either. What is added to an existing harness is judged by the same question, as if it stood alone: a new rule of the imitated system is a new harness, and one more answer or one more stop that the test spells out is not;
- every new harness in this sense is the risk "a new system of verification" of `intent-and-reuse#R4.AC1`, and so is a new verify skill. A specified item states it in its hand-off, like any other risk. An item that has no specification is read before anyone builds the harness, as `intent-and-reuse#R4.AC11` says;
- a *thin outcome* is a small result that is complete: it goes from the entry that a user or a caller has to the effect that they can observe, through the real parts of the product, with as little behaviour as that needs;
- a *standard client* is one that the item does not write and that others use for the same interface: a browser, `curl`, the HTTP client or the CSV reader of a standard library, the official client of a database, or, for a command line, a shell or a test that starts the built program;
- the *writer* is the spec writer. In `R2`, `R3` and `R4` it is also the implementer of an item that has no specification. For such an item a *criterion* is what the item asks for or an approved specification promises, and what the writer has to state stands on the board: in the proposal of `intent-and-reuse#R4.AC11` when there is one, and otherwise in the text that ends the step.

The checks below use one synthetic item: "Users can download a report as CSV, at `GET /reports/<id>.csv`. An unknown report gives 404."

<!-- assumed: the weighing of a harness is written in the phase that first needs it, as a rule the design, or in the proposal of an item that has no specification, and the other records in the texts that end a step. No new command, event field, gate, score or board section for this iteration. This is a choice and not a rule against adding one later. -->
<!-- assumed: the signs of R3.AC3 have no numeric limit, because no round has measured one (source for treating signs as no waiver: the reference material of the round) -->
<!-- assumed: which harnesses are "a new system of verification" is said here, because the list of intent-and-reuse gives "a new test harness" as its example and leaves the weighing to this feature (source: intent-and-reuse, R4.AC11 and C6). The question that decides what a harness is, and the sentence that says what belongs to the assertion, are the writer's own. That a verify skill is one agrees with the design of that feature. -->
<!-- assumed: R3.AC4, the seeded fault, is the writer's own addition (evidence: references/lessons.md, an isolation test of a harness that could not fail, and stand-in agents that hid a defect which real agents showed) -->
<!-- assumed: R5.AC4, the cost of the proofs stated before the tasks are read, moves forward a question that the spec role asks after their approval. The moment is the writer's own choice (source for the aim: plan of the round, "catch disproportionate verification work") -->
<!-- assumed: R6.AC2, the check of the documents, and R6.AC3, the entry among the practices not yet judged, are the writer's own additions, made as intent-and-reuse R5.AC2 and R5.AC3 make them for its rules -->
<!-- assumed: where the rules are written, and whether they are a procedure of their own, is left to the design -->

### Impact On Existing Contracts

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Preserve | `intent-and-reuse#R4.AC1`, `intent-and-reuse#R4.AC11` | The list of risks and the steps of a reading stay. This text adds no risk: it says which harnesses the entry "a new system of verification" means. |
| Preserve | `slim-review#C1` | Independent round 0, severity and evidence rules, mutations in disposable copies and independent integration testing stay. The reviewer gets questions about harnesses, not a new verdict. |
| Preserve | `slim-review#R1` | The depth of a review stays. A cheaper proof is no reason to skip a check. |
| Preserve | `slim-review#C2` | Both CLIs, the length limits of the roles, and the formats of the board and the commands stay. |
| Preserve | `factory-commands#R4`, `factory-commands#R6`, `board-views#R3` | What this feature asks to record travels in the design and in texts that these commands already carry. |
| Preserve | `factory-setup#R2`, `factory-setup#R3`, `factory-setup#R6` | New rounds get the changed templates. An existing round keeps its files, and a product takes the change through its usual merge. |

## Requirements

### R1 Plan thin outcomes that can be observed

**User Story:** As the operator, I want each task to end in something that works and can be seen, so that a wrong design shows after the first task and not after the last.

#### Acceptance Criteria

1. `R1.AC1` WHEN the spec writer plans the tasks of an item, the system SHALL direct the writer to end each task in a thin outcome with its own proof.
   - Acceptance check: the plan "storage query, CSV writer, route, tests" fails, because nothing can be downloaded before the third task and nothing is proven before the fourth. The plan "one report with one column downloads through the real route; all the columns; an unknown report gives 404" passes. The proof of a thin outcome crosses the real path in the cheapest way that does so: it need not start the whole environment each time. A change that fits in one task stays one task: nobody is asked to split it.
2. `R1.AC2` IF a task does not end in a thin outcome, THEN the system SHALL direct the writer to name in the plan the reason, what the task leaves checkable, and the task that first observes it from outside.
   - Acceptance check: thin outcomes are preferred and are no obligation. A change of the storage layout that lands before the download says "a thin outcome would need a route that exists only for that; the old reports still read back", names the later task, and passes. "The layers are clearer" names nothing that a thin outcome would cost, and does not pass. A refactor that keeps the behaviour names the existing proofs that must still pass, and that is enough. "Preparation" with none of this does not pass. A task that only proves, such as a last one that needs a browser or a container, passes when each outcome that it observes had a proof of its own in an earlier task, or when the task that built the outcome names it as the first that observes it. A layout that only a browser shows is such an outcome. When several outcomes wait for one such task, the first of them is observed before the others are built: "four layouts, one task each, then one browser test" does not pass, and "one layout, the browser test, the other three layouts, the browser test on them" does. In an item with two repositories, a task ends at the interface of its own repository, and the plan names where the two are first observed together.
3. `R1.AC3` WHEN an item joins parts that have not worked together before, the system SHALL direct the writer to plan the outcome that crosses them before the outcomes that widen it.
   - Acceptance check: when the storage has never been read by the web server, the download of one column comes before the other columns and before the 404. The dependencies between items stay: this order starts no item before one that it needs.

### R2 Observe with standard clients and existing tools

**User Story:** As a maintainer, I want proofs to look at the product with tools that others already maintain, so that I keep less code and a proof does not share the mistake of the product.

#### Acceptance Criteria

1. `R2.AC1` WHEN a proof has to drive or observe the product, the system SHALL direct the writer to consider the tools that exist before a new harness.
   - Acceptance check: the tools are the test tools and helpers of the repository, its verify skill when it has one, and the standard clients of the interface. For the download, the test server and the HTTP client of the standard library are enough, and a client written for the item is not proposed. For a new harness, the record of `intent-and-reuse#R3.AC1` names these places, with no second record.
2. `R2.AC2` WHEN an item adds or changes an interface that a standard client can use, the system SHALL direct the writer to have at least one proof observe it through such a client.
   - Acceptance check: the product labels the file with a wrong content type, and its own client ignores the label: a proof through that client passes, and one that reads the header with a standard HTTP client fails, as it should. For the file itself, a CSV reader that the item did not write reads a value with a comma and a quote. Reading it back with the code that wrote it is not enough. For a new option of a command, one proof starts the built program and reads its output and its exit status; the other cases can call the command inside the test process. A proof of this kind that exists already counts when it covers the change. A change behind the interface, which leaves what a caller sends and receives as it was, owes nothing here, and neither does an interface with no standard client.
3. `R2.AC3` IF no standard client can be had where the proofs run, THEN the system SHALL direct the writer to name what stays unseen and the independent example that the proof uses instead.
   - Acceptance check: a client that is missing is first installed where the plan of the round allows it, with its version pinned and inside the folder that the plan names; the machine stays as it was. When that is not possible, "the official client cannot be installed here, because the round has no network; the proof compares with the exchange in the documentation of the protocol; a real client is not tried" passes. "It is not installed" alone does not pass, and neither does a proof that is silent about it. A client that the repository would have to depend on follows `intent-and-reuse`. When the writer recommends it, or a source proposes it and the operator has not decided, it is the question of its `R3.AC4`, and it is neither adopted nor excluded meanwhile. When no source proposes it and the writer does not recommend it, the reason of its `R3.AC3` is enough, such as the rules file that allows only the standard library, and nobody is asked.

### R3 Weigh a harness before building it

**User Story:** As the operator, I want a new harness to earn its place, so that the round spends its time on the product and not on the apparatus around it.

#### Acceptance Criteria

1. `R3.AC1` WHEN an item needs a new harness, the system SHALL direct the writer to state which failures the harness is meant to show, and what it costs.
   - Acceptance check: the statement names the criteria that the harness serves, the failures of the product that it is meant to show, at least one of which no cheaper proof sees, what the harness itself leaves unseen, what has to be built, what has to be kept up to date, and how long its proofs run. "For better coverage" names no failure and does not pass. A cost that nobody measured is written as an estimate or as unknown, never as zero. For a harness that a source requires or proposes, a cheaper proof may show all of these failures: the statement still names them, so that `R3.AC3` and `R3.AC4` have something to hold to, and it names that proof. The statement stands with the comparison of `intent-and-reuse#R3.AC2`, not in a separate report. This holds in the phase that first needs the harness: one that appears only when the tasks are planned is stated there.
2. `R3.AC2` IF a cheaper proof shows every failure that the harness was meant to show, and no source of the item requires or proposes the harness itself, THEN the system SHALL direct the writer to choose the cheaper proof.
   - Acceptance check: for the 404 and the columns of the download, a stand-in for the whole database that answers any query is left out when the real storage, in a temporary folder, shows the same failures. When only a stand-in can produce a connection that breaks in the middle of a download, and a criterion asks for that case, the stand-in stays, no larger than that case needs. When the issue says "prove it against a stand-in of our database", the stand-in stays too: the writer says which cheaper proof shows the same failures, and only the operator leaves the stand-in out. When the issue only says "we could prove it against a small stand-in", leaving it out is a question to the operator, with the cheaper proof as the recommended option, and until the answer the text neither rests on the stand-in nor drops it. An answer that allows the stand-in lets the writer leave it out with the reason. All this is the table of `intent-and-reuse`.
3. `R3.AC3` WHEN the writer compares the solutions for a new harness, the system SHALL direct the writer to take as the own solution the smallest harness that still shows the failures of `R3.AC1`.
   - Acceptance check: this is the comparison of `intent-and-reuse#R3.AC2`, which every new harness owes, and not a second one. Five signs say where a smaller harness is likely: it is more code than the change that it proves; it imitates more of an outside system than the criteria need; it needs a test suite of its own, the seeded faults of `R3.AC4` not counted; it serves one criterion; its proofs run longer than all the other proofs of the item. They stand in one place, which the writer, the reviewer and the implementer reach. The comparison names each sign that applies and the observation that answers it. A sign decides nothing: a harness of 400 lines for a change of 40 lines passes when it alone shows a lost write. No sign is a limit that a harness must stay under, and the absence of signs is no approval.
4. `R3.AC4` WHEN a new harness is to be built, the system SHALL direct the writer to plan a proof that the harness reports a broken product as broken.
   - Acceptance check: the plan names one seeded fault for each kind of failure of `R3.AC1`, and the same harness on the correct product. A stand-in that looks the report up and answers 404 by itself passes on a product that never answers 404: the seeded fault shows it. One fault for each kind is enough. A script that applies the faults and names the failure that each must cause is no second harness, because both are spelled out. For an item with no specification, the proposal on the board names the fault.
5. `R3.AC5` WHILE an item builds no new harness and no source of it requires or proposes one, the system SHALL ask for no statement about harnesses.
   - Acceptance check: an item whose proofs use the test tools of the repository, and whose sources name no new harness, goes through its phases with nothing written about harnesses, and the reviewer does not report that as a finding. When the issue proposes a stand-in and the text leaves it out without a word, the reviewer reports the missing question, as `R5.AC2` says.

### R4 Keep the coverage

**User Story:** As the operator, I want cheaper proofs and not fewer promises kept, so that a saving in the round is not paid for by a user.

#### Acceptance Criteria

1. `R4.AC1` WHEN a proof or a harness that exists, or that stood in a text brought to review, is dropped, joined with another or made smaller, the system SHALL direct the agent that does it to name, for each criterion that it covered and that still holds, the proof that still fails when that criterion is broken.
   - Acceptance check: "the end-to-end proof is gone; the 404 is held by the route test, which fails when the route answers 200" passes. "Covered elsewhere" does not. At the code review the reviewer breaks the criterion in a clone, as it does today, and sees that proof fail. A change of a draft that nobody has read owes no such sentence. A maintenance item asks for faster route tests: the implementer names the same in the text that ends its step, for what the item or an approved specification promises. An implementer of a specified item that removes or joins a test does the same, and `R4.AC3` still says which proofs it may not change. A test of something that the item retires covers nothing that still holds: the text names what was retired, and no proof is owed.
2. `R4.AC2` IF cost is the only reason to leave a criterion, a constraint or a case that one of them names without a proof, THEN the system SHALL direct the writer to ask the operator.
   - Acceptance check: a case is a failure path, an order of events, a platform, a supported agent CLI, a limit on access or on private data. "The proof on the second platform is slow, so it is left out" is a question with its cost and a recommendation, and until the answer the case stays in the plan. Where the plan of a round takes choices by default, the only default of this question is to keep the case, also when the writer recommends to leave it out, and the question says so. A criterion that no proof can reach is reported as such by the testability review, as today: it is not a saving.
3. `R4.AC3` WHILE no source of the item and no answer of the operator asks for a cheaper proof, the system SHALL direct every agent to leave an approved proof that runs as it is when cost is the only reason to change it.
   - Acceptance check: an implementer finds a cheaper way to prove an approved task. It completes the task with the approved proof, and can name the cheaper one in its hand-off. The approved proofs of earlier features stay in the same way. When the source of an item says "the final verification takes two hours, make its proofs cheaper and lose no case", the change is the item itself: it goes through the usual revision, and `R4.AC1` names what still fails. A limit that the plan of a round sets on such changes still holds. A proof that cannot run or that proves the wrong thing takes the path that already exists, back to the spec writer and a new reading.

### R5 Challenge the verification at the reading and during the work

**User Story:** As the operator, I want somebody other than the writer to question a harness or a costly proof, before it is built and when it grows, so that the cost is seen while it can still be avoided.

#### Acceptance Criteria

1. `R5.AC1` WHEN the reviewer reads a design, a task plan or the proposal of an item that has no specification, the system SHALL direct the reviewer to look both for a harness or a proof that the text adds or changes without need and for a criterion that lost its proof.
   - Acceptance check: of three synthetic texts, one has a stand-in for a whole database that shows nothing more than the real storage in a temporary folder. One has three tasks that each start the whole environment for eight minutes, where the route test shows the same failures for two of them. One dropped the proof of the 404 to be thin. Following its role, the reviewer reports all three. The approved proofs that a revision keeps are not reported for their cost, because `R4.AC3` leaves them as they are. A criterion that lost its proof is looked for in the whole text. This is part of the round 0 that the text gets already, on the design, on the tasks or on the proposal of `intent-and-reuse#R4.AC11`, and no reading of its own.
2. `R5.AC2` WHEN the reviewer reports a harness or a proof as not needed, the system SHALL direct the reviewer to name the cheaper proof and the failures that it shows as well.
   - Acceptance check: "too much test code" is not a finding. "The real storage in a temporary folder shows the wrong column and the missing report, which are all the failures that the design names for the stand-in" is one. The usual rules decide its severity: without the run or the quoted sentence that shows it, it is a minor at most. A harness that a source of the item requires, or proposes with no answer yet, is not reported as not needed. What the reviewer reports there is a text that does not name the cheaper proof, or does not ask the question, as `R3.AC2` says.
3. `R5.AC3` IF an implementation needs a harness that the approved specification does not name, or a larger one, THEN the system SHALL direct the implementer to stop before building that part and to report it.
   - Acceptance check: larger means an addition that the definition counts as a new harness, and nothing else. The approved harness answers one query, and the work now needs transactions: the step ends as blocked, with what was found, and the spec writer weighs it. A harness planned at 30 lines that ends at 45, for a change of 40, stops nobody. A sign of `R3.AC3` that the comparison did not name, and that shows only when the part is built, stands in the text that ends the step, and the code review reads it. What the definition counts as none stops nobody either: a fix that needs a barrier between two steps of the product, to provoke both orders of two events, builds it and goes on. An implementer of an item with no specification reports a new harness the same way, and its proposal is read first.
4. `R5.AC4` WHEN the spec writer brings a task plan to review, the system SHALL direct the writer to state what its proofs cost to run together.
   - Acceptance check: the statement stands in the text that ends the step. It says how long the proofs of the plan run together, without the wait for a lock, and which of them start the same thing, such as the same service or the same build. "24 minutes, estimated; three tasks each start the whole environment, 8 minutes each" gives the reviewer what `R5.AC1` needs. Each time is measured, estimated or unknown, and never zero for want of a measure. The run of a proof that stops early on the code of today is no measure of its full time. One line is enough when all of them are short. The time is no threshold and refuses nothing. The spec role asks what the proofs cost today only after the approval: this replaces that question and does not repeat it.
5. `R5.AC5` WHEN the reviewer makes a round 0 on tasks, the system SHALL direct the reviewer to check that each task that the phase adds or changes ends as `R1` asks.
   - Acceptance check: for the plan "storage query, CSV writer, route, tests" the reviewer reports that nothing can be observed before the third task, and names a first task that could be. A refactor that names the existing proofs which must still pass gets no finding, and neither does a task that gives everything that `R1.AC2` asks. Four layouts that all wait for one last browser test get a finding. A revision keeps four completed tasks that go by layers and adds one: only the added one is checked.

### R6 Keep the rules in reach, and judge them later

**User Story:** As a maintainer, I want one text for these rules and an honest statement of what is not known, so that a later round can keep, change or drop them on evidence.

#### Acceptance Criteria

1. `R6.AC1` The system SHALL give the spec writer, the reviewer and the implementer one and the same text of the rules of `R1` to `R4`.
   - Acceptance check: starting from each of the three roles in a newly made round, a reader reaches that text at the step where it is used, by a path that works on pi and on Claude Code. The definition of a harness and the signs are written once. A rule that only one role needs can stand in that role. `create-verification-skill` says nothing that goes against it.
2. `R6.AC2` IF one of these roles or the list of risks loses the way to that text, THEN the repository's checks SHALL fail and name the file.
   - Acceptance check: three copies of the tree, each with the pointer removed from one role, fail with the name of that role. A copy whose list of risks no longer leads to the definition of a harness fails, and so does a copy without the text itself. The unbroken tree passes.
3. `R6.AC3` The system SHALL list these rules among the practices that no round has judged yet, with the observation that will judge them.
   - Acceptance check: the entry names what a retrospective counts: the harnesses proposed, left out and made smaller, the time of the proofs of each item, and the defects found later in a criterion whose proof had been dropped or made smaller. The times come from the durations that Walden records with the evidence. `walden evidence status` prints them for each task whose record keeps them, so no agent writes them down. A task without a recorded time, and an item with no specification, count as unknown and never as zero. It claims no gain in quality, time or cost.
4. `R6.AC4` The system SHALL lead whoever looks for the risk "a new system of verification" to the definition of a harness.
   - Acceptance check: the orchestrator decides with the list of risks whether a maintenance item goes to `preparation` or straight to `implementation`. From that entry of the list it reaches the definition, with no rule added to its role. An item that adds a stand-in whose answers follow the rules of a service goes to `preparation`, and one that adds a fixed answer or a barrier to a test goes to `implementation`.

## Non-Functional Requirements

- `NFR1` **Proportion.** The rules cost less than what they prevent: an item with no new harness, built or named by a source, gets no additional step and no statement about harnesses. The cost of its proofs is a line that its hand-off already owes. Bridges: `R1.AC1`, `R3.AC5`, `R5.AC3`, `R5.AC4`.
- `NFR2` **Offline evidence.** Every criterion can be checked with synthetic texts, a scratch round, the fake Core and at most the loopback address, with no model call and no request that leaves the machine. For an instruction, what is checked is that the text is there, reachable and consistent, not that a live model follows it. Bridges: `R6.AC1`, `R6.AC2`.
- `NFR3` **Small context.** What a role holds from its start grows by pointers and short rules, within its present limit of lines. Bridges: `R6.AC1`, `R6.AC4`.

## Constraints And Dependencies

- `C1` No new runtime dependency: Go standard library, Bash 3.2, Python 3.9 for the checks (source: constitution, invariant 1).
- `C2` pi and Claude Code stay supported in the same way (source: plan of the round, "Boundaries").
- `C3` The limits of `tests/lint.sh` hold unchanged (source: `slim-review#C2`). With `engineering-principles` the reviewer role has 67 of its 68 lines, so its text replaces or joins lines. The design of `intent-and-reuse` takes the implementer role to 52 of 53.
- `C4` The features `engineering-principles` and `intent-and-reuse` come first (source: plan of the round, the queue). The first gives the principles that help with these decisions, and a principle replaces no rule here. The second owns the comparison between reuse and building, the list of risks that need a reading, and who may change a statement. A change of its `R3`, `R4.AC1` or `R4.AC11` changes `R2.AC1`, `R2.AC3`, `R3.AC1`, `R3.AC3`, `R6.AC4` and the definitions of the harness and of the writer here. `R3.AC2` and `R4.AC3` follow its table of who may change a statement.
- `C5` This feature builds no harness of its own (source: the writer's own choice, from the purpose of the item). Its checks use the document check and the tests of texts that exist.
- `C6` The skill `walden-testability` is not part of this repository and is not changed (source: plan of the round, "Boundaries"). These rules add to its matrix and hold without a change of its wording. It asks for a task of its own for a proof that needs a browser or a container, and `R1.AC2` accepts one.
- `C7` What the plan of a round reserves to the operator stays reserved, such as a new dependency or a waiver (source: plan of the round, "Decisions reserved to the operator"). The plan of this round also reserves changes to the proofs of earlier features. That is a limit of this round. The feature does not write it into the plans of others, and `R4.AC3` leaves room for an item that asks for cheaper proofs.
- `C8` Examples use synthetic names only (source: constitution, invariant 4).

## Open Questions

- How often a harness is too large for its item is not known. The cost that has evidence is the time to run proofs, which `R5.AC4` and `R5.AC1` address for every item. The lessons record no harness that a smaller one could have replaced. Default: adopt the rules as a trial, with the count of `R6.AC3`.
- Whether the five signs of `R3.AC3` are the right ones is not known either. They come from the writer, and the same count judges them.
- Whether a live model weighs a harness fairly, or uses these rules to prove less, cannot be shown offline. The reviewer looks for both at round 0 (`R5.AC1`), and breaks the change at the code review.

## Out Of Scope

- A command, a gate, a score or a limit on lines, on the number of proofs or on their time.
- Changes by this item to the proofs of existing features, and a reduction of the existing test suites.
- When the whole suite runs, and the rules for a measured number: the plan and `benchmark-checklist` keep them.
- When a series of reviews has to stop, and the health of a round: these belong to `review-convergence` and `factory-health`.
- Changes to rounds that already exist, live model trials, and claims about quality, time or cost.
