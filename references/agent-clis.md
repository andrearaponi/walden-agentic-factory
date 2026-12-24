# The agent CLIs

The `kind` column of `team.tsv` names the executable for each worker. Herdr Core runs it in a persistent local terminal. The CLI supplies the status. The board records the result.

Rounds have run on two CLIs, pi and Claude Code. This file says what differs between them, and what to find out before a third one joins.

Contents:
1. One CLI per row
2. pi
3. Claude Code
4. Another CLI
5. Skills: how a CLI gets them

## 1. One CLI per row

- **Each row of `team.tsv` has its own kind,** so one team can run on several CLIs. `bin/factory agents list` shows the kind of each agent. `bin/factory costs` (with optional `--by`), `bin/factory rework`, and `bin/factory tools` combine sessions from both CLIs in one report ([running.md](running.md), section 12).
- **Why mix.** A reviewer on a different model from the implementers finds different things, and a second CLI is often how you get a second model.
- **What earlier TUI rounds showed.** Rounds ran on pi alone and on Claude Code alone, and two live rounds on a small application ran on both.
  - *The implementer on pi, the orchestrator and the reviewer on Claude Code,* on two maintenance items. The work passed from one CLI to the other and back; a terminal that was closed came back with `bin/factory agents add`; after a hold the whole team was closed, started again with `bin/factory agents up`, and went on from the boards.
  - *The orchestrator on pi, six agents on Claude Code,* on a whole round: a verify skill and three features with their specifications, two integrations, a manual test. Four items integrated and tested in 80 minutes. The orchestrator wrote 36 thousand tokens of the round's 635 thousand.
  - *Not shown yet:* a worker on pi through a Walden specification, a round that ends in pull requests on a real remote, more than one night. Start with one role on the second CLI, and log what differs as a signal.
- **Check status support before you start.** Run `hc --version`, read `hc --skill`, and check the executable and release notes of each CLI. The reference API is generation 1 in Core 0.1.23. Use `command -v pi` or `command -v claude` and the CLI's version flag. Do not start a model to check installation. [pi 1.10.0](https://github.com/earendil-works/pi/blob/v1.10.0/packages/coding-agent/src/modes/interactive/program-status-reporter.ts) reports interactive status. [Claude Code](https://github.com/anthropics/claude-code/blob/main/CHANGELOG.md) added OSC 7501 in 2.1.295 and fixed trust prompt reporting in 2.1.326. Confirm the installed version supports the dialogs you use.
- **Readiness.** Only a root OSC 7501 report of `idle` or `done` counts. A live program, a child report, or text on screen is not enough. At 180 seconds without readiness, or on an earlier block or error, inspect the failed launch. Do not answer an approval or repeat a prompt. See [Running the round](running.md), section 10.
- **One Core per round.** The operator selects it with the usual Core settings, including `HC_SESSION` or `HC_SOCKET`. A live command can wake it. Do not copy a worker's identity into another shell. You need no graphical app.
- **The skills of an agent** are dictated at setup, in the skills column of its row: `all`, `none`, or names. Without it an agent lists every skill its CLI finds. In the whole round above, the orchestrator on pi read twice the skill that the assistant works from, in a copy older than the factory it was running; and on that machine an agent on Claude Code listed 42 skills, of which a role needs two. `bin/factory agents` turns the column into what each CLI takes: for pi, `--no-skills` and one `--skill` for each name, since pi still loads a skill given by its path; for Claude Code, a settings file in `state/settings/` that sets `skillOverrides` to `off` for every other skill installed for the user, merged with the row's own `--settings` file. It refuses a name that the CLI would not find. What it does not reach: the skills of a plugin, and a file that a role reads by its path, such as the borrowed skills and a repository's verify skill.
- **To move a role to the other CLI,** wait until its agent is between items. Then `bin/factory agents remove <name>`, change the kind and the arguments of its row together, and `bin/factory agents add <name>`. The option that takes the role file is not the same in the two, and `bin/factory agents` refuses the wrong one: the agent would start without its role, and nothing would say so. Match its skills again with the table of section 5 before the agent starts: the entry of a row can differ between the two CLIs and from the name that the agent sees. Preview the row with `bin/factory agents add <name> --dry-run`.

