#!/usr/bin/env bash
# servers.test.sh — bin/factory view is ready without asking a resolver for the name of
# its address. On the macOS runners of CI a reverse lookup took 35 seconds before a local
# HTTP server answered.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"
new_factory

# A stand-in for the resolver, in every Python process that has this folder in PYTHONPATH: it
# writes down that it was asked, and answers at once.
mkdir -p "$SCRATCH/resolver"
cat > "$SCRATCH/resolver/sitecustomize.py" <<'EOF'
import os
import socket


def getfqdn(name=""):
    with open(os.environ["RESOLVER_ASKED"], "a") as handle:
        handle.write("getfqdn %s\n" % name)
    return name


socket.getfqdn = getfqdn
EOF
export RESOLVER_ASKED="$SCRATCH/asked"
: > "$RESOLVER_ASKED"
asked() { tr '\n' ';' < "$RESOLVER_ASKED"; }

# The contrast: the stand-in is in force, so an empty file below means that nobody asked.
PYTHONPATH="$SCRATCH/resolver" python3 -B -c 'import socket; socket.getfqdn("127.0.0.1")'
expect_eq "contrast: the stand-in for the resolver writes down who asks" "$(asked)" "getfqdn 127.0.0.1;"

: > "$RESOLVER_ASKED"
env -u HERDR_ENV PYTHONPATH="$SCRATCH/resolver" "$F/bin/factory" view --port 0 > "$SCRATCH/view.out" 2>&1 &
view_pid=$!; BG_PIDS="$BG_PIDS $view_pid"
n=0
while ! grep -q '^view: http://127\.0\.0\.1:' "$SCRATCH/view.out" 2> /dev/null; do
  n=$((n + 1))
  if [ "$n" -gt 200 ] || ! kill -0 "$view_pid" 2> /dev/null; then break; fi
  sleep 0.05
done
expect_grep "bin/factory view starts" '^view: http://127\.0\.0\.1:[0-9]+/' "$SCRATCH/view.out"
expect_eq "and asks no resolver for the name of its address" "$(asked)" ""

finish
