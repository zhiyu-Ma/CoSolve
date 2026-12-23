"""Rehearse one or two upgrades with a shared history in a disposable container."""
from __future__ import annotations
import argparse
from http.cookiejar import CookieJar
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import socket
import subprocess as sp
import sys
from tempfile import TemporaryDirectory
import time
from urllib import request, error
from contextlib import contextmanager


def git(repo, *args, stdout=sp.PIPE):
    result=sp.run(['git','-C',str(repo),'-c','core.hooksPath='+os.devnull,*map(str,args)],
                  stdout=stdout,check=True,env=dict(os.environ,GIT_CONFIG_GLOBAL=os.devnull,
                  GIT_CONFIG_NOSYSTEM='1',GIT_NO_REPLACE_OBJECTS='1'))
    return result.stdout.decode().strip() if result.stdout is not None else ''


def rehearsal(vault, base, selected, image, via=None, check_review=False):
    revisions=[base,selected] if via is None else [base,via,selected]
    for revision in revisions:
        if not re.fullmatch('[0-9a-f]{40}|[0-9a-f]{64}',revision):
            raise SystemExit('Use full Git object ids')
    if not re.fullmatch(r'[a-zA-Z0-9][a-zA-Z0-9:._/@-]*',image):
        raise SystemExit('Invalid image')
    ref='refs/results/'+selected
    if git(vault,'rev-parse','--verify',ref+'^{commit}')!=selected or len(set(revisions))!=len(revisions):
        raise SystemExit('Expected a new archived result')
    # Only the last result needs its own ref in this vault. Its bundle must
    # contain the entire ordered history, including an optional first upgrade.
    for before,after in zip(revisions,revisions[1:]):
        git(vault,'merge-base','--is-ancestor',before,after)
    # Mount only the trusted harness. Never mount the application database,
    # working repository, developer credentials or Docker socket.
    script=Path(__file__).resolve()
    cmd=['docker','run','--rm','--pull=never','--network=none','--cap-drop=ALL',
         '--security-opt=no-new-privileges','--pids-limit=256','--memory=2g','--cpus=2',
         '--mount',f'type=bind,src={script},dst=/selfhost.py,readonly']
    if check_review:
        browser=script.with_name('review-change.mjs')
        cmd.extend(['--mount',f'type=bind,src={browser},dst=/review-change.mjs,readonly'])
    cmd.extend(['-i',image,'timeout','-k','10s','20m','python3','-u','/selfhost.py','--container',*revisions])
    with sp.Popen(cmd,stdin=sp.PIPE) as proc:
        try:
            git(vault,'bundle','create','-',ref,stdout=proc.stdin)
        finally:
            proc.stdin.close()
        if proc.wait():
            raise SystemExit('Rehearsal failed')


def build(source, output, revision):
    if git(source,'rev-parse','HEAD')!=revision:
        raise RuntimeError('Unexpected source revision')
    print('Building from',revision)
    for cmd in [['npm','ci','--offline','--ignore-scripts','--no-audit','--no-fund'],
                ['npm','run','build'],
                ['go','build','-buildvcs=false','-ldflags','-X main.version='+revision[:12],'-o',str(output),'.']]:
        sp.run(cmd,cwd=source,check=True,env=dict(os.environ,GOPROXY='off'))


