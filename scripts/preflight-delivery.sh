#!/usr/bin/env bash
# preflight-delivery.sh — refuse a head that must not be delivered as it is.
#
#   bin/preflight-delivery.sh <worktree> [<feature> ... | --all]
#
# A head is what a pull request will carry. This looks, read-only, for what the readers of
# a round did not see until the delivery:
#
#   - a local path in a tracked file: the home folder of whoever runs this, their user
#     name under /Users or /home, the path of this factory folder, its name followed by a
#     slash, and the scripts of its bin/ (bin/with-lock.sh and the others). A name of bin/
#     is the repository's own, and passes, when the repository tracks a file of that name,
#     or when it is the skill that factories are made from (it tracks
#     scripts/factory-init.sh) and tracks scripts/<name>. A specification that says how its
#     proofs were run on one machine puts that machine in the repository;
#   - Walden evidence that is stale: `walden release check <feature>` for each feature
#     named, or for the whole repository with --all. Walden binds the evidence to the
#     tree: any commit after it makes it stale, also one that changes only a document,
#     and so does the merge of another item. The evidence is therefore the last commit
#     of a head. For each stale feature this says what changed after its evidence;
#   - what the factory's own checks refuse: every checks/<name>.delivery.sh of the factory
#     folder is run with bash in the worktree, with ROOT in its environment and the
#     features or --all as its arguments. Status 0: nothing to say. Status 1: the head is
#     refused, and what the check printed says why. Any other status: the check could not
#     check, and neither could this. Nor could it when a check is not a file. It waits
#     for each check to end. checks/README.md of the factory has the rules.
#
# Without a feature and without --all only the paths are searched: a maintenance item has
# no evidence. The worktree must be clean: the head is what is delivered, and Walden
# counts an uncommitted file as a change.
#
# The orchestrator runs it on an item before "ready", with the item's feature. The
# assistant runs it with --all on the head it is about to push.
# Exit status: 0 nothing found, 1 the head is refused, 2 it could not check.
# It does not read commit messages: a path there is not taken out by a later commit.
set -uo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
WT=${1:-}
if [ -z "$WT" ] || [ "$WT" = -h ] || [ "$WT" = --help ]; then
  awk 'NR > 1 && /^#/ { sub(/^# ?/, ""); print; next } NR > 1 { exit }' "$0"
  exit 2
fi
shift
ALL=0; FEATURES=()
for arg in "$@"; do
  case "$arg" in
    --all) ALL=1 ;;
    -*) echo "preflight-delivery: unknown option $arg" >&2; exit 2 ;;
    *) FEATURES+=("$arg") ;;
  esac
done
if [ "$ALL" = 1 ] && [ ${#FEATURES[@]} -gt 0 ]; then
  echo "preflight-delivery: name the features, or give --all for the whole repository" >&2
  exit 2
fi

# Telemetry, when the factory has it and it is enabled: one span for this call, written when it
# ends, with the status it ends with (bin/telemetry-hook.sh). The trap also removes the output
# of the factory's own checks, as it did before.
_telemetry_on=0
TOP=""; findings=0; own_out=""; _telemetry_t0=""; _telemetry_id=""
if [ "$ALL" = 1 ]; then _telemetry_features=--all; else _telemetry_features=${FEATURES[*]+"${FEATURES[*]}"}; fi
preflight_exit() {
  local status=$? st=error outcome=unchecked sha=""
  if [ -n "$own_out" ]; then rm -f "$own_out"; fi
  if [ "$_telemetry_on" != 1 ]; then return 0; fi
  case "$status" in 0) st=ok; outcome=passed ;; 1) outcome=refused ;; esac
  local -a fields=("start=$_telemetry_t0" "id=$_telemetry_id" "status=$st" "i:exit_code=$status"
    "s:delivery.outcome=$outcome" "i:delivery.findings=$findings")
  if [ -n "$_telemetry_features" ]; then fields+=("s:delivery.features=$_telemetry_features"); fi
  if [ -n "$TOP" ]; then
    sha=$(git -C "$TOP" rev-parse HEAD 2> /dev/null || true)
    fields+=("item-of=$TOP" "s:worktree=$TOP")
    if [ -n "$sha" ]; then fields+=("s:commit_sha=$sha"); fi
  fi
  telemetry_emit span delivery.preflight "${fields[@]}"
}
if [ -f "$ROOT/bin/telemetry-hook.sh" ]; then
  # shellcheck disable=SC1091
  . "$ROOT/bin/telemetry-hook.sh"
  telemetry_on
  telemetry_now _telemetry_t0 _telemetry_id
fi
trap preflight_exit EXIT

