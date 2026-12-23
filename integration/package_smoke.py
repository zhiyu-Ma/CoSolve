"""Exercise a Linux release under an unprivileged account in a fresh directory."""
from hashlib import sha256
from http.cookiejar import CookieJar
from pathlib import Path
from tempfile import TemporaryDirectory
from urllib.request import HTTPCookieProcessor, Request, build_opener
import json
import os
import re
import secrets
import socket
import subprocess
import sys
import tarfile
import time

if not __debug__:
    sys.exit("Assertions must be enabled")
if len(sys.argv) != 3 or not re.fullmatch("[a-f0-9]{12}", sys.argv[2]):
    sys.exit("Usage: python3 package_smoke.py RELEASE_DIRECTORY VERSION")
if not sys.platform.startswith("linux") or os.geteuid() == 0:
    sys.exit("Use an unprivileged account in an isolated Linux environment")

release = Path(sys.argv[1]).resolve(strict=True)
version = sys.argv[2]
prefix = "cosolve-" + version
package = prefix + "-linux-amd64.tar.gz"
expected = {package, prefix + "-src.tar.gz", "collab"}
for line in (release / "SHA256SUMS").read_text(encoding="ascii").splitlines():
    digest, filename = line.split()
    expected.remove(filename)
    assert sha256((release / filename).read_bytes()).hexdigest() == digest, filename
    print(filename, "OK", digest)
assert not expected

os.umask(0o077)
with TemporaryDirectory(prefix="cosolve-install-") as tmp:
    home = Path(tmp)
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
    assert exe.read_bytes() == (release / "collab").read_bytes()

    config = home / "config.json"
    config.write_text("{}", encoding="utf-8")
    env = {"PATH": os.defpath, "HOME": str(home), "COLLAB_CONFIG": str(config)}
    cmd = [exe, "-data", home / "data"]
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        addr = "127.0.0.1:" + str(sock.getsockname()[1])
    base = "http://" + addr
    people = ["owner", "reader"]
    actors = [build_opener(HTTPCookieProcessor(CookieJar())) for _ in people]
    passwords = [secrets.token_urlsafe(24) for _ in people]
    for user, pw in zip(people, passwords):
        subprocess.run(cmd + ["-user", user], cwd=home, env=env, input=(pw + "\n").encode(), check=True)

    def get(path):
        with actors[0].open(base + path, timeout=5) as reply:
            return reply.read()

    def api(who, op, **params):
        req = Request(base + "/api/" + op, data=json.dumps(params).encode(),
                      headers={"Content-Type": "application/json"})
        with actors[who].open(req, timeout=10) as reply:
            return json.load(reply)

    def do(action, **params):
        return api(0, "do", project=1, action=action, command=secrets.token_hex(16), **params)

    service = subprocess.Popen(cmd + ["-listen", addr], cwd=home, env=env)
    try:
        for retry in range(120):
            assert service.poll() is None
            try:
                health = json.loads(get("/health"))
                break
            except OSError:
                time.sleep(.1)
        else:
            raise TimeoutError("Could not start installed service")
        assert health["status"] == "ok" and health["version"] == version
        for i, user in enumerate(people):
            api(i, "login", user=user, password=passwords[i])
        index = get("/").decode()
        script, = re.findall(r'src="(/assets/index-[\w-]+\.js)"', index)
        bundle = get(script).decode()
        assets = set(re.findall(r"RelationView-[\w-]+\.(?:js|css)", bundle))
        assert {Path(a).suffix for a in assets} == {".js", ".css"}
        for name in sorted(assets):
            data = get("/assets/" + name)
            assert len(data) > 500 and not data.startswith(b"<!doctype")
            print(name, len(data))
        do("project", name="安装检查")
        do("member", name=people[1])
        provider = do("goal", title="交付样本", criteria="可核验", person=1)["issue"]
        consumer = do("goal", title="验证样本", criteria="记录结论", person=1)["issue"]
        before = api(0, "state", project=1)
        revision = next(i["version"] for i in before["issues"] if i["id"] == consumer)
        do("depend", issue=consumer, provider=provider, version=revision, reason="需要原始样本")
        other = api(1, "state", project=1)
        assert other["version"] == version and other["me"] != before["me"]
        edge, = other["deps"]
        assert (edge["provider_id"], edge["consumer_id"]) == (provider, consumer)
        print("PASS Linux", version, "uid", os.geteuid(), "two logins, graph assets and dependency direction")
    finally:
        service.terminate()
        service.wait(timeout=20)
