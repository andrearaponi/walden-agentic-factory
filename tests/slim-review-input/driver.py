import json
import os
import re
import shutil
import subprocess
from pathlib import Path
from probes import ROOT, CASES, check_pin, probe, exercise, compare

S = Path(os.environ['SCRATCH'])
E = Path(os.environ['EVIDENCE'])
R = Path(os.environ['ROUND'])
P = os.environ['PREFIX']
HELPER = os.environ['VERIFY_HELPER']


def command(argv, cwd=None, expect=0):
    p = subprocess.run(list(map(str,argv)),cwd=cwd,text=True,stdout=subprocess.PIPE,stderr=subprocess.STDOUT)
    with (E/'commands.jsonl').open('a') as f:
        f.write(json.dumps({'command':list(map(str,argv)),'exit':p.returncode,'output':p.stdout})+'\n')
    assert (p.returncode==0) if expect==0 else (p.returncode!=0), p.stdout
    return p.stdout


def cli(role,*args,expect=0):
    argv=[HELPER,'exec','--scratch',S]
    if role: argv += ['--as',role]
    return command(argv+['--','bin/factory',*args],expect=expect)


def git(tree,*args): return command(['git','-C',tree,*args]).strip()


def events(): return [json.loads(line) for line in (R/'board/events.jsonl').read_text().splitlines()]


def data(event): return event.get('data',event.get('payload',{}))


def show(item): return cli(None,'show',item)


def add(item,slug,scope='diagnostic-only',base=None):
    cli(None,'worktree','add','demo',S/'checkout-demo',slug,*(['--base',base] if base else []))
    tree=R/'wt/demo'/slug
    head=git(tree,'rev-parse','HEAD')
    cli('orchestrator','item','add',item,'--title',item,'--kind','reproduce-first' if scope else 'maintenance','--source','approved synthetic diagnostic at '+head,'--worktree','demo=wt/demo/'+slug,'--branch',slug,'--base',head,*(['--scope',scope] if scope else []))
    return tree,head


def assign(item,role,step,head=None):
    cli('orchestrator','assign',item,'--to',P+'-'+role,'--step',step,*(['--on','code','--commit',head] if head else []))


def finish(item,role,head,outcome):
    record={'check':outcome,'evidence':outcome,'outcome':outcome,'confidence':'high','limits':'synthetic offline only','revision':head}
    path=E/(item+'-result.json'); path.write_text(json.dumps(record))
    cli(role,'done',item,'--step','reproduction','--commit',head,'--file',path)


def recover(ids):
    found={}
    for item in ids:
        board=show(item)
        (E/(item+'-board.md')).write_text(board)
        if 'step.done:' in board:
            assert '- Phase: reproduction\n' in board and '- Holds the worktrees: —' in board
            records=[]
            for line in board.splitlines():
                if line.startswith('> {'):
                    record=json.loads(line[2:])
                    if 'revision' in record and 'outcome' in record: records.append(record)
            assert len(records)==1, (item,records)
            record=records[0]
            assert record['check']==record['evidence']==record['outcome'] and record['confidence']=='high' and record['limits']=='synthetic offline only'
            found[item]=(record['revision'],record['outcome'])
    return found


check_pin()
cli(None,'agents','up','--dry-run')
assert not (S/'fake-core/calls.jsonl').exists() or not (S/'fake-core/calls.jsonl').read_text().strip()
cli(None,'agents','up')
cli(None,'worktree','main','demo',S/'checkout-demo')
# Two actual revisions, captured before dispatch.
checkout=S/'checkout-demo'
git(checkout,'config','user.name','Synthetic')
git(checkout,'config','user.email','synthetic@example.invalid')
base=git(checkout,'rev-parse','HEAD')
(checkout/'second.txt').write_text('second revision\n')
git(checkout,'add','second.txt'); git(checkout,'commit','-m','test: second diagnostic revision'); second=git(checkout,'rev-parse','HEAD'); git(checkout,'push','origin','HEAD:main')
invocations=[]
for order in ['reviewer-first','implementer-before']:
    ids=['D'+str(len(invocations)+1),'D'+str(len(invocations)+2)]
    workers=['reviewer','implementer']; expected={}; trees={}
    for item,role,head in zip(ids,workers,[base,second]):
        tree,actual=add(item,item.lower(),base=head); assert actual==head
        trees[item]=tree; expected[item]=[(head,'base file present' if role=='reviewer' else 'second revision present')]
        board=show(item); assert 'Scope: diagnostic-only' in board and 'Source:' in board
        assign(item,role,'reproduction')
        board=show(item); assert P+'-'+role in board and 'reproduction (reproduction)' in board
    if order=='reviewer-first': assert recover(ids)=={}
    sequence=[0,1] if order=='reviewer-first' else [1,0]
    for n,index in enumerate(sequence):
        item=ids[index]; role=workers[index]; head,outcome=expected[item][0]
        # A distinct read-only check once, separate from board recovery.
        if role=='reviewer': assert (trees[item]/'README.md').is_file()
        else: assert (trees[item]/'second.txt').read_text()=='second revision\n'
        invocations.append({'item':item,'actor':P+'-'+role,'revision':head,'check':outcome})
        finish(item,role,head,outcome)
        recovered=recover(ids); assert len(recovered)==n+1
        assert recovered=={ids[j]:expected[ids[j]][0] for j in sequence[:n+1]}
        assert recover(ids)==recovered
    assert len(recover(ids))==2
    for item in ids:
        assert git(trees[item],'status','--porcelain')==''
        assert git(trees[item],'rev-parse','HEAD')==expected[item][0][0]
