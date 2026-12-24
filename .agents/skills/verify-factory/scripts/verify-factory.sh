#!/usr/bin/env bash
# verify-factory.sh: build, identify, isolate, drive, and clean up a scratch
# walden-agentic-factory round from a repository worktree.
#
# Portable to Bash 3.2 (macOS) and Bash 5 (Linux). Uses only POSIX tools, go,
# git, and python3 standard library.
set -uo pipefail

SCRIPT_PATH="$(cd "$(dirname "$0")" && pwd -P)/$(basename "$0")"
SCRATCH_SENTINEL=".verify-factory-scratch"

die() {
	printf 'verify-factory: %s\n' "$*" >&2
	exit 1
}

require_opt_arg() {
	local sub=$1 opt=$2 count=$3
	[ "$count" -ge 2 ] || die "$sub: $opt requires a value"
}

usage() {
	cat <<'EOF'
Usage:
  verify-factory.sh launch   --worktree <dir> --scratch <dir> [--prefix <prefix>] [--round <name>] [--with-repo]
  verify-factory.sh doctor   --scratch <dir> [--allow-loopback-otel]
  verify-factory.sh exec     --scratch <dir> [--as <agent-or-role>] [--allow-loopback-otel] -- <command...>
  verify-factory.sh cleanup  --scratch <dir> [--evidence <dir>]
  verify-factory.sh session  --worktree <dir> --evidence <dir> [--scratch <dir>] [--prefix <prefix>] [--round <name>] [--feature <round-lifecycle|item-workflow>] [--drive <script>] [--with-repo] [--allow-loopback-otel]
EOF
}

resolve_existing_dir() {
	local dir=$1
	[ -d "$dir" ] || die "directory does not exist: $dir"
	(cd "$dir" && pwd -P)
}

resolve_path_for_guard() {
	python3 -B - "$1" <<'PY'
import os, sys
print(os.path.realpath(os.path.abspath(sys.argv[1])))
PY
}

assert_not_inside() {
	local child=$1 parent=$2 label=$3
	local rc rp
	rc=$(resolve_path_for_guard "$child")
	rp=$(resolve_path_for_guard "$parent")
	if [ "$rc" = "$rp" ]; then
		die "$label ($rc) must not equal scratch directory ($rp)"
	fi
	case "$rc" in
		"$rp"/*)
			die "$label ($rc) must not be inside scratch directory ($rp)"
			;;
	esac
}

assert_safe_scratch_root() {
	local target=$1
	local rt
	rt=$(resolve_path_for_guard "$target")
	if [ "$rt" = "/" ]; then
		die "refusing to use / as scratch directory"
	fi
	if [ -n "${HOME:-}" ]; then
		local rh
		rh=$(resolve_path_for_guard "$HOME")
		if [ "$rt" = "$rh" ] || [ "$rt" = "$HOME" ]; then
			die "refusing to use HOME ($rt) as scratch directory"
		fi
	fi
}

validate_scratch_for_launch() {
	local scratch=$1 worktree=$2
	assert_safe_scratch_root "$scratch"

	local rs rw
	rs=$(resolve_path_for_guard "$scratch")
	rw=$(resolve_path_for_guard "$worktree")
	if [ "$rs" = "$rw" ]; then
		die "scratch directory ($rs) must not equal worktree ($rw)"
	fi
	case "$rs" in
		"$rw"/*)
			die "scratch directory ($rs) must not be inside worktree ($rw)"
			;;
	esac
	case "$rw" in
		"$rs"/*)
			die "scratch directory ($rs) must not contain worktree ($rw)"
			;;
	esac

	if [ -e "$scratch" ]; then
		[ -d "$scratch" ] || die "scratch path exists and is not a directory: $scratch"
		if [ ! -f "$scratch/$SCRATCH_SENTINEL" ]; then
			local entries
			entries=$(ls -A "$scratch" 2>/dev/null || true)
			if [ -n "$entries" ]; then
				die "refusing to use existing non-empty directory as scratch (missing $SCRATCH_SENTINEL): $scratch"
			fi
		elif [ -f "$scratch/build.meta" ] || [ -d "$scratch/product" ] || [ -d "$scratch/round" ]; then
			die "scratch directory is already initialized ($scratch): run cleanup first"
		fi
	fi
}

is_loopback_endpoint() {
	local ep=$1
	[ -n "$ep" ] || return 0
	python3 -B - "$ep" <<'PY'
import sys
from urllib.parse import urlsplit
host = urlsplit(sys.argv[1]).hostname
sys.exit(0 if host in ("127.0.0.1", "localhost", "::1") else 1)
PY
}

validate_loopback_endpoint() {
	local ep=$1
	if ! is_loopback_endpoint "$ep"; then
		die "OTEL_EXPORTER_OTLP_ENDPOINT must use a loopback host (127.0.0.1, localhost, or ::1), got: $ep"
	fi
}

# read_factory_env_setting mirrors internal/round/round.go Folder.Setting:
# last matching KEY= assignment with shell-style quote trimming and no $VAR expansion.
read_factory_env_setting() {
	python3 -B - "$1" "$2" <<'PY'
import os, sys

path, key = sys.argv[1], sys.argv[2]
if not os.path.isfile(path):
    sys.exit(0)

prefix = key + "="
value = ""
with open(path, "r", encoding="utf-8", errors="replace") as f:
    for line in f:
        line = line.rstrip("\n")
        stripped = line.lstrip(" \t")
        if not stripped.startswith(prefix):
            continue
        rest = stripped[len(prefix):]
        if rest and rest[0] in ('"', "'"):
            q = rest[0]
            end = rest.find(q, 1)
            value = rest[1:end] if end >= 0 else ""
        else:
            cut = len(rest)
            for ch in (" ", "\t", "\r", "#"):
                idx = rest.find(ch)
                if 0 <= idx < cut:
                    cut = idx
            value = rest[:cut]

sys.stdout.write(value)
PY
}

compute_file_sha256() {
	python3 -B - "$1" <<'PY'
import hashlib, sys
h = hashlib.sha256()
with open(sys.argv[1], "rb") as f:
    for chunk in iter(lambda: f.read(65536), b""):
        h.update(chunk)
print(h.hexdigest())
PY
}

compute_source_sha256() {
	python3 -B - "$1" <<'PY'
import hashlib, os, sys

root = os.path.realpath(sys.argv[1])
paths = []
for fixed in ("go.mod", "go.sum", "skill.go", "SKILL.md"):
    full = os.path.join(root, fixed)
    if os.path.isfile(full):
        paths.append(fixed)

for top_dir in ("cmd", "internal", "assets"):
    base = os.path.join(root, top_dir)
    if not os.path.isdir(base):
        continue
    for cur, dirs, files in os.walk(base):
        dirs.sort()
        for name in sorted(files):
            full = os.path.join(cur, name)
            if os.path.isfile(full):
                rel = os.path.relpath(full, root).replace(os.sep, "/")
                paths.append(rel)

h = hashlib.sha256()
for rel in sorted(set(paths)):
    full = os.path.join(root, *rel.split("/"))
    h.update(rel.encode("utf-8"))
    h.update(b"\0")
    with open(full, "rb") as f:
        for chunk in iter(lambda: f.read(65536), b""):
            h.update(chunk)
    h.update(b"\0")
print(h.hexdigest())
PY
}

read_skill_version() {
	sed -n 's/^  version: *"\([0-9][0-9.]*\(-rc\.[0-9][0-9]*\)\{0,1\}\)" *$/\1/p' "$1/SKILL.md" | head -n 1
}

read_meta() {
	local scratch=$1
	local meta="$scratch/build.meta"
	[ -f "$meta" ] || die "missing build metadata: $meta (run launch first)"
	WORKTREE=""; SCRATCH=""; PRODUCT=""; ROUND=""; PREFIX=""; ROUND_NAME=""
	LOCK_DIR=""; FAKE_BIN=""; FAKE_CORE_DIR=""; BINARY=""; ROUND_BINARY=""
	GIT_HEAD=""; GIT_DIRTY=""; SOURCE_SHA256=""; BINARY_SHA256=""
	RUNTIME_SHA256=""
	SKILL_VERSION=""; FACTORY_VERSION=""; BUILD_TIME_UTC=""; GO_VERSION=""
	# shellcheck disable=SC1090
	. "$meta"
}

# Bind each tool to its scratch copy. PATH alone is not a safety check:
# an absent copy would select an installed client later on the path.
runtime_digest() {
	python3 -B - "$1" <<'PY'
import hashlib, os, sys
from pathlib import Path
root = Path(sys.argv[1])
digest = hashlib.sha256()
for name in ('hc', 'herdr', 'herdr-core', 'herdr-app', 'pi', 'claude', 'osascript', 'notify-send'):
    path = root / name
    if root.is_symlink() or path.is_symlink() or not path.is_file() or not os.access(path, os.X_OK):
        sys.exit('missing or unsafe fake ' + name)
    digest.update(name.encode() + b'\0' + hashlib.sha256(path.read_bytes()).digest())
print(digest.hexdigest())
PY
}

check_runtime() {
	local root=$1 current
	[ -f "$root/$SCRATCH_SENTINEL" ] && [ "$FAKE_BIN" = "$root/fake-bin" ] &&
		[ "$ROUND" = "$root/round" ] && [ "$LOCK_DIR" = "$root/locks" ] || return 1
	current=$(runtime_digest "$FAKE_BIN") || return 1
	[ "$current" = "$RUNTIME_SHA256" ] || return 1
	[ "$(PATH="$FAKE_BIN:$PATH" command -v hc)" = "$FAKE_BIN/hc" ]
}

# Preserve only the explicit loopback export options requested by a test.
runtime_environment() {
	local root=$1 loopback=$2 key
	for key in "${!HC_@}" "${!HERDR_@}" "${!OTEL_@}"; do
		case "$loopback:$key" in
			1:OTEL_EXPORTER_OTLP_ENDPOINT|1:OTEL_EXPORTER_OTLP_COMPRESSION|1:OTEL_EXPORTER_OTLP_TIMEOUT) continue ;;
		esac
		unset "$key"
	done
	unset FACTORY_LAUNCH_ID PI_CODING_AGENT_DIR
	if [ "$loopback" -ne 1 ]; then
		unset FACTORY_OTEL_CAPTURE
		export OTEL_EXPORTER_OTLP_ENDPOINT="" OTEL_SDK_DISABLED=true
	fi
	export PATH="$root/fake-bin:$root/guard:$PATH"
	# The telemetry recipe opts into a different synthetic home inside scratch.
	if [ "${HOME:-}" = "$root/fake-home" ]; then
		export CLAUDE_CONFIG_DIR="$root/fake-home/.claude"
	else
		export HOME="$root/home" CLAUDE_CONFIG_DIR="$root/claude"
	fi
	export XDG_RUNTIME_DIR="$root/run" XDG_CONFIG_HOME="$root/config" XDG_STATE_HOME="$root/state"
	export XDG_CACHE_HOME="$root/cache" XDG_DATA_HOME="$root/data" LOCK_DIR="$root/locks"
	export HC_SESSION="vf-${root##*/}" HC_SOCKET="$root/fake-core/endpoint"
	export FACTORY_NOTIFY_SILENT=1 FACTORY_LOW_DISK_GB=0 FACTORY_LOCK_STALE_MIN=0
	export NO_PROXY="127.0.0.1,localhost" no_proxy="127.0.0.1,localhost"
}

