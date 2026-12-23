---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-23T04:08:39Z
last_modified: 2026-12-23T04:08:39Z
approved_fingerprint: sha256:afea927d2eee06a5e437ab0d354cf832c3f881063a4759902a7105bd6313415e
source_requirements_approved_at: 2026-12-23T00:20:03Z
source_requirements_fingerprint: sha256:318fb0c89ad876fd12056da358828442bac223eebc5dae9198a08406cf871f01
---

# Feature Design

## Architecture

One text says what a defect that comes back is, what a diagnosis is, who may give one, when it has failed and when a repeat is over. It is a new part of the plan, "When a defect comes back". Four roles hold what only they do about it, and point there. The binary does two small things: it reads the form at the start of a title, to refuse an unknown id and to show the open repeats. No command, step, event, field, gate or board section is added.

| Part | What changes |
| --- | --- |
| `assets/factory/PLAN.md` | the new part, before "Dependent items", and one sentence in each of the two passages on `reproduction` |
| roles of orchestrator, reviewer, spec and implementer | what each does; the trigger of `principle-attack-the-premise` |
| new `internal/round/repeats.go` | the four forms, the reading of a title, the open repeats of an item |
| `internal/status/status.go` | one attention line for each item with an open repeat |
| `internal/cli/review.go` | one refusal of `review submit` |
| `skills/principle-attack-the-premise/SKILL.md` ("In the factory"), `skills/README.md` | one failed correction is enough here; the origin row and the list by role |
| `assets/factory/board/_ITEM.md`, `references/running.md`, `references/lessons.md` | the other texts that hold the old rule or its limits |

### The part of the plan

This is the whole text:

````markdown
### When a defect comes back

- **A repeat** is a finding that stands in one of three relations to an earlier finding of the same item, whatever the phase, the severity and the state of that one. *Still open:* the correction left the defect, a part of it, or another case of the same gap that was there all along, seen before or not. *Returned:* the defect was corrected and is there again. *Made by its correction:* correcting the earlier finding put the new defect in. The same file is not enough. The same kind of mistake in another place counts when one search, list or table would have shown both. A finding that nobody has tried to correct since an earlier round is *not corrected yet*: it stays what it was, a repeat or none. The **chain** is the repeat, the finding that it names, the one which that names, and so on.
- **Each repeat needs a diagnosis before the next correction of its chain,** also the first one, and also a minor. The diagnosis says which assumption the failed correction rests on, or all of them when several failed. It gives a check that would come out differently if the assumption were false, and the result of that check: "the fix assumed that every amount is in the same currency; with one amount in another currency the total should differ from the expected one; it does". When there is no such assumption, because a place was just missed, it says so and gives the search, list or table that shows every such place, and what it shows now. "The fix did not work" is no diagnosis, and neither is an explanation that already failed in the chain.
- **Who may diagnose:** an agent that corrected nothing in the chain, unless the latest diagnosis there is a failed one of its own. A reviewer whose own proposal failed may: it says so, and gives the observation that its diagnosis rests on. The author of a correction can be asked for facts, and its explanation is no diagnosis. Whoever diagnoses changes no file of the item.
- **Whether a diagnosis has failed** is decided in this order:
  1. **An objection comes first.** An owner of the correction that finds the diagnosis wrong says so with an observation, and corrects nothing on that chain. Another agent that may diagnose says whether the observation holds, or the one that gave the diagnosis when there is no other. When it holds, the diagnosis has failed, also while its check still shows the defect, and a new one is needed. When it does not hold, the diagnosis stands and the correction follows it: the word of the owner alone removes nothing.
  2. **Then the corrected work,** when no objection held. While the check or the search still shows the defect, the correction is not finished and the diagnosis has not failed. It has not failed either when the correction brought another defect in: that one is a repeat with a diagnosis of its own. When the same defect is still open or has returned, a diagnosis that gave a search has failed once the search shows no place any more. One that gave a check of one case, which now passes, has failed unless the round shows a place where its assumption still stands.
