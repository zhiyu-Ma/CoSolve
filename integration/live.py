"""End-to-end acceptance. Always creates a new disposable public repository."""
import os, json, time, subprocess as sp, socket, secrets, sys
from pathlib import Path
from tempfile import TemporaryDirectory
from urllib import request, error
from http.cookiejar import CookieJar

root = Path(__file__).resolve().parents[1]
binary = Path(os.environ.get('COLLAB_BIN',root/'collab')).resolve()
profile = json.loads(Path(os.environ['COLLAB_CONFIG']).read_text(encoding='utf-8-sig'))['profiles']['test']
env = dict(os.environ, GIT_CONFIG_GLOBAL=os.devnull, PYTHONUTF8='1')
pw = secrets.token_urlsafe()
def run(*args, **kw):
    sp.run(list(map(str,args)),env=env,check=True,**kw)
def head():
    return sp.check_output(['git','-C',str(repo),'rev-parse','refs/heads/main'],env=env,text=True).strip()
def api(op,**body):
    req = request.Request(base+'/api/'+op,data=json.dumps(body).encode(),headers={'Content-Type':'application/json'})
    try:
        return json.load(client.open(req,timeout=120))
    except error.HTTPError as exc:
        raise ValueError(exc.read().decode()) from None
def state():
    return api('state')
def act(action,issue=0,**kw):
    version = next((i['version'] for i in state().get('issues',[]) if i['id']==issue),0)
    result = api('do',project=1,action=action,command=secrets.token_hex(8),issue=issue,version=version,**kw)
    print(action,issue,result, 'main',head(),flush=True)
    return result
def login(name):
    global client
    client=request.build_opener(request.HTTPCookieProcessor(CookieJar()))
    api('login',user=name,password=pw)
def demo(action):
    run(sys.executable,root/'fixture/demo.py',action,repo)
def scenario():
    login('lead')
    act('project',name='计费平台')
    act('member',name='reviewer')
    act('agent',ref='test',name='Codex')
    env_id=act('register',ref='meter')['environment']
    goal=act('goal',title='修复重复计费',criteria='公共分支上原始四项测试通过',person=1)['issue']
    child=act('child',goal,title='修复用量回放',criteria='每个租户内同一请求只统计第一次完成的 tokens，失败和未完成不计，不同租户相互独立。只改 meter.py，用标准库，保持函数签名。先运行 python3 -B -m unittest -v 复现并通过 report_progress 报告，然后修复、复测、git commit。保存交接认知和具体提交成果，显式解决并说明理由，把采用决定留给上层。',person=3)['issue']
    act('workspace',child,environment=env_id,mode='write')
    run_id=act('start',child,reason='验证并提交修复方案')['run']
    seen=set()
    for _ in range(360):
        time.sleep(2)
        s=state()
        for e in s['events']:
            if e['id'] not in seen:
                print('event',e['id'],e['run_id'],e['kind'],e['reason'],e['result'],flush=True)
                seen.add(e['id'])
        r=next(r for r in s['runs'] if r['id']==run_id)
        if r['ended_at']:
            print('exit',r)
            break
    assert r['phase']=='exited' and s['snapshots'] and head()==h0
    assert [i['state'] for i in s['issues']]==['active','resolved']
    assert any(n['kind']=='overview' for n in s['notes'])
    assert any(e['run_id']==run_id and e['kind']=='report_progress' for e in s['events'])
    snap=s['snapshots'][0]
    print('artifact',snap)
    invitation=act('assign',child,person=2,reason='独立复核交接')['request']
    login('reviewer')
    act('accept',child,request=invitation,reason='接受独立复核')
    print('handoff',state()['notes'])
    assert state()['notes']==s['notes'] and state()['snapshots']==s['snapshots']
    login('lead')
    adoption=next(r for r in state()['requests'] if r['kind']=='adoption')
    act('adopt',child,request=adoption['id'],reason='核对测试与提交差异，选定此版本')
    assert head()==h0
    params=dict(artifact=snap['artifact'],expected=h0,reason='只快进已选定修复')
    try:
        act('apply',goal,grant=0,**params)
        raise AssertionError('grant required')
    except ValueError as exc:
        print('refused',exc)
        assert '授权' in str(exc)
    assert head()==h0
    q=act('request_grant',goal,environment=env_id,operation='apply',resource='refs/heads/main',reason='写入修复')['request']
    g=act('approve_grant',goal,request=q,reason='仅限验收仓库')['grant']
    assert head()==h0
    result=act('apply',goal,grant=g,**params)
    assert result['stage']=='applied' and head()==snap['oid']
    demo('verify')
    act('resolve',goal,reason='公共分支与选定提交一致，原始测试全部通过')
    print('PASS',state()['version'],h0,head())
with TemporaryDirectory(prefix='cosolve-live-') as tmp:
    d=Path(tmp)
    repo=d/'meter.git'
    demo('init')
    h0=head()
    demo('baseline')
    with socket.socket() as sock:
        sock.bind(('',0))
        port=sock.getsockname()[1]
    base=f'http://127.0.0.1:{port}'
    cfg=d/'test.json'
    cfg.write_text(json.dumps(dict(profiles={'test':profile},mcp=f'http://host.docker.internal:{port}/mcp',targets={'meter':dict(project=1,repo=str(repo),branch='refs/heads/main')})))
    env['COLLAB_CONFIG']=str(cfg)
    args=[binary,'-data',d/'data']
    for name in ['lead','reviewer']:
        run(*args,'-user',name,input=pw+'\n',text=True)
    bind='127.0.0.1' if os.name=='nt' else '0.0.0.0'
    proc=sp.Popen([*args,'-listen',f'{bind}:{port}'],env=env)
    try:
        for _ in range(100):
            try:
                print(json.load(request.urlopen(base+'/health')))
                break
            except OSError:
                time.sleep(.2)
        scenario()
    finally:
        proc.terminate()
        proc.wait()
