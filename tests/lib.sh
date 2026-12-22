#!/usr/bin/env bash
# lib.sh — what the tests share. A test starts with: . "$(dirname "$0")/lib.sh"
#
# The tests work on a scratch factory, made with `factory init` in a temporary folder. Its
# locks live inside that folder, never in the lock folder of the machine, and
# FACTORY_NOTIFY_SILENT=1 keeps notifications silent so a test never notifies the operator.
# A test waits for a file to appear, never for a fixed time: tests that depend on timing
# fail when the machine is busy.
#
#   SKILL=<folder>   the tree under test. The default is the repository of these tests.
#                    Set it to an older checkout to see a test fail there.
set -uo pipefail

# What the person who runs the tests has in the environment must not reach the scripts: with
# an endpoint set, the scripts that write telemetry would write a spool, and bin/factory close would
# send it there. A test that needs telemetry turns it on itself.
unset OTEL_EXPORTER_OTLP_ENDPOINT OTEL_EXPORTER_OTLP_HEADERS OTEL_EXPORTER_OTLP_COMPRESSION \
  OTEL_EXPORTER_OTLP_TIMEOUT OTEL_SERVICE_NAME OTEL_RESOURCE_ATTRIBUTES OTEL_SDK_DISABLED FACTORY_OTEL_CAPTURE

# A test does not depend on how full the disk of the machine is or on the clock age of
# fixture locks: bin/factory status says nothing of either unless a test sets another limit.
export FACTORY_LOW_DISK_GB=0
export FACTORY_LOCK_STALE_MIN=0
export FACTORY_NOTIFY_SILENT=1

# ensure_factory_bin and install.sh build the factory command with go. A test that gives them
# another HOME must not make go compile the standard library again.
if command -v go > /dev/null 2>&1; then GOCACHE=$(go env GOCACHE); export GOCACHE; fi

TESTS=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
SKILL=${SKILL:-$(cd "$TESTS/.." && pwd)}
TEST_NAME=$(basename "$0")
PASSED=0; FAILED=0
SCRATCH=""; F=""; LOCKS=""; WT=""; BG_PIDS=""; FACTORY_BIN_DIR=""; FACTORY_BIN=""; TREE=""

pass() { PASSED=$((PASSED + 1)); printf 'ok    %s\n' "$1"; }

# fail <name> [detail ...]: every detail is printed under the name, indented.
fail() {
  FAILED=$((FAILED + 1)); printf 'FAIL  %s\n' "$1"; shift
  local detail
  for detail in "$@"; do
    if [ -n "$detail" ]; then printf '%s\n' "$detail" | sed 's/^/        /'; fi
  done
}

expect_eq() {       # <name> <actual> <expected>
  if [ "$2" = "$3" ]; then pass "$1"; else fail "$1" "expected: $3" "actual:   $2"; fi
}
expect_exists() {   # <name> <path>
  if [ -e "$2" ]; then pass "$1"; else fail "$1" "missing: $2"; fi
}
expect_gone() {     # <name> <path>
  if [ ! -e "$2" ]; then pass "$1"; else fail "$1" "still there: $2"; fi
}
expect_grep() {     # <name> <extended regex> <file>
  if grep -q -E -- "$2" "$3" 2>/dev/null; then pass "$1"
  else fail "$1" "no line matches: $2" "in $3:" "$(tail -n 8 "$3" 2>/dev/null)"; fi
}
expect_no_grep() {  # <name> <extended regex> <file>
  if grep -q -E -- "$2" "$3" 2>/dev/null; then fail "$1" "a line matches: $2" "$(grep -n -E -- "$2" "$3" | head -n 5)"
  else pass "$1"; fi
}

# json_of <file> <expression>: a value of the JSON in a file, where `d` is the data. A text
# is printed as it is, anything else as JSON with its keys in order.
json_of() {
  python3 -c '
import json, sys
d = json.load(open(sys.argv[1], encoding="utf-8"))
value = eval(sys.argv[2])
print(value if isinstance(value, str) else json.dumps(value, sort_keys=True, ensure_ascii=False))' "$1" "$2" 2>&1
}

# finish: the last line of a test. Prints the count, and fails when a check failed.
finish() {
  printf '# %s: %d passed, %d failed\n' "$TEST_NAME" "$PASSED" "$FAILED"
  if [ "$FAILED" -eq 0 ]; then exit 0; fi
  exit 1
}

cleanup() {
  local pid
  for pid in $BG_PIDS; do kill -KILL "$pid" 2>/dev/null; done
  if [ -n "$SCRATCH" ]; then rm -rf "$SCRATCH"; fi
  if [ -n "$FACTORY_BIN_DIR" ]; then rm -rf "$FACTORY_BIN_DIR"; fi
}
trap cleanup EXIT

