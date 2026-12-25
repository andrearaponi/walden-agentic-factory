---
name: walden-agentic-factory
description: "Sets up and runs an agentic software factory on Herdr Core: a team of coding agents, each in its own terminal with one role (orchestrator, Walden spec writer, implementers that scale with the queue, reviewer, tester), that takes work items across one or more repositories from Walden specifications to reviewed, integrated and tested pull requests, while one person sets the goal and takes the reserved decisions. Use it whenever the user wants several agents to work in parallel on a backlog, a release, a milestone or a batch of issues, in any language: 'set up the factory', 'put a team of agents on these issues', 'orchestrate agents on these repositories', 'add another implementer', 'scale the agents', 'where is the factory at', 'run the retrospective'. It starts by asking what to work on, in which repositories and towards which goal. Not for one feature in one session (use the walden skill) nor for delegating one task to a sub-agent. Requires hc and the walden CLI."
license: Apache-2.0
metadata:
  short-description: A team of agents on Herdr Core that delivers a Walden backlog
  version: "0.11.0-rc.1"
---

# Walden Agentic Factory

A factory is a small team of coding agents, each in its own Herdr Core terminal with one role. It takes a list of work items from Walden specification to pull requests that were reviewed, integrated and tested together. One person, the operator, sets the goal and takes the decisions that are theirs.

You are the operator's assistant. You set the factory up, keep it moving, and are the one the operator talks to. Reply in the operator's language. Specifications, code, commits and pull requests follow each repository.

A factory pays for its coordination when there is parallel work: about five items or more, or work across several repositories. For one feature, use the `walden` skill in a single session.

## The cast

| Who | Does | Never |
| --- | --- | --- |
| **Operator** (the person) | sets the goal, answers the reserved decisions, merges | |
| **Assistant** (you) | the interview and the plan, the setup, status, carrying answers, scaling the team, every step that needs the operator's OK, the retrospective | implements items; decides for the operator |
| **Orchestrator** | prepares each item, hands work out with `bin/factory assign`, records the state of the round, raises the operator's decisions | writes specifications or code; leaves work in flight with nothing to wake it |
| **Spec** | Walden requirements, design with a testability matrix, tasks; approves them by delegation | writes product code |
| **Implementer**, one or more | executes approved tasks with their proofs, commits locally | edits approved documents; pushes |
| **Reviewer** | reads each design and task plan, and requirements with a risk or a doubt, critically before their approval and before any code, reviews the code, reproduces bugs when free, checks merge resolutions | edits anything |
| **Tester**, from integration | follows the manual checklist on the integrated build, as a user would | repairs what fails |

Why it is cut this way:
- **Spec and reviewer are different agents.** A second reader finds what the writer cannot see. In the round these rules come from, almost every major problem was found while reading a specification, before any code existed.
- **The orchestrator has its own context.** Dispatching fills a context quickly. A worker that also dispatched would lose the thread of its own item.
- **You stay outside the pipeline.** The operator always finds someone free, and everything with an effect outside the machine passes through one place: you, after their OK.

## The round, step by step

### 1. Preflight

```bash
hc --version
hc --skill
walden version
command -v git
```

Use the `herdr-core` skill and the installed `hc --skill` manual. You can work from a shell or an ordinary local Core terminal. Keep the same Core selection throughout. A live request can wake Core. You need no graphical app.

Check each selected CLI with `command -v pi` or `command -v claude` and its version. Confirm root OSC 7501 status support without starting a model. Check the skills in [references/agent-clis.md](references/agent-clis.md), including `walden` and `walden-testability`. The orchestrator needs `herdr-core`. Do not use the general Core instructions to launch helpers or replace `bin/factory wait`.

Finish any TUI round with its original binary. Never convert its registrations. Review product template changes with the operator before starting a new round.

### 2. Interview, plan, OK

Read [references/interview.md](references/interview.md) and follow it. In short:

