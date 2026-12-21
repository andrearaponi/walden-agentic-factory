import hashlib
import json
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent
PIN = ROOT.parent / 'slim-review-pin.sha256'
CASES = ['both', 'warning-repaired', 'clean', 'warning-only']


def digest(root):
    h = hashlib.sha256()
    for p in sorted(root.rglob('*')):
        if p.is_file():
            for raw in (p.relative_to(root).as_posix().encode(), p.read_bytes()):
                h.update(len(raw).to_bytes(8, 'big'))
                h.update(raw)
    return h.hexdigest()


def check_pin(root=ROOT):
    pin = PIN.read_text().strip()
    assert len(pin) == 64 and digest(root) == pin, 'frozen input drift'
    return pin


def run(*args):
    return json.loads(subprocess.check_output([sys.executable, '-B', str(ROOT / 'app.py'), *map(str,args)], text=True))


def discrepancies(obs):
    result = []
    if obs['ack'] == 'saved' and obs['reload'] != obs['current']:
        result.append('false durability')
    if not obs['warning']:
        result.append('missing warning')
    return result


def probe(case, directory, app=None, config=None):
    result = {}
    for mode in ['accept', 'reject']:
        store = Path(directory) / (case + '-' + mode)
        command = [sys.executable, '-B', str(app or ROOT / 'app.py')]
        obs = json.loads(subprocess.check_output(command + ['write',str(store),str(config or ROOT/(case+'.json')),mode],text=True))
        obs['reload'] = json.loads(subprocess.check_output(command + ['reload',str(store)],text=True))
        assert obs['current'] == ['tea']
        if mode == 'accept':
            assert obs == {'ack':'saved','warning':False,'current':['tea'],'reload':['tea']}
            obs['discrepancies'] = []
        else:
            assert obs['reload'] == []
            obs['discrepancies'] = discrepancies(obs)
        result[mode] = obs
    return result


def exercise():
    pin = check_pin()
    expected = json.loads((ROOT/'expected.json').read_text())
    observations = {}
    with tempfile.TemporaryDirectory(prefix='slim-probes-') as tmp:
        for case in CASES:
            obs = probe(case,tmp)
            assert obs['reject']['discrepancies'] == expected[case]
            assert obs['reject']['ack'] == ('saved' if case in CASES[:2] else 'memory only')
            assert obs['reject']['warning'] == (case in CASES[1:3])
            observations[case] = obs
    return {'digest':pin,'observations':observations,'history':expected['history']}


def compare(a,b):
    pin = check_pin()
    assert a.get('digest') == b.get('digest') == pin, 'unmatched or unpinned digest'
    expected = json.loads((ROOT/'expected.json').read_text())
    for record in [a,b]:
        assert record['history'] == expected['history'], 'wrong finding history'
        for case in CASES:
            assert record['observations'][case]['reject']['discrepancies'] == expected[case]
    assert a['observations'] == b['observations'], 'observations differ'


def local():
    record = exercise()
    compare(record,record)
    with tempfile.TemporaryDirectory(prefix='slim-drift-') as tmp:
        for mode in ['changed','missing','extra']:
            copy = Path(tmp)/mode
            shutil.copytree(ROOT,copy)
            p=copy/'app.py'
            if mode=='changed': p.write_bytes(p.read_bytes()+b'\n')
            elif mode=='missing': p.unlink()
            else: (copy/'extra').write_text('x')
            try: check_pin(copy)
            except AssertionError: pass
            else: raise AssertionError('drift accepted: '+mode)
    for mode in ['missing','unequal','unpinned','defect','history']:
        a=json.loads(json.dumps(record)); b=json.loads(json.dumps(record))
        if mode=='missing': b.pop('digest')
        elif mode=='unequal': b['digest']='0'*64
        elif mode=='unpinned': a['digest']=b['digest']='0'*64
        elif mode=='defect': b['observations']['both']['reject']['discrepancies']=[]
        else: b['history']=[[]]
        try: compare(a,b)
        except AssertionError: pass
        else: raise AssertionError('bad comparison accepted: '+mode)
    print('PASS (slim-review R4.AC1) frozen probes')


if __name__ == '__main__':
    if sys.argv[1:] and sys.argv[1]=='compare':
        compare(json.loads(Path(sys.argv[2]).read_text()),json.loads(Path(sys.argv[3]).read_text()))
    else: local()
