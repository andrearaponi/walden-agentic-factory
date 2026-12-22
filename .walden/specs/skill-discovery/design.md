---
walden_schema_version: v1alpha1
status: in-review
approved_at: 
last_modified: 2026-12-22T13:58:04Z
approved_fingerprint: 
source_requirements_approved_at: 
source_requirements_fingerprint: 
---

# Feature Design

## Architecture

The assistant does the discovery from the guide, the plan holds the result, and an assignment carries it. The code only shows what cannot be seen by reading a row: which file each CLI gets, and who hid it.

| Part | What changes |
| --- | --- |
| `references/interview.md` | discovery starts from technologies, candidates and needs, and the choices are asked in two places |
| `references/agent-clis.md` | how each CLI gets a skill, how to read the preview, what to do with a hidden skill, moving a role |
| `references/running.md` | an item or a choice that appears during the round, and the limit of the advice on ambiguous answers |
| `assets/factory/PLAN.md` | a new section "Choices": two tables, and the rules for every agent |
| the roles | one sentence in the four working roles, two bullets in the orchestrator's |
| `internal/agents` | the preview shows the skills of a row. New read-only command `agents skill <path>` |

### The section "Choices" of the plan

It stands between "Queue" and "Repositories". The first table has one row for each choice: choice, state, items, the operator's words, source, who gets it and how. The second has one row for each need, with its evidence, and for each source that nobody could read. Every agent reads the plan before its first item, so the rules are written there once:

> Only the operator changes a state. What an agent does with a choice never does. An assignment gives the state of today, and this table can be older.
>
> - **Required:** the work uses it. When you cannot, end your step as blocked with the choice in the reason. When the operator already said what to do without it, write a note and go on that way. The orchestrator, which holds no step, asks. A required skill for an allowed technology binds only the work that uses the technology.
> - **Allowed:** use it or leave it out, and give the reason in the text that ends your step. Do not ask again, and write it neither as required nor as excluded. A technology is decided once for an item, by the spec agent in the design, or by the implementer when the item has no specification. A skill is decided by each agent for its own work.
> - **Declined:** for the items and the reason in the table, and no ban anywhere else.
> - **Open:** a question, neither required nor forbidden. Do not add it, and do not write that it is excluded. When the work reaches it, it is a decision that the operator reserved.
> - **A skill that your assignment names:** read it before the work it is for, not when you start. Load it by its name when your CLI lists it, and read the file when you have a path. When you cannot find or load it, or its way waits for the operator, install nothing and look for no other way: say which skill and where you looked, in a note when it is allowed, in the reason of the blocked step when it is required and your work needs it.
> - **A dependency:** a yes covers the one that the question named, for the items it named. Any other one to add or upgrade stays reserved.
> - **A candidate that neither this table nor the board has:** give its words and their place in the text that ends your step, or that submits your round. A note alone wakes nobody. Do not treat it as confirmed or declined.

The line of "Repositories" that listed the skills for the frameworks now points at this section, and keeps the sentence that the plan wins over a skill.

### The roles

The spec writer, the implementer, the reviewer and the tester get one sentence at the end of a paragraph that exists:

> When your assignment names a choice of the operator, a technology or a skill, PLAN.md, "Choices", says how you follow it: read a required skill before the work it is for.

The orchestrator gets two bullets. The first stands after the one on `assign`, whose "not the work, role, or rules already in PLAN.md" stays as it is:

> - **A choice that concerns the step** (PLAN.md, "Choices") is the exception: name it with its latest state in `--text`, for example `Choices: Acme SDK allowed; skill declared-name required`. For a confirmed skill add the name that the agent sees, or the path of its file, and say so when the operator agreed to the path of a hidden one. The latest answer or decision of the operator gives the state, never what an agent did with the choice. For an allowed technology that the item has settled, name that decision too. While the way to a skill waits for the operator, say so and give no path. After a no, give what the operator said to do without it, and no path. When no choice concerns the step, say nothing about choices.
> - **A candidate that an agent reports,** and that neither PLAN.md nor the board has: ask it once, with the words and the place of its source, and with required, allowed and declined as options. It blocks only what cannot go on without it.

