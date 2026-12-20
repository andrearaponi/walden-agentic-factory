#!/usr/bin/env bash
# Unit-check the actual wrapper's EXIT cleanup, without building or starting services.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd -P)
python3 -B - "$here/slim-review.test.sh" <<'PY'
import os
import subprocess
import sys
import tempfile
from pathlib import Path
source = Path(sys.argv[1]).read_text()
assert 'trap cleanup_test_root EXIT' in source
function = source.split('cleanup_test_root() {\n', 1)[1].split('\ntrap cleanup_test_root EXIT', 1)[0]
function = 'cleanup_test_root() {\n' + function
with tempfile.TemporaryDirectory(prefix='slim-cleanup-') as tmp:
    base = Path(tmp)
    for explicit in [False, True]:
        for status in [0, 1]:
            root = base / ('root-%s-%s' % (explicit, status)); root.mkdir()
            evidence = base / ('retained-%s' % status) if explicit else root / 'evidence'
            evidence.mkdir(); (evidence / 'record').write_text('evidence')
            env = dict(os.environ, ROOT=str(root), EVIDENCE=str(evidence))
            if explicit: env['SLIM_REVIEW_EVIDENCE'] = str(evidence)
            else: env.pop('SLIM_REVIEW_EVIDENCE', None)
            script = function + '\nroot=$ROOT; evidence=$EVIDENCE\ntrap cleanup_test_root EXIT\nexit ' + str(status)
            result = subprocess.run(['bash', '-e', '-c', script], env=env, text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
            assert result.returncode == status, result.stdout
            assert not root.exists(), result.stdout
            if explicit: assert (evidence/'record').read_text() == 'evidence'
    # A session with uncleaned scratch still owns it. Never erase its service state.
    root = base/'uncleaned'; (root/'scratch').mkdir(parents=True)
    env = dict(os.environ, ROOT=str(root), EVIDENCE=str(root/'evidence'))
    result = subprocess.run(['bash', '-e', '-c', function+'\nroot=$ROOT; evidence=$EVIDENCE\ntrap cleanup_test_root EXIT\nexit 1'], env=env)
    assert result.returncode == 1 and (root/'scratch').exists()
print('PASS slim-review wrapper cleanup: default, retained, failure and service ownership')
PY
