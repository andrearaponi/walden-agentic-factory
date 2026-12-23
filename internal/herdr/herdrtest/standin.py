#!/usr/bin/env python3
"""A stand-in for hc over two process fakes. It never runs a real Core.

It picks a fake from the variables that select a Core as they reach it, logs
every command and every request, and carries out the steps of a person.
"""
import fcntl
import json
import os
from pathlib import Path
import subprocess
import sys

HERE = Path(__file__).resolve().parent
CONFIG = json.loads((HERE / 'standin.json').read_text())
MARKERS = ('HC_TERMINAL_ID', 'HC_TERMINAL_SOCKET', 'FACTORY_LAUNCH_ID')


def chosen():
    # One variable of the other Core is enough to reach it.
    for name, value in CONFIG['other'].items():
        if os.environ.get(name) == value:
            return 'other'
    return 'round'


CORE = chosen()
FAKE = Path(CONFIG['fakes'][CORE])
STATE = FAKE.parent.parent / 'fake-core'


def log(**fields):
    record = dict(core=CORE, args=sys.argv[1:], markers=[k for k in MARKERS if os.environ.get(k)], **fields)
    with open(CONFIG['log'], 'a', encoding='utf-8') as out:
        fcntl.flock(out, fcntl.LOCK_EX)
        out.write(json.dumps(record) + '\n')


def fake():
    env = dict(os.environ, HC_SOCKET=str(STATE / 'endpoint'))
    return subprocess.Popen([str(FAKE), 'connect'], stdin=subprocess.PIPE, env=env)


def connect():
    child = fake()
    try:
        for line in sys.stdin:
            msg = json.loads(line)
            log(method=msg.get('method'), address=(msg.get('params') or {}).get('terminal'))
            child.stdin.write(line.encode())
            child.stdin.flush()
    finally:
        child.stdin.close()
        child.wait()


def request(method, address):
    env = dict(os.environ, HC_SOCKET=str(STATE / 'endpoint'))
    line = json.dumps(dict(jsonrpc='2.0', id=1, method=method, params=dict(terminal=address)))
    done = subprocess.run([str(FAKE), 'connect'], input=line + '\n', capture_output=True, text=True, env=env, check=True)
    reply = json.loads(done.stdout.splitlines()[0])
    if 'error' in reply:
        sys.exit('hc: ' + reply['error']['data']['kind'])


def release(address):
    # The fake has no terminal.keep, so the flag is written as Core reports it.
    with (STATE / 'lock').open('a') as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        state = json.loads((STATE / 'state.json').read_text())
        terminal = state['terminals'].get(address)
        if terminal is None:
            sys.exit('hc: not_found')
        terminal['keep'] = False
        state['seq'] += 1
        event = dict(seq=state['seq'], terminal=address, type='keep', data=dict(keep=False))
        with (STATE / 'events.jsonl').open('a') as out:
            out.write(json.dumps(dict(labels=terminal['labels'], event=event)) + '\n')
        (STATE / 'state.json').write_text(json.dumps(state))


def main():
    args = sys.argv[1:]
    if args == ['connect']:
        return connect()
    log()
    if len(args) == 3 and args[:2] == ['attach', '--observe']:
        return
    if len(args) == 3 and args[0] == 'keep' and args[2] == '--off':
        return release(args[1])
    if len(args) == 2 and args[0] in ('kill', 'rm'):
        return request('terminal.' + args[0], args[1])
    sys.exit('hc stand-in: unsupported command')


if __name__ == '__main__':
    main()