install_runtime() {
	local root=$1 tool
	mkdir -p "$root"/{fake-core,guard,home,claude,run,config,state,cache,data} || return 1
	chmod 700 "$root"/{fake-core,guard,home,claude,run,config,state,cache,data} || return 1
	for tool in hc herdr herdr-core herdr-app pi claude osascript notify-send; do
		printf '#!/bin/sh\nexit 97\n' >"$root/guard/$tool" || return 1
		chmod 700 "$root/guard/$tool" || return 1
		cp "$root/guard/$tool" "$root/fake-bin/$tool" || return 1
	done
	cp "${SCRIPT_PATH%/*}/fake-hc.py" "$root/fake-bin/hc" || return 1
	chmod 700 "$root/fake-bin/hc" || return 1
}

seed_demo_repo() {
	local scratch=$1
	local seed="$scratch/seed-demo"
	local origin="$scratch/origin-demo.git"
	local checkout="$scratch/checkout-demo"
	git init -q -b main "$seed" || die "git init demo repo failed"
	printf 'demo repo\n' > "$seed/README.md"
	git -C "$seed" -c user.name=verify -c user.email=verify@example.invalid -c commit.gpgsign=false -c core.hooksPath=/dev/null add README.md || die "git add demo repo failed"
	git -C "$seed" -c user.name=verify -c user.email=verify@example.invalid -c commit.gpgsign=false -c core.hooksPath=/dev/null commit -q -m "initial commit" || die "git commit demo repo failed"
	git clone -q --bare "$seed" "$origin" || die "git clone bare demo repo failed"
	git clone -q "$origin" "$checkout" || die "git clone checkout demo repo failed"
	rm -rf "$seed"
}

