package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func commitFile(path, body string) string {
	check(os.WriteFile(filepath.Join(path, "design.txt"), []byte(body+"\n"), 0600))
	git(path, "add", "design.txt")
	git(path, "-c", "user.name=Fixture", "-c", "user.email=tests@example.invalid", "commit", "-m", body)
	return git(path, "rev-parse", "HEAD")
}
func TestA06A13B13B14B15(t *testing.T) {
	s := setup(t)
	repo := s.repo()
	bare(repo)
	d := Target{Repo: repo, Branch: "refs/heads/main"}
	work := filepath.Join(s.dir, "seed")
	check(os.Mkdir(work, 0700))
	git(work, "init", "-b", "main")
	h0 := commitFile(work, "baseline")
	git(work, "push", repo, "main")
	s.do("child", 1, Row{"title": "验证", "criteria": "测试", "person": 1})
	s.do("workspace", 1, Row{"environment": 1, "mode": "read"})
	s.do("workspace", 2, Row{"environment": 1, "mode": "write"})
	path := s.work(s.one("select folder from workspace where issue=2").s("folder"))
	var oid string
	var artifact int64
	for v := 1; v <= 4; v++ {
		hash := commitFile(path, fmt.Sprint("revision ", v))
		n := s.do("save_note", 2, Row{"kind": "artifact", "key": "design", "body": "verified", "evidence": hash, "git": 1})
		if v == 3 {
			oid = hash
			artifact = n.n("note")
			s.do("adopt", 2, Row{"request": n.n("request")})
		}
	}
	s.assert(d.head() == h0 && s.issue(2).s("state") == "active" && s.one("select * from effective_grant") == nil, "adoption keeps H0, state and permissions")
	s.assert(s.one("select * from selection").n("artifact") == artifact, "v4 does not replace v3")
	view := s.preview(Identity{User: "lead"}, Row{"project": 1, "issue": 2, "environment": 1})
	s.assert(view.s("diff") != "", "diff available before recycle")
	s.do("recycle", 2, Row{"confirm": h0})
	s.assert(git(s.vault(1), "rev-parse", oid+"^{commit}") == oid, "object survives recycle")
	apply := Row{"artifact": artifact, "expected": h0, "grant": 0}
	s.deny("apply", 1, apply)
	terms := Row{"environment": 1, "resource": d.Branch, "operation": "apply"}
	grant := s.do("grant", 1, terms).n("grant")
	apply["grant"] = grant
	replacement := s.do("grant", 1, terms).n("grant")
	s.do("revoke", 1, Row{"grant": grant})
	s.deny("apply", 1, apply)
	s.assert(d.head() == h0, "revoked grant never silently replaced")
	apply["grant"] = replacement
	other := commitFile(work, "concurrent")
	git(work, "push", repo, "main")
	moved := s.do("apply", 1, apply)
	s.assert(moved.s("stage") == "failed" && d.head() == other, "branch moved, newer head preserved")
	apply["expected"] = other
	divergent := s.do("apply", 1, apply)
	s.assert(divergent.s("stage") == "failed" && d.head() == other, "non fast-forward refused")
	// Reset only the disposable fixture between independent crash cases.
	git(repo, "update-ref", d.Branch, h0, other)
	apply["expected"] = h0
	success := s.do("apply", 1, apply)
	s.assert(success.s("stage") == "applied" && d.head() == oid, "H0 → selected v3, verified")
	t.Log("Git", h0, other, oid)
	reset := func() {
		s.tx(func(tx Tx) {
			tx.exec("update apply_operation set stage='pending',finished_at=null where id=?", success.n("application"))
		})
	}
	reset()
	s.recoverRuns()
	s.assert(s.one("select stage from apply_operation where id=?", success.n("application")).s("stage") == "applied" && d.head() == oid, "after ref change: reconciled by observation")
	git(repo, "update-ref", d.Branch, h0, oid)
	reset()
	s.recoverRuns()
	s.assert(s.one("select stage from apply_operation where id=?", success.n("application")).s("stage") == "unknown" && d.head() == h0, "before ref change: preserved for review, no write")
	s.deny("apply", 1, apply)
}
