package main

import (
	"context"
	"cosolve/internal/im"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"sync/atomic"
	"time"
)

type channelClient interface {
	im.Gateway
	Check(context.Context) error
	Send(ctx context.Context, user, text, id string) error
	Listen(context.Context, im.Callback, func(bool)) error
}

type channelHub struct {
	factory func(string, string) channelClient
	change  sync.Mutex
	running sync.Map
	wg      sync.WaitGroup
}

type connection struct {
	a             *App
	project       int64
	app, revision string
	client        channelClient
	ctx           context.Context
	cancel        context.CancelFunc
	online        atomic.Bool
}

func (a *App) enableChannels(factory func(string, string) channelClient) {
	_, err := im.Open(a.db)
	check(err)
	_, err = a.db.Exec(`
 CREATE TABLE IF NOT EXISTS feishu_channel(
 project INTEGER PRIMARY KEY REFERENCES project(id),app TEXT NOT NULL UNIQUE,
 sealed TEXT NOT NULL,enabled INTEGER NOT NULL,revision TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS feishu_member(
 project INTEGER NOT NULL REFERENCES feishu_channel(project) ON DELETE CASCADE,
 member INTEGER NOT NULL, code_hash TEXT UNIQUE, expires INTEGER, tenant TEXT, account TEXT,
 todo INTEGER, progress INTEGER, failed INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(project,member), UNIQUE(project,tenant,account),
 FOREIGN KEY(project,member) REFERENCES participant(project_id,human_id));
 CREATE TRIGGER IF NOT EXISTS feishu_member_disabled AFTER UPDATE OF enabled ON participant
 WHEN NEW.enabled=0 BEGIN DELETE FROM feishu_member WHERE member=NEW.id; END;`)
	check(err)
	a.channels = &channelHub{factory: factory}
	var configs []Row
	a.tx(func(t Tx) { configs = t.all("select * from feishu_channel where enabled") })
	for _, cfg := range configs {
		a.reloadChannel(cfg)
	}
}

// The key stays in the private service directory. Bind ciphertext to project and app.
func (a *App) credential(cfg Row, secret string) string {
	path := filepath.Join(a.dir, "channels.key")
	key, err := os.ReadFile(path)
	if os.IsNotExist(err) && secret != "" {
		key = make([]byte, 32)
		_, err = rand.Read(key)
		check(err)
		f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		check(e)
		_, err = f.Write(key)
		check(f.Close())
	}
	require(err == nil && len(key) == 32, "请检查服务数据目录中的渠道密钥，或恢复备份")
	block, err := aes.NewCipher(key)
	check(err)
	g, err := cipher.NewGCMWithRandomNonce(block)
	check(err)
	scope := []byte(fmt.Sprintf("feishu/%d/%s", cfg.n("project"), cfg.s("app")))
	if secret != "" {
		return base64.StdEncoding.EncodeToString(g.Seal(nil, nil, []byte(secret), scope))
	}
	data, err := base64.StdEncoding.DecodeString(cfg.s("sealed"))
	check(err)
	clear, err := g.Open(nil, nil, data, scope)
	require(err == nil, "请恢复渠道密钥或重新填写应用密钥")
	return string(clear)
}

func (h *channelHub) stop() {
	h.running.Range(func(_, v any) bool { v.(*connection).cancel(); return true })
	h.wg.Wait()
}
func (h *channelHub) current(p int64, revision string) *connection {
	if v, ok := h.running.Load(p); ok && v.(*connection).revision == revision {
		return v.(*connection)
	}
	return nil
}

func (a *App) reloadChannel(cfg Row) {
	h, p := a.channels, cfg.n("project")
	if old, ok := h.running.LoadAndDelete(p); ok {
		old.(*connection).cancel()
	}
	if cfg.n("enabled") == 0 {
		return
	}
	var secret string
	if protect(func() { secret = a.credential(cfg, "") }) != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &connection{a: a, project: p, app: cfg.s("app"), revision: cfg.s("revision"), client: h.factory(cfg.s("app"), secret), ctx: ctx, cancel: cancel}
	h.running.Store(p, r)
	h.wg.Add(2)
	go func() {
		defer h.wg.Done()
		for ctx.Err() == nil {
			_ = r.client.Listen(ctx, r, r.online.Store)
			r.online.Store(false)
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Minute):
			}
		}
	}()
	go func() {
		defer h.wg.Done()
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if r.online.Load() {
					r.notify()
				}
			}
		}
	}()
}

var feishuAppID = regexp.MustCompile(`^cli_[a-zA-Z0-9_-]{3,100}$`)

