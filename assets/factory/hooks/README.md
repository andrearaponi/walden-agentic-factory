# Hooks of the exclusive resources

`bin/factory lock <resource> -- <command>` sources two optional files around the command, in a bash shell:

- `hooks/<resource>.pre.sh`, before the command: export what the command needs, and save the shared state it is going to overwrite;
- `hooks/<resource>.post.sh`, after the command, whatever its outcome: put that state back.

Both run while the lock is held, so they never race with another agent.

## A hook must survive the death of its shell

A holder can be killed, and the machine can restart, between the two hooks. The shared state is then what the command left, and the shell that knew how to put it back is gone. `bin/factory lock` does not let the next command run on that: it marks the resource dirty, tells the operator, and exits 76. It does so until `bin/factory lock <resource> --recover` runs the post hook again, in a new shell. Write the hooks so that this works:

- **Keep what the pre hook saves in `$LOCK_STATE`.** It is a folder inside the lock, and it outlives the shell. A variable or a `mktemp` file does not: with those, `--recover` refuses, and a person has to put the state back by hand before `--clear`.
- **The post hook reads only `$LOCK_STATE`.** In a recovery it has `$ROOT`, `$RES`, `$LOCK_STATE` and the values of `factory.env`, and nothing that the pre hook set.
- **The post hook can run twice,** and after a pre hook that stopped halfway. It puts back what was saved, and is content when that is already in place.
- **It ends with a status that is not zero when it could not put the state back.** The resource is then marked dirty. Never call `exit` in a hook: it ends the wrapper.
- **Do not assign the wrapper's own names:** `ROOT`, `LOCKS`, `RES`, `LOCK`, `DIRTY`, `PRE`, `POST`, `LOCK_STATE`. They are read-only, and the assignment fails with a message.

## Example: an end-to-end run that rebuilds container images

The end-to-end command of a repository builds images with the same tags that the operator's own running environment uses. Without care, the next restart of that environment would start the code of an unmerged branch. The hooks save the tags and put them back.

`hooks/e2e.pre.sh`:

```bash
# Build the other services from clean checkouts of the base, unless the caller chose a worktree.
export BACKEND_DIR="${BACKEND_DIR:-$ROOT/wt/backend/_main}"

# Remember the engine, and where the shared tags point, in the folder that outlives this shell.
engine="${CONTAINER_ENGINE:-docker}"
echo "$engine" > "$LOCK_STATE/engine"
for image in localhost/app:latest localhost/backend:latest; do
  if id=$("$engine" image inspect "$image" --format '{{.Id}}' 2>/dev/null); then
    echo "$image $id" >> "$LOCK_STATE/tags"
  fi
done
```

`hooks/e2e.post.sh`:

```bash
# Everything this needs is in $LOCK_STATE: it also runs from `--recover`, in a new shell.
engine=$(cat "$LOCK_STATE/engine" 2>/dev/null || echo docker)
failed=0
if [ -f "$LOCK_STATE/tags" ]; then
  while read -r name id; do
    "$engine" tag "$id" "$name" 2>/dev/null || { echo "e2e hook: could not restore $name" >&2; failed=1; }
  done < "$LOCK_STATE/tags"
fi
[ "$failed" = 0 ]
```

An agent then runs `bin/factory lock e2e -- <the end-to-end command>`, or `BACKEND_DIR=<its worktree> bin/factory lock e2e -- walden task complete <feature> <id>` when the item changes the backend.

Keep cleaning out of the hooks unless the plan allows it: removing images, containers or volumes that another agent or the operator still uses is worse than a full disk.
