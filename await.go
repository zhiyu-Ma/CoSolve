package main

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

// One row per dependency keeps the existing foreign key and source index.
// The canonical group key distinguishes overlapping sets and makes order
// irrelevant on retries. Singletons retain their original subscription key.
func awaitKey(kind string, ids []int64) string {
	key := "await:" + kind
	if len(ids) > 1 {
		key += ":" + jsonText(ids)
	}
	return key
}

func (x *Action) awaitProvider() {
	require(x.owns(x.id), "仅当前问题负责人可以等待")
	kind := required(x.c, "kind")
	require(kind == "resolved" || kind == "git", "等待条件须为 resolved 或 git")
	ids := []int64{x.c.n("provider")}
	if raw, ok := x.c["providers"]; ok {
		require(x.c["provider"] == nil, "请只指定 provider 或 providers")
		require(json.Unmarshal([]byte(jsonText(raw)), &ids) == nil && len(ids) > 0, "providers 须为非空问题编号数组")
		slices.Sort(ids)
		ids = slices.Compact(ids)
	}
	require(ids[0] > 0, "请指定有效的提供方")
	result := x.awaitState(x.p, x.id, kind, ids)
	x.res = result
	if result.s("status") != "waiting" {
		return
	}
	key := awaitKey(kind, ids)
	for _, provider := range ids {
		id := x.one(`select id from subscription where project_id=? and receiver_id=? and source_kind='issue'
 and source_id=? and event_kind=? and mode='wake' and once_only=1 and disabled_at is null`, x.p, x.id, provider, key).n("id")
		if id == 0 {
			id = x.exec(`insert into subscription(project_id,receiver_id,source_id,event_kind,mode,once_only)
 values(?,?,?,?,'wake',1)`, x.p, x.id, provider, key)
		}
		if provider == ids[0] {
			result["subscription"] = id
		}
	}
}

// Recheck even previously satisfied members. A resolution can be reopened
// or superseded while another provider is still working.
func (t Tx) awaitState(p, receiver int64, kind string, ids []int64) Row {
	items := []Row{}
	status := "ready"
	for _, id := range ids {
		item := t.awaitItem(p, receiver, id, kind)
		items = append(items, item)
		if status != "blocked" && item.s("status") != "ready" {
			status = item.s("status")
		}
	}
	result := Row{"receiver_id": receiver, "kind": kind, "status": status, "ready": status == "ready", "items": items}
	if len(items) == 1 {
		for k, v := range items[0] {
			result[k] = v
		}
	}
	return result
}

func (t Tx) awaitItem(p, receiver, provider int64, kind string) Row {
	i := t.one(`select i.* from dependency d join issue i on i.project_id=d.project_id and i.id=d.provider_id
 where d.project_id=? and d.consumer_id=? and d.provider_id=?`, p, receiver, provider)
	require(i != nil, "请先建立本项目内的依赖")
	item := Row{"provider": provider, "definition_rev": i.n("definition_rev"), "state": i.s("state"), "status": "ready", "ready": true}
	resolved := i.s("state") == "resolved" && i.n("resolved_rev") == i.n("definition_rev")
	if kind == "resolved" && resolved {
		e := t.one(`select id,reason from activity where project_id=? and issue_id=? and kind in ('resolve','confirm_resolution') order by id desc limit 1`, p, provider)
		item["resolved_rev"], item["provider_event"], item["reason"] = i.n("resolved_rev"), e.n("id"), e.s("reason")
		return item
	}
	if kind == "git" {
		n := t.one(`select n.id,n.event_id,s.oid,s.environment from note n join snapshot s on s.artifact=n.id
 where n.project_id=? and n.issue_id=? and n.kind='artifact' order by n.id desc limit 1`, p, provider)
		if n != nil {
			item["artifact"], item["oid"] = n.n("id"), n.s("oid")
			item["provider_event"], item["environment"] = n.n("event_id"), n.n("environment")
			return item
		}
	}
	item["ready"], item["status"] = false, "blocked"
	switch i.s("state") {
	case "terminated":
		item["reason"] = "提供方已终止"
	case "paused":
		item["reason"] = "提供方已暂停"
	default:
		run := t.one("select id,phase from run where issue_id=? and owner_epoch=? order by id desc limit 1", provider, i.n("owner_epoch"))
		if resolved {
			item["reason"] = "提供方已解决但未封存 Git 成果"
		} else if run.s("phase") == "failed" {
			item["reason"], item["run"] = "提供方最近一次运行失败", run.n("id")
		} else {
			item["status"] = "waiting"
		}
	}
	return item
}

