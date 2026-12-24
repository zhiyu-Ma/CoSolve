package main

func (a *App) read(id Identity, p int64) Row {
	return a.readProject(id, p, false)
}

func (a *App) readProject(id Identity, p int64, brief bool) Row {
	out := Row{"user": id.User, "version": version}
	targets := map[int64]Target{}
	a.tx(func(t Tx) {
		if id.Key == "" {
			projects := t.all("select j.* from project j join participant m on m.project_id=j.id where m.kind='human' and m.enabled and m.ref=? order by j.id", id.User)
			out["projects"] = projects
			if p == 0 {
				if len(projects) == 0 {
					return
				}
				p = projects[0].n("id")
			}
		}
		x := t.bind(id, p)
		p = x.p
		out["me"] = x.me
		out["origin"] = x.origin
		out["project"] = x.project
		for k, q := range map[string]string{
			"members":  "select id,name,kind,settings,is_default,enabled from participant",
			"issues":   "select i.*,r.title,r.scope,r.criteria from issue i join issue_revision r on r.issue_id=i.id and r.rev=i.definition_rev",
			"requests": "select r.*," + requestGroup + " decision_group,coalesce(r.to_person_id,i.owner_id) recipient_id,a.reason,a.actor_id,a.created_at,z.reason outcome,z.kind decision from request r join activity a on a.id=r.source_event_id left join activity z on z.id=r.close_event_id left join issue i on i.id=r.to_issue_id",
			"runs":     "select id,issue_id,agent_id,owner_epoch,phase,reminder_id,started_at,ended_at,exit_reason from run",
			"events":   "select id,issue_id,origin_issue_id,actor_id,run_id,kind,reason,result,created_at from activity",
			"notes":    "select * from note", "revisions": "select * from issue_revision", "permissions": "select * from project_permission", "deps": "select * from dependency", "deliveries": "select * from delivery", "subscriptions": "select * from subscription", "environments": "select e.*,(select branch from binding where environment=e.id) branch from environment e", "grants": `select access_grant.*,w.artifact,w.expected,w.writer,exists(select 1 from effective_grant g join issue i on i.id=g.issue_id where g.id=access_grant.id and (w.grant_id is null or w.epoch=i.owner_epoch)) valid from access_grant left join single_write w on w.grant_id=access_grant.id`, "selections": "select * from selection", "applications": "select * from apply_operation",
		} {
			prefix := ""
			if k == "issues" {
				prefix = "i."
			}
			if k == "requests" {
				prefix = "r."
			}
			out[k] = t.all(q+" where "+prefix+"project_id=? order by 1", p)
		}
		if id.Key == "" {
			out["server_time"] = now()
			for _, run := range out["runs"].([]Row) {
				if run.s("phase") == "running" && run["ended_at"] == nil {
					if signal, ok := a.signals.Load(run.n("id")); ok {
						run["signal"] = signal
					}
				}
			}
		}
		out["workspaces"] = t.all("select w.issue,w.environment,w.base,w.mode from workspace w join issue i on i.id=w.issue where i.project_id=?", p)
		columns := "s.*"
		if brief {
			columns = "s.artifact,s.environment,s.oid"
		}
		out["snapshots"] = t.all("select "+columns+" from snapshot s join note n on n.id=s.artifact where n.project_id=?", p)
		annotateHandoffs(out)
		out["waits"] = t.awaitStates(p)
		if id.Key == "" {
			checks := map[int64]bool{}
			for _, r := range out["selections"].([]Row) {
				checks[r.n("artifact")] = r.s("decision") == "adopt"
			}
			for _, r := range out["applications"].([]Row) {
				if r.s("stage") != "failed" {
					delete(checks, r.n("artifact_id"))
				}
			}
			for _, s := range out["snapshots"].([]Row) {
				if !checks[s.n("artifact")] {
					continue
				}
				s["relation"] = "unavailable"
				env := s.n("environment")
				if _, ok := targets[env]; !ok {
					_ = protect(func() { targets[env] = t.bound(p, env) })
				}
			}
		}
		// An unavailable optional verifier must not prevent access to project history.
		if envs := out["environments"].([]Row); len(envs) > 0 {
			_ = protect(func() {
				targets := config().Targets
				for _, env := range envs {
					d := targets[env.s("location")]
					if d.Project == p && env["retired_at"] == nil && imageID.MatchString(d.CheckImage) {
						env["can_check"] = true
					}
				}
			})
		}
	})
	a.observeTargets(out, targets)
	return out
}
