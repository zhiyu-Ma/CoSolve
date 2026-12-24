package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
)

// The checkout is private until the transaction publishes both the child
// and its starting run. No dependency is implied by management.
func (x *Action) delegateTask(a *App, post *func()) {
	require(x.pre.folder != "" && x.c.n("integration") == 0, "请使用独立的新工作区")
	x.createIssue()
	x.issue = x.one("select * from issue where id=?", x.id)
	x.op = "workspace"
	a.workspace(x, post)
	x.exec("update issue set version=version+1 where id=?", x.id)
	x.res["version"] = x.issue.n("version") + 1
	x.res["environment"] = x.c.n("environment")
	x.res["mode"] = x.c.s("mode")
	x.res["run"] = x.reserve(0, required(x.c, "reason"))
}

func (x *Action) collectionSource(w Row) Row {
	require(x.owns(x.id) && w.s("mode") == "write", "仅负责人可在自己的可写副本领取")
	p := x.c.n("provider")
	require(p != x.id && x.has(`select 1 from issue i where i.project_id=? and i.id=? and
 (i.parent_id=? or exists(select 1 from dependency where consumer_id=? and provider_id=i.id))`, x.p, p, x.id, x.id), "请选择直接子问题或所依赖的问题")
	r := x.one(`select n.issue_id provider,n.rev,n.note_key,s.artifact,s.environment,s.oid
 from snapshot s join note n on n.id=s.artifact where n.project_id=? and n.issue_id=? and n.kind='artifact' and s.artifact=? and s.environment=? and s.oid=?`,
		x.p, p, x.c.n("artifact"), w.n("environment"), required(x.c, "expected"))
	require(r != nil, "请核对成果编号、完整提交和工作区目标")
	required(x.c, "reason")
	return r
}

// Git only runs in the trusted vault. The destination repository, its
// configuration and hooks are controlled by the agent.
func (a *App) exportBundle(w, r Row) {
	v := a.vault(w.n("environment"))
	oid := r.s("oid")
	ref := "refs/results/" + oid
	require(oidPattern.MatchString(oid) && git(v, "rev-parse", "--verify", ref) == oid, "封存引用已变化")
	tmp, err := os.MkdirTemp(a.dir, "bundle-")
	check(err)
	defer os.RemoveAll(tmp)
	file := filepath.Join(tmp, "source.bundle")
	git(v, "bundle", "create", file, ref)
	src, err := os.Open(file)
	check(err)
	defer src.Close()
	root, err := os.OpenRoot(a.work(w.s("folder")))
	check(err)
	defer root.Close()
	name := "cosolve-" + token()[:24] + ".bundle"
	dst, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	check(err)
	_, err = io.Copy(dst, src)
	closeErr := dst.Close()
	if err != nil || closeErr != nil {
		root.Remove(name)
		check(err)
		check(closeErr)
	}
	r["file"], r["ref"], r["base"] = name, ref, w.s("base")
}

// A receipt proves retrieval only. A later sealed candidate can separately
// attest which collected commits are reachable from it.
func (a *App) includedSources(w Row, oid string, receipts []Row) []Row {
	if len(receipts) == 0 {
		return nil
	}
	merged := git(a.vault(w.n("environment")), "for-each-ref", "--merged="+oid, "--format=%(objectname)", "refs/results/")
	included := map[string]bool{}
	for _, hash := range strings.Fields(merged) {
		included[hash] = true
	}
	var sources []Row
	for _, r := range receipts {
		if included[r.s("oid")] {
			sources = append(sources, r)
		}
	}
	return sources
}

// Look up one unabridged record without loading the project's history or
// exposing the original command input, runtime configuration or vault paths.
func (a *App) evidence(auth Identity, c Row) Row {
	var r Row
	a.tx(func(t Tx) {
		x := t.bind(auth, 0)
		id := c.n("issue")
		require(id > 0 && x.run != 0, "请指定项目内的问题")
		switch {
		case c.n("event") > 0 && c.n("note") == 0:
			r = t.one("select id,issue_id,origin_issue_id,actor_id,run_id,kind,reason,result,created_at from activity where project_id=? and issue_id=? and id=?", x.p, id, c.n("event"))
		case c.n("note") > 0 && c.n("event") == 0:
			r = t.one("select n.*,s.environment,s.oid,s.diff from note n left join snapshot s on s.artifact=n.id where n.project_id=? and n.issue_id=? and n.id=?", x.p, id, c.n("note"))
		}
		require(r != nil, "请核对问题及唯一的事件或认知编号")
	})
	return r
}
