---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-22T16:58:15Z
last_modified: 2026-12-22T17:32:35Z
approved_fingerprint: sha256:90110a4dc428914a342bf32b23e4ee280d062e5862457e7a5c49edf5ba296010
source_design_approved_at: 2026-12-22T16:03:05Z
source_design_fingerprint: sha256:f6be2bb4b482a8b2a583fc12cc6fcfcdb3a78db179898a2188cbeb957f30d85e
---

# Implementation Plan

The approved design holds the wording and the rules: the part "Choices", the sentence and the bullets of the roles, the texts of the guide, the lines of the preview and of the command, and the reader of the exclusions of pi. Copy the wording from there. `CHANGELOG.md` is not edited here.

**Settled after the design, from the last critical reading.** These apply `R3.AC8` to every file and change no criterion. Where the design is less exact, the plan holds.

1. *A file that only the board gives.* The rule on who hid a skill reads: `The files are those that the preview shows for its row, base skills included, those of a --skill in its arguments, and those that the plan or the board gives it by path. Run it again when a row, the plan or the board gets another file, and before an assignment gives that file to an agent that already runs.` "During the round" says it for the assistant: run the command on the file before you record how an agent gets it.
2. *After a no.* The same paragraph of the guide says: `After a no, the agent gets nothing that goes around that mark, for a required skill too: no path in the plan, on the board or in an assignment, and no entry or "on" in its row. The choice keeps its state. The work goes on the way that the operator gave for a no. Without one, the work that needs a required skill is blocked.` This is the operator's answer, so it is no case of the assistant giving a skill up by itself.
3. *What is not read is not checked.* It is never "no mark", in the command and in the preview:
   - **The mark of the author.** The front matter has the words `disable-model-invocation`, and the reader did not get a plain or quoted `true` or `false` for that key at the top level. No YAML form is added to the reader.
   - **A package of pi with a filter.** The search for a copy of the skill starts from the folder of the package, and also from each path that `pi.skills` of its `package.json` lists, with a leading dot or in `node_modules` too. A `package.json` that cannot be read, or a listed path with a sign of a pattern, makes every skill not checked.
   - **A synced skill of Claude Code.** The lookup of another copy covers `skills/synced/<a>/<b>` too, where a row already searches, under the declared name and the name of the folder.
4. *The two examples of the preview.* A hidden skill has its own line before the report: `skill marked: marked, ~/.agents/skills/marked/SKILL.md`, and then `! t-pi: marked is hidden from the agent: …`. And three things are seen by the command alone, not two: an `off` below an `on` in the row, a skill that the plan or the board gives by path, and on Claude Code another copy of the skill that is turned off. The guide names the three.

**Tests.**

- The new Go tests go in `internal/agents/skills_test.go`, `internal/cli/skills_test.go` and `internal/setup/choices_test.go`, one function for each criterion and task. Expected texts and outcomes are literals of the test, never computed by the reader under test nor read from the text under test. A missing file, section or row fails.
- Homes are synthetic, and so is every folder above a skill. The helper of the new tests sets `HOME` and clears `CLAUDE_CONFIG_DIR` and `PI_CODING_AGENT_DIR`. No test starts pi or Claude Code, opens a connection or reads a personal folder.
- For pi the outcomes are those recorded from the loader of version 1.11.0, written below. The test names that version. Cases marked *read* come from its code and were not run on it: the test says so. Do not run the loader again.
- A test of a text looks for a clause where its reader finds it: the section, the question, the block or the bullet, not the whole file.

**Before the item is ready,** run once `go test ./internal/agents ./internal/cli ./internal/setup`, `tests/lint.sh`, `tests/formats.test.sh`, `tests/principles.test.sh` and the guard of the clock marks. `TestAgents_R2_*`, `TestCoreDryRunBoundaries` and `TestInstructionsHandoffGuidance` pass with no change. The whole suite runs at integration and is the proof of no task here.

**For the code review.** No proof reads whether a clause makes sense in its place. The review reads the texts against the acceptance checks, points 1 to 4 above included, and tries the mutations that each task names.

