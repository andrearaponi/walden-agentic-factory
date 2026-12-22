---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-22T16:03:05Z
last_modified: 2026-12-22T16:03:05Z
approved_fingerprint: sha256:f6be2bb4b482a8b2a583fc12cc6fcfcdb3a78db179898a2188cbeb957f30d85e
source_requirements_approved_at: 2026-12-22T13:45:09Z
source_requirements_fingerprint: sha256:6b311fce04449d67628715604d227093526a9b0cf0762e75e7561a05edd443b3
---

# Feature Design

## Architecture

The assistant does the discovery from the guide, the plan holds the result, and an assignment carries it. The code only shows what cannot be seen by reading a row: which file each CLI gets, and who hid it.

| Part | What changes |
| --- | --- |
| `references/interview.md` | discovery starts from technologies, candidates and needs, and the choices are asked in two places |
| `references/agent-clis.md` | how each CLI gets a skill, how to read the preview, what to do with a hidden skill, moving a role |
| `references/running.md` | an item or a choice that appears during the round, and the limit of the advice on ambiguous answers |
| `assets/factory/PLAN.md` | a new part "Choices" in "Queue": two tables, and the rules for every agent. One sentence each in "Repositories" and "On Claude Code" |
| the roles | one sentence in the four working roles, two bullets in the orchestrator's |
| `SKILL.md`, `assets/factory/RETRO.md` | which skills the round judges, and by which number. `SKILL.md` also lists `agents skill` among the subcommands |
| `internal/agents`, `internal/cli/agents.go` | the preview shows the skills of a row. New read-only command `agents skill <path>...` |

### The part "Choices" of the plan

It is `### Choices`, the last part of the section "Queue", because it lasts as long as the queue. When a plan becomes the plan of a product, `factory-setup#R7.AC4` puts "Goal" and "Queue" back to the template, and the choices go with them. A section of its own would carry the states of one round into the next.

The first table has one row for each choice: choice, state, items, the operator's words, source, who gets it and how. For a skill the last cell also holds the yes to a way around a mark, with the mark. The second has one row for each need, with its evidence, and for each source that nobody could read. Every agent reads the plan before its first item, so the rules are written there once:

> Only the operator changes a state. What an agent does with a choice never does. An assignment gives the state of today, and this table can be older.
>
> - **Required:** the work uses it. When you cannot, end your step as blocked with the choice in the reason. When the operator already said what to do without it, write a note and go on that way. The orchestrator, which holds no step, asks. A required skill for an allowed technology binds only the work that uses the technology.
> - **Allowed:** use it or leave it out, and give the reason in the text that ends your step. Do not ask again, and write it neither as required nor as excluded. A technology is decided once for an item, by the spec agent in the design, or by the implementer when the item has no specification. A skill is decided by each agent for its own work.
> - **Declined:** for the items and the reason in the table, and no ban anywhere else.
> - **Open:** a question, neither required nor forbidden. Do not add it, and do not write that it is excluded. When the work reaches it, it is a decision that the operator reserved.
> - **A required skill, or an allowed one that you decide to use:** read it before the work it is for, not when you start. Load it by its name when your CLI lists it, and read the file when you have a path. When you cannot find or load it, or its way waits for the operator, install nothing and look for no other way: say which skill and where you looked, in a note when it is allowed, in the reason of the blocked step when it is required and your work needs it.
> - **A dependency:** a yes covers the one that the question named, for the items it named. Any other one to add or upgrade stays reserved.
> - **A candidate that neither this table nor the board has:** give its words and their place in the text that ends your step, or that submits your round. A note alone wakes nobody. Do not treat it as confirmed or declined.

The line of "Repositories" that listed the skills for the frameworks now points at "Choices", and keeps the sentence that the plan wins over a skill. "On Claude Code" tells an agent to load what the plan names with the Skill tool. It gets one more sentence: `One that "Choices" gives by its path is read as a file.`

### The roles

The spec writer, the implementer, the reviewer and the tester get one sentence at the end of a paragraph that exists:

> When your assignment names a choice of the operator, a technology or a skill, PLAN.md, "Choices", says how you follow it: read a required skill before the work it is for.

The orchestrator gets two bullets. The first stands after the one on `assign`, whose "not the work, role, or rules already in PLAN.md" stays as it is:

> - **A choice that concerns the step** (PLAN.md, "Choices") is the exception: name it with its latest state in `--text`, for example `Choices: Acme SDK allowed; skill declared-name required`. For a confirmed skill add what the plan gives for that agent: the name that it sees, or the path of its file, and always the path for an agent on Claude Code when the two names of the skill differ. Say so when the operator agreed to the path of a hidden one. The latest answer or decision of the operator gives the state, never what an agent did with the choice. For an allowed technology that the item has settled, name that decision too. While the way to a skill waits for the operator, say so and give no path. After a no, give what the operator said to do without it, and no path. When no choice concerns the step, say nothing about choices.
> - **A candidate that an agent reports,** and that neither PLAN.md nor the board has: ask it once, with the words and the place of its source, and with required, allowed and declined as options. It blocks only what cannot go on without it.

### The guide of the assistant

**Interview, discovery.** For each item: the technologies in use that it touches, with the file that shows each; the candidates, with the words of the source and their place; the needs, with their evidence; and what could not be read, as unknown. Then a skill for each entry: the repository, the installed skills, skills.sh, stopping at the first place that serves it. A text of `skills/` that already serves a need is shown as a fact and spares only the search outside the machine. A name that is not public, or that may not be, is never searched outside: the operator is asked whether they have a skill for it. The result of each search is one of three: found, none found, not searched and why. Finding a skill is no reason to adopt its technology.

**Interview, what the operator is shown.** The second block that opens Round C stays, and becomes "Technologies, needs and skills". It has one line for each technology in use, candidate and need: the item, what shows it, and the result of its search. For a skill that was found: where it is, who wrote it, what it ships, and what the plan overrides in it. For the others: none found, or the place that was not searched and why. A text of `skills/` that serves a need stands there as a fact. Question 13 is asked on this block. For an item that joins during the round, the message about that item has the same lines.

A source that nobody could read gets a question of its own, with question 6 or in that message: can the operator open it, or say what it proposes? Without an answer it goes in the plan as unknown.

**Interview, questions.** The candidates are asked in Round B, at the start of question 6 and before the queue is agreed, each with the dependency that it adds or upgrades. The skills are asked in question 13. Both ask for required, allowed or declined, and recommend one. A yes that does not say which is asked again, and no answer is open. The numbers of the questions stay.

**How a CLI gets a skill,** in `agent-clis.md`:

| Where the skill is | Row on pi | Row on Claude Code |
| --- | --- | --- |
| in the skills folder of Claude Code | the name of its folder | the name in its front matter. When its folder has another name, the plan and the assignment give the path of its file |
| only in `~/.agents/skills` or `~/.pi/agent/skills` | the name of its folder | nothing: the plan gives the path of its file |
| in a repository or elsewhere | its path, or the plan gives it | nothing: the plan gives the path of its file |

An installation is left for a skill that is not on the machine, or that must be in the list of the agent. It is a command that the operator runs or approves. The entry of a row can differ from the name that the agent sees: the preview shows both. Nobody has observed which of two different names Claude Code shows to an agent, and that is why such a skill goes by its path (`R4.AC5`). The bullet on moving a role says to take the entry from this table again, and to preview, before the agent starts.

**Who hid a skill (`R3.AC8`, findings 0.25, 0.26, 0.28 and 0.35 of the critical reading).** The author marks a file. The operator marks, for one CLI, the path or the name by which that CLI found the skill. Neither depends on how an agent gets the file, nor on what the operator said about the skill before. So there is one rule and no list of cases:

> Before an agent starts, run `bin/factory agents skill <path>...` on every file that it gets, and read the line of its CLI. The files are those that the preview shows for its row, base skills included, those of a `--skill` in its arguments, and those that the plan gives it by path. Run it again when a row or the plan gets another file.

One run can take the files of the whole team. The command itself looks for the other paths, names and copies of each skill, so a mixed team is no special case. The command does not read the row, so an `on` that is already there hides nothing. Nor does it read the plan.

What counts as an answer is said next to the rule. A yes to the use of a skill, from the interview or from the table of the team, is no yes to a way around a mark. Neither is an `on` in a row, also when the row comes from the product. Only a yes to that way around that mark counts, and the plan or the board records it with the mark. A base skill with a mark gets a row in "Choices".