1. Ask the two things only the operator knows: **what to work on** and **in which repositories**.
2. Discover everything else you can by reading: the repositories' rules, their checks and CI, the Walden state, the issues, the available agent CLIs, the installed skills and those for the technologies and needs of the items, and what already runs on the machine, other factories included.
3. Grill what is left in focused rounds, one decision area at a time: **the goal**, **the work**, **the team (harness/CLI, model, effort/thinking, and additional skills per role)**, and **the rules of engagement and delivery**. Give every question a recommended answer, and never silently assume the current CLI, default models, effort levels, or skills.
4. Propose a short prefix for agent names. Names must be unique among live local terminals. Tell the operator before you use `hc ls` to check names because it can wake Core.
5. Write the plan and show it on one screen: the goal, the items, the full team table (`Agent | Role | Harness (CLI) | Model | Effort | Skills`), what the agents may not do, what the plan leaves out or changes of what was asked, and what you will come back to ask.
6. Get an explicit OK before you start any agent. From that moment the round costs money.

Every question you do not settle here comes back during the round as a blocking question, with agents waiting on it.

### 3. Build the factory

A round has two folders, both outside every repository of the product.

**The factory of the product** lasts from round to round. It holds the way of working on that product: its plan, its team, its hooks, checks and scripts, and what its rounds taught. The people who work on the product share it, and its retrospectives change it. Its `README.md` says what goes where. A product that has none gets one before its first round, with the first command below, or with the second when it already had a round:

```bash
SKILL=<the folder of this skill>
"$SKILL/scripts/factory" init --new-product <product-dir>
"$SKILL/scripts/factory" init --new-product <product-dir> --from <the factory folder of that round>
```

The second command lists what only a person can decide: read the list with the operator. In the files of `<product-dir>/factory/` the folder of a round is written `{{FACTORY}}`, its name `{{NAME}}`, and an agent `{{PREFIX}}reviewer`: each round fills in its own. Keep them when you edit those files.

**The factory folder** is the work folder of one round, made from this skill and from the product:

```bash
"$SKILL/scripts/factory" init <factory-dir> --product <product-dir> --name "<round>" --prefix <prefix>
cd <factory-dir>
```

The command refuses while a round of the product is not closed. It also refuses when a file of the product is behind this skill: `--update-product <product-dir>` merges what the skill changed, for the operator to read and commit. Without `--product` the command makes a factory folder from the templates alone. That is enough for a trial, and the retrospective of that round has no factory of a product to change.

Fill from the interview. What lasts is written in the product, with the operator's OK, before the factory folder is made: the repositories and their checks, the rules, the team. What is of this round is written in the factory folder: the goal, the queue, the names.
- `PLAN.md`: every `<…>`. It is the contract that each agent reads first, so write commands, not descriptions.
- `team.tsv`: one row per agent, with its CLI, its model and the skills it may use. [references/agent-clis.md](references/agent-clis.md) has the row of each CLI.
- `factory.env`: the branch prefix and the agent prefix.
- `hooks/`: the pre and post hooks of each exclusive resource (`hooks/README.md` has an example). They last: in the product, `factory/hooks/`.
- `checks/`: what only this product needs to see or to refuse. `bin/factory status` puts the lines of a status check under Attention, and `bin/factory preflight` lets a delivery check refuse a head (`checks/README.md` has an example of each). They last too: `factory/checks/`.
- `RETRO.md`: copy the goal into "Goal and cost". Copy into "To judge in this round" the actions of the last retrospective, which the product keeps in `rounds/`, the rules of [references/lessons.md](references/lessons.md), section 12, which no round has judged yet, and each skill of the plan's Choices.

Each round has its own folder and launch register. Names can include a prefix such as `wf-`. Never infer ownership from a name or address. Use the round's `bin/factory` for every read, send and removal. Rounds share machine capacity and exclusive resource locks.

Preview first. A shell preview leaves names unchecked. Inside Core the preview checks live names. Before that OK, settle what the preview says of the skills ([references/agent-clis.md](references/agent-clis.md), section 5). Do not run the live start before the operator's OK.

```bash
bin/factory worktree main <repo> <checkout>  # once per repository: a clean checkout of the base
bin/factory agents up --dry-run
bin/factory agents up                        # also starts or reuses the detached watcher
bin/factory agents list
bin/factory agents send orchestrator --text 'Read PLAN.md and start.'
```