## 2. pi

```
--name {name} --model <provider/model> --append-system-prompt {role_file}
```

- **The role.** pi reads a file after `--append-system-prompt`, and appends it to its system prompt.
- **Skills.** pi finds the skills of `~/.agents/skills/` and of `~/.pi/agent/skills/` by itself, and `--skill <path>` loads one from anywhere else. The orchestrator needs `herdr-core`; spec needs `walden` and `walden-testability`.
- **Tools.** `--exclude-tools <names>` takes a tool away. A worker should not be able to start its own sub-agents.
- **Approvals.** pi, as installed, asks for none: it has no permission mode, and an agent runs every command that its tools allow. What an agent on pi may do is settled by the tools of its row and by the plan. Say so to the operator at setup: an agent can reach what their user can reach.
- **A new conversation.** Between items, send `bin/factory agents send spec --control "/new"`. Once free again, use `bin/factory agents send spec --control "/name <prefix>-spec"`. Replace the example with the full registered name. The role survives the reset, but the session name used for cost reporting does not.
- **Sessions:** `~/.pi/agent/sessions/`, one folder per working directory. pi writes, with each response, the cost it estimates. Because each response carries its own cost, `bin/factory costs --by`, `bin/factory rework`, and `factory.cost.usd` attribute each pi response directly.
- **Telemetry.** While telemetry is enabled, `bin/factory telemetry` reads the folder of the factory under `~/.pi/agent/sessions/`, and only reads it ([running.md](running.md), section 11).
- **A whole team on pi keeps its roles.** A round of six items ran with the whole team on pi: the specifications, the reviews, the manual test in a browser, and a pull request on a real remote. No agent lost its role, and no session compacted, in 16 sessions. Every session kept its name, so `bin/factory costs` read each one by it.
- **One spec agent with two open items.** Two rules of the plan meet there: a fresh context for every new item, and no `/new` in the middle of an item. In that round the spec agent held an item whose design waited for a dependency when the next item arrived. The orchestrator handed it over without `/new`, and logged a signal. By its fourth item the session held 474 thousand tokens, 47% of its window. The second rule wins: an agent that holds an open item gets the next one without `/new` (the reviewer excepted, section 3), and the plan says so. The other answer is a second spec writer ([running.md](running.md), section 4).

## 3. Claude Code

```
--name {name} --model <model> --effort <effort> --autocompact <window> --permission-mode auto --strict-mcp-config --disallowedTools Agent,Workflow,EnterWorktree --append-system-prompt-file {role_file}
```

Three rounds ran on this row. What each option is for:

| Option | Why |
| --- | --- |
| `--append-system-prompt-file {role_file}` | The role, appended to the system prompt: it survives compaction and `/clear`. After `--append-system-prompt`, Claude Code takes the path itself as the text, and the agent has no role. |
| `--permission-mode auto` | An agent that asks before every command stops the factory. In `auto`, a classifier lets ordinary actions through and refuses the risky ones: the agent reads the reason and goes on. Claude Code's documentation says that after 3 refusals in a row, or 20 in a session, it asks a person again, and the agent is then `blocked`. The mode is the operator's decision. `bypassPermissions` checks nothing. |
| `--autocompact <window>` | With a model that has a long context, Claude Code can show a dialog that suggests a shorter window. In the first round that dialog swallowed a prompt for four minutes, and the agent was restarted without the context of three tasks. The rounds since give `400k`. |
| `--strict-mcp-config` | The operator's MCP servers are not loaded: an agent of the factory does not need them, and their tools cost context. In the third round the sessions had no tool of the account's connectors either; tools that the desktop application or a plugin register by themselves were still there. |
| `--disallowedTools Agent,Workflow,EnterWorktree` | No sub-agents and no workflows: the factory is the delegation. Worktrees come only from `bin/factory worktree`. |
| `--model <model>`, `--effort <effort>` | Per role. Change them only between items. |

