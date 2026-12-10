---
name: walden-agentic-factory
description: "Sets up and runs an agentic software factory on Herdr: a team of coding agents, each in its own pane with one role (orchestrator, Walden spec writer, implementers that scale with the queue, reviewer, tester), that takes work items across one or more repositories from Walden specifications to reviewed, integrated and tested pull requests, while one person sets the goal and takes the reserved decisions. Use it whenever the user wants several agents to work in parallel on a backlog, a release, a milestone or a batch of issues, in any language: 'set up the factory', 'put a team of agents on these issues', 'orchestrate agents on these repositories', 'add another implementer', 'scale the agents', 'where is the factory at', 'run the retrospective'. It starts by asking what to work on, in which repositories and towards which goal. Not for one feature in one session (use the walden skill) nor for delegating one task to a sub-agent. Requires Herdr (HERDR_ENV=1) and the walden CLI."
license: Apache-2.0
metadata:
  short-description: A team of agents on Herdr that delivers a Walden backlog
  version: "0.4.0"
---

# Walden Agentic Factory

A factory is a small team of coding agents, each in its own Herdr pane with one role. It takes a list of work items from Walden specification to pull requests that were reviewed, integrated and tested together. One person, the operator, sets the goal and takes the decisions that are theirs.

You are the operator's assistant. You set the factory up, keep it moving, and are the one the operator talks to. Reply in the operator's language. Specifications, code, commits and pull requests follow each repository.

A factory pays for its coordination when there is parallel work: about five items or more, or work across several repositories. For one feature, use the `walden` skill in a single session.

## The cast

| Who | Does | Never |
| --- | --- | --- |
| **Operator** (the person) | sets the goal, answers the reserved decisions, merges | |
| **Assistant** (you) | the interview and the plan, the setup, status, carrying answers, scaling the team, every step that needs the operator's OK, the retrospective | implements items; decides for the operator |
| **Orchestrator** | prepares each item, hands work out through Herdr, records the state of the round, raises the operator's decisions | writes specifications or code; leaves work in flight with nothing to wake it |
| **Spec** | Walden requirements, design with a testability matrix, tasks; approves them by delegation | writes product code |
| **Implementer**, one or more | executes approved tasks with their proofs, commits locally | edits approved documents; pushes |
| **Reviewer** | reads each specification critically before its approval and before any code, reviews the code, reproduces bugs when free, checks merge resolutions | edits anything |
| **Tester**, from integration | follows the manual checklist on the integrated build, as a user would | repairs what fails |

Why it is cut this way:
- **Spec and reviewer are different agents.** A second reader finds what the writer cannot see. In the round these rules come from, almost every major problem was found while reading a specification, before any code existed.
- **The orchestrator has its own context.** Dispatching fills a context quickly. A worker that also dispatched would lose the thread of its own item.
- **You stay outside the pipeline.** The operator always finds someone free, and everything with an effect outside the machine passes through one place: you, after their OK.

## The round, step by step

### 1. Preflight

```bash
test "${HERDR_ENV:-}" = 1 && herdr agent list >/dev/null && echo "herdr: ok"
walden version
command -v git python3
```

When you are not inside Herdr, stop and say so: the factory needs panes that it can prompt and read. For Herdr commands this file does not show, load the `herdr` skill. The agents need the `walden` and `walden-testability` skills; the orchestrator needs `herdr`. The agents run on pi, on Claude Code, or on both in one team: [references/agent-clis.md](references/agent-clis.md) says what differs.

### 2. Interview, plan, OK

Read [references/interview.md](references/interview.md) and follow it. In short:

1. Ask the two things only the operator knows: **what to work on** and **in which repositories**.
2. Discover everything else you can by reading: the repositories' rules, their checks and CI, the Walden state, the issues, the available agent CLIs (`herdr integration status`), installed and framework skills, and what already runs on the machine, other factories included.
3. Grill what is left in focused rounds, one decision area at a time: **the goal**, **the work**, **the team (harness/CLI, model, effort/thinking, and additional skills per role)**, and **the rules of engagement and delivery**. Give every question a recommended answer, and never silently assume the current CLI, default models, effort levels, or skills.
4. Choose the names with the operator: a short prefix for the agents and the label of their tab. Agent names are unique in a Herdr session, so look at `herdr agent list` first.
5. Write the plan and show it on one screen: the goal, the items, the full team table (`Agent | Role | Harness (CLI) | Model | Effort | Skills`), what the agents may not do, and what you will come back to ask.
6. Get an explicit OK before you start any agent. From that moment the round costs money.

Every question you do not settle here comes back during the round as a blocking question, with agents waiting on it.

### 3. Build the factory

A round has two folders, both outside every repository of the product.

**The factory of the product** lasts from round to round. It holds the way of working on that product: its plan, its team, its hooks, checks and scripts, and what its rounds taught. The people who work on the product share it, and its retrospectives change it. Its `README.md` says what goes where. A product that has none gets one before its first round, with the first command below, or with the second when it already had a round:

```bash
SKILL=<the folder of this skill>
"$SKILL/scripts/factory-init.sh" --new-product <product-dir>
"$SKILL/scripts/factory-init.sh" --new-product <product-dir> --from <the factory folder of that round>
```

The second command lists what only a person can decide: read the list with the operator. In the files of `<product-dir>/factory/` the folder of a round is written `{{FACTORY}}`, its name `{{NAME}}`, and an agent `{{PREFIX}}reviewer`: each round fills in its own. Keep them when you edit those files.

**The factory folder** is the work folder of one round, made from this skill and from the product:

```bash
"$SKILL/scripts/factory-init.sh" <factory-dir> --product <product-dir> --name "<round>" --prefix <prefix>
cd <factory-dir>
```

The command refuses while a round of the product is not closed. It also refuses when a file of the product is behind this skill: `--update-product <product-dir>` merges what the skill changed, for the operator to read and commit. Without `--product` the command makes a factory folder from the templates alone. That is enough for a trial, and the retrospective of that round has no factory of a product to change.

Fill from the interview. What lasts is written in the product, with the operator's OK, before the factory folder is made: the repositories and their checks, the rules, the team. What is of this round is written in the factory folder: the goal, the queue, the names.
- `PLAN.md`: every `<…>`. It is the contract that each agent reads first, so write commands, not descriptions.
- `team.tsv`: one row per agent, with its CLI, its model and the skills it may use. [references/agent-clis.md](references/agent-clis.md) has the row of each CLI.
- `factory.env`: the branch prefix and the tab label.
- `hooks/`: the pre and post hooks of each exclusive resource (`hooks/README.md` has an example). They last: in the product, `factory/hooks/`.
- `checks/`: what only this product needs to see or to refuse. `bin/status.py` puts the lines of a status check under Attention, and `bin/preflight-delivery.sh` lets a delivery check refuse a head (`checks/README.md` has an example of each). They last too: `factory/checks/`.
- `RETRO.md`: copy the goal into "Goal and cost". Copy into "To judge in this round" the actions of the last retrospective, which the product keeps in `rounds/`, the rules of [references/lessons.md](references/lessons.md), section 12, which no round has judged yet, and each skill that the operator added for a framework.

Several factories can work on one machine, in the same Herdr session. Each has its own folder, its own tab and its own agent names: `<prefix>-orchestrator`, `<prefix>-spec` and so on. `bin/agents.py` refuses a name that another agent of the session already uses, and treats as its own only the agents it started. What the factories share is the machine: its capacity, and the locks of the exclusive resources, which are machine-wide.

Then start:

```bash
bin/worktree.sh main <repo> <checkout>       # once per repository: a clean checkout of the base
bin/agents.py up --dry-run                   # the commands it will run, and that the names are free
bin/agents.py up                             # a new Herdr tab with the team
bin/agents.py list                           # the names to use with herdr
herdr agent prompt <prefix>-orchestrator "Read <factory-dir>/PLAN.md and start."
```

### 4. Run the round

The factory now works by itself. Its state is a log of events, `board/events.jsonl`, which only `bin/factory` writes: `board/STATUS.md` and the item boards are views of it, and neither you nor an agent edits them. [references/running.md](references/running.md) has the details of what follows.

- **Status.** When the operator asks, run `bin/status.py` and answer in their language: a short table of the items by state, each blocking question with its options and your recommendation, an estimate, and whatever the script lists under Attention.
- **A page for the operator.** When they want to look themselves: `bin/view.py --open`, in a pane inside Herdr, shows the same in the browser and reads it again by itself. Name the folders of the other factories of the machine after it, and one page has them all. It only shows: an answer still comes to you.
- **Wait for what is yours.** Run `bin/factory wait` in the background: it returns for a question, a merge request, or an agent that has stopped with its step open. `bin/factory inbox` prints what is new without waiting.
- **Check before you ask.** Before a question reaches the operator, verify what you can verify yourself, and say what you found. A recommendation with its evidence gets a one-word answer.
- **Record the answers.** `bin/factory answer <n> --text "<the answer>" --by operator`, with `--changed` when it is not the recommended one. The command tells the orchestrator.
- **Approve through the command.** When the plan gives you the phase approvals: `bin/factory approve <item> <phase>`. It approves a design or a task plan only after the reviewer's round 0, and only the text that round 0 read. When it refuses, the phase goes to the reviewer first.
- **Scale the team.** When items with an approved specification wait for an implementer: `bin/agents.py add implementer3 --like implementer`, then tell the orchestrator. When implementers wait for specifications: `bin/agents.py add spec2 --like spec`. `bin/agents.py remove <name>` when its queue is empty. The script takes the names with or without the factory's prefix.
- **Watch for stalls.** Nobody working while items are open means the orchestrator ended its turn with no wait running: prompt it with what has finished. An agent in the `blocked` state has a question in its pane: read it and bring it to the operator.
- **Stop and resume.** To stop the factory, for the night, a restart or a budget that is reached, have the orchestrator hold: the workers leave a `wip:` commit and a Handover on the item's board. After a stop of any kind, start the agents that are not running, and have the orchestrator resume from the boards. After a usage limit of the session the workers go on by themselves at the reset; the orchestrator, when its turn ended there, needs that prompt.
- **Change the process only by a decision of the operator.** Update `PLAN.md`, record it with `bin/factory decide --by operator` and `bin/factory signal`, and tell the orchestrator.

### 5. Integrate and test

Items that pass alone can fail together. Follow [references/integration-and-delivery.md](references/integration-and-delivery.md):

1. Merge the ready items in local integration branches that are never pushed, in the order of delivery, and check them together. Start as soon as two items are ready; do not wait for the last one. The build and the end-to-end suite of an integration worktree run in one call of the lock, and nobody merges there while a command holds it.
2. Have the reviewer check every conflict resolution.
3. Test the integrated build by hand, with a tester agent that follows a checklist and built none of it.
4. When the test runs on the operator's own environment: back it up first, read the backup back, and deploy only after their go. You do this, not the factory.
5. Fixes go to the items' branches, then into the integration again.

### 6. Deliver