cmd_launch() {
	local worktree="" scratch="" prefix="" round_name="" with_repo=0
	while [ "$#" -gt 0 ]; do
		case "$1" in
			--worktree) require_opt_arg launch "$1" "$#"; worktree=$2; shift 2 ;;
			--scratch) require_opt_arg launch "$1" "$#"; scratch=$2; shift 2 ;;
			--prefix) require_opt_arg launch "$1" "$#"; prefix=$2; shift 2 ;;
			--round) require_opt_arg launch "$1" "$#"; round_name=$2; shift 2 ;;
			--with-repo) with_repo=1; shift ;;
			-h|--help) usage; exit 0 ;;
			*) die "launch: unknown option: $1" ;;
		esac
	done

	[ -n "$worktree" ] || die "launch: --worktree is required"
	[ -n "$scratch" ] || die "launch: --scratch is required"
	worktree=$(resolve_existing_dir "$worktree")
	[ -d "$worktree/cmd/factory" ] || die "launch: $worktree has no cmd/factory"
	[ -f "$worktree/SKILL.md" ] || die "launch: $worktree has no SKILL.md"

	validate_scratch_for_launch "$scratch" "$worktree"

	if [ -z "$prefix" ]; then
		local suffix
		suffix=$(printf '%s' "$$" | awk '{ s = $0; n = length(s); print (n > 6 ? substr(s, n - 5) : s) }')
		prefix="vf${suffix}"
	fi
	if [ -z "$round_name" ]; then
		round_name="verify-${prefix}"
	fi

	mkdir -p "$scratch" || die "launch: cannot create scratch dir: $scratch"
	scratch=$(resolve_existing_dir "$scratch")
	printf 'verify-factory-scratch\n' > "$scratch/$SCRATCH_SENTINEL" || die "launch: cannot write scratch sentinel"
	mkdir -p "$scratch/bin" "$scratch/fake-bin" "$scratch/fake-core" "$scratch/locks"

	local binary="$scratch/bin/factory"
	(cd "$worktree" && go build -o "$binary" ./cmd/factory) || die "launch: go build ./cmd/factory failed in $worktree"
	[ -x "$binary" ] || die "launch: built binary is not executable: $binary"

	install_runtime "$scratch" || die "launch: cannot isolate the test runtime"
	local runtime_sha
	runtime_sha=$(runtime_digest "$scratch/fake-bin") || die "launch: invalid test runtime"

	local product="$scratch/product"
	local round="$scratch/round"

	(
		runtime_environment "$scratch" 0
		"$binary" init --new-product "$product" --skill "$worktree" > "$scratch/init-product.out" 2>&1 \
			|| die "launch: factory init --new-product failed: $(cat "$scratch/init-product.out")"
		"$binary" init "$round" --product "$product" --name "$round_name" --prefix "$prefix" --skill "$worktree" > "$scratch/init-round.out" 2>&1 \
			|| die "launch: factory init round failed: $(cat "$scratch/init-round.out")"
	) || exit 1

	# Isolate locks inside scratch so machine-wide locks are never touched.
	grep -v '^LOCK_DIR=' "$round/factory.env" > "$round/factory.env.tmp"
	printf 'LOCK_DIR="%s"\n' "$scratch/locks" >> "$round/factory.env.tmp"
	mv "$round/factory.env.tmp" "$round/factory.env"

	# Populate deterministic team rows with full prefixed names, stub model, and
	# skills=none so verification never depends on host-installed skills.
	cat > "$round/team.tsv" <<EOF
# Scratch verification team (stub model, skills=none)
${prefix}-orchestrator	orchestrator	pi	none	--name {name} --model stub/model --append-system-prompt {role_file}
${prefix}-spec	spec	pi	none	--name {name} --model stub/model --append-system-prompt {role_file}
${prefix}-implementer	implementer	pi	none	--name {name} --model stub/model --append-system-prompt {role_file}
${prefix}-reviewer	reviewer	pi	none	--name {name} --model stub/model --append-system-prompt {role_file}
#off ${prefix}-tester	tester	pi	none	--name {name} --model stub/model --append-system-prompt {role_file}
EOF

	if [ "$with_repo" -eq 1 ]; then
		seed_demo_repo "$scratch"
	fi

	local git_head git_dirty source_sha binary_sha skill_ver factory_ver build_time go_ver
	git_head=$(git -C "$worktree" rev-parse HEAD 2>/dev/null || printf 'unknown')
	git_dirty=$(git -C "$worktree" status --porcelain 2>/dev/null | wc -l | tr -d ' ')
	source_sha=$(compute_source_sha256 "$worktree")
	binary_sha=$(compute_file_sha256 "$binary")
	skill_ver=$(read_skill_version "$worktree")
	factory_ver=$("$binary" version)
	build_time=$(date -u "+%Y-%m-%dT%H:%M:%SZ")
	go_ver=$(go version)

	python3 -B - "$scratch/build.meta" \
		"WORKTREE=$worktree" \
		"SCRATCH=$scratch" \
		"PRODUCT=$product" \
		"ROUND=$round" \
		"PREFIX=$prefix" \
		"ROUND_NAME=$round_name" \
		"LOCK_DIR=$scratch/locks" \
		"FAKE_BIN=$scratch/fake-bin" \
		"RUNTIME_SHA256=$runtime_sha" \
		"FAKE_CORE_DIR=$scratch/fake-core" \
		"BINARY=$binary" \
		"ROUND_BINARY=$round/bin/factory" \
		"GIT_HEAD=$git_head" \
		"GIT_DIRTY=$git_dirty" \
		"SOURCE_SHA256=$source_sha" \
		"BINARY_SHA256=$binary_sha" \
		"SKILL_VERSION=$skill_ver" \
		"FACTORY_VERSION=$factory_ver" \
		"BUILD_TIME_UTC=$build_time" \
		"GO_VERSION=$go_ver" <<'PY'
import shlex, sys
out_path = sys.argv[1]
with open(out_path, "w", encoding="utf-8") as f:
    for item in sys.argv[2:]:
        k, v = item.split("=", 1)
        f.write(f"{k}={shlex.quote(v)}\n")
PY

	printf 'launch: ok\n'
	printf '  worktree: %s (%s, dirty=%s)\n' "$worktree" "$git_head" "$git_dirty"
	printf '  scratch:  %s\n' "$scratch"
	printf '  binary:   %s (sha256=%s)\n' "$binary" "$binary_sha"
	printf '  source:   sha256=%s\n' "$source_sha"
	printf '  round:    %s (prefix=%s, product=%s)\n' "$round" "$prefix" "$product"
}

