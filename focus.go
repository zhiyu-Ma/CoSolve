package main

import (
	"encoding/json"
	"slices"
	"unicode/utf8"
)

// focusContext projects an already authorized read. It never modifies the
// source rows, which remain available through search.
func focusContext(data Row) Row {
	id := data.n("origin")
	out := Row{}
	for _, k := range []string{"origin", "me", "user", "version", "project"} {
		out[k] = data[k]
	}
	rows := func(k string) []Row { rs, _ := data[k].([]Row); return rs }
	related := map[int64]bool{id: true}
	issues := map[int64]Row{}
	for _, r := range rows("issues") {
		i := r.n("id")
		issues[i] = r
		if i == id && r.n("parent_id") != 0 {
			related[r.n("parent_id")] = true
		}
		if id != 0 && r.n("parent_id") == id {
			related[i] = true
		}
	}
	if id == 0 || issues[id] == nil {
		return Row{"origin": id, "error": "当前问题不存在"}
	}
	omitted := Row{}
	out["focus"] = Row{"omitted": omitted, "history": "用 read_evidence 指定 issue 和 event 或 note 查原文，search 查历史。truncated 标记节选。"}
	// read orders by the first column. Reserve space per collection so a
	// burst of events cannot displace notes or the current definition.
	const (
		skip = iota
		recent
		keep
	)
	collect := func(key string, budget int, rank func(Row) int) {
		picked := []Row{}
		for _, r := range slices.Backward(rows(key)) {
			priority := rank(r)
			if priority == skip {
				continue
			}
			if priority == recent && budget <= 0 {
				omitted[key] = omitted.n(key) + 1
				continue
			}
			limit := 1024
			if budget <= 0 {
				limit = 128
			}
			item := Row{}
			for k, v := range r {
				if k == "settings" || (key == "events" && budget <= 0 && k == "result") {
					continue
				}
				if s, ok := v.(string); ok && len(s) > limit && !(key == "issues" && r.n("id") == id) {
					n := limit
					for !utf8.RuneStart(s[n]) {
						n--
					}
					v = s[:n] + "…"
					item["truncated"] = true
				}
				item[k] = v
			}
			budget -= len(jsonText(item)) + 1
			picked = append(picked, item)
		}
		slices.Reverse(picked)
		out[key] = picked
	}
	collect("waits", 4096, func(r Row) int {
		if r.n("receiver_id") == id {
			return keep
		}
		return skip
	})
	collect("deps", 4096, func(r Row) int {
		a, b := r.n("consumer_id"), r.n("provider_id")
		if a == id || b == id {
			related[a] = true
			related[b] = true
			return keep
		}
		return skip
	})
	members := map[int64]bool{data.n("me"): true}
	collect("issues", 8192, func(r Row) int {
		i := r.n("id")
		if !related[i] {
			return skip
		}
		members[r.n("owner_id")] = true
		members[r.n("decision_person_id")] = true
		return keep
	})
	pending := map[int64]bool{}
	pinned := map[int64]bool{}
	collect("requests", 4096, func(r Row) int {
		if r.n("issue_id") != id && r.n("to_issue_id") != id {
			return skip
		}
		if r.s("stage") == "open" || r.s("stage") == "processing" {
			pending[r.n("source_event_id")] = true
			var details struct{ Artifact int64 }
			if json.Unmarshal([]byte(r.s("details")), &details) == nil && details.Artifact > 0 {
				pinned[details.Artifact] = true
			}
			return keep
		}
		return recent
	})
	collect("deliveries", 2048, func(r Row) int {
		if r.n("receiver_id") != id {
			return skip
		}
		if r["handled_at"] == nil {
			pending[r.n("event_id")] = true
			return keep
		}
		return recent
	})
	// Use event order because several runs can finish within one second.
	focus := out["focus"].(Row)
	var cursor int64
	for _, e := range slices.Backward(rows("events")) {
		if e.n("issue_id") == id && (e.s("kind") == "run_exited" || e.s("kind") == "run_failed") {
			cursor = e.n("id")
			break
		}
	}
	focus["previous_exit_event"] = cursor
	changes, waiting := []int64{}, []int64{}
	lastChange := map[int64]bool{}
	collect("events", 8192, func(r Row) int {
		i := r.n("issue_id")
		if related[i] && !lastChange[i] {
			lastChange[i] = true
			return keep
		}
		if pending[r.n("id")] {
			return keep
		}
		if related[r.n("issue_id")] || r.n("origin_issue_id") == id {
			return recent
		}
		return skip
	})
	for _, e := range out["events"].([]Row) {
		if pending[e.n("id")] {
			waiting = append(waiting, e.n("id"))
		}
		if cursor > 0 && e.n("id") > cursor {
			changes = append(changes, e.n("id"))
		}
	}
	focus["recent_event_ids"], focus["pending_event_ids"] = changes, waiting
	collect("revisions", 4096, func(r Row) int {
		i := r.n("issue_id")
		if related[i] && r.n("rev") == issues[i].n("resolved_rev") && r.n("rev") != issues[i].n("definition_rev") {
			return keep
		}
		if i == id {
			return recent
		}
		return skip
	})
	artifacts := map[int64]bool{}
	latestArtifact := map[int64]int64{}
	for _, r := range rows("notes") {
		if related[r.n("issue_id")] && r.s("kind") == "artifact" {
			artifacts[r.n("id")] = true
			latestArtifact[r.n("issue_id")] = r.n("id")
		}
	}
	collect("selections", 2048, func(r Row) int {
		if !artifacts[r.n("artifact")] {
			return skip
		}
		if pinned[r.n("artifact")] {
			return keep
		}
		return recent
	})
	for _, r := range out["selections"].([]Row) {
		pinned[r.n("artifact")] = true
	}
	collect("applications", 2048, func(r Row) int {
		if r.n("executor_id") != id && !artifacts[r.n("artifact_id")] {
			return skip
		}
		if r.s("stage") == "pending" || r.s("stage") == "unknown" {
			pinned[r.n("artifact_id")] = true
			return keep
		}
		return recent
	})
	type noteKey struct {
		issue int64
		key   string
	}
	seen := map[noteKey]bool{}
	collect("notes", 16384, func(r Row) int {
		i := r.n("issue_id")
		if !related[i] {
			return skip
		}
		k := noteKey{i, r.s("note_key")}
		latest := !seen[k]
		seen[k] = true
		if pinned[r.n("id")] || latest && (r.s("kind") == "overview" || r.s("kind") == "artifact" && latestArtifact[i] == r.n("id")) {
			return keep
		}
		if latest {
			return recent
		}
		return skip
	})
	sealed := map[int64]Row{}
	for _, r := range rows("snapshots") {
		sealed[r.n("artifact")] = r
	}
	for _, n := range out["notes"].([]Row) {
		if s := sealed[n.n("id")]; s != nil {
			n["oid"], n["environment"] = s.s("oid"), s.n("environment")
		}
	}
	own := func(r Row) int {
		if r.n("issue_id") == id {
			return recent
		}
		return skip
	}
	collect("runs", 2048, own)
	collect("grants", 2048, func(r Row) int {
		if r.n("issue_id") == id && r.n("valid") == 1 {
			return keep
		}
		return own(r)
	})
	collect("workspaces", 1024, func(r Row) int {
		if r.n("issue") == id {
			return keep
		}
		return skip
	})
	collect("subscriptions", 2048, func(r Row) int {
		if r.n("receiver_id") != id {
			return skip
		}
		if r["disabled_at"] == nil {
			return keep
		}
		return recent
	})
	collect("members", 2048, func(r Row) int {
		if members[r.n("id")] {
			return keep
		}
		if r.s("kind") == "agent" && r.n("enabled") == 1 {
			return recent
		}
		return skip
	})
	collect("permissions", 1024, func(r Row) int {
		if r.n("person_id") == data.n("me") {
			return recent
		}
		return skip
	})
	collect("environments", 2048, func(r Row) int {
		if r["issue_id"] == nil || r.n("issue_id") == id {
			return recent
		}
		return skip
	})
	return out
}
