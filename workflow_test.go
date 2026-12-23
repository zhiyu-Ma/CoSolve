package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type suite struct {
	*App
	t    *testing.T
	user string
}

func setup(t *testing.T) *suite {
	a := open(t.TempDir())
	t.Cleanup(a.close)
	s := &suite{a, t, "lead"}
	a.tx(func(tx Tx) { tx.exec("insert into account values('peer','test'),('lead','test')") })
	s.do("project", 0, Row{"name": "Alpha"})
	s.do("member", 0, Row{"name": "peer"})
	s.do("goal", 0, Row{"title": "缓存", "criteria": "800ms", "person": 1})
	return s
}
func (s *suite) one(q string, args ...any) Row {
	var r Row
	s.tx(func(t Tx) { r = t.one(q, args...) })
	return r
}
func (s *suite) issue(i int64) Row { return s.one("select * from issue where id=?", i) }
func (s *suite) req(op string, i int64, args Row) Row {
	c := Row{"action": op, "project": 1, "issue": i, "version": s.issue(i).n("version"), "command": token(), "reason": "复查测试证据"}
	for k, v := range args {
		c[k] = v
	}
	return c
}
func (s *suite) do(op string, i int64, args Row) Row {
	s.t.Helper()
	var r Row
	e := protect(func() { r = s.command(Identity{User: s.user}, s.req(op, i, args)) })
	if e != nil {
		s.t.Fatalf("%s #%d %v", op, i, e)
	}
	return r
}
func (s *suite) deny(op string, i int64, args Row) {
	s.t.Helper()
	e := protect(func() { s.command(Identity{User: s.user}, s.req(op, i, args)) })
	if e == nil {
		s.t.Fatal("unexpected success", op)
	}
	s.t.Log("rejected", op, e)
}
func (s *suite) assert(ok bool, msg string) {
	s.t.Helper()
	if !ok {
		s.t.Fatal(msg)
	}
	s.t.Log(msg)
}
func TestA01A04A05B04(t *testing.T) {
	s := setup(t)
	s.do("report_progress", 1, Row{"reason": "已解决"})
	s.assert(s.issue(1).s("state") == "active", "text leaves root active")
	s.deny("resolve", 1, Row{"reason": " "})
	s.do("resolve", 1, nil)
	s.do("redefine", 1, Row{"title": "缓存", "criteria": "600ms"})
	s.assert(s.one("select * from resolution_review").n("resolved_rev") == 1, "800 → 600 review required, v1 retained")
	s.do("confirm_resolution", 1, nil)
	s.assert(s.issue(1).n("resolved_rev") == 2, "v2 confirmed")
	s.do("redefine", 1, Row{"title": "缓存", "criteria": "500ms"})
	s.do("reopen", 1, nil)
	s.assert(s.issue(1).s("state") == "active", "reopened by owner")
}
func TestB02B05A11A12B06(t *testing.T) {
	s := setup(t)
	s.do("project", 0, Row{"name": "Private"})
	s.do("save_note", 1, Row{"kind": "overview", "key": "overview", "body": "旧结论", "evidence": "run 23"})
	s.do("child", 1, Row{"title": "内层", "criteria": "测试通过", "person": 1})
	s.do("goal", 0, Row{"title": "另一目标", "criteria": "可查", "person": 2})
	old := s.req("resolve", 1, nil)
	q := s.do("assign", 1, Row{"person": 2}).n("request")
	s.assert(s.issue(1).n("owner_id") == 1, "pending invitation retains owner")
	s.user = "peer"
	data := s.read(Identity{User: "peer"}, 1)
	s.assert(len(data["projects"].([]Row)) == 1, "private project hidden")
	s.deny("settings", 0, Row{"seconds": 300})
	s.deny("save_note", 1, Row{"kind": "overview", "key": "overview", "body": "other"})
	s.do("accept", 3, Row{"request": s.one("select id from pending_request where issue_id=3").n("id")})
	deadline := s.issue(1).n("next_feedback_at")
	s.do("send_feedback", 1, Row{"origin": 3, "reason": "反证"})
	s.assert(s.one("select * from dependency") == nil && s.issue(1).n("next_feedback_at") == deadline, "feedback creates no dependency and preserves deadline")
	s.deny("pause", 1, nil)
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- protect(func() { s.command(Identity{User: "peer"}, s.req("accept", 1, Row{"request": q})) })
		}()
	}
	wg.Wait()
	s.assert((<-results == nil) != (<-results == nil), "concurrent acceptance exactly once")
	s.assert(s.issue(1).n("owner_epoch") == 2, "handoff epoch 2")
	s.assert(protect(func() { s.command(Identity{User: "lead"}, old) }) != nil, "previous identity rejected")
	s.do("save_note", 1, Row{"kind": "overview", "key": "overview", "body": "更正"})
	s.assert(s.one("select evidence_ref from note where rev=1").s("evidence_ref") == "run 23", "prior evidence retained")
	s.user = "lead"
	s.deny("disable", 0, Row{"person": 2})
	s.do("permission", 0, Row{"person": 2, "permission": "manage_settings", "on": 1})
	s.user = "peer"
	s.do("settings", 0, Row{"seconds": 3600})
	s.user = "lead"
	s.do("permission", 0, Row{"person": 2, "permission": "manage_settings", "on": 0})
	s.user = "peer"
	s.deny("settings", 0, Row{"seconds": 600})
}
func TestA07A09A10B07(t *testing.T) {
	s := setup(t)
	s.do("child", 1, Row{"title": "下层", "criteria": "验收", "person": 1})
	s.do("depend", 1, Row{"provider": 2})
	s.do("subscribe", 1, Row{"source": "issue", "provider": 2, "event_kind": "reopen", "mode": "wake"})
	s.do("subscribe", 1, Row{"source": "external", "ref": "lab", "event_kind": "done", "mode": "notify"})
	s.do("subscribe", 1, Row{"source": "timer", "event_kind": "check", "next": now() + 200, "mode": "notify"})
	s.do("resolve", 1, nil)
	s.do("resolve", 2, nil)
	event := s.do("reopen", 2, nil).n("event")
	s.tick()
	s.tick()
	s.assert(s.issue(1).s("state") == "resolved" && s.one("select mode from delivery where event_id=? and receiver_id=1", event).s("mode") == "wake", "parent resolved, child reopened, parent notified once")
	s.assert(s.one("select * from dependency") != nil, "one-shot subscription preserves dependency")
	s.do("unlink", 1, Row{"provider": 2})
	s.assert(s.one("select count(*) n from subscription").n("n") == 2, "timer and external remain")
	s.do("pause", 2, nil)
	s.tx(func(tx Tx) { tx.exec("update issue set next_feedback_at=10 where id=2") })
	s.tick()
	s.assert(s.one("select id from pending_request where kind='reminder'") == nil, "pause suppresses reminders")
	s.do("resume", 2, nil)
	s.tx(func(tx Tx) { tx.exec("update issue set next_feedback_at=10 where id=2") })
	s.tick()
	s.tick()
	s.tx(func(tx Tx) { tx.exec("update request set due_at=1 where kind='reminder'") })
	s.tick()
	s.tick()
	s.assert(s.one("select count(*) n from request where kind='reminder'").n("n") == 1 && s.one("select count(*) n from request where kind='escalation' and to_issue_id=1").n("n") == 1, "one reminder and one escalation")
}
func (s *suite) repo() string {
	repo := filepath.Join(s.dir, "fixture.git")
	bare(repo)
	path := filepath.Join(s.dir, "test.json")
	check(os.WriteFile(path, []byte(jsonText(Config{Profiles: map[string]Profile{"test": {Image: "test"}}, Targets: map[string]Target{"sample": {Project: 1, Repo: repo, Branch: "refs/heads/main"}}})), 0600))
	s.t.Setenv("COLLAB_CONFIG", path)
	s.do("register", 0, Row{"ref": "sample"})
	return repo
}
func TestB11B12(t *testing.T) {
	s := setup(t)
	s.repo()
	for i := int64(1); i <= 2; i++ {
		s.do("child", i, Row{"title": fmt.Sprint(i), "criteria": "ok", "person": 1})
	}
	terms := Row{"environment": 1, "operation": "apply", "resource": "refs/heads/main", "delegate": 1}
	g := s.do("grant", 1, terms).n("grant")
	q := s.do("request_grant", 3, terms).n("request")
	s.assert(s.one("select * from pending_request where id=?", q).n("to_issue_id") == 1, "route past unqualified parent")
	s.do("decline_grant", 3, Row{"request": q})
	s.assert(s.one("select * from pending_request where id=?", q) == nil, "decline final")
	q = s.do("request_grant", 3, terms).n("request")
	child := s.do("approve_grant", 3, Row{"request": q}).n("grant")
	independent := s.do("grant", 3, terms).n("grant")
	q = s.do("request_grant", 3, terms).n("request")
	s.do("pause", 1, nil)
	s.assert(s.one("select * from effective_grant where id=?", child) != nil, "pause preserves existing grants")
	s.do("revoke", 1, Row{"grant": g})
	s.assert(s.one("select to_person_id from pending_request where id=?", q).n("to_person_id") == 1, "lost eligibility rerouted to creator")
	s.assert(s.one("select * from effective_grant where id=?", child) == nil && s.one("select * from effective_grant where id=?", independent) != nil, "independent grant survives")
}
func TestA08B09B10(t *testing.T) {
	s := setup(t)
	s.repo()
	s.do("agent", 0, Row{"ref": "test", "name": "test"})
	s.do("assign", 1, Row{"person": 3})
	for _, mode := range []string{"notify", "wake"} {
		s.tx(func(tx Tx) {
			tx.exec("insert into subscription(project_id,receiver_id,source_kind,external_ref,event_kind,mode) values(1,1,'external','lab',?,?)", mode, mode)
		})
		c := s.req("external", 0, Row{"ref": "lab", "event_kind": mode})
		for range 2 {
			s.command(Identity{User: "lead"}, c)
		}
		s.tx(func(tx Tx) { tx.schedule(); tx.schedule() })
		if mode == "notify" {
			s.assert(s.one("select * from run") == nil, "notify does not start")
		}
	}
	s.assert(s.one("select count(*) n from run").n("n") == 1, "duplicate wake starts one run")
	s.deny("start", 1, nil)
	s.tx(func(tx Tx) {
		tx.exec("update run set phase='running'")
		tx.exec("insert into run_auth values(1,?)", digest("key"))
	})
	a := Identity{Key: "key"}
	for _, op := range []string{"receive", "handle"} {
		s.command(a, s.req(op, 1, Row{"event": s.one("select event_id from delivery where mode='notify'").n("event_id")}))
	}
	s.assert(s.one("select * from delivery where handled_at is not null and delivered_at is not null") != nil, "delivery and handling separate")
	s.do("stop", 1, nil)
	s.deny("start", 1, nil)
	s.assert(protect(func() { s.read(a, 0) }) != nil, "old run key rejected")
	s.recoverRuns()
	s.assert(strings.Contains(s.one("select phase from run").s("phase"), "stopping"), "stopping reservation survives restart reconciliation")
}