cmd_doctor() {
	local scratch="" allow_loopback=0
	while [ "$#" -gt 0 ]; do
		case "$1" in
			--scratch) require_opt_arg doctor "$1" "$#"; scratch=$2; shift 2 ;;
			--allow-loopback-otel) allow_loopback=1; shift ;;
			-h|--help) usage; exit 0 ;;
			*) die "doctor: unknown option: $1" ;;
		esac
	done

	[ -n "$scratch" ] || die "doctor: --scratch is required"
	scratch=$(resolve_existing_dir "$scratch")
	read_meta "$scratch"

	check_runtime "$scratch" || die "doctor: fake runtime missing or changed in $scratch/fake-bin"
	local failures=0
	check_fail() {
		printf 'doctor: FAIL: %s\n' "$*" >&2
		failures=$((failures + 1))
	}

	[ -f "$scratch/$SCRATCH_SENTINEL" ] || check_fail "scratch sentinel missing: $scratch/$SCRATCH_SENTINEL"
	[ -x "$BINARY" ] || check_fail "built binary missing or not executable: $BINARY"
	[ -x "$ROUND_BINARY" ] || check_fail "round binary missing or not executable: $ROUND_BINARY"

	local actual_bin_sha=""
	if [ -f "$BINARY" ]; then
		actual_bin_sha=$(compute_file_sha256 "$BINARY")
		if [ "$actual_bin_sha" != "$BINARY_SHA256" ]; then
			check_fail "binary sha256 changed: expected $BINARY_SHA256, got $actual_bin_sha"
		fi
	fi

	if [ -f "$BINARY" ] && [ -f "$ROUND_BINARY" ]; then
		if ! cmp -s "$BINARY" "$ROUND_BINARY"; then
			check_fail "round bin/factory differs from scratch build $BINARY"
		fi
	fi

	local mod_info=""
	if [ -x "$ROUND_BINARY" ]; then
		mod_info=$(go version -m "$ROUND_BINARY" 2>&1 || true)
		if ! grep -q 'github\.com/andrearaponi/walden-agentic-factory/cmd/factory' <<< "$mod_info"; then
			check_fail "round binary is not built from cmd/factory of walden-agentic-factory"
		fi
		local live_ver
		live_ver=$(runtime_environment "$scratch" 0; "$ROUND_BINARY" version 2>&1 || true)
		if [ "$live_ver" != "factory $SKILL_VERSION" ]; then
			check_fail "version mismatch: binary reports '$live_ver', SKILL.md says '$SKILL_VERSION'"
		fi
	fi

	local cur_head cur_dirty cur_source_sha
	cur_head=$(git -C "$WORKTREE" rev-parse HEAD 2>/dev/null || printf 'unknown')
	cur_dirty=$(git -C "$WORKTREE" status --porcelain 2>/dev/null | wc -l | tr -d ' ')
	cur_source_sha=$(compute_source_sha256 "$WORKTREE")
	if [ "$cur_head" != "$GIT_HEAD" ]; then
		check_fail "worktree HEAD moved since build (built $GIT_HEAD, now $cur_head): run cleanup then launch"
	fi
	if [ "$cur_dirty" != "$GIT_DIRTY" ]; then
		check_fail "worktree dirty file count changed since build (built $GIT_DIRTY, now $cur_dirty): run cleanup then launch"
	fi
	if [ "$cur_source_sha" != "$SOURCE_SHA256" ]; then
		check_fail "worktree source changed since build (built $SOURCE_SHA256, now $cur_source_sha): run cleanup then launch"
	fi

	if [ -e "$ROUND/state/terminals.json" ]; then
		python3 -B - "$ROUND" "$scratch/fake-core" <<'PY' || check_fail "registration does not match scratch Core"
import json, sys
from pathlib import Path
folder, fake = map(Path, sys.argv[1:])
reg = json.loads((folder / "state/terminals.json").read_text())
state = json.loads((fake / "state.json").read_text())
assert reg["version"] == 1 and reg["root"] == str(folder.resolve())
assert reg["core_id"] == state["id"]
for name, member in reg["members"].items():
    if member["phase"] == "reserved":
        continue
    current = state["terminals"].get(member["address"])
    if current is not None:
        assert current["name"] == name and current["labels"]["factory.round"] == reg["round_id"]
        assert current["labels"]["factory.launch"] == member["launch"]
PY
	fi

	local effective_lock_dir
	effective_lock_dir=$(read_factory_env_setting "$ROUND/factory.env" "LOCK_DIR")
	if [ "$effective_lock_dir" != "$LOCK_DIR" ]; then
		check_fail "factory.env effective LOCK_DIR is '$effective_lock_dir', expected '$LOCK_DIR'"
	fi

	local env_otel="${OTEL_EXPORTER_OTLP_ENDPOINT:-}"
	local file_otel=""
	file_otel=$(read_factory_env_setting "$ROUND/factory.env" "OTEL_EXPORTER_OTLP_ENDPOINT")
	local tel_mode="disabled"
	if [ -n "$file_otel" ]; then
		if is_loopback_endpoint "$file_otel"; then
			tel_mode="loopback-file:$file_otel"
		else
			check_fail "factory.env OTEL_EXPORTER_OTLP_ENDPOINT is not loopback: $file_otel"
			tel_mode="invalid-file:$file_otel"
		fi
	fi
	if [ -n "$env_otel" ]; then
		if [ "$allow_loopback" -eq 1 ]; then
			if is_loopback_endpoint "$env_otel"; then
				tel_mode="loopback:$env_otel"
			else
				check_fail "OTEL_EXPORTER_OTLP_ENDPOINT is not loopback: $env_otel"
				tel_mode="invalid-env:$env_otel"
			fi
		else
			tel_mode="scrubbed-on-exec"
		fi
	fi

	local serve_state="not_running"
	local serve_pid=""
	if [ -f "$ROUND/state/serve.pid" ]; then
		serve_pid=$(tr -d ' \t\r\n' < "$ROUND/state/serve.pid")
		if [ -n "$serve_pid" ] && kill -0 "$serve_pid" 2>/dev/null; then
			local proc_args
			proc_args=$(ps -ww -p "$serve_pid" -o args= 2>/dev/null || true)
			if grep -Fq "$ROUND_BINARY" <<< "$proc_args"; then
				serve_state="running"
			else
				check_fail "serve pid $serve_pid is not running $ROUND_BINARY (ps: $proc_args)"
				serve_state="wrong_binary"
			fi
		else
			serve_state="stale_pid"
		fi
	fi

	printf 'worktree=%s\n' "$WORKTREE"
	printf 'git_head=%s\n' "$cur_head"
	printf 'git_dirty=%s\n' "$cur_dirty"
	printf 'source_sha256=%s\n' "$cur_source_sha"
	printf 'binary=%s\n' "$BINARY"
	printf 'round_binary=%s\n' "$ROUND_BINARY"
	printf 'binary_sha256=%s\n' "$actual_bin_sha"
	printf 'build_time_utc=%s\n' "$BUILD_TIME_UTC"
	printf 'go_version=%s\n' "$GO_VERSION"
	printf 'factory_version=%s\n' "$FACTORY_VERSION"
	printf 'fake_hc=%s\n' "$FAKE_BIN/hc"
	printf 'lock_dir=%s\n' "$LOCK_DIR"
	printf 'telemetry=%s\n' "$tel_mode"
	printf 'serve_state=%s\n' "$serve_state"
	if [ -n "$serve_pid" ]; then
		printf 'serve_pid=%s\n' "$serve_pid"
	fi

	if [ "$failures" -ne 0 ]; then
		printf 'doctor=FAIL (%d check(s) failed)\n' "$failures" >&2
		exit 1
	fi
	printf 'doctor=OK\n'
}

resolve_worker() {
	python3 -B - "$1" "$2" "$3" <<'PY'
import json, sys
from pathlib import Path
folder, prefix, actor = sys.argv[1:]
root = Path(folder)
reg = json.loads((root / 'state/terminals.json').read_text())
if reg['version'] != 1 or reg['root'] != str(root.resolve()):
    sys.exit('verify-factory: invalid registration')
names = {}
for line in (root / 'team.tsv').read_text().splitlines():
    row = [s.strip() for s in line.split('\t')]
    if line.startswith('#') or len(row) < 3:
        continue
    name, role, kind = row[:3]
    member = reg['members'].get(name)
    if member and (member['phase'], member['role'], member['kind']) == ('ready', role, kind):
        names[name] = role
matches = [name for name in names if names[name] == actor]
for candidate in (actor, prefix + '-' + actor):
    if candidate in names:
        matches = [candidate]
        break
if len(matches) != 1:
    sys.exit('verify-factory: expected one registered worker for ' + actor)
worker = reg['members'][matches[0]]
print(worker['address'], worker['launch'])
PY
}

