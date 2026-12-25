# The setup interview

The interview turns "I want these things done" into `PLAN.md`. Every question you do not settle now comes back during the round as a blocking question, while agents wait for the answer.

Treat the interview as a focused grilling, not a checkbox rush. Explore the repositories and the machine before you ask, never ask what code or commands already answer, and walk each high-leverage decision branch (scope, team harness/models/effort/skills, safety boundaries) with a concrete recommendation until every branch is resolved. Save "yes to all" bundling for low-risk defaults (prefix, reversible worktree choices, delivery mechanics), and never silently assume the current CLI, default models, effort levels, or skills.

Contents:
1. Start with two questions
2. Discover before you ask more
3. The four rounds of questions
4. Sizing the team
5. Writing the plan
6. The OK

## 1. Start with two questions

Only the operator knows these, so ask them first, together:

- **What do you want to work on?** A list of issues, a milestone, a section of a roadmap, a release, or a description in their own words.
- **In which repositories?** The path of each local checkout.

Everything else you can prepare before you ask.

A product that had a round may have a factory of its own: a folder with `factory/`, usually next to its repositories. Ask where it is when you do not find it. When there is one, most of the plan is written. Read its `factory/PLAN.md`, its `LESSONS.md`, and the actions of its last `RETRO.md` in `rounds/`. Then keep the rest of this interview short: show what the plan says and ask what is no longer true, and ask the goal, the queue and the names of this round. Do not ask again what the plan already answers. What changed is written in the product, with the operator's OK, before the round is made.

## 2. Discover before you ask more

Read, without changing anything. Come back with proposals, not with open questions.

For each repository:

| What | How | Why |
| --- | --- | --- |
| The state of the checkout | `git -C <checkout> status --short --branch` | Its branch, its uncommitted and untracked files are the operator's. The factory works in worktrees and never touches that checkout. |
| The base branch | `git -C <checkout> symbolic-ref --short refs/remotes/origin/HEAD` | Worktrees start from it. |
| The rules | `AGENTS.md` or its equivalent, the contribution guide, the pull request template, the last commits for the convention | They go to every agent through the plan. |
| Walden | `walden version`, `.walden/constitution.md`, `.walden/lessons.md`, the existing specifications | Revisions start from existing specifications. |
| The checks | package scripts, Makefile or task runner: lint, types, unit tests, build, end-to-end | An item is ready only when they pass. |
| A verify skill | `ls <checkout>/.agents/skills/verify-*/SKILL.md`, and wherever else the repository keeps its skills | It says how to launch the application, how to check which build is running, how to drive it and what evidence to keep. Without one, the checklist writes those commands again every round, and in the first round two of them were wrong. A repository without one gets a maintenance item, first in its queue: `skills/create-verification-skill/SKILL.md`. It is a new system of verification, so a reviewer reads the proposal of the implementer before anything is built (the plan, "Risks"). The items whose proofs run the application depend on that item: say so in the Notes of the Queue, and they merge its branch before those proofs ("Dependent items" in the plan). A repository with one gets its audit as a maintenance item, when the round changes what a user sees: `skills/maintain-verification-skill/SKILL.md`. |
| The CI | the workflow files: what runs, and what does not | What CI does not run, often the end-to-end suite, the factory must run itself. |
| The Walden version in CI | the install line in the workflows | A specification valid locally can fail the pull request. |
| The owner | who merges: `git -C <checkout> log --merges --format=%an -n 30 \| sort \| uniq -c` | In someone else's repository the pull request is a draft, and they merge. |

For the work:
- Read every issue or document the operator named.
- Group them into items. For each item find the repositories it touches, whether it is a new feature, a revision of an existing specification, a bug whose cause is not established, or maintenance, and what it depends on.
- Note what you could not tell: those are your questions.