- **The same explanation again** is a diagnosis only while it has not failed, and only with the search, list or table that shows every place where its assumption still stands, and what it shows now.
- **A repeat is over** only when a later round of a reviewer closes it and does not carry it on, or when it is left. A blocker or a major is left only on an answer of the operator that names what stays broken, and a minor as any other. These do not end it: the number of rounds, the time spent, a diagnosis, the word of the author, an answer that does not come.
````

The order in the fourth point settles what the requirements leave open between two sentences: a diagnosis whose check still shows the defect has not failed, and an objection that holds makes a diagnosis fail. `R3.AC5` governs. The objection is decided first and before any correction, and only without one that holds does the corrected work decide.

| Case | Decided by | Result |
| --- | --- | --- |
| The owner objects, another agent finds that the observation holds, and the check still shows the original defect, because nothing was corrected | 1 | failed. A new diagnosis is needed, and not from the one that gave this one |
| The owner objects, and the observation does not hold | 1 | it stands, and the correction follows it |
| No objection. After the correction the check still shows the defect | 2 | not failed. The correction is not finished and is not handed in |
| No objection. The check passes, and the correction brought in a crash elsewhere | 2 | not failed. The crash is `made by its correction`, with a diagnosis of its own |
| No objection. A check of one case passes, and the round shows another place where the assumption stands | 2 | not failed. It can be given again, with the search for all such places |
| The same, and the round shows no such place | 2 | failed |
| The search shows no place any more, and the defect is there | 2 | failed |
| A new defect in the same file, which no search of the chain would have shown | neither | no repeat. It says nothing about the diagnosis |

Whether an agent may diagnose does not depend on who proposed a correction, only on who made one and on whose diagnosis failed last. A reviewer that proposed the failed correction says so and gives its observation. For a disputed diagnosis another reviewer or implementer that may diagnose comes before its author.

### The roles

The orchestrator role loses the point "Third round" and gets these two in its place:

````markdown
- **A defect that comes back** (PLAN.md, "When a defect comes back"): from the first repeat, a minor too and also after a clean round, hand out no correction for its chain before its diagnosis is on the board. The reviewer gives the diagnosis with the round. When it did not, when you see a repeat that the round does not name, or when a third or later failing round in a row says neither why its findings have nothing in common nor what the corrections assumed, get that first. Never cancel a repeat that the round names. A repeated blocker or major holds back the other findings of its round too, because an item has one open step. A repeated minor or nit holds back only its own correction, and not the other findings, an approval, the next step or readiness. Leave a repeated blocker or major only with `bin/factory finding leave <item> <id> --reason "<why>" --question <n>`, once the operator has answered that question and it names what stays broken: a default that nobody answered is no answer. While an item waits, go on with the work that does not depend on it, and hold no round for it. Log one signal for each loop.
- **Who gives the diagnosis:** the reviewer of the round gives it with the round. Ask that reviewer for what the round left out, with a step `reproduction` on the item. When it cannot, or may not diagnose the chain, assign that step to another reviewer that may, or else to an implementer that may, also one of another item. Name in `--text` the chain, its corrections and the diagnoses that failed. Then assign `fixes` to the owner of the correction. When the owner ends as blocked because it finds the diagnosis wrong, assign `reproduction` to another reviewer or implementer that may diagnose, to say whether the observation holds, and to the one that gave the diagnosis only when there is no other. Wait for an agent that is only busy. When no reviewer and no implementer may diagnose, or none of them has more to say than an explanation that failed, hand out no correction and ask the assistant how the item goes on. The question names the chain, the diagnoses that failed and the options: another approach within the approved text and the plan, or a question to the operator, the only one that can offer to move the disputed part to an item of its own. The answer takes the place of the missing diagnosis. When a diagnosis shows that an approved text is wrong, send the item back to the earliest phase that holds the wrong sentence, for a new reading and a new approval. A premise that the operator decided becomes a question to the operator.
````

Its point "Reproduction" keeps every clause, and after "Ordinary reproduce-first product items go to specification." gets: "A diagnosis on a product item follows "Who gives the diagnosis" below, code included."

