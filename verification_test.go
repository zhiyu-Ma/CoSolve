package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewVerification(t *testing.T) {
	s := setup(t)
	s.repo()
	s.do("child", 1, Row{"title": "修复", "criteria": "用例通过", "person": 1})
	oid := strings.Repeat("a", 40)
	artifact := s.do("save_note", 2, Row{"kind": "artifact", "key": "code", "body": "待审核", "evidence": oid})
	note, request := artifact.n("note"), artifact.n("request")
	args := Row{"request": request, "artifact": note, "oid": oid}
	const op = "verify_result"
	s.deny(op, 2, args)
	s.tx(func(t Tx) { t.exec("insert into snapshot values(?,?,?,?)", note, 1, oid, "") })
	s.deny(op, 2, args)
	cfg := config()
	d := cfg.Targets["sample"]
	d.CheckImage = "sha256:" + strings.Repeat("f", 64)
	cfg.Targets["sample"] = d
	check(os.WriteFile(os.Getenv("COLLAB_CONFIG"), []byte(jsonText(cfg)), 0600))
	s.user = "peer"
	s.deny(op, 2, args)
	s.user = "lead"
	s.deny(op, 1, args)
	s.deny(op, 2, Row{"artifact": note + 1, "request": request, "oid": oid})
	s.deny(op, 2, Row{"artifact": note, "request": request + 1, "oid": oid})
	s.deny(op, 2, Row{"artifact": note, "request": request, "oid": strings.Repeat("e", 40)})
	state := s.read(Identity{User: "lead"}, 1)
	s.assert(state["environments"].([]Row)[0]["can_check"] == true, "only enabled targets offer a check")
	// Reserve the real command without invoking its Docker post-commit callback.
	var post func()
	var id int64
	cmd := s.req(op, 2, args)
	s.tx(func(t Tx) {
		x := t.bind(Identity{User: "lead"}, 1)
		x.id = 2
		x.issue = t.one("select * from issue where id=?", x.id)
		x.event, _ = t.record(1, x.me, 0, 1, x.id, cmd)
		id = x.event
		x.c = cmd
		x.op = op
		s.reserveCheck(x, &post)
		t.finish(id, x.res)
	})
	s.assert(post != nil && s.one(pendingChecks).n("id") == id, "accepted exactly one sealed artifact")
	s.deny(op, 2, args)
	s.assert(s.command(Identity{User: "lead"}, cmd).n("event") == id, "duplicate click replays the receipt")
	s.finishCheck(id, "failed", "模拟测试失败", "error")
	s.finishCheck(id, "passed", "迟到的结果", "")
	s.assert(s.one(pendingChecks) == nil && s.one("select json_extract(result,'$.stage') stage from activity where reply_to_id=?", id).s("stage") == "failed", "late output cannot replace the first result")
	s.assert(s.one("select * from pending_request where id=?", request) != nil && s.one("select * from selection") == nil && s.one("select * from apply_operation") == nil, "check does not adopt or publish")
	s.do("adopt", 2, Row{"request": request})
	s.deny(op, 2, args)
}

func TestCheckLimits(t *testing.T) {
	var tail checkTail
	for _, v := range []string{"first", strings.Repeat("b", 8000), strings.Repeat("c", 10), "end"} {
		if n, e := tail.Write([]byte(v)); n != len(v) || e != nil {
			t.Fatal(n, e)
		}
	}
	if len(tail) != 4096 || !strings.HasSuffix(string(tail), "ccccccccccend") {
		t.Fatal("check output not bounded")
	}
	command := strings.Join(checkArgs("image", "name"), " ")
	for _, arg := range []string{"--network=none", "--pull=never", "--cap-drop=ALL", "--security-opt=no-new-privileges", "timeout", "cosolve-check all"} {
		if !strings.Contains(command, arg) {
			t.Fatal("missing", arg)
		}
	}
	for _, arg := range []string{"--mount", "--volume", "CODEX_HOME", "COSOLVE_TOKEN", "--privileged"} {
		if strings.Contains(command, arg) {
			t.Fatal("unnecessary input", arg)
		}
	}
}

func TestOfflineCheckUsesSealedArchive(t *testing.T) {
	s, _ := collaborationRepo(t)
	work := s.work(s.one("select folder from workspace where issue=1").s("folder"))
	oid := commitFile(work, "sealed")
	s.do("save_note", 1, Row{"kind": "artifact", "key": "code", "body": "待复验", "git": 1, "evidence": oid})
	commitFile(work, "changed")
	// The test runner consumes a real Git tar stream but never runs its contents.
	dir := t.TempDir()
	check(os.WriteFile(filepath.Join(dir, "docker"), []byte(`#!/bin/sh
set -eu
[ "$1" = run ]
tar -xOf - design.txt
exit "$TEST_EXIT"
`), 0700))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, tc := range []struct{ code, stage string }{{"0", "passed"}, {"1", "failed"}, {"125", "interrupted"}} {
		t.Setenv("TEST_EXIT", tc.code)
		var tail checkTail
		stage, reason := s.offlineCheck(1, oid, "fixture", "check", &tail)
		if stage != tc.stage || string(tail) != "sealed\n" {
			t.Fatalf("exit %s: %s %s %q", tc.code, stage, reason, tail)
		}
	}
	var tail checkTail
	if stage, _ := s.offlineCheck(1, strings.Repeat("0", 40), "fixture", "check", &tail); stage != "interrupted" || len(tail) > 0 {
		t.Fatal("missing snapshot must not reach the runner")
	}
}
