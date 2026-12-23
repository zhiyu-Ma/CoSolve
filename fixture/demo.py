"""Create a disposable offline Git target or check a selected revision in an isolated test environment."""
import argparse
from pathlib import Path
import re
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parent
SOURCE = ROOT / "files"


def git(cwd, *args):
    return subprocess.run(["git", "-C", str(cwd), *map(str, args)], capture_output=True,
                          check=True).stdout


def init(path):
    if path.exists():
        raise SystemExit("请使用尚不存在的目录。不会修改现有仓库。")
    path.mkdir(parents=True)
    git(path, "init", "--bare", "--initial-branch=main")
    with tempfile.TemporaryDirectory() as tmp:
        working = Path(tmp)
        git(working, "init", "--initial-branch=main")
        for name in ["README.md", "meter.py", "test_meter.py"]:
            (working / name).write_bytes((SOURCE / name).read_bytes())
        git(working, "add", "--", "README.md", "meter.py", "test_meter.py")
        git(working, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid",
            "-c", "commit.gpgsign=false", "commit", "-m", "Sample usage records")
        git(working, "push", str(path), "main")
    print(path, git(path, "rev-parse", "refs/heads/main").decode().strip())


def check(repo, ref, baseline):
    if ref != "refs/heads/main" and not re.fullmatch(r"[0-9a-f]{40}|[0-9a-f]{64}", ref):
        raise SystemExit("请指定完整提交号或使用默认 main。")
    oid = git(repo, "rev-parse", "--verify", ref + "^{commit}").decode().strip()
    def read(name):
        return git(repo, "show", oid + ":" + name)
    expected_files = {"README.md", "test_meter.py", "meter.py"}
    if set(git(repo, "ls-tree", "--name-only", "-r", oid).decode().splitlines()) != expected_files:
        raise SystemExit("样本只允许修改 meter.py。")
    for name in ["test_meter.py", "README.md"]:
        if read(name) != (SOURCE / name).read_bytes():
            raise SystemExit("样本的测试或说明被更改。")
    code = read("meter.py")
    if baseline and code != (SOURCE / "meter.py").read_bytes():
        raise SystemExit("所选版本不是初始样本。")
    with tempfile.TemporaryDirectory() as tmp:
        work = Path(tmp)
        (work / "meter.py").write_bytes(code)
        (work / "test_meter.py").write_bytes((SOURCE / "test_meter.py").read_bytes())
        result = subprocess.run([sys.executable, "-B", "-m", "unittest", "-v"], cwd=work,
                                text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=15)
    print(oid)
    print(result.stdout)
    if baseline:
        ok = result.returncode == 1 and "Ran 4 tests" in result.stdout and "failures=2" in result.stdout
        print("初始缺陷已复现" if ok else "样本基线异常")
    else:
        ok = result.returncode == 0 and "Ran 4 tests" in result.stdout and result.stdout.strip().endswith("OK")
        print("用量回放验收通过" if ok else "用量回放验收失败")
    return 0 if ok else 1


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    commands = p.add_subparsers(dest="action", required=True)
    init_args = commands.add_parser("init")
    init_args.add_argument("repo", type=Path)
    for sub in ("baseline", "verify"):
        a = commands.add_parser(sub)
        a.add_argument("repo", type=Path)
        a.add_argument("--commit", default="refs/heads/main")
    args = p.parse_args()
    if args.action == "init":
        init(args.repo.resolve())
    else:
        sys.exit(check(args.repo.resolve(), args.commit, args.action == "baseline"))