The reviewer role, in "Handing in a round", no longer calls an uncorrected finding `still open`. The sentence on `closes` ends "a blocker or a major that is still there goes in `closes` and again in `findings`, or the round reads as clean." A paragraph follows:

````markdown
**A finding that goes back to an earlier one** of the item starts its title with one of these forms, whatever its severity, and then says the defect (PLAN.md, "When a defect comes back"): `still open: 1.1`, `returned: 1.1` or `made by its correction: 1.1` for a repeat, and `not corrected yet: 1.1` when nobody has tried to correct it since. A minor or a nit that is still there after its correction goes in `closes` and again in `findings` too: under its old id it does not read as a repeat. With several earlier ones, name the latest in the form and the others in `detail`. The command refuses an id that the item does not have. In the `text` of a round that follows a correction say which findings are repeats, or "no repeat". When your round is the third failing one in a row, or a later one, say also why the findings have nothing in common, or what the corrections assumed. Give the diagnosis of each repeat in the same round, or say why you cannot. Say when your own proposal failed. When the chain has a diagnosis already, say whether it failed, with the result of its check on the corrected work and, when that passes and the assumption still stands, the place where it does. When you give a repeat a lower severity than the finding that it names, say what was observed to change.
````

In "Code review", the paragraph on a follow-up says who leaves a finding without asking anybody, and the reviewer may run that command (`factory-commands#R2.AC9`). As it stands it allows what `R4.AC2` forbids. Its last sentence becomes:

````markdown
One that its owner and you agree to leave, unless it is a repeated blocker or major (PLAN.md, "When a defect comes back"): `bin/factory finding leave <item> <id> --reason "<why>"`.
````

The words before the comma stay, because `TestSlimReviewDepth` holds them. The role has 67 of its 68 lines. The two lines of the paragraph are won by joining the line "When you are told to hold" to the paragraph before it, with its words unchanged. "Reproductions and measurements" gets, before "Investigate only, change nothing.": "A diagnosis, or whether the observation of an objection holds (PLAN.md, "When a defect comes back"), is such a step on any item, and its record is the answer." The rule to run many times a proof that was fixed twice stays.

The spec and the implementer role get the same text, where each says what to do with a round that sends work back:

````markdown
When a finding that you correct is a repeat (PLAN.md, "When a defect comes back"), start from its diagnosis. Run the check or the search of the diagnosis on the corrected work, and write its result in the text that closes the step: a correction with which it still shows the defect is not finished, and you do not hand it in. When you find the diagnosis wrong, correct nothing on that chain and run `bin/factory blocked <item> --reason "the diagnosis of <id> is wrong" --file <your observation>`.
````

The implementer role says about `reproduction` what the reviewer role says, and that the item can be one that is not its own. Its heading becomes "Reproduction (reproduce-first items, and diagnoses)".

`principle-attack-the-premise` is read at these moments. `TestPrinciplesR1AC3`, the proof of `engineering-principles#R1.AC3`, allows no other line of a role or of the plan to name a principle, so the trigger is the only way to the text.

| Role | Trigger |
| --- | --- |
| reviewer | when a finding is a repeat, or when you are asked for a diagnosis |
| implementer, new entry | when you are asked for a diagnosis, or doubt the one that your correction starts from |
| spec | when you doubt the diagnosis that your correction starts from |

The spec writer is not asked for a diagnosis (`R3.AC3` names reviewers and implementers), and keeps the entry for its objection. The plan says what makes an explanation count, whoever gives it. Whom to ask, and when nobody is left, is in the orchestrator's point, which names the two roles: every team has a spec writer, so "nobody may diagnose" would never come true.

### The hand-offs

Nothing new: a diagnosis is a step `reproduction`, and an objection is a step `fixes` that ends as blocked. A run on today's binary, in a scratch round with the fake Core, a second reviewer and three items, accepted each of these:

| Hand-off | Item afterwards |
| --- | --- |
| `reproduction` to a second reviewer after two rounds on code, and its `done` | phase `reproduction`, nobody holds it |
| `fixes` to the implementer, `blocked` with an observation, `reproduction` to a reviewer, `fixes` again | phase `implementation` |
| `reproduction` to an implementer that has an open step on another item, after two rounds 0 | the other step stays open |
| `fixes` to the spec agent after that | phase `spec`, as after any round 0 |

`finding leave --question 1` was accepted with question 1 unanswered. The requirements keep that, so `R4.AC2` stays a rule for the two roles that may run the command: the orchestrator gets the answer and leaves the finding, and the reviewer does not leave a repeated blocker or major by agreement.

### The code

`internal/round/repeats.go` has the only copy of the forms in Go:

```go
type Relation string // "still open", "returned", "made by its correction", "not corrected yet"

// GoesBack reads the form at the start of a title. The id is what stands where
// the form needs one, whatever it is, and "" when nothing does.
func GoesBack(title string) (relation Relation, id string, ok bool)

type Repeat struct {
	ID       string
	Relation Relation
	Of       string
}

// OpenRepeats gives the open repeats of an item, in the order of the log.
func OpenRepeats(it *board.Item) []Repeat
```

- **The form.** Leading spaces and the case of the words do not matter: a capital letter must not hide a repeat. Backticks and asterisks are taken out before the reading, because the role shows the forms between backticks: `` `still open: 1.1` the total `` and `**still open:** 1.1` read as `still open: 1.1`. The id is the text after the colon up to the next space or colon, without punctuation at its end. So `still open: 0.18: a table` and `returned: 0.3, the date` are read. A title that has the words further on, or without the colon, has no form.
- **The open repeats.** One pass over the findings of the item. An id counts only when an earlier finding has it. A finding with `not corrected yet` takes the relation and the id of the repeat that it carries on, also through several such findings, and is none when what it carries on is none. The chain cannot have a circle, because each step goes back in the list.
- **The line.** `A: open findings go back to an earlier one: 2.1 (still open: 1.1), 3.2 (returned: 1.4)`. It uses the words of the forms, states a fact that is also true of an old log, holds no title and gives no order. `status` adds it for each item that is not delivered or dropped, before the line on failing rounds, which keeps its words, its count and its limit to open items. The text, the JSON, the page and the export take it from the same list as every other line.
- **The refusal.** `factory review submit: findings[0].title: after "still open:" stands "9.9", which is not the id of an earlier finding of A`, then `next: factory show A`, which lists the closed and left findings too. What stands there is cut at 40 characters, and an empty place is called "nothing". The check runs in the command, after the ones that exist, so their messages do not change. It is not in the checks of the log, which would refuse a log that exists. Findings are never removed from a log, so the state that the command has read is enough, also when another event is written meanwhile. A round of the integration has no item and is not checked.

### The other texts

- **The two passages of the plan.** "Kinds" says that a product item is never repurposed. It gets: "The diagnosis of a defect that comes back repurposes nothing: it is a step `reproduction` on the product item, which then goes back to the owner of the correction, code included." "Item cycle", point 2, says that a diagnosis goes to an agent that may give it, and then the same. Every clause that `slim-review` holds there stays.
- **The text on attacking the premise.** Its upstream part starts at two failed fixes and stays. "In the factory" starts: "Here one failed correction is enough. Each defect that comes back needs the sentence and the check, or the search when a place was just missed, as PLAN.md, "When a defect comes back", says." The fix still stays with its owner.
- **`references/running.md`.** The search of `R5.AC1` found one more copy of the old rule here, in the table of what the assistant does about a line of `status`: it asks what "the fixes assume" after three failing rounds, also when the findings have nothing in common. The row is corrected. Two rows are new: for the new line, and for the question of `R3.AC4`, which only the assistant answers.
- **`references/lessons.md`.** Section 3 keeps the history and says that a rule that counts nothing has taken the place of the count. Section 12 gets the row of `R5.AC3`, whose source is "not from pstack: a decision of 2026-12-22". Its introduction names the rows that do not come from pstack, so after "The row on how an item is proven, added later, does not either." it gets "Nor does the row on a defect that comes back." The sentence "One row does not come from pstack: its second column says so." stays, because `TestIntentR5AC3` holds it. Besides the list of `R5.AC3` the row has the retrospective count the titles that hold the id of an earlier finding and none of the forms.
- **`assets/factory/board/_ITEM.md`.** Its section "Reproduction" was "Only for reproduce-first items".

