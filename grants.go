package main

func (t Tx) route(r Row) (any, any, any) {
	d := t.one(`select * from delegation_option where applicant_id=? and environment_id=? and resource=? and operation=? and approver_id in (select human_id from participant where enabled) order by depth,source_grant_id limit 1`, r.n("issue_id"), r.n("environment_id"), r.s("resource"), r.s("operation"))
	if d != nil {
		return nil, d["approver_issue_id"], d["source_grant_id"]
	}
	return t.one("select creator_id from project where id=?", r.n("project_id"))["creator_id"], nil, nil
}
func (t Tx) reroute() {
	for _, r := range t.all("select * from pending_request where kind='grant' and source_grant_id is not null") {
		if t.has("select 1 from delegation_option where applicant_id=? and source_grant_id=? and approver_id in (select human_id from participant where enabled)", r.n("issue_id"), r.n("source_grant_id")) {
			continue
		}
		person, issue, g := t.route(r)
		t.exec("update request set to_person_id=?,to_issue_id=?,source_grant_id=? where id=?", person, issue, g, r.n("id"))
		t.system(r.n("project_id"), r.n("issue_id"), "reroute", "原授权来源不可办理，已重新路由")
	}
}
func (x *Action) terms() Row {
	c := x.c
	d := x.bound(x.p, c.n("environment"))
	op := required(c, "operation")
	resource := required(c, "resource")
	if op == "apply" {
		require(resource == d.Branch, "仅允许登记的目标分支")
	}
	require(c.n("until") == 0 || c.n("until") > now(), "有效期已过")
	return Row{"project_id": x.p, "issue_id": x.id, "environment_id": c.n("environment"), "operation": op, "resource": resource, "requested_until": null(c.n("until")), "source_grant_id": null(c.n("grant"))}
}
func (x *Action) requestGrant() {
	required(x.c, "reason")
	r := x.terms()
	scope := x.singleTerms(r)
	person, issue, g := x.route(r)
	x.res["request"] = x.exec(`insert into request(project_id,issue_id,kind,to_person_id,to_issue_id,source_event_id,environment_id,operation,resource,requested_until,source_grant_id)
 values(?,?,'grant',?,?,?,?,?,?,?,?)`, x.p, x.id, person, issue, x.event, r["environment_id"], r["operation"], r["resource"], r["requested_until"], g)
	if scope != nil {
		x.exec("update request set details=? where id=?", jsonText(scope), x.res["request"])
	}
}
func (x *Action) grantDecision(r Row) {
	require(x.op == "approve_grant" || x.op == "decline_grant", "请批准或拒绝授权")
	if r.n("source_grant_id") != 0 {
		require(x.has("select 1 from delegation_option where applicant_id=? and source_grant_id=?", x.id, r.n("source_grant_id")), "授权来源已变化，请刷新")
	} else {
		require(x.can("grant_resources"), "已无资源管理权限")
	}
	if x.op == "approve_grant" {
		x.grant(r)
	}
}
func (x *Action) grant(r Row) {
	if r == nil {
		r = x.terms()
	}
	expiry := x.c.n("until")
	if expiry == 0 {
		expiry = r.n("requested_until")
	}
	scope := x.scopeOf(r)
	if scope != nil {
		require(x.c.n("delegate") == 0, "单次授权不能下放")
		if expiry == 0 {
			expiry = now() + 1800
		}
		require(expiry > now() && expiry <= now()+86400, "请设置 24 小时内的单次授权")
	}
	if g := r.n("source_grant_id"); g > 0 {
		parent := x.one("select * from effective_grant where id=?", g)
		require(x.owns(parent.n("issue_id")), "仅有效来源的当前负责人可以下放")
		if expiry == 0 {
			expiry = parent.n("expires_at")
		}
	} else {
		require(x.can("grant_resources"), "需要资源管理权限")
	}
	x.res["grant"] = x.exec(`insert into access_grant(project_id,issue_id,environment_id,operation,resource,approved_by,granted_at,expires_at,source_grant_id,can_delegate,request_id)
 values(?,?,?,?,?,?,unixepoch(),?,?,?,?)`, x.p, x.id, r["environment_id"], r["operation"], r["resource"], x.me, null(expiry), r["source_grant_id"], x.c.n("delegate"), r["id"])
	if scope != nil {
		x.exec("insert into single_write values(?,?,?,?,?)", x.res["grant"], scope["artifact"], scope["expected"], scope["writer"], scope["epoch"])
	}
}
func (x *Action) revoke() {
	r := x.one("select * from access_grant where id=? and issue_id=? and revoked_at is null", x.c.n("grant"), x.id)
	require(r != nil && (x.can("grant_resources") || x.owns(x.one("select issue_id from access_grant where id=?", r.n("source_grant_id")).n("issue_id"))), "无权收回该授权")
	required(x.c, "reason")
	x.exec("update access_grant set revoked_at=unixepoch() where id=?", r.n("id"))
	x.reroute()
	x.res["grant"] = r.n("id")
}
