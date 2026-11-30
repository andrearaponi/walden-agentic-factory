#!/usr/bin/env bash
# worktree.sh — the factory's git worktrees: one per item and repository, one writer each.
#
#   bin/worktree.sh main <repo> <checkout> [--base REF]
#       wt/<repo>/_main: a clean, detached checkout of the base branch, for builds that
#       need a repository the item does not change. Run it again to move it to the new base.
#   bin/worktree.sh add <repo> <checkout> <feature> [--base REF] [--branch NAME]
#       wt/<repo>/<feature> on a new branch <BRANCH_PREFIX>/<feature>.
#   bin/worktree.sh integration <repo> <checkout> [--base REF] [--branch NAME]
#       wt/<repo>/_integration on a local branch that is never pushed.
#   bin/worktree.sh list
#
# <repo> is a short name of your choice; <checkout> is the operator's own checkout, which
# is fetched and never changed. REF defaults to the remote's default branch.
# A branch name that already exists, locally or on the remote, is refused: merged pull
# requests leave their branches behind, and a new branch with an old name pushes onto them.
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
# shellcheck disable=SC1091
if [ -f "$ROOT/factory.env" ]; then . "$ROOT/factory.env"; fi
REMOTE=${REMOTE:-origin}
PREFIX=${BRANCH_PREFIX:-}
ROUND=${ROUND:-round}

die() { echo "worktree: $*" >&2; exit 1; }
usage() { sed -n '2,16p' "$0" | sed 's/^# \{0,1\}//'; }
# The C locale keeps [a-z] to plain letters: anything else becomes a hyphen.
slug() { printf '%s' "$1" | tr '[:upper:]' '[:lower:]' | LC_ALL=C sed -E 's/[^a-z0-9._-]+/-/g; s/^-+//; s/-+$//'; }

cmd=${1:-}
if [ $# -gt 0 ]; then shift; fi
BASE=""; BRANCH=""; a1=""; a2=""; a3=""; n=0
while [ $# -gt 0 ]; do
  case "$1" in
    --base) BASE=${2:?--base needs a ref}; shift 2 ;;
    --branch) BRANCH=${2:?--branch needs a name}; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    -*) die "unknown option $1" ;;
    *)
      n=$((n + 1))
      case $n in 1) a1=$1 ;; 2) a2=$1 ;; 3) a3=$1 ;; *) die "too many arguments" ;; esac
      shift ;;
  esac
done
repo=$a1; checkout=$a2; feature=$a3

need_repo() {
  if [ -z "$repo" ] || [ -z "$checkout" ]; then usage >&2; exit 2; fi
  git -C "$checkout" rev-parse --git-dir >/dev/null 2>&1 || die "$checkout is not a git checkout"
  git -C "$checkout" fetch -q "$REMOTE" || die "could not fetch $REMOTE in $checkout"
}
base_ref() {
  if [ -n "$BASE" ]; then echo "$BASE"; return; fi
  git -C "$checkout" symbolic-ref --quiet --short "refs/remotes/$REMOTE/HEAD" 2>/dev/null || echo "$REMOTE/main"
}
branch_free() {
  if git -C "$checkout" show-ref --verify --quiet "refs/heads/$1"; then
    die "branch $1 already exists in $checkout: choose another name with --branch"
  fi
  if git -C "$checkout" ls-remote --exit-code "$REMOTE" "refs/heads/$1" >/dev/null 2>&1; then
    die "branch $1 already exists on $REMOTE: choose another name with --branch"
  fi
}
new_branch_worktree() { # destination branch base
  if [ -e "$1" ]; then die "$1 already exists"; fi
  branch_free "$2"
  mkdir -p "$(dirname "$1")"
  # --no-track: a bare `git push` must never aim at the base branch.
  git -C "$checkout" worktree add -q --no-track -b "$2" "$1" "$3"
}

case "$cmd" in
  main)
    need_repo
    base=$(base_ref); dst="$ROOT/wt/$repo/_main"
    if [ -d "$dst" ]; then
      git -C "$dst" checkout -q --detach "$base"
    else
      mkdir -p "$ROOT/wt/$repo"
      git -C "$checkout" worktree add -q --detach "$dst" "$base"
    fi
    echo "worktree: $dst at $(git -C "$dst" rev-parse --short HEAD) ($base, detached; nobody works here)"
    ;;
  add)
    need_repo
    if [ -z "$feature" ]; then usage >&2; exit 2; fi
    base=$(base_ref); dst="$ROOT/wt/$repo/$feature"
    branch=${BRANCH:-${PREFIX:+$PREFIX/}$feature}
    new_branch_worktree "$dst" "$branch" "$base"
    echo "worktree: $dst on $branch from $base ($(git -C "$dst" rev-parse --short HEAD))"
    ;;
  integration)
    need_repo
    base=$(base_ref); dst="$ROOT/wt/$repo/_integration"
    branch=${BRANCH:-${PREFIX:+$PREFIX/}integration-$(slug "$ROUND")}
    new_branch_worktree "$dst" "$branch" "$base"
    echo "worktree: $dst on $branch from $base ($(git -C "$dst" rev-parse --short HEAD)); local only, never push it"
    ;;
  list)
    for d in "$ROOT"/wt/*/*/; do
      [ -d "$d" ] || continue
      d=${d%/}
      git -C "$d" rev-parse --git-dir >/dev/null 2>&1 || continue
      branch=$(git -C "$d" branch --show-current 2>/dev/null || true)
      dirty=$(git -C "$d" status --porcelain --untracked-files=no | wc -l | tr -d ' ')
      printf '%-44s %-44s %s  %s uncommitted\n' "${d#"$ROOT"/}" "${branch:-(detached)}" "$(git -C "$d" rev-parse --short HEAD)" "$dirty"
    done
    ;;
  ""|-h|--help) usage ;;
  *) usage >&2; exit 2 ;;
esac
