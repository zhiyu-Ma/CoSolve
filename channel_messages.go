package main

import (
	"context"
	"cosolve/internal/im"
	"fmt"
	"strconv"
	"strings"
)

func (r *connection) current(t Tx) bool {
	return r.ctx.Err() == nil && t.has("select 1 from feishu_channel where project=? and revision=? and enabled", r.project, r.revision)
}

// A private chat can only consume a one-time code or read project information.
func (r *connection) Receive(ctx context.Context, m im.Message) error {
	if m.App != r.app || m.Channel != "feishu" || m.Tenant == "" || m.User == "" || ctx.Err() != nil {
		return nil
	}
	var reply string
	err := protect(func() {
		r.a.tx(func(t Tx) {
			if !r.current(t) {
				return
			}
			t.exec(`insert into im_receipt(channel,app,tenant,event,message) values(?,?,?,?,?) on conflict do nothing`, m.Channel, m.App, m.Tenant, m.EventID, m.MessageID)
			if t.one("select changes() n").n("n") == 0 {
				return
			}
			link := func() Row {
				return t.one(`select p.id,p.name from feishu_member b join participant p on p.id=b.member and p.enabled
   where b.project=? and b.tenant=? and b.account=?`, r.project, m.Tenant, m.User)
			}
			member := link()
			parts := strings.Fields(m.Text)
			if len(parts) == 2 && parts[0] == "绑定" {
				if member != nil {
					reply = "这个飞书账号已绑定。更换前请先在网页解绑。"
					return
				}
				t.exec(`update feishu_member set account=?,tenant=?,code_hash=null,expires=null
    where project=? and code_hash=? and expires>unixepoch() and account is null
    and exists(select 1 from participant where id=member and enabled)`, m.User, m.Tenant, r.project, digest(parts[1]))
				member = link()
				if member == nil {
					reply = "绑定码无效或已过期，请到项目设置重新生成。"
					return
				}
				reply = "已绑定 CoSolve 成员「" + member.s("name") + "」。可在网页选择通知，或发送「我的待办」。"
				return
			}
			if member == nil {
				reply = "请在 CoSolve 的「项目设置 → 消息渠道」生成绑定码，复制整条指令发给我。"
				return
			}
			switch m.Text {
			case "绑定状态":
				reply = "已绑定 CoSolve 成员「" + member.s("name") + "」。"
			case "我的待办", "待办":
				rows := t.all(inbox+`select i.id,substr(v.title,1,60) title,q.kind,q.total from inbox q join issue i on i.id=q.issue_id
    join issue_revision v on v.issue_id=i.id and v.rev=i.definition_rev
    order by q.id desc limit 6`, r.project, member.n("id"))
				if len(rows) == 0 {
					reply = "目前没有待处理请求。"
					return
				}
				reply = "我的待办 · 请到网页办理"
				for i, b := range rows {
					if i == 5 {
						reply += "\n其余待办请到网页查看。"
						break
					}
					reply += fmt.Sprintf("\n%s · #%d %s", requestTitle(b), b.n("id"), b.s("title"))
				}
			default:
				reply = "可发送「绑定状态」「我的待办」或「任务 123」。请在网页上做决定。"
				if len(parts) == 2 && (parts[0] == "任务" || parts[0] == "进展") {
					n, _ := strconv.ParseInt(strings.TrimPrefix(parts[1], "#"), 10, 64)
					b := t.one(`select i.state,substr(v.title,1,80) title,
     (select substr(reason,1,160) from activity where issue_id=i.id and kind='report_progress' order by id desc limit 1) progress
     from issue i join issue_revision v on v.issue_id=i.id and i.definition_rev=v.rev where i.project_id=? and i.id=?`, r.project, n)
					if b == nil {
						reply = "项目中没有这个任务，请核对编号。"
						return
					}
					state := map[string]string{"active": "推进中", "resolved": "本项责任已完成，采用和应用情况请看网页", "terminated": "已终止", "paused": "已暂停"}
					reply = fmt.Sprintf("#%d %s\n%s", n, b.s("title"), state[b.s("state")])
					if h := t.one(`select n.id,json_extract(a.result,'$.handoff') internal from note n join activity a on a.id=n.event_id where n.project_id=? and n.issue_id=? and n.kind='artifact' order by n.id desc limit 1`, r.project, n); h.n("internal") == 1 {
						reply += "\n项目内交接"
						stage := t.one(checkState, r.project, n, h.n("id")).s("stage")
						if label := map[string]string{"queued": "等待复验", "running": "复验中", "passed": "复验通过", "failed": "复验未通过", "interrupted": "复验中断", "unconfigured": "未配置复验"}[stage]; label != "" {
							reply += " · " + label
						}
					}
					for _, wait := range t.awaitStates(r.project) {
						if wait.n("receiver_id") == n {
							reply += "\n" + map[string]string{"ready": "可继续", "blocked": "等待异常", "waiting": "等待中"}[wait.s("status")]
						}
					}
					if b.s("progress") != "" {
						reply += "\n最近汇报 · " + b.s("progress")
					}
				}
			}
		})
	})
	if err != nil || reply == "" {
		return err
	}
	return r.client.Reply(ctx, m, reply)
}

