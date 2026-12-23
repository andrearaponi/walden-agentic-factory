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