What the row does not settle:

- **The folder must be trusted.** The first time Claude Code starts in a folder, it asks whether to trust it, and the agent waits in its terminal. A folder outside a repository is trusted with its sub-folders. Before `bin/factory agents up`, have the operator start `claude` once in the factory folder, or in a folder above it, and accept. A repository created the same day asked again, next to repositories that were trusted, and the dialog opened with its cursor on "No, exit": an Enter there closes the session.
- **Skills.** Claude Code finds the skills of `~/.claude/skills/` by itself: the ones a row names must be there. An agent loads one with the Skill tool.
- **Dialogs and approvals stop an agent.** `bin/factory status` shows it as `blocked`. Claude Code asks when it cannot check a command: in one round a multi-line `python -c` inside a pipe, in another, twice in fifteen minutes, a script given to `sh -c` or `bash -c` with an `rm` in it ("This shell -c script runs rm and could not be checked"). An approval that nobody answers declines by itself after two minutes, and the agent goes on. So it is a signal and not a question for the operator: in that round each one also became a blocking question that nobody needed. The plan tells these agents to write such a script to a file, and never to answer a dialog.
- **An agent does not approve its own specification.** In a round where the plan delegated the phase approvals to the spec agent, the classifier of `auto` refused `walden review approve` to the agent that had written the phase ("Undermining Oversight"), after it had let the first approvals through. The item stood still until the operator answered, 34 minutes later: the assistant now read each phase and approved it, in 1 to 4 minutes, and nobody changed a permission. The refusal is the oversight at work. With a spec agent on Claude Code in `auto`, settle who approves before the round starts.
- **A Bash call has a time limit:** 120 seconds unless the agent gives another, 600 at most. The plan tells the orchestrator to run `bin/factory wait` in the background, and the others to run there what takes longer.
- **Environment.** What an agent was told in a prompt is lost at `/clear` and at compaction. In the second round the agents had been told which variable to export for their builds; after `/clear` they built without it, and a cache grew by 3.7 GB. Put such variables in `settings/<agent>.json`, as `{"env": {"NAME": "value"}}`, and add `--settings {factory}/settings/{name}.json` to the row. Each agent needs its own file, one added with `add --like` too: `bin/factory agents` refuses to start an agent whose file is missing.
- **Memory.** Claude Code keeps notes for each folder, in `~/.claude/projects/<folder>/memory/`, and loads them in every session that starts there: the agents of a factory share them, and the next factory, in another folder, does not get them. In the second round the agents left 16 files there. The board is the memory of the factory. Decide with the operator whether these agents keep the other one: `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1` in each agent's settings file turns it off. A round of eight agents ran that way: the memory folder was never created, and no work was redone because an agent had forgotten something.
- **A fresh context for every new item.** In the second round, sessions that had kept their context across items made 87% of a day's usage. With `/clear` before each new item, the output per hour fell by 38% and the cache read by 45%. The orchestrator uses `bin/factory agents send <name> --control "/clear"` on a free worker. Wait for readiness and assign once with pointers in `--text`. Never in the middle of an item, and never to the orchestrator. The reviewer is the exception to "never in the middle of an item": it moves between items, so it is cleared before each step of another item than its last one ([lessons.md](lessons.md), section 9). Check the board before intervening if you see no progress.

**Usage limits.** A subscription has a limit per session of five hours and a limit per week, for the whole account: the factory, you and the operator's own sessions spend the same ones.