### The guide of the assistant

**Interview, discovery.** For each item: the technologies in use that it touches, with the file that shows each; the candidates, with the words of the source and their place; the needs, with their evidence; and what could not be read, as unknown. Then a skill for each entry: the repository, the installed skills, skills.sh, stopping at the first place that serves it. A text of `skills/` that already serves a need is shown as a fact and spares only the search outside the machine. A name that is not public, or that may not be, is never searched outside: the operator is asked whether they have a skill for it. The result of each search is one of three: found, none found, not searched and why. Finding a skill is no reason to adopt its technology.

**Interview, questions.** The candidates are asked in Round B, at the start of question 6 and before the queue is agreed, each with the dependency that it adds or upgrades. The skills are asked in question 13. Both ask for required, allowed or declined, and recommend one. A yes that does not say which is asked again, and no answer is open. The numbers of the questions stay.

**How a CLI gets a skill,** in `agent-clis.md`:

| Where the skill is | Row on pi | Row on Claude Code |
| --- | --- | --- |
| in the skills folder of Claude Code | the name of its folder | the name in its front matter |
| only in `~/.agents/skills` or `~/.pi/agent/skills` | the name of its folder | nothing: the plan gives the path of its file |
| in a repository or elsewhere | its path, or the plan gives it | nothing: the plan gives the path of its file |

An installation is left for a skill that is not on the machine, or that must be in the list of the agent. It is a command that the operator runs or approves. The entry of a row can differ from the name that the agent sees: the preview shows both. The bullet on moving a role says to take the entry from this table again, and to preview, before the agent starts.

**Who hid a skill (`R3.AC8`, and findings 0.25 and 0.26 of the critical reading).** What the operator excluded depends on the skill and the CLI, and not on how an agent would get the skill. So there is one rule and no list of cases: before a confirmed skill is written in a row or in the plan, run `bin/factory agents skill <path>` once for it, and read the line of each CLI that an agent of the skill runs on. This covers a mixed team, a skill given by path, and a row that already has an `on`, because the command does not read the row. An `on` in a row is no answer of the operator, unless the plan or the board records their yes.

| Mark | Ways around it, each only after a yes |
| --- | --- |
| the author's, on both CLIs | a path in the plan |
| the operator's, on Claude Code | an `on` in the row's own settings, or a path in the plan. An agent that already runs is started again after an `on`: only a start writes its settings |
| the operator's, on pi | the entry in the row, or a path in the plan. On pi a row loads a skill that the operator turned off, so the entry itself needs the yes |

The question names the file and the mark, asks what to do without the skill if the answer is no, and says that the operator can also remove the mark. While it waits, the choice keeps its state. A required skill that the work of an agent needs holds the start of that agent. An allowed one is left out for that agent, which starts. The guide says this in the same paragraph as "settle each reported entry before the start", so that the two are read together (`R3.AC7`). A line "not checked" is named to the operator and is no "no mark".

**During the round,** in `running.md`, "Changes of plan": for an item that joins, the same discovery, and its rows in "Queue" and "Choices" before its first step is assigned. The assistant tells the orchestrator to point at those rows, because an agent that kept its context does not read the plan again. An open candidate goes to the orchestrator, the only one that records a question. The assistant records the answer with `bin/factory answer`, or a decision that no question asked for with `bin/factory decide`: the state, the operator's words, the items and, for a skill, the agents and how each gets it. The line on ambiguous answers gets its exception: the state of a choice is asked again and never read into a yes.

**Judging.** `RETRO.md`, `SKILL.md` and the interview say "each skill that the operator added for a framework". They now say "each skill of the plan's Choices". For a skill read by its path the number is how many times its agents read the file.

### The preview

`preview` prints new lines for a row whose skills column has names, after the command of the row. A row with `all` or `none` prints what it prints today. Nothing changes in what is accepted, in the command, in the settings file or in the exit status, and a live start does none of this work.

