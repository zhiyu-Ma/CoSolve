"""Docker lifecycle test. Run in an isolated installation with Docker.
The external protocol peer is deterministic and unauthenticated to model vendors.
The service, Docker engine, MCP, and SIGKILL are real.
"""
from concurrent.futures import ThreadPoolExecutor
from contextlib import closing
import json, os, socket, secrets, sqlite3, subprocess as sp, sys, time
from pathlib import Path
from tempfile import TemporaryDirectory
from urllib import request as http, error
from http.cookiejar import CookieJar

peer='''#!/usr/bin/python3
import sys,os,json,time,urllib.request
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
base=Path('/opt/codex')
def fail(typ,val,tb):
    import traceback
    traceback.print_exception(typ,val,tb)
    time.sleep(20)
sys.excepthook=fail
if (base/'delay').exists():time.sleep(100)
for line in sys.stdin:
    r=json.loads(line)
    if 'id' not in r:continue
    print(json.dumps(dict(id=r['id'],result=dict(thread=dict(id='controlled')))),flush=True)
    if r['method']=='turn/start':
        def tool(name,**data):
            payload=dict(jsonrpc='2.0',method='tools/call',id=1,params=dict(name=name,arguments=data))
            headers={'Authorization':'Bearer '+os.environ['COSOLVE_TOKEN'],'Content-Type':'application/json'}
            response=json.load(urllib.request.urlopen(urllib.request.Request((base/'url').read_text(),data=json.dumps(payload).encode(),headers=headers)))
            assert not response['result']['isError']
            return json.loads(response['result']['content'][0]['text'])
        def review(topic):
            state=tool('get_issue')
            return state['issues'][0][topic]
        s=tool('get_issue')
        with ThreadPoolExecutor(max_workers=2) as pool:
            reviews=list(pool.map(review,['scope','criteria']))
        if not s['subscriptions']:
            tool('subscribe',issue=1,command='external',source='external',ref='qa',event_kind='ready',mode='wake',once=0,version=s['issues'][0]['version'])
        state=tool('get_issue')
        assert state['grants']==s['grants'] and len(state['issues'])==len(s['issues'])==1
        tool('report_progress',issue=1,command='review',reason='Two internal checks completed '+str(reviews),version=state['issues'][0]['version'])
        if (base/'stay').exists():time.sleep(100)
        print(json.dumps(dict(method='turn/completed',params=dict(turn=dict(status='completed')))),flush=True)
        break
'''
def run(*args):
    return sp.check_output(args,text=True).strip()
def wait(fn):
    for _ in range(300):
        if fn():return
        time.sleep(.1)
    raise TimeoutError(str(fn))
def call(route,**kw):
    req=http.Request(url+'/api/'+route,headers={'Content-Type':'application/json'},data=json.dumps(kw).encode())
    return json.load(web.open(req,timeout=10))
def act(op,**kw):
    return call('do',project=1,command=secrets.token_hex(10),action=op,reason='controlled wake',**kw)
def state():return call('state')
def wake(_):
    return act('external',ref='qa',event_kind='ready')['event']
def boot(cut=False):
    global proc
    env=dict(os.environ,COLLAB_CONFIG=str(d/'test.json'))
    if cut:env.update(DOCKER_HOST='unix:///tmp/unavailable-for-test.sock')
    proc=sp.Popen(args,env=env)
    for _ in range(150):
        try:
            print(json.load(http.urlopen(url+'/health')))
            call('login',user='qa',password=pw)
            return
        except OSError:time.sleep(.15)
    raise TimeoutError
def kill():
    proc.kill()
    proc.wait()
def phase():return state()['runs'][-1]['phase']
def names():
    # The connection context manager ends the transaction but leaves the file
    # open. Windows cannot clean up the test database while it has a reader.
    with closing(sqlite3.connect(d/'db'/'collab.db')) as db:
        return [r[0] for r in db.execute('select runtime_ref from run')]
def present():
    return [name for name in names() if run('docker','ps','-a','--filter','name=^/'+name+'$','--format','{{.Names}}')==name]