| Mark | Ways around it, each only after a yes |
| --- | --- |
| the author's, on both CLIs | a path in the plan |
| the operator's, on Claude Code | an `on` in the row's own settings, or a path in the plan. An agent that already runs is started again after an `on`: only a start writes its settings |
| the operator's, on pi | the entry in the row, or a path in the plan. On pi a row loads a skill that the operator turned off, so the entry itself needs the yes. An agent that already runs is started again after an entry is added: pi reads `--skill` only at the start |

The question names the file and the mark, asks what to do without the skill if the answer is no, and says that the operator can also remove the mark. While it waits, the choice keeps its state. A required skill that the work of an agent needs holds the start of that agent. An allowed one is left out for that agent, which starts: until the answer, its entry on pi or its `on` on Claude Code is out of the row, also when it came with the product, and the choice stays in the plan. After the yes the entry goes back. From then on the preview of a pi row prints the same report at every start. A report is settled when the plan or the board has the yes to that way around that mark, and it does not open the question again. The guide says this in the same paragraph as "settle each reported entry before the start", so that the two are read together (`R3.AC7`). A line "not checked" is named to the operator and is no "no mark".

When no way is left to give an agent a confirmed skill, hidden or not, the operator is asked. The assistant does not give the skill up by itself, in the row or in the plan. An entry that is out of the row while a question waits is not given up.

**Writing the plan.** One bullet takes the place of "Name each skill that the operator added for a framework":

> **Fill "Choices":** a row for each choice of the interview, with its state, the operator's words, the source and the items, and for a skill the agents that get it and how; and a row for each need and each source that nobody could read. A skill that a row of the team already names and that its role does not need by itself, for example one that came with the product, is a choice of this round too: ask for its state in question 13 and give it a row. Without an answer it is open, and its entry leaves the row.

**During the round,** in `running.md`, "Changes of plan": for an item that joins, the same discovery, the message with its lines and its unknown sources, and its rows in "Queue" and "Choices" before its first step is assigned. The assistant tells the orchestrator to point at those rows, because an agent that kept its context does not read the plan again. An open candidate goes to the orchestrator, the only one that records a question. The assistant records the answer with `bin/factory answer`, or a decision that no question asked for with `bin/factory decide`: the state, the operator's words, the items and, for a skill, the agents and how each gets it. The line on ambiguous answers gets its exception: the state of a choice is asked again and never read into a yes.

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
  skill twin: twin, ~/.agents/skills/twin/SKILL.md
  ! t-pi: twin is turned off for pi in ~/.pi/agent/settings.json, and this row loads it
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
- On a pi row the preview also reports what the operator turned off for pi, with the reader of the command below. A row undoes such an exclusion, so without this line nobody would see it. When the settings of pi cannot be read in full, one line for the row says "not checked". When another copy is the one turned off, the line names that file. On a Claude Code row an `on` still leaves no report, as `R3.AC8` says, and the command is what shows the `off` below it.
- For Claude Code the reader takes `skillOverrides` and no other key of the operator's `settings.json`. For each of the two names, the row's own value wins when it has one.

### The command `agents skill <path>...`

It takes the paths of one or more skills, files or folders, needs no round, asks nothing of Core and writes nothing. For each skill it prints four lines:

```text
twin: ~/.claude/skills/twin/SKILL.md
  author: no mark
  pi: ~/.agents/skills/twin/SKILL.md has this name and is turned off in ~/.pi/agent/settings.json
  claude: "twin" is off in ~/.claude/settings.json
```

- A mark is no failure: the exit status is 0. When one of the paths has no skill the command refuses with 1, names it and prints nothing else.
- **pi.** It reads `skills` and `packages` of the `settings.json` in pi's agent folder (`PI_CODING_AGENT_DIR`, or `~/.pi/agent`). pi writes an exclusion relative to a base that depends on how it found the skill. Where the file is does not tell:

  | How pi 1.11.0 finds a skill | Where its exclusion is | Its base | The command |
  | --- | --- | --- | --- |
  | an entry of `skills` names its folder or its file, also below `~/.agents` or through a link | `skills` | pi's agent folder | applies it |
  | in `skills` of pi's agent folder | `skills` | pi's agent folder | applies it |
  | in `~/.agents/skills` | `skills` | `~/.agents` | applies it |
  | in a package from npm, from git or in a local folder | the filter of that package in `packages` | the folder of the package | not checked |
  | in the project of the working folder | the settings of the project | the `.pi` or `.agents` folder there | not read (Failure Modes) |

  The command finds the paths of the first three rows as pi does, in this order, and a path that two rows reach belongs to the first. On each path it applies the order of pi: `!pattern` turns off, `+path` turns on again, `-path` turns off for good, with the base of that path only. Two bases are never put together, because a `+path` for one would undo a `!pattern` that pi applies with the other. A file that pi finds nowhere is tried with both.
