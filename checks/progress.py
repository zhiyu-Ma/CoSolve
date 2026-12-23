"""Read-only schedule summary for the bundled CSV files."""
from pathlib import Path
import csv
from graphlib import TopologicalSorter

root = Path(__file__).resolve().parents[1]
def read(name):
    with (root/name).open(encoding="utf-8-sig", newline="") as f:
        return list(csv.DictReader(f))

items = read("开发清单.csv")
tests = read("验收清单.csv")
index = {r["工作项"]:r for r in items}
graph = {k: set(r["前置工作"].split()) - {"无"} for k,r in index.items()}
order = list(TopologicalSorter(graph).static_order())
if len(order) != len(items) or set(order) != set(index) or len(items) != 22:
    raise SystemExit("工作项编号缺失、重复或含未知前置工作。")
expected = {f"A{i:02}" for i in range(1,14)} | {f"B{i:02}" for i in range(1,19)}
if {t["用例"] for t in tests} != expected or len(tests) != 31:
    raise SystemExit("验收编号缺失或重复。")
linked = set()
for t in tests:
    targets = set(t["关联工作"].split())
    if not targets or not targets <= set(order):
        raise SystemExit("未知验收关联 " + t["用例"])
    linked.update(targets)
if set(order) != linked:
    raise SystemExit("有工作项尚未关联验收场景。")
done = set()
for k in order:
    r=index[k]
    if r["状态"].strip() == "已完成" and r["实现提交"].strip() and r["证据路径"].strip() and graph[k] <= done:
        done.add(k)
print("有提交和证据索引的工作项", len(done), "/", len(items))
for k in order:
    if k not in done and graph[k] <= done:
        r=index[k]
        print("前置已满足", k, r["交付内容"], r["状态"])
missing=[r["用例"] for r in tests if r["结果"].strip()!="通过" or not (r["实际证据路径"].strip() and r["被测构建"].strip())]
versions={r["被测构建"].strip() for r in tests if r["被测构建"].strip()}
print("缺少通过记录或证据", len(missing), "/", len(tests))
if missing:
    print(" ".join(missing))
if len(versions)>1:
    print("验收涉及多个构建，签收前请用同一构建复验。")
