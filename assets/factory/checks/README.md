# Checks of this factory

A product has rules that no other product has. A check holds one of them where every round sees it, without a change to the scripts of `bin/`, which come from the skill.

- `checks/<name>.status.sh` runs each time somebody runs `bin/status.py`. Each line it prints is a line under Attention, after its name.
- `checks/<name>.delivery.sh` runs inside `bin/preflight-delivery.sh`: on an item before "ready", and on a head before the push. It refuses a head by ending with status 1, and the first line it printed says why.

Both are run with bash, and have `$ROOT`, the folder of the factory. A status check starts in that folder. A delivery check starts in the worktree that is checked, and gets the arguments of the call: the features, or `--all`.

## A check reads, and is quick

- **It changes nothing:** not a worktree, not a board, not the state of the machine. Anybody runs `bin/status.py` at any time, and a check that writes is a second writer in somebody's worktree.
- **A status check has 10 seconds.** After that it is stopped, and Attention says so. Attention also says when a status check ends with a status that is not zero: a check that is silent because it broke looks like one that found nothing.
- **A delivery check ends with 0, with 1, or with anything else.** 0: nothing to say. 1: the head is refused. Anything else: it could not check, and `bin/preflight-delivery.sh` ends with status 2, which is not a pass.
- **A line says what happened and who acts,** as the lines of `bin/status.py` do.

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
