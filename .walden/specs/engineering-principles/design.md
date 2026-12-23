---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-22T11:01:42Z
last_modified: 2026-12-22T11:01:42Z
approved_fingerprint: sha256:4622de0c4ca2d3fbb077ef61ff47d34ef1212f75be378e70398da45bc942aaab
source_requirements_approved_at: 2026-12-22T10:25:12Z
source_requirements_fingerprint: sha256:bd571ffefacabf236d0305159101ab727db3ad303d849602a5a57fbd748b853f
---

# Feature Design

## Architecture

The change is text, one block of the repository's document check, and tests. No Go code of the product changes: `factory init` already copies every regular file under `assets/factory/` and fills in `{{FACTORY}}`.

| Part | What it holds |
| --- | --- |
| `assets/factory/skills/<name>/SKILL.md` | one principle in each folder, eleven in all, next to the seven borrowed procedures |
| one line `**Principles.**` in each working role | the entries of that role: name and trigger. This is the only place where a trigger is written |
| one rule in `assets/factory/PLAN.md`, "Rules for every agent" | what a principle may not change, and how its effect is recorded |
| `assets/factory/skills/README.md` | the origin of each text, and the names by role for the assistant |
| `references/lessons.md`, section 12, and `SKILL.md`, "Borrowed skills" | the adoption as not yet judged, and the way to the list by role |
| `tests/lint.sh` | holds the roles, the texts, the list and the origins together |

### Selection

A principle is selected when a role takes a decision that it helps with and no rule of that role already says the same.

| Role | Principle | Trigger, as the role writes it |
| --- | --- | --- |
| orchestrator | `principle-sequence-verifiable-units` | when you order items or steps that build on each other |
| orchestrator | `principle-separate-before-serializing-shared-state` | when two agents would write the same worktree, file or resource |
| spec | `architect` | when a design moves a state, an interface or a responsibility between parts |
| spec | `principle-subtract-before-you-add` | when a design adds a layer, a guard or a format next to one that exists |
| spec | `principle-make-operations-idempotent` | when a step that changes state can be interrupted or run twice |
| spec | `principle-sequence-verifiable-units` | when a task could be checked only after a later one is done |
| spec | `principle-attack-the-premise` | when you are asked what two fixes both assumed |
| implementer | `principle-laziness-protocol` | when you are about to add an abstraction, an option or a file that the task does not name |
| implementer | `principle-fix-root-causes` | when a guard, a retry or a longer timeout would make a failure stop |
| implementer | `principle-test-behavior-not-implementation` | when a test would look at an internal, or fails after a change that kept the behaviour |
| reviewer | `architect` | when a design or a change gives a state a second owner, or a task a second way to be done |
| reviewer | `principle-subtract-before-you-add` | when something new does what an existing part could do |
| reviewer | `principle-attack-the-premise` | when you are asked what two fixes both assumed |
| reviewer | `principle-fix-root-causes` | when a fix adds a guard, a retry or a longer timeout |
| reviewer | `principle-test-behavior-not-implementation` | when a test looks at an internal, or would fail after a change that keeps the behaviour |
| tester | `principle-prove-it-works` | when what you have for a step is an exit status, a log or a report, and not the result itself |
| tester | `principle-explain-the-number` | when a step reports a time, a size or a rate |

`architect` is there for spec and reviewer because the operator asked for it. `attack-the-premise` goes to the two roles that the orchestrator's "Third round" asks for the assumed sentence. The orchestrator has no entry for it, because its rule already says when to ask, and that rule does not change.

Left out, and why: `guard-the-context-window` is about sending work to subagents, and little is left without that. `build-the-lever` tells the reader that a change without a tool did not apply it, which pushes towards new harnesses. `encode-lessons-in-structure` is what the borrowed procedure `correct` already does. `experience-first` weighs product choices, which belong to the operator. `exhaust-the-design-space`, `redesign-from-first-principles` and `foundational-thinking` ask for what `architect` asks in one step. `minimize-reader-load`, `model-the-domain`, `boundary-discipline` and `type-system-discipline` are sound and have no decision here that the selected ones miss. Any of them can be added later with its entry.