```text
would start t-pi in <folder>:
  pi --append-system-prompt … --no-skills --skill …
  skill folder-name: declared-name, ~/.agents/skills/folder-name/SKILL.md
  ! t-pi: marked is hidden from the agent: disable-model-invocation in ~/.agents/skills/marked/SKILL.md
  ! t-pi: pi would drop ~/pack/a/SKILL.md of ~/pack: ~/.agents/skills/folder-name/SKILL.md has the name declared-name first
  ! t-pi: pi would load no skill from ~/empty: it has no skill that pi reaches
would start t-cc in <folder>:
  claude --append-system-prompt-file … --settings …
  skills searched in ~/.claude; the worker reads another folder if the Core server sets CLAUDE_CONFIG_DIR
  skill declared-name: declared-name, ~/.claude/skills/folder-name/SKILL.md
  ! t-cc: declared-name is hidden from the agent: "folder-name" is off in ~/.claude/settings.json
```

- A path below the home of the caller is written with `~`. It is shorter, and an approved proof (`factory-agents#R2.AC2`) counts one absolute path of a skill in the whole output.
- A name or a path with a character that does not print is quoted, because a skill is text of somebody else.
- `applySkills` hands the entries that it resolved to the plan of the row, with the row's own `skillOverrides` and their file. The search is not done twice.
- For pi, a small reader follows the rules of version 1.11.0 (`R3.AC3`, `C8`): the file or folder of the entry, an own `SKILL.md` that ends the search, Markdown files at the top only, no folder with a leading dot and no `node_modules`, a description that is there, the first of two equal names, and one file reached twice counted once.
- Front matter is read for three top-level keys: `name`, `description` and `disable-model-invocation`, plain, quoted or on several lines. It is no YAML parser.
- For Claude Code the reader takes `skillOverrides` and no other key of the operator's `settings.json`. For each of the two names, the row's own value wins when it has one.

### The command `agents skill <path>`

It takes the path of a skill, a file or a folder, needs no round, asks nothing of Core and writes nothing. For each skill of the path it prints four lines:

```text
declared-name: ~/.agents/skills/folder-name/SKILL.md
  author: no mark
  pi: turned off in ~/.pi/agent/settings.json
  claude: "folder-name" is off in ~/.claude/settings.json
```

- A mark is no failure: the exit status is 0. A path with no skill is refused with 1.
- For pi it reads the array `skills` of the `settings.json` in pi's agent folder (`PI_CODING_AGENT_DIR`, or `~/.pi/agent`), and applies the order of pi 1.11.0: `!pattern` turns off, `+path` turns on again, `-path` turns off for good. Paths are relative to that folder, or to `~/.agents` for a skill below it. A skill that is the same file as one in either folder, through a link, is checked under that name too.
- A settings file that is missing has no mark. One that cannot be read, is not JSON or has a pattern with `**`, braces or parentheses gives "not checked" with the file. So does a skill of a pi package, below `npm` or `git` in pi's agent folder, because the filters of packages are not read.
- It never prints another key, another skill or a pattern of a settings file.

### Shared files and merge order

`engineering-principles` is merged into this branch already.

| Other item | Shared files | Order |
| --- | --- | --- |
| `launch-safety` | `internal/agents/core_plan.go` (`preview`), the interview (question 22) and `PLAN.md` (Telemetry) | this one first. `launch-safety` has no approved requirements yet and waits for a decision of the operator. Its telemetry lines are about the round and stand outside the block of a row. If the order turns, the second one merges two separate additions |
| `herdr-observers` | the orchestrator's role, `PLAN.md` (Team), `running.md` | this one first. Other sections |
| `intent-and-reuse` | the roles, `PLAN.md`, the interview, `running.md`, `tests/formats.test.sh` | this one first: it uses the states and the records of "Choices" |

