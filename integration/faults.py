"""Black-box Linux tests against the unpacked service. No real model or user repo.
A controlled CLI simulates Docker lifecycle; all Git operations are real.
"""
from pathlib import Path
import os, subprocess as sp, signal, json, sys, secrets, time, socket, shutil
from tempfile import TemporaryDirectory
import urllib.request as http
from urllib.error import HTTPError
from http.cookiejar import CookieJar

client=http.build_opener(http.HTTPCookieProcessor(CookieJar()))
pw=secrets.token_urlsafe()
def post(route,params,agent=None):
    headers={'Content-Type':'application/json'}
    if agent:
        headers['Authorization']='Bearer '+agent
    with client.open(http.Request(url+route,data=json.dumps(params).encode(),headers=headers),timeout=15) as r:
        return json.load(r)
def state():
    return post('/api/state',{})
def issue(i):
    return next(r for r in state()['issues'] if r['id']==i)
def command(op,i=0,**args):
    return dict(command=secrets.token_hex(8),issue=i,project=1,version=issue(i)['version'] if i else 0,reason='核对验收结果')|args|{'action':op}
def act(op,i=0,**args):
    result=post('/api/do',command(op,i,**args))
    print('human',op,i,result)
    return result
def tool(auth,op,i,**args):
    params=command(op,i,**args)
    params.pop('action')
    params.pop('project')
    result=post('/mcp',dict(jsonrpc='2.0',id=1,method='tools/call',params=dict(name=op,arguments=params)),auth)['result']
    body=json.loads(result['content'][0]['text'])
    print('MCP',op,i,body)
    return body
def reject(fn,code=409):
    try: fn()
    except HTTPError as e:
        assert e.code==code
        print('rejected',code)
        return
    raise AssertionError('expected rejection')
def wait(fn):
    for _ in range(240):
        if fn():return
        time.sleep(.1)
    raise TimeoutError(fn)
def login(name):
    time.sleep(.15)
    post('/api/login',dict(user=name,password=pw))
def start():
    global proc
    proc=sp.Popen(cmd,env=env)
    for _ in range(100):
        try:
            print(json.load(http.urlopen(url+'/health')))
            login('lead')
            return
        except OSError:
            time.sleep(.1)
    raise TimeoutError('startup')
def crash():
    proc.kill()
    proc.wait()
def git(folder,*args):
    return sp.check_output(['git','-C',folder,*args],text=True).strip()
def commit(folder,body):
    (folder/'code.txt').write_text(body)
    git(folder,'add','code.txt')
    git(folder,'-c','user.name=QA','-c','user.email=qa@example.invalid','commit','-m',body)
    return git(folder,'rev-parse','HEAD')
def head():
    return git(repo,'rev-parse','main')
def apply_crash(phase,expected,artifact,grant):
    (d/'interrupt').write_text(phase)
    try:
        act('apply',1,artifact=artifact,grant=grant,expected=expected)
    except (ConnectionError,OSError):
        pass
    assert proc.wait(timeout=5)==-signal.SIGKILL
    wait(lambda:(d/'killed').exists())
    (d/'killed').unlink()
    start()
    result=state()['applications'][-1]
    print('recovered',phase,'actual',head(),result)
    return result['stage']
def queued_artifact(folder,body):
    # Configure the fixture before save_note. The scheduler may run immediately.
    oid=commit(folder,body)
    (d/'expected-code').write_text(body)
    (d/'check-mode').write_text('wait')
    (d/'checked-archive').unlink(missing_ok=True)
    note=act('save_note',1,kind='artifact',git=1,key='code',body=body,evidence=oid)
    assert note['check']=='queued'
    wait(lambda:((d/'checked-archive').exists() and (d/'present').exists()) or checks(note,oid))
    assert not checks(note,oid), 'controlled check finished before release: '+oid
    reject(lambda:act('adopt',1,request=note['request']))
    assert not checks(note,oid)
    return note,oid

def checks(note,oid):
    results=[json.loads(e['result']) for e in state()['events'] if e['kind']=='verify_finished']
    return [r for r in results if r['artifact']==note['note'] and r['oid']==oid]