1. Agree the shape of the pull requests: one per repository from the integration branch when the items are many or touch the same files, otherwise one per item.
2. Commit everything else that the repository still gets: the documentation, its screenshots, the ticks of a changelog. The plan names the last of them. Have the reviewer read these changes, and have what it finds fixed, before the final verify.
3. Validate the specifications with the Walden version of each repository's CI: `bin/validate-ci-walden.sh <worktree>`.
4. Have the final verify run, as the last commit. On a merged tree the evidence of the items is stale, and any commit after the verify makes it stale again. One run can take hours: the plan has the time.
5. Check each head you are about to push: `bin/preflight-delivery.sh <worktree> --all`. It refuses a tracked file that names this machine or the factory folder, and Walden evidence older than the last commit.
6. Write each description with a section per item: what changes, how it was verified, what is not verified.
7. Show the descriptions to the operator. After their OK, you push and open the pull requests. The operator merges, and a pull request merges only when every CI job has finished: while one is pending or running, tell the operator to wait, and explain every red one.
8. After the merge, prove that the base branch is what was tested: the same tree, and the end-to-end suite when CI does not run it.

### 7. Retrospective

When the round is over:

1. `bin/metrics.py` for the numbers of the items, and the agents' usage for the cost (`bin/session-costs.py`, for agents on pi and on Claude Code).
2. Fill the analysis sections of `RETRO.md` from the signals: what went wrong and why, what almost went wrong, what works, what is not worth it, where the operator was needed. Give every line of "To judge in this round" its result: kept, changed or dropped.
3. With the operator, choose three to five actions, each with an owner and a way to check it in the next round. Take each at the highest level that the factory of this product holds, as `skills/correct/SKILL.md` of the factory folder says: a hook, a check or a script of its own, a field or a line of its plan, and a sentence in a role last.
4. Log what belongs to a repository with `walden lesson log`, and propose its fix as a maintenance item of the next round: the retrospective changes no repository. What belongs to the factory of this product is written in it, in step 6.
5. Never edit this skill: not its repository, and not the installed copy. A round is the evidence of one product, and the next install replaces a copy that was edited. Write what the round would teach the skill in `RETRO.md`, "To propose to the skill": each lesson with its evidence, and with the script, the check or the text that could hold it. Propose a lesson only when it will still hold in six months and would change what an agent does. A rule of the skill that the round judged goes there too, with its number. Show the list to the operator. Whether a proposal reaches the people who maintain the skill is the operator's decision: after their OK, an issue in the repository of the skill, https://github.com/andrearaponi/walden-agentic-factory.
6. Close the round. A product that has no factory yet gets one out of this round first: `factory-init.sh --new-product <product-dir> --from <factory-dir>`. Write in the factory of the product what the actions change: edit its file in `<product-dir>/factory/`, or bring a file that this round changed or wrote with `factory-init.sh --take <path> --from <factory-dir> --product <product-dir>` (pass `--update` when `<product-dir>/factory/` already has that file), which puts the placeholders back. A lesson about working on the product is a row of its `LESSONS.md`. Then run `bin/factory close`, with `--product <product-dir>` in a folder that was made without one. It keeps `RETRO.md`, the plan and the numbers of the round in the product, and lists the worktrees that are not needed any more, each with what git ignores in it. Show that list to the operator. After their OK, stop the agents (`bin/agents.py remove <name>`) and run it again with `--remove-merged`: it removes what the run before listed, and nothing while an agent of the factory runs. While telemetry is enabled, the first run of `bin/factory close` names on standard error each Claude Code agent whose session is still open: the cost of the sessions still open is written when their agents stop, and reaches the export of the second run, after `bin/agents.py remove`. Show the operator what changed in the product folder, and commit it there after their OK.

## What holds a factory together

Each rule is here because breaking it cost hours. [references/lessons.md](references/lessons.md) has the evidence.

