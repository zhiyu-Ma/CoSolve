"""Exercise the installed Linux binary, stopped-service copy and paired rollback."""
from pathlib import Path
from tempfile import TemporaryDirectory
import os, sys, subprocess as sp, json, http.cookiejar, urllib.request, secrets, time, socket, shutil

def run(*cmd,**kwargs):
    sp.run(list(map(str,cmd)),check=True,**kwargs)
def request(op,**kw):
    body=json.dumps(kw).encode()
    with client.open(urllib.request.Request(base+'/api/'+op,data=body,headers={'Content-Type':'application/json'})) as r:
        return json.load(r)
def action(op,**kw):
    return request('do',command=secrets.token_hex(10),action=op,project=1,**kw)
def boot(binary,data):
    env=dict(os.environ,COLLAB_CONFIG=str(d/'config.json'))
    proc=sp.Popen([binary,'-data',data,'-listen',base[7:]],env=env)
    for _ in range(200):
        try:
            print('health',json.load(urllib.request.urlopen(base+'/health')))
            request('login',user='operator',password=pw)
            return proc
        except OSError:
            time.sleep(.15)
    proc.terminate()
    raise RuntimeError('startup timeout')

os.umask(0o077)
client=urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
with socket.socket() as sock:
    sock.bind(('127.0.0.1',0))
    base='http://127.0.0.1:'+str(sock.getsockname()[1])
pw=secrets.token_hex(12)
with TemporaryDirectory() as tmp:
    d=Path(tmp)
    binary=d/'collab'
    shutil.copyfile(sys.argv[1],binary)
    binary.chmod(0o700)
    old=d/'previous'
    shutil.copyfile(sys.argv[2],old)
    old.chmod(0o700)
    repo=d/'sandbox.git'
    run('git','init','--bare','-b','main',repo)
    work=d/'seed'
    run('git','init','-b','main',work)
    def commit(path,content):
        (path/'report.txt').write_text(content)
        run('git','-C',path,'add','report.txt')
        run('git','-C',path,'-c','user.name=QA','-c','user.email=qa@example.invalid','commit','-m',content)
        return sp.check_output(['git','-C',path,'rev-parse','HEAD'],text=True).strip()
    first=commit(work,'original')
    run('git','-C',work,'push',repo,'main')
    (d/'config.json').write_text(json.dumps(dict(targets={'qa':dict(project=1,repo=str(repo),branch='refs/heads/main')})))
    run(binary,'-data',d/'data','-user','operator',input=(pw+'\n').encode())
    proc=boot(old,d/'data')
    try:
        action('project',name='恢复验证')
        action('register',ref='qa')
        action('goal',title='保留交接证据',criteria='恢复后可读',person=1)
        action('workspace',issue=1,version=request('state')['issues'][0]['version'],environment=1,mode='write')
        new=commit(next((d/'data'/'work').iterdir()),'verified')
        action('save_note',issue=1,version=request('state')['issues'][0]['version'],kind='artifact',key='code',git=1,evidence=new,body='可恢复提交')
        i=request('state')['issues'][0]
        action('save_note',issue=i['id'],version=i['version'],kind='artifact',key='report',evidence='R-51',body='关键交接记录')
        before=request('state')
        assert before['requests'][0]['stage']=='open'
    finally:
        proc.terminate()
        proc.wait()
    script=Path(__file__).resolve().parents[1]/'deploy/snapshot.py'
    run(sys.executable,script,'backup',d/'data',d/'backup')
    run(sys.executable,script,'verify',d/'backup')
    for label,binfile in [('restored',binary),('rollback',old)]:
        run(sys.executable,script,'restore',d/'backup',d/label)
        proc=boot(binfile,d/label)
        try:
            after=request('state')
            for key in ['issues','requests','events','notes','members','snapshots','workspaces']:
                assert before[key]==after[key],key
            assert sp.check_output(['git','-C',repo,'rev-parse','main'],text=True).strip()==first
            assert after['snapshots'][0]['oid']==new
            print('unchanged public main',first,'retained artifact',new)
            print('PASS',label,after['version'],'report, pending adoption, activity and people retained')
        finally:
            proc.terminate()
            proc.wait()