cmd_exec() {
	local scratch="" as_actor="" allow_loopback=0
	while [ "$#" -gt 0 ]; do
		case "$1" in
			--scratch) require_opt_arg exec "$1" "$#"; scratch=$2; shift 2 ;;
			--as) require_opt_arg exec "$1" "$#"; as_actor=$2; shift 2 ;;
			--allow-loopback-otel) allow_loopback=1; shift ;;
			--) shift; break ;;
			-h|--help) usage; exit 0 ;;
			*) die "exec: unknown option: $1 (pass command after --)" ;;
		esac
	done

	[ -n "$scratch" ] || die "exec: --scratch is required"
	[ "$#" -gt 0 ] || die "exec: missing command after --"
	scratch=$(resolve_existing_dir "$scratch")
	read_meta "$scratch"

	check_runtime "$scratch" || die "exec: fake runtime missing or changed in $scratch/fake-bin"
	[ "$(read_factory_env_setting "$ROUND/factory.env" LOCK_DIR)" = "$LOCK_DIR" ] || die "exec: unsafe effective LOCK_DIR"
	local binding=""
	if [ -n "$as_actor" ] && [ "$as_actor" != "assistant" ]; then
		binding=$(resolve_worker "$ROUND" "$PREFIX" "$as_actor") || exit 1
	fi

	if [ "$allow_loopback" -eq 1 ]; then
		local effective_otel
		effective_otel=${OTEL_EXPORTER_OTLP_ENDPOINT-$(read_factory_env_setting "$ROUND/factory.env" "OTEL_EXPORTER_OTLP_ENDPOINT")}
		validate_loopback_endpoint "$effective_otel"
	fi
	(
		cd "$ROUND" || exit 1
		runtime_environment "$scratch" "$allow_loopback"
		export SCRATCH WORKTREE ROUND PRODUCT PREFIX ROUND_NAME FAKE_CORE_DIR BINARY ROUND_BINARY
		if [ -n "$binding" ]; then
			export HC_TERMINAL_ID="${binding%% *}" FACTORY_LAUNCH_ID="${binding#* }" HC_TERMINAL_SOCKET="$HC_SOCKET"
		fi
		exec "$@"
	)
}

pid_matches_needle() {
	local pid=$1 needle=$2
	local proc_args
	proc_args=$(ps -ww -p "$pid" -o args= 2>/dev/null || true)
	[ -n "$proc_args" ] && grep -Fq "$needle" <<< "$proc_args"
}

stop_recorded_pid() {
	local pid=$1 label=$2 expected_needle=$3
	[ -n "$pid" ] || return 0
	[ -n "$expected_needle" ] || return 0
	case "$pid" in
		*[!0-9]*) return 0 ;;
	esac
	if ! kill -0 "$pid" 2>/dev/null; then
		return 0
	fi
	if ! pid_matches_needle "$pid" "$expected_needle"; then
		return 0
	fi
	kill -TERM "$pid" 2>/dev/null || true
	local i=0
	while [ "$i" -lt 40 ]; do
		if ! kill -0 "$pid" 2>/dev/null || ! pid_matches_needle "$pid" "$expected_needle"; then
			return 0
		fi
		sleep 0.05
		i=$((i + 1))
	done
	if pid_matches_needle "$pid" "$expected_needle"; then
		kill -KILL "$pid" 2>/dev/null || true
		sleep 0.05
		if kill -0 "$pid" 2>/dev/null && pid_matches_needle "$pid" "$expected_needle"; then
			die "cleanup: $label pid $pid survived SIGKILL"
		fi
	fi
}

cmd_cleanup() {
	local scratch="" evidence=""
	while [ "$#" -gt 0 ]; do
		case "$1" in
			--scratch) require_opt_arg cleanup "$1" "$#"; scratch=$2; shift 2 ;;
			--evidence) require_opt_arg cleanup "$1" "$#"; evidence=$2; shift 2 ;;
			-h|--help) usage; exit 0 ;;
			*) die "cleanup: unknown option: $1" ;;
		esac
	done

	[ -n "$scratch" ] || die "cleanup: --scratch is required"
	assert_safe_scratch_root "$scratch"
	if [ -n "$evidence" ]; then
		assert_not_inside "$evidence" "$scratch" "evidence directory"
	fi

	if [ ! -e "$scratch" ]; then
		printf 'cleanup: scratch already absent (%s)\n' "$scratch"
		return 0
	fi

	local abs_scratch
	abs_scratch=$(resolve_existing_dir "$scratch")
	[ -f "$abs_scratch/$SCRATCH_SENTINEL" ] \
		|| die "cleanup: refusing to remove $abs_scratch (missing $SCRATCH_SENTINEL sentinel)"

	local round="$abs_scratch/round"

	local serve_pid="" daemon_pid=""
	if [ -f "$round/state/serve.pid" ]; then
		serve_pid=$(tr -d ' \t\r\n' < "$round/state/serve.pid")
	fi
	if [ -f "$round/state/telemetry/daemon.pid" ]; then
		daemon_pid=$(tr -d ' \t\r\n' < "$round/state/telemetry/daemon.pid")
	fi

	if [ -x "$round/bin/factory" ] && [ -f "$abs_scratch/build.meta" ]; then
		(
			read_meta "$abs_scratch"
			check_runtime "$abs_scratch" || exit 0
			runtime_environment "$abs_scratch" 0
			if [ -n "$serve_pid" ] && pid_matches_needle "$serve_pid" "$round/bin/factory"; then
				"$round/bin/factory" serve --stop --factory "$round" >/dev/null 2>&1 || true
			fi
			if [ -n "$daemon_pid" ] && pid_matches_needle "$daemon_pid" "$round/bin/factory"; then
				"$round/bin/factory" telemetry stop --factory "$round" >/dev/null 2>&1 || true
			fi
		)
	fi

	stop_recorded_pid "$serve_pid" "serve" "$round/bin/factory"
	stop_recorded_pid "$daemon_pid" "telemetry-daemon" "$round/bin/factory"
	local client
	for client in "$abs_scratch"/fake-core/client.*; do
		[ -f "$client" ] || continue
		stop_recorded_pid "${client##*.}" "fake-hc" "$abs_scratch/fake-bin/hc connect"
	done

	# Confirm no surviving process still runs the scratch binary or fake hc.
	local survivors
	survivors=$(python3 -B - "$abs_scratch/round/bin/factory" "$abs_scratch/fake-bin/hc connect" <<'PY'
import os, subprocess, sys
needles = sys.argv[1:]
self_pids = {os.getpid(), os.getppid()}
out = subprocess.check_output(["ps", "-ww", "-eo", "pid=,args="], text=True, stderr=subprocess.DEVNULL)
for line in out.splitlines():
    parts = line.strip().split(None, 1)
    if len(parts) != 2:
        continue
    try:
        pid = int(parts[0])
    except ValueError:
        continue
    if pid in self_pids:
        continue
    if any(n in parts[1] for n in needles):
        print(line.strip())
PY
)
	if [ -n "$survivors" ]; then
		die "cleanup: surviving scratch process found: $survivors"
	fi

	rm -rf "$abs_scratch"
	[ ! -e "$abs_scratch" ] || die "cleanup: failed to remove $abs_scratch"

	if [ -n "$evidence" ] && [ ! -d "$evidence" ]; then
		die "cleanup: evidence directory disappeared: $evidence"
	fi

	printf 'cleanup: ok (removed %s; no test instance survives)\n' "$abs_scratch"
}

