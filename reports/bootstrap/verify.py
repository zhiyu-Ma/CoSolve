"""Cross-check the saved records. No connection to a live project is needed."""
from pathlib import Path
import csv
import hashlib
import json
import re

if not __debug__:
    raise SystemExit("Run this check without -O")
root = Path(__file__).resolve().parent
data = json.loads((root / "platform.json").read_text(encoding="utf-8"))


def index(name, key="id"):
    records = data[name]
    result = {v[key]: v for v in records}
    assert len(records) == len(result), name
    return result


artifacts = index("artifacts", "artifact")
workspaces = index("workspaces", "issue")
decisions = index("decisions", "artifact")
authorizations = index("authorizations")
events = index("events")
requests = index("requests", "source_event_id")
assert data["project"] == 2
assert {6, 12, 14, 17, 22, 25} <= artifacts.keys()
assert [a["artifact_id"] for a in data["applications"]] == [6, 14, 17, 25]
assert len(data["applications"]) == len(authorizations)
assert len({a["grant_id"] for a in data["applications"]}) == len(authorizations)
assert index("runs")[2]["agent_id"] == 4
for check in data["checks"]:
    result = artifacts[check["artifact"]]
    assert result["oid"] == check["oid"] and result["issue_id"] == check["issue_id"]
    assert check["log"] == f'check-{check["id"]}.log'
    if check["stage"] == "passed":
        assert "PASS CoSolve all" in (root / check["log"]).read_text(encoding="utf-8")
previous = workspaces[5]["base"]
for app in data["applications"]:
    artifact = app["artifact_id"]
    saved = artifacts[artifact]
    oid = saved["oid"]
    binding = workspaces[saved["issue_id"]]
    assert re.fullmatch("[0-9a-f]{40}", oid)
    assert previous == binding["base"] == app["expected_old"]
    assert app["stage"] == "applied" and app["detail"] == previous + " → " + oid
    adopted = decisions[artifact]
    request = requests[saved["event_id"]]
    assert request["kind"] == "adoption" and request["stage"] == "closed"
    assert request["close_event_id"] == adopted["event"]
    assert request["issue_id"] == saved["issue_id"] and adopted["decision"] == "adopt"
    check = max((v for v in data["checks"] if v["artifact"] == artifact
                 and v["id"] < adopted["event"]), key=lambda v: v["id"])
    assert check["oid"] == oid and check["stage"] == "passed"
    assert check["issue_id"] == saved["issue_id"]
    assert saved["event_id"] < check["reply_to_id"] < check["id"] < adopted["event"] < app["event_id"]
    grant = authorizations[app["grant_id"]]
    assert grant["resource"] == "refs/heads/main" and grant["operation"] == "apply"
    assert not grant["can_delegate"]
    assert grant["issue_id"] == app["executor_id"] == request["to_issue_id"] == 4
    assert grant["environment_id"] == saved["environment"] == binding["environment"] == 2
    assert grant["granted_at"] <= app["finished_at"] <= grant["revoked_at"] <= grant["expires_at"]
    assert events[app["event_id"]]["kind"] == "apply"
    print(f'PASS result {artifact} checked, adopted, applied, grant revoked: {oid}')
    previous = oid

assert decisions[12]["decision"] == "decline_result" and artifacts[12]["environment"] == 3
assert all(a["artifact_id"] != 12 for a in data["applications"])
assert workspaces[11]["base"] == artifacts[17]["oid"]
obs = json.loads((root / "observations.json").read_text(encoding="utf-8"))
assert obs["version"] == artifacts[17]["oid"][:12]
assert {v["width"] for v in obs["views"]} == {390, 1440}
assert all(v["childHasReport"] and not v["rootHasReport"] for v in obs["views"])
assert events[obs["report"]]["reason"] == obs["waiting"]
first, resumed, correction = [r for r in data["runs"] if r["issue_id"] == obs["issue"]]
assert first["id"] == obs["run"] and first["phase"] == "exited"
assert first["agent_id"] == resumed["agent_id"] == 4
assert first["owner_epoch"] < resumed["owner_epoch"]
assert first["ended_at"] <= events[116]["created_at"] <= resumed["started_at"]
subscription = index("subscriptions")[obs["subscription"]]
assert subscription["receiver_id"] == 11 and subscription["mode"] == "wake"
assert subscription["once_only"] and subscription["disabled_at"]
delivered = index("deliveries", "event_id")
for event, kind, mode in [(112, "send_feedback", "notify"), (116, "external", "wake")]:
    assert events[event]["kind"] == kind and delivered[event]["mode"] == mode
    assert delivered[event]["receiver_id"] == 11 and delivered[event]["handled_at"]
assert events[118]["run_id"] == events[119]["run_id"] == resumed["id"]
assert resumed["ended_at"] <= events[130]["created_at"] <= correction["started_at"]
assert [events[n]["kind"] for n in range(130, 136)] == [
    "send_feedback", "start", "running", "reopen", "report_progress", "handle"]