- **Another path or copy, on both CLIs.** The operator turns off one path on pi, and one name on Claude Code. The same skill can be there under another: the same file through a link, or another file with the same declared name. For pi the command looks at every path of the table, and for Claude Code at every skill and command of the searched folder, under its declared name and the name of its folder. When one of them is turned off, the line names it.
- **Claude Code.** It reads `skillOverrides`, under the declared name and the name of the folder. A Markdown file that is no `SKILL.md`, such as a command, is looked up under the name of the file too.
- **Not checked,** with the file and never as "no mark":
  - a settings file that is there and cannot be read, or is not the JSON that was expected;
  - an exclusion of pi that is more than a plain path with literal characters, `*` and `?`: with `**`, another sign of a pattern, a segment that is empty or `.`, a `..` after a name, or a `file:` URL. A `+path` or a `-path` that settles the skill is enough without it;
  - an entry of pi with `*` or `?` and no mark in front, because it leaves out what it does not match;
  - a skill that a package with a filter has too: below its folder, as the same file, or under the same declared name. A filter is a `skills` list, also an empty one, or `autoload: false`. When the folder of such a package is not found, every skill is not checked. A package with no filter excludes nothing;
  - a rule on `Skill` under `permissions.deny` of Claude Code. The command says that there is one, and does not work out which skill it denies.
- A settings file that is missing has no mark. The command never prints another key, another rule, a pattern or the source of a package, which can hold a token.

### Shared files and merge order

`engineering-principles` is merged into this branch already.

| Other item | Shared files | Order |
| --- | --- | --- |
| `launch-safety` | `internal/agents/core_plan.go` (`preview`), the interview (question 22) and `PLAN.md` (Telemetry) | this one first. `launch-safety` has no approved requirements and no code yet, and the operator's answer of 2026-12-22 on its tests does not change the order. Its telemetry lines are about the round and stand outside the block of a row. If the order turns, the second one merges two separate additions |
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

- Removed: the list of skills in "Repositories" and the bullet "Name each skill" of the interview. "Choices" takes the place of both. The block of the interview is widened and not replaced, because the operator reads it before there is a plan.
- One reader of front matter, one of `skillOverrides` and one of the exclusions of pi serve the preview and the command. Neither command knows the other.
- No new state, event, configuration or dependency. A reader for `**` and braces was left out: "not checked" costs one question.
- The first idea for findings 0.25 and 0.26 was a longer list of cases in the guide, and the second a check once for each confirmed skill. The second still assumed that a skill is one thing, with one mark and one yes. Finding 0.28 has three cases where it is not, so the rule is now about files, and about the yes to one way.
- The matching for pi still assumed that a skill lives in one of two folders, and that its folder tells the base of an exclusion. Finding 0.35 shows that `pi config` writes the base of the way in which pi found the skill. So the reader now follows the ways of pi, one base for each path. Trying both bases together is shorter, but it says "no mark" for `!x` with a `+skills/x` that pi does not apply, and "turned off" for a skill that pi loads. The same assumption was in the lookup for Claude Code, where the folder of the file gave the name: a link or a copy with another folder name was missed.
- The filters of packages are not applied: "not checked" costs one question, and an answer that was never compared with pi could be wrong in silence.

A throwaway prototype in a clone supports the shape, with the texts of the plan and the roles above in place:

- The packages `agents`, `setup`, `view`, `checks`, `status`, `telemetry` and `cli`, `tests/lint.sh`, `tests/formats.test.sh` and `tests/principles.test.sh` passed with no change to a test.
- The first form of the lines broke the proof of `factory-agents#R2.AC2`, and is the reason for the `~`.
- Against the loader of pi 1.11.0 itself, 26 synthetic paths gave the same skills, names and marks. Of 31 settings, with six skills each, 20 gave the same answer and 11 gave "not checked" for at least one skill. No "no mark" and no "turned off" was wrong, but none of them had an entry that `pi config` writes for a listed folder. The loader ran with no network, a synthetic home, a synthetic working folder that is a repository root, and the real home closed to reading.
- The revised reader gives the same results on the recorded outcomes of those 31 settings. It also agrees with the seven cases of finding 0.35 that were recorded from pi, with listed folders, a link and copies. In five the skill is turned off, four of them by the entry that `pi config` itself wrote, and in two it is loaded. pi was not run again.
- Two copies of a skill, a base skill that is turned off, a row with an `on`, a command file and a rule on `Skill` gave the lines described above. A canary value next to the keys that are read was in no output.
- A plan with filled choices went into a product and into the next round, and no old row was left.
- Not in the prototype: the guide in `references/`. Read in the code of pi and not compared with a run of it: the filters of packages, a `+path` written for the other base, and the unusual forms of a path that give "not checked".

## Failure Modes And Tradeoffs

- **The assistant does not run the command.** Nothing fails. The preview still reports a hidden skill that a row names, on both CLIs. What only the command shows is an `off` below an `on` in the row, and a skill that the plan gives by path. Accepted: the state of a choice lives in the plan, which no command reads.
- **An agent does not follow a rule.** The texts are read in review, and `NFR3` says that a live model is not part of the evidence.
- **A later version of pi or Claude Code changes its rules.** The preview would be wrong and would still refuse nothing. The guide names the versions that were read.
- **What is not read:** settings of a project or an organization (`C9`), the project settings of pi, an `--agent-dir` in a row, a `PI_CODING_AGENT_DIR` that only the Core server has, ignore files (`C8`), what the filter of a pi package leaves out, the plugins of Claude Code and their settings, and which skill a permission rule of Claude Code denies. The guide lists them next to the command.
- **Two equal names inside one folder:** pi takes the first in the order of the file system, and the preview in alphabetical order. The collision is reported in both cases, and the file that is kept can differ.
- **A very large folder as an entry** makes the preview slow. pi walks the same folder at each start.
- **A mark that appears after the check.** The preview is run again before each start, and `add --like` takes the row of another agent, so the guide asks for the command there too.
- **A choice that outlives its round.** The plan of a product is made from the plan of a round, and the next round starts from it. An old "declined" or "required" there would be a state that nobody gave for the new work. "Choices" is part of "Queue" for this reason, and a proof takes a filled plan through a product into a new round. The price: a product that wants its own wording of the rules in "Choices" loses it at that step, as it does today for the rest of "Queue". The rows of `team.tsv` do pass on, with their skills and with an `on`, and bring no yes and no state: the bullet of "Writing the plan" asks for both again.
- **One question too many.** The operator can turn off one copy of a skill only to avoid a double, or another skill that has the same name. The command reports it for the other one too, on both CLIs, and a package with a filter gives "not checked" in the same way. Each costs one question.
- **The path of a skill in a repository file.** The plan is a file of the round, and the rule of the plan against such paths in a repository stays. A design names the technology and the decision, not the file of a skill.
- **An older round or product** keeps its texts until the usual merge. A role without the section of the plan points at nothing, as for every rule that a role takes from the plan.

## Verification Plan

| What | Where it is observed |
| --- | --- |
| Preview and command | new `internal/agents/skills_test.go`: the output of the public functions with synthetic homes. The whole output is compared, so a missing or an extra line fails |
| Texts that a round gets, and the guide | new `internal/setup/choices_test.go`: a round made with the real `Run`, and the files of `references/`, with literal clauses. The same file takes a filled plan into a product and a new round |
| The board | the walk of `tests/formats.test.sh`: commands and examples come from the roles, and registered workers run them on the fake Core |
| What stays | `TestAgents_R2_*`, `TestCoreDryRunBoundaries`, `TestInstructionsHandoffGuidance` and `tests/lint.sh`, unchanged |
| Sense of the texts | the reading of the code review, against the acceptance checks |

Each clause that a test looks for is a text that this feature adds, and the test reads it where its reader does: the block of Round C, question 6 or 13, the part "Choices", or the bullet of a role. The walk shows what the commands do with a choice, and they do that today. So it proves no criterion alone: each row that uses the walk also has the clause that tells an agent to do it.

