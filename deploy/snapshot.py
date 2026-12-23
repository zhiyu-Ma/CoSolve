"""Offline directory snapshots. Only accepts unused destinations."""
import argparse, hashlib, json, os, sqlite3, shutil, subprocess, stat
from pathlib import Path
import fcntl
p=argparse.ArgumentParser()
p.add_argument('mode',choices=['backup','restore','verify'])
p.add_argument('source',type=Path)
p.add_argument('dest',type=Path,nargs='?')
args=p.parse_args()
src=args.source.resolve(strict=True)
def inspect(d):
    db=sqlite3.connect((d/'collab.db').as_uri()+'?mode=ro',uri=True)
    if db.execute('pragma integrity_check').fetchone()!=('ok',) or db.execute('pragma foreign_key_check').fetchone():
        raise SystemExit('integrity check failed')
    if db.execute('select 1 from run where ended_at is null').fetchone():
        raise SystemExit('unconfirmed instance, reconcile with the original service before backup')
    if db.execute("select 1 from apply_operation where stage='pending'").fetchone():
        raise SystemExit('pending application, reconcile first')
    if db.execute("""select 1 from activity a where a.kind='verify_result' and not exists
                  (select 1 from activity f where f.kind='verify_finished' and f.reply_to_id=a.id)""").fetchone():
        raise SystemExit('unconfirmed independent check, reconcile with the original service first')
    for env,oid in db.execute('select environment,oid from snapshot'):
        subprocess.run(['git','-C',str(d/'objects'/str(env)),'cat-file','-e',oid+'^{commit}'],check=True)
    for folder, in db.execute('select folder from workspace'):
        if not (d/'work'/folder).is_dir():
            raise SystemExit('missing workspace')
    print({k:db.execute('select count(*) from '+k).fetchone()[0] for k in ['issue','activity','pending_request','snapshot','apply_operation']})
    db.close()
def inventory(base):
    out={}
    for f in sorted(base.rglob('*')):
        rel=str(f.relative_to(base))
        if rel in ['service.lock','collab.db-shm','MANIFEST.json']:
            continue
        if f.is_symlink():
            out[rel]='link:'+os.readlink(f)
        elif f.is_file():
            h=hashlib.sha256()
            with f.open('rb') as stream:
                for b in iter(lambda:stream.read(1024*1024),b''):
                    h.update(b)
            out[rel]=h.hexdigest()
        elif not f.is_dir():
            raise SystemExit('unsupported file '+rel)
    return out
os.umask(0o077)
if args.mode=='backup':
    handle=(src/'service.lock').open('a+b')
    fcntl.flock(handle,fcntl.LOCK_EX|fcntl.LOCK_NB)
    inspect(src)
    manifest=inventory(src)
else:
    manifest=json.loads((src/'MANIFEST.json').read_text())
    if manifest!=inventory(src):
        raise SystemExit('manifest mismatch')
if args.mode!='verify':
    dst=args.dest.resolve()
    if src in dst.parents or dst.exists():
        raise SystemExit('use a fresh sibling directory')
    shutil.copytree(src,dst,symlinks=True,ignore=lambda name,files:['service.lock','collab.db-shm','MANIFEST.json'] if Path(name)==src else [])
    if inventory(dst)!=manifest:
        raise SystemExit('copy verification failed')
    if args.mode=='backup':
        (dst/'MANIFEST.json').write_text(json.dumps(manifest,indent=2))
    else:
        inspect(dst)
        db=sqlite3.connect(dst/'collab.db')
        db.execute('delete from login')
        db.execute('delete from run_auth')
        db.commit()
        db.close()
print('PASS',args.mode,len(manifest),'entries')
