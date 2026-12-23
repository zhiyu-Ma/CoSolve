"""Provision a dedicated CoSolve project and local bare repository. Never apply code."""
import argparse
import getpass
import json
import os
from pathlib import Path
import subprocess as sp
import sys
import tempfile
import uuid
from http.cookiejar import CookieJar
from urllib import request, error


def command(*args):
    return sp.check_output(args,text=True,env=dict(os.environ,GIT_CONFIG_GLOBAL=os.devnull,
                           GIT_CONFIG_NOSYSTEM='1',GIT_NO_REPLACE_OBJECTS='1')).strip()


def git(repo,*args):
    return command('git','-C',str(repo),'-c','core.hooksPath='+os.devnull,*args)


class Client:
    def __init__(self,port,user,password):
        self.base='http://127.0.0.1:'+str(port)
        self.http=request.build_opener(request.ProxyHandler({}),request.HTTPCookieProcessor(CookieJar()))
        self.project=0
        self.api('login',user=user,password=password)

    def api(self,op,**body):
        req=request.Request(self.base+'/api/'+op,data=json.dumps(body).encode(),headers={'Content-Type':'application/json'})
        try:
            with self.http.open(req,timeout=300) as response:
                return json.load(response)
        except error.HTTPError as exc:
            raise SystemExit(exc.read().decode()) from None

    def state(self):
        return self.api('state',project=self.project)

    def act(self,action,issue=0,**args):
        version=next((i['version'] for i in self.state().get('issues',[]) if i['id']==issue),0)
        return self.api('do',action=action,command=str(uuid.uuid4()),project=self.project,
                        issue=issue,version=version,**args)


def save_config(path,original,data):
    # Preserve the existing file if another operator edited it during setup.
    if path.read_bytes()!=original:
        raise SystemExit('Configuration changed during setup. Review and run again.')
    fd,name=tempfile.mkstemp(prefix='.cosolve-',dir=path.parent)
    try:
        with os.fdopen(fd,'w',encoding='utf-8') as out:
            json.dump(data,out,ensure_ascii=False,indent=2)
            out.write('\n')
        if os.name=='posix':
            info=path.stat()
            os.chown(name,info.st_uid,info.st_gid)
            os.chmod(name,info.st_mode & 0o770)
        os.replace(name,path)
    finally:
        Path(name).unlink(missing_ok=True)


def provision(client,args):
    config=args.config.resolve(strict=True)
    original=config.read_bytes()
    cfg=json.loads(original.decode('utf-8-sig'))
    profiles=cfg['profiles']
    targets=cfg.setdefault('targets',{})
    source=profiles[args.profile]
    image=command('docker','image','inspect','--format','{{.Id}}',args.image)
    if not image.startswith('sha256:') or not cfg.get('mcp'):
        raise SystemExit('A local developer image and a working MCP endpoint are required')
    profile={k:v for k,v in source.items() if k.lower()!='image'}
    profile['image']=image
    existing=profiles.get('cosolve-dev')
    if existing and existing!=profile:
        raise SystemExit('cosolve-dev profile already differs. Refusing to replace it.')
    repo=args.repo.resolve()
    project_name='CoSolve · 自身开发'
    old=targets.get('cosolve')
    branch='refs/heads/main'
    if not old:
        if repo.exists():
            raise SystemExit('Select a new bare repository path. Existing data will not be changed.')
        if any(p['name']==project_name for p in client.state().get('projects',[])):
            raise SystemExit('A project with this name already exists without a matching target.')
        source_dir=Path(__file__).resolve().parent.parent
        base=git(source_dir,'rev-parse','--verify','HEAD^{commit}')
        repo.mkdir(parents=True)
        git(repo,'init','--bare','-b','main')
        git(repo,'fetch','--no-auto-maintenance','--no-tags','--no-write-fetch-head',str(source_dir),base+':'+branch)
        if git(repo,'rev-parse',branch)!=base:
            raise SystemExit('Unexpected initial commit')
        client.project=client.act('project',name=project_name)['project']
        targets['cosolve']=dict(project=client.project,repo=str(repo),branch=branch,checkImage=image)
        profiles['cosolve-dev']=profile
        save_config(config,original,cfg)
    else:
        client.project=old['project']
        if not existing or old['repo']!=str(repo) or old['branch']!=branch or git(repo,'rev-parse','--is-bare-repository')!='true':
            raise SystemExit('Existing target does not match. No changes made.')
    state=client.state()
    if state['project']['creator_id']!=state['me'] or state['project']['name']!=project_name:
        raise SystemExit('Unexpected project or owner')
    if old and not any(k.lower()=='checkimage' for k in old):
        old['checkImage']=image
        save_config(config,original,cfg)
    name='Codex 开发助手'
    if not any(m['name']==name and m['enabled'] and m['kind']=='agent' for m in state['members']):
        client.act('agent',ref='cosolve-dev',name=name,description='在独立副本开发 CoSolve。运行 cosolve-check 验证，提交成果供人工审核。')
    members=client.state()['members']
    agent=next(m for m in members if m['kind']=='agent' and m['name']==name and m['enabled'])
    if not any(m['is_default'] for m in members):
        client.act('default',person=agent['id'])
    if not any(e['location']=='cosolve' for e in state.get('environments',[])):
        client.act('register',ref='cosolve')
    title='让 CoSolve 持续开发和验证自身'
    root=next((i['id'] for i in state.get('issues',[]) if i['title']==title and not i['parent_id']),0)
    if not root:
        root=client.act('goal',title=title,person=state['me'],
            criteria='从独立 main 创建可写副本，委派真实开发任务。提交必须包含复现、修复、回归验证和交接认知。采用、授权和写入分别由上层确认。',
            scope='仅使用 cosolve 自研仓库。禁止改动原工作仓库、线上数据和凭据。开发容器内使用 cosolve-check，变更依赖时需重建镜像。')['issue']
    print(json.dumps(dict(project=client.project,goal=root,agent=agent['id'],base=git(repo,'rev-parse',branch),
                          link=f'{client.base}/#{client.project}/1/{root}/0/0')))


if __name__=='__main__':
    parser=argparse.ArgumentParser()
    parser.add_argument('--port',type=int,default=8181)
    parser.add_argument('--user',required=True)
    parser.add_argument('--profile',required=True,help='Existing trusted Codex profile')
    parser.add_argument('--config',type=Path,required=True)
    parser.add_argument('--repo',type=Path,required=True)
    parser.add_argument('--image',default='cosolve-dev:local')
    args=parser.parse_args()
    pw=getpass.getpass() if sys.stdin.isatty() else sys.stdin.readline().rstrip('\r\n')
    session=Client(args.port,args.user,pw)
    try:
        provision(session,args)
    finally:
        session.api('logout')
