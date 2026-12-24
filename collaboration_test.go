package main

import (
	"os"
	"path/filepath"
	"testing"
)

func collaborationRepo(t *testing.T) (*suite, string) {
	s := setup(t)
	repo := s.repo()
	bare(repo)
	seed := filepath.Join(s.dir, "seed")
	git(s.dir, "init", "-b", "main", seed)
	base := commitFile(seed, "base")
	git(seed, "push", repo, "main")
	s.do("workspace", 1, Row{"environment": 1, "mode": "write"})
	return s, base
}

func TestDelegateTask(t *testing.T) {
	s, base := collaborationRepo(t)
	s.do("agent", 0, Row{"ref": "test", "name": "general"})
	args := Row{"title": "独立交付", "scope": "单个模块", "criteria": "测试通过", "person": 3, "environment": 1, "mode": "write"}
	s.user = "peer"
	s.deny("delegate_task", 1, args)
	s.user = "lead"
	args["person"] = 2
	s.deny("delegate_task", 1, args)
	args["person"] = 3
	c := s.req("delegate_task", 1, args)
	auth := Identity{User: "lead"}
	r := s.command(auth, c)
	again := s.command(auth, c)
	s.assert(r.n("issue") == 2 && r.n("version") == s.issue(2).n("version") && r.s("base") == base && r.n("run") > 0 && again.n("run") == r.n("run"), "one child workspace and run")
	s.assert(s.one("select count(distinct folder) n from workspace").n("n") == 2 && s.one("select count(*) n from run").n("n") == 1, "isolated and idempotent")
}

func TestCollectArtifact(t *testing.T) {
	s, base := collaborationRepo(t)
	s.do("child", 1, Row{"title": "模块", "person": 1, "criteria": "可用"})
	s.do("workspace", 2, Row{"environment": 1, "mode": "write"})
	path := func(i int) string { return s.work(s.one("select folder from workspace where issue=?", i).s("folder")) }
	oid := commitFile(path(2), "original")
	save := func(i int64, hash string) Row {
		return s.do("save_note", i, Row{"kind": "artifact", "git": 1, "key": "code", "body": "已测", "evidence": hash})
	}
	n := save(2, oid).n("note")
	save(2, commitFile(path(2), "later"))
	s.do("recycle", 2, Row{"confirm": base})
	args := Row{"provider": 2, "artifact": n, "expected": base}
	s.deny("collect_artifact", 1, args)
	args["expected"] = oid
	c := s.req("collect_artifact", 1, args)
	auth := Identity{User: "lead"}
	r := s.command(auth, c)
	s.assert(r.s("file") != "" && s.command(auth, c).s("file") == r.s("file"), "replay returns same file")
	w := path(1)
	git(w, "bundle", "verify", r.s("file"))
	git(w, "fetch", "./"+r.s("file"), r.s("ref"))
	check(os.Remove(filepath.Join(w, r.s("file"))))
	s.assert(git(w, "rev-parse", "FETCH_HEAD") == oid && git(w, "rev-parse", "HEAD") == base, "exact sealed version without checkout")
	git(w, "merge", "--ff-only", oid)
	delivered := save(1, oid)
	s.assert(delivered["sources"] != nil && s.one("select * from selection") == nil && s.one("select * from apply_operation") == nil, "ancestry recorded without adoption or write")
}

func TestDelegateFromAgent(t *testing.T) {
	s, _ := collaborationRepo(t)
	s.do("agent", 0, Row{"ref": "test", "name": "general"})
	s.do("assign", 1, Row{"person": 3})
	s.do("start", 1, nil)
	s.tx(func(tx Tx) {
		tx.exec("update run set phase='running'")
		tx.exec("insert into run_auth values(1,?)", digest("fixture"))
	})
	auth := Identity{Key: "fixture"}
	args := Row{"title": "模块", "scope": "仅本模块", "criteria": "通过", "person": 3, "environment": 1, "mode": "write"}
	c := s.req("delegate_task", 1, args)
	r := s.command(auth, c)
	s.assert(r.n("run") == 2 && s.issue(2).n("owner_id") == 3, "same agent, distinct runs")
	s.assert(protect(func() { s.command(auth, s.req("delegate_task", 2, args)) }) != nil, "same agent cannot act as child")
	s.assert(s.one("select * from dependency") == nil, "no implicit dependency")
	n := s.command(auth, s.req("save_note", 1, Row{"kind": "overview", "key": "overview", "body": "依据"}))
	s.assert(s.evidence(auth, Row{"issue": 1, "note": n.n("note")}).s("body") == "依据", "specific note")
	s.assert(protect(func() { s.evidence(auth, Row{"issue": 2, "note": n.n("note")}) }) != nil, "wrong issue denied")
	event := s.evidence(auth, Row{"issue": 1, "event": n.n("event")})
	s.assert(event.s("kind") == "save_note" && event["input_ref"] == nil, "event without internal input")
}