- [x] 1. Show in the preview which skills a row gives, and what hides them
  - Requirements: `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R3.AC6`, `NFR3`, `C1`, `C2`, `C5`, `C8`, `C9`
  - Design: The preview, Shared files and merge order, Testability Matrix (G1, G2)
  - Add the reader of a skill file, the walk of a pi entry and the reader of `skillOverrides` to `internal/agents/skills.go`. `applySkills` hands the resolved entries and the row's own overrides to the plan of the row, and `preview` prints the lines after the command of the row. What is accepted, the refusals, the command, the settings file and the exit status stay. A live start does none of this work.
  - `TestSkillDiscoveryR3AC2`: compare the whole block of each row, for `up` and for `add`, with the round folder unchanged after it. One name in the folders of both CLIs gives each row its own file. On pi, `folder-name` shows `declared-name`, and a folder with two skills shows both. A skill with no name shows that of its folder. On Claude Code a command shows its file. A row with `all` or `none` prints what it prints today. A name with a control character is quoted.
  - `TestSkillDiscoveryR3AC3`: recorded outcomes, one entry for each line:

    | Entry of a pi row | pi 1.11.0 |
    | --- | --- |
    | an empty folder; a folder whose only Markdown file has no description; that file | nothing |
    | a `SKILL.md` with no description, by name and by path; one with no front matter; a `.txt` file | nothing |
    | a folder whose own `SKILL.md` has no description, with a good skill below it | nothing |
    | a repository whose only skills are in `.agents/skills`; a folder whose only skill is in `node_modules` | nothing |
    | a Markdown file with a description; the folder that has it at its top | that skill |
    | a folder with a good skill two levels below | that skill |
    | `a/shared` and `b/shared`, one declared name, in both orders | the first; the second is dropped |
    | `a/shared`, then a folder with `shared` and `two` | `a/shared` and `two`; the other `shared` is dropped |
    | that folder, then `a/shared` | its two skills; `a/shared` is dropped |
    | `a/shared` and a link to it | one skill, no collision |

    A report names the entry and the agent, and for a dropped skill the file that comes first. A description on several lines gives no report. The exit status is 0 in every case.
  - `TestSkillDiscoveryR3AC4`: `off` and `user-invocable-only`, in the row's own settings and in `settings.json` of the searched folder, each under the declared name and under the folder name, are reported with the name found and the file. `name-only`, no setting and no file are not. The row's own value wins for the same name. `disable-model-invocation: true` is reported on both CLIs, also with an `on`, with the line of the skill before it. A `settings.json` that is broken JSON, or that is a folder, is "not checked". So is each unclear mark of the author: a space before the colon, the key in quotes, `!!bool true`, a front matter in braces, and every key indented. In the last two the reader finds no description either: on pi the file is "not checked" and shown, not a skill that pi would not load. `false` and no key give no report.
  - `TestSkillDiscoveryR3AC5`: without `CLAUDE_CONFIG_DIR` the preview names `~/.claude` and the condition on the Core server. With it, that folder and no condition. A pi row has neither line.
  - `TestSkillDiscoveryR3AC6`: for one skill with two names, the entry `folder-name` on pi and `declared-name` on Claude Code are both accepted, and both previews show `declared-name`.
  - Mutations for the review: read the second of two equal names first; look up only the declared name; treat an unclear mark of the author as none.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestSkillDiscoveryR3AC[23456]$' ./internal/agents | awk '{print} /^--- PASS: TestSkillDiscoveryR3AC[23456] /{if(!seen[$3]++)n++} END{exit n!=5}'"]
      expect_output: "--- PASS: TestSkillDiscoveryR3AC6 ("
      covers: ["R3.AC2", "R3.AC3", "R3.AC4", "R3.AC5", "R3.AC6"]

