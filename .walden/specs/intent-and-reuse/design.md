---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-22T18:00:05Z
last_modified: 2026-12-22T18:00:05Z
approved_fingerprint: sha256:356ab30dbf73d253a903724d6196770bcb1e353d805dba3305a80c02b9ee8ab2
source_requirements_approved_at: 2026-12-22T15:34:24Z
source_requirements_fingerprint: sha256:a347109ea3a1297998381937096642df9ac41c65a46d12932cbb6ffa8d52ece2
---

# Feature Design

## Architecture

The rules are one new section of the plan, and the four roles say when to use it. The change is text, one block of the document check, and tests. No Go code, command, event or board section changes: `factory approve` already accepts, refuses and answers as the requirements describe.

| Part | What changes |
| --- | --- |
| `assets/factory/PLAN.md` | a new section "Intent, reuse and risks", with the comparison, the look for what exists and the only list of the risks. Four old sentences in "Queue", "Item cycle" and "Delegated approval" say the new rule |
| roles of spec, orchestrator, reviewer and implementer | when each compares, states, checks or reads, with pointers to that section |
| `references/interview.md`, `references/running.md` | what the assistant shows the operator before the OK, and for an item that joins or a row that changes |
| `SKILL.md`, `README.md`, `references/lessons.md` | the same rule for the reading, and the practice as not yet judged |
| `assets/factory/skills/create-verification-skill/SKILL.md`, with its row in `skills/README.md` | a verify skill is a new system of verification: its proposal is read before it is built |
| `tests/lint.sh` | holds the way to the list, and keeps the old sentences out |

The tester and the monitor get no pointer: neither writes a text that is compared, and neither builds.

### The section of the plan

It stands after "Item cycle", which leads to it. "Queue" would be the wrong place: `factory-setup#R7.AC4` puts "Queue" back to the template when a plan becomes the plan of a product, and these are rules, not facts of one round. The states and the record of a choice about a technology or a skill stay in "Choices" of `skill-discovery`. This section only points there.

This is the whole text:

````markdown
## Intent, reuse and risks

What was asked must still be there when the work is done, with its state and its scope. Your role says when you use each part.

### Compare with the source

The **sources** of an item are its issue or document, what these link to, its row of "Queue", its rows of "Choices", and the operator's answers and decisions about it. A later answer or decision of the operator prevails over an earlier source. For a revision, the approved text that it changes is one too. The rules files of its repositories, the rules and boundaries of this plan and the approved specifications that it touches are sources that hold without being repeated: a text that says nothing about one has lost nothing.

Compare in both directions:

- **From the source to the text.** Each statement has its place: a criterion, a constraint, an exclusion, an open question or, for a permission, a line that keeps the words of the source. Go back to the sources at every phase, because an earlier phase can have lost something already. What an earlier phase holds need not be repeated.
- **From the text to the source.** Each criterion, constraint and exclusion has a sentence behind it, or is marked as the writer's own. A revision compares what it adds, changes and removes.
- **The state and the scope stay.** What a source asks the product to do is required. What it permits is allowed, and is written neither as "shall" nor as "shall not". What the operator refused is declined, for the items and the reason given. What somebody proposes is open until the operator decides. "Not in this release" is not "never". For a technology or a skill, only "Choices" and the board give the state.
- **A source that you could not read, or two that disagree** with no later answer of the operator, is an open question. Name the first as not compared. What a source of the item asks to change in an approved specification is the item itself and no disagreement, unless that text records a decision of the operator.

In the text that ends your step, list each statement that was lost, changed, or added with no source: the words of the source, the place in the text and the reason. With none, one line says so and names what you compared: `Differences: none; compared with the issue, its row of the Queue and the rules file`. No separate report, and no list of what matches. Before the text goes to approval, correct or ask what this table does not leave to you:

| Statement | Who may change it or leave it out |
| --- | --- |
| what the issue, a document linked to it or the row of the Queue requires, what the operator declined, and every other decision of the operator, also one that an approved specification records | only the operator |
| a proposal that is still open | only the operator. An open technology or skill, and any choice that "Decisions reserved to the operator" lists, waits for the answer. When this plan lets agents take the other choices by default, one of those goes on with the recommended option: name it in the text that ends your step, and the orchestrator asks it as a non-blocking question with its `default`. The proposal stays open: the text writes it neither as required nor as excluded |
| what is allowed | the agent that settles the approach uses it or leaves it out, with its reason; for a skill, each agent that gets it. Only the operator turns it into an obligation or a ban, or changes its scope |
| a rule of a repository, a rule or a boundary of this plan | only the operator. The name of a file or a command in a rules file that the work makes out of date is no rule: correct it with the item, and list it |
| the rest of an approved specification, the one of the item included | an agent, through the usual revision or a declared impact on that specification: when a source asks for it or cannot be met without it, when the work shows that the text is wrong or incomplete, such as a proof that cannot run or a criterion that the design cannot meet, or when the operator answers. List a change that no source asks for with what you observed: a reviewer reads it, and the operator is not asked. What this plan reserves, such as a product choice that no source settles, still goes to the operator, and so does what a limit that the operator wrote in this plan forbids, whatever else is taken by default |
| a choice that a specification marks as its writer's own | an agent, through the usual revision, with its reason. A mark whose choice comes from a source or from the operator is no such choice |

### Reuse before building

This is for a **new part**: something that the product or its checks do not have yet and that an existing solution could stand in for, such as a protocol, a format, a client, a parser, a tool or a harness. A new module, command or test file that holds only the product's own behaviour is none. An item without a new part owes nothing here.

- **Look** in the repositories of the item, in the standard library and the platform, in the dependencies in use, at what a source proposes, and at what is publicly available. Record for each: found, not found, or not checked and why. A name that is not public stays out of any search outside the machine.
- **Compare** at least one way to reuse with the smallest solution of our own, against the criteria of the item: what each covers, what it leaves to build, what it costs to keep, and the observation behind it. Every open or allowed technology of the item is one of the options. When nothing was found, one line that points to the record is enough.
- **To build what exists already,** give the reason that the comparison found, with its observation: a criterion or a sourced constraint that the existing solution fails, or a cost larger than what it saves. "It is simple enough to write" and "it needs the operator's consent" are no reasons. A failure that nobody observed or read in the documentation is written as not confirmed. Reuse is preferred, and it is no obligation.
- **Ask** when the option that you recommend needs a decision that this plan reserves, or leaves out a technology that is still open: the options next to each other, what each costs, and the one you recommend. Until the answer, neither adopt it nor exclude it, and do not take your own solution only because it needs no answer. What the operator already answered for that item is not asked again.

### Risks

A reviewer reads the requirements of an item before their approval (round 0) when one of these applies, or when the writer or the orchestrator is in doubt:

- a new dependency or framework, or a new major version of one in use: from the moment a source proposes it, and also after it is allowed or required;
- a protocol, a format or a client built by hand;
- a choice between architectures that would change most of the design;
- a change of an approved specification, or of an interface that others use;
- authentication or sensitive data;
- a new system of verification;
- a scope that differs from the source;
- a constraint with no source;
- an uncertainty, such as a cause that is not confirmed, a source that was not read, or an open choice on which the text rests.

A maintenance item is read in the same case, before anyone builds: the implementer writes what is asked, the risk and the comparison, and the reviewer reads that.

**Stated, then checked.** The writer names the risks that apply, or says that none does and why: `Risks: none; no new part, no proposed dependency, no approved specification changed, all sources read`. "Low risk" says nothing. The orchestrator checks that against the text of the requirements, the sources and this list. It can add a risk, and removes none. When both find none, no reading is due.

**How a reading that is due ends.** Only with a round 0 of a reviewer that finds no blocker and no major. Taking the risky sentence out, explaining why the risk is small, or an answer of the operator does not end it. Nobody else reads in the reviewer's place: the text waits, and the other items go on.

**A risk that appears later** is stated by whoever finds it, in the text that ends its step. The reviewer of the design then reads the requirements for it too. In an implementation it stops the step as blocked, before that part is built.
````

Three points of this text settle what the reading of the requirements left to the design:

- **An open proposal (`R1.AC4`, `C7`, finding 0.28).** The requirements say that the operator is asked, and not whether the work waits. It waits for a choice that the plan reserves, and for an open technology or skill, as "Choices" says. Any other choice goes on with its default, when the operator agreed to defaults. In both cases the state stays open. Example: an issue says "we could raise the timeout", and the evidence shows a race. The design corrects the race, the orchestrator asks the question with that default, and no text says that the timeout is excluded.
- **A rules file (`R1.AC4`, finding 0.29).** A name that the work makes out of date is corrected with the item and listed. A rule is changed by the operator only. "Run `scripts/check.sh`" becomes "run `scripts/check.py`" when the item renamed the script. "Every change passes the check" does not become "most changes".
- **An approved text that proves wrong (`R1.AC4`, findings 0.24 and 0.30).** An approval protects no text from its own correction. The operator is asked because of what the text says, such as a decision of theirs, or because the plan reserves the choice or writes a limit. The template writes none on proofs. Its reserved list names dependencies, contracts between repositories, effects outside the machine and open product choices.

  The operator of one round can write such a limit, for example "no change to the proofs of earlier features". It then holds in that round, also for choices that are otherwise taken by default. It is a fact of that plan and not a rule of this section. The section gives no example of such a limit: it stands in the plan of every round, and its reader would take the example for a limit of that plan (finding 0.37). The cases:

  | Case | Who |
  | --- | --- |
  | The plan of the template. A proof of the item's approved tasks cannot run, and no source speaks of it | the spec writer corrects it and lists it with what was observed, a reviewer reads it, no question |
  | The same, in a plan that forbids changes to the proofs of earlier features | the same: the proof is not one of those |
  | That plan, and the proof belongs to an earlier feature | the operator, also when other choices are taken by default |
  | The plan of the template, and the proof belongs to an earlier feature that the item changes | the spec writer, through a revision or a declared impact. It is a risk of the list, so the requirements are read first |
  | The proof cannot run because the design cannot meet what the issue requires | the operator: the first row of the table holds |
  | The work shows a gap, and filling it is a product choice that no source settles | the operator: the plan of the template reserves it |
  | The proof runs, and another one is less work | nobody: this shows no error in the text |

### The roles

**Spec.** The sentence on the approval of the requirements becomes:

> **The requirements** stay unapproved when you close their step, also when you found no risk: another agent confirms that first. When a risk of PLAN.md, "Risks", applies or somebody is in doubt, they are approved only after a round 0 that found no blocker and no major. When the approval is yours, the assignment of `design` says to give it first.

A paragraph before the numbered steps covers the three phases:

> **Before you open the review of any phase,** compare it with the sources of the item in both directions, as PLAN.md, "Compare with the source", says. Correct or ask what the table there does not leave to you, and list the other differences in the text that closes the step.

In the step "Requirements", "Open the review, and approve when the approval is yours" becomes: "Name the source of each constraint and exclusion, or mark it as your own choice with `<!-- assumed: <choice> -->`. Where no source requires a technology, a structure or a tool, state the result that is needed and leave the means to the design. Open the review and approve nothing. In the closing text name the risks of PLAN.md, "Risks", that apply, or say that none does and why." The words after it, from "Whoever approves, commit" on, stay as they are: a proof in `tests/formats.test.sh` reads them. The step "Design" starts with the look for what exists, compared under "Options Considered", and with a late risk in the closing text. A phase that was sent back is corrected, taken through `walden reconcile` when it was approved, validated, and has its review opened again: Walden calls a corrected approved text invalid until then.

**Orchestrator.** `--on requirements` joins the forms of `round0`. One new bullet stands before "Round 0, then the approval", which loses its last sentence:

> - **Requirements:** when the spec agent closes `requirements`, open them in the worktree, and check the risks and the differences that it stated against that text, the sources of the item and the list of PLAN.md, "Risks": a dependency, a format or a limit that only the text names counts too. You may add a risk and never remove one, and you do not judge whether the text is good. With a risk or a doubt, yours or the writer's, assign `round0` with `--on requirements` to a reviewer, name the risk in `--text`, and ask for no approval before a round that found no blocker and no major. With none, get the approval without a reading, as below, and assign `design`. While no reviewer can take a reading that is due, the requirements stay in review, nobody else reads them, and the other items go on; ask the assistant when that lasts. Requirements that were approved without a reading that was due get it before you assign the next phase. A blocker or a major in approved requirements, also one that a round on the design found, goes to `fixes`, and the corrected text to `round0` with `--on requirements`. After a clean round on it get a new approval, then assign `design`, also when it was written already. The last round decides, also when `bin/factory approve` still answers "approved".

