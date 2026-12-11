# The setup interview

The interview turns "I want these things done" into `PLAN.md`. Every question you do not settle now comes back during the round as a blocking question, while agents wait for the answer.

Treat the interview as a focused grilling, not a checkbox rush. Explore the repositories and the machine before you ask, never ask what code or commands already answer, and walk each high-leverage decision branch (scope, team harness/models/effort/skills, safety boundaries) with a concrete recommendation until every branch is resolved. Save "yes to all" bundling for low-risk defaults (prefix, tab label, reversible worktree choices, delivery mechanics), and never silently assume the current CLI, default models, effort levels, or skills.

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
| A verify skill | `ls <checkout>/.agents/skills/verify-*/SKILL.md`, and wherever else the repository keeps its skills | It says how to launch the application, how to check which build is running, how to drive it and what evidence to keep. Without one, the checklist writes those commands again every round, and in the first round two of them were wrong. A repository without one gets a maintenance item, first in its queue: `skills/create-verification-skill/SKILL.md`. The items whose proofs run the application depend on that item: say so in the Notes of the Queue, and they merge its branch before those proofs ("Dependent items" in the plan). A repository with one gets its audit as a maintenance item, when the round changes what a user sees: `skills/maintain-verification-skill/SKILL.md`. |
| The CI | the workflow files: what runs, and what does not | What CI does not run, often the end-to-end suite, the factory must run itself. |
| The Walden version in CI | the install line in the workflows | A specification valid locally can fail the pull request. |
| The owner | who merges: `git -C <checkout> log --merges --format=%an -n 30 \| sort \| uniq -c` | In someone else's repository the pull request is a draft, and they merge. |

For the work:
- Read every issue or document the operator named.
- Group them into items. For each item find the repositories it touches, whether it is a new feature, a revision of an existing specification, a bug whose cause is not established, or maintenance, and what it depends on.
- Note what you could not tell: those are your questions.

For the machine:
- **What already runs in Herdr:** `herdr agent list` and `herdr tab list --workspace "$HERDR_WORKSPACE_ID"`. Another factory may be at work. Note the agent names and the tab labels in use, because names are unique in a session, and count the agents, because they share the machine with yours.
- **Whether another factory works on the same repositories, or uses the same exclusive resources.** The locks are machine-wide, so the runs will queue behind each other; items that change the same files will meet at delivery.
- What of the operator's is running that builds and tests could disturb: a development environment, containers, databases, ports.
- Which commands use something that exists once on the machine. An end-to-end command that rebuilds images with the tags the operator's environment uses is the typical case.
- Free disk, cores and memory: they limit how many implementers can run suites at once.
- **The agent CLIs the team can run on.** Run `herdr integration status` and note every CLI that is installed and integrated (`pi`, `claude`, others), along with which providers or models the operator has available in those CLIs. Do not assume the team will run on whichever CLI you happen to be in. For a CLI on a subscription with a usage limit, read the usage with the operator now, on Claude Code with `/usage`: what is left of the session and of the week, and when each resets. [agent-clis.md](agent-clis.md) has what differs between the CLIs.

For an interface, when an item changes what a person sees:
- **The longest values.** Read in the code the limit of each thing the page shows: the length of a name, the longest message that a failure can bring. A fixture has short names, and a layout that holds them says nothing about the longest one.
- **The widths.** Read which widths the repository supports, in its styles or in its documentation.

For the skills of the team:
- **What the items work in.** Read the manifests of each repository. Note the frameworks that an item of the queue touches, and count a library or a tool as one.
- **Where a skill for a framework can be.** Look in three places, in this order. Go to the next place only for a framework that has no skill yet.
  1. The repository: `ls <checkout>/.agents/skills/ <checkout>/.claude/skills/`, and wherever else it keeps its skills. The owner of the repository wrote those skills for this code.
  2. The skills that the operator has installed, in the folders that [agent-clis.md](agent-clis.md) names for each CLI. The operator chose them already.
  3. skills.sh: `npx skills find <word>`. The word leaves the machine. Search by the name of a framework, never by a name that belongs to the project, to the operator, or to a customer.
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

