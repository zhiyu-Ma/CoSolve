package main

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"
)

func (x *Action) subscription() {
	c := x.c
	switch x.op {
	case "subscribe":
		source := required(c, "source")
		require(source != "issue" || !strings.HasPrefix(c.s("event_kind"), "await:"), "请用 await_provider 登记等待")
		once := int64(1)
		if c["once"] != nil && c.n("once") == 0 {
			once = 0
		}
		var ref any
		if source == "external" {
			ref = required(c, "ref")
		}
		if source == "timer" {
			require(c.n("next") > now(), "请选择未来时间")
		}
		id := x.exec(`insert into subscription(project_id,receiver_id,source_kind,source_id,external_ref,event_kind,mode,once_only,next_at,period_seconds)
 values(?,?,?,?,?,?,?,?,?,?)`, x.p, x.id, source, null(c.n("provider")), ref, required(c, "event_kind"), required(c, "mode"), once, null(c.n("next")), null(c.n("period")))
		x.res["subscription"] = id
	case "unsubscribe":
		x.cancelAwait(x.one("select * from subscription where id=? and receiver_id=? and "+activeAwait, c.n("subscription"), x.id))
		x.exec("delete from subscription where id=? and receiver_id=?", c.n("subscription"), x.id)
	default:
		event := c.n("event")
		require(x.has("select 1 from delivery where event_id=? and receiver_id=?", event, x.id), "未找到该通知")
		x.exec("update delivery set delivered_at=coalesce(delivered_at,unixepoch()),retry_at=null where event_id=? and receiver_id=?", event, x.id)
		if x.op == "handle" {
			x.exec("update delivery set handled_at=coalesce(handled_at,unixepoch()) where event_id=? and receiver_id=?", event, x.id)
		}
		x.res["event_id"] = event
	}
}
func (t Tx) deliver(event, receiver int64, mode string, sub int64) {
	issue := t.one("select * from issue where id=?", receiver)
	if issue == nil {
		return
	}
	var retry any
	if mode == "wake" && (issue.s("state") == "active" || issue.s("state") == "resolved") {
		retry = now()
	}
	t.exec(`insert into delivery(project_id,event_id,receiver_id,mode,retry_at) values(?,?,?,?,?)
 on conflict do update set mode=case when excluded.mode='wake' or delivery.mode='record' then excluded.mode else delivery.mode end,
 retry_at=coalesce(delivery.retry_at,excluded.retry_at)`, issue.n("project_id"), event, receiver, mode, retry)
	if sub != 0 {
		if retry != nil {
			t.exec("insert or replace into wake values(?,?,?)", event, receiver, sub)
		}
		t.exec("update subscription set disabled_at=unixepoch(),next_at=null where id=? and once_only=1", sub)
	}
}
func (t Tx) dispatch() {
	for _, s := range t.all("select * from subscription where disabled_at is null and next_at<=unixepoch()") {
		e := t.system(s.n("project_id"), s.n("receiver_id"), "timer", s.s("event_kind"))
		t.deliver(e, s.n("receiver_id"), s.s("mode"), s.n("id"))
		t.exec("update subscription set next_at=unixepoch()+period_seconds where id=? and not once_only", s.n("id"))
	}
	for _, a := range t.all("select a.* from activity a join outbox o on o.event=a.id order by a.id") {
		e, id, k := a.n("id"), a.n("issue_id"), a.s("kind")
		p := a.n("project_id")
		var cmd Row
		check(json.Unmarshal([]byte(a.s("input_ref")), &cmd))
		if k == "send_feedback" || k == "adopt" || k == "decline_result" || k == "approve_grant" || k == "decline_grant" {
			t.deliver(e, id, "notify", 0)
		}
		if id != 0 {
			parent := t.one("select parent_id from issue where id=?", id).n("parent_id")
			switch k {
			case "reject", "accept", "reopen", "resolve", "pause", "resume", "terminate", "report_progress", "invite_due":
				if parent != 0 {
					t.deliver(e, parent, "notify", 0)
				}
			}
		}
		source := id
		if k == "send_feedback" {
			source = a.n("origin_issue_id")
		}
		for _, s := range t.all(`select * from subscription where project_id=? and disabled_at is null and (
 (source_kind='issue' and source_id=? and (event_kind=? or event_kind='*')) or
 (source_kind='external' and external_ref=? and event_kind=? and ?='external'))`, p, source, k, cmd.s("ref"), cmd.s("event_kind"), k) {
			if k != "send_feedback" || s.n("receiver_id") == id {
				t.deliver(e, s.n("receiver_id"), s.s("mode"), s.n("id"))
			}
		}
		if k == "resume" {
			t.exec(`update delivery set retry_at=unixepoch() where receiver_id=? and delivered_at is null
   and event_id in (select w.event from wake w join json_each(
    (select result from activity where issue_id=? and kind='pause' and id<? order by id desc limit 1),
    '$.pending_wakes') j on w.event=json_extract(j.value,'$.event') where w.receiver=?)`, id, id, e, id)
		}
		t.dispatchAwait(a)
		t.exec("delete from outbox where event=?", e)
	}
}
func (t Tx) schedule() {
	t.dispatch()
	t.reroute()
	for _, q := range t.all("select * from pending_request where kind='invite' and due_at<=unixepoch()") {
		t.system(q.n("project_id"), q.n("issue_id"), "invite_due", "邀请逾期，请本人和上层跟进")
		t.exec("update request set due_at=null,stage='processing' where id=?", q.n("id"))
	}
	for _, i := range t.all(`select i.*,m.kind,m.ref,m.enabled from issue i join participant m on i.owner_id=m.id where i.state in ('active','resolved')
 and not exists(select 1 from run where issue_id=i.id and ended_at is null)
 and (i.next_feedback_at<=unixepoch() or exists(select 1 from delivery where receiver_id=i.id and retry_at is not null) or exists(select 1 from pending_request where issue_id=i.id and kind='reminder'))`) {
		id, p := i.n("id"), i.n("project_id")
		x := Action{Tx: t, id: id, p: p, issue: i, project: t.one("select * from project where id=?", p), res: Row{}}
		wake := t.one("select d.* from delivery d join wake w on d.event_id=w.event and d.receiver_id=w.receiver where d.receiver_id=? and d.retry_at is not null", id)
		runnable := i.s("kind") == "agent" && i.n("enabled") != 0 && config().Profiles[i.s("ref")].Image != ""
		if wake != nil && runnable {
			x.reserve(0, fmt.Sprint("订阅事件 #", wake.n("event_id")))
			t.exec("update delivery set retry_at=null where receiver_id=?", id)
			continue
		}
		if wake == nil && t.has("select 1 from subscription where receiver_id=? and "+activeAwait, id) {
			continue
		}
		r := t.one("select * from pending_request where kind='reminder' and issue_id=?", id)
		if i.s("state") == "active" && i.n("next_feedback_at") != 0 && i.n("next_feedback_at") <= now() && r == nil {
			x.event = t.system(p, id, "reminder", "缺少本轮反馈，请补充进展")
			rid := x.ask("reminder", 0, id, Row{})
			r = t.one("select * from request where id=?", rid)
			t.exec("update issue set next_feedback_at=null where id=?", id)
		}
		if r != nil && r.n("due_at") <= now() {
			x.event = t.system(p, id, "escalation", "补充反馈仍未收到，请上层决定")
			t.exec("update request set stage='closed',close_event_id=? where id=?", x.event, r.n("id"))
			x.up("escalation", Row{})
			t.exec("update issue set next_feedback_at=null where id=?", id)
			t.exec("insert or replace into tracking(issue,escalated) values(?,1)", id)
			continue
		}
		if runnable && r != nil && !t.has("select 1 from run where reminder_id=?", r.n("id")) {
			x.reserve(r.n("id"), "请补充进展，避免重复工作")
		}
	}
}
func (a *App) tick() {
	var start, stop []Row
	var verify func()
	func() {
		a.gate.Lock()
		defer a.gate.Unlock()
		a.tx(func(t Tx) {
			t.schedule()
			verify = t.nextCheck(a)
			start = t.all("select * from run where phase='starting' and id not in(select id from launching)")
			for _, r := range start {
				t.exec("insert into launching values(?)", r.n("id"))
			}
			stop = t.all("select * from run where phase in ('stopping','unknown')")
		})
	}()
	if verify != nil {
		verify()
	}
	for _, r := range start {
		a.workers.Store(r.n("id"), true)
		go func() {
			defer a.workers.Delete(r.n("id"))
			a.launch(r)
		}()
	}
	for _, r := range stop {
		if stopContainer(r.s("runtime_ref")) {
			// A pending docker run may not have registered its name yet.
			// Only the worker may release its reservation while it is alive.
			if _, live := a.workers.Load(r.n("id")); !live {
				a.end(r, "", fmt.Errorf("重新核查退出"), true)
			}
		}
	}
}
func (a *App) recoverRuns() {
	a.tx(func(t Tx) {
		t.routeDecisions(0)
		t.exec("delete from run_auth")
		t.exec("update run set phase='unknown' where ended_at is null and phase!='stopping'")
	})
	a.reconcile()
	a.recoverChecks()
}
func (a *App) loop() {
	for {
		if err := protect(a.tick); err != nil {
			log.Print(err)
		}
		time.Sleep(1500 * time.Millisecond)
	}
}