def review_cases(note,commit_id,base):
    """Real service crashes, real archive stream, controlled Docker lifecycle."""
    payload=command('verify_result',1,artifact=note['note'],request=note['request'],oid=commit_id)
    def launch():
        return post('/api/do',payload)
    def retry():
        payload['command']=secrets.token_hex(10)
        return launch()
    def unchanged():
        s=state()
        assert head()==base and not s['selections'] and not s['applications'] and not s['grants']
        assert next(r for r in s['requests'] if r['id']==note['request'])['stage']=='open'
    assert state()['environments'][0]['can_check']
    reject(launch)
    unchanged()
    crash()
    snapshot=Path(__file__).resolve().parents[1]/'deploy/snapshot.py'
    result=sp.run([sys.executable,snapshot,'backup',d/'data',d/'unfinished'],capture_output=True)
    assert result.returncode and b'unconfirmed independent check' in result.stderr
    start()
    assert not (d/'present').exists()
    interrupted=checks(note,commit_id)
    assert len(interrupted)==1 and interrupted[0]['stage']=='interrupted'
    for count,mode,stage in [(2,'fail','failed'),(3,'ok','passed')]:
        (d/'check-mode').write_text(mode)
        attempt=retry()
        assert launch()==attempt
        wait(lambda:len(checks(note,commit_id))==count)
        last=checks(note,commit_id)[-1]
        assert last['check']==attempt['event'] and last['stage']==stage
        assert last['oid']==commit_id and last['artifact']==note['note']
        assert 'controlled '+mode in last['log']
        unchanged()
    print('PASS sealed review: duplicate, crash, blocked unfinished backup, restart, failed check and retry, unchanged branch and decision')
def git_cases():
    act('project',name='临时工程')
    act('member',name='peer')
    act('goal',title='根问题',criteria='公共分支复测',person=1)
    act('register',ref='test')
    act('workspace',1,environment=1,mode='write')
    folder=next((d/'data'/'work').iterdir())
    first=head()
    note,new=queued_artifact(folder,'first change')
    review_cases(note,new,first)
    act('adopt',1,request=note['request'])
    grant=act('grant',1,environment=1,operation='apply',resource='refs/heads/main')['grant']
    stale=command('apply',1,artifact=note['note'],grant=grant,expected=first)
    invite=act('assign',1,person=2)
    login('peer')
    act('accept',1,request=invite['request'])
    login('lead')
    reject(lambda:post('/api/do',stale))
    reject(lambda:act('apply',1,artifact=note['note'],grant=grant,expected=first))
    assert head()==first and not state()['applications']
    print('PASS B14 stale owner and stale version refused, no queued application, public head',first)
    act('assign',1,person=1)
    assert apply_crash('after',first,note['note'],grant)=='applied' and head()==new
    note,second=queued_artifact(folder,'second change')
    (d/'release-check').touch()
    wait(lambda:checks(note,second))
    completed=checks(note,second)
    assert len(completed)==1 and completed[0]['stage']=='passed', completed
    assert head()==new and len(state()['applications'])==1
    print('PASS second revision required its own successful automatic review')
    act('adopt',1,request=note['request'])
    assert apply_crash('before',new,note['note'],grant)=='unknown' and head()==new
    reject(lambda:act('apply',1,artifact=note['note'],grant=grant,expected=new))
    assert head()==new
    print('PASS B15 real SIGKILL around Git update-ref')