capture_step() {
	local out_file=$1
	shift
	local rc=0
	"$@" > "$out_file" 2>&1 || rc=$?
	printf '\n[exit=%d]\n' "$rc" >> "$out_file"
	return "$rc"
}

drive_round_lifecycle() {
	local scratch=$1 evidence=$2
	read_meta "$scratch"

	cp "$scratch/build.meta" "$evidence/build.meta"
	capture_step "$evidence/doctor-initial.txt" "$SCRIPT_PATH" doctor --scratch "$scratch" \
		|| die "drive(round-lifecycle): initial doctor failed"

	capture_step "$evidence/agents-up-dry-run.txt" \
		"$SCRIPT_PATH" exec --scratch "$scratch" -- bin/factory agents up --dry-run \
		|| die "drive(round-lifecycle): agents up --dry-run failed"

	[ ! -e "$ROUND/state/terminals.json" ] || die "dry run created terminal registrations"
	[ ! -e "$ROUND/state/serve.pid" ] || die "dry run started serve"
	[ ! -s "$scratch/fake-core/calls.jsonl" ] || die "offline dry run contacted Core"

	capture_step "$evidence/agents-up.txt" \
		"$SCRIPT_PATH" exec --scratch "$scratch" -- bin/factory agents up \
		|| die "drive(round-lifecycle): agents up failed"

	local serve_pid=""
	[ -f "$ROUND/state/serve.pid" ] || die "drive(round-lifecycle): state/serve.pid missing after agents up"
	serve_pid=$(tr -d ' \t\r\n' < "$ROUND/state/serve.pid")
	printf '%s\n' "$serve_pid" > "$evidence/serve-pid.txt"

	capture_step "$evidence/doctor-running.txt" "$SCRIPT_PATH" doctor --scratch "$scratch" \
		|| die "drive(round-lifecycle): doctor failed while serve was running"

	capture_step "$evidence/agents-list.txt" \
		"$SCRIPT_PATH" exec --scratch "$scratch" -- bin/factory agents list \
		|| die "drive(round-lifecycle): agents list failed"

	capture_step "$evidence/status.txt" \
		"$SCRIPT_PATH" exec --scratch "$scratch" -- bin/factory status \
		|| die "drive(round-lifecycle): status failed"

	# Keep status.json as pure valid JSON and assert format 1.
	"$SCRIPT_PATH" exec --scratch "$scratch" -- bin/factory status --json \
		> "$evidence/status.json" 2> "$evidence/status-json.stderr" \
		|| die "drive(round-lifecycle): status --json failed"
	python3 -B - "$evidence/status.json" "$PREFIX" <<'PY' \
		|| die "drive(round-lifecycle): status.json failed format 1 validation"
import json, sys
data = json.load(open(sys.argv[1], encoding="utf-8"))
prefix = sys.argv[2]
assert data.get("format") == 1, f"expected format 1, got {data.get('format')}"
names = {a.get("name") for a in data.get("agents", [])}
for role in ("orchestrator", "spec", "implementer", "reviewer"):
    want = f"{prefix}-{role}"
    assert want in names, f"missing {want} in status.json agents: {sorted(names)}"
PY

	# Verify full prefixed agent names appear in agents list and status output.
	local role
	for role in orchestrator spec implementer reviewer; do
		if ! grep -Fq "${PREFIX}-${role}" "$evidence/agents-list.txt"; then
			die "drive(round-lifecycle): expected full agent name ${PREFIX}-${role} in agents-list.txt"
		fi
		if ! grep -Fq "${PREFIX}-${role}" "$evidence/status.txt"; then
			die "drive(round-lifecycle): expected full agent name ${PREFIX}-${role} in status.txt"
		fi
	done

	capture_step "$evidence/agents-remove.txt" \
		"$SCRIPT_PATH" exec --scratch "$scratch" -- bin/factory agents remove "${PREFIX}-reviewer" \
		|| die "drive(round-lifecycle): agents remove failed"

	capture_step "$evidence/agents-list-after-remove.txt" \
		"$SCRIPT_PATH" exec --scratch "$scratch" -- bin/factory agents list \
		|| die "drive(round-lifecycle): agents list after remove failed"

	if ! grep -Eq "^${PREFIX}-reviewer[[:space:]]+reviewer[[:space:]]+pi[[:space:]]+-[[:space:]]+off$" "$evidence/agents-list-after-remove.txt"; then
		die "drive(round-lifecycle): expected ${PREFIX}-reviewer to appear as off without an address after remove"
	fi

	capture_step "$evidence/close.txt" \
		"$SCRIPT_PATH" exec --scratch "$scratch" -- bin/factory close \
		|| die "drive(round-lifecycle): close failed"

	capture_step "$evidence/status-after-close.txt" \
		"$SCRIPT_PATH" exec --scratch "$scratch" -- bin/factory status \
		|| die "drive(round-lifecycle): status after close failed"

	if ! grep -Fq "serve: not running" "$evidence/status-after-close.txt"; then
		die "drive(round-lifecycle): expected 'serve: not running' in status-after-close.txt"
	fi

	# Verify close wrote product archive, cleared .open-rounds, and stopped serve.
	[ -f "$ROUND/state/closed" ] || die "drive(round-lifecycle): missing state/closed"
	local archive_dir=""
	archive_dir=$(sed -n 's/^kept: //p' "$ROUND/state/closed" | head -n 1)
	[ -n "$archive_dir" ] && [ -d "$archive_dir" ] || die "drive(round-lifecycle): missing product archive '$archive_dir'"
	[ -f "$archive_dir/PLAN.md" ] || die "drive(round-lifecycle): missing archived PLAN.md"
	[ -f "$archive_dir/RETRO.md" ] || die "drive(round-lifecycle): missing archived RETRO.md"
	[ -f "$archive_dir/numbers.txt" ] || die "drive(round-lifecycle): missing archived numbers.txt"
	[ -f "$archive_dir/.round" ] || die "drive(round-lifecycle): missing archived .round"

	if [ -f "$PRODUCT/.open-rounds" ] && grep -Fq "$ROUND" "$PRODUCT/.open-rounds"; then
		die "drive(round-lifecycle): closed round still listed in $PRODUCT/.open-rounds"
	fi

	if [ -n "$serve_pid" ] && kill -0 "$serve_pid" 2>/dev/null; then
		die "drive(round-lifecycle): serve pid $serve_pid is still alive after close"
	fi

	mkdir -p "$evidence/product-archive"
	cp "$archive_dir/PLAN.md" "$archive_dir/RETRO.md" "$archive_dir/numbers.txt" "$evidence/product-archive/"
	cp "$ROUND/state/closed" "$evidence/state-closed.txt"
	cp "$FAKE_CORE_DIR/calls.jsonl" "$evidence/fake-core-calls.jsonl"
	ls -la "$archive_dir" > "$evidence/product-archive-files.txt"
	cat "$PRODUCT/.open-rounds" > "$evidence/open-rounds-after-close.txt"

	{
		printf 'feature=round-lifecycle\n'
		printf 'prefix=%s\n' "$PREFIX"
		printf 'serve_pid=%s\n' "$serve_pid"
		printf 'serve_alive_after_close=no\n'
		printf 'product_archive=%s\n' "$archive_dir"
		printf 'open_rounds_lines=%s\n' "$(wc -l < "$PRODUCT/.open-rounds" | tr -d ' ')"
	} > "$evidence/post-close-check.txt"
}