A search for the words of the old rule ("two fixes", "third fix", "third round", "same proof") does not find a text that goes against the new one in other words: the reviewer's sentence on leaving has none of them. So the search of `R5.AC1` also goes by what the rule decides, over the plan, the board template, the roles, the references, `SKILL.md` and `README.md`:

| What the rule decides | Searched for | What stands there |
| --- | --- | --- |
| who leaves a finding | `finding leave`, `agree to leave` | the orchestrator's first point (new); the reviewer's sentence (changed); `board/_ITEM.md`, which says only that a finding can be left (fits) |
| which finding is raised again | `closes`, `carry` | the reviewer's sentence on `closes` and its paragraph (changed, with minors and nits); its sentence on a follow-up and the orchestrator's point on code review, which speak of blockers and majors and which the paragraph completes |
| who hands out a correction | the step `fixes` | "Item cycle" of the plan, the orchestrator's points on round 0 and on code review, `README.md`: general, and the new point stands right after them |
| who diagnoses | `reproduction` | the passages of the plan, the roles and `board/_ITEM.md` that this design changes. Elsewhere the word names a phase, or a question of the setup (fits) |

### Shared files and merge order

| Item | Files that both change | Order |
| --- | --- | --- |
| `engineering-principles`, `skill-discovery`, `intent-and-reuse`, `verification-design` | the plan, the roles, `skills/README.md`, `references/lessons.md`, `references/running.md` | merged into this branch before the design |
| `herdr-observers` | `internal/status/status.go`, the orchestrator role, `references/running.md` | that item first. It is approved and being built, and neither needs the other. Whichever is second takes both hunks |
| `launch-safety` | `assets/factory/PLAN.md`, `references/running.md`; other files of `internal/round` and `internal/status` | that item first, as its design says. Other sections, so the same holds |
| `factory-health` | `references/running.md`, `references/lessons.md`, perhaps `internal/status` and the orchestrator role | this item first. `OpenRepeats` is there for it to use |
| `active-supervision` | `references/lessons.md`, the plan, perhaps the orchestrator role | this item first |

The orchestrator role has 76 of its 80 lines after this item, so the items after it and `herdr-observers` share four. `tests/lint.sh`, `tests/formats.test.sh` and `tests/lib.sh`, which several items change, stay as they are. `CHANGELOG.md` is written at the delivery.

## Options Considered

**Where the rule stands.**

1. **Chosen: a part of the plan.** The orchestrator, the reviewer and both owners of corrections need the same words, and `R4.AC1` speaks to every role. All of them read the plan before their first item. It costs 3,656 bytes in the plan for everybody, the tester included.
2. **The text on attacking the premise,** which is read only when its trigger is met. Cheaper to carry. But the orchestrator has no entry there, and an owner needs the rule on the check also when it doubts nothing. `verification-design` chose a text of its own over the plan because few roles needed its rules and seldom. Here the orchestrator needs them after every round.
3. **The rules in each role.** Four copies of definitions that took four readings to settle, in roles that have almost no line left.

What would decide between 1 and 2: a round in which agents that never meet a repeat are slowed by the longer plan.

**How the relation is recorded.** The form in the title is what the requirements chose for this iteration, and it works in logs that exist. A field of the event would be stricter, and would need a new version of the round file, of the board and of the readers. `GoesBack` is the one place that would change.

**What holds the forms and the roles together (`R5.AC2`).** A Go test that takes the forms out of the reviewer role and gives them to `GoesBack`, and looks for the part of the rule in each role. The alternative is a block in `tests/lint.sh`, as `intent-and-reuse` has for its risks. It would have to read the forms out of Go source, which is a second reader that can disagree with the real one, and each of its broken copies runs the whole lint. `go test ./...` is among the repository's checks and runs in its CI. An implementer who runs only the lint does not see the failure before that.