6. **The queue.** Show the table you built: item, feature name, repositories, kind, order, dependencies. Ask what to change.
7. **Bugs to reproduce first.** For each one: may the reproduction use real services or real data, or only a disposable environment?
8. **Repositories that belong to someone else.** Who reviews, and that the pull request will be a draft.
9. **What must be verified by a person.** Anything an agent cannot do: a desktop application, a device, a credential that cannot be shared. It goes in the checklist as the operator's step.
10. **The worst-case data of an interface,** when the round changes one. Propose the longest values you read in the code, and the widths. Ask what the code does not bound. Every screenshot of an item and every step of the checklist then uses that data. In one round the tester found three defects of the page that no screenshot of an item could show: names of 32 characters were cut, a long refusal was cut, and a placeholder wrapped to five lines. The corrections went back through the specifications, and took about four hours and an hour and a half.

### Round C: team, harness, models, effort, and skills

Stop here and grill these four choices explicitly. Never skip this round by assuming the CLI you are running in, default models, omitted effort flags, or base skills alone.

First, show what discovery found in two short blocks:
- **Available harnesses (CLIs):** the output of `herdr integration status` (`pi`, `claude`, or others) and any permission/usage caveat.
- **Detected frameworks and skills:** the frameworks found in repository manifests, the skills already installed on the machine (`~/.agents/skills/`, `~/.pi/agent/skills/`, `~/.claude/skills/`), the repository skills, any candidate skills found on `skills.sh` (who wrote each, what it ships, what the plan overrides), and which frameworks have no skill yet.

Then propose an explicit table and grill each column:

| Role | Count | Harness (CLI) | Model | Effort / Thinking | Skills |
| --- | --- | --- | --- | --- | --- |
| Orchestrator | 1 | `<cli>` | `<model>` | `<medium>` | `herdr` |
| Spec | 1 | `<cli>` | `<strongest model>` | `<high>` | `walden`, `walden-testability`, `<extra>` |
| Implementer | 2 | `<cli>` | `<model>` | `<high>` | `walden`, `<extra>` |
| Reviewer | 1 | `<cli>` | `<different model family>` | `<high>` | `walden`, `walden-testability`, `<extra>` |
| Tester | 1 (at integration) | `<cli>` | `<model>` | `<high>` | `none` |

11. **Harness (CLI) per role.** Confirm whether every role runs on one CLI or on a mixed team (for example mixing `pi` and Claude Code to get a different model family on the reviewer). For Claude Code confirm the permission mode (recommend `auto`); for `pi` state plainly that `pi` asks for no approval before a command.
12. **Model and reasoning effort per role.** Confirm which providers and models the operator has available, and settle both the **model** and the **effort/thinking level** (`low`, `medium`, `high`) for every role. Recommend a different model family for the reviewer than for the implementers, strongest model on `spec`, and note the cost/quality trade-off on routine implementers (mid-tier models can cut implementer cost by more than half at comparable review quality).
13. **Additional skills per role.** Starting from the base skills of `team.tsv`, explicitly confirm which extra skills each role gets: repository skills, skills the operator already installed, or skills from `skills.sh` (give the exact `npx skills add <owner/repo> --skill <name> --global` command for any not yet installed). Ask explicitly whether the operator has any custom, domain, or internal skills they want attached to specific roles. Recommend framework skills for implementers (and for the spec writer and reviewer when a skill states API or design rules a review can check). An agent lists no other skill: fewer descriptions in its context, and no skill written for another job, such as this one.

Wait for the operator's answers on Round C before moving to Round D.

### Round D: the rules of engagement and delivery

The defaults below are safe to approve in one line ("yes to all") or adjust item by item.

