package main

import (
	"encoding/json"
	"fmt"
)

// Include the save receipt so a missing image has a durable, explicit outcome.
// Historical seals without a check record have unknown status.
const checkState = `select n.id artifact,s.oid,a.id provider_event,
 coalesce(json_extract(a.result,'$.stage'),json_extract(a.result,'$.check'),'unknown') stage
 from note n join snapshot s on s.artifact=n.id join activity a on a.project_id=n.project_id and a.issue_id=n.issue_id
 and (a.id=n.event_id or (a.kind in ('verify_queued','verify_result','verify_finished')
 and json_extract(a.result,'$.artifact')=n.id and json_extract(a.result,'$.oid')=s.oid))
 where n.project_id=? and n.issue_id=? and n.id=? order by a.id desc limit 1`

func checkTopic(artifact int64) string { return fmt.Sprintf("await:check:%d", artifact) }

func checkStatus(r Row) {
	r["status"], r["ready"] = "ready", true
	if r.s("stage") == "queued" || r.s("stage") == "running" {
		r["status"], r["ready"] = "waiting", false
	}
}
func (x *Action) awaitCheck() {
	require(x.c["providers"] == nil, "复验等待须指定单个提供方")
	p, n := x.c.n("provider"), x.c.n("artifact")
	require(x.owns(x.id) && x.has("select 1 from dependency where project_id=? and consumer_id=? and provider_id=?", x.p, x.id, p), "请先建立依赖")
	r := x.one(checkState, x.p, p, n)
	require(r != nil, "请核对提供方和封存成果")
	x.res = r
	r["provider"], r["kind"] = p, "check"
	checkStatus(r)
	if r["ready"] == true {
		return
	}
	topic := checkTopic(n)
	id := x.one(`select id from subscription where project_id=? and receiver_id=? and source_kind='issue' and source_id=? and event_kind=? and mode='wake' and once_only=1 and disabled_at is null`, x.p, x.id, p, topic).n("id")
	if id == 0 {
		id = x.exec(`insert into subscription(project_id,receiver_id,source_id,event_kind,mode,once_only) values(?,?,?,?,'wake',1)`, x.p, x.id, p, topic)
	}
	r["subscription"], r["ready"] = id, false
}

// Every consumer can inspect the result. Only an explicit wait requests a run.
func (t Tx) feedbackCheck(start Row, event int64) {
	p, i := start.n("project_id"), start.n("issue_id")
	for _, r := range t.all(`select consumer_id id from dependency where project_id=? and provider_id=?
 union select parent_id from issue where project_id=? and id=? and parent_id is not null`, p, i, p, i) {
		receiver := r.n("id")
		sub := t.one(`select id from subscription where project_id=? and receiver_id=? and source_kind='issue' and source_id=? and event_kind=? and mode='wake' and once_only=1 and disabled_at is null`, p, receiver, i, checkTopic(start.n("artifact"))).n("id")
		if sub != 0 && t.has("select 1 from issue where id=? and state in ('active','resolved')", receiver) {
			t.deliver(event, receiver, "wake", sub)
		} else {
			t.deliver(event, receiver, "notify", 0)
		}
	}
}

// Project the latest check before focus trimming. Preserve every version.
func annotateHandoffs(out Row) {
	notes := map[int64]Row{}
	for _, n := range out["notes"].([]Row) {
		if n.s("kind") == "artifact" {
			notes[n.n("id")] = n
		}
	}
	for _, e := range out["events"].([]Row) {
		switch e.s("kind") {
		case "save_note", "verify_result", "verify_finished", "verify_queued":
		default:
			continue
		}
		var r Row
		if json.Unmarshal([]byte(e.s("result")), &r) != nil {
			continue
		}
		if e.s("kind") == "save_note" {
			if n := notes[r.n("note")]; n != nil {
				if r["handoff"] == true {
					n["handoff"] = true
				}
				if r["check"] != nil {
					n["check"] = r["check"]
				}
			}
		} else if n := notes[r.n("artifact")]; n != nil && n.n("issue_id") == e.n("issue_id") && n.s("evidence_ref") == r.s("oid") {
			n["check"] = r["stage"]
		}
	}
}

// The action transaction rolls back the entire list on any invalid receipt.
func (x *Action) handleBatch() {
	var ids []int64
	require(x.c["event"] == nil && json.Unmarshal([]byte(jsonText(x.c["events"])), &ids) == nil && len(ids) > 0 && len(ids) <= 100, "请指定一至一百条已核对的通知，不能混用单条编号")
	seen := map[int64]bool{}
	for _, id := range ids {
		require(id > 0 && !seen[id], "请核对通知编号，不能重复")
		seen[id] = true
		x.exec(`update delivery set delivered_at=coalesce(delivered_at,unixepoch()),handled_at=coalesce(handled_at,unixepoch()),retry_at=null where project_id=? and receiver_id=? and event_id=?`, x.p, x.id, id)
		require(x.one("select changes() n").n("n") == 1, "未找到本题通知，请重新核对")
	}
	x.res["event_ids"] = ids
}