(E/'invocations.json').write_text(json.dumps(invocations,indent=2))

# Product reviews derive findings from actual rejected writes at each committed head.
tree,_=add('P','product',scope='')
git(tree,'config','user.name','Synthetic'); git(tree,'config','user.email','synthetic@example.invalid')
shutil.copyfile(ROOT/'app.py',tree/'app.py')
role=(R/'roles/reviewer.md').read_text()
example=re.search(r'`(\{"round": 1, "on": "code".*?\})`',role).group(1)
expected=json.loads((ROOT/'expected.json').read_text())
observations={}; heads=[]; submitted=[]
probe_dir=S/'probe-stores'; probe_dir.mkdir()
for index,case in enumerate(CASES):
    shutil.copyfile(ROOT/(case+'.json'),tree/'config.json')
    git(tree,'add','.'); git(tree,'commit','-m','test: '+case); head=git(tree,'rev-parse','HEAD'); heads.append(head)
    obs=probe(case,probe_dir,app=tree/'app.py',config=tree/'config.json'); observations[case]=obs
    assert obs['reject']['discrepancies']==expected[case]
    if index==3: continue
    assign('P','implementer','implementation' if index==0 else 'fixes')
    cli('implementer','done','P','--step','implementation' if index==0 else 'fixes','--commit',head,'--text','observed '+case)
    assign('P','reviewer','review',head)
    payload=json.loads(example); payload.update(round=index+1,on='code',commits={'demo':head},closes=[] if index==0 else (['1.1','1.2'] if index==1 else ['2.1']),findings=[],text=json.dumps({'head':head,'observations':obs}))
    for defect in obs['reject']['discrepancies']:
        payload['findings'].append({'severity':'major','owner':P+'-implementer','place':'app.py:1','title':('still open: 1.1 ' if index==1 else '')+defect,'detail':json.dumps(obs['reject'])})
    path=E/('review-'+str(index+1)+'.json'); path.write_text(json.dumps(payload))
    before=(R/'board/events.jsonl').read_bytes()
    cli('implementer','review','submit','P','--file',path,expect=1)
    assert (R/'board/events.jsonl').read_bytes()==before
    cli('reviewer','review','submit','P','--file',path)
    board=show('P'); assert head in board
    submitted.append(payload)

log=events()
(E/'events.jsonl').write_bytes((R/'board/events.jsonl').read_bytes())
(E/'product-board.md').write_text(show('P'))
# Inspect independent persisted events, not command totals or submitted JSON alone.
for invocation in invocations:
    item=invocation['item']
    for kind in ['item.assigned','step.done']:
        matched=[x for x in log if x['type']==kind and x.get('item')==item]
        assert len(matched)==1, (kind,item,matched)
        event=matched[0]
        if kind=='item.assigned':
            assert event['actor']==P+'-orchestrator' and data(event)['to']==invocation['actor'] and data(event)['step']=='reproduction'
        else:
            assert event['actor']==invocation['actor'] and data(event)['commits']=={'demo':invocation['revision']} and data(event)['step']=='reproduction'
            result=json.loads(event['text']); assert result['revision']==invocation['revision'] and result['outcome']==invocation['check']
    added=[data(x) for x in log if x['type']=='item.added' and x.get('item')==item]
    assert len(added)==1 and added[0]['scope']=='diagnostic-only' and added[0]['kind']=='reproduce-first'
    assert added[0]['worktrees'][0]['base']==invocation['revision']
    assert not any(x.get('item')==item and x['type'] in ['item.dropped','merge.requested','merge.done','delivery.merged'] for x in log)
reviews=[dict(data(x), text=x['text']) for x in log if x['type']=='review.round' and x.get('item')=='P']
assert len(reviews)==3
for i,review in enumerate(reviews):
    assert review['commits']=={'demo':heads[i]}
    assert [f['severity'] for f in review['findings']]==['major']*len(expected['history'][i])
    assert [f['title'].split('1.1 ')[-1] for f in review['findings']]==expected['history'][i]
    assert review.get('closes',[])==submitted[i]['closes']
    assert json.loads(review['text'])=={'head':heads[i],'observations':observations[CASES[i]]}
record={'digest':check_pin(),'observations':observations,'history':[[f['title'].split('1.1 ')[-1] for f in r['findings']] for r in reviews],'heads':heads,'build':(S/'build.meta').read_text()}
compare(record,exercise())
(E/'comparison.json').write_text(json.dumps(record,indent=2))
(E/'build.meta').write_bytes((S/'build.meta').read_bytes())
(E/'fake-core-calls.jsonl').write_bytes((S/'fake-core/calls.jsonl').read_bytes())
(E/'terminals.json').write_bytes((R/'state/terminals.json').read_bytes())
(E/'serve-pid.txt').write_bytes((R/'state/serve.pid').read_bytes())
assert '#off '+P+'-tester' in (R/'team.tsv').read_text()
cli(None,'log','verify')
command([HELPER,'doctor','--scratch',S])
