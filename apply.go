package main

import (
	"encoding/json"
	"fmt"
)

func (a *App) apply(x *Action, post *func()) {
	c := x.c
	required(c, "reason")
	old := required(c, "expected")
	require(oidPattern.MatchString(old), "需要预期旧提交")
	r := x.one(`select g.*,s.oid from effective_grant g join snapshot s on s.environment=g.environment_id join selection z on z.artifact=s.artifact where g.id=? and g.issue_id=? and g.operation='apply' and s.artifact=? and z.decision='adopt'`, c.n("grant"), x.id, c.n("artifact"))
	require(r != nil, "未采用该提交，或所选授权无效")
	x.matchScope()
	d := x.bound(x.p, r.n("environment_id"))
	require(r.s("resource") == d.Branch, "分支不匹配")
	require(!x.has(`select 1 from apply_operation o join access_grant g on g.id=o.grant_id where g.environment_id=? and o.stage in ('pending','unknown')`, r.n("environment_id")), "有应用记录待人工核对")
	n := x.exec("insert into apply_operation(project_id,executor_id,grant_id,artifact_id,event_id,expected_old) values(?,?,?,?,?,?)", x.p, x.id, c.n("grant"), c.n("artifact"), x.event, old)
	x.res["application"] = n
	*post = func() {
		stage, detail := "failed", ""
		// gate remains held across revalidation and the atomic compare-and-swap.
		err := protect(func() {
			head := d.head()
			require(head == old, "分支已变化，当前 "+head+"，请重新检查差异")
			oid := r.s("oid")
			switch a.relation(d, Row{"oid": oid, "environment": r.n("environment_id")}, head) {
			case "included":
				panic(invalid("已合入，无需再次写入"))
			case "diverged":
				panic(invalid("需要重新整合，请交给助手处理"))
			case "ready":
			default:
				panic(invalid("暂时无法核实，请稍后重试"))
			}
			git(d.Repo, "fetch", "--no-auto-maintenance", "--no-tags", "--no-write-fetch-head", a.vault(r.n("environment_id")), oid)
			_, e := rawGit(d.Repo, "merge-base", "--is-ancestor", old, oid)
			require(e == nil, "不是快进，需集成后重新采用")
			a.tx(func(t Tx) {
				require(t.has("select 1 from effective_grant g join issue i on i.id=g.issue_id where g.id=? and i.owner_id=? and i.owner_epoch=? and i.state in ('active','resolved')", c.n("grant"), x.issue.n("owner_id"), x.issue.n("owner_epoch")), "写入前权限或负责人已变更")
			})
			stage = "unknown"
			if _, e := rawGit(d.Repo, "update-ref", d.Branch, oid, old); e != nil {
				stage = "failed"
				panic(invalid("分支比较失败，请刷新"))
			}
			require(d.head() == oid, "写后状态待核查")
			stage, detail = "applied", old+" → "+oid
		})
		if err != nil {
			detail = err.Error()
		}
		x.res["stage"] = stage
		x.res["detail"] = detail
		a.finishApply(n, stage, detail)
	}
}
func (a *App) finishApply(n int64, stage, detail string) {
	a.tx(func(t Tx) {
		r := t.one("select * from apply_operation where id=?", n)
		var end any
		if stage != "unknown" {
			end = now()
		}
		t.exec("update apply_operation set stage=?,finished_at=?,detail=? where id=?", stage, end, detail, n)
		ev := r.n("event_id")
		var res Row
		check(json.Unmarshal([]byte(t.one("select result from activity where id=?", ev).s("result")), &res))
		res["stage"] = stage
		res["detail"] = detail
		t.exec("update activity set result=? where id=?", jsonText(res), ev)
		t.consumeGrant(r)
		t.system(r.n("project_id"), r.n("executor_id"), "apply_"+stage, fmt.Sprintf("应用 #%d · %s", n, detail))
	})
}

// Recovery observes the reference only. It never retries a write.
func (a *App) reconcile() {
	var pending []Row
	a.tx(func(t Tx) {
		pending = t.all(`select o.*,s.environment,s.oid from apply_operation o join snapshot s on s.artifact=o.artifact_id where o.stage='pending'`)
	})
	for _, r := range pending {
		stage, detail := "unknown", "未确认写入，请核对分支与历史"
		err := protect(func() {
			var d Target
			a.tx(func(t Tx) { d = t.bound(r.n("project_id"), r.n("environment")) })
			head := d.head()
			detail += " · " + head
			if head == r.s("oid") {
				stage = "applied"
				detail = "重启核对一致 · " + head
			}
		})
		if err != nil {
			detail = err.Error()
		}
		a.finishApply(r.n("id"), stage, detail)
	}
}
