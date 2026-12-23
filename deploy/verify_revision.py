"""Run tests from one commit in a disposable, disconnected development container."""
import argparse
import os
from pathlib import Path
import re
import subprocess as sp

def git(repo,*args,**kwargs):
    return sp.run(['git','-C',str(repo),'-c','core.hooksPath='+os.devnull,*args],
                  check=True,env=dict(os.environ,GIT_NO_REPLACE_OBJECTS='1'),**kwargs)

def verify(repo,revision,image,mode):
    # Only local branch names and CoSolve result refs, never a user-provided command.
    if not re.fullmatch(r'HEAD|refs/heads/[a-zA-Z0-9_./-]+|refs/results/(?:[0-9a-f]{40}|[0-9a-f]{64})',revision):
        raise ValueError('Select HEAD, a full branch ref or a stored result ref')
    if not re.fullmatch(r'[a-zA-Z0-9][a-zA-Z0-9:._/@-]*',image):
        raise ValueError('Invalid image')
    oid=git(repo,'rev-parse','--verify',revision+'^{commit}',capture_output=True,text=True).stdout.strip()
    if revision.startswith('refs/results/') and revision.split('/')[-1]!=oid:
        raise ValueError('Result reference does not match the requested commit')
    print('Verifying',revision,oid,flush=True)
    # A tar stream of the Git tree is the only project input. Never expose the
    # host checkout, server data, session mounts, credentials or Docker socket.
    options=['docker','run','--rm','-i','--pull=never','--network=none',
             '--cap-drop=ALL','--security-opt=no-new-privileges','--pids-limit=256',
             '--memory=2g','--cpus=2','--workdir=/work',image,'bash','-ec',
             'tar --no-same-owner -xf -; git init -q -b check; git add -f .; exec cosolve-check "$1"',
             'check',mode]
    with sp.Popen(options,stdin=sp.PIPE) as job:
        try:
            git(repo,'archive','--format=tar',oid,stdout=job.stdin)
        finally:
            job.stdin.close()
        if job.wait():
            raise SystemExit('Verification failed. No refs changed.')
    print('VERIFIED',oid)

if __name__=='__main__':
    parser=argparse.ArgumentParser()
    parser.add_argument('--repo',type=Path,required=True)
    parser.add_argument('--ref',default='HEAD')
    parser.add_argument('--image',default='cosolve-dev:local')
    parser.add_argument('--mode',choices=['quick','browser','all'],default='all')
    args=parser.parse_args()
    verify(args.repo,args.ref,args.image,args.mode)
