#!/usr/bin/env bash
# validate-ci-walden.sh — validate a worktree's specs with the Walden version its CI uses.
#
#   bin/validate-ci-walden.sh <worktree> [<version>]
#
# The Walden on your machine and the one a repository's CI installs are often different
# versions, and a spec that validates locally can fail the pull request. This runs the
# same loop the CI runs, `walden validate <feature> --all --json` for every directory of
# .walden/specs/, with the CI's version, and reports every failure instead of the first.
#
# The version and the module come from the repository's workflows: the first
# `go install <module>/cmd/walden@<version>` found in .github/workflows. The binary is
# installed once in tools/walden-<version>/ of the factory, away from your own Walden.
# Without a pinned version (or with `@latest` and no network) it uses the `walden` in PATH
# and says so. Read-only: it only validates.
set -uo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
WT=${1:-}; VER=${2:-}
if [ -z "$WT" ] || [ "$WT" = -h ] || [ "$WT" = --help ]; then
  sed -n '2,15p' "$0" | sed 's/^# \{0,1\}//'
  exit 2
fi
cd "$WT" 2>/dev/null || { echo "validate-ci-walden: no directory $WT" >&2; exit 2; }
if [ ! -d .walden/specs ]; then echo "validate-ci-walden: no .walden/specs in $WT: nothing to validate"; exit 0; fi

pin=$(grep -rhoE '[A-Za-z0-9._/-]+/cmd/walden@[A-Za-z0-9._-]+' .github/workflows 2>/dev/null | head -1)
module=${pin%@*}
if [ -z "$VER" ]; then VER=${pin##*@}; fi

W=""
if [ -n "$VER" ] && [ -n "$module" ]; then
  W="$ROOT/tools/walden-$VER/walden"
  if [ ! -x "$W" ]; then
    mkdir -p "$ROOT/tools"
    if command -v go >/dev/null 2>&1; then
      echo "validate-ci-walden: installing $module@$VER in tools/walden-$VER" >&2
      GOBIN="$ROOT/tools/walden-$VER" GOFLAGS=-mod=mod go install "$module@$VER" >/dev/null 2>"$ROOT/tools/walden-$VER.log" \
        || { echo "validate-ci-walden: go install failed, see tools/walden-$VER.log" >&2; W=""; }
    else
      echo "validate-ci-walden: go is not installed, cannot install the CI's version" >&2
      W=""
    fi
  fi
fi
if [ -z "$W" ]; then
  W=$(command -v walden || true)
  if [ -z "$W" ]; then echo "validate-ci-walden: no walden binary available" >&2; exit 2; fi
  echo "validate-ci-walden: NOT the CI's version: using $W ($("$W" version 2>/dev/null | head -1))" >&2
fi

ok=0; bad=0; failed=""
for dir in .walden/specs/*/; do
  [ -d "$dir" ] || continue
  feature=$(basename "$dir")
  if out=$(CI=true "$W" validate "$feature" --all --json 2>&1); then
    ok=$((ok + 1))
  else
    bad=$((bad + 1)); failed="$failed $feature"
    printf '%s\n' "--- $feature:" "$(printf '%s' "$out" | head -12)"
  fi
done
echo "validate-ci-walden: $WT @ $(git rev-parse --short HEAD 2>/dev/null || echo '?') with $("$W" version 2>/dev/null | head -1): $ok valid, $bad invalid${failed:+ ($failed )}"
[ "$bad" -eq 0 ]
