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
		y := *x
		y.op = "decline_result"
		y.c = Row{"action": y.op, "request": id, "reason": "采用新版时明确选择不再采用此版", "command": token(), "batch": x.event}
		y.res = Row{}
		y.event, _ = x.record(x.p, x.me, 0, x.origin, x.id, y.c)
		y.decide()
		x.finish(y.event, y.res)
	}
}
