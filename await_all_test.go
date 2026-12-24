package main

import (
	"errors"
	"testing"
)

func allFixture(t *testing.T) *suite {
	s := awaitFixture(t)
	s.do("child", 1, Row{"title": "第二项", "criteria": "通过", "person": 1})
	s.do("depend", 1, Row{"provider": 3})
	return s
}

func TestAwaitAll(t *testing.T) {
	s := allFixture(t)
	args := Row{"providers": []int64{2, 3}, "kind": "resolved"}
	wait := s.do("await_provider", 1, args)
	s.assert(wait.s("status") == "waiting", "waiting for both")
	s.do("resolve", 2, nil)
	awaitDispatch(s)
	s.assert(s.one("select * from wake") == nil, "no partial wake")
	s.do("resolve", 3, nil)
	awaitDispatch(s)
	s.assert(s.one("select count(*) n from wake").n("n") == 1, "one wake")
}

func TestAwaitNoReminder(t *testing.T) {
	s := awaitFixture(t)
	awaitResult(s, "resolved")
	s.tx(func(tx Tx) { tx.exec("update issue set next_feedback_at=unixepoch()-1 where id=1"); tx.schedule() })
	s.assert(s.one("select * from request where kind='reminder' and issue_id=1") == nil, "do not chase waiting issue")
}

func TestAwaitException(t *testing.T) {
	s := allFixture(t)
	args := Row{"kind": "resolved", "providers": []int64{3, 2}}
	s.do("await_provider", 1, args)
	e := s.do("terminate", 3, nil).n("event")
	awaitDispatch(s)
	s.assert(s.one("select event from wake where receiver=1").n("event") == e, "termination wakes with exact event")
	result := s.do("await_provider", 1, args)
	s.assert(result.s("status") == "blocked" && result["ready"] == false && result.n("subscription") == 0, "exception does not rearm")
}

func TestAwaitPausedReceiver(t *testing.T) {
	s := awaitFixture(t)
	awaitResult(s, "resolved")
	s.do("pause", 1, nil)
	s.do("resolve", 2, nil)
	awaitDispatch(s)
	s.assert(s.one("select * from wake") == nil, "no launch while paused")
	s.do("resume", 1, nil)
	awaitDispatch(s)
	s.assert(s.one("select * from wake") != nil, "resume rechecks durable wait")
}

func TestAwaitAllSchedule(t *testing.T) {
	s := allFixture(t)
	s.repo()
	s.do("agent", 0, Row{"ref": "test", "name": "通用"})
	s.do("assign", 1, Row{"person": 3})
	s.do("start", 1, nil)
	s.tx(func(tx Tx) {
		tx.exec("update run set phase='running'")
		tx.exec("insert into run_auth values(1,?)", digest("test-owner"))
	})
	wait := func(ids ...int64) Row {
		return s.command(Identity{Key: "test-owner"}, s.req("await_provider", 1, Row{"kind": "resolved", "providers": ids}))
	}
	id := wait(3, 2).n("subscription")
	s.assert(id > 0 && wait(2, 3, 3).n("subscription") == id, "order and duplicates reuse subscription")
	s.do("resolve", 2, nil)
	s.tx(func(tx Tx) {
		states := tx.awaitStates(1)
		s.assert(len(states) == 1 && states[0].s("status") == "waiting" && states[0]["items"].([]Row)[0].s("status") == "ready", "one group with partial progress")
		s.assert(len(tx.awaitStates(2)) == 0, "project scoped")
	})
	s.do("reopen", 2, nil)
	s.do("resolve", 3, nil)
	s.tx(func(tx Tx) { tx.schedule(); tx.schedule() })
	s.assert(s.one("select * from wake") == nil, "reopened member is no longer ready")
	s.do("resolve", 2, nil)
	s.tx(func(tx Tx) { tx.schedule(); tx.schedule() })
	s.assert(s.one("select count(*) n from run").n("n") == 1 && s.one("select * from delivery where retry_at is not null") != nil, "pending until current run exits")
	s.end(s.one("select * from run where id=1"), "", nil, true)
	s.tx(func(tx Tx) { tx.schedule(); tx.schedule() })
	s.assert(s.one("select count(*) n from run where phase='starting'").n("n") == 1 && s.one("select * from request where kind='reminder'") == nil, "exactly one continuation without reminders")
}