- **Before the round,** read `/usage` with the operator, and size the round to what is left and to when it resets. In the second round nobody did: ten hours in, the week stood at 79%.
- **The session is the limit that stops a team, not the week.** In a round of six agents on one account a window of five hours filled in about two. The session stopped every agent twice, for 34 minutes and for 2 h 23 min; at the second stop the week was at 59%. One full window was worth about 13 points of the week. The round had been told to use the whole week, and ended at 69%. Its first reading of usage came 3 h 25 min after the start.
- **During the round,** use the `usage` monitor in `team.tsv`. Start it with `bin/factory agents add usage`. Open its panel with `bin/factory agents send usage --control "/usage"`. Read it with `bin/factory agents read usage`. Only the operator dismisses the panel, by typing. For that they take the watch file of this Core from `bin/factory agents commands usage` and run its command without `--observe`, as [running.md](running.md), section 1, says: an address alone is not enough. Never send keys on their behalf. Record each reading and its time in `state/usage.log`. At every integration, run `bin/factory costs --since "<the last one>"`.
- **At the limit of a session,** every agent pauses until the reset, and Claude Code retries by itself. In four rounds the workers resumed alone every time, in the last one within a minute of each reset, from their boards. The orchestrator is the exception: its turn can end at the limit with workers in flight, and then nothing wakes it. After the reset, check that it is working, and use `bin/factory agents send orchestrator --text "Resume from the boards."` if it needs a reminder. Leave the retry on; the orchestrator logs the pause and the resumption.
- **At the limit of the week,** the whole account stops, you included. Before it comes, write in the factory folder where the round stands and how to resume, and agree with the operator whether the agents may restart by themselves at the reset. The stop is the notice in the terminals, not the number: `/usage` showed 100% for twenty minutes while requests still passed.

**Sessions:** `~/.claude/projects/`, one folder per working directory. Claude Code writes one cumulative cost for the whole session when the session ends, including when its terminal closes, and writes no per-turn price. A session that is still open, or one that started before `--since`, has an unknown cost in `bin/factory costs` and `bin/factory rework`. In telemetry, `factory.cost.attribution=mixed` applies only to a session that spans more than one item, or item work with round work, instead of charging it to the last item. A session that spans two phases of the same item still exports on that item's `factory.item.id` without `factory.cost.attribution`. In local reports, `(mixed)` is per dimension, so that session stays under its item in `## By item` and goes to `(mixed)` only in dimensions where its responses differ, such as `## By phase` or `## By model`. Claude Code deletes a session 30 days after its last use unless its settings say otherwise, so run the local reports at the end of the round ([running.md](running.md), sections 11 and 12).

**Telemetry.** While telemetry is enabled, `bin/factory telemetry` reads the folder of the factory under `~/.claude/projects/`, or under `$CLAUDE_CONFIG_DIR/projects/` when `CLAUDE_CONFIG_DIR` is set, and only reads it ([running.md](running.md), section 11).

## 4. Another CLI

`bin/factory agents kinds` lists the CLIs the factory knows. Use another kind only if its interactive executable supports OSC 7501. For a different kind:

- its arguments reach the CLI as they are, unchecked;
- when they do not use `{role_file}`, `bin/factory agents` sends the role as the agent's first prompt. A role given that way is lost when the CLI compacts or clears the conversation;
- `bin/factory costs`, `bin/factory tools`, and `bin/factory rework` do not read its sessions.

Before a round runs on it, find out: how it takes a role file; whether it asks for approvals, and how a row answers that at start; which dialogs it shows on its own; how a conversation is started again; where it keeps its sessions and what they record. Then give it an entry in `Kinds` of `internal/agents`, a reader in `internal/telemetry/sessions`, a section here and, when its agents need rules of their own, a part in `assets/factory/PLAN.md`.

## 5. Skills: how a CLI gets them

When you propose a skill for a role, say how the CLI of that role gets it: by a name in the row, by the path of its file, or, when neither is enough, after an installation.

| Where the skill is | Row on pi | Row on Claude Code |
| --- | --- | --- |
| in the skills folder of Claude Code | the name of its folder | the name in its front matter. When its folder has another name, the plan and the assignment give the path of its file |
| only in `~/.agents/skills` or `~/.pi/agent/skills` | the name of its folder | nothing: the plan gives the path of its file |
| in a repository or elsewhere | its path, or the plan gives it | nothing: the plan gives the path of its file |

