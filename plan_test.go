package main

import "testing"

func TestReviewedPlan(t *testing.T) {
	s := setup(t)
	parts := []Row{{"key": "policy", "title": "确认范围", "criteria": "列出不做的事项"}, {"key": "delivery", "title": "完成交付", "criteria": "负责人实际验收", "needs": []Row{{"provider": "policy", "reason": "使用确认后的范围"}}}}
	request := Row{"items": parts}
	s.user = "peer"
	s.deny("plan", 1, request)
	s.user = "lead"
	parts[0]["needs"] = []Row{{"provider": "delivery", "reason": "循环"}}
	s.deny("plan", 1, request)
	delete(parts[0], "needs")
	parts[1]["needs"] = []Row{{"provider": "bad", "reason": "未知"}}
	s.deny("plan", 1, request)
	s.assert(s.one("select count(*) n from issue").n("n") == 1, "invalid plans change nothing")
	parts[1]["needs"] = []Row{{"provider": "policy", "reason": "先确认范围"}}
	s.deny("plan", 1, Row{"items": parts, "version": 0})
	cmd := s.req("plan", 1, request)
	first := s.command(Identity{User: s.user}, cmd)
	second := s.command(Identity{User: s.user}, cmd)
	s.assert(first.n("event") == second.n("event"), "replay returns original receipt")
	s.assert(s.one("select count(*) n from issue where parent_id=1 and owner_id=1").n("n") == 2, "only two children, retained by owner")
	s.assert(s.one("select * from dependency where consumer_id=3 and provider_id=2").s("reason") == "先确认范围", "consumer points to provider")
	s.assert(s.one("select count(*) n from activity where kind='depend' and issue_id=3").n("n") == 1, "one normal dependency event")
	s.deny("plan", 1, request)
	s.assert(s.one("select count(*) n from run").n("n") == 0, "creation never starts an agent")
}
