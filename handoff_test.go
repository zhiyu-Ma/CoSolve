package main

import (
	"os"
	"strings"
	"testing"
)

func TestHandoffAttention(t *testing.T) {
	s, _ := collaborationRepo(t)
	s.do("agent", 0, Row{"ref": "test", "name": "general"})
	for _, key := range []string{"one", "two"} {
		r := s.do("delegate_task", 1, Row{"title": key, "scope": "隔离", "criteria": "通过", "person": 3, "environment": 1, "mode": "write"})
		id := r.n("issue")
		s.do("depend", 1, Row{"provider": id})
		s.tx(func(tx Tx) {
			tx.exec("update run set phase='running' where id=?", r.n("run"))
			tx.exec("insert into run_auth values(?,?)", r.n("run"), digest(key))
		})
		path := s.work(s.one("select folder from workspace where issue=?", id).s("folder"))
		hash := commitFile(path, key)
		note := s.command(Identity{Key: key}, s.req("save_note", id, Row{"kind": "artifact", "body": "可整合", "key": "code", "git": 1, "evidence": hash}))
		v := s.do("await_provider", 1, Row{"kind": "check", "provider": id, "artifact": note.n("note")})
		s.assert(v.s("stage") == "unconfigured" && v["ready"] == true, "explicit missing configuration")
	}
	ready := s.do("await_provider", 1, Row{"kind": "git", "providers": []int64{2, 3}})
	root := s.work(s.one("select folder from workspace where issue=1").s("folder"))
	for _, item := range ready["items"].([]Row) {
		receipt := s.do("collect_artifact", 1, Row{"provider": item.n("provider"), "artifact": item.n("artifact"), "expected": item.s("oid")})
		s.assert(receipt["imported"] == true && git(root, "rev-parse", receipt.s("ref")) == item.s("oid"), "exact import")
		if item.n("provider") == 2 {
			git(root, "merge", "--ff-only", item.s("oid"))
		}
	}
	final := s.do("save_note", 1, Row{"kind": "artifact", "body": "最终候选", "evidence": git(root, "rev-parse", "HEAD"), "git": 1, "key": "code"})
	sources := final["sources"].([]Row)
	s.assert(len(sources) == 1 && sources[0].n("provider") == 2, "only included source in final ancestry")
	s.do("resolve", 1, nil)
	counts := s.one("select count(*) n,count(distinct " + requestGroup + ") groups_n from pending_request r where kind in ('adoption','evaluation')")
	t.Log(counts)
	s.assert(counts.n("n") == 2 && counts.n("groups_n") == 1, "only final review")
	s.assert(s.one(inbox+"select count(*) n from inbox", 1, 1).n("n") == 1, "IM counts the same group")
	state := s.read(Identity{User: "lead"}, 1)
	for _, n := range state["notes"].([]Row) {
		if n.n("issue_id") != 1 {
			s.assert(n["handoff"] == true && n.s("check") == "unconfigured", "included and omitted versions retained")
		}
	}
	s.assert(s.one("select * from selection") == nil, "no implicit selection")
	r := s.command(Identity{Key: "one"}, s.req("save_note", 2, Row{"kind": "artifact", "key": "special", "body": "独立交付", "evidence": "报告", "independent": 1}))
	s.assert(r.n("request") > 0 && s.one("select count(*) n from pending_request where kind='adoption'").n("n") == 2, "explicit exception preserves existing requests")
}

func TestInternalCheckFeedback(t *testing.T) {
	s, _ := collaborationRepo(t)
	cfg := config()
	d := cfg.Targets["sample"]
	d.CheckImage = "sha256:" + strings.Repeat("a", 64)
	cfg.Targets["sample"] = d
	check(os.WriteFile(os.Getenv("COLLAB_CONFIG"), []byte(jsonText(cfg)), 0600))
	s.do("agent", 0, Row{"ref": "test", "name": "general"})
	r := s.do("delegate_task", 1, Row{"title": "模块", "scope": "隔离", "criteria": "通过", "person": 3, "environment": 1, "mode": "write"})
	id := r.n("issue")
	s.do("depend", 1, Row{"provider": id})
	s.tx(func(tx Tx) {
		tx.exec("update run set phase='running' where id=?", r.n("run"))
		tx.exec("insert into run_auth values(?,?)", r.n("run"), digest("sample"))
	})
	path := s.work(s.one("select folder from workspace where issue=?", id).s("folder"))
	for _, stage := range []string{"failed", "interrupted", "passed"} {
		hash := commitFile(path, stage)
		note := s.command(Identity{Key: "sample"}, s.req("save_note", id, Row{"kind": "artifact", "body": "模块", "key": "code", "git": 1, "evidence": hash}))
		args := Row{"provider": id, "kind": "check", "artifact": note.n("note")}
		wait := s.do("await_provider", 1, args)
		waits := s.read(Identity{User: "lead"}, 1)["waits"].([]Row)
		s.assert(len(waits) == 1 && waits[0].s("kind") == "check" && waits[0].s("status") == "waiting", "visible wait")
		s.assert(wait["ready"] == false && wait.s("stage") == "queued" && wait.n("subscription") > 0, "queued without human request")
		s.tx(func(tx Tx) { s.assert(tx.nextCheck(s.App) != nil, "starts without adoption") })
		s.assert(s.do("await_provider", 1, args).n("subscription") == wait.n("subscription"), "one wait")
		start := s.one(pendingChecks)
		s.finishCheck(start.n("id"), stage, "测试回执", "")
		got := s.do("await_provider", 1, args)
		s.assert(got["ready"] == true && got.s("stage") == stage && got.s("oid") == hash, "exact outcome "+stage)
		s.assert(s.one("select mode from delivery where receiver_id=1 and event_id=?", got.n("provider_event")).s("mode") == "wake", "consumer wake")
		s.do("handle", 1, Row{"event": got.n("provider_event")})
	}
	s.assert(s.one("select * from request where kind='adoption'") == nil, "independent of approval")
}

func TestHandleSelectedEvents(t *testing.T) {
	s := setup(t)
	s.do("child", 1, Row{"person": 1, "title": "提供方", "criteria": "通过"})
	var ids []int64
	for i := 0; i < 11; i++ {
		ids = append(ids, s.do("report_progress", 2, nil).n("event"))
	}
	s.tx(func(tx Tx) { tx.dispatch(); tx.deliver(ids[0], 2, "notify", 0) })
	s.deny("handle", 1, Row{"events": []int64{ids[0], 99999}})
	s.deny("handle", 1, Row{"events": []int64{ids[0], ids[0]}})
	s.deny("handle", 1, Row{"events": []int64{ids[0]}, "event": ids[1]})
	s.deny("handle", 2, Row{"events": []int64{ids[1]}})
	s.assert(s.one("select count(*) n from delivery where handled_at is not null").n("n") == 0, "invalid batch is atomic")
	c := s.req("handle", 1, Row{"events": ids[:10]})
	r := s.command(Identity{User: "lead"}, c)
	s.assert(r.n("event") == s.command(Identity{User: "lead"}, c).n("event"), "batch replay")
	s.assert(s.one("select count(*) n from delivery where receiver_id=1 and handled_at is not null").n("n") == 10, "ten explicit receipts")
	s.assert(s.one("select * from delivery where receiver_id=1 and event_id=? and handled_at is null", ids[10]) != nil && s.one("select * from delivery where receiver_id=2 and event_id=? and handled_at is null", ids[0]) != nil, "other notifications untouched")
}