### The line in a role

One paragraph, in the same form in the five roles, placed before the first section that describes the work:

> **Principles.** When one of these decisions is in front of you, read that one text before you settle it, `{{FACTORY}}/skills/<name>/SKILL.md`. PLAN.md, "Rules for every agent", says what a principle may not change and how its effect is recorded. `architect` when a design moves a state, an interface or a responsibility between parts; `principle-…` when ….

An entry is a name in code followed by "when" and the decision. Entries are separated by a semicolon and the last ends with a full stop. No other single word in code stands in that line, so a check can read it. The reviewer's line has one more sentence before its entries: "A principle named without the decision and the observation is no evidence; a missing record alone is no blocker and no major." (`R2.AC3`). The monitor has no line.

### The rule in the plan

Every agent reads the plan before its first item, so the limits and the record are written there once and not in five roles:

> **Principles.** Your role names a few short texts, each with the decision it is for. When a decision of yours matches, read that one text before you settle it. When none matches, you owe nothing, and you may still read one that helps. A principle is advice: this plan, your role, the approved specification and the rules of the repository win over it. It drops no approved test or criterion, and a question for the operator stays a question: advice to add nothing does not forbid a dependency that needs their consent. When you applied one, write in the text that ends your step: the principle, the decision, the option you took, whether the principle changed it or left it and why, and the smallest observation that supports it. No separate report. The orchestrator, which holds no step, writes it with `bin/factory note <item> --text "<the record>"`, or with `bin/factory note --text "<the record>"` when it is about no single item. When you applied none, write nothing about principles.

The record travels in texts that exist: the closing text of spec, implementer and tester, the `text` of a review round, and a note. No command, event or board section changes.

### The texts

Each text keeps its upstream name and body, loses `disable-model-invocation` as the seven procedures did, and gets a short last section "In the factory", the form that the borrowed procedures already use. That section turns the advice into something the roles that read it may do alone.

| Text | Changed in the body | What "In the factory" says |
| --- | --- | --- |
| `architect` | the slash command of the description is gone. The sentence that sent a contested design to `arena` becomes: write both shapes down with what each costs, and name the observation that would decide | spec writes the shapes under "Options Considered" and no product code, and one of them extends the part that exists, when there is one. A reviewer compares and writes a finding |
| `principle-attack-the-premise` | nothing | the one who is asked writes the sentence and the check in the closing text. The fix stays with its owner |
| `principle-sequence-verifiable-units` | nothing | the orchestrator orders hand-outs, and spec orders tasks. The dependencies in the plan stay |
| `principle-separate-before-serializing-shared-state` | nothing | the orchestrator gives each agent its own worktree, file or folder. The lock of an exclusive resource stays, because the resource exists once |
| `principle-subtract-before-you-add` | nothing | spec names in the design what is removed, and a reviewer writes a finding. No approved criterion or test goes, and a dependency that needs consent is still asked for |
| `principle-make-operations-idempotent` | nothing | spec writes the answers as failure modes, each with its proof |
| `principle-laziness-protocol` | nothing | the smallest change still meets every criterion and carries its tests |
| `principle-fix-root-causes` | nothing | the implementer fixes inside the item, and notes on the board the same fault found outside it. A reviewer puts the questions to the fix and writes findings |
| `principle-test-behavior-not-implementation` | nothing | an approved proof is not rewritten on this advice: the implementer ends the step as blocked. A reviewer makes the two edits in a clone |
| `principle-prove-it-works` | the sentence on committing the output is gone | the tester writes what it saw in the outcome, repairs nothing and commits nothing |
| `principle-explain-the-number` | nothing | a measurement runs through the lock. The tester measures what the checklist asks, and says so when a number has no explanation |