- [x] 2. Say who hid a skill, for each CLI, with `agents skill`
  - Requirements: `R3.AC8`, `NFR2`, `NFR3`, `C1`, `C2`, `C8`, `C9`
  - Design: The command `agents skill <path>...`, The preview, Testability Matrix (G1, G3)
  - Add the reader of the exclusions of pi, the lookup for Claude Code and the command, for the assistant, in `internal/agents` and `internal/cli/agents.go`. The preview of a pi row uses the same reader for what the operator turned off for pi, with one "not checked" line for a row. List `agents skill` among the subcommands in `SKILL.md`.
  - `TestSkillDiscoveryR3AC8Pi`: the outcomes below, from the `pi:` line of the command, with the file that is off, and from the report of the preview of a pi row that gets that file.
    - *Recorded.* `one` and `two` are in `~/.pi/agent/skills`, `three` in `~/.agents/skills`, `pa` and `pb` in `~/pack`, `cc` in `~/.claude/skills`. `skills` starts with `~/pack` and `~/.claude/skills`, and goes on with these entries. Every skill that is not named has no mark.

      | Entries | Turned off |
      | --- | --- |
      | none; `-one`; `!*/*/pa`; `!~/*/skills/cc` | none |
      | `-skills/one`; `-skills/one/SKILL.md`; `-./skills/one`; `!skills/o*` | `one` |
      | `!t*`; `!t*`, `+skills/two`, `-skills/two` | `two`, `three` |
      | `!t*`, `+skills/two` | `three` |
      | `-~/.agents/skills/three` | `three` |
      | `!skills/*` | `one`, `two`, `three` |
      | `!~/pack/p?` | `pa`, `pb` |
      | `!~/pack/pa`; `!~/*/pa`; `-~/pack/pa`, `+~/pack/pa` | `pa` |
      | `!~/.claude/skills/*`; `!cc`; `-~/.claude/skills/cc` | `cc` |

    - *Recorded patterns that are not read.* `![!t]*`, `![^t]*`, `!!one`, `!#one`, `!**/one`, `!{one,two}`, `!@(one|two)`, `pa*` and `*/pa` give "not checked" for the six skills. `pa*` with `+~/pack/pb` gives no mark for `pb`, and with `-~/pack/pa` gives `pa` turned off. The others stay not checked.
    - *Recorded, as `pi config` writes them,* for a skill `x`:

      | Where `x` is | `skills` | `x` |
      | --- | --- | --- |
      | `~/.agents/skills`, with a link in `~/.claude/skills` | `~/.claude/skills`, `-../../.claude/skills/x/SKILL.md` | off, asked by the file and by the link |
      | a copy in each of the two | the same, and `-skills/x/SKILL.md` | off |
      | `~/.agents/skills` | `~/.agents/skills`, `-../../.agents/skills/x/SKILL.md` | off |
      | `~/.agents/skills` | `-skills/x/SKILL.md` | off |
      | `~/.claude/skills` only | `~/.claude/skills`, `-../../.claude/skills/x/SKILL.md` | off |
      | `~/.agents/skills` | `~/.agents/skills`, `-skills/x` | no mark |

    - *Read.* With `~/.agents/skills` in the list, `!x` and `+skills/x` leave `x` off. With nothing in the list, `!x` and `+skills/x/SKILL.md` give no mark. `-file:///x` and `!skills//x` are not checked.
    - *Packages, read.* A package with no filter, or with a filter on something else, excludes nothing. With a `skills` list, an empty one, or `autoload: false`, not checked for: a skill below the folder of a local package and of an npm one, the same file through a link, a copy elsewhere with the same declared name, and a copy whose package lists `.agents/skills` or `node_modules/other/skills` in its `package.json`. Not checked for every skill: a package that is not found, one from git, a broken `package.json`, and a listed path with `*`. In the first group, a skill with another name has no mark.
    - A broken `settings.json`, and one that is a folder, are not checked. A missing one has no mark.
  - `TestSkillDiscoveryR3AC8Claude`: the `claude:` line for `off` and `user-invocable-only` under the declared name, the folder name and the file name of a command. For another copy under another folder name, a link, and a skill in `skills/synced/<a>/<b>`, turned off under its folder name, the line names that file. `name-only` and `on` are no mark. A rule on `Skill` in `permissions.deny` is not checked. Two rows check what only the command shows: with an `on` in the row above an `off` of the operator, and with two copies of one declared name of which the other is off, the preview is silent and the command is not.
  - `TestSkillDiscoveryR3AC8Author`: the `author:` line for a marked file, for one with no mark, and "not checked" for the five unclear forms of task 1. Asked for a pi row and for a Claude Code row, the answer is the same.
  - `TestSkillDiscoveryR3AC8Private`: with a canary value in another key of both settings files, in a permission rule, in a pattern that is not read, in the source of a package and in its `package.json`, no canary is in the output of the command or of the preview, errors included.
  - `TestSkillDiscoveryR3AC8Command`, in `internal/cli`: outside a round and with no Core, two paths give four lines each, a mark leaves the exit status 0, and nothing is written in the home. With one path that has no skill the exit status is 1, the error names it and the standard output is empty.
  - Mutations for the review: put the two bases of pi together; skip `skills/synced`; ignore the `package.json`; turn a "not checked" into "no mark".
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestSkillDiscoveryR3AC8(Pi|Claude|Author|Private)$' ./internal/agents | awk '{print} /^--- PASS: TestSkillDiscoveryR3AC8(Pi|Claude|Author|Private) /{if(!seen[$3]++)n++} END{exit n!=4}'"]
      expect_output: "--- PASS: TestSkillDiscoveryR3AC8Private ("
      covers: ["R3.AC8"]
    - command: ["go", "test", "-v", "-count=1", "-run", "^TestSkillDiscoveryR3AC8Command$", "./internal/cli"]
      expect_output: "--- PASS: TestSkillDiscoveryR3AC8Command ("
      covers: ["R3.AC8"]

