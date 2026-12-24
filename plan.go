package main

import (
	"encoding/json"
	"strings"
)

// A draft has local keys, never database ids. One command owns the full
// transaction and its receipt, even when the response has to be replayed.
type planItem struct {
	Key, Title, Criteria, Scope string
	Needs                       []struct{ Provider, Reason string }
}

func (x *Action) createPlan(a *App) {
	require(x.run == 0 && x.owns(x.id), "仅当前负责人可确认拆解")
	var items []planItem
	require(json.Unmarshal([]byte(jsonText(x.c["items"])), &items) == nil && len(items) > 0 && len(items) <= 32, "请核对拆解清单，单次最多 32 项")
	titles := map[string]bool{}
	lookup := map[string]*planItem{}
	for i := range items {
		row := &items[i]
		row.Title = strings.TrimSpace(row.Title)
		require(strings.TrimSpace(row.Key) != "" && lookup[row.Key] == nil && row.Title != "" && !titles[row.Title] && strings.TrimSpace(row.Criteria) != "", "每项需要不同标题和清晰的验收标准")
		require(!x.has("select 1 from issue i join issue_revision r on r.issue_id=i.id and r.rev=i.definition_rev where i.parent_id=? and r.title=? and i.state!='terminated'", x.id, row.Title), "已有同名子问题，请刷新核对")
		lookup[row.Key] = row
		titles[row.Title] = true
	}
	visited := map[string]int{}
	var visit func(string)
	visit = func(key string) {
		require(visited[key] != 1, "依赖形成循环，请调整后重试")
		if visited[key] == 2 {
			return
		}
		visited[key] = 1
		seen := map[string]bool{}
		for _, n := range lookup[key].Needs {
			require(lookup[n.Provider] != nil && !seen[n.Provider] && strings.TrimSpace(n.Reason) != "", "请核对依赖和原因")
			seen[n.Provider] = true
			visit(n.Provider)
		}
		visited[key] = 2
	}
	for _, it := range items {
		visit(it.Key)
	}

	ids := map[string]int64{}
	for _, it := range items {
		y := *x
		y.c = Row{"action": "child", "command": token(), "issue": x.id, "title": it.Title, "scope": it.Scope, "criteria": it.Criteria, "person": x.me, "reason": "按已确认的拆解创建", "plan": x.event}
		y.res, y.op = Row{}, "child"
		y.event, _ = x.record(x.p, x.me, 0, x.id, x.id, y.c)
		y.createIssue()
		ids[it.Key] = y.id
		x.finish(y.event, y.res)
	}
	for _, it := range items {
		for _, n := range it.Needs {
			y := *x
			y.id = ids[it.Key]
			y.origin = y.id
			y.issue = x.one("select * from issue where id=? and project_id=?", y.id, x.p)
			y.c = Row{"action": "depend", "command": token(), "issue": y.id, "provider": ids[n.Provider], "reason": n.Reason, "plan": x.event}
			y.op, y.res = "depend", Row{}
			y.event, _ = x.record(x.p, x.me, 0, y.id, y.id, y.c)
			var post func()
			y.act(a, &post)
			x.finish(y.event, y.res)
		}
	}
	x.exec("update issue set version=version+1 where id=?", x.id)
	x.res["issues"] = ids
	x.res["version"] = x.issue.n("version") + 1
}