def run_inside(base, *steps):
    if not __debug__ or Path(__file__)!=Path('/selfhost.py') or not Path('/.dockerenv').exists():
        raise SystemExit('Internal test runs only inside the disposable container')
    ref='refs/results/'+steps[-1]
    with TemporaryDirectory(prefix='cosolve-cycle-') as tmp:
        d=Path(tmp)
        bundle=d/'selected.bundle'
        with bundle.open('wb') as f:
            shutil.copyfileobj(sys.stdin.buffer,f)
        seed=d/'base'
        seed.mkdir()
        git(seed,'init','-q','-b','main')
        git(seed,'fetch','-q',bundle,ref)
        git(seed,'checkout','-q',base)
        baseline=d/'baseline'
        build(seed,baseline,base)
        repo=d/'trial.git'
        repo.mkdir()
        git(repo,'init','--bare','-q','-b','main')
        git(repo,'fetch','-q',seed,base+':refs/heads/main')
        head=lambda:git(repo,'rev-parse','refs/heads/main')
        cfg=d/'test.json'
        cfg.write_text(json.dumps({'targets':{'trial':dict(project=1,repo=str(repo),branch='refs/heads/main')}}))
        os.environ['COLLAB_CONFIG']=str(cfg)
        data=d/'state'
        pw=secrets.token_urlsafe()
        sp.run([baseline,'-data',data,'-user','test'],input=pw+'\n',text=True,check=True)
        with socket.socket() as sock:
            sock.bind(('127.0.0.1',0))
            addr='127.0.0.1:'+str(sock.getsockname()[1])
        client=request.build_opener(request.ProxyHandler({}),request.HTTPCookieProcessor(CookieJar()))
        def api(op,**params):
            req=request.Request('http://'+addr+'/api/'+op,data=json.dumps(params).encode(),headers={'Content-Type':'application/json'})
            try:
                with client.open(req,timeout=45) as r:
                    return json.load(r)
            except error.HTTPError as exc:
                raise RuntimeError(exc.read().decode()) from None
        def state():
            return api('state')
        def act(action,issue=0,**kw):
            version=next((r['version'] for r in state().get('issues',[]) if r['id']==issue),0)
            result=api('do',project=1,issue=issue,command=secrets.token_hex(),action=action,version=version,reason='独立系统回归',**kw)
            print(action,issue,'branch',head())
            return result
        @contextmanager
        def service(binary,revision):
            proc=sp.Popen([binary,'-data',data,'-listen',addr])
            try:
                for _ in range(100):
                    try:
                        with client.open('http://'+addr+'/health',timeout=2) as health:
                            assert json.load(health)['version']==revision[:12]
                        break
                    except OSError:
                        time.sleep(.1)
                else:
                    raise RuntimeError('service did not start')
                api('login',user='test',password=pw)
                assert state()['version']==revision[:12]
                yield
            finally:
                proc.terminate()
                proc.wait(timeout=15)

        binary=baseline
        history=[]
        for n,running in enumerate((base,*steps)):
            with service(binary,running):
                if n==0:
                    api('do',action='project',name='CoSolve isolated test',command=secrets.token_hex())
                    env=act('register',ref='trial')['environment']
                    root=act('goal',person=1,title='从成果构建下一版',criteria='保留历史并从新版本创建副本')['issue']
                s=state()
                assert head()==running
                assert [(o['artifact_id'],o['expected_old'],o['stage']) for o in s.get('applications') or []]==[
                    (artifact,old,'applied') for artifact,old,_ in history]
                assert [(r['artifact'],r['oid']) for r in s.get('snapshots') or []]==[
                    (artifact,oid) for artifact,_,oid in history]
                workdir=data/'work'
                before=set(workdir.glob('*'))
                issue=act('child',root,person=1,title=f'第 {n+1} 轮开发',criteria='从实际公共分支开始工作')['issue']
                original=act('workspace',issue,mode='write',environment=env)
                work,=set(workdir.iterdir())-before
                assert original['base']==running==git(work,'rev-parse','HEAD')
                assert git(work,'remote')=='' and git(work,'status','--porcelain')==''
                if n:
                    print('PASS independent transition',history[-1][1],'->',running,
                          'history preserved, next workspace at selected revision')
                if n==len(steps):
                    break
                selected=steps[n]
                # Keep future revisions out of this round's result import.
                git(work,'fetch','-q',seed,selected)
                git(work,'merge','-q','--ff-only','FETCH_HEAD')
                assert git(work,'rev-parse','HEAD')==selected
                result=act('save_note',issue,key='code',kind='artifact',git=1,evidence=selected,body='演练提交')
                act('resolve',issue)
                act('adopt',issue,request=result['request'])
                assert head()==running
                grant=act('grant',root,operation='apply',resource='refs/heads/main',environment=env)['grant']
                assert head()==running
                out=act('apply',root,artifact=result['note'],grant=grant,environment=env,expected=running)
                assert out['stage']=='applied' and head()==selected
                assert state()['version']==running[:12]
                print('PASS branch updated while service still runs',running[:12])
                history.append((result['note'],running,selected))
            binary=d/f'candidate-{n}'
            checkout=d/f'next-{n}'
            git(d,'clone','--no-local','-q',repo,checkout)
            build(checkout,binary,selected)
        if Path('/review-change.mjs').is_file():
            # Switch versions on this disposable database only. The browser
            # stays on the same review while the original binary takes over.
            sp.run(['node','/review-change.mjs',addr,data,binary,baseline,steps[-1],base],
                   cwd=checkout,input=pw,text=True,check=True,timeout=120)
            assert head()==steps[-1]


if __name__=='__main__':
    if sys.argv[1:2]==['--container']:
        run_inside(*sys.argv[2:])
    else:
        p=argparse.ArgumentParser()
        p.add_argument('--vault',type=Path,required=True)
        p.add_argument('--base',required=True)
        p.add_argument('--via',help='Apply and boot this intermediate commit before the selected result')
        p.add_argument('--check-review',action='store_true',help='Keep the review page open across a service change')
        p.add_argument('--selected',required=True)
        p.add_argument('--image',default='cosolve-dev:local')
        opts=p.parse_args()
        rehearsal(opts.vault,opts.base,opts.selected,opts.image,opts.via,opts.check_review)