func (a *App) channel(ctx context.Context, id Identity, c Row) Row {
	require(id.Key == "" && id.User != "", "请用个人账号登录")
	h, p, op := a.channels, c.n("project"), c.s("action")
	if h == nil {
		return Row{"legacy": true}
	}
	if op == "check" || op == "enable" || op == "pause" || op == "remove" {
		return a.configureChannel(ctx, id, c)
	}
	result := Row{}
	var test *connection
	var account string
	a.tx(func(t Tx) {
		x := t.bind(id, p)
		cfg := t.one("select * from feishu_channel where project=?", p)
		r := h.current(p, cfg.s("revision"))
		active := r != nil && r.online.Load()
		if op != "status" {
			require(cfg != nil && c.s("revision") == cfg.s("revision"), "渠道已变更，请重新打开")
			require(op == "unbind" || op == "preferences" || active, "请等待机器人连接成功")
		}
		args := []any{p, x.me}
		get := func() Row { return t.one("select * from feishu_member where project=? and member=?", args...) }
		b := get()
		switch op {
		case "status":
		case "code":
			require(b.s("account") == "", "已绑定，请先解绑")
			code := token()[:24]
			t.exec(`insert into feishu_member(project,member,code_hash,expires) values(?,?,?,?)
    on conflict(project,member) do update set code_hash=excluded.code_hash,expires=excluded.expires`, p, x.me, digest(code), now()+300)
			result["code"] = code
		case "unbind":
			t.exec("delete from feishu_member where project=? and member=?", args...)
		case "preferences":
			require(b.s("account") != "", "请先绑定账号")
			todo, ok := c["todo"].(bool)
			progress, ok2 := c["progress"].(bool)
			require(ok && ok2, "请选择通知类型")
			latest := t.one("select coalesce(max(id),0) n from activity where project_id=?", p).n("n")
			t.exec(`update feishu_member set todo=case when ? then coalesce(todo,?) end,
    progress=case when ? then coalesce(progress,?) end,failed=0 where project=? and member=?`, todo, latest, progress, latest, p, x.me)
		case "test":
			require(b.s("account") != "", "请先绑定账号")
			test, account = r, b.s("account")
		default:
			panic(invalid("未知渠道操作"))
		}
		b = get()
		result["admin"] = x.can("manage_settings")
		if result["admin"] == true {
			result["app"] = cfg.s("app")
		}
		result["revision"] = cfg.s("revision")
		result["enabled"] = cfg.n("enabled") == 1
		result["online"] = active
		result["keyError"] = cfg.n("enabled") == 1 && r == nil
		result["bound"] = b.s("account") != ""
		result["expires"] = b.n("expires")
		result["todo"] = b["todo"] != nil
		result["progress"] = b["progress"] != nil
		result["failed"] = b.n("failed") == 1
	})
	if test != nil {
		require(test.client.Send(test.ctx, account, "CoSolve 测试消息\n你可以私聊发送「我的待办」或「任务 123」。", token()[:32]) == nil, "试发失败，请检查机器人的发送权限和应用可用范围")
	}
	return result
}

func (a *App) configureChannel(ctx context.Context, id Identity, c Row) Row {
	h, p, op := a.channels, c.n("project"), c.s("action")
	var cfg Row
	read := func(t Tx) {
		require(t.bind(id, p).can("manage_settings"), "需要项目设置权限")
		cfg = t.one("select * from feishu_channel where project=?", p)
		require(cfg.s("revision") == c.s("revision"), "渠道设置已变更，请重新打开")
	}
	a.tx(read)
	app, secret := c.s("app"), c.s("secret")
	if op == "check" || op == "enable" {
		require(feishuAppID.MatchString(app), "请填写以 cli_ 开头的 App ID")
		require(cfg == nil || cfg.s("app") == app, "更换应用前请先移除原渠道")
		if secret == "" && cfg != nil {
			secret = a.credential(cfg, "")
		}
		require(secret != "" && len(secret) <= 256, "请填写应用密钥")
		timeout, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		require(h.factory(app, secret).Check(timeout) == nil, "凭据验证失败，请核对 App ID、App Secret 和网络连接")
		if op == "check" {
			return Row{"checked": true}
		}
	}
	h.change.Lock()
	defer h.change.Unlock()
	a.tx(func(t Tx) {
		read(t)
		if op == "enable" {
			require(!t.has("select 1 from feishu_channel where app=? and project<>?", app, p), "该应用已用于其他项目，请为本项目使用独立应用")
			sealed := a.credential(Row{"project": p, "app": app}, secret)
			t.exec(`insert into feishu_channel values(?,?,?,1,?) on conflict(project) do update set
    sealed=excluded.sealed,enabled=1,revision=excluded.revision`, p, app, sealed, token())
		} else {
			require(cfg != nil, "尚未配置")
			if op == "remove" {
				t.exec("delete from feishu_channel where project=?", p)
			} else {
				t.exec("update feishu_channel set enabled=0,revision=? where project=?", token(), p)
			}
		}
		t.exec("delete from feishu_member where project=? and account is null", p)
		// A paused channel must not replay the entire pause interval on restart.
		if cfg.n("enabled") == 0 {
			t.exec(`update feishu_member set todo=case when todo is not null then (select max(id) from activity where project_id=?) end,
    progress=case when progress is not null then (select max(id) from activity where project_id=?) end where project=?`, p, p, p)
		}
		cfg = t.one("select * from feishu_channel where project=?", p)
	})
	if cfg == nil {
		cfg = Row{"project": p}
	}
	a.reloadChannel(cfg)
	return a.channel(ctx, id, Row{"project": p, "action": "status"})
}