const activeAwait = `source_kind='issue' and mode='wake' and once_only=1 and disabled_at is null
 and (event_kind in ('await:resolved','await:git') or event_kind glob 'await:resolved:*' or event_kind glob 'await:git:*' or event_kind glob 'await:check:*')`

// awaitStates exposes active waits only. A dependency on its own is not a wait.
func (t Tx) awaitStates(project int64) []Row {
	states := []Row{}
	for _, s := range t.all(`select * from subscription where id in (
 select min(id) from subscription where project_id=? and `+activeAwait+`
 group by receiver_id,event_kind,case when event_kind in ('await:resolved','await:git') then source_id end)
 order by id`, project) {
		if state := t.awaitGroup(s); state != nil {
			states = append(states, state)
		}
	}
	return states
}

func (t Tx) awaitGroup(s Row) Row {
	key := s.s("event_kind")
	kind, _, _ := strings.Cut(strings.TrimPrefix(key, "await:"), ":")
	receiver, p := s.n("receiver_id"), s.n("project_id")
	ids := []int64{s.n("source_id")}
	first := s.n("id")
	if kind == "check" {
		artifact, err := strconv.ParseInt(strings.TrimPrefix(key, "await:check:"), 10, 64)
		if err != nil {
			return nil
		}
		item := t.one(checkState, p, ids[0], artifact)
		if item == nil {
			return nil
		}
		item["provider"] = ids[0]
		checkStatus(item)
		return Row{"kind": kind, "receiver_id": receiver, "subscription": first, "ready": item["ready"], "status": item["status"], "items": []Row{item}}
	}
	if key != "await:"+kind {
		ids = nil
		for _, r := range t.all("select id,source_id from subscription where receiver_id=? and event_kind=? and "+activeAwait+" order by source_id", receiver, key) {
			if len(ids) == 0 {
				first = r.n("id")
			}
			ids = append(ids, r.n("source_id"))
		}
		// Unlink cascades through the dependency FK. Never turn a partial
		// group into a smaller successful wait.
		if awaitKey(kind, ids) != key {
			return nil
		}
	}
	state := t.awaitState(p, receiver, kind, ids)
	state["subscription"] = first
	return state
}

func (t Tx) dispatchAwait(a Row) {
	id, event := a.n("issue_id"), a.n("id")
	filter := "source_id=?"
	args := []any{id}
	switch a.s("kind") {
	case "resume", "unlink":
		filter = "(source_id=? or receiver_id=?)"
		args = append(args, id)
	case "resolve", "confirm_resolution", "save_note", "terminate", "pause", "run_failed":
	default:
		return
	}
	seen := map[int64]bool{}
	for _, s := range t.all("select * from subscription where "+filter+" and "+activeAwait, args...) {
		receiver := s.n("receiver_id")
		state := t.awaitGroup(s)
		if state == nil {
			t.cancelAwait(s)
			continue
		}
		sub := state.n("subscription")
		if seen[sub] || state.s("status") == "waiting" || !t.has("select 1 from issue where id=? and state in ('active','resolved')", receiver) {
			continue
		}
		seen[sub] = true
		t.deliver(event, receiver, "wake", s.n("id"))
		t.cancelAwait(s)
	}
}

func (t Tx) cancelAwait(s Row) {
	if strings.Count(s.s("event_kind"), ":") > 1 {
		t.exec("update subscription set disabled_at=unixepoch() where receiver_id=? and event_kind=? and "+activeAwait, s.n("receiver_id"), s.s("event_kind"))
	}
}