assert delivered[130]["mode"] == "notify" and delivered[130]["handled_at"]
assert correction["agent_id"] == 4 and correction["id"] == events[133]["run_id"]
assert [r["event_id"] for r in data["deliveries"] if r["mode"] == "wake"] == [116]
assert requests[artifacts[22]["event_id"]]["id"] == 6
assert not any(a["artifact_id"] == 22 for a in data["applications"])
assert decisions[22]["decision"] == "decline_result" and decisions[22]["event"] == 145
assert requests[artifacts[22]["event_id"]]["close_event_id"] == decisions[22]["event"]
assert requests[artifacts[25]["event_id"]]["id"] == 7
assert artifacts[25]["rev"] == 2 and artifacts[25]["issue_id"] == 11
assert not any(r["stage"] in ("open", "processing") for r in data["requests"])
assert correction["phase"] == "exited" and correction["ended_at"]
print("PASS same agent, new session scope, one wake and separate notification")
print("PASS result 22 sent back for a visible action after adoption, history preserved")

# The issue and artifact counters are independent. Issue 12 is the clean checkout
# following result 25. Artifact 12 is the earlier, declined prototype.
current = artifacts[25]["oid"]
version = current[:12]
assert current == "e2d7a107a8a92967b8594363fd6b16b9dc08dd04"
assert workspaces[12]["base"] == current == previous
assert workspaces[12]["environment"] == 2 and workspaces[12]["mode"] == "write"
assert index("issues")[12]["state"] == "resolved"
assert all(r["issue_id"] != 12 for r in data["requests"] + data["runs"])
assert events[150]["kind"] == "revoke" and events[152]["kind"] == "workspace"
assert events[154]["kind"] == "resolve" and current in events[154]["reason"]
assert events[155]["issue_id"] == 4 and current in events[155]["reason"]


def log(name):
    return (root / f"{name}.log").read_text(encoding="utf-8")


chain = log("second-upgrade")
for a, b in [(14, 17), (17, 25)]:
    assert f'PASS independent transition {artifacts[a]["oid"]} -> {artifacts[b]["oid"]}' in chain
assert "PASS same-page service change" in chain
for name, expected in [("initial", False), ("second", True)]:
    steps = dict((key, json.loads(line)) for key, line in re.findall(
        r"before any automated scrolling ([a-z-]+) (.+)", log(name + "-placement")))
    for key in ["grant-needed", "grant-needed-mobile", "application-needed-mobile"]:
        assert steps[key]["allVisible"] is expected
        assert (steps[key]["bottom"] <= steps[key]["height"]) is expected
    if expected:
        assert steps["application-needed"]["allVisible"]
    assert "PASS frozen batch 10 incoming 3" in log(name + "-return")
print("PASS two Linux transitions, clean checkout, visible next steps and member isolation")

assert "VERIFIED " + current in log("verification")
assert "PASS adopted version switch" in log("second-browser")
assert "PASS Linux " + version + " uid 65534" in log("install")
assert "PASS-go-vet" in log("second-race") and "PASS B15 real SIGKILL" in log("faults")
assert "PASS-installed-faults-" + version in log("faults")
assert "PASS restored " + version in log("second-restore")
assert "PASS rollback " + artifacts[17]["oid"][:12] in log("second-restore")
assert "after exit 401" in log("probe")
assert all("PASS " + test in log("engine") for test in ("A03", "B05", "B09"))
live = log("live")
start, end = re.search(r"^PASS " + version + r" ([a-f0-9]{40}) ([a-f0-9]{40})$", live, re.M).groups()
assert start != end and "FAILED (failures=2)" in live and "用量回放验收通过" in live
assert live.index("FAILED (failures=2)") < live.index("refused") < live.index("用量回放验收通过")
for action, oid in [("adopt", start), ("approve_grant", start), ("apply", end)]:
    assert re.search("^" + action + " .* main " + oid + "$", live, re.M)
assert "meter.py |" in live and "1 file changed" in live
print("PASS independent validation, real Codex metering handoff and Linux install/rollback")

checksums = (root / "SHA256SUMS").read_text(encoding="ascii").splitlines()
assert len(checksums) == 3
for row in checksums:
    digest, name = row.split()
    assert re.fullmatch("[a-f0-9]{64}", digest)
    assert f"SHA256 {name} {digest}" in log("second-build")
    assert digest in log("install")
    if name == "collab":
        assert digest in log("faults")
    # In a source checkout, also check any adjacent distribution binaries.
    release = root.parents[1] / "dist" / version
    if release.is_dir():
        assert Path(name).name == name
        assert hashlib.sha256((release / name).read_bytes()).hexdigest() == digest
print("PASS recorded SHA-256 values and any local release artifacts")

with (root / "验收清单.csv").open(encoding="utf-8-sig", newline="") as f:
    cases = list(csv.DictReader(f))
assert len(cases) == 31
assert {case["用例"] for case in cases} == {
    f"{letter}{number:02d}" for letter, count in [("A", 13), ("B", 18)]
    for number in range(1, count + 1)}
for case in cases:
    assert case["被测构建"] == version and case["结果"] == "通过"
    evidence = Path(case["实际证据路径"])
    assert evidence.parent.as_posix() == "reports/bootstrap" and (root / evidence.name).is_file()
print("PASS 31 recorded cases and their evidence links for", version)