For the machine:
- **Other local teams.** Tell the operator that `hc ls` can wake the selected Core. Check current terminal names and machine capacity with their agreement. A name must be free on that Core. Do not reserve an address such as `t7` as a name.
- **Whether another factory works on the same repositories, or uses the same exclusive resources.** The locks are machine-wide, so the runs will queue behind each other; items that change the same files will meet at delivery.
- What of the operator's is running that builds and tests could disturb: a development environment, containers, databases, ports.
- Which commands use something that exists once on the machine. An end-to-end command that rebuilds images with the tags the operator's environment uses is the typical case.
- Free disk, cores and memory: they limit how many implementers can run suites at once.
- **The agent CLIs the team can run on.** Check `hc --version`, `hc --skill` and the installed `herdr-core` skill. Check which interactive CLIs are available with `command -v pi` and `command -v claude`. Verify OSC 7501 support from their versions and release notes without starting a model. Record the CLIs, along with which providers or models the operator has available in those CLIs. Do not assume the team will run on whichever CLI you happen to be in. For a CLI on a subscription with a usage limit, read the usage with the operator now, on Claude Code with `/usage`: what is left of the session and of the week, and when each resets. [agent-clis.md](agent-clis.md) has what differs between the CLIs.

For an interface, when an item changes what a person sees:
- **The longest values.** Read in the code the limit of each thing the page shows: the length of a name, the longest message that a failure can bring. A fixture has short names, and a layout that holds them says nothing about the longest one.
- **The widths.** Read which widths the repository supports, in its styles or in its documentation.

For the technologies, needs and skills of the items:
- **What each item works in.** List the technologies in use that the item touches, each with the file that shows it, such as a manifest, and not every dependency of the repository. A library or a tool counts as one. A technology in use, in its version, is a fact and not a choice: nobody asks whether a Go repository may use Go.
- **What a source proposes.** A candidate is a technology that no repository of the round uses yet; an upgrade or a replacement of one in use is a candidate too. List each candidate with the words of the source and their place. The issues, the linked documents and what the operator says all count as sources. "We could use the Acme SDK for this" gives a candidate, and "we could move to version 6 of this driver" gives the upgrade, while the version in use stays a fact.
- **What the item demands.** A need is a quality or a kind of work that is no technology, such as accessibility, a data migration or concurrency. List each need with its evidence in the item, such as the form that it changes. A need with no evidence in the item is not listed.
- **What you could not read.** When a source or a manifest cannot be read, list what it would have shown as unknown, with its name, and never as "no candidates". Ask the operator about it, with question 6: can they open it, or say what it proposes? Without an answer it goes in the plan as unknown.
- **Where a skill can be.** Look for a skill for each technology and need, candidates and needs included, in three places, in this order, and stop at the first place that serves it.
  1. The repository: `ls <checkout>/.agents/skills/ <checkout>/.claude/skills/`, and wherever else it keeps its skills. The owner of the repository wrote those skills for this code.
  2. The skills that the operator has installed for the CLIs of the team, in the folders that [agent-clis.md](agent-clis.md) names for each CLI. The operator chose them already.
  3. skills.sh: `npx skills find <word>`. The word leaves the machine. Keep a name that is not public, or that may not be, out of every search outside the machine, such as a name of the project, of the operator or of a customer, or an internal SDK: search for it on the machine only, and ask the operator whether they have a skill for it.

  A need that a procedure or a principle of `skills/` already serves is still looked up in the first two places, and leads to no search outside the machine.
- **The result of each search** is one of three: a skill found, none found, or not searched and why, such as no network. A skill that you found is no reason to adopt its technology: the technology and the skill are two choices, asked separately, and a yes to the skill does not confirm the technology.
- **What the skill says.** Read it before you propose it. `npx skills use <owner/repo>@<skill>` prints a skill of skills.sh, and installs nothing. Note three things.
  - Who wrote it. Prefer the maintainers of the framework, whatever the order of the results. On 2026-11-27 a search for `quarkus` listed their skills seventh and eighth, with 239 and 206 installs, after four skills of one collection with about 8,700 installs each.
  - What it ships besides its text, in its repository. An agent runs a script of a skill on the operator's machine.
  - What it asks of an agent that the plan forbids or reserves, such as a push, a new dependency, or a sub-agent.

