#!/usr/bin/env python3
"""Scratch hc connect. Never run argv or open the endpoint in HC_SOCKET."""
import fcntl
import hashlib
import json
import os
from pathlib import Path
import select
import sys
import time
import uuid


ROOT = Path(__file__).resolve().parent.parent / 'fake-core'
METHODS = ('hello', 'terminal.list', 'terminal.get', 'terminal.run', 'terminal.read',
           'terminal.send', 'terminal.kill', 'terminal.rm', 'events.subscribe')


class Failure(Exception):
    pass


def reply(**fields):
    text = json.dumps(dict(jsonrpc='2.0', **fields))
    if 'channel' in fields.get('result', {}) and (ROOT / 'hold.partial').exists():
        # Complete the reply only after the test releases its line delimiter.
        print(text, end='', flush=True)
        barrier('partial')
        text = ''
    print(text, flush=True)


def append(path, record):
    with path.open('a', encoding='utf-8') as out:
        out.write(json.dumps(record) + '\n')


def matches(labels, wanted):
    return all(labels.get(k) == v for k, v in wanted.items())


def apply(state, method, p):
    terminals = state['terminals']
    wanted = p.get('labels', {})
    if method == 'hello':
        return dict(generation=1, version='0.1.23', framed=False, methods=METHODS,
                    features=[], core=dict(id=state['id'], name='fixture'))
    if method in ('terminal.list', 'events.subscribe'):
        rows = [t for t in terminals.values() if matches(t['labels'], wanted)]
        if method == 'events.subscribe':
            return dict(seq=state['seq'], terminals=rows, channel=None)
        live = [t for t in rows if p.get('all') or t['state'] == 'live']
        return dict(terminals=live, machines=[], hidden_finished=len(rows)-len(live))

    def emit(kind, data):
        state['seq'] += 1
        event = dict(seq=state['seq'], terminal=addr, type=kind, data=data)
        append(ROOT / 'events.jsonl', dict(labels=t['labels'], event=event))

    def status(word):
        data = dict(status=dict(state=word) if word else None, records={},
                    reported=True, status_ms=now)
        t.update(data)
        emit('status', data)

    now = time.time_ns() // 1_000_000
    if method == 'terminal.run':
        if any(t['name'] == p['name'] and t['state'] == 'live' for t in terminals.values()):
            raise Failure('name_taken')
        state['next'] += 1
        number = state['next']
        addr = 't' + str(number)
        # Only the executable, never command arguments, environment, or input text.
        t = dict(address=addr, name=p['name'], labels=wanted, argv=p['argv'][:1],
                 cwd=p['cwd'], pid=10000+number, created_ms=now, state='live',
                 keep=False, parent=None, notify=False, screen='exact', cols=100,
                 rows=40, reported=False, turn=0, records={}, status=None)
        terminals[addr] = t
        emit('created', t)
        result = dict(t)
        initial = ROOT / 'initial-status'
        status(initial.read_text().strip() if initial.exists() else 'idle')
        return result

    addr = p.get('terminal')
    t = terminals.get(addr)
    if t is None:
        raise Failure('not_found')
    if method == 'terminal.get':
        return t
    if method == 'terminal.read':
        return dict(text='fixture screen', how='screen', complete=True)
    if method == 'terminal.rm':
        if t['state'] == 'live':
            raise Failure('live')
        del terminals[addr]
        emit('removed', {})
        return dict(removed=addr)
    if method == 'terminal.kill':
        if t['state'] == 'live':
            status(None)
            data = dict(reason='killed', finished_ms=now, exit_code=None, signal=None)
            t.update(data, state='finished')
            emit('finished', data)
        return t
    if method == 'terminal.send':
        if t['state'] != 'live':
            raise Failure('finished')
        word = (t['status'] or {}).get('state')
        if word == 'blocked':
            raise Failure('blocked')
        if 'if' in p and word != p['if']:
            raise Failure('status_mismatch')
        work = not p['text'].startswith('/')
        result = dict(status=word, started=work, turn=t['turn'])
        if work:
            status('working')
            status('done')
            t['turn'] += 1
            emit('turn', dict(turn=t['turn'], state='done'))
        return result
    raise Failure('method_not_found')