**A step `diagnosis`.** It would count these steps apart by itself. It needs a new phase in the log, the board, the reports and the telemetry, for something that `reproduction` already does. `R5.AC3` says how to count them.

## Simplicity And Elegance Review

- One text, one reader of the forms, one new line and one refusal. The hand-offs, the principle, the question to the assistant and `finding leave` exist.
- Removed: the point "Third round", its count, the offer to ask the author, and its second condition, "or two fixes failed the same proof". That one held also with no finding. The new rule starts from a finding, so an owner whose own attempts fail the same proof before a round is no longer stopped by it. Little is lost: in the log of one round each of the 57 assignments of `fixes` answered an open finding.
- The definitions stand once. A role says what its own agent does.
- The Go tests use the helpers of `internal/setup`, `internal/status` and `internal/cli`. The end-to-end script uses `tests/lib.sh`, which has nothing to act as the agents of a round. What does that, the rows of the team, the binding of each worker and `as`, stands in `tests/formats.test.sh`. The new script gets its own copy, about 25 lines, since `lib.sh` stays as it is.
- Left out: a refusal of a correction or of a merge request, a check that a diagnosis exists, a note of `review submit` on a title that holds an earlier id and none of the forms. The first is out of scope. The second would judge a text that only its reader can judge. The note would state a fact, but it would come too late: a round that is written cannot be changed, and before the write only a refusal stops it, which `R1.AC3` excludes for such a title. A line of `status` is excluded by `R2.AC2`. The orchestrator, who reads the round, asks for what it does not name.

A throwaway prototype in a clone supports the shape: all the texts above and the code. With no change to a test, these passed: `tests/lint.sh` (67 checks); `internal/round`, `status`, `setup`, `view`, `web`, `board`, `cli`, `wait`, `metrics`, `rework` and `telemetry`; `tests/formats.test.sh`, `principles`, `intent`, `verification` and `slim-review`, whose fixed input has findings titled `still open: 1.1`. The new tests are not in it, but for a few cases of the reading, the list, the refusal and the lines on leaving a finding. After the first reading of this design its corrections went into the prototype, and what reads them ran again: lint, `formats`, `principles`, `intent` and `verification`, `internal/round`, `status`, `setup` and `board`, and the tests of `internal/cli` on `review submit` and `finding leave`. With the old sentence of the reviewer the test on leaving fails.

## Failure Modes And Tradeoffs

- **Nobody recognises a repeat, or a reviewer words it freely.** No line and no refusal. This is not rare in the only evidence there is. In the log of one round, up to the first hand-off of this design, 16 of 347 titles hold the id of an earlier finding of their item (two numbers with a dot, known before that round). Six start with `still open:` and that id. Ten say it in other words, such as "What is left of 0.30" and "Made by the correction of 0.16". Five of the ten are majors, and one of the ten states no relation. Most had no form to use, so this is no rate for the new role, and the row of `R5.AC3` has it counted. The role now shows the form, the orchestrator asks when it sees one, and the line on failing rounds stays. For minors there is no net.
- **A title that starts with "Returned:" and means something else** is refused, and the message shows why. The reviewer rewords it. The cost is one more try, and silence would cost a hidden repeat.
- **An agent does not follow the text.** The evidence here shows that the text is there, whole, in this order, and that the commands accept what it asks. It does not show what a live model does (`NFR2`).
- **An objection stops a correction that was right.** It costs one step of another agent. An observation is needed, and the word of the owner alone removes nothing.
- **A small team has nobody left** after one failed diagnosis of its reviewer on code. The assistant is asked. That is intended, and it is a wait.
- **A `reproduction` on an item that is already `ready` voids its merge request,** as today. A repeated minor on such an item is left, or is diagnosed after the item was taken back for its correction.
- **An old log.** `still open` can stand there for a finding that nobody had corrected. The line is true of both. A title that names a finding of its own round, which the command now makes impossible, would give a line.
- **An existing round, or a plan made from a custom template without the new part.** The roles of a new round point to a part that such a plan does not have, as they already do for "Risks". Existing rounds keep their files.
- **The plan grows** for everybody. See "Options Considered".

