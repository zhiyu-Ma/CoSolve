package main

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// Read only a regular Markdown file listed in this project's sealed result.
// Neither a repository location nor a revision is accepted from the client.
func (a *App) document(id Identity, c Row) Row {
	var snap Row
	validate := func(t Tx) {
		x := t.bind(id, c.n("project"))
		row := t.one(`select s.* from snapshot s join note n on n.id=s.artifact
   join environment e on e.id=s.environment and e.project_id=n.project_id
   where n.project_id=? and n.issue_id=? and n.kind='artifact' and n.id=?`, x.p, c.n("issue"), c.n("artifact"))
		require(row != nil && oidPattern.MatchString(row.s("oid")), "请重新选择成果")
		if snap != nil {
			require(snap.s("oid") == row.s("oid") && snap.n("environment") == row.n("environment"), "结果已变化，请重新打开")
		}
		snap = row
	}
	a.tx(validate)
	path := c.s("path")
	require(documentInDiff(snap.s("diff"), path), "请从本次交付的文档中选择")
	oid := snap.s("oid")
	vault := a.vault(snap.n("environment"))
	require(git(vault, "rev-parse", "--verify", "refs/results/"+oid) == oid, "当前成果不可用")
	entry := git(vault, "--literal-pathspecs", "ls-tree", "-z", oid, "--", path)
	info, name, ok := strings.Cut(entry, "\t")
	parts := strings.Fields(info)
	require(ok && name == path+"\x00" && len(parts) == 3 && (parts[0] == "100644" || parts[0] == "100755") && parts[1] == "blob" && oidPattern.MatchString(parts[2]), "文档不可用")
	size, err := strconv.Atoi(git(vault, "cat-file", "-s", parts[2]))
	require(err == nil && size >= 0 && size <= 256*1024, "文档较大，请查看原始交付")
	body := git(vault, "cat-file", "blob", parts[2])
	require(utf8.ValidString(body) && !strings.ContainsRune(body, 0), "无法预览此文档")
	a.tx(validate)
	return Row{"artifact": c.n("artifact"), "path": path, "body": body}
}
func documentInDiff(diff, path string) bool {
	if !strings.HasSuffix(strings.ToLower(path), ".md") || strings.ContainsAny(path, "\r\n\t\x00\\") || len(path) > 512 {
		return false
	}
	for _, p := range strings.Split(path, "/") {
		if p == "" || p == "." || p == ".." {
			return false
		}
	}
	found := false
	for _, l := range strings.Split(diff, "\n") {
		if strings.HasPrefix(l, "diff --git ") {
			found = l == "diff --git a/"+path+" b/"+path
		}
		if found && l == "+++ b/"+path {
			return true
		}
	}
	return false
}
