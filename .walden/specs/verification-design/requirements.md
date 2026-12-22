---
walden_schema_version: v1alpha1
status: in-review
approved_at: 
last_modified: 2026-12-22T17:03:12Z
approved_fingerprint: 
---

# Requirements Document

## Introduction

<!-- assumed: phase approvals are given by the operator's assistant after an independent round 0 of each phase, requirements included (decision of the operator, 2026-12-22) -->

A proof costs three times: when it is written, each time it runs, and each time somebody has to repair it. A specification can ask for a large apparatus to prove a small change, and nobody is asked whether a smaller one would see the same failure. It can also plan its tasks part by part, so that nothing works from end to end until the last one. This feature makes the agents plan thin results that somebody can observe, use standard clients and existing tools to observe them, and weigh each new harness. It does so without leaving a criterion less proven than before.

What the base has today:

- The spec role asks that a proof cannot pass vacuously, that its expected values come from outside the code under test, and that it names where an effect is observed. It does not ask what the proofs of an item cost together, or whether a harness is worth building.
- The `walden-testability` review takes the cheapest sufficient kind of proof for each criterion, one at a time. It does not look at what the proofs need in common, or at the order of the tasks.
- `create-verification-skill` says "Existing harnesses first". That holds only for whoever creates a verify skill.
- No role and no part of the plan says that a task should end in a result that can be observed through the real path.
- `references/lessons.md` has numbers on what proofs cost to run. For one item, verifying other features again took 31 minutes against 16 of implementation. Five features each ran the whole suite twice in their own proofs, and the final verify took about two hours. It also has two problems with harnesses: three items wrote the same option of one harness in parallel, and an isolation test of a harness could not fail.

The lessons have no recorded case of a harness that was too large for its item. That concern comes from the plan of the round, and is an open question below.

This is a new feature and not a revision. No approved specification of the base owns the shape of a task plan, the choice of a client for a proof, or the weight of a harness. The feature `intent-and-reuse` already counts a harness as a new part: its `R3` asks for the look at what exists and for the comparison with a solution of our own, and its `C6` leaves the weighing of a harness to this feature. That comparison is used here and is not asked for a second time.

In this document:

- a *harness* is what is built so that a proof can run, and is neither the product nor the assertion: a driver, a stand-in for a service, a simulator, a generator of data, a client, a runner. An extension of an existing harness counts when it gives it something new to drive or to imitate. A helper function or a table of cases inside a test file is no harness, and neither is the use of a harness that exists;
- a *thin outcome* is a small result that is complete: it goes from the entry that a user or a caller has to the effect that they can observe, through the real parts of the product, with as little behaviour as that needs;
- a *standard client* is one that the item does not write and that others use for the same interface: a browser, `curl`, the HTTP client or the CSV reader of a standard library, the official client of a database;
- the *writer* is the spec writer. In `R2` and `R3` it is also the implementer of an item that has no specification, which writes its proposal on the board as `intent-and-reuse#R4.AC11` says.

The checks below use one synthetic item: "Users can download a report as CSV, at `GET /report.csv`. An unknown report gives 404."

<!-- assumed: the weighing of a harness is written in the design, and the other records in the texts that end a step. No new command, event field, gate, score or board section for this iteration. This is a choice and not a rule against adding one later. -->
<!-- assumed: the signs of R3.AC3 have no numeric limit, because no round has measured one (source for treating signs as no waiver: the reference material of the round) -->
<!-- assumed: where the rules are written, and whether they are a procedure of their own, is left to the design -->

### Impact On Existing Contracts

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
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
   - Acceptance check: the plan "storage query, CSV writer, route, tests" fails, because nothing can be downloaded before the third task and nothing is proven before the fourth. The plan "one report with one column downloads through the real route; all the columns; an unknown report gives 404" passes. A change that fits in one task stays one task: nobody is asked to split it.
2. `R1.AC2` IF a task cannot end in a thin outcome, THEN the system SHALL direct the writer to name in the plan what the task leaves checkable and the task that first observes it from outside.
   - Acceptance check: a change of the storage layout that must land before the download says "the old reports still read back" and names the later task. A refactor that keeps the behaviour names the existing proofs that must still pass. "Preparation" with neither does not pass. In an item with two repositories, a task ends at the interface of its own repository, and the plan names where the two are first observed together.