func requestTitle(r Row) string {
	if r.n("total") > 1 {
		return fmt.Sprintf("同一任务 · %d 个选择", r.n("total"))
	}
	kind := r.s("kind")
	return map[string]string{"invite": "负责邀请", "adoption": "成果取舍", "grant": "授权申请", "reminder": "待反馈", "escalation": "上层取舍", "evaluation": "目标评价"}[kind]
}

// One outstanding message per member per tick. Re-check membership, routing and
// subscriptions before sending. Never hold a database transaction across HTTP.
func (r *connection) notify() {
	_ = protect(func() {
		var members []Row
		r.a.tx(func(t Tx) {
			members = t.all("select member from feishu_member where project=? and (todo is not null or progress is not null)", r.project)
		})
		for _, m := range members {
			if r.ctx.Err() != nil {
				return
			}
			person := m.n("member")
			var b, event Row
			r.a.tx(func(t Tx) {
				if !r.current(t) {
					return
				}
				b = t.one(`select b.* from feishu_member b join participant p on p.id=b.member and p.enabled where b.project=? and b.member=?`, r.project, person)
				if b == nil {
					return
				}
				event = t.one(inbox+`select a.id,i.id issue,substr(v.title,1,80) title,q.kind,q.total,substr(a.reason,1,160) progress
    from activity a join issue i on i.id=a.issue_id join issue_revision v on v.issue_id=i.id and v.rev=i.definition_rev
    left join inbox q on q.source_event_id=a.id and a.id>?
    left join issue parent on parent.id=i.parent_id
    where a.project_id=? and a.id>min(coalesce(?,?,0),coalesce(?,?,0)) and
    (q.id is not null or (a.kind='report_progress' and a.id>? and ? in (i.owner_id,i.decision_person_id,parent.owner_id,parent.decision_person_id)))
    order by a.id limit 1`, r.project, person, b["todo"], r.project, b["todo"], b["progress"], b["progress"], b["todo"], b["progress"], person)
			})
			if event == nil {
				continue
			}
			title := fmt.Sprintf("#%d %s", event.n("issue"), event.s("title"))
			body := "进展 · " + title + "\n" + event.s("progress")
			if event.s("kind") != "" {
				body = "待我处理 · " + requestTitle(event) + "\n" + title + "\n请到 CoSolve 网页办理。"
			}
			id := digest(fmt.Sprintf("%s/%s/%d/%d", r.app, b.s("account"), person, event.n("id")))[:32]
			err := r.client.Send(r.ctx, b.s("account"), body, id)
			r.a.tx(func(t Tx) {
				if !r.current(t) {
					return
				}
				n := event.n("id")
				t.exec(`update feishu_member set failed=?,todo=case when ? then max(todo,?) else todo end,
    progress=case when ? then max(progress,?) else progress end
    where project=? and member=? and tenant=? and account=? and todo is ? and progress is ?`,
					err != nil, err == nil, n, err == nil, n, r.project, person, b.s("tenant"), b.s("account"), b["todo"], b["progress"])
			})
		}
	})
}
