"""Build Linux executable and immutable source archive from a checked-out revision."""
from pathlib import Path
import hashlib, os, sys, tarfile, subprocess as sp, io
root = Path(__file__).resolve().parents[1]
os.chdir(root)
rev=sp.check_output(['git','rev-parse','--short=12','HEAD'],text=True).strip()
if sys.argv[1:] and sys.argv[1]!=rev:
    sys.exit("revision mismatch")
if sp.check_output(['git','status','--porcelain','--untracked-files=normal']):
    sys.exit('release requires a clean checkout')
dest=root/'dist'
dest.mkdir(exist_ok=True)
exe=dest/'collab'
env=dict(os.environ,GOOS='linux',GOARCH='amd64',CGO_ENABLED='0')
sp.run(['go','build','-buildvcs=false','-ldflags',f'-s -w -X main.version={rev}','-o',str(exe),'.'],env=env,check=True)
prefix=f'cosolve-{rev}'
src=dest/f'{prefix}-src.tar.gz'
sp.run(['git','archive','--format=tar.gz','--prefix='+prefix+'/','-o',str(src),'HEAD'],check=True)
pkg=dest/f'{prefix}-linux-amd64.tar.gz'
with tarfile.open(pkg,'w:gz') as t:
    for path in [exe,root/'README.md',root/'deploy/config.example.json',root/'deploy/cosolve.service',root/'deploy/snapshot.py',root/'docs/operations.md',root/'docs/self-development.md']:
        entry=t.gettarinfo(str(path),arcname=prefix+'/'+path.name)
        entry.mode=0o755 if path==exe else 0o644
        entry.uid=entry.gid=0
        entry.uname=entry.gname=''
        if path.name=='README.md':
            info=path.read_bytes().replace(b'](docs/',b'](')
            entry.size=len(info)
            t.addfile(entry,io.BytesIO(info))
        else:
            with path.open('rb') as f:
                t.addfile(entry,f)
    data=(rev+'\n').encode()
    entry=tarfile.TarInfo(prefix+'/VERSION')
    entry.size=len(data)
    t.addfile(entry,io.BytesIO(data))
with (dest/'SHA256SUMS').open('w',encoding='ascii',newline='\n') as f:
    for p in (pkg,src,exe):
        print(hashlib.sha256(p.read_bytes()).hexdigest(),p.name,sep='  ',file=f)
print(pkg,src)