3. `R1.AC3` WHEN an item joins parts that have not worked together before, the system SHALL direct the writer to plan the outcome that crosses them before the outcomes that widen it.
   - Acceptance check: when the storage has never been read by the web server, the download of one column comes before the other columns and before the 404. The dependencies between items stay: this order starts no item before one that it needs.

### R2 Observe with standard clients and existing tools

**User Story:** As a maintainer, I want proofs to look at the product with tools that others already maintain, so that I keep less code and a proof does not share the mistake of the product.

#### Acceptance Criteria

1. `R2.AC1` WHEN a proof has to drive or observe the product, the system SHALL direct the writer to consider the tools that exist before a new harness.
   - Acceptance check: the tools are the test tools and helpers of the repository, its verify skill when it has one, and the standard clients of the interface. For the download, the test server and the HTTP client of the standard library are enough, and a client written for the item is not proposed. For a new harness, the record of `intent-and-reuse#R3.AC1` names these places, with no second record.
2. `R2.AC2` WHEN an item adds or changes an interface that a standard client can use, the system SHALL direct the writer to have at least one proof observe it through such a client.
   - Acceptance check: the product labels the file with a wrong content type, and its own client ignores the label: a proof through that client passes, and one that reads the header with a standard HTTP client fails, as it should. For the file itself, a CSV reader that the item did not write reads a value with a comma and a quote. Reading it back with the code that wrote it is not enough. A proof of this kind that exists already counts when it covers the change. A change behind the interface, which leaves what a caller sends and receives as it was, owes nothing here, and neither does an interface with no standard client.
3. `R2.AC3` IF no standard client can run where the proofs run, THEN the system SHALL direct the writer to name what stays unseen and the independent example that the proof uses instead.
   - Acceptance check: "the official client is not installed here; the proof compares with the exchange in the documentation of the protocol; a real client is not tried" passes. A proof that is silent about it does not. A proof installs nothing on the machine. A client that would be a new dependency is a question to the operator, as `intent-and-reuse#R3.AC4` says: it is neither adopted nor excluded meanwhile.

### R3 Weigh a harness before building it

**User Story:** As the operator, I want a new harness to earn its place, so that the round spends its time on the product and not on the apparatus around it.

#### Acceptance Criteria

1. `R3.AC1` WHEN a design needs a new harness, the system SHALL direct the writer to state which failures only that harness would show, and what it costs.
   - Acceptance check: the statement names the criteria that the harness serves, a failure of the product that no cheaper proof sees, what the harness itself leaves unseen, what has to be built, and what has to be kept up to date. "For better coverage" names no failure and does not pass. A cost that nobody measured is written as an estimate or as unknown, never as zero. The statement stands with the comparison of `intent-and-reuse#R3.AC2`, not in a separate report.
2. `R3.AC2` IF a cheaper proof shows every failure that the harness was meant to show, THEN the system SHALL direct the writer to choose the cheaper proof.
   - Acceptance check: for the 404 and the columns of the download, a stand-in for the whole database that answers any query is left out when the real storage, in a temporary folder, shows the same failures. When only a stand-in can produce a connection that breaks in the middle of a download, and a criterion asks for that case, the harness stays, no larger than that case needs.
3. `R3.AC3` WHEN a new harness shows a sign of disproportion, the system SHALL direct the writer to compare it with the smallest one that still shows the failures of `R3.AC1`.
   - Acceptance check: the signs are: it is more code than the change that it proves; it imitates more of an outside system than the criteria need; it needs a test suite of its own; it serves one criterion; its proofs run longer than all the other proofs of the item. They stand in one place, which the writer, the reviewer and the implementer reach. A sign asks for the comparison and decides nothing: a harness of 400 lines for a change of 40 lines passes when it alone shows a lost write. No sign is a limit that a harness must stay under, and the absence of signs is no approval.
4. `R3.AC4` WHEN a new harness is to be built, the system SHALL direct the writer to plan a proof that the harness reports a broken product as broken.
   - Acceptance check: the plan names one seeded fault for each kind of failure of `R3.AC1`, and the same harness on the correct product. A stand-in that answers 404 by itself passes on a product that never answers 404: the seeded fault shows it. One fault for each kind is enough, and no second harness is asked for. For an item with no specification, the proposal on the board names the fault.
