# The factory of this product

This folder is the way a team of coding agents works on one product. It lasts from round to round, its retrospectives change it, and the people who work on the product share it.

The skill that it was made with, Walden Agentic Factory, is the same for every product. Nothing of this product goes into the skill, and no script of the skill is copied here.

## What is here

| Path | What it is |
| --- | --- |
| `factory/` | what is laid over the templates of the skill when a round starts. A file that has the path of a template takes its place: `factory/PLAN.md`, `factory/team.tsv`, a role in `factory/roles/`. A file with a path of its own is added: a hook in `factory/hooks/`, a check in `factory/checks/`, a script in `factory/bin/`, a document in `factory/docs/` |
| `.skeleton/` | the template of the skill that each file of `factory/` was taken from, and `.seen`, the list of the templates that the product has had, which tells an older skill from a newer one. The update below reads both. Do not edit them, and commit or take them back together with `factory/` |
| `LESSONS.md` | what the rounds of this product taught about working on it |
| `rounds/` | what stays of each round: its `RETRO.md`, its plan and its numbers |
| `local.env` | yours and your machine's: never committed. No script reads it: it is where you and your assistant write what is true on one machine only |
| `.open-rounds` | the rounds that you started from here on this machine and did not close yet: never committed |

In the files of `factory/` the folder of a round is written `{{FACTORY}}`, its name `{{NAME}}`, and an agent `{{PREFIX}}reviewer`: each round fills in its own. Keep them when you edit a file.

## A round

A round works in a folder of its own, outside every repository, made from the skill and from this folder:

```bash
<the skill>/scripts/factory init <work-folder> --product <this folder> --name "<round>" --prefix <prefix>
```

That work folder is what the skill calls a factory folder: the plan, the roles, the board, the worktrees. The goal and the queue of the round are written there, in its `PLAN.md`. Nothing of the round is committed here until it closes.

When the round is over, `bin/factory close` in its work folder keeps what stays of it in `rounds/<round>/` here: its `RETRO.md`, its plan and its numbers, without the paths of your machine. It also lists the worktrees that are not needed any more, and removes them only when it is run again with `--remove-merged`. A new round is refused while one that you started is not closed.

## What changes this folder

- **The retrospective of a round,** with the operator's OK. An action is a change to `factory/`: a line of the plan, a hook, a check. A lesson is a row of `LESSONS.md`. A retrospective never edits the skill.
- **A file of a round.** `<the skill>/scripts/factory init --take <path> --from <the folder of the round> --product <this folder>` brings in a file that a round changed or wrote: a role, a hook, a document. Pass `--update` when `factory/` already has that file. It puts back the placeholders that the round had filled, so that the next round fills its own. Do not copy the file by hand: the copy would carry the path and the agents of that round.
- **A new version of the skill.** `<the skill>/scripts/factory init --update-product <this folder>` brings into the files of `factory/` what the skill changed in their templates since they were taken. It changes them in place, so it wants this folder in a git repository, with nothing uncommitted in `factory/` and `.skeleton/`. Read what it brought, and commit. Where the skill and this product changed the same lines, the file gets the markers of a conflict: decide between them, remove the markers, and commit. A skill that is older than the one this folder was last updated with merges nothing: install the newer one.

A round does not start on a file that has those markers. It does not start on a file that is behind the skill either, unless it is told `--as-it-is`. The files of `factory/` are files: a round is refused when one of them is a link.

## What never goes here

- A path of somebody's machine, a key, a password. `local.env` says where such things are on your machine, and stays out of the repository.
- A copy of a script of the skill. `factory/bin/` is for the scripts of this product, under names that the skill does not use: a round refuses a name that the skill has.
- What a person needs to work on the product without a factory: the rules of the repository, its verify skill, its CI. Those stay in the repository of the product.