The bullet on maintenance items starts:

> - **Maintenance items:** no specification. Look for a risk of PLAN.md, "Risks", before you assign one. With none, assign `implementation`, then `review`. With one, in doubt, or when the implementer finds one later, assign `preparation` to the implementer, to write what is asked, the risk and the comparison and to build nothing; then `round0` with `--on requirements` to a reviewer. A blocker or a major goes back to the implementer as `fixes`, and to the reviewer again. Assign `implementation` after a round that found none.

**Reviewer.** Six lines change and none is added:

- the introduction of the critical reading: requirements are read before the design when a risk applies or somebody is in doubt, and so is the proposal for a maintenance item with a risk, with `on` `requirements`;
- step 1: "Compare the text with the sources yourself, in both directions, as PLAN.md, "Compare with the source", says, and not from the writer's list: a finding quotes the sentence that was lost, hardened or added. When the hand-off names a risk, or you find one, that the requirements had no reading for, read them for it in the same round.";
- the premise: for a new part, whether the comparison stands on what was observed. An item without one owes none, and that is no finding;
- the approval and the follow-up: what is said of a design and a task plan holds for requirements that had a reading;
- the first pass on a maintenance item checks the differences that its holder lists against its source.

**Implementer.** A risk that the specification does not name joins the reasons to stop. The section on maintenance items becomes:

> They have no specification and no Walden step. The same checks, commit and board rules apply.
>
> When the orchestrator assigns `preparation`, a risk of PLAN.md, "Risks", applies. Write what is asked, the risk and the comparison of "Reuse before building", close with `bin/factory done <item> --step preparation --file <comparison>`, and build nothing: a reviewer reads it first, and `implementation` is a step of its own. When you find such a risk later, end the step as blocked before you build that part. Without one, implement and test directly. When it needs a new part, first look for what exists and write the comparison with `bin/factory note <item> --section implementation --file <comparison>`, as "Reuse before building" says.
>
> At the end compare the result with the source, as PLAN.md, "Compare with the source", says: your record names what was asked and not done, and what was done and not asked, or says that there is no difference. A result that changes a promised behaviour is a feature or a revision: end as blocked.

### The steps of a reading

| Item | Steps |
| --- | --- |
| feature, no risk | `requirements`, then `design`. The approval comes between the two: from the assistant, or from the spec agent as the first act of `design` |
| feature with a risk or a doubt, and every revision, because it changes an approved specification | `requirements`, `round0` with `--on requirements`, `fixes` and `round0` until a round has no blocker and no major, the approval, `design` |
| approved without a reading that was due | `round0` with `--on requirements` before the next phase. After a major: `fixes`, `round0` with `--on requirements`, a new approval |
| a risk that appears at the design | `round0` with `--on design`, which reads the requirements for that risk too. After a major on them: `fixes`, `round0` with `--on requirements`, a new approval, `design` again, and its `round0` |
| maintenance, no risk | `implementation`, `review`. A new part that is on no list, such as a parser, is compared on the board before it is built, inside `implementation` |
| maintenance, with a risk | `preparation` to the implementer, `round0` with `--on requirements`, `fixes` and `round0` as above, `implementation`, `review` |

`preparation` is a step that exists and that `bin/factory rework` counts as first-pass work. What closes it stands in the Log section of the board, which `bin/factory show` prints, so the reviewer finds it. A standalone diagnosis has no specification either, but nothing is built there, so nothing is read before it.

### The guides

- **Interview.** Before the OK, one line for each thing that the plan leaves out or changes: every statement that only the interview holds, and every proposal, permission, refusal and exclusion of a source. What an issue asks the product to do gets a line only when the row says something else. What stands in "Choices" counts as carried. The screen of the OK shows the lines below the table of the items. Question 15 says when requirements are read, and the row on verify skills that a new one is read before it is built.
- **Running a round.** The same lines for an item that joins, before its first step, and for a row of the Queue that changes. The paragraph on approvals says that the command does not know whether a reading was due.
- **`SKILL.md`,** the step on the plan, the bullet on approvals and rule 3, whose title stays because `tests/lint.sh` compares it with the table of the lessons. **`README.md`,** the path of an item and its picture, maintenance work, and who approves.
- **`references/lessons.md`.** Section 11 lists the reading of risky requirements among what only text holds, with the reason. Section 12 gets one row: not from pstack, a decision of 2026-12-22, no evidence of ours. It is judged by the readings of requirements with the blockers and majors that each found, and by the differences found after requirements were approved without one.