# ensure_factory_bin: builds or locates the factory binary once in $FACTORY_BIN, cached in
# $FACTORY_BIN_DIR outside $SCRATCH so per-criterion scratch resets keep the binary.
ensure_factory_bin() {
  if [ -n "$FACTORY_BIN" ] && [ -x "$FACTORY_BIN" ]; then return 0; fi
  if [ -d "$SKILL/cmd/factory" ]; then
    if [ -z "$FACTORY_BIN_DIR" ]; then
      FACTORY_BIN_DIR=$(mktemp -d "${TMPDIR:-/tmp}/factory-bin.XXXXXX") || exit 1
      FACTORY_BIN_DIR=$(cd "$FACTORY_BIN_DIR" && pwd -P)
    fi
    local host_os host_arch
    host_os=$(go env GOHOSTOS) || { fail "go env GOHOSTOS"; finish; }
    host_arch=$(go env GOHOSTARCH) || { fail "go env GOHOSTARCH"; finish; }
    if ! (cd "$SKILL" && GOFLAGS=-mod=readonly GOWORK=off CGO_ENABLED=0 GOOS="$host_os" GOARCH="$host_arch" \
      go build -trimpath -buildvcs=false -o "$FACTORY_BIN_DIR/factory" ./cmd/factory) > "$FACTORY_BIN_DIR/build.out" 2>&1; then
      fail "go build ./cmd/factory" "$(cat "$FACTORY_BIN_DIR/build.out")"
      finish
    fi
    FACTORY_BIN="$FACTORY_BIN_DIR/factory"
  elif [ -x "$SKILL/scripts/factory" ]; then
    FACTORY_BIN="$SKILL/scripts/factory"
  else
    fail "no factory binary or cmd/factory in $SKILL"
    finish
  fi
}

# scratch: a temporary folder, removed when the test ends. Its real path: on macOS /tmp
# and $TMPDIR are links, and the scripts compare paths as text.
scratch() {
  SCRATCH=$(mktemp -d "${TMPDIR:-/tmp}/factory-test.XXXXXX") || exit 1
  SCRATCH=$(cd "$SCRATCH" && pwd -P) || exit 1
  local key tool
  for key in "${!HC_@}" "${!HERDR_@}" "${!OTEL_@}"; do unset "$key"; done
  unset FACTORY_LAUNCH_ID PI_CODING_AGENT_DIR CLAUDE_CONFIG_DIR
  mkdir -p "$SCRATCH"/{guard,home,config,run,state,cache,data,locks} || exit 1
  for tool in hc herdr herdr-core herdr-app pi claude osascript notify-send; do
    printf '#!/bin/sh\nexit 97\n' > "$SCRATCH/guard/$tool" || exit 1
    chmod 700 "$SCRATCH/guard/$tool" || exit 1
  done
  export PATH="$SCRATCH/guard:$PATH" HOME="$SCRATCH/home" LOCK_DIR="$SCRATCH/locks"
  export XDG_CONFIG_HOME="$SCRATCH/config" XDG_RUNTIME_DIR="$SCRATCH/run" XDG_STATE_HOME="$SCRATCH/state"
  export XDG_CACHE_HOME="$SCRATCH/cache" XDG_DATA_HOME="$SCRATCH/data"
  export HC_SESSION="${SCRATCH##*/}" HC_SOCKET="$SCRATCH/fake-core/endpoint"
}

# Use the same non-executing Core as the scratch verification skill.
fake_core() {
  local fake="$TESTS/../.agents/skills/verify-factory/scripts/fake-hc.py"
  mkdir -p "$SCRATCH/fake-core" "$SCRATCH/fake-bin" || exit 1
  cp "$fake" "$SCRATCH/fake-bin/hc" || exit 1
  chmod 700 "$SCRATCH/fake-bin/hc" || exit 1
  export PATH="$SCRATCH/fake-bin:$PATH"
  [ "$(command -v hc)" = "$SCRATCH/fake-bin/hc" ] || exit 1
}

# copy: the parts of the tree under test that tests/lint.sh reads, in $TREE, which the test sets.
copy() {
  rm -rf "$TREE"; mkdir -p "$TREE/scripts"
  cp -R "$SKILL/SKILL.md" "$SKILL/assets" "$SKILL/references" "$SKILL/tests" "$TREE/"
  if [ -d "$SKILL/scripts" ]; then cp -R "$SKILL/scripts" "$TREE/"; fi
  cp -p "$FACTORY_BIN" "$TREE/scripts/factory"
  if [ -f "$SKILL/internal/telemetry/config.go" ]; then
    mkdir -p "$TREE/internal/telemetry"
    cp -p "$SKILL/internal/telemetry/config.go" "$TREE/internal/telemetry/config.go"
  fi
  # The page for the operator, the files that it links to, and the script that installs the
  # skill: a tree older than them has none. cp -p keeps the script executable.
  if [ -d "$SKILL/.agents/skills/verify-factory" ]; then
    mkdir -p "$TREE/.agents/skills"
    cp -R "$SKILL/.agents/skills/verify-factory" "$TREE/.agents/skills/"
  fi
  local f
  for f in README.md LICENSE CHANGELOG.md CONTRIBUTING.md SECURITY.md install.sh; do
    if [ -f "$SKILL/$f" ]; then cp -p "$SKILL/$f" "$TREE/"; fi
  done
}
# lint: tests/lint.sh on the copy, its output in $SCRATCH/lint.out.
lint() { SKILL="$TREE" bash "$TESTS/lint.sh" > "$SCRATCH/lint.out" 2>&1; }

