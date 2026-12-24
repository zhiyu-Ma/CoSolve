package main

// awaitProvider runs after command has drained older events, in the same
// transaction as the dependency check and any new one-shot subscription.
func (x *Action) awaitProvider() {
	provider := x.c.n("provider")
	kind := required(x.c, "kind")
	require(x.owns(x.id), "仅当前问题负责人可以等待")
	require(kind == "resolved" || kind == "git", "等待条件须为 resolved 或 git")
	i := x.one(`select i.* from dependency d join issue i on i.project_id=d.project_id and i.id=d.provider_id
 where d.project_id=? and d.consumer_id=? and d.provider_id=?`, x.p, x.id, provider)
	require(i != nil, "请先建立本项目内的依赖")
	x.res["provider"], x.res["kind"] = provider, kind
	x.res["definition_rev"] = i.n("definition_rev")
	if kind == "resolved" && i.s("state") == "resolved" && i.n("resolved_rev") == i.n("definition_rev") {
		x.res["ready"] = true
		x.res["resolved_rev"] = i.n("resolved_rev")
		e := x.one(`select id,reason from activity where project_id=? and issue_id=? and kind in ('resolve','confirm_resolution') order by id desc limit 1`, x.p, provider)
		x.res["provider_event"], x.res["reason"] = e.n("id"), e.s("reason")
		return
	}
	if kind == "git" {
		// Any saved Git artifact qualifies. Its suitability for the current
		// definition and its adoption are separate decisions.
		n := x.one(`select n.id,n.event_id,s.oid,s.environment from note n join snapshot s on s.artifact=n.id
 where n.project_id=? and n.issue_id=? and n.kind='artifact' order by n.id desc limit 1`, x.p, provider)
		if n != nil {
			x.res["ready"] = true
			x.res["artifact"], x.res["oid"] = n.n("id"), n.s("oid")
			x.res["provider_event"], x.res["environment"] = n.n("event_id"), n.n("environment")
			return
		}
	}
	require(i.s("state") != "terminated", "提供方已终止，无法继续等待")
	eventKind := "await:" + kind
	id := x.one(`select id from subscription where project_id=? and receiver_id=? and source_kind='issue'
 and source_id=? and event_kind=? and mode='wake' and once_only=1 and disabled_at is null`, x.p, x.id, provider, eventKind).n("id")
	if id == 0 {
		id = x.exec(`insert into subscription(project_id,receiver_id,source_id,event_kind,mode,once_only)
 values(?,?,?,?,'wake',1)`, x.p, x.id, provider, eventKind)
	}
	x.res["ready"], x.res["subscription"] = false, id
}

// dispatchAwait handles only the synthetic conditions, leaving ordinary
// subscriptions (including wildcards) to dispatch. Match the exact note event.
func (t Tx) dispatchAwait(a Row) {
	p, id, event := a.n("project_id"), a.n("issue_id"), a.n("id")
	var kind string
	switch a.s("kind") {
	case "resolve", "confirm_resolution":
		if !t.has("select 1 from issue where project_id=? and id=? and state='resolved' and resolved_rev=definition_rev", p, id) {
			return
		}
		kind = "await:resolved"
	case "save_note":
		if !t.has(`select 1 from note n join snapshot s on s.artifact=n.id
 where n.project_id=? and n.issue_id=? and n.event_id=? and n.kind='artifact'`, p, id, event) {
			return
		}
		kind = "await:git"
	default:
		return
	}
	for _, s := range t.all(`select id,receiver_id from subscription where project_id=? and source_kind='issue' and source_id=?
 and event_kind=? and mode='wake' and once_only=1 and disabled_at is null`, p, id, kind) {
		t.deliver(event, s.n("receiver_id"), "wake", s.n("id"))
	}
}