The first two take seconds, the walk about 15 seconds. Nothing needs a network, a model or a personal folder. A later run of the loader of pi is no proof of a task: it needs an installed pi, and it keeps to a synthetic home and to working folders whose ancestors are synthetic too.

No proof shows that a live agent follows a text. No session of pi or Claude Code was started for this design.

### Testability Matrix

Review of the drafted design. Go 1.22 and Bash 3.2. Footprint: `internal/agents/kinds.go`, `internal/agents/core_plan.go`, `internal/cli/agents.go`, `internal/setup/adopt.go` (read, not changed), and the texts of the table in Architecture. "Guide" is `references/`, "round" is a folder that the test made.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | the guide, for the interview and for an item that joins | the clause on technologies with their file, in both places | stated by the criterion | example | inner loop | none |
| `R1.AC2` | the guide | the clause on candidates: words, place, upgrades | stated by the criterion | example | inner loop | none |
| `R1.AC3` | the guide | the clause on needs with their evidence | stated by the criterion | example | inner loop | none |
| `R1.AC4` | the guide | "unknown" for what could not be read; its question, with question 6 and in the message for an item that joins | stated by the criterion | example | inner loop | none |
| `R2.AC1` | the guide | the three places in order, and where the search stops | stated by the criterion | example | inner loop | none |
| `R2.AC2` | the guide | no search outside for a name that is or may be private | stated by the criterion | example | inner loop | none |
| `R2.AC3` | the guide | the three results of a search, and shipped texts as facts, in the block that opens Round C and in the message for an item that joins | stated by the criterion | example | inner loop | none |
| `R2.AC4` | the guide | the clause that separates a skill from its technology | stated by the criterion | example | inner loop | none |
| `R3.AC1` | the guide | the three rows of the table, and when an installation is left | the table of the Introduction of the requirements | example | inner loop | none |
| `R3.AC2` | previews of `up` and `add` with one skill in both homes, two names, a folder of two, no name, a command | whole output, and an unchanged round folder | files that the test wrote | example | inner loop | none |
| `R3.AC3` | one entry for each case of the check, and both orders of a collision | the report or its absence, and the exit status | recorded from pi 1.11.0 | example | inner loop | G1 |
| `R3.AC4` | each value in each file, under each name; a mark in the front matter with an `on`; a missing, broken and unreadable file | the report or its absence | stated by the criterion | example | inner loop | G2 |
| `R3.AC5` | a preview with and without the variable | the line of the folder | stated by the criterion | example | inner loop | none |
| `R3.AC6` | the bullet on moving; a skill with two names, with the entry of the table on each CLI | the clause; two accepted previews with one declared name | the entries, written in the test | example | inner loop | none |
| `R3.AC7` | the guide | settling, a silent preview, required and allowed in one paragraph; the entry that is out of the row while an allowed skill waits; a report that a recorded yes settles; the question when no way is left | stated by the criterion | example | inner loop | none |
| `R3.AC8` | `agents skill` on a skill marked by the author, on pi, on Claude Code, on both, on none; for pi the entry that `pi config` writes for a skill of a listed folder, of a listed `~/.agents/skills` and of a link, and a `+path` for the other base; two copies and a link with another folder name on each CLI, a command file, a row with an `on`, a base skill of a pi row; each "not checked", with a local package; the guide | the line of each CLI, and the report of the pi row; the rule on every file, base skills included, and the yes that counts | settings that the test wrote; for pi recorded from 1.11.0, and for the `+path` of the other base the reading of its code | example | inner loop | G1, G3 |
| `R4.AC1` | the guide | the three states in both questions, a second question for a bare yes, the place before the queue, the exception in `running.md` | stated by the criterion | example | inner loop | none |
| `R4.AC2` | the plan of a round; a filled plan taken into a product and a new round | the columns of the first table; the bullet of "Writing the plan" that fills it, also for a skill that a row of the team already names; no old row in the new plan | stated by the criterion | example | inner loop | none |
| `R4.AC3` | the plan of a round | the rule on open | stated by the criterion | example | inner loop | none |
| `R4.AC4` | the plan of a round | the rule on declined, and the reason only when given | stated by the criterion | example | inner loop | none |
| `R4.AC5` | the orchestrator assigns with the example of its role | the board of the item; the clauses on state, two names on Claude Code, waiting and a no | the example of the role, and stated by the criterion | example | checkpoint | G4 |
| `R4.AC6` | the four roles and the plan of a round | the sentence of each role and the rule it leads to, by name and by path; none in the monitor | stated by the criterion | example | inner loop | none |
| `R4.AC7` | the plan of a round | the rule on a skill that cannot be loaded | stated by the criterion | example | inner loop | none |
| `R4.AC8` | the plan of a round | the rule on allowed, for a technology and for a skill | stated by the criterion | example | inner loop | none |
| `R4.AC9` | the orchestrator asks a candidate, the assistant answers, the orchestrator assigns; the role and the guide | question, answer and assignment on the boards; the bullet on a candidate, and who records what in "During the round" | literal texts of the test, and stated by the criterion | example | checkpoint | G6 |
| `R4.AC10` | a worker ends its step as blocked with a skill in the reason; a note alone; the plan of a round | what the next `wait` of the orchestrator prints; the rule on required | literal reason of the test, and stated by the criterion | example | checkpoint | G5, G6 |
| `R4.AC11` | a candidate in the closing text of a worker and in the round of a reviewer; a note alone; the plan of a round | what the next `wait` prints, and the board; the rule on a new candidate | literal sentence of the test, and stated by the criterion | example | checkpoint | G5, G6 |
| `R4.AC12` | the plan of a round; the guide for an item that joins | the second table; rows before the first step | stated by the criterion | example | inner loop | none |