# caught <name> <start of the line of the lint that must fail>
caught() {
  if lint; then fail "$1" "the lint passed"
  elif grep -q -E "^FAIL  $2" "$SCRATCH/lint.out"; then pass "$1"
  else fail "$1" "the lint failed, but not on: $2" "$(grep '^FAIL' "$SCRATCH/lint.out")"; fi
}

# new_factory: a factory in $F, made by the tree under test. Its locks are in $LOCKS.
new_factory() {
  if [ -z "$SCRATCH" ]; then scratch; fi
  ensure_factory_bin
  F="$SCRATCH/factory"; LOCKS="$SCRATCH/locks"
  if ! "$FACTORY_BIN" init "$F" --skill "$SKILL" --name "test round" --prefix t > "$SCRATCH/init.out" 2>&1; then
    fail "factory init makes a factory" "$(cat "$SCRATCH/init.out")"
    finish
  fi
  grep -v '^LOCK_DIR=' "$F/factory.env" > "$F/factory.env.new"
  printf 'LOCK_DIR="%s"\n' "$LOCKS" >> "$F/factory.env.new"
  mv "$F/factory.env.new" "$F/factory.env"
}

# tgit: git for the scratch repositories, whatever the settings of the person who runs the tests.
tgit() {
  git -c user.name=test -c user.email=test@example.invalid -c commit.gpgsign=false -c core.hooksPath=/dev/null "$@"
}

# new_repo <repo> <feature>: a repository with a remote, and the worktree of the factory
# for it, made by bin/factory worktree. The worktree is $WT, the operator's checkout
# $SCRATCH/checkout-<repo>.
new_repo() {
  local repo=$1 feature=$2
  local seed="$SCRATCH/seed-$repo" origin="$SCRATCH/origin-$repo.git" checkout="$SCRATCH/checkout-$repo"
  git init -q -b main "$seed" || return 1
  echo "$repo" > "$seed/README"
  tgit -C "$seed" add README || return 1
  tgit -C "$seed" commit -q -m "first commit" || return 1
  git clone -q --bare "$seed" "$origin" || return 1
  git clone -q "$origin" "$checkout" || return 1
  "$F/bin/factory" worktree add "$repo" "$checkout" "$feature" > /dev/null || return 1
  # shellcheck disable=SC2034  # for the test that called new_repo
  WT="$F/wt/$repo/$feature"
}

# stand_in_command <folder> <word>: the source of a small factory command in that folder,
# which says the word. `hold <file>` makes the file and runs until its input ends.
stand_in_command() {
  mkdir -p "$1/cmd/factory"
  printf 'module example.invalid/factory\n\ngo 1.21\n' > "$1/go.mod"
  cat > "$1/cmd/factory/main.go" <<EOF
package main

import (
	"fmt"
	"io"
	"os"
)

var word = "$2"

func main() {
	if len(os.Args) > 2 && os.Args[1] == "hold" {
		os.WriteFile(os.Args[2], nil, 0o644)
		io.Copy(io.Discard, os.Stdin)
		return
	}
	fmt.Println(word)
}
EOF
}

# other_go_settings <command ...>: the command, run by somebody whose Go settings, in the
# environment and in the file of `go env -w`, would change a build: a linker flag that changes
# the word of the stand-in command, another system to build for, and cgo.
other_go_settings() {
  printf '%s\n' 'GOFLAGS=-ldflags=-X=main.word=settings-file' GOOS=plan9 GOARCH=arm > "$SCRATCH/go-settings"
  GOENV="$SCRATCH/go-settings" GOFLAGS=-ldflags=-X=main.word=environment CGO_ENABLED=1 "$@"
}

# built_how <binary>: what its build information says of paths, cgo and the repository.
built_how() {
  go version -m "$1" | awk '$1 == "build" && ($2 == "-trimpath=true" || $2 ~ /^(CGO_ENABLED=|vcs)/) { print $2 }' |
    LC_ALL=C sort | tr '\n' ' '
}

# without_go: a folder for PATH, in $NOGO, with what the scripts run and no go.
without_go() {
  local tool path
  NOGO="$SCRATCH/no-go"
  mkdir -p "$NOGO"
  for tool in bash sh env git python3 awk sed grep find sort tr head tail cat cp mv rm ln mkdir rmdir \
    chmod cmp date mktemp tar gzip dirname basename readlink uname; do
    path=$(command -v "$tool") && ln -sf "$path" "$NOGO/$tool"
  done
}

# wait_for <file> [seconds]: until the file exists. It gives up after the limit, 10 seconds.
wait_for() {
  local limit=$(( ${2:-10} * 20 )) n=0
  while [ ! -e "$1" ]; do
    n=$((n + 1))
    if [ "$n" -gt "$limit" ]; then return 1; fi
    sleep 0.05
  done
}