cd "$WT" 2>/dev/null || { echo "preflight-delivery: no directory $WT" >&2; exit 2; }
TOP=$(git rev-parse --show-toplevel 2>/dev/null) || { echo "preflight-delivery: $WT is not in a git worktree" >&2; exit 2; }
cd "$TOP" || exit 2
HEAD_SHA=$(git rev-parse --short HEAD 2>/dev/null) || { echo "preflight-delivery: $TOP has no commit" >&2; exit 2; }

findings=0
refuse() { findings=$((findings + 1)); printf 'REFUSED %s\n' "$1"; }
# In the C locale a byte that is not UTF-8 does not stop sed or cut: the lines after it are still shown.
detail() { LC_ALL=C sed -e 's/^/  /' | LC_ALL=C cut -c1-220; }

# --- The head is what is delivered -----------------------------------------------------

dirty=$(git status --porcelain 2>/dev/null)
if [ -n "$dirty" ]; then
  refuse "uncommitted: $(printf '%s\n' "$dirty" | wc -l | tr -d ' ') path(s) differ from the head. Commit them or remove them: Walden counts each as a change"
  printf '%s\n' "$dirty" | head -n 8 | detail
fi

# --- Local paths in tracked files ----------------------------------------------------------

# ere <text>: the text as an extended regular expression that matches only itself.
ere() { printf '%s' "$1" | sed 's/[][(){}.*+?^$|\\]/\\&/g'; }
NAME='A-Za-z0-9_.-'   # what a file name is made of: a match must not start or end inside one

fixed=()
for path in "${HOME:-}" "$ROOT" "$(cd "$ROOT" && pwd -P)"; do
  if [ -n "$path" ] && [ "$path" != / ]; then fixed+=(-e "$path"); fi
done
patterns=(-e "(^|[^$NAME])$(ere "$(basename "$ROOT")")/")
user=${USER:-$(id -un 2>/dev/null || true)}
if [ -n "$user" ]; then patterns+=(-e "/(Users|home)/$(ere "$user")([^$NAME]|\$)"); fi
# The skill that factories are made from tracks scripts/factory-init.sh, which copies scripts/
# into the bin/ of a factory. Its documents call each of them bin/<name>, as a factory does.
is_skill=0
if git ls-files --error-unmatch scripts/factory-init.sh > /dev/null 2>&1; then is_skill=1; fi
scripts=""
for file in "$ROOT"/bin/*; do
  if [ ! -f "$file" ]; then continue; fi
  base=$(basename "$file")
  # A repository can have a bin/ of its own: a name it tracks is its own, not the factory's.
  if git ls-files --error-unmatch "bin/$base" > /dev/null 2>&1; then continue; fi
  if [ "$is_skill" = 1 ] && git ls-files --error-unmatch "scripts/$base" > /dev/null 2>&1; then continue; fi
  # bin/factory is built from cmd/factory: the skill has no script of that name.
  if [ "$is_skill" = 1 ] && [ "$base" = factory ] && [ -n "$(git ls-files -- cmd/factory)" ]; then continue; fi
  scripts="${scripts:+$scripts|}$(ere "$base")"
done
if [ -n "$scripts" ]; then patterns+=(-e "(^|[^$NAME])bin/($scripts)([^$NAME]|\$)"); fi

tracked=$(git ls-files | wc -l | tr -d ' ')
hits=$( { git grep -n -I -F "${fixed[@]}" -- . 2>/dev/null; git grep -n -I -E "${patterns[@]}" -- . 2>/dev/null; } | sort -u)
if [ -n "$hits" ]; then
  refuse "local paths: $(printf '%s\n' "$hits" | wc -l | tr -d ' ') line(s) of tracked files name this machine or this factory. Write what a reader on another machine can run: the repository's own command, a variable, a relative path"
  printf '%s\n' "$hits" | head -n 20 | detail
  if [ "$(printf '%s\n' "$hits" | wc -l)" -gt 20 ]; then echo "  …"; fi
fi

# --- Walden evidence -------------------------------------------------------------------------

# after_evidence <feature>: what was committed after the evidence of the feature.
after_evidence() {
  local file=".walden/evidence/$1.json" last count changed
  last=$(git log -1 --format=%h -- "$file" 2>/dev/null)
  if [ -z "$last" ]; then return 0; fi
  count=$(git rev-list --count "$last..HEAD" 2>/dev/null || echo 0)
  changed=$(git diff --name-only "$last" HEAD -- . ':(exclude).walden/evidence' 2>/dev/null)
  if [ -z "$changed" ]; then return 0; fi
  printf '  %s: its evidence is of %s; %s commit(s) after it changed %s file(s): %s\n' "$1" "$last" "$count" \
    "$(printf '%s\n' "$changed" | wc -l | tr -d ' ')" "$(printf '%s\n' "$changed" | head -n 5 | tr '\n' ' ')" | cut -c1-260
}

checked="the evidence was not checked: no feature named"
has_features=$(find .walden/specs -mindepth 1 -maxdepth 1 -type d 2>/dev/null | head -n 1)
if [ "$ALL" = 1 ] && [ -z "$has_features" ]; then
  checked="no Walden feature in this repository"
elif [ "$ALL" = 1 ] || [ ${#FEATURES[@]} -gt 0 ]; then
  if ! command -v walden > /dev/null 2>&1; then
    echo "preflight-delivery: no walden in PATH: the evidence cannot be checked" >&2
    exit 2
  fi
  if [ "$ALL" = 1 ]; then FEATURES=(""); fi
  good=""
  for feature in "${FEATURES[@]}"; do
    # shellcheck disable=SC2086  # no feature is no argument: the whole repository
    if out=$(walden release check $feature 2>&1); then
      good="$good ${feature:-the repository}"
      continue
    fi
    refuse "evidence: walden release check ${feature:-of the repository}: $(printf '%s\n' "$out" | sed -n 's/^Summary: //p' | head -n 1)"
    stale=$(printf '%s\n' "$out" | sed -n 's/^- \([^:]*\): .*=FAIL.*/\1/p')
    printf '%s\n' "$out" | grep -E '^- [^:]+: .*=FAIL|^- worktree: [0-9]' | detail
    # An answer without its list, such as an unknown feature: show how it starts.
    if ! printf '%s\n' "$out" | grep -q -E '^- '; then printf '%s\n' "$out" | head -n 6 | detail; fi
    for name in $stale; do after_evidence "$name"; done
    echo "  Evidence is the last commit of a head: commit everything else, then \`walden verify <feature>\` through the lock, and commit what it writes."
  done
  checked="walden release check: RELEASABLE for${good:- nothing}"
