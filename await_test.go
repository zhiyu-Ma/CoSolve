package main

import (
	"path/filepath"
	"testing"
)

func awaitFixture(t *testing.T) *suite {
	s := setup(t)
	s.do("child", 1, Row{"title": "实现", "criteria": "通过", "person": 1})
	s.do("depend", 1, Row{"provider": 2})
	return s
}

// Exercise the transaction body independently of the parent's action registry.
func awaitResult(s *suite, kind string) Row {
	result := Row{}
	s.tx(func(tx Tx) {
		tx.dispatch()
		x := Action{Tx: tx, id: 1, p: 1, me: 1, c: Row{"provider": 2, "kind": kind}, res: result}
		x.awaitProvider()
	})
	return result
}

func awaitDispatch(s *suite) {
	s.tx(func(tx Tx) {
		for _, a := range tx.all("select a.* from activity a join outbox o on o.event=a.id order by a.id") {
			tx.dispatchAwait(a)
		}
		tx.dispatch()
	})
}

func TestAwaitResolution(t *testing.T) {
	s := awaitFixture(t)
	first := s.do("resolve", 2, nil)
	ready := awaitResult(s, "resolved")
	s.assert(ready["ready"] == true && ready.n("provider_event") == first.n("event") && s.one("select * from subscription") == nil, "late wait returns existing evidence")
	s.do("redefine", 2, Row{"title": "实现", "criteria": "新标准"})
	wait := awaitResult(s, "resolved")
	id := wait.n("subscription")
	s.assert(wait["ready"] == false && id > 0 && awaitResult(s, "resolved").n("subscription") == id, "stale resolution requires review and repeated waits share one subscription")
	s.assert(s.one("select * from wake") == nil, "no historical replay")
	e := s.do("confirm_resolution", 2, nil).n("event")
	awaitDispatch(s)
	s.assert(s.one("select subscription from wake where event=? and receiver=1", e).n("subscription") == id && s.one("select retry_at from delivery where receiver_id=1 and event_id=?", e).n("retry_at") > 0, "review schedules wake")
	s.assert(awaitResult(s, "resolved").n("resolved_rev") == 2, "review applies to current revision")
	s.do("reopen", 2, nil)
	s.do("resolve", 2, nil)
	awaitDispatch(s)
	s.assert(s.one("select count(*) n from wake").n("n") == 1, "one-shot consumed")
}

func TestAwaitGit(t *testing.T) {
	s := awaitFixture(t)
	repo := s.repo()
	bare(repo)
	seed := filepath.Join(s.dir, "seed")
	git(s.dir, "init", "-b", "main", seed)
	commitFile(seed, "base")
	git(seed, "push", repo, "main")
	s.do("workspace", 2, Row{"environment": 1, "mode": "write"})
	id := awaitResult(s, "git").n("subscription")
	s.do("save_note", 2, Row{"kind": "detail", "key": "log", "body": "testing"})
	awaitDispatch(s)
	s.do("save_note", 2, Row{"kind": "artifact", "key": "report", "body": "report", "evidence": "text"})
	awaitDispatch(s)
	s.assert(id > 0 && s.one("select * from wake") == nil && awaitResult(s, "git").n("subscription") == id, "ordinary notes and non-Git artifacts ignored")
	oid := commitFile(s.work(s.one("select folder from workspace where issue=2").s("folder")), "change")
	n := s.do("save_note", 2, Row{"kind": "artifact", "key": "code", "body": "done", "evidence": oid, "git": 1})
	awaitDispatch(s)
	s.assert(s.one("select subscription from wake where receiver=1 and event=?", n.n("event")).n("subscription") == id, "exact snapshot event wakes consumer")
	ready := awaitResult(s, "git")
	s.assert(ready["ready"] == true && ready.n("artifact") == n.n("note") && ready.s("oid") == oid && ready.n("environment") == 1, "saved Git evidence available")
}

func TestAwaitBoundary(t *testing.T) {
	s := awaitFixture(t)
	s.do("project", 0, Row{"name": "Other"})
	for _, x := range []Action{
		{p: 1, id: 1, me: 1, c: Row{"provider": 2, "kind": "unknown"}},
		{p: 1, id: 1, me: 1, c: Row{"provider": 1, "kind": "git"}},
		{p: 1, id: 1, me: 1, run: 3, origin: 2, c: Row{"provider": 2, "kind": "git"}},
		{p: 2, id: 1, me: 1, c: Row{"provider": 2, "kind": "git"}},
		{p: 1, id: 2, me: 1, c: Row{"provider": 1, "kind": "git"}},
	} {
		err := protect(func() { s.tx(func(tx Tx) { x.Tx = tx; x.res = Row{}; x.awaitProvider() }) })
		if err == nil {
			t.Fatalf("unexpected success %v", x.c)
		}
	}
	awaitResult(s, "resolved")
	s.do("unlink", 1, Row{"provider": 2})
	s.do("resolve", 2, nil)
	awaitDispatch(s)
	s.assert(s.one("select * from subscription") == nil && s.one("select * from wake") == nil, "unlink cancels pending wait")
}