14. **Reserved decisions.** Show the default list of the plan template. Ask what to add or remove. Then ask the other half, in these words: every other choice that can be undone inside the worktrees, with a commit or a revision of the specification, is taken by default and listed at the end. Recommend yes: in the first round nearly every answer was "as you recommend", and 25 of 59 questions were never needed. This is where the operator agrees to be asked less.
15. **Delegated approval.** Who approves the Walden phases: the spec agent, you, or the operator. Recommend the spec agent: the testability matrix and the reviewer's critical reading replace the gate, and the reserved decisions stay with the operator. With the operator, every item stops three times for an approval. For a spec agent on Claude Code in `auto`, read [agent-clis.md](agent-clis.md) first: in one round its classifier refused that approval, and you approved in its place. Whoever approves, a design and a task plan are approved after the reviewer's round 0, with `bin/factory approve`.
16. **The operator's environment.** What must never be touched. Whether anything may read it, for a measurement or a reproduction, and with which limits.
17. **Availability.** The operator's hours, and how to reach them. What the factory does while they are away. Recommend: go on with everything that is not blocked, and raise the foreseeable decisions before they leave.
18. **The names.** A short prefix for the agents, and the label of their tab. Propose them from the round's name, after checking that no live agent uses the prefix. Say the names in full: `<prefix>-orchestrator`, `<prefix>-spec`, `<prefix>-implementer`, `<prefix>-implementer2`, `<prefix>-reviewer`, later `<prefix>-tester`. The operator will look for these names among the panes of every factory they run, so let them choose. Without other factories in the session the prefix can be empty.
19. **Integration and the manual test.** Recommend: integrate as soon as two items are ready, then daily; test the integrated build with a tester agent. Where the manual test runs: a disposable environment, or the operator's own after a backup. For a repository without a verify skill, where the new one lives. Recommend the repository itself, in `.agents/skills/verify-<app>/`, delivered with a pull request like any other change: every agent that works there then finds it. In a repository that belongs to someone else its owner decides; until then it stays in the factory folder, and lasts for the round.
20. **Delivery.** One pull request per repository from the integration branch, or one per item. How to merge: recommend a merge commit, so that each item can be reverted alone. Who merges: the operator, always. What the repository still gets before the pull request, such as documentation and screenshots, and who commits it: all of it, with the reviewer's reading of it and its fixes, comes before the final verify. What proves the base branch after the merge. Which release procedure the round hands over to.
21. **Languages.** The operator's, and each repository's.
22. **Telemetry.** Whether the round sends OpenTelemetry traces, logs and metrics, to which collector, and with which capture. Recommend off, or a collector on this machine with `metadata`. Say that `full` also sends prompts, completions and tool calls, cleaned of secrets but not of what the code itself says, and that a collector off this machine, or `full`, is the operator's decision. The answer fills the Telemetry line of the plan and the lines of `factory.env` (`OTEL_EXPORTER_OTLP_ENDPOINT`, `FACTORY_OTEL_CAPTURE`).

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
- **Name each skill that the operator added for a framework** under its repository, with the work it is for. Give the name of an installed skill, and the path of the `SKILL.md` of a skill that the repository ships. Where a skill and the plan disagree, the plan wins, and its template says so.
- **Write the worst-case data of an interface** under its repository, when the round changes one: the longest values and the widths.
- **Write the last repository change before the verify,** and who commits it, under "Integration and delivery". Leave the time of one verify run to the round, which measures it.
- **For agents on Claude Code,** fill the part "On Claude Code" of the plan, write `settings/<agent>.json` when they need an environment, and have the operator trust the factory folder before the start. Delete that part, and the monitor's row of the Team table, when no agent runs on it.
- **State the reserved decisions, what is taken by default and the delegation with their date.** Agents quote them.
- **Check host prerequisites before starting workers.** Confirm the installed toolchain meets each repository's minimum version, free disk has headroom for builds, and — when the round verifies a GUI or Keychain-backed application live — that the agents' session can reach an unlocked display and Keychain (an SSH `Background` session on macOS cannot write to a locked login Keychain).
- **Copy the goal** into `RETRO.md`, "Goal and cost", and what the round has to judge into "To judge in this round": the actions of the last retrospective, the rules of `references/lessons.md`, section 12, and each skill that the operator added for a framework, with the agents that have it. The number that judges a skill is how many times its agents loaded it. On Claude Code, a session records the load of an installed skill as a call of the Skill tool.

Then fill `team.tsv`, with one row per agent, its CLI, its model and its skills, and `factory.env`, with the branch prefix and the tab label. `bin/factory agents up --dry-run`, run inside Herdr, confirms that the names are free and that each CLI finds the skills of its rows, before anything starts.

## 6. The OK

Show one screen, in the operator's language:

- the goal and what "done" means;
- the items, as a table;
- the full team table (`Agent | Role | Harness (CLI) | Model | Effort / Thinking | Skills`), the tab name, any skills still to install, and what the round is likely to cost;
- what the agents will never do, and the decisions that come back to the operator;
- when you will next report.

Do not ask for OK if any cell of the team table (harness, model, effort, or skills) was assumed without being confirmed in Round C. Then ask explicitly whether to start the agents. From that moment the round costs money, and the operator should be the one who starts it.