`bin/factory agents up` starts `bin/factory serve` detached whether telemetry is enabled or disabled. It watches for stalled holders, waiting blocking questions, and open merge requests, and runs the telemetry export loop when telemetry is enabled.

If startup fails, inspect `bin/factory agents list` and `bin/factory agents read <name>`. Do not retry an uncertain launch or a prompt. Check the board and ask the operator to resolve any dialog. To watch a verified worker, a person asks with `bin/factory agents commands <name>`: the factory prepares the full `hc attach --observe` command in a private file and prints its path. See [references/running.md](references/running.md) for recovery.

### 4. Run the round

The factory now works by itself. Its state is a log of events, `board/events.jsonl`, which only `bin/factory` writes: `board/STATUS.md` and the item boards are views of it, and neither you nor an agent edits them. [references/running.md](references/running.md) has the details of what follows.

- **Status.** When the operator asks, run `bin/factory status` and answer in their language: a short table of the items by state, each blocking question with its options and your recommendation, an estimate, whether `bin/factory serve` is running, and whatever the command lists under Attention. Write the estimate on the board too, as [running.md](references/running.md) says for the page.
- **A page for the operator.** When they want to look themselves: `bin/factory view --open` shows the same in the browser and reads it again by itself. Name the folders of the other factories of the machine after it, and one page has them all. It only shows: an answer still comes to you.
- **Wait for what is yours.** Run `bin/factory wait` in the background: it returns for a question, a merge request, or an agent that has stopped with its step open. `bin/factory inbox` prints what is new without waiting. Run `bin/factory status --for assistant` when a wait returns or times out to list open local merge requests and unanswered blocking assistant questions. Run `bin/factory pending` after every return and every timeout of your wait: it lists what is still open for you, what was settled before you saw it, the hand-offs with no confirmed arrival, and whether a wait runs. A review of the integration and a result of `test` do not end your wait, so the limit of that wait is how long such a move can stay unseen. Find out once whether your CLI calls you back when a background command ends ([references/running.md](references/running.md), section 1).
- **Check before you ask.** Before a question reaches the operator, verify what you can verify yourself, and say what you found. A recommendation with its evidence gets a one-word answer.
- **Record the answers.** `bin/factory answer <n> --text "<the answer>" --by operator`, with `--changed` when it is not the recommended one. The command tells the orchestrator.
- **Approve through the command.** When the plan gives you the phase approvals: `bin/factory approve <item> <phase>`. It approves a design or a task plan only after the reviewer's round 0, and only the text that round 0 read. Requirements with a risk, or in doubt, are read first too and the others are not, but the command cannot tell the two apart: the orchestrator sends the first to the reviewer. When it refuses, the phase goes to the reviewer first.
- **Scale the team.** When items with an approved specification wait for an implementer: `bin/factory agents add implementer3 --like implementer`, then tell the orchestrator. When implementers wait for specifications: `bin/factory agents add spec2 --like spec`. `bin/factory agents remove <name>` when its queue is empty. The command takes the names with or without the factory's prefix.
- **A worker that is kept or could not be verified.** Bring the operator the reference in the orchestrator's question, `bin/factory agents commands <name>`, and the path it prints, not the content of the file. Answer the question as soon as the operator decides: after a release, once `agents list` no longer shows the worker as kept, and at once for any other decision. A kept or unverified orchestrator can ask nothing: bring its reference yourself, and prompt it once after its return ([references/running.md](references/running.md), section 13).
- **Watch for stalls.** If nobody works while items remain open, inspect the orchestrator before you send a reminder. For `blocked` or `error`, use `bin/factory agents read <name>`. Never answer a dialog. A blocking operator question already causes one local alert. Do not call `bin/factory notify` for it too. The separate age alerts come from `bin/factory serve`. If the service stopped, run `bin/factory serve --detach`.
- **Stop and resume.** Use `bin/factory agents send orchestrator --text "Hold: finish the current step or pause it."` for a planned stop: the workers leave a `wip:` commit and a Handover on the item's board. After a stop of any kind, start the agents that are not running and check the roster, then come back in the order that follows. The Resume prompt is `bin/factory agents send orchestrator --text "Resume: read PLAN.md and board/STATUS.md, then hand every open item back as your role says."`. After a lost session or a restart, look at the agents and the watcher first. Then run `bin/factory pending`, which says whether a wait of yours runs, on a held round too. End one that this session did not start, or that you are not sure of, with the `kill` that this reading printed, never with an older number, and run `bin/factory pending` again before anything else. When the state of your wait is unknown, read again. When it stays unknown, end no process, start no wait and tell the operator. When the round is not held, read the open moves, with `bin/factory status` and the Decisions of `board/STATUS.md` for what they leave out, and only then send the Resume prompt. When a held round is to go on, send the Resume prompt first, then use a short wait and `bin/factory pending` until that no longer says that the round is held, and only then read the open moves with the same two. For that short wait, end a longer one of your own first. Start one new wait at the end, unless your own still runs. An old event in your inbox is news and not an order, a move that waits for a person's answer stays with that person, and a prompt without confirmation is not sent again. When the round stays held after the Resume prompt, look at the orchestrator with `bin/factory agents read orchestrator` and do not send the prompt again. After a usage limit of the session the workers go on by themselves at the reset; the orchestrator, when its turn ended there, needs that prompt.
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
3. Validate the specifications with the Walden version of each repository's CI: `bin/factory validate-ci <worktree>`.
4. Have the final verify run, as the last commit. On a merged tree the evidence of the items is stale, and any commit after the verify makes it stale again. One run can take hours: the plan has the time.
5. Check each head you are about to push: `bin/factory preflight <worktree> --all`. It refuses a tracked file that names this machine or the factory folder, and Walden evidence older than the last commit.
6. Write each description with a section per item: what changes, how it was verified, what is not verified.
7. Show the descriptions to the operator. After their OK, you push and open the pull requests. The operator merges, and a pull request merges only when every CI job has finished: while one is pending or running, tell the operator to wait, and explain every red one.
8. After the merge, prove that the base branch is what was tested: the same tree, and the end-to-end suite when CI does not run it.

