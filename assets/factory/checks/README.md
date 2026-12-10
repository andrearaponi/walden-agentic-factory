# Checks of this factory

A product has rules that no other product has. A check holds one of them where every round sees it, without a change to the scripts of `bin/`, which come from the skill.

- `checks/<name>.status.sh` runs each time somebody runs `bin/factory status`. Each line it prints is a line under Attention, after its name.
- `checks/<name>.delivery.sh` runs inside `bin/factory preflight`: on an item before "ready", and on a head before the push. It refuses a head by ending with status 1, and the first line it printed says why.

Both are run with bash, with nothing to read on their standard input. Both have `$ROOT`, the folder of the factory, and so has every command that they run. A status check starts in that folder. A delivery check starts in the worktree that is checked, and gets the arguments of the call: the features, or `--all`. The checks of a kind run in the order of their names. A name that starts with a dot is not run.

## A check reads, and is quick

- **It changes nothing:** not a worktree, not a board, not the state of the machine. Anybody runs `bin/factory status` at any time, and a check that writes is a second writer in somebody's worktree. A plain `git status` writes the index of the worktree: ask with `git --no-optional-locks status`.
- **A status check has 10 seconds, and 64 KB to print.** Past either it is stopped with what it started, and Attention says so. Attention shows the first 20 lines that it printed, each cut at 300 characters. Attention also says when a status check ends with a status that is not zero, with the first line of its standard error: a check that is silent because it broke looks like one that found nothing. What a check that ends with 0 writes to its standard error is not shown.
- **A delivery check ends with 0, with 1, or with anything else.** 0: nothing to say. 1: the head is refused: the first line that it printed, on either stream, is the reason, and the eleven lines after it are shown below. Anything else: it could not check, and `bin/factory preflight` ends with status 2, which is not a pass. A script that fails by itself often ends with 1 as well: that head is refused too, and the failure is the reason that is shown.
- **A delivery check has no limit of time.** The delivery waits for it to end.
- **A check that is not a file is not a pass.** A folder with the name of a check, or a link that leads nowhere, is said: under Attention for a status check, and with status 2 for a delivery check.
- **A line says what happened and who acts,** as the lines of `bin/factory status` do.

## Example: a dependency is the operator's decision

`checks/dependencies.status.sh`:

```bash
# Say which item changed the manifest since it left the base branch of its repository.
for wt in "$ROOT"/wt/*/*; do
  case "$(basename "$wt")" in _*) continue ;; esac
  base=$(git -C "$wt" merge-base HEAD origin/HEAD 2> /dev/null) || continue
  if [ -n "$(git -C "$wt" diff --name-only "$base" HEAD -- package.json)" ]; then
    echo "${wt#"$ROOT"/} changed package.json: a dependency is the operator's decision, so raise it as a question"
  fi
done
```

## Example: a generated file is never edited by hand

`checks/generated.delivery.sh`:

```bash
# Refuse a head that changes what the build writes.
base=$(git merge-base HEAD origin/HEAD) || exit 2
changed=$(git diff --name-only "$base" HEAD -- dist/)
if [ -n "$changed" ]; then
  echo "generated files changed: $(printf '%s\n' "$changed" | head -n 3 | tr '\n' ' ')"
  echo "Change their source and build again: nobody edits dist/ by hand."
  exit 1
fi
```

A check that every product would need is not a check of this factory: it is a proposal to the skill, in "To propose to the skill" of `RETRO.md`.
