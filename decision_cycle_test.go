package main

import (
	"os"
	"strings"
	"testing"
)

func TestHumanHandoffAndGroupedChoice(t *testing.T) {
	s := setup(t)
	s.repo()
	s.do("agent", 0, Row{"ref": "test", "name": "agent"})
	s.do("child", 1, Row{"person": 1, "title": "整合", "criteria": "交付"})
	s.do("child", 2, Row{"person": 1, "title": "探索", "criteria": "对比"})
	proposals := []int64{}
	for _, body := range []string{"初版", "修订版", "第三版"} {
		proposals = append(proposals, s.do("save_note", 3, Row{"kind": "artifact", "evidence": "test", "key": "proposal", "body": body}).n("request"))
	}
	s.do("assign", 2, Row{"person": 3})
	s.assert(s.one("select to_issue_id from pending_request where id=?", proposals[2]).n("to_issue_id") == 1, "skip AI parent")
	s.do("assign", 1, Row{"person": 3})
	s.assert(s.one("select to_person_id from pending_request where id=?", proposals[2]).n("to_person_id") == 1, "root decision maker")
	s.do("start", 1, nil)
	s.tx(func(tx Tx) {
		tx.exec("update run set phase='running'")
		tx.exec("insert into run_auth values(1,?)", digest("test"))
	})
	for _, op := range []string{"adopt", "decline_result", "grant", "approve_grant", "apply", "evaluate", "revoke", "terminate"} {
		err := protect(func() { s.command(Identity{Key: "test"}, s.req(op, 3, Row{"request": proposals[0]})) })
		s.assert(err != nil && strings.Contains(err.Error(), "由人"), op)
	}
	s.deny("adopt", 3, Row{"request": proposals[2], "closeEarlier": []int64{proposals[0], 99}})
	s.assert(s.one("select * from selection") == nil, "all or nothing")
	cmd := s.req("adopt", 3, Row{"request": proposals[2], "closeEarlier": proposals[:1], "reason": ""})
	s.command(Identity{User: "lead"}, cmd)
	s.command(Identity{User: "lead"}, cmd)
	s.assert(s.one("select count(*) n from selection").n("n") == 2 && s.one("select * from pending_request").n("id") == proposals[1], "only explicitly chosen older version declined")
}

func TestExplicitGoalAcceptance(t *testing.T) {
	for _, mode := range []string{"confirm", "separate", "stale", "wrong", "multiple"} {
		t.Run(mode, func(t *testing.T) {
			s := setup(t)
			note := Row{"kind": "artifact", "evidence": "test", "key": "proposal", "body": "已交付"}
			r := s.do("save_note", 1, note)
			if mode == "multiple" {
				s.do("save_note", 1, Row{"kind": "artifact", "evidence": "test", "key": "more", "body": "另一版"})
			}
			q := s.do("resolve", 1, nil).n("request")
			s.assert(q > 0, "goal evaluation")
			args := Row{"request": r.n("request"), "confirmGoal": q}
			switch mode {
			case "separate":
				delete(args, "confirmGoal")
				s.do("adopt", 1, args)
				s.assert(s.one("select id from pending_request where id=?", q) != nil, "evaluation remains open")
				return
			case "stale":
				s.do("reopen", 1, nil)
			case "wrong":
				args["confirmGoal"] = r.n("request")
			case "confirm":
				cmd := s.req("adopt", 1, args)
				s.command(Identity{User: "lead"}, cmd)
				s.command(Identity{User: "lead"}, cmd)
				s.assert(s.one("select count(*) n from request where stage='closed'").n("n") == 2, "both closed")
				s.assert(s.one("select count(*) n from activity where kind in ('adopt','evaluate') and actor_id=1").n("n") == 2, "separate decisions")
				s.assert(s.one("select * from access_grant") == nil && s.one("select * from apply_operation") == nil, "no permission or write")
				return
			}
			s.deny("adopt", 1, args)
			s.assert(s.one("select * from selection") == nil, "invalid pair must roll back")
		})
	}
}

func TestCheckExit(t *testing.T) {
	for code, want := range map[int]string{1: "failed", 124: "interrupted", 125: "interrupted", 137: "interrupted"} {
		if stage, reason := checkExit(code); stage != want || reason == "" {
			t.Fatalf("exit %d: %s %s", code, stage, reason)
		}
	}
}

func TestQueueAndSingleWrite(t *testing.T) {
	s := setup(t)
	s.repo()
	cfg := config()
	d := cfg.Targets["sample"]
	d.CheckImage = "sha256:" + strings.Repeat("a", 64)
	cfg.Targets["sample"] = d
	check(os.WriteFile(os.Getenv("COLLAB_CONFIG"), []byte(jsonText(cfg)), 0600))
	s.do("child", 1, Row{"person": 1, "title": "交付", "criteria": "验证"})
	ver := strings.Repeat("a", 40)
	var request, art int64
	for _, key := range []string{"one", "two"} {
		n := s.do("save_note", 2, Row{"kind": "artifact", "evidence": "test", "key": key, "body": "测试"})
		request = n.n("request")
		art = n.n("note")
		s.tx(func(tx Tx) {
			tx.exec("insert into snapshot values(?,?,?,?)", art, 1, ver, "")
			x := tx.bind(Identity{User: "lead"}, 1)
			x.id = 2
			x.enqueueCheck(art)
		})
	}
	s.deny("adopt", 2, Row{"request": request})
	take := func() bool { var ok bool; s.tx(func(tx Tx) { ok = tx.nextCheck(s.App) != nil }); return ok }
	s.assert(take() && !take(), "serialized")
	first := s.one(pendingChecks)
	s.finishCheck(first.n("id"), "failed", "未通过", "")
	s.deny("adopt", 2, Row{"request": request - 1})
	s.assert(take() && !take(), "advance after failure")
	s.finishCheck(s.one(pendingChecks).n("id"), "passed", "通过", "")
	s.assert(!take(), "deduplicated")
	s.do("adopt", 2, Row{"request": request, "reason": ""})
	old := strings.Repeat("d", 40)
	terms := Row{"operation": "apply", "environment": 1, "resource": "refs/heads/main", "expected": old, "artifact": art, "delegate": 1}
	s.deny("grant", 1, terms)
	terms["delegate"] = 0
	ask := s.do("request_grant", 1, terms)
	g := s.do("approve_grant", 1, Row{"request": ask.n("request"), "reason": ""}).n("grant")
	s.assert(s.one("select expires_at from effective_grant where id=?", g).n("expires_at") > now(), "time bounded")
	s.deny("apply", 1, Row{"artifact": art, "expected": ver, "grant": g})
	s.deny("apply", 1, Row{"artifact": art - 1, "expected": old, "grant": g})
	s.assert(s.one("select * from apply_operation") == nil, "wrong version not attempted")
	invite := s.do("assign", 1, Row{"person": 2})
	s.user = "peer"
	s.do("accept", 1, Row{"request": invite.n("request")})
	s.deny("apply", 1, Row{"artifact": art, "expected": old, "grant": g})
}