### 7. Retrospective

When the round is over:

1. `bin/factory metrics` for the numbers of the items, and the offline local reports for pi and Claude Code sessions: `bin/factory costs` (with `--by <item|phase|role|model|all>` for breakdowns), `bin/factory rework` to separate review fixes from first-pass work, and `bin/factory tools` for tool calls, failures, timeouts, and durations.
2. Fill the analysis sections of `RETRO.md` from the signals: what went wrong and why, what almost went wrong, what works, what is not worth it, where the operator was needed. Give every line of "To judge in this round" its result: kept, changed or dropped.
3. With the operator, choose three to five actions, each with an owner and a way to check it in the next round. Take each at the highest level that the factory of this product holds, as `skills/correct/SKILL.md` of the factory folder says: a hook, a check or a script of its own, a field or a line of its plan, and a sentence in a role last.
4. Log what belongs to a repository with `walden lesson log`, and propose its fix as a maintenance item of the next round: the retrospective changes no repository. What belongs to the factory of this product is written in it, in step 6.
5. Never edit this skill: not its repository, and not the installed copy. A round is the evidence of one product, and the next install replaces a copy that was edited. Write what the round would teach the skill in `RETRO.md`, "To propose to the skill": each lesson with its evidence, and with the script, the check or the text that could hold it. Propose a lesson only when it will still hold in six months and would change what an agent does. A rule of the skill that the round judged goes there too, with its number. Show the list to the operator. Whether a proposal reaches the people who maintain the skill is the operator's decision: after their OK, an issue in the repository of the skill, https://github.com/andrearaponi/walden-agentic-factory.
6. Close the round. A product that has no factory yet gets one out of this round first: `scripts/factory init --new-product <product-dir> --from <factory-dir>`. Write in the factory of the product what the actions change: edit its file in `<product-dir>/factory/`, or bring a file that this round changed or wrote with `scripts/factory init --take <path> --from <factory-dir> --product <product-dir>` (pass `--update` when `<product-dir>/factory/` already has that file), which puts the placeholders back. A lesson about working on the product is a row of its `LESSONS.md`. Then run `bin/factory close`, with `--product <product-dir>` in a folder that was made without one. It stops `bin/factory serve` (and any standalone telemetry daemon) whether telemetry is enabled or disabled, keeps `RETRO.md`, the plan and the numbers of the round in the product, and lists the worktrees that are not needed any more, each with what git ignores in it. Show that list to the operator. After their OK, stop the agents (`bin/factory agents remove <name>`) and run it again with `--remove-merged`: it removes what the run before listed, and nothing while an agent of the factory runs. While telemetry is enabled, the first run of `bin/factory close` names on standard error each Claude Code agent whose session is still open: the cost of the sessions still open is written when their agents stop, and reaches the export of the second run, after `bin/factory agents remove`. Show the operator what changed in the product folder, and commit it there after their OK.