def agent_cases():
    act('agent',ref='controlled',name='controlled')
    act('child',1,title='运行测试',criteria='验收',person=3)
    (d/'boot').touch()
    act('start',2)
    wait(lambda:(d/'present').exists())
    assert state()['runs'][-1]['phase']=='starting'
    crash()
    (d/'boot').unlink()
    (d/'hold').touch()
    start()
    reject(lambda:act('start',2))
    assert state()['runs'][-1]['phase']=='unknown'
    print('B09 unconfirmed startup retained')
    (d/'hold').unlink()
    # Reconciliation triggers one supplement after an unreported exit.
    wait(lambda:state()['runs'][-1]['phase']=='running')
    key=(d/'key').read_text()
    assert len(state()['runs'])==2
    tool(key,'report_progress',2)
    original=state()
    assert isinstance(tool(key,'save_note',1,key='overview',kind='overview',body='wrong'),str)
    # An owner by Web or MCP can append to their own overview, never another owner's.
    reject(lambda:act('save_note',2,key='overview',kind='overview',body='wrong'))
    saved=tool(key,'save_note',2,key='overview',kind='overview',body='共享判断',evidence='R-21')
    assert saved['revision']==act('save_note',1,key='overview',kind='overview',body='共享判断',evidence='R-21')['revision']==1
    values=[(row['body'],row['evidence_ref']) for row in state()['notes'] if row['kind']=='overview']
    assert values==[('共享判断','R-21')]*2
    print('PASS B16 owner and non-owner parity for Web and MCP on overview v1')
    invitation=tool(key,'child',2,title='交给人验证',criteria='确认实际结果',person=2)
    assert issue(3)['owner_id'] is None
    login('peer')
    act('reject',3,request=invitation['request'])
    login('lead')
    invite=tool(key,'assign',3,person=2)
    login('peer')
    act('accept',3,request=invite['request'])
    assert issue(3)['owner_id']==2
    login('lead')
    wait(lambda:any(r['receiver_id']==2 and r['event_id']>invitation['event'] for r in state()['deliveries']))
    print('PASS A02 Agent invitation, rejection and second acceptance')
    for mode in ['notify','wake']:
        tool(key,'subscribe',2,source='external',ref='lab',event_kind=mode,mode=mode)
        params=command('external',ref='lab',event_kind=mode)
        res=post('/api/do',params)
        assert post('/api/do',params)==res
    time.sleep(2)
    assert len(state()['runs'])==2
    assert len([r for r in state()['deliveries'] if r['event_id']>=res['event']-2 and r['receiver_id']==2])==2
    (d/'done').touch()
    wait(lambda:len(state()['runs'])==3 and state()['runs'][-1]['phase']=='running')
    reject(lambda:tool(key,'report_progress',2),401)
    key=(d/'key').read_text()
    for item in [r for r in state()['deliveries'] if r['receiver_id']==2 and r['event_id']>=res['event']-2]:
        tool(key,'receive',2,event=item['event_id'])
        assert not next(r for r in state()['deliveries'] if r['event_id']==item['event_id'])['handled_at']
        tool(key,'handle',2,event=item['event_id'])
    tool(key,'report_progress',2)
    print('PASS B10 deferred wake, no duplicate, receipt and handling separate')
    invite=act('assign',2,person=2)
    login('peer')
    reject(lambda:act('accept',2,request=invite['request']))
    assert issue(2)['owner_id']==3
    login('lead')
    (d/'hold').touch()
    act('stop',2)
    crash()
    start()
    reject(lambda:act('start',2))
    assert state()['runs'][-1]['phase']=='stopping'
    reject(lambda:tool(key,'resolve',2),401)
    (d/'hold').unlink()
    wait(lambda:state()['runs'][-1]['phase']=='exited')
    login('peer')
    act('accept',2,request=invite['request'])
    assert issue(2)['owner_id']==2 and issue(2)['owner_epoch']==2
    print('PASS B05/B09 stopping reservation retained until confirmation, previous key rejected')
