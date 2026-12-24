package main

import "encoding/json"

const singleWriteSchema = `create table if not exists single_write (
 grant_id integer primary key references access_grant(id),
 artifact integer not null references snapshot(artifact),
 expected text not null,
 writer integer not null references participant(id),
 epoch integer not null
)`

// Normally the executor owns the parent work. When every owner is an AI,
// the designated human who received the decision can complete that handoff.
func (x *Action) writer(artifact int64) int64 {
	return x.one(`select case when p.kind='human' then i.owner_id else r.to_person_id end writer
 from request r join selection z on z.event=r.close_event_id and z.artifact=? and z.decision='adopt'
 join issue i on i.id=coalesce(r.to_issue_id,r.issue_id)
 join participant p on p.id=i.owner_id and p.enabled
 where r.project_id=? and i.id=? and i.state in ('active','resolved')`, artifact, x.p, x.id).n("writer")
}

func (x *Action) singleTerms(r Row) Row {
	if x.c["artifact"] == nil {
		return nil
	}
	n := x.c.n("artifact")
	w := x.writer(n)
	require(w > 0 && w == x.me && r.s("operation") == "apply" && x.has("select 1 from snapshot where artifact=? and environment=?", n, r.n("environment_id")), "请由执行人核对已采用的成果和目标")
	old := x.c.s("expected")
	require(oidPattern.MatchString(old), "请先核对目标当前版本")
	return Row{"artifact": n, "expected": old, "writer": w, "epoch": x.issue.n("owner_epoch")}
}
func (x *Action) scopeOf(r Row) Row {
	if r.n("id") == 0 {
		return x.singleTerms(r)
	}
	var scope Row
	check(json.Unmarshal([]byte(r.s("details")), &scope))
	if scope.n("artifact") == 0 {
		return nil
	}
	require(x.writer(scope.n("artifact")) == scope.n("writer") && x.issue.n("owner_epoch") == scope.n("epoch"), "执行人已变更，请退回后重新申请")
	return scope
}

func (x *Action) matchScope() {
	scope := x.one("select * from single_write where grant_id=?", x.c.n("grant"))
	if scope == nil {
		return
	}
	require(scope.n("writer") == x.me && scope.n("epoch") == x.issue.n("owner_epoch") && x.writer(scope.n("artifact")) == x.me, "单次授权的执行人已变更")
	require(scope.n("artifact") == x.c.n("artifact") && scope.s("expected") == x.c.s("expected"), "单次授权仅限核对过的成果和目标版本，请重新核对")
	require(!x.has("select 1 from apply_operation where grant_id=?", scope.n("grant_id")), "单次授权已经使用")
}
func (t Tx) consumeGrant(r Row) {
	g := r.n("grant_id")
	if !t.has("select 1 from single_write where grant_id=?", g) {
		return
	}
	t.exec("update access_grant set revoked_at=unixepoch() where id=? and revoked_at is null", g)
	t.system(r.n("project_id"), r.n("executor_id"), "grant_consumed", "单次授权已收回，写入结果单独记录")
}
