package main

import (
	"bytes"
	"crypto/sha256"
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

// Pin each directory independently. Never follow a workspace symlink into
// another directory, or run host Git against agent-controlled metadata.
func collectionDir(parent *os.Root, name string, create bool) *os.Root {
	if create {
		if err := parent.Mkdir(name, 0700); err != nil && !os.IsExist(err) {
			check(err)
		}
	}
	info, err := parent.Lstat(name)
	require(err == nil && info.IsDir(), "领取目录缺失或不是独立目录")
	child, err := parent.OpenRoot(name)
	check(err)
	return child
}

// Publish only complete files, without replacing existing objects or refs.
// A retry can reuse a byte-identical file left by an earlier import.
func publishCollected(dir *os.Root, name string, src io.Reader) {
	tmp := "tmp-" + token()
	dst, err := dir.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0444)
	check(err)
	defer dir.Remove(tmp)
	want := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, want), src)
	closeErr := dst.Close()
	check(err)
	check(closeErr)
	if err := dir.Link(tmp, name); !os.IsExist(err) {
		check(err)
		return
	}
	info, err := dir.Lstat(name)
	require(err == nil && info.Mode().IsRegular() && info.Size() == n, "领取文件冲突")
	f, err := dir.Open(name)
	check(err)
	defer f.Close()
	got := sha256.New()
	_, err = io.Copy(got, f)
	check(err)
	require(bytes.Equal(got.Sum(nil), want.Sum(nil)), "领取文件内容不一致")
}

// Fetch only the sealed history into a clean repository. Publish its pack
// before the index, and the private ref last. HEAD and the index stay intact.
func (a *App) collectCommit(w, r Row) {
	v := a.vault(w.n("environment"))
	oid, base := r.s("oid"), w.s("base")
	source := "refs/results/" + oid
	ref := "refs/cosolve/" + oid
	require(oidPattern.MatchString(oid) && git(v, "rev-parse", "--verify", source) == oid, "封存引用已变化")
	tmp, err := os.MkdirTemp(a.dir, "collect-")
	check(err)
	defer os.RemoveAll(tmp)
	bare(tmp)
	git(tmp, "fetch", "--no-auto-maintenance", "--no-tags", v, source+":"+ref)
	require(git(tmp, "rev-parse", "--verify", ref+"^{commit}") == oid, "导入提交与指定版本不符")
	git(tmp, "fsck", "--strict", "--no-dangling", oid)
	sum := git(tmp, "pack-objects", "--all", "--threads=1", filepath.Join(tmp, "pack"))
	require(oidPattern.MatchString(sum), "无法生成独立对象包")
	r["diff"] = clipped(git(v, "diff", "--no-ext-diff", "--no-textconv", "--stat", base, oid, "--"))

	work, err := os.OpenRoot(a.work(""))
	check(err)
	defer work.Close()
	root := collectionDir(work, w.s("folder"), false)
	defer root.Close()
	meta := collectionDir(root, ".git", false)
	defer meta.Close()
	objects := collectionDir(meta, "objects", false)
	defer objects.Close()
	packs := collectionDir(objects, "pack", true)
	defer packs.Close()
	refs := collectionDir(meta, "refs", false)
	defer refs.Close()
	target := collectionDir(refs, "cosolve", true)
	defer target.Close()
	for _, ext := range []string{".pack", ".idx"} {
		name := "pack-" + sum + ext
		f, err := os.Open(filepath.Join(tmp, name))
		check(err)
		defer f.Close()
		publishCollected(packs, name, f)
	}
	publishCollected(target, oid, strings.NewReader(oid+"\n"))
	r["imported"], r["ref"], r["base"] = true, ref, base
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