### The check of the documents

A new block at the end of `tests/lint.sh`, in Python 3.9 inside Bash 3.2 like its neighbours, prints one line for each problem:

| Problem | Line |
| --- | --- |
| one of the four roles does not name `PLAN.md, "Risks"`, or the plan does not name `"Risks"` outside that part | `<file>: no way to the list of risks` |
| the plan has no part "Risks", or no entry in it | `<file>: no list of risks under "Risks"` |
| one of the eight old sentences of `R5.AC1` stands in `SKILL.md`, `README.md`, `references/` or `assets/factory/` | `<file>: the old rule: <the sentence>` |

### Shared files and merge order

`engineering-principles` (at e2e1fa2) and `skill-discovery` (at b7b2a86) are merged into this branch. The second one has an approved design, an approved task plan and no code yet: its texts are assumed as that design gives them, and it is merged here again before the implementation.

| Other item | Shared files | Order |
| --- | --- | --- |
| `skill-discovery` | the four roles, `PLAN.md`, the interview, `running.md`, `SKILL.md`, `tests/formats.test.sh` | it goes first: this section points at "Choices" |
| `herdr-observers` | the orchestrator role, `PLAN.md` (Team), `running.md` | either order: other sections |
| `launch-safety` | `PLAN.md` (Telemetry), the interview (question 22), `running.md` (the telemetry choice) | either order: other lines |
| `verification-design` | "Reuse before building", "Risks", `create-verification-skill`, the roles | this one first: it builds on the comparison and on the risk "a new system of verification" |
| `review-convergence` | the reviewer role, and the orchestrator's bullets on rounds | this one first |

With the texts of `skill-discovery` in place the reviewer stays at 67 lines of 68, the orchestrator goes from 74 to 75 of 80, the implementer from 48 to 52 of 53 and the spec writer from 46 to 48 of 53. `CHANGELOG.md` is written once for the whole delivery.

## Options Considered

1. **Chosen: a section of the plan.** Every agent already reads the plan, and it is the text that wins over a skill and that a product can change after a retrospective. The four roles reach one list. It costs 8,263 bytes, next to the 36,211 of the plan with the texts of `skill-discovery`, also for the tester, who does not need them.
2. **A procedure of its own in `assets/factory/skills/`,** read at the moment of use, with a pointer in each role. The plan would grow by a few lines, and the tester would be spared. But the spec writer, the orchestrator and the reviewer need it for every item with a specification, so three of the five working roles would open one more file each time. The list of the risks decides whether an approval may be asked for, and a skill ranks below the role and the plan. That folder also holds texts of somebody else, each with its origin.
3. **The rules in each role.** No pointer to follow. It is four copies of one list, against `R4.AC1`, and the reviewer has one line left.
4. **A field for the risks in the log, and a refusal by `factory approve`.** The strongest hold, and the only one that a forgetful agent cannot pass. It revises `factory-commands#R8.AC2` and `factory-checks#R2.AC3`, which the requirements preserve. The count of section 12 will say whether it is needed.
5. **A reading of all requirements.** No list and no judgment about risks. Every ordinary item would wait for the reviewer, against `R4.AC6` and `NFR1`.

What would decide between 1 and 2: a round in which agents miss the section although they read the plan, or in which the size of the plan shows up in the cost of the roles that do not use it.

## Simplicity And Elegance Review

- Nothing new is built where a part exists: the reading is `round0` with `--on requirements`, the proposal of a maintenance item is `preparation`, the hand-off is the text that closes a step, and the question is `ask`. All of them work today.
- One table says who may change a statement. While the rule stood in four places of the requirements, the correction of one missed the others.
- Removed: eight sentences of the old rule, and the last sentence of the orchestrator's bullet on round 0.
- The plan repeats no state of a choice, and the roles repeat no risk. What a role says about a reading is only who does the next step.
- Considered and left out: a form for the differences, a section of the board, and a principle about reuse next to `principle-subtract-before-you-add`. The closing text is enough for the first two, and the rule on principles already says that adding nothing does not forbid a dependency.

