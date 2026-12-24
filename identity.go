package main

import (
	"encoding/json"
	"fmt"
	"golang.org/x/crypto/bcrypt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

func (a *App) addUser(name, pass string) {
	require(strings.TrimSpace(name) == name && name != "" && len(name) <= 80 && len(pass) >= 10, "账号不能为空，密码至少 10 字节")
	hash, e := bcrypt.GenerateFromPassword([]byte(pass), 12)
	check(e)
	a.tx(func(t Tx) { t.exec("insert into account values(?,?)", name, string(hash)) })
}
func output(w http.ResponseWriter, n int, data any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(n)
	json.NewEncoder(w).Encode(data)
}

type Identity struct{ User, Key string }

func (a *App) routes(m *http.ServeMux) {
	var limiter sync.Mutex
	var next time.Time
	var slots = make(chan struct{}, 4)
	m.HandleFunc("POST /api/{op}", func(w http.ResponseWriter, r *http.Request) {
		var res any
		status := 400
		err := protect(func() {
			require(strings.HasPrefix(r.Header.Get("Content-Type"), "application/json"), "需要 JSON")
			c := Row{}
			require(json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&c) == nil, "无效输入")
			op := r.PathValue("op")
			if op == "login" {
				limiter.Lock()
				allowed := time.Now().After(next)
				if allowed {
					next = time.Now().Add(100 * time.Millisecond)
				}
				limiter.Unlock()
				require(allowed, "请稍后再试")
				select {
				case slots <- struct{}{}:
					defer func() { <-slots }()
				default:
					panic(invalid("登录繁忙"))
				}
				var h string
				e := a.db.QueryRow("select hash from account where name=?", c.s("user")).Scan(&h)
				require(e == nil && bcrypt.CompareHashAndPassword([]byte(h), []byte(c.s("password"))) == nil, "账号或密码不正确")
				key := token()
				a.tx(func(t Tx) {
					t.exec("delete from login where expires<=unixepoch()")
					t.exec("insert into login values(?,?,?)", digest(key), c.s("user"), now()+86400)
				})
				http.SetCookie(w, &http.Cookie{Name: "cosolve", Value: key, Path: "/", SameSite: http.SameSiteStrictMode, HttpOnly: true, Secure: r.TLS != nil || secureCookies, MaxAge: 86400})
				res = Row{"ok": true}
				return
			}
			status = 401
			cookie, e := r.Cookie("cosolve")
			require(e == nil, "请登录")
			var user string
			hash := digest(cookie.Value)
			require(a.db.QueryRow("select name from login where token=? and expires>unixepoch()", hash).Scan(&user) == nil, "登录已过期")
			status = 409
			id := Identity{User: user}
			switch op {
			case "logout":
				_, e = a.db.Exec("delete from login where token=?", hash)
				check(e)
				res = Row{"ok": true}
			case "state":
				res = a.read(id, c.n("project"))
			case "channel":
				host, _, _ := net.SplitHostPort(r.RemoteAddr)
				require(r.TLS != nil || secureCookies || net.ParseIP(host).IsLoopback(), "请使用本机地址或 HTTPS 管理消息渠道")
				res = a.channel(r.Context(), id, c)
			case "do":
				res = a.command(id, c)
			case "document":
				res = a.document(id, c)
			case "review":
				res = a.review(id, c)
			case "preview":
				res = a.preview(id, c)
			default:
				panic(invalid("未知操作"))
			}
		})
		if err != nil {
			output(w, status, Row{"error": err.Error()})
			return
		}
		output(w, 200, res)
	})
	m.HandleFunc("POST /mcp", a.tools)
}

func (t Tx) create(user string, c Row) Row {
	name := required(c, "name")
	key := required(c, "command")
	old := t.one("select * from creation where name=? and command=?", user, key)
	if old != nil {
		require(old.s("input") == jsonText(c), "命令冲突")
		return Row{"project": old.n("project_id")}
	}
	actor := t.one("select coalesce(max(id),0)+1 n from participant").n("n")
	p := t.exec("insert into project(name,feedback_seconds,creator_id) values(?,86400,?)", name, actor)
	t.exec("insert into participant(id,project_id,kind,ref,name) values(?,?,'human',?,?)", actor, p, user, user)
	t.exec("insert into creation values(?,?,?,?)", user, key, jsonText(c), p)
	e, _ := t.record(p, actor, 0, 0, 0, c)
	t.finish(e, Row{"project": p})
	return Row{"project": p}
}