## What holds a factory together

Each rule is here because breaking it cost hours. [references/lessons.md](references/lessons.md) has the evidence.

1. **The operator's answers are the critical path.** Agents wait for a person far longer than a person waits for agents. So: questions come with options and a recommendation, a blocking question notifies at once, foreseeable decisions are raised before the operator leaves, and non-blocking ones, with every choice that can be undone inside the worktrees, are decided by default and listed at the end.
2. **The team is sized on the queue.** Implementation is the longest phase. One implementer with six items waiting, next to an idle spec writer and an idle reviewer, is the commonest waste. Add implementers while the queue lasts. The queue can also be one phase earlier: one spec writer with six features to specify keeps the implementers waiting.
3. **A specification is read critically before any code,** and before its design and its task plan are approved: `bin/factory approve` refuses a text that the reviewer's round 0 did not read. An approval given before that reading was given twice. Requirements with a risk, or in doubt, are read before their approval too, and a maintenance item in the same case before it is built; the others are not. The proofs are run once before the reading. A proof must measure the effect that the criterion names, not that an option was set.
4. **One writer per worktree, and never the operator's checkouts.** The stash, the index and the branches of a checkout are shared in ways that surprise.
5. **Exclusive resources go through the lock,** and the lock is the machine's: every factory on it waits for the same one. Two end-to-end runs at once fail in ways that look like bugs. A holder that stops before its hooks finished leaves the resource marked dirty, not free. A worktree that several agents use is built through the lock too, and its head does not move under a run.
6. **Integrate early, and test the whole with fresh eyes.** Problems between items appear only when the items meet.
7. **The orchestrator never leaves work in flight with nothing to wake it.** It waits with `bin/factory wait`, and may end its turn only while that wait runs in the background and calls it again. Where nothing calls it again, it waits inside its turn with a short limit. The status view shows a factory that stopped.
8. **Nothing leaves the machine without the operator's OK,** and it leaves through you: pushes, pull requests, comments, anything on real services or on the operator's own environment. A head is checked by a script before it leaves: three readers approved ten lines that held the path of the operator's home. The final verify is its last commit: three images committed after it cost a second run of two hours.
9. **The process changes by decision, not by drift.** Signals are logged as they happen and judged at the end. A retrospective changes the factory of its product, and never this skill.

## Scripts

`scripts/factory init` copies itself into the factory's `bin/factory`, so that the agents call it by a fixed path. Every command prints its usage with `--help`.

| Script | Used by | What it does |
| --- | --- | --- |
| `bin/factory` | every agent, you | the Go runtime of the factory: creates rounds and products (`init`, with `--product`, `--new-product`, `--from`, `--take`, `--update-product`, `--update-scripts`), manages agents (`agents up`, `add`, `remove`, `list`, `kinds`, `skill`, `send`, `read`, `commands`), worktrees (`worktree main`, `add`, `integration`, `list`), machine-wide exclusive resource locks (`lock`, with pre/post hooks, FIFO queue, `--timeout`, `--run-timeout`, `--recover`, `--clear`), operator notifications (`notify`), session usage and cost summaries (`costs`, with `--by` and `--since`), tool-call reports (`tools`), review rework reports (`rework`), the long-running round service (`serve`), and OpenTelemetry export (`telemetry export`, `telemetry daemon`, `telemetry stop`, `telemetry status`, `telemetry sample`), writes the event log and generated boards (`item add`, `assign`, `done`, `blocked`, `paused`, `review submit`, `ask`, `answer`, `approve`, `merge request`, `merge done`, `delivery merged`, `signal`, and the rest), and reads it (`status`, `view`, `metrics`, `preflight`, `validate-ci`, `close`, `wait`, `inbox`, `pending`, `show`). `bin/factory help <role>` lists the commands of a role |