## Verification Plan

Each new Go test has the feature and the criterion in its name, such as `TestRepeatsR3AC5Order`, and its proof matches the line that reports it as passed. Expected values are written by hand from the requirements.

- **Texts** (`internal/setup/repeats_test.go`). A new round from `init` is read, as its agents read it. A point with a limit is compared with its whole line, so a sentence next to it cannot say the opposite. For the order of `R3.AC5` the test reads the two numbered points, each whole and in this place, and gives each case of the table above to the point and the clause that decide it. Exchanged points, or "also while its check still shows the defect" taken out, must fail it. For `R4.AC1` and `R4.AC2` it takes every line of the shipped texts that has `finding leave` or `agree to leave` and compares each, whole, with a list of three written by hand: a fourth line, or the reviewer's sentence without its exception, must fail it.
- **Reading and line** (`internal/round/repeats_test.go`, `internal/status/repeats_test.go`). Logs written by hand, and the text and the JSON of `status` that come out.
- **Refusal** (`internal/cli/repeats_test.go`). The command in the process, with the bytes of the log before and after.
- **End to end** (`tests/repeats.test.sh`). The built binary in a scratch round with the fake Core of `tests/lib.sh`, no network. It takes the forms from the installed reviewer role and fills them in. It reads exit status, output and the JSON of `status` with the shell and Python's JSON reader, and walks the hand-offs of the table above.
- **What exists.** The proofs of `slim-review`, `engineering-principles`, `intent-and-reuse`, `verification-design`, `factory-status` and `factory-commands` that read the changed files run unchanged.

Heavy runs need one build and one scratch round at a time.

### Testability Matrix