A throwaway prototype in a clone supports the shape. It has all the texts above on top of the texts of `skill-discovery`, the block of `tests/lint.sh`, the broken copies and the walk:

- `tests/lint.sh` passed with the new block, which counted nine risks. The block also ran alone on Python 3.9.6.
- The fourteen broken copies each failed on the new check with the line of their file, and the unbroken copy passed, also on Bash 3.2.57.
- The walk passed with six more items. An item with no risk was approved with no round, by the spec agent in its step `design`. One with a risk was refused after a major, refused again on the corrected text, and approved after a clean round, with that round in the approval. One that was approved too early got the late reading, `fixes` and a second approval. One got a major on its requirements at the round of the design, and went through `fixes`, a reading of the requirements and a second approval back to `design`. The maintenance item went through `preparation`, two readings and `fixes` to `implementation`. The one with a new part and no risk went straight to `implementation`, and its board had the comparison.
- On the texts before this feature the same walk failed in eight checks: the three that look for the orchestrator's instructions, the one on the line on risks, and two on each of the maintenance items: the command of the role, and what the board shows. The other 153 passed.
- `tests/principles.test.sh`, `tests/lint.test.sh` and the packages `setup`, `cli`, `closing`, `status`, `telemetry`, `board`, `view` and `checks` passed with no change to a test.
- Growth in bytes: the plan 8,772, the spec role 1,158, the orchestrator 1,621, the reviewer 820, the implementer 965.
- With the real Walden, on a copy of a specification with three approved phases: after a correction of the requirements `walden validate` failed. After `walden reconcile` it passed, and the review of the requirements and then of the design opened again.
- Not in the prototype: `intent_test.go`, which belongs to the implementation.

## Failure Modes And Tradeoffs

- **Nobody notices a risk.** Neither the writer nor the orchestrator names it, and the command approves. Accepted by the requirements: the round 0 of the design compares with the sources again, and `R4.AC9` and `R4.AC10` bring the reading back.
- **An agent does not follow the text.** Nothing fails. The evidence here shows that the texts are there, reachable and consistent, and that the commands accept the steps. It does not show that a live model follows them, or that specifications get better.
- **The orchestrator opens the requirements of every item,** also of one without a risk. It costs the reading of one document and no step. Without it, what the writer says about its text would be compared with everything but that text, and a dependency that only the text names would pass (finding 0.35).
- **The orchestrator asks for a reading too often.** It may add a risk and never remove one, so doubt costs a round of the reviewer. The count of section 12 shows it: readings that found nothing.
- **The late reading and the answer "approved".** After a major, `factory approve` still answers "approved" at the commit of the earlier approval (`factory-commands#R8.AC13`). The orchestrator's bullet says that the last round decides. The command also looks only at the rounds on the requirements: after a major that a round on the design found in them, it approves the corrected text with no reading. The same bullet asks for that reading first.
- **An old sentence in new words.** The check knows eight sentences. A ninth wording passes it, and only a reader finds it (G4).
- **A pointer that is there and says nothing.** The check sees the name of the part, not the sentence around it. The tests of the texts hold the sentence.
- **A role that a product took without the plan.** It points at a part that is not there. It is the same for every rule that a role takes from the plan, and the merge of a product shows both files.
- **A plan where nothing is taken by default.** The second path of an open proposal does not exist there: the row says "when this plan lets agents".
- **Existing proofs.** `tests/formats.test.sh` still approves requirements while their step is open, because the command allows it and `factory-commands#R8.AC2` stays. The role no longer tells an agent to do so.
- **An interrupted correction.** A step that ends as blocked or paused keeps the text in review, and the last round 0 on the requirements keeps deciding. Assigning the reading twice makes two rounds, and the last one counts.
- **The re-opened review is not in the walk** (G2, change rejected): a stand-in of Walden with states of its own would test the stand-in. The leg ran by hand with the real Walden in the reading of these requirements: a corrected text was refused as stale, and approved after its review was opened again.

## Verification Plan

