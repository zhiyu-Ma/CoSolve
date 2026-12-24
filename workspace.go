package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var oidPattern = regexp.MustCompile("^[0-9a-f]{40}([0-9a-f]{24})?$")

func rawGit(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	return gitOutput(ctx, dir, nil, args...)
}
func gitOutput(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir, "-c", "core.hooksPath=" + os.DevNull, "-c", "protocol.allow=never", "-c", "protocol.file.allow=always", "-c", "fetch.fsckObjects=true", "-c", "core.autocrlf=false"}, args...)...)
	// A Git helper may outlive its parent while holding an output pipe open.
	// Keep a timed-out fetch from holding the application's command lock.
	if len(args) > 0 && args[0] == "fetch" {
		cmd.WaitDelay = 5 * time.Second
	}
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "GIT_NO_REPLACE_OBJECTS=1")
	cmd.Env = append(cmd.Env, env...)
	b, e := cmd.Output()
	return strings.TrimSpace(string(b)), e
}
func git(dir string, args ...string) string {
	s, e := rawGit(dir, args...)
	if e != nil {
		log.Printf("git %s: %v", args[0], e)
		panic(invalid("Git 操作失败 · " + args[0]))
	}
	return s
}
func target(p int64, ref string) Target {
	d := config().Targets[ref]
	require(d.Project == p && filepath.IsAbs(d.Repo) && strings.HasPrefix(d.Branch, "refs/heads/"), "目标不在该项目的服务端许可清单中")
	return d
}
func (d Target) head() string {
	require(git(d.Repo, "rev-parse", "--is-bare-repository") == "true", "只支持本机裸仓库")
	git(d.Repo, "check-ref-format", d.Branch)
	return git(d.Repo, "rev-parse", "--verify", d.Branch+"^{commit}")
}
func (x *Action) register() {
	require(x.can("manage_settings") && x.id == 0, "需要项目设置权限")
	ref := required(x.c, "ref")
	d := target(x.p, ref)
	id := x.exec("insert into environment(project_id,location) values(?,?)", x.p, ref)
	x.exec("insert into binding values(?,?,?)", id, d.Repo, d.Branch)
	x.res["environment"] = id
}
func (t Tx) bound(p, env int64) Target {
	row := t.one("select * from environment e join binding b on e.id=b.environment where e.project_id=? and e.id=? and e.retired_at is null", p, env)
	require(row != nil, "未登记公共目标")
	d := target(p, row.s("location"))
	require(row.s("repo") == d.Repo && row.s("branch") == d.Branch, "目标配置已变更")
	return d
}
func (a *App) work(folder string) string { return filepath.Join(a.dir, "work", folder) }
func (a *App) vault(env int64) string    { return filepath.Join(a.dir, "objects", fmt.Sprint(env)) }
func bare(path string)                   { check(os.MkdirAll(path, 0700)); git(path, "init", "--bare") }

// Materialize only the authorized history. No origin remote or alternate object directory remains.
func (a *App) checkout(d Target, env int64, folder string) string {
	base := d.head()
	v := a.vault(env)
	bare(v)
	git(v, "fetch", "--no-auto-maintenance", "--no-tags", d.Repo, base+":refs/bases/"+base)
	w := a.work(folder)
	check(os.MkdirAll(w, 0700))
	git(w, "init", "-b", "work")
	git(w, "fetch", "--no-auto-maintenance", "--no-tags", v, base)
	git(w, "reset", "--hard", base)
	check(os.Remove(filepath.Join(w, ".git", "FETCH_HEAD")))
	return base
}

// Never use the agent's Git configuration, hooks, alternates or refs on the host.
var objectName = regexp.MustCompile(`^([0-9a-f]{2}/[0-9a-f]{38}|pack/pack-[0-9a-f]{40}\.(idx|pack))$`)