Mode: review of the drafted design. Language: Go 1.22 with the standard library, Bash 3.2 and Python 3.9 for the script. Footprint: `internal/round/repeats.go` (new), `internal/round/helpers.go`, `internal/status/status.go`, `internal/cli/review.go`, `internal/board/state.go`, the plan, the four roles, `skills/principle-attack-the-premise/SKILL.md`, `skills/README.md`, `references/running.md`, `references/lessons.md`.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | a new round; the forms of its reviewer role on the five findings of the check, also between backticks and asterisks | the role's paragraph, with its sentence on a minor that is still there after its correction; what `GoesBack` returns | values of the criterion | example | inner loop | none |
| `R1.AC2` | a new round | the paragraph's sentences on "no repeat" and on three failing rounds; the orchestrator's sentence that asks | the criterion's words | example | inner loop | none |
| `R1.AC3` | `review submit` with `9.9`, the id of the same round, no id, each form; then a right id, a closed one, a left one, `9.9` further on, and a round of the integration | exit status, message, bytes of the log | values of the criterion | example, and end-to-end: only the built command shows what a reviewer gets | inner loop, checkpoint | none |
| `R2.AC1` | logs with each relation, a minor, a carried repeat, a title of 60,000 bytes; `assigned` events; an open, a held and a closed round | the line in text and JSON | lines written by hand | example, and end-to-end for the built command | inner loop, checkpoint | none |
| `R2.AC2` | logs with one failing round, two unrelated ones, a carried first finding; one with a repeat, before and after the round that closes it | the attention list | the line before that round, and no such line after it or in the other logs. Today's code shows none before it, so the proof fails there | example | inner loop | none |
| `R2.AC3` | `merge request` with an open repeat; an `integrated`, a `delivered` and a dropped item | the attention list before and after | the criterion's cases | example, and end-to-end: `ready` comes from the real command | inner loop, checkpoint | none |
| `R2.AC4` | an old log with `still open: 1.1 x`, `still open: 1.1: x`, an unknown id | the line, exit status, the files before and after | lines written by hand; unchanged bytes | example | inner loop | none |
| `R3.AC1` | a new round | the reviewer's paragraph; the plan's point on the diagnosis | the criterion's words and examples | example | inner loop | none |
| `R3.AC2` | a new round | the orchestrator's first point, whole | the criterion's cases | example | inner loop | none |
| `R3.AC3` | a new round; `reproduction` to a second reviewer and to an implementer of another item, then `fixes` | the plan's point on who may, whole; the orchestrator's second point; exit status, holder and phase in `status --json` | the criterion's cases | example, and end-to-end: only the commands show that they accept it | inner loop, checkpoint | none |
| `R3.AC4` | a new round | the orchestrator's second point, with "no reviewer and no implementer"; the row of `running.md` | the condition and the options that the criterion lists | example | inner loop | none |
| `R3.AC5` | a new round; the eight cases of the order; `blocked` on `fixes`, `reproduction`, `fixes` | the two numbered points, in place; the owners' text in both roles; exit status and phase | the table of cases, written from the requirements | example, and end-to-end for the hand-off of an objection | inner loop, checkpoint | none |
| `R3.AC6` | a new round | the orchestrator's sentences on an approved text and on a premise of the operator | the criterion's words | example | inner loop | none |
| `R4.AC1` | a new round | the plan's last point, whole; every line that says who leaves a finding, whole; the reviewer's sentence on a lower severity | the criterion's list; the three lines written by hand | example | inner loop | none |
| `R4.AC2` | a new round; `finding leave` with an answered question | the sentence with its command; exit status, and the line of `status` that goes | the criterion's words | example, and end-to-end for the command of the role | inner loop, checkpoint | none |
| `R4.AC3` | a new round | the orchestrator's sentence on other work | the criterion's words | example | inner loop | none |
| `R5.AC1` | every Markdown file of a new round, the references, `SKILL.md` and `README.md` | the sentences of the old rule, and the new ones where the criterion places them | a list of old sentences from the base; the base itself must fail | example | inner loop | none |
| `R5.AC2` | copies of the plan and the roles, each broken in one way: four forms, four roles | the problems that the check returns, with the file | one problem for each copy, none for the unbroken one | example | inner loop | none |
| `R5.AC3` | the lessons | the row of section 12, and the introduction that names the rows not from pstack | the criterion's list; the row's source agrees with the introduction; no claim of a gain | example | inner loop | none |

No gap and no unverifiable criterion, so no seam is proposed. Nothing here depends on a clock, on chance or on the order of two processes. For the criteria that direct a role, the proof covers the text and the commands that it names (`NFR2`).

No characterization is needed first: `TestStatus_R6_AC3_FailingReviewStreak`, `TestCommands_R6_AC1_PrintsTheIds` to `TestCommands_R6_AC6_LeaveAFinding` and `TestSlimReviewDiagnostics` already hold what stays next to each change. `git grep` over the tests found them.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | the reviewer role's paragraph and `GoesBack`; the refusal in `review submit`. Tests of texts, reading and refusal, and the end-to-end script |
| `R2` | `OpenRepeats` and the attention line. Tests of the line in text and JSON, and the end-to-end script |
| `R3` | the plan's points on diagnosis, who may give it and when it has failed; the two points of the orchestrator; the text of the owners. Tests of texts and order, and the hand-offs in the end-to-end script |
| `R4` | the plan's last point, and the orchestrator's sentences on `finding leave` and on other work; the reviewer's sentence on leaving. Tests of texts, and `finding leave` with a question in the end-to-end script |
| `R5` | the other texts, the Go check of forms and roles, the row of section 12. Search for the old rule, broken copies, row |
| `NFR1` | no line and no refusal without a form; "no repeat" is enough. `TestRepeatsR2AC2`, and the reviewer's paragraph under `R1.AC2` |
| `NFR2` | every proof uses synthetic items, a scratch round and the fake Core. The matrix has no manual row |
| `NFR3` | `status` writes nothing: the log and the folder are compared before and after in `TestRepeatsR2AC4`; the line has no order in it, and reads the same in an open, a held and a closed round, in `TestRepeatsR2AC1` |