def collaboration_cases():
    login('peer')
    act('depend',2,provider=3)
    act('subscribe',2,source='issue',provider=3,event_kind='send_feedback',mode='notify')
    params=command('send_feedback',2,origin=3)
    event=post('/api/do',params)['event']
    assert post('/api/do',params)['event']==event
    wait(lambda:any(d['event_id']==event for d in state()['deliveries']))
    assert len([d for d in state()['deliveries'] if d['event_id']==event])==1
    assert state()['deps'] and any(s['source_kind']=='issue' and s['disabled_at'] for s in state()['subscriptions'])
    act('unlink',2,provider=3)
    assert not state()['deps'] and any(s['source_kind']=='external' for s in state()['subscriptions'])
    print('PASS B07 duplicate horizontal feedback, single delivery, independent subscriptions retained')
    login('lead')
    before=state()
    act('report_progress',1,reason='汇总内部评审和验证建议，继续由我负责')
    after=state()
    assert before['members']==after['members'] and before['grants']==after['grants']
    assert [(i['id'],i['owner_id']) for i in before['issues']]==[(i['id'],i['owner_id']) for i in after['issues']]
    print('A03 assistance report leaves roster, issue owners and grant set unchanged',len(after['issues']),len(after['grants']))
    act('settings',seconds=3)
    goal=act('goal',title='检查上报',criteria='定时反馈',person=1)['issue']
    def pending(kind):
        return next((r for r in state()['requests'] if r['kind']==kind and r['issue_id']==goal and r['stage']=='open'),None)
    wait(lambda:pending('reminder'))
    act('report_progress',goal)
    assert not pending('reminder')
    wait(lambda:pending('escalation'))
    req=pending('escalation')
    assert req['recipient_id']==1
    act('evaluate',goal,request=req['id'])
    act('resolve',goal)
    act('evaluate',goal,request=pending('evaluation')['id'])
    print('PASS A10 root reminder, escalation and evaluation completed by designated human')
    act('pause',2)
    act('resume',2)
    login('peer')
    act('save_note',2,key='overview',kind='overview',body='复核历史证据',evidence='R-72')
    login('lead')
    act('terminate',2)
    assert any(n['evidence_ref']=='R-72' for n in state()['notes'])
    act('send_feedback',2,reason='另一目标复核了原始证据')
    reject(lambda:act('save_note',2,key='overview',kind='overview',body='不能改写'))
    print('PASS A12 terminated source still visible, feedback allowed, edit denied')
def wake_cases():
    login('lead')
    act('settings',seconds=3600)
    source=act('goal',title='反馈来源',criteria='复测',person=1)['issue']
    i=act('child',source,title='接收方',criteria='只处理已订阅的事件',person=3)['issue']
    def running():
        return state()['runs'][-1]['phase']=='running'
    def finish():
        key=(d/'key').read_text()
        tool(key,'report_progress',i,reason='等待横向反馈')
        (d/'done').touch()
        wait(lambda:state()['runs'][-1]['phase']=='exited')
    def send():
        return act('send_feedback',i,origin=source,reason='对照组复测完成')['event']
    def delivered(e,mode):
        return any(r['event_id']==e and r['receiver_id']==i and r['mode']==mode for r in state()['deliveries'])
    act('start',i)
    wait(running)
    key=(d/'key').read_text()
    tool(key,'depend',i,provider=source)
    tool(key,'subscribe',i,source='issue',provider=source,event_kind='send_feedback',mode='notify')
    finish()
    count=len(state()['runs'])
    event=send()
    wait(lambda:delivered(event,'notify'))
    assert len(state()['runs'])==count
    act('start',i)
    wait(running)
    key=(d/'key').read_text()
    tool(key,'subscribe',i,source='issue',provider=source,event_kind='send_feedback',mode='wake',once=0)
    finish()
    event=send()
    wait(running)
    assert delivered(event,'wake') and len(state()['runs'])==count+2
    event=send()
    wait(lambda:delivered(event,'wake'))
    assert len(state()['runs'])==count+2
    tool((d/'key').read_text(),'handle',i,event=event)
    finish()
    print('PASS A08 same feedback, notify persisted, wake starts only one')
    act('pause',i)
    event=send()
    wait(lambda:delivered(event,'wake'))
    act('resume',i)
    time.sleep(2)
    assert len(state()['runs'])==count+2
    assert not any(r['issue_id']==i and r['kind']=='reminder' for r in state()['requests'])
    print('PASS A09 waiting wakes, pause retains subscription without replay on resume')
    g=act('grant',source,environment=1,resource='refs/heads/main',operation='apply',delegate=1,until=int(time.time())+3600)['grant']
    reject(lambda:act('grant',i,environment=1,resource='refs/heads/main',operation='apply',grant=g,until=int(time.time())+7200))
    reject(lambda:act('grant',i,environment=1,resource='other',operation='read',grant=g))
    print('PASS B11 no extended term or broader scope')