- [x] 3. Hold the choices in the plan, and lead every role to them
  - Requirements: `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `R4.AC6`, `R4.AC7`, `R4.AC8`, `R4.AC10`, `R4.AC11`, `R4.AC12`, `NFR1`, `C3`, `C4`, `C6`, `C7`
  - Design: The part "Choices" of the plan, The roles
  - Add "Choices" at the end of "Queue" in `assets/factory/PLAN.md`, with the two tables and the rules, and the two sentences in "Repositories" and "On Claude Code". Add the sentence to the four working roles and the two bullets to the orchestrator's. The monitor stays as it is, and so do the limits of the roles.
  - The tests read a round made with the real `Run`, and take the part "Choices" from its heading to the next section.
  - `TestChoicesR4AC2Plan`: the six columns of the first table, and the yes to a way around a mark in the last cell. Then fill a row of each table in a round, make a product from it and a new round from the product: neither has the rows, and both have the empty part "Choices" inside "Queue". The filled round had them.
  - `TestChoicesR4AC3`, `TestChoicesR4AC4`, `TestChoicesR4AC7`, `TestChoicesR4AC8`, `TestChoicesR4AC10`, `TestChoicesR4AC11`: the whole rule on open; on declined; on a skill that cannot be found or loaded, or whose way waits; on allowed, for a technology and for a skill, with the rule on a dependency; on required, with what the operator already said to do without it; and on a new candidate, with "A note alone wakes nobody".
  - `TestChoicesR4AC5`: the bullet of the orchestrator has its example between backticks, the latest state from the operator and not from an agent, the path when the two names differ on Claude Code, the technology that the item settled, no path while the way waits, no path after a no with what the operator said to do, and silence when no choice concerns the step.
  - `TestChoicesR4AC6`: the four working roles have the sentence once and the monitor has none. The rule it leads to works by name and by path, and says "not when you start". "On Claude Code" says that a skill given by its path is read as a file.
  - `TestChoicesR4AC12Plan`: the three columns of the second table, for a need with its evidence and for an unknown source.
  - Mutations for the review: move "Choices" to a section of its own; drop the no from the bullet of the orchestrator; give the sentence to three roles.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestChoicesR4AC(2Plan|3|4|5|6|7|8|10|11|12Plan)$' ./internal/setup | awk '{print} /^--- PASS: TestChoicesR4AC(2Plan|3|4|5|6|7|8|10|11|12Plan) /{if(!seen[$3]++)n++} END{exit n!=10}'"]
      expect_output: "--- PASS: TestChoicesR4AC12Plan ("
      covers: ["R4.AC2", "R4.AC3", "R4.AC4", "R4.AC5", "R4.AC6", "R4.AC7", "R4.AC8", "R4.AC10", "R4.AC11", "R4.AC12"]

- [x] 4. Guide the assistant from discovery to the record of each choice
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R1.AC4`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R3.AC1`, `R3.AC6`, `R3.AC7`, `R3.AC8`, `R4.AC1`, `R4.AC2`, `R4.AC9`, `R4.AC12`, `NFR2`, `C2`, `C4`, `C7`
  - Design: The guide of the assistant
  - Change `references/interview.md`, `references/agent-clis.md`, `references/running.md`, `SKILL.md` and `assets/factory/RETRO.md` as the design says, with points 1, 2 and 4 above. The numbers of the questions stay. "Choices" takes the place of the bullet "Name each skill". `agent-clis.md` names the versions that were read, and what neither the preview nor the command reads.
  - `TestChoicesR1AC1`, `TestChoicesR1AC2`, `TestChoicesR1AC3`, `TestChoicesR1AC4`: the clauses on technologies with their file, candidates with words, place and upgrades, needs with their evidence, and unknown sources. The first and the last are looked for in the discovery and in "Changes of plan", for an item that joins. For the last, also the question to the operator, with question 6 and in that message.
  - `TestChoicesR2AC1`, `TestChoicesR2AC2`, `TestChoicesR2AC3`, `TestChoicesR2AC4`: the three places in their order and where the search stops, also for a need that a text of `skills/` serves; no search outside for a name that is or may be private; found, none found, and not searched with its reason, in the block that opens Round C and in the message for an item that joins; and a skill as no reason to adopt its technology.
  - `TestChoicesR3AC1`: the three rows of the table with the cell of each CLI, and when an installation is left.
  - `TestChoicesR3AC6`: the bullet on moving a role takes the entry from that table again and previews before the start.
  - `TestChoicesR3AC7`: one paragraph has the reported entry settled before the start, the silent preview that settles nothing, the required skill that holds the start and the allowed one that does not, the entry or `on` that is out of the row while it waits, the report that a recorded yes settles, and the question when no way is left.
  - `TestChoicesR3AC8`: the rule of point 1, whole, with the board; the yes that counts and the three that do not; the table of the ways around a mark, with the entry of pi; the no of point 2, whole, for a required skill too; "not checked" as no "no mark"; the three things that only the command shows. "During the round" runs the command before the record.
  - `TestChoicesR4AC1`: question 6 and question 13 each ask for required, allowed or declined. The first is asked before the queue is agreed, with the dependency that it adds or upgrades. A yes that does not say which is asked again, no answer is open, and the line of `running.md` on ambiguous answers has its exception.
  - `TestChoicesR4AC2Guide`, `TestChoicesR4AC12Guide`: the bullet "Fill "Choices"" of "Writing the plan", with a skill that a row of the team already names; and the rows of an item that joins, before its first step is assigned.
  - `TestChoicesR4AC9`: the orchestrator's bullet asks a new candidate once, with its source and the three options. "During the round" gives the record of an answer and of a decision to the assistant, with the state, the operator's words, the items, the agents and how each gets the skill.
  - Mutations for the review: take "or the board" out of the rule; limit the no to an allowed skill; ask the candidates in question 13.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestChoices(R1AC[1234]|R2AC[1234]|R3AC[1678]|R4AC(1|2Guide|9|12Guide))$' ./internal/setup | awk '{print} /^--- PASS: TestChoices(R1AC[1234]|R2AC[1234]|R3AC[1678]|R4AC(1|2Guide|9|12Guide)) /{if(!seen[$3]++)n++} END{exit n!=16}'"]
      expect_output: "--- PASS: TestChoicesR4AC12Guide ("
      covers: ["R1.AC1", "R1.AC2", "R1.AC3", "R1.AC4", "R2.AC1", "R2.AC2", "R2.AC3", "R2.AC4", "R3.AC1", "R3.AC6", "R3.AC7", "R3.AC8", "R4.AC1", "R4.AC2", "R4.AC9", "R4.AC12"]

- [x] 5. Take a choice through the boards, end to end
  - Requirements: `R4.AC5`, `R4.AC9`, `R4.AC10`, `R4.AC11`, `NFR3`, `C2`
  - Design: Verification Plan, Testability Matrix (G4, G5, G6)
  - Extend the walk of `tests/formats.test.sh` on its item, after the count of the decisions and before the implementation: registered workers on the fake Core, the commands of the roles, the real binary. Each text is a literal with a word of its own.
    - `R4.AC5`: the orchestrator assigns with the example that the walk takes from its role. The role with no example fails the walk. The board of the item has the example whole, and so has what the `inbox` of the worker prints.
    - `R4.AC9`: the orchestrator asks the candidate with the question file of its role and the three options. The assistant answers with "allowed" and the operator's words. The next assignment names it as allowed. The boards have the question, the answer and the assignment, and one question about the candidate.
    - `R4.AC10`: the worker ends its step as blocked with the skill in the reason, and the next `wait` of the orchestrator prints that reason.
    - `R4.AC11`: a worker closes its step, and a reviewer submits its round, each with the sentence of a candidate on the second line of the text. The next `wait` of the orchestrator prints each event, and the board of the item has the sentence. `wait` prints only the first line of a text, so the sentence is looked for on the board.
    - The control for the last two: with the inbox of the orchestrator read, a worker writes the same text with `note`. A `wait` with a limit of two seconds prints "nothing new" and nothing of the text.
  - Print `criterion holds (skill-discovery <id>)` once for each of the four criteria, only when every check of that criterion held. The lines and the count of `engineering-principles` stay as they are.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "bash tests/formats.test.sh | awk '{print} /^ok    criterion holds [(]skill-discovery R4[.]AC(5|9|10|11)[)]$/{if(!seen[$0]++)n++} END{exit n!=4}'"]
      expect_output: "criterion holds (skill-discovery R4.AC11)"
      covers: ["R4.AC5", "R4.AC9", "R4.AC10", "R4.AC11"]