## 3. The four rounds of questions

Walk the rounds in order, one focused topic per turn. Give every question the answer you recommend and why. Do not collapse Round C (team, harness, models, effort, and skills) into Round D (rules of engagement): Round C is where quality and cost are decided, and it needs explicit confirmation before you write `PLAN.md`. If an answer leaves a branch ambiguous, follow up on that branch before moving on.

### Round A: the goal

1. **The outcome,** in one sentence. Propose it from what you read.
2. **What "done" means for the round.** Items ready locally, pull requests open, merged on the base branch, or a release candidate published. It decides where the round stops and what you report at the end. Ask too: does this round release, and which files carry the version? Propose the files you find, such as a manifest, a changelog or a constant in the code. When the round releases, the release is an item of the Queue from the start, with the revision of every specification that pins the version or the heading of the unreleased changes. In one round the version bump was left to the delivery. At integration it broke two acceptance criteria, and fixing them took about 1 h 30 min at the end of the round.
3. **What is out of scope,** even if it comes up. Agents find adjacent problems all the time: they are recorded as follow-ups, not worked.
4. **The time box and the budget,** and what happens when the budget is reached. Recommend: stop and ask. On a subscription the budget is its usage limit, which the operator's own sessions spend too: say what is left, when it resets, and what the round does when it is reached.
5. **The measures of success** for the retrospective. Default: items ready, defects found after the merge, duration, cost per agent, the operator's time.

### Round B: the work

6. **The queue.** Ask first about the candidates, before the queue is agreed, because an answer can change an item. For each candidate, with the dependency that it adds or upgrades: is it required, allowed or declined? Recommend one. A yes that does not say whether it is required or allowed is asked again, not interpreted. A candidate that the operator did not answer is open: nothing is inferred from silence or from a yes to another choice. Then show the table you built: item, feature name, repositories, kind, order, dependencies. Ask what to change.
7. **Bugs to reproduce first.** For each one: may the reproduction use real services or real data, or only a disposable environment?
8. **Repositories that belong to someone else.** Who reviews, and that the pull request will be a draft.
9. **What must be verified by a person.** Anything an agent cannot do: a desktop application, a device, a credential that cannot be shared. It goes in the checklist as the operator's step.
10. **The worst-case data of an interface,** when the round changes one. Propose the longest values you read in the code, and the widths. Ask what the code does not bound. Every screenshot of an item and every step of the checklist then uses that data. In one round the tester found three defects of the page that no screenshot of an item could show: names of 32 characters were cut, a long refusal was cut, and a placeholder wrapped to five lines. The corrections went back through the specifications, and took about four hours and an hour and a half.

### Round C: team, harness, models, effort, and skills

Stop here and grill these four choices explicitly. Never skip this round by assuming the CLI you are running in, default models, omitted effort flags, or base skills alone.

First, show what discovery found in two short blocks:
- **Available CLIs.** Give the executable, version, OSC 7501 support and any permission or usage limits.
- **Technologies, needs and skills.** One line for each technology in use, candidate and need: the item, what shows it, and the result of its search: the skill found, none found, or not searched and why. For a skill that was found: where it is, who wrote it, what it ships, and what the plan overrides in it. A procedure or a principle of `skills/` that serves an entry is shown as a fact: nobody asks the operator whether it is required, allowed or declined. Question 13 is asked on this block.

Then propose an explicit table and grill each column:

| Role | Count | Harness (CLI) | Model | Effort / Thinking | Skills |
| --- | --- | --- | --- | --- | --- |
| Orchestrator | 1 | `<cli>` | `<model>` | `<medium>` | `herdr-core` |
| Spec | 1 | `<cli>` | `<strongest model>` | `<high>` | `walden`, `walden-testability`, `<extra>` |
| Implementer | 2 | `<cli>` | `<model>` | `<high>` | `walden`, `<extra>` |
| Reviewer | 1 | `<cli>` | `<different model family>` | `<high>` | `walden`, `walden-testability`, `<extra>` |
| Tester | 1 (at integration) | `<cli>` | `<model>` | `<high>` | `none` |

11. **Harness (CLI) per role.** Confirm whether every role runs on one CLI or on a mixed team (for example mixing `pi` and Claude Code to get a different model family on the reviewer). For Claude Code confirm the permission mode (recommend `auto`); for `pi` state plainly that `pi` asks for no approval before a command.
12. **Model and reasoning effort per role.** Confirm which providers and models the operator has available, and settle both the **model** and the **effort/thinking level** (`low`, `medium`, `high`) for every role. Recommend a different model family for the reviewer than for the implementers, strongest model on `spec`, and note the cost/quality trade-off on routine implementers (mid-tier models can cut implementer cost by more than half at comparable review quality).
13. **Additional skills per role.** For each skill ask whether it is required, allowed or declined, and recommend one. A yes that does not say which is asked again, and a skill with no answer is open. Starting from the base skills of `team.tsv`, explicitly confirm which extra skills each role gets: repository skills, skills the operator already installed, or skills from `skills.sh` (give the exact `npx skills add <owner/repo> --skill <name> --global` command for any not yet installed). Ask explicitly whether the operator has any custom, domain, or internal skills they want attached to specific roles. Recommend framework skills for implementers (and for the spec writer and reviewer when a skill states API or design rules a review can check). An agent lists no other skill: fewer descriptions in its context, and no skill written for another job, such as this one. How each CLI gets a skill, and what can hide it from an agent, is in [agent-clis.md](agent-clis.md), section 5.

Wait for the operator's answers on Round C before moving to Round D.

### Round D: the rules of engagement and delivery

The defaults below are safe to approve in one line ("yes to all") or adjust item by item.

14. **Reserved decisions.** Show the default list of the plan template. Ask what to add or remove. Then ask the other half, in these words: every other choice that can be undone inside the worktrees, with a commit or a revision of the specification, is taken by default and listed at the end. Recommend yes: in the first round nearly every answer was "as you recommend", and 25 of 59 questions were never needed. This is where the operator agrees to be asked less.
15. **Delegated approval.** Who approves the Walden phases: the spec agent, you, or the operator. Recommend the spec agent: the testability matrix and the reviewer's critical reading replace the gate, and the reserved decisions stay with the operator. With the operator, every item stops three times for an approval. For a spec agent on Claude Code in `auto`, read [agent-clis.md](agent-clis.md) first: in one round its classifier refused that approval, and you approved in its place. Whoever approves, a design and a task plan are approved after the reviewer's round 0, with `bin/factory approve`. So are requirements with one of the risks that the plan lists, or in doubt. The others are approved without a reading, once the orchestrator has found no risk either, and never in the step that wrote them.
16. **The operator's environment.** What must never be touched. Whether anything may read it, for a measurement or a reproduction, and with which limits.
17. **Availability.** The operator's hours, and how to reach them. What the factory does while they are away. Recommend: go on with everything that is not blocked, and raise the foreseeable decisions before they leave.
18. **The names.** Propose a prefix based on the round name. Show the full names, including the tester and any monitor. Have the operator check them against other teams on the same Core. The prefix may be empty if the names are free.
19. **Integration and the manual test.** Recommend: integrate as soon as two items are ready, then daily; test the integrated build with a tester agent. Where the manual test runs: a disposable environment, or the operator's own after a backup. For a repository without a verify skill, where the new one lives. Recommend the repository itself, in `.agents/skills/verify-<app>/`, delivered with a pull request like any other change: every agent that works there then finds it. In a repository that belongs to someone else its owner decides; until then it stays in the factory folder, and lasts for the round.
20. **Delivery.** One pull request per repository from the integration branch, or one per item. How to merge: recommend a merge commit, so that each item can be reverted alone. Who merges: the operator, always. What the repository still gets before the pull request, such as documentation and screenshots, and who commits it: all of it, with the reviewer's reading of it and its fixes, comes before the final verify. What proves the base branch after the merge. Which release procedure the round hands over to.
21. **Languages.** The operator's, and each repository's.
22. **Telemetry.** Whether the round sends OpenTelemetry traces, logs and metrics, to which collector, and with which capture. Recommend off, or a collector on this machine with `metadata`. Say that `full` also sends prompts, completions and tool calls, cleaned of secrets but not of what the code itself says, and that a collector off this machine, or `full`, is the operator's decision. Record the answer, off included, as "The telemetry answer" of section 5 says: the collector goes in `OTEL_EXPORTER_OTLP_ENDPOINT` and the capture mode in `FACTORY_OTEL_CAPTURE`.