drive_item_workflow() {
	local scratch=$1 evidence=$2
	read_meta "$scratch"

	[ -d "$scratch/checkout-demo" ] || die "drive(item-workflow): launch requires --with-repo"
	cp "$scratch/build.meta" "$evidence/build.meta"
	capture_step "$evidence/doctor-initial.txt" "$SCRIPT_PATH" doctor --scratch "$scratch" \
		|| die "drive(item-workflow): initial doctor failed"

	capture_step "$evidence/agents-up.txt" \
		"$SCRIPT_PATH" exec --scratch "$scratch" -- bin/factory agents up \
		|| die "drive(item-workflow): agents up failed"

	local serve_pid=""
	[ -f "$ROUND/state/serve.pid" ] || die "drive(item-workflow): state/serve.pid missing"
	serve_pid=$(tr -d ' \t\r\n' < "$ROUND/state/serve.pid")
	printf '%s\n' "$serve_pid" > "$evidence/serve-pid.txt"

	capture_step "$evidence/worktree-main.txt" \
		"$SCRIPT_PATH" exec --scratch "$scratch" -- bin/factory worktree main demo "$scratch/checkout-demo" \
		|| die "drive(item-workflow): worktree main failed"

	capture_step "$evidence/worktree-add.txt" \
		"$SCRIPT_PATH" exec --scratch "$scratch" -- bin/factory worktree add demo "$scratch/checkout-demo" feat-a \
		|| die "drive(item-workflow): worktree add failed"

	capture_step "$evidence/item-add.txt" \
		"$SCRIPT_PATH" exec --scratch "$scratch" --as orchestrator -- \
		bin/factory item add A --title "Verify item" --kind maintenance --source "verify" --worktree demo=wt/demo/feat-a \
		|| die "drive(item-workflow): item add failed"

	capture_step "$evidence/assign-impl.txt" \
		"$SCRIPT_PATH" exec --scratch "$scratch" --as orchestrator -- \
		bin/factory assign A --to "${PREFIX}-implementer" --step implementation --text "Implement item A." \
		|| die "drive(item-workflow): assign implementation failed"

	local wt="$ROUND/wt/demo/feat-a"
	printf 'verified change\n' > "$wt/note.txt"
	git -C "$wt" -c user.name=verify -c user.email=verify@example.invalid -c commit.gpgsign=false -c core.hooksPath=/dev/null add note.txt \
		|| die "drive(item-workflow): git add failed"
	git -C "$wt" -c user.name=verify -c user.email=verify@example.invalid -c commit.gpgsign=false -c core.hooksPath=/dev/null commit -q -m "feat: add verified note" \
		|| die "drive(item-workflow): git commit failed"
	local sha
	sha=$(git -C "$wt" rev-parse --short HEAD)

	capture_step "$evidence/done-impl.txt" \
		"$SCRIPT_PATH" exec --scratch "$scratch" --as implementer -- \
		bin/factory "done" A --step implementation --commit "$sha" --text "Implemented item A." \
		|| die "drive(item-workflow): done implementation failed"

	capture_step "$evidence/assign-review.txt" \
		"$SCRIPT_PATH" exec --scratch "$scratch" --as orchestrator -- \
		bin/factory assign A --to "${PREFIX}-reviewer" --step review --on code --commit "$sha" \
		|| die "drive(item-workflow): assign review failed"

	local review_json="$scratch/review-round-1.json"
	printf '{"round": 1, "on": "code", "commits": {"demo": "%s"}, "findings": [], "text": "No findings."}\n' "$sha" > "$review_json"
	capture_step "$evidence/review-submit.txt" \
		"$SCRIPT_PATH" exec --scratch "$scratch" --as reviewer -- \
		bin/factory review submit A --file "$review_json" \
		|| die "drive(item-workflow): review submit failed"

	capture_step "$evidence/show-A.txt" \
		"$SCRIPT_PATH" exec --scratch "$scratch" -- bin/factory show A \
		|| die "drive(item-workflow): show A failed"

	capture_step "$evidence/metrics.txt" \
		"$SCRIPT_PATH" exec --scratch "$scratch" -- bin/factory metrics \
		|| die "drive(item-workflow): metrics failed"

	capture_step "$evidence/log-verify.txt" \
		"$SCRIPT_PATH" exec --scratch "$scratch" -- bin/factory log verify \
		|| die "drive(item-workflow): log verify failed"

	capture_step "$evidence/close.txt" \
		"$SCRIPT_PATH" exec --scratch "$scratch" -- bin/factory close \
		|| die "drive(item-workflow): close failed"

	cp "$ROUND/board/STATUS.md" "$evidence/STATUS.md"
	python3 -B - "$ROUND" "$scratch/fake-core/calls.jsonl" <<'PY' || die "wrong item hand-off"
import json, sys
from pathlib import Path
folder, calls = map(Path, sys.argv[1:])
reg = json.loads((folder / 'state/terminals.json').read_text())
targets = [row['address'] for row in map(json.loads, calls.read_text().splitlines()) if row['method'] == 'terminal.send']
assert targets == [next(m['address'] for m in reg['members'].values() if m['role'] == role)
                   for role in ('implementer', 'reviewer')], targets
PY
	cp "$FAKE_CORE_DIR/calls.jsonl" "$evidence/fake-core-calls.jsonl"
}