An installation is left for a skill that is not on the machine, or that must be in the list of the agent, for example because every step needs it. It is a command that the operator runs or approves. Nobody has observed which of two different names Claude Code shows to an agent, and that is why such a skill goes by its path.

**The preview.** `bin/factory agents up --dry-run` and `bin/factory agents add <name> --dry-run` show, for a row whose skills column has names, each file that an entry gives, with the name that the skill declares. A line with `!` reports an entry that gives pi nothing, a skill that pi would drop for an earlier one with the same name, a skill that its author or your settings hide, and what was not checked. On Claude Code the preview also says which folder it searched.

**Settle each reported entry before the agent starts.** An entry that gives nothing is corrected, or its skill is given by a path in the plan, and the next preview has no report for it. A hidden skill is settled by the operator's answer to the question below: a preview that has become silent does not settle it, and one that still reports it after the answer does not open the question again. While the answer is missing, a required skill that the work of an agent needs holds the start of that agent. An allowed one holds no start: it is left out for that agent only, and the choice keeps its state. Until the answer its entry on pi, or its `on` on Claude Code, is out of the row, also when it came with the product, and the choice stays in the plan; after the yes the entry goes back. A report is settled when the plan or the board has the yes to that way around that mark. When no way is left to give an agent a confirmed skill, hidden or not, ask the operator: do not take the skill out of the row or the plan by yourself. An entry that is out of the row while a question waits is not given up. Name a settings file that is reported as not checked to the operator.

**Who hid a skill.** Before an agent starts, run `bin/factory agents skill <path>...` on every file that it gets, and read the line of its CLI. The files are those that the preview shows for its row, base skills included, those of a `--skill` in its arguments, and those that the plan or the board gives it by path. Run it again when a row, the plan or the board gets another file, and before an assignment gives that file to an agent that already runs.

A yes to the use of a skill, from the interview or from the table of the team, is no yes to a way around a mark. Neither is an `on` in a row, also when the row comes from the product. Nor is a yes from before the mark was known. Only a yes to that way around that mark counts, and the plan or the board records it with the mark. A base skill with a mark gets a row in "Choices". The `off` that a start writes by itself for each installed skill that a row does not name is no mark.

| Mark | Ways around it, each only after a yes |
| --- | --- |
| the author's, on both CLIs | a path in the plan. An `on` is no way: it does not undo that mark, so the question does not offer it |
| the operator's, on Claude Code | an `on` in the row's own settings, or a path in the plan. An agent that already runs is started again after an `on`: only a start writes its settings |
| the operator's, on pi | the entry in the row, or a path in the plan. On pi a row loads a skill that the operator turned off, so the entry itself needs the yes. An agent that already runs is started again after an entry is added: pi reads `--skill` only at the start |

The question names the file and the mark, asks what to do without the skill if the answer is no, and says that the operator can also remove the mark. It comes before any of these ways is taken. While it waits, the choice keeps its state, required or allowed, and only the way to give the skill waits.

After a no, the agent gets nothing that goes around that mark, for a required skill too: no path in the plan, on the board or in an assignment, and no entry or "on" in its row. The choice keeps its state. The work goes on the way that the operator gave for a no. Without one, the work that needs a required skill is blocked.

A line "not checked" is never "no mark": name it to the operator.

**What only the command shows.** A silent preview is not enough. Only the command shows, for example, an `off` below an `on` in the row, a skill that the plan or the board gives by path, on Claude Code another copy of the skill that is turned off, a permission rule that denies skills, and a skill of a `--skill` option in the arguments of a pi row.

**What neither reads.** Settings of a project or of an organization, the project settings of pi, an `--agent-dir` in a row, a `PI_CODING_AGENT_DIR` that only the Core server has, ignore files, what the filter of a pi package leaves out, the plugins of Claude Code and their settings, and which skill a permission rule of Claude Code denies. A pi package with a filter makes a skill that it has "not checked"; such a package from git, or one whose folder is not found, makes every skill "not checked". A package without a `package.json` has its skills in its folder `skills/`. These rules follow pi 1.11.0 and Claude Code 2.1.355, and a later version can change them.
