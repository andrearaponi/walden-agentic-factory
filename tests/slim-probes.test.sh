#!/usr/bin/env bash
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd -P)
python3 -B "$here/slim-review-input/probes.py"
