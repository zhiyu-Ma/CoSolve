"""Check release contents without starting the packaged service."""
from filecmp import cmp
from hashlib import sha256
from pathlib import Path
import re
import sys
import tarfile
from tempfile import TemporaryDirectory
from urllib.parse import urlsplit


def check_links(home, files):
    for name in sorted(files):
        if not name.endswith(".md"):
            continue
        body = (home / name).read_text(encoding="utf-8")
        for target in re.findall(r"\]\(([^)]+)\)", body):
            url = urlsplit(target)
            if not url.scheme and not url.netloc and url.path:
                assert url.path in files, f"{name} links to missing {target}"


def unpack_release(release, version, home):
    if not __debug__:
        sys.exit("Assertions must be enabled")
    if not re.fullmatch("[a-f0-9]{12}", version):
        sys.exit("Invalid version")
    prefix = "cosolve-" + version
    package = prefix + "-linux-amd64.tar.gz"
    expected = {package, prefix + "-src.tar.gz", "collab"}
    for line in (release / "SHA256SUMS").read_text(encoding="ascii").splitlines():
        digest, filename = line.split()
        expected.remove(filename)
        actual = sha256()
        with (release / filename).open("rb") as stream:
            for chunk in iter(lambda: stream.read(1024 * 1024), b""):
                actual.update(chunk)
        assert actual.hexdigest() == digest, filename
        print(filename, "OK", digest)
    assert not expected

    with tarfile.open(release / package) as t:
        files = set()
        for member in t:
            # The installer ships a flat set of regular files under a versioned directory.
            path = Path(member.name)
            assert member.isfile() and path.parent == Path(prefix) and path.name not in ("", ".", "..")
            assert path.name not in files
            files.add(path.name)
            dest = home / path.name
            dest.write_bytes(t.extractfile(member).read())
            dest.chmod(member.mode & 0o700)
    assert {"collab", "VERSION", "snapshot.py", "operations.md"} <= files
    assert (home / "VERSION").read_text().strip() == version
    exe = home / "collab"
    assert cmp(exe, release / "collab", shallow=False)
    check_links(home, files)
    return exe


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit("Usage: python3 package_checks.py RELEASE_DIRECTORY VERSION")
    with TemporaryDirectory(prefix="cosolve-package-") as tmp:
        unpack_release(Path(sys.argv[1]), sys.argv[2], Path(tmp))
    print("PASS release contents", sys.argv[2])
