package main

import "fmt"

// A durable enqueue event belongs to the same transaction as the sealed artifact.
// Existing artifacts are left alone on upgrade. The first start consumes the entry.
func (x *Action) enqueueCheck(artifact int64) {
	s := x.one("select * from snapshot where artifact=?", artifact)
	if s == nil {
		return
	}
	if x.res == nil {
		x.res = Row{}
	}
	image := x.checkImage(s.n("environment"))
	if !imageID.MatchString(image) {
		x.res["check"] = "unconfigured"
		return
	}
	x.res["check"] = "queued"
	id, _ := x.record(x.p, 0, 0, 0, x.id, Row{"action": "verify_queued", "command": token(), "reason": "已安排独立复验"})
	x.finish(id, Row{"stage": "queued", "artifact": artifact, "oid": s.s("oid"), "image": image})
}
func (x *Action) checkImage(env int64) string {
	var image string
	_ = protect(func() { image = x.bound(x.p, env).CheckImage })
	return image
}

const waitingCheck = `select a.id,a.project_id,a.issue_id,s.environment,s.artifact,s.oid,json_extract(a.result,'$.image') image
 from activity a join snapshot s on s.artifact=json_extract(a.result,'$.artifact') and s.oid=json_extract(a.result,'$.oid')
 join note n on n.id=s.artifact and n.project_id=a.project_id and n.issue_id=a.issue_id
 where a.kind='verify_queued' and not exists(
 select 1 from activity v where v.kind='verify_result' and v.id>a.id and v.project_id=a.project_id and v.issue_id=a.issue_id
 and json_extract(v.result,'$.artifact')=s.artifact) order by a.id limit 1`

func (t Tx) nextCheck(a *App) func() {
	if t.has(pendingChecks) {
		return nil
	}
	s := t.one(waitingCheck)
	if s == nil {
		return nil
	}
	x := Action{Tx: t, p: s.n("project_id"), id: s.n("issue_id")}
	x.event, _ = t.record(x.p, 0, 0, 0, x.id, Row{"action": "verify_result", "reason": "按项目配置自动复验", "command": token()})
	var post func()
	a.startCheck(&x, s, s.s("image"), &post)
	t.finish(x.event, x.res)
	if x.checkImage(s.n("environment")) != s.s("image") {
		return func() {
			a.finishCheck(x.event, "interrupted", "复验环境发生变化，请核对后重新复验", "")
		}
	}
	return post
}

// A configured automatic review must finish on this exact version before adoption.
func (x *Action) verified(artifact int64) {
	s := x.one(`select s.environment,json_extract(a.result,'$.stage') stage,json_extract(a.result,'$.image') image
 from snapshot s join activity a on a.project_id=? and a.issue_id=? and a.kind in ('verify_queued','verify_result','verify_finished')
 and json_extract(a.result,'$.artifact')=s.artifact and json_extract(a.result,'$.oid')=s.oid
 where s.artifact=? and exists(select 1 from activity q where q.kind='verify_queued' and q.issue_id=? and json_extract(q.result,'$.artifact')=s.artifact)
 order by a.id desc limit 1`, x.p, x.id, artifact, x.id)
	if s != nil {
		require(s.s("stage") == "passed" && x.checkImage(s.n("environment")) == s.s("image"), fmt.Sprintf("成果 #%d 尚未在当前环境复验通过，请核对复验结果", artifact))
	}
}