func (a *App) importCommit(w Row, oid string) string {
	require(oidPattern.MatchString(oid), "需要完整提交号")
	tmp, e := os.MkdirTemp(a.dir, "import-")
	check(e)
	defer os.RemoveAll(tmp)
	bare(tmp)
	root, e := os.OpenRoot(a.work(w.s("folder")))
	check(e)
	defer root.Close()
	obj := ".git/objects"
	dirs, e := root.Open(obj)
	check(e)
	defer dirs.Close()
	entries, e := dirs.ReadDir(-1)
	check(e)
	for _, entry := range entries {
		if !entry.IsDir() || len(entry.Name()) != 2 && entry.Name() != "pack" {
			continue
		}
		sub, e := root.Open(filepath.Join(obj, entry.Name()))
		check(e)
		files, e := sub.ReadDir(-1)
		sub.Close()
		check(e)
		for _, f := range files {
			rel := entry.Name() + "/" + f.Name()
			if !objectName.MatchString(rel) || !f.Type().IsRegular() {
				continue
			}
			src, e := root.Open(obj + "/" + rel)
			check(e)
			dst := filepath.Join(tmp, "objects", rel)
			check(os.MkdirAll(filepath.Dir(dst), 0700))
			out, e := os.Create(dst)
			check(e)
			_, e = io.Copy(out, src)
			src.Close()
			check(out.Close())
			check(e)
		}
	}
	require(git(tmp, "cat-file", "-t", oid) == "commit", "无效成果提交")
	base := w.s("base")
	git(tmp, "merge-base", "--is-ancestor", base, oid)
	if source := w.s("integration_oid"); source != "" {
		_, err := rawGit(tmp, "merge-base", "--is-ancestor", source, oid)
		require(err == nil, "整合结果缺少原成果，请合并 refs/integration/source 并保留双方历史后提交")
	}
	git(tmp, "update-ref", "refs/heads/result", oid)
	git(tmp, "fsck", "--strict", "--no-dangling", oid)
	v := a.vault(w.n("environment"))
	git(v, "fetch", "--no-auto-maintenance", "--no-tags", tmp, oid+":refs/results/"+oid)
	return clipped(git(v, "diff", "--no-ext-diff", "--stat", "-p", base, oid))
}
func clipped(s string) string {
	if len(s) > 64000 {
		return s[:64000] + "…（预览已截断）"
	}
	return s
}
func (a *App) preview(auth Identity, c Row) Row {
	a.gate.Lock()
	defer a.gate.Unlock()
	var w Row
	var d Target
	a.tx(func(t Tx) {
		x := t.bind(auth, c.n("project"))
		x.id = c.n("issue")
		x.issue = t.one("select * from issue where id=? and project_id=?", x.id, x.p)
		d = t.bound(x.p, c.n("environment"))
		if x.owns(x.id) || x.upper() {
			w = t.one("select * from workspace where issue=? and environment=?", x.id, c.n("environment"))
		}
	})
	res := Row{"head": d.head(), "branch": d.Branch}
	if w != nil {
		path := a.work(w.s("folder"))
		tmp, e := os.MkdirTemp(a.dir, "preview-")
		check(e)
		defer os.RemoveAll(tmp)
		bare(tmp)
		base := w.s("base")
		git(tmp, "fetch", "--no-auto-maintenance", "--no-tags", a.vault(w.n("environment")), base)
		git(tmp, "read-tree", base)
		res["diff"] = clipped(git(tmp, "--work-tree="+path, "diff", "--no-ext-diff", base) + "\n" + git(tmp, "--work-tree="+path, "ls-files", "--others", "--exclude=.git/"))
	}
	return res
}

type prepared struct {
	destination        string
	folder, base, diff string
	receipt            Row
	sources            []Row
}