func required(c Row, k string) string {
	s, ok := c[k].(string)
	require(ok && strings.TrimSpace(s) != "", "请填写必填内容 · "+k)
	return strings.TrimSpace(s)
}

type Action struct {
	pre prepared
	Tx
	p, me, run, origin, id, event int64
	project, issue, c, res        Row
	op                            string
}

func (t Tx) bind(id Identity, p int64) *Action {
	x := &Action{Tx: t, p: p}
	if id.Key != "" {
		r := t.one(`select r.* from run r join run_auth k on k.run_id=r.id join issue i on i.id=r.issue_id
 join participant a on a.id=r.agent_id where k.key_hash=? and r.phase='running' and i.owner_id=r.agent_id and i.owner_epoch=r.owner_epoch and a.enabled and i.state in ('active','resolved')`, digest(id.Key))
		require(r != nil, "运行已失效")
		x.me = r.n("agent_id")
		x.run = r.n("id")
		x.origin = r.n("issue_id")
		x.p = r.n("project_id")
	} else {
		x.me = t.one("select id from participant where project_id=? and kind='human' and ref=? and enabled", p, id.User).n("id")
	}
	require(x.me > 0, "不是当前项目成员")
	x.project = t.one("select * from project where id=?", x.p)
	return x
}
func (x *Action) can(action string) bool {
	return x.me == x.project.n("creator_id") || x.has("select 1 from project_permission where project_id=? and person_id=? and action=?", x.p, x.me, action)
}
func (x *Action) admin() {
	c, p, op := x.c, x.p, x.op
	target := c.n("person")
	member := x.one("select * from participant where project_id=? and id=? and enabled", p, target)
	switch op {
	case "member":
		require(x.can("manage_members"), "需要成员管理权限")
		name := required(c, "name")
		require(x.has("select 1 from account where name=?", name), "请先在本机创建账号")
		x.exec("insert into participant(project_id,kind,name,ref) values(?,'human',?,?) on conflict(project_id,kind,ref) do update set enabled=1", p, name, name)
	case "disable":
		require(member != nil && target != x.project.n("creator_id") && ((member.s("kind") == "human" && x.can("manage_members")) || (member.s("kind") == "agent" && x.can("manage_agents"))), "不能停用该成员")
		require(!x.has("select 1 from issue where owner_id=? or decision_person_id=? union all select 1 from pending_request where recipient_id=?", target, target, target), "请先完成交接和待办，不能移除目标决策人")
		x.exec("delete from project_permission where person_id=?", target)
		x.exec("update participant set enabled=0,is_default=0,settings='{}' where id=?", target)
	case "permission":
		require(x.me == x.project.n("creator_id") && member.s("kind") == "human" && target != x.me, "仅创建人可授权给其他人")
		if c.n("on") == 1 {
			x.exec("insert or ignore into project_permission values(?,?,?,unixepoch())", p, target, c.s("permission"))
		} else {
			x.exec("delete from project_permission where person_id=? and action=?", target, c.s("permission"))
		}
	case "agent":
		require(x.can("manage_agents"), "需要 Agent 配置权限")
		ref := required(c, "ref")
		require(config().Profiles[ref].Image != "", "服务未配置此运行引用")
		x.exec("insert into participant(project_id,kind,name,ref,settings) values(?,'agent',?,?,?) on conflict(project_id,kind,ref) do update set enabled=1,name=excluded.name,settings=excluded.settings", p, required(c, "name"), ref, jsonText(Row{"description": c.s("description")}))
	case "default":
		require(x.can("manage_agents") && member.s("kind") == "agent", "需要有效配置与管理权限")
		x.exec("update participant set is_default=0 where project_id=?", p)
		x.exec("update participant set is_default=1 where id=?", target)
	case "settings":
		require(x.can("manage_settings") && c.n("seconds") > 0, "请检查管理权限及反馈期限")
		x.exec("update project set feedback_seconds=? where id=?", c.n("seconds"), p)
	case "preaccept":
		require(x.run == 0, "仅人可预先接受")
		x.exec("update participant set settings=? where id=?", jsonText(Row{"auto": c.n("on")}), x.me)
	default:
		panic(invalid("未知项目操作 " + fmt.Sprint(op)))
	}
}

var secureCookies bool
