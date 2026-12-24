package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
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
	later := commitFile(path(2), "later")
	save(2, later)
	s.do("recycle", 2, Row{"confirm": base})
	args := Row{"provider": 2, "artifact": n, "expected": base}
	s.deny("collect_artifact", 1, args)
	args["expected"] = oid
	c := s.req("collect_artifact", 1, args)
	auth := Identity{User: "lead"}
	w := path(1)
	pack := filepath.Join(w, ".git", "objects", "pack")
	outside := t.TempDir()
	check(os.Rename(pack, pack+".orig"))
	if err := os.Symlink(outside, pack); err != nil {
		// ERROR_PRIVILEGE_NOT_HELD on Windows without Developer Mode.
		if runtime.GOOS != "windows" || !errors.Is(err, syscall.Errno(1314)) {
			t.Fatal(err)
		}
		t.Log("Windows lacks symlink privilege; continuing all import checks")
	} else {
		s.deny("collect_artifact", 1, args)
		files, err := os.ReadDir(outside)
		check(err)
		s.assert(len(files) == 0, "no write through symlink")
		check(os.Remove(pack))
	}
	check(os.Rename(pack+".orig", pack))
	check(os.WriteFile(filepath.Join(w, "draft"), []byte("unfinished"), 0600))
	git(w, "add", "draft")
	before := git(w, "status", "--porcelain")
	r := s.command(auth, c)
	ref := "refs/cosolve/" + oid
	s.assert(r["imported"] == true && r.s("ref") == ref && r.s("base") == base && strings.Contains(r.s("diff"), "design.txt"), "import receipt with base and diff")
	s.assert(s.command(auth, c).n("event") == r.n("event") && s.do("collect_artifact", 1, args).s("ref") == ref, "command replay and repeat collection")
	s.assert(git(w, "rev-parse", ref) == oid && git(w, "show", ref+":design.txt") == "original", "exact sealed commit available")
	_, err := rawGit(w, "cat-file", "-t", later)
	s.assert(err != nil, "later revision excluded")
	s.assert(git(w, "rev-parse", "HEAD") == base && git(w, "symbolic-ref", "HEAD") == "refs/heads/work" && git(w, "status", "--porcelain") == before, "branch, index and worktree unchanged")
	git(w, "reset", "--", "draft")
	s.assert(save(1, base)["sources"] == nil, "receipt alone does not claim inclusion")
	git(w, "merge", "--ff-only", oid)
	delivered := save(1, oid)
	s.assert(len(delivered["sources"].([]Row)) == 1 && delivered["sources"].([]Row)[0].n("artifact") == n && s.one("select * from selection") == nil && s.one("select * from apply_operation") == nil, "ancestry recorded without adoption or write")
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

func TestAgentDeliveryCycle(t *testing.T) {
	s, base := collaborationRepo(t)
	s.do("agent", 0, Row{"ref": "test", "name": "general"})
	s.do("assign", 1, Row{"person": 3})
	s.do("start", 1, nil)
	activate := func(run int64, key string) Identity {
		s.tx(func(tx Tx) {
			tx.exec("update run set phase='running' where id=? and phase='starting'", run)
			tx.exec("insert into run_auth values(?,?)", run, digest(key))
		})
		return Identity{Key: key}
	}
	root := activate(1, "parent")
	child := s.command(root, s.req("delegate_task", 1, Row{"title": "实现", "scope": "隔离", "criteria": "通过", "person": 3, "environment": 1, "mode": "write"}))
	id := child.n("issue")
	s.command(root, s.req("depend", 1, Row{"provider": id}))
	wait := Row{"provider": id, "kind": "git"}
	s.assert(s.command(root, s.req("await_provider", 1, wait))["ready"] == false, "pending before child delivery")
	s.end(s.one("select * from run where id=1"), "", nil, true)
	provider := activate(child.n("run"), "child")
	path := s.work(s.one("select folder from workspace where issue=?", id).s("folder"))
	hash := commitFile(path, "candidate")
	note := s.command(provider, s.req("save_note", id, Row{"kind": "artifact", "body": "已验证", "key": "code", "git": 1, "evidence": hash}))
	s.tx(func(tx Tx) { tx.schedule(); tx.schedule() })
	s.assert(s.one("select count(*) n from run where issue_id=1 and phase='starting'").n("n") == 1, "exactly one continuation")
	next := activate(3, "resumed")
	ctx := s.context(next)
	focus := ctx["focus"].(Row)
	s.assert(focus.n("previous_exit_event") > 0 && len(focus["recent_event_ids"].([]int64)) > 0 && len(focus["pending_event_ids"].([]int64)) > 0, "wake shows recent changes and pending evidence")
	notes := ctx["notes"].([]Row)
	s.assert(len(notes) == 1 && notes[0].s("oid") == hash && len(ctx["deliveries"].([]Row)) > 0 && ctx["snapshots"] == nil, "resume with exact evidence and pending reason")
	result := s.command(next, s.req("await_provider", 1, wait))
	s.assert(result["ready"] == true && result.n("artifact") == note.n("note"), "condition now met")
	receipt := s.command(next, s.req("collect_artifact", 1, Row{"provider": id, "artifact": result.n("artifact"), "expected": hash}))
	s.assert(receipt.s("base") == base && receipt.s("oid") == hash, "collected in parent")
	s.command(next, s.req("handle", 1, Row{"event": note.n("event")}))
	s.assert(s.one("select handled_at from delivery where receiver_id=1 and event_id=?", note.n("event")).n("handled_at") > 0, "handled explicitly")
}