| What | Where it is observed |
| --- | --- |
| Texts that a round gives its agents, and the guides | new `internal/setup/intent_test.go`: a round made with the real `Run`, as `review_policy_test.go` does, and the files of `references/`, with literal clauses. Each clause is read where its reader reads it: a part of the section, a bullet or a step of a role, a question of the interview |
| The steps, on a board | the walk of `tests/formats.test.sh`, on the fake Core with registered workers: six more items, one for each row of "The steps of a reading" that has a specification, and two maintenance items: one with a risk, one with a new part and no risk. The commands and the line on risks come from the roles and the plan |
| Failures of the document check | new `tests/intent.test.sh`: one broken copy of the tree for each case, with the line that names the file, and the unbroken copy |
| What stays | the tests of `internal/setup`, `internal/cli`, `tests/principles.test.sh` and `tests/lint.test.sh`, unchanged |
| Sense of the texts, other wordings of the old rule | the reading of the code review, against the acceptance checks |

The Go tests take seconds, the walk about 15 seconds in all, the broken copies about 30. None needs a network, a model or a personal folder. The whole suite is no proof of a task: it runs at integration.

### Testability Matrix

Review of the drafted design. Go 1.22, Bash 3.2, Python 3.9. Footprint: the texts of the table in Architecture, `tests/lint.sh`, `tests/formats.test.sh`, `internal/cli/approve.go` (read, not changed). "Round" is a folder that the test made with the real `Run`.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | the plan and the spec role of a round | the two directions, the places, the return to the sources and the revision; the paragraph before the three phases | stated by the criterion | example | inner loop | none |
| `R1.AC2` | the plan of a round | the clause on state and scope, and who gives the state of a technology | stated by the criterion | example | inner loop | none |
| `R1.AC3` | the plan and the spec role | the three parts of a difference; the line for none | stated by the criterion | example | inner loop | G1 |
| `R1.AC4` | the plan of a round | the six rows of the table, with waiting and default and the stale name; a proof that cannot run is among the cases of an agent, and "Decisions reserved to the operator" of the same plan names no proof; no part of the section names the proofs of earlier features; the clause before the approval | the table and the check of the requirements, and findings 0.28, 0.29, 0.30 and 0.37 | example | inner loop | none |
| `R1.AC5` | the plan of a round | the clause on unread and disagreeing sources, with the exception of a revision | stated by the criterion | example | inner loop | none |
| `R1.AC6` | the reviewer role | step 1 of the critical reading | stated by the criterion | example | inner loop | none |
| `R1.AC7` | the interview and the guide for a running round | the bullet of "Writing the plan", the line of the OK, the item that joins and the row that changes | stated by the criterion | example | inner loop | none |
| `R1.AC8` | the implementer and reviewer roles | the last paragraph on maintenance items; the first pass of the review | stated by the criterion | example | inner loop | none |
| `R2.AC1` | the spec role and the plan | the source or the mark; the last row of the table | stated by the criterion | example | inner loop | none |
| `R2.AC2` | the spec role | the clause on result and means | stated by the criterion | example | inner loop | none |
| `R3.AC1` | the plan, the spec role and the implementer role; the walk runs the command of the last one | the five places, the three results, the private name; the pointer in the design step, and the one for a maintenance item with a new part and no risk; the comparison on its board | stated by the criterion | example | checkpoint | G3 |
| `R3.AC2` | the plan of a round | the four things for each option, the technologies, the one line | stated by the criterion | example | inner loop | none |
| `R3.AC3` | the plan of a round | the reasons that pass and the two that do not | stated by the criterion | example | inner loop | none |
| `R3.AC4` | the plan of a round | the two cases that ask, and the wait | stated by the criterion | example | inner loop | none |
| `R3.AC5` | the plan and the reviewer role | the definition of a new part, "owes nothing", "no finding" | stated by the criterion | example | inner loop | none |
| `R4.AC1` | the plan and the four roles; every document of the round | the nine entries in one place; four pointers | the list of the criterion | example | inner loop | none |
| `R4.AC2` | the walk closes `requirements` with the line of the plan | the board of the item; the clauses of the role and the plan | the line of the plan, and stated by the criterion | example | checkpoint | G1, G3 |
| `R4.AC3` | the walk closes `requirements` of an item with no risk | no approval in the log | stated by the criterion | example | checkpoint | G3 |
| `R4.AC4` | the orchestrator role and the plan | the clause that sends the orchestrator to the text of the requirements, the sources and the list, in both; the clause on the check: adds, never removes, does not judge | stated by the criterion | example | inner loop | none |
| `R4.AC5` | a reading with a major, the corrected text, a clean reading | the exit status of `approve` three times; the round that the approval names | stated by the criterion | example | checkpoint | G3 |
| `R4.AC6` | no reading; the spec agent approves in `design` | exit status, and an approval that names no round | stated by the criterion | example | checkpoint | G3 |
| `R4.AC7` | the plan of a round | the clause on how a reading ends | stated by the criterion | example | inner loop | none |
| `R4.AC8` | the orchestrator role and the plan | the clause on a missing reviewer | stated by the criterion | example | inner loop | none |
| `R4.AC9` | an approval, a late reading with a major, the correction, a clean reading | "approved" with no new event, a refusal, a second approval | stated by the criterion and by `factory-commands#R8.AC13` | example | checkpoint | G2, G3 |
| `R4.AC10` | the plan and the four roles; the walk finds a major on the requirements at the round of the design | the clause on a later risk in each; exit status of each step, and a second approval that names its round | stated by the criterion | example | checkpoint | G2, G3 |
| `R4.AC11` | the walk gives a maintenance item the steps of the role | exit status of each step, the proposal on the board; the clauses of two roles | stated by the criterion | example | checkpoint | G3 |
| `R5.AC1` | every document of the skill | the eight sentences are gone; the new clause in each of the nine texts | the list of the criterion | example | inner loop | G4 |
| `R5.AC2` | copies: five without a pointer, one without the list, eight with an old sentence; one unbroken | the output of the document check | file and sentence chosen by the test | example | checkpoint | none |
| `R5.AC3` | section 12 of the lessons | the row, what is counted, no claim of a gain | stated by the criterion | example | inner loop | none |

