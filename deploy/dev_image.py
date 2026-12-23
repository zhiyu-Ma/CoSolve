"""Build a Linux amd64 developer image from an allowlisted, credential-free context."""
import argparse
import hashlib
import re
import shutil
import subprocess
from pathlib import Path
from tempfile import TemporaryDirectory

root = Path(__file__).resolve().parent.parent
parser = argparse.ArgumentParser()
parser.add_argument('--go-archive', type=Path, required=True, help='Trusted Go Linux amd64 tar.gz')
parser.add_argument('--sha256', default='174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91')
parser.add_argument('--module-downloads', type=Path, help='Optional GOMODCACHE/cache/download')
parser.add_argument('--tag', default='cosolve-dev:local')
args = parser.parse_args()
with TemporaryDirectory(prefix='cosolve-image-') as tmp:
    context = Path(tmp)
    archive = context / 'go-linux.tgz'
    shutil.copyfile(args.go_archive, archive)
    if hashlib.sha256(archive.read_bytes()).hexdigest() != args.sha256.lower():
        raise SystemExit('Go archive checksum does not match')
    for name in ['go.mod','go.sum','package.json','package-lock.json']:
        shutil.copyfile(root / name, context / name)
    shutil.copyfile(root / 'deploy/developer.Dockerfile', context / 'Dockerfile')
    shutil.copyfile(root / 'deploy/selfcheck.sh', context / 'selfcheck.sh')
    modules = context / 'modules'
    modules.mkdir()
    if args.module_downloads:
        # Seed only pinned, public modules. Go still verifies them against go.sum.
        for line in (context / 'go.mod').read_text().splitlines():
            match = re.fullmatch(r'\s*([a-z0-9._/-]+) (v[0-9a-z.+-]+)(?: // indirect)?', line)
            if not match:
                continue
            module, version = match.groups()
            if module.startswith('/') or '..' in module.split('/'):
                raise SystemExit('Invalid module name')
            for ext in ('.info','.mod','.zip'):
                name = Path(module) / '@v' / (version + ext)
                src = args.module_downloads / name
                if src.is_file():
                    (modules / name).parent.mkdir(exist_ok=True, parents=True)
                    shutil.copyfile(src, modules / name)
    subprocess.run(['docker','build','--progress=plain','--tag',args.tag,str(context)], check=True)