Telemetry is off until the operator says yes: a value of `OTEL_EXPORTER_OTLP_ENDPOINT` alone sends nothing. Sending it to a collector that is not on this machine, and choosing `full` capture, are decisions of the operator, as rule 8 says. [references/running.md](references/running.md), section 11, has the settings, the daemon, and every name that a round exports.

**The telemetry answer.** The choice is recorded in the plan's Telemetry line and in `factory.env`, and a start stores the choice it ran with in `state/telemetry-choice/`. The service, the commands of the workers, `telemetry export`, `telemetry daemon` and `close` take it. The plan's Telemetry line must have its yes, in the one form that the factory recognises: `- **Telemetry:** on, <collector>, <capture mode>`. Any other text means off. The line counts only under `## Goal`, whose heading is not translated. The collector and `full` capture need their lines in `factory.env`, whatever the destination. A collector on this machine needs the same yes. The untouched line of the plan template, and lines taken from another round, are not an answer. A yes is for one round: `init` writes none in a new round, whatever template or product it comes from. To change it during a round, stop the workers and the service, then edit the plan's line and the lines of `factory.env`, then start again.

## Borrowed skills

`assets/factory/skills/` holds procedures and principles taken from someone else's practice and adapted. One procedure, `verification-design`, was written here and is no copy. `scripts/factory init` copies them into the factory's `skills/`, and a role sends an agent to one by its path. [assets/factory/skills/README.md](assets/factory/skills/README.md) says where each comes from and what was changed. A principle is a short text for one kind of decision, and each working role names its own: [Principles by role](assets/factory/skills/README.md#principles-by-role) lists them.

| Skill | Used by | For |
| --- | --- | --- |
| `blast-radius` | reviewer, at round 0; you, before a question reaches the operator | what a change can break somewhere else, and the one fact it is safe because of, proven by a run |
| `create-verification-skill` | implementer, in a maintenance item | a verify skill for a repository that has none: how to launch the application, check which build is running, drive it and keep the evidence, proven once by running it |
| `maintain-verification-skill` | implementer; reviewer, when free | the audit that keeps a repository's verify skill true as the application changes |
| `correct` | you, at the retrospective | the level of each action: a script or a check before a sentence, for the factory and for each repository |
| `benchmark-checklist` | spec and reviewer, only for a criterion that states a measured number | seven questions that a number answers before anyone acts on it |
| `verification-design` | spec; reviewer, at round 0; implementer, when a proof needs something new or goes away | how an item is proven: thin outcomes, standard clients and tools that exist, what a harness is and when a new one is worth building, and the coverage that stays |
| `technical-writing`, `unslop` | you, for the descriptions of pull requests and for long reports | text that is understood at the first reading, without the marks of generated prose |

## References

- [references/interview.md](references/interview.md): what to discover, what to ask, how to size the team and write the plan.
- [references/running.md](references/running.md): status reports, the operator's questions, scaling, stalls, care of the machine, telemetry, and local reports (`costs`, `tools`, `rework`).
- [references/agent-clis.md](references/agent-clis.md): the agent CLIs, pi and Claude Code: the row of each in `team.tsv`, what stops an agent, usage limits, what to find out before another CLI joins, and how a CLI gets a skill and what can hide it.
- [references/integration-and-delivery.md](references/integration-and-delivery.md): integration branches, the manual test, backups, pull requests, the check after the merge.
- [references/lessons.md](references/lessons.md): what the first rounds taught, with their numbers.