- **G1, oracle, `R3.AC3` and `R3.AC8`:** the only description of what pi loads in the repository would be the new reader itself. Change, in Verification Plan: the expected values are recorded from the loader of pi 1.11.0 and written in the test with that version. They are not computed. Accepted.
- **G2, controllability, `R3.AC4`:** a file without read permission is readable for an administrator. Platform control: a folder named `settings.json` cannot be read by anyone. No design change. Accepted.
- **G3, observability, `R3.AC8`:** today nothing shows an exclusion of the operator for a skill that no row names. Change, in "The command `agents skill <path>...`": its output. A canary next to the read keys shows that nothing else is printed. Accepted.
- **G4, observability, `R4.AC5`:** the role had no form for a choice in an assignment, so a test would use a text of its own. Change, in "The roles": an example between backticks that the walk takes from the role. Accepted.
- **G5, controllability, `R4.AC10` and `R4.AC11`:** the walk never waits, so it cannot tell an event that wakes from a note. Change, in Verification Plan: the walk runs `wait` with a limit of a few seconds as the orchestrator, once after the event and once after the note. Accepted.
- **G6, observability, `R4.AC9`, `R4.AC10` and `R4.AC11`:** the commands behave this way today, so the walk passes without the feature. What the feature adds is the instruction. Change, in Verification Plan: the test also looks for the clause that gives it, in the role, the plan or the guide. Accepted.

Whether each clause makes sense together with the text around it is a judgment. The code review reads it, and no proof covers it.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | The guide of the assistant: discovery, the block and the questions, and during the round; `choices_test.go` |
| `R2` | The guide of the assistant: discovery, and what the operator is shown; `choices_test.go` |
| `R3` | The preview, The command `agents skill <path>...`, How a CLI gets a skill, Who hid a skill; `skills_test.go`, `choices_test.go` |
| `R4` | The part "Choices" of the plan, The roles, Interview questions, Writing the plan, During the round; `choices_test.go`, the walk of `formats.test.sh` |
| `NFR1` | An assignment names the choices of its step only, and no agent reads every skill at its start |
| `NFR2` | The rule on names that may be private; of a settings file only `skillOverrides`, `skills`, `packages` and the presence of a rule on `Skill` are used, and nothing of their content is printed but the name that is off and its mark |
| `NFR3` | Verification Plan: synthetic homes, the fake Core, no model and no network |
| `C1`, `C2`, `C3` | Go standard library; one table for the two CLIs; the limits of the roles are unchanged |
| `C4`, `C5`, `C6` | Shared files and merge order |
| `C7` | The rules on dependencies and installations in the plan and the guide |
| `C8`, `C9` | The preview, and what is not read in Failure Modes |