with TemporaryDirectory() as tmp:
    d=Path(tmp)
    with socket.socket() as sock:
        sock.bind(('127.0.0.1',0))
        url='http://127.0.0.1:'+str(sock.getsockname()[1])
    cli=Path(sys.argv[1]).resolve()
    repo=d/'target.git'
    sp.run(['git','init','--bare','-b','main',repo],check=True)
    seed=d/'seed'
    sp.run(['git','init','-b','main',seed],check=True)
    commit(seed,'base')
    git(seed,'push',str(repo),'main')
    (d/'git').write_text("""#!/bin/sh
for arg in "$@"; do
 if [ "$arg" = update-ref ] && [ -f "$QA/interrupt" ]; then
   if [ "$(cat "$QA/interrupt")" = after ]; then /usr/bin/git "$@" || exit 2; fi
   rm "$QA/interrupt"
   kill -KILL "$PPID"
   touch "$QA/killed"
   exit 1
 fi
done
exec /usr/bin/git "$@"
""")
    (d/'docker').write_text("""#!/usr/bin/env python3
import sys,os,pathlib,time,json
p=pathlib.Path(os.environ['QA'])
flag=p/'present'
if sys.argv[1]=='ps':
    if (p/'hold').exists():sys.exit(1)
    if flag.exists():print(flag.read_text()+' '+flag.read_text())
elif sys.argv[1]=='rm':
    flag.unlink(missing_ok=True)
elif '--network=none' in sys.argv:
    import tarfile
    assert '--mount' not in sys.argv and '--pull=never' in sys.argv
    assert '--cap-drop=ALL' in sys.argv and 'cosolve-check all' in sys.argv[-1]
    assert 'COSOLVE_TOKEN' not in sys.argv and 'CODEX_HOME' not in sys.argv
    expected=(p/'expected-code').read_bytes()
    with tarfile.open(fileobj=sys.stdin.buffer,mode='r|') as data:
        assert any(f.name=='code.txt' and data.extractfile(f).read()==expected for f in data)
    mode=(p/'check-mode').read_text()
    if mode=='wait':
        flag.write_text(sys.argv[sys.argv.index('--name')+1])
        (p/'checked-archive').touch()
        for _ in range(600):
            if not flag.exists():break
            if (p/'release-check').exists():
                flag.unlink()
                sys.exit(0)
            time.sleep(.05)
        sys.exit(1)
    print('controlled '+mode)
    sys.exit(0 if mode=='ok' else 1)
else:
    flag.write_text(sys.argv[sys.argv.index('--name')+1])
    (p/'key').write_text(os.environ['COSOLVE_TOKEN'])
    while flag.exists() and (p/'boot').exists():time.sleep(.05)
    for raw in sys.stdin:
        req=json.loads(raw)
        if 'id' not in req:continue
        print(json.dumps(dict(id=req['id'],result={'thread':{'id':'controlled'}})),flush=True)
        if req['method']=='turn/start':
            while flag.exists() and not (p/'done').exists():time.sleep(.05)
            (p/'done').unlink(missing_ok=True)
            print(json.dumps({'method':'turn/completed','params':{'turn':{'status':'completed'}}}),flush=True)
            break
""")
    for name in ['git','docker']:(d/name).chmod(0o700)
    config=d/'config.json'
    config.write_text(json.dumps(dict(targets={'test':dict(project=1,repo=str(repo),branch='refs/heads/main',checkImage='sha256:'+'a'*64)},profiles={'controlled':dict(image='fake')},mcp=url+'/mcp')))
    env=dict(os.environ,QA=str(d),PATH=str(d)+':'+os.environ['PATH'],COLLAB_CONFIG=str(config))
    cmd=[cli,'-data',d/'data','-listen',url[7:]]
    for user in ['lead','peer']:
        sp.run(cmd+['-user',user],input=pw.encode(),env=env,check=True)
    start()
    try:
        git_cases()
        agent_cases()
        collaboration_cases()
        wake_cases()
    finally:
        (d/'present').unlink(missing_ok=True)
        if proc.poll() is None:proc.terminate()
        proc.wait()
