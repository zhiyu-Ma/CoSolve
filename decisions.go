package main

import (
	"encoding/json"
	"strings"
)

// Use the same group key in project state, the IM list and push delivery.
// Requests and decisions retain their own IDs inside each group.
const requestGroup = "case when r.kind in ('adoption','evaluation') then 'delivery'||r.issue_id else 'request'||r.id end"

const inbox = `with ranked as (
 select r.*,row_number() over w position,count(*) over w total
 from pending_request r left join issue target on target.id=r.to_issue_id
 where r.project_id=? and r.recipient_id=? and (r.to_issue_id is null or target.state in ('active','resolved'))
 window w as (partition by ` + requestGroup + ` order by r.id desc rows between unbounded preceding and unbounded following)
), inbox as (select * from ranked where position=1) `

// Technical work may be delegated. These decisions stay with a named human.
func humanDecision(op string) bool {
	switch op {
	case "adopt", "decline_result", "evaluate", "grant", "approve_grant", "decline_grant", "revoke", "apply", "manual", "terminate", "redefine":
		return true
	}
	return false
}

func decisionReason(c Row) {
	if strings.TrimSpace(c.s("reason")) != "" {
		return
	}
	switch c.s("action") {
	case "adopt":
		c["reason"] = "确认采用选定成果"
	case "approve_grant":
		c["reason"] = "确认授予核对过的权限"
	case "apply":
		c["reason"] = "确认写入选定成果"
	case "request_grant":
		if c.n("artifact") > 0 {
			c["reason"] = "申请一次写入选定成果"
		}
	}
}

// Route via the nearest responsible human, falling back to the root decision
// maker. Only open requests can move. Closed decisions keep their executor.
func (t Tx) routeDecisions(project int64) {
	for _, r := range t.all(`select q.id,q.issue_id,q.to_issue_id,q.to_person_id from pending_request q
 where q.kind in ('adoption','escalation') and (?=0 or q.project_id=?)`, project, project) {
		upper := t.one(`select i.id from issue_ancestor a join issue i on i.id=a.ancestor_id
   join participant p on p.human_id=i.owner_id and p.enabled
   where a.issue_id=? order by a.depth limit 1`, r.n("issue_id"))
		var person any
		if upper == nil {
			person = t.one(`select decision_person_id from issue where decision_person_id is not null and
     (id=? or id in (select ancestor_id from issue_ancestor where issue_id=?))`, r.n("issue_id"), r.n("issue_id"))["decision_person_id"]
		}
		if r["to_issue_id"] != upper["id"] || r["to_person_id"] != person {
			t.exec("update request set to_issue_id=?,to_person_id=? where id=?", upper["id"], person, r.n("id"))
		}
	}
}

// A batch only closes the earlier requests explicitly selected in the dialog.
// Each retains a separate reason, event and immutable selection.
func (x *Action) closeEarlier(current int64) {
	if x.c["closeEarlier"] == nil {
		return
	}
	var ids []int64
	require(json.Unmarshal([]byte(jsonText(x.c["closeEarlier"])), &ids) == nil && len(ids) <= 100, "请重新选择旧成果")
	for _, id := range ids {
		require(id > 0 && id < current && x.has(`select 1 from pending_request where id=? and issue_id=? and project_id=? and kind='adoption' and recipient_id=?`, id, x.id, x.p, x.me), "旧成果状态已变化，请重新核对")
		x.recordChoice("decline_result", id, "采用新版时明确选择不再采用此版")
	}
}

// The optional goal judgment must refer to the same version of the goal
// and the same delivery. Keep a separate human decision in the audit trail.
func (x *Action) confirmGoal(r Row) {
	if x.c["confirmGoal"] == nil {
		return
	}
	id := x.c.n("confirmGoal")
	require(x.run == 0 && x.has(`select 1 from pending_request q
 join issue i on i.id=q.issue_id
 join activity done on done.id=q.source_event_id
 join activity delivered on delivered.id=?
 where q.id=? and q.project_id=? and q.issue_id=? and q.recipient_id=?
 and q.kind='evaluation' and i.parent_id is null and i.state='resolved'
 and i.resolved_rev=i.definition_rev and json_extract(q.details,'$.revision')=i.definition_rev
 and done.kind='resolve' and done.id>delivered.id and done.actor_id=delivered.actor_id
 and done.run_id is delivered.run_id
 and not exists(select 1 from note n where n.issue_id=q.issue_id and n.kind='artifact' and n.event_id>delivered.id)
 and not exists(select 1 from activity a where a.issue_id=q.issue_id and a.kind in ('assign','reopen','redefine') and a.id between delivered.id and done.id)
 and not exists(select 1 from activity a where a.issue_id=q.issue_id and a.kind in ('resolve','reopen','confirm_resolution') and a.id>done.id)
 and (select count(*) from request t where t.issue_id=q.issue_id and t.kind='adoption' and t.stage in ('open','processing'))=1`,
		r.n("source_event_id"), id, x.p, x.id, x.me), "目标或交付已变化，请分别核对")
	x.recordChoice("evaluate", id, "确认本次交付达到目标要求")
}

func (x *Action) recordChoice(op string, id int64, reason string) {
	y := *x
	y.op = op
	y.c = Row{"action": op, "request": id, "reason": reason, "command": token(), "batch": x.event}
	y.res = Row{}
	y.event, _ = x.record(x.p, x.me, 0, x.origin, x.id, y.c)
	y.decide()
	x.finish(y.event, y.res)
}