def request(method, params):
    # A subscription takes its initial snapshot under the same lock as a run.
    with (ROOT / 'lock').open('a') as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        path = ROOT / 'state.json'
        state = json.loads(path.read_text()) if path.exists() else dict(
            id=uuid.uuid4().hex, seq=0, next=0, terminals={})
        call = dict(pid=os.getpid(), method=method, seq=state['seq'])
        if method.startswith('terminal.'):
            call['address'] = params.get('terminal')
        if method == 'terminal.send':
            call['digest'] = hashlib.sha256(params['text'].encode()).hexdigest()
            call['conditional'] = params.get('if')
            call['literal'] = 'caller' not in params and not params.get('force')
        if method == 'events.subscribe':
            call['team'] = 'factory.round' in params.get('labels', {})
            call['identity'] = any(os.environ.get(k) for k in
                                   ('HC_TERMINAL_ID', 'HC_TERMINAL_SOCKET', 'FACTORY_LAUNCH_ID'))
        append(ROOT / 'calls.jsonl', call)
        if call.get('team'):
            tmp = ROOT / 'watch.tmp'
            tmp.write_text(str(os.getpid()))
            tmp.replace(ROOT / 'watch.pid')
        fault = ROOT / ('fail.' + method)
        if fault.exists():
            raise Failure(fault.read_text().strip() or 'unavailable')
        result = apply(state, method, params)
        tmp = ROOT / 'state.tmp'
        tmp.write_text(json.dumps(state))
        tmp.replace(path)
        return result


def barrier(name):
    # Test drivers release a held reply or notification by removing its hold file.
    hold = ROOT / ('hold.' + name)
    if hold.exists():
        ready = ROOT / ('waiting.' + name)
        ready.touch()
        try:
            while hold.exists():
                if select.select([sys.stdin], [], [], 0.01)[0]:
                    # No pipelined requests. Do not outlive a dead driver.
                    return
        finally:
            ready.unlink(missing_ok=True)


def backpressure(seq):
    # Fill the bounded handoff chain and the output pipe while the board
    # loop is held. EAGAIN, not a delay, tells the test to send its signal.
    fd = sys.stdout.fileno()
    beat = json.dumps(dict(jsonrpc='2.0', method='heartbeat', params=dict(seq=seq)))
    line = (beat + '\n').encode()
    os.set_blocking(fd, False)
    try:
        while True:
            try:
                os.write(fd, line)
            except BlockingIOError:
                barrier('pressure')
                return
    finally:
        os.set_blocking(fd, True)


def follow(seq, labels):
    beat = time.monotonic() + 15
    with (ROOT / 'events.jsonl').open('a+') as stream:
        stream.seek(0)
        while not (ROOT / 'fail-stream').exists():
            barrier('events')
            if 'factory.round' in labels:
                barrier('team-events')
                if (ROOT / 'hold.pressure').exists():
                    backpressure(seq)
            with (ROOT / 'lock').open('a') as lock:
                fcntl.flock(lock, fcntl.LOCK_SH)
                batch = stream.readlines()
            for line in batch:
                row = json.loads(line)
                event = row['event']
                if event['seq'] > seq:
                    seq = event['seq']
                    if matches(row['labels'], labels):
                        reply(method='event', params=event)
            if time.monotonic() >= beat:
                reply(method='heartbeat', params=dict(seq=seq))
                beat = time.monotonic() + 15
            if select.select([sys.stdin], [], [], 0.02)[0]:
                return


def main():
    if sys.argv[1:] != ['connect'] or not ROOT.is_dir() or os.environ.get('HC_SOCKET') != str(ROOT / 'endpoint'):
        sys.exit('fake hc: expected isolated connect')
    os.umask(0o077)
    pid = ROOT / ('client.' + str(os.getpid()))
    pid.touch()
    try:
        for line in sys.stdin:
            msg = json.loads(line)
            method = msg['method']
            params = msg.get('params', {})
            try:
                if method not in METHODS or 'on' in params:
                    raise Failure('invalid_params')
                if method == 'terminal.run':
                    target = ROOT / 'pause-name'
                    if target.exists() and params['name'] == target.read_text().strip():
                        barrier('before-run')
                result = request(method, params)
            except Failure as e:
                reply(id=msg['id'], error=dict(code=-32000, message='fixture refusal', data=dict(kind=str(e))))
                continue
            barrier(method)
            reply(id=msg['id'], result=result)
            if method == 'events.subscribe':
                follow(result['seq'], params.get('labels', {}))
                return
    finally:
        pid.unlink(missing_ok=True)


if __name__ == '__main__':
    main()
