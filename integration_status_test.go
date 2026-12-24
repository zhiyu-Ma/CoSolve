package main

import (
	"path/filepath"
	"testing"
)

func TestExternalMergeAfterDivergence(t *testing.T) {
	s := setup(t)
	repo := s.repo()
	bare(repo)
	seed := filepath.Join(s.dir, "seed")
	git(s.dir, "init", "-b", "main", seed)
	base := commitFile(seed, "baseline")
	git(seed, "push", repo, "main")
	s.do("agent", 0, Row{"ref": "test", "name": "test"})
	s.do("child", 1, Row{"title": "绑定", "criteria": "可核对", "person": 1})
	s.do("workspace", 2, Row{"mode": "write", "environment": 1})
	work := s.work(s.one("select folder from workspace where issue=2").s("folder"))
	oid := commitFile(work, "candidate")
	n := s.do("save_note", 2, Row{"kind": "artifact", "key": "code", "body": "绑定", "git": 1, "evidence": oid})
	id := n.n("note")
	s.do("adopt", 2, Row{"request": n.n("request")})
	observe := func(want string) {
		t.Helper()
		data := s.read(Identity{User: "lead"}, 1)
		got := data["snapshots"].([]Row)[0].s("relation")
		if got != want {
			t.Fatalf("relation %q want %q", got, want)
		}
	}
	observe("ready")
	observe("ready")
	d := Target{Repo: repo, Branch: "refs/heads/main"}
	s.assert(d.head() == base, "inspection does not apply")
	if _, err := rawGit(repo, "cat-file", "-t", oid); err == nil {
		t.Fatal("inspection imported candidate")
	}
	child := Row{"person": 3, "title": "整合", "criteria": "保留两边", "integration": id}
	s.deny("child", 1, child)
	other := commitFile(seed, "other")
	git(seed, "push", repo, "main")
	observe("diverged")
	g := s.do("grant", 1, Row{"environment": 1, "operation": "apply", "resource": d.Branch})
	r := s.do("apply", 1, Row{"artifact": id, "expected": other, "grant": g.n("grant")})
	s.assert(r.s("stage") == "failed" && d.head() == other, "direct write refused")
	s.deny("child", 2, child)
	task := s.do("child", 1, child).n("issue")
	s.deny("child", 1, child)
	s.do("workspace", task, Row{"environment": 1, "mode": "write"})
	outside := s.work(s.one("select folder from workspace where issue=?", task).s("folder"))
	s.assert(git(outside, "rev-parse", "HEAD") == other && git(outside, "rev-parse", "refs/integration/source") == oid, "isolated integration has both parents")
	w := s.one("select * from workspace where issue=?", task)
	w["integration_oid"] = oid
	s.assert(protect(func() { s.importCommit(w, other) }) != nil, "reject a delivery that dropped the candidate")
	result := git(outside, "-c", "user.name=Fixture", "-c", "user.email=tests@example.invalid", "commit-tree", oid+"^{tree}", "-p", other, "-p", oid, "-m", "merged")
	s.importCommit(w, result)
	git(repo, "fetch", "--no-tags", s.vault(1), oid)
	merged := git(repo, "-c", "user.name=Fixture", "-c", "user.email=tests@example.invalid", "commit-tree", other+"^{tree}", "-p", other, "-p", oid, "-m", "external integration")
	git(repo, "update-ref", d.Branch, merged, other)
	observe("included")
	observe("included")
	s.assert(s.one("select stage from apply_operation where id=?", r.n("application")).s("stage") == "failed" && s.one("select count(*) n from apply_operation").n("n") == 1, "failed receipt is preserved")
	git(repo, "update-ref", "-d", d.Branch, merged)
	observe("unavailable")
	git(repo, "update-ref", d.Branch, oid)
	observe("included")
}
