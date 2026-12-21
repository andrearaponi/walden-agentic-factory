#!/usr/bin/env bash
# Called only by verify-factory.sh session, which supplies the isolated environment.
set -euo pipefail
python3 -B "$(dirname "$0")/benchmark.py" drive
