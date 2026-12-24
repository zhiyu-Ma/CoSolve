package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSealedDocumentPreview(t *testing.T) {
	s := setup(t)
	repo := s.repo()
	bare(repo)
	seed := filepath.Join(s.dir, "seed")
	check(os.Mkdir(seed, 0700))
	git(seed, "init", "-b", "main")
	check(os.WriteFile(filepath.Join(seed, "other.md"), []byte("unrelated"), 0600))
	git(seed, "add", "other.md")
	baseline := commitFile(seed, "baseline")
	git(seed, "push", repo, "main")
	s.do("workspace", 1, Row{"environment": 1, "mode": "write"})
	work := s.work(s.one("select folder from workspace where issue=1").s("folder"))
	check(os.WriteFile(filepath.Join(work, "README.md"), []byte("# 文档预览\n仅在副本中。"), 0600))
	git(work, "add", "README.md")
	h := commitFile(work, "update")
	r := s.do("save_note", 1, Row{"kind": "artifact", "key": "manual", "body": "已整理文档", "evidence": h, "git": 1})
	c := Row{"artifact": r.n("note"), "project": 1, "issue": 1, "path": "README.md"}
	doc := func() Row { return s.document(Identity{User: "lead"}, c) }
	if doc().s("body") != "# 文档预览\n仅在副本中。" {
		t.Fatal("incorrect preview")
	}
	for _, path := range []string{"other.md", "design.txt", "../README.md", "README.md\n", "/README.md"} {
		c["path"] = path
		if protect(func() { doc() }) == nil {
			t.Fatal("unexpected preview", path)
		}
	}
	c["path"] = "README.md"
	for _, field := range []string{"issue", "project", "artifact"} {
		v := c[field]
		c[field] = 9999
		if protect(func() { doc() }) == nil {
			t.Fatal("mismatch", field)
		}
		c[field] = v
	}
	if git(repo, "rev-parse", "main") != baseline || s.one("select * from selection") != nil || s.one("select * from effective_grant") != nil {
		t.Fatal("side effect")
	}
}