5. `R3.AC5` WHILE an item builds no new harness, the system SHALL ask for no statement about harnesses.
   - Acceptance check: an item whose proofs use the test tools of the repository goes through its phases with nothing written about harnesses, and the reviewer does not report that as a finding.

### R4 Keep the coverage

**User Story:** As the operator, I want cheaper proofs and not fewer promises kept, so that a saving in the round is not paid for by a user.

#### Acceptance Criteria

1. `R4.AC1` WHEN a planned proof or harness is dropped, joined with another or made smaller, the system SHALL direct the writer to name, for each criterion that it covered, the proof that still fails when that criterion is broken.
   - Acceptance check: "the end-to-end proof is gone; the 404 is held by the route test, which fails when the route answers 200" passes. "Covered elsewhere" does not. At the code review the reviewer breaks the criterion in a clone, as it does today, and sees that proof fail.
2. `R4.AC2` IF cost is the only reason to leave a criterion, a constraint or a case that one of them names without a proof, THEN the system SHALL direct the writer to ask the operator.
   - Acceptance check: a case is a failure path, an order of events, a platform, a supported agent CLI, a limit on access or on private data. "The proof on the second platform is slow, so it is left out" is a question with its cost and a recommendation, and until the answer the case stays in the plan. A criterion that no proof can reach is reported as such by the testability review, as today: it is not a saving.
3. `R4.AC3` The system SHALL direct every agent to leave an approved proof that runs as it is when cost is the only reason to change it.
   - Acceptance check: an implementer finds a cheaper way to prove an approved task. It completes the task with the approved proof, and can name the cheaper one in its hand-off. Proofs of earlier features stay too. A proof that cannot run or that proves the wrong thing takes the path that already exists, back to the spec writer and a new reading.

### R5 Challenge the verification at the reading and during the work

**User Story:** As the operator, I want somebody other than the writer to question a harness, before it is built and when it grows, so that the cost is seen while it can still be avoided.

#### Acceptance Criteria

1. `R5.AC1` WHEN the reviewer makes a round 0 on a design or on tasks, the system SHALL direct the reviewer to look both for a harness that is not needed and for a criterion that lost its proof.
   - Acceptance check: of two synthetic designs, one has a stand-in for a whole database that shows nothing more than the real storage in a temporary folder, and the other dropped the proof of the 404 to be thin. Following its role, the reviewer reports both. The proposal of a maintenance item that brings a harness is read with the same questions.
2. `R5.AC2` WHEN the reviewer reports a harness as not needed, the system SHALL direct the reviewer to name the cheaper proof and the failures that it shows as well.
   - Acceptance check: "too much test code" is not a finding. "The real storage in a temporary folder shows the wrong column and the missing report, which are all the failures that the design names for the stand-in" is one. The usual rules decide its severity: without the run or the quoted sentence that shows it, it is a minor at most.
3. `R5.AC3` IF an implementation needs a harness that the approved design does not name, or a larger one, THEN the system SHALL direct the implementer to stop before building that part and to report it.
   - Acceptance check: larger means a new thing to drive or to imitate, or a sign of `R3.AC3` that the design did not weigh. Some more lines than expected, with neither, are not larger. The approved harness answers one query, and the work now needs transactions: the step ends as blocked, with what was found, and the spec writer weighs it. A helper function in a test file stops nobody. An implementer of an item with no specification reports it the same way, and its proposal is read first.
4. `R5.AC4` WHEN the implementer ends the implementation of a specified item, the system SHALL direct the implementer to record how long the verification of the feature ran.
   - Acceptance check: the record has the time of the last `walden verify` of the feature that ran its proofs, without the wait for a lock, next to its result, which the record already holds. A run that proved nothing again is said to be that. A time that was not taken is "not measured", and is not zero. The time is no threshold and refuses nothing.
5. `R5.AC5` WHEN the reviewer makes a round 0 on tasks, the system SHALL direct the reviewer to check that each task ends as `R1` asks.
   - Acceptance check: for the plan "storage query, CSV writer, route, tests" the reviewer reports that nothing can be observed before the third task, and names a first task that could be. A refactor that names the existing proofs which must still pass gets no finding.

### R6 Keep the rules in reach, and judge them later

**User Story:** As a maintainer, I want one text for these rules and an honest statement of what is not known, so that a later round can keep, change or drop them on evidence.