1. **The operator's answers are the critical path.** Agents wait for a person far longer than a person waits for agents. So: questions come with options and a recommendation, a blocking question notifies at once, foreseeable decisions are raised before the operator leaves, and non-blocking ones, with every choice that can be undone inside the worktrees, are decided by default and listed at the end.
2. **The team is sized on the queue.** Implementation is the longest phase. One implementer with six items waiting, next to an idle spec writer and an idle reviewer, is the commonest waste. Add implementers while the queue lasts. The queue can also be one phase earlier: one spec writer with six features to specify keeps the implementers waiting.
3. **A specification is read critically before any code,** and before its design and its task plan are approved: `bin/factory approve` and `bin/approve.sh` refuse a text that the reviewer's round 0 did not read. An approval given before that reading was given twice. The proofs are run once before the reading. A proof must measure the effect that the criterion names, not that an option was set.
4. **One writer per worktree, and never the operator's checkouts.** The stash, the index and the branches of a checkout are shared in ways that surprise.
5. **Exclusive resources go through the lock,** and the lock is the machine's: every factory on it waits for the same one. Two end-to-end runs at once fail in ways that look like bugs. A holder that stops before its hooks finished leaves the resource marked dirty, not free. A worktree that several agents use is built through the lock too, and its head does not move under a run.
6. **Integrate early, and test the whole with fresh eyes.** Problems between items appear only when the items meet.
7. **The orchestrator never leaves work in flight with nothing to wake it.** It waits with `bin/factory wait`, and may end its turn only while that wait runs in the background and calls it again. The status view shows a factory that stopped.
8. **Nothing leaves the machine without the operator's OK,** and it leaves through you: pushes, pull requests, comments, anything on real services or on the operator's own environment. A head is checked by a script before it leaves: three readers approved ten lines that held the path of the operator's home. The final verify is its last commit: three images committed after it cost a second run of two hours.
9. **The process changes by decision, not by drift.** Signals are logged as they happen and judged at the end. A retrospective changes the factory of its product, and never this skill.

## Scripts

`scripts/factory-init.sh` copies the others into the factory's `bin/`, so that the agents call them by a fixed path, and puts next to them `bin/factory`, the program built from `cmd/factory`. Each prints its usage with `--help`.

| Script | Used by | What it does |
| --- | --- | --- |
| `scripts/factory-init.sh` | you | creates the factory folder of a round, from `assets/factory/` and from the factory of the product (`--product`); makes the factory of a product (`--new-product`, also `--from` the folder of a round), brings a file of a round into it (`--take`), and merges into it what the skill changed (`--update-product`) |
| `bin/agents.py` | you | `up`, `add`, `remove`, `list`: the agents and their panes in Herdr; refuses a name already used in the session, and a row that would start an agent of pi or of Claude Code without its role; gives each agent only the skills of its row |
| `bin/worktree.sh` | orchestrator, you | `main`, `add`, `integration`, `list`: worktrees and their branches; refuses a branch name already in use |
| `bin/status.py` | you | agents, items, questions, locks, last events, and what needs attention, the factory's own status checks included. `--json` prints the same as data, for a page or another program; `--for operator|assistant` lists only the questions for that audience |
| `bin/view.py` | you, for the operator | a page in the browser with what `bin/status.py` knows of this factory and of the others that are named: the questions and for how long they have waited, the items, the agents; it changes nothing, and listens on 127.0.0.1 alone |
| `bin/factory` | every agent, you | writes the log of the round and the boards made from it: `item add`, `assign`, `done`, `blocked`, `paused`, `review submit`, `ask`, `answer`, `approve`, `merge request`, `merge done`, `signal` and the rest; `wait`, `inbox` and `show` read it. `bin/factory help <role>` lists the commands of a role |
| `bin/approve.sh` | the spec agent, when the approvals are delegated to it | approves a phase of a specification with Walden; refuses a design or a task plan that the reviewer's round 0 did not read, or in which it found a blocker or a major |
| `bin/wait.py` | orchestrator | the fallback of `bin/factory wait`: waits until an agent stops working or a board says DONE or BLOCKED |
| `bin/notify.sh` | orchestrator, you | tells the operator that a decision waits |
| `bin/with-lock.sh` | workers; you, to recover | runs a command while holding an exclusive resource of the machine, with pre and post hooks; calls that wait get the lock first come, first served, a call that asks again after a release goes behind them, and a waiting call that has ended loses its turn; `--timeout` bounds the wait for the lock to the second, whatever `--poll` is; `--run-timeout` ends a command that can hang, with its whole process group, so the post hook still runs; `--recover` and `--clear` free a resource that a dead holder left dirty |
| `bin/validate-ci-walden.sh` | you | validates a worktree's specifications with the Walden version its CI pins |
| `bin/preflight-delivery.sh` | orchestrator, you | refuses a head that names this machine or the factory in a tracked file, that differs from its worktree, or whose Walden evidence is stale: on an item before "ready", on a head before the push |
| `bin/metrics.py` | you | the numbers of the round, for the retrospective |
| `bin/close.py` | you | closes a round: keeps its `RETRO.md`, its plan and its numbers in the factory of its product, and lists the worktrees that are not needed any more; `--remove-merged` removes those that the run before listed, and none while an agent of the factory runs |
| `bin/session-costs.py` | you | what each agent used and cost, read from the sessions of pi and of Claude Code; `--since` for what was used after a time |
| `bin/telemetry.py` | the other scripts, you | sends what a round does to an OpenTelemetry collector, when `OTEL_EXPORTER_OTLP_ENDPOINT` is set: `--once` sends the spool once, `--daemon` keeps sending (`bin/agents.py up` starts it), `--stop` ends it, `--status` tells its state, `--sample` reads the boards and `bin/status.py --json` into the spool once. Its code is in the modules `bin/telemetry_*.py` next to it, which it imports and nobody runs |
| `bin/telemetry-hook.sh` | `bin/with-lock.sh`, `bin/approve.sh`, `bin/preflight-delivery.sh`, `bin/notify.sh` | a file that these scripts source and nobody runs, so it has no `--help`: it appends a record to the spool without touching the network, and does nothing when telemetry is off |

