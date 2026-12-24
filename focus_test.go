package main

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestFocusBacklog(t *testing.T) {
	d := Row{"origin": 2, "issues": []Row{{"id": 2}, {"id": 9}}}
	for _, k := range []string{"events", "runs", "notes", "deliveries", "requests", "revisions", "grants", "workspaces", "subscriptions"} {
		d[k] = []Row{}
	}
	requests := []Row{{"id": 1, "to_issue_id": 2, "stage": "open", "reason": "旧申请"}}
	deliveries := []Row{{"event_id": 1, "receiver_id": 2, "delivered_at": 1, "mode": "wake"}}
	events := []Row{{"id": 1, "issue_id": 9, "reason": "外部提醒"}}
	for i := 2; i <= 60; i++ {
		requests = append(requests, Row{"id": i, "issue_id": 2, "stage": "closed"})
		deliveries = append(deliveries, Row{"event_id": i, "receiver_id": 2, "handled_at": 1})
		events = append(events, Row{"id": i, "issue_id": 2})
	}
	d["requests"], d["deliveries"], d["events"] = requests, deliveries, events
	got := focusContext(d)
	if len(got["issues"].([]Row)) != 1 {
		t.Error("unrelated issue")
	}
	for _, k := range []string{"requests", "deliveries", "events"} {
		rows := got[k].([]Row)
		if len(rows) == 0 || rows[0].n("id")+rows[0].n("event_id") != 1 {
			t.Error("missing oldest", k)
		}
	}
}

func TestFocusRelationsAndVersions(t *testing.T) {
	d := Row{"origin": 2, "issues": []Row{
		{"id": 1}, {"id": 2, "parent_id": 1, "definition_rev": 3, "resolved_rev": 1, "version": 17}, {"id": 3, "parent_id": 2}, {"id": 4}, {"id": 5}, {"id": 6, "parent_id": 1, "title": "无关"},
	}, "deps": []Row{{"consumer_id": 2, "provider_id": 4}, {"consumer_id": 5, "provider_id": 2}, {"consumer_id": 4, "provider_id": 6}},
		"requests": []Row{{"issue_id": 3, "to_issue_id": 2, "stage": "processing", "details": `{"artifact":2}`}},
		"notes": []Row{
			{"id": 1, "issue_id": 1, "note_key": "overview", "kind": "overview", "body": "上级判断"},
			{"id": 2, "issue_id": 3, "kind": "artifact", "note_key": "code", "rev": 1, "evidence_ref": "旧版提交", "context": "仅适用旧环境"},
			{"id": 3, "issue_id": 3, "kind": "artifact", "note_key": "code", "rev": 2},
			{"id": 4, "issue_id": 4, "note_key": "check", "rev": 1, "body": "已过期"},
			{"id": 5, "issue_id": 4, "note_key": "check", "rev": 2, "body": "当前结论"},
			{"id": 6, "issue_id": 6, "body": "无关"},
		},
		"events":       []Row{{"id": 7, "issue_id": 4, "reason": "依赖变化"}, {"id": 8, "issue_id": 6, "reason": "无关"}},
		"revisions":    []Row{{"issue_id": 2, "rev": 1, "criteria": "旧标准"}},
		"snapshots":    []Row{{"diff": "无关"}},
		"members":      []Row{{"id": 1, "kind": "agent", "enabled": 1, "settings": "无关"}},
		"applications": []Row{{"executor_id": 6, "artifact_id": 6, "detail": "无关"}},
		"workspaces":   []Row{{"issue": 2, "base": "基线"}, {"issue": 6, "base": "无关"}}}
	before := jsonText(d)
	got := focusContext(d)
	body := jsonText(got)
	if len(got["issues"].([]Row)) != 5 || len(got["deps"].([]Row)) != 2 || strings.Contains(body, "无关") || strings.Contains(body, "已过期") {
		t.Fatal(body)
	}
	for _, want := range []string{"基线", "上级判断", "旧版提交", "仅适用旧环境", "当前结论", "旧标准", "依赖变化", `"version":17`} {
		if !strings.Contains(body, want) {
			t.Error("missing", want)
		}
	}
	if before != jsonText(d) {
		t.Fatal("source changed")
	}
}

func TestFocusBudget(t *testing.T) {
	long := strings.Repeat("验证", 1000)
	notes := []Row{{"id": 1, "issue_id": 1, "kind": "overview", "body": "保留概览"}, {"id": 2, "issue_id": 1, "kind": "artifact", "note_key": "code", "evidence_ref": "成果"}}
	for i := 3; i < 400; i++ {
		notes = append(notes, Row{"id": i, "issue_id": 1, "note_key": jsonText(i), "body": long})
	}
	got := focusContext(Row{"origin": 1, "issues": []Row{{"id": 1, "scope": long}}, "notes": notes})
	body := jsonText(got)
	if len(body) > 30000 || !strings.Contains(body, "保留概览") || !strings.Contains(body, "成果") || got["issues"].([]Row)[0].s("scope") != long || got["focus"].(Row)["omitted"].(Row).n("notes") == 0 {
		t.Fatal("budget or priority", len(body))
	}
	for _, r := range got["notes"].([]Row) {
		if r.n("id") >= 3 && (r["truncated"] != true || !utf8.ValidString(r.s("body"))) {
			t.Fatal("invalid excerpt")
		}
	}
}

func TestFocusRead(t *testing.T) {
	s := setup(t)
	s.do("save_note", 1, Row{"key": "overview", "kind": "overview", "body": "当前判断"})
	d := s.read(Identity{User: s.user}, 1)
	d["origin"] = int64(1)
	if focusContext(d)["notes"].([]Row)[0].s("body") != "当前判断" {
		t.Fatal("read projection")
	}
}
