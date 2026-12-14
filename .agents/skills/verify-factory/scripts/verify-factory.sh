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
	sed -n 's/^  version: *"\([0-9][0-9.]*\)" *$/\1/p' "$1/SKILL.md" | head -n 1
}

read_meta() {
	local scratch=$1
	local meta="$scratch/build.meta"
	[ -f "$meta" ] || die "missing build metadata: $meta (run launch first)"
	WORKTREE=""; SCRATCH=""; PRODUCT=""; ROUND=""; PREFIX=""; ROUND_NAME=""
	LOCK_DIR=""; FAKE_BIN=""; FAKE_HERDR_DIR=""; BINARY=""; ROUND_BINARY=""
	GIT_HEAD=""; GIT_DIRTY=""; SOURCE_SHA256=""; BINARY_SHA256=""
	SKILL_VERSION=""; FACTORY_VERSION=""; BUILD_TIME_UTC=""; GO_VERSION=""
	# shellcheck disable=SC1090
	. "$meta"
}

write_fake_herdr() {
	local fake_bin=$1 state_dir=$2
	mkdir -p "$fake_bin" "$state_dir"
	cat > "$fake_bin/herdr" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail

STATE_DIR=${VERIFY_FAKE_HERDR_DIR:?VERIFY_FAKE_HERDR_DIR is not set}
exec python3 -B - "$STATE_DIR" "$@" <<'PY'
import json
import os
import signal
import sys
import time

state_dir = sys.argv[1]
args = sys.argv[2:]
state_path = os.path.join(state_dir, "state.json")
calls_log = os.path.join(state_dir, "calls.log")
errors_log = os.path.join(state_dir, "errors.log")
prompts_log = os.path.join(state_dir, "prompts.log")
notify_log = os.path.join(state_dir, "notifications.log")
faults_path = os.path.join(state_dir, "faults.json")

os.makedirs(state_dir, exist_ok=True)
with open(calls_log, "a", encoding="utf-8") as f:
    f.write("herdr " + " ".join(args) + "\n")

def load_state():
    if not os.path.isfile(state_path):
        return {"next_tab": 1, "next_pane": 1, "panes": {}, "agents": {}}
    with open(state_path, "r", encoding="utf-8") as f:
        return json.load(f)

def save_state(state):
    tmp = f"{state_path}.{os.getpid()}.tmp"
    with open(tmp, "w", encoding="utf-8") as f:
        json.dump(state, f, indent=2, sort_keys=True)
        f.write("\n")
    os.replace(tmp, state_path)

def agent_fault(name):
    if not os.path.isfile(faults_path):
        return ""
    try:
        with open(faults_path, "r", encoding="utf-8") as f:
            data = json.load(f)
        val = data.get(name, "")
        return str(val) if val else ""
    except Exception:
        return ""

def err(code, msg):
    with open(errors_log, "a", encoding="utf-8") as f:
        f.write("herdr " + " ".join(args) + f" -> {code}: {msg}\n")
    sys.stderr.write(json.dumps({"error": {"code": code, "message": msg}}) + "\n")
    sys.exit(1)

if len(args) < 2:
    err("bad_args", "missing subcommand")

group, cmd = args[0], args[1]
rest = args[2:]
state = load_state()

if group == "agent" and cmd == "list":
    agents = [state["agents"][k] for k in sorted(state["agents"])]
    print(json.dumps({"result": {"agents": agents}}))
    sys.exit(0)

if group == "agent" and cmd == "get":
    if not rest:
        err("bad_args", "missing agent name")
    name = rest[0]
    fault = agent_fault(name)
    if fault:
        err("herdr_error", fault)
    if name not in state["agents"]:
        err("agent_not_found", f"agent {name} not found")
    print(json.dumps({"result": {"agent": state["agents"][name]}}))
    sys.exit(0)

if group == "agent" and cmd == "wait":
    if not rest:
        err("bad_args", "missing agent name")
    name = rest[0]
    until = []
    timeout_ms = 5000
    i = 1
    while i < len(rest):
        tok = rest[i]
        if tok == "--until" and i + 1 < len(rest):
            until.append(rest[i + 1])
            i += 2
            continue
        if tok == "--timeout" and i + 1 < len(rest):
            try:
                timeout_ms = max(0, int(rest[i + 1]))
            except ValueError:
                timeout_ms = 5000
            i += 2
            continue
        i += 1
    fault = agent_fault(name)
    if fault:
        err("herdr_error", fault)
    if name not in state["agents"]:
        err("agent_not_found", f"agent {name} not found")
    cur = state["agents"][name]
    if not until or cur.get("agent_status") in until:
        print(json.dumps({"result": {"agent": cur}}))
        sys.exit(0)
    parent_pid = os.getppid()
    def _stop(_sig, _frame):
        sys.exit(143)
    signal.signal(signal.SIGTERM, _stop)
    signal.signal(signal.SIGINT, _stop)
    deadline = time.monotonic() + (timeout_ms / 1000.0)
    while time.monotonic() < deadline:
        time.sleep(min(0.1, max(0.01, deadline - time.monotonic())))
        if os.getppid() != parent_pid or not os.path.isdir(state_dir) or not os.path.isfile(state_path):
            sys.exit(0)
        fault = agent_fault(name)
        if fault:
            err("herdr_error", fault)
        latest = load_state().get("agents", {}).get(name)
        if latest is None:
            err("agent_not_found", f"agent {name} not found")
        if latest.get("agent_status") in until:
            print(json.dumps({"result": {"agent": latest}}))
            sys.exit(0)
    err("timeout", f"wait for {name} timed out")

if group == "agent" and cmd == "start":
    if not rest:
        err("bad_args", "missing agent name")
    name = rest[0]
    kind = ""
    pane_id = ""
    i = 1
    while i < len(rest):
        tok = rest[i]
        if tok == "--":
            break
        if tok == "--kind" and i + 1 < len(rest):
            kind = rest[i + 1]
            i += 2
            continue
        if tok == "--pane" and i + 1 < len(rest):
            pane_id = rest[i + 1]
            i += 2
            continue
        if tok == "--timeout" and i + 1 < len(rest):
            i += 2
            continue
        i += 1
    if not pane_id:
        err("bad_args", "missing --pane")
    delay_ms = 0
    raw_delay = os.environ.get("VERIFY_FAKE_HERDR_START_DELAY_MS", "").strip()
    if raw_delay:
        try:
            delay_ms = max(0, int(raw_delay))
        except ValueError:
            delay_ms = 0
    if delay_ms > 0:
        time.sleep(delay_ms / 1000.0)
        state = load_state()
    prev = state["agents"].get(name, {})
    seq = int(prev.get("state_change_seq", 0)) + 1
    state["agents"][name] = {
        "name": name,
        "pane_id": pane_id,
        "kind": kind,
        "agent_status": "idle",
        "state_change_seq": seq,
    }
    save_state(state)
    print(json.dumps({"result": {"ok": True, "agent": state["agents"][name]}}))
    sys.exit(0)

if group == "agent" and cmd == "prompt":
    if len(rest) < 2:
        err("bad_args", "missing target or prompt text")
    with open(prompts_log, "a", encoding="utf-8") as f:
        f.write(f"{rest[0]}\t{rest[1]}\n")
    print(json.dumps({"result": {"ok": True}}))
    sys.exit(0)

if group == "tab" and cmd == "create":
    tab_id = f"tab-{state['next_tab']}"
    pane_id = f"pane-{state['next_pane']}"
    state["next_tab"] += 1
    state["next_pane"] += 1
    state["panes"][pane_id] = {
        "pane_id": pane_id,
        "tab_id": tab_id,
        "rect": {"width": 200, "height": 60},
    }
    save_state(state)
    print(json.dumps({"result": {"tab": {"tab_id": tab_id}, "root_pane": {"pane_id": pane_id}}}))
    sys.exit(0)

if group == "pane" and cmd == "layout":
    pane_id = ""
    for i, tok in enumerate(rest):
        if tok == "--pane" and i + 1 < len(rest):
            pane_id = rest[i + 1]
            break
    tab_id = state["panes"].get(pane_id, {}).get("tab_id")
    panes = []
    for pid in sorted(state["panes"]):
        p = state["panes"][pid]
        if tab_id is None or p.get("tab_id") == tab_id:
            panes.append({"pane_id": p["pane_id"], "rect": p["rect"]})
    print(json.dumps({"result": {"layout": {"panes": panes}}}))
    sys.exit(0)

if group == "pane" and cmd == "split":
    parent_pane = ""
    for i, tok in enumerate(rest):
        if tok == "--pane" and i + 1 < len(rest):
            parent_pane = rest[i + 1]
            break
    tab_id = state["panes"].get(parent_pane, {}).get("tab_id", "tab-1")
    pane_id = f"pane-{state['next_pane']}"
    state["next_pane"] += 1
    state["panes"][pane_id] = {
        "pane_id": pane_id,
        "tab_id": tab_id,
        "rect": {"width": 200, "height": 60},
    }
    save_state(state)
    print(json.dumps({"result": {"pane": {"pane_id": pane_id}}}))
    sys.exit(0)

if group == "pane" and cmd == "close":
    if not rest:
        err("bad_args", "missing pane id")
    pane_id = rest[0]
    state["panes"].pop(pane_id, None)
    for name in [k for k, v in state["agents"].items() if v.get("pane_id") == pane_id]:
        state["agents"].pop(name, None)
    save_state(state)
    print(json.dumps({"result": {"ok": True}}))
    sys.exit(0)

if group == "notification" and cmd == "show":
    with open(notify_log, "a", encoding="utf-8") as f:
        f.write(" ".join(rest) + "\n")
    print(json.dumps({"result": {"ok": True}}))
    sys.exit(0)

err("unsupported", f"unsupported fake herdr command: {group} {cmd}")
PY
EOF
	chmod 755 "$fake_bin/herdr"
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
	mkdir -p "$scratch/bin" "$scratch/fake-bin" "$scratch/fake-herdr" "$scratch/locks"

	local binary="$scratch/bin/factory"
	(cd "$worktree" && go build -o "$binary" ./cmd/factory) || die "launch: go build ./cmd/factory failed in $worktree"
	[ -x "$binary" ] || die "launch: built binary is not executable: $binary"

	write_fake_herdr "$scratch/fake-bin" "$scratch/fake-herdr"

	local product="$scratch/product"
	local round="$scratch/round"

	env -u OTEL_EXPORTER_OTLP_HEADERS -u OTEL_EXPORTER_OTLP_COMPRESSION \
		-u OTEL_EXPORTER_OTLP_TIMEOUT -u OTEL_SERVICE_NAME -u OTEL_RESOURCE_ATTRIBUTES \
		-u FACTORY_OTEL_CAPTURE -u HERDR_PANE_ID \
		OTEL_EXPORTER_OTLP_ENDPOINT="" OTEL_SDK_DISABLED="true" \
		FACTORY_NOTIFY_SILENT=1 \
		"$binary" init --new-product "$product" --skill "$worktree" > "$scratch/init-product.out" 2>&1 \
		|| die "launch: factory init --new-product failed: $(cat "$scratch/init-product.out")"

	env -u OTEL_EXPORTER_OTLP_HEADERS -u OTEL_EXPORTER_OTLP_COMPRESSION \
		-u OTEL_EXPORTER_OTLP_TIMEOUT -u OTEL_SERVICE_NAME -u OTEL_RESOURCE_ATTRIBUTES \
		-u FACTORY_OTEL_CAPTURE -u HERDR_PANE_ID \
		OTEL_EXPORTER_OTLP_ENDPOINT="" OTEL_SDK_DISABLED="true" \
		FACTORY_NOTIFY_SILENT=1 \
		"$binary" init "$round" --product "$product" --name "$round_name" --prefix "$prefix" --skill "$worktree" > "$scratch/init-round.out" 2>&1 \
		|| die "launch: factory init round failed: $(cat "$scratch/init-round.out")"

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
		"FAKE_HERDR_DIR=$scratch/fake-herdr" \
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
		live_ver=$("$ROUND_BINARY" version 2>&1 || true)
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

	local resolved_herdr
	resolved_herdr=$(PATH="$FAKE_BIN:$PATH" command -v herdr || true)
	if [ "$resolved_herdr" != "$FAKE_BIN/herdr" ]; then
		check_fail "fake herdr is not first on PATH (resolved: ${resolved_herdr:-none})"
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
	printf 'fake_herdr=%s\n' "$resolved_herdr"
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

resolve_pane_for_actor() {
	local round=$1 prefix=$2 actor=$3
	python3 -B - "$round" "$prefix" "$actor" <<'PY'
import os, sys

round_dir, prefix, actor = sys.argv[1:4]
team_path = os.path.join(round_dir, "team.tsv")
panes_path = os.path.join(round_dir, "state", "panes.tsv")

panes = {}
if os.path.isfile(panes_path):
    with open(panes_path, encoding="utf-8") as f:
        for line in f:
            parts = line.rstrip("\r\n").split("\t")
            if len(parts) >= 2 and parts[0]:
                panes[parts[0]] = parts[1]

candidates = [actor, f"{prefix}-{actor}"]
for cand in candidates:
    if cand in panes:
        print(panes[cand])
        sys.exit(0)

if os.path.isfile(team_path):
    matches = []
    with open(team_path, encoding="utf-8") as f:
        for line in f:
            raw = line.rstrip("\r\n")
            if not raw or raw.startswith("#"):
                continue
            parts = raw.split("\t")
            if len(parts) >= 2 and parts[1].strip() == actor:
                name = parts[0].strip()
                if name in panes:
                    matches.append(panes[name])
    if len(matches) == 1:
        print(matches[0])
        sys.exit(0)

sys.stderr.write(f"verify-factory: no recorded pane in state/panes.tsv for actor '{actor}'\n")
sys.exit(1)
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

	local pane_id=""
	if [ -n "$as_actor" ] && [ "$as_actor" != "assistant" ]; then
		pane_id=$(resolve_pane_for_actor "$ROUND" "$PREFIX" "$as_actor") || exit 1
	fi

	local base_path=$PATH
	if [ "$allow_loopback" -eq 1 ]; then
		local effective_otel=""
		if [ "${OTEL_EXPORTER_OTLP_ENDPOINT+x}" = "x" ]; then
			effective_otel=$OTEL_EXPORTER_OTLP_ENDPOINT
		else
			effective_otel=$(read_factory_env_setting "$ROUND/factory.env" "OTEL_EXPORTER_OTLP_ENDPOINT")
		fi
		validate_loopback_endpoint "$effective_otel"
		(
			cd "$ROUND" || exit 1
			unset OTEL_SDK_DISABLED
			export PATH="$FAKE_BIN:$base_path"
			export VERIFY_FAKE_HERDR_DIR="$FAKE_HERDR_DIR"
			export HERDR_ENV=1
			export HERDR_WORKSPACE_ID="ws-verify"
			export FACTORY_NOTIFY_SILENT=1
			export FACTORY_LOW_DISK_GB=0
			export FACTORY_LOCK_STALE_MIN=0
			export SCRATCH WORKTREE ROUND PRODUCT PREFIX ROUND_NAME FAKE_HERDR_DIR BINARY ROUND_BINARY
			if [ -n "$pane_id" ]; then
				export HERDR_PANE_ID="$pane_id"
			else
				unset HERDR_PANE_ID
			fi
			"$@"
		)
	else
		(
			cd "$ROUND" || exit 1
			unset OTEL_EXPORTER_OTLP_HEADERS OTEL_EXPORTER_OTLP_COMPRESSION \
				OTEL_EXPORTER_OTLP_TIMEOUT OTEL_SERVICE_NAME OTEL_RESOURCE_ATTRIBUTES \
				FACTORY_OTEL_CAPTURE
			export OTEL_EXPORTER_OTLP_ENDPOINT=""
			export OTEL_SDK_DISABLED="true"
			export PATH="$FAKE_BIN:$base_path"
			export VERIFY_FAKE_HERDR_DIR="$FAKE_HERDR_DIR"
			export HERDR_ENV=1
			export HERDR_WORKSPACE_ID="ws-verify"
			export FACTORY_NOTIFY_SILENT=1
			export FACTORY_LOW_DISK_GB=0
			export FACTORY_LOCK_STALE_MIN=0
			export SCRATCH WORKTREE ROUND PRODUCT PREFIX ROUND_NAME FAKE_HERDR_DIR BINARY ROUND_BINARY
			if [ -n "$pane_id" ]; then
				export HERDR_PANE_ID="$pane_id"
			else
				unset HERDR_PANE_ID
			fi
			"$@"
		)
	fi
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

stop_scratch_fake_herdr() {
	local needle=$1
	local pids pid
	pids=$(python3 -B - "$needle" <<'PY'
import os, subprocess, sys
needle = sys.argv[1]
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
    if needle in parts[1]:
        print(pid)
PY
)
	for pid in $pids; do
		stop_recorded_pid "$pid" "fake-herdr" "$needle"
	done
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
	local fake_bin="$abs_scratch/fake-bin"
	local fake_herdr="$abs_scratch/fake-herdr"

	local serve_pid="" daemon_pid=""
	if [ -f "$round/state/serve.pid" ]; then
		serve_pid=$(tr -d ' \t\r\n' < "$round/state/serve.pid")
	fi
	if [ -f "$round/state/telemetry/daemon.pid" ]; then
		daemon_pid=$(tr -d ' \t\r\n' < "$round/state/telemetry/daemon.pid")
	fi

	local base_path=$PATH
	if [ -x "$round/bin/factory" ]; then
		(
			unset OTEL_EXPORTER_OTLP_HEADERS OTEL_EXPORTER_OTLP_COMPRESSION \
				OTEL_EXPORTER_OTLP_TIMEOUT OTEL_SERVICE_NAME OTEL_RESOURCE_ATTRIBUTES \
				FACTORY_OTEL_CAPTURE HERDR_PANE_ID
			export OTEL_EXPORTER_OTLP_ENDPOINT=""
			export OTEL_SDK_DISABLED="true"
			export PATH="$fake_bin:$base_path"
			export VERIFY_FAKE_HERDR_DIR="$fake_herdr"
			export HERDR_ENV=1
			export FACTORY_NOTIFY_SILENT=1
			"$round/bin/factory" serve --stop --factory "$round" >/dev/null 2>&1 || true
			"$round/bin/factory" telemetry stop --factory "$round" >/dev/null 2>&1 || true
		)
	fi

	stop_recorded_pid "$serve_pid" "serve" "$round/bin/factory"
	stop_recorded_pid "$daemon_pid" "telemetry-daemon" "$round/bin/factory"
	stop_scratch_fake_herdr "$fake_herdr"

	# Confirm no surviving process still runs the scratch binary or fake herdr.
	local survivors
	survivors=$(python3 -B - "$abs_scratch/round/bin/factory" "$abs_scratch/fake-herdr" <<'PY'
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

	# Assert dry-run created no panes or serve process and did not start agents.
	[ ! -e "$ROUND/state/panes.tsv" ] || die "drive(round-lifecycle): dry-run created state/panes.tsv"
	[ ! -e "$ROUND/state/serve.pid" ] || die "drive(round-lifecycle): dry-run created state/serve.pid"
	if [ -f "$FAKE_HERDR_DIR/calls.log" ] && grep -Eq '^herdr (tab create|agent start)' "$FAKE_HERDR_DIR/calls.log"; then
		die "drive(round-lifecycle): dry-run invoked tab create or agent start in fake herdr"
	fi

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
		die "drive(round-lifecycle): expected ${PREFIX}-reviewer to appear as off with pane - after remove"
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
	cp "$FAKE_HERDR_DIR/calls.log" "$evidence/fake-herdr-calls.log"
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
	cp "$FAKE_HERDR_DIR/prompts.log" "$evidence/fake-herdr-prompts.log"
	cp "$FAKE_HERDR_DIR/calls.log" "$evidence/fake-herdr-calls.log"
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
			"$SCRIPT_PATH" cleanup --scratch "$SESSION_SCRATCH" --evidence "${SESSION_EVIDENCE:-}" >/dev/null 2>&1 || true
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
			export VERIFY_HELPER="$SCRIPT_PATH"
			export SCRATCH WORKTREE ROUND PRODUCT PREFIX ROUND_NAME FAKE_BIN FAKE_HERDR_DIR BINARY ROUND_BINARY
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