### Origin and list by role

Each text gets its row in the existing table of `assets/factory/skills/README.md`: name, upstream path, what was changed. The paragraph above that table already gives the repository, the commit, the holder, the licence and the lost front matter line for every row. `LICENSE-pstack` stays as it is. The page tells a role how to read an entry, and a last section "Principles by role" has one row for each role with names only. It says that the role is the source and that the check holds the two equal. `SKILL.md`, "Borrowed skills", gets one sentence that leads there.

`references/lessons.md`, section 12, gets one row, with its adoption date in the text above the table. Evidence of ours: none. Judged by: the recorded decisions that a principle changed, those it left as they were, and the triggers that nothing met. The setup already copies that section into the retrospective. `README.md` says "procedures and principles" where it describes the folder.

### The check

A new block at the end of `tests/lint.sh`, in Python 3.9 inside Bash 3.2 like the blocks around it, reads the five role lines, the folders of `assets/factory/skills/` and the page. It prints one line for each problem:

| Problem | Line |
| --- | --- |
| an entry names a text that is not shipped | `<role>: <name> is not shipped in assets/factory/skills/` |
| an entry has no trigger of at least three words after "when" | `<role>: <name> has no trigger` |
| a working role has no line or no entry, or the monitor has one | `<role>: <n> lines of principles`, `<role>: no principle` |
| the role and the list differ | `<role>: <name> is in the role, and not in the list of <page>`, or the reverse |
| a folder has no complete row of origin | `<name>: no row of <page> says where it comes from and what was changed` |
| a text names, in bold or in code before the word "skill", one that is not shipped | `<name>: names the skill <target>, which is not shipped` |

The two other forms of `R3.AC3`, a relative link and a path `skills/<name>/SKILL.md`, are caught by two checks that exist, whose lines give the file of the principle and the target. The origin and the reference checks cover the seven procedures too, so no second list of "what is a principle" is needed.

### Shared files and merge order

`skill-discovery`, `intent-and-reuse`, `verification-design`, `review-convergence` and `active-supervision` are expected to change the roles or `assets/factory/PLAN.md` too. This feature is merged before them. `launch-safety` and `herdr-observers` are expected to touch other sections of `PLAN.md`, `SKILL.md` or the references, so either order works. The reviewer role goes from 65 to 67 of its 68 lines: a later feature there edits a line instead of adding one. `CHANGELOG.md` is written once for the whole delivery and not by this feature.

## Options Considered

1. **Chosen: entries in the role, names in one checked list.** An agent sees its triggers without opening anything, and pays for its own entries only. The list repeats names and no rule, and a difference fails the check.
2. **One index file by role, and a pointer in each role.** A single place, and shorter roles. But an agent has to open the index to learn that a trigger matches, so it either reads the index at every item or misses the match. Against `R1.AC2` and `NFR1`.
3. **No list: the assistant searches the five roles.** The least text, and nothing can differ. The approved `R5.AC3` asks for a list whose difference fails, so this would need a revision of the requirements first. The names-only list costs five rows and keeps the approved text.
4. **All entries in the plan.** It spares the reviewer two lines, and gives every agent the triggers of the other four roles.
5. **Principles as skills of each CLI.** It needs an installation on each machine and names in the skills column, which `factory-agents#R2` owns, and pi and Claude Code find skills in different places.

## Simplicity And Elegance Review

- The first draft had a folder and an origin table of their own for principles. The existing folder, table and licence do the same, so only rows are added.
- The limits and the record are one rule in the plan instead of five copies.
- Eleven texts out of twenty-two: a principle without a decision in a role is not shipped.
- No command counts or enforces a record. The retrospective counts them by reading, for as long as the adoption is on trial.
- `copy`, `lint` and `caught` move from `tests/lint.test.sh` to `tests/lib.sh`, so that the new cases use them instead of a second copy.

