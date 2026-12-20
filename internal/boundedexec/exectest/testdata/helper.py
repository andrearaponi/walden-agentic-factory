"""Gated foreground command and separately releasable pipe holders."""
import fcntl
import os
from pathlib import Path
import signal
import sys
import threading
import time

os.chdir(os.environ['PROBE_DIR'])
scenario = os.environ['PROBE_CASE']


def ready(role):
    signal.alarm(60)
    lock = open(role + '.lock', 'w')
    fcntl.flock(lock, fcntl.LOCK_EX)
    tmp = Path(role + '.tmp')
    tmp.write_text(str(os.getpid()))
    tmp.rename(role)
    return lock


def hold(role, streams):
    for fd in streams:
        os.fstat(fd)  # inherited and still open, including discarded stdout
    lock = ready(role)
    while not Path('release').exists():
        if Path('ping').exists():
            for fd in streams:
                os.fstat(fd)
            Path(role + '.pong').touch()
        time.sleep(.005)
    os._exit(0)


if sys.argv[1:] == ['control']:
    hold('control', [])

if os.environ.get('PROBE_RECEIPT'):
    with open(os.environ['PROBE_RECEIPT'], 'a') as receipt:
        print('call', *sys.argv[1:], sep='|', file=receipt)

interrupt = scenario in ('timeout', 'cancel')
if interrupt and os.fork() == 0:
    os.setsid()
    hold('escaped', [1, 2])
if os.fork() == 0:
    if interrupt:
        hold('child', [1, 2])
    keep = 1 if scenario.startswith('stdout') else 2
    os.close(3 - keep)
    hold('child', [keep])


def write(fd, data):
    while data:
        data = data[os.write(fd, data):]


if interrupt:
    write(1, b'partial output')
    write(2, b'partial error')
lock = ready('direct')
while not Path('exit').exists():
    if interrupt:
        write(1, b'x' * 1024)
        write(2, b'y' * 1024)
    time.sleep(.002)

if scenario.startswith('prefix'):
    _, size, status = scenario.split('-')
    extra = b'!' if size == '65537' else b''
    output = b'a' * 65535 + b'z' + extra
    if sys.argv[1] == 'telemetry':
        output *= 16
    thread = threading.Thread(target=write, args=(1, output))
    thread.start()
    write(2, b'b' * 65531 + b'\nlast' + extra)
    thread.join()
os._exit(int(scenario[-1]))