Telemetry is off until `OTEL_EXPORTER_OTLP_ENDPOINT` is set, in the environment or in `factory.env`. Sending it to a collector that is not on this machine, and choosing `full` capture, are decisions of the operator, as rule 8 says. [references/running.md](references/running.md), section 11, has the settings, the daemon, and every name that a round exports.

## Borrowed skills

`assets/factory/skills/` holds procedures taken from someone else's practice and adapted. `scripts/factory-init.sh` copies them into the factory's `skills/`, and a role sends an agent to one by its path. [assets/factory/skills/README.md](assets/factory/skills/README.md) says where each comes from and what was changed.

| Skill | Used by | For |
| --- | --- | --- |
| `blast-radius` | reviewer, at round 0; you, before a question reaches the operator | what a change can break somewhere else, and the one fact it is safe because of, proven by a run |
| `create-verification-skill` | implementer, in a maintenance item | a verify skill for a repository that has none: how to launch the application, check which build is running, drive it and keep the evidence, proven once by running it |
| `maintain-verification-skill` | implementer; reviewer, when free | the audit that keeps a repository's verify skill true as the application changes |
| `correct` | you, at the retrospective | the level of each action: a script or a check before a sentence, for the factory and for each repository |
| `benchmark-checklist` | spec and reviewer, only for a criterion that states a measured number | seven questions that a number answers before anyone acts on it |
| `technical-writing`, `unslop` | you, for the descriptions of pull requests and for long reports | text that is understood at the first reading, without the marks of generated prose |

## References

- [references/interview.md](references/interview.md): what to discover, what to ask, how to size the team and write the plan.
- [references/running.md](references/running.md): status reports, the operator's questions, scaling, stalls, care of the machine.
- [references/agent-clis.md](references/agent-clis.md): the agent CLIs, pi and Claude Code: the row of each in `team.tsv`, what stops an agent, usage limits, and what to find out before another CLI joins.
- [references/integration-and-delivery.md](references/integration-and-delivery.md): integration branches, the manual test, backups, pull requests, the check after the merge.
- [references/lessons.md](references/lessons.md): what the first rounds taught, with their numbers.