- **G1, observability, `R1.AC3` and `R4.AC2`:** without a form for "none" a test would use a text of its own. Change, in "The section of the plan": an example between backticks for each, and the walk takes the one on risks from the plan. Accepted.
- **G2, controllability, `R4.AC9` and `R4.AC10`:** the stand-in of Walden in the walk always answers "in review", so it cannot show that a corrected text needs its review opened again. Change considered, in Verification Plan: a stand-in that keeps states. Rejected: it would prove the stand-in. The clause of the spec role is tested, and the leg ran with the real Walden (Failure Modes).
- **G3, observability, `R3.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC5`, `R4.AC6`, `R4.AC9`, `R4.AC10` and `R4.AC11`:** the commands accept these steps today, so what they accept shows nothing about the feature. Change, in Verification Plan: each of these rows also has the clause of the role or the plan that tells an agent to do it. Accepted.
- **G4, oracle, `R5.AC1`:** a list of sentences cannot recognise the old rule in new words. Change considered, in "The check of the documents": a pattern on "requirements" near "approved". Rejected: true sentences match it too. The search of the tree was repeated for this design, and the code review repeats it.

Whether a clause makes sense next to the text around it is a judgment. No proof covers it: the code review reads it.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | The section of the plan ("Compare with the source"), The roles, The guides; `intent_test.go` |
| `R2` | The step "Requirements" of the spec role, the table of the plan; `intent_test.go` |
| `R3` | The section of the plan ("Reuse before building"), the spec, reviewer and implementer roles; `intent_test.go` |
| `R4` | The section of the plan ("Risks"), The roles, The steps of a reading; `intent_test.go`, the walk of `formats.test.sh` |
| `R5` | The guides, The check of the documents; `intent_test.go`, `intent.test.sh` |
| `NFR1` | The steps of a reading: no step more without a risk; "owes nothing here" in the plan |
| `NFR2` | Verification Plan: synthetic items, the fake Core, no model and no network |
| `NFR3` | Pointers and short rules in the roles, within their limits; the size of the section under Options Considered |
| `C1`, `C2`, `C3` | Standard tools of the tests only; no text depends on a CLI; Shared files and merge order gives the lines |
| `C4`, `C5`, `C6` | Shared files and merge order; "Choices" is pointed at and not copied |
| `C7` | The table of the plan, and the three points below it |
| `C8` | The examples of the plan and of the tests are synthetic |