cmd_session() {
	local worktree="" evidence="" scratch="" prefix="" round_name="" feature="round-lifecycle" drive_script="" with_repo=0 allow_loopback=0
	while [ "$#" -gt 0 ]; do
		case "$1" in
			--worktree) require_opt_arg session "$1" "$#"; worktree=$2; shift 2 ;;
			--evidence) require_opt_arg session "$1" "$#"; evidence=$2; shift 2 ;;
			--scratch) require_opt_arg session "$1" "$#"; scratch=$2; shift 2 ;;
			--prefix) require_opt_arg session "$1" "$#"; prefix=$2; shift 2 ;;
			--round) require_opt_arg session "$1" "$#"; round_name=$2; shift 2 ;;
			--feature) require_opt_arg session "$1" "$#"; feature=$2; shift 2 ;;
			--drive) require_opt_arg session "$1" "$#"; drive_script=$2; shift 2 ;;
			--with-repo) with_repo=1; shift ;;
			--allow-loopback-otel) allow_loopback=1; shift ;;
			-h|--help) usage; exit 0 ;;
			*) die "session: unknown option: $1" ;;
		esac
	done

	[ -n "$worktree" ] || die "session: --worktree is required"
	[ -n "$evidence" ] || die "session: --evidence is required"

	# Validate worktree, scratch, and evidence BEFORE creating scratch or registering EXIT cleanup.
	worktree=$(resolve_existing_dir "$worktree")
	[ -d "$worktree/cmd/factory" ] || die "session: $worktree has no cmd/factory"
	[ -f "$worktree/SKILL.md" ] || die "session: $worktree has no SKILL.md"

	if [ -n "$scratch" ]; then
		validate_scratch_for_launch "$scratch" "$worktree"
		assert_not_inside "$evidence" "$scratch" "evidence directory"
		mkdir -p "$scratch" || die "session: cannot create scratch dir: $scratch"
	else
		scratch=$(mktemp -d "${TMPDIR:-/tmp}/verify-factory.XXXXXX") || die "session: mktemp failed"
		assert_not_inside "$evidence" "$scratch" "evidence directory"
	fi
	scratch=$(resolve_existing_dir "$scratch")
	printf 'verify-factory-scratch\n' > "$scratch/$SCRATCH_SENTINEL" || die "session: cannot write scratch sentinel"

	mkdir -p "$evidence" || die "session: cannot create evidence dir: $evidence"
	evidence=$(resolve_existing_dir "$evidence")
	assert_not_inside "$evidence" "$scratch" "evidence directory"

	if [ "$feature" = "item-workflow" ]; then
		with_repo=1
	fi

	# Always clean up validated scratch on exit, even if launch, doctor, or drive fails.
	SESSION_CLEANED=0
	SESSION_SCRATCH=$scratch
	SESSION_EVIDENCE=$evidence
	session_on_exit() {
		if [ "${SESSION_CLEANED:-0}" -eq 0 ] && [ -n "${SESSION_SCRATCH:-}" ] && [ -f "$SESSION_SCRATCH/$SCRATCH_SENTINEL" ]; then
			"$SCRIPT_PATH" cleanup --scratch "$SESSION_SCRATCH" --evidence "$SESSION_EVIDENCE" >"$SESSION_EVIDENCE/cleanup.txt" 2>&1 || cat "$SESSION_EVIDENCE/cleanup.txt" >&2
		fi
	}
	trap session_on_exit EXIT

	local launch_args=(--worktree "$worktree" --scratch "$scratch")
	if [ -n "$prefix" ]; then launch_args+=(--prefix "$prefix"); fi
	if [ -n "$round_name" ]; then launch_args+=(--round "$round_name"); fi
	if [ "$with_repo" -eq 1 ]; then launch_args+=(--with-repo); fi

	"$SCRIPT_PATH" launch "${launch_args[@]}" > "$evidence/launch.txt" 2>&1 \
		|| die "session: launch failed (see $evidence/launch.txt)"

	local doctor_args=(--scratch "$scratch")
	if [ "$allow_loopback" -eq 1 ]; then doctor_args+=(--allow-loopback-otel); fi
	"$SCRIPT_PATH" doctor "${doctor_args[@]}" > "$evidence/doctor.txt" 2>&1 \
		|| die "session: doctor failed (see $evidence/doctor.txt)"

	if [ -n "$drive_script" ]; then
		[ -f "$drive_script" ] || die "session: drive script not found: $drive_script"
		read_meta "$scratch"
		(
			runtime_environment "$scratch" "$allow_loopback"
			export VERIFY_HELPER="$SCRIPT_PATH"
			export SCRATCH WORKTREE ROUND PRODUCT PREFIX ROUND_NAME FAKE_BIN FAKE_CORE_DIR BINARY ROUND_BINARY
			export EVIDENCE="$evidence"
			bash "$drive_script"
		) > "$evidence/drive.txt" 2>&1 || die "session: drive script failed (see $evidence/drive.txt)"
	else
		case "$feature" in
			round-lifecycle) drive_round_lifecycle "$scratch" "$evidence" ;;
			item-workflow) drive_item_workflow "$scratch" "$evidence" ;;
			*) die "session: unknown built-in feature '$feature' (use round-lifecycle, item-workflow, or --drive <script>)" ;;
		esac
	fi

	local serve_pid=""
	if [ -f "$evidence/serve-pid.txt" ]; then
		serve_pid=$(tr -d ' \t\r\n' < "$evidence/serve-pid.txt")
	fi

	"$SCRIPT_PATH" cleanup --scratch "$scratch" --evidence "$evidence" > "$evidence/cleanup.txt" 2>&1 \
		|| die "session: cleanup failed (see $evidence/cleanup.txt)"
	SESSION_CLEANED=1

	# Post-cleanup checks: scratch removed, recorded serve PID dead, evidence kept.
	[ ! -e "$scratch" ] || die "session: scratch still exists after cleanup: $scratch"
	if [ -n "$serve_pid" ] && kill -0 "$serve_pid" 2>/dev/null; then
		die "session: serve pid $serve_pid survived cleanup"
	fi
	[ -d "$evidence" ] || die "session: evidence directory missing after cleanup: $evidence"
	local file_count
	file_count=$(find "$evidence" -type f | wc -l | tr -d ' ')
	[ "$file_count" -gt 0 ] || die "session: evidence directory is empty after cleanup"

	{
		printf 'scratch_removed=yes\n'
		printf 'serve_pid_checked=%s\n' "${serve_pid:-none}"
		printf 'serve_survived=no\n'
		printf 'evidence_preserved=yes\n'
		printf 'evidence_files=%s\n' "$file_count"
	} > "$evidence/post-cleanup-check.txt"

	printf 'session: ok (feature=%s, evidence=%s, files=%s)\n' \
		"${drive_script:-$feature}" "$evidence" "$file_count"
}

main() {
	if [ "$#" -lt 1 ]; then
		usage >&2
		exit 2
	fi
	local sub=$1
	shift
	case "$sub" in
		launch) cmd_launch "$@" ;;
		doctor) cmd_doctor "$@" ;;
		exec) cmd_exec "$@" ;;
		cleanup) cmd_cleanup "$@" ;;
		session) cmd_session "$@" ;;
		-h|--help) usage; exit 0 ;;
		*) die "unknown subcommand: $sub" ;;
	esac
}

main "$@"