No role grows beyond its limit: the reviewer stays at 67 lines of 68, and the orchestrator goes from 72 to 74 of 80. `CHANGELOG.md` is written once for the whole delivery.

## Options Considered

1. **Chosen: one command that looks at a skill on both CLIs, and a preview that shows what a row gives.** The rule for the assistant has no cases, and the matching of patterns is tested code. It costs one read-only command.
2. **The preview alone.** It exists already. But it knows rows only: it cannot see a skill that the plan gives by path, which on Claude Code is the way for every skill outside its folder. And the approved text wants it silent after an `on` in the row (`R3.AC8`), the case where the operator's `off` is lost.
3. **The guide alone:** the assistant opens the settings files. No code, but those files can hold tokens, and `!pattern`, `+path` and `-path` of pi are easy to misread. A search for one name prints the whole of a file written on one line.
4. **A row refused when a skill is hidden or gives nothing.** Nobody could miss it. Rows that start today would stop, against `factory-agents#R2.AC2` and `R2.AC4`, and an allowed skill would hold an agent.
5. **Choices as events of the board, with a command of their own.** The states would be checked by code. The questions, answers and decisions of the board already carry them (`R4.AC9`), and a second record could differ from the first.
6. **The rules in each role.** No agent would have to look in the plan. It is four copies, and the reviewer has one line left.

## Simplicity And Elegance Review

- Removed: the list of skills in "Repositories", the block "Detected frameworks and skills" and the bullet "Name each skill" of the interview. "Choices" takes the place of the three.
- One reader of front matter and one reader of `skillOverrides` serve the preview and the command. Neither command knows the other.
- No new state, event, configuration or dependency. A reader for `**` and braces was left out: "not checked" costs one question.
- The first idea for findings 0.25 and 0.26 was a longer list of cases in the guide. Both findings came from a case that the list before them did not have, so the rule now depends on the skill and the CLI only.

A throwaway prototype in a clone supports the shape, about 400 lines with the texts above in place:

- The packages `agents`, `setup`, `view`, `checks`, `status` and `telemetry`, `tests/lint.sh`, `tests/formats.test.sh` and `tests/principles.test.sh` passed with no change to a test. `internal/cli` passed whole with the first form of the lines, and its tests of agents and help with the last.
- The first form of the lines broke the proof of `factory-agents#R2.AC2`, and is the reason for the `~`.
- Against the loader of pi 1.11.0 itself: 27 synthetic paths gave the same skills, names and marks. Of 12 settings, 10 gave the same answer and the two with `**` and braces gave "not checked". The loader ran with no network, a synthetic home, a synthetic working folder that is a repository root, and the real home closed to reading.
- With a canary value next to `skillOverrides` and `skills`, no output held it.
- Not in the prototype: a skill under a second name through a link, and "not checked" for a pi package. The guide in `references/` was not drafted there.

## Failure Modes And Tradeoffs

- **The assistant does not run the command.** Nothing fails. On Claude Code the preview still reports a hidden skill that a row names, unless the row has an `on`. Accepted: the state of a choice lives in the plan, which no command reads.
- **An agent does not follow a rule.** The texts are read in review, and `NFR3` says that a live model is not part of the evidence.
- **A later version of pi or Claude Code changes its rules.** The preview would be wrong and would still refuse nothing. The guide names the versions that were read.
- **What is not read:** settings of a project or an organization (`C9`), the project settings of pi, an `--agent-dir` in a row, ignore files (`C8`), and packages of pi that are installed from a local folder. The guide lists them next to the command.
- **Two equal names inside one folder:** pi takes the first in the order of the file system, and the preview in alphabetical order. The collision is reported in both cases, and the file that is kept can differ.
- **A very large folder as an entry** makes the preview slow. pi walks the same folder at each start.
- **A mark that appears after the check.** The preview is run again before each start, and `add --like` takes the row of another agent, so the guide asks for the command there too.
- **The path of a skill in a repository file.** The plan is a file of the round, and the rule of the plan against such paths in a repository stays. A design names the technology and the decision, not the file of a skill.
- **An older round or product** keeps its texts until the usual merge. A role without the section of the plan points at nothing, as for every rule that a role takes from the plan.