func TestAwaitCancelGroup(t *testing.T) {
	for _, op := range []string{"unlink", "unsubscribe"} {
		s := allFixture(t)
		args := Row{"kind": "resolved", "providers": []int64{2, 3}}
		s.deny("await_provider", 1, Row{"kind": "resolved", "providers": []int64{2, 4}})
		s.deny("await_provider", 1, Row{"kind": "resolved", "providers": []int64{2, 3}, "provider": 2})
		s.assert(s.one("select * from subscription") == nil, "invalid group leaves no subscriptions")
		id := s.do("await_provider", 1, args).n("subscription")
		s.do(op, 1, Row{"provider": 3, "subscription": id})
		s.do("resolve", 2, nil)
		awaitDispatch(s)
		s.assert(s.one("select * from wake") == nil && s.one("select * from subscription where disabled_at is null") == nil, "cancel entire group")
	}
}

func TestAwaitFailureAndRecovery(t *testing.T) {
	s := allFixture(t)
	s.repo()
	s.do("agent", 0, Row{"ref": "test", "name": "通用"})
	s.do("assign", 2, Row{"person": 3})
	s.do("start", 2, nil)
	args := Row{"kind": "git", "providers": []int64{2, 3}}
	s.do("await_provider", 1, args)
	s.tx(func(tx Tx) { tx.exec("update run set phase='running'") })
	s.end(s.one("select * from run where id=1"), "session", errors.New("失败"), true)
	awaitDispatch(s)
	s.assert(s.one("select a.kind from wake w join activity a on w.event=a.id").s("kind") == "run_failed", "failure wakes with source event")
	result := s.do("await_provider", 1, args)
	s.assert(result.s("status") == "blocked" && result["items"].([]Row)[0].n("run") == 1, "failure is actionable")
	s.do("start", 2, nil)
	s.assert(s.do("await_provider", 1, args).s("status") == "waiting", "retry clears failure")
	s.do("resolve", 3, nil)
	awaitDispatch(s)
	s.assert(s.do("await_provider", 1, args).s("status") == "blocked", "resolution without requested Git evidence wakes consumer")
}

func TestAwaitPauseAfterDelivery(t *testing.T) {
	s := awaitFixture(t)
	awaitResult(s, "resolved")
	e := s.do("resolve", 2, nil).n("event")
	s.do("pause", 1, nil)
	s.do("resume", 1, nil)
	awaitDispatch(s)
	s.assert(s.one("select retry_at from delivery where receiver_id=1 and event_id=?", e).n("retry_at") > 0, "pending wake survives pause after delivery")
	s.do("handle", 1, Row{"event": e})
	s.do("pause", 1, nil)
	s.do("resume", 1, nil)
	awaitDispatch(s)
	s.assert(s.one("select retry_at from delivery where receiver_id=1 and event_id=?", e)["retry_at"] == nil, "handled wake is never replayed")
}

func TestAwaitAllGit(t *testing.T) {
	s, _ := collaborationRepo(t)
	for _, title := range []string{"模块一", "模块二"} {
		id := s.do("child", 1, Row{"title": title, "criteria": "测试", "person": 1}).n("issue")
		s.do("depend", 1, Row{"provider": id})
		s.do("workspace", id, Row{"environment": 1, "mode": "write"})
	}
	args := Row{"providers": []int64{2, 3}, "kind": "git"}
	s.do("await_provider", 1, args)
	save := func(id int64, body string) string {
		oid := commitFile(s.work(s.one("select folder from workspace where issue=?", id).s("folder")), body)
		s.do("save_note", id, Row{"kind": "artifact", "key": "code", "body": body, "git": 1, "evidence": oid})
		awaitDispatch(s)
		return oid
	}
	save(2, "early")
	first := save(2, "new")
	s.assert(s.one("select * from wake") == nil, "two versions of one provider cannot satisfy the group")
	second := save(3, "second")
	result := s.do("await_provider", 1, args)
	items := result["items"].([]Row)
	s.assert(result.s("status") == "ready" && items[0].s("oid") == first && items[1].s("oid") == second && s.one("select count(*) n from wake").n("n") == 1, "exact latest snapshots, one wake")
}