func (a *App) prepare(auth Identity, c Row) prepared {
	var out prepared
	ready := false
	defer func() {
		if !ready && out.folder != "" {
			os.RemoveAll(a.work(out.folder))
		}
	}()
	if c.s("action") == "child" && c.n("integration") != 0 {
		a.checkIntegration(auth, c)
		return out
	}
	op := c.s("action")
	if !(op == "delegate_task" || op == "collect_artifact" || op == "workspace" || c.s("action") == "save_note" && c.n("git") == 1) {
		return out
	}
	var d Target
	var w Row
	var source Row
	var receipts []Row
	var skip bool
	a.tx(func(t Tx) {
		x := t.bind(auth, c.n("project"))
		if t.has("select 1 from activity where project_id=? and actor_id=? and run_id is ? and command_id=?", x.p, x.me, null(x.run), c.s("command")) {
			skip = true
			return
		}
		x.id = c.n("issue")
		x.issue = t.one("select * from issue where id=? and project_id=?", x.id, x.p)
		require(x.issue != nil && x.issue.n("version") == c.n("version") && x.issue.s("state") != "terminated", "请刷新问题")
		w = t.one("select * from workspace where issue=?", x.id)
		x.c = c
		if op == "delegate_task" || op == "collect_artifact" {
			require(len(required(c, "command")) <= 160 && len(c.s("command")) <= 160, "请检查命令编号")
		}
		if op == "delegate_task" {
			require(x.owns(x.id) && c.n("integration") == 0 && (c.s("mode") == "write" || c.s("mode") == "read"), "需要负责人指定工作区模式")
			require(x.has("select 1 from participant where project_id=? and id=? and enabled and kind='agent'", x.p, c.n("person")), "请选择可用助手")
			required(c, "title")
			required(c, "scope")
			required(c, "criteria")
			required(c, "reason")
			d = t.bound(x.p, c.n("environment"))
			return
		}
		if op == "collect_artifact" {
			out.receipt = x.collectionSource(w)
			return
		}
		if op == "workspace" {
			require((x.owns(x.id) || x.upper()) && w == nil && !t.has("select 1 from run where issue_id=? and ended_at is null", x.id), "请检查权限、工作区与运行状态")
			d = t.bound(x.p, c.n("environment"))
		} else {
			receipts = t.all(`select max(id) receipt,json_extract(result,'$.provider') provider,json_extract(result,'$.artifact') artifact,json_extract(result,'$.oid') oid from activity where project_id=? and issue_id=? and kind='collect_artifact' and json_extract(result,'$.environment')=? group by artifact,provider,oid`, x.p, x.id, w.n("environment"))
			require(x.owns(x.id) && w.s("mode") == "write" && c.s("kind") == "artifact", "需要可写工作区和成果版本")
		}
		if id := t.one("select json_extract(result,'$.integration') source from activity where project_id=? and issue_id=? and kind='child'", x.p, x.id).n("source"); id != 0 {
			source = t.integrationSource(x.p, x.issue.n("parent_id"), id)
			if w == nil {
				require(source.n("environment") == c.n("environment") && c.s("mode") == "write", "请使用原成果对应的可写目标")
			} else {
				w["integration_oid"] = source.s("oid")
			}
		}
	})
	if skip {
		return out
	}
	if op == "collect_artifact" {
		a.exportBundle(w, out.receipt)
		out.destination = w.s("folder")
	} else if d.Repo != "" {
		out.folder = token()
		out.base = a.checkout(d, c.n("environment"), out.folder)
		if source != nil {
			oid := source.s("oid")
			require(a.relation(d, source, out.base) == "diverged", "目标已变化，请刷新后核对原成果")
			git(a.work(out.folder), "fetch", "--no-auto-maintenance", "--no-write-fetch-head", "--no-tags", a.vault(source.n("environment")), oid+":refs/integration/source")
		}
	} else {
		out.diff = a.importCommit(w, required(c, "evidence"))
		out.sources = a.includedSources(w, c.s("evidence"), receipts)
	}
	ready = true
	return out
}
func (a *App) workspace(x *Action, post *func()) {
	require(!x.has("select 1 from run where issue_id=? and ended_at is null", x.id), "请先确认运行已退出")
	if x.op == "workspace" {
		mode := x.c.s("mode")
		require(mode == "write" || mode == "read", "请选择只读或可写")
		x.exec("insert into workspace values(?,?,?,?,?)", x.id, x.c.n("environment"), x.pre.base, mode, x.pre.folder)
		x.res["base"] = x.pre.base
	} else {
		w := x.one("select * from workspace where issue=?", x.id)
		require(w != nil && x.c.s("confirm") == w.s("base"), "请先检查未保存改动并确认基线")
		x.exec("delete from workspace where issue=?", x.id)
		*post = func() { check(os.RemoveAll(a.work(w.s("folder")))) }
	}
}
func (a *App) snapshot(x *Action, n int64, post *func()) {
	x.exec("insert into snapshot select ?,environment,?,? from workspace where issue=?", n, x.c.s("evidence"), x.pre.diff, x.id)
}

// Review reads only the sealed result's registered ref. Slow Git operations
// must not hold either the SQLite transaction or the command gate.
func (a *App) review(auth Identity, c Row) Row {
	var d Target
	var bindingErr error
	validate := func(t Tx) {
		x := t.bind(auth, c.n("project"))
		require(t.has(`select 1 from snapshot s join note n on n.id=s.artifact
			join environment e on e.id=s.environment and e.project_id=n.project_id
			where n.project_id=? and n.issue_id=? and n.kind='artifact'
			and s.artifact=? and s.environment=? and s.oid=?`,
			x.p, c.n("issue"), c.n("artifact"), c.n("environment"), c.s("oid")), "请重新选择项目成果")
		bindingErr = protect(func() { d = t.bound(x.p, c.n("environment")) })
	}
	a.tx(validate)
	result := Row{"version": version}
	if bindingErr == nil {
		target := d
		var head, relation string
		err := protect(func() { head = d.head(); relation = a.relation(d, c, head) })
		result["checked"] = now()
		a.tx(validate)
		if err == nil && bindingErr == nil && d.Repo == target.Repo && d.Branch == target.Branch && oidPattern.MatchString(head) {
			result["head"] = head
			result["relation"] = relation
			result["branch"] = d.Branch
			return result
		}
	}
	result["checked"] = now()
	result["error"] = "无法读取公共分支，请检查目标绑定和 Git 引用"
	return result
}
