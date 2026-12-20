import json
import sys
from pathlib import Path


def save(path, values, reject):
    try:
        if reject:
            raise OSError('injected rejection before mutation')
        path.write_text(json.dumps(values))
        return True
    except OSError:
        return False


if __name__ == '__main__':
    mode, store = sys.argv[1:3]
    path = Path(store)
    if mode == 'reload':
        print(json.dumps(json.loads(path.read_text()) if path.exists() else []))
    else:
        config = json.loads(Path(sys.argv[3]).read_text())
        values = ['tea']
        warning = False
        try:
            success = save(path, values, sys.argv[4] == 'reject')
            if config['warning_repair'] and not success:
                warning = True
        except OSError:
            warning = True  # unreachable: the adapter caught the write error
        ack = 'saved' if success or not config['ack_repair'] else 'memory only'
        print(json.dumps({'ack': ack, 'warning': warning, 'current': values}))
