---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-22T11:20:57Z
last_modified: 2026-12-22T12:39:23Z
approved_fingerprint: sha256:0e1e85df7d595165e60d1302b9bcd70b84653903b08b011dcb8dea6d6cce5565
source_design_approved_at: 2026-12-22T11:01:42Z
source_design_fingerprint: sha256:4622de0c4ca2d3fbb077ef61ff47d34ef1212f75be378e70398da45bc942aaab
---

# Implementation Plan

The approved design holds the wording: the selection table, the line in a role, the rule in the plan, the changes to each text, and the lines of the check. Copy them from there. No Go code of the product changes, and `CHANGELOG.md` is not edited here.

- **New Go tests** go in `internal/setup/principles_test.go`, one function for each criterion. They make a round with `reviewRound` and read it with the helpers of `review_policy_test.go`. The expected text is a literal of the test, never read from the template or from the page under test. A missing file, a missing section or an empty set of entries fails.
- **The entries of a role** are read from its one line that starts with `**Principles.**`: a single kebab-case name in code, then the text up to the next name. A test does not repeat the whole selection table, which would be a third list to keep. The code review compares the roles with the table of the design.
- **What a proof cannot see** is read in the code review, with a copy of the upstream texts at commit `41e4009`: whether each row of origin covers every difference, whether a trigger is a decision of its role, and whether a text asks for more than its reader may do.
- **Before the item is ready,** run `tests/lint.test.sh` once, about one minute: task 3 moves its helpers. The whole suite runs at integration and is the proof of no task here.

- [x] 1. Ship the eleven texts with their origin
  - Requirements: `R3.AC2`, `R4.AC1`, `R4.AC2`, `NFR2`, `NFR3`, `C1`, `C4`
  - Design: Selection, The texts, Origin and list by role
  - Add `assets/factory/skills/<name>/SKILL.md` for the eleven names of the selection table, from upstream `pstack/skills/<name>/SKILL.md` at the commit of `C4`. Remove `disable-model-invocation` from each front matter, make the changes to the body that "The texts" lists, and end each text with the section "In the factory". Leave `LICENSE-pstack` as it is.
  - Add one row for each text to the table of `assets/factory/skills/README.md`, stating what was changed. Tell there how a role names a principle: name, trigger, one text at a time. In `README.md`, say "procedures and principles" where it describes the folder and its origin.
  - `TestPrinciplesR3AC2`: for each of the eleven texts of a new round, require a section "In the factory" with these literals, and reject `arena`, `subagent`, `sub-agent`, `delegate`, `fan out`, `/architect`, `install` and `commit it only when` anywhere in the text:

    | Text | Literals in its last section |
    | --- | --- |
    | `architect` | `no product code`, `writes a finding` |
    | `principle-attack-the-premise` | `The fix stays with its owner` |
    | `principle-sequence-verifiable-units` | `The dependencies in the plan stay` |
    | `principle-separate-before-serializing-shared-state` | `The lock of an exclusive resource stays` |
    | `principle-subtract-before-you-add` | `No approved criterion or test goes`, `is still asked for`, `writes a finding` |
    | `principle-make-operations-idempotent` | `each with its proof` |
    | `principle-laziness-protocol` | `still meets every criterion` |
    | `principle-fix-root-causes` | `writes findings` |
    | `principle-test-behavior-not-implementation` | `is not rewritten on this advice`, `in a clone` |
    | `principle-prove-it-works` | `repairs nothing and commits nothing` |
    | `principle-explain-the-number` | `runs through the lock` |

  - `TestPrinciplesR4AC1`: in the page of the round, each of the eleven names has one row with its own upstream path and a cell that says what was changed. The text above the table has `cursor/plugins`, `41e4009`, `MIT`, `© 2026 Lauren Tan` and the lost front matter line, and no shipped text has that line.
  - `TestPrinciplesR4AC2`: the round folder alone holds the eleven texts, the page, and `skills/LICENSE-pstack` with its title, its copyright line, the permission clause, the condition to keep the notice, and the disclaimer.
  - Verification:
    - command: ["go", "test", "-v", "-count=1", "-run", "^TestPrinciplesR3AC2$", "./internal/setup"]
      expect_output: "--- PASS: TestPrinciplesR3AC2 ("
      covers: ["R3.AC2"]
    - command: ["go", "test", "-v", "-count=1", "-run", "^TestPrinciplesR4AC1$", "./internal/setup"]
      expect_output: "--- PASS: TestPrinciplesR4AC1 ("
      covers: ["R4.AC1"]
    - command: ["go", "test", "-v", "-count=1", "-run", "^TestPrinciplesR4AC2$", "./internal/setup"]
      expect_output: "--- PASS: TestPrinciplesR4AC2 ("
      covers: ["R4.AC2"]

