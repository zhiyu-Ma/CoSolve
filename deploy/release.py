"""Build the Linux runtime and source archives from a clean checkout."""
import hashlib
import io
import os
from pathlib import Path
import subprocess as sp
import sys
import tarfile

ROOT = Path(__file__).resolve().parents[1]
# The runtime archive is flat. Keep source-only material in the Git archive.
RUNTIME_FILES = (
    "README.md",
    "deploy/config.example.json",
    "deploy/cosolve.service",
    "deploy/snapshot.py",
    "docs/operations.md",
    "docs/self-development.md",
    "docs/feishu.md",
    "docs/agent-collaboration.md",
)


def checked_revision(expected):
    revision = sp.check_output(
        ["git", "rev-parse", "--short=12", "HEAD"], cwd=ROOT, text=True
    ).strip()
    if expected is not None and expected != revision:
        sys.exit("revision mismatch")
    if sp.check_output(["git", "status", "--porcelain", "--untracked-files=normal"], cwd=ROOT):
        sys.exit("release requires a clean checkout")
    return revision


def write_runtime(package, executable, revision):
    prefix = f"cosolve-{revision}/"
    with tarfile.open(package, "w:gz") as archive:
        for path in [executable, *(ROOT / name for name in RUNTIME_FILES)]:
            entry = archive.gettarinfo(str(path), arcname=prefix + path.name)
            entry.mode = 0o755 if path == executable else 0o644
            entry.uid = entry.gid = 0
            entry.uname = entry.gname = ""
            if path.name == "README.md":
                data = path.read_bytes().replace(b"](docs/", b"](")
                entry.size = len(data)
                archive.addfile(entry, io.BytesIO(data))
            else:
                with path.open("rb") as source:
                    archive.addfile(entry, source)

        data = (revision + "\n").encode()
        entry = tarfile.TarInfo(prefix + "VERSION")
        entry.size = len(data)
        archive.addfile(entry, io.BytesIO(data))


def main():
    revision = checked_revision(sys.argv[1] if len(sys.argv) > 1 else None)
    dest = ROOT / "dist"
    dest.mkdir(exist_ok=True)
    executable = dest / "collab"
    prefix = f"cosolve-{revision}"
    source = dest / f"{prefix}-src.tar.gz"
    package = dest / f"{prefix}-linux-amd64.tar.gz"

    sp.run(
        ["go", "build", "-buildvcs=false", "-ldflags", f"-s -w -X main.version={revision}",
         "-o", str(executable), "."],
        cwd=ROOT, env=dict(os.environ, GOOS="linux", GOARCH="amd64", CGO_ENABLED="0"),
        check=True,
    )
    sp.run(
        ["git", "archive", "--format=tar.gz", f"--prefix={prefix}/", "-o", str(source), "HEAD"],
        cwd=ROOT, check=True,
    )
    write_runtime(package, executable, revision)
    with (dest / "SHA256SUMS").open("w", encoding="ascii", newline="\n") as sums:
        for path in (package, source, executable):
            digest = hashlib.sha256()
            with path.open("rb") as stream:
                for chunk in iter(lambda: stream.read(1024 * 1024), b""):
                    digest.update(chunk)
            print(digest.hexdigest(), path.name, sep="  ", file=sums)
    print(package, source)


if __name__ == "__main__":
    main()