A probe in a disposable clone, with all eleven texts, the five lines, the rule and the check, supports the shape. `tests/lint.sh` passed with 17 entries. Eleven broken copies failed with the lines above and two controls passed, also with Python 3.9.6 for the check itself. `tests/formats.test.sh` carried a record of each of the five roles to its board. The packages `internal/setup`, `internal/view` and `internal/checks` passed, and so did the selected tests of `internal/cli`. The start of each role grew by 446 to 863 bytes, and the plan by 992.

## Failure Modes And Tradeoffs

- **An agent does not read a principle, or records nothing.** Nothing fails, by choice: the record is owed only when a principle was applied, and the reviewer judges the decision by the usual rules. Whether the texts help is what the trial observes.
- **A name is used as an argument.** The reviewer's line gives it no weight without the decision and the observation.
- **A trigger is well formed and useless.** The check sees that it has words, not that the role takes that decision. The selection table above is what the code review reads it against.
- **The line is reworded and the check reads nothing.** A role without the line or without an entry fails, so the check cannot pass on an empty reading.
- **Advice read as a rule.** The plan states the order, and each text says in its last section what its readers may do. `fix-root-causes` and `subtract-before-you-add` speak of changing code, and a reviewer reads them too: that section is what keeps `R3.AC2` true.
- **A product factory that already exists.** It keeps its roles and plan until its usual merge. When a person takes the roles and not the plan, the role points to a rule that is not there. The merge shows both files, and nothing detects a partial choice. Accepted: it is the same for every rule that a role takes from the plan.
- **Longer lines.** Entries are kept in one line because the limit counts lines. The limit does not see the growth in bytes, so the numbers of the probe are given above.
- **Existing proofs that read these files.** `tests/lint.sh` and `tests/formats.test.sh` are proofs of several approved features. `slim-review` and the hand-off instructions have Go tests on the roles and the plan. All of them passed on the probe. `tests/lint.test.sh` passed in a second probe, with the helpers moved to `tests/lib.sh`. No approved proof changes its text or its expected line.

## Verification Plan

| What | Where it is observed |
| --- | --- |
| Text that a round gives its agents | new tests in `internal/setup/principles_test.go`. They make a round with the real `Run`, as `review_policy_test.go` does, and read the files of the round, with literal clauses as the oracle |
| Failures of the document check | new `tests/principles.test.sh`: it breaks one copy of the tree for each case and expects the line that names the role or the text. The unbroken copy and a copy with shipped references pass |
| Records on a board | the walk of `tests/formats.test.sh`, which already closes a step from each registered worker on the fake Core. The commands come from the roles and the plan, the record is a literal of the test |
| Texts against upstream, sense of the triggers, `R3.AC2` beyond its known phrases | the reading of the code review, with a copy of the upstream texts at the commit of `C4` |

The Go tests take under one second, `tests/principles.test.sh` about 15 seconds, `tests/formats.test.sh` about 10. None needs a network, a model or a personal session. The whole suite, `tests/lint.test.sh` included, runs before the item is ready and at integration, and is not the proof of a task.

None of this shows that a live agent follows the instruction or decides better.