- [x] 2. Give each role its entries, and the plan the limits and the record
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R3.AC1`, `R5.AC1`, `R5.AC2`, `NFR1`, `NFR3`, `C2`, `C3`, `C5`
  - Design: Selection, The line in a role, The rule in the plan, Origin and list by role
  - Add the line to the five working roles, before the first section that describes the work: "Pipeline" for orchestrator, "Approvals" for spec, "Per item" for implementer, "Handing in a round" for reviewer, "Rules" for tester. Two lines for each role, the empty one included. The monitor stays as it is.
  - Add the rule to `assets/factory/PLAN.md`, "Rules for every agent", before "Never". Add the section "Principles by role" at the end of `assets/factory/skills/README.md`, the sentence that leads there to `SKILL.md`, "Borrowed skills", and the row with its adoption date, 2026-12-22, to section 12 of `references/lessons.md`.
  - `TestPrinciplesR1AC1`: each working role of a new round has exactly one such line, with at least one entry, and each entry has "when" and a decision. `architect` is an entry of spec and of reviewer. The monitor has no line.
  - `TestPrinciplesR1AC2`: the line has the clause "read that one text before you settle it" and exactly one path, inside the round and with no placeholder left but `<name>`. Put each entry of the role in that path: the file exists, is not empty, and its front matter has that name.
  - `TestPrinciplesR1AC3`: in every Markdown file of the round outside `skills/`, only the five role lines and the plan rule contain the word "principle" or a shipped principle's name. The plan rule has "When none matches, you owe nothing, and you may still read one that helps".
  - `TestPrinciplesR2AC1`, `TestPrinciplesR2AC2`, `TestPrinciplesR2AC4`: the plan rule of the round has, as whole clauses, the five parts of the record in the text that ends the step with "No separate report", nothing owed when none was applied, and the note of the orchestrator with both forms of its command.
  - `TestPrinciplesR2AC3`: the reviewer's line, and no other, has the sentence on evidence and on the severity of a missing record.
  - `TestPrinciplesR3AC1`: the plan rule has the order of authority and both examples: the approved test or criterion, and the dependency that needs consent.
  - `TestPrinciplesR5AC1`: section 12 of the lessons has the row, with "none" as evidence of ours, and as its measure the recorded decisions that a principle changed, those it left as they were, and the triggers that nothing met. The row has none of `improves`, `saves`, `faster` and `cheaper`.
  - `TestPrinciplesR5AC2`: "Borrowed skills" of `SKILL.md` links to the page and names "Principles by role". That section has one row for each working role, with the same names as the role of the round.
  - Check the sensitivity in a disposable copy, and put the result in the record of the step: remove the orchestrator's sentence from the plan rule, name `architect` under "Start" of the orchestrator, and swap the path of the tester's line. `TestPrinciplesR2AC4`, `TestPrinciplesR1AC3` and `TestPrinciplesR1AC2` fail in turn.
  - Verification:
    - command: ["go", "test", "-v", "-count=1", "-run", "^TestPrinciplesR1AC1$", "./internal/setup"]
      expect_output: "--- PASS: TestPrinciplesR1AC1 ("
      covers: ["R1.AC1"]
    - command: ["go", "test", "-v", "-count=1", "-run", "^TestPrinciplesR1AC2$", "./internal/setup"]
      expect_output: "--- PASS: TestPrinciplesR1AC2 ("
      covers: ["R1.AC2"]
    - command: ["go", "test", "-v", "-count=1", "-run", "^TestPrinciplesR1AC3$", "./internal/setup"]
      expect_output: "--- PASS: TestPrinciplesR1AC3 ("
      covers: ["R1.AC3"]
    - command: ["go", "test", "-v", "-count=1", "-run", "^TestPrinciplesR2AC1$", "./internal/setup"]
      expect_output: "--- PASS: TestPrinciplesR2AC1 ("
      covers: ["R2.AC1"]
    - command: ["go", "test", "-v", "-count=1", "-run", "^TestPrinciplesR2AC2$", "./internal/setup"]
      expect_output: "--- PASS: TestPrinciplesR2AC2 ("
      covers: ["R2.AC2"]
    - command: ["go", "test", "-v", "-count=1", "-run", "^TestPrinciplesR2AC3$", "./internal/setup"]
      expect_output: "--- PASS: TestPrinciplesR2AC3 ("
      covers: ["R2.AC3"]
    - command: ["go", "test", "-v", "-count=1", "-run", "^TestPrinciplesR2AC4$", "./internal/setup"]
      expect_output: "--- PASS: TestPrinciplesR2AC4 ("
      covers: ["R2.AC4"]
    - command: ["go", "test", "-v", "-count=1", "-run", "^TestPrinciplesR3AC1$", "./internal/setup"]
      expect_output: "--- PASS: TestPrinciplesR3AC1 ("
      covers: ["R3.AC1"]
    - command: ["go", "test", "-v", "-count=1", "-run", "^TestPrinciplesR5AC1$", "./internal/setup"]
      expect_output: "--- PASS: TestPrinciplesR5AC1 ("
      covers: ["R5.AC1"]
    - command: ["go", "test", "-v", "-count=1", "-run", "^TestPrinciplesR5AC2$", "./internal/setup"]
      expect_output: "--- PASS: TestPrinciplesR5AC2 ("
      covers: ["R5.AC2"]

- [x] 3. Hold roles, texts, list and origins together in the document check
  - Requirements: `R1.AC4`, `R3.AC3`, `R4.AC3`, `R5.AC3`, `NFR1`, `NFR2`, `C1`, `C3`
  - Design: The check, Testability Matrix (G2)
  - Add the block to `tests/lint.sh`, with the problems and the lines of the design's table. Its check is named "the principles of the roles" when it fails. Python 3.9 standard library inside Bash 3.2. The two existing checks on relative links and on `skills/<name>/SKILL.md` stay as they are, and so do the limits of the roles.
  - Move `copy`, `lint` and `caught` from `tests/lint.test.sh` to `tests/lib.sh` without changing what they do, and use them from both test files.
  - Add `tests/principles.test.sh`, which `tests/run.sh` finds by its name. Each case breaks one new copy in one way, expects the lint to fail on the named check, and expects the line with the role or the text and the name. First assert that the edit changed the file: a case that broke nothing must fail.
    - `R1.AC4`: an entry with an unknown name; an entry without its trigger; an entry with "when" alone; a role without its line; a line in the monitor.
    - `R3.AC3`: in `architect`, a relative link, a path `skills/<name>/SKILL.md`, a name in bold before "skill", and a name in code before "skill", with four different missing names. As a control, the same four forms with `unslop` pass.
    - `R4.AC3`: the row of `architect` removed; the row of another text without what was changed.
    - `R5.AC3`: an entry added only to the tester's role; one added only to the tester's row of the list.
    - The unbroken copy passes, and its lint prints the number of entries, which is not zero.
  - Print `criterion holds (engineering-principles <id>)` once for each of the four criteria, only when every case of that criterion held, the unbroken copy included.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "bash tests/principles.test.sh | awk '{print} /^ok    criterion holds [(]engineering-principles (R1[.]AC4|R3[.]AC3|R4[.]AC3|R5[.]AC3)[)]$/{if(!seen[$0]++)n++} END{exit n!=4}'"]
      expect_output: "criterion holds (engineering-principles R5.AC3)"
      covers: ["R1.AC4", "R3.AC3", "R4.AC3", "R5.AC3"]

- [x] 4. Carry a record of each role to its board, end to end
  - Requirements: `R2.AC1`, `R2.AC2`, `R2.AC4`, `NFR2`, `C2`
  - Design: The rule in the plan, Verification Plan, Testability Matrix (G3, G4)
  - Extend the walk of `tests/formats.test.sh`: registered workers on the fake Core, the commands of the roles, the real binary. No second round and no new step. Each record is a literal of the test with the five parts and a word of its own, so that a board line can only come from its own command.
    - `R2.AC1`: spec closes the design with its record in `--text`; the implementer closes the implementation with a `--file` of its own, not the one that its blocked and paused commands use; the reviewer puts it in `text` of the round; the tester in `--text` of the step `test`. Read the first three in the board of the item, and the last in `show --step test`. The whole record is there, not only its word.
    - `R2.AC4`: while spec holds the design, the orchestrator writes two notes with the two commands taken from the plan rule of the round. The first is on the board of the item, the second on `board/STATUS.md` and not on the board of the item. The step stays with spec, which then closes it.
    - `R2.AC2`: the step `requirements`, closed with no word about principles, exits 0 and has its closing line on the board.
  - When the plan rule gives no such command, the walk fails there: the test has no command of its own to fall back on.
  - Print `criterion holds (engineering-principles <id>)` once for each of the three criteria, only when every check of that criterion held.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "bash tests/formats.test.sh | awk '{print} /^ok    criterion holds [(]engineering-principles (R2[.]AC1|R2[.]AC2|R2[.]AC4)[)]$/{if(!seen[$0]++)n++} END{exit n!=3}'"]
      expect_output: "criterion holds (engineering-principles R2.AC4)"
      covers: ["R2.AC1", "R2.AC2", "R2.AC4"]