fi

# --- The checks of this factory ------------------------------------------------------------
# What only this product needs is not in this script: it is a check of the factory's own.

own=""; unchecked=""; own_out=""
# The checks run in the order of the C locale: the same on every machine.
while IFS= read -r check; do
  # No check at all: the shell gives the pattern back.
  if [ ! -e "$check" ] && [ ! -L "$check" ]; then continue; fi
  name=$(basename "$check" .delivery.sh)
  # A check that is not there to run is not a check that passed.
  if [ ! -f "$check" ]; then
    unchecked="$unchecked $name"
    echo "preflight-delivery: checks/$(basename "$check") of this factory is not a file, so it did not check: it is a folder, or a link that leads nowhere" >&2
    continue
  fi
  if [ -z "$own_out" ]; then
    own_out=$(mktemp "${TMPDIR:-/tmp}/preflight-delivery.XXXXXX") || { echo "preflight-delivery: no temporary file for the checks of the factory" >&2; exit 2; }
  fi
  # Its output goes to a file: a process that the check left behind does not hold this script.
  # It has nothing to read. The characters that move the cursor, ring or colour are taken out.
  ROOT="$ROOT" bash "$check" "$@" > "$own_out" 2>&1 < /dev/null; status=$?
  out=$(LC_ALL=C tr -d '\000-\010\013-\037\177' < "$own_out" | head -c 20000)
  case "$status" in
    0) own="$own $name" ;;
    1)
      reason=$(printf '%s\n' "$out" | LC_ALL=C sed -n '1p' | LC_ALL=C cut -c1-300)
      refuse "$name: ${reason:-this check of the factory refused the head, and printed no reason}"
      printf '%s\n' "$out" | LC_ALL=C sed -n '2,12p' | detail
      more=$(printf '%s\n' "$out" | LC_ALL=C sed -n '13,$p' | grep -c . || true)
      if [ "$more" != 0 ]; then echo "  and $more more line(s), which are not shown"; fi
      ;;
    *)
      unchecked="$unchecked $name"
      echo "preflight-delivery: the check $name of this factory could not check: it ended with status $status" >&2
      printf '%s\n' "$out" | head -n 4 | detail >&2
      ;;
  esac
done < <(LC_ALL=C; printf '%s\n' "$ROOT"/checks/*.delivery.sh)

if [ "$findings" -gt 0 ]; then
  echo "preflight-delivery: $TOP @ $HEAD_SHA: REFUSED, $findings finding(s)"
  exit 1
fi
if [ -n "$unchecked" ]; then
  echo "preflight-delivery: $TOP @ $HEAD_SHA: not checked. Fix in checks/ of the factory:$unchecked"
  exit 2
fi
echo "preflight-delivery: $TOP @ $HEAD_SHA: no local path in $tracked tracked files; $checked${own:+; checks of this factory:$own}"
