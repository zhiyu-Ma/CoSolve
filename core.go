package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

func (a *App) command(auth Identity, c Row) Row {
	a.gate.Lock()
	defer a.gate.Unlock()
	var res Row
	var post func()
	pre := a.prepare(auth, c)
	committed := false
	defer func() {
		if committed {
			return
		}
		if pre.folder != "" {
			os.RemoveAll(a.work(pre.folder))
		}
		if pre.destination != "" {
			os.Remove(filepath.Join(a.work(pre.destination), pre.receipt.s("file")))
		}
	}()
	a.tx(func(t Tx) {
		op := required(c, "action")
		require(auth.Key == "" || !humanDecision(op), "请提交建议，由人确认决定")
		decisionReason(c)
		switch op {
		case "resolve", "reopen", "pause", "resume", "terminate", "redefine", "confirm_resolution", "adopt", "decline_result", "request_grant", "decline_grant":
			require(strings.TrimSpace(c.s("reason")) != "", "请填写决定理由")
		}
		if op == "project" && auth.User != "" {
			res = t.create(auth.User, c)
			return
		}
		x := t.bind(auth, c.n("project"))
		x.pre = pre
		x.op = op
		x.c = c
		x.id = c.n("issue")
		x.res = Row{}
		if x.run == 0 {
			x.origin = c.n("origin")
			if x.origin != 0 {
				require(t.has("select 1 from issue where id=? and project_id=? and owner_id=? and state in ('active','resolved')", x.origin, x.p, x.me), "无权从该问题操作")
			}
		}
		if x.id != 0 {
			x.issue = t.one("select * from issue where project_id=? and id=?", x.p, x.id)
			require(x.issue != nil, "找不到当前问题")
			if x.run == 0 && x.origin == 0 && x.issue.n("owner_id") == x.me {
				x.origin = x.id
			}
		}
		if c.n("request") > 0 && x.run == 0 {
			r := x.one("select * from request where id=? and issue_id=? and project_id=?", c.n("request"), x.id, x.p)
			if r.n("to_issue_id") > 0 && x.has("select 1 from issue where id=? and owner_id=?", r.n("to_issue_id"), x.me) {
				x.origin = r.n("to_issue_id")
			}
		}
		x.event, res = t.record(x.p, x.me, x.run, x.origin, x.id, c)
		if res != nil {
			return
		}
		// Deliver older events against the subscriptions and state that existed
		// before this command. A new subscription must not replay past changes.
		t.dispatch()
		if x.id != 0 && op != "send_feedback" {
			require(c.n("version") == x.issue.n("version"), "问题已变化，请刷新后核对")
		}
		switch {
		case op == "delegate_task":
			x.delegateTask(a, &post)
			if c.n("independent") == 0 {
				x.res["handoff"] = true
			}
		case op == "plan":
			x.createPlan(a)
		case op == "goal" || op == "child":
			x.createIssue()
		case op == "register":
			x.register()
		case op == "external":
			require(x.can("manage_settings") && x.id == 0, "需要项目设置权限")
			required(c, "ref")
			required(c, "event_kind")
			required(c, "reason")
		case x.id == 0:
			x.admin()
		default:
			x.act(a, &post)
		}
		res = t.finish(x.event, x.res)
	})
	committed = true
	if post != nil {
		post()
	}
	return res
}
func (x *Action) owns(i int64) bool {
	return i > 0 && (x.run == 0 || x.origin == i) && x.has("select 1 from issue where id=? and project_id=? and owner_id=? and state in ('active','resolved')", i, x.p, x.me)
}
func (x *Action) upper() bool {
	if parent := x.issue.n("parent_id"); parent != 0 {
		return x.owns(parent)
	}
	return x.issue.n("decision_person_id") == x.me
}
func (x *Action) manage() bool {
	if x.issue.n("parent_id") == 0 {
		return x.can("manage_goals")
	}
	return x.upper()
}
func (x *Action) deadline() int64 { return now() + x.project.n("feedback_seconds") }
func (x *Action) definition(rev int64) {
	reason := x.c.s("reason")
	if rev == 1 {
		reason = "创建问题"
	} else {
		required(x.c, "reason")
	}
	x.exec("insert into issue_revision values(?,?,?,?,?,?,?,?,unixepoch())", x.p, x.id, rev, required(x.c, "title"), x.c.s("scope"), required(x.c, "criteria"), x.me, reason)
	x.res["definition_rev"] = rev
}
func (x *Action) createIssue() {
	var person int64
	if x.op == "goal" {
		require(x.id == 0 && x.can("manage_goals"), "需要目标管理权限")
		person = x.c.n("decision")
		if person == 0 {
			person = x.me
		}
		require(x.has("select 1 from participant where project_id=? and human_id=? and enabled", x.p, person), "需要人工决策人")
	} else {
		require(x.owns(x.id), "只有当前负责人可以拆分")
		if source := x.c.n("integration"); source != 0 {
			x.integrationSource(x.p, x.id, source)
			require(x.run == 0 && x.has("select 1 from participant where project_id=? and id=? and kind='agent' and enabled", x.p, x.c.n("person")), "请选择可用助手")
			require(!x.has(`select 1 from activity a join issue i on a.issue_id=i.id where a.project_id=? and i.parent_id=? and a.kind='child' and json_extract(a.result,'$.integration')=? and i.state!='terminated'`, x.p, x.id, source), "已有整合任务，请刷新查看进展")
			x.res["integration"] = source
		}
	}
	x.id = x.exec("insert into issue(project_id,parent_id,decision_person_id,created_at) values(?,?,?,unixepoch())", x.p, null(x.id), null(person))
	x.exec("update activity set issue_id=? where id=?", x.id, x.event)
	x.definition(1)
	x.res["issue"] = x.id
	x.issue = x.one("select * from issue where id=?", x.id)
	if x.c.n("person") != 0 {
		x.assign()
	}
}
func (x *Action) ask(kind string, person, issue int64, details Row) int64 {
	id := x.exec("insert into request(project_id,issue_id,kind,to_person_id,to_issue_id,source_event_id,details,due_at) values(?,?,?,?,?,?,?,?)", x.p, x.id, kind, null(person), null(issue), x.event, jsonText(details), x.deadline())
	x.res["request"] = id
	return id
}
func (x *Action) up(kind string, d Row) {
	x.ask(kind, x.issue.n("decision_person_id"), x.issue.n("parent_id"), d)
	if kind == "adoption" || kind == "escalation" {
		x.routeDecisions(x.p)
	}
}
func (x *Action) handoff(actor int64) {
	require(!x.has("select 1 from run where issue_id=? and ended_at is null", x.id), "旧实例尚未确认退出，请先停止")
	x.exec("update issue set owner_id=?,owner_epoch=owner_epoch+1,version=version+1,next_feedback_at=? where id=?", actor, x.deadline(), x.id)
	x.exec("delete from tracking where issue=?", x.id)
	x.routeDecisions(x.p)
	x.res["previous_owner"] = x.issue["owner_id"]
	x.res["previous_deadline"] = x.issue["next_feedback_at"]
	x.res["owner"] = actor
	x.res["epoch"] = x.issue.n("owner_epoch") + 1
}
func (x *Action) assign() {
	person := x.c.n("person")
	if person == -1 {
		person = x.one("select id from participant where is_default and enabled and project_id=?", x.p).n("id")
	}
	m := x.one("select *,json_extract(settings,'$.auto') auto from participant where id=? and enabled and project_id=?", person, x.p)
	require(m != nil && person != x.issue.n("owner_id"), "请选择另一名有效负责人")
	require(!x.has("select 1 from pending_request where issue_id=? and kind='invite'", x.id), "已有待处理邀请，请先撤回")
	if m.s("kind") == "agent" {
		require(config().Profiles[m.s("ref")].Image != "", "运行配置不可用")
	}
	if person == x.me && x.run == 0 || m.s("kind") == "agent" || m.n("auto") == 1 {
		x.handoff(person)
	} else {
		x.ask("invite", person, 0, Row{"epoch": x.issue.n("owner_epoch")})
	}
}
func (x *Action) decide() {
	r := x.one("select * from pending_request where id=? and issue_id=? and project_id=?", x.c.n("request"), x.id, x.p)
	require(r != nil, "该请求已处理或不存在")
	stage := "closed"
	if x.op == "withdraw" {
		require(r.s("kind") == "invite" && x.manage(), "无权撤回")
		stage = "cancelled"
	} else {
		require(r.n("recipient_id") == x.me && (r.n("to_issue_id") == 0 || x.owns(r.n("to_issue_id"))), "请求不属于当前身份")
		required(x.c, "reason")
		var d Row
		check(json.Unmarshal([]byte(r.s("details")), &d))
		switch r.s("kind") {
		case "invite":
			require(x.op == "accept" || x.op == "reject", "邀请操作不匹配")
			if x.op == "accept" {
				require(d.n("epoch") == x.issue.n("owner_epoch"), "原负责人已变化")
				x.handoff(x.me)
			}
		case "grant":
			x.grantDecision(r)
		case "adoption":
			require(x.op == "adopt" || x.op == "decline_result", "请决定是否采用")
			artifact := d.n("artifact")
			if x.op == "adopt" {
				x.verified(artifact)
				x.closeEarlier(r.n("id"))
			}
			x.exec("insert into selection values(?,?,?,?)", x.p, artifact, x.op, x.event)
			x.res["artifact"] = artifact
		case "evaluation", "escalation":
			require(x.op == "evaluate", "请提交上层判断")
		default:
			panic(invalid("请从负责人入口报告进展"))
		}
	}
	x.exec("update request set stage=?,close_event_id=? where id=?", stage, x.event, r.n("id"))
	x.res["request"] = r.n("id")
}
func (x *Action) act(a *App, post *func()) {
	c, i, id, op := x.c, x.issue, x.id, x.op
	owner, upper := x.owns(id), x.upper()
	state := i.s("state")
	active := state == "active" || state == "resolved"
	if op == "send_feedback" {
		required(c, "reason")
		return
	}
	if op == "revoke" {
		x.revoke()
		return
	}
	require(state != "terminated", "已终止，仅可查看或反馈")
	switch op {
	case "assign":
		require(x.manage(), "无权分配")
		x.assign()
	case "accept", "reject", "withdraw", "adopt", "decline_result", "approve_grant", "decline_grant", "evaluate":
		x.decide()
	case "redefine":
		require(x.manage(), "无权调整要求")
		x.definition(i.n("definition_rev") + 1)
		x.exec("update issue set definition_rev=definition_rev+1 where id=?", id)
	case "resolve", "reopen", "confirm_resolution", "pause", "resume", "terminate":
		required(c, "reason")
		rev := i.n("definition_rev")
		next := "active"
		switch op {
		case "resolve":
			require(owner && state == "active", "仅推进中的负责人能解决")
			next = "resolved"
		case "confirm_resolution":
			require(owner && state == "resolved" && rev != i.n("resolved_rev"), "无需复核")
			next = "resolved"
		case "reopen":
			require(owner && state == "resolved", "仅负责人能重开已解决问题")
		case "pause":
			require(upper && state == "active", "仅上层可暂停推进中的问题")
			next = "paused"
		case "resume":
			require(upper && state == "paused", "仅上层可恢复")
		case "terminate":
			require(upper, "仅上层可终止")
			next = "terminated"
		}
		var resolved, due any
		if next == "resolved" {
			resolved = rev
			if i.n("parent_id") == 0 {
				x.up("evaluation", Row{"revision": rev})
			}
		}
		if next == "active" {
			due = x.deadline()
		}
		x.exec("update issue set state=?,resolved_rev=?,next_feedback_at=? where id=?", next, resolved, due, id)
		x.exec("update request set stage='cancelled',close_event_id=? where issue_id=? and stage in ('open','processing') and kind='reminder'", x.event, id)
		if next == "paused" || next == "terminated" {
			x.stop()
			x.exec("update delivery set retry_at=null where receiver_id=?", id)
			if next == "terminated" {
				x.exec("update subscription set disabled_at=unixepoch() where receiver_id=?", id)
				x.exec("update request set stage='cancelled',close_event_id=? where stage in ('open','processing') and (issue_id=? or to_issue_id=?)", x.event, id, id)
			}
		}
		x.res["state"] = next
		x.res["definition_rev"] = rev
	case "start", "stop":
		require(upper || x.can("manage_agents"), "仅上层或 Agent 管理人可控制运行")
		if op == "stop" {
			x.stop()
		} else {
			require(active, "当前不可运行")
			x.res["run"] = x.reserve(0, x.c.s("reason"))
		}
	case "workspace", "recycle":
		require(owner || upper, "无权调整独立环境")
		a.workspace(x, post)
	case "verify_result":
		a.reserveCheck(x, post)
		return
	case "grant":
		x.grant(nil)
	default:
		require(owner || (op == "apply" || op == "request_grant") && x.run == 0 && x.writer(c.n("artifact")) == x.me, "仅当前问题负责人可以操作")
		switch op {
		case "await_provider":
			if c.s("kind") == "check" {
				x.awaitCheck()
			} else {
				x.awaitProvider()
			}
		case "collect_artifact":
			require(x.pre.receipt != nil, "缺少领取记录")
			x.res = x.pre.receipt
		case "report_progress":
			required(c, "reason")
			due := c.n("next")
			if due == 0 {
				due = x.deadline()
			}
			require(due > now(), "下次反馈须在将来")
			x.exec("update issue set next_feedback_at=? where id=?", due, id)
			x.exec("update request set stage='closed',close_event_id=? where issue_id=? and kind='reminder' and stage in ('open','processing')", x.event, id)
			x.exec("insert or replace into tracking(issue,reported) values(?,?)", id, x.event)
			x.res["next"] = due
		case "save_note":
			key, kind := required(c, "key"), required(c, "kind")
			rev := x.one("select coalesce(max(rev),0)+1 n from note where issue_id=? and note_key=?", id, key).n("n")
			n := x.exec("insert into note(project_id,issue_id,note_key,rev,kind,body,evidence_ref,context,event_id) values(?,?,?,?,?,?,?,?,?)", x.p, id, key, rev, kind, required(c, "body"), c.s("evidence"), c.s("context"), x.event)
			x.res["note"] = n
			x.res["revision"] = rev
			if kind == "artifact" {
				if c.n("git") == 1 {
					a.snapshot(x, n, post)
					if len(x.pre.sources) > 0 {
						x.res["sources"] = x.pre.sources
					}
				}
				if c.n("independent") == 0 && x.has(`select 1 from activity where project_id=? and issue_id=? and kind='delegate_task' and json_extract(result,'$.handoff')=1`, x.p, x.id) {
					x.res["handoff"] = true
				} else {
					x.up("adoption", Row{"artifact": n})
				}
				x.enqueueCheck(n)
			}
		case "depend", "unlink":
			other := c.n("provider")
			if op == "depend" {
				x.exec("insert into dependency values(?,?,?,?)", x.p, id, other, required(c, "reason"))
			} else {
				x.exec("delete from dependency where consumer_id=? and provider_id=?", id, other)
			}
		case "subscribe", "unsubscribe", "receive", "handle":
			x.subscription()
		case "request_grant":
			x.requestGrant()
		case "apply":
			a.apply(x, post)
		case "manual":
			require(x.has("select 1 from effective_grant where id=? and issue_id=? and operation!='apply'", c.n("grant"), id), "缺少有效权限")
			required(c, "reason")
			x.res["grant"] = c.n("grant")
		default:
			panic(invalid("不支持的操作 " + strings.TrimSpace(op)))
		}
	}
	// Management and author decisions invalidate stale edit forms. Delivery receipts do not.
	if op != "receive" && op != "handle" && op != "start" && op != "stop" {
		x.exec("update issue set version=version+1 where id=?", id)
	}
	x.res["version"] = x.one("select version from issue where id=?", id).n("version")
}