#### Acceptance Criteria

1. `R6.AC1` The system SHALL give the spec writer, the reviewer and the implementer one and the same text of the rules of `R1` to `R4`.
   - Acceptance check: starting from each of the three roles in a newly made round, a reader reaches that text at the step where it is used, by a path that works on pi and on Claude Code. The definition of a harness and the signs are written once. A rule that only one role needs can stand in that role. `create-verification-skill` says nothing that goes against it.
2. `R6.AC2` IF one of these roles loses the way to that text, THEN the repository's checks SHALL fail and name the file.
   - Acceptance check: three copies of the tree, each with the pointer removed from one role, fail with the name of that role. A copy without the text itself fails too. The unbroken tree passes.
3. `R6.AC3` The system SHALL list these rules among the practices that no round has judged yet, with the observation that will judge them.
   - Acceptance check: the entry names what a retrospective counts: the harnesses proposed, left out and made smaller, the time of the verification of each item, and the defects found later in a criterion whose proof had been dropped or made smaller. It claims no gain in quality, time or cost.

## Non-Functional Requirements

- `NFR1` **Proportion.** The rules cost less than what they prevent: an item with no new harness gets no additional step and no statement. Bridges: `R1.AC1`, `R3.AC5`, `R5.AC3`.
- `NFR2` **Offline evidence.** Every criterion can be checked with synthetic texts, a scratch round, the fake Core and at most the loopback address, with no model call and no request that leaves the machine. For an instruction, what is checked is that the text is there, reachable and consistent, not that a live model follows it. Bridges: `R6.AC1`, `R6.AC2`.
- `NFR3` **Small context.** What a role holds from its start grows by pointers and short rules, within its present limit of lines. Bridges: `R6.AC1`.

## Constraints And Dependencies

- `C1` No new runtime dependency: Go standard library, Bash 3.2, Python 3.9 for the checks (source: constitution, invariant 1).
- `C2` pi and Claude Code stay supported in the same way (source: plan of the round, "Boundaries").
- `C3` The limits of `tests/lint.sh` hold unchanged (source: `slim-review#C2`). With `engineering-principles` the reviewer role has 67 of its 68 lines, so its text replaces or joins lines. The design of `intent-and-reuse` takes the implementer role to 52 of 53.
- `C4` The features `engineering-principles` and `intent-and-reuse` come first (source: plan of the round, the queue). The first gives the principles that help with these decisions, and a principle replaces no rule here. The second owns the comparison between reuse and building, the list of risks that need a reading, and who may change a statement. A change of its `R3` or `R4.AC11` changes `R2.AC1`, `R2.AC3`, `R3.AC1` and the definition of the writer here.
- `C5` This feature builds no harness of its own (source: the writer's own choice, from the purpose of the item). Its checks use the document check and the tests of texts that exist.
- `C6` The skill `walden-testability` is not part of this repository and is not changed (source: plan of the round, "Boundaries"). These rules add to its matrix and hold without a change of its wording.
- `C7` What the plan of a round reserves to the operator stays reserved, such as a new dependency or a waiver (source: plan of the round, "Decisions reserved to the operator"). The plan of this round also reserves changes to the proofs of earlier features. That is a limit of this round, and the feature does not write it into the plans of others.
- `C8` Examples use synthetic names only (source: constitution, invariant 4).

## Open Questions

- How often a harness is too large for its item is not known. The lessons measure the time to run proofs, and record no harness that a smaller one could have replaced. Default: adopt the rules as a trial, with the count of `R6.AC3`.
- Whether the five signs of `R3.AC3` are the right ones is not known either. They come from the writer, and the same count judges them.
- Whether a live model weighs a harness fairly, or uses these rules to prove less, cannot be shown offline. The reviewer looks for both at round 0 (`R5.AC1`), and breaks the change at the code review.

## Out Of Scope

- A command, a gate, a score or a limit on lines, on the number of proofs or on their time.
- Changes to the proofs of existing features, and a reduction of the existing test suites.
- When the whole suite runs, and the rules for a measured number: the plan and `benchmark-checklist` keep them.
- When a series of reviews has to stop, and the health of a round: these belong to `review-convergence` and `factory-health`.
- Changes to rounds that already exist, live model trials, and claims about quality, time or cost.