def check(expected):
    assert phase()==expected
    try:act('start',issue=1,version=state()['issues'][0]['version'])
    except error.HTTPError as e:assert e.code==409
    else:raise AssertionError('duplicate reservation')
    print('restart',expected,'start denied',present())
def reported():
    data=state()
    return bool([e for e in data['events'] if e['run_id']==data['runs'][-1]['id'] and e['kind']=='report_progress'])
with TemporaryDirectory() as tmp:
    d=Path(tmp)
    bundle=d/'peer'
    (bundle/'bin').mkdir(parents=True)
    cli=bundle/'bin'/'codex'
    cli.write_text(peer, encoding='utf-8', newline='\n')
    cli.chmod(0o755)
    with socket.socket() as sock:
        sock.bind(('',0))
        port=sock.getsockname()[1]
    url=f'http://127.0.0.1:{port}'
    host=os.environ.get('MCP_HOST','host.docker.internal')
    endpoint=f'http://{host}:{port}/mcp'
    (bundle/'url').write_text(endpoint)
    (d/'test.json').write_text(json.dumps(dict(profiles={'qa':dict(image='node:24-bookworm',bundle=str(bundle))},mcp=endpoint)))
    pw=secrets.token_urlsafe()
    web=http.build_opener(http.HTTPCookieProcessor(CookieJar()))
    bind='127.0.0.1' if os.name=='nt' else '0.0.0.0'
    args=[sys.argv[1],'-data',d/'db','-listen',f'{bind}:{port}']
    sp.run(args+['-user','qa'],input=pw.encode(),check=True)
    boot()
    try:
        act('project',name='qa')
        act('agent',name='controlled',ref='qa')
        act('goal',person=2,title='bounded work',criteria='no public writes',scope='test only')
        original=state()
        act('start',issue=1,version=original['issues'][0]['version'])
        wait(lambda:phase() in ['exited','failed'])
        print('first run',state()['runs'])
        assert reported() and phase()=='exited'
        after=state()
        for k in ['members','grants']:assert after[k]==original[k]
        assert len(after['issues'])==1 and after['issues'][0]['owner_id']==2
        print('PASS A03 two parallel internal reviewers, same instance, issues=1, owner=2, grants=0')
        (bundle/'delay').touch()
        with ThreadPoolExecutor(max_workers=2) as pool:
            events=list(pool.map(wake,[1,2]))
        wait(lambda:len(names())==2 and len(present())==1)
        print('wakes',events,'active',present(),phase())
        assert phase()=='starting'
        kill()
        boot(True)
        check('unknown')
        kill()
        (bundle/'delay').unlink()
        (bundle/'stay').touch()
        boot()
        wait(lambda:len(names())==3 and phase()=='running' and reported())
        assert len(present())==1
        act('stop',issue=1,version=state()['issues'][0]['version'])
        kill()
        boot(True)
        check('stopping')
        kill()
        boot()
        wait(lambda:phase()=='exited')
        print('timeline',[(r['id'],r['phase'],r['exit_reason']) for r in state()['runs']])
        assert not present() and all(e in [r['event_id'] for r in state()['deliveries']] for e in events)
        print('PASS B09 simultaneous wakes, actual containers, two interrupted phases, both events retained')
        cfg=json.loads((d/'test.json').read_text())
        cfg['profiles']['missing']=dict(image='node:24-bookworm',bundle=str(d/'absent'))
        (d/'test.json').write_text(json.dumps(cfg))
        act('agent',name='Missing bundle',ref='missing')
        act('assign',issue=1,version=state()['issues'][0]['version'],person=3)
        act('start',issue=1,version=state()['issues'][0]['version'])
        wait(lambda:phase()=='failed')
        restored=state()['issues'][0]
        print('first launch failed',state()['runs'][-1],'restored',restored)
        assert restored['owner_id']==2 and restored['owner_epoch']==3 and not present()
        print('PASS B05 first launch failed, restored previous owner at a new epoch')
    finally:
        if proc.poll() is None:kill()
        for name in present():
            if run('docker','inspect','--format','{{index .Config.Labels "cosolve.run"}}',name)==name:
                run('docker','rm','-f',name)