### Testability Matrix

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | a new round; each role file | the line and entries of the five roles, none for the monitor | stated by the criterion; `architect` for spec and reviewer | example | inner loop | G1 |
| `R1.AC2` | each entry put into the path of its line | a non-empty file inside the round, with that name | the name in the entry | example | inner loop | none |
| `R1.AC3` | every document of the round outside `skills/` | the lines that name a principle, and the optional clause | only the role lines and the plan rule may name one | example | inner loop | none |
| `R1.AC4` | copies with an unknown name, with a trigger removed, with no line | output of the document check | role and entry chosen by the test | example | checkpoint | G2 |
| `R2.AC1` | four workers close their step with a record | the item board, and `show --step test` | literal record of the test, and the five parts in the plan rule | example | checkpoint | G3 |
| `R2.AC2` | the plan rule; closings without a record in the same walk | the clause; exit status 0 | stated by the criterion | example | checkpoint | none |
| `R2.AC3` | the reviewer role of a round | the sentence on evidence and severity | stated by the criterion | example | inner loop | none |
| `R2.AC4` | the orchestrator notes twice while spec holds the step | the item board and the status board | literal records, two different ones | example | checkpoint | G4 |
| `R3.AC1` | the plan rule of a round | the order, and the two examples | stated by the criterion | example | inner loop | none |
| `R3.AC2` | the shipped texts of a round | no known upstream phrase that asks for more than one agent; the section "In the factory" of each | phrases taken from upstream, and the clause for each text | example | inner loop | G5 |
| `R3.AC3` | copies with a link, a path, a name in bold and a name in code, four missing names | output of the document check | the text and the missing name chosen by the test | example | checkpoint | none |
| `R4.AC1` | the page of a round | a row for each text, and commit, holder and licence above the table | values stated in `C4` and in the licence | example | inner loop | G6 |
| `R4.AC2` | a new round, read alone | texts, page and full licence in the round folder | the literal clauses of the MIT text and its copyright line | example | inner loop | none |
| `R4.AC3` | a copy with one row removed | output of the document check | the name chosen by the test | example | checkpoint | none |
| `R5.AC1` | section 12 of the lessons | the row, its measure, no claim of a gain | stated by the criterion | example | inner loop | none |
| `R5.AC2` | the assistant's guide, then the page | the link, and a row for each working role | stated by the criterion | example | inner loop | none |
| `R5.AC3` | copies with an entry only in the role, and only in the list | output of the document check | role and entry chosen by the test | example | checkpoint | none |

- **G1, oracle, `R1.AC1`:** that a trigger describes a decision of the role is a judgment. Change: the selection table of the design is what the code review compares with. Accepted.
- **G2, controllability, `R1.AC4`:** the helpers that break a copy are private to `tests/lint.test.sh`. Change: move `copy`, `lint` and `caught` to `tests/lib.sh`. It also serves `R3.AC3`, `R4.AC3` and `R5.AC3`. Accepted.
- **G3, observability, `R2.AC1`:** in the walk the implementer's blocked, paused and closing commands share one record file, so a record on the board could come from the wrong one. Change: the closing command gets a file of its own. Accepted.
- **G4, controllability, `R2.AC4`:** no document gives the orchestrator a command for the record. Change: the plan rule names both forms of `bin/factory note`, and the test takes them from there. Accepted.
- **G5, oracle, `R3.AC2`:** a list of phrases cannot recognise a new wording of the same request. Change considered: a longer list in `tests/lint.sh`. Rejected: words such as "install" and "agent" are right in other sentences. The code review reads the eleven texts.
- **G6, oracle, `R4.AC1`:** whether a row covers every difference needs the upstream texts, as `NFR2` says. No proof covers that part. Change: the code review makes the comparison and records it. Accepted.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | The line in a role, Selection, The check; `principles_test.go`, `principles.test.sh` |
| `R2` | The rule in the plan, the reviewer's sentence; `principles_test.go`, the walk of `formats.test.sh` |
| `R3` | The rule in the plan, The texts, The check; `principles_test.go`, `principles.test.sh`, reading |
| `R4` | Origin and list by role, The check; `principles_test.go`, `principles.test.sh`, reading |
| `R5` | Origin and list by role, The check; `principles_test.go`, `principles.test.sh` |
| `NFR1` | One line in each role within the limits that `tests/lint.sh` holds; no text of a principle in a role or in the plan |
| `NFR2` | Verification Plan: every proof is offline, and G6 is the one exception |
| `NFR3` | The writing rules of the repository, read in the code review |
| `C1`, `C2`, `C3` | Standard tools only, paths instead of CLI skills, limits unchanged |
| `C4`, `C5` | The origin table; Shared files and merge order |