## Verification Plan

| What | Where it is observed |
| --- | --- |
| Preview and command | new `internal/agents/skills_test.go`: the output of the public functions with synthetic homes. The whole output is compared, so a missing or an extra line fails |
| Texts that a round gets, and the guide | new `internal/setup/choices_test.go`: a round made with the real `Run`, and the files of `references/`, with literal clauses |
| The board | the walk of `tests/formats.test.sh`: commands and examples come from the roles, and registered workers run them on the fake Core |
| What stays | `TestAgents_R2_*`, `TestCoreDryRunBoundaries`, `TestInstructionsHandoffGuidance` and `tests/lint.sh`, unchanged |
| Sense of the texts | the reading of the code review, against the acceptance checks |

The first two take seconds, the walk about 15 seconds. Nothing needs a network, a model or a personal folder. A later run of the loader of pi is no proof of a task: it needs an installed pi, and it keeps to a synthetic home and to working folders whose ancestors are synthetic too.

No proof shows that a live agent follows a text. No session of pi or Claude Code was started for this design.

### Testability Matrix

Review of the drafted design. Go 1.22 and Bash 3.2. Footprint: `internal/agents/kinds.go`, `internal/agents/core_plan.go`, `internal/cli/agents.go`, and the texts of the table in Architecture. "Guide" is `references/`, "round" is a folder that the test made.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | the guide, for the interview and for an item that joins | the clause on technologies with their file, in both places | stated by the criterion | example | inner loop | none |
| `R1.AC2` | the guide | the clause on candidates: words, place, upgrades | stated by the criterion | example | inner loop | none |
| `R1.AC3` | the guide | the clause on needs with their evidence | stated by the criterion | example | inner loop | none |
| `R1.AC4` | the guide | "unknown" for what could not be read | stated by the criterion | example | inner loop | none |
| `R2.AC1` | the guide | the three places in order, and where the search stops | stated by the criterion | example | inner loop | none |
| `R2.AC2` | the guide | no search outside for a name that is or may be private | stated by the criterion | example | inner loop | none |
| `R2.AC3` | the guide | the three results of a search, and shipped texts as facts | stated by the criterion | example | inner loop | none |
| `R2.AC4` | the guide | the clause that separates a skill from its technology | stated by the criterion | example | inner loop | none |
| `R3.AC1` | the guide | the three rows of the table, and when an installation is left | the table of the Introduction of the requirements | example | inner loop | none |
| `R3.AC2` | previews of `up` and `add` with one skill in both homes, two names, a folder of two, no name, a command | whole output, and an unchanged round folder | files that the test wrote | example | inner loop | none |
| `R3.AC3` | one entry for each case of the check, and both orders of a collision | the report or its absence, and the exit status | recorded from pi 1.11.0 | example | inner loop | G1 |
| `R3.AC4` | each value in each file, under each name; a mark in the front matter with an `on`; a missing, broken and unreadable file | the report or its absence | stated by the criterion | example | inner loop | G2 |
| `R3.AC5` | a preview with and without the variable | the line of the folder | stated by the criterion | example | inner loop | none |
| `R3.AC6` | the bullet on moving; a skill with two names, with the entry of the table on each CLI | the clause; two accepted previews with one declared name | the entries, written in the test | example | inner loop | none |
| `R3.AC7` | the guide | settling, a silent preview, required and allowed in one paragraph | stated by the criterion | example | inner loop | none |
| `R3.AC8` | `agents skill` on a skill marked by the author, on pi, on Claude Code, on both, on none; the guide | the line of each CLI; the rule before a row or a path, and the question | settings that the test wrote; for pi recorded from 1.11.0 | example | inner loop | G1, G3 |
| `R4.AC1` | the guide | the three states in both questions, a second question for a bare yes, the place before the queue, the exception in `running.md` | stated by the criterion | example | inner loop | none |
| `R4.AC2` | the plan of a round | the columns of the first table, and the bullet that fills it | stated by the criterion | example | inner loop | none |
| `R4.AC3` | the plan of a round | the rule on open | stated by the criterion | example | inner loop | none |
| `R4.AC4` | the plan of a round | the rule on declined, and the reason only when given | stated by the criterion | example | inner loop | none |
| `R4.AC5` | the orchestrator assigns with the example of its role | the board of the item; the clauses on state, waiting and a no | the example of the role, and stated by the criterion | example | checkpoint | G4 |
| `R4.AC6` | the four roles and the plan of a round | the sentence of each role and the rule it leads to; none in the monitor | stated by the criterion | example | inner loop | none |
| `R4.AC7` | the plan of a round | the rule on a skill that cannot be loaded | stated by the criterion | example | inner loop | none |
| `R4.AC8` | the plan of a round | the rule on allowed, for a technology and for a skill | stated by the criterion | example | inner loop | none |
| `R4.AC9` | the orchestrator asks a candidate, the assistant answers, the orchestrator assigns | question, answer and assignment on the boards | literal texts of the test | example | checkpoint | none |
| `R4.AC10` | a worker ends its step as blocked with a skill in the reason; a note alone | what the next `wait` of the orchestrator prints | literal reason of the test | example | checkpoint | G5 |
| `R4.AC11` | a candidate in the closing text of a worker and in the round of a reviewer; a note alone | what the next `wait` prints, and the board | literal sentence of the test | example | checkpoint | G5 |
| `R4.AC12` | the plan of a round; the guide for an item that joins | the second table; rows before the first step | stated by the criterion | example | inner loop | none |