## 4. Sizing the team

Start from this, and adjust to the queue:

| Role | How many | Model and effort |
| --- | --- | --- |
| Orchestrator | 1 | a capable model: it dispatches, it does not design |
| Spec | 1; a second one for more than four features to specify | the strongest model, high effort |
| Implementer | 2 for five to ten items, 3 for more, when the machine can run that many suites at once | the strongest model, high effort |
| Reviewer | 1 | a different model from the implementers', when you have one: a different reader finds different things |
| Tester | 1, from integration | a strong model |

- Implementation is the longest phase, so the implementers are the role that scales. The spec writer and the reviewer were free for most of the first rounds: their limit was the operator's answers, not their own speed.
- The specifications can be the queue too. In a round of six features on a new repository one spec writer kept the implementers waiting about 113 minutes in all, and then waited about three hours in all for them.
- An agent that is idle costs nothing. An agent that is missing costs the hours its queue waits.
- Two implementers on the same repository share its heavy suites: give them different repositories when the queue allows.
- More than three implementers on one machine has not been tried. The exclusive resources run one at a time whatever the number, so their queue grows with the team.
- Maximum reasoning effort for every role has not proven its cost. Start with high, and measure.
- Each role has its own CLI: rounds have run on pi and on Claude Code, and one team can run on both. [agent-clis.md](agent-clis.md) has the row of each, and what the rounds learned about it. No round has mixed the two yet: when you do, start with one role on the second CLI.

## 5. Writing the plan

`scripts/factory init <factory-dir> --name "<round>" --prefix <prefix>` creates the folder, with `PLAN.md` from the template and the agent names already prefixed. Fill every `<…>`:

- **Write commands, not descriptions.** "Run the unit tests" makes each agent guess; the exact command does not.
- **Write what an agent cannot guess:** the environment variable that makes a suite fail, the generated file that is never edited, how a worktree gets its dependencies, the command that would erase the operator's data.
- **Name the exclusive resources** and write their hooks.
- **Name the verify skill of each repository** by the path of its `SKILL.md`. The agents start in the factory folder, and neither pi nor Claude Code loads a skill from the `.agents/skills/` of a worktree below it.
- **Fill "Choices":** a row for each choice of the interview, with its state, the operator's words, the source and the items, and for a skill the agents that get it and how; and a row for each need and each source that nobody could read. A skill that a row of the team already names and that its role does not need by itself, for example one that came with the product, is a choice of this round too: ask for its state in question 13 and give it a row. Without an answer it is open, and its entry leaves the row.
- **Write the worst-case data of an interface** under its repository, when the round changes one: the longest values and the widths.
- **Write the last repository change before the verify,** and who commits it, under "Integration and delivery". Leave the time of one verify run to the round, which measures it.
- **For agents on Claude Code,** fill the part "On Claude Code" of the plan, write `settings/<agent>.json` when they need an environment, and have the operator trust the factory folder before the start. Delete that part, and the monitor's row of the Team table, when no agent runs on it.
- **Compare the plan with what was asked,** before you ask for the OK. Show the operator, one line each, what the plan leaves out or changes, among the statements that only the interview holds and the proposals, permissions, refusals and exclusions of the sources. What an issue asks the product to do needs no line when the row of the Queue names that issue, and gets one when the row says something else. What stands in "Choices" is carried and is not asked again. With nothing left out or changed, say so in one line.
- **State the reserved decisions, what is taken by default and the delegation with their date.** Agents quote them.
- **Check host prerequisites before starting workers.** Confirm the installed toolchain meets each repository's minimum version, free disk has headroom for builds, and — when the round verifies a GUI or Keychain-backed application live — that the agents' session can reach an unlocked display and Keychain (an SSH `Background` session on macOS cannot write to a locked login Keychain).
- **Copy the goal** into `RETRO.md`, "Goal and cost", and what the round has to judge into "To judge in this round": the actions of the last retrospective, the rules of `references/lessons.md`, section 12, and each skill of the plan's Choices, with the agents that have it. The number that judges a skill is how many times its agents loaded it, or read its file when the plan gives it by path. On Claude Code, a session records the load of an installed skill as a call of the Skill tool.

Then fill `team.tsv` with the agreed CLI, model, effort, and skills for each role. Set the branch and agent prefixes in `factory.env`. Run `bin/factory agents up --dry-run`. A shell preview checks the rows but leaves live names unchecked. A preview in a Core terminal also checks the names. Live startup checks again. Settle each entry that the preview reports, and run `bin/factory agents skill <path>...` on every file that an agent gets ([agent-clis.md](agent-clis.md), section 5): a silent preview is not enough. Get the operator's explicit OK before starting any agent.

### The telemetry answer

The choice is recorded in the plan's Telemetry line and in `factory.env`, and a start stores the choice it ran with in `state/telemetry-choice/`. The service, the commands of the workers, `telemetry export`, `telemetry daemon` and `close` take it. The plan's Telemetry line must have its yes, in the one form that the factory recognises: `- **Telemetry:** on, <collector>, <capture mode>`. Any other text means off. The line counts only under `## Goal`, whose heading is not translated. The collector and `full` capture need their lines in `factory.env`, whatever the destination. A collector on this machine needs the same yes. The untouched line of the plan template, and lines taken from another round, are not an answer. A yes is for one round: `init` writes none in a new round, whatever template or product it comes from. To change it during a round, stop the workers and the service, then edit the plan's line and the lines of `factory.env`, then start again.

Record every answer, off included, in the plan's Telemetry line and with uncommented lines of `factory.env`. For off, the plan's answer is `off` and the line is `OTEL_EXPORTER_OTLP_ENDPOINT=""`. For a collector, the plan's answer is `on, <collector>, <capture mode>`, and the lines are `OTEL_EXPORTER_OTLP_ENDPOINT="<collector>"` and `FACTORY_OTEL_CAPTURE="<capture mode>"`, the capture mode `metadata` or `full`. Write the answers `off` and `on` in this form in every language.

## 6. The OK

Show one screen, in the operator's language:

- the goal and what "done" means;
- the items, as a table, and below it what the plan leaves out or changes of what was asked, one line each;
- the full team table (`Agent | Role | Harness (CLI) | Model | Effort / Thinking | Skills`), the agent prefix, any skills still to install, and what the round is likely to cost;
- what the agents will never do, and the decisions that come back to the operator;
- when you will next report.

Do not ask for OK if any cell of the team table (harness, model, effort, or skills) was assumed without being confirmed in Round C. Then ask explicitly whether to start the agents. From that moment the round costs money, and the operator should be the one who starts it.
