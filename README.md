# Walden Agentic Factory

[![tests](https://github.com/andrearaponi/walden-agentic-factory/actions/workflows/tests.yml/badge.svg)](https://github.com/andrearaponi/walden-agentic-factory/actions/workflows/tests.yml)

Walden Agentic Factory is a skill for a coding agent. With it, the agent sets up and runs a factory. A factory is a team of coding agents on [Herdr Core](https://github.com/herdrdev/herdr-core), each in its own persistent terminal with one role. The team takes a list of work items from [Walden](https://github.com/andrearaponi/walden) specifications to pull requests that were reviewed, integrated, and tested together.

You are the operator. You set the goal, you answer the decisions that are yours, and you merge. The agent you talk to is your assistant. It interviews you, starts the team, reports to you, and takes every step that needs your OK.

This page is for the operator. [SKILL.md](SKILL.md) is what the assistant reads.

**Status: experimental.** Version 0.2.0 is the first public release. One operator has run the factory, on macOS, with pi and Claude Code, and every round so far has changed the process. Read [Before you start](#before-you-start) first. [CHANGELOG.md](CHANGELOG.md) has the versions.

## For your coding agent

To have your coding agent install everything, give this prompt to pi or to Claude Code, the two CLIs that a factory runs on.

```text
Install the Walden Agentic Factory skill on this machine. Check Herdr Core (hc), the walden CLI, the three required skills, and the status support of the agent CLI.

1. Check that git, python3, go and npx run. If one is missing, stop and tell me: install none of them yourself.
2. Read "Before you start" and "Getting started" in the README of https://github.com/andrearaponi/walden-agentic-factory (fetch it directly or clone it if you need to read it locally).
3. Check what "Check what you need" and "Install the skill" list. Make the list of what is missing, each with the exact command that installs it, including npx skills add andrearaponi/walden-agentic-factory --global --agent <your-cli> --yes (where <your-cli> is pi or claude-code, matching the CLI that you are) and the matching npx skills add commands for the three required skills. Show me the list and wait for my OK. Run no command that needs sudo: give it to me, and wait until I say that it is done.
4. After my OK, install everything on the list. If a command refuses, change nothing and tell me what it said.
5. Check it: ~/.agents/skills/walden-agentic-factory/SKILL.md exists with its version, and ~/.agents/skills/walden-agentic-factory/tests/run.sh ends with the line tests: all green. Allow time for the Go and shell checks.
6. Start no factory, no agent and no Core server. End with what you installed, what is still missing, what "Before you start" says a factory can do on my machine, and how "Start a round" says I begin.
```

The agent installs nothing that [Getting started](#getting-started) does not list, and nothing of it before you have seen the list. [Before you start](#before-you-start) is still yours to read.

## When a factory pays

A factory pays for its coordination when there is parallel work: about five items or more, or work across several repositories. For one feature, use the `walden` skill in one session.

These are the numbers of three rounds, from [the lessons](references/lessons.md):

| Round | Team | Time | Questions to the operator |
| --- | --- | --- | --- |
| 14 items in five repositories | five to seven agents | 27 hours to finish development, and 42 to have everything merged on the base branches | 59, of which 25 were never needed |
| 9 items in one new repository | six to eight agents, all on Claude Code | 11 h 37 min from the first agent to the pull request. For 2 h 57 min of them every agent stood still at a usage limit | 8, and 23 choices taken by default |
| 7 items in one new repository | six agents, all on pi | 7.7 hours to finish, integrate, and verify (including a 35-minute fix pass for a live accessibility defect found by the tester) | 11 decisions, and 12 choices taken by default |

## Before you start

A factory is several coding agents that work for hours on your machine, as your user. Decide what you accept before the first round.

- **The agents run commands as you.** pi, as installed, asks for no approval before a command: it has lists of the tools an agent may use, and no permission mode. On Claude Code the template starts each agent with `--permission-mode auto`, in which a classifier refuses the risky actions. [The agent CLIs](references/agent-clis.md) has the details. An agent can reach what your user can reach: your files, your credentials, your network. Keep out of its reach what it must not touch.
- **Most rules are instructions.** [What the agents never do without you](#what-the-agents-never-do-without-you) is a list in the plan that every agent reads. Scripts hold part of it: a worktree has no upstream, so a bare `git push` has no target, and `bin/factory preflight` checks a head before it leaves the machine. The factory has nothing else that stops an agent that ignores its plan. Section 11 of [the lessons](references/lessons.md) says, rule by rule, what a script holds and what is text only.
- **A round costs money, or a share of a subscription.** The plan gives the likely cost before your OK. `bin/factory costs` reports what each agent used, `bin/factory costs --by all` breaks usage and cost down by item, phase, role, and model, `bin/factory rework` separates review fixes from first-pass work, and `bin/factory tools` reports tool calls, failures, timeouts, and durations. With six agents on one Claude Code account, a session of five hours filled in about two.
- **It has run in one place.** One operator, on macOS, with pi and Claude Code. The checks of this repository pass on Ubuntu and on macOS. No round has run on Linux.

## How it works

### Who does what

| Who | Does |
| --- | --- |
| Operator, you | sets the goal, answers the reserved decisions, merges |
| Assistant, the session you talk to | the interview and the plan, the setup, the status reports, carrying your answers, scaling the team, every step that needs your OK, the retrospective |
| Orchestrator | prepares each item, hands the work out on the board, keeps the board, raises your decisions |
| Spec | writes the Walden requirements, the design with its testability matrix, and the tasks |
| Implementer, one or more | executes the approved tasks with their proofs, and commits locally |
| Reviewer | reads each design and task plan, and requirements with a risk or a doubt, critically before their approval and before any code, reviews the code, and checks the merge resolutions |
| Tester, from integration | follows the manual checklist on the integrated build, as a user would |

The agents work in git worktrees inside the factory folder. They never work in your checkouts.

### The path of an item

```mermaid
flowchart TB
    subgraph Human["Outside the pipeline"]
        OP["Operator (you)<br/>goal · reserved decisions · merge"]
        AS["Assistant<br/>interview · setup · status · integration · PRs · retro"]
        OP <-->|"decisions & OK"| AS
    end

    subgraph Factory["Herdr Core team (per item, in parallel worktrees)"]
        OR["Orchestrator<br/>worktrees · board · dispatch"]
        SP["Spec<br/>Walden requirements, design & tasks"]
        RV["Reviewer<br/>round 0 critical reading · code review"]
        IM["Implementer (1..N)<br/>approved tasks · proofs · local commits"]

        OR -->|"prepare & assign"| SP
        SP -->|"design, tasks<br/>& risky requirements"| RV
        RV -.->|"round 0 findings"| SP
        RV -->|"clean round 0, approve"| IM
        IM -->|"local commits"| RV
        RV -.->|"code review findings"| IM
        RV -->|"0 blocker, 0 major"| RD["Ready item"]
    end

    subgraph Delivery["Together, before anything leaves the machine"]
        IN["Local integration<br/>Assistant merges ready items"]
        TE["Tester<br/>manual checklist on integrated build"]
        PR["Pull requests & merge<br/>preflight, operator OK, merge"]
        RT["Retrospective<br/>updates product factory only"]

        IN --> TE
        TE -.->|"product defects"| OR
        TE -->|"verified"| PR
        PR --> RT
    end

    AS <-->|"answers & scaling"| OR
    RD --> IN
    AS --> IN
    OP -->|"OK to push & merge"| PR
    AS --> RT
```

The orchestrator prepares the worktrees and the board file of each item, hands the work out with `bin/factory assign`, and keeps the board.

1. **Specification.** The spec agent writes the Walden requirements, the design with its testability matrix, and the tasks with their proofs. It compares each of them with what you asked, and lists what was lost, changed or added. It runs every proof once.
2. **Round 0.** The reviewer reads the design, and then the tasks, critically. It reads the requirements first when they carry a risk, such as a new dependency, or when somebody is in doubt, and not otherwise. It reads each before the approval, and before any code exists. Blocker and major findings go back to the spec agent. `bin/factory approve` then approves the text that the reviewer read, and refuses any other.
3. **Implementation.** An implementer executes the approved tasks in the worktrees of the item, runs the checks of each repository, and commits locally.
4. **Code review.** The reviewer reads the diff of each worktree. Blocker and major findings go back to the implementer, or to the spec agent when the contract itself is wrong. The loop repeats until a round finds none.
5. **Ready.** An item is ready when its tasks are complete with Walden evidence, its end-to-end proof is green, the last review has no blocker and no major finding, and `bin/factory preflight` passes on its worktrees. Everything is committed locally, and nothing is pushed.

The steps overlap across items. One item is specified while another is implemented and a third is reviewed. A bug whose cause is not established is reproduced before its specification. Maintenance work, such as tests, documentation, and tooling, has no specification. An implementer does it, and the reviewer reads the result. When it carries a risk, such as a new test harness, or somebody is in doubt, the reviewer reads the proposal before anything is built, and not otherwise.

Ready items are merged in a local integration branch and tested together. They leave the machine as pull requests, after your OK. [Delivery](#delivery) has the steps.

## Getting started

### 1. Check what you need

- `git` and `bash`.
- [Go](https://go.dev/doc/install), the version that `go.mod` names or later. It builds the `factory` command of the skill from its source. The command has no dependency outside the standard library of Go.
- [Herdr Core](https://github.com/herdrdev/herdr-core#install). Check `hc --version` and read `hc --skill`. The factory uses generation 1 of the public API through `hc connect`. The reference version is 0.1.23. You need neither the old TUI nor a graphical app.
- The `walden` CLI, version 0.16.1 or later: the check before a delivery uses `walden release check`. The [README of Walden](https://github.com/andrearaponi/walden#install) says how to install it.
- [pi](https://pi.dev), [Claude Code](https://claude.com/claude-code), or both. Check that each interactive CLI reports its own status through OSC 7501. Check the installed versions, not a paid model run. See [The agent CLIs](references/agent-clis.md).
- Three more skills where that CLI finds them: `walden` and `walden-testability` for the agents, and `herdr-core` for the orchestrator.

The three skills install with the [Skills CLI](https://skills.sh), which needs Node.js for `npx`. Install them for your user, with `--global`, and not for one project. The agents start in the factory folder, which is outside every repository.

```bash
npx skills add andrearaponi/walden --skill walden --global
npx skills add andrearaponi/walden --skill walden-testability --global
npx skills add herdrdev/herdr-core --skill herdr-core --global
```

The CLI asks what these commands do not say. `--agent <name>` says which CLI gets the skills, `pi` or `claude-code`, and `--yes` skips the confirmations. An agent that installs for you adds `--yes`: without it the command waits for an answer that nobody gives.

The assistant checks `hc`, `walden`, and `git` before the interview. Core can start when a command first needs live terminal data. A plain shell preview does not contact it.

### 2. Install the skill

Install the skill globally with the [Skills CLI](https://skills.sh):

```bash
npx skills add andrearaponi/walden-agentic-factory --global
```

Add `--agent pi` or `--agent claude-code` to target a specific CLI, and `--yes` to skip confirmations. The CLI copies the skill into `~/.agents/skills/walden-agentic-factory` (and links it into `~/.claude/skills/` for Claude Code), keeping executable permissions on `scripts/`. This copy has the source of the `factory` command and not the built binary: build it once with `cd ~/.agents/skills/walden-agentic-factory && go build -o scripts/factory ./cmd/factory` (or install from a clone with `./install.sh` below). Update later with `npx skills update`.

To install from a local clone instead (for example to pin a tag, work on the repository, or run `tests/run.sh`), use `install.sh`:

```bash
git clone https://github.com/andrearaponi/walden-agentic-factory.git
cd walden-agentic-factory
./install.sh
```

The script copies the three committed parts of the skill (`SKILL.md`, `assets/`, and `references/`) from the branch you are on into `~/.agents/skills/walden-agentic-factory`, where pi looks, and replaces a copy that it made before. It also builds the `factory` command from the same commit with `go build`, and puts it in the copy as `scripts/factory`. Claude Code looks in `~/.claude/skills/`: when `~/.claude` exists, the script puts a link there. `--claude` makes the link in any case, and `--no-claude` never. The script installs nothing else, and says which version it installed. It refuses to replace what it did not make: a link, or a folder that holds extra files beyond those parts and `scripts/` (such as a clone of this repository, or a copy installed by `npx skills add`; remove that copy first if switching to `./install.sh`).

`main` has the latest stable version, and each version has a tag. The stable version is 0.10.0. To install one version, run `git checkout v0.10.0` before `./install.sh`. To update a stable installation, run `git checkout main`, `git pull`, and `./install.sh` again. The front matter of the installed `SKILL.md` has the version, and [CHANGELOG.md](CHANGELOG.md) says what changed in each.

**The release candidate.** 0.11.0-rc.1 is a prerelease, for trying 0.11.0 before it is stable. `main` does not have it, so the commands above that use the default branch do not install it. Install it by its tag, in a clone:

```bash
git fetch origin --tags
git checkout v0.11.0-rc.1
./install.sh
```

`install.sh` replaces the installed skill. If `npx skills add` made your copy, remove it first, as said above. [CHANGELOG.md](CHANGELOG.md) says under 0.11.0-rc.1 what changed and what is not yet checked.

**Before you try it on a product.** The candidate changes templates of the factory, and `init --update-product <product-dir>` writes those changes into your product. After that, 0.10.0 can refuse to start a new round from the product. Installing 0.10.0 again does not undo the update. Try the candidate on a separate copy of the product folder, or back the folder up before you update its templates. To go back to the stable skill, run `git checkout v0.10.0` and `./install.sh`. That replaces the installed skill, and changes no product and no existing factory.

**Existing rounds.** Finish a TUI round with its original `bin/factory`. An active or unreadable `state/panes.tsv` prevents a binary refresh and worktree removal. Do not delete that file to force an upgrade. Review changes to existing product roles and team rows with `scripts/factory init --update-product <product-dir>` before making a new round.

A factory keeps the scripts it was created with. To give an existing factory the binary and scripts of the installed skill, run `~/.agents/skills/walden-agentic-factory/scripts/factory init <factory-dir> --update-scripts`. The command refreshes `bin/`, `bin/factory` among it, and overwrites nothing else. During a round it is a change of the process, so it is your decision.

### 3. Start a round

1. Open your assistant in a shell or an ordinary local Core terminal. Keep the same Core selection for the whole round.
2. Say what you want done, in your own words and in your language. For example: "Set up the factory for issues 12 to 20 of ~/dev/app." In Claude Code, `/walden-agentic-factory` loads the skill by its name.
3. Answer the interview. The assistant first asks what to work on and in which repositories. It then reads the repositories and the machine, and changes nothing. It walks through four focused rounds: the goal, the work, the team (explicitly confirming harness/CLI, model, reasoning effort, and extra skills per role), and the rules of engagement. Every question has a recommended answer.
4. Choose the names. The agents get a short prefix, because agent names are unique on the selected Core: `<prefix>-orchestrator`, `<prefix>-spec`, and so on.
5. Read the plan. It fits on one screen: the goal and what "done" means, the items, the full team table (agent, role, CLI, model, effort, skills) with its likely cost, what the agents never do, and the decisions that come back to you.
6. Give the OK. The assistant starts no agent before it. From that moment the round costs money.

The assistant writes the plan in a factory folder that it creates outside every repository. From the second round of a product the interview is shorter: [the factory of the product](#the-factory-of-a-product) has the plan, the team and the lessons of its rounds. After your OK it starts the team in persistent terminals. It talks to you in your language. Specifications, code, commits, and pull requests follow each repository.

When agents run on Claude Code, do three things before the OK:

- Start `claude` once in the factory folder and accept the trust dialog. An agent that meets that dialog waits in its terminal.
- Read `/usage` with the assistant. A subscription has a limit per session of five hours and a limit per week, and your own sessions spend the same ones. With six agents on one account, a session filled in about two hours.
- Decide the permission mode. The row of the template starts each agent with `--permission-mode auto`, because an agent that asks before every command stops the factory. In that mode a classifier lets ordinary actions through and refuses the risky ones. [The agent CLIs](references/agent-clis.md) says what each option of the row is for.

### 4. Check and run the team

Run the commands in the round folder. Start with `bin/factory agents up --dry-run`. It checks arguments, roles and skills. In a plain shell it marks names as unchecked. Inside Core the preview checks live names too. Resolve any conflict and get the operator's OK before the live start.

```bash
bin/factory agents up
bin/factory agents list
bin/factory agents send orchestrator --text 'Read PLAN.md and start.'
bin/factory agents read reviewer
```

Each worker must report `idle` or `done` within 180 seconds. An open terminal alone does not mean the worker is ready. If startup fails, inspect the list and the worker's screen. Never retry an uncertain send or launch blindly. To watch a verified worker, a person asks with `bin/factory agents commands <name>`: the factory prepares the full `hc attach --observe` command in a private file and prints its path. Do not answer a worker's dialog for them.

Use `bin/factory agents remove <name>` for a worker that has finished. Closing the round stops its watcher, not Core or its workers. See [Running the round](references/running.md) for recovery, hold and resume.

## Your part in a round

### What the interview settles

A question that the interview leaves open comes back during the round as a blocking question, while agents wait for you. Five answers shape the round.

- **What "done" means.** Items ready locally, pull requests open, everything merged on the base branch, or a release candidate.
- **The budget,** and what the team does when it is reached. The recommended answer is to stop and ask.
- **Your decisions.** The plan lists the decisions reserved to you. Agree that the agents take every other choice by default when a commit or a revision of a specification can undo it. The assistant lists those choices before the delivery, and you confirm them.
- **Who approves the specifications.** With delegated approval, the spec agent approves the Walden phases itself. Without it, every item stops three times for your approval. For a spec agent on Claude Code, read [the agent CLIs](references/agent-clis.md) first. In one round Claude Code refused that approval, and the assistant approved each phase instead. Whoever approves, a design and a task plan are approved only after the reviewer's critical reading, and so are requirements that carry a risk or a doubt. Other requirements are approved without one.
- **The skills of the agents.** Each agent lists only the skills that `team.tsv` gives it. The assistant looks for a skill for each technology and need of the items, the technologies that they propose included, in three places: the repository, the skills you have installed, and [skills.sh](https://skills.sh). A search on skills.sh never uses a name that is not public, such as one of your project. The assistant reads each skill before it proposes it, and installs nothing. You say whether each proposed technology and each skill is required, allowed or declined, and you install the skills you lack.

### While the round runs

The team works by itself. A blocking question for you triggers one local alert with the round and question number. The watcher reminds you separately if it stays open. Each question comes with its options, the one that the assistant recommends, and who waits behind it.

Ask the assistant for everything else:

| You say | What happens |
| --- | --- |
| "Where is the factory at?" | The assistant runs `bin/factory status` and reports the items by state, the open questions, and an estimate. |
| "35 A, 36 b" | One line answers several questions. The assistant carries the answers to the orchestrator. |
| "Add another implementer" | The assistant starts one more agent with `bin/factory agents add`. It pays when three or more items have an approved specification and nobody to implement them. It is a cost, so the decision is yours. |
| "I am leaving for the night" | The assistant lists the decisions that the next hours will need, so that you take them now. |
| "Hold the factory" | Each worker finishes its step or backs out of it, commits unfinished work as `wip:`, and writes a handover in the board. Only then can you remove the workers. Leave Core running. |
| "Resume" | The assistant starts the agents that are not running, and the orchestrator hands every open item back from the boards. |

To look yourself, run `bin/factory status` in the factory folder. `bin/factory view --open` shows the same in a page of your browser, which reads the factory again every twenty seconds: the questions that wait on you and for how long, what needs attention, the items with who holds each and what it waits for, Health, which says who has the next move and what each item last produced, the agents, the locks, the last events. The number of questions that wait on you is in the title of its tab. The page changes nothing: you still answer through the assistant. It listens on 127.0.0.1 alone, so whoever uses your machine can read it and nobody else can; to read it from another machine, forward its port over ssh. `bin/factory status --json` prints them as data, without Health, for a program of your own. `board/STATUS.md` has every question in full, your decisions, and the log. Each item has its own file in `board/`. The page begins with Progress: what is done and what is left, who works, what holds up the end, how long each open step has taken and, when the assistant has written one, its estimate for the whole project. An estimate is no promise, and none of this needs telemetry. An item whose next step is not given may be held back for another one, and the page cannot tell.

One thing does not happen by itself. The assistant works when you write to it: it has no turn of its own. What the orchestrator asks of it in the board, such as an integration or one more implementer, waits for your next message. When you come back to a round, ask first where the factory is at.

Some things look like a problem and are not:

- **A terminal that asks for an approval.** An agent on Claude Code stops when Claude Code cannot check a command. You do not have to answer. The approval declines by itself after two minutes, and the agent goes on another way. A dialog that stays is a question for you, and the assistant brings it to you.
- **Every agent stopped at once.** The account reached the usage limit of its session. The workers go on by themselves at the reset, and the assistant prompts the orchestrator when it does not.
- **An agent that works for a long time.** Long suites are normal. The assistant reads the terminal before anyone interrupts.

To change the process during a round, tell the assistant. It updates `PLAN.md`, tells the orchestrator, and has the change logged for the retrospective.

### What the agents never do without you

The plan starts from this list, and the interview adds to it or removes from it:

- push a branch or open a pull request;
- add or upgrade a dependency;
- change a contract between repositories, the configuration of a deployment or of an environment, or a release workflow;
- anything with an effect outside the machine or with a cost, such as real services, real model calls, and comments on issues or pull requests;
- anything that reads or changes your running environment or your data;
- a product choice that the sources do not settle.

Each of these comes to you as a question. Everything that leaves the machine leaves through the assistant, after your OK.

### Delivery

1. **Integration.** As soon as two items are ready, the assistant merges them in a local integration branch, and the checks of the repositories run on the whole. An integration branch is never pushed.
2. **The manual test.** A tester agent that built none of the items follows a checklist on the integrated build. The steps that need a desktop application, a device, or a credential that cannot be shared are yours. When the test runs on your own environment, the assistant backs it up first and deploys only after your go.
3. **The choices taken by default.** The assistant lists them, and you confirm them or change them.
4. **The final verify.** Everything else that the repository gets comes first: the documentation, its screenshots, the ticks of a changelog. The Walden evidence is then produced as the last commit. A commit after it makes every proof stale. In one round, three screenshots that came late cost a second run of about two hours. So ask for a change of the repository before the verify, not after it.
5. **The check of each head.** The assistant validates the specifications with the Walden version of the repository's CI. `bin/factory preflight` then refuses a tracked file that names your machine or the factory folder, a worktree that differs from its head, and Walden evidence that is stale.
6. **The pull requests.** There is one per repository when the items are many or touch the same files, otherwise one per item. You read each description. After your OK the assistant pushes and opens the pull requests. You merge. The assistant asks for a merge commit, so that each item can be reverted alone.
7. **After the merge.** The assistant proves that the base branch is the tree that was tested, and runs on it what CI does not run.

### The retrospective

When the round is over, say "run the retrospective". The assistant fills `RETRO.md` from the numbers of the round and from the signals that were logged while it ran. The local reports (`bin/factory metrics`, `bin/factory costs`, `bin/factory rework`, and `bin/factory tools`) run offline from the event log and the session files of pi and Claude Code. You choose three to five actions for the next round of this product: they change [the factory of the product](#the-factory-of-a-product). The retrospective never edits this skill. What the round would teach it comes to you as a list of proposals, each with its evidence, and you decide whether one becomes an issue in this repository.

## The factory of a product

A product keeps its way of working in a folder of its own, which lasts from round to round. You share it with the people who work on the product, as a repository, and the retrospectives of its rounds change it. The skill stays the same for every product.

| Path | What it is |
| --- | --- |
| `factory/` | what a round gets on top of the templates of the skill: the plan, the team, a role that the product changed, and its own hooks, checks, scripts and documents |
| `LESSONS.md` | what the rounds taught about working on the product |
| `rounds/` | what stays of each round: its `RETRO.md`, its plan and its numbers |
| `.skeleton/` | the template of the skill that each file of `factory/` was taken from |

The assistant runs these commands for you:

- `scripts/factory init --new-product <product-dir>` makes the folder. With `--from <factory-dir>` it makes it out of a round that the product already had, and lists what only you can decide.
- `scripts/factory init <factory-dir> --product <product-dir>` starts a round from it. It refuses while a round of the product is not closed.
- `scripts/factory init --update-product <product-dir>` merges into the files of the product what a new version of the skill changed in their templates, for you to read and commit. It wants the product in a git repository, with nothing uncommitted in `factory/`.
- `bin/factory close`, in the factory folder of a round, ends the round. It keeps what stays of it in the product, and lists the worktrees that are not needed any more, each with what git ignores in it. It removes them only when it is run again with `--remove-merged`, after your OK: those that it had listed, and none while an agent of the factory runs.

Nothing is committed in that folder without your OK. A path of your machine, a key and a password never go in it.

## The factory folder

It is the work folder of one round. `scripts/factory init <factory-dir> --product <product-dir> --name "<round>" --prefix <prefix>` creates it. The assistant runs the command for you.

| Path | What it is |
| --- | --- |
| `PLAN.md` | the contract of the round. Every agent reads it before its first item |
| `team.tsv` | one row per agent: its role, its CLI, its model, and the skills it may use |
| `factory.env` | the name of the round, the branch prefix, and the prefix of the agent names |
| `board/events.jsonl` | the state of the round, one event per line, written only by `bin/factory` |
| `board/STATUS.md` | the state of every item, your decisions, the questions that wait on you, and the log: written from the events |
| `board/<item>-<feature>.md` | one file per item, with a section for each phase: written from the events |
| `roles/` | the role of each agent, given to its CLI as a system prompt |
| `bin/` | the scripts and the `factory` command. Each prints its usage with `--help` |
| `hooks/` | the pre and post hooks of the resources that exist once on the machine, such as an end-to-end stack |
| `checks/` | the checks that only this product needs: `bin/factory status` and `bin/factory preflight` run them |
| `skills/` | procedures and principles that a role reads by its path |
| `wt/` | the worktrees: `wt/<repo>/<feature>` for an item, `wt/<repo>/_main`, and `wt/<repo>/_integration` |
| `state/` | the log of the notifications, the log of the usage, and what the scripts keep |
| `tmp/`, `tools/` | the temporary files of the agents, and the tools that a proof installs |
| `RETRO.md` | the signals of the round, and the retrospective at its end |

## Several factories on one machine

Each factory has its own folder, its own launch register, and its own agent names. The factories share the machine: its cores, its disk, and the locks of the resources that exist once. A run of one factory waits for the lock that another factory holds. The calls that wait for a lock get it first come, first served. A call that asks again after a release goes behind the calls already waiting, and a waiting call that has ended loses its turn.

One page shows them all. Name the other folders after the command, `bin/factory view --open <factory-dir> <factory-dir>`, or run the binary of the installed skill with every folder: `~/.agents/skills/walden-agentic-factory/scripts/factory view --open <factory-dir> <factory-dir>`. It reads each folder from its log without changing anything there.

## Telemetry

A factory can send what a round does to an OpenTelemetry collector, so that you follow it from a backend instead of the terminals: a trace for each item, logs for the questions, decisions and findings, and metrics for the factory. Telemetry is off by default, and it takes your yes to turn it on: an address in `OTEL_EXPORTER_OTLP_ENDPOINT` alone sends nothing. `bin/factory agents up` always starts `bin/factory serve` for operator watches, which also exports when the round's telemetry is on, and `bin/factory close` stops it in both cases. `bin/factory telemetry daemon` remains available for standalone export without watches. `bin/factory telemetry` uses only the Go standard library, works with any collector that speaks OTLP/HTTP JSON, needs no external package, and costs nothing while it is off.

**The telemetry answer.** The choice is recorded in the plan's Telemetry line and in `factory.env`, and a start stores the choice it ran with in `state/telemetry-choice/`. The service, the commands of the workers, `telemetry export`, `telemetry daemon` and `close` take it. The plan's Telemetry line must have its yes, in the one form that the factory recognises: `- **Telemetry:** on, <collector>, <capture mode>`. Any other text means off. The line counts only under `## Goal`, whose heading is not translated. The collector and `full` capture need their lines in `factory.env`, whatever the destination. A collector on this machine needs the same yes. The untouched line of the plan template, and lines taken from another round, are not an answer. A yes is for one round: `init` writes none in a new round, whatever template or product it comes from. To change it during a round, stop the workers and the service, then edit the plan's line and the lines of `factory.env`, then start again.

`FACTORY_OTEL_CAPTURE` chooses what leaves the machine. `metadata`, the default, sends names, times, numbers and identifiers. `full` also sends prompts, completions, tool calls, the first line of each commit message and the texts of the boards. In both, a secret becomes `[REDACTED]`, the folder of the factory becomes `<factory>`, your home folder becomes `~`, and the folder of any user under `/home/` or `/Users/` becomes `<user>`, as does your user name where it is a whole word of 3 characters or more. Long texts are cut: the arguments and the result of a tool call at 4 KB, the thinking at 2 KB, every other text at 64 KB. A collector that is not on your machine, and `full`, are your decisions: the assistant asks before it uses either. [Running the round](references/running.md), section 11, has every setting and every name that is exported.

## Documentation

The documents of the skill are written for the assistant. They are also the full documentation of the factory, for when this page is not enough.

| To learn | Read |
| --- | --- |
| the round step by step, the rules that hold a factory together, and what each script does | [SKILL.md](SKILL.md) |
| what the assistant reads and asks before a round, and how it sizes the team | [The setup interview](references/interview.md) |
| the status reports, your questions, scaling the team, stalls, stopping and resuming, telemetry, and local reports | [Running the round](references/running.md) |
| what differs between pi and Claude Code, the usage limits of a subscription, and what another CLI needs | [The agent CLIs](references/agent-clis.md) |
| the integration branches, the manual test, the backups, the pull requests, and the check after the merge | [Integration, manual test and delivery](references/integration-and-delivery.md) |
| what the rounds taught, with their numbers, and which script holds each rule | [Lessons from the first rounds](references/lessons.md) |
| the plan that every agent reads first, and the role of each agent | [PLAN.md](assets/factory/PLAN.md) and [roles/](assets/factory/roles) |
| the procedures and principles taken from pstack, and what was changed in each | [Borrowed skills](assets/factory/skills/README.md) |

## What no round has tried yet

Most rules of the skill come from rounds that ran, and [the lessons](references/lessons.md) keep their evidence. The lessons also mark each rule that no round has judged yet. Earlier rounds used the TUI with pi alone, Claude Code alone, and both in one team. The Core migration uses simulated workers for its end-to-end checks.

No round has tried these yet:

- More than three implementers on one machine.
- `bin/factory close --remove-merged` closing a shipped round whose pull request was merged. A round has started from a product factory and written its retrospective actions back into it, and `factory close` has full test coverage, but no shipped round has run `--remove-merged` live yet.
- Several factories running active rounds at the same time on one machine. The names and the locks are made for it.
- Two spec writers in one round.
- An agent CLI other than pi and Claude Code. [The agent CLIs](references/agent-clis.md) says what to find out first.
- A round on Linux. CI targets Ubuntu and macOS. Every live round so far has run on macOS.

Section 10 of the lessons has the whole list.

## Work on this repository

| Path | What it holds |
| --- | --- |
| `SKILL.md` | what the assistant reads first: the cast, the round step by step, and the rules |
| `references/` | what the assistant reads when a step needs it: the interview, the round, the agent CLIs, integration and delivery, and the lessons of the rounds with their evidence |
| `assets/factory/` | the templates of a factory folder |
| `assets/product/` | the pages of the factory of a product, which `scripts/factory init --new-product` makes |
| `scripts/` | holds the built `scripts/factory` binary after `./install.sh` builds it (not committed); `scripts/factory init` copies it into the `bin/` of a factory |
| `install.sh` | installs the skill for your user: the three committed parts above and the built `scripts/factory` binary |
| `tests/` | the checks of this repository |

Run `tests/run.sh` before a commit. `tests/run.sh status` runs only the files whose name contains that word. The tests need bash, python3, git, and Go, and they use shellcheck when it is installed. They start no agent. For a change to the Go code, `gofmt -l .` prints nothing, and `go vet ./...` and `go test ./...` pass.

A lesson of a round goes in `references/lessons.md` with its evidence. A rule of `SKILL.md`, "What holds a factory together", needs a row in section 11 of that file. The row says which script or check holds the rule, and `tests/lint.sh` fails without it.

After a change, commit it and run `./install.sh` again: the script installs the commit, not the working folder.

[CONTRIBUTING.md](CONTRIBUTING.md) says what a change needs before it is proposed. [SECURITY.md](SECURITY.md) says how to report a vulnerability.

## Credits

The procedures and principles in `assets/factory/skills/` come from pstack, in the repository `cursor/plugins`, except `verification-design`, which was written here and does not come from there. Their licence is MIT, © 2026 Lauren Tan, and [LICENSE-pstack](assets/factory/skills/LICENSE-pstack) has its text. [Borrowed skills](assets/factory/skills/README.md) says what was changed in each.

## License

Apache-2.0. See [LICENSE](LICENSE). The procedures and principles in `assets/factory/skills/` that come from pstack stay under MIT, as [LICENSE-pstack](assets/factory/skills/LICENSE-pstack) says.