- **G1, oracle, `R3.AC3` and `R3.AC8`:** the only description of what pi loads in the repository would be the new reader itself. Change, in Verification Plan: the expected values are recorded from the loader of pi 1.11.0 and written in the test with that version. They are not computed. Accepted.
- **G2, controllability, `R3.AC4`:** a file without read permission is readable for an administrator. Platform control: a folder named `settings.json` cannot be read by anyone. No design change. Accepted.
- **G3, observability, `R3.AC8`:** today nothing shows an exclusion of the operator for a skill that no row names. Change, in "The command `agents skill <path>`": its output. A canary next to the read keys shows that nothing else is printed. Accepted.
- **G4, observability, `R4.AC5`:** the role had no form for a choice in an assignment, so a test would use a text of its own. Change, in "The roles": an example between backticks that the walk takes from the role. Accepted.
- **G5, controllability, `R4.AC10` and `R4.AC11`:** the walk never waits, so it cannot tell an event that wakes from a note. Change, in Verification Plan: the walk runs `wait` with a limit of a few seconds as the orchestrator, once after the event and once after the note. Accepted.

Whether each clause makes sense together with the text around it is a judgment. The code review reads it, and no proof covers it.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | The guide of the assistant: discovery, and during the round; `choices_test.go` |
| `R2` | The guide of the assistant: discovery; `choices_test.go` |
| `R3` | The preview, The command `agents skill <path>`, How a CLI gets a skill, Who hid a skill; `skills_test.go`, `choices_test.go` |
| `R4` | The section "Choices" of the plan, The roles, Interview questions, During the round; `choices_test.go`, the walk of `formats.test.sh` |
| `NFR1` | An assignment names the choices of its step only, and no agent reads every skill at its start |
| `NFR2` | The rule on names that may be private; only `skillOverrides` and `skills` are read, and nothing else of a settings file is printed |
| `NFR3` | Verification Plan: synthetic homes, the fake Core, no model and no network |
| `C1`, `C2`, `C3` | Go standard library; one table for the two CLIs; the limits of the roles are unchanged |
| `C4`, `C5`, `C6` | Shared files and merge order |
| `C7` | The rules on dependencies and installations in the plan and the guide |
| `C8`, `C9` | The preview, and what is not read in Failure Modes |
